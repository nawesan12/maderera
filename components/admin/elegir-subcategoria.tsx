"use client";

import { useId, useRef, useState, useTransition } from "react";
import { Check, Loader2, Plus, X } from "lucide-react";
import { toast } from "sonner";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { crearSubcategoria } from "@/app/admin/productos/rubros/actions";
import { cn } from "@/lib/utils";

/** Una subcategoría para elegir: la forma de `GET /api/v1/admin/rubros`. */
export interface SubcategoriaElegible {
  id: string;
  categoryId: string;
  name: string;
  active: boolean;
}

/** El valor reservado de la opción «+ Nueva subcategoría». */
const NUEVA = "__nueva__";

/**
 * El desplegable de subcategoría, con «+ Nueva subcategoría» al final.
 *
 * La clienta (8/12/2026): «agregar la opción de meter subcategorías
 * editables en todos lados, más fácil». Cargando un producto, si la
 * subcategoría no existía había que dejarlo a medias, ir a Productos ›
 * Categorías, crearla y volver. Ahora se crea acá mismo y queda elegida.
 *
 * Muestra solo las de `categoriaId`. Un valor que no es de esa categoría (la
 * de antes de cambiar de categoría) cuenta como vacío, y es lo que viaja en
 * el campo oculto: un rubro de otra categoría dejaría al producto fuera de
 * los filtros del sitio.
 *
 * Uso, dentro de un formulario:
 *
 *   <Label htmlFor="rubro">Subcategoría</Label>
 *   <ElegirSubcategoria
 *     id="rubro"
 *     categoriaId={categoria}
 *     subcategorias={rubros}
 *     valor={rubro}
 *     alCambiar={setRubro}
 *   />
 *
 * Manda `subcategoryId` con el formulario (cambiá `name`, o pasá `name={null}`
 * para no mandar nada). Crear exige entrar a Productos; para quien no entra,
 * `puedeCrear={false}`.
 */
