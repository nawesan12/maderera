package cuentas

import (
	"strings"
	"testing"
	"time"

	"mjbj/internal/sqlc"
)

// Cargar un cheque a mano avisa cuál quedó: «Cheque cargado.» no decía el
// número, y el panel cerraba el diálogo sin mostrar nada.
func TestElChequeCargadoDiceSuNumero(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	u := e.srv.URL + "/api/v1/admin/"
	c, b := pedir(t, adm, "POST", u+"cheques", map[string]string{"sentido": "recibido", "tipo": "fisico", "numero": " 00999003 ",
		"banco": "Provincia", "librador": "Ana Ruiz", "fechaPago": time.Now().AddDate(0, 0, 20).Format("2006-01-02"), "importe": "30000", "circuito": "blanco"})
	if c != 200 || !strings.Contains(b, "Cheque N° 00999003 cargado.") {
		t.Errorf("el alta: %d %s", c, b)
	}
}
