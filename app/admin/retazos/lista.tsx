"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Barcode, Check, Loader2, Plus, Trash2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Opciones } from "@/components/admin/opciones";
import { medidaDeRetazo } from "@/lib/retazos";
import { cambiarRetazo, guardarRetazo, type Retazo } from "./actions";

/**
 * Cada retazo con lo que se busca de un vistazo: la medida grande, el
 * material y el código que está escrito en el pedazo. «Se vendió» y «Se
 * tiró» lo sacan de la lista, con Deshacer.
 */
export function ListaDeRetazos({ retazos, buscado }: { retazos: Retazo[]; buscado: string | null }) {
  if (retazos.length === 0) {
    return (
      <p className="tarjeta-hundida rounded-xl px-4 py-4 text-base font-medium">
        {buscado ? `No hay retazos para ${buscado}.` : "Todavía no hay retazos guardados."}
      </p>
    );
  }
  return (
    <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {retazos.map((r) => (
        <TarjetaDeRetazo key={r.id} r={r} />
      ))}
    </ul>
  );
}

function TarjetaDeRetazo({ r }: { r: Retazo }) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();

  function cambiar(estado: "vendido" | "descartado") {
    empezar(async () => {
      const res = await cambiarRetazo(r.id, estado);
      if (res.error) {
        toast.error(res.error, { id: `retazo-${r.id}` });
        return;
      }
      router.refresh();
      let usado = false;
      toast.success(res.ok, {
        id: `retazo-${r.id}`,
        duration: 10_000,
        classNames: { title: "text-base", actionButton: "!h-10 !px-4 !text-base !font-semibold" },
        action: {
          label: "Deshacer",
          onClick: async () => {
            if (usado) return;
            usado = true;
            const vuelta = await cambiarRetazo(r.id, "disponible");
            if (vuelta.error) toast.error(vuelta.error);
            router.refresh();
          },
        },
      });
    });
  }

  return (
    <li className="tarjeta flex flex-col gap-3 p-4">
      <div className="flex items-baseline justify-between gap-3">
        <p className="tabular text-2xl font-semibold">{medidaDeRetazo(r.largo, r.ancho)}</p>
        <span className="codigo shrink-0 rounded-md bg-hundida px-2 py-0.5 text-base font-semibold">{r.codigo}</span>
      </div>
      <div>
        <p className="text-base font-medium">{r.material}</p>
        <p className="text-sm text-muted-foreground">{r.sucursal}</p>
        {r.corte && r.corteId && (
          <Link
            href={`/admin/cortes/${r.corteId}`}
            className="-my-1 inline-flex min-h-11 items-center gap-1 text-sm text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
          >
            Del corte <span className="codigo">{r.corte}</span>
          </Link>
        )}
        {r.notas && <p className="whitespace-pre-line mt-1 text-sm text-muted-foreground">{r.notas}</p>}
      </div>
      {r.estado === "disponible" && (
        <div className="mt-auto flex gap-2">
          <button
            type="button"
            disabled={pendiente}
            onClick={() => cambiar("vendido")}
            className="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-lg bg-hundida px-3 text-base font-medium hover:bg-muted disabled:opacity-50"
          >
            {pendiente ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" /> : <Check className="h-5 w-5" aria-hidden="true" />}
            Se vendió
          </button>
          <button
            type="button"
            disabled={pendiente}
            onClick={() => cambiar("descartado")}
            className="inline-flex h-11 items-center justify-center gap-2 rounded-lg px-3 text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-50"
          >
            <Trash2 className="h-5 w-5" aria-hidden="true" />
            Se tiró
          </button>
          {/* La etiqueta con código de barras para pegar en el pedazo (76). */}
          <a
            href={`/etiquetas-de-retazos?r=${r.id}`}
            target="_blank"
            aria-label={`Etiqueta de ${r.codigo}`}
            className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-foreground"
          >
            <Barcode className="h-5 w-5" aria-hidden="true" />
          </a>
        </div>
      )}
    </li>
  );
}

