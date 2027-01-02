import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaffRole } from "@/lib/dal/session";
import { ajustesDelPanel } from "@/lib/dal/contenido";
import { valorDeRegla, type ReglaPendiente } from "@/lib/reglas";
import { Regla } from "./regla";
import type { ClaveDeRegla } from "./actions";

import { boton } from "@/components/ui/boton";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata = { title: "Reglas del negocio" };

type Pregunta = {
  clave: ClaveDeRegla;
  pregunta: string;
  opciones: { valor: string; texto: string }[];
};

/**
 * Las reglas que decide el dueño (o el contador) y no el sistema: 00104,
 * 00141 y las que esperan respuesta (00290). Cada una arranca como
 * funcionaba antes de existir, la cambia solo el admin y el cambio queda en
 * la bitácora.
 */
const SECCIONES: { titulo: string; reglas: Pregunta[] }[] = [
  {
    titulo: "Ganancia del mes",
    reglas: [
      {
        clave: "venta_reconocida",
        pregunta: "Una venta cuenta…",
        opciones: [
          { valor: "entregar_o_facturar", texto: "Al entregar o facturar" },
          { valor: "tomar", texto: "Al tomar el pedido" },
          { valor: "entregar", texto: "Al entregar" },
          { valor: "facturar", texto: "Al facturar" },
        ],
      },
      {
        clave: "ganancia_gastos",
        pregunta: "Los gastos, ¿con IVA o sin IVA?",
        opciones: [
          { valor: "con_iva", texto: "Con el IVA que no da crédito" },
          { valor: "sin_iva", texto: "Sin ningún IVA" },
        ],
      },
      // «¿Se resta de las ventas el descuento?» se retiró el 31/12/2026:
      // lo vendido es siempre lo cobrado, como en la factura (con «No», el
      // mostrador y la tienda ya lo restaban y el presupuesto no).
    ],
  },
  {
    titulo: "Cobros y asientos",
    reglas: [
      {
        clave: "cobro_antes_de_facturar",
        pregunta: "Lo cobrado antes de facturar",
        opciones: [
          { valor: "circuito_b", texto: "Al circuito sin factura" },
          { valor: "anticipos", texto: "A Anticipos, y se imputa al facturar" },
        ],
      },
      {
        clave: "excedente_cuenta_corriente",
        pregunta: "Lo que sobra de un cobro a cuenta",
        opciones: [
          { valor: "circuito_b", texto: "Al circuito sin factura" },
          { valor: "anticipos", texto: "A Anticipos, y se imputa al facturar" },
        ],
      },
      {
        clave: "asiento_sin_cae",
        pregunta: "El cobro de una factura sin CAE, hasta el CAE",
        opciones: [
          { valor: "al_cae", texto: "En Anticipos de clientes" },
          { valor: "transitoria", texto: "En una cuenta transitoria" },
        ],
      },
      {
        clave: "endoso_espera_cae",
        pregunta: "El cheque de una factura sin CAE se endosa",
        opciones: [
          { valor: "si", texto: "Sí, como uno con factura" },
          { valor: "al_cae", texto: "Recién con el CAE" },
        ],
      },
      {
        clave: "deuda_sin_comprobante",
        pregunta: "La deuda cargada a mano en la cuenta",
        opciones: [
          { valor: "circuito_b", texto: "Al circuito sin factura" },
          { valor: "saldo_inicial", texto: "Al estudio, contra Saldos iniciales" },
        ],
      },
      {
        clave: "deposito_de_efectivo",
        pregunta: "El efectivo que va al banco sale de",
        opciones: [
          { valor: "estudio", texto: "La Caja del estudio" },
          { valor: "lo_que_hay", texto: "La del estudio hasta lo que tiene; el resto, del circuito sin factura" },
        ],
      },
    ],
  },
  {
    titulo: "Facturación",
    reglas: [
      {
        clave: "factura_al_monotributista",
        pregunta: "Al monotributista se le hace",
        opciones: [
          { valor: "a", texto: "Factura A" },
          { valor: "b", texto: "Factura B" },
        ],
      },
      {
        clave: "etiqueta_del_circuito",
        pregunta: "El circuito sin factura se llama",
        opciones: [
          { valor: "b", texto: "B" },
          { valor: "sin_factura", texto: "Sin factura" },
          { valor: "interno", texto: "Interno" },
        ],
      },
    ],
  },
  {
    titulo: "Mostrador",
    reglas: [
      {
        clave: "descuento_sin_autorizacion_pct",
        pregunta: "Descuento sin autorización",
        opciones: [
          { valor: "0", texto: "Ninguno" },
          { valor: "5", texto: "Hasta 5 %" },
          { valor: "10", texto: "Hasta 10 %" },
        ],
      },
      {
        clave: "contado_por_lista",
        pregunta: "La lista que pide contado, ¿cuándo?",
        opciones: [
          { valor: "con_ventaja", texto: "Si da mejor precio" },
          { valor: "siempre", texto: "Siempre" },
        ],
      },
      {
        clave: "descuento_con_escala",
        pregunta: "Un descuento tipeado y el de la forma de pago",
        opciones: [
          { valor: "reemplaza", texto: "Vale el tipeado" },
          { valor: "suma", texto: "Se suman" },
        ],
      },
      {
        clave: "redondeo_efectivo",
        pregunta: "El total en efectivo, ¿con centavos?",
        opciones: [
          { valor: "no", texto: "Con centavos" },
          { valor: "al_peso", texto: "Al peso, a favor del cliente" },
        ],
      },
      {
        clave: "lote_y_cupon",
        pregunta: "Lote y cupón de la tarjeta",
        opciones: [
          { valor: "obligatorio", texto: "Obligatorios" },
          { valor: "opcional", texto: "Opcionales" },
        ],
      },
      {
        clave: "entregar_sin_cobrar",
        pregunta: "Entregar sin cobrar, ¿quién pide el PIN?",
        opciones: [
          { valor: "deposito", texto: "Solo el depósito" },
          { valor: "fuera_de_la_cuenta", texto: "También quien vende, fuera de la cuenta corriente" },
        ],
      },
      {
        clave: "despacho_contra_entrega",
        pregunta: "El envío que se cobra en efectivo en la puerta",
        opciones: [
          { valor: "con_pin", texto: "Sale con el PIN de un admin" },
          { valor: "sin_pin", texto: "Sale sin PIN y queda a cobrar" },
        ],
      },
      {
        clave: "presupuesto_del_pedido_cancelado",
        pregunta: "El presupuesto de un pedido cancelado",
        opciones: [
          { valor: "queda_aceptado", texto: "Queda aceptado, para pasarlo de nuevo" },
          { valor: "se_rechaza", texto: "Se cierra con el motivo" },
        ],
      },
      {
        clave: "flete_sin_cotizar",
        pregunta: "El envío con el flete sin cotizar",
        opciones: [
          { valor: "avisa", texto: "Sale, avisando antes" },
          { valor: "frena", texto: "No sale hasta cotizarlo o marcarlo sin cargo" },
        ],
      },
      {
        clave: "retencion_en_el_cobro",
        pregunta: "La retención que trae el cliente con el pago, ¿quién la carga en el cobro?",
        opciones: [
          { valor: "admin", texto: "Solo un admin" },
          { valor: "quien_cobra", texto: "Quien cobra" },
        ],
      },
      {
        clave: "firma_sin_pin",
        pregunta: "Sin ningún PIN cargado, ¿firma la contraseña de un admin?",
        opciones: [
          { valor: "contrasena", texto: "Sí" },
          { valor: "solo_pin", texto: "No, solo el PIN" },
        ],
      },
    ],
  },
  {
    // La del flete estaba también en «Mostrador», y las dos copias no se
    // enteraban de lo que guardaba la otra (recorrido, M4-051).
    titulo: "Descuento por medio de pago",
    reglas: [
      {
        clave: "descuento_al_flete",
        pregunta: "¿Alcanza al flete?",
        opciones: [
          { valor: "no", texto: "No" },
          { valor: "si", texto: "Sí" },
        ],
      },
      {
        clave: "escala_con_lista",
        pregunta: "En la tienda, ¿se suma al precio de profesional?",
        opciones: [
          { valor: "si", texto: "Sí" },
          { valor: "no", texto: "No, ese precio ya es de contado" },
        ],
      },
    ],
  },
  {
    titulo: "Cortes",
    reglas: [
      {
        clave: "precios_de_corte_sin_tienda",
        pregunta: "Con la tienda apagada, la calculadora de cortes muestra precios",
        opciones: [
          { valor: "si", texto: "Sí" },
          { valor: "no", texto: "No" },
        ],
      },
      {
        clave: "corte_chico_stock",
        pregunta: "La placa de la casa de un corte de menos de media placa, en el stock",
        opciones: [
          { valor: "no_mueve", texto: "Sigue contada" },
          { valor: "descuenta", texto: "Sale al terminar el corte" },
        ],
      },
      {
        clave: "listo_con_el_corte",
        pregunta: "Con el último corte terminado, pasa solo a «Listo»",
        opciones: [
          { valor: "mostrador", texto: "La venta del mostrador" },
          { valor: "todos", texto: "Cualquier pedido" },
        ],
      },
      {
        // 2/1/2027: con esto se estima qué día sale cada corte; con
        // historial se mezcla con lo que de verdad se cortó.
        clave: "horas_de_corte",
        pregunta: "Horas de máquina en un día completo del aserradero",
        opciones: [
          { valor: "3", texto: "3 h" },
          { valor: "4", texto: "4 h" },
          { valor: "5", texto: "5 h" },
          { valor: "6", texto: "6 h" },
          { valor: "7", texto: "7 h" },
        ],
      },
      {
        clave: "sucursal_del_corte_suelto",
        pregunta: "Dónde se corta un corte suelto",
        opciones: [
          { valor: "primera", texto: "La primera sucursal, ya marcada" },
          { valor: "preguntar", texto: "Se elige siempre" },
        ],
      },
    ],
  },
  {
    titulo: "Productos",
    reglas: [
      {
        // La clienta (8/12/2026): gobierna junto la tabla de medidas de cada
        // producto, sus documentos, /documentacion y su enlace en el menú.
        clave: "ficha_tecnica",
        pregunta: "La ficha técnica en el sitio",
        opciones: [
          { valor: "no", texto: "No se muestra" },
          { valor: "si", texto: "Se muestra, con la documentación" },
        ],
      },
      {
        clave: "alta_de_producto",
        pregunta: "Un producto nuevo arranca",
        opciones: [
          { valor: "activo", texto: "Activo" },
          { valor: "inactivo", texto: "Inactivo, hasta prenderlo" },
        ],
      },
      {
        clave: "reponer_por_sucursal",
        pregunta: "«Para reponer» cuenta las sucursales",
        opciones: [
          { valor: "con_minimo", texto: "Con mínimo puesto" },
          { valor: "las_que_la_manejan", texto: "Con mínimo, que tienen o movieron esa medida" },
        ],
      },
      {
        clave: "redondeo_lista_proveedor",
        pregunta: "El precio que propone la lista del proveedor",
        opciones: [
          { valor: "centavos", texto: "Con centavos" },
          { valor: "peso", texto: "Al peso" },
          { valor: "decena", texto: "A la decena" },
          { valor: "centena", texto: "A la centena" },
        ],
      },
    ],
  },
  {
    titulo: "Mi cuenta",
    reglas: [
      {
        clave: "precios_profesional_sin_tienda",
        pregunta: "Con la tienda apagada, el profesional ve sus precios",
        opciones: [
          { valor: "no", texto: "No" },
          { valor: "si", texto: "Sí" },
        ],
      },
      {
        clave: "aceptar_presupuesto_pendiente",
        pregunta: "El cliente acepta un presupuesto que no se le envió",
        opciones: [
          { valor: "no", texto: "No" },
          { valor: "si", texto: "Sí" },
        ],
      },
      {
        clave: "datos_fiscales_del_cliente",
        pregunta: "CUIT, razón social y condición frente al IVA",
        opciones: [
          { valor: "hasta_facturar", texto: "Los cambia hasta su primera factura" },
          { valor: "ninguno", texto: "Los cambia solo la casa" },
        ],
      },
    ],
  },
  {
    titulo: "Compras",
    reglas: [
      {
        clave: "base_retencion_iva",
        pregunta: "La retención de IVA se calcula sobre…",
        opciones: [
          { valor: "neto", texto: "El neto, como Ganancias" },
          { valor: "total", texto: "El total con IVA" },
        ],
      },
      {
        clave: "retenciones_al_pagar",
        pregunta: "Al pagarle a un proveedor, arrancan tildadas",
        opciones: [
          { valor: "con_base", texto: "Las que ya le retuvieron este mes" },
          { valor: "las_que_corresponden", texto: "Las que le corresponden" },
        ],
      },
      {
        clave: "exportar_sicore",
        pregunta: "Las retenciones del mes también en TXT para SICORE",
        opciones: [
          { valor: "no", texto: "No, solo el CSV" },
          { valor: "si", texto: "Sí" },
        ],
      },
      {
        clave: "anular_compra_con_pagos",
        pregunta: "Al anular una factura de compra que ya se pagó…",
        opciones: [
          { valor: "a_cuenta", texto: "Los pagos quedan a cuenta del proveedor" },
          { valor: "bloquear", texto: "No se puede: primero se anulan los pagos" },
        ],
      },
      {
        clave: "cae_en_compras",
        pregunta: "La factura A de compra sin CAE",
        opciones: [
          { valor: "opcional", texto: "Entra igual" },
          { valor: "exigido", texto: "No entra sin CAE" },
        ],
      },
    ],
  },
];

