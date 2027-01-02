"use client";

import { createContext, Suspense, use, useEffect, useMemo, useRef, useState, useSyncExternalStore, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Check, Download, Info, Loader2, MessageCircle, Plus, RotateCcw, ShoppingCart, Trash2 } from "lucide-react";
import type { PlacaCortable } from "@/lib/dal/cortes-publico";
import type { PreciosDePlaca } from "@/lib/dal/visitante";
import { useCuandoSale, usePlanos, type CompraDeCorte, type PedidoDePlano } from "@/lib/cortes/en-vivo";
import { diaCorto } from "@/lib/cortes/cola";
import { medidaDePlaca, type MedidaDePlaca, type Mitad } from "@/lib/cortes/placa";
import { leerEnlaceDeCorte } from "@/lib/cortes/enlace";
import {
  filasDelEnlace,
  filaVacia,
  grupoNuevo,
  leerBorrador,
  leerListaPegada,
  medidasDelBorrador,
  descripcionEnMetros,
  filasEnMetros,
  medidaEnMetros,
  metros,
  mmDeMetros,
  nombreDelTapacanto,
  unidadSospechosa,
  textoDelPedido,
  type Borrador,
  type Fila,
  type GrupoDelArmador,
  type PiezaDelPedido,
  type Tapacanto,
} from "@/lib/cortes/armador";
import type { PresupuestoDeCorte } from "@/lib/cortes/tipos";
import { LeyendaDelPlano, PlanoSimple } from "@/components/cortes/plano-simple";
import { PreguntaUnidad } from "@/components/cortes/pregunta-mm";
import { contarCanto, SelectorDeCanto, SIN_CANTO, type LadosConCanto } from "@/components/cortes/selector-canto";
import { formatearMonto } from "@/lib/formato";
import { montoEnVista, type VistaDePrecio } from "@/lib/precios/vista";
import { ALICUOTA_DEL_CORTE, cuentaEnVista } from "@/lib/cortes/sin-iva";
import { agregarCorteAlCarrito, guardarConsultaDeCorte } from "./actions";
import { useTienda } from "@/lib/tienda-context";
import { DONDE_SE_CORTA, cortaPlacas } from "@/lib/sucursales";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import type { CORTE, TextosDe } from "@/lib/sitio/editables/catalogo";

/**
 * Lo que dice el armador: títulos, etiquetas, botones y ayudas. Se editan en
 * el panel (Textos y fotos del sitio › Corte a medida) y llegan resueltos del
 * servidor; cada parte de la pantalla los toma de acá con `useTextos`.
 */
type TextosDelCorte = TextosDe<typeof CORTE>;
const Textos = createContext<TextosDelCorte | null>(null);

function useTextos(): TextosDelCorte {
  const t = use(Textos);
  if (!t) throw new Error("El armador va dentro de VistaDeCorteDeQuienMira");
  return t;
}

/**
 * El despiece a medio cargar queda en el navegador: en la obra se corta la
 * señal o se cierra la pestaña, y perder veinte medidas es tener que volver a
 * medir.
 */
const BORRADOR = "mjbj:corte:borrador";

/** El valor del desplegable de tapacanto que abre el campo de texto. */
const OTRO_CANTO = "otro";

/** A dónde va el pedido por WhatsApp: cada sucursal con su número. */
export interface SucursalDelCorte {
  slug: string;
  nombre: string;
  whatsapp: string | null;
}

/** Lo que se calcula de cada grupo antes de pedirle el plano a Go. */
interface GrupoResuelto {
  grupo: GrupoDelArmador;
  placa: PlacaCortable | undefined;
  mitad: Mitad;
  medida: MedidaDePlaca;
  piezas: PiezaDelPedido[];
}

/**
 * El armador de cortes del sitio: la herramienta principal desde que salieron
 * las calculadoras (notas del 9/11/2026).
 *
 * - **Piezas, como un despiece de mueble.** Las tiras por metro lineal se
 *   fueron el 8/12/2026 (la clienta): nadie las entendía y una tira es una
 *   pieza más.
 * - **El canto se elige por lado**: cada pieza abre su editor con el dibujo
 *   grande y los atajos (`EditorDeCanto`), y se guarda como cuántos lados del
 *   largo y del ancho.
 * - **La veta se explica y se ve**: el botón dice qué hace y el plano raya
 *   las piezas que la respetan.
 * - **Varias placas en un pedido** (revisión de un carpintero, 18/11/2026):
 *   cada grupo con su placa, su tapacanto, su plano y su cuenta, y un solo
 *   WhatsApp con una sola consulta guardada. La lógica que no es pantalla
 *   está en `lib/cortes/armador.ts`.
 * - **Sin acomodo a mano.** De qué placa sale cada pieza lo decide el taller.
 * - **Enter agrega una medida**, igual que en el mostrador.
 *
 * - **Cuánto comprar lo decide el sistema** (la clienta, 8/12/2026): no hay
 *   «Entera / Media»; Go acomoda en placas enteras y, placa por placa, elige
 *   la fracción más chica que alcanza entre las que vende el producto
 *   (`cortes.ArmarCompra`). La cuenta cobra esa fracción, cada pasada y cada
 *   metro de canto.
 *
 * Termina en un PDF que se descarga con todo (`/api/v1/cortes/consulta/…/pdf`,
 * recalculado en Go con la lista de quien lo baja); WhatsApp queda como
 * segunda opción. Las dos guardan el corte, que quien atiende convierte en
 * orden de corte desde el panel. Con la tienda encendida, además, al carrito.
 */
export function VistaDeCorteDeQuienMira({
  precios,
  textos,
  ...props
}: {
  placas: PlacaCortable[];
  tapacantos: Tapacanto[];
  anchoSierra: number;
  sucursales: SucursalDelCorte[];
  precios: Promise<PreciosDePlaca>;
  textos: TextosDelCorte;
}) {
  // El enlace manda la placa o el despiece: con otro hash, el armador se
  // rearma desde cero con lo que trae (la `key`).
  const hash = useHash();
  return (
    <Textos value={textos}>
      <Suspense fallback={<VistaDeCorte key={hash} {...props} hash={hash} propios={SIN_PRECIOS_PROPIOS} />}>
        <VistaConPrecios key={hash} promesa={precios} {...props} hash={hash} />
      </Suspense>
    </Textos>
  );
}

function VistaConPrecios({
  promesa,
  ...props
}: {
  placas: PlacaCortable[];
  tapacantos: Tapacanto[];
  anchoSierra: number;
  sucursales: SucursalDelCorte[];
  hash: string;
  promesa: Promise<PreciosDePlaca>;
}) {
  return <VistaDeCorte {...props} propios={use(promesa)} />;
}

/** Lo del público mientras llega lo de quien mira: con IVA y sin lista propia. */
const SIN_PRECIOS_PROPIOS: PreciosDePlaca = { porVariante: {}, vista: "final" };

/** Lo que va junto al precio: «+ IVA» solo para quien ve sin IVA. */
function conSufijo(monto: string, vista: VistaDePrecio, masIva: string): string {
  return vista === "neto" ? `${monto} ${masIva}` : monto;
}

/** Las piezas que manda un grupo: las filas cargadas. */
function piezasDelGrupo(g: GrupoDelArmador): PiezaDelPedido[] {
  return g.filas
    .map((f) => ({
      // Se carga en metros (8/12/2026); la API sigue en milímetros.
      largoMm: mmDeMetros(f.largo),
      anchoMm: mmDeMetros(f.ancho),
      cantidad: Math.round(Number(f.cantidad) || 0),
      respetaVeta: f.veta ? 1 : 0,
      ...contarCanto(f.lados),
      etiqueta: f.nombre.trim() || null,
    }))
    .filter((p) => p.largoMm > 0 && p.anchoMm > 0 && p.cantidad > 0);
}

