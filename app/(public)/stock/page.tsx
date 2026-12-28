import { Suspense } from "react";
import { Building2, Warehouse } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { FiltrosStock } from "@/components/catalogo/filtros-stock";
import { listarCategorias, listarProductosPublicos, type ProductoListado } from "@/lib/dal/catalog";
import type { StockLevel } from "@/lib/stock-level";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { migasJsonLd } from "@/lib/seo";
import { redirect } from "next/navigation";
import { tienda } from "@/lib/dal/contenido";
import { textos } from "@/lib/sitio/textos";
import { CATALOGO, DISPONIBILIDAD, STOCK, rellenar, resolver, type TextosDe } from "@/lib/sitio/editables/catalogo";
import { medidasEnMetros } from "@/lib/formato";

type TextosDelStock = TextosDe<typeof STOCK>;

interface Params {
  cat?: string;
  buscar?: string;
}

const estilo: Record<StockLevel, { clase: string; texto: keyof typeof DISPONIBILIDAD }> = {
  // Tintas un punto más oscuras que el fondo de su color: con las de antes
  // el texto no llegaba a 4,5:1 sobre su propia insignia.
  //
  // Las mismas tres palabras que la ficha: «Stock limitado» y «Poco stock»
  // no se distinguían y la ficha decía «Hay / Quedan pocas» (M3S3-046).
  //
  // Las palabras se editan en el panel (Catálogo › Disponibilidad).
  alto: { clase: "bg-brand-green/15 text-verde-whatsapp", texto: "hay" },
  medio: { clase: "bg-brand-green/15 text-verde-whatsapp", texto: "hay" },
  bajo: { clase: "estado-espera bg-[var(--estado-fondo)] text-[var(--estado-tinta)]", texto: "pocas" },
  "sin-stock": { clase: "bg-muted text-muted-foreground", texto: "sinStock" },
};

function StockBadge({ level, textos }: { level: StockLevel; textos: TextosDe<typeof DISPONIBILIDAD> }) {
  const { clase, texto } = estilo[level];
  return (
    <span className={`rounded-full px-2.5 py-1 text-xs font-medium ${clase}`}>
      {textos[texto]}
    </span>
  );
}

export default async function StockPage({
  searchParams,
}: {
  searchParams: Promise<Params>;
}) {
  const params = await searchParams;
  // El stock todavía no está cargado: la página diría «sin stock» de todo.
  if (!(await tienda()).stockVisible) redirect("/catalogo");
  const tx = await textos();
  const t = resolver(tx.t, STOCK);

  return (
    <div className="min-h-screen">
      <DatosEstructurados
        datos={migasJsonLd([
          { nombre: tx.t(CATALOGO.migaInicio.clave), ruta: "/" },
          { nombre: t.miga, ruta: "/stock" },
        ])}
      />
      <div className="bg-brand-gray text-white py-12">
        <div className="contenedor">
          <div className="flex items-center gap-3 mb-2">
            <Warehouse className="h-8 w-8 text-brand-orange" />
            <h1 className="text-3xl font-bold">{t.titulo}</h1>
          </div>
        </div>
      </div>

      <div className="contenedor py-8">
        <Suspense fallback={<Skeleton className="h-24 w-full" />}>
          <Resumen t={t} />
        </Suspense>

        <Suspense fallback={<Skeleton className="mb-6 h-10 w-full" />}>
          <Filtros params={params} t={t} />
        </Suspense>

        <Suspense
          key={`${params.cat}-${params.buscar}`}
          fallback={<Skeleton className="h-96 w-full" />}
        >
          <Tabla params={params} t={t} disponibilidad={resolver(tx.t, DISPONIBILIDAD)} />
        </Suspense>
      </div>
    </div>
  );
}

/*
 * Esta pantalla **no muestra un solo precio**, y eso la cambia entera.
 *
 * Usaba `listarProductos`, que resuelve la lista de la sesión para saber qué
 * precio corresponde: eso obliga a armar la página en cada visita y a consultar
 * la base cada vez, para después no mostrar ningún precio. Con
 * `listarProductosPublicos` el resultado es el mismo para todo el mundo —lo
 * único que se ve es disponibilidad— y se sirve del caché compartido.
 *
 * De paso deja de pesar que el resumen y la tabla pidan el catálogo por
 * separado: sin filtros, las dos llamadas caen en la misma entrada de caché.
 * Y sin fotos ni descripción, que esta pantalla no muestra: el aviso del
 * stock (migración 00169) rearma esta entrada cada vez que se vende algo,
 * y armar las dos mil tarjetas enteras para contarlas era lo caro.
 */
