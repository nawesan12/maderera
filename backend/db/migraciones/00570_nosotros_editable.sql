-- +goose Up
-- «Nosotros» se edita desde el panel (la clienta, 17/12/2026: «que pueda
-- editar toda la sección de nosotros, las fotos y todo»). Hasta hoy la
-- página estaba escrita en el código.
--
-- Una fila por página editable (por ahora, solo «nosotros»): el encabezado
-- (título, bajada y foto) se guarda al tocar Guardar; el relato va por
-- bloques (internal/bloques), con borrador que se guarda solo y «Publicar»,
-- igual que la crónica de los eventos.
CREATE TABLE paginas_del_sitio (
  slug text PRIMARY KEY CHECK (slug IN ('nosotros')),
  titulo text NOT NULL CHECK (char_length(titulo) BETWEEN 1 AND 80),
  bajada text DEFAULT '' NOT NULL CHECK (char_length(bajada) <= 240),
  foto_url text,
  bloques jsonb DEFAULT '[]'::jsonb NOT NULL,
  borrador jsonb,
  publicada_at timestamp with time zone,
  updated_at timestamp with time zone DEFAULT now() NOT NULL
);

-- Las fotos que se subieron para la página: el relato solo acepta estas
-- (como la galería de un evento), así nadie pega una dirección de afuera.
CREATE TABLE fotos_de_pagina (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid() NOT NULL,
  slug text NOT NULL REFERENCES paginas_del_sitio(slug) ON DELETE CASCADE,
  url text NOT NULL,
  alt text DEFAULT '' NOT NULL,
  created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE INDEX fotos_de_pagina_slug_idx ON fotos_de_pagina USING btree (slug, created_at);

-- Las marcas con las que trabaja la maderera (notas de la clienta,
-- 17/12/2026). Se editan desde el panel: agregar, quitar, ordenar y logo.
CREATE TABLE marcas_partners (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid() NOT NULL,
  nombre text NOT NULL CHECK (char_length(nombre) BETWEEN 1 AND 80),
  logo_url text,
  enlace text,
  orden integer DEFAULT 0 NOT NULL,
  activa boolean DEFAULT true NOT NULL,
  created_at timestamp with time zone DEFAULT now() NOT NULL,
  updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE INDEX marcas_partners_orden_idx ON marcas_partners USING btree (orden, nombre);

-- El texto de arranque es el de mjbj.ar/quienes-somos, sin los números (la
-- clienta: «en nosotros sacar todos los números») ni la sucursal de la
-- Av. Constitución, que ya no está. La foto es la del galpón.
INSERT INTO paginas_del_sitio (slug, titulo, bajada, foto_url, bloques, publicada_at) VALUES (
  'nosotros',
  'Nosotros',
  'Una empresa familiar de Mar del Plata, con la madera como oficio.',
  NULL,
  '[{"id": "inicio-1", "tipo": "parrafo", "texto": "**Maderera Juan B. Justo** es una empresa familiar de Mar del Plata. Desde que abrió sus puertas se perfecciona día a día para brindar productos de calidad y el mejor servicio."}, {"id": "inicio-2", "tipo": "parrafo", "texto": "Nos dedicamos al abastecimiento de productos relacionados con la industria maderera. Con los años crecimos incorporando nuevos productos, y hoy nuestro mayor capital es la experiencia, que nos permite resolver con éxito los proyectos de nuestros clientes."}, {"id": "inicio-3", "tipo": "titulo", "nivel": 2, "texto": "Nuestra historia"}, {"id": "inicio-4", "tipo": "parrafo", "texto": "A lo largo de nuestra historia vivimos muchos cambios, siempre con el objetivo de brindar el mejor servicio y creciendo de la mano de nuevos productos."}, {"id": "inicio-5", "tipo": "parrafo", "texto": "Nuestras primeras ventas de madera en bruto nos permitieron adquirir maquinaria para elaborar y terminar techos, machimbres y molduras. Al mismo tiempo, con la línea de placas y tableros, sumamos el servicio de corte, siguiendo la tendencia del mercado."}, {"id": "inicio-6", "tipo": "parrafo", "texto": "Después montamos una ferretería dentro del local, para ofrecer herrajes y accesorios, complementar las ventas y facilitarles las tareas a nuestros clientes."}, {"id": "inicio-7", "tipo": "parrafo", "texto": "Nuestros sueños no se detuvieron: instalamos nuestra propia planta industrial, con la mejor maquinaria y tecnología. Así pudimos expandirnos y abrir otra sucursal, siempre con el propósito de estar cerca de las necesidades de nuestros clientes."}, {"id": "inicio-8", "tipo": "parrafo", "texto": "Luego nació [Moldava](/moldava), nuestra propia marca de molduras y listonería en pino finger joint, que se distribuye en todo el país con nuestro propio camión de ventas."}, {"id": "inicio-9", "tipo": "cita", "texto": "Hoy los proyectos no se detienen: mantenemos las mismas ganas de trabajar y de mirar hacia el futuro, pensando siempre en brindar el mejor servicio, calidad y atención a todo aquel que nos visite."}]'::jsonb,
  now()
);

INSERT INTO marcas_partners (nombre, logo_url, orden) VALUES
  ('Sadepan', '/marcas/sadepan.webp', 1),
  ('Enchapadora San Juan', '/marcas/enchapadora-san-juan.webp', 2),
  ('Cadesa', NULL, 3),
  ('Ubajay', NULL, 4),
  ('Corteza', '/marcas/corteza.webp', 5),
  ('Pindó', '/marcas/pindo.webp', 6),
  ('Aserradero Don Guillermo', '/marcas/don-guillermo.webp', 7),
  ('Placas Rivadavia', NULL, 8),
  ('Terciplak', '/marcas/terciplak.webp', 9);

-- +goose Down
DROP TABLE marcas_partners;
DROP TABLE fotos_de_pagina;
DROP TABLE paginas_del_sitio;
