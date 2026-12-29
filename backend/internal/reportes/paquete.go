package reportes

import (
	"archive/zip"
	"bytes"
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/caja"
	"mjbj/internal/catalogo"
	"mjbj/internal/compras"
	"mjbj/internal/csvexcel"
	"mjbj/internal/facturacion"
	"mjbj/internal/jsmath"
	"mjbj/internal/planilla"
	"mjbj/internal/ventas/fragmentos"
)

// «El contador me pide todo el mes» (casos de la dueña, 20): un solo
// archivo con las planillas de Excel del mes, en vez de bajar seis por
// separado desde tres pantallas. Es lo del estudio: solo lo facturado y el
// circuito blanco, como lo ve el contador, lo baje quien lo baje.
//
//   - ventas del mes por producto (Reportes, lo facturado);
//   - libro IVA ventas y libro IVA compras (ARCA);
//   - cheques recibidos y entregados del mes (Cheques);
//   - cajas: cada turno cerrado con su diferencia (sin los totales, que
//     mezclan los dos circuitos);
//   - asientos, deudores y cuentas a pagar (Cierre del mes).

// ArchivoDelPaquete es una planilla del paquete.
type archivoDelPaquete struct {
	nombre, hoja, csv string
}

// PaqueteDelMes arma el .zip del mes `p`.
func (s *Servicio) PaqueteDelMes(ctx context.Context, p PeriodoMensual) ([]byte, error) {
	b, _, err := s.PaqueteDelMesConMarca(ctx, p)
	return b, err
}

// LeemeDelPaqueteArmadoHoy es el nombre del texto que encabeza el paquete de
// un mes cerrado sin paquete guardado (armadoHoy).
const LeemeDelPaqueteArmadoHoy = "0-LEEME-armado-con-la-version-actual.txt"

