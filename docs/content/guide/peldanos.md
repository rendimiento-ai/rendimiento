# Rungs: each step runs from a rung of the branch

A change climbs four rungs on its way to production. Each test, build and task says the rung it runs from, and runs on that rung and every rung above it. Cheap checks run on every push; slow or costly ones wait until the change is worth them.

| Rung | `from:` | The branch is here when… |
|---|---|---|
| 1 · Every push | `push` | it is pushed (no pull request yet, or a draft or closed one). |
| 2 · In review | `review` | it has an open pull request that is not a draft. |
| 3 · Ready to integrate | `ready` | its pull request is approved for the commit being run, or it is in the merge queue (`gh-readonly-queue/…`), or the run was started by hand. |
| 4 · On main | `main` | the change reached the default branch: the run that deploys. |

Without `from:` a step behaves as it always did: tests and builds run from `push`; a task with `when: always` runs from `push` and one with `when: deploy` (the default) from `main`.

```yaml
services:
  - name: web
    path: web
    test:
      image: node:22
      command: npm test
      from: review        # unit tests once someone will look at it
      mode: changes
tasks:
  - name: lint
    image: golangci/golangci-lint:v2.1
    command: golangci-lint run
    from: push            # every push
  - name: e2e
    image: mcr.microsoft.com/playwright:v1.52.0
    command: npx playwright test
    after: [web]
    from: ready           # only once the pull request is approved
    mode: always
```

## Waiting and climbing {#waiting-and-climbing}

A step above the branch's rung **waits**: it shows as waiting, with the rung it waits for, and does not fail the run. The run ends as passed for its rung; on GitHub its check says *action required* and lists what waits.

When the branch climbs (a pull request opens or leaves draft, someone approves it), the same run picks up again on the same commit and runs only what waited for the new rung; what passed stays passed. Approvals reach rendimiento right away when the GitHub App receives *Pull request review* events; otherwise the climb is seen on the next push.

Steps keep their order: a step that runs after another (`after:`, or a test before its build) never runs from a lower rung than the one it waits for.

