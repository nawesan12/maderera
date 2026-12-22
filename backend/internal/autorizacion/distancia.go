package autorizacion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/jsmath"
	"mjbj/internal/sqlc"
)

// La autorización a distancia (casos del mostrador, 9 y 10).
//
// La dueña no está y el vendedor necesita su firma: un descuento que pasa lo
// libre, una cuenta pasada del límite, algo abajo del costo. La única salida
// era que le dictara el PIN por teléfono, y un PIN dictado delante del
// cliente deja de ser suyo. Ahora:
//
//   - El vendedor la pide desde el mostrador (con lo que Go le pidió: el
//     motivo, la cifra y la clave de la venta).
//   - A los administradores les llega al teléfono, y en su inicio aparece la
//     tarjeta con la cifra y el detalle.
//   - Un administrador la autoriza o no, con su sesión. Autorizada, la venta
//     recibe una ficha como la de un PIN correcto: del mismo motivo, atada a
//     la clave de la venta y a los montos, que vale cinco minutos. Si la
//     venta cambió, la ficha no la cubre y se vuelve a pedir.
//
// No pasa por el tope de errores del PIN: no hay nada que adivinar. Por eso
// también destraba un mostrador con el PIN bloqueado.

const (
	// vigenciaDelPedido: pasado esto, la dueña ya no puede autorizarlo (el
	// cliente se fue, o se cobró de otra forma).
	vigenciaDelPedido = 10 * time.Minute
	// vigenciaDeLaFichaADistancia: lo que tiene el mostrador para cobrar
	// después de que la autorizaron (la pantalla pregunta cada dos segundos).
	vigenciaDeLaFichaADistancia = 5 * time.Minute
	// maxPedidosAbiertos por persona: más es apretar el botón de nuevo, y
	// cada pedido suena en el teléfono de la dueña.
	maxPedidosAbiertos = 3
	// FirmaDistancia: autorizó un admin con su sesión, desde otro lado.
	FirmaDistancia   = "distancia"
	versionDistancia = "v2d"
)

// MotivoADistancia dice si el motivo se puede pedir a distancia: lo de la
// venta y anularla (se cobró por el medio equivocado y la dueña no está;
// casos del mostrador, 5). Devolver, rechazar un cheque o soltar mercadería
// sin cobrar piden el PIN ahí mismo.
func MotivoADistancia(m Motivo) bool {
	return m == Precio || m == Credito || m == Costo || m == Anular
}

// PedidoADistancia es una autorización pedida, como la ven el mostrador y la
// dueña.
type PedidoADistancia struct {
	ID       string    `json:"id"`
	Motivo   Motivo    `json:"motivo"`
	Monto    float64   `json:"monto"`
	Credito  float64   `json:"credito"`
	Detalle  string    `json:"detalle"`
	Sucursal string    `json:"sucursal"`
	Quien    string    `json:"quien"`
	Estado   string    `json:"estado"`
	Pedida   time.Time `json:"pedidaAt"`
	// QueSeAutoriza es la cifra en palabras, la misma del campo del PIN.
	QueSeAutoriza string `json:"queSeAutoriza"`
	// Ficha: solo para quien la pidió, autorizada y vigente.
	Ficha string `json:"ficha,omitempty"`
	// ResueltaPor: el admin que la autorizó o no.
	ResueltaPor string `json:"resueltaPor,omitempty"`
}

// ErrADistancia es un rechazo para mostrar.
type ErrADistancia struct{ Mensaje string }

func (e *ErrADistancia) Error() string { return e.Mensaje }

func rechazoADistancia(m string) error { return &ErrADistancia{m} }

// ConAvisoDePedido le da cómo sonar en el teléfono de los admins con un
// enlace (el pedido lleva a su inicio, no a la bitácora).
func (s *Servicio) ConAvisoDePedido(f func(ctx context.Context, titulo, cuerpo, url string)) *Servicio {
	s.avisarPedido = f
	return s
}

