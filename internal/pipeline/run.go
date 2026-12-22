package pipeline

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/espejos"
)

// StepResult is what an executor reports for one step.
type StepResult struct {
	Status   Status
	Digest   string // sha256:... for successful build steps
	Message  string
	Started  time.Time
	Finished time.Time
	// Lugares is where the step ran: the node of its pod (a test, a task),
	// or of the BuildKit daemons that built each architecture's half.
	Lugares []Lugar

	// seApago is the node «a ratos» that shut down under the step (the
	// executor runs it again elsewhere, once).
	seApago string
	// tropiezo is what failed under the step that is not its own, on which
	// node and with which cache (tropiezos.go: it runs again, once).
	tropiezo tropiezo
	enNodo   string
	ranura   int
	volumen  string
}

// Lugar is a node a step (or one half of an image) ran on, with its
// architecture.
type Lugar struct {
	Nodo string `json:"nodo"`
	Arch string `json:"arch,omitempty"`
}

// Executor runs a single step to completion, writing its logs to w.
type Executor interface {
	Execute(ctx context.Context, runID string, src Source, step Step, w io.Writer) StepResult
}

// Recorder persists step progress and logs (Postgres + SSE fan-out in production).
type Recorder interface {
	StepUpdate(runID string, stepID string, r StepResult)
	StepLog(runID, stepID string) io.WriteCloser
}

// --8<-- [start:runner]

// Runner executes run DAGs with a global cap on concurrent steps, because
// builds on Raspberry Pi nodes are CPU and memory bound. A free slot goes
// to the waiting step with the highest priority (turnos): a deploy's
// first, then the one with the most work behind it.
type Runner struct {
	Exec     Executor
	Recorder Recorder
	// Log gets the stack of a step that panicked (slog.Default when nil).
	Log *slog.Logger
	// Duraciones says how long each step of an app took before (Postgres);
	// without it, or when it fails, every step counts as one minute.
	Duraciones Duraciones
	// Espejos are the cluster's package mirrors, which every step gets
	// (encargo 114).
	Espejos espejos.Espejos
	turnos  *turnos
}

// Duraciones knows how long the steps of an app took before: each step's
// expected duration, and the median of all of them for a step with none.
type Duraciones interface {
	DuracionesDePasos(ctx context.Context, app string) (porPaso map[string]time.Duration, mediana time.Duration, err error)
}

// duracionesEspera is how long a run waits for its steps' history before
// it starts without it.
const duracionesEspera = 2 * time.Second

// NewRunner returns a Runner that runs at most maxParallel steps at a time across all runs.
func NewRunner(exec Executor, rec Recorder, maxParallel int) *Runner {
	return &Runner{Exec: exec, Recorder: rec, turnos: nuevosTurnos(maxParallel)}
}

// --8<-- [end:runner]

// Run executes steps respecting DependsOn and returns each step's result.
// A failed step marks everything that depends on it as skipped, and stops
// the rest of the run (unless it is optional): its other steps are skipped
// or cancelled, since the run has failed anyway (a build beside a failed
// test would only hold up the next run).
func (r *Runner) Run(parent context.Context, runID string, src Source, steps []Step) (map[string]StepResult, error) {
	if err := validate(steps); err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancel(parent)
	defer stop()
	rango := r.rangos(ctx, src.App, steps)
	var (
		mu        sync.Mutex
		results   = map[string]StepResult{}
		done      = map[string]chan struct{}{}
		lugares   = map[string]*lugar{}
		siguen    = map[string][]Step{} // the steps that depend on each
		wg        sync.WaitGroup
		stoppedBy string // the step whose failure stopped the run
	)
	// cancelled is the result of a step the run did not let finish.
	cancelled := func() StepResult {
		mu.Lock()
		defer mu.Unlock()
		if stoppedBy != "" && parent.Err() == nil {
			return StepResult{Status: StatusSkipped, Message: fmt.Sprintf("stopped: %s failed", stoppedBy)}
		}
		return StepResult{Status: StatusSkipped, Message: "run cancelled"}
	}
	var listos []*lugar
	for _, s := range steps {
		done[s.ID] = make(chan struct{})
		lugares[s.ID] = r.turnos.lugar(src.Deploy, rango[s.ID])
		for _, d := range s.DependsOn {
			siguen[d] = append(siguen[d], s)
		}
		if len(s.DependsOn) == 0 {
			listos = append(listos, lugares[s.ID])
		}
	}
	// adelantar puts in line the steps that id's success leaves ready,
	// before id gives its slot back, so the slot can go to them rather than
	// to a step of less rank that was already waiting.
	adelantar := func(id string) {
		var ya []*lugar
		mu.Lock()
		for _, d := range siguen[id] {
			ok := true
			for _, dep := range d.DependsOn {
				if dep != id && results[dep].Status != StatusSucceeded {
					ok = false
				}
			}
			if ok {
				ya = append(ya, lugares[d.ID])
			}
		}
		mu.Unlock()
		r.turnos.formar(ya...)
	}
	// The steps ready from the start get in line together: the free slots
	// go to those with the most work behind them, not to whichever
	// goroutine gets there first.
	r.turnos.formar(listos...)
	for _, s := range steps {
		wg.Add(1)
		go func(s Step) {
			defer wg.Done()
			defer close(done[s.ID])
			// A panic outside the executor (the Recorder's) fails the step
			// and stops the run, rather than the whole process with every
			// run it has going; the slot was given back by its own defer.
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				res := r.panico(runID, s.ID, v, nil)
				mu.Lock()
				if _, ok := results[s.ID]; !ok {
					results[s.ID] = res
				}
				if !s.Optional && stoppedBy == "" {
					stoppedBy = s.ID
					stop()
				}
				mu.Unlock()
				func() {
					defer func() { _ = recover() }()
					r.Recorder.StepUpdate(runID, s.ID, res)
				}()
			}()
			// Whatever happens, the step leaves the line or gives its slot
			// back (once). A step waiting for room in the taquilla gives it
			// back meanwhile, and asks again from its place (Volver).
			slot := lugares[s.ID]
			defer slot.Soltar()
			for _, dep := range s.DependsOn {
				select {
				case <-done[dep]:
				case <-ctx.Done():
				}
			}
			mu.Lock()
			blocked := ""
			for _, dep := range s.DependsOn {
				if results[dep].Status != StatusSucceeded {
					blocked = dep
				}
			}
			mu.Unlock()

			var res StepResult
			switch {
			case ctx.Err() != nil:
				res = cancelled()
			case blocked != "":
				res = StepResult{Status: StatusSkipped, Message: blocked + " did not succeed"}
			default:
				if err := slot.Volver(ctx); err != nil {
					res = cancelled()
					break
				}
				r.Recorder.StepUpdate(runID, s.ID, StepResult{Status: StatusRunning, Started: time.Now()})
				w := r.Recorder.StepLog(runID, s.ID)
				res = r.ejecutar(ConSoltador(ctx, slot), runID, src, s, w)
				w.Close()
				if res.Status == StatusSucceeded && ctx.Err() == nil {
					adelantar(s.ID)
				}
				slot.Soltar()
				if res.Status != StatusSucceeded && ctx.Err() != nil {
					// Stopped part way: say why, not how it ended.
					started := res.Started
					res = cancelled()
					res.Started, res.Finished = started, time.Now()
				}
			}
			r.Recorder.StepUpdate(runID, s.ID, res)
			mu.Lock()
			results[s.ID] = res
			if res.Status == StatusFailed && !s.Optional && stoppedBy == "" {
				stoppedBy = s.ID
				stop()
			}
			mu.Unlock()
		}(s)
	}
	wg.Wait()
	return results, nil
}

