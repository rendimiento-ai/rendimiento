// The Open branches section of an app (Deliveries): every branch not yet in
// the default branch and every open pull request, however old (Ruta 263).
// Roads draws only two weeks, so a branch that waited longer, green and
// ready, showed nowhere.
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, timeAgo, type Abierta, type App, type IntegrationTurn } from "../api";
import { branchURL, forjaOf, newPullURL, pullLabel, pullURL } from "../forja";
import { locale, t, tn } from "../i18n";
import { ErrorBox, usePoll } from "./ui";
import { EsqTabla } from "./esqueleto";
import { TablaChoques } from "./choques";
import { ColaLinea, colaDe } from "./cola-integra";

type Filtro = "todas" | "listas" | "conpr" | "dormidas";
type Orden = "viejas" | "recientes";

const FILTROS: { id: Filtro; label: string }[] = [
  { id: "todas", label: "All open" },
  { id: "listas", label: "Ready to merge now" },
  { id: "conpr", label: "With a pull request" },
  { id: "dormidas", label: "Dormant" },
];

/** Ready: its last run passed, it does not conflict, and it is not dormant. */
export const lista = (r: Abierta) => r.run?.status === "succeeded" && r.conflicts !== true && !r.dormant;

const cumple = (f: Filtro) => (r: Abierta) =>
  f === "listas" ? lista(r) : f === "conpr" ? !!r.pr : f === "dormidas" ? !!r.dormant : true;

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
  const { data, error } = usePoll(() => api.abiertas(app.name), [app.name], 60000);
  const [filtro, setFiltro] = useState<Filtro>(() => leer("filtro", "todas", ["todas", "listas", "conpr", "dormidas"] as const));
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
          <div className="rel-filters" role="group" aria-label={t("Which open branches to show")}>
            {FILTROS.map((f) => (
              <button key={f.id} type="button" aria-pressed={filtro === f.id} onClick={() => elegir(f.id)}>
                {t(f.label)} <span className="muted">{cuantas(f.id)}</span>
              </button>
            ))}
            {nRenovate > 0 && (
              <label>
                <input type="checkbox" checked={renovate} onChange={(e) => { setRenovate(e.target.checked); guardar("renovate", e.target.checked ? "si" : "no"); }} />
                {t("Show Renovate ({n})", { n: nRenovate })}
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
              <table className="abiertas-tabla">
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
                    cola={r.fork ? undefined : colaDe(data.cola, r.pr, r.sha)} defaultBranch={data.defaultBranch} />)}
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

function Fila({ app, r, gitlab, cola, defaultBranch }: { app: App; r: Abierta; gitlab: boolean; cola?: IntegrationTurn; defaultBranch: string }) {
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
          {r.renovate && <> · Renovate</>}
        </div>
      </td>
      <td>
        {r.run && run ? (
          <>
            <Link className={`badge ${run.cls}`} to={`/apps/${app.name}/runs/${r.run.id}`}>{t(run.label)} · {t("run #{id}", { id: r.run.id })}</Link>
            {r.run.failed && r.run.failed.length > 0 && <div className="small muted">{r.run.failed.join(", ")}</div>}
          </>
        ) : <span className="muted">{t("No runs yet")}</span>}
        {cola && <ColaLinea app={app.name} branch={defaultBranch} c={cola} />}
      </td>
      <td>
        {!r.base ? <span className="muted">—</span> : r.behind ? t("Behind since {date}", { date: fmtDay.format(new Date(r.base.at)) }) : t("Up to date")}
        {r.conflicts === true && <div><span className="badge bad">{t("Conflicts")}</span></div>}
        {r.conflicts === false && <div className="small muted">{t("No conflicts")}</div>}
      </td>
      <td>{r.encargo ? t("Encargo {n}", { n: r.encargo }) : <span className="muted">—</span>}</td>
      <td>
        <time dateTime={r.moved} title={new Date(r.moved).toLocaleString(locale)}>{timeAgo(r.moved)}</time>
        {r.dormant && <div><span className="badge warn">{t("dormant")}</span></div>}
      </td>
    </tr>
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
