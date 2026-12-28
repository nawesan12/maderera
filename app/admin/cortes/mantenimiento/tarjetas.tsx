"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Check, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { Esquemas } from "@/lib/api/tipos";
import { cuantoFalta, metros } from "@/lib/mantenimiento";
import { borrarMantenimiento, guardarMantenimiento, hacerMantenimiento } from "./actions";

import { boton } from "@/components/ui/boton";
type Tarea = Esquemas["Mantenimiento"];
interface Sucursal {
  id: string;
  nombre: string;
}

const fecha = new Intl.DateTimeFormat("es-AR", {
  day: "numeric",
  month: "numeric",
  year: "2-digit",
  timeZone: "America/Argentina/Buenos_Aires",
});

const COLOR = {
  bien: "estado-ok",
  cerca: "estado-espera",
  vencido: "estado-problema",
} as const;

function textoDelEstado(t: Tarea): string {
  const x = cuantoFalta(t);
  return x.charAt(0).toUpperCase() + x.slice(1);
}

/** Una tarea: cuánto lleva, cuánto falta, «Hecho» y el registro. */
export function TarjetaDeMantenimiento({ t, sucursales }: { t: Tarea; sucursales: Sucursal[] }) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  const [haciendo, setHaciendo] = useState(false);
  const [editando, setEditando] = useState(false);
  const [nota, setNota] = useState("");
  const pct = Math.min(100, Math.round((t.metros / t.cadaMetros) * 100));

  function hecho() {
    empezar(async () => {
      const r = await hacerMantenimiento(t.id, nota);
      if (r.error) {
        toast.error(r.error);
        return;
      }
      toast.success(r.ok);
      setHaciendo(false);
      setNota("");
      router.refresh();
    });
  }

  return (
    <li className={`${t.estado === "bien" ? "tarjeta" : "tarjeta-atencion"} flex flex-col gap-4 p-5`}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-xl font-semibold leading-tight">{t.tarea}</h2>
          <p className="text-base text-muted-foreground">
            {t.maquina}
            {t.sucursal ? ` · ${t.sucursal}` : ""} · cada {metros(t.cadaMetros)}
          </p>
        </div>
        <button
          type="button"
          onClick={() => setEditando(true)}
          aria-label={`Cambiar ${t.tarea}`}
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-foreground"
        >
          <Pencil className="h-5 w-5" />
        </button>
      </div>

      <div className={COLOR[t.estado]}>
        <p className="flex flex-wrap items-baseline justify-between gap-x-3">
          <span className="tabular text-3xl font-bold">{metros(t.metros)}</span>
          <span className="text-lg font-semibold text-[var(--estado-tinta)]">{textoDelEstado(t)}</span>
        </p>
        <div
          className="mt-2 h-3 overflow-hidden rounded-full bg-hundida"
          role="progressbar"
          aria-valuemin={0}
          aria-valuemax={t.cadaMetros}
          aria-valuenow={Math.round(t.metros)}
          aria-label={`${metros(t.metros)} de ${metros(t.cadaMetros)}`}
        >
          <div className="h-full rounded-full bg-[var(--estado-acento)]" style={{ width: `${pct}%` }} />
        </div>
        <p className="mt-1.5 text-sm text-muted-foreground">
          {t.ultimoAt ? `Última vez el ${fecha.format(new Date(t.ultimoAt))}${t.ultimoPor ? `, ${t.ultimoPor}` : ""}` : `Contando desde el ${fecha.format(new Date(t.desde))}`}
        </p>
      </div>

      <button
        type="button"
        onClick={() => setHaciendo(true)}
        className={`${t.estado === "bien" ? "tarjeta-hundida" : "boton-accion"} inline-flex h-12 items-center justify-center gap-2 rounded-xl px-4 text-base font-semibold`}
      >
        <Check className="h-5 w-5" aria-hidden />
        Hecho: volver a cero
      </button>

      {t.hechos.length > 0 && (
        <details>
          <summary className="flex min-h-11 cursor-pointer items-center text-base font-medium text-muted-foreground hover:text-foreground">
            Las últimas veces
          </summary>
          <ul className="mt-1 divide-y divide-linea text-base">
            {t.hechos.map((h) => (
              <li key={h.id} className="flex flex-wrap justify-between gap-x-3 py-2">
                <span>
                  {fecha.format(new Date(h.at))}
                  {h.por ? ` · ${h.por}` : ""}
                  {h.nota ? <span className="block text-sm text-muted-foreground">{h.nota}</span> : null}
                </span>
                <span className="tabular font-medium">{metros(h.metros)}</span>
              </li>
            ))}
          </ul>
        </details>
      )}

      {haciendo && (
        <Dialog open onOpenChange={(a) => !a && setHaciendo(false)}>
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle className="text-xl font-bold">{t.tarea}</DialogTitle>
            </DialogHeader>
            <form
              className="space-y-4"
              onSubmit={(e) => {
                e.preventDefault();
                hecho();
              }}
            >
              <p className="text-lg">
                Con <strong className="tabular">{metros(t.metros)}</strong> cortados. El contador vuelve a cero.
              </p>
              <label className="block">
                <span className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">Nota</span>
                <input
                  value={nota}
                  onChange={(e) => setNota(e.target.value)}
                  maxLength={300}
                  placeholder="Sierra nueva, la afiló…"
                  className="mt-1.5 h-12 w-full rounded-lg border border-linea bg-background px-3 text-base"
                />
              </label>
              <button
                type="submit"
                disabled={pendiente}
                className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl text-lg font-semibold disabled:opacity-50"
              >
                {pendiente ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden /> : <Check className="h-5 w-5" aria-hidden />}
                Anotar y volver a cero
              </button>
            </form>
          </DialogContent>
        </Dialog>
      )}

      {editando && <EditorDeTarea t={t} sucursales={sucursales} alCerrar={() => setEditando(false)} />}
    </li>
  );
}

