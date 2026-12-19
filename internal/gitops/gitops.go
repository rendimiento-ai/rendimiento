// Package gitops writes an app's configuration to a git repository of its
// own (encargo 157, GitOps 1/7). In Espejo mode rendimiento writes each
// version it deploys there, as a record anyone can read, compare and
// restore from; the cluster still follows rendimiento, not the repository.
//
// The layout is the one recommended for configuration repositories: one
// branch, a folder per environment.
//
//	README.md
//	base/rendimiento.yaml            the app as it was deployed (its spec)
//	ambientes/produccion/version.yaml  which version runs there
//	ambientes/produccion/destino.yaml  where it runs
//	ambientes/produccion/terceros.yaml the images rendimiento does not
//	                                  build (encargo 161), when there are
//	ambientes/pruebas/...             each environment before production
//	                                  (encargo 158), the same two files
//
// Promoting a version from one environment to the next is copying its
// version.yaml. In mode Git (Git manda, encargo 159) the repository
// decides what runs: Leer reads it back.
package gitops

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Readme is the file that says what the repository is. Espejo writes it
// only when the repository has none, so one a person wrote stays.
const Readme = "README.md"

// Ambiente is production's folder; an app's environments before it
// (encargo 158) each have one by its name.
const Ambiente = "produccion"

// Version is ambientes/<ambiente>/version.yaml: which version runs in an
// environment. Promoting (encargo 158) is copying this file.
type Version struct {
	App    string `json:"app"`
	Numero int64  `json:"numero"`
	Commit string `json:"commit"`
	// Imagenes are the images by digest, by service or build.
	Imagenes map[string]string `json:"imagenes"`
	// Desplegada is when the version was made.
	Desplegada time.Time `json:"desplegada"`
	// Verificacion is how its verification went (passed, skipped,
	// failed-kept).
	Verificacion string `json:"verificacion,omitempty"`
	// RegresoA is the version this one rolled back to, when it is a
	// rollback.
	RegresoA *int64 `json:"regresoA,omitempty"`
	// PromovidaDe is the environment it was promoted from (encargo 158).
	PromovidaDe string `json:"promovidaDe,omitempty"`
}

// Destino is ambientes/<ambiente>/destino.yaml: where the environment runs.
type Destino struct {
	// Tipo: kubernetes, local (containers on a computer), servidor (a
	// server of one's own, over SSH) or ninguno.
	Tipo string `json:"tipo"`
	// Namespace is where its objects are, on Kubernetes.
	Namespace string `json:"namespace,omitempty"`
	// Servidor is the server it runs on, when Tipo is servidor: its name
	// on the Environment page (encargo 163).
	Servidor string `json:"servidor,omitempty"`
}

// Files are the files a version writes, by their path in the repository
// (under folder, when there is one).
func Files(app string, rel *store.Release, destino Destino, folder string) (map[string][]byte, error) {
	spec, err := yaml.Marshal(rel.Spec)
	if err != nil {
		return nil, fmt.Errorf("spec: %w", err)
	}
	imgs := Fijadas(rel.Images) // a ready-made image by its tag is a setting, not a pin
	files, err := environmentFiles(Ambiente, rel.Spec, Version{
		App: app, Numero: rel.Number, Commit: rel.SHA, Imagenes: imgs,
		Desplegada: rel.CreatedAt.UTC(), Verificacion: rel.VerifyStatus, RegresoA: rel.RollbackOf, PromovidaDe: rel.PromovidaDe,
	}, destino)
	if err != nil {
		return nil, err
	}
	files[Readme] = []byte(readme(app))
	files["base/rendimiento.yaml"] = append([]byte(head), spec...)
	return inFolder(files, folder), nil
}

// EnvironmentFiles are the files a version writes when it reaches an
// environment before production (encargo 158): that environment's
// version.yaml and destino.yaml, and terceros.yaml when it runs third-party
// images. base/rendimiento.yaml stays production's.
func EnvironmentFiles(app string, v *store.EnvironmentVersion, destino Destino, folder string) (map[string][]byte, error) {
	imgs := Fijadas(v.Images) // a ready-made image by its tag is a setting, not a pin
	files, err := environmentFiles(v.Ambiente, v.Spec, Version{
		App: app, Numero: v.Number, Commit: v.SHA, Imagenes: imgs, Desplegada: v.CreatedAt.UTC(), PromovidaDe: v.PromovidaDe,
	}, destino)
	if err != nil {
		return nil, err
	}
	return inFolder(files, folder), nil
}

