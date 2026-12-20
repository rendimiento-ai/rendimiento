# The CI engine

The CI engine (`internal/pipeline`, driven by `internal/platform`) turns a commit into tested images. It has three parts: a **planner** that turns a spec into a graph of steps, a **runner** that executes the graph with a concurrency limit, and an **executor** that runs each step as a Kubernetes pod.

```mermaid
flowchart LR
    spec[rendimiento.yaml] --> plan[Plan]
    plan --> steps[[steps: DAG]]
    steps --> runner[Runner<br/>≤ MAX_PARALLEL_STEPS]
    runner --> exec[KubeExecutor]
    exec --> pod1[pod: api:test]
    exec --> pod2[pod: api:build]
    exec --> pod3[pod: web:build]
    pod2 & pod3 --> bk[BuildKit pool] --> reg[(registry)]
```

## Planning: `Plan`

`pipeline.Plan(app, registry, spec)` returns the steps for a run:

- for each service **built from the repo** (not a ready-made `image:`): a `build` step, and beside it a `test` step if the service has `test:`. They run **at the same time**: a release needs every step to succeed, so an untested image is never released, and the build does not wait for the tests;
- for each **job** with its own `path`: a build step (`job-<name>:build`);
- for each **task**: a `task` step (`<name>:task`) that depends on the builds (and their tests) and tasks in its `after:` ([Tasks](../guide/tasks.md));
- steps of different services are independent, so they run in parallel.

Each `Step` carries what its pod needs: the folder, the test image and command, or the image name to push (`registry/<app>-<service>`), the Dockerfile, the builder choice (`dockerfile`, `railpack` or automatic), Railpack's start command and build arguments.

## Running the graph: `Runner`

`Runner.Run` starts **one goroutine per step**. Each waits for the steps it depends on (a closed channel per step signals "done"), then asks for one of the **slots**, `MAX_PARALLEL_STEPS` (4) shared by *all* runs, so the cluster never runs more than that many steps at once. A free slot does not go to whichever step got there first, but to the waiting step with the highest priority: a deploy's step before a branch's, then the step with the most work behind it, then the one that has waited longest. The work behind a step is its **rank**, as in HEFT (Topcuoglu, Hariri and Wu, 2002): its expected duration plus the highest rank among the steps that depend on it, that is, how long the run still has to go from it on its longest path. A step's expected duration is the moving average of the times it took in the app's last 50 runs (the newest counting most); a step with no history counts as the median of the app's steps, and an app with none counts each step as a minute. So a long build with a task after it starts before short tests that nothing waits for, and the task gets the slot the build frees. A step that has waited more than 10 minutes goes before every step that came after it, deploy or not, so none waits for ever. The steps ready when a run starts get in line together, and a step that ends puts the steps it leaves ready in line before it gives its slot back. A step waiting for room in the taquilla gives its slot back meanwhile and asks again from its place in line. If a dependency did not succeed, the step is marked **skipped** without running. A required step that **fails stops the run**: the steps still waiting are skipped and the running ones are cancelled (their pods deleted), all marked *stopped: &lt;step&gt; failed*, so a failed test does not leave a build holding up the app's next run. The run's message names the step that failed.

```go
--8<-- "internal/pipeline/run.go:runner"
```

```go
--8<-- "internal/pipeline/turnos.go:rangos"
```

The runner knows nothing about Kubernetes or Postgres: it talks to an `Executor` (runs a step) and a `Recorder` (stores status and logs). In production those are the `KubeExecutor` and the platform; in tests they are fakes that record the order of execution. This is what lets `run_test.go` check concurrency limits and skipping in milliseconds.

## Running a step: the build pod

`KubeExecutor.Execute` runs each step as a pod in `rendimiento-builds`:

```mermaid
flowchart LR
    subgraph pod[pod run-42-api-build-x7k2p]
        direction LR
        clone[init: clone<br/>alpine/git<br/>shallow fetch of the commit] --> plan[init: plan<br/>railpack CLI<br/>Dockerfile or Railpack?]
        plan --> step[step<br/>moby/buildkit client<br/>buildctl build … push]
    end
    secret[(Secret run-42-…<br/>GitHub token, 1 hour)] -.-> clone
    ws[(emptyDir /workspace)] --- clone & plan & step
    step -- tcp :1234 --> bk[BuildKit daemon]
    step -- termination message --> digest[sha256 digest]
```

1. A **Secret** with a fresh installation token (valid for an hour) is created for the pod; the clone container reads it.
2. **clone** (init container): `git fetch --depth 1` of exactly the commit into `/workspace/src`.
3. **plan** (init container, build steps only): decides the builder, and for Railpack writes its build plan.
4. **step**: for a test, the service's test image runs the test command in the service's folder; for a task, the task's image runs its command with its environment and secrets (copied into the pod's own secret, and masked in the log); for a build, `buildctl` sends the build to BuildKit, which pushes the image. The image **digest** is written to `/dev/termination-log`, and the executor reads it from the pod status: no log parsing.
5. Logs of every container are streamed into the step's log as they happen.
6. The pod and the secret are deleted, whatever happened.

The scripts, exactly as they run:

```bash
--8<-- "internal/pipeline/kube.go:scripts"
```

### Guard rails on build pods

