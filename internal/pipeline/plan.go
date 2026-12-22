// Package pipeline plans and executes CI runs. Every step is a Kubernetes
// pod: an init container clones the commit, then the step runs its tests or
// drives the cluster's BuildKit daemon to build and push an image.
package pipeline

import (
	"fmt"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// Kind is what a step does: test, build, or run a task.
type Kind string

const (
	KindTest  Kind = "test"
	KindBuild Kind = "build"
	KindTask  Kind = "task"
)

// Status is a step's state.
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusSkipped   Status = "skipped" // a dependency failed
	StatusReused    Status = "reused"  // unchanged since the last release; its image is reused
	// StatusWaiting: the branch has not reached the step's rung (from:);
	// it runs when the branch climbs, on the same commit. Not a failure.
	StatusWaiting Status = "waiting"
)

// Done reports whether the step has finished (in any way). A waiting step
// is done for this rung: nothing more happens until the branch climbs.
func (s Status) Done() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusSkipped || s == StatusReused || s == StatusWaiting
}

// Step is one node of the run's DAG.
type Step struct {
	ID        string   `json:"id"` // "<service>:<kind>"
	Service   string   `json:"service"`
	Kind      Kind     `json:"kind"`
	Path      string   `json:"path"`
	Image     string   `json:"image,omitempty"`   // test image
	Command   string   `json:"command,omitempty"` // test command
	DependsOn []string `json:"dependsOn,omitempty"`
	// Target is the image name pushed by a build step (without tag).
	Target     string `json:"target,omitempty"`
	Dockerfile string `json:"dockerfile,omitempty"`
	// Builder is dockerfile, railpack or empty: decided in the build pod
	// (the Dockerfile if the folder has one, Railpack otherwise).
	Builder   string            `json:"builder,omitempty"`
	Start     string            `json:"start,omitempty"`
	BuildArgs map[string]string `json:"buildArgs,omitempty"`

	// Task steps: the app (whose namespace holds the secrets they read),
	// environment, secrets, resources and an optional shorter timeout.
	App       string            `json:"app,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Secrets   []string          `json:"secrets,omitempty"`
	SecretEnv map[string]string `json:"secretEnv,omitempty"`
	Resources spec.Resources    `json:"resources,omitempty"`
	Timeout   time.Duration     `json:"timeout,omitempty"`
	// Optional steps may fail without failing the run.
	Optional bool `json:"optional,omitempty"`
	// Desde is the rung the step runs from (1 Cada envío … 4 Principal):
	// its own from:, raised to that of any step it waits for.
	Desde int `json:"desde,omitempty"`
	// Modo is the test's or task's mode: (always, changes, manual or "").
	Modo string `json:"modo,omitempty"`
	// APedido («a pedido», encargo 173): the step never runs by itself; it
	// waits until someone asks for it. Its own mode: manual, or that of a
	// step it waits for.
	APedido bool `json:"aPedido,omitempty"`

	// Test and task steps: a throwaway Postgres next to the step
	// (DATABASE_URL), and a /cache kept between runs (a volume per app
	// and step, or a few: see KubeExecutor.Caches).
	Postgres bool `json:"postgres,omitempty"`
	Cache    bool `json:"cache,omitempty"`

	// CacheSlot is which of the step's caches this run got (0: the first);
	// the executor chooses it when the step starts.
	CacheSlot int `json:"-"`
	// otroBuildkit is the daemon of a node «a ratos» that builds a build's
	// other architecture's half ("" when none is on): set when it starts.
	otroBuildkit string
	// evitar are nodes «a ratos» that shut down under this step: its second
	// try stays off them.
	evitar []string
	// mejorNo and sinCaches are the node and the caches the step's first try
	// failed on (tropiezos.go): the second goes elsewhere if it can.
	mejorNo   string
	sinCaches []int
}

// TaskStepID is the ID of a task's step.
func TaskStepID(name string) string { return name + ":task" }

// TaskKey is the Service field of a task's step: what change detection and
// the run page group it by.
func TaskKey(name string) string { return "task:" + name }

// Source identifies the commit being built.
type Source struct {
	// Repo is owner/name on GitHub, or the address another forja clones
	// from (the platform's cloneURL: GitLab's, Bitbucket's).
	Repo   string
	SHA    string
	Branch string
	// Deploy is true for pushes to the default branch; PR runs only verify.
	Deploy bool
	// App is the app's name: the Runner looks up how long its steps took
	// before, to give a turn first to those with the most work behind them.
	App string
}

// CloneURL is where a pod clones Repo from: Repo itself when it is an
// address, GitHub's for owner/name.
func (s Source) CloneURL() string {
	if strings.Contains(s.Repo, "://") {
		return s.Repo
	}
	return "https://github.com/" + s.Repo + ".git"
}

// Ref is what a pod checks out: the commit, or the branch's head when no
// commit is given.
func (s Source) Ref() string {
	if s.SHA != "" {
		return s.SHA
	}
	return s.Branch
}

// Plan builds the DAG for a spec: per service, its test (if configured) and
// its build, side by side; job images; the builds (test and build); then
// tasks, after the builds (and their tests) and tasks they name. A release
// needs every step to succeed, so an image is only released once tested;
// building while testing saves the wait. Services are independent of each
// other and run in parallel.
func Plan(app, registry string, s spec.Spec) []Step {
	var steps []Step
	for _, svc := range s.Services {
		if svc.Image != "" {
			continue // ready-made image: nothing to test or build
		}
		build := Step{
			ID: svc.Name + ":build", Service: svc.Name, Kind: KindBuild, Path: svc.Path,
			Target: fmt.Sprintf("%s/%s-%s", registry, app, svc.Name), Dockerfile: svc.Build.Dockerfile,
			Builder: svc.Build.Builder, Start: svc.Build.Start, BuildArgs: svc.Build.Args,
			Desde: svc.Build.Rung(),
		}
		if svc.Test != nil {
			steps = append(steps, testStep(app, svc.Name, svc.Name, svc.Path, *svc.Test))
		}
		steps = append(steps, build)
	}
	for _, b := range s.Builds {
		build := Step{
			ID: b.Name + ":build", Service: b.ImageKey(), Kind: KindBuild, Path: b.Path,
			Target: fmt.Sprintf("%s/%s-%s", registry, app, b.Name), Dockerfile: b.Build.Dockerfile,
			Builder: b.Build.Builder, Start: b.Build.Start, BuildArgs: b.Build.Args,
			Desde: b.Build.Rung(),
		}
		if b.Test != nil {
			steps = append(steps, testStep(app, b.Name, b.ImageKey(), b.Path, *b.Test))
		}
		steps = append(steps, build)
	}
	for _, j := range s.Jobs {
		if j.Path == "" {
			continue
		}
		steps = append(steps, Step{
			ID: "job-" + j.Name + ":build", Service: j.ImageKey(), Kind: KindBuild, Path: j.Path,
			Target: fmt.Sprintf("%s/%s-%s", registry, app, j.Name), Dockerfile: j.Build.Dockerfile,
			Builder: j.Build.Builder, Start: j.Build.Start, BuildArgs: j.Build.Args,
			Desde: j.Build.Rung(),
		})
	}
	for _, t := range s.Tasks {
		if t.Deploys() {
			continue // runs around the deploy, in the app's namespace
		}
		step := Step{
			ID: TaskStepID(t.Name), Service: TaskKey(t.Name), Kind: KindTask, Path: t.Path,
			Image: t.Image, Command: t.Command, App: app, Env: t.Env, Secrets: t.Secrets, SecretEnv: t.SecretEnv,
			Resources: spec.ResourcesFor(t.Size, t.Resources), Timeout: time.Duration(t.Timeout) * time.Second,
			Optional: t.Optional, Postgres: t.Postgres, Cache: t.Cache,
			Desde: t.Rung(), Modo: t.Mode, APedido: t.Mode == spec.ModeManual,
		}
		for _, a := range t.After {
			if isTask(s, a) {
				step.DependsOn = append(step.DependsOn, TaskStepID(a))
			} else {
				// A tested image: its build and, when it has one, its test.
				step.DependsOn = append(step.DependsOn, a+":build")
				if hasTest(s, a) {
					step.DependsOn = append(step.DependsOn, a+":test")
				}
			}
		}
		steps = append(steps, step)
	}
	return raiseRungs(steps)
}

// raiseRungs gives every step at least the rung of the steps it waits for:
// a task after a build that waits for «En revisión» waits with it. A step
// after one on request is on request too: it cannot run before it.
func raiseRungs(steps []Step) []Step {
	at := make(map[string]int, len(steps))
	for i := range steps {
		at[steps[i].ID] = i
	}
	for changed := true; changed; {
		changed = false
		for i := range steps {
			for _, d := range steps[i].DependsOn {
				j, ok := at[d]
				if !ok {
					continue
				}
				if steps[j].Desde > steps[i].Desde {
					steps[i].Desde = steps[j].Desde
					changed = true
				}
				if steps[j].APedido && !steps[i].APedido {
					steps[i].APedido = true
					changed = true
				}
			}
		}
	}
	return steps
}

// testStep is the test of a service or build named name, whose image key is key.
func testStep(app, name, key, dir string, t spec.Test) Step {
	return Step{
		ID: name + ":test", Service: key, Kind: KindTest, Path: dir, Image: t.Image, Command: t.Command,
		App: app, Env: t.Env, Resources: t.Requests(), Timeout: time.Duration(t.Timeout) * time.Second,
		Postgres: t.Postgres, Cache: t.Cache, Desde: t.Rung(), Modo: t.Mode, APedido: t.Mode == spec.ModeManual,
	}
}

// isTask reports whether name is a task of the spec.
func isTask(s spec.Spec, name string) bool {
	for _, t := range s.Tasks {
		if t.Name == name {
			return true
		}
	}
	return false
}

// hasTest reports whether the service or build named name has a test step.
func hasTest(s spec.Spec, name string) bool {
	for _, svc := range s.Services {
		if svc.Name == name {
			return svc.Test != nil && svc.Image == ""
		}
	}
	for _, b := range s.Builds {
		if b.Name == name {
			return b.Test != nil
		}
	}
	return false
}
