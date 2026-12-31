package conector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// El servidor MCP: el transporte «streamable HTTP» del SDK oficial, sin
// sesiones (cada pedido trae su token y se atiende solo), y un servidor por
// rol con las herramientas que ese rol ve en el panel.

const instrucciones = `Sos el asistente del ERP de Maderera Juan B. Justo (Argentina): pedidos, clientes y su cuenta corriente, productos, precios y stock, presupuestos, cobros, caja, cheques, compras y proveedores, facturación (ARCA), cortes de placa, reparto, reportes y WhatsApp.

- Ves lo mismo que la persona que conectó ve en el panel, según su puesto. Si una herramienta dice que no tiene permiso, es porque su puesto no ve esa pantalla.
- Los montos están en pesos argentinos (con IVA salvo que diga neto). Las fechas, en hora argentina.
- Para buscar algo sin saber dónde está, empezá por buscar_en_el_panel. Los ids que devuelve una herramienta sirven para las de «ver_…».
- Las fechas van como AAAA-MM-DD y los meses como AAAA-MM. Una respuesta muy larga viene recortada y lo dice («_recortado» o una línea al final): pedí el resto con un filtro o la página siguiente, no la des por completa.
- Lo vendido es lo cobrado (con el descuento ya restado); total es con IVA y netoVenta sin IVA.
- Para gráficos, usá las series (serie_de_ventas, ventas_por_mes, reporte_de_ventas, stock_valorizado, gastos_por_categoria, comparar_sucursales) y armá el gráfico vos.
- Cargar una lista de precios o la de un proveedor es en dos pasos: primero la vista previa, se la mostrás a la persona, y solo si dice que sí, el confirmar con el id de esa vista previa.
- Subir productos en cantidad (productos_vista_previa) y cargar fotos (fotos_en_lote_vista_previa, fotos_de_zip_vista_previa, foto_desde_link_vista_previa) también es en dos pasos, y el confirmar es uno por lote: mostrale el resumen y las miniaturas, y confirmá solo si dice que sí.
- Las fotos que la persona adjunta en el chat no te llegan como archivo: para cargarlas, pedí un link https (Drive, Dropbox, OneDrive, Google Fotos o una web), una carpeta de Drive compartida (fotos_de_carpeta_drive) o dale un link para subirlas desde el celular (link_para_subir_fotos). productos_sin_foto dice qué falta.
- Nada de esto cobra, factura, anula ni manda mensajes: eso se hace en el panel.`

// operacion es una ruta GET de los contratos.
type operacion struct {
	ruta       string
	parametros []*openapi3.Parameter
}

// Operaciones junta las operaciones de los contratos por su operationId.
func Operaciones(specs []*openapi3.T) map[string]operacion {
	ops := map[string]operacion{}
	for _, spec := range specs {
		if spec == nil || spec.Paths == nil {
			continue
		}
		for ruta, item := range spec.Paths.Map() {
			if item.Get == nil {
				continue
			}
			var ps []*openapi3.Parameter
			for _, p := range append(append(openapi3.Parameters{}, item.Parameters...), item.Get.Parameters...) {
				if p != nil && p.Value != nil {
					ps = append(ps, p.Value)
				}
			}
			ops[item.Get.OperationID] = operacion{ruta: ruta, parametros: ps}
		}
	}
	return ops
}

// ConContratos le da al conector los contratos de la API (para armar el
// esquema de cada herramienta de lectura). Sin una operación que exista,
// no arranca: una herramienta que apunta a nada es un error del programa.
func (s *Servicio) ConContratos(specs []*openapi3.T) *Servicio {
	s.ops = Operaciones(specs)
	s.servidores = map[sqlc.StaffRole]*mcp.Server{}
	return s
}

// Faltan son las herramientas de lectura cuya operación no es un GET de
// los contratos: la API no arranca con una (correrAPI lo controla).
func (s *Servicio) Faltan() []string {
	var out []string
	for _, h := range Lecturas {
		if _, ok := s.ops[h.Operacion]; !ok {
			out = append(out, h.Nombre+" ("+h.Operacion+")")
		}
	}
	return out
}

