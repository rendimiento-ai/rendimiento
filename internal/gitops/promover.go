package gitops

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Promotor is what Promover needs of a forja.
type Promotor interface {
	Lector
	OpenPR(ctx context.Context, installation int64, repo, base, branch, title, body string, files map[string]string) (*forja.Opened, error)
	CreatePull(ctx context.Context, installation int64, repo, base, branch, title, body string) (int, error)
}

// Solicitud is a pull request rendimiento opened in a configuration
// repository: where, and its link.
type Solicitud struct {
	Repo   string `json:"repo"`
	Base   string `json:"base"`
	Rama   string `json:"rama"`
	Numero int    `json:"numero,omitempty"`
	URL    string `json:"url,omitempty"`
	// Error is why it could not be opened, when it could not.
	Error string `json:"error,omitempty"`
}

// Errors of a promotion that cannot be opened.
var (
	ErrNadaQuePromover = errors.New(i18n.M("the environment to promote from has no version in git yet"))
	ErrYaPromovida     = errors.New(i18n.M("the next environment already has that version in git"))
	ErrMismoAmbiente   = errors.New(i18n.M("an environment cannot be promoted to itself"))
)

// Promover opens the pull request that promotes the version of the
// environment de to a, in g's form (encargo 160): in carpetas one that
// copies de's version.yaml to a's folder; in repos the same, in a's
// repository; in ramas one from de's branch to a's, which takes along
// every line the branches differ in (DesvioRamas shows them). Merging it
// is what promotes, in Git manda. forjaName builds the link of a pull
// request from branch to branch; stamp makes the new branch's name unique.
func Promover(ctx context.Context, r Promotor, installation int64, g store.AppGitOps, forjaName, app, de, a, title, body string, stamp int64) (*Solicitud, error) {
	if de == a {
		return nil, ErrMismoAmbiente
	}
	from, to := SitioDe(g, de), SitioDe(g, a)
	if FormaDe(g) == store.FormaRamas {
		n, err := r.CreatePull(ctx, installation, to.Repo, to.Rama, from.Rama, title, body)
		if err != nil {
			return nil, err
		}
		return &Solicitud{Repo: to.Repo, Base: to.Rama, Rama: from.Rama, Numero: n, URL: forja.PullURL(forjaName, to.Repo, n)}, nil
	}
	data, err := r.FileAt(ctx, installation, from.Repo, from.Version(de), from.Rama)
	if forja.IsNotFound(err) {
		return nil, ErrNadaQuePromover
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", from.Version(de), err)
	}
	v, err := LeerVersion(data, app)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Etiqueta(g, de, from.Version(de)), err)
	}
	if have, err := r.FileAt(ctx, installation, to.Repo, to.Version(a), to.Rama); err == nil {
		if cur, err := LeerVersion(have, app); err == nil && cur.Numero == v.Numero && MismasImagenes(cur.Imagenes, v.Imagenes) {
			return nil, ErrYaPromovida
		}
	} else if !forja.IsNotFound(err) {
		return nil, fmt.Errorf("read %s: %w", to.Version(a), err)
	}
	v.PromovidaDe = de
	out, err := yaml.Marshal(v)
	if err != nil {
		return nil, err
	}
	header := head
	if g.Manda() {
		header = headGit
	}
	branch := fmt.Sprintf("rendimiento/promover-%s-%s-%d", app, a, stamp)
	opened, err := r.OpenPR(ctx, installation, to.Repo, to.Rama, branch, title, body, map[string]string{to.Version(a): header + string(out)})
	if err != nil {
		return nil, err
	}
	return &Solicitud{Repo: to.Repo, Base: to.Rama, Rama: branch, Numero: opened.Number, URL: opened.HTMLURL}, nil
}

// Archivero is what DesvioRamas needs of a forja.
type Archivero interface {
	Files(ctx context.Context, installation int64, repo, ref string, maxFile int) (map[string][]byte, error)
}

// LineaDesvio is one line two branches differ in: "+" when only the branch
// promoted from has it (merging brings it), "-" when only the branch
// promoted to has it (merging changes or removes it).
type LineaDesvio struct {
	Tipo  string `json:"tipo"`
	Texto string `json:"texto"`
}

