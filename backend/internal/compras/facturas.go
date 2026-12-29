package compras

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	"mjbj/internal/reglas"
	"mjbj/internal/sqlc"
)

// --- las facturas de compra: el listado, la ficha, el alta, la corrección
// y la anulación ---

// FacturaDeCompra es una fila del listado del panel.
type FacturaDeCompra struct {
	ID               string     `json:"id"`
	Tipo             string     `json:"tipo"`
	PuntoVenta       int32      `json:"puntoVenta"`
	Numero           int32      `json:"numero"`
	FechaEmision     time.Time  `json:"fechaEmision"`
	FechaVencimiento *time.Time `json:"fechaVencimiento"`
	Proveedor        string     `json:"proveedor"`
	SupplierID       string     `json:"supplierId"`
	Neto             string     `json:"neto"`
	Total            string     `json:"total"`
	Pagado           string     `json:"pagado"`
	AnuladaAt        *time.Time `json:"anuladaAt"`
	// AplicaA es, de una nota de crédito, el número de la factura a la que
	// se aplicó («1-2011»); nil si quedó a favor.
	AplicaA *string `json:"aplicaA"`
}

// FiltroDeFacturas es lo que se puede pedir del listado.
//
// Estado: «pendiente» (las que falta pagar, todas, por vencimiento),
// «pagadas» (de a páginas, las más nuevas primero) o «todas» (también las
// anuladas). Proveedor y fechas (de emisión) cortan cualquiera de las tres.
type FiltroDeFacturas struct {
	Estado       string
	Proveedor    string
	Desde, Hasta *time.Time
	Pagina       int
	PorPagina    int
}

// ListadoDeFacturas es la página pedida y la deuda entera.
//
// Bug arreglado: la pantalla traía las últimas 60 facturas y sumaba ahí el
// «$X sin pagar»; una impaga más vieja que esas 60 no estaba en la suma ni en
// el filtro «sin pagar». La deuda ahora se suma en la base sobre todas.
type ListadoDeFacturas struct {
	Facturas []FacturaDeCompra `json:"facturas"`
	// Lo impago de todas las facturas vivas (con el filtro de proveedor, sin
	// el de fechas): es la deuda, no lo que entra en la página.
	Impago        float64 `json:"impago"`
	Impagas       int     `json:"impagas"`
	Vencidas      int     `json:"vencidas"`
	ImpagoVencido float64 `json:"impagoVencido"`
	HayMas        bool    `json:"hayMas"`
	// ChequesAReponer son los cheques que le dimos a un proveedor y
	// rebotaron: se le deben como una factura y suman en lo impago (mes
	// simulado, H293: Facturas de compra y Proveedores no decían lo mismo).
	ChequesAReponer []FacturaConSaldo `json:"chequesAReponer"`
}

// condicionPendiente es «falta pagarla»: viva, que no sea una nota de crédito
// (resta deuda, no se paga) y con saldo. La misma regla que FacturasConSaldo.
const condicionPendiente = `f.anulada_at IS NULL AND f.tipo::text NOT LIKE 'nota_credito%' AND f.total - f.pagado > 0.01`

// ListarFacturas es el listado de /admin/compras/facturas.
func (s *Servicio) ListarFacturas(ctx context.Context, filtro FiltroDeFacturas, ahora time.Time) (ListadoDeFacturas, error) {
	out := ListadoDeFacturas{Facturas: []FacturaDeCompra{}}
	proveedor := filtro.Proveedor
	if proveedor != "" && !plataforma.UUIDValido(proveedor) {
		return out, nil
	}
	porPagina := filtro.PorPagina
	if porPagina <= 0 || porPagina > 500 {
		porPagina = 50
	}
	pagina := max(filtro.Pagina, 1)
	base := `
		WITH f AS (
		  SELECT f.*, s.nombre AS proveedor, ` + AplicadoA("f") + ` AS pagado,
		    (SELECT lpad(c.punto_venta::text, 4, '0') || '-' || lpad(c.numero::text, 8, '0') FROM purchase_invoices c WHERE c.id = f.aplica_a_id) AS aplica_a
		  FROM purchase_invoices f JOIN suppliers s ON s.id = f.supplier_id
		  WHERE ($1::text = '' OR f.supplier_id::text = $1)
		    AND ($2::timestamptz IS NULL OR f.fecha_emision >= $2) AND ($3::timestamptz IS NULL OR f.fecha_emision <= $3)
		)`
	var donde, orden string
	limite, desde := porPagina+1, (pagina-1)*porPagina
	switch filtro.Estado {
	case "pendiente":
		// Lo que falta pagar se ve entero y por vencimiento: lo más urgente
		// arriba. Son pocas; el tope es por las dudas.
		donde, orden, limite, desde = condicionPendiente, `f.fecha_vencimiento NULLS LAST, f.fecha_emision, f.numero`, 501, 0
	case "pagadas":
		donde, orden = `f.anulada_at IS NULL AND NOT (`+condicionPendiente+`)`, `f.fecha_emision DESC, f.numero DESC`
	default:
		donde, orden = `true`, `f.fecha_emision DESC, f.numero DESC`
	}
	filas, err := s.pool.Query(ctx, base+`
		SELECT f.id, f.tipo::text, f.punto_venta, f.numero, f.fecha_emision, f.fecha_vencimiento, f.proveedor, f.supplier_id,
		  f.neto::text, f.total::text, f.pagado::text, f.anulada_at, f.aplica_a
		FROM f WHERE `+donde+` ORDER BY `+orden+` LIMIT $4 OFFSET $5`,
		proveedor, filtro.Desde, filtro.Hasta, limite, desde)
	if err != nil {
		return out, err
	}
	out.Facturas, err = pgx.CollectRows(filas, pgx.RowToStructByPos[FacturaDeCompra])
	if err != nil {
		return out, err
	}
	if len(out.Facturas) > limite-1 {
		out.Facturas, out.HayMas = out.Facturas[:limite-1], true
	}
	var impago, vencido jsmath.Num
	err = s.pool.QueryRow(ctx, base+`
		SELECT coalesce(sum(f.total - f.pagado), 0), count(*)::int,
		  count(*) FILTER (WHERE f.fecha_vencimiento < $4)::int, coalesce(sum(f.total - f.pagado) FILTER (WHERE f.fecha_vencimiento < $4), 0)
		FROM f WHERE `+condicionPendiente, proveedor, nil, nil, diaDeHoy(ahora)).Scan(&impago, &out.Impagas, &out.Vencidas, &vencido)
	out.Impago, out.ImpagoVencido = float64(impago), float64(vencido)
	if err != nil {
		return out, err
	}
	out.ChequesAReponer, err = s.chequesAReponer(ctx, proveedor)
	for _, c := range out.ChequesAReponer {
		out.Impago = jsmath.Redondear2(out.Impago + c.Saldo)
		out.Impagas++
	}
	return out, err
}

