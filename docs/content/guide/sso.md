# Signing in without a forja (OpenID Connect and LDAP)

People who have no account on a forja sign in with your organization's own **OpenID Connect provider** (Keycloak, Authentik, Zitadel, Authelia, Dex) or your **LDAP directory** (OpenLDAP, Active Directory, FreeIPA, lldap). Their **groups** there give them their role here, so whoever joins the right group can come in without anyone adding them by hand. With a provider or a directory inside your network, signing in never leaves home, even in the mode [Nothing external](../environment/sin-nada-externo.md).

It is the same rendimiento: the same session, the same [roles](members.md), and the same name everywhere a GitHub login appears today: who approved a production request, who wrote in the [Ruta](ruta.md), who started a run.

## Who connects them {#who-connects-them}

The **platform's administrators** connect a provider or a directory, change it and remove it, on **Members**, under **Signing in without a forja**. Each connection belongs to the organization it was made in. That organization's administrators see its connections and can **Test** them, but they cannot change them: a connection decides who gets in, so it stays with whoever runs the platform.

Each connection has:

| Field | What it is |
|---|---|
| **Name** | What the sign-in button says: *Sign in with Keycloak de casa*. |
| **Domain** | People who are not linked to anyone come in as `name@domain` (`ana@sso.example.lan`). It must be a domain of its own, not a forja's (`github.com`, `bitbucket.org` or a GitLab's or Forgejo's host), and no two connections share one. |
| **Secret** | The OIDC client's secret, or the LDAP service account's password. It is written once and **never shown again**: it is kept in a Secret of the platform's namespace (`rendimiento-sso-<id>`), or in the Caja when the platform keeps its secrets there. Leave it empty when changing a connection to keep the one there. |
| **Groups and roles** | Each group at the provider or directory and the role it gives: guest, collaborator or administrator. |

## Groups and roles {#groups-and-roles}

On every sign-in rendimiento reads the person's groups and gives them the **highest role** of the groups they are in. If they leave every group, they lose the role on their next sign-in. A role that an administrator gave by hand on **Members** (an invitation) is never touched: the connection only changes the roles it gave.

Someone who is in none of the connection's groups and was not invited gets no session: they see the page that tells them to ask whoever runs the installation.

## Names {#names}

The first time someone signs in, their name is `username@domain`. The username comes from the provider (`preferred_username`, or the part of the email before the `@`) or the directory (`uid`, or the attribute you set). From then on that name is **tied to that account** (the provider's `sub`, or the person's DN in the directory): another account that says the same username later cannot take it, and gets a `409` instead. If a username is given again to someone else, an administrator sorts it out on **Members**.

A person who already signs in with GitHub (or a GitLab, Bitbucket or Forgejo) links their account at the provider or directory on **Your accounts**, and signing in with either is them: the same roles and the same Ruta.

## OpenID Connect (Keycloak, Authentik) {#openid-connect}

rendimiento uses the authorization code flow with PKCE (S256), a nonce and a state cookie. It checks the ID token's signature with the provider's published keys (RSA, RSA-PSS, ECDSA or Ed25519; never `none` or a shared-secret `HS256`), its issuer, audience and expiry, and reads the provider's keys again when they rotate.

At the provider, register a **confidential client** with:

- **Redirect URI:** your rendimiento address and `/api/auth/oidc/callback`, for example `https://rendimiento.example.lan/api/auth/oidc/callback`. Members shows it, ready to copy.
- **Groups in the token:** a claim named `groups` (or another, set in the connection) listing the person's groups by name.

In rendimiento: the **issuer** exactly as the provider writes it in its tokens, the **client ID** and the **client secret**.

| Provider | Issuer | Groups |
|---|---|---|
| Keycloak | `https://sso.example.lan/realms/casa` | a *Group Membership* mapper on the client, claim `groups`, *Full group path* off |
| Authentik | `https://auth.example.lan/application/o/rendimiento/` | the `profile` scope already sends `groups` |
| Zitadel, Authelia, Dex | their address | add the `groups` scope in **Other scopes** |

An issuer on the internet must be `https`. A plain `http` issuer is only accepted on your own network (a name ending in `.lan`, `.local`, `.internal`, `.home.arpa` or `.svc`, a name with no dot, or a private IP).

## LDAP {#ldap}

rendimiento signs in to the directory with a **service account**, finds the person with a filter, checks their password by signing in as them, then reads their groups. The password goes to the directory once and is **never kept**, written to a log or stored in the database.

| Field | Example |
|---|---|
| Address | `ldaps://ldap.example.lan`, or `ldap://` with **StartTLS** on |
| Where people are (base DN) | `ou=people,dc=example,dc=lan` |
| Service account (bind DN) | `cn=rendimiento,dc=example,dc=lan`, with its password as the secret |
| Filter that finds the person | `(uid={user})`, the default; `(sAMAccountName={user})` for Active Directory. What the person types is escaped. |
| Where groups are | empty reads the person's `memberOf`; or a base DN and a filter such as `(member={dn})` |

