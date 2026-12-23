package store

import (
	"context"
	"errors"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/usable"
)

// A pull request keeps only its last look, with its pictures; the default
// branch one for each release, without them; and an app never reads
// another's.
func TestMiradas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app, otra := &App{Name: "miradas", Repo: "ejemplo/miradas", DefaultBranch: "main"}, &App{Name: "miradas-otra", Repo: "ejemplo/miradas-otra", DefaultBranch: "main"}
	for _, a := range []*App{app, otra} {
		if err := s.CreateApp(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	jpg := []byte{0xff, 0xd8, 0xff, 7}
	pages := []usable.Page{{Path: "/", Width: 390, Height: 900, Picture: jpg, Findings: []usable.Finding{{Rule: usable.Small, What: "Pagar", W: 30, H: 30}}}, {Path: "/", Width: 1280}}
	save := func(m Mirada) *Mirada {
		t.Helper()
		if err := s.SaveMirada(ctx, app.ID, m); err != nil {
			t.Fatal(err)
		}
		got, err := s.UltimaMirada(ctx, app.ID, m.Pull, m.RunID)
		if err != nil || got == nil {
			t.Fatalf("%+v, %v", got, err)
		}
		return got
	}
	if got := save(Mirada{Pull: 7, RunID: 41, Note: "it did not come up"}); got.Note == "" || len(got.Pages) != 0 {
		t.Errorf("one that failed: %+v", got)
	}
	got := save(Mirada{Pull: 7, RunID: 42, SHA: "abc", Pages: pages})
	if len(got.Pages) != 2 || got.Pages[0].Findings[0].What != "Pagar" || len(got.Pictures) != 1 || got.Pictures[0] != "390 /" {
		t.Errorf("%+v", got)
	}
	if old, err := s.UltimaMirada(ctx, app.ID, 7, 41); err != nil || old != nil {
		t.Errorf("the earlier look stayed: %+v %v", old, err)
	}
	if b, err := s.Captura(ctx, app.ID, 7, got.ID, "/", 390); err != nil || len(b) != 4 {
		t.Errorf("its picture: %v %v", b, err)
	}
	for name, err := range map[string]error{
		"another app's":  second(s.Captura(ctx, otra.ID, 7, got.ID, "/", 390)),
		"another pull's": second(s.Captura(ctx, app.ID, 8, got.ID, "/", 390)),
		"one not taken":  second(s.Captura(ctx, app.ID, 7, got.ID, "/", 1280)),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s picture: %v", name, err)
		}
	}
	if one := save(Mirada{RunID: 1, Pages: pages}); len(one.Pictures) != 0 {
		t.Error("the default branch's pictures were kept")
	}
	save(Mirada{RunID: 2, Pages: pages})
	if one, err := s.UltimaMirada(ctx, app.ID, 0, 1); err != nil || one == nil {
		t.Errorf("the earlier release's look went: %v", err)
	}
}

func second(_ []byte, err error) error { return err }
