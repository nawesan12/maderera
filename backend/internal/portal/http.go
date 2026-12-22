package portal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"mjbj/internal/api/portalapi"
	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
)

// API son las rutas de api/portal.yaml.
type API struct{ s *Servicio }

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio) *API { return &API{s: s} }

var _ portalapi.StrictServerInterface = (*API)(nil)

type respuesta struct{ v any }

func (o respuesta) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func (o respuesta) VisitMiFichaResponse(w http.ResponseWriter) error         { return o.escribir(w) }
func (o respuesta) VisitMiResumenResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitMisPedidosResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitMisPresupuestosResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitMiPresupuestoResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitResponderPresupuestoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitGuardarMisDatosResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitMisDireccionesResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitGuardarDireccionResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitBorrarDireccionResponse(w http.ResponseWriter) error  { return o.escribir(w) }

func hecho(m string) respuesta { return respuesta{map[string]string{"ok": m}} }

// cliente es la ficha de la sesión para leer: nil sin sesión o sin ficha.
func (a *API) cliente(ctx context.Context) (*Cliente, error) {
	ses := auth.DeContexto(ctx)
	if ses == nil {
		return nil, nil
	}
	return a.s.ClienteDe(ctx, ses)
}

// paraCambiar pide sesión, y la ficha.
func (a *API) paraCambiar(ctx context.Context) (*auth.Sesion, *Cliente, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, nil, err
	}
	c, err := a.s.ClienteDe(ctx, ses)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, nil, plataforma.Invalido(map[string]string{"cliente": "No encontramos tu ficha de cliente."})
	}
	return ses, c, nil
}

// delTitular es paraCambiar solo para el titular: sus datos, borrar la
// cuenta, las personas con acceso.
func (a *API) delTitular(ctx context.Context) (*auth.Sesion, *Cliente, error) {
	ses, c, err := a.paraCambiar(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !c.Titular {
		return nil, nil, plataforma.NuevoProblema(http.StatusForbidden, "Esto lo cambia el titular de la cuenta.")
	}
	return ses, c, nil
}

// paraPedir es paraCambiar con permiso de hacer pedidos.
func (a *API) paraPedir(ctx context.Context) (*auth.Sesion, *Cliente, error) {
	ses, c, err := a.paraCambiar(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !c.Puede(auth.HacerPedidos) {
		return nil, nil, auth.ErrSinPermiso
	}
	return ses, c, nil
}

func (a *API) MiFicha(ctx context.Context, _ portalapi.MiFichaRequestObject) (portalapi.MiFichaResponseObject, error) {
	c, err := a.cliente(ctx)
	return respuesta{map[string]any{"cliente": c}}, err
}

func (a *API) MiResumen(ctx context.Context, _ portalapi.MiResumenRequestObject) (portalapi.MiResumenResponseObject, error) {
	c, err := a.cliente(ctx)
	if err != nil || c == nil {
		return respuesta{Resumen{}}, err
	}
	r, err := a.s.ResumenDe(ctx, c)
	return respuesta{r}, err
}

func (a *API) MisPedidos(ctx context.Context, _ portalapi.MisPedidosRequestObject) (portalapi.MisPedidosResponseObject, error) {
	c, err := a.cliente(ctx)
	if err != nil || c == nil {
		return respuesta{[]Pedido{}}, err
	}
	v, err := a.s.Pedidos(ctx, c)
	return respuesta{v}, err
}

func (a *API) MisPresupuestos(ctx context.Context, _ portalapi.MisPresupuestosRequestObject) (portalapi.MisPresupuestosResponseObject, error) {
	c, err := a.cliente(ctx)
	if err != nil || c == nil {
		return respuesta{[]Presupuesto{}}, err
	}
	v, err := a.s.Presupuestos(ctx, c)
	return respuesta{v}, err
}

func (a *API) MiPresupuesto(ctx context.Context, r portalapi.MiPresupuestoRequestObject) (portalapi.MiPresupuestoResponseObject, error) {
	c, err := a.cliente(ctx)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese presupuesto no está.")
	}
	p, err := a.s.PresupuestoDe(ctx, c, r.Numero)
	if errors.Is(err, ErrNoEsta) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese presupuesto no está.")
	}
	return respuesta{p}, err
}

