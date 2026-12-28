package migracion

import (
	"context"
	"errors"
	"fmt"
	"math"
	"mjbj/internal/atributos"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"

	"mjbj/internal/catalogo"
	"mjbj/internal/cuit"
	"mjbj/internal/faltantes"
	"mjbj/internal/formato"
	"mjbj/internal/fotos"
	"mjbj/internal/plataforma"
	"mjbj/internal/productos"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
)

// Con qué se reconoce un saldo ya migrado. No cambiarlas: son las del TS y
// las que ya están en la base.
const (
	ReferenciaSaldo          = "SALDO-INICIAL"
	ReferenciaSaldoProveedor = "SALDO-INICIAL-PROV"
)

// Resultado es lo que dejó un lote.
type Resultado struct {
	Creados      int       `json:"creados"`
	Actualizados int       `json:"actualizados"`
	Omitidos     int       `json:"omitidos"`
	ConError     int       `json:"conError"`
	Rechazos     []Rechazo `json:"rechazos"`
	// Fotos son las fotos de la biblioteca que se engancharon a las medidas
	// nuevas del lote.
	Fotos int `json:"fotos"`

	// medidasNuevas son las que creó el lote: después del commit buscan su
	// foto en la biblioteca.
	medidasNuevas []fotos.Medida
}

func (r *Resultado) rechazar(linea int, identificador, motivo string) {
	r.ConError++
	r.Rechazos = append(r.Rechazos, Rechazo{Linea: linea, Identificador: identificador, Motivo: motivo})
}

// comparable deja un texto comparable: sin tildes, sin espacios de más, en
// minúsculas.
func comparable(texto string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(texto) {
		if r >= 0x300 && r <= 0x36f {
			continue
		}
		b.WriteRune(r)
	}
	campos := strings.FieldsFunc(minusculasJS(b.String()), esEspacioJS)
	return strings.Join(campos, " ")
}

// porNombre encuentra una ficha por su nombre comparable (y, en productos,
// su categoría). El TS buscaba `lower(nombre) = comparable(texto)`: el
// archivo sin tildes contra la base con tildes, y un «José Pérez» sin código
// ni CUIT no se encontraba nunca y se duplicaba en cada corrida. Acá los dos
// lados pasan por comparable, así que lo que el TS encontraba se sigue
// encontrando (si `lower(nombre)` ya era igual, no tenía tildes ni espacios
// de más) y además lo que tiene tildes.
//
// La tabla se lee una vez por lote y se mantiene al día con lo que el lote
// escribe: comparar con tildes en SQL (f_unaccent + regexp sobre cada fila)
// recorría la tabla entera por cada fila del archivo, y no hay índice.
type porNombre struct {
	consulta string // devuelve id, nombre y el agrupador ("" si no hay)
	cargado  bool
	ids      map[string]string // clave → id (el primero, como el LIMIT 1)
	claves   map[string]string // id → clave
}

func claveDeNombre(nombre, grupo string) string { return grupo + "\x00" + comparable(nombre) }

