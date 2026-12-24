# Settings

rendimiento is configured only through **environment variables**, read once at startup in `cmd/rendimiento/main.go`. On a cluster, they come from the `rendimiento` ConfigMap and a few Secrets (`deploy/rendimiento.yaml` has example values; keep a real cluster's values in a private overlay, see [How the platform is deployed](../environment/deploy.md#your-own-settings)). To change a setting, edit the ConfigMap and run `kubectl -n rendimiento-system rollout restart deploy` (every service). [On one computer](#on-one-computer) they come from a file of its service instead.

## On one computer {#on-one-computer}

[Installed on one computer](../environment/deploy.md#on-one-computer) (`MODE=local`), rendimiento's service reads its settings from a file when it starts, one `NAME=value` per line (lines starting with `#` are notes):

| Where | The file | After a change |
|---|---|---|
| Linux, with the installer | `~/.config/rendimiento/env` (in `DATA_DIR`) | `systemctl --user restart rendimiento` |
| Windows, inside its WSL distribution | `/etc/rendimiento/env` (`wsl -d rendimiento`) | `wsl -d rendimiento -- systemctl restart rendimiento` |

The installer makes the Linux file the first time, with a header that says this, readable only by you, and never writes it again: the service's unit (`~/.config/systemd/user/rendimiento.service`) is written anew on every install and update, so change settings in the file, not there. A value in the file wins over the unit's own (`MODE`, `PATH`, and `ALLOWED_USERS` when the installer was told the first administrators ahead): systemd applies `EnvironmentFile=` over `Environment=`. Uninstalling lists it with the rest of your data and deletes it only if you say so. An install made before the file existed gets it the next time you run the installer. On Windows the app writes nothing there: the file is yours (the setup page makes the first administrator). The **Environment** page shows which file this computer reads and the command that restarts it.

Started by hand or in a container, rendimiento reads no file: its settings are the environment it was started with (the variables before the command, or `docker run -e NAME=value` and `--env-file`), and change by starting it again with others. Either way, `AI_LOCAL_URL` and `AI_LOCAL_MODEL` are only where the AI page's local model starts ([AI](#ai)): it changes there without a restart; the other [live settings](#organizations-in-the-cluster) are a cluster's, on its Environment page.

## Core

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `DATABASE_URL` | *(required)* | from Secret `rendimiento-db` | Postgres connection string |
| `BASE_URL` | `http://localhost:8080` | `https://rendimiento.example.com` | public URL; used for OAuth callbacks, webhooks and links in GitHub checks |
| `REDIRECT_HOSTS` | *(empty)* | `rendimiento.old.example.com` | old addresses of the platform (still routed to it): people visiting them are sent to `BASE_URL`, same path (308); GitHub's webhooks, MCP, `/api/public/` and `/healthz` keep answering there until each moves |
| `NADA_EXTERNO` | *(empty: off)* | `1` | [nothing external](../environment/sin-nada-externo.md): anything set to an address outside your cluster and network (the forja, AI, email, Cloudflare, the log archive, telemetry, señales, new versions) is not used, and the log and the Environment page say which and what to change |
| `SERVICE_WORKER` | `on` | `off` | `off` turns off what lets the page [open without a connection](../guide/sin-conexion.md): `/sw.js` becomes a worker that throws away what each browser kept and unregisters itself, at that browser's next visit; no new build is needed |
| `BOOK_URL`, `BOOK_URL_ES` | *(empty: no link)* | `https://learn.example.com/`, `https://aprende.example.com/` | the book in English and in Spanish, linked from the welcome page that people see before they sign in |
| `CONTACT_EMAIL` | *(empty: no address)* | `hola@example.com` | where people without access write: someone who [signs in without access](../guide/members.md#not-a-member) is shown this address to ask for it |
| `PRODUCT_SITE` | `false` | `true` | `true` only on rendimiento.ai, the product's own site: its welcome page tells what rendimiento does and what is new, and someone without access sees [What's coming](../guide/members.md#not-a-member), which invites teams to write to `CONTACT_EMAIL`; every other installation keeps its usual welcome page |
| `SELF_APP` | *(empty: no Update button)* | `rendimiento-ai` | the app rendimiento's own repository is onboarded as; its releases' `build:platform` images are the versions the Environment page can [update to](../environment/deploy.md#updating-from-the-environment-page) (`SELF_BUILD`, `SELF_DEPLOYMENT` and `SELF_CONTAINER` default to `platform`, `rendimiento` and `rendimiento`) |
| `GITHUB_ACCOUNTS` | *(empty: every installation)* | `example-user,example-paginas` | the only accounts (users or organizations) whose installations of the GitHub App rendimiento uses: others are left out of the wizard and their pushes are ignored. Set it before making the App public, which lets anyone install it |
| `PARALLEL_RUNS` | `3` | `2` | how many runs go at once; `MAX_PARALLEL_STEPS` still bounds the steps of all of them. The Infrastructure page's [Capacity](../environment/deploy.md#capacity) overrides it |
| `RUNS_PER_APP` | `2` | `1` | how many of them may be of one app: its deploys still go one at a time, in order, and so do the runs of each branch, but a branch need not wait for another branch or for a deploy |
| `PAGES_ORG` | *(empty: the Mercado is off)* | `example-paginas` | the GitHub organization where the [Mercado](../guide/mercado.md) creates each page's repository (the App needs Administration there) |
| `ALLOWED_USERS` | *(empty)* | `ana,luis@gitlab.com` | more first administrators (comma- or space-separated, by the names of [Members](../guide/members.md#adding-someone): `ana` on GitHub, `ana@gitlab.com`, `ana@bitbucket.org`), added only while there are no members yet; then people are managed on the Members page. Optional: whoever installs from the [setup page](../environment/deploy.md#installing) becomes one |
| `SETUP_TOKEN` | — | from Secret `rendimiento-setup` | protects `/api/setup/github` until the GitHub App exists |
| `NAMESPACE` | `rendimiento-system` | | where the platform and its Secrets live |
| `LISTEN` | `:8080` | | HTTP address (API, UI, webhooks) |
| `METRICS_ADDR` | `:9090` | | Prometheus metrics (controller-runtime) |
| `ROLE` | `all` | per Deployment: `api`, `control`, `worker`, `traces`, `agents` | what this process runs ([its services](../architecture/overview.md#three-services)): `api` the UI, API, webhooks and MCP; `control` the controllers and background loops; `worker` the CI queue; `traces` keeps requests for the waterfall; `agents` the agents inside the platform; `all` everything |
| `SERVICES` | *(empty)* | `rendimiento,rendimiento-control,rendimiento-worker,rendimiento-traces,rendimiento-agents` | the platform's Deployments: Entorno shows each one's health, and Update moves them all to a release |
| `LEADER_ELECTION` | `true` | `true` | the lease decides which control process runs the controllers and the background loops; during an update the old pod hands it over as it stops |

## GitHub

| Variable | Default | Meaning |
|---|---|---|
| `GITHUB_APP_NAME` | `rendimiento` | the App's name, used when creating it with the manifest flow (`rendimiento` here) |
| `GITHUB_SECRET` | `rendimiento-github` | the Secret the App's credentials are saved in after setup |
| `GITHUB_API_URL`, `GITHUB_URL` | `https://api.github.com`, `https://github.com` | where GitHub's API is, and where sign-in codes are exchanged. Only for tests: the quickstart's test points both at a stand-in for GitHub (`hack/github-de-prueba.py`). GitHub's own pages (creating the App, the sign-in page, clones) stay at github.com |
| `SECRETS_KEY_FILE` | | a file with a key (32 random bytes in base64: `head -c32 /dev/urandom \| base64`); when set, the GitHub App's credentials and organizations' AI keys are sealed with AES-256-GCM in Postgres instead of Kubernetes Secrets, for running without a cluster. Keep the file outside the database and back it up: without it they do not open |

## Builds

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `REGISTRY` | `registry.example.lan:5000` | | where images and build caches are pushed |
| `REGISTRY_INSECURE` | `true` | | registry over plain HTTP |
| `REGISTRY_CLEANUP` | `false` | `true` | clean the registry every night: old build images and caches go, what is in use stays ([Keeping the registry small](../architecture/builds.md#keeping-the-registry-small)) |
| `REGISTRY_CLEANUP_AT` | `03:30` | `04:00` | when, in `PUBLIC_STATS_TZ` |
| `REGISTRY_KEEP` | `10` | `20` | the newest build tags kept per repository |
| `REGISTRY_NAMESPACE`, `REGISTRY_SELECTOR` | `docker-registry`, `app=registry` | | the registry's pod |
| `REGISTRY_CONFIG` | `/etc/docker/registry/config.yml` | | the registry's config file inside its pod, for its garbage collector |
| `BUILD_NAMESPACE` | `rendimiento-builds` | | where build and test pods run |
| `BUILDKIT_POOL` | *(empty)* | `buildkitd-pool.devops-tools.svc.cluster.local` | headless Service of the daemon pool; images are spread across it by rendezvous hashing |
| `BUILDKIT_ADDR` | `tcp://buildkitd.devops-tools.svc.cluster.local:1234` | | the single daemon, used when there is no pool or the pool can't be resolved |
| `BUILDKIT_IMAGE` | `moby/buildkit:v0.18.2` | | image of the `buildctl` client in build pods |
| `MAX_PARALLEL_STEPS` | `2` | `4` | steps running at once, across all runs |
| `STEP_TIMEOUT` | `45m` | | longest one step may run (≥ 1m), counted from when its command starts |
| `STEP_START_WAIT` | `45m` | | longest a step may wait to start (≥ 1m): for a node with room, and for its images |
| `BUILD_EXCLUDE_NODES` | *(empty)* | `gpu-node` | nodes build pods must avoid; the Infrastructure page's [Capacity](../environment/deploy.md#capacity) can turn off more |
| `RAILPACK_IMAGE` | *(empty: Railpack off)* | `registry.example.lan:5000/rendimiento-railpack:0.40.0` | the Railpack CLI image, for services without a Dockerfile |
| `RAILPACK_FRONTEND` | *(empty)* | `ghcr.io/railwayapp/railpack-frontend:v0.40.0` | the BuildKit frontend matching that version |
| `TEST_POSTGRES_IMAGE` | `postgres:17-alpine` | | the throwaway database of tests with `postgres: true` |
| `TEST_CACHE_ON_NODES` | `true` | `false` | keep the caches of tests with `cache: true` on the disk of the node each runs on; `false` keeps them in volumes |
| `TEST_CACHE_STORAGE_CLASS` | *(empty: the cluster's default)* | `local-path` | for when no node's disk can keep it, or with `TEST_CACHE_ON_NODES=false`: storage class of the volumes of tests with `cache: true`; a node-local class is fastest but ties the test to that node, a network one (Longhorn, best with one replica) lets it run on any node |
| `TEST_CACHE_SIZE` | `10Gi` | | size of each of those volumes |

## Rendering apps

| Variable | Default | Meaning |
|---|---|---|
| `INGRESS_CLASS` | `nginx` | `ingressClassName` of app Ingresses |
| `ENCABEZADOS_INGRESS` | *(empty)* | `1`: the apps' ingresses carry their security headers; set it once ingress-nginx's `global-allowed-response-headers` lists them ([Security headers of the apps](../architecture/security.md#security-headers-of-the-apps)) |
| `CLUSTER_ISSUER` | `letsencrypt-prod` | cert-manager issuer for app certificates; set and empty: none, apps are published over plain HTTP |
| `CERT_MANAGER_NAMESPACE` | `cert-manager` | where cert-manager reads the issuer's secrets: a Cloudflare token changed under [Keys and settings](../environment/deploy.md#keys-and-settings) is also written there |
| `TESTED_SETTINGS` | *(empty)* | `ignore`: start with the ConfigMap's `REGISTRY`, `DNS_ZONE`, `DNS_TARGET`, `CLUSTER_ISSUER`, `STORAGE_CLASS`, `INGRESS_CLASS` and `BASE_URL`, whatever was changed under [Keys and settings](../environment/deploy.md#settings-tested-first) |
| `POLL_INTERVAL` | `1m` | how often rendimiento asks GitHub for new commits when `BASE_URL` is a `.localhost` address, which a webhook cannot reach (at least `15s`) |
| `STORAGE_CLASS` | `longhorn` | storage class of `volume:` claims and `needs:` databases |
| `VOLUME_LABELS` | *(empty)* | `KEY=value` pairs (comma-separated) added to every app volume claim, e.g. `recurring-job.longhorn.io/source=enabled,recurring-job-group.longhorn.io/backup-nightly=enabled` to back them up nightly |
| `GPU_RESOURCE` | *(empty)* | resource name requested by `gpu:` services (`nvidia.com/gpu`) |
| `GPU_RUNTIME_CLASS` | *(empty)* | runtime class for GPU pods (`nvidia`) |
| `GPU_HOST_PATHS` | *(empty)* | host folders mounted read-only into GPU pods (driver libraries) |
| `GPU_ENV` | *(empty)* | `KEY=value;KEY=value` added to GPU containers |
| `GPU_SHARED_MEMORY` | *(empty)* | size of `/dev/shm` for GPU pods |

## Organizations in the cluster {#organizations-in-the-cluster}

The wall between organizations' apps on a cluster; see [Security model](../architecture/security.md#organizations-in-the-cluster). Off by default; the network policy needs the release's RBAC (`make deploy` or `helm upgrade`). Helm: `ingress.namespace` and `orgBoundary`.

These six are **live settings**: an administrator of the platform's organization changes them on **Environment → Live settings → Isolation and quotas**, with no restart. The variable is the starting value; **a value saved on the page wins over it**, setting by setting, until **Back to the ConfigMap's value** forgets it (the page shows when the two differ). Saved values are kept in the database (`platform_settings`, beside the capacity), every process reads them again within 15 seconds, and each change is a row in the [bitácora](../architecture/security.md#the-bitacora) with its value before and after. A saved value that no longer checks out (a namespace deleted since, say) is set aside, the variables' values hold, and the page says why. A bad variable still stops the platform at boot, as before. On one computer (`MODE=local`) the network settings do not apply; the quota does, from its variables.

| Variable | Default | Meaning |
|---|---|---|
| `ORG_NETWORK_POLICY` | `false` | `true`: each app namespace rendimiento owns gets a NetworkPolicy that lets in only its own pods, its organization's namespaces, the platform's namespace, the ingress controller's and the lists below; `false` removes the ones it made. It holds only where the network plugin enforces NetworkPolicy |
| `INGRESS_NAMESPACE` | `ingress-nginx` for `INGRESS_CLASS=nginx`, `kube-system` for `traefik` | the ingress controller's namespace, always let in; with another class it must be set to turn the policy on |
| `ORG_NETWORK_POLICY_NAMESPACES` | *(empty)* | more namespaces always let in (comma-separated), e.g. `monitoring` for a metrics scraper |
| `ORG_NETWORK_POLICY_CIDRS` | *(empty)* | address ranges always let in, e.g. the nodes' network when the ingress controller runs on the host network |
| `ORG_QUOTA_CPU` | *(none)* | the most CPU (requests, as `4` or `2500m`) the apps of one organization other than the platform's may ask for together; a release that would pass it is refused |
| `ORG_QUOTA_MEMORY` | *(none)* | the same for memory, as `8Gi` |

## DNS

Taken from the optional Secret `rendimiento-dns`. Without a token, DNS automation is off (`dns.Noop`).

| Variable | Default | Meaning |
|---|---|---|
| `CLOUDFLARE_API_TOKEN` | — | token with *Zone:DNS:Edit* |
| `DNS_TARGET` | — | where app hostnames point; an IP turns on dynamic DNS |
| `DNS_ZONE` | — | the default zone offered in the wizard (`example.com`) |
| `DNS_PROXIED` | `false` | create records behind Cloudflare's proxy (`true` here) |
| `DDNS_INTERVAL` | `5m` | how often dynamic DNS checks the public IP (≥ 1m) |

## Uptime checks

| Variable | Default | Meaning |
|---|---|---|
| `UPTIME_INTERVAL` | `1m` | How often every service is checked ([Reliability](../guide/reliability.md)); `0` turns checks off. At least `10s`. |
| `VERIFY_WINDOW` | `5m` | How long each new release is watched before it counts as verified ([verifying releases](../guide/reliability.md#verifying-each-release)); `0` turns verification and automatic rollback off. At least `1m`. |

## Notifications

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `NOTIFY_EMAIL_TO` | *(empty: off)* | `you@example.com` | who gets [notification emails](../guide/notifications.md), comma-separated |
| `NOTIFY_LANG` | `en` | `es` | the language of the emails, and of the instructions and tool descriptions agents get over MCP (an agent's address can ask for another: `/mcp?lang=en`): `en`, or `es` for Mexican Spanish |
| `NOTIFY_OUTAGE_AFTER` | `5m` | `10m` | how long an outage must last before it is [emailed](../guide/notifications.md#noise-control); a shorter one sends nothing (`0`: at once) |
| `SENALES` | `on` | `off` | `off` never sends the [señales de vida](../guide/senales.md), whatever the operators' switch says |
| `SENALES_EQUIPO` | *(empty)* | `1` | marks an installation as the team's own: its señales are counted apart |
| `SENALES_RECIBIR` | *(empty)* | `1` | receives other installations' señales at `POST /api/senales` (rendimiento.ai only) |
| `SENALES_URL` | `https://rendimiento.ai/api/senales` | | where señales go |
| `NOTIFY_GROUP_WAIT` | `2m` | `5m` | how long notices of one kind wait for others before going out [as one email](../guide/notifications.md#noise-control) (`0`: no grouping) |
| `NOTIFY_EMAIL_FROM` | `rendimiento <alerts@example.com>` | | the sender; must be on a Resend-verified domain |
| `RESEND_API_KEY` | — | from Secret `rendimiento-notify` | the Resend API key |

## Signed provenance and admission

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `ADMISION_IMAGENES` | *(empty: off)* | `avisar` | what the cluster does with an image, in an app's namespace, the platform neither signed nor released: `avisar` lets it run and notes it, `rechazar` refuses it ([admission](../environment/procedencia.md)) |
| `ADMISION_IMAGENES_CONFIABLES` | *(none)* | `registry.example.lan:5000/tools/` | image prefixes that may run there as well, comma-separated |
| `ADMISION_LISTEN` | `:9443` | | where the API replicas answer the cluster's webhook |
| `ADMISION_SERVICE` | `rendimiento` | | the Service of the platform's namespace the webhook points at (its port 443) |

## Public stats

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `PUBLIC_STATS` | `false` | `true` | serve [`GET /api/public/stats`](../guide/reliability.md#public-stats) without login |
| `STATS_LISTEN` | *(empty: on the main listener)* | `:8081` | serve the public stats only on this internal port, not on the public listener |
| `PUBLIC_STATS_ORIGINS` | *(none)* | | browser origins allowed to fetch it (CORS); not needed when it's fetched server-side |
| `PUBLIC_STATS_TZ` | `UTC` | `America/New_York` | the time zone its days are counted in |
| `PUBLIC_ACTIVITY` | `false` | `true` | show *Right now in the town* on the welcome page: what is building and the latest releases, by app name ([`GET /api/public/activity`](api.md)) |

## Visits (Umami) {#visits-umami}

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `UMAMI_URL` | *(empty: off)* | `http://umami.umami.svc.cluster.local:3000` | Umami inside the cluster, read for the [Visits](../guide/visits.md) tab and the dashboard's visitors panel |
| `OSV_URL` | `https://api.osv.dev` (with `NADA_EXTERNO=1`, the mirror at home) | `off`, `espejo`, or a mirror inside | where the [security review](../guide/seguridad.md) and a dependency update's report look up security advisories; `espejo` is the [mirror of OSV at home](../environment/espejo-osv.md), which also answers with `NADA_EXTERNO=1` when it is empty or outside; `off` turns it off |
| `OSV_ESPEJO_DIAS` | `7` | days | how old a dump of the [mirror of OSV at home](../environment/espejo-osv.md#updating) can be before the platform warns |
| `IMPORTAR_DIR` | *(empty: off)* | `/srv/paquetes` | on the control service, the folder whose version packages import by themselves ([Updating without internet](../environment/importar.md#from-a-folder)) |
| `IMPORTAR_REPO` | `rendimiento` | `rendimiento` | the repository of the cluster's registry an imported version's images go to |
| `UMAMI_PUBLIC_URL` | *(empty: no links)* | `https://umami.example.com` | Umami's public address, for "Open in Umami" links |
| `UMAMI_WEBSITE_ID` | *(empty: not counted)* | `00000000-1111-2222-3333-444444444444` | the id Umami gives a website made for rendimiento's own address: with it and `UMAMI_PUBLIC_URL`, every page of rendimiento loads Umami's script (`<UMAMI_PUBLIC_URL>/script.js`), so its visits are counted like any app's. The dashboard's visitors panel shows them in a line of their own, only to administrators of the platform's organization (the view-only user must be able to read that website) |
| `UMAMI_USERNAME`, `UMAMI_PASSWORD` | — | from the `rendimiento-umami` Secret | a **view-only** Umami user in the team that owns the websites; changes, tested first, under [Keys and settings](../environment/deploy.md#keys-and-settings) |

Days and hours are counted in `PUBLIC_STATS_TZ`.

## Traces and the Universe {#traces-and-the-universe}

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `TELEMETRY_ENDPOINT` | *(empty: `observe` does nothing)* | `http://opentelemetry-collector.observa.svc.cluster.local:4318` | the OpenTelemetry collector (OTLP over HTTP) that services with `observe` send traces to; install it from the **OpenTelemetry Collector** add-on |
| `TELEMETRY_SAMPLE_RATIO` | `0.25` | `1` | share of traces kept (a trace started upstream keeps its caller's decision) |
| `TELEMETRY_AGENTS` | the OpenTelemetry images for `java`, `node`, `python` | `java=registry.example.lan/otel-java:2.32.0` | `language=image` pairs that replace an agent image |
| `TRACES_LISTEN` | `:4318` | | where the traces service receives spans (OTLP over HTTP, protobuf) from the collector |
| `TRACE_SAMPLE` | `0.1` | | share of normal requests the traces service keeps for the [waterfall](../guide/universe.md#following-one-request); failed and slow ones are always kept |
| `TRACE_SLOW` | `1s` | | a request this long or longer is always kept (`0`: off) |
| `TRACE_RETENTION_DAYS` | `7` | | days of kept requests; older days are dropped whole |
| `METRICS_URL` | *(empty: no latency on the map)* | `http://vmsingle.monitoring.svc.cluster.local:8428` | a Prometheus-compatible store (VictoriaMetrics) where the collector writes the service graph; the [Universe](../guide/universe.md) reads calls, errors and latency from it, and an app's runs [what each step used](../guide/builds.md#what-each-step-uses) |

## AI {#ai}

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `AI_LOCAL_URL` | *(empty: no local model)* | `http://ollama.ai.svc.cluster.local:11434` | the local model's Ollama: free, every organization's default, and where calls fall back ([AI](../guide/ai.md)) |
| `AI_LOCAL_MODEL` | `qwen3.5:4b` | | the local model (both change live: what an operator saves on the AI page wins) |
| `AI_PLATFORM_KEY` | *(empty: none)* | from Secret `rendimiento-ia` | the platform's Anthropic key, which organizations use only within the allowance operators give them |
| `AI_PLATFORM_MODEL` | `claude-haiku-5-5` | | the model of the platform's key |
| `AI_PLATFORM_CAP` | `5` | | dollars a month the platform's key may spend, across every organization; the starting value of the total on the AI page, which wins once saved there and goes up with the allowances |
| `CODER_SANDBOX` | `on` | `off` | `off`: the coding agent never runs commands, whatever organizations choose ([its sandbox](../guide/agents.md#the-sandbox)) |
| `TRAMPAS` | `on` | `off` | `off`: calls to models are not checked for honeytokens, none are seeded, and the decoy agent key is not caught ([honeytokens](../architecture/security.md#honeytokens)) |
| `CODER_SANDBOX_IMAGE` | `golang:1.27-bookworm` | `registry.example.lan:5000/toolbox:1` | the sandbox's image when the app has no test or build-task image for the folder |
| `CODER_SANDBOX_RUNTIME_CLASS` | *(empty: the cluster's default runtime)* | `gvisor` | the sandbox pods' `runtimeClassName`, for gVisor or Kata once your nodes have one |
| `CODER_SANDBOX_CPU`, `CODER_SANDBOX_MEMORY`, `CODER_SANDBOX_DISK` | `3`, `4Gi`, `8Gi` | | the command container's CPU and memory limits (its CPU request stays 250m), and the workspace's size |
| `CODER_SANDBOX_TIMEOUT` | `15m` | `25m` | the most one command runs (from 1m to 2h) |
| `CODER_SANDBOX_CACHE_SIZE` | `10Gi` | `off` | each app's sandbox cache (`sandbox-cache-<app>`, on `TEST_CACHE_STORAGE_CLASS`); `off`: none, the caches stay in the workspace ([its cache](../guide/agents.md#the-sandbox)) |

## Log archive

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `LOG_ARCHIVE_ENDPOINT` | *(empty: off)* | `garage.garage.svc.cluster.local:3900` | S3-compatible `host:port` that [step logs are archived](../architecture/data.md#the-log-archive) to |
| `LOG_ARCHIVE_BUCKET` | `rendimiento-logs` | | the bucket |
| `LOG_ARCHIVE_SECURE` | `false` | | use HTTPS |
| `LOG_ARCHIVE_ACCESS_KEY`, `LOG_ARCHIVE_SECRET_KEY` | — | from Secret `rendimiento-logs` | credentials of a user allowed to use the bucket; change, tested first, under [Keys and settings](../environment/deploy.md#keys-and-settings) |
| `LOG_RETENTION_DAYS` | `365` | | archived logs are deleted after this many days (a lifecycle rule on the bucket) |

## Secrets from OpenBao {#openbao}

Off unless `OPENBAO_ADDR` is set: then the apps' secrets come from OpenBao when they deploy ([how](../architecture/security.md#openbao)).

| Variable | Default | Example | Meaning |
|---|---|---|---|
| `OPENBAO_ADDR` | *(empty: off)* | `https://openbao.openbao.svc:8200` | OpenBao's address |
| `OPENBAO_MOUNT` | `secret` | | the KV version 2 engine's mount |
| `OPENBAO_PREFIX` | `rendimiento` | | the apps' folder in it: secret `X` of app `A` is at `<mount>/<prefix>/A/X` |
| `OPENBAO_AUTH` | `kubernetes` | `token` | how the platform signs in: with its service account (Kubernetes auth), or with a token from a file |
| `OPENBAO_ROLE` | `rendimiento` | | the Kubernetes auth role |
| `OPENBAO_AUTH_PATH` | `kubernetes` | | the Kubernetes auth method's mount |
| `OPENBAO_TOKEN_FILE` | — | `/etc/openbao/token` | the token's file, for `OPENBAO_AUTH=token` (mounted from a Secret; read on each call) |
| `OPENBAO_CA_FILE` | — | `/etc/openbao/ca.crt` | the CA that signs OpenBao's certificate, when it is not a public one |

## Add-ons

| Variable | Default | Meaning |
|---|---|---|
| `ADDONS_REPO` | — | the git repository add-ons are declared in (`addons/*.yaml`), as `owner/name`; empty: add-ons are not synced from git, and the catalog cannot install |
| `ADDONS_IDENTITY` | `system:serviceaccount:<NAMESPACE>:rendimiento-addons` | the identity add-on objects are applied as (impersonation) |

## Secrets the platform reads

| Secret (in `rendimiento-system`) | Keys | Written by |
|---|---|---|
| `rendimiento-db` | `password` | you, once |
| `rendimiento-setup` | `token` | you, once |
| `rendimiento-github` | App ID, private key, webhook secret, OAuth client | the setup flow |
| `rendimiento-dns` | `CLOUDFLARE_API_TOKEN`, `DNS_TARGET` | you |
| `rendimiento-notify` | `RESEND_API_KEY` | you |
| `rendimiento-logs` | `LOG_ARCHIVE_ACCESS_KEY`, `LOG_ARCHIVE_SECRET_KEY` | you (a storage key limited to the bucket) |

`INTERNAL_GIT_ORIGINS` is an optional JSON object mapping app IDs to read-only Git clone URLs reachable from the executor, for example `{"42":"https://git.example.lan/demo.git"}`. The runner uses these addresses only for internal publication runs, at the pinned commit and without forge credentials. The setting does not enable publication approval.

`INTERNAL_GIT_REPOSITORIES` maps pilot app IDs to absolute bare repository paths accessible to the API service, for example `{"42":"/var/lib/rendimiento/git/demo.git"}`. Set both internal Git maps for the same app and point the read-only clone URL at the same repository. In manual merge mode, an app administrator can confirm publication from the passing candidate's source run. Restrict repository writes to the publishing service.