const CUENTA_VACIA: PresupuestoDeCorte = {
  placasEnteras: 0,
  fraccion: 1,
  precioPorPlaca: 0,
  subtotalPlacas: 0,
  pasadasCobrables: 0,
  precioPorPasada: 0,
  subtotalCorte: 0,
  metrosCanto: 0,
  subtotalCanto: 0,
  total: 0,
  faltan: [],
};

function VistaDeCorte({
  placas: deLaPagina,
  tapacantos,
  anchoSierra,
  sucursales,
  hash,
  propios,
}: {
  placas: PlacaCortable[];
  tapacantos: Tapacanto[];
  anchoSierra: number;
  sucursales: SucursalDelCorte[];
  /** El hash del enlace: `#placa=` o `#piezas=…&material=…` (ver `lib/cortes/enlace.ts`). */
  hash: string;
  /**
   * El precio propio de cada placa y de su corte (vacío para el público) y
   * si quien mira ve sin IVA, como en la ficha.
   */
  propios: PreciosDePlaca;
}) {
  const vista = propios.vista;
  const router = useRouter();
  const tx = useTextos();
  // Con la tienda apagada la API manda los precios en cero: el armador dibuja
  // y cuenta, pero no cobra.
  const { activa } = useTienda();

  const placas = useMemo(
    () =>
      deLaPagina.map((p) => {
        const propio = propios.porVariante[p.variantId];
        return propio ? { ...p, ...propio } : p;
      }),
    [deLaPagina, propios.porVariante],
  );
  // La placa y las piezas con que arranca: las del enlace («Pedila cortada»
  // de la ficha, o el despiece que armó el asistente) o la primera placa.
  const [delEnlace] = useState(() => leerEnlaceDeCorte(hash, placas));
  const [grupos, setGrupos] = useState<GrupoDelArmador[]>(() => [
    grupoNuevo(
      delEnlace.placa ?? placas[0]?.variantId ?? "",
      delEnlace.piezas.length > 0 ? filasDelEnlace(delEnlace.piezas) : undefined,
    ),
  ]);
  // Solo las sucursales que cortan (DONDE_SE_CORTA): hasta que la clienta
  // confirme, Casa Central no se ofrece y el chip no aparece (decisión 7 del
  // comité final). Si ninguna de las que llegan corta, van todas: mejor
  // mandar el pedido a una sucursal que no dejar mandarlo.
  const queCortan = sucursales.filter((s) => cortaPlacas(s.slug));
  const ofrecidas = queCortan.length > 0 ? queCortan : sucursales;
  // El aserradero es donde está la seccionadora: es la que arranca elegida.
  const [sucursal, setSucursal] = useState(
    ofrecidas.find((s) => s.slug === DONDE_SE_CORTA.sucursal)?.slug ?? ofrecidas[0]?.slug ?? "",
  );
  const [aviso, setAviso] = useState<string | null>(null);
  // El enlace del corte ya guardado (casos, 29): queda a mano para seguirlo.
  const [enviado, setEnviado] = useState<string | null>(null);
  const [guardando, empezar] = useTransition();

  const resueltos: GrupoResuelto[] = grupos.map((grupo) => {
    const placa = placas.find((p) => p.variantId === grupo.variantId) ?? placas[0];
    // La placa entera: de qué fracción sale cada placa lo decide Go.
    const mitad: Mitad = null;
    const medida = medidaDePlaca({ varianteLargo: placa?.largoMm, varianteAncho: placa?.anchoMm, mitad, sierra: anchoSierra });
    return { grupo, placa, mitad, medida, piezas: piezasDelGrupo(grupo) };
  });

  // El plano y el precio de cada placa los calcula Go mientras se tipea (ver
  // `lib/cortes/en-vivo.ts`).
  const { planos, cuentas, compras, calculando } = usePlanos(
    resueltos.map(
      ({ placa, medida, piezas }): PedidoDePlano => ({
        piezas,
        placaLargo: medida.largo,
        placaAncho: medida.ancho,
        anchoSierra,
        presupuesto: {
          tarifa: placa
            ? {
                material: placa.descripcion,
                priceListId: null,
                precioPorPasada: placa.precioPorPasada,
                precioPorMetroCanto: placa.precioPorMetroCanto,
              }
            : undefined,
          precioPorPlaca: placa?.precio ?? null,
          fraccion: 1,
          fracciones: (placa?.fracciones ?? []) as NonNullable<PedidoDePlano["presupuesto"]>["fracciones"],
          pctMedia: placa?.precioMediaPct,
        },
      }),
    ),
  );
  const cuentaDe = (i: number) => cuentas[i] ?? CUENTA_VACIA;
  const compraDe = (i: number): CompraDeCorte | null => compras[i] ?? null;
  // Con la tienda apagada y la regla de la calculadora apagada, la API manda
  // los precios en cero: la pantalla no muestra importes.
  const conPrecios = placas.some((p) => p.precio > 0);

  // Un grupo recién agregado y todavía vacío no frena el pedido: se manda lo
  // que tiene piezas.
  const listos = resueltos.map((r, i) => ({ ...r, i })).filter((r) => r.placa && r.piezas.length > 0);
  const sePuede = listos.length > 0 && listos.every((r) => planos[r.i]!.noEntran.length === 0) && !calculando;
  const destino = ofrecidas.find((s) => s.slug === sucursal);
  const varios = grupos.length > 1;

  function cambiarGrupo(i: number, cambio: Partial<GrupoDelArmador>) {
    setGrupos((previos) => previos.map((g, j) => (j === i ? { ...g, ...cambio } : g)));
  }

  function otraPlaca() {
    // Arranca con la placa que no se eligió todavía: el segundo grupo casi
    // nunca es de la misma.
    const usadas = new Set(grupos.map((g) => g.variantId));
    const libre = placas.find((p) => !usadas.has(p.variantId)) ?? placas[0];
    setGrupos((previos) => [...previos, grupoNuevo(libre?.variantId ?? "")]);
  }

  // Sin enlace que mande otra cosa, se ofrece retomar el último despiece.
  const crudoGuardado = useSyncExternalStore(
    () => () => {},
    () => {
      try {
        return localStorage.getItem(BORRADOR);
      } catch {
        return null;
      }
    },
    () => null,
  );
  const [retomado, setRetomado] = useState(false);
  const guardado = delEnlace.piezas.length === 0 && !retomado ? leerBorrador(crudoGuardado) : null;
  const hayCarga = grupos.some((g) => g.filas.some((f) => f.largo && f.ancho));

  useEffect(() => {
    if (!hayCarga) return;
    try {
      localStorage.setItem(BORRADOR, JSON.stringify({ grupos, unidad: "m" } satisfies Borrador));
    } catch {
      // Sin almacenamiento (modo privado) el armador anda igual.
    }
  }, [hayCarga, grupos]);

  function retomar(b: Borrador) {
    setGrupos(
      b.grupos.map((g) => ({
        ...g,
        variantId: placas.some((p) => p.variantId === g.variantId) ? g.variantId : (placas[0]?.variantId ?? ""),
      })),
    );
    setRetomado(true);
  }

  const pedidoDe = (r: GrupoResuelto) => ({
    variantId: r.placa!.variantId,
    mitad: r.mitad,
    cantoDescripcion: r.grupo.canto.trim() || null,
    piezas: r.piezas,
  });

  function comprar() {
    if (!sePuede) return;
    empezar(async () => {
      // Un corte del carrito es de una placa: va uno por grupo.
      for (const r of listos) {
        const res = await agregarCorteAlCarrito(pedidoDe(r));
        if (res.error) {
          setAviso(varios ? `Placa ${r.i + 1}: ${res.error}` : res.error);
          return;
        }
      }
      router.push("/carrito");
    });
  }

  function pedirPorWhatsapp() {
    if (!sePuede || !destino?.whatsapp) return;
    // La ventana se abre ya, dentro del clic: abierta después de esperar al
    // servidor, el navegador del teléfono la bloquea.
    const ventana = window.open("", "_blank");
    empezar(async () => {
      const r = await guardarConsultaDeCorte({ sucursal, grupos: listos.map(pedidoDe) });
      if (!r.token) {
        ventana?.close();
        setAviso(r.error ?? "No se pudo guardar el corte. Probá de nuevo en un momento.");
        return;
      }
      setEnviado(r.token);
      const texto = textoDelPedido(
        listos.map((g) => ({ placa: g.placa!.descripcion, mitad: g.mitad, canto: g.grupo.canto, piezas: g.piezas })),
        `${window.location.origin}/corte/c/${r.token}`,
      );
      const url = `https://wa.me/${destino.whatsapp}?text=${encodeURIComponent(texto)}`;
      if (ventana) ventana.location.href = url;
      else window.location.href = url;
    });
  }

  /**
   * El presupuesto en PDF: se guarda el corte y se baja el PDF, que Go arma
   * de nuevo con la lista de quien lo pide. Es lo principal desde el
   * 8/12/2026: «la gente no tiene que pedir por WhatsApp».
   */
  function descargarPdf() {
    if (!sePuede) return;
    empezar(async () => {
      const r = await guardarConsultaDeCorte({ sucursal, grupos: listos.map(pedidoDe) });
      if (!r.token) {
        setAviso(r.error ?? "No se pudo guardar el corte. Probá de nuevo en un momento.");
        return;
      }
      setAviso(null);
      setEnviado(r.token);
      // Un enlace de descarga y no una navegación: es un archivo, no una
      // página, y el armador queda como estaba.
      const enlace = document.createElement("a");
      enlace.href = `/api/v1/cortes/consulta/${encodeURIComponent(r.token)}/pdf`;
      enlace.download = "";
      document.body.append(enlace);
      enlace.click();
      enlace.remove();
    });
  }

  /*
   * «¿Están en mm?» antes de mandar, si el lado más largo del despiece mide
   * menos de 300 (T4, hallazgo 22; la regla en `medidasSospechosas`). Una sola vez por armado: contestado que
   * sí, no se vuelve a preguntar.
   */
  const [preguntaMm, setPreguntaMm] = useState<"whatsapp" | "carrito" | "pdf" | null>(null);
  // En metros, un lado de 10 o más se tipeó en mm o en cm (unidadSospechosa).
  const sospechosas = unidadSospechosa(grupos.flatMap((g) => g.filas));
  function antesPreguntar(que: "whatsapp" | "carrito" | "pdf") {
    if (sospechosas) {
      setPreguntaMm(que);
      return;
    }
    if (que === "whatsapp") pedirPorWhatsapp();
    else if (que === "pdf") descargarPdf();
    else comprar();
  }
  // «Pasar a metros»: todas las placas, desde la unidad que se detectó.
  function pasarAMetros() {
    if (!sospechosas) return;
    setGrupos((previos) => previos.map((g) => ({ ...g, filas: filasEnMetros(g.filas, sospechosas) })));
    setPreguntaMm(null);
  }
  function corregir() {
    setPreguntaMm(null);
    setEnMovil("piezas");
    requestAnimationFrame(() => document.querySelector<HTMLInputElement>("[data-largo]")?.focus());
  }

  // Lo que suma el pedido: lo que hay que comprar, sus pasadas y su canto.
  const totales = resueltos.reduce(
    (t, r, i) => {
      const c = compraDe(i);
      return {
        placas: t.placas + (c ? c.placas.length : planos[i]!.placas.length),
        pasadas: t.pasadas + (c ? c.pasadas : planos[i]!.pasadas),
        metros: t.metros + (c ? c.metrosCanto : cuentaDe(i).metrosCanto),
        // En la vista de quien mira: el profesional, sin IVA (la misma
        // cuenta que el PDF del corte).
        total: t.total + (c ? cuentaEnVista(c, alicuotaDe(r.placa), vista).total : 0),
      };
    },
    { placas: 0, pasadas: 0, metros: 0, total: 0 },
  );
  // Qué día saldría si lo encarga hoy: lo mismo que va a decir el PDF y,
  // después, el seguimiento (cortes.SiEntraAhora).
  const cola = useCuandoSale(
    calculando || totales.placas === 0
      ? null
      : {
          placas: totales.placas,
          pasadas: totales.pasadas,
          piezas: resueltos.reduce((n, r) => n + r.piezas.reduce((m, p) => m + p.cantidad, 0), 0),
          sucursal,
        },
  );
  const sale = totales.placas > 0 ? diaCorto(cola, { hoy: tx.saleHoy, manana: tx.saleManana }) : null;

  // La placa que se está editando. Con una sola, siempre es esa.
  const [activo, setActivo] = useState(0);
  const iActivo = Math.min(activo, grupos.length - 1);
  // En el teléfono no entran las tres columnas: piezas o plano, de a uno.
  const [enMovil, setEnMovil] = useState<"piezas" | "plano">("piezas");

  function sacarPlaca(i: number) {
    setGrupos((previos) => previos.filter((_, j) => j !== i));
    setActivo((a) => (a >= i && a > 0 ? a - 1 : a));
  }

  function agregarPlaca() {
    otraPlaca();
    setActivo(grupos.length);
    setEnMovil("piezas");
  }

  const actual = resueltos[iActivo]!;
  const planoActual = planos[iActivo]!;
  const compraActual = compraDe(iActivo);

  // El principal: el presupuesto en PDF, con todo.
  const botonPdf = (
    <button
      type="button"
      onClick={() => antesPreguntar("pdf")}
      disabled={!sePuede || guardando}
      className="inline-flex h-[50px] shrink-0 items-center justify-center gap-2 rounded-[10px] bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-50"
    >
      {guardando ? <Loader2 className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
      <span className="min-[400px]:hidden">{tx.descargarCorto}</span>
      <span className="hidden min-[400px]:inline">{tx.descargar}</span>
    </button>
  );
  // WhatsApp queda de segunda: un <button> y no `BotonWhatsapp`, porque antes
  // de abrirlo guarda el corte.
  const botonWhatsapp = (
    <button
      type="button"
      onClick={() => antesPreguntar("whatsapp")}
      disabled={!sePuede || guardando || !destino?.whatsapp}
      aria-label={tx.whatsapp}
      title={tx.whatsapp}
      className="inline-flex h-[50px] w-[50px] shrink-0 items-center justify-center rounded-[10px] border border-linea text-whatsapp-boton transition-colors hover:bg-sitio-alt disabled:opacity-50"
    >
      <MessageCircle className="h-5 w-5" />
    </button>
  );

  return (
    <div data-sin-flotantes className="pb-28 lg:pb-0">
      {/* La barra del pedido entero: lo que suma todo y el botón para
          mandarlo, siempre a la vista. Antes estaba en una tarjeta al
          costado y, con varias placas, quedaba lejos de lo que se cargaba. */}
      {/* A 320 px el título y el horario se salían de la tarjeta: la fila de
          «Entera · Media a lo largo · Media al ancho» no bajaba y ensanchaba
          la página entera; ahora los grupos de opciones bajan de fila y el
          título se achica en el teléfono. */}
      <header className="superficie flex flex-wrap items-center gap-x-6 gap-y-3 rounded-2xl px-4 py-3.5 sm:px-5">
        <div className="mr-auto min-w-0">
          {/* Sin «En el aserradero» ni los horarios abajo: eran relleno (la
              clienta, 8/12/2026). */}
          <h1 className="text-[22px] font-bold leading-tight tracking-[-0.02em] sm:text-[24px]">{tx.titulo}</h1>
        </div>

        <dl aria-busy={calculando} className={`hidden items-center gap-6 transition-opacity sm:flex ${calculando ? "opacity-45" : ""}`}>
          <Cifra valor={totales.placas} nombre={totales.placas === 1 ? "placa" : "placas"} />
          <Cifra valor={totales.pasadas} nombre={totales.pasadas === 1 ? "pasada" : "pasadas"} />
          <Cifra valor={Math.round(totales.metros * 100) / 100} nombre={tx.mDeCanto} />
          {conPrecios && totales.total > 0 && (
            <Cifra valor={formatearMonto(totales.total)} nombre={vista === "neto" ? tx.totalSinIva : tx.total} />
          )}
          {sale && <Cifra valor={sale} nombre={tx.sale} />}
        </dl>

        {ofrecidas.length > 1 && (
          <div className="flex flex-wrap gap-1.5" role="group" aria-label="Sucursal">
            {ofrecidas.map((s) => (
              <Chip key={s.slug} activo={sucursal === s.slug} onClick={() => setSucursal(s.slug)}>
                {s.nombre}
              </Chip>
            ))}
          </div>
        )}

        {preguntaMm ? (
          <PreguntaUnidad className="hidden lg:flex" unidad={sospechosas ?? "mm"} onPasar={pasarAMetros} onCorregir={corregir} />
        ) : (
          <div className="hidden gap-2 lg:flex">
            {activa && (
              <button
                type="button"
                onClick={() => antesPreguntar("carrito")}
                disabled={!sePuede || guardando}
                aria-label={tx.carrito}
                className="inline-flex h-12 items-center justify-center gap-2 rounded-[10px] bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-50"
              >
                <ShoppingCart className="h-4 w-4" />
              </button>
            )}
            {botonWhatsapp}
            {botonPdf}
          </div>
        )}
      </header>

      {aviso && (
        <p className="mt-3 rounded-lg bg-[#fdf1ea] px-3.5 py-2.5 text-[14.5px] text-[#8a3b12]">{aviso}</p>
      )}

      {enviado && (
        <div role="status" className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-lg bg-naranja-claro px-4 py-3">
          <p className="text-[15px] text-acento-sobre-claro">{tx.enviado}</p>
          <a
            href={`/corte/c/${enviado}`}
            className="inline-flex h-11 items-center rounded-lg bg-accion px-4 text-[15px] font-semibold text-white hover:bg-accion-hover"
          >
            {tx.seguirMiCorte}
          </a>
        </div>
      )}

      {guardado && !hayCarga && (
        <button
          type="button"
          onClick={() => retomar(guardado)}
          className="mt-3 inline-flex h-11 items-center gap-2 rounded-lg bg-naranja-claro px-4 text-[14.5px] font-semibold text-acento-sobre-claro"
        >
          <RotateCcw className="h-4 w-4" />
          {rellenar(tx.seguir, {
            n: medidasDelBorrador(guardado),
            medidas: medidasDelBorrador(guardado) === 1 ? "medida" : "medidas",
          })}
        </button>
      )}

      {/* El espacio de trabajo: las placas del pedido, la que se edita y su
          plano, las tres a la vista en una pantalla ancha. En el teléfono las
          placas pasan a pestañas y piezas y plano se alternan. */}
      <div className="mt-4 grid gap-4 lg:h-[calc(100dvh-230px)] lg:min-h-[560px] lg:grid-cols-[220px_minmax(0,1.5fr)_minmax(0,1fr)]">
        <nav aria-label="Placas del pedido" className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:flex lg:flex-col lg:overflow-y-auto">
          {resueltos.map((r, i) => {
            const plano = planos[i]!;
            const cuantas = r.piezas.reduce((n, p) => n + p.cantidad, 0);
            const aprovechado =
              plano.placas.length > 0
                ? Math.round((plano.placas.reduce((n, h) => n + h.aprovechado, 0) / plano.placas.length) * 100)
                : null;
            const [material, ...resto] = (r.placa?.descripcion ?? "Placa").split(" — ");
            return (
              <button
                key={r.grupo.clave}
                type="button"
                onClick={() => setActivo(i)}
                aria-current={i === iActivo ? "true" : undefined}
                className={`min-w-0 rounded-xl px-4 py-3 text-left transition-colors ${
                  i === iActivo ? "bg-oscuro-marca text-white" : "superficie hover:bg-sitio-alt"
                }`}
              >
                <span className="block text-[15px] font-semibold leading-snug">{material}</span>
                <span className={`block text-[13px] ${i === iActivo ? "text-white/70" : "text-texto-2"}`}>
                  {/* En metros, como el resto de la pantalla: la descripción
                      de la placa viene en milímetros («2440 × 1220 mm»). */}
                  {resto.at(-1) && descripcionEnMetros(resto.at(-1)!)}
                </span>
                <span className={`tabular mt-1.5 block text-[13px] ${i === iActivo ? "text-white/85" : "text-texto-3"}`}>
                  {cuantas} {cuantas === 1 ? "pieza" : "piezas"}
                  {compraDe(i)?.placas.length
                    ? ` · ${queComprar(compraDe(i)!)}`
                    : aprovechado !== null && ` · ${plano.placas.length} ${plano.placas.length === 1 ? "placa" : "placas"} · ${aprovechado}%`}
                  {plano.noEntran.length > 0 && ` · ${tx.noEntra}`}
                </span>
              </button>
            );
          })}
          <button
            type="button"
            onClick={agregarPlaca}
            className="inline-flex min-w-0 items-center justify-center gap-2 rounded-xl border-2 border-dashed border-linea px-4 py-3 text-[15px] font-semibold text-texto-2 transition-colors hover:bg-sitio-alt"
          >
            <Plus className="h-4 w-4" />
            {tx.otraPlaca}
          </button>
        </nav>

        <div className="flex gap-1.5 lg:hidden" role="group" aria-label="Qué ver">
          <Chip activo={enMovil === "piezas"} onClick={() => setEnMovil("piezas")} ancho>
            {tx.piezas}
          </Chip>
          <Chip activo={enMovil === "plano"} onClick={() => setEnMovil("plano")} ancho>
            {tx.plano}
            {planoActual.placas.length > 0 ? ` (${planoActual.placas.length})` : ""}
          </Chip>
        </div>

        <section className={`superficie flex min-h-0 flex-col rounded-2xl ${enMovil === "plano" ? "hidden lg:flex" : ""}`}>
          <EditorDeGrupo
            key={actual.grupo.clave}
            resuelto={actual}
            placas={placas}
            tapacantos={tapacantos}
            activa={activa}
            vista={vista}
            alCambiar={(cambio) => cambiarGrupo(iActivo, cambio)}
            alSacar={varios ? () => sacarPlaca(iActivo) : undefined}
          />
        </section>

        <section
          aria-label="Plano"
          className={`superficie min-h-0 overflow-y-auto rounded-2xl p-4 ${enMovil === "piezas" ? "hidden lg:block" : ""}`}
        >
          {planoActual.noEntran.length > 0 && (
            <p className="mb-3 rounded-lg bg-[#fdf1ea] px-3.5 py-2.5 text-[14.5px] text-[#8a3b12]">
              {planoActual.noEntran.length === 1
                ? tx.unaNoEntra
                : rellenar(tx.variasNoEntran, { n: planoActual.noEntran.length })}
              : {planoActual.noEntran.map((p) => medidaEnMetros(p.largoMm, p.anchoMm)).join(", ")}.
            </p>
          )}
          {compraActual && compraActual.placas.length > 0 ? (
            <>
              <h2 className="mb-3 text-[13px] font-semibold uppercase tracking-[0.06em] text-texto-3">{tx.queComprar}</h2>
              <div className="space-y-5">
                {compraActual.placas.map((p, n) => (
                  <PlacaComprada
                    key={n}
                    numero={n + 1}
                    placa={p}
                    piezas={actual.piezas}
                    conPrecios={conPrecios}
                    vista={vista}
                    alicuota={alicuotaDe(actual.placa)}
                  />
                ))}
              </div>
              <div className="mt-3">
                <LeyendaDelPlano
                  plano={{ placas: compraActual.placas.flatMap((p) => p.plano.placas) }}
                  piezas={actual.piezas}
                />
              </div>
              <CuentaDelCorte compra={compraActual} conPrecios={conPrecios} vista={vista} alicuota={alicuotaDe(actual.placa)} />
            </>
          ) : planoActual.placas.length > 0 ? (
            <PlanoSimple plano={planoActual} unaColumna piezas={actual.piezas} enMetros />
          ) : (
            <div className="flex h-full min-h-[220px] items-center justify-center rounded-xl bg-hundida">
              <span className="tabular-nums text-texto-3">
                {medidaEnMetros(actual.medida.largo, actual.medida.ancho)}
              </span>
            </div>
          )}
        </section>
      </div>

      {/* En el teléfono, la cuenta y el botón abajo y fijos: con el teclado
          abierto y veinte medidas, el botón quedaba al final de todo. */}
      <div className="fixed inset-x-0 bottom-0 z-40 flex items-center gap-2 bg-card px-4 py-3 min-[360px]:gap-3 shadow-[0_-8px_24px_-12px_rgb(60_50_40_/_0.35)] lg:hidden">
        {/* Mientras recalcula, la cuenta anterior queda tenue: se leía como
            el total de lo recién cargado (clientes del sitio, 2/1/2027). */}
        <p
          aria-busy={calculando}
          className={`tabular mr-auto min-w-0 text-[14px] leading-tight text-texto-2 transition-opacity ${calculando ? "opacity-45" : ""}`}
        >
          <strong className="text-base text-foreground">
            {totales.placas} {totales.placas === 1 ? "placa" : "placas"}
          </strong>
          <br />
          {conPrecios && totales.total > 0
            ? conSufijo(formatearMonto(totales.total), vista, tx.masIva)
            : `${totales.pasadas} ${totales.pasadas === 1 ? "pasada" : "pasadas"}`}
          {sale && (
            <>
              <br />
              {rellenar(tx.saleMovil, { dia: sale })}
            </>
          )}
        </p>
        {preguntaMm ? (
          <PreguntaUnidad unidad={sospechosas ?? "mm"} onPasar={pasarAMetros} onCorregir={corregir} />
        ) : (
          <>
            {/* Con la tienda encendida, el carrito también acá: arriba vive en
                la barra de pantalla ancha y en el teléfono desaparecía. */}
            {activa && (
              <button
                type="button"
                onClick={() => antesPreguntar("carrito")}
                disabled={!sePuede || guardando}
                aria-label={tx.carrito}
                className="inline-flex h-12 w-12 shrink-0 items-center justify-center rounded-[10px] bg-accion text-white transition-colors hover:bg-accion-hover disabled:opacity-50"
              >
                <ShoppingCart className="h-5 w-5" />
              </button>
            )}
            {botonWhatsapp}
            {botonPdf}
          </>
        )}
      </div>
    </div>
  );
}

/** La alícuota de la placa; la de antes de que Go la mandara, el 21. */
function alicuotaDe(placa: PlacaCortable | undefined): number {
  return placa?.alicuotaIva || ALICUOTA_DEL_CORTE;
}

/** «1 entera + ¼ en cruz», lo que dice la tarjeta de cada placa del pedido. */
function queComprar(c: CompraDeCorte): string {
  const cuenta = new Map<string, number>();
  for (const p of c.placas) {
    const nombre = p.fraccion.clave === "entera" ? "entera" : p.fraccion.corto;
    cuenta.set(nombre, (cuenta.get(nombre) ?? 0) + 1);
  }
  return [...cuenta]
    .map(([nombre, n]) => (nombre === "entera" ? `${n} ${n === 1 ? "entera" : "enteras"}` : n === 1 ? nombre : `${n} × ${nombre}`))
    .join(" + ");
}

/**
 * Una placa a comprar: qué es (la entera o la fracción justa), su medida, su
 * precio y sus pasadas, y su plano a la medida de lo que se compra.
 */
function PlacaComprada({
  numero,
  placa,
  piezas,
  conPrecios,
  vista,
  alicuota,
}: {
  numero: number;
  placa: CompraDeCorte["placas"][number];
  piezas: PiezaDelPedido[];
  conPrecios: boolean;
  vista: VistaDePrecio;
  alicuota: number;
}) {
  const tx = useTextos();
  const f = placa.fraccion;
  return (
    <figure className="m-0 space-y-2">
      <figcaption className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
        <span className="min-w-0">
          <span className="block text-base font-semibold">
            {numero}. {f.nombre}
          </span>
          <span className="tabular-nums block text-[13.5px] text-texto-2">
            {medidaEnMetros(f.largo, f.ancho)} · {placa.piezas} {placa.piezas === 1 ? "pieza" : "piezas"} · {placa.pasadas}{" "}
            {placa.pasadas === 1 ? "pasada" : "pasadas"}
          </span>
        </span>
        {conPrecios && (
          <span className="tabular-nums text-base font-semibold">
            {conSufijo(formatearMonto(montoEnVista(placa.precio, alicuota, vista)), vista, tx.masIva)}
          </span>
        )}
      </figcaption>
      <PlanoSimple plano={placa.plano} unaColumna piezas={piezas} sinTitulo sinLeyenda enMetros />
    </figure>
  );
}

/** La cuenta del grupo: material, cada pasada y cada metro de canto. */
function CuentaDelCorte({
  compra: final,
  conPrecios,
  vista,
  alicuota,
}: {
  compra: CompraDeCorte;
  conPrecios: boolean;
  vista: VistaDePrecio;
  alicuota: number;
}) {
  const tx = useTextos();
  // Sin IVA para el profesional, como en la ficha; el final va debajo.
  const compra = cuentaEnVista(final, alicuota, vista);
  const sinIva = vista === "neto";
  const metros = Math.round(compra.metrosCanto * 100) / 100;
  return (
    <dl className="mt-5 space-y-1.5 border-t border-linea-tenue pt-4 text-[14.5px]">
      <Detalle que={tx.material} detalle={queComprar(compra)} cuanto={conPrecios ? compra.subtotalMaterial : null} />
      <Detalle
        que={tx.corte}
        detalle={`${compra.pasadas} ${compra.pasadas === 1 ? "pasada" : "pasadas"}${conPrecios ? ` × ${formatearMonto(compra.precioPorPasada)}` : ""}`}
        cuanto={conPrecios ? compra.subtotalCorte : null}
      />
      {compra.metrosCanto > 0 && (
        <Detalle
          que={tx.tapacanto}
          detalle={`${metros.toLocaleString("es-AR")} m${conPrecios ? ` × ${formatearMonto(compra.precioPorMetroCanto)}` : ""}`}
          cuanto={conPrecios ? compra.subtotalCanto : null}
        />
      )}
      {conPrecios && (
        <div className="flex items-baseline justify-between gap-3 pt-1.5 text-base font-bold">
          <dt>{sinIva ? tx.totalCuentaSinIva : tx.totalCuenta}</dt>
          <dd className="tabular-nums">{formatearMonto(compra.total)}</dd>
        </div>
      )}
      {conPrecios && sinIva && (
        <div className="flex items-baseline justify-between gap-3 text-[14.5px] text-texto-2">
          <dt>{tx.conIva}</dt>
          <dd className="tabular-nums">{formatearMonto(final.total)}</dd>
        </div>
      )}
    </dl>
  );
}

function Detalle({ que, detalle, cuanto }: { que: string; detalle: string; cuanto: number | null }) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <dt className="min-w-0">
        <span className="font-medium">{que}</span> <span className="text-texto-2">· {detalle}</span>
      </dt>
      {cuanto !== null && <dd className="tabular-nums shrink-0">{formatearMonto(cuanto)}</dd>}
    </div>
  );
}

