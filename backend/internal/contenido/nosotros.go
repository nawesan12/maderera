package contenido

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/bloques"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// --- la página «Nosotros», editable desde el panel (17/12/2026) ---
//
// Hasta el 17/12 la página estaba escrita en el código; la clienta pidió
// editarla entera. Tiene dos partes con dos ritmos:
//
//   - El encabezado (título, bajada y foto) se guarda al tocar Guardar y sale
//     en el sitio en ese momento: son tres campos y no hay nada a medias.
//   - El relato va por bloques (internal/bloques), con el borrador que el
//     editor guarda solo y «Publicar», igual que la crónica de los eventos.
//
// Las fotos del relato tienen que ser de las que se subieron para la página
// (fotos_de_pagina), como la galería de un evento.

// PaginaNosotros es la del sitio.
type PaginaNosotros struct {
	Titulo   string           `json:"titulo"`
	Bajada   string           `json:"bajada"`
	FotoURL  *string          `json:"fotoUrl"`
	Bloques  []bloques.Bloque `json:"bloques"`
	Partners []MarcaPartner   `json:"partners"`
}

// NosotrosDelPanel es la del panel: además, el borrador y las fotos subidas.
type NosotrosDelPanel struct {
	Titulo      string           `json:"titulo"`
	Bajada      string           `json:"bajada"`
	FotoURL     *string          `json:"fotoUrl"`
	Publicada   []bloques.Bloque `json:"publicada"`
	Borrador    []bloques.Bloque `json:"borrador"`
	SinPublicar bool             `json:"sinPublicar"`
	PublicadaAt *time.Time       `json:"publicadaAt"`
	Fotos       []FotoDePagina   `json:"fotos"`
	Partners    []MarcaPartner   `json:"partners"`
}

// FotoDePagina es una foto subida para la página.
type FotoDePagina struct {
	ID  string `json:"id"`
	URL string `json:"url"`
	Alt string `json:"alt"`
}

// MarcaPartner es una de las marcas con las que trabaja la maderera.
type MarcaPartner struct {
	ID      string  `json:"id"`
	Nombre  string  `json:"nombre"`
	LogoURL *string `json:"logoUrl"`
	Enlace  *string `json:"enlace"`
	Orden   int     `json:"orden"`
	Activa  bool    `json:"activa"`
}

const paginaNosotros = "nosotros"

func noEstaLaPagina() error {
	return plataforma.NuevoProblema(404, "La página no está cargada. Recargá la pantalla.")
}

// Nosotros es la página que ve el sitio: el relato publicado y las marcas
// prendidas.
func (s *Servicio) Nosotros(ctx context.Context) (PaginaNosotros, error) {
	var p PaginaNosotros
	var crudo []byte
	err := s.pool.QueryRow(ctx, `select titulo, bajada, foto_url, bloques from paginas_del_sitio where slug = $1`, paginaNosotros).
		Scan(&p.Titulo, &p.Bajada, &p.FotoURL, &crudo)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, noEstaLaPagina()
	}
	if err != nil {
		return p, err
	}
	p.Bloques = s.sinFotosBorradas(ctx, bloques.Decodificar(crudo))
	p.Partners, err = s.partners(ctx, true)
	return p, err
}

// NosotrosDelPanel es la página con el borrador. Sin borrador, el borrador
// es lo publicado.
func (s *Servicio) NosotrosDelPanel(ctx context.Context) (NosotrosDelPanel, error) {
	var p NosotrosDelPanel
	var publicada, borrador []byte
	err := s.pool.QueryRow(ctx, `select titulo, bajada, foto_url, bloques, borrador, publicada_at from paginas_del_sitio where slug = $1`, paginaNosotros).
		Scan(&p.Titulo, &p.Bajada, &p.FotoURL, &publicada, &borrador, &p.PublicadaAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, noEstaLaPagina()
	}
	if err != nil {
		return p, err
	}
	p.Publicada = bloques.Decodificar(publicada)
	p.Borrador = p.Publicada
	if borrador != nil {
		p.Borrador = bloques.Decodificar(borrador)
	}
	a, _ := json.Marshal(p.Borrador)
	b, _ := json.Marshal(p.Publicada)
	p.SinPublicar = string(a) != string(b)
	if p.Fotos, err = s.fotosDePagina(ctx); err != nil {
		return p, err
	}
	p.Partners, err = s.partners(ctx, false)
	return p, err
}

