import { useEffect, useState } from "react";
import { api, RUNGS, taskRung, type App, type PeldanosVista, type Rung, type Run, type RutaOlfato, type Simulacion, type StepMode } from "../api";
import { t } from "../i18n";

/**
 * The rungs (decision 306): where a branch's change stands, from every push to the default branch. A run carries the
 * rung it reached (peldano) and each step the rung it runs from (desde); a step above the run's rung waits.
 */
export const RUNG_NAMES: Record<Rung, string> = {
  push: "Every push",
  review: "In review",
  ready: "Ready to integrate",
  main: "On main",
};

/** The rung's name for its number, 1 to 4. */
export function rungName(n: number): string {
  const r = RUNGS[n - 1];
  return r ? t(RUNG_NAMES[r]) : "";
}

/** Whether a rung changes what this branch's run does: a step runs from «In review» or «Ready to integrate», or on request. */
function usaPeldanos(run: Run): boolean {
  return !!run.listaPor || !!run.olfato?.length || (run.steps ?? []).some((s) => s.aPedido || s.desde === 2 || s.desde === 3);
}

/**
 * The ladder of a run: four rungs, those reached filled in, and under it what waits for each rung above and what runs
 * on request. Shown only on a run that knows its rung (runs from before the rungs have none) and that is not a deploy
 * of the default branch (there every rung is reached), and only when a rung changes something: in an app whose steps
 * all run on every push, four rungs of which one is ever filled in say nothing and look unfinished. On a branch's run that passed, people who can merge the app
 * (collaborators and administrators) run a waiting step now, or climb the branch to «Ready to integrate» (encargo 173).
 */
export function Escalera({ run, app, onChange }: { run: Run; app?: App; onChange?: (r: Run) => void }) {
  const [busy, setBusy] = useState("");
  const p = run.peldano ?? 0;
  if (p <= 0 || run.deploy || !usaPeldanos(run)) return null;
  const esperan = new Map<number, string[]>();
  const aPedido: string[] = [];
  for (const s of run.steps ?? []) {
    if (s.status !== "waiting") continue;
    if (s.aPedido) aPedido.push(s.id);
    // One of a rung already reached waits for something else (its base image): its own line says it.
    else if (s.desde && s.desde > p) esperan.set(s.desde, [...(esperan.get(s.desde) ?? []), s.id]);
  }
  const puede = !!onChange && (app?.role === "collaborator" || app?.role === "admin") && run.status === "succeeded";
  const hacer = (que: string, f: () => Promise<Run>) => {
    setBusy(que);
    f().then((r) => { setBusy(""); onChange?.(r); }, (e: Error) => { setBusy(""); alert(e.message); });
  };
  const correr = (id: string) => (
    <button key={id} className="small" disabled={!!busy} onClick={() => hacer(id, () => api.runStep(run.id, id))}
      title={t("Run {step} now, on this commit", { step: id })}>
      {busy === id ? t("Running…") : t("Run it now")} <span className="mono">{id}</span>
    </button>
  );
  const pasos = (ids: string[]) => puede
    ? <span className="escalera-pedir">{ids.map(correr)}</span>
    : <span className="mono">{ids.join(", ")}</span>;
  return (
    <div className="card escalera" aria-label={t("Rungs")}>
      <div className="escalera-peldanos">
        {RUNGS.map((r, i) => (
          <div key={r} className={`escalera-peldano${i + 1 <= p ? " on" : ""}${i + 1 === p ? " aqui" : ""}`}>
            <span className="escalera-num">{i + 1}</span> {t(RUNG_NAMES[r])}
          </div>
        ))}
      </div>
      <p className="small" style={{ margin: "8px 0 0" }}>
        {t("The branch is at «{rung}».", { rung: rungName(p) })}
        {run.listaPor && " " + t("{who} climbed it to «Ready to integrate».", { who: run.listaPor })}
        {esperan.size === 0 && " " + t("Nothing waits for a higher rung.")}
      </p>
      {[...esperan.entries()].sort(([a], [b]) => a - b).map(([d, ids]) => (
        <p key={d} className="small muted" style={{ margin: "4px 0 0" }}>
          {t("Waiting for «{rung}»:", { rung: rungName(d) })} {pasos(ids)}
        </p>
      ))}
      {aPedido.length > 0 && (
        <p className="small muted" style={{ margin: "4px 0 0" }}>
          {t("On request:")} {pasos(aPedido)}
        </p>
      )}
      {(run.olfato ?? []).map((o) => (
        <p key={o.paso} className="small" style={{ margin: "4px 0 0" }}>
          {o.por
            ? t("{step} runs from the first push on this branch: {other} waits for it.", { step: o.paso, other: o.por })
            : t("{step} runs from the first push on this branch, not from «{rung}»: branches that changed {paths} broke it before.", { step: o.paso, rung: rungName(o.desde), paths: rutasTexto(o.rutas) })}
        </p>
      ))}
      {puede && p < 3 && [...esperan.keys()].some((d) => d <= 3) && (
        <p className="small" style={{ margin: "8px 0 0" }}>
          <button className="small" disabled={!!busy} onClick={() => {
            if (confirm(t("Climb the branch to «Ready to integrate» without an approval? Everything that waits for it runs now."))) hacer("lista", () => api.readyRun(run.id));
          }}>
            {busy === "lista" ? t("Climbing…") : t("Ready to integrate")}
          </button>
        </p>
      )}
    </div>
  );
}

