import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";
import { Mail } from "lucide-react";
import { verifySession } from "@/lib/dal/session";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import { formatearCuit } from "@/lib/formato";
import { FormularioDatos } from "./formulario";
import { NovedadesPorCorreo } from "./novedades";
import { Clave } from "./clave";
import { BorrarMisDatos } from "./borrar-mis-datos";
import { api, datos } from "@/lib/api/servidor";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { conPunto } from "@/lib/cuenta/portal";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Mis datos" };

export default async function MisDatosPage() {
  const [sesion, cliente, tx] = await Promise.all([
    verifySession(),
    clienteDeLaSesion(),
    textos(),
  ]);
  const [{ recibe }, clave, pedirCambio] = await Promise.all([
    (await api()).GET("/api/v1/mi-cuenta/novedades").then(datos),
    (await api()).GET("/api/v1/sesion/clave").then(datos),
    enlaceWhatsapp(
      `Hola! Soy ${conPunto((cliente?.nombre ?? sesion.name).trim())} Quiero cambiar mis datos para facturar.`,
    ),
  ]);
  // Una persona invitada a la cuenta de otro no cambia sus datos ni pide
  // que los borren: son del titular (casos del portal y el reparto, 6). Lo
  // suyo es su clave y las novedades.
  const titular = cliente?.titular !== false;

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-2xl font-bold tracking-tight">{tx.t("cuenta.datos.titulo")}</h1>
      </header>

      {/* Sin clave (la cuenta la creó la aprobación), ponerla va primero. */}
      {!clave.tieneClave && <Clave tieneClave={false} sinLaActual />}

      {/* El correo es la identidad de la cuenta y no se edita desde acá: es lo
          que valida el ingreso, y cambiarlo sin verificarlo dejaría a la
          persona afuera de su propia cuenta. */}
      <p className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-xl border border-dashed px-4 py-3 text-sm text-muted-foreground">
        <Mail className="h-4 w-4 shrink-0" />
        Ingresás con <span className="font-medium text-foreground">{sesion.email}</span>
        <span className="text-muted-foreground">
          · para cambiarlo, escribinos
        </span>
      </p>

      {titular && (
        <FormularioDatos
          nombre={cliente?.nombre ?? sesion.name}
          telefono={cliente?.telefono ?? ""}
          razonSocial={cliente?.razonSocial ?? ""}
          cuit={cliente?.cuit ? formatearCuit(cliente.cuit) : ""}
          condicionIva={cliente?.condicionIva ?? "consumidor_final"}
          fijos={cliente?.datosFiscalesFijos ?? false}
          pedirCambio={pedirCambio}
        />
      )}

      <NovedadesPorCorreo recibe={recibe} />

      {clave.tieneClave && <Clave tieneClave sinLaActual={clave.sinLaActual} />}

      {cliente && titular && <BorrarMisDatos pedidoAt={cliente.borrarDatosPedidoAt ?? null} />}
    </div>
  );
}
