package destino

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/rendimiento-ai/rendimiento/internal/motor"
	"github.com/rendimiento-ai/rendimiento/internal/render"
)

// In a fake cluster, a CronJob made by hand in the app's namespace is the
// one thing outside git: rendimiento's objects are counted, the pods a
// Deployment owns and the namespace's own ConfigMap are left out, and a
// Secret is never read (it would not even be listed).
func TestCorreKubeFindsWhatGitDoesNotDescribe(t *testing.T) {
	ns := "corre-tienda"
	ours := map[string]string{render.LabelManagedBy: render.ManagedBy, render.LabelApp: "corre-tienda"}
	pod := corev1.PodSpec{Containers: []corev1.Container{{Name: "web", Image: "registry.example.com/tienda/web:7"}}}
	cron := corev1.PodSpec{Containers: []corev1.Container{{Name: "limpieza", Image: "busybox:1.36"}}}
	cs := fake.NewSimpleClientset(
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: ns, Labels: ours},
			Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: pod}}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-abc", Namespace: ns, Labels: ours,
			OwnerReferences: []metav1.OwnerReference{{Kind: "ReplicaSet", Name: "web-1"}}}, Spec: pod},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: ns, Labels: ours}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "kube-root-ca.crt", Namespace: ns}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "a-mano", Namespace: ns}},
		&batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "limpieza", Namespace: ns},
			Spec: batchv1.CronJobSpec{Schedule: "0 3 * * *", JobTemplate: batchv1.JobTemplateSpec{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: cron}}}}},
		// Another namespace is never looked at.
		&batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "otro", Namespace: "otra-app"}},
	)
	c, err := Kubernetes{Clientset: cs}.Corre(context.Background(), ns)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Ajenos) != 1 || c.Ajenos[0].Tipo != TipoCronJob || c.Ajenos[0].Nombre != "limpieza" || c.Ajenos[0].Detalle != "0 3 * * *" {
		t.Fatalf("outside git: %+v", c.Ajenos)
	}
	if c.Nuestros != 3 {
		t.Errorf("counted %d of rendimiento's, want 3 (deployment, pod, service)", c.Nuestros)
	}
	if strings.Join(c.Imagenes, ",") != "busybox:1.36,registry.example.com/tienda/web:7" {
		t.Errorf("images %v", c.Imagenes)
	}
	for _, a := range cs.Actions() {
		if a.GetResource().Resource == "secrets" {
			t.Fatalf("read a Secret: %v", a)
		}
		if a.GetNamespace() != ns {
			t.Fatalf("looked at another namespace: %v", a)
		}
		if a.GetVerb() != "list" {
			t.Fatalf("did more than read: %v", a)
		}
	}
	if !Adoptable(TipoCronJob) || Adoptable(TipoConfigMap) {
		t.Error("adoptable kinds")
	}
}

// sueltosFake is a container engine with three containers: one of an app
// that exists, one of an app that is gone, and one nobody made.
type sueltosFake struct{ calls []string }

func (f *sueltosFake) exec(_ context.Context, _ string, args []string, out io.Writer) error {
	f.calls = append(f.calls, strings.Join(args, " "))
	labels := map[string]map[string]string{
		"tienda-web-3": {etApp: "tienda", etServicio: "web"},
		"vieja-api-1":  {etApp: "vieja"},
		"redis-viejo":  {},
	}
	switch args[0] {
	case "ps":
		fmt.Fprintln(out, "tienda-web-3\nvieja-api-1\nredis-viejo")
	case "inspect":
		name := args[len(args)-1]
		l, ok := labels[name]
		if !ok {
			return errors.New("no such container")
		}
		if args[4] == "{{json .Config}}" {
			raw, _ := json.Marshal(map[string]any{"Image": "redis:6.2.6", "Env": []string{"PATH=/bin", "REDIS_PASSWORD=x"},
				"ExposedPorts": map[string]any{"6379/tcp": map[string]any{}}})
			fmt.Fprintln(out, string(raw))
			return nil
		}
		raw, _ := json.Marshal(map[string]any{"State": map[string]any{"Running": true, "Status": "running"},
			"Config": map[string]any{"Image": "redis:6.2.6", "Labels": l}})
		fmt.Fprintln(out, string(raw))
	}
	return nil
}

// On a computer, the containers of no project are the one nobody made and
// the one of an app that is gone; removing one of a project is refused,
// and removing one of none takes it and its anonymous volumes.
func TestSueltosLocal(t *testing.T) {
	f := &sueltosFake{}
	l := &Local{Motor: &motor.Motor{Bin: "nerdctl", Exec: f.exec}}
	existe := func(app string) bool { return app == "tienda" }
	s, nuestros, err := l.Sueltos(context.Background(), existe)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 2 || s[0].Nombre != "redis-viejo" || s[1].Nombre != "vieja-api-1" || s[1].De != "vieja" || nuestros != 1 {
		t.Fatalf("of no project: %+v (%d of rendimiento's)", s, nuestros)
	}
	if err := l.QuitarSuelto(context.Background(), "tienda-web-3", existe); !errors.Is(err, ErrDeProyecto) {
		t.Fatalf("removed a project's container: %v", err)
	}
	forma, err := l.FormaSuelto(context.Background(), "redis-viejo", existe)
	if err != nil {
		t.Fatal(err)
	}
	if forma.Imagen != "redis:6.2.6" || len(forma.Puertos) != 1 || forma.Puertos[0] != 6379 || strings.Join(forma.Variables, ",") != "REDIS_PASSWORD" {
		t.Fatalf("form %+v", forma)
	}
	if err := l.QuitarSuelto(context.Background(), "redis-viejo", existe); err != nil {
		t.Fatal(err)
	}
	if last := f.calls[len(f.calls)-1]; last != "rm -f -v redis-viejo" {
		t.Fatalf("removed with %q", last)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "rm") && !strings.HasSuffix(c, "redis-viejo") {
			t.Fatalf("removed another: %q", c)
		}
	}
}

// An environment's use is what its running pods ask for, as a share of
// what the nodes offer; a finished pod asks for nothing. A k3s node says
// it is k3s.
func TestUsoKube(t *testing.T) {
	ns := "uso-tienda"
	req := func(cpu, mem string) corev1.PodSpec {
		return corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(mem)}}}}}
	}
	cs := fake.NewSimpleClientset(
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "n1"}, Status: corev1.NodeStatus{
			NodeInfo:    corev1.NodeSystemInfo{KubeletVersion: "v1.33.1+k3s1"},
			Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4"), corev1.ResourceMemory: resource.MustParse("8Gi")}}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "a", Namespace: ns}, Spec: req("400m", "512Mi"), Status: corev1.PodStatus{Phase: corev1.PodRunning}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: ns}, Spec: req("2", "4Gi"), Status: corev1.PodStatus{Phase: corev1.PodSucceeded}},
	)
	k := Kubernetes{Clientset: cs}
	u, err := k.Uso(context.Background(), ns)
	if err != nil {
		t.Fatal(err)
	}
	if u.Pods != 1 || u.CPU != "400m" || u.Memoria != "512Mi" || u.PctCPU != 10 || u.PctMemoria != 6 {
		t.Fatalf("use %+v", u)
	}
	if !k.EsK3s(context.Background()) {
		t.Error("a k3s node not seen as k3s")
	}
}