/** A length of machine time for people: seconds, minutes or hours. */
export function duracion(seg: number): string {
  const s = Math.abs(seg);
  if (s < 90) return t("{n} s", { n: Math.round(s) });
  if (s < 90 * 60) return t("{n} min", { n: (s / 60).toFixed(s < 600 ? 1 : 0) });
  return t("{n} h", { n: (s / 3600).toFixed(1) });
}

/** Olfato folders as text: «web/src/i18n/ (3 of 4 failed)», joined. */
function rutasTexto(rutas?: RutaOlfato[]): string {
  return (rutas ?? []).map((r) => t("{path} ({fails} of {runs} failed)", { path: r.ruta, fails: r.fallas, runs: r.corridas })).join(", ");
}

/** What the run took against running every step (encargo 174): shown when some did not run, on branches and the default branch. */
export function AhorroLinea({ run }: { run: Run }) {
  const a = run.ahorro;
  if (!a || a.todo <= a.corridos) return null;
  return (
    <p className="small muted" style={{ margin: "0 0 12px" }}>
      {t("This run took {ran} of machine time; running every step would have taken about {all} ({saved} saved).", { ran: duracion(a.corridos), all: duracion(a.todo), saved: duracion(a.todo - a.corridos) })}
    </p>
  );
}

interface Renglon {
  paso: string;
  desde: Rung;
  modo?: StepMode;
}

/** Each step of the app's pipeline with the rung it runs from, as the default branch's rendimiento.yaml says. */
export function renglones(app: App): Renglon[] {
  const s = app.spec;
  const out: Renglon[] = [];
  for (const svc of s.services ?? []) {
    if (svc.image) continue; // a ready-made image is neither tested nor built
    if (svc.test) out.push({ paso: svc.name + ":test", desde: svc.test.from ?? "push", modo: svc.test.mode });
    out.push({ paso: svc.name + ":build", desde: svc.build?.from ?? "push" });
  }
  for (const b of (s.builds ?? []) as { name: string; build?: { from?: Rung }; test?: { from?: Rung; mode?: StepMode } }[]) {
    if (b.test) out.push({ paso: b.name + ":test", desde: b.test.from ?? "push", modo: b.test.mode });
    out.push({ paso: b.name + ":build", desde: b.build?.from ?? "push" });
  }
  for (const j of s.jobs ?? []) {
    if (!j.path) continue;
    out.push({ paso: "job-" + j.name + ":build", desde: j.build?.from ?? "push" });
  }
  for (const k of s.tasks ?? []) {
    if (k.stage && k.stage !== "build") continue;
    out.push({ paso: k.name + ":task", desde: taskRung(k), modo: k.mode });
  }
  return out;
}

/** The rung a step runs from, as a name (push…main), from its number. */
function rungDe(n?: number): Rung | undefined {
  return n ? RUNGS[n - 1] : undefined;
}

/**
 * The Settings table of rungs: which step runs from which rung, as rendimiento.yaml says (from: and mode: on each
 * test, build and task) or as set here («Apply» on a suggestion), which wins until it is taken off.
 */
