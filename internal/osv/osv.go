// Package osv asks OSV (osv.dev, or a mirror of it) for the security
// advisories on a version of a dependency (encargo 143, Renovate 4): a
// dependency update's report says which ones the version kept has and
// which the new one has. In the mode «nothing external» nobody makes a
// Client, and the report says the advisories were not looked at.
package osv

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// API is OSV's address by default.
const API = "https://api.osv.dev"

// Aviso is one advisory on a version.
type Aviso struct {
	ID        string `json:"id"`
	Resumen   string `json:"resumen,omitempty"`
	Severidad string `json:"severidad,omitempty"`
}

// Client asks OSV.
type Client struct {
	// URL is the API's address (API when empty).
	URL  string
	HTTP *http.Client
	// Casa says it asks the mirror at home (EnCasa), for the start-up line
	// and «What leaves here».
	Casa bool
}

// Avisos are the advisories on version of name in ecosystem (npm, PyPI,
// Go, crates.io): at most 20, without repeats.
func (c *Client) Avisos(ctx context.Context, ecosystem, name, version string) ([]Aviso, error) {
	a, _, err := c.AvisosFuente(ctx, ecosystem, name, version)
	return a, err
}

// AvisosFuente is Avisos with what it looked at: a mirror says the date of
// its dump, and a mirror with no dump of the ecosystem answers
// ErrSinVolcado (never an empty list, which would read as clean).
func (c *Client) AvisosFuente(ctx context.Context, ecosystem, name, version string) ([]Aviso, Fuente, error) {
	var f Fuente
	version = strings.TrimLeft(strings.TrimSpace(version), "=^~v")
	if ecosystem == "Go" && !strings.HasPrefix(version, "v") {
		version = "v" + version // OSV's Go versions keep their v
	}
	if name == "" || version == "" {
		return nil, f, nil
	}
	body, _ := json.Marshal(map[string]any{"version": version, "package": map[string]string{"name": name, "ecosystem": ecosystem}})
	var out struct {
		Vulns []struct {
			ID               string `json:"id"`
			Summary          string `json:"summary"`
			DatabaseSpecific struct {
				Severity string `json:"severity"`
			} `json:"database_specific"`
		} `json:"vulns"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/query", body, &out, &f); err != nil {
		if slices.Contains(f.Faltan, ecosystem) {
			return nil, f, fmt.Errorf("%w: %s", ErrSinVolcado, ecosystem)
		}
		return nil, f, err
	}
	var avisos []Aviso
	seen := map[string]bool{}
	for _, v := range out.Vulns {
		if v.ID == "" || seen[v.ID] || len(avisos) >= 20 {
			continue
		}
		seen[v.ID] = true
		avisos = append(avisos, Aviso{ID: v.ID, Resumen: recortar(v.Summary), Severidad: strings.ToLower(v.DatabaseSpecific.Severity)})
	}
	return avisos, f, nil
}