// PedirADistancia anota el pedido y avisa a los admins. Si ya hay uno igual
// abierto (el mismo botón apretado dos veces) devuelve ese, sin volver a
// sonar.
func (s *Servicio) PedirADistancia(ctx context.Context, ses *auth.Sesion, p Pedido, detalle string) (string, error) {
	if !MotivoADistancia(p.Motivo) {
		return "", rechazoADistancia("Esto se autoriza con el PIN, ahí mismo.")
	}
	if strings.TrimSpace(p.Clave) == "" || p.Monto < 0 || p.Credito < 0 || p.Monto > 1e11 || p.Credito > 1e11 {
		return "", rechazoADistancia("Faltan los datos de la venta.")
	}
	detalle = strings.TrimSpace(detalle)
	if len([]rune(detalle)) > 200 {
		detalle = string([]rune(detalle)[:200])
	}
	ahora := s.ahora()
	desde := ahora.Add(-vigenciaDelPedido)
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM autorizaciones_a_distancia
		WHERE pedida_por = $1 AND estado = 'pedida' AND created_at > $2 AND motivo = $3 AND clave = $4
		  AND monto = $5::numeric AND credito = $6::numeric
		ORDER BY created_at DESC LIMIT 1`,
		ses.UserID, desde, string(p.Motivo), p.Clave, jsmath.Fijo2(p.Monto), jsmath.Fijo2(p.Credito)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var abiertos int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM autorizaciones_a_distancia
		WHERE pedida_por = $1 AND estado = 'pedida' AND created_at > $2`, ses.UserID, desde).Scan(&abiertos); err != nil {
		return "", err
	}
	if abiertos >= maxPedidosAbiertos {
		return "", rechazoADistancia("Ya hay pedidos esperando respuesta. Esperá un momento o pedí el PIN.")
	}
	var sucursal *string
	if p.Sucursal != "" {
		sucursal = &p.Sucursal
	}
	if err := s.pool.QueryRow(ctx, `INSERT INTO autorizaciones_a_distancia (motivo, monto, credito, clave, branch_id, detalle, pedida_por, created_at)
		VALUES ($1, $2::numeric, $3::numeric, $4, (SELECT id FROM branches WHERE id::text = $5), $6, $7, $8) RETURNING id::text`,
		string(p.Motivo), jsmath.Fijo2(p.Monto), jsmath.Fijo2(p.Credito), p.Clave, sucursal, detalle, ses.UserID, ahora).Scan(&id); err != nil {
		return "", err
	}
	cuerpo := fmt.Sprintf("%s pide autorizar: %s.", ses.Nombre, QueSeAutoriza(p.Motivo, p.Monto, p.Credito))
	if detalle != "" {
		cuerpo += " " + detalle + "."
	}
	s.log.Info("autorizacion: pedida a distancia", "usuario", ses.UserID, "motivo", p.Motivo, "monto", p.Monto, "clave", p.Clave)
	if s.avisarPedido != nil {
		s.avisarPedido(context.WithoutCancel(ctx), "Autorización pedida", cuerpo, "/admin")
	}
	return id, nil
}

const columnasDelPedido = `a.id::text, a.motivo, a.monto, a.credito, a.detalle, coalesce(b.name, ''), coalesce(u.name, ''),
	a.estado, a.created_at, coalesce(a.ficha, ''), coalesce(r.name, ''), a.pedida_por`

const desdeElPedido = `FROM autorizaciones_a_distancia a
	LEFT JOIN branches b ON b.id = a.branch_id
	LEFT JOIN "user" u ON u.id = a.pedida_por
	LEFT JOIN "user" r ON r.id = a.resuelta_por`

func leerPedido(row pgx.Row) (PedidoADistancia, string, error) {
	var p PedidoADistancia
	var motivo, pedidaPor string
	var monto, credito jsmath.Num
	err := row.Scan(&p.ID, &motivo, &monto, &credito, &p.Detalle, &p.Sucursal, &p.Quien, &p.Estado, &p.Pedida, &p.Ficha, &p.ResueltaPor, &pedidaPor)
	p.Motivo, p.Monto, p.Credito = Motivo(motivo), monto.F(), credito.F()
	p.QueSeAutoriza = QueSeAutoriza(p.Motivo, p.Monto, p.Credito)
	return p, pedidaPor, err
}

