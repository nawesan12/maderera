package contenido

import (
	"context"
	"encoding/json"
	"errors"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/api/contenidoapi"
	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/email"
	"mjbj/internal/formato"
	"mjbj/internal/limites"
	"mjbj/internal/planilla"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
	"mjbj/internal/whatsapp"
)

// API son las rutas del contenido (api/contenido.yaml).
type API struct {
	s        *Servicio
	google   ConfigGoogle
	contacto ConfigContacto
	envio    email.Proveedor
	lim      *limites.Limitador
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, google ConfigGoogle, contacto ConfigContacto, envio email.Proveedor, lim *limites.Limitador) *API {
	return &API{s: s, google: google, contacto: contacto, envio: envio, lim: lim}
}

var _ contenidoapi.StrictServerInterface = (*API)(nil)

// respuesta escribe la estructura del servicio tal cual, con el código dado
// (204 sin cuerpo). Implementa la interfaz de respuesta de cada operación;
// la forma la verifican los tests contra el contrato.
type respuesta struct {
	codigo int
	v      any
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	if o.codigo == http.StatusNoContent {
		w.WriteHeader(o.codigo)
		return nil
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func ok(v any) respuesta     { return respuesta{http.StatusOK, v} }
func listo() respuesta       { return respuesta{codigo: http.StatusNoContent} }
func creado(v any) respuesta { return respuesta{http.StatusCreated, v} }

func (o respuesta) VisitAjustesResponse(w http.ResponseWriter) error            { return o.escribir(w) }
func (o respuesta) VisitAjustesDelPanelResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitPromosResponse(w http.ResponseWriter) error             { return o.escribir(w) }
func (o respuesta) VisitBannersResponse(w http.ResponseWriter) error            { return o.escribir(w) }
func (o respuesta) VisitResenasDelProductoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitResumenDeResenasResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitMisResenablesResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitDejarResenaResponse(w http.ResponseWriter) error        { return o.escribir(w) }
func (o respuesta) VisitAdminAjustesResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitGuardarAjusteResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitGuardarCuponDeSalidaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitDestinosDeDocumentoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitAdminResenasResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitModerarResenaResponse(w http.ResponseWriter) error     { return o.escribir(w) }
func (o respuesta) VisitAdminBannersResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitCrearBannerResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitEditarBannerResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitBorrarBannerResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitOrdenarBannersResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitPrenderBannerResponse(w http.ResponseWriter) error     { return o.escribir(w) }
func (o respuesta) VisitDuplicarBannerResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitAdminPromosResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitCierresParaAvisarResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitAdminCierresResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitCrearCierreResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitBorrarCierreResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitCrearPromoResponse(w http.ResponseWriter) error        { return o.escribir(w) }
func (o respuesta) VisitEditarPromoResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitBorrarPromoResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitAdminDocumentosResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitCategoriasDeDocumentosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSubirDocumentoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitVisibilidadDocumentoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitActivarDocumentoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitArchivoNuevoDeDocumentoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSucursalesResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitZonasDeEnvioResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitEscalasDePagoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitDocumentosResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitDocumentosReservadosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitEventosProximosResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitSlugsDeEventosResponse(w http.ResponseWriter) error     { return o.escribir(w) }
func (o respuesta) VisitEventoPorSlugResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitEventoVisibleResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitSitemapResponse(w http.ResponseWriter) error            { return o.escribir(w) }
func (o respuesta) VisitEnviarConsultaResponse(w http.ResponseWriter) error     { return o.escribir(w) }
func (o respuesta) VisitPedirCatalogoResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitPedidosDelCatalogoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitAtenderPedidoDelCatalogoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitEstadoDelContactoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// EstadoDelContacto dice si la consulta sale por correo de verdad (H211):
// sin eso, la página dejaba escribir todo y recién al enviar avisaba que no
// iba a llegar.
func (a *API) EstadoDelContacto(context.Context, contenidoapi.EstadoDelContactoRequestObject) (contenidoapi.EstadoDelContactoResponseObject, error) {
	return ok(map[string]bool{"correo": a.envio != nil && a.envio.Real() && a.contacto.Casilla != ""}), nil
}
func (o respuesta) VisitResenasDelNegocioResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitResumenDelNegocioResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitAdminResenasDelNegocioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCrearResenaDelNegocioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitEditarResenaDelNegocioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitPublicarResenaDelNegocioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitBorrarResenaDelNegocioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitTraerDeGoogleResponse(w http.ResponseWriter) error { return o.escribir(w) }

// Las rutas del panel son de quien puede abrir /admin/contenido (ACCESO).
func admin(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/contenido")...)
}

// --- lo público ---

// Ajustes es lo que ve cualquiera: solo las claves que usa el sitio público.
// Hasta el 22/12/2026 devolvía todas, y con ellas las reglas internas del
// negocio (los dos circuitos, el tope de descuento sin autorización), el
// correo de los reportes y el número de la persona que atiende.
func (a *API) Ajustes(ctx context.Context, _ contenidoapi.AjustesRequestObject) (contenidoapi.AjustesResponseObject, error) {
	v, err := a.s.Ajustes(ctx)
	if err != nil {
		return nil, err
	}
	return ok(SoloPublicos(v)), nil
}

// AjustesDelPanel son todos, para el personal, contador incluido: su Inicio
// (/admin/cierre) lee la etiqueta del circuito. Con ExigirStaff, que lo deja
// afuera, el contador no podía abrir su pantalla (revisión del 23/12/2026).
// Es lectura y site_settings no guarda secretos.
func (a *API) AjustesDelPanel(ctx context.Context, _ contenidoapi.AjustesDelPanelRequestObject) (contenidoapi.AjustesDelPanelResponseObject, error) {
	if _, err := auth.Exigir(ctx, roles.TodoElPersonal...); err != nil {
		return nil, err
	}
	v, err := a.s.Ajustes(ctx)
	return ok(v), err
}

func (a *API) Promos(ctx context.Context, _ contenidoapi.PromosRequestObject) (contenidoapi.PromosResponseObject, error) {
	v, err := a.s.Promos(ctx)
	return ok(v), err
}

func (a *API) Banners(ctx context.Context, r contenidoapi.BannersRequestObject) (contenidoapi.BannersResponseObject, error) {
	v, err := a.s.Banners(ctx, string(r.Params.Ubicacion))
	return ok(v), err
}

func (a *API) ResenasDelProducto(ctx context.Context, r contenidoapi.ResenasDelProductoRequestObject) (contenidoapi.ResenasDelProductoResponseObject, error) {
	v, err := a.s.Resenas(ctx, r.Id.String())
	return ok(v), err
}

func (a *API) ResumenDeResenas(ctx context.Context, r contenidoapi.ResumenDeResenasRequestObject) (contenidoapi.ResumenDeResenasResponseObject, error) {
	v, err := a.s.ResumenDeResenas(ctx, r.Id.String())
	return ok(v), err
}

// --- las reseñas del cliente ---

func (a *API) MisResenables(ctx context.Context, _ contenidoapi.MisResenablesRequestObject) (contenidoapi.MisResenablesResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	v, err := a.s.Resenables(ctx, ses)
	return ok(v), err
}

func (a *API) DejarResena(ctx context.Context, r contenidoapi.DejarResenaRequestObject) (contenidoapi.DejarResenaResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	texto := ""
	if r.Body.Texto != nil {
		texto = *r.Body.Texto
	}
	slug, err := a.s.DejarResena(ctx, ses, NuevaResena{
		ProductID: r.Body.ProductId.String(), OrderID: r.Body.OrderId.String(), Estrellas: r.Body.Estrellas, Texto: texto,
	})
	if err != nil {
		return nil, err
	}
	return creado(map[string]string{"slug": slug}), nil
}

// --- el panel ---

func (a *API) AdminAjustes(ctx context.Context, _ contenidoapi.AdminAjustesRequestObject) (contenidoapi.AdminAjustesResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	todos, err := a.s.q.Ajustes(ctx)
	if err != nil {
		return nil, err
	}
	// Las reglas del negocio tienen su pantalla (Reglas del negocio), y el
	// tope de mensajes la de WhatsApp: en Contenido saldrían como un texto
	// del sitio para escribir a mano.
	v := todos[:0]
	for _, f := range todos {
		if !EsRegla(f.Clave) && !numericos[f.Clave] && !enOtraPantalla[f.Clave] {
			v = append(v, f)
		}
	}
	return ok(v), nil
}

func (a *API) GuardarAjuste(ctx context.Context, r contenidoapi.GuardarAjusteRequestObject) (contenidoapi.GuardarAjusteResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	var antes, descripcion string
	_ = a.s.pool.QueryRow(ctx, `SELECT valor, coalesce(descripcion, '') FROM site_settings WHERE clave = $1`, r.Clave).Scan(&antes, &descripcion)
	valor, err := a.s.GuardarAjusteNormalizado(ctx, r.Clave, r.Body.Valor)
	if err != nil {
		return nil, err
	}
	r.Body.Valor = valor
	// Guardar lo mismo no deja renglón (mes simulado, M2S4-053).
	if antes == r.Body.Valor {
		return listo(), nil
	}
	cambio := map[string]string{"antes": antes, "despues": r.Body.Valor}
	switch desc, interruptor := interruptores[r.Clave]; {
	// Una regla del negocio cambia cómo se calcula la plata: queda anotado
	// quién la cambió, de qué a qué, con las palabras de la pantalla.
	case EsRegla(r.Clave):
		bitacora.Anotar(ctx, a.s.q, a.s.log, ses, sqlc.AccionAuditoriaEditar, "regla", r.Clave,
			DescripcionDeRegla(r.Clave, antes, r.Body.Valor), cambio)
	// Prender o apagar la tienda o el bot cambia qué ve todo el mundo.
	case interruptor:
		estado := "Apagó"
		if r.Body.Valor == "si" {
			estado = "Encendió"
		}
		entidad := "tienda"
		if strings.HasPrefix(r.Clave, "whatsapp") {
			entidad = "whatsapp"
		}
		bitacora.Anotar(ctx, a.s.q, a.s.log, ses, sqlc.AccionAuditoriaEditar, entidad, r.Clave, estado+" "+desc, nil)
	// El tope de mensajes y el número humano del bot: el tope en cero deja
	// al bot sin contestar (mes simulado, M2S1-047 y M2S3-036).
	case strings.HasPrefix(r.Clave, "whatsapp"):
		bitacora.Anotar(ctx, a.s.q, a.s.log, ses, sqlc.AccionAuditoriaEditar, "whatsapp", r.Clave,
			NombreDelAjuste(r.Clave, descripcion)+": "+vacio(telefonoDelAjuste(r.Clave, antes))+" → "+vacio(telefonoDelAjuste(r.Clave, r.Body.Valor)), cambio)
	// Los textos del sitio (la franja de arriba, los datos del negocio).
	default:
		bitacora.Anotar(ctx, a.s.q, a.s.log, ses, sqlc.AccionAuditoriaEditar, "sitio", r.Clave,
			"Cambió «"+NombreDelAjuste(r.Clave, descripcion)+"»: "+vacio(resumirTexto(r.Body.Valor, 80)), cambio)
	}
	return listo(), nil
}

// GuardarCuponDeSalida guarda el aviso «No te vayas» entero (cupon.go).
func (a *API) GuardarCuponDeSalida(ctx context.Context, r contenidoapi.GuardarCuponDeSalidaRequestObject) (contenidoapi.GuardarCuponDeSalidaResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if err := a.s.GuardarCupon(ctx, ses, CuponDeSalida{
		Activo: b.Activo, Titulo: b.Titulo, Texto: b.Texto, Codigo: b.Codigo,
		Porcentaje: b.Porcentaje, Horas: b.Horas, Mensaje: b.Mensaje,
		Boton: b.Boton, Destino: string(b.Destino), Enlace: b.Enlace, Cerrar: b.Cerrar,
	}); err != nil {
		return nil, err
	}
	return listo(), nil
}

func (a *API) AdminResenas(ctx context.Context, _ contenidoapi.AdminResenasRequestObject) (contenidoapi.AdminResenasResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.q.ResenasParaModerar(ctx)
	return ok(v), err
}

func (a *API) ModerarResena(ctx context.Context, r contenidoapi.ModerarResenaRequestObject) (contenidoapi.ModerarResenaResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	motivo := ""
	if r.Body.Motivo != nil {
		motivo = *r.Body.Motivo
	}
	slug, err := a.s.Moderar(ctx, ses, r.Id.String(), string(r.Body.Estado), motivo)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"slug": slug}), nil
}

