package platform

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// copiasQueDuermen says which copies were stopped and started.
type copiasQueDuermen struct {
	*fakeCopias
	mu     sync.Mutex
	hechos []string
}

func (f *copiasQueDuermen) anota(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hechos = append(f.hechos, s)
}

func (f *copiasQueDuermen) Sleep(_ context.Context, c copia) error {
	f.anota("duerme " + c.name())
	return nil
}

func (f *copiasQueDuermen) Wake(_ context.Context, _ *store.App, c copia) error {
	f.anota("despierta " + c.name())
	return nil
}

func (f *copiasQueDuermen) empujada(name string, hace time.Duration) {
	f.fakeCopias.mu.Lock()
	defer f.fakeCopias.mu.Unlock()
	c := f.copies[name]
	c.PushedAt = time.Now().Add(-hace)
	f.copies[name] = c
}

// Three pull requests and one place: they enter in the order they passed,
// each has its time, the one that leaves sleeps and is not deleted, the
// line ends, and a person can try any of them now.
func TestFilaDeCopias(t *testing.T) {
	p, fake, _, _ := setup(t)
	ctx := context.Background()
	copias := &copiasQueDuermen{fakeCopias: &fakeCopias{copies: map[string]copia{}, images: map[string]map[string]string{}}}
	p.Copias = copias
	yaml := "services:\n  - name: web\n    port: 3000\npreviews:\n  max: 1\n"
	sp, err := spec.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	app := &store.App{Name: "formadas", Repo: "o/formadas", DefaultBranch: "main", Spec: *sp}
	if err := p.Store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	var prs []forja.Change
	runs := map[int]int64{}
	for i, branch := range []string{"una", "dos", "tres"} {
		sha := strings.Repeat(string(rune('a'+i)), 40)
		fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
		runs[i+1] = passedRun(t, p, app, sp, sha, branch).ID
		var pr forja.Change
		pr.Number, pr.State, pr.Title = i+1, "open", "La "+branch
		pr.Head.Ref, pr.Base.Ref = branch, "main"
		prs = append(prs, pr)
	}
	fake.mu.Lock()
	fake.recent = prs
	fake.mu.Unlock()
	p.forgetPulls(app.ID)

	// son: which one is awake, those that sleep, and the line.
	son := func(paso, despierta, dormidas, fila string) *CopiasView {
		t.Helper()
		v, err := p.CopiasOf(ctx, app)
		if err != nil {
			t.Fatal(err)
		}
		var d, z, f string
		n := func(i int) string { return string(rune('0' + i)) }
		for _, c := range v.Live {
			if c.Asleep == nil {
				d += n(c.Pull)
			} else {
				z += n(c.Pull)
				if c.Health != "Suspended" || c.MemoryMiB != 0 {
					t.Errorf("%s: a sleeping copy says %+v", paso, c)
				}
			}
		}
		for _, e := range v.Waiting {
			f += n(e.Pull)
		}
		if d != despierta || z != dormidas || f != fila {
			t.Fatalf("%s: awake %q asleep %q line %q, want %q %q %q", paso, d, z, f, despierta, dormidas, fila)
		}
		return v
	}

	p.catchUpPreviews(ctx)
	v := son("the first enters", "1", "", "23")
	if v.Live[0].NextFrom == nil || v.Waiting[0].Title != "La dos" {
		t.Fatalf("what the page says: %+v %+v", v.Live[0], v.Waiting[0])
	}
	p.catchUpPreviews(ctx)
	son("it keeps its time", "1", "", "23")

	// Its time passed: while it is being tested it stays; then it sleeps.
	copias.empujada("formadas-pr-1", 3*time.Hour)
	if err := p.Store.SetCopiaPaso(ctx, app.ID, 1, runs[1], PasoPruebas); err != nil {
		t.Fatal(err)
	}
	p.catchUpPreviews(ctx)
	son("it is being tested", "1", "", "23")
	var no *CopiaNo
	if _, err := p.TryCopy(ctx, app, 3, "ana"); !errors.As(err, &no) {
		t.Fatalf("a copy being tested gave its place: %v", err)
	}
	if err := p.Store.SetCopiaPaso(ctx, app.ID, 1, runs[1], ""); err != nil {
		t.Fatal(err)
	}
	p.catchUpPreviews(ctx)
	son("the second enters", "2", "1", "3")

	// A person does not wait for the line, and the one that slept wakes as
	// it was: it is not made again.
	got, err := p.TryCopy(ctx, app, 1, "ana")
	if err != nil || !got.Woke || len(got.Slept) != 1 || got.Slept[0] != 2 {
		t.Fatalf("waking it: %+v %v", got, err)
	}
	son("woken by a person", "1", "2", "3")
	if h := strings.Join(copias.hechos, ", "); h != "duerme formadas-pr-1, duerme formadas-pr-2, despierta formadas-pr-1" {
		t.Fatalf("done: %s", h)
	}
	if got, err := p.TryCopy(ctx, app, 1, "ana"); err != nil || !got.Ready {
		t.Fatalf("trying the one awake: %+v %v", got, err)
	}
	// It was pushed hours ago, but just woken: it has its time again.
	p.catchUpPreviews(ctx)
	son("just woken", "1", "2", "3")

	// Put to sleep by a person: the next in line takes its place by itself.
	if err := p.SleepCopy(ctx, app, 1, "ana"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if _, ok := copias.Get(ctx, "formadas", 3); ok {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.lugares.Lock()   // until the line has moved
	p.lugares.Unlock() //nolint:staticcheck // it only waits
	son("the third enters", "3", "12", "")

	// The line ended: those asleep do not go around by themselves.
	copias.empujada("formadas-pr-3", 9*time.Hour)
	p.catchUpPreviews(ctx)
	son("nobody waits", "3", "12", "")

	// A new commit of a sleeping one gets in line again.
	sha := strings.Repeat("e", 40)
	fake.files[sha] = fstest.MapFS{spec.FileName: {Data: []byte(yaml)}}
	nueva := passedRun(t, p, app, sp, sha, "dos")
	p.forgetPulls(app.ID)
	p.catchUpPreviews(ctx)
	v = son("a new commit", "2", "13", "")
	for _, c := range v.Live {
		if c.Pull == 2 && c.Run != nueva.ID {
			t.Fatalf("it runs %d, not its new commit's %d", c.Run, nueva.ID)
		}
	}
	// It is not open any more: it cannot be tried.
	fake.mu.Lock()
	fake.recent[2].State = "closed"
	fake.mu.Unlock()
	p.forgetPulls(app.ID)
	if _, err := p.TryCopy(ctx, app, 3, "ana"); !errors.As(err, &no) {
		t.Fatalf("a closed pull request got a place: %v", err)
	}
}
