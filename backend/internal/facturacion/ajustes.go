package facturacion

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/fiscal"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
	"mjbj/internal/sqlc"
)

// Lo tributario de /admin/arca: los datos del emisor, los puntos de venta y
// el estado de la conexión con ARCA.

var regimenes = []string{"local", "convenio_multilateral", "exento", "no_inscripto"}

// opcional es el `?? null` de un campo opcional ya recortado.
func opcional(t string, esta bool) *string {
	if !esta {
		return nil
	}
	return &t
}

// datosEmisor es lo que dejaba el esquema de zod del emisor.
type datosEmisor struct {
	razon, cuit, condicion, localidad, regimen     string
	fantasia, domicilio, cp, tel, email, iibb, ley *string
	alicuota                                       float64
	percibe                                        bool
	inicio                                         *time.Time
	// sinPadron es la alícuota para quien no figura en el padrón (nil: no
	// se le percibe).
	sinPadron *float64
	// El arranque de la posición de IVA: el primer día del mes (nil: no
	// cargado) y los dos saldos a favor de la última DDJJ.
	ivaDesde             *time.Time
	ivaTecnico, ivaLibre float64
}

// validarEmisor es el esquema de guardarDatosEmisor.
func validarEmisor(c map[string]string) (datosEmisor, error) {
	var e esquema
	var d datosEmisor
	d.razon, _ = e.cadena("razonSocial", get(c, "razonSocial"), false, 2, "Falta la razón social.", 160)
	d.fantasia = opcional(e.cadena("nombreFantasia", vacioAUndef(c, "nombreFantasia"), true, 0, "", 160))
	cuit, _ := e.cadena("cuit", get(c, "cuit"), false, 0, "", 0)
	if e.ok() && !cuitZod.MatchString(cuit) {
		e.mal("cuit", "El CUIT tiene que tener 11 dígitos.")
	}
	d.cuit = fiscal.SoloDigitos(cuit)
	d.condicion = e.opcion("condicionIva", get(c, "condicionIva"), fiscal.Condiciones)
	d.domicilio = opcional(e.cadena("domicilio", vacioAUndef(c, "domicilio"), true, 0, "", 200))
	d.localidad, _ = e.cadena("localidad", vacioAUndef(c, "localidad"), true, 0, "", 80)
	d.cp = opcional(e.cadena("codigoPostal", vacioAUndef(c, "codigoPostal"), true, 0, "", 12))
	d.tel = opcional(e.cadena("telefono", vacioAUndef(c, "telefono"), true, 0, "", 40))
	d.email = opcional(e.cadena("email", vacioAUndef(c, "email"), true, 0, "", 120))
	d.iibb = opcional(e.cadena("ingresosBrutos", vacioAUndef(c, "ingresosBrutos"), true, 0, "", 40))
	reg := get(c, "regimenIibb")
	if reg.nulo || reg.s == "" {
		reg = texto("local")
	}
	d.regimen = e.opcion("regimenIibb", reg, regimenes)
	alicTexto, hayAlic := e.cadena("alicuotaPercepcionIibb", vacioAUndef(c, "alicuotaPercepcionIibb"), true, 0, "", 0)
	inicio, hayInicio := e.cadena("inicioActividades", vacioAUndef(c, "inicioActividades"), true, 0, "", 0)
	d.ley = opcional(e.cadena("leyenda", vacioAUndef(c, "leyenda"), true, 0, "", 500))
	if err := e.Problema(); err != nil {
		return d, err
	}
	d.percibe = c["percibeIibb"] == "on"
	if t := strings.TrimSpace(c["alicuotaIibbSinPadron"]); t != "" {
		x := precios.ParsearImporte(t)
		if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 || x > 100 {
			return d, plataforma.Invalido(map[string]string{"alicuotaIibbSinPadron": "La alícuota va en porcentaje, de 0 a 100."})
		}
		d.sinPadron = &x
	}
	if t := strings.TrimSpace(c["ivaDesde"]); t != "" {
		m, err := time.Parse("2006-01", t)
		if err != nil {
			return d, plataforma.Invalido(map[string]string{"ivaDesde": "Elegí el mes."})
		}
		d.ivaDesde = &m
	}
	for campo, destino := range map[string]*float64{"ivaSaldoTecnico": &d.ivaTecnico, "ivaSaldoLibre": &d.ivaLibre} {
		if t := strings.TrimSpace(c[campo]); t != "" {
			x := precios.ParsearImporte(t)
			if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
				return d, plataforma.Invalido(map[string]string{campo: "Revisá el saldo."})
			}
			*destino = jsmath.Redondear2(x)
		}
	}
	if !hayAlic {
		alicTexto = "0"
	}
	d.alicuota = precios.ParsearImporte(alicTexto)
	if math.IsNaN(d.alicuota) || math.IsInf(d.alicuota, 0) {
		d.alicuota = 0
	}
	if hayInicio && inicio != "" {
		t, err := time.Parse("2006-01-02", inicio)
		if err != nil {
			if t, err = time.Parse(time.RFC3339Nano, inicio); err != nil {
				// new Date(texto) inválido hacía tirar al guardar (un 500).
				return d, plataforma.Invalido(map[string]string{"inicioActividades": "Revisá la fecha de inicio de actividades."})
			}
		}
		d.inicio = &t
	}
	if d.localidad == "" {
		d.localidad = "Mar del Plata"
	}
	return d, nil
}

