package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// AI providers an organization can choose (see internal/ia).
const (
	AILocal    = "local"    // the platform's local model: free
	AIOwn      = "own"      // the organization's own key: it pays its provider
	AIPlatform = "platform" // the platform's key, within the operator's allowance
)

// AISettings is an organization's choice of AI provider and its caps.
type AISettings struct {
	OrgID    int64  `json:"orgId"`
	Provider string `json:"provider"`
	// Agentes gives some of the platform's agents another provider than
	// the organization's (encargo 120): by agent (its source, "agent:
	// diagnostician"), local, own or platform.
	Agentes map[string]string `json:"agentes"`
	// Kind is anthropic or openai (with provider own); BaseURL is an
	// OpenAI-compatible API's address.
	Kind    string `json:"kind,omitempty"`
	BaseURL string `json:"baseUrl,omitempty"`
	Model   string `json:"model,omitempty"`
	// CapMicros is the organization's monthly cap, in millionths of a
	// dollar; AllowanceMicros what the operator lets it spend of the
	// platform's key.
	CapMicros       int64 `json:"capMicros"`
	AllowanceMicros int64 `json:"allowanceMicros"`
	// AutoDiagnose: the diagnostician agent explains every failed run.
	AutoDiagnose bool `json:"autoDiagnose"`
	// EscalateTo is who answers new failures (nothing alike in the Ruta):
	// "" (nobody: the usual provider), own or platform; at most
	// EscalateLimit times a month.
	EscalateTo    string `json:"escalateTo"`
	EscalateLimit int    `json:"escalateLimit"`
	// EncargoAutoMicros is the most an encargo may be estimated to cost
	// for the platform's AI to take it; above it, it is for the person's
	// own agent.
	EncargoAutoMicros int64 `json:"encargoAutoMicros"`
	// CodeAgent is what the platform's coding agent does: off, asked (only
	// the encargos a person sends it), system (also the cheap ones about a
	// run, which rendimiento opens) or auto (every cheap one).
	CodeAgent string `json:"codeAgent"`
	// CodeConcurrency is how many encargos the coding agent may do at
	// once (1, the default, to MaxCodeConcurrency), never two of one app.
	CodeConcurrency int `json:"codeConcurrency"`
	// CodeRun lets the coding agent run commands (tests, installs, linters)
	// in a sandbox pod with its run tool (on by default).
	CodeRun bool `json:"codeRun"`
	// EstimateLearn: the estimator corrects its price table by what the
	// coding agent really spent (agentes.Learned); false keeps the table.
	EstimateLearn bool `json:"estimateLearn"`
	// AutoEncargo opens an encargo for each failed run once it is
	// explained: off, branches (not the default branch) or all.
	AutoEncargo string `json:"autoEncargo"`
	// Relevo hands a person's comment that its agent did not answer to
	// the coding agent (encargo 177): at once when the agent's key is not
	// in use (no call in RelevoActivaMin minutes, no open cargo), after
	// RelevoPlazoMin minutes when it is.
	Relevo          bool      `json:"relevo"`
	RelevoActivaMin int       `json:"relevoActivaMin"`
	RelevoPlazoMin  int       `json:"relevoPlazoMin"`
	UpdatedBy       string    `json:"updatedBy,omitempty"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// AIUsage is one measured call to a model.
type AIUsage struct {
	ID           int64     `json:"id"`
	OrgID        int64     `json:"orgId"`
	At           time.Time `json:"at"`
	Source       string    `json:"source"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
	InputTokens  int64     `json:"inputTokens"`
	OutputTokens int64     `json:"outputTokens"`
	CostMicros   int64     `json:"costMicros"`
	OK           bool      `json:"ok"`
	Note         string    `json:"note,omitempty"`
}

