package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/cola"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
	"mjbj/internal/whatsapp"
)

// El banco de conversaciones del bot (internal/whatsapp/testdata) corrido
// por el flujo entero: el webhook firmado, la cola del worker, el turno que
// junta la ráfaga, el catálogo y los cortes de verdad (buscadorDelBot,
// fichaDelBot, corteadorDelBot), los presupuestos en la base y la respuesta
// que sale por el proveedor de demostración. Los audios pasan por un whisper
// de mentira que devuelve lo que dice el banco.

type bancoDelBot struct {
	Conversaciones []struct {
		ID      string            `json:"id"`
		Ahora   string            `json:"ahora"`
		Ajustes map[string]string `json:"ajustes"`
		Textos  map[string]string `json:"textos"`
		Ahorro  bool              `json:"ahorro"`
		Cierres []struct {
			Desde, Hasta, Sucursal, Motivo string
		} `json:"cierres"`
		Promos []struct {
			Medio, Titulo, Dias, Desde, Hasta string
		} `json:"promos"`
		// SinProductos: los productos del catálogo que en esta conversación
		// no están (se apagan); Zonas, las zonas de envío que reemplazan a
		// las del catálogo.
		SinProductos []string        `json:"sinProductos"`
		Zonas        []zonaDelBanco  `json:"zonas"`
		Turnos       []turnoDelBanco `json:"turnos"`
		// SinNombre: el aviso de Meta llega sin el nombre del perfil (el
		// pedido del carrito lo pregunta).
		SinNombre bool `json:"sinNombre"`
		// Pedidos que la conversación ya tiene (el bot después de la venta):
		// se cargan en la base antes del primer mensaje.
		Pedidos []pedidoDelBanco `json:"pedidos"`
	} `json:"conversaciones"`
}

type pedidoDelBanco struct {
	whatsapp.PedidoBot
	OtroTelefono bool `json:"otroTelefono"`
}

