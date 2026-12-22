// El simulador del bot: un chat que le habla al bot de verdad (simulador.go).
// Lo que el bot recuerda vuelve en cada respuesta y se manda en el pedido
// siguiente; la charla queda en este navegador hasta «Empezar de nuevo».
"use strict";

const $ = (id) => document.getElementById(id);
const chat = $("chat");
const texto = $("texto");
const GUARDADO = "simulador-bot-v1";
const ESPERA_RAFAGA = 4000;

let memoria = null;
let historia = []; // {de: "cliente"|"bot"|"aviso"|"detalle", ...}
let pendientes = [];
let temporizador = null;
let esperando = false;

const EJEMPLOS = [
  "Hola, ¿tienen fenólico de 18? ¿cuánto sale?",
  "¿Hasta qué hora abren hoy?",
  "necesito cortar 4 piezas de 60x40 en melamina blanca",
  "¿hacen envíos a Batán?",
  "3 placas de mdf de 18 y 2 de osb",
  "¿abren el 24?",
];

function guardar() {
  try {
    localStorage.setItem(GUARDADO, JSON.stringify({ memoria, historia: historia.slice(-200) }));
  } catch (_) { /* sin almacenamiento: la charla vive mientras la página esté abierta */ }
}

function cargar() {
  try {
    const g = JSON.parse(localStorage.getItem(GUARDADO) || "null");
    if (g) {
      memoria = g.memoria || null;
      historia = Array.isArray(g.historia) ? g.historia : [];
    }
  } catch (_) { /* nada guardado */ }
}

function horaCorta(d) {
  return d.toLocaleTimeString("es-AR", { hour: "2-digit", minute: "2-digit" });
}

// enriquecer: *negrita*, _cursiva_ y enlaces, como los muestra WhatsApp.
function enriquecer(nodo, crudo) {
  const partes = crudo.split(/(https?:\/\/[^\s]+)/g);
  for (const parte of partes) {
    if (/^https?:\/\//.test(parte)) {
      const a = document.createElement("a");
      a.href = parte;
      a.textContent = parte;
      a.target = "_blank";
      a.rel = "noopener noreferrer";
      nodo.appendChild(a);
      continue;
    }
    const trozos = parte.split(/(\*[^*\n]+\*|_[^_\n]+_)/g);
    for (const t of trozos) {
      if (/^\*[^*\n]+\*$/.test(t)) {
        const b = document.createElement("strong");
        b.textContent = t.slice(1, -1);
        nodo.appendChild(b);
      } else if (/^_[^_\n]+_$/.test(t)) {
        const i = document.createElement("em");
        i.textContent = t.slice(1, -1);
        nodo.appendChild(i);
      } else if (t) {
        nodo.appendChild(document.createTextNode(t));
      }
    }
  }
}

function pintar(item) {
  $("vacio")?.remove();
  let nodo;
  if (item.de === "cliente" || item.de === "bot") {
    nodo = document.createElement("div");
    nodo.className = "burbuja " + item.de;
    if (item.foto) {
      const img = document.createElement("img");
      img.className = "foto";
      img.src = item.foto;
      img.alt = "Foto que mandó el cliente";
      nodo.appendChild(img);
    }
    if (item.marca) {
      const m = document.createElement("div");
      m.className = "marca";
      m.textContent = item.marca;
      nodo.appendChild(m);
    }
    if (item.texto) {
      const cuerpo = document.createElement("span");
      enriquecer(cuerpo, item.texto);
      nodo.appendChild(cuerpo);
    }
    const h = document.createElement("span");
    h.className = "hora";
    h.textContent = item.hora || "";
    nodo.appendChild(h);
  } else if (item.de === "detalle") {
    nodo = document.createElement("div");
    nodo.className = "detalle";
    for (const [k, v] of item.filas) {
      const s = document.createElement("span");
      const b = document.createElement("b");
      b.textContent = k + ": ";
      s.appendChild(b);
      s.appendChild(document.createTextNode(v));
      nodo.appendChild(s);
    }
  } else {
    nodo = document.createElement("div");
    nodo.className = "aviso" + (item.persona ? " persona" : "");
    nodo.textContent = item.texto;
    if (item.persona) {
      const b = document.createElement("button");
      b.textContent = "Devolver al bot";
      b.addEventListener("click", devolverAlBot);
      nodo.appendChild(document.createTextNode(" "));
      nodo.appendChild(b);
    }
  }
  chat.appendChild(nodo);
  chat.scrollTop = chat.scrollHeight;
}

