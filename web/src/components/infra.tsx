import { useEffect, useState } from "react";
import { envApi, session, timeAgo, type ARatosNodo, type Capacity, type CapacityView, type CifrasNodo, type EnvNode, type EnvStatus } from "../api";
import { useConexion } from "../conexion";
import { locale, t, tn } from "../i18n";
import { apagado } from "./conexion-aviso";
import { LoQueCorrio } from "./nodos";
import { Sugerir } from "./sugerir";
import { ErrorBox, usePoll } from "./ui";

// The nodes and the capacity of the cluster: what the Infrastructure page shows.

const TONO: Record<EnvStatus, string> = { ok: "ok", warning: "warn", missing: "bad", error: "bad" };

const TECHOS = ["#B5532A", "#1F8A8A", "#7B2F8E", "#23408E", "#3E7B3A"];
const LUZ = "#F2C14E";
const APAGADA = "#5A6E7A";

export const manda = (n: EnvNode) => (n.roles ?? []).some((r) => r === "control-plane" || r === "master");

/** What is wrong with a node, in a word ("" when nothing is); a node «a ratos» that is off is only asleep. */
export function avisoNodo(n: EnvNode): string {
  if (!n.ready) return n.aRatos ? "" : t("down");
  if (n.pressure?.length) return t("pressure");
  if (n.unschedulable) return t("cordoned");
  return n.memUsed !== undefined && n.memBytes && n.memUsed / n.memBytes >= 0.85 ? t("full") : "";
}

/**
 * A node as a small house: lit windows for how busy its processor is, a pink skirting that rises with its memory, and a note
 * floating over it when something is wrong. The node in charge has a clock tower. Pressed, it shows the node's details.
 */
