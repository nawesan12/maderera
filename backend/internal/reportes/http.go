package reportes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"mjbj/internal/api/reportesapi"
	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/documentos"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/pdf"
	"mjbj/internal/planilla"
	"mjbj/internal/plataforma"
	"mjbj/internal/reglas"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// API son las rutas de api/reportes.yaml.
type API struct {
	s       *Servicio
	interna plataforma.ConfigInterna
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, interna plataforma.ConfigInterna) *API {
	return &API{s: s, interna: interna}
}

var _ reportesapi.StrictServerInterface = (*API)(nil)

// respuesta escribe JSON o un archivo (el CSV como bytes: Next le pone sus
// cabeceras; el PDF con las suyas).
type respuesta struct {
	v      any
	datos  []byte
	tipo   string
	nombre string
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	if o.tipo != "" {
		w.Header().Set("Content-Type", o.tipo)
		w.Header().Set("Content-Disposition", `attachment; filename="`+o.nombre+`"`)
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusOK)
		_, err := bytes.NewReader(o.datos).WriteTo(w)
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func ok(v any) respuesta { return respuesta{v: v} }
func csv(nombre, texto string) respuesta {
	return respuesta{datos: []byte(texto), tipo: "application/octet-stream", nombre: nombre}
}

// exportar es el CSV de lo que se le manda al estudio, o el mismo en Excel
// con ?formato=xlsx (repasada contable, entrega A): sale del CSV, así las
// dos salidas dicen lo mismo.
func exportar(nombre, texto, formato, hoja string) (respuesta, error) {
	if formato != "xlsx" {
		return csv(nombre, texto), nil
	}
	b, err := planilla.XlsxDesdeCsv(texto, hoja)
	return respuesta{datos: b, tipo: "application/octet-stream",
		nombre: strings.TrimSuffix(nombre, ".csv") + ".xlsx"}, err
}

func pdfDe(nombre string, b []byte) respuesta {
	return respuesta{datos: b, tipo: "application/pdf", nombre: nombre}
}

func (o respuesta) VisitAsientosDelPeriodoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitAsientosCsvResponse(w http.ResponseWriter) error        { return o.escribir(w) }
func (o respuesta) VisitPaqueteDelMesResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitDeudoresCsvResponse(w http.ResponseWriter) error        { return o.escribir(w) }
func (o respuesta) VisitCuentasAPagarCsvResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitPendientesDelCierreResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitResumenDelMesResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitActividadRecienteResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitMetricasDelResumenResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitPendientesDelRolResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitNumerosDelDuenoResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitCobranzasDelPeriodoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitStockParaReponerResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitInicioVentasPorSucursalResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitReporteDeReposicionResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitReporteDeReposicionArchivoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitReporteDeVentasResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitReporteDeVentasArchivoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitVentasPorMesResponse(w http.ResponseWriter) error { return o.escribir(w) }

func pantalla(ctx context.Context, ruta string) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra(ruta)...)
}