// GuardarEmisor es guardarDatosEmisor (solo el admin).
func (s *Servicio) GuardarEmisor(ctx context.Context, ses *auth.Sesion, c map[string]string) (string, error) {
	d, err := validarEmisor(c)
	if err != nil {
		return "", err
	}
	emisor, err := s.ObtenerEmisor(ctx)
	if err != nil {
		return "", err
	}
	// La percepción sale del padrón de ARBA: encenderla sin padrón vigente
	// es un interruptor que miente (no percibe a nadie, y el agente responde
	// con su plata por lo que no percibió). Solo al encenderla: con el padrón
	// vencido y la percepción ya encendida, cambiar el teléfono del emisor
	// fallaba (el vencido lo avisa el cierre).
	if d.percibe && !emisor.PercibeIibb {
		hay, err := hayPadronVigente(ctx, s.pool, s.ahora())
		if err != nil {
			return "", err
		}
		if !hay {
			return "", plataforma.Invalido(map[string]string{"percibeIibb": "Cargá el padrón de ARBA antes de encender la percepción."})
		}
	}
	var sinPadron *string
	if d.sinPadron != nil {
		t := jsmath.ToFixed(*d.sinPadron, 3)
		sinPadron = &t
	}
	// La alícuota única de antes queda en cero al guardar: ya no se usa, y
	// mientras tenga algo el cierre avisa que la percepción se apagó.
	if _, err := s.pool.Exec(ctx, `UPDATE configuracion_fiscal SET razon_social = $2, nombre_fantasia = $3, cuit = $4,
		condicion_iva = $5::condicion_iva, domicilio = $6, localidad = $7, codigo_postal = $8, telefono = $9, email = $10,
		ingresos_brutos = $11, regimen_iibb = $12::regimen_iibb, alicuota_percepcion_iibb = 0, percibe_iibb = $13,
		inicio_actividades = $14, leyenda = $15, alicuota_iibb_sin_padron = $16::numeric,
		iva_anclado_at = CASE WHEN iva_desde IS DISTINCT FROM $17::date OR iva_saldo_tecnico <> $18::numeric OR iva_saldo_libre <> $19::numeric
		  THEN now() ELSE iva_anclado_at END,
		iva_desde = $17::date, iva_saldo_tecnico = $18::numeric, iva_saldo_libre = $19::numeric, updated_at = now() WHERE id = $1`,
		emisor.ID, d.razon, d.fantasia, d.cuit, d.condicion, d.domicilio, d.localidad, d.cp, d.tel, d.email, d.iibb, d.regimen,
		d.percibe, d.inicio, d.ley, sinPadron, d.ivaDesde, jsmath.Fijo2(d.ivaTecnico), jsmath.Fijo2(d.ivaLibre)); err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "configuracion", "", "Cambió los datos fiscales del emisor", nil)
	return "Datos guardados.", nil
}

