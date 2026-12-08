package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A Forgejo or a Gitea of one's own (encargo 112), connected on the
// Environment page as a GitLab is: its address and an OAuth2 application.
// Like a GitLab connection, it is used by the platform's organization (and
// its operators).

// ForgejoStore adapts the store's connections to the forgejo package.
type ForgejoStore struct {
	Store *store.Store
	// Fuera, when set, refuses a Forgejo outside (the mode «nothing
	// external», NADA_EXTERNO=1): the platform acts as if it were not
	// connected, and the error says why.
	Fuera func(ctx context.Context, id, address, variable string) error
}

func (g ForgejoStore) fuera(ctx context.Context, c *store.ForgejoConnection) error {
	if g.Fuera == nil {
		return nil
	}
	return g.Fuera(ctx, "forja-"+hostOf(c.BaseURL), c.BaseURL, "")
}

// ForgejoConnection is one connection, forgejo.ErrNotConnected when none
// (or when the mode «nothing external» refuses it).
func (g ForgejoStore) ForgejoConnection(ctx context.Context, id int64) (*forgejo.Connection, error) {
	c, err := g.Store.ForgejoConnection(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, forgejo.ErrNotConnected
	}
	if err != nil {
		return nil, err
	}
	if err := g.fuera(ctx, c); err != nil {
		return nil, fmt.Errorf("%w: %s", forgejo.ErrNotConnected, err.Error())
	}
	return toForgejo(c), nil
}

// ForgejoConnections lists every connection (but those the mode «nothing
// external» refuses).
func (g ForgejoStore) ForgejoConnections(ctx context.Context) ([]*forgejo.Connection, error) {
	list, err := g.Store.ForgejoConnections(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*forgejo.Connection, 0, len(list))
	for _, c := range list {
		if g.fuera(ctx, c) == nil {
			out = append(out, toForgejo(c))
		}
	}
	return out, nil
}

// LockToken holds the connection's token refresh for this process alone
// (see store.LockToken).
func (g ForgejoStore) LockToken(ctx context.Context, id int64) (func(), error) {
	return g.Store.LockToken(ctx, forgejo.Name, id)
}

func toForgejo(c *store.ForgejoConnection) *forgejo.Connection {
	return &forgejo.Connection{ID: c.ID, BaseURL: c.BaseURL, ClientID: c.ClientID, Username: c.Username}
}

// ForgejoSecrets keeps each Forgejo connection's secret in a Kubernetes
// Secret of its own (rendimiento-forgejo-<id>), as SecretCredentials keeps
// the GitHub App's.
type ForgejoSecrets struct {
	Client    client.Client
	Namespace string
}

func forgejoSecretName(id int64) string { return fmt.Sprintf("rendimiento-forgejo-%d", id) }

// Load is the connection's secret, nil when it has none.
func (g ForgejoSecrets) Load(ctx context.Context, id int64) (*forgejo.Secret, error) {
	var sec corev1.Secret
	err := g.Client.Get(ctx, client.ObjectKey{Namespace: g.Namespace, Name: forgejoSecretName(id)}, &sec)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s forgejo.Secret
	if err := json.Unmarshal(sec.Data[credentialsKey], &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save creates or replaces it.
func (g ForgejoSecrets) Save(ctx context.Context, id int64, s *forgejo.Secret) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: forgejoSecretName(id), Namespace: g.Namespace, Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento"}},
		Data:       map[string][]byte{credentialsKey: raw},
	}
	err = g.Client.Create(ctx, sec)
	if apierrors.IsAlreadyExists(err) {
		var old corev1.Secret
		if err := g.Client.Get(ctx, client.ObjectKeyFromObject(sec), &old); err != nil {
			return err
		}
		old.Data = sec.Data
		return g.Client.Update(ctx, &old)
	}
	return err
}

type forgejoView struct {
	*store.ForgejoConnection
	Host       string `json:"host"`
	Authorized bool   `json:"authorized"`
	Apps       int    `json:"apps"`
}

