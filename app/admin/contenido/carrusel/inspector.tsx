"use client";

import { useId, type ComponentType, type ReactNode } from "react";
import {
  CalendarDays,
  Copy,
  ExternalLink,
  ImageIcon,
  ImageOff,
  Link2,
  Loader2,
  Monitor,
  RotateCcw,
  Smartphone,
  Trash2,
  Type,
  Upload,
  X,
} from "lucide-react";
import { Switch } from "@/components/ui/switch";
import { claseDeFamilia } from "@/components/admin/etiqueta-estado";
import { esEnlaceExterno, normalizarEnlace } from "@/lib/banner-texto";
import { PosicionDelTexto } from "../banners/posicion-texto";
import {
  ESTADOS,
  LARGOS,
  finDeMes,
  sumarDias,
  type Diapositiva,
  type Estado,
  type Modo,
  type Problemas,
} from "./diapositiva";

type Icono = ComponentType<{ className?: string }>;

/**
 * Todo lo de la diapositiva elegida, en una columna: lo mismo que se escribe
 * sobre la vista previa (para el teclado y para el teléfono, donde la foto se
 * ve chica), y lo que no se ve en ella: el enlace, las imágenes y las fechas.
 *
 * Arriba de todo, lo que se hace con la diapositiva entera: prenderla,
 * duplicarla, borrarla.
 */
