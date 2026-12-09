// Retenciones (encargo 143, Renovate 4): the dependency updates an app holds back, on its Caminos tab. Each says what
// is held, which versions Renovate may still propose, why, its evidence, who decided and when it is looked at again;
// its rule lives in renovate.json, on a branch the person merges. «Lift» takes it out the same way. A person who may
// merge holds an update back from here too, instead of reverting it or pinning it on the default branch.
import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { api, timeAgo, type App, type Retencion, type RetencionHecha, type RetenerIn } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { mayActOnCopies } from "./copias";
import { newPullURL } from "../forja";

const decisionText: Record<Retencion["decision"], string> = { esperar: "Wait", no_tomar: "Not taken" };

/** When a retention is looked at again, in words. */
function revisarText(r: Retencion): string {
  switch (r.revisar) {
    case "fecha": return t("Looked at again on {date}", { date: r.revisarFecha ? new Date(r.revisarFecha).toLocaleDateString(undefined, { timeZone: "UTC" }) : "—" });
    case "version": return t("Looked at again when {version} comes out", { version: r.revisarVersion ?? "—" });
    default: return t("Looked at again if a security advisory touches the version kept");
  }
}

/** The app's retentions, on its Caminos tab: nothing for one without any that the reader may not add to. */
export function Retenciones({ app }: { app: App }) {
  const { data, error, reload } = usePoll(() => api.retenciones(app.name), [app.name], 60000);
  const [hecha, setHecha] = useState<RetencionHecha>();
  if (error) return <ErrorBox error={error} />;
  if (!data) return null;
  const may = mayActOnCopies(app);
  const vivas = data.retenciones.filter((r) => !r.levantadaAt);
  const levantadas = data.retenciones.filter((r) => r.levantadaAt);
  if (data.retenciones.length === 0 && !may) return null;
  const listo = (h: RetencionHecha) => { setHecha(h); reload(); };
  return (
    <section className="retenciones" id="retenciones" aria-labelledby="retenciones-titulo">
      <h2 id="retenciones-titulo">{t("Held back")}</h2>
      <p className="small muted" style={{ margin: 0 }}>
        {t("Dependency updates this app waits for or does not take, with their reason. Each one is a Renovate rule in renovate.json, so Renovate stops proposing it.")}
      </p>
      {hecha && <Hecha h={hecha} onClose={() => setHecha(undefined)} />}
      {vivas.length > 0 && (
        <div className="retenciones-lista">
          {vivas.map((r) => <Tarjeta key={r.id} app={app} r={r} may={may} onDone={listo} />)}
        </div>
      )}
      {vivas.length === 0 && data.retenciones.length > 0 && <p className="small muted">{t("Nothing is held back now.")}</p>}
      {levantadas.length > 0 && (
        <details className="retenciones-levantadas">
          <summary className="small">{t("Lifted in the last 30 days ({n})", { n: levantadas.length })}</summary>
          <ul>
            {levantadas.map((r) => (
              <li key={r.id} className="small">
                <code>{r.dependencia}</code> · {t("lifted by {who} {when}", { who: r.levantadaPor ?? "—", when: timeAgo(r.levantadaAt!) })}
                {r.levantadaRazon && <>: {r.levantadaRazon}</>}
                {r.ramaLevantar && <> · <a href={newPullURL(app, r.ramaLevantar)} target="_blank" rel="noreferrer">{r.ramaLevantar}</a></>}
              </li>
            ))}
          </ul>
        </details>
      )}
      {may && <Retener app={app} onDone={listo} />}
    </section>
  );
}

/** What keeping or lifting one did: the branch to merge, or what to do by hand. */
function Hecha({ h, onClose }: { h: RetencionHecha; onClose: () => void }) {
  return (
    <div className={`alert ${h.enlace ? "ok" : "info"}`} role="status">
      {h.enlace ? (
        <>
          {h.levantadaAt
            ? t("Lifted. Merge branch {branch} so Renovate proposes {dep} again:", { branch: h.ramaLevantar ?? "", dep: h.dependencia })
            : t("Held back. Merge branch {branch} so Renovate stops proposing it:", { branch: h.rama ?? "" })}{" "}
          <a href={h.enlace} target="_blank" rel="noreferrer">{t("open its pull request")}</a>
        </>
      ) : (
        <>{h.levantadaAt ? t("Lifted.") : t("Held back.")} {h.nota}</>
      )}{" "}
      <button type="button" className="link" onClick={onClose}>{t("Close")}</button>
    </div>
  );
}

