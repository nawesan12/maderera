package cortes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/codigobarras"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Los retazos (casos del equipo, 25, migración 00801): el pedazo útil que
// sobra de una placa cortada y queda en la maderera. La ficha del corte
// decía «al stock» y no iba a ningún lado; ahora se guarda con su medida y
// se encuentra buscando la medida que se necesita. Cada retazo es único:
// no es stock por medida y venderlo o tirarlo no mueve plata ni stock, lo
// saca de la lista (el cobro va por el mostrador, como cualquier venta).

// Retazo es un pedazo guardado.
type Retazo struct {
	ID         string     `json:"id"`
	Codigo     string     `json:"codigo"`
	Material   string     `json:"material"`
	VariantID  *string    `json:"variantId"`
	Largo      int32      `json:"largo"`
	Ancho      int32      `json:"ancho"`
	BranchID   string     `json:"branchId"`
	Sucursal   string     `json:"sucursal"`
	CorteID    *string    `json:"corteId"`
	Corte      *string    `json:"corte"`
	Estado     string     `json:"estado"`
	Notas      *string    `json:"notas"`
	CreadoPor  *string    `json:"creadoPor"`
	CreatedAt  time.Time  `json:"createdAt"`
	CerradoPor *string    `json:"cerradoPor"`
	CerradoAt  *time.Time `json:"cerradoAt"`
}

// FiltroDeRetazos: la medida que se necesita (en cualquier orden: un
// retazo se puede girar), lo que se escribe del material, la sucursal, el
// estado y el corte del que salió.
type FiltroDeRetazos struct {
	Largo, Ancho int
	Material     string
	Sucursal     string
	Estado       string
	Corte        string
	// Codigo: «R-12», «R12», «r'12» o «12», lo que escribe el lector.
	Codigo string
}

// NumeroDeRetazo lee el código de un retazo como lo escribe a mano alguien o
// el lector de la etiqueta («R-12», «R12», «r'12» con el teclado en español,
// «12»). Cero si no es un código.
func NumeroDeRetazo(codigo string) int32 {
	t := strings.TrimSpace(strings.ToUpper(codigo))
	t = strings.TrimPrefix(t, "R")
	t = strings.TrimLeft(t, "-'´ ")
	if t == "" || len(t) > 9 {
		return 0
	}
	n := int32(0)
	for _, c := range t {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int32(c-'0')
	}
	return n
}

// CodigoDeRetazo es el número que se escribe con fibrón en el pedazo.
func CodigoDeRetazo(n int32) string { return fmt.Sprintf("R-%d", n) }

// MedidaQueSirve dice si un retazo de largo × ancho alcanza para una pieza
// de l × a, girándolo si hace falta.
func MedidaQueSirve(largo, ancho, l, a int) bool {
	if l < a {
		l, a = a, l
	}
	return largo >= l && ancho >= a
}

const columnasDeRetazo = `r.id, r.numero, r.material, r.variant_id, r.largo_mm, r.ancho_mm, r.branch_id, b.name,
	r.cutting_order_id, co.numero, r.estado, r.notas, uc.name, r.created_at, ux.name, r.cerrado_at`

func leerRetazo(f pgx.Row) (*Retazo, error) {
	var r Retazo
	var n int32
	if err := f.Scan(&r.ID, &n, &r.Material, &r.VariantID, &r.Largo, &r.Ancho, &r.BranchID, &r.Sucursal,
		&r.CorteID, &r.Corte, &r.Estado, &r.Notas, &r.CreadoPor, &r.CreatedAt, &r.CerradoPor, &r.CerradoAt); err != nil {
		return nil, err
	}
	r.Codigo = CodigoDeRetazo(n)
	return &r, nil
}

const desdeRetazos = ` FROM retazos r
	JOIN branches b ON b.id = r.branch_id
	LEFT JOIN cutting_orders co ON co.id = r.cutting_order_id
	LEFT JOIN "user" uc ON uc.id = r.creado_por
	LEFT JOIN "user" ux ON ux.id = r.cerrado_por`

