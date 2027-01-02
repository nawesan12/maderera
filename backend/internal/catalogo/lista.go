// Package catalogo es el catálogo público: categorías, productos, fichas,
// precios por lista, sugeridos y la portada. Es lib/dal/catalog.ts y
// lib/dal/precios-sesion.ts, con **las mismas formas de respuesta** (los
// mismos nombres de campo, los precios como texto) para que las páginas de
// Next no cambien: sus funciones de lib/dal pasan a ser llamadas a esta API.
package catalogo

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/jsmath"
	"mjbj/internal/sqlc"
)

// Servicio lee el catálogo.
type Servicio struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool) *Servicio { return &Servicio{pool: pool, q: sqlc.New(pool)} }

// Lista es qué lista de precios se aplica (ListaVigente del TS).
type Lista struct {
	ID             *string `json:"id"`
	GeneralID      *string `json:"generalId"`
	Nombre         *string `json:"nombre"`
	EsDiferenciada bool    `json:"esDiferenciada"`
	FactorDerivado float64 `json:"factorDerivado"`
}

// FactorDeLista es factorDeLista (lib/precios/derivada.ts): el multiplicador
// de una lista «general −N %», acotado a la mitad y el doble para que un cero
// de más no publique el catálogo al 10 %.
func FactorDeLista(porcentaje *jsmath.Num) float64 {
	if porcentaje == nil {
		return 1
	}
	pct := float64(*porcentaje)
	if pct == 0 {
		return 1
	}
	return min(max(1+pct/100, 0.5), 2)
}

// General es la lista general: la misma para todos, la pública.
func (s *Servicio) General(ctx context.Context) (Lista, error) {
	g, err := s.q.ListaGeneral(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Lista{FactorDerivado: 1}, nil
	}
	if err != nil {
		return Lista{}, err
	}
	return Lista{ID: &g.ID, GeneralID: &g.ID, Nombre: &g.Name, FactorDerivado: 1}, nil
}

// Vigente es la lista de quien mira (listaVigente del TS): la de la ficha de
// la cuenta para la que actúa; sin cuenta, la del perfil; si no, la general.
// **Nunca se cachea entre personas**: un precio mayorista servido al público
// es el peor error posible de este módulo.
//
// La ficha manda sobre el perfil (recorrido de los profesionales, 31/12): la
// aprobación copia la lista al perfil, y cuando después la casa le cambiaba
// la lista en la ficha (la general, otra lista, un porcentaje propio), el
// sitio le seguía mostrando y cobrando la de la aprobación.
func (s *Servicio) Vigente(ctx context.Context, ses *auth.Sesion) (Lista, error) {
	general, err := s.General(ctx)
	if err != nil || ses == nil {
		return general, err
	}
	// La ficha de la cuenta para la que actúa (auth/cuenta.go): la suya, o la
	// de quien lo invitó si le deja ver sus precios. Sin permiso, o con la
	// ficha dada de baja (decisión de Nahuel, 31/12/2026: cerró o dejó de
	// comprar, y la lista del gremio ya no le toca), la general, como el
	// público.
	cuenta, err := auth.CuentaDe(ctx, s.pool, ses)
	if err != nil {
		return Lista{}, err
	}
	elegida := ses.ListaPrecio
	if cuenta != nil {
		elegida = nil
		if cuenta.Puede(auth.VerPrecios) {
			ficha, err := s.q.ListaDeLaFicha(ctx, cuenta.ClienteID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return Lista{}, err
			}
			elegida = ficha
		}
	}
	if elegida == nil || (general.ID != nil && *elegida == *general.ID) {
		return general, nil
	}
	propia, err := s.q.ListaPorID(ctx, *elegida)
	if errors.Is(err, pgx.ErrNoRows) {
		return general, nil
	}
	if err != nil {
		return Lista{}, err
	}
	return Lista{
		ID: &propia.ID, GeneralID: general.ID, Nombre: &propia.Name,
		EsDiferenciada: true, FactorDerivado: FactorDeLista(propia.PorcentajeSobreGeneral),
	}, nil
}

// Vista es cómo se muestra el precio: "final" (con IVA, lo que se paga) o
// "neto" (para el responsable inscripto y las listas diferenciadas). Los
// precios guardados no cambian: siguen siendo finales.
// Dada es una lista por su id, para la caché de Next (ver
// plataforma.ConfigInterna). Una lista que no existe o está apagada es la
// general, como en Vigente.
func (s *Servicio) Dada(ctx context.Context, id string) (Lista, error) {
	general, err := s.General(ctx)
	if err != nil || (general.ID != nil && id == *general.ID) {
		return general, err
	}
	propia, err := s.q.ListaPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return general, nil
	}
	if err != nil {
		return Lista{}, err
	}
	return Lista{
		ID: &propia.ID, GeneralID: general.ID, Nombre: &propia.Name,
		EsDiferenciada: true, FactorDerivado: FactorDeLista(propia.PorcentajeSobreGeneral),
	}, nil
}

// VistaDeLaFicha es la vista de un cliente por su ficha, sin sesión: la del
// presupuesto en PDF, que lo baja el cliente o lo imprime el mostrador y
// tiene que decir lo mismo que la pantalla del cliente (2/1/2027: la ficha
// decía sin IVA y el resto con IVA). La misma regla que Vista: lista propia
// o responsable inscripto, "neto".
func (s *Servicio) VistaDeLaFicha(ctx context.Context, clienteID string) (string, error) {
	lista, err := s.q.ListaDeLaFicha(ctx, clienteID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if lista != nil {
		// Dada: la general o una apagada no son lista propia.
		dada, err := s.Dada(ctx, *lista)
		if err != nil {
			return "", err
		}
		if dada.EsDiferenciada {
			return "neto", nil
		}
	}
	c, err := s.q.CondicionIvaDeLaFicha(ctx, clienteID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if err == nil && c == sqlc.CondicionIvaResponsableInscripto {
		return "neto", nil
	}
	return "final", nil
}

func (s *Servicio) Vista(ctx context.Context, ses *auth.Sesion, lista Lista) (string, error) {
	if ses == nil {
		return "final", nil
	}
	if lista.EsDiferenciada {
		return "neto", nil
	}
	if c, err := s.q.CondicionIvaDelPerfil(ctx, ses.UserID); err == nil && c == sqlc.CondicionIvaResponsableInscripto {
		return "neto", nil
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	cuenta, err := auth.ClienteDeLaSesion(ctx, s.pool, ses, auth.VerPrecios)
	if err != nil || cuenta == nil {
		return "final", err
	}
	c, err := s.q.CondicionIvaDeLaFicha(ctx, *cuenta)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if err == nil && c == sqlc.CondicionIvaResponsableInscripto {
		return "neto", nil
	}
	return "final", nil
}
