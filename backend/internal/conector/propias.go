package conector

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/reportes"
	"mjbj/internal/revalidar"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// manejadorPropio es una herramienta que no es una ruta GET del panel.
type manejadorPropio func(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error)

func textoDe(args map[string]any, k string) string {
	v, _ := valorDeParametro(args[k])
	return strings.TrimSpace(v)
}

func objeto(props map[string]any, requeridos ...string) map[string]any {
	e := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(requeridos) > 0 {
		e["required"] = requeridos
	}
	return e
}

func cadena(desc string, enum ...string) map[string]any {
	e := map[string]any{"type": "string", "description": desc}
	if len(enum) > 0 {
		e["enum"] = enum
	}
	return e
}

// propias son las series para gráficos y lo que escribe.
var propias = []Herramienta{
	{Nombre: "serie_de_ventas", Titulo: "Serie de ventas por día, semana o mes", Pantalla: "/admin/reportes", Propia: serieDeVentas,
		Descripcion: "Lo vendido tramo a tramo (dia, semana o mes; los tramos sin ventas en cero), con la cantidad de operaciones. Para un gráfico de líneas o de barras. Se puede filtrar por sucursal (id) y por rubro del cliente. " + periodos,
		Esquema: objeto(map[string]any{
			"periodo":  cadena(periodos, "hoy", "semana", "mes", "mes-pasado", "trimestre", "anio", "anio-pasado", "todo"),
			"paso":     cadena("De a cuánto: dia (si no se dice), semana o mes.", reportes.Pasos...),
			"sucursal": cadena("El id de una sucursal (todas si no se dice)."),
			"rubro":    cadena("El rubro del cliente (todos si no se dice)."),
		})},
	{Nombre: "stock_valorizado", Titulo: "Stock valorizado", Pantalla: "/admin/reportes", Propia: stockValorizado,
		Descripcion: "El stock de hoy al costo de reposición sin IVA, por sucursal o por categoría: unidades, medidas y valor. Lo que no tiene costo cargado no suma y se cuenta en sinCosto.",
		Esquema:     objeto(map[string]any{"por": cadena("sucursal (si no se dice) o categoria.", "sucursal", "categoria")})},

	{Nombre: "precios_vista_previa", Titulo: "Cargar una lista de precios: vista previa", Pantalla: "modifica:/admin/precios",
		Escribe: true, Idempotente: true, Propia: preciosVistaPrevia,
		Descripcion: "Primer paso para cambiar precios de venta (lista general y profesional) por código de producto (SKU), como «Importar planilla» de Precios. No cambia nada: devuelve qué cambiaría (precio antes y después, % de variación), los códigos que no existen y los problemas, con un vistaPreviaId. Mostrale el resultado a la persona y, solo si confirma, llamá precios_confirmar. Mandá filas o un CSV con columnas sku, precio lista y/o precio profesional.",
		Esquema: objeto(map[string]any{
			"filas": map[string]any{"type": "array", "maxItems": 5000, "description": "Una por producto.", "items": objeto(map[string]any{
				"codigo":             cadena("El SKU de la medida."),
				"precio_lista":       map[string]any{"type": "number", "exclusiveMinimum": 0, "description": "Precio de lista nuevo, final con IVA."},
				"precio_profesional": map[string]any{"type": "number", "exclusiveMinimum": 0, "description": "Precio profesional nuevo, final con IVA."},
			}, "codigo")},
			"csv": cadena("La planilla como texto CSV, con encabezados (sku; precio lista; precio profesional). En vez de filas."),
		})},
	{Nombre: "precios_confirmar", Titulo: "Cargar una lista de precios: confirmar", Pantalla: "modifica:/admin/precios",
		Escribe: true, Destructiva: true, Propia: preciosConfirmar,
		Descripcion: "Aplica los cambios de precio de una vista previa (precios_vista_previa), solo después de que la persona dijo que sí. Si alguien tocó un precio a mano desde la vista previa, esa fila no se aplica. Queda en la bitácora y se puede deshacer desde el historial de precios del panel.",
		Esquema:     objeto(map[string]any{"vistaPreviaId": cadena("El id que devolvió la vista previa.")}, "vistaPreviaId")},

	{Nombre: "lista_de_proveedor_vista_previa", Titulo: "Cargar la lista de un proveedor: vista previa", Pantalla: "modifica:/admin/proveedores",
		Escribe: true, Idempotente: true, Propia: proveedorVistaPrevia,
		Descripcion: "Primer paso para cargar la lista de precios de un proveedor, como Proveedores → Lista de precios: lee los costos, los aparea con nuestras medidas por el código del proveedor y calcula el precio de venta sugerido con el margen. No cambia nada: devuelve costo antes y después, precio de venta antes y después con su %, lo que no se pudo aparear y un vistaPreviaId. Si no se dicen las columnas, usa el perfil guardado del proveedor (perfil_de_lista_del_proveedor). Mostrale el resultado y, solo si confirma, llamá lista_de_proveedor_confirmar.",
		Esquema: objeto(map[string]any{
			"proveedor":          cadena("El id del proveedor (lo devuelve «proveedores»)."),
			"csv":                cadena("La lista como texto CSV, con la fila de encabezados."),
			"pegado":             cadena("O el texto copiado de un PDF: un renglón por producto con código, descripción y precio."),
			"columnaCodigo":      cadena("El encabezado de la columna con el código del proveedor."),
			"columnaPrecio":      cadena("El encabezado de la columna con el precio."),
			"columnaDescripcion": cadena("El encabezado de la columna con la descripción (opcional)."),
			"precioEsNeto":       map[string]any{"type": "boolean", "description": "true si los precios vienen sin IVA."},
			"margenPorcentaje":   map[string]any{"type": "number", "minimum": 0, "maximum": 500, "description": "El margen sobre el costo para el precio de venta sugerido."},
			"moneda":             cadena("ARS (si no se dice) o USD.", "ARS", "USD"),
			"cotizacion":         map[string]any{"type": "number", "exclusiveMinimum": 0, "description": "A cuánto está el dólar, si la lista viene en USD."},
		}, "proveedor")},
	{Nombre: "lista_de_proveedor_confirmar", Titulo: "Cargar la lista de un proveedor: confirmar", Pantalla: "modifica:/admin/proveedores",
		Escribe: true, Destructiva: true, Propia: proveedorConfirmar,
		Descripcion: "Aplica una vista previa de la lista de un proveedor, solo después de que la persona dijo que sí: guarda los costos y cambia la lista general con el precio sugerido. Como en el panel, lo que baja el precio de venta no se aplica salvo incluirBajas=true (pedíselo a la persona a propósito). Se puede deshacer desde el panel.",
		Esquema: objeto(map[string]any{
			"vistaPreviaId": cadena("El id que devolvió la vista previa."),
			"incluirBajas":  map[string]any{"type": "boolean", "description": "Aplicar también lo que baja el precio de venta."},
		}, "vistaPreviaId")},
	{Nombre: "guardar_proveedor", Titulo: "Dar de alta o corregir un proveedor", Pantalla: "modifica:/admin/proveedores",
		Escribe: true, Destructiva: true, Idempotente: true, Propia: guardarProveedor,
		Descripcion: "Da de alta un proveedor (sin id) o corrige su ficha (con id: solo cambia los campos que mandes). Los datos de la ficha: nombre, razón social, CUIT, condición de IVA, contacto, teléfono, correo, dirección, rubro, CBU, alias, días de pago y notas. No registra pagos ni facturas.",
		Esquema: objeto(map[string]any{
			"id":                 cadena("El id del proveedor a corregir; sin id es un alta."),
			"nombre":             cadena("El nombre con que se lo conoce."),
			"razonSocial":        cadena(""),
			"cuit":               cadena(""),
			"condicionIva":       cadena("", "responsable_inscripto", "monotributista", "exento", "consumidor_final", "no_categorizado"),
			"contacto":           cadena("La persona de contacto."),
			"telefono":           cadena(""),
			"email":              cadena(""),
			"direccion":          cadena(""),
			"rubro":              cadena(""),
			"cbu":                cadena(""),
			"aliasCbu":           cadena(""),
			"diasPago":           map[string]any{"type": "integer", "minimum": 0, "maximum": 365},
			"notas":              cadena(""),
			"condicionGanancias": cadena("", "inscripto", "no_inscripto", "exento"),
		})},
}

