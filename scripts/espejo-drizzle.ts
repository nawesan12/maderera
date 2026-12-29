/**
 * Compara el espejo drizzle (`lib/db/schema`) con una base migrada por goose.
 *
 * Desde la mudanza a Go las migraciones son las de `backend/db/migraciones` y
 * drizzle quedó solo para las semillas y un par de scripts. Nadie lo
 * regenera, así que cada columna nueva de goose lo dejaba atrás sin que
 * nada avisara: a la 00201 le faltaban más de sesenta. Este chequeo lo hace
 * visible: falla si una tabla espejada no tiene una columna de la base, si
 * el espejo nombra una que la base no tiene, o si aparece una tabla nueva
 * que no está ni en el espejo ni en `SOLO_EN_GO`.
 *
 * Uso, contra una base local migrada (`npm run db:migrate`):
 *   npm run db:espejo
 *
 * Mira nombres, no tipos: lo que rompe una semilla es la columna que falta o
 * sobra, y los tipos los fija goose.
 */
import { is } from "drizzle-orm";
import { toSnakeCase } from "drizzle-orm/casing";
import { getTableConfig, PgTable } from "drizzle-orm/pg-core";
import { Pool } from "pg";
import * as schema from "../lib/db/schema";

/**
 * Tablas que existen solo del lado de Go: ninguna semilla ni script del
 * frente las escribe. Si una semilla llega a necesitarla, se espeja y se
 * saca de acá.
 */
const SOLO_EN_GO = new Set([
  "goose_db_version",
  // El conector de Claude (01320): las apps, los códigos, las conexiones,
  // sus tokens y las vistas previas. Los escribe y los lee Go.
  "conector_clientes",
  "conector_codigos",
  "conector_conexiones",
  "conector_tokens",
  "conector_vistas_previas",
  // Las fotos desde Claude (01340): los lotes y los links para subir.
  "fotos_lotes",
  "fotos_enlaces",
  // Los avisos de vencimiento, los correos rebotados y las exportaciones:
  // los escribe y los lee Go.
  "avisos_de_vencimiento",
  "correos_rebotados",
  "exportaciones",
  // La vigía del worker (01070): cómo está cada servicio, los respaldos que
  // anota scripts/respaldo.sh y los despliegues de scripts/desplegar.sh.
  "servicios_del_sistema",
  "respaldos",
  "despliegues",
  // La autorización pedida a distancia desde el mostrador (01010): por Go.
  "autorizaciones_a_distancia",
  // Lo que vio Go de la venta que pidió una firma (01093): el pedido a
  // distancia sale de ahí.
  "ventas_por_autorizar",
  // Vacaciones y feriados (00752): los escribe el panel por Go.
  "cierres_del_local",
  // Los retazos que sobran de los cortes (00801): los escribe el panel por Go.
  "retazos",
  // El mantenimiento de las máquinas por metros cortados (00960): por Go.
  "mantenimientos",
  "mantenimientos_hechos",
  // La tercera tanda (00900–00902): ajustes con fecha, inventario por
  // sectores y listas de proveedor aplicadas, todo por Go.
  "ajustes_programados",
  "inventarios",
  "inventario_sectores",
  "inventario_conteos",
  "listas_proveedor_aplicadas",
  // Lo que el cliente pide cambiar o cancelar de un pedido (00820): solo Go.
  "pedido_solicitudes",
  // Las personas con acceso a la cuenta de un cliente (01040): solo Go.
  "customer_people",
  // Las fotos subidas en un alta que todavía no se guardó (00491).
  "fotos_pendientes",
  // Las fotos sacadas de un producto, que se recuperan treinta días (00840).
  "fotos_sacadas",
  "bases_de_retencion",
  // Lo que sale de la caja fuerte al banco (00350): lo escribe solo Go.
  "caja_fuerte_movimientos",

  "purchase_invoice_receipts",
  "supplier_payment_cheques",
  // Los ajustes que paga un pago y lo que cubría un pago anulado (00401).
  "supplier_payment_ajustes",
  "supplier_payment_anulado_items",
  // Lo que una nota de crédito le devuelve al proveedor (00403).
  "purchase_return_items",
  "cheque_estados",
  "consultas_corte",
  "consultas_corte_grupos",
  "correo_hilos",
  "correo_notas",
  "correo_plantillas",
  "correo_seguimientos",
  "devolucion_items",
  "devoluciones",
  "fotos_biblioteca_descartadas",
  "invoices_dadas_de_baja",
  // El candado del cierre del mes (00221): lo leen y escriben Go y los triggers.
  "meses_cerrados",
  // La cuenta de Mercado Pago conectada por OAuth (00476), con los tokens
  // cifrados: ninguna semilla la escribe.
  "mercadopago_conexion",
  "padron_iibb",
  // Quien bajó el catálogo de Moldava (00472) y las semanas ya reportadas
  // (00480): los escribe solo Go.
  "pedidos_del_catalogo",
  // Las visitas y búsquedas del sitio, contadas por día, y las consultas
  // que llegan desde el sitio (00920): solo Go.
  "visitas_por_dia",
  "paginas_por_dia",
  "origenes_por_dia",
  "busquedas_por_dia",
  "consultas_web",
  "reportes_del_catalogo",
  "padron_iibb_importaciones",
  "payment_refunds",
  // Copia de respaldo que dejó la 00150 al normalizar los rubros.
  "product_images_rubro_00150",
  "receipt_refunds",
  // El saldo del banco que se carga desde el inicio (00450): solo Go.
  "saldos_de_banco",
  // Los traslados entre sucursales (00270): los escribe solo Go.
  "stock_traslado_items",
  "stock_traslados",
  "technical_document_targets",
  // Los asientos de un mes cerrado, congelados (00471): solo Go.
  "asientos_congelados",
  // Lo acumulado de la historia hasta un mes cerrado (01171): un atajo del
  // cierre, solo Go.
  "saldos_de_apertura",
  // El paquete de un mes cerrado y la revisión de lo cerrado contra lo
  // recalculado (01290): solo Go.
  "paquetes_congelados",
  "revision_de_cerrados",
  // La hoja de ruta del reparto (00470): viajes y sus paradas, solo Go.
  "viajes_de_reparto",
  "paradas_de_reparto",
  // Nosotros editable (00570) y los textos del sitio (00580): los escribe
  // el panel por la API de Go; ninguna semilla los toca.
  "paginas_del_sitio",
  "fotos_de_pagina",
  "marcas_partners",
  "textos_del_sitio",
  // El faltante desde el pedido (01220): lo anota el depósito y lo resuelve
  // la entrada de mercadería, todo por Go.
  "pedido_faltantes",
  // Cada vez que el bot pasa una charla a una persona (01240): la escribe y
  // la lee Go (el bot, la bandeja y el resumen del bot).
  "whatsapp_derivaciones",
]);

