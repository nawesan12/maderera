package checkout

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/cuit"
	"mjbj/internal/fiscal"
	"mjbj/internal/plataforma"
	"mjbj/internal/reglas"
	"mjbj/internal/sqlc"
	"mjbj/internal/zodjs"
)

// «¿Qué factura necesitás?» (pedido de Nahuel, 29/12): consumidor final,
// como siempre, o a un CUIT con sus datos. Lo valida Go: la pantalla
// (lib/checkout/factura.ts) repite las reglas y los mensajes solo para
// marcar el campo antes del viaje.

// Los dos valores del campo «factura».
const (
	FacturaConsumidorFinal = "consumidor_final"
	FacturaConCuit         = "cuit"
)

// Mensajes de la factura a un CUIT. Cortos: van al lado del campo.
const (
	MsjFacturaCuit      = "Escribí el CUIT, con o sin guiones."
	MsjFacturaCuitLargo = "El CUIT tiene 11 números."
	MsjFacturaCuitMal   = "Ese CUIT no es válido: revisá los números."
	MsjFacturaRazon     = "Escribí la razón social."
	MsjFacturaCondicion = "Elegí la condición frente al IVA."
	MsjFacturaCalle     = "Escribí la calle y el número."
	MsjFacturaLocalidad = "Escribí la localidad."
	MsjFacturaProvincia = "Elegí la provincia."
	MsjFacturaCodigo    = "Revisá el código postal."
	MsjFacturaCorreo    = "Revisá el correo para la factura."
	MsjFacturaConDni    = "Para facturar a un CUIT hace falta un CUIT, no un DNI."
)

// El código postal: los cuatro números de siempre o el CPA («B7600ABC»).
var reCodigoPostal = regexp.MustCompile(`^(?:\d{4}|[A-Za-z]\d{4}[A-Za-z]{3})$`)

// leerFactura lee los campos de la factura (después de los de siempre: el
// primer error de los datos de contacto sigue siendo el mismo que antes).
// Devuelve nil si es consumidor final.
func leerFactura(l *zodjs.Lector, m map[string]any, contacto string) *fiscal.FacturaPedida {
	tipo := l.Opcion("factura", zodjs.Opciones{Defecto: FacturaConsumidorFinal}, FacturaConsumidorFinal, FacturaConCuit)
	if tipo == nil || *tipo != FacturaConCuit {
		return nil
	}
	texto := func(campo string, max int) string {
		v, _ := m[campo].(string)
		v = zodjs.TrimJS(v)
		if zodjs.LargoJS(v) > max {
			l.Mal(campo, "Es demasiado largo.")
		}
		return v
	}
	f := &fiscal.FacturaPedida{}
	crudo := texto("facturaCuit", 20)
	digitos := cuit.SoloDigitos(crudo)
	switch {
	case crudo == "":
		l.Mal("facturaCuit", MsjFacturaCuit)
	case strings.Trim(crudo, "0123456789-. ") != "":
		l.Mal("facturaCuit", MsjFacturaCuitLargo)
	case len(digitos) == 7 || len(digitos) == 8:
		l.Mal("facturaCuit", MsjFacturaConDni)
	case len(digitos) != 11:
		l.Mal("facturaCuit", MsjFacturaCuitLargo)
	case !cuit.Valido(digitos):
		l.Mal("facturaCuit", MsjFacturaCuitMal)
	}
	f.Cuit = digitos
	if f.RazonSocial = texto("facturaRazonSocial", 160); zodjs.LargoJS(f.RazonSocial) < 2 {
		l.Mal("facturaRazonSocial", MsjFacturaRazon)
	}
	cond, _ := m["facturaCondicionIva"].(string)
	valida := false
	for _, c := range fiscal.CondicionesConCuit {
		valida = valida || c == cond
	}
	if !valida {
		l.Mal("facturaCondicionIva", MsjFacturaCondicion)
	}
	f.Condicion = cond
	if f.Calle = texto("facturaCalle", 160); zodjs.LargoJS(f.Calle) < 3 {
		l.Mal("facturaCalle", MsjFacturaCalle)
	}
	if f.Localidad = texto("facturaLocalidad", 80); zodjs.LargoJS(f.Localidad) < 2 {
		l.Mal("facturaLocalidad", MsjFacturaLocalidad)
	}
	if f.Provincia = texto("facturaProvincia", 60); !fiscal.EsProvincia(f.Provincia) {
		l.Mal("facturaProvincia", MsjFacturaProvincia)
	}
	if f.CodigoPostal = strings.ToUpper(texto("facturaCodigoPostal", 10)); !reCodigoPostal.MatchString(f.CodigoPostal) {
		l.Mal("facturaCodigoPostal", MsjFacturaCodigo)
	}
	// Sin correo propio para la factura, va al de la compra.
	if f.Email = texto("facturaEmail", 160); f.Email == "" {
		f.Email = contacto
	} else if !plataforma.CorreoValido(f.Email) {
		l.Mal("facturaEmail", MsjFacturaCorreo)
	}
	return f
}

