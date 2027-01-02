package catalogo

import (
	"regexp"
	"strings"

	"mjbj/internal/busqueda"
)

// Cómo busca el cliente (caso 32 de docs/casos-segunda-tanda.md): con «mm»
// separado («fenolico 18 mm»), en plural («melaminas»), con el nombre de
// otro rubro («multilaminado» es el fenólico, «fibrofácil» es el MDF) o con
// una letra de menos («fenolco»). La búsqueda estricta sigue igual; esto
// solo agrega formas de coincidir.

// reNumero es un número suelto que puede llevar la unidad en la palabra que
// sigue: «18 mm».
var reNumero = regexp.MustCompile(`^\d{1,4}([.,]\d{1,2})?$`)

// reSigla es una sigla escrita con puntos: «m.d.f», «o.s.b».
var reSigla = regexp.MustCompile(`^([a-z]\.){1,4}[a-z]?$`)

// reFraccion es una fracción de pulgada suelta: «1/2», «3/4».
var reFraccion = regexp.MustCompile(`^\d{1,2}/\d{1,2}$`)

// unidades son las que se pegan al número de antes.
var unidades = map[string]string{"mm": "mm", "cm": "cm", "m": "m", "mts": "m", "mt": "m", "metros": "m", "milimetros": "mm"}

// vacias no dicen nada del producto: «placa de 18» busca «placa» y «18».
var vacias = map[string]bool{"de": true, "del": true, "la": true, "el": true, "los": true, "las": true,
	"para": true, "con": true, "y": true, "en": true, "un": true, "una": true,
	// La parte de la placa no es parte del nombre: «media placa de mdf» busca
	// el MDF («media» daba «Medida a consultar»).
	"media": true, "medio": true, "mitad": true, "entera": true,
	// «machimbre 1/2 pulgada»: la pulgada ya la pide la fracción.
	"pulgada": true, "pulgadas": true, "pulg": true}

// genericas nombran la forma y no el material: en la segunda vuelta no
// cuentan si hay otra palabra.
var genericas = map[string]bool{"placa": true, "placas": true, "tablero": true, "tableros": true, "plancha": true, "planchas": true}

// sinonimos son las otras formas de nombrar lo mismo en el rubro, ya sin
// tildes ni terminación (se comparan con la raíz). De lo general a lo que
// se vende: quien pide «multilaminado» ve el fenólico; quien pide
// «fenólico» no ve el terciado común.
var sinonimos = map[string][]string{
	"multilaminad":  {"fenolic", "terciad", "compensad", "plywood"},
	"multilamin":    {"fenolic", "terciad", "compensad", "plywood"},
	"terciad":       {"fenolic", "multilaminad", "compensad", "plywood"},
	"compensad":     {"fenolic", "multilaminad", "terciad", "plywood"},
	"plywood":       {"fenolic", "multilaminad", "terciad", "compensad"},
	"fibrofacil":    {"mdf"},
	"fibroplus":     {"mdf"},
	"fibrofacile":   {"mdf"},
	"mdf":           {"fibrofacil"},
	"aglomerad":     {"mdp"},
	"mdp":           {"aglomerad"},
	"durlock":       {"yeso"},
	"drywall":       {"yeso", "durlock"},
	"machiembr":     {"machimbr"},
	"machimbr":      {"machiembr"},
	"tapacant":      {"canto"},
	"aislant":       {"lana de vidrio", "aisla"},
	"aislacion":     {"lana de vidrio", "aisla"},
	"pegament":      {"cola", "adhesiv"},
	"adhesiv":       {"cola", "pegament"},
	"barniz":        {"laca"},
	"barnice":       {"laca", "barniz"},
	"guia":          {"corredera"},
	"telescopic":    {"corredera"},
	"melaminic":     {"melamin"},
	"enchapad":      {"melamin"},
	"chapadur":      {"hardboard", "fibrofacil"},
	"impermeabiliz": {"membrana"},
}

// raizDeBusqueda es busqueda.Raiz más los plurales que no toca («pinos»,
// «tablones»), para que el plural encuentre el singular.
func raizDeBusqueda(t string) string {
	r := busqueda.Raiz(t)
	if r != t {
		return r
	}
	n := len([]rune(t))
	switch {
	case n >= 6 && strings.HasSuffix(t, "es"):
		return string([]rune(t)[:n-2])
	case n >= 4 && strings.HasSuffix(t, "s"):
		return string([]rune(t)[:n-1])
	}
	return t
}