/**
 * La placa que se edita: material, media placa y tapacanto en una fila, y las
 * piezas como una planilla. En pantalla ancha cada pieza es un renglón con
 * los encabezados arriba una sola vez.
 */
function EditorDeGrupo({
  resuelto: { grupo, placa, medida },
  placas,
  tapacantos,
  activa,
  vista,
  alCambiar,
  alSacar,
}: {
  resuelto: GrupoResuelto;
  placas: PlacaCortable[];
  tapacantos: Tapacanto[];
  activa: boolean;
  /** Sin IVA para el profesional: el precio de cada placa dice «+ IVA». */
  vista: VistaDePrecio;
  alCambiar: (cambio: Partial<GrupoDelArmador>) => void;
  alSacar?: () => void;
}) {
  const { filas } = grupo;
  const tx = useTextos();
  const lista = useRef<HTMLDivElement>(null);
  // Qué pieza tiene abierto el editor del canto (una a la vez).
  const [cantoAbierto, setCantoAbierto] = useState<number | null>(null);
  const [queEsVeta, setQueEsVeta] = useState(false);

  function actualizar<K extends keyof Fila>(i: number, campo: K, valor: Fila[K]) {
    alCambiar({ filas: filas.map((f, j) => (j === i ? { ...f, [campo]: valor } : f)) });
  }

  // Enter en el último renglón agrega otro y salta a su largo: se carga un
  // despiece entero sin tocar el mouse.
  function agregarFila() {
    alCambiar({ filas: [...filas, filaVacia()] });
    requestAnimationFrame(() => {
      const largos = lista.current?.querySelectorAll<HTMLInputElement>("[data-largo]");
      largos?.[largos.length - 1]?.focus();
    });
  }

  // Lo pegado reemplaza el renglón donde se pegó (y los vacíos de abajo).
  function pegarLista(i: number, e: React.ClipboardEvent) {
    const nuevas = leerListaPegada(e.clipboardData.getData("text"));
    if (!nuevas) return;
    e.preventDefault();
    alCambiar({ filas: [...filas.slice(0, i), ...nuevas, ...filas.slice(i + 1).filter((f) => f.largo || f.ancho)] });
  }

  // La planilla se arma según el ancho de su columna (`@container`), no el de
  // la pantalla: a 1024 px la columna del centro mide ~430 px y las columnas
  // fijas se salían de costado.
  const columnas = "@2xl:grid @2xl:grid-cols-[minmax(124px,1fr)_84px_84px_56px_120px_124px_36px] @2xl:items-center @2xl:gap-2";

  return (
    <>
      <div className="flex flex-wrap items-end gap-2 border-b border-linea-tenue p-4">
        <label className="block min-w-[240px] flex-1">
          <span className="sr-only">Placa</span>
          <select
            value={placa?.variantId ?? ""}
            onChange={(e) => alCambiar({ variantId: e.target.value })}
            className="h-11 w-full rounded-lg border border-linea bg-background px-3 text-base font-medium"
          >
            {placas.map((p) => (
              <option key={p.variantId} value={p.variantId}>
                {activa
                  ? `${descripcionEnMetros(p.descripcion)} — ${conSufijo(formatearMonto(montoEnVista(p.precio, alicuotaDe(p), vista)), vista, tx.masIva)}`
                  : descripcionEnMetros(p.descripcion)}
              </option>
            ))}
          </select>
        </label>
        {alSacar && (
          <button
            type="button"
            onClick={alSacar}
            aria-label="Sacar esta placa del pedido"
            className="flex h-11 w-11 items-center justify-center rounded-lg text-texto-3 transition-colors hover:bg-sitio-alt hover:text-destructive"
          >
            <Trash2 className="h-4 w-4" />
          </button>
        )}
        <div className="flex w-full flex-wrap items-end gap-2">
          <div className="min-w-[220px] flex-1">
            <ElegirTapacanto key={grupo.clave} grupo={grupo} tapacantos={tapacantos} alCambiar={alCambiar} />
          </div>
          <span className="pb-3 text-sm tabular-nums text-texto-3">
            {rellenar(tx.placaDe, { medida: medidaEnMetros(medida.largo, medida.ancho) })}
          </span>
        </div>
      </div>

        {/* En el teléfono la lista deja libre la columna del WhatsApp
            flotante (60 px a 16 px del borde, globals.css): el tacho de cada
            pieza quedaba debajo al ir bajando (revisión del 17/12/2026). El
            flotante sigue en todas las páginas; la lista se corre. */}
        <div ref={lista} className="@container min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-4 pb-4 max-lg:pr-16">
          {/* Qué es la veta, a pedido (la clienta, 8/12/2026: «explicar si a
              favor o en contra»). Plegada para no llenar la planilla. */}
          {queEsVeta && <ExplicacionDeVeta alCerrar={() => setQueEsVeta(false)} />}
          <div className={`sticky top-0 z-10 hidden bg-card py-2 text-[13px] font-semibold uppercase tracking-[0.04em] text-texto-3 ${columnas}`}>
            <span>{tx.nombre}</span>
            <span>{tx.largo}</span>
            <span>{tx.ancho}</span>
            <span>{tx.cantidad}</span>
            <span className="text-center">{tx.canto}</span>
            <span className="flex items-center justify-center gap-1">
              {tx.veta}
              <BotonQueEsVeta abierto={queEsVeta} alCambiar={setQueEsVeta} />
            </span>
            <span />
          </div>
          <div className="divide-y divide-linea-tenue">
            {filas.map((f, i) => (
              <div
                key={i}
                className={`flex flex-wrap items-center gap-2 py-2.5 ${columnas}`}
                onPaste={(e) => pegarLista(i, e)}
                onKeyDown={(e) => {
                  if (e.key !== "Enter") return;
                  // Enter sobre un botón (Veta, un lado del canto) hace lo del botón.
                  if ((e.target as HTMLElement).tagName !== "INPUT") return;
                  e.preventDefault();
                  if (i === filas.length - 1) agregarFila();
                }}
              >
                {/* En el teléfono el tacho va al lado del nombre: abajo a la
                    derecha caía en la columna del WhatsApp flotante. */}
                <label className="block min-w-0 flex-1 @2xl:w-auto">
                  <span className="sr-only">{tx.nombrePieza}</span>
                  <input
                    type="text"
                    value={f.nombre}
                    onChange={(e) => actualizar(i, "nombre", e.target.value)}
                    placeholder={tx.nombrePieza}
                    maxLength={40}
                    className="h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
                  />
                </label>
                <div className="order-2 grid w-full grid-cols-[1fr_1fr_72px] gap-2 @2xl:contents">
                  <Numero etiqueta={tx.largo} valor={f.largo} alCambiar={(v) => actualizar(i, "largo", v)} placeholder="1,20" marca="largo" decimal />
                  <Numero etiqueta={tx.ancho} valor={f.ancho} alCambiar={(v) => actualizar(i, "ancho", v)} placeholder="0,40" decimal />
                  <Numero etiqueta={tx.cantidad} valor={f.cantidad} alCambiar={(v) => actualizar(i, "cantidad", v)} />
                </div>
                <div className="order-2 flex justify-center @2xl:order-none">
                  <BotonDeCanto
                    lados={f.lados}
                    abierto={cantoAbierto === i}
                    alTocar={() => setCantoAbierto(cantoAbierto === i ? null : i)}
                  />
                </div>
                <div className="order-2 flex items-center justify-center gap-1 @2xl:order-none">
                  <BotonDeVeta activo={f.veta} alCambiar={() => actualizar(i, "veta", !f.veta)} />
                  <span className="@2xl:hidden">
                    <BotonQueEsVeta abierto={queEsVeta} alCambiar={setQueEsVeta} />
                  </span>
                </div>
                <button
                  type="button"
                  onClick={() => alCambiar({ filas: filas.length === 1 ? [filaVacia()] : filas.filter((_, j) => j !== i) })}
                  aria-label={`Sacar la medida ${i + 1}`}
                  className="order-1 flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-texto-2 transition-colors hover:bg-sitio-alt hover:text-destructive @2xl:order-none"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
                {cantoAbierto === i && (
                  <EditorDeCanto
                    largo={mmDeMetros(f.largo)}
                    ancho={mmDeMetros(f.ancho)}
                    lados={f.lados}
                    alCambiar={(lados) => actualizar(i, "lados", lados)}
                    alCerrar={() => setCantoAbierto(null)}
                  />
                )}
              </div>
            ))}
          </div>
          <button
            type="button"
            onClick={agregarFila}
            className="mt-2 inline-flex h-11 items-center gap-2 rounded-lg px-3 text-[14.5px] font-semibold text-acento-texto transition-colors hover:bg-sitio-alt"
          >
            <Plus className="h-4 w-4" />
            {tx.otraMedida}
          </button>
        </div>
    </>
  );
}

