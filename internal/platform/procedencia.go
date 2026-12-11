package platform

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/procedencia"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Signed provenance (encargo 117) ----
//
// What a run built is signed as soon as it passes, branch or not: app,
// commit, branch, run, and the encargo and agent behind the branch. A
// release then signs its images again, with its number and what let it
// out (the policies of encargo 116, who said yes, and the encargos of the
// branches it carries). Signing never fails a run: what could not be
// signed is written down with why.

// encargoEnRama reads the encargo of a branch named the platform's way
// (feature/encargo-117-…, fix/encargo-9-…).
var encargoEnRama = regexp.MustCompile(`(?:^|/)encargo-(\d+)(?:-|$)`)

// copiaDe is the end of a copy's name: PreviewName's -pr-12, ShortCopyName's
// -seco-40.
var copiaDe = regexp.MustCompile(`-(pr|seco)-\d+$`)

// encargoDe is the encargo worked on a branch, and its agent.
func (p *Platform) encargoDe(ctx context.Context, app *store.App, branch string) (procedencia.Encargo, bool) {
	if branch == "" || branch == app.DefaultBranch {
		return procedencia.Encargo{}, false
	}
	var n int64
	if m := encargoEnRama.FindStringSubmatch(branch); m != nil {
		n, _ = strconv.ParseInt(m[1], 10, 64)
	}
	e, err := p.Store.EncargoDeRama(ctx, app.ID, branch, n)
	if err != nil {
		return procedencia.Encargo{}, false
	}
	agent := e.KeyName
	if agent == "" && e.ByAgent {
		agent = e.CreatedBy
	}
	return procedencia.Encargo{ID: e.ID, Title: e.Title, Agent: agent}, true
}

// constanciaDe is what a run vouches for.
func (p *Platform) constanciaDe(ctx context.Context, app *store.App, run *store.Run) procedencia.Constancia {
	c := procedencia.Constancia{App: app.Name, Commit: run.SHA, Branch: run.Branch, Run: run.ID, Platform: p.Config.BaseURL}
	if e, ok := p.encargoDe(ctx, app, run.Branch); ok {
		c.Encargos = append(c.Encargos, e)
	}
	return c
}

// firmarConstruidas signs the images a run built.
func (p *Platform) firmarConstruidas(ctx context.Context, app *store.App, run *store.Run, steps []pipeline.Step, results map[string]pipeline.StepResult) {
	if p.Firmas == nil {
		return
	}
	var base *procedencia.Constancia
	for _, s := range steps {
		r, ok := results[s.ID]
		if s.Kind != pipeline.KindBuild || !ok || r.Status != pipeline.StatusSucceeded || r.Digest == "" {
			continue
		}
		if base == nil {
			c := p.constanciaDe(ctx, app, run)
			base = &c
		}
		c := *base
		c.Service = s.Service
		p.firmar(ctx, app, run.ID, nil, s.Service, s.Target+"@"+r.Digest, c)
	}
}

// firmarVersion signs a release's images of the platform's registry again,
// with what let the release out.
func (p *Platform) firmarVersion(ctx context.Context, app *store.App, run *store.Run, rel *store.Release, pols []store.ReleasePolitica) {
	if p.Firmas == nil {
		return
	}
	c := p.constanciaDe(ctx, app, run)
	c.Release = rel.Number
	vistos := map[int64]bool{}
	for _, e := range c.Encargos {
		vistos[e.ID] = true
	}
	for _, pol := range pols {
		if pol.Outside {
			c.Outside = true
			continue
		}
		if pol.Policy != "" {
			c.Policies = append(c.Policies, pol.Policy)
		}
		c.Approved = append(c.Approved, pol.ApprovedBy...)
		if e, ok := p.encargoDe(ctx, app, pol.Branch); ok && !vistos[e.ID] {
			vistos[e.ID] = true
			c.Encargos = append(c.Encargos, e)
		}
	}
	// An app without policies (or a commit merged on the forja) leaves no
	// policy row naming its branch: the branch's run that tested these very
	// files (tested once) still does.
	if antes := p.yaProbado(ctx, app, run); antes != nil {
		if e, ok := p.encargoDe(ctx, app, antes.Branch); ok && !vistos[e.ID] {
			c.Encargos = append(c.Encargos, e)
		}
	}
	for svc, img := range rel.Images {
		if !procedencia.EnRegistro(img, p.Config.Registry) {
			continue // a ready-made image: not built here, the release carries it as given
		}
		cs := c
		cs.Service = svc
		p.firmar(ctx, app, run.ID, &rel.ID, svc, img, cs)
	}
}

