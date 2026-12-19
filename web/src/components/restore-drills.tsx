import { useEffect, useState, type ReactNode } from "react";
import { duration, envApi, timeAgo, type RestoreDrillAttempt, type RestoreDrillStatus } from "../api";
import { Ficha24, Panel24, Pliegue24 } from "../cotija/Entorno24";
import { locale, t, tn } from "../i18n";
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

function Attempt({ titulo, attempt, children }: { titulo: string; attempt?: RestoreDrillAttempt; children?: ReactNode }) {
  return (
    <div>
      <dt>{titulo}</dt>
      <dd>{attempt ? (
        <>
          <Ficha24 tono={attempt.result === "verified" ? "ok" : "bad"}>{resultLabel(attempt.result)}</Ficha24>
          <small>
            <time dateTime={attempt.finishedAt}>{new Date(attempt.finishedAt).toLocaleString(locale)}</time>
            {" · "}{duration(attempt.startedAt, attempt.finishedAt)}
          </small>
          {attempt.backup && <small>{t("Backup")} <code>{attempt.backup}</code></small>}
        </>
      ) : children}</dd>
    </div>
  );
}

/** The restore drills: a fold per database, with its latest attempt, its latest good one and the button to try again. */
export function RestoreDrills() {
  const { data, error } = usePoll(envApi.restoreDrills, [], 60000);
  const { data: targets } = usePoll(envApi.restoreDrillTargets, []);
  const puestos = new Map<string, RestoreDrillStatus | undefined>((data ?? []).map((row) => [row.app ?? "", row]));
  for (const app of targets ?? []) if (!puestos.has(app)) puestos.set(app, undefined);
  // What went wrong first: it opens by itself.
  const filas = [...puestos].sort(([, a], [, b]) => Number(b ? b.lastAttempt.result !== "verified" : 0) - Number(a ? a.lastAttempt.result !== "verified" : 0));
  const verificadas = (data ?? []).filter((r) => r.lastAttempt.result === "verified").length;
  return (
    <Panel24 id="entorno-restore-drills" titulo={t("Restore drills")}>
      <div className="caja-entorno24 fila-entorno24">
        <div>
          <strong>{t("Does each backup come back?")}</strong>
          <small>{t("Each drill restores a copy apart, checks its tables and rows, and deletes it.")}</small>
        </div>
        {!!data?.length && <Ficha24 tono={verificadas === data.length ? "ok" : "warn"}>{tn(verificadas, "{n} drill verified", "{n} drills verified")}</Ficha24>}
      </div>
      {error ? <div className="caja-entorno24"><ErrorBox error={error} /></div> : !data ? <p className="caja-entorno24">{t("Loading…")}</p> : (
        <>
          {data.length === 0 && <p className="caja-entorno24">{t("No restore drills have been recorded yet.")}</p>}
          {filas.map(([app, row], i) => (
            <Pliegue24 key={app} abierto={i === 0 || (!!row && row.lastAttempt.result !== "verified")}
              titulo={<span className="nombre-entorno24">{app || t("Platform database")} · {row ? resultLabel(row.lastAttempt.result) : t("Not tried yet")}</span>}>
              {row && (
                <>
                  <p>{t("Last drill {when}.", { when: timeAgo(row.lastAttempt.finishedAt) })}</p>
                  <dl className="datos-entorno24">
                    <Attempt titulo={t("Latest attempt")} attempt={row.lastAttempt} />
                    <Attempt titulo={t("Latest successful restore")} attempt={row.lastSuccess}>{t("No verified restoration yet.")}</Attempt>
                  </dl>
                </>
              )}
              {targets?.includes(app) && <Ensayar app={app} />}
            </Pliegue24>
          ))}
        </>
      )}
    </Panel24>
  );
}

/** Asks for a drill of one database now, and says how it went. */
function Ensayar({ app }: { app: string }) {
  const [busy, setBusy] = useState(false);
  const [queued, setQueued] = useState<number>();
  const [error, setError] = useState<unknown>();
  async function enqueue() {
    setBusy(true);
    setError(undefined);
    try {
      setQueued((await envApi.queueRestoreDrill(app)).id);
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="ensayar-entorno24">
      <button onClick={enqueue} disabled={busy}>{t("Test a restoration")}</button>
      {queued !== undefined && <RestoreDrillNotice key={queued} id={queued} />}
      <ErrorBox error={error} />
    </div>
  );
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
