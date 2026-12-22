package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// resolveConflict merges the default branch into a pull request's branch
// when it can without a person. A file both changed is joined when every
// place both changed is one where both only added lines (see mergeAddOnly);
// when that is not enough and the app merges through its integration queue,
// by its syntax (sintaxis.go, encargo 185). It commits the merge on the
// branch, as a person with git would, saying which method resolved which
// files, and returns the commit and those files. When a file cannot be
// joined, it changes nothing and returns those files, for whoever resolves
// it.
func (p *Platform) resolveConflict(ctx context.Context, app *store.App, run *store.Run, branch string) (sha string, joined juntados, conflicts []string, err error) {
	var sintaxis MezclaSintaxis
	if p.colaIntegra(app) {
		sintaxis = p.Sintaxis // an app without the queue merges as it did
	}
	// The queue waits for it: past this, what is left is a conflict.
	plazo, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	inst, repo, fj := app.InstallationID, app.Repo, p.repos(app)
	main, err := fj.BranchSHA(ctx, inst, repo, app.DefaultBranch)
	if err != nil {
		return "", juntados{}, nil, err
	}
	base, _, err := fj.MergeBase(ctx, inst, repo, main, run.SHA)
	if err != nil || base == "" {
		return "", juntados{}, nil, fmt.Errorf("no merge base of %s and %s: %v", app.DefaultBranch, branch, err)
	}
	ours, ok1, err := fj.ChangedFiles(ctx, inst, repo, base, run.SHA)
	if err != nil {
		return "", juntados{}, nil, err
	}
	theirs, ok2, err := fj.ChangedFiles(ctx, inst, repo, base, main)
	if err != nil {
		return "", juntados{}, nil, err
	}
	if !ok1 || !ok2 {
		return "", juntados{}, nil, errMuchosArchivos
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
	files, remove := map[string][]byte{}, []string{}
	for _, f := range theirs {
		t, tok, err := read(f, main)
		if err != nil {
			return "", juntados{}, nil, err
		}
		if !mine[f] {
			// Only the default branch changed it: the merge takes its version.
			if tok {
				files[f] = t
			} else {
				remove = append(remove, f)
			}
			continue
		}
		o, ook, err := read(f, run.SHA)
		if err != nil {
			return "", juntados{}, nil, err
		}
		switch {
		case !ook && !tok:
			continue // both deleted it
		case !ook || !tok:
			conflicts = append(conflicts, f) // one deleted what the other changed
			continue
		case bytes.Equal(o, t):
			continue // the same change on both sides
		}
		b, _, err := read(f, base)
		if err != nil {
			return "", juntados{}, nil, err
		}
		merged, ok := mergeAddOnly(b, o, t)
		if !ok {
			if sintaxis != nil {
				merged, ok = sintaxis(plazo, f, b, o, t)
			}
			if !ok {
				conflicts = append(conflicts, f)
				continue
			}
			files[f] = merged
			joined.sintaxis = append(joined.sintaxis, f)
			continue
		}
		files[f] = merged
		joined.lineas = append(joined.lineas, f)
	}
	if len(conflicts) > 0 {
		sort.Strings(conflicts)
		return "", juntados{}, conflicts, nil
	}
	sort.Strings(joined.lineas)
	sort.Strings(joined.sintaxis)
	sha, err = fj.CommitMerge(ctx, inst, repo, branch, run.SHA, main, joined.commit(app.DefaultBranch, branch), files, remove)
	return sha, joined, nil, err
}

// errMuchosArchivos: the forja does not list every file that changed.
var errMuchosArchivos = errors.New("too many files changed to merge without git")

// juntados are the files of a conflict rendimiento resolved, by how.
type juntados struct {
	lineas   []string // both sides only added lines
	sintaxis []string // merged by their syntax
}

// commit is the message of the commit that resolves the conflict.
func (j juntados) commit(main, branch string) string {
	if len(j.lineas)+len(j.sintaxis) == 0 {
		return fmt.Sprintf("Merge %s into %s\n", main, branch) // no file changed on both sides
	}
	why := "both sides only added lines"
	if len(j.sintaxis) > 0 {
		why = "conflict resolved by rendimiento"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Merge %s into %s: %s\n", main, branch, why)
	if len(j.lineas) > 0 {
		fmt.Fprintf(&b, "\nrendimiento joined both sides, %s's lines first, in:\n- %s\n", main, strings.Join(j.lineas, "\n- "))
	}
	if len(j.sintaxis) > 0 {
		fmt.Fprintf(&b, "\nrendimiento merged both sides by their syntax (Mergiraf) in:\n- %s\n", strings.Join(j.sintaxis, "\n- "))
	}
	return b.String()
}

// mensaje is what the run of the pull request says of it.
func (j juntados) mensaje(number int, main, sha string) string {
	lineas, sintaxis := strings.Join(j.lineas, ", "), strings.Join(j.sintaxis, ", ")
	switch {
	case len(j.sintaxis) == 0:
		return M("pull request #%d conflicted with %s only where both sides added lines: rendimiento joined them in %s (%s), and tests it now", number, main, shortSHA(sha), lineas)
	case len(j.lineas) == 0:
		return M("pull request #%d conflicted with %s: rendimiento merged it by its syntax in %s (%s), and tests it now", number, main, shortSHA(sha), sintaxis)
	}
	return M("pull request #%d conflicted with %s: rendimiento resolved it in %s, joining added lines (%s) and merging by syntax (%s), and tests it now", number, main, shortSHA(sha), lineas, sintaxis)
}

// resuelto records a conflict rendimiento resolved and tests the commit.
func (p *Platform) resuelto(ctx context.Context, app *store.App, run *store.Run, branch, sha string, j juntados) {
	if len(j.lineas) > 0 {
		p.choqueResuelto(ctx, app, branch, sha, ChoqueLineas, j.lineas)
	}
	if len(j.sintaxis) > 0 {
		p.choqueResuelto(ctx, app, branch, sha, ChoqueSintaxis, j.sintaxis)
	}
	p.queueResolved(ctx, app, run, branch, sha)
}

// How a conflict was resolved.
const (
	ChoqueLineas   = "lineas"   // rendimiento kept the lines both sides added
	ChoqueSintaxis = "sintaxis" // rendimiento merged the file by its syntax
	ChoqueAgente   = "agente"   // an agent, on its encargo
	ChoquePersona  = "persona"  // someone else, on the branch
)

// choqueResuelto is told each conflict that was resolved: on which branch
// and commit, how, and in which files (nil for an agent's or a person's: the
// forja does not say which ones they touched for it). It is the one place
// to keep them from (encargo 183: Store.GuardarChoqueResuelto); today it
// only writes them to the log.
func (p *Platform) choqueResuelto(ctx context.Context, app *store.App, branch, sha, metodo string, files []string) {
	p.Log.Info("conflict resolved", "app", app.Name, "branch", branch, "sha", shortSHA(sha), "how", metodo, "files", files)
	// Kept for the app's Merging section (encargo 183): failing stops nothing.
	if err := p.Store.GuardarChoqueResuelto(ctx, app.ID, branch, sha, metodo, files); err != nil {
		p.Log.Warn("conflicts: could not keep how it was resolved", "app", app.Name, "branch", branch, "err", err)
	}
}

// choqueResueltoEnLaRama tells choqueResuelto of a pull request that goes in
// now and had conflicted before: a commit on its branch resolved it, its
// encargo's agent's when there is one, else a person's.
func (p *Platform) choqueResueltoEnLaRama(ctx context.Context, app *store.App, number int, branch, sha string) {
	run, err := p.Store.ChoqueDeSolicitud(ctx, app.ID, number, branch)
	if err != nil {
		return // it never conflicted (or the store failed: nothing depends on it)
	}
	how := ChoquePersona
	if _, err := p.Store.EncargoForRun(ctx, run.ID); err == nil || store.EncargoOfBranch(branch) != 0 {
		how = ChoqueAgente
	}
	p.choqueResuelto(ctx, app, branch, sha, how, nil)
}

// entregarChoque hands a conflict rendimiento could not resolve to an agent,
// for an app that merges through its queue (encargo 185): a note on the open
// encargo of the branch, which goes back to its agent when it was delivered,
// or a new encargo about the run, worked on the branch itself. It is
// estimated and routed as any other, so the platform's coding agent takes it
// only where the AI page lets it. It returns the encargo, 0 when there is
// none: a dependency update's branch is its tool's to make again.
func (p *Platform) entregarChoque(ctx context.Context, app *store.App, run *store.Run, number int, branch string, files []string) int64 {
	if !p.colaIntegra(app) || kindOf(branch, app.DefaultBranch, nil) == KindDeps {
		return 0
	}
	if e, err := p.Store.EncargoForRun(ctx, run.ID); err == nil && e.Status != store.EncargoReviewed {
		return e.ID // it was handed already
	}
	where := "rendimiento no pudo decir en qué archivos"
	if len(files) > 0 {
		where = "en:\n- " + strings.Join(files, "\n- ")
	}
	body := fmt.Sprintf("La solicitud %d de %s (rama %s, %s) pasó sola, pero choca con %s, %s\n\n"+
		"rendimiento no la pudo juntar (ni las líneas agregadas ni la sintaxis bastaron), así que no se integró y salió de la cola de integración.\n"+
		"Resuélvalo en la misma rama, %s, sin perder lo que quiso cada lado: junte %s en ella (con git, o con merge_default_branch, la herramienta del agente de código de rendimiento) y envíela. "+
		"El commit nuevo se prueba completo; cuando pase, una persona lo aprueba otra vez y vuelve a la cola. En la entrega diga qué eligió en cada choque.",
		number, app.Name, branch, shortSHA(run.SHA), app.DefaultBranch, where, branch, app.DefaultBranch)
	e, err := p.Store.OpenEncargoOnBranch(ctx, app, branch)
	if err == nil {
		e, err = p.Store.NoteEncargo(ctx, e.ID, "rendimiento", body)
	} else if errors.Is(err, store.ErrNotFound) {
		id := run.ID
		e, err = p.Store.CreateEncargo(ctx, store.Encargo{Title: fmt.Sprintf("Resolver el choque de %s en %s", branch, app.Name),
			Body: body, App: app.Name, RunID: &id, CreatedBy: "rendimiento", ByAgent: true, OrgID: app.OrgID})
	}
	if err != nil {
		p.Log.Warn("merge: could not hand the conflict to an agent", "app", app.Name, "branch", branch, "err", err)
		return 0
	}
	return e.ID
}

// choca hands a conflict over and says it on the run of the pull request.
func (p *Platform) choca(ctx context.Context, app *store.App, run *store.Run, number int, branch string, files []string) string {
	where, e := strings.Join(files, ", "), p.entregarChoque(ctx, app, run, number, branch, files)
	switch {
	case e != 0 && where != "":
		return M("pull request #%d conflicts with %s in %s: not merged; encargo #%d asks an agent to resolve it", number, app.DefaultBranch, where, e)
	case e != 0:
		return M("pull request #%d conflicts with %s: not merged; encargo #%d asks an agent to resolve it", number, app.DefaultBranch, e)
	case where != "":
		return M("pull request #%d conflicts with %s in %s: not merged", number, app.DefaultBranch, where)
	}
	return M("pull request #%d conflicts with %s: not merged", number, app.DefaultBranch)
}

// queueResolved tests the merge commit rendimiento made on a branch, and
// carries over the yes given to the commit before it: the new one holds
// nothing but that commit and what is already on the default branch.
func (p *Platform) queueResolved(ctx context.Context, app *store.App, run *store.Run, branch, sha string) {
	next, err := p.QueueRun(ctx, app, branch, sha, "push")
	if err != nil || next == nil {
		p.Log.Warn("merge: could not test the resolved commit", "app", app.Name, "branch", branch, "err", err)
		return
	}
	if run.ApprovedBy != "" {
		if err := p.Store.ApproveRun(ctx, next.ID, run.ApprovedBy); err != nil {
			p.Log.Warn("merge: could not carry over the yes", "app", app.Name, "run", next.ID, "err", err)
		}
		if err := p.Store.CopiarAprobaciones(ctx, run.ID, next.ID); err != nil {
			p.Log.Warn("merge: could not carry over the yeses", "app", app.Name, "run", next.ID, "err", err)
		}
	}
}
