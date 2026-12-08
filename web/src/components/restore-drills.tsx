import { useEffect, useState } from "react";
import { duration, envApi, type RestoreDrillAttempt } from "../api";
import { locale, t } from "../i18n";
import { ErrorBox, usePoll } from "./ui";

function resultLabel(result: RestoreDrillAttempt["result"]) {
  switch (result) {
    case "verified": return t("Restoration verified");
    case "backup_unavailable": return t("Backup unavailable");
    case "restore_failed": return t("Restoration failed");
    case "data_mismatch": return t("Restored data did not pass verification");
    case "cleanup_failed": return t("Temporary copy cleanup failed");
  }
}

function Attempt({ attempt }: { attempt: RestoreDrillAttempt }) {
  return <div className="stack-sm">
    <div><span className={`badge ${attempt.result === "verified" ? "ok" : "bad"}`}>{resultLabel(attempt.result)}</span></div>
    <div className="small muted">
      <time dateTime={attempt.finishedAt}>{new Date(attempt.finishedAt).toLocaleString(locale)}</time>
      {" · "}{duration(attempt.startedAt, attempt.finishedAt)}
    </div>
    {attempt.backup && <div className="small">{t("Backup")} <code>{attempt.backup}</code></div>}
  </div>;
}

export function RestoreDrills() {
  const { data, error } = usePoll(envApi.restoreDrills, [], 60000);
  return <section className="stack-sm" aria-labelledby="entorno-restore-drills">
    <h4 id="entorno-restore-drills">{t("Restore drills")}</h4>
    <RestoreDrillControls />
    {error ? <ErrorBox error={error} /> : !data ? <p className="small muted">{t("Loading…")}</p> :
      data.length === 0 ? <p className="small muted">{t("No restore drills have been recorded yet.")}</p> :
      <div className="stack">
        {data.map((row) => <article className="card stack-sm" key={row.app ?? ""}>
          <h5>{row.app ?? t("Platform database")}</h5>
          <dl className="stack-sm">
            <div>
              <dt><strong>{t("Latest attempt")}</strong></dt>
              <dd style={{ margin: 0 }}><Attempt attempt={row.lastAttempt} /></dd>
            </div>
            <div>
              <dt><strong>{t("Latest successful restore")}</strong></dt>
              <dd style={{ margin: 0 }}>{row.lastSuccess ? <Attempt attempt={row.lastSuccess} /> :
                <span className="small muted">{t("No verified restoration yet.")}</span>}</dd>
            </div>
          </dl>
        </article>)}
      </div>}
  </section>;
}

function RestoreDrillControls() {
  const { data: targets } = usePoll(envApi.restoreDrillTargets, []);
  const [app, setApp] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [queued, setQueued] = useState<number>();
  const [error, setError] = useState<unknown>();
  if (!targets?.length) return null;
  const target = app !== undefined && targets.includes(app) ? app : targets[0];
  async function enqueue() {
    setBusy(true);
    setError(undefined);
    try {
      setQueued((await envApi.queueRestoreDrill(target)).id);
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  }
  return <>
    <div className="row" style={{ flexWrap: "wrap" }}>
      <label>
        {t("Database to verify")}{" "}
        <select value={target} onChange={(e) => setApp(e.target.value)} disabled={busy}>
          {targets.map((name) => <option key={name} value={name}>{name || t("Platform database")}</option>)}
        </select>
      </label>
      <button onClick={enqueue} disabled={busy}>{t("Test a restoration")}</button>
    </div>
    {queued !== undefined && <RestoreDrillNotice key={queued} id={queued} />}
    <ErrorBox error={error} />
  </>;
}

function RestoreDrillNotice({ id }: { id: number }) {
  const [result, setResult] = useState<RestoreDrillAttempt["result"]>();
  useEffect(() => {
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    async function check() {
      const response = await envApi.restoreDrillResult(id).catch(() => undefined);
      if (!active) return;
      if (response?.result) setResult(response.result);
      else timer = setTimeout(check, 5000);
    }
    void check();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [id]);
  return <p role="status">{result
    ? t("Restore drill #{id}: {result}", { id, result: resultLabel(result) })
    : t("Restore drill #{id} queued.", { id })}</p>;
}
