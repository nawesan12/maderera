package facturacion

import (
	"context"
	"errors"
	"fmt"

	"mjbj/internal/fiscal"
)

// PruebaDeArca es lo que contesta ARCA sin emitir nada: que el servicio está
// en pie, que el certificado entra (el ticket del WSAA, que también prueba
// que el wsfe está delegado a ese certificado), qué puntos de venta tiene
// el CUIT en modalidad web services y el último número de cada tipo.
type PruebaDeArca struct {
	Ambiente string
	Cuit     string
	Arriba   bool
	Ticket   error
	Puntos   []fiscal.PuntoDeArca
	ErrPunto string
	Ultimos  map[int64]map[string]int64
	ErrUlt   map[int64]map[string]string
}

// ProbarArca solo lee (FEDummy, WSAA, FEParamGetPtosVenta y
// FECompUltimoAutorizado): no pide CAE ni toca la numeración. El ticket se
// guarda donde lo guarda la facturación, así la API no pide otro.
func (s *Servicio) ProbarArca(ctx context.Context) (PruebaDeArca, error) {
	if !s.env.UsaArca() {
		return PruebaDeArca{}, errors.New("no hay certificado o clave: la facturación usa el proveedor interno")
	}
	cfg := s.env.Leer()
	p := PruebaDeArca{Ambiente: cfg.Ambiente, Cuit: cfg.Cuit,
		Ultimos: map[int64]map[string]int64{}, ErrUlt: map[int64]map[string]string{}}
	if body, err := fiscal.Llamar(ctx, cfg, s.bitacoraArca(), "FEDummy", "", nil); err == nil {
		p.Arriba = fiscal.LeerDummy(body)
	}
	t, err := s.ticket(ctx, cfg)
	if err != nil {
		p.Ticket = err
		return p, nil
	}
	auth := fiscal.AuthXML(t, cfg.Cuit)
	body, err := fiscal.Llamar(ctx, cfg, s.bitacoraArca(), "FEParamGetPtosVenta", fiscal.CuerpoPuntosDeVenta(auth), nil)
	if err != nil {
		p.ErrPunto = err.Error()
		return p, nil
	}
	p.Puntos, p.ErrPunto = fiscal.LeerPuntosDeVenta(body)
	for _, pv := range p.Puntos {
		p.Ultimos[pv.Numero] = map[string]int64{}
		p.ErrUlt[pv.Numero] = map[string]string{}
		for _, tipo := range []string{"factura_a", "factura_b", "nota_credito_a", "nota_credito_b"} {
			b, err := fiscal.Llamar(ctx, cfg, s.bitacoraArca(), "FECompUltimoAutorizado", fiscal.CuerpoUltimo(auth, pv.Numero, tipo), nil)
			if err != nil {
				p.ErrUlt[pv.Numero][tipo] = err.Error()
				continue
			}
			n, e := fiscal.LeerUltimo(b)
			switch {
			case e != "":
				p.ErrUlt[pv.Numero][tipo] = e
			case n == nil:
				p.ErrUlt[pv.Numero][tipo] = "sin respuesta"
			default:
				p.Ultimos[pv.Numero][tipo] = *n
			}
		}
	}
	return p, nil
}

// Texto es el informe para la consola.
func (p PruebaDeArca) Texto() string {
	out := fmt.Sprintf("Ambiente: %s · CUIT %s\n", p.Ambiente, p.Cuit)
	out += fmt.Sprintf("Servicio de ARCA en pie: %v\n", p.Arriba)
	if p.Ticket != nil {
		return out + "Certificado: NO entra (" + p.Ticket.Error() + ")\n"
	}
	out += "Certificado: entra (ticket del WSAA para wsfe)\n"
	if p.ErrPunto != "" {
		return out + "Puntos de venta: " + p.ErrPunto + "\n"
	}
	if len(p.Puntos) == 0 {
		return out + "Puntos de venta en web services: ninguno todavía\n"
	}
	for _, pv := range p.Puntos {
		estado := "activo"
		if pv.Bloqueado {
			estado = "bloqueado"
		}
		if pv.DeBaja {
			estado = "de baja"
		}
		out += fmt.Sprintf("Punto de venta %d (%s):", pv.Numero, estado)
		for _, tipo := range []string{"factura_a", "factura_b", "nota_credito_a", "nota_credito_b"} {
			if n, ok := p.Ultimos[pv.Numero][tipo]; ok {
				out += fmt.Sprintf(" %s último %d;", tipo, n)
			} else {
				out += fmt.Sprintf(" %s error: %s;", tipo, p.ErrUlt[pv.Numero][tipo])
			}
		}
		out += "\n"
	}
	return out
}
