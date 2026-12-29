package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/uptime"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- en seco: a branch's new checks, against the published release or a copy ----
//
// A branch's checks (post-deploy tasks with dryRun, the app's tests with
// dryRun) run once its steps passed, where they cannot hurt (see
// spec.DryRunPlan):
//   - against the release already published, in the app's namespace, with
//     the same Jobs as after a release, when the branch changes only its
//     checks (step 1);
//   - against a copy of the branch when it changes the app too (step 2),
//     or when a check asks for it (dryRunOn): its pull request's copy,
//     once that copy runs this commit, or, with no pull request yet, a
//     short copy made only for the checks (spec.ShortCopyOf: a quarter of
//     the resources, a database of its own, never production's data),
//     deleted when they end.
//
// It only warns:
//   - the run still passed; nothing is rolled back and the release is not
//     touched;
//   - when a check fails (or the copy never comes to run the commit),
//     rendimiento does not merge the branch by itself, and its GitHub
//     check concludes action_required (as for untested paths,
//     cobertura.go), so Renovate's automerge waits too;
//   - a person can still merge it ("Merge anyway"), which is noted in the
//     Ruta.

// shortCopyLife is how long a short copy may outlive its run before the
// sweep deletes it: its run deletes it when the checks end, unless the
// platform restarted meanwhile.
const shortCopyLife = 2 * time.Hour

// dryPlan is what a branch runs en seco, and the release published (nil
// when none is): against it when there is one, else against the app's
// default branch.
func (p *Platform) dryPlan(ctx context.Context, app *store.App, sp spec.Spec, files []string) (spec.DryPlan, *store.Release, error) {
	published, err := p.Store.PublishedRelease(ctx, app.ID)
	switch {
	case errors.Is(err, store.ErrNotFound) || (err == nil && !published.Spec.Runs()):
		return sp.DryRunPlan(app.Spec, files), nil, nil
	case err != nil:
		return spec.DryPlan{}, nil, err
	}
	return sp.DryRunPlan(published.Spec, files), published, nil
}

// testsOnCopy says whether the branch's tests run en seco against its pull
// request's copy: the copy's own tests (testPreview) then wait for them.
func (p *Platform) testsOnCopy(ctx context.Context, app *store.App, sp spec.Spec, files []string) (tests, any bool) {
	if len(sp.DryChecks()) == 0 {
		return false, false
	}
	plan, _, err := p.dryPlan(ctx, app, sp, files)
	if err != nil {
		return false, false
	}
	for _, t := range plan.Copy {
		if t.Name == spec.TestsTaskName {
			return true, true
		}
	}
	return false, len(plan.Copy) > 0
}

// dryRun runs the branch's checks en seco when it touches them or the app,
// and records it on the run (run.Dry). images are the run's images: a
// check in a build (build:<name>) uses the branch's own image of it. A
// branch that updates dependencies (deps) is tested running on a short
// copy of itself, whatever checks the app declares (spec.DepsPlan).
func (p *Platform) dryRun(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, files []string, images map[string]string, deps bool) {
	if run.Deploy || (!deps && len(sp.DryChecks()) == 0) {
		return
	}
	log := p.Log.With("app", app.Name, "run", run.ID)
	var plan spec.DryPlan
	var published *store.Release
	var advisory []string
	if deps {
		plan, advisory = sp.DepsPlan()
	} else {
		var err error
		if plan, published, err = p.dryPlan(ctx, app, sp, files); err != nil {
			log.Warn("en seco: the published release", "err", err)
			return
		}
		if !plan.Touched() {
			return // only the book, say: nothing runs
		}
	}
	var mu sync.Mutex
	d := store.DryRun{}
	pubFailed := false // a check failed against the published release
	record := func(change func(*store.DryRun)) {
		mu.Lock()
		change(&d)
		d.Failed = pubFailed || (d.Copy != nil && d.Copy.Failed)
		now := d
		if d.Copy != nil {
			c := *d.Copy
			now.Copy = &c
		}
		mu.Unlock()
		run.Dry = &now
		wctx := context.WithoutCancel(ctx)
		if err := p.Store.SetRunDry(wctx, run.ID, now); err != nil {
			log.Warn("en seco: record", "err", err)
		}
		if now.Copy != nil {
			if err := p.Store.SetRunDryCopy(wctx, run.ID, *now.Copy, now.Failed); err != nil {
				log.Warn("en seco: record the copy", "err", err)
			}
		}
		p.publishRun(app, run.ID)
	}

	// Against the published release: a branch that changes only its checks.
	switch {
	case plan.Runs() && published == nil:
		record(func(d *store.DryRun) {
			d.Note = M("no release is published yet: the checks run en seco once there is one")
		})
	case plan.Runs():
		results, failed := p.dryOnPublished(ctx, app, run, plan, published, images, record)
		mu.Lock()
		pubFailed = failed
		mu.Unlock()
		record(func(d *store.DryRun) { d.Tasks = results })
	case plan.AppChanged && len(plan.Changed) > 0 && !plan.RunsOnCopy():
		record(func(d *store.DryRun) {
			d.Note = M("this branch changes the app too: its checks do not run en seco against the published release")
		})
	}

	// Against a copy of the branch: it changes the app, or a check asks,
	// or it updates dependencies.
	if deps || plan.RunsOnCopy() {
		p.dryOnCopy(ctx, app, run, sp, plan, images, record, depsCopy{on: deps, advisory: advisory})
	}
}