// chequesAReponer son los cheques rechazados que todavía se le deben a un
// proveedor (o a todos, con proveedor vacío).
func (s *Servicio) chequesAReponer(ctx context.Context, proveedor string) ([]FacturaConSaldo, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT c.id, 'Cheque ' || c.numero, s.nombre, m.supplier_id, m.created_at, m.monto,
		  coalesce((SELECT sum(k.importe) FROM supplier_payment_cheques k JOIN supplier_payments p ON p.id = k.payment_id
		            WHERE k.cheque_id = c.id AND p.anulado_at IS NULL), 0)
		FROM supplier_movements m JOIN cheques c ON c.id = m.cheque_id JOIN suppliers s ON s.id = m.supplier_id
		WHERE m.monto > 0 AND ($1 = '' OR m.supplier_id::text = $1) ORDER BY m.created_at`, proveedor)
	if err != nil {
		return nil, err
	}
	out := []FacturaConSaldo{}
	defer filas.Close()
	for filas.Next() {
		var f FacturaConSaldo
		var total, repuesto jsmath.Num
		if err := filas.Scan(&f.ID, &f.Numero, &f.Proveedor, &f.SupplierID, &f.FechaEmision, &total, &repuesto); err != nil {
			return nil, err
		}
		f.Tipo, f.Total, f.Imputado = "cheque_rechazado", total.F(), repuesto.F()
		f.Saldo = SaldoDeFactura(f.Total, f.Imputado)
		if f.Saldo > 0.009 {
			out = append(out, f)
		}
	}
	return out, filas.Err()
}

// PagoDeLaFactura es un pago que canceló (en todo o en parte) la factura.
type PagoDeLaFactura struct {
	PagoID string    `json:"pagoId"`
	Fecha  time.Time `json:"fecha"`
	Medio  string    `json:"medio"`
	// Medios son los de las partes del pago, del de más plata al de menos:
	// un pago en transferencia y cheque se veía solo como transferencia.
	Medios     []string `json:"medios"`
	Referencia *string  `json:"referencia"`
	Aplicado   float64  `json:"aplicado"`
}

// CreditoDeLaFactura es una nota de crédito aplicada a la factura: también
// la cancela, y la ficha no la mostraba.
type CreditoDeLaFactura struct {
	ID     string    `json:"id"`
	Numero string    `json:"numero"`
	Fecha  time.Time `json:"fecha"`
	Total  float64   `json:"total"`
}

// RenglonDeLaFactura es un renglón de la mercadería que cubre la factura
// (el de la recepción vinculada: la factura de compra no tiene renglones
// propios, trae importes por alícuota).
type RenglonDeLaFactura struct {
	Producto      *string `json:"producto"`
	Variante      *string `json:"variante"`
	Cantidad      float64 `json:"cantidad"`
	CostoUnitario float64 `json:"costoUnitario"`
	AlicuotaIva   float64 `json:"alicuotaIva"`
	// MargenJusto: el costo subió con esta compra (la recepción o la
	// diferencia que la factura pasó al costo) y el precio de lista quedó
	// «bajo-costo» o con «poco-margen» (casos de la dueña, 47).
	MargenJusto *string `json:"margenJusto"`
}

// FichaDeFactura es la factura con sus importes, la mercadería y sus pagos.
type FichaDeFactura struct {
	ID               string     `json:"id"`
	Tipo             string     `json:"tipo"`
	PuntoVenta       int32      `json:"puntoVenta"`
	Numero           int32      `json:"numero"`
	FechaEmision     time.Time  `json:"fechaEmision"`
	FechaVencimiento *time.Time `json:"fechaVencimiento"`
	Cae              *string    `json:"cae"`
	Neto             float64    `json:"neto"`
	Iva21            float64    `json:"iva21"`
	Iva105           float64    `json:"iva105"`
	Iva27            float64    `json:"iva27"`
	Exento           float64    `json:"exento"`
	Percepciones     float64    `json:"percepciones"`
	PercepcionIva    float64    `json:"percepcionIva"`
	PercepcionIibb   float64    `json:"percepcionIibb"`
	Total            float64    `json:"total"`
	Pagado           float64    `json:"pagado"`
	Observaciones    *string    `json:"observaciones"`
	SupplierID       string     `json:"supplierId"`
	Proveedor        string     `json:"proveedor"`
	CondicionIva     string     `json:"condicionIva"`
	ReceiptID        *string    `json:"receiptId"`
	NumeroRemito     *string    `json:"numeroRemito"`
	CreatedAt        time.Time  `json:"createdAt"`
	AnuladaAt        *time.Time `json:"anuladaAt"`
	MotivoAnulacion  *string    `json:"motivoAnulacion"`
	// AplicaA es, de una nota de crédito, la factura a la que se aplicó.
	AplicaA   *string              `json:"aplicaA"`
	AplicaAID *string              `json:"aplicaAId"`
	Pagos     []PagoDeLaFactura    `json:"pagos"`
	Creditos  []CreditoDeLaFactura `json:"creditos"`
	Renglones []RenglonDeLaFactura `json:"renglones"`
	// Flete es el de las recepciones que cubre: con él y la diferencia
	// pasada al costo, la tabla de mercadería suma el neto (M2S1-123).
	Flete float64 `json:"flete"`
	// Devolucion es que los renglones son lo que devolvió una nota de
	// crédito, no lo que llegó (M3S2-016).
	Devolucion bool `json:"devolucion"`
}

// ObtenerFactura es la ficha de /admin/compras/facturas/[id]; nil si no está.
func (s *Servicio) ObtenerFactura(ctx context.Context, id string) (*FichaDeFactura, error) {
	if !plataforma.UUIDValido(id) {
		return nil, nil
	}
	var f FichaDeFactura
	var neto, i21, i105, i27, exento, perc, pIva, pIibb, total, pagado jsmath.Num
	err := s.pool.QueryRow(ctx, `
		SELECT f.id, f.tipo::text, f.punto_venta, f.numero, f.fecha_emision, f.fecha_vencimiento, f.cae, f.neto, f.iva21, f.iva105, f.iva27,
		  f.exento, f.percepciones, f.percepcion_iva, f.percepcion_iibb, f.total,
		  `+AplicadoA("f")+`,
		  f.observaciones, f.supplier_id, s.nombre, s.condicion_iva::text, f.receipt_id,
		  (SELECT string_agg(g.numero_remito, ' · ' ORDER BY g.fecha) FROM purchase_invoice_receipts x JOIN goods_receipts g ON g.id = x.goods_receipt_id
		   WHERE x.purchase_invoice_id = f.id),
		  f.created_at, f.anulada_at, f.motivo_anulacion,
		  (SELECT lpad(c.punto_venta::text, 4, '0') || '-' || lpad(c.numero::text, 8, '0') FROM purchase_invoices c WHERE c.id = f.aplica_a_id), f.aplica_a_id
		FROM purchase_invoices f JOIN suppliers s ON s.id = f.supplier_id
		WHERE f.id = $1`, id).Scan(&f.ID, &f.Tipo, &f.PuntoVenta, &f.Numero, &f.FechaEmision, &f.FechaVencimiento, &f.Cae, &neto, &i21, &i105, &i27,
		&exento, &perc, &pIva, &pIibb, &total, &pagado, &f.Observaciones, &f.SupplierID, &f.Proveedor, &f.CondicionIva, &f.ReceiptID,
		&f.NumeroRemito, &f.CreatedAt, &f.AnuladaAt, &f.MotivoAnulacion, &f.AplicaA, &f.AplicaAID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.Neto, f.Iva21, f.Iva105, f.Iva27 = float64(neto), float64(i21), float64(i105), float64(i27)
	f.Exento, f.Percepciones, f.PercepcionIva, f.PercepcionIibb = float64(exento), float64(perc), float64(pIva), float64(pIibb)
	f.Total, f.Pagado = float64(total), float64(pagado)
	filas, err := s.pool.Query(ctx, `
		SELECT p.id, p.fecha, p.medio, p.referencia, a.importe,
		  coalesce((SELECT array_agg(x.medio ORDER BY x.total DESC, x.medio) FROM (
		    SELECT pp.medio, sum(pp.importe) AS total FROM supplier_payment_parts pp WHERE pp.payment_id = p.id GROUP BY pp.medio) x),
		    ARRAY[p.medio])
		FROM supplier_payment_allocations a JOIN supplier_payments p ON p.id = a.payment_id
		WHERE a.purchase_invoice_id = $1 ORDER BY p.fecha`, id)
	if err != nil {
		return nil, err
	}
	f.Pagos, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (PagoDeLaFactura, error) {
		var p PagoDeLaFactura
		var importe jsmath.Num
		err := r.Scan(&p.PagoID, &p.Fecha, &p.Medio, &p.Referencia, &importe, &p.Medios)
		p.Aplicado = float64(importe)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	filas, err = s.pool.Query(ctx, `
		SELECT n.id, lpad(n.punto_venta::text, 4, '0') || '-' || lpad(n.numero::text, 8, '0'), n.fecha_emision, n.total
		FROM purchase_invoices n WHERE n.aplica_a_id = $1 AND n.anulada_at IS NULL ORDER BY n.fecha_emision, n.created_at`, id)
	if err != nil {
		return nil, err
	}
	f.Creditos, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (CreditoDeLaFactura, error) {
		var c CreditoDeLaFactura
		var total jsmath.Num
		err := r.Scan(&c.ID, &c.Numero, &c.Fecha, &total)
		c.Total = float64(total)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	f.Renglones = []RenglonDeLaFactura{}
	if f.ReceiptID != nil {
		filas, err := s.pool.Query(ctx, `
			SELECT p.name, v.label, i.cantidad, i.costo_unitario, i.alicuota_iva,
			  CASE WHEN (coalesce(i.costo_anterior, 0) > 0 AND i.costo_resultante > i.costo_anterior * 1.001)
			         OR EXISTS (SELECT 1 FROM cost_history ch WHERE ch.documento_tipo = 'factura_compra' AND ch.documento_id = $1
			                    AND ch.variant_id = i.variant_id AND ch.costo_nuevo > ch.costo_anterior) THEN
			    CASE WHEN `+precios.BajoCostoDe(precioGeneral)+` THEN 'bajo-costo' WHEN `+precios.PocoMargenDe(precioGeneral)+` THEN 'poco-margen' END
			  END
			FROM goods_receipt_items i JOIN goods_receipts g ON g.id = i.receipt_id
			LEFT JOIN product_variants v ON v.id = i.variant_id LEFT JOIN products p ON p.id = v.product_id
			WHERE i.receipt_id IN (SELECT goods_receipt_id FROM purchase_invoice_receipts WHERE purchase_invoice_id = $1)
			ORDER BY g.fecha, i.orden`, f.ID)
		if err != nil {
			return nil, err
		}
		f.Renglones, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (RenglonDeLaFactura, error) {
			var x RenglonDeLaFactura
			var cantidad, costo, alicuota jsmath.Num
			err := r.Scan(&x.Producto, &x.Variante, &cantidad, &costo, &alicuota, &x.MargenJusto)
			x.Cantidad, x.CostoUnitario, x.AlicuotaIva = float64(cantidad), float64(costo), float64(alicuota)
			return x, err
		})
		if err != nil {
			return nil, err
		}
		var flete jsmath.Num
		if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(g.gastos), 0) FROM purchase_invoice_receipts x JOIN goods_receipts g ON g.id = x.goods_receipt_id
			WHERE x.purchase_invoice_id = $1`, f.ID).Scan(&flete); err != nil {
			return nil, err
		}
		f.Flete = float64(flete)
		return &f, nil
	}
	// Lo que devolvió una nota de crédito.
	filas, err = s.pool.Query(ctx, `
		SELECT p.name, v.label, d.cantidad, d.costo_unitario, i.alicuota_iva
		FROM purchase_return_items d JOIN goods_receipt_items i ON i.id = d.goods_receipt_item_id
		LEFT JOIN product_variants v ON v.id = d.variant_id LEFT JOIN products p ON p.id = v.product_id
		WHERE d.purchase_invoice_id = $1 ORDER BY d.created_at, p.name`, f.ID)
	if err != nil {
		return nil, err
	}
	f.Renglones, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (RenglonDeLaFactura, error) {
		var x RenglonDeLaFactura
		var cantidad, costo, alicuota jsmath.Num
		err := r.Scan(&x.Producto, &x.Variante, &cantidad, &costo, &alicuota)
		x.Cantidad, x.CostoUnitario, x.AlicuotaIva = float64(cantidad), float64(costo), float64(alicuota)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	f.Devolucion = len(f.Renglones) > 0
	return &f, nil
}