// --- las series ---

func exigir(ctx context.Context, a *Acceso, pantalla string) (*auth.Sesion, context.Context, error) {
	ctx = auth.ConSesion(ctx, a.Sesion)
	ses, err := auth.Exigir(ctx, roles.QuienEntra(pantalla)...)
	return ses, ctx, err
}

func serieDeVentas(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, ctx, err := exigir(ctx, a, "/admin/reportes")
	if err != nil {
		return nil, err
	}
	p := s.reportes.PeriodoDe(textoDe(args, "periodo"))
	paso := textoDe(args, "paso")
	f := reportes.Filtros{Rubro: textoDe(args, "rubro"), Sucursal: textoDe(args, "sucursal"), SoloFacturadas: roles.EsContador(ses.RolStaff)}
	puntos, err := s.reportes.SerieDeVentas(ctx, p, f, paso)
	if err != nil {
		return nil, err
	}
	if paso == "" {
		paso = "dia"
	}
	return map[string]any{"periodo": p.Etiqueta, "paso": paso, "columnas": []string{"desde", "total", "operaciones"},
		"moneda": "ARS, con IVA", "soloFacturadas": f.SoloFacturadas, "puntos": puntos}, nil
}

func stockValorizado(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	_, ctx, err := exigir(ctx, a, "/admin/reportes")
	if err != nil {
		return nil, err
	}
	por := textoDe(args, "por")
	if por != "categoria" {
		por = "sucursal"
	}
	filas, err := s.reportes.StockValorizado(ctx, por)
	if err != nil {
		return nil, err
	}
	total := 0.0
	for _, f := range filas {
		total = float64(total + f.Valor)
	}
	return map[string]any{"por": por, "moneda": "ARS, al costo sin IVA", "total": jsmath.Redondear2(total),
		"columnas": []string{"etiqueta", "medidas", "unidades", "valor", "sinCosto"}, "filas": filas}, nil
}