const leerMm = (t: string) => {
  const n = Number(t.trim().replace(/\./g, "").replace(",", "."));
  return Number.isFinite(n) ? Math.round(n) : NaN;
};

/** Cargar un retazo a mano: de qué es, la medida y dónde queda. */
export function GuardarRetazo({ sucursales }: { sucursales: { id: string; nombre: string }[] }) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [material, setMaterial] = useState("");
  const [largo, setLargo] = useState("");
  const [ancho, setAncho] = useState("");
  const [sucursal, setSucursal] = useState<string | null>(sucursales.length === 1 ? sucursales[0].id : null);
  const [notas, setNotas] = useState("");
  const [error, setError] = useState<{ texto: string; campo?: string } | null>(null);
  const [pendiente, empezar] = useTransition();

  const l = leerMm(largo);
  const a = leerMm(ancho);
  const listo = material.trim() !== "" && l > 0 && a > 0 && sucursal !== null;

  function guardar() {
    if (!listo || sucursal === null) return;
    empezar(async () => {
      const r = await guardarRetazo({ material: material.trim(), largo: l, ancho: a, sucursal, notas: notas.trim() || undefined });
      if (r.error) {
        setError({ texto: r.error, campo: r.campo });
        return;
      }
      toast.success(r.ok, { duration: 10_000, classNames: { title: "text-base" } });
      setAbierto(false);
      setMaterial("");
      setLargo("");
      setAncho("");
      setNotas("");
      setError(null);
      router.refresh();
    });
  }

  const campo = "h-11 w-full rounded-lg border border-linea bg-background px-3 text-base";
  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-semibold"
      >
        <Plus className="h-5 w-5" aria-hidden="true" />
        Guardar un retazo
      </button>
      <Dialog open={abierto} onOpenChange={setAbierto}>
        <DialogContent className="max-h-[92vh] overflow-y-auto sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Guardar un retazo</DialogTitle>
          </DialogHeader>
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              guardar();
            }}
          >
            <label className="block space-y-1.5">
              <span className="text-base font-medium">De qué es</span>
              <input
                value={material}
                onChange={(e) => setMaterial(e.target.value)}
                placeholder="Melamina blanca 18 mm"
                maxLength={200}
                autoFocus
                aria-invalid={error?.campo === "material" || undefined}
                className={campo}
              />
            </label>
            <div className="grid grid-cols-2 gap-3">
              <label className="block space-y-1.5">
                <span className="text-base font-medium">Largo (mm)</span>
                <input
                  value={largo}
                  onChange={(e) => setLargo(e.target.value)}
                  inputMode="numeric"
                  placeholder="1200"
                  aria-invalid={error?.campo === "largo" || undefined}
                  className={`tabular text-right ${campo}`}
                />
              </label>
              <label className="block space-y-1.5">
                <span className="text-base font-medium">Ancho (mm)</span>
                <input
                  value={ancho}
                  onChange={(e) => setAncho(e.target.value)}
                  inputMode="numeric"
                  placeholder="330"
                  aria-invalid={error?.campo === "ancho" || undefined}
                  className={`tabular text-right ${campo}`}
                />
              </label>
            </div>
            <div className="space-y-1.5">
              <p className="text-base font-medium">Dónde queda</p>
              <Opciones etiqueta="Dónde queda" valor={sucursal} alCambiar={setSucursal} opciones={sucursales.map((s) => ({ valor: s.id, texto: s.nombre }))} />
            </div>
            <label className="block space-y-1.5">
              <span className="text-base font-medium">Nota</span>
              <input value={notas} onChange={(e) => setNotas(e.target.value)} placeholder="Estante de arriba, tiene una veta" maxLength={300} className={campo} />
            </label>
            {error && (
              <p role="alert" className="text-base text-saldo-debe">
                {error.texto}
              </p>
            )}
            <button
              type="submit"
              disabled={!listo || pendiente}
              className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl text-base font-semibold disabled:opacity-50"
            >
              {pendiente && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
              {material.trim() === "" ? "Falta de qué es" : !(l > 0 && a > 0) ? "Falta la medida" : sucursal === null ? "Falta dónde queda" : "Guardar"}
            </button>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