func (a *API) AdminBanners(ctx context.Context, _ contenidoapi.AdminBannersRequestObject) (contenidoapi.AdminBannersResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.q.BannersTodos(ctx)
	return ok(v), err
}

func (a *API) CierresParaAvisar(ctx context.Context, _ contenidoapi.CierresParaAvisarRequestObject) (contenidoapi.CierresParaAvisarResponseObject, error) {
	v, err := a.s.CierresParaAvisar(ctx, time.Now())
	return ok(v), err
}

func (a *API) AdminCierres(ctx context.Context, _ contenidoapi.AdminCierresRequestObject) (contenidoapi.AdminCierresResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.CierresDelPanel(ctx, time.Now())
	return ok(v), err
}

func (a *API) CrearCierre(ctx context.Context, r contenidoapi.CrearCierreRequestObject) (contenidoapi.CrearCierreResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	f := FormCierre{Desde: r.Body.Desde, Hasta: r.Body.Hasta, Sucursal: r.Body.Sucursal}
	if r.Body.Motivo != nil {
		f.Motivo = *r.Body.Motivo
	}
	if r.Body.CierraA != nil {
		f.CierraA = *r.Body.CierraA
	}
	id, err := a.s.CrearCierre(ctx, ses, f, time.Now())
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"id": id}), nil
}