/**
 * El tapacanto del grupo: los del catálogo en un desplegable, con su tipo y
 * su espesor, y «Otro» para escribirlo. Sin tapacantos cargados en el
 * catálogo queda el campo de texto de siempre.
 */
function ElegirTapacanto({
  grupo,
  tapacantos,
  alCambiar,
}: {
  grupo: GrupoDelArmador;
  tapacantos: Tapacanto[];
  alCambiar: (cambio: Partial<GrupoDelArmador>) => void;
}) {
  const tx = useTextos();
  const elegido = tapacantos.find((t) => t.variantId === grupo.cantoId);
  // Texto escrito a mano (o un borrador viejo): queda en «Otro».
  const valor = elegido ? elegido.variantId : grupo.canto ? OTRO_CANTO : "";
  const [abierto, setAbierto] = useState(valor === OTRO_CANTO);
  const libre = (
    <input
      value={grupo.canto}
      onChange={(e) => alCambiar({ canto: e.target.value, cantoId: null })}
      // El ejemplo vuelve (comité final): «Tapacanto» solo no decía qué
      // escribir, y el color es lo que pregunta quien atiende.
      placeholder={tx.tapacantoEjemplo}
      aria-label={tapacantos.length > 0 ? "Otro tapacanto" : undefined}
      className="h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
    />
  );
  if (tapacantos.length === 0) {
    return (
      <label className="block">
        <span className="sr-only">Color del tapacanto</span>
        {libre}
      </label>
    );
  }
  const enOtro = (abierto || valor === OTRO_CANTO) && !elegido;
  return (
    <div>
      <label className="block">
        <span className="sr-only">Tapacanto</span>
        <select
          value={enOtro ? OTRO_CANTO : valor}
          onChange={(e) => {
            const v = e.target.value;
            const t = tapacantos.find((x) => x.variantId === v);
            setAbierto(v === OTRO_CANTO);
            alCambiar(t ? { canto: nombreDelTapacanto(t), cantoId: t.variantId } : { canto: "", cantoId: null });
          }}
          className="h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
        >
          <option value="">{tx.tapacantoSinElegir}</option>
          {tapacantos.map((t) => (
            <option key={t.variantId} value={t.variantId}>
              {nombreDelTapacanto(t)}
            </option>
          ))}
          <option value={OTRO_CANTO}>{tx.tapacantoOtro}</option>
        </select>
      </label>
      {enOtro && <div className="mt-2">{libre}</div>}
    </div>
  );
}