// esquemaDe es el JSON Schema de los parámetros de la operación.
func esquemaDe(op operacion, h Herramienta, rol sqlc.StaffRole) map[string]any {
	props := map[string]any{}
	var requeridos []string
	for _, p := range op.parametros {
		if slices.Contains(h.Sin, p.Name) || h.Fijos[p.Name] != "" || (p.In != "query" && p.In != "path") {
			continue
		}
		if roles.EsContador(&rol) && slices.Contains(h.DelDueno, p.Name) {
			continue
		}
		var esq map[string]any
		if p.Schema != nil && p.Schema.Value != nil {
			b, _ := json.Marshal(p.Schema.Value)
			_ = json.Unmarshal(b, &esq)
		}
		if esq == nil {
			esq = map[string]any{"type": "string"}
		}
		delete(esq, "nullable")
		if p.Description != "" && esq["description"] == nil {
			esq["description"] = p.Description
		}
		for k, v := range h.Parametros[p.Name] {
			esq[k] = v
		}
		if modo := h.Dias[p.Name]; modo != "" {
			delete(esq, "format")
			d := "AAAA-MM-DD"
			switch modo {
			case diaGuardado, hastaIncluidoAR:
				d += " (incluido)"
			case hastaAR:
				d += " (no incluido: para todo diciembre, hasta el 1 de enero)"
			}
			esq["description"] = d
		}
		if p.In == "path" {
			if esq["description"] == nil {
				esq["description"] = "El id (lo devuelve la búsqueda)."
			}
			requeridos = append(requeridos, p.Name)
		} else if p.Required {
			requeridos = append(requeridos, p.Name)
		}
		props[p.Name] = esq
	}
	e := map[string]any{"type": "object", "properties": props}
	if len(requeridos) > 0 {
		e["required"] = requeridos
	}
	return e
}

// Visible dice si la herramienta aparece en la lista del rol: la pantalla
// del panel que muestra esos datos (o «modifica:…» para lo que escribe).
func Visible(h Herramienta, rol sqlc.StaffRole) bool {
	if p, ok := strings.CutPrefix(h.Pantalla, "modifica:"); ok {
		return slices.Contains(roles.QuienModifica(p), rol)
	}
	return roles.PuedeEntrar(h.Pantalla, &rol)
}

// Todas son las de lectura y las propias.
func (s *Servicio) Todas() []Herramienta {
	out := append(append([]Herramienta{}, Lecturas...), propias...)
	if s.fotos != nil {
		out = append(out, herramientasDeFotos...)
	}
	if s.migracion != nil {
		out = append(out, herramientasDeProductos...)
	}
	return out
}

// servidorPara arma (una vez) el servidor del rol.
func (s *Servicio) servidorPara(rol sqlc.StaffRole) *mcp.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	if srv, ok := s.servidores[rol]; ok {
		return srv
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "mjbj-erp", Title: "Maderera Juan B. Justo", Version: "1"},
		&mcp.ServerOptions{Instructions: instrucciones})
	for _, h := range s.Todas() {
		if !Visible(h, rol) {
			continue
		}
		if _, ok := s.ops[h.Operacion]; h.Propia == nil && !ok {
			continue
		}
		h := h
		t := &mcp.Tool{Name: h.Nombre, Title: h.Titulo, Description: h.Descripcion}
		if h.Propia != nil {
			t.InputSchema = h.Esquema
		} else {
			t.InputSchema = esquemaDe(s.ops[h.Operacion], h, rol)
			if fotosEnLectura[h.Nombre] && s.fotos != nil {
				e := t.InputSchema.(map[string]any)
				e["properties"].(map[string]any)["conFoto"] = map[string]any{"type": "boolean",
					"description": "true: devuelve también la foto principal (chica) de cada producto, para verla."}
			}
		}
		no := false
		if h.Escribe {
			d := h.Destructiva
			t.Annotations = &mcp.ToolAnnotations{Title: h.Titulo, DestructiveHint: &d, IdempotentHint: h.Idempotente, OpenWorldHint: &no}
		} else {
			t.Annotations = &mcp.ToolAnnotations{Title: h.Titulo, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &no}
		}
		srv.AddTool(t, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return s.llamar(ctx, h, req), nil
		})
	}
	s.servidores[rol] = srv
	return srv
}

