import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { session, universeApi, type KeptTrace, type TraceSpan } from "../api";
import { ms } from "../components/maqueta";
import { Falla } from "../components/falla";
import { locale, t, tn } from "../i18n";
import { reasonLabel } from "./Universe";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { trazos } from "../components/universo-trazos";
import { azulejos } from "../cotija/Arte";
import { Encabezado24 } from "../cotija/Metricas24";
import "../cotija/universo24.css";

interface Row {
  span: TraceSpan;
  depth: number;
  offsetUs: number;
}

/** The spans in call order: each one under its parent, siblings by start. */
function rows(spans: TraceSpan[], start: number): Row[] {
  const ids = new Set(spans.map((s) => s.id));
  const children = new Map<string, TraceSpan[]>();
  const roots: TraceSpan[] = [];
  for (const s of spans) {
    if (s.parentId && ids.has(s.parentId)) {
      const list = children.get(s.parentId) ?? [];
      list.push(s);
      children.set(s.parentId, list);
    } else {
      roots.push(s); // no parent, or one that was not kept
    }
  }
  const byStart = (a: TraceSpan, b: TraceSpan) => new Date(a.startedAt).getTime() - new Date(b.startedAt).getTime();
  const out: Row[] = [];
  const walk = (s: TraceSpan, depth: number) => {
    out.push({ span: s, depth, offsetUs: (new Date(s.startedAt).getTime() - start) * 1000 });
    for (const c of (children.get(s.id) ?? []).sort(byStart)) walk(c, depth + 1);
  };
  for (const r of roots.sort(byStart)) walk(r, 0);
  return out;
}

/** The colors of the services a request goes through, in the order it reaches them: dark enough on day and light enough on night. */
const tonos = ["#a53046", "#3f80b4", "#bf7526", "#4f8f4a", "#8d69bb", "#2f8f86", "#b4567f", "#8a7a35"];

/** True when two steps of the same parent ran at the same time. */
function overlap(list: Row[]): boolean {
  const ends = new Map<string, number>();
  for (const r of [...list].sort((a, b) => a.offsetUs - b.offsetUs)) {
    const k = r.span.parentId ?? "", end = ends.get(k);
    // A millisecond of grace: the clocks of two services are never the same.
    if (end !== undefined && r.offsetUs + 1000 < end) return true;
    ends.set(k, Math.max(end ?? 0, r.offsetUs + r.span.durationUs));
  }
  return false;
}

const narrow = window.matchMedia("(max-width: 900px)");
function useNarrow() {
  const [is, set] = useState(narrow.matches);
  useEffect(() => {
    const on = () => set(narrow.matches);
    narrow.addEventListener("change", on);
    return () => narrow.removeEventListener("change", on);
  }, []);
  return is;
}

/**
 * One kept request as a waterfall: every span in call order, with a bar for
 * when it ran within the request. The picked one tells its facts, its
 * attributes and its events beside the list (under it on a phone).
 */
