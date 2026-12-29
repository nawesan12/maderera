package reportes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/cobros"
	"mjbj/internal/reglas"
)

// Lo que el cierre necesita de la historia entera, y cómo se calcula sin
// recorrerla cada vez (docs/volumen.md, «El cierre del contador»).
//
// Tres números miran todo lo asentado desde el principio: el mayor de
// Deudores por ventas (el aviso «Lo que deben los clientes no coincide con la contabilidad»), la
// Caja, el Banco y los Valores a depositar del archivo del estudio (el aviso
// de los fondos en negativo), y, con la regla «deposito_de_efectivo» en
// «lo_que_hay», la Caja de antes del período, de la que sale cada depósito.
// Se sumaban armando los asientos desde el año 2000 en cada vista: con un
// año de datos, 3,5 s de los 5 de los pendientes, y crecía con los años.
//
// Ahora se suman desde el último mes cerrado: lo acumulado hasta el fin de
// ese mes queda guardado (saldos_de_apertura, 01171) y después solo se arma
// lo que vino. Las sumas son las mismas, en el mismo orden y con los mismos
// float64 (plegar sigue la suma de SaldoDeCuenta donde la dejó, y los
// asientos de un mes van todos antes que los del siguiente en el diario), así
// que dan el mismo centavo: TestSaldosDeAperturaDanLoMismo lo compara contra
// la suma de toda la historia.
//
// **Por qué sirve: un mes cerrado no cambia** (01180, docs/volumen.md, «Un
// mes cerrado no cambia»). Lo que se carga a mano con fecha de un mes
// cerrado no entra (los triggers de la 00221 y la 01180: gastos, compras,
// pagos, la anulación de un recibo, la liquidación de la tarjeta, el
// movimiento manual de una cuenta). Lo que llega tarde y no se puede frenar
// —la venta sin conexión, el CAE recuperado de ARCA, el aviso de Mercado
// Pago, el movimiento de caja de un turno ya arqueado— va al primer mes
// abierto. Y cada hecho guarda su fecha de asiento cuando pasa, en vez de
// recalcularla de columnas que cambian después (invoices.fecha_asiento,
// payments.asentado_at y reintegrado_at, payment_refunds.asentado_at, y el
// cheque del mostrador fijado al cerrar el mes con su circuito, cuyo cambio
// posterior se ajusta en el mes abierto). TestUnMesCerradoNoCambia
// (internal/cuadre) recorre cada una de esas escrituras sobre un mes cerrado
// y compara, después de cada una, los asientos armados de nuevo con los
// congelados y esto contra sumar desde el principio.
//
// **Desde la 01290, lo guardado sale de lo congelado** (lo_cerrado.go): es
// la suma de los asientos congelados de cada mes cerrado (sumarCongelado),
// no de armarlos de nuevo. Antes la huella llevaba el sha del binario y las
// reglas: al desplegar un motor nuevo, lo de los meses cerrados se armaba
// de nuevo con él y dejaba de ser lo que se le mandó al estudio. Ahora la
// huella son solo los meses: solo se guarda hasta un mes cerrado, y solo si
// todos los meses desde el primero con movimientos también lo están; lleva
// cuándo se cerró cada uno (el mes reabierto y vuelto a cerrar es otra
// huella, y reabrirlo borra lo guardado de ese mes) y la regla de los
// depósitos, que decide si se sigue CajaLoQueHay. Lo que esta versión
// calcula distinto de lo congelado lo ve revisarCerrados (con la huella de
// antes: el binario, las reglas, los cierres y lo cargado después con fecha
// de antes, controlesDeLaHistoria) y entra como ajuste en el primer mes
// abierto (ajusteDeLoCerrado).
//
// Lo que no cubre: una escritura nueva que deje una fecha en un mes cerrado
// sin pasar por esto. Si aparece, TestUnMesCerradoNoCambia es donde se suma
// (y la revisión de lo cerrado la muestra como un mes que cerró distinto).

