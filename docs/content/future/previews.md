# Preview environments {#preview-environments}

**Status: approved (decision 136), slices 1 to 4 built.** `previews:` is in [rendimiento.yaml](../guide/spec.md#top-level). When a branch's run passes and the branch has an open pull request from the app's own repository (or when such a pull request is opened on a branch whose last run already passed, as **Merge this branch** does), its copy is written as the App object `<app>-pr-<number>` with the images that run built (nothing is built twice), and a **preview** check on the commit links to the copy's address (`https://pr-<number>.<domain>`, or `<name>-pr-<number>.<zone>` for a subdomain, so a proxy's wildcard certificate covers it). The copy goes when the pull request is closed or merged (the webhook), and a sweep every 10 minutes deletes copies of closed pull requests and those idle past `keep`; over `max`, the rest [wait in line](../guide/caminos.md#line). One comment on the pull request, edited on each push, gives the address, the commit and the day the copy goes, and says when and why it was deleted. When the app has its own tests ([`tests:`](../guide/reliability.md#the-apps-own-tests)), they run against the copy once it is healthy, with `BASE_URL` at its address, and the comment says how many passed and names each that failed; here they only report, since a copy is never a release. Copies run on a cluster and on a computer (see *On a computer* below). Next: the agent that reads those results and the copy's traces and explains them, and generated tests where the app has none (step 13). p0dxD answered the open questions: the tips app if it has browser tests (else ping-demo), up to 10% of the cluster with 3 copies per app, and **no `copy`** of production's data for now. This page is decision 95, step 12 of the plan: each branch or pull request gets its own live copy at its own address, and an agent walks through it and comments on the pull request before a person merges. Nothing here runs today; it says what to build, in what order, and what it costs. The [roadmap](roadmap.md) points here.

## What a person sees {#what-a-person-sees}

On a pull request of an app that asked for previews (`previews:` in `rendimiento.yaml`, off by default):

1. A check on the pull request, **preview**, whose link is the copy's address (`https://pr-42.<app host>`).
2. One comment, **kept and edited** (never a new one per push): the address, the commit it shows, when it will be deleted, and what the agent found.
3. When the person merges or closes the pull request, the copy goes away and the comment says so.

On rendimiento, the app's [Roads tab](../guide/caminos.md#live-copies) has **Copies to try · N of max**: a card per copy (its pull request, address, commit and run, health, its own tests and its checks en seco, memory, the day it goes), the memory they hold and the cluster's share of all apps' copies against the 10% cap, the copies deleted in the last 7 days and why, and the Secrets a copy does not have. Each branch with a copy gets a **live copy** badge, and a little house at the end of its road on the map; the glance links to the section. A person who may merge makes a copy again with the branch's last commit that passed, keeps it 3 more days (up to 30 after its last push), or deletes it now; its comment says who, and the next push makes it again.

## One copy per pull request {#one-copy}

- **Where it lives.** A namespace `<app>-pr-<number>`, not containers beside the app's: `render.Render` already takes the namespace apart from the app's name (`Input.Namespace`), so the same release objects are rendered for the copy with its own namespace, a `pr-<number>` host prefix, one replica per service and the label `rendimiento.ai/preview=<number>`. A namespace gives the NetworkPolicy, quota and deletion for free: deleting it deletes everything.
- **Which pull requests.** The ones from the app's own repository. A fork's pull request is never built (its code would run with the clone token), so it never gets a copy. Nor does a dependency update (Renovate's or Dependabot's: a `renovate/` or `dependabot/` branch, or a `dependencies` label): those tools open many, and their copies would push out the ones people look at. Its checks en seco still run, against a short copy. A copy made before this rule goes at the next sweep.
- **The image.** The one the branch's run already built and passed. No second build: the preview deploys after the run's steps pass, like a release, but never touches the app's real `App` object, its history, its verification or its rollbacks.
- **The trigger.** The GitHub webhook handler (`internal/api/server.go`) hands `pull_request` events (opened, reopened, closed) to `platform`: an opened one gets its copy from the branch's last passing run, a closed one takes it away. A GitHub App made by rendimiento subscribes to them; an App made before must be subscribed by hand, on GitHub: the App's settings → *Permissions & events* → *Subscribe to events* → **Pull request**. A pull request opened from rendimiento gets its copy at once, without the event. Without the event, one opened on GitHub waits for the next sweep (up to ten minutes) or the branch's next push, and is not removed when the pull request closes. The App already has the *pull requests: write* permission it needs for comments.
- **The address.** `pr-<number>.<app host>`, under the DNS zones the app already has, checked like any address (it must not collide with another app's). Without a wildcard zone, no preview: the page of the app says why.
- **On a computer.** rendimiento without a cluster (`MODE=local`) runs a copy as containers of its own, `<app>-pr-<number>`, on a network of its own with an empty Postgres and Redis of its own and the app's [preview secrets](#secrets), at `http://<app>-pr-<number>.localhost` through the same proxy as the apps; the pull request's comment and check link there. GitHub sends no events to a computer, so every `POLL_INTERVAL` rendimiento makes the copy of an open pull request whose branch already passed, and removes the copy of one that closed. The app's tests reach the copy at its first service's name inside that network.

## Data {#data}

Three choices, in this order, one per app in `previews.data`:

| `data:` | What the copy has | When to use it |
|---|---|---|
| `empty` (the default) | A new empty database made by the app's `needs: [postgres]`, its migrations run by the pre-deploy tasks once the copy is up | Almost always: nothing real can leak and it costs no space |
| `seed` | The same, then a task of the app (`previews.seed`) that loads sample data | Apps whose pages are empty without data (a tips app needs people, venues and a few tips) |
| `copy` | A copy of the app's last nightly backup, with the columns the app lists in `previews.scrub` emptied | Only when an empty or seeded database cannot show the change; never without `scrub`, and the person turns it on in Settings |

Redis (`needs: [redis]`) is always empty. Volumes are not copied. Secrets are the app's preview secrets, never production's (below).

### Sample data {#sample-data}

With `data: seed`, a task of the app loads what its pages need to be seen. It has a stage of its own, `preview`, so that it can never run in production:

```yaml
tasks:
  - name: sample-data
    stage: preview          # only in the app's copies
    service: api            # its image and environment, with the copy's own database
    command: python sample_data.py
previews:
  data: seed
  seed: sample-data
```

It runs once the copy is up, after the pre-deploy tasks and before the app's tests, its speed, its usability and its checks en seco. It runs again on each push, over what the copy already has, so write it to be repeated: insert or update. The short copy of the published release gets the data of that release. If it fails, the copy's card and the pull request's comment say why, the tests run anyway, and the next push tries again. Write made-up data, never someone's.

## Secrets of a copy {#secrets}

**Built.** A copy reads its secrets by the app's names, but never gets production's values. For each secret `X` the app reads (`secrets`, `secretEnv` and `secretFiles` of its services, its tasks' and its own tests' `secretEnv`), the copy gets the app's **preview variant** `X-preview`: the Secret `X-preview` in the app's namespace is copied into the copy's namespace as `X`, with the same type and keys. An app that needs a payment key keeps its test key in `pagos-preview`, and every copy reads it as `pagos`.

- **Without `X-preview`, the copy has no `X`.** Production's `X` is never copied. The copy's pods reference their secrets as optional, so they start without it: a variable from it is unset and a mounted folder is empty. `GET /api/apps/{app}/preview-secrets` names, for anyone who reads the app, the secrets its copies go without ([API](../reference/api.md)).
- **Where to set them.** On the app's **Settings** page each secret has its **Preview** variant below it: whether it exists, its keys (never their values), and the same form as production's, with the same permission (an administrator). Saving a preview variant does not restart the app.
- **When a copy takes them.** In a cluster the controller writes them on every reconcile of the copy: when it is made, on each push that refreshes it, every few minutes, and at once when an `X-preview` is saved or deleted (it watches them). The copy's pods carry a digest of which preview secrets it got and their versions, so a change rolls them, as a release does. A removed `X-preview` removes `X` from its copies.
- **Short copies** for checks en seco (`<app>-seco-<run>`) get theirs the same way, and so do the app's tests when they run against a copy.
- **Cleanup.** The copied secrets are labeled `rendimiento.ai/preview-secret` and owned by the copy's App object, in the copy's namespace: deleting the copy deletes them with the namespace. A Secret of the same name made by hand in a copy's namespace is left alone.
- **On a computer** (`MODE=local`), a copy's containers read `X-preview` for each `X` from the same sealed store as the app's secrets, never production's `X`. Containers read their environment when they start, so an edit reaches a copy on its next refresh (the next push of its branch), not at once. Secret files are not mounted on a computer, for an app nor for its copies.

## The checks en seco {#en-seco}

A branch that changes the app runs its checks with `dryRun: true` (its smoke tests, its own tests) **en seco** against its copy, so a dependency update is tried against the branch itself before anyone merges it ([dry runs against a copy](../guide/tasks.md#dry-runs-against-a-copy)): the pull request's copy once it runs the branch's commit, or, when the branch has no pull request yet, a **short copy** made only for those checks (`<app>-seco-<run>`, at `seco-<run>` where a pull request's has `pr-<number>`) and deleted when they end. A short copy follows the same rules as a pull request's (a quarter of the resources, a database of its own, never production's data) and counts toward `max`, but it never makes another copy go: with no room it is not made, and the run says why. The sweep deletes one its run left behind (the platform restarted meanwhile) after two hours. A failure there only warns. An app without previews runs nothing en seco on such a branch; its run's page links here, to turn them on. A dependency update always gets its short copy, even with no checks en seco, and must come up on it before it is merged: see [Tested running](../guide/renovate.md#tested-running).

## How long it takes {#speed}

An app can name up to 5 of its paths, and each pull request's copy says how long they take beside the default branch:

```yaml
previews:
  speed: [/, "/api/prices?page=1"]
```

**It only informs.** Nothing here stops a run or a merge, and there is no setting for that. A measurement that fails says why on the copy's card, and changes nothing else.

- **What is asked.** After the app's own tests, each path gets 30 requests (and 3 before them, which do not count), two at a time, for a minute at most in all. Those numbers are fixed. Only `GET`, and only to the copy's own services inside the cluster: never to production nor to another address. A redirect is not followed; it counts as an error, so name the final path. A path that needs signing in answers with an error too.
- **The default branch, the same way.** After a pull request's copy, rendimiento makes a short copy of the published release, runs its tests, measures the same paths and deletes it. It does so after each measured push until it has 5 measurements, then once an hour at most. It is made only while the app has fewer copies than `max`; with no room, the card says so. A branch's checks en seco do not count it.
- **When it says «slower».** The cluster varies by itself, so the default branch is shown as a range: the least and the most its typical time (the median) was in its last 10 measurements of the last 14 days. A branch is slower only when it is past the slowest of them by more than they differ among themselves (and by more than 5 ms). With fewer than 5 measurements the card says it cannot be known yet.
- **Where.** On the copy's card in the [Roads tab](../guide/caminos.md#live-copies) and in the pull request's comment: «/api/prices takes 180 ms; on main, between 90 and 120 ms». When one is slower, look at what the branch changed there; the next push measures it again.

Each measurement is kept for 90 days: the path, half of its answers' time (p50), 95 of 100 answers' (p95), the errors, the requests, the pull request, the commit and the time. On a computer nothing is measured.

## How easy it is to use {#usability}

An app with [tests of its own](../guide/spec.md) can name up to 5 of its pages, and each pull request's copy says what is hard to use on them that the default branch did not have:

```yaml
previews:
  usability: [/, /checkout]
```

**It only informs**, like the speed: nothing here stops a run or a merge.

- **How it looks.** After the app's own tests, the browser of the tests' image opens each page in the copy as a phone (390 px wide) and as a computer (1280 px). It never clicks, types or signs in, and it does not get the tests' secrets. A page that sends it somewhere else in the copy, a sign-in for example, is looked at where it ended, and the card says so. The image needs Playwright for Node with Chromium.
- **What it looks for.** A page wider than the screen; on a phone, buttons and links under 44 × 44 px (not a link inside a sentence); controls with no name, which a screen reader cannot say; text that hardly stands out from what is behind it (a contrast under 4.5, or 3 for large text); and letters under 12 px. Text over a picture or a gradient is not judged. It does not say whether the page is easy to understand: that takes a person.
- **Only what is new.** The same pages of the published release are opened once per release, in the same short copy its speed is measured in. What it already had is only counted; a price or a date that changed does not make it new. Until it was looked at, the card says that what is new is not known yet.
- **Where.** On the copy's card in the [Roads tab](../guide/caminos.md#live-copies), with **See where**: a picture of the page (its first 3000 px) with a number on each thing. The pull request's comment lists the first 8. The next push looks again.

The last look at each pull request, with its pictures, is kept for 30 days. A picture shows what the copy shows, to whoever can see the app: sample data, never production's.

## Exploring it {#explore}

Tests check what somebody thought of. **Explore it**, on a copy's card, asks an agent to use the copy as a person would and look for what nobody did: a total that goes below zero, a form that forgets what was typed, a button that says nothing.

- **You ask for it.** Say what to try, for how long (10, 20 or 40 minutes) and the most it may spend (from $0.10 to $10.00). It never starts by itself. Whoever may merge can ask; everyone who sees the app can read what it found.
- **What it does.** The browser of the tests' image opens the copy, and the agent opens pages, types, presses, goes back, reloads, changes to a phone's screen and cuts the connection. It reads the page's text, not pictures. It signs in with the tests' `secretEnv` when the copy has those Secrets; the browser types their values and the model sees only their names.
- **What it cannot do.** The browser stays in the copy: a link that leads out is not opened, a redirect that leads out brings it back, and it sends no form to another address. It has nothing of production: no data, no Secrets. What the copy's own server does with an outside service is the app's.
- **What it costs.** Each step calls the AI model, on the organization's AI and within its caps. Before each call rendimiento works out the most that one could cost, at the list prices, and stops if it would go past what you allowed.
- **While it goes** the page shows the minute, the money, each step and the last thing it found. **Stop and see what there is** ends it and keeps what it found. Only one exploration runs at a time, so another waits its turn. A push to the branch changes the copy and ends it too.
- **What it found.** Each finding says how bad it is (*serious*, *annoying* or *to be confirmed*, when it was seen only once), how to see it, and has a picture of the page. **Create an encargo** sends it to work, **Open in the copy** takes you there and **It is no problem** sets it aside. At the end it says what worked and what it did not get to try. The bell tells whoever asked for it.

**It only informs**: nothing here stops a run or a merge. An agent can be wrong, so follow its steps before you fix something.

It needs a copy in a cluster, tests of the app's own (`tests:`) in an image with Playwright for Node, and an Anthropic model. An app only seen by a local model is not explored. If it cannot start, the page says why. Each copy keeps its last explorations for 30 days.

## Exploring the published site {#explore-live}

**Explore the published site**, in Roads and in the app's overview, sends the same agent to the site people are using. There it **only looks**: it opens pages, follows links, searches, filters and looks at them as on a phone. Use it to find what only real data shows, like a number that says one thing on one page and another on the next.

- **Its browser sends nothing.** rendimiento starts it in a mode that lets only reads out, whatever the page or the agent tries: a form, a vote, a purchase or a message is stopped before it leaves. It writes only in searches and filters, and closes the boxes that ask to confirm something.
- **It does not sign in.** It gets none of the app's Secrets, not even its tests' account, so it sees what a visitor sees.
- **It is a real visit.** It loads real pages, one at a time, and may show in your server's logs. A link that changes something just by being opened is the one thing it cannot tell apart; the agent is told to leave those alone.
- **A page that needs to send something to work fails for it.** The agent knows and should not report it, but check its steps before you make an encargo.

You ask for it the same way, with its time and its most money, and it ends the same way. Publishing a new version ends it. It needs the app published in a cluster, `tests:` in that version, and Playwright 1.48 or later in their image.

## When they are deleted {#when-deleted}

- On **closing or merging** the pull request, at once (the namespace and the DNS record).
- After **7 days with no push** (`previews.keep`, up to 30), so an abandoned pull request does not hold a copy for ever.
- At most **3 copies awake per app** (`previews.max`): the next one [waits in line](../guide/caminos.md#line), and the one that gives its place sleeps with its data and says so in its comment. A short copy for checks en seco counts, but never sleeps, nor puts one to sleep.
- A loop in `platform`, like `mergeLoop`, deletes any namespace with the preview label whose pull request is closed or gone, so a missed webhook does not leave a copy behind.

## What the agent does {#what-the-agent-does}

When the copy answers, a **verification agent** runs, as one of the platform's agents (so on the AI gateway, within the organization's cap, recorded in the Ruta):

1. **With the app's browser tests.** If the app has them (the `web/e2e` kind, Playwright), they run as a task against the copy's address, in the Playwright image, with the copy's own test user. They are the first choice because they are deterministic and cost no AI.
2. **With generated tests (step 13).** When the app has none, or the diff touches pages they do not cover, the agent generates a walk-through from the diff and the pages it can reach, runs it with the same Playwright image, and keeps the script in the comment, so a person can add it to the repository.
3. **Reading the result.** It looks at failed steps, screenshots, console errors, and the copy's traces and logs (the app's `observe:` data, in the copy's namespace), and writes what it did, what passed, what failed and what it could not check.

The agent **comments; it never approves, merges or deploys**: the merge stays a person's, as everywhere else in rendimiento. If it cannot reach the copy or the tests are flaky, it says so rather than say it passed.

## What it costs {#cost}

- **Cluster:** one replica per service, requests at a quarter of the app's, a `ResourceQuota` per preview namespace, and the cap of 3 copies. On a Raspberry Pi cluster that is the number that matters: the page of the app shows the memory its live copies hold, and the Environment checks warn when previews take more than a share of the cluster (10% by default).
- **Database:** an empty database is free. `copy` costs the size of the backup per copy, which is why it is opt-in and capped.
- **AI:** each verification counts on the organization's monthly cap; generated tests cost more than the app's own. The app's page shows what the agent spent per pull request, and the verification can be set to *only the app's tests*.
- **Builds:** none extra: it reuses the branch's run.

## Order of work {#order-of-work}

Each slice is merged on its own and useful alone:

1. **The spec and the render:** `previews:` in `internal/spec` (validate, CRD markers, `web/src/api/`, an example in `internal/spec/ejemplos`) and the preview namespace in `internal/render`, with envtests.
2. **The copy:** the `pull_request` webhook, deploying the passed run, the address, the check with its link, and deleting on close, idle and the cap.
3. **The comment:** one edited comment with the link and the deadline.
4. **The agent, with the app's tests**, then **with generated tests** (step 13).
5. **Data:** `seed`, then `copy` with `scrub`.

The goal is met when a pull request of the tips app shows the link to its preview and the agent's comment. Until slice 4 the comment is only the link and the deadline.

## Open questions {#open-questions}

- Which tips app, and does it have browser tests today? Slice 4 depends on it.
- Is the 10% cluster share right for the Pi cluster, or should previews be off there and only run on the larger nodes?
- Should `copy` exist at all, or is `seed` enough? It is the only slice that puts real data outside production.
