package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/usable"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- what is hard to use on an app's pages in a copy (previews.usability, Ruta 294) ----
//
// After a pull request's copy ran the app's own tests, the pages the app
// names are opened in it with the browser of the tests' image, as a phone
// and as a computer (internal/usable). The default branch's are looked at
// once for each release, in the short copy its speed is measured in too, so
// that only what the branch brought is told.
//
// It only informs, like the speed: a look that fails says so, and nothing
// else changes.

// UsabilityTask is the name of the task that opens the pages.
const UsabilityTask = "usabilidad"

// CopiaUsability is what is known of how hard a pull request's copy is to use.
type CopiaUsability struct {
	// Pending: this commit's copy was not looked at yet.
	Pending bool              `json:"pending,omitempty"`
	Pages   []CopiaUsablePage `json:"pages,omitempty"`
	// Note is why it could not be looked at, and MainNote why the default
	// branch could not, so that what is new is not known.
	Note     string `json:"note,omitempty"`
	MainNote string `json:"mainNote,omitempty"`
	// Look names its pictures: /api/apps/{app}/copias/{n}/capturas/{look}.
	Look int64 `json:"look,omitempty"`
}

// CopiaUsablePage is a page beside the default branch's.
type CopiaUsablePage struct {
	usable.PageDiff
	Picture bool `json:"picture,omitempty"`
}

// usabilityOf is what was seen of pull request number's copy when it ran
// run, beside the default branch's (nil: nothing was).
func (p *Platform) usabilityOf(ctx context.Context, appID int64, number int, runID int64) *CopiaUsability {
	got, err := p.Store.UltimaMirada(ctx, appID, number, runID)
	if err != nil {
		p.Log.Warn("usability: reading it", "pull", number, "run", runID, "err", err)
		return nil
	}
	if got == nil {
		return nil
	}
	out := &CopiaUsability{Note: got.Note, Look: got.ID}
	if got.Note != "" {
		return out
	}
	main, err := p.miradaPrincipal(ctx, appID)
	if err != nil {
		p.Log.Warn("usability: reading the default branch's", "err", err)
	}
	var pages []usable.Page
	if main != nil {
		pages, out.MainNote = main.Pages, main.Note
	}
	for _, d := range usable.Compare(got.Pages, pages, main != nil && main.Note == "") {
		out.Pages = append(out.Pages, CopiaUsablePage{PageDiff: d, Picture: slices.Contains(got.Pictures, fmt.Sprintf("%d %s", d.Width, d.Path))})
	}
	return out
}

