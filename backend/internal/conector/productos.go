package conector

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/fotoslote"
	"mjbj/internal/migracion"
	"mjbj/internal/productos"
	"mjbj/internal/revalidar"
	"mjbj/internal/roles"
)

// Subir productos en cantidad (30/12/2026, pedido de Nahuel): altas y
// correcciones. No es un importador nuevo: es el de «Importar planillas»
// (internal/migracion, entidad productos y stock), el mismo que deja el
// catálogo igual corrido dos veces —busca cada medida por su código—, que
// agrupa en un producto las medidas con el mismo nombre y rubro, anota los
// precios en el historial y le engancha a cada medida nueva su foto de la
// biblioteca por código. Lo que agrega el conector:
//
//   - el permiso de la pantalla de productos (admin y vendedor), y los
//     precios y costos solo para quien entra a Precios (el admin), como en
//     el panel;
//   - en una corrección, lo que no se dice sale de la ficha de hoy: el
//     importador pisa el largo y el ancho con lo que venga, y una planilla
//     parcial los borraba;
//   - el rubro tiene que existir (el importador lo crea si no está: con
//     Claude, un error de tipeo dejaba un rubro nuevo en el sitio), salvo
//     crearRubros=true;
//   - el código repetido en la misma carga es un error, no «el último gana»;
//   - antes y después de cada campo que cambia;
//   - la venta partida de las placas (forma de venta y fracciones, con la
//     regla del alta: solo una placa se vende partida, y por lo menos la
//     media);
//   - y la foto por link, que sigue en un lote de fotos con su propia vista
//     previa.

const TopeProductos = 500

// Las columnas que entiende, con el campo del importador.
var columnasDeProductos = map[string]string{
	"codigo": "sku", "sku": "sku", "nombre": "nombre", "categoria": "categoria", "rubro": "categoria", "medida": "medida",
	"unidad": "unidad", "marca": "marca", "color": "color", "material": "material", "terminacion": "terminacion", "calidad": "calidad",
	"codigoBarras": "codigoBarras", "costo": "costo", "proveedor": "proveedor", "codigoProveedor": "codigoProveedor",
	"descripcion": "descripcion", "precio": "precioGeneral", "precioLista": "precioGeneral", "precioProfesional": "precioProfesional",
	"alicuotaIva": "alicuotaIva", "largoMm": "largoMm", "anchoMm": "anchoMm", "espesorMm": "espesorMm", "valorLibre": "valorLibre",
}

// Las de afuera del importador.
var columnasPropias = []string{"stock", "sucursal", "fotoUrl", "ventaPartida", "fracciones"}

var camposConPlata = []string{"costo", "precioGeneral", "precioProfesional"}

func esquemaDeProducto() map[string]any {
	num := func(d string) map[string]any { return map[string]any{"type": "number", "minimum": 0, "description": d} }
	return objeto(map[string]any{
		"codigo":            cadena("El código (SKU) de la medida: identifica la fila. Si ya existe, es una corrección."),
		"nombre":            cadena("El nombre del producto, sin la medida. Las medidas con el mismo nombre y rubro van al mismo producto."),
		"categoria":         cadena("El rubro (categoría) del catálogo, como se llama en el panel."),
		"medida":            cadena("Lo que ve el cliente: 2\" x 4\" x 3,60 m. Si no viene, se arma con largo, ancho, espesor y color."),
		"unidad":            cadena("unidad, metro_lineal, metro_cuadrado, tabla, placa, rollo, kg, litro…"),
		"marca":             cadena(""),
		"descripcion":       cadena(""),
		"largoMm":           map[string]any{"type": "integer", "minimum": 0},
		"anchoMm":           map[string]any{"type": "integer", "minimum": 0},
		"espesorMm":         num(""),
		"color":             cadena(""),
		"material":          cadena(""),
		"terminacion":       cadena(""),
		"calidad":           cadena(""),
		"valorLibre":        cadena("Lo que distingue a la medida y no es medida ni color: «1 litro», «#12 x 2 1/2\"»."),
		"codigoBarras":      cadena(""),
		"precio":            num("El precio de lista, final con IVA."),
		"precioProfesional": num("El de la lista profesional, final con IVA."),
		"costo":             num("El costo de partida, sin IVA (no pisa uno que ya promediaron las compras)."),
		"alicuotaIva":       num("21 si no se dice."),
		"proveedor":         cadena("El proveedor, por nombre (tiene que estar cargado)."),
		"codigoProveedor":   cadena("El código que usa el proveedor para esta medida."),
		"stock":             num("El stock inicial (con sucursal)."),
		"sucursal":          cadena("La sucursal del stock, por nombre."),
		"fotoUrl":           cadena("Un link https a la foto: después de confirmar sale un lote de fotos para revisar."),
		"ventaPartida":      map[string]any{"type": "boolean", "description": "Solo placas: se vende entera o partida."},
		"fracciones":        map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": productos.FraccionesQueSeVenden}, "description": "Solo placas partidas: las fracciones que se venden (la media siempre)."},
	}, "codigo")
}

