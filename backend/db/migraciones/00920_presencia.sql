-- +goose Up
-- El sitio y la presencia (casos de la cuarta tanda, K: 63 a 65).
--
-- **Las visitas se cuentan, no se rastrean.** Ni IP, ni navegador, ni un
-- identificador de quien entra: cada fila es un día y un número. El sitio
-- manda un aviso chico después de cargar (navigator.sendBeacon) y Go suma
-- uno; los robots (los que se anuncian) no cuentan.

-- Visitas (la primera página de cada pestaña) y páginas vistas, por día.
CREATE TABLE visitas_por_dia (
  dia date PRIMARY KEY,
  visitas integer NOT NULL DEFAULT 0,
  paginas integer NOT NULL DEFAULT 0
);

-- Cuántas veces se vio cada página, por día (la ruta sin la consulta).
CREATE TABLE paginas_por_dia (
  dia date NOT NULL,
  ruta text NOT NULL,
  vistas integer NOT NULL DEFAULT 0,
  PRIMARY KEY (dia, ruta)
);

-- Las visitas que llegaron por un link con origen (?o=instagram).
CREATE TABLE origenes_por_dia (
  dia date NOT NULL,
  origen text NOT NULL,
  visitas integer NOT NULL DEFAULT 0,
  PRIMARY KEY (dia, origen)
);

-- Lo que se buscó en el catálogo (en minúsculas y sin espacios de más) y si
-- dio algo: lo que se busca y no hay es lo que conviene conseguir.
CREATE TABLE busquedas_por_dia (
  dia date NOT NULL,
  termino text NOT NULL,
  veces integer NOT NULL DEFAULT 0,
  sin_resultado integer NOT NULL DEFAULT 0,
  PRIMARY KEY (dia, termino)
);

-- Las consultas que llegan desde el sitio: el formulario de Contacto y
-- «Pedinos que lo consigamos» de una búsqueda sin resultados (65). Antes el
-- formulario solo mandaba un correo; ahora además queda acá para seguirla
-- desde el panel, con de dónde vino quien escribió.
CREATE TABLE consultas_web (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  numero serial NOT NULL,
  tipo text NOT NULL CHECK (tipo IN ('contacto', 'conseguir')),
  nombre text NOT NULL,
  email text,
  telefono text,
  motivo text,
  -- Lo que buscó (solo «conseguir»).
  busqueda text,
  mensaje text NOT NULL,
  vino_de text,
  estado text NOT NULL DEFAULT 'nueva' CHECK (estado IN ('nueva', 'contestada', 'descartada')),
  created_at timestamp with time zone NOT NULL DEFAULT now(),
  atendida_at timestamp with time zone,
  atendida_por text REFERENCES "user"(id) ON DELETE SET NULL
);
CREATE INDEX consultas_web_nuevas_idx ON consultas_web (created_at DESC) WHERE estado = 'nueva';
CREATE INDEX consultas_web_fecha_idx ON consultas_web (created_at DESC);

-- De dónde vino quien compró o pidió presupuesto en el sitio (el link con
-- origen de la primera visita, guardado en una cookie del propio sitio). Es
-- `vino_de` y no `origen`: `origen` ya dice el canal (tienda, mostrador…).
ALTER TABLE orders ADD COLUMN vino_de text;
ALTER TABLE quotes ADD COLUMN vino_de text;
CREATE INDEX orders_vino_de_idx ON orders (created_at) WHERE vino_de IS NOT NULL;
CREATE INDEX quotes_vino_de_idx ON quotes (created_at) WHERE vino_de IS NOT NULL;

-- Letra más grande (70): el tamaño del panel de cada persona.
ALTER TABLE "user" ADD COLUMN tamano_letra text NOT NULL DEFAULT 'normal'
  CHECK (tamano_letra IN ('normal', 'grande', 'muy-grande'));

-- +goose Down
ALTER TABLE "user" DROP COLUMN tamano_letra;
DROP INDEX quotes_vino_de_idx;
DROP INDEX orders_vino_de_idx;
ALTER TABLE quotes DROP COLUMN vino_de;
ALTER TABLE orders DROP COLUMN vino_de;
DROP TABLE consultas_web;
DROP TABLE busquedas_por_dia;
DROP TABLE origenes_por_dia;
DROP TABLE paginas_por_dia;
DROP TABLE visitas_por_dia;
