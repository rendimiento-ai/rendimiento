# Signed provenance and admission

Anyone with the kubeconfig could run any image in an app's namespace. Since encargo 117 (decision 268, phase 2) the platform signs what it builds and releases, and the cluster asks it before each pod of an app's namespace starts: an image it neither built nor released is warned about, or refused.

## What is signed {#what-is-signed}

Every image a run builds is signed as soon as the run passes, on a branch or on the default branch. When a release comes out, its images are signed again. Each signature carries the image's provenance:

| Field | What it says |
|---|---|
| `app`, `commit`, `branch`, `run` | where it was built |
| `encargos` | the encargo behind the branch (its number in the branch's name, `feature/encargo-117-…`, or the encargo whose run is on it) and the agent that had it |
| `release` | the release that carried it (release signatures only) |
| `policies`, `approvedBy`, `outsidePolicies` | what let the release out: the [policies](../guide/builds.md#policies) that decided its merges and who said yes, or that it came out another way |

The signatures are [cosign](https://docs.sigstore.dev/cosign/)'s, kept next to the image in the platform's registry (tag `sha256-<digest>.sig`), made with the platform's own ECDSA key: no service outside, no transparency log. The first start makes the key and keeps it in the Secret `rendimiento-firma-imagenes` of the platform's namespace. Its public half is served at `/api/firma/cosign.pub`:

```sh
cosign verify --key https://rendimiento.example.com/api/firma/cosign.pub \
  --insecure-ignore-tlog registry.example.lan:5000/web@sha256:…
```

`--insecure-ignore-tlog` because the platform writes no transparency log. A seal beside each release says it at a glance: green when every image carries the platform's signature, orange when some could not be signed, grey when it has none (built before signing). The same seal is on the app's page beside the live release, and on the Bitácora page for the chain of actions. A click on a release's seal opens its provenance: each release on the app's **Releases** tab shows the chain the platform signed, encargo → commit → run → policy → release, and any image it could not sign, with why. An image built before encargo 117 has no signature: its next build signs it.

## The admission {#the-admission}

The platform keeps a `ValidatingWebhookConfiguration`, `rendimiento-imagenes`, that sends every pod made in an app's namespace (one with the label `rendimiento.ai/app`, previews included) to its API replicas, which answer on port 9443 behind the Service's port 443 with a certificate of their own (the Secret `rendimiento-admision-tls`). Each image of the pod may run when:

1. it is an image of the platform's registry with a valid signature of its key; or
2. a release of the namespace's app carries it: its built images, its ready-made ones (`image:`), its jobs' and its databases' (`needs:`); or
3. it starts with one of `ADMISION_IMAGENES_CONFIABLES`, or is a telemetry agent the platform injects (`observe`).

Any other image is noted on the Environment page (**Image admission**), with its namespace and object. What happens to it is `ADMISION_IMAGENES`:

| Value | What happens |
|---|---|
| `avisar` | it runs; `kubectl` shows a warning, and the Environment page lists it. Start here. |
| `rechazar` | the pod is not made: `kubectl` and the ReplicaSet's events say which image and why |
| *(empty)* | no webhook: the platform removes it |

Start with `avisar`. When the Environment page shows nothing unsigned for a week, set `rechazar`.

**When the platform is down**, pods are let in (`failurePolicy: Ignore`): an app whose node failed starts again elsewhere even with the platform down too. The same when the registry or the database does not answer. A pod let in that way is not noted.

## The threat model of this part {#threat-model}

- **Kept out:** whoever has access to an app's namespace but not to the platform (a leaked token with rights to create pods, an operator's mistake) cannot run an image the platform did not build or release there, once on `rechazar`.
- **Not kept out:** whoever has the kubeconfig, or root on a node, has everything: they can delete the webhook, or read the signing key from its Secret. A pod made while the platform is down goes in unchecked. Namespaces that are not apps' (the platform's, add-ons', `kube-system`) are not looked at.
- **A released image by tag** (`postgres:16-alpine`) runs whatever the tag points to: pin ready-made images by digest where it matters.
- **Losing the key** only means new signatures: delete the Secret and restart the platform; images signed before then are checked against the new key and fail, so turn back to `avisar` until each app has built again.

The whole model is in [Security: threat model](../architecture/threat-model.md#admission).
