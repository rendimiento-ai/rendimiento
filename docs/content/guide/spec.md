# `rendimiento.yaml` reference

`rendimiento.yaml`, at the root of an app's repository, is the only file rendimiento needs. The wizard writes a first version; after that it is ordinary code: edit it in a PR, and the change deploys on merge. It is parsed **strictly** (an unknown or misspelt field is an error), defaults are filled in, and every problem is reported at once with its path (`services[1].port …`). The Go type is `spec.Spec` in [`internal/spec/spec.go`](https://github.com/rendimiento-ai/rendimiento/blob/main/internal/spec/spec.go).

## A complete example

```yaml
# Everything is optional except services[].name.
postgres: { version: "17", size: 10Gi }       # settings for needs: [postgres]
redis: { maxMemory: 128mb }                   # settings for needs: [redis]

services:
  - name: web                                 # a DNS label: lowercase, digits, dashes
    path: web                                 # folder to build (default ".")
    port: 3000                                # the port the app listens on (default 8080)
    domain: shop.example.com                # public HTTPS address (DNS + certificate)
    aliases: [www.shop.example.com]         # more hosts, same certificate
    size: medium                              # small | medium | large
    replicas: 2                               # >1 = zero-downtime rollouts
    health: { path: /api/health }             # readiness + liveness
    env: { NODE_ENV: production }
    secrets: [shop-web]                       # whole secrets as env vars
    needs: [redis, { service: api }]          # REDIS_URL, API_URL injected
    test: { image: "node:20", command: "npm ci && npm test" }

  - name: api
    path: api
    port: 8000
    routes: [shop.example.com/api]          # a path on web's host
    needs: [postgres]                         # DATABASE_URL + PG* injected
    secretEnv: { STRIPE_KEY: shop-api/stripe } # one variable from a secret key
    resources: { memory: 512Mi, memoryLimit: 1Gi }
    build: { builder: railpack, start: "uvicorn main:app --host 0.0.0.0 --port 8000" }

  - name: models
    image: dustynv/ollama:r36.4.0             # a ready-made image: nothing is built
    port: 11434
    gpu: 1
    volume: { size: 20Gi, mount: /root/.ollama }
    lan: { ip: 192.168.1.50 }                 # also reachable on the home network
    catalog:
      title: Ollama
      env: OLLAMA_HOST

jobs:
  - name: nightly-report
    schedule: "0 6 * * *"
    timeZone: America/New_York
    service: api                              # run with the api's image
    command: [python, report.py]

tasks:
  - name: mobile                              # a command run as a CI step
    image: node:20-bookworm
    path: mobile                              # runs only when mobile/ changes
    command: npx --yes eas-cli build --platform all --non-interactive --no-wait
    secretEnv: { EXPO_TOKEN: expo/token }

fixes:
  - name: web-lockfile                        # regenerates web/package-lock.json
    recipe: npm                               # when it no longer matches package.json
    path: web
```

## Top level

