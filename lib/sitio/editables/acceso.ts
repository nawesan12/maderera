import type { CampoEditable, PaginaEditable } from "./tipos";

/**
 * Ingresar, crear la cuenta y entrar con el link del correo (20/12/2026:
 * «control total de todo»). Los avisos de error los arma la API (una clave
 * que no coincide, un correo ya usado) y no se tocan desde acá.
 */

function c(clave: string, etiqueta: string, porDefecto: string, ayuda?: string): CampoEditable {
  return ayuda ? { clave, etiqueta, porDefecto, ayuda } : { clave, etiqueta, porDefecto };
}

export const ACCESO = {
  volver: c("acceso.volver", "Enlace para volver al sitio", "Volver al sitio"),
  logo: c("acceso.logo.imagen", "Ícono al lado del título", "/cropped-icon-180x180.png"),
  pestanaIngresar: c("acceso.pestana.ingresar", "Pestaña «Ingresar»", "Ingresar"),
  pestanaRegistro: c("acceso.pestana.registro", "Pestaña «Crear cuenta»", "Crear cuenta"),
} satisfies Record<string, CampoEditable>;

export const INGRESO = {
  titulo: c("ingresar.titulo", "Título", "Entrá a tu cuenta"),
  bajada: c("ingresar.bajada", "Debajo del título", "Para seguir pedidos, presupuestos y tu cuenta corriente."),
  correo: c("ingresar.correo", "Campo correo", "Correo electrónico"),
  clave: c("ingresar.clave", "Campo contraseña", "Contraseña"),
  olvido: c("ingresar.olvido", "¿Te la olvidaste?", "¿Te la olvidaste?"),
  boton: c("ingresar.boton", "Botón", "Ingresar"),
  ingresando: c("ingresar.ingresando", "Mientras entra", "Ingresando…"),
  link: c("ingresar.link", "Botón del link al correo", "Entrar con un link al correo"),
  linkCorreo: c("ingresar.link.correo", "Campo del link", "Tu correo"),
  linkMandar: c("ingresar.link.mandar", "Botón para mandar el link", "Mandar"),
  linkEnviado: c("ingresar.link.enviado", "Después de mandarlo", "Si ese correo tiene cuenta, te llega un link para entrar. Vence en 15 minutos."),
  linkPersonal: c(
    "ingresar.link.personal",
    "Aviso al personal",
    "Si trabajás en la maderera, el link no te llega: pedile a quien administra el panel que te blanquee la contraseña.",
  ),
  sinCuenta: c("ingresar.sin-cuenta", "Para quien no tiene cuenta", "¿Todavía no tenés cuenta?"),
  crearla: c("ingresar.crearla", "Enlace para crearla", "Creala en un minuto"),
  problemas: c("ingresar.problemas", "Problemas para entrar", "¿Problemas para entrar? Escribinos al"),
  problemasWhatsapp: c("ingresar.problemas.whatsapp", "Enlace de WhatsApp", "WhatsApp de Casa Central"),
  pestana: c("ingresar.seo.titulo", "Título en la pestaña", "Ingresar"),
  descripcion: c(
    "ingresar.seo.descripcion.parrafo",
    "Descripción",
    "Entrá a tu cuenta de Maderera Juan B. Justo para ver tus pedidos, presupuestos y cuenta corriente.",
  ),
} satisfies Record<string, CampoEditable>;

