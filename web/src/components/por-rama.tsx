import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, duration, session, timeAgo, type App, type BranchKind, type BranchKinds, type Mesa, type MesaLine, type Run, type Step } from "../api";
import { RunBadge, statusText, usePoll } from "./ui";
import { EsqRamas } from "./esqueleto";
import { t, tn } from "../i18n";
import { Rama } from "./lo-ultimo";
import { forjaOf, newPullURL, pullURL } from "../forja";
import { Cerrar, porque } from "./mesa";

/**
 * Where a branch goes on the Runs tab, by who has to move: the person (a delivery to review, what failed, what can be
 * merged, the dependency updates), nobody (it runs or waits its turn), or it is done (merged today; or older, closed,
 * forgotten). The work board (mesa.go) decides most of it; the runs say the rest.
 */
type Parte = "review" | "failed" | "merge" | "deps" | "working" | "today" | "other";

/** A branch with its runs (newest first, from the tab's last 50), its line on the work board and its pull request. */
interface Fila {
  branch: string;
  runs: Run[];
  line?: MesaLine;
  pull?: number;
  parte: Parte;
  at: number;
}

const secciones: { id: string; title: string; hint: string; partes: { id: Parte; label: string; folded?: boolean }[] }[] = [
  {
    id: "you", title: "Your turn", hint: "Deliveries to review, what failed and what passed. Open a branch to act.",
    partes: [{ id: "review", label: "To review" }, { id: "failed", label: "What failed" }, { id: "merge", label: "To merge" }, { id: "deps", label: "Dependencies", folded: true }],
  },
  { id: "working", title: "Running or queued", hint: "Nothing to do here: they move on their own.", partes: [{ id: "working", label: "Branches on their way" }] },
  { id: "today", title: "Branches merged today", hint: "They stay until tomorrow, so you can see which release took them.", partes: [{ id: "today", label: "Merged branches", folded: true }] },
  { id: "other", title: "Other branches", hint: "Merged before today, closed, or forgotten.", partes: [{ id: "other", label: "Earlier branches", folded: true }] },
];

/** The jumps at the top, one per part that has branches. */
const saltos: { id: Parte; label: string }[] = [
  { id: "review", label: "To review" }, { id: "failed", label: "What failed" }, { id: "merge", label: "To merge" }, { id: "deps", label: "Dependencies" },
  { id: "working", label: "Running or queued" }, { id: "today", label: "Branches merged today" }, { id: "other", label: "Other branches" },
];

/** A run's state as a color: the same tones as its badge, and its own for waiting in line. */
const tono: Record<Run["status"], string> = { succeeded: "ok", failed: "bad", cancelled: "idle", running: "warn", queued: "cola" };
const estados: Run["status"][] = ["succeeded", "failed", "running", "queued", "cancelled"];

const corre = (r?: Run) => r?.status === "queued" || r?.status === "running";
const esDeps = (branch: string, kind?: BranchKind) => kind === "deps" || /^(renovate|dependabot)\//.test(branch);
const entregado = (l?: MesaLine) => l?.encargos?.find((e) => e.status === "delivered");

/** Which part a branch goes in. */
function parteDe(app: App, branch: string, last: Run | undefined, line: MesaLine | undefined, kind?: BranchKind): Parte {
  // The default branch is not on the work board: what it needs comes from its last run.
  if (branch === app.defaultBranch) return corre(last) ? "working" : last?.status === "failed" ? "failed" : "today";
  if (!line) return corre(last) ? "working" : "other";
  if (line.group === "working") return "working";
  if (line.group === "today") return "today";
  if (line.group === "spare") return "other";
  if (esDeps(branch, kind)) return "deps";
  if (line.why === "review" || entregado(line)) return "review";
  if (line.why === "passed" || line.why === "blocked") return "merge";
  return "failed";
}