// cargoDeFactura es lo que una factura carga en la cuenta del proveedor: el
// total (en negativo si es nota de crédito) o, si cubre una recepción, solo
// la diferencia con lo que la recepción ya cargó. Devuelve el tipo de
// movimiento, el monto y el detalle.
func cargoDeFactura(tipo string, total float64, conRecepcion bool, yaCargado float64, p percepcionesDeFactura) (string, float64, string) {
	mov, monto, detalle := "factura", total, "Factura de compra"
	// La nota se nombra como nota: el renglón decía «Nota de crédito ·
	// Factura de compra» (mes 23).
	if strings.HasPrefix(tipo, "nota_credito") {
		mov, monto, detalle = "nota_credito", -total, "Nota de crédito de compra"
	} else if strings.HasPrefix(tipo, "nota_debito") {
		mov, detalle = "nota_debito", "Nota de débito de compra"
	}
	if conRecepcion {
		// Si la factura vino por menos, la diferencia baja la deuda.
		monto = float64(total - yaCargado)
		if yaCargado != 0 {
			detalle = "Factura de compra (diferencia con la recepción)"
		}
		if yaCargado != 0 && p.Total() > 0 && math.Abs(monto-p.Total()) < 0.01 {
			// Lo único distinto de la recepción son las percepciones: se
			// nombran, y no parece que el proveedor cobró de más (M4-007).
			detalle = p.Nombre()
		}
		if monto < 0 {
			mov = "ajuste"
		}
	}
	return mov, monto, detalle
}

// percepcionesDeFactura son las percepciones que trae la factura: la
// recepción no las carga, así que la diferencia de una factura que coincide
// con el remito son ellas.
type percepcionesDeFactura struct{ iva, iibb, otras float64 }

func (p percepcionesDeFactura) Total() float64 { return jsmath.Redondear2(p.iva + p.iibb + p.otras) }

func (p percepcionesDeFactura) Nombre() string {
	switch {
	case p.iibb > 0 && p.iva == 0 && p.otras == 0:
		return "Percepción IIBB"
	case p.iva > 0 && p.iibb == 0 && p.otras == 0:
		return "Percepción de IVA"
	}
	return "Percepciones"
}

// esCero es «no hay movimiento que anotar»: a centavos.
func esCero(monto float64) bool {
	t := jsmath.Fijo2(monto)
	return t == "0.00" || t == "-0.00"
}

// vencimientoDe es el vencimiento de la factura: el que se cargó a mano o la
// emisión más los días de pago del proveedor.
func vencimientoDe(d FormFactura, emision time.Time, dias int) (time.Time, error) {
	if d.FechaVencimiento == nil {
		return Vencimiento(emision, dias), nil
	}
	v, ok := LeerFecha(*d.FechaVencimiento)
	if !ok {
		return time.Time{}, plataforma.Invalido(map[string]string{"fechaVencimiento": "La fecha de vencimiento no es válida."})
	}
	if v.Before(emision) {
		return time.Time{}, fallo("El vencimiento no puede ser anterior a la fecha de la factura.")
	}
	return v, nil
}

// totalDeFactura es la suma de las partes: el total no se tipea.
func totalDeFactura(d FormFactura) float64 {
	return d.Neto + d.Iva21 + d.Iva105 + d.Iva27 + d.Exento + d.Percepciones
}