// depsCopy is how a dependency update's copy differs: it is made even with
// no checks, it must come up, be ready and pass the checks of a release's
// verification first, and not being tested running keeps it from being
// merged. advisory are its checks that only warn.
type depsCopy struct {
	on       bool
	advisory []string
}

// depsHealthWindow is how long a dependency update's copy is checked, as a
// release is during its verification, once it is ready.
const depsHealthWindow = time.Minute

// depsUpdate says whether a branch updates dependencies: Renovate's (its
// own branch, not a person's or a fork's of that name) or Dependabot's.
func (p *Platform) depsUpdate(ctx context.Context, app *store.App, branch string) bool {
	if kindOf(branch, app.DefaultBranch, nil) != KindDeps {
		return false
	}
	if strings.HasPrefix(branch, "renovate/") {
		return p.isRenovateBranch(ctx, app, branch)
	}
	return true
}

// dryOnPublished runs the plan's checks against the published release:
// their results, and whether one did not pass.
func (p *Platform) dryOnPublished(ctx context.Context, app *store.App, run *store.Run, plan spec.DryPlan, published *store.Release, images map[string]string, record func(func(*store.DryRun))) ([]store.ReleaseTask, bool) {
	// The published release, with the branch's images of the checks'
	// builds: the Jobs reach what is live, nothing of it changes.
	rel := *published
	rel.Images = map[string]string{}
	for k, v := range published.Images {
		rel.Images[k] = v
	}
	checks := make([]spec.Task, len(plan.Checks))
	for i, t := range plan.Checks {
		if img := images[t.Image]; strings.HasPrefix(t.Image, "build:") && img != "" {
			rel.Images[t.Image] = img
		}
		t.Stage = spec.StageDryRun
		checks[i] = t
	}
	record(func(d *store.DryRun) { d.Release = published.Number })
	p.Log.Info("en seco", "app", app.Name, "run", run.ID, "release", published.Number, "checks", len(checks), "changed", plan.Changed)
	save := func(t store.ReleaseTask) {
		if err := p.Store.SaveRunDryTask(context.WithoutCancel(ctx), run.ID, t); err != nil {
			p.Log.Warn("en seco: record a check", "app", app.Name, "run", run.ID, "task", t.Name, "err", err)
		}
		p.publishRun(app, run.ID)
	}
	return judged(p.runTasks(ctx, app, &rel, checks, spec.StageDryRun, save), len(checks), save)
}

