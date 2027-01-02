import type { Metadata } from "next";
import Link from "next/link";
import { AlertTriangle, ChevronDown, FileDown, FileText, ImageOff, Link2, MessageCircle, PackageSearch, Smartphone } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { boton } from "@/components/ui/boton";
import { requireStaffRole } from "@/lib/dal/session";
import { ajustesDelPanel } from "@/lib/dal/contenido";
import { catalogoMetaDeHoy } from "@/lib/dal/agente-meta";
import { enlacesParaElAgente } from "@/lib/meta/enlaces";
import { urlSitio } from "@/lib/seo";
import { haceCuanto } from "@/lib/formato";
import { Copiar, InterruptorDeBandeja } from "./controles";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Agente de Meta" };

/**
 * El agente de IA de Meta que contesta el WhatsApp de la maderera (Meta
 * Business Agent, en la app WhatsApp Business; 1/1/2027). Lo que hace falta
 * darle sale de acá, armado desde el sistema: el enlace del catálogo para
 * Commerce Manager (con lo que queda afuera y dónde se arregla), el documento
 * para subirle y los enlaces que puede mandar. Los pasos son los de
 * whatsappbusiness.com/es-la/products/business-app-ai-agent.
 */
export default async function AgenteMetaPage() {
  await requireStaffRole("admin");
  const sitio = urlSitio();
  const [{ resumen }, ajustes] = await Promise.all([catalogoMetaDeHoy(), ajustesDelPanel().catch(() => ({}) as Record<string, string>)]);
  const feed = `${sitio}/feeds/meta-catalogo.xml`;
  const enlaces = enlacesParaElAgente(sitio, !resumen.tiendaApagada);
  const medidasSinPrecio = resumen.sinPrecio.reduce((s, p) => s + p.medidas.length, 0);
  const bandeja = ajustes.whatsapp_bandeja !== "no";
  const bot = ajustes.whatsapp_bot === "si";

  return (
    <div className="space-y-10">
      <EncabezadoPanel
        titulo="Agente de Meta"
        resumen={
          resumen.tiendaApagada
            ? "Catálogo vacío: la tienda online está apagada"
            : `${resumen.articulos} artículos en el catálogo · armado ${haceCuanto(new Date(resumen.generado))}`
        }
      />

      {/* 1. El catálogo */}
      <section aria-labelledby="t-catalogo" className="space-y-4">
        <Titulo id="t-catalogo" n={1} icono={PackageSearch}>
          El catálogo para Commerce Manager
        </Titulo>
        <div className="tarjeta @container space-y-5 p-5">
          <div className="flex flex-col gap-2 @md:flex-row @md:items-stretch">
            <output
              aria-label="Enlace del catálogo"
              className="tarjeta-hundida min-w-0 flex-1 select-all break-all rounded-lg px-4 py-3 font-mono text-lg"
            >
              {feed}
            </output>
            <Copiar texto={feed} grande />
          </div>

          {resumen.tiendaApagada ? (
            <p className="flex gap-3 rounded-xl bg-hundida/60 p-4 text-base">
              <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-acento-texto" aria-hidden="true" />
              <span>
                Con la tienda online apagada el sitio no muestra precios, y Meta no acepta productos sin precio.{" "}
                <Link href="/admin/contenido" className="font-semibold text-acento-texto underline underline-offset-4">
                  Prender la tienda
                </Link>
              </span>
            </p>
          ) : (
            <dl className="grid grid-cols-2 gap-3 @2xl:grid-cols-4">
              <Cifra etiqueta="Artículos" valor={resumen.articulos} />
              <Cifra etiqueta="Productos" valor={resumen.productos} />
              <Cifra etiqueta="Fracciones de placa" valor={resumen.fracciones} />
              <Cifra etiqueta="Medidas sin precio" valor={medidasSinPrecio} alerta={medidasSinPrecio > 0} />
            </dl>
          )}

          {resumen.sinFoto.length > 0 && (
            <Falta
              icono={ImageOff}
              titulo={`${resumen.sinFoto.length} sin foto`}
              detalle="Salen con una tarjeta con el nombre. Cargales una foto."
              items={resumen.sinFoto.map((p) => ({ clave: p.slug, texto: p.nombre, href: `/admin/productos?buscar=${encodeURIComponent(p.nombre)}` }))}
            />
          )}
          {resumen.sinPrecio.length > 0 && (
            <Falta
              icono={AlertTriangle}
              titulo={`${medidasSinPrecio} ${medidasSinPrecio === 1 ? "medida" : "medidas"} sin precio`}
              detalle="No salen en el catálogo hasta que tengan precio."
              items={resumen.sinPrecio.map((p) => ({
                clave: p.slug,
                texto: `${p.nombre}${p.medidas.filter(Boolean).length ? ` · ${p.medidas.filter(Boolean).join(", ")}` : ""}`,
                href: `/admin/precios?buscar=${encodeURIComponent(p.nombre)}`,
              }))}
            />
          )}
        </div>
      </section>

      {/* 2. El documento */}
      <section aria-labelledby="t-documento" className="space-y-4">
        <Titulo id="t-documento" n={2} icono={FileText}>
          El documento para el agente
        </Titulo>
        <div className="tarjeta flex flex-col gap-4 p-5 sm:flex-row sm:items-center">
          <p className="flex-1 text-base text-texto-2">
            Reglas de venta, preguntas frecuentes, enlaces y la lista de precios de hoy. Bajalo de nuevo cuando cambien los precios.
          </p>
          <div className="flex flex-wrap gap-3">
            <a href="/admin/agente-meta/documento" className={boton({ tono: "principal", tamano: "grande" })} download>
              <FileDown className="h-5 w-5" aria-hidden="true" />
              Bajar PDF
            </a>
            <a href="/admin/agente-meta/documento?formato=txt" className={boton({ tono: "secundario", tamano: "grande" })} download>
              En texto
            </a>
          </div>
        </div>
      </section>

      {/* 3. Conectarlo */}
      <section aria-labelledby="t-pasos" className="space-y-4">
        <Titulo id="t-pasos" n={3} icono={Smartphone}>
          Conectarlo en la app
        </Titulo>
        <ol className="grid gap-3 md:grid-cols-2">
          {[
            ["En Commerce Manager", "Catálogo › Fuentes de datos › Feed de datos › Carga programada. Pegá el enlace del catálogo, cada hora o por día, moneda ARS."],
            ["En la app WhatsApp Business", "Herramientas › Meta Business Agent. Entrá con la cuenta de Meta de la maderera y tocá Confirmar."],
            ["Entrenalo", "Sumá el sitio y el catálogo, y subí el documento del paso 2."],
            ["Probalo y activalo", "Hacele las preguntas de siempre. Cuando conteste bien, activalo desde Herramientas."],
          ].map(([titulo, detalle], i) => (
            <li key={titulo} className="tarjeta flex gap-4 p-5">
              <span aria-hidden="true" className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-accion text-lg font-bold text-white">
                {i + 1}
              </span>
              <div className="min-w-0">
                <p className="text-lg font-semibold">{titulo}</p>
                <p className="mt-0.5 text-base text-texto-2">{detalle}</p>
              </div>
            </li>
          ))}
        </ol>
      </section>

      {/* Enlaces */}
      <section aria-labelledby="t-enlaces" className="space-y-4">
        <Titulo id="t-enlaces" icono={Link2}>
          Enlaces que puede mandar
        </Titulo>
        <ul className="tarjeta divide-y divide-linea">
          {enlaces.map((e) => (
            <li key={e.url} className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:gap-4 sm:px-5">
              <div className="min-w-0 flex-1">
                <p className="text-lg font-semibold">{e.titulo}</p>
                <p className="break-all font-mono text-base text-texto-2">{e.url}</p>
              </div>
              <Copiar texto={e.url} />
            </li>
          ))}
        </ul>
      </section>

      {/* WhatsApp del panel */}
      <section aria-labelledby="t-bandeja" className="space-y-4">
        <Titulo id="t-bandeja" icono={MessageCircle}>
          WhatsApp del panel
        </Titulo>
        <div className="tarjeta space-y-3 p-5">
          <InterruptorDeBandeja mostrar={bandeja} />
          <p className="text-base text-texto-2">
            Con el número en la app, la bandeja no recibe mensajes. Prendela si el número vuelve a conectarse al panel.{" "}
            {bot ? (
              <Link href="/admin/whatsapp/configuracion" className="font-semibold text-acento-texto underline underline-offset-4">
                El bot propio está prendido: apagalo
              </Link>
            ) : (
              "El bot propio está apagado."
            )}
          </p>
        </div>
      </section>
    </div>
  );
}

