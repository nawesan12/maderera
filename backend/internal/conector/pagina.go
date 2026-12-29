package conector

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

// La pantalla de /oauth/authorize: entrar con el usuario del panel y dar el
// permiso, en una sola. Con la marca del panel (el naranja de --accion y la
// letra grande: es gente grande la que trabaja ahí) y sin depender de Next:
// la sirve Go, sin JavaScript.

var plantilla = template.Must(template.New("ingreso").Parse(`<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{if .Error}}No se pudo conectar{{else}}Conectar {{.App}}{{end}} · Maderera Juan B. Justo</title>
<link rel="icon" href="/icono.svg">
<style>
:root{--fondo:oklch(.985 .005 80);--tarjeta:#fff;--texto:oklch(.15 .01 60);--suave:oklch(.45 .01 60);--accion:oklch(.58 .19 45);--accion-hover:oklch(.50 .18 42);--borde:oklch(.90 .008 70);--hundido:oklch(.965 .006 80);--aviso:oklch(.96 .04 75);--aviso-texto:oklch(.40 .09 60);--error:oklch(.52 .19 27)}
@media (prefers-color-scheme:dark){:root{--fondo:oklch(.13 .01 60);--tarjeta:oklch(.18 .01 60);--texto:oklch(.96 .005 80);--suave:oklch(.72 .01 60);--borde:oklch(.30 .01 60);--hundido:oklch(.15 .01 60);--aviso:oklch(.26 .04 70);--aviso-texto:oklch(.88 .07 80);--error:oklch(.72 .16 27)}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;background:var(--fondo);color:var(--texto);font:18px/1.5 "Geist",ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;display:flex;align-items:flex-start;justify-content:center;padding:40px 16px}
main{width:100%;max-width:440px;background:var(--tarjeta);border-radius:20px;padding:28px 24px;box-shadow:0 1px 2px rgb(0 0 0/.06),0 8px 24px rgb(0 0 0/.06)}
.marca{display:flex;align-items:center;gap:12px;margin-bottom:24px;font-weight:600;font-size:17px}
.marca img{width:40px;height:40px}
h1{font-size:26px;line-height:1.2;margin:0 0 12px;letter-spacing:-.01em}
p{margin:0 0 16px}
.suave{color:var(--suave);font-size:16px}
.app{font-weight:700}
.aviso{background:var(--aviso);color:var(--aviso-texto);border-radius:12px;padding:12px 14px;font-size:16px;margin:0 0 20px}
.error{color:var(--error);font-weight:600;margin:0 0 16px}
label{display:block;font-weight:600;margin:0 0 6px}
input[type=email],input[type=password]{width:100%;font:inherit;font-size:19px;padding:14px 16px;border-radius:12px;border:1px solid var(--borde);background:var(--hundido);color:var(--texto);box-shadow:inset 0 1px 2px rgb(0 0 0/.06);margin:0 0 18px}
input:focus-visible,button:focus-visible{outline:3px solid var(--accion);outline-offset:2px}
.botones{display:flex;flex-direction:column;gap:12px;margin-top:8px}
button{font:inherit;font-weight:700;font-size:19px;padding:16px;border-radius:14px;border:0;cursor:pointer;min-height:56px}
.si{background:var(--accion);color:#fff;box-shadow:0 2px 0 var(--accion-hover)}
.si:hover{background:var(--accion-hover)}
.no{background:transparent;color:var(--texto);border:1px solid var(--borde)}
ul{margin:0 0 20px;padding-left:22px}
li{margin:0 0 6px}
footer{margin-top:22px;font-size:15px;color:var(--suave)}
</style>
</head>
<body>
<main>
  <div class="marca"><img src="/icono.svg" alt="" width="40" height="40"><span>Maderera Juan B. Justo</span></div>
  {{if .Fatal}}
  <h1>No se pudo conectar</h1>
  <p>{{.Fatal}}</p>
  {{else}}
  <h1>Conectar <span class="app">{{.App}}</span> con el panel</h1>
  <p class="suave">Vuelve a <strong>{{.Destino}}</strong></p>
  {{if .Local}}<p class="aviso">Esta conexión vuelve a una app en esta compu (como Claude Code). Si no la abriste vos recién, tocá «Cancelar».</p>{{end}}
  <ul>
    <li>Ve lo mismo que vos en el panel, según tu puesto.</li>
    <li>No cobra, no factura ni manda mensajes.</li>
    <li>Cargar precios, solo si tu puesto lo permite, y siempre con tu confirmación.</li>
  </ul>
  {{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}
  <form method="post" action="/oauth/authorize" autocomplete="on">
    {{range $k, $v := .Ocultos}}<input type="hidden" name="{{$k}}" value="{{$v}}">{{end}}
    <label for="correo">Tu correo del panel</label>
    <input id="correo" name="correo" type="email" autocomplete="username" required value="{{.Correo}}" {{if not .Correo}}autofocus{{end}}>
    <label for="clave">Tu contraseña</label>
    <input id="clave" name="clave" type="password" autocomplete="current-password" required {{if .Correo}}autofocus{{end}}>
    <div class="botones">
      <button class="si" type="submit" name="accion" value="permitir">Permitir</button>
      <button class="no" type="submit" name="accion" value="cancelar" formnovalidate>Cancelar</button>
    </div>
  </form>
  <footer>La podés cerrar cuando quieras desde el panel, en Configuración → Conexiones con Claude.</footer>
  {{end}}
</main>
</body>
</html>`))

