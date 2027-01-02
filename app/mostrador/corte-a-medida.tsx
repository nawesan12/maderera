"use client";

import { pasadasACobrar as pasadasConfirmadas, type PiezaDelDespiece } from "@/lib/mostrador/pasadas-confirmadas";
import { useMemo, useState } from "react";
import { Download, Loader2, Plus, RotateCcw, Scissors, Trash2 } from "lucide-react";
import { contarCanto, SelectorDeCanto } from "@/components/cortes/selector-canto";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { PlanoEditable } from "@/components/cortes/plano-editable";
import { PreguntaMm } from "@/components/cortes/pregunta-mm";
import { medidasSospechosas } from "@/lib/cortes/armador";
import type { PiezaFijada } from "@/lib/cortes/tipos";
import { usePlano } from "@/lib/cortes/en-vivo";
import { fraccionesDelPlano } from "@/lib/cortes/de-quien";
import { descripcionDeLasPasadas } from "@/lib/cortes/renglon-del-corte";
import {
  medidaDePlaca,
  nombreDeLaMitad,
  type Mitad,
} from "@/lib/cortes/placa";
import { metrosDeTapacanto } from "@/lib/cortes/tarifa";
import { formatearMonto } from "@/lib/formato";
import { cuandoSale } from "@/lib/cortes/cola";
import { formatearDecimal } from "@/lib/unidades";
import type { CorteDeMostrador } from "@/lib/mostrador/tipos";
import type { LineaDeVenta } from "@/lib/mostrador/importes";
import { nombreDePresentacion, presentacionDeClave, type Presentacion } from "@/lib/ventas/forma-de-venta";

import { boton } from "@/components/ui/boton";
import { guardarArchivo } from "@/lib/descarga";
import { ARMANDO_EL_ARCHIVO } from "@/components/admin/descarga";
/**
 * Vender un corte desde el mostrador.
 *
 * Antes el corte se cobraba como un renglón escrito a mano —"corte a medida",
 * y un precio que alguien decía de memoria— y el trabajo se cargaba después, o
 * no se cargaba. Eran dos sistemas para la misma venta.
 *
 * Acá se carga el despiece, **se ve cómo entra en la placa**, y de ahí salen
 * solas las tres cosas: cuántas placas, si alguna se vende entera, y cuántas
 * pasadas se cobran. Al aceptar deja los renglones en la venta y el despiece
 * para que el trabajo nazca en la cola del taller cuando la venta se cobre.
 *
 * La regla del precio es la de la calculadora del sitio (8/12/2026, Go:
 * `cortes.ArmarCompra`): por cada placa del plano, la fracción más chica que
 * alcanza entre las que vende el producto (o la entera), todas las pasadas y
 * todo el tapacanto. Go la calcula mientras se tipea y la vuelve a revisar
 * al cobrar: el mostrador no tiene una cuenta propia. Hasta la auditoría del
 * 17/12/2026 cobraba con la regla vieja de la media placa (menos de la
 * mitad, el material de regalo): $ 2.400 por el corte que /corte cobraba
 * $ 32.556,25.
 */
interface PiezaCargada {
  largo: string;
  ancho: string;
  cantidad: string;
  veta: boolean;
  cantoLargo: number;
  cantoAncho: number;
  etiqueta: string;
}

/**
 * Lo cargado en el diálogo, para devolverlo si se lo vuelve a abrir (ver el
 * borrador en `vista.tsx`).
 */
export interface EstadoDelCorte {
  piezas: PiezaCargada[];
  mitad: Mitad;
  canto: string;
  fijadas: PiezaFijada[];
}

/** Si hay algo que valga la pena guardar: una medida, un canto, una pieza movida. */
export function hayAlgoCargado(e: EstadoDelCorte): boolean {
  return (
    e.canto.trim() !== "" ||
    e.fijadas.length > 0 ||
    e.piezas.some((p) => p.largo.trim() !== "" || p.ancho.trim() !== "" || p.etiqueta.trim() !== "")
  );
}

const vacia = (): PiezaCargada => ({
  largo: "",
  ancho: "",
  cantidad: "1",
  veta: false,
  cantoLargo: 0,
  cantoAncho: 0,
  etiqueta: "",
});