/**
 * El hash de la dirección. En el servidor no hay hash, así que la primera
 * pintura es la de siempre y React la corrige al hidratar, sin aviso de
 * diferencia.
 */
function useHash(): string {
  return useSyncExternalStore(
    (avisar) => {
      window.addEventListener("hashchange", avisar);
      return () => window.removeEventListener("hashchange", avisar);
    },
    () => window.location.hash,
    () => "",
  );
}

function Chip({
  activo,
  onClick,
  ancho,
  children,
}: {
  activo: boolean;
  onClick: () => void;
  ancho?: boolean;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={activo}
      className={`h-11 rounded-lg px-3.5 text-[14.5px] font-medium transition-colors ${ancho ? "flex-1" : ""} ${
        activo ? "bg-accion text-white" : "border border-linea text-texto-2 hover:bg-sitio-alt"
      }`}
    >
      {children}
    </button>
  );
}

function Numero({
  etiqueta,
  valor,
  alCambiar,
  visible,
  placeholder,
  decimal,
  marca,
}: {
  etiqueta: string;
  valor: string;
  alCambiar: (v: string) => void;
  /** En la planilla la etiqueta va chica en el teléfono y en el encabezado en pantalla ancha. */
  visible?: boolean;
  placeholder?: string;
  decimal?: boolean;
  /** `largo`: el campo al que salta el foco al agregar un renglón. */
  marca?: "largo";
}) {
  return (
    <label className="block">
      <span className={visible ? "mb-1 block text-sm font-medium" : "mb-0.5 block text-xs text-texto-3 @2xl:sr-only"}>{etiqueta}</span>
      <input
        type={decimal ? "text" : "number"}
        inputMode={decimal ? "decimal" : "numeric"}
        min="1"
        value={valor}
        onChange={(e) => alCambiar(e.target.value)}
        placeholder={placeholder}
        data-largo={marca === "largo" ? "" : undefined}
        className="tabular h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
      />
    </label>
  );
}

