"use client";

import { useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { editarPrecio } from "./actions";
import { Confirmar } from "@/components/admin/confirmar";
import { precioTipeado, textoParaEditar } from "@/lib/precios/editar";
import { formatearMonto } from "@/lib/formato";

/**
 * Precio editable en la propia tabla.
 *
 * Se edita donde se lee: abrir una ficha para cambiar un número, cuando hay
 * cuarenta por revisar, es lo que hace que nadie mantenga la lista al día.
 * Enter guarda, Escape cancela.
 */
export function PrecioEditable({
  variantId,
  priceListId,
  valor,
  rotulo,
  tactil = false,
}: {
  variantId: string;
  priceListId: string;
  valor: string;
  /** De qué lista es («Lista», «Profesional»): va en lo que lee el lector de pantalla. */
  rotulo?: string;
  /**
   * En el teléfono se toca con el dedo: 44 px de alto como mínimo, o se
   * abre el precio de al lado. Un precio mal cargado es plata perdida.
   */
  tactil?: boolean;
}) {
  const router = useRouter();
  const [editando, setEditando] = useState(false);
  const [texto, setTexto] = useState(() => textoParaEditar(valor));
  /*
   * Enter guardaba y, al deshabilitarse el campo, el blur guardaba otra vez:
   * dos avisos. Y hasta que volvía la página se veía el precio viejo
   * (manual, 28/11/2026): el nuevo se muestra apenas se guarda.
   */
  const guardandoYa = useRef(false);
  const [recienGuardado, setRecienGuardado] = useState<{ de: string; a: number } | null>(null);
  const mostrado = recienGuardado && recienGuardado.de === valor ? String(recienGuardado.a) : valor;
  const [guardando, startTransition] = useTransition();
  /** Un cero de más o de menos: lo que contestó Go, y el precio que espera el sí (casos, 39). */
  const [pregunta, setPregunta] = useState<{ nuevo: number; texto: string } | null>(null);

  // Con sus centavos si los tiene: «$ 85.401» en la lista y «$ 85.400,50»
  // en el mostrador y en la ficha eran dos precios para la misma placa.
  const formateado = formatearMonto(Number(mostrado));

  function guardar() {
    if (guardandoYa.current) return;
    const nuevo = precioTipeado(texto, valor);

    if (nuevo === null) {
      setEditando(false);
      return;
    }

    if (Number.isNaN(nuevo)) {
      toast.error("Ese precio no es válido: escribí solo el número, por ejemplo 12500.");
      setTexto(textoParaEditar(valor));
      setEditando(false);
      return;
    }

    mandar(nuevo, false);
  }

  function mandar(nuevo: number, confirmado: boolean) {
    guardandoYa.current = true;
    startTransition(async () => {
      const datos = new FormData();
      datos.set("variantId", variantId);
      datos.set("priceListId", priceListId);
      datos.set("precio", String(nuevo));
      if (confirmado) datos.set("confirmar", "1");

      const resultado = await editarPrecio({}, datos);

      if (resultado.confirmar) {
        setPregunta({ nuevo, texto: resultado.confirmar });
      } else if (resultado.error) {
        toast.error(resultado.error);
        setTexto(textoParaEditar(valor));
      } else {
        toast.success(resultado.ok ?? "Precio actualizado.");
        setRecienGuardado({ de: valor, a: nuevo });
        router.refresh();
      }
      setEditando(false);
      guardandoYa.current = false;
    });
  }

  const confirmacion = (
    <Confirmar
      abierto={pregunta !== null}
      alCerrar={() => {
        // «Corregir»: vuelve al campo con lo que se tipeó.
        if (pregunta) setTexto(textoParaEditar(String(pregunta.nuevo)));
        setPregunta(null);
        setEditando(true);
      }}
      titulo={pregunta ? `¿El precio es ${formatearMonto(pregunta.nuevo)}?` : ""}
      detalle={pregunta?.texto ?? ""}
      confirmar="Guardar"
      cancelar="Corregir"
      pendiente={guardando}
      alConfirmar={() => {
        if (!pregunta) return;
        const { nuevo } = pregunta;
        setPregunta(null);
        mandar(nuevo, true);
      }}
    />
  );

  const alto = tactil ? "min-h-11 py-2" : "py-1";
  const de = rotulo ? ` de ${rotulo.toLowerCase()}` : "";

  if (!editando) {
    return (
      <>
        {confirmacion}
        <button
          onClick={() => {
            setTexto(textoParaEditar(valor));
            setEditando(true);
          }}
          className={`tabular w-full whitespace-nowrap rounded-md px-2 ${alto} text-right text-base transition-colors hover:bg-muted`}
          aria-label={`Editar precio${de}, actualmente ${formateado}`}
        >
          {Number(mostrado) > 0 ? formateado : "—"}
        </button>
      </>
    );
  }

  return (
    <input
      autoFocus
      value={texto}
      disabled={guardando}
      onChange={(e) => setTexto(e.target.value)}
      onBlur={guardar}
      onKeyDown={(e) => {
        if (e.key === "Enter") guardar();
        if (e.key === "Escape") {
          setTexto(textoParaEditar(valor));
          setEditando(false);
        }
      }}
      inputMode="decimal"
      /* Acá Enter guarda el precio y cierra la edición: no tiene que avanzar
         al campo siguiente como en el resto del panel. Ver
         `components/admin/enter-avanza.tsx`. */
      data-enter="enviar"
      className={`tabular w-full rounded-md border border-brand-orange bg-card px-2 ${alto} text-right text-base outline-none`}
      aria-label={`Nuevo precio${de}`}
    />
  );
}
