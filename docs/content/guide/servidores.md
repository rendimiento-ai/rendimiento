# Servers of your own

An environment before production can run on a machine of your own at home, a server with Docker, instead of where the platform runs its apps. rendimiento reaches it over SSH and runs the environment there as containers, the way it runs them on a computer: a new version starts beside the one that runs, and the old one goes only once the new one answers; its database and cache are containers of its own; going back to an earlier version works as anywhere else. Nothing goes outside your network.

This is the seventh of seven steps of [configuration in git](gitops.md).

## Preparing a server {#preparing-a-server}

1. **Docker.** Install Docker on the server and make a user for rendimiento that can run it, for example `sudo useradd -m -G docker deploy`. The user needs nothing else: no `sudo`.
2. **SSH.** The server's SSH server must let that user in with a key, and allow TCP forwarding (`AllowTcpForwarding yes`, OpenSSH's default): rendimiento uses it to check the services and to find free ports, and never opens a port to the outside.
3. **Add it in rendimiento.** In **Infrastructure → Network and services** (on one computer, in **Environment**), under **Servers of your own**, press **Add a server**: a name environments will use (`casa`), its address on your network (`nas.example.lan` or an IP), its SSH port and the user. rendimiento makes an SSH key for it there.
4. **Put the key on the server.** Open **Its public key** and add that line to `~/.ssh/authorized_keys` of the user on the server. The private half of the key never leaves rendimiento: it is sealed in the store of secrets and it is never written to git, to the Ruta or to the page.
5. **Confirm its fingerprint.** Press **Try the connection**. The first time, rendimiento does nothing on the server: it shows the fingerprint the server presented and asks you to compare it with the one the server itself shows, with `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on the server. Press **They are the same: confirm it** only if the two are equal. From then on the button says which Docker answers.

Servers need the sealed store of secrets, where their keys are kept: on a computer it is always there; in a cluster, set `SECRETS_KEY_FILE`. Without it the section says so and offers no form.

In a cluster installed with the Helm chart, make a Secret with a new key and name it in `secretsKey.existingSecret`; the chart mounts it in every service and sets `SECRETS_KEY_FILE`:

```sh
kubectl -n rendimiento create secret generic rendimiento-llave-secretos \
  --from-literal=llave="$(head -c32 /dev/urandom | base64)"
helm upgrade rendimiento ./chart/rendimiento -n rendimiento --reuse-values \
  --set secretsKey.existingSecret=rendimiento-llave-secretos
```

With the manifests in `deploy/`, add the same to each Deployment from your overlay: a volume from that Secret, mounted read-only at `/etc/rendimiento/llave-secretos`, and `SECRETS_KEY_FILE=/etc/rendimiento/llave-secretos/llave`. Keep a copy of the key apart from the database's backups: without it nothing sealed opens.

Turning it on in a cluster that already runs moves where the platform keeps its own secrets, not only the servers' keys: the GitHub App's credentials, the AI keys and the secrets of the forges and sign-in providers are then read from the sealed store, and the ones that were Kubernetes Secrets are not carried over. Plan to enter them again (the GitHub App from **/setup**) before you turn it on.

## Its fingerprint {#its-fingerprint}

rendimiento trusts a server's identity on first use: you confirm its fingerprint the first time, and from then on a server that answers with another one is refused. Nothing runs on it, the environment's card says the deploy failed and why, and **Try the connection** shows the old fingerprint and the new one with a warning. A changed fingerprint is what a reinstalled server looks like, and also what someone in between looks like: only a person who can look at the server can tell which. Once you have compared it, **They are the same: confirm the new one** keeps it.

Changing a server's address or port forgets its confirmed fingerprint: it may be another machine. Each confirmation is kept in the [bitácora](../architecture/security.md#the-bitacora), with who confirmed which fingerprint.

## Running an environment there {#running-an-environment-there}

In the app's `rendimiento.yaml`, the environment names the server:

```yaml
environments:
  - name: pruebas
    server: casa
  - produccion
```

The next version that reaches `pruebas` runs on `casa`. If it ran somewhere else before, rendimiento removes it there, so two copies do not run; and if an environment stops naming a server, it comes back to where the platform runs its apps and leaves the server. Production always runs where the platform runs its apps.

With [Espejo or Git manda](gitops.md), the environment's `destino.yaml` says so:

```yaml
# ambientes/pruebas/destino.yaml
tipo: servidor
servidor: casa
```

Its containers read the environment's own secrets (`X-pruebas` for each secret `X`), from where the platform keeps them: on a computer, the sealed store; in a cluster, the app's Secrets, or, with [OpenBao](../architecture/security.md#openbao), OpenBao first, at the same path an environment in the cluster reads (`<mount>/<prefix>/<app>/X-pruebas`), and the app's Secret only where OpenBao has none. rendimiento passes them to the containers when it starts them; they never go to git.

By default the environment's services listen only on the server's `127.0.0.1`, and rendimiento reaches them through the SSH connection. Tick **Reach the environments from my network** on the server to publish them on the server's own address too: the environment's card then shows its address, `http://<server>:<port>/`.

## What runs there {#what-runs-there}

Under the app's environments, [What runs there](gitops.md#what-runs-there) reads each server an environment runs on: the containers of no project, with **Describe it in the project**, which opens the pull request that adds it to `rendimiento.yaml` with its image and port (its variables' values stay out), and the server's systemd services besides its own (`ssh`, `cron`, `docker` and the like), which are shown, since `rendimiento.yaml` cannot describe them. The images of those containers are looked up in [OSV](seguridad.md) with the others.

Each service shows the system package its unit or its program came from and the version installed, read with `dpkg` or `rpm` (rendimiento only reads; it installs nothing). On Debian and Ubuntu those packages are looked up in OSV too, by their source package and the server's release (`Debian:12`, `Ubuntu:24.04:LTS`), and their advisories ask for attention as an image's do. On another system, or where the mirror at home has no advisories for that release, the page says they were not looked up. A unit someone wrote by hand belongs to no package and shows no version.

## What it does not do yet {#what-it-does-not-do-yet}

- Production runs where the platform runs its apps; only environments before production go to a server.
- Deploy tasks and the browser tests run in production only, as for every environment.
- A domain (`domain:`) is not routed to a server: reach the environment at the server's address.

## From the API {#from-the-api}

`GET /api/servidores` lists them, `POST /api/servidores` adds one (`{"nombre", "host", "puerto", "usuario", "publicar"}`), `POST /api/servidores/{nombre}/probar` tries it, `POST /api/servidores/{nombre}/huella` with `{"huella": "SHA256:…"}` confirms the fingerprint the server presents right then, `GET /api/servidores/{nombre}/corre` reads what runs there, and `DELETE /api/servidores/{nombre}` forgets one no environment names (what runs on it stays). All are for the platform's administrators.
