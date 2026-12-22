# Nothing external

«Self-hosted» that quietly depends on services outside is not self-hosted. With `NADA_EXTERNO=1`, rendimiento starts without anything outside your cluster and your network, refuses to use it, and says which and what to change. It is decision 269 of the Ruta, built in encargo 111; [What leaves here](deploy.md#what-leaves-here) on the Infrastructure page lists the same things.

## Turning it on {#turning-it-on}

Set `NADA_EXTERNO=1` (also `true`, `on`, `yes`, `si`) in the platform's settings: the `rendimiento` ConfigMap on a cluster, or the environment rendimiento starts with [on one computer](../reference/config.md#on-one-computer). Then start it again.

At start the platform looks at each setting that points somewhere. An address is **inside** when it is a private, loopback, link-local or shared (100.64.0.0/10, Tailscale's) address, a name with no dot or ending in `.svc`, `.cluster.local`, `.local`, `.lan`, `.internal`, `.home.arpa` or `.localhost`, or a name all of whose addresses are private. Anything else is **outside**, and in this mode:

- it is not set up or not used, and the platform keeps going without it: it does not stop;
- its log says so once, as `NADA_EXTERNO=1: rendimiento does not use api.resend.com, which is outside; point RESEND_API_KEY to a local address`;
- What leaves here shows its row as **Refused**, with the setting to change and a link here. Refused rows do not count as external: with nothing else outside, the card says *Nothing external*.

## Each thing, and its local option {#each-thing}

| What | Outside by default | What `NADA_EXTERNO=1` does | Local option |
|---|---|---|---|
| Forja (repos, webhooks, pull requests) | GitHub (`GITHUB_API_URL`), GitLab.com, Bitbucket Cloud | does not load the GitHub App nor set one up; a GitLab, Bitbucket or Forgejo outside cannot be connected, and one already connected is not used (it can still be removed) | a [GitLab of your own](../guide/gitlab.md), or a [Forgejo or Gitea of your own](../guide/forgejo.md) |
| Signing in | the forja's OAuth | the same: only a forja, provider or directory inside signs people in; one outside shows no button | a GitLab or Forgejo of your own, or your own [OpenID Connect provider or LDAP directory](../guide/sso.md) |
| AI | Anthropic, or an organization's own key | the platform's key and organizations' own keys are not used; everything goes to the local model, and a local model outside is refused | `AI_LOCAL_URL`, a model in your cluster ([AI](../guide/ai.md)) |
| Email | Resend (`RESEND_API_KEY`) | no email is sent | an SMTP server of your own is not built yet |
| DNS and certificates | Cloudflare (`CLOUDFLARE_API_TOKEN`); Let's Encrypt through DNS | DNS records are not touched: you make them by hand | local DNS, and `CLUSTER_ISSUER` set to an internal CA of cert-manager (the platform does not check the issuer) |
| Signs of life | on, to rendimiento.ai (`SENALES_URL`) | off, unless `SENALES_URL` is inside | — |
| New versions | GitHub's API (`GITHUB_API_URL`) | off, unless `GITHUB_API_URL` is a mirror inside; on one computer, updating by itself is off unless `RELEASES_URL` is inside too | a mirror inside |
| Updating the platform | the images of its own builds, or ghcr.io | only from a signed package imported on the Environment page: [Updating without internet](importar.md) | the version's package, uploaded or put in `IMPORTAR_DIR` |
| The web's fonts | — | nothing to do: the web serves its own fonts, from its image, always | — |
| Log archive | S3 (`LOG_ARCHIVE_ENDPOINT`) | off when the endpoint is outside | Garage in the cluster |
| Volume backups | Longhorn's backup target (its URL, and the endpoint in its credential Secret) | the platform does not change Longhorn: **Where the backups go** on the Environment page is an error while a target is outside | Garage in the cluster, or a NAS on your network ([Where the backups go](../guide/reliability.md#where-the-backups-go)) |
| Telemetry and visitor numbers | `TELEMETRY_ENDPOINT`, `UMAMI_URL`, `UMAMI_PUBLIC_URL` | each is off when it is outside | an OpenTelemetry collector and Umami in the cluster |
| Security advisories (OSV) | `OSV_URL` | the [mirror of OSV at home](espejo-osv.md) answers, with the dumps you upload; an ecosystem with no dump is said not looked at | the mirror at home, or a mirror of your own inside |
| Keys on the Environment page | Cloudflare, Resend, Anthropic, S3, Umami | **Change its key** does not try nor save a key for a service outside | — |

## Checking it for real {#checking-it}

The mode trusts the settings; a NetworkPolicy does not. [`deploy/nada-externo`](https://github.com/rendimiento-ai/rendimiento/tree/main/deploy/nada-externo) is the platform's manifests with `NADA_EXTERNO=1` and a policy that lets the platform's namespace reach DNS and private addresses only (the cluster, the Kubernetes API, BuildKit, the registry, your network), never the internet. It is optional:

```sh
kubectl apply -k deploy/nada-externo
```

or use it as the base of your own overlay. Whatever the mode missed then fails instead of leaving. If your Kubernetes API answers on a public address (some clouds), add an `ipBlock` for it to the policy first, or the platform cannot start. Only what leaves is closed: people and webhooks still reach the platform.

**Test what gets out**, in **Infrastructure → Network and services**, runs its pod in the builds' namespace, which keeps its own policy: it says what builds can reach, not the platform.

## Not covered yet {#not-covered}

- **Builds** reach base images and packages themselves, not through the platform: [Mirrors for builds](espejos.md) keeps them at home (encargo 114).
- **This book** loads its fonts from Google: read it from your own copy if that matters.