func texto[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// --- el reporte de ventas ---

func (a *API) periodo(p *reportesapi.Periodo) Periodo {
	return ResolverPeriodo(LeerPeriodo(texto(p)), a.s.ahora())
}

// filtrosDe son los filtros de la pantalla; al contador, solo lo facturado
// entero (Filtros.SoloFacturadas): nunca ve el circuito B.
func filtrosDe(ses *auth.Sesion, rubro, sucursal string) Filtros {
	return Filtros{Rubro: rubro, Sucursal: sucursal, SoloFacturadas: roles.EsContador(ses.RolStaff)}
}

func (a *API) ReporteDeVentas(ctx context.Context, r reportesapi.ReporteDeVentasRequestObject) (reportesapi.ReporteDeVentasResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/reportes")
	if err != nil {
		return nil, err
	}
	v, err := a.s.ReporteDeVentas(ctx, texto(r.Params.Corte), a.periodo(r.Params.Periodo), filtrosDe(ses, texto(r.Params.Rubro), texto(r.Params.Sucursal)))
	return ok(v), err
}

func (a *API) VentasPorMes(ctx context.Context, r reportesapi.VentasPorMesRequestObject) (reportesapi.VentasPorMesResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/reportes")
	if err != nil {
		return nil, err
	}
	meses := 6
	if r.Params.Meses != nil {
		meses = *r.Params.Meses
	}
	v, err := a.s.VentasPorMes(ctx, a.periodo(r.Params.Periodo), filtrosDe(ses, texto(r.Params.Rubro), texto(r.Params.Sucursal)), meses)
	return ok(v), err
}

// ReporteDeVentasArchivo es app/admin/reportes/exportar: el CSV para
// trabajar o el PDF para mandar, de la misma consulta y el mismo filtro.
func (a *API) ReporteDeVentasArchivo(ctx context.Context, r reportesapi.ReporteDeVentasArchivoRequestObject) (reportesapi.ReporteDeVentasArchivoResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/reportes")
	if err != nil {
		return nil, err
	}
	corte := LeerCorte(texto(r.Params.Corte))
	p := a.periodo(r.Params.Periodo)
	rubro, sucursal := texto(r.Params.Rubro), texto(r.Params.Sucursal)
	rep, err := a.s.ReporteDeVentas(ctx, corte, p, filtrosDe(ses, rubro, sucursal))
	if err != nil {
		return nil, err
	}
	filas, t := rep.Filas, rep.Totales
	nombre := "ventas-" + corte + "-" + ClaveDelArchivo(p)
	// En planilla de Excel también, como lo que se le manda al estudio: el
	// CSV pedía saber importarlo (panel sin objeciones, 17/12/2026).
	if f := texto(r.Params.Formato); f != "pdf" {
		return exportar(nombre+".csv", CsvReporteDeVentas(corte, filas, t), f, "Ventas")
	}
	emisor, err := documentos.EmisorDe(ctx, a.s.pool)
	if err != nil {
		return nil, err
	}
	d := pdf.DatosReporteVentas{Titulo: EtiquetaDeCorte(corte), Periodo: p.Etiqueta, Filtros: FiltrosDelPdf(rubro, sucursal), Emisor: emisor,
		Filas: make([]pdf.FilaDeReporte, len(filas)),
		Totales: &pdf.TotalesDelReporte{Total: t.Total, NetoVenta: t.NetoVenta, NetoCosteado: t.NetoCosteado, Costo: t.Costo,
			LineasSinCosto: t.LineasSinCosto, Manuales: t.Manuales, ManualesConIva: t.ManualesConIva}}
	for i, f := range filas {
		d.Filas[i] = pdf.FilaDeReporte{Clave: f.Clave, Etiqueta: f.Etiqueta, Detalle: f.Detalle, Cantidad: f.Cantidad, Total: f.Total,
			NetoVenta: f.NetoVenta, Costo: f.Costo, LineasSinCosto: f.LineasSinCosto, NetoCosteado: f.NetoCosteado}
	}
	b, err := pdf.ReporteDeVentas(d, a.s.ahora())
	if err != nil {
		return nil, err
	}
	return pdfDe(nombre+".pdf", b), nil
}

// CobranzasDelPeriodo: los recibos y los cobros en línea del período, para
// quien entra a /admin/pagos.
func (a *API) CobranzasDelPeriodo(ctx context.Context, r reportesapi.CobranzasDelPeriodoRequestObject) (reportesapi.CobranzasDelPeriodoResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/pagos"); err != nil {
		return nil, err
	}
	limite, desplazamiento := 30, 0
	if r.Params.Limite != nil {
		limite = *r.Params.Limite
	}
	if r.Params.Desplazamiento != nil {
		desplazamiento = *r.Params.Desplazamiento
	}
	v, err := a.s.Cobranzas(ctx, a.periodo(r.Params.Periodo), limite, desplazamiento)
	return ok(v), err
}

// --- la reposición ---

