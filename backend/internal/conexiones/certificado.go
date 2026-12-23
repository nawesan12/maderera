package conexiones

import (
	"context"
	"strings"
	"time"

	"mjbj/internal/avisos"
	"mjbj/internal/bitacora"
	"mjbj/internal/email"
	"mjbj/internal/fiscal"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// AvisarCertificado es la tarea diaria del certificado de ARCA (casos de la
// cuarta tanda, 73): a 30, 7 y 1 días del vencimiento (y el día que vence)
// les llega a los admins un correo y un aviso al teléfono, una sola vez por
// umbral y por certificado (avisos_de_vencimiento): uno nuevo, con otra
// fecha, vuelve a avisar. El inicio lo muestra todos los días desde los 30
// (Estado). Lleva a la guía para renovarlo.
func (s *Servicio) AvisarCertificado(ctx context.Context, p *push.Avisador, sitio string) (map[string]any, error) {
	vence, err := s.entorno.VenceElCertificado()
	if err != nil {
		return map[string]any{"aviso": err.Error()}, nil
	}
	if vence == nil {
		return map[string]any{"certificado": "no hay"}, nil
	}
	d := fiscal.DiasParaVencer(*vence, s.ahora())
	umbral := fiscal.UmbralDeAviso(d)
	out := map[string]any{"vence": vence.Format(time.RFC3339), "dias": d}
	if umbral < 0 {
		return out, nil
	}
	t, err := s.pool.Exec(ctx, `INSERT INTO avisos_de_vencimiento (clave, umbral) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		"arca:"+vence.Format(time.RFC3339), umbral)
	if err != nil {
		return nil, err
	}
	if t.RowsAffected() == 0 {
		out["avisado"] = "ya"
		return out, nil
	}
	titulo := "El certificado de ARCA vence en " + plural(d, "día", "días")
	switch {
	case d < 0:
		titulo = "El certificado de ARCA venció el " + dia(*vence)
	case d == 0:
		titulo = "El certificado de ARCA vence hoy"
	}
	cuerpo := "Sin certificado, ARCA no autoriza las facturas. Pedile uno nuevo al contador o hacelo desde ARCA y mandáselo a quien mantiene el sistema."
	bitacora.AnotarDelSistema(ctx, s.q, s.log, sqlc.AccionAuditoriaEditar, "arca", "", titulo)
	if p != nil {
		p.Avisar(ctx, push.Aviso{Titulo: titulo, Cuerpo: cuerpo, URL: GuiaCertificado, Etiqueta: "arca-certificado", Pantalla: "/admin/arca",
			Roles: []sqlc.StaffRole{sqlc.StaffRoleAdmin}})
	}
	n := 0
	if s.avisos != nil {
		admins, err := s.correosDeAdmins(ctx)
		if err != nil {
			return nil, err
		}
		html, texto := CorreoDelCertificado(sitio, titulo, cuerpo, *vence, d)
		for _, a := range admins {
			s.avisos.Despachar(ctx, avisos.Despacho{Evento: "certificado_arca", Para: a, AsuntoPropio: true,
				Correo: avisos.Correo{Asunto: titulo, HTML: html, Texto: texto}})
			n++
		}
	}
	out["avisado"] = umbral
	out["correos"] = n
	return out, nil
}

// CorreoDelCertificado es el aviso a los admins. Con el certificado ya
// vencido dice «venció el», no «vence el».
func CorreoDelCertificado(sitio, titulo, cuerpo string, vence time.Time, dias int) (html, texto string) {
	verbo, adelanto := "vence el ", "Vence el "
	if dias < 0 {
		verbo, adelanto = "venció el ", "Venció el "
	}
	return email.Envolver(sitio, email.Opciones{
		Titulo:   titulo,
		Adelanto: adelanto + dia(vence) + ".",
		Parrafos: []string{"El certificado digital con el que el sistema factura en ARCA " + verbo + dia(vence) + ".", cuerpo},
		CTA:      &email.Enlace{Texto: "Cómo renovarlo", URL: strings.TrimSuffix(sitio, "/") + GuiaCertificado},
	})
}

// correosDeAdmins son los correos de los admins activos.
func (s *Servicio) correosDeAdmins(ctx context.Context) ([]string, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT DISTINCT u.email FROM "user" u JOIN profiles p ON p.user_id = u.id
		WHERE p.role = 'staff' AND p.staff_role = 'admin' AND p.personal_baja_at IS NULL AND u.email <> ''
		ORDER BY u.email`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []string
	for filas.Next() {
		var e string
		if err := filas.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, filas.Err()
}
