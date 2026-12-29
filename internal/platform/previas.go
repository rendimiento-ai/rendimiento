package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- preview environments (decision 136, step 12, slice 2) ----
//
// A pull request of an app that asks for previews gets a live copy: an App
// object of its own, <app>-pr-<number>, with the copy's spec (spec.PreviewOf)
// and the images its branch's run built, so nothing is built twice. The
// controller deploys it in its own namespace like any app. A copy is never
// a release: it has no history, verification or rollback.

// Labels and annotations of a copy's App object.
const (
	labelPreviewOf    = "rendimiento.ai/preview-of" // the app it copies
	labelShortCopy    = "rendimiento.ai/seco-run"   // a short copy's run, for its checks en seco
	annotationPushed  = "rendimiento.ai/pushed-at"  // when its branch last ran
	annotationComment = "rendimiento.ai/comment"    // the pull request's comment kept for it
)

// previewSweep is how often copies of closed or idle pull requests are
// looked for.
const previewSweep = 10 * time.Minute

// PreviewName is the App object of pull request number's copy.
func PreviewName(app string, number int) string { return fmt.Sprintf("%s-pr-%d", app, number) }

// ShortCopyName is the App object of the short copy run makes for its
// checks en seco, when its branch has no pull request.
func ShortCopyName(app string, run int64) string { return fmt.Sprintf("%s-seco-%d", app, run) }

// previewURL is the copy's address: its first service with a domain.
func previewURL(copy spec.Spec) string {
	for _, svc := range copy.Services {
		if svc.Domain != "" {
			return "https://" + svc.Domain
		}
	}
	return ""
}

// openPullOf is the open pull request of a branch, from the app's own
// repository (0 when none, or a fork's).
func (p *Platform) openPullOf(ctx context.Context, a *store.App, branch string) int {
	pr, _ := p.openPull(ctx, a, branch)
	return pr.Number
}

// openPull is the open pull request of a branch, from the app's own
// repository; false when none, or a fork's.
func (p *Platform) openPull(ctx context.Context, a *store.App, branch string) (forja.Change, bool) {
	got, ok := p.recentPulls(ctx, a)
	if !ok {
		return forja.Change{}, false
	}
	for _, pr := range got.prs {
		if pr.Head.Ref == branch && pr.State == "open" && (pr.Head.Repo.FullName == "" || pr.Head.Repo.FullName == a.Repo) {
			return pr, true
		}
	}
	return forja.Change{}, false
}

// copiedPull is the open pull request of a branch that gets a copy by
// itself: from the app's own repository, and not a dependency update
// (Renovate's, Dependabot's), which would fill the app's copies with
// updates nobody looks at; 0 when none.
func (p *Platform) copiedPull(ctx context.Context, a *store.App, branch string) int {
	if pr, ok := p.openPull(ctx, a, branch); ok && !depsPull(pr, a) {
		return pr.Number
	}
	return 0
}

// depsBranch says whether pull request number, on branch, is a dependency
// update: by its labels when GitHub has it among the latest, else by the
// branch's name.
func (p *Platform) depsBranch(ctx context.Context, a *store.App, number int, branch string) bool {
	if got, ok := p.recentPulls(ctx, a); ok {
		for _, pr := range got.prs {
			if pr.Number == number {
				return depsPull(pr, a)
			}
		}
	}
	return kindOf(branch, a.DefaultBranch, nil) == KindDeps
}

// deployPreview gives a branch's open pull request its copy once the
// branch's run passed: the App object is written (made the first time) with
// the run's images, or it waits in line when the app has its most awake,
// and a "preview" check on the commit links to the copy's address.
// testsEnSeco says the branch's tests run en seco against the copy
// (dryOnCopy, after this): the copy's own run of them is left to those.
// exige says some of the branch's checks need the copy: it does not wait.
func (p *Platform) deployPreview(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, images map[string]string, testsEnSeco, exige bool) {
	if sp.Previews == nil || p.copias() == nil || run.Deploy {
		return
	}
	number := p.copiaDeRun(ctx, app, run)
	if number == 0 {
		return
	}
	p.lugares.Lock()
	defer p.lugares.Unlock()
	if !p.entraCopia(ctx, app, number, sp.Previews.Copies(), exige) {
		p.Log.Info("preview waits in line", "app", app.Name, "pull", number, "run", run.ID)
		return
	}
	p.deployPreviewOf(ctx, app, run, sp, images, number, testsEnSeco)
}

