"use server";

import { buscarEnElPanel } from "@/lib/dal/admin/busqueda-panel";
import { requireStaff } from "@/lib/dal/session";
import { RUTA_CONFIGURACION, secciones } from "@/components/admin/secciones";
import { PANTALLAS_ADENTRO, pantallasQueCoinciden } from "@/lib/busqueda-pantallas";
import { buscarEnElManual } from "@/lib/manual";
import { puedeEntrar } from "@/lib/roles";
import { leerMedida, medidaDeRetazo, pideRetazo } from "@/lib/retazos";

export interface ResultadoBusqueda {
  id: string;
  tipo: string;
  titulo: string;
  detalle: string;
  href: string;
}

/**
 * El buscador del encabezado (⌘K).
 *
 * Clientes, pedidos, presupuestos, comprobantes, recibos, remitos, cheques,
 * productos, cortes y proveedores: quien atiende escribe el apellido o el
 * número que le están dictando y llega, sin tener que saber en qué sección
 * vive esa cosa. Lo busca todo Go (`backend/internal/buscador`), los
 * productos también: Next los buscaba solo por el nombre, sin el código ni
 * la medida (mes simulado, M2S1-087).
 */
export async function buscarEnPanel(
  termino: string,
): Promise<ResultadoBusqueda[]> {
  const texto = termino.trim();
  if (texto.length < 2) return [];

  const { staffRole: rol } = await requireStaff();
  // Primero las pantallas («reglas», «personal»), después los datos que
  // busca Go y al final hasta tres preguntas del manual (panel sin
  // objeciones, 17/12/2026: el buscador solo encontraba datos).
  const pantallas = pantallasQueCoinciden(texto, [
    // Todas las del catálogo, también los atajos (los libros IVA para el
    // admin): el filtro es `puedeEntrar`, el mismo de las páginas.
    ...secciones.flatMap((s) => s.items.map((i) => ({ href: i.href, label: i.label }))),
    { href: RUTA_CONFIGURACION, label: "Configuración" },
    { href: "/admin/mi-contrasena", label: "Mi contraseña" },
    ...PANTALLAS_ADENTRO,
  ].filter((p) => puedeEntrar(p.href.split("?")[0], rol)));
  const [datos, encontradas] = await Promise.all([buscarEnElPanel(texto), buscarEnElManual(texto, rol)]);
  // La página del manual que se llama como una pantalla ya encontrada
  // («Precios», «Caja») salía dos veces seguidas: queda la pantalla.
  const yaEstan = new Set(pantallas.map((p) => p.label.toLowerCase()));
  const manual = encontradas.filter((m) => !yaEstan.has(m.pregunta.toLowerCase()));
  // Una medida («retazo 600 x 400», «melamina 60x40 cm») lleva a los
  // retazos que sirven (casos del equipo, 25). Con la palabra, primero;
  // sola, después de los productos de esa medida.
  const medida = puedeEntrar("/admin/retazos", rol) ? leerMedida(texto) : null;
  const retazos: ResultadoBusqueda[] = medida
    ? [
        {
          id: "retazos",
          tipo: "Retazos",
          titulo: `Retazos para ${medidaDeRetazo(medida.largo, medida.ancho)}`,
          detalle: medida.resto,
          href: `/admin/retazos?q=${encodeURIComponent(texto)}`,
        },
      ]
    : [];
  const conPalabra = pideRetazo(texto);
  return [
    ...(conPalabra ? retazos : []),
    ...pantallas.map((p) => ({ id: p.href, tipo: "Pantalla", titulo: p.label, detalle: "", href: p.href })),
    ...datos,
    ...(conPalabra ? [] : retazos),
    ...manual.slice(0, 3).map((m) => ({ id: m.slug, tipo: "Manual", titulo: m.pregunta, detalle: "", href: `/admin/ayuda/${m.slug}` })),
  ];
}