// ArchivoDesvio is one file two branches differ in: some of its lines and
// how many there are in all. Solo says when the file is only in one of
// them ("de" or "a").
type ArchivoDesvio struct {
	Archivo string        `json:"archivo"`
	Solo    string        `json:"solo,omitempty"`
	Lineas  []LineaDesvio `json:"lineas"`
	Total   int           `json:"total"`
}

// DesvioRama is what merging the branch of de into a's takes along besides
// version.yaml (encargo 160): the files and lines they differ in.
type DesvioRama struct {
	De       string          `json:"de"`
	A        string          `json:"a"`
	RamaDe   string          `json:"ramaDe"`
	RamaA    string          `json:"ramaA"`
	Archivos []ArchivoDesvio `json:"archivos"`
	// Lineas is how many lines they differ in, in all the files.
	Lineas int `json:"lineas"`
}

// maxLineas is how many lines of each file DesvioRamas lists; the rest
// are only counted.
const maxLineas = 40

// DesvioRamas compares the branch of environment de with a's, in the form
// ramas: every file under the folder but version.yaml, which is the one a
// promotion means to change.
func DesvioRamas(ctx context.Context, r Archivero, installation int64, g store.AppGitOps, de, a string) (*DesvioRama, error) {
	from, to := SitioDe(g, de), SitioDe(g, a)
	src, err := r.Files(ctx, installation, from.Repo, from.Rama, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", from.Rama, err)
	}
	dst, err := r.Files(ctx, installation, to.Repo, to.Rama, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", to.Rama, err)
	}
	d := &DesvioRama{De: de, A: a, RamaDe: from.Rama, RamaA: to.Rama, Archivos: []ArchivoDesvio{}}
	paths := map[string]bool{}
	for _, files := range []map[string][]byte{src, dst} {
		for p := range files {
			if dentro(p, from.Dir) && p != from.Version(de) {
				paths[p] = true
			}
		}
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	for _, p := range sorted {
		x, inSrc := src[p]
		y, inDst := dst[p]
		if inSrc && inDst && string(x) == string(y) {
			continue
		}
		f := ArchivoDesvio{Archivo: p}
		switch {
		case !inDst:
			f.Solo = "de"
		case !inSrc:
			f.Solo = "a"
		}
		lineas := diffLineas(lines(y), lines(x))
		f.Total = len(lineas)
		if len(lineas) > maxLineas {
			lineas = lineas[:maxLineas]
		}
		f.Lineas = lineas
		d.Lineas += f.Total
		d.Archivos = append(d.Archivos, f)
	}
	return d, nil
}

func dentro(p, dir string) bool {
	return dir == "" || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

func lines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// diffLineas are the lines only in b ("+") and only in a ("-"), in order,
// by their longest common subsequence. Files too long to compare line by
// line are compared as sets of lines.
func diffLineas(a, b []string) []LineaDesvio {
	if len(a)*len(b) > 4_000_000 {
		return diffConjuntos(a, b)
	}
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []LineaDesvio
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, LineaDesvio{Tipo: "-", Texto: a[i]})
			i++
		default:
			out = append(out, LineaDesvio{Tipo: "+", Texto: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, LineaDesvio{Tipo: "-", Texto: a[i]})
	}
	for ; j < m; j++ {
		out = append(out, LineaDesvio{Tipo: "+", Texto: b[j]})
	}
	return out
}

func diffConjuntos(a, b []string) []LineaDesvio {
	count := map[string]int{}
	for _, l := range a {
		count[l]++
	}
	var out []LineaDesvio
	for _, l := range b {
		if count[l] > 0 {
			count[l]--
			continue
		}
		out = append(out, LineaDesvio{Tipo: "+", Texto: l})
	}
	for _, l := range a {
		if count[l] > 0 {
			count[l]--
			out = append(out, LineaDesvio{Tipo: "-", Texto: l})
		}
	}
	return out
}

// Ruta is a file's path without the folder, to show it.
func Ruta(dir, p string) string {
	if dir == "" {
		return p
	}
	return strings.TrimPrefix(p, path.Clean(dir)+"/")
}
