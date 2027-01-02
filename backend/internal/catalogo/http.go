package catalogo

import (
	"context"
	"encoding/json"
	"errors"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"mjbj/internal/limites"
	"net/http"
	"net/netip"
	"strings"

	"mjbj/internal/api/catalogoapi"
	"mjbj/internal/auth"
	"mjbj/internal/pdf"
	"mjbj/internal/plataforma"
)

// API son las rutas del catálogo (api/catalogo.yaml).
type API struct {
	s       *Servicio
	lim     *limites.Limitador
	interna plataforma.ConfigInterna
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, lim *limites.Limitador, interna plataforma.ConfigInterna) *API {
	return &API{s: s, lim: lim, interna: interna}
}

var _ catalogoapi.StrictServerInterface = (*API)(nil)

// ok es la respuesta 200 de todas las rutas: escribe la estructura del
// servicio tal cual. Implementa la interfaz de respuesta de cada operación;
// que la forma coincida con el contrato lo verifican los tests (validan cada
// respuesta contra api/catalogo.yaml).
type ok struct{ v any }

func (o ok) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func (o ok) VisitMiListaResponse(w http.ResponseWriter) error            { return o.escribir(w) }
func (o ok) VisitListaVigenteResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o ok) VisitCategoriasResponse(w http.ResponseWriter) error         { return o.escribir(w) }
func (o ok) VisitMarcasResponse(w http.ResponseWriter) error             { return o.escribir(w) }
func (o ok) VisitRubrosResponse(w http.ResponseWriter) error             { return o.escribir(w) }
func (o ok) VisitProductosResponse(w http.ResponseWriter) error          { return o.escribir(w) }
func (o ok) VisitPaginaDeProductosResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o ok) VisitResumenDeProductosResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o ok) VisitProductoResponse(w http.ResponseWriter) error           { return o.escribir(w) }
func (o ok) VisitSugeridosResponse(w http.ResponseWriter) error          { return o.escribir(w) }
func (o ok) VisitPreciosPorVarianteResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o ok) VisitComplementosResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o ok) VisitNumerosResponse(w http.ResponseWriter) error            { return o.escribir(w) }
func (o ok) VisitPortadaResponse(w http.ResponseWriter) error            { return o.escribir(w) }

// lista es la de quien pide, o la general si se pidió el precio público.
// **Con publico=true no se mira la cookie**: es lo que Next guarda en su
// caché compartida, y un precio de lista propia ahí se le serviría a
// cualquiera.
// lista es la que se aplica: la general con publico=true; la pedida con
// lista=<id>, que solo acepta un pedido de Next con el secreto interno (si no,
// cualquiera vería los precios de otra lista); si no, la de la sesión.
func (a *API) lista(ctx context.Context, publico *bool, pedida *openapi_types.UUID) (Lista, error) {
	if pedida != nil {
		if !a.interna.EsInterno(plataforma.PedidoDe(ctx)) {
			return Lista{}, plataforma.NuevoProblema(http.StatusForbidden, "La lista solo la puede pedir el sitio.")
		}
		return a.s.Dada(ctx, pedida.String())
	}
	if publico != nil && *publico {
		return a.s.General(ctx)
	}
	return a.s.Vigente(ctx, auth.DeContexto(ctx))
}

// apagada dice si la tienda está apagada para la lista l: entonces las rutas
// públicas salen sin precios (ver tienda.go). La lista de un profesional
// los conserva si la regla lo deja (PreciosDelProfesional, H086).
func (a *API) apagada(ctx context.Context, l Lista) (bool, error) {
	t, err := a.s.Tienda(ctx)
	if err != nil || t.Activa {
		return false, err
	}
	pro, err := a.s.PreciosDelProfesional(ctx, auth.DeContexto(ctx), l)
	return !pro, err
}

// ocultarDelPublico ajusta los filtros a lo que la tienda deja ver: con el
// stock oculto, el filtro por stock no se aplica (si no, «solo con stock»
// decía qué hay aunque no se muestre).
func (a *API) ocultarDelPublico(ctx context.Context, l Lista, f *Filtros) error {
	t, err := a.s.Tienda(ctx)
	if err != nil {
		return err
	}
	apagada, err := a.apagada(ctx, l)
	if err != nil {
		return err
	}
	f.sinPrecios, f.sinStock = apagada, !t.StockVisible
	if f.sinStock {
		f.Stock = ""
	}
	return nil
}

