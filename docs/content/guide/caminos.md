# Roads: an app's branches as caminos

The **Roads** tab of each app tells the last two weeks of its builds as a story. The default branch is the *camino real*, a dirt road running left to right from oldest to newest. Every other branch is a *vereda*, a path that leaves the camino real at the commit it started from and, once merged, comes back to it. Each run is a stop along the way.

The tab has two views, and remembers the one you chose: **Step by step**, which says what each branch waits for, and **Road map**, the drawing this page describes below.

## Step by step {#step-by-step}

Every change makes the same trip: its branch, its tests, a copy to try (in an app with [`previews:`](../future/previews.md)), the default branch and its release. The top says how many changes wait for you; with none, it shows the last one published. Each branch is a card: how it stands, one sentence with what it waits for, and a button for it.

| Group | What is in it |
|---|---|
| **For you to decide** | a run that failed, a branch that conflicts with the default one, one that passed and has no pull request (*Open the pull request*), one whose copy is ready (*Try the copy*), and a merge whose release failed. Dependency updates are folded apart |
| **On its way, by itself** | tests running, a copy being made, tested or measured, and a merge whose release is not out yet: nothing to do. Its steps show how far it is |
| **Published** and **left without merging** | folded, with how many: the last two weeks |

A collaborator does the rest from the card itself:

- **Ask for a fix**, on a branch that failed. What failed is already written; change it if you like. It makes an [encargo](agents.md) about that run, worked on the same branch. The [coding agent](agents.md#the-coding-agent) takes it by itself when the AI page lets it and it is cheap; otherwise the card says about how much it would cost, with **Send it to the agent**. From then on the card says who has it, or what it asks you. Then the tests run again, and nothing is merged without you.
- **Resolve the conflict**, on one that conflicts. It shows the lines of each side (the first three places of up to five files) and asks what to keep: both, the default branch's or this branch's. **Have the agent resolve it** makes the encargo with your choice. When both sides only added lines, **Join them and test** does it without an agent, as [Bring main in and test](#waiting) does.
- **Merge it**, where rendimiento merges [what a person approves](builds.md#merging-by-itself). It asks first, and says when no step tested part of the change or a check did not pass en seco. In other apps **Its pull request** opens it, and it is merged there.

If the agent cannot do it, the card says so and links to why; the branch stays as it was.

## What you see {#what-you-see}

| On the map | What it is |
|---|---|
| The **camino real** | the default branch; the stone markers (*mojoneras*) are days |
| A **vereda** | a branch. It leaves the camino real where it started (the merge base) and rejoins it where its pull request was merged. A stacked pull request, whose base is another branch, leaves and rejoins that branch instead |
| A whole **huacal** of maize | a run that passed |
| A broken huacal, maize spilled | a run that failed; the panel says at which step (`platform: tests`, `web: image`…) |
| A grey huacal | a cancelled run |
| A **market stall** on the camino real | a release that was deployed, with its number |
| A vereda that ends at a **sign** | a branch that was not merged: *waiting at the gate* while it ran in the last 48 hours or its pull request is open, *left on the way* after that |
| A dashed vereda | not merged (yet) |
| A **little house** at the end of a vereda, with a number | its pull request's [live copy](#live-copies); a dashed one is a short copy en seco. Choose it (or Tab to it) to go to its card |

Quiet stretches of time are shortened, so a busy afternoon gets more room than an empty weekend.

Tap a stop or a vereda to see its story in the panel: when it left and from where, its trips, how many times it stumbled, how long it took from leaving to merging, and a link to each run. With nothing selected, the panel sums up the two weeks: how many trips arrived whole, the typical life of a branch, how many branches passed on their first trip, the branches not merged, and the latest stumbles.

## Live copies {#live-copies}

An app with [`previews:`](../future/previews.md) has a section below the branches, **Copies to try · N of max**: at most `max` awake at once, one per pull request whose branch passed, and the short copies its runs make only to run their checks [en seco](tasks.md#dry-runs-against-a-copy) (they count toward `max`). The glance (*At a glance*) has a chip, **N live copies**, that leads here.

- **Its places:** those free are drawn too, for the next pull request that passes.
- **Memory and settings of the copies**, folded, with four figures: how many copies live of the app's `max`; the memory they hold (what their pods use, from the metrics server, or what they ask for when it does not say; the figure says which); the share of the cluster's memory that **all apps'** copies hold, against the 10% cap (on a computer there is no cluster to share); and the app's `keep` and `max`, which change in `rendimiento.yaml`.
- **Waiting for its certificate:** a copy can run and still lack the certificate that opens it with https. Its card says so and, when a try failed, at what time cert-manager tries again by itself (an hour after the first failure, two more after the second) and what the issuer answered. Its tests wait for it, up to three and a half hours, and run when it arrives; after that, **Make it again with the last commit** runs them. Meanwhile it can give its place to the next in line, like any other copy.
- **A card per copy:** its pull request's number, title and author, its address, the branch, commit and run it shows, its health, what it is doing now (*starting, loading data, testing, checking speed, all done*), its own tests' result (how many passed, and the names of those that failed) and its checks en seco, how long the paths in [`previews.speed`](../future/previews.md#speed) take beside the default branch, what is new and hard to use on the pages in [`previews.usability`](../future/previews.md#usability), with a picture, the memory it holds, and the day it is deleted (`keep` days after its last push, or when the pull request is merged or closed). A short copy's card is dashed and links to its run.
- **Waiting or asleep:** the pull requests in [line for a place](#line), in order, and the copies that sleep.
- **Deleted lately:** the copies of the last 7 days and why each went: merged, closed, no push for `keep` days, to make room among those asleep, or by a person.
- **Secrets:** a copy reads the Secrets the app's services name in its own namespace, and nothing copies them there yet, so the section names those a copy does not have (names only, never values): it starts, but what needs them does not work. On a computer a copy reads its app's own secrets.

A person who may merge (a collaborator or an administrator of the app) has a **⋯** menu on each pull request's copy: **Make it again with the last commit** (the branch's last run that passed; when the copy already runs it, its services restart), **Keep it 3 more days** (up to 30 days after its last push; the pull request's comment says the new day), **Put it to sleep** and **Delete it now**, which asks on the card itself. A deleted copy's comment says who deleted it; the sweep does not make it again, the branch's next push does. Each of them is in the bitácora; an agent's key cannot do them. Each branch with a live copy has a **live copy** badge in the panel that leads to its card.

### The line for a place {#line}

When more pull requests passed than copies fit (`max`), none is deleted to make room: the rest wait in line.

- **They enter by themselves,** in the order they passed, when a place is free or when a copy has been awake for 2 hours. That one goes to sleep: it stops using memory and keeps its database. A copy being tested, measured or explored is left alone.
- **Try this one now** does not wait: the copy awake longest sleeps for it, and the page says which. One that slept wakes with the data it had, without being made or tested again. If every copy awake is busy, it says so and nothing moves; try again in a few minutes.
- **Each has one turn per commit.** A copy that slept stays asleep until you wake it or its branch passes again, so the line always ends. With nobody in line, a copy stays awake.
- **Asleep, its address does not answer.** Up to 5 copies of an app sleep at once, since each keeps its disk; past that, the one asleep longest is deleted. The other rules stay: a copy goes when its pull request closes, or after `keep` days without a push.

A branch whose checks need the copy to run [en seco](tasks.md#dry-runs-against-a-copy) does not wait: one sleeps for it at once, unless all are busy, and then the run says those checks did not run.

### Trying several together {#together}

With more branches than places, **Try several together**, under the line, makes one copy with several of them. **Choose which** lists the branches whose last commit passed and that do not conflict with the default branch; dependency updates start unchecked. Up to 8 at once.

- **It merges nothing.** rendimiento joins them, on top of the default branch, in a temporary branch of its own. Your branches, their pull requests and the default branch stay as they are.
- **One that conflicts is left out,** and the page says with which. At least two must fit together.
- **They are tested together** in one run. If it passes, the copy takes one place, ahead of the line, and its card names the branches it carries. You can use it, explore it, put it to sleep or delete it like any other. No comment is written on their pull requests.
- **If it does not pass,** each one passed on its own, so one probably breaks something of another. The run says what failed; choose fewer to find which.
- **It is a picture of that moment.** When one of its branches gets a new commit, the page says so; join them again to include it. Joining others takes the place of these.

The temporary branch goes with the copy: when you choose **Stop trying them**, when all its branches are merged, after `keep` days, or a day after a run that did not pass. To merge, use each branch's own card.

## Telling the story {#telling-the-story}

**Tell the story** walks the two weeks: a burro with its load goes down every vereda that is on its way, stumbles (dust, spilled maize) where a run failed, every merge rings the camino real, and the caravan with its *arriero* reaches the market with confetti (or fireflies at night) at each release. Choose the pace (*stroll*, 3 minutes; *trot*; *gallop*, 45 seconds), pause it, or tap the strip under the map to jump to a date.

Drag to travel the road; zoom with the **+ / −** buttons or Ctrl and the wheel. The map keeps its shape at any zoom. It follows the day or night theme of the top bar, and holds still when motion is off.

## Open {#open}

Roads draws two weeks, so a branch that waits longer than that leaves the map while it is still open. The **Open** section, beside Runs, Roads and Releases under Deliveries, lists everything still open in the repository however old it is: each branch not yet in the default branch, and each open pull request, from a fork too. When Roads leaves some out, it says how many and links here.

| Column | What it says |
|---|---|
| **Branch** | its name and its pull request, if it has one (*draft*, *from a fork*) |
| **Last run** | passed or failed, with its number and the steps that failed |
| **Against the default branch** | how many days the branch has been open and how many commits the default branch moved on: *up to date*, *falling behind* after 2 days or *old* after 7, with what to do; *conflicts* when its pull request does not merge cleanly |
| **Encargo** | the encargo it was made for, from its name (`feature/encargo-59-…`) |
| **Moved** | its last run or, without runs, when its pull request was opened; after 30 days without moving it is **dormant** |

The filters show all, those **to move** (falling behind or old), those **ready to merge** (last run passed, no conflicts, not dormant), those **with a pull request** and the **dormant** ones. Dependency updates (Renovate, Dependabot) are hidden unless you ask for them. The longest still come first; you can turn the order around. A branch whose commits are all in the default branch already is not listed: it only waits to be deleted.

### A branch that waits {#waiting}

The longer a branch waits, the more it conflicts. Its days count from its first run or its pull request, whichever came first, and bringing the default branch in does not start them again. After 2 days with the default branch moving on it is *falling behind*; after 7 it is *old*, up to date or not. The notice on top counts them.

**Bring main in and test** saves you doing it by hand. It asks first, then adds a merge commit to the branch with what is new in the default one and starts a run. It never merges the branch into the default one or rewrites its history, but whoever works on it has to run `git pull` before going on. A yes given to the commit before does not count for the new one. If the app merges by itself, it may merge the branch once it passes.

If both sides conflict, the branch stays as it was, and the page says in which files and the commands to resolve it on your computer. On GitHub the merge is git's own. On other forjas a file both sides edited counts as a conflict unless both only added lines to it.

The button is for collaborators. It is not shown on a fork's branch, on a dependency update, on one in the integration queue, or on one an agent is working on: there, the agent reads the same warning in its encargo (`encargo_leer`) and in **Encargos** you see it on its row.

## Merging {#merging}

**Deliveries → Merging** measures what an app's branches go through before they are in the default branch: the last 30 days in five numbers, and twelve weeks of seven days.

| Number | What it counts |
|---|---|
| **Branches that conflicted** | branches with a conflict with the default branch, each once a period. rendimiento sees one when the forja refuses to merge a pull request, or when it tries the merge of a [delivered encargo](agents.md). Below, the files where most branches conflicted |
| **Branches merged** | by a person or by rendimiento, and how many came less than 35 minutes after the one before: those could hardly be tested on top of it |
| **Runs per branch merged** | the runs of a branch that started, up to its merge; a retry is the same run |
| **Runs for bringing the default branch in** | of those, the ones whose commit holds a newer commit of the default branch than the run before it, by a merge or by a rebase |
| **From ready to the default branch** | the median time from the run that passed to the merge. A run only for bringing the default branch in does not start it over |
| **Machine minutes a day** | the time of every step, on branches (with the integration queue's tests) and on the default branch |

Conflicts, merges and what each run holds of the default branch are kept since the release that brought this section. What was not written down before cannot be rebuilt, and the page says since when: **—** means there is no data, never zero, and **≥** means at least, for a period only partly kept. Runs and minutes were always kept, so those go further back, though a branch's runs are only counted once its merge is known.

Agents read the same numbers in `app_estado`, field `integracion`, with the last seven days and the first five files and branches; a `null` is a number not known.

## Where the data comes from {#where-the-data-comes-from}

- **Runs** come from rendimiento's own database: every run of the last 14 days, with the steps that failed and the release it made.
- **Branches** come from GitHub, through the app's installation: the 100 most recently updated pull requests (merged or not, their base branch) and, for each branch, the commit it started from. For a merged branch that is found against the base just before the merge (the first parent of its merge or squash commit), since afterwards the base already contains it.
- What GitHub said about commits never changes, so it is remembered; the whole history is rebuilt when a newer run appears, or after two minutes. At most 60 branches, the most recently active, are looked up.
- If GitHub cannot answer, the tab still draws what it knows and says some branches may lack their pull request or starting point.

## In the code {#in-the-code}

| What | Where |
|---|---|
| Runs with their failed steps and release | `store.RunHistory` |
| Branches, forks and merges from the runs and GitHub | `internal/caminos` (`Build`) |
| GitHub calls and the cache | `platform/caminos.go` (`Platform.Caminos`), `github` (`RecentPullRequests`, `MergeBase`, `FirstParent`) |
| The API | `GET /api/apps/{app}/caminos` |
| The canvas and the panel | `web/src/components/caminos.ts`, `caminos-tab.tsx` |
| Open branches and pull requests, however old | `internal/abiertas` (`Build`), `platform/abiertas.go` (`Platform.Abiertas`), `store.LastRunByBranch`, `GET /api/apps/{app}/abiertas`, `web/src/components/abiertas-tab.tsx` |
| Conflicts and rounds before a merge | `internal/vueltas` (`Medir`), `platform/vueltas.go`, `store/vueltas.go` (tables `ramas_integradas`, `choques_vistos`, `choques_resueltos`, column `runs.base_main`), `GET /api/apps/{app}/vueltas`, `web/src/components/integracion-tab.tsx` |
| The live copies: what each runs, its memory, those deleted and why | `platform/copias_vista.go` (`CopiasOf`, `RemakeCopy`, `ExtendCopy`, `DeleteCopy`), `store.Copias` (table `copias`) |
| How long a copy's paths take, and the default branch's | `platform/velocidad.go`, `internal/velocidad` (`Medir`, `Comparar`), `store.SaveVelocidad` (table `velocidad`) |
| What is hard to use on a copy's pages, and only what is new | `platform/usabilidad.go`, `internal/usable` (`revisar.js`, `Parse`, `Compare`), `store.SaveMirada` (tables `usabilidad`, `usabilidad_capturas`) |
| Exploring a copy or the published site, and what was found | `internal/explora` (`explorar.js`), `platform/explorar.go`, `agentes/explorador.go`, `api/exploracion.go`, `store/exploraciones.go`, `web/src/pages/Explorar.tsx` |
| Their API | `GET /api/apps/{app}/copias`; `POST …/copias/{n}/rehacer`, `POST …/copias/{n}/extender`, `DELETE …/copias/{n}` |
| Their section | `web/src/components/copias.tsx` |
