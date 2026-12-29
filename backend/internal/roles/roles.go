// Package roles dice qué rol del panel entra a cada pantalla: lib/roles.ts,
// la fuente única de permisos del panel.
//
// **Mientras convivan, el mapa está en los dos lados**, y
// testdata/golden/roles (generado del TS por scripts/golden/roles.ts) es lo
// que asegura que digan lo mismo: si se cambia uno sin el otro, el test
// falla. Al terminar la mudanza queda solo este.
//
// Las rutas son las de las pantallas de Next. La API de Go las usa para dos
// cosas: a quién avisar de algo que se ve en una pantalla (push, tiempo
// real), y para que cada ruta de la API exija los mismos roles que la
// pantalla que la usa.
package roles

import (
	"slices"
	"strings"

	"mjbj/internal/sqlc"
)

// Acceso es ACCESO de lib/roles.ts. Adentro de una carpeta manda la clave más
// larga: /admin/cortes/tarifas es solo del admin aunque /admin/cortes deje
// entrar al aserradero.
var Acceso = map[string][]sqlc.StaffRole{
	"/admin":                           {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito},
	"/admin/pedidos":                   {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito},
	"/admin/whatsapp":                  {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/whatsapp/configuracion":    {sqlc.StaffRoleAdmin},
	"/admin/presupuestos":              {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/cortes":                    {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero},
	"/mostrador":                       {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/atencion":                        {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/taller":                          {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero},
	"/admin/productos":                 {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/productos/rubros":          {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/stock":                     {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito},
	"/admin/stock/inventario":          {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito},
	"/admin/retazos":                   {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero},
	"/admin/precios":                   {sqlc.StaffRoleAdmin},
	"/admin/clientes":                  {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/profesionales":             {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/catalogo-moldava":          {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/mayoristas":                {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/documentacion":             {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/contenido":                 {sqlc.StaffRoleAdmin},
	"/admin/eventos":                   {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/pagos":                     {sqlc.StaffRoleAdmin},
	"/admin/facturacion":               {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/facturacion/nueva":         {sqlc.StaffRoleAdmin},
	"/admin/arca":                      {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/arca/configuracion":        {sqlc.StaffRoleAdmin},
	"/admin/arca/libro-iva":            {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/arca/libro-iva-compras":    {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/avisos":                    {sqlc.StaffRoleAdmin},
	"/admin/campanas":                  {sqlc.StaffRoleAdmin},
	"/admin/caja":                      {sqlc.StaffRoleAdmin},
	"/admin/proveedores":               {sqlc.StaffRoleAdmin},
	"/admin/recepciones":               {sqlc.StaffRoleAdmin, sqlc.StaffRoleDeposito},
	"/admin/recepciones/nueva":         {sqlc.StaffRoleAdmin},
	"/admin/compras":                   {sqlc.StaffRoleAdmin},
	"/admin/compras/ordenes":           {sqlc.StaffRoleAdmin},
	"/admin/compras/facturas":          {sqlc.StaffRoleAdmin},
	"/admin/compras/pagos":             {sqlc.StaffRoleAdmin},
	"/admin/compras/gastos":            {sqlc.StaffRoleAdmin},
	"/admin/cheques":                   {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/cierre":                    {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/reportes":                  {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/reportes/reposicion":       {sqlc.StaffRoleAdmin},
	"/admin/reportes/productos":        {sqlc.StaffRoleAdmin},
	"/admin/reportes/compras-y-ventas": {sqlc.StaffRoleAdmin},
	"/admin/reportes/sucursales":       {sqlc.StaffRoleAdmin, sqlc.StaffRoleContador},
	"/admin/clientes/sin-comprar":      {sqlc.StaffRoleAdmin},
	"/admin/stock/perdidas":            {sqlc.StaffRoleAdmin},
	"/admin/sitio":                     {sqlc.StaffRoleAdmin},
	"/admin/consultas":                 {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor},
	"/admin/sucursales":                {sqlc.StaffRoleAdmin},
	"/admin/envios":                    {sqlc.StaffRoleAdmin},
	"/admin/reparto":                   {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito},
	"/admin/reglas":                    {sqlc.StaffRoleAdmin},
	"/admin/cortes/tarifas":            {sqlc.StaffRoleAdmin},
	"/admin/cortes/nuevo":              {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito},
	"/admin/cortes/mantenimiento":      {sqlc.StaffRoleAdmin, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero},
	"/admin/compras/reponer":           {sqlc.StaffRoleAdmin},
	"/admin/precios/formas-de-pago":    {sqlc.StaffRoleAdmin},
	"/admin/migracion":                 {sqlc.StaffRoleAdmin},
	"/admin/bitacora":                  {sqlc.StaffRoleAdmin},
	"/admin/sistema":                   {sqlc.StaffRoleAdmin},
	"/admin/configuracion":             {sqlc.StaffRoleAdmin},
	"/admin/correos":                   {sqlc.StaffRoleAdmin},
	"/admin/conexiones":                {sqlc.StaffRoleAdmin},
	"/admin/claude":                    {sqlc.StaffRoleAdmin},
	"/admin/exportar":                  {sqlc.StaffRoleAdmin},
	"/admin/personal":                  {sqlc.StaffRoleAdmin},
	"/admin/ayuda":                     {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero, sqlc.StaffRoleContador},
	"/admin/mi-contrasena":             {sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero, sqlc.StaffRoleContador},
}

// Operativos es OPERATIVOS de lib/roles.ts: todo el personal menos el
// contador. Es lo que deja entrar una ruta sin declarar y lo que pide
// auth.ExigirStaff: el contador entra solo a lo que lo nombra en Acceso.
var Operativos = []sqlc.StaffRole{sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito, sqlc.StaffRoleAserradero}

// EsContador dice si la sesión es del contador: de lo que ve, solo el
// circuito blanco (repasada contable, decisión de Nahuel del 25/11).
func EsContador(rol *sqlc.StaffRole) bool {
	return rol != nil && *rol == sqlc.StaffRoleContador
}

// TodoElPersonal son todos los roles del panel, el contador incluido: lo
// que se lee en todas partes y no es de nadie (los datos del emisor).
var TodoElPersonal = append(append([]sqlc.StaffRole{}, Operativos...), sqlc.StaffRoleContador)

// SoloLectura es SOLO_LECTURA de lib/roles.ts: los roles que miran una
// pantalla sin cambiar nada (el contador, desde el 17/12/2026, en
// Facturación, ARCA, Cheques y Reportes).
var SoloLectura = []sqlc.StaffRole{sqlc.StaffRoleContador}

// QuienModifica son los roles de la pantalla que además pueden cambiar
// algo en ella: los de QuienEntra menos los de SoloLectura. Toda escritura
// de una pantalla que mira el contador lo usa en vez de QuienEntra
// (TestAccesoPorPantalla lo controla).
func QuienModifica(ruta string) []sqlc.StaffRole {
	var out []sqlc.StaffRole
	for _, r := range QuienEntra(ruta) {
		if !slices.Contains(SoloLectura, r) {
			out = append(out, r)
		}
	}
	return out
}

// ManejanPlata es MANEJAN_PLATA de lib/roles.ts: quién cobra, emite recibos
// y factura desde la ficha de un pedido. Pedidos lo abre también el depósito,
// que prepara y entrega pero no mueve plata (hasta T3 marcaba un pedido como
// cobrado sin recibo ni caja). También registran el rechazo de un cheque
// desde la ficha del cliente (H272), con el PIN de un admin.
var ManejanPlata = []sqlc.StaffRole{sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor}

// DecidenEnLaCola es DECIDEN_EN_LA_COLA de lib/roles.ts: quién marca un corte
// urgente, lo entrega, lo anula o lo corrige. Todos los de /admin/cortes
// menos el aserradero, que empieza y termina (mes simulado, H115: la ficha
// le dejaba marcar urgente y retirado aunque el taller se lo escondía).
var DecidenEnLaCola = []sqlc.StaffRole{sqlc.StaffRoleAdmin, sqlc.StaffRoleVendedor, sqlc.StaffRoleDeposito}

// QuienEntra son los roles de exactamente esa ruta, o nil si no está
// declarada (quienEntra del TS).
func QuienEntra(ruta string) []sqlc.StaffRole { return Acceso[ruta] }

// PuedeEntrar es puedeEntrar del TS: busca la clave más larga que contiene a
// la ruta; sin ninguna, entra todo el personal menos el contador.
func PuedeEntrar(ruta string, rol *sqlc.StaffRole) bool {
	if rol == nil {
		return false
	}
	var mejor []sqlc.StaffRole
	largo := -1
	for clave, permitidos := range Acceso {
		if ruta != clave && !strings.HasPrefix(ruta, clave+"/") {
			continue
		}
		if len(clave) > largo {
			largo = len(clave)
			mejor = permitidos
		}
	}
	if largo < 0 {
		return !EsContador(rol)
	}
	for _, r := range mejor {
		if r == *rol {
			return true
		}
	}
	return false
}

// InicioDelRol es a dónde va cada rol al entrar: el aserradero, a su
// pantalla; el contador, al cierre del mes; el resto, al panel.
func InicioDelRol(rol *sqlc.StaffRole) string {
	if rol != nil && *rol == sqlc.StaffRoleAserradero {
		return "/taller"
	}
	if EsContador(rol) {
		return "/admin/cierre"
	}
	return "/admin"
}
