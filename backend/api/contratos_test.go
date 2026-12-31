package api

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Un `number` sin `format: double` lo genera oapi-codegen como float32: 4,4
// mm de sierra llegaban como 4.400000095, y la plata con float32 pierde
// centavos. Todo número de los contratos tiene que ser double.
func TestNumerosEnDoble(t *testing.T) {
	archivos, _ := filepath.Glob("*.yaml")
	sinFormato := regexp.MustCompile(`type: number(?:[ ,}]|$)`)
	for _, a := range archivos {
		if strings.HasSuffix(a, ".gen.yaml") {
			continue
		}
		crudo, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		lineas := strings.Split(string(crudo), "\n")
		for i, l := range lineas {
			if !sinFormato.MatchString(l) || strings.Contains(l, "format:") {
				continue
			}
			if i+1 < len(lineas) && strings.Contains(lineas[i+1], "format:") {
				continue
			}
			t.Errorf("%s:%d: un number sin format: double (llega como float32): %s", a, i+1, strings.TrimSpace(l))
		}
	}
}

// En un mapa en línea de YAML (`{ name: …, description: … }`) la coma
// separa claves: `description: aaaa-mm (si falta, el mes en curso)` queda
// en «aaaa-mm (si falta» y una clave suelta «el mes en curso)». La
// descripción cortada es la que lee Claude en el conector (el período de
// los reportes decía solo «mes»), así que va entre comillas.
func TestDescripcionesEnteras(t *testing.T) {
	validas := []string{"name", "in", "description", "schema", "required", "example", "deprecated", "style", "explode", "allowEmptyValue", "$ref"}
	archivos, _ := filepath.Glob("*.yaml")
	for _, a := range archivos {
		if strings.HasSuffix(a, ".gen.yaml") {
			continue
		}
		crudo, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		var raiz yaml.Node
		if err := yaml.Unmarshal(crudo, &raiz); err != nil {
			t.Fatalf("%s: %v", a, err)
		}
		var recorrer func(n *yaml.Node)
		recorrer = func(n *yaml.Node) {
			if n.Kind == yaml.MappingNode {
				claves := map[string]int{}
				for i := 0; i+1 < len(n.Content); i += 2 {
					claves[n.Content[i].Value] = n.Content[i].Line
				}
				_, tieneNombre := claves["name"]
				_, tieneIn := claves["in"]
				if tieneNombre && tieneIn {
					for k, linea := range claves {
						if !slices.Contains(validas, k) {
							t.Errorf("%s:%d: el parámetro tiene una clave «%s»: ¿una descripción con coma sin comillas?", a, linea, k)
						}
					}
				}
			}
			for _, c := range n.Content {
				recorrer(c)
			}
		}
		recorrer(&raiz)
	}
}
