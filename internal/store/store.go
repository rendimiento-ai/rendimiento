// Package store persists apps, CI runs, step logs, releases and sessions in
// Postgres. Queued runs double as the job queue (FOR UPDATE SKIP LOCKED), so
// no separate broker is needed.
package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/revision"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

//go:embed migrations/*.sql
var migrations embed.FS

var ErrNotFound = errors.New("not found")

// Store is the platform's Postgres database.
type Store struct{ pool *pgxpool.Pool }

// Open connects to Postgres; call Migrate before use.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close releases the connection pool.
func (s *Store) Close() { s.pool.Close() }

// Migrate applies embedded migrations in filename order, each once. The
// first ones are numbered (0001_ to 0117_); the new ones start with their
// date and time, 20261219T0315_servers.sql, so two branches never take the
// same name (encargo 182). What was applied is kept by name: a migration
// merged after a newer one still runs, on its own.
func (s *Store) Migrate(ctx context.Context) error { return s.migrar(ctx, migrations) }

func (s *Store) migrar(ctx context.Context, files fs.FS) error {
	if _, err := s.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			// Serialize concurrent replicas starting at once.
			if _, err := tx.Exec(ctx, `LOCK TABLE schema_migrations IN EXCLUSIVE MODE`); err != nil {
				return err
			}
			var done bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil || done {
				return err
			}
			sql, err := fs.ReadFile(files, name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// ---- apps ----

// App is an onboarded application: its repo, installation and the rendimiento.yaml of its default
// branch.
type App struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Repo           string    `json:"repo"`
	InstallationID int64     `json:"installationId"`
	DefaultBranch  string    `json:"defaultBranch"`
	OrgID          int64     `json:"orgId"`
	Spec           spec.Spec `json:"spec"`
	CreatedAt      time.Time `json:"createdAt"`
	// AutoEncargo is the app's own choice of when an encargo opens by
	// itself for a failed run ("" follows the organization's).
	AutoEncargo string `json:"autoEncargo"`
	// AutoMerge has rendimiento merge a branch's open pull request once
	// the branch's run passes: the runs a person approved in rendimiento,
	// or with MergeAny every open pull request.
	AutoMerge bool `json:"autoMerge"`
	MergeAny  bool `json:"mergeAny"`
	// OpensPulls has rendimiento open the pull request of each branch that
	// passes its run, once per branch, and never merge it (abrir_solas.go).
	OpensPulls bool `json:"opensPulls"`
	// IntegrationQueue has an app that merges by itself test each approved
	// pull request on top of its default branch first, and merge it only if
	// that passes (encargo 118).
	IntegrationQueue bool `json:"integrationQueue"`
	// IntegrationQueueSize is how many of them are tested at once, each on
	// top of the ones ahead of it (encargo 184): 1 to MaxIntegrationQueue.
	IntegrationQueueSize int `json:"integrationQueueSize"`
	// Forja is where the app's code lives: "github" (ForjaGitHub),
	// "gitlab", "bitbucket" or "forgejo". A GitLab or a Forgejo app's Repo
	// starts with its forja's address (git.example.com/group/project), a
	// Bitbucket app's with bitbucket.org/<workspace>, and its InstallationID
	// is its connection's id.
	Forja string `json:"forja"`
	// SoloLocal is the app's setting that its data does not leave: only
	// agents with a local model read it (encargo 120). Its rendimiento.yaml
	// can say so too (ai.soloLocal); either is enough (DatosLocales).
	SoloLocal bool `json:"soloLocal"`
}

// DatosLocales reports whether only agents with a local model may read the
// app: its setting, or its rendimiento.yaml's ai.soloLocal.
func (a *App) DatosLocales() bool {
	return a != nil && (a.SoloLocal || (a.Spec.AI != nil && a.Spec.AI.SoloLocal))
}

// ForjaGitHub is the forja of every app that came before GitLab.
const ForjaGitHub = "github"

// ForjaOf is the app's forja, GitHub when it says none.
func (a *App) ForjaOf() string {
	if a.Forja == "" {
		return ForjaGitHub
	}
	return a.Forja
}

const appCols = `id, name, repo, installation_id, default_branch, spec, created_at, org_id, auto_encargo, auto_merge, merge_any, forja, solo_local, integration_queue, integration_queue_size, abre_solicitudes`

// scanApp reads an app row (with its spec, stored as JSON).
func scanApp(row pgx.Row) (*App, error) {
	var a App
	var raw []byte
	if err := row.Scan(&a.ID, &a.Name, &a.Repo, &a.InstallationID, &a.DefaultBranch, &raw, &a.CreatedAt, &a.OrgID, &a.AutoEncargo, &a.AutoMerge, &a.MergeAny, &a.Forja, &a.SoloLocal, &a.IntegrationQueue, &a.IntegrationQueueSize, &a.OpensPulls); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, json.Unmarshal(raw, &a.Spec)
}

// CreateApp inserts an app, in its organization (the default one when not
// set); names are unique across organizations (an app is a namespace).
func (s *Store) CreateApp(ctx context.Context, a *App) error {
	raw, err := json.Marshal(a.Spec)
	if err != nil {
		return err
	}
	if a.OrgID == 0 {
		a.OrgID = DefaultOrg
	}
	a.Forja = a.ForjaOf()
	return s.pool.QueryRow(ctx,
		`INSERT INTO apps (name, repo, installation_id, default_branch, spec, org_id, forja) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at`,
		a.Name, a.Repo, a.InstallationID, a.DefaultBranch, raw, a.OrgID, a.Forja).Scan(&a.ID, &a.CreatedAt)
}

// UpdateAppSpec stores the latest rendimiento.yaml of the default branch.
func (s *Store) UpdateAppSpec(ctx context.Context, id int64, sp spec.Spec) error {
	raw, err := json.Marshal(sp)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE apps SET spec = $2 WHERE id = $1`, id, raw)
	return err
}

// GetApp returns an app by name, or ErrNotFound.
func (s *Store) GetApp(ctx context.Context, name string) (*App, error) {
	return scanApp(s.pool.QueryRow(ctx, `SELECT `+appCols+` FROM apps WHERE name = $1`, name))
}

// GetAppByID returns an app by ID, or ErrNotFound.
func (s *Store) GetAppByID(ctx context.Context, id int64) (*App, error) {
	return scanApp(s.pool.QueryRow(ctx, `SELECT `+appCols+` FROM apps WHERE id = $1`, id))
}

// AppsForRepo returns every app deployed from a repo (webhooks fan out to them).
func (s *Store) AppsForRepo(ctx context.Context, repo string) ([]*App, error) {
	return s.listApps(ctx, `SELECT `+appCols+` FROM apps WHERE lower(repo) = lower($1) ORDER BY name`, repo)
}

// ListAppsInOrg returns an organization's apps, by name.
func (s *Store) ListAppsInOrg(ctx context.Context, orgID int64) ([]*App, error) {
	return s.listApps(ctx, `SELECT `+appCols+` FROM apps WHERE org_id = $1 ORDER BY name`, orgID)
}

// ListApps returns every app, by name.
func (s *Store) ListApps(ctx context.Context) ([]*App, error) {
	return s.listApps(ctx, `SELECT `+appCols+` FROM apps ORDER BY name`)
}

// ListReleasedApps lists the apps with at least one release: the ones that
// have been live. An app still waiting for its first build is not down.
func (s *Store) ListReleasedApps(ctx context.Context) ([]*App, error) {
	return s.listApps(ctx, `SELECT `+appCols+` FROM apps WHERE EXISTS (SELECT 1 FROM releases r WHERE r.app_id = apps.id) ORDER BY name`)
}

// listApps runs a query that returns app rows.
func (s *Store) listApps(ctx context.Context, q string, args ...any) ([]*App, error) {
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*App
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteApp removes an app and, through foreign keys, its runs and releases.
func (s *Store) DeleteApp(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM apps WHERE id = $1`, id)
	return err
}

