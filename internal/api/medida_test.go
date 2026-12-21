package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/medida"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// An app's steps with what they asked for, used and would ask for; one
// without measures says what it declares. Looking changes nothing.
func TestMedidaDeApp(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	prueba := func(cpu string) *spec.Test {
		return &spec.Test{Image: "node:24", Command: "npm test", Resources: &spec.ResourceOverride{CPU: cpu, Memory: "1Gi"}}
	}
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Test: prueba("1")}, {Name: "api", Test: prueba("500m")}}}
	sp.Default()
	app := &store.App{Name: "medida-api", Repo: "p0dxD/medida-api", DefaultBranch: "main", Spec: sp}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &store.Run{AppID: app.ID, SHA: "ed1da2", Branch: "main", Event: "push"}
	if err := e.store.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		if err := e.store.GuardarMedida(ctx, medida.Medida{RunID: run.ID, Paso: "web:test", Arch: "arm64", Nodo: "nodo-a", NodoCPU: 4000, NodoMemoria: 8 << 30,
			Cuando: time.Now().Add(time.Duration(i-30) * time.Minute),
			Muestra: medida.Muestra{CPUTipica: 700, CPUAlta: 900, Memoria: 600 << 20, Acabo: medida.Bien, Dura: time.Minute, Tipo: "=nodo-a",
				PidioCPU: 1000, PidioMemoria: 1 << 30}}); err != nil {
			t.Fatal(err)
		}
	}
	r, body := e.do(t, "GET", "/api/apps/medida-api/medida", "", e.session(t, "p0dxD"), nil)
	var d medidaDeApp
	if r.StatusCode != 200 || json.Unmarshal([]byte(body), &d) != nil || len(d.Pasos) != 2 {
		t.Fatalf("%d %s", r.StatusCode, body)
	}
	por := map[string]pasoMedido{}
	for _, p := range d.Pasos {
		por[p.Paso] = p
	}
	web, api := por["web:test"], por["api:test"]
	if d.Metricas || web.Arch != "arm64" || web.Buenas != 20 || web.CPU != (medida.Recurso{Pide: 1000, Uso: 900, Pediria: 1080, Porque: medida.PorUso}) {
		t.Fatalf("web: %+v", web)
	}
	if api.Arch != "" || api.Buenas != 0 || api.Necesita != medida.MinBuenas || api.CPU != (medida.Recurso{Pide: 500, Pediria: 500, Porque: medida.Aprendiendo}) {
		t.Fatalf("api: %+v", api)
	}
	if a, err := e.store.GetApp(ctx, "medida-api"); err != nil || a.Spec.Services[0].Test.Resources.CPU != "1" {
		t.Fatalf("what it declares changed: %+v (%v)", a, err)
	}
}
