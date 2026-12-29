package conector

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"mjbj/internal/api/claudeapi"
	"mjbj/internal/auth"
)

func unaFoto(t testing.TB) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 640; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (e *entorno) sesion(t *testing.T, correo string) *auth.Sesion {
	ses, err := e.ses.SesionDelUsuario(context.Background(), e.usuario(t, correo))
	if err != nil || ses == nil {
		t.Fatal(err)
	}
	return ses
}

func (e *entorno) valor(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var v string
	if err := e.s.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// llamada devuelve el texto y las imágenes de una herramienta.
func (e *entorno) llamada(t *testing.T, acceso, nombre string, args map[string]any) (string, bool, int) {
	t.Helper()
	st, r := e.rpc(t, acceso, "tools/call", map[string]any{"name": nombre, "arguments": args})
	if st != 200 || r["errorRPC"] != nil {
		t.Fatalf("%s: %d %v", nombre, st, r)
	}
	cs, _ := r["content"].([]any)
	var txt string
	imagenes := 0
	for _, c := range cs {
		m := c.(map[string]any)
		switch m["type"] {
		case "text":
			if txt == "" {
				txt, _ = m["text"].(string)
			}
		case "image":
			if m["mimeType"] == "image/jpeg" && len(m["data"].(string)) > 100 {
				imagenes++
			}
		}
	}
	esError, _ := r["isError"].(bool)
	return txt, esError, imagenes
}

// Desconectar desde el panel corta el token en el pedido siguiente, y cada
// uno ve y corta solo las suyas.
func TestDesconectarDesdeElPanel(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	admin := e.conectar(t, "admin@prueba.local")
	vendedor := e.conectar(t, "vendedor@prueba.local")
	api := NuevaAPI(e.s.pool, silencio, e.srv.URL)
	conVendedor := auth.ConSesion(ctx, e.sesion(t, "vendedor@prueba.local"))
	conAdmin := auth.ConSesion(ctx, e.sesion(t, "admin@prueba.local"))

	// El vendedor ve la suya, con la dirección para conectar.
	r, err := api.MisConexionesConClaude(conVendedor, claudeapi.MisConexionesConClaudeRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	mias := r.(respuestaPanel).v.(map[string]any)
	cs := mias["conexiones"].([]Conexion)
	if mias["direccion"] != e.srv.URL+"/mcp" || len(cs) != 1 || cs[0].Persona != "Persona vendedor" || cs[0].App != "Claude" || !cs[0].Vigente {
		t.Fatalf("las del vendedor: %+v", mias)
	}
	// La pantalla de todas no es suya.
	if _, err := api.ConexionesConClaude(conVendedor, claudeapi.ConexionesConClaudeRequestObject{}); err == nil {
		t.Fatal("el vendedor vio las de todos")
	}
	ra, _ := api.ConexionesConClaude(conAdmin, claudeapi.ConexionesConClaudeRequestObject{})
	todas := ra.(respuestaPanel).v.(map[string]any)["conexiones"].([]Conexion)
	if len(todas) != 2 {
		t.Fatalf("las de todos: %+v", todas)
	}
	var deAdmin, deVendedor string
	for _, c := range todas {
		if c.Correo == "admin@prueba.local" {
			deAdmin = c.ID
		} else {
			deVendedor = c.ID
		}
	}
	// El vendedor no corta la del admin (404, como si no existiera).
	if _, err := api.DesconectarMiClaude(conVendedor, claudeapi.DesconectarMiClaudeRequestObject{Id: openapi_types.UUID(uuidDe(t, deAdmin))}); err == nil {
		t.Fatal("el vendedor cortó la del admin")
	}
	if st, _ := e.rpc(t, admin.Acceso, "tools/list", map[string]any{}); st != 200 {
		t.Fatalf("la del admin dejó de andar: %d", st)
	}
	// El admin corta la del vendedor: el token deja de servir al instante.
	if st, _ := e.rpc(t, vendedor.Acceso, "tools/list", map[string]any{}); st != 200 {
		t.Fatalf("antes de cortar: %d", st)
	}
	if _, err := api.DesconectarDeClaude(conAdmin, claudeapi.DesconectarDeClaudeRequestObject{Id: openapi_types.UUID(uuidDe(t, deVendedor))}); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.rpc(t, vendedor.Acceso, "tools/list", map[string]any{}); st != 401 {
		t.Fatalf("el token cortado sigue andando: %d", st)
	}
	if st, _ := e.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {vendedor.Renovar}}); st != 400 {
		t.Fatalf("la renovación cortada sigue andando: %d", st)
	}
	r, _ = api.MisConexionesConClaude(conVendedor, claudeapi.MisConexionesConClaudeRequestObject{})
	cs = r.(respuestaPanel).v.(map[string]any)["conexiones"].([]Conexion)
	if len(cs) != 1 || cs[0].Vigente || cs[0].RevocadaPor == nil || !strings.Contains(*cs[0].RevocadaPor, "Persona admin") {
		t.Fatalf("la cortada: %+v", cs)
	}
	if n := e.valor(t, `select count(*)::text from audit_log where entidad = 'conector' and accion = 'eliminar'`); n != "1" {
		t.Fatalf("bitácora: %s", n)
	}
	// El vendedor corta la suya (la nueva).
	otra := e.conectar(t, "vendedor@prueba.local")
	r, _ = api.MisConexionesConClaude(conVendedor, claudeapi.MisConexionesConClaudeRequestObject{})
	var nueva string
	for _, c := range r.(respuestaPanel).v.(map[string]any)["conexiones"].([]Conexion) {
		if c.Vigente {
			nueva = c.ID
		}
	}
	if _, err := api.DesconectarMiClaude(conVendedor, claudeapi.DesconectarMiClaudeRequestObject{Id: openapi_types.UUID(uuidDe(t, nueva))}); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.rpc(t, otra.Acceso, "tools/list", map[string]any{}); st != 401 {
		t.Fatalf("la propia cortada sigue andando: %d", st)
	}
}

