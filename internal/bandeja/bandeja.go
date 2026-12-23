// Package bandeja is the inbox «Para integrar» (Ruta 272): what is ready to
// merge in every app a person sees, in one list and in the order to merge
// it, so the person does not go from the runs to the Ruta to the pull
// requests for each branch. Agents work fast: one weekend left some forty
// branches at once.
//
// A branch is ready when its last run passed on its head commit. Each says
// in words what it changes (cambios/<branch>.md, else what its encargo
// delivered), what it touches (a migration, the deploy, the interface, only
// tests or only the book), and what it conflicts with. The ones that go in
// cleanly come first, each app's delivered encargos in the order of their
// conflicts (package choques), then the rest by age; a clean branch of an
// app that does not merge by itself comes after the ones merged from here.
// Build is pure.
package bandeja

import (
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/abiertas"
	"github.com/rendimiento-ai/rendimiento/internal/choques"
)

// What a branch touches, by its changed files.
const (
	TocaMigracion    = "migracion"    // a database migration
	TocaDeploy       = "deploy"       // how the app is built or deployed
	TocaDependencias = "dependencias" // its dependencies' versions
	TocaInterfaz     = "interfaz"     // the web interface
	TocaPruebas      = "pruebas"      // only tests
	TocaLibro        = "libro"        // only the book or other text
)

// Item is one branch ready to merge.
type Item struct {
	App    string `json:"app"`
	Branch string `json:"branch"`
	SHA    string `json:"sha"`
	// Title is its encargo's, its pull request's, or else the branch.
	Title string `json:"title"`
	// Summary is what it changes, in words ("" when nothing says).
	Summary string `json:"summary,omitempty"`
	Encargo int64  `json:"encargo,omitempty"`
	// Unproven is how many of the things its encargo asked for are not
	// proven: merging it marks the encargo reviewed, so the inbox asks.
	Unproven int   `json:"unproven,omitempty"`
	Renovate bool  `json:"renovate,omitempty"`
	PR       int   `json:"pr,omitempty"`
	Run      int64 `json:"run"`
	// Toca is what it touches (Toca*); empty when its files are not known.
	Toca []string `json:"toca"`
	// Main are the files where it conflicts with the default branch, and
	// Con the other ready encargos it conflicts with.
	Main []string         `json:"main,omitempty"`
	Con  []choques.Choque `json:"con,omitempty"`
	// Despues are the encargos to merge before it, that it conflicts with.
	Despues []int64 `json:"despues,omitempty"`
	// Clean: nothing known conflicts.
	Clean bool `json:"clean"`
	// Merges: the app merges by itself, so the inbox can merge it;
	// otherwise the person merges its pull request on the forja.
	Merges bool      `json:"merges"`
	Moved  time.Time `json:"moved"`
}

// Tope is how many of an app's delivered encargos wait for a person, and
// how many may (0: no limit).
type Tope struct {
	App       string `json:"app"`
	Esperando int    `json:"esperando"`
	Tope      int    `json:"tope"`
}

// Bandeja is the inbox.
type Bandeja struct {
	Items []Item `json:"items"`
	// Limpias is how many go in cleanly and can be merged from here.
	Limpias int    `json:"limpias"`
	Topes   []Tope `json:"topes"`
	// Partial: some app's branches could not be read.
	Partial bool `json:"partial,omitempty"`
}

// App is what Build needs of one app.
type App struct {
	Name     string
	Merges   bool
	Abiertas *abiertas.Abiertas
	// Choques is the map of its delivered encargos (nil: not known).
	Choques *choques.Mapa
	// Files are each ready branch's changed files, by head commit (missing:
	// not known), and Summary what each says it changes, by branch.
	Files   map[string][]string
	Summary map[string]string
	// Titles are its encargos' titles, by number.
	Titles map[int64]string
	// Unproven are how many phrases of each encargo are not proven.
	Unproven map[int64]int
}

// Listas are an app's branches ready to merge: the last run passed on the
// head commit; not a draft nor a fork's.
func Listas(a *abiertas.Abiertas) []abiertas.Rama {
	if a == nil {
		return nil
	}
	var out []abiertas.Rama
	for _, r := range a.Ramas {
		if r.Run == nil || r.Run.SHA != r.SHA || r.Run.Status != "succeeded" || r.Draft || r.Fork {
			continue
		}
		out = append(out, r)
	}
	return out
}

