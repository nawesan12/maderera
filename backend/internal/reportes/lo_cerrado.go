package reportes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/reglas"
)

// **Lo de un mes cerrado sale de lo que se congeló al cerrarlo** (01290,
// docs/cuadre-de-los-numeros.md, «Un mes cerrado no cambia, aunque cambie
// el sistema»).
//
// El 29/12/2026 cambió cómo se reparte un cobro del mismo instante que su
// factura, y un mes ya cerrado se armaba distinto en silencio: sus asientos
// seguían congelados (asientos_congelados), pero lo acumulado de los meses
// cerrados se armaba de nuevo con el motor nuevo (la huella llevaba el sha
// del binario) y los deudores del paquete también. El estudio terminaba con
// la misma aplicación de anticipo en octubre (congelada) y en noviembre
// (recalculada). Ahora:
//
//   - **Lo acumulado** hasta el último mes cerrado suma sus asientos
//     congelados (saldos.go, sumarCongelado): el mes abierto empieza desde
//     el saldo con que cerró el anterior.
//   - **El paquete** de un mes cerrado (paquetes_congelados) son las
//     planillas tal como salieron al cerrarlo: los deudores, sus anticipos
//     sin aplicar, todo.
//   - **La revisión** (revisarCerrados): cada mes cerrado se arma de nuevo
//     con esta versión y se compara, cuenta por cuenta, con lo congelado.
//     Si difiere, el cierre lo avisa (avisosDeLoCerrado) y no frena nada.
//   - **El ajuste** (ajusteDeLoCerrado): la diferencia entre lo que esta
//     versión calcula para los meses cerrados y lo que se congeló entra
//     como un asiento en el primer mes abierto. Así ese mes termina donde
//     terminaría recalculando todo, y la historia que tiene el estudio no se
//     reescribe. Al cerrarlo, el ajuste queda congelado con él, y el mes
//     siguiente ya no lo repite: lo congelado lo incluye.
//
// Lo recalculado sigue valiendo solo para el mes abierto.

// revisionDelMes es, cuenta por cuenta («blanco|1.1.03»), el movimiento de
// un mes cerrado armado de nuevo, el congelado sin el ajuste de lo cerrado,
// y ese ajuste solo.
type revisionDelMes struct {
	mes                              string
	Recalculado, Congelado, Ajustado map[string]float64
}

// porCuenta suma debe menos haber de cada cuenta, por circuito.
func porCuenta(out map[string]float64, a Asiento) {
	for _, r := range a.Renglones {
		k := a.circuito() + "|" + r.Cuenta
		out[k] = float64(out[k] + float64(r.Debe-r.Haber))
	}
}

