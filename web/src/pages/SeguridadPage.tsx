// The security agent's page (encargo 170, Seguridad 5): each vulnerability it saw in the OSV advisories (or an agent
// suggested), crossed with what every app runs, with the apps it affects and the total cost of fixing them all. One
// button sends an agent to each app, each on its own branch and ahead of the queue; each app shows where its fix stands
// (fixing, ready, deployed, failed → with another agent); and «Deploy to all now», a person's only, integrates and deploys
// every app whose branch passed. A retention never hides a vulnerability: an app that holds the package back is shown
// as affected, with its retention named.
import { useEffect, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import { api, session, timeAgo, type AvisoSeguridad, type DesplegadaSeg, type EstadoSegApp, type Gravedad, type SegApp } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { Plaza24 } from "../cotija/Plaza24";
import { useConexion } from "../conexion";
import { apagado } from "../components/conexion-aviso";
import { textoMandar } from "../components/seguridad-agente";
import { FiltroGravedad, Gravedad1, gravedadTexto, gravedadTono } from "../components/filtro-gravedad";
import { agruparAvisos, type GrupoAvisos } from "../components/seguridad-grupos";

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

/** The states an app of the group is in, each once, the ones that wait for a person first. */
const orden: EstadoSegApp[] = ["fallo", "lista", "afectada", "con_otro", "arreglando", "integrando", "desplegada"];

/**
 * A package with its open advisories: one line, and inside, the update that fixes them all with its button, and each
 * advisory. Arriving at #aviso-N (the bell, Today) opens the package that has it.
 */
function Paquete({ g, onChange }: { g: GrupoAvisos; onChange: () => void }) {
  const loc = useLocation();
  const conexion = useConexion();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const destino = g.lista.find((a) => loc.hash === `#aviso-${a.id}`)?.id;
  useEffect(() => { if (destino) setOpen(true); }, [destino]);
  useEffect(() => { if (destino && open) document.getElementById(`aviso-${destino}`)?.scrollIntoView({ block: "start" }); }, [destino, open]);
  const estados = orden.filter((e) => g.lista.some((a) => (a.apps ?? []).some((x) => x.estado === e)));
  const c = g.cubre;
  // With one advisory, or an agent on it already, the advisory's own buttons are enough.
  const mandable = g.lista.length > 1 && c?.puede && g.lista.every((a) => (a.apps ?? []).every((x) => x.estado === "afectada"));
  const mandar = () => {
    setBusy(true);
    setError(undefined);
    api.mandarSeguridad(c!.id).then(onChange, setError).finally(() => setBusy(false));
  };
  return (
    <li>
      <details className="seg-grupo" open={open} onToggle={(e) => { if (e.target === e.currentTarget) setOpen(e.currentTarget.open); }}>
        <summary>
          <Gravedad1 g={g.gravedad} />
          <span className="seg-que">
            <strong>{g.paquete}</strong>
            <span className="small">{c ? (g.lista.length > 1 ? t("Update to {v}: it fixes the {n}", { v: c.arreglo!, n: g.lista.length }) : t("Update to {v}", { v: c.arreglo! })) : t("Open it to see what to do")}</span>
            <span className="small muted">{g.apps.length ? g.apps.join(", ") : t("No app runs an affected version.")}</span>
          </span>
          <span className="seg-estados">{estados.map((e) => <span key={e} className={`badge ${estadoTono[e]}`}>{t(estadoTexto[e])}</span>)}</span>
          {g.lista.length > 1 && <span className="seg-cuantos" title={tn(g.lista.length, "{n} advisory", "{n} advisories")}>{g.lista.length}</span>}
        </summary>
        {open && (
          <div className="seg-dentro">
            {mandable && (
              <div className="seg-todos">
                <p className="small">{t("The {n} advisories are fixed by one update, to {v}: a single agent does it, on a branch, and you merge it.", { n: g.lista.length, v: c!.arreglo! })}</p>
                <button type="button" className="et-boton principal" {...apagado(conexion, busy)} onClick={mandar}>{busy ? t("Sending…") : textoMandar(c!)}</button>
              </div>
            )}
            {error !== undefined && <ErrorBox error={error} />}
            {g.lista.map((a) => <Aviso key={a.id} a={a} onChange={onChange} />)}
          </div>
        )}
      </details>
    </li>
  );
}

/** /seguridad: the open advisories by package first, then (asked for) the last 30 days'. */
export function SeguridadPage() {
  const [todos, setTodos] = useState(false);
  const [solo, setSolo] = useState<Gravedad | "">("");
  const [app, setApp] = useState("");
  const { data, error, reload } = usePoll(() => api.avisosSeguridad(todos), [todos], 30000);
  const abiertos = (data ?? []).filter((a) => a.estado === "abierto" || a.estado === "mandado");
  const apps = [...new Set(abiertos.flatMap((a) => (a.apps ?? []).map((x) => x.app)))].sort();
  const deApp = abiertos.filter((a) => !app || (a.apps ?? []).some((x) => x.app === app));
  const elegida = deApp.some((a) => a.gravedad === solo) ? solo : "";
  const grupos = agruparAvisos(deApp.filter((a) => !elegida || a.gravedad === elegida));
  const paquetes = agruparAvisos(abiertos).length;
  const otros = (data ?? []).filter((a) => a.estado !== "abierto" && a.estado !== "mandado");
  return (
    // Both shields up only once it is known that nothing is open.
    <Plaza24 lugar="seguridad" flags={data && abiertos.length === 0 ? 2 : 1}
      linea={data && (abiertos.length ? tn(paquetes, "{n} package to update", "{n} packages to update") : t("No vulnerability affects your apps."))}>
      <div className="seguridad-page" data-listo={data ? "" : undefined}>
      <p className="card muted small">
        {t("The security agent reads the vulnerability advisories (OSV) every few hours and crosses them with what each app runs: its lockfiles, its base image and its runtime. Fixing goes first in the queue; deploying is a person's.")}
      </p>
      <ErrorBox error={error} />
      {abiertos.length > 0 && (
        <section className="card seg-lista" aria-labelledby="seg-titulo">
          <h2 id="seg-titulo">{t("What to update, the worst first")}</h2>
          <p className="seg-resumen">{paquetes < abiertos.length ? t("{n} advisories, in {m} packages.", { n: abiertos.length, m: paquetes }) : tn(abiertos.length, "{n} advisory", "{n} advisories")}{" "}<span className="muted">{t("Open one to see its detail and send an agent.")}</span></p>
          <div className="seg-filtros">
            <FiltroGravedad lista={deApp} value={elegida} onChange={setSolo} />
            {apps.length > 1 && (
              <label className="small">{t("App")}{" "}
                <select value={app} onChange={(e) => setApp(e.target.value)}>
                  <option value="">{t("All of them")}</option>
                  {apps.map((a) => <option key={a} value={a}>{a}</option>)}
                </select>
              </label>
            )}
          </div>
          <ul className="seg-grupos">{grupos.map((g) => <Paquete key={g.clave} g={g} onChange={reload} />)}</ul>
        </section>
      )}
      {todos ? otros.map((a) => <Aviso key={a.id} a={a} onChange={reload} />) : (
        <button type="button" className="link small" onClick={() => setTodos(true)}>{t("Show the last 30 days'")}</button>
      )}
      </div>
    </Plaza24>
  );
}
