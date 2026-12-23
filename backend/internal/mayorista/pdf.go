package mayorista

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/bitacora"
	"mjbj/internal/documentos"
	"mjbj/internal/email"
	"mjbj/internal/jsmath"
	"mjbj/internal/pdf"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// ConCorreo suma el correo (mandar la lista al revendedor) y la dirección
// del sitio para el pie.
func (s *Servicio) ConCorreo(a *avisos.Servicio, sitio string) *Servicio {
	s.avisos, s.sitio = a, sitio
	return s
}

// Archivo es un PDF armado, con su nombre.
type Archivo struct {
	Datos  []byte
	Nombre string
}

// PdfDeLista es la lista de precios de Moldava con los precios de la lista y
// la fecha de hoy (casos, 68): todas las medidas de la línea, con «a
// consultar» las que no tienen precio.
func (s *Servicio) PdfDeLista(ctx context.Context, listaID string) (Archivo, error) {
	l, err := s.lista(ctx, listaID)
	if err != nil {
		return Archivo{}, err
	}
	if l == nil {
		return Archivo{}, plataforma.NuevoProblema(404, "Esa lista no existe.")
	}
	return s.pdf(ctx, l)
}

func (s *Servicio) pdf(ctx context.Context, l *listaDe) (Archivo, error) {
	ps, err := s.productos(ctx, l)
	if err != nil {
		return Archivo{}, err
	}
	emisor, err := documentos.EmisorDe(ctx, s.pool)
	if err != nil {
		return Archivo{}, err
	}
	// «Moldava · Revendedores»; si el nombre de la lista ya dice Moldava, solo
	// el nombre (salía «Moldava - Revendedores Moldava»).
	titulo := "Moldava"
	if n := strings.TrimSpace(l.Nombre); l.ID != l.GeneralID && strings.Contains(strings.ToLower(n), "moldava") {
		titulo = n
	} else if l.ID != l.GeneralID {
		titulo = "Moldava · " + n
	}
	datos := pdf.DatosLista{Titulo: titulo, Emisor: emisor, LeyendaIva: "Precios finales con IVA incluido",
		Filas: make([]pdf.FilaDeLista, len(ps))}
	for i, p := range ps {
		var precio *string
		if p.Precio != nil {
			t := jsmath.Fijo2(*p.Precio)
			precio = &t
		}
		datos.Filas[i] = pdf.FilaDeLista{Sku: p.Sku, Producto: p.Producto, Medida: p.Medida, Categoria: p.Rubro, Precio: precio}
	}
	ahora := s.ahora()
	b, err := pdf.ListaDePrecios(datos, ahora)
	if err != nil {
		return Archivo{}, err
	}
	nombre := "moldava-" + slugDe(l.Nombre) + "-" + ahora.In(pdf.Argentina).Format("2006-01-02") + ".pdf"
	return Archivo{Datos: b, Nombre: nombre}, nil
}

// destinatario es el revendedor al que se le manda la lista.
type destinatario struct {
	Nombre string
	Email  *string
	Lista  *listaDe
}

func (s *Servicio) delCliente(ctx context.Context, id string) (*destinatario, error) {
	var d destinatario
	var lista *string
	err := s.pool.QueryRow(ctx, `
		SELECT c.nombre, nullif(trim(coalesce(c.email, u.email)), ''),
		       coalesce(c.price_list_id, (SELECT id FROM price_lists WHERE is_default LIMIT 1))::text
		FROM customers c LEFT JOIN "user" u ON u.id = c.user_id WHERE c.id = $1`, id).Scan(&d.Nombre, &d.Email, &lista)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, plataforma.NuevoProblema(404, "Ese cliente no existe.")
	}
	if err != nil {
		return nil, err
	}
	if lista == nil {
		return nil, plataforma.NuevoProblema(422, "No hay una lista de precios cargada.")
	}
	if d.Lista, err = s.lista(ctx, *lista); err != nil {
		return nil, err
	}
	if d.Lista == nil {
		return nil, plataforma.NuevoProblema(422, "No hay una lista de precios cargada.")
	}
	return &d, nil
}

// PdfDelCliente es la lista de Moldava con la lista de precios de su ficha
// (la general si no tiene): la que se le manda por WhatsApp.
func (s *Servicio) PdfDelCliente(ctx context.Context, clienteID string) (Archivo, error) {
	d, err := s.delCliente(ctx, clienteID)
	if err != nil {
		return Archivo{}, err
	}
	return s.pdf(ctx, d.Lista)
}

// CorreoDeLaLista es el correo con la lista de Moldava adjunta. El saludo
// va solo con el nombre: Envolver le pone el «Hola …,» (decía «Hola Hola
// Marta,,»).
func CorreoDeLaLista(sitio, nombre string, ahora time.Time) avisos.Correo {
	fecha := ahora.In(pdf.Argentina).Format("02/01/2006")
	html, texto := email.Envolver(sitio, email.Opciones{
		Titulo:   "Lista de precios de Moldava",
		Adelanto: "Los precios vigentes al " + fecha + ".",
		Saludo:   strings.SplitN(strings.TrimSpace(nombre), " ", 2)[0],
		Parrafos: []string{"Te mandamos la lista de precios de Moldava vigente al " + fecha + ". Va adjunta en PDF."},
		Cierre:   "Cualquier consulta, respondé este correo.",
	})
	return avisos.Correo{Asunto: "Lista de precios de Moldava al " + fecha, HTML: html, Texto: texto}
}

// MandarPorCorreo le manda al cliente la lista de Moldava con sus precios,
// adjunta. Queda en los correos enviados (se ve y se reenvía desde ahí) y en
// la bitácora. Devuelve a qué dirección salió.
func (s *Servicio) MandarPorCorreo(ctx context.Context, ses *auth.Sesion, clienteID string) (string, error) {
	if s.avisos == nil {
		return "", errors.New("mayorista: sin correo")
	}
	d, err := s.delCliente(ctx, clienteID)
	if err != nil {
		return "", err
	}
	if d.Email == nil {
		return "", invalido("email", "El cliente no tiene correo: cargalo en su ficha.")
	}
	a, err := s.pdf(ctx, d.Lista)
	if err != nil {
		return "", err
	}
	s.avisos.Despachar(ctx, avisos.Despacho{
		Evento: "lista_moldava", Para: *d.Email, EntidadTipo: "cliente", EntidadID: clienteID, AsuntoPropio: true,
		Correo:   CorreoDeLaLista(s.sitio, d.Nombre, s.ahora()),
		Adjuntos: []email.Adjunto{{Nombre: a.Nombre, Contenido: a.Datos, Tipo: "application/pdf"}},
	})
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaExportar, "cliente", clienteID,
		"Mandó la lista de Moldava por correo a "+*d.Email, nil)
	return *d.Email, nil
}
