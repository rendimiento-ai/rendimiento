// La Ruta's Encargos (Cotija v24): a board with a column for each state of the work, or the list with every detail and
// action on each card; a search, the app and the agent narrow either. A card of the board opens its encargo's own page
// (encargo-ficha). What is chosen goes to the coding agent in one go from the bar at the bottom.
import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, dollars, type Categoria, type Cola, type Encargo } from "../api";
import { useConexion } from "../conexion";
import { Ficha24, Pliegue24 } from "../cotija/Entorno24";
import { Busca24, G24, Segmentos24 } from "../cotija/Piezas24";
import { t, tn } from "../i18n";
import { EscribirFrases } from "./aceptacion";
import { OrdenSugerido } from "./choques";
import { doingText } from "./cola";
import { PuebloVivo } from "./pueblo-vivo";
import { ElegirCategoria, FiltroCategorias, pasaCategoria, type FiltroCategoria } from "./categorias";
import { ColaLinea } from "./cola-integra";
import { porTrabajo } from "./comentarios";
import { apagado } from "./conexion-aviso";
import { BarraMandar, difficultyColor, EncargoCard, enFila, Escoger, EscogerApp, fichaDe, INFRA, lugarDe, OpcionInfra, porQueNo, suma, tieneLugar, useApps } from "./encargos";
import { EsqTarjetas } from "./esqueleto";
import { primera } from "./texto";
import { ErrorBox, usePoll } from "./ui";

/**
 * The form to ask agents for something: what, the app (asked here: without it the coding agent cannot
 * take it, though it can be chosen later on the card) and the detail.
 */
function NuevoEncargo({ onCreated, onClose }: { onCreated: () => void; onClose: () => void }) {
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [app, setApp] = useState("");
  const [categoria, setCategoria] = useState<Categoria | "">("");
  const [frases, setFrases] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const apps = useApps();
  const conexion = useConexion();
  const later = app === "-";
  const infra = app === INFRA;
  return (
    <form className="panel-entorno24 stack nuevo-encargo" onSubmit={(ev) => {
      ev.preventDefault();
      setBusy(true); setErr(undefined);
      api.createEncargo({ title: title.trim(), body, app: later || infra ? undefined : app, infra: infra || undefined, categoria, acceptance: frases.map((f) => f.trim()).filter(Boolean) }).then(() => {
        setBusy(false); setTitle(""); setBody(""); setApp(""); setCategoria(""); setFrases([]); onCreated();
      }, (e) => { setBusy(false); setErr(e); });
    }}>
      <label className="field"><span>{t("What to do")}</span>
        <input value={title} maxLength={200} required onChange={(e) => setTitle(e.target.value)} placeholder={t("e.g. Find out why analizar-accion fails")} />
      </label>
      <label className="field"><span>{t("Which app is it about?")}</span>
        <select className="et-select" value={app} required onChange={(e) => setApp(e.target.value)}>
          <option value="">{t("Choose one…")}</option>
          {apps.map((a) => <option key={a.name} value={a.name}>{a.name}</option>)}
          <OpcionInfra />
          <option value="-">{t("I do not know yet; I choose it later")}</option>
        </select>
        {later && <span className="small muted">{t("Without its app, the coding agent cannot take it; choose it later on its card.")}</span>}
        {infra && <span className="small muted">{t("It is done in the infrastructure's repository, on a branch that nothing tests; you review it and apply it.")}</span>}
      </label>
      <label className="field"><span>{t("Detail")}</span>
        <textarea rows={3} value={body} onChange={(e) => setBody(e.target.value)} placeholder={t("What you know and where to look.")} />
        <PuebloVivo momento="pedir" />
      </label>
      <EscribirFrases value={frases} onChange={setFrases} />
      <div className="field"><span>{t("Category (optional)")}</span>
        <ElegirCategoria value={categoria} onChange={setCategoria} label={t("Category (optional)")} />
        <span className="small muted">{t("Left empty, the AI proposes one when it estimates the encargo; you can change it on its card.")}</span>
      </div>
      <ErrorBox error={err} />
      <div className="et-acciones">
        <button type="submit" className="et-boton principal" {...apagado(conexion, busy || !title.trim() || !app)}>{t("Ask agents")}</button>
        <button type="button" className="et-boton" onClick={onClose}>{t("Cancel")}</button>
      </div>
    </form>
  );
}