// DatosParaFacturar es lo que precarga la pantalla de la compra: lo último
// que pidió esta cuenta (la dirección en partes) o, si nunca pidió, lo de su
// ficha; y qué letra sale con cada condición.
type DatosParaFacturar struct {
	// Factura: lo que se precarga, o nil si no hay nada (sin sesión, o la
	// ficha sin CUIT).
	Factura *fiscal.FacturaPedida `json:"factura"`
	// DeLaFicha: el CUIT de la ficha, para avisar si escribe otro (la
	// ficha no se pisa). Vacío si no tiene.
	CuitDeLaFicha string `json:"cuitDeLaFicha"`
	// Letras: qué factura sale con cada condición (la regla del
	// monotributista y la del emisor).
	Letras map[string]string `json:"letras"`
	// Provincias, en el orden del selector.
	Provincias []string `json:"provincias"`
}

// ParaFacturar es DatosParaFacturar para quien compra.
func (s *Servicio) ParaFacturar(ctx context.Context, q Quien) (*DatosParaFacturar, error) {
	d := &DatosParaFacturar{Letras: map[string]string{}, Provincias: fiscal.Provincias}
	for _, c := range append([]string{fiscal.ConsumidorFinal}, fiscal.CondicionesConCuit...) {
		l, err := reglas.LetraPara(ctx, s.pool, c)
		if err != nil {
			return nil, err
		}
		d.Letras[c] = l
	}
	cuenta, err := auth.CuentaDe(ctx, s.pool, q.Ses)
	if err != nil || cuenta == nil || !cuenta.Titular {
		// Una persona invitada no ve los datos fiscales del titular (como
		// en Mi cuenta): escribe los suyos.
		return d, err
	}
	var razon, cuitFicha, dir, correo *string
	var cond string
	err = s.pool.QueryRow(ctx, `SELECT razon_social, cuit, condicion_iva::text, direccion, email FROM customers WHERE id = $1`,
		cuenta.ClienteID).Scan(&razon, &cuitFicha, &cond, &dir, &correo)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if cuitFicha != nil {
		d.CuitDeLaFicha = cuit.SoloDigitos(*cuitFicha)
	}
	// Lo último que pidió esta cuenta, si es al CUIT de la ficha (o la ficha
	// no tiene): trae la dirección en partes.
	var u fiscal.FacturaPedida
	err = s.pool.QueryRow(ctx, `SELECT factura_condicion_iva::text, factura_cuit, factura_razon_social, coalesce(factura_calle, ''),
		coalesce(factura_localidad, ''), coalesce(factura_provincia, ''), coalesce(factura_codigo_postal, ''), coalesce(factura_email, '')
		FROM orders WHERE customer_id = $1 AND factura_cuit IS NOT NULL AND ($2 = '' OR factura_cuit = $2)
		ORDER BY created_at DESC LIMIT 1`, cuenta.ClienteID, d.CuitDeLaFicha).
		Scan(&u.Condicion, &u.Cuit, &u.RazonSocial, &u.Calle, &u.Localidad, &u.Provincia, &u.CodigoPostal, &u.Email)
	if err == nil {
		d.Factura = &u
		return d, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if d.CuitDeLaFicha == "" || len(d.CuitDeLaFicha) != 11 {
		return d, nil
	}
	f := &fiscal.FacturaPedida{Cuit: d.CuitDeLaFicha}
	for _, c := range fiscal.CondicionesConCuit {
		if c == cond {
			f.Condicion = c
		}
	}
	if razon != nil {
		f.RazonSocial = *razon
	}
	// La dirección de la ficha es un renglón suelto: va a la calle, y la
	// localidad, la provincia y el código se completan a mano.
	if dir != nil {
		f.Calle = *dir
	}
	if correo != nil {
		f.Email = *correo
	}
	d.Factura = f
	return d, nil
}

// guardarEnLaFicha anota en la ficha de quien compra los datos fiscales que
// pidió, **sin pisar** otros: solo si la ficha no tiene CUIT (o tiene el
// mismo) y lo fiscal no lo maneja la casa (ya facturó, mueve cuenta, o la
// regla datos_fiscales_del_cliente en «ninguno»: portal.ClienteDe). Si no,
// la ficha queda como estaba y esta compra se factura igual a lo pedido. La
// pantalla avisa antes cuando el CUIT es otro.
func (s *Servicio) guardarEnLaFicha(ctx context.Context, tx pgx.Tx, ses *auth.Sesion, cuenta *auth.Cuenta, f *fiscal.FacturaPedida) error {
	if !f.ConCuit() || cuenta == nil || !cuenta.Titular {
		return nil
	}
	var cuitFicha, razon, dir *string
	var cond string
	var fijos bool
	err := tx.QueryRow(ctx, `SELECT c.cuit, c.razon_social, c.condicion_iva::text, c.direccion,
		  c.limite_credito > 0
		    OR EXISTS (SELECT 1 FROM invoices i WHERE i.customer_id = c.id AND i.estado <> 'borrador')
		    OR EXISTS (SELECT 1 FROM account_movements m WHERE m.customer_id = c.id)
		FROM customers c WHERE c.id = $1 FOR NO KEY UPDATE`, cuenta.ClienteID).Scan(&cuitFicha, &razon, &cond, &dir, &fijos)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if fijos || reglas.Es(ctx, tx, reglas.DatosFiscalesDelCliente, "ninguno") {
		return nil
	}
	actual := ""
	if cuitFicha != nil {
		actual = cuit.SoloDigitos(*cuitFicha)
	}
	if actual != "" && actual != f.Cuit {
		return nil
	}
	nuevaDir := dir
	if dir == nil || strings.TrimSpace(*dir) == "" {
		d := f.Domicilio()
		nuevaDir = &d
	}
	if actual == f.Cuit && cond == f.Condicion && razon != nil && *razon == f.RazonSocial && nuevaDir == dir {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET cuit = $2, razon_social = $3, condicion_iva = $4::condicion_iva, direccion = $5,
		updated_at = now() WHERE id = $1`, cuenta.ClienteID, f.Cuit, f.RazonSocial, f.Condicion, nuevaDir); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE profiles SET cuit = $2, razon_social = $3, condicion_iva = $4::condicion_iva, updated_at = now()
		WHERE user_id = $1`, ses.UserID, f.Cuit, f.RazonSocial, f.Condicion); err != nil {
		return err
	}
	bitacora.Anotar(ctx, sqlc.New(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "cliente", cuenta.ClienteID,
		"El cliente cargó sus datos fiscales al comprar", map[string]any{
			"antes":   map[string]any{"razonSocial": razon, "cuit": cuitFicha, "condicionIva": cond},
			"despues": map[string]any{"razonSocial": f.RazonSocial, "cuit": f.Cuit, "condicionIva": f.Condicion},
		})
	return nil
}
