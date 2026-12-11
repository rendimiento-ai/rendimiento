package environment

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// sinRed resolves nothing: a name with a dot that is not of the cluster or
// the home network is external.
type sinRed struct{}

func (sinRed) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errors.New("no network in tests")
}

func secretoS3(name, endpoint string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "longhorn-system", Name: name},
		Data:       map[string][]byte{"AWS_ENDPOINTS": []byte(endpoint), "AWS_SECRET_ACCESS_KEY": []byte("example-not-a-key")},
	}
}

func destino(name, url, secret string) *unstructured.Unstructured {
	spec := map[string]any{"backupTargetURL": url}
	if secret != "" {
		spec["credentialSecret"] = secret
	}
	return lh("BackupTarget", name, nil, spec, map[string]any{"available": true})
}

func TestCheckDestinoRespaldos(t *testing.T) {
	casos := []struct {
		nombre string
		nada   bool
		objs   []client.Object
		status Status
		dice   []string
	}{
		{"garage en el clúster", false, []client.Object{
			destino("default", "s3://backups@us-east-1/", "garage"),
			secretoS3("garage", "http://garage.garage.svc.cluster.local:3900"),
		}, OK, []string{"default → garage.garage.svc.cluster.local"}},
		{"un NAS por IP privada", false, []client.Object{
			destino("nas", "nfs://192.168.1.20:/respaldos", ""),
		}, OK, []string{"nas → 192.168.1.20"}},
		{"S3 de AWS sin endpoint", false, []client.Object{
			destino("aws", "s3://backups@us-east-1/", ""),
		}, Warning, []string{"outside the house", "aws → s3.amazonaws.com"}},
		{"R2 con nada externo", true, []client.Object{
			destino("default", "s3://backups@auto/", "garage"),
			secretoS3("garage", "http://garage.garage.svc.cluster.local:3900"),
			destino("r2", "s3://backups@auto/", "r2"),
			secretoS3("r2", "https://example.r2.cloudflarestorage.com"),
		}, Error, []string{"NADA_EXTERNO=1", "r2 → example.r2.cloudflarestorage.com", "at home: default"}},
		{"sin destino", false, []client.Object{
			destino("default", "", ""),
		}, Warning, []string{"no backup target"}},
		{"secreto que no está", false, []client.Object{
			destino("default", "s3://backups@us-east-1/", "falta"),
		}, Warning, []string{"cannot tell", "falta"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			k := &Checker{
				Kube:   fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(c.objs...).Build(),
				Config: Config{NadaExterno: c.nada, Resolver: sinRed{}},
			}
			ch := k.checkDestinoRespaldos(context.Background())
			todo := ch.Summary + "\n" + strings.Join(ch.Details, "\n")
			if ch.Status != c.status {
				t.Fatalf("status %s, want %s: %s", ch.Status, c.status, todo)
			}
			for _, w := range c.dice {
				if !strings.Contains(todo, w) {
					t.Errorf("missing %q in:\n%s", w, todo)
				}
			}
			if strings.Contains(todo, "example-not-a-key") {
				t.Errorf("the check shows a credential:\n%s", todo)
			}
			if ch.Status != OK && ch.Fix == "" {
				t.Errorf("no fix for %s", ch.Status)
			}
		})
	}
}

func TestCheckDestinoRespaldosSinLonghorn(t *testing.T) {
	k := &Checker{Kube: fake.NewClientBuilder().WithScheme(newScheme()).Build()}
	if ch := k.checkDestinoRespaldos(context.Background()); ch.Status != Missing && ch.Status != OK && ch.Status != Warning {
		t.Errorf("status %s: %s", ch.Status, ch.Summary)
	}
}