// miradaPrincipal is the look at the release published, or why the last try
// made no copy of it (nil: none yet).
func (p *Platform) miradaPrincipal(ctx context.Context, appID int64) (*store.Mirada, error) {
	rel, err := p.Store.PublishedRelease(ctx, appID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if err == nil && rel.RunID != nil {
		if m, err := p.Store.UltimaMirada(ctx, appID, 0, *rel.RunID); m != nil || err != nil {
			return m, err
		}
	}
	return p.Store.UltimaMirada(ctx, appID, 0, 0)
}

// miradaHecha says whether the release run was looked at already, at every
// page, or tried to lately.
func (p *Platform) miradaHecha(ctx context.Context, appID, run int64, paths []string) bool {
	m, err := p.Store.UltimaMirada(ctx, appID, 0, run)
	if err != nil {
		p.Log.Warn("usability: reading the default branch's", "err", err)
		return true
	}
	if m == nil {
		return false
	}
	seen := map[string]bool{}
	for _, pg := range m.Pages {
		// One that did not load may load the next time.
		seen[pg.Path] = pg.Error == "" || strings.HasPrefix(pg.Error, "HTTP 4")
	}
	for _, path := range paths {
		if !seen[path] {
			return time.Since(m.At) < velocidadCada
		}
	}
	return true
}

// mirarCopia opens the app's pages in the copy name, which runs rel: what
// was found, or why it could not be looked at.
func (p *Platform) mirarCopia(ctx context.Context, app *store.App, name string, copySpec spec.Spec, rel *store.Release, paths []string) ([]usable.Page, string) {
	if copySpec.Tests == nil {
		return nil, M("the app has no tests of its own (tests:), whose image brings the browser")
	}
	list, err := json.Marshal(paths)
	if err != nil {
		return nil, err.Error()
	}
	if ok, why := p.waitRollout(ctx, name, rel.Number); !ok {
		return nil, M("the copy did not become healthy: %s", why)
	}
	// One at a time, and never while a copy's speed is measured: a browser
	// would slow what is being timed.
	p.velocidad.carga.Lock()
	defer p.velocidad.carga.Unlock()
	task := copySpec.Tests.LookTask(&copySpec, UsabilityTask, usable.Script, map[string]string{usable.PathsEnv: string(list)}, usable.Timeout)
	res, ok := p.enCopia(ctx, app, name, copySpec, rel, task)
	if !ok {
		return nil, M("this run has no image of %s", copySpec.Tests.Build)
	}
	pages, done, noBrowser := usable.Parse(res.Log)
	switch {
	case noBrowser:
		return nil, M("the tests' image has no Playwright for Node, which opens the pages")
	case len(pages) == 0:
		return nil, M("the browser did not open the pages (%s)", res.Message)
	case !done:
		p.Log.Warn("usability: it did not get to every page", "app", app.Name, "copy", name, "pages", len(pages), "message", res.Message)
	}
	return pages, ""
}

// usabilitySection is the comment's section of what is hard to use in the
// copy ("" when it was not looked at), main being the default branch.
func usabilitySection(u *CopiaUsability, main string) string {
	if u == nil {
		return ""
	}
	if u.Note != "" {
		return M("**Usability:** not looked at: %s. It changes nothing else.", u.Note)
	}
	const most = 8 // the card has them all
	var lines []string
	fresh, old, unknown := 0, 0, false
	for _, pg := range u.Pages {
		where := "`" + strings.ReplaceAll(pg.Path, "`", "'") + "`"
		if pg.Error != "" {
			lines = append(lines, M("- %s could not be looked at, at %d px (%s).", where, pg.Width, pageError(pg.Error)))
			continue
		}
		old += pg.Old
		unknown = unknown || !pg.Known
		for _, f := range pg.Findings {
			if fresh++; fresh <= most {
				lines = append(lines, "- "+M("%s, at %d px: %s", where, pg.Width, findingText(f)))
			}
		}
	}
	if fresh > most {
		lines = append(lines, M("- And %d more, on the copy's card in rendimiento.", fresh-most))
	}
	head := M("**Usability** (it only informs): nothing new that is hard to use.")
	switch {
	case unknown && fresh > 0:
		head = M("**Usability** (it only informs): hard to use, %d. Which of them %s already had is not known yet.", fresh, main)
	case fresh > 0:
		head = M("**Usability** (it only informs): new and hard to use, that %s does not have: %d.", main, fresh)
	}
	if old > 0 {
		head += " " + M("%s already had %d.", main, old)
	}
	if fresh > 0 {
		lines = append(lines, "", M("The copy's card in rendimiento shows where each one is. It does not stop merging."))
	}
	return strings.TrimSpace(head + "\n\n" + strings.Join(lines, "\n"))
}

// pageError is why a page could not be looked at, for people.
func pageError(e string) string {
	switch e {
	case "timeout":
		return M("it took too long to open")
	case "away":
		return M("it leads out of the copy")
	case "no answer":
		return M("it did not open")
	}
	return e
}

// findingText is a finding for people.
func findingText(f usable.Finding) string {
	what := "«" + strings.NewReplacer("`", "'", "\n", " ", "<", "‹", ">", "›", "@", "@\u200b", "[", "(", "]", ")").Replace(f.What) + "»"
	switch f.Rule {
	case usable.Wide:
		return M("the page is %s px wider than the screen; %s sticks out", f.Detail, what)
	case usable.Small:
		return M("%s is small for a finger (%s px; 44×44 is comfortable)", what, f.Detail)
	case usable.NoName:
		return M("%s has no name, so a screen reader cannot say what it is", what)
	case usable.Contrast:
		has, needs, _ := strings.Cut(f.Detail, "/")
		return M("%s hardly stands out from what is behind it (contrast %s; it needs %s)", what, has, needs)
	}
	return M("%s has very small letters (%s px; 12 is the least)", what, f.Detail)
}