func numeroDe[T ~string](p *T) float64 {
	n := jsmath.Numero(texto(p))
	if n != n {
		return 0
	}
	return n
}

func opcionesDeReposicion(dias *reportesapi.Dias, objetivo *reportesapi.Objetivo, cat *reportesapi.Categoria,
	rubro *reportesapi.RubroProducto, sucursal *reportesapi.SucursalSlug) OpcionesDeReposicion {
	return OpcionesDeReposicion{DiasDelPeriodo: LeerDias(numeroDe(dias)), CoberturaObjetivo: LeerObjetivo(numeroDe(objetivo)),
		Categoria: texto(cat), Rubro: texto(rubro), Sucursal: texto(sucursal)}
}

// La reposición es para comprar y mezcla lo vendido de los dos circuitos:
// tiene su clave en roles.Acceso, sin el contador.
func (a *API) ReporteDeReposicion(ctx context.Context, r reportesapi.ReporteDeReposicionRequestObject) (reportesapi.ReporteDeReposicionResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/reportes/reposicion"); err != nil {
		return nil, err
	}
	q := r.Params
	v, err := a.s.Reposicion(ctx, opcionesDeReposicion(q.Dias, q.Objetivo, q.Cat, q.Rubro, q.Sucursal))
	if err != nil {
		return nil, err
	}
	limite, desplazamiento := 30, 0
	if q.Limite != nil {
		limite = *q.Limite
	}
	if q.Desplazamiento != nil {
		desplazamiento = *q.Desplazamiento
	}
	return ok(PantallaReposicion(v, texto(q.Busqueda), limite, desplazamiento)), nil
}

// ReporteDeReposicionArchivo es app/admin/reportes/reposicion/exportar. El
// nombre del archivo lleva los días que se usaron de verdad (el TS ponía los
// de la URL aunque no fueran 30, 60 o 90).
func (a *API) ReporteDeReposicionArchivo(ctx context.Context, r reportesapi.ReporteDeReposicionArchivoRequestObject) (reportesapi.ReporteDeReposicionArchivoResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/reportes/reposicion"); err != nil {
		return nil, err
	}
	q := r.Params
	o := opcionesDeReposicion(q.Dias, q.Objetivo, q.Cat, q.Rubro, q.Sucursal)
	rep, err := a.s.Reposicion(ctx, o)
	if err != nil {
		return nil, err
	}
	nombre := "reposicion-" + jsmath.Texto(o.DiasDelPeriodo) + "dias"
	if f := texto(q.Formato); f != "pdf" {
		return exportar(nombre+".csv", CsvReposicionPorSucursal(rep), f, "Reposición")
	}
	d := pdf.ReporteDeReposicion{DiasDelPeriodo: rep.DiasDelPeriodo, CoberturaObjetivo: rep.CoberturaObjetivo,
		Filas: make([]pdf.FilaDeReposicion, len(rep.Filas))}
	for i, f := range rep.Filas {
		d.Filas[i] = pdf.FilaDeReposicion{Producto: f.Producto, Medida: f.Medida, Rubro: f.Rubro, DisponibleCentral: f.DisponibleCentral,
			DisponibleAserradero: f.DisponibleAserradero, Vendido: f.Vendido, Sugerido: f.Sugerido}
	}
	b, err := pdf.Reposicion(d, a.s.ahora())
	if err != nil {
		return nil, err
	}
	return pdfDe(nombre+".pdf", b), nil
}

// --- el cierre del mes ---

func (a *API) mes(p *reportesapi.Mes) PeriodoMensual {
	return PeriodoDelCierre(texto(p), a.s.ahora())
}

func (a *API) AsientosDelPeriodo(ctx context.Context, r reportesapi.AsientosDelPeriodoRequestObject) (reportesapi.AsientosDelPeriodoResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	p := a.mes(r.Params.Periodo)
	v, _, err := a.s.AsientosDelMes(ctx, p)
	circuito := texto(r.Params.Circuito)
	if roles.EsContador(ses.RolStaff) {
		circuito = "blanco"
	}
	return ok(DelCircuito(v, circuito)), err
}

