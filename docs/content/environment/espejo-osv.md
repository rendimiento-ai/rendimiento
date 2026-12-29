# The mirror of OSV

The [security review](../guide/seguridad.md) of each run and the report of each [dependency update](../guide/al-dia.md) look up the dependencies' known vulnerabilities in [OSV](https://osv.dev). With `NADA_EXTERNO=1` rendimiento does not reach osv.dev, so it answers from a **mirror of OSV at home**: the dumps of OSV's database that you upload, served by rendimiento itself with the same API, with nothing going out. It is encargo 169 (decision 303, «OSV with a mirror»).

An ecosystem with no dump is never said clean: its dependencies are listed under **Not looked at**, as they are with `OSV_URL=off`.

## When the mirror answers {#when}

| `OSV_URL` | `NADA_EXTERNO` off | `NADA_EXTERNO=1` |
|---|---|---|
| empty | osv.dev | the mirror at home |
| `espejo` | the mirror at home | the mirror at home |
| an address inside (a mirror of your own) | that address | that address |
| an address outside | that address | refused: the mirror at home answers |
| `off` | not looked at | not looked at |

[What leaves here](deploy.md#what-leaves-here) shows the row **Security advisories (OSV)** as local while the mirror at home answers, with the date of each dump.

## Loading a dump {#loading}

OSV publishes one zip per ecosystem, updated every day. On a computer with internet, download the ones your apps use:

```sh
# npm, PyPI, Go, crates.io, Maven, RubyGems, NuGet, Packagist
curl -O https://osv-vulnerabilities.storage.googleapis.com/npm/all.zip
```

Then, in **Environment → Live settings**, open **Mirror of OSV**, pick the ecosystem, choose the `all.zip` you downloaded and press **Upload the dump**. The page sends the file in pieces of up to 16 MB (npm's dump is over 200 MB), and the platform reads it in the background: the row says **waiting to be read**, **being read**, then **in use** with the dump's date and how many advisories it has. Only the platform's administrators see it.

The date of a dump is the newest change of any advisory in it. It is what each finding says: «checked against the mirror of 2026-12-01».

A dump that cannot be read (not a zip, or another ecosystem's) says **failed** and why; the dump in use before, if there was one, stays in use. **Remove** takes an ecosystem out of the mirror: its dependencies are said not looked at again.

## Keeping it up to date {#updating}

Upload the ecosystem's `all.zip` again: the new dump replaces the old one at once, in one step, and nothing is ever answered half loaded.

A dump older than 7 days misses the newest advisories, so a review against it can look cleaner than it is. The platform warns about it in its log, which shows on the **Problems** page and in the bell, every few hours until a newer one is uploaded, which closes the warning; the Environment page marks it **old**. It only warns while the mirror answers: when the advisories come from osv.dev, or are off, the page says **The mirror is not in use**, the dumps are only kept, and there is nothing to upload. `OSV_ESPEJO_DIAS` changes the 7 days.

The dumps also come with the platform's updates: each version publishes `rendimiento-<version>-osv.paquete`, with the dumps of npm, PyPI and Go of that day, signed like the version itself. Import it in **Environment → Updates → Import version** ([Updating without internet](importar.md)), and each dump in it replaces its ecosystem's. For another ecosystem, or a newer dump, upload it by hand as above.

## Where it lives {#where}

The dumps live in the platform's database, one row per package and advisory. Nothing is written to the platform's pods, and no other service runs. On [one computer](../reference/config.md#on-one-computer) the mirror works the same way.
