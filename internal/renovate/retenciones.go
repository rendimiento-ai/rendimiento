package renovate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Retenciones (encargo 143) ----
//
// Each live retention of an app is a rule in its renovate.json:
// packageRules with the dependency's name and the versions Renovate may
// still propose (allowedVersions), so it stops proposing the one held back.
// rendimiento's rules carry a description that starts with ReglaPrefijo:
// writing the rules replaces those and leaves every other one as it was.

// ConfigFiles are the files Renovate reads its configuration from, in the
// order it looks for them; the first one there is the one rendimiento
// writes. A repository with none gets renovate.json.
var ConfigFiles = []string{"renovate.json", "renovate.json5", ".github/renovate.json", ".github/renovate.json5",
	".gitlab/renovate.json", ".gitlab/renovate.json5", ".renovaterc", ".renovaterc.json", ".renovaterc.json5"}

// ReglaPrefijo starts the description of every rule rendimiento writes.
const ReglaPrefijo = "rendimiento: retención #"

// ErrNoJSON is a configuration rendimiento cannot rewrite without losing
// something (JSON5, comments): its rule is added by hand.
var ErrNoJSON = errors.New("the Renovate configuration is not plain JSON (JSON5 or comments): add the rule by hand")

// ReglaRenovate is one of Renovate's packageRules.
type ReglaRenovate struct {
	Description       string   `json:"description"`
	MatchPackageNames []string `json:"matchPackageNames"`
	AllowedVersions   string   `json:"allowedVersions"`
}

// Regla is the Renovate rule of one retention.
func Regla(r store.Retencion) ReglaRenovate {
	desc := fmt.Sprintf("%s%d (%s): %s", ReglaPrefijo, r.ID, r.Decision, unaLinea(r.Razon, 200))
	return ReglaRenovate{Description: desc, MatchPackageNames: []string{r.Dependencia}, AllowedVersions: r.Permitidas}
}

// ReglaJSON is a retention's rule as JSON, for a person to add by hand.
func ReglaJSON(r store.Retencion) ([]byte, error) { return sinEscapar(Regla(r)) }

// ConReglas is the configuration raw (nil: there is none) with
// rendimiento's rules set to the live retentions holds: the earlier ones
// taken out, the others left in their place, and the rest of the file in
// its order.
func ConReglas(path string, raw []byte, holds []store.Retencion) ([]byte, error) {
	if strings.HasSuffix(path, ".json5") {
		return nil, ErrNoJSON
	}
	var fields []campo
	if len(bytes.TrimSpace(raw)) == 0 {
		fields = []campo{
			{"$schema", json.RawMessage(`"https://docs.renovatebot.com/renovate-schema.json"`)},
			{"extends", json.RawMessage(`["config:recommended"]`)},
		}
	} else {
		var err error
		if fields, err = leerObjeto(raw); err != nil {
			return nil, ErrNoJSON
		}
	}
	var rules []json.RawMessage
	at := -1
	for i, f := range fields {
		if f.k == "packageRules" {
			at = i
			if err := json.Unmarshal(f.v, &rules); err != nil {
				return nil, ErrNoJSON
			}
		}
	}
	kept := []json.RawMessage{}
	for _, r := range rules {
		var d struct {
			Description any `json:"description"`
		}
		_ = json.Unmarshal(r, &d)
		if s, ok := d.Description.(string); ok && strings.HasPrefix(s, ReglaPrefijo) {
			continue
		}
		kept = append(kept, r)
	}
	holds = slices.Clone(holds)
	slices.SortFunc(holds, func(a, b store.Retencion) int { return int(a.ID - b.ID) })
	for _, h := range holds {
		if !h.Viva() {
			continue
		}
		b, err := sinEscapar(Regla(h))
		if err != nil {
			return nil, err
		}
		kept = append(kept, b)
	}
	v, err := sinEscapar(kept)
	if err != nil {
		return nil, err
	}
	switch {
	case at >= 0 && len(kept) == 0:
		fields = append(fields[:at], fields[at+1:]...)
	case at >= 0:
		fields[at].v = v
	case len(kept) > 0:
		fields = append(fields, campo{"packageRules", v})
	}
	return escribirObjeto(fields)
}

// Reglas are the retentions' ids whose rules a configuration holds.
func Reglas(raw []byte) []int64 {
	var c struct {
		PackageRules []struct {
			Description string `json:"description"`
		} `json:"packageRules"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return nil
	}
	ids := []int64{}
	for _, r := range c.PackageRules {
		var id int64
		if rest, ok := strings.CutPrefix(r.Description, ReglaPrefijo); ok {
			if _, err := fmt.Sscanf(rest, "%d", &id); err == nil {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

type campo struct {
	k string
	v json.RawMessage
}

// leerObjeto reads a JSON object's members in their order.
func leerObjeto(raw []byte) ([]campo, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, ErrNoJSON
	}
	var out []campo
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, ok := t.(string)
		if !ok {
			return nil, ErrNoJSON
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, campo{k, v})
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, ErrNoJSON
	}
	if _, err := dec.Token(); err == nil {
		return nil, ErrNoJSON // something after the object
	}
	return out, nil
}

// escribirObjeto writes the members back, indented by two spaces.
func escribirObjeto(fields []campo) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, f := range fields {
		k, _ := json.Marshal(f.k)
		b.WriteString("  ")
		b.Write(k)
		b.WriteString(": ")
		if err := json.Indent(&b, f.v, "  ", "  "); err != nil {
			return nil, err
		}
		if i < len(fields)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("}\n")
	return b.Bytes(), nil
}

// sinEscapar is v as JSON with < and > as they are: a rule reads
// "<3", not "\u003c3".
func sinEscapar(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func unaLinea(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
