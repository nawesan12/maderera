"use client";

import { useActionState, useState } from "react";
import { AlertCircle, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ingresar, type EstadoIngreso } from "./actions";
import { olvidarBorrador } from "@/lib/checkout/borrador";
import { PedirLink } from "./pedir-link";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { INGRESO } from "@/lib/sitio/editables/acceso";

export type TextosDelIngreso = TextosDe<typeof INGRESO>;

const estadoInicial: EstadoIngreso = {};

/**
 * Con la clave mal, el correo queda escrito (vuelve en el estado: el
 * formulario se limpia solo después de la acción) y el link al correo lo usa
 * sin volver a pedirlo (mes simulado, M2S1-067 y M3S2-023).
 */
export function FormularioIngreso({
  volver,
  linkAbierto = false,
  textos: tx,
}: {
  volver?: string;
  linkAbierto?: boolean;
  textos: TextosDelIngreso;
}) {
  const [estado, accion, pendiente] = useActionState(ingresar, estadoInicial);
  const [correo, setCorreo] = useState("");
  // «¿Te la olvidaste?» abre el link al correo: es la manera de entrar sin
  // la contraseña, y de ahí se elige una nueva en Mis datos. No había ningún
  // «olvidé mi contraseña» a la vista, que es lo primero que se busca.
  const [olvido, setOlvido] = useState(0);

  return (
    <>
    {/* Quien entra no hereda la compra a medio hacer de otro (compu
        compartida): el borrador del checkout se olvida. */}
    <form action={accion} onSubmit={() => olvidarBorrador()} className="space-y-4">
      {volver && <input type="hidden" name="volver" value={volver} />}

      <div className="space-y-2">
        <Label htmlFor="email">{tx.correo}</Label>
        {/* Con `key`: el correo que vuelve de la acción es otro valor de
            entrada, y Base UI avisaba que cambiaba el de un campo no
            controlado. */}
        <Input
          className="h-11 text-base"
          key={estado.correo ?? ""}
          id="email"
          name="email"
          type="email"
          autoComplete="email"
          defaultValue={estado.correo}
          onChange={(e) => setCorreo(e.target.value)}
          required
        />
      </div>

      <div className="space-y-2">
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor="password">{tx.clave}</Label>
          <button
            type="button"
            onClick={() => setOlvido((n) => n + 1)}
            className="-my-3 inline-flex min-h-11 items-center text-[15px] font-medium text-acento-texto underline-offset-4 hover:underline"
          >
            {tx.olvido}
          </button>
        </div>
        <Input
          className="h-11 text-base"
          id="password"
          name="password"
          type="password"
          autoComplete="current-password"
          autoFocus={Boolean(estado.error)}
          required
        />
      </div>

      {estado.error && (
        <p
          role="alert"
          className="estado-problema flex items-center gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-sm font-medium text-[var(--estado-tinta)]"
        >
          <AlertCircle className="h-4 w-4 shrink-0" />
          {estado.error}
        </p>
      )}

      <Button
        type="submit"
        disabled={pendiente}
        className="h-11 w-full bg-accion text-[15px] font-semibold text-white hover:bg-brand-orange-dark"
      >
        {pendiente ? (
          <>
            <Loader2 className="h-4 w-4 animate-spin" />
            {tx.ingresando}
          </>
        ) : (
          tx.boton
        )}
      </Button>
    </form>
    <PedirLink
      key={olvido}
      abierto={linkAbierto || olvido > 0}
      correo={correo || estado.correo || ""}
      textos={tx}
    />
    </>
  );
}
