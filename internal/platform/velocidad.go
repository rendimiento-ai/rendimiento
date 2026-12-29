package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/usable"
	"github.com/rendimiento-ai/rendimiento/internal/velocidad"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// ---- how long an app's paths take in a copy (previews.speed, Ruta 294) ----
//
// After a pull request's copy ran the app's own tests, the paths the app
// names are asked for a few times (internal/velocidad), at the copy's own
// address inside the cluster and nowhere else. Then the default branch is
// measured the same way: a short copy of the release that is published, its
// tests, the same paths, and it is deleted. Each of those is one more sign
// of how much the cluster varies by itself; until there are enough, nobody
// is told that a branch is slower.
//
// It only informs. A measurement that fails says so, and nothing else
// changes: no run, check or merge looks at it.

const (
	// velocidadVentana is how far back the default branch's measurements
	// count, and velocidadCada how often it is measured again once there
	// are enough.
	velocidadVentana = 14 * 24 * time.Hour
	velocidadCada    = time.Hour
	// velocidadUltimas is how many of them are looked at.
	velocidadUltimas = 10
)

// velocidadState keeps measurements from disturbing each other: one load at
// a time, and one copy of the default branch per app.
type velocidadState struct {
	carga     sync.Mutex
	principal sync.Map // app ID
	// base is where a test's copies answer (nil: inside the cluster).
	base func(copySpec spec.Spec, name string) string
}

// CopiaSpeed is what is known of how long a pull request's copy takes.
type CopiaSpeed struct {
	// Pending: this commit's copy was not measured yet.
	Pending bool                    `json:"pending,omitempty"`
	Paths   []velocidad.Comparacion `json:"paths,omitempty"`
	// Note is why it could not be measured, and MainNote why the default
	// branch could not, the last time.
	Note     string `json:"note,omitempty"`
	MainNote string `json:"mainNote,omitempty"`
	// MinMain is how many times the default branch must be measured first.
	MinMain int `json:"minMain"`
}

// speedOf is what was measured of pull request number's copy when it ran
// run, beside the default branch's (nil: nothing was).
func (p *Platform) speedOf(ctx context.Context, appID int64, number int, runID int64) *CopiaSpeed {
	got, err := p.Store.VelocidadDe(ctx, appID, number, runID)
	if err != nil {
		p.Log.Warn("speed: reading it", "pull", number, "run", runID, "err", err)
		return nil
	}
	if len(got) == 0 {
		return nil
	}
	out := &CopiaSpeed{MinMain: velocidad.MinMain}
	principal, err := p.Store.VelocidadPrincipal(ctx, appID, time.Now().Add(-velocidadVentana))
	if err != nil {
		p.Log.Warn("speed: reading the default branch's", "err", err)
	}
	if len(principal) > 0 && principal[0].Path == "" {
		out.MainNote = principal[0].Error
	}
	for _, m := range got {
		if m.Path == "" {
			out.Note = m.Error
			continue
		}
		out.Paths = append(out.Paths, velocidad.Comparar(m.Medida, medidasDe(principal, m.Path)))
	}
	return out
}

// medidasDe are path's measurements among the default branch's, the last
// velocidadUltimas.
func medidasDe(principal []store.Medicion, path string) []velocidad.Medida {
	var out []velocidad.Medida
	for _, m := range principal {
		if m.Path == path && len(out) < velocidadUltimas {
			out = append(out, m.Medida)
		}
	}
	return out
}