export function TablaPeldanos({ app, vista, onQuitar }: { app: App; vista?: PeldanosVista; onQuitar?: (paso: string) => void }) {
  const filas = renglones(app);
  if (filas.length === 0) return <p className="muted">{t("This app has no steps to test or build.")}</p>;
  const ajustes = vista?.ajustes.ajustes ?? {};
  return (
    <div className="card stack">
      <p className="small muted" style={{ margin: 0 }}>
        {t("Each step runs from a rung of the branch and on every rung above it. A step above the branch's rung waits, and runs in the same run when the branch climbs. A step on request (mode: manual) never runs by itself: someone asks for it on a branch's run. Change it in rendimiento.yaml with")} <code>from:</code> {t("and")} <code>mode:</code>.
      </p>
      <div className="table-wrap"><table className="abiertas-tabla peldanos-tabla">
        <thead>
          <tr>
            <th>{t("Step")}</th>
            <th>{t("Mode")}</th>
            {RUNGS.map((r, i) => <th key={r}>{i + 1} · {t(RUNG_NAMES[r])}</th>)}
          </tr>
        </thead>
        <tbody>
          {filas.map((f) => {
            const ajuste = ajustes[f.paso];
            const desdeRung = ajuste ?? rungDe(vista?.desde[f.paso]) ?? f.desde;
            const desde = RUNGS.indexOf(desdeRung);
            return (
              <tr key={f.paso}>
                <td className="mono">
                  {f.paso}
                  {ajuste && (
                    <span className="small muted" style={{ fontFamily: "inherit" }}>
                      {" · "}{t("set here; rendimiento.yaml says «{rung}»", { rung: t(RUNG_NAMES[f.desde]) })}
                      {onQuitar && <> <button className="small" onClick={() => onQuitar(f.paso)}>{t("Take it off")}</button></>}
                    </span>
                  )}
                </td>
                <td className="small">{f.modo === "always" ? t("always") : f.modo === "changes" ? t("only on changes") : f.modo === "manual" ? t("on request") : <span className="muted">—</span>}</td>
                {RUNGS.map((r, i) => (
                  <td key={r} className={i >= desde && f.modo !== "manual" ? "peldano-corre" : "muted"}>
                    {f.modo === "manual" ? (i === desde ? t("when asked for") : i > desde && i < 3 ? t("when asked for") : "—") : i === desde ? t("from here") : i > desde ? "✓" : "—"}
                  </td>
                ))}
              </tr>
            );
          })}
        </tbody>
      </table></div>
    </div>
  );
}

/**
 * The rungs in Settings (encargo 174): what the steps' history suggests, with «Apply»; the olfato, which brings a step
 * down to «Every push» on a branch that touches the folders that broke it before; the table; and the simulator.
 * Collaborators and administrators change them; everyone sees them.
 */
export function PeldanosAjustes({ name, app }: { name: string; app: App }) {
  const [vista, setVista] = useState<PeldanosVista>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const puede = app.role === "collaborator" || app.role === "admin";
  useEffect(() => {
    api.peldanos(name).then(setVista, (e: Error) => setError(e.message));
  }, [name]);
  const hacer = (que: string, f: () => Promise<PeldanosVista>) => {
    setBusy(que);
    f().then((v) => { setBusy(""); setVista(v); }, (e: Error) => { setBusy(""); alert(e.message); });
  };
  const quitar = puede ? (paso: string) => hacer("quitar-" + paso, () => api.setPeldano(name, paso, "")) : undefined;
  if (error) return <><TablaPeldanos app={app} /><p className="small error">{error}</p></>;
  const h = vista?.historial;
  const sug = vista?.sugerencias ?? [];
  const conOlfato = h ? Object.values(h.pasos).filter((p) => (p.rutas ?? []).length > 0) : [];
  return (
    <div className="stack">
      {vista && h && (
        <div className="card stack">
          <h3 style={{ margin: 0 }}>{t("Suggestions")}</h3>
          <p className="small muted" style={{ margin: 0 }}>
            {t("From the last {days} days: {runs} runs on {branches} branches ({per} pushes per branch).", { days: h.dias, runs: h.ejecuciones, branches: h.ramas, per: h.ramas ? (h.ejecuciones / h.ramas).toFixed(1) : "0" })}
            {h.sinArchivos > 0 && " " + t("The files of {n} earlier runs are still being read.", { n: h.sinArchivos })}
          </p>
          {sug.length === 0 && <p className="small" style={{ margin: 0 }}>{t("Nothing to suggest: each step is on a rung that fits its history.")}</p>}
          {sug.map((s) => (
            <div key={s.paso} className="row between" style={{ alignItems: "flex-start", gap: 12 }}>
              <p className="small" style={{ margin: 0 }}>
                <span className="mono">{s.paso}</span>{" · "}
                {s.tipo === "subir"
                  ? t("Move it up to «{to}»: it takes {median}, failed {fails} times in {runs} pushes, and branches push {per} times. It would save about {saved} of machine time every {days} days.", { to: rungName(s.hacia), median: duracion(s.medianaSeg), fails: s.fallas, runs: s.corridas, per: s.ramas ? (s.corridas / s.ramas).toFixed(1) : "1", saved: duracion(s.ahorroSeg), days: h.dias })
                  : t("Move it down to «{to}»: it failed {fails} times in {runs} runs from «{from}», where a failure is found late. It would cost about {cost} more of machine time every {days} days.", { to: rungName(s.hacia), from: rungName(s.desde), fails: s.fallas, runs: s.corridas, cost: duracion(-s.ahorroSeg), days: h.dias })}
                {s.tipo === "subir" && (s.rutas ?? []).length > 0 && vista.ajustes.olfato && " " + t("With the olfato on, branches that change {paths} still run it from the first push.", { paths: rutasTexto(s.rutas) })}
              </p>
              {puede && (
                <button className="small" disabled={!!busy} onClick={() => hacer("aplicar-" + s.paso, () => api.setPeldano(name, s.paso, RUNGS[s.hacia - 1]))}>
                  {busy === "aplicar-" + s.paso ? t("Applying…") : t("Apply")}
                </button>
              )}
            </div>
          ))}
        </div>
      )}
      {vista && h && (
        <div className="card stack">
          <div className="row between">
            <h3 style={{ margin: 0 }}>{t("Olfato")}</h3>
            {puede ? (
              <label className="small">
                <input type="checkbox" checked={vista.ajustes.olfato} disabled={!!busy}
                  onChange={(e) => hacer("olfato", () => api.setOlfato(name, e.target.checked))} /> {t("On")}
              </label>
            ) : <span className="small muted">{vista.ajustes.olfato ? t("On") : t("Off")}</span>}
          </div>
          <p className="small muted" style={{ margin: 0 }}>
            {t("A step that waits for «In review» or «Ready to integrate» runs from the first push on a branch that changes the folders whose changes came before its failures. The run says why.")}
          </p>
          {conOlfato.length === 0
            ? <p className="small" style={{ margin: 0 }}>{t("It has learned nothing yet: no step's failures follow a folder.")}</p>
            : conOlfato.map((p) => (
              <p key={p.paso} className="small" style={{ margin: 0 }}>
                <span className="mono">{p.paso}</span>{" · "}{rutasTexto(p.rutas)}
              </p>
            ))}
        </div>
      )}
      <TablaPeldanos app={app} vista={vista} onQuitar={quitar} />
      {vista && <Simulador name={name} />}
    </div>
  );
}