function Cifra({ valor, nombre }: { valor: number | string; nombre: string }) {
  return (
    <div className="flex flex-col-reverse">
      <dt className="mt-0.5 text-[13px] text-texto-2">{nombre}</dt>
      <dd className="tabular text-[22px] font-bold leading-none tracking-[-0.02em]">
        {typeof valor === "number" ? String(valor).replace(".", ",") : valor}
      </dd>
    </div>
  );
}


/** «Sin canto», «1 lado», «4 lados»: lo que entra en la celda de la planilla. */
function cantoCorto(lados: LadosConCanto, tx: TextosDelCorte): string {
  const { cantoLargo, cantoAncho } = contarCanto(lados);
  const n = cantoLargo + cantoAncho;
  return n === 0 ? tx.sinCanto : n === 1 ? tx.unLado : rellenar(tx.lados, { n });
}

/**
 * La celda del canto en la planilla: el dibujo chico con los lados que lleva y
 * cuántos, como un botón que abre el editor. El dibujo de 64 px con cada lado
 * tocable no se entendía (la clienta, 8/12/2026): nadie se daba cuenta de que
 * cada lado se tocaba por separado.
 */
function BotonDeCanto({
  lados,
  abierto,
  alTocar,
}: {
  lados: LadosConCanto;
  abierto: boolean;
  alTocar: () => void;
}) {
  const tx = useTextos();
  const barra = (prendido: boolean, clase: string) => (
    <span className={`absolute rounded-full ${prendido ? "bg-accion" : "bg-transparent"} ${clase}`} />
  );
  return (
    <button
      type="button"
      onClick={alTocar}
      aria-expanded={abierto}
      aria-label={`${tx.canto}: ${cantoCorto(lados, tx)}. ${abierto ? "Cerrar" : "Elegir los lados"}`}
      className={`flex h-11 w-full items-center justify-center gap-2 rounded-lg border px-2.5 text-[14px] font-medium transition-colors ${
        abierto ? "border-accion bg-accion/10 text-foreground" : "border-linea text-texto-2 hover:border-accion"
      }`}
    >
      <span aria-hidden className="relative h-[18px] w-[26px] shrink-0 rounded-[2px] bg-sitio-alt ring-1 ring-linea">
        {barra(lados.arriba, "inset-x-0 -top-px h-[3px]")}
        {barra(lados.abajo, "inset-x-0 -bottom-px h-[3px]")}
        {barra(lados.izquierda, "inset-y-0 -left-px w-[3px]")}
        {barra(lados.derecha, "inset-y-0 -right-px w-[3px]")}
      </span>
      {cantoCorto(lados, tx)}
    </button>
  );
}