// PaqueteDelMesConMarca es PaqueteDelMes y si es de un mes cerrado sin
// paquete guardado (armadoHoy): se armó con la versión actual y puede no
// coincidir con lo que tiene el estudio. Ese .zip lo dice en su primer
// archivo (LeemeDelPaqueteArmadoHoy) y en su nombre (http.go).
func (s *Servicio) PaqueteDelMesConMarca(ctx context.Context, p PeriodoMensual) ([]byte, bool, error) {
	ctx = conMemoDeRevisiones(ctx)
	ahora := s.ahora()
	archivos, armadoHoy, err := s.archivosDelPaqueteConMarca(ctx, p, ahora)
	if err != nil {
		return nil, false, err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if armadoHoy {
		w, err := z.CreateHeader(&zip.FileHeader{Name: LeemeDelPaqueteArmadoHoy, Method: zip.Deflate, Modified: ahora})
		if err != nil {
			return nil, false, err
		}
		texto := "Armado con la versión actual del sistema el " + ahora.In(Argentina).Format("02/01/2006 15:04") + ".\r\n\r\n" +
			"El mes de " + nombreDelMes(p.Clave) + " se cerró antes de que el sistema guardara el paquete al cerrar:\r\n" +
			"estas planillas se arman de nuevo cada vez que se bajan y pueden no coincidir con lo que tiene el estudio.\r\n" +
			"Los asientos (6-asientos) son los congelados del mes; las demás planillas se arman de nuevo.\r\n"
		if _, err := w.Write([]byte(texto)); err != nil {
			return nil, false, err
		}
	}
	for _, a := range archivos {
		x, err := planilla.XlsxDesdeCsv(a.csv, a.hoja)
		if err != nil {
			return nil, false, err
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: a.nombre + "-" + p.Clave + ".xlsx", Method: zip.Deflate, Modified: ahora})
		if err != nil {
			return nil, false, err
		}
		if _, err := w.Write(x); err != nil {
			return nil, false, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), armadoHoy, nil
}

// archivosDelPaquete son las planillas del paquete, en CSV
// (archivosDelPaqueteConMarca).
func (s *Servicio) archivosDelPaquete(ctx context.Context, p PeriodoMensual, ahora time.Time) ([]archivoDelPaquete, error) {
	v, _, err := s.archivosDelPaqueteConMarca(ctx, p, ahora)
	return v, err
}

// archivosDelPaqueteConMarca son las planillas del paquete, en CSV. Las de
// un mes cerrado, las que se guardaron al cerrarlo (01290, CerrarElMes): el
// paquete tal como estaba el día del cierre.
//
// El mes cerrado sin paquete guardado (antes de la 01290) no se congela: se
// arma cada vez con la versión actual, y armadoHoy lo dice. Congelarlo en la
// primera descarga guardaba un paquete contradictorio: los asientos, los
// congelados al cerrar (con el motor de entonces), y los deudores armados con
// el de hoy (revisión del 29/12/2026: «6-asientos» aplicando 30.000 a
// Deudores y «7-deudores» con 0 y Anticipos −30.000).
func (s *Servicio) archivosDelPaqueteConMarca(ctx context.Context, p PeriodoMensual, ahora time.Time) (v []archivoDelPaquete, armadoHoy bool, err error) {
	m, err := s.EstadoDelMes(ctx, p.Clave)
	if err != nil {
		return nil, false, err
	}
	if !m.Cerrado {
		v, err = s.armarArchivosDelPaquete(ctx, p, ahora, nil)
		return v, false, err
	}
	if v, ok, err := s.paqueteCongelado(ctx, p.Clave); err != nil || ok {
		return v, false, err
	}
	v, err = s.armarArchivosDelPaquete(ctx, p, ahora, nil)
	return v, err == nil, err
}

// cierreEnCurso es lo que CerrarElMes ya armó para el mes que cierra: cuándo
// se cierra y sus asientos. El paquete se arma antes de escribir el cierre, y
// el mes todavía no figura cerrado en la base.
type cierreEnCurso struct {
	at       time.Time
	asientos []Asiento
}

// armarArchivosDelPaquete son las planillas del paquete armadas ahora (con
// alCerrar, las del mes que se está cerrando).
func (s *Servicio) armarArchivosDelPaquete(ctx context.Context, p PeriodoMensual, ahora time.Time, alCerrar *cierreEnCurso) ([]archivoDelPaquete, error) {
	var archivos []archivoDelPaquete
	// Los asientos reparten hasta el fin del mes y los deudores hasta ahora:
	// los hechos de las cuentas se leen una sola vez (loteDeEventos).
	ctx, err := s.conLoteDeEventos(ctx, ahora)
	if err != nil {
		return nil, err
	}

	// El mes en hora argentina, como los asientos y el libro IVA: p viene en
	// UTC (PeriodoDelCierre), y cortar con él metía en las ventas, los
	// cheques y las cajas de este mes lo de las 21 a las 24 del último día
	// del anterior, que ya estaba en el suyo (cuadre de los números,
	// 22/12/2026). Las retenciones no: su fecha es un día guardado a las 0
	// UTC (como las facturas de compra), y van con el mes en UTC.
	desde, hastaDelMes := instantes(p.Desde, p.Hasta)
	hasta := time.Date(p.Anio, time.Month(p.Mes)+1, 1, 0, 0, 0, 0, Argentina)
	periodo := Periodo{Clave: p.Clave, Etiqueta: p.Clave, Desde: &desde, Hasta: &hasta}
	rep, err := s.ReporteDeVentas(ctx, "producto", periodo, Filtros{SoloFacturadas: true})
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"1-ventas-por-producto", "Ventas " + p.Clave, CsvReporteDeVentas("producto", rep.Filas, rep.Totales)})

	pf := facturacion.LeerPeriodo(p.Clave, ahora)
	libro, err := facturacion.Nuevo(s.lectura, s.log).LibroIva(ctx, pf.Desde, pf.Hasta)
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"2-libro-iva-ventas", "IVA ventas " + p.Clave, facturacion.CsvLibroIva(libro)})

	pc := compras.LeerPeriodoMensual(p.Clave, ahora)
	filas, totales, err := compras.Nuevo(s.lectura, s.log).LibroIvaCompras(ctx, pc.Desde, pc.Hasta)
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"3-libro-iva-compras", "IVA compras " + p.Clave, compras.CsvLibroIva(filas, totales)})

	cheques, err := s.chequesDelMes(ctx, desde, hasta)
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"4-cheques", "Cheques " + p.Clave, cheques})

	// Cuándo se cerró el mes (nil si está abierto): del mes cerrado, los
	// deudores y las cuentas a pagar llevan lo cargado hasta el cierre.
	var cerrado *time.Time
	if alCerrar != nil {
		cerrado = &alCerrar.at
	} else if err := s.lectura.QueryRow(ctx, `SELECT max(cerrado_at) FROM meses_cerrados WHERE mes = $1`, p.Clave).Scan(&cerrado); err != nil {
		return nil, err
	}
	cajas, err := s.cajasDelMes(ctx, desde, hastaDelMes)
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"5-cajas", "Cajas " + p.Clave, cajas})

	var asientos []Asiento
	if alCerrar != nil {
		asientos = alCerrar.asientos
	} else if asientos, _, err = s.AsientosDelMes(ctx, p); err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"6-asientos", "Asientos " + p.Clave, CsvAsientos(asientos, "blanco")})
	// Los deudores y las cuentas a pagar al cierre del mes (o hoy, si el mes
	// no terminó), por la fecha de cada documento como los asientos, y del
	// mes cerrado solo lo cargado hasta el cierre (CorteDelMes): armado de
	// nuevo, el paquete de un mes cerrado listaba lo que se debía el día en
	// que se bajaba (tres meses simulados), y cortado por cuándo se cargó
	// cada cosa no daba los asientos del mismo paquete (revisión del
	// 27/12/2026).
	var deudores, aPagar string
	if hastaDelMes.Before(ahora) {
		corte := CorteDelMes{Instante: hastaDelMes, Dia: p.Hasta, Cerrado: cerrado}
		if deudores, err = s.CsvDeudoresAlCierre(ctx, corte, true); err != nil {
			return nil, err
		}
		if aPagar, err = s.CsvCuentasAPagarAl(ctx, hastaDelMes, &corte); err != nil {
			return nil, err
		}
	} else {
		if deudores, err = s.CsvDeudores(ctx, ahora, true); err != nil {
			return nil, err
		}
		if aPagar, err = s.CsvCuentasAPagar(ctx, ahora); err != nil {
			return nil, err
		}
	}
	archivos = append(archivos, archivoDelPaquete{"7-deudores", "Deudores", deudores})
	archivos = append(archivos, archivoDelPaquete{"8-cuentas-a-pagar", "Cuentas a pagar", aPagar})
	// Casos, 42: las retenciones que sufrimos (Ingresos Brutos, Ganancias,
	// IVA, SUSS) son crédito fiscal del mes: el estudio las computa en la DDJJ
	// y las cruza con Mis Retenciones de ARCA.
	retenciones, err := s.retencionesDelMes(ctx, p.Desde, time.Date(p.Anio, time.Month(p.Mes)+1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"9-retenciones-sufridas", "Retenciones " + p.Clave, retenciones})
	// Casos, quinta tanda, 85: lo que vale el galpón al cierre del mes, al
	// costo, para el balance del 31/12 (y el de cualquier mes).
	existencias, err := s.existenciasAlCierre(ctx, hasta)
	if err != nil {
		return nil, err
	}
	archivos = append(archivos, archivoDelPaquete{"10-existencias", "Existencias " + p.Clave, existencias})
	return archivos, nil
}

