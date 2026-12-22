// Package imagen reads what an image says about itself in the registry:
// the ENV its Dockerfile set, so the platform can add to a variable the
// image already uses instead of replacing it; and the architectures it was
// published for, so a build whose base image lacks one says so before it
// starts (Bases reads a Dockerfile's base images).
package imagen

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	mtOCIIndex    = "application/vnd.oci.image.index.v1+json"
	mtDockerList  = "application/vnd.docker.distribution.manifest.list.v2+json"
	aceptaTodos   = mtOCIIndex + ", " + mtDockerList + ", application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"
	limiteCuerpo  = 4 << 20
	vidaEtiqueta  = 10 * time.Minute // a tag may move; a digest never does
	vidaFalla     = time.Minute      // a registry that failed is asked again soon
	esperaLectura = 10 * time.Second
)

// Lector reads images' ENV and remembers it: by digest for good, by tag
// for a while, a failure for a minute.
type Lector struct {
	HTTP *http.Client
	// Arch is the architecture whose manifest is read from an index
	// (runtime.GOARCH when empty): its ENV is what the pods there see.
	Arch string
	// Espejos are the image mirrors, by the registry they stand in for
	// (ESPEJO_IMAGENES): Tiene asks them, as BuildKit does.
	Espejos map[string]string
	// Permite says whether Tiene may ask at an address (nil: any): the
	// mode «nothing external» refuses the ones outside.
	Permite func(ctx context.Context, address string) error

	mu    sync.Mutex
	visto map[string]leido
	archs map[string]vista // "<arch> <image>" → whether it has it
	ahora func() time.Time
}

type leido struct {
	env   map[string]string
	err   error
	hasta time.Time // zero: for good
}

// Nuevo is a Lector for the cluster's registry; insecure accepts its
// self-signed certificate (REGISTRY_INSECURE).
func Nuevo(insecure bool) *Lector {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the home registry's self-signed certificate (REGISTRY_INSECURE)
	}
	return &Lector{HTTP: &http.Client{Transport: tr, Timeout: 30 * time.Second}}
}

// Env is the ENV an image's config sets, as name → value.
func (l *Lector) Env(ctx context.Context, image string) (map[string]string, error) {
	now := time.Now
	if l.ahora != nil {
		now = l.ahora
	}
	l.mu.Lock()
	if v, ok := l.visto[image]; ok && (v.hasta.IsZero() || now().Before(v.hasta)) {
		l.mu.Unlock()
		return v.env, v.err
	}
	l.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, esperaLectura)
	defer cancel()
	env, err := l.leer(ctx, image)
	v := leido{env: env, err: err}
	switch {
	case err != nil:
		v.hasta = now().Add(vidaFalla)
	case !strings.Contains(image, "@"):
		v.hasta = now().Add(vidaEtiqueta)
	}
	l.mu.Lock()
	if l.visto == nil {
		l.visto = map[string]leido{}
	}
	l.visto[image] = v
	l.mu.Unlock()
	return env, err
}

func (l *Lector) leer(ctx context.Context, image string) (map[string]string, error) {
	host, repo, ref, err := partir(image)
	if err != nil {
		return nil, err
	}
	base := "https://" + host + "/v2/" + repo
	mt, body, err := l.get(ctx, base+"/manifests/"+ref, aceptaTodos)
	if err != nil {
		return nil, err
	}
	if mt == mtOCIIndex || mt == mtDockerList {
		digest, err := l.deArch(body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", image, err)
		}
		if _, body, err = l.get(ctx, base+"/manifests/"+digest, aceptaTodos); err != nil {
			return nil, err
		}
	}
	var m struct {
		Config struct {
			Digest string `json:"digest"`
		} `json:"config"`
	}
	if err := json.Unmarshal(body, &m); err != nil || m.Config.Digest == "" {
		return nil, fmt.Errorf("%s: a manifest without a config", image)
	}
	_, body, err = l.get(ctx, base+"/blobs/"+m.Config.Digest, "*/*")
	if err != nil {
		return nil, err
	}
	var c struct {
		Config struct {
			Env []string `json:"Env"`
		} `json:"config"`
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, fmt.Errorf("%s: its config: %w", image, err)
	}
	env := map[string]string{}
	for _, kv := range c.Config.Env {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			env[k] = v
		}
	}
	return env, nil
}