func (a *API) BorrarCierre(ctx context.Context, r contenidoapi.BorrarCierreRequestObject) (contenidoapi.BorrarCierreResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarCierre(ctx, ses, r.Id.String())
}

func (a *API) AdminPromos(ctx context.Context, _ contenidoapi.AdminPromosRequestObject) (contenidoapi.AdminPromosResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.q.PromosTodas(ctx)
	return ok(v), err
}

// Los formularios con archivo llegan en multipart. El tope es el del archivo
// (el del disco: 8 MB una imagen, 16 MB un adjunto) más 1 MB de textos.
type conArchivo struct {
	campo string // el input type=file
	tope  int64
	aviso string // si pesa de más
}

var (
	conImagen = conArchivo{"imagen", 9 << 20, "La imagen pesa más de 8 MB."}
	// El banner lleva dos: la de la computadora y la del celular.
	conDosImagenes = conArchivo{"imagen", 17 << 20, "Las dos imágenes juntas pesan más de 16 MB."}
	conDocumento   = conArchivo{"archivo", 17 << 20, "El archivo pesa más de 16 MB."}
)

func leerFormulario(r *multipart.Reader, f conArchivo) (map[string]string, *Imagen, error) {
	campos, imgs, err := leerConImagenes(r, f)
	return campos, imgs[f.campo], err
}

