package controller

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
)

// ---- Git manda: what changed by hand (encargo 159) ----
//
// Outside Git manda, rendimiento applies with server-side apply and takes
// ownership of every field it sets: whatever someone changed by hand is put
// back. In Git manda mode (spec.git) it applies without forcing: a field
// another manager changed is a conflict, and the conflict is the drift. The
// field is left as it runs, the rest of the object is still applied, and
// status.desvio says what differs, for the app's page.

type desvioKey struct{}

// conflicto reads the field manager out of a conflict's message:
// `conflict with "kubectl" using apps/v1`.
var conflicto = regexp.MustCompile(`conflict with "([^"]*)"`)

// applyGit applies u without taking fields someone changed by hand: their
// conflicts are recorded as drift and the object is applied without them.
func (r *AppReconciler) applyGit(ctx context.Context, u *unstructured.Unstructured) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := r.Apply(ctx, client.ApplyConfigurationFromUnstructured(u.DeepCopy()), fieldOwner)
		if err == nil {
			return nil
		}
		causes, ok := conflictCauses(err)
		if !ok {
			return fmt.Errorf("apply %s %s: %w", u.GetKind(), u.GetName(), err)
		}
		live := r.liveOf(ctx, u)
		left := false
		for _, c := range causes {
			d := v1alpha1.Desvio{Objeto: u.GetKind() + "/" + u.GetName(), Campo: c.Field}
			if m := conflicto.FindStringSubmatch(c.Message); m != nil {
				d.Gestor = m[1]
			}
			path, simple := campos(c.Field)
			if simple {
				d.Git = valor(u, path)
				if live != nil {
					d.Corre = valor(live, path)
				}
				unstructured.RemoveNestedField(u.Object, path...)
				left = true
			}
			recordDesvio(ctx, d)
		}
		if !left {
			// Only fields that cannot be left out simply: the object stays
			// as it runs until a person chooses.
			return nil
		}
	}
	return nil
}

// conflictCauses are the fields of a server-side apply conflict.
func conflictCauses(err error) ([]struct{ Field, Message string }, bool) {
	if !apierrors.IsConflict(err) {
		return nil, false
	}
	var status apierrors.APIStatus
	if s, ok := err.(apierrors.APIStatus); ok {
		status = s
	} else {
		return nil, false
	}
	det := status.Status().Details
	if det == nil || len(det.Causes) == 0 {
		return nil, false
	}
	var out []struct{ Field, Message string }
	for _, c := range det.Causes {
		if c.Type == "FieldManagerConflict" {
			out = append(out, struct{ Field, Message string }{c.Field, c.Message})
		}
	}
	return out, len(out) > 0
}

// campos is a conflict's field path (.spec.replicas) as keys; simple is
// false for a path through a list (containers[name="web"]).
func campos(field string) ([]string, bool) {
	if strings.ContainsAny(field, "[]=") {
		return nil, false
	}
	parts := strings.Split(strings.TrimPrefix(field, "."), ".")
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
	}
	return parts, true
}

func valor(u *unstructured.Unstructured, path []string) string {
	v, found, err := unstructured.NestedFieldNoCopy(u.Object, path...)
	if err != nil || !found {
		return ""
	}
	return fmt.Sprint(v)
}

func (r *AppReconciler) liveOf(ctx context.Context, u *unstructured.Unstructured) *unstructured.Unstructured {
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(u.GroupVersionKind())
	if err := r.Get(ctx, client.ObjectKeyFromObject(u), live); err != nil {
		return nil
	}
	return live
}

func recordDesvio(ctx context.Context, d v1alpha1.Desvio) {
	list, ok := ctx.Value(desvioKey{}).(*[]v1alpha1.Desvio)
	if !ok {
		return
	}
	for _, x := range *list {
		if x.Objeto == d.Objeto && x.Campo == d.Campo {
			return
		}
	}
	*list = append(*list, d)
}
