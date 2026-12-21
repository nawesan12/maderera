import type { Metadata } from "next";
import Link from "next/link";
import { MailCheck, MailX, Search } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaffRole } from "@/lib/dal/session";
import { correosEnviados, type CorreosEnviados } from "@/lib/dal/admin/conexiones";
import { fechaHora } from "@/lib/formato";
import { Reenviar } from "./reenviar";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Correos enviados" };

type Estado = CorreosEnviados["correos"][number]["estado"];

const ESTADO: Record<Estado, { texto: string; clase: string }> = {
  enviado: { texto: "Salió", clase: "estado-ok" },
  de_prueba: { texto: "De prueba, no salió", clase: "estado-info" },
  no_salio: { texto: "No salió", clase: "estado-problema" },
  reboto: { texto: "Rebotó", clase: "estado-problema" },
  apagado: { texto: "Aviso apagado", clase: "estado-cerrado" },
};

/**
 * «No me llegó el mail» (casos de la cuarta tanda, 72): los últimos correos
 * que salieron a una dirección, si salieron o rebotaron, y «Reenviar» con el
 * mismo correo. Los que llevan un link para entrar no se reenvían: el cliente
 * lo vuelve a pedir y le llega uno nuevo.
 */
export default async function CorreosPage({ searchParams }: { searchParams: Promise<{ para?: string }> }) {
  await requireStaffRole("admin");
  const para = ((await searchParams).para ?? "").trim().slice(0, 200);
  const datos = await correosEnviados(para);
  const invalido = datos === null;
  const correos = datos?.correos ?? [];
  const rebotados = correos.filter((c) => c.estado === "reboto").length;

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Correos enviados"
        resumen={
          datos && para
            ? `${correos.length === 30 ? "Los últimos 30" : correos.length} a ${datos.direccion}${rebotados ? ` · ${rebotados === 1 ? "1 rebotó" : `${rebotados} rebotaron`}` : ""}`
            : undefined
        }
      />

      <form className="flex flex-wrap items-end gap-2" role="search">
        <label htmlFor="para" className="min-w-0 flex-1 basis-64 text-base font-medium">
          Correo del cliente o del empleado
          <input
            id="para"
            name="para"
            type="email"
            inputMode="email"
            defaultValue={para}
            placeholder="nombre@gmail.com"
            aria-invalid={invalido || undefined}
            className="mt-1 h-12 w-full rounded-[10px] bg-hundida px-3.5 text-base shadow-[inset_0_2px_4px_rgb(60_50_40_/_0.08)] outline-none focus-visible:ring-2 focus-visible:ring-accion aria-invalid:ring-2 aria-invalid:ring-destructive"
          />
        </label>
        <button type="submit" className="boton-accion inline-flex h-12 items-center gap-2 rounded-[10px] px-5 text-base font-semibold">
          <Search className="h-5 w-5" aria-hidden="true" />
          Buscar sus correos
        </button>
      </form>
      {invalido && (
        <p role="alert" className="text-base font-medium text-destructive">
          Escribí un correo, por ejemplo nombre@gmail.com.
        </p>
      )}

      {datos?.rebote && (
        <section className="estado-problema flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl bg-[var(--estado-fondo)] px-4 py-3.5">
          <MailX className="h-6 w-6 shrink-0" aria-hidden="true" />
          <div className="min-w-0 flex-1 basis-56">
            <p className="text-lg font-bold">Esta dirección rebota</p>
            <p className="text-base text-foreground/80">{datos.rebote.motivo}</p>
          </div>
          {datos.clientes.map((c) => (
            <Link
              key={c.id}
              href={`/admin/clientes/${c.id}`}
              className="inline-flex min-h-11 items-center rounded-[10px] border border-current/30 px-4 text-base font-semibold"
            >
              Corregirla en la ficha de {c.nombre}
            </Link>
          ))}
        </section>
      )}
      {datos && !datos.rebote && datos.clientes.length > 0 && (
        <p className="text-base text-muted-foreground">
          Es el correo de{" "}
          {datos.clientes.map((c, i) => (
            <span key={c.id}>
              {i > 0 && ", "}
              <Link href={`/admin/clientes/${c.id}`} className="font-medium text-acento-texto hover:underline">
                {c.nombre}
              </Link>
            </span>
          ))}
          .
        </p>
      )}

      {datos &&
        (correos.length === 0 ? (
          <section className="tarjeta">
            <Vacio
              icono={MailCheck}
              titulo={para ? `Nunca salió un correo a ${datos.direccion}` : "Todavía no salió ningún correo"}
              detalle={para ? "Revisá que esté bien escrito." : undefined}
            />
          </section>
        ) : (
          <ul className="space-y-3">
            {correos.map((c) => {
              const e = ESTADO[c.estado];
              return (
                <li key={c.id} className="tarjeta flex flex-wrap items-center gap-x-5 gap-y-3 p-4">
                  <div className="min-w-0 flex-1 basis-64">
                    <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                      <span className={`${e.clase} rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-semibold`}>
                        {e.texto}
                      </span>
                      <span className="text-base font-semibold">{c.que}</span>
                    </div>
                    <p className="mt-1 break-words text-base">{c.asunto ?? "Sin asunto"}</p>
                    <p className="text-sm text-muted-foreground">
                      {fechaHora.format(new Date(c.fecha))}
                      {!para && ` · ${c.para}`}
                    </p>
                    {c.detalle && (c.estado === "no_salio" || c.estado === "reboto") && (
                      <p className="mt-1 break-words text-sm text-muted-foreground">{c.detalle}</p>
                    )}
                  </div>
                  {c.reenviable ? (
                    <Reenviar id={c.id} para={c.para} />
                  ) : c.conLink ? (
                    <p className="text-sm text-muted-foreground">Tiene un link para entrar: que lo pida de nuevo</p>
                  ) : (
                    !c.campana && <p className="text-sm text-muted-foreground">Ya no se puede reenviar</p>
                  )}
                </li>
              );
            })}
          </ul>
        ))}
    </div>
  );
}