// ---- runs & steps ----

// Run is one CI run: a commit of an app built (and on the default branch, released).
type Run struct {
	ID         int64      `json:"id"`
	AppID      int64      `json:"appId"`
	SHA        string     `json:"sha"`
	Branch     string     `json:"branch"`
	Event      string     `json:"event"`
	Deploy     bool       `json:"deploy"`
	Status     string     `json:"status"`
	Message    string     `json:"message"`
	CheckRun   *int64     `json:"checkRun,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Steps      []Step     `json:"steps,omitempty"`
	// Pull is the pull request rendimiento tried to merge when this run
	// passed (0 when none), and Merge what became of it.
	Pull  int    `json:"pull,omitempty"`
	Merge string `json:"merge,omitempty"`
	// ApprovedBy is who said in rendimiento that this commit is to be
	// merged ("" when nobody did).
	ApprovedBy string `json:"approvedBy,omitempty"`
	// Retries is how often a person or an agent had what failed run again.
	Retries int `json:"retries,omitempty"`
	// Untested is what of a branch's change no step builds or tests
	// ("mobile/"): such a run is never merged by itself, only on a
	// person's yes.
	Untested []string `json:"untested,omitempty"`
	// Dry is what the branch's run checked en seco, against the published
	// release or a copy of the branch (nil when nothing was to run).
	Dry *DryRun `json:"dry,omitempty"`
	// Peldano is the rung the run reached (1 Cada envío … 4 Principal; 0
	// for a run from before rungs): steps from a higher rung wait.
	Peldano int `json:"peldano,omitempty"`
	// ListaPor is who climbed the branch to «Lista para integrar» for this
	// commit, without an approval: «/rendimiento lista» on the pull
	// request, or an agent with permission (encargo 173). "": nobody.
	ListaPor string `json:"listaPor,omitempty"`
	// Espera is the lowest rung below «Principal» that some step of the run
	// waits for (0: none), while the run finishes: its check is then not
	// green, since the branch has more to pass. Not stored.
	Espera int `json:"-"`
	// Ahorro is the run's machine time against running all of it, and
	// Olfato the steps the olfato brought down to «Cada envío» on it, and
	// why (Peldaños 3, encargo 174; filled in by GetRun).
	Ahorro *Ahorro      `json:"ahorro,omitempty"`
	Olfato []OlfatoPaso `json:"olfato,omitempty"`
}

// DryRun is what a branch's run checked en seco: its new post-deploy
// checks, against the release already published, and against a copy of
// the branch (Copy). It only warns: a failure keeps the run from being
// merged by itself, nothing more.
type DryRun struct {
	// Release is the published release they ran against (0: none ran).
	Release int64 `json:"release,omitempty"`
	// Note says why none ran (no release is published yet).
	Note string `json:"note,omitempty"`
	// Failed says a check failed en seco, against either.
	Failed bool `json:"failed,omitempty"`
	// Tasks are each check's result (filled in by GetRun).
	Tasks []ReleaseTask `json:"tasks,omitempty"`
	// Copy is what ran against a copy of the branch (filled in by GetRun).
	Copy *DryCopy `json:"copy,omitempty"`
}

// DryCopy is what a branch's run checked en seco against a copy of the
// branch: its pull request's, or a short copy made only for the checks.
type DryCopy struct {
	// Kind is pull (the pull request's copy), short, off (the app has no
	// previews) or "" (none ran: Note says why).
	Kind string `json:"kind,omitempty"`
	// Pull is the pull request whose copy it was.
	Pull int `json:"pull,omitempty"`
	// URL is where the copy answers, while it lives (Gone once deleted).
	URL    string `json:"url,omitempty"`
	Gone   bool   `json:"gone,omitempty"`
	Note   string `json:"note,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	// Tasks are each check's result against the copy.
	Tasks []ReleaseTask `json:"tasks,omitempty"`
	// Deps says the copy was made because the branch updates dependencies
	// (Renovate's, Dependabot's): it is tested running before it is merged.
	Deps bool `json:"deps,omitempty"`
	// Started is DryOK when the copy came up and was ready, DryFailed when
	// it did not, "" when it was never reached.
	Started string `json:"started,omitempty"`
	// Health is DryOK or DryFailed for the copy's checks (those of a
	// release's verification), "" when they did not run.
	Health string `json:"health,omitempty"`
	// Advisory are the checks that ran without dryRun on a dependency
	// update's copy: they were not written for a copy, so they only warn.
	Advisory []string `json:"advisory,omitempty"`
	// Evidence is what the copy's pods showed when it failed.
	Evidence *ReleaseEvidence `json:"evidence,omitempty"`
	// Seguridad is the security review of the running copy, as an attacker
	// sees it (encargo 168): nil when the copy never came to run.
	Seguridad *revision.Revision `json:"seguridad,omitempty"`
	// PorSeguridad: that review is the only reason the copy failed (a
	// finding that stops it), so passes on its findings let it merge.
	PorSeguridad bool `json:"porSeguridad,omitempty"`
}

