package pipeline

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"

	corev1 "k8s.io/api/core/v1"
)

// ---- steps the cluster stumbled under (Ruta 364) ----
//
// Some steps fail for where they ran and not for what they tested: their
// cache's volume was cut off mid-step (its storage took too long to answer
// under load, and every read of /cache failed), or their node could not
// reach the repository. A person retried them, and they passed: the same
// commit red and then green. The log says which it was, so the executor
// runs such a step again by itself, once, on another node when there is
// one and with another cache, and notes it as a problem: the cluster is
// what needs a look, and a step that passed the second time would hide it.

// tropiezo is what made a step fail outside its own command ("" when it is
// not known: the step's failure is its own).
type tropiezo string

const (
	tropiezoCache tropiezo = "cache" // its cache's disk stopped answering
	tropiezoRed   tropiezo = "red"   // its node could not reach the repository
)

// The problems they leave (Problems page): said here once, since their
// Spanish and what to do are found by the exact words.
const (
	avisoCache = "a step's cache stopped answering; the step ran again"
	avisoRed   = "a node could not reach the repository; the step ran again on another"
)

// redCaida are git's words for a network that does not answer, as an
// extended regular expression that Go and grep -E both read: the clone
// tries again on them (cloneScript), and so does the step.
const redCaida = `could not resolve (host|proxy)|temporary failure in name resolution|(connection|operation) timed out|connection (refused|reset)|network is unreachable|no route to host|failed to connect|could not connect|gnutls_handshake|ssl_error_syscall|early eof|unexpected disconnect|returned error: 5[0-9][0-9]`

var redCaidaRe = regexp.MustCompile(`(?i)` + redCaida)

// discoCaido says whether a line of a step with a cache is its disk
// failing: an error of input/output (or a disk gone read-only after one) in
// /cache, npm's own word for it, which does not always name the file, or
// SIGBUS, which is how a program that reads a file as memory (Go's compiler
// and its cache) finds out.
func discoCaido(linea string) bool {
	l := strings.ToLower(linea)
	if strings.Contains(l, "/cache/") && (strings.Contains(l, "input/output error") || strings.Contains(l, "read-only file system")) {
		return true
	}
	return strings.Contains(l, "eio: i/o error") || strings.Contains(l, "sigbus") || busError.MatchString(l)
}

// busError is a shell saying a program died of SIGBUS: «Bus error», alone
// or after where and which process («x.sh: line 4: 1234 Bus error»).
var busError = regexp.MustCompile(`(^|: )\s*(\d+ )?bus error\b`)

func sinRed(linea string) bool { return redCaidaRe.MatchString(linea) }

// imagenCaidaRe are containerd's words (Go's) for a network that did not
// answer while it downloaded an image, or a registry that was down for a
// moment. Not a registry's answer: «not found» and «unauthorized» stay as they
// are however long one waits.
var imagenCaidaRe = regexp.MustCompile(`(?i)dial tcp|: lookup |i/o timeout|tls handshake timeout|(connection|operation) timed out|connection (refused|reset)|network is unreachable|no route to host|context deadline exceeded|client\.timeout|unexpected eof|: eof\b|unexpected status.*: 5[0-9][0-9]\b`)

func imagenSinRed(mensaje string) bool { return imagenCaidaRe.MatchString(mensaje) }

// soloEspera says whether a kubelet only says that it waits to try an image
// again, without why.
func soloEspera(mensaje string) bool {
	return strings.HasPrefix(mensaje, "Back-off pulling image") && !strings.Contains(mensaje, "ErrImagePull")
}

// oido passes a container's log on to w and listens for a line that busca
// knows, without keeping the log.
type oido struct {
	w     io.Writer
	busca func(linea string) bool

	mu    sync.Mutex
	resto []byte // the line still being written
	oyo   bool
}

// oidoLinea is the most of an unfinished line it keeps.
const oidoLinea = 8 << 10

