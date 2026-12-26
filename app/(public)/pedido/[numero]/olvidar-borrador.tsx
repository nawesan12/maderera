"use client";

import { useEffect } from "react";
import { olvidarBorrador } from "@/lib/checkout/borrador";

/** El pedido ya está hecho: lo tipeado en la compra no se ofrece otra vez. */
export function OlvidarBorrador() {
  useEffect(() => olvidarBorrador(), []);
  return null;
}