type datosDeLaPagina struct {
	App, Destino, Correo, Error, Fatal string
	Local                              bool
	Ocultos                            map[string]string
}

func cabecerasDeLaPagina(w http.ResponseWriter, vuelta string) {
	// El formulario vuelve a la app con un 302: Chrome aplica form-action
	// también a esa redirección, así que va el origen de la vuelta.
	accion := "'self'"
	if u, err := url.Parse(vuelta); err == nil && u.Scheme != "" && u.Host != "" {
		if esLocal(u) {
			accion += " http://localhost:* http://127.0.0.1:* http://[::1]:*"
		} else {
			accion += " " + u.Scheme + "://" + u.Host
		}
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; form-action "+accion+"; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
}

func (s *Servicio) paginaDeIngreso(w http.ResponseWriter, p pedidoDeAutorizacion, c *Cliente, correo, mensaje string) {
	destino := p.Vuelta
	local := false
	if u, err := url.Parse(p.Vuelta); err == nil {
		destino = u.Hostname()
		local = esLocal(u)
		if local {
			destino = "esta compu (" + u.Host + ")"
		}
	}
	cabecerasDeLaPagina(w, p.Vuelta)
	if mensaje != "" {
		w.WriteHeader(http.StatusOK)
	}
	ocultos := map[string]string{
		"client_id": p.ClienteID, "redirect_uri": p.Vuelta, "state": p.Estado, "code_challenge": p.Desafio,
		"code_challenge_method": p.Metodo, "resource": p.Recurso, "scope": p.Alcance, "response_type": p.Tipo,
	}
	for k, v := range ocultos {
		if v == "" {
			delete(ocultos, k)
		}
	}
	_ = plantilla.Execute(w, datosDeLaPagina{App: nombreDeApp(c.Nombre), Destino: destino, Correo: correo, Error: mensaje,
		Local: local, Ocultos: ocultos})
}

func (s *Servicio) paginaDeError(w http.ResponseWriter, mensaje string) {
	cabecerasDeLaPagina(w, "")
	w.WriteHeader(http.StatusBadRequest)
	_ = plantilla.Execute(w, datosDeLaPagina{Fatal: mensaje})
}

// nombreDeApp es el nombre que se muestra: Claude se presenta como
// «claudeai» o «Claude Code (…)».
func nombreDeApp(n string) string {
	if strings.EqualFold(strings.TrimSpace(n), "claudeai") {
		return "Claude"
	}
	return n
}