export function ElegirSubcategoria({
  categoriaId,
  subcategorias,
  valor,
  alCambiar,
  alCrear,
  id,
  name = "subcategoryId",
  vacia = "Sin subcategoría",
  permitirVacia = true,
  puedeCrear = true,
  className,
}: {
  categoriaId: string;
  /** Todas (también las de otras categorías y las apagadas): filtra sola. */
  subcategorias: SubcategoriaElegible[];
  /** El id elegido; "" es ninguna. */
  valor: string;
  alCambiar: (id: string) => void;
  /** Para sumar la nueva a la lista de quien la usa, si la guarda. */
  alCrear?: (nueva: SubcategoriaElegible) => void;
  /** El id del disparador, para el `htmlFor` de la etiqueta. */
  id?: string;
  /** El campo oculto que viaja con el formulario; null para no mandarlo. */
  name?: string | null;
  /** El texto de la opción vacía («Sin subcategoría», «Todas»). */
  vacia?: string;
  permitirVacia?: boolean;
  puedeCrear?: boolean;
  className?: string;
}) {
  // Las creadas acá, hasta que la página vuelva con la lista nueva.
  const [creadas, setCreadas] = useState<SubcategoriaElegible[]>([]);
  const [creando, setCreando] = useState(false);
  const [nombre, setNombre] = useState("");
  const [error, setError] = useState<string>();
  const [enCurso, empezar] = useTransition();
  const campo = useRef<HTMLInputElement>(null);
  const idError = useId();

  const conocidas = new Set(subcategorias.map((s) => s.id));
  const delaCategoria = [...subcategorias, ...creadas.filter((c) => !conocidas.has(c.id))].filter(
    (s) => s.categoryId === categoriaId,
  );
  const valido = delaCategoria.some((s) => s.id === valor) ? valor : "";
  const sinCategoria = !categoriaId;

  function abrirCreacion() {
    setCreando(true);
    setError(undefined);
    setNombre("");
  }

  function cerrarCreacion() {
    setCreando(false);
    setError(undefined);
  }

  function crear() {
    const limpio = nombre.trim();
    if (limpio.length < 2) {
      setError("Escribí el nombre.");
      campo.current?.focus();
      return;
    }
    empezar(async () => {
      const r = await crearSubcategoria(categoriaId, limpio);
      if (!r.id) {
        setError(r.error ?? "No se pudo crear. Probá de nuevo en un momento.");
        campo.current?.focus();
        return;
      }
      const nueva = { id: r.id, categoryId: categoriaId, name: r.nombre ?? limpio, active: true };
      setCreadas((c) => [...c, nueva]);
      alCrear?.(nueva);
      alCambiar(nueva.id);
      setCreando(false);
      toast.success(`Subcategoría «${nueva.name}» creada.`);
    });
  }

  return (
    <div className={cn("space-y-1.5", className)}>
      {name !== null && <input type="hidden" name={name} value={valido} />}

      {creando ? (
        <div className="flex items-center gap-2">
          <input
            ref={campo}
            id={id}
            value={nombre}
            onChange={(e) => {
              setNombre(e.target.value);
              setError(undefined);
            }}
            onKeyDown={(e) => {
              // Enter crea y no manda el formulario de afuera; Escape vuelve.
              if (e.key === "Enter") {
                e.preventDefault();
                crear();
              } else if (e.key === "Escape") {
                e.preventDefault();
                cerrarCreacion();
              }
            }}
            autoFocus
            maxLength={80}
            placeholder="Nombre de la subcategoría"
            aria-label="Nombre de la subcategoría nueva"
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? idError : undefined}
            disabled={enCurso}
            className="h-11 min-w-0 flex-1 rounded-lg border bg-card px-3 text-base outline-none focus:border-accion/60 focus:ring-3 focus:ring-accion/20"
          />
          <button
            type="button"
            onClick={crear}
            disabled={enCurso}
            aria-label="Crear subcategoría"
            className="boton-accion inline-flex h-11 shrink-0 items-center gap-1.5 rounded-lg px-3 text-base font-medium disabled:opacity-60"
          >
            {enCurso ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <Check className="h-4 w-4" aria-hidden="true" />}
            <span className="max-sm:sr-only">Crear</span>
          </button>
          <button
            type="button"
            onClick={cerrarCreacion}
            disabled={enCurso}
            aria-label="Cancelar"
            className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-hundida hover:text-foreground"
          >
            <X className="h-5 w-5" aria-hidden="true" />
          </button>
        </div>
      ) : (
        <Select
          value={valido}
          disabled={sinCategoria}
          onValueChange={(v) => {
            if (v === NUEVA) abrirCreacion();
            else alCambiar(typeof v === "string" ? v : "");
          }}
          items={Object.fromEntries([
            ["", sinCategoria ? "Elegí primero la categoría" : vacia],
            ...delaCategoria.map((s) => [s.id, s.active ? s.name : `${s.name} (apagada)`]),
            [NUEVA, "+ Nueva subcategoría"],
          ])}
        >
          <SelectTrigger id={id} className="h-11 w-full text-base">
            <SelectValue placeholder={vacia} />
          </SelectTrigger>
          <SelectContent>
            {permitirVacia && (
              <SelectItem value="" className="py-2 text-base text-muted-foreground">
                {vacia}
              </SelectItem>
            )}
            {delaCategoria.map((s) => (
              <SelectItem key={s.id} value={s.id} className="py-2 text-base">
                {s.name}
                {!s.active && <span className="text-sm text-muted-foreground">apagada</span>}
              </SelectItem>
            ))}
            {puedeCrear && (
              <>
                {(permitirVacia || delaCategoria.length > 0) && <SelectSeparator />}
                <SelectItem value={NUEVA} className="py-2 text-base font-medium text-brand-orange-dark dark:text-acento-texto">
                  <Plus className="h-4 w-4" aria-hidden="true" />
                  Nueva subcategoría
                </SelectItem>
              </>
            )}
          </SelectContent>
        </Select>
      )}

      {error && (
        <p id={idError} role="alert" className="text-sm text-saldo-debe">
          {error}
        </p>
      )}
    </div>
  );
}