// rangos is each step's rank (see rangos in turnos.go), from how long the
// app's steps took before; without that history every step counts the same.
func (r *Runner) rangos(ctx context.Context, app string, steps []Step) map[string]time.Duration {
	var (
		dur     map[string]time.Duration
		mediana time.Duration
	)
	if r.Duraciones != nil && app != "" {
		c, cancel := context.WithTimeout(ctx, duracionesEspera)
		d, m, err := r.Duraciones.DuracionesDePasos(c, app)
		cancel()
		if err == nil {
			dur, mediana = d, m
		} else {
			r.log().Warn("no step history: every step counts the same", "app", app, "err", err)
		}
	}
	return rangos(steps, dur, mediana)
}

func (r *Runner) log() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.Default()
}

// ejecutar runs one step; a panic in its executor fails the step, with the
// panic and its stack in the step's log, instead of the process.
func (r *Runner) ejecutar(ctx context.Context, runID string, src Source, s Step, w io.Writer) (res StepResult) {
	started := time.Now()
	defer func() {
		if v := recover(); v != nil {
			res = r.panico(runID, s.ID, v, w)
			res.Started = started
		}
	}()
	return r.Exec.Execute(ctx, runID, src, conEspejos(s, r.Espejos), w)
}

// panico is the result of a step that panicked: its stack goes to the
// process's log and, when there is one, to the step's.
func (r *Runner) panico(runID, stepID string, v any, w io.Writer) StepResult {
	pila := debug.Stack()
	r.log().Error("step panicked", "run", runID, "step", stepID, "panic", fmt.Sprint(v), "stack", string(pila))
	if w != nil {
		func() {
			defer func() { _ = recover() }() // a log that panics too says nothing more
			fmt.Fprintf(w, "\nrendimiento: the step panicked: %v\n%s", v, pila)
		}()
	}
	return StepResult{Status: StatusFailed, Message: fmt.Sprintf("the step panicked: %v", v), Finished: time.Now()}
}

// validate rejects unknown dependencies and cycles.
func validate(steps []Step) error {
	byID := map[string]Step{}
	for _, s := range steps {
		if _, dup := byID[s.ID]; dup {
			return fmt.Errorf("duplicate step %s", s.ID)
		}
		byID[s.ID] = s
	}
	state := map[string]int{} // 0 unvisited, 1 visiting, 2 done
	var visit func(id string) error
	visit = func(id string) error {
		switch state[id] {
		case 1:
			return fmt.Errorf("dependency cycle at %s", id)
		case 2:
			return nil
		}
		state[id] = 1
		for _, d := range byID[id].DependsOn {
			if _, ok := byID[d]; !ok {
				return fmt.Errorf("step %s depends on unknown step %s", id, d)
			}
			if err := visit(d); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}
	for _, s := range steps {
		if err := visit(s.ID); err != nil {
			return err
		}
	}
	return nil
}