// acumulado son las sumas de la historia hasta un instante.
type acumulado struct {
	// Deudores es la suma de 1.1.03 del archivo del estudio en los asientos
	// que pueden tocarla (asientosDeDeudores), sin redondear.
	Deudores float64 `json:"deudores"`
	// Caja, Banco y Valores son las de 1.1.01, 1.1.02 y 1.1.04 del archivo
	// del estudio en todos los asientos (con la regla de los depósitos), sin
	// redondear.
	Caja    float64 `json:"caja"`
	Banco   float64 `json:"banco"`
	Valores float64 `json:"valores"`
	// CajaLoQueHay es el saldo con el que sigue depositosConLoQueHay (con la
	// regla en «lo_que_hay»; si no, cero).
	CajaLoQueHay float64 `json:"cajaLoQueHay"`
}

// inicioDeLaHistoria es desde dónde se suma sin nada guardado: el mismo
// principio que usaban los avisos del cierre.
var inicioDeLaHistoria = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// plegar sigue la suma de SaldoDeCuenta(DelCircuito(asientos, "blanco"),
// cuenta) desde acc, sin redondear: con acc en cero y redondeada, es
// SaldoDeCuenta.
func plegar(acc float64, asientos []Asiento, cuenta string) float64 {
	for _, a := range asientos {
		if a.circuito() != "blanco" {
			continue
		}
		for _, r := range a.Renglones {
			if r.Cuenta == cuenta {
				acc = float64(acc + float64(r.Debe-r.Haber))
			}
		}
	}
	return acc
}

// sumar agrega a `a` los asientos de desde..hasta (con el reparto ya hecho).
func (s *Servicio) sumar(ctx context.Context, a acumulado, desde, hasta time.Time, reparto cobros.ResultadoDelReparto, loQueHay bool) (acumulado, error) {
	todos, deDeudores, err := s.armarAsientos(ctx, desde, hasta, reparto, true)
	if err != nil {
		return a, err
	}
	if loQueHay {
		todos, a.CajaLoQueHay = depositosConLoQueHay(todos, a.CajaLoQueHay)
		OrdenarAsientos(todos)
	}
	a.Caja = plegar(a.Caja, todos, Cuentas.Caja)
	a.Banco = plegar(a.Banco, todos, Cuentas.Banco)
	a.Valores = plegar(a.Valores, todos, Cuentas.ValoresADepositar)
	a.Deudores = plegar(a.Deudores, deDeudores, Cuentas.Deudores)
	return a, nil
}

// historia es lo acumulado desde el principio hasta `hasta` (el corte de los
// días, como PeriodoDelCierre: los instantes van con instantes()), con el
// reparto ya hecho: lo guardado hasta el último mes cerrado que sirve, y lo
// que vino después armado de nuevo.
func (s *Servicio) historia(ctx context.Context, hasta time.Time, reparto cobros.ResultadoDelReparto) (acumulado, error) {
	return s.historiaCon(ctx, hasta, reparto, usarSaldosGuardados)
}

// historiaCon es historia con o sin lo guardado (usar).
func (s *Servicio) historiaCon(ctx context.Context, hasta time.Time, reparto cobros.ResultadoDelReparto, usar bool) (acumulado, error) {
	v, err := reglas.Valor(ctx, s.pool, reglas.DepositoDeEfectivo)
	if err != nil {
		return acumulado{}, err
	}
	loQueHay := v == "lo_que_hay"
	base, desde := acumulado{}, inicioDeLaHistoria
	g, ok := saldoGuardado{}, false
	if usar {
		if g, ok, err = s.guardado(ctx, hasta, loQueHay); err != nil {
			return acumulado{}, err
		}
	}
	if ok {
		base, desde = g.saldos, g.hasta.Add(time.Microsecond)
	}
	if desde.After(hasta) {
		return base, nil
	}
	return s.sumar(ctx, base, desde, hasta, reparto, loQueHay)
}

// SaldosDeLaHistoria son las sumas de la historia, para compararlas desde
// afuera del paquete (internal/cuadre).
type SaldosDeLaHistoria = acumulado

