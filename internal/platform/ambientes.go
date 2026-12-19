package platform

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- environments before production (encargo 158, GitOps 2/7) ----
//
// An app may declare environments before production in its rendimiento.yaml
// (environments: [pruebas, produccion]). A push to its default branch then
// deploys to the first of them, not to production: each one runs as a
// lasting copy of the app (spec.EnvironmentOf), in a namespace of its own,
// <app>-<ambiente>, reading its own variant of each secret, X-<ambiente>,
// never production's. Promoting a version carries it, by digest and
// without building again, to the next environment, and from the last to
// production, keeping its number: #78 in pruebas is #78 in production.
//
// Versions in environments before production are ambiente_versiones;
// production's are releases, as before, so rollback, verification and
// everything that reads them are unchanged. Deploy tasks and checks after
// deploying run only in production for now.

// EnvironmentName is the App object (or containers' name) of an app's
// environment before production.
func EnvironmentName(app, ambiente string) string { return app + "-" + ambiente }

// Ambientes keeps the environments before production where the app runs:
// App objects in the cluster, or containers on this computer.
type Ambientes interface {
	// Put deploys v in the environment, with its spec envSpec.
	Put(ctx context.Context, a *store.App, org, ambiente string, envSpec spec.Spec, v *store.EnvironmentVersion) error
	// List is the names of the app's environments that run.
	List(ctx context.Context, app string) ([]string, error)
	// Delete removes one; one already gone is no error.
	Delete(ctx context.Context, app, ambiente string) error
}

// ambientes is where this platform runs environments (nil: nowhere).
func (p *Platform) ambientes() Ambientes {
	base := p.ambientesBase()
	if p.Servidores != nil {
		// An environment whose spec names a server runs there (encargo 163).
		return conServidores{base: base, p: p}
	}
	return base
}

// ambientesBase is where the platform itself runs environments.
func (p *Platform) ambientesBase() Ambientes {
	if p.Ambientes != nil {
		return p.Ambientes
	}
	if lc, ok := p.Copias.(LocalCopias); ok && lc.Local != nil {
		return localAmbientes{lc.Local}
	}
	if p.Kube != nil {
		return kubeAmbientes{p.Kube}
	}
	return nil
}

// kubeAmbientes keeps each environment as an App object of its own,
// <app>-<ambiente>; the controller deploys it in its own namespace like a
// copy, reading X-<ambiente> for each secret.
type kubeAmbientes struct{ kube client.Client }

// errNotOurs: an App object of that name exists and is not this app's
// environment (another app, say): it is left alone.
var errNotOurs = errors.New("not this app's environment")

func (k kubeAmbientes) Put(ctx context.Context, a *store.App, org, ambiente string, envSpec spec.Spec, v *store.EnvironmentVersion) error {
	name := EnvironmentName(a.Name, ambiente)
	for attempt := 0; ; attempt++ {
		var cr v1alpha1.App
		err := k.kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
		creating := apierrors.IsNotFound(err)
		if err != nil && !creating {
			return err
		}
		if !creating && (cr.Labels[labelPreviewOf] != a.Name || cr.Labels[render.LabelAmbiente] != ambiente) {
			return fmt.Errorf("%s: %w", name, errNotOurs)
		}
		cr.Name = name
		cr.Labels = map[string]string{"rendimiento.ai/app-id": strconv.FormatInt(a.ID, 10), render.LabelOrg: org,
			labelPreviewOf: a.Name, render.LabelAmbiente: ambiente}
		cr.Annotations = map[string]string{}
		if names := envSpec.SecretNames(); len(names) > 0 {
			cr.Annotations[render.AnnotationCopySecrets] = strings.Join(names, ",")
		}
		// Git manda's marks stay as they are (marcarGit sets them).
		git, regresar := cr.Spec.Git, cr.Spec.Regresar
		cr.Spec = v1alpha1.AppSpec{Repo: a.Repo, Services: envSpec.Services, Jobs: envSpec.Jobs, Postgres: envSpec.Postgres, Redis: envSpec.Redis,
			Security: envSpec.Security, Observe: envSpec.Observe, Images: v.Images, Release: v.Number, Ambiente: ambiente, Git: git, Regresar: regresar}
		if creating {
			err = k.kube.Create(ctx, &cr)
		} else {
			err = k.kube.Update(ctx, &cr)
		}
		if (apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err)) && attempt < 5 {
			continue
		}
		return err
	}
}

