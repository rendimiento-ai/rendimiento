package procedencia

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Registro talks to the platform's registry over the distribution API:
// HTTPS, with no login, like the builds (REGISTRY_INSECURE skips checking
// its certificate).
type Registro struct {
	HTTP *http.Client
}

// NuevoRegistro is a Registro; insecure skips checking the certificate.
func NuevoRegistro(insecure bool) Registro {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the home registry's self-signed certificate (REGISTRY_INSECURE)
	}
	return Registro{HTTP: &http.Client{Transport: tr, Timeout: 20 * time.Second}}
}

const (
	mtManifest = "application/vnd.oci.image.manifest.v1+json"
	mtConfig   = "application/vnd.oci.image.config.v1+json"
	aceptaTodo = "application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, " +
		"application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json"
)

type capa struct {
	MediaType   string            `json:"mediaType"`
	Size        int64             `json:"size"`
	Digest      string            `json:"digest"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

type manifiesto struct {
	SchemaVersion int    `json:"schemaVersion"`
	MediaType     string `json:"mediaType"`
	Config        capa   `json:"config"`
	Layers        []capa `json:"layers"`
}

func digestDe(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

// etiquetaFirma is where cosign keeps an image's signatures.
func etiquetaFirma(digest string) string {
	return strings.Replace(digest, ":", "-", 1) + ".sig"
}

func (r Registro) pedir(ctx context.Context, method, u, accept, ctype string, body []byte) (*http.Response, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := r.HTTP.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return res, out, err
}

// Resolver is the digest a tag points to now.
func (r Registro) Resolver(ctx context.Context, host, repo, tag string) (string, error) {
	res, _, err := r.pedir(ctx, http.MethodHead, fmt.Sprintf("https://%s/v2/%s/manifests/%s", host, repo, tag), aceptaTodo, "", nil)
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the registry answered %s for %s/%s:%s", res.Status, host, repo, tag)
	}
	d := res.Header.Get("Docker-Content-Digest")
	if !strings.HasPrefix(d, "sha256:") {
		return "", fmt.Errorf("the registry gave no digest for %s/%s:%s", host, repo, tag)
	}
	return d, nil
}

// subirBlob puts a blob in a repository, unless it is there already.
func (r Registro) subirBlob(ctx context.Context, host, repo string, data []byte) (string, error) {
	d := digestDe(data)
	base := fmt.Sprintf("https://%s/v2/%s/blobs/", host, repo)
	if res, _, err := r.pedir(ctx, http.MethodHead, base+d, "", "", nil); err == nil && res.StatusCode == http.StatusOK {
		return d, nil
	}
	res, msg, err := r.pedir(ctx, http.MethodPost, base+"uploads/", "", "", []byte{})
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusAccepted {
		return "", fmt.Errorf("the registry refused an upload: %s %s", res.Status, strings.TrimSpace(string(msg)))
	}
	loc, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.Header.Get("Location") == "" {
		return "", errors.New("the registry gave no upload address")
	}
	if !loc.IsAbs() {
		loc = res.Request.URL.ResolveReference(loc)
	}
	q := loc.Query()
	q.Set("digest", d)
	loc.RawQuery = q.Encode()
	res, msg, err = r.pedir(ctx, http.MethodPut, loc.String(), "", "application/octet-stream", data)
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("the registry refused a blob: %s %s", res.Status, strings.TrimSpace(string(msg)))
	}
	return d, nil
}

// leerFirmas is the signature manifest of host/repo@digest (nil when it has
// none).
func (r Registro) leerFirmas(ctx context.Context, host, repo, digest string) (*manifiesto, error) {
	res, body, err := r.pedir(ctx, http.MethodGet, fmt.Sprintf("https://%s/v2/%s/manifests/%s", host, repo, etiquetaFirma(digest)), mtManifest, "", nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the registry answered %s for the signatures of %s/%s@%s", res.Status, host, repo, digest)
	}
	var m manifiesto
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (r Registro) leerBlob(ctx context.Context, host, repo, digest string) ([]byte, error) {
	res, body, err := r.pedir(ctx, http.MethodGet, fmt.Sprintf("https://%s/v2/%s/blobs/%s", host, repo, digest), "", "", nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the registry answered %s for blob %s", res.Status, digest)
	}
	if digestDe(body) != digest {
		return nil, fmt.Errorf("blob %s does not match its digest", digest)
	}
	return body, nil
}
