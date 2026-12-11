# Reliability: uptime checks and charts

A green deploy says a release *started*. The **Reliability** tab of every app says whether its services actually *work*, how fast they answer, when they were down, and whether a release changed any of that.

![The Reliability tab: uptime tiles, a status strip, and a response-time chart with release markers](../assets/reliability.png)

## What gets checked

Once a minute, the platform checks every service of every app. Services scaled to zero are skipped, and so are apps that have **no release yet**: an app waiting for its first build is not down, so it is not reported as an outage.

| Check | How | What it catches |
|---|---|---|
| **Inside the cluster** | `GET` the service's `health.path` through its Service (`http://<service>.<app>.svc.cluster.local/<path>`); without a health check, opens a TCP connection to its port | the app itself: crashes, hangs, a broken release |
| **Public URL** | `GET https://<domain><health path>` through the public internet and Cloudflare, like a visitor | everything in front of it too: DNS, Cloudflare, the router, ingress, the certificate |

When the inside check passes and the public one fails, the problem is in front of the app. When both fail, it's the app.

- An HTTP check **passes** on any 2xx or 3xx status. Redirects are not followed: a redirect to a login page means the service answered. A public check of a service **without a health path** requests `/`, so it passes on any status below 500: an API with nothing at `/` still answers 404, which proves DNS, Cloudflare, ingress and the app are all up.
- Each check has **10 seconds**.
- Checks send `Cache-Control: no-cache`, so Cloudflare passes them to the origin.
- Requests carry the user agent `rendimiento-uptime/1`. They fetch the health endpoint or page without running JavaScript, so analytics like Umami don't count them as visits.

No setup is needed. A `health:` check in `rendimiento.yaml` makes the inside check more meaningful (a page that renders, not just an open port), so add one where you can.

## Reading the tab

Pick **Last 24 hours**, **7 days** or **30 days**. Every check gets a card:

- **Tiles:**
  - **Uptime:** the share of checks that succeeded.
  - **Typical response (p50):** half the checks were faster.
  - **Slowest 5% (p95):** 95% of checks were faster. This is what your slowest visitors see.
  - **Outages:** how many there were in the range.
  - The badge in the corner is the **latest check**: up or down, and how long ago.
- **Status strip:** one cell per 15 minutes (24h), hour (7d) or 6 hours (30d). The cells are **Up**, **Partly down** (some checks failed), **Down** (most failed) or **No checks**. Hover a cell for its numbers.
- **Response time chart:** p95 and p50 over time. **Release markers** (`#7`, `#8`) show when each release went out, so a slowdown that starts at a release is obvious. A gap in the lines means no check succeeded then. Hover for exact values and any release in that slot.

  ![Hovering the chart shows both percentiles, uptime and releases for that time](../assets/reliability-hover.png)

- **Data table:** every number in the chart, without hovering.
- **Outages:** each outage with its service, check, start, duration and first error.

The dashboard shows each app's **24-hour uptime** on its card:

| Badge | Uptime |
|---|---|
| green | 99.9% or more |
| amber | 98% or more |
| red | below 98% |

## Outages

An outage starts after **two failed checks in a row**, dated from the first one. One failure alone is usually a blip, such as a pod restarting or a slow response. The outage ends at the next successful check. Outages survive platform restarts: a restarted platform picks up the open ones and closes them when the service recovers.

**A new domain gets an hour.** When a public address has **never answered** and its DNS lookup fails, its record is most likely still spreading. For its first hour the check shows **DNS pending** instead of down, with no outage and no email. After that hour it fails like any other check. An address that has answered even once, as far back as the 400 days of summaries go, gets no grace, so a domain that was working and loses its DNS is down at once.

## Verifying each release

Every release on the default branch is **watched after it goes live**, and a release that breaks a service is **rolled back automatically**.

```mermaid
flowchart LR
    rel[release #8 goes live] --> roll{rollout healthy<br/>within 10 min?}
    roll -- no: crash loop, failed rollout --> fail
    roll -- yes --> watch[check every service<br/>every 20 s for 5 min]
    watch --> judge{a check that worked<br/>before now fails?}
    judge -- no --> pass[Verified]
    judge -- yes --> fail[Failed]
    fail --> back[roll back to the last<br/>good release, as #9]
```

