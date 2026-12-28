"use client";

import { useRef, useState, useTransition } from "react";
import { toast } from "sonner";
import { Check, Eye, ImagePlus, Loader2, RotateCcw, Undo2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { rutaDeImagen, tipoDe, type CampoEditable } from "@/lib/sitio/editables/tipos";
import { avisoDeLargo } from "@/lib/sitio/editables/largo";
import { medidaRecomendada, recorteDe } from "@/lib/sitio/editables/guia";
import { prepararImagen, problemaDeLaFoto } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { guardarTextoDelSitio, subirImagenDelSitio } from "./actions";
import { ElegirDestino } from "./elegir-destino";

async function conVersion<T>(fn: () => Promise<T>, siFalla: T): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (esVersionVieja(e)) {
      toast.message("Hay una versión nueva del panel. Recargando…");
      recargarUnaVez();
    }
    return siFalla;
  }
}

export interface QuienYCuando {
  quien: string;
  /** ISO. */
  cuando: string;
}

/** «hoy 10:32», «ayer», «el 18/12»: cuándo se cambió, en hora de acá. */
export function cuandoFue(iso: string, ahora = new Date()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const dia = (x: Date) => x.toLocaleDateString("es-AR", { timeZone: "America/Argentina/Buenos_Aires" });
  const hora = d.toLocaleTimeString("es-AR", { timeZone: "America/Argentina/Buenos_Aires", hour: "2-digit", minute: "2-digit", hour12: false });
  if (dia(d) === dia(ahora)) return `hoy ${hora}`;
  if (dia(d) === dia(new Date(ahora.getTime() - 86_400_000))) return `ayer ${hora}`;
  return `el ${d.toLocaleDateString("es-AR", { timeZone: "America/Argentina/Buenos_Aires", day: "numeric", month: "numeric" })}`;
}

export interface PropsDelCampo {
  campo: CampoEditable;
  /** Dónde se ve, en palabras, si dice más que la sección. */
  donde?: string;
  guardado: string | undefined;
  alGuardar: (clave: string, valor: string | null) => void;
  /** Lo que se está escribiendo, para la vista previa (null: igual a lo guardado). */
  alEscribir: (clave: string, borrador: string | null) => void;
  alEnfocar: (clave: string) => void;
  /** Una foto elegida que se está subiendo, para la vista previa. */
  alFoto: (clave: string, url: string | null) => void;
  /** Después de guardar algo que la vista previa no puede mostrar sola (una foto, un interruptor). */
  alCambiarLaPagina: () => void;
  activo: boolean;
  historial?: QuienYCuando;
  /** En el celular: pasar a la vista previa con esto resaltado. */
  alVerDonde?: () => void;
}

/**
 * Un texto, una foto, un enlace o un interruptor del sitio. Se guarda solo al
 * salir del campo (o con Enter en los cortos); mientras se escribe, la vista
 * previa ya lo muestra.
 */
