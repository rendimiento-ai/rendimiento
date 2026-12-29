// Encargos: work asked of agents (la Ruta nueva, A1). Each card says what was asked, of which app, how hard
// it is and what it would cost, with one main action (send it to the coding agent, leave it to your own
// agent, review what came back), «Comentar» and a «⋯» menu for the rest. A card that cannot be chosen
// says why, with what fixes it right there (its app). What is chosen goes in one go from the bar at
// the bottom. Every target is at least 44 px.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, dollars, session, timeAgo, type Cola, type Comentario, type Encargo, type EncargoDelivery, type EncargoStatus } from "../api";
import { branchURL, forjaOf, newPullURL, pullURL } from "../forja";
import { ErrorBox, usePoll } from "./ui";
import { t, tn } from "../i18n";
import { BotonRevisado } from "./aceptacion";
import { TextoConFormato } from "./texto";
import { Comentarios } from "./comentarios";
import { AtrasoLinea } from "./abiertas-tab";
import { ChoquesFila } from "./choques";
import { ColaLinea } from "./cola-integra";
import { EstimateBar } from "./boleta";
import { ElegirCategoria, InsigniaCategoria } from "./categorias";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { UsoLinea } from "./permisos";
import { PuebloVivo } from "./pueblo-vivo";
import { FaltaRepoInfra } from "./repo-infra";

export const statusLabel: Record<EncargoStatus, string> = {
  pending: "Pending", taken: "Taken", waiting: "Waiting", asking: "Asks you", delivered: "Delivered", reviewed: "Reviewed", cancelled: "Dropped",
};
export const statusClass: Record<EncargoStatus, string> = {
  pending: "", taken: "live", waiting: "warn live", asking: "warn", delivered: "warn", reviewed: "ok", cancelled: "",
};
export const eventLabel: Record<string, string> = {
  created: "created", taken: "taken", waiting: "waiting", resumed: "done waiting", delivered: "delivered",
  reviewed: "reviewed", routed: "routed", estimate: "asked to estimate it again", sent: "sent it to the coding agent", returned: "sent back", released: "let go", cancelled: "dropped",
  noted: "added to it", fixed: "ran a fix", ran: "ran a command", app: "chose its app", infra: "said it is about the infrastructure", stop: "asked the coding agent to stop",
  asked: "asked a question", answered: "answered the question", told: "told it", avance: "said how it goes",
  categoria: "changed its category", frases: "changed how to know it is done",
};

export const routeLabel = { platform: "For the platform's AI", local: "For your own agent" };

/** A difficulty's color, from green (1, cheap) to red (10, expensive), in either theme. */
export const difficultyColor = (d: number) => `color-mix(in oklab, var(--bad) ${Math.round(((d - 1) / 9) * 100)}%, var(--ok))`;

/** A difficulty in words: easy, medium, hard. */
export const difficultyWord = (d: number) => (d <= 3 ? t("Easy") : d <= 7 ? t("Medium") : t("Hard"));

/** A difficulty as a colored square with its number. */
export function Dificultad({ d, small }: { d: number; small?: boolean }) {
  return (
    <span className={`dif-cuadro${small ? " chico" : ""}`} style={{ ["--c" as string]: difficultyColor(d) }} title={t("Difficulty {d} of 10", { d })}>
      {d}<span className="sr-only"> {t("of 10")}</span>
    </span>
  );
}

/** Whether the coding agent will take it by itself: in its queue (the queue's page lists them). */
export const enFila = (e: Encargo, cola?: Cola) => !!cola?.next.some((x) => x.id === e.id);

/** What the lists that choose an app take for the infrastructure; no app has that name. */
export const INFRA = "*infra";

/** Whether an encargo says where it is done: an app, or the infrastructure. */
export const tieneLugar = (e: Encargo) => !!e.app || !!e.infra;

/** Its app's name, or that it is about the infrastructure. */
export const lugarDe = (e: Encargo) => e.app || (e.infra ? t("Infrastructure") : "");

