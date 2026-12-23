# Tasks: commands in CI

A **task** is any command you want to run in CI next to the tests and builds. For example: a mobile build with Expo's EAS, a smoke test against a staging API, a script that publishes docs, or a notification. Tasks are declared under `tasks:` in `rendimiento.yaml`, and each one runs as a step of the run, with its own pod, log and status.

```yaml
services:
  - name: api
    path: api

tasks:
  - name: mobile                          # a DNS label, unique among services, jobs and tasks
    image: node:20-bookworm               # any image with the tools the command needs
    path: mobile                          # working directory; also what counts as a change
    command: npx --yes eas-cli build --platform all --non-interactive --no-wait
    secretEnv: { EXPO_TOKEN: expo/token } # one variable from a secret key

  - name: smoke
    image: curlimages/curl:8.10.1
    command: curl -fsS https://api.shop.example.com/health
    after: [api]                          # wait for the api's build (or another task)
    when: always                          # also on branches and pull requests
    optional: true                        # a failure doesn't fail the run
```

## How a task runs

```mermaid
flowchart LR
    push[push] --> plan[Plan]
    plan --> t1[api:test] --> b1[api:build]
    plan --> m[mobile:task]
    b1 --> s[smoke:task]
    b1 & m & s --> rel{all required<br/>steps succeeded?}
    rel -- yes, default branch --> release[release]
```

1. The commit is cloned into the pod, exactly as for tests and builds.
2. The command runs with `sh -c` in `image`, from `path`.
3. Its output streams into the run page like any other step.
4. The pod and its temporary secret are deleted afterwards, whatever happened.

The task's environment:

| Variable | Value |
|---|---|
| `CI` | `true` |
| `GIT_SHA`, `GIT_BRANCH` | the commit and branch being run |
| `RENDIMIENTO_APP` | the app's name (also its namespace) |
| your `env:` | as written |
| your `secrets:` and `secretEnv:` | read from the app's secrets when the step starts |

## When tasks run

| Situation | What happens |
|---|---|
| Push to the default branch | Runs, unless nothing under its `path` or `watch:` changed since the last release, or a branch's run already passed the very same files ([tested once](builds.md#only-what-changed-is-rebuilt)). |
| Push to another branch, or a pull request | Runs from the rung its `from:` names ([Rungs](peldanos.md)); without `from:`, only with `when: always`, and only when the branch changes something under its `path` or `watch:` against the default branch (once the app has a release). The default, `when: deploy`, keeps secrets away from unmerged code. |
| **Run** button, or a change to `rendimiento.yaml` | Runs (anything uncertain means "run everything"). |
| A service it waits for (`after:`) failed | Skipped. |
| A service it waits for was reused (unchanged) | Runs without waiting. |

A task at the repository root (`path: .`, the default) counts every change, so it runs on every push. Give a task its own `path` (and `watch:` for shared folders) so it only runs when something relevant changed. A mobile build that runs only when `mobile/` changes saves both time and EAS build credits.

## Success and releases

- A **required** task that fails fails the run, and **nothing is released**. That's what you want for checks such as a migration dry run, or a smoke test of something the release depends on.
- An **optional** task (`optional: true`) shows as failed on the run page, but the run still succeeds and releases.
- Tasks never produce images, so they don't change what a release contains.
- A **library** has no service to deploy: its `rendimiento.yaml` can have only `tasks:` (its tests, with `when: always`). A run on its default branch then succeeds with *tested; there is nothing to deploy*, and makes no release. The UI shows it as a **Library**, not as an app waiting for something.

## Secrets

Set the values on the app's **Settings → Secrets** page. The secrets tasks name appear there alongside the services' secrets.

- `secrets: [name]` loads every key of the secret that is a valid variable name, like `envFrom`.
- `secretEnv: { VAR: secret/key }` sets one variable. It wins over a whole secret.

When the step starts, the values are copied from the app's namespace into the step's own short-lived secret. The pod never gets access to the app's namespace, and the copy is deleted with the pod.

Values that appear in the log are replaced with `***`. That's a safety net, not a guarantee: a value printed in pieces, encoded or transformed is not caught. Don't print secrets.

## Resources and time

| Field | Default | Meaning |
|---|---|---|
| `size` | `medium` | `small`, `medium` or `large` presets (medium: 100m CPU / 256Mi, up to 1 CPU / 512Mi). |
| `resources` | | Override single values, as for services. |
| `timeout` | the platform's `STEP_TIMEOUT` (45 min) | Seconds; can only be shorter than the platform's. |

## What a task can reach