var herramientasDeProductos = []Herramienta{
	{Nombre: "productos_vista_previa", Titulo: "Subir productos en cantidad: vista previa", Pantalla: "modifica:/admin/productos",
		Escribe: true, Idempotente: true, Propia: productosVistaPrevia,
		Descripcion: "Primer paso para dar de alta o corregir hasta 500 medidas de una, con el mismo importador del panel (Importar planillas): cada fila es una medida, identificada por su código; si el código ya existe es una corrección y solo cambia lo que mandes. Las medidas con el mismo nombre y rubro quedan en un producto. No cambia nada: devuelve las altas, los cambios (antes → después de cada campo), las filas con error y por qué (rubro que no existe, código repetido, número inválido…) y un vistaPreviaId. Los precios y costos solo los carga quien entra a Precios. Mostrale el resultado y, solo si dice que sí, llamá productos_confirmar.",
		Esquema: objeto(map[string]any{
			"filas":       map[string]any{"type": "array", "minItems": 1, "maxItems": TopeProductos, "items": esquemaDeProducto()},
			"csv":         cadena("O la planilla como CSV con encabezados (codigo, nombre, categoria, medida, unidad, marca, precio, costo, stock, sucursal, fotoUrl…)."),
			"crearRubros": map[string]any{"type": "boolean", "description": "true: un rubro que no existe se crea (pedíselo a la persona a propósito)."},
		})},
	{Nombre: "productos_confirmar", Titulo: "Subir productos en cantidad: confirmar", Pantalla: "modifica:/admin/productos",
		Escribe: true, Destructiva: true, Propia: productosConfirmar,
		Descripcion: "Aplica una vista previa de productos_vista_previa, solo después de que la persona dijo que sí: altas y correcciones de una, el stock inicial, la bitácora y el sitio al día. Una vez sola. Si había fotos por link, devuelve además la vista previa de esas fotos (con miniaturas) para confirmar aparte con fotos_en_lote_confirmar.",
		Esquema:     objeto(map[string]any{"vistaPreviaId": cadena("El id que devolvió la vista previa.")}, "vistaPreviaId")},
}

// ConProductos suma la carga de productos (el importador, con su biblioteca
// de fotos).
func (s *Servicio) ConProductos(m *migracion.Servicio) *Servicio { s.migracion = m; return s }

// filaDeProducto es una fila ya leída: los campos del importador más lo propio.
type filaDeProducto map[string]string

// leerFilasDeProductos toma las filas o el CSV.
func leerFilasDeProductos(args map[string]any) ([]filaDeProducto, error) {
	var out []filaDeProducto
	if lista, ok := args["filas"].([]any); ok && len(lista) > 0 {
		for _, x := range lista {
			m, ok := x.(map[string]any)
			if !ok {
				return nil, errorParaClaude("Cada fila es un objeto.")
			}
			f := filaDeProducto{}
			for k, v := range m {
				if k == "fracciones" {
					if l, ok := v.([]any); ok {
						var fs []string
						for _, y := range l {
							if t, ok := y.(string); ok {
								fs = append(fs, t)
							}
						}
						f[k] = strings.Join(fs, ",")
					}
					continue
				}
				if t, ok := valorDeParametro(v); ok {
					f[k] = strings.TrimSpace(t)
				}
			}
			out = append(out, f)
		}
	} else if texto := textoDe(args, "csv"); texto != "" {
		r := csv.NewReader(strings.NewReader(texto))
		r.FieldsPerRecord = -1
		r.TrimLeadingSpace = true
		if strings.Count(strings.SplitN(texto, "\n", 2)[0], ";") > strings.Count(strings.SplitN(texto, "\n", 2)[0], ",") {
			r.Comma = ';'
		}
		filas, err := r.ReadAll()
		if err != nil || len(filas) < 2 {
			return nil, errorParaClaude("El CSV no se puede leer o no trae filas.")
		}
		var enc []string
		for _, h := range filas[0] {
			enc = append(enc, columnaDe(h))
		}
		for _, fila := range filas[1:] {
			f := filaDeProducto{}
			for i, v := range fila {
				if i < len(enc) && enc[i] != "" && strings.TrimSpace(v) != "" {
					f[enc[i]] = strings.TrimSpace(v)
				}
			}
			if len(f) > 0 {
				out = append(out, f)
			}
		}
	}
	if len(out) == 0 {
		return nil, errorParaClaude("Mandá las filas (o el CSV).")
	}
	if len(out) > TopeProductos {
		return nil, errorParaClaude(fmt.Sprintf("Son %d filas: el tope es %d por vez.", len(out), TopeProductos))
	}
	return out, nil
}

