package gitops

// Third-party images by environment (encargo 161, GitOps 5/7). Each
// environment's folder (or, in ramas and repos, its place) has a
// terceros.yaml with the images rendimiento does not build: those of the
// services that run a ready-made image, and the postgres and redis the app
// needs.
//
//	# Escrito por rendimiento ...
//	servicios:
//	  proxy: nginx:1.27
//	necesidades:
//	  postgres: postgres:17-alpine
//
// The file is per environment so that an update can reach one environment
// before the next: Renovate opens its pull request against the first
// environment's file, and production gets it when the version is promoted.
// The images rendimiento builds are never here: they are in version.yaml,
// by digest, and move only by promotion.

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// TercerosArchivo is the file's name, in each environment's folder.
const TercerosArchivo = "terceros.yaml"

// Terceros is terceros.yaml: by service, the ready-made image it runs, and
// by need (postgres, redis), the image rendimiento runs for it.
type Terceros struct {
	Servicios   map[string]string `json:"servicios,omitempty"`
	Necesidades map[string]string `json:"necesidades,omitempty"`
}

// Vacio reports whether the app runs no third-party image.
func (t Terceros) Vacio() bool { return len(t.Servicios) == 0 && len(t.Necesidades) == 0 }

// Terceros is the terceros.yaml of the environment amb in this place.
func (s Sitio) Terceros(amb string) string {
	if s.Forma == store.FormaCarpetas || s.Forma == "" {
		return path.Join(s.Dir, "ambientes", amb, TercerosArchivo)
	}
	return path.Join(s.Dir, TercerosArchivo)
}

// TercerosDe are the third-party images sp runs.
func TercerosDe(sp spec.Spec) Terceros {
	t := Terceros{Servicios: map[string]string{}, Necesidades: map[string]string{}}
	for _, svc := range sp.Services {
		if svc.Image != "" {
			t.Servicios[svc.Name] = svc.Image
		}
	}
	if sp.Needs(spec.NeedPostgres) {
		v := "17"
		if sp.Postgres != nil && sp.Postgres.Version != "" {
			v = sp.Postgres.Version
		}
		t.Necesidades[spec.NeedPostgres] = spec.NeedPostgres + ":" + v + "-alpine"
	}
	if sp.Needs(spec.NeedRedis) {
		v := "7"
		if sp.Redis != nil && sp.Redis.Version != "" {
			v = sp.Redis.Version
		}
		t.Necesidades[spec.NeedRedis] = spec.NeedRedis + ":" + v + "-alpine"
	}
	if len(t.Servicios) == 0 {
		t.Servicios = nil
	}
	if len(t.Necesidades) == 0 {
		t.Necesidades = nil
	}
	return t
}

// Imagenes are every image of t, sorted, without repeats.
func (t Terceros) Imagenes() []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range []map[string]string{t.Servicios, t.Necesidades} {
		for _, img := range m {
			if !seen[img] {
				seen[img] = true
				out = append(out, img)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Dependencias are the names Renovate gives t's images (the image without
// its tag), sorted: a retention of one of them belongs to this repository.
func (t Terceros) Dependencias() []string {
	seen := map[string]bool{}
	var out []string
	for _, img := range t.Imagenes() {
		if name := ImagenNombre(img); name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ImagenNombre is an image's name without its tag or digest
// (registry.example.lan:5000/web:1.2 is registry.example.lan:5000/web).
func ImagenNombre(img string) string {
	img, _, _ = strings.Cut(img, "@")
	if i := strings.LastIndex(img, ":"); i > strings.LastIndex(img, "/") {
		img = img[:i]
	}
	return img
}

var (
	imagenValida = regexp.MustCompile(`^[a-z0-9][a-z0-9._/:-]*(@sha256:[0-9a-f]{64})?$`)
	versionNec   = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
)

// LeerTerceros reads a terceros.yaml: unknown fields, an image that is not
// one, or a need that is not postgres:<version>-alpine (redis alike) make
// it invalid.
func LeerTerceros(data []byte) (*Terceros, error) {
	var t Terceros
	if err := yaml.UnmarshalStrict(data, &t); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(t.Servicios))
	for n := range t.Servicios {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if img := t.Servicios[n]; !imagenValida.MatchString(img) {
			return nil, fmt.Errorf("%s", i18n.M("the image of %s is not a valid image", n))
		}
	}
	for n, img := range t.Necesidades {
		if _, err := versionNecesidad(n, img); err != nil {
			return nil, err
		}
	}
	return &t, nil
}

// versionNecesidad is the version of a need's image: 17 of
// postgres:17-alpine.
func versionNecesidad(need, img string) (string, error) {
	if need != spec.NeedPostgres && need != spec.NeedRedis {
		return "", fmt.Errorf("%s", i18n.M("%s is not a need rendimiento runs (postgres or redis)", need))
	}
	v, ok := strings.CutPrefix(img, need+":")
	if ok {
		v, ok = strings.CutSuffix(v, "-alpine")
	}
	if !ok || !versionNec.MatchString(v) {
		return "", fmt.Errorf("%s", i18n.M("the image of %s must be %s:<version>-alpine", need, need))
	}
	return v, nil
}

// Aplicar is sp with t's images: each service t names that runs a
// ready-made image runs t's, and postgres and redis take t's version. A
// service or need sp does not have is left out: terceros.yaml only changes
// images, it never adds what runs. sp itself is not changed.
func (t Terceros) Aplicar(sp spec.Spec) spec.Spec {
	out := sp
	if len(t.Servicios) > 0 {
		out.Services = append([]spec.Service(nil), sp.Services...)
		for i, svc := range out.Services {
			if img, ok := t.Servicios[svc.Name]; ok && svc.Image != "" {
				out.Services[i].Image = img
			}
		}
	}
	if img, ok := t.Necesidades[spec.NeedPostgres]; ok && sp.Needs(spec.NeedPostgres) {
		if v, err := versionNecesidad(spec.NeedPostgres, img); err == nil {
			o := spec.PostgresOptions{}
			if sp.Postgres != nil {
				o = *sp.Postgres
			}
			if o.Version != v && !(o.Version == "" && v == "17") {
				o.Version = v
				out.Postgres = &o
			}
		}
	}
	if img, ok := t.Necesidades[spec.NeedRedis]; ok && sp.Needs(spec.NeedRedis) {
		if v, err := versionNecesidad(spec.NeedRedis, img); err == nil {
			o := spec.RedisOptions{}
			if sp.Redis != nil {
				o = *sp.Redis
			}
			if o.Version != v && !(o.Version == "" && v == "7") {
				o.Version = v
				out.Redis = &o
			}
		}
	}
	return out
}

// tercerosFile is terceros.yaml with t, or nil when the app runs no
// third-party image (there is nothing for the file to say).
func tercerosFile(t Terceros) ([]byte, error) {
	if t.Vacio() {
		return nil, nil
	}
	b, err := yaml.Marshal(t)
	if err != nil {
		return nil, fmt.Errorf("terceros: %w", err)
	}
	return append([]byte(head+headTerceros), b...), nil
}

const headTerceros = "# Las imágenes que rendimiento no construye, en este ambiente. Renovate las actualiza\n# en el primer ambiente; las demás las reciben al promover.\n"

// ArchivoTerceros is terceros.yaml with sp's third-party images, as an app
// in Git manda keeps it; nil when sp runs none.
func ArchivoTerceros(sp spec.Spec) ([]byte, error) {
	b, err := tercerosFile(TercerosDe(sp))
	if b == nil || err != nil {
		return b, err
	}
	return GitManda(map[string][]byte{TercerosArchivo: b})[TercerosArchivo], nil
}