/** The branches of the last runs and of the work board, each with its part, newest activity first. */
export function filasPorRama(app: App, runs: Run[], mesa?: Mesa, kinds?: BranchKinds): Fila[] {
  const porRama = new Map<string, Run[]>();
  for (const r of runs) {
    if (!r.branch) continue;
    const rs = porRama.get(r.branch) ?? [];
    rs.push(r);
    porRama.set(r.branch, rs);
  }
  const lines = new Map<string, MesaLine>();
  for (const l of mesa?.lines ?? []) if (l.branch) lines.set(l.branch, l);
  const out: Fila[] = [];
  for (const branch of new Set([...porRama.keys(), ...lines.keys()])) {
    const rs = (porRama.get(branch) ?? []).sort((a, b) => b.id - a.id);
    const line = lines.get(branch);
    const k = kinds?.branches[branch];
    const when = Math.max(rs[0] ? Date.parse(rs[0].createdAt) : 0, line?.at ? Date.parse(line.at) || 0 : 0);
    out.push({ branch, runs: rs, line, pull: line?.pull || k?.pull || undefined, parte: parteDe(app, branch, rs[0], line, k?.kind), at: when });
  }
  return out.sort((a, b) => b.at - a.at || a.branch.localeCompare(b.branch));
}

/** What a branch is called: its pull request's title, else its encargo's, else its name. */
const tituloDe = (f: Fila) => f.line?.pullTitle || f.line?.encargos?.[0]?.title || f.branch;

/** In either view a run number is exact, and a commit can be abbreviated. */
export function matchesRun(r: Run, q: string): boolean {
  return q === String(r.id) || q === "#" + r.id || (!!q && r.sha.toLowerCase().startsWith(q));
}

/** Whether a branch matches the search: its name, title, encargos, pull request or one of its runs. */
function casa(f: Fila, q: string): boolean {
  if (!q) return true;
  const enc = (f.line?.encargos ?? []).map((e) => `${t("encargo {n}", { n: e.id })} encargo ${e.id} ${e.title}`).join(" ");
  return f.runs.some(r => matchesRun(r, q)) || [f.branch, tituloDe(f), enc, f.pull ? `#${f.pull} !${f.pull}` : ""].join(" ").toLowerCase().includes(q);
}

const ABIERTAS = "rendimiento.ramas-abiertas.";

/**
 * The Runs tab by branch (the default view): one row per branch with the state of its last run and its history as a
 * string of dots, grouped by who has to move. A row opens to the last run's steps, its runs, and the one thing to do.
 */
