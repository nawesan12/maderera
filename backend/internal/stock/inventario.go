package stock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/catalogo"
	"mjbj/internal/faltantes"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
)

// El inventario anual, entre varios (casos de la tercera tanda, 57). Se abre
// uno por sucursal con sus sectores («Placas», «Tirantería», «Ferretería»);
// cada persona elige su sector en el teléfono y anota lo que ve en el
// estante. Lo contado de una medida es la suma de los sectores. Al cerrar se
// ven las diferencias contra el galpón del sistema y el stock se ajusta de
// una sola vez, en una transacción, con un movimiento por medida que dice el
// número del inventario. Lo que no se contó queda como está.
//
// El galpón es el de AjustarCon: el físico menos lo que va en el camión de
// un pedido «en camino» sin remito (H166). Lo contado y lo que se ajusta se
// calculan con los candados del stock tomados, en el mismo orden que la
// venta.
//
// Cada conteo guarda el galpón que decía el sistema al contar
// (galpon_al_contar, 01360), y el cierre ajusta lo que se vio entonces:
// contado − galpón al contar, sobre el stock de ahora. Comparaba contra el
// galpón del cierre, y lo que salía con un remito entre el conteo y el
// cierre (un inventario anual dura el día entero) volvía a sumarse: el
// estante contado ya no era el de ahora (recorrido de stock, 31/12). De una
// medida contada en varios sectores vale la foto del último conteo.

// SectorDelInventario es un sector con cuánto se contó.
type SectorDelInventario struct {
	ID           string     `json:"id"`
	Nombre       string     `json:"nombre"`
	Medidas      int        `json:"medidas"`
	TerminadoAt  *time.Time `json:"terminadoAt"`
	TerminadoPor *string    `json:"terminadoPor"`
	// Quienes son los que contaron ahí.
	Quienes []string `json:"quienes"`
}

// Inventario es uno abierto o cerrado.
type Inventario struct {
	ID         string                `json:"id"`
	Numero     string                `json:"numero"`
	SucursalID string                `json:"sucursalId"`
	Sucursal   string                `json:"sucursal"`
	Estado     string                `json:"estado"`
	Quien      *string               `json:"quien"`
	CreatedAt  time.Time             `json:"createdAt"`
	CerradoAt  *time.Time            `json:"cerradoAt"`
	CerradoPor *string               `json:"cerradoPor"`
	Ajustes    *int32                `json:"ajustes"`
	Medidas    int                   `json:"medidas"`
	Sectores   []SectorDelInventario `json:"sectores"`
}