func (a *API) ResponderPresupuesto(ctx context.Context, r portalapi.ResponderPresupuestoRequestObject) (portalapi.ResponderPresupuestoResponseObject, error) {
	_, c, err := a.paraCambiar(ctx)
	if err != nil {
		return nil, err
	}
	motivo := ""
	if r.Body.Motivo != nil {
		motivo = *r.Body.Motivo
	}
	m, err := a.s.ResponderConMotivo(ctx, c, r.Numero, r.Body.Respuesta, motivo)
	if err != nil {
		return nil, err
	}
	return hecho(m), nil
}

func (a *API) GuardarMisDatos(ctx context.Context, r portalapi.GuardarMisDatosRequestObject) (portalapi.GuardarMisDatosResponseObject, error) {
	ses, c, err := a.delTitular(ctx)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if err := a.s.GuardarDatos(ctx, ses, c, FormDatos{Nombre: texto(b.Nombre), Telefono: texto(b.Telefono), RazonSocial: texto(b.RazonSocial),
		Cuit: texto(b.Cuit), CondicionIva: texto(b.CondicionIva)}); err != nil {
		return nil, err
	}
	return hecho("Guardamos tus datos."), nil
}

func (o respuesta) VisitPedirBorrarMisDatosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// PedirBorrarMisDatos: el cliente pide que borren sus datos (borrar.go).
func (a *API) PedirBorrarMisDatos(ctx context.Context, _ portalapi.PedirBorrarMisDatosRequestObject) (portalapi.PedirBorrarMisDatosResponseObject, error) {
	ses, c, err := a.delTitular(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.PedirBorrarDatos(ctx, ses, c)
	if err != nil {
		return nil, err
	}
	return hecho(m), nil
}

func (a *API) MisDirecciones(ctx context.Context, _ portalapi.MisDireccionesRequestObject) (portalapi.MisDireccionesResponseObject, error) {
	c, err := a.cliente(ctx)
	if err != nil || c == nil {
		return respuesta{[]Direccion{}}, err
	}
	v, err := a.s.Direcciones(ctx, c)
	return respuesta{v}, err
}

func (a *API) GuardarDireccion(ctx context.Context, r portalapi.GuardarDireccionRequestObject) (portalapi.GuardarDireccionResponseObject, error) {
	_, c, err := a.paraPedir(ctx)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if err := a.s.GuardarDireccion(ctx, c, FormDireccion{ID: texto(b.Id), Etiqueta: texto(b.Etiqueta), Calle: texto(b.Calle),
		Localidad: texto(b.Localidad), CodigoPostal: texto(b.CodigoPostal), Notas: texto(b.Notas),
		Predeterminada: b.Predeterminada != nil && *b.Predeterminada}); err != nil {
		return nil, err
	}
	return hecho("Dirección guardada."), nil
}

func (a *API) BorrarDireccion(ctx context.Context, r portalapi.BorrarDireccionRequestObject) (portalapi.BorrarDireccionResponseObject, error) {
	_, c, err := a.paraPedir(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.s.BorrarDireccion(ctx, c, r.Id); err != nil {
		return nil, err
	}
	return hecho("Dirección eliminada."), nil
}

func (o respuesta) VisitSeguirPedidoResponse(w http.ResponseWriter) error { return o.escribir(w) }

func (a *API) SeguirPedido(ctx context.Context, r portalapi.SeguirPedidoRequestObject) (portalapi.SeguirPedidoResponseObject, error) {
	p, err := a.s.Seguir(ctx, auth.DeContexto(ctx), r.Numero, texto(r.Params.T))
	if errors.Is(err, ErrNoEsta) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "No encontramos ese pedido.")
	}
	if err != nil {
		return nil, err
	}
	return respuesta{p}, nil
}

func (o respuesta) VisitMiPedidoResponse(w http.ResponseWriter) error { return o.escribir(w) }

