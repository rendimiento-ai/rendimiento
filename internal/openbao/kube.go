package openbao

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/render"
)

const (
	// LabelOpenBao marks a Secret the platform wrote from OpenBao: it keeps
	// it in step with OpenBao, and removes it once OpenBao has no such
	// secret. A Secret without it that OpenBao has no value for is left as
	// it is (set from the app's settings, say).
	LabelOpenBao = "rendimiento.ai/openbao"
	// AnnotationRuta is where in OpenBao the Secret came from (its path,
	// never a value).
	AnnotationRuta = "rendimiento.ai/openbao-path"
	// AnnotationVersion is on the pod templates of an app whose secrets
	// come from OpenBao: a digest of their versions, so a new version rolls
	// its pods (render.Input.OpenBaoVersion).
	AnnotationVersion = render.AnnotationOpenBaoVersion
)

// Traido is one secret read for an app: Name is the Kubernetes Secret it
// goes to, Ruta where it is in OpenBao, and Secreto nil when OpenBao has
// none.
type Traido struct {
	Name, Ruta string
	Secreto    *Secreto
}

// Traer reads from OpenBao each secret of app by its Kubernetes name, and
// a digest of which OpenBao has and their versions ("" with no names). The
// digest is of versions only: never of a value.
func (f *Fuente) Traer(ctx context.Context, app string, names []string) ([]Traido, string, error) {
	if f == nil || len(names) == 0 {
		return nil, "", nil
	}
	names = append([]string(nil), names...)
	sort.Strings(names)
	h := sha256.New()
	out := make([]Traido, 0, len(names))
	for i, n := range names {
		if i > 0 && n == names[i-1] {
			continue
		}
		sec, ok, err := f.Leer(ctx, app, n)
		if err != nil {
			return nil, "", err
		}
		t := Traido{Name: n, Ruta: f.Ruta(app, n)}
		if ok {
			t.Secreto = &sec
			h.Write([]byte(n + "=" + strconv.Itoa(sec.Version) + "\n"))
		} else {
			h.Write([]byte(n + "=\n"))
		}
		out = append(out, t)
	}
	return out, hex.EncodeToString(h.Sum(nil))[:16], nil
}

// Escribir writes, in namespace ns (app's), each secret OpenBao has as a
// Secret of the same name and keys, and removes the ones it wrote before
// that OpenBao no longer has. A Secret of that name that it did not write
// is taken over when OpenBao has the secret: OpenBao is where it comes from
// now.
func Escribir(ctx context.Context, kube client.Client, ns, app string, traidos []Traido) error {
	for _, t := range traidos {
		var existing corev1.Secret
		err := kube.Get(ctx, client.ObjectKey{Namespace: ns, Name: t.Name}, &existing)
		found := err == nil
		if err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		if t.Secreto == nil {
			if found && existing.Labels[LabelOpenBao] == "true" {
				if err := kube.Delete(ctx, &existing); client.IgnoreNotFound(err) != nil {
					return err
				}
			}
			continue
		}
		data := map[string][]byte{}
		for k, v := range t.Secreto.Data {
			data[k] = bytes.Clone(v)
		}
		if !found {
			want := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: t.Name, Namespace: ns,
					Labels:      map[string]string{render.LabelManagedBy: render.ManagedBy, render.LabelApp: app, LabelOpenBao: "true"},
					Annotations: map[string]string{AnnotationRuta: t.Ruta}},
				Type: corev1.SecretTypeOpaque,
				Data: data,
			}
			// NotFound: the namespace is not there yet (a copy of an app
			// that has not deployed); the next reconcile writes it.
			if err := kube.Create(ctx, want); err != nil && !apierrors.IsAlreadyExists(err) && !apierrors.IsNotFound(err) {
				return err
			}
			continue
		}
		if existing.Labels[LabelOpenBao] == "true" && existing.Annotations[AnnotationRuta] == t.Ruta && sameData(existing.Data, data) {
			continue
		}
		if existing.Labels == nil {
			existing.Labels = map[string]string{}
		}
		if existing.Annotations == nil {
			existing.Annotations = map[string]string{}
		}
		existing.Labels[render.LabelManagedBy], existing.Labels[render.LabelApp], existing.Labels[LabelOpenBao] = render.ManagedBy, app, "true"
		existing.Annotations[AnnotationRuta] = t.Ruta
		existing.Data, existing.StringData = data, nil
		if err := kube.Update(ctx, &existing); err != nil {
			return err
		}
	}
	return nil
}

// sameData says whether two secrets hold the same keys and values.
func sameData(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		w, ok := b[k]
		if !ok || !bytes.Equal(v, w) {
			return false
		}
	}
	return true
}