// ConteoDelSector es una medida contada en un sector.
type ConteoDelSector struct {
	VariantID string    `json:"variantId"`
	Producto  string    `json:"producto"`
	Medida    string    `json:"medida"`
	SKU       string    `json:"sku"`
	Unidad    string    `json:"unidad"`
	Cantidad  float64   `json:"cantidad"`
	Quien     *string   `json:"quien"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// DiferenciaDeInventario es una medida contada contra el galpón.
type DiferenciaDeInventario struct {
	VariantID  string  `json:"variantId"`
	Producto   string  `json:"producto"`
	Medida     string  `json:"medida"`
	SKU        string  `json:"sku"`
	Unidad     string  `json:"unidad"`
	Sistema    float64 `json:"sistema"`
	Contado    float64 `json:"contado"`
	Diferencia float64 `json:"diferencia"`
	// Sectores dice dónde se contó, «Placas 12 · Depósito 3».
	Sectores string `json:"sectores"`
}

// DiferenciasDeInventario es lo que se ve antes de cerrar.
type DiferenciasDeInventario struct {
	Filas     []DiferenciaDeInventario `json:"filas"`
	Contadas  int                      `json:"contadas"`
	Coinciden int                      `json:"coinciden"`
	// SinContar son las medidas con stock en la sucursal que nadie contó:
	// quedan como están.
	SinContar int `json:"sinContar"`
}

const maxSectores = 30

// enRepartoSinRemito es lo reservado de pedidos «en camino» sin remito de
// envío: sigue en el físico del sistema y no en el estante (AjustarCon).
const enRepartoSinRemito = `coalesce((SELECT sum(r.cantidad) FROM stock_reservations r JOIN orders o ON o.id = r.order_id
	WHERE r.estado = 'activa' AND o.estado = 'en-camino' AND r.variant_id = %s AND r.branch_id = %s
	  AND NOT EXISTS (SELECT 1 FROM deliveries d WHERE d.order_id = o.id AND d.tipo = 'envio' AND d.estado <> 'anulada')), 0)`

func inventarioInvalido(campo, m string) error {
	return plataforma.Invalido(map[string]string{campo: m})
}

// AbrirInventario abre uno en la sucursal (por id) con esos sectores.
func (s *Servicio) AbrirInventario(ctx context.Context, ses *auth.Sesion, sucursal string, sectores []string) (Inventario, error) {
	var limpios []string
	vistos := map[string]bool{}
	for _, n := range sectores {
		n = strings.Join(strings.Fields(n), " ")
		if n == "" || vistos[strings.ToLower(n)] {
			continue
		}
		if plataforma.LargoJS(n) > 60 {
			return Inventario{}, inventarioInvalido("sectores", "«"+n+"» es muy largo: hasta 60 letras.")
		}
		vistos[strings.ToLower(n)] = true
		limpios = append(limpios, n)
	}
	if len(limpios) == 0 {
		return Inventario{}, inventarioInvalido("sectores", "Poné al menos un sector: «Placas», «Tirantería»…")
	}
	if len(limpios) > maxSectores {
		return Inventario{}, inventarioInvalido("sectores", "Son muchos sectores: hasta "+strconv.Itoa(maxSectores)+".")
	}
	if !plataforma.UUIDValido(sucursal) {
		return Inventario{}, inventarioInvalido("sucursalId", "Elegí la sucursal.")
	}
	var id, nombre string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT name FROM branches WHERE id = $1 AND active`, sucursal).Scan(&nombre); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return inventarioInvalido("sucursalId", "Elegí la sucursal.")
			}
			return err
		}
		// La numeración, de a uno: INV-0001, INV-0002.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('inventarios-numero'))`); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int + 1 FROM inventarios`).Scan(&n); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO inventarios (numero, branch_id, created_by_user_id) VALUES ($1, $2, $3) RETURNING id::text`,
			fmt.Sprintf("INV-%04d", n), sucursal, ses.UserID).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return inventarioInvalido("sucursalId", "Ya hay un inventario abierto en "+nombre+": seguí con ese o cerralo.")
		}
		if err != nil {
			return err
		}
		for i, n := range limpios {
			if _, err := tx.Exec(ctx, `INSERT INTO inventario_sectores (inventario_id, nombre, orden) VALUES ($1, $2, $3)`, id, n, i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Inventario{}, err
	}
	inv, err := s.VerInventario(ctx, id)
	if err == nil {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "inventario", id,
			"Abrió el inventario "+inv.Numero+" de "+nombre+" con "+strconv.Itoa(len(limpios))+" sector"+pluralEs(len(limpios))+": "+strings.Join(limpios, ", "), nil)
	}
	return inv, err
}

func pluralEs(n int) string {
	if n == 1 {
		return ""
	}
	return "es"
}

// SumarSector agrega un sector a un inventario abierto.
func (s *Servicio) SumarSector(ctx context.Context, ses *auth.Sesion, inventario, nombre string) error {
	nombre = strings.Join(strings.Fields(nombre), " ")
	if nombre == "" {
		return inventarioInvalido("nombre", "Poné el nombre del sector.")
	}
	if plataforma.LargoJS(nombre) > 60 {
		return inventarioInvalido("nombre", "Es muy largo: hasta 60 letras.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := abierto(ctx, tx, inventario, "FOR UPDATE"); err != nil {
			return err
		}
		var cuantos int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM inventario_sectores WHERE inventario_id = $1`, inventario).Scan(&cuantos); err != nil {
			return err
		}
		if cuantos >= maxSectores {
			return inventarioInvalido("nombre", "Son muchos sectores: hasta "+strconv.Itoa(maxSectores)+".")
		}
		var ya bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inventario_sectores WHERE inventario_id = $1 AND lower(nombre) = lower($2))`,
			inventario, nombre).Scan(&ya); err != nil {
			return err
		}
		if ya {
			return inventarioInvalido("nombre", "Ya hay un sector «"+nombre+"».")
		}
		_, err := tx.Exec(ctx, `INSERT INTO inventario_sectores (inventario_id, nombre, orden) VALUES ($1, $2, $3)`, inventario, nombre, cuantos)
		return err
	})
}

