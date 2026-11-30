package pipeline

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// A node selector term reads like the scheduler reads it: Gt and Lt are
// whole numbers, MatchFields is the node's name, an empty term is no match.
func TestCumple(t *testing.T) {
	nodo := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "pi-1", Labels: map[string]string{
		"gpu-count": "2", "zona": "sala", "version": "v3",
	}}}
	expr := func(k string, op corev1.NodeSelectorOperator, v ...string) corev1.NodeSelectorRequirement {
		return corev1.NodeSelectorRequirement{Key: k, Operator: op, Values: v}
	}
	casos := []struct {
		nombre string
		term   corev1.NodeSelectorTerm
		quiere bool
	}{
		{"vacío no casa", corev1.NodeSelectorTerm{}, false},
		{"Gt que casa", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("gpu-count", corev1.NodeSelectorOpGt, "1")}}, true},
		{"Gt que no casa", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("gpu-count", corev1.NodeSelectorOpGt, "2")}}, false},
		{"Lt que casa", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("gpu-count", corev1.NodeSelectorOpLt, "3")}}, true},
		{"Lt que no casa", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("gpu-count", corev1.NodeSelectorOpLt, "2")}}, false},
		{"Gt sin la etiqueta", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("ram", corev1.NodeSelectorOpGt, "0")}}, false},
		{"Gt con etiqueta no entera", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("version", corev1.NodeSelectorOpGt, "1")}}, false},
		{"Gt con valor no entero", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("gpu-count", corev1.NodeSelectorOpGt, "uno")}}, false},
		{"Gt con dos valores", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("gpu-count", corev1.NodeSelectorOpGt, "0", "1")}}, false},
		{"Gt que casa y un In que no", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{
			expr("gpu-count", corev1.NodeSelectorOpGt, "0"), expr("kubernetes.io/hostname", corev1.NodeSelectorOpIn, "otro"),
		}}, false},
		{"In y NotIn", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{
			expr("zona", corev1.NodeSelectorOpIn, "sala", "cocina"), expr("zona", corev1.NodeSelectorOpNotIn, "patio"),
		}}, true},
		{"Exists y DoesNotExist", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{
			expr("zona", corev1.NodeSelectorOpExists), expr("ram", corev1.NodeSelectorOpDoesNotExist),
		}}, true},
		{"operador desconocido", corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{expr("zona", "Parecido", "sala")}}, false},
		{"MatchFields con su nombre", corev1.NodeSelectorTerm{MatchFields: []corev1.NodeSelectorRequirement{expr("metadata.name", corev1.NodeSelectorOpIn, "pi-1")}}, true},
		{"MatchFields con otro nombre", corev1.NodeSelectorTerm{MatchFields: []corev1.NodeSelectorRequirement{expr("metadata.name", corev1.NodeSelectorOpIn, "pi-2")}}, false},
		{"MatchFields NotIn", corev1.NodeSelectorTerm{MatchFields: []corev1.NodeSelectorRequirement{expr("metadata.name", corev1.NodeSelectorOpNotIn, "pi-2")}}, true},
		{"MatchFields de otro campo", corev1.NodeSelectorTerm{MatchFields: []corev1.NodeSelectorRequirement{expr("metadata.uid", corev1.NodeSelectorOpIn, "pi-1")}}, false},
		{"MatchFields y expresiones juntas", corev1.NodeSelectorTerm{
			MatchExpressions: []corev1.NodeSelectorRequirement{expr("zona", corev1.NodeSelectorOpIn, "sala")},
			MatchFields:      []corev1.NodeSelectorRequirement{expr("metadata.name", corev1.NodeSelectorOpIn, "pi-2")},
		}, false},
	}
	for _, c := range casos {
		if got := cumple(c.term, nodo.Name, etiquetas(nodo)); got != c.quiere {
			t.Errorf("%s: cumple = %v, quería %v", c.nombre, got, c.quiere)
		}
	}
}

// The required affinity is any of its terms; an empty one does not let
// every node in, and a preferred term with nothing in it weighs nothing.
func TestAfinPorTerminos(t *testing.T) {
	nodo := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "pi-1", Labels: map[string]string{"gpu-count": "0"}}}
	pod := &corev1.Pod{Spec: corev1.PodSpec{Affinity: &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{
			{},
			{MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "gpu-count", Operator: corev1.NodeSelectorOpGt, Values: []string{"0"}}}},
		}},
		PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{
			{Weight: 5, Preference: corev1.NodeSelectorTerm{}},
			{Weight: 7, Preference: corev1.NodeSelectorTerm{MatchFields: []corev1.NodeSelectorRequirement{{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{"pi-1"}}}}},
		},
	}}}}
	if afin(pod, nodo) {
		t.Error("a node without a GPU fits a pod that asks for one")
	}
	if w := prefiere(pod, nodo); w != 7 {
		t.Errorf("prefiere = %d, quería 7", w)
	}
}
