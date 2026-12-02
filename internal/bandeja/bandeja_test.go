package bandeja

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/abiertas"
	"github.com/rendimiento-ai/rendimiento/internal/choques"
)

func rama(name, sha string, encargo int64, status string, moved time.Time) abiertas.Rama {
	return abiertas.Rama{Name: name, SHA: sha, Encargo: encargo, Moved: moved, Run: &abiertas.Run{ID: int64(len(name)), SHA: sha, Status: status}}
}

// The inbox: only branches whose last run passed on their head, the clean
// ones first, each app's encargos in the order of their conflicts, and
// what each touches and says.
func TestBuild(t *testing.T) {
	t0 := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	verdad := true
	viejo := rama("viejo-commit", "b2", 0, "succeeded", t0)
	viejo.Run.SHA = "b1" // its run is of an older commit
	choca := rama("choca-con-main", "c1", 0, "succeeded", t0)
	choca.Conflicts = &verdad
	borrador := rama("borrador", "d1", 0, "succeeded", t0)
	borrador.Draft = true
	reno := rama("renovate/react-18.x", "r1", 0, "succeeded", t0.Add(3*time.Hour))
	reno.Renovate, reno.Title = true, "Update react to v18.3.1"

	rend := App{
		Name: "rendimiento-ai", Merges: true,
		Abiertas: &abiertas.Abiertas{Ramas: []abiertas.Rama{
			rama("feature/encargo-71-requests", "e71", 71, "succeeded", t0.Add(2*time.Hour)),
			rama("feature/encargo-70-candado", "e70", 70, "succeeded", t0.Add(time.Hour)),
			rama("feature/encargo-69-heft", "e69", 69, "succeeded", t0),
			rama("fallo", "f1", 0, "failed", t0), viejo, choca, borrador, reno,
		}},
		Choques: &choques.Mapa{Encargos: []choques.Encargo{
			{Encargo: 71, SHA: "e71", Turn: 1, Clean: true},
			{Encargo: 70, SHA: "e70", Turn: 2, Clean: true},
			{Encargo: 69, SHA: "e69", Turn: 3, Con: []choques.Choque{{Encargo: 70, Files: []string{"q.go"}}}, Despues: []int64{70}},
		}},
		Files: map[string][]string{
			"e71": {"internal/pipeline/recursos.go", "internal/pipeline/recursos_test.go"},
			"e70": {"internal/store/migrations/0079_candado.sql", "internal/store/cola.go"},
			"r1":  {"web/package.json", "web/package-lock.json"},
		},
		Summary: map[string]string{"feature/encargo-71-requests": "Capacity: one count of requests."},
		Titles:  map[int64]string{71: "Una sola cuenta de requests", 70: "Candado con fencing", 69: "HEFT"},
	}
	goc := App{Name: "goconcalma", Merges: false, Abiertas: &abiertas.Abiertas{Ramas: []abiertas.Rama{rama("feature/x", "g1", 0, "succeeded", t0)}}}

	b := Build([]App{rend, goc})
	var got []string
	for _, it := range b.Items {
		got = append(got, it.Branch)
	}
	want := []string{"feature/encargo-71-requests", "feature/encargo-70-candado", "renovate/react-18.x", "feature/x", "feature/encargo-69-heft", "choca-con-main"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order:\n got %v\nwant %v", got, want)
	}
	// goconcalma does not merge by itself: its clean branch is not counted.
	if b.Limpias != 3 {
		t.Errorf("limpias = %d, want 3", b.Limpias)
	}
	by := map[string]Item{}
	for _, it := range b.Items {
		by[it.Branch] = it
	}
	if it := by["feature/encargo-71-requests"]; it.Title != "Una sola cuenta de requests" || it.Summary != "Capacity: one count of requests." || !slices.Equal(it.Toca, []string{}) || !it.Clean {
		t.Errorf("71: %+v", it)
	}
	if it := by["feature/encargo-70-candado"]; !slices.Equal(it.Toca, []string{TocaMigracion}) {
		t.Errorf("70 touches %v", it.Toca)
	}
	if it := by["feature/encargo-69-heft"]; it.Clean || len(it.Con) != 1 || !slices.Equal(it.Despues, []int64{70}) || len(it.Toca) != 0 {
		t.Errorf("69: %+v", it)
	}
	if it := by["renovate/react-18.x"]; !it.Renovate || it.Title != "Update react to v18.3.1" || !slices.Equal(it.Toca, []string{TocaDependencias, TocaInterfaz}) {
		t.Errorf("renovate: %+v", it)
	}
	if it := by["choca-con-main"]; it.Clean || it.Main == nil {
		t.Errorf("conflicts with main: %+v", it)
	}
	if it := by["feature/x"]; it.Merges || !it.Clean {
		t.Errorf("goconcalma: %+v", it)
	}
}

// What a branch touches, by its files.
func TestToca(t *testing.T) {
	cases := []struct {
		files []string
		want  []string
	}{
		{nil, []string{}},
		{[]string{"docs/content/guide/ruta.md", "cambios/x.md"}, []string{TocaLibro}},
		{[]string{"internal/x/x_test.go", "web/e2e/a.spec.ts"}, []string{TocaPruebas}},
		{[]string{"internal/store/migrations/0078_x.sql", "internal/store/x.go"}, []string{TocaMigracion}},
		{[]string{"src/main/resources/db/migration/V16__grupos.sql"}, []string{TocaMigracion}},
		{[]string{"deploy/rbac.yaml", "rendimiento.yaml"}, []string{TocaDeploy}},
		{[]string{"go.mod", "go.sum"}, []string{TocaDependencias}},
		{[]string{"web/src/pages/Ruta.tsx", "internal/api/ruta.go"}, []string{TocaInterfaz}},
		{[]string{"internal/pipeline/kube.go"}, []string{}},
	}
	for _, c := range cases {
		if got := Toca(c.files); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.files, got, c.want)
		}
	}
}

// What a change says of itself, as plain text, and an encargo's result.
func TestResumen(t *testing.T) {
	got := Resumen("- **Capacity:** the busy measure counts `init` containers.\n- **Ruta:** it says who has a to-do.\n", 280)
	if got != "Capacity: the busy measure counts init containers. Ruta: it says who has a to-do." {
		t.Errorf("resumen: %q", got)
	}
	if got := Resumen(strings.Repeat("palabra ", 100), 40); len([]rune(got)) > 41 || !strings.HasSuffix(got, "…") {
		t.Errorf("cut: %q", got)
	}
	if got := ResumenDeEncargo("**Qué hice:**\n- **Una sola cuenta.** `Pide` cuenta los sidecars.\n\n**Cómo lo comprobé:** pruebas.", 280); got != "Una sola cuenta. Pide cuenta los sidecars." {
		t.Errorf("encargo: %q", got)
	}
}
