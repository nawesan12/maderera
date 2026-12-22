"use client";

import { useActionState, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { AlertCircle, ArrowDown, ArrowUp, Check, ClipboardPaste, FileSpreadsheet, Link2, Loader2, Undo2, Upload } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { formatearMonto } from "@/lib/formato";
import {
  aparearCodigo,
  aplicarLista,
  deshacerLista,
  previsualizarLista,
  type EstadoLista,
  type VistaPreviaProveedor,
} from "./actions";
import { buscarParaPedir } from "@/app/admin/compras/ordenes/actions";

const inicial: EstadoLista = {};

/** Una fila apareada que no cambia ni el costo ni el precio. */
function sinCambios(f: FilaPrevia) {
  // Al centavo: el costo guardado (el promedio) trae más decimales que la lista.
  const centavos = (v: number) => Math.round(v * 100);
  return (
    (f.cambio === "igual" || f.cambio === "sin_sugerido") &&
    f.costoAnterior !== null &&
    centavos(f.costoAnterior) === centavos(f.costoNeto)
  );
}

/**
 * Las filas que se aplican de entrada: todo lo apareado que cambia, menos lo
 * que baja el precio de venta (M2S1-001, M2S1-003: una lista mal leída
 * bajaba de un clic los precios de productos reales). Lo que baja queda en
 * rojo y hay que tildarlo a propósito.
 */
function deEntrada(filas: FilaPrevia[]) {
  return new Set(filas.filter((f) => f.variantId && !sinCambios(f) && f.cambio !== "baja").map((f) => f.codigo));
}

/**
 * Importar la lista de precios de un proveedor.
 *
 * De las notas de la clienta: cada proveedor manda lo suyo —un Excel distinto
 * cada vez— y eso rompía el flujo de actualizar precios. El perfil guarda una
 * sola vez qué columna es qué, y el código con el que el proveedor llama a cada
 * producto queda guardado para que la próxima aparee sola.
 *
 * **La vista previa es obligatoria.** Una lista mal mapeada cambia el costo de
 * doscientos productos de una, y eso se descubre mirando el margen a fin de
 * mes.
 */
type FilaPrevia = VistaPreviaProveedor["filas"][number];

export function ImportadorDeLista({
  supplierId,
  perfil,
  ultima = null,
}: {
  supplierId: string;
  /** La última lista aplicada, para deshacerla (casos, 58). */
  ultima?: { cuando: string; precios: number; costos: number; deshacibles: number } | null;
  perfil: {
    columnaCodigo: string;
    columnaPrecio: string;
    columnaDescripcion: string | null;
    precioEsNeto: boolean;
    margenPorcentaje: string;
    /** ARS o USD: en qué moneda manda la lista (casos de compras, 2). */
    moneda?: string;
  } | null;
}) {
  /*
   * De dónde sale la lista: el archivo (Excel o CSV) o el texto copiado de
   * un PDF (casos de compras, 1). Y en qué moneda viene: la de dólares pide
   * la cotización del día.
   */
  const [modo, setModo] = useState<"archivo" | "pegado">("archivo");
  const [moneda, setMoneda] = useState<"ARS" | "USD">(perfil?.moneda === "USD" ? "USD" : "ARS");
  const [vista, setVista] = useState<VistaPreviaProveedor | null>(null);
  /*
   * El mapeo con el que se generó la vista previa.
   *
   * Se guarda al previsualizar y se reenvía al aplicar. La alternativa era leer
   * los campos del formulario de arriba en el momento de aplicar, y eso deja
   * que alguien cambie una columna después de mirar la vista previa y aplique
   * algo distinto de lo que vio.
   */
  const [usado, setUsado] = useState<Record<string, string> | null>(null);
  const [mirando, mirar] = useTransition();
  const [nombreArchivo, setNombreArchivo] = useState<string | null>(null);
  const [elegidas, setElegidas] = useState<Set<string>>(new Set());
  const [confirmando, setConfirmando] = useState(false);
  const formAplicar = useRef<HTMLFormElement>(null);
  const formVista = useRef<HTMLFormElement>(null);
  // Después de aplicar, la vista previa ya no se ofrece de nuevo: el botón
  // seguía activo y se podía volver a tocar (M2S3-056).
  const [aplicada, setAplicada] = useState(false);
  const router = useRouter();
  const [estado, aplicar, aplicando] = useActionState(async (previo: EstadoLista, datos: FormData) => {
    const r = await aplicarLista(previo, datos);
    if (r.ok) {
      setAplicada(true);
      setConfirmando(false);
      // Trae «Última lista · Deshacer» de la ficha.
      router.refresh();
    }
    return r;
  }, inicial);
  const [deshaciendo, setDeshaciendo] = useState(false);
  const [pendienteDeshacer, deshacer] = useTransition();

  /*
   * Las columnas que ofrece el select salen del archivo apenas se elige: la
   * primera vez había que tocar «Ver qué va a pasar», comerse «Elegí la
   * columna del código» y volver a elegir el archivo (M4-005, M4-038).
   */
  const [leidas, setLeidas] = useState<string[]>([]);
  const columnas = vista?.columnas?.length ? vista.columnas : leidas;
  const propuesta = (patron: RegExp) => columnas.find((c) => patron.test(c.normalize("NFD").replace(/[\u0300-\u036f]/g, "")));

  function leerColumnas(archivo: File | undefined) {
    setLeidas([]);
    if (!archivo) return;
    const datos = new FormData();
    datos.set("supplierId", supplierId);
    datos.set("archivo", archivo);
    void previsualizarLista(datos).then((v) => setLeidas(v.columnas ?? []));
  }

  const apareadas = (vista?.filas ?? []).filter((f) => f.variantId);
  const conCambios = apareadas.filter((f) => !sinCambios(f));
  const aAplicar = conCambios.filter((f) => elegidas.has(f.codigo));
  const quietas = apareadas.length - conCambios.length;
  const noApareadas = (vista?.filas ?? []).filter((f) => !f.variantId);
  /*
   * El botón cuenta lo que va a pasar: sin costo previo no hay precio
   * sugerido y el renglón solo guarda el costo. Decía «Aplicar 3 precios» y
   * el resultado era «0 precios actualizados y 3 costos guardados» (mes 23).
   * La cuenta es la de compras.AplicarLista.
   */
  const conPrecio = aAplicar.filter(
    (f) => f.precioSugerido > 0 && (f.precioActual === null || Math.round(f.precioActual * 100) !== Math.round(f.precioSugerido * 100)),
  ).length;
  const soloCosto = aAplicar.length - conPrecio;
  // Sin nada tildado, el botón apagado no cuenta «0 costos» (mes 23).
  const textoAplicar =
    aAplicar.length === 0
      ? "Aplicar"
      : conPrecio === 0
      ? `Guardar ${soloCosto === 1 ? "1 costo" : `${soloCosto} costos`}`
      : `Aplicar ${conPrecio === 1 ? "1 precio" : `${conPrecio} precios`}${soloCosto > 0 ? ` y ${soloCosto === 1 ? "1 costo" : `${soloCosto} costos`}` : ""}`;

  return (
    <section className="tarjeta">
      <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
        <h2 className="flex items-center gap-2 text-base font-medium">
          <FileSpreadsheet className="h-5 w-5 text-muted-foreground" />
          Lista de precios del proveedor
        </h2>
        <p className="text-base text-muted-foreground">
          {perfil ? "Con el mapeo ya guardado" : "Primera vez: hay que mapearla"}
        </p>
      </div>

      {ultima && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b bg-muted/40 px-5 py-3">
          <p className="min-w-0 flex-[1_1_14rem] text-base">
            Última lista: {ultima.cuando}
            <span className="text-muted-foreground">
              {" · "}
              {[
                ultima.precios > 0 ? `${ultima.precios} ${ultima.precios === 1 ? "precio" : "precios"}` : "",
                ultima.costos > 0 ? `${ultima.costos} ${ultima.costos === 1 ? "costo" : "costos"}` : "",
              ]
                .filter(Boolean)
                .join(" y ") || "sin cambios"}
            </span>
          </p>
          <button
            type="button"
            onClick={() => setDeshaciendo(true)}
            className="inline-flex h-11 items-center gap-2 rounded-lg border bg-card px-4 text-base font-medium transition-colors hover:bg-muted"
          >
            <Undo2 className="h-4 w-4" aria-hidden />
            Deshacer la lista
          </button>
          <Confirmar
            abierto={deshaciendo}
            alCerrar={() => setDeshaciendo(false)}
            titulo={`Deshacer la lista del ${ultima.cuando}`}
            detalle={`${
              ultima.deshacibles === 1 ? "1 precio vuelve" : `${ultima.deshacibles} precios vuelven`
            } al de antes y los costos quedan como estaban. Lo que se corrigió a mano después no se toca.`}
            confirmar="Deshacer"
            cancelar="Volver"
            pendiente={pendienteDeshacer}
            alConfirmar={() =>
              deshacer(async () => {
                const r = await deshacerLista(supplierId);
                if (r.error) toast.error(r.error);
                else toast.success(r.ok ?? "Listo.");
                setDeshaciendo(false);
                router.refresh();
              })
            }
          />
        </div>
      )}

      {/* Con onSubmit y no con `action`: React vacía el formulario después de
          una acción, y el archivo elegido se perdía (M4-005). */}
      <form
        ref={formVista}
        onSubmit={(e) => {
          e.preventDefault();
          const datos = new FormData(e.currentTarget);
          mirar(async () => {
            if (modo === "pegado") datos.delete("archivo");
            setUsado({
              columnaCodigo: String(datos.get("columnaCodigo") ?? ""),
              columnaPrecio: String(datos.get("columnaPrecio") ?? ""),
              columnaDescripcion: String(datos.get("columnaDescripcion") ?? ""),
              margenPorcentaje: String(datos.get("margenPorcentaje") ?? "0"),
              precioEsNeto: datos.get("precioEsNeto") === "on" ? "on" : "",
              moneda,
              cotizacion: String(datos.get("cotizacion") ?? ""),
              origen: modo,
            });
            const v = await previsualizarLista(datos);
            setVista(v);
            setElegidas(deEntrada(v.filas));
            setAplicada(false);
          });
        }}
        className="space-y-4 px-5 py-4"
      >
        <input type="hidden" name="supplierId" value={supplierId} />

        <Elegir
          etiqueta="Cómo vino la lista"
          opciones={[
            { valor: "archivo", texto: "Excel o CSV", icono: FileSpreadsheet },
            { valor: "pegado", texto: "PDF: copiar y pegar", icono: ClipboardPaste },
          ]}
          valor={modo}
          alCambiar={(v) => {
            setModo(v as "archivo" | "pegado");
            setVista(null);
          }}
        />

        {modo === "pegado" ? (
          <div>
            <label htmlFor="pegado" className="block text-base font-medium">
              Lo copiado del PDF
            </label>
            <textarea
              id="pegado"
              name="pegado"
              required
              rows={6}
              placeholder={"FEN18  Fenólico 18 mm  $ 21.344,40\nTOR  Tornillo 6x40  $ 1.452"}
              className="codigo mt-1 w-full rounded-lg border bg-background px-3 py-2 text-base"
            />
            <p className="mt-1 text-sm text-muted-foreground">Código al principio, precio al final de cada renglón.</p>
          </div>
        ) : (
        <div>
          <label htmlFor="archivo" className="block text-base font-medium">
            El archivo que mandó
          </label>
          {/* El control del navegador dice «Choose File / No file chosen» en
              inglés (mes simulado, H014): el campo queda oculto y el botón y
              el nombre del archivo, en castellano. */}
          <div className="mt-1 flex min-w-0 flex-wrap items-center gap-3">
            <label
              htmlFor="archivo"
              className="tarjeta-hundida inline-flex h-11 cursor-pointer items-center gap-2 rounded-lg px-4 text-base font-medium focus-within:ring-2 focus-within:ring-ring"
            >
              <Upload className="h-4 w-4" aria-hidden="true" />
              Elegir archivo
            </label>
            <span className="min-w-0 truncate text-base text-muted-foreground">{nombreArchivo ?? "Ninguno elegido"}</span>
          </div>
          <input
            id="archivo"
            name="archivo"
            type="file"
            accept=".csv,.xlsx,text/csv"
            required={modo === "archivo"}
            onChange={(e) => {
              setNombreArchivo(e.target.files?.[0]?.name ?? null);
              leerColumnas(e.target.files?.[0]);
            }}
            className="sr-only"
          />
          {/* Un PDF no se lee como archivo: sacar una tabla de un PDF es
              adivinar. Se copia y se pega, y la vista previa muestra cómo
              quedó cada renglón antes de aplicar. */}
        </div>
        )}

        <div className="grid gap-3 sm:grid-cols-2">
          {modo === "archivo" && (
            <>
          {/* El valor por defecto es lo último que se eligió y, si todavía no
              se eligió nada, lo que quedó guardado del perfil. Sin esto, al
              subir el archivo los campos se vuelven un desplegable y se
              reinician a la primera columna: alguien podía mirar una vista
              previa correcta y volver a importar con la columna equivocada. */}
          <Columna
            nombre="columnaCodigo"
            etiqueta="Columna del código"
            columnas={columnas}
            defecto={usado?.columnaCodigo || perfil?.columnaCodigo || propuesta(/c(o|ó)d|sku|art/i)}
          />
          <Columna
            nombre="columnaPrecio"
            etiqueta="Columna del precio"
            columnas={columnas}
            defecto={usado?.columnaPrecio || perfil?.columnaPrecio || propuesta(/precio|costo|importe|valor/i)}
          />
          <Columna
            nombre="columnaDescripcion"
            etiqueta="Columna de la descripción"
            columnas={columnas}
            defecto={
              usado?.columnaDescripcion || perfil?.columnaDescripcion || propuesta(/desc|detalle|producto|nombre/i)
            }
            opcional
          />
            </>
          )}
          {/* Vacío es «el margen que ya tiene cada producto»: el precio se
              mueve en la misma proporción que el costo. Antes venía en 40 y
              proponía bajar precios reales (M2S1-001). No se toma el del
              perfil guardado: un margen en blanco se guarda como 0. */}
          <div>
            <label htmlFor="margenPorcentaje" className="block text-base font-medium">
              Margen sobre el costo
            </label>
            <div className="mt-1 flex items-center gap-2">
              <input
                id="margenPorcentaje"
                name="margenPorcentaje"
                inputMode="decimal"
                key={usado?.margenPorcentaje ?? ""}
                defaultValue={usado?.margenPorcentaje ?? ""}
                placeholder="El de cada producto"
                className="tabular h-11 w-full rounded-lg border bg-background px-3 text-base"
              />
              <span className="text-base text-muted-foreground">%</span>
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          <Elegir
            etiqueta="Moneda de la lista"
            opciones={[
              { valor: "ARS", texto: "Pesos" },
              { valor: "USD", texto: "Dólares" },
            ]}
            valor={moneda}
            alCambiar={(v) => {
              setMoneda(v as "ARS" | "USD");
              setVista(null);
            }}
          />
          <input type="hidden" name="moneda" value={moneda} />
          {moneda === "USD" && (
            <div>
              <label htmlFor="cotizacion" className="block text-base font-medium">
                Dólar de hoy
              </label>
              <div className="mt-1 flex items-center gap-2">
                <span className="text-base text-muted-foreground">$</span>
                <input
                  id="cotizacion"
                  name="cotizacion"
                  inputMode="decimal"
                  required
                  defaultValue={usado?.cotizacion ?? ""}
                  placeholder="1.180"
                  className="tabular h-11 w-32 rounded-lg border bg-background px-3 text-base"
                />
              </div>
            </div>
          )}
        </div>

        {/* El IVA, junto al botón: las listas de un proveedor inscripto
            vienen netas, así que la primera vez arranca tildada (M2S1-003). */}
        <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
          <button
            type="submit"
            disabled={mirando}
            className="inline-flex h-11 items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted disabled:opacity-60"
          >
            {mirando ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <Upload className="h-4 w-4" />
            )}
            Ver qué va a pasar
          </button>
          <label className="flex min-h-11 items-center gap-2 text-base">
            <input
              type="checkbox"
              name="precioEsNeto"
              key={usado ? usado.precioEsNeto : String(perfil?.precioEsNeto ?? true)}
              defaultChecked={usado ? usado.precioEsNeto === "on" : (perfil?.precioEsNeto ?? true)}
              className="h-5 w-5"
            />
            Precios sin IVA
          </label>
        </div>
      </form>

      {vista?.error && (
        <p className="flex items-start gap-2 border-t bg-destructive/10 px-5 py-3 text-base text-destructive">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          {vista.error}
          {vista.columnas.length > 0 && (
            <span className="block text-muted-foreground">
              El archivo trae: {vista.columnas.join(" · ")}
            </span>
          )}
        </p>
      )}

      {estado.error && (
        <p role="alert" className="border-t bg-destructive/10 px-5 py-3 text-base text-destructive">
          {estado.error}
        </p>
      )}
      {estado.ok && (
        <p className="flex items-start gap-2 border-t bg-brand-green/10 px-5 py-3 text-base text-verde-texto">
          <Check className="mt-0.5 h-4 w-4 shrink-0" />
          {estado.ok}
        </p>
      )}

      {vista && !vista.error && vista.filas.length > 0 && !aplicada && (
        <div className="border-t">
          <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-5 py-3">
            <span className="text-base font-medium">
              {conCambios.length} para actualizar
            </span>
            {vista.cotizacion && (
              <span className="text-base text-muted-foreground">US$ 1 = {formatearMonto(vista.cotizacion)}</span>
            )}
            {quietas > 0 && (
              <span className="text-base text-muted-foreground">{quietas} sin cambios</span>
            )}
            {vista.sinAparear > 0 && (
              <span className="text-base text-muted-foreground">
                {vista.sinAparear} sin aparear: no se tocan
              </span>
            )}
            {vista.problemas.length > 0 && (
              <span className="text-base text-acento-texto">
                {vista.problemas.length} con problemas
              </span>
            )}
          </div>

          {/* Cada renglón: el costo de antes y el de ahora arriba, chico;
              el precio de venta abajo, grande, con flecha y color si sube o
              baja. Lo que baja arranca destildado. */}
          <ul className="max-h-[32rem] divide-y overflow-y-auto border-t">
            {conCambios.slice(0, 200).map((f) => {
              const baja = f.cambio === "baja";
              const sube = f.cambio === "sube" || f.cambio === "nuevo";
              return (
                <li key={f.codigo} className={`flex items-start gap-3 px-5 py-3 ${baja ? "bg-saldo-debe/5" : ""}`}>
                  {f.variantId ? (
                    <input
                      type="checkbox"
                      checked={elegidas.has(f.codigo)}
                      onChange={(e) =>
                        setElegidas((prev) => {
                          const n = new Set(prev);
                          if (e.target.checked) n.add(f.codigo);
                          else n.delete(f.codigo);
                          return n;
                        })
                      }
                      aria-label={`Aplicar ${f.nuestro ?? f.codigo}`}
                      className="mt-1 h-5 w-5 shrink-0"
                    />
                  ) : (
                    <span className="h-5 w-5 shrink-0" aria-hidden />
                  )}
                  {/* Si el nombre y los importes no entran juntos, los
                      importes bajan de renglón: a 375 px el nombre quedaba
                      con una palabra por línea (mes 23). */}
                  <div className="flex min-w-0 flex-1 flex-wrap items-start justify-between gap-x-3 gap-y-1">
                  <div className="min-w-0 flex-[1_1_11rem]">
                    <p className="text-base">{f.nuestro ?? f.descripcion ?? "—"}</p>
                    <p className="codigo text-sm text-muted-foreground">
                      {f.codigo}
                      {f.enDolares != null && <span className="tabular"> · US$ {f.enDolares.toLocaleString("es-AR")}</span>}
                      {f.unidades != null && f.unidades !== 1 && (
                        <span className="tabular"> · trae {f.unidades.toLocaleString("es-AR")}: costo por unidad</span>
                      )}
                    </p>
                  </div>
                  {f.variantId ? (
                    <div className="ml-auto shrink-0 text-right">
                      <p className="tabular text-sm text-muted-foreground">
                        {f.costoAnterior !== null ? formatearMonto(f.costoAnterior) : "—"}
                        {" → "}
                        {formatearMonto(f.costoNeto)}
                      </p>
                      <p
                        className={`tabular flex items-center justify-end gap-1 text-base font-medium ${
                          baja ? "text-saldo-debe" : sube ? "text-saldo-favor" : ""
                        }`}
                      >
                        {f.precioSugerido > 0 ? (
                          <>
                            <span className="font-normal text-muted-foreground">
                              {f.precioActual !== null ? formatearMonto(f.precioActual) : "sin precio"}
                            </span>
                            {baja ? (
                              <ArrowDown className="h-4 w-4" aria-label="baja" />
                            ) : sube ? (
                              <ArrowUp className="h-4 w-4" aria-label="sube" />
                            ) : (
                              <span aria-hidden>→</span>
                            )}
                            {formatearMonto(f.precioSugerido)}
                          </>
                        ) : (
                          <span className="font-normal text-muted-foreground">
                            {f.precioActual !== null ? formatearMonto(f.precioActual) : "sin precio"}
                          </span>
                        )}
                      </p>
                    </div>
                  ) : (
                    <span className="ml-auto shrink-0 text-base text-acento-texto">No está en el catálogo</span>
                  )}
                  </div>
                </li>
              );
            })}
          </ul>

          {/* Lo que no coincide, entero y aparte: se lo busca en el catálogo
              o se le pide al proveedor (casos, 58). */}
          {noApareadas.length > 0 && (
            <details className="border-t" open={noApareadas.length <= 5}>
              <summary className="flex min-h-11 cursor-pointer items-center px-5 py-2 text-base font-medium text-acento-texto">
                {noApareadas.length === 1 ? "1 no está en el catálogo" : `${noApareadas.length} no están en el catálogo`}
              </summary>
              <ul className="max-h-[24rem] divide-y overflow-y-auto border-t bg-muted/40">
                {noApareadas.map((f) => (
                  <SinAparear key={f.codigo} fila={f} supplierId={supplierId} alAparear={() => formVista.current?.requestSubmit()} />
                ))}
              </ul>
            </details>
          )}

          {vista.problemas.length > 0 && (
            <ul className="divide-y border-t bg-muted/40">
              {vista.problemas.slice(0, 20).map((p) => (
                <li key={p.fila} className="px-5 py-2 text-base text-muted-foreground">
                  Fila {p.fila}: {p.motivo}
                </li>
              ))}
            </ul>
          )}

          {conCambios.length > 0 && (
            <form ref={formAplicar} action={aplicar} className="border-t px-5 py-4">
              <input type="hidden" name="supplierId" value={supplierId} />
              {/* El mismo mapeo con el que se armó la vista previa: lo que se
                  aplica es exactamente lo que se miró. */}
              <input type="hidden" name="columnaCodigo" value={usado?.columnaCodigo ?? ""} />
              <input type="hidden" name="columnaPrecio" value={usado?.columnaPrecio ?? ""} />
              <input
                type="hidden"
                name="columnaDescripcion"
                value={usado?.columnaDescripcion ?? ""}
              />
              <input
                type="hidden"
                name="margenPorcentaje"
                value={usado?.margenPorcentaje ?? "0"}
              />
              {usado?.precioEsNeto === "on" && (
                <input type="hidden" name="precioEsNeto" value="on" />
              )}
              <input type="hidden" name="moneda" value={usado?.moneda ?? "ARS"} />
              {usado?.moneda === "USD" && <input type="hidden" name="cotizacion" value={usado.cotizacion ?? ""} />}
              <input type="hidden" name="origen" value={usado?.origen ?? "archivo"} />
              <input
                type="hidden"
                name="filas"
                value={JSON.stringify(
                  aAplicar.map((f) => ({
                    codigo: f.codigo,
                    variantId: f.variantId,
                    costo: f.costo,
                    costoNeto: f.costoNeto,
                    precioSugerido: f.precioSugerido,
                  })),
                )}
              />
              {/* Pide confirmar: cambia la lista general de un clic (M2S2-026). */}
              <button
                type="button"
                disabled={aplicando || aAplicar.length === 0}
                onClick={() => setConfirmando(true)}
                className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-5 text-base font-medium disabled:opacity-60"
              >
                {aplicando && <Loader2 className="h-4 w-4 animate-spin" />}
                {textoAplicar}
              </button>
              <Confirmar
                abierto={confirmando}
                alCerrar={() => setConfirmando(false)}
                titulo={textoAplicar}
                detalle={
                  conPrecio === 0
                    ? ""
                    : `Cambia la lista general. ${aAplicar.filter((f) => f.cambio === "baja").length > 0 ? "Hay precios que bajan." : ""}`.trim()
                }
                confirmar={textoAplicar}
                cancelar="Volver"
                pendiente={aplicando}
                alConfirmar={() => formAplicar.current?.requestSubmit()}
              />
            </form>
          )}
        </div>
      )}
    </section>
  );
}