function espejo(): Map<string, Set<string>> {
  const tablas = new Map<string, Set<string>>();
  for (const valor of Object.values(schema)) {
    if (!is(valor, PgTable)) continue;
    const config = getTableConfig(valor);
    tablas.set(
      config.name,
      new Set(
        config.columns.map((c) => (c.keyAsName ? toSnakeCase(c.name) : c.name)),
      ),
    );
  }
  return tablas;
}

async function base(pool: Pool): Promise<Map<string, Set<string>>> {
  const { rows } = await pool.query<{ tabla: string; columna: string }>(
    `SELECT table_name AS tabla, column_name AS columna
       FROM information_schema.columns
      WHERE table_schema = 'public'`,
  );
  const tablas = new Map<string, Set<string>>();
  for (const { tabla, columna } of rows) {
    if (!tablas.has(tabla)) tablas.set(tabla, new Set());
    tablas.get(tabla)!.add(columna);
  }
  return tablas;
}

async function main() {
  if (!process.env.DATABASE_URL) {
    console.error("Falta DATABASE_URL (una base local migrada).");
    process.exit(2);
  }
  const pool = new Pool({ connectionString: process.env.DATABASE_URL });
  const enBase = await base(pool);
  await pool.end();
  const enEspejo = espejo();

  const problemas: string[] = [];
  for (const [tabla, columnas] of enBase) {
    const espejadas = enEspejo.get(tabla);
    if (!espejadas) {
      if (!SOLO_EN_GO.has(tabla)) {
        problemas.push(`${tabla}: tabla nueva, ni espejada ni en SOLO_EN_GO`);
      }
      continue;
    }
    for (const c of columnas) {
      if (!espejadas.has(c)) problemas.push(`${tabla}.${c}: falta en el espejo`);
    }
    for (const c of espejadas) {
      if (!columnas.has(c)) problemas.push(`${tabla}.${c}: el espejo la tiene y la base no`);
    }
  }
  for (const tabla of enEspejo.keys()) {
    if (!enBase.has(tabla)) problemas.push(`${tabla}: espejada y la base no la tiene`);
  }
  for (const tabla of SOLO_EN_GO) {
    if (enEspejo.has(tabla)) problemas.push(`${tabla}: espejada y también en SOLO_EN_GO`);
  }

  if (problemas.length) {
    console.error(`El espejo drizzle no coincide con la base (${problemas.length}):`);
    for (const p of problemas.sort()) console.error(`  ${p}`);
    process.exit(1);
  }
  console.log(
    `El espejo coincide: ${enEspejo.size} tablas espejadas, ${SOLO_EN_GO.size} solo en Go.`,
  );
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
