package platform

import (
	"context"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/mezcla"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// What a person sees of a conflict: enough to choose, not the whole diff.
const (
	choqueArchivos = 5  // files read
	choqueLugares  = 3  // places of each
	choqueLineas   = 12 // lines of each side of a place
)

// ChoqueLugar is one place both sides changed: the branch's lines and the
// default branch's. Line is where it starts in the branch's file.
type ChoqueLugar struct {
	Line   int    `json:"line"`
	Branch string `json:"branch"`
	Main   string `json:"main"`
	Cut    bool   `json:"cut,omitempty"` // a side is longer than what is shown
}

// ChoqueArchivo is one file in conflict. With Deleted, one side deleted what
// the other changed ("branch" or "main"); with neither places nor Deleted, it
// has no lines to show (a binary file).
type ChoqueArchivo struct {
	Path    string        `json:"path"`
	Places  []ChoqueLugar `json:"places,omitempty"`
	More    int           `json:"more,omitempty"` // places not shown
	Deleted string        `json:"deleted,omitempty"`
}

// Choque is where a branch conflicts with the default one.
type Choque struct {
	Files []ChoqueArchivo `json:"files"`
	More  int             `json:"more,omitempty"` // files both changed that were not read
}

// ConflictOf says where a branch conflicts with the app's default branch, by
// reading both sides from the forja. It changes nothing.
func (p *Platform) ConflictOf(ctx context.Context, app *store.App, branch string) (*Choque, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	inst, repo, fj := app.InstallationID, app.Repo, p.repos(app)
	head, err := fj.BranchSHA(ctx, inst, repo, branch)
	if err != nil {
		return nil, err
	}
	main, err := fj.BranchSHA(ctx, inst, repo, app.DefaultBranch)
	if err != nil {
		return nil, err
	}
	base, _, err := fj.MergeBase(ctx, inst, repo, main, head)
	if err != nil {
		return nil, err
	}
	ours, ok1, err := fj.ChangedFiles(ctx, inst, repo, base, head)
	if err != nil {
		return nil, err
	}
	theirs, ok2, err := fj.ChangedFiles(ctx, inst, repo, base, main)
	if err != nil {
		return nil, err
	}
	if !ok1 || !ok2 {
		return nil, errMuchosArchivos
	}
	mine := map[string]bool{}
	for _, f := range ours {
		mine[f] = true
	}
	read := func(path, ref string) ([]byte, bool, error) {
		b, err := fj.FileAt(ctx, inst, repo, path, ref)
		if forja.IsNotFound(err) {
			return nil, false, nil
		}
		return b, err == nil, err
	}
	out := &Choque{Files: []ChoqueArchivo{}}
	for _, f := range theirs {
		if !mine[f] {
			continue
		}
		if len(out.Files) == choqueArchivos {
			out.More++
			continue
		}
		o, inBranch, err := read(f, head)
		if err != nil {
			return nil, err
		}
		t, inMain, err := read(f, main)
		if err != nil {
			return nil, err
		}
		switch {
		case !inBranch && !inMain:
			continue
		case !inBranch:
			out.Files = append(out.Files, ChoqueArchivo{Path: f, Deleted: "branch"})
			continue
		case !inMain:
			out.Files = append(out.Files, ChoqueArchivo{Path: f, Deleted: "main"})
			continue
		}
		b, _, err := read(f, base)
		if err != nil {
			return nil, err
		}
		merged, conflict, ok := mezcla.Merge(b, o, t, marcaRama, marcaMain)
		if !ok {
			out.Files = append(out.Files, ChoqueArchivo{Path: f})
			continue
		}
		if conflict {
			a := ChoqueArchivo{Path: f, Places: lugares(string(merged))}
			if n := len(a.Places); n > choqueLugares {
				a.Places, a.More = a.Places[:choqueLugares], n-choqueLugares
			}
			out.Files = append(out.Files, a)
		}
	}
	return out, nil
}

// The labels ConflictOf gives mezcla's marks, told apart from marks a file
// may have of its own.
const (
	marcaRama = "rendimiento:rama"
	marcaMain = "rendimiento:principal"
)

// lugares reads the places between the marks of a merged file.
func lugares(merged string) []ChoqueLugar {
	var out []ChoqueLugar
	var rama, main []string
	line, en := 1, 0 // en: 0 outside, 1 the branch's side, 2 the default branch's
	for _, l := range strings.Split(merged, "\n") {
		switch {
		case en == 0 && l == "<<<<<<< "+marcaRama:
			en, rama, main = 1, nil, nil
		case en == 1 && l == "=======":
			en = 2
		case en == 2 && l == ">>>>>>> "+marcaMain:
			en = 0
			r, c1 := recorta(rama)
			m, c2 := recorta(main)
			out = append(out, ChoqueLugar{Line: line - len(rama), Branch: r, Main: m, Cut: c1 || c2})
		case en == 1:
			rama = append(rama, l)
			line++
		case en == 2:
			main = append(main, l)
		default:
			line++
		}
	}
	return out
}

func recorta(l []string) (string, bool) {
	if len(l) > choqueLineas {
		return strings.Join(l[:choqueLineas], "\n"), true
	}
	return strings.Join(l, "\n"), false
}
