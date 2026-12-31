"use server";

import { revalidatePath, updateTag } from "next/cache";
import { redirect } from "next/navigation";
import { avisarPedidoNuevo } from "@/lib/dal/existencia";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { enlaceDeSeguimiento } from "@/lib/seguimiento";
import { ETIQUETAS } from "@/lib/cache-publico";
import { ORDEN_DE_LOS_CAMPOS, type CampoDeLaCompra } from "@/lib/checkout/validar";
import { CAMPOS_DE_FACTURA } from "@/lib/checkout/factura";

/** Los campos de la factura que se le pasan a Go tal cual. */
const CAMPOS_QUE_VIAJAN = ["factura", ...CAMPOS_DE_FACTURA];

export interface EstadoDeCompra {
  error?: string;
  /**
   * El campo del error, si es de uno: se muestra al lado de ese campo (el
   * retiro en una sucursal sin stock, junto al selector; un correo mal
   * escrito, bajo el correo).
   */
  campo?: CampoDeLaCompra;
  /**
   * Lo tipeado, para volver a ponerlo: React vacía el formulario al terminar
   * la acción, y con el rechazo de la sucursal había que escribir todo de
   * nuevo (coherencia del 17/12/2026).
   */
  datos?: { nombre: string; telefono: string; email: string; direccion: string; notas: string };
  /** Cambia en cada intento: los campos se rehacen con lo tipeado (Base UI no deja cambiar el valor inicial). */
  intento?: number;
  /** Número del pedido creado, para la pantalla de confirmación. */
  numero?: string;
}

/**
 * Cierra la compra y crea el pedido.
 *
 * Lo hace Go (backend/internal/checkout, tanda 6) en una transacción: el
 * número, las líneas con los precios de la base (nunca del formulario), los
 * cortes recalculados y mandados al taller, el costo congelado, la deuda si
 * es a cuenta corriente, la mercadería reservada, el carrito desactivado y el acuse encolado (el
 * correo, el WhatsApp y la venta nueva al panel los manda su worker).
 * Con el mismo freno por IP y correo, y con el carrito bloqueado: dos clics
 * en «Confirmar» hacen un pedido.
 *
 * Acá queda lo que es de Next: invalidar el catálogo (la disponibilidad
 * cambió), avisar que el seguimiento existe y la redirección.
 */
export async function confirmarCompra(
  _previo: EstadoDeCompra,
  formData: FormData,
): Promise<EstadoDeCompra> {
  const r = await (await api()).POST("/api/v1/carrito/confirmar", {
    body: {
      nombre: formData.get("nombre"),
      email: formData.get("email"),
      telefono: formData.get("telefono"),
      entrega: formData.get("entrega"),
      sucursalId: (formData.get("sucursalId") as string) || undefined,
      zonaId: (formData.get("zonaId") as string) || undefined,
      direccion: (formData.get("direccion") as string) || undefined,
      medioPago: formData.get("medioPago"),
      notas: (formData.get("notas") as string) || undefined,
      totalVisto: (formData.get("totalVisto") as string) || undefined,
      // La factura (lib/checkout/factura.ts): sin «factura», el formulario
      // de antes del 29/12 sigue andando como consumidor final.
      ...Object.fromEntries(
        CAMPOS_QUE_VIAJAN.filter((k) => formData.has(k)).map((k) => [k, String(formData.get(k) ?? "").slice(0, 200)]),
      ),
    },
  });
  if (!r.data) {
    const problema = r.error as Problema | undefined;
    // Con los precios del momento: si subió uno, la pantalla tiene que
    // mostrar el total nuevo antes de volver a confirmar.
    revalidatePath("/carrito/confirmar");
    const campo = (k: string) => String(formData.get(k) ?? "").slice(0, 400);
    const datos = {
      nombre: campo("nombre"),
      telefono: campo("telefono"),
      email: campo("email"),
      direccion: campo("direccion"),
      notas: campo("notas"),
    };
    const intento = Date.now();
    const conError = ORDEN_DE_LOS_CAMPOS.find((c) => problema?.errores?.[c]);
    if (conError) return { error: problema!.errores![conError], campo: conError, datos, intento };
    return { error: mensajeDe(problema, "Revisá los datos."), datos, intento };
  }

  const { numero, token } = r.data;

  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/carrito");
  revalidatePath("/admin/pedidos");
  // El seguimiento al que se va a redirigir tiene que existir aunque alguien
  // haya pedido ese número antes de que lo hubiera (ver `avisarPedidoNuevo`).
  avisarPedidoNuevo(numero);

  // El token va en la URL: el número no autoriza nada.
  redirect(enlaceDeSeguimiento(numero, token));
}

/** Saca del presupuesto los productos que todavía no tienen precio cargado. */
export async function quitarLosQueSeCotizan(): Promise<void> {
  await (await api()).POST("/api/v1/carrito/sin-precio");
  revalidatePath("/carrito/confirmar");
  revalidatePath("/carrito");
}