// medirSolicitud measures pull request number's copy, which just ran the
// app's tests, looks at its pages (previews.usability), and then does both
// with the default branch, and says it all in the pull request's comment,
// after section (how its tests went).
func (p *Platform) medirSolicitud(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, number int, images map[string]string, section string) {
	paths, pages := sp.Previews.SpeedPaths(), sp.Previews.UsabilityPaths()
	if len(paths)+len(pages) == 0 {
		return
	}
	log := p.Log.With("app", app.Name, "pull", number, "run", run.ID)
	p.pasoCopia(ctx, app.ID, number, run.ID, PasoMide)
	defer p.pasoCopia(ctx, app.ID, number, run.ID, "")
	copySpec := spec.PreviewOf(sp, number)
	c := copia{App: app.Name, Number: number}
	say := func() {
		live, ok := p.copias().Get(ctx, app.Name, number)
		if !ok || !p.copiaCorre(ctx, c, run.ID) {
			return
		}
		if text := p.medidoSection(ctx, app, number, run.ID); text != "" {
			p.sayOnPull(ctx, app, run, sp, p.copias().URL(copySpec, c), number, live.CommentID, strings.TrimSpace(section+"\n\n"+text))
		}
	}
	// Of the default branch, only what the copy has to be compared with.
	var mainPaths, mainPages []string
	if len(paths) > 0 {
		medidas, why := p.medirCopia(ctx, c.name(), copySpec, run.ID, paths)
		if !p.copiaCorre(ctx, c, run.ID) {
			return // a newer push replaced it, or it went: what was measured is not this commit's
		}
		if err := p.Store.SaveVelocidad(ctx, app.ID, number, run.ID, run.SHA, medidas, why); err != nil {
			log.Warn("speed: recording it", "err", err)
		} else {
			log.Info("speed measured", "paths", len(medidas), "why", why)
			say()
			if len(medidas) > 0 {
				mainPaths = paths
			}
		}
	}
	if len(pages) > 0 {
		seen, why := p.mirarCopia(ctx, app, c.name(), copySpec, &store.Release{Number: run.ID, SHA: run.SHA, Images: images, Spec: copySpec}, pages)
		if !p.copiaCorre(ctx, c, run.ID) {
			return
		}
		if err := p.Store.SaveMirada(ctx, app.ID, store.Mirada{Pull: number, RunID: run.ID, SHA: run.SHA, Pages: seen, Note: why}); err != nil {
			log.Warn("usability: recording it", "err", err)
		} else {
			log.Info("usability looked at", "pages", len(seen), "why", why)
			say()
			if len(seen) > 0 {
				mainPages = pages
			}
		}
	}
	if len(mainPaths)+len(mainPages) > 0 {
		p.pasoCopia(ctx, app.ID, number, run.ID, PasoCompara)
		if p.medirPrincipal(ctx, app, mainPaths, mainPages, sp.Previews.Copies()) {
			say()
		}
	}
}

// medidoSection is the comment's section of what was measured of pull
// request number's copy when it ran run: its speed, then its usability.
func (p *Platform) medidoSection(ctx context.Context, app *store.App, number int, run int64) string {
	speed := speedSection(p.speedOf(ctx, app.ID, number, run), app.DefaultBranch)
	return strings.TrimSpace(speed + "\n\n" + usabilitySection(p.usabilityOf(ctx, app.ID, number, run), app.DefaultBranch))
}

// medirTrasEnSeco measures the copy of the run's pull request when its tests
// ran en seco, once they ended, without holding the run up.
func (p *Platform) medirTrasEnSeco(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, images map[string]string) {
	if len(sp.Previews.SpeedPaths())+len(sp.Previews.UsabilityPaths()) == 0 || p.copias() == nil {
		return
	}
	go func() {
		ctx := context.WithoutCancel(ctx)
		number := p.copiedPull(ctx, app, run.Branch)
		if number == 0 || !p.copiaDespierta(ctx, app, number, run.ID) {
			return // or it waits in line: it is measured when it is made
		}
		section := ""
		if row, err := p.Store.LiveCopia(ctx, app.ID, number, 0); err == nil {
			section = strings.TrimSpace(copyTestsSection(row))
		}
		p.medirSolicitud(ctx, app, run, sp, number, images, section)
	}()
}

// copiaCorre says whether pull request's copy c is there and runs run.
func (p *Platform) copiaCorre(ctx context.Context, c copia, run int64) bool {
	live, ok := p.copias().Get(ctx, c.App, c.Number)
	return ok && (live.Release == 0 || live.Release == run)
}

// medirCopia measures paths in the copy name once it runs release: what each
// took, or, with none, why it could not be measured.
func (p *Platform) medirCopia(ctx context.Context, name string, copySpec spec.Spec, release int64, paths []string) ([]velocidad.Medida, string) {
	destinos := p.destinosDe(copySpec, name, paths)
	if len(destinos) == 0 {
		return nil, M("the speed of a copy is measured only in a cluster, at a service with a port")
	}
	if ok, why := p.waitRollout(ctx, name, release); !ok {
		return nil, M("the copy did not become healthy: %s", why)
	}
	p.velocidad.carga.Lock()
	defer p.velocidad.carga.Unlock()
	return velocidad.Medir(ctx, destinos), ""
}

// destinosDe are the addresses of paths in the copy name: always its own
// services, inside the cluster, each path at the one its ingress sends it to.
func (p *Platform) destinosDe(copySpec spec.Spec, name string, paths []string) []velocidad.Destino {
	base := p.velocidad.base
	if base == nil {
		if _, inCluster := p.copias().(kubeCopias); !inCluster {
			return nil
		}
		base = servicioInterno
	}
	var out []velocidad.Destino
	for _, path := range paths {
		one := copySpec
		svc, host := servicioDeRuta(copySpec, path)
		if svc != nil {
			one.Services = []spec.Service{*svc}
		}
		b := base(one, name)
		if b == "" {
			return nil
		}
		out = append(out, velocidad.Destino{Path: path, Base: b, Host: host})
	}
	return out
}

