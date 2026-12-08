package render

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Python agent's loader, run by a real Python (skipped without one),
// against an app whose opentelemetry-api is newer than the agent's: the
// upstream way (the agent's folder first in PYTHONPATH) fails as
// stockpulse did; ours lets the app's packages win, still loads the agent
// and what only it brings, and an agent that cannot load leaves the app
// running (encargo 140).
func TestPythonLoader(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 here")
	}
	dir := t.TempDir()
	escribir := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	agente := filepath.Join(dir, "agente")
	auto := filepath.Join(agente, "opentelemetry", "instrumentation", "auto_instrumentation")
	escribir(filepath.Join(agente, "opentelemetry", "environment_variables.py"), "OTEL_TRACES_EXPORTER = 'x'\n")
	escribir(filepath.Join(auto, "__init__.py"), "import os\ndef initialize():\n    os.environ['CARGADO'] = 'si'\n")
	escribir(filepath.Join(auto, "sitecustomize.py"), "from opentelemetry.instrumentation.auto_instrumentation import initialize\ninitialize()\n")
	escribir(filepath.Join(agente, "solo_agente.py"), "X = 1\n")
	escribir(filepath.Join(agente, "rendimiento", "sitecustomize.py"), pythonLoader)

	// The app's packages: the user site, which Python puts after
	// PYTHONPATH, as the image's site-packages.
	base := filepath.Join(dir, "usuario")
	env := append(os.Environ(), "PYTHONUSERBASE="+base, "PYTHONNOUSERSITE=")
	sitio, err := (&exec.Cmd{Path: python, Args: []string{python, "-c", "import site; print(site.getusersitepackages())"}, Env: env}).Output()
	if err != nil {
		t.Fatal(err)
	}
	escribir(filepath.Join(strings.TrimSpace(string(sitio)), "opentelemetry", "environment_variables.py"),
		"OTEL_TRACES_EXPORTER = 'x'\nOTEL_PYTHON_LOGGER_PROVIDER = 'de la app'\n")
	// The app's trace API: a real tracer once the agent set one.
	escribir(filepath.Join(strings.TrimSpace(string(sitio)), "opentelemetry", "trace", "__init__.py"),
		"import os\nclass ProxyTracerProvider: pass\nclass TracerProvider: pass\ndef get_tracer_provider():\n    return TracerProvider() if os.environ.get('CARGADO') else ProxyTracerProvider()\n")

	correr := func(pythonpath, code string) (string, error) {
		c := exec.Command(python, "-c", code)
		c.Env = append(env, "PYTHONPATH="+pythonpath)
		b, err := c.CombinedOutput()
		return string(b), err
	}
	app := "from opentelemetry.environment_variables import OTEL_PYTHON_LOGGER_PROVIDER as v\nimport os, solo_agente\nprint(v, os.environ.get('CARGADO'), os.environ.get('PYTHONPATH'))"

	// As it was: the agent's older opentelemetry hides the app's.
	if out, err := correr(auto+":"+agente, app); err == nil || !strings.Contains(out, "cannot import name 'OTEL_PYTHON_LOGGER_PROVIDER'") {
		t.Fatalf("the upstream way should fail as stockpulse did: %v %s", err, out)
	}
	// Ours: the app's wins, the agent loads, and a Python the app starts
	// does not load it again.
	out, err := correr("/app/src:"+filepath.Join(agente, "rendimiento"), app)
	if err != nil || strings.TrimSpace(out) != "de la app si /app/src" {
		t.Fatalf("with rendimiento's loader: %v %q", err, out)
	}
	// An agent that swallows its own failure (an SDK older than the app's
	// API) and sets no tracer: the app runs, with a line saying so.
	escribir(filepath.Join(auto, "__init__.py"), "def initialize():\n    pass\n")
	out, err = correr(filepath.Join(agente, "rendimiento"), "print('arranca')")
	if err != nil || !strings.Contains(out, "arranca") || !strings.Contains(out, "it set no tracer") {
		t.Fatalf("an agent that sets no tracer: %v %q", err, out)
	}
	// An agent that cannot load: the app runs, with a line saying so.
	escribir(filepath.Join(auto, "__init__.py"), "def initialize():\n    raise RuntimeError('roto')\n")
	out, err = correr(filepath.Join(agente, "rendimiento"), "print('arranca')")
	if err != nil || !strings.Contains(out, "arranca") || !strings.Contains(out, "the OpenTelemetry agent did not load") {
		t.Fatalf("a broken agent: %v %q", err, out)
	}
}

// The init container writes the loader where PYTHONPATH points.
func TestPythonCopyWritesTheLoader(t *testing.T) {
	a := agents["python"]
	if a.load != agentDir+"/rendimiento" || !strings.Contains(a.copy, "cp -r /autoinstrumentation/. "+agentDir) ||
		!strings.Contains(a.copy, "cat > "+agentDir+"/rendimiento/sitecustomize.py <<'PY'\n"+pythonLoader+"PY\n") {
		t.Fatalf("python agent = %+v", a)
	}
}

// Renovate's pattern (renovate.json) finds every agent image, with its
// version, so none is left behind.
func TestRenovateFindsTheAgents(t *testing.T) {
	b, err := os.ReadFile("../../renovate.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		CustomManagers []struct {
			MatchStrings []string `json:"matchStrings"`
		} `json:"customManagers"`
	}
	if err := json.Unmarshal(b, &c); err != nil || len(c.CustomManagers) == 0 || len(c.CustomManagers[0].MatchStrings) == 0 {
		t.Fatalf("renovate.json: %v %+v", err, c)
	}
	re := regexp.MustCompile(c.CustomManagers[0].MatchStrings[0])
	src, err := os.ReadFile("observe.go")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		found[m[re.SubexpIndex("depName")]+":"+m[re.SubexpIndex("currentValue")]] = true
	}
	for lang, image := range DefaultAgents() {
		if !found[image] {
			t.Errorf("Renovate does not see %s's agent %s (found %v)", lang, image, found)
		}
	}
}
