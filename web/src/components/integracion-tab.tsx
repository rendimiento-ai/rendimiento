// The Merging section of an app (Deliveries, encargo 183): what its branches go through before they are in the default
// branch. The last 30 days in five numbers, the trend by week, the files that conflict most, the branches that took most
// runs, and the machine's minutes by day. A number the server does not know comes as null and shows as a dash: part of
// this was not written down before, and a zero would say something else.
import { api, timeAgo, type App, type PeriodoIntegracion } from "../api";
import { locale, t, tn } from "../i18n";
import { ErrorBox, usePoll } from "./ui";
import { EsqTabla } from "./esqueleto";
import "../cotija/integracion24.css";

const dia = new Intl.DateTimeFormat(locale, { day: "numeric", month: "short" });
const num = (n: number) => n.toLocaleString(locale, { maximumFractionDigits: 1 });
/** A day of the platform's calendar (YYYY-MM-DD), whatever this device's time zone is. */
const diaDe = (d: string) => dia.format(new Date(`${d}T12:00:00`));

/** Minutes, in the unit that reads best. */
const tiempo = (min: number) =>
  min < 90 ? t("{n} min", { n: num(Math.round(min)) }) : min < 48 * 60 ? t("{n} h", { n: num(min / 60) }) : t("{n} days", { n: num(min / 1440) });

/** A count as it can be said: a dash when it is not known, «≥» when part of the period was not kept. */
export const cifra = (n: number | null, alMenos: boolean) => (n === null ? "—" : `${alMenos ? "≥ " : ""}${num(n)}`);

/** Bringing the default branch in is also «at least» when some runs are not known. */
const traer = (p: PeriodoIntegracion) => cifra(p.por_traer, p.parcial || p.sin_base > 0);

function Cifra({ que, valor, nota }: { que: string; valor: string; nota: string }) {
  return <div><dt>{que}</dt><dd>{valor}</dd><small>{valor === "—" ? t("No data yet") : nota}</small></div>;
}

