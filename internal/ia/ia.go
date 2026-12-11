// Package ia is the AI gateway: every call the platform makes to a model
// goes through it. It picks the provider by organization (the local model,
// the organization's own key, or the platform's key within the operator's
// allowance), keeps each organization and the platform under their monthly
// caps (falling back to the local model when a cap is reached), and records
// every call with its tokens and cost.
package ia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Message is one turn of a conversation: role user or assistant.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is what to ask a model.
type Request struct {
	System   string
	Messages []Message
	// MaxTokens bounds the answer (default 1024, at most 4096): a call can
	// pass a cap only by one answer's worth.
	MaxTokens int
}

// Response is a model's answer and what it cost.
type Response struct {
	Text         string `json:"text"`
	Provider     string `json:"provider"` // who paid: local, own or platform
	Model        string `json:"model"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	CostMicros   int64  `json:"costMicros"`
	// Note says why the call went to the local model instead (a cap was
	// reached, no key), if it did.
	Note string `json:"note,omitempty"`
}

// ErrSoloLocal is a call about an app whose data does not leave, with no
// local model to answer it (encargo 120): it is not sent anywhere else.
var ErrSoloLocal = errors.New("this app's data does not leave and there is no local model: AI_LOCAL_URL is not set up")

type soloLocalKey struct{}

// SoloLocal marks a call about an app whose data does not leave: only the
// local model answers it, whatever the organization or the agent chose,
// and with no local model it is not made (ErrSoloLocal).
func SoloLocal(ctx context.Context) context.Context {
	return context.WithValue(ctx, soloLocalKey{}, true)
}

// EsSoloLocal reports whether a call was marked SoloLocal.
func EsSoloLocal(ctx context.Context) bool {
	v, _ := ctx.Value(soloLocalKey{}).(bool)
	return v
}

// ErrNoModel is a call with nowhere to go: the chosen provider cannot be
// used and there is no local model.
var ErrNoModel = errors.New("no model is available: the local model is not set up and the chosen provider cannot be used")

// Store is what the gateway keeps and reads (the platform's store).
type Store interface {
	AISettingsOf(ctx context.Context, orgID int64) (store.AISettings, error)
	AISpent(ctx context.Context, orgID int64, now time.Time) (own, platform int64, err error)
	AIPlatformSpent(ctx context.Context, now time.Time) (int64, error)
	RecordAIUsage(ctx context.Context, u store.AIUsage) error
}

// Keys holds organizations' own API keys (never in the database).
type Keys interface {
	OrgKey(ctx context.Context, orgID int64) (string, error)
}

// Gateway is the AI gateway.
type Gateway struct {
	Store Store
	Keys  Keys
	// LocalURL is the local model's Ollama (empty: no local model), and
	// LocalModel its model.
	LocalURL, LocalModel string
	// Local, when set, says the local model now: the live settings
	// AI_LOCAL_URL and AI_LOCAL_MODEL, which the AI page saves. It wins
	// over LocalURL and LocalModel.
	Local func() (url, model string)
	// PlatformKey is the platform's Anthropic key (empty: none), used by
	// organizations the operator gives an allowance; PlatformModel its
	// model, and PlatformCapMicros the platform's monthly cap across all.
	PlatformKey       string
	PlatformModel     string
	PlatformCapMicros int64
	// PlatformCap, when set, says the platform's monthly cap now: the live
	// setting AI_PLATFORM_CAP, which the AI page saves (and raises with the
	// allowances). It wins over PlatformCapMicros.
	PlatformCap func() int64
	// Prices per model; Default when nil.
	Prices map[string]Price
	HTTP   *http.Client
	// AnthropicURL replaces Anthropic's API address (tests).
	AnthropicURL string
	// Fuera, when set, refuses an address outside (the mode «nothing
	// external», NADA_EXTERNO=1): id is the dependency, variable the
	// setting that points it elsewhere. A provider it refuses is never
	// called: the local model answers, and the note says why; a local
	// model it refuses is no model.
	Fuera func(ctx context.Context, id, address, variable string) error
	// Trampas checks every conversation before it reaches a model
	// (trampas.Revisor, decision 276): one that holds a honeytoken is cut,
	// and its error says so. nil: not checked.
	Trampas interface {
		Revisar(ctx context.Context, orgID int64, source, texto string) error
	}
	now func() time.Time
	// newKey is a platform key changed while the platform runs
	// (SetPlatformKey); it wins over PlatformKey.
	newKey atomic.Pointer[string]
}

// SetPlatformKey makes the gateway use another platform key from now on,
// without a restart (a key changed on the Environment page).
func (g *Gateway) SetPlatformKey(key string) { g.newKey.Store(&key) }

// PlatformKeyNow is the platform's key in use ("" when there is none).
func (g *Gateway) PlatformKeyNow() string {
	if k := g.newKey.Load(); k != nil {
		return *k
	}
	return g.PlatformKey
}

// ProbarLlave asks Anthropic, with key, for the model the platform uses
// (GET /v1/models/{model}): it answers only when the key works and can use
// that model, and it costs nothing.
func ProbarLlave(ctx context.Context, h *http.Client, url, key, model string) error {
	if h == nil {
		h = &http.Client{Timeout: 20 * time.Second}
	}
	u := strings.TrimRight(or(url, "https://api.anthropic.com"), "/") + "/v1/models/" + or(model, DefaultAnthropicModel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	res, err := h.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		var e struct {
			Error struct{ Type, Message string } `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			return fmt.Errorf("anthropic answered %d: %s", res.StatusCode, e.Error.Message)
		}
		return fmt.Errorf("anthropic answered %d", res.StatusCode)
	}
	return nil
}