// PuntoDeVenta es un punto de venta habilitado en ARCA.
type PuntoDeVenta struct {
	ID            string  `json:"id"`
	Numero        int64   `json:"numero"`
	Nombre        string  `json:"nombre"`
	Modalidad     string  `json:"modalidad"`
	Activo        bool    `json:"activo"`
	NumeroInicial int64   `json:"numeroInicial"`
	BranchID      *string `json:"branchId"`
	Sucursal      *string `json:"sucursal"`
}

// PuntosDeVenta es listarPuntosVenta, por número.
func (s *Servicio) PuntosDeVenta(ctx context.Context) ([]PuntoDeVenta, error) {
	filas, err := s.pool.Query(ctx, `SELECT p.id, p.numero, p.nombre, p.modalidad, p.activo, p.numero_inicial, p.branch_id, b.name
		FROM puntos_venta p LEFT JOIN branches b ON b.id = p.branch_id ORDER BY p.numero`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []PuntoDeVenta{}
	for filas.Next() {
		var p PuntoDeVenta
		if err := filas.Scan(&p.ID, &p.Numero, &p.Nombre, &p.Modalidad, &p.Activo, &p.NumeroInicial, &p.BranchID, &p.Sucursal); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, filas.Err()
}

// datosPunto es lo que dejaba el esquema del punto de venta.
type datosPunto struct {
	id, sucursal    string
	numero, inicial float64
	nombre          string
	activo          bool
}

func validarPunto(c map[string]string) (datosPunto, error) {
	var e esquema
	var d datosPunto
	d.id = e.uuid("id", vacioAUndef(c, "id"), true)
	d.numero = e.entero("numero", get(c, "numero"), 1, 99999)
	d.nombre, _ = e.cadena("nombre", get(c, "nombre"), false, 2, "Poné un nombre.", 80)
	d.sucursal = e.uuid("branchId", vacioAUndef(c, "branchId"), true)
	d.activo = c["activo"] != "off"
	ini := vacioAUndef(c, "numeroInicial")
	if ini.nada {
		ini = texto("0")
	}
	d.inicial = e.entero("numeroInicial", ini, 0, 99_999_999)
	return d, e.Problema()
}

// GuardarPuntoDeVenta es guardarPuntoVenta (solo el admin): alta o edición.
func (s *Servicio) GuardarPuntoDeVenta(ctx context.Context, ses *auth.Sesion, c map[string]string) (string, error) {
	d, err := validarPunto(c)
	if err != nil {
		return "", err
	}
	id, numero, nombre, sucursal, activo, inicial := d.id, d.numero, d.nombre, d.sucursal, d.activo, d.inicial
	var branch *string
	if sucursal != "" {
		branch = &sucursal
	}
	if id != "" {
		_, err = s.pool.Exec(ctx, `UPDATE puntos_venta SET numero = $2, nombre = $3, branch_id = $4, activo = $5, numero_inicial = $6 WHERE id = $1`,
			id, int64(numero), nombre, branch, activo, int64(inicial))
	} else {
		_, err = s.pool.Exec(ctx, `INSERT INTO puntos_venta (numero, nombre, branch_id, activo, numero_inicial) VALUES ($1, $2, $3, $4, $5)`,
			int64(numero), nombre, branch, activo, int64(inicial))
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", err
		}
		return "", plataforma.Invalido(map[string]string{"numero": "Ya hay un punto de venta con el número " + jsmath.Texto(numero) + "."})
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "configuracion", "", "Cambió un punto de venta", nil)
	return "Punto de venta guardado.", nil
}

// UmbralConsumidorFinal es el monto desde el que la B pide el documento del
// comprador (casos, 45): el vigente, el de arranque y si alguien lo cambió.
type UmbralConsumidorFinal struct {
	Monto    float64 `json:"monto"`
	Arranque float64 `json:"arranque"`
	Cambiado bool    `json:"cambiado"`
}

// Umbral lee el monto vigente.
func (s *Servicio) Umbral(ctx context.Context) (UmbralConsumidorFinal, error) {
	ahora := s.ahora()
	u := UmbralConsumidorFinal{Arranque: fiscal.MontoIdentificarConsumidorFinal(ahora)}
	var err error
	if u.Monto, err = fiscal.UmbralVigente(ctx, s.pool, ahora); err != nil {
		return u, err
	}
	u.Cambiado = u.Monto != u.Arranque
	return u, nil
}

// GuardarUmbral cambia el monto (solo el admin, desde ARCA e impuestos). Rige
// desde ese momento: lo ya emitido no se toca.
func (s *Servicio) GuardarUmbral(ctx context.Context, ses *auth.Sesion, texto string) (string, error) {
	monto, ok := fiscal.ParsearUmbral(texto)
	if !ok {
		return "", plataforma.Invalido(map[string]string{"monto": "Escribí el monto en pesos, entre " +
			formato.MonedaEntera(fiscal.UmbralMinimo) + " y " + formato.MonedaEntera(fiscal.UmbralMaximo) + "."})
	}
	antes, err := s.Umbral(ctx)
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO site_settings (clave, valor) VALUES ($1, $2)
		ON CONFLICT (clave) DO UPDATE SET valor = excluded.valor, updated_at = now()`,
		fiscal.ClaveUmbral, strconv.FormatInt(int64(monto), 10)); err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "configuracion", "",
		"Cambió el monto desde el que se identifica al consumidor final: de "+formato.MonedaEntera(antes.Monto)+" a "+
			formato.MonedaEntera(monto), map[string]any{"antes": antes.Monto, "despues": monto})
	return "Desde " + formato.MonedaEntera(monto) + " se pide el DNI o CUIT.", nil
}

// EstadoArca es EstadoProveedorFiscal más lo que la pantalla de ARCA
// preguntaba por separado (qué credencial falta).
type EstadoArca struct {
	ID             string  `json:"id"` // arca | interno
	Operativo      bool    `json:"operativo"`
	Ambiente       *string `json:"ambiente"`
	Cuit           *string `json:"cuit"`
	Detalle        *string `json:"detalle"`
	ServicioArriba *bool   `json:"servicioArriba"`
	HayCertificado bool    `json:"hayCertificado"`
	HayClave       bool    `json:"hayClave"`
}

func cad(s string) *string { return &s }

// Estado pregunta a ARCA si está en pie (FEDummy, sin ticket).
func (s *Servicio) Estado(ctx context.Context) EstadoArca {
	e := EstadoArca{HayCertificado: s.env.HayCertificado(), HayClave: s.env.HayClave()}
	if !s.env.UsaArca() {
		e.ID = "interno"
		e.Detalle = cad("Los comprobantes se numeran y se imprimen, pero no se envían a ARCA: falta el certificado digital.")
		return e
	}
	cfg := s.env.Leer()
	e.ID, e.Ambiente, e.Cuit = "arca", &cfg.Ambiente, &cfg.Cuit
	arriba := false
	if body, err := fiscal.Llamar(ctx, cfg, s.bitacoraArca(), "FEDummy", "", nil); err == nil {
		arriba = fiscal.LeerDummy(body)
	}
	e.ServicioArriba = &arriba
	e.Operativo = arriba
	switch {
	case !arriba:
		e.Detalle = cad("Los servicios de ARCA no están respondiendo en este momento.")
	case cfg.Ambiente == "homologacion":
		e.Detalle = cad("Conectado a ARCA de prueba: los comprobantes no tienen valor fiscal.")
	default:
		if m := s.puntosQueArcaNoTiene(ctx, cfg); m != "" {
			e.Detalle = &m
		}
	}
	return e
}

// puntosQueArcaNoTiene compara los puntos de venta activos con los que ARCA
// tiene dados de alta para web service (FEParamGetPtosVenta). Un punto mal
// configurado (dado de alta en ARCA como «Factura en línea», con otro
// número, bloqueado o de baja) no se notaba hasta la primera venta: ARCA no
// autorizaba nada de ese punto y cada comprobante quedaba con el número
// tomado y sin CAE. Solo en producción: en homologación ARCA no tiene
// puntos. Si no se puede preguntar, no dice nada (el estado ya dice si
// ARCA está en pie).
func (s *Servicio) puntosQueArcaNoTiene(ctx context.Context, cfg *fiscal.Config) string {
	filas, err := s.pool.Query(ctx, `SELECT numero FROM puntos_venta WHERE activo ORDER BY numero`)
	if err != nil {
		return ""
	}
	activos, err := pgx.CollectRows(filas, pgx.RowTo[int64])
	if err != nil || len(activos) == 0 {
		return ""
	}
	// Unos minutos, lo que ya contestó ARCA (revisión del 23/12): cada vez
	// que se abría la pantalla se pedían el ticket y los puntos. Lo que no
	// se pudo preguntar no se guarda: la próxima vez se vuelve a intentar.
	clave := cfg.Ambiente + "|" + cfg.Cuit + "|" + fmt.Sprint(activos)
	if c := s.puntosArca; c != nil {
		c.mu.Lock()
		vale := c.clave == clave && s.ahora().Before(c.hasta)
		msj := c.msj
		c.mu.Unlock()
		if vale {
			return msj
		}
	}
	t, err := s.ticket(ctx, cfg)
	if err != nil {
		return ""
	}
	body, err := fiscal.Llamar(ctx, cfg, s.bitacoraArca(), "FEParamGetPtosVenta", fiscal.CuerpoPuntosDeVenta(fiscal.AuthXML(t, cfg.Cuit)), nil)
	if err != nil {
		return ""
	}
	deArca, msj := fiscal.LeerPuntosDeVenta(body)
	if msj != "" {
		return ""
	}
	m := mensajeDePuntos(activos, deArca)
	if c := s.puntosArca; c != nil {
		c.mu.Lock()
		c.clave, c.hasta, c.msj = clave, s.ahora().Add(DuracionPuntosDeArca), m
		c.mu.Unlock()
	}
	return m
}

// olvidarPuntosDeArca borra lo guardado (las pruebas que cambian lo que
// contesta el simulador).
func (s *Servicio) olvidarPuntosDeArca() {
	if c := s.puntosArca; c != nil {
		c.mu.Lock()
		c.clave = ""
		c.mu.Unlock()
	}
}

// mensajeDePuntos es lo que dice el estado de los puntos activos que ARCA
// no tiene habilitados para web service, o "" si están todos.
func mensajeDePuntos(activos []int64, deArca []fiscal.PuntoDeArca) string {
	faltan, bloqueados := fiscal.PuntosSinHabilitar(activos, deArca)
	lista := func(ns []int64) string {
		partes := make([]string, len(ns))
		for i, n := range ns {
			partes[i] = strconv.FormatInt(n, 10)
		}
		return strings.Join(partes, ", ")
	}
	var partes []string
	if len(faltan) == 1 {
		partes = append(partes, "El punto de venta "+lista(faltan)+" no está dado de alta en ARCA para facturar desde el sistema (web service)")
	} else if len(faltan) > 1 {
		partes = append(partes, "Los puntos de venta "+lista(faltan)+" no están dados de alta en ARCA para facturar desde el sistema (web service)")
	}
	if len(bloqueados) == 1 {
		partes = append(partes, "el punto de venta "+lista(bloqueados)+" está bloqueado o dado de baja en ARCA")
	} else if len(bloqueados) > 1 {
		partes = append(partes, "los puntos de venta "+lista(bloqueados)+" están bloqueados o dados de baja en ARCA")
	}
	if len(partes) == 0 {
		return ""
	}
	m := strings.Join(partes, ", y ")
	return strings.ToUpper(m[:1]) + m[1:] + ": lo que se facture ahí no se va a autorizar. Revisalo con el contador en ARCA (Administración de puntos de venta) o desactivalo en Puntos de venta."
}
