import type { Metadata } from "next";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { api, datos } from "@/lib/api/servidor";
import { requireStaff } from "@/lib/dal/session";
import { plural } from "@/components/admin/formato";
import { FilaDeBaja, FilaDePersona, FormularioDeAlta } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Personal" };

/**
 * Quién entra al panel y con qué puesto (mes simulado, H006).
 *
 * La guía de primeros pasos dice que cada uno entra «con el correo y la
 * contraseña que le dio administración», y administración no tenía dónde
 * dársela: el alta se hacía desde la terminal. Es una lista corta —una
 * maderera tiene diez personas, no cien—, así que va en renglones, con el
 * puesto a mano en cada uno.
 *
 * El alta va arriba (panel sin objeciones, 17/12/2026): abajo de la lista
 * quedaba a dos pantallas de scroll. Abajo de todo, los dados de baja, para
 * volver a habilitarlos sin escribir su correo de memoria.
 *
 * El acceso lo da `ACCESO` (solo admin), como cualquier pantalla del panel.
 */
export default async function PersonalPage() {
  const cliente = await api();
  const [sesion, personal, bajas] = await Promise.all([
    requireStaff(),
    cliente.GET("/api/v1/admin/personal").then(datos),
    cliente.GET("/api/v1/admin/personal/bajas").then(datos),
  ]);
  const sinClave = personal.filter((p) => !p.conClave).length;
  // Primero vos y los que todavía no entraron: recién dada de alta, la
  // persona quedaba perdida en el medio de la lista por orden alfabético
  // («¿dónde quedó Graciela?», objeciones de la dueña, 21/12).
  const orden = (p: (typeof personal)[number]) => (p.id === sesion.userId ? 0 : p.conClave ? 2 : 1);
  const equipo = [...personal].sort((a, b) => orden(a) - orden(b));

  return (
    <div className="space-y-8">
      <EncabezadoPanel
        titulo="Personal"
        resumen={[
          plural(personal.length, "persona"),
          sinClave ? `${sinClave} sin contraseña todavía` : null,
        ]
          .filter(Boolean)
          .join(" · ")}
      />

      <section aria-labelledby="titulo-alta" className="space-y-3">
        <h2 id="titulo-alta" className="text-[19px] font-bold tracking-tight">
          Dar de alta
        </h2>
        <FormularioDeAlta />
      </section>

      <section aria-labelledby="titulo-equipo" className="space-y-3">
        <h2 id="titulo-equipo" className="text-[19px] font-bold tracking-tight">
          El equipo
        </h2>
        <ul className="tarjeta divide-y divide-linea-suave overflow-hidden">
          {equipo.map((p) => (
            <FilaDePersona key={p.id} persona={p} esVos={p.id === sesion.userId} />
          ))}
        </ul>
      </section>

      {bajas.length > 0 && (
        <section aria-labelledby="titulo-bajas" className="space-y-3">
          <h2 id="titulo-bajas" className="text-[19px] font-bold tracking-tight">
            Dados de baja
          </h2>
          <ul className="tarjeta divide-y divide-linea-suave overflow-hidden">
            {bajas.map((p) => (
              <FilaDeBaja key={p.id} persona={p} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