/** «Sumar una tarea»: máquina, qué se le hace y cada cuántos metros. */
export function NuevoMantenimiento({ sucursales }: { sucursales: Sucursal[] }) {
  const [abierto, setAbierto] = useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="boton-accion inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-semibold"
      >
        <Plus className="h-5 w-5" aria-hidden />
        Sumar una tarea
      </button>
      {abierto && <EditorDeTarea sucursales={sucursales} alCerrar={() => setAbierto(false)} />}
    </>
  );
}

function EditorDeTarea({ t, sucursales, alCerrar }: { t?: Tarea; sucursales: Sucursal[]; alCerrar: () => void }) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  const [maquina, setMaquina] = useState(t?.maquina ?? "Seccionadora");
  const [tarea, setTarea] = useState(t?.tarea ?? "Afilar la sierra");
  const [sucursal, setSucursal] = useState(t?.branchId ?? "");
  const [cada, setCada] = useState(t ? String(t.cadaMetros) : "");
  const [error, setError] = useState<{ campo?: string; texto: string } | null>(null);
  const [borrar, setBorrar] = useState(false);
  const campo = "mt-1.5 h-12 w-full rounded-lg border border-linea bg-background px-3 text-base";
  const rotulo = "text-sm font-semibold uppercase tracking-wide text-muted-foreground";

  function guardar() {
    empezar(async () => {
      const r = await guardarMantenimiento({
        ...(t ? { id: t.id } : {}),
        maquina,
        tarea,
        ...(sucursal ? { sucursal } : {}),
        cadaMetros: Number(cada.replace(/\./g, "").replace(",", ".")),
      });
      if (r.error) {
        setError({ campo: r.campo, texto: r.error });
        return;
      }
      toast.success(r.ok);
      alCerrar();
      router.refresh();
    });
  }

  return (
    <Dialog open onOpenChange={(a) => !a && alCerrar()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-xl font-bold">{t ? "Cambiar la tarea" : "Tarea nueva"}</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-3.5"
          onSubmit={(e) => {
            e.preventDefault();
            guardar();
          }}
        >
          <label className="block">
            <span className={rotulo}>Máquina</span>
            <input value={maquina} onChange={(e) => setMaquina(e.target.value)} maxLength={80} className={campo} aria-invalid={error?.campo === "maquina" || undefined} />
          </label>
          <label className="block">
            <span className={rotulo}>Qué se le hace</span>
            <input value={tarea} onChange={(e) => setTarea(e.target.value)} maxLength={120} className={campo} aria-invalid={error?.campo === "tarea" || undefined} />
          </label>
          <div className="flex gap-3">
            <label className="block flex-1">
              <span className={rotulo}>Cada (metros)</span>
              <input
                inputMode="numeric"
                value={cada}
                onChange={(e) => setCada(e.target.value)}
                placeholder="800"
                className={`${campo} tabular text-right`}
                aria-invalid={error?.campo === "cadaMetros" || undefined}
              />
            </label>
            <label className="block flex-1">
              <span className={rotulo}>Sucursal</span>
              <select value={sucursal} onChange={(e) => setSucursal(e.target.value)} className={campo}>
                <option value="">Todas</option>
                {sucursales.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.nombre}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {error && (
            <p role="alert" className="text-base font-medium text-destructive">
              {error.texto}
            </p>
          )}
          <button
            type="submit"
            disabled={pendiente}
            className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl text-lg font-semibold disabled:opacity-50"
          >
            {pendiente && <Loader2 className="h-5 w-5 animate-spin" aria-hidden />}
            Guardar
          </button>
          {t &&
            (borrar ? (
              <div className="flex items-center justify-end gap-2">
                <span className="text-base">¿Sacarla?</span>
                <button type="button" onClick={() => setBorrar(false)} className="h-11 rounded-lg px-3 text-base font-medium hover:bg-hundida">
                  No
                </button>
                <button
                  type="button"
                  onClick={() =>
                    empezar(async () => {
                      const r = await borrarMantenimiento(t.id);
                      if (r.error) toast.error(r.error);
                      else toast.success(r.ok);
                      alCerrar();
                      router.refresh();
                    })
                  }
                  className={boton({ tono: "peligro", tamano: "grande" })}
                >
                  Sí, sacar
                </button>
              </div>
            ) : (
              <button
                type="button"
                onClick={() => setBorrar(true)}
                className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground"
              >
                <Trash2 className="h-5 w-5" aria-hidden />
                Sacar esta tarea
              </button>
            ))}
        </form>
      </DialogContent>
    </Dialog>
  );
}
