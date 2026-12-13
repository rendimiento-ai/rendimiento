// Package openbao reads the apps' secrets from OpenBao (encargo 175), for
// an installation that keeps them there: an app declares its secrets in
// rendimiento.yaml as always, and when it deploys the platform brings each
// one from OpenBao's KV store (version 2) into the app's namespace. The
// values go from OpenBao to the Kubernetes Secret and nowhere else: never
// to Postgres, a log, an error or an agent. Errors carry what OpenBao said
// went wrong (its "errors" list), never a value.
//
// It is off unless OPENBAO_ADDR is set: then nothing changes, and the apps'
// secrets are the Kubernetes Secrets set from their settings, as before.
package openbao

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Config is how the platform reaches OpenBao.
type Config struct {
	// Addr is OpenBao's address (OPENBAO_ADDR), e.g.
	// https://openbao.openbao.svc:8200. Empty: OpenBao is off.
	Addr string
	// Mount is the KV version 2 engine's mount (OPENBAO_MOUNT, "secret").
	Mount string
	// Prefix is the folder of the apps' secrets inside it
	// (OPENBAO_PREFIX, "rendimiento"): secret X of app A is at
	// <Mount>/<Prefix>/<A>/<X>.
	Prefix string
	// Auth is how the platform signs in (OPENBAO_AUTH): "kubernetes" (the
	// default) with its service account's token and Role, or "token" with
	// the token in TokenFile.
	Auth string
	// Role is the Kubernetes auth role (OPENBAO_ROLE, "rendimiento"), and
	// AuthPath the auth method's mount (OPENBAO_AUTH_PATH, "kubernetes").
	Role, AuthPath string
	// JWTFile is the service account token kubernetes auth signs in with
	// (the pod's own, by default).
	JWTFile string
	// TokenFile holds an OpenBao token, for Auth "token"
	// (OPENBAO_TOKEN_FILE): a file from a Secret, never a variable.
	TokenFile string
	// CAFile is the CA that signs OpenBao's certificate (OPENBAO_CA_FILE),
	// when it is not a public one.
	CAFile string
}

const (
	AuthKubernetes = "kubernetes"
	AuthToken      = "token"

	defaultJWTFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"
)

// ConfigFromEnv reads the OPENBAO_* settings; getenv is os.Getenv.
func ConfigFromEnv(getenv func(string) string) Config {
	or := func(k, def string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return def
	}
	return Config{
		Addr:      strings.TrimRight(strings.TrimSpace(getenv("OPENBAO_ADDR")), "/"),
		Mount:     strings.Trim(or("OPENBAO_MOUNT", "secret"), "/"),
		Prefix:    strings.Trim(or("OPENBAO_PREFIX", "rendimiento"), "/"),
		Auth:      or("OPENBAO_AUTH", AuthKubernetes),
		Role:      or("OPENBAO_ROLE", "rendimiento"),
		AuthPath:  strings.Trim(or("OPENBAO_AUTH_PATH", "kubernetes"), "/"),
		JWTFile:   or("OPENBAO_JWT_FILE", defaultJWTFile),
		TokenFile: strings.TrimSpace(getenv("OPENBAO_TOKEN_FILE")),
		CAFile:    strings.TrimSpace(getenv("OPENBAO_CA_FILE")),
	}
}

// On reports whether OpenBao is set up.
func (c Config) On() bool { return c.Addr != "" }

// Validate says what is wrong with an OpenBao that is on.
func (c Config) Validate() error {
	if !c.On() {
		return nil
	}
	u, err := url.Parse(c.Addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("OPENBAO_ADDR must be an http or https address, got %q", c.Addr)
	}
	switch c.Auth {
	case AuthKubernetes:
		if c.Role == "" {
			return errors.New("OPENBAO_ROLE is needed with OPENBAO_AUTH=kubernetes")
		}
	case AuthToken:
		if c.TokenFile == "" {
			return errors.New("OPENBAO_TOKEN_FILE is needed with OPENBAO_AUTH=token")
		}
	default:
		return fmt.Errorf("OPENBAO_AUTH must be kubernetes or token, got %q", c.Auth)
	}
	if c.Mount == "" || c.Prefix == "" {
		return errors.New("OPENBAO_MOUNT and OPENBAO_PREFIX cannot be empty")
	}
	return nil
}

