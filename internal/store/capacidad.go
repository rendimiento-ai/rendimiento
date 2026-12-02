package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Capacity is how much the platform runs at once, set on the Environment
// page. A zero number keeps the environment variable's value.
type Capacity struct {
	// ParallelRuns is how many runs go at once (PARALLEL_RUNS), and
	// RunsPerApp how many of them may be of one app (RUNS_PER_APP).
	ParallelRuns int `json:"parallelRuns"`
	RunsPerApp   int `json:"runsPerApp"`
	// StepCPUMillis is the most CPU a step's pod asks for, in thousandths
	// of a core (0: what each app asks); a step may still use free cores.
	StepCPUMillis int64 `json:"stepCpuMillis"`
	// NodesOff are nodes that take no runs (as BUILD_EXCLUDE_NODES).
	NodesOff []string `json:"nodesOff"`
	// TestCaches is how many caches each test keeps, so that many runs of
	// it go at once without waiting for one (0: 2).
	TestCaches int `json:"testCaches"`
	// BusyPercent: a node whose CPU is reserved or in use at this percent
	// or more takes no new steps or builds until it eases (0: 85; 100: never).
	BusyPercent int `json:"busyPercent"`
	// ARatos is what each node «a ratos» does while it is on, by name (its
	// drawer on the Environment page); a node not here does everything.
	ARatos map[string]ARatosNodo `json:"aRatos,omitempty"`
	// WaitingPerApp is how many delivered encargos of one app may wait for
	// a person before agents take no more of that app (0: 5; negative: no
	// limit), so they work at the pace the person reviews (Ruta 272).
	WaitingPerApp int       `json:"waitingPerApp,omitempty"`
	UpdatedBy     string    `json:"updatedBy,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt,omitzero"`
}

// GetCapacity is the capacity set on the Environment page (zero values
// when nothing was set).
func (s *Store) GetCapacity(ctx context.Context) (Capacity, error) {
	var c Capacity
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value, updated_by, updated_at FROM platform_settings WHERE key = 'capacity'`).Scan(&raw, &c.UpdatedBy, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Capacity{NodesOff: []string{}}, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(raw, &c)
	if c.NodesOff == nil {
		c.NodesOff = []string{}
	}
	return c, err
}

// SaveCapacity keeps the capacity set on the Environment page.
func (s *Store) SaveCapacity(ctx context.Context, c Capacity, by string) error {
	if c.NodesOff == nil {
		c.NodesOff = []string{}
	}
	raw, err := json.Marshal(Capacity{ParallelRuns: c.ParallelRuns, RunsPerApp: c.RunsPerApp, StepCPUMillis: c.StepCPUMillis, NodesOff: c.NodesOff, BusyPercent: c.BusyPercent, TestCaches: c.TestCaches, ARatos: c.ARatos, WaitingPerApp: c.WaitingPerApp})
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO platform_settings (key, value, updated_by, updated_at) VALUES ('capacity', $1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = $1, updated_by = $2, updated_at = now()`, raw, by)
	return err
}

// DefaultWaitingPerApp is how many delivered encargos of one app may wait
// for a person when the Environment page sets nothing.
const DefaultWaitingPerApp = 5

// Tope is how many delivered encargos of one app may wait for a person
// (0: no limit).
func (c Capacity) Tope() int {
	switch {
	case c.WaitingPerApp < 0:
		return 0
	case c.WaitingPerApp == 0:
		return DefaultWaitingPerApp
	}
	return c.WaitingPerApp
}

// TopeDeApp is how many of an app's encargos wait for a person (delivered,
// not reviewed yet) and how many may (0: no limit): at the limit, agents
// take no more encargos of that app.
func (s *Store) TopeDeApp(ctx context.Context, orgID int64, app string) (esperando, tope int, err error) {
	c, err := s.GetCapacity(ctx)
	if err != nil {
		return 0, 0, err
	}
	err = s.pool.QueryRow(ctx, `SELECT count(*) FROM encargos WHERE org_id = $1 AND app = $2 AND status = 'delivered'`, orgOr(orgID), app).Scan(&esperando)
	return esperando, c.Tope(), err
}
