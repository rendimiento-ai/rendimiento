package platform

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/destino"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// copia is a pull request's copy wherever it runs, or a short copy of a
// branch made only to run its checks en seco (Run).
type copia struct {
	App       string // the app it copies
	Number    int    // its pull request (0 for a short copy)
	Run       int64  // the run a short copy is for (0 for a pull request's)
	PushedAt  time.Time
	CommentID int64
	// Release is the run whose images it runs (0 when unknown).
	Release int64
	// MadeAt is when it was first made (zero when unknown).
	MadeAt time.Time
	// Dormida is since when it sleeps (zero: awake); listarCopias says it.
	Dormida time.Time
}

// name is the copy's App object (or containers' name).
func (c copia) name() string {
	if c.Run != 0 {
		return ShortCopyName(c.App, c.Run)
	}
	return PreviewName(c.App, c.Number)
}

// Copias keeps the copies of pull requests: App objects in the cluster
// (kubeCopias), or containers on this computer (LocalCopias). The rules of
// when a copy is made and when it goes are the same for both, in
// previas.go.
type Copias interface {
	// List is app's copies ("" for every app's).
	List(ctx context.Context, app string) ([]copia, error)
	// Get is pull request number's copy of app, when there is one.
	Get(ctx context.Context, app string, number int) (copia, bool)
	// Put makes or replaces the copy from a run that passed.
	Put(ctx context.Context, a *store.App, org string, copy spec.Spec, images map[string]string, run *store.Run, number int, commentID int64) error
	// PutShort makes the short copy of a run that passed, for its checks
	// en seco (spec.ShortCopyOf).
	PutShort(ctx context.Context, a *store.App, org string, copy spec.Spec, images map[string]string, run *store.Run) error
	// Delete removes the copy; a copy already gone is no error.
	Delete(ctx context.Context, c copia) error
	// Sleep stops the copy and keeps its data; Wake starts it as it was.
	Sleep(ctx context.Context, c copia) error
	Wake(ctx context.Context, a *store.App, c copia) error
	// URL is where the copy answers.
	URL(copy spec.Spec, c copia) string
	// TestURL is where the app's tests reach the copy from where they run
	// ("": its domain, as for a release).
	TestURL(copy spec.Spec) string
}

// copias is where this platform keeps copies (nil: nowhere).
func (p *Platform) copias() Copias {
	if p.Copias != nil {
		return p.Copias
	}
	if p.Kube != nil {
		return kubeCopias{p.Kube}
	}
	return nil
}

// kubeCopias keeps each copy as an App object of its own, <app>-pr-<n>; the
// controller deploys it in its own namespace like any app.
type kubeCopias struct{ kube client.Client }

func (k kubeCopias) List(ctx context.Context, app string) ([]copia, error) {
	var list v1alpha1.AppList
	opts := []client.ListOption{client.HasLabels{render.LabelPreview}}
	if app != "" {
		opts = []client.ListOption{client.MatchingLabels{labelPreviewOf: app}}
	}
	if err := k.kube.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	var out []copia
	for _, a := range list.Items {
		// A copy being deleted no longer counts (its namespace may take a
		// while to go).
		if a.Spec.Preview > 0 && a.DeletionTimestamp.IsZero() {
			out = append(out, copiaOf(a))
		}
	}
	return out, nil
}

func copiaOf(a v1alpha1.App) copia {
	id, _ := strconv.ParseInt(a.Annotations[annotationComment], 10, 64)
	at, err := time.Parse(time.RFC3339, a.Annotations[annotationPushed])
	if err != nil {
		at = a.CreationTimestamp.Time
	}
	if run, _ := strconv.ParseInt(a.Labels[labelShortCopy], 10, 64); run != 0 {
		return copia{App: a.Labels[labelPreviewOf], Run: run, PushedAt: at, Release: a.Spec.Release, MadeAt: a.CreationTimestamp.Time}
	}
	return copia{App: a.Labels[labelPreviewOf], Number: a.Spec.Preview, PushedAt: at, CommentID: id, Release: a.Spec.Release, MadeAt: a.CreationTimestamp.Time}
}