// leerConImagenes es leerFormulario con más de un archivo: `f.campo` y los
// `otros`, todos dentro del mismo tope.
func leerConImagenes(r *multipart.Reader, f conArchivo, otros ...string) (map[string]string, map[string]*Imagen, error) {
	campos := map[string]string{}
	imgs := map[string]*Imagen{}
	archivo := func(nombre string) bool { return nombre == f.campo || slices.Contains(otros, nombre) }
	leido := int64(0)
	for {
		p, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			return campos, imgs, nil
		}
		if err != nil {
			return nil, nil, plataforma.NuevoProblema(http.StatusBadRequest, "El formulario llegó cortado.")
		}
		datos, err := io.ReadAll(io.LimitReader(p, f.tope-leido+1))
		if err != nil {
			return nil, nil, err
		}
		leido += int64(len(datos))
		if leido > f.tope {
			return nil, nil, plataforma.Invalido(map[string]string{f.campo: f.aviso})
		}
		if archivo(p.FormName()) {
			if len(datos) > 0 {
				imgs[p.FormName()] = &Imagen{Datos: datos, Tipo: p.Header.Get("Content-Type")}
			}
			continue
		}
		campos[p.FormName()] = string(datos)
	}
}

func entero(v string) int {
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

// En el formulario, un checkbox marcado llega como "on" (o "true").
func marcado(v string) bool { return v == "on" || v == "true" }

func formBanner(id string, r *multipart.Reader) (FormBanner, error) {
	c, imgs, err := leerConImagenes(r, conDosImagenes, "imagenMovil")
	if err != nil {
		return FormBanner{}, err
	}
	return FormBanner{
		ID: id, Ubicacion: c["ubicacion"], Etiqueta: c["etiqueta"], Titulo: c["titulo"], Bajada: c["bajada"],
		Enlace: c["enlace"], TextoEnlace: c["textoEnlace"], Desde: c["desde"], Hasta: c["hasta"],
		Orden: entero(c["orden"]), Activo: marcado(c["activo"]), Imagen: imgs["imagen"],
		ImagenMovil: imgs["imagenMovil"], QuitarImagenMovil: marcado(c["quitarImagenMovil"]),
		Modo: c["modo"], PosicionTexto: c["posicionTexto"],
	}, nil
}

func formPromo(id string, r *multipart.Reader) (FormPromo, error) {
	c, img, err := leerFormulario(r, conImagen)
	if err != nil {
		return FormPromo{}, err
	}
	return FormPromo{
		ID: id, Medio: c["medio"], Titulo: c["titulo"], Detalle: c["detalle"], Dias: c["dias"], QuienPaga: c["quienPaga"],
		VigenciaDesde: c["vigenciaDesde"], VigenciaHasta: c["vigenciaHasta"], Porcentaje: c["porcentaje"],
		Orden: entero(c["orden"]), Activo: marcado(c["activo"]),
		QuitarImagen: marcado(c["quitarImagen"]), Imagen: img,
	}, nil
}

func (a *API) CrearBanner(ctx context.Context, r contenidoapi.CrearBannerRequestObject) (contenidoapi.CrearBannerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	f, err := formBanner("", r.Body)
	if err != nil {
		return nil, err
	}
	id, err := a.s.GuardarBanner(ctx, ses, f)
	if err != nil {
		return nil, err
	}
	return creado(map[string]string{"id": id}), nil
}

func (a *API) EditarBanner(ctx context.Context, r contenidoapi.EditarBannerRequestObject) (contenidoapi.EditarBannerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	f, err := formBanner(r.Id.String(), r.Body)
	if err != nil {
		return nil, err
	}
	_, err = a.s.GuardarBanner(ctx, ses, f)
	return listo(), err
}

func (a *API) BorrarBanner(ctx context.Context, r contenidoapi.BorrarBannerRequestObject) (contenidoapi.BorrarBannerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarBanner(ctx, ses, r.Id.String())
}

func (a *API) OrdenarBanners(ctx context.Context, r contenidoapi.OrdenarBannersRequestObject) (contenidoapi.OrdenarBannersResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(r.Body.Ids))
	for i, id := range r.Body.Ids {
		ids[i] = id.String()
	}
	return listo(), a.s.OrdenarBanners(ctx, ses, string(r.Body.Ubicacion), ids)
}

func (a *API) PrenderBanner(ctx context.Context, r contenidoapi.PrenderBannerRequestObject) (contenidoapi.PrenderBannerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.PrenderBanner(ctx, ses, r.Id.String(), r.Body.Activo)
}

func (a *API) DuplicarBanner(ctx context.Context, r contenidoapi.DuplicarBannerRequestObject) (contenidoapi.DuplicarBannerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := a.s.DuplicarBanner(ctx, ses, r.Id.String())
	if err != nil {
		return nil, err
	}
	return creado(map[string]string{"id": id}), nil
}