// AISettingsOf is an organization's AI settings (the defaults when it has
// none yet: the local model, a $1 cap, no allowance).
func (s *Store) AISettingsOf(ctx context.Context, orgID int64) (AISettings, error) {
	a := AISettings{OrgID: orgID}
	err := s.pool.QueryRow(ctx, `SELECT provider, kind, base_url, model, cap_micros, allowance_micros, auto_diagnose, escalate_to, escalate_limit, encargo_auto_micros, code_agent, code_concurrency, code_run, auto_encargo, estimate_learn, updated_by, updated_at, agentes,
			relevo_comentarios, relevo_activa_min, relevo_plazo_min
		FROM ai_settings WHERE org_id = $1`, orgID).Scan(&a.Provider, &a.Kind, &a.BaseURL, &a.Model, &a.CapMicros, &a.AllowanceMicros, &a.AutoDiagnose,
		&a.EscalateTo, &a.EscalateLimit, &a.EncargoAutoMicros, &a.CodeAgent, &a.CodeConcurrency, &a.CodeRun, &a.AutoEncargo, &a.EstimateLearn, &a.UpdatedBy, &a.UpdatedAt, &a.Agentes,
		&a.Relevo, &a.RelevoActivaMin, &a.RelevoPlazoMin)
	if errors.Is(err, pgx.ErrNoRows) {
		return AISettings{OrgID: orgID, Provider: AILocal, CapMicros: 1_000_000, AutoDiagnose: true, EscalateLimit: 10, EncargoAutoMicros: DefaultEncargoAuto, CodeAgent: CodeAgentOff, CodeConcurrency: 1, CodeRun: true, AutoEncargo: AutoEncargoOff, EstimateLearn: true,
			Relevo: true, RelevoActivaMin: DefaultRelevoActivaMin, RelevoPlazoMin: DefaultRelevoPlazoMin}, nil
	}
	return a, err
}

// SaveAISettings stores an organization's choices (not the allowance, which
// is the operator's: see SetAIAllowance).
func (s *Store) SaveAISettings(ctx context.Context, a AISettings, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, provider, kind, base_url, model, cap_micros, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (org_id) DO UPDATE SET provider = $2, kind = $3, base_url = $4, model = $5, cap_micros = $6, updated_by = $7, updated_at = now()`,
		a.OrgID, a.Provider, a.Kind, a.BaseURL, a.Model, a.CapMicros, by)
	return err
}

// SetAIAgentes gives some of the platform's agents their own provider
// (local, own or platform; an agent left out follows the organization's).
func (s *Store) SetAIAgentes(ctx context.Context, orgID int64, agentes map[string]string, by string) error {
	if agentes == nil {
		agentes = map[string]string{}
	}
	b, err := json.Marshal(agentes)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, agentes, updated_by, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (org_id) DO UPDATE SET agentes = $2, updated_by = $3, updated_at = now()`, orgID, string(b), by)
	return err
}

// SetAIAllowance is what the operator lets an organization spend of the
// platform's key each month.
func (s *Store) SetAIAllowance(ctx context.Context, orgID, micros int64, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, allowance_micros, updated_by, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (org_id) DO UPDATE SET allowance_micros = $2, updated_by = $3, updated_at = now()`, orgID, micros, by)
	return err
}

// AIAllowancesTotal is what the operator lets every organization spend of
// the platform's key each month, added up.
func (s *Store) AIAllowancesTotal(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(sum(allowance_micros), 0) FROM ai_settings`).Scan(&n)
	return n, err
}

// RecordAIUsage keeps one call.
func (s *Store) RecordAIUsage(ctx context.Context, u AIUsage) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_usage (org_id, source, provider, model, input_tokens, output_tokens, cost_micros, ok, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, u.OrgID, u.Source, u.Provider, u.Model, u.InputTokens, u.OutputTokens, u.CostMicros, u.OK, u.Note)
	return err
}

// monthStart is the first instant of now's month (UTC): caps are monthly.
func monthStart(now time.Time) time.Time {
	y, m, _ := now.UTC().Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

// AISpent is what an organization spent this month, by who paid: its own
// key, or the platform's.
func (s *Store) AISpent(ctx context.Context, orgID int64, now time.Time) (own, platform int64, err error) {
	err = s.pool.QueryRow(ctx, `SELECT COALESCE(sum(cost_micros) FILTER (WHERE provider = 'own'), 0),
		COALESCE(sum(cost_micros) FILTER (WHERE provider = 'platform'), 0)
		FROM ai_usage WHERE org_id = $1 AND at >= $2`, orgID, monthStart(now)).Scan(&own, &platform)
	return own, platform, err
}

// AIPlatformSpent is what every organization spent of the platform's key
// this month: the operator's bill.
func (s *Store) AIPlatformSpent(ctx context.Context, now time.Time) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(sum(cost_micros), 0) FROM ai_usage WHERE provider = 'platform' AND at >= $1`, monthStart(now)).Scan(&n)
	return n, err
}

// AIUsageOf lists an organization's latest calls.
func (s *Store) AIUsageOf(ctx context.Context, orgID int64, limit int) ([]AIUsage, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, org_id, at, source, provider, model, input_tokens, output_tokens, cost_micros, ok, note
		FROM ai_usage WHERE org_id = $1 ORDER BY at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AIUsage, error) {
		var u AIUsage
		err := r.Scan(&u.ID, &u.OrgID, &u.At, &u.Source, &u.Provider, &u.Model, &u.InputTokens, &u.OutputTokens, &u.CostMicros, &u.OK, &u.Note)
		return u, err
	})
}

// SetEscalation is who answers an organization's new failures ("", own or
// platform), and how many times a month at most.
func (s *Store) SetEscalation(ctx context.Context, orgID int64, to string, limit int, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, escalate_to, escalate_limit, updated_by, updated_at) VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (org_id) DO UPDATE SET escalate_to = $2, escalate_limit = $3, updated_by = $4, updated_at = now()`, orgID, to, limit, by)
	return err
}

