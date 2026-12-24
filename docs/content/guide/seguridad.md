# The security review of each run {#security-review}

Every run of every app has its code read for security problems before anything is released: the dependencies with known vulnerabilities, the base image and its runtime, secrets written in the code, insecure settings in the code and in `rendimiento.yaml`, and the configuration rendimiento renders from it. Each finding says what it is, how serious, why it matters, where it is and how to fix it. A critical vulnerability or a secret stops the deploy until it is fixed or a person lets it through, saying why; everything else only warns.

## What it reads {#what-it-reads}

The review reads the files of the run's commit (binaries and files over 8 MB are skipped):

- **Dependencies:** every version in the app's lockfiles and manifests (`package-lock.json`, `package.json`, `requirements*.txt`, `poetry.lock`, `uv.lock`, `Pipfile.lock`, `go.mod`, `Cargo.lock`), asked of [OSV](https://osv.dev) in one batch. An advisory with no severity counts as medium.
- **Base image and runtime:** each `FROM` of the Dockerfile, and the runtime version the repository names (the image's tag, `go.mod`, `.python-version`, `.nvmrc`). An image with no tag or with `:latest`, and a runtime past its end of life (Python, Node, Go, Ruby…), are findings.
- **Secrets:** tokens with a known shape (cloud keys, GitHub, Slack, Stripe, private keys…) and long random-looking values assigned to names like `password`, `secret`, `token` or `api_key`. A value that says it is a placeholder (`example`, `changeme`, `${VAR}`…) is not one, nor one made up by hand (eight letters or digits in a row, like `abcdefgh` or `23456789`, which a generated secret practically never has), nor code where the language would quote a value (`token: map[…]{}` in Go, Python, JavaScript…; in `.env` and YAML an unquoted value still counts), and neither is a line that says `example` in a test file (`_test`, `test_`, `.spec.`, `.test.`, or under `test/`, `tests/`, `testdata/`, `fixtures/`). **A secret is never shown in full:** the finding gives its file, line and the first and last characters.
- **Insecure configuration in the code:** cookies without `Secure` or `HttpOnly`, `SameSite=None`, debugging left on, TLS certificates not checked, and CORS open to every origin with credentials.
- **The configuration rendimiento renders:** from `rendimiento.yaml`, HTTPS not enforced on an ingress, CORS open with credentials, debugging turned on in `env`, and a secret written in `env` rather than loaded with `secretEnv`.

The security headers each ingress sends (Seguridad 1) are checked on the running copy, below: [With the app running](#running-copy).

## Each finding {#each-finding}

Each finding carries its [OWASP Top 10 (2021)](https://owasp.org/Top10/) category, so the same kind of problem reads the same everywhere:

| Kind | OWASP category |
| --- | --- |
| A dependency with a known vulnerability, an image with no version, a runtime past its end of life | A06 Vulnerable and Outdated Components |
| Secret in the code or in `rendimiento.yaml` | A07 Identification and Authentication Failures |
| TLS not checked, HTTPS not enforced | A02 Cryptographic Failures |
| Cookies, debugging, CORS | A05 Security Misconfiguration |

Then its **severity** (critical, high, medium or low), the **reason** it matters, the **evidence** (the file and line, or the package, its version and the advisory) and the **fix**.

## What stops the deploy {#what-stops}

A **critical** advisory or a **secret** stops the run: on the default branch nothing is released, and the run fails with the reason (`not deployed: the security review stops it: …`); on any other branch the run fails the same way, so the problem is seen before it is merged. Every other finding only warns, and the run goes on.

## Letting a finding through {#letting-through}

A person who may merge can let a stopping finding through from the run's page (**Let it through**), saying why; on a deploy run, only an administrator of the app can. The pass is recorded with who gave it, when and why, like a [retention](renovate.md#holding-back), and it is for that finding in that app: the same secret or advisory in later runs passes too, until someone **lifts** the pass on the app's page. Once nothing stops the run any more, rendimiento retries it, keeping the steps that passed, and the deploy goes on.

A setting that is insecure on purpose can say so in the code instead, the way linters are told: `//nolint:gosec // why` (or `#nosec G402 -- why`, `# nosec B501 -- why`) on the same line. The review does not warn about that line, because the reason is in the code, where whoever reviews the change reads it; a mark with no reason after it does not count. This only quiets warnings about insecure settings: a secret or an advisory is let through only by a person, as above.

The rules about cookies also skip a sentence that names a setting (`A cookie with SameSite=None`, `SameSite=None sends…`): a word right before or after it, with a space between, is text about cookies, not a cookie.

## Where it shows {#where-it-shows}

- **The run's page:** the review of that run, what stopped it, the findings with their evidence and fix, and what was and was not reviewed.
- **The app's page:** the latest review of the default branch and the live passes, with **Lift**.
- **The bell:** an app whose latest default-branch run is stopped by the review.
- **Agents:** `ejecucion_leer` gives the run's review (`seguridad`), and `app_estado` the latest one of the default branch with its run.

Findings that one change fixes are one line, the worst first: the twenty advisories of a package are «Update tar to 8.0.2: it fixes the 22». What stops the deploy comes first and apart; what a person let through is folded at the end. The buttons above keep only one severity, and each line opens to its detail.

Each line offers **Send an agent to fix it**, one encargo for all it holds, with what it would cost priced as the [estimator](ai.md) prices an encargo; it opens an encargo with the findings' evidence, never the secret's value.

## With the app running {#running-copy}

When a branch's checks run [en seco against a copy of it](../future/previews.md#en-seco) (its pull request's copy, or a short copy made for them), the review also looks at that copy once it runs the commit, from outside, as anyone on the internet would see it. It only reads: every request is a `GET` or an `OPTIONS`, it goes to the copy's own address or its service inside the cluster, never to production, and nothing is written or deleted. It looks at:

- **Security headers:** the ones the platform puts at the app's address (when the ingress lets them through, `ENCABEZADOS_INGRESS=1`) and the app's own. An app that sends none of its own still shows the platform's; one missing is a medium finding.
- **TLS:** the version and certificate the address answers with, an old TLS version (1.0 or 1.1) accepted, a certificate about to expire, and whether plain HTTP is sent to HTTPS. A copy whose certificate is still being issued says so under **Not looked at**, not as a finding.
- **What answers without signing in:** `/.env`, `.git`, a debugger's console (`/console`, `/debug`), Go's `pprof` and `expvar`, Spring's actuator, `/metrics` at the address, Apache's server status, `phpinfo()`, folder listings, the API's documentation, admin pages that ask for no password, and the routes the app's code puts behind a sign-in (`@login_required`, `requireAuth`, `[Authorize]`…). Before that it asks for a page that cannot exist, so an app that answers every path with the same page (a single-page app) gives no finding.
- **Cookies** the copy really sets, without `Secure`, `HttpOnly` or `SameSite` (the cookie's name, never its value), **errors** that show a stack trace or the server's version, and **CORS** on the real answers: an origin echoed back with credentials.

Each finding has its OWASP category, severity, reason and fix, like the others, and its evidence is the request and what came back, with no secret: an open `.env` shows how many variables it has and their names, never their values. An open `.env` or a debugger's console is **critical**: the copy fails, so the branch is not merged by itself (the GitHub check waits, as when a check fails en seco), and the run's page shows it under **The security review of the running copy stops this branch**. A person who may merge lets it through there, saying why, with a pass like any other; once nothing stops it, the copy passes and the check turns green. Everything else only warns.

It shows on the run's page, under the copy's checks, and agents read it in the run (`dry.copy.seguridad` in `ejecucion_leer`).

## Nothing external {#nothing-external}

The advisories come from OSV. In the mode [«nothing external»](../environment/sin-nada-externo.md) they come from the [mirror of OSV at home](../environment/espejo-osv.md), and each finding says the date of the dump it was checked against; an ecosystem with no dump, or `OSV_URL=off`, is not reviewed, and the review says so under **Not looked at**; the rest of the review still runs. `OSV_URL` can also point at a mirror of OSV of your own inside. When the code itself cannot be read, the review says so and does not stop the run.
