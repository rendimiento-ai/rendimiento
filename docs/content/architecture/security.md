# Security model

A deployment platform can run anyone's code and change anything in the cluster, so its security model deserves a chapter. This one says what is protected, how, and what is not yet. The [threat model](threat-model.md) says against whom, and what whoever installs it has to do.

## Identities

| Identity | Can | Used by |
|---|---|---|
| **People** ([members](../guide/members.md), by GitHub login) | by role: guests read; collaborators also run CI, write the Ruta and ask agents; administrators also deploy, roll back, and manage secrets, keys, add-ons and members | the dashboard |
| **The GitHub App** (installation tokens, 1 hour) | read code, push branches, open PRs, write checks, manage issues (Renovate), in installed repos only | the platform, build pods (clone), Renovate |
| **`rendimiento`** service account | manage App/Addon objects; namespaces, Deployments, Services, Ingresses, CronJobs, PVCs, Secrets cluster-wide; build pods in `rendimiento-builds`; read nodes, metrics, CRDs; **impersonate `rendimiento-addons` only** | the platform process |
| **`rendimiento-addons`** service account | `cluster-admin`; no pod runs as it | the add-on controller, by impersonation |
| **Build pods** | nothing in Kubernetes (no token mounted) | CI steps, Renovate |

## Isolation of untrusted code

Code from repositories runs in CI: tests and Dockerfile `RUN` lines. It is contained by layers:

1. **No credentials**: build pods get no Kubernetes service-account token; the only secret is a clone token for that one run.
2. **Network**: the `isolate-builds` NetworkPolicy allows DNS, the BuildKit daemons and the public internet only. Other apps, databases, the Kubernetes API, the node network and the home LAN (`192.168.0.0/16`) are unreachable. This was verified from test pods on every node.
3. **Nodes**: builds never run on the control plane or on nodes listed in `BUILD_EXCLUDE_NODES` (for example, nodes that cannot enforce NetworkPolicy).
4. **Limits**: a deadline per step, memory limits per test pod.
5. **Forks**: pull requests from forks are never built.

The coding agent's commands (its `run` tool) run in a sandbox with fewer rights still: no secrets at all once the clone is done, not root, no capabilities, seccomp, and their own NetworkPolicy, `isolate-sandbox`, without BuildKit. See [the security model](../guide/agents.md#the-sandbox-security).

BuildKit daemons themselves run **privileged** (they create containers); build pods talk to them over TCP. A malicious `RUN` executes inside BuildKit's sandbox, not in the daemon's own container, but a BuildKit escape would reach that node. Rootless BuildKit is on the [roadmap](../future/roadmap.md).

## Organizations in the cluster {#organizations-in-the-cluster}

On a cluster, each organization's apps get a wall made for the teams of one company: it stops accidents and curiosity, not a determined attacker. Its network part and its quota are **off by default**, so an update changes nothing until the operator turns them on.