// revisarCae controla el CAE de un comprobante de compra antes de guardarlo:
// que sea un CAE (14 números), que no esté ya en otro comprobante (ARCA no
// da dos veces el mismo: el libro IVA compras tenía el mismo CAE en facturas
// de tres proveedores, M2S2-039 y M3S1-051) y, si la regla cae_en_compras
// lo exige, que esté en la que da crédito fiscal. excluir es el comprobante
// que se corrige. Devuelve el CAE limpio.
func revisarCae(ctx context.Context, tx pgx.Tx, tipo string, cae *string, excluir string) (*string, error) {
	limpio := ""
	if cae != nil {
		limpio = strings.TrimSpace(*cae)
	}
	if limpio == "" {
		if DaCreditoFiscal(tipo) && reglas.Es(ctx, tx, reglas.CaeEnCompras, "exigido") {
			return nil, plataforma.Invalido(map[string]string{"cae": "Poné el CAE: sin él no da crédito fiscal."})
		}
		return nil, nil
	}
	for _, r := range limpio {
		if r < '0' || r > '9' {
			return nil, plataforma.Invalido(map[string]string{"cae": "El CAE son 14 números."})
		}
	}
	if len(limpio) != 14 {
		return nil, plataforma.Invalido(map[string]string{"cae": "El CAE son 14 números."})
	}
	var tipoOtro, proveedor string
	var pv, numero int64
	err := tx.QueryRow(ctx, `SELECT f.tipo::text, f.punto_venta, f.numero, coalesce(s.nombre, '') FROM purchase_invoices f
		LEFT JOIN suppliers s ON s.id = f.supplier_id
		WHERE f.cae = $1 AND f.anulada_at IS NULL AND ($2 = '' OR f.id::text <> $2) LIMIT 1`, limpio, excluir).Scan(&tipoOtro, &pv, &numero, &proveedor)
	if err == nil {
		return nil, plataforma.Invalido(map[string]string{"cae": "Ese CAE ya está en " + NombreComprobanteCompra(tipoOtro) + " " +
			NumeroDeCompra(pv, numero) + " de " + proveedor + "."})
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return &limpio, nil
}

// remitosSinFactura cuenta las recepciones confirmadas del proveedor que
// cargaron deuda y todavía no tienen una factura que las cubra.
func remitosSinFactura(ctx context.Context, tx pgx.Tx, proveedor string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `
		SELECT count(*)::int FROM goods_receipts g
		WHERE g.supplier_id = $1 AND g.estado = 'confirmada'
		  AND coalesce((SELECT sum(m.monto) FROM supplier_movements m WHERE m.goods_receipt_id = g.id), 0) > 0.005
		  AND NOT EXISTS (SELECT 1 FROM purchase_invoice_receipts x JOIN purchase_invoices f ON f.id = x.purchase_invoice_id
		                  WHERE x.goods_receipt_id = g.id AND f.anulada_at IS NULL)`, proveedor).Scan(&n)
	return n, err
}

// RemitosSinMarcar es el aviso de la factura cargada sin remitos cuando el
// proveedor tiene remitos sin facturar.
func RemitosSinMarcar(n int) string {
	if n == 1 {
		return "Tiene un remito sin factura que ya está en la deuda: marcalo si esta lo cubre, o guardá de nuevo."
	}
	return fmt.Sprintf("Tiene %d remitos sin factura que ya están en la deuda: marcá los que cubre, o guardá de nuevo.", n)
}

// errorDeFactura traduce los índices únicos a lo que se le dice a quien carga.
func errorDeFactura(err error) error {
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "purchase_invoices_numeracion_idx"):
		return fallo("Ese comprobante ya está cargado para este proveedor. Computarlo dos veces rompería el IVA del mes.")
	case strings.Contains(err.Error(), "purchase_invoices_receipt_idx"):
		return fallo("Esa recepción ya tiene una factura cargada.")
	case strings.Contains(err.Error(), "foreign key"):
		return fallo("Ese proveedor no existe.")
	}
	return err
}

