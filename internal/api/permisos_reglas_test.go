package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Rules (encargo 125): an administrator adds, changes and takes them away;
// members see them and the simulator; a bad rule says what is wrong; a
// request that a rule asks two people for waits for the second yes.
func TestPermisoReglasRoutes(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	me := e.session(t, "p0dxD")
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colab-reglas", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	colab := e.session(t, "colab-reglas")
	key, err := e.store.CreateAgentKey(ctx, store.DefaultOrg, "claude-reglas", "h-reglas-api", store.RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sujeto := store.SujetoLlave(key.ID)
	if err := e.store.SetPermiso(ctx, store.DefaultOrg, sujeto, store.Permiso{Permiso: store.PermEffects, Modo: store.ModoAsk}, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	regla := `{"nombre":"Reintentar ramas de arreglo","quienTipo":"llaves","acciones":["reintentar_ejecucion"],"ramas":["fix/**"],"efecto":"permitir","activa":true,"horaDesde":-1,"horaHasta":-1}`
	if r, _ := e.do(t, "POST", "/api/permisos/reglas", regla, colab, nil); r.StatusCode != 403 {
		t.Fatalf("a collaborator added one: %d", r.StatusCode)
	}
	if r, body := e.do(t, "POST", "/api/permisos/reglas", `{"nombre":"x","quienTipo":"todos","acciones":["borrar"],"efecto":"permitir"}`, me, nil); r.StatusCode != 400 || !strings.Contains(body, "not an action: borrar") {
		t.Fatalf("a bad rule: %d %s", r.StatusCode, body)
	}
	if r, body := e.do(t, "POST", "/api/permisos/reglas", `{"nombre":"x","quienTipo":"sujeto","quien":"mcp:9999","efecto":"negar"}`, me, nil); r.StatusCode != 400 || !strings.Contains(body, "who:") {
		t.Fatalf("a key that is none: %d %s", r.StatusCode, body)
	}
	r, body := e.do(t, "POST", "/api/permisos/reglas", regla, me, nil)
	var out store.PermisoRegla
	if r.StatusCode != 200 || json.Unmarshal([]byte(body), &out) != nil || out.ID == 0 || out.Personas != 1 || out.CreatedBy != "p0dxD" {
		t.Fatalf("added: %d %s", r.StatusCode, body)
	}
	r, body = e.do(t, "GET", "/api/permisos", "", colab, nil)
	var v PermisosView
	if r.StatusCode != 200 || json.Unmarshal([]byte(body), &v) != nil || len(v.Reglas) != 1 || len(v.Acciones) == 0 {
		t.Fatalf("a member sees: %d %s", r.StatusCode, body)
	}
	sim := func(rama string) map[string]store.PermisoSimulado {
		t.Helper()
		r, body := e.do(t, "GET", "/api/permisos/simular?sujeto="+sujeto+"&app=reglas-shop&rama="+rama, "", colab, nil)
		var s struct {
			Acciones []store.PermisoSimulado `json:"acciones"`
		}
		if r.StatusCode != 200 || json.Unmarshal([]byte(body), &s) != nil {
			t.Fatalf("simulator: %d %s", r.StatusCode, body)
		}
		m := map[string]store.PermisoSimulado{}
		for _, a := range s.Acciones {
			m[a.Accion] = a
		}
		return m
	}
	if a := sim("fix/carrito"); a[store.AccReintentar].Efecto != store.EfectoPermitir || a[store.AccReintentar].Regla.ID != out.ID || a[store.AccReiniciar].Efecto != store.EfectoPedir {
		t.Fatalf("simulator, fix branch: %+v", a)
	}
	if a := sim("main"); a[store.AccReintentar].Efecto != store.EfectoPedir || !a[store.AccReintentar].Regla.Omision {
		t.Fatalf("simulator, another branch: %+v", a)
	}
	if r, _ := e.do(t, "GET", "/api/permisos/simular?sujeto=mcp:9999&app=reglas-shop", "", colab, nil); r.StatusCode != 404 {
		t.Fatalf("simulator, a key that is none: %d", r.StatusCode)
	}
	upd := strings.Replace(regla, `"permitir"`, `"pedir","personas":2`, 1)
	if r, body := e.do(t, "PUT", fmt.Sprintf("/api/permisos/reglas/%d", out.ID), upd, me, nil); r.StatusCode != 200 || !strings.Contains(body, `"personas":2`) {
		t.Fatalf("changed: %d %s", r.StatusCode, body)
	}
	if a := sim("fix/carrito"); a[store.AccReintentar].Efecto != store.EfectoPedir || a[store.AccReintentar].Personas != 2 {
		t.Fatalf("simulator, two people: %+v", a)
	}

	// Two people: the first yes counts and waits; the same person again is refused.
	p, err := e.store.PedirPermiso(ctx, store.PermisoPedido{OrgID: store.DefaultOrg, Sujeto: sujeto, Permiso: store.PermEffects, App: "reglas-shop",
		Accion: "retry:5", Que: "reintentar la 5", AskedBy: "claude-reglas", Personas: 2, Regla: "Reintentar ramas de arreglo"})
	if err != nil {
		t.Fatal(err)
	}
	if r, body := e.do(t, "POST", fmt.Sprintf("/api/permisos/pedidos/%d", p.ID), `{"answer":"once"}`, me, nil); r.StatusCode != 200 || !strings.Contains(body, `"faltan":1`) || !strings.Contains(body, `"dado":null`) {
		t.Fatalf("the first yes: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "POST", fmt.Sprintf("/api/permisos/pedidos/%d", p.ID), `{"answer":"once"}`, me, nil); r.StatusCode != 409 {
		t.Fatalf("the same person twice: %d", r.StatusCode)
	}

	if r, _ := e.do(t, "DELETE", fmt.Sprintf("/api/permisos/reglas/%d", out.ID), "", me, nil); r.StatusCode != 204 {
		t.Fatalf("deleted: %d", r.StatusCode)
	}
	if r, _ := e.do(t, "DELETE", fmt.Sprintf("/api/permisos/reglas/%d", out.ID), "", me, nil); r.StatusCode != 404 {
		t.Fatalf("deleted twice: %d", r.StatusCode)
	}
}