// deployPreviewOf writes pull request number's copy from a run that passed.
// The caller holds p.lugares and left it a place.
func (p *Platform) deployPreviewOf(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, images map[string]string, number int, testsEnSeco bool) {
	copias := p.copias()
	if copias == nil {
		return
	}
	log := p.Log.With("app", app.Name, "pull", number)
	copy := spec.PreviewOf(sp, number)
	org, err := p.orgSlug(ctx, app.ID)
	if err != nil {
		log.Warn("preview: the app's organization", "err", err)
		return
	}
	// One comment on the pull request, edited on each push: the address,
	// the commit and when the copy goes.
	url := copias.URL(copy, copia{App: app.Name, Number: number})
	if url == "" {
		// In a cluster a copy is reached at its domain's pr-<number> host.
		log.Info("preview: not made, the app has no domain for the copy's address")
		return
	}
	before, _ := copias.Get(ctx, app.Name, number)
	commentID := before.CommentID
	until := p.copyDeadline(ctx, app.ID, number, time.Now(), sp.Previews.KeepDays())
	juntas := store.EsJuntas(number) // no pull request to say it in
	if p.Forja != nil && !juntas {
		body := inForjaWords(app, previewComment(number, url, run, p.Config.BaseURL, app.Name, until))
		if id, err := p.repos(app).Comment(ctx, app.InstallationID, app.Repo, number, commentID, body); err == nil {
			commentID = id
		} else {
			log.Warn("preview: its comment", "err", err)
		}
	}
	if err := copias.Put(ctx, app, org, copy, images, run, number, commentID); err != nil {
		log.Warn("preview: writing it", "err", err)
		return
	}
	if err := p.Store.CopiaMade(ctx, app.ID, number, 0, run.ID, run.Branch); err != nil {
		log.Warn("preview: recording it", "err", err)
	}
	log.Info("preview deployed", "run", run.ID, "url", url)
	if len(run.SHA) == 40 && p.Forja != nil && !juntas {
		_, err := p.repos(app).CreateCheck(ctx, app.InstallationID, app.Repo, forja.Check{
			Name: "preview: " + app.Name, HeadSHA: run.SHA, Status: "completed", Conclusion: "success", DetailsURL: url,
			Output: forja.CheckOutput(M("Live at %s", url),
				inForjaWords(app, M("This pull request's copy. It is deleted when the pull request is closed, or after %d days without a push.", sp.Previews.KeepDays()))),
		})
		if err != nil {
			log.Warn("preview: its check", "err", err)
		}
	}
	if testsEnSeco {
		return // its tests, and then its speed (medirTrasEnSeco), come after
	}
	p.datos.olvidar(PreviewName(app.Name, number)) // the copy was written again: its data too
	tasks, seed := copyTasks(copy, sp.Previews)
	if sp.Tests != nil || len(sp.Previews.SpeedPaths()) > 0 || len(tasks) > 0 || seed != nil {
		// The copy's tests run once it answers, and its speed and its
		// usability are looked at after them, without holding the run up.
		go func() {
			ctx, section := context.WithoutCancel(ctx), ""
			p.pasoCopia(ctx, app.ID, number, run.ID, PasoArranca)
			defer p.pasoCopia(ctx, app.ID, number, run.ID, "")
			if sp.Tests != nil {
				section = p.testPreview(ctx, app, run, sp, copy, images, number, commentID)
			} else {
				p.waitCopia(ctx, app, number, run.ID) // what follows says why when it is not healthy
				if why := p.prepararCopia(ctx, app, copia{App: app.Name, Number: number}, copy, sp.Previews, &store.Release{Number: run.ID, SHA: run.SHA, Images: images, Spec: copy}); why != "" {
					section = datosSection(why)
					p.sayOnPull(ctx, app, run, sp, url, number, commentID, section)
				}
			}
			p.medirSolicitud(ctx, app, run, sp, number, images, section)
		}()
	}
}

