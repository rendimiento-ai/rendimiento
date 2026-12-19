package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people

	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// GitOpsVista is where an app keeps its configuration in git, for its
// Settings (encargo 157): the setting, how the last write went, and the
// version running now.
type GitOpsVista struct {
	store.AppGitOps
	// Live is the number of the version running now (0 before the first).
	Live int64 `json:"live"`
	// Desvio are the fields changed by hand in each environment, in Git
	// manda mode (encargo 159), by environment.
	Desvio map[string][]v1alpha1.Desvio `json:"desvio,omitempty"`
	// Sitios are where each environment's files live in the app's form
	// (encargo 160), production last.
	Sitios []SitioVista `json:"sitios,omitempty"`
	// Solicitudes are the pull requests a change of form opened, in the
	// answer to the change (encargo 160).
	Solicitudes []gitops.Solicitud `json:"solicitudes,omitempty"`
	// RenovateGit is what Renovate covers in the repository (encargo 161),
	// whether or not it is switched on.
	RenovateGit *RenovateGitVista `json:"renovateGit,omitempty"`
}

// RenovateGitVista is Renovate in the configuration repository: where its
// renovate.json lives, the file its pull requests change (the first
// environment's terceros.yaml), the third-party images it updates, and the
// services whose images rendimiento builds (those move by promotion).
type RenovateGitVista struct {
	gitops.HogarRenovate
	Terceros []string `json:"terceros"`
	Propias  []string `json:"propias"`
	// Commit is the commit that wrote renovate.json, in the answer to
	// switching it on ("" when it already said the same).
	Commit string `json:"commit,omitempty"`
}

func renovateGitDe(g store.AppGitOps, a *store.App) *RenovateGitVista {
	if g.Repo == "" {
		return nil
	}
	v := &RenovateGitVista{HogarRenovate: platform.HogarRenovate(a, g), Terceros: gitops.TercerosDe(a.Spec).Imagenes(), Propias: []string{}}
	if v.Terceros == nil {
		v.Terceros = []string{}
	}
	for _, svc := range a.Spec.Services {
		if svc.Image == "" {
			v.Propias = append(v.Propias, svc.Name)
		}
	}
	return v
}

// SitioVista is one environment's place and its files.
type SitioVista struct {
	Ambiente string `json:"ambiente"`
	gitops.Sitio
	Base     string `json:"base"`
	Version  string `json:"version"`
	Destino  string `json:"destino"`
	Terceros string `json:"terceros"`
}

func sitiosDe(g store.AppGitOps, a *store.App) []SitioVista {
	if g.Repo == "" {
		return nil
	}
	var out []SitioVista
	for _, amb := range a.Spec.EnvironmentNames() {
		st := gitops.SitioDe(g, amb)
		out = append(out, SitioVista{Ambiente: amb, Sitio: st, Base: st.Base(), Version: st.Version(amb), Destino: st.Destino(amb), Terceros: st.Terceros(amb)})
	}
	return out
}

func (s *Server) gitopsVista(r *http.Request, a *store.App) (*GitOpsVista, error) {
	g, err := s.Store.AppGitOps(r.Context(), a.ID)
	if err != nil {
		return nil, err
	}
	v := &GitOpsVista{AppGitOps: *g, Sitios: sitiosDe(*g, a), RenovateGit: renovateGitDe(*g, a)}
	if s.Platform != nil {
		if rel, err := s.Platform.LiveRelease(r.Context(), a); err == nil {
			v.Live = rel.Number
		}
		if g.Manda() {
			if d := s.Platform.Desvios(r.Context(), a); len(d) > 0 {
				v.Desvio = d
			}
		}
	}
	return v, nil
}