func (a *API) CrearPromo(ctx context.Context, r contenidoapi.CrearPromoRequestObject) (contenidoapi.CrearPromoResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	f, err := formPromo("", r.Body)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.GuardarPromo(ctx, ses, f)
}

func (a *API) EditarPromo(ctx context.Context, r contenidoapi.EditarPromoRequestObject) (contenidoapi.EditarPromoResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	f, err := formPromo(r.Id.String(), r.Body)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.GuardarPromo(ctx, ses, f)
}

func (a *API) BorrarPromo(ctx context.Context, r contenidoapi.BorrarPromoRequestObject) (contenidoapi.BorrarPromoResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarPromo(ctx, ses, r.Id.String())
}

// --- las reseñas del negocio ---

func (a *API) ResenasDelNegocio(ctx context.Context, _ contenidoapi.ResenasDelNegocioRequestObject) (contenidoapi.ResenasDelNegocioResponseObject, error) {
	v, err := a.s.ResenasDelNegocio(ctx)
	return ok(v), err
}

func (a *API) ResumenDelNegocio(ctx context.Context, _ contenidoapi.ResumenDelNegocioRequestObject) (contenidoapi.ResumenDelNegocioResponseObject, error) {
	v, err := a.s.ResumenDelNegocio(ctx)
	if v != nil {
		v.Lugares = a.google.Lugares()
	}
	return ok(v), err
}

func (a *API) AdminResenasDelNegocio(ctx context.Context, _ contenidoapi.AdminResenasDelNegocioRequestObject) (contenidoapi.AdminResenasDelNegocioResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.q.ResenasDelNegocioTodas(ctx)
	return ok(v), err
}

func formNegocio(id string, b *contenidoapi.FormResenaNegocio) FormResenaNegocio {
	f := FormResenaNegocio{ID: id, Autor: b.Autor, Texto: b.Texto, Estrellas: b.Estrellas, Publicada: b.Publicada}
	if b.Fecha != nil {
		f.Fecha = *b.Fecha
	}
	if b.Sucursal != nil {
		f.Sucursal = string(*b.Sucursal)
	}
	return f
}

func (a *API) CrearResenaDelNegocio(ctx context.Context, r contenidoapi.CrearResenaDelNegocioRequestObject) (contenidoapi.CrearResenaDelNegocioResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	pub, err := a.s.GuardarResenaNegocio(ctx, ses, formNegocio("", r.Body))
	if err != nil {
		return nil, err
	}
	return ok(map[string]bool{"publicada": pub}), nil
}

func (a *API) EditarResenaDelNegocio(ctx context.Context, r contenidoapi.EditarResenaDelNegocioRequestObject) (contenidoapi.EditarResenaDelNegocioResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	pub, err := a.s.GuardarResenaNegocio(ctx, ses, formNegocio(r.Id.String(), r.Body))
	if err != nil {
		return nil, err
	}
	return ok(map[string]bool{"publicada": pub}), nil
}

func (a *API) PublicarResenaDelNegocio(ctx context.Context, r contenidoapi.PublicarResenaDelNegocioRequestObject) (contenidoapi.PublicarResenaDelNegocioResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.PublicarResenaNegocio(ctx, ses, r.Id.String(), r.Body.Publicada)
}

func (a *API) BorrarResenaDelNegocio(ctx context.Context, r contenidoapi.BorrarResenaDelNegocioRequestObject) (contenidoapi.BorrarResenaDelNegocioResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarResenaNegocio(ctx, ses, r.Id.String())
}

func (a *API) TraerDeGoogle(ctx context.Context, _ contenidoapi.TraerDeGoogleRequestObject) (contenidoapi.TraerDeGoogleResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	r, err := a.s.SincronizarGoogle(ctx, a.google)
	var eg *ErrGoogle
	if errors.As(err, &eg) {
		return nil, plataforma.NuevoProblema(http.StatusUnprocessableEntity, eg.Mensaje)
	}
	if err != nil {
		return nil, err
	}
	bitacora.Anotar(ctx, a.s.q, a.s.log, ses, sqlc.AccionAuditoriaCrear, "resena", "",
		"Trajo "+strconv.Itoa(r.Nuevas)+" reseñas nuevas de Google", nil)
	return ok(r), nil
}

// --- documentos, eventos, sitemap y contacto ---

func (a *API) Documentos(ctx context.Context, _ contenidoapi.DocumentosRequestObject) (contenidoapi.DocumentosResponseObject, error) {
	v, err := a.s.Documentos(ctx, auth.DeContexto(ctx))
	return ok(v), err
}

func (a *API) DocumentosReservados(ctx context.Context, _ contenidoapi.DocumentosReservadosRequestObject) (contenidoapi.DocumentosReservadosResponseObject, error) {
	if !FichaTecnicaPublicada(ctx, a.s.pool) {
		return ok(int32(0)), nil
	}
	v, err := a.s.q.DocumentosReservados(ctx)
	return ok(v), err
}

func (a *API) EventosProximos(ctx context.Context, _ contenidoapi.EventosProximosRequestObject) (contenidoapi.EventosProximosResponseObject, error) {
	v, err := a.s.EventosProximos(ctx)
	return ok(v), err
}