// testPreview runs the app's own tests (tests:) against pull request
// number's copy once it is healthy, and adds each test's result to the
// pull request's comment (slice 4). The tests only report here: a copy is
// never a release, so nothing is blocked or rolled back, and no test's
// state (advisory, blocking) moves. It returns what it said in the comment.
func (p *Platform) testPreview(ctx context.Context, app *store.App, run *store.Run, sp, copy spec.Spec, images map[string]string, number int, commentID int64) string {
	name := PreviewName(app.Name, number)
	log := p.Log.With("app", app.Name, "pull", number)
	url := p.copias().URL(copy, copia{App: app.Name, Number: number})
	say := func(section string) string {
		p.sayOnPull(ctx, app, run, sp, url, number, commentID, section)
		return section
	}
	if ok, why := p.waitCopia(ctx, app, number, run.ID); !ok {
		if why == errGone.Error() {
			log.Info("preview not tested: it was deleted before it was healthy", "run", run.ID)
			return ""
		}
		return say(M("**Tests:** not run, the copy did not become healthy: %s.", why))
	}
	rel := &store.Release{Number: run.ID, SHA: run.SHA, Images: images, Spec: copy}
	datos := datosSection(p.prepararCopia(ctx, app, copia{App: app.Name, Number: number}, copy, sp.Previews, rel))
	p.pasoCopia(ctx, app.ID, number, run.ID, PasoPruebas)
	got, why := p.correrPruebas(ctx, app, name, copy, rel)
	if why != "" {
		return say(strings.TrimSpace(datos + "\n\n" + why))
	}
	section := say(strings.TrimSpace(datos + "\n\n" + previewTests(got)))
	p.recordCopyTests(ctx, app.ID, number, got)
	p.recordFrases(ctx, app, run, number, got)
	log.Info("preview tested", "run", run.ID, "tests", len(got))
	return section
}

// correrPruebas runs the app's own tests against its copy name, once: what
// each said, or why they said nothing. They are the copy's tests, whose
// address is the copy's even when the app gives its own (tests.url).
func (p *Platform) correrPruebas(ctx context.Context, app *store.App, name string, copy spec.Spec, rel *store.Release) ([]pruebas.Result, string) {
	res, ok := p.enCopia(ctx, app, name, copy, rel, copy.Tests.Task(&copy))
	if !ok {
		return nil, M("**Tests:** not run, this run has no image of %s.", copy.Tests.Build)
	}
	got, reported := pruebas.Parse(res.Log)
	if !reported {
		return nil, M("**Tests:** they left no report (%s).", res.Message)
	}
	return got, ""
}

// enCopia runs a task of the tests' image against the app's copy name (false:
// the run has no such image).
func (p *Platform) enCopia(ctx context.Context, app *store.App, name string, copy spec.Spec, rel *store.Release, task spec.Task) (store.ReleaseTask, bool) {
	if u := p.copias().TestURL(copy); u != "" && copy.Tests.URL == "" {
		task.Env["BASE_URL"] = u
	}
	img, ok := buildImage(rel, task.Image)
	if !ok {
		return store.ReleaseTask{}, false
	}
	task.Image = img
	runTask := p.Verify.RunTask
	if runTask == nil {
		runTask = p.Target().Tarea
	}
	return runTask(ctx, &store.App{ID: app.ID, Name: name, Repo: app.Repo, OrgID: app.OrgID, InstallationID: app.InstallationID}, rel, task), true
}

// sayOnPull adds a section (the tests' results) to the pull request's
// comment about its copy.
func (p *Platform) sayOnPull(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, url string, number int, commentID int64, section string) {
	if commentID == 0 || p.Forja == nil {
		return
	}
	until := p.copyDeadline(ctx, app.ID, number, time.Now(), sp.Previews.KeepDays())
	body := previewComment(number, url, run, p.Config.BaseURL, app.Name, until) + "\n\n" + section
	if _, err := p.repos(app).Comment(ctx, app.InstallationID, app.Repo, number, commentID, body); err != nil {
		p.Log.Warn("preview: its comment", "app", app.Name, "pull", number, "err", err)
	}
}

// copyTests counts the copy's own tests as its comment does
// (previewTests): how many passed of how many, and those that failed.
func copyTests(got []pruebas.Result) (passed, total int, failed []string) {
	for _, r := range got {
		switch r.Status {
		case pruebas.Passed:
			passed++
		case pruebas.Failed, pruebas.Flaky:
			failed = append(failed, r.Name)
		}
	}
	return passed, len(got), failed
}

// recordCopyTests keeps the copy's own tests' result for its card on the
// Caminos tab.
func (p *Platform) recordCopyTests(ctx context.Context, appID int64, number int, got []pruebas.Result) {
	passed, total, failed := copyTests(got)
	if err := p.Store.SetCopiaTests(ctx, appID, number, passed, total, failed); err != nil {
		p.Log.Warn("preview: recording its tests", "pull", number, "err", err)
	}
}

