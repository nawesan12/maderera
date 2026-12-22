"use client";

import { useId, useState } from "react";
import { useActionState } from "react";
import {
  ChevronDown,
  ChevronUp,
  Columns3,
  Eye,
  FileCog,
  FileSpreadsheet,
  Loader2,
  Plus,
  Star,
  Trash2,
  X,
} from "lucide-react";
import {
  borrarPerfil,
  guardarPerfil,
  type EstadoPerfil,
} from "../perfiles-actions";
import {
  COLUMNAS,
  COLUMNAS_GENERICAS,
  type ClaveColumna,
  type ColumnaConfigurada,
} from "@/lib/cortes/tipos";
import { useDeGo } from "@/lib/cortes/en-vivo";
import type { PerfilGuardado as CuttingExportProfile } from "@/lib/dal/admin/cortes-exportacion";
import {
  Hoja,
  Interruptor,
  Opciones,
  Seccion,
  sinReiniciar,
} from "@/components/admin/formulario";

const inicial: EstadoPerfil = {};

/**
 * Un corte de mentira para la vista previa, escrito como sale uno real (el
 * material con el nombre del catálogo). El archivo de un corte de verdad con
 * este formato se baja desde la ficha, en «Más archivos» (M3S3-018).
 */
const EJEMPLO = {
  numero: "CRT-1042",
  cliente: "Carpintería Pérez",
  material: "Melamina Blanca — 2600 × 1830 mm — 18mm",
  piezas: [
    {
      largoMm: 1229,
      anchoMm: 600,
      cantidad: 4,
      respetaVeta: 1,
      cantoLargo: 1,
      cantoAncho: 0,
      etiqueta: "Lateral",
    },
    {
      largoMm: 800,
      anchoMm: 350,
      cantidad: 2,
      respetaVeta: 0,
      cantoLargo: 0,
      cantoAncho: 1,
      etiqueta: "Estante",
    },
  ],
};

export function EditorDeFormato({
  perfiles,
}: {
  perfiles: CuttingExportProfile[];
}) {
  const [editando, setEditando] = useState<string | null>(null);

  return (
    <div className="space-y-4">
      {perfiles.length > 0 && (
        <ul className="divide-y rounded-lg border">
          {perfiles.map((p) => (
            <li
              key={p.id}
              className="flex flex-wrap items-center gap-3 px-4 py-3"
            >
              <div className="min-w-[12rem] flex-1">
                <p className="text-base font-medium">
                  {p.nombre}{" "}
                  {p.porDefecto && (
                    <span className="ml-2 rounded-full bg-brand-orange/12 px-2 py-0.5 text-sm font-medium text-brand-orange-dark">
                      por defecto
                    </span>
                  )}
                </p>
                <p className="text-sm text-muted-foreground">
                  {p.programa
                    ? `Probado con ${p.programa} · `
                    : "Sin probar contra la máquina · "}
                  {p.unidad} · separador{" "}
                  {p.separador === "tab" ? "tabulación" : p.separador}
                </p>
              </div>

              <button
                type="button"
                onClick={() => setEditando(editando === p.id ? null : p.id)}
                className="h-9 rounded-lg border px-3 text-base font-medium transition-colors hover:bg-muted"
              >
                {editando === p.id ? "Cerrar" : "Editar"}
              </button>

              <BotonBorrar id={p.id} nombre={p.nombre} />
            </li>
          ))}
        </ul>
      )}

      {perfiles.map(
        (p) => editando === p.id && <Formulario key={p.id} perfil={p} />,
      )}

      {editando !== "nuevo" ? (
        <button
          type="button"
          onClick={() => setEditando("nuevo")}
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
        >
          <Plus className="h-4 w-4" />
          {perfiles.length === 0
            ? "Armar el formato del archivo"
            : "Agregar otro formato"}
        </button>
      ) : (
        <Formulario />
      )}
    </div>
  );
}

function BotonBorrar({ id, nombre }: { id: string; nombre: string }) {
  const [, borrar] = useActionState(borrarPerfil, inicial);

  return (
    <form action={borrar}>
      <input type="hidden" name="id" value={id} />
      <button
        type="submit"
        aria-label={`Borrar ${nombre}`}
        className="rounded-lg p-2 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
      >
        <Trash2 className="h-4 w-4" />
      </button>
    </form>
  );
}

