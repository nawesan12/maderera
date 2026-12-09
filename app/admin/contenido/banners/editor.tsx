"use client";

import {
  useActionState,
  useEffect,
  useId,
  useMemo,
  useState,
  useTransition,
  type FormEvent,
  type ReactNode,
} from "react";
import { toast } from "sonner";
import {
  AppWindow,
  CalendarDays,
  ExternalLink,
  ImageIcon,
  LayoutGrid,
  Link2,
  Loader2,
  MapPin,
  Megaphone,
  PanelTop,
  Power,
  Smartphone,
  Trash2,
  Type,
} from "lucide-react";
import { borrarBanner, guardarBanner, type EstadoBanner } from "./actions";
import { Confirmar } from "@/components/admin/confirmar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { ElegirImagen } from "@/components/admin/elegir-imagen";
import { UBICACIONES } from "./ubicaciones";
import { PosicionDelTexto } from "./posicion-texto";
import { VistaPrevia } from "./vista-previa";
import {
  Hoja,
  Interruptor,
  Opciones,
  Seccion,
  sinReiniciar,
} from "@/components/admin/formulario";
import {
  esEnlaceExterno,
  normalizarEnlace,
  posicionDe,
  type PosicionTexto,
} from "@/lib/banner-texto";

const inicial: EstadoBanner = {};

const ICONO_UBICACION = {
  franja: AppWindow,
  portada: PanelTop,
  catalogo: LayoutGrid,
} as const;

/** «Con texto», o la pieza sola con el texto ya adentro de la imagen. */
type Modo = "texto" | "imagen";

const MODOS = [
  { valor: "texto", texto: "Con texto", icono: Type },
  { valor: "imagen", texto: "Solo imagen", icono: ImageIcon },
] as const;

const ENLACE_MALO = "Poné una dirección del sitio (/catalogo…) o una completa (https://…).";

export interface BannerEditable {
  id: string;
  ubicacion: string;
  etiqueta: string;
  titulo: string;
  bajada: string;
  enlace: string | null;
  textoEnlace: string;
  imagenUrl: string | null;
  imagenMovilUrl: string | null;
  posicionTexto: string;
  desde: string;
  hasta: string;
  orden: number;
  activo: boolean;
}

type Errores = Partial<Record<"titulo" | "imagen" | "enlace", string>>;

/**
 * El editor de un banner, con la vista previa al lado (8/12/2026).
 *
 * **Primero se elige qué es**: con texto, o la imagen sola (la pieza que la
 * clienta diseña afuera, con el texto ya adentro). Antes eso se decía dejando
 * el título vacío, y no había forma de adivinarlo. Con «Solo imagen» se van
 * los campos de texto y la imagen pasa a ser obligatoria.
 *
 * **La vista previa es el banner de verdad** —el mismo componente, a su tamaño
 * real y escalado— y cambia con cada letra y con la imagen recién elegida,
 * antes de subirla. Por eso los campos que se ven en ella son controlados.
 */
