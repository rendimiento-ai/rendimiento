// The security agent's page (encargo 170, Seguridad 5): each vulnerability it saw in the OSV advisories (or an agent
// suggested), crossed with what every app runs, with the apps it affects and the total cost of fixing them all. One
// button sends an agent to each app, each on its own branch and ahead of the queue; each app shows where its fix stands
// (fixing, ready, deployed, failed → with another agent); and «Deploy to all now», a person's only, integrates and deploys
// every app whose branch passed. A retention never hides a vulnerability: an app that holds the package back is shown
// as affected, with its retention named.
import { useState } from "react";
import { Link } from "react-router-dom";
import { api, session, timeAgo, type AvisoSeguridad, type DesplegadaSeg, type EstadoSegApp, type Gravedad, type SegApp } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { Plaza24 } from "../cotija/Plaza24";
import { useConexion } from "../conexion";
import { apagado } from "../components/conexion-aviso";
import { textoMandar } from "../components/seguridad-agente";

const gravedadTexto: Record<Gravedad, string> = { critica: "severity: critical", alta: "severity: high", media: "severity: medium", baja: "severity: low" };
const gravedadTono: Record<Gravedad, string> = { critica: "bad", alta: "bad", media: "warn", baja: "idle" };

/** Each state of an app's fix, in words and as a badge's tone. */
const estadoTexto: Record<EstadoSegApp, string> = {
  afectada: "affected",
  arreglando: "an agent is fixing it",
  lista: "ready to deploy",
  integrando: "deploying",
  desplegada: "deployed",
  con_otro: "failed → with another agent",
  fallo: "failed: a person looks at it",
};
const estadoTono: Record<EstadoSegApp, string> = {
  afectada: "warn", arreglando: "idle", lista: "ok", integrando: "idle", desplegada: "ok", con_otro: "warn", fallo: "bad",
};

function AppFila({ x }: { x: SegApp }) {
  return (
    <li className="seg-app">
      <Link to={`/apps/${x.app}`}><b>{x.app}</b></Link>
      <code className="small">{x.version}</code>
      {x.archivo && <span className="small muted">{x.archivo}</span>}
      <span className={`badge ${estadoTono[x.estado]}`}>{t(estadoTexto[x.estado])}</span>
      {x.intentos > 1 && <span className="small muted">{t("try {n}", { n: x.intentos })}</span>}
      {x.retencionId && <span className="badge warn" title={t("A retention does not hide a vulnerability: the agent updates past it and says so.")}>{t("held back by a retention")}</span>}
      {x.encargoId && <Link className="small" to={`/ruta?tab=encargos#encargo-${x.encargoId}`}>{t("encargo {n}", { n: x.encargoId })}</Link>}
      {x.runId && <Link className="small" to={`/apps/${x.app}/runs/${x.runId}`}>{t("run {n}", { n: x.runId })}</Link>}
      {x.nota && <div className="small muted seg-nota">{x.nota}</div>}
    </li>
  );
}

