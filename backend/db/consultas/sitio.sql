-- Documentos, lecturas de eventos, el sitemap y el contacto
-- (internal/contenido/sitio.go).

-- name: EsProfesionalAprobado :one
-- La verdad sobre si es profesional está en la ficha, no en la solicitud: un
-- vendedor puede marcarlo desde el mostrador sin formulario.
-- Es la ficha de la cuenta para la que actúa la sesión (auth.CuentaDe).
SELECT EXISTS (
  SELECT 1 FROM customers
  WHERE id = $1 AND active AND tipo = 'profesional' AND estado <> 'inactivo'
);

-- name: DocumentosVisibles :many
-- El permiso va dentro de la consulta: listar todo y filtrar en la pantalla
-- ya sería haber leído lo que no corresponde. Sin archivo subido (tamaño
-- nulo: los de la semilla apuntaban a /fichas/, que la API no sirve) no se
-- lista: daba 404 al tocarlo (mes simulado, M2S1-025).
SELECT id, titulo, descripcion, categoria, url, formato, tamano_bytes, solo_profesionales
FROM technical_documents
WHERE activo AND tamano_bytes IS NOT NULL AND (sqlc.arg(profesional)::boolean OR NOT solo_profesionales)
ORDER BY orden, titulo;

-- name: DocumentosReservados :one
SELECT count(*)::int FROM technical_documents WHERE activo AND solo_profesionales AND tamano_bytes IS NOT NULL;

-- name: EventosProximos :many
-- La imagen es la portada de la galería (la primera foto) y, si no tiene,
-- la imagen_url de antes de la galería (00530).
SELECT e.id, e.slug, e.titulo, e.resumen,
       coalesce((SELECT p.url FROM event_photos p WHERE p.event_id = e.id ORDER BY p.orden, p.created_at LIMIT 1), e.imagen_url) AS imagen_url,
       e.lugar, e.inicia, e.termina, e.cupo, e.precio,
       e.solo_profesionales,
       (SELECT count(*)::int FROM event_registrations er
        WHERE er.event_id = e.id AND er.estado IN ('reservada', 'confirmada', 'asistio')) AS inscriptos
FROM events e
WHERE e.estado = 'publicado' AND e.inicia >= now()
ORDER BY e.inicia;

-- name: EventoPorSlug :one
SELECT e.id, e.slug, e.titulo, e.resumen, e.descripcion,
       coalesce((SELECT p.url FROM event_photos p WHERE p.event_id = e.id ORDER BY p.orden, p.created_at LIMIT 1), e.imagen_url) AS imagen_url,
       e.cronica, e.lugar, e.inicia, e.termina, e.cupo,
       e.precio, e.solo_profesionales, e.estado,
       (SELECT count(*)::int FROM event_registrations er
        WHERE er.event_id = e.id AND er.estado IN ('reservada', 'confirmada', 'asistio')) AS inscriptos
FROM events e WHERE e.slug = $1 LIMIT 1;

-- name: MiInscripcion :one
SELECT id, estado::text AS estado FROM event_registrations WHERE event_id = $1 AND user_id = $2 LIMIT 1;

-- name: EventoVisible :one
SELECT EXISTS (SELECT 1 FROM events WHERE slug = $1 AND estado <> 'borrador');

-- name: SlugsDeEventosVisibles :many
-- Los mismos que lista /eventos: los próximos y los que ya pasaron (con sus
-- fotos, en «Así fueron»). Antes eran solo los que no pasaron, porque
-- /eventos no mostraba los pasados y devolverlos acá lo contradecía (mes
-- simulado, M2S1-207). Desde el pedido de la clienta del 8/12/2026 los
-- pasados se muestran a propósito: son la experiencia que hubo. Un
-- cancelado no: no pasó. Los más nuevos primero, para la muestra del build.
SELECT slug FROM events WHERE estado IN ('publicado', 'cerrado') ORDER BY inicia DESC LIMIT $1;

-- name: EventosPasados :many
-- Los que ya pasaron, del más reciente al más viejo, para «Así fueron» de
-- /eventos: con su portada, cuántas fotos tiene y si hay crónica. Un
-- borrador o un cancelado no se muestran.
SELECT e.id, e.slug, e.titulo, e.resumen, e.lugar, e.inicia, e.termina,
       coalesce((SELECT p.url FROM event_photos p WHERE p.event_id = e.id ORDER BY p.orden, p.created_at LIMIT 1), e.imagen_url) AS imagen_url,
       (SELECT count(*)::int FROM event_photos p WHERE p.event_id = e.id) AS fotos,
       (e.cronica IS NOT NULL AND jsonb_array_length(e.cronica) > 0)::boolean AS con_cronica