export function EditorDeBanner({
  banner,
  alCrear,
}: {
  banner: BannerEditable | null;
  /** El alta avisa que salió bien: quien la abrió la vacía y la pliega (M4-010). */
  alCrear?: () => void;
}) {
  const [estado, guardar, guardando] = useActionState(guardarBanner, inicial);

  useEffect(() => {
    if (!banner && estado.ok && alCrear) {
      toast.success(estado.ok);
      alCrear();
    }
  }, [estado, banner, alCrear]);
  // El carrusel de la portada tiene su editor (../carrusel): acá se crean el
  // aviso de bienvenida y el de arriba del catálogo.
  const [ubicacion, setUbicacion] = useState(banner?.ubicacion ?? "franja");
  const [borrando, empezarBorrado] = useTransition();
  const [avisoBorrado, setAvisoBorrado] = useState<string | null>(null);
  const [confirmarBorrado, setConfirmarBorrado] = useState(false);

  // Lo que se ve en la vista previa.
  const [modo, setModo] = useState<Modo>(banner && !banner.titulo && banner.imagenUrl ? "imagen" : "texto");
  const [titulo, setTitulo] = useState(banner?.titulo ?? "");
  const [bajada, setBajada] = useState(banner?.bajada ?? "");
  const [etiqueta, setEtiqueta] = useState(banner?.etiqueta ?? "");
  const [enlace, setEnlace] = useState(banner?.enlace ?? "");
  const [textoEnlace, setTextoEnlace] = useState(banner?.textoEnlace ?? "");
  const [posicion, setPosicion] = useState<PosicionTexto>(posicionDe(banner?.posicionTexto));
  const [imagenElegida, setImagenElegida] = useState<string | null>(null);
  const [movilElegida, setMovilElegida] = useState<string | null>(null);
  const [quitarMovil, setQuitarMovil] = useState(false);
  const [errores, setErrores] = useState<Errores>({});
  const [enlaceTocado, setEnlaceTocado] = useState(false);

  const soloImagen = modo === "imagen";
  const imagen = imagenElegida ?? banner?.imagenUrl ?? null;
  const enlaceNormal = normalizarEnlace(enlace);
  const enlaceMalo = enlaceNormal === null;
  const idPosicion = useId();
  const textoMovible = ubicacion === "portada" && !soloImagen;

  const vista = useMemo(
    () => ({
      id: banner?.id ?? "nuevo",
      etiqueta: soloImagen ? "" : etiqueta.trim(),
      // Sin título el banner se dibujaría como la imagen sola: mientras se
      // escribe, la vista previa muestra dónde va a ir.
      titulo: soloImagen ? "" : titulo.trim() || "Escribí el título",
      bajada: bajada.trim(),
      // Mal escrito, el botón sigue en la vista previa: el error va en el campo.
      enlace: (enlaceNormal ?? enlace.trim()) || null,
      textoEnlace: soloImagen ? "" : textoEnlace.trim(),
      imagenUrl: imagen,
      imagenMovilUrl: quitarMovil ? null : (movilElegida ?? banner?.imagenMovilUrl ?? null),
      posicionTexto: posicion,
      actualizado: new Date(0),
    }),
    [banner, soloImagen, etiqueta, titulo, bajada, enlaceNormal, enlace, textoEnlace, imagen, quitarMovil, movilElegida, posicion],
  );

  // Lo mismo que va a revisar Go, antes de mandar: el error queda al lado
  // del campo y no abajo de todo, y el foco va al primero que falta.
  const enviar = sinReiniciar(guardar);
  function alEnviar(e: FormEvent<HTMLFormElement>) {
    const faltan: Errores = {};
    if (!soloImagen && titulo.trim().length < 2) faltan.titulo = "Poné el título.";
    if (soloImagen && !imagen) faltan.imagen = "Subí la imagen.";
    if (enlaceMalo) faltan.enlace = ENLACE_MALO;
    setErrores(faltan);
    setEnlaceTocado(true);
    const primero = Object.keys(faltan)[0];
    if (primero) {
      e.preventDefault();
      e.currentTarget.querySelector<HTMLElement>(`[data-campo="${primero}"] input`)?.focus();
      return;
    }
    enviar.onSubmit(e);
  }

  return (
    <form onSubmit={alEnviar} noValidate className="space-y-5">
      {banner && <input type="hidden" name="id" value={banner.id} />}

      {/* Formulario y vista previa lado a lado en una pantalla ancha, con la
          vista previa quieta mientras se baja por los campos. Más angosto va
          arriba: es lo primero que se quiere ver. */}
      <div className="grid gap-x-10 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
        <div className="xl:order-2">
          <div className="pt-6 xl:sticky xl:top-[76px] xl:pt-8">
            <VistaPrevia
              banner={vista}
              ubicacion={ubicacion}
              sinImagen={soloImagen && !imagen}
              {...(textoMovible ? { posicion, alCambiarPosicion: setPosicion } : {})}
            />
          </div>
        </div>

        <Hoja plana>
          <Seccion titulo="Dónde va" icono={MapPin} columnas={1}>
            <Opciones
              nombre="ubicacion"
              columnas={ubicacion === "portada" ? 3 : 2}
              valor={ubicacion}
              alCambiar={setUbicacion}
              opciones={UBICACIONES.filter((u) => u.valor !== "portada" || ubicacion === "portada").map((u) => ({
                valor: u.valor,
                texto: u.etiqueta,
                icono: ICONO_UBICACION[u.valor],
              }))}
            />
          </Seccion>

          <Seccion titulo="Qué muestra" icono={Megaphone}>
            <div className="md:col-span-2">
              <Opciones
                nombre="modo"
                columnas={2}
                valor={modo}
                alCambiar={(v) => {
                  setModo(v as Modo);
                  setErrores({});
                }}
                opciones={MODOS}
              />
            </div>

            {soloImagen ? (
              // Lo que dice la imagen, para quien no la ve: el lector de
              // pantalla lo lee como el nombre del banner. Va en la bajada.
              <div className="md:col-span-2">
                <Campo
                  nombre="bajada"
                  etiqueta="Qué dice la imagen"
                  valor={bajada}
                  alCambiar={setBajada}
                  placeholder="15% en placas de yeso hasta el 31/12"
                  largo={200}
                />
              </div>
            ) : (
              <>
                <div className="md:col-span-2">
                  <Campo
                    nombre="titulo"
                    etiqueta="Título"
                    valor={titulo}
                    alCambiar={(v) => {
                      setTitulo(v);
                      if (errores.titulo && v.trim().length >= 2) setErrores((x) => ({ ...x, titulo: undefined }));
                    }}
                    placeholder="Construcción en seco con 15% de descuento"
                    largo={120}
                    error={errores.titulo}
                  />
                </div>
                <div className="md:col-span-2">
                  <Campo
                    nombre="bajada"
                    etiqueta="Bajada"
                    valor={bajada}
                    alCambiar={setBajada}
                    placeholder="Placas de yeso, perfilería y aislantes"
                    largo={200}
                  />
                </div>
                <Campo
                  nombre="etiqueta"
                  etiqueta="Etiqueta"
                  valor={etiqueta}
                  alCambiar={setEtiqueta}
                  placeholder="Promoción"
                  largo={30}
                />
                {textoMovible && (
                  <div className="md:col-span-2">
                    <p id={idPosicion} className="block text-base font-medium">
                      Dónde va el texto
                    </p>
                    <div className="mt-1.5">
                      <PosicionDelTexto valor={posicion} alCambiar={setPosicion} idEtiqueta={idPosicion} />
                    </div>
                  </div>
                )}
              </>
            )}
            {/* Sin la grilla a la vista, la posición igual viaja: pasar a
                «Solo imagen» y volver no la pierde. */}
            {!textoMovible && <input type="hidden" name="posicionTexto" value={posicion} />}
          </Seccion>

          {/* Las medidas son las del carrusel de la portada (12:5 y 4:5): una
              imagen de otra proporción se recorta por los bordes. */}
          <Seccion titulo="Imagen" icono={ImageIcon}>
            <div data-campo="imagen">
              <ElegirImagen
                nombre="imagen"
                etiqueta={soloImagen ? "Computadora · 1920 × 800" : "Computadora · 1920 × 800 (opcional)"}
                actual={banner?.imagenUrl ?? null}
                alElegir={(url) => {
                  setImagenElegida(url);
                  if (url) setErrores((x) => ({ ...x, imagen: undefined }));
                }}
                invalido={!!errores.imagen}
              />
              {errores.imagen && (
                <p role="alert" className="mt-1.5 text-[15px] text-destructive">
                  {errores.imagen}
                </p>
              )}
            </div>
            <div className="space-y-3">
              <ElegirImagen
                nombre="imagenMovil"
                etiqueta="Celular · 1080 × 1350 (opcional)"
                actual={banner?.imagenMovilUrl ?? null}
                alElegir={setMovilElegida}
              />
              {banner?.imagenMovilUrl && (
                <Interruptor
                  nombre="quitarImagenMovil"
                  etiqueta="Sacar la del celular"
                  icono={Smartphone}
                  marcado={quitarMovil}
                  alCambiar={setQuitarMovil}
                />
              )}
            </div>
          </Seccion>

          <Seccion titulo="Enlace" icono={Link2}>
            <div className={soloImagen ? "md:col-span-2" : ""}>
              <Campo
                nombre="enlace"
                etiqueta={soloImagen ? "Al tocar la imagen, lleva a" : "A dónde lleva"}
                valor={enlace}
                alCambiar={(v) => {
                  setEnlace(v);
                  if (errores.enlace && normalizarEnlace(v) !== null) setErrores((x) => ({ ...x, enlace: undefined }));
                }}
                alSalir={() => setEnlaceTocado(true)}
                placeholder="/catalogo?cat=construccion-en-seco"
                largo={300}
                modoTeclado="url"
                error={errores.enlace ?? (enlaceTocado && enlaceMalo ? ENLACE_MALO : undefined)}
                nota={
                  !enlaceMalo && esEnlaceExterno(enlaceNormal) ? (
                    <>
                      <ExternalLink className="h-4 w-4 shrink-0" aria-hidden />
                      Se abre en otra pestaña
                    </>
                  ) : null
                }
              />
            </div>
            {!soloImagen && (
              <Campo
                nombre="textoEnlace"
                etiqueta="Texto del botón"
                valor={textoEnlace}
                alCambiar={setTextoEnlace}
                placeholder="Ver la promo"
                largo={40}
              />
            )}
          </Seccion>

          <Seccion titulo="Cuándo" icono={CalendarDays} columnas={3}>
            <CampoLibre nombre="desde" etiqueta="Desde" tipo="date" valorInicial={banner?.desde ?? ""} />
            <CampoLibre nombre="hasta" etiqueta="Hasta" tipo="date" valorInicial={banner?.hasta ?? ""} />
            <CampoLibre nombre="orden" etiqueta="Orden" tipo="number" valorInicial={String(banner?.orden ?? 0)} />
            <div className="md:col-span-3">
              <Interruptor
                nombre="activo"
                etiqueta="Encendido"
                icono={Power}
                defecto={banner?.activo ?? true}
              />
            </div>
          </Seccion>
        </Hoja>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={guardando}
          className="inline-flex h-10 items-center gap-2 rounded-lg bg-accion px-4 text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
        >
          {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
          {banner ? "Guardar" : "Crear banner"}
        </button>

        {banner && (
          <button
            type="button"
            disabled={borrando}
            onClick={() => setConfirmarBorrado(true)}
            className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium text-destructive transition-colors hover:bg-muted disabled:opacity-60"
          >
            {borrando ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <Trash2 className="h-4 w-4" />
            )}
            Borrar
          </button>
        )}
        {banner && confirmarBorrado && (
          <Confirmar
            abierto
            alCerrar={() => setConfirmarBorrado(false)}
            titulo="Borrar este banner"
            detalle="Sale de la portada. No se puede recuperar."
            confirmar="Borrar el banner"
            peligro
            alConfirmar={() => {
              setConfirmarBorrado(false);
              empezarBorrado(async () => {
                // Fuera de un formulario: si la pestaña quedó de antes de un
                // despliegue, la acción ya no existe y se recarga una vez.
                let r: EstadoBanner;
                try {
                  r = await borrarBanner(banner.id);
                } catch (e) {
                  if (esVersionVieja(e)) {
                    toast.message("Hay una versión nueva del panel. Recargando…");
                    recargarUnaVez();
                    return;
                  }
                  r = { error: "No se pudo borrar. Probá de nuevo." };
                }
                setAvisoBorrado(r.error ?? r.ok ?? null);
              });
            }}
          />
        )}

        <div role="status" className="contents">
          {estado.error && <p className="text-base text-destructive">{estado.error}</p>}
          {estado.ok && banner && <p className="text-base text-muted-foreground">{estado.ok}</p>}
          {avisoBorrado && <p className="text-base text-muted-foreground">{avisoBorrado}</p>}
        </div>
      </div>
    </form>
  );
}

