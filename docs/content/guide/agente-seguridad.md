# The security agent {#security-agent}

The [security review](seguridad.md) reads each run; the security agent looks the other way round. Every few hours it reads the vulnerability advisories ([OSV](https://osv.dev), or the [mirror](../environment/espejo-osv.md) when there is one) and crosses each new one with what every app runs. When one affects several apps, a person sees them all at once, with the total cost of fixing them, and one button sends an agent to fix each app on its own branch. Deploying stays with a person: **Deploy to all now** integrates and deploys every app whose branch passed, and no agent can press it.

## What it crosses {#what-it-crosses}

Each time the default branch of an app runs, the review keeps what the app runs, read from the same files:

- **Dependencies:** every version in its lockfiles and manifests (`package-lock.json`, `requirements*.txt`, `poetry.lock`, `go.mod`, `Cargo.lock`…).
- **Base image and runtime:** each `FROM` of the Dockerfile and each image of `rendimiento.yaml` (`eclipse-temurin:10-jre` is Java 10, `postgres:12-alpine` is PostgreSQL 12), and the version the repository names (`go.mod`, `.python-version`, `.nvmrc`, an exact `engines.node`).

The agent asks OSV about the dependencies in one batch, groups what comes back by advisory and package, and marks each app that runs an affected version. An advisory that no app runs any more (the fix was merged and the default branch ran again) closes by itself.

## Agents may suggest one {#suggesting}

Any agent with a cargo may suggest an update with the MCP tool `seguridad_sugerir`: which package (or runtime, with the ecosystem `runtime`: `java`, `python`, `node`…), which versions are affected (`10` is 10 and its patches; `<2.17.1`, `>=1.4,<1.4.9`), what to update to, in which apps, why and how urgently. It is a suggestion, not an order: the platform crosses it with what each app runs, so only the apps that really run Java 10 are marked, whatever the suggestion names. Each app the agent names needs its permission to see the platform; with none named, every app that runs it is marked, and the agent learns only how many.

## The single option {#the-option}

An advisory that affects apps shows in the day-to-day with one option, on the **Waits for your review** card of the home page and in the bell:

> Send an agent to fix the 2 affected apps, total cost ~$0.42

The cost is the estimator's price for each fix (a runtime is a harder change than a package) times the apps. The [security page](#the-page) shows the advisory's apps, versions and files.

## Security goes first {#first}

**Send an agent** opens one encargo per affected app, each on its own branch, with the advisory, the version the app runs, the file it is in and what to update to. These encargos go first in the coding agent's queue, ahead of anything waiting, and skip the waits of [Putting an app up to date](al-dia.md) (its hours and its capacity); where Al día is set to keep the work on your own computer, they go to it the same way.

**A retention does not hide a vulnerability.** When an app [holds the package back](renovate.md#holding-back), the app is still marked, the page says which retention holds it, and the encargo tells the agent to update past the retention and say so in its delivery.

## What each app shows {#states}

Each affected app shows where its fix stands:

| State | What it means |
| --- | --- |
| affected | nothing sent yet |
| an agent is fixing it | its encargo is open |
| ready to deploy | the agent delivered and its branch's run passed |
| deploying | a person pressed **Deploy to all now**: its release is going out |
| deployed | its release passed its verification |
| failed → with another agent | its branch failed, the agent gave it back, or its release failed its verification: another agent took it, with what the first tried and why it failed |
| failed: a person looks at it | three agents tried and none passed; a notice says so |

## Deploy to all now {#deploy-all}

When apps are ready, the security page offers **Deploy to all now**: it integrates every ready branch at once, each through the same merge rendimiento makes when [merging by itself](builds.md#merging-by-itself) (an app has to have it turned on), and each app's release goes out and is verified as always. The button belongs to a person's session; no MCP tool does it, and an agent's key gets `401`. Sending agents and deploying need a person who may merge every affected app.

An app whose release fails its verification passes to another agent on its own, as above, with the failed run as the place to start.

## The page {#the-page}

**Security** (`/seguridad`, in The plaza) lists what to update, the worst first: one line per package, because twenty advisories of one package are usually one update. The line says the version that fixes them all, in which apps, and how many they are; you can keep only one severity or one app. Open it, and one button sends a single agent for that update, for the advisory whose version covers the others; the rest close by themselves once the default branch runs with it. Below it is each advisory, with its severity, the package and the affected versions, its identifier and aliases, the version that fixes it, its apps with their states, and the buttons. An administrator can set an advisory aside saying why it does not apply (**It does not apply**); the reason is kept with who and when. **Show the last 30 days'** adds the closed ones.