// Fuente reads the apps' secrets from OpenBao. The zero value is not
// usable: make one with Nueva.
type Fuente struct {
	cfg  Config
	http *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time // zero: the token does not expire (or is read each time)
}

// Nueva makes a Fuente for an OpenBao that is on; nil, nil when it is off.
func Nueva(cfg Config) (*Fuente, error) {
	if !cfg.On() {
		return nil, nil
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("OPENBAO_CA_FILE: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("OPENBAO_CA_FILE %s holds no certificate", cfg.CAFile)
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &Fuente{cfg: cfg, http: &http.Client{Transport: tr, Timeout: 15 * time.Second}}, nil
}

// Config is the Fuente's settings.
func (f *Fuente) Config() Config { return f.cfg }

// Ruta is where secret name of app lives in OpenBao, as people write it
// (the KV path, without the engine's data/ segment).
func (f *Fuente) Ruta(app, name string) string {
	return f.cfg.Mount + "/" + f.cfg.Prefix + "/" + app + "/" + name
}

// Secreto is one secret read from OpenBao: its keys and values, and the
// version OpenBao keeps for it (each write makes a new one).
type Secreto struct {
	Data    map[string][]byte
	Version int
}

// ErrNoPermitido: OpenBao refused the platform (its token or role cannot
// read that path).
var ErrNoPermitido = errors.New("OpenBao refused the platform")

// Leer reads the current version of secret name of app; ok is false when
// OpenBao has none (or its current version is deleted or destroyed).
func (f *Fuente) Leer(ctx context.Context, app, name string) (sec Secreto, ok bool, err error) {
	p := "/v1/" + f.cfg.Mount + "/data/" + f.cfg.Prefix + "/" + url.PathEscape(app) + "/" + url.PathEscape(name)
	for attempt := 0; ; attempt++ {
		var body struct {
			Data struct {
				Data     map[string]any `json:"data"`
				Metadata struct {
					Version      int    `json:"version"`
					DeletionTime string `json:"deletion_time"`
					Destroyed    bool   `json:"destroyed"`
				} `json:"metadata"`
			} `json:"data"`
		}
		status, err := f.hacer(ctx, http.MethodGet, p, nil, &body)
		switch {
		case status == http.StatusForbidden && attempt == 0 && f.cfg.Auth == AuthKubernetes:
			f.olvidar() // the token may have run out: sign in again, once
			continue
		case status == http.StatusNotFound:
			return Secreto{}, false, nil
		case err != nil:
			return Secreto{}, false, fmt.Errorf("%s: %w", f.Ruta(app, name), err)
		}
		md := body.Data.Metadata
		if body.Data.Data == nil || md.Destroyed || md.DeletionTime != "" {
			return Secreto{}, false, nil
		}
		sec = Secreto{Data: map[string][]byte{}, Version: md.Version}
		for k, v := range body.Data.Data {
			switch v := v.(type) {
			case string:
				sec.Data[k] = []byte(v)
			case nil:
				sec.Data[k] = nil
			default: // a number or a boolean written as JSON: its text
				b, _ := json.Marshal(v)
				sec.Data[k] = b
			}
		}
		return sec, true, nil
	}
}

// Revisar signs in and says whether OpenBao answers and is unsealed, for
// the Environment page: version is OpenBao's.
func (f *Fuente) Revisar(ctx context.Context) (version string, err error) {
	var health struct {
		Sealed      bool   `json:"sealed"`
		Initialized bool   `json:"initialized"`
		Version     string `json:"version"`
	}
	// sys/health answers 200 when active, 429 standby, 472/473 performance
	// standby, 501 not initialized, 503 sealed: each with the same body.
	status, err := f.hacer(ctx, http.MethodGet, "/v1/sys/health?standbyok=true&perfstandbyok=true", nil, &health)
	if status == 0 {
		return "", err
	}
	switch {
	case !health.Initialized && status != 0:
		return health.Version, errors.New("OpenBao is not initialized")
	case health.Sealed:
		return health.Version, errors.New("OpenBao is sealed")
	}
	if _, err := f.tokenActual(ctx); err != nil {
		return health.Version, err
	}
	return health.Version, nil
}

// hacer makes one call to OpenBao with the platform's token (none for
// sys/health) and decodes its JSON answer into out. status is 0 when
// OpenBao could not be reached.
func (f *Fuente) hacer(ctx context.Context, method, path string, in, out any) (int, error) {
	var token string
	if !strings.HasPrefix(path, "/v1/sys/health") && !strings.HasPrefix(path, "/v1/auth/") {
		t, err := f.tokenActual(ctx)
		if err != nil {
			return 0, err
		}
		token = t
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, f.cfg.Addr+path, body)
	if err != nil {
		return 0, err
	}
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("cannot reach OpenBao: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	ok := resp.StatusCode/100 == 2 || strings.HasPrefix(path, "/v1/sys/health")
	if !ok {
		return resp.StatusCode, errorDe(resp.StatusCode, raw)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("OpenBao's answer is not JSON (HTTP %d)", resp.StatusCode)
		}
	}
	return resp.StatusCode, nil
}

// errorDe is what OpenBao said went wrong: its "errors" list, which never
// holds a secret's value (the body of a failed call has no data).
func errorDe(status int, raw []byte) error {
	var e struct {
		Errors []string `json:"errors"`
	}
	_ = json.Unmarshal(raw, &e)
	msg := strings.Join(e.Errors, "; ")
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	if status == http.StatusForbidden {
		if msg == "" {
			return ErrNoPermitido
		}
		return fmt.Errorf("%w: %s", ErrNoPermitido, msg)
	}
	if msg == "" {
		return fmt.Errorf("OpenBao answered HTTP %d", status)
	}
	return fmt.Errorf("OpenBao answered HTTP %d: %s", status, msg)
}

// tokenActual is the token the platform reads with: the token file's (read
// each time, so a rotated one counts at once), or one from signing in with
// the service account, kept until half its lease has passed.
func (f *Fuente) tokenActual(ctx context.Context) (string, error) {
	if f.cfg.Auth == AuthToken {
		raw, err := os.ReadFile(f.cfg.TokenFile)
		if err != nil {
			return "", fmt.Errorf("OPENBAO_TOKEN_FILE: %w", err)
		}
		t := strings.TrimSpace(string(raw))
		if t == "" {
			return "", errors.New("OPENBAO_TOKEN_FILE is empty")
		}
		return t, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.token != "" && (f.expires.IsZero() || time.Now().Before(f.expires)) {
		return f.token, nil
	}
	jwt, err := os.ReadFile(f.cfg.JWTFile)
	if err != nil {
		return "", fmt.Errorf("the service account's token: %w", err)
	}
	var login struct {
		Auth struct {
			ClientToken   string `json:"client_token"`
			LeaseDuration int    `json:"lease_duration"`
		} `json:"auth"`
	}
	in := map[string]string{"role": f.cfg.Role, "jwt": strings.TrimSpace(string(jwt))}
	if _, err := f.hacer(ctx, http.MethodPost, "/v1/auth/"+f.cfg.AuthPath+"/login", in, &login); err != nil {
		return "", fmt.Errorf("signing in to OpenBao (role %s): %w", f.cfg.Role, err)
	}
	if login.Auth.ClientToken == "" {
		return "", errors.New("signing in to OpenBao gave no token")
	}
	f.token, f.expires = login.Auth.ClientToken, time.Time{}
	if d := login.Auth.LeaseDuration; d > 0 {
		f.expires = time.Now().Add(time.Duration(d) * time.Second / 2)
	}
	return f.token, nil
}

// olvidar drops the kept token, so the next call signs in again.
func (f *Fuente) olvidar() {
	f.mu.Lock()
	f.token, f.expires = "", time.Time{}
	f.mu.Unlock()
}
