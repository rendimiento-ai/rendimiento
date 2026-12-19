// Delivery health on the dashboard: the four DORA numbers for the last 30
// days as stat tiles. Each has its trend against the 30 days before, in
// words, and a twelve-week sparkline (one series, so no legend) with a
// tooltip per week. Below, the deploys of each of the 30 days as bars, and
// a table that holds the same weeks as numbers.
import { useState } from "react";
import { api, type DeliveryReport, type DeliveryWeek } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { EsqBloques } from "./esqueleto";
import { locale, t, tn } from "../i18n";

/** Seconds as the largest sensible unit. */
export function fmtSec(sec: number): string {
  if (sec < 60) return t("{n} s", { n: Math.round(sec) });
  const m = Math.round(sec / 60);
  if (m < 60) return t("{n} min", { n: m });
  const h = Math.floor(m / 60);
  if (h >= 48) return t("{n} days", { n: Math.round(h / 24) });
  return m % 60 ? t("{h} h {m} min", { h, m: m % 60 }) : t("{n} h", { n: h });
}

/** "Week of Oct 6" for a week's first day. */
function fmtWeek(start: string): string {
  return t("Week of {date}", { date: fmtDay(start) });
}

/** "Oct 6" for a day. */
function fmtDay(day: string, weekday = false): string {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y, m - 1, d).toLocaleDateString(locale, { weekday: weekday ? "short" : undefined, month: "short", day: "numeric" });
}

/** A tile's change against the previous period: what moved, and whether that is good. */
export type Trend = { change?: string; good?: boolean; rest: string };

/** A trend as a note: what moved in a label with the state's color, then against what. */
export function TrendNote({ trend, className = "note" }: { trend: Trend; className?: string }) {
  return (
    <div className={`${className} dlv-trend`}>
      {trend.change && <span className={trend.good ? "ok" : "bad"}>{trend.change}</span>}
      {trend.rest}
    </div>
  );
}

type Tile = {
  label: string;
  value: string;
  note: string;
  trend: Trend;
  title: string;
  points: (number | undefined)[]; // one per week, undefined = no data
  fmt: (v: number) => string;
};

/** "↓ 40%, better, vs the previous 30 days": direction in words, never color alone. */
function trend(cur: number | undefined, prev: number | undefined, higherIsBetter: boolean): Trend {
  if (cur === undefined || prev === undefined) return { rest: t("No earlier data to compare") };
  if (cur === prev) return { rest: t("Same as the previous 30 days") };
  const up = cur > prev;
  const good = up === higherIsBetter;
  const change = prev === 0 ? "↑ " + t("from none") : `${up ? "↑" : "↓"} ${Math.round((Math.abs(cur - prev) / prev) * 100)}%`;
  return { change: change + " · " + (good ? t("better") : t("worse")), good, rest: t("vs the previous 30 days") };
}

/**
 * The delivery numbers to show (deploys, lead time, change failure, recovery, ...), each with its trend against the previous period.
 */
export function tiles(r: DeliveryReport): Tile[] {
  const c = r.current, p = r.previous;
  const judged = (s: typeof c) => s.verified + s.failedVerify;
  const lead = (s: typeof c) => (s.deploys > 0 && s.medianLeadSec > 0 ? s.medianLeadSec : undefined);
  const cfr = (s: typeof c) => (judged(s) > 0 ? s.changeFailurePct : undefined);
  const mttr = (s: typeof c) => (s.incidents > 0 && s.meanRecoverySec > 0 ? s.meanRecoverySec : undefined);
  const w = r.weekly;
  return [
    {
      label: t("Deploys"),
      value: String(c.deploys),
      note: t("about {n} a week", { n: (c.deploys / (r.days / 7)).toLocaleString(locale, { maximumFractionDigits: 1 }) }) + " · " + tn(c.activeApps, "{n} app", "{n} apps"),
      trend: trend(c.deploys, p.deploys, true),
      title: t("Releases from builds in the last 30 days (rollbacks and blocked releases are not counted)"),
      points: w.map((x) => x.deploys),
      fmt: (v) => tn(v, "{n} deploy", "{n} deploys"),
    },
    {
      label: t("Lead time"),
      value: lead(c) !== undefined ? fmtSec(lead(c)!) : "—",
      note: t("push to live, median"),
      trend: trend(lead(c), lead(p), false),
      title: t("Median time from a push to its release going live"),
      points: w.map((x) => (x.deploys > 0 && x.medianLeadSec > 0 ? x.medianLeadSec : undefined)),
      fmt: fmtSec,
    },
    {
      label: t("Change failure rate"),
      value: cfr(c) !== undefined ? `${Math.round(cfr(c)!)}%` : "—",
      note: judged(c) > 0
        ? tn(judged(c), "{failed} of {n} release failed verification", "{failed} of {n} releases failed verification", { failed: c.failedVerify }) +
          " · " + tn(c.autoRollbacks, "{n} was rolled back automatically", "{n} were rolled back automatically")
        : t("no releases verified yet"),
      trend: trend(cfr(c), cfr(p), false),
      title: t("Share of verified releases that broke a service during their 5-minute verification"),
      points: w.map((x: DeliveryWeek) => x.changeFailurePct),
      fmt: (v) => `${Math.round(v)}%`,
    },
    {
      label: t("Time to recover"),
      value: mttr(c) !== undefined ? fmtSec(mttr(c)!) : "—",
      note: c.incidents > 0 ? tn(c.incidents, "mean of {n} outage", "mean of {n} outages") : t("no outages"),
      trend: trend(mttr(c), mttr(p), false),
      title: t("Mean duration of the outages that started in the last 30 days and have ended"),
      points: w.map((x) => x.meanRecoverySec),
      fmt: fmtSec,
    },
  ];
}