func (a *API) SlugsDeEventos(ctx context.Context, r contenidoapi.SlugsDeEventosRequestObject) (contenidoapi.SlugsDeEventosResponseObject, error) {
	v, err := a.s.q.SlugsDeEventosVisibles(ctx, int32(r.Params.Limite))
	return ok(v), err
}

func (a *API) EventoPorSlug(ctx context.Context, r contenidoapi.EventoPorSlugRequestObject) (contenidoapi.EventoPorSlugResponseObject, error) {
	v, err := a.s.EventoPorSlug(ctx, auth.DeContexto(ctx), r.Slug)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese evento no existe.")
	}
	return ok(v), nil
}

func (a *API) EventoVisible(ctx context.Context, r contenidoapi.EventoVisibleRequestObject) (contenidoapi.EventoVisibleResponseObject, error) {
	v, err := a.s.q.EventoVisible(ctx, r.Slug)
	return ok(v), err
}

func (o respuesta) VisitEventosPasadosResponse(w http.ResponseWriter) error { return o.escribir(w) }

// EventosPasados son los de «Así fueron», con su portada y cuántas fotos
// tienen.
func (a *API) EventosPasados(ctx context.Context, _ contenidoapi.EventosPasadosRequestObject) (contenidoapi.EventosPasadosResponseObject, error) {
	v, err := a.s.EventosPasados(ctx)
	return ok(v), err
}

// ics es el archivo de «Agregar a mi calendario».
type ics struct{ a *ArchivoDeCalendario }

func (i ics) VisitCalendarioDeEventoResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+i.a.Nombre+`"`)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(i.a.Datos)
	return err
}

func (a *API) CalendarioDeEvento(ctx context.Context, r contenidoapi.CalendarioDeEventoRequestObject) (contenidoapi.CalendarioDeEventoResponseObject, error) {
	v, err := a.s.CalendarioDeEvento(ctx, r.Slug, a.contacto.URLDelSitio())
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese evento no está publicado.")
	}
	return ics{v}, nil
}

func (a *API) Sitemap(ctx context.Context, r contenidoapi.SitemapRequestObject) (contenidoapi.SitemapResponseObject, error) {
	v, err := a.s.Sitemap(ctx, string(r.Seccion))
	return ok(v), err
}

func (a *API) EnviarConsulta(ctx context.Context, r contenidoapi.EnviarConsultaRequestObject) (contenidoapi.EnviarConsultaResponseObject, error) {
	c := Consulta{Nombre: r.Body.Nombre, Motivo: r.Body.Motivo, Mensaje: r.Body.Mensaje}
	if r.Body.Email != nil {
		c.Email = *r.Body.Email
	}
	if r.Body.Telefono != nil {
		c.Telefono = *r.Body.Telefono
	}
	if err := c.validar(); err != nil {
		return nil, err
	}
	// Por IP y por correo —o por teléfono, si no dejó correo—: la IP cuenta
	// siempre. La validación va antes, así un formulario mal llenado no gasta
	// intentos.
	ip := plataforma.IPDelCliente(plataforma.PedidoDe(ctx))
	nombre, valor := c.ClaveDelLimite()
	if v := a.lim.PorAmbos(ctx, limites.Contacto, ip, nombre, valor); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	res, err := a.s.EnviarConsulta(ctx, a.envio, a.contacto, c)
	if err != nil {
		return nil, err
	}
	return ok(map[string]ResultadoConsulta{"resultado": res}), nil
}

// PedirCatalogo cuenta por IP y por WhatsApp, como el contacto.
func (a *API) PedirCatalogo(ctx context.Context, r contenidoapi.PedirCatalogoRequestObject) (contenidoapi.PedirCatalogoResponseObject, error) {
	if _, _, err := validarPedidoDelCatalogo(r.Body.Nombre, r.Body.Telefono); err != nil {
		return nil, err
	}
	ip := plataforma.IPDelCliente(plataforma.PedidoDe(ctx))
	if v := a.lim.PorAmbos(ctx, limites.Catalogo, ip, "telefono", whatsapp.AWaId(r.Body.Telefono)); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	u, err := a.s.PedirCatalogo(ctx, a.envio, a.contacto, r.Body.Nombre, r.Body.Telefono)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"url": u}), nil
}

// Los pedidos del catálogo se atienden desde Profesionales: los ve quien
// entra ahí (dueño y vendedor), no solo quien edita el contenido.
func panelDelCatalogo(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/profesionales")...)
}