func (p *porNombre) buscar(ctx context.Context, tx pgx.Tx, nombre, grupo string) (string, error) {
	if !p.cargado {
		p.ids, p.claves = map[string]string{}, map[string]string{}
		rows, err := tx.Query(ctx, p.consulta)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		for rows.Next() {
			var id, n, g string
			if err := rows.Scan(&id, &n, &g); err != nil {
				return "", err
			}
			p.poner(id, claveDeNombre(n, g))
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		p.cargado = true
	}
	return p.ids[claveDeNombre(nombre, grupo)], nil
}

// poner anota (o cambia) el nombre de una ficha que escribió el lote.
func (p *porNombre) poner(id, clave string) {
	if p.ids == nil {
		return
	}
	if vieja, ok := p.claves[id]; ok && p.ids[vieja] == id {
		delete(p.ids, vieja)
	}
	p.claves[id] = clave
	if _, ok := p.ids[clave]; !ok {
		p.ids[clave] = id
	}
}

// nulo es `texto || null`.
func nulo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Opciones son la corrida y quién la corre.
type Opciones struct {
	LoteID string
	UserID string
	// Fotos es la biblioteca de fotos por código; nil, sin fotos.
	Fotos *fotos.Biblioteca
}

// AplicarLote escribe un lote en su transacción. Las filas con error de
// lectura ni llegan a la base: se cuentan y se listan.
func AplicarLote(ctx context.Context, pool *pgxpool.Pool, entidad string, filas []Fila, op Opciones) (Resultado, error) {
	res := Resultado{Rechazos: []Rechazo{}}
	var buenas []Fila
	for _, f := range filas {
		if len(f.Errores) > 0 {
			res.rechazar(f.Linea, primero(f.Datos["sku"], f.Datos["codigo"], f.Datos["nombre"], "—"), strings.Join(f.Errores, " "))
			continue
		}
		buenas = append(buenas, f)
	}
	if len(buenas) == 0 {
		return res, nil
	}

	antes := res
	err := plataforma.EnTransaccion(ctx, pool, func(tx pgx.Tx) error {
		res = antes // reintento (40P01): de cero
		switch entidad {
		case "clientes":
			return aplicarClientes(ctx, tx, buenas, &res)
		case "productos":
			return aplicarProductos(ctx, tx, buenas, &res, op)
		case "stock":
			return aplicarStock(ctx, tx, buenas, &res, op)
		case "saldos":
			return aplicarSaldos(ctx, tx, buenas, &res, op)
		case "proveedores":
			return aplicarProveedores(ctx, tx, buenas, &res, op)
		case "ventas_historicas":
			return aplicarVentas(ctx, tx, buenas, &res)
		case "comprobantes_historicos":
			return aplicarComprobantes(ctx, tx, buenas, &res)
		}
		return fmt.Errorf("entidad de migración desconocida: %s", entidad)
	})
	if err != nil {
		// Lo que se haya contado de este lote no quedó escrito.
		return Resultado{}, err
	}
	// Las fotos, después del commit (si el lote se deshacía no quedan
	// archivos sueltos) y antes de contestar: la página que Next vuelve a
	// armar al terminar el lote ya las tiene.
	for _, m := range res.medidasNuevas {
		res.Fotos += op.Fotos.Adjuntar(ctx, pool, m)
	}
	return res, nil
}

// unID devuelve el id de la primera fila, o "" si no hay.
func unID(ctx context.Context, tx pgx.Tx, consulta string, args ...any) (string, error) {
	var id string
	err := tx.QueryRow(ctx, consulta, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

/* ---------------------------- clientes ---------------------------- */

// buscarCliente es la cascada de confianza: el código del sistema viejo, el
// CUIT y recién al final el nombre.
func buscarCliente(ctx context.Context, tx pgx.Tx, d map[string]string, nombres *porNombre) (string, error) {
	if d["codigo"] != "" {
		if id, err := unID(ctx, tx, `SELECT id FROM customers WHERE codigo_legacy = $1 LIMIT 1`, d["codigo"]); id != "" || err != nil {
			return id, err
		}
	}
	if d["cuit"] != "" {
		// En las dos formas: las fichas cargadas a mano lo tienen con guiones.
		if id, err := unID(ctx, tx, `SELECT id FROM customers WHERE cuit = ANY($1) LIMIT 1`, cuit.Variantes(d["cuit"])); id != "" || err != nil {
			return id, err
		}
	}
	if nombres == nil {
		return "", nil
	}
	return nombres.buscar(ctx, tx, d["nombre"], "")
}

func aplicarClientes(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado) error {
	nombres := &porNombre{consulta: `SELECT id::text, nombre, '' FROM customers ORDER BY created_at, id`}
	vendedores := &porNombre{consulta: `SELECT id::text, nombre, '' FROM sellers WHERE activo ORDER BY created_at, id`}
	for _, f := range filas {
		d := f.Datos
		id, err := buscarCliente(ctx, tx, d, nombres)
		if err != nil {
			return err
		}
		// Sin límite en el archivo, el alta nace en 0 y la ficha que ya
		// estaba conserva el suyo: re-migrar dejaba en 0 los límites
		// cargados a mano (mes 23, Sim Techos Costa de 2.000.000 a 0).
		var limite *string
		if d["limiteCredito"] != "" && !f.Vacios["limiteCredito"] {
			l := d["limiteCredito"]
			limite = &l
		}
		// El vendedor se busca por nombre entre los activos; el texto queda
		// en «asesor» como estaba. Se perdía aunque la vista previa lo
		// mostrara asignado (mes simulado, M2S3-018).
		var vendedor *string
		if d["asesor"] != "" {
			v, err := vendedores.buscar(ctx, tx, d["asesor"], "")
			if err != nil {
				return err
			}
			vendedor = nulo(v)
		}
		// La condición frente al IVA y el tipo que no vienen tampoco: un
		// responsable inscripto pasaba a consumidor final.
		condicion, tipo := nulo(d["condicionIva"]), nulo(d["tipo"])
		if f.Vacios["condicionIva"] {
			condicion = nil
		}
		if f.Vacios["tipo"] && d["tipo"] == "particular" {
			tipo = nil
		}
		args := []any{d["nombre"], nulo(d["razonSocial"]), nulo(cuit.FormatearLargo(d["cuit"])), condicion, nulo(d["email"]),
			nulo(d["telefono"]), nulo(d["direccion"]), tipo, limite, nulo(d["asesor"]), nulo(d["notas"]), nulo(d["codigo"]),
			nulo(d["rubro"]), vendedor}
		if id != "" {
			// Lo que no viene (el límite, la condición, el tipo, el CUIT, el
			// correo, el teléfono, la dirección, el asesor, las notas, el
			// rubro y el vendedor) no borra lo que había.
			_, err = tx.Exec(ctx, `UPDATE customers SET nombre = $1, razon_social = coalesce($2, razon_social), cuit = coalesce($3, cuit),
				condicion_iva = coalesce($4::condicion_iva, condicion_iva),
				email = coalesce($5, email), telefono = coalesce($6, telefono), direccion = coalesce($7, direccion), tipo = coalesce($8::tipo_cliente, tipo),
				limite_credito = coalesce($9::numeric, limite_credito), asesor = coalesce($10, asesor),
				notas = coalesce($11, notas), codigo_legacy = coalesce($12, codigo_legacy), rubro = coalesce($13, rubro), seller_id = coalesce($14::uuid, seller_id),
				updated_at = now() WHERE id = $15`, append(args, id)...)
			res.Actualizados++
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO customers (nombre, razon_social, cuit, condicion_iva, email, telefono, direccion,
				tipo, limite_credito, asesor, notas, codigo_legacy, rubro, seller_id, updated_at)
				VALUES ($1, $2, $3, coalesce($4::condicion_iva, 'consumidor_final'), $5, $6, $7, coalesce($8::tipo_cliente, 'particular'), coalesce($9::numeric, 0), $10, $11, $12, $13, $14::uuid, now())
				RETURNING id::text`, args...).Scan(&id)
			res.Creados++
		}
		if err != nil {
			return err
		}
		nombres.poner(id, claveDeNombre(d["nombre"], ""))
	}
	return nil
}

/* ----------------------- productos y medidas ----------------------- */

// slugLibre busca un slug libre agregando un sufijo: dos productos distintos
// pueden llamarse igual en categorías distintas, y el slug es la dirección.
func slugLibre(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	raiz := base
	if raiz == "" {
		raiz = "producto"
	}
	for intento := 0; intento < 50; intento++ {
		candidato := raiz
		if intento > 0 {
			candidato = fmt.Sprintf("%s-%d", raiz, intento+1)
		}
		id, err := unID(ctx, tx, `SELECT id FROM products WHERE slug = $1 LIMIT 1`, candidato)
		if err != nil {
			return "", err
		}
		if id == "" {
			return candidato, nil
		}
	}
	return fmt.Sprintf("%s-%d", raiz, time.Now().UnixMilli()), nil
}

// enteroONulo es `texto ? Number(texto) : null` para una columna integer (la
// convierte Postgres, como hacía el TS).
func enteroONulo(s string) *string { return nulo(s) }

func aplicarProductos(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado, op Opciones) error {
	general, err := unID(ctx, tx, `SELECT id FROM price_lists WHERE is_default = true LIMIT 1`)
	if err != nil {
		return err
	}
	profesional, err := unID(ctx, tx, `SELECT id FROM price_lists WHERE slug = 'profesional' LIMIT 1`)
	if err != nil {
		return err
	}

	nombres := &porNombre{consulta: `SELECT id::text, name, category_id::text FROM products ORDER BY created_at, id`}
	for _, f := range filas {
		d := f.Datos

		// La categoría se busca por slug y, si no está, se crea.
		slugCategoria := productos.GenerarSlug(d["categoria"])
		categoria, err := unID(ctx, tx, `SELECT id FROM categories WHERE slug = $1 LIMIT 1`, slugCategoria)
		if err != nil {
			return err
		}
		if categoria == "" {
			// Con su portada, si el rubro tiene una (la misma tabla que la base nueva).
			if err := tx.QueryRow(ctx, `INSERT INTO categories (slug, name, image) VALUES ($1, $2, $3) RETURNING id`,
				slugCategoria, d["categoria"], catalogo.PortadaDe(slugCategoria)).Scan(&categoria); err != nil {
				return err
			}
		}

		variante, err := unID(ctx, tx, `SELECT id FROM product_variants WHERE sku = $1 LIMIT 1`, d["sku"])
		if err != nil {
			return err
		}
		// Antes de tocar el producto: un renglón rechazado acá dejaba un
		// producto nuevo creado y sin ninguna medida.
		// El código de barras no se repite: si ya es de otra medida, el
		// renglón se rechaza en vez de robárselo.
		if cb := d["codigoBarras"]; cb != "" {
			duenio, err := unID(ctx, tx, `SELECT id FROM product_variants WHERE codigo_barras = $1 LIMIT 1`, cb)
			if err != nil {
				return err
			}
			if duenio != "" && duenio != variante {
				res.rechazar(f.Linea, d["sku"], "El código de barras "+cb+" ya es de otra medida.")
				continue
			}
		}

		// Los renglones con el mismo nombre y categoría son medidas de un
		// mismo producto.
		producto, err := nombres.buscar(ctx, tx, d["nombre"], categoria)
		if err != nil {
			return err
		}
		if producto == "" {
			slug, err := slugLibre(ctx, tx, productos.GenerarSlug(d["nombre"]))
			if err != nil {
				return err
			}
			alicuota := d["alicuotaIva"]
			if alicuota == "" {
				alicuota = "21"
			}
			if err := tx.QueryRow(ctx, `INSERT INTO products (slug, name, category_id, description, brand, unit, alicuota_iva)
				VALUES ($1, $2, $3, $4, $5, $6::unit_of_sale, $7::numeric) RETURNING id`,
				slug, d["nombre"], categoria, d["descripcion"], nulo(d["marca"]), d["unidad"], alicuota).Scan(&producto); err != nil {
				return err
			}
			nombres.poner(producto, claveDeNombre(d["nombre"], categoria))
		}

		etiqueta := d["medida"]
		if etiqueta == "" {
			// Sin columna de medida, la etiqueta se arma con los atributos
			// del renglón (00490), como la ficha: «2600 x 1830 mm · 18 mm ·
			// Blanco». Si no trae ninguno, el código, como siempre.
			etiqueta = etiquetaDelRenglon(d)
		}
		if etiqueta == "" {
			etiqueta = d["sku"]
		}
		// Los atributos y el código de barras, si vienen: una columna vacía
		// no borra lo que ya estaba cargado.
		medida := []any{producto, d["sku"], etiqueta, enteroONulo(d["largoMm"]), enteroONulo(d["anchoMm"]), nulo(d["espesorMm"]),
			nulo(d["color"]), nulo(d["material"]), nulo(d["terminacion"]), nulo(d["calidad"]), nulo(d["codigoBarras"]), nulo(d["valorLibre"])}
		if variante != "" {
			// El producto de antes: si en ISIS la medida pasó a otro producto,
			// el nuevo no tiene su foto (la del viejo se queda donde está).
			var antes string
			// El espesor va al exacto (00490): el disparador deja espesor_mm
			// en su redondeo.
			if err := tx.QueryRow(ctx, `WITH antes AS (SELECT product_id FROM product_variants WHERE id = $13)
				UPDATE product_variants SET product_id = $1, sku = $2, label = $3, largo_mm = $4::integer,
				ancho_mm = $5::integer, espesor_exacto_mm = round($6::numeric, 2), color = coalesce($7, color), material = coalesce($8, material),
				terminacion = coalesce($9, terminacion), calidad = coalesce($10, calidad), codigo_barras = coalesce($11, codigo_barras),
				valor_libre = coalesce($12, valor_libre),
				updated_at = now() WHERE id = $13 RETURNING (SELECT product_id::text FROM antes)`, append(medida, variante)...).Scan(&antes); err != nil {
				return err
			}
			res.Actualizados++
			if antes != producto {
				res.medidasNuevas = append(res.medidasNuevas, fotos.Medida{ProductoID: producto, Codigo: d["sku"]})
			}
		} else {
			if err := tx.QueryRow(ctx, `INSERT INTO product_variants (product_id, sku, label, largo_mm, ancho_mm, espesor_exacto_mm,
				color, material, terminacion, calidad, codigo_barras, valor_libre, updated_at)
				VALUES ($1, $2, $3, $4::integer, $5::integer, round($6::numeric, 2), $7, $8, $9, $10, $11, $12, now()) RETURNING id`, medida...).Scan(&variante); err != nil {
				return err
			}
			res.Creados++
			res.medidasNuevas = append(res.medidasNuevas, fotos.Medida{ProductoID: producto, Codigo: d["sku"]})
		}

		// El atributo libre necesita un nombre para titularse en la ficha.
		if d["valorLibre"] != "" {
			if _, err := tx.Exec(ctx, `UPDATE products SET atributo_libre = 'Presentación' WHERE id = $1 AND atributo_libre IS NULL`, producto); err != nil {
				return err
			}
		}

		// El costo de partida. Si la medida ya tiene compras promediadas, no
		// se pisa: el promedio de las compras sabe más que la planilla.
		if c := d["costo"]; c != "" && numeroJS(c) > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO variant_costs (variant_id, cantidad_base, costo_promedio) VALUES ($1, 0, $2::numeric)
				ON CONFLICT (variant_id) DO UPDATE SET costo_promedio = excluded.costo_promedio, updated_at = now()
				WHERE variant_costs.cantidad_base = 0`, variante, c); err != nil {
				return err
			}
		}

		// El proveedor, con su código: así la orden de compra y la recepción
		// reconocen la medida por el código que usa el proveedor.
		if d["proveedor"] != "" && d["codigoProveedor"] != "" {
			proveedor, err := unID(ctx, tx, `SELECT id FROM suppliers WHERE f_unaccent(lower(nombre)) = f_unaccent(lower($1))
				OR f_unaccent(lower(coalesce(razon_social, ''))) = f_unaccent(lower($1)) LIMIT 1`, d["proveedor"])
			if err != nil {
				return err
			}
			if proveedor != "" {
				if _, err := tx.Exec(ctx, `INSERT INTO supplier_variant_codes (supplier_id, variant_id, codigo) VALUES ($1, $2, $3)
					ON CONFLICT (supplier_id, codigo) DO NOTHING`, proveedor, variante, d["codigoProveedor"]); err != nil {
					return err
				}
			}
		}

		// Los precios entran con su registro en el historial: el día que
		// alguien pregunte de dónde salió un precio, dice «de la migración».
		for _, p := range [2][2]string{{general, d["precioGeneral"]}, {profesional, d["precioProfesional"]}} {
			lista, precio := p[0], p[1]
			if lista == "" || precio == "" || numeroJS(precio) <= 0 {
				continue
			}
			var previo *string
			err := tx.QueryRow(ctx, `SELECT price::text FROM price_list_items WHERE variant_id = $1 AND price_list_id = $2 LIMIT 1`,
				variante, lista).Scan(&previo)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if previo != nil && numeroJS(*previo) == numeroJS(precio) {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO price_list_items (variant_id, price_list_id, price, updated_at)
				VALUES ($1, $2, $3::numeric, now())
				ON CONFLICT (price_list_id, variant_id) DO UPDATE SET price = excluded.price, updated_at = excluded.updated_at`,
				variante, lista, precio); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO price_history (variant_id, price_list_id, precio_anterior, precio_nuevo, origen,
				motivo, lote_id, created_by_user_id)
				VALUES ($1, $2, $3::numeric, $4::numeric, 'importacion', 'Migración desde el sistema anterior', $5, $6)`,
				variante, lista, previo, precio, op.LoteID, op.UserID); err != nil {
				return err
			}
		}
	}
	return nil
}

/* ------------------------------ stock ------------------------------ */

type sucursal struct{ id, nombre, slug string }

func aplicarStock(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado, op Opciones) error {
	rows, err := tx.Query(ctx, `SELECT id, name, slug FROM branches`)
	if err != nil {
		return err
	}
	sucursales, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sucursal, error) {
		var s sucursal
		err := r.Scan(&s.id, &s.nombre, &s.slug)
		return s, err
	})
	if err != nil {
		return err
	}
	q := sqlc.New(tx)

	for _, f := range filas {
		d := f.Datos
		variante, err := unID(ctx, tx, `SELECT id FROM product_variants WHERE sku = $1 LIMIT 1`, d["sku"])
		if err != nil {
			return err
		}
		if variante == "" {
			res.rechazar(f.Linea, d["sku"], "No hay ninguna medida con ese código. Migrá primero los productos.")
			continue
		}

		buscada, slug := comparable(d["sucursal"]), productos.GenerarSlug(d["sucursal"])
		var suc *sucursal
		for i, s := range sucursales {
			nombre := comparable(s.nombre)
			if nombre == buscada || s.slug == slug || strings.Contains(nombre, buscada) {
				suc = &sucursales[i]
				break
			}
		}
		if suc == nil {
			res.rechazar(f.Linea, d["sku"]+" · "+d["sucursal"],
				fmt.Sprintf(`No existe la sucursal "%s". Creala en Sucursales o corregí el archivo.`, d["sucursal"]))
			continue
		}

		cantidad := numeroJS(d["cantidad"])
		var minimo *float64
		if d["minimo"] != "" {
			m := numeroJS(d["minimo"])
			minimo = &m
		}

		// El candado del stock de esa medida en esa sucursal (el de
		// lib/inventario/reservas.ts): el TS no lo tomaba, y una venta entre
		// la lectura y la escritura dejaba el libro de movimientos sin cerrar
		// con la existencia.
		if err := q.BloquearStock(ctx, sqlc.BloquearStockParams{Variante: variante, Sucursal: suc.id}); err != nil {
			return err
		}

		var anterior float64
		hay := true
		if err := tx.QueryRow(ctx, `SELECT qty FROM inventory WHERE variant_id = $1 AND branch_id = $2 LIMIT 1`,
			variante, suc.id).Scan(&anterior); errors.Is(err, pgx.ErrNoRows) {
			hay = false
		} else if err != nil {
			return err
		}

		if hay && anterior == cantidad && minimo == nil {
			res.Omitidos++
			continue
		}

		// El archivo dice cuánto hay, no cuánto entró: la existencia queda
		// en el número del archivo. Por eso volver a correrlo no suma.
		minimoAlta := 0.0
		if minimo != nil {
			minimoAlta = *minimo
		}
		conflicto := `qty = excluded.qty, updated_at = excluded.updated_at`
		if minimo != nil {
			conflicto = `qty = excluded.qty, min_qty = excluded.min_qty, updated_at = excluded.updated_at`
		}
		if _, err := tx.Exec(ctx, `INSERT INTO inventory (variant_id, branch_id, qty, min_qty, updated_at)
			VALUES ($1, $2, $3, $4, now()) ON CONFLICT (variant_id, branch_id) DO UPDATE SET `+conflicto,
			variante, suc.id, cantidad, minimoAlta); err != nil {
			return err
		}

		if diferencia := float64(cantidad - anterior); diferencia != 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id)
				VALUES ($1, $2, 'ajuste', $3, 'Existencia inicial migrada del sistema anterior', $4)`,
				variante, suc.id, diferencia, op.UserID); err != nil {
				return err
			}
		}
		// Lo que el archivo suma es primero de los pedidos que esperan esa
		// medida (faltantes), el más viejo primero.
		if cantidad > anterior {
			var usuario *string
			if op.UserID != "" {
				usuario = &op.UserID
			}
			if _, err := faltantes.Reponer(ctx, tx, []reservas.Stock{{Variante: variante, Sucursal: suc.id}}, usuario,
				"la existencia migrada del sistema anterior"); err != nil {
				return err
			}
		}
		if hay {
			res.Actualizados++
		} else {
			res.Creados++
		}
	}
	return nil
}

/* ------------------------ saldos de clientes ------------------------ */

func aplicarSaldos(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado, op Opciones) error {
	for _, f := range filas {
		d := f.Datos
		cliente, err := buscarCliente(ctx, tx, d, nil)
		if err != nil {
			return err
		}
		if cliente == "" && d["email"] != "" {
			if cliente, err = unID(ctx, tx, `SELECT id FROM customers WHERE lower(email) = $1 LIMIT 1`, d["email"]); err != nil {
				return err
			}
		}
		if cliente == "" {
			res.rechazar(f.Linea, primero(d["nombre"], d["codigo"], d["cuit"], d["email"]),
				"No se encontró la ficha del cliente. Migrá primero los clientes.")
			continue
		}

		// Un saldo cargado dos veces duplica la deuda de una persona real:
		// la corrida se puede repetir, el movimiento no. El candado de la
		// cuenta (el mismo del límite de crédito) frena a otro lote que mire
		// a la vez.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('cuenta:' || $1))`, cliente); err != nil {
			return err
		}
		corregir, antes, diferencia, err := correccionDelSaldo(ctx, tx, `account_movements WHERE customer_id = $1`, cliente, ReferenciaSaldo, d["saldo"])
		if err != nil {
			return err
		}
		if diferencia == "" {
			res.Omitidos++
			continue
		}
		detalle := d["detalle"]
		if detalle == "" {
			detalle = "Saldo inicial migrado del sistema anterior"
		}
		if corregir {
			detalle = detalleDeCorreccion(antes, d["saldo"])
		}
		if _, err := tx.Exec(ctx, `INSERT INTO account_movements (customer_id, tipo, monto, detalle, referencia, created_by_user_id)
			VALUES ($1, 'ajuste', $2::numeric, $3, $4, $5)`, cliente, diferencia, detalle, ReferenciaSaldo, op.UserID); err != nil {
			return err
		}
		if corregir {
			res.Actualizados++
		} else {
			res.Creados++
		}
	}
	return nil
}