/** Lo que suele decir el encabezado de cada columna en la planilla. */
const EJEMPLO: Record<string, string> = {
  columnaCodigo: "Código",
  columnaPrecio: "Precio",
  columnaDescripcion: "Descripción",
};

function Columna({
  nombre,
  etiqueta,
  columnas,
  defecto,
  opcional = false,
}: {
  nombre: string;
  etiqueta: string;
  columnas: string[];
  defecto?: string;
  opcional?: boolean;
}) {
  const ejemplo = EJEMPLO[nombre] ?? "";
  return (
    <div>
      <label htmlFor={nombre} className="block text-base font-medium">
        {etiqueta}
      </label>
      {columnas.length > 0 ? (
        <select
          id={nombre}
          name={nombre}
          key={`select-${defecto ?? ""}`}
          defaultValue={defecto}
          className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        >
          {opcional && <option value="">Ninguna</option>}
          {columnas.map((c) => (
            <option key={c} value={c}>
              {c}
            </option>
          ))}
        </select>
      ) : (
        // Antes de subir el archivo no se sabe qué columnas tiene, así que se
        // escribe a mano o se deja lo que ya estaba guardado.
        <input
          id={nombre}
          name={nombre}
          defaultValue={defecto}
          placeholder={ejemplo || (opcional ? "Opcional" : "")}
          className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        />
      )}
    </div>
  );
}