/** Un campo de texto que se ve en la vista previa: controlado. */
function Campo({
  nombre,
  etiqueta,
  valor,
  alCambiar,
  alSalir,
  placeholder,
  modoTeclado,
  largo,
  error,
  nota,
}: {
  nombre: string;
  etiqueta: string;
  valor: string;
  alCambiar: (v: string) => void;
  alSalir?: () => void;
  placeholder?: string;
  /** El teclado del teléfono: con «url» aparecen la barra y el «.com». */
  modoTeclado?: "url";
  /** El tope de Go: más largo no se guarda. */
  largo?: number;
  error?: string;
  /** Una línea chica debajo, cuando no hay error. */
  nota?: ReactNode;
}) {
  const id = useId();
  const abajo = error ?? nota;

  return (
    <div data-campo={nombre}>
      <label htmlFor={id} className="block text-base font-medium">
        {etiqueta}
      </label>
      <input
        id={id}
        name={nombre}
        type="text"
        inputMode={modoTeclado}
        autoCapitalize={modoTeclado ? "none" : undefined}
        autoCorrect={modoTeclado ? "off" : undefined}
        value={valor}
        onChange={(e) => alCambiar(e.target.value)}
        onBlur={alSalir}
        placeholder={placeholder}
        maxLength={largo}
        aria-invalid={error ? true : undefined}
        aria-describedby={abajo ? `${id}-nota` : undefined}
        className={`mt-1 h-10 w-full rounded-lg border bg-background px-3 text-base ${
          error ? "border-destructive" : ""
        }`}
      />
      {abajo && (
        <p
          id={`${id}-nota`}
          className={`mt-1.5 flex items-center gap-1.5 text-[15px] ${error ? "text-destructive" : "text-muted-foreground"}`}
        >
          {abajo}
        </p>
      )}
    </div>
  );
}

