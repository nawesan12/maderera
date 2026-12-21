package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"mjbj/internal/api/sesionapi"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// API son las rutas de sesión (api/sesion.yaml).
type API struct {
	s   *Servicio
	lim *limites.Limitador
	// enviarEnlace manda un link por correo: el de ingreso (EnlaceIngreso)
	// o el de confirmar el correo (EnlaceVerificar). Lo pone quien arma la
	// API (avisos importa auth, así que auth no puede llamarlo directo); sin
	// él, pedir un link no manda nada.
	enviarEnlace func(ctx context.Context, tipo, correo, nombre, url string)
	sitio        string
	// avisarPIN le avisa a los admins que alguien cargó o cambió su PIN
	// (push, como el tercer error): un PIN puesto por otro salta en el
	// momento.
	avisarPIN func(ctx context.Context, titulo, cuerpo string)
	// avisarIntentos le avisa a los admins que alguien probó claves contra
	// una cuenta del personal hasta frenarla (casos, 53).
	avisarIntentos func(ctx context.Context, titulo, cuerpo string)
}

// ConAvisoDeIntentos le da a la API cómo avisar a los admins de una cuenta
// del personal frenada por claves equivocadas.
func (a *API) ConAvisoDeIntentos(f func(ctx context.Context, titulo, cuerpo string)) *API {
	a.avisarIntentos = f
	return a
}

// ConAvisoDePIN le da a la API cómo avisar a los admins de un PIN nuevo.
func (a *API) ConAvisoDePIN(f func(ctx context.Context, titulo, cuerpo string)) *API {
	a.avisarPIN = f
	return a
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, lim *limites.Limitador) *API { return &API{s: s, lim: lim} }

// ConEnlaces le da a la API cómo mandar los links por correo y el sitio con
// que se arma la dirección.
func (a *API) ConEnlaces(sitio string, enviar func(ctx context.Context, tipo, correo, nombre, url string)) *API {
	a.sitio, a.enviarEnlace = strings.TrimSuffix(sitio, "/"), enviar
	return a
}

// EntrarConEnlace consume un link mágico. Con el freno del ingreso por IP:
// probar tokens al azar es otra forma de adivinar una clave.
func (a *API) EntrarConEnlace(ctx context.Context, req sesionapi.EntrarConEnlaceRequestObject) (sesionapi.EntrarConEnlaceResponseObject, error) {
	ip, agente := ipYAgente(ctx)
	if v := a.lim.Permitido(ctx, limites.Ingresar, "ip:"+ip); !v.Permitido {
		return nil, espera(v)
	}
	ses, proposito, err := a.s.UsarEnlace(ctx, plataforma.EscritorDe(ctx), req.Body.Token, ip, agente)
	switch {
	case errors.Is(err, ErrEnlaceVencido):
		return nil, plataforma.NuevoProblema(http.StatusGone, "El link venció. Pedí uno nuevo.")
	case errors.Is(err, ErrEnlaceInvalido):
		return nil, plataforma.NuevoProblema(http.StatusGone, "Este link ya se usó o no es válido.")
	case err != nil:
		return nil, err
	}
	a.lim.Devolver(ctx, limites.Ingresar, "ip:"+ip)
	return sesionapi.EntrarConEnlace200JSONResponse{Sesion: dto(ses), Proposito: sesionapi.EntrarConEnlace200JSONResponseBodyProposito(proposito)}, nil
}

// ClaveConEnlace pone la contraseña que eligió alguien del personal con el
// link del alta. Con el freno del ingreso por IP, como el link mágico.
func (a *API) ClaveConEnlace(ctx context.Context, req sesionapi.ClaveConEnlaceRequestObject) (sesionapi.ClaveConEnlaceResponseObject, error) {
	ip, _ := ipYAgente(ctx)
	if v := a.lim.Permitido(ctx, limites.Ingresar, "ip:"+ip); !v.Permitido {
		return nil, espera(v)
	}
	correo, err := a.s.PonerClaveConEnlace(ctx, req.Body.Token, req.Body.Clave)
	switch {
	case errors.Is(err, ErrClaveCorta):
		return nil, plataforma.Invalido(map[string]string{"clave": "La contraseña necesita 8 caracteres o más."})
	case errors.Is(err, ErrEnlaceVencido):
		return nil, plataforma.NuevoProblema(http.StatusGone, "El link venció. Pedí uno nuevo con «¿Te la olvidaste?», al entrar.")
	case errors.Is(err, ErrEnlaceInvalido):
		return nil, plataforma.NuevoProblema(http.StatusGone, "Este link ya se usó o no es válido.")
	case err != nil:
		return nil, err
	}
	a.lim.Devolver(ctx, limites.Ingresar, "ip:"+ip)
	return sesionapi.ClaveConEnlace200JSONResponse{Correo: correo}, nil
}

