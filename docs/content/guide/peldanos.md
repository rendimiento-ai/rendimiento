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

- **A run** shows the ladder: the four rungs, the one the branch reached, what waits for each rung above and what runs on request, with **Run now** beside each.
- **Settings → Rungs** lists every step with its mode and the rung it runs from, as the default branch's `rendimiento.yaml` says. Change it in `rendimiento.yaml`.
