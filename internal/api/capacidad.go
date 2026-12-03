package api

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
	"github.com/rendimiento-ai/rendimiento/internal/sugerir"
)

// CapacityView is the capacity set on the Environment page, with what each
// value is when it is not set (the environment variables).
type CapacityView struct {
	Saved    store.Capacity `json:"saved"`
	Defaults struct {
		ParallelRuns int      `json:"parallelRuns"`
		RunsPerApp   int      `json:"runsPerApp"`
		TestCaches   int      `json:"testCaches"`
		NodesOff     []string `json:"nodesOff"` // BUILD_EXCLUDE_NODES, always off
	} `json:"defaults"`
	MaxWorkers int `json:"maxWorkers"`
	// MaxTestCaches is the most caches a test can keep.
	MaxTestCaches int `json:"maxTestCaches"`
	// Busy are the nodes too full right now to take new steps or builds.
	Busy               []string `json:"busy"`
	DefaultBusyPercent int      `json:"defaultBusyPercent"`
	// DefaultWaitingPerApp is how many deliveries of one app wait for a
	// person when nothing is set (Capacity.WaitingPerApp).
	DefaultWaitingPerApp int `json:"defaultWaitingPerApp"`
}

func (s *Server) capacityView(w http.ResponseWriter, r *http.Request) {
	var v CapacityView
	var err error
	if v.Saved, err = s.Store.GetCapacity(r.Context()); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	v.MaxWorkers, v.DefaultBusyPercent, v.Busy = platform.MaxWorkers, platform.DefaultBusyPercent, []string{}
	v.MaxTestCaches, v.Defaults.TestCaches = pipeline.MaxCaches, pipeline.DefaultCaches
	v.DefaultWaitingPerApp = store.DefaultWaitingPerApp
	if s.Capacity != nil {
		v.Busy = s.Capacity.Busy()
	}
	if s.Platform != nil {
		v.Defaults.ParallelRuns, v.Defaults.RunsPerApp = max(s.Platform.Workers, 1), max(s.Platform.PerApp, 1)
	}
	v.Defaults.NodesOff = []string{}
	if s.Environment != nil && s.Environment.Config.ExcludeNodes != nil {
		v.Defaults.NodesOff = s.Environment.Config.ExcludeNodes
	}
	writeJSON(w, v)
}

// getCapacity is the capacity set on the Environment page.
func (s *Server) getCapacity(w http.ResponseWriter, r *http.Request, _ string) { s.capacityView(w, r) }

// putCapacity sets how much the platform runs at once: every process
// follows it within 15 seconds, this one at once.
func (s *Server) putCapacity(w http.ResponseWriter, r *http.Request, login string) {
	var in store.Capacity
	if !readJSON(w, r, &in) {
		return
	}
	if in.ParallelRuns < 0 || in.ParallelRuns > platform.MaxWorkers || in.RunsPerApp < 0 || in.RunsPerApp > platform.MaxWorkers ||
		in.StepCPUMillis < 0 || (in.StepCPUMillis > 0 && in.StepCPUMillis < 250) || in.StepCPUMillis > 64_000 || len(in.NodesOff) > 100 ||
		in.BusyPercent < 0 || (in.BusyPercent > 0 && in.BusyPercent < 50) || in.BusyPercent > 100 ||
		in.TestCaches < 0 || in.TestCaches > pipeline.MaxCaches {
		httpError(w, http.StatusBadRequest, "runs at once and per app go from 1 to 8, a step's CPU from 0.25 cores, a busy node from 50% to 100%, and the caches of a test from 1 to 6")
		return
	}
	if in.WaitingPerApp < -1 || in.WaitingPerApp > 50 {
		httpError(w, http.StatusBadRequest, "an app's deliveries waiting for a person go from 1 to 50 (-1: no limit)")
		return
	}
	nodes := []string{}
	for _, n := range in.NodesOff {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(nodes, n) {
			nodes = append(nodes, n)
		}
	}
	in.NodesOff = nodes
	// The nodes «a ratos» are set from their drawers: kept as they are.
	if in.ARatos == nil {
		if saved, err := s.Store.GetCapacity(r.Context()); err == nil {
			in.ARatos = saved.ARatos
		}
	}
	if err := s.Store.SaveCapacity(r.Context(), in, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.Capacity != nil {
		if c, err := s.Store.GetCapacity(r.Context()); err == nil {
			s.Capacity.Set(c)
		}
	}
	s.Log.Info("capacity saved", "parallel", in.ParallelRuns, "perApp", in.RunsPerApp, "stepCPU", in.StepCPUMillis, "nodesOff", in.NodesOff, "busy", in.BusyPercent, "testCaches", in.TestCaches, "by", login)
	s.capacityView(w, r)
}

// sugerirCapacidad is «Sugerir» on the Environment page (encargo 128):
// from the last two weeks' steps and runs and the free cores now, which
// nodes to take out of CI, how many runs at once, the CPU of a step and
// when a node is busy, each with its numbers. It changes nothing: the
// person applies what they choose, as any change of the capacity.
func (s *Server) sugerirCapacidad(w http.ResponseWriter, r *http.Request, _ string) {
	saved, err := s.Store.GetCapacity(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now()
	pasos, corridas, err := s.Store.ParaSugerir(r.Context(), now.Add(-sugerir.Ventana))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	act := sugerir.Actual{ParallelRuns: saved.ParallelRuns, RunsPerApp: saved.RunsPerApp, StepCPUMillis: saved.StepCPUMillis,
		BusyPercent: saved.BusyPercent, NodesOff: slices.Clone(saved.NodesOff), MaxWorkers: platform.MaxWorkers}
	if s.Platform != nil {
		if act.ParallelRuns <= 0 {
			act.ParallelRuns = max(s.Platform.Workers, 1)
		}
		if act.RunsPerApp <= 0 {
			act.RunsPerApp = max(s.Platform.PerApp, 1)
		}
	}
	if act.BusyPercent <= 0 {
		act.BusyPercent = platform.DefaultBusyPercent
	}
	if s.Environment != nil {
		act.NodesOff = append(act.NodesOff, s.Environment.Config.ExcludeNodes...)
	}
	in := sugerir.Entrada{Pasos: pasos, Corridas: corridas, Actual: act}
	if s.Capacity != nil {
		in.Libres = s.Capacity.Libres()
	}
	writeJSON(w, sugerir.Sugerir(in, now))
}