export function Casita({ n, i, on, onPick }: { n: EnvNode; i: number; on: boolean; onPick: () => void }) {
  const cpu = n.cpuUsed !== undefined && n.cpuCores ? Math.min(1, n.cpuUsed / n.cpuCores) : 0;
  const mem = n.memUsed !== undefined && n.memBytes ? Math.min(1, n.memUsed / n.memBytes) : 0;
  const mando = manda(n);
  const ratos = !!n.aRatos;
  const dormida = ratos && !n.ready;
  const nota = avisoNodo(n);
  const ancho = mando ? 128 : [96, 108, 108][i % 3];
  const x0 = 110 - ancho / 2;
  const top = mando ? 40 : 36;
  const ventanas = mando ? [58, 82, 122, 146] : [x0 + 12, x0 + ancho - 28];
  const lit = Math.round(cpu * ventanas.length);
  const zocalo = Math.round(mem * (86 - top));
  const pct = (x: number) => `${Math.round(x * 100)}%`;
  const etiqueta = dormida
    ? t("{name}: «a ratos», off", { name: n.name })
    : t("{name}: processor {cpu}, memory {mem}", { name: n.name, cpu: pct(cpu), mem: pct(mem) }) + (nota ? ` · ${nota}` : "") + (ratos ? ` · ${t("«a ratos», on")}` : "");
  return (
    <button className={`casita${on ? " on" : ""}${nota ? " aviso" : ""}${ratos ? " a-ratos" : ""}${dormida ? " dormida" : ""}`} style={{ ["--d" as string]: `${i * 120}ms` }} onClick={onPick} aria-pressed={on} aria-label={etiqueta}>
      <svg width="100%" height="96" viewBox="0 0 220 96" aria-hidden="true">
        <rect className="suelo" x="0" y="86" width="220" height="10" />
        <path d={`M${x0 - 6} ${top} L110 ${top - 22} L${x0 + ancho + 6} ${top} Z`} fill={ratos ? "#23408E" : TECHOS[i % TECHOS.length]} />
        <rect x={x0} y={top} width={ancho} height={86 - top} fill="#FBF7EF" stroke="#C9B79F" strokeWidth="2" />
        {mando && (
          <g>
            <rect x="100" y="0" width="20" height="18" fill="#F4E9D8" stroke="#C9B79F" strokeWidth="2" />
            <circle cx="110" cy="9" r="5" fill="#FFFDF8" stroke="#7A3E0B" strokeWidth="1.5" />
            <path d="M110 9V6M110 9l2 1" stroke="#2B1B12" strokeWidth="1.2" />
          </g>
        )}
        <rect className="zocalo" x={x0} y={86 - zocalo} width={ancho} height={zocalo} fill={mem >= 0.85 ? "#D6246E" : "#E86A9A"} opacity={mem >= 0.85 ? 0.55 : 0.35} />
        {ventanas.map((x, j) => (
          <rect key={j} className={j < lit && !dormida ? "luz" : undefined} x={x} y={top + 10} width="16" height="18" rx="2" fill={j < lit && !dormida ? LUZ : APAGADA} style={{ ["--d" as string]: `${j * -0.8}s` }} />
        ))}
        <path d="M102 86 V70 Q110 62 118 70 V86 Z" fill="#7A3E0B" />
        {dormida && (
          <path className="luna" d="M196 6a12 12 0 1 0 10 19A13 13 0 0 1 196 6z" fill="#7B2F8E" />
        )}
        {nota && (
          <g className="nota-flota">
            <rect x="150" y="2" width="62" height="24" rx="6" fill="#FFFDF8" stroke="#E8890C" strokeWidth="2" />
            <text x="181" y="19" textAnchor="middle" fontSize="12" fontWeight="800" fill="#8A5300">{nota}</text>
          </g>
        )}
      </svg>
      <span className="casita-nombre"><strong>{n.name}</strong><span className="small muted">{ratos ? `${n.arch} · ${dormida ? t("«a ratos», off") : t("«a ratos», on")}` : mando ? t("in charge") : (n.roles?.length ? n.roles.join(", ") : t("worker"))}</span></span>
      <Barra label={t("Processor")} v={n.cpuUsed !== undefined ? cpu : undefined} color="var(--cempasuchil)" />
      <Barra label={t("Memory")} v={n.memUsed !== undefined ? mem : undefined} color={mem >= 0.85 ? "var(--rosa)" : "var(--grana)"} />
    </button>
  );
}

/** A thin bar with its label and percent; "—" without live usage. */
function Barra({ label: l, v, color }: { label: string; v?: number; color: string }) {
  const p = v === undefined ? 0 : Math.round(v * 100);
  return (
    <span className="barra">
      <span className="barra-nombre">{l}</span>
      <span className="barra-fondo" role="meter" aria-valuenow={p} aria-valuemin={0} aria-valuemax={100} aria-label={l}><span style={{ width: `${p}%`, background: color }} /></span>
      <span className="barra-pct">{v === undefined ? "—" : `${p}%`}</span>
    </span>
  );
}

/** A bar of how much of something is used (green, then yellow from 75%, red from 90%). */
function Meter({ label: l, used, total, fmt }: { label: string; used?: number; total: number; fmt: (n: number) => string }) {
  if (used === undefined) return <div className="small muted">{l}: {fmt(total)} ({t("no live usage")})</div>;
  const pct = Math.min(100, Math.round((used / total) * 100));
  const color = pct >= 90 ? "var(--bad)" : pct >= 75 ? "var(--warn)" : "var(--ok)";
  return (
    <div>
      <div className="row between small"><span>{l}</span><span className="muted">{fmt(used)} / {fmt(total)} · {pct}%</span></div>
      <div className="meter" role="meter" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label={l}>
        <div style={{ width: `${pct}%`, background: color }} />
      </div>
    </div>
  );
}

/**
 * Capacity: every node's processor and memory (in use, and reserved by its pods, which is what decides where a new
 * pod fits) and whether it takes runs; and how much the platform runs at once. Administrators change it here, and
 * the platform follows within 15 seconds, with no redeploy.
 */
