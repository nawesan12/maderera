package conexiones

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/cola"
	"mjbj/internal/csvexcel"
	"mjbj/internal/planilla"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Llevarse todos los datos (casos de la cuarta tanda, 75): la exportación
// completa la pide un admin desde Configuración; la arma el worker (son
// todas las tablas del negocio) en un .zip con una carpeta por tema y un
// archivo por tabla, en Excel o en CSV; queda para bajar 7 días y después
// se borra. Pedirla y bajarla quedan en la bitácora.
//
// Nunca lleva claves, sesiones, tokens ni lo cifrado: las tablas de las
// cuentas y las sesiones no están en la lista, y de las que sí, se saltean
// las columnas cuyo nombre lo dice (columnaSecreta).

// TrabajoExportacion es el trabajo de la cola que la arma.
const TrabajoExportacion = "exportacion.completa"

// DiasParaBajar es cuánto queda guardada.
const DiasParaBajar = 7

// Tema es una carpeta del .zip.
type Tema struct {
	Carpeta string
	Tablas  []Tabla
}

// Tabla es un archivo: una tabla de la base con el nombre que la entiende
// la dueña.
type Tabla struct {
	Archivo, Nombre string
}

// Temas son las tablas que se exportan, por tema. Las que no existen en la
// base se saltean.
var Temas = []Tema{
	{"clientes", []Tabla{{"clientes", "customers"}, {"cuenta-corriente", "account_movements"}, {"cheques", "cheques"},
		{"presupuestos", "quotes"}, {"presupuestos-renglones", "quote_items"}, {"vendedores", "sellers"}}},
	{"productos", []Tabla{{"categorias", "categories"}, {"rubros", "subcategories"}, {"productos", "products"},
		{"medidas", "product_variants"}, {"listas-de-precios", "price_lists"}, {"precios", "price_list_items"},
		{"historial-de-precios", "price_history"}, {"stock", "inventory"}, {"sucursales", "branches"}}},
	{"ventas", []Tabla{{"pedidos", "orders"}, {"pedidos-renglones", "order_items"}, {"pedidos-pagos", "order_payments"},
		{"remitos", "deliveries"}, {"remitos-renglones", "delivery_items"}, {"recibos", "receipts"}, {"recibos-partes", "receipt_parts"},
		{"cobros-en-linea", "payments"}, {"cortes", "cutting_orders"}}},
	{"facturas", []Tabla{{"comprobantes", "invoices"}, {"comprobantes-renglones", "invoice_items"},
		{"comprobantes-tributos", "invoice_tributos"}, {"retenciones-sufridas", "retenciones_practicadas"}}},
	{"compras", []Tabla{{"proveedores", "suppliers"}, {"cuenta-proveedores", "supplier_movements"},
		{"ordenes-de-compra", "purchase_orders"}, {"ordenes-de-compra-renglones", "purchase_order_items"},
		{"facturas-de-compra", "purchase_invoices"}, {"pagos-a-proveedores", "supplier_payments"},
		{"recepciones", "goods_receipts"}, {"recepciones-renglones", "goods_receipt_items"}, {"gastos", "expenses"}}},
	{"caja", []Tabla{{"turnos-de-caja", "cash_sessions"}, {"movimientos-de-caja", "cash_movements"}}},
}

// columnaSecreta: nada que sirva para entrar o para cobrar en nombre de la
// maderera.
var columnaSecreta = regexp.MustCompile(`(?i)(token|password|clave|secret|hash|cifrad|p256dh|^auth$|firma_png|pin_)`)

// Exportacion es una exportación pedida.
type Exportacion struct {
	ID        string     `json:"id"`
	Formato   string     `json:"formato"`
	Estado    string     `json:"estado"`
	Tamano    *int64     `json:"tamano"`
	Error     *string    `json:"error"`
	PedidaPor *string    `json:"pedidaPor"`
	CreatedAt time.Time  `json:"createdAt"`
	ListaAt   *time.Time `json:"listaAt"`
	VenceAt   *time.Time `json:"venceAt"`
}