func (p *Platform) firmar(ctx context.Context, app *store.App, runID int64, relID *int64, svc, ref string, c procedencia.Constancia) {
	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c.Signed = time.Now().UTC().Format(time.RFC3339)
	got, err := p.Firmas.Firmar(fctx, ref, c)
	f := store.FirmaImagen{AppID: app.ID, RunID: &runID, ReleaseID: relID, Service: svc, Image: ref}
	if got != "" {
		f.Image = got
	}
	c.Reference = f.Image
	f.Constancia, _ = json.Marshal(c)
	if err != nil {
		f.Error = err.Error()
		p.Log.Warn("provenance: sign an image", "app", app.Name, "image", ref, "err", err)
	}
	if err := p.Store.GuardarFirma(ctx, f); err != nil {
		p.Log.Warn("provenance: note a signature", "app", app.Name, "image", ref, "err", err)
	}
}

// ImagenesLiberadas are the images the releases of the app of a namespace
// carry, for the admission: what each release built or reused, its
// ready-made images and its databases' (render.NeedServices).
func (p *Platform) ImagenesLiberadas(ctx context.Context, app string) (map[string]bool, error) {
	imgs, specs, err := p.Store.ImagenesLiberadas(ctx, app, 50)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range imgs {
		for _, i := range m {
			out[i] = true
		}
	}
	for _, sp := range specs {
		for _, s := range sp.Services {
			if s.Image != "" {
				out[s.Image] = true
			}
		}
		for _, j := range sp.Jobs {
			if j.Image != "" {
				out[j.Image] = true
			}
		}
		for _, s := range render.NeedServices(sp) {
			if s.Image != "" {
				out[s.Image] = true
			}
		}
	}
	return out, nil
}

// Liberadas is ImagenesLiberadas for the app of a namespace (its label
// rendimiento.ai/app), kept a minute: the admission asks for every pod.
type Liberadas struct {
	P   *Platform
	mu  sync.Mutex
	por map[string]liberadasVistas
}

type liberadasVistas struct {
	imgs map[string]bool
	at   time.Time
}

// De are the images released for the app of namespace ns.
func (l *Liberadas) De(ctx context.Context, ns string) (map[string]bool, error) {
	l.mu.Lock()
	if v, ok := l.por[ns]; ok && time.Since(v.at) < time.Minute {
		l.mu.Unlock()
		return v.imgs, nil
	}
	l.mu.Unlock()
	var n corev1.Namespace
	if err := l.P.Kube.Get(ctx, client.ObjectKey{Name: ns}, &n); err != nil {
		return nil, err
	}
	app := n.Labels[render.LabelApp]
	if _, copia := n.Labels[render.LabelPreview]; copia || copiaDe.MatchString(app) {
		app = copiaDe.ReplaceAllString(app, "") // a copy runs what its app released, and its branch's signed images
	}
	if amb := n.Labels[render.LabelAmbiente]; amb != "" {
		app = strings.TrimSuffix(app, "-"+amb) // an environment runs what its app's environments got (encargo 158)
	}
	imgs := map[string]bool{}
	if app != "" {
		var err error
		if imgs, err = l.P.ImagenesLiberadas(ctx, app); err != nil {
			return nil, err
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.por == nil || len(l.por) > 500 {
		l.por = map[string]liberadasVistas{}
	}
	l.por[ns] = liberadasVistas{imgs: imgs, at: time.Now()}
	return imgs, nil
}
