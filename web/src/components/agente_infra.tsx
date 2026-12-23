/**
 * The infrastructure agent on the Infrastructure page (Ruta 203): what it saw on its last look, why it matters and the
 * action it would take; what it may do (only look, ask, or also fix what is safe by itself); and what it already did,
 * with whose yes. Its rules know labels any cluster has, never a node's name.
 */
import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { infraApi, session, timeAgo, type AgenteInfra, type HallazgoInfra, type HechoInfra, type ModoInfra } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { locale, t, tn } from "../i18n";

const num = (v: unknown) => (typeof v === "number" ? v : Number(v ?? 0));
const fmt = (v: unknown) => num(v).toLocaleString(locale, { maximumFractionDigits: 1 });

/** Each kind of finding: its band's color and its drawing. */
const estilo: Record<HallazgoInfra["tipo"], { color: string; dibujo: ReactNode }> = {
  demonio: { color: "var(--anil)", dibujo: <><rect x="3" y="7" width="18" height="10" rx="1.5" /><path d="M7 7v10M11 7v10M15 7v10M6 17v3M18 17v3" /></> },
  nodo: { color: "var(--grana)", dibujo: <><rect x="5" y="5" width="14" height="14" rx="2" /><path d="M9 9l6 6M15 9l-6 6" /></> },
  disco: { color: "var(--cempasuchil)", dibujo: <><ellipse cx="12" cy="6" rx="7" ry="3" /><path d="M5 6v12c0 1.7 3.1 3 7 3s7-1.3 7-3V6M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3" /></> },
  memoria: { color: "var(--teja)", dibujo: <><rect x="3" y="7" width="18" height="10" rx="1.5" /><path d="M7 11h2M11 11h2M15 11h2M6 17v3M10 17v3M14 17v3M18 17v3" /></> },
  presion: { color: "var(--rosa)", dibujo: <><circle cx="12" cy="13" r="8" /><path d="M12 13l4-4M12 5V3" /></> },
};

function Dibujo({ children, color = "#FFFDF8" }: { children: ReactNode; color?: string }) {
  return <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{children}</svg>;
}

/** What a kind of finding is called on its band. */
function tipoNombre(tipo: HallazgoInfra["tipo"]): string {
  return { demonio: t("BuildKit"), nodo: t("Node"), disco: t("Disk"), memoria: t("Memory"), presion: t("Pressure") }[tipo];
}

/** A finding's title, in one line: also «Para usted»'s. */
export function tituloHallazgo(h: Pick<HallazgoInfra, "tipo" | "nodo" | "datos">): string {
  const d = h.datos;
  switch (h.tipo) {
    case "demonio":
      return d.razon === "CrashLoopBackOff"
        ? tn(num(d.reinicios), "The BuildKit daemon on {node} does not start: {n} restart", "The BuildKit daemon on {node} does not start: {n} restarts", { node: h.nodo })
        : t("The BuildKit daemon on {node} has not been ready for {n} min", { node: h.nodo, n: num(d.minutos) });
    case "nodo":
      return t("{node} is not ready", { node: h.nodo });
    case "disco":
      return t("{node} has {free} GB free of {total}", { node: h.nodo, free: fmt(d.libreGB), total: fmt(d.totalGB) });
    case "memoria":
      return t("{node} has its memory at {pct} %", { node: h.nodo, pct: num(d.usadaPct) });
    case "presion":
      return t("The kubelet says {node} is under pressure", { node: h.nodo });
  }
}

/** What a person can do about a disk running out of room. */
export const queHacerDisco = () => t("On the node's page, remove CI caches or clean BuildKit's; or turn on the maintenance that does it by itself.");
/** Where they do it. */
export const paginaDisco = (h: Pick<HallazgoInfra, "nodo">) => `/infraestructura/nodos/${encodeURIComponent(h.nodo)}#caches`;

/** Why it matters, in a sentence. */
export function porQue(h: HallazgoInfra): string {
  const d = h.datos;
  switch (h.tipo) {
    case "demonio":
      return t("Meanwhile builds go to the pool's other daemons, and the images it makes wait for it.");
    case "nodo":
      return t("Its pods are not running there; what can moves to other nodes after a few minutes. Check that it is on and that its kubelet runs.");
    case "disco":
      if (d.aviso !== undefined) return t("Its disk is filling up. Under 15 % free the kubelet starts deleting images, and a node «a ratos» takes no more tests with a cache.");
      return t("Under 15 % free the kubelet starts deleting images, and the builds there lose their warm cache.");
    case "memoria":
      return d.veces !== undefined
        ? t("Its CI steps take {veces} times the others': {otros} → {aqui} min per step.", { veces: fmt(d.veces), otros: fmt(d.minOtros), aqui: fmt(d.minAqui) })
        : t("When it runs out, a new step's pod is the first to go.");
    case "presion":
      return t("Under pressure it takes no new pods and may evict some.");
  }
}