// judged reads the tests' report in a dry run's results, and says whether
// one of the checks (want of them) did not pass, or did not run. One named
// in advisory only warns.
func judged(results []store.ReleaseTask, want int, save func(store.ReleaseTask), advisory ...string) ([]store.ReleaseTask, bool) {
	warns := map[string]bool{}
	for _, a := range advisory {
		warns[a] = true
	}
	failed := len(results) < want
	for i, r := range results {
		if r.Name == spec.TestsTaskName && r.Status == store.TaskSucceeded {
			results[i] = judgeDryTests(r)
			save(results[i])
		}
		failed = failed || (results[i].Status != store.TaskSucceeded && !warns[r.Name])
	}
	return results, failed
}

// copyEvidence is what a copy's pods show now (nil when it cannot be read),
// kept for whoever looks at why the update failed.
func (p *Platform) copyEvidence(ctx context.Context, c copia, run *store.Run, copySpec spec.Spec, images map[string]string) *store.ReleaseEvidence {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), evidenceTimeout)
	defer cancel()
	ev, err := p.Evidence(ctx, &store.App{Name: c.name()}, &store.Release{Number: run.ID, SHA: run.SHA, Images: images, Spec: copySpec})
	if err != nil {
		if !errors.Is(err, ErrSinEvidencia) {
			p.Log.Warn("en seco: what the copy showed", "copy", c.name(), "err", err)
		}
		return nil
	}
	return ev
}

// copyHealth checks a copy as a release's verification checks it, for
// depsHealthWindow: each service inside the cluster (its public address
// may still be waiting for its certificate). It says DryOK, DryFailed
// with why, or "" when nothing could be checked.
func (p *Platform) copyHealth(ctx context.Context, app *store.App, c copia, copySpec spec.Spec) (string, string) {
	if p.Verify.Check == nil {
		return "", ""
	}
	var targets []uptime.Target
	for _, t := range uptime.Targets([]*store.App{{ID: app.ID, Name: c.name(), Spec: copySpec}}) {
		if t.Kind == uptime.KindInternal {
			targets = append(targets, t)
		}
	}
	if len(targets) == 0 {
		return "", ""
	}
	every := p.Verify.Every
	if every <= 0 || every > 10*time.Second {
		every = 10 * time.Second
	}
	window := p.Verify.CopyWindow
	if window <= 0 {
		window = depsHealthWindow
	}
	got := map[[2]string]*windowStats{}
	end := time.Now().Add(window)
	for {
		for _, t := range targets {
			r := p.Verify.Check(ctx, t)
			k := [2]string{t.Service, t.Kind}
			if got[k] == nil {
				got[k] = &windowStats{}
			}
			got[k].add(r)
		}
		if !time.Now().Before(end) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ""
		case <-time.After(every):
		}
	}
	if ok, why, _ := judge(nil, got); !ok {
		return store.DryFailed, why
	}
	return store.DryOK, ""
}