func (s *Servicio) fotosDePagina(ctx context.Context) ([]FotoDePagina, error) {
	filas, err := s.pool.Query(ctx, `select id, url, alt from fotos_de_pagina where slug = $1 order by created_at desc, id`, paginaNosotros)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(f pgx.CollectableRow) (FotoDePagina, error) {
		var x FotoDePagina
		return x, f.Scan(&x.ID, &x.URL, &x.Alt)
	})
}

// sinFotosBorradas saca del relato las fotos que ya no están en la página,
// para que el sitio no muestre un hueco si alguien borró una foto publicada.
func (s *Servicio) sinFotosBorradas(ctx context.Context, bs []bloques.Bloque) []bloques.Bloque {
	fotos, err := s.fotosDePagina(ctx)
	if err != nil {
		return bs
	}
	hay := make(map[string]bool, len(fotos))
	for _, f := range fotos {
		hay[f.URL] = true
	}
	out := make([]bloques.Bloque, 0, len(bs))
	for _, b := range bs {
		switch b.Tipo {
		case bloques.Foto:
			if !hay[b.URL] {
				continue
			}
		case bloques.Galeria:
			quedan := b.Fotos[:0:0]
			for _, u := range b.Fotos {
				if hay[u] {
					quedan = append(quedan, u)
				}
			}
			if len(quedan) == 0 {
				continue
			}
			b.Fotos = quedan
		}
		out = append(out, b)
	}
	return out
}

// FormEncabezado es el encabezado de la página.
type FormEncabezado struct {
	Titulo, Bajada string
	Foto           *Imagen
	QuitarFoto     bool
}

// GuardarEncabezado guarda el título, la bajada y la foto, y salen en el
// sitio en ese momento.
func (s *Servicio) GuardarEncabezado(ctx context.Context, ses *auth.Sesion, f FormEncabezado) error {
	f.Titulo, f.Bajada = strings.TrimSpace(f.Titulo), strings.TrimSpace(f.Bajada)
	switch {
	case utf8.RuneCountInString(f.Titulo) < 2:
		return plataforma.Invalido(map[string]string{"titulo": "Poné el título."})
	case utf8.RuneCountInString(f.Titulo) > 80:
		return plataforma.Invalido(map[string]string{"titulo": "El título quedó muy largo (hasta 80 letras)."})
	case utf8.RuneCountInString(f.Bajada) > 240:
		return plataforma.Invalido(map[string]string{"bajada": "La bajada quedó muy larga (hasta 240 letras)."})
	}
	var previa *string
	err := s.pool.QueryRow(ctx, `select foto_url from paginas_del_sitio where slug = $1`, paginaNosotros).Scan(&previa)
	if errors.Is(err, pgx.ErrNoRows) {
		return noEstaLaPagina()
	}
	if err != nil {
		return err
	}
	nueva, err := s.guardarImagenDe(f.Foto, "nosotros", "foto")
	if err != nil {
		return err
	}
	foto := previa
	switch {
	case nueva != nil:
		foto = nueva
	case f.QuitarFoto:
		foto = nil
	}
	if _, err := s.pool.Exec(ctx, `update paginas_del_sitio set titulo = $2, bajada = $3, foto_url = $4, updated_at = now() where slug = $1`,
		paginaNosotros, f.Titulo, f.Bajada, foto); err != nil {
		s.borrarImagenVieja(nueva, nil)
		return err
	}
	if foto != previa {
		s.borrarImagenVieja(previa, foto)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "pagina", paginaNosotros, "Nosotros: el encabezado",
		map[string]any{"titulo": f.Titulo, "bajada": f.Bajada, "foto": foto})
	return nil
}

