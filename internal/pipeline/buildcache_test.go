package pipeline

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// validTag is what a registry takes as a tag.
var validTag = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// Main reads and writes buildcache; a branch writes its own tag and reads
// main's after it; a dependency bot's branch exports only its image's layers.
func TestBuildCache(t *testing.T) {
	for _, tc := range []struct {
		src                  Source
		refStart, from, mode string
	}{
		{Source{Branch: "main", Deploy: true}, "buildcache", "", "max"},
		{Source{Branch: "feature/encargo-66", Deploy: false}, "buildcache-feature-encargo-66-", "buildcache", "max"},
		{Source{Branch: "renovate/node-22.x"}, "buildcache-renovate-node-22.x-", "buildcache", "min"},
		{Source{Branch: "Dependabot/npm_and_yarn/vite-7.1"}, "buildcache-Dependabot-npm_and_yarn-vite-7.1-", "buildcache", "min"},
		{Source{Branch: ""}, "buildcache-rama-", "buildcache", "max"},
	} {
		ref, from, mode := buildCache(tc.src)
		if tc.src.Deploy && ref != tc.refStart || !tc.src.Deploy && !strings.HasPrefix(ref, tc.refStart) || from != tc.from || mode != tc.mode {
			t.Errorf("%+v: %q %q %q, want %q… %q %q", tc.src, ref, from, mode, tc.refStart, tc.from, tc.mode)
		}
		if !validTag.MatchString(ref) {
			t.Errorf("%+v: %q is not a valid tag", tc.src, ref)
		}
	}
}

// Two branches never share a cache tag, a long name still makes a valid
// tag with room for the other half's suffix, and no branch can land on main's
// tags (a branch named amd64 must not write main's other half).
func TestBuildCacheTagsDoNotCollide(t *testing.T) {
	long := strings.Repeat("x", 150)
	seen := map[string]string{}
	for _, b := range []string{"feature/x", "feature-x", "feature x", long, long + "y", "amd64", "arm64", "buildcache", "main"} {
		ref, _, _ := buildCache(Source{Branch: b})
		for _, tag := range []string{ref, ref + "-amd64", ref + "-arm64"} {
			if !validTag.MatchString(tag) {
				t.Errorf("branch %q: %q is not a valid tag", b, tag)
			}
			if tag == "buildcache" || tag == "buildcache-amd64" || tag == "buildcache-arm64" {
				t.Errorf("branch %q writes main's cache %q", b, tag)
			}
			if other, ok := seen[tag]; ok {
				t.Errorf("branches %q and %q share %q", other, b, tag)
			}
			seen[tag] = b
		}
	}
	a, _, _ := buildCache(Source{Branch: "feature/x", SHA: "1"})
	b, _, _ := buildCache(Source{Branch: "feature/x", SHA: "2"})
	if a != b {
		t.Errorf("the same branch must keep its tag across pushes: %q, %q", a, b)
	}
}

// The build pod passes the branch's cache to the script, in both executors.
func TestBuildPodCacheEnv(t *testing.T) {
	k := &KubeExecutor{Namespace: "b"}
	k.defaults()
	step := Step{ID: "web:build", Kind: KindBuild, Path: ".", Target: "reg/shop-web", Dockerfile: "Dockerfile"}
	renovate, _, _ := buildCache(Source{Branch: "renovate/go-1.27"})
	for _, tc := range []struct {
		src             Source
		ref, from, mode string
	}{
		{Source{Repo: "o/r", SHA: "abc", Branch: "main", Deploy: true}, "buildcache", "", "max"},
		{Source{Repo: "o/r", SHA: "abc", Branch: "renovate/go-1.27"}, renovate, "buildcache", "min"},
	} {
		pod, err := k.pod("p", nil, tc.src, step, "tcp://b:1234")
		if err != nil {
			t.Fatal(err)
		}
		env := envOf(pod.Spec.Containers[0])
		if env["CACHE_REF"] != tc.ref || env["CACHE_FROM"] != tc.from || env["CACHE_MODE"] != tc.mode {
			t.Errorf("%s: CACHE_REF=%q CACHE_FROM=%q CACHE_MODE=%q, want %q %q %q",
				tc.src.Branch, env["CACHE_REF"], env["CACHE_FROM"], env["CACHE_MODE"], tc.ref, tc.from, tc.mode)
		}
	}
	f := &fakeEngine{output: "image digest: sha256:0123abcd\n"}
	localExec(f).Execute(t.Context(), "7", Source{Repo: "o/r", SHA: "abc", Branch: "renovate/go-1.27"}, step, io.Discard)
	run := f.find(t, " moby/buildkit:v0.18.2 ")
	for _, want := range []string{"CACHE_REF=" + renovate, "CACHE_FROM=buildcache", "CACHE_MODE=min"} {
		if !strings.Contains(run, want) {
			t.Errorf("local build container lacks %q:\n%s", want, run)
		}
	}
}