function Formulario({ perfil }: { perfil?: CuttingExportProfile }) {
  const [estado, guardar, guardando] = useActionState(guardarPerfil, inicial);

  const [columnas, setColumnas] = useState<ColumnaConfigurada[]>(() => {
    if (!perfil) return COLUMNAS_GENERICAS;
    try {
      const crudo = JSON.parse(perfil.columnas) as ColumnaConfigurada[];
      return Array.isArray(crudo) && crudo.length > 0
        ? crudo
        : COLUMNAS_GENERICAS;
    } catch {
      return COLUMNAS_GENERICAS;
    }
  });

  const [separador, setSeparador] = useState(perfil?.separador ?? ";");
  const [unidad, setUnidad] = useState(perfil?.unidad ?? "mm");
  const [decimal, setDecimal] = useState(perfil?.decimal ?? ",");
  const [conEncabezado, setConEncabezado] = useState(
    perfil?.conEncabezado ?? true,
  );
  const [valorSi, setValorSi] = useState(perfil?.valorSi ?? "Sí");
  const [valorNo, setValorNo] = useState(perfil?.valorNo ?? "No");

  // La vista previa la arma Go con el mismo motor que el archivo de verdad
  // (backend/internal/cortes/formatos.go): si se ve bien acá, sale así. Una
  // previsualización aproximada no serviría para esto, que es justamente
  // acertarle a un formato ajeno.
  const { datos: vista } = useDeGo<{ archivo: string }>(
    "/api/v1/admin/cortes/perfiles/vista-previa",
    {
      perfil: {
        nombre: "previa",
        separador: separador === "tab" ? "\t" : separador,
        conEncabezado,
        unidad,
        decimal,
        siNo: [valorSi, valorNo],
        finDeLinea: "\n",
        columnas,
      },
      corte: EJEMPLO,
    },
  );
  const previa = vista?.archivo ?? "";

  const sinUsar = (Object.keys(COLUMNAS) as ClaveColumna[]).filter(
    (c) => !columnas.some((x) => x.clave === c),
  );

  function mover(indice: number, hacia: -1 | 1) {
    const destino = indice + hacia;
    if (destino < 0 || destino >= columnas.length) return;
    const copia = [...columnas];
    [copia[indice], copia[destino]] = [copia[destino], copia[indice]];
    setColumnas(copia);
  }

  return (
    <form {...sinReiniciar(guardar)} className="space-y-4">
      {perfil && <input type="hidden" name="id" value={perfil.id} />}
      <input type="hidden" name="columnas" value={JSON.stringify(columnas)} />

      <Hoja>
        <Seccion titulo="Formato" icono={FileCog}>
          <Campo
            nombre="nombre"
            etiqueta="Nombre"
            valorInicial={perfil?.nombre ?? ""}
            placeholder="Seccionadora del aserradero"
            requerido
          />
          <Campo
            nombre="programa"
            etiqueta="Programa que usa la máquina"
            valorInicial={perfil?.programa ?? ""}
            placeholder="Cut Rite, Ardis, Corte Certo…"
          />
          <div className="md:col-span-2">
            <Interruptor
              nombre="porDefecto"
              etiqueta="Usar este al apretar «Para la máquina»"
              icono={Star}
              defecto={perfil?.porDefecto ?? false}
            />
          </div>
        </Seccion>

        <Seccion titulo="Archivo" icono={FileSpreadsheet}>
          <Selector
            nombre="separador"
            etiqueta="Cómo separa las columnas"
            valor={separador}
            alCambiar={setSeparador}
            opciones={[
              [";", "Punto y coma ( ; )"],
              [",", "Coma ( , )"],
              ["tab", "Tabulación"],
              ["|", "Barra ( | )"],
            ]}
          />
          <Selector
            nombre="unidad"
            etiqueta="Unidad"
            valor={unidad}
            alCambiar={setUnidad}
            opciones={[
              ["mm", "Milímetros"],
              ["cm", "Centímetros"],
              ["m", "Metros"],
            ]}
          />
          <Selector
            nombre="decimal"
            etiqueta="Coma o punto en los decimales"
            valor={decimal}
            alCambiar={setDecimal}
            opciones={[
              [",", "Coma"],
              [".", "Punto"],
            ]}
          />
          <Selector
            nombre="finDeLinea"
            etiqueta="Cómo termina cada renglón"
            valor={perfil?.finDeLinea ?? "crlf"}
            opciones={[
              ["crlf", "Como Windows (lo más común)"],
              ["lf", "Como Linux o Mac"],
            ]}
          />
          <Campo
            nombre="valorSi"
            etiqueta="Cómo se escribe «sí»"
            valorInicial={valorSi}
            alCambiar={setValorSi}
          />
          <Campo
            nombre="valorNo"
            etiqueta="Cómo se escribe «no»"
            valorInicial={valorNo}
            alCambiar={setValorNo}
          />
        </Seccion>

        <Seccion titulo="Columnas, en orden" icono={Columns3} columnas={1}>
          <div>
            <ul className="space-y-2">
              {columnas.map((c, i) => (
                <li key={c.clave} className="flex flex-wrap items-center gap-2">
                  <span className="w-36 shrink-0 text-base">
                    {COLUMNAS[c.clave]}
                  </span>
                  <input
                    value={c.encabezado}
                    onChange={(e) => {
                      const copia = [...columnas];
                      copia[i] = { ...c, encabezado: e.target.value };
                      setColumnas(copia);
                    }}
                    aria-label={`Encabezado de ${COLUMNAS[c.clave]}`}
                    className="h-9 min-w-[8rem] flex-1 rounded-lg border bg-background px-3 text-base"
                  />
                  <button
                    type="button"
                    onClick={() => mover(i, -1)}
                    disabled={i === 0}
                    aria-label="Subir"
                    className="rounded-lg p-2 text-muted-foreground transition-colors hover:bg-muted disabled:opacity-30"
                  >
                    <ChevronUp className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    onClick={() => mover(i, 1)}
                    disabled={i === columnas.length - 1}
                    aria-label="Bajar"
                    className="rounded-lg p-2 text-muted-foreground transition-colors hover:bg-muted disabled:opacity-30"
                  >
                    <ChevronDown className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      setColumnas(columnas.filter((x) => x.clave !== c.clave))
                    }
                    aria-label={`Quitar ${COLUMNAS[c.clave]}`}
                    className="rounded-lg p-2 text-muted-foreground transition-colors hover:bg-muted"
                  >
                    <X className="h-4 w-4" />
                  </button>
                </li>
              ))}
            </ul>

            {sinUsar.length > 0 && (
              <div className="mt-3 flex flex-wrap gap-2">
                {sinUsar.map((clave) => (
                  <button
                    key={clave}
                    type="button"
                    onClick={() =>
                      setColumnas([
                        ...columnas,
                        { clave, encabezado: COLUMNAS[clave] },
                      ])
                    }
                    className="inline-flex h-11 items-center gap-1.5 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {COLUMNAS[clave]}
                  </button>
                ))}
              </div>
            )}
          </div>
          {/* Controlada (la vista previa depende de ella): queda como casilla
              y no como interruptor. */}
          <label className="flex items-center gap-2.5 text-base">
            <input
              type="checkbox"
              name="conEncabezado"
              checked={conEncabezado}
              onChange={(e) => setConEncabezado(e.target.checked)}
              className="h-4 w-4 accent-brand-orange"
            />
            Poner la fila de encabezados
          </label>
        </Seccion>

        <Seccion titulo="Así va a salir" icono={Eye} columnas={1}>
          <pre className="overflow-x-auto rounded-lg bg-muted p-3 text-sm leading-relaxed">
            {previa}
          </pre>
        </Seccion>
      </Hoja>

      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={guardando}
          className="inline-flex h-10 items-center gap-2 rounded-lg bg-accion px-4 text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
        >
          {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
          Guardar
        </button>
        {estado.error && (
          <p role="alert" className="text-base text-destructive">{estado.error}</p>
        )}
        {estado.ok && (
          <p className="text-base text-muted-foreground">{estado.ok}</p>
        )}
      </div>
    </form>
  );
}

