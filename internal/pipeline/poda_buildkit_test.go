package pipeline

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// What a prune would remove leaves out what is in use, recent, shared or
// internal, and everything one of those is built on.
func TestUsoBuildkit(t *testing.T) {
	corte := time.Unix(1000, 0)
	r := func(id, enUso string, bytes int, usado, tipo, comparte, padres string) string {
		return strings.Join([]string{"registro", id, enUso, strconv.Itoa(bytes), usado, tipo, comparte, padres}, "\t")
	}
	out := strings.Join([]string{
		r("vieja", "false", 100, "900", "regular", "false", ""),
		r("sin-fecha", "false", 10, "", "regular", "false", ""),
		r("reciente", "false", 7, "1001", "regular", "false", "base,"),
		r("base", "false", 1000, "500", "regular", "false", "abuela,"),
		r("abuela", "false", 2000, "500", "regular", "false", ""),
		r("en-uso", "true", 3, "500", "regular", "false", ""),
		r("interna", "false", 4, "500", "internal", "false", ""),
		r("compartida", "false", 5, "500", "regular", "true", ""),
		r("sin-tamano", "false", -1, "500", "regular", "false", ""),
		"", "fin", "",
	}, "\n")
	u, err := leerUsoBuildkit(out, corte)
	if err != nil || u.Total != 3129 || u.Recuperable != 3126 || u.Limpiable != 110 {
		t.Fatalf("%+v %v", u, err)
	}
	if u, err := leerUsoBuildkit("fin\n", corte); err != nil || u.Total != 0 {
		t.Fatalf("an empty cache: %+v %v", u, err)
	}
	if _, err := leerUsoBuildkit("error\n", corte); err == nil {
		t.Fatal("cut short, and no error")
	}
}

// correrPoda runs podarScript with a buildctl of our own, which keeps what
// it was asked.
func correrPoda(t *testing.T, historia string, antes time.Time, args ...string) (out, pedido string, err error) {
	t.Helper()
	dir := t.TempDir()
	falso := "#!/bin/sh\nshift 2\ncase \"$1\" in\n  debug) printf '" + historia + "' ;;\n  prune) echo \"$*\" > \"" + dir + "/pedido\"; printf 'x\\t3000000000\\nx\\t2000000000\\nx\\t-1\\n' ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "buildctl"), []byte(falso), 0o755); err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(podarScript, "/tmp/", dir+"/")
	c := exec.Command("sh", append([]string{"-c", script, "buildkit"}, args...)...)
	c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "BUILDKIT_ADDR=tcp://x:1", "ANTES="+strconv.FormatInt(antes.Unix(), 10), "MINIMO=85800")
	var b bytes.Buffer
	c.Stdout = &b
	err = c.Run()
	raw, _ := os.ReadFile(filepath.Join(dir, "pedido"))
	return b.String(), string(raw), err
}

func TestPodarScript(t *testing.T) {
	hace2dias := time.Now().Add(-48 * time.Hour)
	out, pedido, err := correrPoda(t, "COMPLETE\\n", hace2dias, "--keep-storage", "5.000")
	r, fin := leerPoda(out)
	if err != nil || !fin || r.Registros != 3 || r.Bytes != 5_000_000_000 || r.Ocupado {
		t.Fatalf("%+v %v %q", r, err, out)
	}
	if !strings.HasPrefix(pedido, "prune --keep-duration 1728") || !strings.Contains(pedido, "s --keep-storage 5.000 ") || strings.Contains(pedido, "--all") {
		t.Fatalf("asked %q", pedido)
	}
	// Somebody builds there, whoever it is: nothing is pruned.
	out, pedido, err = correrPoda(t, "STARTED\\nCOMPLETE\\n", hace2dias)
	if r, fin := leerPoda(out); err != nil || !fin || !r.Ocupado || pedido != "" {
		t.Fatalf("building: %+v %v, asked %q", r, err, pedido)
	}
	// With the clocks apart it would keep less than a day: nothing goes.
	if _, pedido, err := correrPoda(t, "", time.Now().Add(-time.Hour)); err == nil || pedido != "" {
		t.Fatalf("recent: %v, asked %q", err, pedido)
	}
}

const addrPrueba = "tcp://buildkitd-0.buildkitd-pool.devops-tools.svc.cluster.local:1234"