export function Capacidad({ nodes, onSaved }: { nodes: EnvNode[]; onSaved?: (v: CapacityView) => void }) {
  const conexion = useConexion();
  const { data: v, setData: poner } = usePoll(envApi.capacity, [], 60000);
  const setData = (nv: CapacityView) => { poner(nv); onSaved?.(nv); };
  const [edit, setEdit] = useState<Capacity>();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const changed = !!edit && !!v && JSON.stringify(edit) !== JSON.stringify(v.saved);
  // A change left unsaved does nothing (a node unticked kept taking runs): the browser asks before the page is left.
  useEffect(() => {
    if (!changed) return;
    const ask = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = ""; };
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, [changed]);
  if (!v) return null;
  // The platform's administrators: those of its own organization.
  const admin = session.operator;
  const c = edit ?? v.saved;
  const set = (patch: Partial<Capacity>) => setEdit({ ...c, ...patch });
  const pendientes = changed ? cambiosDeCapacidad(v.saved, c) : [];
  const always = v.defaults.nodesOff;
  const pct = (a: number, b: number) => (b ? Math.min(100, Math.round((a / b) * 100)) : 0);
  const color = (p: number) => (p >= 90 ? "var(--bad)" : p >= 75 ? "var(--warn)" : "var(--ok)");
  const bar = (p: number, label: string) => (
    <div className="meter" role="meter" aria-valuenow={p} aria-valuemin={0} aria-valuemax={100} aria-label={label}>
      <div style={{ width: `${p}%`, background: color(p) }} />
    </div>
  );
  const save = () => {
    if (!edit) return;
    setBusy(true); setErr(undefined);
    envApi.saveCapacity(edit).then((nv) => { setBusy(false); setEdit(undefined); setData(nv); }, (e) => { setBusy(false); setErr(e); });
  };
  return (
    <section className="card stack capacidad">
      <div>
        <h2 style={{ margin: 0 }}>{t("Nodes and limits")}</h2>
        <p className="small muted" style={{ margin: 0 }}>{t("Reserved is what the pods on a node ask for: a new pod goes only where it fits, however little the node really uses. Runs' steps go only to the nodes that take runs.")}</p>
      </div>
      <div className="capacidad-nodos">
        {nodes.map((n) => {
          const cpuRes = pct(n.cpuReserved, n.cpuCores);
          const memRes = pct(n.memReserved, n.memBytes);
          const fixed = always.includes(n.name);
          const takes = !fixed && !c.nodesOff.includes(n.name);
          return (
            <div key={n.name} className="capacidad-nodo">
              <div className="row between" style={{ gap: 6 }}>
                <strong>{n.name}{v.busy.includes(n.name) && <> <span className="badge warn" title={t("Too full now: new steps and builds go to other nodes until it eases.")}>{t("busy")}</span></>}</strong>
                <label className="small" title={fixed ? t("Off in BUILD_EXCLUDE_NODES") : undefined}>
                  <input type="checkbox" checked={takes} disabled={!admin || fixed}
                    onChange={(e) => set({ nodesOff: e.target.checked ? c.nodesOff.filter((x) => x !== n.name) : [...c.nodesOff, n.name] })} />{" "}
                  {t("takes runs")}
                </label>
              </div>
              <span className="small muted">{(n.roles?.length ? n.roles.join(", ") : t("worker"))} · {cores(n.cpuCores)} · {gib(n.memBytes)}</span>
              <div className="small row between"><span>{t("CPU in use")}</span><span className="muted">{n.cpuUsed !== undefined ? `${pct(n.cpuUsed, n.cpuCores)}%` : "—"}</span></div>
              {n.cpuUsed !== undefined && bar(pct(n.cpuUsed, n.cpuCores), t("CPU in use"))}
              <div className="small row between"><span>{t("CPU reserved")}</span><span className="muted">{cores(n.cpuReserved)} · {cpuRes}%</span></div>
              {bar(cpuRes, t("CPU reserved"))}
              <div className="small row between"><span>{t("Memory in use / reserved")}</span><span className="muted">{n.memUsed !== undefined ? `${pct(n.memUsed, n.memBytes)}%` : "—"} / {memRes}%</span></div>
              {bar(memRes, t("Memory reserved"))}
            </div>
          );
        })}
      </div>
      <div className="form-grid">
        <label className="field"><span>{t("Runs at once")}</span>
          <input type="number" min={0} max={v.maxWorkers} disabled={!admin} value={c.parallelRuns || ""} placeholder={String(v.defaults.parallelRuns)}
            onChange={(e) => set({ parallelRuns: Number(e.target.value) })} />
          <span className="small muted">{t("empty: {n}, from PARALLEL_RUNS", { n: v.defaults.parallelRuns })}</span>
        </label>
        <label className="field"><span>{t("Runs of one app at once")}</span>
          <input type="number" min={0} max={v.maxWorkers} disabled={!admin} value={c.runsPerApp || ""} placeholder={String(v.defaults.runsPerApp)}
            onChange={(e) => set({ runsPerApp: Number(e.target.value) })} />
          <span className="small muted">{t("its deploys still go one at a time; empty: {n}", { n: v.defaults.runsPerApp })}</span>
        </label>
        <label className="field"><span>{t("Caches of each test")}</span>
          <input type="number" min={0} max={v.maxTestCaches} disabled={!admin} value={c.testCaches || ""} placeholder={String(v.defaults.testCaches)}
            onChange={(e) => set({ testCaches: Number(e.target.value) })} />
          <span className="small muted">{t("that many runs test at once without waiting for a cache; each one is a volume; empty: {n}", { n: v.defaults.testCaches })}</span>
        </label>
        <label className="field"><span>{t("A node is busy from (%)")}</span>
          <input type="number" min={50} max={100} step={5} disabled={!admin} value={c.busyPercent || ""} placeholder={String(v.defaultBusyPercent)}
            onChange={(e) => set({ busyPercent: Number(e.target.value) })} />
          <span className="small muted">{t("CPU or memory, reserved or in use; a busy node takes nothing new until it eases. 100: never busy")}</span>
        </label>
        <label className="field"><span>{t("Deliveries waiting for you, per app")}</span>
          <input type="number" min={-1} max={50} disabled={!admin} value={c.waitingPerApp || ""} placeholder={String(v.defaultWaitingPerApp)}
            onChange={(e) => set({ waitingPerApp: Number(e.target.value) })} />
          <span className="small muted">{t("at that many, agents take no more encargos of that app until you merge or send one back; -1: no limit; empty: {n}", { n: v.defaultWaitingPerApp })}</span>
        </label>
        <label className="field"><span>{t("Most CPU a step reserves (cores)")}</span>
          <input type="number" min={0} step={0.25} disabled={!admin} value={c.stepCpuMillis ? c.stepCpuMillis / 1000 : ""} placeholder={t("what each app asks")}
            onChange={(e) => set({ stepCpuMillis: Math.round(Number(e.target.value) * 1000) })} />
          <span className="small muted">{t("lower it so steps fit on busy nodes; they still use free cores")}</span>
        </label>
      </div>
      <ErrorBox error={err} />
      {admin ? changed && (
        <div className="ia-savebar" role="status">
          <div className="small">
            <strong>{t("Not saved yet:")}</strong>
            <ul>{pendientes.map((x) => <li key={x}>{x}</li>)}</ul>
          </div>
          <div className="row" style={{ gap: 8 }}>
            <button className="primary" {...apagado(conexion, busy)} onClick={save}>{busy ? t("Saving…") : t("Save")}</button>
            <button disabled={busy} onClick={() => setEdit(undefined)}>{t("Discard")}</button>
          </div>
        </div>
      ) : <p className="small muted" style={{ margin: 0 }}>{t("Only administrators change this.")}</p>}
      {v.saved.updatedBy && <span className="small muted">{t("changed by {who} {when}", { who: v.saved.updatedBy, when: timeAgo(v.saved.updatedAt!) })}</span>}
      {admin && <Sugerir v={v} onSaved={(nv) => { setEdit(undefined); setData(nv); }} />}
    </section>
  );
}

