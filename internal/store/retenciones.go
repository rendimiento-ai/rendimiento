package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---- Retenciones (encargo 143, Renovate 4) ----
//
// When an app decides to wait for a dependency update, or not to take it,
// it keeps a retention: which dependency, which versions Renovate may still
// propose (allowedVersions), the reason and its evidence, who decided and
// when it is looked at again. Each live retention becomes a Renovate rule
// in the app's renovate.json, on a branch the person merges; lifting it
// opens the branch that takes the rule out.

// The decisions a retention keeps.
const (
	RetencionEsperar = "esperar"  // wait: the version is taken later
	RetencionNoTomar = "no_tomar" // not taken
)

// When a retention is looked at again.
const (
	RevisarAviso   = "aviso"   // a security advisory on the version kept
	RevisarFecha   = "fecha"   // a date
	RevisarVersion = "version" // a version that says it fixes the reason
)

// ErrRetencionViva is a second live retention for the same dependency.
var ErrRetencionViva = errors.New("the dependency is already held; lift that retention first")

// Retencion is one dependency an app holds back.
type Retencion struct {
	ID          int64  `json:"id"`
	OrgID       int64  `json:"-"`
	AppID       int64  `json:"appId"`
	Dependencia string `json:"dependencia"`
	// Permitidas is Renovate's allowedVersions for it ("<3").
	Permitidas string `json:"permitidas"`
	// Retenida is the version held back ("3.0.0"), when there is one.
	Retenida       string     `json:"retenida,omitempty"`
	Decision       string     `json:"decision"`
	Razon          string     `json:"razon"`
	Evidencia      string     `json:"evidencia,omitempty"`
	RunID          *int64     `json:"runId,omitempty"`
	Revisar        string     `json:"revisar"`
	RevisarFecha   *time.Time `json:"revisarFecha,omitempty"`
	RevisarVersion string     `json:"revisarVersion,omitempty"`
	Quien          string     `json:"quien"`
	// Rama is the branch that writes its rule into renovate.json.
	Rama           string     `json:"rama,omitempty"`
	LevantadaAt    *time.Time `json:"levantadaAt,omitempty"`
	LevantadaPor   string     `json:"levantadaPor,omitempty"`
	LevantadaRazon string     `json:"levantadaRazon,omitempty"`
	RamaLevantar   string     `json:"ramaLevantar,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// RetencionHecha is a retention kept or lifted, and the branch that writes
// its rule: Enlace empty when the configuration did not change, Nota why
// (or what the person does by hand).
type RetencionHecha struct {
	Retencion
	Enlace string `json:"enlace,omitempty"`
	Nota   string `json:"nota,omitempty"`
}

// Viva reports whether the retention still holds.
func (r Retencion) Viva() bool { return r.LevantadaAt == nil }

const retencionCols = `id, org_id, app_id, dependencia, permitidas, retenida, decision, razon, evidencia, run_id, revisar, revisar_fecha,
	revisar_version, quien, rama, levantada_at, levantada_por, levantada_razon, rama_levantar, created_at`

func scanRetencion(row pgx.Row) (Retencion, error) {
	var r Retencion
	err := row.Scan(&r.ID, &r.OrgID, &r.AppID, &r.Dependencia, &r.Permitidas, &r.Retenida, &r.Decision, &r.Razon, &r.Evidencia, &r.RunID,
		&r.Revisar, &r.RevisarFecha, &r.RevisarVersion, &r.Quien, &r.Rama, &r.LevantadaAt, &r.LevantadaPor, &r.LevantadaRazon,
		&r.RamaLevantar, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// CrearRetencion keeps a retention: ErrRetencionViva when the dependency is
// already held.
func (s *Store) CrearRetencion(ctx context.Context, r Retencion) (Retencion, error) {
	if r.Revisar == "" {
		r.Revisar = RevisarAviso
	}
	out, err := scanRetencion(s.pool.QueryRow(ctx, `INSERT INTO retenciones (org_id, app_id, dependencia, permitidas, retenida, decision, razon,
		evidencia, run_id, revisar, revisar_fecha, revisar_version, quien)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING `+retencionCols,
		orgOr(r.OrgID), r.AppID, r.Dependencia, r.Permitidas, r.Retenida, r.Decision, r.Razon, r.Evidencia, r.RunID, r.Revisar,
		r.RevisarFecha, r.RevisarVersion, r.Quien))
	if IsUniqueViolation(err) {
		return out, ErrRetencionViva
	}
	return out, err
}

// RetencionPorID is one retention.
func (s *Store) RetencionPorID(ctx context.Context, id int64) (Retencion, error) {
	return scanRetencion(s.pool.QueryRow(ctx, `SELECT `+retencionCols+` FROM retenciones WHERE id = $1`, id))
}

// RetencionesDe are an app's retentions, the newest first: the live ones,
// and with lifted those lifted in the last 30 days too.
func (s *Store) RetencionesDe(ctx context.Context, appID int64, lifted bool) ([]Retencion, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+retencionCols+` FROM retenciones
		WHERE app_id = $1 AND (levantada_at IS NULL OR ($2 AND levantada_at > now() - interval '30 days')) ORDER BY id DESC`, appID, lifted)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Retencion, error) { return scanRetencion(r) })
}

// RamaRetencion keeps the branch that wrote (or, lifted, took out) a
// retention's rule.
func (s *Store) RamaRetencion(ctx context.Context, id int64, rama string, levantar bool) error {
	col := "rama"
	if levantar {
		col = "rama_levantar"
	}
	_, err := s.pool.Exec(ctx, `UPDATE retenciones SET `+col+` = $2 WHERE id = $1`, id, rama)
	return err
}

// LevantarRetencion lifts a live retention: ErrNotFound when there is none
// with that id, or it was lifted already.
func (s *Store) LevantarRetencion(ctx context.Context, id int64, who, why string) (Retencion, error) {
	return scanRetencion(s.pool.QueryRow(ctx, `UPDATE retenciones SET levantada_at = now(), levantada_por = $2, levantada_razon = $3
		WHERE id = $1 AND levantada_at IS NULL RETURNING `+retencionCols, id, who, why))
}
