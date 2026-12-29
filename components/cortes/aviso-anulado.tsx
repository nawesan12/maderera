import { RefrescarEnVivo } from "@/components/vivo/refrescar-en-vivo";

/**
 * Lo que va arriba de la hoja de corte y del plano, que el operario tiene
 * abiertos mientras corta.
 *
 * Si el mostrador anula el corte mientras tanto (el cliente se arrepintió,
 * se canceló el pedido), la hoja lo tiene que decir enseguida y en grande:
 * antes seguía igual, aun recargándola, y la placa se cortaba igual
 * (recorrido del 29/12). Escucha el canal del taller, como la cola.
 */
export function AvisoDelCorteAnulado({
  numero,
  estado,
  motivo,
}: {
  numero: string;
  estado: string;
  motivo: string | null;
}) {
  return (
    <>
      <RefrescarEnVivo canales={["taller"]} sinConexionCadaMs={60_000} />
      {estado === "cancelado" && (
        <div
          role="alert"
          className="estado-problema m-4 max-w-[210mm] rounded-xl bg-[var(--estado-fondo)] px-5 py-4 text-[var(--estado-tinta)] sm:mx-auto"
        >
          <p className="text-2xl font-bold">{numero} está anulado: no lo cortes.</p>
          {motivo && <p className="mt-1 text-lg">{motivo}</p>}
        </div>
      )}
    </>
  );
}