// sentidos son los nombres del sentido del cheque en la planilla.
var sentidos = map[string]string{"recibido": "Recibido", "entregado": "Entregado"}

// estadosDeCheque son los de la pantalla de Cheques.
var estadosDeCheque = map[string]string{"informado": "Por recibir", "cartera": "En cartera", "depositado": "Depositado",
	"acreditado": "Acreditado", "entregado": "Entregado", "rechazado": "Rechazado", "anulado": "Anulado", "cancelado": "Cancelado"}

// chequesDelMes son los cheques del circuito blanco que entraron o salieron
// en el mes, o que se cobraban en el mes.
//
// **Como estaban al terminar el mes** (01190): el circuito
// (fragmentos.CircuitoDelChequeAl: el cheque de una venta del mostrador que
// se facturó después era del B ese mes) y el estado (el último cambio de
// antes de `hasta`). El paquete de un mes cerrado, armado de nuevo, da los
// mismos cheques que el día del cierre.
func (s *Servicio) chequesDelMes(ctx context.Context, desde, hasta time.Time) (string, error) {
	filas, err := s.lectura.Query(ctx, `
		SELECT ch.sentido::text, ch.numero, ch.banco, ch.librador, ch.emision, ch.fecha_pago, ch.importe::float8,
		       coalesce((SELECT e.hacia::text FROM cheque_estados e WHERE e.cheque_id = ch.id AND e.at < $2 ORDER BY e.at DESC, e.id DESC LIMIT 1),
		                (SELECT e.desde::text FROM cheque_estados e WHERE e.cheque_id = ch.id ORDER BY e.at, e.id LIMIT 1), ch.estado::text),
		       coalesce(nullif(cu.razon_social, ''), cu.nombre)
		FROM cheques ch LEFT JOIN customers cu ON cu.id = ch.customer_id
		WHERE `+fragmentos.CircuitoDelChequeAl("ch", "$2")+` = 'blanco'
		  AND ch.created_at < $2 AND ((ch.created_at >= $1 AND ch.created_at < $2) OR (ch.fecha_pago >= $1 AND ch.fecha_pago < $2))
		ORDER BY ch.fecha_pago, ch.numero`, desde, hasta)
	if err != nil {
		return "", err
	}
	defer filas.Close()
	var out [][]string
	total := 0.0
	for filas.Next() {
		var sentido, numero, estado string
		var banco, librador, cliente *string
		var emision, pago *time.Time
		var importe float64
		if err := filas.Scan(&sentido, &numero, &banco, &librador, &emision, &pago, &importe, &estado, &cliente); err != nil {
			return "", err
		}
		// Un cheque anulado no es plata: sumado, el total del mes daba de
		// más (la jornada del contador, 29/12/2026).
		if estado != "anulado" {
			total += importe
		}
		out = append(out, []string{csvexcel.Texto(nombreDe(sentidos, sentido)), csvexcel.Texto(numero), csvexcel.TextoCsv(banco),
			csvexcel.TextoCsv(librador), csvexcel.TextoCsv(cliente), csvexcel.FechaCsv(emision), csvexcel.FechaCsv(pago),
			csvexcel.NumeroCsv(importe, 2), csvexcel.Texto(nombreDe(estadosDeCheque, estado))})
	}
	if err := filas.Err(); err != nil {
		return "", err
	}
	return csvexcel.ArmarCsv([]string{"Sentido", "Número", "Banco", "Librador", "Cliente", "Emisión", "Fecha de pago", "Importe", "Estado"},
		out, []string{csvexcel.Texto("Total sin anulados"), "", "", "", "", "", "", csvexcel.NumeroCsv(total, 2), ""}), nil
}