// Build makes the inbox of these apps.
func Build(apps []App) Bandeja {
	b := Bandeja{Items: []Item{}, Topes: []Tope{}}
	type ordered struct {
		it   Item
		turn int
	}
	var all []ordered
	for _, a := range apps {
		for _, r := range Listas(a.Abiertas) {
			it := Item{App: a.Name, Branch: r.Name, SHA: r.SHA, Encargo: r.Encargo, Renovate: r.Renovate, PR: r.PR, Run: r.Run.ID, Merges: a.Merges, Moved: r.Moved, Unproven: a.Unproven[r.Encargo]}
			it.Title = r.Title
			if t := a.Titles[r.Encargo]; t != "" {
				it.Title = t
			}
			if it.Title == "" {
				it.Title = r.Name
			}
			it.Summary = a.Summary[r.Name]
			files, known := a.Files[r.SHA]
			it.Toca = Toca(files)
			if !known {
				it.Toca = []string{}
			}
			turn := 1 << 20
			it.Clean = r.Conflicts == nil || !*r.Conflicts
			if a.Choques != nil && r.Encargo != 0 {
				if c, ok := a.Choques.Of(r.Encargo); ok && c.SHA == r.SHA {
					it.Main, it.Con, it.Despues = c.Main, c.Con, c.Despues
					it.Clean = it.Clean && len(c.Main) == 0 && len(c.Con) == 0
					turn = c.Turn
				}
			}
			if r.Conflicts != nil && *r.Conflicts && len(it.Main) == 0 {
				it.Main = []string{}
			}
			all = append(all, ordered{it, turn})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		x, y := all[i], all[j]
		// What can be merged from here and goes in cleanly first, then what
		// is clean but merged on the forja, then what conflicts.
		rank := func(it Item) int {
			switch {
			case it.Clean && it.Merges:
				return 0
			case it.Clean:
				return 1
			}
			return 2
		}
		if rx, ry := rank(x.it), rank(y.it); rx != ry {
			return rx < ry
		}
		if x.it.App != y.it.App {
			return x.it.App < y.it.App
		}
		if x.turn != y.turn {
			return x.turn < y.turn
		}
		return x.it.Moved.Before(y.it.Moved)
	})
	for _, o := range all {
		b.Items = append(b.Items, o.it)
		if o.it.Clean && o.it.Merges {
			b.Limpias++
		}
	}
	return b
}

var migracion = regexp.MustCompile(`(^|/)(migrations?|migrate|db/migration)/|(^|/)V[0-9]+(_[0-9]+)*__[^/]*\.sql$`)

// Toca is what a branch's changed files touch, most telling first.
func Toca(files []string) []string {
	out := []string{}
	if len(files) == 0 {
		return out
	}
	var mig, dep, deps, web bool
	pruebas, libro := true, true
	for _, f := range files {
		base := path.Base(f)
		switch {
		case migracion.MatchString(f):
			mig = true
		case strings.HasPrefix(f, "deploy/") || strings.HasPrefix(f, "helm/") || strings.HasPrefix(f, "k8s/") ||
			base == "rendimiento.yaml" || base == "Dockerfile" || strings.HasPrefix(f, ".github/workflows/"):
			dep = true
		case base == "go.mod" || base == "go.sum" || base == "package.json" || base == "package-lock.json" || base == "pom.xml" ||
			base == "requirements.txt" || base == "poetry.lock" || base == "yarn.lock" || base == "pnpm-lock.yaml" || base == "build.gradle":
			deps = true
		}
		if strings.HasPrefix(f, "web/") || strings.HasPrefix(f, "frontend/") || strings.HasSuffix(f, ".tsx") || strings.HasSuffix(f, ".vue") || strings.HasSuffix(f, ".css") {
			web = true
		}
		if !esPrueba(f) {
			pruebas = false
		}
		if !(strings.HasPrefix(f, "docs/") || strings.HasPrefix(f, "cambios/") || strings.HasSuffix(f, ".md")) {
			libro = false
		}
	}
	switch {
	case libro:
		return append(out, TocaLibro)
	case pruebas:
		return append(out, TocaPruebas)
	}
	for _, t := range []struct {
		on bool
		v  string
	}{{mig, TocaMigracion}, {dep, TocaDeploy}, {deps, TocaDependencias}, {web, TocaInterfaz}} {
		if t.on {
			out = append(out, t.v)
		}
	}
	return out
}

// esPrueba says whether a file is a test (or the book or changes notes,
// which a test-only branch may carry too).
func esPrueba(f string) bool {
	return strings.HasSuffix(f, "_test.go") || strings.Contains(f, ".spec.") || strings.Contains(f, ".test.") ||
		strings.Contains(f, "/e2e/") || strings.HasPrefix(f, "e2e/") || strings.Contains(f, "/test/") || strings.Contains(f, "/tests/") ||
		strings.HasPrefix(f, "cambios/") || strings.HasPrefix(f, "docs/")
}

// lineaCambio is a line of cambios/<branch>.md: «- **Capacity:** what is
// different now.»
var lineaCambio = regexp.MustCompile(`^\s*[-*]\s*(?:\*\*([^*]+)\*\*\s*)?(.*)$`)

// Resumen is what a change says of itself in cambios/<branch>.md, as plain
// text: its lines joined, without the Markdown, up to max characters.
func Resumen(cambios string, max int) string {
	var parts []string
	for _, l := range strings.Split(cambios, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		m := lineaCambio.FindStringSubmatch(l)
		t := strings.TrimSpace(l)
		if m != nil {
			t = strings.TrimSpace(strings.TrimSpace(m[1]) + " " + strings.TrimSpace(m[2]))
		}
		t = strings.NewReplacer("**", "", "`", "").Replace(t)
		parts = append(parts, t)
	}
	return corta(strings.Join(parts, " "), max)
}

// corta cuts s at max characters, at a word, with an ellipsis.
func corta(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	cut := string(r[:max])
	if i := strings.LastIndex(cut, " "); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:") + "…"
}

// ResumenDeEncargo is the start of what an agent said it did in an
// encargo: its first paragraph, without the Markdown.
func ResumenDeEncargo(resultado string, max int) string {
	text := strings.TrimSpace(resultado)
	for _, h := range []string{"**Qué hice:**", "**Qué hice**", "**What I did:**"} {
		text = strings.TrimSpace(strings.TrimPrefix(text, h))
	}
	if i := strings.Index(text, "\n\n"); i > 0 {
		text = text[:i]
	}
	text = strings.NewReplacer("**", "", "`", "", "\n- ", " ", "\n", " ", "- ", "").Replace(text)
	return corta(text, max)
}
