"use client";

import { useActionState } from "react";
import { CampoArchivo } from "@/components/campo-archivo";
import Link from "next/link";
import { CheckCircle2, FileUp, Loader2 } from "lucide-react";
import { formatearMonto } from "@/lib/formato";
import { cruzarMisComprobantes, type CruceMisComprobantes } from "./mis-comprobantes-actions";

const fecha = (f: string) => (f ? f.split("-").reverse().join("/") : "");

/**
 * El cruce con «Mis Comprobantes» de ARCA (repasada contable, entrega B): se
 * sube el archivo de los recibidos y se ve qué falta cargar y qué cargado no
 * tiene ARCA. Es una lectura: no guarda nada.
 */
export function MisComprobantes({ conEnlaces }: { conEnlaces: boolean }) {
  const [cruce, accion, cruzando] = useActionState<CruceMisComprobantes | null, FormData>(cruzarMisComprobantes, null);

  return (
    <section className="tarjeta space-y-4 p-5" aria-labelledby="mis-comprobantes">
      <h2 id="mis-comprobantes" className="text-lg font-semibold">
        Cruzar con Mis Comprobantes de ARCA
      </h2>
      <form action={accion} className="flex flex-wrap items-center gap-3">
        <CampoArchivo id="mis-comprobantes-archivo" name="archivo" accept=".csv,.xlsx,.txt" required className="min-w-0 flex-1 basis-64 text-base" />
        <button
          type="submit"
          disabled={cruzando}
          className="boton-accion inline-flex h-11 items-center gap-2 rounded-xl px-5 text-base font-semibold disabled:opacity-60"
        >
          {cruzando ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden /> : <FileUp className="h-5 w-5" aria-hidden />}
          Cruzar
        </button>
      </form>

      {cruce?.error && (
        <p role="alert" className="estado-problema text-base font-medium text-[var(--estado-tinta)]">
          {cruce.error}
        </p>
      )}

      {cruce && !cruce.error && (
        <div className="space-y-4" role="status">
          <p className="text-base text-texto-2">
            Del {fecha(cruce.desde)} al {fecha(cruce.hasta)}: {cruce.coinciden === 1 ? "1 coincide" : `${cruce.coinciden} coinciden`}.
          </p>
          {cruce.faltanAca.length + cruce.noEstanEnArca.length + cruce.distintoTotal.length === 0 && (
            <p className="estado-ok flex items-center gap-2 text-lg font-semibold text-[var(--estado-tinta)]">
              <CheckCircle2 className="h-6 w-6" aria-hidden />
              Todo lo de ARCA está cargado.
            </p>
          )}
          <Grupo titulo="En ARCA, falta cargar acá" cantidad={cruce.faltanAca.length}>
            {cruce.faltanAca.map((c) => (
              <li key={`${c.cuit}-${c.numero}`} className="flex flex-wrap items-baseline justify-between gap-x-4 px-4 py-2.5 text-base">
                <span className="min-w-0">
                  {c.tipo} {c.numero} · {c.emisor}
                  <span className="block text-sm text-muted-foreground">{fecha(c.fecha)}</span>
                </span>
                <span className="tabular font-semibold">{formatearMonto(c.total)}</span>
              </li>
            ))}
          </Grupo>
          <Grupo titulo="Cargadas acá, ARCA no las tiene" cantidad={cruce.noEstanEnArca.length}>
            {cruce.noEstanEnArca.map((c) => (
              <Cargado key={c.id} c={c} conEnlaces={conEnlaces} />
            ))}
          </Grupo>
          <Grupo titulo="Con otro total en ARCA" cantidad={cruce.distintoTotal.length}>
            {cruce.distintoTotal.map((c) => (
              <Cargado key={c.id} c={c} conEnlaces={conEnlaces} />
            ))}
          </Grupo>
        </div>
      )}
    </section>
  );
}

function Grupo({ titulo, cantidad, children }: { titulo: string; cantidad: number; children: React.ReactNode }) {
  if (cantidad === 0) return null;
  return (
    <div>
      <h3 className="mb-1.5 text-base font-semibold">
        {titulo} · {cantidad}
      </h3>
      <ul className="tarjeta-hundida divide-y divide-linea rounded-xl">{children}</ul>
    </div>
  );
}

function Cargado({ c, conEnlaces }: { c: CruceMisComprobantes["noEstanEnArca"][number]; conEnlaces: boolean }) {
  const texto = `${c.tipo} ${c.numero} · ${c.proveedor}`;
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 px-4 py-2.5 text-base">
      <span className="min-w-0">
        {conEnlaces ? (
          <Link href={`/admin/compras/facturas/${c.id}`} className="text-acento-texto hover:underline">
            {texto}
          </Link>
        ) : (
          texto
        )}
        <span className="block text-sm text-muted-foreground">{fecha(c.fecha)}</span>
      </span>
      {c.totalArca != null ? (
        // Los dos totales, para ver la diferencia sin volver a ARCA.
        <span className="tabular text-right">
          <span className="block font-semibold">Acá {formatearMonto(c.total)}</span>
          <span className="block text-sm text-muted-foreground">En ARCA {formatearMonto(c.totalArca)}</span>
        </span>
      ) : (
        <span className="tabular font-semibold">{formatearMonto(c.total)}</span>
      )}
    </li>
  );
}
