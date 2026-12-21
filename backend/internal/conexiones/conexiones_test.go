package conexiones

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/fiscal"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

// certificado arma un certificado autofirmado que vence en `vence`, como el
// que da ARCA (casos de la cuarta tanda, 73: el real todavía no está).
func certificado(t *testing.T, vence time.Time) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	plantilla := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "mjbj-prueba"},
		NotBefore: vence.AddDate(-2, 0, 0), NotAfter: vence}
	der, err := x509.CreateCertificate(rand.Reader, plantilla, plantilla, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func entornoCon(vars map[string]string) fiscal.Entorno {
	return func(k string) string { return vars[k] }
}

type correoDePrueba struct {
	falla    string
	temporal bool
	enviados []email.Mensaje
}

func (c *correoDePrueba) Nombre() string { return "prueba" }
func (c *correoDePrueba) Real() bool     { return true }
func (c *correoDePrueba) Enviar(_ context.Context, m email.Mensaje) email.Resultado {
	c.enviados = append(c.enviados, m)
	if c.falla != "" {
		return email.Resultado{Error: c.falla, Temporal: c.temporal}
	}
	return email.Resultado{Enviado: true, ID: "<id-" + m.Para + ">"}
}

func armar(t *testing.T, correo email.Proveedor, entorno fiscal.Entorno) *Servicio {
	pool := pruebas.Base(t)
	return Nuevo(Opciones{Pool: pool, Log: silencio, Correo: correo, Avisos: avisos.Nuevo(pool, correo, "", silencio),
		Entorno: entorno, Privada: t.TempDir()})
}

func (s *Servicio) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (s *Servicio) contar(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 73: el aviso a 30, 7 y 1 días, una sola vez por umbral; el inicio lo
// muestra desde los 30; otro certificado vuelve a avisar.
func TestElCertificadoDeArcaAvisaConTiempo(t *testing.T) {
	ahora := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	vence := ahora.Add(25 * 24 * time.Hour)
	vars := map[string]string{"ARCA_CERTIFICADO": certificado(t, vence)}
	correo := &correoDePrueba{}
	s := armar(t, correo, entornoCon(vars))
	s.ahora = func() time.Time { return ahora }
	s.exec(t, `INSERT INTO "user" (id, name, email) VALUES ('a', 'Dueña', 'duena@prueba.test'), ('v', 'Vende', 'vende@prueba.test')`)
	s.exec(t, `INSERT INTO profiles (user_id, role, staff_role) VALUES ('a', 'staff', 'admin'), ('v', 'staff', 'vendedor')`)

	c := s.arca()
	if c.Estado != PorVencer || c.Aviso != "El certificado de ARCA vence en 25 días" || c.Accion == nil || c.Accion.Href != GuiaCertificado {
		t.Fatalf("a 25 días: %+v", c)
	}
	r, err := s.AvisarCertificado(context.Background(), nil, "https://mjbj.test")
	if err != nil || r["avisado"] != 30 || len(correo.enviados) != 1 || correo.enviados[0].Para != "duena@prueba.test" {
		t.Fatalf("aviso de los 30: %v %v %d", r, err, len(correo.enviados))
	}
	if !strings.Contains(correo.enviados[0].HTML, GuiaCertificado) {
		t.Fatalf("el correo lleva a la guía")
	}
	// El mismo día otra vez (o mañana, dentro del mismo umbral): nada.
	if r, _ := s.AvisarCertificado(context.Background(), nil, ""); r["avisado"] != "ya" || len(correo.enviados) != 1 {
		t.Fatalf("repetido: %v", r)
	}
	// A 7 y a 1 día, uno más cada vez.
	for _, d := range []int{7, 1} {
		s.ahora = func() time.Time { return vence.Add(-time.Duration(d)*24*time.Hour + time.Hour) }
		if r, _ := s.AvisarCertificado(context.Background(), nil, ""); r["avisado"] != d {
			t.Fatalf("a %d días: %v", d, r)
		}
	}
	if len(correo.enviados) != 3 {
		t.Fatalf("tres avisos: %d", len(correo.enviados))
	}
	// Vencido: rojo en el inicio.
	s.ahora = func() time.Time { return vence.Add(48 * time.Hour) }
	if c := s.arca(); c.Estado != Desconectada || !strings.Contains(c.Aviso, "venció") {
		t.Fatalf("vencido: %+v", c)
	}
	// Uno nuevo, a un año: sin aviso y, si llega a los 30, avisa de nuevo.
	vars["ARCA_CERTIFICADO"] = certificado(t, ahora.AddDate(1, 0, 0))
	s.ahora = func() time.Time { return ahora }
	if c := s.arca(); c.Estado != Conectada || c.Aviso != "" {
		t.Fatalf("nuevo: %+v", c)
	}
	if r, _ := s.AvisarCertificado(context.Background(), nil, ""); r["avisado"] != nil {
		t.Fatalf("a un año no avisa: %v", r)
	}
	// Sin certificado: sin conectar, sin aviso.
	delete(vars, "ARCA_CERTIFICADO")
	if c := s.arca(); c.Estado != SinConectar || c.Aviso != "" {
		t.Fatalf("sin certificado: %+v", c)
	}
	vars["ARCA_CERTIFICADO"] = "-----BEGIN CERTIFICATE-----\nnada\n-----END CERTIFICATE-----"
	if c := s.arca(); c.Estado != Desconectada {
		t.Fatalf("ilegible: %+v", c)
	}
}

func TestUmbralDeAviso(t *testing.T) {
	for d, u := range map[int]int{45: -1, 31: -1, 30: 30, 8: 30, 7: 7, 2: 7, 1: 1, 0: 0, -3: 0} {
		if g := fiscal.UmbralDeAviso(d); g != u {
			t.Errorf("%d días: %d, quería %d", d, g, u)
		}
	}
}

// 74: Mercado Pago rechazó el permiso: el inicio lo dice con «Volver a
// conectar», y se borra al volver a conectar.
func TestMercadoPagoDesconectadoEnElInicio(t *testing.T) {
	s := armar(t, &correoDePrueba{}, entornoCon(nil))
	c, err := s.mercadoPago(context.Background())
	if err != nil || c.Estado != SinConectar || c.Aviso != "" {
		t.Fatalf("sin conectar no es un aviso: %+v %v", c, err)
	}
	// (El rechazo y el «Volver a conectar» se prueban en pagos, con la
	// cuenta conectada de verdad: TestPermisoRevocadoDeMercadoPago.)

	// WhatsApp: el diagnóstico de cada día dice que Meta no acepta el token.
	s.wa.PhoneNumberID, s.wa.AccessToken = "123", "EAAG-vencido"
	if c, err := s.whatsapp(context.Background()); err != nil || c.Estado != Conectada {
		t.Fatalf("sin diagnóstico: %+v %v", c, err)
	}
	s.exec(t, `INSERT INTO whatsapp_sesion (diagnostico, diagnostico_at, updated_at) VALUES
		('{"puntos":[{"clave":"token","titulo":"Token","estado":"error","detalle":"Meta no lo acepta"}]}', now(), now())`)
	c, err = s.whatsapp(context.Background())
	if err != nil || c.Estado != Desconectada || c.Aviso != "WhatsApp está desconectado" || c.Accion == nil {
		t.Fatalf("token vencido: %+v %v", c, err)
	}
	avisos, err := s.Avisos(context.Background())
	if err != nil || len(avisos) != 1 || avisos[0].Clave != "whatsapp" {
		t.Fatalf("avisos del inicio: %+v %v", avisos, err)
	}
}

// 72: el correo queda guardado para reenviarlo; el que rebota queda
// marcado en la dirección (y la ficha), y reenviarlo bien lo desmarca. El
// que lleva un link de acceso no se guarda.
func TestCorreosRebotesYReenvio(t *testing.T) {
	correo := &correoDePrueba{}
	s := armar(t, correo, entornoCon(nil))
	ctx := context.Background()
	s.exec(t, `INSERT INTO "user" (id, name, email) VALUES ('a', 'Dueña', 'duena@prueba.test')`)
	s.exec(t, `INSERT INTO customers (nombre, email) VALUES ('Marta Giménez', 'Marta@Prueba.test ')`)
	ses := &auth.Sesion{UserID: "a", Rol: sqlc.UserRoleStaff}

	correo.falla = "550 5.1.1 <marta@prueba.test>: Recipient address rejected: User unknown"
	s.avisos.Despachar(ctx, avisos.Despacho{Evento: "recibo_emitido", Para: "marta@prueba.test",
		Correo:   avisos.Correo{Asunto: "Tu recibo", HTML: "<p>Recibo</p>", Texto: "Recibo"},
		Adjuntos: []email.Adjunto{{Nombre: "REC-1.pdf", Contenido: []byte("%PDF-1"), Tipo: "application/pdf"}}})
	s.avisos.Despachar(ctx, avisos.Despacho{Evento: "enlace_ingreso", Para: "marta@prueba.test",
		Correo: avisos.Correo{Asunto: "Entrá", HTML: "<a href='x?token=secreto'>Entrar</a>"}})

	d, err := s.DeUnaDireccion(ctx, " MARTA@prueba.test")
	if err != nil {
		t.Fatal(err)
	}
	if d.Rebote == nil || !strings.Contains(d.Rebote.Motivo, "User unknown") || len(d.Clientes) != 1 || len(d.Correos) != 2 {
		t.Fatalf("la dirección: %+v", d)
	}
	var recibo, link Correo
	for _, c := range d.Correos {
		if c.Que == "Recibo" {
			recibo = c
		} else {
			link = c
		}
	}
	if recibo.Estado != "reboto" || !recibo.Reenviable || link.Reenviable || !link.ConLink {
		t.Fatalf("estados: %+v %+v", recibo, link)
	}
	if n := s.contar(t, `SELECT count(*)::int FROM notifications_log WHERE reenvio::text LIKE '%secreto%'`); n != 0 {
		t.Fatalf("el link de acceso quedó guardado")
	}
	if _, err := s.Reenviar(ctx, ses, link.ID, ""); estado(err) != 422 {
		t.Fatalf("el link no se reenvía: %v", err)
	}
	if _, err := s.Reenviar(ctx, ses, recibo.ID, "no-es-un-correo"); estado(err) != 422 {
		t.Fatalf("a una dirección que no es: %v", err)
	}
	// Corregida la dirección, sale con el mismo asunto y el mismo adjunto.
	correo.falla = ""
	r, err := s.Reenviar(ctx, ses, recibo.ID, "marta.gimenez@prueba.test")
	if err != nil || r.Estado != "enviado" || r.Para != "marta.gimenez@prueba.test" {
		t.Fatalf("reenvío: %+v %v", r, err)
	}
	ultimo := correo.enviados[len(correo.enviados)-1]
	if ultimo.Asunto != "Tu recibo" || len(ultimo.Adjuntos) != 1 || string(ultimo.Adjuntos[0].Contenido) != "%PDF-1" {
		t.Fatalf("el mismo correo: %+v", ultimo)
	}
	// Reenviado bien a la misma dirección, deja de figurar como rebotada.
	if _, err := s.Reenviar(ctx, ses, recibo.ID, ""); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.DeUnaDireccion(ctx, "marta@prueba.test"); d.Rebote != nil {
		t.Fatalf("sigue rebotada: %+v", d.Rebote)
	}
	if n := s.contar(t, `SELECT count(*)::int FROM audit_log WHERE entidad = 'correo'`); n != 2 {
		t.Fatalf("bitácora: %d", n)
	}
	// Un rechazo temporal (el tope de Hostinger) no es un rebote.
	correo.falla, correo.temporal = "421 4.7.0 Too many messages", true
	s.avisos.Despachar(ctx, avisos.Despacho{Evento: "recibo_emitido", Para: "otro@prueba.test", Correo: avisos.Correo{Asunto: "x", HTML: "x"}})
	if n := s.contar(t, `SELECT count(*)::int FROM correos_rebotados WHERE email = 'otro@prueba.test'`); n != 0 {
		t.Fatalf("un 4xx marcó rebote")
	}
	if _, err := s.DeUnaDireccion(ctx, "nada"); estado(err) != 422 {
		t.Fatalf("buscar algo que no es un correo: %v", err)
	}
}

func estado(err error) int {
	var p *plataforma.Problema
	if errors.As(err, &p) {
		return p.Estado
	}
	return 0
}

// 72: el aviso de no entrega que llega después (DSN, RFC 3464).
func TestLeerAvisoDeNoEntrega(t *testing.T) {
	dsn := "From: MAILER-DAEMON@mjbj.com.ar\r\n" +
		"To: pedidos@mjbj.com.ar\r\n" +
		"Subject: Undelivered Mail Returned to Sender\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/report; report-type=delivery-status; boundary=\"B\"\r\n\r\n" +
		"--B\r\nContent-Type: text/plain\r\n\r\nNo se pudo entregar.\r\n" +
		"--B\r\nContent-Type: message/delivery-status\r\n\r\n" +
		"Reporting-MTA: dns; mail.mjbj.com.ar\r\n\r\n" +
		"Final-Recipient: rfc822; Juan@Ejemplo.com\r\nAction: failed\r\nStatus: 5.1.1\r\n" +
		"Diagnostic-Code: smtp; 550 5.1.1 The email account that you tried to reach does not exist\r\n\r\n" +
		"Final-Recipient: rfc822; tarde@ejemplo.com\r\nAction: delayed\r\nStatus: 4.4.1\r\n\r\n" +
		"--B\r\nContent-Type: text/rfc822-headers\r\n\r\nMessage-ID: <abc@mjbj.com.ar>\r\nSubject: Tu recibo\r\n\r\n" +
		"--B--\r\n"
	r := LeerAvisoDeNoEntrega([]byte(dsn))
	if len(r) != 1 || r[0].Para != "juan@ejemplo.com" || r[0].MessageID != "abc@mjbj.com.ar" || !strings.Contains(r[0].Motivo, "does not exist") {
		t.Fatalf("rebotes: %+v", r)
	}
	if LeerAvisoDeNoEntrega([]byte("Subject: hola\r\n\r\nnada")) != nil {
		t.Fatalf("un correo común no es un rebote")
	}
}

// 75: la exportación la pide el admin, la arma el trabajo de la cola, lleva
// una carpeta por tema y nunca una clave ni un token.
func TestLaExportacionCompleta(t *testing.T) {
	s := armar(t, &correoDePrueba{}, entornoCon(nil))
	ctx := context.Background()
	s.exec(t, `INSERT INTO "user" (id, name, email) VALUES ('a', 'Dueña', 'duena@prueba.test')`)
	s.exec(t, `INSERT INTO customers (nombre, email, notas) VALUES ('=HYPERLINK("x")', 'a@b.test', 'Paga los viernes')`)
	s.exec(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, total) VALUES ('PED-1', 'Marta', 'mostrador', 1234.5, 1234.5)`)
	ses := &auth.Sesion{UserID: "a", Rol: sqlc.UserRoleStaff}

	if _, err := s.PedirExportacion(ctx, ses, "pdf"); estado(err) != 422 {
		t.Fatalf("formato: %v", err)
	}
	id, err := s.PedirExportacion(ctx, ses, "csv")
	if err != nil {
		t.Fatal(err)
	}
	// Dos clics, una sola.
	if otra, _ := s.PedirExportacion(ctx, ses, "csv"); otra != id {
		t.Fatalf("dos exportaciones: %s %s", id, otra)
	}
	if n := s.contar(t, `SELECT count(*)::int FROM trabajos WHERE tipo = $1`, TrabajoExportacion); n != 1 {
		t.Fatalf("encolada: %d", n)
	}
	carga, _ := json.Marshal(map[string]string{"id": id})
	if err := s.ManejadorExportacion()(ctx, carga); err != nil {
		t.Fatal(err)
	}
	xs, err := s.Exportaciones(ctx)
	if err != nil || len(xs) != 1 || xs[0].Estado != "lista" || xs[0].Tamano == nil || xs[0].VenceAt == nil {
		t.Fatalf("lista: %+v %v", xs, err)
	}
	b, nombre, err := s.Archivo(ctx, ses, id)
	if err != nil || !strings.HasPrefix(nombre, "mjbj-datos-") {
		t.Fatalf("archivo: %s %v", nombre, err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	archivos := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		c, _ := io.ReadAll(r)
		archivos[f.Name] = string(c)
	}
	for _, quiero := range []string{"clientes/clientes.csv", "ventas/pedidos.csv", "productos/productos.csv", "facturas/comprobantes.csv", "compras/proveedores.csv"} {
		if _, ok := archivos[quiero]; !ok {
			t.Errorf("falta %s", quiero)
		}
	}
	if c := archivos["clientes/clientes.csv"]; !strings.Contains(c, `"'=HYPERLINK(""x"")"`) || !strings.Contains(c, "Paga los viernes") {
		t.Errorf("clientes sin fórmulas: %s", c)
	}
	if p := archivos["ventas/pedidos.csv"]; strings.Contains(p, "public_token") || !strings.Contains(p, "1234,5") {
		t.Errorf("pedidos: %s", p)
	}
	for nombre, c := range archivos {
		if strings.Contains(strings.SplitN(c, "\n", 2)[0], "token") {
			t.Errorf("%s lleva un token", nombre)
		}
	}
	if n := s.contar(t, `SELECT count(*)::int FROM audit_log WHERE entidad = 'exportacion'`); n != 2 {
		t.Fatalf("bitácora (pedir y bajar): %d", n)
	}
	// A los 7 días se borra.
	s.exec(t, `UPDATE exportaciones SET vence_at = now() - interval '1 minute'`)
	if r, err := s.Vencer(ctx); err != nil || r["vencidas"] != 1 {
		t.Fatalf("vencer: %v %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(s.carpeta(), id+".zip")); !os.IsNotExist(err) {
		t.Fatalf("el archivo sigue: %v", err)
	}
	if _, _, err := s.Archivo(ctx, ses, id); estado(err) != 404 {
		t.Fatalf("vencida: %v", err)
	}
}
