package destino

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	motorhelm "helm.sh/helm/v3/pkg/engine"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/yaml"
)

// reglas are the rules of the platform's ClusterRole in some manifests.
func reglas(t *testing.T, manifiestos string) []rbacv1.PolicyRule {
	t.Helper()
	for _, doc := range strings.Split(manifiestos, "\n---") {
		var r rbacv1.ClusterRole
		if err := yaml.Unmarshal([]byte(doc), &r); err == nil && r.Kind == "ClusterRole" && r.Name == "rendimiento" {
			return r.Rules
		}
	}
	t.Fatal("there is no ClusterRole named rendimiento")
	return nil
}

func reglasDeploy(t *testing.T) []rbacv1.PolicyRule {
	t.Helper()
	b, err := os.ReadFile("../../deploy/rbac.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return reglas(t, string(b))
}

// reglasChart renders the chart's rbac.yaml with its own values.
func reglasChart(t *testing.T) []rbacv1.PolicyRule {
	t.Helper()
	ch, err := loader.Load("../../chart/rendimiento")
	if err != nil {
		t.Fatal(err)
	}
	ch.Templates = slices.DeleteFunc(ch.Templates, func(f *chart.File) bool {
		return f.Name != "templates/rbac.yaml" && f.Name != "templates/_helpers.tpl"
	})
	vals, err := chartutil.ToRenderValues(ch, nil, chartutil.ReleaseOptions{Name: "rendimiento", Namespace: "rendimiento-system"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := motorhelm.Render(ch, vals)
	if err != nil {
		t.Fatal(err)
	}
	return reglas(t, out["rendimiento/templates/rbac.yaml"])
}

func permite(rs []rbacv1.PolicyRule, grupo, recurso, verbo string) bool {
	tiene := func(ss []string, s string) bool { return slices.Contains(ss, s) || slices.Contains(ss, "*") }
	for _, r := range rs {
		if len(r.ResourceNames) == 0 && tiene(r.APIGroups, grupo) && tiene(r.Resources, recurso) && tiene(r.Verbs, verbo) {
			return true
		}
	}
	return false
}

// Everything «Lo que corre ahí» asks of the cluster is allowed by the
// platform's role, in deploy/ and in the chart: a kind added to the section
// without its permission fails here, not on somebody's cluster (Ruta 369).
func TestCorrePermisos(t *testing.T) {
	ctx, ns := context.Background(), "corre-permisos"
	cs := fake.NewSimpleClientset()
	k := Kubernetes{Clientset: cs}
	if _, err := k.Corre(ctx, ns); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Uso(ctx, ns); err != nil {
		t.Fatal(err)
	}
	k.EsK3s(ctx)
	_, _ = k.CronJobDe(ctx, ns, "x")
	_, _ = k.DeploymentDe(ctx, ns, "x")
	if len(cs.Actions()) < 10 {
		t.Fatalf("only %d requests seen", len(cs.Actions()))
	}
	for archivo, rs := range map[string][]rbacv1.PolicyRule{
		"deploy/rbac.yaml":                      reglasDeploy(t),
		"chart/rendimiento/templates/rbac.yaml": reglasChart(t),
	} {
		for _, a := range cs.Actions() {
			g := a.GetResource()
			if !permite(rs, g.Group, g.Resource, a.GetVerb()) {
				t.Errorf("%s does not let the platform %s %s.%s, which the section asks for", archivo, a.GetVerb(), g.Resource, g.Group)
			}
		}
		// The section needs no more than the list.
		if permite(rs, "", "configmaps", "watch") || permite(rs, "", "configmaps", "deletecollection") {
			t.Errorf("%s gives more on ConfigMaps than the platform uses", archivo)
		}
	}
}

// A kind the cluster refuses is named, and one that failed says why; the
// rest is still read, and what a ConfigMap holds never comes out.
func TestCorreSinPermiso(t *testing.T) {
	ns := "corre-vedado"
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "a-mano", Namespace: ns, Annotations: map[string]string{"nota": "contenido-privado"}},
		Data: map[string]string{"clave": "contenido-privado"}, BinaryData: map[string][]byte{"b": []byte("contenido-privado")}}
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "suelto", Namespace: ns}}
	c, err := Kubernetes{Clientset: fake.NewSimpleClientset(cm, svc)}.Corre(context.Background(), ns)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(c)
	if len(c.Ajenos) != 2 || c.Ajenos[0].Nombre != "a-mano" || c.SinLeer != nil || strings.Contains(string(raw), "privado") || strings.Contains(string(raw), "clave") {
		t.Fatalf("with permission: %s", raw)
	}

	cs := fake.NewSimpleClientset(cm, svc)
	cs.PrependReactor("list", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "", nil)
	})
	cs.PrependReactor("list", "jobs", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewServiceUnavailable("busy")
	})
	if c, err = (Kubernetes{Clientset: cs}).Corre(context.Background(), ns); err != nil {
		t.Fatal(err)
	}
	if len(c.Ajenos) != 1 || c.Ajenos[0].Nombre != "suelto" {
		t.Errorf("the rest: %+v", c.Ajenos)
	}
	want := []SinLeer{{Tipo: TipoJob, Error: "busy"}, {Tipo: TipoConfigMap, Permiso: true}}
	if !slices.Equal(c.SinLeer, want) {
		t.Errorf("not read: %+v, want %+v", c.SinLeer, want)
	}
}