| Field | Type | Default | Meaning |
|---|---|---|---|
| `services` | list | **required** | The app's services (at least one). |
| `jobs` | list | none | Scheduled jobs (CronJobs). |
| `builds` | list | none | Images built and tested but not deployed ([Builds](#builds)). |
| `tasks` | list | none | Commands run as CI steps ([Tasks](tasks.md)). |
| `fixes` | list | none | Commands that regenerate files, such as a lockfile, when they no longer match: a recipe or a command of the app's own ([Fixes](#fixes), [Declared fixes](fixes.md)). |
| `verify` | object | on, 5 min, rollback | How each release is verified after it goes live: `window` (seconds, 60–3600), `rollback` (`false` only reports), `disabled` ([Reliability](reliability.md#verifying-each-release)). |
| `sharedNamespace` | bool | `false` | The app's namespace is owned by something else (e.g. ArgoCD): it must exist, and rendimiento never creates, labels, owns or deletes it. |
| `postgres` | object | see [needs](#postgres-and-redis) | Settings for `needs: [postgres]`. |
| `redis` | object | see [needs](#postgres-and-redis) | Settings for `needs: [redis]`. |
| `observe` | bool | `false` | Send traces from every service, for latency on the [Universe](universe.md#latency-on-every-line) map. Java, Node and Python services get the OpenTelemetry agent without code changes. Does nothing until the platform has `TELEMETRY_ENDPOINT`. |
| `previews` | object | off | A live copy for each pull request, at `pr-<number>.<domain>` (`tienda.com` → `pr-7.tienda.com`; a subdomain keeps one level under its zone: `tienda.example.com` → `tienda-pr-7.example.com`, which a proxy's wildcard certificate covers) ([preview environments](../future/previews.md), being built): `data` (`empty`, or `seed` with `seed`, the name of a task with `stage: preview` that [loads sample data](../future/previews.md#sample-data); a copy of production's data is never offered), `keep` (days without a push before it is deleted, 1–30, default 7), `max` (copies at once, 1–5, default 3), `speed` (up to 5 paths, like `[/, /api/prices]`, whose time is [measured in each copy](../future/previews.md#speed); it only informs, and without it nothing is measured), `usability` (up to 5 pages, [opened in each copy](../future/previews.md#usability) with the browser of `tests` to say what is new and hard to use; it only informs, and needs `tests`). In a cluster a copy needs a service with a `domain`; on a computer it answers at `http://<app>-pr-<number>.localhost`. Each copy runs every service once, asking for a quarter of its CPU and memory, with no scheduled jobs, no LAN ports and no verification. A dependency update (Renovate's or Dependabot's pull request: a `renovate/` or `dependabot/` branch, or a `dependencies` label) gets no copy. |
| `environments` | list | none | Environments each version runs in before production, in order, production last: a name (`pruebas`) or a block with `name`, `domain`, `replicas` (0–10), `size` and `server` (a [server of your own](servidores.md) it runs on, over SSH). A push deploys to the first; a person promotes the same version to the next. Up to three before production ([environments and promotion](ambientes.md)). |
| `tests` | object | none | The app's own browser tests, run against each release once it is live and judged test by test: `build` (required, a build whose image holds them), `command`, `url`, `env`, `secretEnv`, `blockingAfter` (1–50, default 5), `timeout`, `size` and `resources` (as for a task; without a size, a browser's: 250m / 256Mi, no CPU limit, limit 2Gi), `dryRun` (also en seco on branches that change only the checks, or against a copy of a branch that changes the app, [dry runs on branches](tasks.md#dry-runs-on-branches)) and `dryRunOn` (`published`, `preview` or `both`, [against a copy](tasks.md#dry-runs-against-a-copy)) ([the app's own tests](reliability.md#the-apps-own-tests)). |
| `barrio` | string | grouped by what it calls | The barrio the app is drawn in on the [Universe](universe.md#barrios) map: a team or a domain (`Pagos`, `Clientes`). Letters, digits, spaces and dashes, up to 40. |

## Services

### Identity and source

| Field | Type | Default | Meaning |
|---|---|---|---|
| `name` | string | **required** | DNS label; unique in the app. Also the Deployment's and Service's name. |
| `path` | string | `.` | Folder of the repository to build, relative to the root. |
| `image` | string | none | Run this ready-made image instead of building (e.g. `postgres:15-alpine`). No build or test step. |
| `watch` | list of paths | none | Other folders whose changes should also rebuild this service (shared code). |
| `language` | string | detected | Shown in the UI; with `observe`, picks the agent (`java`, `node`, `python`). |
| `observe` | bool | the app's `observe` | Turns traces on or off for this service only. |

### Build and test

| Field | Type | Default | Meaning |
|---|---|---|---|
| `build.builder` | `dockerfile` \| `railpack` | automatic | Automatic: the Dockerfile if the folder has one, Railpack otherwise. |
| `build.dockerfile` | string | `Dockerfile` | Path of the Dockerfile, relative to `path`. |
| `build.args` | map | none | Build arguments (Dockerfile `ARG`s), or build environment for Railpack. `GIT_SHA` is always passed to Dockerfiles. |
| `build.start` | string | detected | Railpack only: the start command. |
| `build.from` | `push` \| `review` \| `ready` \| `main` | `push` | The rung the build runs from ([Rungs](peldanos.md)). |
| `test.image` | string | — | Image the test runs in. |
| `test.command` | string | — | Shell command, run in the service's folder; a non-zero exit fails the run and skips the build. |
| `test.size`, `test.resources` | as for the service | 250m / 256Mi, limit 2Gi | The test pod's requests and limits. |
| `test.timeout` | seconds | `STEP_TIMEOUT` | Only shorter than the platform's limit. |
| `test.env` | map | none | Environment variables for the tests. |
| `test.postgres` | bool | `false` | A throwaway PostgreSQL next to the tests, in `DATABASE_URL` ([Tests](builds.md#tests)). |
| `test.cache` | bool | `false` | Keep `/cache` between runs; Go, npm and pip use it ([Tests](builds.md#tests)). |
| `test.from` | `push` \| `review` \| `ready` \| `main` | `push` | The rung the test runs from ([Rungs](peldanos.md)). |
| `test.mode` | `always` \| `changes` \| `manual` | as today | `always`: on every run of its rung and above, even if it passed these files before. `changes`: only when the push changes the service's `path` or `watch:`. `manual`: never by itself, only when someone asks for it on a branch ([Rungs](peldanos.md#mode)). |

### Running

| Field | Type | Default | Meaning |
|---|---|---|---|
| `port` | int | `8080` | The port the app listens on. `PORT` is set to it. |
| `replicas` | int 0–10 | `1` | Pods. More than one gives zero-downtime rollouts. |
| `size` | `small` \| `medium` \| `large` | `small` | Resource preset (below). |
| `resources` | object | none | Override any of `cpu`, `memory` (requests), `cpuLimit`, `memoryLimit`; a limit may be `none`. A request over its limit (the size's or your own) is refused when the file is read, since Kubernetes would refuse the pod: raise the limit too, or set it to `none`. |
| `health.path` | string | none | HTTP GET check for readiness and liveness. Liveness starts once the check first passes (up to 5 minutes after start), so a slow start is not restarted. |
| `health.tcp` | bool | `false` | Check that the port accepts connections (databases, non-HTTP). |
| `health.timeout` | int 1–60 | 1 | Seconds per check. |
| `command`, `args` | lists | the image's | Override the entrypoint and arguments. |
| `gpu` | int 0–8 | `0` | GPUs to request (one replica only). The cluster's GPU profile adds the runtime class, drivers and shared memory. |

Without `health`, a TCP readiness check on the port is used, so traffic only moves to a pod once it listens.

| Size | CPU request | Memory request | CPU limit | Memory limit |
|---|---|---|---|---|
| `small` | 50m | 64Mi | 500m | 256Mi |
| `medium` | 100m | 256Mi | 1 | 512Mi |
| `large` | 250m | 512Mi | 2 | 1Gi |

### Configuration and secrets

| Field | Type | Meaning |
|---|---|---|
| `env` | map | Plain environment variables. |
| `secrets` | list of names | Load whole Secrets as environment variables (`envFrom`). Missing secrets do not block the pod. Values are set on the app's **Settings** page or come from a sealed secret. |
| `secretEnv` | map `VAR: secret/key` | One variable from one key of a Secret. |
| `secretFiles` | list of `{secret, mount}` | Mount a Secret as read-only files. |
| `configFiles` | list of `{configMap, mount}` | Mount an existing ConfigMap as read-only files. |

### Storage

| Field | Type | Default | Meaning |
|---|---|---|---|
| `volume.size` | quantity | — | A new Longhorn volume (`<service>-data`) of this size. |
| `volume.mount` | path | **required** | Where to mount it. |
| `volume.existingClaim` | name | none | Mount an existing PersistentVolumeClaim instead (keeps its data; used when migrating). |
| `volume.fsGroup` | int | 1001 for built images, none for ready-made ones | Group that may write the volume; `-1` disables it. |

A service with a volume uses the **Recreate** strategy (a volume attaches to one pod at a time), so its updates have a short gap. Volumes are **never deleted** by removing them from the file.

### Exposure

| Field | Type | Meaning |
|---|---|---|
| `domain` | hostname | Public HTTPS address: an Ingress, a certificate and a DNS record. |
| `aliases` | hostnames | More hosts on the same certificate (needs `domain`). |
| `routes` | `host/path` list | Send a path on a host owned by another service of this app to this service, e.g. `shop.example.com/api`. |
| `tlsSecret` | name | Certificate secret name (default `<name>-tls`); keep an existing one when migrating. |
| `ingress.name` | name | Keep an existing Ingress's name when migrating. |
| `ingress.annotations` | map | Extra `nginx.ingress.kubernetes.io/*` settings (rate limits, body size, CORS…). Snippets are refused. |
| `ingress.tlsSecrets` | map `host: secret` | Put some hosts on their own certificate. |
| `streaming` | bool | Unbuffered, long-lived responses (server-sent events, streamed AI answers, websockets). |
| <a id="lan"></a>`lan.ip` | private IPv4 | Also expose on the home network through MetalLB, at this address (from its pool; empty lets it choose). |
| `lan.port` | int | Port on that address (default 80). The app page and dashboard link to the address once MetalLB assigns it. |

### Needs

`needs` lists what the service depends on. See [Needs and the services catalog](needs.md).

| Form | Provides | Injected |
|---|---|---|
| `postgres` | the app's Postgres | `DATABASE_URL`, `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE` |
| `redis` | the app's Redis cache | `REDIS_URL` |
| `{service: namespace/name}` or `{service: name}` | another service's address | `<NAME>_URL` |
| any of the above with `env: VAR` (`{postgres: {env: DB_URL}}`) | the same | under `VAR` |

Variables you set yourself in `env` or `secretEnv` always win.

### Catalog

How the service is described on the Services page, for other apps:

| Field | Meaning |
|---|---|
| `catalog.title`, `catalog.description` | Shown instead of the name. |
| `catalog.category` | `database`, `messaging`, `ai`, `storage`, `monitoring`, `web`, `devtools` or `platform` (otherwise guessed). |
| `catalog.env` | The variable callers usually put the address in (e.g. `OLLAMA_HOST`). |
| `catalog.path` | Appended to the address in the suggested value (e.g. `/analyze`). |
| `catalog.docs` | Link to API documentation. |
| `catalog.endpoints` | Short lines such as `POST /analyze: classify a message`. |

## Postgres and Redis

| Field | Default | Meaning |
|---|---|---|
| `postgres.version` | `17` | Major version of `postgres:<v>-alpine`. |
| `postgres.size` | `5Gi` | Volume size. |
| `postgres.resources` | 100m / 256Mi, limit 512Mi | Overrides. |
| `redis.version` | `7` | Version of `redis:<v>-alpine`. |
| `redis.maxMemory` | `64mb` | Cache size; least recently used keys are evicted. |
| `redis.resources` | 50m / 64Mi, limit 256Mi | Overrides. |

## Jobs

| Field | Type | Default | Meaning |
|---|---|---|---|
| `name` | string ≤ 52 | **required** | Unique among jobs and services. |
| `schedule` | cron | **required** | Standard 5-field cron or `@daily` style. |
| `timeZone` | IANA name | cluster time (UTC) | e.g. `America/New_York`. |
| `service` / `path` / `image` | exactly one | — | Use a service's released image, build this folder, or run a ready-made image. |
| `watch`, `build` | as for services | | For `path` jobs; `build.from` too. |
| `command`, `args` | lists | | What to run. |
| `size`, `resources` | as for services | `small` | |
| `timeout` | seconds | none | Stop a run after this long. |
| `env`, `secretEnv`, `secrets` | as for services | | |

## Builds

Images built on every run like a service's, but not deployed; their digests are kept with each release ([Images that are not services](builds.md#images-that-are-not-services)).

| Field | Type | Default | Meaning |
|---|---|---|---|
| `name` | string ≤ 40 | **required** | Unique among services, jobs, builds and tasks. The steps are `<name>:test` and `<name>:build`; the image is `<registry>/<app>-<name>`. |
| `path`, `watch` | as for services | `.` | What is built, and what counts as a change. |
| `build` | as for services | `Dockerfile` | |
| `test` | as for services | none | Runs beside the build; the image is released only if it passes. |

## Tasks

Commands run as CI steps; see [Tasks](tasks.md) for when they run and how secrets work.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `name` | string ≤ 40 | **required** | Unique among services, jobs, builds and tasks. The step is `<name>:task`. |
| `stage` | `build` \| `pre-deploy` \| `post-deploy` \| `preview` | `build` | `build`: a CI step. `pre-deploy`: after the build, before the rollout; a failure stops the release ([pre-deploy](tasks.md#pre-deploy-tasks)). `post-deploy`: against the live release, as part of verification; a failure rolls it back ([post-deploy](tasks.md#post-deploy-tasks)). `preview`: only in the app's copies, to load their [sample data](../future/previews.md#sample-data); `previews.seed` names it. |
| `service` | service name | — | Pre- and post-deploy: run in this service's new image with its environment (instead of `image`). |
| `image` | image | **required** (build) | What the command runs in. Post-deploy tasks give `image` or `service`. |
| `command` | string | **required** | Run with `sh -c`. |
| `path` | string | `.` | Working directory, relative to the repo root; also what counts as a change. |
| `watch` | list of paths | none | More paths whose changes run the task. |
| `after` | list | none | Services and builds (their build) and tasks to wait for. |
| `when` | `deploy` \| `always` | `deploy` | `deploy`: pushes to the default branch only. `always`: every run, including branches and pull requests. (Not `on:`, which YAML reads as `true`.) |
| `from` | `push` \| `review` \| `ready` \| `main` | by `when` | Build tasks: the rung the task runs from ([Rungs](peldanos.md)). `when: deploy` is `from: main`, `when: always` is `from: push`; with `from:`, leave `when:` out. |
| `mode` | `always` \| `changes` \| `manual` | as today | Build tasks: as `test.mode`. |
| `optional` | bool | `false` | A failure doesn't fail the run. |
| `size`, `resources` | as for services | `medium` | |
| `timeout` | seconds | `STEP_TIMEOUT` | Only shorter than the platform's limit. |
| `env`, `secrets`, `secretEnv` | as for services | | Secrets are read from the app's namespace when the step starts. |
| `postgres`, `cache` | bool | `false` | Build tasks only, as for tests: a throwaway Postgres beside the task (`DATABASE_URL`) and a `/cache` kept between runs. For a task that drives the app with its database, such as a browser test. |
| `dryRun` | bool | `false` | Post-deploy tasks without `service:` only: also run en seco, against the published release, on a branch that changes only the checks; a failure only warns ([dry runs on branches](tasks.md#dry-runs-on-branches)). |
| `dryRunOn` | string | by the branch | With `dryRun: true`: what the task runs against en seco, `published`, `preview` (a copy of the branch; needs `previews:`) or `both`. Without it: the published release when the branch changes only the checks, a copy of the branch when it changes the app ([against a copy](tasks.md#dry-runs-against-a-copy)). |

## Fixes

Commands that regenerate files of the repository when they no longer match (a lockfile, `go.sum`): the coding agent runs them with `run_fix`, a person from a failed run's page, and Renovate's branches get them by themselves. See [Declared fixes](fixes.md) for how they run and what they may touch. They are **always read from the default branch**: a branch cannot add a command and have it run.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `name` | string ≤ 40 | **required** | Unique among services, jobs, builds, tasks and fixes. |
| `path` | string | `.` | The folder it runs in, relative to the repo root. A failed step's fix is the one whose folder holds the step's (the nearest). |
| `recipe` | `npm` \| `pnpm` \| `yarn` \| `go` \| `uv` \| `poetry` \| `pip-tools` | — | A known fix: it brings its command, image and the files it may write ([recipes](fixes.md#recipes)). |
| `image` | image | — | Instead of a recipe: what the command runs in. |
| `command` | string | — | Instead of a recipe: run with `sh -c` in `path`. |
| `writes` | list of patterns | — | Instead of a recipe, **required** with a command: the files it may write, relative to `path` (`*` stays in a folder, `**` spans folders). Anything else it changes is left out. |
| `timeout` | seconds | `300` | Up to 3600, and never longer than the platform's step timeout. |

Give either `recipe`, or `image`, `command` and `writes`.

## Policies {#policies}

What goes out by itself and what waits for people ([Policies](builds.md#policies)). Read from the default branch; the first policy whose `when` matches decides; with none, one person's yes. At most 20.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `name` | string ≤ 40 | **required** | Unique among the policies; the run and the release show it. |
| `when.author` | `person` \| `agent` \| `renovate` | any | Who made the change: a dependency update's branch, an encargo's branch (`encargo-<n>-…`), or anyone else. |
| `when.files` | list of patterns | any | With `release: auto`, matches when **every** changed file matches one (the change stays within them); with `people`, when **any** does. `**` spans folders, a pattern without `/` is a file name at any depth, one ending in `/` a whole folder. |
| `when.update` | `patch` \| `minor` \| `major` | any | For dependency updates: at most this jump (below 1.0.0, a minor jump counts as major). |
| `when.copy` | `verified` | — | The branch's short copy came up and passed its checks. |
| `when.maxFiles` | number | — | At most this many changed files. |
| `release` | `auto` | — | Merged by itself when its run passes. |
| `people` | 1–3 | — | How many different people's yes it waits for, its author's not counting. |

Give either `release: auto` or `people`. A policy without `when` matches everything, so it goes last.

## AI {#ai}

What AI may see of the app ([Apps whose data does not leave](ai.md#apps-whose-data-does-not-leave)). Read from the default branch.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `ai.soloLocal` | bool | `false` | The app's data does not leave: only agents with a local model read its code, runs and logs. The app's Settings can say so too; either is enough, and this one cannot be undone from Settings. |

```yaml
ai:
  soloLocal: true
```

## Security {#security}

Every app with an address gets, without asking, security headers on each response and a limit of requests per visitor's IP ([Security headers of the apps](../architecture/security.md#security-headers-of-the-apps)). `security` changes or removes each one; every change says why, and stays written in the repository like a hold.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `security.headers.<name>` | `{value, why}` or `{remove: true, why}` | — | The app's own value of a header the platform adds, or removed: the platform does not add it. Only `Strict-Transport-Security`, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy` and `Content-Security-Policy`. |
| `security.rateLimit` | `{rps, why}` or `{remove: true, why}` | 50 a second | Requests a second from one IP, with bursts of up to five times as many. A service's own `ingress.annotations` `nginx.ingress.kubernetes.io/limit-rps` still wins. |

```yaml
security:
  headers:
    X-Frame-Options: { value: DENY, why: "nobody shows it inside another page" }
    Content-Security-Policy: { remove: true, why: "it sends its own full CSP" }
  rateLimit: { rps: 200, why: "an API with many clients behind one IP" }
```

In the cluster the ingress replaces a header the app sends itself: to keep its own, an app writes it here (a value, or removed). On one computer, rendimiento's own proxy keeps what the app sends and adds only what is missing, unless a value is written here.