The image is built again on the default branch, even when a branch already built the same files: every image carries the commit it was built from (`GIT_SHA`) and its signed provenance names that commit. Tests and tasks that already passed those same files are not run again ([tested once](builds.md#only-what-changed-is-rebuilt)), unless they say `mode: always`.

A copy of the branch (`previews:`) waits too while a build it needs waits.

## Mode {#mode}

`mode:` says what a step does once its rung is reached:

- `always`: it runs on every run of its rung and above, even if it already passed these very files. For checks that look outside the repository, such as an end-to-end test against other services.
- `changes`: it runs only when the push changes the step's folder (`path` and `watch:`); otherwise it is skipped.
- `manual`: on request. It never runs by itself: it waits on every run until someone asks for it ([On request](#on-request)).
- Without `mode:`, as before: it runs, unless it already passed these same files.

Pre- and post-deploy tasks run with the release, on the default branch: they take neither `from:` (other than `main`) nor `mode:`.

## On request {#on-request}

A step with `mode: manual` is for what you run sometimes, not on every push: a load test, a slow suite, a check that costs money. It waits on every run of a branch, as *on request*, and the run still passes: its check stays green. A step that runs after it (`after:`) is on request too. On the default branch it never runs, so it needs a rung below `main`: a task with `mode: manual` and no `from:` is asked for from the first push.

```yaml
tasks:
  - name: carga
    image: grafana/k6:0.57.0
    path: carga
    command: k6 run carga.js
    mode: manual
```

Any step that waits, on request or for a higher rung, can be run now on a branch's run that passed. The run goes back to the queue on the same commit and runs that step (and the waiting steps it needs); what passed stays passed. There are three ways to ask:

- **Run now**, beside the step on the run's page, for the app's collaborators and administrators. **Ready to integrate**, beside it, climbs the branch to rung 3 without an approval: everything that waited for it runs.
- **On the pull request**, a comment that starts a line with `/rendimiento`:
    - `/rendimiento corre <step>` (or `run`) runs one or more steps, for example `/rendimiento corre carga:task`. Only people of the repository may (owner, members and collaborators); bots and forks are ignored.
    - `/rendimiento lista` (or `ready`) climbs the branch to «Ready to integrate», only for people who can merge the repository (write or admin).

    rendimiento answers on the pull request what it did, or why not. It acts on the branch's latest run, and only if that run is of the pull request's latest commit. GitHub sends these comments when the GitHub App receives *Issue comment* events: a new App has them; on an App installed before, tick *Issue comment* under its permissions and events.
- **An agent**, with the Ruta's `paso_pedir` tool. It needs an open cargo and the person's permission, since it runs code (an action with effect). Climbing to «Ready to integrate» (`lista: true`) is a permission of its own: an agent allowed to run a step still cannot climb the branch.

A run that asked for a step names who asked for it, and a retry runs it again.

## Where to see it {#where-to-see-it}

- **A run** shows the ladder: the four rungs, the one the branch reached, what waits for each rung above and what runs on request, with **Run now** beside each. It shows only when a step runs from a rung above «Every push» or on request; when all of them run on every push there is nothing to climb, and it stays away.
- **Settings → Rungs** lists every step with its mode and the rung it runs from, as the default branch's `rendimiento.yaml` says, or as set there with **Apply** ([Suggestions](#suggestions)), which wins until someone presses **Take it off**. Under it are the suggestions, the olfato and the simulator.
- **A run that finished** says how much machine time it took against running every step: a step that did not run (it waited, was on request, was skipped or reused its image) counts at its median.

## Suggestions {#suggestions}

rendimiento reads the history of each step over the last 14 days: how long it takes (the median of the runs that passed), how often it failed on branches, and how many times branches push. From it, it suggests a rung:

- **Up to «Ready to integrate»** a slow step that almost never fails, on an app whose branches push several times: it has taken at least 5 minutes, failed at most 1 in 20 times over at least 10 runs, and branches push more than 1.5 times on average. The saving is the machine time of every push but the last of each branch: `(runs − branches) × median`. For example, tests that take 13.8 minutes and failed 9 times in 213 pushes over 110 branches save about 24 hours every 14 days.
- **Down to «Every push»** a step of «Ready to integrate» that fails at least 1 in 5 times: a failure found that late costs a round trip. It says what it would cost.

Builds are not suggested, because a branch's preview needs its images. **Apply** (collaborators and administrators) sets that step's rung in the app's Settings, over `rendimiento.yaml`, and the next run uses it. To make it lasting, write it in `rendimiento.yaml` and take the setting off.

## Olfato {#olfato}

The olfato learns which folders a branch changed before each step failed. For every branch run, rendimiento keeps the files it changed against the default branch (for runs from before, it reads them from the forja, a few at a time, failed runs first). A folder (up to three levels deep, such as `web/src/i18n/`) counts for a step when:

- the branches that changed it failed the step at least twice, and at least 1 in 4 of their runs, and twice as often as the step fails on the whole;
- not every run changed it (a folder that is always there tells nothing apart).

When a deeper folder explains the same failures, only the deeper one is kept, and each step keeps at most five.

On a branch that changes one of those folders, a step that waits for «In review» or «Ready to integrate» runs from the first push, with the steps it needs. The run says why: «interfaz-es:task runs from the first push on this branch, not from «Ready to integrate»: branches that changed web/src/i18n/ (8 of 11 failed) broke it before». Steps on request and steps of «On main» are left as they are.

The olfato is on for every app; turn it off in **Settings → Rungs → Olfato**. It takes up to 10 minutes to learn from the newest runs.

## Simulator {#simulator}

In **Settings → Rungs → Simulator**, write the folders a branch would change (separated by commas or spaces) and pick a rung. It shows, with the app's settings and olfato, what would run, wait, be skipped because its folder did not change, run on request or reuse its image on the default branch, and the minutes, with the medians of the history. A step with no history yet has no minutes.
