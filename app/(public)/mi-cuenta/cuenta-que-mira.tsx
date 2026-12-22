import { Building2, ChevronDown } from "lucide-react";
import type { CuentaDeLaSesion } from "@/lib/dal/cuenta";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { PERSONAS_CUENTA } from "@/lib/sitio/editables/cuenta";
import { elegirCuenta } from "./actions";

/**
 * Qué cuenta está mirando quien entró (casos del portal y el reparto, 6).
 *
 * La persona invitada lee de quién es la cuenta («Estás en la cuenta de
 * Carpintería López»); quien está en más de una, la cambia acá. Sin JS: cada
 * cuenta es un botón de un formulario, y Go decide si la puede ver.
 */
export function CuentaQueMira({
  cuentas,
  textos: t,
}: {
  cuentas: CuentaDeLaSesion[];
  textos: TextosDe<typeof PERSONAS_CUENTA>;
}) {
  const actual = cuentas.find((c) => c.elegida) ?? cuentas[0];
  if (!actual) return null;
  const otras = cuentas.filter((c) => c.clienteId !== actual.clienteId);

  return (
    <div className="mb-4 rounded-xl superficie p-4">
      <p className="flex items-center gap-2 text-base">
        <Building2 className="h-5 w-5 shrink-0 text-acento-texto" />
        <span className="[overflow-wrap:anywhere]">
          {t.cuentaDe.split("{cuenta}")[0]}
          <strong className="font-semibold">{actual.nombre}</strong>
          {t.cuentaDe.split("{cuenta}")[1] ?? ""}
        </span>
      </p>
      {otras.length > 0 && (
        <details className="group mt-3">
          <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida [&::-webkit-details-marker]:hidden">
            {t.cambiar}
            <ChevronDown className="h-4 w-4 transition-transform group-open:rotate-180" />
          </summary>
          <form action={elegirCuenta} className="mt-2 grid gap-2 sm:grid-cols-2">
            {otras.map((c) => (
              <button
                key={c.clienteId}
                type="submit"
                name="cuenta"
                value={c.clienteId}
                className="flex min-h-[52px] items-center rounded-xl bg-hundida px-4 text-left text-base font-medium transition-colors hover:bg-card [overflow-wrap:anywhere]"
              >
                {c.nombre}
              </button>
            ))}
          </form>
        </details>
      )}
    </div>
  );
}
