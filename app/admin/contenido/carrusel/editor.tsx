"use client";

import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { AlertCircle, Check, ExternalLink, ImagePlus, Loader2, RotateCcw, Type, Upload } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { prepararImagen, problemaDeLaFoto } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import {
  borrarDiapositiva,
  duplicarDiapositiva,
  guardarDiapositiva,
  ordenarDiapositivas,
  prenderDiapositiva,
  type Resultado,
} from "./actions";
import { estadoDe, nombreDe, problemasDe, type Diapositiva } from "./diapositiva";
import { Escenario } from "./escenario";
import { Inspector } from "./inspector";
import type { Pantalla } from "./lienzo";
import { Tira } from "./tira";
import { elegirTodo } from "./texto-editable";

/** Cuánto se espera después de la última letra para guardar. */
const PAUSA = 900;
/** Cuánto dura el «Deshacer» después de borrar. */
const PARA_DESHACER = 8000;

interface Archivos {
  imagen?: File;
  movil?: File;
  quitarMovil?: boolean;
}

interface Vistas {
  imagen?: string;
  movil?: string;
}

interface Borrado {
  d: Diapositiva;
  indice: number;
  reloj: ReturnType<typeof setTimeout>;
}

/**
 * Llama a una acción del servidor. Si la pestaña quedó de antes de un
 * despliegue la acción ya no existe: se recarga una vez (lib/version-nueva).
 */
async function llamar(accion: () => Promise<Resultado>): Promise<Resultado> {
  try {
    return await accion();
  } catch (e) {
    if (esVersionVieja(e)) {
      toast.message("Hay una versión nueva del panel. Recargando…");
      recargarUnaVez();
      return { error: "Recargando la versión nueva del panel." };
    }
    return { error: "No hay conexión con el servidor. Probá de nuevo." };
  }
}

/**
 * El editor del carrusel de la portada (9/12/2026, Nahuel: «que lo hagas bien
 * completo, bien entendible, con vista previa editable, cosas arrastrables»).
 *
 * **Se guarda solo.** Cada cambio se manda un momento después de la última
 * letra, y arriba se ve en qué anda: «Guardando…», «Guardado» o «Sin
 * guardar» (cuando falta algo, con el error junto al campo). Sin botón de
 * guardar no hay cambios que se pierdan por no apretarlo; si igual queda algo
 * sin mandar, el navegador avisa antes de salir.
 *
 * **Una diapositiva nueva nace apagada**: como se guarda sola, el texto a
 * medio escribir saldría en la portada. Se prende cuando está lista.
 *
 * **La lista del servidor manda.** Cada acción devuelve las diapositivas como
 * quedaron, y el editor las toma, salvo lo que se está escribiendo en ese
 * momento (que se guarda en la vuelta siguiente).
 */