// soloDelDueno son los avisos del cierre que hablan del circuito B: el
// contador no los ve (repasada contable, 25/11).
var soloDelDueno = map[string]bool{"pagos-b": true, "retenciones-b": true, "banco-b": true,
	"b-facturadas-despues": true, "recibos-partidos": true, "mes-cerrado-distinto-b": true,
	"ajuste-iva-resultado-b": true}

// exportado anota en la bitácora un archivo que sale para el estudio: solo
// quedaban los libros IVA y no lo demás (recorrido, M4-107).
func (a *API) exportado(ctx context.Context, ses *auth.Sesion, entidad, que string) {
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaExportar, entidad, "", "Exportó "+que, nil)
}

func (a *API) AsientosCsv(ctx context.Context, r reportesapi.AsientosCsvRequestObject) (reportesapi.AsientosCsvResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	p := a.mes(r.Params.Periodo)
	v, _, err := a.s.AsientosDelMes(ctx, p)
	if err != nil {
		return nil, err
	}
	// El del circuito B es otro archivo, con la B en el nombre: que nadie
	// le mande al estudio el equivocado.
	if circuito := texto(r.Params.Circuito); circuito == CircuitoNegro {
		if roles.EsContador(ses.RolStaff) {
			return nil, plataforma.NuevoProblema(http.StatusForbidden, "Tu usuario no tiene permiso para esto.")
		}
		a.exportado(ctx, ses, "cierre", "los asientos B de "+p.Clave)
		return exportar("asientos-B-"+p.Clave+".csv", CsvAsientos(v, CircuitoNegro), texto(r.Params.Formato), "Asientos B "+p.Clave)
	}
	a.exportado(ctx, ses, "cierre", "los asientos de "+p.Clave)
	return exportar("asientos-"+p.Clave+".csv", CsvAsientos(v, "blanco"), texto(r.Params.Formato), "Asientos "+p.Clave)
}

// PaqueteDelMes es el .zip del mes para el contador (casos de la dueña, 20).
// Lo baja el admin o el contador, y sale igual para los dos: lo del estudio.
func (a *API) PaqueteDelMes(ctx context.Context, r reportesapi.PaqueteDelMesRequestObject) (reportesapi.PaqueteDelMesResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	p := a.mes(r.Params.Periodo)
	b, armadoHoy, err := a.s.PaqueteDelMesConMarca(ctx, p)
	if err != nil {
		return nil, err
	}
	// El de un mes cerrado sin paquete guardado lo dice también en el nombre.
	nombre := "mes-" + p.Clave + "-para-el-contador.zip"
	if armadoHoy {
		nombre = "mes-" + p.Clave + "-para-el-contador-armado-con-la-version-actual.zip"
	}
	a.exportado(ctx, ses, "cierre", "el paquete del mes de "+p.Clave)
	return respuesta{datos: b, tipo: "application/zip", nombre: nombre}, nil
}

func (a *API) PendientesDelCierre(ctx context.Context, r reportesapi.PendientesDelCierreRequestObject) (reportesapi.PendientesDelCierreResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	p := a.mes(r.Params.Periodo)
	v, err := a.s.PendientesDelCierre(ctx, p.Desde, p.Hasta)
	if err != nil {
		return nil, err
	}
	if roles.EsContador(ses.RolStaff) {
		blancos := v[:0]
		for _, x := range v {
			if !soloDelDueno[x.Clave] {
				blancos = append(blancos, x)
			}
		}
		v = blancos
	}
	// La palabra del circuito sin factura la pone la regla (H167).
	if regla, _ := reglas.Valor(ctx, a.s.pool, reglas.EtiquetaDelCircuito); regla != "b" {
		for i := range v {
			v[i].Titulo = reglas.EnElTexto(v[i].Titulo, regla)
			v[i].Detalle = reglas.EnElTexto(v[i].Detalle, regla)
		}
	}
	return ok(v), nil
}