/** Whether the person may act on it: the infrastructure's are an administrator's. */
const esSuyo = (e: Encargo) => !e.infra || session.role === "admin";

/** The option for the infrastructure in the lists that choose an app, for administrators. */
export const OpcionInfra = () => session.role === "admin" ? <option value={INFRA}>{t("Infrastructure (of no app)")}</option> : null;

/**
 * Why an encargo cannot be chosen to send to the coding agent, or "" when it can. The checkbox only
 * shows for pending ones; when it is off, this is said beside it.
 */
export function porQueNo(e: Encargo, cola?: Cola): string {
  if (e.status === "asking") return t("the coding agent asks you something");
  if (e.status !== "pending") return e.status === "taken" || e.status === "waiting" ? t("{agent} has it", { agent: e.keyName || t("an agent") }) : "";
  if (!tieneLugar(e)) return t("its app is missing");
  if (!esSuyo(e)) return t("only an administrator sends what is about the infrastructure");
  if (enFila(e, cola)) return t("it is in the queue already");
  if (!cola || cola.mode === "off") return t("the coding agent is off");
  if (e.infra && !cola.infraRepo) return t("the infrastructure has no repository yet");
  return "";
}

/** The apps of the organization, for the selects that choose one. */
export function useApps() {
  return usePoll(() => api.apps().catch(() => []), [], 0).data ?? [];
}

/** Choosing the app of an encargo asked without one, right on its card (or its line on the front page). */
export function EscogerApp({ e, onChange, compacto }: { e: Encargo; onChange: () => void; compacto?: boolean }) {
  const apps = useApps();
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const id = `app-de-${e.id}${compacto ? "-p" : ""}`;
  return (
    <div className={compacto ? "et-app compacto" : "et-falta"}>
      {!compacto && <span><strong>{t("It does not say which app it is about.")}</strong> {t("The agent works in a repository: an app's, or the infrastructure's. Without one it cannot be sent.")}</span>}
      <label htmlFor={id} className={compacto ? "sr-only" : "et-etiqueta"}>{compacto ? t("App of encargo {n}", { n: e.id }) : t("App")}</label>
      <select id={id} className="et-select" value="" {...apagado(conexion)} onChange={(ev) => {
        if (!ev.target.value) return;
        setErr(undefined);
        (ev.target.value === INFRA ? api.setEncargoInfra(e.id) : api.setEncargoApp(e.id, ev.target.value)).then(onChange, setErr);
      }}>
        <option value="">{compacto ? t("Choose its app…") : t("Choose one…")}</option>
        {!e.runId && <OpcionInfra />}
        {apps.map((a) => <option key={a.name} value={a.name}>{a.name}</option>)}
      </select>
      <ErrorBox error={err} />
    </div>
  );
}

/** What some encargos would cost: the sum of their estimates. */
export const suma = (l: Encargo[]) => dollars(l.reduce((n, e) => n + (e.estimateMicros ?? 0), 0));