/** What a Capacity form would change, a line each: the nodes that stop or start taking runs, then each number. */
function cambiosDeCapacidad(antes: Capacity, ahora: Capacity): string[] {
  const out: string[] = [];
  for (const n of ahora.nodesOff) if (!antes.nodesOff.includes(n)) out.push(t("{node} stops taking runs", { node: n }));
  for (const n of antes.nodesOff) if (!ahora.nodesOff.includes(n)) out.push(t("{node} takes runs again", { node: n }));
  const cores = (m: number) => String(m / 1000);
  const campos: [keyof Capacity, string, (x: number) => string][] = [
    ["parallelRuns", t("Runs at once"), String],
    ["runsPerApp", t("Runs of one app at once"), String],
    ["testCaches", t("Caches of each test"), String],
    ["busyPercent", t("A node is busy from (%)"), String],
    ["waitingPerApp", t("Deliveries waiting for you, per app"), String],
    ["stepCpuMillis", t("Most CPU a step reserves (cores)"), cores],
  ];
  for (const [k, label, f] of campos) {
    const a = (antes[k] as number | undefined) || 0, b = (ahora[k] as number | undefined) || 0;
    if (a !== b) out.push(`${label}: ${a ? f(a) : t("empty")} → ${b ? f(b) : t("empty")}`);
  }
  return out;
}