func (a *API) ResumenDelMes(ctx context.Context, r reportesapi.ResumenDelMesRequestObject) (reportesapi.ResumenDelMesResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	p := a.mes(r.Params.Periodo)
	v, err := a.s.ResumenDelMes(ctx, p.Desde, p.Hasta)
	if err != nil {
		return nil, err
	}
	// Lo vendido, el resultado, los gastos B y las tarjetas mezclan los dos
	// circuitos: al contador le llega solo lo del estudio.
	if roles.EsContador(ses.RolStaff) {
		v.Vendido, v.GastosB, v.TarjetasSinLiquidar = VendidoDelMes{}, Totales{}, 0
		v.Cerrado, err = a.s.EstadoDelMes(ctx, p.Clave)
		return ok(v), err
	}
	v.Resultado, err = a.s.ResultadoDelMes(ctx, p)
	if err != nil {
		return nil, err
	}
	v.Cerrado, err = a.s.EstadoDelMes(ctx, p.Clave)
	return ok(v), err
}

func (o respuesta) VisitCerrarElMesResponse(w http.ResponseWriter) error { return o.escribir(w) }

func (a *API) CerrarElMes(ctx context.Context, r reportesapi.CerrarElMesRequestObject) (reportesapi.CerrarElMesResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	// Reabrir un mes cambia lo que el estudio ya tiene: pide por qué (mes
	// simulado, M2S1-056), y queda en la bitácora.
	motivo := ""
	if r.Body.Motivo != nil {
		motivo = strings.TrimSpace(*r.Body.Motivo)
	}
	// Reabre solo el admin: el contador cierra (repasada contable, 25/11).
	if !r.Body.Cerrado && ses.Tiene(sqlc.StaffRoleContador) {
		return nil, plataforma.NuevoProblema(http.StatusForbidden, "Un mes cerrado lo reabre la administración.")
	}
	if !r.Body.Cerrado && motivo == "" {
		return nil, plataforma.Invalido(map[string]string{"motivo": "Escribí por qué se reabre el mes."})
	}
	v, err := a.s.CerrarElMes(ctx, r.Body.Periodo, r.Body.Cerrado, ses.UserID, ses.Nombre)
	if err != nil {
		return nil, err
	}
	texto := "Cerró " + plataforma.NombreDelMes(r.Body.Periodo)
	if !r.Body.Cerrado {
		texto = "Reabrió " + plataforma.NombreDelMes(r.Body.Periodo) + ": " + motivo
	}
	var detalle map[string]any
	if motivo != "" {
		detalle = map[string]any{"motivo": motivo}
	}
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaEditar, "cierre", r.Body.Periodo, texto, detalle)
	return ok(v), nil
}

// --- el inicio del panel ---

// numerosDelNegocio: las métricas las ve solo el admin (la pantalla las
// esconde al resto: hay facturación y lo que falta cobrar).
func numerosDelNegocio(ctx context.Context) error {
	_, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin)
	return err
}