function Tarjeta({ app, r, may, onDone }: { app: App; r: Retencion; may: boolean; onDone: (h: RetencionHecha) => void }) {
  const conexion = useConexion();
  const [levantando, setLevantando] = useState(false);
  const [razon, setRazon] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const levantar = async () => {
    setBusy(true);
    setError(undefined);
    try {
      onDone(await api.levantarRetencion(app.name, r.id, razon.trim()));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <article className={`retencion decision-${r.decision}`} aria-labelledby={`retencion-${r.id}`}>
      <header className="retencion-cabeza">
        <h3 id={`retencion-${r.id}`}><code>{r.dependencia}</code></h3>
        <span className={`badge ${r.decision === "esperar" ? "warn" : "bad"}`}>{t(decisionText[r.decision])}</span>
        <span className="small muted">
          {t("Renovate proposes only {versions}", { versions: r.permitidas })}
          {r.retenida && <> · {t("held: {version}", { version: r.retenida })}</>}
        </span>
      </header>
      <p className="retencion-razon">{r.razon}</p>
      {r.evidencia && <pre className="retencion-evidencia">{r.evidencia}</pre>}
      <p className="small muted" style={{ margin: 0 }}>
        {revisarText(r)} · {t("decided by {who} {when}", { who: r.quien, when: timeAgo(r.createdAt) })}
        {r.runId && <> · <Link to={`/apps/${app.name}/runs/${r.runId}`}>{t("run {n}", { n: r.runId })}</Link></>}
        {r.rama && <> · {t("Renovate rule:")} <a href={newPullURL(app, r.rama)} target="_blank" rel="noreferrer">{r.rama}</a></>}
      </p>
      {may && !levantando && (
        <div>
          <button type="button" {...apagado(conexion)} onClick={() => setLevantando(true)}>{t("Lift")}</button>
        </div>
      )}
      {may && levantando && (
        <div className="retencion-levantar">
          <label className="small">
            {t("Why it is lifted (what changed)")}
            <input value={razon} maxLength={2000} onChange={(e) => setRazon(e.target.value)} autoFocus />
          </label>
          <button type="button" className="primary" {...apagado(conexion, busy || razon.trim() === "")} onClick={levantar}>{busy ? t("Lifting…") : t("Lift it")}</button>
          <button type="button" onClick={() => setLevantando(false)}>{t("Cancel")}</button>
        </div>
      )}
      {error !== undefined && <ErrorBox error={error} />}
    </article>
  );
}

const vacio: RetenerIn = { dependencia: "", permitidas: "", retenida: "", decision: "esperar", razon: "", evidencia: "", revisar: "aviso", revisarFecha: "", revisarVersion: "" };

/** The form that holds an update back. */
function Retener({ app, onDone }: { app: App; onDone: (h: RetencionHecha) => void }) {
  const conexion = useConexion();
  const [f, setF] = useState<RetenerIn>(vacio);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const set = <K extends keyof RetenerIn>(k: K, v: RetenerIn[K]) => setF((x) => ({ ...x, [k]: v }));
  const listo = f.dependencia.trim() !== "" && f.permitidas.trim() !== "" && f.razon.trim() !== "" &&
    (f.revisar !== "fecha" || !!f.revisarFecha) && (f.revisar !== "version" || !!f.revisarVersion?.trim());
  const enviar = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      onDone(await api.retener(app.name, f));
      setF(vacio);
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <details className="retener">
      <summary>{t("Hold back a dependency update")}</summary>
      <form className="retener-form" onSubmit={enviar}>
        <label>
          {t("Dependency, as Renovate names it")}
          <input value={f.dependencia} placeholder="pandas" maxLength={200} onChange={(e) => set("dependencia", e.target.value)} required />
        </label>
        <label>
          {t("Versions Renovate may still propose")}
          <input value={f.permitidas} placeholder="<3" maxLength={100} onChange={(e) => set("permitidas", e.target.value)} required />
        </label>
        <label>
          {t("Version held back (optional)")}
          <input value={f.retenida} placeholder="3.0.0" maxLength={100} onChange={(e) => set("retenida", e.target.value)} />
        </label>
        <label>
          {t("Decision")}
          <select value={f.decision} onChange={(e) => set("decision", e.target.value as RetenerIn["decision"])}>
            <option value="esperar">{t("Wait: take it later")}</option>
            <option value="no_tomar">{t("Not taken")}</option>
          </select>
        </label>
        <label className="ancho">
          {t("Why: what it breaks or what it would cost")}
          <textarea value={f.razon} rows={2} maxLength={2000} onChange={(e) => set("razon", e.target.value)} required />
        </label>
        <label className="ancho">
          {t("Evidence (optional): the log line, the run, the advisory")}
          <textarea value={f.evidencia} rows={2} maxLength={4000} onChange={(e) => set("evidencia", e.target.value)} />
        </label>
        <label>
          {t("Look at it again")}
          <select value={f.revisar} onChange={(e) => set("revisar", e.target.value as RetenerIn["revisar"])}>
            <option value="aviso">{t("If a security advisory touches the version kept")}</option>
            <option value="fecha">{t("On a date")}</option>
            <option value="version">{t("When a version says it fixes it")}</option>
          </select>
        </label>
        {f.revisar === "fecha" && (
          <label>
            {t("Date")}
            <input type="date" value={f.revisarFecha} onChange={(e) => set("revisarFecha", e.target.value)} required />
          </label>
        )}
        {f.revisar === "version" && (
          <label>
            {t("Version")}
            <input value={f.revisarVersion} placeholder="3.1.0" maxLength={100} onChange={(e) => set("revisarVersion", e.target.value)} required />
          </label>
        )}
        <div className="ancho">
          <button type="submit" className="primary" {...apagado(conexion, busy || !listo)}>{busy ? t("Holding back…") : t("Hold it back")}</button>
        </div>
        {error !== undefined && <div className="ancho"><ErrorBox error={error} /></div>}
      </form>
    </details>
  );
}
