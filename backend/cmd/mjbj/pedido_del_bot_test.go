package main

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"mjbj/internal/checkout"
	"mjbj/internal/pruebas"
	"mjbj/internal/whatsapp"
)

// El pedido del bot en la base (revisión de seguridad, 22/12/2026): el
// mismo mensaje no crea dos pedidos aunque el turno se reintente (o corra
// dos veces a la vez), con uno sin pagar de la conversación no se arma
// otro, y las cantidades se validan acá aunque el carrito no las haya
// mirado.
func TestPedidoDelBotUnoPorVezEIdempotente(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	sembrarCatalogoDelBanco(t, ctx, pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	co := checkout.Nuevo(pool, log)

	var variante, conv string
	if err := pool.QueryRow(ctx, `select v.id::text from product_variants v join products p on p.id = v.product_id
		where p.slug = 'melamina-blanca' and v.label like '%18mm'`).Scan(&variante); err != nil {
		t.Fatal(err)
	}
	numero := "5492235559901"
	if err := pool.QueryRow(ctx, `insert into whatsapp_conversaciones (wa_jid, display_name) values ($1, 'Ana') returning id::text`,
		whatsapp.JidDeWaId(numero)).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	pedido := func(entrante string, cantidad float64) checkout.PedidoPorWhatsapp {
		return checkout.PedidoPorWhatsapp{Nombre: "Ana", Telefono: "+" + numero, Entrega: "retiro", SucursalSlug: "casa-central",
			ConversacionID: conv, EntranteID: entrante,
			Lineas: []checkout.LineaPorWhatsapp{{VarianteID: variante, Cantidad: cantidad, Unidad: "placa"}}}
	}
	contar := func() int {
		var n int
		if err := pool.QueryRow(ctx, `select count(*) from orders where bot_conversacion_id = $1`, conv).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Las cantidades que no se piden solas no crean nada.
	for _, c := range []float64{0, -1, 1.5, 201} {
		a, motivo, err := co.PedidoPorWhatsapp(ctx, pedido("m-mal", c))
		if err != nil || motivo == "" || a.Numero != "" {
			t.Errorf("cantidad %v: %+v %q %v", c, a, motivo, err)
		}
	}

	// El mismo mensaje dos veces a la vez: un pedido.
	var wg sync.WaitGroup
	numeros := make([]string, 2)
	for i := range numeros {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a, motivo, err := co.PedidoPorWhatsapp(ctx, pedido("m-1", 1))
			if err != nil || motivo != "" {
				t.Errorf("crear: %q %v", motivo, err)
			}
			numeros[i] = a.Numero
		}(i)
	}
	wg.Wait()
	if numeros[0] == "" || numeros[0] != numeros[1] || contar() != 1 {
		t.Fatalf("el mismo mensaje creó %d pedidos: %v", contar(), numeros)
	}
	// Reintento: vuelve el mismo, marcado.
	a, _, err := co.PedidoPorWhatsapp(ctx, pedido("m-1", 1))
	if err != nil || !a.Repetido || a.Numero != numeros[0] || a.Token == "" {
		t.Fatalf("reintento: %+v %v", a, err)
	}
	// Otro mensaje, y uno sin mensaje anotado, con el primero sin pagar: no
	// se arma otro.
	for _, entrante := range []string{"m-2", ""} {
		a, _, err := co.PedidoPorWhatsapp(ctx, pedido(entrante, 1))
		if err != nil || !a.YaAbierto || a.Numero != numeros[0] {
			t.Fatalf("con uno sin pagar (%q): %+v %v", entrante, a, err)
		}
	}
	// Desde otra conversación del mismo teléfono, tampoco.
	otra := pedido("m-3", 1)
	otra.ConversacionID = ""
	if a, _, err := co.PedidoPorWhatsapp(ctx, otra); err != nil || !a.YaAbierto {
		t.Fatalf("mismo teléfono: %+v %v", a, err)
	}
	if contar() != 1 {
		t.Fatalf("hay %d pedidos", contar())
	}
	// Pagado el primero, el siguiente sí sale.
	if _, err := pool.Exec(ctx, `update orders set estado_pago = 'pagado' where numero = $1`, numeros[0]); err != nil {
		t.Fatal(err)
	}
	a, motivo, err := co.PedidoPorWhatsapp(ctx, pedido("m-4", 1))
	if err != nil || motivo != "" || a.YaAbierto || a.Repetido || a.Numero == numeros[0] {
		t.Fatalf("después de pagar: %+v %q %v", a, motivo, err)
	}
}