// PedirEnlace manda un link de ingreso al correo, si es de una cuenta.
// Contesta lo mismo en los dos casos: la respuesta no dice si el correo
// existe.
func (a *API) PedirEnlace(ctx context.Context, req sesionapi.PedirEnlaceRequestObject) (sesionapi.PedirEnlaceResponseObject, error) {
	if !correoValido(req.Body.Correo) {
		return nil, plataforma.Invalido(map[string]string{"correo": "Revisá el correo, no parece válido."})
	}
	ip, _ := ipYAgente(ctx)
	correo := normalizarCorreo(req.Body.Correo)
	if v := a.lim.PorAmbos(ctx, limites.Ingresar, ip, "correo", correo); !v.Permitido {
		return nil, espera(v)
	}
	nombre, token, tipo, err := a.s.EnlaceDeIngreso(ctx, correo)
	if err != nil {
		return nil, err
	}
	if token != "" && a.enviarEnlace != nil {
		// El del personal es el de elegir una contraseña nueva: otra página.
		ruta := "/entrar/"
		if tipo == EnlaceClavePersonal {
			ruta = "/entrar/clave/"
		}
		a.enviarEnlace(ctx, tipo, correo, nombre, a.sitio+ruta+token)
	}
	return sesionapi.PedirEnlace204Response{}, nil
}

// EstadoDeMiCorreo dice si la cuenta confirmó su correo: Mi cuenta pide
// confirmarlo mientras no.
func (a *API) EstadoDeMiCorreo(ctx context.Context, _ sesionapi.EstadoDeMiCorreoRequestObject) (sesionapi.EstadoDeMiCorreoResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	// El personal no lo necesita: entra solo con clave y no compra con su
	// cuenta del panel.
	v := ses.EsStaff()
	if !v {
		if v, err = a.s.CorreoVerificado(ctx, ses.UserID); err != nil {
			return nil, err
		}
	}
	return sesionapi.EstadoDeMiCorreo200JSONResponse{Verificado: v}, nil
}

// ReenviarVerificacion vuelve a mandar «Confirmá tu correo», con el freno
// del ingreso por cuenta: cada uno sale a la casilla de la cuenta y nada
// más, pero sin tope cualquiera con sesión mandaba correos sin fin.
func (a *API) ReenviarVerificacion(ctx context.Context, _ sesionapi.ReenviarVerificacionRequestObject) (sesionapi.ReenviarVerificacionResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	if v := a.lim.Permitido(ctx, limites.Ingresar, "verificar:"+ses.UserID); !v.Permitido {
		return nil, espera(v)
	}
	token, err := a.s.EnlaceDeVerificacion(ctx, ses)
	if err != nil {
		return nil, err
	}
	if token != "" && a.enviarEnlace != nil {
		a.enviarEnlace(ctx, EnlaceVerificar, ses.Correo, ses.Nombre, a.sitio+"/entrar/"+token)
	}
	return sesionapi.ReenviarVerificacion204Response{}, nil
}

var _ sesionapi.StrictServerInterface = (*API)(nil)

func dto(s *Sesion) sesionapi.Sesion {
	out := sesionapi.Sesion{UserId: s.UserID, Nombre: s.Nombre, Correo: s.Correo, Rol: sesionapi.SesionRol(s.Rol), ListaDePrecios: s.ListaPrecio}
	if s.RolStaff != nil {
		r := sesionapi.SesionRolStaff(*s.RolStaff)
		out.RolStaff = &r
	}
	return out
}

// Los mensajes son los de los formularios de Next (app/(auth)/…/actions.ts).
func correoValido(c string) bool { return plataforma.CorreoValido(strings.TrimSpace(c)) }

func ipYAgente(ctx context.Context) (string, string) {
	r := plataforma.PedidoDe(ctx)
	if r == nil {
		return "", ""
	}
	return plataforma.IPDelCliente(r), r.UserAgent()
}

func espera(v limites.Veredicto) *plataforma.Problema {
	p := plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	return p
}

// VerSesion es quién pide.
func (a *API) VerSesion(ctx context.Context, _ sesionapi.VerSesionRequestObject) (sesionapi.VerSesionResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	return sesionapi.VerSesion200JSONResponse(dto(ses)), nil
}

