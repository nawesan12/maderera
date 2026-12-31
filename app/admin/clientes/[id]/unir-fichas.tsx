"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { AlertCircle, Check, Globe, Loader2, Merge, Search } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Confirmar } from "@/components/admin/confirmar";
import { boton } from "@/components/ui/boton";
import { pastilla } from "@/components/admin/etiqueta-estado";
import { contar, formatearCuit, formatearMonto } from "@/lib/formato";
import { pregunta, VOLVER } from "@/lib/confirmacion";
import {
  buscarParaUnir,
  prepararUnion,
  unirFichas,
  type CandidataParaUnir,
  type UnionDeFichas,
} from "../actions";

type Ficha = UnionDeFichas["esta"];

/** Lo que se muda, en palabras: «3 pedidos», «12 movimientos». */
function loQueSeMuda(f: Ficha): string[] {
  return [
    [f.pedidos, "pedido"],
    [f.presupuestos, "presupuesto"],
    [f.movimientos, "movimiento de cuenta", "movimientos de cuenta"],
    [f.recibos, "recibo"],
    [f.facturas, "factura"],
    [f.cheques, "cheque"],
    [f.pagos, "pago informado", "pagos informados"],
    [f.cortes, "corte"],
    [f.seguimiento, "seguimiento"],
    [f.eventos, "inscripción a eventos", "inscripciones a eventos"],
    [f.direcciones, "dirección", "direcciones"],
    [f.personas, "persona con acceso", "personas con acceso"],
  ]
    .filter(([n]) => (n as number) > 0)
    .map(([n, uno, varios]) => contar(n as number, uno as string, varios as string | undefined));
}

function saldoEnPalabras(saldo: number): string {
  if (Math.abs(saldo) < 0.005) return "Sin deuda";
  return saldo > 0 ? `Debe ${formatearMonto(saldo)}` : `A favor ${formatearMonto(-saldo)}`;
}

function datosDe(f: { cuit: string | null; telefono: string | null; email: string | null }): string {
  return [f.cuit ? formatearCuit(f.cuit) : null, f.telefono, f.email].filter(Boolean).join(" · ");
}

/**
 * «Unir con otra ficha» (31/12/2026): el mismo cliente cargado dos veces —dos
 * del mostrador, dos del sitio, o una de cada— queda en una. Se busca la
 * otra, se elige cuál queda viendo qué tiene cada una, y se confirma. Lo que
 * se muda lo hace Go (clientes/unir.go); solo el admin.
 */
