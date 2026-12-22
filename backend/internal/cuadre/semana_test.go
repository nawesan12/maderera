package cuadre

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/caja"
	"mjbj/internal/checkout"
	"mjbj/internal/cobros"
	"mjbj/internal/compras"
	"mjbj/internal/entregas"
	"mjbj/internal/facturacion"
	"mjbj/internal/fiscal/simulador"
	"mjbj/internal/mostrador"
	"mjbj/internal/pagos"
	"mjbj/internal/pedidos"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/reglas"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
	"mjbj/internal/stock"
	"mjbj/internal/ventas"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

const cuitEmisor = "30589445259"

// semana es la maderera de la prueba: la base, los servicios como los arma
// cmd/mjbj y las personas que la atienden.
type semana struct {
	pool *pgxpool.Pool
	ctx  context.Context

	mos  *mostrador.Servicio
	fac  *facturacion.Servicio
	cob  *cobros.Servicio
	com  *compras.Servicio
	sto  *stock.Servicio
	ped  *pedidos.Servicio
	ent  *entregas.Servicio
	tie  *checkout.Servicio
	pag  *pagos.Servicio
	rep  *reportes.Servicio
	pan  *caja.Panel
	sim  *simulador.Simulador
	auth *auth.Servicio

	admin, ana, beto *auth.Sesion // la dueña y dos vendedores

	central, aserradero string
	placa, tornillo     string // variantes
	general             string // lista
	sur, gomez, obra    string // clientes: Constructora Sur (RI), Gómez (CF con cuenta), Obra Norte (RI)
	proveedor           string
}

var claves atomic.Int64

func clave() string {
	return fmt.Sprintf("c0ad7e00-0000-4000-8000-%012d", claves.Add(1))
}

