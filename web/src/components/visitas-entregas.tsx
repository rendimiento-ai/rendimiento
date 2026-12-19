// Visits and deliveries on the home page, side by side in one panel: the last
// seven whole days of visits from Umami, and the newest day's runs by hour.
// What is behind each (the visitors per app, the last 30 days of deliveries)
// is a fold that loads when it is opened.
import { useState, type ReactNode } from "react";
import { api, session, type DayBoard } from "../api";
import { Barras24 } from "../cotija/Inicio24";
import { locale, t, tn } from "../i18n";
import { DeliveryPanel } from "./delivery";
import { diaCorto } from "./resumen";
import { usePoll } from "./ui";
import { VisitorsSummary } from "./visits";

function Pliegue({ titulo, children }: { titulo: string; children: () => ReactNode }) {
  const [visto, setVisto] = useState(false);
  return (
    <details className="more24" onToggle={(e) => { if (e.currentTarget.open) setVisto(true); }}>
      <summary>{titulo}</summary>
      {visto && children()}
    </details>
  );
}

const dia = (d: string) => new Date(d + "T12:00:00Z").toLocaleDateString(locale, { day: "numeric", month: "short", timeZone: "UTC" });

/** The visitors of the last days against the same days before. */
function contraAntes(ahora: number, antes: number, days: number): string {
  if (!antes) return "";
  const pct = Math.round((Math.abs(ahora - antes) / antes) * 100);
  return " · " + (pct === 0 ? t("same as the {n} days before", { n: days })
    : ahora > antes ? t("{pct}% more than the {n} days before", { pct, n: days }) : t("{pct}% less than the {n} days before", { pct, n: days }));
}

/** The visits: nothing while Umami is not connected or counts none of the apps. */
export function useVisitas(pedidas: boolean) {
  const { data } = usePoll(() => (pedidas ? api.visitsSummary() : Promise.resolve(undefined)), [pedidas], 300000);
  const hay = !!data?.configured && (data.apps.length > 0 || !!data.platform);
  const { data: diarias } = usePoll(() => (hay ? api.dailyVisits() : Promise.resolve(undefined)), [hay], 300000);
  return hay ? { resumen: data, diarias } : undefined;
}

export function Visitas({ visitas: { resumen, diarias } }: { visitas: NonNullable<ReturnType<typeof useVisitas>> }) {
  const c = resumen.current.visitors;
  const dias = diarias?.dates?.map((d, i) => ({ d, n: diarias.apps.reduce((s, a) => s + (a.visits[i] ?? 0), 0) })) ?? [];
  return (
    <div className="mitad24" id="inicio-visitas">
      <h3>{t("Visits · {n} days", { n: resumen.days })}</h3>
      <p>{tn(c, "{n} unique visitor", "{n} unique visitors", { n: c.toLocaleString(locale) })}{contraAntes(c, resumen.previous.visitors, resumen.days)}</p>
      {dias.length > 0 && (
        <>
          <Barras24 tono="visitas" label={t("Visits per day: {days}", { days: dias.map((x) => `${dia(x.d)}, ${x.n}`).join("; ") })}
            barras={dias.map((x) => ({ n: x.n, title: `${dia(x.d)} · ${tn(x.n, "{n} visit", "{n} visits")}` }))} />
          <div className="eje24"><span>{dia(dias[0].d)}</span><span>{dia(dias[dias.length - 1].d)}</span></div>
        </>
      )}
      <Pliegue titulo={t("Visitors by app")}>{() => <VisitorsSummary data={resumen} />}</Pliegue>
    </div>
  );
}

/** The newest day's runs, and for the operators the last 30 days of deliveries. */
export function Entregas({ ultimo, abrirMarcador }: { ultimo?: { day: string; board: DayBoard }; abrirMarcador: () => void }) {
  const b = ultimo?.board;
  const horas = b?.hours ?? [];
  const fallos = horas.map(([, mal], i) => (mal ? i : -1)).filter((i) => i >= 0);
  return (
    <div className="mitad24" id="inicio-entregas">
      <h3>{ultimo ? t("Deliveries · {day}", { day: diaCorto(ultimo.day) }) : t("Deliveries")}</h3>
      {b && (b.runs > 0 || b.releases > 0) ? (
        <>
          <p>
            {t("{ok} of the {total} runs passed", { ok: b.runs - b.failed, total: b.runs })}
            {" · "}{tn(b.healthy, "{n} healthy release", "{n} healthy releases")}
            {" · "}{tn(b.merges, "{n} pull request merged", "{n} pull requests merged")}
          </p>
          <Barras24 tono="horas" label={fallos.length
            ? t("Runs by hour; the failed ones between {from} and {to} h.", { from: fallos[0], to: fallos[fallos.length - 1] }) : t("Runs by hour; none failed.")}
            barras={horas.map(([ok, mal], i) => ({ n: ok + mal, mal, title: t("{h} h: {ok} passed, {bad} failed", { h: i, ok, bad: mal }) }))} />
          <div className="eje24"><span>00 h</span><span>23 h</span></div>
          <div className="pie-mitad24">
            {fallos.length > 0 && <span>{t("In red, the hours with failures.")}</span>}
            <button type="button" className="link" onClick={abrirMarcador}>{t("See the day's scoreboard")}</button>
          </div>
        </>
      ) : <p>{t("No runs to count yet.")}</p>}
      {session.operator && <Pliegue titulo={t("The last 30 days")}>{() => <DeliveryPanel esqueleto />}</Pliegue>}
    </div>
  );
}
