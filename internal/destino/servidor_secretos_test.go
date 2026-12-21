package destino

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/openbao/openbaotest"
	"github.com/rendimiento-ai/rendimiento/internal/render"
)

// An environment on a server reads its variant of each secret from
// OpenBao, where the controller would read it for one in the cluster; the
// app's namespace only where OpenBao has none, and never a Secret written
// from OpenBao that OpenBao no longer has (pendiente 348).
func TestSecretosDeServidor(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "shop", Labels: map[string]string{render.LabelApp: "shop"}}}
	sec := func(name string, labels map[string]string, k, v string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop", Labels: labels}, Data: map[string][]byte{k: []byte(v)}}
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(ns,
		// Written from OpenBao when pruebas ran in the cluster: now stale.
		sec("pagos-pruebas", map[string]string{openbao.LabelOpenBao: "true"}, "K", "viejo"),
		// Set from the app's settings: OpenBao never had it.
		sec("correo-pruebas", nil, "K", "de-la-pagina"),
		sec(render.PostgresSecret, nil, "password", "del-cluster"),
	).Build()
	k := Kubernetes{Kube: kube}
	ctx := context.Background()

	// Off: the app's namespace, as before.
	off := SecretosDeServidor(nil, k)
	if v, err := off(ctx, "shop", "pagos-pruebas"); err != nil || v["K"] != "viejo" {
		t.Fatalf("without OpenBao = %v, %v", v, err)
	}

	bao := openbaotest.New(t)
	jwt := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(jwt, []byte(bao.JWT+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openbao.Nueva(openbao.ConfigFromEnv(func(key string) string {
		return map[string]string{"OPENBAO_ADDR": bao.URL + "/", "OPENBAO_JWT_FILE": jwt}[key]
	}))
	if err != nil || f == nil {
		t.Fatalf("Nueva: %v, %v", f, err)
	}
	leer := SecretosDeServidor(f, k)

	if v, err := leer(ctx, "shop", "pagos-pruebas"); err != nil || len(v) != 0 {
		t.Fatalf("a stale Secret from OpenBao was read: %v, %v", v, err)
	}
	bao.Put("rendimiento/shop/pagos-pruebas", map[string]string{"K": "nuevo"})
	if v, err := leer(ctx, "shop", "pagos-pruebas"); err != nil || v["K"] != "nuevo" {
		t.Fatalf("from OpenBao = %v, %v", v, err)
	}
	if v, err := leer(ctx, "shop", "correo-pruebas"); err != nil || v["K"] != "de-la-pagina" {
		t.Fatalf("a Secret from the settings = %v, %v", v, err)
	}
	if v, err := leer(ctx, "shop", "nadie"); err != nil || len(v) != 0 {
		t.Fatalf("a secret nobody set = %v, %v", v, err)
	}
	reads := bao.Reads
	if v, err := leer(ctx, "shop", render.PostgresSecret); err != nil || v["password"] != "del-cluster" || bao.Reads != reads {
		t.Fatalf("the database's credentials = %v, %v (OpenBao read %d times)", v, err, bao.Reads-reads)
	}
	bao.Sealed = true
	if _, err := leer(ctx, "shop", "pagos-pruebas"); err == nil {
		t.Fatal("a sealed OpenBao read as no secret")
	}
}
