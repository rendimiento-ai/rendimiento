package environment

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func nodo(name, args string, extra ...string) corev1.Node {
	a := map[string]string{}
	if args != "" {
		a["k3s.io/node-args"] = args
	}
	for i := 0; i+1 < len(extra); i += 2 {
		a[extra[i]] = extra[i+1]
	}
	return corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: a}}
}

// k3s's server nodes say whether Secrets are encrypted at rest: by their
// flags or by the encryption configuration's hash; agents do not count,
// and a cluster that is not k3s is unknown (encargo 121).
func TestCifradoSecretos(t *testing.T) {
	agente := nodo("agente", `["agent","--server","https://k3s.example.lan:6443"]`)
	for _, c := range []struct {
		name  string
		nodes []corev1.Node
		want  string
		sin   int
	}{
		{"not k3s", []corev1.Node{nodo("eks", "")}, CifradoDesconocido, 0},
		{"agents only", []corev1.Node{agente}, CifradoDesconocido, 0},
		{"off", []corev1.Node{nodo("servidor", `["server","--disable","traefik"]`), agente}, CifradoApagado, 1},
		{"the flag", []corev1.Node{nodo("servidor", `["server","--secrets-encryption"]`), agente}, CifradoPrendido, 0},
		{"=true", []corev1.Node{nodo("servidor", `["server","--secrets-encryption=true"]`)}, CifradoPrendido, 0},
		{"from the config file", []corev1.Node{nodo("servidor", `["server","--secrets-encryption","true","--disable","traefik"]`)}, CifradoPrendido, 0},
		{"false", []corev1.Node{nodo("servidor", `["server","--secrets-encryption","false"]`)}, CifradoApagado, 1},
		{"another flag", []corev1.Node{nodo("servidor", `["server","--secrets-encryption-provider","aescbc"]`)}, CifradoApagado, 1},
		{"the hash", []corev1.Node{nodo("servidor", `["server"]`, "k3s.io/encryption-config-hash", "reencrypt_finished-abc")}, CifradoPrendido, 0},
		{"one of two servers", []corev1.Node{nodo("s1", `["server","--secrets-encryption"]`), nodo("s2", `["server"]`)}, CifradoApagado, 1},
	} {
		got, sin := CifradoSecretos(c.nodes)
		if got != c.want || len(sin) != c.sin {
			t.Errorf("%s: %s %v, want %s", c.name, got, sin, c.want)
		}
	}
	s := &snapshot{cifrado: CifradoApagado, sinCifrar: []string{"servidor"}}
	if ch := checkCifrado(s); ch.Status != Warning || ch.Fix == "" {
		t.Fatalf("off: %+v", ch)
	}
	s = &snapshot{cifrado: CifradoPrendido}
	if ch := checkCifrado(s); ch.Status != OK {
		t.Fatalf("on: %+v", ch)
	}
	s = &snapshot{cifrado: CifradoDesconocido}
	if ch := checkCifrado(s); ch.Status != Warning || !ch.Off {
		t.Fatalf("unknown: %+v", ch)
	}
}