// dryOnCopy runs the plan's copy checks against a copy of the branch: its
// pull request's, once it runs this commit, or a short one made for them.
func (p *Platform) dryOnCopy(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, plan spec.DryPlan, images map[string]string, record func(func(*store.DryRun)), deps depsCopy) {
	log := p.Log.With("app", app.Name, "run", run.ID)
	// set changes the copy's record, made the first time.
	set := func(change func(*store.DryCopy)) {
		record(func(d *store.DryRun) {
			if d.Copy == nil {
				d.Copy = &store.DryCopy{}
			}
			change(d.Copy)
		})
	}
	note := func(kind string, failed bool, msg string) {
		set(func(c *store.DryCopy) {
			if kind != "" {
				c.Kind = kind
			}
			c.Note, c.Failed = msg, c.Failed || failed
			c.PorSeguridad = c.PorSeguridad && !failed
		})
	}
	// untested: a dependency update that could not be tested running is
	// not merged by itself; for the others nothing ran, which only says so.
	untested := deps.on
	if deps.on {
		set(func(c *store.DryCopy) { c.Deps, c.Advisory = true, deps.advisory })
	}
	copias := p.copias()
	switch {
	case sp.Previews == nil && deps.on:
		note(store.DryCopyOff, false, M("this branch updates dependencies, so it would be tested running on a short copy of itself before it is merged, and the app has no previews: it was not"))
		return
	case sp.Previews == nil:
		note(store.DryCopyOff, false, M("this branch changes the app, so its checks would run en seco against a copy of it, and the app has no previews: nothing ran"))
		return
	case copias == nil:
		note("", false, M("copies of the app cannot be made here: nothing ran en seco against one"))
		return
	}

	var c copia
	var copySpec spec.Spec
	if number := p.copiedPull(ctx, app, run.Branch); number != 0 {
		// The pull request's copy: deployPreview wrote this run's images
		// to it just before. A dependency update has none: it gets a
		// short copy, as a branch with no pull request does.
		c, copySpec = copia{App: app.Name, Number: number}, spec.PreviewOf(sp, number)
		set(func(dc *store.DryCopy) { dc.Kind, dc.Pull = store.DryCopyPull, number })
		if _, ok := copias.Get(ctx, app.Name, number); !ok {
			note("", false, M("the copy of pull request #%d was not made (the app needs a domain for its address): nothing ran en seco against it", number))
			return
		}
		if !p.copiaDespierta(ctx, app, number, run.ID) {
			note("", false, M("the copy of pull request #%d waits in line for a place: nothing ran en seco against it", number))
			return
		}
		record(func(d *store.DryRun) { d.Copy.URL = copias.URL(copySpec, c) })
	} else {
		// No pull request yet: a short copy, only if there is room for it
		// (a pull request's copy is never deleted for it).
		copies, err := p.listarCopias(ctx, app.Name)
		if err != nil {
			note(store.DryCopyShort, untested, M("the app's copies could not be read (%v): nothing ran en seco", err))
			return
		}
		copies = p.sinPrincipal(ctx, app, despiertas(copies))
		if room := sp.Previews.Copies(); len(copies) >= room {
			note(store.DryCopyShort, untested, M("no room for a short copy of this branch: the app already has %d of its %d copies (previews.max), and a pull request's copy is not deleted for one. Nothing ran en seco; opening a pull request gives the branch its copy", len(copies), room))
			return
		}
		org, err := p.orgSlug(ctx, app.ID)
		if err != nil {
			note(store.DryCopyShort, untested, M("the app's organization could not be read: nothing ran en seco"))
			return
		}
		c, copySpec = copia{App: app.Name, Run: run.ID}, spec.ShortCopyOf(sp, run.ID)
		if err := copias.PutShort(ctx, app, org, copySpec, images, run); err != nil {
			note(store.DryCopyShort, untested, M("the short copy could not be made (%v): nothing ran en seco", err))
			return
		}
		p.datos.olvidar(c.name())
		log.Info("en seco: short copy made", "copy", c.name())
		if err := p.Store.CopiaMade(ctx, app.ID, 0, run.ID, run.ID, run.Branch); err != nil {
			log.Warn("en seco: recording the short copy", "err", err)
		}
		set(func(dc *store.DryCopy) { dc.Kind, dc.URL = store.DryCopyShort, copias.URL(copySpec, c) })
		defer func() {
			// Its checks ended: the short copy goes, whatever they said.
			if err := copias.Delete(context.WithoutCancel(ctx), c); err != nil {
				log.Warn("en seco: deleting the short copy", "copy", c.name(), "err", err)
				return
			}
			log.Info("en seco: short copy deleted", "copy", c.name())
			if err := p.Store.CopiaGone(context.WithoutCancel(ctx), app.ID, 0, run.ID, run.ID, store.CopiaSeco, "", ""); err != nil {
				log.Warn("en seco: recording the short copy gone", "err", err)
			}
			record(func(d *store.DryRun) { d.Copy.Gone = true })
		}()
	}

	// The copy must run this commit first: it comes up and is ready.
	if ok, why := p.waitRollout(ctx, c.name(), run.ID); !ok {
		switch {
		case why == errSuperseded.Error():
			note("", false, M("a newer push replaced the copy before it ran this commit: that push's run checks it"))
		case why == "":
			note("", false, M("the run was cancelled before the copy ran this commit"))
		default:
			// The branch's app did not come up: a person should look, at
			// what its pods showed (before the copy goes).
			ev := p.copyEvidence(ctx, c, run, copySpec, images)
			note("", true, M("the copy did not come to run this commit: %s", why))
			set(func(dc *store.DryCopy) { dc.Started, dc.Evidence = store.DryFailed, ev })
		}
		return
	}
	set(func(dc *store.DryCopy) { dc.Started = store.DryOK })

	p.prepararCopia(ctx, app, c, copySpec, sp.Previews, &store.Release{Number: run.ID, SHA: run.SHA, Images: images, Spec: copySpec})

	// It runs this commit: the security review looks at it from outside
	// (seguridad_viva.go), only reading, before its checks.
	p.revisarCopia(ctx, app, run, c, copySpec, copias, set)

	// A dependency update's copy then passes the checks a release passes in
	// its verification, before its own checks run.
	if deps.on {
		switch health, why := p.copyHealth(ctx, app, c, copySpec); health {
		case store.DryFailed:
			ev := p.copyEvidence(ctx, c, run, copySpec, images)
			note("", true, M("the copy came up, and its checks failed: %s", why))
			set(func(dc *store.DryCopy) { dc.Health, dc.Evidence = store.DryFailed, ev })
			return
		case store.DryOK:
			set(func(dc *store.DryCopy) { dc.Health = store.DryOK })
		}
		if len(plan.Copy) == 0 {
			return // the app has no checks: coming up was the test
		}
	}

	target := &store.App{ID: app.ID, Name: c.name(), Repo: app.Repo, OrgID: app.OrgID, InstallationID: app.InstallationID}
	rel := &store.Release{Number: run.ID, SHA: run.SHA, Images: images, Spec: copySpec}
	checks := copySpec.DryChecksAmong(plan.Copy)
	if deps.on {
		checks = copySpec.DepsChecksAmong(plan.Copy)
	}
	for i := range checks {
		checks[i].Stage = spec.StageDryRun
		if checks[i].Name == spec.TestsTaskName && copySpec.Tests != nil && copySpec.Tests.URL == "" {
			if u := copias.TestURL(copySpec); u != "" {
				env := map[string]string{}
				for k, v := range checks[i].Env {
					env[k] = v
				}
				env["BASE_URL"] = u
				checks[i].Env = env
			}
		}
	}
	log.Info("en seco against a copy", "copy", c.name(), "checks", len(checks))
	save := func(t store.ReleaseTask) {
		if err := p.Store.SaveRunDryCopyTask(context.WithoutCancel(ctx), run.ID, t); err != nil {
			log.Warn("en seco: record a check against the copy", "task", t.Name, "err", err)
		}
		p.publishRun(app, run.ID)
	}
	raw := p.runTasks(ctx, target, rel, checks, spec.StageDryRun, save)
	var testsLog string
	for _, r := range raw {
		if r.Name == spec.TestsTaskName {
			testsLog = r.Log
		}
	}
	results, failed := judged(raw, len(checks), save, deps.advisory...)
	record(func(d *store.DryRun) {
		d.Copy.Tasks, d.Copy.Failed = results, d.Copy.Failed || failed
		d.Copy.PorSeguridad = d.Copy.PorSeguridad && !failed
	})
	// The pull request's comment says how its tests went, as its copy's
	// own run of them (testPreview) does, which waited for these.
	if c.Number != 0 && testsLog != "" {
		if got, reported := pruebas.Parse(testsLog); reported {
			if live, ok := copias.Get(ctx, app.Name, c.Number); ok {
				p.sayOnPull(ctx, app, run, sp, copias.URL(copySpec, c), c.Number, live.CommentID, previewTests(got))
			}
			p.recordCopyTests(ctx, app.ID, c.Number, got)
		}
	}
}