function agregar(item) {
  historia.push(item);
  pintar(item);
  guardar();
}

function pintarVacio() {
  chat.textContent = "";
  const v = document.createElement("div");
  v.className = "vacio";
  v.id = "vacio";
  v.innerHTML = "<h2>Escribile como un cliente</h2><p>Es el bot de verdad, con los precios, el stock y los horarios cargados. Arma el carrito como con un cliente, pero no crea presupuestos ni pedidos, no avisa a nadie y no sale nada por WhatsApp.</p>";
  const e = document.createElement("div");
  e.className = "ejemplos";
  for (const x of EJEMPLOS) {
    const b = document.createElement("button");
    b.className = "chip";
    b.textContent = x;
    b.addEventListener("click", () => mandar(x));
    e.appendChild(b);
  }
  v.appendChild(e);
  chat.appendChild(v);
}

// La ráfaga: como en WhatsApp, el bot espera un momento por si sigue
// escribiendo y contesta todo junto.
let nodoRafaga = null;
function mostrarRafaga() {
  quitarRafaga();
  nodoRafaga = document.createElement("div");
  nodoRafaga.className = "rafaga";
  nodoRafaga.appendChild(document.createTextNode("El bot espera por si seguís escribiendo…"));
  const b = document.createElement("button");
  b.textContent = "Contestar ya";
  b.addEventListener("click", () => { clearTimeout(temporizador); despachar(); });
  nodoRafaga.appendChild(b);
  chat.appendChild(nodoRafaga);
  chat.scrollTop = chat.scrollHeight;
}
function quitarRafaga() {
  nodoRafaga?.remove();
  nodoRafaga = null;
}

function encolar(mensaje) {
  pendientes.push(mensaje);
  clearTimeout(temporizador);
  if (!$("esperarRafaga").checked) {
    despachar();
    return;
  }
  mostrarRafaga();
  temporizador = setTimeout(despachar, ESPERA_RAFAGA);
}

function mandar(t) {
  t = t.trim();
  if (!t) return;
  agregar({ de: "cliente", texto: t, hora: horaMostrada() });
  encolar(t);
}

function horaPedida() {
  return $("hora").value || "";
}

// horaMostrada: la del cliente simulado, o la de ahora.
function horaMostrada() {
  const v = horaPedida();
  const d = v ? new Date(v) : new Date();
  return v ? d.toLocaleDateString("es-AR", { day: "2-digit", month: "2-digit" }) + " " + horaCorta(d) : horaCorta(d);
}

let nodoEscribiendo = null;
async function despachar() {
  quitarRafaga();
  if (esperando || pendientes.length === 0) return;
  const mensajes = pendientes;
  pendientes = [];
  esperando = true;
  nodoEscribiendo = document.createElement("div");
  nodoEscribiendo.className = "escribiendo";
  nodoEscribiendo.setAttribute("aria-label", "El bot está escribiendo");
  nodoEscribiendo.innerHTML = "<i></i><i></i><i></i>";
  chat.appendChild(nodoEscribiendo);
  chat.scrollTop = chat.scrollHeight;
  try {
    const r = await fetch("turno", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ mensajes, memoria, ahora: horaPedida(), pedido: $("pedidoEjemplo").value }),
    });
    const d = await r.json();
    nodoEscribiendo.remove();
    if (d.error) {
      agregar({ de: "aviso", texto: d.error });
      pendientes = mensajes.concat(pendientes);
      return;
    }
    memoria = d.memoria;
    const hora = horaPedida() ? d.hora : horaCorta(new Date());
    for (const t of d.textos || []) {
      agregar({ de: "bot", texto: t, hora });
    }
    const filas = [];
    if (d.entendio?.length) filas.push(["Entendió", d.entendio.filter(Boolean).join(" · ") || "—"]);
    if (d.presupuesto) {
      const p = d.presupuesto;
      filas.push(["Presupuesto", `${p.cantidad} × ${p.descripcion}${p.fraccion ? " (" + p.fraccion + ")" : ""}`]);
    }
    if (d.carrito?.length) filas.push(["Carrito", d.carrito.join(" · ")]);
    if (d.pedido) filas.push(["Pedido", d.pedido]);
    if (d.motivo) filas.push(["Para la persona", d.motivo]);
    if (d.calla) filas.push(["Bot", "callado: la conversación ya la tiene una persona"]);
    else if (!(d.textos || []).length) filas.push(["Bot", "no contesta (no hace falta)"]);
    if (filas.length) agregar({ de: "detalle", filas });
    if (d.derivo && !d.calla) {
      agregar({ de: "aviso", persona: true, texto: "Pasó a una persona del mostrador: desde acá el bot no contesta más esta conversación." });
    }
  } catch (_) {
    nodoEscribiendo?.remove();
    agregar({ de: "aviso", texto: "No hay conexión con el bot. Probá de nuevo." });
    pendientes = mensajes.concat(pendientes);
  } finally {
    esperando = false;
    if (pendientes.length) encolar(pendientes.pop());
  }
}