// copyDeadline is the day pull request number's copy goes when nothing is
// pushed after pushed: keep days later, or the day a person moved it to.
func (p *Platform) copyDeadline(ctx context.Context, appID int64, number int, pushed time.Time, keep int) time.Time {
	until := pushed.AddDate(0, 0, keep)
	if row, err := p.Store.LiveCopia(ctx, appID, number, 0); err == nil && row.KeepUntil != nil && row.KeepUntil.After(until) {
		until = *row.KeepUntil
	}
	return until
}

// previewTests is the comment's section of the copy's tests: how many
// passed, then each that did not.
func previewTests(got []pruebas.Result) string {
	passed := 0
	var lines []string
	for _, r := range got {
		switch r.Status {
		case pruebas.Passed:
			passed++
		case pruebas.Failed:
			lines = append(lines, M("- failed: %s", r.Name))
		case pruebas.Flaky:
			lines = append(lines, M("- failed, then passed on its retry: %s", r.Name))
		}
	}
	out := M("**Tests:** %d of %d passed against this copy.", passed, len(got))
	if len(lines) > 0 {
		out += "\n" + strings.Join(lines, "\n")
	}
	return out
}

// previewComment is the pull request's comment about its copy.
func previewComment(number int, url string, run *store.Run, baseURL, app string, until time.Time) string {
	sha := run.SHA
	if len(sha) > 7 {
		sha = sha[:7]
	}
	return M("**Preview of #%d:** %s\n\nIt shows commit `%s` (run [#%d](%s/apps/%s/runs/%d)). It is deleted when this pull request is closed or merged, or on %s if nothing is pushed before.",
		number, url, sha, run.ID, baseURL, app, run.ID, until.Format(time.DateOnly))
}

// deletePreview deletes a copy and says why in its pull request's comment:
// kind is why for the Caminos tab (store.CopiaMerged...), why in words, and
// by the person who deleted it, when one did.
func (p *Platform) deletePreview(ctx context.Context, c copia, kind, why, by string) error {
	copias := p.copias()
	if copias == nil {
		return nil
	}
	if err := copias.Delete(ctx, c); err != nil {
		return err
	}
	app, err := p.Store.GetApp(ctx, c.App)
	if err != nil {
		return nil
	}
	if err := p.Store.CopiaGone(ctx, app.ID, c.Number, c.Run, c.Release, kind, why, by); err != nil {
		p.Log.Warn("preview: recording it gone", "copy", c.name(), "err", err)
	}
	if c.Number != 0 {
		// The runs whose checks ran against it en seco stop linking to it.
		if err := p.Store.DryCopyGone(ctx, app.ID, c.Number); err != nil {
			p.Log.Warn("preview: marking it gone on its runs", "copy", c.name(), "err", err)
		}
	}
	if c.CommentID == 0 || p.Forja == nil {
		return nil
	}
	body := inForjaWords(app, M("**Preview of #%d:** deleted, %s.", c.Number, why))
	if _, err := p.repos(app).Comment(ctx, app.InstallationID, app.Repo, c.Number, c.CommentID, body); err != nil {
		p.Log.Warn("preview: its comment", "copy", c.name(), "err", err)
	}
	return nil
}

// OpenedPreview gives a pull request opened (or reopened) on a branch whose
// last run already passed its copy now, from that run's images: otherwise it
// would wait for the next push. A run still going makes the copy when it
// passes, as always. A fork's pull request never gets one.
func (p *Platform) OpenedPreview(ctx context.Context, repo string, number int, branch, headRepo string) {
	if p.copias() == nil || p.Store == nil || number == 0 || branch == "" || (headRepo != "" && !strings.EqualFold(headRepo, repo)) {
		return
	}
	apps, err := p.Store.AppsForRepo(ctx, repo)
	if err != nil {
		return
	}
	p.abriendo.Lock() // one at a time: opening it here also brings its event
	defer p.abriendo.Unlock()
	for _, a := range apps {
		// The pull request is new: what GitHub said before does not have it.
		p.forgetPulls(a.ID)
		if _, has := p.copias().Get(ctx, a.Name, number); has {
			continue // OpenPull made it, and then the event came (or the other way)
		}
		p.previewFromLastRun(ctx, a, number, branch)
	}
}

