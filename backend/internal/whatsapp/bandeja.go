package whatsapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/fiscal"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
)

// La lectura de la bandeja (lib/dal/admin/whatsapp.ts): conversaciones de
// todos los clientes juntas, con su saldo al costado. Quien llama ya exigió
// el rol de la bandeja.

// Filtros de la bandeja.
var Filtros = []string{"todas", "para-contestar", "sin-leer", "mias", "sin-asignar", "derivadas", "resueltas"}

// ConversacionListada es una fila de la lista.
type ConversacionListada struct {
	ID                   string     `json:"id"`
	WaJid                string     `json:"waJid"`
	Nombre               string     `json:"nombre"`
	DisplayName          *string    `json:"displayName"`
	CustomerID           *string    `json:"customerId"`
	ClienteNombre        *string    `json:"clienteNombre"`
	ClienteTipo          *string    `json:"clienteTipo"`
	Estado               string     `json:"estado"`
	UltimoMensajeAt      *time.Time `json:"ultimoMensajeAt"`
	UltimoMensajePreview *string    `json:"ultimoMensajePreview"`
	UltimoEntranteAt     *time.Time `json:"ultimoEntranteAt"`
	NoLeidos             int32      `json:"noLeidos"`
	VentanaAbierta       bool       `json:"ventanaAbierta"`
	AsignadoAUserID      *string    `json:"asignadoAUserId"`
	AsignadoNombre       *string    `json:"asignadoNombre"`
	Baja                 bool       `json:"baja"`
	// ParaContestar: lo último lo escribió el cliente y el bot no va a
	// contestar porque la charla es de una persona (derivada, asignada o con
	// alguien que escribió desde el panel hace poco: botPuedeHablar). La
	// bandeja no lo marcaba y el pedido de corte quedaba sin respuesta (mes 23).
	ParaContestar bool `json:"paraContestar"`
	// Motivo es por qué el bot la pasó a una persona («Factura A: CUIT…»,
	// «pide hablar con alguien»), solo si sigue derivada. Estaba en la
	// conversación pero no en la lista: a la mañana, con quince derivadas,
	// había que abrirlas de a una para saber cuál apuraba (bandeja, caso 1).
	Motivo *string `json:"motivo"`
}

// paraContestarSQL es «lo último es del cliente y el bot no contesta»: la
// misma condición de botPuedeHablar (bot.go), sobre la fila c. O el bot la
// pasó a la bandeja («te contesta una persona por acá») y nadie la tomó: lo
// último es el pase del bot, pero el cliente espera (registro de
// derivaciones, 01240). Con el enlace al número humano, la charla sigue en
// el otro teléfono: no espera acá.
//
// El pase espera mientras se le puede contestar: con la ventana de 24 h
// cerrada (o un envío que Meta rechazó por la ventana después del pase), la
// derivación que nadie tomó ya no se contesta desde acá con texto libre, y
// quedaba para siempre en «Para contestar» y en el contador (revisión del
// 27/12). Si el cliente vuelve a escribir, entra por la primera condición.
const paraContestarSQL = `(c.estado = 'abierta' and ((c.ultimo_entrante_at is not null and c.ultimo_entrante_at >= coalesce(c.ultimo_mensaje_at, c.ultimo_entrante_at)
		         and (c.bot_estado <> 'activo' or c.asignado_a_user_id is not null or exists (
		           select 1 from whatsapp_mensajes m where m.conversacion_id = c.id and m.direccion = 'saliente'
		             and coalesce(m.origen, '') in ('panel', 'telefono', 'aviso') and m.ocurrido_at > now() - interval '12 hours'
		             and m.ocurrido_at > coalesce(c.bot_devuelto_at, '-infinity'::timestamptz))))
		       or (c.bot_estado = 'derivada' and c.ultimo_entrante_at > now() - interval '24 hours'
		           and exists (select 1 from whatsapp_derivaciones d where d.conversacion_id = c.id
		             and d.terminada_at is null and d.tomada_at is null and d.via = 'panel'
		             and not exists (select 1 from whatsapp_mensajes f where f.conversacion_id = c.id and f.direccion = 'saliente'
		               and f.estado = 'fallido' and f.error_codigo in (131047, 470) and coalesce(f.estado_at, f.ocurrido_at) >= d.at)))))`

// ListarConversaciones son las 150 más recientes del filtro.
func (s *Servicio) ListarConversaciones(ctx context.Context, filtro, usuarioID string) ([]ConversacionListada, error) {
	cond := `c.estado = 'abierta'`
	orden := `c.ultimo_mensaje_at desc nulls last`
	args := []any{}
	switch filtro {
	case "resueltas":
		cond = `c.estado = 'cerrada'`
	case "para-contestar":
		// Las que esperan a una persona, la que más esperó primero: es el
		// orden en que se contestan a la mañana (bandeja, caso 1).
		cond = paraContestarSQL
		orden = `c.ultimo_entrante_at asc`
	case "sin-leer":
		cond += ` and c.no_leidos > 0`
	case "mias":
		cond += ` and c.asignado_a_user_id = $1`
		args = append(args, usuarioID)
	case "sin-asignar":
		cond += ` and c.asignado_a_user_id is null`
	case "derivadas":
		// Las que el bot pasó a una persona y nadie tomó: a donde lleva
		// «conversación derivada sin asignar» del inicio (mes simulado,
		// M3S2-020; «Sin asignar» abría también las que atiende el bot).
		cond += ` and c.asignado_a_user_id is null and c.bot_estado = 'derivada'`
	}
	return s.listar(ctx, cond, orden, 150, args...)
}