// AICalls counts an organization's calls from a source this month (the
// diagnostician's escalations, against their monthly limit).
func (s *Store) AICalls(ctx context.Context, orgID int64, source string, now time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ai_usage WHERE org_id = $1 AND source = $2 AND at >= $3`, orgID, source, monthStart(now)).Scan(&n)
	return n, err
}

// DefaultEncargoAuto is the amount under which an encargo goes to the
// platform's AI: 50 cents.
const DefaultEncargoAuto = 500_000

// SetEncargoAuto is the most an encargo may be estimated to cost for the
// platform's AI to take it.
func (s *Store) SetEncargoAuto(ctx context.Context, orgID, micros int64, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, encargo_auto_micros, updated_by, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (org_id) DO UPDATE SET encargo_auto_micros = $2, updated_by = $3, updated_at = now()`, orgID, micros, by)
	return err
}

// What the platform's coding agent does.
const (
	CodeAgentOff    = "off"
	CodeAgentAsked  = "asked"
	CodeAgentSystem = "system" // also the cheap encargos about a run
	CodeAgentAuto   = "auto"
)

// CodeAgentMode says whether mode is one of the coding agent's.
func CodeAgentMode(mode string) bool {
	switch mode {
	case CodeAgentOff, CodeAgentAsked, CodeAgentSystem, CodeAgentAuto:
		return true
	}
	return false
}

// SetCodeAgent is what the platform's coding agent does for an organization.
func (s *Store) SetCodeAgent(ctx context.Context, orgID int64, mode, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, code_agent, updated_by, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (org_id) DO UPDATE SET code_agent = $2, updated_by = $3, updated_at = now()`, orgID, mode, by)
	return err
}

// SetEstimateLearn turns the estimator's learning on (it corrects its
// table by what the coding agent spent) or off (the fixed table).
func (s *Store) SetEstimateLearn(ctx context.Context, orgID int64, on bool, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, estimate_learn, updated_by, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (org_id) DO UPDATE SET estimate_learn = $2, updated_by = $3, updated_at = now()`, orgID, on, by)
	return err
}

// When an encargo opens by itself for a failed run.
const (
	AutoEncargoOff      = "off"
	AutoEncargoBranches = "branches"
	AutoEncargoAll      = "all"
)

// SetAutoEncargo is when an encargo opens by itself for a failed run.
func (s *Store) SetAutoEncargo(ctx context.Context, orgID int64, mode, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, auto_encargo, updated_by, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (org_id) DO UPDATE SET auto_encargo = $2, updated_by = $3, updated_at = now()`, orgID, mode, by)
	return err
}

// The hand-off of unanswered comments (encargo 177): by default a key is
// in use if it called in the last 30 minutes, and then has 15 to answer.
const (
	DefaultRelevoActivaMin = 30
	DefaultRelevoPlazoMin  = 15
	MaxRelevoMin           = 24 * 60
)

// SetRelevo turns the hand-off of unanswered comments on or off, with
// how recent a key's call makes it in use and how long it then has to
// answer (minutes, 1 to MaxRelevoMin).
func (s *Store) SetRelevo(ctx context.Context, orgID int64, on bool, activaMin, plazoMin int, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ai_settings (org_id, relevo_comentarios, relevo_activa_min, relevo_plazo_min, updated_by, updated_at) VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (org_id) DO UPDATE SET relevo_comentarios = $2, relevo_activa_min = $3, relevo_plazo_min = $4, updated_by = $5, updated_at = now()`,
		orgID, on, activaMin, plazoMin, by)
	return err
}
