# Use of the interface

rendimiento notes how its own pages are used, so that clicks can be taken away where they cost the most: which pages people open, from which, how long they take to show their data, and which main buttons are used. It is kept in rendimiento's own database, as totals per day, and never says who. The platform's administrators see it on the **Use** page (**Members → Use of the interface**, or `/uso`), and turn it off there.

Choose 7, 14 or 30 days. One monarch flies over the town at the top for each page of **the longest common path** (up to 8), and none until people walk at least three pages the same way. The path comes first, with how often each page was opened. Then come the four lists (most opened pages, slowest to show their data, most common moves, actions used most), each row with a bar for its share. On a phone each measured page has a card with its average, the share of loads taking at least two seconds and the sample size. The tabs under the town return to **Numbers** or open **Señales de vida**.

When you change the period, the previous counts disappear. If the query fails, choose **Try again** to read the selected period. **Stages** shows the last 30 days separately, even when you pick 7 or 14 days above.

## What is noted {#what-is-noted}

On every move inside the interface, the browser queues one line and sends the queue every 15 seconds, and when the tab is hidden or closed:

- **The page opened, by its kind:** its route pattern, like `/apps/:name/runs/:id` ("a run"), never its address. No app's name, no run's number, no search.
- **The page it came from**, the same way (nothing on the first page of a visit).
- **How long the page took to show its data:** from the moment the address changes until the page puts its data on screen. Only the pages that say when their data is in are measured: Apps, an app, a run, the Universe, a request, Environment and the Use page. The others count their visits only, rather than a wrong time. A time over 60 seconds, or in a hidden tab, is not noted.
- **The main buttons used**, by a short fixed name: *Build now*, *Retry a run*, *Cancel a run*, *Merge this branch*, *Roll back*, *Dismiss a problem*, *Ask the agent why it failed*, *Open a step*, *Switch day and night*, *Switch the language*, and which section of an app's page was opened (*Runs*, *Roads*, *Visits*…, never which app).

The server accepts only the interface's own route patterns and that closed list of actions, at most 100 lines at once, and refuses anything else. It keeps **totals per day** (UTC): how many times each page was opened, each move from one page to another and each action, and for the times a count, a sum and five buckets (under 0.5 s, 1 s, 2 s, 4 s, and 4 s or more). Days older than 90 are deleted.

## What is never noted {#what-is-never-noted}

- **Who:** no account, no session, no address of the computer. A batch is not written in the [bitácora](../architecture/security.md#the-bitacora) either, which would tie it to who sent it.
- Anything people type, and what the pages show.
- Anything from a read-only demo link.
- Nothing leaves the installation: the use is not part of the [señales de vida](senales.md).

## Turning it off {#turning-it-off}

It is on by default. An administrator of the platform turns it off with the switch at the top of the **Use** page; the interface learns it when it opens and then sends nothing. What was already counted stays until its 90 days pass.

## Reading the Use page {#reading-the-use-page}

Choose the last 7, 14 or 30 days.

- **Most opened pages:** where people spend their visits.
- **Slowest to show their data:** the average time of each measured page; hold the pointer over a row for its share of views that took 2 seconds or more. The table below has the same numbers.
- **Most common moves:** from one page to the next. A move that is made many times between two pages is a candidate for a shortcut.
- **Actions used most:** which buttons, on which page.
- **The longest common path:** an estimate. From the most common first page it follows, at each page, the most common next one, while that move is still common. The same people need not have walked all of it; it shows how many clicks a frequent task costs.

The numbers start appearing as people use the interface.

## Stages {#stages}

Each release of rendimiento itself (the app named by `SELF_APP`) whose changes touched the interface (`web/`) is a **stage**: its number, its day, its branch and the line of its change file (`cambios/<branch>.md`), read once from the repository and kept. On the Use page the days' views are drawn as bars, each day in the color of the last stage before it, with a flag on each stage's day; press a flag (or choose it under **Before and after**) to compare the same days before and after it, at most seven, leaving its own day out since it holds both:

- **Views a day.**
- **Pages for each run opened**: all the views over the views of a run's page. Fewer means a shorter way to the runs, and shows green.
- **Time to data**, on the pages that are measured. Shorter shows green.
- **Section opened most** of an app's page, with its share of the sections opened.

While fewer than three days have passed since a stage, it says so: too few to conclude anything. An installation that does not build itself (no `SELF_APP`) has no stages, and says that instead. `GET /api/uso/etapas?dias=30` (7, 14, 30 or 90; operators) answers the same.