1. **The rollout:** the release must become healthy within 10 minutes, meaning every pod on the new version and ready. A rollout that fails or crash-loops fails verification right away.
2. **The window:** for 5 minutes, every check of the release (inside the cluster and public) runs every 20 seconds.
3. **The verdict.** A check fails the release when **at least 3 of its checks, and at least a fifth, failed**, and it was healthy (90%+ up) in the hour before the release, or is new. Two exceptions:
   - A check that was **already failing before** is reported but not blamed on the release.
   - A release that's **much slower** (p95 three times higher, and a second more, in at least two checks) is reported, not rolled back, because cold caches make that noisy; in a 5-minute window the p95 is the slowest check, so one slow answer alone is a blip.
4. **The rollback:** a failed release is rolled back to the **newest earlier release that didn't fail verification**, as a new release (`rollback to #7`). Rollbacks, manual or automatic, aren't verified again, so there's no rollback loop.

The result shows on each release in the **Releases** tab, with the reason:

| Badge | Meaning |
|---|---|
| Verifying… | being watched now |
| Verified | healthy for the whole window |
| Failed · rolled back | broke a service, and the last good release is back |
| Failed verification | broke a service, kept because `verify.rollback: false` or there was nothing to return to |
| Not verified: replaced | a newer release (or a manual rollback) came before the window ended |

While a release is verified, and for a day after one fails, a banner on the app's page says so. On the response-time chart, a rolled-back release's marker reads `#8 ✕`.

**Per app**, in `rendimiento.yaml`:

```yaml
verify:
  window: 600        # watch for 10 minutes (60–3600 s; default: the platform's 5 min)
  rollback: false    # only report a failed verification
  # disabled: true   # don't verify this app's releases
```

The platform-wide window is `VERIFY_WINDOW` (default `5m`, `0` turns verification off). Verification runs on the leader. If the platform restarts mid-window, the release is watched again from the start, unless a newer one replaced it.

### The app's own tests {#the-apps-own-tests}

An app can bring its own browser tests (Playwright) and have every release judged by them. They live in an image built with each release: a `builds:` entry whose Dockerfile starts from the Playwright image and copies the tests in. `tests:` names it:

```yaml
builds:
  - name: e2e
    path: e2e            # FROM mcr.microsoft.com/playwright:…, COPY . ., RUN npm ci
tests:
  build: e2e
  # command: npx playwright test      (the default)
  # url: https://tienda.example.com   (default: the first service's domain, as BASE_URL)
  # blockingAfter: 5                  (clean releases before a test may roll one back)
  # size: large                       (and resources:, as for a task; see below)
  secretEnv: { TEST_PASSWORD: tienda-pruebas/password }
```

Once the release is live they run as a post-deploy task (`pruebas`), with one retry, and every test is judged on its own. A browser needs room, so the task never runs best-effort: without a `size` it asks for what a build's `test:` section does, 250m of CPU and 256Mi of memory, with no CPU limit and a 2Gi memory limit (Chromium and its workers go past `medium`'s 512Mi, a task's default). `size` (`small`, `medium`, `large`) and `resources` (`cpu`, `memory`, `cpuLimit`, `memoryLimit`, a limit may be `none`) change it as for a task:

| A test that is… | when it fails |
|---|---|
| **only reporting** (every new test) | says so on the release; nothing is rolled back |
| **blocking** (it passed `blockingAfter` releases in a row) | fails verification, so the release is rolled back |
| **set aside** (it failed and then passed on its retry 3 times) | counts for nothing until it passes `blockingAfter` releases in a row again |

A test that fails and then passes on its retry never rolls a release back: a test that cries wolf is worse than none. Each release in the **Releases** tab lists its tests, failures first, with what each may do now. The first release has nothing to go back to: a failure there is only reported.

With `dryRun: true` under `tests:`, a branch that changes only the checks (the tests in `e2e/`, say) also runs them **en seco**: the branch's image of the tests, against the release already published. There every test that fails counts (they are the new ones), but it only warns: the branch is not merged by itself, and nothing is rolled back. On a branch that changes the app, in an app with previews, they run against a copy of the branch instead ([against a copy](tasks.md#dry-runs-against-a-copy)). See [dry runs on branches](tasks.md#dry-runs-on-branches).

### What was seen when it failed {#what-was-seen-when-it-failed}

Kubernetes forgets its events in about an hour, and the rollback removes the failed release's pods at once, so afterwards nobody could say why a release failed. Before it rolls back (or keeps a failed release), rendimiento keeps **what it saw**, for each service of the release:

- its new ReplicaSet and why its Deployment isn't progressing (`ProgressDeadlineExceeded: ReplicaSet "web-7c9d" has timed out progressing`);
- up to 3 of its pods, those not ready first: phase, conditions that aren't true, and each container's state (waiting, running or terminated, with the reason), restarts and last exit code;
- the last 200 lines of each container's log, and the 200 before its last restart when it restarted;
- the namespace's last 50 events about that Deployment, ReplicaSet and pods.