// judgeDryTests reads the app's tests' report en seco: a test that failed
// fails the check (en seco nothing is advisory: the tests are new), and
// the message counts them.
func judgeDryTests(r store.ReleaseTask) store.ReleaseTask {
	got, reported := pruebas.Parse(r.Log)
	if !reported {
		r.Status, r.Message = store.TaskFailed, M("the tests left no report: see the log of the %s task", spec.TestsTaskName)
		return r
	}
	passed, total := 0, 0
	var failed []string
	for _, t := range got {
		switch t.Status {
		case pruebas.Skipped:
			continue
		case pruebas.Passed, pruebas.Flaky:
			passed++
		default:
			failed = append(failed, t.Name)
		}
		total++
	}
	if len(failed) > 0 {
		r.Status, r.Message = store.TaskFailed, M("%d of %d tests failed: %s", len(failed), total, strings.Join(failed, "; "))
		return r
	}
	r.Message = M("%d of %d tests passed", passed, total)
	return r
}

// dryFailedNames are the checks that did not pass en seco, against either.
func dryFailedNames(run *store.Run) string {
	var names []string
	seen := map[string]bool{}
	if c := dryCopyOf(run); c != nil {
		for _, a := range c.Advisory {
			seen[a] = true // only warned
		}
	}
	add := func(tasks []store.ReleaseTask) {
		for _, t := range tasks {
			if t.Status != store.TaskSucceeded && !seen[t.Name] {
				seen[t.Name] = true
				names = append(names, "`"+t.Name+"`")
			}
		}
	}
	if run.Dry != nil {
		add(run.Dry.Tasks)
		if run.Dry.Copy != nil {
			add(run.Dry.Copy.Tasks)
		}
	}
	if c := dryCopyOf(run); c != nil && len(copyReviewStops(run)) > 0 && c.Failed {
		names = append(names, "the security review of the running copy")
	}
	if len(names) == 0 {
		if c := dryCopyOf(run); c != nil && c.Failed {
			return "the copy of the branch"
		}
		return "a check"
	}
	return strings.Join(names, ", ")
}