const W = 160, H = 40, PAD = 4;

/** Twelve weeks as a line; gaps where a week has no data; a dot on the last. */
function Spark({ points, weeks, fmt, label }: { points: (number | undefined)[]; weeks: DeliveryWeek[]; fmt: (v: number) => string; label: string }) {
  const [hover, setHover] = useState<number | null>(null);
  const vals = points.filter((v): v is number => v !== undefined);
  const max = Math.max(...vals, 0) || 1;
  const step = (W - 2 * PAD) / Math.max(points.length - 1, 1);
  const x = (i: number) => PAD + i * step;
  const y = (v: number) => H - PAD - (v / max) * (H - 2 * PAD);
  const segs: string[] = [];
  let cur = "";
  points.forEach((v, i) => {
    if (v === undefined) { if (cur) segs.push(cur); cur = ""; return; }
    cur += `${cur ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`;
  });
  if (cur) segs.push(cur);
  // The same runs closed down to the baseline, as a soft wash under the line.
  const washes = segs.filter((d) => d.includes("L")).map((d) => {
    const pts = d.slice(1).split("L");
    return `${d}L${pts[pts.length - 1].split(",")[0]},${H - PAD}L${pts[0].split(",")[0]},${H - PAD}Z`;
  });
  if (vals.length < 2) {
    return <div className="dlv-spark dlv-spark-empty small muted">{t("A trend line appears after two weeks with data.")}</div>;
  }
  const lastIdx = points.map((v, i) => (v === undefined ? -1 : i)).filter((i) => i >= 0).pop();
  const h = hover !== null ? hover : null;
  return (
    <div className="rel-chart dlv-spark" onMouseLeave={() => setHover(null)}>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={t("{label}, last 12 weeks", { label })} style={{ height: H }}>
        <line x1={PAD} x2={W - PAD} y1={H - PAD} y2={H - PAD} stroke="var(--viz-axis)" strokeWidth={1} vectorEffect="non-scaling-stroke" />
        {washes.map((d) => <path key={d} d={d} className="dlv-wash" />)}
        {segs.map((d) => (
          <path key={d} d={d} fill="none" stroke="var(--viz-series-1)" strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
        ))}
        {h !== null && <line x1={x(h)} x2={x(h)} y1={PAD} y2={H - PAD} stroke="var(--viz-axis)" strokeWidth={1} vectorEffect="non-scaling-stroke" />}
        {points.map((_, i) => (
          <rect key={i} x={x(i) - step / 2} y={0} width={step} height={H} fill="transparent" onMouseEnter={() => setHover(i)} />
        ))}
      </svg>
      {/* Dots in HTML so they stay round when the SVG stretches. */}
      {[lastIdx, h].filter((i): i is number => i !== undefined && i !== null && points[i] !== undefined).map((i) => (
        <span key={i} className="dlv-dot" style={{ left: `${(x(i) / W) * 100}%`, top: y(points[i]!) }} />
      ))}
      {h !== null && (
        <div className="rel-tip" style={{ left: `min(${(x(h) / W) * 100}%, calc(100% - 150px))`, top: H + 6 }}>
          <div className="when">{fmtWeek(weeks[h].start)}</div>
          <strong>{points[h] !== undefined ? fmt(points[h]!) : t("no data")}</strong>
        </div>
      )}
    </div>
  );
}

