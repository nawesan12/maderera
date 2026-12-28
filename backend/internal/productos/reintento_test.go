package productos

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

// **El alta de un producto que se reintenta (revisión del 27/12).** Guardar
// corre en plataforma.EnTransaccion, que repite la transacción si choca con
// un candado (55P03, 40P01). El primer intento creaba el producto y le
// asignaba el id a una variable de afuera; la transacción se deshacía, pero
// el reintento veía el id, editaba un producto que ya no existía y la medida
// fallaba con 23503. Acá la lista General está tomada por otra transacción
// un rato más que el lock_timeout: el primer intento se corta al escribir el
// precio y el segundo tiene que crear el producto de cero.
func TestElAltaDeUnProductoSobreviveAlReintento(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.staff(t, "admin@prueba.test", "admin")
	var usuario string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'admin@prueba.test'`).Scan(&usuario); err != nil {
		t.Fatal(err)
	}
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: usuario, Rol: sqlc.UserRoleStaff, RolStaff: &admin}

	cfg, err := pgxpool.ParseConfig(e.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "300ms"
	corto, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(corto.Close)
	s := Nuevo(corto, subidas.Nuevo(subidas.Config{Carpeta: t.TempDir()}), silencio)

	crudo, _ := json.Marshal(e.ficha("Fenólico", map[string]string{}))
	var f FormProducto
	if err := json.Unmarshal(crudo, &f); err != nil {
		t.Fatal(err)
	}

	tomada := make(chan struct{})
	soltada := make(chan error, 1)
	go func() {
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			soltada <- err
			close(tomada)
			return
		}
		if _, err := tx.Exec(ctx, `select 1 from price_lists where slug = 'general' for update`); err != nil {
			soltada <- err
			close(tomada)
			return
		}
		close(tomada)
		time.Sleep(450 * time.Millisecond)
		soltada <- tx.Commit(ctx)
	}()
	<-tomada
	id, err := s.Guardar(ctx, ses, f)
	if err := <-soltada; err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatalf("el reintento no creó el producto: %v", err)
	}
	var productos, medidas int
	if err := e.pool.QueryRow(ctx, `select (select count(*) from products)::int, (select count(*) from product_variants where product_id = $1)::int`, id).
		Scan(&productos, &medidas); err != nil {
		t.Fatal(err)
	}
	if productos != 1 || medidas != 1 {
		t.Fatalf("productos %d, medidas del creado %d", productos, medidas)
	}
}
