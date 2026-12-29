package conector

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"mjbj/internal/auth"
	"mjbj/internal/fotoslote"
	"mjbj/internal/reportes"
)

// Las fotos de los productos desde Claude (30/12/2026). Nahuel: «no
// necesito que sea rápido, necesito que sea automático», y «que se pueda de
// todas las formas posibles». La lógica (bajar sin SSRF, revisar que sea
// una foto, repartir por código, vista previa y confirmar) vive en
// internal/fotoslote, para que la use también la pantalla de carga masiva.
//
// Claude en claude.ai ve la foto que se adjunta en el chat pero no recibe
// sus bytes, así que no hay un parámetro «la foto en base64»: las vías son
// un link (suelto, de Drive, Dropbox, OneDrive, Google Fotos o un ZIP), una
// carpeta de Drive compartida y, para las del teléfono, un link de un solo
// uso donde la persona elige las fotos.

// ConFotos suma las herramientas de fotos.
func (s *Servicio) ConFotos(f *fotoslote.Servicio) *Servicio { s.fotos = f; return s }

// conImagenes es una respuesta con fotos: el JSON y, después, cada imagen
// como contenido `image` (para que Claude la vea y controle).
type conImagenes struct {
	datos    any
	imagenes [][]byte
}

func esquemaFoto() map[string]any {
	return objeto(map[string]any{
		"producto": cadena("El código (SKU) de una medida, el id del producto o de la medida. Sin producto, se busca el código en el nombre del archivo."),
		"url":      cadena("El link https de la foto (de una web, Drive, Dropbox, OneDrive o Google Fotos compartidos)."),
		"modo":     cadena("sumar (al final de la galería, si no se dice), principal (la pone primera) o reemplazar (la pone primera y saca la principal de antes; se recupera desde el panel durante 30 días).", fotoslote.Sumar, fotoslote.Principal, fotoslote.Reemplazar),
	}, "url")
}