Task pods run under the same [guard rails](../architecture/pipeline.md#guard-rails-on-build-pods) as builds. They can reach the **public internet** (npm, Expo, GitHub, any public API), but **not** the cluster, other apps, databases, or your home network. So:

- **Works:** EAS builds (they run on Expo's servers), calls to public APIs and your public sites, publishing packages, notifications.
- **Doesn't work yet:** database migrations against the app's own Postgres, or calling a service only reachable inside the cluster. That needs a *post-deploy* task running in the app's namespace, which is on the [roadmap](../future/roadmap.md).

## Pre-deploy tasks

A task with **`stage: pre-deploy`** runs after the images are built but **before the rollout**. It's the place for database migrations: the schema changes before any new code serves traffic.

```yaml
tasks:
  - name: migrate
    stage: pre-deploy
    service: api                 # the api's NEW image, with the environment of the running api
    command: python manage.py migrate --noinput
```

```mermaid
flowchart LR
    ci[tests + builds pass] --> rec[release #12 recorded]
    rec --> pre{pre-deploy tasks<br/>in the app's namespace}
    pre -- all pass --> roll[roll out #12] --> post[post-deploy tasks<br/>+ verification]
    pre -- one fails --> stop[#12 not deployed<br/>the app keeps #11]
```

- **Where:** a Job in the app's namespace, like post-deploy tasks. With `service:`, it runs the service's **new** image with the environment of the Deployment **currently running** (its `DATABASE_URL`, secrets, `needs:`).
- **When it fails:** the release is recorded but **not deployed**. It shows *Not deployed* with the reason, the run fails, and you get an email ("release not deployed"). The app keeps running its current release, so nothing needs undoing. A blocked release can't be rolled back to, because its migration never succeeded.
- **The first release:** the app's environment (namespace, database, secrets) doesn't exist before it, so pre-deploy tasks are skipped with a note and run from the second release on. Make migrations safe to re-run (most migration tools are).
- **Ordering:** `after:` refers to other pre-deploy tasks. `optional: true` only reports a failure, and the release deploys anyway.

## Post-deploy tasks

A task with **`stage: post-deploy`** runs *after* the release is live, against the new version, as part of [release verification](reliability.md#verifying-each-release):

```yaml
tasks:
  - name: migrate
    stage: post-deploy
    service: api                 # the api's new image and environment (DATABASE_URL from needs…)
    command: python manage.py migrate --noinput

  - name: smoke
    stage: post-deploy
    image: curlimages/curl:8.10.1
    command: curl -fsS http://web/api/health && curl -fsS http://web/api/products | grep -q items
    after: [migrate]             # post-deploy tasks wait only for each other

  - name: report
    stage: post-deploy
    image: curlimages/curl:8.10.1
    command: ./notify-slack.sh
    optional: true               # a failure is reported, never rolled back
```

- **Where:** a Kubernetes Job in **the app's namespace**, so it reaches the app's services by name (`http://web`) and its databases. It does *not* run in the isolated build namespace.
- **Which image:** `image:` runs that image. `service:` runs **that service's live image with its environment**: env, secrets, `needs:` addresses and secret files, copied from the Deployment the controller just applied. That's exactly what a migration needs. The service's data volume isn't mounted, since it belongs to the running pod.
- **When:** once the release has rolled out healthy, alongside the verification window. Tasks without `after:` start together; a task whose `after:` failed is **skipped**.
- **What a failure does:** a required task that fails (non-zero exit, or `timeout`, default 10 minutes) **fails verification, and the release is rolled back** to the last good one. The rollback email names the task and its last lines. An `optional: true` task that fails is only reported.
- **What else they get:** `RENDIMIENTO_APP`, `RENDIMIENTO_RELEASE` and `GIT_SHA`, besides their `env`, `secrets` and `secretEnv` (read directly from the app's namespace).
- **Where you see them:** under each release in the **Releases** tab, with status, duration, the failure's reason, and a **Log** button. Jobs delete themselves after a day; the log stays with the release (its last 256 KiB).

!!! tip "Migrations belong in pre-deploy"
    A post-deploy migration runs after the new version's pods are already serving. Use [`stage: pre-deploy`](#pre-deploy-tasks) for migrations, and keep post-deploy for smoke tests and checks of the live release. Either way a rollback doesn't undo a migration, so write migrations that the previous version can also live with: add before you remove, the "expand and contract" pattern.

When verification is off (`VERIFY_WINDOW=0` or `verify.disabled`), post-deploy tasks still run once the rollout is healthy, and their results are recorded, but nothing is rolled back.

### Dry runs on branches

A post-deploy task only runs once a release is live, so a mistake in it (a smoke test that checks the wrong page) is found when it rolls a release back. A task can ask to also run **en seco** ("dry"), from a branch:

```yaml
tasks:
  - name: smoke
    stage: post-deploy
    image: curlimages/curl:8.17.0
    command: sh smoke.sh
    dryRun: true                 # also en seco, on branches
  - name: migrate
    stage: post-deploy
    service: api                 # never en seco: it writes to the database
```

- **When:** on a branch's run that passed, when the branch changes **only the checks**: the definition of post-deploy tasks or `tests:` in `rendimiento.yaml`, or the build whose image holds them (`build:<name>`, such as `e2e/`), and nothing of the app (its services, jobs, other builds, or the rest of `rendimiento.yaml`; documentation doesn't count). At least one task with `dryRun: true` must be among what changed; then every task with `dryRun: true` runs, and the app's tests too when they have it ([the app's own tests](reliability.md#the-apps-own-tests)). `after:` holds between them; one naming a task that doesn't run en seco doesn't wait for it.
- **Against what:** the release **already published**, in the app's namespace, as a Job like the release's own (named `seco-…`), with the branch's version of the task and the branch's own image of its build. Nothing of the release changes.
- **What a failure does:** it only warns. The run still passed, and its page says **Passed, with a warning**, with the checks in a dashed section of their own (*En seco, against the published release #N*) and each one's log. rendimiento doesn't merge the branch by itself, and its GitHub check concludes `action_required` instead of success, so Renovate's automerge waits too, as for [paths no step tests](builds.md#what-no-step-tests). A person can still merge it: in an app that merges by itself, **Merge anyway** on the run's page merges it, turns the check green, and leaves a note in the Ruta; elsewhere, merge it in GitHub.
- **Never with `service:`:** such a task runs in the service's environment, its database included, so it would write to production from a branch. `dryRun: true` with `service:` is refused, and so is `dryRun:` on a build or pre-deploy task. Even without `service:`, a post-deploy task can write (a message to Slack): ask for `dryRun` only for those that only read.
- **Nothing published yet:** the run says the checks run en seco once there is a release.
- **A branch that changes the app too** (a dependency update) runs nothing en seco against production. With [previews](../future/previews.md), its checks run against **a copy of the branch** instead (below); without them, the run says so, with a link to turn them on.
- **A branch that touches neither** the app nor its checks (only the book, say) runs nothing en seco.

#### Against a copy of the branch {#dry-runs-against-a-copy}

When the branch changes the app and the app has `previews:`, its steps passed and the checks with `dryRun: true` run against the branch itself, live:

- **Its pull request's copy**, when the branch has one: rendimiento waits until the copy runs this commit (as long as a release's rollout may take, 10 minutes by default), then runs the checks against it, in its namespace, as `seco-…` Jobs. The tests reach the copy's address (`BASE_URL`), and the pull request's comment says how they went. The run's page links to the copy while it lives.
- **A short copy**, when the branch has no pull request yet: made only for the checks, under the same rules as a pull request's (a quarter of the CPU and memory, a database of its own as `previews.data` says, never production's data), at `seco-<run>` instead of `pr-<number>` (`tienda.example.com` → `tienda-seco-1802.example.com`), and deleted when the checks end. It counts toward `previews.max`; when the app already has that many copies, no short copy is made (a pull request's copy is never deleted for one) and the run says why.
- **Warn only**, as against the published release: a check that fails, or a copy that never comes to run the commit (its rollout failed or took too long), gives **Passed, with a warning**, `action_required`, and no merge by itself. A newer push that replaces the copy first only leaves a note: that push's run checks it.

Each check can say what it runs against with `dryRunOn`:

| `dryRunOn` | Runs en seco against |
|---|---|
| (none) | the published release when the branch changes only the checks; a copy of the branch when it changes the app |
| `published` | only the published release (so not on a branch that changes the app) |
| `preview` | only a copy of the branch, also when only the checks changed; needs `previews:` |
| `both` | the published release when only the checks changed, and a copy of the branch always; needs `previews:` |

```yaml
tasks:
  - name: smoke
    stage: post-deploy
    image: curlimages/curl:8.17.0
    command: sh smoke.sh
    dryRun: true
    dryRunOn: both               # the release that is live, and the branch's copy
tests:
  build: e2e
  dryRun: true
  dryRunOn: preview              # only against a copy of the branch
previews:
  data: empty
```

`dryRunOn` without `dryRun: true` is refused, and so is `preview` or `both` in an app without `previews:`. The run's page shows each target in a dashed section of its own: *En seco, against the published release #N*, *against the copy of pull request #N*, or *against a short copy of this branch*.

## Tasks of the copies only {#preview-tasks}

A task with **`stage: preview`** runs only in the app's [live copies](../future/previews.md#sample-data), to load their sample data: `previews.seed` names it. It never runs as a CI step nor in a release. It takes `service:` or `image:`, like a pre-deploy task.

## Recipes

**Expo / EAS build on every mobile change:**

1. Create an access token at expo.dev (Account settings → Access tokens).
2. Add the task above to `rendimiento.yaml` and merge it.
3. On the app's **Settings → Secrets**, set secret `expo` with key `token`.

`--no-wait` hands the build to Expo and finishes the step right away. Follow it on expo.dev. Leave `--no-wait` out to wait for the result, and raise `timeout` if needed.

**Smoke test after each deploy build:**

```yaml
tasks:
  - name: smoke
    image: curlimages/curl:8.10.1
    command: curl -fsS --retry 5 --retry-delay 3 https://shop.example.com/api/health
    after: [api]
    optional: true
```

This checks the *currently deployed* version: tasks run before the release of their own run. A check of the new version after it's live needs post-deploy tasks.

## Reference

The field table is in the [`rendimiento.yaml` reference](spec.md#tasks). The code is `spec.Task` (fields, defaults, validation), `pipeline.Plan` (steps and `after:` dependencies), `KubeExecutor.taskSecrets` and `maskSecrets` (`internal/pipeline/task.go`), and `skippedTasks` in `internal/platform/platform.go` (when tasks are skipped).