On a computer (no cluster), it's each service's container instead: its state, exit code, restarts and last 200 lines, read before the failed release's containers are removed.

Lines that look like a secret (a token, a private key, a `password=`, a URL with a password in it) are left out, and a release keeps at most 64 KiB: the longest logs are shortened first, keeping their ends. It's kept **30 days** (table `release_evidence`).

It shows under the failed release in the **Releases** tab (**What was seen when it failed**), on the release's entry in **Problems**, and to agents in `app_estado` (MCP, field `lo_que_se_vio`) and in the coding agent's `app_status`, as a short summary with the last lines. Reading it needs the platform's ClusterRole to `list` events (`deploy/rbac.yaml`; it already reads pods, their logs and ReplicaSets).

## Public stats

With `PUBLIC_STATS=true`, rendimiento publishes **aggregate numbers** at `GET /api/public/stats` for a public page. A portfolio can show them, for example in a *Live from the Home Lab* section.

With `STATS_LISTEN` set (`:8081` here), the stats are served **only on that internal port**, which the Service exposes as `stats` and the public Ingress doesn't route. The page fetches them server-side over the cluster network (`http://rendimiento.rendimiento-system.svc.cluster.local:8081/api/public/stats`), so they're reachable from inside the cluster but **not from the internet**.

| Part | Contents |
|---|---|
| `delivery30d` | deploys, builds and their success, typical build and push-to-live times, verified and failed releases, automatic rollbacks, outages and mean recovery, deploys per day |
| `sites` | every public URL check: up now, uptime over 24 h and 30 days, typical response time, daily uptime for 90 days, hourly for 48 hours |
| `cluster` | pods and apps, and per node a **generic label** (control plane, worker 1…, GPU node), architecture, readiness, CPU and memory, pods, GPUs |
| `recent` | the latest releases: app, number, time, verification result, whether it was an automatic rollback |

It's deliberately vague about the setup. There are **no node names, operating systems or software versions** (an exact version tells an attacker which known vulnerabilities to try), and no addresses, secrets, commit messages or authors. It's computed at most once a minute.

## Where the data lives

Results are kept in rendimiento's own Postgres, so it works without any monitoring stack:

| What | Kept | Used by |
|---|---|---|
| every check | 7 days | the 24-hour charts, exact percentiles |
| hourly summaries (checks, successes, p50, p95) | 400 days | the 7- and 30-day charts |
| outages | always | the outage list |