var herramientasDeFotos = []Herramienta{
	{Nombre: "productos_sin_foto", Titulo: "Productos sin foto", Pantalla: fotoslote.Pantalla, Propia: productosSinFoto,
		Descripcion: "Los productos activos que no tienen ninguna foto, de a páginas: código, nombre, rubro, marca y medidas. Para completar las fotos: buscá la oficial (en la web del fabricante, en una carpeta de Drive) y cargalas con fotos_en_lote_vista_previa.",
		Esquema: objeto(map[string]any{
			"buscar":    cadena("Parte del nombre o el comienzo del código."),
			"rubro":     cadena("El rubro (categoría), por nombre."),
			"pagina":    map[string]any{"type": "integer", "minimum": 1},
			"porPagina": map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
		})},
	{Nombre: "foto_desde_link_vista_previa", Titulo: "Cargar una foto desde un link: vista previa", Pantalla: fotoslote.Pantalla,
		Escribe: true, Idempotente: true, Propia: fotoDesdeLink,
		Descripcion: "Primer paso para ponerle una foto a un producto desde un link https (una web, o un archivo compartido de Drive, Dropbox, OneDrive o Google Fotos). El servidor la baja, revisa que sea una foto de verdad, la achica como el panel y le saca los metadatos. No cambia nada: devuelve el producto, el tamaño, si reemplaza y la foto para que la mires y se la muestres a la persona, con un loteId. Solo si dice que sí, llamá fotos_en_lote_confirmar.",
		Esquema:     esquemaFoto()},
	{Nombre: "fotos_en_lote_vista_previa", Titulo: "Cargar fotos en cantidad: vista previa", Pantalla: fotoslote.Pantalla,
		Escribe: true, Idempotente: true, Propia: fotosEnLote,
		Descripcion: "Primer paso para cargar hasta 200 fotos de una: una lista de {producto, url, modo}. Las baja todas (pocas a la vez), revisa que cada una sea una foto, y devuelve el resumen: cuáles quedan listas, cuáles fallaron y por qué, cuáles reemplazan una foto, las miniaturas de las primeras 10 (mirá que cada foto corresponda a su producto) y un loteId. No cambia nada. Mostrale el resumen a la persona y, si dice que sí, llamá fotos_en_lote_confirmar una sola vez para todo el lote.",
		Esquema: objeto(map[string]any{
			"fotos": map[string]any{"type": "array", "minItems": 1, "maxItems": fotoslote.TopeLote, "items": esquemaFoto(),
				"description": "Las fotos, cada una con su producto (código o id) y su link."},
		}, "fotos")},
	{Nombre: "fotos_de_zip_vista_previa", Titulo: "Cargar fotos de un ZIP: vista previa", Pantalla: fotoslote.Pantalla,
		Escribe: true, Idempotente: true, Propia: fotosDeZip,
		Descripcion: "Primer paso para cargar las fotos de un ZIP (link https, de hasta 150 MB y 300 fotos, también compartido de Drive o Dropbox): cada foto va al producto cuyo código lleva en el nombre del archivo (FEN18.jpg, FEN18-2.jpg). No cambia nada: devuelve el resumen como fotos_en_lote_vista_previa, con un loteId para fotos_en_lote_confirmar.",
		Esquema: objeto(map[string]any{
			"url":  cadena("El link https del ZIP."),
			"modo": cadena("sumar (si no se dice), principal o reemplazar, para todas.", fotoslote.Sumar, fotoslote.Principal, fotoslote.Reemplazar),
		}, "url")},
	{Nombre: "fotos_en_lote_confirmar", Titulo: "Cargar fotos: confirmar", Pantalla: fotoslote.Pantalla,
		Escribe: true, Destructiva: true, Propia: fotosConfirmar,
		Descripcion: "Aplica una vista previa de fotos (de foto_desde_link_vista_previa, fotos_en_lote_vista_previa o fotos_de_zip_vista_previa), solo después de que la persona dijo que sí: carga todas las que quedaron listas, revalida el sitio y deja una línea en la bitácora. Una vez sola por lote. Las que reemplazan dejan la de antes en «Fotos sacadas» del panel (30 días).",
		Esquema:     objeto(map[string]any{"loteId": cadena("El id que devolvió la vista previa.")}, "loteId")},
	{Nombre: "fotos_de_carpeta_drive", Titulo: "Las fotos de una carpeta de Drive", Pantalla: fotoslote.Pantalla, Propia: fotosDeCarpetaDrive,
		Descripcion: "Lista los archivos de una carpeta de Google Drive compartida «Cualquier persona con el enlace» (sin clave): nombre, link de descarga directa y, si el nombre lleva el código de un producto, cuál. Con eso armá los pares producto↔foto (por el código, o mirando el nombre y la foto) y pasalos a fotos_en_lote_vista_previa. Las subcarpetas vienen aparte: pedilas con su link.",
		Esquema:     objeto(map[string]any{"url": cadena("El link de la carpeta (drive.google.com/drive/folders/…).")}, "url")},
	{Nombre: "link_para_subir_fotos", Titulo: "Link para subir fotos desde el celular", Pantalla: fotoslote.Pantalla,
		Escribe: true, Propia: linkParaSubirFotos,
		Descripcion: "Para las fotos que la persona tiene en el teléfono (las que adjunta en el chat no te llegan como archivo): devuelve un link corto, de un solo uso, que vence en 30 minutos, donde elige o saca una o varias fotos de cada producto y toca «Subir». Se suman a la galería. Pasale el link tal cual.",
		Esquema: objeto(map[string]any{
			"productos": map[string]any{"type": "array", "minItems": 1, "maxItems": fotoslote.TopeProductos, "items": map[string]any{"type": "string"},
				"description": "Los productos: código (SKU) o id."},
		}, "productos")},
}

// fotosEnLectura son las de lectura que pueden devolver la foto principal
// (conFoto: true).
var fotosEnLectura = map[string]bool{"buscar_productos": true, "ver_producto": true}

func (s *Servicio) sesionDeFotos(ctx context.Context, a *Acceso) (*auth.Sesion, error) {
	ses, _, err := exigir(ctx, a, fotoslote.Pantalla)
	if err != nil {
		return nil, err
	}
	if s.fotos == nil {
		return nil, errorParaClaude("La carga de fotos no está configurada en este servidor.")
	}
	return ses, nil
}

func productosSinFoto(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	if _, err := s.sesionDeFotos(ctx, a); err != nil {
		return nil, err
	}
	pagina, porPagina := 1, 50
	if n, ok := numero(args["pagina"]); ok {
		pagina = int(n)
	}
	if n, ok := numero(args["porPagina"]); ok {
		porPagina = int(n)
	}
	filas, total, err := s.fotos.ProductosSinFoto(ctx, textoDe(args, "buscar"), textoDe(args, "rubro"), pagina, porPagina)
	if err != nil {
		return nil, err
	}
	return map[string]any{"total": total, "pagina": pagina, "porPagina": porPagina, "productos": filas}, nil
}

func pedidoDe(m map[string]any) fotoslote.Pedido {
	return fotoslote.Pedido{Producto: textoDe(m, "producto"), URL: textoDe(m, "url"), Modo: textoDe(m, "modo")}
}

func fotoDesdeLink(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	return s.vistaDeFotos(ctx, a, "link", []fotoslote.Pedido{pedidoDe(args)})
}

