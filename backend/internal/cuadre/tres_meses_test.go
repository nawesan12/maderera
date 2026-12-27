package cuadre

import (
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/caja"
	"mjbj/internal/checkout"
	"mjbj/internal/cobros"
	"mjbj/internal/compras"
	"mjbj/internal/cortes"
	"mjbj/internal/entregas"
	"mjbj/internal/facturacion"
	"mjbj/internal/mostrador"
	"mjbj/internal/pagos"
	"mjbj/internal/pedidos"
	"mjbj/internal/reglas"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
	"mjbj/internal/stock"
	"mjbj/internal/ventas"
)

// **Tres meses de la maderera** (docs/tres-meses-simulados.md): del 31 de
// agosto al 29 de noviembre de 2026, día por día, con los servicios de
// verdad y el reloj de la prueba (reloj_test.go) en la hora de cada cosa.
// Cada día hábil abren las dos cajas, se vende en el mostrador con todos los
// medios, se factura (con ARCA caído algún rato), se devuelve, se cobran
// cuentas con cheques que se depositan, rebotan o se endosan, se compra y se
// paga a los proveedores, entra lo del sitio y el bot por Mercado Pago, se
// corta, se traslada, se rompe, se cuenta, se gasta, se guarda en la caja
// fuerte, se deposita y se cierra cada caja. Al principio de cada mes el
// contador cierra el anterior, se exporta su paquete y siguen llegando
// cosas tardías. Después de cada día, los cruces (tres_meses_control_test.go).
//
// Es larga (minutos): se corre aparte.
//
//	MJBJ_TRES_MESES=1 nice go test -p 1 -count=1 -run TresMeses -timeout 60m ./internal/cuadre/
func TestTresMesesDeLaMadereraCierran(t *testing.T) {
	if testing.Short() || os.Getenv("MJBJ_TRES_MESES") == "" {
		t.Skip("larga: MJBJ_TRES_MESES=1 para correrla")
	}
	// Los errores que los servicios solo dejan en el registro, a la vista.
	antes := silencio
	silencio = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	defer func() { silencio = antes }()
	m := armarTresMeses(t)
	desde := time.Date(2026, 8, 31, 0, 0, 0, 0, reportes.Argentina)
	dias := 91 // del 31/8 al 29/11
	if n, err := strconv.Atoi(os.Getenv("MJBJ_TRES_MESES_DIAS")); err == nil && n > 0 {
		dias = n
	}
	for i := 0; i < dias; i++ {
		dia := desde.AddDate(0, 0, i)
		m.unDia(t, dia)
		if t.Failed() && os.Getenv("MJBJ_SEGUIR") == "" {
			t.Fatalf("el %s no cerró (MJBJ_SEGUIR=1 para seguir igual)", dia.Format("02/01"))
		}
	}
	// El cierre de noviembre, como lo haría el contador en diciembre, y lo
	// que llega después.
	for _, d := range []time.Time{time.Date(2026, 12, 1, 0, 0, 0, 0, reportes.Argentina), time.Date(2026, 12, 2, 0, 0, 0, 0, reportes.Argentina),
		time.Date(2026, 12, 3, 0, 0, 0, 0, reportes.Argentina)} {
		m.unDia(t, d)
	}
	m.alFinal(t)
	m.cantidades.informar(t)
}

// tresMeses es la maderera de los tres meses: la de la semana (los mismos
// ayudantes) con el reloj, más catálogo, clientes, proveedores y lo que se
// lleva la cuenta de lo que pasó.
type tresMeses struct {
	*semana
	reloj *reloj
	r     *rand.Rand
	carla *auth.Sesion // otra vendedora de Casa Central
	cor   *cortes.Servicio

	productos   []producto
	clientes    []cliente
	proveedores []string
	regimen     string // IIBB que retiene la maderera

	// Lo que la prueba sabe que pasó, para cruzarlo con lo que dicen las
	// pantallas.
	cajon      map[string]float64 // lo contado al cerrar el último turno de cada sucursal
	turno      map[string]string  // el turno abierto de cada sucursal
	vendedores map[string][]*auth.Sesion
	fisico     map[[2]string]float64 // [variante, sucursal]
	diferencia float64               // Σ de lo que faltó o sobró en los arqueos

	facturasB         []facturaHecha // para devolver
	acopios           []acopio
	senas             []sena
	delSitio          []delSitio
	cortesEnCola      []string
	sinConexion       []sinConexion
	avisosTarde       []avisoTarde
	enCartera         []string // cheques recibidos (ids)
	depositados       []chequeDepositado
	congelados        map[string]mesCongelado
	cerrados          []string
	arcaCaido         bool
	sinCaeDeAyer      bool
	ultimoDiaHabil    time.Time
	numeroCheque      int
	numeroFactura     int
	cantidades        *cantidades
	facturasQueLlegan []func()
	sinSincronizar    map[string]float64
	sinLlegar         map[[2]string]float64
	redondeo          float64
}

type producto struct {
	variante, nombre, unidad string
	precio, costo            float64
	minimo, objetivo         float64 // en Casa Central; el Aserradero tiene la cuarta parte
	cortable                 bool
}