// deArch picks the manifest of l.Arch (linux) from an index, else the
// first linux one: an image built for one architecture only sets the
// same ENV wherever it is read.
func (l *Lector) deArch(body []byte) (string, error) {
	arch := l.Arch
	if arch == "" {
		arch = runtime.GOARCH
	}
	var ix struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform *struct {
				Architecture string `json:"architecture"`
				OS           string `json:"os"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(body, &ix); err != nil {
		return "", err
	}
	otra := ""
	for _, m := range ix.Manifests {
		if m.Platform == nil || m.Platform.OS != "linux" {
			continue // attestations say "unknown"
		}
		if m.Platform.Architecture == arch {
			return m.Digest, nil
		}
		if otra == "" {
			otra = m.Digest
		}
	}
	if otra == "" {
		return "", errors.New("no linux manifest in the index")
	}
	return otra, nil
}

// get reads a registry URL, answering an anonymous Bearer challenge once
// (public images on Docker Hub or GHCR).
func (l *Lector) get(ctx context.Context, u, accept string) (string, []byte, error) {
	token := ""
	for intento := 0; ; intento++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", nil, err
		}
		req.Header.Set("Accept", accept)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := l.HTTP.Do(req)
		if err != nil {
			return "", nil, err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, limiteCuerpo))
		res.Body.Close()
		if err != nil {
			return "", nil, err
		}
		if res.StatusCode == http.StatusUnauthorized && intento == 0 {
			if token, err = l.tokenAnonimo(ctx, res.Header.Get("WWW-Authenticate")); err != nil {
				return "", nil, err
			}
			continue
		}
		if res.StatusCode != http.StatusOK {
			return "", nil, fmt.Errorf("the registry answered %s for %s", res.Status, u)
		}
		return strings.TrimSpace(strings.Split(res.Header.Get("Content-Type"), ";")[0]), body, nil
	}
}

func (l *Lector) tokenAnonimo(ctx context.Context, challenge string) (string, error) {
	scheme, params, _ := strings.Cut(challenge, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", errors.New("the registry wants credentials")
	}
	p := map[string]string{}
	for _, kv := range strings.Split(params, ",") {
		if k, v, ok := strings.Cut(strings.TrimSpace(kv), "="); ok {
			p[k] = strings.Trim(v, `"`)
		}
	}
	if p["realm"] == "" {
		return "", errors.New("the registry's challenge has no realm")
	}
	q := url.Values{}
	for _, k := range []string{"service", "scope"} {
		if p[k] != "" {
			q.Set(k, p[k])
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p["realm"]+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	res, err := l.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the registry's token service answered %s", res.Status)
	}
	var t struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, limiteCuerpo)).Decode(&t); err != nil {
		return "", err
	}
	if t.Token == "" {
		t.Token = t.AccessToken
	}
	return t.Token, nil
}

// partir splits host/repo[:tag|@digest]; a name without a host is Docker
// Hub's (library/ for one-part names).
func partir(image string) (host, repo, ref string, err error) {
	if image == "" {
		return "", "", "", errors.New("no image")
	}
	host, rest, found := strings.Cut(image, "/")
	if !found || !strings.ContainsAny(host, ".:") && host != "localhost" {
		host, rest = "registry-1.docker.io", image
		if !strings.Contains(rest, "/") {
			rest = "library/" + rest
		}
	}
	if host == "docker.io" {
		host = "registry-1.docker.io"
	}
	if r, d, isDigest := strings.Cut(rest, "@"); isDigest {
		if i := strings.LastIndex(r, ":"); i > 0 && !strings.Contains(r[i:], "/") {
			r = r[:i] // name:tag@digest: the digest says it all
		}
		return host, r, d, nil
	}
	if i := strings.LastIndex(rest, ":"); i > 0 && !strings.Contains(rest[i:], "/") {
		return host, rest[:i], rest[i+1:], nil
	}
	return host, rest, "latest", nil
}