func (k kubeCopias) Get(ctx context.Context, app string, number int) (copia, bool) {
	var cr v1alpha1.App
	if err := k.kube.Get(ctx, client.ObjectKey{Name: PreviewName(app, number)}, &cr); err != nil || cr.Spec.Preview == 0 {
		return copia{}, false
	}
	return copiaOf(cr), true
}

func (k kubeCopias) Put(ctx context.Context, a *store.App, org string, copy spec.Spec, images map[string]string, run *store.Run, number int, commentID int64) error {
	labels := map[string]string{render.LabelPreview: strconv.Itoa(number)}
	annotations := map[string]string{}
	if commentID != 0 {
		annotations[annotationComment] = strconv.FormatInt(commentID, 10)
	}
	return k.put(ctx, PreviewName(a.Name, number), a, org, copy, images, run, number, labels, annotations)
}

// PutShort writes the short copy as an App object of its own,
// <app>-seco-<run>, marked a copy as a pull request's is (spec.preview is
// the run's number, so the controller treats it as one), and labeled with
// its run.
func (k kubeCopias) PutShort(ctx context.Context, a *store.App, org string, copy spec.Spec, images map[string]string, run *store.Run) error {
	labels := map[string]string{render.LabelPreview: fmt.Sprintf("seco-%d", run.ID), labelShortCopy: strconv.FormatInt(run.ID, 10)}
	return k.put(ctx, ShortCopyName(a.Name, run.ID), a, org, copy, images, run, int(run.ID), labels, map[string]string{})
}

