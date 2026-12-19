package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/revision"
)

// ---- The platform's security agent (encargo 170, Seguridad 5) ----
//
// What each app runs (its inventory, from its default branch's newest
// review), the advisories the agent found on it or an agent suggested, and
// for each one the apps it affects, with the encargo that fixes each and
// where it stands.

// The states of an advisory.
const (
	SegAbierto    = "abierto"    // found, nobody sent an agent yet
	SegMandado    = "mandado"    // a person sent agents to fix the apps
	SegCerrado    = "cerrado"    // no app is affected any more
	SegDescartado = "descartado" // a person set it aside
)

// The states of an affected app.
const (
	SegAppAfectada   = "afectada"   // affected, no agent sent yet
	SegAppArreglando = "arreglando" // an agent works on it
	SegAppLista      = "lista"      // its branch passed: a person can integrate it
	SegAppIntegrando = "integrando" // a person integrated it: it is deploying
	SegAppDesplegada = "desplegada" // its default branch no longer runs the version
	SegAppConOtro    = "con_otro"   // it failed and passed to another agent
	SegAppFallo      = "fallo"      // it failed every time: a person looks at it
)

// Where an advisory came from.
const (
	SegFuenteOSV    = "osv"
	SegFuenteAgente = "agente"
)

// Inventario is what an app runs.
type Inventario struct {
	AppID   int64          `json:"appId"`
	OrgID   int64          `json:"orgId"`
	App     string         `json:"app"`
	RunID   *int64         `json:"runId,omitempty"`
	SHA     string         `json:"sha"`
	Deps    []revision.Dep `json:"deps"`
	LeidoAt time.Time      `json:"leidoAt"`
}

