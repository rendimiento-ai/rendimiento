import { useEffect, useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { api, dollars, session, timeAgo, type AIProvider, type AutoEncargo, type CodeAgent, type IAAnswer, type IACapView, type IAView, type LocalProbe } from "../api";
import { ErrorBox, Switch, usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "../components/conexion-aviso";
import { VigiaIA } from "../components/vigia";
import { EsqBloques, EsqTabla } from "../components/esqueleto";
import { Boleta } from "../components/boleta";
import { ComoLeVa } from "../components/agente-cuentas";
import { TopePlatica } from "../components/platica";
import { PicadoPermisos } from "../components/permisos-dibujos";
import { DibujoIA, Plaza } from "../components/ia-plaza";
import { AlDiaTarjeta } from "../components/al-dia";
import { ReglasPermisos } from "../components/permisos-reglas";

const providerLabel: Record<AIProvider, string> = { local: "local model", own: "own key", platform: "the platform's" };
const providerName: Record<AIProvider, string> = { local: "The local model", own: "Your own key", platform: "The platform's" };
export const autoEncargoName: Record<AutoEncargo, string> = { off: "By hand", branches: "On branches", all: "On every failure" };
const autoEncargoCost: Record<AutoEncargo, string> = {
  off: "you open them with Ask an agent",
  branches: "when a branch fails; the default branch is left to you",
  all: "the default branch too",
};
const codeAgentName: Record<CodeAgent, string> = { off: "Off", asked: "Only when I send it", system: "What rendimiento opens, if cheap", auto: "Every cheap one" };
const escalateName: Record<"" | AIProvider, string> = { "": "Do not escalate", local: "Do not escalate", own: "Your own key", platform: "The platform's" };

/** The tabs of the AI page (decision 193): each one a single question. */
export type PestanaIA = "resumen" | "modelo" | "agentes" | "reglas" | "gasto" | "plataforma";
const pestanas: { id: PestanaIA; nombre: string; dibujo: string }[] = [
  { id: "resumen", nombre: "Summary", dibujo: "sol" },
  { id: "modelo", nombre: "The model", dibujo: "olla" },
  { id: "agentes", nombre: "The agents", dibujo: "telar" },
  { id: "reglas", nombre: "Permission rules", dibujo: "balanza" },
  { id: "gasto", nombre: "Spending and calls", dibujo: "peso" },
  { id: "plataforma", nombre: "Platform (operators)", dibujo: "casa" },
];

/** Where an address on the AI page leads: ?tab= and ?agente=, and the hashes other pages link to (#permisos-<id>, #al-dia). */
export function destinoIA(search: string, hash: string): { tab: PestanaIA; agente?: string } {
  const q = new URLSearchParams(search);
  const tab = q.get("tab") as PestanaIA | null;
  let agente = q.get("agente") ?? undefined;
  if (!agente && hash.startsWith("#permisos-")) agente = decodeURIComponent(hash.slice(10));
  if (!agente && hash === "#al-dia") agente = "al-dia";
  const porHash = hash === "#permisos" || !!agente;
  return { tab: tab && pestanas.some((p) => p.id === tab) ? tab : porHash ? "agentes" : "resumen", agente };
}

/**
 * The organization's AI, in tabs (decision 193): Summary (who answers, what it spent, how the agents go and what they ask
 * of you, and a box to try it), The model (who answers, new failures, the cap), The agents (a stall for each, with its
 * drawer), Spending and calls, and the platform's AI for operators. Administrators change it; collaborators try it.
 */
export function IA() {
  const { data, error, reload } = usePoll(api.ia, [], 30000);
  const location = useLocation();
  const nav = useNavigate();
  const { tab, agente } = destinoIA(location.search, location.hash);
  const ir = (to: { tab: PestanaIA; agente?: string }) => {
    const q = new URLSearchParams();
    if (to.tab !== "resumen") q.set("tab", to.tab);
    if (to.agente) q.set("agente", to.agente);
    nav({ search: q.toString() ? `?${q}` : "", hash: "" });
  };
  const visibles = pestanas.filter((p) => p.id !== "plataforma" || session.operator);
  return (
    <div className="ia-pagina">
      <PicadoPermisos />
      <h1>{t("AI")}</h1>
      <p className="sub">{t("Who answers, what the agents do and what it costs. One thing at a time.")}</p>
      <nav className="ia-pestanas" aria-label={t("Parts of the AI page")}>
        {visibles.map((p) => (
          <Link key={p.id} to={p.id === "resumen" ? "/ia" : `/ia?tab=${p.id}`} className={`ia-pestana${tab === p.id ? " on" : ""}`}
            aria-current={tab === p.id ? "page" : undefined} onClick={(e) => { e.preventDefault(); ir({ tab: p.id }); }}>
            <DibujoIA id={p.dibujo} />{t(p.nombre)}
          </Link>
        ))}
      </nav>
      <ErrorBox error={error} />
      {!data && !error && <EsqBloques alturas={[190, 420]} />}
      {data && tab === "resumen" && (
        <div className="ia-tab" key="resumen">
          <Summary v={data} />
          {/* Without a local model nothing may answer: the place to connect one comes first. */}
          {session.operator && !data.localModel && <ModeloLocal onSaved={reload} />}
          <LoQuePide v={data} onAgente={(id) => ir({ tab: "agentes", agente: id })} />
          <Try onDone={reload} />
        </div>
      )}
      {data && tab === "modelo" && (
        <div className="ia-tab card" key="modelo">
          <Settings v={data} onSaved={reload} parte="modelo" />
        </div>
      )}
      {data && tab === "agentes" && (
        <div className="ia-tab" key="agentes">
          <Plaza v={data} agente={agente} onAgente={(id) => ir({ tab: "agentes", agente: id })} onCerrar={() => ir({ tab: "agentes" })}
            cajon={(id) => <CajonDe id={id} v={data} onSaved={reload} />} />
        </div>
      )}
      {tab === "reglas" && (
        <div className="ia-tab" key="reglas">
          <ReglasPermisos />
        </div>
      )}
      {data && tab === "gasto" && (
        <div className="ia-tab" key="gasto">
          <Summary v={data} soloGasto />
          <Calls v={data} />
        </div>
      )}
      {tab === "plataforma" && session.operator && (
        <div className="ia-tab" key="plataforma">
          <Operator local={data?.localModel ? <ModeloLocal onSaved={reload} /> : null} />
          <VigiaIA />
        </div>
      )}
    </div>
  );
}

/** The gateway's name of each agent of the drawers, for the model it uses (encargo 120). */
const fuenteDe: Record<string, string> = {
  coder: "agent: coder", diagnostician: "agent: diagnostician", estimator: "agent: estimator",
  "al-dia": "agent: al día", platica: "agent: conversation", vigia: "agent: lookout",
};

/** Which model this agent thinks with: the organization's, or one of its own (encargo 120). */
function ModeloDelAgente({ id, v, onSaved }: { id: string; v: IAView; onSaved: () => void }) {
  const fuente = fuenteDe[id];
  const [busy, setBusy] = useState(false);
  if (!fuente) return null;
  const actual = v.settings.agentes?.[fuente] ?? "";
  const admin = session.role === "admin";
  return (
    <label className="field" style={{ maxWidth: 420 }}><span>{t("This agent's model")}</span>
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

/** What an agent's drawer holds besides its permissions: its own choices, where it has them. */
function CajonDe({ id, v, onSaved }: { id: string; v: IAView; onSaved: () => void }) {
  return (
    <>
      <ModeloDelAgente id={id} v={v} onSaved={onSaved} />
      <CajonPropio id={id} v={v} onSaved={onSaved} />
    </>
  );
}

function CajonPropio({ id, v, onSaved }: { id: string; v: IAView; onSaved: () => void }) {
  switch (id) {
    case "coder": return <Settings v={v} onSaved={onSaved} parte="codigo" />;
    case "diagnostician": return <Settings v={v} onSaved={onSaved} parte="diagnostico" />;
    case "estimator": return <Settings v={v} onSaved={onSaved} parte="estimador" />;
    case "al-dia": return <AlDiaTarjeta />;
    case "platica": return <TopePlatica />;
    case "vigia": return session.operator ? <VigiaIA /> : null;
    default: return null;
  }
}

/** What the agents ask of the person now: permissions and questions waiting, answered where they always are. */
function LoQuePide({ v, onAgente }: { v: IAView; onAgente: (id: string) => void }) {
  const { data } = usePoll(() => api.portada().catch(() => undefined), [], 60000);
  const permisos = data?.permisos ?? [];
  const preguntas = data?.asking ?? [];
  const codigoApagado = v.settings.codeAgent === "off";
  if (!permisos.length && !preguntas.length && !codigoApagado) return null;
  return (
    <section className="card stack ia-pide" aria-labelledby="ia-pide-titulo">
      <h2 id="ia-pide-titulo">{t("What it asks of you")}</h2>
      {permisos.length > 0 && (
        <div className="ia-pide-fila llama">
          <DibujoIA id="vela" />
          <span>{tn(permisos.length, "An agent asks for a permission", "Agents ask for {n} permissions")}</span>
          <Link className="et-boton" to="/ruta">{t("Answer")}</Link>
        </div>
      )}
      {preguntas.length > 0 && (
        <div className="ia-pide-fila">
          <DibujoIA id="telar" />
          <span>{tn(preguntas.length, "The coding agent asks you something", "The coding agent asks you {n} things")}</span>
          <Link className="et-boton" to="/ruta">{t("Answer")}</Link>
        </div>
      )}
      {codigoApagado && (
        <div className="ia-pide-fila">
          <DibujoIA id="telar" />
          <span>{t("The coding agent is off: encargos are for your own agent.")}</span>
          <button type="button" className="linkish" onClick={() => onAgente("coder")}>{t("See it")}</button>
        </div>
      )}
    </section>
  );
}

/** The model a provider would use, as the gateway picks it. */
function modelOf(v: IAView, p: AIProvider): string {
  if (p === "local") return v.localModel ?? "";
  if (p === "platform") return v.platformModel ?? "";
  return v.settings.model || (v.settings.kind === "openai" ? "" : "claude-haiku-5-5");
}

/** Why a provider cannot answer now ("" when it can): the gateway then falls back to the local model. */
function blocked(v: IAView, p: AIProvider | ""): string {
  if (p === "own" && !v.keyHint) return t("your key is not set");
  if (p === "platform" && !v.platformAvailable) return t("the platform does not offer it");
  if (p === "platform" && Math.min(v.settings.allowanceMicros, v.settings.capMicros) <= 0) return t("your allowance of the platform's is $0");
  if (p === "local" && !v.localModel) return t("there is no local model");
  return "";
}

/** How things stand now, saved: who answers, failures, and what was spent. */
function Summary({ v, soloGasto = false }: { v: IAView; soloGasto?: boolean }) {
  const s = v.settings;
  const why = blocked(v, s.provider);
  const escalate = s.autoDiagnose ? s.escalateTo : "";
  const escWhy = escalate ? blocked(v, escalate) : "";
  // Without its choice the gateway falls back to the local model; without that either, nothing answers.
  const answers: AIProvider | "" = !why ? s.provider : v.localModel ? "local" : "";
  const platformLimit = Math.min(s.capMicros, s.allowanceMicros);
  const spent = v.spentOwnMicros + v.spentPlatformMicros;
  // One notice for what is missing, said once even when both choices miss the same thing.
  const missing = [...new Set([why, escWhy].filter(Boolean))];
  return (
    <div className="card ia-summary">
      {!soloGasto && missing.length > 0 && (
        <div className="ia-alert small">
          <strong>{t("Something is missing:")}</strong>{" "}
          {v.localModel
            ? t("{why}, so the local model answers for now.", { why: missing.join("; ") })
            : t("{why}, and there is no local model to fall back on, so nothing answers: failed runs are not explained and agents cannot work.", { why: missing.join("; ") })}{" "}
          {!v.localModel && (session.operator
            ? t("Connect a local model just below, or add your own key further down.")
            : t("Add your own key below, or ask the platform's operators to connect a local model."))}{" "}
          {missing.some((m) => m === blocked(v, "platform")) && (session.operator
            ? t("Give your organization an allowance below, under the platform's AI.")
            : t("Ask the platform's operators for an allowance."))}
        </div>
      )}
      {!soloGasto && <div className="ia-fact">
        <span className="small muted">{t("Answers now")}</span>
        <strong>{answers ? t(providerName[answers]) : t("Nobody")}</strong>
        <span className="small muted">{answers
          ? `${modelOf(v, answers)} · ${t(answers === "local" ? "free" : answers === "own" ? "paid by you" : "paid by the platform")}`
          : t("no model is available")}</span>
      </div>}
      {!soloGasto && <div className="ia-fact">
        <span className="small muted">{t("Failed runs")}</span>
        <strong>{t(s.autoDiagnose ? "Explained" : "Not explained")}</strong>
        {s.autoDiagnose && (
          <span className="small muted">{escalate && !escWhy
            ? t("New ones with {who}: {n} of {limit} this month", { who: t(providerLabel[escalate]), n: v.escalations, limit: s.escalateLimit })
            : t("All with the usual model")}</span>
        )}
      </div>}
      <div className="ia-fact">
        <span className="small muted">{t("Spent this month")}</span>
        <strong>{dollars(spent)}</strong>
        {s.provider === "own" || v.spentOwnMicros > 0
          ? <Meter label={t("Your key")} used={v.spentOwnMicros} total={s.capMicros} fmt={dollars} /> : null}
        {platformLimit > 0 && <Meter label={t("The platform's")} used={v.spentPlatformMicros} total={platformLimit} fmt={dollars} />}
        {!spent && s.provider === "local" && <span className="small muted">{t("everything on the local model, free")}</span>}
      </div>
      {!soloGasto && <div className="ia-fact">
        <span className="small muted">{t("The coding agent")}</span>
        <strong>{t(codeAgentName[s.codeAgent])}</strong>
        <Link className="small" to="/ia?tab=agentes&agente=coder">{t("See the agents")}</Link>
      </div>}
      {!soloGasto && s.updatedBy && <p className="small muted ia-last">{t("Last changed by {who}, {when}.", { who: s.updatedBy, when: timeAgo(s.updatedAt) })}</p>}
    </div>
  );
}

function Meter({ label, used, total, fmt }: { label: string; used: number; total: number; fmt: (n: number) => string }) {
  const pct = total > 0 ? Math.min(100, Math.round((used / total) * 100)) : 100;
  const color = pct >= 90 ? "var(--bad)" : pct >= 75 ? "var(--warn)" : "var(--ok)";
  return (
    <div className="ia-meter">
      <div className="row between small"><span>{label}</span><span className="muted">{t("{used} of {total}", { used: fmt(used), total: fmt(total) })}</span></div>
      <div className="meter" role="meter" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label={label}>
        <div style={{ width: `${pct}%`, background: color }} />
      </div>
    </div>
  );
}

/** One choice of a group, as a card: what it is, what it costs, and whether it can be used. */
function Tile({ name, checked, disabled, onPick, title, cost, status }: {
  name: string; checked: boolean; disabled?: boolean; onPick: () => void; title: string; cost: string; status: ReactNode;
}) {
  return (
    <label className={`ia-tile${checked ? " on" : ""}${disabled ? " off" : ""}`}>
      <input type="radio" name={name} checked={checked} disabled={disabled} onChange={onPick} />
      <strong>{title}</strong>
      <span className="small muted">{cost}</span>
      <span className="small">{status}</span>
    </label>
  );
}

/** Which part of the settings a place shows: the Model tab, or an agent's drawer. One form under each, so a save
 * sends every choice as it was saved and only what this part changed differs. */
export type ParteIA = "modelo" | "diagnostico" | "estimador" | "codigo";

export function Settings({ v, onSaved, parte }: { v: IAView; onSaved: () => void; parte: ParteIA }) {
  const conexion = useConexion();
  const admin = session.role === "admin";
  const s = v.settings;
  const [provider, setProvider] = useState<AIProvider>(s.provider);
  const [kind, setKind] = useState(s.kind ?? "anthropic");
  const [baseUrl, setBaseUrl] = useState(s.baseUrl ?? "");
  const [model, setModel] = useState(s.model ?? "");
  const [cap, setCap] = useState(s.capMicros / 1e6);
  const [key, setKey] = useState("");
  const [auto, setAuto] = useState(s.autoDiagnose);
  const [escalateTo, setEscalateTo] = useState(s.escalateTo);
  const [escalateLimit, setEscalateLimit] = useState(s.escalateLimit);
  const [encargoAuto, setEncargoAuto] = useState(s.encargoAutoMicros / 1e6);
  const [codeAgent, setCodeAgent] = useState<CodeAgent>(s.codeAgent);
  const [aLaVez, setALaVez] = useState(s.codeConcurrency || 1);
  const [learn, setLearn] = useState(s.estimateLearn);
  const [autoEncargo, setAutoEncargo] = useState<AutoEncargo>(s.autoEncargo);
  const [relevo, setRelevo] = useState(s.relevo ?? true);
  const [relevoActiva, setRelevoActiva] = useState(s.relevoActivaMin ?? 30);
  const [relevoPlazo, setRelevoPlazo] = useState(s.relevoPlazoMin ?? 15);
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [err, setErr] = useState<unknown>();
  const reset = () => {
    setProvider(s.provider); setKind(s.kind ?? "anthropic"); setBaseUrl(s.baseUrl ?? "");
    setModel(s.model ?? ""); setCap(s.capMicros / 1e6); setAuto(s.autoDiagnose);
    setEscalateTo(s.escalateTo); setEscalateLimit(s.escalateLimit); setEncargoAuto(s.encargoAutoMicros / 1e6); setCodeAgent(s.codeAgent); setALaVez(s.codeConcurrency || 1); setLearn(s.estimateLearn); setAutoEncargo(s.autoEncargo); setKey("");
    setRelevo(s.relevo ?? true); setRelevoActiva(s.relevoActivaMin ?? 30); setRelevoPlazo(s.relevoPlazoMin ?? 15);
  };
  // Polling brings a new object every time: reset only when the saved settings change.
  useEffect(reset, [JSON.stringify(s)]);
  useEffect(() => {
    if (!saved) return;
    const id = setTimeout(() => setSaved(false), 4000);
    return () => clearTimeout(id);
  }, [saved]);

  // What would change, in words, before saving.
  const onOff = (b: boolean) => t(b ? "On" : "Off");
  const changes: [string, string, string][] = [];
  if (provider !== s.provider) changes.push([t("Who answers"), t(providerName[s.provider]), t(providerName[provider])]);
  if (provider === "own" && kind !== (s.kind ?? "anthropic")) changes.push([t("Provider"), s.kind ?? "anthropic", kind]);
  if (provider === "own" && baseUrl !== (s.baseUrl ?? "")) changes.push([t("Address"), s.baseUrl || "—", baseUrl || "—"]);
  if (provider === "own" && model !== (s.model ?? "")) changes.push([t("Model"), s.model || "—", model || "—"]);
  if (key) changes.push([t("Key"), v.keyHint ?? "—", t("a new one")]);
  if (auto !== s.autoDiagnose) changes.push([t("Explain failed runs"), onOff(s.autoDiagnose), onOff(auto)]);
  if (auto && escalateTo !== s.escalateTo) changes.push([t("New failures"), t(escalateName[s.escalateTo]), t(escalateName[escalateTo])]);
  if (auto && escalateTo && escalateLimit !== s.escalateLimit) changes.push([t("Times a month"), String(s.escalateLimit), String(escalateLimit)]);
  if (Math.round(encargoAuto * 1e6) !== s.encargoAutoMicros) changes.push([t("Encargos for the platform's AI"), dollars(s.encargoAutoMicros), dollars(Math.round(encargoAuto * 1e6))]);
  if (auto && autoEncargo !== s.autoEncargo) changes.push([t("Encargos for failures"), t(autoEncargoName[s.autoEncargo]), t(autoEncargoName[autoEncargo])]);
  if (codeAgent !== s.codeAgent) changes.push([t("The coding agent"), t(codeAgentName[s.codeAgent]), t(codeAgentName[codeAgent])]);
  if (aLaVez !== (s.codeConcurrency || 1)) changes.push([t("Encargos at once"), String(s.codeConcurrency || 1), String(aLaVez)]);
  if (learn !== s.estimateLearn) changes.push([t("Estimates"), t(s.estimateLearn ? "corrects the estimates" : "the fixed table"), t(learn ? "corrects the estimates" : "the fixed table")]);
  if (relevo !== (s.relevo ?? true)) changes.push([t("Unanswered comments"), onOff(s.relevo ?? true), onOff(relevo)]);
  if (relevo && relevoActiva !== (s.relevoActivaMin ?? 30)) changes.push([t("An agent is listening if it called in"), t("{n} min", { n: s.relevoActivaMin ?? 30 }), t("{n} min", { n: relevoActiva })]);
  if (relevo && relevoPlazo !== (s.relevoPlazoMin ?? 15)) changes.push([t("Time to answer"), t("{n} min", { n: s.relevoPlazoMin ?? 15 }), t("{n} min", { n: relevoPlazo })]);
  if (Math.round(cap * 1e6) !== s.capMicros) changes.push([t("Monthly cap"), dollars(s.capMicros), dollars(Math.round(cap * 1e6))]);

  const save = (extra: { removeKey?: boolean } = {}) => {
    setBusy(true); setErr(undefined);
    api.saveIA({ provider, kind, baseUrl, model, capDollars: cap, key: key || undefined, autoDiagnose: auto, escalateTo, escalateLimit, encargoAutoDollars: encargoAuto, codeAgent, codeConcurrency: aLaVez, estimateLearn: learn, autoEncargo, relevo, relevoActivaMin: relevoActiva, relevoPlazoMin: relevoPlazo, ...extra })
      .then(() => { setBusy(false); setKey(""); setSaved(true); onSaved(); }, (e) => { setBusy(false); setErr(e); });
  };
  const allowance = Math.min(s.allowanceMicros, s.capMicros);
  // The coding agent needs an Anthropic model: the platform's, or an own Anthropic key.
  const anthropic = provider === "platform" ? !blocked(v, "platform") : provider === "own" && kind === "anthropic" && !blocked(v, "own");
  const anthropicStatus = anthropic ? <span className="badge ok">{t("ready")}</span> : <span className="badge warn">{t("needs an Anthropic model (step 1)")}</span>;
  const status = (p: AIProvider) => {
    const why = blocked(v, p);
    if (why) return <span className="badge warn">{why}</span>;
    if (p === "own") return <span className="badge ok">{t("key set ({hint})", { hint: v.keyHint ?? "" })}</span>;
    return <span className="badge ok">{t("ready")}</span>;
  };

  return (
    <div className="stack ia-settings">
      {parte === "modelo" && <section className="stack">
        <h2>{t("Who answers")}</h2>
        <p className="small muted">{t("The model that answers every question: the agents, and the explanations of known failures.")}</p>
        <div className="ia-tiles">
          <Tile name="provider" title={t("The local model")} checked={provider === "local"} disabled={!admin} onPick={() => setProvider("local")}
            cost={`${v.localModel ?? "—"} · ${t("free, on the platform's own hardware")}`} status={status("local")} />
          <Tile name="provider" title={t("Your own key")} checked={provider === "own"} disabled={!admin} onPick={() => setProvider("own")}
            cost={t("Anthropic, or any OpenAI-compatible service; you pay your provider")} status={status("own")} />
          <Tile name="provider" title={t("The platform's")} checked={provider === "platform"} disabled={!admin || !v.platformAvailable} onPick={() => setProvider("platform")}
            cost={v.platformAvailable ? `${v.platformModel} · ${t("up to {allowance} a month, the allowance the platform's operators give you", { allowance: dollars(allowance) })}` : t("not offered on this platform")}
            status={status("platform")} />
        </div>
        {provider === "own" && (
          <div className="form-grid">
            <label className="field"><span>{t("Provider")}</span>
              <select disabled={!admin} value={kind} onChange={(e) => setKind(e.target.value as "anthropic" | "openai")}>
                <option value="anthropic">Anthropic</option>
                <option value="openai">{t("OpenAI-compatible")}</option>
              </select>
            </label>
            {kind === "openai" && (
              <label className="field"><span>{t("Address")}</span>
                <input disabled={!admin} value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.openai.com/v1" />
              </label>
            )}
            <label className="field"><span>{t("Model")}</span>
              <input disabled={!admin} value={model} onChange={(e) => setModel(e.target.value)} placeholder={kind === "anthropic" ? "claude-haiku-5-5" : "gpt-…"} />
            </label>
            <label className="field"><span>{t("Key")}</span>
              <input disabled={!admin} type="password" autoComplete="off" value={key} onChange={(e) => setKey(e.target.value)}
                placeholder={v.keyHint ? t("set ({hint}); write a new one to replace it", { hint: v.keyHint }) : t("paste it here; it is kept as a secret and never shown again")} />
            </label>
          </div>
        )}
      </section>}

      {parte === "modelo" && <section className="stack">
        <h2>{t("New failures")}</h2>
        {!auto && <p className="small muted" style={{ margin: 0 }}>{t("Failed runs are not explained now (the diagnostician, on the Agents tab): this matters once they are.")}</p>}
        {auto && (
          <>
            <p className="small" style={{ margin: 0 }}><strong>{t("New failures")}</strong> <span className="muted">{t("(nothing alike in the Ruta yet): who answers them?")}</span></p>
            <div className="ia-tiles">
              <Tile name="escalate" title={t("Do not escalate")} checked={escalateTo === ""} disabled={!admin} onPick={() => setEscalateTo("")}
                cost={t("the usual model answers them too")} status={<span className="badge ok">{t("$0 more")}</span>} />
              <Tile name="escalate" title={t("Your own key")} checked={escalateTo === "own"} disabled={!admin} onPick={() => setEscalateTo("own")}
                cost={t("a stronger model, paid by you")} status={status("own")} />
              <Tile name="escalate" title={t("The platform's")} checked={escalateTo === "platform"} disabled={!admin || !v.platformAvailable} onPick={() => setEscalateTo("platform")}
                cost={v.platformAvailable ? `${v.platformModel} · ${t("within your allowance")}` : t("not offered on this platform")} status={status("platform")} />
            </div>
            {escalateTo && (
              <label className="field ia-narrow"><span>{t("At most, times a month")}</span>
                <input disabled={!admin} type="number" min={0} max={1000} value={escalateLimit} onChange={(e) => setEscalateLimit(Number(e.target.value))} />
              </label>
            )}
            <p className="small muted" style={{ margin: 0 }}>{escalateTo
              ? t("What the stronger model answers is kept in the Ruta as an unconfirmed known failure, so the local model knows it next time.")
              : t("Known failures always go to the usual model, which reads what the Ruta knows.")}</p>
          </>
        )}
      </section>}

      {parte === "diagnostico" && <section className="stack">
        <div className="row between">
          <h2>{t("Explain failed runs")}</h2>
          <Switch checked={auto} disabled={!admin} onChange={setAuto} label={t("Explain every failed run")} />
        </div>
        <p className="small muted">{t("the diagnostician agent reads the failed steps and their logs, and says why and how to fix it, on the run's page")}</p>
        {auto && (
          <>
            <p className="small" style={{ margin: 0 }}><strong>{t("Encargos for failures")}</strong> <span className="muted">{t("once a failure is explained, open an encargo for it, as Ask an agent does; each app may choose for itself in its Settings")}</span></p>
            <div className="ia-tiles">
              {(["off", "branches", "all"] as AutoEncargo[]).map((m) => (
                <Tile key={m} name="auto-encargo" title={t(autoEncargoName[m])} checked={autoEncargo === m} disabled={!admin} onPick={() => setAutoEncargo(m)}
                  cost={t(autoEncargoCost[m])} status={<span className="badge ok">{t("$0 more")}</span>} />
              ))}
            </div>
          </>
        )}
      </section>}

      {parte === "modelo" && <section className="stack">
        <h2>{t("Monthly cap")}</h2>
        <p className="small muted">{t("The most this organization spends on paid models in a month; past it, the local model answers.")}</p>
        <label className="field ia-narrow"><span>{t("Dollars")}</span>
          <input disabled={!admin} type="number" min={0} max={1000} step={0.5} value={cap} onChange={(e) => setCap(Number(e.target.value))} />
        </label>
      </section>}

      {parte === "estimador" && <section className="stack">
        <h2>{t("Who does each encargo")}</h2>
        <p className="small muted">{t("Each new encargo is estimated: how hard it is, and what the platform's AI would spend doing it. Up to this amount, it is for the platform's AI; above it, for your own agent (Claude Code or Codex, paid by the month rather than by the call). On each encargo you can change it.")}</p>
        <label className="field ia-narrow"><span>{t("Dollars per encargo")}</span>
          <input disabled={!admin} type="number" min={0} max={100} step={0.25} value={encargoAuto} onChange={(e) => setEncargoAuto(Number(e.target.value))} />
        </label>
      </section>}

      {parte === "codigo" && <section className="stack">
        <h2>{t("What it does by itself")}</h2>
        <p className="small muted">{t("The platform's AI does encargos itself: on a branch of the app's repository, testing it with rendimiento's CI until it passes, and hands it over with the link for you to merge. It never touches the default branch, and stops before it would pass twice the estimate, leaving what it did (committed, marked untested) for your own agent. It needs an Anthropic model.")}</p>
        <div className="ia-tiles">
          <Tile name="code-agent" title={t(codeAgentName.off)} checked={codeAgent === "off"} disabled={!admin} onPick={() => setCodeAgent("off")}
            cost={t("encargos are for your own agent")} status={<span className="badge ok">{t("$0 more")}</span>} />
          <Tile name="code-agent" title={t(codeAgentName.asked)} checked={codeAgent === "asked"} disabled={!admin || !anthropic} onPick={() => setCodeAgent("asked")}
            cost={t("only the encargos you send it, with Do on the Encargos tab")} status={anthropicStatus} />
          <Tile name="code-agent" title={t(codeAgentName.system)} checked={codeAgent === "system"} disabled={!admin || !anthropic} onPick={() => setCodeAgent("system")}
            cost={t("also, on its own, fixing a failed run and resolving a conflict, up to {amount}; the ones you write wait for you to send them", { amount: dollars(Math.round(encargoAuto * 1e6)) })} status={anthropicStatus} />
          <Tile name="code-agent" title={t(codeAgentName.auto)} checked={codeAgent === "auto"} disabled={!admin || !anthropic} onPick={() => setCodeAgent("auto")}
            cost={t("also every cheap one (under the amount above) on its own")} status={anthropicStatus} />
        </div>
        <fieldset className="ia-a-la-vez" disabled={!admin || codeAgent === "off"}>
          <legend>{t("Encargos at once")}</legend>
          <p className="small muted">{t("One at a time, in the queue's order, is the default. With more, it does several at once, never two of the same app, and each one keeps its own brake; all of them count toward the monthly cap.")}</p>
          <div className="ia-a-la-vez-opciones" role="radiogroup" aria-label={t("Encargos at once")}>
            {[1, 2, 3].map((n) => (
              <label key={n} className={`ia-a-la-vez-opcion${aLaVez === n ? " on" : ""}`}>
                <input type="radio" name="code-concurrency" checked={aLaVez === n} onChange={() => setALaVez(n)} />
                <strong>{n}</strong> <span className="small">{n === 1 ? t("one at a time") : t("up to {n} at once", { n })}</span>
              </label>
            ))}
          </div>
        </fieldset>
        <fieldset className="ia-relevo stack" style={{ gap: 6 }} disabled={!admin}>
          <legend>{t("Unanswered comments")}</legend>
          <label className="row" style={{ gap: 6 }}>
            <input type="checkbox" checked={relevo} onChange={(e) => setRelevo(e.target.checked)} />
            <span>{t("Pass a comment its agent did not answer to the coding agent")}</span>
          </label>
          <p className="small muted" style={{ margin: 0 }}>{t("A comment on an agent's encargo waits for that agent: {plazo} minutes if it is listening (it called in the last {activa} minutes or has a cargo open), none if it is not. Then rendimiento opens an encargo for the coding agent to answer it, which is cancelled if the agent answers before it starts; the thread and the bell say who has it. It needs the coding agent on.", { plazo: relevoPlazo, activa: relevoActiva })}</p>
          {relevo && <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
            <label className="small">{t("An agent is listening if it called in")}{" "}
              <input type="number" min={1} max={1440} value={relevoActiva} onChange={(e) => setRelevoActiva(Math.max(1, Math.min(1440, Number(e.target.value) || 1)))} style={{ width: 70 }} /> {t("minutes")}
            </label>
            <label className="small">{t("Time to answer")}{" "}
              <input type="number" min={1} max={1440} value={relevoPlazo} onChange={(e) => setRelevoPlazo(Math.max(1, Math.min(1440, Number(e.target.value) || 1)))} style={{ width: 70 }} /> {t("minutes")}
            </label>
          </div>}
        </fieldset>
        <div className="stack" style={{ gap: 4 }}>
          <div className="row between">
            <strong>{t("Run commands in a sandbox")}</strong>
            <a className="small" href="#permisos">{t("On its permissions, below")}</a>
          </div>
          <p className="small muted" style={{ margin: 0 }}>{t("With it on, the coding agent can install dependencies and run the tests, linters and builds touching its change before it commits, in a pod of its own: your branch with its changes, the app's test image, no secrets, not root, and only the public internet (never the cluster or your network). Each command stops after 15 minutes; the pod goes when the encargo ends. Commands cost no AI money, only time; the platform's CI run is still the proof.")}</p>
          {v.coderSandbox === false && <p className="small" style={{ margin: 0 }}><span className="badge warn">{t("not on this platform")}</span> {t("This platform has no sandbox for it (it needs Kubernetes and CODER_SANDBOX not off), so the coding agent cannot run code here.")}</p>}
        </div>
        {v.coder && <Boleta b={v.coder} learn={learn} onLearn={setLearn} admin={admin} />}
        {v.coder && <ComoLeVa />}
      </section>}

      <ErrorBox error={err} />
      {!admin ? <p className="small muted" style={{ margin: 0 }}>{t("Only administrators change this.")}</p> : changes.length ? (
        <div className="ia-savebar">
          <div className="small">
            <strong>{t("Not saved yet:")}</strong>
            <ul>{changes.map(([what, from, to]) => <li key={what}>{what}: <span className="muted">{from}</span> → <strong>{to}</strong></li>)}</ul>
          </div>
          <div className="row" style={{ gap: 8 }}>
            <button className="primary" {...apagado(conexion, busy)} onClick={() => save()}>{busy ? t("Saving…") : t("Save")}</button>
            <button disabled={busy} onClick={reset}>{t("Discard")}</button>
          </div>
        </div>
      ) : (
        <div className="row" style={{ gap: 8 }}>
          {saved ? <span className="badge ok">{t("Saved")}</span> : <span className="small muted">{t("No changes.")}</span>}
          {v.keyHint && parte === "modelo" && <button disabled={busy} onClick={() => confirm(t("Remove your key?")) && save({ removeKey: true })}>{t("Remove the key")}</button>}
        </div>
      )}
    </div>
  );
}

function Try({ onDone }: { onDone: () => void }) {
  const [prompt, setPrompt] = useState("");
  const [busy, setBusy] = useState(false);
  const [answer, setAnswer] = useState<IAAnswer>();
  const [err, setErr] = useState<unknown>();
  if (session.role === "guest") return null;
  return (
    <div className="card stack" style={{ marginTop: 16 }}>
      <h2 style={{ margin: 0 }}>{t("Try it")}</h2>
      <p className="small muted" style={{ margin: 0 }}>{t("Asks whoever answers now (saved settings), and shows who did and what it cost.")}</p>
      <textarea rows={2} value={prompt} maxLength={2000} onChange={(e) => setPrompt(e.target.value)} placeholder={t("e.g. In one sentence, what is a release rollback?")} />
      <div><button className="primary" disabled={busy || !prompt.trim()} onClick={() => {
        setBusy(true); setErr(undefined); setAnswer(undefined);
        api.testIA(prompt.trim()).then((a) => { setBusy(false); setAnswer(a); onDone(); }, (e) => { setBusy(false); setErr(e); });
      }}>{busy ? t("Asking…") : t("Ask")}</button></div>
      <ErrorBox error={err} />
      {answer && (
        <div className="ia-answer">
          <p style={{ whiteSpace: "pre-wrap", margin: 0 }}>{answer.text}</p>
          <p className="small muted" style={{ margin: "6px 0 0" }}>
            <span className={`badge ia-${answer.provider}`}>{t(providerLabel[answer.provider])}</span> {answer.model} · {t("{in} tokens in, {out} out", { in: answer.inputTokens, out: answer.outputTokens })} · {dollars(answer.costMicros)}
          </p>
          {answer.note && <p className="small" style={{ margin: "6px 0 0" }}><span className="badge warn">{answer.note}</span></p>}
        </div>
      )}
    </div>
  );
}

function Calls({ v }: { v: IAView }) {
  if (!v.usage.length) return <p className="muted" style={{ marginTop: 16 }}>{t("No calls yet.")}</p>;
  return (
    <>
      <h2 style={{ marginTop: 24 }}>{t("Latest calls")}</h2>
      <div className="table-wrap">
        <table className="ruta-actions small">
          <thead><tr><th>{t("When")}</th><th>{t("Who asked")}</th><th>{t("Who answered")}</th><th>{t("Tokens")}</th><th>{t("Cost")}</th><th /></tr></thead>
          <tbody>
            {v.usage.map((u) => (
              <tr key={u.id}>
                <td>{timeAgo(u.at)}</td>
                <td>{u.source}</td>
                <td><span className={`badge ia-${u.provider}`}>{t(providerLabel[u.provider])}</span> <span className="muted">{u.model}</span></td>
                <td>{u.inputTokens} / {u.outputTokens}</td>
                <td>{dollars(u.costMicros)}</td>
                <td>{!u.ok ? <span className="badge bad">{u.note || t("failed")}</span> : u.note && <span className="muted">{u.note}</span>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

/**
 * For the platform's operators: what the platform's key may spend a month in all (AI_PLATFORM_CAP, changed here), each
 * organization's allowance of it, and the bill. An allowance past the total raises the total with it.
 */
function Operator({ local }: { local: ReactNode }) {
  const { data, error, reload } = usePoll(api.iaOrgs, [], 60000);
  // The total an allowance just raised, said once under the table.
  const [raised, setRaised] = useState<number>();
  const saved = (v: IACapView) => { setRaised(v.raised ? v.capMicros : undefined); reload(); };
  return (
    <>
      <h2 style={{ marginTop: 28 }}>{t("The platform's AI (operators)")}</h2>
      {local}
      <ErrorBox error={error} />
      {!data && !error && <EsqTabla filas={3} columnas={4} />}
      {data && (
        <>
          {data.platformKeySet
            ? <Meter label={t("The platform's key this month")} used={data.spentMicros} total={data.capMicros} fmt={dollars} />
            : <p className="sub">{t("The platform has no AI key yet (the rendimiento-ia secret, AI_PLATFORM_KEY): organizations can use the local model or their own key.")}</p>}
          <TotalRow cap={data.capMicros} saved={data.capSaved} onSaved={saved} />
          <p className="small muted">{t("An organization can use the platform's key only up to the allowance you give it here, and all of them together only up to the total. An allowance that does not fit in the total raises it.")}</p>
          {raised !== undefined && <div className="alert info small ia-total-subio" role="status">{t("The total went up to {cap} a month, so every allowance fits.", { cap: dollars(raised) })}</div>}
          {data.allowancesMicros > data.capMicros && (
            <div className="alert small ia-total-corto">{t("The allowances add up to {sum}, more than the total of {cap}: once the total is spent, every organization falls back to the local model, even below its allowance.", { sum: dollars(data.allowancesMicros), cap: dollars(data.capMicros) })}</div>
          )}
          <div className="table-wrap">
            <table className="ruta-actions small">
              <thead><tr><th>{t("Organization")}</th><th>{t("Uses")}</th><th>{t("Spent of the platform's")}</th><th>{t("Allowance a month (dollars)")}</th></tr></thead>
              <tbody>
                {data.orgs.map((o) => <AllowanceRow key={o.org.id} org={o.org.id} name={o.org.name} uses={o.settings.provider}
                  spent={o.spentPlatformMicros} allowance={o.settings.allowanceMicros} cap={o.settings.capMicros} onSaved={saved} />)}
              </tbody>
            </table>
          </div>
        </>
      )}
    </>
  );
}

/** What the platform's key may spend a month across every organization: AI_PLATFORM_CAP until it is saved here. */
function TotalRow({ cap, saved, onSaved }: { cap: number; saved: boolean; onSaved: (v: IACapView) => void }) {
  const [value, setValue] = useState(cap / 1e6);
  const [state, setState] = useState<"" | "busy" | "saved">("");
  const [err, setErr] = useState<unknown>();
  useEffect(() => setValue(cap / 1e6), [cap]);
  const dirty = Math.round(value * 1e6) !== cap;
  return (
    <div className="stack ia-total" style={{ gap: 4, margin: "10px 0" }}>
      <label className="small" htmlFor="ia-total">{t("Total a month for every organization (dollars)")}</label>
      <div className="row" style={{ gap: 6 }}>
        <input id="ia-total" type="number" min={0} max={100000} step={1} value={value} style={{ width: 110 }} onChange={(e) => { setValue(Number(e.target.value)); setState(""); }} />
        {dirty && <button className="primary" disabled={state === "busy"} onClick={() => {
          setState("busy"); setErr(undefined);
          api.setIACap(value).then((v) => { setState("saved"); onSaved(v); }, (e) => { setState(""); setErr(e); });
        }}>{t("Save")}</button>}
        {!dirty && state === "saved" && <span className="badge ok">{t("Saved")}</span>}
      </div>
      <span className="small muted">{saved ? t("Saved here: it wins over AI_PLATFORM_CAP.") : t("From AI_PLATFORM_CAP until you save it here.")}</span>
      <ErrorBox error={err} />
    </div>
  );
}

function AllowanceRow({ org, name, uses, spent, allowance, cap, onSaved }: {
  org: number; name: string; uses: AIProvider; spent: number; allowance: number; cap: number; onSaved: (v: IACapView) => void;
}) {
  const [value, setValue] = useState(allowance / 1e6);
  const [state, setState] = useState<"" | "busy" | "saved">("");
  const [err, setErr] = useState<unknown>();
  useEffect(() => setValue(allowance / 1e6), [allowance]);
  const dirty = Math.round(value * 1e6) !== allowance;
  return (
    <tr>
      <td>{name}</td>
      <td>{t(providerLabel[uses])}</td>
      <td>{dollars(spent)}</td>
      <td>
        <div className="row" style={{ gap: 6 }}>
          <input type="number" min={0} max={1000} step={0.5} value={value} style={{ width: 90 }} onChange={(e) => { setValue(Number(e.target.value)); setState(""); }} />
          {dirty && <button className="primary" disabled={state === "busy"} onClick={() => {
            setState("busy"); setErr(undefined);
            api.setIAAllowance(org, value).then((v) => { setState("saved"); onSaved(v); }, (e) => { setState(""); setErr(e); });
          }}>{t("Save")}</button>}
          {!dirty && state === "saved" && <span className="badge ok">{t("Saved")}</span>}
        </div>
        {/* The gateway stops at the smaller of the two: the organization's own cap can stop it before the allowance. */}
        {uses === "platform" && allowance > 0 && cap < allowance && (
          <div className="small muted">{t("Its own monthly cap, {cap}, stops it first.", { cap: dollars(cap) })}</div>
        )}
        <ErrorBox error={err} />
      </td>
    </tr>
  );
}

/**
 * The local model, for the platform's operators: an Ollama's address and its model, tried before they are saved. Saved, it
 * answers for every organization within seconds, without a restart (the live settings AI_LOCAL_URL and AI_LOCAL_MODEL).
 */
function ModeloLocal({ onSaved }: { onSaved: () => void }) {
  const conexion = useConexion();
  const { data: now, reload } = usePoll(api.localModel, [], 0);
  const urlNow = now?.url ?? "", modelNow = now?.model ?? "";
  const [url, setUrl] = useState<string>();
  const [model, setModel] = useState<string>();
  const [probe, setProbe] = useState<LocalProbe>();
  const [busy, setBusy] = useState<"" | "probe" | "save">("");
  const [err, setErr] = useState<unknown>();
  const [saved, setSaved] = useState(false);
  const u = url ?? urlNow, m = model ?? modelNow;
  const wanted = m.trim() || "qwen3.5:4b";
  const tryIt = () => {
    setBusy("probe"); setErr(undefined); setProbe(undefined);
    api.probeLocal(u.trim(), m.trim()).then(setProbe, setErr).finally(() => setBusy(""));
  };
  const save = (address: string) => {
    setBusy("save"); setErr(undefined); setSaved(false);
    api.saveLocalModel(address.trim(), m.trim())
      .then(() => { setSaved(true); setUrl(undefined); setModel(undefined); reload(); onSaved(); }, setErr)
      .finally(() => setBusy(""));
  };
  return (
    <div className="card stack" id="modelo-local">
      <strong>{t("The local model")}</strong>
      <p className="small muted" style={{ margin: 0 }}>{t("An Ollama that rendimiento can reach: on this same computer (http://localhost:11434), on another one of your network, or in the cluster. It is free, and it answers whenever another model cannot.")}</p>
      <div className="form-grid">
        <label className="field"><span>{t("Its address")}</span>
          <input id="modelo-local-url" value={u} placeholder="http://localhost:11434" onChange={(e) => { setUrl(e.target.value); setProbe(undefined); }} />
        </label>
        <label className="field"><span>{t("Model")}</span>
          <input id="modelo-local-modelo" value={m} placeholder="qwen3.5:4b" onChange={(e) => { setModel(e.target.value); setProbe(undefined); }} />
        </label>
      </div>
      {probe && !probe.error && probe.hasModel && <div className="alert info small">{t("It answers, and it has {model}. Save it so it is used.", { model: wanted })}</div>}
      {probe && !probe.error && !probe.hasModel && (
        <div className="alert small">
          {t("It answers, but it does not have {model}. Run ollama pull {model} on that computer, or choose one it has:", { model: wanted })}{" "}
          {probe.models.length === 0 ? t("it has none yet.") : probe.models.map((x) => <button key={x} type="button" className="small" style={{ marginRight: 6 }} onClick={() => { setModel(x); setProbe({ ...probe, hasModel: true }); }}>{x}</button>)}
        </div>
      )}
      {probe?.error && <div className="alert small">{t("It does not answer: {why}", { why: probe.error })}</div>}
      <ErrorBox error={err} />
      <div className="row">
        <button type="button" disabled={!u.trim() || busy !== ""} onClick={tryIt}>{busy === "probe" ? t("Trying…") : t("Try it")}</button>
        <button type="button" className="primary" {...apagado(conexion, !u.trim() || busy !== "" || (u.trim() === urlNow && m.trim() === modelNow))} onClick={() => save(u)}>{t("Save")}</button>
        {urlNow && <button type="button" disabled={busy !== ""} onClick={() => save("")}>{t("Disconnect it")}</button>}
        {saved && <span className="small">{t("Saved: it answers within a few seconds.")}</span>}
      </div>
    </div>
  );
}