// CargarFactura es cargarFacturaDeCompra: la factura y la deuda, en el mismo
// acto. El total no se pide: se suma.
//
// La factura puede venir vinculada a la recepción que cubre (receiptId). En
// ese caso carga en la cuenta solo la diferencia entre su total y lo que esa
// recepción ya cargó: antes la recepción cargaba la deuda y la factura la
// volvía a cargar, y una orden de $1.210 recibida y facturada dejaba $2.420.
// Lo «ya cargado» se lee de los movimientos atados a la recepción, así que
// esto anda igual si el contador dice que la deuda nace con la factura (ver
// LaDeudaNaceConElRemito): la recepción no carga nada y la factura, todo.
// El vínculo también resuelve el aviso «Recepciones sin factura» del cierre.
// Una recepción la cubre una sola factura; si un proveedor factura tres
// remitos juntos, se cargan sin vincular (y cargan el total, como antes).
//
// El movimiento de cuenta queda atado a la factura (purchase_invoice_id):
// así la ficha del proveedor lleva a ella y anularla devuelve justo eso.
func (s *Servicio) CargarFactura(ctx context.Context, ses *auth.Sesion, m map[string]any) (string, string, error) {
	d, err := leerFactura(m)
	if err != nil {
		return "", "", err
	}
	total := totalDeFactura(d)
	if total <= 0 {
		return "", "", fallo("La factura no puede sumar cero.")
	}
	emision, ok := LeerFecha(d.FechaEmision)
	if !ok {
		return "", "", plataforma.Invalido(map[string]string{"fechaEmision": "La fecha no es válida."})
	}
	esCredito := strings.HasPrefix(d.Tipo, "nota_credito")
	recepciones := d.ReceiptIDs
	if d.ReceiptID != nil {
		recepciones = append([]string{*d.ReceiptID}, recepciones...)
	}
	if len(recepciones) > 0 && d.ReceiptID == nil {
		d.ReceiptID = &recepciones[0]
	}
	if d.AplicaA != nil && !esCredito {
		return "", "", fallo("Solo una nota de crédito se aplica a otra factura.")
	}
	devoluciones, err := leerDevoluciones(m)
	if err != nil {
		return "", "", err
	}
	if len(devoluciones) > 0 && !esCredito {
		return "", "", fallo("Solo una nota de crédito devuelve mercadería.")
	}
	var id string
	var ajuste ajusteDeCosto
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cae, err := revisarCae(ctx, tx, d.Tipo, d.Cae, "")
		if err != nil {
			return err
		}
		d.Cae = cae
		var yaCargado float64
		netoRecibido := 0.0
		if len(recepciones) > 0 && (esCredito || strings.HasPrefix(d.Tipo, "nota_debito")) {
			return fallo("Una nota de crédito o de débito no cubre una recepción: vinculá la factura.")
		}
		for _, r := range recepciones {
			var proveedor, estado string
			var neto jsmath.Num
			err := tx.QueryRow(ctx, `
				SELECT g.supplier_id, g.estado::text,
				  g.gastos + coalesce((SELECT sum(i.cantidad * i.costo_unitario) FROM goods_receipt_items i WHERE i.receipt_id = g.id), 0)
				FROM goods_receipts g WHERE g.id = $1 FOR UPDATE OF g`, r).Scan(&proveedor, &estado, &neto)
			if errors.Is(err, pgx.ErrNoRows) {
				return fallo("Esa recepción no existe.")
			}
			if err != nil {
				return err
			}
			if proveedor != d.SupplierID {
				return fallo("Esa recepción es de otro proveedor.")
			}
			if estado != "confirmada" {
				return fallo("Solo se vincula una recepción confirmada: esa está " + estado + ".")
			}
			ya, err := facturaDeRecepcion(ctx, tx, r)
			if err != nil {
				return err
			}
			if ya != "" {
				return fallo("Esa recepción ya tiene una factura cargada.")
			}
			cargado, err := cargadoPorRecepcion(ctx, tx, r)
			if err != nil {
				return err
			}
			if cargado != nil {
				yaCargado = float64(yaCargado + *cargado)
			}
			netoRecibido = float64(netoRecibido + neto.F())
		}
		// Una factura sin remitos de un proveedor con remitos sin facturar
		// suma su total a la deuda que esos remitos ya cargaron: Techos Pampa
		// quedó debiendo los $ 20.000 dos veces y nadie lo vio (recorrido 2).
		// Se frena una vez; si de verdad no cubre ninguno, se guarda de nuevo.
		if len(recepciones) == 0 && strings.HasPrefix(d.Tipo, "factura") && !d.SinRemitos {
			n, err := remitosSinFactura(ctx, tx, d.SupplierID)
			if err != nil {
				return err
			}
			if n > 0 {
				return plataforma.Invalido(map[string]string{"receiptIds": RemitosSinMarcar(n)})
			}
		}
		var aplicaA *string
		if d.AplicaA != nil {
			if err := revisarAplicacion(ctx, tx, *d.AplicaA, d.SupplierID, total); err != nil {
				return err
			}
			aplicaA = d.AplicaA
		}
		dias := int32(0)
		if err := tx.QueryRow(ctx, `SELECT dias_pago FROM suppliers WHERE id = $1`, d.SupplierID).Scan(&dias); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		vence, err := vencimientoDe(d, emision, int(dias))
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, fecha_vencimiento, cae, neto, iva21, iva105, iva27,
			  exento, percepciones, total, observaciones, created_by_user_id, receipt_id, percepcion_iva, percepcion_iibb, aplica_a_id)
			VALUES ($1, $2::tipo_comprobante_compra, $3, $4, $5, $6, $7, $8::numeric, $9::numeric, $10::numeric, $11::numeric, $12::numeric,
			  $13::numeric, $14::numeric, $15, $16, $17, $18::numeric, $19::numeric, $20) RETURNING id`,
			d.SupplierID, d.Tipo, int64(d.PuntoVenta), int64(d.Numero), emision, vence, d.Cae, jsmath.Fijo2(d.Neto),
			jsmath.Fijo2(d.Iva21), jsmath.Fijo2(d.Iva105), jsmath.Fijo2(d.Iva27), jsmath.Fijo2(d.Exento), jsmath.Fijo2(d.Percepciones),
			jsmath.Fijo2(total), d.Observaciones, ses.UserID, d.ReceiptID, jsmath.Fijo2(d.PercepcionIva), jsmath.Fijo2(d.PercepcionIibb),
			aplicaA).Scan(&id); err != nil {
			return err
		}
		for _, r := range recepciones {
			if _, err := tx.Exec(ctx, `INSERT INTO purchase_invoice_receipts (purchase_invoice_id, goods_receipt_id) VALUES ($1, $2)`, id, r); err != nil {
				return err
			}
		}
		if len(devoluciones) > 0 {
			if err := devolverAlProveedor(ctx, tx, ses, id, d.SupplierID, NumeroDeCompra(int64(d.PuntoVenta), int64(d.Numero)), devoluciones); err != nil {
				return err
			}
		}
		// La factura vino distinta de lo recibido y quien la carga aceptó la
		// diferencia: el costo de la mercadería pasa a lo facturado.
		if d.AjustarCosto && len(recepciones) > 0 {
			// Si la diferencia es justo lo que de la orden no llegó, cobra
			// mercadería que no entró: pasarla al costo subiría el de lo que
			// sí entró (M3S3-009). Se reclama o se compensa con una nota.
			var faltante jsmath.Num
			if err := tx.QueryRow(ctx, `
				SELECT coalesce(sum((i.cantidad - i.cantidad_recibida) * i.costo_unitario), 0)
				FROM purchase_order_items i WHERE i.cantidad_recibida < i.cantidad
				  AND i.purchase_order_id IN (SELECT purchase_order_id FROM goods_receipts WHERE id = ANY($1::uuid[]))`, recepciones).Scan(&faltante); err != nil {
				return err
			}
			if dif := jsmath.Redondear2(d.Neto - netoRecibido); faltante.F() > 0 && math.Abs(dif-faltante.F()) < 1 {
				return fallo("La diferencia es mercadería que no llegó: no se pasa al costo.")
			}
			ajuste, err = pasarDiferenciaAlCosto(ctx, tx, ses, id, recepciones, jsmath.Redondear2(d.Neto-netoRecibido))
			if err != nil {
				return err
			}
		}
		perc := percepcionesDeFactura{d.PercepcionIva, d.PercepcionIibb, 0}
		if !d.conPercepciones {
			perc = percepcionesDeFactura{otras: d.Percepciones}
		}
		tipo, monto, detalle := cargoDeFactura(d.Tipo, total, len(recepciones) > 0, yaCargado, perc)
		if len(recepciones) > 0 && esCero(monto) {
			return nil
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO supplier_movements (supplier_id, tipo, monto, referencia, detalle, created_by_user_id, purchase_invoice_id)
			VALUES ($1, $2::tipo_movimiento_proveedor, $3::numeric, $4, $5, $6, $7)`,
			d.SupplierID, tipo, jsmath.Fijo2(monto), NumeroDeCompra(int64(d.PuntoVenta), int64(d.Numero)), detalle, ses.UserID, id)
		return err
	})
	if err != nil {
		return "", "", errorDeFactura(err)
	}
	// Con el comprobante y el proveedor adelante, como lo busca el que audita
	// (mes simulado, M2S4-010): la nota de crédito decía «factura».
	desc := NombreComprobanteCompra(d.Tipo) + " " + NumeroDeCompra(int64(d.PuntoVenta), int64(d.Numero)) + " · " +
		s.nombreDelProveedor(ctx, d.SupplierID) + ": cargó " + formato.Importe(total)
	if ajuste.variantes > 0 {
		desc += "; pasó " + Monto(ajuste.diferencia) + " de diferencia al costo de " + formato.Cuantos(ajuste.variantes, "producto", "productos")
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "factura_compra", id, desc, nil)
	return id, d.SupplierID, nil
}

// revisarAplicacion mira que una nota de crédito por `total` se pueda
// aplicar a la factura `factura`: del mismo proveedor, viva, que no sea otra
// nota de crédito y con saldo para cubrirla. La deja bloqueada.
func revisarAplicacion(ctx context.Context, tx pgx.Tx, factura, proveedor string, total float64) error {
	var dueno, tipo string
	var anulada bool
	var ftotal jsmath.Num
	err := tx.QueryRow(ctx, `SELECT f.supplier_id, f.tipo::text, f.anulada_at IS NOT NULL, f.total
		FROM purchase_invoices f WHERE f.id = $1 FOR UPDATE`, factura).Scan(&dueno, &tipo, &anulada, &ftotal)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && dueno != proveedor {
		return fallo("Esa factura no es de este proveedor.")
	}
	if err != nil {
		return err
	}
	if anulada {
		return fallo("Esa factura está anulada.")
	}
	if strings.HasPrefix(tipo, "nota_credito") {
		return fallo("Una nota de crédito se aplica a una factura, no a otra nota de crédito.")
	}
	aplicado, err := aplicadoTrasTomar(ctx, tx, factura)
	if err != nil {
		return err
	}
	saldo := SaldoDeFactura(ftotal.F(), aplicado)
	if total-saldo > 0.009 {
		return fallo("La nota de crédito es de " + Monto(total) + " y a esa factura le faltan " + Monto(saldo) + ".")
	}
	return nil
}