// Entrar valida y abre la sesión. Cuenta los intentos por IP y por correo.
func (a *API) Entrar(ctx context.Context, req sesionapi.EntrarRequestObject) (sesionapi.EntrarResponseObject, error) {
	b := req.Body
	errs := map[string]string{}
	if !correoValido(b.Correo) {
		errs["correo"] = "Revisá el correo, no parece válido."
	}
	if b.Clave == "" {
		errs["clave"] = "Escribí tu contraseña."
	}
	if len(errs) > 0 {
		return nil, plataforma.Invalido(errs)
	}
	ip, agente := ipYAgente(ctx)
	correo := normalizarCorreo(b.Correo)
	// Por IP y por correo (PorAmbos), y por correo una hora (casos, 53). El
	// mensaje es el mismo exista o no la cuenta: no dice si el correo está.
	porIP := a.lim.Permitido(ctx, limites.Ingresar, "ip:"+ip)
	porCorreo := a.lim.Permitido(ctx, limites.Ingresar, "correo:"+correo)
	porHora := a.lim.Permitido(ctx, limites.IngresarHora, "correo:"+correo)
	if !porCorreo.Permitido || !porHora.Permitido {
		if porCorreo.RecienFrenado || porHora.RecienFrenado {
			a.avisarSiEsDelPersonal(ctx, correo, ip)
		}
		v := porCorreo
		if !porHora.Permitido && (porCorreo.Permitido || porHora.EsperaSegundos > v.EsperaSegundos) {
			v = porHora
		}
		return nil, espera(v)
	}
	if !porIP.Permitido {
		return nil, espera(porIP)
	}
	recordar := b.Recordar == nil || *b.Recordar
	ses, err := a.s.Entrar(ctx, plataforma.EscritorDe(ctx), correo, b.Clave, ip, agente, recordar)
	if errors.Is(err, ErrCredenciales) {
		return nil, plataforma.Invalido(map[string]string{"clave": "El correo o la contraseña no coinciden."})
	}
	if err != nil {
		return nil, err
	}
	// Acertó: la cuenta se suelta. Si no, alguien que se equivoca dos veces y
	// después entra bien arrastraría el límite el resto de la ventana.
	a.lim.Soltar(ctx, limites.Ingresar, "correo:"+correo)
	a.lim.Soltar(ctx, limites.IngresarHora, "correo:"+correo)
	a.lim.Devolver(ctx, limites.Ingresar, "ip:"+ip)
	return sesionapi.Entrar200JSONResponse(dto(ses)), nil
}

// avisarSiEsDelPersonal le avisa a los admins que una cuenta del personal se
// frenó por claves equivocadas: con el panel, quien adivina entra a la caja.
// El cliente no: sería ruido, y su cuenta no abre el panel.
func (a *API) avisarSiEsDelPersonal(ctx context.Context, correo, ip string) {
	if a.avisarIntentos == nil {
		return
	}
	var nombre string
	err := a.s.pool.QueryRow(ctx, `SELECT u.name FROM "user" u JOIN profiles p ON p.user_id = u.id
		WHERE lower(u.email) = $1 AND p.role = 'staff'`, correo).Scan(&nombre)
	if err != nil {
		return
	}
	desde := ""
	if ip != "" {
		desde = " desde " + ip
	}
	a.avisarIntentos(context.WithoutCancel(ctx), "Intentos de entrar a la cuenta de "+nombre,
		"Probaron varias contraseñas equivocadas"+desde+" y la cuenta quedó frenada un rato. Si no fue "+nombre+", blanqueale la contraseña en Personal.")
}

// Salir borra la sesión. Sin sesión también contesta 204: el resultado es el
// mismo.
func (a *API) Salir(ctx context.Context, _ sesionapi.SalirRequestObject) (sesionapi.SalirResponseObject, error) {
	if err := a.s.Salir(ctx, plataforma.EscritorDe(ctx), plataforma.PedidoDe(ctx)); err != nil {
		return nil, err
	}
	return sesionapi.Salir204Response{}, nil
}

