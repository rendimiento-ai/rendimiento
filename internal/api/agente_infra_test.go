package api

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/infra"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The infrastructure agent on the Environment page: anyone of the platform
// reads what it saw; an administrator looks now, says yes to an action or
// «not now», and changes its mode; «Para usted» lists what waits for a yes.
func TestAgenteInfra(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora-infra", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	admin, colabora := e.session(t, "p0dxD"), e.session(t, "colabora-infra")
	ready := []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}
	k := k8sfake.NewSimpleClientset(
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "nodo-infra"}, Status: corev1.NodeStatus{Conditions: ready}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "bk-pool", Namespace: "bk"}, Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "bk"}}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "bk-0", Namespace: "bk", Labels: map[string]string{"app": "bk"}}, Spec: corev1.PodSpec{NodeName: "nodo-infra"},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{RestartCount: 14, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}}},
	)
	e.s.Infra = &infra.Agente{Store: e.store, Fuentes: infra.Fuentes{Kube: k, Buildkit: []string{"bk-pool.bk.svc.cluster.local"}}}
	vista := func(body string) AgenteInfraVista {
		t.Helper()
		var v AgenteInfraVista
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		return v
	}
	r, body := e.do(t, "GET", "/api/environment/agente", "", colabora, nil)
	if v := vista(body); r.StatusCode != 200 || !v.Disponible || v.Ajuste.Modo != store.InfraPedir || len(v.Hallazgos) != 0 {
		t.Fatalf("before a look: %d %s", r.StatusCode, body)
	}
	if r, _ := e.do(t, "POST", "/api/environment/agente/mirar", "", colabora, nil); r.StatusCode != 403 {
		t.Fatalf("a collaborator made it look: %d", r.StatusCode)
	}
	r, body = e.do(t, "POST", "/api/environment/agente/mirar", "", admin, nil)
	v := vista(body)
	if r.StatusCode != 200 || len(v.Hallazgos) != 1 || v.Hallazgos[0].Accion != infra.AccionReiniciarDemonio || v.Ajuste.Ultima == nil {
		t.Fatalf("a look: %d %s", r.StatusCode, body)
	}
	id := v.Hallazgos[0].ID
	// It waits for a yes in «Para usted», the administrator's only.
	var p Portada
	_, body = e.do(t, "GET", "/api/ruta/portada", "", admin, nil)
	if err := json.Unmarshal([]byte(body), &p); err != nil || len(p.Infra) != 1 || p.Infra[0].ID != id {
		t.Fatalf("for you: %v %s", err, body)
	}
	_, body = e.do(t, "GET", "/api/ruta/portada", "", colabora, nil)
	if err := json.Unmarshal([]byte(body), &p); err != nil || len(p.Infra) != 0 {
		t.Fatalf("a collaborator is asked: %s", body)
	}
	// «Not now» sets it aside.
	if r, _ := e.do(t, "POST", fmt.Sprintf("/api/environment/agente/hallazgos/%d/no-ahora", id), "", admin, nil); r.StatusCode != 200 {
		t.Fatalf("not now: %d", r.StatusCode)
	}
	_, body = e.do(t, "GET", "/api/ruta/portada", "", admin, nil)
	if err := json.Unmarshal([]byte(body), &p); err != nil || len(p.Infra) != 0 {
		t.Fatalf("set aside, still asked: %s", body)
	}
	// Only looking: no yes is taken.
	if r, _ := e.do(t, "PUT", "/api/environment/agente", `{"modo":"mirar"}`, admin, nil); r.StatusCode != 200 {
		t.Fatalf("mode: %d", r.StatusCode)
	}
	if r, _ := e.do(t, "POST", fmt.Sprintf("/api/environment/agente/hallazgos/%d/hacer", id), "", admin, nil); r.StatusCode != 409 {
		t.Fatalf("acted while only looking: %d", r.StatusCode)
	}
	if r, _ := e.do(t, "PUT", "/api/environment/agente", `{"modo":"todo"}`, admin, nil); r.StatusCode != 400 {
		t.Fatalf("a mode that is not: %d", r.StatusCode)
	}
	e.do(t, "PUT", "/api/environment/agente", `{"modo":"pedir"}`, admin, nil)
	r, body = e.do(t, "POST", fmt.Sprintf("/api/environment/agente/hallazgos/%d/hacer", id), "", admin, nil)
	v = vista(body)
	if r.StatusCode != 200 || len(v.Hallazgos) != 0 || len(v.Hechos) != 1 || v.Hechos[0].Por != "p0dxD" || !v.Hechos[0].OK {
		t.Fatalf("yes: %d %s", r.StatusCode, body)
	}
	if _, err := k.CoreV1().Pods("bk").Get(ctx, "bk-0", metav1.GetOptions{}); err == nil {
		t.Error("the daemon's pod is still there")
	}
	if r, _ := e.do(t, "POST", fmt.Sprintf("/api/environment/agente/hallazgos/%d/hacer", id), "", admin, nil); r.StatusCode != 404 {
		t.Fatalf("a closed finding again: %d", r.StatusCode)
	}
}

