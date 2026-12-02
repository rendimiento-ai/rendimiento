package pipeline

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func contenedor(cpu, mem string, sidecar bool) corev1.Container {
	c := corev1.Container{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
		corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(mem)}}}
	if sidecar {
		always := corev1.ContainerRestartPolicyAlways
		c.RestartPolicy = &always
	}
	return c
}

// What a pod asks for, as the scheduler counts it with sidecars (KEP-753):
// each case worked out by hand from Kubernetes' formula.
func TestPide(t *testing.T) {
	c := func(cpu, mem string) corev1.Container { return contenedor(cpu, mem, false) }
	s := func(cpu, mem string) corev1.Container { return contenedor(cpu, mem, true) }
	cases := []struct {
		name     string
		init     []corev1.Container
		main     []corev1.Container
		overhead corev1.ResourceList
		cpu      int64
		mem      int64
	}{
		{"containers only", nil, []corev1.Container{c("500m", "256Mi"), c("250m", "128Mi")}, nil, 750, 384 << 20},
		{"an init larger than the containers", []corev1.Container{c("2", "1Gi")}, []corev1.Container{c("500m", "256Mi")}, nil, 2000, 1 << 30},
		{"an init smaller", []corev1.Container{c("100m", "64Mi")}, []corev1.Container{c("500m", "256Mi")}, nil, 500, 256 << 20},
		// The sidecar starts before the init and keeps running: the init's
		// moment needs both, and the containers' moment needs the sidecar too.
		{"a sidecar before an init", []corev1.Container{s("300m", "128Mi"), c("1", "512Mi")}, []corev1.Container{c("500m", "256Mi")}, nil, 1300, 640 << 20},
		// The init ends before the sidecar starts: they never run together.
		{"a sidecar after an init", []corev1.Container{c("1", "512Mi"), s("300m", "128Mi")}, []corev1.Container{c("500m", "256Mi")}, nil, 1000, 512 << 20},
		{"two sidecars", []corev1.Container{s("100m", "64Mi"), s("200m", "64Mi")}, []corev1.Container{c("500m", "256Mi")}, nil, 800, 384 << 20},
		{"with overhead", nil, []corev1.Container{c("500m", "256Mi")}, corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("32Mi")}, 600, 288 << 20},
		{"nothing asked", nil, []corev1.Container{{}}, nil, 0, 0},
	}
	for _, tc := range cases {
		p := &corev1.Pod{Spec: corev1.PodSpec{InitContainers: tc.init, Containers: tc.main, Overhead: tc.overhead}}
		if cpu, mem := Pide(p); cpu != tc.cpu || mem != tc.mem {
			t.Errorf("%s: %dm %d bytes, want %dm %d", tc.name, cpu, mem, tc.cpu, tc.mem)
		}
	}
}

// The node a pod is on, or the one the taquilla pinned it to before the
// scheduler binds it.
func TestNodoFijado(t *testing.T) {
	p := &corev1.Pod{}
	if n := NodoFijado(p); n != "" {
		t.Fatalf("unpinned: %q", n)
	}
	fijarNodo(p, "nodo-a")
	if n := NodoFijado(p); n != "nodo-a" {
		t.Fatalf("pinned: %q", n)
	}
	p.Spec.NodeName = "nodo-b"
	if n := NodoFijado(p); n != "nodo-b" {
		t.Fatalf("bound: %q", n)
	}
	// A node selector term that allows several nodes pins nothing.
	q := &corev1.Pod{Spec: corev1.PodSpec{Affinity: &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{
			MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "kubernetes.io/hostname", Operator: corev1.NodeSelectorOpIn, Values: []string{"a", "b"}}},
		}}}}}}}
	if n := NodoFijado(q); n != "" {
		t.Fatalf("several nodes: %q", n)
	}
}
