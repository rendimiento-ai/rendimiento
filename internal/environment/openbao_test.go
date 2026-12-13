package environment

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// The OpenBao check is only there when OpenBao is set up (encargo 175),
// says whether it answers, and counts the Secrets that come from it.
func TestCheckOpenBao(t *testing.T) {
	c := &Checker{}
	sin := len(c.checks(&snapshot{}))

	bao := func(k, ns string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: k, Namespace: ns, Labels: map[string]string{"rendimiento.ai/openbao": "true"}}}
	}
	kube := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(bao("pagos", "shop"), bao("correo", "shop"), bao("pagos", "blog"),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "otro", Namespace: "shop"}}).Build()
	var fail error
	c = &Checker{Kube: kube, Config: Config{OpenBao: func(context.Context) (string, string, error) {
		return "2.3.1", "https://openbao.example.lan:8200", fail
	}}}
	if got := len(c.checks(&snapshot{})); got != sin+1 {
		t.Fatalf("%d checks with OpenBao, %d without", got, sin)
	}

	ch := c.checkOpenBao(context.Background())
	if ch.Status != OK || ch.Version != "2.3.1" || !strings.Contains(ch.Summary, "openbao.example.lan") {
		t.Fatalf("check = %+v", ch)
	}
	if d := strings.Join(ch.Details, ";"); !strings.Contains(d, "3 Secrets in 2 apps") {
		t.Fatalf("details = %s", d)
	}

	fail = errors.New("OpenBao is sealed")
	ch = c.checkOpenBao(context.Background())
	if ch.Status != Error || !strings.Contains(ch.Summary, "sealed") || ch.Fix == "" {
		t.Fatalf("sealed: %+v", ch)
	}
}