// impuestosRetenidos son los nombres de la pantalla de ARCA.
var impuestosRetenidos = map[string]string{"ganancias": "Ganancias", "iva": "IVA", "suss": "SUSS", "iibb": "Ingresos Brutos"}

// retencionesDelMes son los certificados de retención que nos entregaron los
// clientes con fecha del mes (los anulados no, ni los de un cobro del B), con
// el recibo que saldaron.
func (s *Servicio) retencionesDelMes(ctx context.Context, desde, hasta time.Time) (string, error) {
	filas, err := s.lectura.Query(ctx, `
		SELECT r.fecha, coalesce(nullif(cu.razon_social, ''), cu.nombre), cu.cuit, r.impuesto::text, r.codigo_regimen, r.numero,
		       r.base::float8, r.alicuota::float8, r.importe::float8, rc.numero
		FROM retenciones_sufridas r JOIN customers cu ON cu.id = r.customer_id LEFT JOIN receipts rc ON rc.id = r.receipt_id
		WHERE r.anulada_at IS NULL AND r.fecha >= $1 AND r.fecha < $2
		  -- El paquete es lo del estudio: la retención de un cobro que el
		  -- recibo mandó entero al B no va (la misma regla que los cheques,
		  -- fragmentos.CircuitoDelCheque).
		  AND NOT EXISTS (SELECT 1 FROM receipts rb WHERE rb.id = r.receipt_id
		        AND rb.reparto_b > 0.005 AND coalesce(rb.reparto_deudores, 0) + coalesce(rb.reparto_anticipo, 0) < 0.005)
		ORDER BY r.impuesto, r.fecha, r.numero`, desde, hasta)
	if err != nil {
		return "", err
	}
	defer filas.Close()
	var out [][]string
	total := 0.0
	for filas.Next() {
		var fecha time.Time
		var cliente, impuesto, numero string
		var cuit, regimen, recibo *string
		var base, importe float64
		var alicuota *float64
		if err := filas.Scan(&fecha, &cliente, &cuit, &impuesto, &regimen, &numero, &base, &alicuota, &importe, &recibo); err != nil {
			return "", err
		}
		total += importe
		alic := ""
		if alicuota != nil {
			alic = csvexcel.NumeroCsv(*alicuota, 2)
		}
		out = append(out, []string{csvexcel.FechaCsv(&fecha), csvexcel.Texto(cliente), csvexcel.TextoCsv(cuit),
			csvexcel.Texto(nombreDe(impuestosRetenidos, impuesto)), csvexcel.TextoCsv(regimen), csvexcel.Texto(numero),
			csvexcel.NumeroCsv(base, 2), alic, csvexcel.NumeroCsv(importe, 2), csvexcel.TextoCsv(recibo)})
	}
	if err := filas.Err(); err != nil {
		return "", err
	}
	return csvexcel.ArmarCsv([]string{"Fecha", "Cliente", "CUIT", "Impuesto", "Régimen", "Certificado", "Base", "Alícuota", "Importe", "Recibo"},
		out, []string{csvexcel.Texto("Total"), "", "", "", "", "", "", "", csvexcel.NumeroCsv(total, 2), ""}), nil
}