// abierto lee el inventario con el candado pedido y dice el número; falla
// si no está abierto.
func abierto(ctx context.Context, tx pgx.Tx, id, candado string) (string, error) {
	if !plataforma.UUIDValido(id) {
		return "", plataforma.NuevoProblema(404, "Ese inventario no existe.")
	}
	var numero, estado string
	err := tx.QueryRow(ctx, `SELECT numero, estado FROM inventarios WHERE id = $1 `+candado, id).Scan(&numero, &estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Ese inventario no existe.")
	}
	if err != nil {
		return "", err
	}
	switch estado {
	case "cerrado":
		return "", inventarioInvalido("inventario", numero+" ya se cerró: el stock ya se ajustó.")
	case "anulado":
		return "", inventarioInvalido("inventario", numero+" se anuló.")
	}
	return numero, nil
}

const columnasDelInventario = `i.id::text, i.numero, i.branch_id::text, b.name, i.estado, u.name, i.created_at, i.cerrado_at, c.name, i.ajustes,
	(SELECT count(DISTINCT variant_id)::int FROM inventario_conteos k WHERE k.inventario_id = i.id)`

func leerInventario(r pgx.Row) (Inventario, error) {
	var i Inventario
	err := r.Scan(&i.ID, &i.Numero, &i.SucursalID, &i.Sucursal, &i.Estado, &i.Quien, &i.CreatedAt, &i.CerradoAt, &i.CerradoPor, &i.Ajustes, &i.Medidas)
	return i, err
}

// Inventarios son los abiertos y los últimos cerrados.
func (s *Servicio) Inventarios(ctx context.Context) ([]Inventario, error) {
	filas, err := s.pool.Query(ctx, `SELECT `+columnasDelInventario+`
		FROM inventarios i JOIN branches b ON b.id = i.branch_id
		LEFT JOIN "user" u ON u.id = i.created_by_user_id LEFT JOIN "user" c ON c.id = i.cerrado_por
		ORDER BY (i.estado = 'abierto') DESC, i.created_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (Inventario, error) { return leerInventario(r) })
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Estado == "abierto" {
			if out[i].Sectores, err = s.sectores(ctx, out[i].ID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// VerInventario es uno, con sus sectores.
func (s *Servicio) VerInventario(ctx context.Context, id string) (Inventario, error) {
	if !plataforma.UUIDValido(id) {
		return Inventario{}, plataforma.NuevoProblema(404, "Ese inventario no existe.")
	}
	inv, err := leerInventario(s.pool.QueryRow(ctx, `SELECT `+columnasDelInventario+`
		FROM inventarios i JOIN branches b ON b.id = i.branch_id
		LEFT JOIN "user" u ON u.id = i.created_by_user_id LEFT JOIN "user" c ON c.id = i.cerrado_por
		WHERE i.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Inventario{}, plataforma.NuevoProblema(404, "Ese inventario no existe.")
	}
	if err != nil {
		return Inventario{}, err
	}
	inv.Sectores, err = s.sectores(ctx, id)
	return inv, err
}