export function Inspector({
  d,
  numero,
  total,
  estado,
  hoy,
  problemas,
  imagen,
  imagenMovil,
  alCambiar,
  alPrender,
  alDuplicar,
  alBorrar,
  alElegirImagen,
  alQuitarMovil,
  duplicando,
  destinos = [],
}: {
  destinos?: { texto: string; enlace: string }[];
  d: Diapositiva;
  numero: number;
  total: number;
  estado: Estado;
  hoy: string;
  problemas: Problemas;
  imagen: string | null;
  imagenMovil: string | null;
  alCambiar: (parche: Partial<Diapositiva>) => void;
  alPrender: (activo: boolean) => void;
  alDuplicar: () => void;
  alBorrar: () => void;
  alElegirImagen: (f: File, cual: "computadora" | "celular") => void;
  alQuitarMovil: () => void;
  duplicando: boolean;
}) {
  const conTexto = d.modo === "texto";
  const idPosicion = useId();
  const enlaceNormal = normalizarEnlace(d.enlace);

  return (
    <aside aria-labelledby="titulo-inspector" className="tarjeta min-w-0 divide-y divide-linea-suave">
      {/* Lo que se hace con la diapositiva entera. */}
      <div className="space-y-4 p-4 sm:p-5">
        <div className="flex items-center justify-between gap-3">
          <h2 id="titulo-inspector" className="text-[19px] font-bold tracking-tight">
            Diapositiva {numero}
            <span className="font-normal text-muted-foreground"> de {total}</span>
          </h2>
          <span
            className={`${claseDeFamilia(ESTADOS[estado].clave)} inline-flex shrink-0 items-center rounded-full bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-medium text-[var(--estado-tinta)]`}
          >
            {ESTADOS[estado].texto}
          </span>
        </div>

        <label className="ficha-interruptor flex cursor-pointer items-center gap-3 rounded-xl p-3.5">
          <span className="min-w-0 flex-1">
            <span className="block text-[15px] font-semibold leading-tight">
              {d.activo ? "Prendida" : "Apagada"}
            </span>
            <span className="block text-sm text-muted-foreground">
              {d.activo
                ? estado === "al_aire"
                  ? "Sale en la portada"
                  : estado === "programada"
                    ? `Sale el ${dia(d.desde)}`
                    : `Terminó el ${dia(d.hasta)}`
                : "No sale en la portada"}
            </span>
          </span>
          <Switch checked={d.activo} onCheckedChange={(v) => alPrender(v)} aria-label="Prendida en la portada" />
        </label>

        {/* Vencida y prendida: ya no sale y nadie se enteraba (22/12/2026).
            Un toque le saca la fecha de fin y vuelve a la portada. */}
        {estado === "vencida" && (
          <button
            type="button"
            onClick={() => alCambiar({ hasta: "" })}
            className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-(--accion) px-4 text-base font-semibold text-white transition-colors hover:opacity-90 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accion"
          >
            <RotateCcw className="h-5 w-5" aria-hidden />
            Que vuelva a salir
          </button>
        )}

        <div className="grid grid-cols-2 gap-2">
          <Boton icono={duplicando ? Cargando : Copy} onClick={alDuplicar} disabled={duplicando}>
            Duplicar
          </Boton>
          <Boton icono={Trash2} onClick={alBorrar} peligro>
            Borrar
          </Boton>
        </div>
      </div>

      <Bloque titulo="Qué muestra" icono={conTexto ? Type : ImageIcon}>
        <div role="radiogroup" aria-label="Qué muestra" className="grid grid-cols-2 gap-2">
          {(
            [
              ["texto", "Con texto", Type],
              ["imagen", "Solo imagen", ImageIcon],
            ] as const
          ).map(([valor, texto, I]) => (
            <label
              key={valor}
              className="ficha-opcion flex cursor-pointer items-center gap-2 rounded-xl px-3 py-3 text-[15px] font-semibold leading-tight"
            >
              <input
                type="radio"
                name={`modo-${d.id}`}
                value={valor}
                checked={d.modo === valor}
                onChange={() => alCambiar({ modo: valor as Modo })}
                className="sr-only"
              />
              <I className="h-5 w-5 opacity-80" />
              {texto}
            </label>
          ))}
        </div>

        {conTexto ? (
          <>
            <Campo
              etiqueta="Título"
              valor={d.titulo}
              alCambiar={(v) => alCambiar({ titulo: v })}
              largo={LARGOS.titulo}
              error={problemas.titulo}
              campo="titulo"
            />
            <Campo etiqueta="Bajada" valor={d.bajada} alCambiar={(v) => alCambiar({ bajada: v })} largo={LARGOS.bajada} />
            <Campo
              etiqueta="Etiqueta"
              valor={d.etiqueta}
              alCambiar={(v) => alCambiar({ etiqueta: v })}
              largo={LARGOS.etiqueta}
              placeholder="Promoción"
            />
            <div>
              <p id={idPosicion} className="text-base font-medium">
                Dónde va el texto
              </p>
              <div className="mt-1.5">
                <PosicionDelTexto
                  valor={d.posicionTexto}
                  alCambiar={(p) => alCambiar({ posicionTexto: p })}
                  idEtiqueta={idPosicion}
                />
              </div>
            </div>
          </>
        ) : (
          // Lo que dice la imagen, para quien no la ve: el lector de pantalla
          // lo lee como el nombre de la diapositiva.
          <Campo
            etiqueta="Qué dice la imagen"
            valor={d.bajada}
            alCambiar={(v) => alCambiar({ bajada: v })}
            largo={LARGOS.bajada}
            placeholder="15% en placas de yeso hasta el 31/12"
          />
        )}
      </Bloque>

      <Bloque titulo="Imágenes" icono={ImageIcon}>
        {/* 3 a 1 de ancho: con 12:5 y 4:5, las dos quedan del mismo alto y
            cada una con la forma que tiene en el sitio. */}
        <div className="grid grid-cols-[minmax(0,3fr)_minmax(0,1fr)] gap-3">
          <ElegirFoto
            etiqueta="Computadora"
            icono={Monitor}
            url={imagen}
            proporcion="aspect-[12/5]"
            alElegir={(f) => alElegirImagen(f, "computadora")}
            error={problemas.imagen}
          />
          <ElegirFoto
            etiqueta="Celular"
            icono={Smartphone}
            url={imagenMovil}
            proporcion="aspect-[4/5]"
            heredada={imagen}
            alElegir={(f) => alElegirImagen(f, "celular")}
            alQuitar={imagenMovil ? alQuitarMovil : undefined}
          />
        </div>
        <p className="text-sm text-muted-foreground">1920 × 800 y 1080 × 1350. Se pueden soltar sobre la vista previa.</p>
      </Bloque>

      <Bloque titulo="Enlace" icono={Link2}>
        {destinos.length > 0 && (
          <div>
            <label htmlFor={`destino-${d.id}`} className="block text-base font-medium">
              {conTexto ? "El botón lleva a" : "Al tocar la imagen, lleva a"}
            </label>
            <select
              id={`destino-${d.id}`}
              value={destinos.some((x) => x.enlace === d.enlace.trim()) ? d.enlace.trim() : ""}
              onChange={(e) => e.target.value && alCambiar({ enlace: e.target.value })}
              className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
            >
              <option value="">{d.enlace.trim() ? "Otra dirección (abajo)" : "Elegí una página…"}</option>
              {destinos.map((x) => (
                <option key={x.enlace} value={x.enlace}>
                  {x.texto}
                </option>
              ))}
            </select>
          </div>
        )}
        <Campo
          etiqueta={destinos.length > 0 ? "O escribí la dirección" : conTexto ? "A dónde lleva el botón" : "Al tocar la imagen, lleva a"}
          valor={d.enlace}
          alCambiar={(v) => alCambiar({ enlace: v })}
          largo={LARGOS.enlace}
          placeholder="/catalogo?cat=construccion-en-seco"
          modoUrl
          error={problemas.enlace}
          campo="enlace"
          nota={
            !problemas.enlace && esEnlaceExterno(enlaceNormal) ? (
              <>
                <ExternalLink className="h-4 w-4 shrink-0" aria-hidden />
                Se abre en otra pestaña
              </>
            ) : conTexto && !d.enlace.trim() ? (
              "Sin enlace no hay botón."
            ) : null
          }
        />
        {conTexto && d.enlace.trim() && (
          <Campo
            etiqueta="Texto del botón"
            valor={d.textoEnlace}
            alCambiar={(v) => alCambiar({ textoEnlace: v })}
            largo={LARGOS.textoEnlace}
            placeholder="Ver más"
          />
        )}
      </Bloque>

      <Bloque titulo="Cuándo sale" icono={CalendarDays}>
        <Programar d={d} hoy={hoy} alCambiar={alCambiar} error={problemas.hasta} />
      </Bloque>
    </aside>
  );
}