function devolverAlBot() {
  if (memoria) memoria.derivada = false;
  agregar({ de: "aviso", texto: "Devuelta al bot: vuelve a contestar." });
}

function reiniciar() {
  memoria = null;
  historia = [];
  pendientes = [];
  clearTimeout(temporizador);
  guardar();
  pintarVacio();
}

// La caja de texto crece con lo escrito; con texto, el botón es enviar.
function ajustarCaja() {
  texto.style.height = "auto";
  texto.style.height = Math.min(texto.scrollHeight, 140) + "px";
  const hay = texto.value.trim() !== "";
  $("enviar").classList.toggle("oculto", !hay);
  $("microfono").classList.toggle("oculto", hay);
}
texto.addEventListener("input", ajustarCaja);
texto.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    enviarCaja();
  }
});
function enviarCaja() {
  const t = texto.value;
  texto.value = "";
  ajustarCaja();
  mandar(t);
  texto.focus();
}
$("enviar").addEventListener("click", enviarCaja);

// La foto: se ve acá, y al bot le llega como en WhatsApp, una imagen con
// lo escrito como epígrafe.
$("adjuntar").addEventListener("click", () => $("archivo").click());
$("archivo").addEventListener("change", () => {
  const f = $("archivo").files?.[0];
  $("archivo").value = "";
  if (!f) return;
  const lector = new FileReader();
  lector.onload = () => {
    const epigrafe = texto.value.trim();
    texto.value = "";
    ajustarCaja();
    // Una miniatura chica, para que entre en lo guardado.
    const img = new Image();
    img.onload = () => {
      const lado = 360;
      const k = Math.min(1, lado / Math.max(img.width, img.height));
      const c = document.createElement("canvas");
      c.width = Math.round(img.width * k);
      c.height = Math.round(img.height * k);
      c.getContext("2d").drawImage(img, 0, 0, c.width, c.height);
      agregar({ de: "cliente", foto: c.toDataURL("image/jpeg", 0.7), texto: epigrafe, hora: horaMostrada() });
      encolar(("[imagen] " + epigrafe).trim());
    };
    img.src = lector.result;
  };
  lector.readAsDataURL(f);
});