type cliente struct {
	id, nombre, razon, cuit string
	ri, cuenta              bool
}

type facturaHecha struct {
	invoice, pedido, sucursal string
	cuando                    time.Time
}

type acopio struct {
	pedido    string
	renglones map[string]float64 // order_item → lo que falta retirar
	sucursal  string
}

type sena struct {
	pedido, cliente string
	listo           time.Time
	total, adelanto float64
}

type delSitio struct {
	pedido, numero string
	retira         time.Time
	bot            bool
}

type sinConexion struct {
	venta      mostrador.VentaPedida
	sincroniza time.Time
}

type avisoTarde struct {
	pago, numero string
	monto        float64
	cuando       time.Time
}

type chequeDepositado struct {
	id     string
	cuando time.Time
}

type mesCongelado struct {
	blanco, negro string
	paquete       map[string][][]string
}

// cantidades es lo que se simuló, para el informe.
type cantidades struct {
	dias, habiles                                                   int
	ventas, porMedio                                                map[string]int
	facturasA, facturasB, sinFactura, sinCae, recuperados           int
	devoluciones, senas, acopios, retirosDeAcopio, delSitio, delBot int
	avisosRepetidos, avisosTarde, vencidos                          int
	sinConexion, sinConexionTarde, sinConexionMesCerrado            int
	cortes                                                          int
	recibos, cheques, rechazados, endosados, acreditados            int
	compras, pagosProveedor, retenciones, echeqs                    int
	roturas, conteos, traslados, gastos, retirosFuerte, depositos   int
	liquidaciones, turnos, turnosConDiferencia                      int
	cierres, controles                                              int
}

func (c *cantidades) informar(t *testing.T) {
	medios := make([]string, 0, len(c.porMedio))
	for k := range c.porMedio {
		medios = append(medios, k)
	}
	sort.Strings(medios)
	var pm []string
	for _, k := range medios {
		pm = append(pm, fmt.Sprintf("%s %d", k, c.porMedio[k]))
	}
	t.Logf(`Lo simulado:
  %d días (%d hábiles), %d turnos de caja (%d con diferencia), %d controles diarios, %d cierres de mes
  %d ventas de mostrador: %s
  facturas A %d, B %d, sin factura %d; sin CAE al emitir %d (recuperados %d)
  devoluciones %d, señas %d, acopios %d (retiros %d), cortes %d
  sitio %d, bot %d (avisos repetidos %d, tardíos %d), vencidos sin pagar %d
  sin conexión %d (después de cerrar el turno %d, después de cerrar el mes %d)
  recibos %d, cheques recibidos %d (acreditados %d, rechazados %d, endosados %d)
  compras %d, pagos a proveedores %d (retenciones %d, e-cheqs %d)
  roturas %d, conteos %d, traslados %d, gastos %d, retiros a la caja fuerte %d, depósitos %d, liquidaciones %d`,
		c.dias, c.habiles, c.turnos, c.turnosConDiferencia, c.controles, c.cierres,
		c.ventas["total"], strings.Join(pm, ", "),
		c.facturasA, c.facturasB, c.sinFactura, c.sinCae, c.recuperados,
		c.devoluciones, c.senas, c.acopios, c.retirosDeAcopio, c.cortes,
		c.delSitio, c.delBot, c.avisosRepetidos, c.avisosTarde, c.vencidos,
		c.sinConexion, c.sinConexionTarde, c.sinConexionMesCerrado,
		c.recibos, c.cheques, c.acreditados, c.rechazados, c.endosados,
		c.compras, c.pagosProveedor, c.retenciones, c.echeqs,
		c.roturas, c.conteos, c.traslados, c.gastos, c.retirosFuerte, c.depositos, c.liquidaciones)
}

const secretoDeCola = "secreto-de-prueba-del-cuadre-de-32-caracteres"

