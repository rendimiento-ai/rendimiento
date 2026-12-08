# Connecting Forgejo or Gitea

rendimiento builds apps whose code lives on a **Forgejo** of your own, as well as on GitHub, GitLab or Bitbucket. **Gitea** works the same way: Forgejo grew out of it and they share their API, so everything on this page holds for both. With a Forgejo in your cluster, your code, its pushes and its sign-in never leave home.

You connect each Forgejo once, on the **Environment** page; then **New app** offers its repositories beside the others, and each app says which forja it lives on.

## What it does there {#what-it-does-there}

The same as on GitHub, said in Forgejo's words:

| rendimiento needs to | On GitHub | On Forgejo or Gitea |
|---|---|---|
| Connect | The GitHub App (manifest) | An OAuth2 application of the account rendimiento acts as |
| Hear of each push | Webhook signed with HMAC | Repository webhook signed with HMAC-SHA256 (`X-Forgejo-Signature`, or `X-Gitea-Signature`) |
| Clone | The installation's token | The OAuth2 token (as the user `oauth2`) |
| Say whether a commit passed | Check run | Commit status: pending, success, failure, error |
| "A person must merge it" | `action_required` | Status **pending**, with a description that says so |
| Open and merge changes | Pull request | Pull request (`#7`) |
| Sign people in | GitHub's OAuth | Forgejo's OAuth2 |

Where an app [merges by itself](apps.md), rendimiento merges the pull request once its run passes, checking first that its head is still the commit tested. «Merge this branch» on a run does the same: it opens the pull request into the default branch if there is none, merges it and deletes the branch. Branch previews come out for its pull requests as for GitHub's.

## Installing Forgejo in the cluster {#installing-forgejo-in-the-cluster}

