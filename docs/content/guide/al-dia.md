# Putting an app up to date (each dependency update, read) {#putting-an-app-up-to-date}

[Renovate](renovate.md) (or Dependabot) opens a pull request for each new version of a dependency. A small one passes and is merged; one that changes a lot fails, or passes while something the tests do not cover breaks, and waits until someone looks. rendimiento reads each one first, says what it asks of the app, and, when you say yes, has an agent adapt the app to the new version on the same branch.

## The report {#the-report}

When a run of a dependency update's pull request ends (a `renovate/` or `dependabot/` branch, or a `dependencies` label), the agents write its report with the organization's model (the local one first). They read the pull request's text, which carries the release notes, and, when the run failed, its failed steps, the end of their logs and the files changed. The report says:

- **What would fail**: the breaking changes in the notes that touch what the app likely uses, and the run's failures.
- **What would change**: the files, with about how many lines added and taken out.
- **Risk and cost**: low, medium or high, and what putting it up to date would cost with the platform's AI, priced as the [estimator](ai.md) prices an encargo.

When the run passed and the notes ask nothing of the app, it says **No changes**, and the pull request can be merged as it is. The reports show on the app's **Caminos** tab, above its live copies, the latest of each update. A run made by the work on an update (its encargo's) gets no new report: the encargo answers for it.

## The analysis and the decision {#the-analysis}

Besides the notes and the run, the report weighs:

- **What the lockfiles change:** each dependency whose version moves (`package-lock.json`, `package.json`, `requirements*.txt`, `poetry.lock`, `uv.lock`, `Pipfile.lock`, `go.mod`, `Cargo.lock`), the app's own first and then the dependencies of dependencies, from where the branch left the default one.
- **Security advisories:** what [OSV](https://osv.dev) knows of the version kept and of the new one, for the app's own dependencies that move. In the mode [«nothing external»](../environment/sin-nada-externo.md) they come from the [mirror of OSV at home](../environment/espejo-osv.md), and each says the date of its dump; an ecosystem with no dump, or `OSV_URL=off`, is not looked at, and the report says so.
- **What the copy showed:** when the update was [tested running](renovate.md#tested-running), whether the copy came up, passed its checks, and what its pods showed when it did not.
- **Whether it breaks the API** the app uses.

It ends with a **decision and its reason**: **take it** (the app is adapted on the update's own branch, never with a pin on the default branch), **wait** (it is taken later), or **do not take it**. Security comes first: when the version kept has advisories, taking it is preferred even if it costs; when the new one brings some, it is not taken. Then how big the change is, what it brings, and what adapting the app would cost. **Put the app up to date** starts by itself only on an update the report says to take.

With wait or do not take it, the report proposes a [retention](renovate.md#holding-back) (the dependency, the versions Renovate may still propose, the version held back): **Hold it back** keeps it with the report's reason and opens the branch with its Renovate rule.

When a new version of something held comes, the report reads the retention first and says whether this version fixes its reason. If it does, the report says so with **Lift the retention**, whose branch lets Renovate propose it again once merged; if not, the report stays quiet, folded on the tab as **Held back**.

**A pin without a reason.** A person's branch that lowers a dependency of the app's own manifests, or turns its range into one exact version, with no retention for it, is marked on its run's page: **Why is this version pinned?**, with a button to hold it back with its reason instead. Agents see the same in `ejecucion_leer` (`fijadas`).

## Putting it up to date {#putting-it-up-to-date}

**Put the app up to date** (for whoever may merge in the app) opens an encargo on the update's run, so it is worked on the same branch, never another nor the default branch, with the report in its detail. If that branch already has an open encargo (the diagnostician's, say), the report is added to it instead. Then it goes to whoever the organization chose:

- **The platform's coding agent** (by default): it is sent to it, as **Do it now** does. While the coding agent is off (AI page) it waits, and the tab says so.
- **Your own agent**: the encargo is for your Claude, in the Ruta's queue.

The agent adapts the app, tests it with the branch's run and delivers it; you merge it, as always (or rendimiento does, in an app that merges by itself). The report then says what became of its encargo: waiting, being worked on, delivered, done.

Once the agent commits on the branch, Renovate sees someone else's commit and stops rebasing and updating it, as it does for any edited branch (and for a [lockfile fix](renovate.md#lockfiles)): it never writes over the agent's work, and a newer version for that branch waits until this one is merged or closed. Ticking the pull request's rebase box gives the branch back to Renovate, and drops the agent's changes.

## The choices {#the-choices}

On the AI page, the **Put up to date** card (an administrator changes it):

| Choice | What it does |
|---|---|
| On or off | Off, no reports are written. On by default. |
| Who does it | The platform's coding agent (default), or your own agent. |
| When | **With every update** (default), or **only when its run fails**. «Every» reads the ones that pass too: a test that does not exist cannot fail. |
| Without asking | **Always ask me** (default), or **by itself when the risk is low and it costs at most** an amount (25 cents at first, up to $5): such a report opens its encargo at once. |

The work is the coding agent's, with [its permissions](ai.md); the report reads runs and logs with the diagnostician's *See runs, step logs and slow requests*. Neither ever merges.

## In the code {#in-the-code}

| What | Where |
|---|---|
| Asking for a report when a run ends | `internal/platform/al_dia.go` |
| Writing it, and opening the encargo | `internal/agentes/al_dia.go` |
| The reports and the choices | `internal/store/al_dia.go`, migration `0071_al_dia.sql` |
| `GET /api/apps/{app}/al-dia`, `POST …/al-dia/{id}/poner`, `GET`/`PUT /api/ia/al-dia` | `internal/api/al_dia.go` |
| The Caminos tab's reports and the AI page's card | `web/src/components/al-dia.tsx` |
