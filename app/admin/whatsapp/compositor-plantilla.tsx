"use client";

import { useActionState, useMemo, useState } from "react";
import { AlertCircle, CheckCircle2, Loader2, Send, Smartphone, X } from "lucide-react";
import { enviarPlantilla, type EstadoWhatsapp } from "./actions";
import { ConfirmarTope } from "./confirmar-tope";
import { enlaceWaMe } from "@/lib/whatsapp/aviso-manual";
import { camposFaltantes, nombreParaMostrar, sugerirValores, vistaPrevia } from "@/lib/whatsapp/plantillas";
import type { PlantillaDisponible } from "@/lib/dal/admin/whatsapp";
import type { DocumentoListado } from "@/lib/dal/admin/whatsapp";
import { primerNombre } from "@/lib/formato";
import { nombreDeSaludo } from "@/lib/whatsapp/saludo";

const estadoInicial: EstadoWhatsapp = {};

/** Cómo se llama cada dato en pantalla, para las plantillas con nombres. */
const ETIQUETAS: Record<string, string> = {
  nombre: "Nombre",
  pedido: "N.º de pedido",
  sucursal: "Sucursal",
  horario: "Horario",
  presupuesto: "N.º de presupuesto",
  total: "Total",
  vence: "Vence el",
  documento: "Qué se manda",
  importe: "Importe",
  recibo: "N.º de recibo",
  saldo: "Saldo",
  cheque: "Cheque",
  motivo: "Motivo",
  fecha: "Fecha",
  corte: "N.º de corte",
};

/**
 * Envío de una plantilla aprobada.
 *
 * Se muestra el texto final ya armado, con los datos puestos, antes de mandar.
 * Fuera de la ventana de 24 h es la única forma de escribirle a alguien, cada
 * envío se cobra, y el texto no se puede corregir después: mandar a ciegas
 * «Hola {{nombre}}» es un error caro y visible para el cliente.
 *
 * Los datos vienen precargados con lo que ya se sabe —el nombre, el pedido, la
 * sucursal, el saldo— porque tipearlos a mano es donde aparecen los errores.
 */