// manejadorMCP es /mcp: el token primero (401 con el puntero a los
// metadatos si falta o no vale), después el transporte.
func (s *Servicio) manejadorMCP() http.Handler {
	h := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		ti := mcpauth.TokenInfoFromContext(r.Context())
		if ti == nil {
			return nil
		}
		a, _ := ti.Extra["acceso"].(*Acceso)
		if a == nil || a.Sesion.RolStaff == nil {
			return nil
		}
		return s.servidorPara(*a.Sesion.RolStaff)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return mcpauth.RequireBearerToken(s.verificador, &mcpauth.RequireBearerTokenOptions{
		ResourceMetadataURL: s.base + "/.well-known/oauth-protected-resource",
		Scopes:              []string{Alcance},
	})(h)
}

func (s *Servicio) verificador(ctx context.Context, token string, r *http.Request) (*mcpauth.TokenInfo, error) {
	a, err := s.verificar(ctx, token)
	if err != nil {
		s.log.Error("conector: verificar el token", "error", err)
		return nil, fmt.Errorf("no se pudo verificar el token: %w", err)
	}
	if a == nil {
		return nil, mcpauth.ErrInvalidToken
	}
	return &mcpauth.TokenInfo{Scopes: []string{Alcance}, Expiration: a.Vence, UserID: a.Sesion.UserID,
		Extra: map[string]any{"acceso": a, "ip": plataforma.IPDelCliente(r)}}, nil
}

// tope es lo más que se le devuelve a Claude de una vez (unos 25.000
// tokens, lo que Claude Code acepta de una herramienta): más que eso llena
// la conversación y no se lee. Con 120.000, el asiento del mes, los cheques
// y el libro IVA de un año de datos salían cortados al medio.
const tope = 80_000

func texto(t string, esError bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: t}}, IsError: esError}
}

// llamar atiende una herramienta: el permiso, el tope de llamadas, la
// llamada y la bitácora.
func (s *Servicio) llamar(ctx context.Context, h Herramienta, req *mcp.CallToolRequest) *mcp.CallToolResult {
	extra := req.GetExtra()
	if extra == nil || extra.TokenInfo == nil {
		return texto("Falta la conexión.", true)
	}
	a, _ := extra.TokenInfo.Extra["acceso"].(*Acceso)
	ip, _ := extra.TokenInfo.Extra["ip"].(string)
	if a == nil {
		return texto("Falta la conexión.", true)
	}
	ses := a.Sesion
	if ses.RolStaff == nil || !Visible(h, *ses.RolStaff) {
		return texto("Tu puesto no ve esto en el panel.", true)
	}
	if v := s.lim.Permitido(ctx, limites.ConectorLlamada, "conexion:"+a.ConexionID); !v.Permitido {
		return texto("Demasiadas consultas seguidas. "+limites.AvisoDeEspera(v), true)
	}
	var args map[string]any
	if len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return texto("Los argumentos tienen que ser un objeto JSON.", true)
		}
	}
	ctx = context.WithValue(ctx, claveIP{}, ip)
	empezo := time.Now()
	var res *mcp.CallToolResult
	if h.Propia != nil {
		res = s.llamarPropia(ctx, h, a, args)
	} else {
		res = s.llamarLectura(ctx, h, ses, args)
		s.fotosDeLaLectura(ctx, h, args, res)
	}
	s.anotarUso(context.WithoutCancel(ctx), a.ConexionID)
	que := "Consultó"
	if h.Escribe {
		que = "Usó"
	}
	desc := que + " «" + h.Titulo + "» desde " + nombreDeApp(a.App) + " (conector)"
	if res.IsError {
		desc += ": no se pudo"
	}
	bitacora.Anotar(context.WithoutCancel(ctx), s.q, s.log, ses, sqlc.AccionAuditoriaExportar, "conector", a.ConexionID, desc,
		map[string]any{"herramienta": h.Nombre, "app": a.App})
	s.log.Info("conector: herramienta", "herramienta", h.Nombre, "usuario", ses.UserID, "conexion", a.ConexionID,
		"error", res.IsError, "ms", time.Since(empezo).Milliseconds())
	return res
}

// valorDeParametro pasa un argumento de Claude al texto de la URL.
func valorDeParametro(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
	case string:
		return x, x != ""
	case bool:
		return strconv.FormatBool(x), true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case json.Number:
		return x.String(), true
	}
	b, _ := json.Marshal(v)
	return string(b), true
}

