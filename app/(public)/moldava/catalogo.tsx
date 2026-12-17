"use client";

import { useActionState, useEffect, useState } from "react";
import { Download, FileText, Loader2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { pedirCatalogo, type EstadoCatalogo } from "./actions";

/**
 * «Descargar el catálogo», a la vista en Moldava (la clienta, 28/11/2026).
 *
 * Antes de bajarlo pide nombre y WhatsApp: a la maderera le llega el aviso y
 * queda en el panel para hacer seguimiento. Con los datos bien, el PDF arranca
 * solo, y el enlace queda por si el teléfono no lo abrió.
 *
 * Los textos y el PDF llegan resueltos del servidor: se editan en el panel
 * (Textos y fotos del sitio › Moldava). El pedido lo sigue registrando Go; lo
 * que se baja es el archivo que diga el panel.
 */
export interface TextosDelCatalogo {
  titulo: string;
  boton: string;
  dialogo: string;
  nombre: string;
  telefono: string;
  enviar: string;
  listo: string;
  deNuevo: string;
}

export function DescargarCatalogo({ pdf, textos }: { pdf: string; textos: TextosDelCatalogo }) {
  const [abierto, setAbierto] = useState(false);
  const [estado, accion, enviando] = useActionState<EstadoCatalogo, FormData>(pedirCatalogo, {});
  // Con el pedido aceptado, el PDF del panel (o el de Go, si el panel no dice).
  const url = estado.url ? pdf || estado.url : undefined;

  // Se baja sin salir de la página: navegar al PDF lo abría en el visor y la
  // persona perdía Moldava.
  useEffect(() => {
    if (!url) return;
    const a = document.createElement("a");
    a.href = url;
    a.download = "Catalogo-Moldava-2026.pdf";
    document.body.appendChild(a);
    a.click();
    a.remove();
  }, [url]);

  const errorDe = (campo: string) => (estado.campo === campo ? estado.error : undefined);
  const errorGeneral = estado.error && !["nombre", "telefono"].includes(estado.campo ?? "") ? estado.error : undefined;

  return (
    <section className="flex flex-wrap items-center justify-between gap-5 rounded-[14px] bg-oscuro-marca p-6 text-white sm:p-7">
      <div className="flex items-center gap-4">
        <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-brand-orange/20 text-brand-orange-light">
          <FileText className="h-7 w-7" aria-hidden="true" />
        </span>
        <div>
          <h2 className="text-xl font-bold">{textos.titulo}</h2>
        </div>
      </div>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-12 items-center gap-2 rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
      >
        <Download className="h-5 w-5" aria-hidden="true" />
        {textos.boton}
      </button>

      <Dialog open={abierto} onOpenChange={setAbierto}>
        <DialogContent className="sm:max-w-md" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>{textos.dialogo}</DialogTitle>
          </DialogHeader>
          {url ? (
            <div className="space-y-4">
              <p className="text-base">{textos.listo}</p>
              <a
                href={url}
                download
                className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
              >
                <Download className="h-5 w-5" aria-hidden="true" />
                {textos.deNuevo}
              </a>
            </div>
          ) : (
            <form key={JSON.stringify(estado.valores ?? {})} action={accion} className="space-y-4">
              <div className="space-y-1.5">
                <Label htmlFor="catalogo-nombre" className="text-base">
                  {textos.nombre}
                </Label>
                <Input
                  id="catalogo-nombre"
                  name="nombre"
                  required
                  minLength={3}
                  maxLength={120}
                  autoComplete="name"
                  defaultValue={estado.valores?.nombre}
                  aria-invalid={errorDe("nombre") ? true : undefined}
                  aria-describedby={errorDe("nombre") ? "catalogo-error-nombre" : undefined}
                  className="h-12 text-base"
                />
                {errorDe("nombre") && (
                  <p id="catalogo-error-nombre" role="alert" className="estado-problema text-sm font-medium">
                    {errorDe("nombre")}
                  </p>
                )}
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="catalogo-telefono" className="text-base">
                  {textos.telefono}
                </Label>
                <Input
                  id="catalogo-telefono"
                  name="telefono"
                  type="tel"
                  inputMode="tel"
                  required
                  maxLength={40}
                  autoComplete="tel"
                  placeholder="223 15 123-4567"
                  defaultValue={estado.valores?.telefono}
                  aria-invalid={errorDe("telefono") ? true : undefined}
                  aria-describedby={errorDe("telefono") ? "catalogo-error-telefono" : undefined}
                  className="h-12 text-base"
                />
                {errorDe("telefono") && (
                  <p id="catalogo-error-telefono" role="alert" className="estado-problema text-sm font-medium">
                    {errorDe("telefono")}
                  </p>
                )}
              </div>
              {errorGeneral && (
                <p role="alert" className="estado-problema text-sm font-medium">
                  {errorGeneral}
                </p>
              )}
              <button
                type="submit"
                disabled={enviando}
                className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-60"
              >
                {enviando ? (
                  <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
                ) : (
                  <Download className="h-5 w-5" aria-hidden="true" />
                )}
                {textos.enviar}
              </button>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </section>
  );
}
