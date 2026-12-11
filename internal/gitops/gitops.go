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
//
// Later encargos add environments, promotion and the mode where git decides.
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
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Readme is the file that says what the repository is. Espejo writes it
// only when the repository has none, so one a person wrote stays.
const Readme = "README.md"

// Ambiente is the only environment an app has for now.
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
}

// Destino is ambientes/<ambiente>/destino.yaml: where the environment runs.
type Destino struct {
	// Tipo: kubernetes, local (containers on a computer) or ninguno.
	Tipo string `json:"tipo"`
	// Namespace is where its objects are, on Kubernetes.
	Namespace string `json:"namespace,omitempty"`
}

// Files are the files a version writes, by their path in the repository
// (under folder, when there is one).
func Files(app string, rel *store.Release, destino Destino, folder string) (map[string][]byte, error) {
	spec, err := yaml.Marshal(rel.Spec)
	if err != nil {
		return nil, fmt.Errorf("spec: %w", err)
	}
	imgs := rel.Images
	if imgs == nil {
		imgs = map[string]string{}
	}
	ver, err := yaml.Marshal(Version{
		App: app, Numero: rel.Number, Commit: rel.SHA, Imagenes: imgs,
		Desplegada: rel.CreatedAt.UTC(), Verificacion: rel.VerifyStatus, RegresoA: rel.RollbackOf,
	})
	if err != nil {
		return nil, fmt.Errorf("version: %w", err)
	}
	dest, err := yaml.Marshal(destino)
	if err != nil {
		return nil, fmt.Errorf("destino: %w", err)
	}
	head := "# Escrito por rendimiento (modo Espejo). Lo que corre lo decide rendimiento;\n# este archivo es su registro. Los cambios aquí no se aplican.\n"
	files := map[string][]byte{
		Readme:                  []byte(readme(app)),
		"base/rendimiento.yaml": append([]byte(head), spec...),
		"ambientes/" + Ambiente + "/version.yaml": append([]byte(head), ver...),
		"ambientes/" + Ambiente + "/destino.yaml": append([]byte(head), dest...),
	}
	if folder == "" {
		return files, nil
	}
	out := make(map[string][]byte, len(files))
	for p, b := range files {
		out[path.Join(folder, p)] = b
	}
	return out, nil
}

func readme(app string) string {
	return "# " + app + "\n\n" +
		"La configuración de " + app + ", escrita por rendimiento en modo Espejo con cada versión que despliega.\n\n" +
		"- `base/rendimiento.yaml`: la aplicación tal como se desplegó.\n" +
		"- `ambientes/" + Ambiente + "/version.yaml`: qué versión corre ahí (número, commit e imágenes por digest).\n" +
		"- `ambientes/" + Ambiente + "/destino.yaml`: dónde corre.\n\n" +
		"En modo Espejo lo que corre lo decide rendimiento: un cambio aquí no se aplica. Sirve para ver el historial, comparar versiones y saber qué restaurar.\n"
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
	ErrMode         = errors.New(i18n.M("the mode must be apagado or espejo"))
	ErrRepoRequired = errors.New(i18n.M("Espejo needs a configuration repository"))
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
	case store.GitOpsApagado, store.GitOpsEspejo:
	default:
		return "", "", "", "", ErrMode
	}
	if repo == "" {
		if mode == store.GitOpsEspejo {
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
	sha := rel.SHA
	if len(sha) > 7 {
		sha = sha[:7]
	}
	m := fmt.Sprintf("%s #%d en %s", app, rel.Number, Ambiente)
	if sha != "" {
		m += " (" + sha + ")"
	}
	return m
}