- **No Kubernetes credentials** (`automountServiceAccountToken: false`).
- **Network isolation** (NetworkPolicy `isolate-builds`): only DNS, BuildKit on port 1234 and the public internet; not other apps, databases, the Kubernetes API or the home network. Code from a repository (a test, a `RUN` line) cannot reach anything else.
- **Node exclusion** (`BUILD_EXCLUDE_NODES`): nodes that cannot enforce NetworkPolicy, or are reserved for other work, are listed here. The control plane is excluded by its taint.
- **A deadline** (`STEP_TIMEOUT`, 45 minutes) on each pod.
- **Retries of transient API errors** (`transientRetry`): creating the secret or pod is retried on "database is locked", 5xx and timeouts, which happen when the control plane is busy.
- **Random pod-name suffixes**, so a retried run never collides with pods its interrupted predecessor left behind.

## Running a step without a cluster: `LocalExecutor` {#running-a-step-without-a-cluster}

`LocalExecutor` runs the same steps on one machine, for rendimiento without Kubernetes. Each part of the pod becomes a container of the machine's engine, through `internal/motor`: `nerdctl` (containerd, recommended) or `docker`, which take almost the same commands. The clone and the step share a named volume; a test's Postgres runs beside it and the test shares its network (`--network container:`), so `DATABASE_URL` is the same `127.0.0.1` as in the pod; a test's cache is a named volume per app and step; a build runs `buildctl` against a local BuildKit (its socket mounted into the container, since with rootless containerd the host's network is not the machine's; or a TCP address on the host's network) and registry, and the executor reads the image's digest from the last line of its log. CPU and memory limits become `--cpus` and `--memory`. What it lacks is the build namespace's NetworkPolicy: a step can reach the local network. Tasks with secrets do not run there yet. `TestLocalReal` runs real steps on a machine with an engine, a BuildKit and a registry at `localhost:5000`; it is skipped unless `RENDIMIENTO_MOTOR_REAL` names the BuildKit.

## Change detection: building only what changed

For a push to the default branch, `Platform.changes` compares the new commit with the commit of the last release (GitHub's compare API). With that list of files, `reusable` keeps the image of every service whose folder (and `watch:` paths) did not change; its steps show **reused**. `skippedTasks` skips tasks the same way, and also skips `when: deploy` tasks on branches. Anything uncertain means a full build:

- manual runs and branch builds;
- no earlier release, or it was not a full commit;
- a truncated diff (GitHub lists at most 300 files);
- a change to `rendimiento.yaml` itself;
- a service at the repository root (any change touches it).

## Around a run

- **Check runs**: `startCheck` creates a GitHub check "in progress" on the commit with a link to the run; `finishCheck` completes it with success, failure or cancelled.
- **Logs and live updates**: the platform's recorder (`platform/recorder.go`) buffers each step's output, appends it to the step's row in Postgres (keeping the last 1 MB, where errors are) and publishes it to the events hub, which streams it to open browsers over Server-Sent Events.
- **Cancelling**: `Platform.Cancel` cancels the run's context; running pods are deleted and waiting steps become skipped.
- **Restarts**: runs left `running` by a dead process are requeued on startup (`RequeueOrphans`, at most twice), and leftover pods are deleted (`KubeExecutor.Cleanup`). Both happen only in the process that holds the queue's advisory lock in Postgres (`Store.LockQueue`), which also works the queue: a second copy of the platform waits for the lock rather than requeuing runs the first is still doing. Postgres lets the lock go when its holder dies.
- **Releases**: when every required step of a deploy run succeeded (a failed `optional` task doesn't count), `platform.release` records the images by digest (new ones, reused ones, and ready-made `image:` services as given) and updates the `App` object. That hands over to the [controller](controller.md).

## Where to change what

| To… | Change |
|---|---|
| add a new kind of step | `Kind` and `Plan` in `plan.go`, the container in `KubeExecutor.pod`, the spec field in `internal/spec`; `task` steps (`task.go`) are the most recent example |
| run more steps at once | `MAX_PARALLEL_STEPS` (mind the Pis' memory) |
| change what a build pod may reach | `deploy/networkpolicy.yaml` |
| support a new registry or auth | the `--output` / cache options in `buildScript`, credentials as a secret mounted in the step container |

## Integration candidates {#integration-candidates}

The integration queue worker checks the first approved request for each app with a supported forge; in an app that merges through its queue it also prepares the next ones, each on top of the candidate ahead of it (`internal/platform/cola_especula.go`, [several at once](../guide/builds.md#integration-queue)). If the default branch advances, the same request keeps its position and gets fresh CI on a new candidate. If it no longer merges, the worker tries to resolve the conflict on the pull request's branch, or hands it to an agent (`internal/platform/choques.go`, `sintaxis.go`; [when one conflicts](../guide/builds.md#queue-conflicts)). If the pull request commit changes, the request closes and the new commit needs its own approval. Retired scratch branches stay available until CI finishes, then the worker retries cleanup as needed. This worker prepares and tracks CI evidence. Publishing a tested commit is a separate operation.

In a GitHub app that merges manually, open a ready pull request into the default branch. From the passing run of that exact commit, a collaborator can choose **Test with** followed by the default branch name. The run page shows the request status and links to the candidate's CI.

The local Git publication prototype checks the approved candidate's parents and compares both branch tips inside one Git transaction. Its acceptance test connects PostgreSQL queue evidence to a disposable repository. Applications still use the existing publication flow. The isolated publication flow accepts a separate human approval and queues deployment for the exact published SHA. A Git receipt lets it recover if Git commits before the queue transaction. Live use still needs authenticated approval and a server-controlled Git source for the deployment worker.
