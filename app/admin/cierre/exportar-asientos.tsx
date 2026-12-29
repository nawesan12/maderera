"use client";

import { useState } from "react";
import { Download, Loader2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

import { boton } from "@/components/ui/boton";
import { APAGADO_MIENTRAS, ARMANDO_EL_ARCHIVO, Descarga, useDescarga } from "@/components/admin/descarga";
/**
 * El botón que baja los asientos para el estudio.
 *
 * Cuando hay asientos que no cierran, **pregunta antes de bajar el archivo**.
 * Antes el cartel decía "no exportes hasta revisarlos" y el botón de al lado se
 * apretaba igual: una advertencia que no frena nada es una advertencia que se
 * aprende a ignorar. Tampoco se deshabilita, porque a veces el contador quiere
 * el archivo igual para mirarlo — pero que sea una decisión y no un descuido.
 *
 * Mientras Go lo arma, dice «Armando el archivo…» y no se toca dos veces
 * (`useDescarga`, como el resto de las descargas del cierre).
 */
export function ExportarAsientos({
  periodo,
  rotos,
  secundario = false,
}: {
  periodo: string;
  rotos: number;
  /** Con «Cerrar el mes» al lado, el principal es ese. */
  secundario?: boolean;
}) {
  const estilo = secundario ? "tarjeta-hundida rounded-xl" : "rounded-lg boton-accion";
  const [abierto, setAbierto] = useState(false);
  const { ocupado, bajar } = useDescarga();
  const href = `/admin/cierre/exportar?periodo=${periodo}`;

  if (rotos === 0) {
    // Con su Excel al lado (entrega A). Con asientos que no cierran, solo el
    // CSV y con el aviso: que nadie se lleve el archivo roto de un toque.
    return <Descarga href={href} texto="Asientos en CSV" clase={secundario ? "tarjeta-hundida" : "boton-accion"} />;
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        disabled={ocupado}
        aria-busy={ocupado || undefined}
        className={`inline-flex h-11 items-center gap-1.5 ${estilo} ${APAGADO_MIENTRAS} px-4 text-base font-medium transition-colors disabled:pointer-events-none disabled:opacity-60`}
      >
        {ocupado ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden /> : <Download className="h-4 w-4" />}
        <span aria-live="polite">{ocupado ? ARMANDO_EL_ARCHIVO : "Asientos en CSV"}</span>
      </button>

      <Dialog open={abierto} onOpenChange={setAbierto}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {rotos === 1
                ? "Hay un asiento que no cierra"
                : `Hay ${rotos} asientos que no cierran`}
            </DialogTitle>
            {/* Están listados más abajo en la pantalla, con la diferencia de cada uno. */}
            <DialogDescription className="text-base">
              El sistema del estudio rechaza el archivo entero.
            </DialogDescription>
          </DialogHeader>

          <div className="flex flex-wrap justify-end gap-2">
            <button
              type="button"
              onClick={() => setAbierto(false)}
              className={boton({ tono: "secundario", tamano: "grande" })}
            >
              Volver
            </button>
            <a
              href={href}
              onClick={(e) => {
                e.preventDefault();
                setAbierto(false);
                void bajar(href);
              }}
              className={boton({ tamano: "grande" })}
            >
              Bajar el archivo igual
            </a>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