export function IntegracionTab({ app }: { app: App }) {
  const { data, error } = usePoll(() => api.integracion(app.name), [app.name], 60000);
  if (error) return <ErrorBox error={error} />;
  if (!data) return <EsqTabla filas={6} columnas={5} />;
  const p = data.total;
  const main = app.defaultBranch;
  const alto = Math.max(1, ...data.dias.map((d) => (d.ramas ?? 0) + (d.principal ?? 0)));
  const hayMinutos = data.dias.some((d) => (d.ramas ?? 0) + (d.principal ?? 0) > 0);
  const m = data.metodos;
  const metodos = m && [
    [t("joined by rendimiento, where both sides only added lines"), m.lineas],
    [t("joined by rendimiento, by the files' syntax"), m.sintaxis],
    [t("by an agent"), m.agente],
    [t("resolved by a person"), m.persona],
  ] as const;
  return (
    <section className="integ24" aria-labelledby="integracion-titulo">
      <h2 id="integracion-titulo" className="sr-only">{t("Merging")}</h2>
      <p className="muted">{t("What this app's branches go through before they are in {branch}: conflicts, runs and waits, in the last 30 days and by week.", { branch: main })}</p>
      {data.semanas.some((s) => s.parcial) && (
        <div className="alert info" role="note">
          {t("Conflicts, merges and what each branch brings from {branch} are kept since {date}. What was not written down before cannot be rebuilt: «—» means there is no data, not zero, and «≥» means at least.", { branch: main, date: new Date(data.desde).toLocaleDateString(locale, { day: "numeric", month: "long", year: "numeric" }) })}
        </div>
      )}
      <dl className="integ24-cifras" aria-label={t("The last 30 days")}>
        <Cifra que={t("Branches that conflicted")} valor={cifra(p.choques, p.parcial)} nota={t("with {branch}, each counted once", { branch: main })} />
        <Cifra que={t("Branches merged")} valor={cifra(p.integradas, p.parcial)}
          nota={p.seguidas === null ? t("how many came close together is not known") : tn(p.seguidas, "{n} less than 35 min after the one before", "{n} less than 35 min after the one before")} />
        <Cifra que={t("Runs per branch merged")} valor={cifra(p.vueltas, false)} nota={t("on average")} />
        <Cifra que={t("Runs for bringing {branch} in", { branch: main })} valor={traer(p)}
          nota={p.con_traer === null ? "" : tn(p.con_traer, "in {n} branch merged", "in {n} branches merged")} />
        <Cifra que={t("From ready to {branch}", { branch: main })} valor={p.espera_min === null ? "—" : tiempo(p.espera_min)} nota={t("the median; a run only for bringing {branch} in does not start it over", { branch: main })} />
      </dl>

      <div className="card">
        <h3>{t("By week")}</h3>
        <div className="table-wrap">
          <table className="integ24-tabla">
            <thead>
              <tr>
                <th scope="col">{t("Week")}</th>
                <th scope="col" className="integ24-n">{t("Conflicted")}</th>
                <th scope="col" className="integ24-n">{t("Went in")}</th>
                <th scope="col" className="integ24-n">{t("Runs per branch")}</th>
                <th scope="col" className="integ24-n">{t("For bringing {branch} in", { branch: main })}</th>
                <th scope="col" className="integ24-n">{t("Ready to {branch}", { branch: main })}</th>
              </tr>
            </thead>
            <tbody>
              {[...data.semanas].reverse().map((s) => (
                <tr key={s.inicio}>
                  <th scope="row">{dia.formatRange(new Date(s.inicio), new Date(s.fin))}</th>
                  <td className="integ24-n">{cifra(s.choques, s.parcial)}</td>
                  <td className="integ24-n">{cifra(s.integradas, s.parcial)}</td>
                  <td className="integ24-n">{cifra(s.vueltas, false)}</td>
                  <td className="integ24-n">{traer(s)}</td>
                  <td className="integ24-n">{s.espera_min === null ? "—" : tiempo(s.espera_min)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="integ24-dos">
        <div className="card">
          <h3>{t("Files that conflict most")}</h3>
          {data.archivos.length === 0 ? (
            <p className="muted">{p.choques === null ? t("No data yet") : p.choques === 0 ? t("No branch conflicted in 30 days.") : t("Branches conflicted, but in which files is not known.")}</p>
          ) : (
            <table className="integ24-tabla">
              <thead><tr><th scope="col">{t("File")}</th><th scope="col" className="integ24-n">{t("Branches")}</th></tr></thead>
              <tbody>{data.archivos.map((a) => <tr key={a.archivo}><td><code>{a.archivo}</code></td><td className="integ24-n">{a.ramas}</td></tr>)}</tbody>
            </table>
          )}
        </div>
        <div className="card">
          <h3>{t("Branches that took most runs")}</h3>
          {data.ramas.length === 0 ? <p className="muted">{p.integradas === null ? t("No data yet") : t("No branch with runs was merged in 30 days.")}</p> : (
            <table className="integ24-tabla">
              <thead><tr><th scope="col">{t("Branch")}</th><th scope="col" className="integ24-n">{t("Runs")}</th><th scope="col" className="integ24-n">{t("For bringing {branch} in", { branch: main })}</th></tr></thead>
              <tbody>
                {data.ramas.map((r) => (
                  <tr key={r.rama + r.integrada}>
                    <td><code>{r.rama}</code><div className="small muted">{t("merged {when}", { when: timeAgo(r.integrada) })}{r.espera_min !== null && <> · {t("ready for {time}", { time: tiempo(r.espera_min) })}</>}</div></td>
                    <td className="integ24-n">{r.vueltas}</td>
                    <td className="integ24-n">{cifra(r.por_traer, false)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>

      <div className="card">
        <h3>{t("How conflicts were resolved")}</h3>
        {metodos ? (
          <ul>{metodos.map(([que, n]) => <li key={que}><strong>{n}</strong> {que}</li>)}</ul>
        ) : <p className="muted">{t("No data yet: it will show once a conflict is resolved and what resolved it is kept.")}</p>}
      </div>

      <div className="card">
        <h3>{t("Machine minutes a day")}</h3>
        {!hayMinutos ? <p className="muted">{t("No step ran in 30 days.")}</p> : (
          <>
            <div className="integ24-leyenda" aria-hidden="true">
              <span><i className="integ24-ramas" />{t("Branches")}</span>
              <span><i className="integ24-principal" />{main}</span>
              <span>{t("the tallest day: {n} min", { n: num(Math.round(alto)) })}</span>
            </div>
            <div className="integ24-dias" aria-hidden="true">
              {data.dias.map((d) => (
                <div key={d.dia} className="integ24-dia" title={d.ramas === null ? t("{day}: no data", { day: diaDe(d.dia) }) : t("{day}: {a} min on branches, {b} on {branch}", { day: diaDe(d.dia), a: num(d.ramas), b: num(d.principal ?? 0), branch: main })}>
                  {!!d.ramas && <i className="integ24-ramas" style={{ height: `${(d.ramas / alto) * 96}%` }} />}
                  {!!d.principal && <i className="integ24-principal" style={{ height: `${(d.principal / alto) * 96}%` }} />}
                </div>
              ))}
            </div>
            <div className="integ24-eje" aria-hidden="true"><span>{diaDe(data.dias[0].dia)}</span><span>{diaDe(data.dias[data.dias.length - 1].dia)}</span></div>
            <p className="small muted">{t("Each step's time from its start to its end, added up: two at once count twice.")}</p>
            <details>
              <summary>{t("Data table")}</summary>
              <div className="table-wrap">
                <table className="integ24-tabla">
                  <thead><tr><th scope="col">{t("Day")}</th><th scope="col" className="integ24-n">{t("Branches")}</th><th scope="col" className="integ24-n">{main}</th></tr></thead>
                  <tbody>{[...data.dias].reverse().map((d) => <tr key={d.dia}><th scope="row">{diaDe(d.dia)}</th><td className="integ24-n">{cifra(d.ramas, false)}</td><td className="integ24-n">{cifra(d.principal, false)}</td></tr>)}</tbody>
                </table>
              </div>
            </details>
          </>
        )}
      </div>
    </section>
  );
}