/** What it saw, in detail, when there is more to say. */
function loVio(h: HallazgoInfra): string | undefined {
  const d = h.datos;
  if (h.tipo === "demonio") return d.razon ? t("It saw: the pod {pod} is {reason}.", { pod: String(d.pod), reason: String(d.razon) }) : t("It saw: the pod {pod} is not ready.", { pod: String(d.pod) });
  if (h.tipo === "presion") return t("It saw: {list}.", { list: (d.presion as string[] | undefined ?? []).join(", ") });
  if (h.tipo === "disco" && d.aviso !== undefined) return t("It saw: {pct} % free; it warns under {aviso} %. {what}", { pct: num(d.librePct), aviso: num(d.aviso), what: queHacerDisco() });
  if (h.tipo === "disco") return t("It saw: {pct} % free. Free space there: prune BuildKit's cache, or remove what is no longer used.", { pct: num(d.librePct) });
  if (h.tipo === "memoria") return t("It saw: {used} GB used of {total}.", { used: fmt(d.usadaGB), total: fmt(d.totalGB) });
  return undefined;
}

/** The action, as the button says it, and what it proposes. */
function accionNombre(h: Pick<HallazgoInfra, "accion">): string {
  return h.accion === "reiniciar-demonio" ? t("Restart it") : t("Put the label");
}
function propone(h: HallazgoInfra): ReactNode {
  if (h.accion === "reiniciar-demonio") return t("It proposes: restart its pod. It is safe: its cache stays on its volume.");
  if (h.accion === "sin-ci") return <>{t("It proposes: the label")} <code>rendimiento.ai/construye=no</code>{t(", so the CI goes elsewhere and what is there keeps its memory.")}</>;
  return null;
}

/** What it did, in words. */
export function hechoTexto(h: HechoInfra): string {
  if (h.accion === "reiniciar-demonio") return t("Restarted the BuildKit daemon {pod} on {node}.", { pod: String(h.datos.pod ?? h.objetivo ?? ""), node: h.nodo });
  return t("Labeled {node} rendimiento.ai/construye=no: the CI goes elsewhere.", { node: h.nodo });
}

const modoNombre: Record<ModoInfra, () => string> = {
  mirar: () => t("Only look"),
  pedir: () => t("Recommend and ask"),
  solo: () => t("Fix what is safe by itself"),
};

