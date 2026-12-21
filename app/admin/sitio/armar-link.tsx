"use client";

import { useEffect, useMemo, useState } from "react";
import QRCode from "qrcode";
import { Check, Copy, Download } from "lucide-react";
import { Input } from "@/components/ui/input";
import { DESTINOS, ORIGENES, linkConOrigen, origenDesdeTexto } from "@/lib/sitio/origenes";

/**
 * Armar un link con origen (casos de la cuarta tanda, 63): se elige de dónde
 * (Instagram, Facebook, un volante…) y a qué página lleva, y sale el link
 * para pegar en la bio o en una publicación, con su QR para imprimir en el
 * volante. Lo que haga quien entre por ahí aparece en Reportes, «De dónde
 * vienen».
 */
export function ArmarLink({ sitio }: { sitio: string }) {
  const [origen, setOrigen] = useState<string>("instagram");
  const [otro, setOtro] = useState("");
  const [destino, setDestino] = useState<string>("/");
  const [pegado, setPegado] = useState("");
  const [copiado, setCopiado] = useState(false);
  const [qrDe, setQrDe] = useState<{ link: string; imagen: string } | null>(null);

  const valor = origen === "otro" ? origenDesdeTexto(otro) : origen;
  const link = useMemo(() => (valor ? linkConOrigen(sitio, pegado.trim() || destino, valor) : ""), [sitio, pegado, destino, valor]);

  // El QR del link que se ve (uno viejo no se muestra mientras se arma el nuevo).
  const qr = qrDe && qrDe.link === link ? qrDe.imagen : null;
  useEffect(() => {
    if (!link) return;
    let vigente = true;
    QRCode.toDataURL(link, { width: 640, margin: 2, errorCorrectionLevel: "M" })
      .then((imagen) => {
        if (vigente) setQrDe({ link, imagen });
      })
      .catch(() => {});
    return () => {
      vigente = false;
    };
  }, [link]);

  async function copiar() {
    try {
      await navigator.clipboard.writeText(link);
      setCopiado(true);
      setTimeout(() => setCopiado(false), 2000);
    } catch {
      // Sin permiso para el portapapeles: el link queda a la vista para copiarlo a mano.
    }
  }

  const chip = (activo: boolean) =>
    `inline-flex min-h-11 items-center rounded-lg px-4 text-base font-medium transition-colors ${
      activo ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
    }`;

  return (
    <div className="space-y-5">
      <fieldset className="space-y-2">
        <legend className="mb-2 text-base font-semibold">De dónde</legend>
        <div className="flex flex-wrap gap-1.5">
          {ORIGENES.map((o) => (
            <button key={o.valor} type="button" aria-pressed={origen === o.valor} onClick={() => setOrigen(o.valor)} className={chip(origen === o.valor)}>
              {o.etiqueta}
            </button>
          ))}
          <button type="button" aria-pressed={origen === "otro"} onClick={() => setOrigen("otro")} className={chip(origen === "otro")}>
            Otro
          </button>
        </div>
        {origen === "otro" && (
          <Input
            value={otro}
            onChange={(e) => setOtro(e.target.value)}
            placeholder="Radio, cartel de la ruta…"
            aria-label="De dónde, escrito"
            maxLength={40}
            className="h-12 max-w-sm text-base"
            autoFocus
          />
        )}
      </fieldset>

      <fieldset className="space-y-2">
        <legend className="mb-2 text-base font-semibold">A qué página lleva</legend>
        <div className="flex flex-wrap gap-1.5">
          {DESTINOS.map((d) => (
            <button
              key={d.ruta}
              type="button"
              aria-pressed={!pegado && destino === d.ruta}
              onClick={() => {
                setDestino(d.ruta);
                setPegado("");
              }}
              className={chip(!pegado && destino === d.ruta)}
            >
              {d.etiqueta}
            </button>
          ))}
        </div>
        <Input
          value={pegado}
          onChange={(e) => setPegado(e.target.value)}
          placeholder="O pegá el link de un producto del sitio"
          aria-label="Link de una página del sitio"
          inputMode="url"
          className="h-12 text-base"
        />
      </fieldset>

      {link ? (
        <div className="tarjeta-hundida flex flex-col gap-4 rounded-xl p-4 sm:flex-row sm:items-center">
          {qr && (
            // eslint-disable-next-line @next/next/no-img-element -- QR armado en el navegador
            <img src={qr} alt={`QR del link para ${valor}`} width={128} height={128} className="h-32 w-32 shrink-0 self-center rounded-lg bg-white" />
          )}
          <div className="min-w-0 flex-1 space-y-3">
            <p className="break-all font-mono text-base" data-link-con-origen>
              {link}
            </p>
            <div className="flex flex-wrap gap-2">
              <button type="button" onClick={copiar} className="boton-accion inline-flex min-h-11 items-center gap-2 rounded-lg px-4 text-base font-semibold">
                {copiado ? <Check className="h-5 w-5" aria-hidden /> : <Copy className="h-5 w-5" aria-hidden />}
                {copiado ? "Link copiado" : "Copiar el link"}
              </button>
              {qr && (
                <a
                  href={qr}
                  download={`qr-${valor}.png`}
                  className="inline-flex min-h-11 items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium hover:bg-muted"
                >
                  <Download className="h-5 w-5" aria-hidden />
                  Bajar el QR
                </a>
              )}
            </div>
          </div>
        </div>
      ) : (
        <p className="text-base text-muted-foreground">Escribí de dónde, con letras o números.</p>
      )}
    </div>
  );
}
