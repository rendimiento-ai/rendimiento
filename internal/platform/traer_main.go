package platform

import (
	"context"
	"errors"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- bringing the default branch into one that waits (Ruta 363) ----

// TraerNo is why the default branch was not brought into a branch. The
// branch is as it was.
type TraerNo struct {
	Why string
	// Files are where both sides conflict, when that is why.
	Files []string
}

func (e *TraerNo) Error() string { return e.Why }

// Traido is a branch with the default one in it: the merge commit, and the
// run that tests it (0 when nothing of the app runs for it).
type Traido struct {
	SHA string `json:"sha"`
	Run int64  `json:"run,omitempty"`
}

// TraerMain merges the default branch into branch, because a person asked,
// and tests the result. It is always a merge, never a rebase, so whoever
// works on the branch keeps their history. sha is the commit the person
// saw: when the branch moved since, nothing is written. A yes given to the
// commit before does not go on to the new one.
func (p *Platform) TraerMain(ctx context.Context, a *store.App, branch, sha string) (Traido, error) {
	no := func(why string) (Traido, error) { return Traido{}, &TraerNo{Why: why} }
	moved := M("the branch moved meanwhile: look at it again and decide")
	switch {
	case branch == "" || branch == a.DefaultBranch || forja.ReservedIntegrationBranch(branch):
		return no(M("%s is not a branch to bring %s into", branch, a.DefaultBranch))
	case kindOf(branch, a.DefaultBranch, nil) == KindDeps:
		return no(M("the tool that made this branch updates it by itself"))
	}
	agent, err := p.conAgente(ctx, a)
	if err != nil {
		return Traido{}, err
	}
	if agent(branch) {
		return no(M("an agent has this branch: bringing %s in is its job", a.DefaultBranch))
	}
	queue, err := p.Store.IntegrationQueue(ctx, a.ID)
	if err != nil {
		return Traido{}, err
	}
	for _, t := range queue {
		if t.Branch == branch && t.State != "failed" {
			return no(M("the branch is in the integration queue, which tests it with %s by itself", a.DefaultBranch))
		}
	}
	fj := p.repos(a)
	head, err := fj.BranchSHA(ctx, a.InstallationID, a.Repo, branch)
	if err != nil {
		if forja.IsNotFound(err) {
			return no(M("the branch is not in the repository any more"))
		}
		return Traido{}, err
	}
	if head != sha {
		return no(moved)
	}
	main, err := fj.BranchSHA(ctx, a.InstallationID, a.Repo, a.DefaultBranch)
	if err != nil {
		return Traido{}, err
	}
	if base, _, err := fj.MergeBase(ctx, a.InstallationID, a.Repo, main, head); err != nil {
		return Traido{}, err
	} else if base == main {
		return no(M("the branch already has everything in %s", a.DefaultBranch))
	}
	got, joined, files, err := p.mezclarMain(ctx, a, fj, branch, head, main)
	switch {
	case errors.Is(err, forja.ErrMoved), errors.Is(err, forja.ErrConflict):
		return no(moved)
	case errors.Is(err, errMuchosArchivos):
		return no(M("too many files changed to do it from here: bring %s in with git", a.DefaultBranch))
	case err != nil:
		return Traido{}, err
	case len(files) > 0:
		p.guardarChoqueVisto(ctx, a, branch, head, files)
		return Traido{}, &TraerNo{Why: M("both sides changed %s", strings.Join(files, ", ")), Files: files}
	}
	if len(joined.lineas) > 0 {
		p.choqueResuelto(ctx, a, branch, got, ChoqueLineas, joined.lineas)
	}
	if len(joined.sintaxis) > 0 {
		p.choqueResuelto(ctx, a, branch, got, ChoqueSintaxis, joined.sintaxis)
	}
	p.abiertas.mu.Lock()
	delete(p.abiertas.byApp, a.ID) // the list says it at once
	p.abiertas.mu.Unlock()
	out := Traido{SHA: got}
	// The forja's own word of the push may have come first and queued it.
	run, err := p.Store.LastRunOf(ctx, a.ID, branch)
	if err != nil || run.SHA != got {
		run, err = p.QueueRun(ctx, a, branch, got, "push")
	}
	if err != nil {
		// The merge is on the branch: that is what the person has to know.
		p.Log.Warn("bringing the default branch in: could not test it", "app", a.Name, "branch", branch, "err", err)
		return out, nil
	}
	if run != nil {
		out.Run = run.ID
	}
	return out, nil
}

// mezclarMain merges main into the branch: as git would, where the forja can,
// and otherwise (or when git finds a conflict) as the queue joins what both
// sides changed. files are where neither could.
func (p *Platform) mezclarMain(ctx context.Context, a *store.App, fj forja.Repos, branch, head, main string) (sha string, joined juntados, files []string, err error) {
	if m, ok := fj.(forja.BranchMerger); ok {
		sha, err = m.MergeInto(ctx, a.InstallationID, a.Repo, branch, head, main, juntados{}.commit(a.DefaultBranch, branch))
		if !errors.Is(err, forja.ErrConflict) {
			return sha, juntados{}, nil, err
		}
	}
	return p.resolveConflict(ctx, a, &store.Run{SHA: head, Branch: branch}, branch)
}
