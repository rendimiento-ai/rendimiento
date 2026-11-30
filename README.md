# rendimiento

**Let your coding agents ship to infrastructure you own, safely.**

Coding agents now write more apps than a platform team can check by hand. rendimiento is the deploy platform that agents and people share. Connect a GitHub, GitLab or Bitbucket repo, press **Deploy**, and get a live HTTPS URL, on your own Kubernetes cluster or on one computer.

- **Agents work on it, people decide what ships.** Each agent connects over **MCP** with a key that has a role (reader or collaborator) and, if you want, a set of apps. It can read apps, runs, logs and request traces, test any branch in CI, and pick up work people asked for. It cannot deploy: a push to the main branch, by a person, does. It cannot roll back either: it asks, with its reason, and an administrator approves or rejects.
- **Every action is on the record.** The **bitácora** keeps each change a person makes and each tool call an agent makes, in a hash chain, so a row changed or removed in the database shows; it has filters and an export. What each agent did and handed over stays in **la Ruta**, the platform's shared memory.
- **What breaks explains itself.** A failed run gets an AI diagnosis and a proposed fix. A release that doesn't answer says why ("nothing listens on port 3000; inside its container it listens on 4000"), and it is rolled back.
- **One binary instead of Jenkins + Argo CD + hand-made DNS and permissions.** CI on BuildKit, GitOps delivery, certificates, DNS, databases on demand (`needs: [postgres]`) and add-ons, in one Go program with its UI. Apache-2.0.

```sh
# On one computer (Linux, with containerd or Docker):
curl -fsSL https://rendimiento.ai/instalar | sh

# On a Kubernetes cluster:
helm install rendimiento oci://ghcr.io/rendimiento-ai/charts/rendimiento \
  -n rendimiento-system --create-namespace \
  --set baseURL=https://rendimiento.example.com --set registry.host=registry.example.com
```

