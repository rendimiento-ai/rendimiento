// Package osv asks OSV (osv.dev, or a mirror of it) for the security
// advisories on a version of a dependency (encargo 143, Renovate 4): a
// dependency update's report says which ones the version kept has and
// which the new one has. In the mode «nothing external» nobody makes a
// Client, and the report says the advisories were not looked at.
package osv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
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
}

// Avisos are the advisories on version of name in ecosystem (npm, PyPI,
// Go, crates.io): at most 20, without repeats.
func (c *Client) Avisos(ctx context.Context, ecosystem, name, version string) ([]Aviso, error) {
	version = strings.TrimLeft(strings.TrimSpace(version), "=^~v")
	if ecosystem == "Go" && !strings.HasPrefix(version, "v") {
		version = "v" + version // OSV's Go versions keep their v
	}
	if name == "" || version == "" {
		return nil, nil
	}
	body, _ := json.Marshal(map[string]any{"version": version, "package": map[string]string{"name": name, "ecosystem": ecosystem}})
	url := strings.TrimRight(c.URL, "/")
	if url == "" {
		url = API
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/query", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("osv: %s", res.Status)
	}
	var out struct {
		Vulns []struct {
			ID               string `json:"id"`
			Summary          string `json:"summary"`
			DatabaseSpecific struct {
				Severity string `json:"severity"`
			} `json:"database_specific"`
		} `json:"vulns"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, err
	}
	var avisos []Aviso
	seen := map[string]bool{}
	for _, v := range out.Vulns {
		if v.ID == "" || seen[v.ID] || len(avisos) >= 20 {
			continue
		}
		seen[v.ID] = true
		s := v.Summary
		if r := []rune(s); len(r) > 200 {
			s = string(r[:200]) + "…"
		}
		avisos = append(avisos, Aviso{ID: v.ID, Resumen: s, Severidad: strings.ToLower(v.DatabaseSpecific.Severity)})
	}
	return avisos, nil
}