// servicioDeRuta is the service the copy's ingress sends path to, on its
// first domain, and that domain (nil: it has none).
func servicioDeRuta(copySpec spec.Spec, path string) (*spec.Service, string) {
	host := ""
	for _, svc := range copySpec.Services {
		if svc.Domain != "" {
			host = svc.Domain
			break
		}
	}
	if host == "" {
		return nil, ""
	}
	only, _, _ := strings.Cut(path, "?")
	var found *spec.Service
	longest := -1
	for i := range copySpec.Services {
		for _, r := range copySpec.Services[i].AllRoutes() {
			prefix := strings.TrimSuffix(r.Path, "/")
			if r.Host == host && len(prefix) > longest && (only == prefix || strings.HasPrefix(only, prefix+"/")) {
				found, longest = &copySpec.Services[i], len(prefix)
			}
		}
	}
	return found, host
}

// medirPrincipal measures paths in a short copy of the release published,
// after its own tests, as a pull request's copy is: made for this and
// deleted when it ends. It is not made past the app's most copies, nor more
// than once every velocidadCada when there are enough measurements. Its
// pages are looked at in it once for each release. True when there is
// something new to say.
func (p *Platform) medirPrincipal(ctx context.Context, app *store.App, paths, pages []string, max int) bool {
	if _, busy := p.velocidad.principal.LoadOrStore(app.ID, true); busy {
		return false
	}
	defer p.velocidad.principal.Delete(app.ID)
	log := p.Log.With("app", app.Name)
	before, err := p.Store.VelocidadPrincipal(ctx, app.ID, time.Now().Add(-velocidadVentana))
	if err != nil {
		log.Warn("speed: reading the default branch's", "err", err)
		return false
	}
	if p.Dormido() {
		return false
	}
	if len(paths) > 0 && principalReciente(before, paths, time.Now()) {
		paths = nil
	}
	rel, err := p.Store.PublishedRelease(ctx, app.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Warn("speed: the published release", "err", err)
		return false
	}
	published := err == nil && rel.RunID != nil && rel.Spec.Runs()
	if published && len(pages) > 0 && p.miradaHecha(ctx, app.ID, *rel.RunID, pages) {
		pages = nil
	}
	if len(paths)+len(pages) == 0 {
		return false
	}
	var run store.Run // none until its copy is made: that try cost nothing
	saveSpeed := func(medidas []velocidad.Medida, why string) bool {
		if len(paths) == 0 {
			return false
		}
		if err := p.Store.SaveVelocidad(ctx, app.ID, 0, run.ID, run.SHA, medidas, why); err != nil {
			log.Warn("speed: recording the default branch's", "err", err)
			return false
		}
		log.Info("speed of the default branch measured", "paths", len(medidas), "why", why)
		return true
	}
	saveLook := func(seen []usable.Page, why string) bool {
		if len(pages) == 0 {
			return false
		}
		if err := p.Store.SaveMirada(ctx, app.ID, store.Mirada{RunID: run.ID, SHA: run.SHA, Pages: seen, Note: why}); err != nil {
			log.Warn("usability: recording the default branch's", "err", err)
			return false
		}
		log.Info("usability of the default branch looked at", "pages", len(seen), "why", why)
		return true
	}
	fail := func(why string) bool {
		speed, look := saveSpeed(nil, why), saveLook(nil, why)
		return speed || look
	}
	if !published {
		return fail(M("no release made by a run is published yet"))
	}
	copias := p.copias()
	copies, err := p.listarCopias(ctx, app.Name)
	copies = despiertas(copies)
	if err != nil {
		return fail(M("the app's copies could not be read"))
	}
	if len(copies) >= max {
		return fail(M("there was no room for its copy: the app already has %d of its %d copies (previews.max)", len(copies), max))
	}
	org, err := p.orgSlug(ctx, app.ID)
	if err != nil {
		return fail(M("the app's organization could not be read"))
	}
	run = store.Run{ID: *rel.RunID, SHA: rel.SHA, Branch: app.DefaultBranch}
	c, copySpec := copia{App: app.Name, Run: run.ID}, spec.ShortCopyOf(rel.Spec, run.ID)
	// Written down first: a branch's checks en seco do not count it
	// (sinPrincipal).
	if err := p.Store.CopiaMade(ctx, app.ID, 0, run.ID, run.ID, run.Branch); err != nil {
		log.Warn("speed: recording the short copy", "err", err)
		return false
	}
	defer func() {
		if err := copias.Delete(ctx, c); err != nil {
			log.Warn("speed: deleting the short copy", "copy", c.name(), "err", err) // the sweep takes it
			return
		}
		if err := p.Store.CopiaGone(ctx, app.ID, 0, run.ID, run.ID, store.CopiaSeco, "", ""); err != nil {
			log.Warn("speed: recording the short copy gone", "err", err)
		}
	}()
	if err := copias.PutShort(ctx, app, org, copySpec, rel.Images, &run); err != nil {
		return fail(M("its copy could not be made: %v", err))
	}
	p.datos.olvidar(c.name())
	if ok, why := p.waitRollout(ctx, c.name(), run.ID); !ok {
		return fail(M("the copy did not become healthy: %s", why))
	}
	copyRel := &store.Release{Number: run.ID, SHA: run.SHA, Images: rel.Images, Spec: copySpec}
	if why := p.prepararCopia(ctx, app, c, copySpec, rel.Spec.Previews, copyRel); why != "" {
		return fail(why)
	}
	if copySpec.Tests != nil {
		// What they leave (data, a warm process) is part of measuring it
		// the same way; what they say was said when it was released.
		if _, why := p.correrPruebas(ctx, app, c.name(), copySpec, copyRel); why != "" {
			return fail(M("its own tests could not run first, as in the pull request's copy"))
		}
	}
	speed, look := false, false
	if len(paths) > 0 {
		speed = saveSpeed(p.medirCopia(ctx, c.name(), copySpec, run.ID, paths))
	}
	if len(pages) > 0 {
		look = saveLook(p.mirarCopia(ctx, app, c.name(), copySpec, copyRel, pages))
	}
	return speed || look
}

