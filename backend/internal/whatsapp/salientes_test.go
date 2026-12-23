package whatsapp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Las plantillas que van a Meta, vistas por quien las recibe
// (docs/lo-que-sale-hacia-afuera.md): las reglas de Meta para que no las
// rechace, y el mensaje armado con los valores que les pone el sistema. Con
// MJBJ_SALIENTES=<carpeta> escribe cada una como la lee el cliente.

// valoresReales son los que arman AvisarCambioDePedido, Recibo, Cheque y
// los avisos a mano para un cliente de verdad.
func valoresReales() map[string]string {
	v := DatosDeSucursalEn(Sucursales, nil, nil)
	for k, x := range map[string]string{
		"nombre": "Marta", "pedido": "PED-1207", "corte": "COR-0412", "presupuesto": "P-388",
		"total": "$ 327.640,50", "vence": "05/01/2027", "documento": DocumentoDelComprobante("factura_b", 3, 1234),
		"importe": "$ 150.000", "recibo": "REC-0042", "saldo": SaldoEnLaPlantilla(-37600),
		"cheque": ChequeEnLaPlantilla("fisico", ptr("Banco Provincia"), "00123456"), "motivo": "sin fondos",
		"fecha": "22/12/2026",
	} {
		v[k] = x
	}
	return v
}

var reMarcadorMeta = regexp.MustCompile(`\{\{[^}]*\}\}`)

func TestLasPlantillasCumplenConMeta(t *testing.T) {
	dir := os.Getenv("MJBJ_SALIENTES")
	for _, b := range PlantillasBase {
		t.Run(b.Nombre, func(t *testing.T) {
			if !regexp.MustCompile(`^[a-z0-9_]{1,512}$`).MatchString(b.Nombre) {
				t.Errorf("nombre que Meta no acepta: %q", b.Nombre)
			}
			// Son avisos de una operación del cliente: utilidad. Si dicen
			// otra cosa (o si suenan a promoción), Meta las pasa a
			// marketing, más caras.
			if b.Categoria != "UTILITY" {
				t.Errorf("categoría %q, quería UTILITY", b.Categoria)
			}
			p := b.Leida()
			cuerpo := strings.TrimSpace(p.Cuerpo)
			if cuerpo == "" || len([]rune(cuerpo)) > 1024 {
				t.Fatalf("cuerpo vacío o de más de 1024: %d", len([]rune(cuerpo)))
			}
			if p.Pie != nil && len([]rune(*p.Pie)) > 60 {
				t.Errorf("el pie pasa los 60 caracteres")
			}
			// Meta rechaza una variable al principio o al final del cuerpo,
			// dos seguidas, y los marcadores mal escritos.
			if strings.HasPrefix(cuerpo, "{{") || strings.HasSuffix(strings.TrimRight(cuerpo, "."), "}}") {
				t.Errorf("una variable al principio o al final: %q", cuerpo)
			}
			if regexp.MustCompile(`\}\}\s*\{\{`).MatchString(cuerpo) {
				t.Error("dos variables seguidas")
			}
			for _, m := range reMarcadorMeta.FindAllString(cuerpo, -1) {
				if !regexp.MustCompile(`^\{\{[a-z_]+\}\}$`).MatchString(m) {
					t.Errorf("marcador mal escrito: %q", m)
				}
			}
			if strings.Contains(cuerpo, "\n\n\n") || regexp.MustCompile(` {4,}`).MatchString(cuerpo) {
				t.Error("tres saltos o cuatro espacios seguidos")
			}
			// Cada variable con su ejemplo, sin saltos de línea (Meta los
			// rechaza en los ejemplos y en los valores).
			for _, c := range p.Campos {
				if c.Marcador == "media" {
					continue
				}
				if c.Ejemplo == nil || strings.TrimSpace(*c.Ejemplo) == "" {
					t.Errorf("{{%s}} sin ejemplo", c.Marcador)
				} else if strings.ContainsAny(*c.Ejemplo, "\n\t") {
					t.Errorf("el ejemplo de {{%s}} tiene un salto", c.Marcador)
				}
			}
			// Con los valores que pone el sistema no queda nada sin llenar.
			valores := SugerirValores(p, valoresReales(), nil)
			if falta := CamposFaltantes(p, valores); len(falta) > 0 {
				t.Errorf("el sistema no llena %v", falta)
			}
			vista := VistaPrevia(p, valores)
			if m := regexp.MustCompile(`\{\{|\}\}|-\$|\$\s*-|NaN|undefined|null|<nil>`).FindString(vista); m != "" {
				t.Errorf("queda %q en %q", m, vista)
			}
			for _, comp := range ArmarComponentes(p, valores, &MediaEncabezado{ID: "1", Nombre: "R-1.pdf"}) {
				for _, par := range comoLista(comp["parameters"]) {
					if tx := textoDe(comoObj(par)["text"]); strings.ContainsAny(tx, "\n\t") {
						t.Errorf("un valor con salto de línea: %q", tx)
					}
				}
			}
			if dir != "" {
				_ = os.MkdirAll(dir, 0o755)
				doc := ""
				if p.EncabezadoMedia != nil && *p.EncabezadoMedia != "" {
					doc = "[PDF adjunto]\n\n"
				}
				_ = os.WriteFile(filepath.Join(dir, "whatsapp-"+b.Nombre+".txt"),
					[]byte("Plantilla "+b.Nombre+" ("+b.Categoria+", "+b.Idioma+")\n\n"+doc+vista+"\n"), 0o644)
			}
		})
	}
}

// El texto común de cada aviso (dentro de las 24 h) usa los mismos datos
// que su plantilla: uno que no tiene quedaría «{{x}}» a la vista.
func TestElTextoComunUsaLosDatosDeSuPlantilla(t *testing.T) {
	for _, e := range EventosWhatsapp {
		b := PlantillaDeBase(e.Plantilla)
		if b == nil {
			t.Errorf("%s: la plantilla %s no está en la base", e.Evento, e.Plantilla)
			continue
		}
		tiene := map[string]bool{}
		for _, m := range Marcadores(b.Leida().Cuerpo) {
			tiene[m] = true
		}
		for _, m := range Marcadores(e.TextoLibre) {
			if !tiene[m] {
				t.Errorf("%s: el texto común usa {{%s}} y la plantilla no", e.Evento, m)
			}
		}
		if c := Completar(e.TextoLibre, valoresReales()); strings.Contains(c, "{{") {
			t.Errorf("%s: %q", e.Evento, c)
		}
	}
}

func TestSaldoYDocumentoEnLaPlantilla(t *testing.T) {
	for v, quiere := range map[float64]string{-37600: "$ 37.600 a tu favor", 0: "$ 0", 212400.5: "$ 212.400,50"} {
		if got := SaldoEnLaPlantilla(v); got != quiere {
			t.Errorf("%v: %q, quería %q", v, got, quiere)
		}
	}
	if got := DocumentoDelComprobante("nota_credito_b", 3, 87); got != "la nota de crédito B 0003-00000087" {
		t.Errorf("%q", got)
	}
	if got := DocumentoDelComprobante("factura_a", 1, 1234); got != "la factura A 0001-00001234" {
		t.Errorf("%q", got)
	}
}