/**
 * What the encargos would cost with the platform's AI, folded: the open ones (all, and only the easy
 * ones), what the done ones were worth and what the coding agent spent, with the open ones by
 * difficulty from green to red.
 */
function Cifras({ list }: { list: Encargo[] }) {
  const estimated = list.filter((e) => e.difficulty && e.status !== "cancelled");
  if (!estimated.length) return null;
  const open = estimated.filter((e) => e.status !== "delivered" && e.status !== "reviewed");
  const easy = open.filter((e) => e.route === "platform");
  const done = estimated.filter((e) => e.status === "delivered" || e.status === "reviewed");
  const waiting = list.filter((e) => !e.difficulty && e.status !== "cancelled").length;
  const byDifficulty = Array.from({ length: 10 }, (_, i) => open.filter((e) => e.difficulty === i + 1));
  const spent = list.reduce((n, e) => n + (e.spentMicros ?? 0), 0);
  return (
    <section className="panel-entorno24 encargo-costos"><Pliegue24 titulo={t("What the encargos would cost with the platform's AI")}>
      <div className="encargo-cifras">
        <div><span className="cifra">{suma(open)}</span><span className="small muted">{tn(open.length, "to do the open one", "to do the {n} open ones")}</span></div>
        <div><span className="cifra">{suma(easy)}</span><span className="small muted">{tn(easy.length, "to do only the easy one (under your amount)", "to do only the {n} easy ones (under your amount)")}</span></div>
        <div><span className="cifra">{suma(done)}</span><span className="small muted">{tn(done.length, "what the done one was worth", "what the {n} done ones were worth")}</span></div>
        <div><span className="cifra">{dollars(spent)}</span><span className="small muted">{t("what the platform's coding agent spent on them; the rest was done by your own agent, paid by the month")}</span></div>
      </div>
      {open.length > 0 && (
        <div className="stack" style={{ gap: 4 }}>
          <div className="dificultad-barra" role="img" aria-label={t("Open encargos by difficulty")}>
            {byDifficulty.map((l, i) => l.length > 0 && (
              <span key={i} style={{ flexGrow: l.length, background: difficultyColor(i + 1) }} title={t("{n} of difficulty {d}", { n: l.length, d: i + 1 })}>{i + 1}</span>
            ))}
          </div>
          <div className="row between small muted"><span>{t("cheap")}</span><span>{t("expensive")}</span></div>
        </div>
      )}
      {waiting > 0 && <span className="small muted">{tn(waiting, "{n} still to estimate", "{n} still to estimate")}</span>}
    </Pliegue24></section>
  );
}

/** The apps with ready (delivered) encargos whose merges are known, each once: each gets the order to merge them. */
const appsListas = (items: Encargo[]) =>
  [...new Set(items.filter((e) => e.status === "delivered" && e.app && e.delivery?.choques).map((e) => e.app!))];

/** How many encargos a page of the list brings (the server's MaxEncargos is more). */
const PAGINA = 100;

const abiertos: { id: string; label: string; de: (e: Encargo) => boolean }[] = [
  { id: "revisar", label: "To review", de: (e) => e.status === "delivered" || e.status === "asking" },
  { id: "agentes", label: "With agents", de: (e) => e.status === "taken" || e.status === "waiting" },
  { id: "hacer", label: "To take", de: (e) => e.status === "pending" },
];
const cerrado = (e: Encargo) => e.status === "reviewed" || e.status === "cancelled";

/** An encargo's state in a word, with its drawing. */
export function EstadoEncargo({ e, cola }: { e: Encargo; cola?: Cola }) {
  if (e.status === "asking") return <Ficha24 tono="warn" de="alert">{t("Asks you")}</Ficha24>;
  if (e.status === "delivered") return <Ficha24 tono="warn" de="alert">{t("To review")}</Ficha24>;
  if (e.status === "taken") return <Ficha24 tono="run">{t("In progress")}</Ficha24>;
  if (e.status === "waiting") return <Ficha24 tono="run">{t("Waiting")}</Ficha24>;
  if (e.status === "reviewed") return <Ficha24 tono="ok">{t("Reviewed")}</Ficha24>;
  if (e.status === "cancelled") return <Ficha24 tono="wait">{t("Dropped")}</Ficha24>;
  return <Ficha24 tono="wait" de="clock">{enFila(e, cola) ? t("In line") : t("Pending")}</Ficha24>;
}

