package whatsapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Casos de operación y fallas (docs/casos-de-operacion-y-fallas.md, 1): el
// token de Meta venció. El bot no se queda callado: la conversación pasa a
// una persona, con el motivo que le dice que desde la bandeja tampoco va a
// salir, y llega el aviso.
func TestBotConElTokenVencidoPasaAPersonaYDiceQueLlame(t *testing.T) {
	b := armarBot(t)
	b.conAvisos()
	b.wa.ConProveedor(&proveedorConError{Demo: &Demo{}, codigo: 190})
	jid := "5492235550290"
	b.texto(jid, "hola, tienen fenólico de 18?")
	var motivo string
	if err := b.pool.QueryRow(b.ctx, `select coalesce(bot_motivo, '') from whatsapp_conversaciones where wa_jid = $1`, jid).Scan(&motivo); err != nil {
		t.Fatal(err)
	}
	if b.estado(jid) != "derivada" || motivo != "El bot no pudo contestar: WhatsApp no está mandando mensajes. Llamalo por teléfono." ||
		b.avisos(tituloNoSalio) != 1 {
		t.Fatalf("token vencido: estado %s, motivo %q, %d avisos", b.estado(jid), motivo, b.avisos(tituloNoSalio))
	}
	// Y queda el 190 en el mensaje, que es lo que lee la vigía del worker.
	var codigo int
	if err := b.pool.QueryRow(b.ctx, `select coalesce(error_codigo, 0) from whatsapp_mensajes where direccion = 'saliente' and estado = 'fallido'`).Scan(&codigo); err != nil || codigo != 190 {
		t.Fatalf("el código: %d %v", codigo, err)
	}
}

func TestMotivoNoSalio(t *testing.T) {
	if m := MotivoNoSalio(&ErrorDeEnvio{Accion: AccionTope}); !strings.Contains(m, "tope") {
		t.Fatalf("tope: %q", m)
	}
	if m := MotivoNoSalio(&ErrorDeEnvio{Accion: AccionOtroMedio}); m != "El bot no pudo contestar." {
		t.Fatalf("un cliente sin WhatsApp: %q", m)
	}
}

// El token temporal (24 h) se ve antes de que venza: debug_token de Meta.
func TestVenceElToken(t *testing.T) {
	vence := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	expira := vence.Unix()
	var pedido, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedido, auth = r.URL.String(), r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"is_valid":true,"expires_at":` + strconv.FormatInt(expira, 10) + `}}`))
	}))
	defer srv.Close()
	c := NuevoCloud(Config{PhoneNumberID: "1", AccessToken: "EAAtemporal", GraphURL: srv.URL})
	got := c.VenceElToken(context.Background())
	if got == nil || !got.Equal(vence) || !strings.Contains(pedido, "debug_token?input_token=EAAtemporal") || auth != "Bearer EAAtemporal" {
		t.Fatalf("temporal: %v %s %s", got, pedido, auth)
	}
	// El permanente del usuario del sistema: expires_at 0.
	expira = 0
	if got := c.VenceElToken(context.Background()); got != nil {
		t.Fatalf("permanente: %v", got)
	}
	// Sin credenciales, ni se pregunta.
	if got := NuevoCloud(Config{}).VenceElToken(context.Background()); got != nil {
		t.Fatalf("sin credenciales: %v", got)
	}
}