func uuidDe(t *testing.T, s string) [16]byte {
	var u openapi_types.UUID
	if err := u.UnmarshalText([]byte(s)); err != nil {
		t.Fatal(err)
	}
	return u
}

// La limpieza saca las apps que nunca se conectaron (la «Prueba de humo»)
// y deja las que tienen una conexión.
func TestLaLimpiezaDelConector(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.conectar(t, "admin@prueba.local")
	if _, err := e.s.pool.Exec(ctx, `insert into conector_clientes (id, nombre, redirecciones, creado_at) values
		('mjbj_c_humo', 'Prueba de humo', '{https://claude.ai/api/mcp/auth_callback}', now() - interval '3 days'),
		('mjbj_c_reciente', 'Recién', '{https://claude.ai/api/mcp/auth_callback}', now() - interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	_, _ = e.s.pool.Exec(ctx, `update conector_clientes set creado_at = now() - interval '3 days'`)
	_, _ = e.s.pool.Exec(ctx, `update conector_clientes set creado_at = now() - interval '1 hour' where id = 'mjbj_c_reciente'`)
	_, _ = e.s.pool.Exec(ctx, `update conector_codigos set vence_at = now() - interval '2 hours'`)
	// El registro de una app nueva barre lo de antes.
	e.registrar(t)
	if n := e.valor(t, `select count(*)::text from conector_clientes where nombre = 'Prueba de humo'`); n != "0" {
		t.Fatal("la prueba de humo sigue registrada")
	}
	if n := e.valor(t, `select count(*)::text from conector_clientes where id = 'mjbj_c_reciente'`); n != "1" {
		t.Fatal("se borró una app de hace una hora")
	}
	if n := e.valor(t, `select count(*)::text from conector_conexiones`); n != "1" {
		t.Fatal("se borró la app con conexión")
	}
	if n := e.valor(t, `select count(*)::text from conector_codigos`); n != "0" {
		t.Fatal("quedaron códigos vencidos")
	}
}

// La lista de un proveedor y su ficha, por el conector, contra la base.
func TestProveedoresPorElConector(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	admin := e.conectar(t, "admin@prueba.local")
	vendedor := e.conectar(t, "vendedor@prueba.local")

	// Alta de la ficha.
	txt, esError, _ := e.llamada(t, admin.Acceso, "guardar_proveedor", map[string]any{"nombre": "Maderas del Sur", "cuit": "30-71234567-1",
		"telefono": "011 4444-5555", "diasPago": 30})
	if esError {
		t.Fatalf("alta: %s", txt)
	}
	var alta struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(txt), &alta)
	if alta.ID == "" {
		t.Fatalf("alta sin id: %s", txt)
	}
	// Corregir un campo no borra los demás.
	if txt, esError, _ := e.llamada(t, admin.Acceso, "guardar_proveedor", map[string]any{"id": alta.ID, "telefono": "011 5555-6666"}); esError {
		t.Fatalf("corregir: %s", txt)
	}
	if got := e.valor(t, `select nombre || '|' || coalesce(cuit,'') || '|' || coalesce(telefono,'') || '|' || dias_pago from suppliers where id = $1`, alta.ID); got != "Maderas del Sur|30712345671|011 5555-6666|30" &&
		got != "Maderas del Sur|30-71234567-1|011 5555-6666|30" {
		t.Fatalf("la ficha quedó: %s", got)
	}
	// El vendedor no ve las herramientas de proveedores.
	_, r := e.rpc(t, vendedor.Acceso, "tools/list", map[string]any{})
	if ns := nombres(r); ns["guardar_proveedor"] || ns["lista_de_proveedor_vista_previa"] {
		t.Fatalf("el vendedor ve proveedores: %v", ns)
	}

	// La lista: el código del proveedor apareado con FEN18.
	if _, err := e.s.pool.Exec(ctx, `insert into supplier_variant_codes (supplier_id, variant_id, codigo) values ($1, $2, 'MS-100')`, alta.ID, e.fen18); err != nil {
		t.Fatal(err)
	}
	txt, esError, _ = e.llamada(t, admin.Acceso, "lista_de_proveedor_vista_previa", map[string]any{"proveedor": alta.ID,
		"csv": "codigo,descripcion,precio\nMS-100,Fenolico 18,60000\nMS-999,Otra cosa,1000\n", "columnaCodigo": "codigo", "columnaPrecio": "precio",
		"columnaDescripcion": "descripcion", "precioEsNeto": true, "margenPorcentaje": 50})
	if esError {
		t.Fatalf("vista previa: %s", txt)
	}
	var v struct {
		ID      string `json:"vistaPreviaId"`
		Resumen struct {
			Apareadas  int `json:"apareadas"`
			SinAparear int `json:"sinAparear"`
		} `json:"resumen"`
		Cambios []struct {
			Codigo      string  `json:"codigo"`
			Costo       float64 `json:"costoSinIva"`
			PrecioNuevo float64 `json:"precioVentaSugerido"`
			SeAplica    bool    `json:"seAplica"`
		} `json:"cambios"`
	}
	if err := json.Unmarshal([]byte(txt), &v); err != nil || v.ID == "" || v.Resumen.Apareadas != 1 || v.Resumen.SinAparear != 1 ||
		len(v.Cambios) != 1 || v.Cambios[0].Costo != 60000 {
		t.Fatalf("vista previa: %v %s", err, txt)
	}
	sugerido := v.Cambios[0].PrecioNuevo
	if p := e.valor(t, `select price::text from price_list_items where variant_id = $1 and price_list_id = $2`, e.fen18, e.general); !strings.HasPrefix(p, "84500") {
		t.Fatalf("la vista previa cambió el precio: %s", p)
	}
	// Otra conexión no la confirma; la del admin sí, una vez.
	if txt, esError, _ := e.llamada(t, e.conectar(t, "admin@prueba.local").Acceso, "lista_de_proveedor_confirmar", map[string]any{"vistaPreviaId": v.ID}); !esError {
		t.Fatalf("confirmó otra conexión: %s", txt)
	}
	txt, esError, _ = e.llamada(t, admin.Acceso, "lista_de_proveedor_confirmar", map[string]any{"vistaPreviaId": v.ID, "incluirBajas": true})
	if esError {
		t.Fatalf("confirmar: %s", txt)
	}
	if v.Cambios[0].SeAplica || sugerido > 84500 {
		if p := e.valor(t, `select price::text from price_list_items where variant_id = $1 and price_list_id = $2`, e.fen18, e.general); strings.HasPrefix(p, "84500") {
			t.Fatalf("el precio no cambió: %s (sugerido %v)", p, sugerido)
		}
	}
	if c := e.valor(t, `select coalesce(costo_neto::text, '') from supplier_variant_codes where codigo = 'MS-100'`); !strings.HasPrefix(c, "60000") {
		t.Fatalf("el costo del proveedor quedó en %q", c)
	}
	if n := e.valor(t, `select count(*)::text from listas_proveedor_aplicadas`); n != "1" {
		t.Fatalf("listas aplicadas (para deshacer): %s", n)
	}
	if txt, esError, _ := e.llamada(t, admin.Acceso, "lista_de_proveedor_confirmar", map[string]any{"vistaPreviaId": v.ID}); !esError {
		t.Fatalf("confirmó dos veces: %s", txt)
	}
}

// Las fotos por el conector: quién las ve, el lote con SSRF y no-fotos, las
// miniaturas como imagen y el confirmar.
func TestFotosPorElConector(t *testing.T) {
	e := armar(t)
	admin := e.conectar(t, "admin@prueba.local")
	contador := e.conectar(t, "contador@prueba.local")
	deposito := e.conectar(t, "deposito@prueba.local")
	for _, tk := range []tokens{contador, deposito} {
		_, r := e.rpc(t, tk.Acceso, "tools/list", map[string]any{})
		if ns := nombres(r); ns["fotos_en_lote_vista_previa"] || ns["link_para_subir_fotos"] || ns["productos_sin_foto"] || ns["productos_vista_previa"] {
			t.Fatalf("ve las de fotos o productos: %v", ns)
		}
	}
	_, r := e.rpc(t, admin.Acceso, "tools/list", map[string]any{})
	ns := nombres(r)
	for _, n := range []string{"productos_sin_foto", "foto_desde_link_vista_previa", "fotos_en_lote_vista_previa", "fotos_de_zip_vista_previa",
		"fotos_en_lote_confirmar", "fotos_de_carpeta_drive", "link_para_subir_fotos", "productos_vista_previa", "productos_confirmar"} {
		if !ns[n] {
			t.Errorf("el admin no ve %s", n)
		}
	}
	txt, esError, _ := e.llamada(t, admin.Acceso, "productos_sin_foto", map[string]any{})
	if esError || !strings.Contains(txt, `"codigo":"FEN18"`) {
		t.Fatalf("sin foto: %s", txt)
	}
	txt, esError, imgs := e.llamada(t, admin.Acceso, "fotos_en_lote_vista_previa", map[string]any{"fotos": []any{
		map[string]any{"producto": "FEN18", "url": e.fotos + "/fen.png"},
		map[string]any{"producto": "FEN18", "url": "https://169.254.169.254/latest/meta-data/"},
		map[string]any{"producto": "FEN18", "url": e.fotos + "/no-existe"},
		map[string]any{"producto": "NOEXISTE", "url": e.fotos + "/x.png"},
	}})
	if esError || imgs != 1 {
		t.Fatalf("vista previa: %d imágenes, %s", imgs, txt)
	}
	var v struct {
		ID      string         `json:"loteId"`
		Resumen map[string]int `json:"resumen"`
	}
	_ = json.Unmarshal([]byte(txt), &v)
	if v.ID == "" || v.Resumen["listas"] != 1 || v.Resumen["fallaron"] != 3 || !strings.Contains(txt, "interna") {
		t.Fatalf("resumen: %s", txt)
	}
	if n := e.valor(t, `select count(*)::text from product_images`); n != "0" {
		t.Fatal("la vista previa cargó una foto")
	}
	txt, esError, _ = e.llamada(t, admin.Acceso, "fotos_en_lote_confirmar", map[string]any{"loteId": v.ID})
	if esError || !strings.Contains(txt, `"cargadas":1`) {
		t.Fatalf("confirmar: %s", txt)
	}
	if txt, esError, _ := e.llamada(t, admin.Acceso, "fotos_en_lote_confirmar", map[string]any{"loteId": v.ID}); !esError {
		t.Fatalf("confirmó dos veces: %s", txt)
	}
	// La lectura con la foto.
	fen := e.valor(t, `select product_id::text from product_variants where id = $1`, e.fen18)
	if txt, esError, imgs := e.llamada(t, admin.Acceso, "ver_producto", map[string]any{"id": fen, "conFoto": true}); esError || imgs != 1 {
		t.Fatalf("ver con foto: %d %s", imgs, txt)
	}
	if _, _, imgs := e.llamada(t, admin.Acceso, "ver_producto", map[string]any{"id": fen}); imgs != 0 {
		t.Fatal("mandó la foto sin pedirla")
	}
	// El link para el celular.
	txt, esError, _ = e.llamada(t, admin.Acceso, "link_para_subir_fotos", map[string]any{"productos": []any{"FEN18"}})
	if esError || !strings.Contains(txt, e.srv.URL+"/subir-fotos/") {
		t.Fatalf("link: %s", txt)
	}
	var l struct {
		Link string `json:"link"`
	}
	_ = json.Unmarshal([]byte(txt), &l)
	rr, b := e.pedir(t, "GET", strings.TrimPrefix(l.Link, e.srv.URL), "", "")
	if rr.StatusCode != 200 || !strings.Contains(b, "Fenólico") {
		t.Fatalf("la página del link: %d %s", rr.StatusCode, b)
	}
}

// Productos en cantidad: un lote con errores, el confirmar, el permiso y
// que confirmar dos veces no duplique.
func TestProductosEnCantidad(t *testing.T) {
	e := armar(t)
	admin := e.conectar(t, "admin@prueba.local")
	vendedor := e.conectar(t, "vendedor@prueba.local")
	filas := []any{
		map[string]any{"codigo": "OSB15", "nombre": "OSB", "categoria": "Placas", "medida": "15 mm", "unidad": "placa", "precio": 30000,
			"ventaPartida": true, "fracciones": []any{"1/4"}},
		map[string]any{"codigo": "OSB18", "nombre": "OSB", "categoria": "placas", "medida": "18 mm", "unidad": "placa", "precio": 36000},
		map[string]any{"codigo": "FEN18", "precio": 99000},                                                                     // corrección: solo el precio
		map[string]any{"codigo": "OSB15", "nombre": "Repetido", "categoria": "Placas"},                                         // código repetido
		map[string]any{"codigo": "TAB1", "nombre": "Tabla", "categoria": "Maderas Inventadas"},                                 // rubro que no existe
		map[string]any{"codigo": "TAB2", "nombre": "Tabla", "categoria": "Placas", "precio": "barato"},                         // precio inválido
		map[string]any{"codigo": "TAB3", "nombre": "Tirante", "categoria": "Placas", "unidad": "unidad", "ventaPartida": true}, // partida sin ser placa
		map[string]any{"codigo": "TAB4"}, // alta sin nombre
	}
	// El vendedor no carga precios.
	txt, esError, _ := e.llamada(t, vendedor.Acceso, "productos_vista_previa", map[string]any{"filas": filas[:1]})
	if esError || !strings.Contains(txt, "no carga precios") {
		t.Fatalf("vendedor con precios: %s", txt)
	}
	// Y el contador ni la ve (probado en TestFotosPorElConector con el depósito).
	txt, esError, _ = e.llamada(t, admin.Acceso, "productos_vista_previa", map[string]any{"filas": filas})
	if esError {
		t.Fatalf("vista previa: %s", txt)
	}
	var v struct {
		ID           string         `json:"vistaPreviaId"`
		Resumen      map[string]int `json:"resumen"`
		Correcciones []struct {
			Codigo  string `json:"codigo"`
			Cambios []struct {
				Campo, Antes, Despues string
			} `json:"cambios"`
		} `json:"correcciones"`
		Errores []struct {
			Codigo  string   `json:"codigo"`
			Errores []string `json:"errores"`
		} `json:"errores"`
	}
	if err := json.Unmarshal([]byte(txt), &v); err != nil || v.ID == "" || v.Resumen["altas"] != 2 || v.Resumen["correcciones"] != 1 || v.Resumen["conError"] != 5 {
		t.Fatalf("resumen: %v %s", err, txt)
	}
	if c := v.Correcciones[0]; c.Codigo != "FEN18" || len(c.Cambios) != 1 || c.Cambios[0].Campo != "precioGeneral" || !strings.HasPrefix(c.Cambios[0].Antes, "84500") || c.Cambios[0].Despues != "99000" {
		t.Fatalf("la corrección: %+v", v.Correcciones)
	}
	for _, quiero := range []string{"ya está en la fila 1", "no existe", "Solo una placa", "falta el nombre"} {
		if !strings.Contains(txt, quiero) {
			t.Errorf("falta el error %q en %s", quiero, txt)
		}
	}
	if n := e.valor(t, `select count(*)::text from product_variants`); n != "1" {
		t.Fatal("la vista previa dio de alta algo")
	}
	txt, esError, _ = e.llamada(t, admin.Acceso, "productos_confirmar", map[string]any{"vistaPreviaId": v.ID})
	if esError || !strings.Contains(txt, `"creados":2`) || !strings.Contains(txt, `"actualizados":1`) {
		t.Fatalf("confirmar: %s", txt)
	}
	if n := e.valor(t, `select count(*)::text from products where name = 'OSB'`); n != "1" {
		t.Fatalf("las dos medidas de OSB no quedaron en un producto: %s", n)
	}
	if got := e.valor(t, `select p.forma_de_venta::text || '|' || array_to_string(p.fracciones, ',') from products p where name = 'OSB'`); got != "entera_o_media|1/2,1/4" {
		t.Fatalf("venta partida: %s", got)
	}
	if p := e.valor(t, `select price::text from price_list_items where variant_id = $1 and price_list_id = $2`, e.fen18, e.general); !strings.HasPrefix(p, "99000") {
		t.Fatalf("el precio corregido: %s", p)
	}
	// La corrección no le borró la medida ni el nombre.
	if got := e.valor(t, `select p.name || '|' || v.label from product_variants v join products p on p.id = v.product_id where v.id = $1`, e.fen18); got != "Fenólico|18 mm" {
		t.Fatalf("la ficha corregida: %s", got)
	}
	// Dos veces, no.
	if txt, esError, _ := e.llamada(t, admin.Acceso, "productos_confirmar", map[string]any{"vistaPreviaId": v.ID}); !esError {
		t.Fatalf("confirmó dos veces: %s", txt)
	}
	// Y la misma carga otra vez no duplica: todo cae sobre lo que ya está.
	txt, _, _ = e.llamada(t, admin.Acceso, "productos_vista_previa", map[string]any{"filas": filas[:2]})
	var v2 struct {
		ID      string         `json:"vistaPreviaId"`
		Resumen map[string]int `json:"resumen"`
	}
	_ = json.Unmarshal([]byte(txt), &v2)
	if v2.Resumen["altas"] != 0 {
		t.Fatalf("la segunda vez son altas: %s", txt)
	}
	if v2.ID != "" {
		e.llamada(t, admin.Acceso, "productos_confirmar", map[string]any{"vistaPreviaId": v2.ID})
	}
	if n := e.valor(t, `select count(*)::text from product_variants`); n != "3" {
		t.Fatalf("medidas: %s", n)
	}
	if n := e.valor(t, `select count(*)::text from audit_log where entidad = 'migracion'`); n == "0" {
		t.Fatal("sin bitácora")
	}
}
