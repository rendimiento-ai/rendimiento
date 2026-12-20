package api

import (
	"net/http"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/rendimiento-ai/rendimiento/internal/medida"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
)

// medidasDesde is how far back the measures of a step count.
const medidasDesde = 60 * 24 * time.Hour

// pasoMedido is one test or task on one architecture: what it asks for, what
// it used and what it would ask for.
type pasoMedido struct {
	Paso string `json:"paso"`
	Arch string `json:"arch,omitempty"` // "" before its first measure
	// Necesita is how many good runs it takes before the use counts.
	Necesita int `json:"necesita"`
	medida.Estimado
}

// medidaDeApp is the section «What its steps use» of an app's Runs tab.
type medidaDeApp struct {
	// Metricas is false when the platform has no metrics store: nothing is
	// measured.
	Metricas bool         `json:"metricas"`
	Pasos    []pasoMedido `json:"pasos"`
}

// appMedida shows what each test and task of an app used in its last runs
// and what it would ask for (encargo 189). It only shows: what each one
// asks for stays as rendimiento.yaml says.
func (s *Server) appMedida(w http.ResponseWriter, r *http.Request, _ string) {
	app := s.app(w, r)
	if app == nil {
		return
	}
	ms, err := s.Store.MedidasDeApp(r.Context(), app.ID, time.Now().Add(-medidasDesde))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var mayor func(string) (int64, int64)
	if s.Capacity != nil {
		mayor = s.Capacity.Mayor
	}
	writeJSON(w, medidaDeApp{Metricas: s.Metrics != nil, Pasos: pasosMedidos(pipeline.Plan(app.Name, "", app.Spec), ms, mayor)})
}

// pasosMedidos are the tests and tasks of an app's plan, in its order, each
// with one row per architecture it was measured on, or one that says what
// it declares when it never was. mayor (nil: unknown) is the largest node
// of an architecture that takes runs.
func pasosMedidos(plan []pipeline.Step, ms []medida.Medida, mayor func(string) (int64, int64)) []pasoMedido {
	out := []pasoMedido{}
	for _, st := range plan {
		if st.Kind != pipeline.KindTest && st.Kind != pipeline.KindTask {
			continue
		}
		var archs []string
		muestras := map[string][]medida.Muestra{}
		reglas := map[string]medida.Reglas{}
		for _, m := range ms {
			if m.Paso != st.ID {
				continue
			}
			if muestras[m.Arch] == nil {
				archs = append(archs, m.Arch)
			}
			muestras[m.Arch] = append(muestras[m.Arch], m.Muestra)
			// It ran there, so a node that size takes it: the nodes «a
			// ratos» are not among those the capacity measures.
			r := reglas[m.Arch]
			reglas[m.Arch] = medida.Reglas{MaxCPU: max(r.MaxCPU, m.NodoCPU), MaxMemoria: max(r.MaxMemoria, m.NodoMemoria)}
		}
		if len(archs) == 0 {
			cpu, mem := cantidad(st.Resources.CPURequest), cantidad(st.Resources.MemRequest)
			c, b := cpu.MilliValue(), mem.Value()
			out = append(out, pasoMedido{Paso: st.ID, Necesita: medida.MinBuenas, Estimado: medida.Estimado{
				CPU:     medida.Recurso{Pide: c, Pediria: c, Porque: medida.Aprendiendo},
				Memoria: medida.Recurso{Pide: b, Pediria: b, Porque: medida.Aprendiendo}}})
		}
		for _, a := range archs {
			r := reglas[a]
			if mayor != nil {
				c, b := mayor(a)
				r.MaxCPU, r.MaxMemoria = max(r.MaxCPU, c), max(r.MaxMemoria, b)
			}
			out = append(out, pasoMedido{Paso: st.ID, Arch: a, Necesita: medida.MinBuenas, Estimado: medida.Estimar(muestras[a], r)})
		}
	}
	return out
}

// cantidad is a declared quantity; zero when it is empty or not one.
func cantidad(s string) resource.Quantity {
	q, _ := resource.ParseQuantity(s)
	return q
}
