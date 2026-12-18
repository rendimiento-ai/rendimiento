package gitops

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Lector is what Leer needs of a forja.
type Lector interface {
	BranchSHA(ctx context.Context, installation int64, repo, branch string) (string, error)
	FileAt(ctx context.Context, installation int64, repo, path, ref string) ([]byte, error)
}

// Estado is what a configuration repository says should run (Git manda,
// encargo 159): the app as base/rendimiento.yaml has it, and the version
// each environment's folder names, read at Commit. A file that cannot be
// used is in Invalidos with why, and left out of the rest: it is reported
// and ignored, never applied in part.
type Estado struct {
	// Commit is production's commit, and in ramas and repos each other
	// environment's after it (see Cabeza).
	Commit string `json:"commit"`
	// Base is base/rendimiento.yaml; nil when it is missing or invalid.
	Base *spec.Spec `json:"-"`
	// Specs are, in ramas and repos, the rendimiento.yaml of each
	// environment that lives elsewhere than production (encargo 160): its
	// own settings are read from there.
	Specs map[string]*spec.Spec `json:"-"`
	// Versiones are ambientes/<ambiente>/version.yaml, by environment.
	Versiones map[string]*Version `json:"versiones"`
	// Terceros are each environment's terceros.yaml (encargo 161), by
	// environment; an environment without one is not there.
	Terceros map[string]*Terceros `json:"-"`
	// TercerosInvalidos are the environments whose terceros.yaml cannot be
	// used: their settings are not applied until it is fixed, so an old
	// image never replaces the one that runs.
	TercerosInvalidos map[string]bool `json:"-"`
	// Invalidos are the files that cannot be used, by their path (with
	// the branch or repository in front when it is not production's).
	Invalidos map[string]string `json:"invalidos,omitempty"`
}

// SpecDe is the spec the environment amb is read from: its own place's
// in ramas and repos, base/rendimiento.yaml otherwise. nil when it cannot
// be used.
func (e *Estado) SpecDe(amb string) *spec.Spec {
	if s, ok := e.Specs[amb]; ok {
		return s
	}
	return e.Base
}

// SpecAmb is the spec the environment amb should run: SpecDe with the
// images of its terceros.yaml (encargo 161). nil when it cannot be used.
func (e *Estado) SpecAmb(amb string) *spec.Spec {
	s := e.SpecDe(amb)
	if s == nil {
		return nil
	}
	if t := e.Terceros[amb]; t != nil {
		out := t.Aplicar(*s)
		return &out
	}
	return s
}

// Archivos are the files of the repository Leer reads, under folder, in
// the form carpetas.
func Archivos(folder, ambiente string) (base, version string) {
	s := Sitio{Forma: "carpetas", Dir: folder}
	return s.Base(), s.Version(ambiente)
}

// Etiqueta names file of place s for a person: the path, with the branch
// (ramas) or repository (repos) in front when s is not production's.
func Etiqueta(g store.AppGitOps, amb, file string) string {
	s := SitioDe(g, amb)
	switch {
	case amb == Ambiente || s.Forma == store.FormaCarpetas:
		return file
	case s.Forma == store.FormaRepos:
		return s.Repo + ":" + file
	}
	return s.Rama + ":" + file
}

var digest = regexp.MustCompile(`@sha256:[0-9a-f]+$`)

