package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/sso"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The second factor (encargo 113). A directory (LDAP) can ask, after the
// password, for an authenticator app's code: the first time, the person
// scans a QR code with their app, confirms it with a code, and gets ten
// recovery codes, each good once. An OpenID Connect provider asks for its
// own second factor; a connection can refuse a sign-in whose token does not
// say it did (oidcCallback).
//
// Between the password and the code, the person holds a step: a random
// token, kept here in memory for ten minutes, that says who the directory
// proved them to be. A wrong code counts as a wrong password for the
// limits.

// factorIssuer is the name the app shows the code under.
const factorIssuer = "rendimiento"

// ssoStepLife is how long a step waits for its code.
const ssoStepLife = 10 * time.Minute

// ssoStep is someone between their password and their code.
type ssoStep struct {
	conn   int64
	person *sso.Person
	what   string // login or link
	login  string // who they sign in as (link: who is signed in)
	cuenta string // the limits' key of what they typed, cleared once they are in
	// codes is the limits' key of their account at the directory: wrong
	// codes count there, however the username was typed.
	codes string
	key   string // a new app's key being set up; "" when they have one
	until time.Time
}

// ssoSteps keeps the steps.
type ssoSteps struct {
	mu sync.Mutex
	m  map[string]*ssoStep
}

func (p *ssoSteps) put(st *ssoStep) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.m == nil {
		p.m = map[string]*ssoStep{}
	}
	if len(p.m) > 1000 {
		for k, v := range p.m {
			if now.After(v.until) {
				delete(p.m, k)
			}
		}
	}
	tok := randomToken()
	st.until = now.Add(ssoStepLife)
	p.m[tok] = st
	return tok
}

func (p *ssoSteps) get(tok string) *ssoStep {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.m[tok]
	if st == nil || time.Now().After(st.until) {
		delete(p.m, tok)
		return nil
	}
	return st
}

func (p *ssoSteps) drop(tok string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.m, tok)
}

// ---- where the apps' keys are kept ----

// All the apps' keys of a connection are in one Secret of their own:
// rendimiento-sso-<id>-factors, a key per account.
func ssoFactorsName(id int64) string { return fmt.Sprintf("rendimiento-sso-%d-factors", id) }

// LoadFactor is the account's app key, "" when it has none.
func (g SSOSecrets) LoadFactor(ctx context.Context, id int64, account string) (string, error) {
	var sec corev1.Secret
	err := g.Client.Get(ctx, client.ObjectKey{Namespace: g.Namespace, Name: ssoFactorsName(id)}, &sec)
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(sec.Data[sso.FactorName(account)]), nil
}

// SaveFactor keeps it ("" removes it).
func (g SSOSecrets) SaveFactor(ctx context.Context, id int64, account, key string) error {
	name := sso.FactorName(account)
	for try := 0; ; try++ {
		var sec corev1.Secret
		err := g.Client.Get(ctx, client.ObjectKey{Namespace: g.Namespace, Name: ssoFactorsName(id)}, &sec)
		if apierrors.IsNotFound(err) {
			if key == "" {
				return nil
			}
			err = g.Client.Create(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: ssoFactorsName(id), Namespace: g.Namespace, Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento"}},
				Data:       map[string][]byte{name: []byte(key)},
			})
			if apierrors.IsAlreadyExists(err) && try < 5 {
				continue
			}
			return err
		}
		if err != nil {
			return err
		}
		if sec.Data == nil {
			sec.Data = map[string][]byte{}
		}
		if key == "" {
			delete(sec.Data, name)
		} else {
			sec.Data[name] = []byte(key)
		}
		err = g.Client.Update(ctx, &sec)
		if apierrors.IsConflict(err) && try < 5 {
			continue
		}
		return err
	}
}

// DeleteFactor forgets it.
func (g SSOSecrets) DeleteFactor(ctx context.Context, id int64, account string) error {
	return g.SaveFactor(ctx, id, account, "")
}

// ---- signing in ----