func (s *Servicio) llamarLectura(ctx context.Context, h Herramienta, ses *auth.Sesion, args map[string]any) *mcp.CallToolResult {
	op := s.ops[h.Operacion]
	ruta := op.ruta
	if roles.EsContador(ses.RolStaff) {
		for _, p := range h.DelDueno {
			if v, hay := valorDeParametro(args[p]); hay && v != "blanco" {
				return texto("El circuito B no lo ve el contador: acá está solo lo blanco.", true)
			}
		}
	}
	consulta := url.Values{}
	for k, v := range h.Fijos {
		consulta.Set(k, v)
	}
	for _, p := range op.parametros {
		if slices.Contains(h.Sin, p.Name) || h.Fijos[p.Name] != "" {
			continue
		}
		v, hay := valorDeParametro(args[p.Name])
		if !hay && h.PorOmision[p.Name] != "" {
			v, hay = h.PorOmision[p.Name], true
		}
		if modo := h.Dias[p.Name]; hay && modo != "" {
			v = instanteDelDia(v, modo)
		}
		switch {
		case p.In == "path" && !hay:
			return texto("Falta «"+p.Name+"».", true)
		case p.In == "path":
			ruta = strings.ReplaceAll(ruta, "{"+p.Name+"}", url.PathEscape(v))
		case p.In == "query" && hay:
			consulta.Set(p.Name, v)
		}
	}
	estado, cab, cuerpo := s.pedirInterno(ctx, ses, http.MethodGet, ruta, consulta, nil, "")
	return respuesta(estado, cab, cuerpo)
}

// instanteDelDia pasa un AAAA-MM-DD al instante que espera la ruta (ver
// Herramienta.Dias). Lo que no es un día va como vino.
func instanteDelDia(v, modo string) string {
	d, err := time.ParseInLocation("2006-01-02", v, argentina)
	if err != nil {
		return v
	}
	switch modo {
	case diaGuardado:
		return v + "T00:00:00Z"
	case hastaIncluidoAR:
		return d.AddDate(0, 0, 1).Add(-time.Millisecond).Format(time.RFC3339Nano)
	case hastaAR:
		return d.AddDate(0, 0, 1).Format(time.RFC3339)
	}
	return d.Format(time.RFC3339)
}

var argentina = func() *time.Location {
	l, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		return time.FixedZone("ART", -3*3600)
	}
	return l
}()

const avisoDeRecorte = "Pedí el resto con un filtro (fechas, estado, búsqueda) o la página siguiente."

// respuesta pasa lo que contestó la API a lo que lee Claude. Lo que pasa
// el tope se recorta sin romper el JSON (recortarJSON) o, en un CSV, por
// renglón entero, y se dice cuánto quedó afuera: medio objeto cortado no
// se puede leer, y Claude daba por completa una lista a la que le faltaba
// la mitad.
func respuesta(estado int, cab http.Header, cuerpo []byte) *mcp.CallToolResult {
	if estado >= 400 {
		return texto(mensajeDeError(estado, cuerpo), true)
	}
	t := string(cuerpo)
	esJSON := strings.HasPrefix(cab.Get("Content-Type"), "application/json")
	if esJSON {
		var b bytes.Buffer
		if json.Compact(&b, cuerpo) == nil {
			t = b.String()
		}
	}
	if len(t) > tope {
		if esJSON {
			if r, ok := recortarJSON([]byte(t), tope); ok {
				t = r
			} else {
				t = recortarTexto(t, tope)
			}
		} else {
			t = recortarRenglones(t, tope)
		}
	}
	if t == "" {
		t = "Listo."
	}
	return texto(t, false)
}

// recortarTexto corta en un carácter entero.
func recortarTexto(t string, n int) string {
	corte := n
	for corte > 0 && (t[corte]&0xC0) == 0x80 {
		corte--
	}
	return t[:corte] + "\n…(recortado: hay más. " + avisoDeRecorte + ")"
}

// recortarRenglones corta un CSV (o un texto) en el último renglón entero.
func recortarRenglones(t string, n int) string {
	todos := strings.Count(t, "\n")
	corte := strings.LastIndexByte(t[:n], '\n')
	if corte <= 0 {
		return recortarTexto(t, n)
	}
	quedan := strings.Count(t[:corte], "\n")
	return t[:corte+1] + fmt.Sprintf("…(recortado: se muestran %d de %d renglones. %s)", quedan, todos, avisoDeRecorte)
}