// AplicarNotaDeCredito aplica una nota de crédito ya cargada, que había
// quedado a favor, a una factura del mismo proveedor con saldo.
func (s *Servicio) AplicarNotaDeCredito(ctx context.Context, ses *auth.Sesion, nota, factura string) (string, error) {
	if !plataforma.UUIDValido(nota) || !plataforma.UUIDValido(factura) {
		return "", fallo("Esa factura no existe.")
	}
	var numero string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := bloquearFactura(ctx, tx, nota)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(f.tipo, "nota_credito") {
			return fallo("Solo una nota de crédito se aplica a otra factura.")
		}
		if f.anulada {
			return fallo("Esa nota de crédito está anulada.")
		}
		var ya *string
		if err := tx.QueryRow(ctx, `SELECT aplica_a_id FROM purchase_invoices WHERE id = $1`, nota).Scan(&ya); err != nil {
			return err
		}
		if ya != nil {
			return fallo("Esa nota de crédito ya está aplicada.")
		}
		if err := revisarAplicacion(ctx, tx, factura, f.supplierID, f.total); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT lpad(punto_venta::text, 4, '0') || '-' || lpad(numero::text, 8, '0') FROM purchase_invoices WHERE id = $1`, factura).Scan(&numero); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE purchase_invoices SET aplica_a_id = $2, updated_at = now() WHERE id = $1`, nota, factura)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "factura_compra", nota, "Aplicó la nota de crédito a la factura "+numero, nil)
	return "Nota de crédito aplicada a la factura " + numero + ".", nil
}

// ajusteDeCosto es lo que hizo pasarDiferenciaAlCosto.
type ajusteDeCosto struct {
	diferencia float64
	variantes  int
}