func armarTresMeses(t *testing.T) *tresMeses {
	t.Helper()
	s := armarSemana(t)
	rl := instalarReloj(t, s.pool)
	m := &tresMeses{semana: s, reloj: rl, r: rand.New(rand.NewPCG(20260901, 1)),
		cajon: map[string]float64{}, sinSincronizar: map[string]float64{}, sinLlegar: map[[2]string]float64{}, turno: map[string]string{}, fisico: map[[2]string]float64{},
		vendedores: map[string][]*auth.Sesion{}, congelados: map[string]mesCongelado{},
		cantidades: &cantidades{ventas: map[string]int{}, porMedio: map[string]int{}}}
	rl.fijar(t, time.Date(2026, 8, 31, 7, 0, 0, 0, reportes.Argentina))
	ahora := rl.ahora
	// Los servicios con el reloj de la prueba, como los arma cmd/mjbj.
	s.fac = s.fac.ConReloj(ahora)
	s.mos = mostrador.Nuevo(s.pool, silencio).ConClaveDeCola(secretoDeCola).ConFacturacion(s.fac).ConReloj(ahora)
	s.cob = cobros.Nuevo(s.pool, silencio).ConReloj(ahora)
	s.com = compras.Nuevo(s.pool, silencio).ConReloj(ahora)
	s.sto = stock.Nuevo(s.pool, silencio)
	s.ped = pedidos.Nuevo(s.pool, silencio).ConReloj(ahora)
	s.ent = entregas.Nuevo(s.pool, silencio)
	s.tie = checkout.Nuevo(s.pool, silencio).ConReloj(ahora)
	s.pag = pagos.Nuevo(s.pool, pagos.Config{Proveedor: "demo"}, silencio).ConReloj(ahora)
	s.rep = reportes.Nuevo(s.pool, silencio).ConReloj(ahora)
	s.pan = caja.NuevoPanel(s.pool, silencio).ConReloj(ahora)
	s.sim.Ahora = ahora
	m.cor = cortes.Nuevo(s.pool, silencio)
	if err := reglas.Fijar(s.ctx, s.pool, reglas.LoteYCupon, "opcional"); err != nil {
		fallo(t, err)
	}
	// El efectivo que va al banco sale, en los asientos, de la Caja que lo
	// tiene: el de las ventas sin factura, de la del B (con «estudio», la del
	// archivo del estudio queda en negativo y el cierre lo avisa).
	if err := reglas.Fijar(s.ctx, s.pool, reglas.DepositoDeEfectivo, "lo_que_hay"); err != nil {
		fallo(t, err)
	}
	m.carla = s.persona(t, "carla@cuadre.test", "Carla", sqlc.StaffRoleVendedor)
	m.vendedores[s.central] = []*auth.Sesion{s.ana, m.carla}
	m.vendedores[s.aserradero] = []*auth.Sesion{s.beto}

	// El catálogo: la placa y el tornillo de la semana y seis más.
	s.exec(t, `update product_variants set largo_mm = 2440, ancho_mm = 1220 where id = $1`, s.placa)
	m.productos = []producto{
		{variante: s.placa, nombre: "Fenólico 18 mm", unidad: "placa", precio: 48400, costo: 25000, minimo: 60, objetivo: 160, cortable: true},
		{variante: s.tornillo, nombre: "Tornillo 6x40", unidad: "unidad", precio: 242, costo: 80, minimo: 1500, objetivo: 5000},
	}
	nuevo := func(slug, nombre, sku, etiqueta, unidad, rubro string, precio, costo, minimo, objetivo float64, cortable bool) {
		cat := s.id(t, `insert into categories (slug, name, description) values ($1, $2, '') on conflict (slug) do update set name = excluded.name returning id`, rubro, strings.ToUpper(rubro[:1])+rubro[1:])
		p := s.id(t, `insert into products (slug, name, category_id, description, unit, alicuota_iva) values ($1, $2, $3, '', $4, 21) returning id`, slug, nombre, cat, unidad)
		v := s.id(t, `insert into product_variants (product_id, sku, label) values ($1, $2, $3) returning id`, p, sku, etiqueta)
		if cortable {
			s.exec(t, `update product_variants set largo_mm = 2600, ancho_mm = 1830 where id = $1`, v)
		}
		s.exec(t, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, $3)`, s.general, v, precio)
		s.exec(t, `insert into inventory (variant_id, branch_id, qty) values ($1, $2, 0), ($1, $3, 0)`, v, s.central, s.aserradero)
		m.productos = append(m.productos, producto{variante: v, nombre: nombre + " " + etiqueta, unidad: unidad, precio: precio, costo: costo, minimo: minimo, objetivo: objetivo, cortable: cortable})
	}
	nuevo("mdf", "MDF", "MDF18", "18 mm", "placa", "placas", 36300, 18000, 40, 120, true)
	nuevo("melamina", "Melamina blanca", "MEL18", "18 mm", "placa", "placas", 43560, 22000, 40, 120, true)
	nuevo("tirante", "Tirante de pino", "TIR2X4", "2x4 3,05 m", "unidad", "maderas", 7865, 4000, 150, 400, false)
	nuevo("machimbre", "Machimbre de pino", "MACH12", "1/2 paquete", "unidad", "maderas", 58080, 30000, 20, 60, false)
	nuevo("cola", "Cola vinílica", "COLA1", "1 kg", "unidad", "herrajes", 5445, 2500, 60, 200, false)
	nuevo("bisagra", "Bisagra cazoleta", "BIS35", "35 mm", "unidad", "herrajes", 1452, 600, 200, 600, false)
	for _, p := range m.productos {
		m.fisico[[2]string{p.variante, s.central}] = 0
		m.fisico[[2]string{p.variante, s.aserradero}] = 0
	}

	// Los clientes: los tres de la semana y doce más.
	m.clientes = []cliente{
		{id: s.sur, nombre: "Constructora Sur", razon: "Constructora Sur S.A.", cuit: "30712345671", ri: true, cuenta: true},
		{id: s.obra, nombre: "Obra Norte", razon: "Obra Norte S.R.L.", cuit: "30698765433", ri: true, cuenta: true},
		{id: s.gomez, nombre: "Ana Gómez", cuenta: true},
	}
	for i, n := range []string{"Carpintería Delta", "Muebles Ríos", "Estudio Arq. Paz", "Techos del Oeste", "Amoblamientos Sol", "Decks Costa"} {
		cuit := cuitValido(30, 71000000+i*1117)
		id := s.id(t, `insert into customers (nombre, razon_social, cuit, condicion_iva, limite_credito) values ($1, $2, $3, 'responsable_inscripto', 3000000) returning id`,
			n, n+" S.R.L.", cuit)
		m.clientes = append(m.clientes, cliente{id: id, nombre: n, razon: n + " S.R.L.", cuit: cuit, ri: true, cuenta: true})
	}
	for _, n := range []string{"Jorge Benítez", "Lucía Fernández", "Raúl Ortega", "Marta Sosa", "Pablo Ibáñez", "Silvia Ruiz"} {
		id := s.id(t, `insert into customers (nombre, telefono, limite_credito) values ($1, '2235550000', 600000) returning id`, n)
		m.clientes = append(m.clientes, cliente{id: id, nombre: n, cuenta: true})
	}
	m.proveedores = []string{s.proveedor,
		s.id(t, `insert into suppliers (nombre, cuit, condicion_iva) values ('Aserradero Misiones', $1, 'responsable_inscripto') returning id`, cuitValido(30, 70888111)),
		s.id(t, `insert into suppliers (nombre, cuit, condicion_iva) values ('Herrajes Centro', $1, 'responsable_inscripto') returning id`, cuitValido(30, 70999222)),
	}
	// La maderera es agente de retención de IIBB.
	m.regimen = s.id(t, `insert into regimenes_retencion (codigo, nombre, impuesto, alicuota, alicuota_no_inscripto, minimo_no_imponible)
		values ('IIBB-BA', 'IIBB Buenos Aires', 'iibb', 1.75, 3.5, 50000) returning id`)
	// La tarifa del corte.
	s.exec(t, `insert into cutting_rates (material, precio_por_pasada, activo) values ('Placas', 0, false)`)
	return m
}

// cuitValido es un CUIT con su dígito verificador.
func cuitValido(prefijo, dni int) string {
	for ; ; dni++ {
		base := fmt.Sprintf("%02d%08d", prefijo, dni)
		pesos := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
		suma := 0
		for i, p := range pesos {
			suma += int(base[i]-'0') * p
		}
		dv := 11 - suma%11
		if dv == 11 {
			dv = 0
		}
		if dv == 10 {
			continue
		}
		return base + strconv.Itoa(dv)
	}
}

// a pone el reloj a esa hora del día.
func (m *tresMeses) a(t *testing.T, dia time.Time, h, min int) time.Time {
	t.Helper()
	c := time.Date(dia.Year(), dia.Month(), dia.Day(), h, min, m.r.IntN(50), 0, reportes.Argentina)
	m.reloj.fijar(t, c)
	return m.reloj.ahora()
}

func (m *tresMeses) entre(a, b int) int { return a + m.r.IntN(b-a+1) }

func (m *tresMeses) azar(p float64) bool { return m.r.Float64() < p }

func ultimoHabilDelMes(d time.Time) bool {
	for s := d.AddDate(0, 0, 1); s.Month() == d.Month(); s = s.AddDate(0, 0, 1) {
		if esHabil(s) {
			return false
		}
	}
	return true
}

func esHabil(d time.Time) bool {
	if d.Weekday() == time.Sunday {
		return false
	}
	switch d.Format("2006-01-02") {
	case "2026-10-12", "2026-11-23": // feriados
		return false
	}
	return true
}

// unDia es un día de la maderera.
func (m *tresMeses) unDia(t *testing.T, dia time.Time) {
	t.Helper()
	m.cantidades.dias++
	sabado := dia.Weekday() == time.Saturday
	// Lo de la madrugada: vencen los pedidos del sitio sin pagar y el worker
	// reintenta lo que quedó sin CAE.
	m.a(t, dia, 6, 0)
	// ARCA que quedó caído desde ayer vuelve a la madrugada.
	if m.arcaCaido {
		m.caer(false)
	}
	if v, err := m.ped.VencerSinPagar(m.ctx, pedidos.ConfigVencimiento{Horas: 48, HorasAlRetirar: 168}); err != nil {
		fallo(t, err)
	} else {
		m.cantidades.vencidos += len(v)
	}
	m.reintentarCAE(t)
	m.avisosDeMercadoPago(t, dia)

	if !esHabil(dia) {
		m.controlDelDia(t, dia)
		return
	}
	m.cantidades.habiles++
	// El contador cierra el mes anterior el tercer día hábil.
	if m.ultimoDiaHabil.Month() != dia.Month() && !m.ultimoDiaHabil.IsZero() {
		defer func() {}()
	}
	primero := time.Date(dia.Year(), dia.Month(), 1, 0, 0, 0, 0, reportes.Argentina)
	if mes := primero.AddDate(0, 0, -1).Format("2006-01"); dia.Day() >= 3 && !m.estaCerrado(mes) && mes >= "2026-08" {
		m.cerrarElMes(t, dia, mes)
	}
	m.ultimoDiaHabil = dia

	m.a(t, dia, 8, 0)
	m.compras(t, dia)
	m.a(t, dia, 8, 30)
	for _, suc := range []string{m.central, m.aserradero} {
		m.abrirCaja(t, suc)
	}
	m.a(t, dia, 8, 45)
	if dia.Weekday() == time.Monday || dia.Day() == 1 {
		m.trasladar(t, dia)
	}
	m.sincronizar(t, dia)

	// ARCA cae algún rato: uno de cada doce días, de 11 a 13; uno de cada
	// tres de esos, no vuelve hasta el día siguiente.
	caeHoy := m.azar(1.0 / 12)
	vuelveHoy := !m.azar(1.0 / 3)

	n := m.entre(20, 40)
	if sabado {
		n = m.entre(8, 15)
	}
	inicio, fin := 9*60, 18*60
	if sabado {
		fin = 13 * 60
	}
	for i := 0; i < n; i++ {
		minuto := inicio + (fin-inicio)*i/n
		m.a(t, dia, minuto/60, minuto%60)
		if caeHoy && minuto >= 11*60 && !m.arcaCaido && minuto < 13*60 {
			m.caer(true)
		}
		if caeHoy && vuelveHoy && minuto >= 13*60 && m.arcaCaido {
			m.caer(false)
			m.reintentarCAE(t)
		}
		m.unaVenta(t, dia)
		// Lo demás del día, repartido entre las ventas.
		switch i {
		case 2:
			m.cobranzas(t, dia)
		case 4:
			m.senasDelDia(t, dia)
		case 6:
			m.acopiosDelDia(t, dia)
		case 8:
			m.cortesDelDia(t, dia)
		case 10:
			m.delSitioYElBot(t, dia)
		case 12:
			m.devolucion(t, dia)
		case 14:
			m.stockDelDia(t, dia)
		case 16:
			m.gastos(t, dia)
		case n / 2:
			m.aLaCajaFuerte(t)
		}
	}
	// Uno de cada tantos días, la última venta del Aserradero se hace sin
	// conexión y sincroniza tarde.
	// El último día hábil del mes, siempre: llega con el mes ya cerrado.
	if m.azar(0.25) || ultimoHabilDelMes(dia) {
		m.a(t, dia, fin/60, 20)
		m.ventaSinConexion(t, dia)
	}
	m.a(t, dia, fin/60, 40)
	m.cheques(t, dia)
	if !sabado {
		m.pagarAProveedores(t, dia)
	}
	if dia.Weekday() == time.Friday {
		m.depositar(t)
	}
	if dia.Weekday() == time.Monday {
		m.liquidarTarjetas(t, dia)
	}
	m.a(t, dia, fin/60+1, 0)
	for _, suc := range []string{m.central, m.aserradero} {
		m.cerrarCaja(t, suc)
	}
	if caeHoy && m.arcaCaido && vuelveHoy {
		m.caer(false)
	}
	// Lo que sincroniza esa misma noche, con la caja ya cerrada.
	m.a(t, dia, fin/60+2, 0)
	m.sincronizar(t, dia)
	m.a(t, dia, 21, 0)
	m.controlDelDia(t, dia)
}

func (m *tresMeses) caer(si bool) {
	m.sim.Caer(si)
	m.arcaCaido = si
}

func (m *tresMeses) reintentarCAE(t *testing.T) {
	t.Helper()
	if m.arcaCaido {
		return
	}
	antes := m.num(t, `select count(*)::float8 from invoices where cae is null and estado in ('emitida', 'rechazada')`)
	if antes == 0 {
		return
	}
	// El worker vuelve a pasar mientras autorice algo (de a 15 por vuelta).
	var r facturacion.Reintento
	for {
		var err error
		r, err = m.fac.ReintentarPendientes(m.ctx)
		if err != nil {
			fallo(t, err)
		}
		m.cantidades.recuperados += r.Autorizados
		if r.Autorizados == 0 || r.Pendientes == 0 || r.SinConexion {
			break
		}
	}
	if r.Pendientes > 0 || r.SinConexion {
		// Por qué: el primero de la serie trabada, autorizado a mano.
		var id, etiqueta string
		_ = m.pool.QueryRow(m.ctx, `select id::text, tipo::text || ' ' || punto_venta || '-' || numero || ' del ' || to_char(fecha_emision at time zone 'America/Argentina/Buenos_Aires', 'DD/MM HH24:MI')
			from invoices where cae is null and estado = 'emitida' order by punto_venta, tipo, numero limit 1`).Scan(&id, &etiqueta)
		_, err := m.fac.Autorizar(m.ctx, id)
		t.Errorf("%s: el reintento dejó %d sin CAE (sin conexión: %v); %s: %s", m.hora(), r.Pendientes, r.SinConexion, etiqueta, detalle(err))
	}
}

func (m *tresMeses) estaCerrado(mes string) bool {
	for _, c := range m.cerrados {
		if c == mes {
			return true
		}
	}
	return false
}

// ---- La caja

func (m *tresMeses) abrirCaja(t *testing.T, suc string) {
	t.Helper()
	fondo, ok := m.cajon[suc]
	if !ok {
		fondo = 20000
		if suc == m.aserradero {
			fondo = 10000
		}
	}
	quien := m.vendedores[suc][0]
	if _, err := m.mos.AbrirCaja(m.ctx, quien, suc, fondo, "", "", false); err != nil {
		t.Fatalf("abrir la caja de %s: %v", m.nombreSucursal(suc), err)
	}
	m.turno[suc] = m.id(t, `select id::text from cash_sessions where branch_id = $1 and estado = 'abierta'`, suc)
	m.cajon[suc] = fondo
	m.cantidades.turnos++
}

func (m *tresMeses) nombreSucursal(suc string) string {
	if suc == m.central {
		return "Casa Central"
	}
	return "Aserradero"
}

// aLaCajaFuerte saca del cajón lo que pasa del fondo.
func (m *tresMeses) aLaCajaFuerte(t *testing.T, sucursales ...string) {
	t.Helper()
	if len(sucursales) == 0 {
		sucursales = []string{m.central, m.aserradero}
	}
	for _, suc := range sucursales {
		esp := m.esperadoDelTurno(t, m.turno[suc])
		fondo := 20000.0
		if suc == m.aserradero {
			fondo = 10000
		}
		if sobra := r2(float64(int((esp-fondo)/1000)) * 1000); sobra > 0 {
			if _, err := m.mos.MovimientoDeCaja(m.ctx, m.vendedores[suc][0], m.turno[suc], "retiro", sobra, "A la caja fuerte", ptr("caja_fuerte"), nil); err != nil {
				fallo(t, err)
			}
			m.cantidades.retirosFuerte++
		}
	}
}

func (m *tresMeses) cerrarCaja(t *testing.T, suc string) {
	t.Helper()
	m.aLaCajaFuerte(t, suc)
	turno := m.turno[suc]
	esp := m.esperadoDelTurno(t, turno)
	contado := r2(esp + m.sinSincronizar[suc])
	notas := ""
	if m.sinSincronizar[suc] > 0 {
		notas = "Una venta sin señal todavía no llegó"
	}
	delete(m.sinSincronizar, suc)
	if m.azar(0.12) {
		d := float64(m.entre(1, 20)) * 100
		if m.azar(0.7) {
			d = -d
		}
		contado = r2(contado + d)
		notas = strings.TrimSpace(notas + " No cierra por " + strconv.FormatFloat(d, 'f', 0, 64))
		m.diferencia = r2(m.diferencia + d)
		m.cantidades.turnosConDiferencia++
	}
	if _, err := m.mos.CerrarCaja(m.ctx, m.vendedores[suc][0], turno, contado, notas, &esp); err != nil {
		t.Fatalf("cerrar la caja de %s: %v", m.nombreSucursal(suc), err)
	}
	m.cajon[suc] = contado
	delete(m.turno, suc)
}

// ---- Las ventas del mostrador

func (m *tresMeses) elegirCliente(soloRI bool, conCuenta bool) cliente {
	for {
		c := m.clientes[m.r.IntN(len(m.clientes))]
		if soloRI && !c.ri {
			continue
		}
		if conCuenta && !c.cuenta {
			continue
		}
		return c
	}
}

// lineas son de uno a cuatro renglones que el stock de la sucursal aguanta.
func (m *tresMeses) lineas(t *testing.T, suc string, max int) []ventas.LineaDeVenta {
	t.Helper()
	var out []ventas.LineaDeVenta
	usados := map[string]bool{}
	for k := m.entre(1, max); k > 0; k-- {
		p := m.productos[m.r.IntN(len(m.productos))]
		if usados[p.variante] {
			continue
		}
		cant := float64(m.entre(1, 6))
		switch p.unidad {
		case "unidad":
			if p.precio < 1000 {
				cant = float64(m.entre(10, 200))
			} else {
				cant = float64(m.entre(1, 20))
			}
		}
		if disp := m.disponible(t, p.variante, suc); disp < cant {
			cant = float64(int(disp / 2))
		}
		if cant <= 0 {
			continue
		}
		usados[p.variante] = true
		v := p.variante
		out = append(out, ventas.LineaDeVenta{VariantID: &v, Descripcion: p.nombre, Unidad: p.unidad, Cantidad: cant, PrecioUnitario: p.precio})
	}
	return out
}

func (m *tresMeses) disponible(t *testing.T, variante, suc string) float64 {
	// Menos lo vendido sin señal que todavía no llegó: el vendedor sabe que
	// ya no está.
	return m.num(t, `select (i.qty - coalesce(i.reservado, 0))::float8
		from inventory i where i.variant_id = $1 and i.branch_id = $2`, variante, suc) - m.sinLlegar[[2]string{variante, suc}]
}

func (m *tresMeses) unaVenta(t *testing.T, dia time.Time) {
	t.Helper()
	suc := m.central
	if m.azar(0.3) {
		suc = m.aserradero
	}
	quien := m.vendedores[suc][m.r.IntN(len(m.vendedores[suc]))]
	ls := m.lineas(t, suc, 4)
	if len(ls) == 0 {
		return
	}
	total := ventas.TotalDeLaVenta(ls)
	v := mostrador.VentaPedida{BranchID: suc, Lineas: ls}
	var c *cliente
	conCliente := func(soloRI bool) {
		x := m.elegirCliente(soloRI, false)
		c = &x
		v.CustomerID = &x.id
		v.ContactoNombre = x.nombre
	}
	tirada := m.r.Float64()
	switch {
	case tirada < 0.30:
		v.MedioPago = ventas.Efectivo
		if m.azar(0.6) {
			v.Comprobante = "fiscal"
		}
	case tirada < 0.42:
		v.MedioPago = ventas.Debito
		v.Comprobante = "fiscal"
	case tirada < 0.52:
		v.MedioPago = ventas.Credito
		v.Comprobante = "fiscal"
		cuotas := []float64{1, 3, 6}[m.r.IntN(3)]
		v.Pagos = []ventas.PagoDeVenta{{Medio: ventas.Credito, Importe: total, Cuotas: &cuotas, Tarjeta: ptr("visa")}}
	case tirada < 0.62:
		v.MedioPago = ventas.Transferencia
		if m.azar(0.6) {
			v.Comprobante = "fiscal"
			if m.azar(0.5) {
				conCliente(true)
			}
		}
	case tirada < 0.67:
		conCliente(true)
		v.MedioPago = ventas.Cheque
		v.Comprobante = "fiscal"
		m.numeroCheque++
		v.Pagos = []ventas.PagoDeVenta{{Medio: ventas.Cheque, Importe: total, Cheque: &ventas.ChequeDePago{Tipo: "fisico",
			Numero: fmt.Sprintf("%08d", 10000000+m.numeroCheque), Banco: []string{"Nación", "Provincia", "Galicia", "Santander"}[m.r.IntN(4)],
			FechaPago: dia.AddDate(0, 0, m.entre(0, 30)).Format("2006-01-02")}}}
		m.cantidades.cheques++
	case tirada < 0.75:
		v.MedioPago = ventas.Efectivo
		v.Comprobante = "fiscal"
		parte := r2(float64(int(total/2/1000)) * 1000)
		if parte <= 0 || parte >= total {
			parte = r2(total / 2)
		}
		v.Pagos = []ventas.PagoDeVenta{{Medio: ventas.Efectivo, Importe: parte}, {Medio: ventas.Debito, Importe: r2(total - parte)}}
	default:
		x := m.elegirCliente(false, true)
		c = &x
		v.CustomerID = &x.id
		v.ContactoNombre = x.nombre
		v.MedioPago = ventas.CuentaCorriente
		if x.ri {
			v.Comprobante = "fiscal"
		}
		// Sin crédito para tanto, paga por transferencia (pasar el límite
		// pide la contraseña de un administrador).
		saldo, err := m.mos.SaldoDeCuenta(m.ctx, x.id)
		if err != nil {
			fallo(t, err)
		}
		if limite := m.num(t, `select coalesce(limite_credito, 0)::float8 from customers where id = $1`, x.id); saldo+total > limite {
			v.MedioPago = ventas.Transferencia
		}
	}
	// Un acopio de vez en cuando: el cliente RI lo paga por transferencia y
	// se lo lleva en partes.
	if m.azar(0.03) {
		conCliente(true)
		v.MedioPago, v.Pagos, v.Comprobante, v.Acopio = ventas.Transferencia, nil, "fiscal", true
	}
	medio := v.MedioPago
	if len(v.Pagos) > 1 {
		medio = "partido"
	}
	hecha, ok := m.venderConCuidado(t, quien, v)
	if !ok {
		return
	}
	m.cantidades.ventas["total"]++
	m.cantidades.porMedio[medio]++
	if v.Acopio {
		m.cantidades.acopios++
		a := acopio{pedido: hecha.pedido, renglones: map[string]float64{}, sucursal: suc}
		filas, err := m.pool.Query(m.ctx, `select id::text, cantidad::float8 from order_items where order_id = $1`, hecha.pedido)
		if err != nil {
			fallo(t, err)
		}
		for filas.Next() {
			var id string
			var q float64
			_ = filas.Scan(&id, &q)
			a.renglones[id] = q
		}
		filas.Close()
		m.acopios = append(m.acopios, a)
	} else {
		for _, l := range ls {
			m.fisico[[2]string{*l.VariantID, suc}] -= l.Cantidad
		}
	}
	if v.Comprobante == "fiscal" {
		if c != nil && c.ri {
			m.cantidades.facturasA++
		} else {
			m.cantidades.facturasB++
			if hecha.factura != "" && (medio == ventas.Efectivo) {
				m.facturasB = append(m.facturasB, facturaHecha{invoice: hecha.factura, pedido: hecha.pedido, sucursal: suc, cuando: m.reloj.ahora()})
			}
		}
	} else {
		m.cantidades.sinFactura++
	}
}

// venderConCuidado es vender (semana_test.go), pero con ARCA caído la factura
// queda sin CAE en vez de cortar la prueba.
func (m *tresMeses) venderConCuidado(t *testing.T, quien *auth.Sesion, v mostrador.VentaPedida) (venta, bool) {
	t.Helper()
	v.Clave = clave()
	if v.ContactoNombre == "" {
		v.ContactoNombre = "Consumidor final"
	}
	r, err := m.mos.Cobrar(m.ctx, quien, v)
	if err != nil {
		fallo(t, err)
	}
	// La cuenta con deuda vencida o sin crédito pide la contraseña de un
	// administrador: el cliente paga por transferencia.
	if !r.Ok && r.Autorizacion != nil && v.MedioPago == ventas.CuentaCorriente {
		v.MedioPago, v.Clave = ventas.Transferencia, clave()
		if r, err = m.mos.Cobrar(m.ctx, quien, v); err != nil {
			fallo(t, err)
		}
	}
	if !r.Ok {
		t.Errorf("%s: la venta no se hizo: %s %+v", m.hora(), r.Error, v)
		return venta{}, false
	}
	out := venta{numero: r.Numero, pedido: r.OrderID, total: r.Total, lineas: r.Lineas}
	if v.Comprobante == "fiscal" {
		lineas := make([]facturacion.LineaDeVenta, len(r.Lineas))
		for i, l := range r.Lineas {
			lineas[i] = facturacion.LineaDeVenta{Descripcion: l.Descripcion, Unidad: l.Unidad, Cantidad: l.Cantidad, PrecioUnitario: l.PrecioUnitario}
		}
		f, err := m.fac.EmitirParaLaVenta(m.ctx, facturacion.PedidoDeComprobante{OrderID: r.OrderID, CustomerID: v.CustomerID,
			ReceptorNombre: v.ContactoNombre, Cuit: v.Cuit, Lineas: lineas, UsuarioID: quien.UserID})
		if err != nil || f.InvoiceID == nil {
			t.Errorf("%s: el comprobante de %s: %v %+v", m.hora(), r.Numero, err, f)
			return out, true
		}
		if !f.Autorizado {
			if !m.arcaCaido {
				t.Errorf("%s: el comprobante de %s quedó sin CAE con ARCA andando: %+v", m.hora(), r.Numero, f)
			}
			m.cantidades.sinCae++
		}
		out.factura = *f.InvoiceID
	}
	return out, true
}

// ventaSinConexion es la última venta del Aserradero hecha sin señal: la
// cola la sincroniza esa noche, al día siguiente, o (si es fin de mes)
// después de que el contador cerró el mes.
func (m *tresMeses) ventaSinConexion(t *testing.T, dia time.Time) {
	t.Helper()
	ls := m.lineas(t, m.aserradero, 2)
	if len(ls) == 0 {
		return
	}
	cuando := m.reloj.ahora()
	v := mostrador.VentaPedida{BranchID: m.aserradero, Lineas: ls, MedioPago: ventas.Efectivo, ContactoNombre: "Sin señal",
		CobradaAt: &cuando, NumeroProvisorio: ptr(fmt.Sprintf("A-%04d", m.cantidades.sinConexion+1))}
	sincroniza := cuando.Add(2 * time.Hour) // esa noche, con la caja cerrada
	switch {
	case ultimoHabilDelMes(dia):
		// Fin de mes: llega después del cierre del contador.
		sincroniza = time.Date(dia.Year(), dia.Month()+1, 6, 9, 0, 0, 0, reportes.Argentina)
	case m.azar(0.4):
		sincroniza = cuando.Add(15 * time.Hour) // a la mañana
	}
	// La plata está en el cajón: al cerrar, se cuenta (sobra hasta que la
	// venta llega).
	m.sinSincronizar[m.aserradero] = r2(m.sinSincronizar[m.aserradero] + ventas.TotalDeLaVenta(ls))
	m.sinConexion = append(m.sinConexion, sinConexion{venta: v, sincroniza: sincroniza})
	m.cantidades.sinConexion++
	for _, l := range ls {
		m.sinLlegar[[2]string{*l.VariantID, m.aserradero}] += l.Cantidad
	}
}

// sincronizar manda lo de la cola que ya tiene señal.
func (m *tresMeses) sincronizar(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []sinConexion
	for _, sc := range m.sinConexion {
		if sc.sincroniza.After(m.reloj.ahora()) {
			quedan = append(quedan, sc)
			continue
		}
		v := sc.venta
		v.Clave = clave()
		r, err := m.mos.Cobrar(m.ctx, m.beto, v)
		if err != nil || !r.Ok {
			t.Errorf("%s: la venta sin conexión %s: %v %+v", m.hora(), *v.NumeroProvisorio, err, r)
			continue
		}
		// El stock lo baja la venta cuando llega.
		for _, l := range v.Lineas {
			m.sinLlegar[[2]string{*l.VariantID, m.aserradero}] -= l.Cantidad
			m.fisico[[2]string{*l.VariantID, m.aserradero}] -= l.Cantidad
		}
		m.cantidades.ventas["total"]++
		m.cantidades.porMedio["efectivo (sin conexión)"]++
		m.cantidades.sinFactura++
		if sc.venta.CobradaAt.Format("2006-01") != m.reloj.ahora().Format("2006-01") {
			m.cantidades.sinConexionMesCerrado++
		} else if m.num(t, `select count(*)::float8 from cash_sessions where branch_id = $1 and estado = 'cerrada' and abierta_at <= $2 and cerrada_at >= $2`,
			m.aserradero, *sc.venta.CobradaAt) > 0 {
			m.cantidades.sinConexionTarde++
		}
		// Lo contado ya la tenía: el turno ya arqueado no cambia.
	}
	m.sinConexion = quedan
}
