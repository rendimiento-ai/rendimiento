package ruta

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// fakeSugeridor keeps the last suggestion and marks the apps it names
// (or, with none, two apps that run it).
type fakeSugeridor struct {
	got   []SugerenciaSeguridad
	quien string
}

func (f *fakeSugeridor) SugerirSeguridad(_ context.Context, _ int64, s SugerenciaSeguridad, quien string) (store.SegAviso, error) {
	f.got, f.quien = append(f.got, s), quien
	a := store.SegAviso{ID: 7, Aviso: "SUG-1", Estado: store.SegAbierto, Gravedad: "alta", Fuente: store.SegFuenteAgente}
	apps := s.Apps
	if len(apps) == 0 {
		apps = []string{"stocks", "otra"}
	}
	for _, n := range apps {
		a.Apps = append(a.Apps, store.SegApp{App: n, Version: "10", Estado: store.SegAppAfectada})
	}
	return a, nil
}

// An agent suggests an update with a cargo, and with permission to see the
// platform in each app it names; it learns only of those apps (encargo 170).
func TestSeguridadSugerir(t *testing.T) {
	m := &memory{keys: map[string]store.AgentKey{}}
	tok, h, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	m.keys[h] = store.AgentKey{ID: 1, Name: "vigía", Role: store.RoleCollaborator, ExpiresAt: time.Now().Add(time.Hour)}
	fp := &fakePlataforma{apps: []*store.App{{ID: 1, Name: "stocks", Repo: "o/stocks", DefaultBranch: "main"}}, runs: map[int64]*store.Run{}}
	sg := &fakeSugeridor{}
	perms := &fakePermisos{modos: map[string]string{store.PermPlatformRead: store.ModoAlways}, used: map[int64]bool{}}
	srv := httptest.NewServer((&Server{Store: m, Plataforma: fp, Permisos: perms, Seguridad: sg}).Handler())
	defer srv.Close()
	s, err := connect(t, srv.URL, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	in := map[string]any{"ecosistema": "runtime", "paquete": "java", "afectadas": "10", "actualizar_a": "21", "apps": []string{"stocks"},
		"razon": "CVE de prueba en Java 10", "urgencia": "alta"}
	if _, msg := call(t, s, "seguridad_sugerir", in); !strings.Contains(msg, "cargo") || len(sg.got) != 0 {
		t.Fatalf("without a cargo: %q", msg)
	}
	call(t, s, "cargo_tomar", map[string]any{"proposito": "Revisar Java 10"})
	if _, msg := call(t, s, "seguridad_sugerir", map[string]any{"ecosistema": "npm", "paquete": "lodash"}); !strings.Contains(msg, "razon") {
		t.Fatalf("without a reason: %q", msg)
	}
	out, msg := call(t, s, "seguridad_sugerir", in)
	if msg != "" || out["afectadas"] != float64(1) || out["gravedad"] != "alta" || sg.quien != "vigía" || sg.got[0].ActualizarA != "21" {
		t.Fatalf("seguridad_sugerir = %v %q", out, msg)
	}
	// With no app named, it learns how many, not which.
	delete(in, "apps")
	out, msg = call(t, s, "seguridad_sugerir", in)
	if apps, _ := out["apps"].([]any); msg != "" || out["afectadas"] != float64(2) || len(apps) != 0 {
		t.Fatalf("everywhere = %v %q", out, msg)
	}
	// Without permission to see the platform in an app it names, nothing.
	perms.modos[store.PermPlatformRead] = store.ModoOff
	in["apps"] = []string{"stocks"}
	if _, msg := call(t, s, "seguridad_sugerir", in); !strings.Contains(msg, "apagado") || len(sg.got) != 2 {
		t.Fatalf("permission off: %q", msg)
	}
}
