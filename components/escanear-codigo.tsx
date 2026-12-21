"use client";

import { useEffect, useRef, useState } from "react";
import { Camera, Loader2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";

/**
 * Escanear un código de barras con la cámara del teléfono (casos de la cuarta
 * tanda, 76). Usa el `BarcodeDetector` del navegador (Chrome y Edge en
 * Android y en la computadora): sin librería que bajar. Donde no está
 * (Safari, Firefox) o sin permiso de la cámara, lo dice y se tipea el número;
 * el lector USB no necesita nada de esto: escribe el código y Enter.
 */

interface Detector {
  detect(fuente: HTMLVideoElement): Promise<{ rawValue: string }[]>;
}
type ConstructorDeDetector = new (opciones: { formats: string[] }) => Detector;

const FORMATOS = ["ean_13", "ean_8", "code_128", "code_39", "upc_a", "upc_e", "itf", "qr_code"];

function detectorDelNavegador(): ConstructorDeDetector | null {
  if (typeof window === "undefined") return null;
  const d = (window as unknown as { BarcodeDetector?: ConstructorDeDetector }).BarcodeDetector;
  return d ?? null;
}

export function BotonEscanear({
  alLeer,
  className = "",
}: {
  /** El código leído, tal cual. */
  alLeer: (codigo: string) => void;
  className?: string;
}) {
  const [abierto, setAbierto] = useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        aria-label="Escanear con la cámara"
        className={`inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-hundida hover:text-foreground ${className}`}
      >
        <Camera className="h-5 w-5" aria-hidden />
      </button>
      {abierto && (
        <Escaner
          alCerrar={() => setAbierto(false)}
          alLeer={(c) => {
            setAbierto(false);
            alLeer(c);
          }}
        />
      )}
    </>
  );
}

function Escaner({ alLeer, alCerrar }: { alLeer: (codigo: string) => void; alCerrar: () => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const [problema, setProblema] = useState<string | null>(() =>
    detectorDelNavegador() ? null : "Este navegador no lee códigos con la cámara. Escribí el número o usá el lector.",
  );
  const [listo, setListo] = useState(false);
  const leer = useRef(alLeer);
  useEffect(() => {
    leer.current = alLeer;
  });

  useEffect(() => {
    const Clase = detectorDelNavegador();
    if (!Clase) return;
    let flujo: MediaStream | null = null;
    let vivo = true;
    let espera: ReturnType<typeof setTimeout> | undefined;
    (async () => {
      try {
        flujo = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" }, audio: false });
      } catch {
        if (vivo) setProblema("Sin permiso para usar la cámara. Escribí el número o usá el lector.");
        return;
      }
      if (!vivo || !video.current) {
        flujo.getTracks().forEach((t) => t.stop());
        return;
      }
      video.current.srcObject = flujo;
      // Sin esperar a play(): con una cámara que tarda en dar el primer
      // cuadro la promesa no vuelve, y se mira igual cuadro por cuadro.
      video.current.onplaying = () => vivo && setListo(true);
      video.current.play().catch(() => {});
      let detector: Detector;
      try {
        detector = new Clase({ formats: FORMATOS });
      } catch {
        detector = new Clase({ formats: ["ean_13", "code_128"] });
      }
      const mirar = async () => {
        if (!vivo || !video.current) return;
        try {
          const hallados = await detector.detect(video.current);
          const codigo = hallados.find((h) => h.rawValue.trim())?.rawValue.trim();
          if (codigo && vivo) {
            navigator.vibrate?.(80);
            leer.current(codigo);
            return;
          }
        } catch {
          // Un cuadro sin imagen todavía: se sigue mirando.
        }
        espera = setTimeout(mirar, 200);
      };
      mirar();
    })();
    return () => {
      vivo = false;
      clearTimeout(espera);
      flujo?.getTracks().forEach((t) => t.stop());
    };
  }, []);

  return (
    <Dialog open onOpenChange={(a) => !a && alCerrar()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-xl font-bold">Escanear el código</DialogTitle>
        </DialogHeader>
        {problema ? (
          <p role="alert" className="text-lg font-medium">
            {problema}
          </p>
        ) : (
          <div className="relative aspect-[4/3] overflow-hidden rounded-xl bg-black">
            <video ref={video} muted playsInline className="h-full w-full object-cover" />
            {/* La franja donde va el código. */}
            <div className="pointer-events-none absolute inset-x-8 top-1/2 h-24 -translate-y-1/2 rounded-lg border-2 border-white/80" />
            {!listo && <Loader2 className="absolute left-1/2 top-1/2 h-8 w-8 -translate-x-1/2 -translate-y-1/2 animate-spin text-white" aria-hidden />}
          </div>
        )}
        <button
          type="button"
          onClick={alCerrar}
          className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-linea text-base font-semibold hover:bg-hundida"
        >
          {problema ? "Volver a escribirlo" : "Cancelar"}
        </button>
      </DialogContent>
    </Dialog>
  );
}