// previewFromLastRun gives pull request number its copy from its branch's
// last run, when that run passed (and is not a deploy of the main branch)
// and there is a place, unless the pull request is a dependency update.
// The forja may not list a pull request opened a moment ago yet, so it is
// not looked for in the line.
func (p *Platform) previewFromLastRun(ctx context.Context, a *store.App, number int, branch string) {
	last, err := p.Store.LastRunOf(ctx, a.ID, branch)
	if err != nil || a.Spec.Previews == nil || last.Status != store.RunSucceeded || last.Deploy || branch == a.DefaultBranch || p.depsBranch(ctx, a, number, branch) {
		return
	}
	run, sp, ok := p.runParaCopia(ctx, a, last.ID)
	if !ok {
		return
	}
	p.lugares.Lock()
	defer p.lugares.Unlock()
	if !p.entraCopia(ctx, a, number, a.Spec.Previews.Copies(), false) {
		p.Log.Info("preview waits in line", "app", a.Name, "pull", number, "run", run.ID)
		return
	}
	p.deployPreviewOf(ctx, a, run, sp, p.imagesOfRun(ctx, a, run, sp), number, false)
}

// previewFromRun writes pull request number's copy from a run that passed,
// with the spec of its commit; false when that commit asks for no previews
// or the run cannot be read.
func (p *Platform) previewFromRun(ctx context.Context, a *store.App, number int, runID int64) bool {
	run, sp, ok := p.runParaCopia(ctx, a, runID)
	if ok {
		p.deployPreviewOf(ctx, a, run, sp, p.imagesOfRun(ctx, a, run, sp), number, false)
	}
	return ok
}

// runParaCopia is a run that passed and the spec of its commit, when a copy
// can be made from it.
func (p *Platform) runParaCopia(ctx context.Context, a *store.App, runID int64) (*store.Run, spec.Spec, bool) {
	run, err := p.Store.GetRun(ctx, runID)
	if err != nil {
		return nil, spec.Spec{}, false
	}
	for _, st := range run.Steps {
		if st.Kind == string(pipeline.KindBuild) && st.Status == string(pipeline.StatusWaiting) {
			// An image still waits for a rung (peldaños): the run makes
			// the copy itself once the branch climbs and it is built.
			return nil, spec.Spec{}, false
		}
	}
	sp := p.specDe(ctx, a, run)
	return run, sp, sp.Previews != nil
}

// specDe is the app as run's commit declares it (as it is now, when that
// cannot be read).
func (p *Platform) specDe(ctx context.Context, a *store.App, run *store.Run) spec.Spec {
	if raw, err := p.repos(a).FileAt(ctx, a.InstallationID, a.Repo, spec.FileName, run.SHA); err == nil {
		if s, err := spec.Parse(raw); err == nil {
			return *s
		}
	}
	return a.Spec
}

// catchUpPreviews moves every app's line on, which also makes the copies a
// lost "opened" event left out: an open
// pull request of an app that asks for previews, with no copy, whose
// branch already passed. On a computer GitHub sends no events at all, so
// this is how a pull request opened there gets its copy.
func (p *Platform) catchUpPreviews(ctx context.Context) {
	apps, err := p.Store.ListApps(ctx)
	if err != nil {
		return
	}
	for _, a := range apps {
		p.avanzarFila(ctx, a)
	}
}

// goneOnPurpose says why pull request number's copy went, when it went
// on purpose after its branch's last run: a person deleted it
// (store.CopiaPerson) or it had no push for long (store.CopiaIdle): the next
// push makes it again, not the sweep; or it made room for others
// (store.CopiaMax): it only enters a free place. "" otherwise.
func (p *Platform) goneOnPurpose(ctx context.Context, a *store.App, number int, branch string) string {
	row, err := p.Store.LastCopia(ctx, a.ID, number)
	if err != nil || (row.GoneWhy != store.CopiaPerson && row.GoneWhy != store.CopiaMax && row.GoneWhy != store.CopiaIdle) {
		return ""
	}
	last, err := p.Store.LastRunOf(ctx, a.ID, branch)
	if err != nil || last.ID > row.RunID {
		return ""
	}
	return row.GoneWhy
}

// imagesOfRun are the images a finished run passed, from its recorded
// steps: what it built (by digest), what it reused from the app's latest
// release, and ready-made images as given.
func (p *Platform) imagesOfRun(ctx context.Context, a *store.App, run *store.Run, sp spec.Spec) map[string]string {
	targets := map[string]string{}
	for _, st := range pipeline.Plan(a.Name, p.Config.Registry, sp) {
		if st.Kind == pipeline.KindBuild {
			targets[st.ID] = st.Target
		}
	}
	var latest map[string]string
	if rel, err := p.Store.LatestRelease(ctx, a.ID); err == nil {
		latest = rel.Images
	}
	images := map[string]string{}
	for _, st := range run.Steps {
		target, built := targets[st.ID]
		switch {
		case built && st.Digest != "":
			images[st.Service] = target + "@" + st.Digest
		case built && latest[st.Service] != "":
			images[st.Service] = latest[st.Service] // reused: unchanged since the last release
		}
	}
	for _, svc := range sp.Services {
		if svc.Image != "" {
			images[svc.Name] = svc.Image
		}
	}
	return images
}