A directory with a certificate from a private CA takes that CA in PEM. Plain `ldap://` without StartTLS is only accepted on your own network.

**Wrong passwords** are limited: 5 tries per account and 20 per address in 15 minutes. After that the sign-in answers *too many wrong passwords* and says when to try again, even with the right password. A successful sign-in clears the account's count.

## Second factor {#second-factor}

In **Your accounts**, use **Linked accounts** or **Second factor** to jump to that section. If the list fails to load, choose **Try again**. This reloads the list without changing sign-in settings.

A password alone is not much for someone who can deploy or roll back. Each connection says how a second factor is asked for.

**OpenID Connect.** The provider asks for it, on its own page, with whatever it supports (an app's code, a security key). Tick **Require that the provider asked for a second factor** (on by default for a new connection) and rendimiento lets nobody in whose ID token does not say they used one: the `amr` claim with `otp`, `mfa`, `hwk`, `swk` or `webauthn`, or an `acr` level you write. Someone refused lands on the sign-in page with *Your second factor is missing*.

- **Keycloak:** make **OTP Form** (or WebAuthn) required in the realm's browser flow, give it an *Authentication Reference* of `otp` in its settings, and add an *Authentication Method Reference (AMR)* mapper to the client so the token carries `amr`. Or use Keycloak's levels of authentication and write their `acr` here.
- **Authentik:** add an *Authenticator Validation* stage to the sign-in flow; its tokens then say `mfa` in `amr`.

**LDAP.** A directory has no second factor of its own, so rendimiento asks for one after the password: the six-digit code of an authenticator app (TOTP, RFC 6238). Choose in the connection whether **everyone** is asked (the default for a new connection), **only administrators** (by the directory's groups or by their role here), or nobody.

- The first time, the person scans a QR code with their app (or types its key), confirms it with a code, and gets **ten recovery codes**, shown once. Each works once in place of the app's code.
- A code works once, and a wrong code counts as a wrong password for the limits above.
- On **Your accounts**, the person makes new recovery codes, or removes their app to set up a new phone, each with a code of the app.
- On **Members**, an administrator of the organization removes someone's app when they lost their phone; the next time they sign in they set up a new one. It is recorded in the bitácora.
- The app's key is kept with the platform's secrets (in the Secret `rendimiento-sso-<id>-factors`, or in the Caja), never in the database; of the recovery codes only their SHA-256 is kept.

Whoever signs in first with a directory's password sets up the app. If a password may already be known to someone else, have the person sign in and set it up before giving them a role.

## Removing a connection {#removing-a-connection}

Like a forja, a connection that is the **only way in for an administrator** cannot be removed: Members and the API (`409`) say who would be left out. Link another account to them first, or give the role to someone else. Removing it takes away the roles its groups gave.

## Nothing external {#nothing-external}

A provider or directory counts as **outside** when its address is on the internet. In the mode [Nothing external](../environment/sin-nada-externo.md) such a connection is refused (its button no longer shows), and [What leaves here](../environment/deploy.md#what-leaves-here) on the Infrastructure page lists every connection with its address, so you can see at a glance that signing in stays home.

## An example in the cluster {#example-in-the-cluster}

`deploy/ejemplos/sso` has a Keycloak with a realm `casa` (the client `rendimiento`, the groups `casa-admins` and `familia`) and an OpenLDAP with the groups `desarrollo` and `operaciones`, to try both before connecting your own:

```sh
kubectl create namespace sso
kubectl -n sso create secret generic keycloak-admin --from-literal=password='<a password of yours>'
kubectl -n sso create secret generic openldap-admin --from-literal=password='<a password of yours>'
kubectl apply -k deploy/ejemplos/sso
```

Then:

1. In Keycloak (`https://sso.example.lan`, user `admin`), open the realm **casa**, create your users, put them in a group, and copy the client **rendimiento**'s secret from its **Credentials** tab.
2. In rendimiento, on **Members**, press **Connect an OpenID Connect provider**: issuer `https://sso.example.lan/realms/casa`, client `rendimiento`, the secret, domain `sso.example.lan`, and `casa-admins` → administrator, `familia` → guest. Press **Test**. Keep **Require that the provider asked for a second factor** on only after setting up OTP in the realm as in [Second factor](#second-factor).
3. For OpenLDAP, give `beto` a password (`kubectl -n sso exec deploy/openldap -- ldappasswd -x -D cn=admin,dc=example,dc=lan -W -S uid=beto,ou=people,dc=example,dc=lan`), then **Connect an LDAP directory**: address `ldap://openldap.sso.svc` with StartTLS off (it is inside the cluster), base DN `ou=people,dc=example,dc=lan`, service account `cn=admin,dc=example,dc=lan` with its password, domain `ldap.example.lan`, and `desarrollo` → collaborator. The first time `beto` signs in, rendimiento shows the QR code for their app.

Change `example.lan` to your own domain in `deploy/ejemplos/sso` first.