// BuscarConversaciones busca por nombre, teléfono o lo último que se dijo
// entre todas, también las resueltas (bandeja, caso 12): la búsqueda de la
// lista miraba solo las 150 que ya estaban en pantalla, y el cliente de
// hace dos meses no aparecía.
func (s *Servicio) BuscarConversaciones(ctx context.Context, texto string) ([]ConversacionListada, error) {
	termino := cortarJS(trimJS(texto), 60)
	if largoJS(termino) < 2 {
		return []ConversacionListada{}, nil
	}
	// Los comodines de LIKE se toman como letras: «50%» no trae todas.
	patron := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(termino) + "%"
	dig := SoloDigitos(termino)
	return s.listar(ctx, `(cu.nombre ilike $1 or cu.razon_social ilike $1 or c.display_name ilike $1 or c.ultimo_mensaje_preview ilike $1
		or ($2 and (regexp_replace(c.wa_jid, '\D', '', 'g') like $3 or regexp_replace(coalesce(cu.telefono, ''), '\D', '', 'g') like $3)))`,
		`c.ultimo_mensaje_at desc nulls last`, 50, patron, len(dig) >= 4, "%"+dig+"%")
}

func (s *Servicio) listar(ctx context.Context, cond, orden string, limite int, args ...any) ([]ConversacionListada, error) {
	r, err := s.pool.Query(ctx, `
		select c.id, c.wa_jid, c.display_name, c.customer_id, cu.nombre, cu.tipo::text, c.estado::text, c.ultimo_mensaje_at,
		       c.ultimo_mensaje_preview, c.ultimo_entrante_at, c.no_leidos, c.asignado_a_user_id, u.name, c.baja_at is not null,
		       `+paraContestarSQL+`,
		       case when c.estado = 'abierta' and c.bot_estado = 'derivada' then nullif(trim(c.bot_motivo), '') end
		  from whatsapp_conversaciones c
		  left join customers cu on cu.id = c.customer_id
		  left join "user" u on u.id = c.asignado_a_user_id
		 where `+cond+`
		 order by `+orden+`
		 limit `+fmt.Sprint(limite), args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	ahora := s.ahora()
	out := []ConversacionListada{}
	for r.Next() {
		var c ConversacionListada
		if err := r.Scan(&c.ID, &c.WaJid, &c.DisplayName, &c.CustomerID, &c.ClienteNombre, &c.ClienteTipo, &c.Estado, &c.UltimoMensajeAt,
			&c.UltimoMensajePreview, &c.UltimoEntranteAt, &c.NoLeidos, &c.AsignadoAUserID, &c.AsignadoNombre, &c.Baja, &c.ParaContestar, &c.Motivo); err != nil {
			return nil, err
		}
		c.Nombre = oTexto(primero(c.ClienteNombre, c.DisplayName), "Sin identificar")
		c.VentanaAbierta = VentanaAbierta(c.UltimoEntranteAt, ahora)
		out = append(out, c)
	}
	return out, r.Err()
}

// Contadores son los números de los filtros.
type Contadores struct {
	SinLeer    int `json:"sinLeer"`
	Mias       int `json:"mias"`
	SinAsignar int `json:"sinAsignar"`
	// ParaContestar son las que esperan a una persona (bandeja, caso 1).
	ParaContestar int `json:"paraContestar"`
}

// ContarBandeja son los contadores de los filtros.
func (s *Servicio) ContarBandeja(ctx context.Context, usuarioID string) (Contadores, error) {
	var c Contadores
	err := s.pool.QueryRow(ctx, `select
		(count(*) filter (where c.no_leidos > 0))::int, (count(*) filter (where c.asignado_a_user_id = $1))::int,
		(count(*) filter (where c.asignado_a_user_id is null))::int, (count(*) filter (where `+paraContestarSQL+`))::int
		from whatsapp_conversaciones c where c.estado = 'abierta'`, usuarioID).Scan(&c.SinLeer, &c.Mias, &c.SinAsignar, &c.ParaContestar)
	return c, err
}

// Citado es el mensaje al que responde otro.
type Citado struct {
	ID        string `json:"id"`
	Cuerpo    string `json:"cuerpo"`
	Direccion string `json:"direccion"`
}

// MensajeDeLaBandeja es una burbuja.
type MensajeDeLaBandeja struct {
	ID              string          `json:"id"`
	Direccion       string          `json:"direccion"`
	Tipo            string          `json:"tipo"`
	WaMessageID     *string         `json:"waMessageId"`
	Cuerpo          string          `json:"cuerpo"`
	MediaURL        *string         `json:"mediaUrl"`
	MediaTipo       *string         `json:"mediaTipo"`
	MediaMime       *string         `json:"mediaMime"`
	MediaNombre     *string         `json:"mediaNombre"`
	MediaEstado     *string         `json:"mediaEstado"`
	MediaBytes      *int32          `json:"mediaBytes"`
	Datos           json.RawMessage `json:"datos"`
	Citado          *Citado         `json:"citado"`
	ReaccionCliente *string         `json:"reaccionCliente"`
	ReaccionNuestra *string         `json:"reaccionNuestra"`
	Estado          string          `json:"estado"`
	ErrorCodigo     *int32          `json:"errorCodigo"`
	ErrorDetalle    *string         `json:"errorDetalle"`
	Plantilla       *string         `json:"plantilla"`
	Origen          *string         `json:"origen"`
	EnviadoPor      *string         `json:"enviadoPor"`
	CobroCategoria  *string         `json:"cobroCategoria"`
	Cobrable        *bool           `json:"cobrable"`
	Importado       bool            `json:"importado"`
	OcurridoAt      time.Time       `json:"ocurridoAt"`
	// ComprobanteDe es el pedido en el que se cargó este archivo como
	// comprobante (01100).
	ComprobanteDe *string `json:"comprobanteDe,omitempty"`
	// ComprobanteEstado es cómo quedó ese cobro (en_revision, aprobado,
	// rechazado…): la burbuja decía «en revisión» después de acreditarlo.
	ComprobanteEstado *string `json:"comprobanteEstado,omitempty"`
}

// PedidoDelCliente es uno de los últimos pedidos, al costado de la charla.
type PedidoDelCliente struct {
	ID        string    `json:"id"`
	Numero    string    `json:"numero"`
	Estado    string    `json:"estado"`
	Total     string    `json:"total"`
	CreatedAt time.Time `json:"createdAt"`
	Sucursal  *string   `json:"sucursal"`
}

// DocumentoListado es un papel del cliente que se puede mandar.
type DocumentoListado struct {
	Tipo        string     `json:"tipo"`
	ID          string     `json:"id"`
	Titulo      string     `json:"titulo"`
	Detalle     string     `json:"detalle"`
	Descripcion string     `json:"descripcion"`
	Fecha       *time.Time `json:"fecha"`
	// Datos son los de la plantilla que se completan solos al elegirlo
	// (M4-027: el presupuesto dejaba vacíos el número, el total y el
	// vencimiento, y había que tipearlos).
	Datos map[string]string `json:"datos,omitempty"`
}

// DetalleConversacion es una conversación con sus mensajes y el cliente.
type DetalleConversacion struct {
	ID               string     `json:"id"`
	WaJid            string     `json:"waJid"`
	DisplayName      *string    `json:"displayName"`
	CustomerID       *string    `json:"customerId"`
	OrderID          *string    `json:"orderId"`
	Estado           string     `json:"estado"`
	Notas            *string    `json:"notas"`
	UltimoEntranteAt *time.Time `json:"ultimoEntranteAt"`
	NoLeidos         int32      `json:"noLeidos"`
	AsignadoAUserID  *string    `json:"asignadoAUserId"`
	BajaAt           *time.Time `json:"bajaAt"`
	BajaDetalle      *string    `json:"bajaDetalle"`
	ResueltaAt       *time.Time `json:"resueltaAt"`
	BotEstado        string     `json:"botEstado"`
	// BotMotivo es por qué el bot la pasó a una persona (mes 23).
	BotMotivo *string `json:"botMotivo"`
	// BotCalla dice por qué el bot no contesta aunque esté «activo»:
	// «asignada» (alguien la tomó) o «reciente» (le escribieron desde el
	// panel o el teléfono hace menos de 12 horas). La franja decía «Contesta
	// el bot» y no había cómo devolvérsela (bandeja, caso 4). Vacío si
	// contesta el bot o si está derivada (eso lo dice BotEstado).
	BotCalla string `json:"botCalla"`
	// BotVuelveAt es cuándo vuelve a contestar solo, con «reciente».
	BotVuelveAt *time.Time `json:"botVuelveAt"`
	// Derivaciones son las últimas veces que el bot la pasó a una persona,
	// la más nueva primero: la ficha dice cuándo y por qué, y qué pasó.
	Derivaciones []DerivacionDeLaConversacion `json:"derivaciones"`
	// EnRevision son los presupuestos que armó el bot y esperan que una
	// persona los mire y los mande (bandeja, caso 2).
	EnRevision []PresupuestoEnRevision `json:"enRevision"`
	// CortesEnRevision son los cortes que el bot armó o recibió por acá y
	// nadie pasó a corte ni cotizó: el enlace iba como texto en la burbuja,
	// sin cómo abrirlo desde la bandeja (bandeja, caso 3).
	CortesEnRevision []CorteEnRevision `json:"cortesEnRevision"`
	ClienteNombre    *string           `json:"clienteNombre"`
	ClienteTipo      *string           `json:"clienteTipo"`
	// ClienteLista es la lista de precios propia, si no es la general: el
	// chip dice «Constructora» y no «Profesional» a todos (como el portal).
	ClienteLista    *string `json:"clienteLista"`
	ClienteTelefono *string `json:"clienteTelefono"`
	ClienteEmail    *string `json:"clienteEmail"`
	ClienteLimite   *string `json:"clienteLimite"`
	ClienteEstado   *string `json:"clienteEstado"`
	// ClienteBloqueado: la cuenta corriente está bloqueada; el costado lo
	// dice en vez del límite (M3S1-017).
	ClienteBloqueado bool                 `json:"clienteBloqueado"`
	Conocidos        map[string]string    `json:"conocidos"`
	Nombre           string               `json:"nombre"`
	SinNumero        bool                 `json:"sinNumero"`
	VentanaAbierta   bool                 `json:"ventanaAbierta"`
	Mensajes         []MensajeDeLaBandeja `json:"mensajes"`
	Saldo            float64              `json:"saldo"`
	LimiteCredito    float64              `json:"limiteCredito"`
	Pedidos          []PedidoDelCliente   `json:"pedidos"`
	Documentos       []DocumentoListado   `json:"documentos"`
	// ParaComprobante son los pedidos de este teléfono o esta ficha con algo
	// para pagar por transferencia: a los que se les puede cargar una foto o
	// un PDF de la charla como comprobante (comprobante.go).
	ParaComprobante []PedidoParaComprobante `json:"paraComprobante,omitempty"`
}

// PresupuestoEnRevision es un presupuesto del bot que espera a una persona.
type PresupuestoEnRevision struct {
	ID     string  `json:"id"`
	Numero string  `json:"numero"`
	Total  float64 `json:"total"`
	// Detalle es lo que lleva, en un renglón («3 × Fenólico 18 mm»).
	Detalle   string    `json:"detalle"`
	CreatedAt time.Time `json:"createdAt"`
}

// CorteEnRevision es una consulta de corte de la conversación que espera a
// una persona.
type CorteEnRevision struct {
	Token     string    `json:"token"`
	Material  string    `json:"material"`
	Piezas    int       `json:"piezas"`
	CreatedAt time.Time `json:"createdAt"`
}

// cortesEnRevision son las consultas de corte atadas a la conversación, de
// los últimos 30 días, sin orden de corte ni precio.
func (s *Servicio) cortesEnRevision(ctx context.Context, convID string) ([]CorteEnRevision, error) {
	r, err := s.pool.Query(ctx, `
		select c.token, c.material, c.created_at,
		       (coalesce((select sum((x->>'cantidad')::numeric) from jsonb_array_elements(c.piezas) x), 0)
		        + coalesce((select sum((x->>'cantidad')::numeric) from consultas_corte_grupos g, jsonb_array_elements(g.piezas) x
		                    where g.consulta_id = c.id), 0))::int
		  from consultas_corte c
		 where c.whatsapp_conversacion_id = $1 and c.cutting_order_id is null and c.cotizado_at is null
		   and c.created_at > now() - interval '30 days'
		 order by c.created_at desc limit 3`, convID)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []CorteEnRevision{}
	for r.Next() {
		var c CorteEnRevision
		if err := r.Scan(&c.Token, &c.Material, &c.CreatedAt, &c.Piezas); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, r.Err()
}

// ObtenerConversacion es el detalle; nil si no existe.
func (s *Servicio) ObtenerConversacion(ctx context.Context, id string) (*DetalleConversacion, error) {
	if !plataforma.UUIDValido(id) {
		return nil, nil
	}
	var d DetalleConversacion
	err := s.pool.QueryRow(ctx, `
		select c.id, c.wa_jid, c.display_name, c.customer_id, c.order_id, c.estado::text, c.notas, c.ultimo_entrante_at, c.no_leidos,
		       c.asignado_a_user_id, c.baja_at, c.baja_detalle, c.resuelta_at, c.bot_estado, c.bot_motivo,
		       cu.nombre, cu.tipo::text, cu.telefono, cu.email, cu.limite_credito::text, cu.estado::text,
		       CASE WHEN pl.is_default THEN NULL ELSE pl.name END, coalesce(cu.cuenta_bloqueada, false)
		  from whatsapp_conversaciones c left join customers cu on cu.id = c.customer_id
		  left join price_lists pl on pl.id = cu.price_list_id
		 where c.id = $1`, id).Scan(&d.ID, &d.WaJid, &d.DisplayName, &d.CustomerID, &d.OrderID, &d.Estado, &d.Notas, &d.UltimoEntranteAt,
		&d.NoLeidos, &d.AsignadoAUserID, &d.BajaAt, &d.BajaDetalle, &d.ResueltaAt, &d.BotEstado, &d.BotMotivo,
		&d.ClienteNombre, &d.ClienteTipo, &d.ClienteTelefono, &d.ClienteEmail, &d.ClienteLimite, &d.ClienteEstado, &d.ClienteLista, &d.ClienteBloqueado)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ahora := s.ahora()
	if d.Mensajes, err = s.mensajesDe(ctx, id, ahora); err != nil {
		return nil, err
	}
	d.Pedidos, d.Documentos = []PedidoDelCliente{}, []DocumentoListado{}
	// El teléfono de la conversación: el presupuesto del bot a alguien sin
	// ficha queda con ese número y sin cliente, y no aparecía en ningún lado
	// de la bandeja (bandeja, caso 2).
	telefono := ""
	if n := soloDigitos(WaIdDeJid(d.WaJid)); len(n) >= 10 && len(n) <= 15 {
		telefono = n
	}
	if d.EnRevision, err = s.presupuestosEnRevision(ctx, d.CustomerID, telefono); err != nil {
		return nil, err
	}
	if d.CortesEnRevision, err = s.cortesEnRevision(ctx, id); err != nil {
		return nil, err
	}
	if d.Derivaciones, err = s.derivacionesDe(ctx, id); err != nil {
		return nil, err
	}
	// Solo si mandó una foto o un PDF: es para el botón de esas burbujas.
	for _, m := range d.Mensajes {
		if m.Direccion == "entrante" && m.MediaTipo != nil && m.ComprobanteDe == nil && PuedeSerComprobante(*m.MediaTipo, oTexto(m.MediaMime, "")) {
			if d.ParaComprobante, err = s.pedidosParaComprobante(ctx, id, d.WaJid); err != nil {
				return nil, err
			}
			break
		}
	}
	if err := s.pool.QueryRow(ctx, `
		select case when c.bot_estado <> 'activo' then ''
		            when c.asignado_a_user_id is not null then 'asignada'
		            when r.ultimo is not null then 'reciente' else '' end,
		       case when c.bot_estado = 'activo' and c.asignado_a_user_id is null then r.ultimo + interval '12 hours' end
		  from whatsapp_conversaciones c
		  left join lateral (select max(m.ocurrido_at) as ultimo from whatsapp_mensajes m
		     where m.conversacion_id = c.id and m.direccion = 'saliente'
		       and coalesce(m.origen, '') in ('panel', 'telefono', 'aviso') and m.ocurrido_at > now() - interval '12 hours'
		       and m.ocurrido_at > coalesce(c.bot_devuelto_at, '-infinity'::timestamptz)) r on true
		 where c.id = $1`, id).Scan(&d.BotCalla, &d.BotVuelveAt); err != nil {
		return nil, err
	}
	if d.CustomerID == nil && telefono != "" {
		if d.Documentos, err = s.presupuestosDelTelefono(ctx, telefono); err != nil {
			return nil, err
		}
	}
	if d.CustomerID != nil {
		var saldo jsmath.Num
		if err := s.pool.QueryRow(ctx, `select coalesce(sum(monto), 0) from account_movements where customer_id = $1`, *d.CustomerID).Scan(&saldo); err != nil {
			return nil, err
		}
		d.Saldo = saldo.F()
		if d.Pedidos, err = s.pedidosDe(ctx, *d.CustomerID); err != nil {
			return nil, err
		}
		if d.Documentos, err = s.DocumentosDelCliente(ctx, *d.CustomerID); err != nil {
			return nil, err
		}
	}
	// Lo que ya se sabe, para precargar los datos de un mensaje preparado.
	d.Conocidos = map[string]string{}
	if len(d.Pedidos) > 0 {
		for k, v := range DatosDeSucursalEn(s.sucursalesDelBot(ctx), d.Pedidos[0].Sucursal, nil) {
			d.Conocidos[k] = v
		}
		d.Conocidos["pedido"] = d.Pedidos[0].Numero
	}
	if d.Saldo > 0 {
		d.Conocidos["saldo"] = formato.Importe(d.Saldo)
	}
	// El último cheque rechazado de la ficha, para la plantilla «Cheque
	// rechazado» (M3S3-029): había que tipear el banco, el número, el
	// importe y el motivo que ya estaban cargados. Se dice como el aviso
	// automático (notificaciones.ChequeRechazado). Van con el nombre de la
	// plantilla adelante: el {{importe}} del recibo no es el del cheque.
	if d.CustomerID != nil {
		var tipo, numero string
		var banco, motivo *string
		var importe float64
		err := s.pool.QueryRow(ctx, `select tipo::text, numero, banco, importe::float8, motivo_rechazo from cheques
			where customer_id = $1 and estado = 'rechazado' order by updated_at desc, created_at desc limit 1`, *d.CustomerID).
			Scan(&tipo, &numero, &banco, &importe, &motivo)
		switch {
		case err == nil:
			d.Conocidos["cheque_rechazado:cheque"] = ChequeEnLaPlantilla(tipo, banco, numero)
			d.Conocidos["cheque_rechazado:importe"] = formato.Importe(importe)
			if motivo != nil && strings.TrimSpace(*motivo) != "" {
				d.Conocidos["cheque_rechazado:motivo"] = strings.TrimSpace(*motivo)
			} else {
				d.Conocidos["cheque_rechazado:motivo"] = "lo rechazó el banco"
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}
	d.Conocidos["fecha"] = FechaCorta(ahora)
	d.Nombre = oTexto(primero(d.ClienteNombre, d.DisplayName), "Sin identificar")
	d.SinNumero = SinNumero(d.WaJid)
	d.VentanaAbierta = VentanaAbierta(d.UltimoEntranteAt, ahora)
	if d.ClienteLimite != nil {
		d.LimiteCredito = jsmath.Numero(*d.ClienteLimite)
	}
	return &d, nil
}

// FechaCorta es fechaCorta de lib/formato.ts («29/10/26»), en hora de
// Argentina (el TS usaba la del servidor).
func FechaCorta(t time.Time) string { return t.In(zonaArgentina).Format("02/01/06") }

// FechaHora es fechaHora de lib/formato.ts («29/10, 15:32»), en hora de Argentina.
func FechaHora(t time.Time) string { return t.In(zonaArgentina).Format("02/01, 15:04") }

func (s *Servicio) mensajesDe(ctx context.Context, convID string, ahora time.Time) ([]MensajeDeLaBandeja, error) {
	// Los últimos 300, en orden: una conversación de años no se carga entera.
	r, err := s.pool.Query(ctx, `
		select m.id, m.direccion::text, m.tipo, m.wa_message_id, m.cuerpo, m.media_url, m.media_tipo::text, m.media_mime, m.media_nombre,
		       m.media_estado, m.media_bytes, m.datos, m.citado_wa_message_id, m.reaccion_cliente, m.reaccion_nuestra, m.estado::text,
		       m.error_codigo, m.error_detalle, m.plantilla, m.origen, u.name, m.cobro_categoria, m.cobrable, m.importado, m.ocurrido_at, m.created_at,
		       cp.numero, cp.estado
		  from whatsapp_mensajes m left join "user" u on u.id = m.enviado_por_user_id
		  left join lateral (select o.numero, p.estado::text as estado from payments p join orders o on o.id = p.order_id
		                      where p.whatsapp_mensaje_id = m.id order by p.created_at desc limit 1) cp on true
		 where m.conversacion_id = $1
		 order by m.ocurrido_at desc limit 300`, convID)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	type crudo struct {
		m      MensajeDeLaBandeja
		url    *string
		citado *string
		creado time.Time
	}
	filas := []crudo{}
	for r.Next() {
		var c crudo
		m := &c.m
		var datos []byte
		if err := r.Scan(&m.ID, &m.Direccion, &m.Tipo, &m.WaMessageID, &m.Cuerpo, &c.url, &m.MediaTipo, &m.MediaMime, &m.MediaNombre,
			&m.MediaEstado, &m.MediaBytes, &datos, &c.citado, &m.ReaccionCliente, &m.ReaccionNuestra, &m.Estado,
			&m.ErrorCodigo, &m.ErrorDetalle, &m.Plantilla, &m.Origen, &m.EnviadoPor, &m.CobroCategoria, &m.Cobrable, &m.Importado, &m.OcurridoAt, &c.creado, &m.ComprobanteDe, &m.ComprobanteEstado); err != nil {
			return nil, err
		}
		if len(datos) > 0 {
			m.Datos = datos
		} else {
			m.Datos = json.RawMessage("null")
		}
		filas = append(filas, c)
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	porWaID := map[string]*crudo{}
	for i := len(filas) - 1; i >= 0; i-- {
		if f := &filas[i]; f.m.WaMessageID != nil {
			porWaID[*f.m.WaMessageID] = f
		}
	}
	out := make([]MensajeDeLaBandeja, 0, len(filas))
	for i := len(filas) - 1; i >= 0; i-- {
		f := filas[i]
		m := f.m
		estado := oTexto(m.MediaEstado, "")
		if f.url != nil && *f.url != "" && estado != "pendiente" && estado != "fallido" {
			m.MediaURL = ptr("/api/whatsapp/medios/" + m.ID)
		}
		// Un «pendiente» de hace más de cinco minutos es una descarga que se
		// cortó: se muestra como fallida para que aparezca el botón.
		switch {
		case estado == "pendiente" && ahora.Sub(f.creado) > 5*time.Minute:
			m.MediaEstado = ptr("fallido")
		case m.MediaEstado == nil && f.url != nil && *f.url != "":
			m.MediaEstado = ptr("listo")
		}
		if f.citado != nil && *f.citado != "" {
			if c, ok := porWaID[*f.citado]; ok {
				cuerpo := c.m.Cuerpo
				if cuerpo == "" && c.m.MediaTipo != nil {
					// «Foto» y «PDF» dicen a qué se contestó (el aviso del
					// comprobante citaba la foto como «Archivo»).
					cuerpo = "Archivo"
					if *c.m.MediaTipo == "image" {
						cuerpo = "Foto"
					} else if c.m.MediaMime != nil && LimpiarMime(*c.m.MediaMime) == "application/pdf" {
						cuerpo = "PDF"
					}
					if c.m.ComprobanteDe != nil {
						cuerpo += " · comprobante del pedido " + *c.m.ComprobanteDe
					}
				}
				m.Citado = &Citado{c.m.ID, cuerpo, c.m.Direccion}
			} else {
				m.Citado = &Citado{"", "Un mensaje anterior", "saliente"}
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *Servicio) pedidosDe(ctx context.Context, customerID string) ([]PedidoDelCliente, error) {
	r, err := s.pool.Query(ctx, `select o.id, o.numero, o.estado::text, o.total::text, o.created_at, b.name
		from orders o left join branches b on b.id = o.branch_id where o.customer_id = $1 order by o.created_at desc limit 5`, customerID)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []PedidoDelCliente{}
	for r.Next() {
		var p PedidoDelCliente
		if err := r.Scan(&p.ID, &p.Numero, &p.Estado, &p.Total, &p.CreatedAt, &p.Sucursal); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, r.Err()
}

func numeroFormateado(pv, n int32) string { return fmt.Sprintf("%04d-%08d", pv, n) }

// DocumentosDelCliente son los papeles recientes de un cliente (cinco de
// cada uno), para elegir cuál mandar desde la conversación
// (documentosDelCliente de lib/whatsapp/documentos.ts).
func (s *Servicio) DocumentosDelCliente(ctx context.Context, customerID string) ([]DocumentoListado, error) {
	out := []DocumentoListado{{Tipo: "cuenta", ID: customerID, Titulo: "Resumen de cuenta", Detalle: "Movimientos y saldo al día de hoy",
		Descripcion: "el resumen de tu cuenta corriente"}}
	consultas := []struct {
		sql   string
		armar func(pgx.Rows) (DocumentoListado, error)
	}{
		{`select id, numero, total::float8, created_at, to_char(valido_hasta AT TIME ZONE 'America/Argentina/Buenos_Aires', 'DD/MM/YYYY')
			from quotes where customer_id = $1
			and estado not in ('rechazado', 'vencido') order by created_at desc limit 5`, presupuestoListado},
		{`select id, tipo::text, punto_venta, numero, total::float8, created_at from invoices where customer_id = $1 and estado <> 'borrador'
			order by created_at desc limit 5`,
			func(r pgx.Rows) (DocumentoListado, error) {
				var d DocumentoListado
				var tipo string
				var pv, n int32
				var total float64
				var f time.Time
				err := r.Scan(&d.ID, &tipo, &pv, &n, &total, &f)
				num := numeroFormateado(pv, n)
				d.Tipo, d.Titulo, d.Descripcion, d.Detalle, d.Fecha = "comprobante",
					"Factura "+mayusculasJS(reemplazarPrimero(tipo, "factura_", ""))+" "+num, "la factura "+num, formato.Importe(total), &f
				return d, err
			}},
		{`select d.id, d.numero, o.numero, d.created_at from deliveries d join orders o on o.id = d.order_id
			where o.customer_id = $1 and d.estado <> 'anulada' order by d.created_at desc limit 5`,
			func(r pgx.Rows) (DocumentoListado, error) {
				var d DocumentoListado
				var numero, pedido string
				var f time.Time
				err := r.Scan(&d.ID, &numero, &pedido, &f)
				d.Tipo, d.Titulo, d.Descripcion, d.Detalle, d.Fecha = "remito", "Remito "+numero, "el remito "+numero, "Pedido "+pedido, &f
				return d, err
			}},
		{`select id, numero, total::float8, created_at from receipts where customer_id = $1 and estado = 'emitido' order by created_at desc limit 5`,
			func(r pgx.Rows) (DocumentoListado, error) {
				var d DocumentoListado
				var numero string
				var total float64
				var f time.Time
				err := r.Scan(&d.ID, &numero, &total, &f)
				d.Tipo, d.Titulo, d.Descripcion, d.Detalle, d.Fecha = "recibo", "Recibo "+numero, "el recibo "+numero, formato.Importe(total), &f
				return d, err
			}},
		{`select id, numero, created_at from cutting_orders where customer_id = $1 and estado <> 'cancelado' order by created_at desc limit 5`,
			func(r pgx.Rows) (DocumentoListado, error) {
				var d DocumentoListado
				var numero string
				var f time.Time
				err := r.Scan(&d.ID, &numero, &f)
				d.Tipo, d.Titulo, d.Descripcion, d.Detalle, d.Fecha = "corte", "Corte "+numero, "el plano de corte "+numero, "Plano de corte", &f
				return d, err
			}},
	}
	for _, c := range consultas {
		r, err := s.pool.Query(ctx, c.sql, customerID)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			d, err := c.armar(r)
			if err != nil {
				r.Close()
				return nil, err
			}
			out = append(out, d)
		}
		r.Close()
		if err := r.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// presupuestoListado arma el renglón de un presupuesto para mandar.
func presupuestoListado(r pgx.Rows) (DocumentoListado, error) {
	var d DocumentoListado
	var numero string
	var total float64
	var f time.Time
	var vence *string
	err := r.Scan(&d.ID, &numero, &total, &f, &vence)
	d.Tipo, d.Titulo, d.Descripcion, d.Detalle, d.Fecha = "presupuesto", "Presupuesto "+numero, "el presupuesto "+numero, formato.Importe(total), &f
	d.Datos = map[string]string{"presupuesto": numero, "total": formato.Importe(total)}
	if vence != nil {
		d.Datos["vence"] = *vence
	}
	return d, err
}

// presupuestosDelTelefono son los presupuestos a nombre de un número sin
// ficha (los que arma el bot): sin ficha, «Documento» decía «Vinculá la
// conversación con un cliente» y el presupuesto del bot no se podía mandar
// desde la bandeja (bandeja, caso 2).
func (s *Servicio) presupuestosDelTelefono(ctx context.Context, digitos string) ([]DocumentoListado, error) {
	r, err := s.pool.Query(ctx, `select id, numero, total::float8, created_at,
			to_char(valido_hasta AT TIME ZONE 'America/Argentina/Buenos_Aires', 'DD/MM/YYYY')
		from quotes where customer_id is null and regexp_replace(coalesce(contacto_telefono, ''), '\D', '', 'g') = $1
		and estado not in ('rechazado', 'vencido') order by created_at desc limit 5`, digitos)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []DocumentoListado{}
	for r.Next() {
		d, err := presupuestoListado(r)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, r.Err()
}

// presupuestosEnRevision son los del bot que esperan a una persona: los de
// la ficha o los de este número.
func (s *Servicio) presupuestosEnRevision(ctx context.Context, customerID *string, digitos string) ([]PresupuestoEnRevision, error) {
	out := []PresupuestoEnRevision{}
	if customerID == nil && digitos == "" {
		return out, nil
	}
	r, err := s.pool.Query(ctx, `
		select q.id, q.numero, q.total::float8, q.created_at,
		       coalesce((select string_agg(replace(trim(trailing '.' from to_char(i.cantidad, 'FM999999990.##')), '.', ',') || ' × ' || i.descripcion, ', ' order by i.orden)
		                   from quote_items i where i.quote_id = q.id), '')
		  from quotes q
		 where q.estado = 'revision'
		   and (q.customer_id = $1 or ($2 <> '' and regexp_replace(coalesce(q.contacto_telefono, ''), '\D', '', 'g') = $2))
		 order by q.created_at desc limit 3`, customerID, digitos)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for r.Next() {
		var p PresupuestoEnRevision
		if err := r.Scan(&p.ID, &p.Numero, &p.Total, &p.CreatedAt, &p.Detalle); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, r.Err()
}

func reemplazarPrimero(s, viejo, nuevo string) string {
	for i := 0; i+len(viejo) <= len(s); i++ {
		if s[i:i+len(viejo)] == viejo {
			return s[:i] + nuevo + s[i+len(viejo):]
		}
	}
	return s
}

// MarcarLeidaSilencioso pone en cero los no leídos y devuelve el último
// entrante, para avisarle a WhatsApp que se leyó.
func (s *Servicio) MarcarLeidaSilencioso(ctx context.Context, id string) (string, error) {
	if _, err := s.pool.Exec(ctx, `update whatsapp_conversaciones set no_leidos = 0 where id = $1 and no_leidos > 0`, id); err != nil {
		return "", err
	}
	var w string
	err := s.pool.QueryRow(ctx, `select wa_message_id from whatsapp_mensajes where conversacion_id = $1 and direccion = 'entrante'
		and wa_message_id is not null order by ocurrido_at desc limit 1`, id).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return w, err
}

// ConversacionesSinLeer cuenta las que tienen mensajes sin leer (el menú).
func (s *Servicio) ConversacionesSinLeer(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `select count(*)::int from whatsapp_conversaciones where estado = 'abierta' and no_leidos > 0`).Scan(&n)
	return n, err
}

// EstadoBandeja es el estado de la conexión, con lo guardado.
type EstadoBandeja struct {
	EstadoConexion
	UltimoWebhookAt *int64 `json:"ultimoWebhookAt"`
}

// EstadoWhatsapp mezcla lo que dice el proveedor y lo guardado.
func (s *Servicio) EstadoWhatsapp(ctx context.Context) (EstadoBandeja, error) {
	e := s.prov.Estado(ctx)
	var senal, webhook *time.Time
	err := s.pool.QueryRow(ctx, `select ultima_senal, ultimo_webhook_at from whatsapp_sesion limit 1`).Scan(&senal, &webhook)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return EstadoBandeja{}, err
	}
	out := EstadoBandeja{EstadoConexion: e}
	if senal != nil {
		out.UltimaSenal = ptr(senal.UnixMilli())
	}
	if webhook != nil {
		out.UltimoWebhookAt = ptr(webhook.UnixMilli())
	}
	return out, nil
}

// Persona es alguien que puede atender.
type Persona struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
}

// PersonalDeLaBandeja son quienes pueden atender (para el «asignar a»).
func (s *Servicio) PersonalDeLaBandeja(ctx context.Context) ([]Persona, error) {
	nombres := []string{}
	for _, r := range roles.QuienEntra("/admin/whatsapp") {
		nombres = append(nombres, string(r))
	}
	r, err := s.pool.Query(ctx, `select u.id, u.name from "user" u join profiles p on p.user_id = u.id
		where p.role = 'staff' and p.staff_role::text = any($1) order by u.name`, nombres)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []Persona{}
	for r.Next() {
		var p Persona
		if err := r.Scan(&p.ID, &p.Nombre); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, r.Err()
}

// GastoChico es el gasto para la bandeja: cuánto va y si se llegó al tope.
type GastoChico struct {
	USD        float64 `json:"usd"`
	Tope       float64 `json:"tope"`
	Proporcion float64 `json:"proporcion"`
	Alcanzado  bool    `json:"alcanzado"`
}

// ChequeEnLaPlantilla es el cheque para la plantilla «cheque_rechazado», que ya dice
// «el cheque {{cheque}}»: con el nombre entero quedaba «el cheque Cheque
// Banco Nación N° …» (mes 23). La usan el aviso automático y la bandeja.
func ChequeEnLaPlantilla(tipo string, banco *string, numero string) string {
	var partes []string
	if tipo == "echeq" {
		partes = append(partes, "electrónico")
	}
	if banco != nil && strings.TrimSpace(*banco) != "" {
		partes = append(partes, strings.TrimSpace(*banco))
	}
	return strings.Join(append(partes, "N° "+numero), " ")
}

// SaldoEnLaPlantilla es el {{saldo}} de «recibo_emitido» («Tu saldo en
// cuenta corriente quedó en {{saldo}}»). Un saldo a favor salía «-$ 37.600»,
// que el cliente lee como deuda; ahora es «$ 37.600 a tu favor», como en el
// correo. Es el valor, no el texto aprobado en Meta: no hay que volver a
// mandar la plantilla.
func SaldoEnLaPlantilla(saldo float64) string {
	if saldo < -0.005 {
		return formato.Importe(-saldo) + " a tu favor"
	}
	return formato.Importe(saldo)
}

// DocumentoDelComprobante es el {{documento}} de «documento_adjunto» para un
// comprobante: «la factura B 0003-00001234», «la nota de crédito B …». Decía
// «la factura 0003-…» también para una nota de crédito.
func DocumentoDelComprobante(tipo string, pv, n int32) string {
	nombre := fiscal.NombreComprobante(tipo)
	return "la " + strings.ToLower(nombre[:1]) + nombre[1:] + " " + numeroFormateado(pv, n)
}