On the 30-day view, a bucket's p95 is the highest of its hours' p95s, an upper bound. See [the data chapter](../architecture/data.md#uptime-data).

The latest result of every check is also exported as Prometheus metrics on `METRICS_ADDR` (`:9090`):
- `rendimiento_uptime_up`
- `rendimiento_uptime_latency_seconds`
- `rendimiento_uptime_checks_total`

That's ready for Grafana once it's scraped.

## Settings

| Setting | Default | |
|---|---|---|
| `UPTIME_INTERVAL` | `1m` | How often to check; `0` turns checks off. |

## In the code

| Piece | Where |
|---|---|
| What to check, running checks, outages, metrics | `internal/uptime` (`Targets`, `Checker`, `Prober`) |
| Release verification and automatic rollback | `internal/platform/verify.go` (`startVerification`, `judge`, `rollbackTo`) |
| What was seen of a failed release | `internal/platform/evidencia.go` (`Evidence`, `keepEvidence`), `internal/destino/evidencia.go` and `local_evidencia.go`, `internal/store/evidencia.go`, migration `0068_evidencia.sql`, `web/src/components/evidencia.tsx` |
| Storage, summaries, chart queries | `internal/store/uptime.go`, migration `0005_uptime.sql` |
| The API | `GET /api/apps/{app}/reliability` in `internal/api/reliability.go` |
| The charts | `web/src/components/reliability.tsx`: plain SVG, no chart library |

**Next:** post-deploy *tasks* (smoke tests and migrations run against the new version, inside the app's namespace) as part of verification. See the [roadmap](../future/roadmap.md).

## Synthetic restore check {#synthetic-restore-check}

The `respaldo-sintetico` CI task creates an isolated PostgreSQL 17 cluster, restores a fixture and verifies its contents, then checks that a truncated archive is rejected. The task exercises logical PostgreSQL restoration. Longhorn volume restoration and production backup recovery are verified separately.

### Select a Longhorn backup for a drill {#longhorn-restore-preflight}

On a test cluster, export the Longhorn `BackupList` and the approved `BackupTarget` as JSON. Run `python3 hack/longhorn-restore-preflight.py --backups backups.json --target target.json --volume pvc-source`, substituting the exact source volume handle. It reports the newest completed snapshot for that volume and S3 location, with the backup UID. Keep the exports private. The storage location in a backup URL does not establish that its configured endpoint is local. Verify the endpoint separately before using a destination that must stay local.

### Run a physical restore drill {#longhorn-physical-restore-drill}

Use a test cluster with Longhorn CSI snapshots and enforced NetworkPolicy. In a dedicated `rendimiento-restore-*` namespace, prepare a synthetic PostgreSQL 17 Alpine fixture owned by UID 70, with its data in `pgdata` at the root of the volume. Put one row `(1, 'rendimiento-restore-fixture')` in `restore_fixture.public.restore_probe(id, marker)`, stop PostgreSQL cleanly, and back up the volume. Bind a CSI VolumeSnapshot to the remote backup with a retained VolumeSnapshotContent. Label the test snapshot `rendimiento.ai/restore-fixture=true`.

Export the ready snapshot, its bound content and the scratch Longhorn StorageClass as JSON. Save the preflight result as `backup.json`. Render the drill with a fresh run ID:

```sh
python3 hack/longhorn-restore-drill.py --snapshot snapshot.json --content content.json \
  --storage-class storage.json --backup backup.json --run test0001 > drill.json
```

Review the manifest and explicitly use the test context to create it. The manifest starts with a deny-all NetworkPolicy and then creates a new PVC and a bounded Job. Watch the Job log for the verified fixture marker. Record the selected backup, job result, and elapsed time. Remove the drill's Job, PVC and NetworkPolicy by their exact names after collecting the result. Verify the scratch volume is reclaimed and the retained source snapshot and backup still exist.

Platform administrators can open **Environment → Backups** to see the latest restore drill and the latest successful one for each database with a recorded result. The panel shows the backup, completion date, duration, and result.
After you start a manual drill, its notice shows the result of that specific request when it finishes.

### Enable manual and monthly drills {#enable-restore-drills}

Restore drills are off until an operator enables them. Review the optional `deploy/restore-drills.yaml` permissions, set the Longhorn target credential **name** in its Role, and install it separately. For installations outside the standard namespaces, adjust the manifest and `RESTORE_DRILL_LONGHORN_NAMESPACE`. The control process runs drills and the API process accepts requests. Give both the same `RESTORE_DRILL_TARGETS` JSON, for example:

```json
[{"app":"example","namespace":"example","claim":"postgres-data","destination":"default","database":"example","user":"example","schema":"public","table":"sample_rows","migrationTable":"schema_migrations","migrationColumn":"name","expectedMigration":"migrations/0001_init.sql","minRows":1,"major":17,"maxGiB":10,"monthly":true}]
```

Use an empty `app` only for rendimiento's own database. Only explicitly listed databases appear under **Environment → Backups → Test a restoration**. Set `monthly` to false for a manual-only pilot. Monthly targets get at most one scheduled request per UTC calendar month. The runner supports unencrypted Longhorn v1 ext4 volumes with a local S3 Service and PostgreSQL Alpine data under `pgdata`. Select a representative table and a minimum count. To verify migrations, provide the migration table, its version column and the expected applied version.

The runner restores into a new limited namespace, starts a credential-free PostgreSQL verifier over a private Unix socket and deletes the copy afterward. The cluster must enforce NetworkPolicy. The optional service account can create namespaces and persistent volumes, and reads only the named Longhorn credential Secrets to verify the S3 endpoint. Failure is kept in the history, reported as a platform problem, and emailed when notifications are configured. Test with synthetic data before enabling an application with real data.

## Where the backups go {#where-the-backups-go}

**Environment → Backups** also says where Longhorn sends the volume backups: each backup target, and the host it writes to. For an S3 target that host is the endpoint in its credential Secret (`AWS_ENDPOINTS`; the platform reads only that key, never the credentials), and AWS itself when there is none; for NFS or CIFS it is the host in the URL. A host in the cluster (`.svc`, `.cluster.local`), on the home network (`.lan`, `.local`, `.internal`, `.home.arpa`) or with only private addresses is at home; anything else is outside.

A target outside is a warning: the backups are all the apps' data. With [`NADA_EXTERNO=1`](../environment/sin-nada-externo.md) it is an error. Point Longhorn's backup target to an S3 inside the house (Garage in the cluster, or a NAS); a copy outside, encrypted, can be made from there. The restore drills only restore from a target that is a Service of the cluster.
