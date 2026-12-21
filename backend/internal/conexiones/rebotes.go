package conexiones

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Los rebotes que llegan después (casos de la cuarta tanda, 72). El
// servidor propio acepta el correo y lo entrega más tarde: si la casilla del
// cliente no existe, el rechazo vuelve como un aviso de no entrega (DSN,
// RFC 3464) a la casilla que manda los avisos. Una tarea la lee cada hora,
// marca la dirección como rebotada y el correo que rebotó, y deja el aviso
// leído. El rechazo que el servidor da en el momento ya queda marcado al
// mandar (avisos.EsRebote).

// ReboteLeido es una dirección que rebotó según un aviso de no entrega.
type ReboteLeido struct {
	Para      string
	Motivo    string
	MessageID string
}

// LeerAvisoDeNoEntrega saca las direcciones que fallaron de un aviso de no
// entrega (multipart/report; report-type=delivery-status). Solo las que
// fallaron de forma definitiva (Action: failed, Status 5.x.x); un «delayed»
// no es un rebote. Nil si el correo no es un aviso de no entrega.
func LeerAvisoDeNoEntrega(crudo []byte) []ReboteLeido {
	m, err := mail.ReadMessage(bytes.NewReader(crudo))
	if err != nil {
		return nil
	}
	tipo, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || tipo != "multipart/report" || !strings.EqualFold(params["report-type"], "delivery-status") || params["boundary"] == "" {
		return nil
	}
	var out []ReboteLeido
	var original string
	mr := multipart.NewReader(m.Body, params["boundary"])
	var estados [][]textproto.MIMEHeader
	for {
		parte, err := mr.NextPart()
		if err != nil {
			break
		}
		t, _, _ := mime.ParseMediaType(parte.Header.Get("Content-Type"))
		cuerpo, _ := io.ReadAll(io.LimitReader(parte, 1<<20))
		switch t {
		case "message/delivery-status", "message/global-delivery-status":
			estados = append(estados, bloques(cuerpo))
		case "message/rfc822", "text/rfc822-headers", "message/global", "message/global-headers":
			if h, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(cuerpo))).ReadMIMEHeader(); err == nil || len(h) > 0 {
				original = strings.Trim(h.Get("Message-Id"), "<> ")
			}
		}
	}
	for _, bs := range estados {
		// El primer bloque es del mensaje; los demás, uno por destinatario.
		for _, b := range bs {
			para := direccionDe(b.Get("Final-Recipient"))
			if para == "" {
				para = direccionDe(b.Get("Original-Recipient"))
			}
			if para == "" {
				continue
			}
			accion := strings.ToLower(strings.TrimSpace(b.Get("Action")))
			estado := strings.TrimSpace(b.Get("Status"))
			if accion != "failed" && !strings.HasPrefix(estado, "5") {
				continue
			}
			motivo := strings.TrimSpace(b.Get("Diagnostic-Code"))
			if i := strings.Index(motivo, ";"); i >= 0 {
				motivo = strings.TrimSpace(motivo[i+1:])
			}
			if motivo == "" {
				motivo = "Rechazado (" + estado + ")"
			}
			out = append(out, ReboteLeido{Para: para, Motivo: motivo, MessageID: original})
		}
	}
	return out
}

// bloques lee los grupos de cabeceras del delivery-status, separados por
// una línea en blanco.
func bloques(cuerpo []byte) []textproto.MIMEHeader {
	var out []textproto.MIMEHeader
	r := textproto.NewReader(bufio.NewReader(bytes.NewReader(cuerpo)))
	for i := 0; i < 50; i++ {
		h, err := r.ReadMIMEHeader()
		if len(h) > 0 {
			out = append(out, h)
		}
		if err != nil {
			break
		}
	}
	return out
}

// direccionDe saca la dirección de «rfc822; nombre@dominio».
func direccionDe(v string) string {
	if i := strings.Index(v, ";"); i >= 0 {
		v = v[i+1:]
	}
	v = strings.ToLower(strings.Trim(strings.TrimSpace(v), "<>"))
	if !pareceCorreo.MatchString(v) {
		return ""
	}
	return v
}

// ConfigRebotes es la casilla que manda los avisos (la misma del SMTP).
type ConfigRebotes struct {
	Host    string `env:"SMTP_HOST"`
	Usuario string `env:"SMTP_USUARIO"`
	Clave   string `env:"SMTP_CLAVE"`
	// PuertoIMAP: el IMAP del mismo servidor (Stalwart: 993).
	PuertoIMAP int `env:"IMAP_PUERTO" envDefault:"993"`
	// NombreTLS: el nombre del certificado si el host es interno.
	NombreTLS string `env:"SMTP_NOMBRE_TLS"`
}

// Configurada dice si hay con qué leer la casilla.
func (c ConfigRebotes) Configurada() bool {
	return strings.TrimSpace(c.Host) != "" && c.Usuario != "" && c.Clave != ""
}

// LeerRebotes revisa la bandeja de la casilla que manda los avisos: los
// avisos de no entrega sin leer, de la última semana.
func (s *Servicio) LeerRebotes(ctx context.Context, c ConfigRebotes) (map[string]any, error) {
	if !c.Configurada() {
		return map[string]any{"rebotes": "sin casilla configurada"}, nil
	}
	nombre := c.NombreTLS
	if nombre == "" {
		nombre = c.Host
	}
	cli, err := imapclient.DialTLS(net.JoinHostPort(c.Host, fmt.Sprint(c.PuertoIMAP)), &imapclient.Options{
		TLSConfig: &tls.Config{ServerName: nombre, MinVersion: tls.VersionTLS12},
		Dialer:    &net.Dialer{Timeout: 15 * time.Second},
	})
	if err != nil {
		return nil, fmt.Errorf("conectando al IMAP para leer los rebotes: %w", err)
	}
	defer cli.Close()
	go func() {
		select {
		case <-ctx.Done():
			_ = cli.Close()
		case <-cli.Closed():
		}
	}()
	if err := cli.Login(c.Usuario, c.Clave).Wait(); err != nil {
		return nil, fmt.Errorf("entrando al IMAP para leer los rebotes: %w", err)
	}
	defer cli.Logout()
	if _, err := cli.Select("INBOX", nil).Wait(); err != nil {
		return nil, err
	}
	criterio := &imap.SearchCriteria{
		NotFlag: []imap.Flag{imap.FlagSeen},
		Since:   s.ahora().AddDate(0, 0, -7),
		Header:  []imap.SearchCriteriaHeaderField{{Key: "Content-Type", Value: "delivery-status"}},
	}
	res, err := cli.UIDSearch(criterio, nil).Wait()
	if err != nil {
		return nil, err
	}
	uids := res.AllUIDs()
	if len(uids) > 200 {
		uids = uids[:200]
	}
	marcados := 0
	for _, uid := range uids {
		set := imap.UIDSetNum(uid)
		cuerpo := &imap.FetchItemBodySection{Peek: true}
		msgs, err := cli.Fetch(set, &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{cuerpo}}).Collect()
		if err != nil || len(msgs) == 0 {
			continue
		}
		for _, r := range LeerAvisoDeNoEntrega(msgs[0].FindBodySection(cuerpo)) {
			s.avisos.MarcarRebote(ctx, r.Para, r.Motivo, r.MessageID)
			marcados++
		}
		_ = cli.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}, Silent: true}, nil).Close()
	}
	return map[string]any{"avisosLeidos": len(uids), "rebotes": marcados}, nil
}
