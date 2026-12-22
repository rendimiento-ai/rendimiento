# The Universe: every app from above

The **Universe** page shows your whole world of apps on one map: every app, the services it runs, the databases and caches it uses, what calls what, and what the internet reaches. Where the Services page lists each service, the Universe shows how they fit together.

No setup is needed: the map is made from what rendimiento already knows.

Changing the period clears the previous map. If the query fails, choose **Try again** to reload that period or select another one.

## What is on the map

The map is a valley with its pueblos, seen from a hill:

- **Pueblos** are the apps. More houses for more services, a **well** when one runs a database, a **clay jar** when it runs a cache. Under its name is its p95: 95% of its calls took that or less. With **Deployed another way** on, apps from ArgoCD, Helm or `kubectl`, add-ons and calls outside the cluster show up too. **Cluster internals** (ingress, cert-manager, monitoring…) are hidden unless an app calls them or you turn them on.
- **Barrios** are groups of apps (see [Barrios](#barrios) below): their pueblos stand next to each other, and their houses share the color of the awnings and of the band (*guardapolvo*) at their foot.
- **The edge of the ground** under a pueblo or a house is its health: green when its latest [uptime checks](reliability.md) passed and its calls are fine, **red** when a check failed or 5% or more of its calls fail, **amber** when it is slow, brown when nothing was checked or measured. What is slow or failing also carries a ⚠ by its name.
- **Roads** are connections: from the **Internet**'s arch to the services with a public address, and between apps. A small arrow on each road points from the caller to the callee. With many pueblos only the busiest roads are drawn; pick a pueblo to see all of its own.

Inside a pueblo, each **house** is a service, with its language under its name; a tall house is a job or worker that only calls others. Calls from other apps and from the internet come in through the **zaguán**, and calls to other apps leave by **signposts** named after them.

The rest is there for life and means nothing: the hills, the river, the trees, the cornfield, the fountain and, inside a pueblo, the **presidencia municipal** with a clock that tells the real time. With movement off everything holds still, and the map is still drawn.

## Where the roads come from

| Road | Source | Example |
|---|---|---|
| declared | a `needs:` entry in the caller's `rendimiento.yaml` | `needs: [postgres]`, `needs: [{service: api}]` |
| found in the environment | an environment variable of the caller that points at the service (the same detection as the [services catalog](needs.md)) | `API_URL=http://api.wellness.svc.cluster.local` |
| public address | an Ingress routed to the service, from the Internet's arch | `https://wellness.example.com` |
| seen in traces | a call measured by the [collector](#latency-on-every-line) that nobody declared | a call to `api.openweathermap.org` |

A road nobody has measured is a **dashed footpath**; a measured one is of packed earth, with travelers on it (see below). The panel says how each road is known. Values read from secrets are not seen, so a connection whose address lives only in a secret shows up only when it is declared with `needs:` or measured. Declaring needs makes the map complete.

## Barrios

Every app lands in one barrio:

1. **Its own**, when its `rendimiento.yaml` says so: `barrio: Pagos` (letters, digits, spaces and dashes, up to 40; accents are fine). Use it for a team or a domain.
2. Otherwise, **the barrio of the apps it talks to most**: apps that call each other end up together, named after the biggest of them (*stockpulse's barrio*). Measured traffic counts more than a declared connection, so the busiest neighbours win.
3. Apps that call no other app go to **the centre**.
4. What rendimiento does not deploy (add-ons, what was deployed another way, calls outside the cluster) is in **the outskirts**.

## Using it

- **From the hill, or inside.** The map opens on every pueblo, with the one that needs attention most already picked; the panel beside it says its version, its p95 and its roads. Tap a pueblo to pick it; tap it again, or use **Go into the pueblo**, to go inside, and there tap a house, the well or a road. **Esc** goes up a level, and the path above the map (*All the pueblos › wellness*) goes back. The place is kept in the address (`?barrio=centre&pueblo=wellness`, and `&casa=api` for one of its services, by name), so a view can be bookmarked or shared.
- **Tap a road** to see what goes along it: calls per minute, failures, p50 and p95 with a chart over the period, how it is known, and buttons to go to either end. A road between two pueblos lists the calls it is made of. The panel lists the same roads, and each one opens there. Roads take a tap a finger's width away.
- **Zoom** with a pinch or with **+** and **−**, or with the mouse wheel; the percentage between them goes back to the whole level. Once closer, **drag** to move around.
- **2D, 3D or List.** The switch at the top draws the same valley flat (**2D**, the default), in **3D**, or as a plain **List** to read and pick from. In 3D, drag with the right mouse button or two fingers to **turn and tilt** it, or turn it a corner at a time with **⟲** and **⟳**; everything else works the same (levels, taps, the panel, the address). The choice is kept on this device. 3D needs WebGL; on a browser without it, the map stays in 2D and says so.
- **Go to an app** jumps straight to an app by name.
- **When did the delay begin?** Under the map, twelve bars tell the p95 of what is picked over the period, against a line at half a second; the sentence above them says since when it has been over it. Pick a bar to read its moment.
- **The whole region**, at the foot, reads like a market board: every barrio and the roads between them with their calls per minute, a small trend over the period and the change (▲▼) from its start to its end; **Needs attention** lists what is failing or slow (with more than one, it opens by itself).
- **The panel** has more in its folds: the services of the pueblo, its calls in numbers and how to read the map. **Open app** goes to the app's page, **Live** to its public address, and **Open in Services** to the service's entry in the catalog.
- **A service's moments.** Tap an observed service and the panel also lists what it does, from its traces: **its own moments** (what the [observa libraries](observa.md) mark with `tramo`, and the agent's own work), the **routes it serves** (`GET /api/moments`) and the **calls and queries it makes** (`SELECT wellness`), each with calls per minute, failures, p95 and a trend. Tap one to see its latency over the period.
- **A service's recent requests.** Below its moments, the panel lists the requests through that service the [traces service](#following-one-request) kept, newest first: whether it **failed**, **was slow** or is **in the sample**, its duration and when. **Only the failed ones** narrows the list. Tap one to follow it step by step.
- **Refresh** rebuilds the catalog from the cluster right away. Otherwise the page reloads every minute and gets the catalog there is at once: when it is older than 30 seconds, a new one is read behind it for the next look (one at a time). A cluster slow to answer, during an update for example, does not hold the map up: what runs there and parts of the wall show as grey placeholders until it answers, and the page asks again every few seconds.

## The wall {#the-wall}

On a cluster, the map also shows the [boundary between organizations](../architecture/security.md#organizations-in-the-cluster) as a wall around your organization's pueblos:

- **An adobe wall** with a line of teja on top when the boundary is on; **mojoneras**, boundary stones, when it is off: the land is yours, but anyone walks in.
- **Zaguanes** along its far side are what it lets in: the ingress controller (public traffic), rendimiento (its release and uptime checks), and each namespace or address range listed in the settings.
- **A red tranca** along its near side is a namespace that calls one of your apps from outside (its workloads point at the app's service in their environment): *stopped* with the boundary on, *would be stopped* with it off. rendimiento sees no traffic, so something that calls an app without saying so in its environment is not drawn.
- **A low line of stone** around each pueblo the boundary covers; **a dashed red one** around an app it leaves out: a `sharedNamespace` app, or one with a pod on a node whose network does not enforce policies. Mark such a node once, `kubectl label node <node> rendimiento.ai/network-policy=no`, and its apps show outside.
- **Yellow postigos** in that line are services with `lan:`, open to the local network.
- **A xoloitzcuintle** lies by the wall: asleep when nothing is stopped, up and barking when there is a tranca. With movement off, it holds still.

Tap the wall, a zaguán or a tranca for the same in words. An administrator of the platform's organization can **Let it in** from a tranca, which adds the namespace to the boundary's list ([Configuration](../reference/config.md#organizations-in-the-cluster)). Each app's **Services** tab says the same for that app, and **Environment → Live settings → Isolation and quotas** counts the apps inside and lists those outside.

## Latency on every road {#latency-on-every-line}

With tracing on, each road also carries what was measured over the **Period** chosen at the top (15 minutes, an hour, 24 hours): **calls per minute**, the share that **failed**, and how long they took (**p50**, half were faster; **p95**, the slowest 5%), each with its trend across the period. Roads get **wider** with more calls, turn **red** when 5% or more fail and **amber** when the slowest 5% take half a second or more. Travelers on foot and on horseback go along measured roads from the caller to the callee: more of them for more calls, and slower the longer those calls take. The number under the map counts them. Turn movement off in the top bar and they stand still.

Calls **seen only in traces** (nobody declared them) get roads of their own: a call to a service no `needs:` mentions, a database, or an API **outside the cluster**, grouped under *Outside the cluster* in the outskirts.

### Turning it on

1. Install the **OpenTelemetry Collector** add-on (Add-ons). It receives traces and writes the numbers, the service graph, to the metrics store; with an `otlphttp` exporter to `rendimiento-traces`, it also sends every span to the [traces service](#following-one-request). Set its remote-write URL to your VictoriaMetrics or Prometheus. Health checks (Kubernetes' probes, `kube-probe/…`, and rendimiento's uptime checks, `rendimiento-uptime/…`) are dropped first, so they do not draw a line from Internet to every service.
2. On the platform, set `TELEMETRY_ENDPOINT` to the collector and `METRICS_URL` to the metrics store ([Settings](../reference/config.md#traces-and-the-universe)).
3. In an app's `rendimiento.yaml`, add `observe: true` (or `observe: true` on one service). The next deploy adds tracing.

What each service gets:

| `language` | What rendimiento adds |
|---|---|
| `java` | the OpenTelemetry Java agent, loaded with `JDK_JAVA_OPTIONS` (Java 9 and later), so the image's own `JAVA_TOOL_OPTIONS` stays |
| `node` | the OpenTelemetry Node agent, loaded with `NODE_OPTIONS` (after the image's or the app's own options) |
| `python` | the OpenTelemetry Python agent, through `PYTHONPATH` (after the image's or the app's own paths), with its packages after the app's |
| `go`, others, ready-made images | only the `OTEL_*` variables, for an OpenTelemetry SDK in the code |

Every observed service is named `app/service` (`OTEL_SERVICE_NAME`), which is how a measured road finds its houses. The agent is copied into the pod by a small init container; it adds memory (the Java agent the most, around 100 MB) and some start-up time, so turn it on where you want to see. A quarter of the traces are kept (`TELEMETRY_SAMPLE_RATIO`), which is plenty for averages.

!!! note "The image's own variables"
    A variable set in the pod replaces the image's `ENV` of the same name; it does not join it. Java's agent goes in `JDK_JAVA_OPTIONS`, so an image's `JAVA_TOOL_OPTIONS` (memory, GC) stays; an image on Java 8 does not read that variable and is not traced. `NODE_OPTIONS` and `PYTHONPATH` have no such twin, so on each deploy rendimiento reads the image's `ENV` from the registry: when it sets one of them (`NODE_OPTIONS=--max-old-space-size=256`, say), the pod gets that value with the agent after it. One set in the service's `env` in `rendimiento.yaml` wins over the image's, as it would without the agent. An image the registry does not show (a private one elsewhere) gets the agent alone, and the platform's log says why.

!!! note "Python: the app's packages win"
    The Python agent brings its own `opentelemetry`, `protobuf`, `wrapt` and more. rendimiento loads it with a `sitecustomize` of its own that puts the agent's folder **last** on `sys.path`: what the app installed wins, and the agent only adds what the app lacks. An app that upgrades `opentelemetry-api` (fastapi pulls it in) no longer fails to start because the agent's is older. If the agent cannot load at all, the app starts without traces and its log says `rendimiento: the OpenTelemetry agent did not load`, with the app's and the agent's `opentelemetry-api` versions. The agent's SDK must still match the app's API: when the app's is newer, the agent's image is behind (`DefaultAgents`, which Renovate keeps up to date in rendimiento's repository).

!!! note "Python on Alpine"
    The Python agent is built for glibc. On an Alpine (musl) image it may not load: the app still starts, without traces. Use a Debian-based image to trace it.

A Go service is still measured from the other side: calls *to* it from an observed service are timed by the caller.

## Following one request {#following-one-request}

A road says how a service does on average; a **request's waterfall** says where one request spent its time. Open it from a service's **Recent requests**: every step (span) of the request in call order, each under the one that made it, with a bar for when it ran within the request and its duration. Colors follow the service, so the hops between services show; a step that failed is red. Tap a step to see what it did (served a request, made a call, its own moment), when it started, its status message, its attributes (the route, the query, the status code) and its events (an exception with its stack, a flag the [observa libraries](observa.md) recorded). **Walk the steps** goes through them one by one, and a note says when some ran at the same time, so their durations should not be added up.

Requests are kept by the **traces service** (`rendimiento-traces`, [`ROLE=traces`](../architecture/overview.md#three-services)). The collector sends it every span; it waits 20 seconds for a request's spans to arrive and then keeps:

- every request where a step **failed**;
- every request that took **`TRACE_SLOW`** or more (1 second);
- **`TRACE_SAMPLE`** of the rest (one in ten), chosen by the request's ID, so a request is kept or dropped whole. Health checks (`/health`, `/healthz`, `/api/health`, `/livez`, `/readyz`, `/ping`) are left out of the sample; they are kept only when they fail or are slow.

They go to Postgres, one partition per day, and a day is dropped whole after **`TRACE_RETENTION_DAYS`** (7). Only what the services sample reaches the collector (`TELEMETRY_SAMPLE_RATIO`, a quarter), so the traces service sees a quarter of the requests and keeps the interesting ones among them. Set the ratio to `1` to see every failure.

To add the moments only the code knows (a payment, a report) and feature flags to the traces, use the [libraries](observa.md) for Node, Python and Java.
