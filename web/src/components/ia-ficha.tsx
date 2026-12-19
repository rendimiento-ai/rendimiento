// The chosen agent on the AI page (Cotija v24): its card (what it does, how far its permission goes, its model and where
// its data goes, and the switch that pauses it) and, beside it, what its latest calls cost and what the organization spent.
import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, dollars, session, type AIProvider, type AlDiaAjustes, type IAView, type PermisoId, type PermisosView } from "../api";
import { ErrorBox } from "./ui";
import { locale, t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { permisoName } from "./permisos";
import type { Puesto } from "./ia-plaza";

/** The gateway's name of each agent of the drawers, for the model it uses (encargo 120). */
const fuenteDe: Record<string, string> = {
  coder: "agent: coder", diagnostician: "agent: diagnostician", estimator: "agent: estimator",
  "al-dia": "agent: al día", platica: "agent: conversation", vigia: "agent: lookout",
};

/** How each agent signs its calls to the gateway: those above, and the ones that follow the organization's model. */
const firmaDe: Record<string, string> = {
  ...fuenteDe, clasificador: "agent: comments", resumen: "agent: summary", traductor: "agent: translator",
  pregonero: "agent: pregonero", ayudante: "agent: helper",
};

/** The model a provider would use, as the gateway picks it. */
export function modelOf(v: IAView, p: AIProvider): string {
  if (p === "local") return v.localModel ?? "";
  if (p === "platform") return v.platformModel ?? "";
  return v.settings.model || (v.settings.kind === "openai" ? "" : "claude-haiku-5-5");
}

/** Why a provider cannot answer now ("" when it can): the gateway then falls back to the local model. */
export function blocked(v: IAView, p: AIProvider | ""): string {
  if (p === "own" && !v.keyHint) return t("your key is not set");
  if (p === "platform" && !v.platformAvailable) return t("the platform does not offer it");
  if (p === "platform" && Math.min(v.settings.allowanceMicros, v.settings.capMicros) <= 0) return t("your allowance of the platform's is $0");
  if (p === "local" && !v.localModel) return t("there is no local model");
  return "";
}

/** Whether the coding agent has the Anthropic model it needs. */
const anthropicListo = (v: IAView) => {
  const p = v.settings.provider;
  return !blocked(v, p) && (p === "platform" || (p === "own" && (v.settings.kind ?? "anthropic") === "anthropic"));
};

/** Which model this agent thinks with: the organization's, or one of its own (encargo 120). */
export function ModeloDelAgente({ id, v, onSaved }: { id: string; v: IAView; onSaved: () => void }) {
  const fuente = fuenteDe[id];
  const [busy, setBusy] = useState(false);
  if (!fuente) return null;
  const actual = v.settings.agentes?.[fuente] ?? "";
  const admin = session.role === "admin";
  return (
    <label className="field modelo24"><span>{t("This agent's model")}</span>
      <select value={actual} disabled={!admin || busy} onChange={(e) => {
        const agentes = { ...(v.settings.agentes ?? {}) } as Record<string, string>;
        if (e.target.value) agentes[fuente] = e.target.value; else delete agentes[fuente];
        setBusy(true);
        api.setIAAgentes(agentes).then(() => { setBusy(false); onSaved(); }, (err: Error) => { setBusy(false); alert(err.message); });
      }}>
        <option value="">{t("The organization's ({provider})", { provider: t(v.settings.provider === "local" ? "local" : v.settings.provider === "own" ? "your key" : "the platform's") })}</option>
        <option value="local">{t("The local model: nothing leaves this installation")}</option>
        <option value="own">{t("Your organization's key")}</option>
        <option value="platform">{t("The platform's key")}</option>
      </select>
      <span className="small muted">{t("Apps whose data does not leave always use the local model, whatever is chosen here.")}</span>
    </label>
  );
}

/** What each agent does, in a sentence or two. */
const queEs: Record<string, string> = {
  coder: "It does an encargo on a branch of the app's repository, tests it and hands it over for a person to review.",
  diagnostician: "It reads the steps that failed and their logs, and says on the run's page why it failed and what to check.",
  estimator: "It rates how hard each new encargo is and what the platform's AI would spend on it, to decide who does it.",
  "al-dia": "It reads the notes of each dependency update and says what would fail, what would change and what it would cost.",
  vigia: "Once a week it reads what the platform recorded and proposes a few findings, each with its evidence.",
  clasificador: "It reads each comment people send the team, says what it is about and drafts an answer for a person to send.",
  platica: "It talks an entry of the Ruta over with you and, when the idea is ready, proposes the encargos.",
  resumen: "It tells what happened in the day in a few lines, from what rendimiento recorded.",
  traductor: "It turns an explanation into the language of whoever reads it.",
  aprendiz: "Learns from what was delivered",
  pregonero: "It tells what is ready to merge, what goes together and which branches get in each other's way.",
  ayudante: "It answers your questions about rendimiento, with the link to where each thing is.",
};

/** Where the data of this agent's calls goes, with the model it uses now. */
function privacidad(id: string, v: IAView): string {
  if (id.startsWith("mcp:")) return t("It thinks with the model its person chose, outside rendimiento: its cost is not counted here.");
  if (id === "ayudante") return t("The local model answers first. The platform's AI, only when you ask for it.");
  if (id === "platica") return t("In each conversation you choose who answers.");
  const p = v.settings.agentes?.[fuenteDe[id]] ?? v.settings.provider;
  const why = blocked(v, p);
  if (why) return v.localModel ? t("{why}, so the local model answers for now.", { why }) : t("No model answers now: {why}.", { why });
  if (p === "local") return t("It works with {model}, inside this installation.", { model: modelOf(v, p) });
  return p === "own"
    ? t("Your provider receives what this agent reads to work ({model}), and charges it to your key.", { model: modelOf(v, p) })
    : t("The platform's provider receives what this agent reads to work ({model}); it counts toward your allowance.", { model: modelOf(v, p) });
}

/** How far its permission goes, in words: each mode with what it covers, as the drawer's table has it saved. */
function Permiso({ id, permisos, alDia }: { id: string; permisos?: PermisosView; alDia?: AlDiaAjustes }) {
  const s = permisos?.sujetos.find((x) => x.id === id);
  if (id === "al-dia") {
    return <p>{t("It only writes the report.")} {!alDia ? "" : alDia.sola
      ? t("The change starts by itself when the risk is low and it costs at most {amount}; otherwise it waits for your yes.", { amount: dollars(alDia.topeMicros) })
      : t("No change starts without your yes.")}</p>;
  }
  if (id === "pregonero") return <p>{t("It reads what the inbox already put in order. It writes; it never merges.")}</p>;
  if (id === "ayudante") return <p>{t("It answers with links and changes nothing.")}</p>;
  if (!s) return null;
  const de = (modo: string) => s.permisos.filter((p) => p.modo === modo && !(s.kind === "mcp" && p.permiso === "sandbox"))
    .map((p) => `${t(permisoName[p.permiso as PermisoId])}${p.apps.length ? ` (${p.apps.join(", ")})` : ""}`).join(" · ");
  const modos = ([["always", "On its own:"], ["ask", "Asks you first:"], ["off", "Cannot:"]] as const).filter(([m]) => de(m));
  const reglas = permisos?.reglas?.some((r) => r.activa);
  return (
    <>
      <ul className="alcance24">
        {modos.map(([m, nombre]) => <li key={m} className={m}><b>{t(nombre)}</b> {de(m)}</li>)}
      </ul>
      {reglas && <p className="nota-ia24">{t("The permission rules decide before these modes.")} <Link to="/ia?tab=reglas">{t("See the rules")}</Link></p>}
    </>
  );
}

const pausa = <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><rect x="14" y="3" width="5" height="18" rx="1" /><rect x="5" y="3" width="5" height="18" rx="1" /></svg>;
const seguir = <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M6 4.5v15l13-7.5z" /></svg>;
const palomita = <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10" /><path d="m16 9-5.5 5.5L8 12" /></svg>;
const aviso = <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7.5v5M12 16.5v.01" /></svg>;

/** Pauses an agent that has a switch, or turns it on again: the same choice as in its drawer, saved at once. */
function Pausar({ p, v, alDia, onSaved }: { p: Puesto; v: IAView; alDia?: AlDiaAjustes; onSaved: () => void }) {
  const conexion = useConexion();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const s = v.settings;
  if (!["coder", "diagnostician", "al-dia"].includes(p.id) || (p.id === "al-dia" && !alDia)) return null;
  if (session.role !== "admin") return <small>{t("Only administrators change this.")}</small>;
  const falta = p.id === "coder" && !p.on && !anthropicListo(v);
  const cambiar = () => {
    setBusy(true); setErr(undefined);
    const on = !p.on;
    const igual = { provider: s.provider, kind: s.kind ?? "anthropic", baseUrl: s.baseUrl ?? "", model: s.model ?? "", capDollars: s.capMicros / 1e6 };
    const guardar: Promise<unknown> = p.id === "al-dia" ? api.putAlDiaAjustes({ ...alDia!, encendido: on })
      : api.saveIA(p.id === "coder" ? { ...igual, codeAgent: on ? "asked" : "off" } : { ...igual, autoDiagnose: on });
    guardar.then(() => { setBusy(false); onSaved(); }, (e) => { setBusy(false); setErr(e); });
  };
  const nota: Record<string, [string, string]> = {
    coder: ["Paused, it takes no new encargos: they are for your own agent.", falta ? "It needs an Anthropic model: the platform's, or a key of your own." : "Turned on, it does only the encargos you send it."],
    diagnostician: ["Paused, it stops explaining the runs that fail.", "Turned on, it explains every run that fails."],
    "al-dia": ["Paused, it writes no new reports.", "Turned on, it writes a report on each update."],
  };
  return (
    <>
      <button type="button" className="accion24" {...apagado(conexion, busy || falta)} onClick={cambiar}>
        {busy ? t("Saving…") : p.on ? t("Pause agent") : t("Turn agent on")} {p.on ? pausa : seguir}
      </button>
      <small>{t(nota[p.id][p.on ? 0 : 1])}</small>
      <ErrorBox error={err} />
    </>
  );
}

/** The chosen agent's card. */
export function Ficha({ p, n, de, v, permisos, alDia, onSaved, onCajon }: {
  p: Puesto; n: number; de: number; v: IAView; permisos?: PermisosView; alDia?: AlDiaAjustes; onSaved: () => void; onCajon: () => void;
}) {
  const provider = v.settings.agentes?.[fuenteDe[p.id]] ?? v.settings.provider;
  const sinModelo = !p.llave && !!blocked(v, provider) && !v.localModel;
  const [tono, estado, icono]: [string, string, ReactNode] = !p.on ? ["idle", t("Paused agent"), pausa]
    : sinModelo ? ["warn", t("No model answers it"), aviso]
    : p.id === "coder" && !anthropicListo(v) ? ["warn", t("Needs an Anthropic model"), aviso]
    : ["ok", p.llave ? t("With its own key") : t("Available"), palomita];
  const ultimo = p.id === "coder" ? v.coder?.recent[0] : undefined;
  return (
    <section className="panel24 ficha-ia24" aria-labelledby="ficha24-nombre">
      <div className="kicker24">{t("Stall {n} of {total}", { n, total: de })}</div>
      <h2 id="ficha24-nombre">{p.nombre}</h2>
      <div className="estado24">
        <span className={`sello24 ${tono}`}>{icono}{estado}</span>
        {p.on && p.como && <span>{t(p.como)}</span>}
      </div>
      <p>{t(p.llave ? "A person's agent, such as Claude Code or Codex, that enters rendimiento with its own key." : queEs[p.id] ?? p.que)}</p>
      <h3>{t("How far does its permission go?")}</h3>
      <Permiso id={p.id} permisos={permisos} alDia={alDia} />
      <div className="enlaces24">
        <button type="button" id="cambiar24" className="enlace-ia24" aria-haspopup="dialog" onClick={onCajon}>{t("See its settings and permissions")} →</button>
        {ultimo && <Link className="enlace-ia24" to={`/ruta?tab=encargos#encargo-${ultimo.id}`}>{t("Encargo #{n}", { n: ultimo.id })} · {ultimo.title} →</Link>}
        {p.id === "pregonero" && <Link className="enlace-ia24" to="/integrar">{t("To merge")} →</Link>}
      </div>
      <details open>
        <summary>{t("Model and privacy")}</summary>
        <ModeloDelAgente key={p.id} id={p.id} v={v} onSaved={onSaved} />
        <p>{privacidad(p.id, v)}</p>
      </details>
      <Pausar key={p.id} p={p} v={v} alDia={alDia} onSaved={onSaved} />
    </section>
  );
}

/** What the agent's latest calls cost, and what the organization spent this month of its cap. */
export function Consumo({ p, v }: { p: Puesto; v: IAView }) {
  const firma = firmaDe[p.id];
  const suyas = firma ? v.usage.filter((u) => u.source === firma || u.source.startsWith(`${firma} (`)) : [];
  const gastado = v.spentOwnMicros + v.spentPlatformMicros;
  const tope = v.settings.capMicros;
  const pct = tope > 0 ? (gastado / tope) * 100 : 0;
  return (
    <section className="panel24 ficha-ia24 consumo24" aria-labelledby="consumo24-titulo">
      <div className="kicker24">{t("This month's use")}</div>
      <h2 id="consumo24-titulo">{t("Spending and calls")}</h2>
      <div className="cifras-ia24">
        {firma && <div><small>{t("This agent")}</small><strong>{dollars(suyas.reduce((n, u) => n + u.costMicros, 0))}</strong><small>{t("in its latest calls")}</small></div>}
        {firma && <div><small>{t("Its calls")}</small><strong>{suyas.length}</strong><small>{t("of the latest {n}", { n: v.usage.length })}</small></div>}
        <div><small>{t("Organization")}</small><strong>{dollars(gastado)}</strong><small>{t("of {total}", { total: dollars(tope) })}</small></div>
      </div>
      <progress value={Math.min(gastado, tope)} max={tope || 1} aria-label={t("What the organization spent of its cap")} />
      <p>{tope > 0
        ? t("The organization has used {pct}% of its monthly cap.", { pct: pct.toLocaleString(locale, { maximumFractionDigits: 1 }) })
        : t("The monthly cap is $0: only the local model answers.")}{" "}
        {t("Changing the model keeps the spending history.")}</p>
      <Link className="enlace-ia24" to="/ia?tab=gasto">{t("See every call")} →</Link>
    </section>
  );
}
