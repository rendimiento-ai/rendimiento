# Renovate

[Renovate](https://docs.renovatebot.com) keeps dependencies up to date: it finds updates (npm, pip, Go modules, Maven, Docker base images, Helm chart versions in Ansible…) and opens a pull request for each. rendimiento runs it as a **built-in add-on** (`internal/renovate`).

## How it runs

- On a **schedule** (cron, in UTC; default `0 5 * * *`) or with **Run now**.
- Each run is a pod in the isolated build namespace, with a **fresh GitHub App token** valid for an hour. There is no personal token to expire or leak.
- Commits and PRs come from the App's bot (`<app-name>[bot]`) and are signed through GitHub's API (verified commits).
- It covers every app whose **Dependency updates** switch is on (on the app's page or the Add-ons page), plus **other repositories** listed in the settings (e.g. `example/infra`).
- Its **config** (`config.js`) is edited on the Add-ons page; rendimiento sets the token, repositories and identity itself.
- Each run records, per repository, the result, PRs opened, PRs merged and errors, plus a readable log. The log level can be set to *debug* to see why something happened.

## The loop with CI

```mermaid
flowchart LR
    R[Renovate run] -- "opens renovate/* branch + PR" --> GH[GitHub]
    GH -- push webhook --> CI[rendimiento builds the branch]
    CI -- check ✓ --> GH
    R2[next Renovate run] -- "auto-merge patch/minor<br/>when checks passed" --> GH
    GH -- push to main --> Deploy[rendimiento deploys]
```

The current configuration auto-merges **patch and minor** updates once rendimiento's checks pass, except **Docker minor/major** tags (a new language runtime can break builds) and **SQLAlchemy minor/major** (2.1 changed the default Postgres driver). Major updates always wait for you. Repositories without a rendimiento app (like `main_configs`) have no build check. An update to a folder no step builds or tests (a `mobile/` app with no step of its own) gets an *Action required* check instead of a green one, so Renovate leaves it for a person: see [What no step tests](builds.md#what-no-step-tests).

An update to a base image whose new version is not published for your cluster's architecture yet waits for it and runs again by itself: see [A base image not published for your cluster yet](builds.md#base-image-architecture).

!!! warning "A passing build is not a passing app"
    For apps without tests, the check only proves the image builds. An update can still break at runtime, as SQLAlchemy 2.1 would have for wellness. Add tests, or exclude risky packages from auto-merge in the config.

## Tested running {#tested-running}

A build that passes can still fail to start: the update builds, its tests pass, and the release crashes once it runs with production's setup (an OpenTelemetry the platform injects, say). So, in an app with [previews](../future/previews.md), every dependency update (a Renovate branch, a Dependabot branch) is **tested running** on a short copy of itself before it is merged, even when the app declares no checks with `dryRun`. The run waits for it, in this order:

1. **Built and tested:** the run's steps, as for any branch.
2. **Same as production:** the copy carries what production's pods carry: observe's injection, the app's variables (the `-preview` variant of each secret) and a database of its own, never production's. A copy is a new environment, like an app's first release, so pre-deploy tasks do not run there: an app that migrates when it starts migrates its copy too.
3. **Came up and ready:** every pod of the copy runs the commit and is ready, within the rollout's time limit; then the copy passes the same checks as a release's verification, for a minute, at its addresses inside the cluster (its public address may still be waiting for its certificate).
4. **After-deploy tests:** the app's own tests (they always point at the copy) and its post-deploy tasks, except one with `service:` and one whose command or variables name one of the app's domains, which would reach production. Those without `dryRun` only warn: they were not written for a copy, whose database starts empty. Mark one `dryRun: true` to have it block the update.

When the copy does not come up, or fails its checks, rendimiento keeps what its pods showed (their state, their last lines and the events), deletes the copy, and the GitHub check concludes **Action required**: Renovate's automerge waits, and rendimiento does not merge it by itself. One that could not be tested at all (no room for the copy at `previews.max`) is treated the same way. A person can still merge it with **Merge anyway** on the run's page, which is noted in the Ruta. The run's page and the update's report in [Up to date](al-dia.md) show the four boxes as the band **Tested running**.

Each update also gets a report on the app's Roads tab: what would fail, what would change and how much, and a button that has an agent adapt the app to it. See [Putting an app up to date](al-dia.md).

## Holding an update back {#holding-back}

Some updates are not worth taking yet: pandas 3 drops an API the app uses, and adapting it costs more than it brings today. Reverting the update on the default branch, or pinning the old version there, does not last: Renovate proposes it again, and the next agent does not know why it was pinned. Instead, the app **holds it back** with a *retention*:

- **What:** the dependency, as Renovate names it, and the versions Renovate may still propose (`allowedVersions`, such as `<3`), with the version held back if there is one.
- **The decision:** *wait* (it is taken later) or *not taken*.
- **Why, and the evidence:** what it breaks or what it would cost, the log line and the run that show it.
- **Who decided, and when it is looked at again:** when a security advisory touches the version kept (the default), on a date, or when a version says it fixes the reason.

A person who may merge holds an update back from the app's **Roads** tab (**Held back**), and an agent with `retencion_dejar`; `app_estado` shows the live retentions to every agent, so it reads them before reverting or pinning anything. Each retention becomes a Renovate rule in the app's configuration (`renovate.json`, or the first of Renovate's configuration files the repository has): rendimiento opens a branch `retencion/<n>-<dependency>` that adds a `packageRules` entry with the dependency and its `allowedVersions`, and gives its link; the person merges it. Each branch writes every live retention of the app, so merging the newest one is enough. The person's own rules stay as they were: rendimiento only touches the rules whose `description` starts with `rendimiento: retención #`. A configuration in JSON5, or with comments, is not rewritten: rendimiento keeps the retention and gives the rule to add by hand.

**Lift** (on the tab, or `retencion_levantar` for an agent) takes it out the same way, with a branch `retencion/levantar-<n>-<dependency>` and the reason it was lifted; when the rule never reached the default branch there is nothing to take out, and rendimiento says to close the branch that would have added it. Lifted retentions stay listed for 30 days, with who lifted them and why.

The encargos that fix a failed dependency update (the diagnostician's, and those [Up to date](al-dia.md) opens) ask for this too: fix it on the update's branch, or hold it back with its reason, never a bare revert or pin on the default branch.

## rendimiento's own repository {#own-repository}

rendimiento's repository has its own `renovate.json`, stricter than the shared configuration, because a merge there makes a release of the platform:

- **A few at a time:** at most 3 open branches, and 1 new one an hour.
- **Nothing merges by itself:** a person merges each, and the platform updates only from Environment → Updates.
- **Major updates wait** for a yes on the Dependency Dashboard (an issue Renovate keeps in the repository).
- **Grouped:** Go modules in one branch, the web's npm packages in another.
- **The OpenTelemetry agents** that `observe` injects (`DefaultAgents` in `internal/render/observe.go`) are followed by a pattern of their own; a test checks that it finds every one.

It runs once the app's **Dependency updates** switch is on.

## Required GitHub App permissions

Renovate's first request for each repository reads its issues (the Dependency Dashboard), so the App needs **Issues: Read and write** and **Commit statuses: Read-only** in addition to contents, pull requests and checks. The Add-ons page lists anything missing and links to where to grant it; runs do not start until the installation has accepted it.

With only read access to commit statuses, rendimiento tells Renovate not to set its own (`renovate/artifacts`, `renovate/stability-days`, `renovate/merge-confidence`, `renovate/config-validation`): setting one fails, and Renovate then abandons the whole repository as `repository-changed`. rendimiento's own checks are what gate a merge. An installation granted **Commit statuses: Read and write** keeps Renovate's statuses.

## GitLab and Bitbucket {#gitlab-and-bitbucket}

Apps on [GitLab](gitlab.md), [Bitbucket](bitbucket.md) or [Forgejo](forgejo.md) with the switch on are covered too: each connection gets a pod of its own, with `platform` set to `gitlab` (and the GitLab's API as `endpoint`), `bitbucket`, or `gitea` (and the Forgejo's API as `endpoint`), and the connection's OAuth token, refreshed first when it would not last the run. Renovate commits with git and opens merge requests (pull requests on Bitbucket) as the account that authorized the connection; rendimiento builds and checks them like any other branch, and runs the app's [declared fixes](fixes.md) on them the same way. **Other repositories** in the settings are GitHub's.

## Lockfiles

When Renovate changes a dependency it also regenerates the lockfile beside it (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `poetry.lock`, `go.sum`…): the Renovate image installs the right tool (node and npm, Python and Poetry…) inside the pod as it needs it and runs it there. For that the pod needs nothing more than the build namespace already allows: the internet (the package registries and the tools' downloads) and a writable `/tmp`.

If the tool fails (a peer-dependency conflict, a version that does not exist, a private registry the pod cannot reach), Renovate still opens the pull request with only the manifest changed, and comments the tool's error on it under *Artifact update problem*. The app's build then fails on the stale lockfile (`npm ci`: *lock file … does not satisfy …*). rendimiento keeps each such error:

- in the run's results, per repository (`artifactErrors`: branch, file and the tool's error lines), shown under the run on the Add-ons page and on the app's page;
- on the **Problems** page, as *Renovate could not update a lockfile*, with the app, repository, branch and file.

Fix the cause in the app's repository, then tick the rebase/retry box in the pull request (or in the Dependency Dashboard): Renovate does not retry a branch's lockfile by itself until the manifest needs another change.

**With a declared fix, rendimiento regenerates it itself.** When a Renovate branch's run fails on a stale lockfile and the app declares a [recipe](fixes.md#recipes) whose folder holds the failed step's (`fixes:` in the default branch's `rendimiento.yaml`), rendimiento runs the recipe on the branch and commits the lockfile there; the new run decides. It tries once a commit, never on a commit a fix made (so it cannot loop), and only with recipes, never with a command of the app's own. A branch counts as Renovate's when it is named `renovate/…` and its pull request, if it has one, was opened by a bot from the repository itself. Renovate may then see someone else's commit on its branch and stop rebasing it, as it does for any edited branch; tick the rebase box when you want Renovate's own version back.

## Branches left by an earlier Renovate

Renovate only touches branches its own identity created. Branches from an earlier setup (a personal token) look *edited by someone else*: they are skipped **and** still count toward the limit on open branches, which can stop all new PRs. Delete them (their commits can be restored from their SHAs), or add `ignorePrAuthor: true` and `gitIgnoredAuthors: [<old author email>]` to the config to adopt them.
