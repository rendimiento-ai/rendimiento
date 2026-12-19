import { useState } from "react";
import { NavLink } from "react-router-dom";
import { api, session, type DailyVisits, type VisitsSummary } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { EsqBloques } from "../components/esqueleto";
import { VisitorsSummary } from "../components/visits";
import { DeliveryDetails, tiles } from "../components/delivery";
import { locale, t, tn } from "../i18n";
import { azulejos, iconos } from "../cotija/Arte";
import { SeccionesApps } from "../cotija/Marco";
import { Pueblo } from "../cotija/Pueblo";
import "../cotija/numeros.css";

const colors = ["#ba3451", "#118073", "#315fa3", "#b4611c", "#834e91", "#47753b"];
const sum = (values: number[]) => values.reduce((total, n) => total + n, 0);
const fmt = (value: number) => value.toLocaleString(locale);
const date = (day: string) => new Date(day + "T12:00:00Z");
function dayName(day: string) {
  const d = date(day);
  const name = d.toLocaleDateString(locale, { weekday: "short", timeZone: "UTC" }).replace(".", "");
  return name[0].toUpperCase() + name.slice(1) + " " + d.getUTCDate();
}

function Flags({ count }: { count: number }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 330 54">
      <path d="M3 5Q165 51 327 5" stroke="currentColor" opacity=".56" strokeWidth="1.3" fill="none" />
      {Array.from({ length: count }, (_, i) => {
        const u = (i + 0.5) / 18;
        return (
          <g
            key={i}
            transform={`translate(${3 + 324 * u} ${5 + 92 * u * (1 - u)}) rotate(${(Math.atan((92 - 184 * u) / 324) * 180) / Math.PI})`}
          >
            <g className="flag" style={{ animationDelay: `-${i * 0.43}s` }}>
              <path fill={colors[i % 6]} d="M-8 0H8V16Q6 21 4 18Q0 24-4 18Q-6 21-8 16Z" />
              <path
                fill="#fff1ce"
                d={
                  "M-6 2h2v2h-2zM4 2h2v2H4zM-6 14h2v2h-2zM4 14h2v2H4z" +
                  [
                    "M0 3L2 7 6 9 2 11 0 15-2 11-6 9-2 7Z",
                    "M0 4Q6 4 3 8Q9 10 3 12Q1 18 0 13Q-4 17-3 12Q-9 10-3 8Q-5 3 0 4Z",
                    "M0 3L5 9 0 15-5 9Z M0 6L-2 9 0 12 2 9Z",
                  ][i % 3]
                }
                fillRule="evenodd"
              />
            </g>
          </g>
        );
      })}
    </svg>
  );
}

function Heading({ count }: { count: number }) {
  return (
    <>
      <div className="hero24">
        <div className="rastro24">
          {iconos.activity}
          {t("Apps")} · {t("Numbers")}
        </div>
        <h1>{t("Numbers")}</h1>
        <p>{t("Explore visits to your apps and how long changes take to reach production.")}</p>
        <Pueblo flags={count} />
      </div>
      <SeccionesApps />
      {session.operator && (
        <nav className="sub24" aria-label={t("Metrics")}>
          <NavLink to="/numeros">
            {iconos.activity}
            {t("Numbers")}
          </NavLink>
          <NavLink to="/uso">
            {iconos.users}
            {t("Usage")}
          </NavLink>
          <NavLink to="/senales">
            {iconos.network}
            {t("Señales de vida")}
          </NavLink>
        </nav>
      )}
    </>
  );
}

function Week({ data }: { data: DailyVisits }) {
  const [site, setSite] = useState("");
  const [metric, setMetric] = useState<"visits" | "pageviews">("visits");
  const [day, setDay] = useState(6);
  const app = data.apps.find((a) => a.app === site);
  const values = app?.[metric] ?? data.dates.map((_, i) => sum(data.apps.map((a) => a[metric][i])));
  const totals = data.apps.map((a) => sum(a[metric]));
  const largest = Math.max(1, ...totals);
  const maximum = Math.max(1, ...values);
  const scale = Math.max(metric === "visits" ? 28 : 65, Math.ceil(maximum / 18));
  const count = Math.ceil(values[day] / scale);
  const unit = (n: number) =>
    metric === "visits"
      ? tn(n, "{n} visit", "{n} visits", { n: fmt(n) })
      : tn(n, "{n} page view", "{n} page views", { n: fmt(n) });
  const range = new Intl.DateTimeFormat(locale, { month: "long", day: "numeric", timeZone: "UTC" }).formatRange(
    date(data.dates[0]),
    date(data.dates[6]),
  );
  return (
    <>
      <Heading count={count} />
      <section className="week24" aria-label={t("Visits")}>
        <div className="tool24">
          <div>
            <h2>{t("How many people passed through the plaza?")}</h2>
            <small>
              {range} · Umami · {data.timeZone}
            </small>
          </div>
          <select aria-label={t("App")} value={app?.app ?? ""} onChange={(e) => setSite(e.target.value)}>
            <option value="">{t("All apps")}</option>
            {data.apps.map((a) => (
              <option key={a.app} value={a.app}>
                {a.app}
              </option>
            ))}
          </select>
        </div>
        <div className="split24">
          <section className="panel24">
            <div className="tool24">
              <div>
                <small>{app?.app ?? t("All applications")}</small>
                <h2>{unit(sum(values))}</h2>
              </div>
              <div className="choose24">
                <button aria-pressed={metric === "visits"} onClick={() => setMetric("visits")}>
                  {t("Visits")}
                </button>
                <button aria-pressed={metric === "pageviews"} onClick={() => setMetric("pageviews")}>
                  {t("Page views")}
                </button>
              </div>
            </div>
            <div className="chart24">
              {values.map((n, i) => (
                <button
                  key={data.dates[i]}
                  aria-pressed={day === i}
                  onClick={() => setDay(i)}
                  aria-label={dayName(data.dates[i]) + ", " + unit(n)}
                >
                  <strong>{n > 9999 ? new Intl.NumberFormat(locale, { notation: "compact" }).format(n) : fmt(n)}</strong>
                  <i style={{ height: (n / maximum) * 75 + "%", background: colors[i % 6] }} />
                  <span>{dayName(data.dates[i])}</span>
                </button>
              ))}
            </div>
            <div className="caption24" role="status">
              <b>
                {dayName(data.dates[day])} · {unit(values[day])}
              </b>
              <Flags count={count} />
              <p>
                {tn(count, "{n} paper flag", "{n} paper flags")} ·{" "}
                {t("Each represents up to {amount}.", { amount: unit(scale) })}
              </p>
            </div>
          </section>
          <section className="panel24 compare24">
            <small>{t("Comparison · 7 days")}</small>
            <h2>{t("By app")}</h2>
            {data.apps.map((a, i) => (
              <button className="bar24" key={a.app} aria-pressed={app === a} onClick={() => setSite(a.app)}>
                <span>{a.app}</span>
                <b>{fmt(totals[i])}</b>
                <i>
                  <em style={{ width: (totals[i] / largest) * 100 + "%", background: colors[i % 6] }} />
                </i>
              </button>
            ))}
            <button className="reset24" onClick={() => setSite("")}>
              {t("Show all apps")} →
            </button>
          </section>
        </div>
      </section>
    </>
  );
}