// PlatformCapNow is what the platform's key may spend this month, across
// every organization, in millionths of a dollar.
func (g *Gateway) PlatformCapNow() int64 {
	if g.PlatformCap != nil {
		return g.PlatformCap()
	}
	return g.PlatformCapMicros
}

// LocalNow is the local model's Ollama and model now ("" address: there is
// no local model).
func (g *Gateway) LocalNow() (url, model string) {
	url, model = g.LocalURL, g.LocalModel
	if g.Local != nil {
		url, model = g.Local()
	}
	return url, or(model, DefaultLocalModel)
}

// Default models.
const (
	DefaultLocalModel     = "qwen3.5:4b"
	DefaultAnthropicModel = "claude-haiku-5-5"
)

// Price is a model's price in millionths of a dollar per million tokens.
type Price struct{ In, Out int64 }

// DefaultPrices are Anthropic's list prices (October 2026); a model not
// listed is measured at zero, so set a price for it before giving it a cap.
var DefaultPrices = map[string]Price{
	"claude-haiku-5-5":  {In: 100_000, Out: 500_000},
	"claude-sonnet-5-5": {In: 2_000_000, Out: 10_000_000},
	"claude-opus-5-5":   {In: 5_000_000, Out: 25_000_000},
}

// cost is a call's price, rounded up to the next millionth of a dollar.
func (g *Gateway) cost(model string, in, out int64) int64 {
	prices := g.Prices
	if prices == nil {
		prices = DefaultPrices
	}
	p := prices[model]
	return int64(math.Ceil((float64(in)*float64(p.In) + float64(out)*float64(p.Out)) / 1e6))
}

// Price is what in and out tokens of a model cost, in millionths of a
// dollar (what an estimate of work is priced at).
func (g *Gateway) Price(model string, in, out int64) int64 { return g.cost(model, in, out) }

func (g *Gateway) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

func (g *Gateway) http() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return &http.Client{Timeout: 3 * time.Minute}
}

// target is where a call goes and who pays.
type target struct {
	provider string // local, own or platform
	client   modelClient
	model    string
}

// choose picks the organization's provider, or the local model with the
// reason when that one cannot be used (no key, a cap reached).
func (g *Gateway) choose(ctx context.Context, set store.AISettings) (target, string, error) {
	localURL, localModel := g.LocalNow()
	local := target{provider: store.AILocal, client: ollama{url: localURL, http: g.http()}, model: localModel}
	spentOwn, spentPlatform, err := g.Store.AISpent(ctx, set.OrgID, g.clock())
	if err != nil {
		return target{}, "", err
	}
	anthropicURL := or(g.AnthropicURL, "https://api.anthropic.com")
	switch set.Provider {
	case store.AIOwn:
		address := anthropicURL
		if set.Kind == "openai" {
			address = set.BaseURL
		}
		key, err := g.Keys.OrgKey(ctx, set.OrgID)
		if err == nil && key != "" {
			if rech := g.fuera(ctx, "ia-org", address, ""); rech != nil {
				return local, rech.Error(), nil
			}
		}
		switch {
		case err != nil || key == "":
			return local, "the organization's key is not set", nil
		case spentOwn >= set.CapMicros:
			return local, fmt.Sprintf("the organization's monthly cap (%s) was reached", Dollars(set.CapMicros)), nil
		case set.Kind == "openai":
			return target{provider: store.AIOwn, client: openai{base: set.BaseURL, key: key, http: g.http()}, model: set.Model}, "", nil
		default:
			return target{provider: store.AIOwn, client: anthropic{url: g.AnthropicURL, key: key, http: g.http()}, model: or(set.Model, DefaultAnthropicModel)}, "", nil
		}
	case store.AIPlatform:
		limit := min(set.CapMicros, set.AllowanceMicros)
		if g.PlatformKeyNow() != "" {
			if rech := g.fuera(ctx, "ia", anthropicURL, "AI_PLATFORM_KEY"); rech != nil {
				return local, rech.Error(), nil
			}
		}
		total, err := g.Store.AIPlatformSpent(ctx, g.clock())
		switch {
		case err != nil:
			return target{}, "", err
		case g.PlatformKeyNow() == "":
			return local, "the platform has no AI key", nil
		case spentPlatform >= limit:
			return local, fmt.Sprintf("this organization's share of the platform's AI (%s this month) was reached", Dollars(limit)), nil
		case total >= g.PlatformCapNow():
			return local, "the platform's monthly AI budget was reached", nil
		default:
			return target{provider: store.AIPlatform, client: anthropic{url: g.AnthropicURL, key: g.PlatformKeyNow(), http: g.http()}, model: or(g.PlatformModel, DefaultAnthropicModel)}, "", nil
		}
	}
	return local, "", nil
}