export function CompositorPlantilla({
  conversacionId,
  nombre,
  plantillas,
  conocidos,
  documentos,
  ventanaAbierta,
  escribio = true,
  onCerrar,
  waId = null,
  amplio = false,
}: {
  conversacionId: string;
  nombre: string;
  /** El número del cliente, para mandarlo desde el teléfono. Null si no se conoce. */
  waId?: string | null;
  plantillas: PlantillaDisponible[];
  conocidos: Record<string, string>;
  documentos: DocumentoListado[];
  ventanaAbierta: boolean;
  /** El cliente escribió alguna vez: si no, la ventana nunca se abrió. */
  escribio?: boolean;
  /** Null cuando no hay alternativa: fuera de la ventana no se puede escribir libre. */
  onCerrar: (() => void) | null;
  /** La conversación no tiene mensajes: el compositor puede ocupar más. */
  amplio?: boolean;
}) {
  const [estado, accion, enviando] = useActionState(enviarPlantilla, estadoInicial);

  // La que más se usa para retomar va primero cuando la ventana está cerrada.
  const inicial =
    (!ventanaAbierta && plantillas.find((p) => p.nombre === "retomar_conversacion")?.nombre) || plantillas[0]?.nombre || "";
  const [elegida, setElegida] = useState(inicial);
  const plantilla = plantillas.find((p) => p.nombre === elegida);

  const sugeridos = useMemo(
    () => ({ nombre: nombre === "Sin identificar" ? "" : nombreDeSaludo(nombre, primerNombre), ...conocidos }),
    [nombre, conocidos],
  );

  // Lo que la persona corrigió a mano, por campo; el resto sale de lo sugerido.
  const [editados, setEditados] = useState<Record<string, string>>({});
  const [documento, setDocumento] = useState("");

  // Elegido el PDF, ya se sabe cómo nombrarlo en el texto, y lo que trae
  // (el número, el total y el vencimiento del presupuesto: M4-027).
  const elegidoDoc = documentos.find((d) => `${d.tipo}:${d.id}` === documento);
  const descripcion = elegidoDoc?.descripcion;
  // Los datos de una plantilla en particular («cheque_rechazado:importe»):
  // el último cheque rechazado de la ficha, sin pisar el importe de otras.
  const propios = Object.fromEntries(
    Object.entries(conocidos)
      .filter(([k]) => k.startsWith(`${elegida}:`))
      .map(([k, v]) => [k.slice(elegida.length + 1), v]),
  );
  const conDocumento = {
    ...sugeridos,
    ...propios,
    ...(elegidoDoc?.datos ?? {}),
    ...(descripcion ? { documento: descripcion } : {}),
  };
  const valores = plantilla ? { ...sugerirValores(plantilla, conDocumento), ...editados } : {};
  const faltan = plantilla ? camposFaltantes(plantilla, valores) : [];
  const faltaDocumento = plantilla?.encabezadoMedia === "document" && !documento;
  const texto = plantilla ? vistaPrevia(plantilla, valores) : "";
  const gratis = waId && texto ? enlaceWaMe(`+${waId}`, texto) : null;
  const pdfs = documentos;

  // En el teléfono, la mitad del alto como mucho: con dos tercios quedaban
  // unos 90 px de conversación (H048). Lo que no entra se desplaza adentro y
  // «Enviar» queda pegado abajo, siempre a mano.
  return (
    <form
      action={accion}
      className={`overflow-y-auto border-t bg-muted/30 p-3 pb-0 ${amplio ? "max-h-[85%]" : "max-h-[50%] sm:max-h-[65%]"}`}
    >
      <input type="hidden" name="conversacionId" value={conversacionId} />
      <input type="hidden" name="plantilla" value={elegida} />
      <input type="hidden" name="idioma" value={plantilla?.idioma ?? ""} />
      <input type="hidden" name="documento" value={documento} />
      {plantilla?.campos
        .filter((c) => c.marcador !== "media")
        .map((c) => <input key={c.clave} type="hidden" name={`v:${c.clave}`} value={valores[c.clave] ?? ""} />)}

      {/* Con la ventana cerrada, el porqué hace de título: «Mensaje
          preparado» arriba de «solo se puede mandar un mensaje preparado»
          era un renglón repetido. */}
      <div className="mb-2.5 flex items-center justify-between gap-3">
        {ventanaAbierta ? (
          <h3 className="text-base font-medium">Mensaje preparado</h3>
        ) : (
          <h3 className="estado-espera w-full rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-sm font-normal text-[var(--estado-tinta)]">
            {/* Cuando conteste, se vuelve a poder escribir libremente. */}
            {escribio
              ? "Pasaron más de 24 horas: solo se puede mandar un mensaje preparado."
              : "Todavía no te escribió: el primer mensaje tiene que ser uno preparado."}
          </h3>
        )}
        {onCerrar && (
          <button
            type="button"
            onClick={onCerrar}
            className="inline-flex h-9 w-9 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            aria-label="Volver a escribir libremente"
          >
            <X className="h-5 w-5" />
          </button>
        )}
      </div>

      {plantillas.length === 0 ? (
        <p className="estado-espera mb-3 rounded-lg bg-[var(--estado-fondo)] px-3 py-2.5 text-base text-[var(--estado-tinta)]">
          {/* Se cargan en Meta, se espera la aprobación y se sincronizan desde la configuración. */}
          No hay mensajes preparados aprobados.
        </p>
      ) : (
        <div className="space-y-2.5">
          <select
            value={elegida}
            onChange={(e) => {
              setElegida(e.target.value);
              setEditados({});
              setDocumento("");
            }}
            className="h-11 w-full rounded-lg border bg-background px-2.5 text-base sm:h-10"
            aria-label="Elegir el mensaje preparado"
          >
            {plantillas.map((p) => (
              <option key={`${p.nombre}-${p.idioma}`} value={p.nombre}>
                {nombreParaMostrar(p.nombre)}
                {p.uso ? ` — ${p.uso}` : ""}
              </option>
            ))}
          </select>

          {/* El documento primero: es lo que se viene a mandar, y abajo
              quedaba escondido detrás de «Enviar» a 375 px (M2S4-074). */}
          {plantilla?.encabezadoMedia === "document" && (
            <label className="block">
              <span className="text-sm text-muted-foreground">Documento que va pegado</span>
              <select
                value={documento}
                onChange={(e) => {
                  setDocumento(e.target.value);
                  // Los datos del PDF nuevo mandan sobre lo tipeado para el anterior.
                  setEditados({});
                }}
                className="mt-0.5 h-11 w-full rounded-lg border bg-background px-2.5 text-base sm:h-10"
              >
                <option value="">{pdfs.length ? "Elegí el PDF" : "La conversación no tiene ficha: no hay documentos"}</option>
                {pdfs.map((d) => (
                  <option key={`${d.tipo}:${d.id}`} value={`${d.tipo}:${d.id}`}>
                    {d.titulo} — {d.detalle}
                  </option>
                ))}
              </select>
            </label>
          )}

          {plantilla && plantilla.campos.some((c) => c.marcador !== "media") && (
            <div className="grid gap-2 sm:grid-cols-2">
              {plantilla.campos
                .filter((c) => c.marcador !== "media")
                .map((c) => {
                  const etiqueta = ETIQUETAS[c.marcador] ?? (c.donde === "boton" ? "Enlace del botón" : `Dato ${c.marcador}`);
                  // Las fechas, con su campo: el texto libre salía «13122026»
                  // en el mensaje (M4-027). Al cliente le llega 13/12/2026.
                  const esFecha = c.marcador === "vence" || c.marcador === "fecha";
                  return (
                    <label key={c.clave} className="block">
                      <span className="text-sm text-muted-foreground">{etiqueta}</span>
                      <input
                        type={esFecha ? "date" : "text"}
                        value={esFecha ? fechaISO(valores[c.clave] ?? "") : (valores[c.clave] ?? "")}
                        onChange={(e) =>
                          setEditados((previos) => ({
                            ...previos,
                            [c.clave]: esFecha ? fechaArgentina(e.target.value) : e.target.value,
                          }))
                        }
                        placeholder={c.ejemplo ?? ""}
                        maxLength={200}
                        className={`mt-0.5 h-10 w-full rounded-lg border bg-background px-2.5 text-base ${
                          faltan.some((f) => f.clave === c.clave) ? "border-[var(--estado-tinta)]" : ""
                        }`}
                      />
                    </label>
                  );
                })}
            </div>
          )}

          <p className="whitespace-pre-wrap rounded-lg bg-brand-green/10 px-3.5 py-2.5 text-base" aria-label="Así lo va a leer">
            {texto}
          </p>

          {estado.error && (
            <p role="alert" className="estado-problema flex items-start gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base text-[var(--estado-tinta)]">
              <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" />
              {estado.error}
            </p>
          )}
          {estado.requiereConfirmacionTope && <ConfirmarTope gratis={gratis} />}
          {estado.ok && (
            <p role="status" className="flex items-center gap-2 text-base text-saldo-favor">
              <CheckCircle2 className="h-5 w-5" />
              {estado.ok}
            </p>
          )}

          {/* La acción principal y, al lado, el mismo texto desde la app del
              teléfono: ahí no hay ventana de 24 h ni plantilla que aprobar, y
              no se cobra. */}
          <div className="sticky bottom-0 -mx-3 flex flex-wrap items-center gap-2 bg-[color-mix(in_oklab,var(--muted)_30%,var(--card))] px-3 py-2.5">
            <button
              type="submit"
              disabled={enviando || faltan.length > 0 || faltaDocumento || !plantilla}
              className="inline-flex h-11 items-center gap-2 rounded-lg bg-verde-whatsapp px-4 text-base font-medium text-white transition-colors hover:bg-brand-green/90 disabled:opacity-50"
            >
              {enviando ? <Loader2 className="h-5 w-5 animate-spin" /> : <Send className="h-5 w-5" />}
              {faltan.length > 0 ? "Faltan datos" : faltaDocumento ? "Elegí el documento" : "Enviar"}
              {faltan.length === 0 && !faltaDocumento && (
                <span className="text-sm font-normal text-white/85">se cobra</span>
              )}
            </button>
            {gratis && !estado.requiereConfirmacionTope && (
              <a
                href={gratis}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex h-11 shrink-0 items-center gap-1.5 rounded-lg border border-brand-green/40 px-3 text-base font-medium text-brand-green transition-colors hover:bg-brand-green/10"
              >
                <Smartphone className="h-5 w-5" />
                Teléfono
                <span className="text-sm font-normal">gratis</span>
              </a>
            )}
          </div>
        </div>
      )}
    </form>
  );
}

/** «13/12/2026» → «2026-12-13», para el campo de fecha. */
function fechaISO(argentina: string): string {
  const m = /^(\d{1,2})\/(\d{1,2})\/(\d{4})$/.exec(argentina.trim());
  return m ? `${m[3]}-${m[2].padStart(2, "0")}-${m[1].padStart(2, "0")}` : "";
}

/** «2026-12-13» → «13/12/2026», como lo lee el cliente. */
function fechaArgentina(iso: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  return m ? `${m[3]}/${m[2]}/${m[1]}` : "";
}