// How a step of a copy en seco went (DryCopy.Started, DryCopy.Health).
const (
	DryOK     = "ok"
	DryFailed = "failed"
)

// The kinds of copy a branch's checks ran against en seco.
const (
	DryCopyPull  = "pull"
	DryCopyShort = "short"
	DryCopyOff   = "off"
)

// DryFailed says whether a check run en seco failed: the run is not
// merged by itself, and its check asks a person.
func (r *Run) DryFailed() bool { return r.Dry != nil && r.Dry.Failed }

// What became of the pull request of a run that passed.
const (
	MergeMerged   = "merged"
	MergeConflict = "conflict" // it conflicts with the default branch
	// MergeResolved: it conflicted only where both sides added lines, and
	// rendimiento merged the default branch into it (a new commit, tested).
	MergeResolved = "resolved"
	MergeBlocked  = "blocked" // GitHub refuses it: a review, a required check
	// MergeQueued: it waits in the app's integration queue, to be tested
	// on top of the default branch before it is merged (encargo 118).
	MergeQueued = "queued"
	// MergeBroke: on top of the default branch its tests failed, so it was
	// not merged; the branch passed alone (encargo 118).
	MergeBroke = "broke"
)

// Step is one test or build step of a run, with its result.
type Step struct {
	ID         string     `json:"id"`
	Service    string     `json:"service"`
	Kind       string     `json:"kind"`
	DependsOn  []string   `json:"dependsOn"`
	Status     string     `json:"status"`
	Digest     string     `json:"digest,omitempty"`
	Message    string     `json:"message,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	// Tries is how often the step ran: more than 1 when it failed and was
	// retried.
	Tries int `json:"tries,omitempty"`
	// Lugares is where it ran: a node and its architecture, one per half of
	// an image built for two.
	Lugares []pipeline.Lugar `json:"lugares,omitempty"`
	// Desde is the rung the step runs from (0: not known).
	Desde int `json:"desde,omitempty"`
	// APedido: the step never runs by itself (mode: manual); it waits until
	// someone asks for it (encargo 173).
	APedido bool `json:"aPedido,omitempty"`
	// PedidoPor is who asked for it to run now, while it waited ("": no
	// one): it runs even though the branch has not reached its rung.
	PedidoPor string `json:"pedidoPor,omitempty"`
}

const (
	RunQueued    = "queued"
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunCancelled = "cancelled"
)

const runCols = `id, app_id, sha, branch, event, deploy, status, message, check_run, created_at, started_at, finished_at, pull_number, merge_state, approved_by, retries, untested, dry_release, dry_note, dry_failed, peldano, lista_por`

// scanRun reads a run row, without its steps.
func scanRun(row pgx.Row) (*Run, error) {
	var r Run
	var dryRelease *int64
	var dryNote string
	var dryFailed bool
	err := row.Scan(&r.ID, &r.AppID, &r.SHA, &r.Branch, &r.Event, &r.Deploy, &r.Status, &r.Message, &r.CheckRun, &r.CreatedAt, &r.StartedAt, &r.FinishedAt, &r.Pull, &r.Merge, &r.ApprovedBy, &r.Retries, &r.Untested,
		&dryRelease, &dryNote, &dryFailed, &r.Peldano, &r.ListaPor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if dryRelease != nil || dryNote != "" || dryFailed {
		r.Dry = &DryRun{Note: dryNote, Failed: dryFailed}
		if dryRelease != nil {
			r.Dry.Release = *dryRelease
		}
	}
	return &r, err
}

// CreateRun queues a run with its planned steps.
func (s *Store) CreateRun(ctx context.Context, r *Run, steps []pipeline.Step) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return createRun(ctx, tx, r, steps)
	})
}

func createRun(ctx context.Context, tx pgx.Tx, r *Run, steps []pipeline.Step) error {
	err := tx.QueryRow(ctx,
		`INSERT INTO runs (app_id, sha, branch, event, deploy) VALUES ($1, $2, $3, $4, $5) RETURNING id, status, created_at`,
		r.AppID, r.SHA, r.Branch, r.Event, r.Deploy).Scan(&r.ID, &r.Status, &r.CreatedAt)
	if err != nil {
		return err
	}
	r.Steps = nil
	for _, st := range steps {
		deps := st.DependsOn
		if deps == nil {
			deps = []string{}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO steps (run_id, step_id, service, kind, depends_on, desde, a_pedido) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			r.ID, st.ID, st.Service, string(st.Kind), deps, st.Desde, st.APedido); err != nil {
			return err
		}
		r.Steps = append(r.Steps, Step{ID: st.ID, Service: st.Service, Kind: string(st.Kind), DependsOn: deps, Status: string(pipeline.StatusPending), Desde: st.Desde, APedido: st.APedido})
	}
	return nil
}

// --8<-- [start:claim]

// ClaimRun takes the next queued run (in ClaimRunFor's order), of an app not
// in skip (those with a run going), and marks it running. It returns ErrNotFound when there is
// none. Safe across replicas.
func (s *Store) ClaimRun(ctx context.Context, skip []int64) (*Run, error) {
	return s.ClaimRunFor(ctx, Busy{Full: skip})
}

// Busy is what the runs going rule out for the next one: apps that have as
// many runs going as they may (Full), apps with a deploying run going
// (Deploying: their next deploy waits, so releases keep their order), and
// branches with a run going ("<app id>:<branch>", so a branch's runs keep
// theirs).
type Busy struct {
	Full      []int64
	Deploying []int64
	Branches  []string
}

// branchAging is how long a branch's run waits in the queue before it counts
// as a deploy: deploys of the main branch go first, but a branch is not left
// behind them forever.
const branchAging = 30 * time.Minute

// ClaimRunFor takes the next queued run that b does not rule out, and marks
// it running (ErrNotFound when there is none). Deploys go first, and branch
// runs queued longer than branchAging with them; among those, and among the
// rest, the oldest first.
func (s *Store) ClaimRunFor(ctx context.Context, b Busy) (*Run, error) {
	for _, l := range []*[]int64{&b.Full, &b.Deploying} {
		if *l == nil {
			*l = []int64{}
		}
	}
	if b.Branches == nil {
		b.Branches = []string{}
	}
	k, t := fenceOf(ctx)
	r, err := scanRun(s.pool.QueryRow(ctx, `
		UPDATE runs SET status = 'running', started_at = now()
		WHERE id = (SELECT id FROM runs WHERE status = 'queued' AND NOT (app_id = ANY($1))
			AND NOT (deploy AND app_id = ANY($2)) AND NOT ((app_id::text || ':' || branch) = ANY($3))
			ORDER BY (deploy OR created_at < now() - make_interval(secs => $4::float8)) DESC, id
			FOR UPDATE SKIP LOCKED LIMIT 1)
		AND `+vigente("$5", "$6")+`
		RETURNING `+runCols, b.Full, b.Deploying, b.Branches, branchAging.Seconds(), k, t))
	if errors.Is(err, ErrNotFound) && s.fenced(ctx) {
		return nil, ErrFenced
	}
	return r, err
}

// --8<-- [end:claim]

// maxAttempts bounds how often a run interrupted by a restart is retried.
const maxAttempts = 2

// RequeueOrphans handles runs left "running" by a process that died:
// they are queued again from scratch (builds are repeatable), up to
// maxAttempts, after which they are marked failed.
func (s *Store) RequeueOrphans(ctx context.Context) (requeued, failed int64, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := fenceTx(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE steps SET status = 'pending', digest = '', message = '', started_at = NULL, finished_at = NULL, log = '',
			log_ref = '', log_previos = '{}', log_bytes = 0, archived_at = NULL
			WHERE run_id IN (SELECT id FROM runs WHERE status = 'running' AND attempts < $1)`, maxAttempts); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM step_log_chunks WHERE run_id IN (SELECT id FROM runs WHERE status = 'running' AND attempts < $1)`, maxAttempts); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE runs SET status = 'queued', attempts = attempts + 1, started_at = NULL,
			message = 'retrying after a platform restart' WHERE status = 'running' AND attempts < $1`, maxAttempts)
		if err != nil {
			return err
		}
		requeued = tag.RowsAffected()
		if _, err := tx.Exec(ctx, closeSteps+`IN (SELECT id FROM runs WHERE status = 'running')`); err != nil {
			return err
		}
		tag, err = tx.Exec(ctx, `UPDATE runs SET status = 'failed', message = 'interrupted by a platform restart (gave up after retries)', finished_at = now()
			WHERE status = 'running'`)
		failed = tag.RowsAffected()
		return err
	})
	return requeued, failed, err
}