// Complete asks a model for an organization, from source (a feature, or an
// agent key's name), and records the call. When the organization's
// provider cannot be used, or fails, the local model answers and Note says
// why.
func (g *Gateway) Complete(ctx context.Context, orgID int64, source string, req Request) (Response, error) {
	return g.complete(ctx, orgID, source, "", req)
}

// CompleteVia asks a given provider for the organization (own or platform:
// an escalation to a stronger model) instead of the one it chose, with the
// same caps and the same fall back to the local model.
func (g *Gateway) CompleteVia(ctx context.Context, orgID int64, source, provider string, req Request) (Response, error) {
	return g.complete(ctx, orgID, source, provider, req)
}

func (g *Gateway) complete(ctx context.Context, orgID int64, source, provider string, req Request) (Response, error) {
	if g.Trampas != nil {
		var b strings.Builder
		b.WriteString(req.System)
		for _, m := range req.Messages {
			b.WriteString("\n")
			b.WriteString(m.Content)
		}
		if err := g.Trampas.Revisar(ctx, orgID, source, b.String()); err != nil {
			return Response{}, err
		}
	}
	switch {
	case req.MaxTokens <= 0:
		req.MaxTokens = 1024
	case req.MaxTokens > 4096:
		req.MaxTokens = 4096
	}
	set, err := g.Store.AISettingsOf(ctx, orgID)
	if err != nil {
		return Response{}, err
	}
	if provider != "" {
		set.Provider = provider
	} else if p := set.Agentes[source]; p == store.AILocal || p == store.AIOwn || p == store.AIPlatform {
		set.Provider = p // the provider chosen for this agent (encargo 120)
	}
	if EsSoloLocal(ctx) {
		if url, _ := g.LocalNow(); url == "" {
			return Response{}, ErrSoloLocal
		}
		set.Provider = store.AILocal
	}
	t, note, err := g.choose(ctx, set)
	if err != nil {
		return Response{}, err
	}
	res, err := g.call(ctx, orgID, source, t, req, note)
	if err != nil && t.provider != store.AILocal {
		// The provider failed: the local model answers instead.
		local, _, _ := g.choose(ctx, store.AISettings{OrgID: orgID, Provider: store.AILocal})
		return g.call(ctx, orgID, source, local, req, "the "+t.provider+" model failed: "+err.Error())
	}
	return res, err
}

// call asks one target and records it.
func (g *Gateway) call(ctx context.Context, orgID int64, source string, t target, req Request, note string) (Response, error) {
	if url, _ := g.LocalNow(); t.provider == store.AILocal && url == "" {
		return Response{Note: note}, ErrNoModel
	} else if t.provider == store.AILocal {
		if err := g.fuera(ctx, "ia-local", url, "AI_LOCAL_URL"); err != nil {
			return Response{Note: note}, fmt.Errorf("%w (%s)", ErrNoModel, err.Error())
		}
	}
	text, in, out, err := t.client.complete(ctx, t.model, req)
	res := Response{Text: text, Provider: t.provider, Model: t.model, InputTokens: in, OutputTokens: out, Note: note}
	if t.provider != store.AILocal {
		res.CostMicros = g.cost(t.model, in, out)
	}
	u := store.AIUsage{OrgID: orgID, Source: source, Provider: t.provider, Model: t.model, InputTokens: in, OutputTokens: out,
		CostMicros: res.CostMicros, OK: err == nil, Note: note}
	if err != nil {
		u.Note = err.Error()
	}
	if rerr := g.Store.RecordAIUsage(context.WithoutCancel(ctx), u); rerr != nil && err == nil {
		err = rerr
	}
	return res, err
}

// fuera is Fuera, nil when it is not set.
func (g *Gateway) fuera(ctx context.Context, id, address, variable string) error {
	if g.Fuera == nil {
		return nil
	}
	return g.Fuera(ctx, id, address, variable)
}

// Dollars writes millionths of a dollar as dollars: $0.15, $5.00.
func Dollars(micros int64) string {
	return fmt.Sprintf("$%.2f", float64(micros)/1e6)
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
