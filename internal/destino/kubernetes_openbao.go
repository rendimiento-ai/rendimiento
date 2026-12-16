package destino

import (
	"context"
	"fmt"
	"slices"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/render"
)

// secretosDeOpenBao brings from OpenBao, into the app's namespace, the
// secrets a deploy task reads, before its Job starts (encargo 175): a task
// before the first release runs before the controller has written any.
// Off without OpenBao. A copy's or an environment's are the controller's
// to write (from their variants), so they are left to it.
func (k Kubernetes) secretosDeOpenBao(ctx context.Context, app string, names []string) error {
	if k.OpenBao == nil {
		return nil
	}
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == render.PostgresSecret || n == render.RedisSecret })
	if len(names) == 0 {
		return nil
	}
	var cr v1alpha1.App
	if err := k.Kube.Get(ctx, client.ObjectKey{Name: app}, &cr); err == nil && cr.Labels[render.LabelPreviewOf] != "" {
		return nil
	}
	traidos, _, err := k.OpenBao.Traer(ctx, app, names)
	if err != nil {
		return fmt.Errorf("the task's secrets from OpenBao: %w", err)
	}
	return openbao.Escribir(ctx, k.Kube, app, app, traidos)
}
