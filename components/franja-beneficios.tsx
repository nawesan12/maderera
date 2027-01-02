import { Layers, Scissors, Truck, Wallet } from "lucide-react";
import { textos } from "@/lib/sitio/textos";

/**
 * Por qué la maderera y no la de al lado.
 *
 * Las cuatro frases salen del brief, de la pregunta "tres razones por las que
 * un cliente los elige y no va a la competencia". Antes eran genéricas
 * —"asesoramiento sin cargo", "envíos"— y decían lo mismo que diría cualquier
 * corralón: no distinguían nada. El cliente contestó, textual: resolver todo
 * en un lugar para ahorrar tiempo y dinero; cortes a medida, tapacantos y
 * logística; y facilidades de pago que se actualizan.
 *
 * **Es la misma en la portada y en el catálogo**, con dos fondos. Antes había
 * dos franjas distintas, con cuatro promesas distintas cada una, y eso era
 * parte de que el catálogo se sintiera otro sitio: el mismo negocio decía
 * cosas diferentes según la pantalla.
 */
/* Los textos, y si cada uno se muestra, se editan en el panel (Textos y fotos
 * del sitio › Portada); los de siempre están en `lib/sitio/editables`. */
const BENEFICIOS = [
  { icono: Layers, clave: "portada.beneficios.obra" },
  { icono: Scissors, clave: "portada.beneficios.cortes" },
  { icono: Truck, clave: "portada.beneficios.entrega" },
  { icono: Wallet, clave: "portada.beneficios.pago" },
];

export async function FranjaBeneficios({
  tono = "oscuro",
  className = "",
}: {
  /** "oscuro" para la portada; "claro" para el catálogo, sobre la tarjeta. */
  tono?: "oscuro" | "claro";
  className?: string;
}) {
  const esOscuro = tono === "oscuro";
  const tx = await textos();
  const beneficios = BENEFICIOS.filter((b) => tx.muestra(`${b.clave}.mostrar`)).map((b) => ({
    icono: b.icono,
    texto: tx.t(b.clave),
  }));
  if (beneficios.length === 0) return null;

  return (
    <section
      className={`${
        esOscuro
          ? "bg-[#3a352f] text-white"
          : "border-b border-linea-suave bg-card"
      } ${className}`}
    >
      <ul className="contenedor grid grid-cols-2 gap-x-6 gap-y-4 py-5 lg:grid-cols-4">
        {beneficios.map((b, i) => (
          <li key={i} className="flex items-center gap-[11px]">
            <span
              className={`flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-[9px] ${
                esOscuro
                  ? "bg-brand-orange/15 text-brand-orange-light"
                  : "bg-naranja-claro text-acento-texto"
              }`}
            >
              <b.icono className="h-[17px] w-[17px]" />
            </span>
            <span
              className={`text-[14.5px] leading-[1.35] ${
                esOscuro ? "text-white/85" : "text-texto-2"
              }`}
            >
              {b.texto}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