// Exportaciones son las últimas diez.
func (s *Servicio) Exportaciones(ctx context.Context) ([]Exportacion, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT e.id::text, e.formato, e.estado, e.tamano, e.error, u.name, e.created_at, e.lista_at, e.vence_at
		FROM exportaciones e LEFT JOIN "user" u ON u.id = e.pedida_por
		ORDER BY e.created_at DESC LIMIT 10`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (Exportacion, error) {
		var e Exportacion
		err := r.Scan(&e.ID, &e.Formato, &e.Estado, &e.Tamano, &e.Error, &e.PedidaPor, &e.CreatedAt, &e.ListaAt, &e.VenceAt)
		return e, err
	})
	if out == nil {
		out = []Exportacion{}
	}
	return out, err
}

// PedirExportacion deja pedida una exportación y la encola. Si ya hay una
// armándose, devuelve esa: dos clics no arman dos.
func (s *Servicio) PedirExportacion(ctx context.Context, ses *auth.Sesion, formato string) (string, error) {
	if formato != "xlsx" && formato != "csv" {
		return "", plataforma.Invalido(map[string]string{"formato": "Elegí Excel o CSV."})
	}
	var id string
	nueva := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('exportacion-completa'))`); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT id::text FROM exportaciones WHERE estado = 'pendiente' AND created_at > now() - interval '1 hour' LIMIT 1`).Scan(&id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO exportaciones (formato, pedida_por) VALUES ($1, $2) RETURNING id::text`, formato, ses.UserID).Scan(&id); err != nil {
			return err
		}
		nueva = true
		_, err = cola.Encolar(ctx, sqlc.New(tx), TrabajoExportacion, map[string]string{"id": id}, time.Time{})
		return err
	})
	if err != nil || !nueva {
		return id, err
	}
	nombre := map[string]string{"xlsx": "Excel", "csv": "CSV"}[formato]
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaExportar, "exportacion", id, "Pidió la exportación completa de los datos en "+nombre, nil)
	return id, nil
}

func (s *Servicio) carpeta() string { return filepath.Join(s.privada, "exportaciones") }

// ManejadorExportacion es el trabajo de la cola: arma el .zip.
func (s *Servicio) ManejadorExportacion() cola.Manejador {
	return func(ctx context.Context, crudo json.RawMessage) error {
		var c struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(crudo, &c); err != nil || !plataforma.UUIDValido(c.ID) {
			return fmt.Errorf("la carga de la exportación no se entiende")
		}
		var formato, estado string
		if err := s.pool.QueryRow(ctx, `SELECT formato, estado FROM exportaciones WHERE id = $1`, c.ID).Scan(&formato, &estado); err != nil {
			return err
		}
		if estado != "pendiente" {
			return nil
		}
		tamano, err := s.Armar(ctx, c.ID, formato)
		if err != nil {
			msj := "No se pudo armar: " + err.Error()
			if len(msj) > 500 {
				msj = msj[:500]
			}
			_, _ = s.pool.Exec(context.WithoutCancel(ctx), `UPDATE exportaciones SET estado = 'fallida', error = $2 WHERE id = $1`, c.ID, msj)
			return err
		}
		_, err = s.pool.Exec(ctx, `UPDATE exportaciones SET estado = 'lista', archivo = $2, tamano = $3, lista_at = now(),
			vence_at = now() + make_interval(days => $4) WHERE id = $1`, c.ID, c.ID+".zip", tamano, DiasParaBajar)
		return err
	}
}

// Armar escribe el .zip de la exportación id y devuelve cuánto pesa. Lo
// escribe en un archivo aparte y lo renombra al terminar: nunca queda uno a
// medias con el nombre de listo.
func (s *Servicio) Armar(ctx context.Context, id, formato string) (int64, error) {
	if err := os.MkdirAll(s.carpeta(), 0o700); err != nil {
		return 0, err
	}
	final := filepath.Join(s.carpeta(), id+".zip")
	tmp := final + ".armando"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp)
	z := zip.NewWriter(f)
	ahora := s.ahora()
	existen, err := s.tablasQueExisten(ctx)
	if err != nil {
		f.Close()
		return 0, err
	}
	for _, t := range Temas {
		for _, tb := range t.Tablas {
			if !existen[tb.Nombre] {
				continue
			}
			csv, err := s.csvDeTabla(ctx, tb.Nombre)
			if err != nil {
				f.Close()
				return 0, fmt.Errorf("%s: %w", tb.Archivo, err)
			}
			nombre, datos := t.Carpeta+"/"+tb.Archivo+".csv", []byte(csv)
			if formato == "xlsx" {
				if datos, err = planilla.XlsxDesdeCsv(csv, tb.Archivo); err != nil {
					f.Close()
					return 0, fmt.Errorf("%s: %w", tb.Archivo, err)
				}
				nombre = t.Carpeta + "/" + tb.Archivo + ".xlsx"
			}
			w, err := z.CreateHeader(&zip.FileHeader{Name: nombre, Method: zip.Deflate, Modified: ahora})
			if err != nil {
				f.Close()
				return 0, err
			}
			if _, err := w.Write(datos); err != nil {
				f.Close()
				return 0, err
			}
		}
	}
	if err := z.Close(); err != nil {
		f.Close()
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	return info.Size(), os.Rename(tmp, final)
}

