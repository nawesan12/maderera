"use client";

import { useEffect, useMemo, useState } from "react";
import { Check, ExternalLink, Link2, Loader2, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { PAGINAS_FIJAS, esDeAfuera, nombreDeAfuera, nombreDelDestino, type Destino } from "@/lib/sitio/editables/destinos";
import { buscarProductosParaEnlace, destinosDelSitio } from "./actions";

function plano(v: string) {
  return v.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();
}

/** Las categorías, sucursales y eventos se piden una vez por pantalla. */
let conocidos: Promise<Destino[]> | null = null;
function destinosConocidos(): Promise<Destino[]> {
  conocidos ??= destinosDelSitio().catch(() => {
    conocidos = null;
    return [];
  });
  return conocidos;
}

/**
 * A dónde lleva un botón: el nombre de la página («Moldava») con su
 * dirección chica abajo, y «Cambiar» abre la lista. Escribir una dirección
 * queda como última opción, para un enlace de afuera.
 */
export function ElegirDestino({
  id,
  valor,
  deshabilitado,
  alElegir,
}: {
  id: string;
  valor: string;
  deshabilitado?: boolean;
  alElegir: (ruta: string) => void;
}) {
  const [abierto, setAbierto] = useState(false);
  const [extra, setExtra] = useState<Destino[]>([]);
  useEffect(() => {
    let vivo = true;
    void destinosConocidos().then((d) => vivo && setExtra(d));
    return () => {
      vivo = false;
    };
  }, []);
  const actual = nombreDelDestino(valor, extra);
  const afuera = esDeAfuera(valor);

  return (
    <>
      <div className="flex flex-wrap items-center gap-3 rounded-[10px] bg-hundida px-3.5 py-2.5">
        <Link2 className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
        <div className="min-w-0 flex-1">
          <p className="truncate text-base font-semibold">{actual?.nombre ?? (afuera ? nombreDeAfuera(valor) : "Una página del sitio")}</p>
          <p className="truncate text-sm text-muted-foreground">{valor}</p>
        </div>
        <Button id={id} type="button" variant="outline" onClick={() => setAbierto(true)} disabled={deshabilitado} className="h-11 px-4 text-base">
          Cambiar
        </Button>
      </div>
      {abierto && (
        <Lista
          valor={valor}
          extra={extra}
          alCerrar={() => setAbierto(false)}
          alElegir={(r) => {
            setAbierto(false);
            if (r !== valor) alElegir(r);
          }}
        />
      )}
    </>
  );
}

function Lista({
  valor,
  extra,
  alCerrar,
  alElegir,
}: {
  valor: string;
  extra: Destino[];
  alCerrar: () => void;
  alElegir: (ruta: string) => void;
}) {
  const [q, setQ] = useState("");
  const [productos, setProductos] = useState<Destino[]>([]);
  const [buscando, setBuscando] = useState(false);
  const [otra, setOtra] = useState(esDeAfuera(valor) ? valor : "");
  const [error, setError] = useState<string | null>(null);

  // Los productos se buscan en la API: son demasiados para traerlos todos.
  useEffect(() => {
    const t = q.trim();
    if (t.length < 2) return;
    let vivo = true;
    const espera = setTimeout(() => {
      setBuscando(true);
      void buscarProductosParaEnlace(t)
        .then((r) => vivo && setProductos(r))
        .finally(() => vivo && setBuscando(false));
    }, 250);
    return () => {
      vivo = false;
      clearTimeout(espera);
    };
  }, [q]);

  const grupos = useMemo(() => {
    const t = plano(q.trim());
    const todos = [...PAGINAS_FIJAS, ...extra, ...(t.length >= 2 ? productos : [])];
    const visibles = t ? todos.filter((d) => plano(d.nombre).includes(t) || plano(d.ruta).includes(t) || d.grupo === "Productos") : todos;
    const porGrupo = new Map<string, Destino[]>();
    for (const d of visibles) porGrupo.set(d.grupo, [...(porGrupo.get(d.grupo) ?? []), d]);
    return [...porGrupo.entries()];
  }, [q, extra, productos]);

  function usarOtra() {
    const v = otra.trim();
    if (!/^(https?:\/\/|mailto:|tel:)\S+$/i.test(v) && !v.startsWith("/")) {
      setError("Escribila completa, con https:// adelante.");
      return;
    }
    alElegir(v);
  }

  return (
    <Dialog open onOpenChange={(o) => !o && alCerrar()}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="text-xl">¿A dónde lleva?</DialogTitle>
        </DialogHeader>
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground" aria-hidden />
          <Input
            autoFocus
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Buscar una página o un producto"
            aria-label="Buscar una página o un producto"
            className="h-12 pl-10 text-base"
          />
          {buscando && <Loader2 className="absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-muted-foreground" aria-hidden />}
        </div>
        <div className="-mx-2 min-h-0 flex-1 overflow-y-auto px-2" aria-live="polite">
          {grupos.length === 0 && !buscando && <p className="py-6 text-center text-base text-muted-foreground">No hay ninguna página con ese nombre.</p>}
          {grupos.map(([grupo, lista]) => (
            <section key={grupo} className="pb-3">
              <h3 className="px-2 pb-1 pt-2 text-sm font-semibold text-muted-foreground">{grupo}</h3>
              <ul>
                {lista.map((d) => {
                  const elegido = d.ruta === valor;
                  return (
                    <li key={d.ruta}>
                      <button
                        type="button"
                        onClick={() => alElegir(d.ruta)}
                        aria-current={elegido ? "true" : undefined}
                        className={`flex min-h-12 w-full items-center justify-between gap-3 rounded-lg px-3 py-2 text-left transition-colors hover:bg-muted ${
                          elegido ? "bg-naranja-claro text-acento-sobre-claro" : ""
                        }`}
                      >
                        <span className="min-w-0">
                          <span className="block truncate text-base font-medium">{d.nombre}</span>
                          <span className="block truncate text-sm text-muted-foreground">{d.ruta}</span>
                        </span>
                        {elegido && <Check className="h-5 w-5 shrink-0" aria-label="Es el de ahora" />}
                      </button>
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
        </div>
        <div className="space-y-2 border-t border-linea-suave pt-3">
          <label htmlFor="otra-direccion" className="flex items-center gap-2 text-sm font-semibold">
            <ExternalLink className="h-4 w-4" aria-hidden />
            Otra dirección (de otro sitio)
          </label>
          <div className="flex gap-2">
            <Input
              id="otra-direccion"
              value={otra}
              onChange={(e) => {
                setOtra(e.target.value);
                setError(null);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  usarOtra();
                }
              }}
              inputMode="url"
              placeholder="https://…"
              aria-invalid={error ? true : undefined}
              className="h-11 text-base"
            />
            <Button type="button" variant="outline" className="h-11 px-4 text-base" onClick={usarOtra} disabled={!otra.trim()}>
              Usar
            </Button>
          </div>
          {error && (
            <p role="alert" className="text-sm font-medium text-destructive">
              {error}
            </p>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
