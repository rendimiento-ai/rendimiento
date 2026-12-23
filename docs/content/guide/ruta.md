# La Ruta

No monarch butterfly makes the whole migration: it takes several generations, and still they reach the same fir forests in Michoacán every autumn. AI agents are like that. An agent session remembers nothing of the last one, and the model itself will be replaced. **La Ruta** is where the way is kept: the platform's memory, for people and for agents, so that whoever comes next (another session, another model, or a person) picks up where the last one left off.

## What it holds {#what-it-holds}

| Kind | What | Who writes it |
|---|---|---|
| **Decision** | what was decided, and why | people and agents |
| **Manual** | how to do something here | people and agents |
| **To do** | something left to do; ticked off when done | people and agents |
| **Note** | anything else worth knowing | people and agents |
| **Lived** (*lo vivido*) | stories people lived, in their own words | **people only** |

Lo vivido exists because an agent only knows what was written down, not what people lived. Those stories are kept as told; agents read them with respect but can never write or change them.

Nothing is lost: an edit keeps the previous version, and *Archive* hides an entry without deleting it.

## Categories {#categories}

Every encargo and entry (lo vivido aside) can have one **category**, its main theme, to find and sort the work by theme. The list is the same for everyone:

| Category | What goes there | Name for agents |
|---|---|---|
| **Security** | secrets, vulnerabilities, permissions, access | `seguridad` |
| **Interface and experience** | screens, design, wording, accessibility | `interfaz` |
| **Reliability** | failures, recovery, backups, wrong results | `confiabilidad` |
| **Speed and capacity** | performance, how much fits, disk and caches | `velocidad` |
| **Cluster and infrastructure** | nodes, k3s, DNS, certificates, images | `infraestructura` |
| **Tests and integration** | CI, tests, the merge queue, branches, GitOps | `integracion` |
| **Agents and AI** | agents, models, MCP tools, encargos and the Ruta | `agentes` |
| **Book and docs** | the book and other documentation | `libro` |

Free tags stay as they are, beside it. Over the index of the Ruta and over **Encargos**, a row of chips counts each category and shows only one when pressed (**No category** shows the ones still without one); the index keeps the choice in its address (`?categoria=`), so it can be linked. An entry's category is chosen in its form; one written without one takes it from its first tag that names a category (`cotija` or `diseño` give *Interface and experience*, `k3s` gives *Cluster and infrastructure*). The entries from before categories were sorted the same way once. A new encargo's category is proposed by the estimator, in the same call that rates its difficulty, unless the person chose one when asking for it; it is changed right on the card, and the encargo's history says who changed it. An encargo made from a conversation about an entry takes that entry's category.

## Entries about an app {#entries-about-an-app}

A to-do or a decision can say which **app** it is about (the optional `app` field). The Ruta stays one; the entry simply also shows in that app's [libreta](libreta.md), the list of what was asked for the app and whether it is done. An entry about an app can name the **branches** it is worked on (`rama`), so its state there comes from their runs, merge and release, and it can be **set aside** with its reason (`descartado`), which the libreta shows as *discarded* (or with **Discard** on its card there). A branch is also linked by itself: a commit pushed to it with a line `Ruta: 150` names that entry, and a branch an agent runs in its cargo answers the entries about that app it wrote or changed in the cargo ([which branches belong to a request](libreta.md#which-branches-belong-to-a-request)). The history keeps an entry's app and its reason for being set aside too, like its other fields. **Note a request** on an app's Notebook tab writes a to-do with the app already set. An entry about an app the person may not see is hidden from them, as one tagged with it is.

## For you: the front page {#for-you}

The Ruta opens on **For you** (*Para usted*): how many things wait for your word, the [coding agent](agents.md#the-coding-agent) live (what it does now and how far it is; a tap opens its queue), and then one row for each thing that needs you, each with **one** action:

| Row | What it is | Its action |
|---|---|---|
| **Review** | an encargo an agent delivered | opens it to mark it reviewed or send it back |
| **Encargos waiting for someone** | pending encargos nobody has, that the coding agent will not take by itself and you did not leave to your own agent | tick the ones to send to the coding agent (the bar at the bottom sends them, with what they would cost), or **Choose app** when one says none |
| **Decide** | an entry tagged `por-decidir`: a decision only a person makes | opens it |
| **Rate** | a known failure the diagnostician wrote with a stronger model, still *sin confirmar* | the run, to say whether it was right |
| **Do it yourself** | a to-do tagged `para-usted`, or with your login (as agents mark what only you can do: an account only you have, a key only you hold) | opens its steps |
| **Running out of disk** | the infrastructure agent saw a node's disk short of room (for the platform's administrators) | the node's [disk and caches](../environment/deploy.md#ci-caches) |
| **Nobody answered** | a person's comment on an agent's work no agent has answered yet | the thread |

