package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// El correo verificado (17/12/2026).
//
// Un pedido hecho sin cuenta queda sin cliente aunque la persona se cree una
// cuenta después con el mismo correo, y lo unía el local a mano. Unirlo solo
// exige saber que la cuenta es de quien tiene ese correo: si no, cualquiera
// que se registre con un correo ajeno se queda con los pedidos de otro (por
// eso checkout.clientePorCorreo no ata nada sin sesión, auditoría del 30/10).
//
// El correo queda verificado cuando la persona abre un link que solo le pudo
// llegar a esa casilla: el de confirmar el correo, que sale al registrarse, o
// el link mágico de /ingresar. El de activación no cuenta: el panel lo copia
// o lo manda por WhatsApp. En ese momento, y solo esa vez, corre AlVerificar
// en la misma transacción que marca `email_verified`: si falla, el correo
// sigue sin verificar y el próximo link lo vuelve a intentar.
const (
	// EnlaceVerificar es el link de «Confirmá tu correo» del registro. Abre
	// la sesión como el de ingreso.
	EnlaceVerificar = "verificar"
	// VenceVerificar: una semana, lo que tarda alguien en mirar el correo
	// que no esperaba.
	VenceVerificar = 7 * 24 * time.Hour
)

// AlVerificar es lo que pasa cuando una cuenta prueba su correo por primera
// vez, adentro de la transacción que lo marca (pedidos.UnirLoDelCorreo).
type AlVerificar func(ctx context.Context, tx pgx.Tx, ses *Sesion) error

// ConAlVerificar le da al servicio qué hacer al verificar un correo. Va
// así porque auth no importa pedidos (pedidos importa auth).
func (s *Servicio) ConAlVerificar(f AlVerificar) *Servicio {
	s.alVerificar = f
	return s
}

// verificaElCorreo dice si abrir un link de ese tipo prueba el correo.
func verificaElCorreo(proposito string) bool {
	return proposito == EnlaceIngreso || proposito == EnlaceVerificar || proposito == EnlaceInvitacion
}

// VerificarCorreo marca el correo de la sesión como verificado y, si es la
// primera vez, corre AlVerificar en la misma transacción. Devuelve si lo
// verificó ahora.
func (s *Servicio) VerificarCorreo(ctx context.Context, ses *Sesion) (bool, error) {
	ahora := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		t, err := tx.Exec(ctx, `UPDATE "user" SET email_verified = true, updated_at = $2 WHERE id = $1 AND NOT email_verified`,
			ses.UserID, s.ahora())
		if err != nil {
			return err
		}
		if t.RowsAffected() == 0 {
			return nil
		}
		ahora = true
		if s.alVerificar != nil {
			return s.alVerificar(ctx, tx, ses)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return ahora, nil
}

// verificarAlEntrar es VerificarCorreo sin frenar la entrada: quien abrió
// el link entra igual, y lo que no se pudo hacer queda para el próximo.
func (s *Servicio) verificarAlEntrar(ctx context.Context, ses *Sesion, proposito string) {
	if ses == nil || !verificaElCorreo(proposito) {
		return
	}
	if _, err := s.VerificarCorreo(ctx, ses); err != nil {
		slog.Default().Error("no se pudo verificar el correo al entrar con el link", "usuario", ses.UserID, "error", err)
	}
}

// CorreoVerificado dice si la cuenta ya probó su correo.
func (s *Servicio) CorreoVerificado(ctx context.Context, userID string) (bool, error) {
	var v bool
	err := s.pool.QueryRow(ctx, `SELECT email_verified FROM "user" WHERE id = $1`, userID).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return v, err
}

// EnlaceDeVerificacion arma un link nuevo de «Confirmá tu correo» para la
// cuenta, o vacío si ya está verificada (o es del personal, que entra solo
// con clave). El nuevo anula al anterior.
func (s *Servicio) EnlaceDeVerificacion(ctx context.Context, ses *Sesion) (string, error) {
	if ses == nil || ses.EsStaff() {
		return "", nil
	}
	v, err := s.CorreoVerificado(ctx, ses.UserID)
	if err != nil || v {
		return "", err
	}
	return NuevoEnlace(ctx, s.pool, ses.UserID, EnlaceVerificar, VenceVerificar, s.ahora())
}