function Delivery() {
  const { data, error, reload } = usePoll(api.delivery, [], 60000);
  if (error)
    return (
      <>
        <ErrorBox error={error} />
        <button className="n24-retry" onClick={reload}>
          {t("Try again")}
        </button>
      </>
    );
  if (!data) return <EsqBloques alturas={[170]} />;
  const labels = [t("Deploys"), t("Median time to production"), t("Changes with failures"), t("Mean recovery")];
  const c = data.current,
    before = data.previous;
  const difference = c.deploys - before.deploys;
  const notes = [
    difference === 0
      ? t("Same as the previous 30 days")
      : difference > 0
        ? t("{n} more than before", { n: difference })
        : t("{n} fewer than before", { n: -difference }),
    undefined,
    c.verified + c.failedVerify
      ? t("{n} of {total} checked", { n: c.failedVerify, total: c.verified + c.failedVerify })
      : undefined,
    c.incidents ? tn(c.incidents, "{n} resolved incident", "{n} resolved incidents") : undefined,
  ];
  return (
    <section className="delivery24">
      <h2>{t("Delivery from change to production")}</h2>
      <p>{t("All apps · Last {n} days compared with the previous {n}", { n: data.days })}</p>
      <div className="stats24">
        {tiles(data).map((tile, i) => (
          <div className="panel24" key={tile.label} title={tile.title}>
            {azulejos[i]}
            <div>
              <small>{labels[i]}</small>
              <strong>
                {i === 2 && c.verified + c.failedVerify > 0
                  ? c.changeFailurePct.toLocaleString(locale, { maximumFractionDigits: 1 }) + "%"
                  : tile.value}
              </strong>
              <small>{notes[i] ?? tile.trend.change ?? tile.note}</small>
            </div>
          </div>
        ))}
      </div>
      <details className="panel24">
        <summary>{t("See the last 12 weeks and how each metric is calculated")}</summary>
        <ul>
          {tiles(data).map((tile) => (
            <li key={tile.label}>{tile.title}</li>
          ))}
        </ul>
        <DeliveryDetails data={data} />
      </details>
    </section>
  );
}

function WithVisits({ summary }: { summary: VisitsSummary }) {
  const { data, error, reload } = usePoll(api.dailyVisits, [], 300000);
  const ready = !error && data && data.dates?.length === 7 && data.apps.length > 0;
  return (
    <>
      {ready ? <Week data={data} /> : <Heading count={0} />}
      {!!error && (
        <>
          <ErrorBox error={error} />
          <button className="n24-retry" onClick={reload}>
            {t("Try again")}
          </button>
        </>
      )}
      {!data && !error && <EsqBloques alturas={[370]} />}
      {ready ? (
        <details className="more24">
          <summary>
            {t("Visitors")} · {t("Rolling totals and previous period")}
          </summary>
          <VisitorsSummary data={summary} />
        </details>
      ) : (
        <VisitorsSummary data={summary} />
      )}
    </>
  );
}

export function Numeros() {
  const { data, error, reload } = usePoll(api.visitsSummary, [], 300000);
  const show = !error && data?.configured && data.apps.length > 0;
  return (
    <>
      <div id="visitas" data-listo={data || error ? "" : undefined}>
        {show ? <WithVisits summary={data} /> : <Heading count={0} />}
        {!!error && (
          <>
            <ErrorBox error={error} />
            <button className="n24-retry" onClick={reload}>
              {t("Try again")}
            </button>
          </>
        )}
        {!data && !error && <EsqBloques alturas={[380]} />}
        {!error &&
          !show &&
          data &&
          (data.platform ? (
            <VisitorsSummary data={data} />
          ) : (
            <section className="panel24">
              <h2>{t("Visitors")}</h2>
              <p>
                {!data.configured
                  ? t("Visitor numbers are off: rendimiento has no Umami account to read them with.")
                  : t("No visits counted yet: they show here once Umami counts your apps' addresses.")}
              </p>
            </section>
          ))}
      </div>
      {session.operator && (
        <section id="entregas" aria-label={t("Delivery")}>
          <Delivery />
        </section>
      )}
    </>
  );
}
