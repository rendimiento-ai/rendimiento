// The Open branches section of an app (Deliveries): every branch not yet in
// the default branch and every open pull request, however old (Ruta 263).
// Roads draws only two weeks, so a branch that waited longer, green and
// ready, showed nowhere.
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, timeAgo, type Abierta, type App, type IntegrationTurn, type Traido } from "../api";
import { branchURL, forjaOf, newPullURL, pullLabel, pullURL } from "../forja";
import { locale, t, tn } from "../i18n";
import { ErrorBox, usePoll } from "./ui";
import { EsqTabla } from "./esqueleto";
import { archivos, TablaChoques } from "./choques";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { ColaLinea, colaDe } from "./cola-integra";

type Filtro = "todas" | "mover" | "listas" | "conpr" | "dormidas";
type Orden = "viejas" | "recientes";

const FILTROS: { id: Filtro; label: string }[] = [
  { id: "todas", label: "All open" },
  { id: "mover", label: "To move" },
  { id: "listas", label: "Ready to merge now" },
  { id: "conpr", label: "With a pull request" },
  { id: "dormidas", label: "Dormant" },
];

/** Ready: its last run passed, it does not conflict, and it is not dormant. */
export const lista = (r: Abierta) => r.run?.status === "succeeded" && r.conflicts !== true && !r.dormant;

/** It waited too long: days open while the default branch moved on, or a week. */
export const porMover = (r: Abierta) => r.state === "quedando" || r.state === "vieja";

const cumple = (f: Filtro) => (r: Abierta) =>
  f === "mover" ? porMover(r) :   f === "listas" ? lista(r) : f === "conpr" ? !!r.pr : f === "dormidas" ? !!r.dormant : true;

const RUN: Record<string, { cls: string; label: string }> = {
  succeeded: { cls: "ok", label: "Passed" },
  failed: { cls: "bad", label: "Failed" },
  running: { cls: "warn live", label: "Running" },
  queued: { cls: "", label: "Waiting its turn" },
  cancelled: { cls: "", label: "Cancelled" },
};

const fmtDay = new Intl.DateTimeFormat(locale, { day: "numeric", month: "short" });

/** How the Open branches section remembers its choices on this device. */
const GUARDA = "rendimiento.abiertas.";
function leer<T extends string>(k: string, def: T, ok: readonly T[]): T {
  try {
    const v = localStorage.getItem(GUARDA + k) as T | null;
    return v && ok.includes(v) ? v : def;
  } catch { return def; }
}
function guardar(k: string, v: string) {
  try { localStorage.setItem(GUARDA + k, v); } catch { /* this visit only */ }
}

