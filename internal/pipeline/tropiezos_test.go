package pipeline

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// The lines of the runs that failed for their cache's disk or their node's
// network are told apart from a step's own failures.
func TestLineasDeTropiezo(t *testing.T) {
	for linea, quiere := range map[string]bool{
		"open /cache/go-build/ab/abcd-d: input/output error":                                     true,
		"go: writing stat cache: mkdir /cache/go-mod/cache: read-only file system":               true,
		"npm error EIO: i/o error, write":                                                        true,
		"[signal SIGBUS: bus error code=0x2 addr=0x7f12 pc=0x4]":                                 true,
		"hack/ci-interfaz.sh: line 47:  1234 Bus error               (core dumped) go build ./x": true,
		"Bus error": true,
		"read /workspace/src/a.txt: input/output error":          false,
		"--- FAIL: TestBusError (0.01s)":                         false,
		"    cola_test.go:12: got 3, want 2":                     false,
		"rm: /cache/go-build/ab: no such file or directory":      false,
		"[signal SIGSEGV: segmentation violation code=0x1 pc=0]": false,
	} {
		if discoCaido(linea) != quiere {
			t.Errorf("a disk's failure: %q: %v", linea, !quiere)
		}
	}
	for linea, quiere := range map[string]bool{
		"fatal: unable to access 'https://forja.example.com/o/r/': Could not resolve host: forja.example.com": true,
		"fatal: unable to access 'https://forja.example.com/o/r/': The requested URL returned error: 502":     true,
		"error: RPC failed; curl 56 GnuTLS recv error; fatal: early EOF":                                      true,
		"fatal: couldn't find remote ref rama-que-no-existe":                                                  false,
		"remote: Repository not found.":                                                                       false,
		"fatal: unable to access 'https://forja.example.com/o/r/': The requested URL returned error: 403":     false,
		"fatal: Authentication failed for 'https://forja.example.com/o/r/'":                                   false,
	} {
		if sinRed(linea) != quiere {
			t.Errorf("the network's failure: %q: %v", linea, !quiere)
		}
	}
}

// The listener passes everything on as it came, hears a line cut in two
// writes, and the last one with no line break.
func TestOido(t *testing.T) {
	var b bytes.Buffer
	o := &oido{w: &b, busca: discoCaido}
	io.WriteString(o, "uno\nopen /cache/go-build/x: input/out")
	if o.oyoAlgo() {
		t.Fatal("heard half a line")
	}
	io.WriteString(o, "put error\ndos\n")
	if !o.oyoAlgo() || b.String() != "uno\nopen /cache/go-build/x: input/output error\ndos\n" {
		t.Fatalf("heard %v, passed on %q", o.oyoAlgo(), b.String())
	}
	o = &oido{w: io.Discard, busca: discoCaido}
	io.WriteString(o, strings.Repeat("x", 3*oidoLinea)+"\nBus error")
	if !o.oyoAlgo() {
		t.Fatal("the last line was not heard")
	}
	if (*oido)(nil).oyoAlgo() {
		t.Fatal("a container without a listener")
	}
}

// clusterTropieza is a cluster whose first pod fails as the case says and
// whose others pass; it keeps each pod as it was made.
type clusterTropieza struct {
	mu   sync.Mutex
	pods []*corev1.Pod
}

func (c *clusterTropieza) hechos() []*corev1.Pod {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*corev1.Pod(nil), c.pods...)
}

// nuevo makes the executor: contenedor fails in the first pod after writing
// linea, with codigo.
func (c *clusterTropieza) nuevo(contenedor, linea string, codigo int32, nodos ...runtime.Object) *KubeExecutor {
	cs := fake.NewSimpleClientset(nodos...)
	k := &KubeExecutor{Client: cs, Namespace: "b", Timeout: 10 * time.Second, StartWait: 10 * time.Second}
	cs.PrependReactor("create", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		p := a.(k8stesting.CreateAction).GetObject().(*corev1.Pod)
		if p.Spec.NodeName = nodoFijado(p); p.Spec.NodeName == "" {
			p.Spec.NodeName = "nodo-suelto"
		}
		fin := func(n string) corev1.ContainerStatus {
			t := &corev1.ContainerStateTerminated{}
			if n == contenedor && len(c.hechos()) == 0 {
				t.ExitCode = codigo
				p.Status.Phase = corev1.PodFailed
			}
			return corev1.ContainerStatus{Name: n, State: corev1.ContainerState{Terminated: t}}
		}
		p.Status.Phase = corev1.PodSucceeded
		p.Status.InitContainerStatuses = []corev1.ContainerStatus{fin("clone")}
		p.Status.ContainerStatuses = []corev1.ContainerStatus{fin("step")}
		c.mu.Lock()
		c.pods = append(c.pods, p.DeepCopy())
		c.mu.Unlock()
		return false, nil, nil
	})
	k.logFuente = func(_ context.Context, pod, contenedorDe string, _ bool) (io.ReadCloser, error) {
		s := "todo bien\n"
		if h := c.hechos(); len(h) > 0 && h[0].Name == pod && contenedorDe == contenedor {
			s = "antes\n" + linea + "\ndespués\n"
		}
		return io.NopCloser(strings.NewReader(s)), nil
	}
	return k
}