// SegAviso is an advisory on a package (or a runtime) in an organization.
type SegAviso struct {
	ID            int64      `json:"id"`
	OrgID         int64      `json:"-"`
	Aviso         string     `json:"aviso"`
	Alias         []string   `json:"alias"`
	Ecosistema    string     `json:"ecosistema"`
	Paquete       string     `json:"paquete"`
	Rango         string     `json:"rango,omitempty"`
	Gravedad      string     `json:"gravedad"`
	Resumen       string     `json:"resumen,omitempty"`
	Arreglo       string     `json:"arreglo,omitempty"`
	Fuente        string     `json:"fuente"`
	SugeridoPor   string     `json:"sugeridoPor,omitempty"`
	Razon         string     `json:"razon,omitempty"`
	Urgencia      string     `json:"urgencia,omitempty"`
	Estado        string     `json:"estado"`
	MandadoPor    string     `json:"mandadoPor,omitempty"`
	MandadoAt     *time.Time `json:"mandadoAt,omitempty"`
	DesplegadoPor string     `json:"desplegadoPor,omitempty"`
	DesplegadoAt  *time.Time `json:"desplegadoAt,omitempty"`
	CostoMicros   int64      `json:"costoMicros"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	Apps          []SegApp   `json:"apps"`
}

// SegApp is an app an advisory affects.
type SegApp struct {
	AvisoID     int64     `json:"-"`
	AppID       int64     `json:"appId"`
	App         string    `json:"app"`
	Version     string    `json:"version"`
	Archivo     string    `json:"archivo,omitempty"`
	RetencionID *int64    `json:"retencionId,omitempty"`
	Estado      string    `json:"estado"`
	EncargoID   *int64    `json:"encargoId,omitempty"`
	Intentos    int       `json:"intentos"`
	RunID       *int64    `json:"runId,omitempty"`
	Nota        string    `json:"nota,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// GuardarInventario keeps what an app runs, read from a run of its default
// branch (again: the newest stays).
func (s *Store) GuardarInventario(ctx context.Context, appID, runID int64, sha string, deps []revision.Dep) error {
	if deps == nil {
		deps = []revision.Dep{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO app_inventario (app_id, run_id, sha, deps) VALUES ($1, $2, $3, $4)
		ON CONFLICT (app_id) DO UPDATE SET run_id = EXCLUDED.run_id, sha = EXCLUDED.sha, deps = EXCLUDED.deps, leido_at = now()
		WHERE app_inventario.run_id IS NULL OR app_inventario.run_id <= EXCLUDED.run_id`, appID, runID, sha, deps)
	return err
}

// Inventarios are what the apps run: every organization's (orgID 0) or
// one's.
func (s *Store) Inventarios(ctx context.Context, orgID int64) ([]Inventario, error) {
	rows, err := s.pool.Query(ctx, `SELECT i.app_id, a.org_id, a.name, i.run_id, i.sha, i.deps, i.leido_at
		FROM app_inventario i JOIN apps a ON a.id = i.app_id
		WHERE $1 = 0 OR a.org_id = $1 ORDER BY a.org_id, a.name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Inventario{}
	for rows.Next() {
		var i Inventario
		if err := rows.Scan(&i.AppID, &i.OrgID, &i.App, &i.RunID, &i.SHA, &i.Deps, &i.LeidoAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

const segAvisoCols = `id, org_id, aviso, alias, ecosistema, paquete, rango, gravedad, resumen, arreglo, fuente, sugerido_por, razon, urgencia,
	estado, mandado_por, mandado_at, desplegado_por, desplegado_at, costo_micros, created_at, updated_at`

func scanSegAviso(row pgx.Row) (SegAviso, error) {
	var a SegAviso
	err := row.Scan(&a.ID, &a.OrgID, &a.Aviso, &a.Alias, &a.Ecosistema, &a.Paquete, &a.Rango, &a.Gravedad, &a.Resumen, &a.Arreglo,
		&a.Fuente, &a.SugeridoPor, &a.Razon, &a.Urgencia, &a.Estado, &a.MandadoPor, &a.MandadoAt, &a.DesplegadoPor, &a.DesplegadoAt,
		&a.CostoMicros, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// GuardarAvisoSeguridad adds an advisory, or brings one already known up to date
// (its severity, summary, fix), and says whether it is new or opened again:
// one closed that affects an app again opens again; one a person set aside
// stays aside.
func (s *Store) GuardarAvisoSeguridad(ctx context.Context, a SegAviso) (SegAviso, bool, error) {
	if a.Alias == nil {
		a.Alias = []string{}
	}
	if a.Fuente == "" {
		a.Fuente = SegFuenteOSV
	}
	if a.Gravedad == "" {
		a.Gravedad = "media"
	}
	var nuevo bool
	row := s.pool.QueryRow(ctx, `WITH antes AS (SELECT estado FROM seguridad_avisos WHERE org_id = $1 AND aviso = $2 AND ecosistema = $4 AND paquete = $5)
		INSERT INTO seguridad_avisos (org_id, aviso, alias, ecosistema, paquete, rango, gravedad, resumen, arreglo, fuente, sugerido_por, razon, urgencia)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (org_id, aviso, ecosistema, paquete) DO UPDATE SET
			alias = EXCLUDED.alias, rango = CASE WHEN EXCLUDED.rango <> '' THEN EXCLUDED.rango ELSE seguridad_avisos.rango END,
			gravedad = EXCLUDED.gravedad,
			resumen = CASE WHEN EXCLUDED.resumen <> '' THEN EXCLUDED.resumen ELSE seguridad_avisos.resumen END,
			arreglo = CASE WHEN EXCLUDED.arreglo <> '' THEN EXCLUDED.arreglo ELSE seguridad_avisos.arreglo END,
			razon = CASE WHEN EXCLUDED.razon <> '' THEN EXCLUDED.razon ELSE seguridad_avisos.razon END,
			urgencia = CASE WHEN EXCLUDED.urgencia <> '' THEN EXCLUDED.urgencia ELSE seguridad_avisos.urgencia END,
			sugerido_por = CASE WHEN seguridad_avisos.sugerido_por = '' THEN EXCLUDED.sugerido_por ELSE seguridad_avisos.sugerido_por END,
			estado = CASE WHEN seguridad_avisos.estado = 'cerrado' THEN 'abierto' ELSE seguridad_avisos.estado END,
			updated_at = now()
		RETURNING `+segAvisoCols+`, (xmax = 0) OR COALESCE((SELECT estado FROM antes), '') = 'cerrado'`,
		orgOr(a.OrgID), a.Aviso, a.Alias, a.Ecosistema, a.Paquete, a.Rango, a.Gravedad, a.Resumen, a.Arreglo, a.Fuente, a.SugeridoPor, a.Razon, a.Urgencia)
	var out SegAviso
	err := row.Scan(&out.ID, &out.OrgID, &out.Aviso, &out.Alias, &out.Ecosistema, &out.Paquete, &out.Rango, &out.Gravedad, &out.Resumen, &out.Arreglo,
		&out.Fuente, &out.SugeridoPor, &out.Razon, &out.Urgencia, &out.Estado, &out.MandadoPor, &out.MandadoAt, &out.DesplegadoPor, &out.DesplegadoAt,
		&out.CostoMicros, &out.CreatedAt, &out.UpdatedAt, &nuevo)
	return out, nuevo, err
}

// PonerAfectadas sets which apps an advisory affects now: the ones in apps
// are added (or their version and retention brought up to date); one that
// is no longer affected and no agent was sent to leaves, and one an agent
// fixed is deployed. With no app left in the works, the advisory closes.
func (s *Store) PonerAfectadas(ctx context.Context, avisoID int64, apps []SegApp) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ids := make([]int64, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, a.AppID)
		if _, err := tx.Exec(ctx, `INSERT INTO seguridad_apps (aviso_id, app_id, version, archivo, retencion_id) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (aviso_id, app_id) DO UPDATE SET version = EXCLUDED.version, archivo = EXCLUDED.archivo, retencion_id = EXCLUDED.retencion_id,
				estado = CASE WHEN seguridad_apps.estado = 'desplegada' THEN 'afectada' ELSE seguridad_apps.estado END,
				updated_at = now()`, avisoID, a.AppID, a.Version, a.Archivo, a.RetencionID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM seguridad_apps WHERE aviso_id = $1 AND NOT (app_id = ANY($2)) AND estado = 'afectada'`, avisoID, ids); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE seguridad_apps SET estado = 'desplegada', updated_at = now()
		WHERE aviso_id = $1 AND NOT (app_id = ANY($2)) AND estado NOT IN ('afectada', 'desplegada')`, avisoID, ids); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE seguridad_avisos SET estado = 'cerrado', updated_at = now() WHERE id = $1 AND estado IN ('abierto', 'mandado')
		AND NOT EXISTS (SELECT 1 FROM seguridad_apps WHERE aviso_id = $1 AND estado <> 'desplegada')`, avisoID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CerrarAvisosSin closes an organization's open advisories the agent did
// not see this time (none of its apps runs them any more): their apps are
// set as PonerAfectadas sets the ones no longer affected.
func (s *Store) CerrarAvisosSin(ctx context.Context, orgID int64, vistos []int64) error {
	rows, err := s.pool.Query(ctx, `SELECT id FROM seguridad_avisos WHERE org_id = $1 AND fuente = 'osv' AND estado IN ('abierto', 'mandado') AND NOT (id = ANY($2))`,
		orgOr(orgID), vistos)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.PonerAfectadas(ctx, id, nil); err != nil {
			return err
		}
	}
	return nil
}

// AvisosSeguridad are an organization's advisories with their apps: the
// ones still open (abierto, mandado), or with todos every one of the last
// 30 days too.
func (s *Store) AvisosSeguridad(ctx context.Context, orgID int64, todos bool) ([]SegAviso, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+segAvisoCols+` FROM seguridad_avisos
		WHERE org_id = $1 AND (estado IN ('abierto', 'mandado') OR ($2 AND updated_at > now() - interval '30 days'))
		ORDER BY CASE gravedad WHEN 'critica' THEN 0 WHEN 'alta' THEN 1 WHEN 'media' THEN 2 ELSE 3 END, id DESC LIMIT 100`, orgOr(orgID), todos)
	if err != nil {
		return nil, err
	}
	var out []SegAviso
	for rows.Next() {
		a, err := scanSegAviso(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Apps, err = s.AppsDeAviso(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []SegAviso{}
	}
	return out, nil
}

// AvisoSeguridad is one of an organization's advisories, with its apps.
func (s *Store) AvisoSeguridad(ctx context.Context, orgID, id int64) (SegAviso, error) {
	a, err := scanSegAviso(s.pool.QueryRow(ctx, `SELECT `+segAvisoCols+` FROM seguridad_avisos WHERE id = $1 AND org_id = $2`, id, orgOr(orgID)))
	if err != nil {
		return a, err
	}
	a.Apps, err = s.AppsDeAviso(ctx, id)
	return a, err
}

// AppsDeAviso are the apps an advisory affects, by name.
func (s *Store) AppsDeAviso(ctx context.Context, avisoID int64) ([]SegApp, error) {
	rows, err := s.pool.Query(ctx, `SELECT sa.aviso_id, sa.app_id, a.name, sa.version, sa.archivo, sa.retencion_id, sa.estado, sa.encargo_id, sa.intentos, sa.run_id, sa.nota, sa.updated_at
		FROM seguridad_apps sa JOIN apps a ON a.id = sa.app_id WHERE sa.aviso_id = $1 ORDER BY a.name`, avisoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SegApp{}
	for rows.Next() {
		var a SegApp
		if err := rows.Scan(&a.AvisoID, &a.AppID, &a.App, &a.Version, &a.Archivo, &a.RetencionID, &a.Estado, &a.EncargoID, &a.Intentos, &a.RunID, &a.Nota, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MandarAviso marks an advisory as sent: who sent agents to fix its apps,
// and what they would cost in all.
func (s *Store) MandarAviso(ctx context.Context, id int64, who string, costo int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE seguridad_avisos SET estado = 'mandado', mandado_por = $2, mandado_at = now(), costo_micros = $3, updated_at = now()
		WHERE id = $1 AND estado IN ('abierto', 'mandado')`, id, who, costo)
	return err
}

// CostoAviso keeps what fixing an advisory's apps would cost in all.
func (s *Store) CostoAviso(ctx context.Context, id, costo int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE seguridad_avisos SET costo_micros = $2 WHERE id = $1`, id, costo)
	return err
}

// DesplegarAviso keeps who pressed «Deploy to all now» on an advisory.
func (s *Store) DesplegarAviso(ctx context.Context, id int64, who string) error {
	_, err := s.pool.Exec(ctx, `UPDATE seguridad_avisos SET desplegado_por = $2, desplegado_at = now(), updated_at = now() WHERE id = $1`, id, who)
	return err
}

// DescartarAviso sets an advisory aside (a person decided it does not
// apply), with why.
func (s *Store) DescartarAviso(ctx context.Context, orgID, id int64, who, why string) error {
	t, err := s.pool.Exec(ctx, `UPDATE seguridad_avisos SET estado = 'descartado', razon = CASE WHEN $3 = '' THEN razon ELSE razon || E'\n' || $3 END,
		mandado_por = CASE WHEN mandado_por = '' THEN $4 ELSE mandado_por END, updated_at = now()
		WHERE id = $1 AND org_id = $2 AND estado IN ('abierto', 'mandado')`, id, orgOr(orgID), why, who)
	if err != nil {
		return err
	}
	if t.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// PonerSegApp changes where an affected app stands: its state, its encargo
// and run (nil keeps them), its note, and with intento one more try.
func (s *Store) PonerSegApp(ctx context.Context, avisoID, appID int64, estado string, encargoID, runID *int64, nota string, intento bool) error {
	add := 0
	if intento {
		add = 1
	}
	_, err := s.pool.Exec(ctx, `UPDATE seguridad_apps SET estado = $3, encargo_id = COALESCE($4, encargo_id), run_id = COALESCE($5, run_id),
		nota = $6, intentos = intentos + $7, updated_at = now() WHERE aviso_id = $1 AND app_id = $2`, avisoID, appID, estado, encargoID, runID, nota, add)
	return err
}

// SegAppEnCurso is an affected app an agent works on, with its advisory.
type SegAppEnCurso struct {
	SegApp
	Aviso SegAviso
}

// SegAppsEnCurso are the affected apps in the works (an agent fixes them,
// they wait to be integrated, or they deploy), in every organization: the
// security agent follows them.
func (s *Store) SegAppsEnCurso(ctx context.Context) ([]SegAppEnCurso, error) {
	return s.segAppsDonde(ctx, `sa.estado IN ('arreglando', 'con_otro', 'lista', 'integrando')`)
}

// SegAppsIntegrando are an app's rows that a person integrated: a failed
// verification after deploying hands them to another agent.
func (s *Store) SegAppsIntegrando(ctx context.Context, appID int64) ([]SegAppEnCurso, error) {
	return s.segAppsDonde(ctx, `sa.estado = 'integrando' AND sa.app_id = $1`, appID)
}

func (s *Store) segAppsDonde(ctx context.Context, where string, args ...any) ([]SegAppEnCurso, error) {
	rows, err := s.pool.Query(ctx, `SELECT sa.aviso_id, sa.app_id, a.name, sa.version, sa.archivo, sa.retencion_id, sa.estado, sa.encargo_id, sa.intentos, sa.run_id, sa.nota, sa.updated_at,
		v.id, v.org_id, v.aviso, v.alias, v.ecosistema, v.paquete, v.rango, v.gravedad, v.resumen, v.arreglo, v.fuente, v.sugerido_por, v.razon, v.urgencia,
		v.estado, v.mandado_por, v.mandado_at, v.desplegado_por, v.desplegado_at, v.costo_micros, v.created_at, v.updated_at
		FROM seguridad_apps sa JOIN apps a ON a.id = sa.app_id JOIN seguridad_avisos v ON v.id = sa.aviso_id
		WHERE `+where+` ORDER BY sa.aviso_id, a.name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SegAppEnCurso
	for rows.Next() {
		var c SegAppEnCurso
		a, v := &c.SegApp, &c.Aviso
		if err := rows.Scan(&a.AvisoID, &a.AppID, &a.App, &a.Version, &a.Archivo, &a.RetencionID, &a.Estado, &a.EncargoID, &a.Intentos, &a.RunID, &a.Nota, &a.UpdatedAt,
			&v.ID, &v.OrgID, &v.Aviso, &v.Alias, &v.Ecosistema, &v.Paquete, &v.Rango, &v.Gravedad, &v.Resumen, &v.Arreglo, &v.Fuente, &v.SugeridoPor, &v.Razon, &v.Urgencia,
			&v.Estado, &v.MandadoPor, &v.MandadoAt, &v.DesplegadoPor, &v.DesplegadoAt, &v.CostoMicros, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
