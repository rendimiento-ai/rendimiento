package externos

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

// Conocidos are destinations tried on every test, configured or not: what
// a build or an agent would reach on its own if the network let it.
var Conocidos = []string{
	"rendimiento.ai", "api.github.com", "github.com", "api.anthropic.com", "fonts.googleapis.com",
	"registry-1.docker.io", "registry.npmjs.org", "proxy.golang.org", "api.resend.com", "api.cloudflare.com",
	"api.osv.dev", // the advisories: with the mirror of OSV at home, nothing goes there (encargo 169)
}

// Resultado is what the test pod saw for one destination.
type Resultado struct {
	Host      string `json:"host"`
	Respondio bool   `json:"respondio"`
	// Detail is what the pod's wget said, its first line (a person reads
	// why it did not answer: a timeout, a refused connection, no address).
	Detail string `json:"detail,omitempty"`
	// Configurado: one of the dependencies goes there; otherwise it is one
	// of the known destinations.
	Configurado bool `json:"configurado"`
}

// Prueba is one test: when, from which node, and each destination.
type Prueba struct {
	At         time.Time   `json:"at"`
	Nodo       string      `json:"nodo,omitempty"`
	Resultados []Resultado `json:"resultados"`
}

// Probador runs the test: a short pod in the builds' namespace, with no
// identity (no service account token), not root, no capabilities, like
// the sandbox, so the namespace's network policy is what it meets. It
// tries each destination over HTTPS and writes what it saw in its
// termination message, which the platform reads (no access to logs).
type Probador struct {
	Kube      client.Client
	Namespace string
	// Imagen has a shell and busybox's wget (the git image the steps
	// clone with: alpine/git).
	Imagen string
	// Excluir are the nodes builds never run on (BUILD_EXCLUDE_NODES):
	// the test runs where a build would.
	Excluir []string
	// Esperar is how long the pod may take (90 seconds when 0).
	Esperar time.Duration
}

// Destinos are the hosts to try: each dependency's, then the known ones,
// without repeats; local ones too (the network policy should stop them).
func Destinos(deps []Dependencia) []Resultado {
	var out []Resultado
	visto := map[string]bool{}
	for _, d := range deps {
		if d.Host == "" || d.Estado == SinConfigurar || d.Estado == Apagado || visto[d.Host] {
			continue
		}
		visto[d.Host] = true
		out = append(out, Resultado{Host: d.Host, Configurado: true})
	}
	for _, h := range Conocidos {
		if !visto[h] {
			visto[h] = true
			out = append(out, Resultado{Host: h})
		}
	}
	return out
}

// hostValido keeps the script safe: only names and addresses go in it.
var hostValido = regexp.MustCompile(`^[a-zA-Z0-9.-]{1,253}$|^[0-9a-fA-F:]{2,39}$`)

// script tries each host over HTTPS and writes one line per host to the
// termination message: the host, wget's exit code and its first line.
func script(hosts []string) string {
	var b strings.Builder
	b.WriteString("out=/dev/termination-log; : > $out\n")
	for _, h := range hosts {
		u := h
		if strings.Contains(h, ":") {
			u = "[" + h + "]"
		}
		fmt.Fprintf(&b, "r=$(timeout 10 wget -q -T 6 -O /dev/null 'https://%s/' 2>&1); c=$?; echo \"%s $c $(echo \"$r\" | head -n 1 | cut -c1-60)\" >> $out\n", u, h)
	}
	return b.String()
}

// Probar runs the pod and says what answered. Hosts that are not plain
// names or addresses are left out.
func (p *Probador) Probar(ctx context.Context, destinos []Resultado) (*Prueba, error) {
	destinos = slices.DeleteFunc(slices.Clone(destinos), func(r Resultado) bool { return !hostValido.MatchString(r.Host) })
	if len(destinos) == 0 {
		return nil, fmt.Errorf("nothing to test")
	}
	hosts := make([]string, len(destinos))
	for i, d := range destinos {
		hosts[i] = d.Host
	}
	esperar := p.Esperar
	if esperar == 0 {
		esperar = 90 * time.Second
	}
	pod := p.pod(script(hosts), esperar)
	if err := p.Kube.Create(ctx, pod); err != nil {
		return nil, fmt.Errorf("cannot start the test pod: %w", err)
	}
	defer func() { _ = p.Kube.Delete(context.WithoutCancel(ctx), pod, client.GracePeriodSeconds(0)) }()

	limite := time.Now().Add(esperar + 30*time.Second)
	for {
		var got corev1.Pod
		if err := p.Kube.Get(ctx, client.ObjectKeyFromObject(pod), &got); err == nil {
			for _, cs := range got.Status.ContainerStatuses {
				if t := cs.State.Terminated; t != nil {
					return &Prueba{At: time.Now(), Nodo: got.Spec.NodeName, Resultados: leer(t.Message, destinos)}, nil
				}
			}
			if got.Status.Phase == corev1.PodFailed {
				return nil, fmt.Errorf("the test pod failed: %s", got.Status.Message)
			}
		}
		if time.Now().After(limite) {
			return nil, fmt.Errorf("the test pod did not finish in %s", esperar+30*time.Second)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// leer turns the pod's lines into results, in the order asked. A host
// answered when wget ended well, or when a server spoke (an HTTP error,
// a TLS one): it got there.
func leer(msg string, destinos []Resultado) []Resultado {
	vio := map[string][2]string{}
	for _, l := range strings.Split(msg, "\n") {
		f := strings.SplitN(strings.TrimSpace(l), " ", 3)
		if len(f) < 2 {
			continue
		}
		detalle := ""
		if len(f) == 3 {
			detalle = f[2]
		}
		vio[f[0]] = [2]string{f[1], detalle}
	}
	out := slices.Clone(destinos)
	for i := range out {
		v, ok := vio[out[i].Host]
		if !ok {
			out[i].Detail = M("the test did not get to it")
			continue
		}
		out[i].Respondio = respondio(v[0], v[1])
		out[i].Detail = v[1]
	}
	return out
}

func respondio(codigo, detalle string) bool {
	if codigo == "0" {
		return true
	}
	d := strings.ToLower(detalle)
	return strings.Contains(d, "server returned error") || strings.Contains(d, "http/") || strings.Contains(d, "ssl") || strings.Contains(d, "tls")
}

func (p *Probador) pod(sh string, esperar time.Duration) *corev1.Pod {
	no, si, nadie := false, true, int64(65534)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "externos-", Namespace: p.Namespace, Labels: map[string]string{"rendimiento.ai/prueba": "externos"}},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			AutomountServiceAccountToken: &no,
			ActiveDeadlineSeconds:        ptr(int64(esperar.Seconds())),
			SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: &si, RunAsUser: &nadie, RunAsGroup: &nadie,
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
			Containers: []corev1.Container{{
				Name: "externos", Image: p.Imagen, Command: []string{"sh", "-c", sh},
				TerminationMessagePolicy: corev1.TerminationMessageReadFile,
				SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: &no, ReadOnlyRootFilesystem: &si,
					Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
				Resources: corev1.ResourceRequirements{
					Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")},
					Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")},
				},
			}},
		},
	}
	if len(p.Excluir) > 0 {
		excluir := slices.Clone(p.Excluir)
		sort.Strings(excluir)
		pod.Spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{
				MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "kubernetes.io/hostname", Operator: corev1.NodeSelectorOpNotIn, Values: excluir}},
			}}},
		}}
	}
	return pod
}

func ptr[T any](v T) *T { return &v }