// listado limpia una lista de tarjetas si la tienda está apagada. Las ofertas
// son un precio rebajado: sin precios no hay ninguna.
func (a *API) listado(ctx context.Context, l Lista, ps []ProductoListado, soloOfertas bool) ([]ProductoListado, error) {
	apagada, err := a.apagada(ctx, l)
	if err != nil {
		return ps, err
	}
	if !apagada {
		return a.s.ConsultaEnListado(ctx, ps, soloOfertas)
	}
	if soloOfertas {
		return []ProductoListado{}, nil
	}
	SinPrecios(ps)
	return ps, nil
}

func texto(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

type parametrosDeFiltro struct {
	Categoria, Subcategoria, Busqueda, Marca, Ids *string
	Stock, Orden                                  string
	SoloOfertas                                   *bool
}

func filtros(p parametrosDeFiltro) Filtros {
	f := Filtros{
		Categoria: texto(p.Categoria), Subcategoria: texto(p.Subcategoria), Busqueda: texto(p.Busqueda),
		Marca: texto(p.Marca), Stock: p.Stock, Orden: p.Orden, SoloOfertas: p.SoloOfertas != nil && *p.SoloOfertas,
		// Desde el sitio, sin nada tal cual se prueba lo que se parece
		// («fenolco»). El bot no: con cero resultados prueba otras cosas.
		Aproximada: true,
	}
	if p.Ids != nil {
		f.IDs = []string{}
		for _, id := range strings.Split(*p.Ids, ",") {
			if id = strings.TrimSpace(id); id != "" {
				f.IDs = append(f.IDs, id)
			}
		}
	}
	return f
}

func (a *API) ListaVigente(ctx context.Context, _ catalogoapi.ListaVigenteRequestObject) (catalogoapi.ListaVigenteResponseObject, error) {
	ses := auth.DeContexto(ctx)
	l, err := a.s.Vigente(ctx, ses)
	if err != nil {
		return nil, err
	}
	vista, err := a.s.Vista(ctx, ses, l)
	if err != nil {
		return nil, err
	}
	return ok{map[string]any{"lista": l, "vista": vista}}, nil
}

func (a *API) Categorias(ctx context.Context, _ catalogoapi.CategoriasRequestObject) (catalogoapi.CategoriasResponseObject, error) {
	c, err := a.s.Categorias(ctx)
	return ok{c}, err
}

func (a *API) Marcas(ctx context.Context, r catalogoapi.MarcasRequestObject) (catalogoapi.MarcasResponseObject, error) {
	m, err := a.s.Marcas(ctx, texto(r.Params.Categoria))
	return ok{m}, err
}

func (a *API) Rubros(ctx context.Context, r catalogoapi.RubrosRequestObject) (catalogoapi.RubrosResponseObject, error) {
	m, err := a.s.Rubros(ctx, r.Params.Categoria)
	return ok{m}, err
}

func (a *API) Productos(ctx context.Context, r catalogoapi.ProductosRequestObject) (catalogoapi.ProductosResponseObject, error) {
	p := r.Params
	l, err := a.lista(ctx, p.Publico, p.Lista)
	if err != nil {
		return nil, err
	}
	f := filtros(parametrosDeFiltro{p.Categoria, p.Subcategoria, p.Busqueda, p.Marca, p.Ids,
		enumTexto(p.Stock), enumTexto(p.Orden), p.SoloOfertas})
	if err := a.frenarBusqueda(ctx, f); err != nil {
		return nil, err
	}
	if err := a.ocultarDelPublico(ctx, l, &f); err != nil {
		return nil, err
	}
	if p.Limite != nil {
		f.Limite = *p.Limite
	}
	ps, err := a.s.Claves(ctx, f, l)
	if err != nil {
		return nil, err
	}
	if p.SinFotos == nil || !*p.SinFotos {
		if err := a.s.Hidratar(ctx, ps); err != nil {
			return nil, err
		}
	}
	ps, err = a.listado(ctx, l, ps, f.SoloOfertas)
	return ok{ps}, err
}

// PaginaDeProductos filtra y ordena con las claves, recorta, y recién ahí
// busca las fotos: de las 24 a 120 tarjetas de la página, no de las dos mil
// del catálogo.
func (a *API) PaginaDeProductos(ctx context.Context, r catalogoapi.PaginaDeProductosRequestObject) (catalogoapi.PaginaDeProductosResponseObject, error) {
	p := r.Params
	l, err := a.lista(ctx, p.Publico, p.Lista)
	if err != nil {
		return nil, err
	}
	f := filtros(parametrosDeFiltro{p.Categoria, p.Subcategoria, p.Busqueda, p.Marca, p.Ids,
		enumTexto(p.Stock), enumTexto(p.Orden), p.SoloOfertas})
	if err := a.frenarBusqueda(ctx, f); err != nil {
		return nil, err
	}
	if err := a.ocultarDelPublico(ctx, l, &f); err != nil {
		return nil, err
	}
	ps, err := a.s.Claves(ctx, f, l)
	if err != nil {
		return nil, err
	}
	if ps, err = a.listado(ctx, l, ps, f.SoloOfertas); err != nil {
		return nil, err
	}
	pagina := 1
	if p.Pagina != nil {
		pagina = *p.Pagina
	}
	recortada := Recortar(ps, pagina)
	return ok{recortada}, a.s.Hidratar(ctx, recortada.Productos)
}

// ResumenDeProductos es cuántos son, desde cuánto y una foto, con los mismos
// filtros y la misma lista que el listado. Con la tienda apagada no hay
// «desde»: es un precio.
func (a *API) ResumenDeProductos(ctx context.Context, r catalogoapi.ResumenDeProductosRequestObject) (catalogoapi.ResumenDeProductosResponseObject, error) {
	p := r.Params
	l, err := a.lista(ctx, p.Publico, p.Lista)
	if err != nil {
		return nil, err
	}
	f := filtros(parametrosDeFiltro{p.Categoria, p.Subcategoria, p.Busqueda, p.Marca, p.Ids,
		enumTexto(p.Stock), enumTexto(p.Orden), p.SoloOfertas})
	if err := a.frenarBusqueda(ctx, f); err != nil {
		return nil, err
	}
	if err := a.ocultarDelPublico(ctx, l, &f); err != nil {
		return nil, err
	}
	ps, err := a.s.Claves(ctx, f, l)
	if err != nil {
		return nil, err
	}
	if ps, err = a.listado(ctx, l, ps, f.SoloOfertas); err != nil {
		return nil, err
	}
	res, err := a.s.ResumenDe(ctx, ps)
	return ok{res}, err
}

// frenarBusqueda pone tope por IP a la búsqueda libre de afuera: desde la
// tanda T8 Next ya no la guarda en su caché, y cada texto distinto llega a la
// base. El sitio (con el secreto interno) y el personal no tienen tope. Sin
// la IP de quien busca —un pedido que no pasó por Caddy— tampoco: si no,
// todas las visitas compartirían un solo cupo.
func (a *API) frenarBusqueda(ctx context.Context, f Filtros) error {
	if strings.TrimSpace(f.Busqueda) == "" || auth.DeContexto(ctx).EsStaff() {
		return nil
	}
	pedido := plataforma.PedidoDe(ctx)
	if pedido == nil || a.interna.EsInterno(pedido) {
		return nil
	}
	ip := plataforma.IPDelCliente(pedido)
	if dir, err := netip.ParseAddr(ip); err != nil || dir.IsPrivate() || dir.IsLoopback() {
		return nil
	}
	if v := a.lim.Permitido(ctx, limites.Busqueda, "ip:"+ip); !v.Permitido {
		return plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	return nil
}

// PermisoDeConversion frena por IP las fotos que el sitio convierte para el
// catálogo de Meta (app/feeds/meta-foto). Lo ya convertido queda en disco y
// no pregunta; cada conversión es CPU de sharp, y la ruta es anónima
// (revisión, 2/1/2027). Sin IP pública (un pedido que no pasó por Caddy)
// pasa, como la búsqueda: si no, todos compartirían un cupo.
func (a *API) PermisoDeConversion(ctx context.Context, _ catalogoapi.PermisoDeConversionRequestObject) (catalogoapi.PermisoDeConversionResponseObject, error) {
	if pedido := plataforma.PedidoDe(ctx); pedido != nil {
		ip := plataforma.IPDelCliente(pedido)
		if dir, err := netip.ParseAddr(ip); err == nil && !dir.IsPrivate() && !dir.IsLoopback() {
			if v := a.lim.Permitido(ctx, limites.FotoConvertida, "ip:"+ip); !v.Permitido {
				return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
			}
		}
	}
	return catalogoapi.PermisoDeConversion204Response{}, nil
}

func (a *API) Producto(ctx context.Context, r catalogoapi.ProductoRequestObject) (catalogoapi.ProductoResponseObject, error) {
	l, err := a.lista(ctx, r.Params.Publico, r.Params.Lista)
	if err != nil {
		return nil, err
	}
	p, err := a.s.Producto(ctx, r.Slug, l)
	if errors.Is(err, ErrNoExiste) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese producto no está en el catálogo.")
	}
	if err != nil {
		return nil, err
	}
	// La cantidad exacta no sale por la ruta pública, con el stock a la
	// vista o no: el sitio muestra el nivel (alto, medio, bajo) y ninguna
	// pantalla la usa. Era cuánto tiene la maderera de cada cosa, a un GET
	// de cualquiera (revisión del 22/12/2026).
	for i := range p.Variantes {
		p.Variantes[i].Disponibles = 0
	}
	apagada, err := a.apagada(ctx, l)
	if apagada {
		FichaSinPrecios(p)
	} else if err == nil {
		err = a.s.ConsultaEnFicha(ctx, p)
	}
	return ok{p}, err
}

func (a *API) Sugeridos(ctx context.Context, r catalogoapi.SugeridosRequestObject) (catalogoapi.SugeridosResponseObject, error) {
	limite := 4
	if r.Params.Limite != nil {
		limite = *r.Params.Limite
	}
	s, err := a.s.Sugeridos(ctx, r.Id.String(), r.Params.Categoria, r.Params.Excluir, limite)
	if err != nil {
		return nil, err
	}
	// Los sugeridos van a precio de público: con la tienda apagada, sin.
	apagada, err := a.apagada(ctx, Lista{})
	if apagada {
		SinPrecios(s.Complementarios)
		SinPrecios(s.Similares)
	} else if err == nil {
		if s.Complementarios, err = a.s.ConsultaEnListado(ctx, s.Complementarios, false); err == nil {
			s.Similares, err = a.s.ConsultaEnListado(ctx, s.Similares, false)
		}
	}
	return ok{s}, err
}

func (a *API) PreciosPorVariante(ctx context.Context, r catalogoapi.PreciosPorVarianteRequestObject) (catalogoapi.PreciosPorVarianteResponseObject, error) {
	l, err := a.lista(ctx, nil, r.Params.Lista)
	if err != nil {
		return nil, err
	}
	if apagada, err := a.apagada(ctx, l); err != nil || apagada {
		return ok{map[string]string{}}, err
	}
	m, err := a.s.PreciosPorVariante(ctx, l)
	if err == nil {
		err = a.s.ConsultaEnPrecios(ctx, m)
	}
	return ok{m}, err
}

func (a *API) Complementos(ctx context.Context, r catalogoapi.ComplementosRequestObject) (catalogoapi.ComplementosResponseObject, error) {
	l, err := a.s.Vigente(ctx, auth.DeContexto(ctx))
	if err != nil {
		return nil, err
	}
	limite := 4
	if r.Body.Limite != nil {
		limite = *r.Body.Limite
	}
	c, err := a.s.Complementos(ctx, r.Body.Variantes, limite, l)
	if err != nil {
		return nil, err
	}
	c, err = a.listado(ctx, l, c, false)
	return ok{c}, err
}

func (a *API) Numeros(ctx context.Context, _ catalogoapi.NumerosRequestObject) (catalogoapi.NumerosResponseObject, error) {
	n, err := a.s.NumerosDeLaEmpresa(ctx)
	return ok{n}, err
}

func (a *API) Portada(ctx context.Context, _ catalogoapi.PortadaRequestObject) (catalogoapi.PortadaResponseObject, error) {
	p, err := a.s.Portada(ctx)
	if err != nil {
		return nil, err
	}
	apagada, err := a.apagada(ctx, Lista{})
	if apagada {
		p.Ofertas = []ProductoListado{}
		SinPrecios(p.Destacados)
	} else if err == nil {
		if p.Ofertas, err = a.s.ConsultaEnListado(ctx, p.Ofertas, true); err == nil {
			p.Destacados, err = a.s.ConsultaEnListado(ctx, p.Destacados, false)
		}
	}
	return ok{p}, err
}

// enumTexto pasa un enum opcional generado a texto.
func enumTexto[T ~string](v *T) string {
	if v == nil {
		return ""
	}
	return string(*v)
}

// MiLista son las filas del PDF de /mi-lista-de-precios. Exige sesión: sin
// esto la lista profesional quedaría a un link de cualquiera.
func (a *API) MiLista(ctx context.Context, _ catalogoapi.MiListaRequestObject) (catalogoapi.MiListaResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	l, err := a.s.Vigente(ctx, ses)
	if err != nil {
		return nil, err
	}
	if err := a.s.ExigirTiendaPara(ctx, ses, l); err != nil {
		return nil, err
	}
	if v := a.lim.Permitido(ctx, limites.ListaDePrecios, "usuario:"+ses.UserID); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	filas, err := a.s.FilasDeMiLista(ctx, l)
	if err != nil {
		return nil, err
	}
	titulo := "Lista de precios"
	if l.EsDiferenciada && l.Nombre != nil {
		titulo = pdf.TituloDeLista(*l.Nombre)
	}
	return ok{map[string]any{"titulo": titulo, "filas": plataforma.SinNulos(filas)}}, nil
}
