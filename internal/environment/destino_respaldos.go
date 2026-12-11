package environment

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/externos"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// checkDestinoRespaldos: where Longhorn sends the volume backups (encargo
// 123), at home or outside. With the mode «nothing external» a destination
// outside is an error: the backups are the whole data of the apps.
func (c *Checker) checkDestinoRespaldos(ctx context.Context) Check {
	ch := Check{ID: "backup-destination", Name: M("Where the backups go"), Category: CatCluster}
	targets, err := longhornList(ctx, c, "BackupTarget")
	if apimeta.IsNoMatchError(err) {
		ch.Status, ch.Off, ch.Summary = Missing, true, M("no Longhorn: volume backups are not checked")
		return ch
	}
	if err != nil {
		ch.Status, ch.Summary = Error, err.Error()
		return ch
	}
	resolver := c.Config.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	var dentro, fuera, dudas []string
	for i := range targets {
		t := &targets[i]
		raw, _, _ := unstructured.NestedString(t.Object, "spec", "backupTargetURL")
		if raw == "" {
			continue
		}
		host, err := c.hostDeRespaldo(ctx, t, raw)
		if err != nil {
			dudas = append(dudas, M("%s: cannot tell where it goes (%s)", t.GetName(), err.Error()))
			continue
		}
		donde := t.GetName() + " → " + host
		if externos.Clasificar(ctx, resolver, host) == externos.Externo {
			fuera = append(fuera, donde)
		} else {
			dentro = append(dentro, donde)
		}
	}
	ch.Details = append(ch.Details, dudas...)
	fix := M("point Longhorn's backup target to an S3 inside the house (Garage in the cluster, or a NAS on the home network), in Longhorn's settings")
	switch {
	case len(fuera) > 0:
		ch.Status, ch.Summary, ch.Fix = Warning, M("outside the house: %s", strings.Join(fuera, ", ")), fix
		if c.Config.NadaExterno {
			ch.Status = Error
			ch.Summary = M("NADA_EXTERNO=1, but the backups leave the house: %s", strings.Join(fuera, ", "))
		}
		if len(dentro) > 0 {
			ch.Details = append(ch.Details, M("at home: %s", strings.Join(dentro, ", ")))
		}
	case len(dudas) > 0:
		ch.Status, ch.Summary, ch.Fix = Warning, M("cannot tell whether the backups stay at home"), fix
	case len(dentro) == 0:
		ch.Status, ch.Summary, ch.Fix = Warning, M("no backup target: the volumes are not backed up anywhere"), fix
	default:
		ch.Status, ch.Summary = OK, M("at home: %s", strings.Join(dentro, ", "))
	}
	return ch
}

// hostDeRespaldo is the host a Longhorn backup target sends to. An S3 (or
// Azure) target names only its bucket: the endpoint is in its credential
// Secret, and without one it is the provider's public service. Only that
// key of the Secret is read, never the credentials.
func (c *Checker) hostDeRespaldo(ctx context.Context, t *unstructured.Unstructured, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s", M("not a URL"))
	}
	var clave, publico string
	switch u.Scheme {
	case "s3":
		clave, publico = "AWS_ENDPOINTS", "s3.amazonaws.com"
	case "azblob":
		clave, publico = "AZBLOB_ENDPOINT", "blob.core.windows.net"
	default: // nfs, cifs: the host is in the URL
		if u.Hostname() == "" {
			return "", fmt.Errorf("%s", M("no host in the URL"))
		}
		return u.Hostname(), nil
	}
	nombre, _, _ := unstructured.NestedString(t.Object, "spec", "credentialSecret")
	if nombre == "" {
		return publico, nil
	}
	var s corev1.Secret
	if err := c.Kube.Get(ctx, client.ObjectKey{Namespace: t.GetNamespace(), Name: nombre}, &s); err != nil {
		return "", fmt.Errorf("%s", M("its credential Secret %s cannot be read", nombre))
	}
	endpoint := strings.TrimSpace(string(s.Data[clave]))
	if endpoint == "" {
		return publico, nil
	}
	if e, err := url.Parse(endpoint); err == nil && e.Hostname() != "" {
		return e.Hostname(), nil
	}
	if h, _, err := net.SplitHostPort(endpoint); err == nil {
		return h, nil
	}
	return endpoint, nil
}