func (o *oido) Write(p []byte) (int, error) {
	o.mu.Lock()
	if !o.oyo {
		o.resto = append(o.resto, p...)
		for !o.oyo {
			i := bytes.IndexByte(o.resto, '\n')
			if i < 0 {
				break
			}
			o.oyo = o.busca(string(o.resto[:i]))
			o.resto = o.resto[i+1:]
		}
		if n := len(o.resto); n > oidoLinea {
			o.resto = o.resto[n-oidoLinea:]
		}
		o.resto = bytes.Clone(o.resto) // not the whole chunk it is the end of
	}
	o.mu.Unlock()
	return o.w.Write(p)
}

// oyoAlgo says whether such a line came, the last one included when it has
// no line break.
func (o *oido) oyoAlgo() bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.oyo || len(o.resto) > 0 && o.busca(string(o.resto))
}

// tropezo says what outside the step made it fail, from how its pod ended
// and what its containers' logs said.
func tropezo(final *corev1.Pod, clone, paso *oido) tropiezo {
	if final.Status.Reason != "" {
		return "" // evicted, out of time, its node gone: said on its own
	}
	for _, cs := range slices.Concat(final.Status.InitContainerStatuses, final.Status.ContainerStatuses) {
		if t := cs.State.Terminated; t == nil || t.ExitCode == 0 || t.Reason == "OOMKilled" {
			continue
		}
		switch {
		case cs.Name == "clone" && clone.oyoAlgo():
			return tropiezoRed
		case cs.Name == "step" && paso.oyoAlgo():
			return tropiezoCache
		}
	}
	return ""
}

// conCache says whether a pod's /cache is a cache kept between runs: a
// volume or a node's folder, not the empty one of a test that goes without.
func conCache(pod *corev1.Pod) bool {
	for _, v := range pod.Spec.Volumes {
		if v.Name == "cache" {
			return v.EmptyDir == nil
		}
	}
	return false
}

// seRepite says whether a step that stumbled may run again by itself. One
// that never got its repository had not begun. One whose cache failed had:
// a test is run again, and so is a task, unless it reads secrets: it may
// have published or sent something before it failed, and a person decides.
func (s Step) seRepite(t tropiezo) bool {
	switch t {
	case tropiezoRed:
		return true
	case tropiezoCache:
		return s.Kind == KindTest || s.Kind == KindTask && len(s.Secrets) == 0 && len(s.SecretEnv) == 0
	}
	return false
}

// otraVez runs a step the cluster stumbled under once more, and notes the
// problem.
func (k *KubeExecutor) otraVez(ctx context.Context, runID string, src Source, step Step, w io.Writer, res StepResult) StepResult {
	aviso := avisoRed
	if res.tropiezo == tropiezoCache {
		aviso = avisoCache
		fmt.Fprintf(w, "rendimiento: moved: this step's cache stopped answering on %s (its disk, not the code); running it again, once, with another cache\n", res.enNodo)
		step.sinCaches = append(slices.Clone(step.sinCaches), res.ranura)
	} else {
		fmt.Fprintf(w, "rendimiento: moved: %s could not reach the repository; running this step again, once\n", res.enNodo)
	}
	if k.Log != nil {
		k.Log.Warn(aviso, "app", step.App, "step", step.ID, "run", runID, "node", res.enNodo, "volume", res.volumen)
	}
	step.mejorNo = res.enNodo
	otra := k.ejecutar(ctx, runID, src, step, w)
	otra.Started = res.Started
	return otra
}

// lejosDe keeps a pod off a node when another one could take it (empty, it
// would fit): with no other, or without the cluster's lists, the pod stays
// free to go back to it rather than wait for a node that does not exist.
func (k *KubeExecutor) lejosDe(ctx context.Context, pod *corev1.Pod, nodo string) {
	if nodo == "" {
		return
	}
	f, err := k.mirar(ctx)
	if err != nil {
		return
	}
	otro := pod.DeepCopy()
	evitarNodos(otro, []string{nodo})
	if _, alguno := f.donde(otro); alguno {
		*pod = *otro
	}
}