// RevisarElAtajo arma lo acumulado hasta el fin de `mes` (el corte de los
// días) de las dos formas: con lo guardado hasta el último mes cerrado que
// sirve (aunque el atajo esté apagado, y lo guarda si falta) y sumando desde
// el principio. Tienen que dar lo mismo, con los mismos bits: es la garantía
// del atajo (TestUnMesCerradoNoCambia).
func (s *Servicio) RevisarElAtajo(ctx context.Context, mes string) (conAtajo, desdeElPrincipio SaldosDeLaHistoria, err error) {
	ctx = conMemoDeRevisiones(ctx)
	hasta := PeriodoDelCierre(mes, s.ahora()).Hasta
	_, ihasta := instantes(hasta, hasta)
	reparto, err := s.repartoHasta(ctx, ihasta)
	if err != nil {
		return
	}
	if conAtajo, err = s.historiaCon(ctx, hasta, reparto, true); err != nil {
		return
	}
	desdeElPrincipio, err = s.historiaCon(ctx, hasta, reparto, false)
	return
}

// saldoGuardado es lo acumulado hasta el fin de un mes cerrado.
type saldoGuardado struct {
	mes    string
	hasta  time.Time
	saldos acumulado
}

// usarSaldosGuardados prende el atajo. Se apagó el 23/12/2026 porque un mes
// cerrado todavía recibía escrituras que la huella no veía (la venta sin
// conexión que sincroniza después del cierre, el CAE recuperado con la fecha
// de ARCA, la nota de crédito que recibe el CAE más tarde, el reintegro
// fechado con updated_at). Desde la 01180 un mes cerrado no cambia, y
// TestUnMesCerradoNoCambia lo garantiza: prendido.
var usarSaldosGuardados = true

