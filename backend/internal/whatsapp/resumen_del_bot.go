package whatsapp

import (
	"context"
	"sort"
	"time"

	"golang.org/x/sync/errgroup"

	"mjbj/internal/asistente"
)

// «¿Qué hizo el bot hoy?» (la tarde de la dueña, tarea 10): no había
// ninguna pantalla que lo contestara. Es una lectura: cuántas personas
// escribieron, cuántas atendió el bot solo y cuántas pasaron a una persona
// (y de esas, cuántas siguen esperando), qué vendió y de qué preguntaron.
//
// No hay un registro de derivaciones: la conversación guarda solo su estado
// de ahora (bot_estado, bot_derivada_at), y resolverla o devolverla al bot lo
// borra. Por eso «pasó a una persona» se lee de las huellas que quedan: la
// derivó en el período, sigue derivada o asignada, le escribió una persona
// (desde el panel o el teléfono) en el período, o espera a una persona
// ahora. Lo que no deja huella —derivada y resuelta sin contestarle— cuenta
// como del bot.
//
// Todo en hora argentina: «hoy» empieza a las 0:00 de Buenos Aires (las
// 3:00 UTC). No manda nada: no toca el tope de mensajes, solo lo muestra.

// CifrasDelBot es lo que hizo el bot en un período.
type CifrasDelBot struct {
	// Personas son las conversaciones en las que el cliente escribió.
	Personas int `json:"personas"`
	// Solo: las contestó el bot y ninguna persona tuvo que intervenir.
	Solo int `json:"solo"`
	// ConPersona: pidieron una persona o el bot se las pasó.
	ConPersona int `json:"conPersona"`
	// Esperan: de las ConPersona, las que ahora esperan respuesta de una
	// persona (lo último lo escribió el cliente). Lo urgente.
	Esperan int `json:"esperan"`
	// Presupuestos que armó el bot (quedan en revisión).
	Presupuestos int `json:"presupuestos"`
	// CarritosAbiertos: charlas con un carrito del bot sin cerrar.
	CarritosAbiertos int `json:"carritosAbiertos"`
	// Links son los pedidos que armó el bot: cada uno salió con su link para pagar.
	Links int `json:"links"`
	// Pagados: de esos, los que ya se pagaron, y por cuánto.
	Pagados int     `json:"pagados"`
	Cobrado float64 `json:"cobrado"`
}

// TemaDelDia es de qué preguntaron, con cuántas personas lo preguntaron.
type TemaDelDia struct {
	Tema     string `json:"tema"`
	Titulo   string `json:"titulo"`
	Personas int    `json:"personas"`
}

// ResumenDelBot es lo de hoy y lo de los últimos siete días, para comparar.
type ResumenDelBot struct {
	BotPrendido bool         `json:"botPrendido"`
	Desde       time.Time    `json:"desde"`
	Hoy         CifrasDelBot `json:"hoy"`
	SemanaDesde time.Time    `json:"semanaDesde"`
	// Semana son los últimos siete días, hoy incluido.
	Semana   CifrasDelBot `json:"semana"`
	Temas    []TemaDelDia `json:"temas"`
	Gasto    GastoChico   `json:"gasto"`
	Mensajes UsoDelMes    `json:"mensajes"`
}

// InicioDelDiaArgentino es la medianoche de Buenos Aires del día de t.
func InicioDelDiaArgentino(t time.Time) time.Time {
	l := t.In(zonaArgentina)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, zonaArgentina).UTC()
}

// ResumenDelBot arma el resumen hasta `ahora`.
func (s *Servicio) ResumenDelBot(ctx context.Context, ahora time.Time) (*ResumenDelBot, error) {
	hoy := InicioDelDiaArgentino(ahora)
	semana := InicioDelDiaArgentino(hoy.Add(-6*24*time.Hour + time.Hour))
	r := &ResumenDelBot{Desde: hoy, SemanaDesde: semana, Temas: []TemaDelDia{}}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		aj, err := s.ajustesBot(gctx)
		r.BotPrendido = aj.encendido
		return err
	})
	g.Go(func() (err error) { r.Hoy, err = s.cifrasDelBot(gctx, hoy, ahora); return })
	g.Go(func() (err error) { r.Semana, err = s.cifrasDelBot(gctx, semana, ahora); return })
	g.Go(func() (err error) { r.Temas, err = s.temasDelDia(gctx, hoy, ahora); return })
	g.Go(func() error {
		gasto, err := s.GastoDelMes(gctx, ahora)
		r.Gasto = GastoChico{gasto.USD, gasto.Tope, gasto.Proporcion, gasto.Alcanzado}
		return err
	})
	g.Go(func() (err error) { r.Mensajes, err = s.UsoDelMes(gctx, ahora); return })
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return r, nil
}

