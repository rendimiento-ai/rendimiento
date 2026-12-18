package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// osvPrueba answers one advisory on lodash 4.17.20, fixed in 4.17.21.
type osvPrueba struct{}

func (osvPrueba) Lote(_ context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, error) {
	out := make([][]osv.AvisoLote, len(qs))
	for i, q := range qs {
		if q.Ecosistema == "npm" && q.Paquete == "lodash" && q.Version == "4.17.20" {
			out[i] = []osv.AvisoLote{{Aviso: osv.Aviso{ID: "GHSA-prueba-0001", Resumen: "Prototype pollution in lodash", Severidad: "HIGH"},
				Arreglos: []string{"4.17.21"}}}
		}
	}
	return out, nil
}

// An advisory on a dependency two test apps use marks both, with the total
// cost; «Send an agent» opens two encargos, first in the queue; «Deploy to
// all now» integrates the two that passed, at once, and only a person
// presses it; one that fails its verification passes to another agent with
// its context (encargo 170).
func TestSeguridadAgente(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}
	sp.Default()
	apps := map[string]*store.App{}
	for i, n := range []string{"seg-uno", "seg-dos", "seg-tres"} {
		a := &store.App{Name: n, Repo: "p0dxD/" + n, DefaultBranch: "main", Spec: sp}
		if err := e.store.CreateApp(ctx, a); err != nil {
			t.Fatal(err)
		}
		apps[n] = a
		version := "4.17.20"
		if n == "seg-tres" {
			version = "4.17.21" // already fixed: not affected
		}
		deps := []revision.Dep{{Ecosistema: "npm", Paquete: "lodash", Version: version, Archivo: "package-lock.json"}}
		if n == "seg-uno" {
			deps = append(deps, revision.Dep{Ecosistema: revision.Runtime, Paquete: "java", Version: "10", Archivo: "Dockerfile"})
		}
		if err := e.store.GuardarInventario(ctx, a.ID, int64(i+1), "abc123", deps); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetMember(ctx, store.DefaultOrg, "mira", store.MemberGuest, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	colabora, mira := e.session(t, "colabora"), e.session(t, "mira")
	agente := &agentes.Seguridad{Store: e.store, OSV: osvPrueba{}, Est: e.s.estimador(), Lang: "es"}
	e.s.Seguridad = agente
	var integradas []string
	e.s.Integrar = func(_ context.Context, a *store.App, branch, _ string) (*store.Run, error) {
		integradas = append(integradas, a.Name+" "+branch)
		r := &store.Run{AppID: a.ID, SHA: "merge0000", Branch: "main", Event: "push", Deploy: true}
		return r, e.store.CreateRun(ctx, r, nil)
	}

	if n, err := agente.Vigilar(ctx); err != nil || n != 1 {
		t.Fatalf("looking: %d %v", n, err)
	}
	var avisos []AvisoSeguridadView
	res, body := e.do(t, "GET", "/api/seguridad/avisos", "", colabora, nil)
	if res.StatusCode != 200 || json.Unmarshal([]byte(body), &avisos) != nil || len(avisos) != 1 {
		t.Fatalf("the advisories: %d %s", res.StatusCode, body)
	}
	a := avisos[0]
	if a.Aviso != "GHSA-prueba-0001" || a.Gravedad != "alta" || a.Arreglo != "4.17.21" || len(a.Apps) != 2 || !a.Puede {
		t.Fatalf("the advisory: %+v", a)
	}
	set, _ := e.store.AISettingsOf(ctx, store.DefaultOrg)
	uno, _ := e.s.estimador().Precio(ctx, set, 2)
	if a.CostoMicros != 2*uno || uno <= 0 {
		t.Fatalf("the total cost: %d, want 2 × %d", a.CostoMicros, uno)
	}
	// A guest sees it but may not act on it.
	res, body = e.do(t, "GET", "/api/seguridad/avisos", "", mira, nil)
	if res.StatusCode != 200 || !strings.Contains(body, `"puede":false`) {
		t.Fatalf("a guest: %d %s", res.StatusCode, body)
	}
	if res, _ := e.do(t, "POST", fmt.Sprintf("/api/seguridad/avisos/%d/mandar", a.ID), "", mira, nil); res.StatusCode == 200 {
		t.Fatal("a guest sent agents")
	}

	// An ordinary encargo sent earlier waits behind the security fixes.
	antes, err := e.store.CreateEncargo(ctx, store.Encargo{Title: "Otra cosa", App: "seg-uno", CreatedBy: "p0dxD", OrgID: store.DefaultOrg})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.DoEncargos(ctx, store.DefaultOrg, []int64{antes.ID}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	var m agentes.Mandado
	res, body = e.do(t, "POST", fmt.Sprintf("/api/seguridad/avisos/%d/mandar", a.ID), "", colabora, nil)
	if res.StatusCode != 200 || json.Unmarshal([]byte(body), &m) != nil || len(m.Encargos) != 2 || m.CostoMicros != 2*uno {
		t.Fatalf("send an agent: %d %s", res.StatusCode, body)
	}
	encs := map[string]store.Encargo{}
	for _, id := range m.Encargos {
		enc, err := e.store.Encargo(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if !enc.DoNow || !strings.Contains(enc.Body, "GHSA-prueba-0001") || !strings.Contains(enc.Body, "4.17.21") || !strings.HasPrefix(enc.Title, "Seguridad: arreglar") {
			t.Fatalf("the encargo: %+v", enc)
		}
		encs[enc.App] = enc
	}
	q, err := e.store.CoderQueue(ctx, store.DefaultOrg)
	if err == nil && len(q) > 0 && q[0].ID == antes.ID {
		t.Fatalf("the ordinary encargo goes before the security fixes: %+v", q[0])
	}
	// Sending again opens nothing new.
	res, body = e.do(t, "POST", fmt.Sprintf("/api/seguridad/avisos/%d/mandar", a.ID), "", colabora, nil)
	if res.StatusCode != 200 || !strings.Contains(body, `"encargos":[]`) {
		t.Fatalf("send again: %d %s", res.StatusCode, body)
	}

	// Both agents deliver, and their branches pass.
	k, err := e.store.CreateAgentKey(ctx, store.DefaultOrg, "agente de código", hashToken(randomToken()), store.RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := e.store.TakeCargo(ctx, k.ID, "arreglar lodash")
	for app, enc := range encs {
		if _, err := e.store.TakeEncargo(ctx, enc.ID, k.ID, c.ID, k.Name); err != nil {
			t.Fatal(err)
		}
		r := &store.Run{AppID: apps[app].ID, SHA: "fix0000" + app, Branch: store.RamaDeEncargo(enc), Event: "push"}
		if err := e.store.CreateRun(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
		if err := e.store.FinishRun(ctx, r.ID, store.RunSucceeded, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := e.store.DeliverEncargo(ctx, enc.ID, k.ID, k.Name, "Subí lodash a 4.17.21.", nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := agente.Seguir(ctx); err != nil {
		t.Fatal(err)
	}
	res, body = e.do(t, "GET", "/api/seguridad/avisos", "", colabora, nil)
	if json.Unmarshal([]byte(body), &avisos) != nil || avisos[0].Listas != 2 {
		t.Fatalf("ready: %d %s", res.StatusCode, body)
	}

	// An agent's key cannot press «Deploy to all now»: it is a person's.
	tok := randomToken()
	if _, err := e.store.CreateAgentKey(ctx, store.DefaultOrg, "un agente", hashToken(tok), store.RoleAdmin, nil, "p0dxD", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if res, body := e.do(t, "POST", fmt.Sprintf("/api/seguridad/avisos/%d/desplegar", a.ID), "", nil, map[string]string{"Authorization": "Bearer " + tok}); res.StatusCode != 401 {
		t.Fatalf("an agent pressed it: %d %s", res.StatusCode, body)
	}
	if len(integradas) != 0 {
		t.Fatalf("integrated without a person: %v", integradas)
	}
	res, body = e.do(t, "POST", fmt.Sprintf("/api/seguridad/avisos/%d/desplegar", a.ID), "", colabora, nil)
	if res.StatusCode != 200 || len(integradas) != 2 || strings.Contains(body, `"error"`) {
		t.Fatalf("deploy to all now: %d %s %v", res.StatusCode, body, integradas)
	}
	for app, enc := range encs {
		got, _ := e.store.Encargo(ctx, enc.ID)
		if got.Status != store.EncargoReviewed {
			t.Fatalf("%s's encargo after deploying: %s", app, got.Status)
		}
	}

	// seg-uno's release passes its verification; seg-dos's fails, and its
	// fix passes to another agent with what the first tried and why.
	for app, status := range map[string]string{"seg-uno": store.VerifyPassed, "seg-dos": store.VerifyFailed} {
		run, _ := e.store.LastRunOf(ctx, apps[app].ID, "main")
		rel := &store.Release{AppID: apps[app].ID, RunID: &run.ID, SHA: run.SHA, Images: map[string]string{}, Spec: sp}
		if err := e.store.CreateRelease(ctx, rel); err != nil {
			t.Fatal(err)
		}
		if err := e.store.SetVerification(ctx, rel.ID, status, "web no responde en /healthz"); err != nil {
			t.Fatal(err)
		}
	}
	if err := agente.Seguir(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := e.store.AvisoSeguridad(ctx, store.DefaultOrg, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	estados := map[string]store.SegApp{}
	for _, x := range v.Apps {
		estados[x.App] = x
	}
	if estados["seg-uno"].Estado != store.SegAppDesplegada {
		t.Fatalf("seg-uno: %+v", estados["seg-uno"])
	}
	dos := estados["seg-dos"]
	if dos.Estado != store.SegAppConOtro || dos.EncargoID == nil || *dos.EncargoID == encs["seg-dos"].ID || dos.Intentos != 2 {
		t.Fatalf("seg-dos: %+v", dos)
	}
	otro, err := e.store.Encargo(ctx, *dos.EncargoID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GHSA-prueba-0001", "Subí lodash a 4.17.21.", "no pasó su verificación", "web no responde en /healthz", store.RamaDeEncargo(encs["seg-dos"])} {
		if !strings.Contains(otro.Body, want) {
			t.Fatalf("the other agent's encargo lacks %q:\n%s", want, otro.Body)
		}
	}
	if !otro.DoNow || !otro.ByAgent {
		t.Fatalf("the other agent's encargo: %+v", otro)
	}

	// seg-dos's default branch takes the fix: the advisory closes once no
	// app runs the version.
	for _, app := range []string{"seg-uno", "seg-dos"} {
		if err := e.store.GuardarInventario(ctx, apps[app].ID, 10, "def456", []revision.Dep{{Ecosistema: "npm", Paquete: "lodash", Version: "4.17.21"}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := agente.Vigilar(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.store.AvisoSeguridad(ctx, store.DefaultOrg, a.ID); v.Estado != store.SegCerrado {
		t.Fatalf("after the fixes: %+v", v)
	}
}

// An agent's suggestion is crossed with what the apps run: only the apps
// that run Java 10 are marked, whatever it names (encargo 170).
func TestSeguridadSugerencia(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}
	sp.Default()
	for i, v := range []string{"10", "21", "10"} {
		a := &store.App{Name: fmt.Sprintf("java-%d", i), Repo: fmt.Sprintf("p0dxD/java-%d", i), DefaultBranch: "main", Spec: sp}
		if err := e.store.CreateApp(ctx, a); err != nil {
			t.Fatal(err)
		}
		if err := e.store.GuardarInventario(ctx, a.ID, int64(i+1), "abc", []revision.Dep{{Ecosistema: revision.Runtime, Paquete: "java", Version: v, Archivo: "Dockerfile"}}); err != nil {
			t.Fatal(err)
		}
	}
	agente := &agentes.Seguridad{Store: e.store, Est: e.s.estimador(), Lang: "es"}
	got, err := agente.Sugerir(ctx, store.DefaultOrg, agentes.Sugerencia{Ecosistema: revision.Runtime, Paquete: "java", Afectadas: "10", ActualizarA: "21",
		Apps: []string{"java-0", "java-1"}, Razon: "CVE de prueba en Java 10", Urgencia: "alta"}, "un agente")
	if err != nil {
		t.Fatal(err)
	}
	if got.Fuente != store.SegFuenteAgente || got.Gravedad != "alta" || got.SugeridoPor != "un agente" || len(got.Apps) != 1 || got.Apps[0].App != "java-0" {
		t.Fatalf("the suggestion: %+v", got)
	}
	// With no app named, every app that runs it.
	got, err = agente.Sugerir(ctx, store.DefaultOrg, agentes.Sugerencia{Ecosistema: revision.Runtime, Paquete: "java", Afectadas: "10", Razon: "CVE de prueba en Java 10"}, "un agente")
	if err != nil || len(got.Apps) != 2 {
		t.Fatalf("everywhere: %+v %v", got, err)
	}
	if _, err := agente.Sugerir(ctx, store.DefaultOrg, agentes.Sugerencia{Ecosistema: "npm", Paquete: "lodash"}, "un agente"); err == nil {
		t.Fatal("a suggestion with no reason was kept")
	}
}
