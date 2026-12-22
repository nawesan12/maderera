"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Check, ExternalLink, FileText, Loader2, LogOut, MessageCircle, Ticket } from "lucide-react";
import { Switch } from "@/components/ui/switch";
import { PiezaDelCupon } from "@/components/sitio/cupon-de-salida";
import {
  CUPON_POR_DEFECTO,
  abreAparte,
  enlaceDelCupon,
  enlaceValido,
  rellenar,
  tiempoRestante,
  type CuponDeSalida,
  type DestinoDelCupon,
} from "@/lib/cupon-de-salida";
import { guardarCuponDeSalida, type EstadoContenido } from "./actions";

const campo =
  "mt-1.5 w-full rounded-lg border bg-background px-3 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/40";

/** Las páginas que más se eligen, para no tener que escribirlas. */
const PAGINAS_SUGERIDAS = ["/catalogo", "/corte", "/moldava", "/contacto"];

/**
 * El texto del botón de siempre para cada destino. Al cambiar de destino,
 * si el texto sigue siendo el de siempre del otro, se cambia solo: «Usar el
 * código en WhatsApp» en un botón que lleva al catálogo miente.
 */
const BOTON_DE_SIEMPRE: Record<DestinoDelCupon, string> = {
  whatsapp: CUPON_POR_DEFECTO.boton,
  pagina: "Usar el código",
};

/**
 * La tarjeta del aviso «No te vayas» (migración 00520): todo lo que dice el
 * aviso, el interruptor y la vista previa en vivo, con el mensaje tal como
 * llega a WhatsApp. Los dos botones también se editan acá (00973): antes
 * estaban en Textos del sitio y la dueña no los encontraba. Se guarda todo junto (Go lo hace en una transacción): con
 * un botón por campo, cambiar el código sin el mensaje dejaba a la gente
 * escribiendo con el código viejo.
 */