// --- la vista previa guardada ---

func (s *Servicio) guardarVista(ctx context.Context, a *Acceso, tipo string, datos any) (string, time.Time, error) {
	vence := s.ahora().Add(VenceVista)
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO conector_vistas_previas (conexion_id, user_id, tipo, datos, vence_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id::text`, a.ConexionID, a.Sesion.UserID, tipo, datos, vence).Scan(&id)
	return id, vence, err
}

// tomarVista la marca usada (una sola vez) y devuelve lo guardado. Si lo
// que sigue falla, devolverVista la deja usar de nuevo.
func (s *Servicio) tomarVista(ctx context.Context, a *Acceso, tipo, id string, destino any) error {
	if !plataforma.UUIDValido(id) {
		return errorParaClaude("Ese vistaPreviaId no es válido.")
	}
	var datos []byte
	err := s.pool.QueryRow(ctx, `UPDATE conector_vistas_previas SET confirmada_at = now()
		WHERE id = $1 AND user_id = $2 AND conexion_id = $3 AND tipo = $4 AND confirmada_at IS NULL AND vence_at > now()
		RETURNING datos`, id, a.Sesion.UserID, a.ConexionID, tipo).Scan(&datos)
	if errors.Is(err, pgx.ErrNoRows) {
		return errorParaClaude("Esa vista previa venció (duran 30 minutos), ya se aplicó o es de otra conexión. Hacé una nueva.")
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(datos, destino)
}

func (s *Servicio) devolverVista(ctx context.Context, id string) {
	_, _ = s.pool.Exec(context.WithoutCancel(ctx), `UPDATE conector_vistas_previas SET confirmada_at = NULL WHERE id = $1`, id)
}

func multiparte(campos map[string]string, archivo string, nombre string) (*bytes.Buffer, string) {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for k, v := range campos {
		if v != "" {
			_ = m.WriteField(k, v)
		}
	}
	if archivo != "" {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="archivo"; filename="`+nombre+`"`)
		h.Set("Content-Type", "text/csv")
		w, _ := m.CreatePart(h)
		_, _ = w.Write([]byte(archivo))
	}
	_ = m.Close()
	return &b, m.FormDataContentType()
}

func numero(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", "."), 64)
		return f, err == nil
	}
	return 0, false
}

// variacion es el porcentaje de cambio, con un decimal.
func variacion(antes, despues float64) *float64 {
	if antes == 0 {
		return nil
	}
	v := math.Round(float64(float64(despues-antes)/antes)*1000) / 10
	return &v
}

// --- precios ---

type filaPrevia struct {
	Linea             int     `json:"linea"`
	SKU               string  `json:"sku"`
	Producto          *string `json:"producto"`
	Medida            *string `json:"medida"`
	GeneralActual     *string `json:"generalActual"`
	GeneralNuevo      *string `json:"generalNuevo"`
	ProfesionalActual *string `json:"profesionalActual"`
	ProfesionalNuevo  *string `json:"profesionalNuevo"`
	Estado            string  `json:"estado"`
	Detalle           *string `json:"detalle"`
}

type cambioDePrecio struct {
	Sku               string  `json:"sku"`
	GeneralNuevo      *string `json:"generalNuevo,omitempty"`
	ProfesionalNuevo  *string `json:"profesionalNuevo,omitempty"`
	GeneralActual     *string `json:"generalActual,omitempty"`
	ProfesionalActual *string `json:"profesionalActual,omitempty"`
}