export function AgenteInfraSeccion() {
  const { data, error, setData } = usePoll(() => infraApi.ver(), [], 60000);
  const [busy, setBusy] = useState<string>();
  const [err, setErr] = useState<unknown>();
  const puede = session.operator && session.role === "admin";
  const hacer = async (k: string, f: () => Promise<AgenteInfra>) => {
    setBusy(k);
    setErr(undefined);
    try {
      setData(await f());
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(undefined);
    }
  };
  // «Para usted» links here: once the agent's part is drawn, go to it.
  const listo = !!data?.disponible;
  useEffect(() => {
    if (listo && window.location.hash === "#agente-infra") document.getElementById("agente-infra")?.scrollIntoView({ block: "start" });
  }, [listo]);
  // A platform without the agent (on a computer, or an older one) shows nothing of it.
  if (error || !data || !data.disponible) return null;
  const { ajuste, hallazgos, hechos } = data;
  return (
    <section className="stack-sm agente-infra" id="agente-infra" aria-labelledby="agente-infra-h">
      <div className="agente-infra-cabeza">
        <div className="agente-infra-titulo">
          <span className="agente-infra-sello" aria-hidden="true">
            <Dibujo><circle cx="12" cy="12" r="3" /><path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2" /></Dibujo>
          </span>
          <div>
            <h2 id="agente-infra-h" className="entorno-h2">{t("What the infrastructure agent sees")}</h2>
            <p className="small muted" style={{ margin: 0 }}>
              {t("Every hour it reads the nodes, their memory and disks, and the BuildKit daemons this installation has, and says what it would do and why.")}
              {" "}{ajuste.ultima ? t("It looked {when}.", { when: timeAgo(ajuste.ultima) }) : t("It has not looked yet.")}
            </p>
          </div>
        </div>
        <fieldset className="agente-infra-modos" disabled={!puede || !!busy}>
          <legend className="sr-only">{t("What it may do")}</legend>
          {data.modos.map((m) => (
            <label key={m} className={ajuste.modo === m ? "on" : undefined}>
              <input type="radio" name="agente-infra-modo" checked={ajuste.modo === m} onChange={() => {
                // Chosen at once; the answer confirms it (or the error says why, and the next poll puts it back).
                setData({ ...data, ajuste: { ...ajuste, modo: m } });
                void hacer("modo", () => infraApi.modo(m));
              }} />
              {modoNombre[m]()}
            </label>
          ))}
        </fieldset>
      </div>
      {ajuste.error && <p className="small muted" role="status">{t("Last time it could not read everything: {why}", { why: ajuste.error })}</p>}
      {!data.disco && <p className="small muted">{t("It does not see the disks: connect a metrics store with node-exporter (METRICS_URL).")}</p>}
      <ErrorBox error={err} />
      {hallazgos.length === 0 ? (
        <div className="necesita nada">
          <span className="agente-infra-sello verde" aria-hidden="true"><Dibujo><path d="M5 12l5 5 9-10" /></Dibujo></span>
          <span><strong>{t("It sees nothing to fix")}</strong><span className="small">{t("The nodes, their memory and disks and the BuildKit daemons look well.")}</span></span>
        </div>
      ) : (
        <div className="agente-infra-tarjetas">
          {hallazgos.map((h) => (
            <Tarjeta key={h.id} h={h} modo={ajuste.modo} puede={puede} busy={busy}
              onHacer={() => void hacer(`h${h.id}`, () => infraApi.hacer(h.id))} onNoAhora={() => void hacer(`n${h.id}`, () => infraApi.noAhora(h.id))} />
          ))}
        </div>
      )}
      {puede && (
        <div className="row small">
          <button className="pildora" disabled={!!busy} onClick={() => void hacer("mirar", () => infraApi.mirar())}>{busy === "mirar" ? t("Looking…") : t("Look now")}</button>
        </div>
      )}
      {hechos.length > 0 && (
        <div className="agente-infra-hechos">
          <h3>{t("What it already did")}</h3>
          <ul>
            {hechos.map((h) => (
              <li key={h.id} className={h.ok ? undefined : "mal"}>
                <span className="small muted">{timeAgo(h.at)}</span>
                <span>{hechoTexto(h)} {!h.ok && <span className="small">{t("It could not: {why}", { why: h.error ?? "" })}</span>}</span>
                <span className="agente-infra-por small">{h.por ? t("with {who}'s yes", { who: h.por }) : t("by itself")}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

function Tarjeta({ h, modo, puede, busy, onHacer, onNoAhora }: {
  h: HallazgoInfra; modo: ModoInfra; puede: boolean; busy?: string; onHacer: () => void; onNoAhora: () => void;
}) {
  const e = estilo[h.tipo];
  const aparte = h.noAhoraHasta && new Date(h.noAhoraHasta).getTime() > Date.now();
  const vio = loVio(h);
  let pie: ReactNode = null;
  if (h.accion) {
    if (modo === "mirar") pie = <span className="small muted">{t("It would do it, but it only looks now.")}</span>;
    else if (aparte) pie = <span className="small muted">{t("Set aside by {who} until {when}.", { who: h.noAhoraPor ?? "", when: new Date(h.noAhoraHasta!).toLocaleString(locale, { weekday: "short", hour: "2-digit", minute: "2-digit" }) })}</span>;
    else if (h.segura && modo === "solo") pie = <span className="small muted">{t("It does this by itself on its next look.")}</span>;
    if (puede && modo !== "mirar") {
      pie = (
        <>
          {pie}
          <div className="agente-infra-botones">
            <button className="btn primary pildora" disabled={!!busy} onClick={onHacer}>{busy === `h${h.id}` ? t("Doing it…") : accionNombre(h)}</button>
            {!aparte && <button className="pildora" disabled={!!busy} onClick={onNoAhora}>{t("Not now")}</button>}
          </div>
        </>
      );
    }
  }
  if (h.tipo === "disco") {
    pie = (
      <>
        {aparte && <span className="small muted">{t("Set aside by {who} until {when}.", { who: h.noAhoraPor ?? "", when: new Date(h.noAhoraHasta!).toLocaleString(locale, { weekday: "short", hour: "2-digit", minute: "2-digit" }) })}</span>}
        <div className="agente-infra-botones">
          <Link className="btn pildora" to={paginaDisco(h)}>{t("See its disk and caches")}</Link>
          {puede && !aparte && <button className="pildora" disabled={!!busy} onClick={onNoAhora}>{t("Not now")}</button>}
        </div>
      </>
    );
  }
  return (
    <article className="agente-infra-tarjeta" style={{ ["--c" as string]: e.color }}>
      <div className="agente-infra-banda">
        <span className="agente-infra-sello chico" aria-hidden="true"><Dibujo>{e.dibujo}</Dibujo></span>
        <span>{tipoNombre(h.tipo)} · {h.nodo}</span>
      </div>
      <div className="agente-infra-cuerpo">
        <strong>{tituloHallazgo(h)}</strong>
        <span className="small">{t("Why it matters:")} {porQue(h)}</span>
        {vio && <span className="agente-infra-vio small">{vio}</span>}
        {h.accion && <span className="small">{propone(h)}</span>}
        <span className="small muted">{t("Seen since {when}", { when: timeAgo(h.primera) })}</span>
        {pie}
      </div>
    </article>
  );
}