// EstadoADistancia es lo que pregunta el mostrador mientras espera. Solo
// quien lo pidió lo ve, y la ficha va solo si está autorizada y vigente.
func (s *Servicio) EstadoADistancia(ctx context.Context, ses *auth.Sesion, id string) (PedidoADistancia, error) {
	p, pedidaPor, err := leerPedido(s.pool.QueryRow(ctx, `SELECT `+columnasDelPedido+` `+desdeElPedido+` WHERE a.id::text = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && pedidaPor != ses.UserID) {
		return PedidoADistancia{}, rechazoADistancia("Ese pedido no existe.")
	}
	if err != nil {
		return p, err
	}
	if p.Estado == "pedida" && s.ahora().Sub(p.Pedida) > vigenciaDelPedido {
		p.Estado = "vencida"
	}
	if p.Estado != "autorizada" {
		p.Ficha = ""
	}
	return p, nil
}

// PedidosADistancia son los que esperan respuesta, para el inicio de los
// administradores. El más viejo primero.
func (s *Servicio) PedidosADistancia(ctx context.Context) ([]PedidoADistancia, error) {
	filas, err := s.pool.Query(ctx, `SELECT `+columnasDelPedido+` `+desdeElPedido+`
		WHERE a.estado = 'pedida' AND a.created_at > $1 ORDER BY a.created_at`, s.ahora().Add(-vigenciaDelPedido))
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []PedidoADistancia{}
	for filas.Next() {
		p, _, err := leerPedido(filas)
		if err != nil {
			return nil, err
		}
		p.Ficha = ""
		out = append(out, p)
	}
	return out, filas.Err()
}

// ResolverADistancia es la respuesta de un administrador: autoriza (y la
// venta recibe la ficha) o no. Una sola vez: el segundo admin que toca llega
// tarde y se le dice quién resolvió.
func (s *Servicio) ResolverADistancia(ctx context.Context, ses *auth.Sesion, id string, autorizar bool) (PedidoADistancia, error) {
	if !ses.Tiene(sqlc.StaffRoleAdmin) {
		return PedidoADistancia{}, rechazoADistancia("Solo un administrador autoriza.")
	}
	ahora := s.ahora()
	var p PedidoADistancia
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var clave string
		var err error
		p, _, err = leerPedido(tx.QueryRow(ctx, `SELECT `+columnasDelPedido+` `+desdeElPedido+` WHERE a.id::text = $1 FOR UPDATE OF a`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return rechazoADistancia("Ese pedido no existe.")
		}
		if err != nil {
			return err
		}
		switch {
		case p.Estado == "autorizada":
			return rechazoADistancia("Ya lo autorizó " + p.ResueltaPor + ".")
		case p.Estado == "rechazada":
			return rechazoADistancia("Ya lo rechazó " + p.ResueltaPor + ".")
		case ahora.Sub(p.Pedida) > vigenciaDelPedido:
			return rechazoADistancia("Venció: pasaron más de diez minutos. Si sigue haciendo falta, que lo pidan de nuevo.")
		}
		if err := tx.QueryRow(ctx, `SELECT clave FROM autorizaciones_a_distancia WHERE id::text = $1`, id).Scan(&clave); err != nil {
			return err
		}
		estado, ficha := "rechazada", (*string)(nil)
		if autorizar {
			estado = "autorizada"
			f := s.fichaADistancia(Pedido{Motivo: p.Motivo, Monto: p.Monto, Credito: p.Credito, Clave: clave}, ses.UserID, ahora.Add(vigenciaDeLaFichaADistancia))
			ficha = &f
		}
		_, err = tx.Exec(ctx, `UPDATE autorizaciones_a_distancia SET estado = $2, resuelta_por = $3, resuelta_at = $4, ficha = $5 WHERE id::text = $1`,
			id, estado, ses.UserID, ahora, ficha)
		p.Estado, p.ResueltaPor = estado, ses.Nombre
		return err
	})
	if err != nil {
		return PedidoADistancia{}, err
	}
	p.Ficha = ""
	return p, nil
}

// fichaADistancia es una ficha v2 con otra versión en la firma: se lee igual,
// pero dice que la firmó un admin con su sesión desde otro lado.
func (s *Servicio) fichaADistancia(p Pedido, usuario string, vence time.Time) string {
	monto, credito, v := centavos(p.Monto), centavos(p.Credito), vence.Unix()
	return strings.Join([]string{versionDistancia, fmt.Sprint(monto), fmt.Sprint(credito), fmt.Sprint(v),
		b64(usuario), s.macCon(versionDistancia, p.Motivo, p.Clave, monto, credito, v, usuario)}, ".")
}

// DescripcionDelPedido es el renglón de la bitácora de una respuesta.
func DescripcionDelPedido(p PedidoADistancia) string {
	verbo := "Autorizó"
	if p.Estado == "rechazada" {
		verbo = "No autorizó"
	}
	d := verbo + " a distancia lo que pidió " + p.Quien + ": " + p.QueSeAutoriza
	if p.Detalle != "" {
		d += " (" + p.Detalle + ")"
	}
	if p.Sucursal != "" {
		d += " · " + p.Sucursal
	}
	return d
}