FROM events e
WHERE e.estado IN ('publicado', 'cerrado') AND e.inicia < now()
ORDER BY e.inicia DESC;

-- name: FotosDelEventoPublico :many
SELECT url, alt FROM event_photos WHERE event_id = $1 ORDER BY orden, created_at;

-- name: EventoParaCalendario :one
-- Lo que lleva el .ics de «Agregar a mi calendario». Solo uno publicado.
SELECT slug, titulo, resumen, lugar, inicia, termina, updated_at FROM events WHERE slug = $1 AND estado = 'publicado';

-- name: SitemapCatalogo :many
SELECT p.slug,
  greatest(
    p.updated_at,
    coalesce((SELECT max(v.updated_at) FROM product_variants v WHERE v.product_id = p.id), p.updated_at),
    coalesce((
      SELECT max(pli.updated_at)
      FROM price_list_items pli
      JOIN product_variants v ON v.id = pli.variant_id
      WHERE v.product_id = p.id
    ), p.updated_at)
  )::timestamptz AS actualizada,
  coalesce((
    SELECT array_agg(i.url ORDER BY i.sort_order, i.created_at)
    FROM product_images i WHERE i.product_id = p.id
  ), '{}')::text[] AS imagenes
FROM products p
WHERE p.active
ORDER BY actualizada DESC;

-- name: SitemapCategorias :many
SELECT c.slug AS categoria, NULL::text AS rubro, max(p.updated_at)::timestamptz AS actualizada, coalesce(max(c.image), '')::text AS imagen
FROM categories c
JOIN products p ON p.category_id = c.id AND p.active
WHERE c.active
GROUP BY c.slug
UNION ALL
SELECT c.slug AS categoria, s.slug AS rubro, max(p.updated_at)::timestamptz AS actualizada, ''::text AS imagen
FROM subcategories s
JOIN categories c ON c.id = s.category_id AND c.active
JOIN products p ON p.subcategory_id = s.id AND p.active
WHERE s.active
GROUP BY c.slug, s.slug;

-- name: SitemapEventos :many
-- Los próximos y los que ya pasaron (estos se indexan desde el 8/12/2026:
-- con sus fotos y su crónica son contenido propio, no una inscripción
-- vencida). Las fotos van al sitemap de imágenes, hasta diez.
SELECT e.slug, greatest(e.updated_at, coalesce(e.cronica_actualizada, e.updated_at))::timestamptz AS actualizada,
       coalesce((
         SELECT array_agg(u.url ORDER BY u.n) FROM (
           SELECT p.url, row_number() OVER (ORDER BY p.orden, p.created_at) AS n
           FROM event_photos p WHERE p.event_id = e.id
         ) u WHERE u.n <= 10
       ), CASE WHEN e.imagen_url IS NULL OR e.imagen_url = '' THEN '{}' ELSE ARRAY[e.imagen_url] END)::text[] AS imagenes
FROM events e
WHERE e.estado = 'publicado' OR (e.estado = 'cerrado' AND e.inicia < now());

-- name: RegistrarConsultaWeb :exec
INSERT INTO notifications_log (canal, evento, destinatario, asunto, estado, proveedor_mensaje_id, error)
VALUES ('email', 'consulta_web', $1, $2, $3, $4, $5);

-- name: SucursalesActivas :many
-- Solo las filas: la ficha publicada (dirección, horario, teléfonos) es una
-- constante de lib/sucursales.ts, y Next la junta con esto.
SELECT id, slug, name AS nombre, sort_order FROM branches WHERE active ORDER BY sort_order;

-- name: ZonasDeEnvio :many
SELECT id, nombre, costo, envio_gratis_desde, demora_estimada, a_cotizar
FROM shipping_zones WHERE activa ORDER BY orden;

-- name: EscalasDePago :many
SELECT medio, desde_monto, porcentaje, etiqueta
FROM payment_discounts WHERE activo ORDER BY medio, desde_monto;

-- name: DocumentosDelPanel :many
SELECT id, titulo, descripcion, categoria, url, formato, tamano_bytes, solo_profesionales, activo, created_at
FROM technical_documents ORDER BY activo DESC, categoria, titulo;

-- name: CategoriasDeDocumentos :many
SELECT DISTINCT categoria FROM technical_documents WHERE activo ORDER BY categoria;

-- name: CrearDocumento :one
INSERT INTO technical_documents (titulo, descripcion, categoria, url, formato, tamano_bytes, solo_profesionales)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id;

-- name: DocumentoSoloProfesionales :execrows
UPDATE technical_documents SET solo_profesionales = $2, updated_at = now() WHERE id = $1;

-- name: DocumentoActivo :execrows
UPDATE technical_documents SET activo = $2, updated_at = now() WHERE id = $1;