// dryCopyOf is what the run checked against a copy of the branch (nil:
// nothing).
func dryCopyOf(run *store.Run) *store.DryCopy {
	if run.Dry == nil {
		return nil
	}
	return run.Dry.Copy
}

// dryWhere says, in the forge's words, where what failed en seco ran:
// against the published release, the pull request's copy, or a short
// copy of the branch.
func dryWhere(run *store.Run) string {
	var where []string
	failedOn := false
	for _, t := range run.Dry.Tasks {
		failedOn = failedOn || t.Status != store.TaskSucceeded
	}
	if run.Dry.Release != 0 && failedOn {
		where = append(where, fmt.Sprintf("against release #%d", run.Dry.Release))
	}
	if c := run.Dry.Copy; c != nil && c.Failed {
		switch c.Kind {
		case store.DryCopyPull:
			where = append(where, fmt.Sprintf("against the copy of pull request #%d", c.Pull))
		default:
			where = append(where, "against a short copy of this branch")
		}
	}
	if len(where) == 0 && run.Dry.Release != 0 {
		where = append(where, fmt.Sprintf("against release #%d", run.Dry.Release))
	}
	return strings.Join(where, " and ")
}

// dryFailedTitle is the GitHub check's title for a run that passed with a
// check that failed en seco.
func dryFailedTitle(run *store.Run) string {
	if c := dryCopyOf(run); c != nil && c.Deps && c.Failed {
		switch {
		case c.Started == store.DryFailed:
			return "Build succeeded, but this dependency update did not come up on a short copy: a person must merge this"
		case c.Health == store.DryFailed:
			return "Build succeeded, but this dependency update failed its health checks on a short copy: a person must merge this"
		case c.Started == "":
			return "Build succeeded, but this dependency update could not be tested running: a person must merge this"
		}
	}
	return fmt.Sprintf("Build succeeded, but %s failed en seco %s: a person must merge this", dryFailedNames(run), dryWhere(run))
}

// approvedDryTitle is the check's title once a person approved it anyway.
func approvedDryTitle(who string, run *store.Run) string {
	return fmt.Sprintf("Build succeeded; %s approved merging it, though %s failed en seco", who, dryFailedNames(run))
}