// ClosePreview deletes the copy of a closed or merged pull request, when
// GitHub says so; the sweep catches what a lost webhook leaves.
func (p *Platform) ClosePreview(ctx context.Context, repo string, number int, merged bool) {
	copias := p.copias()
	if copias == nil {
		return
	}
	apps, err := p.Store.AppsForRepo(ctx, repo)
	if err != nil {
		return
	}
	for _, a := range apps {
		c, ok := copias.Get(ctx, a.Name, number)
		if !ok {
			continue
		}
		kind, why := store.CopiaClosed, M("the pull request was closed")
		if merged {
			kind, why = store.CopiaMerged, M("the pull request was merged")
		}
		if err := p.deletePreview(ctx, c, kind, why, ""); err == nil {
			p.Log.Info("preview deleted: its pull request closed", "app", a.Name, "pull", number)
			p.forgetPulls(a.ID) // what it said before has it open
			p.siguiente(ctx, a)
		} else {
			p.Log.Warn("preview: deleting", "app", a.Name, "pull", number, "err", err)
		}
	}
}

// PreviewLoop deletes, every PreviewEvery (previewSweep), the copies whose
// app no longer asks for previews or is gone, whose pull request is closed,
// or that went longer than the app's keep without a push, and makes those
// that are missing.
func (p *Platform) PreviewLoop(ctx context.Context) {
	if p.copias() == nil {
		return
	}
	every := p.PreviewEvery
	if every <= 0 {
		every = previewSweep
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if !p.Dormido() { // asleep, no copy starts nor goes
			p.sweepPreviews(ctx, time.Now())
			p.catchUpPreviews(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (p *Platform) sweepPreviews(ctx context.Context, now time.Time) {
	copies, err := p.copias().List(ctx, "")
	if err != nil {
		p.Log.Warn("previews: listing", "err", err)
		return
	}
	for _, c := range copies {
		if kind, why := p.previewGone(ctx, c, now); why != "" {
			name := c.name()
			if err := p.deletePreview(ctx, c, kind, why, ""); err != nil {
				p.Log.Warn("previews: deleting", "copy", name, "err", err)
				continue
			}
			p.Log.Info("preview deleted", "copy", name, "why", why)
		}
	}
	p.barrerJuntas(ctx, now)
}

// previewGone says why a copy should go (kind for the Caminos tab, and
// why in words; "" to keep it).
func (p *Platform) previewGone(ctx context.Context, c copia, now time.Time) (string, string) {
	app, err := p.Store.GetApp(ctx, c.App)
	if errors.Is(err, store.ErrNotFound) {
		return store.CopiaApp, M("its app is gone")
	}
	if err != nil {
		// The database did not answer: that says nothing of the app, and
		// the next sweep asks again.
		p.Log.Warn("previews: reading the app of a copy", "copy", c.name(), "err", err)
		return "", ""
	}
	if c.Run != 0 {
		// Its run deletes it once the checks end; one left behind (the
		// platform restarted meanwhile) goes here.
		if now.Sub(c.PushedAt) > shortCopyLife {
			return store.CopiaSeco, M("its checks en seco ended long ago")
		}
		return "", ""
	}
	if app.Spec.Previews == nil {
		return store.CopiaApp, M("the app no longer asks for previews")
	}
	if now.After(p.copyDeadline(ctx, app.ID, c.Number, c.PushedAt, app.Spec.Previews.KeepDays())) {
		return store.CopiaIdle, M("no push for longer than the app keeps a copy")
	}
	got, ok := p.recentPulls(ctx, app)
	if !ok {
		return "", "" // GitHub did not answer: keep it until it does
	}
	for _, pr := range got.prs {
		if pr.Number == c.Number {
			switch {
			case pr.State == "open" && depsPull(pr, app):
				// Made before dependency updates stopped getting copies.
				return store.CopiaDeps, M("a dependency update gets no copy")
			case pr.State == "open":
				return "", ""
			case pr.MergedAt != nil:
				return store.CopiaMerged, M("the pull request was merged")
			}
			return store.CopiaClosed, M("the pull request was closed")
		}
	}
	return "", "" // not among the latest pull requests: the idle rule takes it in time
}
