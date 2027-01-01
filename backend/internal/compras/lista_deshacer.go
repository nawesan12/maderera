package compras

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/formato"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Deshacer la lista del proveedor (casos de la tercera tanda, 58). La lista
// cambia precios de la lista general (con su lote en el historial) y el
// costo de reposición de cada código. Deshacer vuelve los precios que
// siguen como los dejó la lista —lo que alguien corrigió después no se
// pisa— y deja cada código como estaba: el que la lista creó se borra.

// codigoPrevio es cómo estaba un código del proveedor antes de la lista.
type codigoPrevio struct {
	Codigo    string     `json:"codigo"`
	Existia   bool       `json:"existia"`
	VariantID *string    `json:"variantId"`
	CostoNeto *string    `json:"costoNeto"`
	CostoAt   *time.Time `json:"costoAt"`
}

// UltimaLista es la última lista aplicada de un proveedor que se puede
// deshacer.
type UltimaLista struct {
	LoteID      string    `json:"loteId"`
	Cuando      time.Time `json:"cuando"`
	Quien       *string   `json:"quien"`
	Precios     int       `json:"precios"`
	Costos      int       `json:"costos"`
	Deshacibles int       `json:"deshacibles"`
}

// UltimaListaDe es la última lista sin deshacer del proveedor, o nil.
func (s *Servicio) UltimaListaDe(ctx context.Context, proveedor string) (*UltimaLista, error) {
	if !plataforma.UUIDValido(proveedor) {
		return nil, nil
	}
	var u UltimaLista
	err := s.pool.QueryRow(ctx, `
		SELECT l.lote_id::text, l.created_at, u.name, l.precios, l.costos,
		       (SELECT count(*)::int FROM price_history h JOIN price_list_items i ON i.variant_id = h.variant_id AND i.price_list_id = h.price_list_id
		        WHERE h.lote_id = l.lote_id AND i.price = h.precio_nuevo AND h.precio_anterior IS NOT NULL)
		FROM listas_proveedor_aplicadas l LEFT JOIN "user" u ON u.id = l.created_by_user_id
		WHERE l.supplier_id = $1 AND l.deshecha_at IS NULL AND l.created_at > now() - interval '60 days'
		ORDER BY l.created_at DESC LIMIT 1`, proveedor).Scan(&u.LoteID, &u.Cuando, &u.Quien, &u.Precios, &u.Costos, &u.Deshacibles)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// DeshacerLista deshace la última lista aplicada del proveedor.
func (s *Servicio) DeshacerLista(ctx context.Context, ses *auth.Sesion, proveedor string) (string, error) {
	if !plataforma.UUIDValido(proveedor) {
		return "", fallo("Elegí el proveedor.")
	}
	var vueltos, codigos int
	var nombre string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var lote string
		var crudo []byte
		err := tx.QueryRow(ctx, `SELECT lote_id::text, antes FROM listas_proveedor_aplicadas
			WHERE supplier_id = $1 AND deshecha_at IS NULL ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, proveedor).Scan(&lote, &crudo)
		if errors.Is(err, pgx.ErrNoRows) {
			return fallo("No hay ninguna lista de este proveedor para deshacer.")
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT nombre FROM suppliers WHERE id = $1`, proveedor).Scan(&nombre); err != nil {
			return err
		}
		texto := "Se deshizo la lista de " + nombre
		nuevoLote := uuidNuevo()
		if err := tx.QueryRow(ctx, `
			WITH volver AS (
			  SELECT h.variant_id, h.price_list_id, h.precio_nuevo AS ahora, h.precio_anterior AS antes
			  FROM price_history h
			  JOIN price_list_items i ON i.variant_id = h.variant_id AND i.price_list_id = h.price_list_id AND i.price = h.precio_nuevo
			  WHERE h.lote_id = $1::uuid AND h.precio_anterior IS NOT NULL
			  FOR UPDATE OF i
			), cambio AS (
			  UPDATE price_list_items i SET price = v.antes, updated_at = now()
			  FROM volver v WHERE i.variant_id = v.variant_id AND i.price_list_id = v.price_list_id
			  RETURNING 1
			), anotado AS (
			  INSERT INTO price_history (variant_id, price_list_id, precio_anterior, precio_nuevo, origen, motivo, lote_id, created_by_user_id)
			  SELECT variant_id, price_list_id, ahora, antes, 'manual', $2, $3::uuid, $4 FROM volver
			  RETURNING 1
			)
			SELECT count(*)::int FROM cambio`, lote, texto, nuevoLote, ses.UserID).Scan(&vueltos); err != nil {
			return err
		}
		var antes []codigoPrevio
		if err := json.Unmarshal(crudo, &antes); err != nil {
			return err
		}
		for _, c := range antes {
			if c.Existia {
				_, err = tx.Exec(ctx, `UPDATE supplier_variant_codes SET variant_id = $3, costo_neto = $4::numeric, costo_at = $5
					WHERE supplier_id = $1 AND codigo = $2`, proveedor, c.Codigo, c.VariantID, c.CostoNeto, c.CostoAt)
			} else {
				_, err = tx.Exec(ctx, `DELETE FROM supplier_variant_codes WHERE supplier_id = $1 AND codigo = $2`, proveedor, c.Codigo)
			}
			if err != nil {
				return err
			}
			codigos++
		}
		_, err = tx.Exec(ctx, `UPDATE listas_proveedor_aplicadas SET deshecha_at = now(), deshecha_por = $2 WHERE lote_id = $1::uuid`, lote, ses.UserID)
		return err
	})
	if err != nil {
		return "", err
	}
	volvio := " volvió al anterior"
	if vueltos != 1 {
		volvio = " volvieron al anterior"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "precio", proveedor,
		"Deshizo la lista de "+nombre+": "+formato.Cuantos(vueltos, "precio", "precios")+volvio+" y "+strconv.Itoa(codigos)+" código"+sPlural(codigos)+" como estaba"+nPlural(codigos), nil)
	if vueltos == 0 {
		return "Listo: los costos volvieron a los de antes.", nil
	}
	m := "Listo: " + plural(vueltos, "precio", "precios") + volvio
	if codigos > 0 {
		m += " y los costos volvieron a los de antes"
	}
	return m + ".", nil
}

func sPlural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func nPlural(n int) string {
	if n == 1 {
		return ""
	}
	return "n"
}