// dryFailedSummary is the check's text: what failed, and how to merge it.
func dryFailedSummary(p *Platform, app *store.App, run *store.Run) string {
	why := fmt.Sprintf("The run passed, and this branch changes only %s's checks, so the new checks ran en seco against release #%d, the one published.", app.Name, run.Dry.Release)
	if c := dryCopyOf(run); c != nil && c.Failed {
		why = fmt.Sprintf("The run passed, and the checks ran en seco %s, where the branch's change is live.", dryWhere(run))
		if c.Deps {
			why = "The run passed, and this branch updates dependencies, so rendimiento tested it running on a short copy of itself, with the same observe, variables and a database of its own."
		}
		if c.Note != "" {
			why += " " + c.Note + "."
		}
		if c.Deps && (c.Started != store.DryOK || c.Health == store.DryFailed) {
			return fmt.Sprintf("%s "+
				"Nothing was rolled back and the release was not touched, but rendimiento does not merge it by itself, and this check stays short of success so tools that wait for green checks (Renovate's automerge) wait too.\n\n"+
				"What its pods showed is on the [run's page](%s/apps/%s/runs/%d), where **Merge anyway** merges it (it is noted in the Ruta).",
				why, p.Config.BaseURL, app.Name, run.ID)
		}
	}
	return fmt.Sprintf("%s %s failed there. "+
		"Nothing was rolled back and the release was not touched, but rendimiento does not merge it by itself, and this check stays short of success so tools that wait for green checks (Renovate's automerge) wait too.\n\n"+
		"To merge it anyway, use **Merge anyway** on the [run's page](%s/apps/%s/runs/%d) (it is noted in the Ruta, and the check turns green), or merge it in GitHub.",
		why, dryFailedNames(run), p.Config.BaseURL, app.Name, run.ID)
}

// noteMergedDespiteDry writes in the Ruta that a person merged a branch
// whose checks failed en seco: when that release rolls back, whoever looks
// finds why. Only the first yes is noted.
func (p *Platform) noteMergedDespiteDry(ctx context.Context, app *store.App, run *store.Run, who string) {
	if !run.DryFailed() || run.ApprovedBy != "" {
		return
	}
	var where []string
	failedOn := false
	for _, t := range run.Dry.Tasks {
		failedOn = failedOn || t.Status != store.TaskSucceeded
	}
	if run.Dry.Release != 0 && failedOn {
		where = append(where, fmt.Sprintf("contra la versión publicada #%d", run.Dry.Release))
	}
	if c := run.Dry.Copy; c != nil && c.Failed {
		if c.Kind == store.DryCopyPull {
			where = append(where, fmt.Sprintf("contra la copia de la solicitud #%d", c.Pull))
		} else {
			where = append(where, "contra una copia corta de la rama")
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s integró de todos modos la rama %s de %s (ejecución #%d), el %s, aunque sus pruebas en seco no pasaron %s.\n\n",
		who, run.Branch, app.Name, run.ID, time.Now().Format("2006-01-02"), strings.Join(where, " ni "))
	list := func(tasks []store.ReleaseTask) {
		for _, t := range tasks {
			if t.Status != store.TaskSucceeded {
				fmt.Fprintf(&b, "- **%s** (%s): %s\n", t.Name, t.Status, t.Message)
			}
		}
	}
	list(run.Dry.Tasks)
	if c := run.Dry.Copy; c != nil {
		list(c.Tasks)
		if c.Failed && c.Note != "" {
			fmt.Fprintf(&b, "- %s\n", c.Note)
		}
	}
	fmt.Fprintf(&b, "\nLa ejecución: %s/apps/%s/runs/%d", p.Config.BaseURL, app.Name, run.ID)
	if _, err := p.Store.AddRuta(ctx, store.RutaEntry{Kind: store.KindNota, Title: fmt.Sprintf("%s: se integró %s aunque falló en seco", app.Name, run.Branch),
		Body: b.String(), Tags: []string{"en-seco", strings.ToLower(app.Name)}, Author: who, OrgID: app.OrgID, App: app.Name}); err != nil {
		p.Log.Warn("en seco: note the merge in the Ruta", "app", app.Name, "run", run.ID, "err", err)
	}
}