// ListarRetazos: con una medida, los que sirven del más chico al más grande
// (el que menos se desperdicia primero); sin medida, los últimos guardados.
func (s *Servicio) ListarRetazos(ctx context.Context, f FiltroDeRetazos) ([]Retazo, error) {
	var cond []string
	var args []any
	poner := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	estado := f.Estado
	if estado == "" {
		estado = "disponible"
	}
	if estado != "todos" {
		cond = append(cond, "r.estado = "+poner(estado))
	}
	orden := "r.created_at DESC"
	if f.Largo > 0 && f.Ancho > 0 {
		l, a := f.Largo, f.Ancho
		if l < a {
			l, a = a, l
		}
		cond = append(cond, "r.largo_mm >= "+poner(l), "r.ancho_mm >= "+poner(a))
		orden = "r.largo_mm::bigint * r.ancho_mm, r.created_at"
	}
	for _, p := range strings.Fields(f.Material) {
		if len(cond) > 12 {
			break
		}
		cond = append(cond, "f_unaccent(r.material) ILIKE '%' || f_unaccent("+poner(p)+") || '%'")
	}
	if plataforma.UUIDValido(f.Sucursal) {
		cond = append(cond, "r.branch_id = "+poner(f.Sucursal))
	}
	if plataforma.UUIDValido(f.Corte) {
		cond = append(cond, "r.cutting_order_id = "+poner(f.Corte))
	}
	if f.Codigo != "" {
		cond = append(cond, "r.numero = "+poner(NumeroDeRetazo(f.Codigo)))
	}
	where := ""
	if len(cond) > 0 {
		where = " WHERE " + strings.Join(cond, " AND ")
	}
	filas, err := s.pool.Query(ctx, `SELECT `+columnasDeRetazo+desdeRetazos+where+` ORDER BY `+orden+` LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []Retazo{}
	for filas.Next() {
		r, err := leerRetazo(filas)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, filas.Err()
}

// NuevoRetazo es lo que se carga: del corte (que pone el material y la
// sucursal) o a mano.
type NuevoRetazo struct {
	Largo, Ancho int
	Material     string
	VariantID    string
	Sucursal     string
	Corte        string
	Notas        string
}

func (n NuevoRetazo) revisar() error {
	if n.Largo < 50 || n.Largo > 6000 {
		return plataforma.Invalido(map[string]string{"largo": "Escribí el largo en milímetros (de 50 a 6000)."})
	}
	if n.Ancho < 50 || n.Ancho > 6000 {
		return plataforma.Invalido(map[string]string{"ancho": "Escribí el ancho en milímetros (de 50 a 6000)."})
	}
	if len([]rune(n.Notas)) > 300 {
		return plataforma.Invalido(map[string]string{"notas": "La nota es muy larga."})
	}
	return nil
}

// GuardarRetazo lo suma a la lista. Del mismo corte, uno igual que ya está
// disponible no se guarda dos veces (el doble toque).
func (s *Servicio) GuardarRetazo(ctx context.Context, ses *auth.Sesion, n NuevoRetazo) (*Retazo, error) {
	if err := n.revisar(); err != nil {
		return nil, err
	}
	largo, ancho := n.Largo, n.Ancho
	if largo < ancho {
		largo, ancho = ancho, largo
	}
	material := strings.TrimSpace(n.Material)
	var variante, sucursal, corte *string
	if plataforma.UUIDValido(n.Corte) {
		var c struct {
			numero, estado string
			variante       *string
			material       string
			sucursal       *string
		}
		err := s.pool.QueryRow(ctx, `SELECT numero, estado::text, variant_id, material_descripcion, branch_id FROM cutting_orders WHERE id = $1`, n.Corte).
			Scan(&c.numero, &c.estado, &c.variante, &c.material, &c.sucursal)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, noEncontrado
		}
		if err != nil {
			return nil, err
		}
		if c.estado == "cancelado" {
			return nil, error422("El corte está anulado: no deja retazos.")
		}
		corte, variante, sucursal = &n.Corte, c.variante, c.sucursal
		if material == "" {
			material = c.material
		}
	}
	if plataforma.UUIDValido(n.VariantID) {
		var nombre string
		err := s.pool.QueryRow(ctx, `SELECT p.name || coalesce(' ' || nullif(v.label, ''), '') FROM product_variants v JOIN products p ON p.id = v.product_id WHERE v.id = $1`, n.VariantID).Scan(&nombre)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, plataforma.Invalido(map[string]string{"material": "Ese material ya no está en el catálogo."})
		}
		if err != nil {
			return nil, err
		}
		v := n.VariantID
		variante, material = &v, nombre
	}
	if material == "" {
		return nil, plataforma.Invalido(map[string]string{"material": "Escribí de qué es: material y espesor."})
	}
	if len([]rune(material)) > 200 {
		return nil, plataforma.Invalido(map[string]string{"material": "El material es muy largo."})
	}
	if plataforma.UUIDValido(n.Sucursal) {
		v := n.Sucursal
		sucursal = &v
	}
	if sucursal == nil {
		return nil, plataforma.Invalido(map[string]string{"sucursal": "Elegí en qué sucursal queda."})
	}
	var notas *string
	if t := strings.TrimSpace(n.Notas); t != "" {
		notas = &t
	}
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if corte != nil {
			// El candado del corte: dos toques a la vez no guardan dos.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM cutting_orders WHERE id = $1 FOR UPDATE`, *corte); err != nil {
				return err
			}
			var ya int32
			err := tx.QueryRow(ctx, `SELECT numero FROM retazos WHERE cutting_order_id = $1 AND largo_mm = $2 AND ancho_mm = $3 AND estado = 'disponible' LIMIT 1`,
				*corte, largo, ancho).Scan(&ya)
			if err == nil {
				return error422(fmt.Sprintf("Ese retazo ya está guardado: %s.", CodigoDeRetazo(ya)))
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		return tx.QueryRow(ctx, `
			INSERT INTO retazos (variant_id, material, largo_mm, ancho_mm, branch_id, cutting_order_id, notas, creado_por)
			SELECT $1, $2, $3, $4, b.id, $6, $7, $8 FROM branches b WHERE b.id = $5
			RETURNING id`, variante, material, largo, ancho, *sucursal, corte, notas, ses.UserID).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, plataforma.Invalido(map[string]string{"sucursal": "Esa sucursal no existe."})
	}
	if err != nil {
		return nil, err
	}
	r, err := s.Retazo(ctx, id)
	if err != nil {
		return nil, err
	}
	desde := ""
	if r.Corte != nil {
		desde = " del corte " + *r.Corte
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "retazo", id,
		fmt.Sprintf("Guardó el retazo %s%s: %s, %d × %d mm, en %s", r.Codigo, desde, r.Material, r.Largo, r.Ancho, r.Sucursal), nil)
	return r, nil
}