// correccionDelSaldo dice qué movimiento de saldo inicial hace falta para que
// la cuenta quede con el saldo del archivo. Sin saldo inicial, el del archivo
// (o nada si es cero: un movimiento en cero solo ensucia el resumen). Con uno
// ya cargado, la diferencia: volver a subir el archivo corregido arregla el
// saldo que entró mal, y el mismo archivo otra vez no cambia nada. Antes la
// fila se omitía y un saldo mal migrado no se podía corregir subiendo de
// nuevo (casos de la primera semana, 13). Solo mira los movimientos de saldo
// inicial: lo que se vendió o cobró en el sistema nuevo no se toca.
//
// diferencia "" es «no hace falta nada»; antes es el saldo inicial que había.
func correccionDelSaldo(ctx context.Context, tx pgx.Tx, desde, id, referencia, saldo string) (corregir bool, antes, diferencia string, err error) {
	var cuantos int
	if err = tx.QueryRow(ctx, `SELECT count(*)::int, coalesce(sum(monto), 0)::text, ($3::numeric - coalesce(sum(monto), 0))::text
		FROM `+desde+` AND referencia = $2`, id, referencia, saldo).Scan(&cuantos, &antes, &diferencia); err != nil {
		return false, "", "", err
	}
	if math.Abs(numeroJS(diferencia)) < 0.005 {
		return cuantos > 0, antes, "", nil
	}
	return cuantos > 0, antes, diferencia, nil
}