// ssoLoginOf is who a person proved at a connection signs in as: whoever
// their account is linked to, or username@domain.
func (s *Server) ssoLoginOf(ctx context.Context, c *store.SSOConnection, p *sso.Person) (string, error) {
	login, err := s.Store.IdentityLogin(ctx, c.Kind, ssoAddress(c), p.ID)
	if err != nil || login != "" {
		return login, err
	}
	return sso.Login(p.Username, c.Domain), nil
}

// needsFactor says whether the directory asks this person for an app's
// code: everyone, or only administrators (by the directory's groups, or
// already in the organization).
func (s *Server) needsFactor(ctx context.Context, c *store.SSOConnection, cfg sso.LDAPConfig, p *sso.Person, login string) (bool, error) {
	switch cfg.SecondFactor {
	case sso.FactorAll:
		return true, nil
	case sso.FactorAdmins:
		if sso.RoleFor(p.Groups, toSSORoles(c.GroupRoles)) == store.MemberAdmin {
			return true, nil
		}
		role, err := s.Store.MemberRole(ctx, c.OrgID, login)
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return role == store.MemberAdmin, err
	}
	return false, nil
}

// secondFactor asks for the app's code when the directory wants one: it
// answers {factor: code, step} to someone with an app, or {factor: setup,
// step, key, qr, account} to someone setting one up. done means the answer
// was written (the step, or an error); false lets the sign-in go on.
func (s *Server) secondFactor(w http.ResponseWriter, r *http.Request, c *store.SSOConnection, p *sso.Person, what, signedIn, cuenta string) bool {
	ctx := r.Context()
	var cfg sso.LDAPConfig
	if err := json.Unmarshal(c.Config, &cfg); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return true
	}
	login := signedIn
	if what == "login" {
		var err error
		if login, err = s.ssoLoginOf(ctx, c, p); err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return true
		}
	}
	need, err := s.needsFactor(ctx, c, cfg, p, login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return true
	}
	if !need {
		return false
	}
	st := &ssoStep{conn: c.ID, person: p, what: what, login: login, cuenta: cuenta,
		codes: strconv.FormatInt(c.ID, 10) + "|account|" + strings.ToLower(p.ID)}
	_, err = s.Store.SSOFactor(ctx, c.ID, p.ID)
	if err == nil {
		writeJSON(w, map[string]any{"factor": "code", "step": s.SSO.steps.put(st)})
		return true
	}
	if !errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusInternalServerError, err.Error())
		return true
	}
	st.key = sso.NewTOTPKey()
	qr, err := sso.QR(sso.TOTPURI(factorIssuer, login, st.key))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return true
	}
	writeJSON(w, map[string]any{"factor": "setup", "step": s.SSO.steps.put(st), "key": st.key, "qr": qr, "account": login})
	return true
}

// checkFactor checks a code: the new app's (setting it up, which keeps it
// and makes the recovery codes), the app's, or a recovery code.
func (s *Server) checkFactor(ctx context.Context, c *store.SSOConnection, st *ssoStep, code string) (ok bool, recovery []string, err error) {
	account := st.person.ID
	if st.key != "" {
		step, ok := sso.CheckTOTP(st.key, code, time.Now(), 0)
		if !ok {
			return false, nil, nil
		}
		if err := s.SSO.Keys.SaveFactor(ctx, c.ID, account, st.key); err != nil {
			return false, nil, err
		}
		codes, hashes := sso.NewRecoveryCodes()
		err := s.Store.SaveSSOFactor(ctx, store.SSOFactor{ConnectionID: c.ID, Account: account, Login: st.login, LastStep: step, Recovery: hashes})
		return err == nil, codes, err
	}
	f, err := s.Store.SSOFactor(ctx, c.ID, account)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil, nil // removed meanwhile: signing in again sets one up
	}
	if err != nil {
		return false, nil, err
	}
	if sso.IsRecoveryCode(code) {
		ok, err := s.Store.UseSSORecovery(ctx, c.ID, account, sso.RecoveryHash(code))
		return ok, nil, err
	}
	return s.checkAppCode(ctx, c.ID, f, code)
}