export function Campo({
  campo,
  donde,
  guardado,
  alGuardar,
  alEscribir,
  alEnfocar,
  alFoto,
  alCambiarLaPagina,
  activo,
  historial,
  alVerDonde,
}: PropsDelCampo) {
  const tipo = tipoDe(campo.clave);
  const original = typeof campo.porDefecto === "string" ? campo.porDefecto : rutaDeImagen(campo.porDefecto);
  const valor = guardado ?? original;
  const [borrador, setBorrador] = useState(valor);
  const [error, setError] = useState<string | null>(null);
  const [estado, setEstado] = useState<"quieto" | "guardando" | "listo">("quieto");
  const [, startGuardar] = useTransition();
  const entrada = useRef<HTMLInputElement>(null);
  const id = `campo-${campo.clave}`;
  const cambiado = guardado !== undefined;
  /*
   * Lo que decía antes del último guardado, para «Deshacer» (casos del
   * contenido, 7; 22/12/2026). «Volver al original» vuelve al de siempre;
   * esto vuelve al de recién. Las fotos no lo tienen: la anterior se borra
   * del disco al cambiarla.
   */
  const [anterior, setAnterior] = useState<string | null>(null);
  const largo = tipo === "texto" || tipo === "parrafo" ? avisoDeLargo(original, borrador, tipo) : null;

  // Si lo guardado cambia desde otro lado (el mismo campo en «Lo que
  // cambiaste» y en su página), el borrador lo sigue.
  const [visto, setVisto] = useState(valor);
  if (visto !== valor) {
    setVisto(valor);
    setBorrador(valor);
  }

  function escribir(v: string) {
    setBorrador(v);
    alEscribir(campo.clave, v === valor ? null : v);
  }

  function guardar(nuevo: string, deshaciendo = false) {
    // Igual al original es volver al original: no se guarda una copia.
    const aGuardar = nuevo.trim() === original.trim() ? "" : nuevo;
    if ((aGuardar === "" && !cambiado) || aGuardar === guardado) {
      alEscribir(campo.clave, null);
      return;
    }
    const antes = valor;
    setEstado("guardando");
    startGuardar(async () => {
      const r = await conVersion(() => guardarTextoDelSitio(campo.clave, aGuardar), { error: "No se pudo guardar. Revisá la conexión." });
      if (r.error) {
        setError(r.error);
        setEstado("quieto");
        return;
      }
      setError(null);
      alGuardar(campo.clave, aGuardar === "" ? null : aGuardar.trim());
      alEscribir(campo.clave, null);
      if (aGuardar === "") setBorrador(original);
      setAnterior(deshaciendo || tipo === "imagen" ? null : antes);
      setEstado("listo");
      if (tipo !== "texto" && tipo !== "parrafo") alCambiarLaPagina();
      setTimeout(() => setEstado("quieto"), 1800);
    });
  }

  async function subir(archivo: File | undefined) {
    if (!archivo) return;
    setEstado("guardando");
    let local: string | null = null;
    try {
      const lista = await prepararImagen(archivo);
      const mal = problemaDeLaFoto(lista);
      if (mal) {
        setError(mal);
        setEstado("quieto");
        return;
      }
      local = URL.createObjectURL(lista);
      alFoto(campo.clave, local);
      const datos = new FormData();
      datos.set("clave", campo.clave);
      datos.set("imagen", lista);
      const r = await conVersion(() => subirImagenDelSitio(datos), { error: "No se pudo subir. Revisá la conexión." });
      if (r.error || !r.url) {
        setError(r.error ?? "No se pudo subir.");
        setEstado("quieto");
        alFoto(campo.clave, null);
        alCambiarLaPagina();
        return;
      }
      setError(null);
      alGuardar(campo.clave, r.url);
      setBorrador(r.url);
      setEstado("listo");
      alCambiarLaPagina();
      setTimeout(() => setEstado("quieto"), 1800);
    } catch {
      setError("No se pudo leer esa foto. Probá con otra (JPG o PNG).");
      setEstado("quieto");
    } finally {
      if (local) {
        const url = local;
        // Cuando la página ya tiene la subida.
        setTimeout(() => {
          alFoto(campo.clave, null);
          URL.revokeObjectURL(url);
        }, 4000);
      }
    }
  }

  return (
    <div
      id={`bloque-${campo.clave}`}
      data-campo={campo.clave}
      onFocus={() => alEnfocar(campo.clave)}
      onPointerDown={() => alEnfocar(campo.clave)}
      className={`-mx-3 scroll-mt-28 space-y-2 rounded-xl px-3 py-3 transition-colors ${activo ? "bg-naranja-tenue ring-2 ring-marca-naranja/60" : ""}`}
    >
      <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <div className="min-w-0">
          <label htmlFor={id} className="text-base font-semibold leading-tight">
            {campo.etiqueta}
          </label>
          {donde && <p className="mt-0.5 text-sm text-muted-foreground">{donde}</p>}
        </div>
        <span className="flex flex-wrap items-center gap-1 text-sm text-muted-foreground" aria-live="polite">
          {estado === "guardando" && (
            <span className="inline-flex items-center gap-1.5 px-1">
              <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden /> Guardando…
            </span>
          )}
          {estado === "listo" && (
            <span className="inline-flex items-center gap-1.5 px-1 font-medium text-saldo-favor">
              <Check className="h-4 w-4" aria-hidden /> Guardado
            </span>
          )}
          {estado === "quieto" && cambiado && (
            <span className="rounded-full bg-naranja-claro px-2 py-0.5 font-semibold text-acento-sobre-claro">Cambiado</span>
          )}
          {alVerDonde && (
            <button
              type="button"
              onClick={alVerDonde}
              className="inline-flex min-h-10 items-center gap-1 rounded-lg px-2 font-semibold text-acento-texto hover:bg-muted lg:hidden"
            >
              <Eye className="h-4 w-4" aria-hidden />
              Ver dónde está
            </button>
          )}
        </span>
      </div>

      {tipo === "interruptor" ? (
        <label htmlFor={id} className="flex min-h-12 cursor-pointer items-center gap-3 rounded-[10px] bg-hundida px-3.5 py-2">
          <Switch
            id={id}
            checked={valor !== "no"}
            onCheckedChange={(v) => {
              const nuevo = v ? "si" : "no";
              setBorrador(nuevo);
              guardar(nuevo);
            }}
          />
          <span className="text-base font-medium">{valor !== "no" ? "Se ve en el sitio" : "Oculto: no se ve en el sitio"}</span>
        </label>
      ) : tipo === "imagen" ? (
        <Foto
          clave={campo.clave}
          valor={valor}
          cambiado={cambiado}
          ocupado={estado === "guardando"}
          alCambiar={() => entrada.current?.click()}
          alVolver={() => guardar("")}
        >
          <input
            ref={entrada}
            id={id}
            type="file"
            accept="image/*"
            className="sr-only"
            onChange={(e) => {
              void subir(e.target.files?.[0]);
              e.target.value = "";
            }}
          />
        </Foto>
      ) : tipo === "enlace" ? (
        <ElegirDestino
          id={id}
          valor={valor}
          deshabilitado={estado === "guardando"}
          alElegir={(r) => {
            setBorrador(r);
            guardar(r);
          }}
        />
      ) : tipo === "parrafo" || original.includes("\n") ? (
        <Textarea
          id={id}
          value={borrador}
          rows={Math.min(8, Math.max(2, Math.ceil(borrador.length / 60) + borrador.split("\n").length - 1))}
          onChange={(e) => escribir(e.target.value)}
          onBlur={() => guardar(borrador)}
          aria-invalid={error ? true : undefined}
          className="text-base leading-relaxed"
        />
      ) : (
        <Input
          id={id}
          value={borrador}
          onChange={(e) => escribir(e.target.value)}
          onBlur={() => guardar(borrador)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              guardar(borrador);
            }
          }}
          aria-invalid={error ? true : undefined}
          className="h-12 text-base"
        />
      )}

      {campo.ayuda && !error && <p className="text-sm text-muted-foreground">{campo.ayuda}</p>}
      {largo && !error && <p className="text-sm font-medium text-acento-texto">{largo}</p>}
      {error && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}

      {(anterior !== null || (cambiado && tipo !== "imagen") || historial) && estado !== "guardando" && (
        <div className="flex flex-wrap items-center gap-x-1 gap-y-1">
          {anterior !== null && (
            <button
              type="button"
              onClick={() => {
                setBorrador(anterior);
                guardar(anterior, true);
              }}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-lg px-2.5 text-sm font-semibold hover:bg-muted"
            >
              <Undo2 className="h-4 w-4" aria-hidden />
              Deshacer
            </button>
          )}
          {cambiado && tipo !== "imagen" && (
            <button
              type="button"
              onClick={() => guardar("")}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <RotateCcw className="h-4 w-4" aria-hidden />
              Volver al original
            </button>
          )}
          {cambiado && historial && (
            <span className="ml-auto px-1 text-sm text-muted-foreground">
              {historial.quien === "vos" ? `Lo cambiaste ${cuandoFue(historial.cuando)}` : `Lo cambió ${historial.quien}, ${cuandoFue(historial.cuando)}`}
            </span>
          )}
        </div>
      )}
    </div>
  );
}

