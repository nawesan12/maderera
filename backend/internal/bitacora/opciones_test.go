package bitacora

import (
	"context"
	"testing"

	"mjbj/internal/pruebas"
)

// «Quién» tiene a todo el personal y a los dados de baja, hayan hecho algo o
// no, una vez cada uno (casos de la dueña, 15: «Ver lo que hizo» desde
// Personal).
func TestOpcionesTienenAlPersonal(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO "user" (id, name, email, email_verified, created_at, updated_at) VALUES
		  ('u-nuevo', 'Nuevo Vendedor', 'nuevo@prueba.test', true, now(), now()),
		  ('u-baja', 'Se Fue', 'sefue@prueba.test', true, now(), now()),
		  ('u-activo', 'Marta Nombre Nuevo', 'marta@prueba.test', true, now(), now()),
		  ('u-cliente', 'Un Cliente', 'cliente@prueba.test', true, now(), now());
		INSERT INTO profiles (user_id, role, staff_role) VALUES ('u-nuevo', 'staff', 'vendedor'), ('u-activo', 'staff', 'admin'),
		  ('u-cliente', 'cliente', NULL);
		INSERT INTO profiles (user_id, role, personal_baja_at, personal_rol_anterior) VALUES ('u-baja', 'cliente', now(), 'deposito');
		INSERT INTO audit_log (usuario_id, usuario_nombre, accion, entidad, descripcion) VALUES
		  ('u-activo', 'Marta', 'editar', 'producto', 'Cambió un precio'),
		  ('u-activo', 'Marta', 'editar', 'producto', 'Cambió otro precio')`); err != nil {
		t.Fatal(err)
	}
	_, personas, err := Opciones(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	vistos := map[string]string{}
	for _, p := range personas {
		if _, ya := vistos[p.UsuarioID]; ya {
			t.Errorf("%s figura dos veces", p.UsuarioID)
		}
		vistos[p.UsuarioID] = p.UsuarioNombre
	}
	if vistos["u-nuevo"] != "Nuevo Vendedor" || vistos["u-baja"] != "Se Fue" || vistos["u-activo"] != "Marta" {
		t.Errorf("personas: %v", vistos)
	}
	if _, ok := vistos["u-cliente"]; ok {
		t.Error("un cliente figura entre quienes hicieron algo")
	}
}
