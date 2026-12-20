// The integration queue of an app that merges by itself (encargo 118): a pull request a person (or a policy) said to
// merge is first tested on top of the default branch, and goes in only if that passes; up to N at once, each on top of
// the ones ahead of it (encargo 184). These are the lines that say where one stands: on a delivered or accepted encargo's row, in Deliveries → Open branches, and on the
// run that was approved.
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, type App, type IntegrationStatus, type IntegrationTurn, type Run } from "../api";
import { t } from "../i18n";

/** What an entry's candidate waits for or is tested with, in words. */
function comoVa(c: IntegrationTurn, branch: string): string {
  const list = (c.ahead ?? []).map((n) => `#${n}`).join(", ");
  if (c.state === "queued") return t("Waits for the ones ahead of it, then it is tested on top of {branch}", { branch });
  if (c.state === "passed") return t("Passed with {list} ahead; it goes in after them", { list });
  if (c.state === "unsure") return t("Did not pass with {list} ahead: once they are in or out, it leaves the queue or is tested again without them", { list });
  return list
    ? t("Tested now with {list} ahead, on top of {branch}; it is merged only if it passes", { list, branch })
    : t("Tested now on top of {branch}; it is merged only if it passes", { branch });
}

/** One line: waiting its turn, tested now on top of the default branch, or out of the queue because that failed. */
export function ColaLinea({ app, branch, c }: { app: string; branch: string; c: IntegrationTurn }) {
  const run = c.run ? <> · <Link to={`/apps/${app}/runs/${c.run}`}>{t("run #{id}", { id: c.run })}</Link></> : null;
  if (c.state === "failed") {
    return (
      <p className="cola-integra small" role="status">
        <span className="badge bad">{t("Out of the queue")}</span>{" "}
        {c.failed?.length
          ? t("The merge with {branch} failed in {steps}: not merged", { branch, steps: c.failed.join(", ") })
          : t("The merge with {branch} failed: not merged", { branch })}
        {run}
      </p>
    );
  }
  return (
    <p className="cola-integra small" role="status">
      <span className={`badge ${c.state === "testing" ? "warn live" : c.state === "passed" ? "ok" : c.state === "unsure" ? "warn" : ""}`}>{t("In the queue, turn {n}", { n: c.turn ?? 1 })}</span>{" "}
      {comoVa(c, branch)}
      {run}
    </p>
  );
}

/** The queue entry of an open branch, if it has one: the pull request at the commit it shows. */
export function colaDe(cola: IntegrationTurn[] | undefined, pr: number | undefined, sha: string): IntegrationTurn | undefined {
  if (!pr || !cola) return undefined;
  return cola.find((c) => c.pull === pr && c.head === sha);
}

/** On the page of a run that was approved, in an app that merges through its queue: where it stands, read again while it waits. */
export function EnCola({ run, app }: { run: Run; app: App }) {
  const [status, setStatus] = useState<IntegrationStatus>();
  const waiting = run.merge === "queued" && status?.state !== "merged" && status?.state !== "failed" && status?.state !== "superseded";
  useEffect(() => {
    let alive = true;
    const read = () => api.integrationStatus(run.id).then((s) => { if (alive) setStatus(s); }, () => {});
    read();
    const timer = waiting ? setInterval(() => { if (document.visibilityState === "visible") read(); }, 15000) : undefined;
    return () => { alive = false; if (timer !== undefined) clearInterval(timer); };
  }, [run.id, waiting]);
  if (!status?.id || !status.merges) return null;
  const state = status.state === "passed" && !status.ahead?.length ? "testing" : status.state; // the first: it goes in now
  if (!state || state === "superseded" || state === "merged") return null;
  return (
    <div className="card" id="cola-integra">
      <ColaLinea app={app.name} branch={app.defaultBranch}
        c={{ id: status.id, pull: run.pull ?? 0, branch: run.branch, head: run.sha, state, turn: status.turn, ahead: status.ahead, run: status.candidateId, at: run.createdAt }} />
    </div>
  );
}
