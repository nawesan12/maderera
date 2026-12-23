package cuentas

import (
	"bytes"
	"context"
	"net/http"

	"mjbj/internal/api/cuentasapi"
	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/planilla"
	"mjbj/internal/roles"
)

// planillaArchivo es el CSV o el Excel tal cual: Next le pone el nombre y
// las cabeceras de descarga (lib/csv-excel.ts).
type planillaArchivo struct{ datos []byte }

func (p planillaArchivo) VisitPlanillaDeChequesResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, err := bytes.NewReader(p.datos).WriteTo(w)
	return err
}

// PlanillaDeCheques es la cartera en CSV o Excel (objeciones de los
// empleados, E-21): la misma lista que la pantalla, vivos y terminados, y el
// contador solo la del circuito blanco, como en Cheques.
func (a *API) PlanillaDeCheques(ctx context.Context, r cuentasapi.PlanillaDeChequesRequestObject) (cuentasapi.PlanillaDeChequesResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.QuienEntra("/admin/cheques")...)
	if err != nil {
		return nil, err
	}
	cs, err := cobros.PlanillaFiltrada(ctx, a.pool, texto(r.Params.Mes), roles.EsContador(ses.RolStaff))
	if err != nil {
		return nil, err
	}
	csv := cobros.PlanillaDeCheques(cs)
	if r.Params.Formato == nil || *r.Params.Formato != cuentasapi.Xlsx {
		return planillaArchivo{[]byte(csv)}, nil
	}
	b, err := planilla.XlsxDesdeCsv(csv, "Cheques")
	if err != nil {
		return nil, err
	}
	return planillaArchivo{b}, nil
}
