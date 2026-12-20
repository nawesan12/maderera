// Package sucursales tiene las dos sucursales tal como se publican: la copia
// en Go de SUCURSALES de lib/sucursales.ts, con lo que imprimen los
// documentos y los correos.
//
// Es una constante y no filas editables por lo mismo que en el TS: la
// dirección y el teléfono son parte de la identidad del negocio, y tenerlos
// en varios lados ya dio tres versiones del domicilio del aserradero. Los
// correos decían «(0223) 474-3328» y «(0223) 483-0535», que no son los de
// lib/sucursales.ts: ahora el pie del presupuesto y el de los correos salen
// de acá. Si cambia un dato, cambia en los dos lados.
package sucursales

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Sucursal es lo publicado de un local.
type Sucursal struct {
	Slug, Nombre, Direccion, Telefono string
}

// Publicadas son las dos, en el orden de lib/sucursales.ts.
var Publicadas = []Sucursal{
	{"casa-central", "Casa Central", "Av. Juan B. Justo 4153, Mar del Plata", "223 590-3118"},
	{"aserradero", "Aserradero", "Diagonal Canosa 61, Mar del Plata", "223 506-0817"},
}

// Lo que la clienta edita en el panel (Teléfonos y horarios, o Textos y
// fotos: `sucursal.<slug>.<campo>` en textos_del_sitio) va encima de
// Publicadas. Casos de la dueña, 4: el teléfono cambiado se veía en el sitio
// y en el bot, pero el pie de los presupuestos y de los correos seguía con
// el de antes.

var (
	mu       sync.Mutex
	base     *pgxpool.Pool
	cache    []Sucursal
	leidaEn  time.Time
	duracion = time.Minute
)

// Configurar le da la base al paquete (la API y el worker, al arrancar). Sin
// llamarla, Vigentes devuelve Publicadas: es lo que ven las pruebas.
func Configurar(p *pgxpool.Pool) {
	mu.Lock()
	defer mu.Unlock()
	base, cache = p, nil
}

// Olvidar descarta lo leído: lo llama quien guarda un dato de sucursal.
func Olvidar() {
	mu.Lock()
	defer mu.Unlock()
	cache = nil
}

// Vigentes son las sucursales con lo editado encima, leído a lo sumo una vez
// por minuto. Si la base no contesta, las de siempre.
func Vigentes() []Sucursal {
	mu.Lock()
	defer mu.Unlock()
	if base == nil {
		return Publicadas
	}
	if cache != nil && time.Since(leidaEn) < duracion {
		return cache
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelar()
	out := make([]Sucursal, len(Publicadas))
	copy(out, Publicadas)
	filas, err := base.Query(ctx, `select clave, valor from textos_del_sitio where clave like 'sucursal.%'`)
	if err != nil {
		return Publicadas
	}
	defer filas.Close()
	for filas.Next() {
		var clave, valor string
		if filas.Scan(&clave, &valor) != nil || strings.TrimSpace(valor) == "" {
			continue
		}
		AplicarEditado(out, clave, valor)
	}
	if filas.Err() != nil {
		return Publicadas
	}
	cache, leidaEn = out, time.Now()
	return cache
}

// AplicarEditado pone un valor editado (`sucursal.<slug>.<campo>`) en su
// sucursal: el nombre, la dirección o el teléfono.
func AplicarEditado(ss []Sucursal, clave, valor string) {
	partes := strings.SplitN(clave, ".", 3)
	if len(partes) != 3 || partes[0] != "sucursal" {
		return
	}
	for i := range ss {
		if ss[i].Slug != partes[1] {
			continue
		}
		switch partes[2] {
		case "nombre":
			ss[i].Nombre = valor
		case "direccion":
			ss[i].Direccion = valor
		case "telefono":
			ss[i].Telefono = valor
		}
	}
}