export function AbiertasTab({ app }: { app: App }) {
  const { data, error, reload } = usePoll(() => api.abiertas(app.name), [app.name], 60000);
  const [filtro, setFiltro] = useState<Filtro>(() => leer("filtro", "todas", ["todas", "mover", "listas", "conpr", "dormidas"] as const));
  const [orden, setOrden] = useState<Orden>(() => leer("orden", "viejas", ["viejas", "recientes"] as const));
  const [renovate, setRenovate] = useState(() => leer("renovate", "no", ["si", "no"] as const) === "si");
  const elegir = (f: Filtro) => { setFiltro(f); guardar("filtro", f); };

  const ramas = data?.ramas ?? [];
  const visibles = useMemo(() => ramas.filter((r) => renovate || !r.renovate), [ramas, renovate]);
  const cuantas = (f: Filtro) => visibles.filter(cumple(f)).length;
  const shown = useMemo(() => {
    const l = visibles.filter(cumple(filtro));
    return orden === "viejas" ? l : [...l].reverse();
  }, [visibles, filtro, orden]);
  const nRenovate = ramas.filter((r) => r.renovate).length;
  const gitlab = forjaOf(app) === "gitlab";
  const viejas = visibles.filter((r) => r.state === "vieja").length, quedando = visibles.filter((r) => r.state === "quedando").length;

  if (error) return <ErrorBox error={error} />;
  if (!data) return <EsqTabla filas={5} columnas={5} />;
  return (
    <section className="abiertas" aria-labelledby="abiertas-titulo">
      <h2 id="abiertas-titulo" className="sr-only">{t("Open branches")}</h2>
      <p className="muted">{t("Everything still open in the repository, however long ago it last moved. A branch leaves this list when it is merged or deleted.")}</p>
      {data.partial && <p className="small muted">{t("The forja did not answer everything: some branches may lack their pull request, their starting point or whether they conflict.")}</p>}
      {ramas.length === 0 ? (
        <div className="empty">{t("Nothing is open: every branch is in {branch}.", { branch: data.defaultBranch })}</div>
      ) : (
        <>
          {viejas + quedando > 0 && (
            <p className="aviso-abiertas" role="status">
              <strong>{tn(viejas + quedando, "1 branch needs to move", "{n} branches need to move")}: {[
                viejas > 0 && tn(viejas, "1 is old already", "{n} are old already"),
                quedando > 0 && tn(quedando, "1 is falling behind", "{n} are falling behind"),
              ].filter(Boolean).join(t(" and "))}.</strong>{" "}
              {t("The longer a branch waits, the harder it is to get it into {branch}.", { branch: data.defaultBranch })}
            </p>
          )}
          <div className="rel-filters" role="group" aria-label={t("Which open branches to show")}>
            {FILTROS.map((f) => (
              <button key={f.id} type="button" aria-pressed={filtro === f.id} onClick={() => elegir(f.id)}>
                {t(f.label)} <span className="muted">{cuantas(f.id)}</span>
              </button>
            ))}
            {nRenovate > 0 && (
              <label>
                <input type="checkbox" checked={renovate} onChange={(e) => { setRenovate(e.target.checked); guardar("renovate", e.target.checked ? "si" : "no"); }} />
                {t("Show dependency updates ({n})", { n: nRenovate })}
              </label>
            )}
            <label>
              {t("Order")}
              <select value={orden} onChange={(e) => { const o = e.target.value as Orden; setOrden(o); guardar("orden", o); }}>
                <option value="viejas">{t("Longest still first")}</option>
                <option value="recientes">{t("Most recent first")}</option>
              </select>
            </label>
          </div>
          {shown.length === 0 ? (
            <div className="empty">{t("No open branch matches these filters.")}</div>
          ) : (
            <div className="table-wrap">
              <table className="abiertas-tabla abiertas-ramas">
                <thead>
                  <tr>
                    <th scope="col">{t("Branch")}</th>
                    <th scope="col">{t("Last run")}</th>
                    <th scope="col">{t("Against {branch}", { branch: data.defaultBranch })}</th>
                    <th scope="col">{t("Encargo")}</th>
                    <th scope="col">{t("Moved")}</th>
                  </tr>
                </thead>
                <tbody>
                  {shown.map((r) => <Fila key={`${r.fork ? "fork:" : ""}${r.name}#${r.pr ?? ""}`} app={app} r={r} gitlab={gitlab}
                    cola={r.fork ? undefined : colaDe(data.cola, r.pr, r.sha)} defaultBranch={data.defaultBranch} onTraido={reload} />)}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
      <TablaChoques app={app.name} />
    </section>
  );
}

function Fila({ app, r, gitlab, cola, defaultBranch, onTraido }: { app: App; r: Abierta; gitlab: boolean; cola?: IntegrationTurn; defaultBranch: string; onTraido: () => void }) {
  const run = r.run ? RUN[r.run.status] ?? { cls: "", label: r.run.status } : null;
  return (
    <tr className={r.dormant ? "abierta-dormida" : undefined}>
      <td className="abierta-rama">
        {r.fork ? <code>{r.name}</code> : <a href={branchURL(app, r.name)} target="_blank" rel="noreferrer"><code>{r.name}</code></a>}
        <div className="small muted">
          {r.pr ? <a href={pullURL(app, r.pr)} target="_blank" rel="noreferrer">{pullLabel(app, r.pr)}</a>
            : <a href={newPullURL(app, r.name)} target="_blank" rel="noreferrer">{gitlab ? t("Open the merge request") : t("Open the pull request")}</a>}
          {r.title && <> · {r.title}</>}
          {r.draft && <> · {t("draft")}</>}
          {r.fork && <> · {t("from a fork")}</>}
          {r.renovate && <> · {r.name.startsWith("renovate/") ? "Renovate" : t("dependencies")}</>}
        </div>
      </td>
      <td data-de={t("Last run")}>
        {r.run && run ? (
          <>
            <Link className={`badge ${run.cls}`} to={`/apps/${app.name}/runs/${r.run.id}`}>{t(run.label)} · {t("run #{id}", { id: r.run.id })}</Link>
            {r.run.failed && r.run.failed.length > 0 && <div className="small muted">{r.run.failed.join(", ")}</div>}
          </>
        ) : <span className="muted">{t("No runs yet")}</span>}
        {cola && <ColaLinea app={app.name} branch={defaultBranch} c={cola} />}
      </td>
      <td className="abierta-contra" data-de={t("Against {branch}", { branch: defaultBranch })}>
        <div className="abierta-sellos">
          {r.state === "vieja" ? <span className="badge warn">{t("Old")}</span> : r.state === "quedando" ? <span className="badge warn">{t("Falling behind")}</span>
            : r.base && !r.behind ? <span className="badge ok">{t("Up to date")}</span> : null}
          {r.conflicts === true && <span className="badge bad">{t("Conflicts")}</span>}
          {r.conflicts === false && <span className="small muted">{t("No conflicts")}</span>}
        </div>
        <div>{edad(r, defaultBranch)}</div>
        {r.agent && r.behind && <div className="small muted">{t("An agent has it: bringing {branch} in is its job.", { branch: defaultBranch })}</div>}
        <TraerMain app={app} r={r} main={defaultBranch} enCola={!!cola && cola.state !== "failed"} onTraido={onTraido} />
      </td>
      <td data-de={t("Encargo")} className={r.encargo ? undefined : "abierta-nada"}>{r.encargo ? t("Encargo {n}", { n: r.encargo }) : <span className="muted">—</span>}</td>
      <td data-de={t("Moved")}>
        <time dateTime={r.moved} title={new Date(r.moved).toLocaleString(locale)}>{timeAgo(r.moved)}</time>
        {r.dormant && <div><span className="badge warn">{t("dormant")}</span></div>}
      </td>
    </tr>
  );
}

/** How long the branch has been open, how far the default one moved on, and what to do about it. */
function edad(r: Abierta, main: string): string {
  const n = r.days ?? 0;
  if (!r.since) return !r.base ? "—" : r.behind ? t("Behind since {date}", { date: fmtDay.format(new Date(r.base.at)) }) : "";
  const v = { n, branch: main, m: r.base?.behind ?? 0 };
  if (!porMover(r)) {
    if (n === 0) return t("It began today.");
    return tn(n, "It has been open for 1 day.", "It has been open for {n} days.");
  }
  if (!r.behind) return r.base ? t("This branch has been open for {n} days and has the latest of {branch}: merge it.", v) : t("This branch has been open for {n} days: merge it, or close it if it is not needed any more.", v);
  const dice = r.base?.behind === undefined ? t("This branch has been open for {n} days and {branch} has moved on", v)
    : tn(r.base.behind, "This branch has been open for {n} days and {branch} moved on by 1 commit", "This branch has been open for {n} days and {branch} moved on by {m} commits", v);
  const que = r.conflicts === true ? t("bring {branch} in and resolve the conflict.", v) : t("merge it, or bring {branch} in.", v);
  return `${dice}: ${que}${r.state === "vieja" ? " " + t("If it is not needed any more, close it.") : ""}`;
}

/**
 * «Bring main in and test»: it asks first, because it writes a merge commit on a branch that may be someone else's. A
 * conflict leaves the branch as it was and says in which files, with the commands to resolve it.
 */
function TraerMain({ app, r, main, enCola, onTraido }: { app: App; r: Abierta; main: string; enCola: boolean; onTraido: () => void }) {
  const conexion = useConexion();
  const [paso, setPaso] = useState<"" | "pregunta" | "va">("");
  const [err, setErr] = useState<unknown>();
  const [fue, setFue] = useState<Traido>();
  const puede = !!r.bring && !enCola && (porMover(r) || r.conflicts === true) && (app.role === "collaborator" || app.role === "admin");
  const traer = () => {
    setPaso("va");
    setErr(undefined);
    api.traerMain(app.name, r.name, r.sha).then((x) => { setFue(x); setPaso(""); if (!x.conflicts) onTraido(); }, (e) => { setErr(e); setPaso(""); });
  };
  if (fue?.conflicts) {
    return (
      <div className="abierta-traer" role="status">
        <p>{t("{main} could not be brought into {branch}: both sides changed {files}. The branch is as it was.", { main, branch: r.name, files: archivos(fue.conflicts) })}</p>
        <p className="small muted">{t("Resolve it on your computer:")}</p>
        <pre className="small">{`git switch ${r.name}\ngit pull\ngit fetch origin\ngit merge origin/${main}`}</pre>
      </div>
    );
  }
  if (fue?.sha) {
    return (
      <p className="abierta-traer" role="status">
        {t("The branch has the latest of {main} now, in commit {sha}.", { main, sha: fue.sha.slice(0, 7) })}{" "}
        {fue.run ? <Link to={`/apps/${app.name}/runs/${fue.run}`}>{t("Run #{n} is testing it", { n: fue.run })}</Link> : t("No run started for it: start one from Runs.")}
      </p>
    );
  }
  if (!puede) return <ErrorBox error={err} />;
  if (!paso) {
    return (
      <>
        <button type="button" className="small" {...apagado(conexion, false)} onClick={() => setPaso("pregunta")}>{t("Bring {main} in and test", { main })}</button>
        <ErrorBox error={err} />
      </>
    );
  }
  return (
    <div className="abierta-traer" role="group" aria-label={t("Bring {main} into {branch}?", { main, branch: r.name })}>
      <p><strong>{t("Bring {main} into {branch}?", { main, branch: r.name })}</strong></p>
      <p className="small">{t("rendimiento adds a commit to the branch with what is new in {main} and tests it. It does not merge the branch or delete anything. Whoever works on it has to run git pull before going on.", { main })}
        {app.autoMerge && !!r.pr && <> {t("If it passes, this app may merge it by itself.")}</>}</p>
      <div className="row" style={{ gap: 8 }}>
        <button type="button" className="small primary" autoFocus {...apagado(conexion, paso === "va")} onClick={traer}>{paso === "va" ? t("Bringing it…") : t("Bring it and test")}</button>
        <button type="button" className="small" disabled={paso === "va"} onClick={() => setPaso("")}>{t("Cancel")}</button>
      </div>
    </div>
  );
}

/** On an encargo's row: its branch waited days while main moved on. */
export function AtrasoLinea({ a }: { a: { dias: number; behind?: number } }) {
  return (
    <p className="atraso-encargo small">
      {a.behind === undefined ? t("Its branch has been open for {n} days and main has moved on: main has to be brought in.", { n: a.dias })
        : tn(a.behind, "Its branch has been open for {n} days and main moved on by 1 commit: main has to be brought in.", "Its branch has been open for {n} days and main moved on by {m} commits: main has to be brought in.", { n: a.dias, m: a.behind })}
    </p>
  );
}

/** How many open branches last moved before a time: what Roads cannot draw. */
export function masViejas(ramas: Abierta[], desde: string): number {
  const from = new Date(desde).getTime();
  return ramas.filter((r) => !r.renovate && new Date(r.moved).getTime() < from).length;
}

/** The warning on Roads: open branches older than its two weeks, with a link to them. */
export function AvisoAbiertas({ app, desde }: { app: string; desde: string }) {
  const { data } = usePoll(() => api.abiertas(app), [app], 120000);
  if (!data) return null;
  const n = masViejas(data.ramas, desde);
  if (n === 0) return null;
  return (
    <p className="aviso-abiertas" role="status">
      {tn(n, "1 open branch is older than these two weeks and is not drawn.", "{n} open branches are older than these two weeks and are not drawn.")}{" "}
      <Link to={`/apps/${app}/abiertas`}>{t("See the open branches")}</Link>
    </p>
  );
}