func (a *API) PedidosDelCatalogo(ctx context.Context, _ contenidoapi.PedidosDelCatalogoRequestObject) (contenidoapi.PedidosDelCatalogoResponseObject, error) {
	if _, err := panelDelCatalogo(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.PedidosDelCatalogo(ctx)
	return ok(v), err
}

func (a *API) AtenderPedidoDelCatalogo(ctx context.Context, r contenidoapi.AtenderPedidoDelCatalogoRequestObject) (contenidoapi.AtenderPedidoDelCatalogoResponseObject, error) {
	ses, err := panelDelCatalogo(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.s.AtenderPedidoDelCatalogo(ctx, r.Id.String(), ses.UserID, r.Body.Atendido); err != nil {
		return nil, err
	}
	return respuesta{codigo: http.StatusNoContent}, nil
}

// --- el listado completo (/admin/catalogo-moldava) ---

// archivo es el CSV o el .xlsx: Next le pone sus cabeceras.
type archivo struct {
	datos        []byte
	tipo, nombre string
}

func (o archivo) VisitCatalogoCsvResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", o.tipo)
	w.Header().Set("Content-Disposition", `attachment; filename="`+o.nombre+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(o.datos)
	return err
}

func panelDelListado(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra(PantallaDelCatalogo)...)
}

func (a *API) ListadoDelCatalogo(ctx context.Context, r contenidoapi.ListadoDelCatalogoRequestObject) (contenidoapi.ListadoDelCatalogoResponseObject, error) {
	if _, err := panelDelListado(ctx); err != nil {
		return nil, err
	}
	desde, hasta, err := RangoDeDias(r.Params.Desde, r.Params.Hasta, time.Now())
	if err != nil {
		return nil, err
	}
	filas, total, err := a.s.PedidosEntre(ctx, desde, hasta, topeDelListado)
	if err != nil {
		return nil, err
	}
	return ok(map[string]any{"filas": filas, "total": total,
		"desde": desde.Format(time.DateOnly), "hasta": hasta.AddDate(0, 0, -1).Format(time.DateOnly)}), nil
}

// CatalogoCsv baja el listado filtrado. Son nombres y teléfonos de gente de
// afuera: la bitácora anota quién se los llevó.
func (a *API) CatalogoCsv(ctx context.Context, r contenidoapi.CatalogoCsvRequestObject) (contenidoapi.CatalogoCsvResponseObject, error) {
	ses, err := panelDelListado(ctx)
	if err != nil {
		return nil, err
	}
	desde, hasta, err := RangoDeDias(r.Params.Desde, r.Params.Hasta, time.Now())
	if err != nil {
		return nil, err
	}
	filas, _, err := a.s.PedidosEntre(ctx, desde, hasta, topeDelListado)
	if err != nil {
		return nil, err
	}
	dias := desde.Format(time.DateOnly) + "-al-" + hasta.AddDate(0, 0, -1).Format(time.DateOnly)
	bitacora.Anotar(ctx, a.s.q, a.s.log, ses, sqlc.AccionAuditoriaExportar, EntidadDelReporte, "",
		"Exportó quiénes bajaron el catálogo de Moldava ("+formato.Cuantos(len(filas), "persona", "personas")+")", nil)
	texto := CsvDelCatalogo(filas)
	nombre := "catalogo-moldava-" + dias + ".csv"
	if r.Params.Formato != nil && *r.Params.Formato == contenidoapi.Xlsx {
		b, err := planilla.XlsxDesdeCsv(texto, "Catálogo Moldava")
		if err != nil {
			return nil, err
		}
		return archivo{datos: b, tipo: "application/octet-stream", nombre: strings.TrimSuffix(nombre, ".csv") + ".xlsx"}, nil
	}
	return archivo{datos: []byte(texto), tipo: "application/octet-stream", nombre: nombre}, nil
}

func (o respuesta) VisitListadoDelCatalogoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// --- sucursales, envíos y descuentos por medio de pago ---

func (a *API) Sucursales(ctx context.Context, _ contenidoapi.SucursalesRequestObject) (contenidoapi.SucursalesResponseObject, error) {
	v, err := a.s.q.SucursalesActivas(ctx)
	return ok(v), err
}

func (a *API) ZonasDeEnvio(ctx context.Context, _ contenidoapi.ZonasDeEnvioRequestObject) (contenidoapi.ZonasDeEnvioResponseObject, error) {
	v, err := a.s.q.ZonasDeEnvio(ctx)
	return ok(v), err
}

func (a *API) EscalasDePago(ctx context.Context, _ contenidoapi.EscalasDePagoRequestObject) (contenidoapi.EscalasDePagoResponseObject, error) {
	v, err := a.s.q.EscalasDePago(ctx)
	return ok(v), err
}

// --- el panel de documentación ---

func panelDocumentos(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/documentacion")...)
}

func (a *API) AdminDocumentos(ctx context.Context, _ contenidoapi.AdminDocumentosRequestObject) (contenidoapi.AdminDocumentosResponseObject, error) {
	if _, err := panelDocumentos(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.q.DocumentosDelPanel(ctx)
	if err != nil {
		return nil, err
	}
	productos, categorias, err := a.s.DestinosDeDocumentos(ctx)
	if err != nil {
		return nil, err
	}
	type conDestinos struct {
		sqlc.DocumentosDelPanelRow
		Productos  []Destino `json:"productos"`
		Categorias []Destino `json:"categorias"`
	}
	out := make([]conDestinos, len(v))
	for i := range v {
		v[i].Url = URLDelDocumento(v[i].ID)
		out[i] = conDestinos{v[i], nonil(productos[v[i].ID]), nonil(categorias[v[i].ID])}
	}
	return ok(out), nil
}

func nonil(d []Destino) []Destino {
	if d == nil {
		return []Destino{}
	}
	return d
}

func (a *API) DestinosDeDocumento(ctx context.Context, r contenidoapi.DestinosDeDocumentoRequestObject) (contenidoapi.DestinosDeDocumentoResponseObject, error) {
	ses, err := panelDocumentos(ctx)
	if err != nil {
		return nil, err
	}
	ids := func(u []openapi_types.UUID) []string {
		out := make([]string, len(u))
		for i := range u {
			out[i] = u[i].String()
		}
		return out
	}
	return listo(), a.s.GuardarDestinos(ctx, ses, r.Id.String(), ids(r.Body.Productos), ids(r.Body.Categorias))
}

// Rutas son las que no van por el contrato: el archivo de un documento
// técnico, que es un PDF o una planilla y no JSON.
func (a *API) Rutas(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/contenido/documentos/{id}/archivo", func(w http.ResponseWriter, r *http.Request) {
		datos, tipo, publico, nombre, err := a.s.ArchivoDeDocumento(r.Context(), auth.DeContexto(r.Context()), r.PathValue("id"))
		if err != nil {
			a.s.log.Error("no se pudo leer el documento", "error", err)
			plataforma.EscribirProblema(w, plataforma.NuevoProblema(http.StatusInternalServerError, "No pudimos abrir el documento."))
			return
		}
		if datos == nil {
			plataforma.EscribirProblema(w, plataforma.NuevoProblema(http.StatusNotFound, "No encontramos ese documento."))
			return
		}
		cache := "private, no-store"
		if publico {
			cache = "public, max-age=3600"
		}
		subidas.EntregarComo(w, datos, tipo, cache, nombre)
	})
}

