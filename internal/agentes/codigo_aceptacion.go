package agentes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
)

// frasesStore is the store of an encargo's phrases (Ruta 294).
type frasesStore interface {
	FrasesAMano(ctx context.Context, id, keyID int64, why map[int]string) error
}

var byHandSchema = map[string]any{"type": "array", "description": "the things the person will check that no test can prove, if the encargo lists them",
	"items": map[string]any{"type": "object", "required": []string{"phrase", "why"}, "properties": map[string]any{
		"phrase": map[string]any{"type": "integer", "description": "its number"},
		"why":    map[string]any{"type": "string", "description": "why no test proves it, and what the person should look at"}}}}

// frases tells the model how the person will know the encargo is done, and
// how each is proven.
func (j *job) frases() string {
	if len(j.e.Acceptance) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nThe person will know it is done when:\n")
	for _, f := range j.e.Acceptance {
		fmt.Fprintf(&b, "%d. %s (test mark: %s)\n", f.N, f.Text, pruebas.Marca(j.e.ID, f.N))
	}
	if j.e.Infra {
		b.WriteString("No test of rendimiento can prove them in this repository: name each in deliver's by_hand, with how the person checks it once the change is applied.\n")
		return b.String()
	}
	b.WriteString("Write one test for each among the app's own tests (tests: in its rendimiento.yaml), with its mark in the test's name, checking what the phrase says and no less: the platform runs them against your branch's preview copy and shows the person each result. If the app has no own tests or copies, or no test can prove one, name it in deliver's by_hand with why.\n")
	return b.String()
}

// dejarAMano notes the phrases the model leaves to the person; it answers
// what is wrong with them, or "".
func (j *job) dejarAMano(ctx context.Context, input json.RawMessage) string {
	st, ok := j.c.Store.(frasesStore)
	if !ok || len(j.e.Acceptance) == 0 {
		return ""
	}
	var in struct {
		ByHand []struct {
			Phrase int    `json:"phrase"`
			Why    string `json:"why"`
		} `json:"by_hand"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "by_hand must be a list of {phrase, why}"
	}
	why := map[int]string{}
	for _, h := range in.ByHand {
		if strings.TrimSpace(h.Why) == "" {
			return fmt.Sprintf("say why no test proves phrase %d, and what the person should look at", h.Phrase)
		}
		why[h.Phrase] = truncate(strings.TrimSpace(h.Why), 500)
	}
	if err := st.FrasesAMano(context.WithoutCancel(ctx), j.e.ID, j.key.ID, why); err != nil {
		return "could not note what the person looks at: " + err.Error()
	}
	return ""
}