// detalleDeCorreccion es cómo se lee la corrección en el resumen de cuenta.
func detalleDeCorreccion(antes, ahora string) string {
	return "Corrección del saldo inicial migrado: era " + formato.Moneda(numeroJS(antes)) + ", queda " + formato.Moneda(numeroJS(ahora))
}

/* ---------------------------- proveedores ---------------------------- */

func aplicarProveedores(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado, op Opciones) error {
	nombres := &porNombre{consulta: `SELECT id::text, nombre, '' FROM suppliers ORDER BY created_at, id`}
	for _, f := range filas {
		d := f.Datos

		var proveedor string
		var err error
		if d["codigo"] != "" {
			if proveedor, err = unID(ctx, tx, `SELECT id FROM suppliers WHERE codigo_legacy = $1 LIMIT 1`, d["codigo"]); err != nil {
				return err
			}
		}
		if proveedor == "" && d["cuit"] != "" {
			if proveedor, err = unID(ctx, tx, `SELECT id FROM suppliers WHERE cuit = ANY($1) LIMIT 1`, cuit.Variantes(d["cuit"])); err != nil {
				return err
			}
		}
		if proveedor == "" {
			if proveedor, err = nombres.buscar(ctx, tx, d["nombre"], ""); err != nil {
				return err
			}
		}

		// Lo que el archivo no trae no borra lo que había, igual que en
		// clientes y como ya lo decía la vista previa: volver a subir una
		// exportación sin la columna del correo dejaba a todos los proveedores
		// sin correo, y la condición que no vino los pasaba a responsable
		// inscripto (casos de la primera semana, 14).
		condicion := nulo(d["condicionIva"])
		if f.Vacios["condicionIva"] {
			condicion = nil
		}
		// La razón social es el nombre, como en el TS.
		args := []any{d["nombre"], nulo(cuit.FormatearLargo(d["cuit"])), condicion, nulo(d["email"]), nulo(d["telefono"]), nulo(d["direccion"]),
			nulo(d["notas"]), nulo(d["codigo"])}
		if proveedor != "" {
			_, err = tx.Exec(ctx, `UPDATE suppliers SET nombre = $1, razon_social = $1, cuit = coalesce($2, cuit),
				condicion_iva = coalesce($3::condicion_iva, condicion_iva), email = coalesce($4, email), telefono = coalesce($5, telefono),
				direccion = coalesce($6, direccion), notas = coalesce($7, notas), codigo_legacy = coalesce($8, codigo_legacy) WHERE id = $9`,
				append(args, proveedor)...)
			res.Actualizados++
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO suppliers (nombre, razon_social, cuit, condicion_iva, email, telefono, direccion, notas, codigo_legacy)
				VALUES ($1, $1, $2, coalesce($3::condicion_iva, 'responsable_inscripto'), $4, $5, $6, $7, $8) RETURNING id`, args...).Scan(&proveedor)
			res.Creados++
		}
		if err != nil {
			return err
		}
		nombres.poner(proveedor, claveDeNombre(d["nombre"], ""))

		// El saldo va aparte: la ficha se actualiza siempre, y el saldo
		// inicial queda en lo que dice el archivo (con una corrección si ya
		// estaba y cambió). Sin la columna, o vacío, no se toca.
		if f.Vacios["saldo"] {
			continue
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('proveedor:' || $1))`, proveedor); err != nil {
			return err
		}
		corregir, antes, diferencia, err := correccionDelSaldo(ctx, tx, `supplier_movements WHERE supplier_id = $1`, proveedor, ReferenciaSaldoProveedor, d["saldo"])
		if err != nil {
			return err
		}
		if diferencia == "" {
			continue
		}
		detalle := "Saldo inicial migrado del sistema anterior"
		if corregir {
			detalle = detalleDeCorreccion(antes, d["saldo"])
		}
		if _, err := tx.Exec(ctx, `INSERT INTO supplier_movements (supplier_id, tipo, monto, detalle, referencia, created_by_user_id)
			VALUES ($1, 'ajuste', $2::numeric, $3, $4, $5)`,
			proveedor, diferencia, detalle, ReferenciaSaldoProveedor, op.UserID); err != nil {
			return err
		}
	}
	return nil
}