// forgejoViews are the Forgejos connected, for the Environment page;
// counts are the apps of each forja/connection.
func (s *Server) forgejoViews(ctx context.Context, counts map[string]int) ([]forgejoView, error) {
	list, err := s.Store.ForgejoConnections(ctx)
	if err != nil {
		return nil, err
	}
	out := []forgejoView{}
	for _, c := range list {
		out = append(out, forgejoView{ForgejoConnection: c, Host: forgejo.Host(c.BaseURL), Authorized: c.Username != "", Apps: counts[forgejo.Name+"/"+fmt.Sprint(c.ID)]})
	}
	return out, nil
}

// forgejoReady answers 503 when this platform has no Forgejo forja.
func (s *Server) forgejoReady(w http.ResponseWriter) bool {
	if s.Forgejo == nil || s.Forgejo.Keys == nil {
		httpError(w, http.StatusServiceUnavailable, i18n.M("Forgejo cannot be connected on this platform"))
		return false
	}
	return true
}

// The cookie that carries, through Forgejo's page, what the person went
// there for: "<state>|<what>|<connection>", what being connect, login or
// link.
const forgejoStateCookie = "forgejo_state"

// toForgejo sets the state cookie and answers where the browser goes.
func (s *Server) sendToForgejo(w http.ResponseWriter, c *store.ForgejoConnection, what, scope string) string {
	state := randomToken()
	http.SetCookie(w, &http.Cookie{Name: forgejoStateCookie, Value: state + "|" + what + "|" + strconv.FormatInt(c.ID, 10),
		Path: "/api", MaxAge: 600, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	return forgejo.AuthorizeURLFor(toForgejo(c), state, s.BaseURL+forgejo.CallbackPath, scope)
}

// connectForgejo is POST /api/forjas/forgejo: an administrator gives a
// Forgejo's address and their OAuth2 application (id and secret); it is kept,
// and the answer says where to authorize it.
func (s *Server) connectForgejo(w http.ResponseWriter, r *http.Request, login string) {
	if !s.forgejoReady(w) {
		return
	}
	if c := s.keepForgejo(w, r, login); c != nil {
		writeJSONStatus(w, http.StatusCreated, map[string]any{"connection": c, "authorizeUrl": s.sendToForgejo(w, c, "connect", forgejo.ScopeConnect)})
	}
}

// keepForgejo reads a Forgejo's address and OAuth2 application from the
// request and keeps them, the secret in the connection's Secret; by is who
// connected it. nil means the answer was written.
func (s *Server) keepForgejo(w http.ResponseWriter, r *http.Request, login string) *store.ForgejoConnection {
	var req struct {
		BaseURL      string `json:"baseUrl"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	if !readJSON(w, r, &req) {
		return nil
	}
	base, err := forgejo.NormalizeURL(req.BaseURL)
	if err != nil {
		httpError(w, http.StatusBadRequest, i18n.M("%s is not a Forgejo address like https://git.example.lan", req.BaseURL))
		return nil
	}
	if !s.dentro(w, r, "forja-"+hostOf(base), base, "") {
		return nil
	}
	req.ClientID, req.ClientSecret = strings.TrimSpace(req.ClientID), strings.TrimSpace(req.ClientSecret)
	if req.ClientID == "" || len(req.ClientID) > 200 || strings.ContainsAny(req.ClientID, " \t\n") {
		httpError(w, http.StatusBadRequest, i18n.M("the OAuth2 application's client id is missing"))
		return nil
	}
	c, err := s.Store.AddForgejoConnection(r.Context(), base, req.ClientID, login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	old, err := s.Forgejo.Keys.Load(r.Context(), c.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	sec := forgejo.Secret{ClientSecret: req.ClientSecret, WebhookSecret: randomToken()}
	if old != nil {
		// The webhooks already made keep working: their secret stays.
		sec.WebhookSecret = old.WebhookSecret
		if sec.ClientSecret == "" {
			sec.ClientSecret = old.ClientSecret
		}
		sec.AccessToken, sec.RefreshToken, sec.Expires = old.AccessToken, old.RefreshToken, old.Expires
	}
	if sec.ClientSecret == "" {
		httpError(w, http.StatusBadRequest, i18n.M("the OAuth2 application's client secret is missing"))
		return nil
	}
	if err := s.Forgejo.Keys.Save(r.Context(), c.ID, &sec); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	s.Forgejo.Forget(c.ID)
	s.Log.Info("Forgejo connection kept", "id", c.ID, "base", base, "by", login)
	return c
}

// forgejoConnection is the connection {id} of the URL, when the platform
// may use it (the mode «nothing external» refuses a Forgejo outside); nil
// means the answer was already written.
func (s *Server) forgejoConnection(w http.ResponseWriter, r *http.Request) *store.ForgejoConnection {
	c := s.forgejoConnectionAny(w, r)
	if c != nil && !s.dentroForgejo(w, r, c) {
		return nil
	}
	return c
}

// dentroForgejo answers 403 when the mode «nothing external» refuses the
// connection's Forgejo; false means the answer was written.
func (s *Server) dentroForgejo(w http.ResponseWriter, r *http.Request, c *store.ForgejoConnection) bool {
	return s.dentro(w, r, "forja-"+hostOf(c.BaseURL), c.BaseURL, "")
}

// forgejoConnectionAny is the connection {id} of the URL, used or not
// (forgetting one is always allowed); nil means the answer was written.
func (s *Server) forgejoConnectionAny(w http.ResponseWriter, r *http.Request) *store.ForgejoConnection {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad connection id")
		return nil
	}
	c, err := s.Store.ForgejoConnection(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, i18n.M("no such Forgejo connection"))
		return nil
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	return c
}

// reauthorizeForgejo is POST /api/forjas/forgejo/{id}/authorize: authorize
// the connection again (another person, or a token Forgejo revoked).
func (s *Server) reauthorizeForgejo(w http.ResponseWriter, r *http.Request, _ string) {
	if !s.forgejoReady(w) {
		return
	}
	if c := s.forgejoConnection(w, r); c != nil {
		writeJSON(w, map[string]string{"authorizeUrl": s.sendToForgejo(w, c, "connect", forgejo.ScopeConnect)})
	}
}

// deleteForgejo is DELETE /api/forjas/forgejo/{id}: forget a connection no
// app uses.
func (s *Server) deleteForgejo(w http.ResponseWriter, r *http.Request, login string) {
	c := s.forgejoConnectionAny(w, r)
	if c == nil {
		return
	}
	apps, err := s.Store.ListApps(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, a := range apps {
		if a.ForjaOf() == forgejo.Name && a.InstallationID == c.ID {
			httpError(w, http.StatusConflict, i18n.M("%s still builds from this Forgejo: delete or disconnect its apps first", a.Name))
			return
		}
	}
	if !s.lastForjaOfAnAdmin(w, r, forgejo.Name+"/"+strconv.FormatInt(c.ID, 10)) {
		return
	}
	if err := s.Store.DeleteForgejoConnection(r.Context(), c.ID); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.Forgejo != nil {
		s.Forgejo.Forget(c.ID)
	}
	s.Log.Info("Forgejo connection removed", "id", c.ID, "base", c.BaseURL, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// forgejoLogin is GET /api/auth/forgejo/{id}: "Sign in with Forgejo".
func (s *Server) forgejoLogin(w http.ResponseWriter, r *http.Request) {
	if !s.forgejoReady(w) {
		return
	}
	if c := s.forgejoConnection(w, r); c != nil {
		http.Redirect(w, r, s.sendToForgejo(w, c, "login", forgejo.ScopeSignIn), http.StatusFound)
	}
}

// linkForgejo is POST /api/me/identities/forgejo/{id}: the person links
// their account on that Forgejo to themselves; the answer says where to
// authorize it.
func (s *Server) linkForgejo(w http.ResponseWriter, r *http.Request, login string) {
	if !s.forgejoReady(w) {
		return
	}
	if store.IsDemoLogin(login) {
		httpError(w, http.StatusForbidden, i18n.M("a demo link's guest links no accounts"))
		return
	}
	if c := s.forgejoConnection(w, r); c != nil {
		writeJSON(w, map[string]string{"authorizeUrl": s.sendToForgejo(w, c, "link", forgejo.ScopeSignIn)})
	}
}

// myIdentities is GET /api/me/identities: the person's linked accounts,
// and the Forgejos and Bitbucket workspaces they could link one of (and
// whether GitHub is connected: Members offers the forjas people sign in

// forgejoCallback is where Forgejo sends people back: the state is checked
// against the cookie, the code traded for the account, and then what they
// went for is done. Connecting keeps the tokens (rendimiento acts with
// them); signing in opens a session as the person the account is linked to,
// or as user@host when it is linked to nobody (an administrator adds that
// name to Members); linking ties the account to who is signed in.
func (s *Server) forgejoCallback(w http.ResponseWriter, r *http.Request) {
	if !s.forgejoReady(w) {
		return
	}
	ck, err := r.Cookie(forgejoStateCookie)
	parts := []string{}
	if err == nil {
		parts = strings.Split(ck.Value, "|")
	}
	if len(parts) != 3 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(r.URL.Query().Get("state"))) != 1 {
		httpError(w, http.StatusBadRequest, "login state mismatch; try again")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: forgejoStateCookie, Value: "", Path: "/api", MaxAge: -1})
	what := parts[1]
	if r.URL.Query().Get("error") != "" {
		// The person said no on Forgejo's page.
		http.Redirect(w, r, map[bool]string{true: "/environment", false: "/"}[what == "connect"], http.StatusFound)
		return
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad connection id")
		return
	}
	c, err := s.Store.ForgejoConnection(r.Context(), id)
	if err != nil {
		httpError(w, http.StatusNotFound, i18n.M("no such Forgejo connection"))
		return
	}
	if !s.dentroForgejo(w, r, c) {
		return
	}
	sec, err := s.Forgejo.Keys.Load(r.Context(), c.ID)
	if err != nil || sec == nil {
		httpError(w, http.StatusServiceUnavailable, i18n.M("Forgejo cannot be connected on this platform"))
		return
	}
	user, tokens, err := s.Forgejo.Exchange(r.Context(), toForgejo(c), sec.ClientSecret, r.URL.Query().Get("code"), s.BaseURL+forgejo.CallbackPath)
	if err != nil {
		s.Log.Warn("Forgejo sign-in failed", "base", c.BaseURL, "err", err)
		httpError(w, http.StatusBadGateway, i18n.M("Forgejo did not accept the sign-in: %s", forgejoSays(err)))
		return
	}
	if nonce, ok := strings.CutPrefix(what, installWhat); ok {
		// From the setup page: whoever authorized it is the first
		// administrator, by the name they would sign in with.
		login, err := s.Store.IdentityLogin(r.Context(), forgejo.Name, c.BaseURL, strconv.FormatInt(user.ID, 10))
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if login == "" {
			login = forgejo.Login(toForgejo(c), user.Login)
		}
		s.finishInstall(w, r, nonce, login, func(ctx context.Context) error {
			if err := s.Forgejo.Authorized(ctx, c.ID, tokens); err != nil {
				return err
			}
			s.Log.Info("Forgejo authorized from the setup page", "base", c.BaseURL, "as", user.Login)
			return s.Store.SetForgejoUsername(ctx, c.ID, user.Login)
		})
		return
	}
	switch what {
	case "connect":
		// Only an administrator of the platform connects: who started it
		// must still be signed in as one.
		login, ok := s.sessionLogin(r)
		if role, err := s.Store.MemberRole(r.Context(), store.DefaultOrg, login); !ok || err != nil || role != store.MemberAdmin {
			httpError(w, http.StatusForbidden, "this belongs to the platform's operators")
			return
		}
		if err := s.Forgejo.Authorized(r.Context(), c.ID, tokens); err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = s.Store.SetForgejoUsername(r.Context(), c.ID, user.Login)
		s.Log.Info("Forgejo authorized", "base", c.BaseURL, "as", user.Login, "by", login)
		http.Redirect(w, r, "/environment#forjas", http.StatusFound)
	case "link":
		login, ok := s.sessionLogin(r)
		if !ok {
			httpError(w, http.StatusUnauthorized, "session expired; sign in again")
			return
		}
		err := s.Store.LinkIdentity(r.Context(), store.Identity{Login: login, Forja: forgejo.Name, BaseURL: c.BaseURL, ExternalID: strconv.FormatInt(user.ID, 10), Username: user.Login})
		if errors.Is(err, store.ErrIdentityTaken) {
			httpError(w, http.StatusConflict, i18n.M("that Forgejo account is already linked to another person"))
			return
		}
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.Log.Info("account linked", "login", login, "forgejo", user.Login, "base", c.BaseURL)
		http.Redirect(w, r, "/cuentas", http.StatusFound)
	case "login":
		login, err := s.Store.IdentityLogin(r.Context(), forgejo.Name, c.BaseURL, strconv.FormatInt(user.ID, 10))
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if login == "" {
			login = forgejo.Login(toForgejo(c), user.Login)
		}
		s.openSession(w, r, login)
	default:
		httpError(w, http.StatusBadRequest, "login state mismatch; try again")
	}
}

// forgejoSays is Forgejo's own sentence for refusing, when it gave one.
func forgejoSays(err error) string {
	var ae *forgejo.APIError
	if errors.As(err, &ae) {
		if says := ae.Says(); says != "" {
			return says
		}
	}
	return err.Error()
}

// New app wizard offers from that Forgejo.
func (s *Server) forgejoRepos(w http.ResponseWriter, r *http.Request, login string) {
	if !s.forgejoReady(w) || !s.forgejoAllowed(w, r, login) {
		return
	}
	c := s.forgejoConnection(w, r)
	if c == nil {
		return
	}
	list, err := s.Forgejo.Repositories(r.Context(), c.ID)
	if err != nil {
		httpError(w, http.StatusBadGateway, forgejoSays(err))
		return
	}
	writeJSON(w, list)
}

// forgejoAllowed answers 403 where the organization may not use Forgejo
// connections (any other than the platform's, for now).
func (s *Server) forgejoAllowed(w http.ResponseWriter, r *http.Request, login string) bool {
	if !s.platformWide(r, login) {
		httpError(w, http.StatusForbidden, i18n.M("this organization cannot use the platform's Forgejo connections yet"))
		return false
	}
	return true
}

// forgejoRepoAllowed checks a Forgejo app's connection and repository before
// proposing or creating it; false means the answer was written.
func (s *Server) forgejoRepoAllowed(w http.ResponseWriter, r *http.Request, login string, id int64, repo string) bool {
	if !s.forgejoReady(w) || !s.forgejoAllowed(w, r, login) {
		return false
	}
	c, err := s.Store.ForgejoConnection(r.Context(), id)
	if err != nil {
		httpError(w, http.StatusForbidden, i18n.M("no such Forgejo connection"))
		return false
	}
	if !s.dentroForgejo(w, r, c) {
		return false
	}
	if !strings.HasPrefix(repo, forgejo.Host(c.BaseURL)+"/") {
		httpError(w, http.StatusForbidden, i18n.M("that repository is not on this Forgejo"))
		return false
	}
	return true
}