func (a *API) MetricasDelResumen(ctx context.Context, r reportesapi.MetricasDelResumenRequestObject) (reportesapi.MetricasDelResumenResponseObject, error) {
	if err := numerosDelNegocio(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.MetricasDelResumen(ctx, a.periodo(r.Params.Periodo))
	return ok(v), err
}

func (o respuesta) VisitVentasDelDuenoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// VentasDelDueno: hoy, la semana y el mes, por sucursal y vendedor. Solo el
// admin, como el resto de los números del inicio.
func (a *API) VentasDelDueno(ctx context.Context, _ reportesapi.VentasDelDuenoRequestObject) (reportesapi.VentasDelDuenoResponseObject, error) {
	if err := numerosDelNegocio(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.VentasDelDueno(ctx, a.s.ahora())
	return ok(v), err
}

// NumerosDelDueno: me deben, debo, cheques, plata y ganancia. Solo el admin.
func (a *API) NumerosDelDueno(ctx context.Context, _ reportesapi.NumerosDelDuenoRequestObject) (reportesapi.NumerosDelDuenoResponseObject, error) {
	if err := numerosDelNegocio(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.NumerosDelDueno(ctx)
	return ok(v), err
}

func (o respuesta) VisitCargarSaldoDelBancoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// CargarSaldoDelBanco: lo que dice el banco ahora, desde la tarjeta «Plata
// hoy» del inicio (mes simulado, M2S1-027). Solo el admin; queda en la
// bitácora con el saldo que el sistema llevaba hasta ese momento.
func (a *API) CargarSaldoDelBanco(ctx context.Context, r reportesapi.CargarSaldoDelBancoRequestObject) (reportesapi.CargarSaldoDelBancoResponseObject, error) {
	ses, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	antes, err := a.s.PlataHoy(ctx, a.s.ahora())
	if err != nil {
		return nil, err
	}
	v, err := a.s.CargarSaldoDelBanco(ctx, r.Body.Monto, ses.UserID)
	if err != nil {
		return nil, err
	}
	detalle := map[string]any{"despues": jsmath.Redondear2(r.Body.Monto)}
	if antes.BancoSaldo != nil {
		detalle["antes"] = *antes.BancoSaldo
	}
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaEditar, "banco", "",
		"Cargó el saldo del banco: "+formato.Importe(r.Body.Monto), detalle)
	return ok(v), nil
}

func (o respuesta) VisitEstadoDelSistemaResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitReintentarTrabajoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// EstadoDelSistema: /admin/sistema, a donde lleva el aviso de un trabajo
// fallido (M2S2-061).
func (a *API) EstadoDelSistema(ctx context.Context, _ reportesapi.EstadoDelSistemaRequestObject) (reportesapi.EstadoDelSistemaResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/sistema"); err != nil {
		return nil, err
	}
	v, err := a.s.Sistema(ctx)
	return ok(v), err
}

// ReintentarTrabajo vuelve a poner en la cola un trabajo fallido; queda en
// la bitácora.
func (a *API) ReintentarTrabajo(ctx context.Context, r reportesapi.ReintentarTrabajoRequestObject) (reportesapi.ReintentarTrabajoResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/sistema")
	if err != nil {
		return nil, err
	}
	hecho, err := a.s.ReintentarTrabajo(ctx, r.Id.String())
	if err != nil {
		return nil, err
	}
	if !hecho {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Ese trabajo ya no está fallido.")
	}
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaEditar, "trabajo", r.Id.String(), "Volvió a intentar un trabajo automático", nil)
	return ok(map[string]string{"ok": "Vuelve a la cola."}), nil
}