export function CorteAMedida({
  placa,
  precioPorPasada,
  precioPorMetroCanto,
  anchoSierra: anchoSierraGeneral,
  cliente,
  inicial,
  focoAlCerrar,
  onCerrar,
  onAgregar,
  corrigiendo = false,
  confirmado = null,
  sucursalId = null,
}: {
  /** La placa elegida del catálogo, con su medida y su precio para este cliente. */
  placa: {
    variantId: string;
    descripcion: string;
    unidad: string;
    precio: number;
    largoMm: number | null;
    anchoMm: number | null;
    /** Para avisar al partir: en una placa de color el dibujo tiene sentido. */
    color?: string | null;
    /** Si se vende partida, y a qué porcentaje de la entera. */
    formaDeVenta?: "entera" | "entera_o_media" | "metro_cuadrado";
    precioMediaPct?: number;
  };
  /** Lo que se lleva el disco por pasada, de /admin/calculadoras. */
  anchoSierra: number;
  precioPorPasada: number;
  precioPorMetroCanto: number;
  /** El nombre del cliente de la venta, para encabezar el PDF del plano. */
  cliente?: string | null;
  /** Lo que quedó cargado la última vez que se cerró esta placa sin agregarla. */
  inicial?: EstadoDelCorte;
  /** A dónde vuelve el cursor al cerrar: al buscador, a cargar lo que sigue. */
  focoAlCerrar?: () => HTMLElement | null;
  /** Se cerró sin agregar, con lo que había cargado (se guarda como borrador). */
  onCerrar: (estado: EstadoDelCorte) => void;
  /** Con lo cargado, para poder reabrirlo y corregirlo tal cual. */
  onAgregar: (lineas: LineaDeVenta[], corte: CorteDeMostrador, estado: EstadoDelCorte) => void;
  /** Si se está corrigiendo un corte que ya está en la venta. */
  corrigiendo?: boolean;
  /** El corte de la cola que se cobra: sus pasadas confirmadas en el taller. */
  confirmado?: { piezas: PiezaDelDespiece[]; pasadas: number } | null;
  /** La sucursal de la venta: el taller donde entra el trabajo. */
  sucursalId?: string | null;
}) {
  const [piezas, setPiezas] = useState<PiezaCargada[]>(() => inicial?.piezas ?? [vacia()]);
  const [canto, setCanto] = useState(inicial?.canto ?? "");
  const [fijadas, setFijadas] = useState<PiezaFijada[]>(() => inicial?.fijadas ?? []);
  /*
   * Si ya se contestó que las medidas están en milímetros. Se pregunta una
   * sola vez por armado: preguntar en cada intento es un cartel más.
   */
  const [mmConfirmado, setMmConfirmado] = useState(false);
  const [preguntaMm, setPreguntaMm] = useState(false);

  /*
   * El trabajo sale de la placa entera: de qué fracción se vende cada placa
   * lo decide Go (la media, el tercio, el cuarto…), como en /corte. La
   * media placa elegida a mano quedó afuera con la regla nueva.
   */
  const mitad: Mitad = null;

  /** Cerrar nunca pierde lo cargado: vuelve como borrador. */
  function cerrar() {
    onCerrar({ piezas, mitad: null, canto, fijadas });
  }

  /*
   * El disco es el de la configuración (/admin/calculadoras). Hasta el comité
   * final se podía cambiar acá, pero el disco lo conoce el taller y no quien
   * vende (hallazgo 44): el plano, el precio y la hoja del taller salen con
   * este número, y el trabajo lo guarda.
   */
  const anchoSierra = anchoSierraGeneral;

  const medida = medidaDePlaca({
    varianteLargo: placa.largoMm,
    varianteAncho: placa.anchoMm,
    mitad,
    sierra: anchoSierra,
  });
  const medidaSupuesta = medida.supuesta;
  const placaLargo = medida.largo;
  const placaAncho = medida.ancho;

  const validas = useMemo(
    () =>
      piezas
        .map((p) => ({
          largoMm: Number(p.largo) || 0,
          anchoMm: Number(p.ancho) || 0,
          cantidad: Number(p.cantidad) || 0,
          respetaVeta: p.veta ? 1 : 0,
          cantoLargo: p.cantoLargo,
          cantoAncho: p.cantoAncho,
          etiqueta: p.etiqueta.trim() || null,
        }))
        .filter((p) => p.largoMm > 0 && p.anchoMm > 0 && p.cantidad > 0),
    [piezas],
  );

  // El plano lo calcula Go mientras se tipea (ver `lib/cortes/en-vivo.ts`).
  // Con la variante y el precio, Go devuelve también qué comprar de cada
  // placa (`compra`), con las fracciones del producto.
  const { plano, compra, cola, calculando } = usePlano({
    piezas: validas,
    placaLargo,
    placaAncho,
    anchoSierra,
    fijadas,
    variantId: placa.variantId,
    // Qué día saldría si se vende ahora: la misma cuenta que la cola. El
    // corte traído de la cola ya tiene su día.
    cola: confirmado ? undefined : { sucursalId: sucursalId ?? undefined },
    presupuesto: {
      precioPorPlaca: placa.precio,
      fraccion: 1,
      tarifa: { material: placa.descripcion, priceListId: null, precioPorPasada, precioPorMetroCanto },
    },
  });

  // Las del taller si es el corte de la cola, tal cual (lo mismo que Go).
  const pasadasACobrar = pasadasConfirmadas(compra?.pasadas ?? 0, validas, confirmado);

  // La misma cuenta que la ficha del corte y la planilla del taller, que ya
  // está probada: no hay dos formas de medir un metro de tapacanto.
  const metrosCanto = useMemo(() => metrosDeTapacanto(validas), [validas]);

  /*
   * Qué se compra: una línea por fracción (la entera, la media, el cuarto en
   * cruz…), con el precio que calculó Go. La presentación hace que el stock
   * descuente su parte de la placa.
   */
  const material = useMemo(() => {
    const porClave = new Map<string, { presentacion: Presentacion; cantidad: number; precio: number }>();
    for (const p of compra?.placas ?? []) {
      const previo = porClave.get(p.fraccion.clave);
      if (previo) previo.cantidad += 1;
      else porClave.set(p.fraccion.clave, { presentacion: presentacionDeClave(p.fraccion.clave), cantidad: 1, precio: p.precio });
    }
    return [...porClave.values()];
  }, [compra]);
  const subtotalPlacas = material.reduce((t, m) => t + m.cantidad * m.precio, 0);
  const queSeCompra = material
    .map((m) => {
      if (m.presentacion) return `${m.cantidad} × ${(nombreDePresentacion(m.presentacion) ?? "").toLowerCase()}`;
      return `${m.cantidad} ${m.cantidad === 1 ? "placa entera" : "placas enteras"}`;
    })
    .join(" · ");
  const subtotalCorte = pasadasACobrar * precioPorPasada;
  const subtotalCanto = Math.round(metrosCanto * precioPorMetroCanto * 100) / 100;
  const total = subtotalPlacas + subtotalCorte + subtotalCanto;

  const sePuede = validas.length > 0 && plano.noEntran.length === 0 && !calculando && compra !== null;

  /**
   * Suma una pieza y deja el cursor en su largo.
   *
   * Un despiece son cinco o seis medidas seguidas: tener que ir al botón con el
   * mouse entre una y otra es el rodeo que hace que el corte se termine
   * anotando en un papel.
   */
  function sumarPieza() {
    setPiezas((previas) => [...previas, vacia()]);
    requestAnimationFrame(() => {
      const campos = document.querySelectorAll<HTMLInputElement>(
        '[data-pieza="largo"]',
      );
      campos[campos.length - 1]?.focus();
    });
  }

  function cambiar(i: number, campo: keyof PiezaCargada, valor: string | boolean | number) {
    // Tocar una medida responde la pregunta de los milímetros mejor que el «Sí».
    if (campo === "largo" || campo === "ancho") setPreguntaMm(false);
    setPiezas((previas) =>
      previas.map((p, j) => (j === i ? { ...p, [campo]: valor } : p)),
    );
  }

  /** `mmOk`: se acaba de contestar que sí, en el mismo toque. */
  function aceptar(mmOk = mmConfirmado) {
    if (!sePuede) return;
    if (!mmOk && medidasSospechosas(piezas)) {
      setPreguntaMm(true);
      return;
    }

    const lineas: LineaDeVenta[] = [];

    /*
     * El material va con su `variantId` y su fracción: es del catálogo y
     * descuenta del estante su parte de la placa (la media, 0,5; el cuarto,
     * 0,25). El corte y el tapacanto van sin variante y no descuentan nada.
     * El precio es el de Go (fraccion.Precio), el mismo que revisa al cobrar.
     */
    for (const m of material) {
      const nombre = nombreDePresentacion(m.presentacion);
      lineas.push({
        presentacion: m.presentacion,
        variantId: placa.variantId,
        descripcion: nombre ? `${placa.descripcion} — ${nombre.toLowerCase()}` : placa.descripcion,
        unidad: placa.unidad,
        cantidad: m.cantidad,
        precioUnitario: m.precio,
        precioLista: m.precio,
      });
    }

    if (pasadasACobrar > 0 && precioPorPasada > 0) {
      /*
       * La línea nombra lo que el cliente pidió —las piezas— y no lo que hace
       * la sierra: «pasadas» es palabra de taller y esta línea la lee el
       * cliente en la pantalla (T4, hallazgo 44). Lo que se cobra sigue
       * siendo por pasada, en la unidad y la cantidad, que es lo que mira Go
       * (`esPasada`: sin variante y en «pasada»). Por eso la venta y el ticket
       * muestran solo su importe (`esLineaDelCorte`): una cantidad de 14 al
       * lado de «6 piezas» se «corregía» a 6.
       */
      const cuantas = validas.reduce((n, p) => n + p.cantidad, 0);
      lineas.push({
        variantId: null,
        // El mismo nombre que el carrito (cortes.DescripcionDeLasPasadas).
        descripcion: descripcionDeLasPasadas(cuantas),
        unidad: "pasada",
        cantidad: pasadasACobrar,
        precioUnitario: precioPorPasada,
        // La tarifa es su precio de lista, como en Go (conTarifaDelCorte):
        // bajarla a mano pinta el total y, pasado lo libre, pide el PIN.
        precioLista: precioPorPasada,
      });
    }

    if (metrosCanto > 0 && precioPorMetroCanto > 0) {
      lineas.push({
        variantId: null,
        descripcion: `Tapacanto pegado${canto.trim() ? ` — ${canto.trim()}` : ""}`,
        unidad: "m",
        cantidad: metrosCanto,
        precioUnitario: precioPorMetroCanto,
        precioLista: precioPorMetroCanto,
      });
    }

    const corte: CorteDeMostrador = {
      variantId: placa.variantId,
      materialDescripcion: placa.descripcion,
      cantoDescripcion: canto.trim() || null,
      placaLargoMm: placa.largoMm,
      placaAnchoMm: placa.anchoMm,
      mitad,
      placas: plano.placas.length,
      pasadas: pasadasACobrar,
      acomodoManual: fijadas.length > 0 ? JSON.stringify(fijadas) : null,
      anchoSierraMm: anchoSierra,
      piezas: validas.map((p) => ({
        largoMm: p.largoMm,
        anchoMm: p.anchoMm,
        cantidad: p.cantidad,
        respetaVeta: p.respetaVeta,
        cantoLargo: p.cantoLargo,
        cantoAncho: p.cantoAncho,
        etiqueta: p.etiqueta,
        aclaracion: null,
      })),
    };
    onAgregar(lineas, corte, { piezas, mitad: null, canto, fijadas });
  }

  /*
   * El plano en PDF, en el momento y sin cobrar (pedido de Nahuel, 18/11):
   * para dárselo al cliente que lo está pensando o mandarlo al taller.
   */
  const [bajando, setBajando] = useState(false);
  const [errorPdf, setErrorPdf] = useState<string | null>(null);
  async function descargarPlano() {
    if (plano.placas.length === 0) return;
    setBajando(true);
    setErrorPdf(null);
    try {
      const r = await fetch("/api/mostrador/plano", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          material: placa.descripcion,
          canto: canto.trim() || null,
          deQueSale: nombreDeLaMitad(mitad),
          metrosCanto,
          cliente: cliente ?? null,
          placaLargo,
          placaAncho,
          anchoSierra,
          piezas: validas,
          fijadas,
          // Qué se vende de cada placa: el PDF dice de quién es lo que sobra.
          fracciones: compra?.placas.map((p) => p.fraccion.clave) ?? null,
        }),
      });
      if (!r.ok) throw new Error();
      guardarArchivo(await r.blob(), "plano-de-corte.pdf");
    } catch {
      setErrorPdf("No se pudo armar el PDF.");
    } finally {
      setBajando(false);
    }
  }

  // Según el ancho de la columna (`@container`), no el de la pantalla.
  const columnas = "@2xl:grid @2xl:grid-cols-[minmax(110px,1fr)_84px_84px_64px_92px_64px_44px] @2xl:items-center @2xl:gap-2";

  return (
    /* Un clic afuera no cierra: es una mesa de trabajo y el mouse pasa cerca
       del borde todo el tiempo. Esc, la X y «Cancelar» cierran sin preguntar,
       porque lo cargado vuelve si se abre de nuevo la misma placa. */
    <Dialog open disablePointerDismissal onOpenChange={(abierto) => !abierto && cerrar()}>
      {/* A pantalla casi completa: es una mesa de trabajo, no un aviso. La
          placa y sus ajustes arriba, la planilla a la izquierda y el plano a
          la derecha, todo a la vista a la vez (antes, en un modal de 1100 px,
          el plano quedaba abajo de las medidas). `sm:max-w-*` porque el
          diálogo base trae `sm:max-w-md` y una clase sin prefijo no lo pisa. */}
      <DialogContent
        finalFocus={focoAlCerrar}
        // El largo de la primera pieza, como pide el `autoFocus` de la
        // planilla: Base UI enfocaba el diálogo entero después del montaje,
        // lo tipeado no iba a ningún lado y Ctrl+Enter lo cerraba vacío
        // (recorrido del mostrador, 31/12).
        initialFocus={() => document.querySelector<HTMLElement>('[data-pieza="largo"][data-fila="0"]') ?? true}
        className="flex h-[92vh] flex-col gap-0 overflow-hidden p-0 sm:max-w-[min(1600px,96vw)]"
        // Ctrl+Enter es «listo» desde cualquier lado del diálogo, como dice
        // el botón: solo andaba con el foco en la planilla, y después de
        // «Descargar plano» o de tocar el dibujo no hacía nada (recorrido
        // del 29/12). La planilla lo atiende antes y no lo deja subir.
        onKeyDown={(e) => {
          if (e.key !== "Enter" || !(e.ctrlKey || e.metaKey)) return;
          e.preventDefault();
          e.stopPropagation();
          if (sePuede && !preguntaMm) aceptar();
        }}
      >
        <DialogHeader className="m-0 border-b border-linea px-6 pb-4 pt-5">
          <div className="flex flex-wrap items-center gap-x-5 gap-y-3 pr-12">
            <DialogTitle className="flex items-center gap-2 text-xl font-bold tracking-tight">
              <Scissors className="h-5 w-5" />
              Corte a medida
            </DialogTitle>
            <span className="text-base">
              {placa.descripcion}
              <span className="tabular ml-2 text-muted-foreground">
                {placaLargo} × {placaAncho} mm{medidaSupuesta && " (supuesta)"}
              </span>
            </span>

          </div>
          {material.some((m) => m.presentacion) && placa.color && (
            <p className="tarjeta-atencion mt-2 px-4 py-2 text-base">
              La placa es <strong>{placa.color}</strong>: fijate cómo corre el dibujo antes de partirla.
            </p>
          )}
        </DialogHeader>

        {/* Abajo de `lg` (la tablet, 800 px) todo el cuerpo scrollea junto:
            con dos zonas de alto propio, la planilla se derramaba sobre el
            plano y el renglón anterior se asomaba entre el tapacanto y los
            títulos. */}
        <div className="grid min-h-0 flex-1 overflow-y-auto overflow-x-hidden lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] lg:overflow-hidden">
          <div
            className="flex flex-col border-linea lg:min-h-0 lg:border-r"
            onKeyDown={(e) => {
              if (e.key !== "Enter") return;
              // Enter sobre un botón (Veta, un lado del canto, Quitar) hace lo
              // del botón: solo desde un campo agrega otra medida.
              if (!e.ctrlKey && !e.metaKey && (e.target as HTMLElement).tagName !== "INPUT") return;
              e.preventDefault();
              // Y no sigue viaje: los atajos de la venta de atrás no tienen
              // nada que hacer mientras se carga un despiece.
              e.stopPropagation();
              // Enter es «otra medida» y Ctrl+Enter es «listo»: se carga el
              // despiece entero sin soltar el teclado.
              if (e.ctrlKey || e.metaKey) {
                if (sePuede) aceptar();
                return;
              }
              /*
               * Enter avanza como en el resto del mostrador: largo → ancho →
               * cantidad, y recién desde la cantidad (o con la pieza ya
               * completa) va otra medida. «600 Enter 400 Enter 4 Enter»
               * dejaba nueve renglones con el largo solo (objeciones del
               * sábado, S-02).
               */
              const campo = e.target as HTMLInputElement;
              const paso = campo.dataset.pieza;
              const fila = Number(campo.dataset.fila);
              const pieza = Number.isInteger(fila) ? piezas[fila] : undefined;
              const ir = (a: string) =>
                document.querySelector<HTMLInputElement>(`[data-pieza="${a}"][data-fila="${fila}"]`)?.select();
              const siguiente = paso === "nombre" ? "largo" : paso === "largo" ? "ancho" : paso === "ancho" ? "cantidad" : null;
              if (pieza && siguiente) {
                ir(siguiente);
                return;
              }
              // Desde la cantidad, con la pieza a medias: al dato que falta.
              if (pieza && !(Number(pieza.largo) > 0)) return void ir("largo");
              if (pieza && !(Number(pieza.ancho) > 0)) return void ir("ancho");
              // El último renglón vacío no se duplica: se vuelve a él.
              const ultima = piezas[piezas.length - 1];
              if (ultima && !ultima.largo && !ultima.ancho) {
                const largos = document.querySelectorAll<HTMLInputElement>('[data-pieza="largo"]');
                largos[largos.length - 1]?.focus();
                return;
              }
              sumarPieza();
            }}
          >
            {/* El tapacanto va arriba y fuera del scroll de las piezas, con el
                encabezado de la planilla pegado debajo: antes el encabezado
                pegajoso quedaba detrás del campo y la pieza que subía se
                montaba (mes simulado, H181). */}
            <div className="relative z-20 bg-background px-6 pb-2 pt-5">
              {/* El rótulo a la vista: era solo el texto de ayuda del
                  campo, y escrito el color («Blanco 0,45 mm») nada decía que
                  ese renglón era el tapacanto (recorrido del 29/12). */}
              <label className="flex items-center gap-3">
                <span className="shrink-0 text-sm font-semibold text-muted-foreground">Tapacanto</span>
                <input
                  value={canto}
                  onChange={(e) => setCanto(e.target.value)}
                  placeholder="blanco 0,45 mm — vacío si no lleva"
                  className="h-11 min-w-0 flex-1 rounded-lg border border-linea bg-background px-3 text-base"
                />
              </label>
            </div>

            {/* Sin relleno arriba: el encabezado pegajoso se pega al borde
                del relleno, y en esa franja se asomaba la pieza que subía. */}
            <div className="@container px-6 pb-5 lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:overflow-x-hidden">
              {/* Encabezado de la planilla: una sola vez, no repetido por fila. */}
              <div className={`sticky top-0 z-10 hidden bg-background py-2 text-sm font-semibold text-muted-foreground shadow-[0_1px_0_var(--linea)] ${columnas}`}>
                <span>Pieza</span>
                <span>Largo mm</span>
                <span>Ancho mm</span>
                <span>Cant.</span>
                <span className="text-center">Canto</span>
                <span className="text-center">Veta</span>
                <span />
              </div>

              <div className="divide-y divide-linea">
                {piezas.map((p, i) => {
                  // La pieza que no entra se marca en su renglón: el aviso
                  // del plano está en la otra columna (objeciones, S-10).
                  const noEntra =
                    Number(p.largo) > 0 &&
                    plano.noEntran.some((x) => x.largoMm === Number(p.largo) && x.anchoMm === Number(p.ancho));
                  return (
                  <div key={i} className={`flex flex-wrap items-center gap-2 py-2 ${columnas}`}>
                    <input
                      value={p.etiqueta}
                      onChange={(e) => cambiar(i, "etiqueta", e.target.value)}
                      aria-label={`Nombre de la pieza ${i + 1}`}
                      data-pieza="nombre"
                      data-fila={i}
                      placeholder="Puerta, estante…"
                      className="h-11 w-full rounded-lg border border-linea bg-background px-2.5 text-base @2xl:w-auto"
                    />
                    {/* En angosto el encabezado de la planilla no se ve: cada
                        número lleva su rótulo, o una vez tipeado no se sabe
                        cuál es el largo y cuál el ancho (H181). */}
                    <label className="w-[calc(33%-6px)] @2xl:contents">
                      <span className="block text-xs font-semibold text-muted-foreground @2xl:hidden">Largo</span>
                      <input
                        autoFocus={i === 0}
                        data-pieza="largo"
                        data-fila={i}
                        inputMode="numeric"
                        value={p.largo}
                        onChange={(e) => cambiar(i, "largo", e.target.value)}
                        aria-label={`Largo de la pieza ${i + 1}, en mm`}
                        aria-invalid={noEntra || undefined}
                        placeholder="Largo"
                        className="tabular h-11 w-full rounded-lg border border-linea bg-background px-2.5 text-base @2xl:w-auto"
                      />
                    </label>
                    <label className="w-[calc(33%-6px)] @2xl:contents">
                      <span className="block text-xs font-semibold text-muted-foreground @2xl:hidden">Ancho</span>
                      <input
                        data-pieza="ancho"
                        data-fila={i}
                        inputMode="numeric"
                        value={p.ancho}
                        onChange={(e) => cambiar(i, "ancho", e.target.value)}
                        aria-label={`Ancho de la pieza ${i + 1}, en mm`}
                        aria-invalid={noEntra || undefined}
                        placeholder="Ancho"
                        className="tabular h-11 w-full rounded-lg border border-linea bg-background px-2.5 text-base @2xl:w-auto"
                      />
                    </label>
                    <label className="w-[calc(33%-6px)] @2xl:contents">
                      <span className="block text-xs font-semibold text-muted-foreground @2xl:hidden">Cant.</span>
                      <input
                        data-pieza="cantidad"
                        data-fila={i}
                        inputMode="numeric"
                        value={p.cantidad}
                        onChange={(e) => cambiar(i, "cantidad", e.target.value)}
                        aria-label={`Cantidad de la pieza ${i + 1}`}
                        className="tabular h-11 w-full rounded-lg border border-linea bg-background px-2.5 text-base @2xl:w-auto"
                      />
                    </label>
                    {/* El canto se toca en el dibujo de la pieza, lado por
                        lado, como en el sitio: dos desplegables «largo: 1»
                        no se leían de un vistazo. */}
                    <div className="flex justify-center">
                      <SelectorDeCanto
                        chico
                        largo={Number(p.largo) || 0}
                        ancho={Number(p.ancho) || 0}
                        lados={{
                          arriba: p.cantoLargo >= 1,
                          abajo: p.cantoLargo >= 2,
                          izquierda: p.cantoAncho >= 1,
                          derecha: p.cantoAncho >= 2,
                        }}
                        alCambiar={(lados) => {
                          const { cantoLargo, cantoAncho } = contarCanto(lados);
                          setPiezas((previas) =>
                            previas.map((x, j) => (j === i ? { ...x, cantoLargo, cantoAncho } : x)),
                          );
                        }}
                      />
                    </div>
                    <div className="flex justify-center">
                      <button
                        type="button"
                        onClick={() => cambiar(i, "veta", !p.veta)}
                        aria-pressed={p.veta}
                        aria-label={`Respeta la veta, pieza ${i + 1}`}
                        className={`h-11 rounded-lg px-3 text-[14.5px] font-medium ${
                          p.veta ? "boton-accion" : "border border-linea text-muted-foreground hover:bg-hundida"
                        }`}
                      >
                        Veta
                      </button>
                    </div>
                    <button
                      type="button"
                      onClick={() =>
                        setPiezas((previas) => (previas.length === 1 ? [vacia()] : previas.filter((_, j) => j !== i)))
                      }
                      aria-label={`Quitar la pieza ${i + 1}`}
                      className="ml-auto flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-destructive/10 hover:text-destructive @2xl:ml-0"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                  );
                })}
              </div>

              <div className="mt-2 flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={sumarPieza}
                  className="inline-flex h-11 items-center gap-1.5 rounded-lg px-3 text-base font-medium text-acento-texto hover:bg-hundida"
                >
                  <Plus className="h-4 w-4" />
                  Agregar medida
                  <kbd className="rounded border border-linea px-1.5 py-0.5 text-xs text-muted-foreground">Enter</kbd>
                </button>
                {/* Volvió lo de la vez anterior: la salida para arrancar limpio. */}
                {inicial && (
                  <button
                    type="button"
                    onClick={() => {
                      setPiezas([vacia()]);
                      setCanto("");
                      setFijadas([]);
                      setMmConfirmado(false);
                      requestAnimationFrame(() =>
                        document.querySelector<HTMLInputElement>('[data-pieza="largo"]')?.focus(),
                      );
                    }}
                    className="inline-flex h-11 items-center gap-1.5 rounded-lg px-3 text-base font-medium text-muted-foreground hover:bg-hundida"
                  >
                    <RotateCcw className="h-4 w-4" />
                    Empezar de nuevo
                  </button>
                )}
              </div>
            </div>
          </div>

          <div className="bg-hundida/40 px-6 py-5 lg:min-h-0 lg:overflow-y-auto">
            {validas.length > 0 ? (
              <PlanoEditable
                plano={plano}
                fijadas={fijadas}
                onFijadas={setFijadas}
                sencillo
                // Con veta, girarla la cortaría contra el dibujo.
                girable={(indice) => !validas[indice]?.respetaVeta}
                // La media placa dice media: el chip decía «Se vende entera»
                // y el renglón «1 media placa» (mes simulado, M3S2-062).
                // Cada placa dice qué se le vende (la fracción de Go): decía
                // «Se cobra el corte» de un cuarto que se cobraba (17/12).
                quien={{
                  media: Boolean(mitad),
                  fracciones: fraccionesDelPlano(compra?.placas.map((p) => p.fraccion.clave), plano.placas.length),
                }}
              />
            ) : (
              <div className="flex h-full min-h-[240px] items-center justify-center rounded-xl border border-dashed">
                <span className="tabular text-base text-muted-foreground">
                  {placaLargo} × {placaAncho} mm
                </span>
              </div>
            )}

            {plano.noEntran.length > 0 && (
              <p className="estado-problema mt-3 rounded-lg bg-[var(--estado-fondo)] px-4 py-3 text-base font-medium">
                {plano.noEntran.length === 1
                  ? "Una pieza no entra en la placa"
                  : `${plano.noEntran.length} piezas no entran en la placa`}
                : {plano.noEntran.map((x) => `${x.largoMm} × ${x.anchoMm}`).join(", ")}.
              </p>
            )}

            {pasadasACobrar > 0 && precioPorPasada === 0 && (
              <p className="estado-espera mt-3 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base">
                Esta placa no tiene tarifa de corte: las pasadas no se cobran (Cortes → Tarifas).
              </p>
            )}
            {/* El canto pegado sin precio salía a $0 sin decir nada (H027). */}
            {metrosCanto > 0 && precioPorMetroCanto === 0 && (
              <p className="estado-espera mt-3 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base">
                Esta placa no tiene tarifa de tapacanto: el canto no se cobra (Cortes → Tarifas).
              </p>
            )}
          </div>
        </div>

        {/* La cuenta y las salidas abajo y fijas: el total se ve mientras se
            tipea, y no hay que bajar para encontrar el botón. */}
        {/* La cuenta arriba y las acciones abajo a la derecha, siempre en el
            mismo lugar: con «Material sin cargo» el pie se partía y «Agregar
            a la venta» caía solo a la izquierda (mes simulado, M2S1-179). */}
        <div className="flex flex-col gap-3 border-t border-linea bg-background px-6 py-4">
          {/* Mientras Go recalcula, la cuenta que se ve es la del despiece
              anterior: se apaga, y lo que es una alerta (sin cargo, se
              cobran) no aparece hasta saberlo. Al abrir se veía un momento
              «$ 4.800 · Material sin cargo» antes de los $ 96.500. */}
          <dl
            aria-busy={calculando || undefined}
            className={`tabular mr-auto flex flex-wrap gap-x-5 gap-y-1 text-base transition-opacity ${calculando ? "opacity-40" : ""}`}
          >
            <div>
              <dt className="inline text-muted-foreground">Placas </dt>
              <dd className="inline font-semibold">{plano.placas.length}</dd>
            </div>
            {/* Qué se compra de cada placa: lo mismo que /corte. */}
            {!calculando && queSeCompra && (
              <div>
                <dt className="inline text-muted-foreground">Se compra </dt>
                <dd className="inline font-semibold">{queSeCompra}</dd>
              </div>
            )}
            {/* Las pasadas a la vista: se cobran una por una y el cliente
                pregunta por qué el corte sale lo que sale. El desglose en
                plata estaba solo en el `title` del total, que con el dedo o
                el teclado no aparece (recorrido del 29/12). */}
            {!calculando && pasadasACobrar > 0 && (
              <div>
                <dt className="inline text-muted-foreground">Pasadas </dt>
                <dd className="inline font-semibold">
                  {pasadasACobrar}
                  {subtotalCorte > 0 && <span className="font-normal text-muted-foreground"> · {formatearMonto(subtotalCorte)}</span>}
                </dd>
              </div>
            )}
            <div>
              <dt className="inline text-muted-foreground">Canto </dt>
              <dd className="inline font-semibold">
                {formatearDecimal(metrosCanto)} m
                {subtotalCanto > 0 && <span className="font-normal text-muted-foreground"> · {formatearMonto(subtotalCanto)}</span>}
              </dd>
            </div>
            {/* Lo primero que pregunta quien encarga un corte. */}
            {!calculando && cola && cuandoSale(cola) && (
              <div title={cola.porque}>
                <dt className="sr-only">Cuándo sale</dt>
                <dd className="inline font-semibold">{cuandoSale(cola)}</dd>
              </div>
            )}
            {validas.length > 0 && plano.noEntran.length === 0 && (
              <div title={[
                subtotalPlacas > 0 ? `Placas: ${formatearMonto(subtotalPlacas)}` : "",
                subtotalCorte > 0 ? `Corte: ${formatearMonto(subtotalCorte)}` : "",
                subtotalCanto > 0 ? `Tapacanto: ${formatearMonto(subtotalCanto)}` : "",
              ].filter(Boolean).join(" · ")}>
                <dt className="inline text-muted-foreground">Total </dt>
                <dd className="inline text-xl font-bold">{formatearMonto(total)}</dd>
              </div>
            )}
          </dl>

          <div className="flex flex-wrap items-center justify-end gap-3">
          {errorPdf && <span className="estado-problema mr-auto text-sm font-medium">{errorPdf}</span>}

          <button
            type="button"
            onClick={descargarPlano}
            disabled={plano.placas.length === 0 || plano.noEntran.length > 0 || calculando || bajando}
            className={boton({ tono: "secundario", tamano: "grande" })}
          >
            {bajando ? <Loader2 className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
            {/* Lo mismo que dicen las descargas del cierre mientras Go arma
                el archivo: el ícono solo no se notaba (recorrido del 29/12). */}
            <span aria-live="polite">{bajando ? ARMANDO_EL_ARCHIVO : "Descargar plano"}</span>
          </button>
          <button
            type="button"
            onClick={cerrar}
            className={boton({ tono: "secundario", tamano: "grande" })}
          >
            Cancelar
          </button>
          {preguntaMm ? (
            <PreguntaMm
              onSi={() => {
                setMmConfirmado(true);
                setPreguntaMm(false);
                // Contestado, sigue: la pregunta estaba en el camino de agregar.
                aceptar(true);
              }}
              onCorregir={() => {
                setPreguntaMm(false);
                requestAnimationFrame(() =>
                  document.querySelector<HTMLInputElement>('[data-pieza="largo"]')?.focus(),
                );
              }}
            />
          ) : (
            <button
              type="button"
              disabled={!sePuede}
              onClick={() => aceptar()}
              className={boton({ tamano: "grande" })}
            >
              {corrigiendo ? "Guardar el corte" : "Agregar a la venta"}
              <kbd className="rounded border border-current px-1.5 py-0.5 text-xs font-medium opacity-70">Ctrl + Enter</kbd>
            </button>
          )}
          </div>
        </div>

      </DialogContent>
    </Dialog>
  );
}
