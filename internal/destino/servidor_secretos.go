package destino

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/render"
)

// SecretosDeServidor reads, for the environments on servers of one's own,
// one of the app's secrets (pendiente 348). In the cluster an environment
// reads its variant, X-<ambiente>, from OpenBao: the controller writes it
// in the app's namespace when it reconciles the environment's App object.
// An environment on a server has no App object, so nothing would write it,
// and it would read a Secret that OpenBao never filled, or one it filled
// long ago. So it reads OpenBao itself, at the same path the controller
// does (the app's folder, the variant's name), and the app's namespace
// only where OpenBao has none, as the controller leaves a Secret set from
// the app's settings. A Secret the platform wrote from OpenBao that OpenBao
// no longer has is not read: the controller would remove it. The
// database's and cache's credentials are the platform's own, never
// OpenBao's. With OpenBao off (bao nil) it is the app's namespace, as
// before.
func SecretosDeServidor(bao *openbao.Fuente, k Kubernetes) func(ctx context.Context, app, nombre string) (map[string]string, error) {
	return func(ctx context.Context, app, nombre string) (map[string]string, error) {
		if bao == nil || nombre == render.PostgresSecret || nombre == render.RedisSecret {
			return k.ValoresSecreto(ctx, app, nombre)
		}
		sec, ok, err := bao.Leer(ctx, app, nombre)
		if err != nil {
			return nil, fmt.Errorf("the secret %s from OpenBao: %w", nombre, err)
		}
		if ok {
			out := make(map[string]string, len(sec.Data))
			for key, v := range sec.Data {
				out[key] = string(v)
			}
			return out, nil
		}
		var s corev1.Secret
		err = k.Kube.Get(ctx, client.ObjectKey{Namespace: app, Name: nombre}, &s)
		switch {
		case apierrors.IsNotFound(err):
			return map[string]string{}, nil
		case err != nil:
			return nil, err
		case s.Labels[openbao.LabelOpenBao] != "":
			return map[string]string{}, nil
		}
		return k.ValoresSecreto(ctx, app, nombre)
	}
}