// existenciasAlCierre es el stock de cada medida en cada sucursal al cierre
// del mes (`hasta`, exclusivo), valorizado al costo. El stock de ese día se
// reconstruye del libro de movimientos: lo de hoy menos lo que se movió
// desde entonces. El costo es el que regía al cierre: el anterior al primer
// cambio de costo posterior (cost_history). Sin cambios desde entonces, el
// de CostoDeAjuste (el promedio, o el último de la lista del proveedor), el
// mismo que asienta las bajas. Con inflación, valorizar con el costo del día
// en que se baja el paquete inflaba el balance (revisión del 21/12/2026).
func (s *Servicio) existenciasAlCierre(ctx context.Context, hasta time.Time) (string, error) {
	filas, err := s.lectura.Query(ctx, `
		SELECT b.name, p.name, v.label, v.sku, x.cantidad::float8,
		       coalesce((SELECT nullif(ch.costo_anterior, 0) FROM cost_history ch
		                 WHERE ch.variant_id = v.id AND ch.created_at >= $1
		                 ORDER BY ch.created_at LIMIT 1), `+catalogo.CostoDeAjuste("v.id")+`)::float8
		FROM (
		  -- Lo que se movió desde el cierre, sumado de una vez por el índice
		  -- de la fecha: con una suma por fila de stock, cada medida recorría
		  -- todos sus movimientos (700 ms con un año, y crecía con los años).
		  SELECT i.variant_id, i.branch_id, i.qty - coalesce(d.qty, 0) AS cantidad
		  FROM inventory i
		  LEFT JOIN (SELECT m.variant_id, m.branch_id, sum(m.qty) AS qty FROM inventory_movements m
		             WHERE m.created_at >= $1 GROUP BY m.variant_id, m.branch_id) d
		    ON d.variant_id = i.variant_id AND d.branch_id = i.branch_id
		) x
		JOIN product_variants v ON v.id = x.variant_id
		JOIN products p ON p.id = v.product_id
		JOIN branches b ON b.id = x.branch_id
		WHERE x.cantidad <> 0
		ORDER BY b.sort_order, b.name, p.name, v.label`, hasta)
	if err != nil {
		return "", err
	}
	defer filas.Close()
	var out [][]string
	total := 0.0
	for filas.Next() {
		var sucursal, producto, medida string
		var sku *string
		var cantidad float64
		var costo *float64
		if err := filas.Scan(&sucursal, &producto, &medida, &sku, &cantidad, &costo); err != nil {
			return "", err
		}
		c, valor := "", ""
		if costo != nil {
			v := jsmath.Redondear2(cantidad * *costo)
			total += v
			c, valor = csvexcel.NumeroCsv(*costo, 2), csvexcel.NumeroCsv(v, 2)
		}
		out = append(out, []string{csvexcel.Texto(sucursal), csvexcel.Texto(producto), csvexcel.Texto(medida), csvexcel.TextoCsv(sku),
			csvexcel.NumeroCsv(cantidad, 2), c, valor})
	}
	if err := filas.Err(); err != nil {
		return "", err
	}
	return csvexcel.ArmarCsv([]string{"Sucursal", "Producto", "Medida", "Código", "Cantidad", "Costo unitario", "Valor al costo"},
		out, []string{csvexcel.Texto("Total"), "", "", "", "", "", csvexcel.NumeroCsv(total, 2)}), nil
}

