-- +goose Up
-- Los atributos de las variantes (la clienta, 8/12/2026: «las placas y la
-- mayoría de los productos tienen variantes al momento de cargarlos: medida,
-- espesor, color, de todo»).
--
-- Las medidas ya tenían largo, ancho, espesor, material, color, terminación
-- y calidad, pero el producto no decía cuáles usa: la ficha mostraba todas
-- las columnas y el sitio, una lista de etiquetas. Ahora:
--
--   * `products.atributos`: cuáles usa el producto, en el orden de siempre
--     (medida, largo, ancho, espesor, material, color, terminacion, calidad,
--     libre). «medida» es largo × ancho juntos (una placa); «largo» solo, lo
--     que va por tira o por pieza. Vacío: se deducen de lo cargado.
--   * `products.atributo_libre`: el nombre del atributo libre («Presentación»,
--     «Tipo»), y `product_variants.valor_libre`, su valor en cada variante.
--   * `product_variants.espesor_exacto_mm`: el espesor con decimales (la
--     placa de yeso es de 12,5 mm). `espesor_mm` sigue entero y lo leen los
--     cortes, el bot y el armador: un disparador los mantiene iguales, sea
--     quien sea el que escriba uno de los dos.
ALTER TABLE products ADD COLUMN atributos text[] NOT NULL DEFAULT '{}';
ALTER TABLE products ADD COLUMN atributo_libre text;
ALTER TABLE product_variants ADD COLUMN valor_libre text;
ALTER TABLE product_variants ADD COLUMN espesor_exacto_mm numeric(7, 2);

ALTER TABLE products ADD CONSTRAINT products_atributos_conocidos CHECK (
  atributos <@ ARRAY['medida','largo','ancho','espesor','material','color','terminacion','calidad','libre']::text[]
);

-- +goose StatementBegin
CREATE FUNCTION espesor_sincronizado() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.espesor_exacto_mm IS NOT NULL THEN
      NEW.espesor_mm := round(NEW.espesor_exacto_mm);
    ELSIF NEW.espesor_mm IS NOT NULL THEN
      NEW.espesor_exacto_mm := NEW.espesor_mm;
    END IF;
  ELSIF NEW.espesor_exacto_mm IS DISTINCT FROM OLD.espesor_exacto_mm THEN
    NEW.espesor_mm := round(NEW.espesor_exacto_mm);
  ELSIF NEW.espesor_mm IS DISTINCT FROM OLD.espesor_mm THEN
    NEW.espesor_exacto_mm := NEW.espesor_mm;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd

-- Los datos de antes: el espesor exacto es el entero, salvo que la etiqueta
-- diga el mismo con decimales («12.5mm» con 12 cargado).
UPDATE product_variants v SET espesor_exacto_mm = coalesce(
  (SELECT replace(m[1], ',', '.')::numeric
     FROM regexp_matches(v.label, '(\d+[.,]\d+)\s*mm', 'g') AS m
    WHERE trunc(replace(m[1], ',', '.')::numeric) = v.espesor_mm
       OR round(replace(m[1], ',', '.')::numeric) = v.espesor_mm
    LIMIT 1),
  v.espesor_mm)
WHERE v.espesor_mm IS NOT NULL;

-- La etiqueta que es solo un espesor («18 mm», «5,5 mm») y no lo tenía
-- cargado: se carga.
UPDATE product_variants
SET espesor_exacto_mm = replace(substring(label FROM '^\s*(\d{1,3}(?:[.,]\d{1,2})?)\s*mm\s*$'), ',', '.')::numeric
WHERE espesor_mm IS NULL AND label ~ '^\s*\d{1,3}([.,]\d{1,2})?\s*mm\s*$';
UPDATE product_variants SET espesor_mm = round(espesor_exacto_mm)
WHERE espesor_mm IS NULL AND espesor_exacto_mm IS NOT NULL;

CREATE TRIGGER product_variants_espesor
  BEFORE INSERT OR UPDATE ON product_variants
  FOR EACH ROW EXECUTE FUNCTION espesor_sincronizado();

-- Qué atributos usa cada producto, deducido de lo cargado en sus medidas
-- (la misma regla que productos.DeducirAtributos en Go).
UPDATE products p SET atributos = (
  SELECT array_remove(ARRAY[
    CASE WHEN bool_or(v.largo_mm > 0) AND bool_or(v.ancho_mm > 0)
              AND p.unit::text IN ('placa', 'metro_cuadrado', 'rollo') THEN 'medida' END,
    CASE WHEN bool_or(v.largo_mm > 0)
              AND NOT (bool_or(v.ancho_mm > 0) AND p.unit::text IN ('placa', 'metro_cuadrado', 'rollo')) THEN 'largo' END,
    CASE WHEN bool_or(v.ancho_mm > 0)
              AND NOT (bool_or(v.largo_mm > 0) AND p.unit::text IN ('placa', 'metro_cuadrado', 'rollo')) THEN 'ancho' END,
    CASE WHEN bool_or(v.espesor_exacto_mm > 0) THEN 'espesor' END,
    CASE WHEN bool_or(btrim(coalesce(v.material, '')) <> '') THEN 'material' END,
    CASE WHEN bool_or(btrim(coalesce(v.color, '')) <> '') THEN 'color' END,
    CASE WHEN bool_or(btrim(coalesce(v.terminacion, '')) <> '') THEN 'terminacion' END,
    CASE WHEN bool_or(btrim(coalesce(v.calidad, '')) <> '') THEN 'calidad' END
  ], NULL)
  FROM product_variants v WHERE v.product_id = p.id AND v.active
)
WHERE EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id AND v.active);