func (a *API) MiPedido(ctx context.Context, r portalapi.MiPedidoRequestObject) (portalapi.MiPedidoResponseObject, error) {
	c, err := a.cliente(ctx)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese pedido no está.")
	}
	p, err := a.s.MiPedido(ctx, c, r.Numero)
	if errors.Is(err, ErrNoEsta) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese pedido no está.")
	}
	return respuesta{p}, err
}

func (o respuesta) VisitSolicitarCambioDePedidoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSolicitudesDelPedidoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitResolverSolicitudDelPedidoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// SolicitarCambioDePedido: el cliente pide cambiar la dirección o cancelar.
func (a *API) SolicitarCambioDePedido(ctx context.Context, r portalapi.SolicitarCambioDePedidoRequestObject) (portalapi.SolicitarCambioDePedidoResponseObject, error) {
	if r.Body == nil {
		return nil, plataforma.Invalido(map[string]string{"tipo": "No entendimos qué querés cambiar."})
	}
	m, err := a.s.Solicitar(ctx, auth.DeContexto(ctx), r.Numero, texto(r.Body.T), string(r.Body.Tipo),
		texto(r.Body.Direccion), texto(r.Body.Motivo))
	if errors.Is(err, ErrNoEsta) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "No encontramos ese pedido.")
	}
	if err != nil {
		return nil, err
	}
	return hecho(m), nil
}

// SolicitudesDelPedido: las de la ficha del pedido, para quien entra a Pedidos.
func (a *API) SolicitudesDelPedido(ctx context.Context, r portalapi.SolicitudesDelPedidoRequestObject) (portalapi.SolicitudesDelPedidoResponseObject, error) {
	if _, err := auth.Exigir(ctx, roles.QuienEntra("/admin/pedidos")...); err != nil {
		return nil, err
	}
	l, err := a.s.SolicitudesDe(ctx, r.Id.String())
	if err != nil {
		return nil, err
	}
	return respuesta{l}, nil
}

// ResolverSolicitudDelPedido: aplicar la dirección, darla por hecha o descartarla.
func (a *API) ResolverSolicitudDelPedido(ctx context.Context, r portalapi.ResolverSolicitudDelPedidoRequestObject) (portalapi.ResolverSolicitudDelPedidoResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.QuienEntra("/admin/pedidos")...)
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, plataforma.Invalido(map[string]string{"accion": "No entendimos qué hacer."})
	}
	m, err := a.s.ResolverSolicitud(ctx, ses, r.Id.String(), r.Solicitud.String(), string(r.Body.Accion))
	if err != nil {
		return nil, err
	}
	return hecho(m), nil
}

func (o respuesta) VisitOpinarDelPedidoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// OpinarDelPedido: la reseña desde el enlace del pedido entregado.
func (a *API) OpinarDelPedido(ctx context.Context, r portalapi.OpinarDelPedidoRequestObject) (portalapi.OpinarDelPedidoResponseObject, error) {
	if r.Body == nil {
		return nil, plataforma.Invalido(map[string]string{"estrellas": "Elegí de una a cinco estrellas."})
	}
	slug, err := a.s.OpinarDelPedido(ctx, auth.DeContexto(ctx), r.Numero, texto(r.Body.T), r.Body.ProductId, r.Body.Estrellas, texto(r.Body.Texto))
	if errors.Is(err, ErrNoEsta) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "No encontramos ese pedido.")
	}
	if err != nil {
		return nil, err
	}
	return respuesta{map[string]string{"ok": "Gracias. La publicamos apenas la revisemos.", "slug": slug}}, nil
}

/* ------------------------- personas con acceso ------------------------- */

func (o respuesta) VisitMisCuentasResponse(w http.ResponseWriter) error         { return o.escribir(w) }
func (o respuesta) VisitElegirCuentaResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitPersonasDeMiCuentaResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitInvitarALaCuentaResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitCambiarPermisosDePersonaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSacarAccesoDePersonaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitPersonasDelClienteResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitSacarAccesoDesdeElPanelResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// MisCuentas: las que puede ver la sesión (vacío sin sesión).
func (a *API) MisCuentas(ctx context.Context, _ portalapi.MisCuentasRequestObject) (portalapi.MisCuentasResponseObject, error) {
	l, err := auth.CuentasDe(ctx, a.s.pool, auth.DeContexto(ctx))
	return respuesta{l}, err
}