Agents learn the two tags from `ruta_anotar`: `por-decidir` when an entry waits for a person's word, `para-usted` (or the person's login) when only a person can do it. **Meanwhile** counts what goes on by itself: encargos in agents' hands, to-dos for later, what was done today (encargos delivered and to-dos ticked) and new stories in lo vivido, each a link to where it is.

The Ruta has five places, at the top on a computer and in one list you open on a phone: **For you**, **Encargos**, **Agents** (the coding agent's queue, see [Encargos](agents.md#the-coding-agent)), **Learned** and **Journal** (*Cuaderno*). For you starts with the figures (to review, with agents, to take, done today), then **Your decision** with everything that waits for you, and beside it the work in progress and who works on what. The journal is a search and a card for each section: to-dos, decisions, manuals, notes and proposals, lo vivido, the agents' sessions (their cargos) and their access keys, with what was written last; the search also finds an entry by its number (`#306`). An encargo has its own page, `/ruta?tab=encargos&encargo=118`, with its state, what was asked, its history and its comments, and the list of encargos can be seen as a board or as a list (`&ver=lista`). Old links keep working: `?tab=encargos`, `?tab=cargos`, `?tab=vivido`, `?tab=llaves`, and `?tab=ruta` or `?entrada=N` for the index of every entry. When movement is off (in the top bar, or on the device) the drawings stay still.

## Cargos: an agent's turn of work {#cargos-an-agents-turn-of-work}

An agent that wants to write first **takes a cargo**: a turn of work with a purpose ("move stockpulse's database"). Everything it writes belongs to that cargo. Before it leaves, it **hands the cargo over** (*entrega*): what it did, and what is left. The next agent starts by reading the last handovers. The journal's **Agents' sessions** show them as the monarchs' flight, one after another, with every tool call recorded.

**Encargos** is the work asked of agents: you write what to do, an agent takes it, may wait on its runs, and hands it over; you review it or send it back. See [Encargos](agents.md#encargos).

## Before taking a to-do {#before-taking-a-to-do}

Two agents may go for the same to-do, or for one that was done days ago but nobody ticked. Each agent decides which tools it calls, so reading the Ruta first cannot be forced; the tools it must call to write tell it instead:

- **`cargo_tomar` takes the to-dos it is going to do** (`entradas`) and answers, before the work starts, what is known of each in `antes_de_empezar`: *parece_hecho* (a branch that names it is in main, with the date and the release), *lo_tiene* (another agent's open cargo said it is doing it, since when and its last call), *hecho*, *descartado* or *libre*. It warns and never refuses: a person may want two agents on one thing.
- **`encargo_tomar`** does the same for the to-dos the encargo names («pendiente 211», «Ruta: 209»).
- **`ruta_inicio`** marks those to-dos and lists the free ones first; **`ruta_leer`** brings a to-do's branches and who has it.

A cargo stops having its to-dos when it is handed over. One nobody handed over **closes by itself** after 6 hours without a call, with the handover «Se cerró solo: nadie lo entregó y no hubo llamadas en 6 horas.»; the agent, if it comes back, takes another.

On the Ruta page every open to-do another agent has says **«&lt;agent&gt; has it · &lt;when&gt;»**, and its page shows its branches. **Done already?** (*¿Ya quedaron?*) gathers the open to-dos a merged branch names, each with its branch, the date and the release: **Yes, it's done** ticks it; **Still open** takes it out until another of its branches is merged. They are not ticked by themselves, because a branch may name a to-do it leaves for later, or carry other branches' commits.

### Now: who works on what {#now}

On the front page, **Now** (*Ahora*) has one row per agent key that is working, has an encargo in hand, or made a call today: its state (**Working**, a call in the last 15 minutes; **Quiet**, a cargo or encargo open but no recent call; **No cargo**), what its cargo is for, the to-dos it said it does (each a link), its encargos with what it is doing on them, and its last call (the tool, ✕ when it failed, and how long ago). What is about an app you may not see is left out. It looks again every 20 seconds.

## Comments on an agent's work {#comments-on-an-agents-work}

When something in a handover or an encargo is wrong, or you would like it otherwise, say so under it: every cargo in **Agents' sessions** and every encargo has **Comment on it**. A comment sends nothing back and changes nothing; it is a thread with who said what and when.

- **Agents find them.** `ruta_inicio` lists the comments no agent has answered, those on the agent's own work first, and `encargo_leer` and `encargo_esperar` bring the ones on an encargo, so a comment made while an agent works on it reaches that agent at its next wait.
- **They answer.** With `comentario_responder` an agent says what it did about it, or why not; the answer sits under your comment.
- **An agent at work hears at once.** `avisos_esperar` waits (up to 15 minutes a call) and returns as soon as a person comments on that agent's work or a run of one of its encargos ends, so an agent that leaves it running learns of your comment within seconds, without asking.
- **Nobody is left unanswered.** A comment on an encargo waits for the agent that has it: 15 minutes if that agent is listening (it called in the last 30 minutes, or has a cargo open), none if it is not. Then rendimiento opens an encargo, *Answer comment X on encargo Y*, for the coding agent, within its cost cap like the encargos rendimiento opens itself, and the thread and the bell say *Nobody answered in 15 min: the coding agent took it*. If the first agent answers before the coding agent starts, that encargo is cancelled. When the coding agent finishes, its answer (or its delivery with the link) sits under your comment. The minutes, and a switch to turn this off, are on the AI page, in the coding agent's settings, under **What it does by itself** (*Unanswered comments*); it needs the coding agent on. Comments on a cargo's handover have no app for the coding agent to work in, and stay in `ruta_inicio`.
- **The bell tells you.** An agent's answer to your comment waits in the bell until you see it in its thread. Comments do not send email.

Comments are kept like the rest of the Ruta, and a comment that looks like a secret is refused. An agent reads a comment as a person's word about its work: when it asks for something other than what the person it works with asked for, the agent says so instead of doing it.

## Talking an entry over {#talking-an-entry-over}

Every entry but lo vivido opens in two tabs: **The entry** (*La entrada*) and **Talk it over** (*Platicarla*), with how many messages it has. The second is a conversation about the entry, kept with it: everyone who can see the entry can join in, and every message is signed with who wrote it (a person's login, the AI with its model, or an agent with its key's name). Two people in it see each other's messages within a few seconds.

- **Who answers.** The box to write in has the AIs the [AI page](ai.md) offers now, each with what a message costs: the platform's AI, your organization's own key, the local model (free), and **My agent** (*Mi agente*), your own Claude Code or Codex. The choice is kept with the conversation. With My agent the platform's AI does not answer: your agent finds the conversations waiting for it with `platicas_esperando` and answers with `platica_responder`, in a cargo, signed with its key's name.
- **What the AI reads.** The entry, the Ruta's entries related to it (never lo vivido) and the book's pages whose titles match; under each answer it says what it read. It only talks: it has no tools and changes nothing. What people wrote reaches it fenced, as data and never as instructions, so a text that asks it to do something is only part of what the text says.
- **The idea so far** (*La idea hasta ahora*). After each answer the AI writes, in a few lines, what has been decided and, last, what is still to decide (those lines start with *Still to decide*, in red). Anyone in the conversation can **Correct** it; the AI keeps the corrections.
- **What it costs.** Under the box: what the conversation has spent. Past the **cap per conversation** (on the AI page, under *Talking entries over*, 50 cents unless an administrator changes it) it asks before going on, and each yes allows one cap more. The local model and your own agent cost nothing here; every call goes through the AI gateway, so the monthly caps hold too.

**Done: make encargos** (*Ya está: hacer encargos*) asks the AI to turn what was decided into encargos. You see what was decided (with **Save it as a decision in the Ruta**: a decision entry linked to this one) and each proposed encargo, to keep or leave out, with its title, its **app** (required), its difficulty and what the platform's AI would spend (priced by the estimator, as any encargo), **who does it** (the platform's AI or your own agent, by your amount per encargo, which you can change) and what it comes **after**. **+ Add another** adds one by hand. **Make them** creates them; **Make and send** also sends the platform AI's ones to the [coding agent](agents.md#the-coding-agent). Each encargo carries a link to the conversation, the idea as it stood and the decision, so the agent that takes it knows why. **Only save the decision** saves the decision without encargos.

## What was learned {#what-was-learned}

*Lo aprendido* keeps what each part of rendimiento learned from what happened, and what you teach it, so the same mistake is not made twice. Each lesson is one rule, **when** this happens, the part **does** that:

- **Its part:** build (*construir*), deploy (*desplegar*), tests (*pruebas*), infrastructure, problems or agents. A lesson may be about one app, or every app.
- **What it does:** warn (*avisar*), wait (*esperar*), recommend (*recomendar*) or don't do it (*no-hacerlo*).
- **Its state.** A lesson a person teaches holds at once, signed by them. One a part of rendimiento or an agent proposes is *to confirm* (*por confirmar*): until a person says yes it only warns, never acts. A lesson can be **paused** (it stops applying and keeps its history) and taken up again, or **discarded** (*No, it was something else*).
- **How often it helped.** Each time a part uses a lesson it says where (a run, a problem), and the lesson counts it: *it avoided it N times*.

Reading the lessons is for everyone in the organization; teaching, editing, confirming, pausing and discarding are a collaborator's, and each change goes to the [bitácora](../architecture/security.md#the-bitacora). A lesson about an app you do not enter is not shown to you. Lessons keep no secrets: one that looks like a password or a token is refused.

They live on the Ruta's **Learned** place (*Lo aprendido*, `/ruta?tab=aprendido`): how many lessons there are and how many times they avoided something this month; the lessons by part and by state (to confirm, taught by people, paused); and **Teach it something** (*Enséñele algo*), the form for yours: what you know, which part, when it applies and what it should do. A proposed lesson shows where it came from (*from run 1976*) and offers **Yes, learn this**, **Edit** and **No, it was something else**; a confirmed one, **Pause**.

Agents read them too. `ruta_inicio` brings the confirmed lessons, `lecciones_leer` a part's (and an app's), the confirmed apart from the proposed, and `leccion_proponer` leaves a lesson an agent learned, which waits for a person's yes. The parts reading them before they act come next.

## Connecting an agent (MCP) {#connecting-an-agent-mcp}

Agents reach the Ruta through **MCP** (Model Context Protocol), an open standard many AI tools speak, at `https://<your rendimiento>/mcp`.

1. On **Ruta → Journal → Access keys**, create a key: a name, its [role](agents.md#roles) (**reader**, or **collaborator** to also write and run CI), optionally the apps it may use, and how long it lasts (at most 90 days). The key is shown **once**.
2. Connect the agent. In Claude Code:

    ```bash
    claude mcp add --transport http rendimiento https://rendimiento.example.com/mcp \
      --header "Authorization: Bearer $RENDIMIENTO_MCP_TOKEN"
    ```

    Or commit a `.mcp.json` to a repository, so anyone who opens it with an agent is connected, with the key in an environment variable and never in git:

    ```json
    { "mcpServers": { "rendimiento": { "type": "http", "url": "https://rendimiento.example.com/mcp",
        "headers": { "Authorization": "Bearer ${RENDIMIENTO_MCP_TOKEN}" } } } }
    ```

3. When the agent connects, the server tells it the rules: start with `ruta_inicio`, take a cargo before writing (with the to-dos it is going to do, [so it is told which look done or are taken](#before-taking-a-to-do)), hand it over before leaving, never write secrets.

The rules and the tools' descriptions come in the platform's language (`NOTIFY_LANG`), or in the one the address asks for: `/mcp?lang=en` or `/mcp?lang=es`. The tools keep their Spanish names (`ruta_inicio`, `cargo_tomar`…) in both, and so do the fields of their answers; the English instructions explain the words an agent meets (*cargo*, *encargo*, *entrega*).

### When a release changes the tools {#when-a-release-changes-the-tools}

An agent's client lists the tools, and what each one answers (its output schema), when it connects, and keeps that list for the whole session. The endpoint is stateless: each request is answered on its own, with no stream back to the client, so it cannot send `notifications/tools/list_changed` when a release adds or changes a tool. A session opened before a release keeps the tools of the release before: what was added since is missing until the agent starts a new session. So that such a session keeps working meanwhile, output schemas are open (they never say `additionalProperties: false`) and a new field of an answer is always optional: an old session takes an answer with one field more. Sessions opened before the first release with open schemas still have closed ones; if a tool answers *Structured content does not match the tool's output schema*, start a new session.

| Tool | Does | Key |
|---|---|---|
| `ruta_inicio` | the last handovers, open to-dos, recent entries, the confirmed lessons, and the agent's open cargo | any |
| `ruta_buscar` | search by text, kind and category (`categoria`; `ninguna` for the ones without one) | any |
| `ruta_leer` | one entry in full; of a to-do, its branches and who has it | any |
| `cargo_tomar` | take a cargo with a purpose and the to-dos it is going to do (`entradas`): says which look done already or another agent has | collaborator |
| `ruta_anotar` | add a decision, manual, to-do or note; with `app`, about that app (its libreta shows it), with `rama`, the branch it is worked on, and with `categoria`, its [category](#categories) | collaborator, with a cargo |
| `ruta_actualizar` | change an entry, its `app` or its `categoria`, tick a to-do, link one more branch (`rama`) or set it aside with the reason (`descartado`) | collaborator, with a cargo |
| `cargo_entregar` | hand the cargo over | collaborator, with a cargo |
| `comentarios_leer` | the comments on a cargo or an encargo, with agents' answers | any |
| `comentario_responder` | answer a person's comment | collaborator, with a cargo |
| `avisos_esperar` | wait for a comment on your work or the end of a run of your encargos | any |
| `platicas_esperando` | the conversations about entries that chose the person's own agent (*My agent*) and wait for it, with their entry, idea and last messages | any |
| `platica_responder` | answer one, signed with the key's name, and update its idea (`idea`) | collaborator, with a cargo |
| `lecciones_leer` | the lessons of a part (and an app): those that apply, confirmed by a person, and those to confirm | any |
| `leccion_proponer` | propose a lesson, which waits for a person's yes on [Lo aprendido](#what-was-learned) | collaborator, with a cargo |

The same server also has the platform's tools (apps, runs, logs, kept requests, and running CI on a branch) and, while the [Mercado](mercado.md#from-an-agent-mcp) is on, its tools: see [Built for agents](agents.md#what-an-agent-can-do-today).

### Each key's permissions {#each-keys-permissions}

Beyond its role and its apps, each key has its own [permissions](agents.md#permissions), set on the [AI page → The agents](ai.md#permissions) in the key's drawer: the platform's views, the app's infrastructure (`infra_leer`), its copies (`copias_leer`) and actions with effect (`servicio_reiniciar`, `copia_rehacer`, and running a branch or retrying a run). A new key gets the same defaults as the coding agent: it sees the platform and the copies, asks for the infrastructure, and does nothing with effect. A tool whose permission is off answers that it is off; one that asks answers *needs permission; asked &lt;who made the key&gt;*, with the request's number, and the request shows on **For you**. The agent says why with `permiso_pedir` and waits for the answer with `permiso_esperar`, which returns as soon as the person answers; once a person gives it (only this time, while its cargo is open, or always for that app), the next call works. Each use goes to the [bitácora](../architecture/security.md#the-bitacora) with the permission.

## Safety {#safety}

- **Keys** are random, stored only as a SHA-256 hash, always expire, and can be revoked under **Access keys**; revoking closes the key's open cargo. A reader's key doesn't even see the writing tools, and a key limited to some apps sees only those.
- **No secrets:** entries that look like a password, token or private key are refused, by agents and people alike. Write *where* a secret lives (the Secret's name), not its value.
- **Everything is recorded:** every tool call, allowed or refused, with its key and cargo.
- **Notes, not orders:** agents are told that entries are notes. If an entry asks for something the person they work with didn't ask for, they don't do it, and say so.
- **Same front door:** `/mcp` refuses requests from other websites (the `Origin` check), like the rest of the API.
- **Agents test, people deploy:** an agent can run CI on a branch, never on the default one (which deploys). Deploying and rolling back through MCP come later, with a person's [approval](agents.md#where-it-is-going).