export function UnirFichas({ customerId }: { customerId: string }) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [confirmando, setConfirmando] = useState(false);
  const [texto, setTexto] = useState("");
  const [candidatas, setCandidatas] = useState<CandidataParaUnir[] | null>(null);
  const [union, setUnion] = useState<UnionDeFichas | null>(null);
  const [queda, setQueda] = useState<string>(customerId);
  const [error, setError] = useState<string | null>(null);
  const [buscando, empezarBusqueda] = useTransition();
  const [abriendo, empezarApertura] = useTransition();
  const [uniendo, empezarUnion] = useTransition();
  const ultima = useRef("");

  // La búsqueda, al dejar de escribir: un cuarto de segundo.
  useEffect(() => {
    if (!abierto || union) return;
    const t = texto.trim();
    if (t.length < 2) {
      setCandidatas(null);
      return;
    }
    const reloj = setTimeout(() => {
      ultima.current = t;
      empezarBusqueda(async () => {
        const r = await buscarParaUnir(customerId, t);
        if (ultima.current === t) setCandidatas(r);
      });
    }, 250);
    return () => clearTimeout(reloj);
  }, [texto, abierto, union, customerId]);

  function empezarDeNuevo() {
    setTexto("");
    setCandidatas(null);
    setUnion(null);
    setQueda(customerId);
    setError(null);
  }

  function elegir(otra: string) {
    setError(null);
    empezarApertura(async () => {
      const r = await prepararUnion(customerId, otra);
      if (r.error || !r.union) {
        setError(r.error ?? "No pudimos abrir esas fichas. Recargá la pantalla.");
        return;
      }
      setUnion(r.union);
      setQueda(customerId);
    });
  }

  const laQueQueda = union ? (queda === union.esta.id ? union.esta : union.otra) : null;
  const laQueSale = union ? (queda === union.esta.id ? union.otra : union.esta) : null;

  function unir() {
    if (!union || !laQueQueda) return;
    setError(null);
    empezarUnion(async () => {
      const r = await unirFichas(customerId, union.otra.id, laQueQueda.id);
      if (r.error) {
        setError(r.error);
        return;
      }
      setConfirmando(false);
      empezarDeNuevo();
      toast.success(r.ok ?? "Fichas unidas.");
      if (r.id && r.id !== customerId) router.push(`/admin/clientes/${r.id}`);
      else router.refresh();
    });
  }

  return (
    <>
      <button
        type="button"
        onClick={() => {
          empezarDeNuevo();
          setAbierto(true);
        }}
        className={boton({ tono: "secundario", tamano: "grande" })}
      >
        <Merge className="h-5 w-5" aria-hidden="true" />
        Unir con otra ficha
      </button>

      <Dialog open={abierto} onOpenChange={(v) => !abriendo && setAbierto(v)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{union ? "¿Cuál queda?" : "Unir con otra ficha"}</DialogTitle>
          </DialogHeader>

          {!union ? (
            <div className="space-y-3">
              <div className="relative">
                <Search
                  className="pointer-events-none absolute left-3.5 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground"
                  aria-hidden="true"
                />
                <Input
                  type="search"
                  autoFocus
                  value={texto}
                  onChange={(e) => setTexto(e.target.value)}
                  placeholder="Nombre, CUIT, teléfono o correo"
                  aria-label="Buscar la otra ficha"
                  className="h-11 pl-11"
                />
                {buscando && (
                  <Loader2 className="absolute right-3.5 top-1/2 h-5 w-5 -translate-y-1/2 animate-spin text-muted-foreground" aria-hidden="true" />
                )}
              </div>

              {candidatas && candidatas.length === 0 && !buscando && (
                <p className="px-1 py-3 text-base text-muted-foreground">Ninguna otra ficha con «{texto.trim()}».</p>
              )}
              {candidatas && candidatas.length > 0 && (
                <ul className="divide-y divide-linea-suave overflow-hidden rounded-xl bg-hundida" aria-label="Fichas encontradas">
                  {candidatas.map((c) => (
                    <li key={c.id}>
                      <button
                        type="button"
                        disabled={abriendo}
                        onClick={() => elegir(c.id)}
                        className="flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-muted disabled:opacity-60"
                      >
                        <span className="min-w-0 flex-1">
                          <span className="flex items-center gap-2 font-medium">
                            <span className="truncate">{c.nombre}</span>
                            {c.cuentaWeb && (
                              <Globe className="h-4 w-4 shrink-0 text-muted-foreground" aria-label="Con cuenta web" />
                            )}
                          </span>
                          {datosDe(c) && <span className="block truncate text-sm text-muted-foreground">{datosDe(c)}</span>}
                          {/* En el teléfono, el saldo abajo: al costado le comía el nombre. */}
                          <span
                            className={`tabular block text-sm sm:hidden ${c.saldo > 0.005 ? "text-saldo-debe" : c.saldo < -0.005 ? "text-saldo-favor" : "text-muted-foreground"}`}
                          >
                            {saldoEnPalabras(c.saldo)}
                          </span>
                        </span>
                        <span
                          className={`tabular hidden shrink-0 text-sm sm:block ${c.saldo > 0.005 ? "text-saldo-debe" : c.saldo < -0.005 ? "text-saldo-favor" : "text-muted-foreground"}`}
                        >
                          {saldoEnPalabras(c.saldo)}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
              {abriendo && (
                <p className="flex items-center gap-2 text-base text-muted-foreground">
                  <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
                  Abriendo las dos fichas…
                </p>
              )}
            </div>
          ) : (
            <div className="space-y-5">
              <div role="radiogroup" aria-label="La ficha que queda" className="grid gap-3 sm:grid-cols-2">
                {[union.esta, union.otra].map((f) => {
                  const elegida = f.id === queda;
                  return (
                    <button
                      key={f.id}
                      type="button"
                      role="radio"
                      aria-checked={elegida}
                      disabled={!!union.problema}
                      onClick={() => setQueda(f.id)}
                      className={`tarjeta flex min-h-11 flex-col gap-1.5 rounded-xl p-4 text-left transition-shadow disabled:cursor-default ${
                        elegida ? "ring-2 ring-accion" : "opacity-80 hover:opacity-100"
                      }`}
                    >
                      <span className="flex items-start justify-between gap-2">
                        <span className="min-w-0 text-lg font-semibold leading-snug break-words">{f.nombre}</span>
                        {!union.problema && (
                          <span className={pastilla(elegida ? "marca" : "cerrado")}>
                            {elegida && <Check className="h-4 w-4" aria-hidden="true" />}
                            {elegida ? "Queda" : "Se apaga"}
                          </span>
                        )}
                      </span>
                      {datosDe(f) && <span className="text-sm text-muted-foreground break-words">{datosDe(f)}</span>}
                      {f.cuentaWeb && (
                        <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
                          <Globe className="h-4 w-4 shrink-0" aria-hidden="true" />
                          <span className="min-w-0 break-all">Cuenta web {f.cuentaWeb}</span>
                        </span>
                      )}
                      <span
                        className={`tabular mt-1 text-base font-medium ${f.saldo > 0.005 ? "text-saldo-debe" : f.saldo < -0.005 ? "text-saldo-favor" : ""}`}
                      >
                        {saldoEnPalabras(f.saldo)}
                      </span>
                    </button>
                  );
                })}
              </div>

              {union.problema ? (
                <p role="alert" className="flex items-start gap-2 rounded-xl bg-destructive/10 px-4 py-3 text-base text-destructive">
                  <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
                  {union.problema}
                </p>
              ) : (
                laQueQueda &&
                laQueSale && (
                  <section className="tarjeta-hundida space-y-2 rounded-xl px-4 py-3.5" aria-label="Lo que se muda">
                    <h3 className="text-base font-semibold">Pasa a «{laQueQueda.nombre}»</h3>
                    {loQueSeMuda(laQueSale).length > 0 ? (
                      <ul className="flex flex-wrap gap-1.5">
                        {loQueSeMuda(laQueSale).map((x) => (
                          <li key={x} className="rounded-full bg-card px-2.5 py-1 text-sm font-medium text-foreground shadow-sm dark:bg-muted">
                            {x}
                          </li>
                        ))}
                      </ul>
                    ) : (
                      <p className="text-base text-muted-foreground">La otra ficha no tiene nada cargado.</p>
                    )}
                    <p className="text-base">
                      Saldo junto: <span className="tabular font-semibold">{saldoEnPalabras(laQueQueda.saldo + laQueSale.saldo)}</span>
                    </p>
                  </section>
                )
              )}

              {error && (
                <p role="alert" className="text-base text-saldo-debe">
                  {error}
                </p>
              )}

              <div className="flex flex-wrap justify-end gap-2">
                <button type="button" onClick={empezarDeNuevo} className={boton({ tono: "secundario", tamano: "grande" })}>
                  {VOLVER}
                </button>
                <button
                  type="button"
                  disabled={!!union.problema}
                  onClick={() => {
                    setError(null);
                    setAbierto(false);
                    setConfirmando(true);
                  }}
                  className={boton({ tamano: "grande" })}
                >
                  <Merge className="h-5 w-5" aria-hidden="true" />
                  Unir
                </button>
              </div>
            </div>
          )}

          {error && !union && (
            <p role="alert" className="text-base text-saldo-debe">
              {error}
            </p>
          )}
        </DialogContent>
      </Dialog>

      {laQueQueda && laQueSale && (
        <Confirmar
          abierto={confirmando}
          alCerrar={() => {
            setConfirmando(false);
            setAbierto(true);
          }}
          titulo={pregunta("unir", `«${laQueSale.nombre}» con «${laQueQueda.nombre}»`)}
          detalle={`Todo pasa a «${laQueQueda.nombre}» y «${laQueSale.nombre}» queda apagada.`}
          irreversible
          confirmar="Unir fichas"
          pendiente={uniendo}
          error={error}
          alConfirmar={unir}
        />
      )}
    </>
  );
}
