import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, session, type App, type IntegrationStatus, type Run } from "../api";
import { useConexion } from "../conexion";
import { t } from "../i18n";
import { apagado } from "./conexion-aviso";

export function ProbarIntegracion({ app, run }: { app: App; run: Run }) {
  const [status, setStatus] = useState<IntegrationStatus>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [deployment, setDeployment] = useState<number>();
  const conexion = useConexion();
  const active = status?.state === "queued" || status?.state === "testing" || status?.state === "passed";
  useEffect(() => {
    let alive = true;
    const read = () => {
      api.integrationStatus(run.id).then((result) => { if (alive) setStatus(result); }, () => {});
    };
    read();
    const timer = active ? setInterval(() => {
      if (document.visibilityState === "visible") read();
    }, 10000) : undefined;
    return () => { alive = false; if (timer !== undefined) clearInterval(timer); };
  }, [run.id, active]);

  const canRequest = (app.role ?? session.role) !== "guest";
  if (!status || (!canRequest && !status.id)) return null;
  const states = {
    queued: t("Waiting for an integration candidate"),
    testing: t("Integration candidate in CI"),
    passed: t("Integration candidate passed CI"),
    unsure: t("Integration candidate did not pass CI"),
    failed: t("Integration candidate did not pass CI"),
    superseded: t("The pull request changed or closed."),
    merged: t("Merged"),
  };
  return (
    <div className="card row">
      {canRequest && (!status.id || status.state === "failed") && (
        <button {...apagado(conexion, busy)} onClick={() => {
          setBusy(true);
          setError("");
          api.requestIntegrationTest(run.id).then(setStatus, (err: Error) => setError(err.message)).finally(() => setBusy(false));
        }}>{t("Test with {branch}", { branch: app.defaultBranch })}</button>
      )}
      <span className="small muted" aria-live="polite">
        {status.state ? states[status.state] : t("Queues tests on the combined commit of an open pull request.")}
      </span>
      {status.candidateId && <Link to={`/apps/${app.name}/runs/${status.candidateId}`}>{t("View candidate run")}</Link>}
      {status.publishable && status.candidateId && !deployment && (
        <button {...apagado(conexion, busy)} onClick={() => {
          const candidateId = status.candidateId;
          if (!candidateId || !window.confirm(t("Publish the tested candidate and queue deployment?"))) return;
          setBusy(true);
          setError("");
          api.approveInternalPublication(run.id, candidateId).then((deploy) => {
            setDeployment(deploy.id);
            setStatus({ ...status, state: "merged", publishable: false });
          }, (err: Error) => setError(err.message)).finally(() => setBusy(false));
        }}>{t("Publish tested candidate")}</button>
      )}
      {deployment && <Link to={`/apps/${app.name}/runs/${deployment}`}>{t("View deployment run")}</Link>}
      {error && <span role="alert">{error}</span>}
    </div>
  );
}