const head = "# Escrito por rendimiento (modo Espejo). Lo que corre lo decide rendimiento;\n# este archivo es su registro. Los cambios aquí no se aplican.\n"

func environmentFiles(ambiente string, sp spec.Spec, v Version, destino Destino) (map[string][]byte, error) {
	ver, err := yaml.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("version: %w", err)
	}
	dest, err := yaml.Marshal(destino)
	if err != nil {
		return nil, fmt.Errorf("destino: %w", err)
	}
	files := map[string][]byte{
		"ambientes/" + ambiente + "/version.yaml": append([]byte(head), ver...),
		"ambientes/" + ambiente + "/destino.yaml": append([]byte(head), dest...),
	}
	// Its third-party images (encargo 161), when it runs any.
	terc, err := tercerosFile(TercerosDe(sp))
	if err != nil {
		return nil, err
	}
	if terc != nil {
		files["ambientes/"+ambiente+"/"+TercerosArchivo] = terc
	}
	return files, nil
}

func inFolder(files map[string][]byte, folder string) map[string][]byte {
	if folder == "" {
		return files
	}
	out := make(map[string][]byte, len(files))
	for p, b := range files {
		out[path.Join(folder, p)] = b
	}
	return out
}

func readme(app string) string {
	return "# " + app + "\n\n" +
		"La configuración de " + app + ", escrita por rendimiento en modo Espejo con cada versión que despliega.\n\n" +
		"- `base/rendimiento.yaml`: la aplicación tal como se desplegó.\n" +
		"- `ambientes/" + Ambiente + "/version.yaml`: qué versión corre ahí (número, commit e imágenes por digest).\n" +
		"- `ambientes/" + Ambiente + "/destino.yaml`: dónde corre.\n" +
		"- `ambientes/" + Ambiente + "/terceros.yaml`: las imágenes que rendimiento no construye (postgres, por ejemplo), cuando las hay.\n" +
		"- `ambientes/<otro>/`: lo mismo para cada ambiente antes de producción (pruebas, por ejemplo). Promover una versión es copiar su `version.yaml` al siguiente.\n\n" +
		"En modo Espejo lo que corre lo decide rendimiento: un cambio aquí no se aplica. Sirve para ver el historial, comparar versiones y saber qué restaurar.\n\n" +
		"En modo Git manda lo integrado aquí es lo que corre: copiar un `version.yaml` de un ambiente al siguiente promueve esa versión, poner un número anterior en producción la revierte, y un cambio a `base/rendimiento.yaml` despliega la misma versión con esos ajustes.\n"
}