/* ------------------------- archivo histórico ------------------------- */

// fichaDelCliente busca la ficha sin frenar la fila si no aparece: el
// sistema viejo tiene bajas y fusiones que la cartera ya no refleja.
func fichaDelCliente(ctx context.Context, tx pgx.Tx, codigo, cuit string) (*string, error) {
	id, err := buscarCliente(ctx, tx, map[string]string{"codigo": codigo, "cuit": cuit}, nil)
	return nulo(id), err
}

func contarUpsert(res *Resultado, insertado bool) {
	if insertado {
		res.Creados++
	} else {
		res.Actualizados++
	}
}

func aplicarVentas(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado) error {
	for _, f := range filas {
		d := f.Datos
		cliente, err := fichaDelCliente(ctx, tx, d["codigoCliente"], "")
		if err != nil {
			return err
		}
		var insertado bool
		if err := tx.QueryRow(ctx, `INSERT INTO historical_sales (comprobante_legacy, codigo_cliente_legacy, customer_id,
			cliente_nombre, fecha, total, detalle, sucursal, vendedor)
			VALUES ($1, $2, $3, $4, $5::timestamptz, $6::numeric, $7, $8, $9)
			ON CONFLICT (comprobante_legacy) DO UPDATE SET comprobante_legacy = excluded.comprobante_legacy,
				codigo_cliente_legacy = excluded.codigo_cliente_legacy, customer_id = excluded.customer_id,
				cliente_nombre = excluded.cliente_nombre, fecha = excluded.fecha, total = excluded.total,
				detalle = excluded.detalle, sucursal = excluded.sucursal, vendedor = excluded.vendedor
			RETURNING (xmax = 0)`,
			d["comprobante"], nulo(d["codigoCliente"]), cliente, d["clienteNombre"], d["fecha"], d["total"], d["detalle"],
			nulo(d["sucursal"]), nulo(d["vendedor"])).Scan(&insertado); err != nil {
			return err
		}
		contarUpsert(res, insertado)
	}
	return nil
}

