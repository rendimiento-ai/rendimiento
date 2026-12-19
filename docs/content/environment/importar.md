# Updating without internet

A cluster with [nothing external](sin-nada-externo.md) cannot pull a new rendimiento from GitHub or ghcr.io. Each version also publishes a **package**: one file with everything the update needs, signed with rendimiento's release key. You download it on a computer with internet, bring it to the cluster, and the platform checks it and offers to update like any other version. It is encargo 122 (decision 271, «Updating without internet»).

With `NADA_EXTERNO=1` it is the only way to update: the **Update to release #n** button of a cluster that builds itself is off, since its images come from outside.

## What a package holds {#what-it-holds}

Each version's release on GitHub has two packages next to its programs:

| File | What it holds |
|---|---|
| `rendimiento-<version>.paquete` | the platform's image for both processors (amd64 and arm64), the manifests (`deploy/`), the database's migrations, and the version's notes |
| `rendimiento-<version>-osv.paquete` | the dumps of OSV for npm, PyPI and Go, of the day the version was published, for the [mirror of OSV](espejo-osv.md) |

A package is a tar file. Its first two entries are `SHA256SUMS`, the sum of every file in it, and `SHA256SUMS.sig`, its signature: the same key and the same check as the [releases a computer installs](deploy.md#knowing-a-new-version-is-published). The platform checks the signature first, then each file against its sum as it reads it. A package with a bad signature is refused before anything in it is used; a file changed after it was signed, missing, or not listed makes the whole package fail.

## Importing it {#importing}

On the **Environment** page, open **Import version**, choose the `.paquete` file and press **Upload the package**. Only the platform's administrators see it. The page sends the file in pieces of up to 16 MB (an image for two processors is a few hundred MB), and the control service reads it in the background: the row says **waiting to be read**, **being read**, then **ready** with the version, its processors and its size, or **failed** and why.

While it reads, the platform:

1. checks the signature of `SHA256SUMS`;
2. loads the image's layers and manifests into the cluster's registry (`REGISTRY`), in the repository `rendimiento` (`IMPORTAR_REPO`), tagged `importada-<version>`;
3. loads each dump of OSV into the mirror, replacing that ecosystem's dump in one step.

What was loaded before a failure stays (a layer in the registry, a dump whose own sum matched), but the version is not offered.

### From a folder {#from-a-folder}

A package can also arrive without the browser: set `IMPORTAR_DIR` on the control service to a folder it can read (a volume, a NAS mounted in the pod) and put the `.paquete` files there. The control service looks every 15 seconds, waits until a file has not changed for 30 seconds (still being copied), and imports each one once for its name, size and time: the same file put again with another date is imported again. The rows say the file's name.

## Updating {#updating}

A package that is **ready** has an **Update to <version>** button on its row, and when it is the newest version it is also the button in the Environment page's header. It does what [Update from the Environment page](deploy.md#updating-from-the-environment-page) does: the platform's Deployments point at the imported image, by its digest in the cluster's registry (`<registry>/rendimiento@sha256:…`), each one rolls over with no downtime, the new processes apply their migrations, and the page reloads once the new version answers. The **Platform** figure then says the version's name.

The button only changes the image. When the version's manifests changed (a CRD, the permissions), take them from the package and apply them as `make deploy` does:

```sh
tar -xf rendimiento-<version>.paquete deploy
```

The page does not say whether they changed for an imported version: it compares commits on GitHub, which it cannot reach. The version's notes do.

## Settings {#settings}

| Setting | Default | |
|---|---|---|
| `IMPORTAR_DIR` | empty (off) | the folder whose packages import by themselves, on the control service |
| `IMPORTAR_REPO` | `rendimiento` | the repository of the cluster's registry the images go to |
| `REGISTRY`, `REGISTRY_INSECURE` | | the cluster's registry, as for builds |

Packages are read on the control service (`rendimiento-control`, or the single Deployment). Uploaded pieces wait in the platform's database until they are read, then they are deleted.

## Making a package {#making-one}

The `binarios` workflow makes both packages with each `v*` tag, when the secret `FIRMA_VERSIONES` is set, and attaches them to the release. By hand, with the same key:

```sh
docker buildx build --platform linux/amd64,linux/arm64 --provenance=false \
  --output type=oci,dest=imagen.tar .
mkdir imagen && tar -xf imagen.tar -C imagen
FIRMA_VERSIONES=… go run ./hack/paquete -version 0.3.0 -sha "$(git rev-parse HEAD)" \
  -imagen imagen -deploy deploy -migraciones internal/store/migrations \
  -o rendimiento-0.3.0.paquete
```

A package signed with another key is refused, so a fork that publishes its own versions builds rendimiento with its own public key (`internal/firma`).

## Not covered yet {#not-covered}

- **A local S3** as the source of packages: put them in a folder the control service mounts instead.
- The page does not compare an imported version's manifests with the ones applied.