// pasarDiferenciaAlCosto reparte la diferencia entre el neto facturado y
// el recibido (mes simulado, H195: el proveedor facturó el tirante a $21.300
// y el costo siguió en $20.800) entre los renglones de las recepciones, en
// proporción a lo que valía cada uno, y la suma al valor del stock de cada
// variante: el costo promedio sube (o baja) lo que le toca dividido lo que
// hay. El costo no se revierte nunca, así que solo se hace si quien carga la
// factura lo eligió; queda en el historial del costo atado a la factura.
func pasarDiferenciaAlCosto(ctx context.Context, tx pgx.Tx, ses *auth.Sesion, factura string, recepciones []string, diferencia float64) (ajusteDeCosto, error) {
	out := ajusteDeCosto{diferencia: diferencia}
	if esCero(diferencia) {
		return out, nil
	}
	filas, err := tx.Query(ctx, `
		SELECT i.variant_id, sum(i.cantidad * i.costo_unitario) FROM goods_receipt_items i
		WHERE i.receipt_id = ANY($1::uuid[]) GROUP BY i.variant_id ORDER BY i.variant_id`, recepciones)
	if err != nil {
		return out, err
	}
	type parte struct {
		variante string
		valor    float64
	}
	partes, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (parte, error) {
		var p parte
		var v jsmath.Num
		err := r.Scan(&p.variante, &v)
		p.valor = v.F()
		return p, err
	})
	if err != nil {
		return out, err
	}
	base := 0.0
	for _, p := range partes {
		base += p.valor
	}
	if !(base > 0) {
		return out, nil
	}
	for _, p := range partes {
		var cantidad, costo jsmath.Num
		err := tx.QueryRow(ctx, `SELECT cantidad_base, costo_promedio FROM variant_costs WHERE variant_id = $1 FOR UPDATE`, p.variante).Scan(&cantidad, &costo)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !(cantidad.F() > 0) {
			continue
		}
		if err != nil {
			return out, err
		}
		cuota := float64(diferencia*p.valor) / base
		nuevo := math.Max(0, float64(costo.F()+cuota/cantidad.F()))
		if _, err := tx.Exec(ctx, `UPDATE variant_costs SET costo_promedio = $2::numeric WHERE variant_id = $1`, p.variante, jsmath.ToFixed(nuevo, 4)); err != nil {
			return out, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO cost_history (variant_id, costo_anterior, costo_nuevo, cantidad_anterior, cantidad_nueva, documento_tipo, documento_id, motivo, created_by_user_id)
			VALUES ($1, $2::numeric, $3::numeric, $4::numeric, $4::numeric, 'factura_compra', $5, 'Diferencia de la factura con lo recibido', $6)`,
			p.variante, jsmath.ToFixed(costo.F(), 4), jsmath.ToFixed(nuevo, 4), jsmath.ToFixed(cantidad.F(), 4), factura, ses.UserID); err != nil {
			return out, err
		}
		out.variantes++
	}
	return out, nil
}

// facturaBloqueada es lo que la corrección y la anulación leen de la factura,
// con la fila tomada (FOR UPDATE: un pago que la imputa a la vez espera).
type facturaBloqueada struct {
	supplierID, proveedor, tipo string
	puntoVenta, numero          int32
	total, pagado               float64
	receiptID                   *string
	anulada                     bool
}

func bloquearFactura(ctx context.Context, tx pgx.Tx, id string) (facturaBloqueada, error) {
	var f facturaBloqueada
	var total jsmath.Num
	var anulada *time.Time
	err := tx.QueryRow(ctx, `
		SELECT f.supplier_id, s.nombre, f.tipo::text, f.punto_venta, f.numero, f.total, f.receipt_id, f.anulada_at
		FROM purchase_invoices f JOIN suppliers s ON s.id = f.supplier_id WHERE f.id = $1 FOR UPDATE OF f`, id).
		Scan(&f.supplierID, &f.proveedor, &f.tipo, &f.puntoVenta, &f.numero, &total, &f.receiptID, &anulada)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, fallo("Esa factura no existe.")
	}
	if err != nil {
		return f, err
	}
	f.total, f.anulada = float64(total), anulada != nil
	f.pagado, err = aplicadoTrasTomar(ctx, tx, id)
	return f, err
}

// aplicadoTrasTomar es lo aplicado a una factura que la transacción ya tomó
// (FOR UPDATE), leído en una sentencia aparte. En la misma sentencia que la
// toma no sirve: en READ COMMITTED, la que esperó el candado lee las otras
// tablas (los pagos, las notas, los ajustes) con la foto de antes de
// esperar, y no ve lo que grabó la que lo tenía (revisión del 29/12: una
// nota y un pago de $121.000 a la vez pagaban dos veces la factura).
func aplicadoTrasTomar(ctx context.Context, tx pgx.Tx, id string) (float64, error) {
	var aplicado jsmath.Num
	err := tx.QueryRow(ctx, `SELECT `+AplicadoA("f")+` FROM purchase_invoices f WHERE f.id = $1`, id).Scan(&aplicado)
	return float64(aplicado), err
}

// cubiertoTrasTomar es lo mismo para un ajuste que subió la deuda.
func cubiertoTrasTomar(ctx context.Context, tx pgx.Tx, id string) (float64, error) {
	var cubierto jsmath.Num
	err := tx.QueryRow(ctx, `SELECT `+ImputadoAlAjuste("m")+` FROM supplier_movements m WHERE m.id = $1`, id).Scan(&cubierto)
	return float64(cubierto), err
}

// loQueCargo es lo que la factura movió en la cuenta del proveedor: la suma
// de sus movimientos. Las cargadas antes de la 00101 que la migración no
// pudo atar a su movimiento no tienen ninguno: se reconstruye con la misma
// regla del alta.
func loQueCargo(ctx context.Context, tx pgx.Tx, id string, f facturaBloqueada) (float64, error) {
	var suma *jsmath.Num
	var cuantos int
	if err := tx.QueryRow(ctx, `SELECT sum(monto), count(*)::int FROM supplier_movements WHERE purchase_invoice_id = $1`, id).
		Scan(&suma, &cuantos); err != nil {
		return 0, err
	}
	if cuantos > 0 {
		return numOCero(suma), nil
	}
	ya, err := cargadoPorSusRecepciones(ctx, tx, id, f.receiptID)
	if err != nil {
		return 0, err
	}
	_, monto, _ := cargoDeFactura(f.tipo, f.total, f.receiptID != nil, ya, percepcionesDeFactura{})
	return monto, nil
}

// cargadoPorSusRecepciones es lo que cargaron en la cuenta todas las
// recepciones que cubre la factura (una o varias, H199).
func cargadoPorSusRecepciones(ctx context.Context, tx pgx.Tx, factura string, primera *string) (float64, error) {
	var n *jsmath.Num
	if err := tx.QueryRow(ctx, `
		SELECT sum(m.monto) FROM supplier_movements m
		WHERE m.goods_receipt_id IN (SELECT goods_receipt_id FROM purchase_invoice_receipts WHERE purchase_invoice_id = $1
		                             UNION SELECT $2::uuid WHERE $2::uuid IS NOT NULL)`, factura, primera).Scan(&n); err != nil {
		return 0, err
	}
	return numOCero(n), nil
}

// CorregirFactura cambia los datos de una factura cargada mal (el número,
// las fechas, los importes, el tipo) sin anularla. Si el total cambia, la
// diferencia va a la cuenta del proveedor como un ajuste atado a la factura;
// el libro IVA la lee de la factura, así que se corrige solo.
//
// No cambia el proveedor ni la recepción vinculada: eso es otra factura, y se
// anula y se carga de nuevo. Tampoco baja el total por debajo de lo que ya se
// le pagó.
func (s *Servicio) CorregirFactura(ctx context.Context, ses *auth.Sesion, id string, m map[string]any) (string, error) {
	motivo, _ := m["motivo"].(string)
	motivo = trimJS(motivo)
	if motivo == "" {
		return "", fallo("Poné el motivo: una corrección sin explicación no se puede revisar después.")
	}
	if !plataforma.UUIDValido(id) {
		return "", fallo("Esa factura no existe.")
	}
	d, err := leerFactura(m)
	if err != nil {
		return "", err
	}
	total := totalDeFactura(d)
	if total <= 0 {
		return "", fallo("La factura no puede sumar cero.")
	}
	emision, ok := LeerFecha(d.FechaEmision)
	if !ok {
		return "", plataforma.Invalido(map[string]string{"fechaEmision": "La fecha no es válida."})
	}
	var antes facturaBloqueada
	var diferencia float64
	var mesAntes string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f, err := bloquearFactura(ctx, tx, id)
		if err != nil {
			return err
		}
		antes = f
		if err := tx.QueryRow(ctx, `SELECT mes_de_dia(fecha_emision) FROM purchase_invoices WHERE id = $1`, id).Scan(&mesAntes); err != nil {
			return err
		}
		if f.anulada {
			return fallo("Esa factura está anulada: no se corrige.")
		}
		if d.SupplierID != f.supplierID {
			return fallo("Para cambiarle el proveedor, anulá la factura y cargala de nuevo.")
		}
		if f.receiptID != nil && (strings.HasPrefix(d.Tipo, "nota_credito") || strings.HasPrefix(d.Tipo, "nota_debito")) {
			return fallo("Una nota de crédito o de débito no cubre una recepción: la factura está vinculada a una.")
		}
		if f.pagado > 0 && strings.HasPrefix(d.Tipo, "nota_credito") {
			return fallo("Esa factura ya tiene pagos aplicados: no puede pasar a ser una nota de crédito.")
		}
		// Al revés (revisión del 29/12): una nota aplicada a una factura, o
		// que devolvió mercadería, que deja de ser nota dejaba la aplicación
		// o la devolución puestas con un comprobante que ahora suma deuda.
		if strings.HasPrefix(f.tipo, "nota_credito") && !strings.HasPrefix(d.Tipo, "nota_credito") {
			var aplicadaA *string
			var devolvio bool
			if err := tx.QueryRow(ctx, `
				SELECT (SELECT lpad(a.punto_venta::text, 4, '0') || '-' || lpad(a.numero::text, 8, '0') FROM purchase_invoices a WHERE a.id = n.aplica_a_id),
				  EXISTS (SELECT 1 FROM purchase_return_items d WHERE d.purchase_invoice_id = n.id)
				FROM purchase_invoices n WHERE n.id = $1`, id).Scan(&aplicadaA, &devolvio); err != nil {
				return err
			}
			if aplicadaA != nil {
				return fallo("Esa nota de crédito está aplicada a la factura " + *aplicadaA + ": no puede pasar a ser otro comprobante. Si de verdad era una factura, anulala y cargala de nuevo.")
			}
			if devolvio {
				return fallo("Esa nota de crédito devolvió mercadería: no puede pasar a ser otro comprobante. Si de verdad era una factura, anulala (vuelve la mercadería al stock) y cargala de nuevo.")
			}
		}
		if f.pagado-total > 0.01 {
			return fallo("Ya se le pagaron " + Monto(f.pagado) + " a esta factura: el total no puede quedar por debajo.")
		}
		cae, err := revisarCae(ctx, tx, d.Tipo, d.Cae, id)
		if err != nil {
			return err
		}
		d.Cae = cae
		cargado, err := loQueCargo(ctx, tx, id, f)
		if err != nil {
			return err
		}
		ya, err := cargadoPorSusRecepciones(ctx, tx, id, f.receiptID)
		if err != nil {
			return err
		}
		_, nuevo, _ := cargoDeFactura(d.Tipo, total, f.receiptID != nil, ya, percepcionesDeFactura{})
		diferencia = jsmath.Redondear2(nuevo - cargado)
		var dias int32
		if err := tx.QueryRow(ctx, `SELECT dias_pago FROM suppliers WHERE id = $1`, f.supplierID).Scan(&dias); err != nil {
			return err
		}
		vence, err := vencimientoDe(d, emision, int(dias))
		if err != nil {
			return err
		}
		percepcionIva, percepcionIibb := "percepcion_iva", "percepcion_iibb"
		if d.conPercepciones {
			percepcionIva, percepcionIibb = jsmath.Fijo2(d.PercepcionIva)+"::numeric", jsmath.Fijo2(d.PercepcionIibb)+"::numeric"
		}
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_invoices SET tipo = $2::tipo_comprobante_compra, punto_venta = $3, numero = $4, fecha_emision = $5,
			  fecha_vencimiento = $6, cae = $7, neto = $8::numeric, iva21 = $9::numeric, iva105 = $10::numeric, iva27 = $11::numeric,
			  exento = $12::numeric, percepciones = $13::numeric, total = $14::numeric, observaciones = $15,
			  percepcion_iva = `+percepcionIva+`, percepcion_iibb = `+percepcionIibb+`, updated_at = now()
			WHERE id = $1`,
			id, d.Tipo, int64(d.PuntoVenta), int64(d.Numero), emision, vence, d.Cae, jsmath.Fijo2(d.Neto), jsmath.Fijo2(d.Iva21),
			jsmath.Fijo2(d.Iva105), jsmath.Fijo2(d.Iva27), jsmath.Fijo2(d.Exento), jsmath.Fijo2(d.Percepciones), jsmath.Fijo2(total),
			d.Observaciones); err != nil {
			return err
		}
		if esCero(diferencia) {
			return nil
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO supplier_movements (supplier_id, tipo, monto, referencia, detalle, created_by_user_id, purchase_invoice_id)
			VALUES ($1, 'ajuste', $2::numeric, $3, $4, $5, $6)`,
			f.supplierID, jsmath.Fijo2(diferencia), NumeroDeCompra(int64(d.PuntoVenta), int64(d.Numero)),
			"Corrección de la factura: "+motivo, ses.UserID, id)
		return err
	})
	if mes, cerrado := plataforma.MesCerrado(err); cerrado {
		return "", fallo(mensajeDeCompraCerrada(antes.tipo, mes, mes == mesAntes))
	}
	if err != nil {
		return "", errorDeFactura(err)
	}
	numero := NumeroDeCompra(int64(antes.puntoVenta), int64(antes.numero))
	desc := "Corrigió la factura " + numero + " de " + antes.proveedor + " (" + motivo + ")"
	if !esCero(diferencia) {
		desc += "; total de " + Monto(antes.total) + " a " + Monto(total)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "factura_compra", id, desc, struct {
		Motivo     string  `json:"motivo"`
		TotalAntes float64 `json:"totalAntes"`
		Total      float64 `json:"total"`
	}{motivo, antes.total, total})
	if esCero(diferencia) {
		return "Factura corregida.", nil
	}
	return "Factura corregida: la cuenta de " + antes.proveedor + " se ajustó en " + Monto(diferencia) + ".", nil
}

// mensajeDeCompraCerrada es el porqué de una corrección que el candado del
// mes cerrado frenó (01310), con el camino correcto: lo fiscal de un mes que
// ya tiene el estudio no se reescribe; si vino mal, va un comprobante nuevo
// con fecha de hoy.
func mensajeDeCompraCerrada(tipo, mes string, eraDeEseMes bool) string {
	cual := "La factura"
	if strings.HasPrefix(tipo, "nota_credito") {
		cual = "La nota de crédito"
	} else if strings.HasPrefix(tipo, "nota_debito") {
		cual = "La nota de débito"
	}
	if !eraDeEseMes {
		return "La fecha nueva es de " + plataforma.NombreDelMes(mes) + ", que está cerrado: el comprobante no puede pasar a ese mes."
	}
	return cual + " es de " + plataforma.NombreDelMes(mes) + ", que está cerrado: el tipo, los importes, el CAE y el número ya los tiene el estudio. " +
		"Si vino mal, pedile al proveedor una nota de crédito o de débito y cargala con fecha de hoy."
}

// AnularFactura deshace una factura cargada por error, con el molde de
// AnularPago: la factura queda (con su motivo) pero deja de contar.
//
//   - La cuenta del proveedor vuelve con un ajuste por lo que la factura
//     cargó (el total o, si cubría una recepción, la diferencia: la deuda de
//     la recepción queda).
//   - Sale del libro IVA compras (lo lee filtrando las anuladas).
//   - Los pagos que la cancelaban no se tocan: se les sacan las
//     aplicaciones a esta factura y quedan a cuenta, para aplicarlos a otra.
//   - La recepción vinculada queda libre para la factura correcta.
//   - El número queda libre: la correcta se carga con el mismo.
func (s *Servicio) AnularFactura(ctx context.Context, ses *auth.Sesion, id, motivo string) (string, error) {
	motivo = trimJS(motivo)
	if motivo == "" {
		return "", fallo("Poné el motivo: una anulación sin explicación no se puede revisar después.")
	}
	if !plataforma.UUIDValido(id) {
		return "", fallo("Esa factura no existe.")
	}
	var f facturaBloqueada
	var cargado float64
	err := plataforma.EnTransaccion(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		f, err = bloquearFactura(ctx, tx, id)
		if err != nil {
			return err
		}
		if f.anulada {
			return fallo("Esa factura ya estaba anulada.")
		}
		cargado, err = loQueCargo(ctx, tx, id, f)
		if err != nil {
			return err
		}
		// Con pagos aplicados, lo que dice Reglas del negocio: quedan a cuenta
		// del proveedor (lo de siempre) o la anulación se frena hasta anular
		// esos pagos.
		var aplicado jsmath.Num
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(importe), 0) FROM supplier_payment_allocations WHERE purchase_invoice_id = $1`,
			id).Scan(&aplicado); err != nil {
			return err
		}
		if aplicado.F() > 0.005 {
			var regla string
			_ = tx.QueryRow(ctx, `SELECT valor FROM site_settings WHERE clave = 'anular_compra_con_pagos'`).Scan(&regla)
			if regla == "bloquear" {
				return fallo("Esta factura tiene " + Monto(aplicado.F()) + " pagados: anulá primero esos pagos.")
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM supplier_payment_allocations WHERE purchase_invoice_id = $1`, id); err != nil {
			return err
		}
		if !esCero(cargado) {
			if _, err := tx.Exec(ctx, `
				INSERT INTO supplier_movements (supplier_id, tipo, monto, referencia, detalle, created_by_user_id, purchase_invoice_id)
				VALUES ($1, 'ajuste', $2::numeric, $3, $4, $5, $6)`,
				f.supplierID, jsmath.Fijo2(-cargado), NumeroDeCompra(int64(f.puntoVenta), int64(f.numero)),
				"Anulación de la factura: "+motivo, ses.UserID, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_receipts WHERE purchase_invoice_id = $1`, id); err != nil {
			return err
		}
		// Lo que devolvía una nota de crédito vuelve al stock.
		if err := deshacerDevolucion(ctx, tx, ses, id, motivo); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_invoices SET aplica_a_id = NULL, updated_at = now() WHERE aplica_a_id = $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE purchase_invoices SET anulada_at = now(), motivo_anulacion = $2, anulada_por_user_id = $3, receipt_id = NULL,
			  aplica_a_id = NULL, updated_at = now()
			WHERE id = $1`, id, motivo, ses.UserID)
		return err
	})
	if err != nil {
		return "", err
	}
	numero := NumeroDeCompra(int64(f.puntoVenta), int64(f.numero))
	desc := "Anuló la factura " + numero + " de " + f.proveedor + " por " + Monto(f.total) + " (" + motivo + ")"
	// La recepción con lo que se lee: el remito y el día, no el uuid crudo
	// (mes 23). El id va en los datos de la bitácora.
	if f.receiptID != nil {
		var rotulo string
		if err := s.pool.QueryRow(ctx, `SELECT CASE WHEN coalesce(trim(numero_remito), '') <> ''
			  THEN 'del remito ' || trim(numero_remito) || ' (' || to_char(fecha AT TIME ZONE 'America/Argentina/Buenos_Aires', 'DD/MM/YYYY') || ')'
			  ELSE 'del ' || to_char(fecha AT TIME ZONE 'America/Argentina/Buenos_Aires', 'DD/MM/YYYY') END
			FROM goods_receipts WHERE id = $1`, *f.receiptID).Scan(&rotulo); err == nil {
			desc += "; cubría la recepción " + rotulo
		}
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaAnular, "factura_compra", id, desc, struct {
		Motivo    string  `json:"motivo"`
		Devuelto  float64 `json:"devuelto"`
		Liberado  float64 `json:"liberado"`
		Recepcion *string `json:"recepcion"`
	}{motivo, cargado, f.pagado, f.receiptID})
	ok := "Factura anulada: salió del libro IVA"
	if !esCero(cargado) {
		ok += " y la cuenta de " + f.proveedor + " bajó " + Monto(math.Abs(cargado))
		if cargado < 0 {
			ok = "Factura anulada: salió del libro IVA y la cuenta de " + f.proveedor + " volvió a subir " + Monto(math.Abs(cargado))
		}
	}
	ok += "."
	if f.pagado > 0.009 {
		ok += " Los " + Monto(f.pagado) + " que se le habían pagado quedaron a cuenta, sin aplicar."
	}
	return ok, nil
}

// diaArgentino es el aaaa-mm-dd argentino de un instante.
func diaArgentino(t time.Time) string { return t.In(fiscal.Argentina).Format("2006-01-02") }

// nombreDelProveedor es el nombre para la bitácora («» si no está).
func (s *Servicio) nombreDelProveedor(ctx context.Context, id string) string {
	var nombre string
	_ = s.pool.QueryRow(ctx, `SELECT nombre FROM suppliers WHERE id::text = $1`, id).Scan(&nombre)
	return nombre
}