// checkAppCode checks the code of a person's app, and records it used.
func (s *Server) checkAppCode(ctx context.Context, conn int64, f *store.SSOFactor, code string) (bool, []string, error) {
	key, err := s.SSO.Keys.LoadFactor(ctx, conn, f.Account)
	if err != nil || key == "" {
		return false, nil, err
	}
	step, ok := sso.CheckTOTP(key, code, time.Now(), f.LastStep)
	if !ok {
		return false, nil, nil
	}
	took, err := s.Store.TakeSSOStep(ctx, conn, f.Account, step)
	return took, nil, err
}

// tooMany answers 429 when an address or an account has failed too often;
// false means the answer was written.
func (s *Server) tooMany(w http.ResponseWriter, ip, cuenta string, what string) bool {
	if wait := max(s.SSO.PorIP.Wait(ip), s.SSO.PorCuenta.Wait(cuenta)); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		mins := int(math.Ceil(wait.Minutes()))
		if what == "code" {
			httpError(w, http.StatusTooManyRequests, i18n.M("too many wrong codes; try again in %d minutes", mins))
		} else {
			httpError(w, http.StatusTooManyRequests, i18n.M("too many wrong passwords; try again in %d minutes", mins))
		}
		return false
	}
	return true
}

// ldapFactor is POST /api/auth/ldap/{id}/factor: {step, code}, the app's
// code (or a recovery code) after the password. The answer is {to} and,
// when an app was just set up, {recoveryCodes}, shown once.
func (s *Server) ldapFactor(w http.ResponseWriter, r *http.Request) {
	if !s.ssoReady(w) {
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		httpError(w, http.StatusUnsupportedMediaType, "send JSON")
		return
	}
	var req struct {
		Step string `json:"step"`
		Code string `json:"code"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	c := s.ssoConnection(w, r, sso.KindLDAP)
	if c == nil || !s.dentroSSO(w, r, c) {
		return
	}
	st := s.SSO.steps.get(req.Step)
	if st == nil || st.conn != c.ID {
		httpError(w, http.StatusBadRequest, i18n.M("that sign-in waited too long; sign in again"))
		return
	}
	ip := remitente(r)
	if !s.tooMany(w, ip, st.codes, "code") {
		return
	}
	ok, recovery, err := s.checkFactor(r.Context(), c, st, req.Code)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		s.SSO.PorIP.Fail(ip)
		s.SSO.PorCuenta.Fail(st.codes)
		s.Log.Warn("LDAP sign-in: wrong second-factor code", "id", c.ID, "from", ip)
		httpError(w, http.StatusUnauthorized, i18n.M("that code is not the right one"))
		return
	}
	s.SSO.PorCuenta.Forget(st.cuenta)
	s.SSO.PorCuenta.Forget(st.codes)
	s.SSO.steps.drop(req.Step)
	out := map[string]any{}
	if recovery != nil {
		out["recoveryCodes"] = recovery
	}
	switch st.what {
	case "link":
		login, signed := s.sessionLogin(r)
		if !signed || login != st.login {
			httpError(w, http.StatusUnauthorized, "session expired; sign in again")
			return
		}
		if !s.ssoLink(w, r, c, st.person) {
			return
		}
		out["to"] = "/cuentas"
	default:
		to, ok := s.ssoSignIn(w, r, c, st.person)
		if !ok {
			return
		}
		out["to"] = to
	}
	writeJSON(w, out)
}

// ---- one's own ----

type factorView struct {
	store.SSOFactor
	Name string `json:"name"`
}

// myFactors is GET /api/me/factors: the apps the person set up.
func (s *Server) myFactors(w http.ResponseWriter, r *http.Request, login string) {
	list, err := s.Store.SSOFactorsOf(r.Context(), login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []factorView{}
	for _, f := range list {
		v := factorView{SSOFactor: f}
		if c, err := s.Store.SSOConnection(r.Context(), f.ConnectionID); err == nil {
			v.Name = c.Name
		}
		out = append(out, v)
	}
	writeJSON(w, out)
}

// myFactor is the person's app at the connection {id}, checked with a code
// of it; nil means the answer was written.
func (s *Server) myFactor(w http.ResponseWriter, r *http.Request, login string) *store.SSOFactor {
	if !s.ssoReady(w) {
		return nil
	}
	var req struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &req) {
		return nil
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad connection id")
		return nil
	}
	list, err := s.Store.SSOFactorsOf(r.Context(), login)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	var f *store.SSOFactor
	for i := range list {
		if list[i].ConnectionID == id {
			f = &list[i]
		}
	}
	if f == nil {
		httpError(w, http.StatusNotFound, i18n.M("you have no authenticator app at that connection"))
		return nil
	}
	ip, cuenta := remitente(r), "factor|"+strconv.FormatInt(id, 10)+"|"+strings.ToLower(login)
	if !s.tooMany(w, ip, cuenta, "code") {
		return nil
	}
	ok, _, err := s.checkAppCode(r.Context(), id, f, req.Code)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	if !ok {
		s.SSO.PorIP.Fail(ip)
		s.SSO.PorCuenta.Fail(cuenta)
		httpError(w, http.StatusUnauthorized, i18n.M("that code is not the right one"))
		return nil
	}
	s.SSO.PorCuenta.Forget(cuenta)
	return f
}

// newRecoveryCodes is POST /api/me/factors/{id}/recovery: {code}, the
// app's; ten new recovery codes replace the old ones. The answer is
// {recoveryCodes}.
func (s *Server) newRecoveryCodes(w http.ResponseWriter, r *http.Request, login string) {
	f := s.myFactor(w, r, login)
	if f == nil {
		return
	}
	codes, hashes := sso.NewRecoveryCodes()
	if err := s.Store.SetSSORecovery(r.Context(), f.ConnectionID, f.Account, hashes); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{"recoveryCodes": codes})
}

// removeMyFactor is POST /api/me/factors/{id}/remove: {code}, the app's;
// the person sets up another the next time they sign in (a new phone).
func (s *Server) removeMyFactor(w http.ResponseWriter, r *http.Request, login string) {
	f := s.myFactor(w, r, login)
	if f == nil {
		return
	}
	if err := s.forgetFactor(r.Context(), f); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) forgetFactor(ctx context.Context, f *store.SSOFactor) error {
	if err := s.Store.DeleteSSOFactor(ctx, f.ConnectionID, f.Account); err != nil {
		return err
	}
	return s.SSO.Keys.DeleteFactor(ctx, f.ConnectionID, f.Account)
}

// ---- the organization's administrators ----

// orgFactors is GET /api/sso/factors: who set up an app at the
// organization's connections.
func (s *Server) orgFactors(w http.ResponseWriter, r *http.Request, _ string) {
	list, err := s.Store.SSOConnections(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []factorView{}
	for _, c := range list {
		fs, err := s.Store.SSOFactorsAt(r.Context(), c.ID)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, f := range fs {
			out = append(out, factorView{SSOFactor: f, Name: c.Name})
		}
	}
	writeJSON(w, out)
}

// removeFactor is DELETE /api/sso/{id}/factors/{login}: an administrator
// removes someone's app (they lost their phone); they set up another the
// next time they sign in.
func (s *Server) removeFactor(w http.ResponseWriter, r *http.Request, login string) {
	if !s.ssoReady(w) {
		return
	}
	c := s.ssoConnection(w, r, sso.KindLDAP)
	if c == nil || !s.ssoOfTheOrg(w, r, c) {
		return
	}
	fs, err := s.Store.SSOFactorsAt(r.Context(), c.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	who := r.PathValue("login")
	n := 0
	for i := range fs {
		if strings.EqualFold(fs[i].Login, who) {
			if err := s.forgetFactor(r.Context(), &fs[i]); err != nil {
				httpError(w, http.StatusInternalServerError, err.Error())
				return
			}
			n++
		}
	}
	if n == 0 {
		httpError(w, http.StatusNotFound, i18n.M("%s has no authenticator app at that connection", who))
		return
	}
	s.Log.Info("second factor removed", "id", c.ID, "login", who, "by", login)
	w.WriteHeader(http.StatusNoContent)
}