/**
 * El canto de una pieza, grande y con las medidas al costado: cada lado del
 * dibujo se toca por separado, y los atajos resuelven lo que más se pide.
 * Ocupa el ancho de la planilla, debajo de su renglón.
 */
function EditorDeCanto({
  largo,
  ancho,
  lados,
  alCambiar,
  alCerrar,
}: {
  largo: number;
  ancho: number;
  lados: LadosConCanto;
  alCambiar: (lados: LadosConCanto) => void;
  alCerrar: () => void;
}) {
  const tx = useTextos();
  const atajos: { nombre: string; lados: LadosConCanto }[] = [
    { nombre: tx.sinCanto, lados: SIN_CANTO },
    { nombre: tx.cuatroLados, lados: { arriba: true, abajo: true, izquierda: true, derecha: true } },
    { nombre: tx.dosLargos, lados: { arriba: true, abajo: true, izquierda: false, derecha: false } },
    { nombre: tx.dosAnchos, lados: { arriba: false, abajo: false, izquierda: true, derecha: true } },
    { nombre: tx.unLargo, lados: { arriba: true, abajo: false, izquierda: false, derecha: false } },
  ];
  const igual = (a: LadosConCanto, b: LadosConCanto) =>
    a.arriba === b.arriba && a.abajo === b.abajo && a.izquierda === b.izquierda && a.derecha === b.derecha;

  return (
    <div className="order-3 mt-1 flex w-full flex-wrap items-center gap-x-8 gap-y-4 rounded-xl bg-sitio-alt p-4 @2xl:order-none @2xl:col-span-full">
      <div className="grid grid-cols-[auto_auto] items-center gap-x-2 gap-y-1">
        <span />
        <span className="text-center text-[13px] font-medium tabular-nums text-texto-2">
          {tx.ladoLargo}
          {largo > 0 ? ` · ${metros(largo)} m` : ""}
        </span>
        <span className="text-[13px] font-medium tabular-nums text-texto-2 [writing-mode:vertical-rl] rotate-180">
          {tx.ladoAncho}
          {ancho > 0 ? ` · ${metros(ancho)} m` : ""}
        </span>
        <SelectorDeCanto grande largo={largo} ancho={ancho} lados={lados} alCambiar={alCambiar} />
      </div>
      <div className="min-w-[220px] flex-1 space-y-3">
        <p className="text-base font-medium">{tx.cantoTitulo}</p>
        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Atajos del canto">
          {atajos.map((a) => (
            <Chip key={a.nombre} activo={igual(lados, a.lados)} onClick={() => alCambiar(a.lados)}>
              {a.nombre}
            </Chip>
          ))}
        </div>
        <button
          type="button"
          onClick={alCerrar}
          className="inline-flex h-11 items-center gap-2 rounded-lg bg-foreground px-4 text-[14.5px] font-semibold text-background transition-opacity hover:opacity-90"
        >
          <Check className="h-4 w-4" />
          {tx.listo}
        </button>
      </div>
    </div>
  );
}

