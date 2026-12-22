package cuadre

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"mjbj/internal/clientes"
	"mjbj/internal/compras"
	"mjbj/internal/facturacion"
	"mjbj/internal/listado"
	"mjbj/internal/planilla"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
)

// ver deja una vista en el registro de la prueba, en JSON.
func ver(t *testing.T, nombre string, v any, err error) {
	t.Helper()
	if err != nil {
		fallo(t, err)
	}
	b, _ := json.MarshalIndent(v, "", " ")
	t.Logf("== %s\n%s", nombre, b)
}

// volcar deja en el registro lo que muestra cada pantalla (MJBJ_VOLCAR=1).
func (s *semana) volcar(t *testing.T) {
	ctx := s.ctx
	ahora := time.Now()
	todo := reportes.ResolverPeriodo("todo", ahora)
	for _, corte := range []string{"producto", "cliente", "sucursal", "vendedor", "canal"} {
		r, err := s.rep.ReporteDeVentas(ctx, corte, todo, reportes.Filtros{})
		ver(t, "ventas por "+corte, r, err)
	}
	r, err := s.rep.ReporteDeVentas(ctx, "producto", todo, reportes.Filtros{SoloFacturadas: true})
	ver(t, "ventas facturadas por producto", r, err)
	pf := facturacion.LeerPeriodo("", ahora)
	res, err := s.fac.ResumenDe(ctx, &pf.Desde, &pf.Hasta)
	ver(t, "resumen de facturación", res, err)
	libro, err := s.fac.LibroIva(ctx, pf.Desde, pf.Hasta)
	ver(t, "libro IVA ventas", libro.Totales, err)
	pc := compras.LeerPeriodoMensual("", ahora)
	_, tc, err := s.com.LibroIvaCompras(ctx, pc.Desde, pc.Hasta)
	ver(t, "libro IVA compras", tc, err)
	pm := reportes.PeriodoDelCierre("", ahora)
	pos, err := s.rep.PosicionDeIvaDelMes(ctx, pm.Desde, pm.Hasta)
	ver(t, "posición de IVA", pos, err)
	met, err := s.rep.MetricasDelResumen(ctx, reportes.ResolverPeriodo("mes", ahora))
	ver(t, "inicio: métricas", met, err)
	vd, err := s.rep.VentasDelDueno(ctx, ahora)
	ver(t, "inicio: ventas del dueño", vd, err)
	nd, err := s.rep.NumerosDelDueno(ctx)
	ver(t, "inicio: números del dueño", nd, err)
	ph, err := s.rep.PlataHoy(ctx, ahora)
	ver(t, "inicio: plata hoy", ph, err)
	md, err := s.rep.MeDeben(ctx, ahora)
	ver(t, "inicio: me deben", md, err)
	db, err := s.rep.Debo(ctx, ahora)
	ver(t, "inicio: debo", db, err)
	ch, err := s.rep.ChequesDeLaSemana(ctx, ahora)
	ver(t, "inicio: cheques de la semana", ch, err)
	pend, err := s.rep.PendientesDelRol(ctx, sqlc.StaffRoleAdmin)
	ver(t, "para hoy (admin)", pend, err)
	cob, err := s.rep.Cobranzas(ctx, todo, 50, 0)
	ver(t, "cobranzas", cob, err)
	cyv, err := s.rep.CompradoYVendidoDelMes(ctx, reportes.LeerPeriodoMensual("", ahora, reportes.Argentina), "")
	ver(t, "comprado y vendido", cyv, err)
	gan, err := s.rep.ResultadoDelMes(ctx, pm)
	ver(t, "resultado del mes", gan, err)
	turnos, _, err := s.pan.TurnosCerrados(ctx, ahora.AddDate(0, 0, -7), ahora.Add(time.Hour), 50, 0, "")
	ver(t, "caja: turnos cerrados", turnos, err)
	difs, err := s.pan.DiferenciasPorPersona(ctx, ahora.AddDate(0, 0, -7), ahora.Add(time.Hour))
	ver(t, "caja: diferencias por persona", difs, err)
	cf, err := s.pan.CajasFuertes(ctx)
	ver(t, "caja: cajas fuertes", cf, err)
	emi, err := s.pan.ResumenEmitido(ctx, ahora.AddDate(0, 0, -7), ahora.Add(time.Hour))
	ver(t, "caja: emitido", emi, err)
	st, err := s.sto.Listar(ctx, listado.Filtros{Limite: 50})
	ver(t, "stock", st, err)
	ms, err := s.sto.MetricasPorSucursal(ctx, ahora)
	ver(t, "stock: métricas por sucursal", ms, err)
	cart, err := clientes.Nuevo(s.pool, silencio).Listar(ctx, clientes.FiltrosDeClientes{}, ahora)
	ver(t, "clientes: cartera", cart, err)
	paq, err := s.paquete(t, pm)
	ver(t, "paquete del contador", paq, err)
	sal, err := s.saldos(t, pm)
	ver(t, "saldos de los asientos por circuito", sal, err)
	as, _, err := s.rep.AsientosDelMes(ctx, pm)
	ver(t, "asientos del circuito B", reportes.DelCircuito(as, reportes.CircuitoNegro), err)
}

