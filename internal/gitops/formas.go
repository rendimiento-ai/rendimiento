package gitops

// Other forms of the configuration repository (encargo 160, GitOps 4/7).
// The recommended form is the one this package always wrote: one branch, a
// folder per environment (carpetas). An app can also keep one branch per
// environment (ramas) or one repository per environment (repos); each
// branch or repository then holds that environment's files at its root
// (or under the folder):
//
//	README.md
//	rendimiento.yaml   the app, with the environment's own settings
//	version.yaml       which version runs there
//	destino.yaml       where it runs
//
// Promoting is opening a pull request: in carpetas and repos one that
// copies version.yaml, in ramas one from one branch to the next, which
// takes along every line the branches differ in, not only version.yaml.
// DesvioRamas shows those lines before anyone merges.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Sitio is where one environment's files live: a repository, its branch,
// and the folder in it.
type Sitio struct {
	Forma string `json:"forma"`
	Repo  string `json:"repo"`
	Rama  string `json:"rama"`
	Dir   string `json:"dir,omitempty"`
}

// FormaDe is the form of g, carpetas when it has none.
func FormaDe(g store.AppGitOps) string {
	switch g.Forma {
	case store.FormaRamas, store.FormaRepos:
		return g.Forma
	}
	return store.FormaCarpetas
}

// SitioDe is where the environment amb of g lives. Production always lives
// on g's repository and branch. In ramas another environment lives on the
// branch named after it, in repos in the repository <repo>-<environment>
// on g's branch, unless g.Lugares says otherwise.
func SitioDe(g store.AppGitOps, amb string) Sitio {
	s := Sitio{Forma: FormaDe(g), Repo: g.Repo, Rama: g.Branch, Dir: g.Folder}
	if s.Forma == store.FormaCarpetas || amb == Ambiente {
		return s
	}
	l := g.Lugares[amb]
	switch s.Forma {
	case store.FormaRamas:
		s.Rama = amb
	case store.FormaRepos:
		s.Repo = g.Repo + "-" + amb
		if l.Repo != "" {
			s.Repo = l.Repo
		}
	}
	if l.Rama != "" {
		s.Rama = l.Rama
	}
	return s
}

// Base is the file with the app's spec in this place.
func (s Sitio) Base() string {
	if s.Forma == store.FormaCarpetas || s.Forma == "" {
		return path.Join(s.Dir, "base/rendimiento.yaml")
	}
	return path.Join(s.Dir, "rendimiento.yaml")
}

// Version is the version.yaml of the environment amb in this place.
func (s Sitio) Version(amb string) string {
	if s.Forma == store.FormaCarpetas || s.Forma == "" {
		return path.Join(s.Dir, "ambientes", amb, "version.yaml")
	}
	return path.Join(s.Dir, "version.yaml")
}

// Destino is the destino.yaml of the environment amb in this place.
func (s Sitio) Destino(amb string) string {
	if s.Forma == store.FormaCarpetas || s.Forma == "" {
		return path.Join(s.Dir, "ambientes", amb, "destino.yaml")
	}
	return path.Join(s.Dir, "destino.yaml")
}

// Mismo reports whether two places are the same branch of the same
// repository.
func (s Sitio) Mismo(o Sitio) bool {
	return strings.EqualFold(s.Repo, o.Repo) && s.Rama == o.Rama
}

// UsaRepo reports whether repo is one of the repositories of g: a push to
// it may change what g says should run.
func UsaRepo(g store.AppGitOps, repo string) bool {
	if g.Repo == "" {
		return false
	}
	if strings.EqualFold(repo, g.Repo) {
		return true
	}
	if FormaDe(g) != store.FormaRepos {
		return false
	}
	for _, l := range g.Lugares {
		if l.Repo != "" && strings.EqualFold(repo, l.Repo) {
			return true
		}
	}
	return len(repo) > len(g.Repo)+1 && strings.EqualFold(repo[:len(g.Repo)+1], g.Repo+"-")
}

