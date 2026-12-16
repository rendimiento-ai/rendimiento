package openbao_test

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/rendimiento-ai/rendimiento/internal/openbao"
)

func TestEscribir(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	// "settings" was set from the app's settings; "viejo" was set from
	// OpenBao earlier; "suelto" from the settings, and OpenBao never had it.
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "settings", Namespace: "shop"}, Data: map[string][]byte{"K": []byte("de-la-pagina")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "viejo", Namespace: "shop", Labels: map[string]string{openbao.LabelOpenBao: "true"}}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "suelto", Namespace: "shop"}},
	).Build()
	ctx := context.Background()
	traidos := []openbao.Traido{
		{Name: "pagos", Ruta: "secret/rendimiento/shop/pagos", Secreto: &openbao.Secreto{Data: map[string][]byte{"K": []byte("nuevo")}, Version: 1}},
		{Name: "settings", Ruta: "secret/rendimiento/shop/settings", Secreto: &openbao.Secreto{Data: map[string][]byte{"K": []byte("de-openbao")}, Version: 3}},
		{Name: "viejo", Ruta: "secret/rendimiento/shop/viejo"},
		{Name: "suelto", Ruta: "secret/rendimiento/shop/suelto"},
	}
	if err := openbao.Escribir(ctx, kube, "shop", "shop", traidos); err != nil {
		t.Fatal(err)
	}
	get := func(name string) (*corev1.Secret, bool) {
		var s corev1.Secret
		err := kube.Get(ctx, client.ObjectKey{Namespace: "shop", Name: name}, &s)
		return &s, err == nil
	}
	pagos, ok := get("pagos")
	if !ok || string(pagos.Data["K"]) != "nuevo" || pagos.Labels[openbao.LabelOpenBao] != "true" ||
		pagos.Annotations[openbao.AnnotationRuta] != "secret/rendimiento/shop/pagos" {
		t.Fatalf("pagos = %+v", pagos)
	}
	if s, _ := get("settings"); string(s.Data["K"]) != "de-openbao" || s.Labels[openbao.LabelOpenBao] != "true" {
		t.Fatalf("OpenBao did not take over settings: %+v", s)
	}
	if _, ok := get("viejo"); ok {
		t.Fatal("a Secret from OpenBao that OpenBao no longer has is still there")
	}
	if _, ok := get("suelto"); !ok {
		t.Fatal("a Secret OpenBao never wrote was removed")
	}

	// Again, with nothing new: nothing changes.
	before, _ := get("pagos")
	if err := openbao.Escribir(ctx, kube, "shop", "shop", traidos); err != nil {
		t.Fatal(err)
	}
	if after, _ := get("pagos"); after.ResourceVersion != before.ResourceVersion {
		t.Fatal("Escribir rewrote a Secret that had not changed")
	}
}