// recortarJSON achica la lista más grande de la respuesta (esté donde esté:
// la de afuera, la de un objeto o la de adentro de un grupo) hasta que todo
// entra, y dice qué quedó afuera: en «_recortado» si la respuesta es un
// objeto, en una línea al final si es una lista. false si no hay ninguna
// lista que achicar.
func recortarJSON(cuerpo []byte, n int) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(cuerpo))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return "", false
	}
	type recorte struct {
		Lista      string `json:"lista"`
		SeMuestran int    `json:"seMuestran"`
		De         int    `json:"de"`
	}
	recortes := map[string]*recorte{}
	limite := n - 400
	for vuelta := 0; vuelta < 60; vuelta++ {
		b, _ := json.Marshal(v)
		if len(b) <= limite {
			break
		}
		var m candidata
		if l, ok := v.([]any); ok && len(l) > 1 {
			m = candidata{lista: l, tam: len(b), poner: func(x []any) { v = x }}
		}
		buscarLista(v, "", &m)
		// Unos pocos grupos grandes («para reponer»: uno por proveedor) se
		// achican por adentro, en sus renglones, y no tirando grupos
		// enteros.
		for len(m.lista) <= 5 {
			var adentro candidata
			for i, e := range m.lista {
				buscarLista(e, fmt.Sprintf("%s[%d]", m.ruta, i), &adentro)
			}
			if len(adentro.lista) <= 1 || adentro.tam < m.tam/3 {
				break
			}
			m = adentro
		}
		if len(m.lista) <= 1 {
			return "", false
		}
		// Se queda con la parte que entra, y al menos un elemento menos.
		k := int(float64(len(m.lista)) * float64(limite-(len(b)-m.tam)) / float64(m.tam))
		k = max(1, min(k, len(m.lista)-1))
		r := recortes[m.ruta]
		if r == nil {
			r = &recorte{Lista: m.ruta, De: len(m.lista)}
			recortes[m.ruta] = r
		}
		m.poner(m.lista[:k])
		r.SeMuestran = k
	}
	b, _ := json.Marshal(v)
	if len(b) > limite || len(recortes) == 0 {
		return "", false
	}
	lista := make([]recorte, 0, len(recortes))
	for _, r := range recortes {
		lista = append(lista, *r)
	}
	slices.SortFunc(lista, func(a, b recorte) int { return strings.Compare(a.Lista, b.Lista) })
	if obj, ok := v.(map[string]any); ok {
		obj["_recortado"] = map[string]any{"listas": lista, "comoSeguir": avisoDeRecorte}
		b, _ = json.Marshal(obj)
		return string(b), true
	}
	partes := make([]string, len(lista))
	for i, r := range lista {
		partes[i] = fmt.Sprintf("%d de %d", r.SeMuestran, r.De)
		if r.Lista != "" {
			partes[i] = r.Lista + ": " + partes[i]
		}
	}
	return string(b) + "\n…(recortado, se muestran " + strings.Join(partes, "; ") + ". " + avisoDeRecorte + ")", true
}

// candidata es una lista de la respuesta: dónde está, cuánto ocupa en JSON
// y cómo se la reemplaza por una más corta.
type candidata struct {
	ruta  string
	lista []any
	tam   int
	poner func([]any)
}

// buscarLista deja en m la lista de más de un elemento que más ocupa,
// adentro de v (ruta como «filas» o «[0].renglones»).
func buscarLista(v any, ruta string, m *candidata) {
	mirar := func(r string, l []any, poner func([]any)) {
		if len(l) <= 1 {
			return
		}
		b, _ := json.Marshal(l)
		if len(b) > m.tam {
			*m = candidata{ruta: r, lista: l, tam: len(b), poner: poner}
		}
	}
	switch x := v.(type) {
	case map[string]any:
		for k, hijo := range x {
			r := k
			if ruta != "" {
				r = ruta + "." + k
			}
			if l, ok := hijo.([]any); ok {
				mirar(r, l, func(n []any) { x[k] = n })
			}
			buscarLista(hijo, r, m)
		}
	case []any:
		for i, hijo := range x {
			r := fmt.Sprintf("%s[%d]", ruta, i)
			if l, ok := hijo.([]any); ok {
				mirar(r, l, func(n []any) { x[i] = n })
			}
			buscarLista(hijo, r, m)
		}
	}
}

