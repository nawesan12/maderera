package vigia

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/pruebas"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func chequeo(confirmar int) Chequeo {
	return Chequeo{Clave: "whatsapp", Nombre: "WhatsApp", Confirmar: confirmar}
}

var tokenVencido = Resultado{Estado: Falla, Titulo: "El bot de WhatsApp no contesta", Detalle: "El token de Meta venció.",
	QueHacer: "Hay que generar uno nuevo.", Llave: "token"}

// vueltas corre Decidir n veces, cada cinco minutos, y junta los avisos.
func vueltas(prev *Fila, ch Chequeo, r Resultado, desde time.Time, n int) (*Fila, []Aviso) {
	var avisos []Aviso
	for i := 0; i < n; i++ {
		f, a := Decidir(prev, ch, r, desde.Add(time.Duration(i)*5*time.Minute))
		prev = &f
		if a != nil {
			avisos = append(avisos, *a)
		}
	}
	return prev, avisos
}

// El caso del 22/12: el token vence. Un solo aviso aunque la vigía lo vea
// cada cinco minutos durante horas, con qué pasó y qué hacer; y uno de
// «volvió a andar» cuando se arregla.
func TestUnAvisoPorFallaYUnoCuandoVuelve(t *testing.T) {
	ch := chequeo(2)
	prev, avisos := vueltas(nil, ch, Resultado{Estado: Bien, Detalle: "Conectado."}, t0, 3)
	if len(avisos) != 0 || prev.UltimoBienAt == nil {
		t.Fatalf("andando no avisa: %v %+v", avisos, prev)
	}
	// Primera vuelta en falla: todavía no (Confirmar: 2, un corte de un
	// minuto no despierta a nadie). Segunda: avisa. Las 60 siguientes (cinco
	// horas): nada.
	prev, avisos = vueltas(prev, ch, tokenVencido, t0.Add(time.Hour), 62)
	if len(avisos) != 1 {
		t.Fatalf("un solo aviso en cinco horas: %d", len(avisos))
	}
	a := avisos[0]
	if a.Titulo != "El bot de WhatsApp no contesta" || a.Volvio || a.Estado != Falla ||
		!strings.Contains(a.Cuerpo(), "venció") || !strings.Contains(a.Cuerpo(), "generar uno nuevo") {
		t.Fatalf("el aviso dice qué pasó y qué hacer: %+v / %q", a, a.Cuerpo())
	}
	if prev.Seguidas != 62 || !prev.Desde.Equal(t0.Add(time.Hour)) {
		t.Fatalf("lleva la cuenta: %d desde %v", prev.Seguidas, prev.Desde)
	}
	// Vuelve a andar: un aviso que lo dice, con desde cuándo estaba mal.
	prev, avisos = vueltas(prev, ch, Resultado{Estado: Bien}, t0.Add(7*time.Hour), 5)
	if len(avisos) != 1 || !avisos[0].Volvio || avisos[0].Titulo != "WhatsApp volvió a andar" ||
		!strings.Contains(avisos[0].Cuerpo(), "22/12 a las 10:00") {
		t.Fatalf("volvió: %+v", avisos)
	}
	if prev.AvisadoLlave != nil {
		t.Fatalf("queda sin nada avisado")
	}
	// Se vuelve a romper: avisa de nuevo.
	_, avisos = vueltas(prev, ch, tokenVencido, t0.Add(9*time.Hour), 4)
	if len(avisos) != 1 {
		t.Fatalf("otra falla, otro aviso: %d", len(avisos))
	}
}

// Un corte de una sola vuelta no avisa, ni que cayó ni que volvió.
func TestUnCorteCortoNoAvisa(t *testing.T) {
	ch := chequeo(2)
	prev, _ := vueltas(nil, ch, Resultado{Estado: Bien}, t0, 1)
	prev, a1 := vueltas(prev, ch, tokenVencido, t0.Add(5*time.Minute), 1)
	_, a2 := vueltas(prev, ch, Resultado{Estado: Bien}, t0.Add(10*time.Minute), 1)
	if len(a1)+len(a2) != 0 {
		t.Fatalf("un corte corto no avisa: %v %v", a1, a2)
	}
}

// Si sigue roto al otro día, un recordatorio por día.
func TestRecordatorioPorDia(t *testing.T) {
	ch := chequeo(1)
	// 30 horas, una vuelta cada cinco minutos.
	_, avisos := vueltas(nil, ch, tokenVencido, t0, 30*12)
	if len(avisos) != 2 {
		t.Fatalf("el aviso y un recordatorio: %d", len(avisos))
	}
	if !strings.Contains(avisos[1].Cuerpo(), "Sigue igual") {
		t.Fatalf("el recordatorio lo dice: %q", avisos[1].Cuerpo())
	}
}

