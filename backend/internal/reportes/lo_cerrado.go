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
	"time"

	"github.com/jackc/pgx/v5"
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

// revisarCerrados arma de nuevo cada mes de la cadena (asientosRecalculados,
// sin el ajuste) y lo pone al lado de lo congelado. Armar un mes es lo caro:
// queda en revision_de_cerrados con la huella de lo que lo mueve (el
// binario, las reglas, los cierres hasta ese mes y lo cargado después con
// fecha de antes, como la de los saldos antes de la 01290), y se arma de
// nuevo solo si cambió. Sin poder leer el binario, se arma cada vez.
func (s *Servicio) revisarCerrados(ctx context.Context, cadena []mesCerrado) ([]revisionDelMes, error) {
	if len(cadena) == 0 {
		return nil, nil
	}
	binario := huellaDelBinario()
	var ajustes string
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(string_agg(clave || '=' || valor, E'\n' ORDER BY clave), '') FROM site_settings`).Scan(&ajustes); err != nil {
		return nil, err
	}
	huella := func(i int) (string, error) {
		h := sha256.New()
		fmt.Fprintf(h, "revision 1\nbinario %s\n%s\n", binario, ajustes)
		for _, m := range cadena[:i+1] {
			fmt.Fprintf(h, "cerrado %s %s\n", m.mes, m.cerrado.UTC().Format(time.RFC3339Nano))
		}
		c, err := s.controlesDeLaHistoria(ctx, cadena[i].hasta)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "controles %s\n", c)
		return hex.EncodeToString(h.Sum(nil)), nil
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
		h := ""
		if binario != "" {
			if h, err = huella(i); err != nil {
				return nil, err
			}
		}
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
	recalculado, congelado := map[string]float64{}, map[string]float64{}
	var distintos []string
	for _, r := range revisiones {
		for k, v := range r.Recalculado {
			recalculado[k] = float64(recalculado[k] + v)
		}
		for _, m := range []map[string]float64{r.Congelado, r.Ajustado} {
			for k, v := range m {
				congelado[k] = float64(congelado[k] + v)
			}
		}
		if len(diferenciaDeCuentas(r.Recalculado, r.Congelado)) > 0 {
			distintos = append(distintos, r.mes)
		}
	}
	dif := diferenciaDeCuentas(recalculado, congelado)
	if len(dif) == 0 {
		return nil, nil
	}
	concepto := "Ajuste de los meses cerrados: esta versión los calcula distinto"
	if len(distintos) > 0 {
		concepto = "Ajuste de lo cerrado: " + listaDeMeses(distintos) + " cerró distinto de cómo lo calcula esta versión"
		if len(distintos) > 1 {
			concepto = "Ajuste de lo cerrado: " + listaDeMeses(distintos) + " cerraron distinto de cómo los calcula esta versión"
		}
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
		a := asiento(fecha, concepto, r)
		a.ajuste = true
		if circuito == CircuitoNegro {
			a.Circuito = CircuitoNegro
		}
		out = append(out, a)
	}
	return out, nil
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
func (s *Servicio) avisosDeLoCerrado(ctx context.Context, hasta time.Time) ([]PendienteDelCierre, error) {
	cadena, err := s.mesesQueSirven(ctx, hasta)
	if err != nil || len(cadena) == 0 {
		return nil, err
	}
	revisiones, err := s.revisarCerrados(ctx, cadena)
	if err != nil {
		return nil, err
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
		p := pendiente(clave, titulo, detalle, len(a.casos), a.casos[0].Donde)
		p.Casos = a.casos
		out = append(out, p)
	}
	return out, nil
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

// congelarPaquete guarda las planillas del paquete de un mes que se acaba
// de cerrar (01290), con lo que había en `ahora`: armado de nuevo, el paquete de un mes cerrado es el que
// salió al cerrarlo, aunque cambie cómo se arman los deudores o los
// anticipos sin aplicar.
func (s *Servicio) congelarPaquete(ctx context.Context, mes string, ahora time.Time) error {
	archivos, err := s.armarArchivosDelPaquete(ctx, PeriodoDelCierre(mes, ahora), ahora)
	if err != nil {
		return err
	}
	guardados := make([]archivoGuardado, len(archivos))
	for i, a := range archivos {
		guardados[i] = archivoGuardado{a.nombre, a.hoja, a.csv}
	}
	b, err := json.Marshal(guardados)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO paquetes_congelados (mes, archivos) VALUES ($1, $2::json) ON CONFLICT (mes) DO NOTHING`, mes, string(b))
	return err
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