// El audio: se graba acá, lo transcribe el whisper del servidor (el mismo de
// los audios de WhatsApp) y al bot le llega lo que entendió.
let grabador = null;
let trozos = [];
let inicioGrabacion = 0;
let reloj = null;
async function alternarGrabacion() {
  if (grabador && grabador.state === "recording") {
    grabador.stop();
    return;
  }
  if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
    agregar({ de: "aviso", texto: "Este navegador no deja grabar audio." });
    return;
  }
  let flujo;
  try {
    flujo = await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch (_) {
    agregar({ de: "aviso", texto: "Sin permiso para usar el micrófono." });
    return;
  }
  trozos = [];
  // Hasta 30 s y a 32 kbps: el servidor no transcribe más largos.
  try {
    grabador = new MediaRecorder(flujo, { audioBitsPerSecond: 32000 });
  } catch (_) {
    grabador = new MediaRecorder(flujo);
  }
  grabador.ondataavailable = (e) => { if (e.data.size) trozos.push(e.data); };
  grabador.onstop = async () => {
    flujo.getTracks().forEach((t) => t.stop());
    clearInterval(reloj);
    $("microfono").classList.remove("grabando");
    $("microfono").setAttribute("aria-label", "Grabar un audio");
    $("estadoGrabacion").classList.add("oculto");
    texto.classList.remove("oculto");
    const segundos = Math.round((Date.now() - inicioGrabacion) / 1000);
    if (segundos < 1) return;
    const tipo = grabador.mimeType || "audio/webm";
    const blob = new Blob(trozos, { type: tipo });
    const item = { de: "cliente", marca: `🎤 Audio de ${segundos} s · transcribiendo…`, hora: horaMostrada() };
    agregar(item);
    let dicho = "";
    try {
      const r = await fetch("audio", { method: "POST", headers: { "Content-Type": tipo.split(";")[0] }, body: blob });
      const d = await r.json();
      if (d.texto) dicho = d.texto;
      else if (d.error && d.error !== "sin-whisper") agregar({ de: "aviso", texto: d.error });
    } catch (_) { /* sin whisper: el bot pide que lo escriba, como en WhatsApp */ }
    item.marca = `🎤 Audio de ${segundos} s`;
    item.texto = dicho ? `«${dicho}»` : "";
    chat.textContent = "";
    historia.forEach(pintar);
    guardar();
    encolar(("[audio] " + dicho).trim());
  };
  grabador.start();
  inicioGrabacion = Date.now();
  $("microfono").classList.add("grabando");
  $("microfono").setAttribute("aria-label", "Terminar el audio y mandarlo");
  texto.classList.add("oculto");
  $("estadoGrabacion").classList.remove("oculto");
  reloj = setInterval(() => {
    const s = Math.floor((Date.now() - inicioGrabacion) / 1000);
    $("estadoGrabacion").textContent = `Grabando… ${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")} · tocá para mandar`;
    if (s >= 30) grabador.stop();
  }, 250);
}
$("microfono").addEventListener("click", alternarGrabacion);

// Los ajustes: la hora del cliente (para probar de noche, el sábado o un
// feriado), ver qué entendió y juntar los mensajes seguidos.
function aLocal(d) {
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}
function ponerHora(v) {
  $("hora").value = v;
  $("subtitulo").textContent = v
    ? "Probando como si fuera el " + new Date(v).toLocaleString("es-AR", { weekday: "long", day: "numeric", month: "numeric", hour: "2-digit", minute: "2-digit" })
    : "Maderera Juan B. Justo · catálogo real · no se manda nada";
}
$("hora").addEventListener("change", () => ponerHora($("hora").value));
$("horaAhora").addEventListener("click", () => ponerHora(""));
$("horaNoche").addEventListener("click", () => { const d = new Date(); d.setHours(21, 0, 0, 0); ponerHora(aLocal(d)); });
$("horaSabado").addEventListener("click", () => {
  const d = new Date();
  d.setDate(d.getDate() + ((6 - d.getDay() + 7) % 7));
  d.setHours(11, 0, 0, 0);
  ponerHora(aLocal(d));
});
$("horaDomingo").addEventListener("click", () => {
  const d = new Date();
  d.setDate(d.getDate() + ((7 - d.getDay()) % 7));
  d.setHours(10, 0, 0, 0);
  ponerHora(aLocal(d));
});
$("verDetalle").addEventListener("change", () => $("app").classList.toggle("sin-detalle", !$("verDetalle").checked));
$("reiniciar").addEventListener("click", reiniciar);
$("botonAjustes").addEventListener("click", () => {
  const abierto = $("ajustes").classList.toggle("abierto");
  $("botonAjustes").setAttribute("aria-expanded", String(abierto));
});

cargar();
if (historia.length) {
  chat.textContent = "";
  historia.forEach(pintar);
} else {
  pintarVacio();
}
ajustarCaja();