/** Where an encargo stands, in a line: what it asks, what it does, what it delivered, or what it is about. */
export function resumenDe(e: Encargo, cola?: Cola): string {
  if (e.question) return e.question.question;
  if (e.status === "taken" || e.status === "waiting") {
    const fuera = cola?.fuera?.find((w) => w.id === e.id);
    return fuera?.ultimoAvance?.note || (e.doing || e.waitingRun ? doingText(e) : primera(e.body, 140));
  }
  if (e.status === "pending" && e.comment) return t("Sent back: {why}", { why: e.comment });
  return primera(e.result || e.body, 140);
}

/** The run an encargo speaks of: the one it waits on, its branch's last one, or the one it is about. */
export const ejecucionDe = (e: Encargo, cola?: Cola) => e.waitingRun ?? cola?.fuera?.find((w) => w.id === e.id)?.ejecucion?.id ?? e.runId;

/** An encargo on the board: what it is and where it stands; the rest is on its page. */
function Tarjeta({ e, cola, chosen, onChoose, onChange }: { e: Encargo; cola?: Cola; chosen: boolean; onChoose: (on: boolean) => void; onChange: () => void }) {
  const ejecucion = ejecucionDe(e, cola);
  const choca = e.status === "delivered" && e.delivery?.choques && !e.delivery.choques.clean && (e.delivery.choques.main?.length || e.delivery.choques.con?.length);
  const resumen = resumenDe(e, cola);
  const conexion = useConexion();
  return (
    <article id={`encargo-${e.id}`} className={`tarjeta-ruta24${chosen ? " escogida" : ""}`} aria-label={`#${e.id} ${e.title}`}>
      <div className="alto-ruta24"><small>#{e.id}</small><EstadoEncargo e={e} cola={cola} /></div>
      <h3><Link to={fichaDe(e.id)}>{e.title}</Link></h3>
      {resumen && <p>{resumen}</p>}
      <ElegirCategoria compacto value={e.categoria} label={t("Category of encargo {n}", { n: e.id })} disabled={conexion.sin}
        onChange={(c) => api.setEncargoCategoria(e.id, c).then(onChange, onChange)} />
      {choca ? <p className="choca-ruta24"><G24 de="alert" />{t("It conflicts with another branch")}</p> : null}
      {e.app && e.delivery?.cola && <ColaLinea app={e.app} branch="main" c={e.delivery.cola} />}
      {tieneLugar(e) ? (
        <div className="quien-ruta24"><b>{lugarDe(e)}</b>{e.keyName || t("Nobody has it")}{ejecucion ? ` · ${t("Run #{n}", { n: ejecucion })}` : ""}</div>
      ) : <EscogerApp e={e} compacto onChange={onChange} />}
      <div className="pie-ruta24">
        {e.status === "pending" && tieneLugar(e) && <Escoger e={e} cola={cola} chosen={chosen} onChoose={onChoose} />}
        <small>{e.difficulty ? `${e.difficulty}/10 · ~${dollars(e.estimateMicros ?? 0)}` : e.estimateReason ? t("No estimate") : t("Estimating…")}</small>
        <Link className="abre-ruta24" to={fichaDe(e.id)} aria-label={t("Open encargo {n}", { n: e.id })}>{t("Open card")} <span aria-hidden="true">→</span></Link>
      </div>
    </article>
  );
}

