package controller

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- secrets from OpenBao (encargo 175) ----
//
// With OpenBao on (AppReconciler.OpenBao), each reconcile reads from it the
// secrets the app reads and writes them as Secrets in the app's namespace,
// before its pods start; a digest of their versions goes on the pods, so a
// new version rolls them. A copy or an environment reads its variant
// (X-preview, X-<ambiente>) from OpenBao, under the app's folder, and
// writes it in the app's namespace, where previewSources takes it as
// before. With OpenBao off nothing here runs.

// openBaoNames are, for app, where its secrets go and the names it reads
// from OpenBao: its own namespace and names, or for a copy the app's
// namespace and the variants of its names. The database's and cache's
// credentials are the platform's own, never OpenBao's.
func openBaoNames(app *v1alpha1.App) (ns string, names []string) {
	if of := copyOf(app); of != "" {
		for _, n := range copySecretNames(app) {
			names = append(names, variantOf(app, n))
		}
		return of, names
	}
	s := spec.Spec{Services: app.Spec.Services, Jobs: app.Spec.Jobs}
	set := map[string]bool{}
	for _, n := range s.SecretNames() {
		set[n] = true
	}
	// The tasks' and tests' names: the platform writes them on the App
	// object when OpenBao is on (destino.Kubernetes.Aplicar).
	for _, n := range strings.Split(app.Annotations[render.AnnotationCopySecrets], ",") {
		if n = strings.TrimSpace(n); n != "" {
			set[n] = true
		}
	}
	delete(set, render.PostgresSecret)
	delete(set, render.RedisSecret)
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return app.Name, names
}

// openBaoSources reads app's secrets from OpenBao: what to write, in which
// namespace, and the digest that goes on its pods (for a copy, "": its
// copied secrets' own versions roll it). All empty with OpenBao off.
func (r *AppReconciler) openBaoSources(ctx context.Context, app *v1alpha1.App) (ns string, traidos []openbao.Traido, version string, err error) {
	if r.OpenBao == nil {
		return "", nil, "", nil
	}
	ns, names := openBaoNames(app)
	traidos, version, err = r.OpenBao.Traer(ctx, ns, names)
	if err != nil {
		return "", nil, "", fmt.Errorf("the app's secrets from OpenBao: %w", err)
	}
	if copyOf(app) != "" {
		version = ""
	}
	return ns, traidos, version, nil
}

// writeOpenBao writes what openBaoSources read into ns.
func (r *AppReconciler) writeOpenBao(ctx context.Context, ns string, traidos []openbao.Traido) error {
	if r.OpenBao == nil || len(traidos) == 0 {
		return nil
	}
	if err := openbao.Escribir(ctx, r.Client, ns, ns, traidos); err != nil {
		return fmt.Errorf("writing the app's secrets from OpenBao: %w", err)
	}
	return nil
}
