package pagos

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Se cortó Mercado Pago (casos de la cuarta tanda, 74): el permiso de la
// cuenta conectada puede vencer o la dueña puede revocarlo desde Mercado
// Pago. Hasta acá eso se veía recién cuando un cliente no podía pagar. El
// primer 401 (o el refresh token rechazado) queda anotado en la fila, el
// inicio lo muestra con «Volver a conectar», y se borra al conectar de nuevo
// o al renovar bien.

// Rechazo es el último rechazo anotado de la cuenta conectada.
type Rechazo struct {
	Motivo string
	Desde  time.Time
}

// anotarRechazo deja anotado que Mercado Pago rechazó el permiso. Solo la
// primera vez guarda la hora: el inicio dice desde cuándo.
func (c *Conexion) anotarRechazo(ctx context.Context, motivo string) {
	if c == nil {
		return
	}
	if len([]rune(motivo)) > 300 {
		motivo = string([]rune(motivo)[:300])
	}
	if _, err := c.pool.Exec(context.WithoutCancel(ctx), `UPDATE mercadopago_conexion
		SET error = $1, error_at = coalesce(error_at, now()), updated_at = now() WHERE id = 1`, motivo); err != nil {
		slog.Default().Error("no se pudo anotar el rechazo de Mercado Pago", "error", err)
	}
}

// limpiarRechazo borra el rechazo: el permiso volvió a andar.
func (c *Conexion) limpiarRechazo(ctx context.Context) {
	if c == nil {
		return
	}
	if _, err := c.pool.Exec(ctx, `UPDATE mercadopago_conexion SET error = NULL, error_at = NULL
		WHERE id = 1 AND error IS NOT NULL`); err != nil {
		slog.Default().Error("no se pudo borrar el rechazo de Mercado Pago", "error", err)
	}
}

// UltimoRechazo es el rechazo anotado, o nil si la cuenta anda (o no hay).
func (c *Conexion) UltimoRechazo(ctx context.Context) (*Rechazo, error) {
	if c == nil {
		return nil, nil
	}
	var r Rechazo
	var motivo *string
	var desde *time.Time
	err := c.pool.QueryRow(ctx, `SELECT error, error_at FROM mercadopago_conexion WHERE id = 1`).Scan(&motivo, &desde)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (motivo == nil || desde == nil)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Motivo, r.Desde = *motivo, *desde
	return &r, nil
}

// esRechazoDePermiso: el token no sirve más (401/403, o el refresh token
// inválido que Mercado Pago contesta con 400 invalid_grant).
func esRechazoDePermiso(estado int, texto string) bool {
	return estado == http.StatusUnauthorized || estado == http.StatusForbidden ||
		(estado == http.StatusBadRequest && strings.Contains(texto, "invalid_grant"))
}

// Verificar le pregunta a Mercado Pago si el permiso de la cuenta conectada
// sigue andando (GET /users/me). Lo corre el worker cada día después de
// renovar: así un permiso revocado se ve en el inicio antes de que un
// cliente quiera pagar.
func (c *Conexion) Verificar(ctx context.Context, cfg Config, cli *http.Client) (map[string]any, error) {
	if c == nil || cfg.AccessToken != "" {
		return map[string]any{"verificado": false, "motivo": "sin cuenta conectada por OAuth"}, nil
	}
	cu, err := c.leer(ctx, c.pool, false)
	if err != nil || cu == nil {
		return map[string]any{"verificado": false, "motivo": "sin cuenta conectada"}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(cfg.API, "/")+"/users/me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cu.Token)
	res, err := cli.Do(req)
	if err != nil {
		// Sin red no se sabe nada: no se anota como desconectada, y la
		// tarea queda «sin hacer» en /admin/sistema.
		return map[string]any{"verificado": false, "aviso": "No se pudo preguntar a Mercado Pago: " + err.Error()}, nil
	}
	defer res.Body.Close()
	if esRechazoDePermiso(res.StatusCode, "") {
		c.anotarRechazo(ctx, "Mercado Pago rechazó el permiso de la cuenta conectada.")
		return map[string]any{"verificado": true, "rechazado": true, "estado": res.StatusCode}, nil
	}
	if res.StatusCode == http.StatusOK {
		c.limpiarRechazo(ctx)
	}
	return map[string]any{"verificado": true, "estado": res.StatusCode}, nil
}
