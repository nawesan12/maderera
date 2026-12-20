"use client";

import { useActionState, useEffect, useRef } from "react";
import { AlertCircle, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { registrarse, type EstadoRegistro } from "./actions";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { REGISTRO } from "@/lib/sitio/editables/acceso";

const estadoInicial: EstadoRegistro = {};

export function FormularioRegistro({ volver, textos: tx }: { volver?: string; textos: TextosDe<typeof REGISTRO> }) {
  const [estado, accion, pendiente] = useActionState(registrarse, estadoInicial);
  const clave = useRef<HTMLInputElement>(null);
  const noCoinciden = estado.error === "Las dos contraseñas tienen que coincidir.";

  // `autoFocus` solo actúa al montar: al volver con el error el foco quedaba
  // en el cuerpo de la página (mes 23). Cada respuesta es un objeto nuevo.
  useEffect(() => {
    if (noCoinciden) clave.current?.focus();
  }, [estado, noCoinciden]);

  return (
    <form action={accion} className="space-y-4">
      {volver && <input type="hidden" name="volver" value={volver} />}

      <div className="space-y-2">
        <Label htmlFor="nombre">{tx.nombre}</Label>
        <Input
          className="h-11 text-base"
          id="nombre"
          name="nombre"
          autoComplete="name"
          defaultValue={estado.valores?.nombre}
          required
        />
      </div>

      <div className="space-y-2">
        <Label htmlFor="email">{tx.correo}</Label>
        <Input
          className="h-11 text-base"
          id="email"
          name="email"
          type="email"
          autoComplete="email"
          defaultValue={estado.valores?.email}
          required
        />
      </div>

      <div className="space-y-2">
        <Label htmlFor="telefono">{tx.telefono}</Label>
        <Input
          className="h-11 text-base"
          id="telefono"
          name="telefono"
          type="tel"
          autoComplete="tel"
          defaultValue={estado.valores?.telefono}
          required
        />
        <p className="text-xs text-muted-foreground">
          {tx.telefonoAyuda}
        </p>
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="password">{tx.clave}</Label>
          <Input
            className="h-11 text-base"
            id="password"
            name="password"
            type="password"
            autoComplete="new-password"
            minLength={8}
            ref={clave}
            aria-invalid={noCoinciden || undefined}
            required
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="repetir">{tx.repetir}</Label>
          <Input
            className="h-11 text-base"
            id="repetir"
            name="repetir"
            type="password"
            autoComplete="new-password"
            minLength={8}
            required
          />
        </div>
      </div>

      {/* Destildada: las novedades por correo son con permiso (M2S2-050). */}
      <label className="flex items-center gap-3 text-[15px]">
        <input
          type="checkbox"
          name="novedades"
          defaultChecked={estado.valores?.novedades ?? false}
          className="h-5 w-5 shrink-0 accent-[var(--accion)]"
        />
        {tx.novedades}
      </label>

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
            {tx.creando}
          </>
        ) : (
          tx.boton
        )}
      </Button>
    </form>
  );
}