function Aviso({ a, onChange }: { a: AvisoSeguridad; onChange: () => void }) {
  const conexion = useConexion();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [hechas, setHechas] = useState<DesplegadaSeg[]>();
  const [descartar, setDescartar] = useState(false);
  const [razon, setRazon] = useState("");
  const apps = a.apps ?? [];
  const afectadas = apps.filter((x) => x.estado === "afectada").length;
  const hacer = (p: Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    p.then(() => onChange(), setError).finally(() => setBusy(false));
  };
  const mandar = () => hacer(api.mandarSeguridad(a.id));
  const desplegar = () => hacer(api.desplegarSeguridad(a.id).then((r) => setHechas(r.desplegadas)));
  const cerrada = a.estado === "cerrado" || a.estado === "descartado";
  return (
    <article className={`card seg-aviso${cerrada ? " cerrada" : ""}`} id={`aviso-${a.id}`}>
      <header className="row" style={{ flexWrap: "wrap", gap: 6, alignItems: "baseline" }}>
        <span className={`badge ${gravedadTono[a.gravedad]}`}>{t(gravedadTexto[a.gravedad])}</span>
        <strong>{a.paquete}{a.rango ? ` ${a.rango}` : ""}</strong>
        <span className="small muted">{a.ecosistema === "runtime" ? t("runtime") : a.ecosistema}</span>
        <span className="mono small">{a.aviso}</span>
        {(a.alias ?? []).length > 0 && <span className="small muted">{(a.alias ?? []).join(", ")}</span>}
        <span className="small muted">· {timeAgo(a.createdAt)}</span>
      </header>
      {a.resumen && <p className="small">{a.resumen}</p>}
      {a.fuente === "agente" && <p className="small muted">{t("Suggested by {who}: {why}", { who: a.sugeridoPor ?? "", why: a.razon ?? "" })}</p>}
      {a.arreglo && <p className="small">{t("Fixed in {v}.", { v: a.arreglo })}</p>}
      {a.retenidas > 0 && (
        <p className="alert warn small">
          {tn(a.retenidas, "{n} app holds this package back with a retention. A retention does not hide a vulnerability: the agent updates past it and says so in its delivery.", "{n} apps hold this package back with a retention. A retention does not hide a vulnerability: the agent updates past it and says so in its delivery.")}
        </p>
      )}
      <ul className="seg-apps">{apps.map((x) => <AppFila key={x.appId} x={x} />)}</ul>
      {apps.length === 0 && <p className="small muted">{t("No app runs an affected version.")}</p>}
      {a.mandadoPor && a.mandadoAt && <p className="small muted">{t("Sent by {who} {when}.", { who: a.mandadoPor, when: timeAgo(a.mandadoAt) })}</p>}
      {a.desplegadoPor && a.desplegadoAt && <p className="small muted">{t("Deployed by {who} {when}.", { who: a.desplegadoPor, when: timeAgo(a.desplegadoAt) })}</p>}
      {a.estado === "descartado" && <p className="small muted">{t("Set aside.")}</p>}
      {hechas && hechas.some((h) => h.error) && (
        <ul className="alert small">{hechas.filter((h) => h.error).map((h) => <li key={h.app}>{h.app}: {h.error}</li>)}</ul>
      )}
      {a.puede && !cerrada && (
        <div className="row" style={{ flexWrap: "wrap", gap: 8 }}>
          {afectadas > 0 && (
            <button type="button" className="primary" title={t("Opens one encargo per app, each on its own branch and ahead of the queue; nothing is deployed until you press «Deploy to all now»")}
              {...apagado(conexion, busy)} onClick={mandar}>
              {busy ? t("Sending…") : textoMandar(a)}
            </button>
          )}
          {a.listas > 0 && (
            <button type="button" className="primary" title={t("Integrates and deploys, at once, every app whose branch passed; only a person presses it")}
              {...apagado(conexion, busy)} onClick={desplegar}>
              {tn(a.listas, "Deploy to all now ({n} ready)", "Deploy to all now ({n} ready)")}
            </button>
          )}
          {session.role === "admin" && !descartar && (
            <button type="button" className="small link" onClick={() => setDescartar(true)}>{t("It does not apply")}</button>
          )}
        </div>
      )}
      {descartar && (
        <form className="row" style={{ gap: 6 }} onSubmit={(e) => { e.preventDefault(); hacer(api.descartarSeguridad(a.id, razon.trim())); }}>
          <input value={razon} onChange={(e) => setRazon(e.target.value)} placeholder={t("Why it does not apply")} aria-label={t("Why it does not apply")} style={{ flex: 1 }} />
          <button type="submit" className="small" {...apagado(conexion, busy || !razon.trim())}>{t("Set aside")}</button>
          <button type="button" className="small link" onClick={() => setDescartar(false)}>{t("Cancel")}</button>
        </form>
      )}
      {error !== undefined && <ErrorBox error={error} />}
    </article>
  );
}

/** /seguridad: the open advisories first, then (asked for) the last 30 days'. */
export function SeguridadPage() {
  const [todos, setTodos] = useState(false);
  const { data, error, reload } = usePoll(() => api.avisosSeguridad(todos), [todos], 30000);
  const abiertos = (data ?? []).filter((a) => a.estado === "abierto" || a.estado === "mandado");
  const otros = (data ?? []).filter((a) => a.estado !== "abierto" && a.estado !== "mandado");
  return (
    // Both shields up only once it is known that nothing is open.
    <Plaza24 lugar="seguridad" flags={data && abiertos.length === 0 ? 2 : 1}
      linea={data && (abiertos.length ? tn(abiertos.length, "{n} vulnerability to look at", "{n} vulnerabilities to look at") : t("No vulnerability affects your apps."))}>
      <div className="seguridad-page" data-listo={data ? "" : undefined}>
      <p className="card muted small">
        {t("The security agent reads the vulnerability advisories (OSV) every few hours and crosses them with what each app runs: its lockfiles, its base image and its runtime. Fixing goes first in the queue; deploying is a person's.")}
      </p>
      <ErrorBox error={error} />
      {abiertos.map((a) => <Aviso key={a.id} a={a} onChange={reload} />)}
      {todos ? otros.map((a) => <Aviso key={a.id} a={a} onChange={reload} />) : (
        <button type="button" className="link small" onClick={() => setTodos(true)}>{t("Show the last 30 days'")}</button>
      )}
      </div>
    </Plaza24>
  );
}
