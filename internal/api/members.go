package api

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// githubLogin is a GitHub username: letters, digits and single dashes, up
// to 39 characters.
var githubLogin = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9]|-[A-Za-z0-9]){0,38}$`)

// gitlabLogin is a GitLab, Bitbucket or Forgejo account no one linked to
// themselves, as it signs in: its username at its forja's address
// (ana@gitlab.com, ana@git.example.com, ana@bitbucket.org,
// ana@git.example.lan; see gitlab.Login, bitbucket.Login and
// forgejo.Login).
var gitlabLogin = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,254}@[a-z0-9](?:[a-z0-9.-]{0,252}[a-z0-9])?(?::[0-9]{1,5})?$`)

// memberLogin is a name a person can be added by: their GitHub username,
// or a GitLab, Bitbucket or Forgejo account's user@host. ALLOWED_USERS takes the
// same names.
func memberLogin(who string) bool {
	return githubLogin.MatchString(who) || gitlabLogin.MatchString(who)
}

// listMembers lists the organization's people and their roles.
func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, _ string) {
	ms, err := s.Store.Members(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	people := []store.Member{} // demo links' guests are listed with their links
	for _, m := range ms {
		if !store.IsDemoLogin(m.Login) {
			people = append(people, m)
		}
	}
	writeJSON(w, people)
}

// putMember adds a person by the name they sign in with (ana on GitHub,
// ana@gitlab.com, ana@bitbucket.org), or changes their role.
// They can sign in from then on.
func (s *Server) putMember(w http.ResponseWriter, r *http.Request, login string) {
	who := r.PathValue("login")
	if !memberLogin(who) {
		httpError(w, http.StatusBadRequest, i18n.M("%s is not a username: write ana for GitHub, ana@gitlab.com (or your GitLab's address) for GitLab, ana@bitbucket.org for Bitbucket, ana@ and your Forgejo's address for Forgejo", who))
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if store.RoleRank(in.Role) == 0 {
		httpError(w, http.StatusBadRequest, "role must be guest, collaborator or admin")
		return
	}
	if err := s.Store.SetMember(r.Context(), orgOf(r), who, in.Role, login); errors.Is(err, store.ErrLastAdmin) {
		httpError(w, http.StatusConflict, "an organization needs at least one administrator")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("member set", "member", who, "role", in.Role, "by", login)
	s.listMembers(w, r, login)
}

// deleteMember takes a person out; their sessions stop working at once.
func (s *Server) deleteMember(w http.ResponseWriter, r *http.Request, login string) {
	who := r.PathValue("login")
	switch err := s.Store.RemoveMember(r.Context(), orgOf(r), who); {
	case errors.Is(err, store.ErrLastAdmin):
		httpError(w, http.StatusConflict, "an organization needs at least one administrator")
		return
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no such member")
		return
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("member removed", "member", who, "by", login)
	w.WriteHeader(http.StatusNoContent)
}
