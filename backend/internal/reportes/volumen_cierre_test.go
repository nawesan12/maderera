package reportes

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/caja"
	"mjbj/internal/cobros"
	"mjbj/internal/compras"
	"mjbj/internal/facturacion"
)

// El cierre del contador con la base de `mjbj volumen` (docs/volumen.md).
// No corre en la suite: MJBJ_VOLUMEN_CIERRE es la URL de esa base. Mide
// cada parte del paquete, los pendientes, los asientos y los deudores.
func volumenDelCierre(t *testing.T) *Servicio {
	t.Helper()
	url := os.Getenv("MJBJ_VOLUMEN_CIERRE")
	if url == "" {
		t.Skip("sin MJBJ_VOLUMEN_CIERRE")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	// Como plataforma.PoolCon: sin JIT y siempre el plan a medida.
	cfg.ConnConfig.RuntimeParams["jit"] = "off"
	cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	// Con MJBJ_VOLUMEN_EXPLICAR (milisegundos), el plan de cada consulta que
	// pase de ese tiempo queda en el registro del contenedor (auto_explain).
	if ms := os.Getenv("MJBJ_VOLUMEN_EXPLICAR"); ms != "" {
		cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
			_, err := c.Exec(ctx, `LOAD 'auto_explain'; SET auto_explain.log_min_duration = `+ms+`;
				SET auto_explain.log_analyze = on; SET auto_explain.log_buffers = on; SET auto_explain.log_nested_statements = on`)
			return err
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return Nuevo(pool, silencio)
}

func TestVolumenDelCierrePorEtapa(t *testing.T) {
	s := volumenDelCierre(t)
	ctx := context.Background()
	mes := os.Getenv("MJBJ_VOLUMEN_MES")
	if mes == "" {
		mes = s.ahora().In(Argentina).AddDate(0, -1, 0).Format("2006-01")
	}
	p := PeriodoDelCierre(mes, s.ahora())
	_, ihasta := instantes(p.Desde, p.Hasta)
	ahora := s.ahora()
	for vuelta := 0; vuelta < 2; vuelta++ {
		t.Logf("--- vuelta %d, mes %s", vuelta, mes)
		medir(t, "repartoHasta(fin del mes)", func() error { _, err := s.repartoHasta(ctx, ihasta); return err })
		medir(t, "repartoHasta(ahora)", func() error { _, err := s.repartoHasta(ctx, ahora); return err })
		medir(t, "AsientosDelMes", func() error { _, _, err := s.AsientosDelMes(ctx, p); return err })
		medir(t, "PendientesDelCierre", func() error { _, err := s.PendientesDelCierre(ctx, p.Desde, p.Hasta); return err })
		medir(t, "CsvDeudores", func() error { _, err := s.CsvDeudores(ctx, ahora, false); return err })
		medir(t, "CsvDeudores (contador)", func() error { _, err := s.CsvDeudores(ctx, ahora, true); return err })
		medir(t, "CsvCuentasAPagar", func() error { _, err := s.CsvCuentasAPagar(ctx, ahora); return err })
		desde, hastaDelMes := instantes(p.Desde, p.Hasta)
		hasta := time.Date(p.Anio, time.Month(p.Mes)+1, 1, 0, 0, 0, 0, Argentina)
		periodo := Periodo{Clave: p.Clave, Etiqueta: p.Clave, Desde: &desde, Hasta: &hasta}
		medir(t, "paquete: ventas por producto", func() error {
			_, err := s.ReporteDeVentas(ctx, "producto", periodo, Filtros{SoloFacturadas: true})
			return err
		})
		medir(t, "paquete: libro IVA", func() error {
			pf := facturacion.LeerPeriodo(p.Clave, ahora)
			_, err := facturacion.Nuevo(s.lectura, s.log).LibroIva(ctx, pf.Desde, pf.Hasta)
			return err
		})
		medir(t, "paquete: libro IVA compras", func() error {
			pc := compras.LeerPeriodoMensual(p.Clave, ahora)
			_, _, err := compras.Nuevo(s.lectura, s.log).LibroIvaCompras(ctx, pc.Desde, pc.Hasta)
			return err
		})
		medir(t, "paquete: cheques", func() error { _, err := s.chequesDelMes(ctx, desde, hasta); return err })
		medir(t, "paquete: cajas", func() error {
			_, _, err := caja.NuevoPanel(s.lectura, s.log).TurnosCerrados(ctx, desde, hastaDelMes, 10000, 0, "")
			return err
		})
		medir(t, "paquete: retenciones", func() error {
			_, err := s.retencionesDelMes(ctx, p.Desde, time.Date(p.Anio, time.Month(p.Mes)+1, 1, 0, 0, 0, 0, time.UTC))
			return err
		})
		medir(t, "paquete: existencias", func() error { _, err := s.existenciasAlCierre(ctx, hasta); return err })
		medir(t, "PaqueteDelMes", func() error { _, err := s.PaqueteDelMes(ctx, p); return err })
	}
}

func TestVolumenDelCierreAsientosPorParte(t *testing.T) {
	s := volumenDelCierre(t)
	ctx := context.Background()
	mes := os.Getenv("MJBJ_VOLUMEN_MES")
	if mes == "" {
		mes = s.ahora().In(Argentina).AddDate(0, -1, 0).Format("2006-01")
	}
	p := PeriodoDelCierre(mes, s.ahora())
	inicio := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	_, ihasta := instantes(p.Desde, p.Hasta)
	var ev []cobros.EventoDeCuenta
	medir(t, "CargarEventos", func() error {
		var err error
		ev, err = cobros.CargarEventos(ctx, s.lectura, ihasta, "")
		return err
	})
	medir(t, "RepartirCobros", func() error { cobros.RepartirCobros(ev); return nil })
	t.Logf("eventos: %d", len(ev))
	reparto, err := s.repartoHasta(ctx, ihasta)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		n            string
		desde, hasta time.Time
	}{{"mes", p.Desde, p.Hasta}, {"historia", inicio, p.Hasta}} {
		idesde, ihasta := instantes(r.desde, r.hasta)
		t.Logf("--- %s", r.n)
		var alCobro map[string]bool
		medir(t, "ventas", func() error { _, err := s.asientosDeVentas(ctx, idesde, ihasta); return err })
		medir(t, "cobro", func() error {
			var err error
			_, alCobro, err = s.asientosDeCobro(ctx, idesde, ihasta, reparto)
			return err
		})
		medir(t, "cheques", func() error { _, err := s.asientosDeCheques(ctx, idesde, ihasta, reparto, alCobro); return err })
		medir(t, "caja", func() error { _, err := s.asientosDeCaja(ctx, idesde, ihasta); return err })
		medir(t, "costo", func() error { _, err := s.asientosDeCosto(ctx, idesde, ihasta); return err })
		medir(t, "inventario", func() error { _, err := s.asientosDeInventario(ctx, idesde, ihasta); return err })
		medir(t, "a imputar", func() error { _, err := s.asientosAImputar(ctx, idesde, ihasta); return err })
		medir(t, "ajustes proveedores", func() error { _, err := s.asientosDeAjustesDeProveedores(ctx, idesde, ihasta); return err })
		medir(t, "deuda sin comprobante", func() error { _, err := s.asientosDeDeudaSinComprobante(ctx, idesde, ihasta); return err })
		medir(t, "liquidaciones", func() error { _, err := s.asientosDeLiquidaciones(ctx, idesde, ihasta); return err })
		medir(t, "asientosDeDeudores", func() error { _, err := s.asientosDeDeudores(ctx, r.desde, r.hasta, reparto); return err })
		medir(t, "asientosDelPeriodoCon", func() error { _, err := s.asientosDelPeriodoCon(ctx, r.desde, r.hasta, reparto); return err })
	}
	t.Logf("--- pendientes")
	medir(t, "pendientesDeLosCircuitos", func() error { _, err := s.pendientesDeLosCircuitos(ctx, p.Desde, p.Hasta); return err })
	medir(t, "pendientesDeAnticiposYBanco", func() error { _, err := s.pendientesDeAnticiposYBanco(ctx, p.Desde, p.Hasta, reparto); return err })
	medir(t, "pendientesDeRecibosEnB", func() error {
		idesde, ihasta := instantes(p.Desde, p.Hasta)
		_, err := s.pendientesDeRecibosEnB(ctx, idesde, ihasta, reparto)
		return err
	})
	medir(t, "gastosRepetidos", func() error { _, _, err := s.gastosRepetidos(ctx, p.Desde, p.Hasta); return err })
	medir(t, "deudaSinCae", func() error { _, err := s.deudaSinCae(ctx, reparto, time.Now(), nil); return err })
}

// Los asientos de cada mes ¿dependen de hasta dónde se repartió? Se arman
// con el reparto hasta el fin del mes y con el de hoy, y se comparan.
func TestVolumenAsientosYHastaDelReparto(t *testing.T) {
	s := volumenDelCierre(t)
	ctx := context.Background()
	hoy, err := s.repartoHasta(ctx, s.ahora())
	if err != nil {
		t.Fatal(err)
	}
	for m := s.ahora().In(Argentina).AddDate(0, -12, 0); m.Before(s.ahora()); m = m.AddDate(0, 1, 0) {
		p := PeriodoDelCierre(m.Format("2006-01"), s.ahora())
		_, ihasta := instantes(p.Desde, p.Hasta)
		alFin, err := s.repartoHasta(ctx, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		a, err := s.asientosDelPeriodoCon(ctx, p.Desde, p.Hasta, alFin)
		if err != nil {
			t.Fatal(err)
		}
		b, err := s.asientosDelPeriodoCon(ctx, p.Desde, p.Hasta, hoy)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []string{"blanco", CircuitoNegro} {
			if x, y := CsvAsientos(a, c), CsvAsientos(b, c); x != y {
				t.Errorf("%s %s: cambia con el reparto de hoy (%d contra %d bytes)", p.Clave, c, len(x), len(y))
			}
		}
		t.Logf("%s: %d asientos", p.Clave, len(a))
	}
}

// El reparto del lote (los eventos leídos una vez hasta hoy) es el mismo que
// leyéndolos hasta el fin de cada mes, con un año de cuentas.
func TestVolumenElLoteReparteIgual(t *testing.T) {
	s := volumenDelCierre(t)
	ctx := context.Background()
	l, err := s.conLoteDeEventos(ctx, s.ahora())
	if err != nil {
		t.Fatal(err)
	}
	for m := s.ahora().In(Argentina).AddDate(0, -12, 0); m.Before(s.ahora()); m = m.AddDate(0, 2, 0) {
		p := PeriodoDelCierre(m.Format("2006-01"), s.ahora())
		_, ihasta := instantes(p.Desde, p.Hasta)
		leido, err := s.repartoHasta(ctx, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		delLote, err := s.repartoHasta(l, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(leido, delLote) {
			t.Errorf("%s: el reparto del lote no es el leído", p.Clave)
		}
		t.Logf("%s: %d recibos, %d aplicaciones, %d pases", p.Clave, len(leido.Recibos), len(leido.Aplicaciones), len(leido.Pases))
	}
}

// Solo los asientos del mes, con el reparto ya hecho: para mirar sus planes.
func TestVolumenDelCierreSoloElMes(t *testing.T) {
	s := volumenDelCierre(t)
	ctx := context.Background()
	mes := os.Getenv("MJBJ_VOLUMEN_MES")
	if mes == "" {
		mes = s.ahora().In(Argentina).AddDate(0, -1, 0).Format("2006-01")
	}
	p := PeriodoDelCierre(mes, s.ahora())
	_, ihasta := instantes(p.Desde, p.Hasta)
	reparto, err := s.repartoHasta(ctx, ihasta)
	if err != nil {
		t.Fatal(err)
	}
	medir(t, "asientosDelPeriodoCon (mes)", func() error { _, err := s.asientosDelPeriodoCon(ctx, p.Desde, p.Hasta, reparto); return err })
}
