package gitops

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"

	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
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
	Commit string `json:"commit"`
	// Base is base/rendimiento.yaml; nil when it is missing or invalid.
	Base *spec.Spec `json:"-"`
	// Versiones are ambientes/<ambiente>/version.yaml, by environment.
	Versiones map[string]*Version `json:"versiones"`
	// Invalidos are the files that cannot be used, by their path.
	Invalidos map[string]string `json:"invalidos,omitempty"`
}

// Archivos are the files of the repository Leer reads, under folder.
func Archivos(folder, ambiente string) (base, version string) {
	return path.Join(folder, "base/rendimiento.yaml"), path.Join(folder, "ambientes", ambiente, "version.yaml")
}

var digest = regexp.MustCompile(`@sha256:[0-9a-f]+$`)

// Leer reads the configuration repository at the head of branch: the app's
// spec and the version of each of its environments, production last. The
// environments are the ones base/rendimiento.yaml declares; while it cannot
// be read, the ones of conocidos (the spec that runs).
func Leer(ctx context.Context, r Lector, installation int64, repo, branch, folder, app string, conocidos spec.Spec) (*Estado, error) {
	sha, err := r.BranchSHA(ctx, installation, repo, branch)
	if err != nil {
		return nil, err
	}
	e := &Estado{Commit: sha, Versiones: map[string]*Version{}, Invalidos: map[string]string{}}
	baseFile, _ := Archivos(folder, Ambiente)
	ambientes := conocidos.EnvironmentNames()
	switch data, err := r.FileAt(ctx, installation, repo, baseFile, sha); {
	case forja.IsNotFound(err):
		e.Invalidos[baseFile] = i18n.M("the file is missing")
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", baseFile, err)
	default:
		s, err := spec.Parse(data)
		if err != nil {
			e.Invalidos[baseFile] = err.Error()
			break
		}
		e.Base = s
		ambientes = s.EnvironmentNames()
	}
	for _, amb := range ambientes {
		_, file := Archivos(folder, amb)
		data, err := r.FileAt(ctx, installation, repo, file, sha)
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
			e.Invalidos[file] = err.Error()
			continue
		}
		e.Versiones[amb] = v
	}
	if len(e.Invalidos) == 0 {
		e.Invalidos = nil
	}
	return e, nil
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

// MismasImagenes reports whether two versions run the same images.
func MismasImagenes(a, b map[string]string) bool {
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