/** Un campo que no se ve en la vista previa (fechas, orden): libre. */
function CampoLibre({
  nombre,
  etiqueta,
  valorInicial,
  tipo = "text",
}: {
  nombre: string;
  etiqueta: string;
  valorInicial: string;
  tipo?: string;
}) {
  const id = useId();

  return (
    <div>
      <label htmlFor={id} className="block text-base font-medium">
        {etiqueta}
      </label>
      <input
        id={id}
        name={nombre}
        type={tipo}
        defaultValue={valorInicial}
        min={tipo === "number" ? 0 : undefined}
        max={tipo === "number" ? 99 : undefined}
        className="mt-1 h-10 w-full rounded-lg border bg-background px-3 text-base"
      />
    </div>
  );
}

/**
 * «Crear un aviso», plegado. Al crear, el formulario vuelve vacío y se cierra:
 * quedaba lleno con la imagen, listo para un duplicado (M4-010).
 *
 * `overflow-clip` y no `overflow-hidden`: el segundo vuelve a la tarjeta un
 * contenedor de desplazamiento y la vista previa dejaba de quedarse quieta.
 */
export function CrearAviso({ titulo, children }: { titulo: string; children?: ReactNode }) {
  const [abierto, setAbierto] = useState(false);
  const [vuelta, setVuelta] = useState(0);
  return (
    <details
      open={abierto}
      onToggle={(e) => setAbierto(e.currentTarget.open)}
      className="tarjeta group overflow-clip"
    >
      <summary className="flex cursor-pointer list-none items-center gap-2 px-5 py-4 text-base font-semibold hover:bg-muted/40">
        {children}
        {titulo}
      </summary>
      <div className="px-5 pb-5 sm:px-8">
        <EditorDeBanner
          key={vuelta}
          banner={null}
          alCrear={() => {
            setAbierto(false);
            setVuelta((v) => v + 1);
          }}
        />
      </div>
    </details>
  );
}