// Retazo es uno, o nil si no existe.
func (s *Servicio) Retazo(ctx context.Context, id string) (*Retazo, error) {
	if !plataforma.UUIDValido(id) {
		return nil, nil
	}
	r, err := leerRetazo(s.pool.QueryRow(ctx, `SELECT `+columnasDeRetazo+desdeRetazos+` WHERE r.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

var retazoNoEsta = plataforma.NuevoProblema(http.StatusNotFound, "Ese retazo no existe.")

// CambiarRetazo lo saca de la lista (vendido o descartado) o lo devuelve
// (disponible: el «Deshacer»).
func (s *Servicio) CambiarRetazo(ctx context.Context, ses *auth.Sesion, id, estado string) (*Retazo, error) {
	if estado != "vendido" && estado != "descartado" && estado != "disponible" {
		return nil, error422("Elegí si se vendió o se tiró.")
	}
	if !plataforma.UUIDValido(id) {
		return nil, retazoNoEsta
	}
	var antes string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT estado FROM retazos WHERE id = $1 FOR UPDATE`, id).Scan(&antes)
		if errors.Is(err, pgx.ErrNoRows) {
			return retazoNoEsta
		}
		if err != nil {
			return err
		}
		if antes == estado {
			return nil
		}
		if estado != "disponible" && antes != "disponible" {
			return error422("Ese retazo ya no está: " + map[string]string{"vendido": "se vendió", "descartado": "se tiró"}[antes] + ".")
		}
		if estado == "disponible" {
			_, err = tx.Exec(ctx, `UPDATE retazos SET estado = 'disponible', cerrado_por = NULL, cerrado_at = NULL WHERE id = $1`, id)
		} else {
			_, err = tx.Exec(ctx, `UPDATE retazos SET estado = $2, cerrado_por = $3, cerrado_at = now() WHERE id = $1`, id, estado, ses.UserID)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	r, err := s.Retazo(ctx, id)
	if err != nil || r == nil {
		return r, err
	}
	if antes != estado {
		que := map[string]string{"vendido": "Vendió", "descartado": "Tiró", "disponible": "Volvió a la lista"}[estado]
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "retazo", id,
			fmt.Sprintf("%s el retazo %s: %s, %d × %d mm", que, r.Codigo, r.Material, r.Largo, r.Ancho), nil)
	}
	return r, nil
}

// EtiquetaDeRetazo es lo que va impreso en el pedazo: el código grande, la
// medida y el material, y las barras de «R12» (sin guion: el lector escribe
// igual con el teclado en inglés o en español).
type EtiquetaDeRetazo struct {
	ID       string               `json:"id"`
	Codigo   string               `json:"codigo"`
	Material string               `json:"material"`
	Largo    int32                `json:"largo"`
	Ancho    int32                `json:"ancho"`
	Sucursal string               `json:"sucursal"`
	Estado   string               `json:"estado"`
	Barras   *codigobarras.Barras `json:"barras"`
}

// TopeDeEtiquetasDeRetazos: ids por pedido.
const TopeDeEtiquetasDeRetazos = 300

// EtiquetasDeRetazos son las etiquetas de los retazos pedidos, en ese orden.
func (s *Servicio) EtiquetasDeRetazos(ctx context.Context, ids string) ([]EtiquetaDeRetazo, error) {
	var lista []string
	vistos := map[string]bool{}
	for _, x := range strings.Split(ids, ",") {
		x = strings.TrimSpace(x)
		if plataforma.UUIDValido(x) && !vistos[x] && len(lista) < TopeDeEtiquetasDeRetazos {
			vistos[x] = true
			lista = append(lista, x)
		}
	}
	out := []EtiquetaDeRetazo{}
	if len(lista) == 0 {
		return out, nil
	}
	filas, err := s.pool.Query(ctx, `SELECT `+columnasDeRetazo+desdeRetazos+` WHERE r.id = ANY($1::uuid[]) ORDER BY array_position($1::uuid[], r.id)`, lista)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	for filas.Next() {
		r, err := leerRetazo(filas)
		if err != nil {
			return nil, err
		}
		e := EtiquetaDeRetazo{ID: r.ID, Codigo: r.Codigo, Material: r.Material, Largo: r.Largo, Ancho: r.Ancho, Sucursal: r.Sucursal, Estado: r.Estado}
		if b, err := codigobarras.Armar(strings.ReplaceAll(r.Codigo, "-", "")); err == nil {
			e.Barras = &b
		}
		out = append(out, e)
	}
	return out, filas.Err()
}
