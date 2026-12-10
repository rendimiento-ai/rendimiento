// Package espejos says where a build's packages and images come from when
// the cluster has its own mirrors (encargo 114, decision 269): npm, Go,
// pip and Maven packages, and the base images. They are used always, not
// only in the mode «nothing external»: a mirror at home is also faster.
//
// The platform reads them from its settings (ESPEJO_*), and each step gets
// them by itself: tests and tasks as their tools' variables, builds as
// build args (a Dockerfile reads one it declares with ARG; Railpack gets
// them all). What a step sets itself wins. The base images go through
// BuildKit's and k3s's own mirror settings (buildkitd.toml, registries.yaml),
// which the book shows.
package espejos

import (
	"net/url"
	"sort"
	"strings"
)

// Espejos are the mirrors set up: each an address, or "" for none.
type Espejos struct {
	// NPM is an npm registry (Verdaccio): https://npm.example.lan/
	NPM string
	// Go is a Go module proxy (Athens): https://go.example.lan
	Go string
	// PIP is a Python package index, its simple API (devpi):
	// https://pypi.example.lan/root/pypi/+simple/
	PIP string
	// Maven is a Maven repository (Reposilite): https://maven.example.lan/releases
	Maven string
	// Imagenes are the base images' mirrors, by the registry they stand in
	// for: docker.io → zot.espejos.svc:5000. Informational for the platform
	// (BuildKit and k3s are set up apart); «What leaves here» lists them.
	Imagenes map[string]string
}

// DeEntorno reads the mirrors from the platform's settings:
// ESPEJO_NPM, ESPEJO_GO, ESPEJO_PIP, ESPEJO_MAVEN and ESPEJO_IMAGENES
// ("docker.io=zot.espejos.svc:5000,ghcr.io=zot.espejos.svc:5000").
func DeEntorno(getenv func(string) string) Espejos {
	e := Espejos{
		NPM:   strings.TrimSpace(getenv("ESPEJO_NPM")),
		Go:    strings.TrimSpace(getenv("ESPEJO_GO")),
		PIP:   strings.TrimSpace(getenv("ESPEJO_PIP")),
		Maven: strings.TrimSpace(getenv("ESPEJO_MAVEN")),
	}
	for _, par := range strings.Split(getenv("ESPEJO_IMAGENES"), ",") {
		de, a, ok := strings.Cut(strings.TrimSpace(par), "=")
		if !ok || strings.TrimSpace(de) == "" || strings.TrimSpace(a) == "" {
			continue
		}
		if e.Imagenes == nil {
			e.Imagenes = map[string]string{}
		}
		e.Imagenes[strings.TrimSpace(de)] = strings.TrimSpace(a)
	}
	return e
}

// Alguno says whether any mirror is set up.
func (e Espejos) Alguno() bool {
	return e.NPM != "" || e.Go != "" || e.PIP != "" || e.Maven != "" || len(e.Imagenes) > 0
}

// MavenSettings is where a step's Maven finds the mirror: global settings
// (-gs), so the project's own settings.xml still applies over them.
const MavenSettings = "/tmp/rendimiento-maven-settings.xml"

// Variables are what a test's or task's tools read, by name: npm, pnpm and
// yarn's registry, Go's proxy, pip's and uv's index, and Maven's settings
// (MAVEN_ARGS points to a file the step writes first: Prefijo).
func (e Espejos) Variables() map[string]string {
	v := map[string]string{}
	if e.NPM != "" {
		v["NPM_CONFIG_REGISTRY"] = e.NPM
		v["YARN_NPM_REGISTRY_SERVER"] = e.NPM // yarn 2 and later
		v["YARN_REGISTRY"] = e.NPM            // yarn 1
	}
	if e.Go != "" {
		v["GOPROXY"] = e.Go // its checksums too: Go asks the proxy for sum.golang.org's
	}
	if e.PIP != "" {
		v["PIP_INDEX_URL"] = e.PIP
		v["UV_DEFAULT_INDEX"] = e.PIP
		if u, err := url.Parse(e.PIP); err == nil && u.Scheme == "http" {
			v["PIP_TRUSTED_HOST"] = u.Hostname()
		}
	}
	if e.Maven != "" {
		v["RENDIMIENTO_MAVEN_SETTINGS"] = e.mavenXML()
		v["MAVEN_ARGS"] = "-gs " + MavenSettings
	}
	return v
}

// ArgumentosBuild are the build args a build gets: the same variables (a
// Dockerfile uses one it declares with ARG; Railpack's plan gets them as its
// environment), and Maven's mirror as an address (RENDIMIENTO_MAVEN_MIRROR):
// a Dockerfile has no file to point MAVEN_ARGS at.
func (e Espejos) ArgumentosBuild() map[string]string {
	v := e.Variables()
	delete(v, "RENDIMIENTO_MAVEN_SETTINGS")
	delete(v, "MAVEN_ARGS")
	if e.Maven != "" {
		v["RENDIMIENTO_MAVEN_MIRROR"] = e.Maven
	}
	return v
}

// Prefijo goes before a test's or task's command when Maven has a mirror:
// it writes the settings MAVEN_ARGS points at. "" otherwise.
func (e Espejos) Prefijo() string {
	if e.Maven == "" {
		return ""
	}
	return `printf '%s' "$RENDIMIENTO_MAVEN_SETTINGS" > ` + MavenSettings + `; `
}

// mavenXML is a settings.xml whose one mirror stands in for every
// repository.
func (e Espejos) mavenXML() string {
	return `<settings><mirrors><mirror><id>rendimiento</id><name>rendimiento</name><mirrorOf>*</mirrorOf><url>` +
		xmlEscape(e.Maven) + `</url></mirror></mirrors></settings>`
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// Registros are the registries with an image mirror, sorted.
func (e Espejos) Registros() []string {
	out := make([]string, 0, len(e.Imagenes))
	for r := range e.Imagenes {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}