/** The bar at the bottom while encargos are chosen: how many, about what they would cost, and sending them in one go. */
export function BarraMandar({ chosen, onClear, onSent }: { chosen: Encargo[]; onClear: () => void; onSent: (n: number) => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  if (!chosen.length) return null;
  const send = () => {
    setBusy(true); setErr(undefined);
    api.doEncargos(chosen.map((e) => e.id)).then((r) => { setBusy(false); onSent(r.sent); }, (x) => { setBusy(false); setErr(x); });
  };
  return (
    <div className="barra-mandar" role="region" aria-label={t("Chosen encargos")}>
      <span className="barra-mandar-texto">
        <strong>{tn(chosen.length, "{n} encargo chosen", "{n} encargos chosen")}</strong>
        <span>{t("about {cost}, at most twice that", { cost: suma(chosen) })}</span>
        <ErrorBox error={err} />
      </span>
      <button type="button" className="barra-quitar" onClick={onClear}>{t("Clear")}</button>
      <button type="button" className="barra-enviar" {...apagado(conexion, busy)} onClick={send}>
        {busy ? t("Sending…") : tn(chosen.length, "Send it", "Send the {n}")}
      </button>
    </div>
  );
}

/** A choice that waits for a yes on the page itself (never the browser's confirm()): what it does, and yes or no. */
export function Confirmar({ pregunta, si, motivo, onSi, onNo }: { pregunta: string; si: string; motivo?: string; onSi: (motivo: string) => void; onNo: () => void }) {
  const [texto, setTexto] = useState("");
  return (
    <div className="et-confirma" role="alertdialog" aria-label={pregunta}>
      <strong>{pregunta}</strong>
      {motivo && (
        <label className="field"><span>{motivo}</span>
          <textarea rows={2} value={texto} autoFocus onChange={(e) => setTexto(e.target.value)} />
        </label>
      )}
      <div className="et-acciones">
        <button type="button" className="et-boton peligro" onClick={() => onSi(texto.trim())}>{si}</button>
        <button type="button" className="et-boton" autoFocus={!motivo} onClick={onNo}>{t("No, leave it")}</button>
      </div>
    </div>
  );
}

/** The «⋯» menu: the rest of what can be done with an encargo. Escape, a tap outside or a choice closes it.
 *  It opens toward the button's left; when the button sits at the card's left edge (its row wrapped on a
 *  phone) the list is moved back inside the screen, 8 px from its edges. */
function Menu({ label, items }: { label: string; items: { label: string; onClick: () => void; peligro?: boolean }[] }) {
  const [open, setOpen] = useState(false);
  const caja = useRef<HTMLDivElement>(null);
  const lista = useRef<HTMLDivElement>(null);
  const [mover, setMover] = useState(0);
  useLayoutEffect(() => {
    if (!open) { setMover(0); return; }
    const r = lista.current?.getBoundingClientRect();
    if (!r) return;
    const ancho = document.documentElement.clientWidth;
    if (r.left < 8) setMover(8 - r.left);
    else if (r.right > ancho - 8) setMover(ancho - 8 - r.right);
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const fuera = (ev: PointerEvent) => !caja.current?.contains(ev.target as Node) && setOpen(false);
    const tecla = (ev: KeyboardEvent) => ev.key === "Escape" && setOpen(false);
    document.addEventListener("pointerdown", fuera);
    document.addEventListener("keydown", tecla);
    caja.current?.querySelector<HTMLButtonElement>("[role=menuitem]")?.focus();
    return () => { document.removeEventListener("pointerdown", fuera); document.removeEventListener("keydown", tecla); };
  }, [open]);
  if (!items.length) return null;
  return (
    <div className="et-menu" ref={caja}>
      <button type="button" className="et-boton redondo" aria-haspopup="menu" aria-expanded={open} aria-label={label} title={label} onClick={() => setOpen(!open)}>⋯</button>
      {open && (
        <div role="menu" aria-label={label} className="et-menu-lista" ref={lista} style={mover ? { transform: `translateX(${mover}px)` } : undefined}>
          {items.map((it) => (
            <button key={it.label} type="button" role="menuitem" className={it.peligro ? "peligro" : undefined} onClick={() => { setOpen(false); it.onClick(); }}>{it.label}</button>
          ))}
        </div>
      )}
    </div>
  );
}

/**
 * Where a delivered encargo's work is: its branch and its pull request, so what is not merged yet shows
 * (open, merged, closed, or none yet with the link that opens it).
 */
export function Entrega({ d }: { d: EncargoDelivery }) {
  const gitlab = forjaOf(d) === "gitlab";
  const sigla = gitlab ? "!" : "#";
  const abrir = gitlab ? t("Open the merge request") : t("Open the pull request");
  let pull: ReactNode;
  if (d.pull && d.merged) pull = <span className="et-entrega-pull integrada"><a href={pullURL(d, d.pull)} target="_blank" rel="noreferrer">{sigla}{d.pull}</a> {t("merged")}</span>;
  else if (d.pull && d.open) pull = <span className="et-entrega-pull abierta"><a href={pullURL(d, d.pull)} target="_blank" rel="noreferrer">{sigla}{d.pull}</a> {t("open, not merged yet")}</span>;
  else if (d.pull && d.known) pull = <span className="et-entrega-pull cerrada"><a href={pullURL(d, d.pull)} target="_blank" rel="noreferrer">{sigla}{d.pull}</a> {t("closed without merging")}</span>;
  else if (d.pull) pull = <span className="et-entrega-pull"><a href={pullURL(d, d.pull)} target="_blank" rel="noreferrer">{sigla}{d.pull}</a></span>;
  else if (d.known) pull = <span className="et-entrega-pull sin">{gitlab ? t("no merge request yet") : t("no pull request yet")} · <a href={newPullURL(d, d.branch)} target="_blank" rel="noreferrer">{abrir}</a></span>;
  else pull = <span className="et-entrega-pull small muted">{t("The forja did not answer: whether it has a pull request is not known.")}</span>;
  return (
    <p className="et-entrega small">
      <span className="muted">{t("Branch")}</span> <a className="mono" href={branchURL(d, d.branch)} target="_blank" rel="noreferrer">{d.branch}</a> · {pull}
    </p>
  );
}

/** What becomes of an encargo, in the hands of the person: its one main action, the «⋯» menu, sending it back or
 *  again, and the questions each asks on the page. antes and menuMas are what the place adds (Comment, History). */
export function AccionesEncargo({ e, cola, onChange, antes, menuMas = [] }: {
  e: Encargo; cola?: Cola; onChange: () => void; antes?: ReactNode; menuMas?: { label: string; onClick: () => void }[];
}) {
  const [confirma, setConfirma] = useState<"soltar" | "devolver">();
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const act = (p: Promise<unknown>) => { setErr(undefined); p.then(onChange, setErr); };
  const pending = e.status === "pending";
  const open = e.status !== "reviewed" && e.status !== "cancelled";
  const agentOn = !!cola && cola.mode !== "off";
  const delCoder = esDelCoder(e, cola);
  // Given back by an agent: what it should know, sent along with it (Reenviar).
  const reenviar = pending && !!e.givenBack && tieneLugar(e);
  // The infrastructure without its repository: only the person's own agent can do it.
  const sinRepo = !!e.infra && !cola?.infraRepo;

  // The one main action.
  let principal: ReactNode = null;
  if (e.status === "delivered") {
    principal = <BotonRevisado e={e} onChange={onChange} setErr={setErr} />;
  } else if (delCoder) {
    principal = <Link className="et-boton principal" to="/ruta?tab=agente">{t("See what it does")}</Link>;
  } else if (pending && enFila(e, cola)) {
    principal = <Link className="et-boton principal suave" to="/ruta?tab=agente">{t("See the queue")}</Link>;
  } else if (pending && (e.route === "local" || sinRepo) && tieneLugar(e) && !(e.route === "local" && e.routeChosen)) {
    principal = <button type="button" className="et-boton principal anil" {...apagado(conexion)} onClick={() => act(api.routeEncargo(e.id, "local"))}>{t("Leave it to my agent")}</button>;
  } else if (pending && tieneLugar(e) && agentOn && !sinRepo) {
    principal = <button type="button" className="et-boton principal" {...apagado(conexion)} onClick={() => act(api.doEncargos([e.id]))}>{t("Send to the agent")}</button>;
  }

  const menu: { label: string; onClick: () => void; peligro?: boolean }[] = [];
  if (open && e.status !== "delivered") menu.push({ label: t("Estimate again"), onClick: () => act(api.reestimateEncargo(e.id)) });
  if (pending) {
    menu.push(e.route === "platform"
      ? { label: t("Change to my agent"), onClick: () => act(api.routeEncargo(e.id, "local")) }
      : { label: t("Change to the platform's AI"), onClick: () => act(api.routeEncargo(e.id, "platform")) });
  }
  if (delCoder && !e.stopAsked) menu.push({ label: t("Stop the agent"), onClick: () => act(api.stopEncargo(e.id)) });
  menu.push(...menuMas);
  if (open) menu.push({ label: t("Drop it"), onClick: () => setConfirma("soltar"), peligro: true });
  // Who may only read it keeps what the place adds (its history), and nothing that the server would refuse.
  const mio = esSuyo(e);
  const mas = <Menu label={t("More for encargo {n}", { n: e.id })} items={mio ? menu : menuMas} />;
  if (!mio) return <div className="et-acciones">{antes}{mas}</div>;

  return (
    <>
      <ErrorBox error={err} />
      {confirma === "soltar" ? (
        <Confirmar pregunta={t("Drop encargo #{n}?", { n: e.id })} si={t("Drop it")} motivo={t("Why (optional): whoever reads it later knows")}
          onNo={() => setConfirma(undefined)} onSi={(m) => { setConfirma(undefined); act(api.cancelEncargo(e.id, m)); }} />
      ) : confirma === "devolver" ? (
        <DevolverForm onNo={() => setConfirma(undefined)} onSi={(c) => { setConfirma(undefined); act(api.reviewEncargo(e.id, false, c)); }} />
      ) : reenviar ? (
        <Reenviar e={e} onChange={onChange} setErr={setErr} otraVez={agentOn && !sinRepo}>{antes}{mas}</Reenviar>
      ) : (
        <div className="et-acciones">
          {principal}
          {e.status === "delivered" && <button type="button" className="et-boton" onClick={() => setConfirma("devolver")}>{t("Send back")}</button>}
          {antes}
          {mas}
        </div>
      )}
    </>
  );
}

/** Whether the platform's coding agent has it now. */
const esDelCoder = (e: Encargo, cola?: Cola) => (e.status === "taken" || e.status === "waiting") && !!cola?.now.some((x) => x.id === e.id);

/** Where an encargo's own page is. */
export const fichaDe = (id: number) => `/ruta?tab=encargos&encargo=${id}`;

/** Its box to choose it, for the coding agent; off with why when it cannot be chosen. */
export function Escoger({ e, cola, chosen, onChoose }: { e: Encargo; cola?: Cola; chosen: boolean; onChoose: (on: boolean) => void }) {
  const motivo = porQueNo(e, cola);
  return (
    <label className="et-escoger" title={motivo || t("Choose it")}>
      <input type="checkbox" checked={chosen} disabled={!!motivo} onChange={(ev) => onChoose(ev.target.checked)}
        aria-label={motivo ? t("Encargo {n} cannot be chosen: {why}", { n: e.id, why: motivo }) : t("Choose encargo {n}", { n: e.id })} />
    </label>
  );
}

/** One encargo of the list, as a card: who asked, its app and route, how hard, its one main action, comments and the «⋯» menu. */
export function EncargoCard({ e, cola, onChange, chosen, onChoose, comentarios }: {
  e: Encargo; cola?: Cola; onChange: () => void; chosen: boolean; onChoose: (on: boolean) => void; comentarios: Comentario[];
}) {
  const [historia, setHistoria] = useState(false);
  const [full, setFull] = useState<Encargo>();
  const [comentando, setComentando] = useState(false);
  const verHistoria = () => {
    if (!historia) api.encargo(e.id).then(setFull, () => undefined);
    setHistoria(!historia);
  };

  const pending = e.status === "pending";
  const open = e.status !== "reviewed" && e.status !== "cancelled";
  const motivo = porQueNo(e, cola);
  const fila = pending && enFila(e, cola);

  const conexion = useConexion();
  const quien = e.keyName ? t("{agent} has it", { agent: e.keyName }) : t("Asked by {who}", { who: e.createdBy });
  return (
    <article className={`encargo-tarjeta${chosen ? " escogido" : ""}${e.status === "delivered" ? " entregado" : ""}`} id={`encargo-${e.id}`}>
      <div className="et-cabeza">
        {pending && <Escoger e={e} cola={cola} chosen={chosen} onChoose={onChoose} />}
        <div className="et-titulo">
          <div className="et-insignias">
            {e.app ? <Link className="et-insignia app" to={`/apps/${e.app}`}>{e.app}</Link> : e.infra ? <span className="et-insignia app">{lugarDe(e)}</span> : <span className="et-insignia sin-app">{t("No app")}</span>}
            {open ? <ElegirCategoria compacto value={e.categoria} label={t("Category of encargo {n}", { n: e.id })} disabled={conexion.sin}
              onChange={(c) => api.setEncargoCategoria(e.id, c).then(onChange, onChange)} /> : <InsigniaCategoria c={e.categoria} />}
            {pending && e.route && <span className={`et-insignia ruta-${e.route}`}>{t(routeLabel[e.route])}</span>}
            {!pending && <span className={`badge ${statusClass[e.status]}`}>{t(statusLabel[e.status])}</span>}
            {fila && <span className="et-insignia fila">{t("in the queue")}</span>}
          </div>
          <strong className="et-nombre"><Link to={fichaDe(e.id)}><span className="muted">#{e.id}</span> {e.title}</Link></strong>
          {pending && motivo && tieneLugar(e) && (
            <span className="et-porque">{t("Cannot be chosen: {why}.", { why: motivo })}
              {cola?.mode === "off" && <> <Link to="/ia">{t("Turn the agent on")}</Link></>}</span>
          )}
        </div>
      </div>
      {pending && !tieneLugar(e) && <EscogerApp e={e} onChange={onChange} />}
      {pending && e.infra && esSuyo(e) && cola && !cola.infraRepo && <FaltaRepoInfra />}
      <div className="et-costo">
        {e.difficulty ? <Dificultad d={e.difficulty} /> : <span className="dif-cuadro vacio" aria-hidden="true">?</span>}
        <span className="et-costo-texto">
          <strong>{costoDe(e)}</strong>
          <span className="small muted">{quien} · {timeAgo(e.createdAt)}
            {e.route === "local" && !e.routeChosen && pending && e.difficulty ? <> · {t("over your amount: better with your agent")}</> : null}
            {e.waitingRun && e.app && <> · <Link to={`/apps/${e.app}/runs/${e.waitingRun}`}>{t("waiting on run #{n}", { n: e.waitingRun })}</Link></>}
            {e.runId && e.app && <> · <Link to={`/apps/${e.app}/runs/${e.runId}`}>{t("about run #{n}", { n: e.runId })}</Link></>}
          </span>
        </span>
      </div>
      <PorQueCuesta e={e} />
      {!!e.spentMicros && <EstimateBar estimate={e.estimateMicros ?? 0} spent={e.spentMicros} />}
      {e.result && <div className="encargo-result"><TextoConFormato text={e.result} />
        {e.links.map((l) => <div key={l}><a className="small" href={l} target="_blank" rel="noreferrer">{l}</a></div>)}</div>}
      {e.status === "delivered" && e.delivery && <Entrega d={e.delivery} />}
      {e.status === "delivered" && <PuebloVivo momento="revisar" />}
      {e.status === "delivered" && e.delivery?.choques && <ChoquesFila c={e.delivery.choques} onChange={onChange} />}
      {e.atraso && !e.delivery?.cola && !e.delivery?.choques?.main?.length && <AtrasoLinea a={e.atraso} />}
      {e.app && e.delivery?.cola && <ColaLinea app={e.app} branch="main" c={e.delivery.cola} />}
      {e.comment && pending && <p className="small"><strong>{t("Sent back:")}</strong> {e.comment}</p>}
      {e.question && <p className="small"><strong>{t("The coding agent asks:")}</strong> {e.question.question} <Link to={fichaDe(e.id)}>{t("Answer it")}</Link></p>}
      <AccionesEncargo e={e} cola={cola} onChange={onChange} menuMas={[{ label: historia ? t("Hide history") : t("History"), onClick: verHistoria }]}
        antes={(open || comentarios.length > 0) && <button type="button" className="et-boton" aria-expanded={comentando} onClick={() => setComentando(!comentando)}>{t("Comment")}</button>} />
      {(comentarios.length > 0 || comentando) && <Comentarios list={comentarios} encargoId={e.id} onChange={onChange} abierto={comentando} poner={setComentando} />}
      {historia && (
        <div className="small encargo-log">
          {full?.body && <TextoConFormato text={full.body} />}
          {full?.log?.map((l, i) => l.what.startsWith("permiso_") ? <UsoLinea key={i} l={l} /> : (
            <div key={i}><span className="muted">{new Date(l.at).toLocaleString()}</span> · {l.who} · {t(eventLabel[l.what] ?? l.what)}{l.note && ` · ${l.what === "routed" ? t(routeLabel[l.note as "platform" | "local"] ?? l.note) : l.note}`}</div>
          ))}
        </div>
      )}
    </article>
  );
}

/** How hard it is and about what it would cost, in words; or that nobody knows yet. */
export const costoDe = (e: Encargo) =>
  e.difficulty ? t("{how} · about {cost}", { how: difficultyWord(e.difficulty), cost: dollars(e.estimateMicros ?? 0) }) : e.estimateReason ? t("No estimate") : t("Estimating…");

/** Why the estimator said that, folded. */
export function PorQueCuesta({ e }: { e: Encargo }) {
  if (!e.estimateReason) return null;
  return (
    <details className="et-porque-cuesta">
      <summary>{e.difficulty ? t("Why it costs that") : t("Why there is no estimate")}</summary>
      <p>{e.estimateReason}</p>
    </details>
  );
}

/**
 * An encargo an agent gave back: what it should know when it tries again (optional, its brief and
 * encargo_leer show it), then leaving it to the person's own agent or, when otraVez, sending it to the
 * coding agent again. Both carry the note. children go after the buttons.
 */
export function Reenviar({ e, onChange, setErr, otraVez, children }: {
  e: Encargo; onChange: () => void; setErr: (x: unknown) => void; otraVez: boolean; children?: ReactNode;
}) {
  const [nota, setNota] = useState("");
  const conexion = useConexion();
  const n = nota.trim();
  return (
    <>
      <label className="field et-nota"><span>{t("What it should know when it tries again")}</span>
        <textarea rows={2} maxLength={4000} value={nota} onChange={(ev) => setNota(ev.target.value)} />
      </label>
      <div className="et-acciones">
        <button type="button" className="et-boton principal anil" {...apagado(conexion)} onClick={() => api.routeEncargo(e.id, "local", n).then(onChange, setErr)}>{t("Leave it to my agent")}</button>
        {otraVez && <button type="button" className="et-boton" {...apagado(conexion)} onClick={() => api.doEncargos([e.id], n ? { [e.id]: n } : undefined).then(onChange, setErr)}>{t("Send it again")}</button>}
        {children}
      </div>
    </>
  );
}

/** Sending a delivered encargo back: what is missing, on the page (the next agent reads it). */
export function DevolverForm({ onSi, onNo }: { onSi: (c: string) => void; onNo: () => void }) {
  const [c, setC] = useState("");
  return (
    <div className="et-confirma">
      <label className="field"><span>{t("What is missing? The next agent reads it.")}</span>
        <textarea rows={3} value={c} autoFocus onChange={(e) => setC(e.target.value)} />
      </label>
      <div className="et-acciones">
        <button type="button" className="et-boton principal" disabled={!c.trim()} onClick={() => onSi(c.trim())}>{t("Send back")}</button>
        <button type="button" className="et-boton" onClick={onNo}>{t("Cancel")}</button>
      </div>
    </div>
  );
}
