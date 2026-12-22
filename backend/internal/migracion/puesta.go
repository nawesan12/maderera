package migracion

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Paso es un paso de la puesta en marcha: lo que hay que dejar listo antes
// del primer lunes, con a dónde se va a hacerlo.
type Paso struct {
	Clave   string `json:"clave"`
	Titulo  string `json:"titulo"`
	Detalle string `json:"detalle"`
	Href    string `json:"href"`
	Hecho   bool   `json:"hecho"`
}

// PuestaEnMarcha son los pasos en el orden en que conviene hacerlos y
// cuántos faltan.
type PuestaEnMarcha struct {
	Pasos  []Paso `json:"pasos"`
	Faltan int    `json:"faltan"`
}

// ClavesConAvisoPropio son los pasos que «Para hoy» ya pide con su propia
// tarjeta (el PIN y los avisos del teléfono): no se cuentan dos veces.
var ClavesConAvisoPropio = map[string]bool{"pin": true, "avisos": true}

// Consultador es lo que lee la puesta en marcha (el pool o una transacción).
type Consultador interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// LeerPuestaEnMarcha mira la base y dice qué está listo. No había ninguna
// guía: la dueña llegaba a Configuración y veía veintidós tarjetas sin saber
// por cuál empezar ni cuáles ya estaban (casos de la primera semana, 25).
// Lo que depende de otros (el certificado de ARCA, Mercado Pago, WhatsApp)
// no es un paso: está en Conexiones.
func LeerPuestaEnMarcha(ctx context.Context, c Consultador) (PuestaEnMarcha, error) {
	var fiscales, punto, pin, avisos, productos, stock, clientes, saldos, proveedores, cajas bool
	var empleados int
	err := c.QueryRow(ctx, `SELECT
		coalesce((SELECT nullif(trim(coalesce(cuit, '')), '') IS NOT NULL AND nullif(trim(coalesce(domicilio, '')), '') IS NOT NULL
			AND nullif(trim(coalesce(ingresos_brutos, '')), '') IS NOT NULL AND inicio_actividades IS NOT NULL
			FROM configuracion_fiscal LIMIT 1), false),
		EXISTS (SELECT 1 FROM puntos_venta WHERE activo),
		(SELECT count(*)::int FROM profiles WHERE role = 'staff' AND staff_role IS NOT NULL),
		EXISTS (SELECT 1 FROM "user" u JOIN profiles p ON p.user_id = u.id AND p.role = 'staff' AND p.staff_role = 'admin'
			WHERE u.pin_autorizacion IS NOT NULL),
		EXISTS (SELECT 1 FROM push_subscriptions ps JOIN profiles p ON p.user_id = ps.user_id
			WHERE p.role = 'staff' AND p.staff_role = 'admin'),
		EXISTS (SELECT 1 FROM product_variants v JOIN products p ON p.id = v.product_id WHERE p.active AND v.active),
		EXISTS (SELECT 1 FROM inventory WHERE qty <> 0),
		EXISTS (SELECT 1 FROM customers),
		EXISTS (SELECT 1 FROM account_movements WHERE referencia = $1),
		EXISTS (SELECT 1 FROM suppliers),
		EXISTS (SELECT 1 FROM pos_devices WHERE activo)`, ReferenciaSaldo).
		Scan(&fiscales, &punto, &empleados, &pin, &avisos, &productos, &stock, &clientes, &saldos, &proveedores, &cajas)
	if err != nil {
		return PuestaEnMarcha{}, err
	}
	pasos := []Paso{
		{"fiscales", "Datos de la empresa", "CUIT, domicilio, Ingresos Brutos e inicio de actividades", "/admin/arca/configuracion", fiscales},
		{"punto-de-venta", "Punto de venta de ARCA", "Con el último número del sistema viejo", "/admin/arca/configuracion", punto},
		{"productos", "Productos y precios", "Desde la planilla del sistema viejo", "/admin/migracion?que=productos", productos},
		{"stock", "Stock de cada sucursal", "La planilla de existencias o lo contado", "/admin/migracion?que=stock", stock},
		{"clientes", "Clientes", "Desde la planilla del sistema viejo", "/admin/migracion?que=clientes", clientes},
		{"saldos", "Saldos de cuenta corriente", "Lo que debe cada cliente el día del corte", "/admin/migracion?que=saldos", saldos},
		{"proveedores", "Proveedores", "Con lo que se les debe", "/admin/migracion?que=proveedores", proveedores},
		// Uno solo es la dueña: falta el resto.
		{"empleados", "Empleados", "Cada uno con su puesto y su contraseña", "/admin/personal", empleados > 1},
		{"pin", "Tu PIN de autorización", "Para autorizar descuentos en el mostrador", "/admin", pin},
		{"avisos", "Avisos en tu teléfono", "Ventas de la web, pedidos de PIN y el parte del día", "/admin/avisos", avisos},
		{"cajas", "Computadoras que cobran", "Vincular cada una con su sucursal", "/admin/caja#cajas", cajas},
	}
	p := PuestaEnMarcha{Pasos: pasos}
	for _, x := range pasos {
		if !x.Hecho {
			p.Faltan++
		}
	}
	return p, nil
}

// PuestaEnMarcha es LeerPuestaEnMarcha contra la base del servicio.
func (s *Servicio) PuestaEnMarcha(ctx context.Context) (PuestaEnMarcha, error) {
	return LeerPuestaEnMarcha(ctx, s.pool)
}