export const REGISTRO = {
  marca: c("registro.marca", "Arriba del título grande", "Desde 1981 en Mar del Plata"),
  lema: c("registro.lema", "Título grande", "Tu obra, ordenada en un solo lugar"),
  ventaja1: c("registro.ventaja1.titulo", "Ventaja 1: título", "Seguí tu pedido"),
  ventaja1Texto: c("registro.ventaja1.texto", "Ventaja 1: texto", "Mirá en qué anda sin llamar por teléfono, desde que entra hasta que lo retirás."),
  ventaja2: c("registro.ventaja2.titulo", "Ventaja 2: título", "Tus presupuestos, guardados"),
  ventaja2Texto: c("registro.ventaja2.texto", "Ventaja 2: texto", "Los aceptás desde acá y pasan a pedido con los precios que te pasamos."),
  ventaja3: c("registro.ventaja3.titulo", "Ventaja 3: título", "Tu cuenta corriente"),
  ventaja3Texto: c("registro.ventaja3.texto", "Ventaja 3: texto", "El saldo y cada movimiento, con el detalle de dónde salió cada cifra."),
  ventaja4: c("registro.ventaja4.titulo", "Ventaja 4: título", "Direcciones de obra"),
  ventaja4Texto: c("registro.ventaja4.texto", "Ventaja 4: texto", "Se guardan una vez y no las volvés a tipear en cada compra."),
  pie: c("registro.pie", "Abajo de las ventajas", "Casa Central y Aserradero · Marca propia Moldava"),
  mostrarVentajas: c("registro.ventajas.mostrar", "Mostrar la columna de ventajas (computadora)", "si"),
  titulo: c("registro.titulo", "Título", "Creá tu cuenta"),
  bajada: c("registro.bajada", "Debajo del título", "Con la cuenta web seguís tus pedidos y presupuestos."),
  nombre: c("registro.nombre", "Campo nombre", "Nombre y apellido"),
  correo: c("registro.correo", "Campo correo", "Correo electrónico"),
  telefono: c("registro.telefono", "Campo teléfono", "Teléfono"),
  telefonoAyuda: c("registro.telefono-ayuda", "Debajo del teléfono", "Lo usamos para avisarte cuando el pedido esté listo."),
  clave: c("registro.clave", "Campo contraseña", "Contraseña"),
  repetir: c("registro.repetir", "Campo repetir contraseña", "Repetir contraseña"),
  novedades: c("registro.novedades", "Casilla de novedades", "Quiero recibir novedades y promociones por correo"),
  boton: c("registro.boton", "Botón", "Crear mi cuenta"),
  creando: c("registro.creando", "Mientras la crea", "Creando la cuenta…"),
  yaTenes: c("registro.ya-tenes", "Para quien ya tiene cuenta", "¿Ya tenés cuenta?"),
  ingresa: c("registro.ingresa", "Enlace para ingresar", "Ingresá"),
  cuentaCorriente: c("registro.cuenta-corriente", "Abajo: a cuenta corriente", "¿Comprás a cuenta corriente?"),
  escribinos: c("registro.escribinos", "Abajo: enlace de WhatsApp", "Escribinos"),
  vinculamos: c("registro.vinculamos", "Abajo: después del enlace", "y vinculamos tu cuenta del mostrador."),
  pestana: c("registro.seo.titulo", "Título en la pestaña", "Crear cuenta"),
  descripcion: c(
    "registro.seo.descripcion.parrafo",
    "Descripción",
    "Creá tu cuenta para seguir tus pedidos, ver tus presupuestos y tu cuenta corriente en Maderera Juan B. Justo.",
  ),
} satisfies Record<string, CampoEditable>;

export const LINK_DEL_CORREO = {
  titulo: c("entrar.titulo", "Título", "Entrá a tu cuenta"),
  boton: c("entrar.boton", "Botón", "Entrar"),
  otroLink: c("entrar.otro-link", "Si el link venció", "Pedir un link nuevo"),
  claveTitulo: c("entrar.clave.titulo", "Elegir contraseña: título", "Elegí tu contraseña"),
  clave: c("entrar.clave.campo", "Elegir contraseña: campo", "Contraseña"),
  claveAyuda: c("entrar.clave.ayuda", "Elegir contraseña: debajo", "8 caracteres o más."),
  claveBoton: c("entrar.clave.boton", "Elegir contraseña: botón", "Guardar y entrar"),
} satisfies Record<string, CampoEditable>;

export const PAGINA_ACCESO: PaginaEditable = {
  id: "acceso",
  titulo: "Ingresar y crear cuenta",
  ruta: "/ingresar",
  secciones: [
    { id: "comun", titulo: "Lo de las dos pantallas", campos: Object.values(ACCESO) },
    { id: "ingresar", titulo: "Ingresar", campos: Object.values(INGRESO) },
    { id: "registro", titulo: "Crear cuenta", campos: Object.values(REGISTRO), ruta: "/registro" },
    { id: "link", titulo: "El link del correo", campos: Object.values(LINK_DEL_CORREO) },
  ],
};