const ESTADOS_SIM: Record<string, string> = {
  corre: "it runs",
  espera: "waits for a higher rung",
  a_pedido: "on request",
  sin_cambios: "skipped: its folder did not change",
  se_reusa: "reuses the image",
};

/** The simulator: the folders a branch changes and its rung, and what would run and for how many minutes. */
function Simulador({ name }: { name: string }) {
  const [carpetas, setCarpetas] = useState("");
  const [peldano, setPeldano] = useState(1);
  const [sim, setSim] = useState<Simulacion>();
  const [busy, setBusy] = useState(false);
  const simular = () => {
    setBusy(true);
    api.simular(name, carpetas.split(/[\s,]+/).filter(Boolean), peldano).then(
      (s) => { setBusy(false); setSim(s); },
      (e: Error) => { setBusy(false); alert(e.message); },
    );
  };
  return (
    <div className="card stack">
      <h3 style={{ margin: 0 }}>{t("Simulator")}</h3>
      <p className="small muted" style={{ margin: 0 }}>{t("Which folders would a branch change, and at which rung? It says what would run and for how long, with the medians of the history.")}</p>
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        <input value={carpetas} onChange={(e) => setCarpetas(e.target.value)} placeholder="web/src/i18n, internal/api" aria-label={t("Folders")} style={{ flex: "1 1 240px" }} />
        <select value={peldano} onChange={(e) => setPeldano(Number(e.target.value))} aria-label={t("Rung")}>
          {RUNGS.map((r, i) => <option key={r} value={i + 1}>{i + 1} · {t(RUNG_NAMES[r])}</option>)}
        </select>
        <button className="small" disabled={busy} onClick={simular}>{busy ? t("Simulating…") : t("Simulate")}</button>
      </div>
      {sim && (
        <>
          <p className="small" style={{ margin: 0 }}>
            {t("It would run {ran} of the {all} that every step takes.", { ran: duracion(sim.segCorre), all: duracion(sim.segTodo) })}
            {(sim.sinDatos ?? []).length > 0 && " " + t("No history yet for {steps}.", { steps: (sim.sinDatos ?? []).join(", ") })}
          </p>
          <div className="table-wrap"><table className="abiertas-tabla">
            <thead><tr><th>{t("Step")}</th><th>{t("What it does")}</th><th>{t("Median")}</th></tr></thead>
            <tbody>
              {sim.filas.map((f) => (
                <tr key={f.paso}>
                  <td className="mono">{f.paso}</td>
                  <td className={f.estado === "corre" ? "small peldano-corre" : "small muted"}>
                    {t(ESTADOS_SIM[f.estado])}
                    {f.olfato && " · " + t("from the first push, by the olfato: {paths}", { paths: rutasTexto(f.olfato) })}
                    {f.por && " · " + t("from the first push: {other} waits for it", { other: f.por })}
                  </td>
                  <td className="small">{f.seg ? duracion(f.seg) : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </>
      )}
    </div>
  );
}