// TestBuildScriptCaches runs the real build script with a stub buildctl and
// reads the cache flags each half got: main imports and exports buildcache;
// a branch imports its own and then main's, and exports only its own; with
// none of the cache variables (an older pod) it is what it always was.
func TestBuildScriptCaches(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	const img, sec = "reg.example.lan/shop-api", ",registry.insecure=true"
	branch, _, _ := buildCache(Source{Branch: "feature/x"})
	for _, tc := range []struct {
		name      string
		env       []string
		main, oth []string // the half's --import-cache and --export-cache values, in order
	}{
		{"main", []string{"CACHE_REF=buildcache", "CACHE_FROM=", "CACHE_MODE=max"},
			[]string{"import " + img + ":buildcache" + sec, "export " + img + ":buildcache,mode=max" + sec},
			[]string{"import " + img + ":buildcache-arm64" + sec, "export " + img + ":buildcache-arm64,mode=max" + sec}},
		{"branch", []string{"CACHE_REF=" + branch, "CACHE_FROM=buildcache", "CACHE_MODE=max"},
			[]string{"import " + img + ":" + branch + sec, "import " + img + ":buildcache" + sec, "export " + img + ":" + branch + ",mode=max" + sec},
			[]string{"import " + img + ":" + branch + "-arm64" + sec, "import " + img + ":buildcache-arm64" + sec,
				"export " + img + ":" + branch + "-arm64,mode=max" + sec}},
		{"renovate", []string{"CACHE_REF=" + branch, "CACHE_FROM=buildcache", "CACHE_MODE=min"},
			[]string{"import " + img + ":" + branch + sec, "import " + img + ":buildcache" + sec, "export " + img + ":" + branch + ",mode=min" + sec},
			[]string{"import " + img + ":" + branch + "-arm64" + sec, "import " + img + ":buildcache-arm64" + sec,
				"export " + img + ":" + branch + "-arm64,mode=min" + sec}},
		{"no cache variables", nil,
			[]string{"import " + img + ":buildcache" + sec, "export " + img + ":buildcache,mode=max" + sec},
			[]string{"import " + img + ":buildcache-arm64" + sec, "export " + img + ":buildcache-arm64,mode=max" + sec}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin, ws, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "ws"), filepath.Join(dir, "tmp")
			for _, d := range []string{bin, ws, tmp} {
				os.MkdirAll(d, 0o755)
			}
			// The stub records each build's arguments, one per line, in a
			// file named for its daemon, and writes the digest it is asked for.
			stub := `#!/bin/sh
[ "$3" = debug ] && exit 0
case "$2" in *other*) f=other ;; *) f=main ;; esac
printf '%s\n' "$@" > "$WS/args-$f"
while [ $# -gt 0 ]; do
  [ "$1" = --metadata-file ] && printf '{"containerimage.digest": "sha256:0123abcd"}' > "$2"
  shift
done
`
			os.WriteFile(filepath.Join(bin, "buildctl"), []byte(stub), 0o755)
			script := strings.NewReplacer("/workspace", ws, "/tmp/", tmp+"/", "/dev/termination-log", filepath.Join(dir, "termination-log")).Replace(buildScript)
			cmd := exec.Command("sh", "-c", script, "build")
			cmd.Env = append([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "WS=" + ws,
				"BUILDKIT_ADDR=tcp://main:1234", "OTHER_ADDR=tcp://other:1234", "MAIN_ARCH=amd64", "OTHER_ARCH=arm64",
				"CONTEXT=" + ws, "DOCKERFILE=Dockerfile", "IMAGE=" + img, "TAG=abc", "GIT_SHA=abc", "INSECURE=" + sec,
				"RAILPACK_FRONTEND="}, tc.env...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if !strings.Contains(string(out), "image digest: sha256:0123abcd") || !strings.Contains(string(out), "cache: ") {
				t.Errorf("output: %s", out)
			}
			for half, want := range map[string][]string{"main": tc.main, "other": tc.oth} {
				raw, err := os.ReadFile(filepath.Join(ws, "args-"+half))
				if err != nil {
					t.Fatalf("%s half did not build: %v (output: %s)", half, err, out)
				}
				var got []string
				args := strings.Split(strings.TrimSpace(string(raw)), "\n")
				for i := 0; i+1 < len(args); i++ {
					switch args[i] {
					case "--import-cache":
						got = append(got, "import "+strings.TrimPrefix(args[i+1], "type=registry,ref="))
					case "--export-cache":
						got = append(got, "export "+strings.TrimPrefix(args[i+1], "type=registry,ref="))
					}
				}
				if strings.Join(got, "\n") != strings.Join(want, "\n") {
					t.Errorf("%s half's caches:\n%s\nwant:\n%s", half, strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
			}
		})
	}
}