var (
	repoName   = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`)
	branchName = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	folderName = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

// Errors of a setting that cannot be kept.
var (
	ErrRepo         = errors.New(i18n.M("the configuration repository must be owner/name"))
	ErrOwnRepo      = errors.New(i18n.M("the configuration repository must not be the app's own: a write there would start its pipeline"))
	ErrAppRepo      = errors.New(i18n.M("the configuration repository is another app's: a write there would start its pipeline"))
	ErrBranch       = errors.New(i18n.M("that is not a valid branch name"))
	ErrFolder       = errors.New(i18n.M("the folder must be a path inside the repository, without .."))
	ErrMode         = errors.New(i18n.M("the mode must be apagado, espejo or git"))
	ErrRepoRequired = errors.New(i18n.M("Espejo and Git manda need a configuration repository"))
)

// Clean checks a setting and returns it tidied: no spaces around, no
// slashes at a folder's ends, main when no branch is given.
func Clean(appRepo, mode, repo, branch, folder string) (string, string, string, string, error) {
	mode, repo, branch = strings.TrimSpace(mode), strings.TrimSpace(repo), strings.TrimSpace(branch)
	folder = strings.Trim(strings.TrimSpace(folder), "/")
	repo = strings.TrimSuffix(repo, ".git")
	if branch == "" {
		branch = "main"
	}
	switch mode {
	case store.GitOpsApagado, store.GitOpsEspejo, store.GitOpsGit:
	default:
		return "", "", "", "", ErrMode
	}
	if repo == "" {
		if mode == store.GitOpsEspejo || mode == store.GitOpsGit {
			return "", "", "", "", ErrRepoRequired
		}
	} else if !repoName.MatchString(repo) || strings.Contains(repo, "..") {
		return "", "", "", "", ErrRepo
	}
	if repo != "" && strings.EqualFold(repo, appRepo) {
		return "", "", "", "", ErrOwnRepo
	}
	if !branchName.MatchString(branch) || strings.Contains(branch, "..") || strings.HasPrefix(branch, "/") || strings.HasSuffix(branch, "/") {
		return "", "", "", "", ErrBranch
	}
	if folder != "" {
		for _, part := range strings.Split(folder, "/") {
			if part == ".." || part == "." {
				return "", "", "", "", ErrFolder
			}
		}
		if !folderName.MatchString(folder) {
			return "", "", "", "", ErrFolder
		}
	}
	return mode, repo, branch, folder, nil
}

// Repo is what Mirror needs of a forja.
type Repo interface {
	FileAt(ctx context.Context, installation int64, repo, path, ref string) ([]byte, error)
	CommitFiles(ctx context.Context, installation int64, repo, branch, message string, files map[string][]byte, remove []string) (string, error)
}

// Mirror writes the files that differ from what the branch has, in one
// commit, and returns its SHA ("" when every file was already the same).
// A README the branch already has is left as it is. An empty repository
// is fine: the forja makes its first commit.
func Mirror(ctx context.Context, r Repo, installation int64, repo, branch, message string, files map[string][]byte) (string, error) {
	changed := map[string][]byte{}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		have, err := r.FileAt(ctx, installation, repo, p, branch)
		switch {
		case forja.IsNotFound(err):
		case err != nil:
			return "", fmt.Errorf("read %s: %w", p, err)
		case string(have) == string(files[p]):
			continue
		case path.Base(p) == Readme:
			// A README the repository already has is the team's: Espejo
			// writes its own only where there is none.
			continue
		}
		changed[p] = files[p]
	}
	if len(changed) == 0 {
		return "", nil
	}
	sha, err := r.CommitFiles(ctx, installation, repo, branch, message, changed, nil)
	if err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	return sha, nil
}

// Message is the commit message of a version.
func Message(app string, rel *store.Release) string {
	return message(app, rel.Number, Ambiente, rel.SHA, rel.PromovidaDe)
}

// EnvironmentMessage is the commit message of a version reaching an
// environment before production.
func EnvironmentMessage(app string, v *store.EnvironmentVersion) string {
	return message(app, v.Number, v.Ambiente, v.SHA, v.PromovidaDe)
}

func message(app string, number int64, ambiente, sha, from string) string {
	if len(sha) > 7 {
		sha = sha[:7]
	}
	m := fmt.Sprintf("%s #%d en %s", app, number, ambiente)
	if from != "" {
		m = fmt.Sprintf("%s: #%d promovida de %s a %s", app, number, from, ambiente)
	}
	if sha != "" {
		m += " (" + sha + ")"
	}
	return m
}

const headGit = "# Escrito por rendimiento (modo Git manda). Lo que está en la rama principal es lo que corre:\n# un cambio aquí se aplica. Rendimiento también escribe aquí cada cambio que se hace desde la plataforma.\n"

// GitManda marks files written for an app in Git manda mode (encargo 159):
// their first lines say that a change there is applied, not that it is
// only a record.
func GitManda(files map[string][]byte) map[string][]byte {
	for p, b := range files {
		if s := string(b); strings.HasPrefix(s, head) {
			files[p] = []byte(headGit + strings.TrimPrefix(s, head))
		}
	}
	return files
}

// BaseGitManda is base/rendimiento.yaml with sp, as an app in Git manda
// mode keeps it (the «Save to git» pull request, encargo 159).
func BaseGitManda(sp spec.Spec) ([]byte, error) {
	b, err := yaml.Marshal(sp)
	if err != nil {
		return nil, fmt.Errorf("spec: %w", err)
	}
	return append([]byte(headGit), b...), nil
}