// guardado es lo acumulado hasta el último mes cerrado que termina antes de
// `hasta` y sirve (ver arriba). Si no está guardado, o cambió su huella, lo
// suma de lo congelado desde el anterior que sirva (o desde el principio) y
// lo guarda. Sin ningún mes que sirva, ok es falso y se suma desde el
// principio.
func (s *Servicio) guardado(ctx context.Context, hasta time.Time, loQueHay bool) (saldoGuardado, bool, error) {
	cadena, err := s.mesesQueSirven(ctx, hasta)
	if err != nil || len(cadena) == 0 {
		return saldoGuardado{}, false, err
	}
	// Sale de lo congelado, que no cambia con el binario ni con las reglas:
	// la huella son solo los cierres (un mes reabierto y vuelto a cerrar es
	// otro congelado) y la regla de los depósitos, que decide si se sigue
	// CajaLoQueHay.
	huella := func(i int) string {
		h := sha256.New()
		fmt.Fprintf(h, "congelados 1\nlo_que_hay %v\n", loQueHay)
		for _, m := range cadena[:i+1] {
			fmt.Fprintf(h, "cerrado %s %s\n", m.mes, m.cerrado.UTC().Format(time.RFC3339Nano))
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	meses := make([]string, len(cadena))
	for i, m := range cadena {
		meses[i] = m.mes
	}
	guardados := map[string][2]string{}
	rs, err := s.pool.Query(ctx, `SELECT mes, huella, saldos::text FROM saldos_de_apertura WHERE mes = ANY($1)`, meses)
	if err != nil {
		return saldoGuardado{}, false, err
	}
	for rs.Next() {
		var mes, h, j string
		if err := rs.Scan(&mes, &h, &j); err != nil {
			rs.Close()
			return saldoGuardado{}, false, err
		}
		guardados[mes] = [2]string{h, j}
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return saldoGuardado{}, false, err
	}

	ultimo := len(cadena) - 1
	// Desde el último guardado que sigue valiendo (de atrás para adelante).
	base, desde := acumulado{}, 0
	for i := ultimo; i >= 0; i-- {
		g, hay := guardados[cadena[i].mes]
		if !hay || g[0] != huella(i) {
			continue
		}
		var a acumulado
		if err := json.Unmarshal([]byte(g[1]), &a); err != nil {
			continue
		}
		if i == ultimo {
			return saldoGuardado{mes: cadena[i].mes, hasta: cadena[i].hasta, saldos: a}, true, nil
		}
		base, desde = a, i+1
		break
	}
	for i := desde; i <= ultimo; i++ {
		if base, err = s.sumarCongelado(ctx, base, cadena[i].mes, loQueHay); err != nil {
			return saldoGuardado{}, false, err
		}
	}
	if j, err := json.Marshal(base); err == nil {
		// Es un atajo: si no se puede guardar (el mes se reabrió mientras
		// tanto), la cuenta igual está hecha.
		if _, err := s.pool.Exec(ctx, `INSERT INTO saldos_de_apertura (mes, huella, saldos) VALUES ($1, $2, $3::json)
			ON CONFLICT (mes) DO UPDATE SET huella = excluded.huella, saldos = excluded.saldos, created_at = now()`,
			cadena[ultimo].mes, huella(ultimo), string(j)); err != nil {
			s.log.WarnContext(ctx, "no se guardaron los saldos de apertura", "mes", cadena[ultimo].mes, "error", err)
		}
	}
	return saldoGuardado{mes: cadena[ultimo].mes, hasta: cadena[ultimo].hasta, saldos: base}, true, nil
}

// sumarCongelado agrega a `a` los asientos congelados del mes cerrado
// (AsientosDelMes, que congela el de antes de la 00471 que no los tenía),
// como los suma sumar: en el orden del diario, con los mismos float64, y la
// Caja de los depósitos redondeada asiento por asiento como
// depositosConLoQueHay. Sin cambios en el motor da los mismos bits que
// armarlos de nuevo (TestSaldosDeAperturaDanLoMismo).
func (s *Servicio) sumarCongelado(ctx context.Context, a acumulado, mes string, loQueHay bool) (acumulado, error) {
	v, _, err := s.AsientosDelMes(ctx, PeriodoDelCierre(mes, s.ahora()))
	if err != nil {
		return a, err
	}
	a.Caja = plegar(a.Caja, v, Cuentas.Caja)
	a.Banco = plegar(a.Banco, v, Cuentas.Banco)
	a.Valores = plegar(a.Valores, v, Cuentas.ValoresADepositar)
	a.Deudores = plegar(a.Deudores, v, Cuentas.Deudores)
	if loQueHay {
		for _, x := range v {
			if x.circuito() == "blanco" {
				a.CajaLoQueHay = redondear(a.CajaLoQueHay + SaldoDeCuenta([]Asiento{x}, Cuentas.Caja))
			}
		}
	}
	return a, nil
}

// mesCerrado es un mes de la cadena: cuándo se cerró y dónde termina (el
// corte de los días, PeriodoDelCierre).
type mesCerrado struct {
	mes     string
	cerrado time.Time
	hasta   time.Time
}

// mesesQueSirven son los meses cerrados desde el primero con movimientos,
// seguidos y sin ninguno abierto en el medio, que terminan antes de `hasta`.
// Con un mes abierto antes, nada sirve: lo de ese mes todavía puede cambiar.
func (s *Servicio) mesesQueSirven(ctx context.Context, hasta time.Time) ([]mesCerrado, error) {
	primero, err := s.primerMesConMovimientos(ctx)
	if err != nil || primero == "" {
		return nil, err
	}
	cerrados := map[string]time.Time{}
	rs, err := s.pool.Query(ctx, `SELECT mes, cerrado_at FROM meses_cerrados WHERE mes >= $1`, primero)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var mes string
		var at time.Time
		if err := rs.Scan(&mes, &at); err != nil {
			rs.Close()
			return nil, err
		}
		cerrados[mes] = at
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	var out []mesCerrado
	for mes := primero; ; {
		at, ok := cerrados[mes]
		if !ok {
			break
		}
		p := PeriodoDelCierre(mes, s.ahora())
		if p.Hasta.After(hasta) {
			break
		}
		out = append(out, mesCerrado{mes: mes, cerrado: at, hasta: p.Hasta})
		mes = time.Date(p.Anio, time.Month(p.Mes)+1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	}
	return out, nil
}

// primerMesConMovimientos es el mes del primer hecho que puede dejar un
// asiento: el de cada fecha que miran los asientos del cierre (los
// instantes en el mes argentino, los días en el UTC, como el candado del mes
// cerrado). Si alguien carga algo con fecha anterior a todo, ese mes está
// abierto y lo guardado deja de servir hasta que se cierre.
func (s *Servicio) primerMesConMovimientos(ctx context.Context) (string, error) {
	var mes *string
	err := s.pool.QueryRow(ctx, `SELECT min(m) FROM (
		SELECT mes_de_instante(min(fecha_emision)) FROM invoices
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM invoices
		UNION ALL SELECT mes_de_instante(min(fecha)) FROM invoice_payments
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM receipts
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM payments
		UNION ALL SELECT mes_de_instante(min(acreditado_at)) FROM payments
		UNION ALL SELECT mes_de_instante(min(conciliado_at)) FROM payments
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM payment_refunds
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM receipt_refunds
		UNION ALL SELECT mes_de_instante(min(fecha)) FROM supplier_payments
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM supplier_movements
		UNION ALL SELECT mes_de_instante(min(at)) FROM cheque_estados
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM cheques
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM cash_movements
		UNION ALL SELECT mes_de_instante(min(abierta_at)) FROM cash_sessions
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM caja_fuerte_movimientos
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM orders
		UNION ALL SELECT mes_de_instante(min(vendido_at)) FROM orders
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM devoluciones
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM inventory_movements
		UNION ALL SELECT mes_de_instante(min(created_at)) FROM account_movements
		UNION ALL SELECT mes_de_instante(min(fecha)) FROM liquidaciones_tarjeta
		UNION ALL SELECT mes_de_dia(min(fecha)) FROM expenses
		UNION ALL SELECT mes_de_dia(min(fecha_emision)) FROM purchase_invoices
	) x(m)`).Scan(&mes)
	if err != nil || mes == nil {
		return "", err
	}
	return *mes, nil
}

// controlesDeLaHistoriaHasta son, para cada corte de `hastas`, lo que se
// cargó después del corte con fecha de antes y que ningún trigger del mes
// cerrado frena (ver arriba). Cualquier fila nueva así cambia la huella.
// Cada corte es el de los días: los instantes cortan en el mes argentino.
// Una sola consulta para toda la cadena (antes, una por mes).
func (s *Servicio) controlesDeLaHistoriaHasta(ctx context.Context, hastas []time.Time) ([]string, error) {
	instantesHasta := make([]time.Time, len(hastas))
	for i, h := range hastas {
		_, instantesHasta[i] = instantes(inicioDeLaHistoria, h)
	}
	rs, err := s.pool.Query(ctx, `SELECT
		(SELECT count(*) || ':' || coalesce(sum(bruto), 0) || ':' || coalesce(sum(comision), 0) || ':' || count(anulada_at)
		   FROM liquidaciones_tarjeta WHERE fecha <= x.h OR anulada_at <= x.h),
		(SELECT count(*)::text FROM payments WHERE created_at > x.h AND (acreditado_at <= x.h OR conciliado_at <= x.h)),
		(SELECT count(*)::text FROM invoice_payments WHERE created_at > x.h AND fecha <= x.h),
		(SELECT count(*)::text FROM invoices WHERE created_at > x.h AND fecha_emision <= x.h)
		FROM unnest($1::timestamptz[]) WITH ORDINALITY AS x(h, i) ORDER BY x.i`, instantesHasta)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(hastas))
	var liquidaciones, pagos, cobros, facturas string
	if _, err := pgx.ForEachRow(rs, []any{&liquidaciones, &pagos, &cobros, &facturas}, func() error {
		out = append(out, strings.Join([]string{liquidaciones, pagos, cobros, facturas}, "|"))
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// huellaDelBinario es el sha256 del ejecutable: otro binario puede armar los
// asientos de otra forma, y lo guardado por el anterior no le sirve. Sin
// poder leerlo, no se guarda ni se usa nada guardado.
var huellaDelBinario = sync.OnceValue(func() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
})
