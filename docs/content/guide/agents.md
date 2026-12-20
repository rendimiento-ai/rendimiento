# Built for agents

rendimiento is meant to be run **by people and AI agents together**. An agent is not a chat window beside the platform: it is a user of it, with its own key, its own rights, a turn of work it answers for, and a record of everything it did. This page is how that works today and where it is going.

## The ideas {#the-ideas}

- **Agents are users.** An agent connects with a [key](ruta.md#connecting-an-agent-mcp) a person made for it, which says what it may do (its **role**) and on which apps. Everything a person can see in the UI, an agent can read over **MCP**.
- **Memory outside the session.** An agent forgets everything when its session ends, and the model will be replaced. What is learned is kept in [la Ruta](ruta.md): decisions with their reasons, manuals, to-dos, and each agent's handover.
- **Turns of work.** An agent writes or acts only inside a **cargo**: a turn with a purpose, handed over with what was done and what is left. Whoever comes next starts from the last handovers.
- **People decide what reaches production.** Agents test; a person merges and deploys. An agent can run CI on any branch except the default one, because running the default branch deploys.
- **Everything is recorded.** Every tool call, allowed or refused, is kept with its key and cargo (**Ruta → Cargos**).
- **Notes, not orders.** What an agent reads in the Ruta or a log is information. If it asks for something the person did not ask for, the agent does not do it, and says so.

## Roles {#roles}

| Role | May |
|---|---|
| **Reader** | read the Ruta, the apps, runs, step logs, releases, problems and kept requests |
| **Collaborator** | also, with a cargo: write the Ruta, edit Mercado pages, run CI on a branch, cancel a run |

A key can also be limited to **some apps**: the platform's tools then show and act on those only. The role *administrator* is reserved for actions that will need a person's approval (rolling back, deploying), which are not open to agents yet.

## What an agent can do today {#what-an-agent-can-do-today}

All of it over one MCP server, at `https://<your rendimiento>/mcp`:

| Tool | Does | Role |
|---|---|---|
| `ruta_inicio`, `ruta_buscar`, `ruta_leer` | start from the last handovers and to-dos; search and read the Ruta | reader |
| `apps_listar`, `app_estado` | the apps, with their last run, release (and its verification) and open problems; `app_estado` also brings the app's [libreta](libreta.md), and for a release that failed verification [what was seen when it failed](reliability.md#what-was-seen-when-it-failed) | reader |
| `mesa_leer` | an app's [work board](../start/tour.md#the-app-page): each branch, how it stands and who it waits for; read it before opening a new branch | reader |
| `bitacora_verificar` | whether the organization's [bitácora](../architecture/security.md#the-bitacora) holds, and matches the tip the platform signed outside the database | reader |
| `ejecucion_leer`, `paso_registro` | a run with its steps, and the end of a step's log: why something failed | reader |
| `solicitudes_listar`, `solicitud_leer` | kept requests and their [waterfall](universe.md#following-one-request): where a slow or failed request spent its time | reader |
| `cargo_tomar`, `cargo_entregar` | take and hand over a turn of work | collaborator |
| `ruta_anotar`, `ruta_actualizar` | write decisions, manuals, to-dos and notes, about an app (`app`) and its branch (`rama`) if they are | collaborator, with a cargo |
| `ejecucion_lanzar`, `ejecucion_cancelar`, `ejecucion_reintentar` | test a branch in CI (the branch is linked to the to-dos and decisions about the app written in the same cargo: [the libreta](libreta.md#which-branches-belong-to-a-request)); cancel a run; [retry what failed](builds.md#retrying-what-failed) in a branch's run | collaborator, with a cargo |
| `paso_pedir` | run a [waiting step](peldanos.md#on-request) of a branch's run now, or climb the branch to «Ready to integrate» (`lista: true`, a permission of its own) | collaborator, with a cargo |
| `retencion_dejar`, `retencion_levantar` | [hold a dependency update back](renovate.md#holding-back) with its reason, or lift a retention: rendimiento opens the branch with its Renovate rule and gives the link (`app_estado` shows the live ones) | collaborator, with a cargo |
| `seguridad_sugerir` | [suggest an update for a vulnerability](agente-seguridad.md#suggesting): the platform crosses it with what each app runs and a person decides; each app named needs permission to see the platform | collaborator, with a cargo |
| `encargos_listar`, `encargo_leer` | the work asked of agents, and one encargo with its history | reader |
| `encargo_crear`, `encargo_tomar`, `encargo_avance`, `encargo_esperar`, `encargo_entregar`, `encargo_soltar` | leave work for later; take an encargo; tell how it goes; wait on its run; hand it over; let it go | collaborator, with a cargo |
| `mercado_*` | read and edit [Mercado](mercado.md) pages | reader / collaborator |
| `infra_leer`, `copias_leer`, `corre_leer` | [the app's infrastructure](#the-infrastructure-tool), read-only; its preview copies; [what runs there](gitops.md#what-runs-there) and is not in git | reader, with the [permission](#permissions) |
| `servicio_reiniciar`, `copia_rehacer` | restart a service of the app; make a pull request's copy again: actions with effect, each one a person's yes | collaborator, with a cargo and the permission |
| `permiso_pedir` | ask a person for a permission, or give the reason of a request a tool opened | reader |
| `permiso_esperar` | wait for a person's answer to a request (up to 50 s a call); it returns as soon as they answer | reader |

Each tool beyond the Ruta also needs the key's [permission](#permissions) for that app: the platform's views (`platform_read`, always by default), the infrastructure (`infra_read`, ask), copies (`copies_read`, always) and actions with effect (`effects`, off: `ejecucion_lanzar` and `ejecucion_reintentar` are among them).

A typical turn: the agent calls `ruta_inicio`, which shows the pending encargos, takes a cargo and an encargo, reads why a run failed (`ejecucion_leer`, `paso_registro`, `solicitud_leer`), fixes the code on a branch, runs CI on it (`ejecucion_lanzar`), waits for the run (`encargo_esperar`), hands the encargo over with the link for the person to merge, and hands its cargo over.

## Asking for a change to production {#asking-for-a-change-to-production}

An agent never changes production itself: its branch runs are tested, not deployed. It can **ask**. With a collaborator key and a cargo, `produccion_pedir` asks to roll an app back to an earlier release, saying why ("release 42 broke payments"). Nothing happens yet: the administrators get an email, the bell says a change waits, and the **Bitácora** page shows it with **Approve and roll back** and **Reject** (and a comment). Approved, the platform rolls back at once in that person's name. The agent waits for the decision with `produccion_esperar`. A request expires after 24 hours.

Each step is in the [bitácora](../architecture/security.md#the-bitacora): the agent's request, the person's decision, and the platform's rollback, which records who asked and who approved. Rolling back is the first change an agent may ask for; deploying a commit already tested on a branch comes next.

## Encargos: work asked of agents {#encargos}

An **encargo** is work with an owner and a life cycle: **pending → taken → waiting → delivered → reviewed**.

- **Opening by itself.** An organization can have an encargo open for each failure once the diagnostician has explained it, as **Ask an agent** does by hand: on the AI page, *By hand* (the default), *On branches* (the default branch is left to you) or *On every failure*. Each app may choose for itself in its **Settings** tab, or follow the organization. Never two for the same run, nor two open for the same branch: a new failure on a branch that already has an open encargo (the one the branch was made for, or one about an earlier run of it) is added to that encargo's detail, and **Ask an agent** does the same. A delivered encargo whose branch fails again goes back to pending with that note, for the same kind of agent that did it. With the [coding agent](#the-coding-agent) on *what rendimiento opens, if cheap* or *every cheap one*, a failing branch gets fixed with no one asking.
- **Asking.** On **Ruta → Encargos**, **+ Ask for something**: what to do, the app it is about and the detail. The app is asked for, since the coding agent works in an app's repository; *I do not know yet* leaves it for later, and the card then says it is missing with a list to choose it right there (`POST /api/encargos/{id}/app`, while nobody has it; the estimator rates it again knowing the app). On a failed run, **Ask an agent** makes one with the failed steps already in it. An agent can also leave one (`encargo_crear`) for something it found and will not do now.
- **From your own agent.** Your own Claude Code or Codex can leave encargos too, once connected with a collaborator key (Ruta → Keys shows the command for each). With the **/encargo** shortcut from the same tab, `/encargo check why the shop is slow` leaves it filled in as an encargo should be, and it says who asked and through which agent (*ana · Claude on a laptop*); another agent takes it from the Ruta.
- **Estimated, and for whom.** The estimator (an [agent inside the platform](#agents-inside-the-platform)) rates each new encargo from 1 to 10 and prices it: what the platform's AI would spend doing it (with Sonnet, about $0.01 for a 2, $0.08 for a 5 and $0.30 for a 10: most of what it reads comes from the cache). Up to the organization's amount (on the AI page, $0.50 by default) it is **for the platform's AI**; above it, **for your own agent**, which you pay by the month rather than by the call. The encargo shows it, with the reason, and **Leave it to my agent** or **Do it with AI anyway** changes it; agents read it in `encargo_leer` (`dificultad`, `estimado`, `para`). Any agent may still take any encargo; the [coding agent](#the-coding-agent) takes the ones sent to it. **Estimate again** asks for a new rating (when the detail changed, or the estimate failed), keeping the route if you chose it; old encargos from before the estimator get one too.
- **Estimates that learn.** The price table is a guess; what the coding agent really spends corrects it. Once it has finished (delivered) five encargos, the estimator multiplies its prices by the middle of what it spent over what the table said (at first the coding agent spent about 1.8 times its estimate): by difficulty once a difficulty has five of its own, and all of them together until then. The factor stays between 0.5 and 4, and ones it gave back are left out, since what it spent there says only when it stopped. The reason on the encargo says it (*×1.8: what the coding agent spent on 5 encargos*), so the route and the brake start from an honest number. On the AI page its record shows the factor, with a switch to go back to the fixed table.
- **The cards.** Each encargo is a card with its app and route, its difficulty as a colored square with what it would cost (*Medium · about $0.21*), the estimator's reason folded under **Why it costs that**, and one main action: **Send to the agent**, **Leave it to my agent** (when it is over your amount), **See the queue** when it is in it, or **Reviewed ✓** and **Send back** when it was delivered. **Comment** and a **⋯** menu (Estimate again, Change to my agent or to the platform's AI, Stop the agent, History, Drop it, which asks on the page itself, with an optional reason) have the rest. A pending card whose box cannot be ticked says why: *its app is missing*, *it is in the queue already*, or *the coding agent is off*.
- **By category.** Each encargo has a [category](ruta.md#categories), its main theme (Security, Interface and experience, Reliability…): the estimator proposes it when it rates a new one, unless it was chosen when asking (**Category (optional)**), and it is changed with the list on the card (`POST /api/encargos/{id}/categoria`, in any state; the history keeps who changed it). The chips over the list show only one category's, or the ones without one. Agents give it in `encargo_crear` (`categoria`) and keep one category's in `encargos_listar` (`categoria`; `ninguna` for the ones without one).
- **What it would all cost.** Folded under the list, the encargos' cost with the platform's AI: doing all the open ones, doing only the easy ones (under your amount), what the done ones were worth, and what the coding agent really spent. A bar shows the open ones by difficulty, from green (cheap) to red (expensive), the same color as each encargo's difficulty.
- **Taking.** An agent connected over MCP sees the pending ones in `ruta_inicio` and takes one inside its cargo. Only one agent can have it. `encargo_tomar` names the branch to work on (`rama`): the run's own branch for an encargo about a run of a branch that is not the default one (a failure or a conflict is fixed where it is, and its pull request is tested again by itself); `fix/encargo-<n>-<words of the title>` for one about a failed run of the default branch, `feature/encargo-<n>-…` for anything else, so every agent names it the same way and the [kinds of branch](builds.md#kinds-of-branch) sort it.
- **How it goes** (*avances*). An agent that takes an encargo tells its plan right away with `encargo_avance` (one or two sentences, and its branch when there is one), and then how it goes every 30 minutes or when it changes step: read, test, push. Each avance goes to the encargo's history, signed by the agent's key, and **Ruta → The agent** shows the last one under **Other agents at work**, beside what the coding agent does, the platform's and yours alike, with its branch's last run, which rendimiento notes by itself. With no news for 30 minutes (no avance, no wait, no run of its branch) the queue marks it *no news*, and after an hour it shows on **For you**, where the person can let it go for another agent. **Its history** opens the encargo's timeline there: who asked, who took it, each avance, and its branch's last run. `encargo_entregar` needs at least one avance from the agent that delivers.
- **Waiting.** After starting a run, the agent calls `encargo_esperar`: the call returns when the run ends, woken by the platform's own events (up to 50 seconds a call, under the minute MCP clients wait for a tool; it calls again to keep waiting). The encargo shows *waiting on run #N* meanwhile. No agent asks every 30 seconds.
- **Handing over.** `encargo_entregar` with what was done, how it was checked, and the links (branch, run, pull request). A branch link (`…/pull/new/<branch>` or `…/tree/<branch>`) of one of the organization's apps gets its pull request opened by rendimiento at once, with the encargo's title and what was done, and its link is added: the person sees its checks and its [preview copy](../future/previews.md) before deciding, and **Merge this branch**, or accepting the encargo, merges that same pull request. The coding agent's deliveries do the same.
- **Review.** You mark it **Reviewed**, or **Send back** with what is missing: it is pending again, with your comment, for whichever agent takes it next. An agent that cannot finish lets it go (`encargo_soltar`) with the reason.
- **What is not merged yet.** A delivered card says where its work is: its branch and its pull request, open and not merged yet, merged, or closed without merging; with none yet, the link that opens it. When GitHub does not answer, the card says so.
- **How they merge, and in what order.** When an encargo is delivered, and again when the default branch or another delivered branch of the same app moves, rendimiento tries merging its branch into the default branch and into each other delivered branch of the app, as `git merge-tree` would, touching neither (the server has no git, so it reads both sides and their common ancestor from the forja; a file renamed on one side reads as a conflict). Each delivered card says it: *Goes into main cleanly, and with the other 2 ready ones*, *Conflicts with encargo N in cart.go*, or apart and in red, *Conflicts with main in cart.go: the branch has to be updated*, with **Ask it to update it**, which leaves its agent a comment asking for it; the card then says it was asked, and once the agent answers, that it is updating it. Above an app's delivered ones, **Suggested order to merge**: first those that conflict with none, then those that conflict with fewer, and one that conflicts with an earlier one says *update it after #N*; under it, which commit of main it was tried against and how long ago. Once one is merged, the box says *Main moved on with encargo N* and names the branches that no longer go in cleanly. Only conflicts in the text show: one that is not, like a test's fingerprint that two branches change differently, shows only when the tests run on main with both merged. With the app's [integration queue](builds.md#integration-queue) on, that happens before each merge: what breaks on top of main is not merged. The table of each delivered branch against main and against the others waits under **Deliveries → Open branches**. Agents read the same in `encargo_leer` and in `app_estado`'s notebook: `choques`, with when it was tried and against which main, `con_main`, `con_listos`, its turn, and an `aviso` that tells its agent to update its branch without waiting to be asked.
- **More of them.** The list brings the 100 encargos that changed last; **See more encargos**, under it, brings 100 more, and a link to an encargo (`#encargo-N`) looks further back, up to 500, until it finds it.
- **Comments.** Without sending it back, you can say what is wrong or what you would like otherwise, at any point: the agent finds it with the encargo (`encargo_leer`, or its next `encargo_esperar`) and answers with `comentario_responder`, and the answer reaches you in the bell. Handovers of cargos take comments too: see [Comments on an agent's work](ruta.md#comments-on-an-agents-work).

Everything that happens to an encargo is in its **history**. For now an encargo waits until an agent session starts; agents inside the platform (step 5 below) will take them on their own.

`https://<your rendimiento>/llms.txt` describes all this for an agent that finds the platform on its own.

## Ready to merge: one inbox {#ready-to-merge}

Review conflicts and the suggested order first. If an app could not be read, the inbox reports partial results even when no branches are visible.

Agents deliver faster than a person reviews: one weekend can leave forty branches at once. **To merge** (*Para integrar*, in the top bar) gathers what is ready in every app you see, so you don't go from the runs to the Ruta to the pull requests for each branch:

- **One list, in order.** A branch is ready when its last run passed on its head commit. The ones that go in cleanly come first, each app's delivered encargos in the order of their [conflicts](#encargos), then the rest; the ones that conflict come last and say with what.
- **Each card says what it changes**, from the branch's `cambios/<branch>.md` or what its encargo delivered, and **what it touches**: a migration, the deploy, the dependencies, the interface, only tests or only the book.
- **Merge**, **Send back** (an encargo, with what is missing for its agent) and **Detail** (its run). Merging approves the branch's last run, as *Merge this branch* does, and marks its encargo reviewed. An app that doesn't merge by itself (its Settings) is merged on the forja instead.
- **Merge the N clean ones, in order** approves them one by one and stops at the first that does not go in. Renovate's updates go together in one card.
- **Deliveries waiting** shows each app's delivered encargos against its limit (**Infrastructure → Capacity → Deliveries waiting for you, per app**, 5 if not set, -1 for none). At the limit, agents take no more encargos of that app: `encargo_tomar` says so and the platform's coding agent waits, unless you sent one with *do it now*. That way they work at the pace you review.

### El Pregonero {#el-pregonero}

**El Pregonero**, the town crier, is a platform agent that tells the inbox. It writes and never merges. It reads what the inbox already put in order and says, above it, on a card of the lotería: a headline (how many go in cleanly, which change a database, what needs you), what else matters (updates that go together, two branches that seem to do the same, an app at its limit), and a short summary of each branch that says nothing of itself. It calls the model through the platform's AI gateway (its caps, and the local model when there is one) once per inbox: the same branches at the same commits are not told twice. Without a model it gives the numbers alone, and the inbox works the same. While it writes, its card shows where the words will go and the page looks again in a few seconds; when the model could not write them, it is not asked again for the same inbox for 10 minutes.

**The summary of the day** goes out by email at the hours set under the inbox (09:00 and 19:00 if not set, at most two, in `PUBLIC_STATS_TZ`), when something is ready: the numbers, El Pregonero's words and each branch, with one link that opens the inbox. The email merges nothing. It needs the platform's emails set up, and goes once per turn however many copies of the platform run.

## Agents inside the platform {#agents-inside-the-platform}

Some agents don't wait for a person's session: they run inside the platform (the `rendimiento-agents` service, `ROLE=agents`) and wake on what happens in it. Each asks the organization's model through the [AI gateway](ai.md), so it stays within the organization's caps, and falls back to the local model.

- **The diagnostician.** When a run fails, it reads the failed steps, the end of their logs and the files changed since the branch's last good run (the default branch's, for a new branch), and writes **Why did it fail?** on the run's page: the most likely cause, quoting the log line, and how to fix it. Lines that look like secrets never leave the platform. An organization turns it off on its AI page; a collaborator asks for an explanation (again) on any failed run. **Ask an agent** then carries the explanation into the encargo.
- **In the reader's language.** The explanation is written once, in `NOTIFY_LANG`. Someone reading the platform in the other language gets it translated by the organization's AI the first time, marked *Translated by AI*, and kept, so the next reader gets it at once; diagnosing it again drops the old translations.
- **It learns from you.** Under each explanation, **Useful** or **Not useful…** with the real cause and fix. Either answer becomes a **known failure** in the Ruta (a manual tagged `falla-conocida` and the app, with the telling log line). Before answering, the diagnostician looks for known failures sharing words with the new failure's error lines and gives them to the model first, so a small local model answers like someone who has seen it before.
- **The estimator.** Rates each new encargo (how hard, what the platform's AI would spend) with the organization's model, so the encargo goes to the platform's AI or to your own agent; see [Encargos](#encargos).
- **The lookout.** Once a week it reads the platform's log, step times, failures and the interface's use, added up into signals, and proposes a few findings on the Log page, each with its evidence; a person turns each into an encargo, a Ruta entry, or sets it aside. See [The lookout](vigia.md).
- **New failures can go to a stronger model, sparingly.** Off by default. On the AI page, an organization may send failures the Ruta knows nothing like to its own key or the platform's (within its allowance), at most a number of times a month. The answer is kept as an **unconfirmed** known failure (tagged `sin-confirmar`), so next time the local model knows it; judging the explanation confirms or corrects that entry. Known failures always stay with the usual model, so the stronger one is paid only for what is new.

### The coding agent {#the-coding-agent}

The platform's AI can do encargos itself, as an agent of its own (the *agente de código* key on Ruta → Keys, made by the platform).

- **Off until you turn it on.** On the AI page (5. The coding agent): off; *only when I send it*; *what rendimiento opens, if cheap*: also, on its own, the encargos about a run (fixing a failed run, resolving a conflict: the ones the diagnostician or a run page's buttons open) estimated under the encargo amount, while the ones people write wait for them to send; or *every cheap one* (all those under the amount). It needs an Anthropic model, your own key or the platform's.
- **Sending it work.** On Ruta → Encargos (or on For you), tick encargos, or **Choose: the easy ones** or **the hard ones**; a bar at the bottom says how many are chosen and about what they would cost (at most twice that, its brake), and **Send the N** sends them. One card goes with its own **Send to the agent**.
- **Its queue.** Ruta → **The agent** shows what it does now (the encargo, what it is reading or testing, what it spent against the estimate, **See what it does** with its latest history, and **Stop**, which gives it back to you with what it did, committed untested when there was something), what comes next in order, what it finished for your review (**Reviewed ✓**, **Send back**) and what it gave back to you (why, **Leave it to my agent**, **Send it again**). Above those two buttons, **What it should know when it tries again** takes an optional note (*yes, do the lock_timeout hardening*, *look at X instead*); either button carries it, and the card of the encargo in Encargos has the same while it is given back. The note goes in the encargo's history (*told it*); the coding agent starts again with why it stopped last time and what you answered, and your own agent reads both in `encargo_leer` and `encargo_tomar` (`solto`, `la_persona_dijo`). The order is yours: drag them on a computer, or use the arrows (also with the keyboard and a screen reader); it is kept on the server (`POST /api/encargos/cola/orden`), and new ones go after the ordered ones, the oldest first. Each says when it was asked and how long ago; one more than 14 days old is marked *old*, with **Set aside**, which drops it with your reason.
- **One at a time, or more.** On the AI page, **Encargos at once**: 1 (the default), 2 or 3. With more it does several at once, each in its own branch and with its own brake, but never two of the same app (two branches of one repository at once would step on each other's runs): an encargo whose app is busy waits while one of another app goes first. All of them count toward the monthly cap, and the setting takes effect without a restart, like the others.
- **How it works.** It takes the encargo in a cargo and works on a branch of the app's repository named after the encargo's kind, its number and the first words of its title (`feature/encargo-25-cambiar-la-configuracion-de-la`, or `fix/encargo-…` for one about a failed run), made from the default branch. An encargo about a run of another branch (a failure, or a pull request that conflicts) it works on that branch directly, so the fix stays where the problem is, its pull request stays the one to merge and no copy is left behind; on a person's branch it leaves only commits whose run it waited for, never unfinished work. A conflict it resolves without git: `merge_default_branch` brings in what only the default branch changed and writes git's marks where both changed the same place, `read_file` with `ref` reads the other side, and once no mark is left its commit is the merge, with the default branch as second parent. On GitLab, whose API writes commits with one parent, the merge is made through a merge request that closes by itself: the resolution is committed on the branch and on a passing branch made from the default branch, and merging the two gives the merge commit (a project that merges only by fast-forward or rebase, or always squashes, cannot take it: the conflict stays a person's). It works through the app's forja (GitHub, GitLab or Bitbucket): it reads and searches the files, follows the repository's `AGENTS.md` or `CLAUDE.md`, changes what is needed, and commits. It runs code in [its sandbox](#the-sandbox) with `run` (the tests touching its change, before it commits), and the app's [declared fixes](fixes.md): with `run_fix` it regenerates a lockfile or `go.sum` on its branch, with its uncommitted changes, in a pod of the platform's CI, and what the fix writes joins its changes (the encargo's history shows each one). Each commit is tested by the platform's own CI, and it reads why a run failed (the failed steps' logs and the diagnostician's explanation) until a run passes. Then it delivers the encargo with the link to open the pull request and the run, for you to review and merge. It never touches the default branch.
- **It asks you.** When it needs your word (a decision, a design to choose first, something the encargo leaves open) it asks, with `ask`, instead of giving up: what it changed is committed on its branch (tested by CI meanwhile), and it stops without spending more. The question goes first on **Ruta → For you**, with its options and a line more, and in the bell. **Answer and let it go on** sends it back to its queue: it resumes on the same branch, with what it had committed, your answer and the notes it left itself, and what it spent before counts toward its brake. **Pass it to my agent** gives it to your own agent with the question in its history; if nobody answers in 3 days it does that by itself. Only a person signed in answers (`POST /api/encargos/{id}/answer`, `/pass`): an agent key cannot.
- **It sees its app.** Read-only, and only the encargo's own app (never another app or organization): `runs` (its recent runs with each step's status, duration and tries; by branch or step, with the step's median), `step_log` (the end of one step's log, of that app's runs only), `slow_requests` (the requests the [Log page](registro.md) noted as slow for it, with route, milliseconds, status and time, and the slow ones the traces kept) and `app_status` (its releases with their verification, its open problems and the lookout's findings about it). Lines that look like a secret are left out. An encargo made from a lookout's finding is told to check its numbers with these first, and to give it back with what it found when they do not hold.
- **What passes by itself.** A dropped connection to the AI, a 5xx or a 429 is tried again up to 3 more times (after the gateway's own tries, with longer pauses) before it gives the encargo up; a forja call that failed the same way, once more. A run that takes longer than usual (50 minutes) it keeps waiting for, without spending, up to 6 hours; the time it waits for runs does not count toward its 3 working hours. A run the cluster failed (etcd timed out, a pod evicted or unschedulable, a node under pressure, an image that could not be pulled in time) it runs once more with the platform's retry before treating it as a failure of the code.
- **What it spends.** Every call goes through the [AI gateway](ai.md), within the organization's monthly cap, and counts on the encargo, with a bar of what was estimated against what it spent and a mark at twice the estimate. It stops before it would pass that mark: before each turn it guesses what the next one costs (the last one, plus what it grew), and if that would take it past twice the estimate it does not make the call, even in the middle of an edit. What it has is committed on its branch marked **UNTESTED** (`[skip ci]`, never on a person's own branch nor with a conflict's marks left), and the encargo goes back to your own agent with what it did, what is left and that commit, so your Claude Code or Codex goes on from there. It does the same if it cannot finish, and when the platform restarts mid-work.
- **Its record.** On the AI page, under the coding agent: the encargos it took, how many it delivered at the first try, how many a person sent back and how many it gave back; what it spent against what was estimated; what the estimator learned from it; and its latest encargos, each with its bar.

#### Running code: the sandbox {#the-sandbox}

With its `run` tool the coding agent runs any shell command (`npm ci && npm test`, `go test ./...`, a linter, git) in a **sandbox**: a pod of its own holding the app's repository at its branch, with its uncommitted changes laid over it. It is told to run the tests touching its change before `commit_and_test`; the platform's CI run stays the proof you see.

- **What comes back.** The exit code, how long it took, and the end of stdout and stderr (16 KB each). Files the command changes in the repository become the agent's changes, as a fix's do, and its next commit takes them; ignored files (`node_modules`, build caches) stay in the sandbox only. Binary files, links and more than 400 changed files do not come back, and the next command sets them back to the agent's changes. The encargo's history notes each command, with its exit code and time.
- **How long it lives.** One sandbox per encargo, kept between commands (what one installs is there for the next), and removed when the encargo ends (delivered, given back, stopped), after 30 minutes without a command, or at 4 hours; a janitor removes what a restarted platform left behind. One command runs at most 15 minutes (`CODER_SANDBOX_TIMEOUT`): one past its time takes the sandbox with it, and nothing it changed in the repository comes back, but the agent gets the end of what it had printed, how long making the sandbox and laying its changes in took, and the advice to run something narrower. It is told the limit, that the first Go or npm command of an app may be slow until its cache is warm, to prefer narrow commands (`go vet ./pkg`, `go test ./pkg -run X`), and that `commit_and_test` is where heavy suites run.
- **Its cache.** Each app has a volume of its own for its sandboxes, `sandbox-cache-<app>` in `rendimiento-builds` (10 GiB, `CODER_SANDBOX_CACHE_SIZE`; on the test caches' storage class, `TEST_CACHE_STORAGE_CLASS`), mounted at `/cache` in the command's container only, with `GOMODCACHE`, `GOCACHE`, npm's, pnpm's, yarn's and pip's caches pointed at it. Without it every encargo started cold, downloading and compiling every Go module on two cores, and a first `go test` of a large module ran out of its time. It is made the first time an app's sandbox starts; the janitor removes it after 14 days unused, and deleting the app removes it. One sandbox of an app at a time has it (the coding agent works on one encargo of an app at a time); should a second start meanwhile, it gets an empty folder instead.
- **Seeded from CI, never the other way.** When an app's sandbox cache is new and the folder's test or task keeps a CI cache (`cache: true`), a short pod mounts that CI cache **read-only** and copies its Go modules and npm cache in, within 5 minutes; if CI is using that cache right then, it is not waited for, and the sandbox starts with an empty cache. Copying CI→sandbox is safe: Go checked those modules against `go.sum` when CI downloaded them. Nothing is ever copied from a sandbox to CI, and no CI step mounts a sandbox cache: a command the model chose may write anything into `/cache`, and that must never reach what CI builds and tests with.
- **A database for tests.** When the folder's test or task has `postgres: true`, the sandbox gets the same throwaway Postgres beside it that the steps get (a sidecar, its data gone with the pod), with `DATABASE_URL` as the steps have it and `TEST_DATABASE_URL` with `synchronous_commit=off` as `hack/ci-test.sh` sets it, so tests that need a database run instead of skipping. It is on the pod's own `localhost`, which the network policy never filters.
- **What it costs.** No AI money: only time, which counts against the encargo's (3 hours at most).
- **Its image.** The image of the test, or build task, whose folder holds the command's folder (`node:22-bookworm-slim` for `web/` if `web`'s test runs there), else `CODER_SANDBOX_IMAGE` (`golang:1.27-bookworm`). The sandbox runs as user 1000, without sudo, with `HOME` in the workspace; a tool the image lacks can be downloaded into it.
- **Turning it off.** It is the coding agent's [`sandbox` permission](#permissions), on the AI page → The agents (always by default; off, or ask); a platform started with `CODER_SANDBOX=off` never offers it.

##### The security model {#the-sandbox-security}

The commands are chosen by a model that reads the repository: treat them as untrusted code, like a test step's. The sandbox gives them less than a step gets:

- **Where.** The build namespace (`rendimiento-builds`), on worker nodes only: never the control plane (node affinity), nor the nodes the Environment page takes out of runs.
- **No identity.** No service account token (`automountServiceAccountToken: false`), no secrets, nothing of the platform's environment (not even the services' variables: `enableServiceLinks: false`). The clone's token is only in the init container that clones, is taken out of `.git/config` before anything else runs, and its Secret is deleted once the clone is done.
- **No privileges.** Every container runs as a non-root user (`runAsNonRoot`, uid 1000; the Postgres sidecar as the image's `postgres`, uid 70), with all capabilities dropped, `allowPrivilegeEscalation: false`, not privileged, and seccomp `RuntimeDefault`; no hostPath, host network, PID or IPC.
- **Limits.** Up to 3 CPU (`CODER_SANDBOX_CPU`) with a request of only 250m, and 4 GiB of memory; a workspace that is an `emptyDir` of 8 GiB; a deadline on the pod, 15 minutes a command, and the output capped. The request stays small because a sandbox lives for hours mostly waiting for the model: reserving cores for it would keep CI's steps off the node, while a compile on a free node still gets 3 cores.
- **Caches.** The sandbox cache is the sandboxes' alone: no CI step mounts it, and the seed pod mounts CI's cache read-only (the volume and the mount both say so) and only copies out of it. What a command leaves in `/cache` can reach only later sandbox commands of the same app.
- **Network.** The NetworkPolicy `isolate-sandbox` (in `deploy/networkpolicy.yaml`) lets a sandbox reach DNS and the public internet only, so package registries and git work; no address in `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10` or `169.254.0.0/16` (the cluster's pods and services, the nodes, your network, cloud metadata), and not BuildKit, which `isolate-builds` still lets steps reach. Nothing connects to a sandbox. The platform makes the policy itself, and puts it back if it changed, before it starts any sandbox; with no policy, no sandbox starts. A policy needs a network plugin that enforces it (k3s's does).
- **How the platform talks to it.** Through `pods/exec` in the build namespace, which the platform's Role there allows (in `deploy/rbac.yaml`). Its own scripts run in a git container beside the command's, with git's hooks turned off, so a command cannot make them run anything.

!!! warning "A shared kernel"
    With the cluster's default runtime (runc or crun), a sandbox shares the node's kernel, as every container does: a kernel exploit would reach the node. That is the same exposure CI steps already have, but the commands here are a model's. For a kernel of its own, install gVisor (`runsc`) or Kata Containers on the worker nodes, create its RuntimeClass, and set `CODER_SANDBOX_RUNTIME_CLASS` to its name; nothing else changes. This cluster has neither yet.

**Setting it up.** It needs `pods/exec` in the build namespace and the `isolate-sandbox` policy (which also changes `isolate-builds` to leave sandboxes out): apply `deploy/` (`make deploy`) once, or the Helm chart. Until then the platform can make the policy, but a command fails with a message saying exec is not allowed.

Only one copy of the agents works at a time (a lock in Postgres), so nothing is done twice during an update.

## Permissions: what each agent may do {#permissions}

Every agent works under **permissions**, set on the [AI page → The agents](ai.md#permissions). A permission's subject is one agent: one of the platform's own (by a stable id: `coder`, `diagnostician`, `estimator`, `vigia`, `clasificador`, `platica`, `resumen`, `traductor`, `aprendiz`) or **each MCP key on its own** (`mcp:<key id>`). Whatever the permission, an agent works only on the app it was given, never another app's, and never sees a secret's value, merges, or publishes from the default branch: that is a person's.

| Permission | Covers | The coding agent and MCP keys, by default |
|---|---|---|
| `code_read` | the code, its branches and history, and the Ruta | always (it cannot be turned off) |
| `platform_read` | runs, step logs, slow requests, the app's status (`runs`, `step_log`, `slow_requests`, `app_status`; `app_estado`, `mesa_leer`, `ejecucion_leer`, `paso_registro`, `solicitudes_*`) | always |
| `infra_read` | [the app's infrastructure](#the-infrastructure-tool), read-only | ask |
| `sandbox` | running commands in [the sandbox](#the-sandbox) (`run`) | always, or off where the old *Run commands in a sandbox* switch was off |
| `copies_read` | the app's [preview copies](caminos.md): health, address, tests | always |
| `effects` | restarting a service of the app, running a branch again (`rerun_branch`; `ejecucion_lanzar`, `ejecucion_reintentar`), remaking a copy, holding back or lifting a dependency update (`retencion_dejar`, `retencion_levantar`), running a waiting step or climbing a branch to «Ready to integrate» (`paso_pedir`) | off |

The other platform's agents start with what they use today: the diagnostician reads the platform, and its `infra_read` is **always for its failed run's step pods only** (the build namespace, their events and the nodes' pressure; never an app's data or logs), while an app's own namespace asks; the lookout reads the platform; the estimator, the comment sorter, conversations, the summarizer, the translator and the learner read only the Ruta and what they are given. Every agent checks its permission before it reads (the gating hook `agentes.Permite`); the coding agent and MCP keys are the ones whose every tool is wired today.

Each permission has one of three **modes**, and may be limited to some apps (none chosen: all):

- **Off.** The tool is not offered to the coding agent (an MCP key's answers that it is off). If the encargo needed it, the agent says so in its delivery.
- **Ask.** The agent asks a person what it wants to see and **why**, and stops without spending until the answer (below).
- **Always.** It uses it without asking. Each use is recorded.

**Actions with effect are never *always*:** each use is a person's yes to that very action (restart `api`, run branch `feature/x`), once.

### The ask flow {#the-ask-flow}

1. The tool needs a permission in mode *ask*, and no grant holds. The coding agent's tool takes a `why`; without it, the tool answers how to ask. With it, the coding agent asks through the [same machinery as a question](#the-coding-agent): what it changed is committed, the encargo goes to *asking* and it spends nothing while it waits.
2. **Ruta → For you** shows the card **The agent asks for permission**: what it wants (the permission, the app, what exactly and in which window of time), its reason in its words, and the reach: **Only this time**, **While this encargo lasts** (for an MCP key, while its current cargo is open) or **Always, for &lt;app&gt;**, and **No**. An action with effect shows only **Do it** and **No**.
3. An administrator gives it; a collaborator can say no. Given, the encargo goes back to the queue and the agent resumes on its branch and calls the tool again; with **No** it goes on without it and says so in its delivery. A grant *always, for the app* stays until it is taken back on the Permissions page; one *while the encargo lasts* ends with the encargo.

An MCP key's call answers **needs permission; asked &lt;who made the key&gt;** with the request's number, and the request shows on For you. The agent gives its reason with `permiso_pedir` (the request's number and `por_que`), or asks before calling; once given, its next call works. It learns of the answer by itself, so the person need not tell it: `permiso_esperar` (the request's number) returns within a second of the answer, saying yes (and for how long) or no, and an `encargo_esperar` waiting on a run wakes too, listing the answered request in `pedidos_respondidos`. An action with effect is asked for by its tool, never by hand: a yes is for that very action (retrying run 2404, say), and `permiso_pedir` without a request's number refuses `effects`. Only a person signed in answers (`POST /api/permisos/pedidos/{id}`): an agent's key never reaches the permission routes, so it cannot grant itself.

### What each use leaves {#permission-audit}

On a phone each action appears as a card. Filter by person or agent, action and app. **Clear filters** returns to the full list. The JSONL export includes only rows loaded for the current query.

Every use of a permission, every request and every answer goes to the **encargo's history** (*infrastructure · read the events of release 71*, *asked for permission*, *ana gave permission, while the encargo lasts*) and to the [bitácora](../architecture/security.md#the-bitacora): who (the agent or the key), the tool, the app, what was read or done, and when. Only a summary: never the values read.

### Rules: finer or wider {#permission-rules}

A mode is per permission; a **rule** says more. Each rule, on the [AI page → Permission rules](ai.md#permission-rules), has:

- **who:** everyone, the platform's agents, the MCP keys, one agent or key, the keys a person made, or the keys made by someone in a group of the sign-in provider (OIDC or LDAP; the groups are kept at each sign-in);
- **what:** one or more actions (read runs and step logs, read the infrastructure, read copies, run commands in the sandbox, run a branch, retry a run, restart a service, make a copy again, hold back a dependency, run a step on demand, any other action with effect), or every read, or every action with effect; none chosen, every action;
- **where:** apps and branches by pattern (`blog-*`, `feature/**`; a branch only for running or retrying);
- **conditions:** only with an open cargo, only the branch of its own encargo (the encargo the branch was made for, taken by that very key; for the coding agent, its encargo), only some days and hours in a time zone (hours may cross midnight);
- **what happens:** **allow**, **ask** one person or **two different people**, or **deny**.

The rules are tried in order (lower first, then the oldest); **the first that matches decides**. When none matches, each permission's mode decides as before: that is **the default rule**, so nothing changes on an update until someone writes a rule. A rule may allow an action with effect without asking (that is the point of `retry its own branch: allow`); integrating, deploying and asking for production stay under the repository's [policies](spec.md#policies) and a person.

**Every no and every request says which rule decided**: the MCP key's answer (*Lo decidió la regla «Nada de reinicios» (4), porque «es viernes».*, or *la regla por omisión (el modo «ask» de effects …)*), the coding agent's tool answer, and the request in For you, which shows the rule. A request a rule asks two people for waits for **two different people's yes**: the first yes counts and the request stays open (*one more is missing*); the same person cannot say yes twice; a single *No* ends it. The narrower of the two answers is the grant.

Example: retrying a run of the branch of the key's own encargo used to ask (request 31). With the rule *Retry its own branch* (who: the MCP keys; what: retry a run; only the branch of its own encargo; allow), `ejecucion_reintentar` on that branch passes without asking, while `servicio_reiniciar` still asks.

The API: the rules come in `GET /api/permisos` (`reglas`, and `acciones`, the actions a rule may name); `POST /api/permisos/reglas`, `PUT` and `DELETE /api/permisos/reglas/{id}` (administrators); `GET /api/permisos/simular?sujeto=mcp:12&app=shop&rama=feature/encargo-7-cart` answers *what may this key do?*, every action with `efecto` (`permitir`, `pedir`, `negar`) and `regla`, the rule that decides. It only reads: nobody is asked and no grant is used.

### The infrastructure tool {#the-infrastructure-tool}

`infra_read` (the coding agent's) and `infra_leer` (MCP) read the app's infrastructure, read-only, sized to fit a model (30,000 characters at most, logs up to 500 lines a container, 4 containers, a window up to 24 hours), with the lines that look like a credential left out:

- **In the cluster:** the app's namespace, and in it only the objects labeled with the app's name (so another app sharing the namespace is never seen): its **pods** (phase, conditions, each container's state and reason, restarts, how the last one ended), the **recent events** about its pods, replica sets, deployments and statefulsets, the end of its containers' **logs** (the previous container's too, after a crash), the **rollout** of its deployments and statefulsets, and its releases' **verification**. Never a Secret, nor a pod's spec with its environment.
- **On a computer** (`MODE=local`): the app's containers through the container engine rendimiento already uses (containerd's `nerdctl` or Docker), with their state, exit code and restarts, and the end of their logs within the window. A computer keeps no events, and one log per container.

The evidence the platform keeps when a release fails and is rolled back (the events and the last lines of the pod that did not start) is on the problem and the release (see [Reliability](reliability.md)); this tool does not repeat it yet, and will (`(*Platform).Evidence`), so an agent reads it under the same permission.

**Setting it up.** The infrastructure tool reads `events` in the app namespaces, which the platform's ClusterRole now allows (`get`, `list`, beside `pods`, `pods/log`, `replicasets` and `statefulsets`, which it had); restarting a service patches its Deployment, as it already could. Apply `deploy/` once (`make deploy`), or the Helm chart: until then the events part says it could not read them.

## Git through rendimiento {#git}

An agent outside the platform does not need a credential of the forja. It clones and pushes through rendimiento, with its agent key as the password:

```sh
git remote set-url origin https://rendimiento.example.com/git/<app>
git config credential.helper store   # or your system's helper; the user name can be anything
git push origin feature/encargo-115-something
# Username: agente
# Password: <the agent key, rnd_...>
```

- **Fetching** needs a key that may see the app (its organization's, and the app among the key's apps when it is limited).
- **Pushing** needs a key that writes and an open cargo (`cargo_tomar`). A push may create, move or delete any branch **but the app's default one**. Tags and every other ref are refused too: releases make the tags. A refused push never reaches the forja, and git prints why: `! [remote rejected] main (main is the default branch: a person merges into it, agents push a branch of their own)`.
- What passes goes to the forja with **the platform's own credential** (the GitHub App's installation token, or the GitLab or Bitbucket connection's token). The agent never holds one, and the forja never sees the agent's key.
- **Every push**, passed or refused, goes to the [bitácora](../architecture/security.md#the-bitacora) as `git_push`, by `git`: the key, its cargo, the encargo each branch answers (`feature/encargo-115-...` or `fix/encargo-115-...`), and each ref's commits (from and to). The branch's run starts as with any push.
- **Who wrote a commit** is in the bitácora, not in the commit: rendimiento does not rewrite commits (that would change their hashes). End your commits with a trailer such as `Agente: <key name>` if you want it in the history too.

**What only a person can do**, and should:

1. **Protect the default branch on the forja**: pull requests and passing checks required, and no bypass for the platform's app. rendimiento refuses agents' pushes to it, and the forja's rule stops everything else (the [threat model](../architecture/threat-model.md#installer)). rendimiento checks that rule and says what it misses ([below](#branch-protection)).
2. **Take the person's SSH key and personal tokens, and the kubeconfig, away from agents' sessions**: an agent that still has them can push around rendimiento. Give it only an agent key, limited to its apps.

### The default branch's rule {#branch-protection}

rendimiento **looks at** each app's rule for its default branch when the app is made, once a day, and when someone presses **Look again**. It checks three things:

- **a pull request** is required (nobody pushes straight to the branch);
- **rendimiento's check** (`rendimiento: <app>`) must pass first; on GitHub only rendimiento's App may report it (the check's `integration_id`), so nothing else can stand in for it;
- **force-push and deletion** are blocked.

While something is missing, an **urgent notice** sits at the top of the app's page, with each point ✓ or ✗, and **For you** in the Ruta says *Protect the default branch: N apps*. When all of it is there, only one line says so in the app's **Settings › Repository**, beside its address for agents (`/git/<app>`). Agents read it in `app_estado`, under `proteccion` (what the rule is missing, and when it was looked at).

**rendimiento never makes or changes the rule.** Making it would need GitHub's *Administration: write*, and with that it could also take it away: a platform that can take the protection away does not protect. It only reads, with the permissions it already has. On GitHub, the notice's **Download the rule** gives a ruleset made for the app, to import in **Settings › Rules › Rulesets › New ruleset › Import a ruleset**:

- a pull request with **no approvals** asked for, and merge, squash and rebase allowed;
- rendimiento's check, tied to its App;
- force-push and deletion blocked;
- **no bypass list**, no linear history and no «up to date» requirement (rendimiento's merge queue takes care of that).

Each forja is read its own way:

| Forja | What is read | Notes |
|---|---|---|
| GitHub | the branch's [rules](https://docs.github.com/en/rest/repos/rules#get-rules-for-a-branch) (rulesets) | A branch protected the classic way (Settings › Branches) is not seen: reading it needs *Administration*. Use a ruleset. A private repository on the free plan can have no rules at all: the app's page says so (no rule to download) and leaves it out of **For you**, until the repository is public or its owner moves to Pro or Team. |
| GitLab | the [protected branch](https://docs.gitlab.com/api/protected_branches/) and the project's *Pipelines must succeed* | A pull request is required when **No one** may push. GitLab cannot require one check by name. |
| Bitbucket | the repository's branch restrictions | *push* with nobody allowed, *force*, *delete* and *require passing builds*. A restriction on a branch type of the branching model is not read. |
| Forgejo, Gitea | the branch protection rule | A protected branch cannot be deleted. The check is rendimiento's among the rule's status checks (a pattern counts). |

## Where it is going {#where-it-is-going}

In this order, each built on the one before:

1. **Roles, the platform's tools and the record** (above).
2. **Encargos** (above): done for runs. Waiting on a merged pull request or a person's approval comes with step 3.
3. **Approvals:** an agent asks for an action (merge, deploy, roll back) with its reason; the person approves or refuses it in the UI or by email.
4. **Preview environments:** each branch deployed on its own for a while, with its URL and traces, so an agent tests against the real thing before asking to merge.
5. **Agents inside the platform** (above): the diagnostician, the estimator and the coding agent, which does encargos on a branch with the platform's CI as its sandbox, within a spending cap. Its estimates now learn from what it really spends.
6. **AI in the product:** *why did this fail?* on every failed run, search by meaning in the Ruta, and each agent session as a trace.
