// «Sugerir» on the Environment page's Capacity (decision Ruta 273, encargo 128): what the last two weeks say of how much
// the platform runs at once, and where. Each suggestion says what it changes, from what to what, and why with its
// numbers; the administrator applies one, or all, and that is saved as any change of the capacity (it shows in the
// bitácora). Nothing changes by itself.
import { useState } from "react";
import { envApi, type Capacity, type CapacityView, type SugerenciaCapacidad, type SugerirCapacidad } from "../api";
import { ErrorBox } from "./ui";
import { EsqBloques } from "./esqueleto";
import { t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";

const pct = (x?: number) => `${Math.round((x ?? 0) * 1000) / 10}%`;
const nucleos = (m: number) => (m > 0 ? t("{n} cores", { n: m / 1000 }) : t("what each app asks"));

/** What a suggestion changes, as a title. */
function titulo(s: SugerenciaCapacidad): string {
  switch (s.que) {
    case "nodo-fuera": return t("Take {node} out of CI", { node: s.nodo ?? "" });
    case "a-la-vez": return t("Runs at once: {from} → {to}", { from: s.ahora, to: s.sugiere });
    case "por-app": return t("Runs of one app at once: {from} → {to}", { from: s.ahora, to: s.sugiere });
    case "cpu-paso": return t("Most CPU a step reserves: {from} → {to}", { from: nucleos(s.ahora), to: nucleos(s.sugiere) });
    case "ocupado": return t("A node is busy from: {from}% → {to}%", { from: s.ahora, to: s.sugiere });
  }
}

/** Why, with its numbers. */
function porque(s: SugerenciaCapacidad, cpu: number): string {
  switch (s.porque) {
    case "infra": return t("{n} of its {total} steps failed for the node, not for the code (clones that could not run, a node that did not answer): {rate}, against {others} on the other nodes.",
      { n: s.infra ?? 0, total: s.pasos ?? 0, rate: pct(s.tasa), others: pct(s.tasaOtros) });
    case "fallas": return t("{rate} of its {total} steps failed, against {others} on the other nodes, with the same apps: it is likely too slow for their tests.",
      { rate: pct(s.tasa), total: s.pasos ?? 0, others: pct(s.tasaOtros) });
    case "nucleos": return t("The nodes that take runs have {cores} cores free for CI, and a run has {steps} steps going at once at {cpu} each.",
      { cores: Math.round((s.nucleos ?? 0) * 10) / 10, steps: Math.round((s.porCorrida ?? 0) * 10) / 10, cpu: nucleos(cpu || 1000) });
    case "choques": return t("With more than {n} at once, {more} of the runs failed for the cluster; with {n} or fewer, {less}.",
      { n: s.hastaN ?? 0, more: pct(s.tasaMas), less: pct(s.tasaHasta) });
    case "espera": return t("{n} steps waited 45 minutes for a node with room and never started: smaller steps fit sooner.", { n: s.veces ?? 0 });
    case "tiempo": return t("{n} steps ran out of time: with more CPU each they finish sooner.", { n: s.veces ?? 0 });
    case "desalojo": return t("{n} steps were evicted or ran out of memory: a node takes nothing new sooner.", { n: s.veces ?? 0 });
    default: return t("It cannot be more than the runs at once.");
  }
}

/** The capacity with one suggestion applied. */
function aplicar(c: Capacity, s: SugerenciaCapacidad): Capacity {
  switch (s.que) {
    case "nodo-fuera": return { ...c, nodesOff: c.nodesOff.includes(s.nodo!) ? c.nodesOff : [...c.nodesOff, s.nodo!] };
    case "a-la-vez": return { ...c, parallelRuns: s.sugiere };
    case "por-app": return { ...c, runsPerApp: s.sugiere };
    case "cpu-paso": return { ...c, stepCpuMillis: s.sugiere };
    case "ocupado": return { ...c, busyPercent: s.sugiere };
  }
}

const clave = (s: SugerenciaCapacidad) => `${s.que}:${s.nodo ?? ""}`;

/** The button, and what it found. */
export function Sugerir({ v, onSaved }: { v: CapacityView; onSaved: (v: CapacityView) => void }) {
  const conexion = useConexion();
  const [r, setR] = useState<SugerirCapacidad>();
  const [buscando, setBuscando] = useState(false);
  const [hechas, setHechas] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const sugerir = () => {
    setBuscando(true); setErr(undefined); setHechas(new Set());
    envApi.sugerir().then((x) => { setR(x); setBuscando(false); }, (e) => { setErr(e); setBuscando(false); });
  };
  const guardar = (lista: SugerenciaCapacidad[]) => {
    setBusy(true); setErr(undefined);
    const nueva = lista.reduce(aplicar, v.saved);
    envApi.saveCapacity(nueva).then((nv) => {
      setBusy(false);
      setHechas((h) => new Set([...h, ...lista.map(clave)]));
      onSaved(nv);
    }, (e) => { setBusy(false); setErr(e); });
  };
  const pendientes = (r?.sugerencias ?? []).filter((s) => !hechas.has(clave(s)));
  return (
    <section className="sugerir" aria-labelledby="sugerir-titulo">
      <div className="row between">
        <div>
          <h3 id="sugerir-titulo">{t("Suggest")}</h3>
          <p className="small muted">{t("Reads the last two weeks: where steps failed for the node, how many runs went at once, and the free cores now. It changes nothing until you apply it.")}</p>
        </div>
        <button {...apagado(conexion, buscando)} onClick={sugerir}>{buscando ? t("Reading…") : r ? t("Suggest again") : t("Suggest")}</button>
      </div>
      <ErrorBox error={err} />
      {buscando && !r && <EsqBloques alturas={[88, 88]} />}
      {r && (
        <>
          <p className="small muted">{t("From {date}: {steps} steps of {runs} runs.", { date: new Date(r.desde).toLocaleDateString(), steps: r.pasos, runs: r.corridas })}</p>
          {r.sugerencias.length === 0 && <p className="sugerir-nada">{t("Nothing to change: nothing in the last two weeks asks for it.")}</p>}
          {r.sugerencias.length > 0 && (
            <ul className="sugerir-lista">
              {r.sugerencias.map((s) => {
                const hecha = hechas.has(clave(s));
                return (
                  <li key={clave(s)} className={`sugerir-tarjeta ${s.que}${hecha ? " hecha" : ""}`}>
                    <div className="sugerir-texto">
                      <strong>{titulo(s)}</strong>
                      <p className="small">{porque(s, v.saved.stepCpuMillis)}</p>
                    </div>
                    {hecha ? <span className="badge ok">{t("Applied")}</span> : (
                      <button className="primary" {...apagado(conexion, busy)} onClick={() => guardar([s])}>{t("Apply")}</button>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
          {pendientes.length > 1 && <button className="primary" {...apagado(conexion, busy)} onClick={() => guardar(pendientes)}>{t("Apply all {n}", { n: pendientes.length })}</button>}
          {r.nodos.length > 0 && (
            <div className="table-wrap">
              <table className="sugerir-nodos">
                <thead><tr><th>{t("Node")}</th><th>{t("Steps")}</th><th>{t("Failed")}</th><th>{t("For the node")}</th></tr></thead>
                <tbody>
                  {r.nodos.map((n) => (
                    <tr key={n.nodo}>
                      <td>{n.nodo}{n.fuera && <> <span className="badge">{t("out of CI")}</span></>}</td>
                      <td>{n.pasos}</td>
                      <td>{pct(n.tasa)}</td>
                      <td>{n.infra}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </section>
  );
}