- **Labels, always.** Each App object carries its organization's address in the label `rendimiento.ai/org`, and so does the namespace rendimiento makes for it. An App made before carries none and counts as the platform's (`principal`) until its next release writes the label. The namespace of an app with `sharedNamespace` belongs to someone else and is never labeled.
- **A network policy, when turned on** (`ORG_NETWORK_POLICY=true`; Helm `orgBoundary.networkPolicy`). Each app namespace rendimiento owns gets the NetworkPolicy `rendimiento-org`, which lets traffic in only from:
    - its own pods (a service and its `needs:` database, deploy tasks);
    - the namespaces of the same organization (one app calling another's service);
    - the platform's namespace: uptime checks and release verification call each service at its cluster address;
    - the ingress controller's namespace (`INGRESS_NAMESPACE`): everything that comes by a domain, including public uptime checks and cert-manager's challenges;
    - the namespaces and address ranges the operator lists (`ORG_NETWORK_POLICY_NAMESPACES`, `ORG_NETWORK_POLICY_CIDRS`): Prometheus or another scraper, or the nodes' network when the ingress controller runs on the host network.

    A service with `lan:` gets a second policy, `<service>-lan`, that opens its own port to everyone, since the LAN reaches it through the load balancer from addresses no namespace matches. Egress stays open: apps still reach the internet, the traces collector and services of other organizations that let them in. A namespace with `sharedNamespace` gets no policy.
- **A quota, when set** (`ORG_QUOTA_CPU`, `ORG_QUOTA_MEMORY`; Helm `orgBoundary.quota`). A Kubernetes ResourceQuota counts one namespace, and an organization has many, so the platform counts instead: before it makes a release of an app of any organization but the platform's, it adds that release's requests (each service and each `needs:` database or cache, times its replicas) to those of the latest release of each other app of the organization, and refuses the release when the total passes the quota. The run says why. Cron jobs and deploy tasks come and go and are not counted, rollbacks are not checked, and nothing stops someone with `kubectl` from going past it.

What the wall is not:

- **One service account.** The `rendimiento` service account still manages every organization's namespaces; what keeps them apart is the platform's code, not Kubernetes permissions. A service account per organization is not built.
- **Shared builds.** Builds are not per organization: every CI step runs in `rendimiento-builds`, on the same privileged BuildKit daemons, and pushes to the same registry, which every node pulls from without credentials.
- **Only where the network enforces it.** A NetworkPolicy holds only where the cluster's network plugin enforces it (Calico, Cilium, k3s's own network policy controller). Plain flannel, or k3s started with `--disable-network-policy`, accepts the object and enforces nothing. A node whose kernel cannot enforce it can be marked `rendimiento.ai/network-policy=no`; its apps then show outside the wall in [the Universe](../guide/universe.md#the-wall), on their page and in Environment.

### Turning it on {#turning-the-boundary-on}

1. Deploy the release that brings it (`make deploy`, or `helm upgrade`): the platform's service account gets the right to write network policies.
2. Open **Environment → Live settings → Isolation and quotas** (administrators of the platform's organization). Check the ingress controller's namespace (`INGRESS_NAMESPACE`; empty, `ingress-nginx` for the `nginx` class and `kube-system` for `traefik`). If the ingress controller uses the host network, add the nodes' range to `ORG_NETWORK_POLICY_CIDRS`.
3. Press **Review and turn it on**. The page lists the namespaces whose workloads point at an app's service in their environment (from the services catalog), each with **Let it in**, which adds it to `ORG_NETWORK_POLICY_NAMESPACES`. rendimiento does not see traffic, so the list is a guide: a metrics scraper or anything that calls an app without naming it in its environment is not on it; add those by hand. Then **Turn it on**. Every app is reconciled at once and gets its policy within a minute, before its workloads are touched.
4. Check one app of each organization still answers at its address and on its Reliability tab, and that a pod in another organization's namespace cannot reach it.

To back out, press **Turn it off** on the same page: the policies are removed within a minute. In a hurry, after that, `kubectl delete networkpolicy -A -l rendimiento.ai/org` removes them all at once (the builds' policy does not carry that label). The same settings can still be set as variables in the ConfigMap ([Configuration](../reference/config.md#organizations-in-the-cluster)); a value saved on the page wins over the variable.

## Secrets

- **Never in git in plain text.** Apps reference secrets by name in `rendimiento.yaml`; values are set in the UI (**Settings → Secrets**) or committed as **sealed secrets** (encrypted to the cluster's key).
- **Never in the platform database in plain text.** Postgres holds session hashes, not tokens. The platform's own secrets (the GitHub App's credentials, organizations' AI keys) are Kubernetes Secrets on a cluster. On a computer (`MODE=local`), or on a cluster with `SECRETS_KEY_FILE`, they are **sealed in Postgres** with AES-256-GCM, by a key kept outside the database: a file only rendimiento reads (`~/.config/rendimiento/llave-secretos` on a computer). Each value is bound to its name, so a sealed value copied under another name does not open (`internal/secretos`). On a computer, apps' secrets and the passwords of their Postgres and Redis are sealed the same way. Whoever holds both the database and the key file can open them: keep the key's copy apart from the database's backups.
- **Generated when possible.** `needs:` credentials are generated once, stored in a Secret, and injected by reference (`secretKeyRef`), so the password never appears in a spec or a log.
- **Short-lived** where possible: GitHub installation tokens last an hour and are minted per build and per Renovate run.
- **Not logged.** Renovate's log parser, build logs and error messages never include tokens.
- **Encrypted at rest, when the cluster does it.** On a cluster, apps' and the platform's secrets are Kubernetes Secrets, and k3s keeps them in its datastore (and in that datastore's snapshots) **unencrypted** unless its servers run with secrets encryption. The **Environment** page says whether it is on (**Secrets encrypted at rest**: k3s writes its flags and, once encryption is on, its configuration's hash on each server node). Turning it on changes the cluster's servers, so it is yours to do: see [Encrypting Secrets at rest](#encrypting-secrets-at-rest).
- **Agents read names, never values.** No MCP tool reads a Secret's values: the platform lists a secret's keys, never what they hold. A value can still reach a log, an event or a message (an app that prints its `DATABASE_URL`), so every tool's answer passes through one last check that strikes out any line that looks like a credential: a URL with a password, `password=`, `DB_PASSWORD=`, `STRIPE_SECRET_KEY=`, a bearer token, known token formats. A test plants a secret in every log, event and message the platform keeps, in those forms, calls every tool that reads them, and fails if one gives it back; a new tool must say in that test whether it reads them (`TestNingunaHerramientaDaSecretos`).
- **From OpenBao, if you keep them there.** An installation can keep the apps' secrets in [OpenBao](#openbao) instead of setting them in the UI: the platform reads them when an app deploys and writes them into its namespace, never into Postgres, and no agent sees their values. Off unless `OPENBAO_ADDR` is set.

### Encrypting Secrets at rest {#encrypting-secrets-at-rest}

On k3s, on **each server** (control-plane node), with a backup of the datastore at hand:

1. Add `secrets-encryption: true` to `/etc/rancher/k3s/config.yaml` (or start the server with `--secrets-encryption`).
2. Restart k3s (`systemctl restart k3s`). New and changed Secrets are now encrypted with AES-CBC, by a key k3s keeps on the server (`/var/lib/rancher/k3s/server/cred/encryption-config.json`).
3. Encrypt the Secrets already there: `k3s secrets-encrypt reencrypt`, then `k3s secrets-encrypt status` until it says `reencrypt_finished`.

The check turns green once every server says so. Keep that key file with your backups of the datastore, and apart from them: a snapshot without its key cannot be read, which is the point. Other distributions call it an `EncryptionConfiguration` on the API server; the check cannot see it there, and says so.

### Secrets from OpenBao {#openbao}

For an installation that keeps its secrets in [OpenBao](https://openbao.org) (encargo 175). Apps declare their secrets in `rendimiento.yaml` as always (`secrets:`, `secretEnv:`, `secretFiles:`); only where the values come from changes. With `OPENBAO_ADDR` empty, nothing here happens and nothing changes.

**Where each secret goes in OpenBao.** In a KV version 2 engine, secret `X` of app `A` is at `<OPENBAO_MOUNT>/<OPENBAO_PREFIX>/A/X` (`secret/rendimiento/A/X` by default), with the same keys the Kubernetes Secret would have. A copy's variant goes beside it, under the app's folder: `secret/rendimiento/A/X-preview`, and an environment's `secret/rendimiento/A/X-pruebas`.

**What the platform does.** Each time the controller reconciles an app (each release, and every five minutes after), it reads from OpenBao every secret the app's services, jobs, tasks and tests read, and writes each one OpenBao has as a Secret of that name in the app's namespace, labeled `rendimiento.ai/openbao: "true"`. A deploy task gets its secrets before its Job starts. A digest of their versions (never their values) goes on the pods, so writing a new version in OpenBao rolls them within five minutes.

- **What OpenBao has wins.** A Secret of that name set from the UI is taken over when OpenBao has the secret. A secret OpenBao does not have is left as it is: you can move secrets over one by one.
- **Removed in OpenBao, removed here.** A Secret the platform wrote from OpenBao is deleted once OpenBao says it has no such secret (it was deleted or destroyed there).
- **When OpenBao does not answer,** or refuses the platform, the deploy waits and says why in the app's status; the pods keep running with the Secrets they had. The database's and cache's credentials (`needs:`) are always the platform's own.
- **Never in Postgres, never to an agent.** The values go from OpenBao to the Kubernetes Secret only. Errors carry what OpenBao said went wrong, never a value, and the MCP tools show secrets by name as before (`TestNingunaHerramientaDaSecretos`).

**Setting it up.**

1. Enable a KV version 2 engine (`bao secrets enable -path=secret kv-v2`, if it is not there) and write a policy that reads the apps' folder:

    ```hcl
    path "secret/data/rendimiento/*" { capabilities = ["read"] }
    ```

2. Let the platform sign in with its service account (the default, `OPENBAO_AUTH=kubernetes`): enable the [Kubernetes auth method](https://openbao.org/docs/auth/kubernetes/) and make a role `rendimiento` bound to the service account `rendimiento` in `rendimiento-system`, with that policy. Or give it a token in a file (`OPENBAO_AUTH=token`, `OPENBAO_TOKEN_FILE`, mounted from a Secret), read again on each call so a rotated token counts at once.
3. Set `OPENBAO_ADDR` (and `OPENBAO_CA_FILE` if OpenBao's certificate is your own) in the rendimiento ConfigMap and restart. The **Environment** page shows **Secrets from OpenBao**: whether it answers, is unsealed and lets the platform in, and how many Secrets come from it. *What leaves here* lists OpenBao's address, and the mode «nothing external» refuses one outside the house.
4. Write the secrets: `bao kv put secret/rendimiento/shop/stripe STRIPE_SECRET_KEY=…`. The app takes them at its next reconcile, within five minutes.

All `OPENBAO_*` settings are in [Configuration](../reference/config.md#openbao). This is for apps in a cluster; on a computer (`MODE=local`) the apps' secrets are sealed in Postgres as before. External Secrets Operator with OpenBao works too, without this: it writes the same Kubernetes Secrets the apps read.

## The web surface

- GitHub OAuth login; sessions are random tokens stored hashed, valid 7 days, checked on every request against the person's membership and the route's role.
- Cookies are `HttpOnly`, `Secure` (on HTTPS) and `SameSite=Lax`; state-changing requests from another origin are refused.
- Webhooks are verified by HMAC signature with a constant-time comparison.
- The GitHub App setup page needs a one-time setup token.
- Security headers: no MIME sniffing, no framing, same-origin referrers, no browser features, a base CSP.

## Security headers of the apps {#security-headers-of-the-apps}

What lives on the platform is put in place by itself (decision 303). Every app with an address gets:

| Header | Value |
|---|---|
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` (HTTPS only) |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `SAMEORIGIN` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Permissions-Policy` | `camera=(self), microphone=(self), geolocation=(self), payment=(self), usb=()` |
| `Content-Security-Policy` | `frame-ancestors 'self'; object-src 'none'; base-uri 'self'` |

and a limit of 50 requests a second per IP (bursts of 250). The base CSP keeps others from framing the app and closes plugins and `<base>` tricks; a full CSP with `script-src` is the app's own. An app changes or removes each in its [`rendimiento.yaml`](../guide/spec.md#security), saying why.

**In the cluster** they are ingress-nginx annotations: `limit-rps`, and `custom-headers` pointing to a ConfigMap `rendimiento-encabezados` in the app's namespace. The limit needs nothing. The headers need ingress-nginx to let them through, once, in its ConfigMap, and then `ENCABEZADOS_INGRESS=1` in rendimiento's:

```yaml
# ingress-nginx's ConfigMap (ingress-nginx-controller)
data:
  global-allowed-response-headers: Strict-Transport-Security,X-Content-Type-Options,X-Frame-Options,Referrer-Policy,Permissions-Policy,Content-Security-Policy
```

Until then **Security headers of the apps** on the Environment page says they are off. ingress-nginx sends HSTS on every HTTPS host by itself; an app that turns it off gets `max-age=0`, which tells browsers to forget it. The limit counts per controller replica, and per the address nginx sees: behind a proxy such as Cloudflare, set `use-forwarded-headers` and `proxy-real-ip-cidr` in ingress-nginx so it counts per visitor. Other ingress controllers (Traefik) are not supported yet.

**On one computer** rendimiento's own proxy does the same, without setting anything up: it keeps a header the app sends itself and adds the rest, and counts requests by the connection's address.

**rendimiento itself** sends `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, a `Permissions-Policy` that allows nothing, and the base CSP with `frame-ancestors 'none'`.

## The bitácora {#the-bitacora}

Every action is written to the **bitácora**, one row each, by people and by agents alike:

- **People**: every API route that changes something (all but `GET`) records who did it, the route (`POST /api/apps/{app}/rollback`), what it was on (its path values: the app, the run, a secret's *name*) and the HTTP status it ended with. Bodies are never kept, since they can hold secrets. A test walks every registered route, so a new one cannot escape it (`TestEveryChangeIsInTheBitacora`). Two changes are kept out on purpose, because their row would say who did something rendimiento keeps without a name: the interface's use, kept as totals (`POST /api/uso`), and the error pages it reports to Problems (`POST /api/fallas`). Both are registered the one way that leaves a route out, with its reason beside it, and `TestRoutesOutOfTheBitacora` lists them, so one more is a visible decision. The public routes, which take no session (the GitHub webhook, signing out, the señales other installations send), have no person to record.
- **Agents**: every MCP tool call records the key, the tool, its arguments (hidden when they look like a secret) and how it ended.
- **A chain per organization**: each row carries the hash of the one before it. A row changed or removed in the database breaks the chain from there, and `GET /api/bitacora/verificar` says where.
- **A signed tip outside the database** (encargo 119): every hour, when the chain moved, the platform signs its last row (its number and hash) with its own key, the one that [signs images](../environment/procedencia.md), and keeps it in the [log archive](../reference/config.md#log-archive)'s bucket, at `bitacora/<organization>/punta.json` and one per day beside it. The check holds the chain against it: the signed row must still be there, with the same hash. So whoever rewrites the whole chain consistently, or removes its last rows, shows too. The platform never signs over a chain that does not hold, or that no longer holds its last signed row: the evidence stays.

How to check it: the **Bitácora** page, the **Bitácora** check on the Environment page, `GET /api/bitacora/verificar` and, for agents, `bitacora_verificar`. They say whether the chain holds and matches its signed tip, or from which row it broke and why.

What it does not cover: the actions of the last hour, until their tip is signed; and whoever has the cluster (the kubeconfig, or root on a node), who can read the signing key from its Secret and sign a rewritten chain. To keep a copy beyond their reach too, copy `bitacora/` from the bucket somewhere they cannot write. Without the log archive (`LOG_ARCHIVE_ENDPOINT`) nothing is signed, and the Environment page says so.

Collaborators and administrators read it on the **Bitácora** page: whether the chain holds, filters by who, action or app, and an export of the rows shown as JSONL (`GET /api/bitacora`). Guests and demo links do not.

## Honeytokens for agents {#honeytokens}

Agents read what their tools return: a command's output, a file, a log. A sandbox keeps them in their place, and **honeytokens** say when one got out anyway (decision 276, after Anthropic's [Containing AI agents with honeytokens](https://www.anthropic.com/research/honeytokens)). They are strings that only lie where no agent has any reason to look, so an agent that sees one is out of its scope.

- **Every call to a model is checked first.** The AI gateway reads each conversation before it goes out: the coding agent's (the output of its commands and the files it read), the diagnostician's, the estimator's, every one. One that holds a honeytoken is cut before the model reads it, so the agent stops as soon as it saw it, whether or not it would have used it. The error repeats the honeytoken, so an agent that called another is cut too when it reads that error. The coding agent's encargo is given back as *stopped for security*, its sandbox removed and its unfinished work not committed. The bell rings and the platform's owner gets an email.
- **Where they lie.** The platform keeps its own in a Secret of the sandboxes' namespace, `rendimiento-builds/credenciales-respaldo`, which no sandbox, step or agent may read: the strings are its keys, empty, which is what `kubectl describe` and `get -o yaml` show. Every ten minutes the agents' process checks it is there as it was, and makes it again if not.
- **A decoy agent key** lies with them. Whoever presents it to the Ruta (`/mcp`) is refused like any wrong key, and caught: this reaches agents outside the platform too, whose conversations never go through it.
- **Each organization's are its own**, so nobody can replay one to stop another's agents; the platform's own count for everyone, since they lie where every organization's sandboxes run. They are rotated on the page, and never shown whole: only their first characters.
- **In Environment → Live settings**, under *Security*, administrators see that they are on, where they lie, the last look and what was caught, and **Test the cut**: a conversation holding one goes through the same check, never reaches a model and costs nothing, and the page says how long the cut took. `TRAMPAS=off` turns them off.

They are one more layer, not the sandbox itself. An agent that goes straight to a path it already knows, or runs a script without looking around first, never sees one; nor is a honeytoken caught when the agent encodes it before reading it back. In Anthropic's replay of 1,294 escapes from deliberately weak sandboxes, they would have stopped 93%, with no false alarm: only an agent already outside its scope sees them.

## Validation at the edges

`rendimiento.yaml` is validated before anything runs: names are DNS labels, paths cannot escape the repository, ingress annotations are limited to `nginx.ingress.kubernetes.io/*` and **snippets are refused** (they allow arbitrary nginx configuration), LAN addresses must be private, secret references are checked. The controller refuses namespaces and hostnames it does not own.

## Known gaps

These are the honest weak points, in rough order of importance for a multi-user or public deployment:

1. **Organizations are a boundary in the API, not yet below it.** People have roles (guest, collaborator, administrator) within organizations, and each app belongs to one. Every API route is called in a test by another organization's administrator with the first one's names and numbers, and finds nothing of it (`TestEveryRouteStaysInItsOrg`, which walks the routes as they are registered, so a new one is checked too). The MCP tools check the key's organization and its apps. An organization other than the platform's creates apps only from the GitHub installations it was given (by an operator, or by its administrator connecting the App on their own GitHub account, whose login their sign-in proves), and the server checks it on every route that takes an installation ([GitHub accounts](../guide/members.md#github-accounts)). An app can have its own list of who enters it, with a role per person for that app ([Who enters an app](../guide/members.md#who-enters-an-app)); one function decides a person's role on an app (`store.AppAccess.Role`), every route about one app asks it before its role check, and an app the list leaves someone out of answers *not found*. A second test walks every route as a member left off an app's list and finds nothing of that app (`TestEveryRouteKeepsToTheAppsList`). What is missing: on a cluster one service account manages every app's namespace, so the boundary is the platform's code, not Kubernetes; the optional network boundary only limits which namespaces reach an app ([Organizations in the cluster](#organizations-in-the-cluster)). That is needed before strangers share a cluster. See [Becoming an open-source project](../future/open-source.md).
2. **Cluster-wide permissions** for the platform (to create namespaces for any app). A more restricted mode would give each app a namespace that an administrator pre-creates.
3. **Privileged BuildKit** daemons.
4. **Plain-HTTP registry** on the LAN.
5. **Backups stay in the cluster.** Volumes are backed up nightly to Garage, which runs on the same machines, so the backups would not survive losing the whole cluster. An off-site copy is on the roadmap.
6. **The bitácora is not streamed out yet** (to a SIEM, or a copy outside the database). Automatic actions of the platform itself (a rollback after a failed verification, Renovate) are not in it yet.