// A daemon with a build of this process, or in the spec of a pod that has not
// ended, is not pruned; one that is free is, and never what is recent.
func TestPodarBuildkitProtege(t *testing.T) {
	ctx := context.Background()
	construye := func(name, env string, phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "caches-nodos"}, Status: corev1.PodStatus{Phase: phase},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "step", Env: []corev1.EnvVar{{Name: env, Value: addrPrueba}}}}}}
	}
	dice := func(*corev1.Pod) (string, corev1.PodPhase) { return "podado\t2\t70\nfin\n", corev1.PodSucceeded }
	for _, env := range []string{"BUILDKIT_ADDR", "OTHER_ADDR"} {
		k, hechos := clusterDeCaches(dice, construye("run-1", env, corev1.PodPending))
		if r, err := k.PodarBuildkit(ctx, addrPrueba, PodaBuildkit{}); err != nil || !r.Ocupado || len(*hechos) != 0 {
			t.Fatalf("%s: %+v %v, %d pods", env, r, err, len(*hechos))
		}
	}
	k, hechos := clusterDeCaches(dice, construye("run-1", "BUILDKIT_ADDR", corev1.PodSucceeded))
	salir, err := k.entrarBuildkit(ctx, io.Discard, addrPrueba)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := k.PodarBuildkit(ctx, addrPrueba, PodaBuildkit{}); err != nil || !r.Ocupado || len(*hechos) != 0 {
		t.Fatalf("with a build of ours: %+v %v", r, err)
	}
	salir()
	antes := time.Now()
	r, err := k.PodarBuildkit(ctx, addrPrueba, PodaBuildkit{Antes: antes, LibreBytes: 25_000_000})
	if err != nil || r.Ocupado || r.Registros != 2 || r.Bytes != 70 || len(*hechos) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	c := (*hechos)[0].Spec.Containers[0]
	if args := strings.Join(c.Command[4:], " "); !strings.HasSuffix(args, " --free-storage 25.000") || !strings.HasPrefix(args, "--keep-storage 1152921504606.") {
		t.Errorf("asked %q", args)
	}
	for _, e := range c.Env {
		if s, _ := strconv.ParseInt(e.Value, 10, 64); e.Name == "ANTES" && s > antes.Add(-BuildkitReciente).Unix()+5 {
			t.Errorf("it would remove what is recent: %s", e.Value)
		}
	}
	if len((*hechos)[0].Spec.Volumes) != 0 || *(*hechos)[0].Spec.AutomountServiceAccountToken {
		t.Errorf("the pod: %+v", (*hechos)[0].Spec)
	}
}

// While a daemon is pruned the pool's builds go to another; a build with no
// other waits for it.
func TestConstruirMientrasSePoda(t *testing.T) {
	ctx := context.Background()
	k := &KubeExecutor{BuildkitPool: "buildkitd-pool.devops-tools.svc.cluster.local", Resolver: fakeSRV{targets: []string{"buildkitd-0", "buildkitd-1"}}}
	_, fav := k.favorito(ctx, "reg/tienda")
	soltar, ok := k.apartarBuildkit(fav)
	if !ok {
		t.Fatal("could not set it aside")
	}
	if _, ya := k.apartarBuildkit(fav); ya {
		t.Fatal("set aside twice")
	}
	if _, d := k.favorito(ctx, "reg/tienda"); d == fav {
		t.Fatalf("a build went to %s while it was pruned", d)
	}
	k.Resolver = fakeSRV{targets: []string{fav}}
	addr, d := k.favorito(ctx, "reg/tienda")
	if d != fav {
		t.Fatalf("the only one: %q", d)
	}
	if host, _, err := net.SplitHostPort(strings.TrimPrefix(addr, "tcp://")); err != nil || !strings.HasPrefix(host, fav) {
		t.Fatalf("%s: %v", addr, err)
	}
	corto, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := k.entrarBuildkit(corto, io.Discard, addr); err == nil {
		t.Fatal("it did not wait")
	}
	entro := make(chan func())
	var log bytes.Buffer
	go func() {
		salir, _ := k.entrarBuildkit(ctx, &log, addr)
		entro <- salir
	}()
	time.Sleep(20 * time.Millisecond)
	soltar()
	salir := <-entro
	if !strings.Contains(log.String(), fav+" is cleaning its cache") {
		t.Errorf("the log: %q", log.String())
	}
	if _, ok := k.apartarBuildkit(fav); ok {
		t.Fatal("pruned under a build")
	}
	salir()
	if len(k.construyen)+len(k.podando) != 0 {
		t.Fatalf("left: %v %v", k.construyen, k.podando)
	}
}
