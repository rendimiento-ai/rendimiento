# Environments and promotion

An app can run each version first in environments before production, such as `pruebas`, and go to production only when a person promotes it. A push to the default branch then deploys to the first environment; **Promote** carries that very version, the same images by digest and without building again, to the next, and from the last to production. The number stays: `#78` in pruebas is `#78` in production.

This is the second of seven steps of [configuration in git](gitops.md). An app without environments deploys each push straight to production, as always.

## Declaring them {#declaring-them}

In `rendimiento.yaml`, in order, production last (it is always there, so naming it is optional):

```yaml
services:
  - name: web
    port: 3000
    domain: tienda.example.com
    secrets: [pagos]
environments:
  - pruebas
  - name: ensayo
    domain: ensayo.tienda.example.com
    replicas: 2
    size: small
  - produccion
```

An environment is a name (a DNS label of up to 20 characters, never `pr-<n>` or `seco-<n>`, which are copies), or a block with its settings over production's:

| Field | Default | Meaning |
|---|---|---|
| `name` | **required** | The environment's name. |
| `domain` | `<host>-<name>.<zone>` | The first service's domain there (`tienda.example.com` → `tienda-pruebas.example.com`). The other hosts take the name the same way. It must not be production's. |
| `replicas` | 1 | Each service's replicas there (0–10). |
| `size` | a quarter of production's requests | Each service's size there (`small`, `medium`, `large`). |
| `server` | where the platform runs its apps | A [server of your own](servidores.md) it runs on, over SSH, as containers of its Docker: the name you gave it under **Servers of your own**. |

Up to three environments before production. An app with environments needs at least one service.

## How each one runs {#how-each-one-runs}

Each environment is a lasting copy of the app, the way a [pull request's copy](../future/previews.md) is: its own App object and namespace, `<app>-<environment>` (`tienda-pruebas`), or its own containers on a computer, at `http://<app>-<environment>.localhost`. Each service runs once unless `replicas` says otherwise, with no scheduled jobs, no LAN ports, no GPU and its own empty database and cache.

Its secrets are its own: for each secret `X` the app reads, the environment gets the app's `X-<environment>` (`pagos-pruebas`), never production's `X`. Set them on the app's **Settings → Secrets** under that name; without it the environment runs without `X`. In a cluster an edit reaches the environment at once.

Deploy tasks, the app's own browser tests and the verification after deploying run in production only, for now.

## Promoting {#promoting}

The app's **Releases** tab shows a card for each environment: the version it runs, its commit, since when and its health, and **Promote #78 to produccion** (administrators) when the next environment does not have it yet. Production's card shows its release.

Each card also shows the environment's address, and the steps of the newest version on its way there, as a list that fills in as it goes: the run's own steps (building, testing), deploying to the environment and starting healthy; for production, deploying and its verification. The step it is on is marked, a step that failed says why and links to its run, and the list ends with **Complete**. Once complete, it folds into that one line. While a version is on its way, the cards refresh every 3 seconds.

Promoting to production makes a release like any other: its pre-deploy tasks, its verification, its automatic rollback, and what its policies let out. It is refused when production already ran that number or a newer one (a [rollback](apps.md#rollback) made after it takes a newer number): going back is a rollback, not a promotion.

From the API: `POST /api/apps/{app}/ambientes/{ambiente}/promover` with `{"number": 78}`; `GET /api/apps/{app}/ambientes` lists them. Agents read each environment's version in `app_estado`; promoting is a person's.

## In the configuration repository {#in-the-configuration-repository}

With [Espejo](gitops.md) on, each environment has its folder beside production's, with the same two files:

```
ambientes/pruebas/version.yaml
ambientes/pruebas/destino.yaml
ambientes/produccion/version.yaml
ambientes/produccion/destino.yaml
```

Promoting writes the next environment's `version.yaml` with the same number and images, and `promovidaDe: pruebas`. `base/rendimiento.yaml` stays production's.

In [Git manda](gitops.md#git-manda) it works the other way: copying `ambientes/pruebas/version.yaml` to `ambientes/produccion/` and merging it promotes that version, and promoting from here first commits it to git. Each card shows what was changed by hand in that environment, with **Go back to git** and **Save to git**.

## What it does not do yet {#what-it-does-not-do-yet}

Settings per environment live in `rendimiento.yaml`, not yet in `ambientes/<x>/ajustes.yaml` and shared `variantes/` files in the configuration repository. Promoting from here commits straight to the configuration repository; a later step will open it as a pull request that copies `version.yaml` from one environment to the next, for a person to merge.