func fotosEnLote(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	lista, _ := args["fotos"].([]any)
	var pedidos []fotoslote.Pedido
	for _, x := range lista {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, errorParaClaude("Cada foto es un objeto {producto, url, modo}.")
		}
		pedidos = append(pedidos, pedidoDe(m))
	}
	return s.vistaDeFotos(ctx, a, "lote", pedidos)
}

func fotosDeZip(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	if _, err := s.sesionDeFotos(ctx, a); err != nil {
		return nil, err
	}
	link := fotoslote.DescargaDirecta(textoDe(args, "url"))
	datos, _, err := s.fotos.Bajador().Bajar(ctx, link, fotoslote.TopeZip, fotoslote.TiempoZip)
	if err != nil {
		return nil, errorParaClaude(err.Error())
	}
	archivos, salteados, err := fotoslote.LeerZip(datos)
	if err != nil {
		return nil, errorParaClaude(err.Error())
	}
	if len(archivos) == 0 {
		return nil, errorParaClaude("El ZIP no trae fotos (JPG, PNG o WebP).")
	}
	if len(archivos) > fotoslote.TopeLote {
		return nil, errorParaClaude("El ZIP trae más de 200 fotos: partilo en varios.")
	}
	modo := textoDe(args, "modo")
	var pedidos []fotoslote.Pedido
	for _, f := range archivos {
		pedidos = append(pedidos, fotoslote.Pedido{Nombre: f.Nombre, Datos: f.Datos, Modo: modo})
	}
	v, err := s.vistaDeFotos(ctx, a, "zip", pedidos)
	if err == nil && len(salteados) > 0 {
		v.datos.(map[string]any)["salteados"] = salteados
	}
	return v, err
}

func (s *Servicio) vistaDeFotos(ctx context.Context, a *Acceso, origen string, pedidos []fotoslote.Pedido) (conImagenes, error) {
	ses, err := s.sesionDeFotos(ctx, a)
	if err != nil {
		return conImagenes{}, err
	}
	l, err := s.fotos.Preparar(ctx, ses, a.ConexionID, origen, pedidos)
	if err != nil {
		var e *fotoslote.ErrBajar
		if asErr(err, &e) {
			return conImagenes{}, errorParaClaude(e.Motivo)
		}
		return conImagenes{}, err
	}
	var imgs [][]byte
	var muestras []string
	type fila struct {
		N         int    `json:"n"`
		Producto  string `json:"producto"`
		Codigo    string `json:"codigo,omitempty"`
		Origen    string `json:"origen"`
		Modo      string `json:"modo"`
		Reemplaza bool   `json:"reemplaza,omitempty"`
		Fotos     int    `json:"fotosQueYaTiene"`
		Medida    string `json:"tamano,omitempty"`
		Motivo    string `json:"motivo,omitempty"`
	}
	var listas, fallaron []fila
	for _, it := range l.Items {
		f := fila{N: it.N, Producto: it.ProductoNombre, Codigo: it.Codigo, Origen: recortar(it.Origen, 160), Modo: it.Modo,
			Reemplaza: it.Reemplaza, Fotos: it.FotosActuales, Motivo: it.Motivo}
		if f.Producto == "" {
			f.Producto = it.Producto
		}
		if it.Lista {
			f.Medida = strconv.Itoa(it.Ancho) + " × " + strconv.Itoa(it.Alto) + " px, " + strconv.Itoa(it.KB) + " KB"
			listas = append(listas, f)
			if it.Miniatura != nil {
				imgs = append(imgs, it.Miniatura)
				muestras = append(muestras, strconv.Itoa(it.N)+". "+f.Producto)
			}
		} else {
			fallaron = append(fallaron, f)
		}
	}
	out := map[string]any{"resumen": l.Resumen(), "listas": listas, "fallaron": fallaron,
		"miniaturas": muestras}
	if len(listas) == 0 {
		out["siguientePaso"] = "Ninguna quedó lista: no hay nada que confirmar. Revisá los motivos."
		return conImagenes{datos: out}, nil
	}
	out["loteId"] = l.ID
	out["vence"] = l.Vence.In(reportes.Argentina).Format("15:04")
	out["siguientePaso"] = "Mirá las miniaturas (en este orden) y controlá que cada foto sea de su producto. Mostrale el resumen a la persona; solo si dice que sí, llamá fotos_en_lote_confirmar con este loteId."
	return conImagenes{datos: out, imagenes: imgs}, nil
}

func fotosConfirmar(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, err := s.sesionDeFotos(ctx, a)
	if err != nil {
		return nil, err
	}
	r, err := s.fotos.Aplicar(ctx, ses, a.ConexionID, textoDe(args, "loteId"))
	if err != nil {
		var e *fotoslote.ErrBajar
		if asErr(err, &e) {
			return nil, errorParaClaude(e.Motivo)
		}
		return nil, err
	}
	return map[string]any{"resultado": r, "nota": "Ya se ven en el sitio. Las reemplazadas están en «Fotos sacadas» del panel."}, nil
}

