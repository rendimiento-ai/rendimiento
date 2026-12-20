// The Log page: every line rendimiento's own processes wrote at INFO and
// above, in one place and newest first, for the platform's administrators.
// Filters by process, app, level, time and text; older lines come by a
// cursor; each line opens to its attributes.
import { useEffect, useRef, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import { api, timeAgo, type LogFilter, type LogLine } from "../api";
import { locale, t, tn } from "../i18n";
import { ErrorBox, usePoll } from "../components/ui";
import { Vigia } from "../components/vigia";
import { EsqTabla } from "../components/esqueleto";
import { Ficha24, Ir24, Pliegue24 } from "../cotija/Entorno24";
import { G24 } from "../cotija/Piezas24";
import { Plaza24 } from "../cotija/Plaza24";

/** The processes of a cluster, and the single one of a computer. */
const PROCESSES = ["api", "control", "worker", "agents", "traces", "all", "local"];

/** How far back the page looks. */
const RANGES: { id: string; label: string; hours: number }[] = [
  { id: "1h", label: "Last hour", hours: 1 },
  { id: "24h", label: "Last 24 hours", hours: 24 },
  { id: "7d", label: "Last 7 days", hours: 24 * 7 },
  { id: "30d", label: "Last 30 days", hours: 24 * 30 },
];

function levelBadge(l: LogLine["level"]) {
  return l === "ERROR" ? "bad" : l === "WARN" ? "warn" : "run";
}

/** Its hour; with the day too when it was not today. */
function cuando(at: string) {
  const d = new Date(at);
  const hora = d.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
  return d.toDateString() === new Date().toDateString() ? hora : `${d.toLocaleDateString(locale, { day: "numeric", month: "short" })} ${hora}`;
}

/** One line: when, level, process, app and message; it opens to its attributes. */
function Linea({ l }: { l: LogLine }) {
  const [open, setOpen] = useState(false);
  const attrs = Object.entries(l.attrs ?? {});
  const detalle = attrs.length > 0 || l.run !== undefined;
  return (
    <>
      <tr className={`registro-fila registro-${l.level.toLowerCase()}`}>
        <td title={timeAgo(l.at)}><time dateTime={l.at}>{cuando(l.at)}</time></td>
        <td><Ficha24 tono={levelBadge(l.level)} de={l.level === "INFO" ? "activity" : undefined}>{l.level}</Ficha24></td>
        <td className="mono">{l.process}</td>
        <td>{l.app ? <Link to={`/apps/${encodeURIComponent(l.app)}`}>{l.app}</Link> : <span className="muted">—</span>}</td>
        <td className="registro-mensaje">
          {detalle ? (
            <button type="button" className="registro-abrir" aria-expanded={open} onClick={() => setOpen(!open)}>
              <span aria-hidden="true">{open ? "▾" : "▸"}</span> {l.msg}
            </button>
          ) : l.msg}
        </td>
      </tr>
      {open && detalle && (
        <tr className="registro-detalle">
          <td colSpan={5}>
            <dl className="registro-attrs">
              {l.run !== undefined && (
                <div className="registro-attr"><dt className="mono">run</dt><dd className="mono">
                  {l.app ? <Link to={`/apps/${encodeURIComponent(l.app)}/runs/${l.run}`}>#{l.run}</Link> : `#${l.run}`}
                </dd></div>
              )}
              {attrs.map(([k, v]) => (
                <div key={k} className="registro-attr"><dt className="mono">{k}</dt><dd className="mono">{typeof v === "string" ? v : JSON.stringify(v)}</dd></div>
              ))}
            </dl>
          </td>
        </tr>
      )}
    </>
  );
}

/** The Log page (/registro). */
export function Registro() {
  const [proceso, setProceso] = useState("");
  const [app, setApp] = useState("");
  const [nivel, setNivel] = useState<LogFilter["nivel"]>("");
  const [rango, setRango] = useState("24h");
  const [hasta, setHasta] = useState("");
  const [q, setQ] = useState("");
  const [lines, setLines] = useState<LogLine[]>();
  const [next, setNext] = useState<string>();
  const [error, setError] = useState<unknown>();
  const { data: apps } = usePoll(api.apps, [], 0);

  const [retry, setRetry] = useState(0);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const generation = useRef(0);
  const reset = () => {
    setProceso(""); setApp(""); setNivel(""); setRango("24h"); setHasta(""); setQ("");
    setRetry(n => n + 1);
  };

  const filtro = (): LogFilter => {
    const hours = RANGES.find((r) => r.id === rango)?.hours ?? 24;
    const until = hasta ? new Date(hasta) : new Date();
    return {
      proceso, app, nivel, q: q.trim(),
      desde: new Date(until.getTime() - hours * 3600_000).toISOString().replace(/\.\d+Z$/, "Z"),
      hasta: hasta ? until.toISOString().replace(/\.\d+Z$/, "Z") : "",
    };
  };

  useEffect(() => {
    // A slow response for a previous filter must never replace the current results.
    const id = ++generation.current;
    setNext(undefined);
    setLines(undefined);
    setError(undefined);
    setLoadingOlder(false);
    const timer = setTimeout(() => {
      api.registro(filtro()).then((p) => {
        if (id !== generation.current) return;
        setLines(p.lines);
        setNext(p.next);
      }, err => { if (id === generation.current) setError(err); });
    }, 300);
    return () => { clearTimeout(timer); generation.current++; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [proceso, app, nivel, rango, hasta, q, retry]);

  const older = async () => {
    if (!next || loadingOlder) return;
    const id = generation.current;
    setLoadingOlder(true);
    setError(undefined);
    try {
      const page = await api.registro({ ...filtro(), antes: next });
      if (id !== generation.current) return;
      setLines(previous => [...(previous ?? []), ...page.lines]);
      setNext(page.next);
    } catch (err) {
      if (id === generation.current) setError(err);
    } finally {
      if (id === generation.current) setLoadingOlder(false);
    }
  };

  // The bell's link to what the lookout saw, under the lines: there once they have their room.
  const { hash } = useLocation();
  const listas = !!lines || !!error;
  useEffect(() => {
    if (hash && listas) document.getElementById(hash.slice(1))?.scrollIntoView({ block: "start" });
  }, [hash, listas]);

  // A process seen in the lines but not in the usual list (a test server) can be picked too.
  const processes = [...new Set([...PROCESSES, ...(lines ?? []).map((l) => l.process).filter(Boolean)])];

  return (
    <Plaza24 lugar="registro" linea={t("Find errors and warnings of the platform by process, app and time.")}>
      <section className="hoja-plaza24" aria-labelledby="registro-busca">
        <div className="alto-plaza24"><h2 id="registro-busca">{t("What to look for")}</h2><button type="button" className="enlace-plaza24" onClick={reset}>{t("Clear filters")}</button></div>
      <div className="registro-filtros">
        <label>{t("Process")}{" "}
          <select value={proceso} onChange={(e) => setProceso(e.target.value)}>
            <option value="">{t("Every process")}</option>
            {processes.map((p) => <option key={p} value={p}>{p}</option>)}
          </select>
        </label>
        <label>{t("App")}{" "}
          <select value={app} onChange={(e) => setApp(e.target.value)}>
            <option value="">{t("Every app")}</option>
            {apps?.map((a) => <option key={a.name} value={a.name}>{a.name}</option>)}
          </select>
        </label>
        <label>{t("Level")}{" "}
          <select value={nivel} onChange={(e) => setNivel(e.target.value as LogFilter["nivel"])}>
            <option value="">{t("Everything")}</option>
            <option value="WARN">{t("Warnings and errors")}</option>
            <option value="ERROR">{t("Errors only")}</option>
          </select>
        </label>
        <label>{t("Period")}{" "}
          <select value={rango} onChange={(e) => setRango(e.target.value)}>
            {RANGES.map((r) => <option key={r.id} value={r.id}>{t(r.label)}</option>)}
          </select>
        </label>
        <label>{t("Until")}{" "}
          <input type="datetime-local" value={hasta} onChange={(e) => setHasta(e.target.value)} />
        </label>
        <label className="registro-buscar">{t("Search the messages")}{" "}
          <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("e.g. 503, worker or /health")} />
        </label>
      </div>
      </section>
      <div className="alto-plaza24 suelto">
        <h2>{!lines ? t("Lines") : next ? t("The latest {n} lines", { n: lines.length }) : tn(lines.length, "{n} line", "{n} lines")}</h2>
        <div className="enlaces-plaza24">
          <Link className="enlace-plaza24" to="#vigia-titulo">{t("What the lookout saw")}</Link>
          <Ir24 a="/bitacora">{t("See actions in the Bitácora")}</Ir24>
        </div>
      </div>
      <ErrorBox error={error} />
      {!!error && !lines && <button type="button" className="pildora" onClick={() => setRetry(n => n + 1)}>{t("Try again")}</button>}
      {!lines && !error && <EsqTabla filas={12} columnas={5} />}
      {lines && lines.length === 0 && <div className="vacio-plaza24" role="status"><p>{t("No lines match.")}</p></div>}
      {lines && lines.length > 0 && (
        <div className="marco-plaza24">
          <table className="registro-tabla">
            <thead><tr><th>{t("When")}</th><th>{t("Level")}</th><th>{t("Process")}</th><th>{t("App")}</th><th>{t("Message")}</th></tr></thead>
            <tbody>{lines.map((l) => <Linea key={l.id} l={l} />)}</tbody>
          </table>
        </div>
      )}
      {next && <button type="button" className="pildora" disabled={loadingOlder} onClick={older}>{t("Show older lines")} <G24 de="clock" /></button>}
      <p className="callado-plaza24 pie-plaza24">{t("The platform keeps 30 days of lines.")} <Ir24 a="/problems">{t("Problems, grouped")}</Ir24></p>
      <section className="hoja-plaza24 plegada-plaza24">
        <Pliegue24 titulo={t("What is kept for 30 days?")}>
          <p>{t("Every line rendimiento's own processes (api, control, worker, agents, traces) wrote at INFO and above, in one place: a restart no longer loses them. Requests slower than a second and answers that failed (5xx) are noted with their route. Lines are kept for 30 days. Secrets are removed before a line is kept: values that look like tokens, passwords or keys, and every attribute whose name says it holds one.")}</p>
        </Pliegue24>
      </section>
      <Vigia />
    </Plaza24>
  );
}