export function EditorDelCarrusel({
  inicial,
  hoy,
  destinos = [],
}: {
  inicial: Diapositiva[];
  hoy: string;
  /** Las páginas a las que puede llevar, para elegir sin escribir la dirección. */
  destinos?: { texto: string; enlace: string }[];
}) {
  const [lista, setLista] = useState(inicial);
  const [elegida, setElegida] = useState<string | null>(inicial[0]?.id ?? null);
  const [pantalla, setPantalla] = useState<Pantalla>("computadora");
  const [archivos, setArchivos] = useState<Record<string, Archivos>>({});
  const [vistas, setVistas] = useState<Record<string, Vistas>>({});
  /** id → versión del cambio sin guardar. Sin entrada, está guardada. */
  const [sucias, setSucias] = useState<Record<string, number>>({});
  const [guardando, setGuardando] = useState<Record<string, boolean>>({});
  /** La que no se pudo mandar, con la versión que falló: no se reintenta sola hasta que cambie. */
  const [fallas, setFallas] = useState<Record<string, { mensaje: string; v: number }>>({});
  const [creando, setCreando] = useState(false);
  const [duplicando, setDuplicando] = useState(false);
  const [aBorrar, setABorrar] = useState<Diapositiva | null>(null);
  const [deshacer, setDeshacer] = useState<{ id: string; nombre: string } | null>(null);
  // Adónde iba quien tocó un enlace con cambios sin guardar.
  const [salirA, setSalirA] = useState<string | null>(null);
  const router = useRouter();
  const [alguna, setAlguna] = useState(false);
  /** Órdenes, interruptores y borrados en camino: también son «Guardando…». */
  const [enCamino, setEnCamino] = useState(0);
  const idTitulo = useId();

  // En el teléfono se mira primero cómo sale en el teléfono. Después de
  // montar: el servidor no sabe el ancho, y dibujar otra cosa rompería la
  // hidratación.
  useEffect(() => {
    const cuadro = requestAnimationFrame(() => {
      if (window.matchMedia("(max-width: 639px)").matches) setPantalla("celular");
    });
    return () => cancelAnimationFrame(cuadro);
  }, []);

  // Lo último, para lo que corre fuera del dibujo (los relojes y las acciones).
  const ref = useRef({ lista, archivos, sucias, guardando, fallas });
  useEffect(() => {
    ref.current = { lista, archivos, sucias, guardando, fallas };
  });
  const borrados = useRef(new Map<string, Borrado>());
  const version = useRef(0);

  const d = lista.find((x) => x.id === elegida) ?? null;
  const indice = d ? lista.indexOf(d) : -1;

  const tieneImagen = useCallback(
    (x: Diapositiva) => !!(archivos[x.id]?.imagen || x.imagenUrl),
    [archivos],
  );
  const problemasPorId = useMemo(() => {
    const p: Record<string, ReturnType<typeof problemasDe>> = {};
    for (const x of lista) p[x.id] = problemasDe(x, tieneImagen(x));
    return p;
  }, [lista, tieneImagen]);

  /**
   * Toma la lista del servidor. Lo que tiene cambios sin guardar se queda
   * como está (menos las imágenes, que las pone el servidor). Con
   * `ordenDeAca`, el orden es el de la pantalla: un guardado que vuelve
   * mientras se arrastra no tiene que deshacer el arrastre.
   */
  const tomar = useCallback((servidor: Diapositiva[] | undefined, ordenDeAca = false) => {
    if (!servidor) return;
    const { lista: actual, sucias: pendientes } = ref.current;
    const porId = new Map(actual.map((x) => [x.id, x]));
    const nuevas = servidor
      .filter((x) => !borrados.current.has(x.id))
      .map((x) => {
        const local = porId.get(x.id);
        return local && pendientes[x.id] !== undefined
          ? { ...local, imagenUrl: x.imagenUrl, imagenMovilUrl: x.imagenMovilUrl }
          : x;
      });
    if (ordenDeAca) {
      const lugar = new Map(actual.map((x, i) => [x.id, i]));
      nuevas.sort((a, b) => (lugar.get(a.id) ?? 1e6) - (lugar.get(b.id) ?? 1e6));
    }
    setLista(nuevas);
  }, []);

  /** Manda una diapositiva entera, con las imágenes nuevas si hay. */
  const guardar = useCallback(
    async (id: string) => {
      const { lista: actual, archivos: arch, sucias: pendientes } = ref.current;
      const x = actual.find((y) => y.id === id);
      const v = pendientes[id];
      if (!x || v === undefined) return;
      const a = arch[id] ?? {};
      const datos = new FormData();
      datos.set("id", x.id);
      datos.set("modo", x.modo);
      datos.set("posicionTexto", x.posicionTexto);
      datos.set("etiqueta", x.etiqueta);
      datos.set("titulo", x.titulo);
      datos.set("bajada", x.bajada);
      datos.set("enlace", x.enlace);
      datos.set("textoEnlace", x.textoEnlace);
      datos.set("desde", x.desde);
      datos.set("hasta", x.hasta);
      datos.set("orden", String(Math.min(99, Math.max(0, x.orden))));
      if (x.activo) datos.set("activo", "on");
      if (a.imagen) datos.set("imagen", a.imagen);
      if (a.movil) datos.set("imagenMovil", a.movil);
      if (a.quitarMovil) datos.set("quitarImagenMovil", "on");

      setGuardando((g) => ({ ...g, [id]: true }));
      const r = await llamar(() => guardarDiapositiva(datos));
      setGuardando((g) => ({ ...g, [id]: false }));

      if (r.error) {
        setFallas((f) => ({ ...f, [id]: { mensaje: r.error!, v } }));
        return;
      }
      setAlguna(true);
      setFallas((f) => {
        const { [id]: _, ...resto } = f;
        return resto;
      });
      // Lo que se mandó ya está: si eligieron otra mientras subía, queda esa.
      setArchivos((todos) => {
        const actuales = todos[id];
        if (!actuales) return todos;
        const quedan: Archivos = { ...actuales };
        if (quedan.imagen === a.imagen) delete quedan.imagen;
        if (quedan.movil === a.movil) delete quedan.movil;
        if (a.quitarMovil) delete quedan.quitarMovil;
        return { ...todos, [id]: quedan };
      });
      // Si nadie tocó nada mientras tanto, queda guardada.
      if (ref.current.sucias[id] === v) {
        ref.current.sucias = { ...ref.current.sucias };
        delete ref.current.sucias[id];
        setSucias((s) => {
          if (s[id] !== v) return s;
          const { [id]: _, ...resto } = s;
          return resto;
        });
      }
      tomar(r.diapositivas, true);
    },
    [tomar],
  );

  // El guardado solo: un rato después del último cambio, cada diapositiva
  // sucia que está completa y no se está mandando ya.
  useEffect(() => {
    const ids = Object.keys(sucias);
    if (ids.length === 0) return;
    const reloj = setTimeout(() => {
      for (const id of ids) {
        const x = ref.current.lista.find((y) => y.id === id);
        if (!x || ref.current.guardando[id]) continue;
        // Lo que ya falló así como está no se manda de nuevo solo: espera a
        // que cambie algo o a «Reintentar».
        if (ref.current.fallas[id]?.v === ref.current.sucias[id]) continue;
        if (Object.keys(problemasDe(x, !!(ref.current.archivos[id]?.imagen || x.imagenUrl))).length > 0) continue;
        void guardar(id);
      }
    }, PAUSA);
    return () => clearTimeout(reloj);
  }, [sucias, guardando, archivos, fallas, guardar]);

  const ensuciar = useCallback((id: string) => {
    version.current += 1;
    const v = version.current;
    ref.current.sucias = { ...ref.current.sucias, [id]: v };
    setSucias((s) => ({ ...s, [id]: v }));
  }, []);

  const cambiar = useCallback(
    (id: string, parche: Partial<Diapositiva>) => {
      setLista((l) => l.map((x) => (x.id === id ? { ...x, ...parche } : x)));
      ensuciar(id);
    },
    [ensuciar],
  );

  async function elegirImagen(id: string, original: File, cual: Pantalla) {
    const lista2 = await prepararImagen(original);
    const mal = problemaDeLaFoto(lista2);
    if (mal) {
      toast.error(mal);
      return;
    }
    const url = URL.createObjectURL(lista2);
    setVistas((v) => {
      const previa = v[id]?.[cual === "computadora" ? "imagen" : "movil"];
      if (previa) URL.revokeObjectURL(previa);
      return { ...v, [id]: { ...v[id], [cual === "computadora" ? "imagen" : "movil"]: url } };
    });
    setArchivos((a) => ({
      ...a,
      [id]: cual === "computadora" ? { ...a[id], imagen: lista2 } : { ...a[id], movil: lista2, quitarMovil: false },
    }));
    ensuciar(id);
  }

  function quitarMovil(id: string) {
    setVistas((v) => {
      if (v[id]?.movil) URL.revokeObjectURL(v[id].movil!);
      return { ...v, [id]: { ...v[id], movil: undefined } };
    });
    setArchivos((a) => ({ ...a, [id]: { ...a[id], movil: undefined, quitarMovil: true } }));
    ensuciar(id);
  }

  async function ordenar(ids: string[]) {
    const porId = new Map(ref.current.lista.map((x) => [x.id, x]));
    setLista(ids.map((id, i) => ({ ...porId.get(id)!, orden: i })));
    // Go pide la lista entera: también las que se están por borrar.
    const todas = [...ids, ...borrados.current.keys()];
    setEnCamino((n) => n + 1);
    const r = await llamar(() => ordenarDiapositivas(todas));
    setEnCamino((n) => n - 1);
    if (r.error) toast.error(r.error);
    else setAlguna(true);
    tomar(r.diapositivas);
  }

  async function prender(id: string, activo: boolean) {
    setLista((l) => l.map((x) => (x.id === id ? { ...x, activo } : x)));
    // Si se está mandando la diapositiva entera, la vuelta siguiente lleva
    // el interruptor nuevo: si no, la que está en camino lo pisaría.
    if (ref.current.guardando[id] || ref.current.sucias[id] !== undefined) {
      ensuciar(id);
      return;
    }
    setEnCamino((n) => n + 1);
    const r = await llamar(() => prenderDiapositiva(id, activo));
    setEnCamino((n) => n - 1);
    if (r.error) {
      toast.error(r.error);
      setLista((l) => l.map((x) => (x.id === id ? { ...x, activo: !activo } : x)));
      return;
    }
    setAlguna(true);
    tomar(r.diapositivas, true);
  }

  async function crear(conImagen?: File) {
    setCreando(true);
    const datos = new FormData();
    const ultimo = Math.max(-1, ...ref.current.lista.map((x) => x.orden));
    datos.set("orden", String(Math.min(99, ultimo + 1)));
    datos.set("posicionTexto", "izquierda-medio");
    if (conImagen) {
      datos.set("modo", "imagen");
      const lista = await prepararImagen(conImagen);
      const mal = problemaDeLaFoto(lista);
      if (mal) {
        setCreando(false);
        toast.error(mal);
        return;
      }
      datos.set("imagen", lista);
    } else {
      datos.set("modo", "texto");
      datos.set("titulo", "Nueva diapositiva");
    }
    const r = await llamar(() => guardarDiapositiva(datos));
    setCreando(false);
    if (r.error || !r.id) {
      toast.error(r.error ?? "No se pudo crear. Probá de nuevo en un momento.");
      return;
    }
    setAlguna(true);
    tomar(r.diapositivas, false);
    setElegida(r.id);
    // Con texto, el título queda elegido sobre la foto: se escribe encima.
    if (!conImagen) setTimeout(() => elegirTodo(document.getElementById(idTitulo)), 60);
  }

  async function duplicar(id: string) {
    setDuplicando(true);
    // Primero lo que está sin guardar: la copia tiene que salir igual.
    if (ref.current.sucias[id] !== undefined && !ref.current.guardando[id]) await guardar(id);
    const r = await llamar(() => duplicarDiapositiva(id));
    setDuplicando(false);
    if (r.error || !r.id) {
      toast.error(r.error ?? "No se pudo duplicar. Probá de nuevo en un momento.");
      return;
    }
    tomar(r.diapositivas, false);
    setElegida(r.id);
    toast.success("Copia lista, apagada: cambiale lo que haga falta y prendela.");
  }

  /** Se borra de verdad cuando pasa el rato de «Deshacer». */
  const confirmarBorrado = useCallback(
    async (id: string) => {
      const b = borrados.current.get(id);
      if (!b) return;
      clearTimeout(b.reloj);
      borrados.current.delete(id);
      setDeshacer((x) => (x?.id === id ? null : x));
      setEnCamino((n) => n + 1);
      const r = await llamar(() => borrarDiapositiva(id));
      setEnCamino((n) => n - 1);
      if (r.error) {
        toast.error(r.error);
        return;
      }
      setAlguna(true);
      tomar(r.diapositivas, true);
    },
    [tomar],
  );

  function borrar(x: Diapositiva) {
    const i = ref.current.lista.findIndex((y) => y.id === x.id);
    // Otra que esperaba su «Deshacer» se borra ya: hay uno solo a la vista.
    for (const id of borrados.current.keys()) void confirmarBorrado(id);
    const reloj = setTimeout(() => void confirmarBorrado(x.id), PARA_DESHACER);
    borrados.current.set(x.id, { d: x, indice: i, reloj });
    const resto = ref.current.lista.filter((y) => y.id !== x.id);
    setLista(resto);
    setSucias((s) => {
      const { [x.id]: _, ...r } = s;
      return r;
    });
    setElegida(resto[Math.min(i, resto.length - 1)]?.id ?? null);
    setDeshacer({ id: x.id, nombre: nombreDe(x, i) });
  }

  function volverAtras() {
    if (!deshacer) return;
    const b = borrados.current.get(deshacer.id);
    if (!b) return;
    clearTimeout(b.reloj);
    borrados.current.delete(deshacer.id);
    setLista((l) => {
      const copia = [...l];
      copia.splice(Math.min(b.indice, copia.length), 0, b.d);
      return copia;
    });
    setElegida(b.d.id);
    setDeshacer(null);
  }

  // Al irse de la pantalla, lo que esperaba su «Deshacer» se borra igual.
  useEffect(() => {
    const pendientes = borrados.current;
    return () => {
      for (const [id, b] of pendientes) {
        clearTimeout(b.reloj);
        void borrarDiapositiva(id).catch(() => undefined);
      }
    };
  }, []);

  // Las vistas locales (blob:) se sueltan al irse.
  const vistasRef = useRef(vistas);
  useEffect(() => {
    vistasRef.current = vistas;
  });
  useEffect(
    () => () => {
      for (const v of Object.values(vistasRef.current)) {
        if (v.imagen) URL.revokeObjectURL(v.imagen);
        if (v.movil) URL.revokeObjectURL(v.movil);
      }
    },
    [],
  );

  const sinGuardar = Object.keys(sucias).length > 0;
  const enCurso = Object.values(guardando).some(Boolean) || enCamino > 0;
  const hayPendiente = sinGuardar || enCurso || deshacer !== null;

  // Avisar antes de salir con algo sin guardar: cerrar la pestaña, recargar
  // o tocar un enlace del panel.
  useEffect(() => {
    if (!hayPendiente) return;
    const alSalir = (e: BeforeUnloadEvent) => {
      e.preventDefault();
    };
    const alTocar = (e: MouseEvent) => {
      const a = (e.target as HTMLElement | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!a || a.target === "_blank" || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey) return;
      // Con el diálogo de todo el panel, no con el `confirm` del navegador.
      e.preventDefault();
      e.stopPropagation();
      const u = new URL(a.href, window.location.href);
      setSalirA(u.origin === window.location.origin ? u.pathname + u.search + u.hash : u.href);
    };
    window.addEventListener("beforeunload", alSalir);
    document.addEventListener("click", alTocar, true);
    return () => {
      window.removeEventListener("beforeunload", alSalir);
      document.removeEventListener("click", alTocar, true);
    };
  }, [hayPendiente]);

  // El estado del guardado, para el indicador de arriba.
  const conProblemas = Object.keys(sucias).filter((id) => Object.keys(problemasPorId[id] ?? {}).length > 0);
  const conFalla = Object.keys(fallas).filter((id) => sucias[id] !== undefined);
  const alAire = lista.filter((x) => estadoDe(x, hoy) === "al_aire").length;
  const vencidas = lista.filter((x) => estadoDe(x, hoy) === "vencida").length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-x-4 gap-y-3">
        <div className="min-w-0">
          <h1>Carrusel de la portada</h1>
          <p className="tabular mt-0.5 text-base text-muted-foreground">
            {lista.length === 0
              ? "Sin diapositivas"
              : `${lista.length} ${lista.length === 1 ? "diapositiva" : "diapositivas"} · ${
                  alAire === 0 ? "ninguna al aire" : `${alAire} al aire`
                }`}
            {vencidas > 0 && (
              <span className="font-semibold text-destructive">
                {" · "}
                {vencidas === 1 ? "1 vencida" : `${vencidas} vencidas`}
              </span>
            )}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Indicador
            estado={
              conFalla.length > 0
                ? "falla"
                : conProblemas.length > 0
                  ? "incompleta"
                  : enCurso || sinGuardar
                    ? "guardando"
                    : alguna
                      ? "guardado"
                      : "nada"
            }
            detalle={
              conFalla.length > 0
                ? fallas[conFalla[0]].mensaje
                : conProblemas.length > 0
                  ? (() => {
                      const x = lista.find((y) => y.id === conProblemas[0]);
                      const p = Object.values(problemasPorId[conProblemas[0]] ?? {})[0];
                      return x ? `${p} (la ${lista.indexOf(x) + 1})` : p;
                    })()
                  : undefined
            }
            alReintentar={() => conFalla.forEach((id) => void guardar(id))}
            alIr={() => conProblemas[0] && setElegida(conProblemas[0])}
          />
          <a
            href="/"
            target="_blank"
            rel="noopener"
            className="inline-flex h-10 items-center gap-2 rounded-lg border border-linea px-3.5 text-[15px] font-medium transition-colors hover:bg-hundida"
          >
            Ver la portada
            <ExternalLink className="h-4 w-4" aria-hidden />
          </a>
        </div>
      </div>

      {deshacer && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-[#2c2621] px-4 py-3 text-white shadow-lg dark:bg-card dark:text-foreground"
        >
          <p className="min-w-0 text-[15px]">
            Borraste <span className="font-semibold">«{deshacer.nombre}»</span>.
          </p>
          <button
            type="button"
            onClick={volverAtras}
            className="inline-flex h-10 items-center gap-2 rounded-lg bg-white/15 px-3.5 text-[15px] font-semibold transition-colors hover:bg-white/25 focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-white dark:bg-hundida dark:hover:bg-muted"
          >
            <RotateCcw className="h-4 w-4" aria-hidden />
            Deshacer
          </button>
        </div>
      )}

      {lista.length === 0 ? (
        <Vacio alTexto={() => void crear()} alImagen={(f) => void crear(f)} creando={creando} />
      ) : (
        <>
          <Tira
            diapositivas={lista}
            elegida={elegida}
            alElegir={setElegida}
            alOrdenar={(ids) => void ordenar(ids)}
            vistas={vistas}
            hoy={hoy}
            alAgregarTexto={() => void crear()}
            alAgregarImagen={(f) => void crear(f)}
            creando={creando}
          />

          {d && (
            <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_360px] 2xl:grid-cols-[minmax(0,1fr)_400px]">
              <div className="min-w-0 xl:sticky xl:top-[76px]">
                <Escenario
                  diapositivas={lista}
                  indice={indice}
                  alElegir={(i) => setElegida(lista[i]?.id ?? null)}
                  d={d}
                  imagen={vistas[d.id]?.imagen ?? d.imagenUrl}
                  imagenMovil={archivos[d.id]?.quitarMovil ? null : (vistas[d.id]?.movil ?? d.imagenMovilUrl)}
                  estado={estadoDe(d, hoy)}
                  pantalla={pantalla}
                  alCambiarPantalla={setPantalla}
                  alCambiar={(p) => cambiar(d.id, p)}
                  alSoltarImagen={(f, cual) => void elegirImagen(d.id, f, cual)}
                  problemas={problemasPorId[d.id] ?? {}}
                  idTitulo={idTitulo}
                />
              </div>
              <Inspector
                key={d.id}
                d={d}
                numero={indice + 1}
                total={lista.length}
                estado={estadoDe(d, hoy)}
                hoy={hoy}
                problemas={problemasPorId[d.id] ?? {}}
                imagen={vistas[d.id]?.imagen ?? d.imagenUrl}
                imagenMovil={archivos[d.id]?.quitarMovil ? null : (vistas[d.id]?.movil ?? d.imagenMovilUrl)}
                alCambiar={(p) => cambiar(d.id, p)}
                alPrender={(v) => void prender(d.id, v)}
                alDuplicar={() => void duplicar(d.id)}
                alBorrar={() => setABorrar(d)}
                alElegirImagen={(f, cual) => void elegirImagen(d.id, f, cual)}
                alQuitarMovil={() => quitarMovil(d.id)}
                duplicando={duplicando}
                destinos={destinos}
              />
            </div>
          )}
        </>
      )}

      <Confirmar
        abierto={salirA !== null}
        alCerrar={() => setSalirA(null)}
        titulo="¿Salir sin guardar?"
        detalle="Hay cambios que todavía no se guardaron."
        confirmar="Salir"
        peligro
        alConfirmar={() => {
          const destino = salirA;
          setSalirA(null);
          if (!destino) return;
          if (destino.startsWith("/")) router.push(destino);
          else window.location.assign(destino);
        }}
      />

      {aBorrar && (
        <Confirmar
          abierto
          alCerrar={() => setABorrar(null)}
          titulo={`¿Borrar «${nombreDe(aBorrar, Math.max(0, lista.findIndex((y) => y.id === aBorrar.id)))}»?`}
          detalle="Sale del carrusel. Vas a tener unos segundos para deshacerlo."
          confirmar="Borrar la diapositiva"
          peligro
          alConfirmar={() => {
            borrar(aBorrar);
            setABorrar(null);
          }}
        />
      )}
    </div>
  );
}

