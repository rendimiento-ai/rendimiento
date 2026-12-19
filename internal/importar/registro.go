package importar

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Registro puts an imported image in the cluster's registry over the
// distribution API: HTTPS with no login, like the builds (REGISTRY_INSECURE
// skips checking its certificate).
type Registro struct {
	Host string // registry.example.lan:5000 (REGISTRY)
	Repo string // the repository the imported versions go to
	HTTP *http.Client
}

// NuevoRegistro is a Registro for host/repo; insecure skips checking the
// registry's certificate.
func NuevoRegistro(host, repo string, insecure bool) *Registro {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the home registry's self-signed certificate (REGISTRY_INSECURE)
	}
	// No overall timeout: a layer can take minutes; each request has the
	// import's context, and a stalled connection the transport's.
	tr.ResponseHeaderTimeout = 2 * time.Minute
	return &Registro{Host: host, Repo: repo, HTTP: &http.Client{Transport: tr}}
}

// Imagen is the reference the platform's Deployments are pointed at.
func (r *Registro) Imagen(digest string) string {
	return r.Host + "/" + r.Repo + "@" + digest
}

func (r *Registro) base() string {
	return "https://" + r.Host + "/v2/" + r.Repo
}

// Blob puts one blob, unless the registry has it already (a version
// imported again, or a layer two versions share).
func (r *Registro) Blob(ctx context.Context, digest string, size int64, body io.Reader) error {
	if res, err := r.pedir(ctx, http.MethodHead, r.base()+"/blobs/"+digest, "", nil, -1); err == nil {
		res.Body.Close()
		if res.StatusCode == http.StatusOK {
			return nil
		}
	}
	res, err := r.pedir(ctx, http.MethodPost, r.base()+"/blobs/uploads/", "", nil, 0)
	if err != nil {
		return err
	}
	msg := leerCorto(res)
	if res.StatusCode != http.StatusAccepted {
		return fmt.Errorf(M("the registry refused an upload: %s %s"), res.Status, msg)
	}
	loc, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.Header.Get("Location") == "" {
		return errors.New(M("the registry gave no address to upload to"))
	}
	if !loc.IsAbs() {
		loc = res.Request.URL.ResolveReference(loc)
	}
	q := loc.Query()
	q.Set("digest", digest)
	loc.RawQuery = q.Encode()
	res, err = r.pedir(ctx, http.MethodPut, loc.String(), "application/octet-stream", body, size)
	if err != nil {
		return err
	}
	msg = leerCorto(res)
	if res.StatusCode != http.StatusCreated {
		return fmt.Errorf(M("the registry refused a blob: %s %s"), res.Status, msg)
	}
	return nil
}

// Manifiesto puts a manifest or an index by its digest and, with tag, under
// that tag.
func (r *Registro) Manifiesto(ctx context.Context, digest, mediaType string, body []byte, tag string) error {
	refs := []string{digest}
	if tag != "" {
		refs = append(refs, tag)
	}
	for _, ref := range refs {
		res, err := r.pedir(ctx, http.MethodPut, r.base()+"/manifests/"+ref, mediaType, bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return err
		}
		msg := leerCorto(res)
		if res.StatusCode != http.StatusCreated {
			return fmt.Errorf(M("the registry refused a manifest: %s %s"), res.Status, msg)
		}
		if got := res.Header.Get("Docker-Content-Digest"); got != "" && got != digest {
			return fmt.Errorf(M("the registry kept the manifest as %s, not %s"), got, digest)
		}
	}
	return nil
}

func (r *Registro) pedir(ctx context.Context, method, u, ctype string, body io.Reader, size int64) (*http.Response, error) {
	if size == 0 && body != nil {
		body = http.NoBody
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if size >= 0 && body != nil {
		req.ContentLength = size
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	return r.HTTP.Do(req)
}

func leerCorto(res *http.Response) string {
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 2<<10))
	return strings.TrimSpace(string(b))
}