// SetCheckRun remembers the GitHub check run that mirrors a run.
func (s *Store) SetCheckRun(ctx context.Context, runID, checkRun int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE runs SET check_run = $2 WHERE id = $1`, runID, checkRun)
	return err
}

// fenceTx fails with ErrFenced when ctx carries a fencing token that is no
// longer the current one; it locks the token's row for the transaction, so
// the lock cannot change hands before it commits.
func fenceTx(ctx context.Context, tx pgx.Tx) error {
	k, t := fenceOf(ctx)
	if k == 0 {
		return nil
	}
	var cur int64
	err := tx.QueryRow(ctx, `SELECT token FROM lock_tokens WHERE lock_key = $1 FOR SHARE`, k).Scan(&cur)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur != t) {
		return ErrFenced
	}
	return err
}

// closeSteps ends every unfinished step of the given runs: a finished run
// never shows a step as pending or running.
const closeSteps = `UPDATE steps SET
		status = CASE WHEN status = 'running' THEN 'failed' ELSE 'skipped' END,
		message = CASE WHEN status = 'running' THEN 'interrupted' ELSE message END,
		finished_at = COALESCE(finished_at, now())
	WHERE status IN ('pending', 'running') AND run_id `

// CreateRejectedRun records a run that failed before it could start (its
// rendimiento.yaml was invalid): it is created finished, with no steps, so
// no worker ever claims it.
func (s *Store) CreateRejectedRun(ctx context.Context, r *Run, message string) error {
	r.Status, r.Message = RunFailed, message
	return s.pool.QueryRow(ctx, `
		INSERT INTO runs (app_id, sha, branch, event, deploy, status, message, started_at, finished_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now()) RETURNING id, created_at, started_at, finished_at`,
		r.AppID, r.SHA, r.Branch, r.Event, r.Deploy, RunFailed, message).Scan(&r.ID, &r.CreatedAt, &r.StartedAt, &r.FinishedAt)
}

// FinishRun records a run's outcome and closes any step still pending or running.
func (s *Store) FinishRun(ctx context.Context, runID int64, status, message string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := fenceTx(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE runs SET status = $2, message = $3, finished_at = now() WHERE id = $1`, runID, status, message); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, closeSteps+`= $1`, runID)
		return err
	})
}