type EstadoDelGuardado = "nada" | "guardando" | "guardado" | "incompleta" | "falla";

/** Arriba a la derecha: en qué anda el guardado. */
function Indicador({
  estado,
  detalle,
  alReintentar,
  alIr,
}: {
  estado: EstadoDelGuardado;
  detalle?: string;
  alReintentar: () => void;
  alIr: () => void;
}) {
  return (
    <div role="status" aria-live="polite" className="flex min-h-10 items-center gap-2 text-[15px]">
      {estado === "guardando" && (
        <span className="inline-flex items-center gap-2 text-muted-foreground">
          <Loader2 className="h-4 w-4 animate-spin" aria-hidden />
          Guardando…
        </span>
      )}
      {estado === "guardado" && (
        <span className="inline-flex items-center gap-2 font-medium text-[var(--estado-tinta)] estado-ok">
          <Check className="h-4 w-4" aria-hidden />
          Guardado
        </span>
      )}
      {estado === "incompleta" && (
        <button
          type="button"
          onClick={alIr}
          className="inline-flex max-w-[22rem] items-center gap-2 rounded-lg px-2 py-1.5 text-left font-medium text-[var(--estado-tinta)] estado-espera hover:bg-hundida"
        >
          <AlertCircle className="h-4 w-4 shrink-0" aria-hidden />
          <span className="min-w-0">
            Sin guardar<span className="font-normal text-muted-foreground"> · {detalle}</span>
          </span>
        </button>
      )}
      {estado === "falla" && (
        <span className="inline-flex flex-wrap items-center gap-2 text-destructive">
          <AlertCircle className="h-4 w-4 shrink-0" aria-hidden />
          <span className="min-w-0">No se guardó{detalle ? `: ${detalle}` : ""}</span>
          <button
            type="button"
            onClick={alReintentar}
            className="h-9 rounded-lg border border-linea px-3 font-medium text-foreground hover:bg-hundida"
          >
            Reintentar
          </button>
        </span>
      )}
    </div>
  );
}