-- +goose StatementBegin
-- Un número como lo escribe la etiqueta: «12,5», «2600».
CREATE FUNCTION pg_temp.numero_de_etiqueta(n numeric) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT replace(trim_scale(round(n, 3))::text, '.', ',')
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- Metros como se dicen en el corralón: «3,05», «2,40», «18».
CREATE FUNCTION pg_temp.metros_de_etiqueta(n numeric) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT replace(CASE WHEN n = trunc(n) THEN trunc(n)::text
                      WHEN round(n, 2) = n THEN round(n, 2)::text
                      ELSE trim_scale(round(n, 3))::text END, '.', ',')
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- La etiqueta armada con los atributos (productos.EtiquetaDeAtributos).
CREATE FUNCTION pg_temp.etiqueta_de_atributos(a text[], v product_variants) RETURNS text LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  partes text[] := '{}';
BEGIN
  IF 'medida' = ANY(a) AND (v.largo_mm > 0 OR v.ancho_mm > 0) THEN
    IF v.largo_mm > 0 AND v.ancho_mm > 0 THEN
      IF v.largo_mm >= 5000 THEN
        partes := partes || (pg_temp.metros_de_etiqueta(v.largo_mm / 1000.0) || ' x ' || pg_temp.metros_de_etiqueta(v.ancho_mm / 1000.0) || ' m');
      ELSE
        partes := partes || (v.largo_mm || ' x ' || v.ancho_mm || ' mm');
      END IF;
    ELSE
      partes := partes || (coalesce(nullif(v.largo_mm, 0), v.ancho_mm) || ' mm');
    END IF;
  END IF;
  IF 'largo' = ANY(a) AND v.largo_mm > 0 THEN
    partes := partes || CASE
      WHEN v.largo_mm >= 1000 THEN pg_temp.metros_de_etiqueta(v.largo_mm / 1000.0) || ' m'
      WHEN v.largo_mm % 10 = 0 THEN (v.largo_mm / 10) || ' cm'
      ELSE v.largo_mm || ' mm' END;
  END IF;
  IF 'ancho' = ANY(a) AND v.ancho_mm > 0 THEN
    partes := partes || (v.ancho_mm || ' mm');
  END IF;
  IF 'espesor' = ANY(a) AND v.espesor_exacto_mm > 0 THEN
    partes := partes || (pg_temp.numero_de_etiqueta(v.espesor_exacto_mm) || ' mm');
  END IF;
  IF 'material' = ANY(a) AND btrim(coalesce(v.material, '')) <> '' THEN partes := partes || btrim(v.material); END IF;
  IF 'color' = ANY(a) AND btrim(coalesce(v.color, '')) <> '' THEN partes := partes || btrim(v.color); END IF;
  IF 'terminacion' = ANY(a) AND btrim(coalesce(v.terminacion, '')) <> '' THEN partes := partes || btrim(v.terminacion); END IF;
  IF 'calidad' = ANY(a) AND btrim(coalesce(v.calidad, '')) <> '' THEN partes := partes || btrim(v.calidad); END IF;
  RETURN array_to_string(partes, ' · ');
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
-- ¿La etiqueta dice solo lo que ya está en los atributos? Sin las palabras
-- de los atributos de texto, sin números, unidades ni separadores, no tiene
-- que quedar nada; y cada número tiene que ser una de las medidas (en mm,
-- cm o m). Lo que dice algo más («Estándar», «Tira de», «AC4», 2" x 4") se
-- deja como está: es información que los atributos no tienen.
CREATE FUNCTION pg_temp.etiqueta_explicada(v product_variants) RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  resto text := lower(v.label);
  t text;
  n numeric;
  medidas numeric[] := array_remove(ARRAY[
    v.largo_mm, v.largo_mm / 10.0, v.largo_mm / 1000.0,
    v.ancho_mm, v.ancho_mm / 10.0, v.ancho_mm / 1000.0,
    v.espesor_exacto_mm, v.espesor_exacto_mm / 10.0]::numeric[], NULL);
BEGIN
  FOREACH t IN ARRAY ARRAY[v.material, v.color, v.terminacion, v.calidad] LOOP
    IF btrim(coalesce(t, '')) <> '' THEN
      resto := replace(resto, lower(btrim(t)), '');
    END IF;
  END LOOP;
  FOR t IN SELECT m[1] FROM regexp_matches(resto, '(\d+(?:[.,]\d+)?)', 'g') AS m LOOP
    n := replace(t, ',', '.')::numeric;
    IF NOT (n = ANY(medidas)) THEN
      RETURN false;
    END IF;
  END LOOP;
  RETURN regexp_replace(resto, 'mm|cm|m|[0-9.,x×·—–\s-]', '', 'g') = '';
END $$;
-- +goose StatementEnd

-- La etiqueta queda armada con los atributos donde no se pierde nada.
UPDATE product_variants v
SET label = pg_temp.etiqueta_de_atributos(p.atributos, v)
FROM products p
WHERE p.id = v.product_id
  AND pg_temp.etiqueta_explicada(v)
  AND pg_temp.etiqueta_de_atributos(p.atributos, v) <> '';

-- +goose Down
DROP TRIGGER product_variants_espesor ON product_variants;
DROP FUNCTION espesor_sincronizado();
ALTER TABLE product_variants DROP COLUMN espesor_exacto_mm;
ALTER TABLE product_variants DROP COLUMN valor_libre;
ALTER TABLE products DROP CONSTRAINT products_atributos_conocidos;
ALTER TABLE products DROP COLUMN atributo_libre;
ALTER TABLE products DROP COLUMN atributos;