func (s *Servicio) sectores(ctx context.Context, inventario string) ([]SectorDelInventario, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT x.id::text, x.nombre, (SELECT count(*)::int FROM inventario_conteos k WHERE k.sector_id = x.id), x.terminado_at, t.name,
		       coalesce((SELECT array_agg(DISTINCT u.name ORDER BY u.name) FROM inventario_conteos k JOIN "user" u ON u.id = k.contado_por
		                 WHERE k.sector_id = x.id), '{}')
		FROM inventario_sectores x LEFT JOIN "user" t ON t.id = x.terminado_por
		WHERE x.inventario_id = $1 ORDER BY x.orden, x.nombre`, inventario)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowToStructByPos[SectorDelInventario])
}

// ConteosDelSector es lo contado en un sector, lo último primero.
func (s *Servicio) ConteosDelSector(ctx context.Context, inventario, sector string) ([]ConteoDelSector, error) {
	if !plataforma.UUIDValido(inventario) || !plataforma.UUIDValido(sector) {
		return nil, plataforma.NuevoProblema(404, "Ese sector no existe.")
	}
	filas, err := s.pool.Query(ctx, `
		SELECT k.variant_id::text, p.name, v.label, v.sku, p.unit::text, k.cantidad::float8, u.name, k.updated_at
		FROM inventario_conteos k JOIN product_variants v ON v.id = k.variant_id JOIN products p ON p.id = v.product_id
		LEFT JOIN "user" u ON u.id = k.contado_por
		WHERE k.inventario_id = $1 AND k.sector_id = $2 ORDER BY k.updated_at DESC`, inventario, sector)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowToStructByPos[ConteoDelSector])
}

// Contar anota lo que hay de una medida en un sector. Lo contado reemplaza
// lo anterior de ese sector (corregir es volver a contar); nil lo saca.
func (s *Servicio) Contar(ctx context.Context, ses *auth.Sesion, inventario, sector, variante string, cantidad *float64) (string, error) {
	if !plataforma.UUIDValido(sector) || !plataforma.UUIDValido(variante) {
		return "", inventarioInvalido("variantId", "Elegí el producto.")
	}
	if cantidad != nil {
		c := Cantidad(*cantidad)
		if c < 0 {
			return "", inventarioInvalido("cantidad", "La cantidad no puede ser negativa.")
		}
		if c > 1e9 {
			return "", inventarioInvalido("cantidad", "Esa cantidad es demasiado grande.")
		}
		if err := s.revisarCantidad(ctx, variante, c); err != nil {
			return "", err
		}
		cantidad = &c
	}
	var producto string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// FOR SHARE: muchos cuentan a la vez y el cierre (FOR UPDATE) espera
		// a que terminen, y después de cerrado nadie suma.
		if _, err := abierto(ctx, tx, inventario, "FOR SHARE"); err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inventario_sectores WHERE id = $1 AND inventario_id = $2)`, sector, inventario).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return inventarioInvalido("sectorId", "Ese sector no es de este inventario.")
		}
		if err := tx.QueryRow(ctx, `SELECT p.name || CASE WHEN v.label <> '' AND v.label <> p.name THEN ' ' || v.label ELSE '' END
			FROM product_variants v JOIN products p ON p.id = v.product_id WHERE v.id = $1`, variante).Scan(&producto); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return inventarioInvalido("variantId", "No se encontró el producto.")
			}
			return err
		}
		if cantidad == nil {
			_, err := tx.Exec(ctx, `DELETE FROM inventario_conteos WHERE sector_id = $1 AND variant_id = $2`, sector, variante)
			return err
		}
		// Con el galpón de este momento: es contra lo que se compara al cerrar.
		_, err := tx.Exec(ctx, `INSERT INTO inventario_conteos (inventario_id, sector_id, variant_id, cantidad, contado_por, galpon_al_contar)
			VALUES ($1, $2, $3, $4::numeric, $5,
			        (SELECT coalesce((SELECT qty FROM inventory WHERE variant_id = $3 AND branch_id = i.branch_id), 0) - `+
			fmt.Sprintf(enRepartoSinRemito, "$3", "i.branch_id")+` FROM inventarios i WHERE i.id = $1))
			ON CONFLICT (sector_id, variant_id) DO UPDATE SET cantidad = excluded.cantidad, contado_por = excluded.contado_por,
			  galpon_al_contar = excluded.galpon_al_contar, updated_at = now()`,
			inventario, sector, variante, jsmath.Texto(*cantidad), ses.UserID)
		return err
	})
	if err != nil {
		return "", err
	}
	if cantidad == nil {
		return producto + ": sacado de este sector.", nil
	}
	return producto + ": " + formato.Cantidad(*cantidad) + ".", nil
}

// TerminarSector marca el sector como contado (o lo vuelve a abrir).
func (s *Servicio) TerminarSector(ctx context.Context, ses *auth.Sesion, inventario, sector string, terminado bool) error {
	if !plataforma.UUIDValido(sector) {
		return plataforma.NuevoProblema(404, "Ese sector no existe.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := abierto(ctx, tx, inventario, "FOR SHARE"); err != nil {
			return err
		}
		var t pgconn.CommandTag
		var err error
		if terminado {
			t, err = tx.Exec(ctx, `UPDATE inventario_sectores SET terminado_at = now(), terminado_por = $3 WHERE id = $1 AND inventario_id = $2`,
				sector, inventario, ses.UserID)
		} else {
			t, err = tx.Exec(ctx, `UPDATE inventario_sectores SET terminado_at = NULL, terminado_por = NULL WHERE id = $1 AND inventario_id = $2`,
				sector, inventario)
		}
		if err == nil && t.RowsAffected() == 0 {
			return plataforma.NuevoProblema(404, "Ese sector no existe.")
		}
		return err
	})
}

