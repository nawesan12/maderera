import { MOTIVOS } from "@/lib/contacto/consulta";
import type { Metadata } from "next";
import Link from "next/link";
import { telefonoParaMarcar, horarioParaLeer } from "@/lib/formato";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import {
  Clock,
  Mail,
  MapPin,
  MessageCircle,
  Package,
  Phone,
  Scissors,
} from "lucide-react";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { ajuste, tienda } from "@/lib/dal/contenido";
import { Suspense } from "react";
import { getSession } from "@/lib/dal/session";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { migasJsonLd, metadatosDePagina } from "@/lib/seo";
import { FormularioContacto, type TextosDelContacto } from "./formulario";
import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { textos, type Textos } from "@/lib/sitio/textos";
import { ConSaltos } from "@/components/sitio/con-saltos";

/**
 * Contacto.
 *
 * Dos cambios de fondo respecto de lo que había. Los datos de cada sucursal
 * salen de la base, como en el resto del sitio. Y el formulario **manda de
 * verdad**: antes el botón mostraba "Mensaje enviado correctamente" sin
 * mandar nada —los campos ni siquiera tenían `name`—, así que toda consulta
 * hecha desde acá se perdía y quien la escribió se quedaba esperando.
 *
 * Los textos, los atajos y las etiquetas del formulario se editan en el panel
 * (Textos y fotos del sitio › Contacto). Los motivos de la consulta no: los
 * valida Go (backend/internal/contenido/sitio.go).
 */

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
    ...metadatosDePagina({
      titulo: tx.t("contacto.metadata.titulo"),
      descripcion: tx.t("contacto.metadata.descripcion.parrafo"),
      ruta: "/contacto",
      foto: tx.t("contacto.compartir.imagen"),
    }),
    keywords: [
      "maderera mar del plata contacto",
      "presupuesto madera mar del plata",
      "telefono maderera juan b justo",
    ],
  };
}

/**
 * Los tres atajos. Cuál sale lo decide la tienda, por su `clave` y no por la
 * dirección, que ahora se edita.
 */
function atajosDe(tx: Textos) {
  return [
    {
      clave: "presupuesto",
      href: tx.t("contacto.atajos.presupuesto.enlace"),
      icono: Package,
      titulo: tx.t("contacto.atajos.presupuesto.titulo"),
      detalle: tx.t("contacto.atajos.presupuesto.detalle"),
    },
    {
      // A la herramienta de corte, no al carrito: ahí se carga el despiece, se
      // ve el plano y se compra el corte hecho.
      clave: "corte",
      href: tx.t("contacto.atajos.corte.enlace"),
      icono: Scissors,
      titulo: tx.t("contacto.atajos.corte.titulo"),
      detalle: tx.con("contacto.atajos.corte.detalle", { donde: DONDE_SE_CORTA.frase }),
    },
    {
      clave: "stock",
      href: tx.t("contacto.atajos.stock.enlace"),
      icono: MapPin,
      titulo: tx.t("contacto.atajos.stock.titulo"),
      detalle: tx.t("contacto.atajos.stock.detalle"),
    },
  ];
}

/** Lo que dice el formulario, resuelto para el cliente. */
function textosDelFormulario(tx: Textos): TextosDelContacto {
  return {
    titulo: tx.t("contacto.formulario.titulo"),
    motivo: tx.t("contacto.formulario.motivo"),
    nombre: tx.t("contacto.formulario.nombre"),
    nombreEjemplo: tx.t("contacto.formulario.nombre-ejemplo"),
    telefono: tx.t("contacto.formulario.telefono"),
    email: tx.t("contacto.formulario.email"),
    mensaje: tx.t("contacto.formulario.mensaje"),
    mensajeEjemplo: tx.t("contacto.formulario.mensaje-ejemplo"),
    enviar: tx.t("contacto.formulario.enviar"),
    enviando: tx.t("contacto.formulario.enviando"),
    prefieroWhatsapp: tx.t("contacto.formulario.prefiero-whatsapp"),
    porWhatsapp: tx.t("contacto.formulario.por-whatsapp"),
    enviada: tx.t("contacto.formulario.enviada"),
    motivos: Object.fromEntries(MOTIVOS.map((m) => [m.valor, tx.t(`contacto.formulario.motivo.${m.valor}`)])),
  };
}