If you already have a Forgejo or a Gitea, skip to [Creating the OAuth2 application](#creating-the-oauth2-application). Otherwise, Forgejo's Helm chart installs one. A `values.yaml` like this one, with your own addresses:

```yaml
gitea:
  admin:
    existingSecret: forgejo-admin   # a Secret with username and password
  config:
    server:
      DOMAIN: git.example.lan
      ROOT_URL: https://git.example.lan/
    webhook:
      # rendimiento lives on your network too: let Forgejo deliver to it.
      ALLOWED_HOST_LIST: private
ingress:
  enabled: true
  hosts:
    - host: git.example.lan
      paths:
        - path: /
          pathType: Prefix
persistence:
  enabled: true
  size: 10Gi
```

```sh
kubectl create namespace forgejo
kubectl -n forgejo create secret generic forgejo-admin \
  --from-literal=username=forgejo-admin --from-literal=password='<a long password>'
helm install forgejo -n forgejo -f values.yaml oci://codeberg.org/forgejo-contrib/forgejo
```

Three things matter for rendimiento:

- **One address for everyone.** The address you connect (here `https://git.example.lan`) is the one people's browsers open to authorize and sign in, and the one rendimiento calls from inside the cluster. It must resolve in both places, and match `ROOT_URL`, because Forgejo writes it in every link it sends back. Plain `http://` is accepted only for an address on your own network (`git.example.lan`, an IP); anything on the internet needs `https://`.
- **Webhooks to a private address.** Forgejo refuses by default to deliver webhooks to an address on a private network (`ALLOWED_HOST_LIST` is `external`). When rendimiento's address resolves to one, set it to `private`, or to rendimiento's own host name, as above. Otherwise pushes never reach rendimiento, and the webhook's deliveries on Forgejo say why.
- **A certificate rendimiento trusts.** With your own certificate authority, rendimiento's pods need it too, as for any other service of yours with `https`.

## Creating the OAuth2 application {#creating-the-oauth2-application}

1. Sign in to Forgejo with the account rendimiento will act as. It must **administer** the repositories you want to build (it adds their webhooks): your own account, or one made for rendimiento and added to your organizations.
2. Open **Settings → Applications** and, under **Manage OAuth2 applications**, name it `rendimiento`.
3. **Redirect URI**: rendimiento's address followed by `/api/forjas/forgejo/callback`, for example `https://rendimiento.example.com/api/forjas/forgejo/callback`. The Environment page shows yours.
4. Leave **Confidential client** ticked, create it, and keep its **Client ID** and **Client secret** at hand.

An administrator of the Forgejo can make the same application for the whole site, under **Site administration → Integrations → Applications**; it works the same way.

## Connecting it {#connecting-it}

On **Environment → Where your code lives**, the Forgejo card asks for:

- **Address**: your Forgejo's, such as `https://git.example.lan`.
- **Client ID** and **Client secret** of the application above.

**Connect Forgejo** sends you to Forgejo to authorize it. From then on rendimiento acts there as the account that authorized it: it lists the repositories that account administers, and keeps its tokens, refreshing them as Forgejo expires them every hour (Forgejo replaces the refresh token on each use; one process refreshes at a time). **Authorize again** on the card does it once more, as another person or after the token was revoked.

You can also start with Forgejo: in the first-run setup, step 2 offers **Forgejo** beside GitHub, GitLab and Bitbucket, with the same three fields.

The client secret, the webhooks' secret and the tokens are kept with the platform's other secrets (a Kubernetes Secret named `rendimiento-forgejo-<id>`, or sealed in the database on one computer), never in a plain table and never shown again. The database keeps only the address, the client ID and who authorized it.

## What rendimiento creates {#what-rendimiento-creates}

When you create an app from a Forgejo repository, rendimiento:

- adds the repository's **webhook** (of type Gitea) to `https://rendimiento.example.com/api/webhooks/forgejo`, for push, branch deletion and pull request events, signed with the connection's secret (once per repository: creating it again updates it);
- opens the **pull request** that adds `rendimiento.yaml`, as on GitHub (or builds at once when the repository has one);
- writes a **commit status** named `rendimiento: <app>` on every commit it runs, linking to the run.

A Forgejo app's repository is written with its Forgejo's address in front, `git.example.lan/owner/repo`, so two forjas never mix their repositories.

## Signing in with Forgejo {#signing-in-with-forgejo}

Once a Forgejo is connected, the welcome page offers **Sign in with Forgejo** beside the others. Who comes in:

- If the Forgejo account is **linked** to a person, it is that person, with their roles and their Ruta. Anyone links their own account from **Your accounts**, in the account's menu: they sign in as they always do, press **Link my account on…**, and authorize it on Forgejo.
- An account linked to no one comes in as `username@host` (for example `ana@git.example.lan`), and only when an administrator added that name on [Members](members.md).

## Renovate, fixes and the coding agent {#renovate-fixes-and-the-coding-agent}

These work on Forgejo apps too, through the connection:

- **[Renovate](renovate.md)** runs for them with Renovate's `gitea` platform, the connection's address and its OAuth2 token (refreshed first when it would not last the run), and opens pull requests as the account that authorized the connection.
- **[Declared fixes](fixes.md)** commit on the branch through Forgejo's API, and **the coding agent** works on a branch of the repository and delivers a link to open its pull request.
- The diagnostician lists the **files changed** since the last good run (Forgejo's compare).

## Not yet {#not-yet}

- **Joining a conflict** is made as on GitLab: Forgejo's API writes commits with one parent, so rendimiento commits the resolution on both sides and merges a pull request between them. A change of a file's mode, a symbolic link or a file too big to read is refused (a person joins those), and so is a repository whose settings allow no merge commits.
- Files rendimiento commits through the API are not executable: a script that must be needs its mode set by a person.
- A Forgejo connection is used by the platform's organization.

For GitLab, see [Connecting GitLab](gitlab.md); for Bitbucket, [Connecting Bitbucket](bitbucket.md).