// consultaDiferencias es lo contado por medida (sumando los sectores) contra
// el galpón de la sucursal.
var consultaDiferencias = `
	WITH contado AS (
	  SELECT k.variant_id, sum(k.cantidad)::float8 AS cantidad,
	         string_agg(x.nombre || ' ' || trim_scale(k.cantidad)::text, ' · ' ORDER BY x.orden, x.nombre) AS sectores,
	         (array_agg(k.galpon_al_contar ORDER BY k.updated_at DESC, k.id DESC))[1] AS foto
	  FROM inventario_conteos k JOIN inventario_sectores x ON x.id = k.sector_id
	  WHERE k.inventario_id = $1 GROUP BY k.variant_id
	)
	SELECT c.variant_id::text, p.name, v.label, v.sku, p.unit::text,
	       coalesce(c.foto, coalesce(inv.qty, 0) - ` + fmt.Sprintf(enRepartoSinRemito, "c.variant_id", "$2") + `)::float8, c.cantidad, c.sectores
	FROM contado c JOIN product_variants v ON v.id = c.variant_id JOIN products p ON p.id = v.product_id
	LEFT JOIN inventory inv ON inv.variant_id = c.variant_id AND inv.branch_id = $2
	ORDER BY p.name, v.label`

// Diferencias es lo que se ve antes de cerrar: cada medida contada contra el
// galpón, las que no coinciden primero, y cuántas con stock nadie contó.
func (s *Servicio) Diferencias(ctx context.Context, inventario string) (DiferenciasDeInventario, error) {
	inv, err := s.VerInventario(ctx, inventario)
	if err != nil {
		return DiferenciasDeInventario{}, err
	}
	filas, err := s.pool.Query(ctx, consultaDiferencias, inventario, inv.SucursalID)
	if err != nil {
		return DiferenciasDeInventario{}, err
	}
	out := DiferenciasDeInventario{Filas: []DiferenciaDeInventario{}}
	todas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (DiferenciaDeInventario, error) {
		var d DiferenciaDeInventario
		err := r.Scan(&d.VariantID, &d.Producto, &d.Medida, &d.SKU, &d.Unidad, &d.Sistema, &d.Contado, &d.Sectores)
		d.Sistema, d.Contado = Cantidad(d.Sistema), Cantidad(d.Contado)
		d.Diferencia = Cantidad(d.Contado - d.Sistema)
		return d, err
	})
	if err != nil {
		return out, err
	}
	out.Contadas = len(todas)
	for _, d := range todas {
		if d.Diferencia == 0 {
			out.Coinciden++
		}
	}
	// Las que no coinciden primero, la diferencia más grande arriba.
	sort.SliceStable(todas, func(a, b int) bool {
		da, db := todas[a].Diferencia != 0, todas[b].Diferencia != 0
		if da != db {
			return da
		}
		return abs(todas[a].Diferencia) > abs(todas[b].Diferencia)
	})
	out.Filas = todas
	err = s.pool.QueryRow(ctx, `SELECT count(*)::int FROM inventory i JOIN product_variants v ON v.id = i.variant_id
		WHERE i.branch_id = $2 AND i.qty <> 0 AND v.active
		  AND NOT EXISTS (SELECT 1 FROM inventario_conteos k WHERE k.inventario_id = $1 AND k.variant_id = i.variant_id)`,
		inventario, inv.SucursalID).Scan(&out.SinContar)
	return out, err
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// CerrarInventario ajusta el stock de una sola vez: cada medida contada
// queda en lo que se contó (más lo que va en el camión), con un movimiento
// «Inventario INV-…» y su costo, y el inventario queda cerrado. Dos cierres a
// la vez ajustan una vez: el segundo encuentra el inventario cerrado.
func (s *Servicio) CerrarInventario(ctx context.Context, ses *auth.Sesion, inventario string) (string, error) {
	var numero, sucursal, nombreSucursal string
	ajustes, medidas := 0, 0
	var subio, bajo float64
	err := plataforma.EnTransaccion(ctx, s.pool, func(tx pgx.Tx) error {
		ajustes, medidas, subio, bajo = 0, 0, 0, 0 // reintento (40P01): de cero
		var err error
		if numero, err = abierto(ctx, tx, inventario, "FOR UPDATE"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT i.branch_id::text, b.name FROM inventarios i JOIN branches b ON b.id = i.branch_id WHERE i.id = $1`,
			inventario).Scan(&sucursal, &nombreSucursal); err != nil {
			return err
		}
		type contada struct {
			variante string
			cantidad float64
			foto     *float64
		}
		filas, err := tx.Query(ctx, `SELECT variant_id::text, sum(cantidad)::float8,
			  ((array_agg(galpon_al_contar ORDER BY updated_at DESC, id DESC))[1])::float8
			FROM inventario_conteos WHERE inventario_id = $1
			GROUP BY variant_id ORDER BY variant_id`, inventario)
		if err != nil {
			return err
		}
		lista, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (contada, error) {
			var c contada
			err := r.Scan(&c.variante, &c.cantidad, &c.foto)
			return c, err
		})
		if err != nil {
			return err
		}
		if len(lista) == 0 {
			return inventarioInvalido("inventario", "Todavía no se contó nada: no hay qué ajustar.")
		}
		medidas = len(lista)
		candados := make([]reservas.Stock, len(lista))
		for i, c := range lista {
			candados[i] = reservas.Stock{Variante: c.variante, Sucursal: sucursal}
		}
		if err := reservas.BloquearEnOrden(ctx, tx, candados); err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		var subieron []reservas.Stock
		for _, c := range lista {
			var previo, reparto float64
			if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT qty FROM inventory WHERE variant_id = $1 AND branch_id = $2), 0)::float8, `+
				fmt.Sprintf(enRepartoSinRemito, "$1", "$2")+`::float8`, c.variante, sucursal).Scan(&previo, &reparto); err != nil {
				return err
			}
			contado := Cantidad(c.cantidad)
			galpon := Cantidad(previo - reparto)
			if c.foto != nil {
				galpon = Cantidad(*c.foto)
			}
			delta := Cantidad(contado - galpon)
			// Lo que salió desde el conteo puede dejar el ajuste por debajo
			// de cero (contaron de menos y después se vendió): el físico no
			// baja de cero.
			if previo+delta < 0 {
				delta = Cantidad(-previo)
			}
			if delta == 0 {
				continue
			}
			nuevo := Cantidad(previo + delta)
			if err := q.FijarCantidad(ctx, sqlc.FijarCantidadParams{VariantID: c.variante, BranchID: sucursal, Qty: jsmath.Num(nuevo)}); err != nil {
				return err
			}
			tipo := sqlc.MovementTypeEgreso
			if delta > 0 {
				tipo = sqlc.MovementTypeIngreso
				subio += delta
			} else {
				bajo -= delta
			}
			nota := "Inventario " + numero + " (" + formato.Cantidad(previo) + " → " + formato.Cantidad(nuevo) + ")"
			if _, err := tx.Exec(ctx, `INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id, documento_tipo, documento_id, costo_unitario)
				VALUES ($1, $2, $3, $4::numeric, $5, $6, 'inventario', $7, `+catalogo.CostoDeAjuste("$1")+`)`,
				c.variante, sucursal, tipo, jsmath.Texto(delta), nota, ses.UserID, inventario); err != nil {
				return err
			}
			ajustes++
			if delta > 0 {
				subieron = append(subieron, reservas.Stock{Variante: c.variante, Sucursal: sucursal})
			}
		}
		// Lo que apareció al contar es primero de los pedidos que lo esperan
		// (faltantes).
		if _, err := faltantes.Reponer(ctx, tx, subieron, &ses.UserID, "el inventario "+numero); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE inventarios SET estado = 'cerrado', cerrado_por = $2, cerrado_at = now(), ajustes = $3 WHERE id = $1`,
			inventario, ses.UserID, ajustes)
		return err
	})
	if err != nil {
		return "", err
	}
	resumen := "Cerró el inventario " + numero + " de " + nombreSucursal + ": " + strconv.Itoa(medidas) + " medida" + pluralS(medidas) + " contada" + pluralS(medidas) +
		", " + strconv.Itoa(ajustes) + " ajustada" + pluralS(ajustes)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "inventario", inventario, resumen,
		map[string]any{"medidas": medidas, "ajustes": ajustes, "sumaron": subio, "restaron": bajo})
	if ajustes == 0 {
		return numero + " cerrado: todo coincidía, el stock queda igual.", nil
	}
	return numero + " cerrado: se ajustaron " + strconv.Itoa(ajustes) + " medida" + pluralS(ajustes) + ".", nil
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// AnularInventario lo descarta sin tocar el stock.
func (s *Servicio) AnularInventario(ctx context.Context, ses *auth.Sesion, inventario string) (string, error) {
	var numero string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if numero, err = abierto(ctx, tx, inventario, "FOR UPDATE"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE inventarios SET estado = 'anulado', cerrado_por = $2, cerrado_at = now() WHERE id = $1`, inventario, ses.UserID)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "inventario", inventario, "Anuló el inventario "+numero+" sin tocar el stock", nil)
	return numero + " anulado: el stock queda como estaba.", nil
}