// GuardarRelato guarda los bloques como borrador; con publicar, además pasan
// al sitio. Devuelve la página como queda, con los bloques ya limpios.
func (s *Servicio) GuardarRelato(ctx context.Context, ses *auth.Sesion, crudo json.RawMessage, publicar bool) (NosotrosDelPanel, error) {
	fotos, err := s.fotosDePagina(ctx)
	if err != nil {
		return NosotrosDelPanel{}, err
	}
	hay := make(map[string]bool, len(fotos))
	for _, f := range fotos {
		hay[f.URL] = true
	}
	bs, err := bloques.Leer(crudo, func(u string) bool { return hay[u] })
	if err != nil {
		return NosotrosDelPanel{}, err
	}
	datos, err := json.Marshal(bs)
	if err != nil {
		return NosotrosDelPanel{}, err
	}
	consulta := `update paginas_del_sitio set borrador = $2 where slug = $1`
	if publicar {
		consulta = `update paginas_del_sitio set borrador = $2, bloques = $2, publicada_at = now(), updated_at = now() where slug = $1`
	}
	tag, err := s.pool.Exec(ctx, consulta, paginaNosotros, datos)
	if err != nil {
		return NosotrosDelPanel{}, err
	}
	if tag.RowsAffected() == 0 {
		return NosotrosDelPanel{}, noEstaLaPagina()
	}
	if publicar {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "pagina", paginaNosotros, "Nosotros: publicó el relato",
			map[string]any{"bloques": len(bs)})
	}
	return s.NosotrosDelPanel(ctx)
}

// SubirFotoDePagina guarda una foto para usar en el relato.
func (s *Servicio) SubirFotoDePagina(ctx context.Context, img *Imagen, alt string) (FotoDePagina, error) {
	if img == nil || len(img.Datos) == 0 {
		return FotoDePagina{}, plataforma.Invalido(map[string]string{"archivo": "Elegí una foto."})
	}
	alt = strings.TrimSpace(alt)
	if utf8.RuneCountInString(alt) > 200 {
		alt = string([]rune(alt)[:200])
	}
	url, err := s.guardarImagenDe(img, "nosotros", "archivo")
	if err != nil {
		return FotoDePagina{}, err
	}
	f := FotoDePagina{URL: *url, Alt: alt}
	if err := s.pool.QueryRow(ctx, `insert into fotos_de_pagina (slug, url, alt) values ($1, $2, $3) returning id`, paginaNosotros, f.URL, alt).
		Scan(&f.ID); err != nil {
		s.borrarImagenVieja(url, nil)
		return FotoDePagina{}, err
	}
	return f, nil
}

// BorrarFotoDePagina la saca de la página y del disco. Si estaba en el
// relato publicado, el sitio deja de mostrarla (sinFotosBorradas).
func (s *Servicio) BorrarFotoDePagina(ctx context.Context, id string) error {
	var url string
	err := s.pool.QueryRow(ctx, `delete from fotos_de_pagina where id = $1 and slug = $2 returning url`, id, paginaNosotros).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Esa foto ya no está.")
	}
	if err != nil {
		return err
	}
	s.borrarImagenVieja(&url, nil)
	return nil
}

// --- las marcas partners ---

func (s *Servicio) partners(ctx context.Context, soloActivas bool) ([]MarcaPartner, error) {
	filas, err := s.pool.Query(ctx, `select id, nombre, logo_url, enlace, orden, activa from marcas_partners
		where activa or not $1 order by orden, nombre`, soloActivas)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(f pgx.CollectableRow) (MarcaPartner, error) {
		var m MarcaPartner
		return m, f.Scan(&m.ID, &m.Nombre, &m.LogoURL, &m.Enlace, &m.Orden, &m.Activa)
	})
}

// FormPartner es una marca, nueva o editada.
type FormPartner struct {
	ID, Nombre, Enlace string
	Activa             bool
	Logo               *Imagen
	QuitarLogo         bool
}

