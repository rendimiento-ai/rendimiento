# A tour of the UI

The dashboard is at **https://rendimiento.example.com**. You sign in with GitHub; only [members](../guide/members.md) get in, each with a role. The bar has every page, in groups ([The top bar](#top-bar)).

```mermaid
flowchart TB
    top[Top bar] --> apps[Apps /]
    top --> num[Numbers /numeros]
    top --> svc[Services /services]
    top --> add[Add-ons /addons]
    top --> env[Environment /environment]
    top --> seg[Security /seguridad]
    top --> infra[Infrastructure /infraestructura] --> nodo[Node page /infraestructura/nodos/:name]
    top --> new[New app /new]
    apps --> app[App page /apps/:name]
    app --> gl[At a glance]
    app --> mesa[Work board /apps/:name/mesa]
    app --> ov[Services /apps/:name/overview]
    app --> runs[Runs] --> run[Run page /apps/:name/runs/:id]
    app --> rel[Releases]
    app --> set[Settings]
    add --> det[Add-on page /addons/:name]
```

The band at the foot of every page says which rendimiento answers, for anyone signed in: its version (or the commit it was built from), the system its program is for, and whether it runs on a computer or on a Kubernetes cluster, as in `v0.2.1 · Linux arm64 · on a computer`. Give that line when you report something.

## The top bar {#top-bar}

The same bar is on every page. Its groups open a short list of their pages; the one you are in is lit:

- **Apps**: My apps, New app, AI agents, Universe, Services (operators, on a cluster) and [Numbers](#numbers), which holds the use of the interface and the señales de vida too.
- **Environment** (operators): its state, updates, [add-ons](#add-ons), connections, backups and settings.
- **[Infrastructure](#infrastructure)** (operators, on a cluster): nodes, capacity, network and services.
- **Ruta**: what waits for your word, the encargos, the agents and the journal.
- **The plaza**: Problems, with how many are open (operators), [Security](../guide/agente-seguridad.md), To merge, Bitácora (not guests), Market, Mail and the technical log (operators).
- **Access and accounts**: Members, Permissions, Keys and your accounts.

After them come the **Guide** (the page of this book about where you are), the search, the bell, day or night, the colors, the movement, the hummingbird that answers questions, and your account. Under each page's title are the sections of its group.

- **The search** finds, as you type, apps by their name or repository, runs by their number or branch (among the last ones of your apps, or any number you type), pages by their name, every **setting and place** of rendimiento by any word for it (*keys*, *Cloudflare* or *mail* find Environment → Keys, *capacity* or *memory* the Capacity), each with a **Book** link to its page of the book, and the **book's sections** by their heading, which open the book there in another tab; in your language and with or without accents. Press **/** on any page to go to it (not while writing in a box), the arrows to move, **Enter** to open the first result, **Escape** to empty it and close it. The Apps page also has a box of its own, which filters its cards.
- **Your account's menu** has who you are (it opens Members), the **organization** (a list when you belong to more than one), the **theme** (day or night, the family of colors and the movement), the **language** and the flag, **Your accounts** (how you sign in), **My comments** (what you wrote to the team, and its answers) and **Sign out**. Escape or a click outside closes it; the arrows move between its rows.

On a phone the groups are one or two short rows under the brand, the sections open from **Change**, and the theme and the movement are in your account's menu.

Whoever has not signed in sees a shorter bar on the public pages (the presentation, sign in, ask for access, setup, a public comment), with the town below it.

## Apps

The home page says in one sentence, under its title, how everything is: how many apps require attention and how many runs are in progress (and petals fall when an app gets a new release while it is open).

Then **Today in the team**, with yesterday's numbers in one line (*Yesterday: 68 runs, 13 of them failed ▸*): touch it and [the day's scoreboard](../guide/ai.md#the-days-summary) opens in place; **Fold it** closes it. Under it, three cards of the same size (one under another on a phone), with their count when it is more than one:

- **In progress**: up to three runs queued or running, with the step at hand (or how many go at once) and how long it has run, and a link to follow it. It updates by itself. When nothing runs, the last run that ended.
- **Waits for your review**: what the apps' [work boards](#the-app-page) have on your turn, the apps with the most first, each a door to its board.
- **Requires attention**: the apps with a check down or failing workloads, whose last release failed, or none of whose runs passed yesterday, each with why and a way to it.

**All the apps** has the filters with their count (*All of them*, *Healthy ones*, *Attention*, *With activity*, and *The last one failed* when some did) and a search box of its own, by name, repository or address (the page's address keeps it, `?q=`); a line says how many match, with **Clear the search**. Each card has the app's flower in its pot (withered when it requires attention, a bud before its first release), its release and when it last ran, its state, its last run (it opens the run), a sentence on what it does now, and its **availability of the last 24 hours**: one bar per hour, from the checks rendimiento makes (green when all answered, amber when some failed, red when most did, hollow when there were none), with how many checks there were and the time under which 95 of every 100 answered. At its foot, how many services it has, **Runs** and **See the summary**; the arrow opens its public address. States update live.

**Visits and deliveries** has the visitors of the last seven full days, with the detail by app behind **Visitors by app** (where [Umami](../guide/visits.md) is set up), and the runs of the last summarized day by hour, the hours with failures in red; operators also have the last 30 days there. Each block folds under its name. At the foot, one quiet line: the week's visitors (it opens [Numbers](#numbers)), how many of yesterday's releases stayed healthy (it opens the scoreboard) and, for operators where it is set up, the [Mercado](../guide/mercado.md).

Only what is urgent sits above it all: the environment's warning, when the cluster has one. The rest of what used to be notices here (changes to production waiting for approval, a new version of rendimiento, the señales the first time) is in the bell.

### Customize {#customize-home}

**Customize**, beside *Today in the team*, opens a list of the home's sections, each with a switch: In progress, Waits for your review, Requires attention, All the apps, Yesterday's scoreboard unfolded, Visits, Deliveries and the petal rain. Drag a row to change the order, or use its arrows (they work from the keyboard too); the page changes as you go. **Save** keeps it for you, on the server, so your phone shows the same in every organization you belong to; **Cancel** leaves it as it was; **Back to the usual** forgets your own and shows the default. An administrator of the platform also has **Make this the default for everyone**: what people who never customized their home see (and **Back to the built-in default**). Out of the box everything is on but the scoreboard, which stays folded. Whoever saved their own home, or has a default an administrator set, keeps it as it was.

## Numbers {#numbers}

Explore the last seven full days of [Umami](../guide/visits.md) by app and day. Expand **Visitors** to compare rolling totals. Operators can also review the last twelve weeks of deliveries and [interface usage](../guide/uso.md).

## New app

Four steps, in a bar at the top, with the step's card and, beside it, a seedbed whose plant grows with each one. You can go back to an earlier step without losing what you typed, until the app is created.

1. **Code**: every repository the GitHub App can see, and those of the other forjas you connected, with a filter. Picking one runs detection on it. With nothing of your own to deploy yet, the seedbed (and the empty Apps page) links to **the example**, [rendimiento-ai/hola](https://github.com/rendimiento-ai/hola): one page served by nginx, which GitHub copies to your account.
2. **Adjustments**: the app's name and, for each detected service, its port, instances, health check path, public URL (subdomain plus zone), size and **Needs** (PostgreSQL, Redis, or another service picked from the catalog; pre-ticked when the code uses a client library for them). **More options** unfolds storage, secrets, tests and environment variables. If the repository has no Dockerfile, **How to build** lets you choose between **building from source** (Railpack, recommended) and **adding a generated Dockerfile**. If something is already running in the target namespace (deployed by ArgoCD or by hand), a migration panel offers to **take it over** in place. What was found in the code is in the seedbed's fold.
3. **Final check**: what will be created, service by service, and what happens in the repository. Nothing is created before this step's button. For a new repository, rendimiento opens a pull request adding `rendimiento.yaml` (and a Dockerfile if you chose one); the PR is built and checked, and **merging it deploys**. For a repository that already has `rendimiento.yaml`, the first build starts immediately.
4. **First run**: how the app's first run goes, with the links to it, to the app and to the pull request.

## The app page

Its sections go in six tabs, each a single question (an address of each section still opens it, under its tab): **Today** (*At a glance*, with the app's figures), the **Work board** (which opens first for whoever chose the technical side), **Deliveries** (*Runs*, *Roads*, *Open branches*, *Merging*, *Releases*: it opens on Runs, and then on the section last seen on this device; it says so when the last run failed), **Running live** (*Services*, *Reliability*, *Visits*), the **Notebook** and **Settings**. On a phone they open from **Change**. The scene on top follows the tab, and an app that does not answer has its lanterns out. Back from a run, its list comes back with the same filter and at the same place.

**At a glance**
:   What most people need, opened first. Its head, the width of the card: a cempasúchil that is open and breathing while the app runs, draws its petals in when it is slow or fails now and then, and withers when it does not answer (a green bud before its first release); a hummingbird flies by while an agent works on the app. Beside it, its state in a word, a sentence from [the day's summary](../guide/ai.md#the-days-summary), the addresses where the app answers (each a link), how fast it answers, how many changes the week had and the share of the week it was online, and the buttons **Build now** (not for guests) and **See runs**. Below, three columns, side by side on a wide screen and one under another on a phone. **Now**: each run going on for the app, with its branch, its steps as bars, the step it is on and for how long, and a link to it (or one quiet line when nothing runs); then **Waiting for you**: a publication that failed, and the work board's *Your turn* lines (a pull request that passed or failed, a conflict, work of agents waiting for review), each a door to the board. **This week**: one dot per day (green, amber when it was slow, red when it did not answer for a while) with a line on the worst day, and its visits of the last seven days as bars, with the visitors and how they compare with the week before. **The latest** is its diary: runs, releases and encargos with the time, and the day it was born; under it, while its numbers are missing (no uptime checks yet, visits off, no preview copies), cards with the steps that bring them, each leaving when it is done. Branch names here and on the other tabs are links to the branch on GitHub. **See the details** goes to the work board; **Show me the technical side first** makes the work board open first on this device. With movement off, the flower, the bird and the bars hold still.

**Work board**
:   Everything open in the app, in one list: each line of work is a branch with its pull request, its last run and the encargos about it (or an encargo with no branch), with what it needs and one link to do it. **Your turn**: a branch that passed and can be merged (or that GitHub will not merge without a review), one that conflicts with the main branch, one that failed with nobody on it, an open pull request never tested here, and work an agent delivered for your review. **Working**: a run going on, or an agent that has the encargo. **Spare: can be closed**: an open pull request with the same commit as another (the older one, or the merged one, is the original), and a branch that failed more than a week ago with no pull request. **Merged today**: what went in during the last day. A spare line has **Close** (its pull request is closed without merging, and its branch deleted) or **Delete the branch**; it asks first, and rendimiento never does it by itself. The home page says how many things wait for you in each app, with a link to its board. At the top, **What shall we change?** turns what you write into an encargo about the app (its first line is the title), with ideas a tap away; an agent takes it from there. Agents read the same board with `mesa_leer` before opening a branch.

**Services** (under Running live)
:   One card per service: ready replicas, public URL, DNS and certificate status, the running image. **Provided for this app** shows the database and cache from `needs:`, which services use them and how to connect from your machine. **Dependency updates** is the per-app Renovate switch. **Resources** is a live tree of the Kubernetes objects (Deployments, pods, Services, Ingresses) with their health.

**Runs**
:   Every CI run, [by branch](../guide/builds.md#runs-by-branch) first: one row per branch with the state of its last run and its runs as dots, what is your turn first (to review, what failed, to merge), then what runs or waits, and the merged ones folded. Open a branch for its last run's steps, its runs and its next step. **All runs** is the flat list (commit, branch, status, duration), with filters by [kind of branch](../guide/builds.md#kinds-of-branch): the main branch, with a pull request, fixes, features, releases, dependencies, other branches. A search finds a branch, an encargo or a pull request in both. **Run** starts a build of the default branch by hand. Under the list, **which nodes its steps run on**: one row per node with its steps, failures and the minutes a test and a build take there in the last 7 days, and **what stands out**, from the figures only (no AI): a step that fails on one node and passes on the others (with its runs), a step that takes three times as long or more on one node, and a node where nothing failed.

**Run page**
:   On top, how it goes, its branch and commit, and four figures: how long it took, the steps done, how many ran at once and the nodes at work. Below, its steps, three ways (the switch remembers your choice in this browser): the **Timeline**, every step in its lane across the run's time, with the place it arrived in, how long it took and the node it ran on (with its architecture; an image built for two shows the node of each half), a dotted stretch before the ones that waited; **By node**, the same steps under the node each ran on; or the **Threads**, the run as a weaving, where a thread leaves from the change for every step that waits for nobody, each as long as its step took, and a step that waits for others starts at the knot of their threads. While the run goes, the bars and threads of the running steps grow and shine, a finished one stops where it arrived, and a faint dashed mark shows where each step finished the last time a run of the same kind passed. The page catches up by itself when the connection drops or the phone puts it to sleep. Tap a step and its live log opens right under its lane (tap it again to close it), with its duration and, for builds, the image digest and the BuildKit daemon that built it. Reused steps show which release they came from.

**Releases**
:   Every release with its commit and images; **Roll back** to any of them.

**Settings**
:   Set the values of the secrets the app declares (they never go to git), and the **Danger zone**: *Disconnect* (stop managing, leave everything running) or *Delete* (after showing exactly what would be removed: namespace, volumes, secrets).

## Services

Every Service in the cluster, a card each, in three groups:

- **Your apps & add-ons**: what rendimiento deploys;
- **Elsewhere in the cluster**: deployed by ArgoCD, Helm or `kubectl`;
- **Cluster internals**: ingress, certificates, storage, CI.

Within each group, services are sorted by what they do: Databases, Caches & queues, AI, Storage, Monitoring & analytics, Web & APIs, Developer tools, Platform, and each card says how many of its pods are ready. The search looks across every group. Open a card and its page shows **where it comes from** (app, repository folder, image, ArgoCD app or Helm release), **what it exposes** (ports, public URLs, LAN address, health check, endpoints), **how to connect** (addresses and a `rendimiento.yaml` snippet to copy) and **who uses it** (found from other workloads' environment variables).

## Add-ons

A card for each add-on, with a search box and filters; a card opens its page.

- **Installed**: each installed add-on with its phase (*In sync*, *Changes waiting*, *Review needed*, *Error*, *Suspended*) and source (those in *Error*, *Review needed* or *Changes waiting* come first, and **Needs review** finds them). Choosing one shows what a sync would change, object by object with diffs; its Helm hooks and their recent runs; and buttons to **Sync**, **Suspend**, **Edit definition**, **Stop managing** or **Uninstall**.
- **In the catalog**: Longhorn, Hajimari, Uptime Kuma, CloudNativePG, *any Helm chart* or *manifests from a git folder*; choosing one opens its short form, with a YAML box to override any chart value. Installing commits a file to the gitops repository.
- **Built in**: Renovate, with its schedule, repositories, configuration and run history.

## Environment

Everything rendimiento depends on, checked live. Its first sentence says how it goes, and it has six sections:

- **Status**: the nodes ready, the apps online, the platform's version and the open notices. Below, a strip for each thing that needs you, with its action; **the street of the nodes**, a house each (lit windows are how busy its processor is, the smoke says it is working hard, the clock is on the one in charge): press one for its processor, its memory and what ran on it today, and from there open its page in [Infrastructure](../environment/deploy.md#capacity). At the end, **Every check** (cluster, networking, TLS, build, integrations), each OK, *Attention*, *Missing* or *Error*, with its details and a **fix** when something is wrong.
- **Updates**: the version that runs, the newest one, whether `make deploy` is needed, and the button to update. With no internet, [Import version](../environment/importar.md).
- **[Add-ons](../guide/addons.md)**: what is installed in the cluster and what you can add.
- **Connections**: the code, DNS, certificates, email, the builder, the images, the backups and the AI. Each one opens with its checks and what can be done there: the public IP and **Update now** for DNS, **Send test email** for email, the code hosts you connect.
- **Backups**: the restore drills of each database, and where the copies are kept.
- **Live settings** (administrators): keys and providers, isolation and quotas, the honeytokens and the mirror of OSV.

## Infrastructure {#infrastructure}

On a cluster, **Infrastructure** shows the machines and what they carry. Above, how many nodes are ready, the pods, the CI steps of your organization going now and the nodes with their memory at 85 % or more. It has three sections:

- **Nodes**: each node with its processor, its memory, the memory its pods reserve and how many pods it has; what is wrong with it is said in words. Choose which to see (the ones that take runs, the ones with notices, the [«a ratos»](../environment/deploy.md#nodes-a-ratos)) and their order; **Check again** asks the cluster now. Below, [the infrastructure agent](../environment/deploy.md#the-infrastructure-agent).
- **Capacity**: the runs of your organization going now against how many fit at once, each step with a link to its run; how the storage and the backups are; and [which nodes take runs, with the limits](../environment/deploy.md#capacity).
- **Network and services**: what the platform uses inside your network and outside, and whether builds are isolated; for administrators, [what leaves here](../environment/deploy.md#what-leaves-here) with its test, and [your own servers](../guide/servidores.md).

Press a node for its page: its size, its use, whether it takes runs, what it reserves, what ran on it in the last 7 days compared with the others, and what the infrastructure agent saw there. A node «a ratos» has its switches there.

On one computer there is no such page.

## Setup

The very first visit, before a GitHub App exists, shows the one-click setup: rendimiento sends GitHub an App *manifest*, GitHub creates the App and redirects back with its credentials, which are stored in a Kubernetes secret. See [How the platform is deployed](../environment/deploy.md#the-github-app).