// A disk running out of room waits in «Para usted» in every mode, for the
// administrators only, until it is set aside.
func TestDiscoParaUsted(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	if err := e.store.SetMember(ctx, store.DefaultOrg, "colabora-disco", store.MemberCollaborator, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	e.s.Infra = &infra.Agente{Store: e.store}
	h := store.HallazgoInfra{Clave: "disco/nodo-disco", Tipo: infra.TipoDisco, Nodo: "nodo-disco", Datos: map[string]any{"librePct": 18, "aviso": 20}}
	nada := store.HallazgoInfra{Clave: "nodo/nodo-caido", Tipo: infra.TipoNodo, Nodo: "nodo-caido", Datos: map[string]any{}}
	if err := e.store.GuardarMiradaInfra(ctx, []store.HallazgoInfra{h, nada}, time.Now()); err != nil {
		t.Fatal(err)
	}
	ve := func(quien string) []store.HallazgoInfra {
		t.Helper()
		var p Portada
		_, body := e.do(t, "GET", "/api/ruta/portada", "", e.session(t, quien), nil)
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		return p.Infra
	}
	for _, modo := range store.InfraModos {
		if _, err := e.store.SetModoInfra(ctx, modo, "p0dxD"); err != nil {
			t.Fatal(err)
		}
		if got := ve("p0dxD"); len(got) != 1 || got[0].Nodo != "nodo-disco" {
			t.Fatalf("%s: %+v", modo, got)
		}
	}
	if got := ve("colabora-disco"); len(got) != 0 {
		t.Fatalf("a collaborator: %+v", got)
	}
	if err := e.store.NoAhoraInfra(ctx, ve("p0dxD")[0].ID, time.Now().Add(infra.NoAhora), "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if got := ve("p0dxD"); len(got) != 0 {
		t.Fatalf("set aside: %+v", got)
	}
}

// The store keeps one open finding per clave across looks, closes what a
// look no longer sees, and lists what was done, the newest first.
func TestGuardarMiradaInfra(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	st := e.store
	t0 := time.Now().Add(-2 * time.Hour)
	a := store.HallazgoInfra{Clave: "disco/n1", Tipo: "disco", Nodo: "n1", Datos: map[string]any{"librePct": 9}}
	b := store.HallazgoInfra{Clave: "nodo/n2", Tipo: "nodo", Nodo: "n2", Datos: map[string]any{}}
	if err := st.GuardarMiradaInfra(ctx, []store.HallazgoInfra{a, b}, t0); err != nil {
		t.Fatal(err)
	}
	a.Datos["librePct"] = 7
	if err := st.GuardarMiradaInfra(ctx, []store.HallazgoInfra{a}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	hs, err := st.HallazgosInfra(ctx)
	if err != nil || len(hs) != 1 || hs[0].Clave != "disco/n1" || hs[0].Datos["librePct"] != 7.0 || !hs[0].Primera.Before(hs[0].Ultima) {
		t.Fatalf("%v %+v", err, hs)
	}
	if err := st.GuardarMiradaInfra(ctx, nil, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if hs, _ := st.HallazgosInfra(ctx); len(hs) != 0 {
		t.Fatalf("an empty look closes all: %+v", hs)
	}
	for _, por := range []string{"", "ana"} {
		if _, err := st.AnotarHechoInfra(ctx, store.HechoInfra{Tipo: "demonio", Accion: "reiniciar-demonio", Por: por, OK: true, Datos: map[string]any{}}); err != nil {
			t.Fatal(err)
		}
	}
	if hs, err := st.HechosInfra(ctx, 10); err != nil || len(hs) != 2 || hs[0].Por != "ana" {
		t.Fatalf("%v %+v", err, hs)
	}
	aj, err := st.SetModoInfra(ctx, store.InfraSolo, "ana")
	if err != nil || aj.Modo != store.InfraSolo {
		t.Fatal(err)
	}
	if err := st.MarcarMiradaInfra(ctx, time.Now(), "metrics: down"); err != nil {
		t.Fatal(err)
	}
	if aj, _ := st.GetAjusteInfra(ctx); aj.Modo != store.InfraSolo || aj.Por != "ana" || aj.Error != "metrics: down" || aj.Ultima == nil {
		t.Fatalf("%+v", aj)
	}
}