// unirUnidades pega la unidad suelta al número: «18 mm» es «18mm», que
// busqueda.Medida ya sabe encontrar como «18 mm» o «18mm».
func unirUnidades(palabras []string) []string {
	var out []string
	for i := 0; i < len(palabras); i++ {
		p := palabras[i]
		if i+1 < len(palabras) && reNumero.MatchString(p) {
			if u, ok := unidades[strings.ToLower(palabras[i+1])]; ok {
				out = append(out, p+u)
				i++
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// formasDelTermino son los textos que hacen coincidir un término: la raíz y
// sus sinónimos del rubro.
func formasDelTermino(t string) []string {
	r := raizDeBusqueda(t)
	formas := []string{r}
	if s, ok := sinonimos[r]; ok {
		formas = append(formas, s...)
	} else if s, ok := sinonimos[t]; ok {
		formas = append(formas, s...)
	}
	return formas
}

// condicionDeBusqueda arma el filtro de la búsqueda libre: cada término
// tiene que aparecer en el producto (nombre, descripción, rubro, marca,
// categoría o el nombre de una variante). Con aproximada, un término de
// cuatro letras o más también vale si se parece a una palabra del nombre
// (pg_trgm): es la segunda vuelta, la que se corre solo si la primera no
// encontró nada.
func condicionDeBusqueda(terminos []string, arg func(any) string, aproximada bool) string {
	var porTermino []string
	for _, t := range terminos {
		// En la segunda vuelta, «placa» o «tablero» al lado de otra palabra
		// no frenan: «placa de fibrofácil» es el MDF aunque el MDF no diga
		// «placa» en ningún lado (casos del cliente web, 1).
		if aproximada && len(terminos) > 1 && genericas[t] {
			continue
		}
		// «2x4» es una medida: está en el nombre o en una medida como
		// «2" x 4"» (el bot buscaba «pino 2x4», no encontraba nada y
		// caía a todo el pino, con el machimbre primero).
		// «1/2» o «3/4» solos son pulgadas del machimbre o la tabla
		// («machimbre 1/2» no encontraba el 1/2" x 4"): coinciden con la
		// fracción seguida de la marca de pulgada, no con cualquier «3/4».
		if reFraccion.MatchString(t) {
			r := arg(`(^|[^0-9/])` + t + `\s*("|”|''|pulg)`)
			porTermino = append(porTermino, "(p.name ~* "+r+" OR EXISTS (SELECT 1 FROM product_variants fv WHERE fv.product_id = p.id AND fv.active AND fv.label ~* "+r+"))")
			continue
		}
		if re, ok := busqueda.Medida(t); ok {
			r := arg(re)
			porTermino = append(porTermino, "(p.name ~* "+r+" OR EXISTS (SELECT 1 FROM product_variants mv WHERE mv.product_id = p.id AND mv.active AND mv.label ~* "+r+"))")
			continue
		}
		var col []string
		for _, forma := range formasDelTermino(t) {
			// f_unaccent y no unaccent: es el envoltorio IMMUTABLE sobre el
			// que están los índices de trigramas (migración 0019).
			patron := arg("%" + forma + "%")
			columnas := []string{"p.name", "p.description", "p.subcategory", "p.brand", "c.name"}
			// En la segunda vuelta también lo que la ficha dice en «Usos»:
			// «melamina baño» o «fenólico exterior» encuentran lo que la
			// maderera cargó para eso, sin inventar nada (casos del cliente
			// web, 15).
			if aproximada {
				columnas = append(columnas, "p.usos")
			}
			for _, c := range columnas {
				col = append(col, "f_unaccent("+c+") ILIKE f_unaccent("+patron+")")
			}
			// El nombre de la variante («Blanco · 18 mm»), solo con palabras:
			// «3/4» en una medida es otra cosa (el machimbre de 3/4").
			if !tieneDigito(forma) {
				col = append(col, "EXISTS (SELECT 1 FROM product_variants tv WHERE tv.product_id = p.id AND tv.active AND f_unaccent(tv.label) ILIKE f_unaccent("+patron+"))")
			}
		}
		if aproximada && len([]rune(t)) >= 4 {
			col = append(col, "word_similarity(f_unaccent("+arg(t)+"), f_unaccent(p.name || ' ' || coalesce(p.subcategory, '') || ' ' || c.name)) >= 0.5")
		}
		porTermino = append(porTermino, "("+strings.Join(col, " OR ")+")")
	}
	if len(porTermino) == 0 {
		return "false"
	}
	return "(" + strings.Join(porTermino, " AND ") + ")"
}

// terminosDeBusqueda parte el texto en palabras, pega «18 mm», saca las
// palabras vacías y se queda con 6.
func terminosDeBusqueda(texto string) []string {
	var t []string
	for _, p := range unirUnidades(strings.Fields(texto)) {
		p = strings.Trim(p, ".,;:¿?¡!\"'()”")
		// «m.d.f» u «o.s.b.» son la sigla.
		if reSigla.MatchString(p) {
			p = strings.ReplaceAll(p, ".", "")
		}
		// «1/2pulg»: la pulgada la pone la condición de la fracción.
		p = strings.TrimSuffix(p, "pulg")
		if p == "" || vacias[p] {
			continue
		}
		t = append(t, p)
	}
	if len(t) > 6 {
		t = t[:6]
	}
	return t
}

// terminosEnElNombre cuenta los términos de texto que están en el nombre del
// producto (por su raíz o un sinónimo): es lo que ordena una búsqueda.
func terminosEnElNombre(nombre string, terminos []string) int {
	n := strings.ToLower(quitarTildes(nombre))
	puntos := 0
	for _, t := range terminos {
		if _, ok := busqueda.Medida(t); ok || reFraccion.MatchString(t) {
			continue
		}
		for _, forma := range formasDelTermino(t) {
			// Al principio de una palabra: «laca» está adentro de «placa».
			if strings.Contains(" "+n, " "+forma) {
				puntos++
				break
			}
		}
	}
	return puntos
}

// tieneTexto dice si algún término se busca como texto (y no como medida):
// solo entonces vale la pena la vuelta aproximada.
func tieneTexto(terminos []string) bool {
	for _, t := range terminos {
		if _, ok := busqueda.Medida(t); !ok && len([]rune(t)) >= 4 {
			return true
		}
	}
	return false
}

func tieneDigito(t string) bool { return strings.ContainsAny(t, "0123456789") }
