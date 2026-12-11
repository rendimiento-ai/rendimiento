package environment

import (
	"encoding/json"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// Whether the cluster keeps Secrets encrypted at rest (encargo 121): k3s
// stores them in its datastore as they are unless its servers run with
// --secrets-encryption. A pod cannot read the server's configuration, but
// k3s writes it on each server node: its flags (k3s.io/node-args, from the
// command line and the config file alike) and, once encryption is on, the
// hash of its encryption configuration (k3s.io/encryption-config-hash).
const (
	CifradoPrendido    = "prendido"
	CifradoApagado     = "apagado"
	CifradoDesconocido = "desconocido" // not k3s, or no server node visible
)

// CifradoSecretos is whether the cluster's server nodes encrypt Secrets at
// rest, and the servers that do not.
func CifradoSecretos(nodes []corev1.Node) (estado string, sin []string) {
	servidores := 0
	for _, n := range nodes {
		args, k3s := n.Annotations["k3s.io/node-args"]
		if !k3s {
			continue
		}
		var a []string
		if json.Unmarshal([]byte(args), &a) != nil || len(a) == 0 || a[0] != "server" {
			continue
		}
		servidores++
		if _, ok := n.Annotations["k3s.io/encryption-config-hash"]; ok || conCifrado(a) {
			continue
		}
		sin = append(sin, n.Name)
	}
	switch {
	case servidores == 0:
		return CifradoDesconocido, nil
	case len(sin) > 0:
		return CifradoApagado, sin
	}
	return CifradoPrendido, nil
}

// conCifrado reports whether k3s's flags turn secrets encryption on: the
// flag alone, =true, or followed by true (as the config file writes it).
func conCifrado(args []string) bool {
	for i, a := range args {
		v, ok := strings.CutPrefix(a, "--secrets-encryption")
		if !ok {
			continue
		}
		switch {
		case v == "=true" || v == "=1":
			return true
		case v != "":
			continue // --secrets-encryption-provider and the like
		case i+1 < len(args) && (args[i+1] == "false" || args[i+1] == "0"):
			return false
		default:
			return true
		}
	}
	return false
}