func csvDeFilas(args map[string]any) (string, error) {
	if c := textoDe(args, "csv"); c != "" {
		if len(c) > 5<<20 {
			return "", errorParaClaude("El CSV supera los 5 MB.")
		}
		return c, nil
	}
	filas, _ := args["filas"].([]any)
	if len(filas) == 0 {
		return "", errorParaClaude("Mandá filas o un csv.")
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"sku", "precio lista", "precio profesional"})
	for _, f := range filas {
		m, _ := f.(map[string]any)
		if m == nil {
			return "", errorParaClaude("Cada fila tiene que ser un objeto con codigo y precios.")
		}
		precio := func(k string) string {
			if n, ok := numero(m[k]); ok {
				return strconv.FormatFloat(n, 'f', -1, 64)
			}
			return ""
		}
		codigo, _ := valorDeParametro(m["codigo"])
		_ = w.Write([]string{strings.TrimSpace(codigo), precio("precio_lista"), precio("precio_profesional")})
	}
	w.Flush()
	return b.String(), nil
}

func preciosVistaPrevia(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	if _, _, err := exigir(ctx, a, "/admin/precios"); err != nil {
		return nil, err
	}
	planilla, err := csvDeFilas(args)
	if err != nil {
		return nil, err
	}
	cuerpo, tipo := multiparte(nil, planilla, "lista.csv")
	estado, _, r := s.pedirInterno(ctx, a.Sesion, http.MethodPost, "/api/v1/admin/precios/importar/previa", nil, cuerpo, tipo)
	if estado >= 400 {
		return nil, errorParaClaude(mensajeDeError(estado, r))
	}
	var v struct {
		Filas     []filaPrevia `json:"filas"`
		Cambian   int          `json:"cambian"`
		Iguales   int          `json:"iguales"`
		Problemas int          `json:"problemas"`
		Error     *string      `json:"error"`
	}
	if err := json.Unmarshal(r, &v); err != nil {
		return nil, err
	}
	if v.Error != nil {
		return nil, errorParaClaude(*v.Error)
	}
	type precio struct {
		Antes     *float64 `json:"antes"`
		Despues   float64  `json:"despues"`
		Variacion *float64 `json:"variacionPorcentaje"`
	}
	type cambio struct {
		Codigo      string  `json:"codigo"`
		Producto    *string `json:"producto"`
		Medida      *string `json:"medida"`
		Lista       *precio `json:"lista,omitempty"`
		Profesional *precio `json:"profesional,omitempty"`
	}
	mover := func(antes, despues *string) *precio {
		if despues == nil {
			return nil
		}
		d, _ := numero(*despues)
		p := &precio{Despues: d}
		if antes != nil {
			x, _ := numero(*antes)
			p.Antes = &x
			p.Variacion = variacion(x, d)
		}
		return p
	}
	var cambios []cambio
	var guardar []cambioDePrecio
	var noEncontrados []string
	var problemas []map[string]any
	for _, f := range v.Filas {
		switch f.Estado {
		case "cambia":
			cambios = append(cambios, cambio{Codigo: f.SKU, Producto: f.Producto, Medida: f.Medida,
				Lista: mover(f.GeneralActual, f.GeneralNuevo), Profesional: mover(f.ProfesionalActual, f.ProfesionalNuevo)})
			guardar = append(guardar, cambioDePrecio{Sku: f.SKU, GeneralNuevo: f.GeneralNuevo, ProfesionalNuevo: f.ProfesionalNuevo,
				GeneralActual: f.GeneralActual, ProfesionalActual: f.ProfesionalActual})
		case "sin-sku":
			noEncontrados = append(noEncontrados, f.SKU)
		case "error":
			problemas = append(problemas, map[string]any{"linea": f.Linea, "codigo": f.SKU, "detalle": f.Detalle})
		}
	}
	out := map[string]any{
		"resumen":       map[string]int{"cambian": len(cambios), "iguales": v.Iguales, "noEncontrados": len(noEncontrados), "problemas": len(problemas)},
		"cambios":       cambios,
		"noEncontrados": noEncontrados,
		"problemas":     problemas,
		"moneda":        "ARS, precio final con IVA",
	}
	if len(guardar) == 0 {
		out["siguientePaso"] = "No hay ningún precio para cambiar: no hace falta confirmar."
		return out, nil
	}
	id, vence, err := s.guardarVista(ctx, a, "precios", map[string]any{"cambios": guardar})
	if err != nil {
		return nil, err
	}
	out["vistaPreviaId"] = id
	out["vence"] = vence.In(reportes.Argentina).Format("15:04")
	out["siguientePaso"] = "Mostrale estos cambios a la persona. Solo si dice que sí, llamá precios_confirmar con este vistaPreviaId."
	return out, nil
}