func (k kubeCopias) put(ctx context.Context, name string, a *store.App, org string, copy spec.Spec, images map[string]string, run *store.Run, preview int, labels, annotations map[string]string) error {
	for attempt := 0; ; attempt++ {
		var cr v1alpha1.App
		err := k.kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
		creating := apierrors.IsNotFound(err)
		if err != nil && !creating {
			return err
		}
		if !creating && !cr.DeletionTimestamp.IsZero() {
			// A copy a person just deleted is still going (its finalizer):
			// writing over it would be lost with it, so wait until it is
			// gone and make it anew. Workers take the next run at once
			// now, and a push right after a delete lost its copy (runs
			// 2175, 2196 and 2197, TestCopiasEnCaminos).
			if err := k.esperarQueSeVaya(ctx, name); err != nil {
				return err
			}
			attempt = -1
			continue
		}
		cr.Name = name
		cr.Labels = map[string]string{"rendimiento.ai/app-id": strconv.FormatInt(a.ID, 10), render.LabelOrg: org, labelPreviewOf: a.Name}
		for k, v := range labels {
			cr.Labels[k] = v
		}
		cr.Annotations = map[string]string{annotationPushed: time.Now().UTC().Format(time.RFC3339)}
		// Every secret the copy reads, its tasks' and tests' too (the App
		// object holds only its services): the controller gives it each
		// one's preview variant, never production's.
		if names := copy.SecretNames(); len(names) > 0 {
			cr.Annotations[render.AnnotationCopySecrets] = strings.Join(names, ",")
		}
		for k, v := range annotations {
			cr.Annotations[k] = v
		}
		cr.Spec = v1alpha1.AppSpec{Repo: a.Repo, Services: copy.Services, Postgres: copy.Postgres, Redis: copy.Redis,
			Security: copy.Security, Observe: copy.Observe, Images: images, Release: run.ID, Preview: preview}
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

// copiaSeVa is how long a deleted copy may take to go before writing it
// again gives up.
const copiaSeVa = time.Minute

// esperarQueSeVaya waits until the App object name, being deleted, is gone.
func (k kubeCopias) esperarQueSeVaya(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, copiaSeVa)
	defer cancel()
	for {
		var cr v1alpha1.App
		err := k.kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the copy %s is still being deleted: %w", name, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (k kubeCopias) Delete(ctx context.Context, c copia) error {
	cr := &v1alpha1.App{}
	cr.Name = c.name()
	if err := k.kube.Delete(ctx, cr); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

// Sleep marks the copy's App object: the controller takes its pods away and
// leaves its volumes, its address and its secrets.
func (k kubeCopias) Sleep(ctx context.Context, c copia) error {
	return k.marcar(ctx, c, strconv.Quote(time.Now().UTC().Format(time.RFC3339)))
}

func (k kubeCopias) Wake(ctx context.Context, _ *store.App, c copia) error {
	return k.marcar(ctx, c, "null")
}

func (k kubeCopias) marcar(ctx context.Context, c copia, valor string) error {
	cr := &v1alpha1.App{}
	cr.Name = c.name()
	return k.kube.Patch(ctx, cr, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"`+render.AnnotationDormida+`":`+valor+`}}}`)))
}

func (k kubeCopias) URL(copy spec.Spec, _ copia) string { return previewURL(copy) }

func (k kubeCopias) TestURL(spec.Spec) string { return "" }

// LocalCopias keeps copies on this computer, as the local destination's
// containers (destino.Local.Copiar), at <app>-pr-<n>.localhost.
type LocalCopias struct{ Local *destino.Local }

func (l LocalCopias) List(ctx context.Context, app string) ([]copia, error) {
	got, err := l.Local.Copias(ctx, app)
	if err != nil {
		return nil, err
	}
	out := make([]copia, 0, len(got))
	for _, c := range got {
		out = append(out, copia{App: c.App, Number: c.Numero, Run: c.Seco, PushedAt: c.Empujada, CommentID: c.Comentario, Release: c.Version})
	}
	return out, nil
}

func (l LocalCopias) Get(ctx context.Context, app string, number int) (copia, bool) {
	all, err := l.List(ctx, app)
	if err != nil {
		return copia{}, false
	}
	for _, c := range all {
		if c.Number == number && c.Run == 0 {
			return c, true
		}
	}
	return copia{}, false
}

func (l LocalCopias) Put(ctx context.Context, a *store.App, _ string, copy spec.Spec, images map[string]string, run *store.Run, number int, commentID int64) error {
	return l.Local.Copiar(ctx, a.Name, number, &store.Release{Number: run.ID, Spec: copy, Images: images}, commentID)
}

func (l LocalCopias) PutShort(ctx context.Context, a *store.App, _ string, copy spec.Spec, images map[string]string, run *store.Run) error {
	return l.Local.CopiarSeco(ctx, a.Name, run.ID, &store.Release{Number: run.ID, Spec: copy, Images: images})
}

func (l LocalCopias) Delete(ctx context.Context, c copia) error {
	if c.Run != 0 {
		return l.Local.QuitarCopiaSeco(ctx, c.App, c.Run)
	}
	return l.Local.QuitarCopia(ctx, c.App, c.Number)
}

func (l LocalCopias) Sleep(ctx context.Context, c copia) error {
	return l.Local.DormirCopia(ctx, c.App, c.Number)
}

func (l LocalCopias) Wake(ctx context.Context, a *store.App, c copia) error {
	return l.Local.DespertarCopia(ctx, a, c.Number)
}

func (l LocalCopias) URL(_ spec.Spec, c copia) string {
	if c.Run != 0 {
		return l.Local.DireccionCopiaSeco(c.App, c.Run)
	}
	return l.Local.DireccionCopia(c.App, c.Number)
}

// TestURL is the copy's first service with a port by its name, on the
// copy's own network, where its tests run: the copy has no domain here.
func (l LocalCopias) TestURL(copy spec.Spec) string {
	for _, svc := range copy.Services {
		if svc.Port > 0 {
			return fmt.Sprintf("http://%s:%d", svc.Name, svc.Port)
		}
	}
	return ""
}