function Cargando({ className }: { className?: string }) {
  return <Loader2 className={`${className} animate-spin`} />;
}

function dia(fecha: string): string {
  if (!fecha) return "";
  const [, m, d] = fecha.split("-");
  return `${d}/${m}`;
}

function Bloque({ titulo, icono: I, children }: { titulo: string; icono: Icono; children: ReactNode }) {
  return (
    <section className="space-y-4 p-4 sm:p-5">
      <h3 className="flex items-center gap-2.5 text-base font-bold">
        <span className="ficha-icono flex h-8 w-8 shrink-0 items-center justify-center rounded-lg">
          <I className="h-4 w-4" />
        </span>
        {titulo}
      </h3>
      {children}
    </section>
  );
}

function Boton({
  icono: I,
  children,
  onClick,
  disabled,
  peligro,
}: {
  icono: Icono;
  children: ReactNode;
  onClick: () => void;
  disabled?: boolean;
  peligro?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className={`inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-linea px-3 text-[15px] font-medium transition-colors hover:bg-hundida focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-accion disabled:opacity-60 ${
        peligro ? "text-destructive" : ""
      }`}
    >
      <I className="h-4 w-4" />
      {children}
    </button>
  );
}

/** Un campo de texto, con el error o una nota chica debajo. */
function Campo({
  etiqueta,
  valor,
  alCambiar,
  largo,
  placeholder,
  error,
  nota,
  campo,
  modoUrl = false,
}: {
  etiqueta: string;
  valor: string;
  alCambiar: (v: string) => void;
  largo: number;
  placeholder?: string;
  error?: string;
  nota?: ReactNode;
  /** Para que el editor encuentre el campo con error y le dé el foco. */
  campo?: string;
  modoUrl?: boolean;
}) {
  const id = useId();
  const abajo = error ?? nota;
  return (
    <div data-campo={campo}>
      <label htmlFor={id} className="block text-base font-medium">
        {etiqueta}
      </label>
      <input
        id={id}
        type="text"
        value={valor}
        onChange={(e) => alCambiar(e.target.value)}
        maxLength={largo}
        placeholder={placeholder}
        inputMode={modoUrl ? "url" : undefined}
        autoCapitalize={modoUrl ? "none" : undefined}
        autoCorrect={modoUrl ? "off" : undefined}
        spellCheck={modoUrl ? false : undefined}
        aria-invalid={error ? true : undefined}
        aria-describedby={abajo ? `${id}-nota` : undefined}
        className={`mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base outline-none focus:border-accion/60 focus:ring-3 focus:ring-accion/20 ${
          error ? "border-destructive" : ""
        }`}
      />
      {abajo && (
        <p
          id={`${id}-nota`}
          role={error ? "alert" : undefined}
          className={`mt-1.5 flex items-center gap-1.5 text-[15px] ${error ? "text-destructive" : "text-muted-foreground"}`}
        >
          {abajo}
        </p>
      )}
    </div>
  );
}