/**
 * Una foto del sitio: grande, con cómo se recorta en la compu y en el
 * celular y de qué medida conviene subirla.
 */
function Foto({
  clave,
  valor,
  cambiado,
  ocupado,
  alCambiar,
  alVolver,
  children,
}: {
  clave: string;
  valor: string;
  cambiado: boolean;
  ocupado: boolean;
  alCambiar: () => void;
  alVolver: () => void;
  children: React.ReactNode;
}) {
  const recorte = recorteDe(clave);
  const logo = clave.includes(".marca.") || clave.startsWith("acceso.logo");
  // La foto al compartir por defecto es una imagen armada (/og/sitio): se muestra igual.
  return (
    <div className="space-y-3">
      {recorte ? (
        <div className="flex flex-wrap items-end gap-3">
          <figure className="min-w-0 flex-[3_1_220px]">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={valor} alt="" className="w-full rounded-lg bg-muted object-cover" style={{ aspectRatio: recorte.compu }} />
            <figcaption className="mt-1 text-sm text-muted-foreground">En la compu</figcaption>
          </figure>
          <figure className="w-24 shrink-0">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={valor}
              alt=""
              className="w-full rounded-lg bg-muted object-cover"
              style={{ aspectRatio: recorte.celular, maxHeight: 180 }}
            />
            <figcaption className="mt-1 text-sm text-muted-foreground">En el celular</figcaption>
          </figure>
        </div>
      ) : (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={valor}
          alt=""
          className={logo ? "h-20 w-40 rounded-lg bg-white object-contain p-2 ring-1 ring-linea-suave" : "max-h-56 w-full max-w-sm rounded-lg bg-muted object-cover"}
        />
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" onClick={alCambiar} disabled={ocupado} className="boton-accion h-11 px-4 text-base">
          {ocupado ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden /> : <ImagePlus className="h-4 w-4" aria-hidden />}
          Cambiar la foto
        </Button>
        {cambiado && (
          <Button type="button" variant="ghost" onClick={alVolver} disabled={ocupado} className="h-11 px-3 text-base">
            <RotateCcw className="h-4 w-4" aria-hidden />
            Volver a la original
          </Button>
        )}
        {children}
      </div>
      {recorte && (
        <p className="text-sm text-muted-foreground">
          Mejor de {medidaRecomendada(recorte)} o más. Lo de los bordes se puede cortar: dejá lo importante en el medio.
        </p>
      )}
    </div>
  );
}