/** Respetar la veta: la pieza no se gira. Prendido, con las rayas de la veta. */
function BotonDeVeta({ activo, alCambiar }: { activo: boolean; alCambiar: () => void }) {
  const tx = useTextos();
  return (
    <button
      type="button"
      onClick={alCambiar}
      aria-pressed={activo}
      title={activo ? tx.aLaVetaAyuda : tx.libreAyuda}
      className={`flex h-11 w-full items-center justify-center gap-2 rounded-lg px-2.5 text-[14px] font-medium transition-colors ${
        activo ? "bg-accion text-white" : "border border-linea text-texto-2 hover:bg-sitio-alt"
      }`}
    >
      <span aria-hidden className="flex h-[14px] w-[18px] flex-col justify-between">
        {[0, 1, 2].map((r) => (
          <span key={r} className={`h-[2px] rounded-full ${activo ? "bg-white" : "bg-texto-3"}`} />
        ))}
      </span>
      {activo ? tx.aLaVeta : tx.libre}
    </button>
  );
}

function BotonQueEsVeta({ abierto, alCambiar }: { abierto: boolean; alCambiar: (v: boolean) => void }) {
  return (
    <button
      type="button"
      onClick={() => alCambiar(!abierto)}
      aria-expanded={abierto}
      aria-label="Qué es la veta"
      className="-my-1.5 flex h-11 w-11 items-center justify-center rounded-full text-texto-2 transition-colors hover:bg-sitio-alt hover:text-foreground"
    >
      <Info className="h-5 w-5" />
    </button>
  );
}

/**
 * Qué hace el botón de la veta, con un dibujo: la veta de la placa corre a lo
 * largo; «A la veta» deja la pieza con su largo en ese sentido (a favor de la
 * veta) y «Libre» deja que el plano la gire, y entonces puede quedar en contra.
 */
function ExplicacionDeVeta({ alCerrar }: { alCerrar: () => void }) {
  const tx = useTextos();
  const rayas = (
    <svg viewBox="0 0 120 60" className="h-[54px] w-[108px] shrink-0 rounded-[3px] ring-1 ring-linea" aria-hidden>
      <rect width="120" height="60" className="fill-card" />
      {Array.from({ length: 9 }, (_, k) => (
        <path
          key={k}
          d={`M0 ${4 + k * 6.5} C 30 ${2 + k * 6.5}, 60 ${7 + k * 6.5}, 120 ${4 + k * 6.5}`}
          fill="none"
          stroke="currentColor"
          strokeOpacity={0.28}
          strokeWidth={1.2}
        />
      ))}
    </svg>
  );
  return (
    <div className="mb-3 mt-2 flex flex-wrap items-start gap-4 rounded-xl bg-sitio-alt p-4">
      {rayas}
      <div className="min-w-[220px] flex-1 space-y-1.5 text-[14.5px] leading-snug">
        <p className="font-semibold">{tx.vetaTitulo}</p>
        <p className="text-texto-2">
          <strong className="font-semibold text-foreground">{tx.aLaVeta}:</strong> {tx.vetaAFavor}
        </p>
        <p className="text-texto-2">
          <strong className="font-semibold text-foreground">{tx.libre}:</strong> {tx.vetaLibre}
        </p>
      </div>
      <button
        type="button"
        onClick={alCerrar}
        className="h-11 rounded-lg px-3 text-[14px] font-medium text-texto-2 transition-colors hover:bg-card"
      >
        {tx.entendido}
      </button>
    </div>
  );
}