/** Lo de arranque de las reglas viejas (00104 y 00141). */
const ARRANQUE: Record<string, string> = {
  ganancia_gastos: "con_iva",
  anular_compra_con_pagos: "a_cuenta",
  descuento_sin_autorizacion_pct: "5",
};

export default async function ReglasPage() {
  await requireStaffRole("admin");
  const ajustes = await ajustesDelPanel();
  const valor = (clave: ClaveDeRegla) =>
    clave in ARRANQUE ? ajustes[clave] || ARRANQUE[clave] : valorDeRegla(ajustes, clave as ReglaPendiente);

  const ancla = (titulo: string) =>
    titulo.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/\s+/g, "-");
  const total = SECCIONES.reduce((n, s) => n + s.reglas.length, 0);

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="Reglas del negocio" resumen={`${total} reglas`} />
      {/* Un índice: son cuarenta reglas en ocho grupos y la de Compras quedaba
          a seis pantallas de scroll (panel sin objeciones, 17/12/2026). */}
      <nav aria-label="Grupos de reglas" className="flex flex-wrap gap-2">
        {SECCIONES.map((s) => (
          <a
            key={s.titulo}
            href={`#${ancla(s.titulo)}`}
            className={boton({ tono: "secundario" })}
          >
            {s.titulo}
          </a>
        ))}
      </nav>
      {SECCIONES.map((s) => (
        <section key={s.titulo} id={ancla(s.titulo)} className="scroll-mt-20">
          <h2 className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">{s.titulo}</h2>
          <div className="tarjeta divide-y">
            {s.reglas.map((r) => (
              <Regla key={r.clave} clave={r.clave} pregunta={r.pregunta} valor={valor(r.clave)} opciones={r.opciones} />
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
