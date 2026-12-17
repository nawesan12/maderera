/**
 * Lo que el bloque de reseñas calcula antes de pintarse: las pestañas por
 * sucursal, la fecha relativa y los enlaces a Google.
 *
 * Va aparte del componente para probarlo sin navegador
 * (tests/resenas-del-sitio.test.ts), y sin `server-only`: las pestañas las
 * arma el servidor y la fecha relativa, el navegador.
 */

export type SucursalDeResena = "casa-central" | "aserradero";

/** «todas» es la pestaña de la maderera entera. */
export type ClaveDePestana = "todas" | SucursalDeResena;

export interface Pestana {
  clave: ClaveDePestana;
  nombre: string;
  promedio: number;
  cuantas: number;
  /** Las reseñas en Google de esa sucursal; null si no hay de dónde. */
  verEnGoogle: string | null;
  /** Dónde se deja una reseña; null si no hay Place ID ni ficha. */
  dejarResena: string | null;
}

interface ResumenParaPestanas {
  promedio: number;
  cuantas: number;
  sucursales: { sucursal: SucursalDeResena; promedio: number; cuantas: number }[];
  lugares: { sucursal: SucursalDeResena; placeId: string }[];
}

interface SucursalParaPestanas {
  slug: string;
  nombre: string;
  googleUrl?: string | null;
}

/**
 * Los enlaces a Google de un local: con el Place ID, la lista de reseñas y el
 * formulario para escribir una; con solo la ficha, los dos van a la ficha
 * (desde ahí también se escribe).
 */
export function enlacesDeGoogle(
  placeId: string | null,
  googleUrl: string | null | undefined,
): { verEnGoogle: string | null; dejarResena: string | null } {
  const id = placeId ? encodeURIComponent(placeId) : null;
  return {
    verEnGoogle: googleUrl || (id ? `https://search.google.com/local/reviews?placeid=${id}` : null),
    dejarResena: id ? `https://search.google.com/local/writereview?placeid=${id}` : googleUrl || null,
  };
}

/**
 * «Todas» primero y después cada sucursal que tenga alguna publicada, en el
 * orden de `sucursales`. Con una sola sucursal con reseñas, las pestañas no
 * suman nada y se devuelve solo «todas».
 */
export function pestanasDeResenas(
  resumen: ResumenParaPestanas,
  sucursales: SucursalParaPestanas[],
): Pestana[] {
  const porLocal: Pestana[] = [];
  for (const s of sucursales) {
    const r = resumen.sucursales.find((x) => x.sucursal === s.slug);
    if (!r) continue;
    const lugar = resumen.lugares.find((l) => l.sucursal === s.slug)?.placeId ?? null;
    porLocal.push({
      clave: r.sucursal,
      nombre: s.nombre,
      promedio: r.promedio,
      cuantas: r.cuantas,
      ...enlacesDeGoogle(lugar, s.googleUrl),
    });
  }
  // En «todas», los enlaces solo si hay un único lugar al que mandar.
  const conGoogle = sucursales
    .map((s) => {
      const lugar = resumen.lugares.find((l) => l.sucursal === s.slug)?.placeId ?? null;
      return enlacesDeGoogle(lugar, s.googleUrl);
    })
    .filter((e) => e.verEnGoogle || e.dejarResena);
  const todas: Pestana = {
    clave: "todas",
    nombre: "Todas",
    promedio: resumen.promedio,
    cuantas: resumen.cuantas,
    ...(conGoogle.length === 1 ? conGoogle[0]! : { verEnGoogle: null, dejarResena: null }),
  };
  return porLocal.length > 1 ? [todas, ...porLocal] : [todas];
}

/**
 * Cuánto hace, como lo diría alguien: «hoy», «hace 3 días», «hace 2 meses».
 * Por días, semanas, meses y años: «hace 3 horas» no le dice nada a quien
 * lee una reseña.
 */
export function haceCuanto(fecha: Date, hoy: Date = new Date()): string {
  const dias = Math.floor((hoy.getTime() - fecha.getTime()) / 86_400_000);
  if (dias <= 0) return "hoy";
  if (dias === 1) return "ayer";
  if (dias < 7) return `hace ${dias} días`;
  if (dias < 30) {
    const semanas = Math.floor(dias / 7);
    return semanas === 1 ? "hace una semana" : `hace ${semanas} semanas`;
  }
  if (dias < 365) {
    const meses = Math.floor(dias / 30);
    return meses === 1 ? "hace un mes" : `hace ${meses} meses`;
  }
  const anios = Math.floor(dias / 365);
  return anios === 1 ? "hace un año" : `hace ${anios} años`;
}

/** «de Casa Central», «del Aserradero»: para «Lo que dicen …» y «3 reseñas …». */
export function deLaSucursal(clave: string, nombre: string): string {
  return clave === "aserradero" ? `del ${nombre}` : `de ${nombre}`;
}

/** «4,8» con un decimal siempre, como se lee en Google. */
export function promedioEnTexto(promedio: number): string {
  return promedio.toLocaleString("es-AR", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
}