// FilesEn are the files a version writes in production's place s.
// In carpetas they are Files'; in ramas and repos the place holds only
// production: its rendimiento.yaml, version.yaml and destino.yaml.
func FilesEn(app string, rel *store.Release, destino Destino, s Sitio) (map[string][]byte, error) {
	if s.Forma == store.FormaCarpetas || s.Forma == "" {
		return Files(app, rel, destino, s.Dir)
	}
	imgs := Fijadas(rel.Images) // a ready-made image by its tag is a setting, not a pin
	return filesSitio(app, Ambiente, rel.Spec, Version{
		App: app, Numero: rel.Number, Commit: rel.SHA, Imagenes: imgs,
		Desplegada: rel.CreatedAt.UTC(), Verificacion: rel.VerifyStatus, RegresoA: rel.RollbackOf, PromovidaDe: rel.PromovidaDe,
	}, destino, s)
}

// EnvironmentFilesEn are the files a version writes when it reaches an
// environment before production, in that environment's place s. In ramas
// and repos the place also gets the app's spec as the version has it, so
// the environment's own settings are read from there.
func EnvironmentFilesEn(app string, v *store.EnvironmentVersion, destino Destino, s Sitio) (map[string][]byte, error) {
	if s.Forma == store.FormaCarpetas || s.Forma == "" {
		return EnvironmentFiles(app, v, destino, s.Dir)
	}
	imgs := Fijadas(v.Images) // a ready-made image by its tag is a setting, not a pin
	return filesSitio(app, v.Ambiente, v.Spec, Version{
		App: app, Numero: v.Number, Commit: v.SHA, Imagenes: imgs, Desplegada: v.CreatedAt.UTC(), PromovidaDe: v.PromovidaDe,
	}, destino, s)
}

func filesSitio(app, amb string, sp spec.Spec, v Version, destino Destino, s Sitio) (map[string][]byte, error) {
	sb, err := yaml.Marshal(sp)
	if err != nil {
		return nil, fmt.Errorf("spec: %w", err)
	}
	ver, err := yaml.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("version: %w", err)
	}
	dest, err := yaml.Marshal(destino)
	if err != nil {
		return nil, fmt.Errorf("destino: %w", err)
	}
	files := map[string][]byte{
		path.Join(s.Dir, Readme): []byte(readmeSitio(app, amb, s.Forma)),
		s.Base():                 append([]byte(head), sb...),
		s.Version(amb):           append([]byte(head), ver...),
		s.Destino(amb):           append([]byte(head), dest...),
	}
	terc, err := tercerosFile(TercerosDe(sp))
	if err != nil {
		return nil, err
	}
	if terc != nil {
		files[s.Terceros(amb)] = terc
	}
	return files, nil
}

func readmeSitio(app, amb, forma string) string {
	donde := "una rama por ambiente: esta rama es la de " + amb
	promover := "Promover una versión es una solicitud de la rama de un ambiente a la del siguiente. Se lleva todas las líneas en que difieren las ramas, no solo `version.yaml`: rendimiento muestra esas líneas antes de integrar."
	if forma == store.FormaRepos {
		donde = "un repositorio por ambiente: este es el de " + amb
		promover = "Promover una versión es una solicitud en el repositorio del siguiente ambiente que copia `version.yaml`."
	}
	return "# " + app + " · " + amb + "\n\n" +
		"La configuración de " + app + ", escrita por rendimiento, en la forma " + donde + ".\n\n" +
		"- `rendimiento.yaml`: la aplicación, con los ajustes propios de este ambiente.\n" +
		"- `version.yaml`: qué versión corre aquí (número, commit e imágenes por digest).\n" +
		"- `destino.yaml`: dónde corre.\n" +
		"- `terceros.yaml`: las imágenes que rendimiento no construye (postgres, por ejemplo), cuando las hay.\n\n" +
		promover + "\n\n" +
		"En modo Espejo lo que corre lo decide rendimiento: un cambio aquí no se aplica. En modo Git manda lo integrado aquí es lo que corre.\n"
}

// Lugar names an environment and where it lives, for a setting.
type Lugar = store.LugarGitOps