// sinPrincipal are an app's copies without the default branch's short one,
// which lives only while it is measured: it must not leave a branch without
// the short copy its checks en seco need.
func (p *Platform) sinPrincipal(ctx context.Context, app *store.App, copies []copia) []copia {
	var out []copia
	for _, c := range copies {
		if c.Run != 0 {
			if row, err := p.Store.LiveCopia(ctx, app.ID, 0, c.Run); err == nil && row.Branch == app.DefaultBranch {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// principalReciente says whether the default branch needs no measuring now:
// each path was measured enough times and one of them lately, or the last
// try failed lately after making its copy (without one, trying again costs
// nothing).
func principalReciente(before []store.Medicion, paths []string, now time.Time) bool {
	if len(before) == 0 || now.Sub(before[0].At) > velocidadCada {
		return false
	}
	if before[0].Path == "" {
		return before[0].RunID != 0
	}
	for _, path := range paths {
		if len(medidasDe(before, path)) < velocidad.MinMain {
			return false
		}
	}
	return true
}

// speedSection is the comment's section of how long the copy's paths take
// ("" when nothing was measured), main being the default branch.
func speedSection(s *CopiaSpeed, main string) string {
	if s == nil {
		return ""
	}
	if s.Note != "" {
		return M("**Speed:** not measured: %s. It changes nothing else.", s.Note)
	}
	lines := []string{M("**Speed** (it only informs):")}
	slower, wait := false, false
	for _, c := range s.Paths {
		path, took := "`"+strings.ReplaceAll(c.Path, "`", "'")+"`", fmtTarda(c.P50)
		line := M("- %s takes %s; on %s, between %s and %s.", path, took, main, fmtTarda(c.From), fmtTarda(c.To))
		switch c.State {
		case velocidad.Lenta:
			slower = true
			line = M("- **%s is slower:** it takes %s; on %s, between %s and %s.", path, took, main, fmtTarda(c.From), fmtTarda(c.To))
		case velocidad.NoSabe:
			wait = true
			line = M("- %s takes %s. Whether that is slower than %s cannot be known yet: it was measured %d of the %d times needed.", path, took, main, c.Main, velocidad.MinMain)
		case velocidad.Nueva:
			line = M("- %s takes %s; %s does not answer it.", path, took, main)
		case velocidad.Pocas:
			line = M("- %s answered well only %d times, too few to say.", path, c.Good())
		case velocidad.Fallo:
			line = M("- %s did not answer well (%s).", path, c.Error)
		}
		if c.Errors > 0 && c.Good() > 0 {
			line += " " + M("It failed %d of %d times (%s).", c.Errors, c.Samples, c.Error)
		}
		lines = append(lines, line)
	}
	if slower {
		lines = append(lines, "", M("Look at what this branch changed on what is slower; the next push measures it again. It does not stop merging."))
	}
	if wait && s.MainNote != "" {
		lines = append(lines, "", M("%s could not be measured the last time: %s.", main, s.MainNote))
	}
	return strings.Join(lines, "\n")
}

// fmtTarda is a time in milliseconds for people.
func fmtTarda(ms float64) string {
	switch {
	case ms >= 1000:
		return fmt.Sprintf("%.1f s", ms/1000)
	case ms >= 10:
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.1f ms", ms)
}