func preciosConfirmar(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, _, err := exigir(ctx, a, "/admin/precios")
	if err != nil {
		return nil, err
	}
	id := textoDe(args, "vistaPreviaId")
	var datos struct {
		Cambios []cambioDePrecio `json:"cambios"`
	}
	if err := s.tomarVista(ctx, a, "precios", id, &datos); err != nil {
		return nil, err
	}
	cuerpo, _ := json.Marshal(datos)
	estado, _, r := s.pedirInterno(ctx, ses, http.MethodPost, "/api/v1/admin/precios/importar", nil, bytes.NewReader(cuerpo), "application/json")
	if estado >= 400 {
		s.devolverVista(ctx, id)
		return nil, errorParaClaude(mensajeDeError(estado, r))
	}
	var m struct {
		Ok string `json:"ok"`
	}
	_ = json.Unmarshal(r, &m)
	s.despuesDeCambiarPrecios(ctx, ses, a, "Aplicó desde "+nombreDeApp(a.App)+" una lista de precios ("+strconv.Itoa(len(datos.Cambios))+" filas)", id)
	return map[string]any{"resultado": m.Ok}, nil
}

// despuesDeCambiarPrecios anota en la bitácora que vino del conector y le
// avisa a Next que vuelva a armar el catálogo (lo que hace la acción del
// panel con updateTag y revalidatePath).
func (s *Servicio) despuesDeCambiarPrecios(ctx context.Context, ses *auth.Sesion, a *Acceso, descripcion, vista string) {
	ctx = context.WithoutCancel(ctx)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaImportar, "conector", a.ConexionID, descripcion,
		map[string]any{"vistaPrevia": vista, "app": a.App})
	if err := revalidar.Encolar(ctx, s.q, revalidar.Aviso{Etiquetas: []string{"catalogo"}, Rutas: []string{"/admin/precios", "/admin/proveedores"}}); err != nil {
		s.log.Error("conector: avisar a Next", "error", err)
	}
}

// --- la lista de un proveedor ---

type filaDeProveedor struct {
	Codigo         string   `json:"codigo"`
	Descripcion    string   `json:"descripcion"`
	Costo          float64  `json:"costo"`
	PrecioSugerido float64  `json:"precioSugerido"`
	VariantID      *string  `json:"variantId"`
	Nuestro        *string  `json:"nuestro"`
	PrecioActual   *float64 `json:"precioActual"`
	CostoNeto      float64  `json:"costoNeto"`
	CostoAnterior  *float64 `json:"costoAnterior"`
	Cambio         string   `json:"cambio"`
}

type vistaDeProveedor struct {
	Campos map[string]string `json:"campos"`
	Filas  []filaDeProveedor `json:"filas"`
}

