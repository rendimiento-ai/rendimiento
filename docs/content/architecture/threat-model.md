# Threat model {#threat-model}

rendimiento wants to be the control plane agents deliver software through, and that is worth something only if it can be trusted. This page says who it defends against, what each piece protects and what it does not, what is not covered today, and what whoever installs it has to do. It reads with the [security model](security.md), which says how each piece works. Each claim was checked in the code; what is not built yet is named with the encargo that builds it.

## Who attacks, and what they want {#attackers}

| Who | What they want, or do by mistake | The first defenses |
|---|---|---|
| **An agent that gets it wrong** | well meant: deletes what it should not, pushes to the default branch, runs a branch over and over, spends money | [its key's permissions](../guide/agents.md#permissions), its own branch, the brake at twice its estimate, [the bitácora](security.md#the-bitacora) |
| **An agent with planted instructions** | a repository, a log, an issue or a page tells it to send secrets out, reach other apps or the cluster | [the sandbox](../guide/agents.md#the-sandbox-security), [honeytokens](security.md#honeytokens), Ruta entries are [notes, not orders](../guide/ruta.md#safety), actions with effect need a person's yes |
| **A person with a stolen key** | an agent key, a session or a GitHub account used by someone else | keys stored hashed, expiring and revocable; sessions hashed, 7 days; [roles and organizations](../guide/members.md#organizations); the bitácora |
| **A dependency with bad code** | a package or base image that runs code in CI, or in production with the app's secrets | [CI isolation](security.md#isolation-of-untrusted-code): no credentials, no cluster, no home network |
| **Someone from outside** | the web interface, the webhooks, the apps' addresses | [the web surface](security.md#the-web-surface): GitHub sign-in, signed webhooks, cross-site requests refused |

## What each piece protects, and what it does not {#pieces}

### Agent keys and permissions {#keys-and-permissions}

**Protects.** A key is random, shown once, stored only as a SHA-256 hash, always expires and can be revoked. Its role says whether it writes; it can be limited to some apps, and another organization's apps do not exist for it. Each key has its own permissions: seeing the platform, the infrastructure and the copies, and actions with effect (running a branch, retrying a run, restarting a service), which a person allows one use at a time. Every call, allowed or refused, goes to the bitácora. The Ruta refuses text that looks like a secret. No key runs CI on the default branch, and none deploys or rolls back without a person's approval.

**Does not.** Whoever holds a key is that key until it expires or is revoked: nothing tells a stolen key from its agent. A collaborator's key writes the Ruta and asks for permissions; a person still has to say yes.

### The sandbox {#the-sandbox}

**Protects.** The coding agent's commands run in a pod with no identity (no service account token, no secrets after the clone), not root, no capabilities, seccomp, a deadline, and a network policy that reaches only DNS and the public internet: not the cluster, the nodes, your network or cloud metadata ([how](../guide/agents.md#the-sandbox-security)). CI steps are kept apart the same way, with a clone token for their own run and BuildKit.

**Does not.** It shares the node's kernel unless a RuntimeClass (gVisor, Kata) is installed and set (`CODER_SANDBOX_RUNTIME_CLASS`). It reaches the public internet, so what it holds (the repository, its changes) could leave. BuildKit runs privileged.

### Honeytokens {#honeytokens}

**Protects.** Every call to a model is checked first: a conversation that holds one of the strings that only lie where no agent should look is cut before the model reads it, its encargo stops, and a person is told. A decoy agent key presented to `/mcp` is refused and reported, which reaches agents outside the platform too ([how](security.md#honeytokens)).

**Does not.** An agent that goes straight to a path it already knows, or runs a script without looking around, never sees one; nor one it encodes before reading it back. The platform's are seeded in one place today.

### The coding agent's branch {#the-agents-branch}

**Protects.** The coding agent works on the encargo's own branch (or the failed run's branch), never on the default one; its work is merged by a person, or by the app itself once its run passed when its Settings say so.

**Does not.** That is the agent's code, not a wall: it writes through the forja's app (the GitHub App, say), whose token could push to the default branch. What stops that is the forja's branch protection, which is the installer's ([below](#installer)).

### Git access for agents (encargo 115) {#git-access}

**Protects.** [Git through rendimiento](../guide/agents.md#git): an agent clones and pushes at `/git/<app>` with its agent key, and the platform's own credential goes to the forja. A push to the default branch, a tag or any ref that is not a branch is refused before it reaches the forja, and every push goes to the bitácora with the key, its cargo and its encargo.

**Does not.** It works only once the agent's machine has no other way in: an agent that still holds an SSH key or a personal token pushes around it. Taking those away, and protecting the default branch on the forja, are the installer's ([below](#installer)).

### Written policies (encargo 116) {#policies}

**Not built.** What goes out by itself is an app's setting today (it merges by itself or not) plus a person's yes for actions with effect. Encargo 116 writes per app what goes out alone and what needs one or two people.

### Signed provenance and admission (encargo 117) {#admission}

**Built.** The platform signs every image it builds, and each release's images again, with its own key and their provenance (app, commit, branch, run, encargo, agent, the policy that let it out). A webhook it keeps sends each pod of an app's namespace to it first: an image it neither signed nor released is warned about (`ADMISION_IMAGENES=avisar`) or refused (`rechazar`). With the platform down, pods are let in. The registry still takes images without credentials, but an image pushed there unsigned does not run in an app's namespace once on `rechazar`. [Signed provenance and admission](../environment/procedencia.md) has the details and what it does not cover.

### The chained bitácora (encargo 119) {#bitacora}

**Built.** Every change by people and every tool call by agents is a row, and each row carries the hash of the one before it, per organization: a row changed or removed breaks the chain. Every hour the platform signs the chain's tip with its own key and keeps it in the log archive, outside the database, so rewriting the whole chain or removing its last rows shows too. The Bitácora page, the Environment page and `bitacora_verificar` say where it broke ([how](security.md#the-bitacora)).

**Does not.** The actions of the last hour, until their tip is signed. Whoever has the cluster can read the signing key and sign a rewritten chain: copy `bitacora/` from the bucket where they cannot write. Without the log archive nothing is signed. Some automatic actions of the platform itself (a rollback after a failed verification, Renovate) are not in it yet.

### Nothing external (encargos 110 and 111) {#nothing-external}

**Built.** The platform talks to the forja, the AI provider an organization chose, email and DNS providers. [What leaves here](../environment/deploy.md#what-leaves-here) on the Infrastructure page lists each, says whether it is local or external, and tests from a pod what really gets out. With [`NADA_EXTERNO=1`](../environment/sin-nada-externo.md) the platform starts without any of it, refuses to use it and says which; an optional NetworkPolicy closes the platform's namespace to the internet. People without a forja of their own sign in with your own [OpenID Connect provider or LDAP directory](../guide/sso.md) (encargo 113).

**Does not.** Builds still reach base images and package registries outside (encargo 114). Which AI sees each app's code is encargo 120.

### Secrets {#secrets}

**Protects.** Never in git in plain text, never in the platform's database in plain text, generated where possible, short-lived tokens, not logged ([how](security.md#secrets)).

**Does not.** On a cluster they are Kubernetes Secrets, which the cluster's datastore keeps in plain text unless its encryption at rest is turned on: the Environment page says whether it is, and [how to turn it on](security.md#encrypting-secrets-at-rest). Agents read secrets' names, never their values, and every MCP answer strikes out what looks like one; a value printed in a shape it does not recognize would still pass.

## Not covered today, said plainly {#not-covered}

- **Whoever has the kubeconfig, or root on a node, has everything**: the cluster, its secrets, the database. rendimiento does not defend against them.
- **The sandbox and CI steps share the node's kernel** by default: a kernel exploit reaches the node.
- **BuildKit is privileged**, and an escape from it reaches its node.
- **One service account** manages every organization's namespaces: the boundary between organizations is the platform's code, not Kubernetes ([organizations in the cluster](security.md#organizations-in-the-cluster)).
- **The registry** takes images without credentials; what runs in apps' namespaces is checked only once [admission](../environment/procedencia.md) is on `rechazar`, and only while the platform answers.
- **An agent that still holds its machine's git credentials** pushes around rendimiento: [git through rendimiento](../guide/agents.md#git) works once they are taken away.
- **Secrets at rest** depend on the cluster's datastore encryption, which is the person's to turn on (the Environment page says whether it is).
- **What an agent reads goes to its model**: the AI provider an organization chose sees the code and logs its agents read (encargo 120).
- **Backups stay in the cluster** (encargo 123).
- **The bitácora's last hour** is not yet signed outside the database, and whoever has the cluster holds the key that signs it.

The list of [known gaps](security.md#known-gaps) has the rest, in order.

## What whoever installs it has to do {#installer}

1. **Protect the default branch in the forja.** Require pull requests and passing checks for the default branch of every app's repository, and do not let the platform's app bypass the rule. rendimiento merges through pull requests, so it keeps working; the rule is what stops a token that pushes straight to it.
2. **Encrypt secrets at rest.** Turn on the cluster's encryption of Secrets (on k3s, `--secrets-encryption`: [how](security.md#encrypting-secrets-at-rest); the Environment page checks it), and keep the platform's own sealed with `SECRETS_KEY_FILE` where it applies.
3. **Take git credentials away from agents' machines.** An agent outside the platform pushes with whatever it finds: an SSH key, a personal token. Give it an agent key only, limited to its apps, and [git through rendimiento](../guide/agents.md#git).
4. **Keep the kubeconfig and the nodes to people.** Never mount the kubeconfig in a pod, a CI step or an agent's machine.
5. **Give the sandbox a kernel of its own** where you can: gVisor or Kata on the worker nodes, and `CODER_SANDBOX_RUNTIME_CLASS`.
6. **Keep builds off nodes that cannot enforce network policies** (`BUILD_EXCLUDE_NODES`, or the Environment page).
7. **Copy backups off the cluster.**
8. **Leave the honeytokens on** (`TRAMPAS`), and test the cut on the Environment page after an update.
