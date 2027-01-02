/**
 * Los enlaces que el agente de IA de Meta le puede mandar a un cliente por
 * WhatsApp, con para qué sirve cada uno. Salen en la pantalla Agente de Meta
 * (para copiarlos en sus instrucciones), en el documento y en `/llms.txt`.
 *
 * Con la tienda apagada no hay carrito: el presupuesto se pide en la misma
 * charla de WhatsApp, así que ese enlace no se ofrece.
 */

export interface EnlaceParaElAgente {
  titulo: string;
  url: string;
  para: string;
}

export function enlacesParaElAgente(sitio: string, tiendaActiva: boolean): EnlaceParaElAgente[] {
  return [
    { titulo: "Catálogo", url: `${sitio}/catalogo`, para: "ver productos, medidas y precios" },
    ...(tiendaActiva
      ? [{ titulo: "Pedir presupuesto", url: `${sitio}/carrito`, para: "armar el pedido y pedir el presupuesto o pagar" }]
      : []),
    { titulo: "Pedir un corte", url: `${sitio}/corte`, para: "cargar las piezas, ver el plano y bajar el presupuesto del corte en PDF" },
    { titulo: "Seguir un pedido", url: `${sitio}/mi-cuenta/pedidos`, para: "ver en qué está un pedido (o el enlace que llega al confirmar)" },
    { titulo: "Sucursales", url: `${sitio}/sucursales`, para: "dirección, horario, teléfono y cómo llegar" },
    { titulo: "Preguntas frecuentes", url: `${sitio}/preguntas-frecuentes`, para: "pagos, envíos, fracciones, cortes y canto" },
    { titulo: "Cuenta profesional", url: `${sitio}/profesionales`, para: tiendaActiva ? "lista propia, cuenta corriente y presupuestos para la obra" : "cuenta corriente y presupuestos para la obra" },
    { titulo: "Moldava", url: `${sitio}/moldava`, para: "la línea propia de molduras y su catálogo" },
  ];
}
