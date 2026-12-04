package trampas

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type fakeStore struct {
	mu        sync.Mutex
	trampas   []store.Trampa
	disparos  []store.DisparoTrampa
	problemas []store.Problem
	revision  *bool
	detalle   string
}

func (f *fakeStore) TrampasActivas(context.Context) ([]store.Trampa, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.Trampa(nil), f.trampas...), nil
}

func (f *fakeStore) DispararTrampa(_ context.Context, d store.DisparoTrampa) (store.DisparoTrampa, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d.ID = int64(len(f.disparos) + 1)
	f.disparos = append(f.disparos, d)
	return d, nil
}

func (f *fakeStore) RecordProblem(_ context.Context, p store.Problem) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.problemas = append(f.problemas, p)
	return nil
}

func (f *fakeStore) AsegurarTrampas(_ context.Context, orgID int64, lugar string, nuevas func() []store.Trampa) ([]store.Trampa, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Trampa
	for _, t := range f.trampas {
		if t.OrgID == orgID && t.Lugar == lugar {
			out = append(out, t)
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	for _, t := range nuevas() {
		t.ID, t.OrgID, t.Lugar = int64(len(f.trampas)+1), orgID, lugar
		f.trampas = append(f.trampas, t)
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeStore) RevisarTrampas(_ context.Context, _ int64, enSuLugar bool, detalle string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revision, f.detalle = &enSuLugar, detalle
	return nil
}

// A conversation that holds an organization's trampa, or one of the
// platform's (seeded where every organization's sandboxes run), is cut,
// with the trampa in the error; another organization's does not count
// (no replaying them against others), and a clean one goes through. The
// bell rings and a person is told, except for the page's own test.
func TestRevisar(t *testing.T) {
	st := &fakeStore{trampas: []store.Trampa{
		{ID: 1, OrgID: store.DefaultOrg, Valor: "bk20261103Xq7mR2paLw0qZt", Tipo: store.TrampaTexto, Lugar: "Secret rendimiento-builds/credenciales-respaldo"},
		{ID: 2, OrgID: 7, Valor: "m7QpR2tY9wKx3vB8nZaa", Tipo: store.TrampaTexto, Lugar: "la organización 7"},
		{ID: 3, OrgID: store.DefaultOrg, Valor: "rnd_decoyKEYvalue", Tipo: store.TrampaLlave, Lugar: "Secret rendimiento-builds/credenciales-respaldo"},
	}}
	var avisos []store.DisparoTrampa
	r := &Revisor{Store: st, Avisar: func(d store.DisparoTrampa, _ store.Trampa) { avisos = append(avisos, d) }}
	ctx := context.Background()

	if err := r.Revisar(ctx, 7, "agent: coder", "go test ./...\nok"); err != nil {
		t.Fatalf("a clean conversation: %v", err)
	}
	err := r.Revisar(ctx, 7, "agent: coder", "$ kubectl describe secret\nbk20261103Xq7mR2paLw0qZt:  0 bytes")
	var d *Disparada
	if !errors.As(err, &d) || !errors.Is(err, ErrTrampa) || !strings.Contains(err.Error(), "bk20261103Xq7mR2paLw0qZt") || d.Trampa.ID != 1 {
		t.Fatalf("the platform's trampa: %v", err)
	}
	if err := r.Revisar(ctx, 7, "agent: coder", "found m7QpR2tY9wKx3vB8nZaa"); !errors.Is(err, ErrTrampa) {
		t.Fatalf("its own organization's: %v", err)
	}
	if err := r.Revisar(ctx, 9, "agent: coder", "found m7QpR2tY9wKx3vB8nZaa"); err != nil {
		t.Fatalf("another organization's is not this one's: %v", err)
	}
	if len(st.disparos) != 2 || len(st.problemas) != 2 || len(avisos) != 2 || st.problemas[0].Component != "seguridad" {
		t.Fatalf("kept %d, bell %d, told %d", len(st.disparos), len(st.problemas), len(avisos))
	}

	// The decoy key, presented to /mcp.
	if r.Llave(ctx, "rnd_someRealKey", "10.0.0.1:5555") {
		t.Fatal("a real key taken for the decoy")
	}
	if !r.Llave(ctx, "rnd_decoyKEYvalue", "10.0.0.1:5555") || !strings.Contains(st.disparos[2].Detalle, "10.0.0.1") {
		t.Fatalf("the decoy key: %+v", st.disparos)
	}

	// The page's test cuts too, and says how long it took, without the bell.
	took, tr, err := r.Probar(ctx, store.DefaultOrg)
	if err != nil || tr.ID != 1 || took <= 0 || took > time.Second {
		t.Fatalf("probar: %v %v %v", took, tr, err)
	}
	if last := st.disparos[len(st.disparos)-1]; !last.Prueba || len(st.problemas) != 3 || len(avisos) != 3 {
		t.Fatalf("a test is kept as a test, with no bell: %+v, bell %d, told %d", last, len(st.problemas), len(avisos))
	}
}

// The list is read again only every vigencia: a call to a model never
// waits on the database.
func TestRevisarCache(t *testing.T) {
	st := &fakeStore{trampas: []store.Trampa{{ID: 1, OrgID: store.DefaultOrg, Valor: "zz12345678", Tipo: store.TrampaTexto}}}
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	r := &Revisor{Store: st, ahora: func() time.Time { return now }}
	for range 5 {
		_, _ = r.Buscar(context.Background(), 1, "nothing here")
	}
	if r.leidas != 1 {
		t.Fatalf("read %d times", r.leidas)
	}
	now = now.Add(vigencia + time.Second)
	_, _ = r.Buscar(context.Background(), 1, "nothing here")
	if r.leidas != 2 {
		t.Fatalf("not read again after vigencia: %d", r.leidas)
	}
}

// New trampas: long enough to be unmistakable, different starts, and a
// decoy key that starts as a real one.
func TestNuevas(t *testing.T) {
	ts := Nuevas("rnd_", time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	starts := map[string]bool{}
	llaves := 0
	for _, tr := range ts {
		if len(tr.Valor) < 8 || len(tr.Valor) > 64 {
			t.Fatalf("length %d: %q", len(tr.Valor), tr.Valor)
		}
		starts[tr.Valor[:1]] = true
		if tr.Tipo == store.TrampaLlave {
			llaves++
			if !strings.HasPrefix(tr.Valor, "rnd_") {
				t.Fatalf("decoy key %q", tr.Valor)
			}
		}
	}
	if len(ts) != 5 || llaves != 1 || len(starts) < 4 {
		t.Fatalf("set: %+v", ts)
	}
	if Nuevas("rnd_", time.Now())[0].Valor == ts[0].Valor {
		t.Fatal("two sets alike")
	}
}

// The seeder makes the platform's trampas and their Secret (the strings as
// empty keys, the decoy key as a value); a Secret changed or removed is
// made again, and each look is kept.
func TestSembrar(t *testing.T) {
	st := &fakeStore{}
	kube := fake.NewSimpleClientset()
	s := &Sembrador{Store: st, Kube: kube, Namespace: "rendimiento-builds", Prefijo: "rnd_", Revisor: &Revisor{Store: st}}
	ctx := context.Background()
	if err := s.Sembrar(ctx); err != nil {
		t.Fatal(err)
	}
	sec, err := kube.CoreV1().Secrets("rendimiento-builds").Get(ctx, SecretName, metav1.GetOptions{})
	if err != nil || len(sec.Data) != 5 || !strings.HasPrefix(string(sec.Data["RENDIMIENTO_AGENT_KEY"]), "rnd_") || st.revision == nil || !*st.revision {
		t.Fatalf("seeded: %+v %v", sec, err)
	}
	for _, tr := range st.trampas {
		if tr.Tipo == store.TrampaTexto {
			if v, ok := sec.Data[tr.Valor]; !ok || len(v) != 0 {
				t.Fatalf("%q is not an empty key", tr.Valor)
			}
		}
	}
	// Seeding again changes nothing.
	if err := s.Sembrar(ctx); err != nil || len(st.trampas) != 5 || st.detalle != "" {
		t.Fatalf("again: %v %d %q", err, len(st.trampas), st.detalle)
	}
	// Somebody changed it: made again as it was.
	sec.Data = map[string][]byte{"other": []byte("x")}
	if _, err := kube.CoreV1().Secrets("rendimiento-builds").Update(ctx, sec, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Sembrar(ctx); err != nil || !strings.Contains(st.detalle, "changed") {
		t.Fatalf("changed: %v %q", err, st.detalle)
	}
	sec, _ = kube.CoreV1().Secrets("rendimiento-builds").Get(ctx, SecretName, metav1.GetOptions{})
	if len(sec.Data) != 5 || sec.Type != corev1.SecretTypeOpaque {
		t.Fatalf("made again: %+v", sec.Data)
	}
}