// columnasDeLaPlanilla son los encabezados de la primera línea del CSV
// (separado por punto y coma, coma o tabulador).
func columnasDeLaPlanilla(archivo string) []string {
	primera, _, _ := strings.Cut(strings.TrimPrefix(archivo, "\ufeff"), "\n")
	primera = strings.TrimRight(primera, "\r")
	sep := ","
	for _, c := range []string{";", "\t"} {
		if strings.Count(primera, c) > strings.Count(primera, sep) {
			sep = c
		}
	}
	var out []string
	for _, c := range strings.Split(primera, sep) {
		if c = strings.Trim(strings.TrimSpace(c), `"`); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// columnaParecida es la primera columna cuyo nombre, sin tildes ni
// mayúsculas, es uno de los dados. Vacío si ninguna.
func columnaParecida(columnas []string, nombres ...string) string {
	llano := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u")
	for _, n := range nombres {
		for _, c := range columnas {
			if llano.Replace(strings.ToLower(strings.TrimSpace(c))) == n {
				return c
			}
		}
	}
	return ""
}

func centavos(v float64) float64 { return math.Round(float64(v * 100)) }

// sinCambios es la de importador.tsx: igual o sin sugerido, y el costo al
// centavo igual al de antes.
func sinCambios(f filaDeProveedor) bool {
	return (f.Cambio == "igual" || f.Cambio == "sin_sugerido") && f.CostoAnterior != nil && centavos(*f.CostoAnterior) == centavos(f.CostoNeto)
}

func proveedorVistaPrevia(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, _, err := exigir(ctx, a, "/admin/proveedores")
	if err != nil {
		return nil, err
	}
	proveedor := textoDe(args, "proveedor")
	if !plataforma.UUIDValido(proveedor) {
		return nil, errorParaClaude("Falta el id del proveedor (lo devuelve «proveedores»).")
	}
	archivo, pegado := textoDe(args, "csv"), textoDe(args, "pegado")
	if archivo == "" && pegado == "" {
		return nil, errorParaClaude("Mandá la lista en csv o el texto pegado.")
	}
	if len(archivo) > 5<<20 || len(pegado) > 5<<20 {
		return nil, errorParaClaude("La lista supera los 5 MB.")
	}
	campos := map[string]string{"supplierId": proveedor}
	// Lo que no se dice sale del perfil guardado del proveedor, como en la
	// pantalla.
	estado, _, r := s.pedirInterno(ctx, ses, http.MethodGet, "/api/v1/admin/proveedores/"+proveedor+"/perfil-lista", nil, nil, "")
	if estado >= 400 {
		return nil, errorParaClaude(mensajeDeError(estado, r))
	}
	var perfil *struct {
		ColumnaCodigo      string  `json:"columnaCodigo"`
		ColumnaPrecio      string  `json:"columnaPrecio"`
		ColumnaDescripcion *string `json:"columnaDescripcion"`
		PrecioEsNeto       bool    `json:"precioEsNeto"`
		MargenPorcentaje   string  `json:"margenPorcentaje"`
		Moneda             string  `json:"moneda"`
	}
	_ = json.Unmarshal(r, &perfil)
	neto := true
	if perfil != nil {
		campos["columnaCodigo"], campos["columnaPrecio"] = perfil.ColumnaCodigo, perfil.ColumnaPrecio
		if perfil.ColumnaDescripcion != nil {
			campos["columnaDescripcion"] = *perfil.ColumnaDescripcion
		}
		campos["margenPorcentaje"], campos["moneda"] = perfil.MargenPorcentaje, perfil.Moneda
		neto = perfil.PrecioEsNeto
	}
	for _, k := range []string{"columnaCodigo", "columnaPrecio", "columnaDescripcion", "moneda"} {
		if v := textoDe(args, k); v != "" {
			campos[k] = v
		}
	}
	for _, k := range []string{"margenPorcentaje", "cotizacion"} {
		if n, ok := numero(args[k]); ok {
			campos[k] = strconv.FormatFloat(n, 'f', -1, 64)
		}
	}
	if b, ok := args["precioEsNeto"].(bool); ok {
		neto = b
	}
	if neto {
		campos["precioEsNeto"] = "on"
	}
	// Un proveedor sin perfil y una planilla sin decir las columnas: las
	// de nombre obvio se toman solas («código», «precio»); si no, se le
	// pregunta a la persona con las columnas a la vista. La vista previa
	// del panel contestaba «Invalid input: expected string, received null».
	if archivo != "" && pegado == "" && (campos["columnaCodigo"] == "" || campos["columnaPrecio"] == "") {
		columnas := columnasDeLaPlanilla(archivo)
		if campos["columnaCodigo"] == "" {
			campos["columnaCodigo"] = columnaParecida(columnas, "codigo", "cod", "cod.", "articulo", "art", "art.", "sku", "referencia", "ref")
		}
		if campos["columnaPrecio"] == "" {
			campos["columnaPrecio"] = columnaParecida(columnas, "precio", "costo", "importe", "precio lista", "precio neto", "lista", "valor")
		}
		if campos["columnaCodigo"] == "" || campos["columnaPrecio"] == "" {
			return nil, errorParaClaude("No sé qué columna es el código del proveedor y cuál el precio. Columnas de la planilla: " +
				strings.Join(columnas, ", ") + ". Preguntale a la persona y mandá columnaCodigo y columnaPrecio.")
		}
	}
	campos["origen"] = "archivo"
	if pegado != "" && archivo == "" {
		campos["origen"], campos["pegado"] = "pegado", pegado
	}
	// «origen» es del aplicar (el formulario del panel): el contrato de la
	// vista previa no lo tiene y la rechazaba con «part origen: undefined»
	// (prueba del 30/12); ahí lo pegado se reconoce por el campo «pegado».
	previa := map[string]string{}
	for k, v := range campos {
		if k != "origen" {
			previa[k] = v
		}
	}
	cuerpo, tipo := multiparte(previa, archivo, "lista.csv")
	estado, _, r = s.pedirInterno(ctx, ses, http.MethodPost, "/api/v1/admin/compras/lista-proveedor/vista-previa", nil, cuerpo, tipo)
	if estado >= 400 {
		return nil, errorParaClaude(mensajeDeError(estado, r))
	}
	var v struct {
		Filas      []filaDeProveedor `json:"filas"`
		Problemas  []map[string]any  `json:"problemas"`
		Apareadas  int               `json:"apareadas"`
		SinAparear int               `json:"sinAparear"`
		Columnas   []string          `json:"columnas"`
		Error      *string           `json:"error"`
		Cotizacion *float64          `json:"cotizacion"`
	}
	if err := json.Unmarshal(r, &v); err != nil {
		return nil, err
	}
	if v.Error != nil && *v.Error != "" {
		msg := *v.Error
		if len(v.Columnas) > 0 {
			msg += " Columnas del archivo: " + strings.Join(v.Columnas, ", ") + ". Decime cuál es el código (columnaCodigo) y cuál el precio (columnaPrecio)."
		}
		return nil, errorParaClaude(msg)
	}
	type cambio struct {
		Codigo      string   `json:"codigo"`
		Descripcion string   `json:"descripcion"`
		Nuestro     *string  `json:"nuestro"`
		CostoAntes  *float64 `json:"costoAntes"`
		Costo       float64  `json:"costoSinIva"`
		CostoVar    *float64 `json:"costoVariacionPorcentaje"`
		PrecioAntes *float64 `json:"precioVentaAntes"`
		PrecioNuevo float64  `json:"precioVentaSugerido"`
		PrecioVar   *float64 `json:"precioVariacionPorcentaje"`
		Cambio      string   `json:"cambio"`
		SeAplica    bool     `json:"seAplica"`
	}
	var cambios []cambio
	var guardar []filaDeProveedor
	var sinAparear []string
	cuantas := map[string]int{}
	for _, f := range v.Filas {
		if f.VariantID == nil {
			if len(sinAparear) < 60 {
				sinAparear = append(sinAparear, f.Codigo+" "+f.Descripcion)
			}
			continue
		}
		if sinCambios(f) {
			cuantas["sinCambios"]++
			continue
		}
		c := cambio{Codigo: f.Codigo, Descripcion: f.Descripcion, Nuestro: f.Nuestro, CostoAntes: f.CostoAnterior, Costo: f.CostoNeto,
			PrecioAntes: f.PrecioActual, PrecioNuevo: f.PrecioSugerido, Cambio: f.Cambio, SeAplica: f.Cambio != "baja"}
		if f.CostoAnterior != nil {
			c.CostoVar = variacion(*f.CostoAnterior, f.CostoNeto)
		}
		if f.PrecioActual != nil {
			c.PrecioVar = variacion(*f.PrecioActual, f.PrecioSugerido)
		}
		cuantas[f.Cambio]++
		cambios = append(cambios, c)
		guardar = append(guardar, f)
	}
	out := map[string]any{
		"resumen": map[string]any{"apareadas": v.Apareadas, "sinAparear": v.SinAparear, "suben": cuantas["sube"], "bajan": cuantas["baja"],
			"nuevos": cuantas["nuevo"], "sinCambios": cuantas["sinCambios"], "problemas": len(v.Problemas)},
		"cambios":    cambios,
		"sinAparear": sinAparear,
		"problemas":  v.Problemas,
		"moneda":     "ARS; el costo sin IVA, el precio de venta final con IVA",
		"perfil": map[string]any{"columnaCodigo": campos["columnaCodigo"], "columnaPrecio": campos["columnaPrecio"],
			"precioEsNeto": neto, "margenPorcentaje": campos["margenPorcentaje"], "moneda": campos["moneda"]},
	}
	if v.Cotizacion != nil {
		out["cotizacion"] = *v.Cotizacion
	}
	if len(guardar) == 0 {
		out["siguientePaso"] = "No hay nada apareado que cambie: no hace falta confirmar. Lo sin aparear se aparea en el panel (Proveedores → Lista de precios)."
		return out, nil
	}
	delete(campos, "pegado")
	id, vence, err := s.guardarVista(ctx, a, "proveedor", vistaDeProveedor{Campos: campos, Filas: guardar})
	if err != nil {
		return nil, err
	}
	out["vistaPreviaId"] = id
	out["vence"] = vence.In(reportes.Argentina).Format("15:04")
	out["siguientePaso"] = "Mostrale estos cambios a la persona (los que bajan el precio no se aplican salvo que lo pida). Solo si dice que sí, llamá lista_de_proveedor_confirmar con este vistaPreviaId."
	return out, nil
}

func proveedorConfirmar(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, _, err := exigir(ctx, a, "/admin/proveedores")
	if err != nil {
		return nil, err
	}
	id := textoDe(args, "vistaPreviaId")
	var v vistaDeProveedor
	if err := s.tomarVista(ctx, a, "proveedor", id, &v); err != nil {
		return nil, err
	}
	bajas, _ := args["incluirBajas"].(bool)
	type fila struct {
		Codigo         string   `json:"codigo"`
		VariantID      string   `json:"variantId"`
		Costo          float64  `json:"costo"`
		PrecioSugerido float64  `json:"precioSugerido"`
		CostoNeto      *float64 `json:"costoNeto,omitempty"`
	}
	var filas []fila
	for _, f := range v.Filas {
		if f.VariantID == nil || (f.Cambio == "baja" && !bajas) {
			continue
		}
		x := fila{Codigo: f.Codigo, VariantID: *f.VariantID, Costo: f.Costo, PrecioSugerido: f.PrecioSugerido}
		if f.CostoNeto > 0 {
			n := f.CostoNeto
			x.CostoNeto = &n
		}
		filas = append(filas, x)
	}
	if len(filas) == 0 {
		s.devolverVista(ctx, id)
		return nil, errorParaClaude("Lo único que cambiaba baja el precio de venta. Si la persona lo quiere igual, confirmá con incluirBajas=true.")
	}
	crudo, _ := json.Marshal(filas)
	campos := v.Campos
	campos["filas"] = string(crudo)
	cuerpo, _ := json.Marshal(campos)
	estado, _, r := s.pedirInterno(ctx, ses, http.MethodPost, "/api/v1/admin/compras/lista-proveedor/aplicar", nil, bytes.NewReader(cuerpo), "application/json")
	if estado >= 400 {
		s.devolverVista(ctx, id)
		return nil, errorParaClaude(mensajeDeError(estado, r))
	}
	var m struct {
		Ok string `json:"ok"`
	}
	_ = json.Unmarshal(r, &m)
	s.despuesDeCambiarPrecios(ctx, ses, a, "Aplicó desde "+nombreDeApp(a.App)+" la lista de un proveedor ("+strconv.Itoa(len(filas))+" filas)", id)
	return map[string]any{"resultado": m.Ok}, nil
}

// --- la ficha del proveedor ---

var camposDeLaFicha = []string{"nombre", "razonSocial", "cuit", "condicionIva", "contacto", "telefono", "email", "direccion", "rubro",
	"cbu", "aliasCbu", "diasPago", "notas", "condicionGanancias", "exentoGananciasHasta"}

func guardarProveedor(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, _, err := exigir(ctx, a, "/admin/proveedores")
	if err != nil {
		return nil, err
	}
	ficha := map[string]any{}
	id := textoDe(args, "id")
	if id != "" {
		if !plataforma.UUIDValido(id) {
			return nil, errorParaClaude("Ese id de proveedor no es válido.")
		}
		// Corregir cambia solo lo que se dice: lo demás sale de la ficha de
		// hoy (el panel manda el formulario entero).
		estado, _, r := s.pedirInterno(ctx, ses, http.MethodGet, "/api/v1/admin/proveedores/"+id, nil, nil, "")
		if estado >= 400 {
			return nil, errorParaClaude(mensajeDeError(estado, r))
		}
		var actual map[string]any
		if err := json.Unmarshal(r, &actual); err != nil {
			return nil, err
		}
		for _, k := range camposDeLaFicha {
			if v, ok := actual[k]; ok && v != nil {
				ficha[k] = v
			}
		}
		ficha["id"] = id
	}
	cambiados := []string{}
	for _, k := range camposDeLaFicha {
		if v, ok := args[k]; ok {
			ficha[k] = v
			cambiados = append(cambiados, k)
		}
	}
	if len(cambiados) == 0 {
		return nil, errorParaClaude("No dijiste qué cambiar.")
	}
	// En el alta, lo que el formulario del panel siempre manda con su valor
	// de entrada: sin la condición de IVA, el alta rebotaba con «Invalid
	// option» (prueba del 30/12).
	if id == "" {
		if _, ok := ficha["condicionIva"]; !ok {
			ficha["condicionIva"] = "responsable_inscripto"
		}
	}
	// Como el formulario del panel: todo en texto.
	for k, v := range ficha {
		t, _ := valorDeParametro(v)
		ficha[k] = t
	}
	cuerpo, _ := json.Marshal(ficha)
	estado, _, r := s.pedirInterno(ctx, ses, http.MethodPost, "/api/v1/admin/proveedores", nil, bytes.NewReader(cuerpo), "application/json")
	if estado >= 400 {
		return nil, errorParaClaude(mensajeDeError(estado, r))
	}
	var m struct {
		Ok string `json:"ok"`
		ID string `json:"id"`
	}
	_ = json.Unmarshal(r, &m)
	que := "Corrigió"
	if id == "" {
		que = "Dio de alta"
	}
	bitacora.Anotar(context.WithoutCancel(ctx), s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "conector", a.ConexionID,
		que+" un proveedor desde "+nombreDeApp(a.App), map[string]any{"proveedor": m.ID, "campos": cambiados})
	return map[string]any{"resultado": m.Ok, "id": m.ID, "camposCambiados": cambiados}, nil
}
