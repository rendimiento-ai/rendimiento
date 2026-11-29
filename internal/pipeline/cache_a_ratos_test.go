package pipeline

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// A test with a cache goes to the node «a ratos» with the most room, its
// cache a folder of that node's disk; a node off, full, or whose drawer
// turned tests off is passed over, and with none it stays as it was.
func TestCacheARatos(t *testing.T) {
	nodo := func(name string, ready bool, cpu string) *corev1.Node {
		st := corev1.ConditionFalse
		if ready {
			st = corev1.ConditionTrue
		}
		return &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{TaintARatos: "true", "kubernetes.io/arch": archPrincipal}},
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: st}},
				Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse("8Gi")}},
		}
	}
	ocupa := func(name, node, cpu string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "otro"}, Spec: corev1.PodSpec{NodeName: node,
			Containers: []corev1.Container{{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu)}}}}}}
	}
	cs := fake.NewSimpleClientset(
		nodo("desktop-node", true, "4"), nodo("laptop-node", true, "4"), nodo("apagado", false, "16"), nodo("chico", true, "1"),
		ocupa("modelo", "desktop-node", "2500m"), // the desktop has 1.5 CPU left, the laptop 4
	)
	ajustes := map[string]AjustesARatos{}
	k := &KubeExecutor{Client: cs, Namespace: "builds", ARatos: func(n string) AjustesARatos { return ajustes[n] }}
	step := Step{App: "tienda", ID: "web:test", Kind: KindTest, Cache: true}
	pod := func() *corev1.Pod {
		return &corev1.Pod{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Image: "node:22", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2"), corev1.ResourceMemory: resource.MustParse("1Gi")}}}},
			Volumes:    []corev1.Volume{{Name: "cache", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: cacheName(step)}}}},
		}}
	}
	ctx := context.Background()
	p := pod()
	if n := k.cacheARatos(ctx, p, step, nil); n != "laptop-node" {
		t.Fatalf("the node with room: %q", n)
	}
	if hp := p.Spec.Volumes[0].HostPath; hp == nil || hp.Path != CacheARatosDir+"/cache-tienda-web" {
		t.Fatalf("its cache: %+v", p.Spec.Volumes[0])
	}
	if len(p.Spec.Tolerations) != 1 || p.Spec.Tolerations[0].Key != TaintARatos {
		t.Fatalf("tolerations: %+v", p.Spec.Tolerations)
	}
	e := p.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions[0]
	if e.Operator != corev1.NodeSelectorOpIn || e.Values[0] != "laptop-node" {
		t.Fatalf("pinned: %+v", e)
	}
	// Another run's test on that node has this cache's folder: in use.
	otro := p.DeepCopy()
	otro.Name, otro.Namespace, otro.Spec.NodeName = "run-9-web-test", "builds", "laptop-node"
	if _, err := cs.CoreV1().Pods("builds").Create(ctx, otro, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if !k.cacheInUse(ctx, "run-10-web-test", step) {
		t.Error("a cache folder in use was taken for free")
	}

	// The laptop's drawer says no tests, and the desktop is too full: none.
	ajustes["laptop-node"] = AjustesARatos{SinPruebas: true}
	if p := pod(); k.cacheARatos(ctx, p, step, nil) != "" || p.Spec.Volumes[0].PersistentVolumeClaim == nil || len(p.Spec.Tolerations) != 0 {
		t.Fatalf("with no node for it, it stays as it was: %+v", p.Spec)
	}
	// A step without a cache is not this function's.
	if k.cacheARatos(ctx, pod(), Step{Kind: KindTest}, nil) != "" {
		t.Error("a step without a cache")
	}
}
