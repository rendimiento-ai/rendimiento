import { api, type MedidaRecurso, type PasoMedido } from "../api";
import "../cotija/medida24.css";
import { locale, t } from "../i18n";
import { Icono } from "./nodos";
import { usePoll } from "./ui";

/** What an app's tests and tasks use and what they would ask for (encargo 189). It only shows: nothing here changes a step. */

const num = (n: number, d: number) => n.toLocaleString(locale, { maximumFractionDigits: d });
const nucleos = (m: number) => num(m / 1000, m < 1000 ? 2 : 1);
const MIB = 1024 ** 2;
const memoria = (b: number) => (b < 1024 * MIB ? `${num(b / MIB, 0)} MiB` : `${num(b / (1024 * MIB), 1)} GiB`);

/** Why it would ask for that, when its use alone does not say it. */
function motivo(r: MedidaRecurso): string {
  switch (r.porque) {
    case "esperando": return t("It uses less. Coming down waits for 10 good runs.");
    case "bajando": return t("It comes down slowly, 15% at a time at most.");
    case "tope": return t("It reached its limit: it needs more than was measured.");
    case "memoria": return t("It ran out of memory.");
    case "tiempo": return t("It ran out of time with its processor busy.");
    case "turno": return t("It takes longer on the same node, short of processor.");
    case "fijado": return t("Set by hand.");
    default: return "";
  }
}

function Linea({ que, r, p, cifra }: { que: string; r: MedidaRecurso; p: PasoMedido; cifra: (n: number) => string }) {
  const pide = r.pide > 0 ? t("asks for {n}", { n: cifra(r.pide) }) : t("asks for nothing");
  const uso = p.buenas > 0 && (p.buenas === 1
    ? t("used {n} in its last good run", { n: cifra(r.uso) })
    : t("used {n} in its last {runs} good runs", { n: cifra(r.uso), runs: p.buenas }));
  const porque = motivo(r);
  return (
    <p className="medida24-linea">
      <b>{que}</b>
      <span>
        {pide}
        {uso && <>; {uso}</>}
        {r.porque !== "aprendiendo" && <>; <strong className={r.pediria > r.pide ? "medida24-sube" : r.pediria < r.pide ? "medida24-baja" : undefined}>{t("would ask for {n}", { n: cifra(r.pediria) })}</strong></>}
        .{porque && <small> {porque}</small>}
      </span>
    </p>
  );
}

/** On an app's Runs tab, under its nodes: each test and task with what it asks for, used and would ask for. */
export function MedidaDeLaApp({ name }: { name: string }) {
  const { data: d } = usePoll(() => api.medida(name), [name], 60000);
  if (!d || d.pasos.length === 0) return null;
  const nada = d.pasos.every((p) => !p.arch);
  return (
    <section className="card medida24 stack-sm" aria-labelledby="medida-de-app">
      <h3 id="medida-de-app" className="nodos-h3"><Icono n="reloj" size={18} /> {t("What its steps use")}</h3>
      <p className="small muted medida24-nota">{t("What each test and task asks for, what it really used and what it would ask for. This only informs: each step still asks for what rendimiento.yaml says.")}</p>
      {!d.metricas && <p className="small medida24-nota">{t("This platform has no metrics store (METRICS_URL), so nothing new is measured.")}</p>}
      {d.metricas && nada && <p className="small medida24-nota">{t("Nothing measured yet. Each step is measured about two minutes after it ends; those under a minute are too short to measure.")}</p>}
      <ul className="medida24-pasos">
        {d.pasos.map((p) => (
          <li key={`${p.paso} ${p.arch}`}>
            <span className="medida24-paso"><span className="mono">{p.paso}</span>{p.arch && <span className="chip">{p.arch}</span>}</span>
            <div>
              <Linea que={t("Processor")} r={p.cpu} p={p} cifra={nucleos} />
              <Linea que={t("Memory")} r={p.memoria} p={p} cifra={memoria} />
              {p.arch && p.buenas < p.necesita && (
                <p className="small muted medida24-nota">{t("Still learning: {n} of the {need} good runs it needs.", { n: p.buenas, need: p.necesita })}</p>
              )}
              {!p.arch && !nada && <p className="small muted medida24-nota">{t("Not measured yet.")}</p>}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