func (s *Servicio) tablasQueExisten(ctx context.Context) (map[string]bool, error) {
	filas, err := s.pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := map[string]bool{}
	for filas.Next() {
		var n string
		if err := filas.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, filas.Err()
}

// numericos son los tipos que van como número en la planilla.
var numericos = map[string]bool{"integer": true, "bigint": true, "smallint": true, "numeric": true, "real": true, "double precision": true}

// csvDeTabla es la tabla entera en CSV (el de las exportaciones: BOM, «;»,
// coma decimal), sin las columnas secretas. Los textos van sin fórmulas.
func (s *Servicio) csvDeTabla(ctx context.Context, tabla string) (string, error) {
	filas, err := s.pool.Query(ctx, `SELECT column_name, data_type FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = $1 ORDER BY ordinal_position`, tabla)
	if err != nil {
		return "", err
	}
	var columnas, tipos []string
	for filas.Next() {
		var c, t string
		if err := filas.Scan(&c, &t); err != nil {
			filas.Close()
			return "", err
		}
		if columnaSecreta.MatchString(c) {
			continue
		}
		columnas, tipos = append(columnas, c), append(tipos, t)
	}
	filas.Close()
	if len(columnas) == 0 {
		return csvexcel.ArmarCsv(nil, nil, nil), nil
	}
	sel := make([]string, len(columnas))
	for i, c := range columnas {
		q := pgx.Identifier{c}.Sanitize()
		switch {
		case strings.HasPrefix(tipos[i], "timestamp"):
			sel[i] = "to_char(" + q + " AT TIME ZONE 'America/Argentina/Buenos_Aires', 'YYYY-MM-DD HH24:MI')"
		default:
			sel[i] = q + "::text"
		}
	}
	consulta := "SELECT " + strings.Join(sel, ", ") + " FROM " + pgx.Identifier{tabla}.Sanitize()
	if contiene(columnas, "created_at") {
		consulta += " ORDER BY created_at"
	}
	rs, err := s.pool.Query(ctx, consulta)
	if err != nil {
		return "", err
	}
	defer rs.Close()
	var out [][]string
	for rs.Next() {
		vals := make([]*string, len(columnas))
		destino := make([]any, len(columnas))
		for i := range vals {
			destino[i] = &vals[i]
		}
		if err := rs.Scan(destino...); err != nil {
			return "", err
		}
		fila := make([]string, len(columnas))
		for i, v := range vals {
			switch {
			case v == nil:
				fila[i] = ""
			case numericos[tipos[i]]:
				fila[i] = strings.Replace(*v, ".", ",", 1)
			default:
				fila[i] = csvexcel.TextoCsv(v)
			}
		}
		out = append(out, fila)
	}
	if err := rs.Err(); err != nil {
		return "", err
	}
	encabezados := make([]string, len(columnas))
	for i, c := range columnas {
		encabezados[i] = csvexcel.Texto(c)
	}
	return csvexcel.ArmarCsv(encabezados, out, nil), nil
}

func contiene(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Archivo es el .zip listo para bajar; queda en la bitácora quién lo bajó.
func (s *Servicio) Archivo(ctx context.Context, ses *auth.Sesion, id string) ([]byte, string, error) {
	var estado string
	var archivo *string
	var creada time.Time
	err := s.pool.QueryRow(ctx, `SELECT estado, archivo, created_at FROM exportaciones WHERE id = $1`, id).Scan(&estado, &archivo, &creada)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", plataforma.NuevoProblema(404, "Esa exportación no existe.")
	}
	if err != nil {
		return nil, "", err
	}
	if estado != "lista" || archivo == nil {
		return nil, "", plataforma.NuevoProblema(404, "Esa exportación ya no está para bajar.")
	}
	b, err := os.ReadFile(filepath.Join(s.carpeta(), filepath.Base(*archivo)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", plataforma.NuevoProblema(404, "Esa exportación ya no está para bajar.")
	}
	if err != nil {
		return nil, "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaExportar, "exportacion", id, "Bajó la exportación completa de los datos", nil)
	return b, "mjbj-datos-" + creada.In(fechaAR).Format("2006-01-02") + ".zip", nil
}

// Vencer borra las exportaciones de más de DiasParaBajar días (la tarea
// diaria).
func (s *Servicio) Vencer(ctx context.Context) (map[string]any, error) {
	filas, err := s.pool.Query(ctx, `UPDATE exportaciones SET estado = 'vencida'
		WHERE estado = 'lista' AND vence_at < now() RETURNING archivo`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	n := 0
	for filas.Next() {
		var a *string
		if err := filas.Scan(&a); err != nil {
			return nil, err
		}
		if a != nil {
			_ = os.Remove(filepath.Join(s.carpeta(), filepath.Base(*a)))
		}
		n++
	}
	return map[string]any{"vencidas": n}, filas.Err()
}
