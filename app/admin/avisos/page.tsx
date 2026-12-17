import type { Metadata } from "next";
import Link from "next/link";
import { BellRing, Mail, MessageCircle, TriangleAlert } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { AvisosPush } from "@/components/admin/avisos-push";
import { fechaHora } from "@/lib/formato";
import {
  estadoCorreo,
  listarAvisosEmail,
  ultimosAvisosEnviados,
} from "@/lib/dal/admin/avisos";
import { FilaAvisoEmail } from "./fila";
import { Vacio } from "@/components/admin/vacio";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Avisos automáticos" };

const ESTADOS: Record<string, { texto: string; clase: string }> = {
  enviada: { texto: "Enviado", clase: "text-brand-green" },
  simulada: { texto: "Simulado", clase: "text-muted-foreground" },
  omitida: { texto: "Apagado", clase: "text-muted-foreground" },
  fallida: { texto: "Falló", clase: "text-destructive" },
};

/**
 * Los avisos automáticos al cliente, de los dos canales.
 *
 * El correo se configura entero acá. WhatsApp tiene su propia pantalla porque
 * necesita el nombre de una plantilla aprobada por Meta y la ventana de 24 h,
 * que no tienen equivalente en el correo; duplicar esa configuración en dos
 * lugares es la forma segura de que queden distintas.
 *
 * Lo que sí va junto es la bitácora: la pregunta que aparece cuando un cliente
 * dice que nunca le llegó nada no es "¿le mandamos el mail?", es "¿le
 * avisamos?".
 */
export default async function AvisosPage() {
  const [avisos, correo, enviados] = await Promise.all([
    listarAvisosEmail(),
    estadoCorreo(),
    ultimosAvisosEnviados(30),
  ]);

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Avisos automáticos"
      >
        <Link
          href="/admin/whatsapp/configuracion"
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <MessageCircle className="h-5 w-5" />
          Avisos de WhatsApp
        </Link>
      </EncabezadoPanel>

      {!correo.enVivo && (
        <section className="tarjeta-atencion flex flex-wrap items-start gap-x-4 gap-y-2 p-5">
          <TriangleAlert className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" />
          <div className="min-w-[18rem] flex-1">
            <h2 className="text-base font-medium">
              Los correos todavía no salen
            </h2>
            {/* Hasta entonces cada aviso se arma completo y queda abajo como
                simulado, para revisar los textos sin escribirle a nadie. */}
            <p className="mt-1 text-base text-muted-foreground">
              {correo.detalle} Quedan abajo como <strong>simulado</strong>.
            </p>
          </div>
        </section>
      )}

      {/* Los avisos que van para adentro, al teléfono de quien atiende.
          Todos los demás son para el cliente: éste es el que faltaba, y el que
          hace que una venta del sábado no se descubra el lunes. */}
      <section className="tarjeta p-5">
        <h2 className="flex items-center gap-2 text-base font-medium">
          <BellRing className="h-5 w-5 text-muted-foreground" />
          Avisos de venta en el teléfono
        </h2>
        {/* Cuando entra una compra por el sitio o se acredita un pago, el panel
            avisa como cualquier aplicación. Se activa por dispositivo. */}
        <p className="mt-1 text-base text-muted-foreground">
          En iPhone solo funciona con el panel{" "}
          <strong className="text-foreground">instalado</strong> desde el menú
          del navegador.
        </p>
        <div className="mt-3">
          <AvisosPush />
        </div>
      </section>

      <section className="tarjeta">
        <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
          <h2 className="flex items-center gap-2 text-base font-medium">
            <Mail className="h-5 w-5 text-muted-foreground" />
            Avisos por correo
          </h2>
          <p className="text-base text-muted-foreground">
            Salen desde{" "}
            <span className="tabular">{correo.remitente}</span>
          </p>
        </div>

        <ul className="divide-y">
          {avisos.map((aviso) => (
            <FilaAvisoEmail key={aviso.id} aviso={aviso} />
          ))}
        </ul>
      </section>

      <section className="tarjeta">
        <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
          <h2 className="text-base font-medium">Últimos avisos</h2>
        </div>

        {enviados.length === 0 ? (
          <Vacio
            icono={MessageCircle}
            titulo="Todavía no salió ningún aviso"
            // Se mandan solos cuando un pedido cambia de estado; acá quedan los que salieron, con su resultado.
          />
        ) : (
          <ul className="divide-y">
            {enviados.map((aviso) => {
              // El manual lo manda una persona desde su WhatsApp: el sistema
              // sabe que tocó «Avisar», no que salió. «Enviado» al lado de
              // los correos simulados hacía creer que había salido solo
              // (recorrido, M4-056).
              const estado =
                aviso.canal === "whatsapp_manual" && aviso.estado === "enviada"
                  ? { texto: "A mano", clase: "text-muted-foreground" }
                  : (ESTADOS[aviso.estado] ?? {
                      texto: aviso.estado,
                      clase: "text-muted-foreground",
                    });

              return (
                <li
                  key={aviso.id}
                  className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-5 py-3"
                >
                  <span className="tabular w-40 shrink-0 text-base text-muted-foreground">
                    {fechaHora.format(aviso.createdAt)}
                  </span>

                  <span className="inline-flex shrink-0 items-center gap-1.5 text-base text-muted-foreground">
                    {aviso.canal === "email" ? (
                      <Mail className="h-4 w-4" />
                    ) : (
                      <MessageCircle className="h-4 w-4" />
                    )}
                  </span>

                  <span className="min-w-[12rem] flex-1 text-base">
                    {aviso.asunto ?? aviso.evento}
                    <span className="block text-muted-foreground">
                      {aviso.destinatario}
                    </span>
                  </span>

                  <span className={`text-base ${estado.clase}`}>
                    {estado.texto}
                  </span>

                  {/* Lo anotado antes decía «Sin claves VAPID configuradas»:
                      es que los avisos al teléfono no están conectados, no
                      un error de quien mira, y va en gris. */}
                  {aviso.error && (
                    <span
                      className={`w-full text-base ${/VAPID|no están conectados/.test(aviso.error) ? "text-muted-foreground" : "text-destructive"}`}
                    >
                      {aviso.error.replace("Sin claves VAPID configuradas", "Los avisos al teléfono todavía no están conectados")}
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