// getGitOps is the app's GitOps setting and its last write.
func (s *Server) getGitOps(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	v, err := s.gitopsVista(r, a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// putGitOps keeps where the app writes its configuration: the mode, the
// repository (never the app's own), the branch and the folder, and the
// form of the repository with where each environment lives (encargo 160).
// A new form opens the pull requests that write the files in it.
func (s *Server) putGitOps(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in struct {
		Mode    string                       `json:"mode"`
		Repo    string                       `json:"repo"`
		Branch  string                       `json:"branch"`
		Folder  string                       `json:"folder"`
		Forma   string                       `json:"forma"`
		Lugares map[string]store.LugarGitOps `json:"lugares"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	mode, repo, branch, folder, err := gitops.Clean(a.Repo, in.Mode, in.Repo, in.Branch, in.Folder)
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	antes, err := s.Store.AppGitOps(r.Context(), a.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// A client that sends no form keeps the one the app has.
	if in.Forma == "" && in.Lugares == nil {
		in.Forma, in.Lugares = antes.Forma, antes.Lugares
	}
	forma, lugares, err := gitops.CleanForma(a.Repo, repo, branch, in.Forma, in.Lugares)
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	ahora := store.AppGitOps{AppID: a.ID, Mode: mode, Repo: repo, Branch: branch, Folder: folder, Forma: forma, Lugares: lugares}
	// Another app's repository: a write on its branch would start its
	// pipeline, and on its main branch deploy it. In repos, each
	// environment's repository too.
	if repo != "" {
		seen := map[string]bool{}
		for _, st := range sitiosDe(ahora, a) {
			if seen[st.Repo] {
				continue
			}
			seen[st.Repo] = true
			others, err := s.Store.AppsForRepo(r.Context(), st.Repo)
			if err != nil {
				httpError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if len(others) > 0 {
				httpError(w, http.StatusBadRequest, gitops.ErrAppRepo.Error())
				return
			}
		}
	}
	if err := s.Store.SetAppGitOps(r.Context(), a.ID, mode, repo, branch, folder, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Store.SetAppGitOpsForma(r.Context(), a.ID, forma, lugares); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app gitops set", "app", a.Name, "mode", mode, "repo", repo, "branch", branch, "folder", folder, "forma", forma, "by", login)
	var solicitudes []gitops.Solicitud
	if s.Platform != nil {
		solicitudes = s.Platform.CambiarForma(r.Context(), a, *antes, ahora, login)
		s.Platform.MarcarGit(r.Context(), a) // Git manda: changes by hand are reported, not put back
		if mode == store.GitOpsGit {
			s.Platform.LeerGitManda(repo) // its first sync, now
		}
	}
	v, err := s.gitopsVista(r, a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	v.Solicitudes = solicitudes
	writeJSON(w, v)
}

// putRenovateGit switches Renovate in the app's configuration repository
// on or off (encargo 161). On, rendimiento writes its renovate.json there.
func (s *Server) putRenovateGit(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	var in struct {
		Renovate bool `json:"renovate"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	sha, err := s.Platform.RenovateEnGit(r.Context(), a, in.Renovate, login)
	switch {
	case errors.Is(err, platform.ErrRenovateSoloGit), errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusConflict, M("Renovate covers the configuration repository only in mode Git manda: in Espejo a merged change there would not apply"))
		return
	case err != nil:
		s.Log.Warn("gitops: renovate", "app", a.Name, "on", in.Renovate, "by", login, "err", err)
		httpError(w, http.StatusBadGateway, M("Renovate was switched on, but renovate.json could not be written to the configuration repository: %s", err.Error()))
		return
	}
	s.Log.Info("gitops: renovate set", "app", a.Name, "on", in.Renovate, "by", login, "commit", sha)
	v, err := s.gitopsVista(r, a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if v.RenovateGit != nil {
		v.RenovateGit.Commit = sha
	}
	writeJSON(w, v)
}

// promoverEnGit opens the pull request that promotes to an environment the
// version of the one before it, in the app's form («Promote by pull
// request», encargo 160).
func (s *Server) promoverEnGit(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	sol, err := s.Platform.PromoverEnGit(r.Context(), a, r.PathValue("ambiente"), login)
	switch {
	case errors.Is(err, platform.ErrNoEnvironment):
		httpError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, platform.ErrSoloGitManda), errors.Is(err, platform.ErrPrimerAmbiente),
		errors.Is(err, gitops.ErrNadaQuePromover), errors.Is(err, gitops.ErrYaPromovida):
		httpError(w, http.StatusConflict, err.Error())
	case err != nil:
		httpError(w, http.StatusBadGateway, M("the pull request could not be opened: %s", err.Error()))
	default:
		writeJSON(w, sol)
	}
}

// desvioRamas is what merging each environment's branch into the next
// one's would take along besides version.yaml, for an app with a branch
// per environment (encargo 160).
func (s *Server) desvioRamas(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	d, err := s.Platform.DesvioRamas(r.Context(), a)
	switch {
	case errors.Is(err, platform.ErrNoRamas):
		httpError(w, http.StatusConflict, err.Error())
	case err != nil:
		httpError(w, http.StatusBadGateway, M("the configuration repository could not be read: %s", err.Error()))
	default:
		writeJSON(w, d)
	}
}

// exportGitOps writes the version running now to the configuration
// repository («Write to git now»).
func (s *Server) exportGitOps(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	if s.Platform == nil {
		httpError(w, http.StatusServiceUnavailable, "the platform is not running here")
		return
	}
	_, err := s.Platform.ExportGitOps(r.Context(), a)
	switch {
	case errors.Is(err, platform.ErrGitOpsOff), errors.Is(err, platform.ErrNoLiveRelease):
		httpError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		// The write failed: the view says why (lastError), as the page
		// shows it after an automatic write.
		s.Log.Warn("gitops: export", "app", a.Name, "by", login, "err", err)
	default:
		s.Log.Info("gitops: exported", "app", a.Name, "by", login)
	}
	v, verr := s.gitopsVista(r, a)
	if verr != nil {
		httpError(w, http.StatusInternalServerError, verr.Error())
		return
	}
	writeJSON(w, v)
}

// GitPlanVista is what a configuration repository asks for against what
// runs (Git manda, encargo 159): the changes, how many would be made
// (porActualizar: 0 means they match) and the files that cannot be used.
type GitPlanVista struct {
	*platform.PlanGit
	PorActualizar int `json:"porActualizar"`
}

// vistaPreviaGit says what Git manda would change: with the repository in
// the query (repo, branch, folder) before it is saved, or the saved one.
func (s *Server) vistaPreviaGit(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	q := r.URL.Query()
	var (
		pl  *platform.PlanGit
		err error
	)
	if q.Get("repo") != "" {
		_, repo, branch, folder, cerr := gitops.Clean(a.Repo, store.GitOpsGit, q.Get("repo"), q.Get("branch"), q.Get("folder"))
		if cerr != nil {
			httpError(w, http.StatusBadRequest, cerr.Error())
			return
		}
		// The form and places (encargo 160): lugares as JSON.
		var lugares map[string]store.LugarGitOps
		if l := q.Get("lugares"); l != "" {
			if jerr := json.Unmarshal([]byte(l), &lugares); jerr != nil {
				httpError(w, http.StatusBadRequest, gitops.ErrLugar.Error())
				return
			}
		}
		forma, lugares, cerr := gitops.CleanForma(a.Repo, repo, branch, q.Get("forma"), lugares)
		if cerr != nil {
			httpError(w, http.StatusBadRequest, cerr.Error())
			return
		}
		pl, err = s.Platform.PlanGitDe(r.Context(), a, store.AppGitOps{Repo: repo, Branch: branch, Folder: folder, Forma: forma, Lugares: lugares})
	} else {
		pl, err = s.Platform.PlanGit(r.Context(), a)
	}
	switch {
	case errors.Is(err, platform.ErrGitOpsOff):
		httpError(w, http.StatusConflict, err.Error())
	case err != nil:
		httpError(w, http.StatusBadGateway, M("the configuration repository could not be read: %s", err.Error()))
	default:
		writeJSON(w, GitPlanVista{PlanGit: pl, PorActualizar: pl.PorActualizar()})
	}
}

// sincronizarGit reads the configuration repository now and applies it
// («Sync now»), in Git manda mode.
func (s *Server) sincronizarGit(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	pl, err := s.Platform.SyncGit(r.Context(), a)
	switch {
	case errors.Is(err, platform.ErrNotGitManda):
		httpError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		httpError(w, http.StatusBadGateway, M("the configuration repository could not be read: %s", err.Error()))
		return
	}
	s.Log.Info("gitmanda: synced by hand", "app", a.Name, "by", login, "commit", pl.Commit, "changes", pl.PorActualizar())
	writeJSON(w, GitPlanVista{PlanGit: pl, PorActualizar: pl.PorActualizar()})
}

// regresarDesvio puts back what git says in an environment where something
// was changed by hand («Go back to git»).
func (s *Server) regresarDesvio(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	env := r.PathValue("ambiente")
	if err := s.Platform.Regresar(r.Context(), a, env); err != nil {
		s.desvioError(w, err)
		return
	}
	s.Log.Info("gitmanda: back to git", "app", a.Name, "ambiente", env, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// guardarDesvio opens a pull request in the configuration repository that
// keeps what was changed by hand («Save to git»).
func (s *Server) guardarDesvio(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	env := r.PathValue("ambiente")
	url, err := s.Platform.GuardarEnGit(r.Context(), a, env, login)
	if err != nil {
		s.desvioError(w, err)
		return
	}
	s.Log.Info("gitmanda: pull request to keep a change by hand", "app", a.Name, "ambiente", env, "by", login, "url", url)
	writeJSON(w, map[string]string{"url": url})
}

func (s *Server) desvioError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, platform.ErrNoEnvironment):
		httpError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, platform.ErrNotGitManda), errors.Is(err, platform.ErrSinDesvio), errors.Is(err, platform.ErrNoGuardable):
		httpError(w, http.StatusConflict, err.Error())
	default:
		httpError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) platformHere(w http.ResponseWriter) bool {
	if s.Platform == nil {
		httpError(w, http.StatusServiceUnavailable, "the platform is not running here")
		return false
	}
	return true
}
