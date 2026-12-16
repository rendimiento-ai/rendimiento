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
- Without `mode:`, as before: it runs, unless it already passed these same files.

Pre- and post-deploy tasks run with the release, on the default branch: they take neither `from:` (other than `main`) nor `mode:`.

## Where to see it {#where-to-see-it}

- **A run** shows the ladder: the four rungs, the one the branch reached, and what waits for each rung above.
- **Settings → Rungs** lists every step with its mode and the rung it runs from, as the default branch's `rendimiento.yaml` says. Change it in `rendimiento.yaml`.