export function TarjetaCuponDeSalida({ cupon: guardado, whatsapp }: { cupon: CuponDeSalida; whatsapp: string }) {
  const router = useRouter();
  const [c, setC] = useState(guardado);
  const [estado, setEstado] = useState<EstadoContenido>({});
  const [guardando, empezar] = useTransition();
  const cambiado = JSON.stringify(c) !== JSON.stringify(guardado);
  const errores = estado.errores ?? {};

  function poner<K extends keyof CuponDeSalida>(k: K, v: CuponDeSalida[K]) {
    setC((antes) => ({ ...antes, [k]: v }));
    if (estado.ok || errores[k]) setEstado({ ...estado, ok: undefined, errores: { ...errores, [k]: "" } });
  }

  function elegirDestino(d: DestinoDelCupon) {
    const otro: DestinoDelCupon = d === "pagina" ? "whatsapp" : "pagina";
    setC((antes) => ({
      ...antes,
      destino: d,
      boton: antes.boton.trim() === BOTON_DE_SIEMPRE[otro] ? BOTON_DE_SIEMPRE[d] : antes.boton,
    }));
    if (estado.ok || errores.destino || errores.enlace || errores.mensaje)
      setEstado({ ...estado, ok: undefined, errores: { ...errores, destino: "", enlace: "", mensaje: "" } });
  }

  function guardar(e: React.FormEvent) {
    e.preventDefault();
    empezar(async () => {
      const r = await guardarCuponDeSalida(c);
      setEstado(r);
      if (r.ok) {
        // Como lo guardó Go (sin espacios de más), para que no quede
        // «cambiado» contra lo que vuelve de la base.
        setC((v) => ({
          ...v,
          titulo: v.titulo.trim(),
          texto: v.texto.trim(),
          mensaje: v.mensaje.trim(),
          boton: v.boton.trim(),
          enlace: v.enlace.trim(),
          cerrar: v.cerrar.trim(),
        }));
        router.refresh();
      }
    });
  }

  const error = (k: keyof CuponDeSalida) =>
    errores[k] ? (
      <p id={`cupon-${k}-error`} className="mt-1 text-[15px] text-saldo-debe">
        {errores[k]}
      </p>
    ) : null;
  const invalido = (k: keyof CuponDeSalida) =>
    errores[k] ? { "aria-invalid": true as const, "aria-describedby": `cupon-${k}-error` } : {};

  return (
    <section className="tarjeta p-5" aria-labelledby="cupon-titulo">
      <h2 id="cupon-titulo" className="flex flex-wrap items-center gap-2 text-base font-medium">
        <Ticket className="h-5 w-5 text-muted-foreground" />
        No te vayas
        <span
          className={`rounded-full px-2.5 py-0.5 text-sm font-medium ${
            guardado.activo ? "bg-brand-green/15 text-verde-texto" : "bg-hundida text-muted-foreground"
          }`}
        >
          {guardado.activo ? "Encendido" : "Apagado"}
        </span>
      </h2>

      <div className="mt-4 grid gap-6 lg:grid-cols-[minmax(0,1fr)_25rem]">
        <form onSubmit={guardar} className="min-w-0 space-y-4" noValidate>
          <label className="ficha-interruptor flex cursor-pointer items-center gap-3 rounded-xl p-3.5">
            <span className="ficha-icono flex h-10 w-10 shrink-0 items-center justify-center rounded-xl">
              <LogOut className="h-5 w-5" />
            </span>
            <span className="min-w-0 flex-1">
              <span className="block text-base font-medium">Aviso al irse del sitio</span>
              <span className="block text-[15px] text-texto-2">Una vez cada {c.horas} h por visitante</span>
            </span>
            <Switch checked={c.activo} onCheckedChange={(v) => poner("activo", v)} aria-label="Aviso encendido" />
          </label>

          <div>
            <label htmlFor="cupon-titulo-campo" className="block text-base font-medium">
              Título
            </label>
            <input
              id="cupon-titulo-campo"
              value={c.titulo}
              maxLength={40}
              onChange={(e) => poner("titulo", e.target.value)}
              className={`${campo} h-10`}
              {...invalido("titulo")}
            />
            {error("titulo")}
          </div>

          <div>
            <label htmlFor="cupon-texto" className="block text-base font-medium">
              Texto
            </label>
            <textarea
              id="cupon-texto"
              value={c.texto}
              maxLength={180}
              rows={2}
              onChange={(e) => poner("texto", e.target.value)}
              className={`${campo} field-sizing-content h-auto min-h-[4.5rem] resize-y py-2 leading-snug`}
              {...invalido("texto")}
            />
            {error("texto")}
          </div>

          <div className="grid grid-cols-2 gap-3 sm:grid-cols-[minmax(0,1fr)_7.5rem_7.5rem]">
            <div className="col-span-2 sm:col-span-1">
              <label htmlFor="cupon-codigo" className="block text-base font-medium">
                Código
              </label>
              <input
                id="cupon-codigo"
                value={c.codigo}
                maxLength={20}
                autoCapitalize="characters"
                spellCheck={false}
                onChange={(e) => poner("codigo", e.target.value.toUpperCase().replace(/\s/g, ""))}
                className={`${campo} h-10 font-mono tracking-[0.06em]`}
                {...invalido("codigo")}
              />
              {error("codigo")}
            </div>
            <div>
              <label htmlFor="cupon-porcentaje" className="block text-base font-medium">
                Descuento
              </label>
              <div className="relative">
                <input
                  id="cupon-porcentaje"
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={90}
                  value={Number.isNaN(c.porcentaje) ? "" : c.porcentaje}
                  onChange={(e) => poner("porcentaje", e.target.valueAsNumber)}
                  className={`${campo} h-10 pr-8 tabular-nums`}
                  {...invalido("porcentaje")}
                />
                <span className="pointer-events-none absolute right-3 top-1/2 mt-[3px] -translate-y-1/2 text-texto-2">
                  %
                </span>
              </div>
              {error("porcentaje")}
            </div>
            <div>
              <label htmlFor="cupon-horas" className="block text-base font-medium">
                Dura
              </label>
              <div className="relative">
                <input
                  id="cupon-horas"
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={168}
                  value={Number.isNaN(c.horas) ? "" : c.horas}
                  onChange={(e) => poner("horas", e.target.valueAsNumber)}
                  className={`${campo} h-10 pr-8 tabular-nums`}
                  {...invalido("horas")}
                />
                <span className="pointer-events-none absolute right-3 top-1/2 mt-[3px] -translate-y-1/2 text-texto-2">
                  h
                </span>
              </div>
              {error("horas")}
            </div>
          </div>

          <fieldset className="space-y-4 border-t border-linea pt-4">
            <legend className="sr-only">Los botones</legend>
            <div>
              <label htmlFor="cupon-boton" className="block text-base font-medium">
                Texto del botón
              </label>
              <input
                id="cupon-boton"
                value={c.boton}
                maxLength={40}
                onChange={(e) => poner("boton", e.target.value)}
                className={`${campo} h-10`}
                {...invalido("boton")}
              />
              {error("boton")}
            </div>

            <div role="radiogroup" aria-labelledby="cupon-destino-etiqueta" {...invalido("destino")}>
              <p id="cupon-destino-etiqueta" className="text-base font-medium">
                Adónde lleva el botón
              </p>
              <div className="mt-1.5 grid gap-2 sm:grid-cols-2">
                <Destino
                  valor="whatsapp"
                  elegido={c.destino}
                  alElegir={elegirDestino}
                  icono={<MessageCircle className="h-5 w-5" />}
                  titulo="WhatsApp"
                  bajada="Con el mensaje de abajo"
                />
                <Destino
                  valor="pagina"
                  elegido={c.destino}
                  alElegir={elegirDestino}
                  icono={<FileText className="h-5 w-5" />}
                  titulo="Una página del sitio"
                  bajada="El catálogo, el corte…"
                />
              </div>
              {error("destino")}
            </div>

            {c.destino === "pagina" && (
              <div>
                <label htmlFor="cupon-enlace" className="block text-base font-medium">
                  Página
                </label>
                <input
                  id="cupon-enlace"
                  value={c.enlace}
                  maxLength={300}
                  inputMode="url"
                  autoCapitalize="none"
                  autoCorrect="off"
                  spellCheck={false}
                  placeholder="/catalogo"
                  onChange={(e) => poner("enlace", e.target.value.trim())}
                  className={`${campo} h-10 font-mono text-[15px]`}
                  {...invalido("enlace")}
                />
                {error("enlace")}
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {PAGINAS_SUGERIDAS.map((p) => (
                    <button
                      key={p}
                      type="button"
                      onClick={() => poner("enlace", p)}
                      aria-pressed={c.enlace === p}
                      className={`h-9 rounded-full px-3 font-mono text-[14px] transition-colors ${
                        c.enlace === p ? "bg-oscuro-marca text-white" : "bg-chip text-foreground hover:bg-hundida"
                      }`}
                    >
                      {p}
                    </button>
                  ))}
                </div>
              </div>
            )}

            <div>
              <label
                htmlFor="cupon-mensaje"
                className={`block text-base font-medium ${c.destino === "pagina" ? "text-texto-3" : ""}`}
              >
                Mensaje de WhatsApp
              </label>
              <textarea
                id="cupon-mensaje"
                value={c.mensaje}
                maxLength={300}
                rows={2}
                disabled={c.destino === "pagina"}
                onChange={(e) => poner("mensaje", e.target.value)}
                aria-describedby={errores.mensaje ? "cupon-mensaje-error" : "cupon-marcas"}
                aria-invalid={errores.mensaje ? true : undefined}
                className={`${campo} field-sizing-content h-auto min-h-[4.5rem] resize-y py-2 leading-snug disabled:cursor-not-allowed disabled:opacity-55`}
              />
              {errores.mensaje ? (
                error("mensaje")
              ) : c.destino === "pagina" ? (
                <p id="cupon-marcas" className="mt-1 text-[15px] text-texto-2">
                  No se usa: el botón lleva a una página. Queda guardado por si vuelve a WhatsApp.
                </p>
              ) : (
                <p id="cupon-marcas" className="mt-1 text-[15px] text-texto-2">
                  <code className="rounded bg-chip px-1 font-mono text-[14px]">{"{codigo}"}</code>,{" "}
                  <code className="rounded bg-chip px-1 font-mono text-[14px]">{"{porcentaje}"}</code> y{" "}
                  <code className="rounded bg-chip px-1 font-mono text-[14px]">{"{horas}"}</code> se completan solos.
                </p>
              )}
            </div>

            <div>
              <label htmlFor="cupon-cerrar" className="block text-base font-medium">
                Texto del botón para cerrar
              </label>
              <input
                id="cupon-cerrar"
                value={c.cerrar}
                maxLength={30}
                onChange={(e) => poner("cerrar", e.target.value)}
                className={`${campo} h-10 sm:max-w-[16rem]`}
                {...invalido("cerrar")}
              />
              {error("cerrar")}
            </div>
          </fieldset>

          <div className="flex flex-wrap items-center gap-3 pt-1">
            <button
              type="submit"
              disabled={guardando || !cambiado}
              className="inline-flex h-11 items-center gap-2 rounded-lg bg-accion px-5 text-base font-semibold text-white hover:bg-accion-hover disabled:opacity-50"
            >
              {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
              Guardar
            </button>
            {cambiado && !guardando && (
              <button
                type="button"
                onClick={() => {
                  setC(guardado);
                  setEstado({});
                }}
                className="h-11 rounded-lg px-3 text-base text-texto-2 hover:text-foreground"
              >
                Descartar cambios
              </button>
            )}
            {estado.ok && !cambiado && (
              <p role="status" className="flex items-center gap-1.5 text-base text-muted-foreground">
                <Check className="h-4 w-4 text-verde-texto" />
                {estado.ok}
              </p>
            )}
            {estado.error && !Object.values(errores).some(Boolean) && (
              <p role="alert" className="basis-full text-base text-saldo-debe">
                {estado.error}
              </p>
            )}
          </div>
        </form>

        <VistaPrevia cupon={c} whatsapp={whatsapp} />
      </div>
    </section>
  );
}

/**
 * El aviso como lo ve la gente, la píldora que queda mientras corre y el
 * mensaje como llega a WhatsApp. Lo escrito a medias (un porcentaje borrado)
 * se dibuja con lo último que tiene sentido.
 */
function VistaPrevia({ cupon, whatsapp }: { cupon: CuponDeSalida; whatsapp: string }) {
  const c: CuponDeSalida = {
    ...cupon,
    titulo: cupon.titulo.trim() || "Sin título",
    codigo: cupon.codigo || "CODIGO",
    porcentaje: Number.isFinite(cupon.porcentaje) ? cupon.porcentaje : 0,
    horas: Number.isFinite(cupon.horas) && cupon.horas > 0 ? cupon.horas : 24,
    boton: cupon.boton.trim() || "…",
    cerrar: cupon.cerrar.trim() || "…",
  };
  const queda = c.horas * 3_600_000;
  // A una página con el enlace a medio escribir, el botón ya se dibuja como
  // el de una página (en el sitio volvería a WhatsApp, pero Go no deja
  // guardarlo así), y «Abrir la página» espera a que el enlace sirva.
  const aPagina = c.destino === "pagina";
  const paginaBien = aPagina && enlaceValido(c.enlace);
  const enlace = paginaBien ? c.enlace : whatsapp && !aPagina ? enlaceDelCupon(whatsapp, c) : "";
  const pieza: CuponDeSalida = aPagina && !paginaBien ? { ...c, enlace: "/" } : c;

  return (
    <div className="min-w-0 lg:sticky lg:top-4 lg:self-start">
      <p className="text-sm font-semibold uppercase tracking-[0.08em] text-texto-3">Vista previa</p>
      <div
        className={`mt-2 overflow-hidden rounded-xl shadow-[0_24px_50px_-24px_rgb(60_50_40/0.45)] ring-1 ring-linea transition-opacity ${
          c.activo ? "" : "opacity-55 grayscale"
        }`}
        aria-hidden
      >
        <PiezaDelCupon cupon={pieza} enlace={enlace || "/"} queda={queda} vistaPrevia />
      </div>

      {/* La píldora junto al flotante, como queda después de cerrarlo. */}
      <div className="mt-4 flex items-center justify-end gap-2.5 rounded-xl bg-hundida px-3 py-3" aria-hidden>
        <span className="flex h-8 items-center gap-1.5 rounded-full bg-oscuro-marca pl-2.5 pr-3 text-sm font-semibold text-white shadow">
          <Ticket className="h-4 w-4 text-marca-naranja" />
          <span className="tabular-nums">{c.porcentaje}&#8239;% off</span>
          <span className="font-normal text-white/70">· {tiempoRestante(queda - 19 * 60_000)}</span>
        </span>
        <span className="flex h-12 w-12 items-center justify-center rounded-full bg-whatsapp-boton text-white shadow">
          <MessageCircle className="h-6 w-6" />
        </span>
      </div>

      {aPagina ? (
        <div className="mt-4 flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 rounded-xl bg-hundida px-3 py-2.5 text-[15px]">
          <span className="text-texto-2">El botón lleva a</span>
          <span className="min-w-0 break-all font-mono font-medium">{c.enlace.trim() || "…"}</span>
        </div>
      ) : (
        <div className="mt-4 rounded-xl bg-[#e9e3d8] p-3 dark:bg-[#1b1915]">
          <p className="ml-auto w-fit max-w-[90%] rounded-lg rounded-tr-sm bg-[#d9fdd3] px-3 py-2 text-[15px] leading-snug text-[#111b21] shadow-sm dark:bg-[#144d37] dark:text-[#e9edef]">
            {rellenar(c.mensaje, c) || "…"}
          </p>
        </div>
      )}
      {enlace && (
        <a
          href={enlace}
          target={abreAparte(enlace) ? "_blank" : undefined}
          rel="noopener noreferrer"
          className="mt-1 inline-flex min-h-11 items-center gap-1.5 text-[15px] font-medium text-acento-texto underline-offset-4 hover:underline"
        >
          {aPagina ? "Abrir la página" : "Probar en WhatsApp"}
          <ExternalLink className="h-4 w-4" />
        </a>
      )}
    </div>
  );
}

/**
 * Una de las dos opciones de adónde lleva el botón: un radio de verdad
 * (flechas del teclado, lector de pantalla) con la forma de las fichas del
 * panel, para que se vea de un vistazo cuál está elegida.
 */
function Destino({
  valor,
  elegido,
  alElegir,
  icono,
  titulo,
  bajada,
}: {
  valor: DestinoDelCupon;
  elegido: DestinoDelCupon;
  alElegir: (d: DestinoDelCupon) => void;
  icono: React.ReactNode;
  titulo: string;
  bajada: string;
}) {
  const si = valor === elegido;
  return (
    <label
      className={`flex min-h-14 cursor-pointer items-center gap-3 rounded-xl p-3 ring-1 transition-colors has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring/40 ${
        si ? "bg-naranja-tenue ring-accion/60" : "bg-background ring-linea hover:bg-hundida"
      }`}
    >
      <input
        type="radio"
        name="cupon-destino"
        value={valor}
        checked={si}
        onChange={() => alElegir(valor)}
        className="sr-only"
      />
      <span
        className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-lg ${
          si ? "bg-accion text-white" : "bg-hundida text-texto-2"
        }`}
        aria-hidden
      >
        {icono}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-base font-medium">{titulo}</span>
        <span className="block text-[14px] text-texto-2">{bajada}</span>
      </span>
      {si && <Check className="h-5 w-5 shrink-0 text-acento-texto" aria-hidden />}
    </label>
  );
}