func (a *API) CategoriasDeDocumentos(ctx context.Context, _ contenidoapi.CategoriasDeDocumentosRequestObject) (contenidoapi.CategoriasDeDocumentosResponseObject, error) {
	if _, err := panelDocumentos(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.q.CategoriasDeDocumentos(ctx)
	return ok(v), err
}

func (a *API) SubirDocumento(ctx context.Context, r contenidoapi.SubirDocumentoRequestObject) (contenidoapi.SubirDocumentoResponseObject, error) {
	ses, err := panelDocumentos(ctx)
	if err != nil {
		return nil, err
	}
	c, archivo, err := leerFormulario(r.Body, conDocumento)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.SubirDocumento(ctx, ses, FormDocumento{
		Titulo: c["titulo"], Descripcion: c["descripcion"], Categoria: c["categoria"],
		SoloProfesionales: marcado(c["soloProfesionales"]), Archivo: archivo,
	})
}

func (a *API) ArchivoNuevoDeDocumento(ctx context.Context, r contenidoapi.ArchivoNuevoDeDocumentoRequestObject) (contenidoapi.ArchivoNuevoDeDocumentoResponseObject, error) {
	ses, err := panelDocumentos(ctx)
	if err != nil {
		return nil, err
	}
	_, archivo, err := leerFormulario(r.Body, conDocumento)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.ArchivoNuevoDeDocumento(ctx, ses, r.Id.String(), archivo)
}

func (a *API) VisibilidadDocumento(ctx context.Context, r contenidoapi.VisibilidadDocumentoRequestObject) (contenidoapi.VisibilidadDocumentoResponseObject, error) {
	ses, err := panelDocumentos(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.VisibilidadDocumento(ctx, ses, r.Id.String(), r.Body.SoloProfesionales)
}

func (a *API) ActivarDocumento(ctx context.Context, r contenidoapi.ActivarDocumentoRequestObject) (contenidoapi.ActivarDocumentoResponseObject, error) {
	ses, err := panelDocumentos(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.ActivarDocumento(ctx, ses, r.Id.String(), r.Body.Activo)
}

// NombreDelAjuste es cómo se llama un ajuste del sitio en la bitácora: su
// descripción, o la clave sin guiones.
func NombreDelAjuste(clave, descripcion string) string {
	switch clave {
	case "whatsapp_tope_mensajes":
		return "Tope de mensajes del bot de WhatsApp"
	case "whatsapp_numero_humano":
		return "Número de WhatsApp de una persona"
	case "whatsapp_principal":
		return "Número de WhatsApp del sitio"
	}
	if descripcion != "" {
		return descripcion
	}
	return strings.ReplaceAll(clave, "_", " ")
}

// telefonoDelAjuste escribe un número de WhatsApp como se lee («223
// 590-3118»); el resto de los ajustes, como está.
func telefonoDelAjuste(clave, v string) string {
	if _, ok := numerosDeWhatsApp[clave]; ok {
		return formato.Telefono(v)
	}
	return v
}

func vacio(v string) string {
	if strings.TrimSpace(v) == "" {
		return "(vacío)"
	}
	return v
}

func resumirTexto(v string, n int) string {
	r := []rune(v)
	if len(r) <= n {
		return v
	}
	return string(r[:n]) + "…"
}