/** Una de las dos imágenes: la miniatura, y tocarla la cambia. */
function ElegirFoto({
  etiqueta,
  icono: I,
  url,
  proporcion,
  heredada,
  alElegir,
  alQuitar,
  error,
}: {
  etiqueta: string;
  icono: Icono;
  url: string | null;
  proporcion: string;
  /** Sin imagen propia, la que se usa en su lugar (la del celular usa la de la computadora). */
  heredada?: string | null;
  alElegir: (f: File) => void;
  alQuitar?: () => void;
  error?: string;
}) {
  const id = useId();
  return (
    <div className="min-w-0" data-campo={error ? "imagen" : undefined}>
      <p id={id} className="flex items-center gap-1.5 text-[15px] font-medium">
        <I className="h-4 w-4 text-muted-foreground" aria-hidden />
        {etiqueta}
      </p>
      <div className="relative mt-1.5">
        <label
          className={`group relative flex ${proporcion} w-full cursor-pointer items-center justify-center overflow-hidden rounded-lg bg-hundida focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-accion ${
            error ? "ring-2 ring-destructive" : ""
          }`}
        >
          {url ? (
            // Una vista local (blob:) no pasa por el optimizador de Next.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={url} alt="" className="h-full w-full object-cover" />
          ) : heredada ? (
            // Cómo la va a recortar el teléfono, apagada: no es suya.
            <>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={heredada} alt="" className="h-full w-full object-cover opacity-45 grayscale-[35%]" />
              <span className="absolute top-1.5 left-1/2 -translate-x-1/2 rounded-full bg-black/60 px-2 py-0.5 text-[12px] font-semibold whitespace-nowrap text-white">
                La misma
              </span>
            </>
          ) : (
            <span className="flex flex-col items-center gap-1 px-2 text-center text-[13px] leading-tight text-muted-foreground">
              <ImageOff className="h-5 w-5" aria-hidden />
              Sin imagen
            </span>
          )}
          <span className="absolute inset-x-0 bottom-0 flex items-center justify-center gap-1.5 bg-black/55 py-1.5 text-[13px] font-semibold text-white opacity-90 transition-opacity group-hover:opacity-100">
            <Upload className="h-3.5 w-3.5" aria-hidden />
            {url ? "Cambiar" : "Elegir"}
          </span>
          <input
            type="file"
            aria-label={`${url ? "Cambiar" : "Elegir"} la imagen ${etiqueta === "Celular" ? "del celular" : "de la computadora"}`}
            aria-invalid={error ? true : undefined}
            accept="image/jpeg,image/png,image/webp,image/avif,image/heic,image/heif"
            className="sr-only"
            onChange={(e) => {
              const f = e.currentTarget.files?.[0];
              e.currentTarget.value = "";
              if (f) alElegir(f);
            }}
          />
        </label>
        {alQuitar && (
          <button
            type="button"
            onClick={alQuitar}
            aria-label={`Sacar la imagen del ${etiqueta.toLowerCase()}`}
            className="absolute top-1.5 right-1.5 flex h-8 w-8 items-center justify-center rounded-full bg-black/60 text-white transition-colors hover:bg-black/80 focus-visible:outline-3 focus-visible:outline-accion"
          >
            <X className="h-4 w-4" aria-hidden />
          </button>
        )}
      </div>
      {error && (
        <p role="alert" className="mt-1.5 text-[15px] text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

/**
 * Las fechas, con atajos para lo de todos los días: una promoción de una
 * semana, de quince días o hasta fin de mes. «Siempre» las borra. Debajo,
 * dicho en una frase, lo que va a pasar.
 */
function Programar({
  d,
  hoy,
  alCambiar,
  error,
}: {
  d: Diapositiva;
  hoy: string;
  alCambiar: (parche: Partial<Diapositiva>) => void;
  error?: string;
}) {
  const idDesde = useId();
  const idHasta = useId();
  const atajos = [
    { texto: "Siempre", desde: "", hasta: "" },
    { texto: "7 días", desde: hoy, hasta: sumarDias(hoy, 6) },
    { texto: "15 días", desde: hoy, hasta: sumarDias(hoy, 14) },
    { texto: "Fin de mes", desde: hoy, hasta: finDeMes(hoy) },
  ];
  const frase =
    !d.desde && !d.hasta
      ? "Sale mientras esté prendida."
      : d.desde && d.hasta
        ? `Sale del ${dia(d.desde)} al ${dia(d.hasta)} y después se apaga sola.`
        : d.desde
          ? `Sale desde el ${dia(d.desde)}, sin fecha de fin.`
          : `Sale hasta el ${dia(d.hasta)} y después se apaga sola.`;

  return (
    <div className="space-y-4">
      <div role="group" aria-label="Atajos de fechas" className="flex flex-wrap gap-2">
        {atajos.map((a) => {
          const elegido = d.desde === a.desde && d.hasta === a.hasta;
          return (
            <button
              key={a.texto}
              type="button"
              aria-pressed={elegido}
              onClick={() => alCambiar({ desde: a.desde, hasta: a.hasta })}
              className={`h-10 rounded-full px-3.5 text-[15px] font-medium transition-colors focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-accion ${
                elegido ? "bg-(--accion) text-white" : "bg-hundida hover:bg-muted"
              }`}
            >
              {a.texto}
            </button>
          );
        })}
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label htmlFor={idDesde} className="block text-base font-medium">
            Empieza
          </label>
          <FechaConBorrar id={idDesde} valor={d.desde} alCambiar={(v) => alCambiar({ desde: v })} nombre="el comienzo" />
        </div>
        <div data-campo="hasta">
          <label htmlFor={idHasta} className="block text-base font-medium">
            Termina
          </label>
          <FechaConBorrar
            id={idHasta}
            valor={d.hasta}
            min={d.desde || undefined}
            alCambiar={(v) => alCambiar({ hasta: v })}
            nombre="el final"
            error={error}
          />
        </div>
      </div>
      {error ? (
        <p role="alert" className="text-[15px] text-destructive">
          {error}
        </p>
      ) : (
        <p className="text-[15px] text-muted-foreground" aria-live="polite">
          {frase}
        </p>
      )}
    </div>
  );
}

function FechaConBorrar({
  id,
  valor,
  alCambiar,
  min,
  nombre,
  error,
}: {
  id: string;
  valor: string;
  alCambiar: (v: string) => void;
  min?: string;
  nombre: string;
  error?: string;
}) {
  return (
    <div className="relative mt-1">
      <input
        id={id}
        type="date"
        value={valor}
        min={min}
        onChange={(e) => alCambiar(e.target.value)}
        aria-invalid={error ? true : undefined}
        className={`tabular h-11 w-full min-w-0 rounded-lg border bg-background pr-9 pl-3 text-base outline-none focus:border-accion/60 focus:ring-3 focus:ring-accion/20 ${
          error ? "border-destructive" : ""
        } ${valor ? "" : "text-muted-foreground"}`}
      />
      {valor && (
        <button
          type="button"
          onClick={() => alCambiar("")}
          aria-label={`Sacar ${nombre}`}
          className="absolute top-1/2 right-1.5 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:bg-hundida hover:text-foreground"
        >
          <X className="h-4 w-4" aria-hidden />
        </button>
      )}
    </div>
  );
}