func aplicarComprobantes(ctx context.Context, tx pgx.Tx, filas []Fila, res *Resultado) error {
	for _, f := range filas {
		d := f.Datos
		cliente, err := fichaDelCliente(ctx, tx, d["codigoCliente"], d["clienteCuit"])
		if err != nil {
			return err
		}
		neto, iva := d["neto"], d["iva"]
		if neto == "" {
			neto = "0"
		}
		if iva == "" {
			iva = "0"
		}
		var insertado bool
		if err := tx.QueryRow(ctx, `INSERT INTO historical_invoices (punto_venta, tipo, numero, codigo_cliente_legacy, customer_id,
			cliente_nombre, cliente_cuit, fecha, neto, iva, total, cae, cae_vence)
			VALUES ($1::integer, $2, $3::integer, $4, $5, $6, $7, $8::timestamptz, $9::numeric, $10::numeric, $11::numeric, $12, $13::timestamptz)
			ON CONFLICT (punto_venta, tipo, numero) DO UPDATE SET punto_venta = excluded.punto_venta, tipo = excluded.tipo,
				numero = excluded.numero, codigo_cliente_legacy = excluded.codigo_cliente_legacy, customer_id = excluded.customer_id,
				cliente_nombre = excluded.cliente_nombre, cliente_cuit = excluded.cliente_cuit, fecha = excluded.fecha,
				neto = excluded.neto, iva = excluded.iva, total = excluded.total, cae = excluded.cae, cae_vence = excluded.cae_vence
			RETURNING (xmax = 0)`,
			d["puntoVenta"], d["tipo"], d["numero"], nulo(d["codigoCliente"]), cliente, d["clienteNombre"], nulo(d["clienteCuit"]),
			d["fecha"], neto, iva, d["total"], nulo(d["cae"]), nulo(d["caeVence"])).Scan(&insertado); err != nil {
			return err
		}
		contarUpsert(res, insertado)
	}
	return nil
}

// etiquetaDelRenglon arma la etiqueta con los atributos del renglón, con los
// que deduciría la ficha para un producto de esa unidad.
func etiquetaDelRenglon(d map[string]string) string {
	entero := func(s string) *int32 {
		if s == "" {
			return nil
		}
		n := int32(numeroJS(s))
		return &n
	}
	var espesor *float64
	if d["espesorMm"] != "" {
		e := numeroJS(d["espesorMm"])
		espesor = &e
	}
	v := atributos.Valores{LargoMm: entero(d["largoMm"]), AnchoMm: entero(d["anchoMm"]), EspesorMm: espesor,
		Material: d["material"], Color: d["color"], Terminacion: d["terminacion"], Calidad: d["calidad"], Libre: d["valorLibre"]}
	return atributos.Etiqueta(atributos.Deducir(d["unidad"], []atributos.Valores{v}), v)
}