// mitadDeSemana mira lo que muestra cada pantalla de la seña antes de la
// entrega (MJBJ_VOLCAR=1).
func (s *semana) mitadDeSemana(t *testing.T, pedido string) {
	ctx := s.ctx
	ahora := time.Now()
	pm := reportes.PeriodoDelCierre("", ahora)
	// Con la seña cobrada y el pedido sin entregar: el archivo de deudores
	// del paquete tiene que decir lo mismo que Anticipos de clientes.
	sal, err := s.saldos(t, pm)
	if err != nil {
		fallo(t, err)
	}
	paq, err := s.paquete(t, pm)
	if err != nil {
		fallo(t, err)
	}
	deudores := paq["7-deudores"]
	columnas, total := deudores[0], deudores[len(deudores)-1]
	sumaAnticipos := 0.0
	for i, c := range columnas {
		if strings.Contains(c, "2.1.06") {
			v, _ := strconv.ParseFloat(total[i], 64)
			sumaAnticipos = r2(sumaAnticipos + v)
		}
	}
	s.cruzar(t, []cruce{{"Anticipos con una seña sin entregar", []vista{{"lo que pasó", -100000},
		{"Asientos: Anticipos de clientes", sal["blanco/2.1.06 Anticipos de clientes"]},
		{"Paquete: deudores, columnas 2.1.06", sumaAnticipos}}}})
	if os.Getenv("MJBJ_VOLCAR") == "" {
		return
	}
	ver(t, "martes: saldos", sal, err)
	ver(t, "martes: saldos", sal, err)
	d, err := s.rep.CsvDeudores(ctx, ahora, false)
	ver(t, "martes: deudores", d, err)
	f, err := clientes.Nuevo(s.pool, silencio).Obtener(ctx, s.gomez)
	ver(t, "martes: ficha de Gómez", f, err)
	md, err := s.rep.MeDeben(ctx, ahora)
	ver(t, "martes: me deben", md, err)
	res, err := s.rep.ResumenDelMes(ctx, pm.Desde, pm.Hasta)
	ver(t, "martes: cierre del mes", res, err)
	_ = pedido
}

// saldos es el saldo (debe − haber) de cada cuenta en cada circuito, con
// el nombre de la cuenta: «blanco/1.1.01 Caja».
func (s *semana) saldos(t *testing.T, p reportes.PeriodoMensual) (map[string]float64, error) {
	t.Helper()
	as, _, err := s.rep.AsientosDelMes(s.ctx, p)
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, a := range as {
		c := a.Circuito
		if c == "" {
			c = "blanco"
		}
		for _, r := range a.Renglones {
			out[c+"/"+r.Cuenta+" "+r.Nombre] = r2(out[c+"/"+r.Cuenta+" "+r.Nombre] + r.Debe - r.Haber)
		}
	}
	return out, nil
}

// paquete abre el .zip del contador y devuelve cada planilla como filas.
func (s *semana) paquete(t *testing.T, p reportes.PeriodoMensual) (map[string][][]string, error) {
	t.Helper()
	b, err := s.rep.PaqueteDelMes(s.ctx, p)
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	out := map[string][][]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		datos, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, err
		}
		filas, _, err := planilla.LeerXlsx(datos)
		if err != nil {
			return nil, err
		}
		out[strings.SplitN(f.Name, "-"+p.Clave, 2)[0]] = filas
	}
	return out, nil
}