func (s *semana) id(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := s.pool.QueryRow(s.ctx, sql, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (s *semana) num(t *testing.T, sql string, args ...any) float64 {
	t.Helper()
	var f float64
	if err := s.pool.QueryRow(s.ctx, sql, args...).Scan(&f); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return f
}

func (s *semana) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.pool.Exec(s.ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (s *semana) persona(t *testing.T, correo, nombre string, rol sqlc.StaffRole) *auth.Sesion {
	t.Helper()
	if _, err := s.auth.AltaDeStaff(s.ctx, correo, "una clave larga de prueba", nombre, rol); err != nil {
		fallo(t, err)
	}
	r := rol
	return &auth.Sesion{UserID: s.id(t, `select id from "user" where email = $1`, correo), Nombre: nombre, Correo: correo,
		Rol: sqlc.UserRoleStaff, RolStaff: &r}
}

// mapa pasa un literal por JSON, como lo recibe el handler.
func mapa(t *testing.T, v any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(v)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		fallo(t, err)
	}
	return m
}

func partes(t *testing.T, v ...map[string]any) string {
	t.Helper()
	b, _ := json.Marshal(v)
	return string(b)
}

func cerca(a, b float64) bool { return math.Abs(a-b) < 0.011 }

func r2(x float64) float64 { return math.Round(x*100) / 100 }

func armarSemana(t *testing.T) *semana {
	t.Helper()
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := &semana{pool: pool, ctx: ctx}
	if err := reglas.Fijar(ctx, pool, reglas.LoteYCupon, "opcional"); err != nil {
		fallo(t, err)
	}
	s.sim = simulador.Nuevo()
	t.Cleanup(s.sim.Cerrar)
	cert, claveP, err := simulador.CertificadoDePrueba(cuitEmisor)
	if err != nil {
		fallo(t, err)
	}
	vars := map[string]string{"ARCA_CUIT": cuitEmisor, "ARCA_CERTIFICADO": cert, "ARCA_CLAVE_PRIVADA": claveP,
		"ARCA_URL_WSAA": s.sim.URLWsaa(), "ARCA_URL_WSFE": s.sim.URLWsfe(), "ARCA_AMBIENTE": "produccion"}
	s.fac = facturacion.Nuevo(pool, silencio).ConEntorno(func(k string) string { return vars[k] })
	s.auth = auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-del-cuadre-de-32-caracteres", URL: "http://localhost"}, pool)
	s.mos = mostrador.Nuevo(pool, silencio).ConClaveDeCola("secreto-de-prueba-del-cuadre-de-32-caracteres").ConFacturacion(s.fac)
	s.cob = cobros.Nuevo(pool, silencio)
	s.com = compras.Nuevo(pool, silencio)
	s.sto = stock.Nuevo(pool, silencio)
	s.ped = pedidos.Nuevo(pool, silencio)
	s.ent = entregas.Nuevo(pool, silencio)
	s.tie = checkout.Nuevo(pool, silencio)
	s.pag = pagos.Nuevo(pool, pagos.Config{Proveedor: "demo"}, silencio)
	s.rep = reportes.Nuevo(pool, silencio)
	s.pan = caja.NuevoPanel(pool, silencio)

	if _, err := s.fac.ObtenerEmisor(ctx); err != nil {
		fallo(t, err)
	}
	s.exec(t, `UPDATE configuracion_fiscal SET cuit = $1, condicion_iva = 'responsable_inscripto', ingresos_brutos = '901-123456-7', inicio_actividades = '1981-03-01'`, cuitEmisor)
	s.exec(t, `INSERT INTO puntos_venta (numero, nombre, numero_inicial) VALUES (3, 'Mostrador', 0)`)

	// El catálogo y las sucursales son el punto de partida, no la semana.
	s.central = s.id(t, `insert into branches (slug, name, sort_order, fondo_base) values ('casa-central', 'Casa Central', 1, 20000) returning id`)
	s.aserradero = s.id(t, `insert into branches (slug, name, sort_order, fondo_base) values ('aserradero', 'Aserradero', 2, 10000) returning id`)
	cat := s.id(t, `insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`)
	her := s.id(t, `insert into categories (slug, name, description) values ('herrajes', 'Herrajes', '') returning id`)
	pp := s.id(t, `insert into products (slug, name, category_id, description, unit, alicuota_iva) values ('fenolico', 'Fenólico', $1, '', 'placa', 21) returning id`, cat)
	pt := s.id(t, `insert into products (slug, name, category_id, description, unit, alicuota_iva) values ('tornillo', 'Tornillo', $1, '', 'unidad', 21) returning id`, her)
	s.placa = s.id(t, `insert into product_variants (product_id, sku, label) values ($1, 'FEN18', '18 mm') returning id`, pp)
	s.tornillo = s.id(t, `insert into product_variants (product_id, sku, label) values ($1, 'TOR640', '6x40') returning id`, pt)
	s.general = s.id(t, `insert into price_lists (name, slug, is_default) values ('General', 'general', true) returning id`)
	s.exec(t, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 48400), ($1, $3, 242)`, s.general, s.placa, s.tornillo)
	s.exec(t, `insert into inventory (variant_id, branch_id, qty) values ($1, $3, 0), ($2, $3, 0), ($1, $4, 0), ($2, $4, 0)`, s.placa, s.tornillo, s.central, s.aserradero)
	s.sur = s.id(t, `insert into customers (nombre, razon_social, cuit, condicion_iva, limite_credito) values ('Constructora Sur', 'Constructora Sur S.A.', '30712345671', 'responsable_inscripto', 5000000) returning id`)
	s.obra = s.id(t, `insert into customers (nombre, razon_social, cuit, condicion_iva, limite_credito) values ('Obra Norte', 'Obra Norte S.R.L.', '30698765433', 'responsable_inscripto', 5000000) returning id`)
	s.gomez = s.id(t, `insert into customers (nombre, telefono, limite_credito) values ('Ana Gómez', '2235550101', 1000000) returning id`)
	s.proveedor = s.id(t, `insert into suppliers (nombre, cuit, condicion_iva) values ('Tableros del Sur', '30711112223', 'responsable_inscripto') returning id`)
	// El 5 % por efectivo, como lo tiene la maderera.
	s.exec(t, `insert into payment_discounts (medio, desde_monto, porcentaje, etiqueta) values ('efectivo', 0, 5, 'Contado -5%')`)

	s.admin = s.persona(t, "duena@cuadre.test", "Marta", sqlc.StaffRoleAdmin)
	s.ana = s.persona(t, "ana@cuadre.test", "Ana", sqlc.StaffRoleVendedor)
	s.beto = s.persona(t, "beto@cuadre.test", "Beto", sqlc.StaffRoleVendedor)
	return s
}

// venta es una venta del mostrador como la manda la pantalla: Cobrar y,
// si es con comprobante fiscal, el comprobante después (app/mostrador/actions.ts).
type venta struct {
	numero, pedido, factura string
	total                   float64
	lineas                  []ventas.LineaDeVenta
}

func (s *semana) vender(t *testing.T, quien *auth.Sesion, v mostrador.VentaPedida) venta {
	t.Helper()
	v.Clave = clave()
	if v.BranchID == "" {
		v.BranchID = s.central
	}
	if v.ContactoNombre == "" {
		v.ContactoNombre = "Consumidor final"
	}
	r, err := s.mos.Cobrar(s.ctx, quien, v)
	if err != nil || !r.Ok {
		t.Fatalf("venta: %v %+v", err, r)
	}
	out := venta{numero: r.Numero, pedido: r.OrderID, total: r.Total, lineas: r.Lineas}
	if v.Comprobante == "fiscal" {
		lineas := make([]facturacion.LineaDeVenta, len(r.Lineas))
		for i, l := range r.Lineas {
			lineas[i] = facturacion.LineaDeVenta{Descripcion: l.Descripcion, Unidad: l.Unidad, Cantidad: l.Cantidad, PrecioUnitario: l.PrecioUnitario}
		}
		f, err := s.fac.EmitirParaLaVenta(s.ctx, facturacion.PedidoDeComprobante{OrderID: r.OrderID, CustomerID: v.CustomerID,
			ReceptorNombre: v.ContactoNombre, Cuit: v.Cuit, Lineas: lineas, UsuarioID: quien.UserID})
		if err != nil || f.InvoiceID == nil || !f.Autorizado {
			t.Fatalf("comprobante de %s: %v %+v", r.Numero, err, f)
		}
		out.factura = *f.InvoiceID
	}
	return out
}

func (s *semana) placas(n float64) ventas.LineaDeVenta {
	p := s.placa
	return ventas.LineaDeVenta{VariantID: &p, Descripcion: "Fenólico 18 mm", Unidad: "placa", Cantidad: n, PrecioUnitario: 48400}
}

func (s *semana) tornillos(n float64) ventas.LineaDeVenta {
	p := s.tornillo
	return ventas.LineaDeVenta{VariantID: &p, Descripcion: "Tornillo 6x40", Unidad: "unidad", Cantidad: n, PrecioUnitario: 242}
}

func (s *semana) abrir(t *testing.T, quien *auth.Sesion, sucursal string, fondo float64, motivo string) string {
	t.Helper()
	if _, err := s.mos.AbrirCaja(s.ctx, quien, sucursal, fondo, motivo, "", false); err != nil {
		t.Fatalf("abrir caja: %v", err)
	}
	return s.id(t, `select id::text from cash_sessions where branch_id = $1 and estado = 'abierta'`, sucursal)
}

func (s *semana) esperadoDelTurno(t *testing.T, turno string) float64 {
	return s.num(t, `select coalesce(sum(monto), 0)::float8 from cash_movements where session_id = $1`, turno)
}

func ptr[T any](v T) *T { return &v }

func TestUnaSemanaDeLaMadereraCierra(t *testing.T) {
	s := armarSemana(t)
	ctx := s.ctx
	_ = strings.Contains
	_ = time.Now

	// ---- Lunes temprano: llega la mercadería del proveedor, con su factura.
	recepcion, err := s.com.CrearRecepcion(ctx, s.admin, mapa(t, map[string]any{"supplierId": s.proveedor, "branchId": s.central, "numeroRemito": "0001-00004511",
		"lineas": []any{
			map[string]any{"variantId": s.placa, "cantidad": 120, "costoUnitario": 25000, "alicuotaIva": 21},
			map[string]any{"variantId": s.tornillo, "cantidad": 2000, "costoUnitario": 80, "alicuotaIva": 21},
		}}))
	if err != nil {
		fallo(t, err)
	}
	if _, _, err := s.com.ConfirmarRecepcion(ctx, s.admin, recepcion); err != nil {
		fallo(t, err)
	}
	netoCompra := 120*25000.0 + 2000*80.0 // 3.160.000
	facturaCompra, _, err := s.com.CargarFactura(ctx, s.admin, mapa(t, map[string]any{"supplierId": s.proveedor, "tipo": "factura_a", "puntoVenta": 4, "numero": 4511,
		"fechaEmision": time.Now().In(reportes.Argentina).Format("2006-01-02"), "neto": netoCompra, "iva21": r2(netoCompra * 0.21), "iva105": 0, "iva27": 0, "exento": 0,
		"percepciones": 0, "receiptId": recepcion}))
	if err != nil {
		fallo(t, err)
	}

	// ---- Lunes: abre Casa Central con Ana.
	turno1 := s.abrir(t, s.ana, s.central, 20000, "")
	efectivo := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Comprobante: "fiscal", Lineas: []ventas.LineaDeVenta{s.placas(2)}})
	debito := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Debito, Comprobante: "fiscal", Lineas: []ventas.LineaDeVenta{s.placas(1), s.tornillos(100)}})
	transferencia := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Transferencia, Lineas: []ventas.LineaDeVenta{s.placas(3)}})
	partidoLineas := []ventas.LineaDeVenta{s.placas(2), s.tornillos(50)}
	totalPartido := ventas.TotalDeLaVenta(partidoLineas)
	partido := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Comprobante: "fiscal", Lineas: partidoLineas,
		Pagos: []ventas.PagoDeVenta{{Medio: ventas.Efectivo, Importe: 50000}, {Medio: ventas.Debito, Importe: r2(totalPartido - 50000)}}})
	sur := s.sur
	ctaSur := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.CuentaCorriente, Comprobante: "fiscal", CustomerID: &sur, ContactoNombre: "Constructora Sur",
		Lineas: []ventas.LineaDeVenta{s.placas(10), s.tornillos(400)}})
	t.Logf("lunes: efectivo %s %v, débito %s %v, transferencia %s %v, partido %s %v, cuenta %s %v",
		efectivo.numero, efectivo.total, debito.numero, debito.total, transferencia.numero, transferencia.total, partido.numero, partido.total, ctaSur.numero, ctaSur.total)

	// Antes de cerrar, el arqueo del mostrador, el panel de la caja y el
	// Inicio dicen lo mismo del cajón.
	s.cajaAbierta(t, turno1, r2(20000+efectivo.total+50000), r2(debito.total+totalPartido-50000))

	// A la caja fuerte, y el cierre con un faltante de $ 500.
	if _, err := s.mos.MovimientoDeCaja(ctx, s.ana, turno1, "retiro", 80000, "A la caja fuerte", ptr("caja_fuerte"), nil); err != nil {
		fallo(t, err)
	}
	esperado1 := s.esperadoDelTurno(t, turno1)
	if _, err := s.mos.CerrarCaja(ctx, s.ana, turno1, esperado1-500, "faltan 500", &esperado1); err != nil {
		fallo(t, err)
	}
	t.Logf("turno 1: esperado %v, contado %v", esperado1, esperado1-500)

	// ---- Martes: el camión lleva 30 placas y 500 tornillos al Aserradero.
	tr, err := s.sto.CrearTraslado(ctx, s.admin, stock.FormTraslado{OrigenID: s.central, DestinoID: s.aserradero, Nota: "Para la semana",
		Renglones: []stock.RenglonDeTraslado{{VariantID: s.placa, Cantidad: "30"}, {VariantID: s.tornillo, Cantidad: "500"}}})
	if err != nil {
		fallo(t, err)
	}
	if err := s.sto.RecibirTraslado(ctx, s.admin, tr.ID, stock.RecepcionDeTraslado{Renglones: []stock.RenglonDeTraslado{
		{VariantID: s.placa, Cantidad: "30"}, {VariantID: s.tornillo, Cantidad: "500"}}}); err != nil {
		fallo(t, err)
	}
	// Casa Central abre con lo que quedó; el Aserradero con su fondo.
	turno2 := s.abrir(t, s.ana, s.central, esperado1-500, "")
	turnoA := s.abrir(t, s.beto, s.aserradero, 10000, "")
	aserr := s.vender(t, s.beto, mostrador.VentaPedida{BranchID: s.aserradero, MedioPago: ventas.Efectivo, Comprobante: "fiscal", Lineas: []ventas.LineaDeVenta{s.placas(4), s.tornillos(200)}})
	aserrSinFactura := s.vender(t, s.beto, mostrador.VentaPedida{BranchID: s.aserradero, MedioPago: ventas.Efectivo, Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	// Gómez se lleva una placa a cuenta, sin factura.
	gomez := s.gomez
	ctaGomez := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.CuentaCorriente, CustomerID: &gomez, ContactoNombre: "Ana Gómez", Lineas: []ventas.LineaDeVenta{s.placas(1)}})

	// Vuelve la clienta del efectivo del lunes con una placa de más: nota de
	// crédito y la plata sale de la caja.
	renglon := s.id(t, `select id::text from invoice_items where invoice_id = $1 order by orden limit 1`, efectivo.factura)
	dev, err := s.fac.DevolucionParcial(ctx, s.ana.UserID, facturacion.PedidoDeDevolucion{InvoiceID: efectivo.factura, Clave: clave(),
		Destino: facturacion.DevolverPorCaja, Motivo: "Le sobró una", BranchID: s.central,
		Renglones: []facturacion.RenglonADevolver{{ItemID: renglon, Cantidad: 1, AlStock: true}}})
	if err != nil {
		fallo(t, err)
	}
	t.Logf("devolución: %+v", dev)

	// Obra Norte compra 6 placas en acopio con Factura A, por transferencia,
	// y retira 2.
	obra := s.obra
	acopio := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Transferencia, Comprobante: "fiscal", CustomerID: &obra, ContactoNombre: "Obra Norte",
		Acopio: true, Lineas: []ventas.LineaDeVenta{s.placas(6)}})
	renglonAcopio := s.id(t, `select id::text from order_items where order_id = $1 order by orden limit 1`, acopio.pedido)
	retirar := func(n float64) {
		t.Helper()
		if _, err := s.ent.CrearEntrega(ctx, s.ana, entregas.FormRemito{OrderID: acopio.pedido, Tipo: "retiro", ReceptorNombre: ptr("Capataz"), ReceptorDocumento: ptr("20111222"),
			Lineas: []entregas.LineaAEntregar{{OrderItemID: renglonAcopio, Cantidad: n}}}); err != nil {
			fallo(t, err)
		}
	}
	retirar(2)

	// Ana Gómez encarga 8 placas por teléfono y deja una seña de $ 100.000.
	sena, err := s.ped.CrearPresupuesto(ctx, s.ana, mapa(t, map[string]any{"customerId": s.gomez, "contactoNombre": "Ana Gómez", "branchId": s.central, "diasValidez": 7}),
		[]any{mapa(t, map[string]any{"variantId": s.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 8, "precioUnitario": 48400})}, true)
	if err != nil {
		fallo(t, err)
	}
	t.Logf("pedido con seña: %+v", sena)
	if _, err := s.cob.CobrarPedido(ctx, s.ana, sena.ID, partes(t, map[string]any{"medio": "efectivo", "importe": "100000"}), clave(), s.central); err != nil {
		fallo(t, err)
	}

	// A mitad de semana, la seña cobrada y el pedido sin entregar ni facturar.
	s.mitadDeSemana(t, sena.ID)

	// ---- Miércoles: cobranzas. Constructora Sur paga a cuenta con una
	// transferencia y un cheque; Gómez paga su placa con un cheque que
	// después rebota.
	if _, err := s.cob.CobrarACliente(ctx, s.admin, s.sur, "", "Pago a cuenta", partes(t,
		map[string]any{"medio": "transferencia", "importe": "300000", "referencia": "TR-881"},
		map[string]any{"medio": "cheque", "importe": "200000", "cheque": map[string]any{"numero": "00012345", "banco": "Nación", "fechaPago": time.Now().AddDate(0, 0, 20).Format("2006-01-02")}},
	), clave()); err != nil {
		fallo(t, err)
	}
	if _, err := s.cob.CobrarACliente(ctx, s.admin, s.gomez, "", "Pago a cuenta", partes(t,
		map[string]any{"medio": "cheque", "importe": fmt.Sprint(ctaGomez.total), "cheque": map[string]any{"numero": "00067890", "banco": "Provincia", "fechaPago": time.Now().Format("2006-01-02")}},
	), clave()); err != nil {
		fallo(t, err)
	}
	rebotado := s.id(t, `select id::text from cheques where numero = '00067890'`)
	if _, err := s.cob.CambiarEstado(ctx, s.admin, rebotado, "depositado", ""); err != nil {
		fallo(t, err)
	}
	if _, err := s.cob.CambiarEstado(ctx, s.admin, rebotado, "rechazado", "Sin fondos"); err != nil {
		fallo(t, err)
	}
	// Se rompe una placa en el galpón.
	if _, err := s.sto.AjustarCon(ctx, s.admin, stock.Ajuste{Variante: s.placa, Sucursal: "casa-central", Delta: -1, Motivo: "rotura"}); err != nil {
		fallo(t, err)
	}

	// ---- Jueves: se le paga al proveedor $ 1.000.000 con un e-cheq.
	if _, err := s.com.PagarAProveedor(ctx, s.admin, mapa(t, map[string]any{"supplierId": s.proveedor, "total": 1000000, "medio": "echeq", "retenciones": []any{},
		"imputaciones": []any{map[string]any{"purchaseInvoiceId": facturaCompra, "importe": 1000000}},
		"partes":       []any{map[string]any{"medio": "echeq", "importe": 1000000, "cheque": map[string]any{"tipo": "echeq", "numero": "30000001", "fechaPago": time.Now().AddDate(0, 0, 30).Format("2006-01-02") + "T12:00:00.000Z"}}}})); err != nil {
		fallo(t, err)
	}
	// Un pedido del sitio pagado con Mercado Pago (simulado).
	web := s.compraDelSitio(t, "Lucas Web", "lucas@cuadre.test", "mercado_pago", 2)
	s.pagarConMercadoPago(t, web.Numero, web.Token)
	// Uno del bot, pagado también.
	bot, motivo, err := s.tie.PedidoPorWhatsapp(ctx, checkout.PedidoPorWhatsapp{Nombre: "Sofía Bot", Telefono: "+5492235559900", Entrega: "retiro", SucursalSlug: "casa-central",
		Lineas: []checkout.LineaPorWhatsapp{{VarianteID: s.placa, Cantidad: 1, Unidad: "placa"}}})
	if err != nil || motivo != "" {
		t.Fatalf("bot: %v %q", err, motivo)
	}
	s.pagarConMercadoPago(t, bot.Numero, bot.Token)
	// Y uno que nadie paga: a las 48 horas vence.
	vence := s.compraDelSitio(t, "Pedro Olvido", "pedro@cuadre.test", "mercado_pago", 3)
	s.exec(t, `update orders set created_at = now() - interval '49 hours' where id = $1`, vence.PedidoID)
	vencidos, err := s.ped.VencerSinPagar(ctx, pedidos.ConfigVencimiento{Horas: 48, HorasAlRetirar: 168})
	if err != nil || len(vencidos) != 1 {
		t.Fatalf("vencidos: %v %+v", err, vencidos)
	}

	// ---- Viernes: Gómez retira lo encargado y paga el saldo; Obra Norte
	// retira otras 2 del acopio.
	saldoSena := r2(s.num(t, `select total::float8 from orders where id = $1`, sena.ID) - 100000)
	if _, err := s.cob.CobrarPedido(ctx, s.ana, sena.ID, partes(t, map[string]any{"medio": "transferencia", "importe": fmt.Sprint(saldoSena), "referencia": "TR-990"}), clave(), s.central); err != nil {
		fallo(t, err)
	}
	if m, err := s.fac.FacturarPedido(ctx, s.ana, sena.ID); err != nil {
		fallo(t, err)
	} else {
		// Desde la ficha del comprobante, «Autorizar en ARCA».
		if _, err := s.fac.Autorizar(ctx, m); err != nil {
			fallo(t, err)
		}
	}
	if _, err := s.ent.CrearEntrega(ctx, s.ana, entregas.FormRemito{OrderID: sena.ID, Tipo: "retiro", ReceptorNombre: ptr("Ana Gómez"), ReceptorDocumento: ptr("27222333"),
		Lineas: []entregas.LineaAEntregar{{OrderItemID: s.id(t, `select id::text from order_items where order_id = $1`, sena.ID), Cantidad: 8}}}); err != nil {
		fallo(t, err)
	}
	retirar(2)

	// Cierran las dos cajas, justas.
	for _, tu := range []struct {
		id  string
		ses *auth.Sesion
	}{{turno2, s.ana}, {turnoA, s.beto}} {
		esp := s.esperadoDelTurno(t, tu.id)
		if _, err := s.mos.CerrarCaja(ctx, tu.ses, tu.id, esp, "", &esp); err != nil {
			fallo(t, err)
		}
	}
	if os.Getenv("MJBJ_VOLCAR") != "" {
		s.volcar(t)
	}

	// Lo que pasó, contado desde las operaciones.
	totalSena := s.num(t, `select total::float8 from orders where id = $1`, sena.ID)
	central := r2(efectivo.total + debito.total + transferencia.total + partido.total + ctaSur.total + ctaGomez.total + acopio.total + totalSena - dev.Importe)
	enAserradero := r2(aserr.total + aserrSinFactura.total)
	facturado := r2(efectivo.total + debito.total + partido.total + ctaSur.total + aserr.total + acopio.total + totalSena - dev.Importe)
	mp := s.num(t, `select coalesce(sum(monto), 0)::float8 from payments where estado = 'aprobado' and proveedor = 'mercado_pago'`)
	s.todasLasVistas(t, esperado{
		vendido: r2(central + enAserradero), central: central, aserradero: enAserradero, ana: central, beto: enAserradero,
		gomez: r2(ctaGomez.total + totalSena), placas: 2 + 1 + 3 + 2 + 10 + 4 + 1 + 1 + 6 + 8 - 1,
		costo: (2+1+3+2+10+4+1+1+6+8-1)*25000 + (100+50+400+200)*80, facturado: facturado, comprado: r2(netoCompra * 1.21),
		debeGomez:      ctaGomez.total, // el cheque que la pagaba rebotó
		transferencias: r2(transferencia.total + acopio.total + 300000 + saldoSena), mercadoPago: mp,
		debito:   r2(debito.total + totalPartido - 50000),
		efectivo: r2(20000 + 10000 + efectivo.total + 50000 + aserr.total + aserrSinFactura.total + 100000 - dev.Importe - 500),
		recibos:  4,
		// 120 − 30 al Aserradero − 18 del lunes + 1 devuelta − 1 de Gómez − 4
		// retiradas del acopio − 8 del pedido con seña − 1 rota.
		fisicoCentral: 120 - 30 - 18 + 1 - 1 - 4 - 8 - 1, reservadoCentral: 2 + 2 + 1, // el acopio, el sitio y el bot
		fisicoAserradero: 30 - 4 - 1,
		// Lo comprado al costo, menos lo vendido y la rotura.
		acopioSinRetirar: 6 - 2 - 2,
		mercaderia:       netoCompra - ((2+1+3+2+10+4+1+1+6+8-1)*25000 + (100+50+400+200)*80) - 25000,
	})
}

func (s *semana) compraDelSitio(t *testing.T, nombre, correo, medio string, placas float64) *checkout.Compra {
	t.Helper()
	r, err := s.tie.Agregar(s.ctx, checkout.Quien{}, map[string]any{"variantId": s.placa, "descripcion": "Fenólico 18 mm", "cantidad": placas})
	if err != nil || r.Error != "" {
		t.Fatalf("carrito: %v %+v", err, r)
	}
	c, err := s.tie.Confirmar(s.ctx, checkout.Quien{Token: r.TokenNuevo}, "10.0.0.9", map[string]any{"nombre": nombre, "email": correo, "telefono": "2235551234",
		"entrega": "retiro", "sucursalId": s.central, "medioPago": medio})
	if err != nil {
		fallo(t, err)
	}
	return c
}

func (s *semana) pagarConMercadoPago(t *testing.T, numero, token string) {
	t.Helper()
	c, err := s.pag.PagarPedido(s.ctx, numero, token, nil)
	if err != nil {
		fallo(t, err)
	}
	// El aviso de Mercado Pago, como lo procesa el webhook: el cobro se
	// abrió con el proveedor de demostración (no hay credenciales en una
	// prueba) y se acredita como uno de Mercado Pago, que es lo que pasa en
	// producción. El de demostración no cuenta como plata en ningún lado.
	s.exec(t, `update payments set proveedor = 'mercado_pago' where id = $1`, c.PagoID)
	monto := s.num(t, `select monto::float8 from payments where id = $1`, c.PagoID)
	if _, err := s.pag.Acreditar(s.ctx, c.PagoID, &pagos.PagoRemoto{ID: "mp-" + numero, Estado: pagos.Aprobado, Monto: &monto, Medio: ptr("account_money"), Crudo: []byte(`{}`)}); err != nil {
		fallo(t, err)
	}
	if e := s.id(t, `select estado_pago::text from orders where numero = $1`, numero); e != "pagado" {
		t.Fatalf("%s quedó %s", numero, e)
	}
}

// fallo corta la prueba con el detalle del problema (los errores de cada campo).
func fallo(t *testing.T, err error) {
	t.Helper()
	var p *plataforma.Problema
	if errors.As(err, &p) {
		t.Fatalf("%s %v", p.Error(), p.Errores)
	}
	t.Fatal(err)
}