function Titulo({ id, n, icono: Icono, children }: { id: string; n?: number; icono: typeof FileText; children: React.ReactNode }) {
  return (
    <h2 id={id} className="flex items-center gap-2.5 titulo-seccion">
      <Icono className="h-6 w-6 shrink-0 text-acento-texto" aria-hidden="true" />
      {n ? <span className="sr-only">Paso {n}: </span> : null}
      {children}
    </h2>
  );
}

function Cifra({ etiqueta, valor, alerta = false }: { etiqueta: string; valor: number; alerta?: boolean }) {
  return (
    <div className="rounded-xl bg-hundida/60 p-4">
      <dt className="text-base text-texto-2">{etiqueta}</dt>
      <dd className={`tabular mt-1 text-3xl font-bold ${alerta ? "text-acento-texto" : ""}`}>{valor.toLocaleString("es-AR")}</dd>
    </div>
  );
}

function Falta({
  icono: Icono,
  titulo,
  detalle,
  items,
}: {
  icono: typeof FileText;
  titulo: string;
  detalle: string;
  items: { clave: string; texto: string; href: string }[];
}) {
  return (
    <details className="group rounded-xl bg-hundida/60">
      <summary className="flex min-h-14 cursor-pointer list-none items-center gap-3 px-4 py-3 [&::-webkit-details-marker]:hidden">
        <Icono className="h-5 w-5 shrink-0 text-acento-texto" aria-hidden="true" />
        <span className="min-w-0 flex-1">
          <span className="block text-lg font-semibold">{titulo}</span>
          <span className="block text-base text-texto-2">{detalle}</span>
        </span>
        <ChevronDown className="h-5 w-5 shrink-0 text-texto-3 transition-transform group-open:rotate-180" aria-hidden="true" />
      </summary>
      <ul className="divide-y divide-linea border-t border-linea">
        {items.map((i) => (
          <li key={i.clave}>
            <Link href={i.href} className="flex min-h-12 items-center px-4 py-2 text-base hover:bg-muted hover:underline">
              {i.texto}
            </Link>
          </li>
        ))}
      </ul>
    </details>
  );
}
