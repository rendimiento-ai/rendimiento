package pipeline

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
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
// builds on Raspberry Pi nodes are CPU and memory bound.
type Runner struct {
	Exec     Executor
	Recorder Recorder
	// Log gets the stack of a step that panicked (slog.Default when nil).
	Log *slog.Logger
	sem chan struct{}
}

// NewRunner returns a Runner that runs at most maxParallel steps at a time across all runs.
func NewRunner(exec Executor, rec Recorder, maxParallel int) *Runner {
	if maxParallel < 1 {
		maxParallel = 1
	}
	return &Runner{Exec: exec, Recorder: rec, sem: make(chan struct{}, maxParallel)}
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
	var (
		mu        sync.Mutex
		results   = map[string]StepResult{}
		done      = map[string]chan struct{}{}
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
	for _, s := range steps {
		done[s.ID] = make(chan struct{})
	}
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
				select {
				case r.sem <- struct{}{}:
					// A step waiting for room gives its slot back meanwhile;
					// a panic gives it back too (Soltar gives it once).
					slot := &lugar{sem: r.sem, tiene: true}
					defer slot.Soltar()
					r.Recorder.StepUpdate(runID, s.ID, StepResult{Status: StatusRunning, Started: time.Now()})
					w := r.Recorder.StepLog(runID, s.ID)
					res = r.ejecutar(ConSoltador(ctx, slot), runID, src, s, w)
					w.Close()
					slot.Soltar()
					if res.Status != StatusSucceeded && ctx.Err() != nil {
						// Stopped part way: say why, not how it ended.
						started := res.Started
						res = cancelled()
						res.Started, res.Finished = started, time.Now()
					}
				case <-ctx.Done():
					res = cancelled()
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
	return r.Exec.Execute(ctx, runID, src, s, w)
}

// panico is the result of a step that panicked: its stack goes to the
// process's log and, when there is one, to the step's.
func (r *Runner) panico(runID, stepID string, v any, w io.Writer) StepResult {
	pila := debug.Stack()
	log := r.Log
	if log == nil {
		log = slog.Default()
	}
	log.Error("step panicked", "run", runID, "step", stepID, "panic", fmt.Sprint(v), "stack", string(pila))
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

// lugar is a step's slot of the Runner, given back while it waits for room
// and taken again when it has it.
type lugar struct {
	sem   chan struct{}
	mu    sync.Mutex
	tiene bool
}

// Soltar gives the slot back (once).
func (l *lugar) Soltar() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tiene {
		<-l.sem
		l.tiene = false
	}
}

// Volver takes a slot again, waiting for one.
func (l *lugar) Volver(ctx context.Context) error {
	l.mu.Lock()
	tiene := l.tiene
	l.mu.Unlock()
	if tiene {
		return nil
	}
	select {
	case l.sem <- struct{}{}:
		l.mu.Lock()
		l.tiene = true
		l.mu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
