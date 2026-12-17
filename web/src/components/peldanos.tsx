import { useState } from "react";
import { api, RUNGS, taskRung, type App, type Rung, type Run, type StepMode } from "../api";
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

/**
 * The ladder of a run: four rungs, those reached filled in, and under it what waits for each rung above and what runs
 * on request. Shown only on a run that knows its rung (runs from before the rungs have none) and that is not a deploy
 * of the default branch (there every rung is reached). On a branch's run that passed, people who can merge the app
 * (collaborators and administrators) run a waiting step now, or climb the branch to «Ready to integrate» (encargo 173).
 */
export function Escalera({ run, app, onChange }: { run: Run; app?: App; onChange?: (r: Run) => void }) {
  const [busy, setBusy] = useState("");
  const p = run.peldano ?? 0;
  if (p <= 0 || run.deploy) return null;
  const esperan = new Map<number, string[]>();
  const aPedido: string[] = [];
  for (const s of run.steps ?? []) {
    if (s.status !== "waiting") continue;
    if (s.aPedido) aPedido.push(s.id);
    else if (s.desde) esperan.set(s.desde, [...(esperan.get(s.desde) ?? []), s.id]);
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

/**
 * The Settings table of rungs: which step runs from which rung. Read only for now; it is changed in rendimiento.yaml
 * (from: and mode: on each test, build and task).
 */
export function TablaPeldanos({ app }: { app: App }) {
  const filas = renglones(app);
  if (filas.length === 0) return <p className="muted">{t("This app has no steps to test or build.")}</p>;
  return (
    <div className="card stack">
      <p className="small muted" style={{ margin: 0 }}>
        {t("Each step runs from a rung of the branch and on every rung above it. A step above the branch's rung waits, and runs in the same run when the branch climbs. A step on request (mode: manual) never runs by itself: someone asks for it on a branch's run. Change it in rendimiento.yaml with")} <code>from:</code> {t("and")} <code>mode:</code>.
      </p>
      <table className="abiertas-tabla peldanos-tabla">
        <thead>
          <tr>
            <th>{t("Step")}</th>
            <th>{t("Mode")}</th>
            {RUNGS.map((r, i) => <th key={r}>{i + 1} · {t(RUNG_NAMES[r])}</th>)}
          </tr>
        </thead>
        <tbody>
          {filas.map((f) => {
            const desde = RUNGS.indexOf(f.desde);
            return (
              <tr key={f.paso}>
                <td className="mono">{f.paso}</td>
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
      </table>
    </div>
  );
}