func volumenDe(p *corev1.Pod) string {
	for _, v := range p.Spec.Volumes {
		if v.Name == "cache" && v.PersistentVolumeClaim != nil {
			return v.PersistentVolumeClaim.ClaimName
		}
	}
	return ""
}

// A test whose cache's volume was cut off under it runs once more by
// itself, on another node and with its other cache, passes, and leaves a
// problem that says where: the cluster is what needs a look.
func TestCacheCaidaSeRepite(t *testing.T) {
	c := &clusterTropieza{}
	k := c.nuevo("step", "open /cache/go-build/ab/abcd-d: input/output error", 1, nodoTaq("nodo-a", "4"), nodoTaq("nodo-b", "4"))
	var avisos syncBuf
	k.Log = slog.New(slog.NewTextHandler(&avisos, nil))
	step := Step{ID: "platform:test", App: "ai", Kind: KindTest, Path: ".", Image: "i", Command: "c", Cache: true}
	var log syncBuf
	res := k.Execute(context.Background(), "7", Source{Repo: "o/r", SHA: "s"}, step, &log)
	h := c.hechos()
	if res.Status != StatusSucceeded || len(h) != 2 {
		t.Fatalf("%s %q after %d pods\n%s", res.Status, res.Message, len(h), log.String())
	}
	if h[0].Spec.NodeName == h[1].Spec.NodeName {
		t.Errorf("both tries on %s", h[0].Spec.NodeName)
	}
	if a, b := volumenDe(h[0]), volumenDe(h[1]); a == "" || b == "" || a == b {
		t.Errorf("the caches: %q, then %q", a, b)
	}
	if !strings.Contains(log.String(), "stopped answering on "+h[0].Spec.NodeName) {
		t.Errorf("the log does not say why it ran again:\n%s", log.String())
	}
	for _, s := range []string{avisoCache, "app=ai", "step=platform:test", "run=7", "node=" + h[0].Spec.NodeName, "volume=" + volumenDe(h[0])} {
		if !strings.Contains(avisos.String(), s) {
			t.Errorf("the problem lacks %q: %s", s, avisos.String())
		}
	}
	if len(k.cachesTomadas) != 0 {
		t.Errorf("caches left set aside: %v", k.cachesTomadas)
	}
}

// With one cache per test and one node there is nowhere else to go: the
// second try stays on the node, without a cache, and does not wait.
func TestCacheCaidaUnSoloNodo(t *testing.T) {
	c := &clusterTropieza{}
	k := c.nuevo("step", "Bus error", 135, nodoTaq("nodo-a", "4"))
	k.Caches = func() int { return 1 }
	step := Step{ID: "web:test", App: "ai", Kind: KindTest, Path: ".", Image: "i", Command: "c", Cache: true}
	var log syncBuf
	res := k.Execute(context.Background(), "7", Source{Repo: "o/r", SHA: "s"}, step, &log)
	h := c.hechos()
	if res.Status != StatusSucceeded || len(h) != 2 || h[1].Spec.NodeName != "nodo-a" || volumenDe(h[0]) == "" || conCache(h[1]) {
		t.Fatalf("%s %q after %d pods\n%s", res.Status, res.Message, len(h), log.String())
	}
}

// A node that cannot reach the repository: the step, whatever it is, had
// not begun, and starts on another node.
func TestSinRedSeRepite(t *testing.T) {
	c := &clusterTropieza{}
	k := c.nuevo("clone", "fatal: unable to access: Could not resolve host: forja.example.com", 128, nodoTaq("nodo-a", "4"), nodoTaq("nodo-b", "4"))
	var avisos syncBuf
	k.Log = slog.New(slog.NewTextHandler(&avisos, nil))
	step := Step{ID: "web:test", App: "ai", Kind: KindTest, Path: ".", Image: "i", Command: "c"}
	res := k.Execute(context.Background(), "7", Source{Repo: "o/r", SHA: "s"}, step, io.Discard)
	h := c.hechos()
	if res.Status != StatusSucceeded || len(h) != 2 || h[0].Spec.NodeName == h[1].Spec.NodeName || !strings.Contains(avisos.String(), avisoRed) {
		t.Fatalf("%s %q after %d pods; %s", res.Status, res.Message, len(h), avisos.String())
	}
}