// Registrarse crea la cuenta de cliente. El registro no confirma el correo
// (todavía no hay remitente propio), así que el freno es cuántas cuentas
// crea una IP por hora.
func (a *API) Registrarse(ctx context.Context, req sesionapi.RegistrarseRequestObject) (sesionapi.RegistrarseResponseObject, error) {
	b := req.Body
	errs := map[string]string{}
	nombre := strings.TrimSpace(b.Nombre)
	if utf8.RuneCountInString(nombre) < 2 {
		errs["nombre"] = "Escribí tu nombre."
	} else if utf8.RuneCountInString(nombre) > 120 {
		errs["nombre"] = "El nombre es demasiado largo."
	}
	if !correoValido(b.Correo) {
		errs["correo"] = "Revisá el correo, no parece válido."
	}
	tel := ""
	if b.Telefono != nil {
		tel = strings.TrimSpace(*b.Telefono)
	}
	if n := utf8.RuneCountInString(tel); n < 6 || n > 40 {
		errs["telefono"] = "Dejanos un teléfono para coordinar las entregas."
	}
	if utf8.RuneCountInString(b.Clave) < 8 {
		errs["clave"] = "La contraseña necesita 8 caracteres o más."
	} else if utf8.RuneCountInString(b.Clave) > 128 {
		errs["clave"] = "La contraseña es demasiado larga."
	}
	if len(errs) > 0 {
		return nil, plataforma.Invalido(errs)
	}
	ip, agente := ipYAgente(ctx)
	if v := a.lim.Permitido(ctx, limites.Registrarse, "ip:"+ip); !v.Permitido {
		return nil, espera(v)
	}
	ses, verificar, err := a.s.Registrar(ctx, plataforma.EscritorDe(ctx), Alta{Nombre: nombre, Correo: b.Correo, Telefono: tel, Clave: b.Clave, Novedades: b.Novedades != nil && *b.Novedades}, ip, agente)
	if errors.Is(err, ErrCorreoUsado) {
		// Acá sí se dice: quien se registra necesita saber que tiene que
		// ingresar, y el dato no revela nada que un intento de alta no revele.
		return nil, plataforma.Invalido(map[string]string{"correo": "Ya hay una cuenta con ese correo. Probá ingresando."})
	}
	if err != nil {
		return nil, err
	}
	// «Confirmá tu correo»: hasta abrirlo, lo que se compró sin cuenta con
	// ese correo no pasa a la cuenta (verificar.go).
	if verificar != "" && a.enviarEnlace != nil {
		a.enviarEnlace(ctx, EnlaceVerificar, ses.Correo, ses.Nombre, a.sitio+"/entrar/"+verificar)
	}
	return sesionapi.Registrarse201JSONResponse(dto(ses)), nil
}

// CambiarClave pide la actual y cierra las otras sesiones.
func (a *API) EstadoDeClave(ctx context.Context, _ sesionapi.EstadoDeClaveRequestObject) (sesionapi.EstadoDeClaveResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	tiene, sin, err := a.s.EstadoDeClave(ctx, ses)
	if err != nil {
		return nil, err
	}
	return sesionapi.EstadoDeClave200JSONResponse{TieneClave: tiene, SinLaActual: sin}, nil
}

func (a *API) CambiarClave(ctx context.Context, req sesionapi.CambiarClaveRequestObject) (sesionapi.CambiarClaveResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(req.Body.Nueva) < 8 {
		return nil, plataforma.Invalido(map[string]string{"nueva": "La contraseña necesita 8 caracteres o más."})
	}
	actual := ""
	if req.Body.Actual != nil {
		actual = *req.Body.Actual
	}
	if err := a.s.CambiarClave(ctx, ses, actual, req.Body.Nueva); errors.Is(err, ErrCredenciales) {
		return nil, plataforma.Invalido(map[string]string{"actual": "La contraseña actual no es esa."})
	} else if err != nil {
		return nil, err
	}
	return sesionapi.CambiarClave204Response{}, nil
}

// MisSesiones: dónde está abierta la cuenta (casos, 51).
func (a *API) MisSesiones(ctx context.Context, _ sesionapi.MisSesionesRequestObject) (sesionapi.MisSesionesResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	v, err := a.s.Sesiones(ctx, ses.UserID, ses.Token())
	if err != nil {
		return nil, err
	}
	out := make(sesionapi.MisSesiones200JSONResponse, len(v))
	for i, x := range v {
		out[i] = sesionapi.SesionAbierta{Id: x.ID, Dispositivo: x.Dispositivo, Ip: x.IP, Desde: x.Desde, Usada: x.Usada, Actual: x.Actual}
	}
	return out, nil
}

// CerrarMisOtrasSesiones: todas menos esta («perdí el celular»).
func (a *API) CerrarMisOtrasSesiones(ctx context.Context, _ sesionapi.CerrarMisOtrasSesionesRequestObject) (sesionapi.CerrarMisOtrasSesionesResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	n, err := a.s.CerrarSesiones(ctx, ses.UserID, ses.Token())
	if err != nil {
		return nil, err
	}
	return sesionapi.CerrarMisOtrasSesiones200JSONResponse{Cerradas: int(n)}, nil
}