var ambienteName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// Errors of a form that cannot be kept.
var (
	ErrForma        = errors.New(i18n.M("the form must be carpetas, ramas or repos"))
	ErrLugar        = errors.New(i18n.M("an environment's place names an environment that is not valid"))
	ErrLugarRepo    = errors.New(i18n.M("an environment's repository must be owner/name, and not the app's own"))
	ErrRamaRepetida = errors.New(i18n.M("two environments cannot live on the same branch of the same repository"))
)

// CleanForma checks a form and where each environment lives, and returns
// them tidied: places without anything set left out, none at all in
// carpetas, and production never (it lives on the setting's repository and
// branch).
func CleanForma(appRepo, repo, branch, forma string, lugares map[string]Lugar) (string, map[string]Lugar, error) {
	forma = strings.TrimSpace(forma)
	if forma == "" {
		forma = store.FormaCarpetas
	}
	switch forma {
	case store.FormaCarpetas, store.FormaRamas, store.FormaRepos:
	default:
		return "", nil, ErrForma
	}
	out := map[string]Lugar{}
	if forma == store.FormaCarpetas {
		return forma, out, nil
	}
	names := make([]string, 0, len(lugares))
	for amb := range lugares {
		names = append(names, amb)
	}
	sort.Strings(names)
	for _, amb := range names {
		l := lugares[amb]
		amb = strings.TrimSpace(amb)
		if !ambienteName.MatchString(amb) {
			return "", nil, ErrLugar
		}
		l.Repo = strings.TrimSuffix(strings.TrimSpace(l.Repo), ".git")
		l.Rama = strings.TrimSpace(l.Rama)
		if forma == store.FormaRamas {
			l.Repo = ""
		}
		if amb == Ambiente || (l.Repo == "" && l.Rama == "") {
			continue
		}
		if l.Repo != "" && (!repoName.MatchString(l.Repo) || strings.Contains(l.Repo, "..") || strings.EqualFold(l.Repo, appRepo)) {
			return "", nil, ErrLugarRepo
		}
		if l.Rama != "" && (!branchName.MatchString(l.Rama) || strings.Contains(l.Rama, "..") || strings.HasPrefix(l.Rama, "/") || strings.HasSuffix(l.Rama, "/")) {
			return "", nil, ErrBranch
		}
		out[amb] = l
	}
	// No environment may share production's place, or another's: a write
	// to one would be the other's.
	g := store.AppGitOps{Repo: repo, Branch: branch, Forma: forma, Lugares: out}
	seen := []Sitio{SitioDe(g, Ambiente)}
	for _, amb := range names {
		if _, ok := out[amb]; !ok {
			continue
		}
		s := SitioDe(g, amb)
		for _, o := range seen {
			if s.Mismo(o) {
				return "", nil, ErrRamaRepetida
			}
		}
		seen = append(seen, s)
	}
	return forma, out, nil
}

// Cabezas is what Cabeza needs of a forja.
type Cabezas interface {
	BranchSHA(ctx context.Context, installation int64, repo, branch string) (string, error)
}

// Cabeza is the commit Leer would read for g: production's head, and in
// ramas and repos each other environment's after it. It changes whenever
// any of them does, so the loop that reads the repository can skip a read
// when it has not.
func Cabeza(ctx context.Context, r Cabezas, installation int64, g store.AppGitOps, ambientes []string) (string, error) {
	prod := SitioDe(g, Ambiente)
	sha, err := r.BranchSHA(ctx, installation, prod.Repo, prod.Rama)
	if err != nil {
		return "", err
	}
	if FormaDe(g) == store.FormaCarpetas {
		return sha, nil
	}
	for _, amb := range ambientes {
		if amb == Ambiente {
			continue
		}
		s := SitioDe(g, amb)
		other, err := r.BranchSHA(ctx, installation, s.Repo, s.Rama)
		switch {
		case forja.IsNotFound(err):
			other = "-"
		case err != nil:
			return "", fmt.Errorf("%s: %w", amb, err)
		}
		sha += " " + amb + ":" + other
	}
	return sha, nil
}
