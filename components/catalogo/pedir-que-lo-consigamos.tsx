"use client";

import { useActionState, useEffect, useRef, useState } from "react";
import { CheckCircle, Loader2, PackageSearch } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { pedirQueLoConsigamos, type EstadoConseguir } from "@/app/(public)/catalogo/conseguir-actions";

export interface TextosDeConseguir {
  boton: string;
  titulo: string;
  nombre: string;
  whatsapp: string;
  correo: string;
  que: string;
  detalle: string;
  enviar: string;
  listo: string;
  listoTexto: string;
}

/**
 * «Pedinos que lo consigamos» (casos de la cuarta tanda, 65): debajo de una
 * búsqueda que no dio nada. Se abre en el lugar —sin saltar a otra página—
 * con lo buscado ya escrito, y lo que se manda llega al panel como consulta
 * (Consultas del sitio) para contestarle por WhatsApp o por correo.
 */
export function PedirQueLoConsigamos({ busqueda, textos }: { busqueda: string; textos: TextosDeConseguir }) {
  const [abierto, setAbierto] = useState(false);
  const [estado, accion, enviando] = useActionState<EstadoConseguir, FormData>(pedirQueLoConsigamos, {});
  const primero = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (abierto) primero.current?.focus();
  }, [abierto]);

  if (estado.por) {
    return (
      <div role="status" className="mx-auto mt-6 max-w-md rounded-2xl border bg-card p-6 text-center">
        <CheckCircle className="mx-auto mb-3 h-10 w-10 text-brand-green" aria-hidden />
        <p className="text-lg font-bold">{textos.listo}</p>
        <p className="mt-1 text-base text-texto-2">{textos.listoTexto.replace("{por}", estado.por)}</p>
      </div>
    );
  }

  if (!abierto) {
    return (
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-linea bg-card px-5 text-[15px] font-semibold transition-colors hover:bg-hundida"
      >
        <PackageSearch className="h-5 w-5" aria-hidden />
        {textos.boton}
      </button>
    );
  }

  const errorDe = (campo: string) => (estado.campo === campo ? estado.error : undefined);
  const valor = (campo: string, siNo = "") => estado.valores?.[campo] ?? siNo;
  const general =
    estado.error && !["nombre", "telefono", "email", "contacto", "busqueda", "mensaje"].includes(estado.campo ?? "")
      ? estado.error
      : undefined;

  return (
    <form
      key={JSON.stringify(estado.valores ?? {})}
      action={accion}
      className="mx-auto mt-6 w-full max-w-md space-y-4 rounded-2xl border bg-card p-5 text-left sm:p-6"
      aria-labelledby="conseguir-titulo"
    >
      <h3 id="conseguir-titulo" className="text-xl font-bold">
        {textos.titulo}
      </h3>
      <Campo id="conseguir-que" etiqueta={textos.que} error={errorDe("busqueda")}>
        <Input id="conseguir-que" name="busqueda" required maxLength={120} defaultValue={valor("busqueda", busqueda)} className="h-12 text-base" />
      </Campo>
      <Campo id="conseguir-detalle" etiqueta={textos.detalle} error={errorDe("mensaje")}>
        <Textarea id="conseguir-detalle" name="mensaje" rows={2} maxLength={2000} defaultValue={valor("mensaje")} className="text-base" />
      </Campo>
      <Campo id="conseguir-nombre" etiqueta={textos.nombre} error={errorDe("nombre")}>
        <Input
          ref={primero}
          id="conseguir-nombre"
          name="nombre"
          required
          autoComplete="name"
          maxLength={120}
          defaultValue={valor("nombre")}
          className="h-12 text-base"
        />
      </Campo>
      <Campo id="conseguir-whatsapp" etiqueta={textos.whatsapp} error={errorDe("telefono")}>
        <Input
          id="conseguir-whatsapp"
          name="telefono"
          type="tel"
          inputMode="tel"
          autoComplete="tel"
          maxLength={40}
          defaultValue={valor("telefono")}
          className="h-12 text-base"
        />
      </Campo>
      <Campo id="conseguir-correo" etiqueta={textos.correo} error={errorDe("email")}>
        <Input
          id="conseguir-correo"
          name="email"
          type="email"
          inputMode="email"
          autoComplete="email"
          maxLength={200}
          defaultValue={valor("email")}
          className="h-12 text-base"
        />
      </Campo>
      {(errorDe("contacto") || general) && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {errorDe("contacto") ?? general}
        </p>
      )}
      <button
        type="submit"
        disabled={enviando}
        className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-[10px] bg-accion px-5 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-70"
      >
        {enviando && <Loader2 className="h-5 w-5 animate-spin" aria-hidden />}
        {textos.enviar}
      </button>
    </form>
  );
}

function Campo({ id, etiqueta, error, children }: { id: string; etiqueta: string; error?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id} className="text-[15px]">
        {etiqueta}
      </Label>
      {children}
      {error && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