// CancelQueued cancels queued runs of an app on a branch (superseded by a newer push).
func (s *Store) CancelQueued(ctx context.Context, appID int64, branch string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, closeSteps+`IN (SELECT id FROM runs WHERE app_id = $1 AND branch = $2 AND status = 'queued')`, appID, branch); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE runs SET status = 'cancelled', message = 'superseded by a newer commit', finished_at = now()
			WHERE app_id = $1 AND branch = $2 AND status = 'queued'`, appID, branch)
		return err
	})
}

// RunAt is the app's latest run of a commit on a branch (without its steps).
func (s *Store) RunAt(ctx context.Context, appID int64, branch, sha string) (*Run, error) {
	return scanRun(s.pool.QueryRow(ctx, `SELECT `+runCols+` FROM runs WHERE app_id = $1 AND branch = $2 AND sha = $3 ORDER BY id DESC LIMIT 1`, appID, branch, sha))
}

// TriedOn reports whether the app has a run of the commit on the branch
// that is queued, running or passed: a failed or cancelled one does not
// count, so trying again still runs.
func (s *Store) TriedOn(ctx context.Context, appID int64, branch, sha string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM runs WHERE app_id = $1 AND branch = $2 AND sha = $3 AND status IN ($4, $5, $6))`,
		appID, branch, sha, RunQueued, RunRunning, RunSucceeded).Scan(&ok)
	return ok, err
}

// SetRunMerge records what became of the pull request of a run that
// passed, in its message too. A run whose pull request was merged stays so.
func (s *Store) SetRunMerge(ctx context.Context, runID int64, pull int, state, message string) error {
	_, err := s.pool.Exec(ctx, `UPDATE runs SET pull_number = $2, merge_state = $3, message = $4 WHERE id = $1 AND merge_state <> 'merged'`, runID, pull, state, message)
	return err
}

// ChoqueDeSolicitud is the last run of a pull request's branch that did not
// go in because it conflicted with the default branch (ErrNotFound when none
// did).
func (s *Store) ChoqueDeSolicitud(ctx context.Context, appID int64, pull int, branch string) (*Run, error) {
	return scanRun(s.pool.QueryRow(ctx, `SELECT `+runCols+` FROM runs
		WHERE app_id = $1 AND branch = $2 AND pull_number = $3 AND merge_state = 'conflict' ORDER BY id DESC LIMIT 1`, appID, branch, pull))
}

// SetRunUntested records what of the run's change no step builds or tests.
func (s *Store) SetRunUntested(ctx context.Context, runID int64, paths []string) error {
	if paths == nil {
		paths = []string{}
	}
	_, err := s.pool.Exec(ctx, `UPDATE runs SET untested = $2 WHERE id = $1`, runID, paths)
	return err
}

// LastRunOf is the app's latest run of a branch (without its steps).
func (s *Store) LastRunOf(ctx context.Context, appID int64, branch string) (*Run, error) {
	return scanRun(s.pool.QueryRow(ctx, `SELECT `+runCols+` FROM runs WHERE app_id = $1 AND branch = $2 ORDER BY id DESC LIMIT 1`, appID, branch))
}

// ApproveRun records who said the run's commit is to be merged. The first
// person stays.
func (s *Store) ApproveRun(ctx context.Context, runID int64, who string) error {
	_, err := s.pool.Exec(ctx, `UPDATE runs SET approved_by = $2 WHERE id = $1 AND approved_by = ''`, runID, who)
	return err
}

