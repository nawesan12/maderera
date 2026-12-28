"use client";

import { useCallback } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { EditorDeBloques } from "@/components/bloques/editor";
import type { Bloque, FotoDisponible } from "@/lib/bloques/bloques";
import { prepararImagen } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { guardarCronica, subirFotoDeEvento } from "./actions";

/**
 * La crónica de un evento: el editor de bloques genérico, con lo de este
 * evento (guardar en su crónica y subir a su galería).
 */
export function CronicaDelEvento({
  eventId,
  titulo,
  inicial,
  fotos,
  sinPublicar,
}: {
  eventId: string;
  titulo: string;
  inicial: Bloque[];
  fotos: FotoDisponible[];
  sinPublicar: boolean;
}) {
  const router = useRouter();

  const conVersion = useCallback(async <T,>(fn: () => Promise<T>, siFalla: T): Promise<T> => {
    try {
      return await fn();
    } catch (e) {
      if (esVersionVieja(e)) {
        toast.message("Hay una versión nueva del panel. Recargando…");
        recargarUnaVez();
      }
      return siFalla;
    }
  }, []);

  const guardar = useCallback(
    async (bloques: Bloque[], publicar: boolean) => {
      const r = await conVersion(() => guardarCronica(eventId, bloques, publicar), {
        error: "No se pudo guardar. Revisá la conexión.",
      } as Awaited<ReturnType<typeof guardarCronica>>);
      if (publicar && !r.error) router.refresh();
      return r;
    },
    [conVersion, eventId, router],
  );

  const subirFoto = useCallback(
    async (original: File) => {
      try {
        const archivo = await prepararImagen(original);
        const datos = new FormData();
        datos.set("archivo", archivo);
        datos.set("eventId", eventId);
        const r = await conVersion(() => subirFotoDeEvento(datos), { error: "No se pudo subir. Probá de nuevo." });
        return r.foto ? { foto: { url: r.foto.url, alt: r.foto.alt } } : { error: r.error };
      } catch {
        return { error: "No se pudo leer esa foto: probá con otra, en JPG o PNG." };
      }
    },
    [conVersion, eventId],
  );

  return (
    <EditorDeBloques
      inicial={inicial}
      fotos={fotos}
      guardar={guardar}
      subirFoto={subirFoto}
      sinPublicarInicial={sinPublicar}
      titulo={titulo}
      // La barra de arriba del panel mide 60 px (app/admin/layout.tsx).
      arriba={60}
    />
  );
}