// CerrarMiSesion: una sola, por su id (solo de la propia cuenta).
func (a *API) CerrarMiSesion(ctx context.Context, req sesionapi.CerrarMiSesionRequestObject) (sesionapi.CerrarMiSesionResponseObject, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	cerro, err := a.s.CerrarSesion(ctx, ses.UserID, req.Id)
	if err != nil {
		return nil, err
	}
	if !cerro {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Esa sesión ya estaba cerrada.")
	}
	return sesionapi.CerrarMiSesion204Response{}, nil
}

// CargarPin guarda el PIN de autorización de un administrador. Cuenta los
// intentos como un ingreso: pide la clave de la cuenta, y sin tope sería una
// puerta para probar claves con la sesión de otro abierta.
func (a *API) CargarPin(ctx context.Context, req sesionapi.CargarPinRequestObject) (sesionapi.CargarPinResponseObject, error) {
	ses, err := Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	if !PINValido(req.Body.Pin) {
		return nil, plataforma.Invalido(map[string]string{"pin": "El PIN son de 6 a 8 números."})
	}
	sujeto := "usuario:" + ses.UserID
	if v := a.lim.Permitido(ctx, limites.Ingresar, sujeto); !v.Permitido {
		return nil, espera(v)
	}
	if err := a.s.CargarPIN(ctx, ses, req.Body.Clave, req.Body.Pin); errors.Is(err, ErrCredenciales) {
		return nil, plataforma.Invalido(map[string]string{"clave": "La contraseña no es esa."})
	} else if errors.Is(err, ErrSinClave) {
		return nil, plataforma.Invalido(map[string]string{"clave": "Tu cuenta no tiene contraseña: ponele una y después cargá el PIN."})
	} else if err != nil {
		return nil, err
	}
	if a.avisarPIN != nil {
		a.avisarPIN(context.WithoutCancel(ctx), "PIN de autorización", ses.Nombre+" cargó un PIN nuevo.")
	}
	a.lim.Soltar(ctx, limites.Ingresar, sujeto)
	// La bitácora no se puede importar desde acá (importa auth): se anota
	// con la misma consulta.
	correo, rol := ses.Correo, string(sqlc.StaffRoleAdmin)
	_ = a.s.q.AnotarEnBitacora(ctx, sqlc.AnotarEnBitacoraParams{
		UsuarioID: &ses.UserID, UsuarioNombre: ses.Nombre, UsuarioEmail: &correo, UsuarioRol: &rol,
		Accion: sqlc.AccionAuditoriaEditar, Entidad: "usuario", EntidadID: &ses.UserID, Descripcion: "Cargó su PIN de autorización",
	}) // si la bitácora falla, el PIN igual queda

	return sesionapi.CargarPin204Response{}, nil
}

// DestrabarPin borra los topes de errores del PIN. Cuenta los intentos como
// cargar el PIN: pide la clave de la cuenta.
func (a *API) DestrabarPin(ctx context.Context, req sesionapi.DestrabarPinRequestObject) (sesionapi.DestrabarPinResponseObject, error) {
	ses, err := Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	sujeto := "usuario:" + ses.UserID
	if v := a.lim.Permitido(ctx, limites.Ingresar, sujeto); !v.Permitido {
		return nil, espera(v)
	}
	if err := a.s.DestrabarPIN(ctx, ses, req.Body.Clave); errors.Is(err, ErrCredenciales) {
		return nil, plataforma.Invalido(map[string]string{"clave": "La contraseña no es esa."})
	} else if errors.Is(err, ErrSinClave) {
		return nil, plataforma.Invalido(map[string]string{"clave": "Tu cuenta no tiene contraseña: ponele una primero."})
	} else if err != nil {
		return nil, err
	}
	a.lim.Soltar(ctx, limites.Ingresar, sujeto)
	correo, rol := ses.Correo, string(sqlc.StaffRoleAdmin)
	_ = a.s.q.AnotarEnBitacora(ctx, sqlc.AnotarEnBitacoraParams{
		UsuarioID: &ses.UserID, UsuarioNombre: ses.Nombre, UsuarioEmail: &correo, UsuarioRol: &rol,
		Accion: sqlc.AccionAuditoriaEditar, Entidad: "usuario", EntidadID: &ses.UserID, Descripcion: "Destrabó el PIN de autorización",
	}) // si la bitácora falla, igual queda destrabado
	if a.avisarPIN != nil {
		a.avisarPIN(context.WithoutCancel(ctx), "PIN de autorización", ses.Nombre+" destrabó las autorizaciones.")
	}
	return sesionapi.DestrabarPin204Response{}, nil
}