/** Sin diapositivas: lo primero es sumar una. */
function Vacio({
  alTexto,
  alImagen,
  creando,
}: {
  alTexto: () => void;
  alImagen: (f: File) => void;
  creando: boolean;
}) {
  const [encima, setEncima] = useState(false);
  return (
    <div
      onDragOver={(e) => {
        if (Array.from(e.dataTransfer.types).includes("Files")) {
          e.preventDefault();
          setEncima(true);
        }
      }}
      onDragLeave={() => setEncima(false)}
      onDrop={(e) => {
        e.preventDefault();
        setEncima(false);
        const f = Array.from(e.dataTransfer.files).find((x) => x.type.startsWith("image/") || /\.(heic|heif)$/i.test(x.name));
        if (f) alImagen(f);
      }}
      className={`flex flex-col items-center gap-5 rounded-2xl border-2 border-dashed px-5 py-14 text-center transition-colors ${
        encima ? "border-accion bg-accion/10" : "border-linea bg-hundida/50"
      }`}
    >
      <span className="ficha-icono flex h-16 w-16 items-center justify-center rounded-2xl">
        <ImagePlus className="h-8 w-8" aria-hidden />
      </span>
      <div className="space-y-1">
        <h2 className="text-[22px] font-bold tracking-tight">El carrusel está vacío</h2>
        <p className="text-base text-muted-foreground">Mientras tanto, la portada muestra la foto del galpón.</p>
      </div>
      {creando ? (
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" aria-label="Creando la diapositiva" />
      ) : (
        <div className="flex flex-wrap justify-center gap-3">
          <label className="boton-accion inline-flex h-12 cursor-pointer items-center gap-2 rounded-lg px-5 text-base font-semibold focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-accion">
            <Upload className="h-5 w-5" aria-hidden />
            Subir una imagen
            <input
              type="file"
              accept="image/jpeg,image/png,image/webp,image/avif,image/heic,image/heif"
              className="sr-only"
              onChange={(e) => {
                const f = e.currentTarget.files?.[0];
                e.currentTarget.value = "";
                if (f) alImagen(f);
              }}
            />
          </label>
          <button
            type="button"
            onClick={alTexto}
            className="inline-flex h-12 items-center gap-2 rounded-lg border border-linea bg-card px-5 text-base font-semibold transition-colors hover:bg-hundida"
          >
            <Type className="h-5 w-5" aria-hidden />
            Empezar con texto
          </button>
        </div>
      )}
    </div>
  );
}