// cifrasDelBot cuenta las conversaciones con algún mensaje del cliente en
// [desde, hasta). Lo importado (el historial del teléfono) no cuenta.
func (s *Servicio) cifrasDelBot(ctx context.Context, desde, hasta time.Time) (CifrasDelBot, error) {
	var c CifrasDelBot
	err := s.pool.QueryRow(ctx, `
		with conv as (
			select c.id,
			       (coalesce(c.bot_derivada_at >= $1, false) or c.bot_estado = 'derivada' or c.asignado_a_user_id is not null
			        or exists (select 1 from whatsapp_mensajes m where m.conversacion_id = c.id and m.direccion = 'saliente'
			                     and coalesce(m.origen, '') in ('panel', 'telefono') and m.ocurrido_at >= $1 and m.ocurrido_at < $2)) as persona,
			       exists (select 1 from whatsapp_mensajes m where m.conversacion_id = c.id and m.direccion = 'saliente'
			                 and m.origen = 'bot' and m.estado <> 'fallido' and m.ocurrido_at >= $1 and m.ocurrido_at < $2) as bot,
			       `+paraContestarSQL+` as espera,
			       c.bot_carrito is not null as carrito
			  from whatsapp_conversaciones c
			 where c.ultimo_entrante_at >= $1
			   and exists (select 1 from whatsapp_mensajes m where m.conversacion_id = c.id and m.direccion = 'entrante'
			                 and not m.importado and m.ocurrido_at >= $1 and m.ocurrido_at < $2)
		)
		select count(*)::int,
		       count(*) filter (where bot and not persona and not espera)::int,
		       count(*) filter (where persona or espera)::int,
		       count(*) filter (where espera)::int,
		       count(*) filter (where carrito)::int,
		       (select count(*)::int from quotes q where q.origen = 'whatsapp' and q.asesor = 'Bot de WhatsApp'
		          and q.created_at >= $1 and q.created_at < $2),
		       (select count(*)::int from orders o where o.bot_conversacion_id is not null and o.estado <> 'cancelado'
		          and o.created_at >= $1 and o.created_at < $2),
		       (select count(*)::int from orders o where o.bot_conversacion_id is not null and o.estado <> 'cancelado'
		          and o.estado_pago = 'pagado' and o.created_at >= $1 and o.created_at < $2),
		       (select coalesce(round(sum(o.total), 2), 0)::float8 from orders o where o.bot_conversacion_id is not null
		          and o.estado <> 'cancelado' and o.estado_pago = 'pagado' and o.created_at >= $1 and o.created_at < $2)
		  from conv`, desde, hasta).Scan(&c.Personas, &c.Solo, &c.ConPersona, &c.Esperan, &c.CarritosAbiertos,
		&c.Presupuestos, &c.Links, &c.Pagados, &c.Cobrado)
	return c, err
}

// Los temas, con el título que lee la dueña. El orden desempata.
var temasDelBot = []struct{ tema, titulo string }{
	{"precios", "Precios"},
	{"stock", "Si hay un producto"},
	{"horarios", "Horarios y sucursales"},
	{"cortes", "Cortes"},
	{"pedidos", "Su pedido"},
	{"envios", "Envíos"},
	{"pagos", "Formas de pago"},
	{"cuenta", "Su cuenta"},
	{"facturas", "Facturas"},
	{"moldava", "Moldava"},
	{"acopio", "Acopio"},
	{"devoluciones", "Cambios y devoluciones"},
	{"eventos", "Cursos y eventos"},
	{"reclamos", "Reclamos"},
	{"persona", "Hablar con una persona"},
}

// TemaDe dice de qué pregunta un mensaje del cliente, o "" si no pregunta
// nada (un saludo, un gracias, algo que no se entendió).
func TemaDe(texto string) string {
	if trimJS(texto) == "" {
		return ""
	}
	if pideTelefono(texto) {
		return "horarios"
	}
	// Lo que el bot ya trata aparte (bot_entender.go): un reclamo, o la
	// pregunta por un pedido suyo, se lo pasa a una persona.
	n := asistente.Corregir(asistente.Normalizar(texto))
	if reReclamo.MatchString(n) || reBronca.MatchString(n) {
		return "reclamos"
	}
	if rePedidoPropio.MatchString(n) {
		return "pedidos"
	}
	e := asistente.Entender(texto)
	corregirIntencion(&e, texto)
	switch e.Intencion {
	case asistente.Precio, asistente.Calcular:
		return "precios"
	case asistente.Buscar, asistente.Stock:
		if preguntaPrecio(texto) {
			return "precios"
		}
		return "stock"
	case asistente.Horarios:
		return "horarios"
	case asistente.Cortes, asistente.ArmarCorte:
		return "cortes"
	case asistente.Envios:
		return "envios"
	case asistente.Pagos:
		return "pagos"
	case asistente.Cuenta:
		return "cuenta"
	case asistente.Factura, asistente.Documentacion:
		return "facturas"
	case asistente.Moldava:
		return "moldava"
	case asistente.Acopio:
		return "acopio"
	case asistente.Devoluciones:
		return "devoluciones"
	case asistente.Eventos:
		return "eventos"
	case asistente.Persona:
		return "persona"
	}
	return ""
}

// temasDelDia agrupa lo que escribieron por tema, contando personas (una
// que preguntó tres precios es una). Los seis más preguntados.
func (s *Servicio) temasDelDia(ctx context.Context, desde, hasta time.Time) ([]TemaDelDia, error) {
	filas, err := s.pool.Query(ctx, `
		select m.conversacion_id::text, coalesce(nullif(m.datos->>'transcripcion', ''), m.cuerpo, '')
		  from whatsapp_mensajes m join whatsapp_conversaciones c on c.id = m.conversacion_id
		 where c.ultimo_entrante_at >= $1 and m.direccion = 'entrante' and not m.importado
		   and m.ocurrido_at >= $1 and m.ocurrido_at < $2
		 order by m.ocurrido_at
		 limit 3000`, desde, hasta)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	quien := map[string]map[string]bool{}
	for filas.Next() {
		var conv, texto string
		if err := filas.Scan(&conv, &texto); err != nil {
			return nil, err
		}
		t := TemaDe(cortarJS(texto, 500))
		if t == "" {
			continue
		}
		if quien[t] == nil {
			quien[t] = map[string]bool{}
		}
		quien[t][conv] = true
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	out := []TemaDelDia{}
	for _, t := range temasDelBot {
		if n := len(quien[t.tema]); n > 0 {
			out = append(out, TemaDelDia{t.tema, t.titulo, n})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Personas > out[j].Personas })
	if len(out) > 6 {
		out = out[:6]
	}
	return out, nil
}
