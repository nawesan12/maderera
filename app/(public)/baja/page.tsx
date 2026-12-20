import type { Metadata } from "next";
import { Suspense } from "react";
import { MailX } from "lucide-react";
import { CargandoDocumento } from "@/components/sitio/cargando";
import { apiPublica, datos } from "@/lib/api/servidor";
import { BotonDeBaja } from "./boton";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { textos } from "@/lib/sitio/textos";
import { partes } from "@/lib/sitio/editables/rellenar";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await textos()).t("baja.pestana"), robots: { index: false, follow: false } };
}

/**
 * La página del enlace «date de baja» de las campañas.
 *
 * Pide confirmar con un botón en vez de dar de baja al abrirla: los programas
 * que revisan los enlaces de un correo los abren solos, y la gente se iría de
 * la lista sin haber tocado nada. La baja con un clic de verdad —el botón de
 * Gmail— va por `/api/baja`. Las dos las atiende Go (backend/internal/campanas).
 */
export default function BajaPage({ searchParams }: { searchParams: Promise<{ e?: string; t?: string }> }) {
  return (
    <Suspense fallback={<CargandoDocumento />}>
      <Baja searchParams={searchParams} />
    </Suspense>
  );
}

async function Baja({ searchParams }: { searchParams: Promise<{ e?: string; t?: string }> }) {
  const { e = "", t = "" } = await searchParams;
  const { email, dadoDeBaja } = datos(await apiPublica.GET("/api/v1/bajas", { params: { query: { e, t } } }));
  const tx = await textos();

  return (
    <div className="contenedor flex min-h-[60vh] items-center py-16">
      <div className="mx-auto max-w-lg text-center">
        <MailX className="mx-auto h-12 w-12 text-acento-texto" />
        {email ? (
          <>
            <h1 className="mt-5 text-3xl font-bold tracking-tight">{tx.t("baja.titulo")}</h1>
            <p className="mt-3 text-lg text-texto-2">
              {partes(tx.t("baja.para")).map((p, i) =>
                typeof p === "string" ? (
                  p
                ) : (
                  <strong key={i} className="text-foreground">
                    {p.marcador === "correo" ? email : `{${p.marcador}}`}
                  </strong>
                ),
              )}
            </p>
            <BotonDeBaja
              e={e}
              t={t}
              dadoDeBaja={dadoDeBaja}
              textos={{
                explicacion: tx.t("baja.explicacion.parrafo"),
                boton: tx.t("baja.boton"),
                listo: tx.t("baja.listo"),
                listoTexto: tx.t("baja.listo-texto"),
                deshacer: tx.t("baja.deshacer"),
              }}
            />
          </>
        ) : (
          <>
            <h1 className="mt-5 text-3xl font-bold tracking-tight">{tx.t("baja.invalido")}</h1>
            <p className="mt-3 text-lg text-texto-2">{tx.t("baja.invalido-texto.parrafo")}</p>
            {/* «Escribinos» sin a dónde dejaba a la persona sin salida. */}
            <div className="mt-6 flex justify-center">
              <BotonWhatsapp enlace={await enlaceWhatsapp()}>
                {tx.t("contacto.sucursal.whatsapp")}
              </BotonWhatsapp>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