/** Un selector de dos o tres botones grandes: se ve qué está elegido. */
function Elegir({
  etiqueta,
  opciones,
  valor,
  alCambiar,
}: {
  etiqueta: string;
  opciones: { valor: string; texto: string; icono?: typeof Upload }[];
  valor: string;
  alCambiar: (v: string) => void;
}) {
  return (
    <fieldset>
      <legend className="block text-base font-medium">{etiqueta}</legend>
      <div className="mt-1 flex flex-wrap gap-1.5">
        {opciones.map((o) => {
          const Icono = o.icono;
          const elegida = o.valor === valor;
          return (
            <button
              key={o.valor}
              type="button"
              aria-pressed={elegida}
              onClick={() => alCambiar(o.valor)}
              className={`inline-flex min-h-11 items-center gap-2 rounded-lg px-4 text-base font-medium transition-colors ${
                elegida ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
              }`}
            >
              {Icono && <Icono className="h-4 w-4" aria-hidden />}
              {o.texto}
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}

/**
 * Un código que no está en el catálogo (casos de compras, 3 y 4): el
 * producto nuevo que trae el proveedor, o uno al que le cambió el código.
 * «Es…» busca el nuestro y lo deja apareado para siempre; la vista previa
 * se vuelve a pedir y ya lo trae.
 */
function SinAparear({
  fila,
  supplierId,
  alAparear,
}: {
  fila: FilaPrevia;
  supplierId: string;
  alAparear: () => void;
}) {
  const [abierto, setAbierto] = useState(false);
  const [texto, setTexto] = useState("");
  const [hallazgos, setHallazgos] = useState<{ variantId: string; producto: string | null; variante: string | null; sku: string | null }[]>([]);
  const [listo, setListo] = useState<string | null>(null);
  const [guardando, guardar] = useTransition();
  /* La caja de 100 tornillos que se vende suelta (casos de compras, 6). */
  const [trae, setTrae] = useState("1");
  const unidades = Number(trae.replace(",", "."));

  return (
    <li className="px-5 py-2">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <span className="min-w-0 flex-[1_1_12rem] text-base">{fila.descripcion || "—"}</span>
        <span className="codigo text-sm text-muted-foreground">{fila.codigo}</span>
        <span className="tabular text-sm text-muted-foreground">{formatearMonto(fila.costoNeto)}</span>
        {listo ? (
          <span className="flex items-center gap-1 text-base text-verde-texto">
            <Check className="h-4 w-4" aria-hidden />
            {listo}
          </span>
        ) : (
          <button
            type="button"
            onClick={() => setAbierto((a) => !a)}
            aria-expanded={abierto}
            className="inline-flex h-11 items-center gap-2 rounded-lg border bg-card px-3 text-base font-medium transition-colors hover:bg-muted"
          >
            <Link2 className="h-4 w-4" aria-hidden />
            Es…
          </button>
        )}
      </div>
      {abierto && !listo && (
        <div className="mt-2 space-y-2">
          <label className="sr-only" htmlFor={`aparear-${fila.codigo}`}>
            Cuál de los nuestros es {fila.codigo}
          </label>
          <input
            id={`aparear-${fila.codigo}`}
            autoFocus
            value={texto}
            onChange={(e) => {
              const t = e.target.value;
              setTexto(t);
              if (t.trim().length >= 2) void buscarParaPedir(t).then((h) => setHallazgos(h.slice(0, 8)));
              else setHallazgos([]);
            }}
            placeholder="Buscá el nuestro: nombre, medida o código"
            className="h-11 w-full rounded-lg border bg-background px-3 text-base"
          />
          <label className="flex flex-wrap items-center gap-2 text-base">
            Cada uno trae
            <input
              inputMode="decimal"
              value={trae}
              onChange={(e) => setTrae(e.target.value)}
              aria-label="Cuántas de las nuestras trae"
              className="tabular h-11 w-20 rounded-lg border bg-background px-2 text-right text-base"
            />
            de los nuestros
          </label>
          {hallazgos.length > 0 && (
            <ul className="divide-y rounded-lg border bg-card">
              {hallazgos.map((h) => (
                <li key={h.variantId}>
                  <button
                    type="button"
                    disabled={guardando || !(unidades > 0)}
                    onClick={() =>
                      guardar(async () => {
                        const r = await aparearCodigo(supplierId, fila.codigo, h.variantId, unidades);
                        if (r.error) toast.error(r.error);
                        else {
                          setListo(r.nuestro ?? "Apareado");
                          toast.success(r.ok ?? "Listo.");
                          alAparear();
                        }
                      })
                    }
                    className="flex min-h-11 w-full items-center justify-between gap-3 px-3 py-2 text-left text-base hover:bg-muted disabled:opacity-60"
                  >
                    <span className="min-w-0">
                      {h.producto}
                      {h.variante ? <span className="text-muted-foreground"> · {h.variante}</span> : null}
                    </span>
                    {h.sku && <span className="codigo shrink-0 text-sm text-muted-foreground">{h.sku}</span>}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </li>
  );
}