// sembrarPedidosDelBanco crea la conversación del número con sus pedidos,
// como los dejó el bot (o la bandeja): el primero es el más nuevo y el
// vinculado; los de otroTelefono son de otro número.
func sembrarPedidosDelBanco(t *testing.T, ctx context.Context, pool *pgxpool.Pool, numero, nombre string, pedidos []pedidoDelBanco) {
	t.Helper()
	var conv string
	if err := pool.QueryRow(ctx, `insert into whatsapp_conversaciones (wa_jid, display_name) values ($1, $2) returning id::text`,
		whatsapp.JidDeWaId(numero), nombre).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	vinculado := ""
	for i := len(pedidos) - 1; i >= 0; i-- {
		p := pedidos[i]
		tel, delBot := "+"+numero, p.DelBot
		if p.OtroTelefono {
			tel, delBot = "+5492230009999", false
		}
		var botConv *string
		if delBot {
			botConv = &conv
		}
		var id string
		if err := pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, contacto_telefono, branch_id, estado, origen, tipo_entrega,
				direccion_entrega, subtotal, total, medio_pago, estado_pago, notas, bot_conversacion_id, created_at)
			values ($1, $2, $3, (select id from branches where slug = nullif($4, '')), $5::estado_pedido, 'tienda', $6::tipo_entrega,
				nullif($7, ''), $8, $8, 'mercado_pago', $9::estado_pago, 'Pedido del banco', $10::uuid, now() - make_interval(mins => $11))
			returning id::text`,
			p.Numero, nombre, tel, p.Sucursal, p.Estado, p.Entrega, p.Direccion, p.Total, p.Pago, botConv, i+1).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for k, r := range p.Renglones {
			// «2 × Melamina Blanca 2750 x 1830 — 18mm — $ 169.000»
			cant, resto, _ := strings.Cut(r, " × ")
			corte := strings.LastIndex(resto, " — ")
			desc, plata := resto[:corte], strings.NewReplacer("$", "", ".", "", " ", "").Replace(resto[corte+len(" — "):])
			if _, err := pool.Exec(ctx, `insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
				values ($1, $2, 'unidad', $3::numeric, $4::numeric / $3::numeric, $4::numeric, $5)`, id, desc, cant, plata, k); err != nil {
				t.Fatal(err)
			}
		}
		// El día del reparto (un viaje con su parada) y el vencido (se
		// canceló solo, sin pagar), como los dejan el panel y el worker.
		if p.RepartoEl != "" {
			if _, err := pool.Exec(ctx, `with v as (insert into viajes_de_reparto (fecha) values ($2::date) returning id)
				insert into paradas_de_reparto (viaje_id, order_id, orden) select v.id, $1::uuid, 1 from v`, id, p.RepartoEl); err != nil {
				t.Fatal(err)
			}
		}
		if p.Vencido {
			if _, err := pool.Exec(ctx, `update orders set vencido_at = now() where id = $1`, id); err != nil {
				t.Fatal(err)
			}
		}
		if p.EnRevision {
			if _, err := pool.Exec(ctx, `insert into payments (order_id, tipo, proveedor, monto, estado) values ($1, 'pedido', 'transferencia', $2, 'en_revision')`,
				id, p.Total); err != nil {
				t.Fatal(err)
			}
		}
		if !p.OtroTelefono {
			vinculado = id
		}
	}
	if vinculado != "" {
		if _, err := pool.Exec(ctx, `update whatsapp_conversaciones set order_id = $2 where id = $1`, conv, vinculado); err != nil {
			t.Fatal(err)
		}
	}
}

type zonaDelBanco struct {
	Nombre      string  `json:"nombre"`
	Demora      string  `json:"demora"`
	Costo       float64 `json:"costo"`
	GratisDesde float64 `json:"gratisDesde"`
	ACotizar    bool    `json:"aCotizar"`
}

type turnoDelBanco struct {
	Mensajes      []string `json:"mensajes"`
	Espera        string   `json:"espera"`
	Contiene      []string `json:"contiene"`
	NoContiene    []string `json:"noContiene"`
	Motivo        string   `json:"motivo"`
	Enlace        string   `json:"enlace"`
	PermitePrecio bool     `json:"permitePrecio"`
	UnaVez        bool     `json:"unaVez"`
	Sistema       string   `json:"sistema"`
	Item          *struct {
		Descripcion string  `json:"descripcion"`
		Cantidad    float64 `json:"cantidad"`
		Fraccion    string  `json:"fraccion"`
	} `json:"item"`
}

type catalogoDelBanco struct {
	Categorias []struct {
		Slug, Nombre string
		Apagada      bool
	} `json:"categorias"`
	Productos []struct {
		Slug, Nombre, Categoria, Sub, Unidad, Forma string
		Fracciones                                  []string
		Apagado                                     bool
		Variantes                                   []struct {
			Label   string
			Espesor float64
			Largo   int
			Ancho   int
			Precio  string
			Stock   []int
		}
	} `json:"productos"`
	Zonas []zonaDelBanco `json:"zonas"`
}

func leerDelBanco[T any](t *testing.T, archivo string) T {
	t.Helper()
	b, err := os.ReadFile("../../internal/whatsapp/testdata/" + archivo)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", archivo, err)
	}
	return v
}

// sembrarCatalogoDelBanco carga el catálogo del banco, las dos sucursales,
// la lista general, las zonas de envío y las tarifas del corte.
func sembrarCatalogoDelBanco(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	cat := leerDelBanco[catalogoDelBanco](t, "catalogo_del_banco.json")
	q := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	ex := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	sucursales := map[int]string{}
	for i, s := range [][2]string{{"casa-central", "Casa Central"}, {"aserradero", "Aserradero"}} {
		sucursales[i] = q(`insert into branches (slug, name, sort_order) values ($1, $2, $3)
			on conflict (slug) do update set name = excluded.name, active = true returning id::text`, s[0], s[1], i)
	}
	general := q(`insert into price_lists (slug, name, is_default) values ('general', 'General', true)
		on conflict (slug) do update set is_default = true returning id::text`)
	mayorista := q(`insert into price_lists (slug, name, porcentaje_sobre_general) values ('profesional', 'Profesional', -10)
		on conflict (slug) do update set name = excluded.name returning id::text`)
	ex(`insert into cutting_rates (material, price_list_id, precio_por_pasada, precio_por_metro_canto) values ('Placas', null, 1320, 1320), ('Placas', $1, 1095.61, 1095.61)`, mayorista)
	categorias := map[string]string{}
	for i, c := range cat.Categorias {
		categorias[c.Slug] = q(`insert into categories (slug, name, description, sort_order, active) values ($1, $2, '', $3, $4)
			on conflict (slug) do update set name = excluded.name, active = excluded.active returning id::text`, c.Slug, c.Nombre, i, !c.Apagada)
	}
	for _, p := range cat.Productos {
		var sub *string
		if p.Sub != "" {
			id := q(`insert into subcategories (category_id, slug, name) values ($1, $2, $3)
				on conflict (category_id, slug) do update set name = excluded.name returning id::text`, categorias[p.Categoria], strings.ToLower(strings.ReplaceAll(p.Sub, " ", "-")), p.Sub)
			sub = &id
		}
		forma := p.Forma
		if forma == "" {
			forma = "entera"
		}
		fr := p.Fracciones
		if fr == nil {
			fr = []string{}
		}
		pid := q(`insert into products (slug, name, category_id, subcategory_id, subcategory, description, unit, forma_de_venta, active, fracciones)
			values ($1, $2, $3, $4, $5, '', $6, $7, $8, $9) returning id::text`,
			p.Slug, p.Nombre, categorias[p.Categoria], sub, nilSiVacio(p.Sub), p.Unidad, forma, !p.Apagado, fr)
		for i, v := range p.Variantes {
			var esp *float64
			if v.Espesor > 0 {
				esp = &v.Espesor
			}
			var largo, ancho *int
			if v.Largo > 0 {
				largo = &v.Largo
			}
			if v.Ancho > 0 {
				ancho = &v.Ancho
			}
			vid := q(`insert into product_variants (product_id, sku, label, espesor_exacto_mm, largo_mm, ancho_mm) values ($1, $2, $3, $4, $5, $6) returning id::text`,
				pid, fmt.Sprintf("%s-%d", strings.ToUpper(p.Slug), i), v.Label, esp, largo, ancho)
			if v.Precio != "" {
				ex(`insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, $3::numeric)`, general, vid, v.Precio)
			}
			for j, n := range v.Stock {
				ex(`insert into inventory (variant_id, branch_id, qty) values ($1, $2, $3)`, vid, sucursales[j], n)
			}
		}
	}
	// La base nace con las tres zonas del brief (00720): el banco trae las suyas.
	ex(`delete from shipping_zones`)
	// Sin promociones ni cierres: los traen las conversaciones que los usan.
	ex(`delete from bank_promotions`)
	ex(`delete from cierres_del_local`)
	cargarZonas(t, ctx, pool, cat.Zonas)
	for clave, valor := range map[string]string{"whatsapp_bot": "si", "whatsapp_numero_humano": "+54 9 223 590-3118",
		"stock_visible": "no", "tienda_activa": "no", "precios_de_corte_sin_tienda": "si", "cupon_salida_codigo": "MADERERA2026"} {
		ex(`insert into site_settings (clave, valor) values ($1, $2) on conflict (clave) do update set valor = excluded.valor`, clave, valor)
	}
}

// cargarZonas deja las zonas de envío del banco, con su flete.
func cargarZonas(t *testing.T, ctx context.Context, pool *pgxpool.Pool, zonas []zonaDelBanco) {
	t.Helper()
	if _, err := pool.Exec(ctx, `delete from shipping_zones`); err != nil {
		t.Fatal(err)
	}
	for i, z := range zonas {
		if _, err := pool.Exec(ctx, `insert into shipping_zones (nombre, demora_estimada, orden, costo, envio_gratis_desde, a_cotizar) values ($1, $2, $3, $4, $5, $6)`,
			z.Nombre, z.Demora, i, z.Costo, z.GratisDesde, z.ACotizar); err != nil {
			t.Fatal(err)
		}
	}
}

func nilSiVacio(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// demoConArchivos es el proveedor de demostración que además entrega los
// adjuntos (el de verdad no tiene nada para bajar).
type demoConArchivos struct{ whatsapp.Demo }

func (d *demoConArchivos) BajarMedia(_ context.Context, id string) ([]byte, string, error) {
	if strings.HasPrefix(id, "audio-") {
		return []byte(id), "audio/ogg", nil
	}
	return []byte("\x89PNG\r\n\x1a\n" + id), "image/png", nil
}

// whisperDeMentira contesta lo que dice el banco que dijo cada audio.
type whisperDeMentira struct {
	mu     sync.Mutex
	textos map[string]string
}

func (w *whisperDeMentira) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f, _, err := r.FormFile("file")
	if err != nil {
		http.Error(rw, err.Error(), 400)
		return
	}
	b, _ := io.ReadAll(f)
	w.mu.Lock()
	texto := w.textos[string(b)]
	w.mu.Unlock()
	_ = json.NewEncoder(rw).Encode(map[string]string{"text": texto})
}

const secretoDelBanco = "secreto-del-banco"

func TestBancoDeConversacionesPorElWebhook(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	sembrarCatalogoDelBanco(t, ctx, pool)
	banco := leerDelBanco[bancoDelBot](t, "banco_de_conversaciones.json")

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	whisper := &whisperDeMentira{textos: map[string]string{}}
	srvWhisper := httptest.NewServer(whisper)
	defer srvWhisper.Close()
	// La hora: la de verdad, salvo en las conversaciones que dicen otra (el
	// horario de atención). Con una hora fija en todas, la cola ponía el
	// turno antes que los mensajes que faltaban de la ráfaga y lo dicho en
	// las últimas 12 horas quedaba «viejo».
	var reloj time.Time
	var mu sync.Mutex
	wa := whatsapp.Nuevo(pool, whatsapp.Config{URLBase: "https://mjbj.test", AppSecret: secretoDelBanco, WhisperURL: srvWhisper.URL,
		CarpetaPrivada: t.TempDir(), CarpetaSubidas: t.TempDir(), HorasParaPagar: 48}, nil, log)
	wa.ConBuscador(buscadorDelBot(pool), fichaDelBot(pool)).ConCortes(corteadorDelBot(pool, log)).ConPedidos(pedidorDelBot(pool, log)).
		ConEsperaRafaga(time.Millisecond).ConProveedor(&demoConArchivos{}).
		ConReloj(func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			if reloj.IsZero() {
				return time.Now()
			}
			return reloj
		})
	c := cola.Nueva(sqlc.New(pool), log)
	wa.Registrar(c)
	mux := http.NewServeMux()
	wa.Rutas(mux)

	procesar := func() {
		t.Helper()
		// Los audios se transcriben aparte (lanzarAudio): se espera a que
		// no quede ninguno sin texto antes de dar el turno por cerrado.
		for i := 0; i < 100; i++ {
			if _, err := c.Procesar(ctx, 100); err != nil {
				t.Fatal(err)
			}
			var pendientes, encolados int
			_ = pool.QueryRow(ctx, `select count(*) from whatsapp_mensajes where tipo = 'audio' and datos->>'transcripcion' is null
				and coalesce(datos->>'audio', '') <> 'fallido'`).Scan(&pendientes)
			_ = pool.QueryRow(ctx, `select count(*) from trabajos where estado = 'pendiente' and proximo_intento_at <= now()`).Scan(&encolados)
			if pendientes == 0 && encolados == 0 {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
	}

	numeroDeMensaje := 0
	fallan, mensajes := 0, 0
	var ejemplos []string
	for n, conv := range banco.Conversaciones {
		numero := fmt.Sprintf("549223555%04d", n)
		if solo := os.Getenv("BANCO_SOLO"); solo != "" && !strings.Contains(","+solo+",", ","+conv.ID+",") {
			continue
		}
		mu.Lock()
		reloj = time.Time{}
		if conv.Ahora != "" {
			reloj, _ = time.Parse(time.RFC3339, conv.Ahora)
		}
		mu.Unlock()
		deshacer := prepararCaso(t, ctx, pool, conv.Ajustes, conv.Textos, conv.Ahorro)
		// Los cierres y las promociones bancarias, como los carga el panel:
		// fechas de acá, la promo hasta el final del día.
		for _, x := range conv.Cierres {
			if _, err := pool.Exec(ctx, `insert into cierres_del_local (desde, hasta, sucursal, motivo) values ($1::date, $2::date, nullif($3, ''), $4)`,
				x.Desde, x.Hasta, x.Sucursal, x.Motivo); err != nil {
				t.Fatal(err)
			}
		}
		for i, x := range conv.Promos {
			if _, err := pool.Exec(ctx, `insert into bank_promotions (medio, titulo, dias, orden, vigencia_desde, vigencia_hasta)
				values ($1, $2, $3, $4, ($5::date)::timestamp at time zone 'America/Argentina/Buenos_Aires',
				        ($6::date + interval '1 day' - interval '1 second') at time zone 'America/Argentina/Buenos_Aires')`,
				x.Medio, x.Titulo, x.Dias, i, x.Desde, x.Hasta); err != nil {
				t.Fatal(err)
			}
		}
		// Lo que esta conversación no tiene cargado, y sus zonas de envío.
		if len(conv.SinProductos) > 0 {
			if _, err := pool.Exec(ctx, `update products set active = false where slug = any($1)`, conv.SinProductos); err != nil {
				t.Fatal(err)
			}
			sin, deshacerAntes := conv.SinProductos, deshacer
			deshacer = func() {
				deshacerAntes()
				if _, err := pool.Exec(ctx, `update products set active = true where slug = any($1)`, sin); err != nil {
					t.Fatal(err)
				}
			}
		}
		if conv.Zonas != nil {
			cargarZonas(t, ctx, pool, conv.Zonas)
			deshacerAntes := deshacer
			deshacer = func() {
				deshacerAntes()
				cargarZonas(t, ctx, pool, leerDelBanco[catalogoDelBanco](t, "catalogo_del_banco.json").Zonas)
			}
		}
		if len(conv.Cierres)+len(conv.Promos) > 0 {
			deshacerAntes := deshacer
			deshacer = func() {
				deshacerAntes()
				if _, err := pool.Exec(ctx, `delete from cierres_del_local`); err != nil {
					t.Fatal(err)
				}
				if _, err := pool.Exec(ctx, `delete from bank_promotions`); err != nil {
					t.Fatal(err)
				}
			}
		}

		if len(conv.Pedidos) > 0 {
			sembrarPedidosDelBanco(t, ctx, pool, numero, "Cliente "+conv.ID, conv.Pedidos)
		}
		var problemas []string
		ultimoDelCliente, anterior := "", ""
		for i, tu := range conv.Turnos {
			mensajes += len(tu.Mensajes)
			var antesQuotes, antesPedidos int
			_ = pool.QueryRow(ctx, `select count(*) from orders`).Scan(&antesPedidos)
			var yaSalieron []string
			if err := pool.QueryRow(ctx, `select coalesce(array_agg(m.id::text), '{}') from whatsapp_mensajes m
				join whatsapp_conversaciones c on c.id = m.conversacion_id where c.wa_jid like $1 || '%' and m.direccion = 'saliente'`, numero).Scan(&yaSalieron); err != nil {
				t.Fatal(err)
			}
			_ = pool.QueryRow(ctx, `select count(*) from quotes`).Scan(&antesQuotes)
			for _, crudo := range tu.Mensajes {
				numeroDeMensaje++
				id := fmt.Sprintf("wamid.BANCO%06d", numeroDeMensaje)
				m := mensajeDelBanco(crudo, id, ultimoDelCliente, whisper)
				if m["type"] != "edit" && m["type"] != "revoke" && m["type"] != "reaction" {
					ultimoDelCliente = id
				}
				m["from"], m["timestamp"] = numero, fmt.Sprint(time.Now().Unix())
				contacto := map[string]any{"profile": map[string]any{"name": "Cliente " + conv.ID}, "wa_id": numero}
				if conv.SinNombre {
					contacto = map[string]any{"wa_id": numero}
				}
				cuerpo, _ := json.Marshal(map[string]any{"object": "whatsapp_business_account", "entry": []any{map[string]any{
					"id": "102290129340398", "changes": []any{map[string]any{"field": "messages", "value": map[string]any{
						"messaging_product": "whatsapp", "metadata": map[string]any{"display_phone_number": "5492236363531", "phone_number_id": "106540352242922"},
						"contacts": []any{contacto},
						"messages": []any{m}}}}}}})
				req := httptest.NewRequest("POST", "/api/whatsapp/webhook", strings.NewReader(string(cuerpo)))
				req.Header.Set("X-Hub-Signature-256", whatsapp.Firmar(cuerpo, secretoDelBanco))
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, req)
				if w.Code != 200 {
					t.Fatalf("%s: el webhook contestó %d %s", conv.ID, w.Code, w.Body.String())
				}
				// Llegan uno atrás del otro: el turno se pide con cada uno y
				// lo atiende la cola cuando llegó toda la ráfaga.
			}
			procesar()
			var salientes []string
			filas, _ := pool.Query(ctx, `select coalesce(m.cuerpo, ''), coalesce(m.origen, '') from whatsapp_mensajes m
				join whatsapp_conversaciones c on c.id = m.conversacion_id
				where c.wa_jid like $1 || '%' and m.direccion = 'saliente' and not (m.id::text = any($2)) order by m.created_at`, numero, yaSalieron)
			var sistema []string
			for filas.Next() {
				var cuerpo, origen string
				_ = filas.Scan(&cuerpo, &origen)
				if origen == "bot" {
					salientes = append(salientes, cuerpo)
				} else {
					sistema = append(sistema, cuerpo)
				}
			}
			filas.Close()
			var estado, motivo string
			_ = pool.QueryRow(ctx, `select bot_estado::text, coalesce(bot_motivo, '') from whatsapp_conversaciones where wa_jid like $1 || '%'`, numero).Scan(&estado, &motivo)
			var nuevas int
			_ = pool.QueryRow(ctx, `select count(*) from quotes`).Scan(&nuevas)
			var item struct {
				descripcion, presentacion string
				cantidad                  float64
			}
			if nuevas > antesQuotes {
				_ = pool.QueryRow(ctx, `select i.descripcion, coalesce(i.presentacion, ''), i.cantidad::float8 from quote_items i
					join quotes q on q.id = i.quote_id where q.estado = 'revision' and q.origen = 'whatsapp' order by q.created_at desc limit 1`).
					Scan(&item.descripcion, &item.presentacion, &item.cantidad)
			}
			var pedidos int
			_ = pool.QueryRow(ctx, `select count(*) from orders`).Scan(&pedidos)
			pedidos -= antesPedidos
			var carrito whatsapp.CarritoBot
			var crudo *string
			_ = pool.QueryRow(ctx, `select bot_carrito::text from whatsapp_conversaciones where wa_jid like $1 || '%'`, numero).Scan(&crudo)
			if crudo != nil {
				_ = json.Unmarshal([]byte(*crudo), &carrito)
			}
			texto := strings.Join(salientes, "\n\n")
			if os.Getenv("BANCO_VER") != "" {
				t.Logf("%s %d %q\n→ %s\n(estado %s, motivo %q)", conv.ID, i+1, tu.Mensajes, texto, estado, motivo)
			}
			mal := revisarDelBanco(tu, texto, len(salientes), estado == "derivada", motivo, nuevas-antesQuotes, item.descripcion, item.presentacion, item.cantidad, sistema, anterior)
			mal = append(mal, revisarElCarrito(tu, texto, estado == "derivada", pedidos, carrito)...)
			for _, p := range mal {
				problemas = append(problemas, fmt.Sprintf("turno %d %q: %s\n      → %q (estado %s, motivo %q)", i+1, tu.Mensajes, p, texto, estado, motivo))
			}
			if texto != "" {
				anterior = salientes[len(salientes)-1]
			}
		}
		deshacer()
		if testing.Verbose() {
			t.Logf("%s: %d turnos, %d problemas", conv.ID, len(conv.Turnos), len(problemas))
		}
		if len(problemas) > 0 {
			fallan++
			ejemplos = append(ejemplos, conv.ID)
			t.Errorf("%s:\n  %s", conv.ID, strings.Join(problemas, "\n  "))
		}
	}
	t.Logf("banco por el webhook: %d conversaciones, %d mensajes, %d fallan %v", len(banco.Conversaciones), mensajes, fallan, ejemplos)
}

// prepararCaso pone los ajustes, los textos editados y el modo ahorro de una
// conversación, y devuelve con qué se deshacen.
func prepararCaso(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ajustes, textos map[string]string, ahorro bool) func() {
	t.Helper()
	var deshacer []string
	var args [][]any
	for clave, valor := range ajustes {
		var antes *string
		_ = pool.QueryRow(ctx, `select valor from site_settings where clave = $1`, clave).Scan(&antes)
		if _, err := pool.Exec(ctx, `insert into site_settings (clave, valor) values ($1, $2) on conflict (clave) do update set valor = excluded.valor`, clave, valor); err != nil {
			t.Fatal(err)
		}
		if antes == nil {
			deshacer, args = append(deshacer, `delete from site_settings where clave = $1`), append(args, []any{clave})
		} else {
			deshacer, args = append(deshacer, `update site_settings set valor = $2 where clave = $1`), append(args, []any{clave, *antes})
		}
	}
	for clave, valor := range textos {
		if _, err := pool.Exec(ctx, `insert into textos_del_sitio (clave, valor) values ($1, $2)`, clave, valor); err != nil {
			t.Fatal(err)
		}
		deshacer, args = append(deshacer, `delete from textos_del_sitio where clave = $1`), append(args, []any{clave})
	}
	if ahorro {
		// El 80 % del tope: nueve mensajes de otra conversación con un tope de
		// diez (los de la demostración no cuentan).
		var conv string
		if err := pool.QueryRow(ctx, `insert into whatsapp_conversaciones (wa_jid, display_name) values ('5492230000000@s.whatsapp.net', 'Otro') returning id::text`).Scan(&conv); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 9; i++ {
			if _, err := pool.Exec(ctx, `insert into whatsapp_mensajes (conversacion_id, direccion, tipo, cuerpo, estado, origen, wa_message_id, ocurrido_at)
				values ($1, 'saliente', 'texto', 'x', 'enviado', 'panel', $2, now())`, conv, fmt.Sprintf("wamid.AHORRO%d", i)); err != nil {
				t.Fatal(err)
			}
		}
		_, _ = pool.Exec(ctx, `insert into site_settings (clave, valor) values ('whatsapp_tope_mensajes', '10') on conflict (clave) do update set valor = '10'`)
		deshacer = append(deshacer, `delete from whatsapp_mensajes where conversacion_id = $1`, `delete from whatsapp_conversaciones where id = $1`, `delete from site_settings where clave = 'whatsapp_tope_mensajes' and $1::text is not null`)
		args = append(args, []any{conv}, []any{conv}, []any{conv})
	}
	return func() {
		for i := len(deshacer) - 1; i >= 0; i-- {
			if _, err := pool.Exec(ctx, deshacer[i], args[i]...); err != nil {
				t.Fatalf("%s: %v", deshacer[i], err)
			}
		}
	}
}

// mensajeDelBanco arma el mensaje de Meta para una línea del banco.
func mensajeDelBanco(crudo, id, anterior string, w *whisperDeMentira) map[string]any {
	m := map[string]any{"id": id}
	if !strings.HasPrefix(crudo, "[") {
		m["type"], m["text"] = "text", map[string]any{"body": crudo}
		return m
	}
	fin := strings.Index(crudo, "]")
	marca, resto := crudo[1:fin], strings.TrimSpace(crudo[fin+1:])
	switch marca {
	case "sticker":
		m["type"], m["sticker"] = "sticker", map[string]any{"id": "sticker-" + id, "mime_type": "image/webp", "animated": false}
	case "reaccion":
		m["type"], m["reaction"] = "reaction", map[string]any{"message_id": "wamid.ALGO", "emoji": resto}
	case "ubicacion":
		m["type"], m["location"] = "location", map[string]any{"latitude": -38.0, "longitude": -57.55, "name": "Obra", "address": "Alem 3200"}
	case "contacto":
		m["type"], m["contacts"] = "contacts", []any{map[string]any{"name": map[string]any{"formatted_name": "Juan Carpintero"},
			"phones": []any{map[string]any{"phone": "+54 9 223 555-0101", "wa_id": "5492235550101"}}}}
	case "imagen", "video", "documento":
		tipo := map[string]string{"imagen": "image", "video": "video", "documento": "document"}[marca]
		media := map[string]any{"id": "medio-" + id, "mime_type": "image/jpeg"}
		if resto != "" {
			media["caption"] = resto
		}
		if tipo == "document" {
			media["filename"], media["mime_type"] = "despiece.pdf", "application/pdf"
		}
		m["type"], m[tipo] = tipo, media
	case "audio":
		w.mu.Lock()
		w.textos["audio-"+id] = resto
		w.mu.Unlock()
		m["type"], m["audio"] = "audio", map[string]any{"id": "audio-" + id, "mime_type": "audio/ogg; codecs=opus", "voice": true}
	case "editado":
		m["type"], m["edit"] = "edit", map[string]any{"original_message_id": anterior, "message": map[string]any{"type": "text", "text": map[string]any{"body": resto}}}
	case "borrado":
		m["type"], m["revoke"] = "revoke", map[string]any{"original_message_id": anterior}
	default:
		m["type"], m["errors"] = "unsupported", []any{map[string]any{"code": 131051, "title": "Message type unknown"}}
	}
	return m
}

func sinTildesDelBanco(s string) string {
	return strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u").Replace(strings.ToLower(s))
}

// revisarDelBanco compara un turno con lo esperado.
func revisarDelBanco(e turnoDelBanco, texto string, cuantos int, derivada bool, motivo string, presupuestos int,
	descripcion, presentacion string, cantidad float64, sistema []string, anterior string) []string {
	var mal []string
	bajo := sinTildesDelBanco(texto)
	conEnlace := strings.Contains(texto, "/api/whatsapp/hablar/") || strings.Contains(texto, "wa.me/")
	switch e.Espera {
	case "calla":
		if texto != "" {
			mal = append(mal, "tenía que callarse")
		}
	case "contesta":
		if texto == "" || derivada {
			mal = append(mal, fmt.Sprintf("tenía que contestar sin pasar a nadie (derivada=%v)", derivada))
		}
	case "deriva":
		if !conEnlace || !derivada {
			mal = append(mal, fmt.Sprintf("tenía que pasar a una persona con el enlace (derivada=%v)", derivada))
		}
	case "persona":
		if !derivada || conEnlace || texto == "" {
			mal = append(mal, fmt.Sprintf("tenía que pasar a la bandeja por este número (derivada=%v, enlace=%v)", derivada, conEnlace))
		}
	case "presupuesto":
		if presupuestos != 1 {
			mal = append(mal, fmt.Sprintf("tenía que armar un presupuesto (armó %d)", presupuestos))
		}
	case "pregunta":
		if !strings.Contains(texto, "¿") || presupuestos > 0 || conEnlace {
			mal = append(mal, "tenía que preguntar cuál")
		}
	case "corte":
		if !strings.Contains(texto, "/corte") {
			mal = append(mal, "tenía que armar el corte")
		}
	case "carrito", "pedido":
		// Los revisa revisarElCarrito.
		if presupuestos > 0 {
			mal = append(mal, "armó un presupuesto en vez de sumar al carrito")
		}
	}
	if e.Item != nil && presupuestos > 0 {
		// La parte, en el sentido que dice la descripción esperada (a lo
		// largo, salvo «al ancho» o «en cruz»).
		fr := ""
		if f := e.Item.Fraccion; f != "" {
			sentido := "-largo"
			switch {
			case strings.Contains(e.Item.Descripcion, "al ancho"):
				sentido = "-ancho"
			case strings.Contains(e.Item.Descripcion, "en cruz"):
				sentido = "-cruz"
			}
			fr = f + sentido
			if f == "1/2" {
				fr = "media" + strings.Replace(sentido, "-", "_", 1)
			}
		}
		if !strings.Contains(descripcion, e.Item.Descripcion) || cantidad != e.Item.Cantidad || presentacion != fr {
			mal = append(mal, fmt.Sprintf("presupuesto de %q × %v (%q), quería %+v", descripcion, cantidad, presentacion, *e.Item))
		}
	}
	for _, c := range e.Contiene {
		if !strings.Contains(bajo, sinTildesDelBanco(c)) {
			mal = append(mal, "falta «"+c+"»")
		}
	}
	for _, c := range e.NoContiene {
		if strings.Contains(bajo, sinTildesDelBanco(c)) {
			mal = append(mal, "sobra «"+c+"»")
		}
	}
	if e.Motivo != "" && !strings.Contains(sinTildesDelBanco(motivo), sinTildesDelBanco(e.Motivo)) {
		mal = append(mal, "el motivo no dice «"+e.Motivo+"»")
	}
	if e.Enlace != "" && !strings.Contains(texto, e.Enlace) {
		mal = append(mal, "el enlace no lleva «"+e.Enlace+"»")
	}
	if e.Sistema != "" && !strings.Contains(strings.Join(sistema, " "), e.Sistema) {
		mal = append(mal, "no salió «"+e.Sistema+"»")
	}
	// Una ráfaga, una respuesta: nunca dos mensajes del bot por turno.
	if cuantos > 1 {
		mal = append(mal, fmt.Sprintf("mandó %d mensajes en un turno", cuantos))
	}
	if texto != "" {
		// El carrito dice los precios: es lo que se paga por el enlace.
		if strings.Contains(texto, "$") && !e.PermitePrecio && e.Espera != "carrito" && e.Espera != "pedido" {
			mal = append(mal, "dio un precio")
		}
		if n := len([]rune(texto)); n > 1200 {
			mal = append(mal, fmt.Sprintf("larguísimo: %d caracteres", n))
		}
		for _, x := range []string{"%!", "<nil>", "undefined", "null", "slug", "sin_idea", "\n\n\n"} {
			if strings.Contains(texto, x) {
				mal = append(mal, "tiene «"+x+"»")
			}
		}
		if texto == anterior {
			mal = append(mal, "repitió la respuesta anterior")
		}
		// Una ráfaga es una respuesta: nunca dos listas, dos saludos ni el
		// mismo párrafo dos veces (Fer, la prueba en vivo del 21/12/2026).
		for _, x := range []string{"Esto tenemos:", "¡Hola!", "¿De cuál te paso el presupuesto?", "escribile acá:", "Escribile acá:"} {
			if strings.Count(texto, x) > 1 {
				mal = append(mal, "dijo dos veces «"+x+"»")
			}
		}
		vistos := map[string]bool{}
		for _, p := range strings.Split(texto, "\n\n") {
			if p = strings.TrimSpace(p); p != "" && vistos[p] {
				mal = append(mal, "repitió un párrafo: «"+p+"»")
			}
			vistos[p] = true
		}
	}
	return mal
}

// revisarElCarrito mira el carrito del bot y los pedidos que creó: con
// «carrito», el renglón tiene que estar (con su cantidad) y la charla seguir
// con el bot; con «pedido», un pedido nuevo y su enlace con el token.
func revisarElCarrito(e turnoDelBanco, texto string, derivada bool, pedidos int, c whatsapp.CarritoBot) []string {
	var mal []string
	switch e.Espera {
	case "carrito":
		if derivada {
			mal = append(mal, "tenía que sumar al carrito sin pasar a nadie")
		}
		if e.Item != nil {
			esta := false
			for _, i := range c.Items {
				if strings.Contains(i.Descripcion, e.Item.Descripcion) && i.Cantidad == e.Item.Cantidad {
					esta = true
				}
			}
			if !esta {
				mal = append(mal, fmt.Sprintf("el carrito no tiene %+v: %+v", *e.Item, c.Items))
			}
		} else if len(c.Items) == 0 {
			mal = append(mal, "el carrito quedó vacío")
		}
		if pedidos > 0 {
			mal = append(mal, "creó un pedido antes de tiempo")
		}
	case "pedido":
		if pedidos != 1 || derivada || !strings.Contains(texto, "/pedido/") || !strings.Contains(texto, "?t=") {
			mal = append(mal, fmt.Sprintf("tenía que crear un pedido y mandar el enlace (creó %d, derivada=%v)", pedidos, derivada))
		}
		if len(c.Items) > 0 {
			mal = append(mal, "el carrito no se vació al crear el pedido")
		}
	default:
		if pedidos > 0 {
			mal = append(mal, fmt.Sprintf("creó %d pedidos", pedidos))
		}
	}
	return mal
}
