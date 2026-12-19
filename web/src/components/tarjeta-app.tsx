// An app's card on the home page: its flower, its release and last run, its
// state, one line about what matters now, its last 24 hours hour by hour, and
// its ways in. The hours are the app's reliability checks, read once the card
// is on the screen; without them, the share of checks that passed.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api, isLibrary, timeAgo, type App, type Reliability, type RunNow } from "../api";
import { iconos } from "../cotija/Arte";
import { Icono24, Maceta24, etiquetaFlor, type Trazo } from "../cotija/Inicio24";
import { locale, t, tn } from "../i18n";
import { enQueVa, type Ayuda } from "./hoy";
import { fmtPct } from "./reliability";
import { statusText, usePoll } from "./ui";

/** An app is withered while one of its checks is in an outage, or its workloads are failing. */
export function marchita(a: App): boolean {
  return (a.down?.length ?? 0) > 0 || a.status.phase === "Error" || a.status.phase === "Degraded";
}

/** Where an app answers: its first address, the public one before the house's. */
const direccion = (a: App) => (a.status.services ?? []).map((s) => s.url ?? s.lanURL).find((u): u is string => !!u);
const mayuscula = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const sinEsquema = (url: string) => url.replace(/^https?:\/\//, "");

/** The text with what was searched marked. */
function resaltar(text: string, q: string): ReactNode {
  const s = q.trim().toLowerCase();
  const at = s ? text.toLowerCase().indexOf(s) : -1;
  if (at < 0) return text;
  return <>{text.slice(0, at)}<mark>{text.slice(at, at + s.length)}</mark>{text.slice(at + s.length)}</>;
}

/** The checks of the last 24 hours, added up by hour (the oldest first). */
function porHora(r: Reliability): { total: number; ok: number }[] {
  const desde = new Date(r.since).getTime();
  const horas = Array.from({ length: 24 }, () => ({ total: 0, ok: 0 }));
  for (const s of r.series) {
    for (const b of s.buckets) {
      const h = horas[Math.min(23, Math.max(0, Math.floor((new Date(b.at).getTime() - desde) / 3600e3)))];
      h.total += b.total;
      h.ok += b.ok;
    }
  }
  return horas;
}

function Disponibilidad({ app, uptime }: { app: string; uptime: number }) {
  const caja = useRef<HTMLDivElement>(null);
  const [vista, setVista] = useState(false);
  useEffect(() => {
    const ojo = new IntersectionObserver(([e]) => setVista(e.isIntersecting), { rootMargin: "200px" });
    if (caja.current) ojo.observe(caja.current);
    return () => ojo.disconnect();
  }, []);
  // What was read stays on the card while it is off the screen.
  const [leida, setLeida] = useState<Reliability>();
  const { data } = usePoll(() => (vista ? api.reliability(app, "24h").catch(() => undefined) : Promise.resolve(undefined)), [app, vista], 5 * 60000);
  useEffect(() => { if (data) setLeida(data); }, [data]);
  const horas = leida && leida.series.length > 0 ? porHora(leida) : undefined;
  const conFallas = horas?.filter((h) => h.ok < h.total).length ?? 0;
  const revisiones = leida?.series.reduce((n, s) => n + s.total, 0) ?? 0;
  const p95 = Math.max(0, ...(leida?.series.map((s) => s.p95Ms) ?? []));
  return (
    <div ref={caja} className="disponible24">
      <div className="titulo-disponible24" title={t("Share of successful uptime checks in the last 24 hours")}>
        <span>{t("Availability · 24 h")}</span>
        <b>{fmtPct(Math.round(uptime * 100000), 100000)}</b>
      </div>
      {horas ? (
        <div className="horas24" role="img" aria-label={conFallas
          ? tn(conFallas, "{n} of the last 24 hours had failed checks", "{n} of the last 24 hours had failed checks") : t("No failed checks in the last 24 hours")}>
          {horas.map((h, i) => <i key={i} className={h.total === 0 ? "nada" : h.ok === h.total ? undefined : h.ok * 2 < h.total ? "mal" : "regular"} />)}
        </div>
      ) : <div className="horas24 una" aria-hidden="true"><i style={{ flex: uptime }} /><i className="mal" style={{ flex: 1 - uptime }} /></div>}
      <div className="cuenta-disponible24">
        {horas && <><span>{tn(revisiones, "{n} check", "{n} checks", { n: revisiones.toLocaleString(locale) })}</span>
          {p95 > 0 && <span title={t("95% of checks were faster")}>{t("{n} ms p95", { n: Math.round(p95).toLocaleString(locale) })}</span>}</>}
      </div>
    </div>
  );
}

const deCorrida: Record<string, { tono: string; glifo: Trazo }> = {
  succeeded: { tono: "ok", glifo: "bien" }, failed: { tono: "mal", glifo: "mal" }, running: { tono: "va", glifo: "gira" }, queued: { tono: "va", glifo: "espera" },
};

/** The app's state in a word, with its color and its drawing. */
function estadoDe(a: App, ayuda?: Ayuda): { tono: string; glifo: Trazo; que: string } {
  if (marchita(a)) return { tono: "mal", glifo: "alerta", que: t("Not answering") };
  if (ayuda) return { tono: "aviso", glifo: "alerta", que: t("Attention") };
  if (isLibrary(a.spec)) return { tono: "quieta", glifo: "bien", que: t("Library") };
  if (a.status.phase === "Healthy") return { tono: "ok", glifo: "bien", que: t("Healthy") };
  if (a.status.phase === "Progressing") return { tono: "va", glifo: "gira", que: statusText("Progressing") };
  return { tono: "quieta", glifo: "espera", que: statusText(a.status.phase ?? "Pending") };
}

/** The one line about the app: its trouble, what runs, or how its last run ended. */
function fraseDe(a: App, ayuda?: Ayuda, corre?: RunNow): string {
  if (ayuda) return mayuscula(ayuda.por);
  if (corre) return enQueVa(corre);
  if (a.lastRun?.status === "failed") return t("The last run failed, on {branch}", { branch: a.lastRun.branch });
  if (isLibrary(a.spec)) return t("A library: tested on every push");
  if (!a.status.release) return t("Not live yet");
  if (a.lastRun?.status === "succeeded") return t("The last run passed");
  return a.lastRun ? t("Last run: {status}", { status: statusText(a.lastRun.status) }) : t("No runs yet");
}

export function TarjetaApp({ a, color, orden, q, ayuda, corre }: { a: App; color: number; orden: number; q: string; ayuda?: Ayuda; corre?: RunNow }) {
  const nav = useNavigate();
  const url = direccion(a);
  const flor = marchita(a) ? "marchita" : !a.status.release && !isLibrary(a.spec) ? "brote" : "viva";
  const estado = estadoDe(a, ayuda);
  const run = corre ?? a.lastRun;
  const corrida = run && (deCorrida[run.status] ?? { tono: "quieta", glifo: "espera" as Trazo });
  const servicios = a.status.services?.length ?? 0;
  const buscada = !!url && !!q.trim() && url.toLowerCase().includes(q.trim().toLowerCase());
  const solo = (e: { stopPropagation: () => void }) => e.stopPropagation();
  const pie = [a.status.release ? t("Version #{n}", { n: a.status.release }) : "", run ? t("ran {ago}", { ago: timeAgo(run.createdAt) }) : ""].filter(Boolean).join(" · ") || t("No runs yet");
  return (
    <article className="panel24 app24" style={{ animationDelay: `${Math.min(orden, 12) * 40}ms` }} onClick={() => nav(`/apps/${a.name}`)}>
      <header>
        <Maceta24 estado={flor} color={color} label={etiquetaFlor[flor]()} />
        <div>
          <h3><Link to={`/apps/${a.name}`} onClick={solo}>{resaltar(a.name, q)}</Link></h3>
          <small>{mayuscula(pie)}</small>
        </div>
        {url && <a className="abrir24" href={url} target="_blank" rel="noreferrer" onClick={solo} title={url} aria-label={t("Open {url}", { url: sinEsquema(url) })}><Icono24 de="afuera" /></a>}
      </header>
      <div className="cuerpo24">
        <div className="fichas24">
          <span className="ficha24" data-tono={estado.tono} title={a.status.message}><Icono24 de={estado.glifo} className={estado.glifo} />{estado.que}</span>
          {run && corrida && (
            <Link className="ficha24" data-tono={corrida.tono} to={`/apps/${a.name}/runs/${run.id}`} onClick={solo} title={`${run.branch} · ${run.sha.slice(0, 7)}`}
              aria-label={t("Run #{n}: {status}", { n: run.id, status: statusText(run.status) })}>
              <Icono24 de={corrida.glifo} className={corrida.glifo} />#{run.id}
            </Link>
          )}
        </div>
        <p>{buscada ? resaltar(sinEsquema(url), q) : fraseDe(a, ayuda, corre)}</p>
        {a.uptime24h !== undefined && <Disponibilidad app={a.name} uptime={a.uptime24h} />}
      </div>
      <footer>
        {servicios > 0 && <span>{iconos.server}{tn(servicios, "{n} service", "{n} services")}</span>}
        <Link className="seguir24" to={`/apps/${a.name}/runs`} onClick={solo}>{t("Runs")} <span aria-hidden="true">→</span></Link>
        <Link className="seguir24" to={`/apps/${a.name}`} onClick={solo} aria-label={t("See the summary of {app}", { app: a.name })}>{t("See summary")} <span aria-hidden="true">→</span></Link>
      </footer>
    </article>
  );
}
