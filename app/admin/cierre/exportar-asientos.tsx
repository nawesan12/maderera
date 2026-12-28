"use client";

import { useState } from "react";
import { Download, FileSpreadsheet } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

import { boton } from "@/components/ui/boton";
/**
 * El botón que baja los asientos para el estudio.
 *
 * Cuando hay asientos que no cierran, **pregunta antes de bajar el archivo**.
 * Antes el cartel decía "no exportes hasta revisarlos" y el botón de al lado se
 * apretaba igual: una advertencia que no frena nada es una advertencia que se
 * aprende a ignorar. Tampoco se deshabilita, porque a veces el contador quiere
 * el archivo igual para mirarlo — pero que sea una decisión y no un descuido.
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
  const href = `/admin/cierre/exportar?periodo=${periodo}`;

  if (rotos === 0) {
    // Con su Excel al lado (entrega A). Con asientos que no cierran, solo el
    // CSV y con el aviso: que nadie se lleve el archivo roto de un toque.
    return (
      <span className="inline-flex">
        <a
          href={href}
          className={`inline-flex h-11 items-center gap-1.5 ${estilo} rounded-r-none px-4 text-base font-medium transition-colors`}
        >
          <Download className="h-4 w-4" />
          Asientos en CSV
        </a>
        <a
          href={`${href}&formato=xlsx`}
          aria-label="Asientos en Excel"
          className={`inline-flex h-11 items-center gap-1.5 ${estilo} rounded-l-none border-l border-linea px-3 text-base font-medium transition-colors`}
        >
          <FileSpreadsheet className="h-4 w-4" />
          Excel
        </a>
      </span>
    );
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className={`inline-flex h-11 items-center gap-1.5 ${estilo} px-4 text-base font-medium transition-colors`}
      >
        <Download className="h-4 w-4" />
        Asientos en CSV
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
              Mejor los reviso
            </button>
            <a
              href={href}
              onClick={() => setAbierto(false)}
              className="inline-flex h-11 items-center rounded-lg boton-accion px-4 text-base font-medium"
            >
              Bajar el archivo igual
            </a>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