// Otra condición (el token que vence → el token vencido) es otro aviso; la
// atención avisa en la primera vuelta y, al resolverse, no manda «volvió».
func TestOtraCondicionOtroAviso(t *testing.T) {
	ch := chequeo(2)
	vence := Resultado{Estado: Atencion, Titulo: "El token de WhatsApp vence el 23/12 a las 09:00", Llave: "token-vence"}
	prev, avisos := vueltas(nil, ch, vence, t0, 10)
	if len(avisos) != 1 || avisos[0].Estado != Atencion {
		t.Fatalf("la atención avisa una vez, sin esperar: %+v", avisos)
	}
	prev, avisos = vueltas(prev, ch, tokenVencido, t0.Add(time.Hour), 3)
	if len(avisos) != 1 || avisos[0].Estado != Falla {
		t.Fatalf("el vencido es otro aviso: %+v", avisos)
	}
	// El disco al 85 % y después bien: sin «volvió».
	disco := Chequeo{Clave: "disco", Nombre: "Disco"}
	p2, a := vueltas(nil, disco, Resultado{Estado: Atencion, Titulo: "El disco está al 86 %", Llave: "85"}, t0, 3)
	_, b := vueltas(p2, disco, Resultado{Estado: Bien}, t0.Add(time.Hour), 2)
	if len(a) != 1 || len(b) != 0 {
		t.Fatalf("disco: %v %v", a, b)
	}
	_ = prev
}

// Lo que se muestra pero no se avisa (ya lo avisa otra tarea), y lo apagado.
func TestSinAvisoYApagado(t *testing.T) {
	ch := chequeo(1)
	_, avisos := vueltas(nil, ch, Resultado{Estado: Falla, Titulo: "ARCA no autoriza facturas", SinAviso: true}, t0, 5)
	if len(avisos) != 0 {
		t.Fatalf("sin aviso: %v", avisos)
	}
	prev, avisos := vueltas(nil, ch, tokenVencido, t0, 2)
	prev, b := vueltas(prev, ch, Resultado{Estado: Apagado}, t0.Add(time.Hour), 2)
	if len(avisos) != 1 || len(b) != 0 || prev.AvisadoLlave != nil {
		t.Fatalf("apagarlo no avisa y olvida lo avisado: %v %v", avisos, b)
	}
}

// notificador de mentira.
type anotador struct{ avisos []Aviso }

func (a *anotador) Notificar(_ context.Context, av Aviso) { a.avisos = append(a.avisos, av) }

// Contra la base: Correr guarda cada servicio, respeta la frecuencia de cada
// chequeo y no repite el aviso entre vueltas (lo avisado queda guardado).
func TestCorrerGuardaYNoRepite(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	ahora := t0
	not := &anotador{}
	v := Nuevo(pool, not, silencio).ConReloj(func() time.Time { return ahora })
	roto := true
	vecesWA, vecesDominio := 0, 0
	chequeos := []Chequeo{{Clave: "whatsapp", Nombre: "WhatsApp", Cada: 5 * time.Minute, Confirmar: 2,
		Revisar: func(context.Context) (Resultado, error) {
			vecesWA++
			if roto {
				return tokenVencido, nil
			}
			return Resultado{Estado: Bien, Detalle: "Conectado."}, nil
		}}, {Clave: "dominio", Nombre: "Dominio", Cada: 24 * time.Hour,
		Revisar: func(context.Context) (Resultado, error) {
			vecesDominio++
			return Resultado{Estado: Bien, Detalle: "Vale hasta 2027."}, nil
		}}, {Clave: "base", Nombre: "Base", Revisar: func(context.Context) (Resultado, error) {
		return Resultado{}, errors.New("no se pudo revisar")
	}}}
	// Una vuelta por minuto durante una hora, como el worker.
	for i := 0; i < 60; i++ {
		if _, err := v.Correr(ctx, chequeos); err != nil {
			t.Fatal(err)
		}
		ahora = ahora.Add(time.Minute)
	}
	if vecesWA != 12 || vecesDominio != 1 {
		t.Fatalf("cada uno a su ritmo: whatsapp %d, dominio %d", vecesWA, vecesDominio)
	}
	if len(not.avisos) != 1 || not.avisos[0].Clave != "whatsapp" {
		t.Fatalf("un solo aviso en una hora: %+v", not.avisos)
	}
	filas, err := v.Filas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(filas) != 2 || filas[0].Clave != "whatsapp" || filas[0].Estado != Falla || filas[0].AvisadoAt == nil ||
		filas[0].QueHacer != "Hay que generar uno nuevo." || filas[1].Clave != "dominio" {
		t.Fatalf("lo guardado, sin el que no se pudo revisar: %+v", filas)
	}
	// Otra vigía (el worker reiniciado) lee lo avisado y no lo repite.
	v2 := Nuevo(pool, not, silencio).ConReloj(func() time.Time { return ahora })
	for i := 0; i < 15; i++ {
		if _, err := v2.Correr(ctx, chequeos); err != nil {
			t.Fatal(err)
		}
		ahora = ahora.Add(time.Minute)
	}
	if len(not.avisos) != 1 {
		t.Fatalf("reiniciado no repite: %d", len(not.avisos))
	}
	roto = false
	for i := 0; i < 15; i++ {
		if _, err := v2.Correr(ctx, chequeos); err != nil {
			t.Fatal(err)
		}
		ahora = ahora.Add(time.Minute)
	}
	if len(not.avisos) != 2 || !not.avisos[1].Volvio {
		t.Fatalf("volvió a andar, una vez: %+v", not.avisos)
	}
	filas, _ = v.Filas(ctx)
	if filas[0].Estado != Bien || filas[0].UltimoBienAt == nil || filas[0].AvisadoAt != nil {
		t.Fatalf("anda: %+v", filas[0])
	}
}

