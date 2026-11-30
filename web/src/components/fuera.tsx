/**
 * What agents outside the platform work on (board 7 of the approved mock): the people's own Claude Code or Codex,
 * over MCP, beside the coding agent. Each card says who has the encargo, its branch and its last run, its last
 * avance in the agent's words, and how many it told; with no news for 30 minutes it is marked, and a collaborator
 * can ask for news (a comment) or let it go for another agent. «Its history» opens the encargo's timeline (board 8):
 * what people and the agent did, with what rendimiento noted by itself.
 */
import { useState } from "react";
import { Link } from "react-router-dom";
import { api, session, timeAgo, type EncargoLog, type EncargoTrabajo } from "../api";
import { ErrorBox } from "./ui";
import { t, tn } from "../i18n";
import { eventLabel } from "./encargos";

const robot = "M5 8h14v11H5z M12 8V4 M9 13h.01 M15 13h.01 M9 16h6";

const ejecucionNombre: Record<string, string> = {
  queued: "queued", running: "running", succeeded: "passed", failed: "failed", cancelled: "cancelled",
};

function Ejecucion({ w }: { w: EncargoTrabajo }) {
  if (!w.ejecucion || !w.app) return null;
  const r = w.ejecucion;
  return (
    <Link className={`fuera-ejec ${r.status}`} to={`/apps/${w.app}/runs/${r.id}`}>
      {t("run {n} · {state}", { n: r.id, state: t(ejecucionNombre[r.status] ?? r.status) })}
    </Link>
  );
}

/** The encargo's timeline: what happened, newest last, with the agent's avances in its words. */
function Historia({ w }: { w: EncargoTrabajo }) {
  const sucesos: (EncargoLog & { auto?: boolean })[] = [...(w.log ?? [])];
  return (
    <ol className="fuera-historia">
      {sucesos.map((l, i) => (
        <li key={i} className={l.what === "avance" ? "avance" : undefined}>
          <span className="fuera-punto" aria-hidden="true" />
          <div>
            <strong>{l.what === "avance" ? t("Avance") : t(eventLabel[l.what] ?? l.what)}</strong>{" "}
            <span className="small muted">{l.who} · {timeAgo(l.at)}</span>
            {l.note && <div>{l.note}</div>}
            {l.rama && <div className="small"><code>{l.rama}</code></div>}
          </div>
        </li>
      ))}
      {w.ejecucion && (
        <li className="auto">
          <span className="fuera-punto" aria-hidden="true" />
          <div><strong>{t("Its branch's last run")}</strong> <span className="small muted">{t("noted by rendimiento")}</span><div><Ejecucion w={w} /></div></div>
        </li>
      )}
    </ol>
  );
}

/** «No news for 42 min» (or hours, past two). */
function sinNoticiasDesde(at: string): string {
  const min = Math.max(0, Math.round((Date.now() - new Date(at).getTime()) / 60000));
  return min >= 120 ? t("No news for {n} h", { n: Math.floor(min / 60) }) : t("No news for {n} min", { n: min });
}

/** One encargo an outside agent works on. */
export function TarjetaFuera({ w, onChange }: { w: EncargoTrabajo; onChange: () => void }) {
  const [abierta, setAbierta] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const puede = session.role === "collaborator" || session.role === "admin";
  const soltar = () => {
    setBusy(true); setErr(undefined);
    api.soltarEncargo(w.id, t("No news for {time}: let go for another agent", { time: timeAgo(w.ultimaNoticia) })).then(
      () => { setBusy(false); onChange(); }, (x) => { setBusy(false); setErr(x); });
  };
  return (
    <article className={`fuera-tarjeta${w.sinNoticias ? " sin-noticias" : ""}`} id={`fuera-${w.id}`}>
      <div className="fuera-cabeza">
        <span className="fuera-quien">
          <span className="fuera-avatar"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="#FFFDF8" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={robot} /></svg></span>
          <span><strong>{w.keyName}</strong><span className="small muted">{t("an agent from outside")}</span></span>
        </span>
        <Link className="fuera-titulo" to={`/ruta?tab=encargos#encargo-${w.id}`}>#{w.id} · {w.title}</Link>
        <span className="fuera-puntos" title={tn(w.avances, "{n} avance", "{n} avances")} aria-label={tn(w.avances, "{n} avance", "{n} avances")}>
          {Array.from({ length: Math.min(w.avances, 8) }, (_, i) => <span key={i} className={i === Math.min(w.avances, 8) - 1 ? "ultimo" : undefined} />)}
        </span>
      </div>
      <div className="fuera-rama">{w.rama && <code>{w.rama}</code>} <Ejecucion w={w} /></div>
      <div className="fuera-avance">
        {w.ultimoAvance ? (
          <><span className="small muted">{timeAgo(w.ultimoAvance.at)} · {t("avance {n}", { n: w.avances })}</span><span>{w.ultimoAvance.note}</span></>
        ) : (
          <span className="muted">{t("It has not said how it goes yet.")}</span>
        )}
      </div>
      {w.sinNoticias && (
        <div className="fuera-aviso" role="status">
          <strong>{sinNoticiasDesde(w.ultimaNoticia)}</strong>
          <span>{t("No avance and no run since. If its session closed, the encargo stays taken.")}</span>
          {puede && (
            <span className="row" style={{ gap: 8 }}>
              <Link className="pildora" to={`/ruta?tab=encargos#encargo-${w.id}`}>{t("Ask it for news")}</Link>
              <button className="pildora" disabled={busy} onClick={soltar}>{t("Let it go for another")}</button>
            </span>
          )}
        </div>
      )}
      <button type="button" className="fuera-ver" aria-expanded={abierta} onClick={() => setAbierta(!abierta)}>{abierta ? t("Hide its history") : t("Its history")}</button>
      {abierta && <Historia w={w} />}
      <ErrorBox error={err} />
    </article>
  );
}

/** The section of the queue: every outside agent's work, the ones without news first. */
export function OtrosAgentes({ fuera, onChange }: { fuera: EncargoTrabajo[]; onChange: () => void }) {
  if (!fuera.length) return null;
  const orden = [...fuera].sort((a, b) => Number(b.sinNoticias) - Number(a.sinNoticias));
  return (
    <section className="cola-seccion" aria-labelledby="cola-fuera">
      <h2 id="cola-fuera">{t("Other agents at work")} <span className="muted">{fuera.length}</span></h2>
      <p className="small muted">{t("Your own agents and other people's, over MCP: each tells how it goes, and rendimiento notes its branch's runs.")}</p>
      <div className="fuera-lista">{orden.map((w) => <TarjetaFuera key={w.id} w={w} onChange={onChange} />)}</div>
    </section>
  );
}