func redondearCuentas(m map[string]float64) map[string]float64 {
	for k, v := range m {
		if v = redondear(v); math.Abs(v) < toleranciaAsiento {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	return m
}

// diferencia es a menos b, cuenta por cuenta, sin las que dan cero.
func diferenciaDeCuentas(a, b map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for k, v := range a {
		out[k] = float64(out[k] + v)
	}
	for k, v := range b {
		out[k] = float64(out[k] - v)
	}
	return redondearCuentas(out)
}

// ajustesQueMuevenAsientos son las reglas (claves de site_settings) que
// cambian cómo se arman los asientos o el reparto: las que leen
// internal/reportes, internal/cobros y los fragmentos de SQL que usan. La
// huella de la revisión mira solo estas: antes miraba site_settings entera, y
// cualquier texto del sitio o el interruptor de la tienda la invalidaban
// (revisión del 29/12/2026). Una regla nueva que mueva asientos va acá.
var ajustesQueMuevenAsientos = []string{
	reglas.AsientoSinCAE, reglas.CobroAntesDeFacturar, reglas.DepositoDeEfectivo, reglas.DeudaSinComprobante,
	reglas.EndosoEsperaCAE, reglas.ExcedenteCuentaCorriente, reglas.RetencionEnElCobro, reglas.VentaReconocida,
}

// memoDeRevisiones guarda, durante un pedido, la revisión de cada cadena de
// meses cerrados: los pendientes la pedían unas tres veces (el ajuste de los
// asientos, el de lo acumulado y el aviso). Como el lote de eventos, vive en
// el contexto del pedido (conMemoDeRevisiones).
type memoDeRevisiones struct {
	mu sync.Mutex
	m  map[string][]revisionDelMes
}

type claveDeRevisiones struct{}

// conMemoDeRevisiones deja en el contexto un memo de la revisión de lo
// cerrado, si no hay uno ya: lo ponen los pedidos que la piden más de una
// vez (PendientesDelCierre, AsientosDelPeriodo, el paquete, el cierre).
func conMemoDeRevisiones(ctx context.Context) context.Context {
	if _, ok := ctx.Value(claveDeRevisiones{}).(*memoDeRevisiones); ok {
		return ctx
	}
	return context.WithValue(ctx, claveDeRevisiones{}, &memoDeRevisiones{m: map[string][]revisionDelMes{}})
}

// cadenaComoClave son los meses de la cadena con cuándo se cerró cada uno.
func cadenaComoClave(cadena []mesCerrado) string {
	var b strings.Builder
	for _, m := range cadena {
		fmt.Fprintf(&b, "%s@%s;", m.mes, m.cerrado.UTC().Format(time.RFC3339Nano))
	}
	return b.String()
}

// revisarCerrados arma de nuevo cada mes de la cadena (asientosRecalculados,
// sin el ajuste) y lo pone al lado de lo congelado. Armar un mes es lo caro:
// queda en revision_de_cerrados con la huella de lo que lo mueve (el
// binario, las reglas que mueven asientos, los cierres hasta ese mes y lo
// cargado después con fecha de antes, como la de los saldos antes de la
// 01290), y se arma de nuevo solo si cambió. Sin poder leer el binario, se
// arma cada vez.
//
// Una vez por pedido (memoDeRevisiones) y una vez por proceso a la vez: dos
// pedidos que llegan juntos con la misma huella (la página del cierre pide
// los pendientes y los asientos en paralelo) esperan el mismo cálculo
// (compartido).
func (s *Servicio) revisarCerrados(ctx context.Context, cadena []mesCerrado) ([]revisionDelMes, error) {
	if len(cadena) == 0 {
		return nil, nil
	}
	clave := cadenaComoClave(cadena)
	memo, _ := ctx.Value(claveDeRevisiones{}).(*memoDeRevisiones)
	if memo != nil {
		memo.mu.Lock()
		v, ok := memo.m[clave]
		memo.mu.Unlock()
		if ok {
			return v, nil
		}
	}
	huellas, err := s.huellasDeLaRevision(ctx, cadena)
	if err != nil {
		return nil, err
	}
	v, err := compartido(ctx, &s.revisiones, clave+strings.Join(huellas, ","), func(c context.Context) ([]revisionDelMes, error) {
		return s.revisarCerradosCon(c, cadena, huellas)
	})
	if err != nil {
		return nil, err
	}
	if memo != nil {
		memo.mu.Lock()
		memo.m[clave] = v
		memo.mu.Unlock()
	}
	return v, nil
}

// huellasDeLaRevision es la huella de cada mes de la cadena (vacías sin
// poder leer el binario): dos consultas para toda la cadena, en vez de una
// por mes.
func (s *Servicio) huellasDeLaRevision(ctx context.Context, cadena []mesCerrado) ([]string, error) {
	huellas := make([]string, len(cadena))
	binario := huellaDelBinario()
	if binario == "" {
		return huellas, nil
	}
	var ajustes string
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(string_agg(clave || '=' || valor, E'\n' ORDER BY clave), '') FROM site_settings WHERE clave = ANY($1)`,
		ajustesQueMuevenAsientos).Scan(&ajustes); err != nil {
		return nil, err
	}
	hastas := make([]time.Time, len(cadena))
	for i, m := range cadena {
		hastas[i] = m.hasta
	}
	controles, err := s.controlesDeLaHistoriaHasta(ctx, hastas)
	if err != nil {
		return nil, err
	}
	for i := range cadena {
		h := sha256.New()
		fmt.Fprintf(h, "revision 2\nbinario %s\n%s\n", binario, ajustes)
		for _, m := range cadena[:i+1] {
			fmt.Fprintf(h, "cerrado %s %s\n", m.mes, m.cerrado.UTC().Format(time.RFC3339Nano))
		}
		fmt.Fprintf(h, "controles %s\n", controles[i])
		huellas[i] = hex.EncodeToString(h.Sum(nil))
	}
	return huellas, nil
}

// revisarCerradosCon es revisarCerrados con las huellas ya hechas.
func (s *Servicio) revisarCerradosCon(ctx context.Context, cadena []mesCerrado, huellas []string) ([]revisionDelMes, error) {
	armados := 0
	if s.alRevisar != nil {
		defer func() { s.alRevisar(armados) }()
	}
	meses := make([]string, len(cadena))
	for i, m := range cadena {
		meses[i] = m.mes
	}
	type fila struct{ huella, recalculado, congelado, ajustado string }
	filas := map[string]fila{}
	rs, err := s.pool.Query(ctx, `SELECT mes, huella, recalculado::text, congelado::text, ajustado::text FROM revision_de_cerrados WHERE mes = ANY($1)`, meses)
	if err != nil {
		return nil, err
	}
	var mes string
	var f fila
	if _, err := pgx.ForEachRow(rs, []any{&mes, &f.huella, &f.recalculado, &f.congelado, &f.ajustado}, func() error {
		filas[mes] = f
		return nil
	}); err != nil {
		return nil, err
	}

	out := make([]revisionDelMes, 0, len(cadena))
	// La Caja recalculada al empezar cada mes: los depósitos con
	// «lo_que_hay» salen de ella (la cadena empieza en el primer mes con
	// movimientos).
	caja := 0.0
	for i, m := range cadena {
		if i > 0 {
			caja = float64(caja + out[i-1].Recalculado["blanco|"+Cuentas.Caja])
		}
		h := huellas[i]
		r := revisionDelMes{mes: m.mes}
		if g, ok := filas[m.mes]; ok && h != "" && g.huella == h &&
			json.Unmarshal([]byte(g.recalculado), &r.Recalculado) == nil &&
			json.Unmarshal([]byte(g.congelado), &r.Congelado) == nil &&
			json.Unmarshal([]byte(g.ajustado), &r.Ajustado) == nil {
			out = append(out, r)
			continue
		}
		p := PeriodoDelCierre(m.mes, s.ahora())
		_, ihasta := instantes(p.Hasta, p.Hasta)
		reparto, err := s.repartoHasta(ctx, ihasta)
		if err != nil {
			return nil, err
		}
		recalculados, err := s.asientosRecalculados(ctx, p.Desde, p.Hasta, reparto, caja)
		if err != nil {
			return nil, err
		}
		congelados, _, err := s.AsientosDelMes(ctx, p)
		if err != nil {
			return nil, err
		}
		r.Recalculado, r.Congelado, r.Ajustado = map[string]float64{}, map[string]float64{}, map[string]float64{}
		for _, a := range recalculados {
			porCuenta(r.Recalculado, a)
		}
		for _, a := range congelados {
			if a.ajuste {
				porCuenta(r.Ajustado, a)
			} else {
				porCuenta(r.Congelado, a)
			}
		}
		redondearCuentas(r.Recalculado)
		redondearCuentas(r.Congelado)
		redondearCuentas(r.Ajustado)
		armados++
		out = append(out, r)
		if h == "" {
			continue
		}
		jr, _ := json.Marshal(r.Recalculado)
		jc, _ := json.Marshal(r.Congelado)
		ja, _ := json.Marshal(r.Ajustado)
		// Un atajo: si no se guarda (el mes se reabrió mientras tanto), la
		// cuenta igual está hecha.
		if _, err := s.pool.Exec(ctx, `INSERT INTO revision_de_cerrados (mes, huella, recalculado, congelado, ajustado)
			VALUES ($1, $2, $3::json, $4::json, $5::json)
			ON CONFLICT (mes) DO UPDATE SET huella = excluded.huella, recalculado = excluded.recalculado,
			  congelado = excluded.congelado, ajustado = excluded.ajustado, created_at = now()`,
			m.mes, h, string(jr), string(jc), string(ja)); err != nil {
			s.log.WarnContext(ctx, "no se guardó la revisión del mes cerrado", "mes", m.mes, "error", err)
		}
	}
	return out, nil
}

// ajusteDeLoCerrado es el asiento (uno por circuito) que lleva al primer mes
// abierto lo que los meses cerrados dan distinto con esta versión: lo que
// suman armados de nuevo menos lo que suman congelados, ajustes de antes
// incluidos (así el que ya entró en un mes que después se cerró no se
// repite). Va el primer día de ese mes, antes que todo lo demás del día, si
// cae entre desde y hasta. Sin diferencias no hay asiento.
func (s *Servicio) ajusteDeLoCerrado(ctx context.Context, desde, hasta time.Time) ([]Asiento, error) {
	// El ajuste cae justo después del último mes de la cadena: si el mes de
	// antes del período no está cerrado, no hay nada que buscar.
	antes := desde.Add(-time.Microsecond).UTC()
	mesAntes := antes.Format("2006-01")
	var cerrado bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM meses_cerrados WHERE mes = $1)`, mesAntes).Scan(&cerrado); err != nil || !cerrado {
		return nil, err
	}
	p := PeriodoDelCierre(mesAntes, s.ahora())
	fecha := time.Date(p.Anio, time.Month(p.Mes)+1, 1, 0, 0, 0, 0, time.UTC)
	if fecha.Before(desde) || fecha.After(hasta) {
		return nil, nil
	}
	cadena, err := s.mesesQueSirven(ctx, antes)
	if err != nil || len(cadena) == 0 || cadena[len(cadena)-1].mes != mesAntes {
		return nil, err
	}
	revisiones, err := s.revisarCerrados(ctx, cadena)
	if err != nil {
		return nil, err
	}
	return ajustesDeLasRevisiones(revisiones, fecha), nil
}

// ajustesDeLasRevisiones es el asiento de ajusteDeLoCerrado (uno por
// circuito, en `fecha`) con las revisiones de la cadena ya hechas.
func ajustesDeLasRevisiones(revisiones []revisionDelMes, fecha time.Time) []Asiento {
	recalculado, congelado := map[string]float64{}, map[string]float64{}
	// Los meses que cerraron distinto, por circuito: el concepto del asiento
	// del estudio nombraba también los que solo diferían en el B.
	distintos := map[string][]string{}
	for _, r := range revisiones {
		for k, v := range r.Recalculado {
			recalculado[k] = float64(recalculado[k] + v)
		}
		for _, m := range []map[string]float64{r.Congelado, r.Ajustado} {
			for k, v := range m {
				congelado[k] = float64(congelado[k] + v)
			}
		}
		for _, c := range circuitosDeLaDiferencia(diferenciaDeCuentas(r.Recalculado, r.Congelado)) {
			distintos[c] = append(distintos[c], r.mes)
		}
	}
	dif := diferenciaDeCuentas(recalculado, congelado)
	if len(dif) == 0 {
		return nil
	}
	conceptoDe := func(meses []string) string {
		switch len(meses) {
		case 0:
			return "Ajuste de los meses cerrados: esta versión los calcula distinto"
		case 1:
			return "Ajuste de lo cerrado: " + listaDeMeses(meses) + " cerró distinto de cómo lo calcula esta versión"
		}
		return "Ajuste de lo cerrado: " + listaDeMeses(meses) + " cerraron distinto de cómo los calcula esta versión"
	}
	var out []Asiento
	for _, circuito := range []string{"blanco", CircuitoNegro} {
		var cuentas []string
		for k := range dif {
			if c, cuenta, _ := strings.Cut(k, "|"); c == circuito {
				cuentas = append(cuentas, cuenta)
			}
		}
		if len(cuentas) == 0 {
			continue
		}
		sort.Strings(cuentas)
		r := make([]RenglonDeAsiento, 0, len(cuentas))
		for _, c := range cuentas {
			if d := dif[circuito+"|"+c]; d > 0 {
				r = append(r, renglon(c, d, 0))
			} else {
				r = append(r, renglon(c, 0, -d))
			}
		}
		cuadrar(r)
		a := asiento(fecha, conceptoDe(distintos[circuito]), r)
		a.ajuste = true
		if circuito == CircuitoNegro {
			a.Circuito = CircuitoNegro
		}
		out = append(out, a)
	}
	return out
}

// circuitosDeLaDiferencia son los circuitos («blanco», CircuitoNegro) con
// alguna cuenta en `dif` («circuito|cuenta»).
func circuitosDeLaDiferencia(dif map[string]float64) []string {
	var out []string
	for _, c := range []string{"blanco", CircuitoNegro} {
		for k := range dif {
			if strings.HasPrefix(k, c+"|") {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// cuadrar deja el asiento en cero: cada cuenta se redondeó por su lado, y
// el centavo que sobra va al renglón más grande del lado que le falta.
func cuadrar(r []RenglonDeAsiento) {
	var debe, haber float64
	for _, x := range r {
		debe, haber = float64(debe+x.Debe), float64(haber+x.Haber)
	}
	falta := redondear(debe - haber)
	if math.Abs(falta) < toleranciaAsiento {
		return
	}
	mayor := -1
	for i, x := range r {
		lado := x.Haber
		if falta < 0 {
			lado = x.Debe
		}
		if lado > 0 && (mayor < 0 || lado > max(r[mayor].Debe, r[mayor].Haber)) {
			mayor = i
		}
	}
	if mayor < 0 {
		return
	}
	if falta > 0 {
		r[mayor].Haber = redondear(r[mayor].Haber + falta)
	} else {
		r[mayor].Debe = redondear(r[mayor].Debe - falta)
	}
}

var nombresDeMes = [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

// nombreDelMes es «octubre de 2026».
func nombreDelMes(clave string) string {
	p := PeriodoDelCierre(clave, time.Now())
	return nombresDeMes[p.Mes-1] + " de " + fmt.Sprint(p.Anio)
}

// listaDeMeses es «octubre de 2026», «octubre y noviembre de 2026», …
func listaDeMeses(claves []string) string {
	nombres := make([]string, len(claves))
	for i, c := range claves {
		nombres[i] = nombreDelMes(c)
	}
	if len(nombres) == 1 {
		return nombres[0]
	}
	return strings.Join(nombres[:len(nombres)-1], ", ") + " y " + nombres[len(nombres)-1]
}

// avisosDeLoCerrado son los avisos del cierre de los meses cerrados (hasta
// `hasta`) que esta versión arma distinto de como se congelaron: uno para el
// archivo del estudio y otro para el circuito B (solo la dueña), con la
// diferencia de cada cuenta en cada mes (lo recalculado menos lo cerrado).
// No frenan nada: lo congelado sigue siendo lo del estudio y la diferencia
// entra como ajuste en el primer mes abierto (ajusteDeLoCerrado).
//
// Cuenta como aviso mientras la diferencia no esté absorbida: hasta que el
// ajuste quede congelado en un mes cerrado. Después es una nota (Nota), que
// sigue a la vista y no cuenta: si no, todos los meses que venían decían
// «Cerrar con 1 aviso» por una diferencia ya asentada (revisión del
// 29/12/2026).
func (s *Servicio) avisosDeLoCerrado(ctx context.Context, hasta time.Time) ([]PendienteDelCierre, error) {
	cadena, err := s.mesesQueSirven(ctx, hasta)
	if err != nil || len(cadena) == 0 {
		return nil, err
	}
	revisiones, err := s.revisarCerrados(ctx, cadena)
	if err != nil {
		return nil, err
	}
	// Lo que queda sin absorber: lo recalculado de toda la cadena menos lo
	// congelado con sus ajustes, por circuito.
	recalculado, congelado := map[string]float64{}, map[string]float64{}
	for _, r := range revisiones {
		for k, v := range r.Recalculado {
			recalculado[k] = float64(recalculado[k] + v)
		}
		for _, m := range []map[string]float64{r.Congelado, r.Ajustado} {
			for k, v := range m {
				congelado[k] = float64(congelado[k] + v)
			}
		}
	}
	sinAbsorber := map[string]bool{}
	for _, c := range circuitosDeLaDiferencia(diferenciaDeCuentas(recalculado, congelado)) {
		sinAbsorber[c] = true
	}
	type aviso struct {
		meses []string
		casos []CasoDelCierre
	}
	porCircuito := map[string]*aviso{"blanco": {}, CircuitoNegro: {}}
	for _, r := range revisiones {
		dif := diferenciaDeCuentas(r.Recalculado, r.Congelado)
		claves := make([]string, 0, len(dif))
		for k := range dif {
			claves = append(claves, k)
		}
		sort.Strings(claves)
		visto := map[string]bool{}
		for _, k := range claves {
			circuito, cuenta, _ := strings.Cut(k, "|")
			a := porCircuito[circuito]
			if a == nil {
				continue
			}
			if !visto[circuito] {
				visto[circuito] = true
				a.meses = append(a.meses, r.mes)
			}
			x := dif[k]
			nombre := cuenta
			if n, ok := nombresDeCuenta[cuenta]; ok {
				nombre += " " + n
			}
			a.casos = append(a.casos, CasoDelCierre{Nombre: nombreDelMes(r.mes) + " · " + nombre, Importe: &x,
				Donde: "/admin/cierre?periodo=" + r.mes})
		}
	}
	// Dónde entra el ajuste, con el nombre del mes y del asiento: «el primer
	// mes abierto» no decía cuál ni qué buscar en el diario (la jornada del
	// contador, 29/12/2026). Si un mes cerrado después ya lo lleva
	// congelado, es ese («entró»); si no, el primero abierto («entra»).
	ultimo := PeriodoDelCierre(cadena[len(cadena)-1].mes, s.ahora())
	abierto := nombreDelMes(time.Date(ultimo.Anio, time.Month(ultimo.Mes)+1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01"))
	dondeEntra := func(circuito string, meses []string) string {
		desde := -1
		for i, r := range revisiones {
			if r.mes == meses[len(meses)-1] {
				desde = i
			}
		}
		for _, r := range revisiones[desde+1:] {
			for k := range r.Ajustado {
				if strings.HasPrefix(k, circuito+"|") {
					return "la diferencia entró en " + nombreDelMes(r.mes) + " como el asiento «Ajuste de lo cerrado» del día 1."
				}
			}
		}
		return "la diferencia entra en " + abierto + " como el asiento «Ajuste de lo cerrado» del día 1."
	}
	var out []PendienteDelCierre
	for _, circuito := range []string{"blanco", CircuitoNegro} {
		a := porCircuito[circuito]
		if len(a.meses) == 0 {
			continue
		}
		titulo := "El mes de " + listaDeMeses(a.meses) + " cerró distinto de cómo lo calcula esta versión: revisalo con el contador"
		if len(a.meses) > 1 {
			titulo = "Los meses de " + listaDeMeses(a.meses) + " cerraron distinto de cómo los calcula esta versión: revisalos con el contador"
		}
		clave := "mes-cerrado-distinto"
		detalle := "Lo que tiene el estudio no cambia. Cada importe es lo que esta versión da de más (o de menos, en negativo) en esa cuenta; " + dondeEntra(circuito, a.meses)
		if circuito == CircuitoNegro {
			clave = "mes-cerrado-distinto-b"
			titulo = "En el circuito B, " + strings.ToLower(titulo[:1]) + titulo[1:]
			detalle = "Lo cerrado no cambia. Cada importe es lo que esta versión da de más (o de menos, en negativo) en esa cuenta del circuito B; " + dondeEntra(circuito, a.meses)
		}
		if !sinAbsorber[circuito] {
			// Absorbida: es una nota, y dice en qué mes cerrado entró.
			enLaCuenta := "en esa cuenta"
			if circuito == CircuitoNegro {
				enLaCuenta = "en esa cuenta del circuito B"
			}
			detalle = "Ya está asentado: queda como nota y no hace falta hacer nada. Cada importe es lo que esta versión da de más (o de menos, en negativo) " + enLaCuenta + "; " + dondeEntra(circuito, a.meses)
		}
		p := pendiente(clave, titulo, detalle, len(a.casos), a.casos[0].Donde)
		p.Casos = a.casos
		p.Nota = !sinAbsorber[circuito]
		out = append(out, p)
	}
	return out, nil
}

// avisosDelReparto son las claves de los avisos del cierre que salen del
// reparto y de lo acumulado (pendientesDeLosCircuitos y
// pendientesDeAnticiposYBanco): en un mes cerrado se recalculaban con esta
// versión y contradecían lo congelado (Deudores del archivo contra un
// listado armado con otro motor, anticipos que en el paquete guardado no
// estaban). Se congelan con el paquete (paquetes_congelados.avisos, 01300).
var avisosDelReparto = map[string]bool{
	"deudores": true, "deudores-mayor": true, "fondos-negativos": true,
	"senas-del-mes": true, "cobros-sin-cae": true, "anticipos-sin-aplicar": true, "saldos-a-favor": true,
	"banco-b": true, "b-facturadas-despues": true, "recibos-partidos": true,
}

// soloLosDelReparto son los avisos de `v` que salen del reparto.
func soloLosDelReparto(v []PendienteDelCierre) []PendienteDelCierre {
	out := []PendienteDelCierre{}
	for _, p := range v {
		if avisosDelReparto[p.Clave] {
			out = append(out, p)
		}
	}
	return out
}

// conLoCerrado completa los avisos del cierre del mes desde..hasta con lo de
// los meses cerrados:
//
//   - **En un mes cerrado, los avisos del reparto son los congelados** al
//     cerrarlo (avisosDelReparto). Del mes cerrado antes de la 01300, que no
//     los tiene: si esta versión lo calcula distinto, se callan (el aviso
//     «cerró distinto» ya lo dice, y recalculados se pisaban con él); si lo
//     calcula igual, quedan los recalculados, que son los mismos.
//   - Los meses que cerraron distinto (avisosDeLoCerrado).
//   - En el mes abierto que lleva el ajuste de lo cerrado, si toca IVA o
//     resultado, un aviso aparte para consultarlo con el contador.
//   - En un mes cerrado sin paquete guardado, la nota de que se arma con la
//     versión actual.
func (s *Servicio) conLoCerrado(ctx context.Context, desde, hasta time.Time, out []PendienteDelCierre) ([]PendienteDelCierre, error) {
	mes := PeriodoDelCierre(desde.UTC().Format("2006-01"), s.ahora()).Clave
	estado, err := s.EstadoDelMes(ctx, mes)
	if err != nil {
		return nil, err
	}
	distintos, err := s.avisosDeLoCerrado(ctx, hasta)
	if err != nil {
		return nil, err
	}
	if estado.Cerrado {
		congelados, hay, err := s.avisosCongelados(ctx, mes)
		if err != nil {
			return nil, err
		}
		callar := hay
		if !hay {
			if callar, err = s.cerroDistinto(ctx, mes, hasta); err != nil {
				return nil, err
			}
		}
		if callar {
			quedan := out[:0:0]
			for _, p := range out {
				if !avisosDelReparto[p.Clave] {
					quedan = append(quedan, p)
				}
			}
			out = append(quedan, congelados...)
		}
		if _, guardado, err := s.paqueteCongelado(ctx, mes); err != nil {
			return nil, err
		} else if !guardado {
			p := pendiente("paquete-armado-hoy", "El paquete de este mes se arma con la versión actual",
				"El mes se cerró antes de que el sistema guardara el paquete al cerrar: cada vez que se baja se arma de nuevo y puede no coincidir con lo que tiene el estudio.",
				1, "/admin/cierre?periodo="+mes)
			p.Nota = true
			out = append(out, p)
		}
	} else {
		ajuste, err := s.avisosDelAjuste(ctx, desde, hasta)
		if err != nil {
			return nil, err
		}
		out = append(out, ajuste...)
	}
	return append(out, distintos...), nil
}

// cerroDistinto dice si esta versión arma el mes cerrado distinto de como se
// congeló.
func (s *Servicio) cerroDistinto(ctx context.Context, mes string, hasta time.Time) (bool, error) {
	cadena, err := s.mesesQueSirven(ctx, hasta)
	if err != nil || len(cadena) == 0 {
		return false, err
	}
	revisiones, err := s.revisarCerrados(ctx, cadena)
	if err != nil {
		return false, err
	}
	for _, r := range revisiones {
		if r.mes == mes {
			return len(diferenciaDeCuentas(r.Recalculado, r.Congelado)) > 0, nil
		}
	}
	return false, nil
}

// esDeIva son las cuentas del IVA: los débitos y créditos, y lo retenido o
// percibido de IVA.
func esDeIva(cuenta string) bool {
	switch cuenta {
	case Cuentas.IvaDebito, Cuentas.IvaCredito, Cuentas.RetSufridaIva, Cuentas.PercSufridaIva, Cuentas.RetADepositarIva:
		return true
	}
	return false
}

// esDeResultado son las cuentas de ingresos (4.) y egresos (5.).
func esDeResultado(cuenta string) bool {
	return strings.HasPrefix(cuenta, "4.") || strings.HasPrefix(cuenta, "5.")
}

// avisosDelAjuste es el aviso del mes abierto cuyo ajuste de lo cerrado toca
// IVA o resultado: con el ajuste, el diario del mes no cruza con el libro IVA
// ni con la Ganancia del mes. Qué hacer lo decide el contador (preguntas
// para el contador, docs/cuadre-de-los-numeros.md): el sistema no elige
// cuenta, avisa. Uno por circuito, como el de los meses que cerraron
// distinto; el del B lo ve solo la dueña.
func (s *Servicio) avisosDelAjuste(ctx context.Context, desde, hasta time.Time) ([]PendienteDelCierre, error) {
	ajustes, err := s.ajusteDeLoCerrado(ctx, desde, hasta)
	if err != nil {
		return nil, err
	}
	return avisosDeLosAjustes(ajustes, desde.UTC().Format("2006-01")), nil
}

// avisosDeLosAjustes son los avisos de avisosDelAjuste con los asientos del
// ajuste ya armados, en el mes `mes`.
func avisosDeLosAjustes(ajustes []Asiento, mes string) []PendienteDelCierre {
	var out []PendienteDelCierre
	for _, a := range ajustes {
		var casos []CasoDelCierre
		for _, r := range a.Renglones {
			if !esDeIva(r.Cuenta) && !esDeResultado(r.Cuenta) {
				continue
			}
			x := redondear(r.Debe - r.Haber)
			nombre := r.Cuenta
			if n, ok := nombresDeCuenta[r.Cuenta]; ok {
				nombre += " " + n
			}
			casos = append(casos, CasoDelCierre{Nombre: nombre, Importe: &x, Donde: "/admin/cierre?periodo=" + mes})
		}
		if len(casos) == 0 {
			continue
		}
		clave, titulo := "ajuste-iva-resultado", "El ajuste de lo cerrado toca IVA o resultado: consultalo con el contador antes de cerrar"
		detalle := "Con el ajuste, el diario de este mes no cruza con el libro IVA o con la Ganancia del mes. Cada importe es lo que el ajuste mueve en esa cuenta (debe menos haber)."
		if a.circuito() == CircuitoNegro {
			clave, titulo = "ajuste-iva-resultado-b", "En el circuito B, el ajuste de lo cerrado toca resultado: consultalo con el contador antes de cerrar"
		}
		p := pendiente(clave, titulo, detalle, len(casos), casos[0].Donde)
		p.Casos = casos
		out = append(out, p)
	}
	return out
}

// avisosCongelados son los avisos del reparto guardados al cerrar el mes;
// hay falso si el mes se cerró antes de la 01300 (o sin paquete guardado).
func (s *Servicio) avisosCongelados(ctx context.Context, mes string) ([]PendienteDelCierre, bool, error) {
	var b *string
	err := s.pool.QueryRow(ctx, `SELECT avisos::text FROM paquetes_congelados WHERE mes = $1`, mes).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && b == nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var v []PendienteDelCierre
	if err := json.Unmarshal([]byte(*b), &v); err != nil {
		return nil, false, err
	}
	return v, true, nil
}

// CalentarLoCerrado arma la revisión de lo cerrado hasta el mes en curso, en
// segundo plano al arrancar la API: con un binario nuevo la huella cambia, y
// el primero que abría el cierre esperaba que se armaran de nuevo todos los
// meses cerrados. Si falla, no pasa nada: se arma en el primer pedido.
func (s *Servicio) CalentarLoCerrado(ctx context.Context) {
	ctx, cancelar := context.WithTimeout(ctx, 5*time.Minute)
	defer cancelar()
	ahora := s.ahora()
	hasta := PeriodoDelCierre(ahora.In(Argentina).Format("2006-01"), ahora).Hasta
	if _, err := s.avisosDeLoCerrado(ctx, hasta); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "no se calentó la revisión de lo cerrado", "error", err)
	}
}

// avisoDeMesesAbiertos avisa de los meses anteriores al del cierre que
// siguen abiertos, desde el primero con movimientos (la jornada del
// contador, 29/12/2026). Lo congelado vale desde el primer mes con
// movimientos y sin huecos (mesesQueSirven): con agosto abierto, cerrar
// octubre congela sus asientos, pero lo acumulado se sigue armando de nuevo
// y lo que se cargue con fecha de agosto cambia los saldos de septiembre en
// adelante. Nada lo decía: el contador entra al mes anterior y lo cierra.
// No frena el cierre.
func (s *Servicio) avisoDeMesesAbiertos(ctx context.Context, desde time.Time) ([]PendienteDelCierre, error) {
	primero, err := s.primerMesConMovimientos(ctx)
	if err != nil || primero == "" {
		return nil, err
	}
	este := desde.UTC().Format("2006-01")
	if primero >= este {
		return nil, nil
	}
	cerrados := map[string]bool{}
	rs, err := s.pool.Query(ctx, `SELECT mes FROM meses_cerrados WHERE mes >= $1 AND mes < $2`, primero, este)
	if err != nil {
		return nil, err
	}
	var mes string
	if _, err := pgx.ForEachRow(rs, []any{&mes}, func() error {
		cerrados[mes] = true
		return nil
	}); err != nil {
		return nil, err
	}
	var abiertos []string
	m, err := time.Parse("2006-01", primero)
	if err != nil {
		return nil, err
	}
	for ; m.Format("2006-01") < este; m = m.AddDate(0, 1, 0) {
		if k := m.Format("2006-01"); !cerrados[k] {
			abiertos = append(abiertos, k)
		}
	}
	if len(abiertos) == 0 {
		return nil, nil
	}
	var titulo string
	switch {
	case len(abiertos) == 1:
		titulo = nombreDelMes(abiertos[0]) + " sigue abierto"
	case len(abiertos) <= 3:
		titulo = listaDeMeses(abiertos) + " siguen abiertos"
	default:
		titulo = fmt.Sprintf("%d meses de antes siguen abiertos, desde %s", len(abiertos), nombreDelMes(abiertos[0]))
	}
	titulo = strings.ToUpper(titulo[:1]) + titulo[1:]
	p := pendiente("meses-abiertos", titulo,
		"Cerralos en orden, del más viejo al más nuevo: mientras uno de antes siga abierto, lo que se cargue con su fecha cambia los saldos de los meses que vienen después.",
		len(abiertos), "/admin/cierre?periodo="+abiertos[0])
	for _, k := range abiertos {
		p.Casos = append(p.Casos, CasoDelCierre{Nombre: "Cerrar " + nombreDelMes(k), Donde: "/admin/cierre?periodo=" + k})
	}
	return []PendienteDelCierre{p}, nil
}

// archivoGuardado es un archivoDelPaquete en JSON.
type archivoGuardado struct {
	Nombre string `json:"nombre"`
	Hoja   string `json:"hoja"`
	Csv    string `json:"csv"`
}

// loQueSeCongela es lo que CerrarElMes guarda del mes que cierra, armado
// antes de escribir nada: los asientos, las planillas del paquete y los
// avisos del reparto, en el JSON de cada tabla.
type loQueSeCongela struct {
	asientos, archivos, avisos []byte
}

// armarLoQueSeCongela arma lo que se congela del mes `p` al cerrarlo en `at`
// (01290 y 01300): los asientos como están hoy, el paquete entero con lo
// cargado hasta `at` (los deudores con sus anticipos sin aplicar, las cuentas
// a pagar, todo) y los avisos del reparto del cierre (avisosDelReparto).
func (s *Servicio) armarLoQueSeCongela(ctx context.Context, p PeriodoMensual, at time.Time) (loQueSeCongela, error) {
	var out loQueSeCongela
	asientos, err := s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
	if err != nil {
		return out, err
	}
	if out.asientos, err = asientosParaGuardar(asientos); err != nil {
		return out, err
	}
	archivos, err := s.armarArchivosDelPaquete(ctx, p, s.ahora(), &cierreEnCurso{at: at, asientos: asientos})
	if err != nil {
		return out, err
	}
	guardados := make([]archivoGuardado, len(archivos))
	for i, a := range archivos {
		guardados[i] = archivoGuardado{a.nombre, a.hoja, a.csv}
	}
	if out.archivos, err = json.Marshal(guardados); err != nil {
		return out, err
	}
	avisos, err := s.pendientesDeLosCircuitos(ctx, p.Desde, p.Hasta)
	if err != nil {
		return out, err
	}
	out.avisos, err = json.Marshal(soloLosDelReparto(avisos))
	return out, err
}

// cerrar cierra el mes: los asientos quedan como están hoy (00471), el
// paquete entero también (01290) y los avisos del reparto (01300); reabrir
// los borra.
//
// Primero se arma todo, en memoria, y después se escriben las tres cosas en
// una sola transacción: eran tres escrituras sueltas, y si fallaba la del
// paquete (o se cortaba el pedido) el mes quedaba cerrado sin paquete, o sin
// asientos. La transacción no se corta con el pedido (context.WithoutCancel):
// la server action que se cancela a mitad de camino no deja nada a medias.
// Si el mes ya estaba cerrado, o lo cierra otro a la vez, queda lo suyo.
func (s *Servicio) cerrar(ctx context.Context, mes, usuario, nombre string) error {
	if m, err := s.EstadoDelMes(ctx, mes); err != nil || m.Cerrado {
		return err
	}
	ctx = conMemoDeRevisiones(ctx)
	// La hora del cierre, la de la base (como el default de cerrado_at): los
	// deudores del paquete llevan lo cargado hasta ahí.
	var at time.Time
	if err := s.pool.QueryRow(ctx, `SELECT now()`).Scan(&at); err != nil {
		return err
	}
	c, err := s.armarLoQueSeCongela(ctx, PeriodoDelCierre(mes, s.ahora()), at)
	if err != nil {
		return err
	}
	w := context.WithoutCancel(ctx)
	return pgx.BeginFunc(w, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(w, `INSERT INTO meses_cerrados (mes, cerrado_por, cerrado_por_nombre, cerrado_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (mes) DO NOTHING`, mes, usuario, nombre, at)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if _, err := tx.Exec(w, `INSERT INTO asientos_congelados (mes, asientos) VALUES ($1, $2) ON CONFLICT (mes) DO NOTHING`, mes, c.asientos); err != nil {
			return err
		}
		_, err = tx.Exec(w, `INSERT INTO paquetes_congelados (mes, archivos, avisos) VALUES ($1, $2::json, $3::json) ON CONFLICT (mes) DO NOTHING`,
			mes, string(c.archivos), string(c.avisos))
		return err
	})
}

// paqueteCongelado son las planillas guardadas del mes; ok falso si no hay.
func (s *Servicio) paqueteCongelado(ctx context.Context, mes string) ([]archivoDelPaquete, bool, error) {
	var b string
	err := s.pool.QueryRow(ctx, `SELECT archivos::text FROM paquetes_congelados WHERE mes = $1`, mes).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var guardados []archivoGuardado
	if err := json.Unmarshal([]byte(b), &guardados); err != nil {
		return nil, false, err
	}
	out := make([]archivoDelPaquete, len(guardados))
	for i, g := range guardados {
		out[i] = archivoDelPaquete{g.Nombre, g.Hoja, g.Csv}
	}
	return out, true, nil
}