// What is the step's own runs once: a test that fails, one without a cache
// that prints such a line, and a task that reads secrets, which may have
// done part of its work outside.
func TestLoPropioNoSeRepite(t *testing.T) {
	test := Step{ID: "web:test", App: "ai", Kind: KindTest, Path: ".", Image: "i", Command: "c", Cache: true}
	sinCache := test
	sinCache.Cache = false
	for nombre, c := range map[string]struct {
		step  Step
		linea string
	}{
		"its own failure":      {test, "--- FAIL: TestCola (0.10s)"},
		"no cache to lose":     {sinCache, "open /cache/go-build/x: input/output error"},
		"no repository's fall": {test, "dial tcp: connection refused"},
	} {
		cl := &clusterTropieza{}
		k := cl.nuevo("step", c.linea, 1, nodoTaq("nodo-a", "4"), nodoTaq("nodo-b", "4"))
		res := k.Execute(context.Background(), "7", Source{Repo: "o/r", SHA: "s"}, c.step, io.Discard)
		if res.Status != StatusFailed || len(cl.hechos()) != 1 {
			t.Errorf("%s: %s after %d pods", nombre, res.Status, len(cl.hechos()))
		}
	}
	tarea := Step{ID: "publicar:task", Kind: KindTask, Cache: true, Secrets: []string{"LLAVE"}}
	if tarea.seRepite(tropiezoCache) || !tarea.seRepite(tropiezoRed) {
		t.Error("a task that reads secrets runs again only when it had not begun")
	}
	tarea.Secrets = nil
	if !tarea.seRepite(tropiezoCache) || tarea.seRepite("") {
		t.Error("a task without secrets")
	}
}

// A step its run stopped says so, and not that its time ran out.
func TestDetenidoNoDiceTiempo(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("create", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		p := a.(k8stesting.CreateAction).GetObject().(*corev1.Pod)
		p.Spec.NodeName = "nodo-a"
		p.Status.Phase = corev1.PodRunning
		p.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "clone", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}}
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "step", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
		time.AfterFunc(300*time.Millisecond, cancel)
		return false, nil, nil
	})
	k := &KubeExecutor{Client: cs, Namespace: "b", Timeout: time.Hour, StartWait: time.Hour}
	var log syncBuf
	res := k.Execute(ctx, "7", Source{Repo: "o/r", SHA: "s"}, Step{ID: "web:test", Kind: KindTest, Path: ".", Image: "i", Command: "c"}, &log)
	if !strings.HasPrefix(res.Message, "stopped before it ended") || strings.Contains(log.String(), "timed out") {
		t.Fatalf("%q\n%s", res.Message, log.String())
	}
}

// The clone tries again when the network hiccups, up to three times, and
// not when the repository says no.
func TestCloneVuelveAIntentar(t *testing.T) {
	for _, c := range []struct {
		nombre, error string
		falla         int // how many fetches fail
		intentos      int
		pasa          bool
	}{
		{"a hiccup", "fatal: unable to access: Could not resolve host: forja.example.com", 2, 3, true},
		{"no network", "fatal: unable to access: Could not resolve host: forja.example.com", 9, 3, false},
		{"no such branch", "fatal: couldn't find remote ref rama", 9, 1, false},
	} {
		dir := t.TempDir()
		bin, ws := filepath.Join(dir, "bin"), filepath.Join(dir, "ws")
		for _, d := range []string{bin, ws} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		git := `#!/bin/sh
[ "$1" = fetch ] || { [ "$1" != rev-parse ] || echo abc123; exit 0; }
echo x >>"$WS/fetches"
[ "$(wc -l <"$WS/fetches")" -gt "$FALLA" ] || { echo "$ERROR" >&2; exit 128; }
`
		for nombre, texto := range map[string]string{"git": git, "sleep": "#!/bin/sh\n"} {
			if err := os.WriteFile(filepath.Join(bin, nombre), []byte(texto), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("sh", "-c", strings.ReplaceAll(cloneScript, "/workspace", ws))
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "WS="+ws, "CLONE_URL=u", "REF=r", "GIT_TOKEN=", "ERROR="+c.error, "FALLA="+string(rune('0'+c.falla)))
		out, err := cmd.CombinedOutput()
		hechos, _ := os.ReadFile(filepath.Join(ws, "fetches"))
		if n := bytes.Count(hechos, []byte("\n")); (err == nil) != c.pasa || n != c.intentos {
			t.Errorf("%s: %d tries, %v: %s", c.nombre, n, err, out)
		}
		if !strings.Contains(string(out), c.error) {
			t.Errorf("%s: git's own words are not in the log: %s", c.nombre, out)
		}
	}
}
