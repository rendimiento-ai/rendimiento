# Mirrors for builds

A build downloads a lot: base images from Docker Hub, GitHub, Quay or Microsoft's registry, and packages from npm, Go's proxy, PyPI or Maven Central. With mirrors in your cluster each of those is downloaded once and kept: builds are faster, and they work without the internet once the mirrors have what they need. It is encargo 114 (decision 269), the part of [Nothing external](sin-nada-externo.md) that builds reach.

rendimiento uses the mirrors **always**, not only with `NADA_EXTERNO=1`. [What leaves here](deploy.md#what-leaves-here) has a row for each kind of package and each registry of images: local when it has a mirror, external (or refused) when builds still go to the public registry.

## Installing the mirrors {#installing}

Each mirror is an addon (**Addons**, category *mirrors*), installed in the namespace `espejos`, where build pods may connect ([below](#the-network)):

| Addon | Keeps | Then set on the platform |
|---|---|---|
| **Image mirror (zot)** | images of Docker Hub, ghcr.io, quay.io and mcr.microsoft.com, each fetched the first time it is asked for | `ESPEJO_IMAGENES`, and BuildKit's and k3s's files ([images](#images)) |
| **npm mirror (Verdaccio)** | npm packages, for npm, pnpm and yarn | `ESPEJO_NPM=http://espejo-npm-verdaccio.espejos.svc.cluster.local:4873/` |
| **Go module mirror (Athens)** | Go modules, and answers for `sum.golang.org` | `ESPEJO_GO=http://espejo-go-athens-proxy.espejos.svc.cluster.local` |
| **Maven mirror (Reposilite)** | Maven packages: it comes already pointing at Maven Central ([below](#maven)) | `ESPEJO_MAVEN=http://espejo-maven-reposilite.espejos.svc.cluster.local:8080/releases` |
| **PyPI mirror (devpi)** | Python packages, for pip and uv | `ESPEJO_PIP=http://espejo-pypi.espejos.svc.cluster.local:3141/root/pypi/+simple/` |

Each mirror's **Storage class** can stay empty (the cluster's default), but a mirror fills itself again from the internet: a class that keeps a single copy is enough, and saves space.

The settings go in the platform's ConfigMap (`rendimiento`), or in the Helm chart's `espejos:` values, and take effect when the platform starts again. Use the address the addon's Service shows if you named it otherwise.

## PyPI {#pypi}

The PyPI addon only mirrors: its administrator's password is made at random and kept nowhere, so nobody can put a package of their own in it. It keeps each package the first time a build asks for it, and looks for new versions again after 30 minutes. Without the internet it answers with what it has, after waiting five seconds for PyPI for each package: the book's packages took under 3 minutes to install that way, 24 seconds with the internet.

It does not read PyPI's list of every project, which took a Raspberry Pi more time and memory than it had: every package then came back as «not found». A mirror installed before this keeps its old definition: in the add-on's page, **Edit definition**, and copy the `args` of a new one from the catalog. Its packages stay.

## Maven {#maven}

The Maven addon needs no step in Reposilite's dashboard: its values give Reposilite its Maven settings from the first start (an init container writes them to its volume, and `REPOSILITE_OPTS=--shared-configuration=…` points Reposilite at them). The repository `releases`:

- proxies `https://repo.maven.apache.org/maven2/` and **stores** what it fetches;
- accepts every kind of file (a protoc `.exe`, a distribution's `.zip`), not only Reposilite's default list;
- answers from what it already keeps first (`storagePolicy: STRICT`), so a build without the internet still finds the metadata (`maven-metadata.xml`) it fetched before. The other side: a version published after a group's metadata was first fetched is not seen through a version range or `LATEST`; exact versions, which is what builds pin, are always fetched.

Because the settings come from a file, the dashboard shows them without letting you change them. To change them (another upstream, a private repository's credentials), edit the addon's values and apply it again.

## What each mirror sets aside {#medida}

A mirror rests most of the time, so each asks for a small part of a core and a little memory. Asking for more keeps work out of its node: Reposilite's own chart sets aside a whole core, and on a node of four cores a step that asks for two no longer fits. Asking for nothing is worse on a busy node: the mirror is served last, does not answer in time and is restarted in the middle of a download.

A mirror installed before this keeps its old definition. In the add-on's page, **Edit definition**, and add its part under `values`, beside what is there (its data stays; it restarts once):

```yaml
# espejo-maven
resources:
  requests: { cpu: 25m, memory: 256Mi }
  limits: { memory: 512Mi }
```

```yaml
# espejo-npm
resources:
  requests: { cpu: 25m, memory: 256Mi }
livenessProbe:
  timeoutSeconds: 10
  failureThreshold: 12
```

```yaml
# espejo-go
resources:
  requests: { cpu: 25m, memory: 128Mi }
livenessProbe:
  timeoutSeconds: 5
  failureThreshold: 6
readinessProbe:
  timeoutSeconds: 5
```

```yaml
# espejo-imagenes
resources:
  requests: { cpu: 25m, memory: 128Mi }
```

## What each step gets {#what-steps-get}

Every test, task and build gets the mirrors by itself; what a step sets in its own `env` (or `args`) wins.

| Mirror | Tests and tasks (environment) | Builds (build args) |
|---|---|---|
| npm | `NPM_CONFIG_REGISTRY`, `YARN_NPM_REGISTRY_SERVER`, `YARN_REGISTRY` | the same |
| Go | `GOPROXY` | the same |
| PyPI | `PIP_INDEX_URL`, `UV_DEFAULT_INDEX` (and `PIP_TRUSTED_HOST` over http) | the same |
| Maven | `MAVEN_ARGS=-gs …`: global settings whose one mirror stands for every repository (the project's own `settings.xml` still applies over them); needs Maven 3.9 or later | `RENDIMIENTO_MAVEN_MIRROR`, the address |

A **Dockerfile** only sees a build arg it declares. To use the mirrors in its `RUN` lines:

```dockerfile
ARG NPM_CONFIG_REGISTRY
ARG GOPROXY
ARG PIP_INDEX_URL
RUN npm ci          # reads NPM_CONFIG_REGISTRY from the environment
```

With Maven in a Dockerfile, write a `settings.xml` with a mirror to `$RENDIMIENTO_MAVEN_MIRROR` before `mvn`. A Railpack build gets them all, as its environment.

Declared alone, a mirror that is down fails the build. To go on from the public registry instead, and to build the same where there is no mirror (rendimiento's own `Dockerfile` does this):

```dockerfile
ARG NPM_CONFIG_REGISTRY
RUN npm ci || { [ -n "$NPM_CONFIG_REGISTRY" ] && \
      NPM_CONFIG_REGISTRY=https://registry.npmjs.org/ npm ci; }

ARG GOPROXY
RUN GOPROXY="${GOPROXY:+$GOPROXY|}https://proxy.golang.org,direct" go mod download

ARG RENDIMIENTO_MAVEN_MIRROR
RUN if [ -n "$RENDIMIENTO_MAVEN_MIRROR" ]; then \
      echo "<settings><mirrors><mirror><id>mirror</id><mirrorOf>*</mirrorOf><url>$RENDIMIENTO_MAVEN_MIRROR</url></mirror></mirrors></settings>"; \
    else echo "<settings/>"; fi > /tmp/maven-settings.xml
RUN mvn -B -s /tmp/maven-settings.xml dependency:go-offline || { \
      [ -n "$RENDIMIENTO_MAVEN_MIRROR" ] && echo "<settings/>" > /tmp/maven-settings.xml && \
      mvn -B -s /tmp/maven-settings.xml dependency:go-offline; }
```

The book's image (`docs/Dockerfile`) takes its Python packages the same way. Over http, declare `PIP_TRUSTED_HOST` too: without it pip ignores the mirror.

### Mergiraf {#mergiraf}

The platform's image and its tests also carry [Mergiraf](https://mergiraf.org), one program from codeberg.org that no package mirror keeps. `hack/mergiraf.sh` looks for it in the Maven mirror first, at `mergiraf/mergiraf/<version>/`, and goes to codeberg.org when it is not there; either way its sha256 must match. To build without the internet, leave the two files (arm64 and amd64, named as codeberg.org has them) there once, with a token of Reposilite's that can write in `releases`, and again when `hack/mergiraf.sh` changes version.

## Images {#images}

Images are pulled by BuildKit (a build's `FROM`) and by each node's k3s (the image a step runs in). Point both at the image mirror, and tell the platform for What leaves here:

```toml
# buildkitd.toml: each BuildKit daemon of the pool
[registry."docker.io"]
  mirrors = ["espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
[registry."ghcr.io"]
  mirrors = ["espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
[registry."espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
  http = true
```

```yaml
# /etc/rancher/k3s/registries.yaml, on every node (then restart k3s or k3s-agent)
mirrors:
  docker.io:
    endpoint: ["http://espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
  ghcr.io:
    endpoint: ["http://espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
```

k3s resolves the name on the node itself, where cluster names may not resolve: use the Service's cluster IP, or expose zot on a LAN address, if a node cannot. Both fall back to the registry itself when the mirror does not answer (unless a NetworkPolicy closes the internet). `ESPEJO_IMAGENES=docker.io=espejo-imagenes-zot.espejos.svc.cluster.local:5000,ghcr.io=…` tells the platform; with the chart, `espejos.imagenes` sets it and the bundled BuildKit's `buildkitd.toml` both.

zot looks for an image in Docker Hub first, then ghcr.io, quay.io and Microsoft's registry, and keeps the first it finds. A moving tag (`latest`, `node:22`) is checked again after a day.

## The network {#the-network}

Build pods may reach DNS, BuildKit, the public internet and, since encargo 114, the namespace `espejos` (the `isolate-builds` NetworkPolicy; the chart's `espejos.namespace`). Nothing else of the cluster or your network: a mirror elsewhere (a LAN address) needs its own egress rule. BuildKit's daemons reach the mirrors from their own namespace.

## Checking it {#checking-it}

**Environment → Every check** has **Package and image mirrors** when any is set up. rendimiento asks each package mirror for a small package and downloads its file, as a build would, because a mirror can answer, and even list a package, without serving it; an image mirror is asked whether it answers. When one fails, the page says which, why, and what to do, and it goes to **What needs you**. The platform asks while someone looks at the page, once a minute at most. A package the mirror already keeps comes from its disk, so the check does not say whether the mirror still reaches the internet.

With the mirrors full, close the builds' namespace to the internet (drop the `ipBlock` rule of `isolate-builds`, or use [`deploy/nada-externo`](sin-nada-externo.md#checking-it)) and run an app: it passes from home. **Test what gets out**, in **Infrastructure → Network and services**, shows the internet closed, and What leaves here shows each mirror local.

rendimiento's own Go steps (`hack/ci-test.sh`) look at their mirror first: when it does not answer they say so in one line and download from `proxy.golang.org`, and when it answers the public proxy stays behind it for any error, so one mirror that fails halfway does not fail a run. Set `GO_SOLO_ESPEJO=1` in a step's `env` to keep the mirror alone. They also download again a module that a cut download left half in their kept cache (a `.zip` without its `.ziphash`), instead of failing every run with «module X found, but does not contain package X».