async function Resumen({ t }: { t: TextosDelStock }) {
  const productos = await listarProductosPublicos({ sinFotos: true });
  // Las sucursales activas, en el orden de `branches`: todos los productos
  // traen la misma lista (hallazgo 35).
  const sucursales = productos[0]?.stock ?? [];
  const hay = (p: ProductoListado, slug: string) =>
    p.stock.some((s) => s.sucursal === slug && s.nivel !== "sin-stock");

  const tarjetas = [
    { label: t.total, value: productos.length },
    ...(sucursales.length > 1
      ? [
          {
            label: sucursales.length === 2 ? t.enAmbas : t.enTodas,
            value: productos.filter((p) => sucursales.every((s) => hay(p, s.sucursal))).length,
          },
        ]
      : []),
    ...sucursales.map((s) => ({
      label: rellenar(sucursales.length > 1 ? t.solo : t.en, { sucursal: s.nombre }),
      value: productos.filter(
        (p) => hay(p, s.sucursal) && sucursales.every((o) => o.sucursal === s.sucursal || !hay(p, o.sucursal)),
      ).length,
    })),
  ];

  return (
    <div className="mb-8 grid grid-cols-2 gap-4 md:grid-cols-[repeat(auto-fit,minmax(10rem,1fr))]">
      {tarjetas.map((t) => (
        <Card key={t.label}>
          <CardContent className="p-4 text-center">
            <p className="text-2xl font-bold text-foreground">{t.value}</p>
            <p className="text-xs text-muted-foreground">{t.label}</p>
          </CardContent>
        </Card>
      ))}
    </div>
  );
}

async function Filtros({ params, t }: { params: Params; t: TextosDelStock }) {
  const categorias = await listarCategorias();
  return (
    <FiltrosStock
      categorias={categorias.map((c) => ({ slug: c.slug, name: c.name }))}
      categoriaActual={params.cat ?? "todos"}
      busquedaActual={params.buscar ?? ""}
      buscar={t.buscar}
      todas={t.todasLasCategorias}
    />
  );
}

async function Tabla({
  params,
  t,
  disponibilidad,
}: {
  params: Params;
  t: TextosDelStock;
  disponibilidad: TextosDe<typeof DISPONIBILIDAD>;
}) {
  const productos = await listarProductosPublicos({
    categoria: params.cat,
    busqueda: params.buscar,
    sinFotos: true,
  });

  if (productos.length === 0) {
    return (
      <Card>
        <CardContent className="p-12 text-center text-sm text-muted-foreground">{t.vacio}</CardContent>
      </Card>
    );
  }

  const sucursales = productos[0]!.stock;

  return (
    <Card>
      <CardContent className="p-0">
        {/* En el teléfono, una tarjeta por producto con la disponibilidad de
            cada sucursal abajo: la tabla medía 556 px y lo que se vino a
            mirar quedaba tapado a la derecha (mes simulado, M2S4-029). La
            categoría ya está en el filtro. */}
        <ul className="divide-y sm:hidden">
          {productos.map((producto) => (
            <li key={producto.id} className="px-4 py-3">
              <p className="text-base font-medium">{producto.name}</p>
              {producto.labels[0] && <p className="text-sm text-muted-foreground">{medidasEnMetros(producto.labels[0])}</p>}
              {/* Una sucursal por renglón, alineadas: en fila, la de la
                  derecha quedaba abajo del WhatsApp flotante (mes 23). */}
              <dl className="mt-2 grid grid-cols-[auto_auto] items-center justify-start gap-x-3 gap-y-1.5 text-sm">
                {producto.stock.map((s) => (
                  <div key={s.sucursal} className="contents">
                    <dt className="text-texto-2">{s.nombre}</dt>
                    <dd>
                      <StockBadge level={s.nivel} textos={disponibilidad} />
                    </dd>
                  </div>
                ))}
              </dl>
            </li>
          ))}
        </ul>
        <div tabIndex={0} role="region" aria-label={t.miga} className="hidden overflow-x-auto sm:block">
          <table className="w-full" data-tabla="fija">
            <thead>
              <tr className="border-b bg-muted/50">
                <th className="text-left p-4 text-sm font-semibold">{t.producto}</th>
                <th className="text-left p-4 text-sm font-semibold">{t.categoria}</th>
                {sucursales.map((s) => {
                  const Icono = s.sucursal === "aserradero" ? Warehouse : Building2;
                  return (
                    <th key={s.sucursal} className="text-center p-4 text-sm font-semibold">
                      <div className="flex items-center justify-center gap-1">
                        <Icono className="h-4 w-4" />
                        {s.nombre}
                      </div>
                    </th>
                  );
                })}
              </tr>
            </thead>
            <tbody>
              {productos.map((producto) => (
                <tr
                  key={producto.id}
                  className="border-b last:border-0 hover:bg-muted/30 transition-colors"
                >
                  <td className="p-4">
                    <p className="text-sm font-medium">{producto.name}</p>
                    {producto.labels[0] && (
                      <p className="text-xs text-muted-foreground">
                        {medidasEnMetros(producto.labels[0])}
                      </p>
                    )}
                  </td>
                  <td className="p-4">
                    <Badge variant="outline" className="text-xs">
                      {producto.categoryName}
                    </Badge>
                  </td>
                  {producto.stock.map((s) => (
                    <td key={s.sucursal} className="p-4">
                      <div className="flex justify-center">
                        <StockBadge level={s.nivel} textos={disponibilidad} />
                      </div>
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </CardContent>
    </Card>
  );
}
