# Configuration in git (GitOps)

An app can keep its configuration in a git repository of its own. In **Espejo** mode rendimiento writes there each version it leaves running: what the app ran with, which version and images, and where. What runs is still decided by rendimiento; the repository is the record anyone can read, compare and restore from. In **Git manda** mode it is the other way around: what is merged in the repository is what runs.

This is the first of seven steps; [environments and promotion](ambientes.md) is the second, [Git manda](#git-manda) the third, [the forms of the repository](#forms-of-the-repository) the fourth, [Renovate in the configuration repository](#renovate-in-this-project) the fifth, [what runs there](#what-runs-there) the sixth, and [servers of your own](servidores.md) the seventh.

## Turning it on {#turning-it-on}

On the app's **Settings → Configuration in git** (administrators):

1. Choose **Espejo: write each version to git**.
2. Give the **configuration repository** as `owner/name` on the app's forja (`git.example.com/team/configuration` on GitLab or Forgejo). It must not be the repository of this app or of any other app rendimiento deploys: a write there would start a run.
3. The **branch** is `main` unless you give another. The **folder** is optional: apps that share one repository each take a folder (`shop/`).
4. **Save**, then **Write to git now** to write the version running today. From then on each new version writes itself.

The repository can be empty: the first write makes its first commit and its branch. It must be on the same account or organization as the app's code, because the installation that reads the code is the one that writes there (on GitHub, add the repository to the rendimiento app's installation).

## What it writes {#what-it-writes}

One branch, a folder per environment, as is recommended for configuration repositories:

```
README.md
base/rendimiento.yaml               the app as it was deployed
ambientes/produccion/version.yaml   which version runs there
ambientes/produccion/destino.yaml   where it runs
ambientes/produccion/terceros.yaml  its third-party images (only with some)
```

An app with [environments](ambientes.md) before production gets a folder for each, `ambientes/pruebas/`, with the same two files.

Espejo writes `README.md` only when the repository has none: a README your team writes stays as it is.

`version.yaml` holds the number, the commit, the images by digest, when it was made, how its verification went and, for a rollback, which version it returned to:

```yaml
app: shop
numero: 77
commit: 5e2f90b…
imagenes:
  web: registry.example.lan/shop/web@sha256:…
desplegada: "2026-12-09T14:00:00Z"
verificacion: passed
```

Only the files that changed are written, in one commit named `shop #77 en produccion (5e2f90b)`. The same version again writes nothing. Secrets are never written, only their names, as in `rendimiento.yaml`.

## When it writes {#when-it-writes}

When a version is left running: it passed its verification, it had none to pass (a rollback is one), or it failed and was kept because there was nothing to go back to. A version rolled back is not written; the rollback that replaces it is.

The deploy never waits for git and never fails because of it. If a write fails (the repository does not exist, the installation cannot write there), the app's Settings show why, and **Write to git now** tries again. `app_estado` shows agents the same.

## Git manda {#git-manda}

In **Git manda** the repository decides: what is merged on its branch is what runs. It is the third step of seven.

Choose **Git manda: what is merged in git is what runs**, give the repository, and press **See what it would change**. The preview compares what git says with what runs, environment by environment: **0 to update** means they are the same, and saving changes nothing. Coming from Espejo, the repository already has what runs, so it is usually 0. **Save** turns it on.

rendimiento reads the branch on each push to the repository (its webhook) and every three minutes. **Sync now** reads it at once, and **See what it would change** shows the plan without applying it. Each environment's folder says what runs there:

- `ambientes/<environment>/version.yaml` with a higher number promotes that version from the environment before it, with the same images. It must be the version that environment ran, by number and by digest. New versions still reach the first environment from a push to the app's repository, as always.
- `ambientes/produccion/version.yaml` with a lower number rolls production back to that version, with its images and its settings, as a new release.
- A change to `base/rendimiento.yaml` (replicas, variables, domains, the services' settings) deploys the same images with the new settings: a new release in production, the same version with its new settings in an environment before it. A commit that changes a version and the base too applies the version first and the settings right after.
- A change to `ambientes/<environment>/terceros.yaml` (a [third-party image](#renovate-in-this-project), say the one Renovate updated) deploys the same version there with that image.

A file that cannot be used (it does not parse, names another app, or an image is not pinned by digest) is reported on the app's Settings and in `app_estado`, and left out: what it would touch keeps running as it is. A change that could not be applied (say, a pre-deploy task failed) is reported there too, and rendimiento does not try it again on every read: it waits for a new commit or **Sync now**. Going back to an older version in an environment before production is not done from git yet.

Changing a version from rendimiento (promoting, rolling back) first commits it to git. If git cannot take the commit, nothing changes and the error says so. The automatic rollback after a failed verification is the exception: it goes ahead even if git is down, and is written once git can take it.

**Suspend** an app as before to stop rendimiento from applying anything to it; reading git goes on, and the preview still shows what it would do.

### Changed by hand {#changed-by-hand}

In Git manda, rendimiento never overwrites silently what someone changed by hand in the cluster (`kubectl scale`, `kubectl edit`). The field is left as it runs, and the environment's card shows it: the object, the field, what git says, what runs and who changed it. Two buttons settle it (administrators):

- **Go back to git** puts back what git says.
- **Save to git** opens a pull request in the configuration repository with what runs now. Merging it keeps it; closing it leaves git as it is, and the change stays shown until someone goes back to git. For now it saves replicas; anything else is changed in the repository.

`app_estado` shows agents the same: the commit applied, its problems and what was changed by hand, by environment.

## Forms of the repository {#forms-of-the-repository}

**Form of the repository** in the app's Settings says where each environment's files live. The tree under it shows the files of the chosen form, which one rendimiento writes and which one Renovate touches, and that form's warning.

| | A folder per environment (recommended) | A branch per environment | A repository per environment |
|---|---|---|---|
| Where | one branch, `ambientes/<environment>/` under the app's folder | the production branch, and a branch per environment, named after it | the production repository, and a repository per environment, `<repository>-<environment>` |
| Files | `base/rendimiento.yaml`, and `version.yaml` and `destino.yaml` per environment | `rendimiento.yaml`, `version.yaml` and `destino.yaml` at the root of each branch | the same, at the root of each repository |
| Promoting | a pull request that copies one `version.yaml` | a pull request from one environment's branch to the next one's | a pull request in the next environment's repository |
| Careful with | nothing extra | merging takes along every line the branches differ in | each repository needs the installation and its own reviewers |

The branch or the repository of each environment can be changed by hand under the tree; production always uses the repository and branch given above. Two environments cannot share one place, and a repository already used by another app is refused.

**Why a folder per environment is recommended.** Everything that runs is on one branch: one look at `main` says what runs where, a promotion is a one-file diff anyone can review, and nothing else travels with it. It is what Flux and Argo CD recommend. A branch per environment looks simple, but merging one branch into another takes along whatever else differs between them (a variable tried in staging, a domain); rendimiento shows those lines under **See what merging takes along**, environment by environment, before anyone merges. A repository per environment is for keeping production to a few people: who can merge in production's repository decides what runs there.

**Promote to … by pull request** (Git manda) opens the pull request for the next environment: the copied `version.yaml` in the folders and repositories forms, the merge of the branches in the branches form. Merging it is what promotes; closing it changes nothing.

**Changing form** writes the files of what runs now in the new form, in a pull request per place, and does not delete the old ones. A branch for an environment that does not exist yet is created from production's; a missing repository is reported, to create it and save again. In Git manda, merge those pull requests before relying on the new form: until then git has nothing there to say what runs, and the preview shows it. The old files can be deleted by hand once the new ones are merged.

## Renovate in this project {#renovate-in-this-project}

In Git manda, **Renovate in this project** (under the configuration's card in Settings) has Renovate cover the configuration repository too, besides the app's own. It is for the images rendimiento does not build: a database, a cache, an image a service runs as is.

- Those images live in `terceros.yaml`, one per environment, next to its `version.yaml`. Renovate changes only the first environment's (`ambientes/pruebas/terceros.yaml` in the recommended form), so its pull request is tried there first. Production gets the new image only when the version is promoted; rendimiento then writes production's `terceros.yaml`. Renovate never merges by itself.
- The images rendimiento builds are not Renovate's: they move by promotion, from the first environment to production.
- A [retention](renovate.md#holding-back) on one of those images becomes a Renovate rule in this repository, as it does in the app's.

```yaml
# ambientes/pruebas/terceros.yaml
servicios:
  proxy: nginx:1.27
necesidades:
  postgres: postgres:17-alpine
```

Switching it on writes `renovate.json` (where production lives; in the form with a repository per environment, in the first environment's repository) and the first environment's `terceros.yaml`. Each push writes that environment's `terceros.yaml` again from what the app's `rendimiento.yaml` says, keeping a newer image Renovate merged there. A major update of postgres opens its pull request with a note: its data needs migrating, not only a new image. Switching it off leaves `renovate.json` in the repository; delete it there to stop Renovate. In Espejo it cannot be switched on, since a change merged in the repository would not apply.

## What runs there {#what-runs-there}

Under the environments, on the app's Releases tab, **What runs there** reads, read only, what runs where each environment deploys and sets it beside what git describes. It works with GitOps on or off.

- **In a cluster:** the objects in the app's namespaces (one per environment, and the app's own for production) that rendimiento did not make: Deployments, StatefulSets, DaemonSets, CronJobs, Jobs, Pods, Services, Ingresses, ConfigMaps and volume claims. A CronJob made with `kubectl create` shows as *outside git*. It never reads Secrets, and it never shows a variable's value or what a ConfigMap holds: only its name and when it was made. When the cluster does not let rendimiento list one of these kinds, the section says which, still shows the rest, and does not say that everything is in git; it happens on an installation whose permissions are older than its version, and the platform's administrator fixes it with `make deploy`, or `helm upgrade` with the chart ([Permissions](../environment/deploy.md#permissions-and-why-they-are-shaped-this-way)).
- **On a computer:** the containers of the container engine that belong to no project.
- **On a [server of your own](servidores.md):** for each server an environment runs on, its containers of no project, with **Describe it in the project** (it opens the same pull request as adopting), and its systemd services besides the server's own (`ssh`, `cron`, `docker` and the like), which are shown: `rendimiento.yaml` cannot describe them.

**Adopt into the project** (collaborators) opens a pull request that adds the object to the app's `rendimiento.yaml`: a CronJob becomes a `jobs` entry, a Deployment or a container a `services` entry, with its image, schedule or port and replicas. A variable with a plain value goes in by name and value unless its name or value looks like a secret; one that comes from a Secret stays a reference to that Secret; anything it cannot carry is listed in the pull request's description to finish by hand. Comments in the file stay. Merging it is what adopts: with the same name, rendimiento takes over the object in place on its next deploy, without a second copy. Closing it changes nothing. Kinds `rendimiento.yaml` cannot describe (a ConfigMap, a lone Pod) are shown but not adopted.

On a computer, **Adopt or remove** opens two choices: adopt it into this app as above (the old container stays until someone removes it, so the two do not fight over a port), or remove it with its volumes, which the platform's administrators confirm by typing its name. Nothing else here changes anything.

Below come what asks for attention:

- **Security:** the versions of known images (Postgres, Redis, nginx, MySQL, MongoDB and others) looked up in [OSV](https://osv.dev), as in the [review of each run](seguridad.md), at most every six hours. Images rendimiento built are counted, not looked up: each run's review looks at them.
- **Certificate:** when the cluster's certificate expires. It turns amber at 120 days on k3s and at 90 on other distributions, and urgent at 30, as in [Environment](../environment/deploy.md#cluster-certificates): it is the same certificate. On k3s, which issues certificates for a year, **How to renew it** gives the steps: `sudo k3s certificate check` on the control plane, `sudo systemctl restart k3s` (it renews what expires within 120 days, 90 before its May 2025 releases, or `sudo k3s certificate rotate` before restarting to force it), and copying the kubeconfig again with `sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config`. From another machine, put the control plane's address in place of `127.0.0.1`.
- **Use:** what each environment's pods ask for, CPU and memory, beside what the cluster has.

Agents read the same with `corre_leer`, with the permission to see the infrastructure.

## What it does not do yet {#what-it-does-not-do-yet}

In Espejo a change made in the repository is not applied: rendimiento decides what runs. Promotion by pull request is only in Git manda. Adopting covers CronJobs, Deployments and containers; other kinds are only shown.
