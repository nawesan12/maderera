"use client";

/**
 * «¿Están en mm?», en el lugar del botón que manda el corte.
 *
 * Aparece cuando todas las piezas miden menos de 10 cm de cada lado
 * (`medidasSospechosas`): lo más probable es que se hayan cargado en
 * centímetros. Es una pregunta con dos salidas y no un texto que explique, y
 * va donde está el dedo —en el botón que se acaba de tocar—, no en un cartel
 * aparte. El foco cae en «Corregir»: si se aprieta Enter por costumbre, lo que
 * pasa es lo seguro.
 */
export function PreguntaMm({
  onSi,
  onCorregir,
  className = "",
}: {
  onSi: () => void;
  onCorregir: () => void;
  className?: string;
}) {
  return (
    <div role="group" aria-label="¿Las medidas están en milímetros?" className={`flex items-center gap-2 ${className}`}>
      <span className="text-base font-semibold">¿Están en mm?</span>
      <button
        type="button"
        onClick={onSi}
        className="h-12 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida"
      >
        Sí
      </button>
      <button
        type="button"
        autoFocus
        onClick={onCorregir}
        className="h-12 rounded-lg bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
      >
        Corregir
      </button>
    </div>
  );
}

/**
 * En el sitio, que carga en metros (8/12/2026): si un lado mide 10 o más,
 * no está en metros. Se ofrece pasarlo de una, que es lo que quiere casi
 * siempre quien tipeó «700 × 400» o «70 × 40»; «Corregir» lleva al primer
 * campo. El foco cae en «Pasar a metros».
 */
export function PreguntaUnidad({
  unidad,
  onPasar,
  onCorregir,
  className = "",
}: {
  unidad: "mm" | "cm";
  onPasar: () => void;
  onCorregir: () => void;
  className?: string;
}) {
  return (
    <div role="group" aria-label="Las medidas no parecen estar en metros" className={`flex flex-wrap items-center gap-2 ${className}`}>
      <span className="text-base font-semibold">¿Están en {unidad === "mm" ? "milímetros" : "centímetros"}?</span>
      <button
        type="button"
        onClick={onCorregir}
        className="h-12 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida"
      >
        Corregir
      </button>
      <button
        type="button"
        autoFocus
        onClick={onPasar}
        className="h-12 rounded-lg bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
      >
        Pasar a metros
      </button>
    </div>
  );
}