The [quickstart](https://learn.rendimiento.ai/start/quickstart/) goes from that first command to an example app with an address in under ten minutes ([en español](https://aprende.rendimiento.ai/start/quickstart/)).

On **Windows** (preview), download [the app](https://github.com/rendimiento-ai/rendimiento/releases/latest/download/rendimiento-windows-amd64.exe): it sets up WSL2 for you and shows rendimiento in a window of its own. It is not signed yet, so SmartScreen asks before running it.

https://github.com/user-attachments/assets/cc33f1e6-b708-4b8e-8aca-6118f357d278

Read the book in [English](https://learn.rendimiento.ai) or [Spanish](https://aprende.rendimiento.ai), and see [Built for agents](docs/content/guide/agents.md) and `/llms.txt`.

## Why it exists

Coding agents write code around the clock, and teams are left with two bad options: give the agents real cloud credentials, with no record of what they did, or make every change wait for a person, which throws the speed away. The tools between the code and production (a CI server, a GitOps tool, DNS, certificates, permissions) were built for people: they have no agent role, no audit of what an agent did, and no memory from one agent session to the next. Hosted platforms are easy, but they cost more as you grow and keep your code and data on someone else's cloud.

rendimiento hosts your apps, and above all it governs how they get there: a safe, recorded path from "an agent wrote this" to "it is in production", where agents do the work and a person decides what ships.

|  | Hosted platform | Self-hosted platform | Assembled by hand | rendimiento |
|---|---|---|---|---|
| Runs on your own hardware | No | Yes | Yes | Yes, from one computer to a cluster |
| Agents are users, with roles (MCP) | No | No | No | Yes |
| Every agent action on a tamper-evident record | No | No | No | Yes (a hash chain) |
| Agents can't ship or roll back on their own | Partly | No | Up to you | Built in |
| Memory shared across agent sessions | No | No | No | Yes (la Ruta) |
| Explains its own failures and rolls back | Logs | Logs | Logs | AI diagnosis and releases that check themselves |
| Pieces to install and run | — | 1 | 4–6 | 1 |
| Product and docs in Spanish | No | No | No | Yes, English and Spanish |

## What it provides

- **Any repository live with one file.** It detects the stack, opens a pull request with `rendimiento.yaml`, builds on BuildKit (or Railpack when there is no Dockerfile) and deploys with TLS, DNS and health checks. `needs: [postgres]` gives the app a database and its `DATABASE_URL`.
- **Agents that work but don't ship.** Each agent connects over MCP with a key: reader or collaborator, and optionally only some apps. A collaborator reads apps, runs, logs and request traces and tests any branch in CI; it can't push to the main branch, deploy or roll back. To roll back it asks, with its reason, and an administrator approves.
- **A work queue for agents, with proof.** A person files an **encargo** (a task); an agent takes it, works on its own branch, posts progress and delivers with the run that passed. rendimiento can open the pull request; a person merges. Anyone can see who is on each task, on which branch, its last run and its last update.
- **Memory that outlives a session.** **La Ruta** keeps handovers, decisions with their reasons, to-dos and people's comments; confirmed lessons ("on this cluster, X fails when Y") are handed to every new agent when it starts.
- **Everything on the record.** The **bitácora** keeps every change a person makes and every tool call an agent makes in a hash chain, with filters and an export, so you can show who changed what and when, and that the log wasn't edited.
- **Releases that check themselves.** After each deploy it runs health checks and the app's own tests; a release that fails is rolled back and says why. A failed CI run gets an AI diagnosis and a proposed fix.
- **Whatever hardware you have.** It schedules across mixed nodes, ARM and amd64, including laptops that are on only sometimes: it reserves room for each step before creating it, guards disks, cleans caches, and can put the cluster to sleep and wake it. A computer turned off mid-run doesn't fail the run; its steps move elsewhere.

Next on the [roadmap](docs/content/future/roadmap.md): many clusters from one place, each with a small outbound-only agent (no inbound ports, no VPN); a policy file per app for what agents may touch and spend; and AI-written tests that the app keeps and runs after every release.

## How it fits together

rendimiento runs a small home k3s cluster and deploys every app on it, including its own book, and it tests and builds itself on every push.

```mermaid
flowchart LR
    gh[GitHub App] -- push webhook --> api[API + UI]
    api --> pg[(Postgres<br/>apps, runs, releases, queue)]
    pg --> worker[CI worker]
    worker -- build pods --> bk[BuildKit pool] --> reg[(registry)]
    worker -- release --> app[App object]
    app --> ctrl[App controller] --> k8s[(workloads, ingress,<br/>TLS, DNS)]
    git[gitops repo] --> addons[Addon controller] --> k8s
```

## What it does

- **Onboarding.** It detects Go, Node, Python, Java, static sites and Dockerfiles (including monorepos), then opens a pull request that adds `rendimiento.yaml`.
- **CI.** Clone → test → build, run as pods on a BuildKit pool spread across the workers, with a registry cache. Repos with no Dockerfile are built with **Railpack**.
- **Delivery.** Each release is a set of image digests. The App controller renders Deployments, Services, Ingresses, certificates, volumes, DNS records, GPU workloads and LAN IPs. It prunes, self-heals, and rolls back in one click.
- **`needs:`.** Declare `postgres`, `redis` or another service, and it is provided and wired in.
- **Add-ons.** Helm charts and kustomizations are declared in a gitops repo. You get previews and diffs, adoption of existing releases, safety gates and Helm hooks. It replaced ArgoCD.
- **Renovate** can be turned on per app. The **Services** catalog lists every service with its connection details. The **Environment** page checks what the cluster is missing and explains how to fix it.

## The book

Everything is explained in **[the rendimiento book](docs/content/index.md)**: concepts, the architecture with diagrams, how the platform is deployed, the `rendimiento.yaml` reference, Go for this codebase, recipes for common changes, design patterns, scaling and the roadmap. It deploys itself from this repo (`rendimiento.yaml`, `docs/Dockerfile`) on the home network.

Preview it locally:

```sh
python3 -m venv .venv && . .venv/bin/activate && pip install -r docs/requirements.txt
cd docs && mkdocs serve
```

## `rendimiento.yaml`

This is the only file an app needs:

```yaml
services:
  - name: web
    path: .
    port: 3000
    size: small              # small | medium | large
    replicas: 2
    domain: myapp.example.com
    health: { path: /api/health }
    test: { image: node:20-bookworm, command: npm ci && npm test }
    needs: [postgres]        # DATABASE_URL is injected
    secrets: [myapp-env]     # values are set in the UI, never in git
    volume: { size: 5Gi, mount: /data }
```

## Develop

```sh
make test-remote   # generate, vet, all Go tests (unit, envtest, Postgres), UI typecheck, on a worker
make image         # build + push the platform image on the BuildKit pool
make deploy && kubectl -n rendimiento-system rollout restart deploy
```

Start with [Developing it](docs/content/develop/index.md). Don't compile or run tests on the control-plane node.

## Layout

| Path | Role |
|---|---|
| `cmd/rendimiento` | settings and wiring: the composition root |
| `api/v1alpha1` | `App` and `Addon` custom resources |
| `internal/spec`, `detect`, `generate` | `rendimiento.yaml`, stack detection, proposals |
| `internal/platform`, `pipeline`, `store` | webhooks → runs → releases, the CI runner, Postgres |
| `internal/render`, `controller` | spec → Kubernetes objects, and the controllers |
| `internal/addon`, `renovate`, `catalog`, `environment`, `dns`, `events`, `github`, `api` | add-ons, Renovate, Services page, Environment page, DNS, live updates, GitHub App, HTTP API |
| `web/` | React UI (embedded in the binary) |
| `deploy/` | the platform's own manifests |
| `docs/` | the book |
| `hack/` | test-remote, code map, doc-comment checker |

A generated [code map](docs/content/reference/code-map.md) lists every package, type and function.

## License

[Apache License 2.0](LICENSE), like the observa libraries ([observa-node](https://github.com/rendimiento-ai/observa-node), [-python](https://github.com/rendimiento-ai/observa-python), [-java](https://github.com/rendimiento-ai/observa-java)) and OpenTelemetry they build on.