export default async function ContactoPage() {
  const [sucursales, whatsapp, laTienda, tx] = await Promise.all([
    listarSucursalesPublicas(),
    ajuste("whatsapp_principal", "5492235903118"),
    tienda(),
    textos(),
  ]);
  const numero = whatsapp.replace(/\D/g, "");
  const textosDelForm = textosDelFormulario(tx);
  // Sin tienda no hay carrito, y el stock no se muestra hasta que se cargue.
  const atajos = atajosDe(tx).filter(
    (a) => (a.clave !== "presupuesto" || laTienda.activa) && (a.clave !== "stock" || laTienda.stockVisible),
  );

  return (
    <div className="min-h-screen bg-sitio-alt">
      <DatosEstructurados
        datos={migasJsonLd([
          { nombre: "Inicio", ruta: "/" },
          { nombre: tx.t("contacto.encabezado.titulo"), ruta: "/contacto" },
        ])}
      />

      <EncabezadoPublico
        titulo={tx.t("contacto.encabezado.titulo")}
        bajada={tx.t("contacto.encabezado.bajada.parrafo")}
      />

      <div className="contenedor grid gap-8 py-12 lg:grid-cols-[1fr_380px]">
        {/* La sesión se lee aparte, detrás de un Suspense: la página sigue
            saliendo del caché y, con sesión, el formulario ya trae quién
            escribe (H211, H392). */}
        <Suspense fallback={<FormularioContacto textos={textosDelForm} whatsapp={numero} quien={null} />}>
          <FormularioConSesion textos={textosDelForm} whatsapp={numero} />
        </Suspense>

        <aside className="space-y-6">
          <div className="space-y-3">
            {atajos.map((atajo) => (
              <Link
                key={atajo.clave}
                href={atajo.href}
                className="flex items-start gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-brand-orange/50 hover:bg-muted/40"
              >
                <span className="mt-0.5 flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand-orange/10">
                  <atajo.icono className="h-5 w-5 text-brand-orange" />
                </span>
                <span>
                  <span className="block font-medium">{atajo.titulo}</span>
                  <span className="block text-sm text-muted-foreground">
                    <ConSaltos texto={atajo.detalle} />
                  </span>
                </span>
              </Link>
            ))}
          </div>

          {sucursales.map((sucursal) => (
            <div key={sucursal.id} className="rounded-xl border bg-card p-5">
              <h2 className="font-semibold">{sucursal.nombre}</h2>

              <dl className="mt-3 space-y-2.5 text-sm">
                <div className="flex items-start gap-2.5">
                  <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange" />
                  <dd>{sucursal.direccion}</dd>
                </div>

                {sucursal.telefono && (
                  <div className="flex items-center gap-2.5">
                    <Phone className="h-4 w-4 shrink-0 text-brand-orange" />
                    <dd>
                      <a
                        href={`tel:${telefonoParaMarcar(sucursal.telefono)}`}
                        className="inline-flex min-h-11 items-center font-medium text-acento-texto underline decoration-current/30 underline-offset-4 transition-colors hover:decoration-current"
                      >
                        {sucursal.telefono}
                      </a>
                    </dd>
                  </div>
                )}

                {sucursal.email && (
                  <div className="flex items-center gap-2.5">
                    <Mail className="h-4 w-4 shrink-0 text-brand-orange" />
                    <dd>
                      <a
                        href={`mailto:${sucursal.email}`}
                        className="inline-flex min-h-11 items-center font-medium text-acento-texto underline decoration-current/30 underline-offset-4 transition-colors hover:decoration-current"
                      >
                        {sucursal.email}
                      </a>
                    </dd>
                  </div>
                )}

                {sucursal.horario && (
                  <div className="flex items-center gap-2.5">
                    <Clock className="h-4 w-4 shrink-0 text-brand-orange" />
                    <dd>{horarioParaLeer(sucursal.horario)}</dd>
                  </div>
                )}

                {sucursal.whatsapp && (
                  <div className="flex items-center gap-2.5">
                    <MessageCircle className="h-4 w-4 shrink-0 text-brand-green" />
                    <dd>
                      <a
                        href={`https://wa.me/${sucursal.whatsapp.replace(/\D/g, "")}`}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex min-h-11 items-center font-medium text-acento-texto underline decoration-current/30 underline-offset-4 transition-colors hover:decoration-current"
                      >
                        {tx.t("contacto.sucursal.whatsapp")}
                      </a>
                    </dd>
                  </div>
                )}
              </dl>
            </div>
          ))}
        </aside>
      </div>
    </div>
  );
}

/** El formulario con los datos de quien tiene la sesión abierta. */
async function FormularioConSesion({
  textos,
  whatsapp,
}: {
  textos: TextosDelContacto;
  whatsapp: string;
}) {
  const sesion = await getSession();
  const cliente = sesion && sesion.role !== "staff" ? await clienteDeLaSesion() : null;
  const quien = cliente
    ? { nombre: cliente.nombre, telefono: cliente.telefono ?? "", email: cliente.email ?? sesion?.email ?? "" }
    : null;
  return <FormularioContacto textos={textos} whatsapp={whatsapp} quien={quien} />;
}