// columnaDe pasa un encabezado del CSV a la clave de la fila.
func columnaDe(h string) string {
	h = strings.TrimSpace(h)
	for k := range columnasDeProductos {
		if strings.EqualFold(k, h) {
			return k
		}
	}
	for _, k := range columnasPropias {
		if strings.EqualFold(k, h) {
			return k
		}
	}
	return ""
}

// actualDeLaMedida es lo que tiene hoy una medida, con los nombres de los
// campos del importador.
func actualDeLaMedida(ctx context.Context, tx pgx.Tx, sku string) (map[string]string, error) {
	var nombre, categoria, label, unidad, alicuota string
	var marca, desc, largo, ancho, espesor, color, material, term, calidad, cb, libre, pg, pp, costo *string
	err := tx.QueryRow(ctx, `SELECT p.name, c.name, v.label, p.unit::text, p.alicuota_iva::text, p.brand, p.description,
		  v.largo_mm::text, v.ancho_mm::text, v.espesor_exacto_mm::text, v.color, v.material, v.terminacion, v.calidad, v.codigo_barras, v.valor_libre,
		  (SELECT i.price::text FROM price_list_items i JOIN price_lists l ON l.id = i.price_list_id WHERE i.variant_id = v.id AND l.is_default LIMIT 1),
		  (SELECT i.price::text FROM price_list_items i JOIN price_lists l ON l.id = i.price_list_id WHERE i.variant_id = v.id AND l.slug = 'profesional' LIMIT 1),
		  (SELECT costo_promedio::text FROM variant_costs WHERE variant_id = v.id)
		FROM product_variants v JOIN products p ON p.id = v.product_id JOIN categories c ON c.id = p.category_id
		WHERE upper(trim(v.sku)) = upper($1) LIMIT 1`, sku).
		Scan(&nombre, &categoria, &label, &unidad, &alicuota, &marca, &desc, &largo, &ancho, &espesor, &color, &material, &term, &calidad, &cb, &libre, &pg, &pp, &costo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	return map[string]string{"nombre": nombre, "categoria": categoria, "medida": label, "unidad": unidad, "alicuotaIva": alicuota,
		"marca": v(marca), "descripcion": v(desc), "largoMm": v(largo), "anchoMm": v(ancho), "espesorMm": v(espesor), "color": v(color),
		"material": v(material), "terminacion": v(term), "calidad": v(calidad), "codigoBarras": v(cb), "valorLibre": v(libre),
		"precioGeneral": v(pg), "precioProfesional": v(pp), "costo": v(costo)}, nil
}

// iguales compara como lo ve la persona: «84500» y «84500.00» son lo mismo.
func iguales(a, b string) bool {
	if a == b {
		return true
	}
	x, e1 := strconv.ParseFloat(strings.ReplaceAll(a, ",", "."), 64)
	y, e2 := strconv.ParseFloat(strings.ReplaceAll(b, ",", "."), 64)
	return e1 == nil && e2 == nil && x == y
}

// Los campos del importador que la corrección no cambia en el producto ya
// creado (solo al darlo de alta): se avisan.
var soloEnElAlta = []string{"marca", "descripcion", "unidad", "alicuotaIva"}

type vistaDeProductos struct {
	Campos    []string           `json:"campos"`
	Filas     [][]string         `json:"filas"`
	Stock     [][]string         `json:"stock"`
	Fotos     []fotoslote.Pedido `json:"fotos"`
	Partidas  map[string]string  `json:"partidas"` // código → fracciones («-» entera)
	Rubros    bool               `json:"crearRubros"`
	Etiquetas []string           `json:"resumen"`
}

func productosVistaPrevia(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, _, err := exigir(ctx, a, "/admin/productos")
	if err != nil {
		return nil, err
	}
	if s.migracion == nil {
		return nil, errorParaClaude("La carga de productos no está configurada en este servidor.")
	}
	filas, err := leerFilasDeProductos(args)
	if err != nil {
		return nil, err
	}
	crearRubros, _ := args["crearRubros"].(bool)
	precios := ses.Tiene(roles.QuienEntra("/admin/precios")...)
	ent, _ := migracion.DefinicionDe("productos")
	campos := []string{}
	for _, c := range ent.Campos {
		campos = append(campos, c.Clave)
	}
	mapeo := migracion.Mapeo{}
	for i, c := range campos {
		mapeo[c] = i
	}

	type alta struct {
		Fila     int    `json:"fila"`
		Codigo   string `json:"codigo"`
		Producto string `json:"producto"`
		Medida   string `json:"medida,omitempty"`
		Rubro    string `json:"rubro"`
		Precio   string `json:"precio,omitempty"`
	}
	type cambio struct {
		Campo   string `json:"campo"`
		Antes   string `json:"antes"`
		Despues string `json:"despues"`
	}
	type correccion struct {
		Fila     int      `json:"fila"`
		Codigo   string   `json:"codigo"`
		Producto string   `json:"producto"`
		Cambios  []cambio `json:"cambios"`
		Avisos   []string `json:"avisos,omitempty"`
	}
	type conError struct {
		Fila    int      `json:"fila"`
		Codigo  string   `json:"codigo"`
		Errores []string `json:"errores"`
	}
	var altas []alta
	var correcciones []correccion
	var errores []conError
	sinCambios := 0
	v := vistaDeProductos{Campos: campos, Partidas: map[string]string{}, Rubros: crearRubros}
	vistos := map[string]int{}
	rubros := map[string]bool{}

	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		filasCat, err := tx.Query(ctx, `SELECT name, slug FROM categories`)
		if err != nil {
			return err
		}
		for filasCat.Next() {
			var n, sl string
			if err := filasCat.Scan(&n, &sl); err != nil {
				return err
			}
			rubros[productos.GenerarSlug(n)], rubros[sl] = true, true
		}
		filasCat.Close()
		for i, f := range filas {
			n := i + 1
			d := map[string]string{}
			for k, val := range f {
				if c, ok := columnasDeProductos[k]; ok {
					d[c] = val
				}
			}
			codigo := d["sku"]
			var errs, avisos []string
			if codigo == "" {
				errores = append(errores, conError{Fila: n, Errores: []string{"Falta el código."}})
				continue
			}
			clave := strings.ToUpper(codigo)
			if previa, ok := vistos[clave]; ok {
				errores = append(errores, conError{Fila: n, Codigo: codigo, Errores: []string{fmt.Sprintf("El código %s ya está en la fila %d.", codigo, previa)}})
				continue
			}
			vistos[clave] = n
			if !precios {
				for _, c := range camposConPlata {
					if d[c] != "" {
						errs = append(errs, "Tu puesto no carga precios ni costos (eso es de Precios): sacá precio, precioProfesional y costo.")
						break
					}
				}
			}
			actual, err := actualDeLaMedida(ctx, tx, codigo)
			if err != nil {
				return err
			}
			if actual != nil {
				d["sku"] = codigo
				for _, c := range campos {
					if _, dicho := d[c]; !dicho && actual[c] != "" && c != "costo" && c != "precioGeneral" && c != "precioProfesional" {
						d[c] = actual[c]
					}
				}
			} else {
				if d["nombre"] == "" {
					errs = append(errs, "Es un alta: falta el nombre.")
				}
				if d["categoria"] == "" {
					errs = append(errs, "Es un alta: falta el rubro (categoria).")
				}
			}
			if r := d["categoria"]; r != "" && !rubros[productos.GenerarSlug(r)] && !crearRubros {
				errs = append(errs, "El rubro «"+r+"» no existe. Usá uno del panel (herramienta categorias) o pedí crearRubros=true.")
			}
			if f["sucursal"] == "" && f["stock"] != "" {
				errs = append(errs, "El stock va con su sucursal.")
			}
			if u := f["fotoUrl"]; u != "" && !strings.HasPrefix(strings.ToLower(u), "https://") {
				errs = append(errs, "La foto tiene que ser un link https.")
			}
			partida := strings.EqualFold(f["ventaPartida"], "true")
			if partida || f["fracciones"] != "" {
				unidad := d["unidad"]
				if unidad == "" && actual == nil {
					unidad = "unidad"
				}
				if !strings.EqualFold(unidad, "placa") {
					errs = append(errs, "Solo una placa se vende partida (la unidad tiene que ser placa).")
				} else {
					fr := []string{}
					for _, x := range strings.Split(f["fracciones"], ",") {
						if x = strings.TrimSpace(x); slices.Contains(productos.FraccionesQueSeVenden, x) && !slices.Contains(fr, x) {
							fr = append(fr, x)
						}
					}
					if len(fr) == 0 || !slices.Contains(fr, "1/2") {
						fr = append([]string{"1/2"}, fr...)
					}
					v.Partidas[codigo] = strings.Join(fr, ",")
				}
			} else if strings.EqualFold(f["ventaPartida"], "false") {
				v.Partidas[codigo] = "-"
			}
			// La validación del importador (números, unidad, IVA, códigos).
			fila := make([]string, len(campos))
			for j, c := range campos {
				fila[j] = d[c]
			}
			norm := migracion.NormalizarFilas(ent, mapeo, [][]string{fila})[0]
			errs = append(errs, norm.Errores...)
			avisos = append(avisos, norm.Avisos...)
			if len(errs) > 0 {
				errores = append(errores, conError{Fila: n, Codigo: codigo, Errores: errs})
				continue
			}
			v.Filas = append(v.Filas, fila)
			if f["stock"] != "" {
				v.Stock = append(v.Stock, []string{codigo, f["sucursal"], f["stock"]})
			}
			if u := f["fotoUrl"]; u != "" {
				v.Fotos = append(v.Fotos, fotoslote.Pedido{Producto: codigo, URL: u, Modo: fotoslote.Sumar})
			}
			if actual == nil {
				altas = append(altas, alta{Fila: n, Codigo: codigo, Producto: d["nombre"], Medida: d["medida"], Rubro: d["categoria"], Precio: d["precioGeneral"]})
				continue
			}
			c := correccion{Fila: n, Codigo: codigo, Producto: actual["nombre"], Avisos: avisos}
			for _, campo := range campos {
				if campo == "sku" {
					continue
				}
				nuevo := d[campo]
				if nuevo == "" || iguales(nuevo, actual[campo]) {
					continue
				}
				if slices.Contains(soloEnElAlta, campo) {
					c.Avisos = append(c.Avisos, campo+": se cambia desde la ficha del producto, no desde la carga.")
					continue
				}
				c.Cambios = append(c.Cambios, cambio{Campo: campo, Antes: actual[campo], Despues: nuevo})
			}
			if f["stock"] != "" {
				c.Cambios = append(c.Cambios, cambio{Campo: "stock en " + f["sucursal"], Antes: "", Despues: f["stock"]})
			}
			if p, ok := v.Partidas[codigo]; ok {
				c.Cambios = append(c.Cambios, cambio{Campo: "venta partida", Despues: p})
			}
			if len(c.Cambios) == 0 && f["fotoUrl"] == "" {
				sinCambios++
				continue
			}
			correcciones = append(correcciones, c)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"resumen": map[string]int{"filas": len(filas), "altas": len(altas), "correcciones": len(correcciones), "sinCambios": sinCambios,
			"conError": len(errores), "fotosPorLink": len(v.Fotos), "stockInicial": len(v.Stock)},
		"altas": altas, "correcciones": correcciones, "errores": errores,
	}
	if len(altas)+len(correcciones) == 0 {
		out["siguientePaso"] = "No hay nada para aplicar. Corregí las filas con error y volvé a pedir la vista previa."
		return out, nil
	}
	id, vence, err := s.guardarVista(ctx, a, "productos", v)
	if err != nil {
		return nil, err
	}
	out["vistaPreviaId"] = id
	out["vence"] = vence.Format("15:04")
	out["siguientePaso"] = "Mostrale las altas, los cambios y los errores a la persona. Las filas con error no se aplican. Solo si dice que sí, llamá productos_confirmar con este vistaPreviaId."
	return out, nil
}

func productosConfirmar(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, _, err := exigir(ctx, a, "/admin/productos")
	if err != nil {
		return nil, err
	}
	if s.migracion == nil {
		return nil, errorParaClaude("La carga de productos no está configurada en este servidor.")
	}
	id := textoDe(args, "vistaPreviaId")
	var v vistaDeProductos
	if err := s.tomarVista(ctx, a, "productos", id, &v); err != nil {
		return nil, err
	}
	// El rubro nuevo lo crea el importador; si no se pidió, el que apareció
	// entre la vista previa y el confirmar ya existe o la fila se cae.
	ent, _ := migracion.DefinicionDe("productos")
	mapeo := migracion.Mapeo{}
	for i, c := range v.Campos {
		mapeo[c] = i
	}
	corrida, err := s.migracion.Iniciar(ctx, ses, migracion.PedidoDeCorrida{Entidad: "productos", Archivo: "Claude (" + nombreDeApp(a.App) + ")",
		Codificacion: "utf-8", Mapeo: mapeo, FilasTotales: len(v.Filas)})
	if err != nil {
		return nil, err
	}
	lote, err := s.migracion.Lote(ctx, ses, corrida, ent, mapeo, v.Filas)
	if err != nil {
		s.devolverVista(ctx, id)
		return nil, err
	}
	if lote.Error != "" {
		s.devolverVista(ctx, id)
		return nil, errorParaClaude(lote.Error)
	}
	if _, err := s.migracion.Cerrar(ctx, ses, corrida, ent, mapeo, v.Filas); err != nil {
		s.log.Warn("conector: cerrar la corrida de productos", "error", err)
	}
	out := map[string]any{"creados": lote.Creados, "actualizados": lote.Actualizados, "rechazados": lote.Rechazos, "fotosDeLaBiblioteca": lote.Fotos}
	// La venta partida de las placas, con la regla del alta.
	partidas := 0
	for codigo, fr := range v.Partidas {
		forma, lista := "entera_o_media", strings.Split(fr, ",")
		if fr == "-" {
			forma, lista = "entera", []string{}
		}
		t, err := s.pool.Exec(ctx, `UPDATE products p SET forma_de_venta = $2::forma_de_venta, fracciones = $3, updated_at = now()
			FROM product_variants v WHERE v.product_id = p.id AND upper(trim(v.sku)) = upper($1) AND p.unit = 'placa'`, codigo, forma, lista)
		if err != nil {
			return nil, err
		}
		partidas += int(t.RowsAffected())
	}
	if partidas > 0 {
		out["ventaPartida"] = partidas
	}
	if len(v.Stock) > 0 {
		est, _ := migracion.DefinicionDe("stock")
		ms := migracion.Mapeo{"sku": 0, "sucursal": 1, "cantidad": 2}
		cs, err := s.migracion.Iniciar(ctx, ses, migracion.PedidoDeCorrida{Entidad: "stock", Archivo: "Claude (" + nombreDeApp(a.App) + ")",
			Codificacion: "utf-8", Mapeo: ms, FilasTotales: len(v.Stock)})
		if err == nil {
			st, err2 := s.migracion.Lote(ctx, ses, cs, est, ms, v.Stock)
			if err2 == nil {
				_, _ = s.migracion.Cerrar(ctx, ses, cs, est, ms, v.Stock)
				out["stock"] = map[string]any{"cargados": st.Creados + st.Actualizados, "error": st.Error, "rechazados": rechazosDe(st)}
			} else {
				out["stock"] = map[string]any{"error": "No se pudo cargar el stock."}
			}
		}
	}
	s.despuesDeCargarProductos(ctx)
	if len(v.Fotos) > 0 && s.fotos != nil {
		fotos, err := s.vistaDeFotos(ctx, a, "productos", v.Fotos)
		if err == nil {
			d := fotos.datos.(map[string]any)
			d["productos"] = out
			d["siguientePaso"] = "Los productos ya quedaron. Las fotos por link esperan: mirá las miniaturas y, si la persona dice que sí, llamá fotos_en_lote_confirmar con el loteId."
			return fotos, nil
		}
		out["fotos"] = "No se pudieron preparar las fotos: " + err.Error()
	}
	return out, nil
}

func rechazosDe(l migracion.LoteAplicado) []migracion.Rechazo {
	if l.Resultado == nil {
		return nil
	}
	return l.Rechazos
}

func (s *Servicio) despuesDeCargarProductos(ctx context.Context) {
	if err := revalidar.Encolar(context.WithoutCancel(ctx), s.q, revalidar.Aviso{Etiquetas: []string{"catalogo"},
		Rutas: []string{"/admin/productos", "/admin/precios"}}); err != nil {
		s.log.Warn("conector: revalidar el catálogo", "error", err)
	}
}
