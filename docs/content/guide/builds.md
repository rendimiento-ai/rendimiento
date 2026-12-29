# Builds and tests

## What triggers a build

| Event | Builds | Deploys | GitHub check |
|---|---|---|---|
| push to the default branch | changed services (see below) | yes, if everything succeeds | yes |
| push to any other branch (including PR branches and Renovate's) | every service | no | yes, shown on the PR |
| a new branch at a commit the default branch already ran (an agent's branch for an [encargo](agents.md), before its first commit) | nothing: that commit's check is already there | — | — |
| push to another branch whose last commit says `[skip ci]`, `[ci skip]` or `[no ci]` (the unfinished work an agent leaves when it gives an encargo back) | nothing | — | — |
| **Build now** button (default branch) | every service | yes | yes |
| **▾ Test a branch**, beside it: one that ran lately, or any by name | every service | no | yes |
| pull request from a fork | nothing | — | — |

## Merging by itself {#merging-by-itself}

An app can merge its own pull requests: **Settings → Merging** (an administrator sets it; a person merges them until then). It has two ways of taking your yes:

- **rendimiento merges what a person approves here** (the one to start with). The yes is given in rendimiento, by a collaborator or an administrator: **Merge this branch** on the run's page, or accepting the [encargo](agents.md) whose links name the branch (`…/pull/new/<branch>`). rendimiento opens the pull request if the branch has none, with the commit's first line as its title and `cambios/<branch>.md` as its text. A run still going can be approved: it is merged when it passes. A pull request someone opened in GitHub is tested and waits for that yes.
- **rendimiento merges any open pull request.** Opening it is the yes, whoever opens it: anyone who can push a branch to the repository can have it merged. A draft waits until it is marked ready, and a dependency update that Renovate or Dependabot left open still waits for a person's yes (they merge by themselves what their rules allow).

Either way:

- What is merged is the commit that was tested and approved: if someone pushes in between, the new commit waits for its own run, and its own yes. The merge is a push to the default branch, so the deploy follows as always. rendimiento then deletes the merged branch.
- A pull request from a fork is never merged by rendimiento.
- In a repository with several apps, the commit must pass in every one that ran it.
- What GitHub asks of the pull request still holds: when a rule of the branch wants a review or a check, the run says it waits for that, and merges when it is given.
- **A conflict where both sides only added lines is joined by rendimiento.** Two branches that each add a line after the same one (a page to the book's menu, a phrase to the translations) conflict for git, though nothing needs deciding. rendimiento merges the default branch into the branch with a three-way merge: when, in every file both changed, the two sides only added lines at the same places, it keeps both (the default branch's first), commits the merge on the branch through GitHub, and tests it. The run says which files it joined. The yes given to the branch carries over to that commit, since it holds nothing new: it is merged when it passes. If anything else conflicts (a line both changed, a file one deleted and the other changed), nothing is committed.
- **Any other conflict is never merged.** The run names the files, and its page offers **Ask an agent to resolve it**: that makes an [encargo](agents.md), estimated like any other: a simple one goes to the platform's [coding agent](agents.md#the-coding-agent), which merges without git (`merge_default_branch`), by itself in the mode *what rendimiento opens, if cheap*; a hard one to your own agent. The new commit runs, and is merged if it passes.

### Testing on top of the default branch first {#integration-queue}

Two branches can each pass alone and break a test once both are in: one changes a test's golden file, the other a test that still expects the old one. Only running the tests on the default branch with both merged shows it. Under **Settings → Merging**, an app that merges by itself can ask for its **integration queue**: *Test each one on top of the default branch before merging it* (GitHub only, for now).

With it on, what rendimiento would merge does not go in at once:

- The pull request enters the app's queue at the commit that was approved, in the order of the yeses. Several approved at the same time go in the order the [suggested order](agents.md) of ready encargos gives.
- For the first in the queue, rendimiento merges the default branch with it on a temporary branch (`rendimiento-integracion/…`, deleted afterwards) and runs the app's steps on that commit. Nothing is deployed from it. No branch has to bring the default branch in to enter: the queue makes the merge, and while a branch is in it nobody is asked to update it.
- If they pass and the default branch is still the commit they ran on, the pull request is merged at the approved commit, as above. If the default branch moved meanwhile, the candidate is made again on top of it and tested again.
- If they fail, the pull request leaves the queue and is not merged; the branch's run says *passed alone, but its tests failed on top of the default branch*, with the steps and the candidate's run. The agent of the encargo that delivered the branch gets a comment on it, as **Ask it to update it** leaves: bring the default branch in, fix what breaks, and run its tests again. Its new commit needs a person's yes again to enter the queue.
- If the pull request no longer merges with the default branch, which moved while it waited, rendimiento tries to resolve the conflict; see [When one conflicts](#queue-conflicts).
- The run's page, the encargo's row and **Deliveries → Open branches** say where each one stands: *In the queue, turn 2*, tested now with which pull requests ahead, passed and waiting for them, or out of the queue and why.

**Several at once.** **How many are tested at once** (3 unless changed, from 1 to 5) lets the queue bet that the ones ahead pass: the second is tested on top of the default branch *and* the first, the third on top of both. They still go in one by one, in order, and the default branch only moves to files a run passed:

- When the first passes and goes in, the default branch has the very files the second was tested on (rendimiento compares the commits' trees), so its test holds and it goes in too.
- When one fails with others still ahead of it, the ones behind are tested again without it, and their old runs are stopped. The one that failed is decided once those ahead are in or out: if they went in, it leaves the queue; if one of them left, it is tested again without it.
- One that conflicts with a pull request ahead of it, not with the default branch, waits for it, and the ones behind go on.
- If the default branch moves some other way, the queue is made again on top of it. If it moved to the same files (someone merged the first one by hand), nothing is tested again.

The number is a ceiling. The queue never prepares more candidates than **Runs of one app at once** allows ([Capacity](../environment/deploy.md#capacity); 2 unless changed), so raise it to have three in CI. While any step has waited over a minute for a node, only the first is prepared; the ones already running go on. A candidate costs a run, and one that is made again costs another: an app whose approved branches often fail together spends less with **Only the first**, one at a time.

The default branch only gets what passed on top of it. The check that it has not moved is made just before asking GitHub to merge: a push to the default branch in the second between the two is not tested together, and the default branch's own run tests it as always.

#### When one conflicts {#queue-conflicts}

When a pull request no longer merges with the default branch, rendimiento tries, in order and file by file:

1. **Added lines.** If both sides only added lines at the same places, it keeps both, as in any app that merges by itself (above).
2. **Syntax.** If that is not enough, it merges the file by reading its syntax, with [Mergiraf](https://mergiraf.org): two new keys in the same Go map, whose values gofmt aligned again; two names added to one import. It is tried on Go, TypeScript, JavaScript, JSON, CSS, Markdown and YAML. The result is taken only if every line comes from one of the two sides (spaces and the comma at the end do not count) and none that both have is missing; a Go file is left as gofmt leaves it. A list written on one line is left to a person, because its order may matter.
3. **An agent.** If anything still conflicts, nothing is committed: the pull request leaves the queue and the conflict goes to an encargo with the branch and the files. It is the branch's open encargo when it has one, or a new one worked on that same branch. It is estimated and routed as any other: the platform's coding agent takes it only if the AI page lets it. Dependency updates are left to their tool, which makes its branch again.

What rendimiento resolves stays on the branch as a merge commit that says which method resolved which files. It is tested whole on the branch, keeps the yes it had because it brings nothing new, and when it passes it goes back to the end of the queue, to be tested on top of the default branch. What an agent resolves needs a person's yes again. The others go on meanwhile. A pull request that conflicts with one ahead of it only waits: there is nothing to resolve yet, since the one ahead may not go in.

### Opening them by itself {#opening-by-itself}

**Settings → Merging → Open the pull request of each branch that passes** (off until an administrator turns it on) has rendimiento open the pull request of a branch when its run passes, with the same title and text as [Just open the pull request](#just-opening-the-pull-request). It never merges it: that is still your yes. Where the app has [`previews:`](../future/previews.md), its copy starts right away.

It opens one per branch, once. If you close it, or the branch had one before, it is not opened again, even if the branch changes; open it by hand if you want it back. Dependency updates are left to their own tool, and an app that merges any open pull request gets none, because opening it would merge it. If the forja refuses, the run still passes and **Roads** offers the button.

### Just opening the pull request {#just-opening-the-pull-request}

Beside **Merge this branch**, the run's page offers **Just open the pull request** (on GitLab, the merge request). It opens the branch's pull request into the default branch with the same title and text (the commit's first line and `cambios/<branch>.md`), and nothing more: nobody's yes is written, and nothing is merged. If the branch already has one open, the page says so and links to it. Where the app has [`previews:`](../future/previews.md), opening it is what gives the branch its live copy, as for any pull request, so you can try it before deciding. It is shown wherever **Merge this branch** is, also on a run that *Passed, with a warning*, and taken by the same people (a collaborator or an administrator); an agent's key cannot press it. In an app that merges any open pull request, opening one is the yes, so it is offered only on a run that waits for a person anyway (what no step tests, a check that failed en seco).

### What no step tests {#what-no-step-tests}

A run that passed vouches only for what its steps read. When a branch also changes a folder no step builds or tests (a `mobile/` app beside services in `api/` and `web/`, say), its run still passes, but:

- rendimiento does **not** merge it by itself: an open pull request is not the yes for it, only a person's **Merge this branch** (or an accepted encargo) is.
- Its GitHub check concludes **Action required** instead of success, titled *No step builds or tests `mobile/`: a person must merge this*. Tools that wait for green checks wait too: Renovate does not automerge it, nor does GitHub when the branch's rules require the check.
- The run's page names those paths. A person's yes there turns the check green and merges it.

The same holds for a branch whose checks failed [en seco](tasks.md#dry-runs-on-branches), against the published release or a copy of the branch: the button then says **Merge anyway**, and the yes is noted in the Ruta.

What counts as tested, on a branch's run: the folder of each built service, build and job, with its `watch` paths and its Dockerfile; and the folder and `watch` paths of each task with `when: always` (a task that runs only on deploys, or before or after one, tests no branch). A step whose folder is the root (`path: .`, or none for a service) reads the whole repository, so then everything is tested, root lockfiles included. `rendimiento.yaml` always counts, since the run reads it, and so do files no build reads: Markdown, licences, and the settings of git, editors and Renovate (`renovate.json`). To have a folder tested, give it a step:

```yaml
tasks:
  - name: mobile
    image: node:22
    path: mobile
    command: npm ci && npm test
    when: always
```

### Policies {#policies}

An app can write in `rendimiento.yaml` what goes out by itself and what waits for how many people: its [`policies`](spec.md#policies). With policies, rendimiento merges the branches of that app whatever **Settings → Merging** says, as they decide:

```yaml
policies:
  - name: renovate-patches
    when: { author: renovate, update: patch, copy: verified }
    release: auto
  - name: the-delicate-part
    when: { author: agent, files: ["**/migrations/**", "**/auth/**", "deploy/"] }
    people: 2
  - name: the-rest
    people: 1
```

- They are read from the **default branch**, never from the branch being merged: a branch cannot loosen the rules that judge it. A branch that changes `rendimiento.yaml` never goes out by itself; nor does one whose files GitHub did not list in full.
- The **first** policy whose `when` matches decides; when none does, one person's yes merges it, as before.
- `release: auto` merges it when its run passes (and tested all of the change, and passed en seco). `people: 2` waits for two **different** people's **Merge this branch**: the author's yes does not count (whoever opened the pull request, by their linked account), and an agent's never does.
- The run's page says which policy decided, who approved and how many are missing; the button then says **Add your yes**.
- Each release says what let it out: the branches it carries, with their policy and who approved. A commit that reached the default branch another way (merged on GitHub, pushed) is still deployed, but its release says **outside its policies**, a note goes to the app's libreta and the administrators get an email.

## Dockerfile or Railpack

| The service's folder has… | rendimiento uses… |
|---|---|
| a `Dockerfile` (or `build.dockerfile` points to one) | the Dockerfile, with `GIT_SHA` as a build argument |
| no Dockerfile | **Railpack**, which detects the language and builds from source |
| either, with `build.builder: dockerfile` or `railpack` | what you asked for |

Railpack is the quickest start; a Dockerfile gives smaller, hardened images and full control. [Details](../architecture/builds.md#railpack-no-dockerfile-needed). The first line of a build's log says which builder was used; the next says which BuildKit daemon.

## Tests

```yaml
test:
  image: python:3.12-slim
  command: pip install -r requirements.txt && pytest -q
```

The test runs in its own pod, in the service's folder of a fresh clone, at the same time as the build. A failure stops the build (*stopped: … failed*) and fails the run, nothing is released, and GitHub shows a red check. Test pods have the same network isolation as builds (the internet for dependencies, nothing inside the cluster).

A larger test suite can ask for more:

```yaml
test:
  image: golang:1.27
  command: go test ./...
  resources: { cpu: "1", memory: 2Gi, memoryLimit: 5Gi }   # or size: large
  timeout: 1800
  env: { CGO_ENABLED: "0" }
  postgres: true    # a throwaway database: DATABASE_URL
  cache: true       # /cache is kept between runs
```

- **Resources.** Without `size` or `resources`, a test requests 250m CPU and 256 MiB and may use up to 2 GiB; `size` and `resources` work as for services.
- **`postgres: true`** starts an empty PostgreSQL next to the tests, in the same pod; the tests start once it accepts connections, and it is gone when they end. Its address is in `DATABASE_URL` (`postgres://postgres:test@127.0.0.1:5432/test`).
- **`cache: true`** keeps a folder at `/cache` from one run to the next, so dependencies are not downloaded and compiled every time. Go, npm and pip are pointed there (`GOCACHE`, `GOMODCACHE`, `npm_config_cache`, `PIP_CACHE_DIR`, `XDG_CACHE_HOME`); other tools can use `/cache` themselves. There are two per app and test (the Environment page's **Caches of each test** changes how many), deleted with the app; a run takes the first that no other run's test is using, so the second is the one that fills when two runs go at once, even when both pick in the same second (a cache is set aside from when a run picks it until its test ends). Branch and pull request runs share it, so a cache only speeds tests up: never let a test trust what it finds there. The images that are deployed are built by BuildKit and never read it. The cache is [a folder on the disk of the node](../environment/deploy.md#cache-on-nodes) the test runs on: the test goes to the node that already has it when there is room, and to another when there is not. The step's log says which, and when the cache there was last used.

  With `TEST_CACHE_ON_NODES=false` each cache is a volume instead. With a node-local storage class the test runs on the node that keeps its cache; when that node has no room for three minutes, the cache is deleted and the test starts with an empty one on another node, instead of waiting. If the node is only busy (its CPU or memory taken by other runs' steps, which end in minutes, as when runs of several branches go at once), the test waits up to ten minutes more first, since starting cold costs more. And when other runs' tests are using every cache right then, the waiting test runs without one that once, rather than delete a cache in use. With a network storage class instead (Longhorn), the cache goes wherever the test runs and is never deleted for room; when other runs' tests have every cache, a test waits up to ten minutes for one of them to let go (a test with its cache takes minutes, one without many times longer), and only then goes without it. A Longhorn class with one replica suits it: a lost cache only costs one slow run.

## Images that are not services {#images-that-are-not-services}

`builds:` lists images the repository produces that no service of the app runs: an image other apps or tools use, or, in rendimiento's own repository, rendimiento itself. Each is tested and built like a service (same `path`, `watch`, `build` and `test` fields), and its digest is kept with the release, but nothing is deployed from it.

```yaml
builds:
  - name: platform
    path: .
    build: { dockerfile: Dockerfile }
    test: { image: golang:1.27, command: go test ./..., postgres: true, cache: true }
```

The image is pushed as `<registry>/<app>-<name>`; the run page shows `platform:test` and `platform:build`. [How rendimiento builds itself](../environment/deploy.md#rendimiento-builds-itself).

## Only what changed is rebuilt

On a push to the default branch, a service whose folder did not change since the last release keeps its image; its steps show *reused*. List extra folders it depends on with `watch:`:

```yaml
services:
  - name: api
    path: api
    watch: [shared]        # changes under shared/ also rebuild api
```

Everything is rebuilt when `rendimiento.yaml` changes, for manual runs, for services at the repository root, or when the comparison is uncertain. A folder is the same however it is written: `./api`, `api/` and `api` are all `api`.

**Tests run once for the same files.** A push to the default branch whose files are exactly those of a branch's run that passed in the last 7 days (a branch that was up to date, merged; an integration candidate) does not run its tests again: its test steps and the tasks a branch runs show *skipped*, naming the run that passed them. The builds, the tasks with `when: deploy` and the deploy go on as always. rendimiento asks the forja for the differences between the two commits both ways, and skips nothing unless both are empty; a run by hand runs everything.

## How long builds take

The first build of a service is the slowest: base images and dependencies are downloaded, and native packages (Python wheels, for example) may compile. After that, each image builds on the same BuildKit daemon every time and reuses its cache; a code-only change typically takes seconds to a couple of minutes. Several apps building at once use different nodes. A step may run up to 45 minutes (`STEP_TIMEOUT`), counted from when its command starts: waiting for a node with room and pulling its images have their own 45 minutes (`STEP_START_WAIT`); at most 4 run at once across the cluster (`MAX_PARALLEL_STEPS`).

### Waiting for a node {#waiting-for-a-node}

Open a run and select a waiting step. Above its log, compare its request with CPU and memory available after reservations on each node. A lightly used node can still have its CPU reserved. Check node settings, image architecture and disk space on intermittent nodes. Below 15% free disk, those nodes stop taking cached tests but can still build images.

After three minutes, each older step protects room on one compatible node. Other steps can use the remaining space. The scheduler considers where current builds will free enough room, then checks actual reservations again before starting anything.

### What each step uses {#what-each-step-uses}

Under an app's runs, **What its steps use** compares, for each test and task and each architecture, what it asks for, what it used and what it would ask for: *asks for 1; used 0.9 in its last 20 good runs; would ask for 1.1*. **It only informs**: every step still asks for what `rendimiento.yaml` says (up to the [capacity's](../environment/deploy.md#capacity) cap). Use it to correct `resources` yourself.

About two minutes after a test or task ends, the platform reads its processor and memory from the metrics store (`METRICS_URL`), keeps its median and 95th percentile of processor, its most memory, how long it took, its node, and whether it reached its limit. The step never waits for that. Nothing is kept without metrics, or for a step under a minute; builds are not measured, because their work happens in BuildKit. The last 200 of each step are kept.

How it reckons:

- **From its last 20 good runs**, the newest weighing more, plus a margin: 20% of processor, 40% of memory (short of memory, a step dies). It needs 6 good runs; until then it stays with what the step asks for. One odd run moves nothing.
- **It goes up at once** when a step runs out of memory, reaches its limit, or runs out of time with its processor busy.
- **It comes down slowly**: 15% at a time at most, after 10 good runs, and never while one of the last 10 reached its limit, since that run really needed more than was measured.
- **Time is compared only on the same kind of node** (the cloud's `node.kubernetes.io/instance-type`; without one, the same node). Two slower runs in a row count only if the step was also short of processor time; slower alone is not for lack of processor.
- It never goes past the largest node that may take the step.

## A base image not published for your cluster yet {#base-image-architecture}

A new version of a public image is sometimes published for one processor first and for the others hours later. An update that moves to it in between cannot be built on a cluster of the other architecture (arm64 boards, say).

Before a run builds anything, rendimiento reads the Dockerfiles of the images it will build and asks the registry which architectures each base image has: those of the `FROM` lines the final image uses, and the images it copies from. When one lacks the cluster's:

- The run stops before building. Its step shows *waiting* and says which image, which architecture, and the file and line that name it.
- **It is looked at again every 30 minutes**, and the same run goes again by itself once the image is there, even if it was already retried twice. With an [image mirror](../environment/espejos.md#images), a tag the mirror already keeps is seen again after a day.
- It stops waiting after 7 days, or when its branch has a newer commit or run. To go on now, use an earlier version of the image.

When the registry does not answer, wants a password or limits how often it is asked, the build starts as always, and its log says what happens. So does one whose image comes from a variable with no value in the Dockerfile, and one Railpack builds. With `NADA_EXTERNO=1` only the mirrors and registries of your own network are asked.

## Reading a failed build

When you open a different run, its step selection, logs and security review start fresh. If the review cannot be loaded, choose **Try again** to read it again without starting a build. A run without a recorded review has no verdict. Only a completed review can report that nothing was found.

The run page shows each step's log. For builds, BuildKit's output shows each Dockerfile (or Railpack) step, its cache status (`CACHED` or the time it took) and, on failure, the command's output. The GitHub check links to the run.

## Retrying what failed {#retrying-what-failed}

Sometimes a step fails for the cluster, not for the code: a test environment that timed out under load, a browser test that ran out of time. **Retry what failed**, on the page of a failed run, runs again in the **same run** only the steps that failed and those skipped because of them; the steps that passed keep their result, and a build keeps its image, so nothing is rebuilt. When it passes, the run ends as if it had passed the first time: on a branch its GitHub check turns green and merging by itself takes it; on the main branch the release is made with the images already built.

Two of the cluster's stumbles need nobody: rendimiento runs the step again **by itself**, once, in the same run, with a line `moved: …` in its log that says why.

- **Its cache stopped answering:** the volume behind `/cache` was cut off mid-step (`input/output error` in `/cache`, npm's `EIO`, or a program that dies of `SIGBUS`), which storage too slow under load does. The step runs again with another of its caches, or without one, and on another node when there is one. A task that reads secrets is left failed: it may have already published something, and a person decides.
- **Its node could not reach the repository:** the clone is tried three times, and then the step goes to another node when there is one.

**An image the network did not let in** does not fail its step at once either: the node tries to download it again by itself, and the step waits up to 3 minutes for it. If it never arrives, the step fails with what the network said. An image that does not exist, or that its registry refuses, fails at once.

Each step that ran again is also a warning on the [Problems](problems.md) page, with the node and the volume: a step that passes the second time does not hide a disk or a network that needs a look. Everything else that fails waits for a person:

- **Who:** collaborators on a branch. A run of the main branch deploys, so only the app's administrators retry it, and only the branch's latest run (an older one would deploy an older commit). Agents retry runs of branches with `ejecucion_reintentar`, never the main branch's. Each retry is in the bitácora.
- **At most twice** per run; after that, push a commit or build it again.
- **The log** of a retried step keeps the earlier attempt, under a line `=== retry 1: running again what did not pass ===`, and the step says which try it is. An earlier attempt already moved to the log archive stays there under its own object, and the page and the agents read it followed by the new one; the new attempt is archived under a key of its own (`…/web_test.intento-2.log.gz`), so it never replaces the first.
- **Flaky steps:** a step that failed and then passed on the same commit stumbled. Three stumbles in 30 days make it **flaky**: the run page marks it, and it shows as a problem. Retrying hides a flaky test; fixing it does not.

## Runs by branch {#runs-by-branch}

In **By branch** and **All runs**, search the last 50 runs by number (for example, `701` or `#701`), full commit SHA or its prefix. If two commits start alike, enter more characters. In a collapsed branch, open the matching run directly, even if a later run took place on that branch.

The app's **Runs** tab opens **By branch**: one row per branch, from its last 50 runs and its work board, with the state of its last run and its runs as dots, from the oldest to the last (the last one bigger, a running one pulsing). The rows come in groups, what needs you first:

- **Your turn**: **To review** (work an agent delivered), **What failed** (a run that failed, or a conflict with the main branch), **To merge** (it passed) and **Dependencies**, folded.
- **Running or queued**: a run going on or waiting its turn, or an agent that has the encargo. Nothing to do there.
- **Branches merged today**, folded: what went in during the last day, with its release, and the main branch.
- **Other branches**, folded: merged before today, closed, or spare.

The buttons above jump to a group. Open a branch for the steps of its last run (the one that failed in red; they update while it runs), its runs (each opens its page) and its next step: **Review the delivery**, **Merge #…** (its pull request), **See what failed**, **Open the pull request**, **Run it again** after a cancelled run, or **Close** for a spare one. The branches you open stay open while you browse in this tab. The search finds a branch by its name, its title, its encargo, its pull request's number or a commit. **All runs** is the flat list, with its filters by kind.

## Kinds of branch {#kinds-of-branch}

In **All runs**, the app's **Runs** tab sorts its last 50 runs by the kind of their branch, with how many of each: **All**, **Main branch** (the runs that deploy), **With a pull request** (an open one), **Fixes**, **Features**, **Releases**, **Dependencies** and **Other branches**. Only the kinds that have runs show. The filter stays in the address (`?tipo=fix`), so a link opens it.

A branch's kind comes first from the labels of its pull request (the open one, or else the latest), and when none of them says, from the start of its name:

| Kind | Pull request labels | Branch names starting with |
|---|---|---|
| Fixes | `bug`, `bugfix`, `fix`, `hotfix`, `defect`, `regression`, `arreglo`, `error` | `fix/`, `fix-`, `bug/`, `bugfix/`, `hotfix/`, `arreglo/`, `arreglo-` |
| Features | `enhancement`, `feature`, `new feature`, `función`, `mejora` | `feat/`, `feat-`, `feature/`, `funcion/`, `funcion-` |
| Releases | `release`, `version`, `versión` | `release/`, `release-`, `version-`, `changelog-v` |
| Dependencies | `dependencies`, `deps`, `renovate`, `dependabot` | `renovate/`, `dependabot/` |

Labels are read without case and without a `type:` or `kind/` before them (`Type: Bug` is a fix). A label says more than the name: `fix/login` with the label `enhancement` is a feature. The default branch is always the main one. Each run's branch carries its kind and its pull request's number beside its name. What GitHub says of the pull requests is kept two minutes; when GitHub does not answer, the kinds come from the names only, and the tab says so.
