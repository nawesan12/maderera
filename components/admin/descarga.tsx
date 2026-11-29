import { Download, FileSpreadsheet } from "lucide-react";

/**
 * Una descarga para el estudio en sus dos formas, pegadas: el CSV de siempre
 * y el mismo en Excel (repasada contable, entrega A). El Excel es la misma
 * dirección con ?formato=xlsx.
 */
export function Descarga({ href, texto, clase = "tarjeta-hundida" }: { href: string; texto: string; clase?: string }) {
  const excel = `${href}${href.includes("?") ? "&" : "?"}formato=xlsx`;
  return (
    <span className="inline-flex">
      <a
        href={href}
        className={`${clase} inline-flex h-11 items-center gap-1.5 rounded-l-xl px-4 text-base font-medium`}
      >
        <Download className="h-4 w-4" aria-hidden="true" />
        {texto}
      </a>
      <a
        href={excel}
        aria-label={`${texto} en Excel`}
        className={`${clase} -ml-px inline-flex h-11 items-center gap-1.5 rounded-r-xl border-l border-linea px-3 text-base font-medium`}
      >
        <FileSpreadsheet className="h-4 w-4" aria-hidden="true" />
        Excel
      </a>
    </span>
  );
}