export const gib = (b: number) => `${(b / 1024 ** 3).toLocaleString(locale, { maximumFractionDigits: 1, minimumFractionDigits: 1 })} GiB`;
export const cores = (c: number) => t("{n} cores", { n: c.toLocaleString(locale, { maximumFractionDigits: c < 10 ? 2 : 0, minimumFractionDigits: c < 10 ? 2 : 0 }) });

/** One node: ready or not, pressure, its CPU and memory in use, and what it runs on. */
export function NodeCard({ n }: { n: EnvNode }) {
  const { data: c } = usePoll(() => envApi.cifrasNodo(n.name), [n.name], 60000);
  const status: EnvStatus = !n.ready ? (n.aRatos ? "ok" : "error") : (n.pressure?.length || n.unschedulable) ? "warning" : "ok";
  return (
    <div className="card stack">
      <div className="row between">
        <strong>{n.name}</strong>
        <span className={`badge ${TONO[status]}`}>{n.ready ? (status === "ok" ? t("Ready") : t("Degraded")) : n.aRatos ? t("Off: sleeping") : t("NotReady")}</span>
      </div>
      <div className="small muted">
        {(n.roles?.length ? n.roles.join(", ") : t("worker"))} · {n.arch} · {tn(n.pods, "{n} pod", "{n} pods")}
        <br />{n.os} · {n.kubelet}
      </div>
      {n.aRatos && (
        <div className="small a-ratos-nota">
          {n.ready
            ? t("On only sometimes. While it is on it builds images' {arch} half and runs tests whose images have it; nothing else of yours lands here.", { arch: n.arch })
            : t("On only sometimes, and off now: that is not a problem. Everything goes on in the other nodes, images for one architecture.")}
        </div>
      )}
      {n.aRatos && <CajonARatos n={n} c={c} />}
      {n.pressure?.map((p) => <div key={p} className="small" style={{ color: "var(--bad)" }}>{p}</div>)}
      {n.unschedulable && <div className="small" style={{ color: "var(--warn)" }}>{t("cordoned (no new pods)")}</div>}
      <Meter label={t("CPU")} used={n.cpuUsed} total={n.cpuCores} fmt={cores} />
      <Meter label={t("Memory")} used={n.memUsed} total={n.memBytes} fmt={gib} />
      <LoQueCorrio nodo={n.name} c={c} />
    </div>
  );
}