func (a *API) InicioVentasPorSucursal(ctx context.Context, _ reportesapi.InicioVentasPorSucursalRequestObject) (reportesapi.InicioVentasPorSucursalResponseObject, error) {
	if err := numerosDelNegocio(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.VentasPorSucursal(ctx)
	return ok(v), err
}

func (a *API) StockParaReponer(ctx context.Context, r reportesapi.StockParaReponerRequestObject) (reportesapi.StockParaReponerResponseObject, error) {
	if err := numerosDelNegocio(ctx); err != nil {
		return nil, err
	}
	limite := 5
	if r.Params.Limite != nil {
		limite = *r.Params.Limite
	}
	v, err := a.s.StockParaReponer(ctx, limite)
	return ok(v), err
}

func (a *API) ActividadReciente(ctx context.Context, _ reportesapi.ActividadRecienteRequestObject) (reportesapi.ActividadRecienteResponseObject, error) {
	if err := numerosDelNegocio(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.ActividadReciente(ctx)
	return ok(v), err
}

// PendientesDelRol: el de la sesión, o —solo con el secreto interno— el del
// rol pedido (la tarea del parte del día corre sin nadie logueado).
func (a *API) PendientesDelRol(ctx context.Context, r reportesapi.PendientesDelRolRequestObject) (reportesapi.PendientesDelRolResponseObject, error) {
	if r.Params.Rol != nil && a.interna.EsInterno(plataforma.PedidoDe(ctx)) {
		v, err := a.s.PendientesDelRol(ctx, sqlc.StaffRole(*r.Params.Rol))
		return ok(v), err
	}
	// Cualquier rol del personal: la campana está en todas las pantallas, y
	// el aserradero (que no abre /admin) recibía un 403 en cada una (mes 23).
	// Cada renglón ya se acota a lo que el rol puede abrir.
	ses, err := auth.ExigirStaff(ctx)
	if err != nil {
		return nil, err
	}
	if ses.RolStaff == nil {
		return ok([]Pendiente{}), nil
	}
	v, err := a.s.PendientesDelRol(ctx, *ses.RolStaff)
	return ok(v), err
}

// ArchivoDelDia es «deudores-2026-11-26.csv» con el día de acá: a las 22:15
// la fecha UTC ya era la de mañana y el mismo listado salía con otro nombre
// que el de /admin/cierre (mes simulado, M2S2-103 y M2S3-082).
func ArchivoDelDia(prefijo string, ahora time.Time) string {
	return prefijo + "-" + ahora.In(Argentina).Format("2006-01-02") + ".csv"
}

// DeudoresCsv y CuentasAPagarCsv: los listados del contador. Solo el admin.
func (a *API) DeudoresCsv(ctx context.Context, r reportesapi.DeudoresCsvRequestObject) (reportesapi.DeudoresCsvResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	ahora := a.s.ahora()
	v, err := a.s.CsvDeudores(ctx, ahora, roles.EsContador(ses.RolStaff))
	if err != nil {
		return nil, err
	}
	a.exportado(ctx, ses, "cierre", "los deudores")
	return exportar(ArchivoDelDia("deudores", ahora), v, texto(r.Params.Formato), "Deudores")
}

func (a *API) CuentasAPagarCsv(ctx context.Context, r reportesapi.CuentasAPagarCsvRequestObject) (reportesapi.CuentasAPagarCsvResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/cierre")
	if err != nil {
		return nil, err
	}
	ahora := a.s.ahora()
	v, err := a.s.CsvCuentasAPagar(ctx, ahora)
	if err != nil {
		return nil, err
	}
	a.exportado(ctx, ses, "cierre", "las cuentas a pagar")
	return exportar(ArchivoDelDia("cuentas-a-pagar", ahora), v, texto(r.Params.Formato), "Cuentas a pagar")
}

// CargarLiquidacion anota lo que liquidó la tarjeta (M2S1-058): la fecha es
// el día argentino de la acreditación.
func (a *API) CargarLiquidacion(ctx context.Context, r reportesapi.CargarLiquidacionRequestObject) (reportesapi.CargarLiquidacionResponseObject, error) {
	// La liquidación de la tarjeta es de los dos circuitos: la carga el admin.
	ses, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	dia, err := time.ParseInLocation("2006-01-02", r.Body.Fecha, Argentina)
	if err != nil {
		return nil, plataforma.Invalido(map[string]string{"fecha": "Elegí la fecha de la liquidación."})
	}
	l := Liquidacion{Fecha: dia.Add(12 * time.Hour), Bruto: r.Body.Bruto, Comision: r.Body.Comision}
	if r.Body.Referencia != nil {
		l.Referencia = strings.TrimSpace(*r.Body.Referencia)
	}
	if r.Body.Circuito != nil {
		l.Circuito = string(*r.Body.Circuito)
	}
	if err := a.s.CargarLiquidacion(ctx, l, ses.UserID); err != nil {
		return nil, err
	}
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaCrear, "cierre", "",
		"Liquidación de tarjetas del "+dia.Format("02/01/2006")+": "+formato.Importe(l.Bruto)+", comisión "+formato.Importe(l.Comision), nil)
	return reportesapi.CargarLiquidacion204Response{}, nil
}
