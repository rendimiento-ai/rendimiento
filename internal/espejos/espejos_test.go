package espejos

import (
	"strings"
	"testing"
)

func TestDeEntorno(t *testing.T) {
	env := map[string]string{
		"ESPEJO_NPM":      " http://verdaccio.espejos.svc:4873 ",
		"ESPEJO_PIP":      "http://devpi.example.lan/root/pypi/+simple/",
		"ESPEJO_MAVEN":    "https://maven.example.lan/releases?a=1&b=2",
		"ESPEJO_IMAGENES": "docker.io=zot.espejos.svc:5000, ghcr.io=zot.espejos.svc:5000,,malo",
	}
	e := DeEntorno(func(k string) string { return env[k] })
	if e.NPM != "http://verdaccio.espejos.svc:4873" || e.Go != "" || len(e.Imagenes) != 2 || e.Imagenes["ghcr.io"] != "zot.espejos.svc:5000" {
		t.Fatalf("read: %+v", e)
	}
	if got := strings.Join(e.Registros(), ","); got != "docker.io,ghcr.io" {
		t.Errorf("registries: %s", got)
	}
	v := e.Variables()
	if v["NPM_CONFIG_REGISTRY"] != e.NPM || v["YARN_NPM_REGISTRY_SERVER"] != e.NPM || v["GOPROXY"] != "" {
		t.Errorf("npm and go: %v", v)
	}
	if v["PIP_INDEX_URL"] != e.PIP || v["UV_DEFAULT_INDEX"] != e.PIP || v["PIP_TRUSTED_HOST"] != "devpi.example.lan" {
		t.Errorf("pip: %v", v)
	}
	if v["MAVEN_ARGS"] != "-gs "+MavenSettings || !strings.Contains(v["RENDIMIENTO_MAVEN_SETTINGS"], "<url>https://maven.example.lan/releases?a=1&amp;b=2</url>") {
		t.Errorf("maven: %v", v)
	}
	a := e.ArgumentosBuild()
	if a["MAVEN_ARGS"] != "" || a["RENDIMIENTO_MAVEN_SETTINGS"] != "" || a["RENDIMIENTO_MAVEN_MIRROR"] != e.Maven || a["NPM_CONFIG_REGISTRY"] != e.NPM {
		t.Errorf("build args: %v", a)
	}
	if !strings.HasPrefix(e.Prefijo(), "printf") || (Espejos{NPM: "x"}).Prefijo() != "" {
		t.Errorf("prefix: %q", e.Prefijo())
	}
	if (Espejos{}).Alguno() || !e.Alguno() {
		t.Error("Alguno")
	}
}
