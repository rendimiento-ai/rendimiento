# Visits (Umami)

If your apps are counted by [Umami](https://umami.is) (open-source, cookie-free web analytics), rendimiento shows their visitors where you already look: a **Visits** tab on every app, and a **Visitors** panel on the [Numbers](../start/tour.md#numbers) page (the home page keeps one line of it). rendimiento only reads Umami; it never changes it.

On **Numbers**, operators can switch between visitor and delivery metrics, **Use of the interface** and **Señales de vida**. If a query fails, choose **Try again** in that section. A failed query does not mean zero visits.

Choose **Visits** or **Page views**, then select an app or its comparison bar. Pick a day to see the exact count and the paper flags over the town. The key explains how much each flag represents. The chart covers the seven complete days before today in the time zone shown. Expand **Visitors** to compare the rolling totals through now with the previous period. The two windows can give different totals.

## What you see {#what-you-see}

On an app's **Visits** tab, for **today**, **yesterday**, the last **7** or **30 days**, or **another day** you pick (up to 90 days back):

- **Tiles**: visitors, page views, visits, the share of visits that left after one page (the bounce rate), the average visit, and the visitors right now (last 5 minutes). Each tile says how it changed against the period before, in words.
- **A chart** of visitors and page views per hour (a single day) or per day, with a tooltip; how many are **on the site now** sits beside the ranges.
- **Top lists**: the most viewed pages, where visitors come from (referrers) and their countries.
- **The visitors** of that time, newest first: when, the country and city, the device and browser, how many pages and for how long. Open one to see **the pages they saw, in order**, where they came from, and any event. Each line is an anonymous visit: Umami doesn't keep who the person is, and neither does rendimiento.
- **Open in Umami →**, for everything else (when `UMAMI_PUBLIC_URL` is set).

On the Numbers page (and on the home page, behind **Visitors by app**, unless you turn the visits off in [Customize](../start/tour.md#customize-home)), **Visitors, last 7 days** counts each Umami site once, just like the daily chart. A shared site still appears in the figures for each app that uses it, so the rows can add up to more than the total. There is one row per app (most visited first) and its change against the 7 days before. When rendimiento's own pages are counted too ([`UMAMI_WEBSITE_ID`](../reference/config.md)), an administrator of the platform's organization sees them in a last row of their own, outside the totals; nobody else does.

The numbers are kept for two minutes, so the pages stay fast and Umami is not asked the same thing again and again; after that, for up to an hour, the kept ones show at once while new ones are read behind them. An app's page asks only for what it shows above its tabs and on its overview (the totals and the little chart of the last 24 hours and 7 days), and rendimiento reads those ahead for every app, when it starts and every half hour, so opening an app never waits for Umami, not even right after an update. Days and hours are counted in `PUBLIC_STATS_TZ` (default UTC).

## How apps are matched {#how-apps-are-matched}

Nothing to configure per app: an Umami website belongs to an app when its **domain** is one of the app's hostnames (`domain` and `aliases` in [`rendimiento.yaml`](spec.md)). Case, `https://`, a port, a path and a leading `www.` are ignored. An app with several services on different domains shows one section per website.

If no website matches, the tab says which hostnames are missing and shows the tracking script to add.

## Setting it up {#setting-it-up}

rendimiento signs in to Umami with its own **view-only** user. Even if that password leaked, it could not change or delete anything in Umami. In Umami, as an administrator:

1. **Create the user.** *Settings → Users → Create user*: user name `rendimiento`, a long random password, role **View only**.
2. **Put the websites in a team.** A view-only user sees only the websites of the teams it belongs to. *Teams → Create team* (for example `rendimiento`). Then, on each website you want in rendimiento, *Settings → Transfer* it to that team. You stay the team's owner and keep full control.
3. **Add the user to the team.** On the team, *Add member*: `rendimiento`, role **Team view only**.

Then give rendimiento the address and the credentials:

```yaml
# the rendimiento ConfigMap
UMAMI_URL: http://umami.umami.svc.cluster.local:3000   # Umami inside the cluster
UMAMI_PUBLIC_URL: https://umami.example.com            # optional: for "Open in Umami" links
UMAMI_WEBSITE_ID: 00000000-1111-2222-3333-444444444444 # optional: count the visits to rendimiento itself
```

```bash
# the password is typed, never saved in the shell history
read -rsp 'Umami password: ' P && kubectl -n rendimiento-system create secret generic rendimiento-umami \
  --from-literal=UMAMI_USERNAME=rendimiento --from-literal=UMAMI_PASSWORD="$P"; unset P
kubectl -n rendimiento-system rollout restart deployment/rendimiento
```

The **Environment** page shows **Visitor numbers (Umami)** as working, with how many websites rendimiento can read. If it says Umami refused the password, check the secret. If it can read fewer websites than you expect, check that they are in the team.

!!! tip "Umami is reached inside the cluster"
    `UMAMI_URL` should be Umami's Service, not its public address: the numbers then never leave the cluster, and Cloudflare or the public ingress are not involved.

## Security {#security}

- The Umami user is **view-only**: rendimiento can read numbers, nothing more.
- The password lives only in the `rendimiento-umami` Secret. It is never shown in the UI or returned by the API, and the session token Umami returns stays in memory.
- The Visits routes need a signed-in session, like the rest of the API.