/**
 * The drawer of a node «a ratos» (Ruta pendiente 199): since when it is on, what it did today and its hours this week,
 * and what it does while it is on. Administrators change it; each switch is saved as it is pressed.
 */
export function CajonARatos({ n, c }: { n: EnvNode; c?: CifrasNodo }) {
  const { data: v, setData } = usePoll(envApi.capacity, [], 60000);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  // What was just pressed shows at once, while it is saved; an error puts back what is saved.
  const [pend, setPend] = useState<ARatosNodo>();
  const admin = session.operator;
  const a: ARatosNodo = pend ?? v?.saved.aRatos?.[n.name] ?? {};
  const set = (patch: Partial<ARatosNodo>) => {
    const next = { ...a, ...patch };
    setPend(next); setBusy(true); setErr(undefined);
    envApi.saveARatos(n.name, next).then((nv) => { setData(nv); setPend(undefined); setBusy(false); }, (e) => { setPend(undefined); setBusy(false); setErr(e); });
  };
  const hora = (iso: string) => new Date(iso).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" });
  const horas = (h: number) => h.toLocaleString(locale, { maximumFractionDigits: h < 10 ? 1 : 0 });
  const otra = n.arch;
  const off = !admin || busy || !v;
  const interruptor = (titulo: string, nota: string, on: boolean, cambia: (on: boolean) => void) => (
    <label className="cajon-interruptor">
      <span><strong>{titulo}</strong><br /><span className="small muted">{nota}</span></span>
      <input type="checkbox" checked={on} disabled={off} onChange={(e) => cambia(e.target.checked)} />
    </label>
  );
  return (
    <div className="cajon-a-ratos stack-sm">
      <div className="cajon-cifras">
        {n.ready && c?.prendidaDesde && <span className="cajon-cifra prendida">{t("on since {time}", { time: hora(c.prendidaDesde) })}</span>}
        {c && <span className="cajon-cifra">{t("this week: {hours} h on", { hours: horas(c.horasSemana) })}</span>}
      </div>
      <fieldset className="cajon-grupo">
        <legend>{t("What it does while it is on")}</legend>
        {interruptor(t("Build the {arch} half", { arch: otra }), t("Images come out for both architectures."), !a.sinOtraMitad, (on) => set({ sinOtraMitad: !on }))}
        {interruptor(t("Run test steps"), t("It prefers them here; when it is full, they go to the other nodes."), !a.sinPruebas, (on) => set({ sinPruebas: !on }))}
        {interruptor(t("If it shuts down in the middle of a run"), t("Run the step again on another node, once."), !a.sinReintento, (on) => set({ sinReintento: !on }))}
      </fieldset>
      <fieldset className="cajon-grupo" disabled={!!a.sinOtraMitad}>
        <legend>{t("Images, while it is off")}</legend>
        <label className="cajon-opcion"><input type="radio" name={`espera-${n.name}`} checked={!a.esperar} disabled={off} onChange={() => set({ esperar: false })} /> {t("One architecture only, without waiting (recommended)")}</label>
        <label className="cajon-opcion"><input type="radio" name={`espera-${n.name}`} checked={!!a.esperar} disabled={off} onChange={() => set({ esperar: true })} /> {t("Wait for it to come on, up to 30 min")}</label>
      </fieldset>
      <div className="cajon-nunca small">
        <strong>{t("What never runs here")}</strong>
        <span>{t("Your apps, the database, the platform and Longhorn's volumes. The taint {taint} keeps them off.", { taint: "rendimiento.ai/a-ratos" })}</span>
      </div>
      {!admin && <p className="small muted" style={{ margin: 0 }}>{t("Only administrators change this.")}</p>}
      {!!err && <ErrorBox error={err} />}
    </div>
  );
}