export function RequestPage() {
  const { id = "" } = useParams();
  const [data, setData] = useState<{ trace: KeptTrace; spans: TraceSpan[] }>();
  const [error, setError] = useState<unknown>();
  const [open, setOpen] = useState<string>();
  const [touring, setTouring] = useState(false);
  const [vuelta, setVuelta] = useState(0); // bumped to load it again after rendimiento did not answer
  const phone = useNarrow();
  const listRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    setData(undefined);
    universeApi.trace(id).then((d) => {
      setData(d);
      setOpen((d.spans.find((s) => s.error) ?? d.spans.find((s) => !s.parentId) ?? d.spans[0])?.id);
    }, setError);
  }, [id, vuelta]);
  const list = useMemo(() => (data ? rows(data.spans, new Date(data.trace.startedAt).getTime()) : []), [data]);
  const color = useMemo(() => {
    const seen = [...new Set(list.map((r) => r.span.service))];
    return (s: TraceSpan) => (s.error ? "var(--bad)" : tonos[seen.indexOf(s.service) % tonos.length]);
  }, [list]);
  // Walking the steps: each one for a moment, down to the last.
  useEffect(() => {
    if (!touring) return;
    const timer = setTimeout(() => {
      const next = list[list.findIndex((r) => r.span.id === open) + 1];
      if (!next) return setTouring(false);
      setOpen(next.span.id);
      listRef.current?.querySelector(`[data-paso="${CSS.escape(next.span.id)}"]`)?.scrollIntoView({ block: "nearest" });
    }, 1100);
    return () => clearTimeout(timer);
  }, [touring, open, list]);
  // A request that is not kept (or no longer) is a page of its own.
  if (error) return <Falla error={error} reintentar={() => { setError(undefined); setVuelta((v) => v + 1); }} />;
  const top = (
    <Encabezado24 motivo="estrellas" icon={trazos.ruta} trail={<>{t("Apps")} · {t("Universe")}</>} title={`${t("Request")} ${id.slice(0, 8)}`} flags={Math.min(5, data?.trace.services.length ?? 0)}>
      <p>{t("Follow a request from its arrival to its last step.")}</p>
    </Encabezado24>
  );
  if (!data) return <div className="universo24">{top}<Esqueleto className="u24-solicitud"><Hueso h={520} r={18} /><Hueso h={360} r={18} /></Esqueleto></div>;
  const { trace } = data;
  const total = Math.max(trace.durationUs, 1), at = list.findIndex((r) => r.span.id === open), row = list[at];
  const app = trace.service.includes("/") ? trace.service.split("/")[0] : undefined;
  const back = app ? `/universe?pueblo=${encodeURIComponent(app)}` : "/universe";
  return (
    <div className="universo24">
      {top}
      <nav className="u24-rastro u24-suelto" aria-label={t("Where you are")}>
        <Link to="/universe">{t("Universe")}</Link>{trazos.sigue}
        {app && <><Link to={back}>{trace.service.replace("/", " · ")}</Link>{trazos.sigue}</>}
        <b>{t("Its way")}</b>
      </nav>
      <div className="u24-solicitud">
        <section className="panel24" data-listo="">
          <div className="u24-fila">
            <span className={`u24-chip ${trace.error ? "bad" : trace.reason === "slow" ? "slow" : "ok"}`}>{trace.error ? trazos.alerta : trace.reason === "slow" ? trazos.reloj : trazos.bien}{t(reasonLabel[trace.reason])}</span>
            <b>{t("{d} in all", { d: ms(trace.durationUs / 1000) })}</b>
          </div>
          <h2>{trace.name}</h2>
          <p className="u24-nota">{new Date(trace.startedAt).toLocaleString(locale)} · {tn(trace.spans, "{n} span", "{n} spans")} · {tn(trace.services.length, "through {n} service", "through {n} services")}</p>
          <div className="u24-pasos" ref={listRef}>
            <div className="u24-escala" aria-hidden="true">{[0, 0.5, 1].map((f) => <small key={f}>{f ? ms((total * f) / 1000) : "0 ms"}</small>)}</div>
            {list.map(({ span: s, depth, offsetUs }) => {
              const left = Math.min((offsetUs / total) * 100, 99.4), width = Math.min(Math.max((s.durationUs / total) * 100, 0.6), 100 - Math.max(left, 0));
              return (
                <div key={s.id} data-paso={s.id}>
                  <button className="u24-paso" aria-pressed={open === s.id} onClick={() => { setTouring(false); setOpen(s.id); }}>
                    <span style={{ paddingLeft: Math.min(depth, 5) * 9 }}><b title={s.name}>{s.name}</b><small>{s.service}</small></span>
                    <span className="u24-pista"><i style={{ left: `${Math.max(left, 0)}%`, width: `${width}%`, background: color(s) }} /></span>
                    <strong>{s.error && <i className="u-bad" title={t("failed")}>{trazos.alerta}</i>}{ms(s.durationUs / 1000)}</strong>
                  </button>
                  {phone && open === s.id && <div className="u24-aqui" aria-live="polite"><Paso s={s} n={at + 1} offsetUs={offsetUs} /></div>}
                </div>
              );
            })}
          </div>
          {overlap(list) && <p className="u24-aviso">{trazos.foco}<span>{t("Some steps ran at the same time, so their durations overlap: adding them up would count that time twice.")}</span></p>}
          {list.length > 1 && (
            <button className="u24-boton claro" onClick={() => { if (!touring) setOpen(list[0].span.id); setTouring(!touring); }}>{touring ? trazos.alto : trazos.anda}{touring ? t("Stop here") : t("Walk the steps")}</button>
          )}
          <Link className="u24-liga" to={back}>{t("Back to the Universe")}</Link>
        </section>
        {!phone && row && <aside className="panel24 u24-paso-lado" aria-live="polite"><Paso s={row.span} n={at + 1} offsetUs={row.offsetUs} /></aside>}
      </div>
    </div>
  );
}

const kindLabel: Record<TraceSpan["kind"], string> = {
  server: "served a request", client: "made a call", internal: "its own moment", producer: "sent a message", consumer: "received a message",
};

/** One step: what it did, when, and all it noted. */
function Paso({ s, n, offsetUs }: { s: TraceSpan; n: number; offsetUs: number }) {
  const attrs = Object.entries(s.attributes ?? {}).sort(([a], [b]) => a.localeCompare(b));
  const base = attrs.some(([k]) => k.startsWith("db.")), start = Math.max(0, offsetUs) / 1000;
  const facts: [string, string][] = [[t("Started"), `+${ms(start)}`], [t("Duration"), ms(s.durationUs / 1000)], [t("Ended"), `+${ms(start + s.durationUs / 1000)}`]];
  return (
    <>
      <span className="u24-que">{t("Step {n}", { n })} · {s.service}</span>
      <h2>{s.name}</h2>
      <div className="u24-escena" aria-hidden="true">{azulejos[0]}{trazos.sigue}{base ? trazos.base : s.kind === "internal" ? trazos.momento : s.kind === "server" || s.kind === "consumer" ? trazos.recibe : trazos.llama}</div>
      <p>{t(kindLabel[s.kind])}</p>
      <dl className="u24-datos">
        {facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
        <div><dt>{t("Result")}</dt><dd className={s.error ? "u-bad" : ""}>{s.error ? s.statusMessage || t("failed") : t("Went well")}</dd></div>
      </dl>
      {attrs.length > 0 && (
        <details className="u24-pliegue" open={s.error}>
          <summary>{t("What it noted")} · {attrs.length}</summary>
          <dl className="u24-datos notas">{attrs.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{typeof v === "string" ? v : JSON.stringify(v)}</dd></div>)}</dl>
        </details>
      )}
      {(s.events ?? []).map((e, i) => (
        <details key={i} className="u24-pliegue" open>
          <summary>{e.name} <small>{t("at {at}", { at: ms(new Date(e.at).getTime() - new Date(s.startedAt).getTime()) })}</small></summary>
          {e.attributes && Object.entries(e.attributes).map(([k, v]) => <pre key={k}><b>{k}: </b>{typeof v === "string" ? v : JSON.stringify(v)}</pre>)}
        </details>
      ))}
      {s.service.includes("/") && session.operator && session.cluster && <Link className="u24-liga" to={`/services/${s.service}`}>{t("Open in Services")} →</Link>}
    </>
  );
}