// mensajeDeError es lo que dice el problem+json, en criollo.
func mensajeDeError(estado int, cuerpo []byte) string {
	var p plataforma.Problema
	_ = json.Unmarshal(cuerpo, &p)
	switch {
	case estado == http.StatusForbidden:
		return "Tu puesto no tiene permiso para ver esto en el panel."
	case estado == http.StatusUnauthorized:
		return "La conexión venció. Volvé a conectar."
	case estado == http.StatusBadRequest && strings.HasPrefix(p.Detalle, "parameter \""):
		return errorDeParametros(p.Detalle)
	case len(p.Errores) > 0:
		partes := make([]string, 0, len(p.Errores))
		for k, v := range p.Errores {
			partes = append(partes, k+": "+v)
		}
		slices.Sort(partes)
		return "Revisá los datos: " + strings.Join(partes, "; ")
	case p.Detalle != "":
		return p.Detalle
	case estado == http.StatusNotFound:
		return "No existe."
	case estado == http.StatusBadRequest:
		return "Algún dato no tiene la forma esperada (revisá ids, fechas y valores permitidos)."
	}
	return "No se pudo (" + strconv.Itoa(estado) + ")."
}

// errorDeParametros pasa la validación del contrato («parameter "meses" in
// query has an error: number must be at most 24») a algo que Claude
// corrige en la próxima llamada: qué parámetro y qué tiene de malo.
func errorDeParametros(detalle string) string {
	var partes []string
	for _, d := range strings.Split(detalle, "; parameter ") {
		d = strings.TrimPrefix(d, "parameter ")
		nombre, resto, ok := strings.Cut(d, " has an error: ")
		if !ok {
			partes = append(partes, d)
			continue
		}
		nombre, _, _ = strings.Cut(strings.Trim(nombre, "\""), "\" in ")
		que := resto
		switch {
		case strings.Contains(resto, "value is required but missing"):
			que = "falta"
		case strings.Contains(resto, "doesn't match the format \"date-time\""):
			que = "tiene que ser fecha y hora ISO, por ejemplo 2026-12-01T00:00:00-03:00"
		case strings.Contains(resto, "doesn't match the format \"date\""):
			que = "tiene que ser una fecha AAAA-MM-DD"
		case strings.Contains(resto, "an invalid integer"):
			que = "tiene que ser un número entero"
		case strings.Contains(resto, "an invalid number"):
			que = "tiene que ser un número"
		case strings.HasPrefix(resto, "number must be at most "):
			que = "tiene que ser como mucho " + strings.TrimPrefix(resto, "number must be at most ")
		case strings.HasPrefix(resto, "number must be at least "):
			que = "tiene que ser al menos " + strings.TrimPrefix(resto, "number must be at least ")
		case strings.Contains(resto, "is not one of the allowed values"):
			que = "no es uno de los valores permitidos (están en el esquema de la herramienta)"
		case strings.HasPrefix(resto, "maximum string length is "):
			que = "es muy largo (hasta " + strings.TrimPrefix(resto, "maximum string length is ") + " caracteres)"
		}
		partes = append(partes, "«"+nombre+"» "+que)
	}
	return "Revisá los parámetros: " + strings.Join(partes, "; ") + "."
}

// errorParaClaude es un error que se le muestra a Claude tal cual.
type errorParaClaude string

func (e errorParaClaude) Error() string { return string(e) }

func (s *Servicio) llamarPropia(ctx context.Context, h Herramienta, a *Acceso, args map[string]any) *mcp.CallToolResult {
	v, err := h.Propia(ctx, s, a, args)
	if err != nil {
		var e errorParaClaude
		var p *plataforma.Problema
		switch {
		case errors.As(err, &e):
			return texto(string(e), true)
		case errors.As(err, &p):
			b, _ := json.Marshal(p)
			return texto(mensajeDeError(p.Estado, b), true)
		}
		s.log.Error("conector: herramienta propia", "herramienta", h.Nombre, "error", err)
		return texto("No se pudo. Probá de nuevo en un momento.", true)
	}
	if ci, ok := v.(conImagenes); ok {
		return resultadoConImagenes(ci)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return texto("No se pudo armar la respuesta.", true)
	}
	return respuesta(http.StatusOK, http.Header{"Content-Type": {"application/json"}}, b)
}

// estado del servidor por rol.
type porRol struct {
	mu         sync.Mutex
	servidores map[sqlc.StaffRole]*mcp.Server
	ops        map[string]operacion
}