/** The deploys of each day of the period as bars, oldest first; a day without any keeps a mark on the baseline. */
function Days({ days }: { days: { day: string; n: number }[] }) {
  const [hover, setHover] = useState<number | null>(null);
  if (!days.length) return null;
  const max = Math.max(...days.map((d) => d.n), 1);
  return (
    <div className="dlv-days">
      <div className="row between">
        <span className="label">{t("Deploys, day by day")}</span>
        {days.some((d) => d.n > 0) && <span className="small muted">{t("busiest day: {n}", { n: max })}</span>}
      </div>
      <div className="rel-chart dlv-bars" role="img" aria-label={t("Deploys, day by day")} onMouseLeave={() => setHover(null)}>
        {days.map((d, i) => (
          <span key={d.day} className={hover === i ? "sel" : undefined} onMouseEnter={() => setHover(i)}>
            <i style={{ height: d.n > 0 ? `${Math.max((d.n / max) * 100, 14)}%` : 2, animationDelay: `${i * 18}ms` }} className={d.n > 0 ? undefined : "cero"} />
          </span>
        ))}
        {hover !== null && (
          <div className="rel-tip" style={{ left: `min(${(hover / days.length) * 100}%, calc(100% - 150px))`, top: "calc(100% + 6px)" }}>
            <div className="when">{fmtDay(days[hover].day, true)}</div>
            <strong>{tn(days[hover].n, "{n} deploy", "{n} deploys")}</strong>
          </div>
        )}
      </div>
      <div className="rel-axis"><span>{fmtDay(days[0].day)}</span><span>{t("today")}</span></div>
    </div>
  );
}

/** The dashboard's delivery health: the numbers of the last 30 days and a chart of twelve weeks. */
export function DeliveryPanel({ esqueleto }: { esqueleto?: boolean }) {
  const { data, error, reload } = usePoll(api.delivery, [], 60000);
  if (error && esqueleto) return <><ErrorBox error={error} /><button onClick={reload}>{t("Try again")}</button></>;
  if (!data) return esqueleto ? <EsqBloques alturas={[380]} /> : null;
  return <DeliveryDetails data={data} />;
}

export function DeliveryDetails({data}: {data: DeliveryReport}) {
  const ts = tiles(data);
  return (
    <section className="card dlv" aria-labelledby="dlv-h">
      <div className="row between">
        <h2 id="dlv-h">{t("Delivery, last {n} days", { n: data.days })}</h2>
        <span className="small muted">{t("trend lines: the last 12 weeks")}</span>
      </div>
      <div className="rel-tiles dlv-tiles">
        {ts.map((t) => (
          <div key={t.label} className="rel-tile" title={t.title}>
            <div className="label">{t.label}</div>
            <div className="value">{t.value}</div>
            <div className="note">{t.note}</div>
            <Spark points={t.points} weeks={data.weekly} fmt={t.fmt} label={t.label} />
            <TrendNote trend={t.trend} />
          </div>
        ))}
      </div>
      <Days days={data.current.deploysPerDay} />
      <details>
        <summary className="small muted">{t("Weekly numbers")}</summary>
        <div className="table-wrap">
        <table className="dlv-table">
          <thead>
            <tr><th>{t("Week")}</th><th>{t("Deploys")}</th><th>{t("Lead time")}</th><th>{t("Change failure rate")}</th><th>{t("Outages")}</th><th>{t("Time to recover")}</th></tr>
          </thead>
          <tbody>
            {[...data.weekly].reverse().map((w) => (
              <tr key={w.start}>
                <td>{fmtWeek(w.start)}</td>
                <td>{w.deploys}</td>
                <td>{w.deploys > 0 && w.medianLeadSec > 0 ? fmtSec(w.medianLeadSec) : "—"}</td>
                <td>{w.changeFailurePct !== undefined ? `${Math.round(w.changeFailurePct)}%` : "—"}</td>
                <td>{w.incidents}</td>
                <td>{w.meanRecoverySec !== undefined ? fmtSec(w.meanRecoverySec) : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
        </div>
      </details>
    </section>
  );
}
