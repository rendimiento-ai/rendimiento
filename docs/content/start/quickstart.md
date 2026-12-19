# Quickstart

From a computer that has never seen rendimiento to an app of yours with an address, in under ten minutes. Most of that time is yours, on GitHub's pages; the machine's part takes under a minute.

You need a computer with **Linux** (amd64 or arm64, with systemd and `curl`) and a **GitHub account** (or a GitLab or Bitbucket one: [the same steps there](#with-gitlab-or-bitbucket)). A container engine is not needed: the installer uses containerd or Docker when the computer has one, and brings containerd when it has none. On Windows, use [the app](../environment/deploy.md#on-windows) (a preview); with Kubernetes, the same steps work on [a cluster on your computer](#on-a-cluster), and [Installing with Helm](../environment/deploy.md#installing-with-helm) covers a cluster with a domain.

## 1. Install {#install}

```sh
curl -fsSL https://rendimiento.ai/instalar | sh
```

It asks where your code lives (answer **GitHub** for this example, or leave it for the setup page) and, only when it has to install containerd, for `sudo` once. Nobody has to be named: whoever authorizes the forja on the setup page becomes the first administrator. It leaves rendimiento running as a service of your user at **<http://localhost:8080>**, and it ends by opening the setup page in your browser with the **setup token** already in its address (it prints that address too). To open it by hand, the token is here:

```sh
cat ~/.config/rendimiento/ficha-configuracion
```

`curl -fsSL https://rendimiento.ai/instalar | sh -s -- --forja github` answers the question ahead.

## 2. Copy the example {#copy-the-example}

[`rendimiento-ai/hola`](https://github.com/rendimiento-ai/hola) is the smallest app rendimiento can deploy: one page, served by nginx, with its `rendimiento.yaml`. Open **[Use this template](https://github.com/rendimiento-ai/hola/generate)** and create the copy in your account (public or private, either works).

With an app of your own, skip this step: rendimiento reads the repository and works out how to build it.

## 3. Connect GitHub {#connect-github}

The page the installer opened (or <http://localhost:8080>) is the setup page. It does this once:

1. The **setup token**: already in hand when you came from the installer; otherwise paste it.
2. **Where does your code live?** **GitHub**, and press **Create GitHub App**. GitHub opens with the name and the permissions already filled in; confirm.
3. GitHub asks which repositories the app can see: choose your copy of `hola` (or all of them; you can change it later).
4. GitHub brings you back to rendimiento, which signs you in with your GitHub account (GitHub may ask you to authorize it), as the **first administrator**. Add others now or later in Members, and press **Finish and go in**.

The GitHub App is yours, in your account: rendimiento's code never passes through anyone else's servers.

## 4. Deploy {#deploy}

Press **New app**, choose your copy of `hola` in the list (**Missing a repo?** takes you to GitHub to give the app access to it), press **Review the settings** and then **Deploy**. The run page shows the build as it happens; when it ends, the app answers at

**<http://hola.localhost:8000>**

## 5. Change it {#change-it}

Edit the greeting in `index.html` and push to `main`. Within a minute rendimiento sees the push, builds it and replaces the running version without a gap. (GitHub cannot reach `localhost` with a webhook, so on one computer rendimiento asks GitHub every minute.)

## On a cluster on your computer {#on-a-cluster}

To try rendimiento as it runs on Kubernetes, [k3d](https://k3d.io) makes a cluster inside Docker. You need Docker, `k3d`, `helm` and `kubectl`, and a rendimiento newer than `v0.1.10`. Two commands replace step 1: the cluster with its image registry, then rendimiento.

```sh
k3d cluster create rendimiento -p "8080:80@loadbalancer" --registry-create rendimiento-registro

helm install rendimiento oci://ghcr.io/rendimiento-ai/charts/rendimiento \
  -n rendimiento-system --create-namespace \
  --set baseURL=http://rendimiento.localhost:8080 \
  --set registry.host=rendimiento-registro:5000 \
  --set ingress.className=traefik
```

In about a minute rendimiento answers at **<http://rendimiento.localhost:8080>** (your browser resolves every `.localhost` name to your own computer). Nobody is named ahead here either: whoever authorizes the forja on the setup page becomes the first administrator (`--set firstAdmins=ana,luis@gitlab.com` names more). The setup token is in the cluster:

```sh
kubectl -n rendimiento-system get secret rendimiento-setup -o jsonpath='{.data.token}' | base64 -d
```

Steps 2 to 5 are the same, at that address, and the app answers at **<http://hola.localhost:8080>**: on a `.localhost` address rendimiento publishes each app over plain HTTP, with no certificate or DNS record, and asks GitHub for new commits every minute. `k3d cluster delete rendimiento` takes it all off.

## With GitLab or Bitbucket {#with-gitlab-or-bitbucket}

The same steps, on the other forja:

```sh
curl -fsSL https://rendimiento.ai/instalar | sh -s -- --forja gitlab                                     # gitlab.com
curl -fsSL https://rendimiento.ai/instalar | sh -s -- --forja gitlab --gitlab https://git.example.com     # your own
curl -fsSL https://rendimiento.ai/instalar | sh -s -- --forja bitbucket
```

- **Copy the example** with your forja's import (GitLab: **New project → Import project → Repository by URL**; Bitbucket: **Create → Import repository**), from `https://github.com/rendimiento-ai/hola.git`.
- **Connect it**: the setup page opens on that forja and asks for an OAuth application: on GitLab, **Settings → Applications** of your group or user, with the redirect URI `http://localhost:8080/api/forjas/gitlab/callback`, confidential, scopes `api` and `read_user`; on Bitbucket, the workspace's **Settings → OAuth consumers**, with the callback URL `http://localhost:8080/api/forjas/bitbucket/callback`. The installer prints the one you need, and the page shows it with a button that copies it. A plain `http://localhost` address works there: it is your browser that follows it, and nothing on the internet has to reach your computer. Paste the application's ID and secret, authorize it, and you come back as the first administrator.
- **Deploy and change it** as above. GitLab and Bitbucket cannot reach `localhost` with webhooks either, so on one computer rendimiento asks them for new commits every minute, as it does GitHub.

## How long it takes {#how-long-it-takes}

Each release of rendimiento, and each change to the installer, is installed on a new amd64 machine (GitHub's, with a fast connection), deploys `hola` and is uninstalled; the run fails when the install and the deploy together pass ten minutes ([the quickstart test](../develop/testing.md)). In November 2026 it measured:

| Step | The computer had Docker | No container engine |
|---|---|---|
| The installer, until rendimiento answers | 25 s | 31 s |
| From **Deploy** until the address answers | 15 s | 13 s |
| Both | 40 s | 44 s |

The cluster is tested the same way when the chart or how an app is published changes: k3d made the cluster in 18 s, rendimiento answered between 22 and 47 s after `helm install`, and `hola` answered 17 s after **Deploy**. There the image of rendimiento was already on the machine; yours is downloaded first.

Steps 2 and 3 are a person on GitHub's pages, and the test does not count them: a stand-in answers for GitHub there (the test still names its administrator ahead, with `RENDIMIENTO_GITHUB`). Expect a few minutes the first time.

## Take it off again {#take-it-off-again}

```sh
curl -fsSL https://rendimiento.ai/instalar | sh -s -- --desinstalar
```

It stops and removes rendimiento, your apps' containers and the program, and asks before deleting your data. The GitHub App stays in your account (Settings → Developer settings → GitHub Apps), and so do a GitLab application or a Bitbucket OAuth consumer, where you can delete them.

## Where to go next {#where-to-go-next}

- [A tour of the UI](tour.md): every page and what it is for.
- [rendimiento.yaml reference](../guide/spec.md): services, databases with `needs: [postgres]`, tests, sizes.
- [Built for agents](../guide/agents.md): give your coding agent a key, over MCP.
- [On one computer](../environment/deploy.md#on-one-computer): what the installer set up, and what is not there yet.