// Leer reads the configuration repository of g at the head of its branch:
// the app's spec and the version of each of its environments, production
// last. The environments are the ones base/rendimiento.yaml declares;
// while it cannot be read, the ones of conocidos (the spec that runs). In
// ramas and repos each environment is read from its own branch or
// repository; one whose branch or repository does not exist yet is left
// out, like an environment never written.
func Leer(ctx context.Context, r Lector, installation int64, g store.AppGitOps, app string, conocidos spec.Spec) (*Estado, error) {
	prod := SitioDe(g, Ambiente)
	sha, err := r.BranchSHA(ctx, installation, prod.Repo, prod.Rama)
	if err != nil {
		return nil, err
	}
	e := &Estado{Commit: sha, Specs: map[string]*spec.Spec{}, Versiones: map[string]*Version{}, Invalidos: map[string]string{},
		Terceros: map[string]*Terceros{}, TercerosInvalidos: map[string]bool{}}
	baseFile := prod.Base()
	ambientes := conocidos.EnvironmentNames()
	sp, invalido, err := leerSpec(ctx, r, installation, prod.Repo, baseFile, sha)
	switch {
	case err != nil:
		return nil, err
	case invalido != "":
		e.Invalidos[baseFile] = invalido
	default:
		e.Base = sp
		ambientes = sp.EnvironmentNames()
	}
	for _, amb := range ambientes {
		s := SitioDe(g, amb)
		repo, ref := prod.Repo, sha
		if amb != Ambiente && !s.Mismo(prod) {
			head, err := r.BranchSHA(ctx, installation, s.Repo, s.Rama)
			if forja.IsNotFound(err) {
				// Its branch or repository does not exist yet: like an
				// environment never written.
				e.Commit += " " + amb + ":-"
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", amb, err)
			}
			e.Commit += " " + amb + ":" + head
			repo, ref = s.Repo, head
			own, invalido, err := leerSpec(ctx, r, installation, repo, s.Base(), ref)
			if err != nil {
				return nil, err
			}
			if invalido != "" {
				e.Invalidos[Etiqueta(g, amb, s.Base())] = invalido
			}
			e.Specs[amb] = own // nil when it cannot be used
		}
		// Its third-party images (encargo 161): none when it has no file.
		tf := s.Terceros(amb)
		tdata, err := r.FileAt(ctx, installation, repo, tf, ref)
		switch {
		case forja.IsNotFound(err):
		case err != nil:
			return nil, fmt.Errorf("read %s: %w", tf, err)
		default:
			t, err := LeerTerceros(tdata)
			if err != nil {
				e.Invalidos[Etiqueta(g, amb, tf)] = err.Error()
				e.TercerosInvalidos[amb] = true
			} else {
				e.Terceros[amb] = t
			}
		}
		file := s.Version(amb)
		data, err := r.FileAt(ctx, installation, repo, file, ref)
		if forja.IsNotFound(err) {
			// An environment never written yet (a new one): nothing to do
			// there until a version is promoted or deployed to it.
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		v, err := LeerVersion(data, app)
		if err != nil {
			e.Invalidos[Etiqueta(g, amb, file)] = err.Error()
			continue
		}
		e.Versiones[amb] = v
	}
	if len(e.Invalidos) == 0 {
		e.Invalidos = nil
	}
	return e, nil
}

// leerSpec reads the spec in file at ref: why it cannot be used when it
// cannot (missing or invalid), an error when it cannot be read.
func leerSpec(ctx context.Context, r Lector, installation int64, repo, file, ref string) (*spec.Spec, string, error) {
	data, err := r.FileAt(ctx, installation, repo, file, ref)
	switch {
	case forja.IsNotFound(err):
		return nil, i18n.M("the file is missing"), nil
	case err != nil:
		return nil, "", fmt.Errorf("read %s: %w", file, err)
	}
	s, err := spec.Parse(data)
	if err != nil {
		return nil, err.Error(), nil
	}
	return s, "", nil
}

// LeerVersion reads one version.yaml of app: unknown fields, a missing
// number or an image not pinned by digest make it invalid.
func LeerVersion(data []byte, app string) (*Version, error) {
	var v Version
	if err := yaml.UnmarshalStrict(data, &v); err != nil {
		return nil, err
	}
	switch {
	case v.App != app:
		return nil, fmt.Errorf("%s", i18n.M("app is %q, not %q", v.App, app))
	case v.Numero <= 0:
		return nil, fmt.Errorf("%s", i18n.M("numero is missing"))
	}
	names := make([]string, 0, len(v.Imagenes))
	for n := range v.Imagenes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if !digest.MatchString(v.Imagenes[n]) {
			return nil, fmt.Errorf("%s", i18n.M("the image of %s is not pinned by digest", n))
		}
	}
	return &v, nil
}

// MismoSpec reports whether two specs say the same thing, as each would be
// written to base/rendimiento.yaml and read back.
func MismoSpec(a, b spec.Spec) bool {
	x, errx := yaml.Marshal(a)
	y, erry := yaml.Marshal(b)
	if errx != nil || erry != nil {
		return false
	}
	pa, errx := spec.Parse(x)
	pb, erry := spec.Parse(y)
	if errx != nil || erry != nil {
		return string(x) == string(y)
	}
	x, _ = yaml.Marshal(pa)
	y, _ = yaml.Marshal(pb)
	return string(x) == string(y)
}

// MismasImagenes reports whether two versions run the same images pinned by
// digest. A ready-made image named by its tag (nginx:1.27) is a setting, in
// base/rendimiento.yaml or terceros.yaml, not part of version.yaml.
func MismasImagenes(a, b map[string]string) bool {
	a, b = Fijadas(a), Fijadas(b)
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Fijadas are the images of imgs pinned by digest: what version.yaml holds.
func Fijadas(imgs map[string]string) map[string]string {
	out := make(map[string]string, len(imgs))
	for k, v := range imgs {
		if digest.MatchString(v) {
			out[k] = v
		}
	}
	return out
}

// ConListas is imgs with the ready-made images sp names (a service with
// image:), as a release runs them: a change of settings that changes one
// (Renovate's, in terceros.yaml) runs the new image.
func ConListas(imgs map[string]string, sp spec.Spec) map[string]string {
	out := make(map[string]string, len(imgs))
	for k, v := range imgs {
		out[k] = v
	}
	for _, svc := range sp.Services {
		if svc.Image != "" {
			out[svc.Name] = svc.Image
		}
	}
	return out
}