export function PorRama({ app, runs, kinds, mesa, mesaError, q, abrir, onRan }: {
  app: App; runs: Run[]; kinds?: BranchKinds; mesa?: Mesa; mesaError?: unknown; q: string;
  abrir: (id: number) => void; onRan: () => void;
}) {
  const [cerradas, setCerradas] = useState<Set<Parte>>(() => new Set(secciones.flatMap((s) => s.partes.filter((p) => p.folded).map((p) => p.id))));
  const [abiertas, setAbiertas] = useState<Set<string>>(() => {
    try { return new Set(JSON.parse(sessionStorage.getItem(ABIERTAS + app.name) ?? "[]") as string[]); } catch { return new Set(); }
  });
  useEffect(() => {
    try { sessionStorage.setItem(ABIERTAS + app.name, JSON.stringify([...abiertas])); } catch { /* this visit only */ }
  }, [abiertas, app.name]);

  if (!mesa && !mesaError) return <EsqRamas />;
  const todas = filasPorRama(app, runs, mesa, kinds);
  const filas = todas.filter((f) => casa(f, q));
  const alternar = (branch: string) => setAbiertas((s) => {
    const n = new Set(s);
    if (n.has(branch)) n.delete(branch); else n.add(branch);
    return n;
  });
  const saltar = (id: Parte) => {
    setCerradas((s) => { const n = new Set(s); n.delete(id); return n; });
    requestAnimationFrame(() => document.getElementById(`ramas-${id}`)?.scrollIntoView({ block: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
  };
  return (
    <div className="ramas">
      {mesa && !mesa.github && <p className="small muted">{t("GitHub did not answer: the pull requests are missing, the runs and encargos are here.")}</p>}
      <nav className="ramas-saltos" aria-label={t("Go to a group")}>
        {saltos.map((s) => {
          const n = filas.filter((f) => f.parte === s.id).length;
          return n ? <button key={s.id} type="button" onClick={() => saltar(s.id)}><i className={`ramas-punto ${s.id}`} aria-hidden="true" />{t(s.label)} <b>{n}</b></button> : null;
        })}
      </nav>
      <p className="ramas-leyenda small muted">
        {estados.map((s) => <span key={s}><i className={`ramas-cuenta ${tono[s]}`} aria-hidden="true" />{statusText(s)}</span>)}
        <span>{t("Each dot is a run of the branch, from the oldest to the last.")}</span>
      </p>
      {q && filas.length === 0 && <div className="empty">{t("No branch matches “{q}”.", { q })}</div>}
      {secciones.map((sec) => {
        const enSeccion = filas.filter((f) => sec.partes.some((p) => p.id === f.parte));
        if (enSeccion.length === 0) return null;
        return (
          <section key={sec.id} className={`ramas-seccion ramas-${sec.id}`} aria-label={t(sec.title)}>
            <div className="ramas-seccion-cabeza">
              <h2>{t(sec.title)} <span className="ramas-n">{enSeccion.length}</span></h2>
              <p className="small muted">{t(sec.hint)}</p>
            </div>
            {sec.partes.map((p) => {
              const fs = enSeccion.filter((f) => f.parte === p.id);
              if (fs.length === 0) return null;
              return (
                <details key={p.id} id={`ramas-${p.id}`} className="ramas-parte" open={!!q || !cerradas.has(p.id)}
                  onToggle={(e) => {
                    if (q) return;
                    const open = e.currentTarget.open;
                    setCerradas((s) => {
                      if (open !== s.has(p.id)) return s;
                      const n = new Set(s);
                      if (open) n.delete(p.id); else n.add(p.id);
                      return n;
                    });
                  }}>
                  <summary>
                    <i className={`ramas-punto ${p.id}`} aria-hidden="true" />{t(p.label)}<span className="ramas-n">{fs.length}</span>
                    <Resumen filas={fs} />
                  </summary>
                  {fs.map((f) => <FilaRama key={f.branch} q={q} app={app} f={f} abierta={abiertas.has(f.branch)} alternar={() => alternar(f.branch)} abrir={abrir} onRan={onRan} />)}
                </details>
              );
            })}
          </section>
        );
      })}
    </div>
  );
}

/** How many branches of a part are in each state, as colored dots with their numbers. */
function Resumen({ filas }: { filas: Fila[] }) {
  const n = new Map<string, number>();
  for (const f of filas) if (f.runs[0]) n.set(f.runs[0].status, (n.get(f.runs[0].status) ?? 0) + 1);
  return (
    <span className="ramas-resumen small muted">
      {estados.filter((s) => n.get(s)).map((s) => (
        <span key={s} title={`${n.get(s)} · ${statusText(s)}`}><i className={`ramas-cuenta ${tono[s]}`} aria-hidden="true" />{n.get(s)}<span className="sr-only"> {statusText(s)}</span></span>
      ))}
    </span>
  );
}

/** One branch: its head (state, title, what it needs, its dots) and, open, its last run's steps, its runs and what to do. */
function FilaRama({ app, f, q, abierta, alternar, abrir, onRan }: {
  q: string;
  app: App; f: Fila; abierta: boolean; alternar: () => void; abrir: (id: number) => void; onRan: () => void;
}) {
  const last = f.runs[0];
  const l = f.line;
  const panel = `rama-${f.branch.replace(/[^A-Za-z0-9_-]/g, "-")}`;
  const titulo = tituloDe(f);
  const sigla = forjaOf(app) === "gitlab" ? "!" : "#";
  const yaHecha = f.parte === "working" || f.parte === "today";
  // What it needs, in words: the work board's, else the last run's message.
  const nota = l ? (yaHecha ? "" : porque(l, app)) : last && (last.status === "failed" || f.branch === app.defaultBranch) ? last.message : "";
  const mala = l ? l.why === "failed" || l.why === "conflict" || (l.why === "review" && last?.status === "failed") : last?.status === "failed";
  const lado = ladoDe(app, f);
  const matches = !abierta && q ? f.runs.filter(r => matchesRun(r, q)) : [];
  return (
    <article className={`ramas-fila${abierta ? " abierta" : ""}`}>
      <div className="ramas-cabeza" onClick={alternar}>
        <span className="ramas-estado">
          <i className="ramas-flecha" aria-hidden="true" />
          {last ? <RunBadge status={last.status} /> : <span className="badge">{t("no run here")}</span>}
        </span>
        <button type="button" className="ramas-titulo" aria-expanded={abierta} aria-controls={panel} onClick={(e) => { e.stopPropagation(); alternar(); }}>
          <b>{titulo}</b>
          <span className="ramas-meta small muted">
            {l?.encargos?.length ? <span>{t("encargo {n}", { n: l.encargos[0].id })}</span> : titulo !== f.branch ? <span className="mono">{f.branch}</span> : null}
            {f.pull ? <span className="chip">{sigla}{f.pull}</span> : f.parte === "review" ? <span className="chip ramas-sin">{t("no pull request")}</span> : null}
            {nota && <span className={mala ? "ramas-mala" : ""}>{nota}</span>}
            {last && <span>{timeAgo(last.createdAt)}</span>}
          </span>
        </button>
        <Cuentas runs={f.runs} />
        {lado && <span className="ramas-lado small muted">{lado}</span>}
      </div>
      {matches.length > 0 && (
        <div className="row" style={{ flexWrap: "wrap" }}>
          {matches.map(r => (
            <button key={r.id} type="button" className="small" onClick={() => abrir(r.id)}>
              {t("Open run {n}", { n: r.id })} · {r.sha.slice(0, 7)}
            </button>
          ))}
        </div>
      )}
      {abierta && (
        <div className="ramas-panel" id={panel}>
          {last && <Pasos run={last} />}
          {f.runs.length > 0 && (
            <ol className="ramas-ejecuciones">
              {f.runs.map((r) => (
                <li key={r.id} className="clickable" onClick={() => abrir(r.id)}>
                  <button type="button" className="ramas-num" aria-label={t("Open run {n}", { n: r.id })} onClick={(e) => { e.stopPropagation(); abrir(r.id); }}>#{r.id}</button>
                  <span><RunBadge status={r.status} /></span>
                  <span className="mono">{r.sha.slice(0, 7)}</span>
                  <span className="ramas-porque small muted">
                    {[r.retries ? t("try {n}", { n: r.retries + 1 }) : "", r.message].filter(Boolean).join(" · ")}
                    {r.deploy && <span className="badge" style={{ marginLeft: 6 }}>{t("deploys")}</span>}
                  </span>
                  <span className="small ramas-num-der">{duration(r.startedAt, r.finishedAt)}</span>
                  <span className="small muted ramas-num-der">{timeAgo(r.createdAt)}</span>
                </li>
              ))}
            </ol>
          )}
          <div className="ramas-pie">
            <span className="ramas-acciones">{!yaHecha && <Acciones app={app} f={f} onRan={onRan} />}</span>
            <Rama repo={app.repo} forja={app.forja} branch={f.branch} />
          </div>
        </div>
      )}
    </article>
  );
}

/** What a branch nobody has to move for is doing, beside its dots: waiting, running, taken, or in which release. */
function ladoDe(app: App, f: Fila): string {
  const last = f.runs[0];
  if (f.parte !== "working" && f.parte !== "today") return "";
  if (last?.status === "queued") return t("Waiting for its turn");
  if (last?.status === "running") return last.retries ? t("Running, attempt {n}", { n: last.retries + 1 }) : t("Running");
  if (f.branch === app.defaultBranch) return t("Main branch");
  if (f.line?.why === "taken") return f.line.agent ? t("{agent} has it", { agent: f.line.agent }) : t("an agent has it");
  if (f.line?.why === "merged") return f.line.release ? t("In release #{n}", { n: f.line.release }) : t("Merged");
  return "";
}

/** A branch's last runs as a string of dots, the oldest first and the last one bigger. */
function Cuentas({ runs }: { runs: Run[] }) {
  const rs = runs.slice(0, 6).reverse();
  return (
    <span className="ramas-cuentas" role="img" aria-label={tn(runs.length, "{n} run", "{n} runs")}>
      {rs.map((r, i) => (
        <i key={r.id} className={`ramas-cuenta ${tono[r.status]}${i === rs.length - 1 ? " ultima" : ""}${corre(r) ? " viva" : ""}`} title={`#${r.id} ${statusText(r.status)}`} />
      ))}
    </span>
  );
}

const pasoTono: Record<Step["status"], [string, string]> = {
  succeeded: ["ok", "✓"], reused: ["ok", "✓"], failed: ["bad", "✕"], skipped: ["salto", "–"], pending: ["cola", "·"], running: ["warn", "↻"],
  waiting: ["cola", "⧗"],
};

/** The last run's steps, each with its state; asked for when the branch opens, and again while the run goes on. */
function Pasos({ run }: { run: Run }) {
  const { data } = usePoll(() => api.run(run.id), [run.id, run.status], corre(run) ? 5000 : 0);
  const steps = data?.steps ?? [];
  if (steps.length === 0) return null;
  return (
    <div className="ramas-pasos small muted">
      <span>{run.retries ? t("Last run, #{n}, attempt {a}:", { n: run.id, a: run.retries + 1 }) : t("Last run, #{n}:", { n: run.id })}</span>
      {steps.map((s) => {
        const [c, icono] = pasoTono[s.status] ?? ["salto", "·"];
        return <span key={s.id} className={`ramas-paso ${c}`} title={statusText(s.status)}>{icono} {s.id}</span>;
      })}
    </div>
  );
}

/** The one thing to do about a branch, and at most one more: merge, review the delivery, see what failed, run it again. */
function Acciones({ app, f, onRan }: { app: App; f: Fila; onRan: () => void }) {
  const l = f.line;
  const last = f.runs[0];
  const estado = last?.status ?? (l?.runStatus as Run["status"] | undefined);
  const run = last?.id ?? l?.run;
  const gitlab = forjaOf(app) === "gitlab";
  const colabora = session.role !== "guest";
  const enc = entregado(l);
  const revisar = enc && <Link key="revisar" className="btn" to={`/ruta?tab=encargos#encargo-${enc.id}`}>{t("Review the delivery")}</Link>;
  const solicitud = f.pull
    ? <a key="solicitud" className="btn" href={pullURL(app, f.pull)} target="_blank" rel="noreferrer">{gitlab ? t("Open the merge request") : t("Open the pull request")}</a>
    : f.branch !== app.defaultBranch
      ? <a key="solicitud" className="btn" href={newPullURL(app, f.branch)} target="_blank" rel="noreferrer">{gitlab ? t("Open the merge request") : t("Open the pull request")}</a>
      : null;
  const verRun = run ? <Link key="run" className="btn" to={`/apps/${app.name}/runs/${run}`}>{t("See the run")}</Link> : null;
  const falla = run ? <Link key="falla" className="btn ramas-btn-mala" to={`/apps/${app.name}/runs/${run}`}>{t("See what failed")}</Link> : null;
  let botones: ReactNode[];
  if (l?.group === "spare") botones = [colabora ? <Cerrar key="cerrar" app={app} l={l} onClosed={onRan} /> : null, l.why === "copy" ? solicitud : verRun];
  else if (l?.why === "conflict") botones = [solicitud ?? verRun, revisar];
  else if (estado === "succeeded") {
    if (enc) botones = [revisar, solicitud];
    else if (f.pull) botones = [<a key="integrar" className="btn ramas-btn-buena" href={pullURL(app, f.pull)} target="_blank" rel="noreferrer">{t("Merge {pull}", { pull: `${gitlab ? "!" : "#"}${f.pull}` })}</a>];
    else botones = [solicitud];
  } else if (estado === "failed") botones = [falla, revisar || (f.pull ? solicitud : null)];
  else if (estado === "cancelled") botones = [colabora ? <Correr key="correr" app={app} branch={f.branch} onRan={onRan} /> : verRun, revisar];
  else if (!estado) botones = enc ? [revisar, solicitud] : [solicitud];
  else botones = [];
  return <>{botones.filter(Boolean)}</>;
}

/** Runs the branch again (its newest commit), for a run that was cancelled. */
function Correr({ app, branch, onRan }: { app: App; branch: string; onRan: () => void }) {
  const [busy, setBusy] = useState(false);
  const go = () => {
    setBusy(true);
    api.triggerRun(app.name, branch).then(onRan, (e: Error) => alert(e.message)).finally(() => setBusy(false));
  };
  return <button type="button" className={`btn${busy ? " corre" : ""}`} disabled={busy} onClick={go}>{busy ? t("Starting…") : t("Run it again")}</button>;
}