/** What the search looks at: the number, the title and the runs. */
const halla = (e: Encargo, q: string, cola?: Cola) => {
  const x = q.trim().replace(/^#/, "").toLowerCase();
  return !x || String(e.id) === x || e.title.toLowerCase().includes(x) || [e.runId, e.waitingRun, ejecucionDe(e, cola)].some((n) => n && String(n) === x);
};

/**
 * The Encargos view: work asked of agents. A person (or an agent) asks; an agent takes it, may wait on
 * a run, and hands it over; the person reviews it or sends it back with a comment.
 */
export function Encargos({ cola, onCola }: { cola?: Cola; onCola: () => void }) {
  const [params, setParams] = useSearchParams();
  const ver = params.get("ver") === "lista" ? "lista" : "tablero";
  const [all, setAll] = useState(false);
  // The most recently changed first, a page at a time: one more is asked for, to know whether there are more.
  const [limite, setLimite] = useState(PAGINA);
  const { data, error, reload: reloadList } = usePoll(() => api.encargos(all, limite + 1, true), [all, limite], 15000);
  const mas = (data?.length ?? 0) > limite;
  const { data: comentarios, reload: reloadComentarios } = usePoll(api.comentarios, [], 15000);
  const hilos = porTrabajo(comentarios, "encargoId");
  const reload = () => { reloadList(); reloadComentarios(); onCola(); };
  const [chosen, setChosen] = useState<number[]>([]);
  const [sent, setSent] = useState<string>();
  const [pidiendo, setPidiendo] = useState(params.get("nuevo") === "1");
  const [q, setQ] = useState("");
  const [app, setApp] = useState("");
  const [agente, setAgente] = useState("");
  // By category (Ruta 277): the chips count the whole page; the board, the list and the batches show the category chosen.
  const [categoria, setCategoria] = useState<FiltroCategoria>("");
  const todos = (data ?? []).slice(0, limite);
  const unicos = (xs: (string | undefined)[]) => [...new Set(xs.filter((x): x is string => !!x))].sort();
  const list = todos.filter((e) => halla(e, q, cola) && (!app || (app === INFRA ? !!e.infra : e.app === app)) && (!agente || (agente === "-" ? !e.keyName : e.keyName === agente)) && pasaCategoria(categoria, e.categoria));
  const filtrado = list.length < todos.length;
  const chosenList = todos.filter((e) => chosen.includes(e.id));
  const choosable = list.filter((e) => e.status === "pending" && !porQueNo(e, cola));
  const easy = choosable.filter((e) => e.route === "platform");
  const hard = choosable.filter((e) => e.route !== "platform");
  const escoger = (l: Encargo[]) => setChosen([...new Set([...chosen, ...l.map((e) => e.id)])]);
  const elige = (id: number) => (on: boolean) => setChosen(on ? [...chosen, id] : chosen.filter((x) => x !== id));
  const titulos = new Map(todos.map((e) => [e.id, e.title]));
  const cerrados = list.filter(cerrado);
  const ponerVer = (v: "lista" | "tablero") => setParams(v === "lista" ? { tab: "encargos", ver: v } : { tab: "encargos" }, { replace: true });
  const ficha = (e: Encargo) => <EncargoCard key={e.id} e={e} cola={cola} onChange={reload} chosen={chosen.includes(e.id)} comentarios={hilos.get(e.id) ?? []} onChoose={elige(e.id)} />;
  const orden = (items: Encargo[]) => appsListas(items).map((x) => <OrdenSugerido key={x} app={x} titulos={titulos} />);
  return (
    <div className="vista-encargos">
      <div className="barra-ruta24">
        <h2>{t("Encargos")}</h2>
        <div>
          <button type="button" className="primary" aria-expanded={pidiendo} onClick={() => setPidiendo(!pidiendo)}>{pidiendo ? t("Close") : t("+ Ask for something")}</button>
          <Segmentos24 nombre={t("How to see them")} valor={ver} poner={ponerVer} opciones={[{ id: "tablero", texto: t("Board"), de: "tablero" }, { id: "lista", texto: t("List"), de: "lista" }]} />
        </div>
      </div>
      <details className="explica-ruta24"><summary>{t("What is an encargo?")}</summary>
        <p>{t("Work for agents. An agent connected over MCP sees the pending ones when it starts, takes one (nobody else can then), waits on its runs without asking over and over, and hands it over with what it did. You review it, or send it back with what is missing.")}</p>
      </details>
      {pidiendo && <NuevoEncargo onCreated={() => { setPidiendo(false); reload(); }} onClose={() => setPidiendo(false)} />}
      <div className="filtros-ruta24">
        <Busca24 valor={q} poner={setQ} pista={t("Number, title or run")} nombre={t("Search the encargos")} />
        <select aria-label={t("App")} value={app} onChange={(e) => setApp(e.target.value)}>
          <option value="">{t("Every app")}</option>
          {todos.some((e) => e.infra) && <option value={INFRA}>{t("Infrastructure")}</option>}
          {unicos(todos.map((e) => e.app)).map((x) => <option key={x}>{x}</option>)}
        </select>
        <select aria-label={t("Agent")} value={agente} onChange={(e) => setAgente(e.target.value)}>
          <option value="">{t("Every agent")}</option>
          <option value="-">{t("Nobody has it")}</option>
          {unicos(todos.map((e) => e.keyName)).map((x) => <option key={x}>{x}</option>)}
        </select>
      </div>
      <FiltroCategorias items={todos} value={categoria} onChange={setCategoria} />
      {sent && <p className="small" role="status">{sent}</p>}
      {cola?.mode === "off" && <p className="small muted">{t("To have the platform's AI do them, an administrator turns on the coding agent on the AI page.")} <Link to="/ia">{t("The AI page")}</Link></p>}
      {(easy.length > 0 || hard.length > 0) && (
        <div className="et-lotes" role="group" aria-label={t("Choose several")}>
          <span className="small muted">{t("Choose:")}</span>
          {easy.length > 0 && <button type="button" className="et-boton" onClick={() => escoger(easy)}>{t("the easy ones ({n} · {cost})", { n: easy.length, cost: suma(easy) })}</button>}
          {hard.length > 0 && <button type="button" className="et-boton" onClick={() => escoger(hard)}>{t("the hard ones ({n} · {cost})", { n: hard.length, cost: suma(hard) })}</button>}
        </div>
      )}
      <ErrorBox error={error} />
      {!data && !error && <EsqTarjetas />}
      {data && !list.length && (filtrado
        ? <p className="vacio-ruta24">{t("No encargo matches.")} <button type="button" className="link" onClick={() => { setQ(""); setApp(""); setAgente(""); setCategoria(""); }}>{t("Clear the filters")}</button></p>
        : <p className="vacio-ruta24">{t("No encargos. Ask agents for something above, or from a failed run.")}</p>)}
      {list.length > 0 && ver === "tablero" && (
        <div className="tablero-ruta24">
          {abiertos.map((g) => {
            const items = list.filter(g.de);
            return (
              <section key={g.id} aria-label={t(g.label)}>
                <h3>{t(g.label)} · {items.length}</h3>
                {g.id === "revisar" && orden(items)}
                {items.map((e) => <Tarjeta key={e.id} e={e} cola={cola} chosen={chosen.includes(e.id)} onChoose={elige(e.id)} onChange={reload} />)}
                {!items.length && <p className="small muted">{t("Nothing here.")}</p>}
              </section>
            );
          })}
        </div>
      )}
      {list.length > 0 && ver === "lista" && abiertos.map((g) => {
        const items = list.filter(g.de);
        if (!items.length) return null;
        return (
          <section key={g.id} className="et-grupo" aria-label={t(g.label)}>
            <h3>{t(g.label)} · {items.length}</h3>
            {g.id === "revisar" && orden(items)}
            {items.map(ficha)}
          </section>
        );
      })}
      {data && (
        <details className="panel-entorno24 cerrados-ruta24" open={all} onToggle={(e) => { if (e.target === e.currentTarget) setAll(e.currentTarget.open); }}>
          <summary>{t("Reviewed and dropped")}{all && ` · ${cerrados.length}`}</summary>
          {all && <div className="et-grupo">
            {!cerrados.length && <p className="small muted">{t("Nothing here.")}</p>}
            {cerrados.map(ficha)}
          </div>}
        </details>
      )}
      {mas && (
        <p className="et-mas">
          <span className="small muted">{t("These are the {n} that changed last.", { n: todos.length })}</span>
          <button type="button" className="et-boton" onClick={() => setLimite(limite + PAGINA)}>{t("See more encargos")}</button>
        </p>
      )}
      <Cifras list={todos} />
      <BarraMandar chosen={chosenList} onClear={() => setChosen([])} onSent={(n) => {
        setChosen([]); setSent(tn(n, "Sent {n} encargo to the coding agent.", "Sent {n} encargos to the coding agent.")); reload();
      }} />
    </div>
  );
}