// cajasDelMes son los turnos cerrados del mes con su diferencia: lo que
// sobró o faltó al contar, que es lo que va a Diferencias de caja.
//
// Dos columnas por turno, en el orden de siempre (el estudio puede estar
// importándolas):
//
//   - «Sobrante o faltante» es la diferencia de la pantalla de Caja
//     (caja.DiferenciaDelTurno: lo contado menos lo esperado), como se veía
//     al cerrar el mes: sin lo que llegó al turno con el mes ya cerrado
//     (cash_movements.asentado_at; su created_at es la hora de verdad), así
//     la planilla de un mes cerrado no cambia cuando la cola sincroniza tarde
//     una venta de ese turno (tres meses simulados). Por eso da lo mismo que
//     la de los libros turno por turno: lo que las separa es lo que llegó
//     tarde y no explica la diferencia, que va en los ajustes de abajo.
//   - «En los libros» es lo que el turno lleva a Diferencias de caja en los
//     asientos del mes (asientosDeCaja): lo contado menos lo que el arqueo
//     cuenta, sin lo que llegó con el mes ya cerrado.
//
// Abajo, los ajustes del mes por lo que llegó después de contar (el gasto o
// el retiro cargado tarde, que explica un faltante; la venta de la cola de
// un mes cerrado), con su concepto y su fecha en columnas propias, a la
// derecha: no van en las de los turnos (antes el concepto iba en «Abrió» y
// la fecha en «Cerró el», y quien importaba la planilla los mezclaba con
// turnos). Su importe va en «En los libros», y el total de esa columna es
// Diferencias de caja del archivo de asientos del mismo paquete.
func (s *Servicio) cajasDelMes(ctx context.Context, desde, hasta time.Time) (string, error) {
	turnos, _, err := caja.NuevoPanel(s.lectura, s.log).TurnosCerrados(ctx, desde, hasta, 10000, 0, "")
	if err != nil {
		return "", err
	}
	enLosLibros, despuesDelCierre := map[string]float64{}, map[string]float64{}
	rs, err := s.lectura.Query(ctx, `SELECT s.id::text, (coalesce(s.contado_corregido, s.contado) - coalesce(sum(m.monto) FILTER (WHERE `+cuentaEnElArqueo+`
		  AND NOT `+llegoConElMesCerrado+`), 0))::float8,
		  coalesce(sum(m.monto) FILTER (WHERE `+cuentaEnElArqueo+` AND `+llegoConElMesCerrado+`), 0)::float8
		FROM cash_sessions s LEFT JOIN cash_movements m ON m.session_id = s.id
		WHERE s.estado = 'cerrada' AND s.contado IS NOT NULL AND s.cerrada_at >= $1 AND s.cerrada_at <= $2
		GROUP BY s.id`, desde, hasta)
	if err != nil {
		return "", err
	}
	var id string
	var dif, tarde float64
	if _, err := pgx.ForEachRow(rs, []any{&id, &dif, &tarde}, func() error {
		enLosLibros[id], despuesDelCierre[id] = jsmath.Redondear2(dif), tarde
		return nil
	}); err != nil {
		return "", err
	}
	var out [][]string
	suma, sumaLibros := 0.0, 0.0
	for i := len(turnos) - 1; i >= 0; i-- {
		t := turnos[i]
		dif, libros := "", ""
		if d := caja.DiferenciaDelTurno(t); d != nil {
			// Lo que la pantalla espera menos lo que llegó con el mes ya
			// cerrado: lo esperado como se veía al cerrarlo.
			v := jsmath.Redondear2(*d + despuesDelCierre[t.ID])
			suma += v
			dif = csvexcel.NumeroCsv(v, 2)
			l := enLosLibros[t.ID]
			sumaLibros += l
			libros = csvexcel.NumeroCsv(l, 2)
		}
		abierta := t.AbiertaAt
		out = append(out, []string{csvexcel.Texto(t.Sucursal), csvexcel.FechaCsv(&abierta), csvexcel.Texto(t.AbiertaPor),
			csvexcel.FechaCsv(t.CerradaAt), csvexcel.TextoCsv(t.CerradaPor), dif, libros, "", ""})
	}
	// Los ajustes del mes, como los asienta asientosDeCaja.
	rs, err = s.lectura.Query(ctx, `
		SELECT x.fecha, x.sucursal, x.concepto, x.monto FROM (
		  SELECT m.asentado_at AS fecha, coalesce(b.name, '') AS sucursal, 'Llegó con el mes del turno cerrado' AS concepto, -sum(m.monto)::float8 AS monto
		  FROM cash_movements m JOIN cash_sessions s ON s.id = m.session_id LEFT JOIN branches b ON b.id = s.branch_id
		  WHERE m.asentado_at >= $1 AND m.asentado_at <= $2 AND s.estado = 'cerrada' AND s.contado IS NOT NULL
		    AND `+cuentaEnElArqueo+` AND `+llegoConElMesCerrado+`
		  GROUP BY s.id, m.asentado_at, b.name
		  UNION ALL
		  SELECT coalesce(m.asentado_at, m.created_at), coalesce(b.name, ''), 'Salió antes de contar y llegó después', -sum(m.monto)::float8
		  FROM cash_movements m JOIN cash_sessions s ON s.id = m.session_id LEFT JOIN branches b ON b.id = s.branch_id
		  WHERE coalesce(m.asentado_at, m.created_at) >= $1 AND coalesce(m.asentado_at, m.created_at) <= $2
		    AND s.estado = 'cerrada' AND s.contado IS NOT NULL AND `+salioAntesDelArqueo+`
		  GROUP BY s.id, coalesce(m.asentado_at, m.created_at), b.name
		) x ORDER BY x.fecha, x.sucursal`, desde, hasta)
	if err != nil {
		return "", err
	}
	var fecha time.Time
	var sucursal, concepto string
	if _, err := pgx.ForEachRow(rs, []any{&fecha, &sucursal, &concepto, &dif}, func() error {
		dif = jsmath.Redondear2(dif)
		if math.Abs(dif) < toleranciaAsiento {
			return nil
		}
		sumaLibros += dif
		out = append(out, []string{csvexcel.Texto(sucursal), "", "", "", "", "", csvexcel.NumeroCsv(dif, 2),
			csvexcel.Texto("Ajuste: " + concepto), csvexcel.FechaCsv(&fecha)})
		return nil
	}); err != nil {
		return "", err
	}
	return csvexcel.ArmarCsv([]string{"Sucursal", "Abrió el", "Abrió", "Cerró el", "Cerró", "Sobrante o faltante", "En los libros", "Concepto", "Fecha del ajuste"},
		out, []string{csvexcel.Texto("Total"), "", "", "", "", csvexcel.NumeroCsv(jsmath.Redondear2(suma), 2), csvexcel.NumeroCsv(jsmath.Redondear2(sumaLibros), 2), "", ""}), nil
}

func nombreDe(m map[string]string, v string) string {
	if n, ok := m[v]; ok {
		return n
	}
	return v
}
