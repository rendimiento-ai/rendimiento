package osv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ---- Many versions at once (encargo 167, Seguridad 2) ----
//
// The security review of each run looks up every dependency of the app's
// lockfiles, not only what an update changes: hundreds of versions. OSV's
// querybatch answers which advisories touch each one (only their ids), and
// each advisory is then read once for its severity, its summary and the
// versions that fix it.

// Consulta is one version to look up.
type Consulta struct {
	Ecosistema string
	Paquete    string
	Version    string
}

// AvisoLote is an advisory on a version, with the versions that fix it in
// that package (empty when OSV names none).
type AvisoLote struct {
	Aviso
	Alias    []string `json:"alias,omitempty"`
	Arreglos []string `json:"arreglos,omitempty"`
}

// Bounds: versions per querybatch (OSV takes up to 1000), and advisories
// read in full per review.
const (
	porLote      = 1000
	MaxDetalles  = 120
	maxRespuesta = 16 << 20
)

// version is how OSV wants a version: without its specifier, Go's with v.
func version(ecosystem, v string) string {
	v = strings.TrimLeft(strings.TrimSpace(v), "=^~v")
	if ecosystem == "Go" && v != "" && !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

// Lote are the advisories on each version asked (in the same order): each
// advisory read once, at most MaxDetalles of them; an advisory beyond that
// keeps only its id.
func (c *Client) Lote(ctx context.Context, qs []Consulta) ([][]AvisoLote, error) {
	out, _, err := c.LoteFuente(ctx, qs)
	return out, err
}

// LoteFuente is Lote with what it looked at: a mirror says the date of
// each ecosystem's dump, and which ecosystems it has none of (their
// versions were not looked at, and have no advisories in the answer).
func (c *Client) LoteFuente(ctx context.Context, qs []Consulta) ([][]AvisoLote, Fuente, error) {
	var f Fuente
	out := make([][]AvisoLote, len(qs))
	ids := make([][]string, len(qs))
	for start := 0; start < len(qs); start += porLote {
		end := min(start+porLote, len(qs))
		type q struct {
			Package map[string]string `json:"package"`
			Version string            `json:"version"`
		}
		body := struct {
			Queries []q `json:"queries"`
		}{}
		for _, c := range qs[start:end] {
			body.Queries = append(body.Queries, q{Package: map[string]string{"name": c.Paquete, "ecosystem": c.Ecosistema}, Version: version(c.Ecosistema, c.Version)})
		}
		raw, _ := json.Marshal(body)
		var res struct {
			Results []struct {
				Vulns []struct {
					ID string `json:"id"`
				} `json:"vulns"`
			} `json:"results"`
		}
		if err := c.do(ctx, http.MethodPost, "/v1/querybatch", raw, &res, &f); err != nil {
			return nil, f, err
		}
		for i, r := range res.Results {
			if start+i >= len(qs) {
				break
			}
			for _, v := range r.Vulns {
				if v.ID != "" {
					ids[start+i] = append(ids[start+i], v.ID)
				}
			}
		}
	}
	detalle := map[string]*registro{}
	for _, list := range ids {
		for _, id := range list {
			if _, ok := detalle[id]; ok || len(detalle) >= MaxDetalles {
				continue
			}
			var r registro
			if err := c.do(ctx, http.MethodGet, "/v1/vulns/"+url.PathEscape(id), nil, &r, nil); err != nil {
				detalle[id] = nil // its id is still an advisory
				continue
			}
			detalle[id] = &r
		}
	}
	for i, list := range ids {
		seen := map[string]bool{}
		for _, id := range list {
			if seen[id] {
				continue
			}
			seen[id] = true
			a := AvisoLote{Aviso: Aviso{ID: id}}
			if r := detalle[id]; r != nil {
				a.Resumen = recortar(r.Summary)
				a.Severidad = strings.ToLower(r.DatabaseSpecific.Severity)
				a.Alias = r.Aliases
				a.Arreglos = r.arreglos(qs[i].Ecosistema, qs[i].Paquete)
			}
			out[i] = append(out[i], a)
		}
	}
	return out, f, nil
}

// registro is the part of an OSV advisory the review reads.
type registro struct {
	Summary          string   `json:"summary"`
	Aliases          []string `json:"aliases"`
	DatabaseSpecific struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
	Affected []struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Ranges []struct {
			Events []map[string]string `json:"events"`
		} `json:"ranges"`
	} `json:"affected"`
}

// arreglos are the versions that fix the advisory in a package.
func (r *registro) arreglos(ecosystem, name string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range r.Affected {
		if a.Package.Ecosystem != ecosystem || !strings.EqualFold(a.Package.Name, name) {
			continue
		}
		for _, rg := range a.Ranges {
			for _, e := range rg.Events {
				if f := e["fixed"]; f != "" && !seen[f] {
					seen[f] = true
					out = append(out, f)
				}
			}
		}
	}
	return out
}

func recortar(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

// do sends one request to OSV and reads its JSON answer into out; f (when
// not nil) gets what a mirror's answer says of itself.
func (c *Client) do(ctx context.Context, method, path string, body []byte, out any, f *Fuente) error {
	base := strings.TrimRight(c.URL, "/")
	if base == "" {
		base = API
	}
	var rd *bytes.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	var req *http.Request
	var err error
	if rd != nil {
		req, err = http.NewRequestWithContext(ctx, method, base+path, rd)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, base+path, nil)
	}
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if f != nil {
		f.leer(res.Header)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("osv: %s", res.Status)
	}
	return json.NewDecoder(http.MaxBytesReader(nil, res.Body, maxRespuesta)).Decode(out)
}