function Campo({
  nombre,
  etiqueta,
  valorInicial,
  placeholder,
  requerido = false,
  alCambiar,
}: {
  nombre: string;
  etiqueta: string;
  valorInicial: string;
  placeholder?: string;
  requerido?: boolean;
  alCambiar?: (valor: string) => void;
}) {
  // `useId` y no un id armado con el nombre del campo: esta pantalla dibuja un
  // formulario por cada formato guardado, así que un id fijo se repetía y el
  // navegador asociaba todas las etiquetas al primer campo con ese id. Hacer
  // clic en la etiqueta del segundo formulario enfocaba el del primero.
  const id = useId();

  return (
    <div>
      <label htmlFor={id} className="block text-base font-medium">
        {etiqueta}
      </label>
      <input
        id={id}
        name={nombre}
        required={requerido}
        placeholder={placeholder}
        {...(alCambiar
          ? { value: valorInicial, onChange: (e) => alCambiar(e.target.value) }
          : { defaultValue: valorInicial })}
        className="mt-1 h-10 w-full rounded-lg border bg-background px-3 text-base"
      />
    </div>
  );
}

function Selector({
  nombre,
  etiqueta,
  valor,
  opciones,
  alCambiar,
}: {
  nombre: string;
  etiqueta: string;
  valor: string;
  opciones: [string, string][];
  alCambiar?: (valor: string) => void;
}) {
  // Antes un `<select>`; ahora fichas con el mismo nombre. Las controladas
  // (las que mueven la vista previa) siguen controladas.
  const fichas = opciones.map(([v, t]) => ({ valor: v, texto: t }));
  return (
    <div className="md:col-span-2">
      <p className="block text-base font-medium">{etiqueta}</p>
      <div className="mt-1">
        <Opciones
          nombre={nombre}
          opciones={fichas}
          columnas={opciones.length === 3 ? 3 : opciones.length === 2 ? 2 : 4}
          {...(alCambiar ? { valor, alCambiar } : { defecto: valor })}
        />
      </div>
    </div>
  );
}