func fotosDeCarpetaDrive(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	if _, err := s.sesionDeFotos(ctx, a); err != nil {
		return nil, err
	}
	c, err := s.fotos.Bajador().ListarCarpetaDeDrive(ctx, textoDe(args, "url"))
	if err != nil {
		return nil, errorParaClaude(err.Error())
	}
	codigos, err := s.fotos.Codigos(ctx)
	if err != nil {
		return nil, err
	}
	type archivo struct {
		fotoslote.ArchivoDeDrive
		Codigo string `json:"codigoDelProducto,omitempty"`
	}
	out := []archivo{}
	sinCodigo := 0
	for _, f := range c.Archivos {
		x := archivo{ArchivoDeDrive: f}
		if f.Imagen {
			x.Codigo = fotoslote.CodigoEnElNombre(f.Nombre, codigos)
			if x.Codigo == "" {
				sinCodigo++
			}
		}
		out = append(out, x)
	}
	return map[string]any{"archivos": out, "subcarpetas": c.Subcarpetas, "sinCodigoEnElNombre": sinCodigo,
		"siguientePaso": "Armá los pares {producto, url} (el link de cada archivo ya es de descarga directa) y llamá fotos_en_lote_vista_previa. Los que no traen código: mirá el nombre del archivo y el del producto, o buscalos con productos_sin_foto."}, nil
}

func linkParaSubirFotos(ctx context.Context, s *Servicio, a *Acceso, args map[string]any) (any, error) {
	ses, err := s.sesionDeFotos(ctx, a)
	if err != nil {
		return nil, err
	}
	var refs []string
	lista, _ := args["productos"].([]any)
	for _, x := range lista {
		if t, ok := x.(string); ok {
			refs = append(refs, t)
		}
	}
	e, prods, err := s.fotos.CrearEnlace(ctx, ses, a.ConexionID, s.base, refs)
	if err != nil {
		var eb *fotoslote.ErrBajar
		if asErr(err, &eb) {
			return nil, errorParaClaude(eb.Motivo)
		}
		return nil, err
	}
	nombres := []string{}
	for _, p := range prods {
		nombres = append(nombres, p.Nombre)
	}
	return map[string]any{"link": e.Link, "vence": e.Vence.In(reportes.Argentina).Format("15:04"), "productos": nombres,
		"nota": "Sirve una sola vez y vence en 30 minutos. Se abre en el celular, se eligen o se sacan las fotos y se toca «Subir»."}, nil
}

// fotosDeLaLectura agrega a una lectura de productos la foto principal de
// cada uno (hasta 8), si Claude pidió conFoto.
func (s *Servicio) fotosDeLaLectura(ctx context.Context, h Herramienta, args map[string]any, res *mcp.CallToolResult) {
	if s.fotos == nil || res.IsError || !fotosEnLectura[h.Nombre] {
		return
	}
	if b, _ := args["conFoto"].(bool); !b {
		return
	}
	var ids []string
	if h.Nombre == "ver_producto" {
		ids = []string{textoDe(args, "id")}
	} else if len(res.Content) > 0 {
		if t, ok := res.Content[0].(*mcp.TextContent); ok {
			var v struct {
				Filas []struct {
					ID string `json:"id"`
				} `json:"filas"`
			}
			if json.Unmarshal([]byte(t.Text), &v) == nil {
				for _, f := range v.Filas {
					if len(ids) < 8 {
						ids = append(ids, f.ID)
					}
				}
			}
		}
	}
	var rotulos []string
	for i, id := range ids {
		if m := s.fotos.FotoPrincipal(ctx, id); m != nil {
			res.Content = append(res.Content, &mcp.ImageContent{Data: m, MIMEType: "image/jpeg"})
			rotulos = append(rotulos, strconv.Itoa(i+1))
		}
	}
	if len(rotulos) > 0 && len(ids) > 1 {
		res.Content = append(res.Content, &mcp.TextContent{Text: "Las fotos van en el orden de la lista; tienen foto los número " + strings.Join(rotulos, ", ") + "."})
	}
}

// resultadoConImagenes arma la respuesta de una herramienta con fotos.
func resultadoConImagenes(v conImagenes) *mcp.CallToolResult {
	b, err := json.Marshal(v.datos)
	if err != nil {
		return texto("No se pudo armar la respuesta.", true)
	}
	res := respuesta(http.StatusOK, http.Header{"Content-Type": {"application/json"}}, b)
	for _, img := range v.imagenes {
		res.Content = append(res.Content, &mcp.ImageContent{Data: img, MIMEType: "image/jpeg"})
	}
	return res
}

func asErr(err error, destino any) bool { return errors.As(err, destino) }