// El correo: a los admins y a quien mantiene el sistema, sin repetir; si
// lo caído es el correo, solo el teléfono.
func TestAvisadorMandaAQuienCorresponde(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	exec(t, pool, `INSERT INTO "user" (id, name, email) VALUES ('a', 'Dueña', 'duena@prueba.test'), ('v', 'Vende', 'vende@prueba.test'),
		('n', 'Nahuel', 'sistema@prueba.test')`)
	exec(t, pool, `INSERT INTO profiles (user_id, role, staff_role) VALUES ('a', 'staff', 'admin'), ('v', 'staff', 'vendedor'), ('n', 'staff', 'admin')`)
	correo := &correoDePrueba{}
	cfg := Config{Correos: " sistema@prueba.test, otro@prueba.test ,nada"}
	// Antes de entregar el sistema (VIGIA_AVISAR_ADMINS apagado), a la
	// dueña no le llega nada: solo a quien mantiene el sistema.
	if (Config{}).ConAdmins() || !(Config{AvisarAdmins: "si"}).ConAdmins() {
		t.Fatal("VIGIA_AVISAR_ADMINS: apagado por omisión, «si» lo prende")
	}
	sinAdmins := &Avisador{Pool: pool, Envio: avisos.Nuevo(pool, correo, "", silencio), Sitio: "https://mjbj.test", Extra: cfg.Lista(), Log: silencio}
	_, a := Decidir(nil, chequeo(1), tokenVencido, t0)
	sinAdmins.Notificar(ctx, *a)
	var para []string
	for _, m := range correo.enviados {
		para = append(para, m.Para)
	}
	if !reflect.DeepEqual(para, []string{"sistema@prueba.test", "otro@prueba.test"}) {
		t.Fatalf("sin los admins, a quién: %v", para)
	}
	correo.enviados = nil
	av := &Avisador{Pool: pool, Envio: avisos.Nuevo(pool, correo, "", silencio), Sitio: "https://mjbj.test", Extra: cfg.Lista(), AvisarAdmins: true, Log: silencio}
	av.Notificar(ctx, *a)
	para = nil
	for _, m := range correo.enviados {
		para = append(para, m.Para)
	}
	if !reflect.DeepEqual(para, []string{"duena@prueba.test", "sistema@prueba.test", "otro@prueba.test"}) {
		t.Fatalf("a quién: %v", para)
	}
	m := correo.enviados[0]
	if m.Asunto != "El bot de WhatsApp no contesta" || !strings.Contains(m.Texto, "Hay que generar uno nuevo.") ||
		!strings.Contains(m.HTML, "https://mjbj.test/admin/sistema") {
		t.Fatalf("el correo: %q %q", m.Asunto, m.Texto)
	}
	correo.enviados = nil
	_, a = Decidir(nil, Chequeo{Clave: "correo", Nombre: "Correo"}, Resultado{Estado: Falla, Titulo: "Los correos no están saliendo"}, t0)
	av.Notificar(ctx, *a)
	if len(correo.enviados) != 0 {
		t.Fatalf("con el correo caído no se intenta por correo")
	}
}

type correoDePrueba struct{ enviados []email.Mensaje }

func (c *correoDePrueba) Nombre() string { return "prueba" }
func (c *correoDePrueba) Real() bool     { return true }
func (c *correoDePrueba) Enviar(_ context.Context, m email.Mensaje) email.Resultado {
	c.enviados = append(c.enviados, m)
	return email.Resultado{Enviado: true, ID: "<id>"}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}
