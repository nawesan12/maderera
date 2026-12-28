import { abrirBandeja, requireBandeja } from "@/lib/dal/admin/whatsapp";
import { Bandeja } from "./bandeja";
import { AvisoConexion } from "./aviso-conexion";
import { ajusteDelPanel } from "@/lib/dal/contenido";
import { api } from "@/lib/api/servidor";
import { FranjaDelBot } from "@/components/admin/resumen-del-bot";

/**
 * La bandeja, compartida por las dos formas de usarla.
 *
 * Dentro del panel convive con el resto del trabajo; en `/atencion` ocupa toda
 * la pantalla, para quien se dedica a contestar y tiene esa pestaña abierta
 * todo el día. Es la misma vista y los mismos datos: lo único que cambia es
 * cuánto alto tiene disponible.
 */
export async function VistaWhatsapp({
  chat,
  filtro,
  q,
  pantallaCompleta = false,
}: {
  chat?: string;
  filtro?: string;
  /** Lo escrito en el buscador: busca entre todas, también las resueltas. */
  q?: string;
  pantallaCompleta?: boolean;
}) {
  const usuario = await requireBandeja();
  // Todo en un pedido a la API de Go (backend/internal/whatsapp), que además
  // normaliza el filtro («cerradas» era el nombre viejo de «resueltas») y,
  // si la conversación abierta tenía mensajes sin leer, los pone en cero y le
  // avisa a WhatsApp (los dos tildes azules del lado del cliente). La
  // conversación abierta se elige por la URL, así el enlace a una charla
  // concreta se puede compartir entre el equipo y sobrevive a recargar.
  const [{ conversaciones, estado, plantillas, contadores, personal, gasto, mensajes, detalle, filtro: vista }, bot, resumen] = await Promise.all([
    abrirBandeja(filtro, chat, q),
    ajusteDelPanel("whatsapp_bot", "no"),
    // Qué hizo el bot hoy (la tarde de la dueña, tarea 10). Si no contesta,
    // la bandeja sigue sin la franja.
    (await api()).GET("/api/v1/admin/whatsapp/resumen-del-bot").then((r) => r.data ?? null, () => null),
  ]);

  return (
    <>
      {/* En pantalla completa el cartel va compacto: el alto que ocupa se le
          resta a los mensajes, que es lo que se vino a leer. En el teléfono,
          con una conversación abierta en demostración, ni eso: el renglón
          del simulador (el frasco, al pie del chat) ya dice que es de
          prueba, y el cartel era un renglón menos de mensajes (H048). */}
      {/* Un bloque que se esconde vacío, no «contents»: con «contents» el
          margen de abajo se perdía y el cartel quedaba pegado a la franja
          del bot. */}
      <div className={pantallaCompleta && detalle && estado.proveedor === "demo" ? "empty:hidden max-sm:hidden" : "empty:hidden"}>
        <AvisoConexion estado={estado} compacto={pantallaCompleta} esAdmin={usuario.staffRole === "admin"} />
      </div>

      {/* En pantalla completa no va: ahí el alto es de los mensajes. En el
          teléfono, con una conversación abierta, tampoco. */}
      {resumen?.botPrendido && !pantallaCompleta && (
        <div className={detalle ? "max-lg:hidden" : ""}>
          <FranjaDelBot resumen={resumen} />
        </div>
      )}

      <Bandeja
        conversaciones={conversaciones}
        detalle={detalle}
        filtro={vista}
        buscado={q?.trim() ?? ""}
        contadores={contadores}
        plantillas={plantillas}
        personal={personal}
        usuarioId={usuario.userId}
        modoDemo={estado.proveedor === "demo"}
        pantallaCompleta={pantallaCompleta}
        // Lo que va del mes en Meta, en dólares, es del admin: para quien
        // contesta era jerga (mes simulado).
        gasto={usuario.staffRole === "admin" ? gasto : null}
        mensajes={mensajes}
        botApagado={bot !== "si"}
        puedePrenderBot={usuario.staffRole === "admin"}
      />
    </>
  );
}