// GuardarPartner crea o edita una marca. Las nuevas van al final.
func (s *Servicio) GuardarPartner(ctx context.Context, ses *auth.Sesion, f FormPartner) (string, error) {
	f.Nombre = strings.TrimSpace(f.Nombre)
	if utf8.RuneCountInString(f.Nombre) < 2 || utf8.RuneCountInString(f.Nombre) > 80 {
		return "", plataforma.Invalido(map[string]string{"nombre": "Poné el nombre de la marca."})
	}
	limpio, ok := normalizarEnlace(strings.TrimSpace(f.Enlace))
	if !ok {
		return "", plataforma.Invalido(map[string]string{"enlace": "Poné la dirección completa (https://…) o dejala vacía."})
	}
	var enlace *string
	if limpio != "" {
		enlace = &limpio
	}
	var previo *string
	if f.ID != "" {
		err := s.pool.QueryRow(ctx, `select logo_url from marcas_partners where id = $1`, f.ID).Scan(&previo)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", plataforma.NuevoProblema(404, "Esa marca ya no está. Recargá la pantalla.")
		}
		if err != nil {
			return "", err
		}
	}
	nuevo, err := s.guardarImagenDe(f.Logo, "marca", "logo")
	if err != nil {
		return "", err
	}
	logo := previo
	switch {
	case nuevo != nil:
		logo = nuevo
	case f.QuitarLogo:
		logo = nil
	}
	detalle := map[string]any{"nombre": f.Nombre, "enlace": enlace, "activa": f.Activa, "logo": logo}
	if f.ID == "" {
		var id string
		err := s.pool.QueryRow(ctx, `insert into marcas_partners (nombre, logo_url, enlace, activa, orden)
			values ($1, $2, $3, $4, coalesce((select max(orden) from marcas_partners), 0) + 1) returning id`,
			f.Nombre, logo, enlace, f.Activa).Scan(&id)
		if err != nil {
			s.borrarImagenVieja(nuevo, nil)
			return "", err
		}
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "marca_partner", id, "Marca partner: "+f.Nombre, detalle)
		return id, nil
	}
	if _, err := s.pool.Exec(ctx, `update marcas_partners set nombre = $2, logo_url = $3, enlace = $4, activa = $5, updated_at = now() where id = $1`,
		f.ID, f.Nombre, logo, enlace, f.Activa); err != nil {
		s.borrarImagenVieja(nuevo, nil)
		return "", err
	}
	if logo != previo {
		s.soltarLogo(previo)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "marca_partner", f.ID, "Marca partner: "+f.Nombre, detalle)
	return f.ID, nil
}

// soltarLogo borra del disco un logo subido. Los del repo (/marcas/…) no
// son archivos subidos y no se tocan.
func (s *Servicio) soltarLogo(url *string) {
	if url != nil && strings.HasPrefix(*url, "/subidas/") {
		s.borrarImagenVieja(url, nil)
	}
}

// BorrarPartner saca una marca.
func (s *Servicio) BorrarPartner(ctx context.Context, ses *auth.Sesion, id string) error {
	var nombre string
	var logo *string
	err := s.pool.QueryRow(ctx, `delete from marcas_partners where id = $1 returning nombre, logo_url`, id).Scan(&nombre, &logo)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Esa marca ya no está.")
	}
	if err != nil {
		return err
	}
	s.soltarLogo(logo)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "marca_partner", id, "Marca partner: "+nombre, nil)
	return nil
}

// OrdenarPartners pone las marcas en el orden dado. Tienen que venir todas:
// si falta alguna, otra pantalla abierta cambió la lista.
func (s *Servicio) OrdenarPartners(ctx context.Context, ses *auth.Sesion, ids []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('marcas_partners'))`); err != nil {
		return err
	}
	var total int
	if err := tx.QueryRow(ctx, `select count(*) from marcas_partners`).Scan(&total); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `update marcas_partners m set orden = o.n, updated_at = now()
		from unnest($1::uuid[]) with ordinality as o(id, n) where m.id = o.id`, ids)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != total || len(ids) != total {
		return plataforma.NuevoProblema(409, "La lista cambió en otra pantalla. Recargá y ordená de nuevo.")
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "marca_partner", "orden", "Marcas partners: el orden", map[string]any{"ids": ids})
	return nil
}