func (k kubeAmbientes) List(ctx context.Context, app string) ([]string, error) {
	var list v1alpha1.AppList
	if err := k.kube.List(ctx, &list, client.MatchingLabels{labelPreviewOf: app}, client.HasLabels{render.LabelAmbiente}); err != nil {
		return nil, err
	}
	var out []string
	for _, a := range list.Items {
		if a.Spec.Ambiente != "" && a.DeletionTimestamp.IsZero() {
			out = append(out, a.Spec.Ambiente)
		}
	}
	return out, nil
}

func (k kubeAmbientes) Delete(ctx context.Context, app, ambiente string) error {
	var cr v1alpha1.App
	err := k.kube.Get(ctx, client.ObjectKey{Name: EnvironmentName(app, ambiente)}, &cr)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if cr.Labels[labelPreviewOf] != app || cr.Spec.Ambiente != ambiente {
		return nil // not this app's environment
	}
	if err := k.kube.Delete(ctx, &cr); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

// localAmbientes runs environments as the local destination's containers,
// at <app>-<ambiente>.localhost.
type localAmbientes struct{ local *destino.Local }

func (l localAmbientes) Put(ctx context.Context, a *store.App, _, ambiente string, envSpec spec.Spec, v *store.EnvironmentVersion) error {
	return l.local.DesplegarAmbiente(ctx, a.Name, ambiente, &store.Release{AppID: a.ID, Number: v.Number, SHA: v.SHA, Spec: envSpec, Images: v.Images})
}

func (l localAmbientes) List(ctx context.Context, app string) ([]string, error) {
	return l.local.Ambientes(ctx, app)
}

func (l localAmbientes) Delete(ctx context.Context, app, ambiente string) error {
	return l.local.QuitarAmbiente(ctx, app, ambiente)
}

// deployToEnvironment records the run's version in the app's first
// environment before production and deploys it there.
func (p *Platform) deployToEnvironment(ctx context.Context, app *store.App, run *store.Run, sp spec.Spec, images map[string]string) (*store.EnvironmentVersion, error) {
	amb := p.ambientes()
	if amb == nil {
		return nil, errors.New(M("this platform has nowhere to run environments before production"))
	}
	first := sp.FirstEnvironment()
	v := &store.EnvironmentVersion{AppID: app.ID, Ambiente: first, RunID: &run.ID, SHA: run.SHA, Images: images, Spec: sp}
	if err := p.Store.CreateEnvironmentVersion(ctx, v); err != nil {
		return nil, err
	}
	return v, p.pointEnvironment(ctx, app, v)
}

// pointEnvironment deploys v in its environment, removes the environments
// the app no longer declares, and writes v to the configuration repository.
func (p *Platform) pointEnvironment(ctx context.Context, app *store.App, v *store.EnvironmentVersion) error {
	env, ok := v.Spec.EnvironmentNamed(v.Ambiente)
	if !ok {
		return errors.New(M("the app declares no environment %s", v.Ambiente))
	}
	org, err := p.orgSlug(ctx, app.ID)
	if err != nil {
		return err
	}
	manda := p.gitManda(ctx, app)
	if manda {
		// Git manda: the version goes to git first; if it cannot, nothing changes.
		if err := p.MirrorEnvironment(ctx, app, v); err != nil {
			return fmt.Errorf("%s: %w", M("the version could not be written to the configuration repository, so nothing changed"), err)
		}
	}
	amb := p.ambientes()
	if err := amb.Put(ctx, app, org, v.Ambiente, spec.EnvironmentOf(v.Spec, env), v); err != nil {
		if errors.Is(err, errNotOurs) {
			return errors.New(M("%s already exists and is not this app's environment: rename the environment", EnvironmentName(app.Name, v.Ambiente)))
		}
		return err
	}
	p.pruneEnvironments(ctx, app, v.Spec)
	if p.Hub != nil {
		p.Hub.Publish(appTopic(app.Name), events.Event{Type: "ambiente", Data: v})
	}
	if manda {
		p.marcarGit(ctx, app, true) // a new environment's App object too
	} else {
		p.mirrorEnvironment(app, v)
	}
	return nil
}

// pruneEnvironments removes the environments that run but the app's spec
// no longer declares (a renamed or removed one). It only logs a failure:
// the deploy itself went well.
func (p *Platform) pruneEnvironments(ctx context.Context, app *store.App, sp spec.Spec) {
	amb := p.ambientes()
	if amb == nil {
		return
	}
	running, err := amb.List(ctx, app.Name)
	if err != nil {
		p.Log.Warn("environments: list", "app", app.Name, "err", err)
		return
	}
	for _, name := range running {
		if _, ok := sp.EnvironmentNamed(name); ok {
			continue
		}
		if err := amb.Delete(ctx, app.Name, name); err != nil {
			p.Log.Warn("environments: remove one no longer declared", "app", app.Name, "ambiente", name, "err", err)
			continue
		}
		p.Log.Info("environments: removed one no longer declared", "app", app.Name, "ambiente", name)
	}
}

// deleteEnvironments removes every environment of an app being deleted.
func (p *Platform) deleteEnvironments(ctx context.Context, app *store.App) error {
	amb := p.ambientes()
	if amb == nil {
		return nil
	}
	running, err := amb.List(ctx, app.Name)
	if err != nil {
		return err
	}
	for _, name := range running {
		if err := amb.Delete(ctx, app.Name, name); err != nil {
			return err
		}
	}
	return nil
}

// Errors of a promotion that cannot be made.
var (
	ErrNoNextEnvironment = errors.New(M("production is the last environment: there is nowhere to promote to"))
	ErrAlreadyPromoted   = errors.New(M("that version or a newer one already runs in the next environment; going back is a rollback"))
	ErrNoEnvironment     = errors.New(M("the app does not declare that environment"))
)

// Promoted is what a promotion made: a version in the next environment
// before production, or a production release.
type Promoted struct {
	Ambiente string                    `json:"ambiente"`
	Number   int64                     `json:"number"`
	Version  *store.EnvironmentVersion `json:"version,omitempty"`
	Release  *store.Release            `json:"release,omitempty"`
}

// Promote carries version number of environment ambiente to the next one:
// the same images by digest and the same spec, without building again,
// with the same number. From the last environment before production it is
// a production release, with its pre-deploy tasks, verification and
// everything a release has. by is who promoted it.
func (p *Platform) Promote(ctx context.Context, app *store.App, ambiente string, number int64, by string) (*Promoted, error) {
	v, err := p.Store.GetEnvironmentVersion(ctx, app.ID, ambiente, number)
	if errors.Is(err, store.ErrNotFound) {
		if _, ok := app.Spec.EnvironmentNamed(ambiente); !ok {
			return nil, ErrNoEnvironment
		}
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	next := v.Spec.NextEnvironment(ambiente)
	if next == "" {
		return nil, ErrNoNextEnvironment
	}
	if next != spec.Production {
		nv, err := p.Store.PromoteEnvironmentVersion(ctx, v, next, by)
		if errors.Is(err, store.ErrAlreadyNewer) {
			return nil, ErrAlreadyPromoted
		}
		if err != nil {
			return nil, err
		}
		p.Log.Info("environments: promoted", "app", app.Name, "number", number, "from", ambiente, "to", next, "by", by)
		return &Promoted{Ambiente: next, Number: number, Version: nv}, p.pointEnvironment(ctx, app, nv)
	}

	rel, err := p.Store.PromoteToProduction(ctx, v)
	if errors.Is(err, store.ErrAlreadyNewer) {
		return nil, ErrAlreadyPromoted
	}
	if err != nil {
		return nil, err
	}
	p.Log.Info("environments: promoted to production", "app", app.Name, "number", number, "from", ambiente, "by", by)
	if v.RunID != nil {
		if run, err := p.Store.GetRun(ctx, *v.RunID); err == nil {
			pols := p.politicasDeVersion(ctx, app, run, rel.Spec, rel)
			p.firmarVersion(ctx, app, run, rel, pols)
		}
	}
	out := &Promoted{Ambiente: spec.Production, Number: number, Release: rel}
	first := false
	if prev, err := p.Store.ListReleases(ctx, app.ID, 2); err == nil && len(prev) < 2 {
		first = true
	}
	if err := p.preDeploy(ctx, app, rel, first); err != nil {
		return out, err
	}
	if err := p.pointApp(ctx, app.Name, rel); err != nil {
		return out, err
	}
	if !rel.Spec.Runs() {
		p.setVerification(app, rel, store.VerifySkipped, "nothing of this release runs: it keeps its images")
	} else {
		p.startVerification(context.WithoutCancel(ctx), app, rel)
	}
	return out, nil
}

// EnvironmentState is how an environment before production runs now, for
// the app's page and app_estado.
type EnvironmentState struct {
	Ambiente string                    `json:"ambiente"`
	Version  *store.EnvironmentVersion `json:"version,omitempty"`
	// Estado is its rollout: pendiente, sana, fallida or reemplazada, with
	// Mensaje for people.
	Estado  string `json:"estado,omitempty"`
	Mensaje string `json:"mensaje,omitempty"`
	// Next is the environment a promotion takes it to (produccion last).
	Next string `json:"next"`
	// Promotable: a version runs here that the next environment has not
	// run, nor a newer one.
	Promotable bool `json:"promotable"`
	// URL is the environment's address (its first service with a domain;
	// "" when none has one). On a server, its first service's address on
	// the server's network, when the server publishes there.
	URL string `json:"url,omitempty"`
	// Servidor is the server of one's own it runs on (encargo 163).
	Servidor string `json:"servidor,omitempty"`
	// Pasos are the steps of the newest version on its way here, or of the
	// one that runs: the run's own steps, deploying and starting, so a
	// person sees where it goes and what failed. Completo when it runs
	// healthy.
	Pasos    []Paso `json:"pasos,omitempty"`
	Run      int64  `json:"run,omitempty"`
	Numero   int64  `json:"numero,omitempty"`
	Completo bool   `json:"completo"`
}

// Kinds of Paso.
const (
	PasoEjecucion = "paso"      // a step of the run (Nombre is its id)
	PasoPromover  = "promover"  // promoted from Nombre
	PasoDesplegar = "desplegar" // deployed to the environment
	PasoArrancar  = "arrancar"  // its pods started healthy
	PasoVerificar = "verificar" // production's verification
)

// States of a Paso.
const (
	PasoHecho     = "hecho"
	PasoEnCurso   = "en_curso"
	PasoPendiente = "pendiente"
	PasoFallo     = "fallo"
	PasoSaltado   = "saltado"
)

// Paso is one step of a version on its way to an environment.
type Paso struct {
	Clave  string `json:"clave"`
	Nombre string `json:"nombre,omitempty"`
	Estado string `json:"estado"`
	// Detail says what failed, or how it goes.
	Detail string `json:"detail,omitempty"`
}

// Environments are the app's environments before production as they run
// now, in order (production is the app's release, as before).
func (p *Platform) Environments(ctx context.Context, app *store.App) ([]EnvironmentState, error) {
	before := app.Spec.Before()
	if len(before) == 0 {
		return nil, nil
	}
	latest, err := p.Store.LatestEnvironmentVersions(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	var prodNumber int64
	if r, err := p.Store.LatestRelease(ctx, app.ID); err == nil {
		prodNumber = r.Number
	}
	out := make([]EnvironmentState, 0, len(before))
	var runs []*store.Run
	if rs, err := p.Store.ListRuns(ctx, app.ID, 15); err == nil {
		runs = rs
	}
	for i, e := range before {
		st := EnvironmentState{Ambiente: e.Name, Next: app.Spec.NextEnvironment(e.Name), Version: latest[e.Name]}
		envSpec := app.Spec
		if st.Version != nil {
			envSpec = st.Version.Spec
		}
		if env, ok := envSpec.EnvironmentNamed(e.Name); ok {
			st.URL = SiteURL(spec.EnvironmentOf(envSpec, env))
			if env.Server != "" {
				st.Servidor = env.Server
				st.URL = ""
				if p.Servidores != nil {
					sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
					st.URL = p.Servidores.Direccion(sctx, env.Server, app.Name, e.Name)
					cancel()
				}
			}
		}
		if st.Version != nil {
			sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			est, msg, err := p.estadoAmbiente(sctx, app.Name, envSpec, e.Name, st.Version.Number)
			cancel()
			if err != nil {
				st.Estado, st.Mensaje = estadoNombre(destino.Pendiente), err.Error()
			} else {
				st.Estado, st.Mensaje = estadoNombre(est), msg
			}
			nextNumber := prodNumber
			if st.Next != spec.Production {
				if n := latest[st.Next]; n != nil {
					nextNumber = n.Number
				} else {
					nextNumber = 0
				}
			}
			st.Promotable = st.Version.Number > nextNumber
		}
		if i == 0 {
			p.pasosPrimero(ctx, &st, runs)
		} else {
			pasosVersion(&st)
		}
		out = append(out, st)
	}
	return out, nil
}

// SiteURL is the address of a spec's first service with a domain.
func SiteURL(sp spec.Spec) string {
	for _, svc := range sp.Services {
		if svc.Domain != "" {
			return "https://" + svc.Domain
		}
	}
	return ""
}

// pasosPrimero fills the steps of the first environment, where a push
// deploys: the newest run that deploys, while it has not made the version
// that runs (it goes on, or failed), else the version that runs.
func (p *Platform) pasosPrimero(ctx context.Context, st *EnvironmentState, runs []*store.Run) {
	v := st.Version
	for _, r := range runs {
		if !r.Deploy {
			continue
		}
		if v != nil && v.RunID != nil && r.ID <= *v.RunID {
			break // the version that runs is as new as any run
		}
		if r.Status == store.RunSucceeded {
			continue // it deployed nothing here (nothing to deploy)
		}
		full, err := p.Store.GetRun(ctx, r.ID)
		if err != nil {
			break
		}
		st.Run, st.Pasos = full.ID, pasosDeEjecucion(full)
		dep := Paso{Clave: PasoDesplegar, Estado: PasoPendiente}
		arr := Paso{Clave: PasoArrancar, Estado: PasoPendiente}
		switch full.Status {
		case store.RunFailed, store.RunCancelled:
			dep.Estado, arr.Estado = PasoSaltado, PasoSaltado
			if strings.HasPrefix(full.Message, "deploy to ") {
				dep.Estado, dep.Detail = PasoFallo, full.Message
			}
		case store.RunRunning:
			if todosHechos(st.Pasos) {
				dep.Estado = PasoEnCurso
			}
		}
		st.Pasos = append(st.Pasos, dep, arr)
		return
	}
	if v == nil {
		return
	}
	if v.PromovidaDe == "" && v.RunID != nil {
		if full, err := p.Store.GetRun(ctx, *v.RunID); err == nil {
			st.Run, st.Pasos = full.ID, pasosDeEjecucion(full)
		}
	}
	pasosVersion(st)
}

// pasosVersion adds the steps of the version that runs: promoted (when it
// was), deployed and started, and whether it is complete.
func pasosVersion(st *EnvironmentState) {
	v := st.Version
	if v == nil {
		return
	}
	st.Numero = v.Number
	if v.PromovidaDe != "" {
		st.Pasos = append(st.Pasos, Paso{Clave: PasoPromover, Nombre: v.PromovidaDe, Estado: PasoHecho})
	}
	st.Pasos = append(st.Pasos, Paso{Clave: PasoDesplegar, Estado: PasoHecho})
	arr := Paso{Clave: PasoArrancar}
	switch st.Estado {
	case "sana", "reemplazada":
		arr.Estado = PasoHecho
	case "fallida":
		arr.Estado, arr.Detail = PasoFallo, st.Mensaje
	default:
		arr.Estado, arr.Detail = PasoEnCurso, st.Mensaje
	}
	st.Pasos = append(st.Pasos, arr)
	st.Completo = arr.Estado == PasoHecho
}

// pasosDeEjecucion are a run's steps as Pasos: one that is left pending in
// a run that ended was skipped.
func pasosDeEjecucion(r *store.Run) []Paso {
	ended := r.Status != store.RunRunning && r.Status != store.RunQueued
	out := make([]Paso, 0, len(r.Steps))
	for _, s := range r.Steps {
		ps := Paso{Clave: PasoEjecucion, Nombre: s.ID}
		switch s.Status {
		case "succeeded", "reused":
			ps.Estado = PasoHecho
		case "running":
			ps.Estado = PasoEnCurso
		case "failed":
			ps.Estado, ps.Detail = PasoFallo, s.Message
		case "skipped":
			ps.Estado = PasoSaltado
		default:
			ps.Estado = PasoPendiente
			if ended {
				ps.Estado = PasoSaltado
			}
		}
		out = append(out, ps)
	}
	return out
}

func todosHechos(ps []Paso) bool {
	for _, x := range ps {
		if x.Estado == PasoPendiente || x.Estado == PasoEnCurso {
			return false
		}
	}
	return true
}

// PasosProduccion are the steps of production's newest release: promoted
// (when it was), deployed (its pre-deploy tasks and the apply) and
// verified, and whether it is complete.
func PasosProduccion(rel *store.Release) ([]Paso, bool) {
	if rel == nil {
		return nil, false
	}
	var out []Paso
	if rel.PromovidaDe != "" {
		out = append(out, Paso{Clave: PasoPromover, Nombre: rel.PromovidaDe, Estado: PasoHecho})
	}
	dep := Paso{Clave: PasoDesplegar, Estado: PasoHecho}
	ver := Paso{Clave: PasoVerificar}
	switch rel.VerifyStatus {
	case "":
		dep.Estado, ver.Estado = PasoEnCurso, PasoPendiente
	case store.VerifyBlocked:
		dep.Estado, dep.Detail, ver.Estado = PasoFallo, rel.VerifyMessage, PasoSaltado
	case store.VerifyRunning:
		ver.Estado = PasoEnCurso
	case store.VerifyPassed, store.VerifySkipped, store.VerifySuperseded:
		ver.Estado = PasoHecho
	default:
		ver.Estado, ver.Detail = PasoFallo, rel.VerifyMessage
	}
	out = append(out, dep, ver)
	return out, ver.Estado == PasoHecho
}

// mirrorEnvironment writes a version that reached an environment before
// production to the app's configuration repository, when it keeps one in
// Espejo mode: ambientes/<ambiente>/version.yaml and destino.yaml. It runs
// on its own, like mirrorRelease.
func (p *Platform) mirrorEnvironment(app *store.App, v *store.EnvironmentVersion) {
	if p.Store == nil {
		return
	}
	a, ver := *app, *v
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := p.MirrorEnvironment(ctx, &a, &ver); err != nil && !errors.Is(err, errGitOpsOff) {
			p.Log.Warn("gitops: write an environment's version", "app", a.Name, "ambiente", ver.Ambiente, "number", ver.Number, "err", err)
		}
	}()
}

// MirrorEnvironment writes v to the app's configuration repository, unless
// the environment already has a newer version. A failed write is logged:
// the app's page keeps production's last write.
func (p *Platform) MirrorEnvironment(ctx context.Context, app *store.App, v *store.EnvironmentVersion) error {
	g, err := p.Store.AppGitOps(ctx, app.ID)
	if err != nil {
		return err
	}
	if !g.On() {
		return errGitOpsOff
	}
	mu := gitopsLock(app.ID)
	mu.Lock()
	defer mu.Unlock()
	if latest, err := p.Store.LatestEnvironmentVersions(ctx, app.ID); err == nil {
		if cur := latest[v.Ambiente]; cur != nil && cur.Number > v.Number {
			return nil // a newer one is (or will be) written
		}
	}
	d := p.destinoAmbiente(app, v.Spec, v.Ambiente)
	// The environment's place: its folder in carpetas, its own branch or
	// repository in the other forms (encargo 160).
	sitio := gitops.SitioDe(*g, v.Ambiente)
	files, err := gitops.EnvironmentFilesEn(app.Name, v, d, sitio)
	if err != nil {
		return err
	}
	if g.Manda() {
		files = gitops.GitManda(files)
		if ctx.Value(desdeGitKey{}) != nil && sitio.Forma != store.FormaCarpetas {
			// A version git asked for: the environment's rendimiento.yaml
			// stays as the person wrote it.
			delete(files, sitio.Base())
		}
	}
	if err := p.asegurarRama(ctx, app, *g, sitio); err != nil {
		return err
	}
	sha, err := gitops.Mirror(ctx, p.repos(app), app.InstallationID, sitio.Repo, sitio.Rama, gitops.EnvironmentMessage(app.Name, v), files)
	if err == nil && sha != "" {
		p.Log.Info("gitops: environment's version written", "app", app.Name, "ambiente", v.Ambiente, "number", v.Number, "commit", sha)
	}
	return err
}

// estadoNombre is a rollout state's name, as the API gives it.
func estadoNombre(e destino.Estado) string {
	switch e {
	case destino.Sana:
		return "sana"
	case destino.Fallida:
		return "fallida"
	case destino.Reemplazada:
		return "reemplazada"
	}
	return "pendiente"
}