// ElegirCuenta cambia la que ve la sesión.
func (a *API) ElegirCuenta(ctx context.Context, r portalapi.ElegirCuentaRequestObject) (portalapi.ElegirCuentaResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	c, err := auth.ElegirCuenta(ctx, a.s.pool, ses, r.Id)
	if err != nil {
		return nil, err
	}
	return respuesta{c}, nil
}

func (a *API) PersonasDeMiCuenta(ctx context.Context, _ portalapi.PersonasDeMiCuentaRequestObject) (portalapi.PersonasDeMiCuentaResponseObject, error) {
	_, c, err := a.delTitular(ctx)
	if err != nil {
		return nil, err
	}
	l, err := a.s.Personas(ctx, c.ID)
	return respuesta{l}, err
}

func permisosDe(p *portalapi.Permisos) *auth.Permisos {
	if p == nil {
		return nil
	}
	return &auth.Permisos{Precios: p.Precios, Pedidos: p.Pedidos, Cuenta: p.Cuenta, Pagar: p.Pagar}
}

func (a *API) InvitarALaCuenta(ctx context.Context, r portalapi.InvitarALaCuentaRequestObject) (portalapi.InvitarALaCuentaResponseObject, error) {
	ses, c, err := a.delTitular(ctx)
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, plataforma.Invalido(map[string]string{"correo": "Escribí su correo."})
	}
	p, err := a.s.Invitar(ctx, ses, c, FormInvitacion{Nombre: r.Body.Nombre, Correo: r.Body.Correo, Telefono: texto(r.Body.Telefono),
		Permisos: permisosDe(r.Body.Permisos)})
	if err != nil {
		return nil, err
	}
	return respuesta{p}, nil
}

func (a *API) CambiarPermisosDePersona(ctx context.Context, r portalapi.CambiarPermisosDePersonaRequestObject) (portalapi.CambiarPermisosDePersonaResponseObject, error) {
	ses, c, err := a.delTitular(ctx)
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, plataforma.Invalido(map[string]string{"permisos": "No entendimos qué cambiar."})
	}
	p, err := a.s.CambiarPermisos(ctx, ses, c, r.Id, *permisosDe((*portalapi.Permisos)(r.Body)))
	if err != nil {
		return nil, err
	}
	return respuesta{p}, nil
}

func (a *API) SacarAccesoDePersona(ctx context.Context, r portalapi.SacarAccesoDePersonaRequestObject) (portalapi.SacarAccesoDePersonaResponseObject, error) {
	ses, c, err := a.delTitular(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.SacarAcceso(ctx, ses, c.ID, r.Id, false)
	if err != nil {
		return nil, err
	}
	return hecho(m), nil
}

// PersonasDelCliente: en la ficha del cliente del panel.
func (a *API) PersonasDelCliente(ctx context.Context, r portalapi.PersonasDelClienteRequestObject) (portalapi.PersonasDelClienteResponseObject, error) {
	if _, err := auth.Exigir(ctx, roles.QuienEntra("/admin/clientes")...); err != nil {
		return nil, err
	}
	l, err := a.s.Personas(ctx, r.Id.String())
	return respuesta{l}, err
}

// SacarAccesoDesdeElPanel: la dueña, ante el empleado que se fue.
func (a *API) SacarAccesoDesdeElPanel(ctx context.Context, r portalapi.SacarAccesoDesdeElPanelRequestObject) (portalapi.SacarAccesoDesdeElPanelResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.QuienEntra("/admin/clientes")...)
	if err != nil {
		return nil, err
	}
	m, err := a.s.SacarAcceso(ctx, ses, r.Id.String(), r.Persona.String(), true)
	if err != nil {
		return nil, err
	}
	return hecho(m), nil
}