// GetRun returns a run with its steps.
func (s *Store) GetRun(ctx context.Context, id int64) (*Run, error) {
	r, err := scanRun(s.pool.QueryRow(ctx, `SELECT `+runCols+` FROM runs WHERE id = $1`, id))
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT step_id, service, kind, depends_on, status, digest, message, started_at, finished_at, tries, lugares, desde, a_pedido, pedido_por
		FROM steps WHERE run_id = $1 ORDER BY step_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st Step
		var lugares []byte
		if err := rows.Scan(&st.ID, &st.Service, &st.Kind, &st.DependsOn, &st.Status, &st.Digest, &st.Message, &st.StartedAt, &st.FinishedAt, &st.Tries, &lugares, &st.Desde, &st.APedido, &st.PedidoPor); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(lugares, &st.Lugares)
		r.Steps = append(r.Steps, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := s.olfatoYAhorro(ctx, r); err != nil {
		return nil, err
	}
	if r.Dry != nil {
		if r.Dry.Tasks, err = s.RunDryTasks(ctx, id); err != nil {
			return nil, err
		}
	}
	dc, err := s.RunDryCopy(ctx, id)
	switch {
	case err == nil:
		if r.Dry == nil {
			r.Dry = &DryRun{}
		}
		r.Dry.Copy = dc
	case !errors.Is(err, ErrNotFound):
		return nil, err
	}
	return r, nil
}

// ListRuns returns an app's most recent runs, newest first.
func (s *Store) ListRuns(ctx context.Context, appID int64, limit int) ([]*Run, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+runCols+` FROM runs WHERE app_id = $1 ORDER BY id DESC LIMIT $2`, appID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateStep records a step's status, digest, message and times.
func (s *Store) UpdateStep(ctx context.Context, runID int64, stepID string, r pipeline.StepResult) error {
	_, _, err := s.UpdateStepTimes(ctx, runID, stepID, r)
	return err
}

// UpdateStepTimes is UpdateStep, returning when the step started and
// finished as stored (a step keeps the start of its first update), so the
// live event says the same as a reload.
func (s *Store) UpdateStepTimes(ctx context.Context, runID int64, stepID string, r pipeline.StepResult) (started, finished *time.Time, err error) {
	var lugares []byte
	if len(r.Lugares) > 0 {
		lugares, _ = json.Marshal(r.Lugares)
	}
	k, t := fenceOf(ctx)
	err = s.pool.QueryRow(ctx, `UPDATE steps SET status = $3,
			digest = CASE WHEN $4 = '' THEN digest ELSE $4 END,
			message = $5,
			started_at = COALESCE(started_at, $6),
			finished_at = $7,
			lugares = COALESCE($8::jsonb, lugares)
		WHERE run_id = $1 AND step_id = $2 AND `+vigente("$9", "$10")+`
		RETURNING started_at, finished_at`,
		runID, stepID, string(r.Status), r.Digest, r.Message, nullTime(r.Started), nullTime(r.Finished), lugares, k, t).Scan(&started, &finished)
	if errors.Is(err, pgx.ErrNoRows) {
		if s.fenced(ctx) {
			return nil, nil, ErrFenced
		}
		return nil, nil, nil // no such step: nothing to update, as before
	}
	return started, finished, err
}

// maxLog caps stored log size per step, in bytes; the head is dropped, the
// tail (where errors are) kept.
const maxLog = 1 << 20

// AppendLog adds output to a step's log, keeping at most maxLog bytes (the
// tail, where errors are). Each call adds one row to step_log_chunks and
// drops the oldest chunks that are no longer needed for the last maxLog
// bytes: the log is never rewritten, so a flush writes only what it adds.
// A step that does not exist is left alone, as before.
func (s *Store) AppendLog(ctx context.Context, runID int64, stepID, chunk string) error {
	if chunk == "" {
		return nil
	}
	k, t := fenceOf(ctx)
	_, err := s.pool.Exec(ctx, `WITH added AS (
			INSERT INTO step_log_chunks (run_id, step_id, chunk)
			SELECT run_id, step_id, $3::bytea FROM steps WHERE run_id = $1 AND step_id = $2 AND `+vigente("$5", "$6")+`
			RETURNING seq),
		later AS (
			SELECT seq, COALESCE(sum(octet_length(chunk)) OVER (ORDER BY seq DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0) AS bytes
			FROM step_log_chunks WHERE run_id = $1 AND step_id = $2)
		DELETE FROM step_log_chunks c USING later
		WHERE c.run_id = $1 AND c.step_id = $2 AND c.seq = later.seq
			AND EXISTS (SELECT 1 FROM added) AND later.bytes + octet_length($3::bytea) >= $4`,
		runID, stepID, []byte(chunk), maxLog, k, t)
	return err
}

// logTail is a step's log from its chunks, joined: the last maxLog bytes,
// starting at a whole character.
func logTail(b []byte) string {
	if len(b) > maxLog {
		b = b[len(b)-maxLog:]
		for i := 0; i < utf8.UTFMax && len(b) > 0 && !utf8.RuneStart(b[0]); i++ {
			b = b[1:]
		}
	}
	return string(b)
}

// chunksOf joins a step's chunks, oldest first; NULL when it has none.
const chunksOf = `(SELECT string_agg(c.chunk, ''::bytea ORDER BY c.seq) FROM step_log_chunks c WHERE c.run_id = st.run_id AND c.step_id = st.step_id)`

// StepLog returns a step's stored log, or, once archived, the key of its
// object in the log archive (and an empty log). The log is its chunks or,
// for a step written by a version before them, the steps.log column.
func (s *Store) StepLog(ctx context.Context, runID int64, stepID string) (log, ref string, err error) {
	var chunks []byte
	err = s.pool.QueryRow(ctx, `SELECT st.log, st.log_ref, `+chunksOf+` FROM steps st WHERE st.run_id = $1 AND st.step_id = $2`, runID, stepID).Scan(&log, &ref, &chunks)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if chunks != nil {
		log = logTail(chunks)
	}
	return log, ref, err
}

// LogPartes is a step's log as its attempts left it: the archived logs of
// earlier attempts (Previos, oldest first), then the current attempt's,
// archived (Ref) or still in Postgres (Log).
type LogPartes struct {
	Previos []string
	Log     string
	Ref     string
}

// StepLogPartes returns a step's log in its parts (see LogPartes).
func (s *Store) StepLogPartes(ctx context.Context, runID int64, stepID string) (LogPartes, error) {
	var p LogPartes
	var chunks []byte
	err := s.pool.QueryRow(ctx, `SELECT st.log, st.log_ref, st.log_previos, `+chunksOf+` FROM steps st WHERE st.run_id = $1 AND st.step_id = $2`,
		runID, stepID).Scan(&p.Log, &p.Ref, &p.Previos, &chunks)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if chunks != nil {
		p.Log = logTail(chunks)
	}
	return p, err
}

// ArchivableStep is a finished run's step whose log is still in Postgres.
type ArchivableStep struct {
	RunID  int64
	StepID string
	App    string
	Log    string
	// Through is the last chunk read into Log (0: Log is the steps.log
	// column); MarkArchived deletes the chunks up to it.
	Through int64
	// Intento is how many earlier attempts are archived already: this
	// one's object needs a key of its own (logarchive.KeyIntento).
	Intento int
}

// UnarchivedSteps lists up to limit steps with a log in Postgres, of runs
// that finished before `before` (their logs are complete), oldest first.
func (s *Store) UnarchivedSteps(ctx context.Context, before time.Time, limit int) ([]ArchivableStep, error) {
	rows, err := s.pool.Query(ctx, `SELECT st.run_id, st.step_id, a.name, st.log, c.log, c.through, cardinality(st.log_previos) FROM steps st
		JOIN runs r ON r.id = st.run_id JOIN apps a ON a.id = r.app_id
		CROSS JOIN LATERAL (SELECT string_agg(k.chunk, ''::bytea ORDER BY k.seq) AS log, max(k.seq) AS through
			FROM step_log_chunks k WHERE k.run_id = st.run_id AND k.step_id = st.step_id) c
		WHERE st.log_ref = '' AND (st.log <> '' OR c.through IS NOT NULL) AND r.finished_at IS NOT NULL AND r.finished_at < $1
		ORDER BY st.run_id LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ArchivableStep
	for rows.Next() {
		var a ArchivableStep
		var chunks []byte
		var through *int64
		if err := rows.Scan(&a.RunID, &a.StepID, &a.App, &a.Log, &chunks, &through, &a.Intento); err != nil {
			return nil, err
		}
		if through != nil {
			a.Log, a.Through = logTail(chunks), *through
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkArchived records that a step's log, as UnarchivedSteps read it, is
// stored under ref, and empties the column and deletes its chunks. It
// reports false, changing nothing, if the log changed since it was read.
func (s *Store) MarkArchived(ctx context.Context, st ArchivableStep, ref string) (bool, error) {
	marked := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		check := `octet_length(log) = $4`
		if st.Through > 0 {
			// Whatever the column holds, the chunks were the log.
			tag, err := tx.Exec(ctx, `DELETE FROM step_log_chunks WHERE run_id = $1 AND step_id = $2 AND seq <= $3`, st.RunID, st.StepID, st.Through)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			check = `true`
		}
		tag, err := tx.Exec(ctx, `UPDATE steps SET log = '', log_ref = $3, log_bytes = $4, archived_at = now()
			WHERE run_id = $1 AND step_id = $2 AND log_ref = '' AND `+check+`
			AND NOT EXISTS (SELECT 1 FROM step_log_chunks c WHERE c.run_id = $1 AND c.step_id = $2)`,
			st.RunID, st.StepID, ref, len(st.Log))
		if err != nil {
			return err
		}
		marked = tag.RowsAffected() == 1
		if !marked {
			return errNotMarked // roll the deleted chunks back
		}
		return nil
	})
	if errors.Is(err, errNotMarked) {
		return false, nil
	}
	return marked, err
}

var errNotMarked = errors.New("the log changed since it was read")

// ArchiveStats counts archived logs and their size, and logs waiting to be archived.
func (s *Store) ArchiveStats(ctx context.Context) (archived int, bytes int64, pending int, err error) {
	err = s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE log_ref <> ''), COALESCE(sum(log_bytes) FILTER (WHERE log_ref <> ''), 0),
		count(*) FILTER (WHERE log_ref = '' AND (log <> '' OR EXISTS (SELECT 1 FROM step_log_chunks c WHERE c.run_id = st.run_id AND c.step_id = st.step_id)))
		FROM steps st`).Scan(&archived, &bytes, &pending)
	return
}

// ---- releases ----

// Release is what was deployed: the images (by digest) and spec of one successful run, or of a
// rollback.
type Release struct {
	ID         int64             `json:"id"`
	AppID      int64             `json:"appId"`
	Number     int64             `json:"number"`
	RunID      *int64            `json:"runId,omitempty"`
	SHA        string            `json:"sha"`
	Images     map[string]string `json:"images"`
	Spec       spec.Spec         `json:"spec"`
	RollbackOf *int64            `json:"rollbackOf,omitempty"`
	// PromovidaDe is the environment it was promoted from ("" when it was
	// deployed straight to production or is a rollback; encargo 158).
	PromovidaDe string    `json:"promovidaDe,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	// Verification of the release once live (see Verify* constants).
	VerifyStatus  string     `json:"verifyStatus,omitempty"`
	VerifyMessage string     `json:"verifyMessage,omitempty"`
	VerifiedAt    *time.Time `json:"verifiedAt,omitempty"`
	// Tasks are its post-deploy tasks (filled in by the API, not scanned).
	Tasks []ReleaseTask `json:"tasks,omitempty"`
	// Tests are the app's own tests' results in this release (filled in by
	// the API, not scanned).
	Tests []ReleaseTest `json:"tests,omitempty"`
	// Evidence: what was seen when it failed is kept (ReleaseEvidence;
	// filled in by the API, not scanned).
	Evidence bool `json:"evidence,omitempty"`
	// Policies is what let it out, for an app with policies (encargo 116;
	// filled in by the API, not scanned).
	Policies []ReleasePolitica `json:"policies,omitempty"`
	// Provenance is what the platform signed of its images, and what the
	// signatures carry (encargo 117; filled in by the API, not scanned).
	Provenance []FirmaImagen `json:"provenance,omitempty"`
}

// Release verification states.
const (
	VerifyRunning    = "verifying"
	VerifyPassed     = "passed"
	VerifyFailed     = "failed"      // rolled back
	VerifyFailedKept = "failed-kept" // failed, but rollback is off
	VerifySkipped    = "skipped"
	VerifyBlocked    = "blocked" // a pre-deploy task failed: never deployed
	VerifySuperseded = "superseded"
)

// SetVerification records a release's verification state and message.
func (s *Store) SetVerification(ctx context.Context, releaseID int64, status, message string) error {
	_, err := s.pool.Exec(ctx, `UPDATE releases SET verify_status = $2, verify_message = $3,
		verified_at = CASE WHEN $2 IN ('verifying', '') THEN NULL ELSE now() END WHERE id = $1`, releaseID, status, message)
	return err
}

// VerifyingReleases lists releases whose verification was interrupted
// (the process stopped while watching them).
func (s *Store) VerifyingReleases(ctx context.Context) ([]*Release, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+releaseCols+` FROM releases WHERE verify_status = 'verifying' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Release
	for rows.Next() {
		r, err := scanRelease(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateRelease assigns the next release number for the app.
func (s *Store) CreateRelease(ctx context.Context, r *Release) error {
	images, err := json.Marshal(r.Images)
	if err != nil {
		return err
	}
	sp, err := json.Marshal(r.Spec)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the app row so concurrent releases get distinct numbers.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM apps WHERE id = $1 FOR UPDATE`, r.AppID); err != nil {
			return err
		}
		// Numbers are shared with the environments before production
		// (encargo 158): a new release takes the next after both.
		return tx.QueryRow(ctx, `INSERT INTO releases (app_id, number, run_id, sha, images, spec, rollback_of)
			VALUES ($1, `+nextNumber+`, $2, $3, $4, $5, $6)
			RETURNING id, number, created_at`,
			r.AppID, r.RunID, r.SHA, images, sp, r.RollbackOf).Scan(&r.ID, &r.Number, &r.CreatedAt)
	})
}

const releaseCols = `id, app_id, number, run_id, sha, images, spec, rollback_of, promovida_de, created_at, verify_status, verify_message, verified_at`

// scanRelease reads a release row (images and spec are JSON).
func scanRelease(row pgx.Row) (*Release, error) {
	var r Release
	var images, sp []byte
	err := row.Scan(&r.ID, &r.AppID, &r.Number, &r.RunID, &r.SHA, &images, &sp, &r.RollbackOf, &r.PromovidaDe, &r.CreatedAt,
		&r.VerifyStatus, &r.VerifyMessage, &r.VerifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(images, &r.Images); err != nil {
		return nil, err
	}
	return &r, json.Unmarshal(sp, &r.Spec)
}

// GetRelease returns an app's release by number.
func (s *Store) GetRelease(ctx context.Context, appID, number int64) (*Release, error) {
	return scanRelease(s.pool.QueryRow(ctx, `SELECT `+releaseCols+` FROM releases WHERE app_id = $1 AND number = $2`, appID, number))
}

// LatestRelease returns the app's newest release, or ErrNotFound.
func (s *Store) LatestRelease(ctx context.Context, appID int64) (*Release, error) {
	return scanRelease(s.pool.QueryRow(ctx, `SELECT `+releaseCols+` FROM releases WHERE app_id = $1 ORDER BY number DESC LIMIT 1`, appID))
}

// ListReleases returns an app's most recent releases, newest first.
func (s *Store) ListReleases(ctx context.Context, appID int64, limit int) ([]*Release, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+releaseCols+` FROM releases WHERE app_id = $1 ORDER BY number DESC LIMIT $2`, appID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Release
	for rows.Next() {
		r, err := scanRelease(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- sessions ----

// CreateSession stores a login session by the hash of its token.
func (s *Store) CreateSession(ctx context.Context, tokenHash, login string, ttl time.Duration) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, login, expires_at) VALUES ($1, $2, now() + $3::interval)`,
		tokenHash, login, fmt.Sprintf("%d seconds", int(ttl.Seconds())))
	return err
}

// SessionInfo returns a valid session's GitHub login and the organization
// it works in, or ErrNotFound.
func (s *Store) SessionInfo(ctx context.Context, tokenHash string) (login string, orgID int64, err error) {
	err = s.pool.QueryRow(ctx, `SELECT login, org_id FROM sessions WHERE token_hash = $1 AND expires_at > now()`, tokenHash).Scan(&login, &orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return login, orgID, err
}

// SetSessionOrg moves a session to another organization.
func (s *Store) SetSessionOrg(ctx context.Context, tokenHash string, orgID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET org_id = $2 WHERE token_hash = $1`, tokenHash, orgID)
	return err
}

// SessionLogin returns the GitHub login of a valid session, or ErrNotFound.
func (s *Store) SessionLogin(ctx context.Context, tokenHash string) (string, error) {
	var login string
	err := s.pool.QueryRow(ctx, `SELECT login FROM sessions WHERE token_hash = $1 AND expires_at > now()`, tokenHash).Scan(&login)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return login, err
}

// DeleteSession ends a session and removes expired ones.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1 OR expires_at < now()`, tokenHash)
	return err
}

// nullTime is nil for the zero time, so it is stored as NULL.
func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// IsUniqueViolation reports a duplicate key (e.g. app name taken).
func IsUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 23505")
}

// Ping checks the database connection.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// SetAppSoloLocal sets whether only agents with a local model may read the
// app (encargo 120).
func (s *Store) SetAppSoloLocal(ctx context.Context, appID int64, on bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE apps SET solo_local = $2 WHERE id = $1`, appID, on)
	return err
}

// AppsSoloLocal are an organization's apps only agents with a local model
// may read: by their setting, or by their rendimiento.yaml.
func (s *Store) AppsSoloLocal(ctx context.Context, orgID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT name FROM apps WHERE org_id = $1
		AND (solo_local OR COALESCE(spec->'ai'->>'soloLocal', '') = 'true') ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SetAppAutoMerge is whether rendimiento merges the app's pull requests
// once their branch passes, and whether any open one (anyPull) or only
// the runs a person approved.
func (s *Store) SetAppAutoMerge(ctx context.Context, appID int64, on, anyPull bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE apps SET auto_merge = $2, merge_any = $3 WHERE id = $1`, appID, on, on && anyPull)
	return err
}

// SetAppIntegrationQueue is whether the app, when it merges by itself,
// tests each approved pull request on top of its default branch first.
func (s *Store) SetAppIntegrationQueue(ctx context.Context, appID int64, on bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE apps SET integration_queue = $2 WHERE id = $1`, appID, on)
	return err
}

// MaxIntegrationQueue is the most candidates an app's integration queue
// tests at once.
const MaxIntegrationQueue = 5

// SetAppIntegrationQueueSize is how many candidates the app's integration
// queue tests at once (1: only the first).
func (s *Store) SetAppIntegrationQueueSize(ctx context.Context, appID int64, n int) error {
	if n < 1 || n > MaxIntegrationQueue {
		return fmt.Errorf("the integration queue tests from 1 to %d at once", MaxIntegrationQueue)
	}
	_, err := s.pool.Exec(ctx, `UPDATE apps SET integration_queue_size = $2 WHERE id = $1`, appID, n)
	return err
}

// SetAppAutoEncargo is an app's own choice of when an encargo opens by
// itself for a failed run ("" to follow the organization).
func (s *Store) SetAppAutoEncargo(ctx context.Context, appID int64, mode string) error {
	_, err := s.pool.Exec(ctx, `UPDATE apps SET auto_encargo = $2 WHERE id = $1`, appID, mode)
	return err
}
