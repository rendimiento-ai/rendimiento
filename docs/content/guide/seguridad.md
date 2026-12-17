# The security review of each run {#security-review}

Every run of every app has its code read for security problems before anything is released: the dependencies with known vulnerabilities, the base image and its runtime, secrets written in the code, insecure settings in the code and in `rendimiento.yaml`, and the configuration rendimiento renders from it. Each finding says what it is, how serious, why it matters, where it is and how to fix it. A critical vulnerability or a secret stops the deploy until it is fixed or a person lets it through, saying why; everything else only warns.

## What it reads {#what-it-reads}

The review reads the files of the run's commit (binaries and files over 8 MB are skipped):

- **Dependencies:** every version in the app's lockfiles and manifests (`package-lock.json`, `package.json`, `requirements*.txt`, `poetry.lock`, `uv.lock`, `Pipfile.lock`, `go.mod`, `Cargo.lock`), asked of [OSV](https://osv.dev) in one batch. An advisory with no severity counts as medium.
- **Base image and runtime:** each `FROM` of the Dockerfile, and the runtime version the repository names (the image's tag, `go.mod`, `.python-version`, `.nvmrc`). An image with no tag or with `:latest`, and a runtime past its end of life (Python, Node, Go, Ruby…), are findings.
- **Secrets:** tokens with a known shape (cloud keys, GitHub, Slack, Stripe, private keys…) and long random-looking values assigned to names like `password`, `secret`, `token` or `api_key`. A value that says it is a placeholder (`example`, `changeme`, `${VAR}`…) is not one, nor one made up by hand (eight letters or digits in a row, like `abcdefgh` or `23456789`, which a generated secret practically never has), nor code where the language would quote a value (`token: map[…]{}` in Go, Python, JavaScript…; in `.env` and YAML an unquoted value still counts), and neither is a line that says `example` in a test file (`_test`, `test_`, `.spec.`, `.test.`, or under `test/`, `tests/`, `testdata/`, `fixtures/`). **A secret is never shown in full:** the finding gives its file, line and the first and last characters.
- **Insecure configuration in the code:** cookies without `Secure` or `HttpOnly`, `SameSite=None`, debugging left on, TLS certificates not checked, and CORS open to every origin with credentials.
- **The configuration rendimiento renders:** from `rendimiento.yaml`, HTTPS not enforced on an ingress, CORS open with credentials, debugging turned on in `env`, and a secret written in `env` rather than loaded with `secretEnv`.

The security headers each ingress sends (Seguridad 1) are not reviewed yet: they join the review once that work is on the default branch.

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

Each finding offers **Send an agent to fix it**, with what it would cost priced as the [estimator](ai.md) prices an encargo; it opens an encargo with the finding's evidence, never the secret's value.

## Nothing external {#nothing-external}

The advisories come from OSV. In the mode [«nothing external»](../environment/sin-nada-externo.md) with no mirror, or with `OSV_URL=off`, the dependencies are not reviewed, and the review says so under **Not looked at**; the rest of the review still runs. `OSV_URL` can point at a mirror of OSV inside. When the code itself cannot be read, the review says so and does not stop the run.
