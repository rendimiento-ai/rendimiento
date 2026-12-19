// The Universe page: every app from above, as a valley of pueblos with the
// roads between them and people walking each road, as many as its calls. A
// pueblo shows its latency; inside it every service is a house. The panel
// beside the map tells about what is picked, and under both, when its delay
// began. The map is drawn flat or in 3D, and the same is there as a list.
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, envApi, session, timeAgo, universeApi, type KeptTrace, type Release, type Universe as UniverseData, type UniverseBarda, type UniverseBarrio, type UniverseEdge, type UniverseNode, type UniverseSpan, type UniverseSystem, type UniverseWindow } from "../api";
import { crowd, ms, rate, riders, roadsOf, still, travelers, worst, type Engine, type MapBarda, type MapModel, type MapRoad, type MapView, type Pick, type Status } from "../components/maqueta";
import { Maqueta } from "../components/maqueta2d";
import { outsideWhy } from "../components/barda";
import { ErrorBox, usePoll } from "../components/ui";
import { lang, t, tn } from "../i18n";
import { EsqRenglones, Esqueleto, Hueso } from "../components/esqueleto";
import { iconos } from "../cotija/Arte";
import { Encabezado24 } from "../cotija/Metricas24";
import { trazos } from "../components/universo-trazos";
import "../cotija/universo24.css";

const windows: { id: UniverseWindow; label: string; minutes: number }[] = [
  { id: "15m", label: "Last 15 minutes", minutes: 15 },
  { id: "1h", label: "Last hour", minutes: 60 },
  { id: "24h", label: "Last 24 hours", minutes: 1440 },
];
/** A call is slow when the slowest 5% take this long or more. */
const SLOW_MS = 500;

const kindLabel: Record<UniverseNode["kind"], string> = {
  service: "Service", workload: "Job or worker", postgres: "PostgreSQL", redis: "Redis", external: "Outside the cluster", internet: "Internet",
};
const sourceLabel: Record<UniverseEdge["sources"][number], string> = {
  declared: "declared in rendimiento.yaml", env: "found in its environment", ingress: "public address", traced: "seen in traces",
};
/** How the village is shown, remembered on this device: flat, in 3D or as a list. */
type Mode = "2d" | "3d" | "list";
const MODE_KEY = "rendimiento.universe.mode";
function savedMode(): Mode {
  try { const m = localStorage.getItem(MODE_KEY); return m === "3d" || m === "list" ? m : "2d"; } catch { return "2d"; }
}

const statusLabel: Record<Status, string> = { none: "Not measured", ok: "Normal", slow: "High latency", bad: "Failing" };

/** Numbers for anything on the map: its calls, how they went, and their trends. */
interface Numbers { perMinute: number; errors: number; p50?: number; p95?: number; trend?: number[]; p50Trend?: number[]; p95Trend?: number[]; status: Status }
/** A road between pueblos or barrios: the calls it is made of. */
interface Road extends Numbers { id: string; from: string; to: string; parts: UniverseEdge[] }

const edgeId = (e: UniverseEdge) => `${e.from}>${e.to}`;

/** How a measured call is doing: red with errors, amber when slow. */
function edgeStatus(e: UniverseEdge): Status {
  const m = e.metrics;
  if (!m) return "none";
  if (m.errors >= 0.05) return "bad";
  if ((m.p95Ms ?? 0) >= SLOW_MS) return "slow";
  return "ok";
}

/** The numbers of several calls together: summed calls, the worst latency at each point. */
function combine(edges: UniverseEdge[]): Numbers {
  const measured = edges.filter((e) => e.metrics);
  const perMinute = measured.reduce((s, e) => s + e.metrics!.perMinute, 0);
  const sum = (k: "trend") => {
    const lists = measured.map((e) => e.metrics![k]).filter((l): l is number[] => !!l);
    return lists.length ? lists[0].map((_, i) => lists.reduce((s, l) => s + (l[i] ?? 0), 0)) : undefined;
  };
  const top = (k: "p50Trend" | "p95Trend") => {
    const lists = measured.map((e) => e.metrics![k]).filter((l): l is number[] => !!l);
    return lists.length ? lists[0].map((_, i) => Math.max(...lists.map((l) => l[i] ?? 0))) : undefined;
  };
  const max = (k: "p50Ms" | "p95Ms") => (measured.some((e) => e.metrics![k]) ? Math.max(...measured.map((e) => e.metrics![k] ?? 0)) : undefined);
  return {
    perMinute,
    errors: perMinute ? measured.reduce((s, e) => s + e.metrics!.errors * e.metrics!.perMinute, 0) / perMinute : 0,
    p50: max("p50Ms"), p95: max("p95Ms"),
    trend: sum("trend"), p50Trend: top("p50Trend"), p95Trend: top("p95Trend"),
    status: worst(edges.map(edgeStatus)),
  };
}

/** An app (or a namespace) with its numbers and the calls that touch it. */
type SystemInfo = UniverseSystem & Numbers & { nodes: UniverseNode[]; inside: UniverseEdge[]; ins: UniverseEdge[]; outs: UniverseEdge[]; slowest?: number };
/** A barrio with its apps, and the numbers of what comes into it. */
type BarrioInfo = UniverseBarrio & Numbers & { systems: SystemInfo[]; tone: number };

/** Everything the map and the panel need, made once per answer and filter. */
interface World {
  model: MapModel;
  barrios: Map<string, BarrioInfo>;
  systems: Map<string, SystemInfo>;
  nodes: Map<string, UniverseNode & Numbers>;
  edges: Map<string, UniverseEdge>;
  roads: Map<string, Road>;
  systemOf: Map<string, string>;
  fromInternet: UniverseEdge[];
}

function build(u: UniverseData, showOther: boolean, showInfra: boolean): World {
  const keep = new Set(u.systems.filter((s) => s.kind === "app" || (showOther && (s.kind === "other" || s.kind === "addon")) || (showInfra && s.kind === "infrastructure")).map((s) => s.id));
  const nodesIn = u.nodes.filter((n) => n.kind !== "internet" && n.system && keep.has(n.system));
  const systemOf = new Map(nodesIn.map((n) => [n.id, n.system!]));
  const visible = (id: string) => id === "internet" || systemOf.has(id);
  const edgeList = u.edges.filter((e) => visible(e.from) && visible(e.to));
  const edges = new Map(edgeList.map((e) => [edgeId(e), e]));

  // A service is down when its checks fail; otherwise it is as good as the calls it answers.
  const nodes = new Map<string, UniverseNode & Numbers>();
  for (const n of nodesIn) {
    const ins = edgeList.filter((e) => e.to === n.id);
    const nums = combine(ins);
    let status = nums.status;
    if (n.health && !n.health.up) status = "bad";
    else if (status === "none" && n.health?.up) status = "ok";
    nodes.set(n.id, { ...n, ...nums, status });
  }

  const systems: World["systems"] = new Map();
  for (const s of u.systems) {
    if (!keep.has(s.id)) continue;
    const members = nodesIn.filter((n) => n.system === s.id);
    if (!members.length) continue;
    const ids = new Set(members.map((n) => n.id));
    const ins = edgeList.filter((e) => ids.has(e.to) && !ids.has(e.from));
    const outs = edgeList.filter((e) => ids.has(e.from) && !ids.has(e.to));
    const inside = edgeList.filter((e) => ids.has(e.from) && ids.has(e.to));
    // An app's calls are the ones that come from outside it; an app nobody
    // calls shows what its services do.
    let nums = combine(ins);
    if (!nums.perMinute) nums = { ...combine(inside.filter((e) => nodes.get(e.to)?.kind === "service")), status: nums.status };
    const status = worst([nums.status, ...members.map((n) => nodes.get(n.id)!.status)]);
    // The slowest call that touches it, for "needs attention".
    const slowest = Math.max(0, ...[...ins, ...inside].map((e) => e.metrics?.p95Ms ?? 0)) || undefined;
    systems.set(s.id, { ...s, ...nums, status, nodes: members, inside, ins, outs, slowest });
  }

  // Roads between pueblos, and between barrios.
  const roads = new Map<string, Road>();
  const add = (from: string, to: string, e: UniverseEdge) => {
    const id = `${from}>${to}`;
    const r = roads.get(id) ?? { id, from, to, parts: [], ...combine([]) };
    r.parts.push(e);
    roads.set(id, r);
  };
  const barrioOf = new Map([...systems.values()].map((s) => [s.id, s.barrio]));
  for (const e of edgeList) {
    const fs = e.from === "internet" ? "internet" : systemOf.get(e.from)!, ts = systemOf.get(e.to)!;
    if (fs === ts) continue;
    add(fs, ts, e);
    const fb = fs === "internet" ? "internet" : barrioOf.get(fs)!, tb = barrioOf.get(ts)!;
    if (fb !== tb) add("b:" + fb, "b:" + tb, e);
  }
  for (const r of roads.values()) Object.assign(r, combine(r.parts));
  const puebloRoads: MapRoad[] = [], barrioRoads: MapRoad[] = [];
  for (const r of roads.values()) {
    const mr: MapRoad = { id: r.id, from: r.from.replace(/^b:/, ""), to: r.to.replace(/^b:/, ""), perMinute: r.perMinute, p50: r.p50, status: r.status };
    (r.id.startsWith("b:") ? barrioRoads : puebloRoads).push(mr);
  }

  const barrios: World["barrios"] = new Map();
  let tone = 0;
  for (const b of u.barrios ?? []) {
    const list = [...systems.values()].filter((s) => s.barrio === b.id).sort((a, z) => z.perMinute - a.perMinute || z.nodes.length - a.nodes.length || a.id.localeCompare(z.id));
    if (!list.length) continue;
    const ins = edgeList.filter((e) => barrioOf.get(systemOf.get(e.to)!) === b.id && (e.from === "internet" || barrioOf.get(systemOf.get(e.from)!) !== b.id));
    const nums = combine(ins);
    barrios.set(b.id, { ...b, ...nums, perMinute: nums.perMinute || list.reduce((s, x) => s + x.perMinute, 0), status: worst(list.map((s) => s.status)), systems: list, tone: b.kind === "outskirts" ? -1 : b.kind === "centre" ? 4 : tone++ });
  }
  const model: MapModel = {
    barrios: [...barrios.values()].map((b) => ({
      id: b.id, title: barrioTitle(b), tone: b.tone, status: b.status, perMinute: b.perMinute,
      pueblos: b.systems.map((s) => ({
        id: s.id, title: systemTitle(s), status: s.status, perMinute: s.perMinute, p95: s.p95, sub: systemSays(s),
        nodes: s.nodes.map((n) => ({ id: n.id, name: n.name, kind: n.kind, lang: n.language, status: nodes.get(n.id)!.status })),
      })),
    })),
    barrioRoads, puebloRoads,
    nodeRoads: edgeList.map((e) => ({ id: edgeId(e), from: e.from, to: e.to, perMinute: e.metrics?.perMinute ?? 0, p50: e.metrics?.p50Ms, status: edgeStatus(e) })),
    puebloOf: systemOf,
    barda: u.barda && bardaModel(u.barda, [...systems.values()]),
  };
  return { model, barrios, systems, nodes, edges, roads, systemOf, fromInternet: edgeList.filter((e) => e.from === "internet") };
}

/** The wall around the organization's apps: its zaguanes, its trancas and the fence of each pueblo. */
function bardaModel(b: UniverseBarda, systems: SystemInfo[]): MapBarda {
  const gates: MapBarda["gates"] = [];
  if (b.ingress) gates.push({ id: b.ingress, title: b.ingress, sub: t("public traffic") });
  gates.push({ id: b.platform, title: "rendimiento", sub: b.platform });
  for (const ns of b.namespaces) gates.push({ id: ns, title: ns, sub: t("let in") });
  for (const c of b.cidrs) gates.push({ id: c, title: c, sub: t("address range") });
  const trancas = b.callers.filter((c) => !c.in).map((c) => ({ id: c.namespace, title: c.namespace, sub: b.state === "on" ? t("stopped") : t("would be stopped") }));
  const fences = new Map<string, { inside: boolean; lan: number }>();
  for (const s of systems) if (s.kind === "app" && s.app) fences.set(s.id, { inside: !b.outside[s.app], lan: b.lan[s.app]?.length ?? 0 });
  return { on: b.state === "on", gates, trancas, fences };
}

/** A barrio's name: its own, or what it is. */
function barrioTitle(b: UniverseBarrio) {
  if (b.kind === "centre") return t("Town centre");
  if (b.kind === "outskirts") return t("Outskirts");
  if (b.kind === "auto") return t("{name}'s barrio", { name: b.title });
  return b.title;
}
const systemTitle = (s: UniverseSystem) => (s.id === "outside" ? t("Outside the cluster") : s.title);

/** What a pueblo's label says under its name: what is wrong, or else its latency or its calls. */
function systemSays(s: Numbers) {
  if (s.status === "bad") return s.errors >= 0.05 ? t("{pct} failing", { pct: pct(s.errors) }) : t("Down");
  return s.p95 ? ms(s.p95) : s.perMinute ? rate(s.perMinute) : undefined;
}

/** The Universe page. */
export function Universe() {
  const [win, setWin] = useState<UniverseWindow>("1h");
  const { data, error, setData, reload } = usePoll(() => universeApi.get(win), [win], 60000);
  const [showOther, setShowOther] = useState(true);
  const [showInfra, setShowInfra] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [loose, setLoose] = useState<Pick>(); // what is picked, unless it is a house: that one is in the address
  const [search, setSearch] = useState("");
  const [percent, setPercent] = useState(100);
  // Where the map is (?barrio=…&pueblo=…&casa=…), so a view can be shared.
  const [params, setParams] = useSearchParams();
  const barrio = params.get("barrio") ?? undefined, asked = params.get("pueblo") ?? undefined;

  const world = useMemo(() => (data ? build(data, showOther, showInfra) : undefined), [data, showOther, showInfra]);
  // A pueblo that is not here (its app was deleted, or is hidden) shows the whole valley.
  const pueblo = asked && (!world || world.systems.has(asked)) ? asked : undefined;
  // A house by its name in the pueblo; one that is not there leaves the pueblo alone.
  const casa = params.get("casa"), house = pueblo && casa ? world?.systems.get(pueblo)?.nodes.find((n) => n.name === casa || n.id === casa)?.id : undefined;
  const sel = useMemo<Pick | undefined>(() => loose ?? (house ? { kind: "node", id: house } : undefined), [loose, house]);
  const level = pueblo ? "pueblo" : barrio ? "barrio" : "region";
  // From above one pueblo is always picked: the one that needs attention most.
  const first = useMemo(() => world && neediest(world), [world]);
  const shownSel = useMemo<Pick | undefined>(() => sel ?? (level === "region" && first ? { kind: "pueblo", id: first } : undefined), [sel, level, first]);

  const go = (to: { barrio?: string; pueblo?: string; sel?: Pick }) => {
    const next = new URLSearchParams(params);
    for (const k of ["barrio", "pueblo"] as const) {
      if (to[k]) next.set(k, to[k]!);
      else next.delete(k);
    }
    const node = to.pueblo && to.sel?.kind === "node" ? world?.systems.get(to.pueblo)?.nodes.find((n) => n.id === to.sel!.id) : undefined;
    if (node) next.set("casa", node.name);
    else next.delete("casa");
    if (next.toString() !== params.toString()) setParams(next, { replace: false });
    setLoose(node ? undefined : to.sel);
  };
  const setSel = (p?: Pick) => go({ barrio, pueblo, sel: p });
  // Going back or forward, the address says what is picked.
  useEffect(() => {
    const back = () => setLoose(undefined);
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, []);
  const goApp = (id: string) => { if (world?.systems.has(id)) go({ barrio: level === "region" ? undefined : world.systems.get(id)!.barrio, sel: { kind: "pueblo", id } }); };
  const enter = (id: string, inside?: Pick) => go({ barrio, pueblo: id, sel: inside });
  const leave = () => go({ barrio, sel: pueblo ? { kind: "pueblo", id: pueblo } : undefined });
  // Esc goes up a level.
  const up = useRef(() => {});
  up.current = () => { if (sel) setSel(undefined); else if (pueblo) leave(); else if (barrio) go({}); };

  // The canvas: flat, or the 3D one (loaded only when chosen, with three.js).
  const [mode, setModeState] = useState<Mode>(savedMode);
  const [no3d, setNo3d] = useState(false);
  const [loading3d, setLoading3d] = useState(false);
  const setMode = (m: Mode) => {
    setModeState(m);
    try { localStorage.setItem(MODE_KEY, m); } catch { /* kept for this visit only */ }
  };
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const hostRef = useRef<HTMLDivElement>(null);
  const cardRef = useRef<HTMLElement>(null);
  const maqueta = useRef<Engine>(null);
  const shown = useRef<{ model: MapModel; view: MapView }>(null);
  const onPick = useRef<(p: Pick | null, twice: boolean) => void>(() => {});
  onPick.current = (p, twice) => {
    if (!p) return setSel(undefined);
    if (p.kind === "pueblo" && (twice || (shownSel?.kind === "pueblo" && shownSel.id === p.id))) return enter(p.id);
    setSel(p);
  };
  useEffect(() => {
    let gone = false, engine: Engine | undefined;
    const pick = (p: Pick | null, twice: boolean) => onPick.current(p, twice);
    const zoomed = (n: number) => { if (!gone) setPercent(n); };
    const ready = (e: Engine) => {
      if (gone) return e.destroy();
      engine = e;
      maqueta.current = e;
      if (shown.current) e.set(shown.current.model, shown.current.view);
    };
    const flat = () => { setNo3d(true); setMode("2d"); };
    if (mode === "3d" && hostRef.current) {
      const host = hostRef.current;
      setLoading3d(true);
      import("../components/maqueta3d")
        .then(({ Maqueta3D }) => { if (!gone) ready(new Maqueta3D(host, pick, zoomed)); })
        .catch(flat) // no WebGL here, or the file did not load
        .finally(() => setLoading3d(false));
    } else if (mode === "2d" && canvasRef.current) ready(new Maqueta(canvasRef.current, pick, zoomed));
    return () => { gone = true; engine?.destroy(); maqueta.current = null; };
  }, [world !== undefined, mode]); // eslint-disable-line react-hooks/exhaustive-deps
  const view = useMemo<MapView>(() => ({ level, barrio, pueblo, sel: shownSel }), [level, barrio, pueblo, shownSel]);
  useEffect(() => {
    if (!world) return;
    shown.current = { model: world.model, view };
    maqueta.current?.set(world.model, view);
  }, [world, view]);

  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !(e.target as HTMLElement).matches?.("input, select, textarea")) up.current();
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  // An address that names a house comes for what happens in it: its requests come into view.
  const arrived = useRef(!casa);
  useEffect(() => {
    if (arrived.current || !world) return;
    arrived.current = true;
    if (house) cardRef.current?.querySelector(".u24-solicitudes")?.scrollIntoView({ block: "center" });
  }, [world, house]);

  // The cluster was slow to answer: what runs there, or parts of the wall, are still being read. Ask again shortly.
  const pending = !!data?.catalogPending || !!data?.barda?.outsidePending || !!data?.barda?.callersPending;
  useEffect(() => {
    if (!pending) return;
    const id = setTimeout(() => universeApi.get(win).then(setData, () => undefined), 3000);
    return () => clearTimeout(id);
  }, [pending, data, win]); // eslint-disable-line react-hooks/exhaustive-deps

  const top = (
    <Encabezado24 motivo="estrellas" icon={iconos.orbit} trail={<>{t("Apps")} · {t("Universe")}</>} title={t("Universe")} flags={Math.min(5, world?.systems.size ?? 0)}>
      <p>{t("Follow the travelers along the roads and go into each pueblo to know its services.")}</p>
    </Encabezado24>
  );
  if (!data || !world) {
    return (
      <div className="universo24">
        {top}
        {error ? <><ErrorBox error={error} /><button className="n24-retry" onClick={reload}>{t("Try again")}</button></> : <Silueta />}
      </div>
    );
  }

  const here = barrio ? world.barrios.get(barrio) : undefined;
  const town = pueblo ? world.systems.get(pueblo) : undefined;
  const picked = shownSel?.kind === "pueblo" ? world.systems.get(shownSel.id) : undefined;
  const roads = roadsOf(world.model, view), people = crowd(roads);
  const walking = [...people.values()], total = walking.reduce((a, n) => a + n, 0), onHorse = walking.reduce((a, n) => a + riders(n), 0);
  const hint = no3d ? t("3D needs WebGL, which this browser does not have; the map stays in 2D.")
    : mode === "3d" ? t("Drag to move; with the right button or two fingers, turn it.")
    : level === "pueblo" ? t("Pick a house or a road") : t("Tap the picked pueblo to go in");
  const nTowns = world.systems.size, nServices = town?.nodes.filter((n) => n.kind === "service" || n.kind === "workload").length ?? 0;
  const pickFar = (p: Pick) => {
    go({ sel: p });
    cardRef.current?.scrollIntoView({ block: "start", behavior: still() ? "auto" : "smooth" });
  };
  const measured = historyOf(shownSel, town, world);

  return (
    <div className="universo24">
      {top}
      {data.metricsError && <div className="alert small">{t("Latency could not be read from the metrics store: {error}", { error: data.metricsError })}</div>}

      <section className="panel24 u24" ref={cardRef} data-listo="">
        <header className="u24-cab">
          <div>
            <h2>{town ? t("Inside {name}", { name: systemTitle(town) }) : t("The village from the hill")}</h2>
            <small>
              {town ? tn(nServices, "{n} service", "{n} services") : tn(nTowns, "{n} pueblo", "{n} pueblos")} · {tn(town ? roads.length : world.model.puebloRoads.length, "{n} road", "{n} roads")}
              {data.catalogPending && <> · {t("reading the cluster…")}</>}
            </small>
          </div>
          <div className="u24-modos">
            <div className="u24-seg" role="group" aria-label={t("How the map is drawn")}>
              <button aria-pressed={mode === "2d"} onClick={() => setMode("2d")}>{trazos.capas}2D</button>
              <button aria-pressed={mode === "3d"} onClick={() => { setNo3d(false); setMode("3d"); }}>{trazos.cubo}3D</button>
              <button aria-pressed={mode === "list"} onClick={() => setMode("list")}>{trazos.lista}{t("List")}</button>
            </div>
            {data.traces && (
              <select aria-label={t("Period")} value={win} onChange={(e) => setWin(e.target.value as UniverseWindow)}>
                {windows.map((w) => <option key={w.id} value={w.id}>{t(w.label)}</option>)}
              </select>
            )}
          </div>
        </header>

        <div className="u24-cuerpo">
          <div className="u24-izq">
            <div className="u24-linea">
              <nav className="u24-rastro" aria-label={t("Where you are")}>
                {town ? <button onClick={() => go({ sel: { kind: "pueblo", id: town.id } })}>{trazos.vuelve}{t("All the pueblos")}</button>
                  : here ? <button onClick={() => go({})}>{iconos.compass}{t("From the hill")}</button>
                  : <b>{iconos.compass}{t("From the hill")}</b>}
                {here && <>{trazos.sigue}{town || sel ? <button onClick={() => go({ barrio })}>{barrioTitle(here)}</button> : <b>{barrioTitle(here)}</b>}</>}
                {town ? <>{trazos.sigue}{sel ? <button onClick={() => setSel(undefined)}>{systemTitle(town)}</button> : <b>{systemTitle(town)}</b>}</>
                  : picked && <>{trazos.sigue}<button onClick={() => enter(picked.id)}>{systemTitle(picked)} · {t("Go in")}</button></>}
              </nav>
              {mode !== "list" && (
                <div className="u24-zoom" role="group" aria-label={t("Zoom")}>
                  {mode === "3d" && <>
                    <button onClick={() => maqueta.current?.turn?.(-45)} title={t("Turn left")} aria-label={t("Turn left")}>⟲</button>
                    <button onClick={() => maqueta.current?.turn?.(45)} title={t("Turn right")} aria-label={t("Turn right")}>⟳</button>
                  </>}
                  <button onClick={() => maqueta.current?.zoom(1 / 1.3)} title={t("Zoom out")} aria-label={t("Zoom out")}>−</button>
                  <button className="u24-cien" onClick={() => maqueta.current?.fit()} title={t("Fit")} aria-label={`${t("Fit")} (${percent} %)`}>{percent}%</button>
                  <button onClick={() => maqueta.current?.zoom(1.3)} title={t("Zoom in")} aria-label={t("Zoom in")}>+</button>
                </div>
              )}
            </div>
            {mode === "list" ? <Lista world={world} town={town} barrio={here} sel={shownSel} pick={(p) => onPick.current(p, false)} />
              : (
                <div className="u24-mapa">
                  {mode === "3d"
                    ? <div ref={hostRef} key="3d" className="u-canvas u-host" role="img" aria-label={t("Map of every app as a village")} />
                    : <canvas ref={canvasRef} key="2d" className="u-canvas" role="img" aria-label={t("Map of every app as a village")} />}
                  {loading3d && <div className="u24-espera">{t("Building the village in 3D…")}</div>}
                  {!nTowns && <div className="u24-espera"><p><b>{t("No pueblos yet")}</b><br />{t("Each app you deploy builds its own here.")}</p></div>}
                </div>
              )}
            <div className="u24-pie">
              <div className="u24-gente">
                <b>{total ? <>{tn(total, "{n} traveler", "{n} travelers")} · {t("{n} on horseback", { n: onHorse })}</> : t("Nobody on the roads")}</b>
                <small>{hint}</small>
              </div>
              <div className="u24-filtros">
                <div role="group" aria-label={t("What the map shows")}>
                  <button className="u24-ficha" aria-pressed={showOther} onClick={() => setShowOther(!showOther)}>{t("Deployed another way")}</button>
                  <button className="u24-ficha" aria-pressed={showInfra} onClick={() => setShowInfra(!showInfra)}>{t("Cluster internals")}</button>
                  {data.barda && <button className="u24-ficha" aria-pressed={sel?.kind === "barda"} onClick={() => setSel(sel?.kind === "barda" ? undefined : { kind: "barda", id: "barda" })}>{t("The wall")}</button>}
                </div>
                <div>
                  <label className="u24-busca">
                    {trazos.busca}
                    <input list="u-apps" value={search} placeholder={t("Go to an app")} aria-label={t("Go to an app")} onChange={(e) => {
                      const v = e.target.value;
                      setSearch(v);
                      const s = world.systems.get(v.trim().toLowerCase());
                      if (s) { goApp(s.id); setSearch(""); }
                    }} />
                    <datalist id="u-apps">{[...world.systems.keys()].sort().map((id) => <option key={id} value={id} />)}</datalist>
                  </label>
                  <button className={`u24-otra${refreshing ? " girando" : ""}`} disabled={refreshing} title={t("Refresh")} aria-label={refreshing ? t("Refreshing…") : t("Refresh")}
                    onClick={() => { setRefreshing(true); universeApi.get(win, true).then(setData, () => undefined).finally(() => setRefreshing(false)); }}>{trazos.otraVez}</button>
                </div>
              </div>
              <p className="u24-nota">{data.traces ? t("More calls bring more people. A longer latency makes the travelers take longer on the road.")
                : t("For travelers on the roads and their latency, the platform needs METRICS_URL and the OpenTelemetry collector add-on.")}</p>
            </div>
          </div>

          <aside className="u24-lado" aria-live="polite">
            <Panel world={world} data={data} win={win} level={level} barrio={here} town={town} sel={shownSel} setSel={setSel} goApp={goApp} enter={enter} people={people}
              reload={() => universeApi.get(win).then(setData, () => undefined)} />
            <ComoLeer data={data} />
          </aside>
        </div>

        {measured && data.traces && (
          <Demora key={`${measured.name} ${win}`} name={measured.name} n={measured.n} win={win}
            to={measured.system && !town ? { label: t("Go into {name}", { name: measured.name }), go: () => enter(measured.system!) } : undefined} />
        )}
      </section>

      <details className="panel24 u24-region" open={[...world.systems.values()].filter((s) => s.status === "slow" || s.status === "bad").length > 1}>
        <summary>{t("The whole region")}<small>{t("Barrios, what needs attention and the roads between them")}</small></summary>
        <RegionPanel world={world} data={data} go={go} pick={pickFar} />
      </details>
    </div>
  );
}

/** What to look at first: what fails, then the slowest; with everything fine, the busiest app. */
function neediest(w: World): string | undefined {
  const rank: Record<Status, number> = { bad: 3, slow: 2, ok: 0, none: 0 };
  return [...w.systems.values()].sort((a, b) => Number(b.kind === "app") - Number(a.kind === "app") || rank[b.status] - rank[a.status]
    || (rank[a.status] ? (b.slowest ?? 0) - (a.slowest ?? 0) : 0) || b.perMinute - a.perMinute || a.id.localeCompare(b.id))[0]?.id;
}

/** The page in silhouette: its card, its map and its panel. */
function Silueta() {
  return (
    <Esqueleto className="panel24 u24">
      <div className="u24-cab"><Hueso h={48} w={250} r={10} /><Hueso h={41} w={300} r={10} /></div>
      <div className="u24-cuerpo">
        <div className="u24-izq"><div className="u24-linea"><Hueso h={20} w={190} r={8} /></div><Hueso className="u24-mapa" r={0} /><div className="u24-pie"><Hueso h={20} w={180} r={8} /><Hueso h={36} r={10} /></div></div>
        <div className="u24-lado"><Hueso h={28} w="55%" r={10} /><Hueso h={34} w="75%" r={10} /><Hueso h={57} r={12} /><Hueso h={43} r={9} /><Hueso h={176} r={12} /></div>
      </div>
    </Esqueleto>
  );
}

/** The same as the map, as a list: every pueblo, or the houses of one. */
function Lista({ world, town, barrio, sel, pick }: { world: World; town?: SystemInfo; barrio?: BarrioInfo; sel?: Pick; pick: (p: Pick) => void }) {
  const row = (kind: "pueblo" | "node", id: string, name: string, about: string, n: Numbers) => {
    const on = sel?.kind === kind && sel.id === id;
    return (
      <li key={id}>
        <button aria-pressed={on} onClick={() => pick({ kind, id })}>
          <b>{trazos.casa}{name}</b><small>{about}</small>
          <span>{(n.status === "slow" || n.status === "bad") && <i className={`u-${n.status}`} title={t(statusLabel[n.status])}>{trazos.alerta}</i>}{systemSays(n) ?? "—"}{trazos.sigue}</span>
        </button>
      </li>
    );
  };
  const towns = barrio ? barrio.systems : [...world.barrios.values()].flatMap((b) => b.systems);
  return (
    <ul className="u24-lista" aria-label={town ? t("Services") : t("Pueblos")}>
      {town ? town.nodes.map((n) => row("node", n.id, n.name, t(kindLabel[n.kind]), world.nodes.get(n.id)!))
        : towns.map((s) => row("pueblo", s.id, systemTitle(s), s.nodes.slice(0, 4).map((n) => n.name).join(" · ") + (s.nodes.length > 4 ? ` · +${s.nodes.length - 4}` : ""), s))}
      {!town && !towns.length && <li className="u24-nota">{t("No pueblos yet")}</li>}
    </ul>
  );
}

/** Whose latency the chart at the foot tells: what is picked, or the pueblo one is in. */
function historyOf(sel: Pick | undefined, town: SystemInfo | undefined, w: World): { name: string; n: Numbers; system?: string } | undefined {
  const s = sel?.kind === "pueblo" ? w.systems.get(sel.id) : sel ? undefined : town;
  if (s) return { name: systemTitle(s), n: s, system: s.id };
  const n = sel?.kind === "node" ? w.nodes.get(sel.id) : undefined;
  if (n) return { name: n.name, n };
  if (sel?.kind === "road") {
    const e = w.edges.get(sel.id), r = w.roads.get(sel.id), name = (id: string) => (id === "internet" ? t("Internet") : id.startsWith("b:") && w.barrios.has(id.slice(2)) ? barrioTitle(w.barrios.get(id.slice(2))!) : id);
    if (e) return { name: `${nodeName(e.from, w)} → ${nodeName(e.to, w)}`, n: combine([e]) };
    if (r) return { name: `${name(r.from)} → ${name(r.to)}`, n: r };
  }
  return undefined;
}

const BARS = 12;
/** When the delay began: the p95 over the period in twelve bars, against half a second; each bar says its moment. */
function Demora({ name, n, win, to }: { name: string; n: Numbers; win: UniverseWindow; to?: { label: string; go: () => void } }) {
  const [at, setAt] = useState(BARS - 1);
  const w = windows.find((x) => x.id === win)!, step = w.minutes / BARS;
  const all = n.p95Trend ?? [], per = all.length / BARS;
  const bars = all.some((v) => v > 0) ? Array.from({ length: BARS }, (_, i) => Math.max(0, ...all.slice(Math.floor(i * per), Math.max(Math.floor(i * per) + 1, Math.floor((i + 1) * per))))) : [];
  const long = (min: number) => (min >= 60 ? `${Math.round(min / 60)} h` : `${(Math.round(min * 10) / 10).toLocaleString(lang === "es" ? "es-MX" : "en-US")} min`);
  const ago = (i: number) => (i === BARS - 1 ? t("Now") : `−${long((BARS - 1 - i) * step)}`);
  let since = BARS;
  while (since > 0 && bars[since - 1] >= SLOW_MS) since--;
  const ever = bars.some((v) => v >= SLOW_MS), max = Math.max(...bars, SLOW_MS * 1.25);
  const answer = !ever ? t("It never reached {limit} in this period.", { limit: ms(SLOW_MS) })
    : since === BARS ? t("It went over {limit}, and it is already back under.", { limit: ms(SLOW_MS) })
    : since === 0 ? t("It was already slow when this period began.")
    : t("It has been over {limit} for about {time}.", { limit: ms(SLOW_MS), time: long((BARS - since) * step) });
  return (
    <div className="u24-demora">
      <div className="u24-fila"><h3>{t("When did the delay begin?")}</h3>{to && <button className="u24-enlace" onClick={to.go}>{to.label} →</button>}</div>
      <p className="u24-nota">{name} · {t(w.label)} · {bars.length ? <><b>{answer}</b> {t("Pick a bar to read the latency of that moment.")}</> : t("No measured calls in this period.")}</p>
      {bars.length > 0 && <>
        <div className="u24-barras" role="group" aria-label={t("p95 latency over the period")}>
          <i className="u24-tope" style={{ bottom: `${(SLOW_MS / max) * 100}%` }} aria-hidden="true" />
          {bars.map((v, i) => (
            <button key={i} aria-pressed={i === at} aria-label={`${ago(i)}: ${v ? ms(v) : t("no calls")}`} onClick={() => setAt(i)}>
              <i className={v >= SLOW_MS ? "alta" : ""} style={{ height: v ? `max(3px, ${(v / max) * 100}%)` : 1 }} />
            </button>
          ))}
        </div>
        <div className="u24-fila u24-eje"><small>{ago(0)}</small><b aria-live="polite">{at === BARS - 1 ? t("Last sample") : ago(at)} · {bars[at] ? ms(bars[at]) : t("no calls")}</b><small>{t("Now")}</small></div>
      </>}
    </div>
  );
}

/** How to read the map; the same in every panel. */
function ComoLeer({ data }: { data: UniverseData }) {
  return (
    <details className="u24-pliegue">
      <summary>{t("How to read the village")}</summary>
      <ul>
        <li>{t("Pueblo: an app. More houses, more services; a well is a database and a jar a cache. The edge of its ground is its health: green, all well; amber, slow; red, down or failing; brown, not checked.")}</li>
        <li>{t("Road: a connection. Wider and with more travelers, more calls; slower travelers, more latency. They go from the caller to the callee. A dashed footpath is a connection nobody measured.")}</li>
        <li>{t("The time under a name is its p95: 95% of its calls took that or less.")}</li>
        <li>{t("Red: 5% or more of the calls fail; amber: the slowest 5% take half a second or more.")}</li>
        <li>{t("Barrio: the apps of one team or domain (barrio: in rendimiento.yaml), or grouped by what they call. The houses of a barrio share the color of their awnings and of the band at their foot.")}</li>
        <li>{t("With many pueblos, only the busiest roads are drawn; pick one to see all of its own.")}</li>
        <li>{t("Inside a pueblo, calls from outside come in through the zaguán and calls to other apps leave by the signposts.")}</li>
        <li>{t("The trees, the river, the fountain and the presidencia with its clock (it tells the real time) mean nothing: they are there for life.")}</li>
        <li>{t("Scroll or pinch to zoom, drag to move, Esc to go up a level.")}</li>
      </ul>
      <p className="u24-nota">{t("Updated {when}", { when: timeAgo(data.generated) })} · <Link to="/services">{t("Services")}</Link></p>
    </details>
  );
}

// ---- the panel ----

type Go = (to: { barrio?: string; pueblo?: string; sel?: Pick }) => void;

function Panel({ world, data, win, level, barrio, town, sel, setSel, goApp, enter, people, reload }: {
  world: World; data: UniverseData; win: UniverseWindow; level: string; barrio?: BarrioInfo; town?: SystemInfo;
  sel?: Pick; setSel: (p?: Pick) => void; goApp: (id: string) => void; enter: (id: string, sel?: Pick) => void; people: Map<string, number>; reload: () => void;
}) {
  if (data.barda && (sel?.kind === "barda" || sel?.kind === "zaguan" || sel?.kind === "tranca")) return <BardaPanel b={data.barda} world={world} sel={sel} goApp={goApp} reload={reload} />;
  if (sel?.kind === "pueblo" && world.systems.has(sel.id)) return <SystemPanel s={world.systems.get(sel.id)!} world={world} enter={enter} goApp={goApp} setSel={setSel} win={win} people={people} />;
  if (sel?.kind === "node" && world.nodes.has(sel.id)) return <NodePanel n={world.nodes.get(sel.id)!} world={world} setSel={setSel} goApp={goApp} traces={data.traces} win={win} />;
  if (sel?.kind === "road" && world.edges.has(sel.id)) return <EdgePanel e={world.edges.get(sel.id)!} world={world} goApp={goApp} />;
  if (sel?.kind === "road" && world.roads.has(sel.id)) return <RoadPanel r={world.roads.get(sel.id)!} world={world} setSel={setSel} goApp={goApp} />;
  if (sel?.kind === "sign" && town) {
    const outs = town.outs.filter((e) => (e.to === "internet" ? "internet" : world.systemOf.get(e.to)) === sel.id), name = sel.id === "internet" ? t("Internet") : sel.id;
    return <EdgeList title={t("Calls to {name}", { name })} edges={outs} world={world} side="out" setSel={setSel} after={sel.id !== "internet" && <button className="u24-boton" onClick={() => goApp(sel.id)}>{t("Go to {name}", { name })}</button>} />;
  }
  if (sel?.kind === "arch" && town) return <EdgeList title={t("What comes into {name}", { name: systemTitle(town) })} edges={town.ins} world={world} side="in" setSel={setSel} empty={t("Nobody calls it: it only works outward.")} />;
  if (sel?.kind === "internet") return <EdgeList title={t("Internet")} lead={t("What comes through the public addresses.")} edges={world.fromInternet} world={world} side="out" setSel={setSel} />;
  if (town) return <SystemPanel s={town} world={world} inside enter={enter} goApp={goApp} setSel={setSel} win={win} people={people} />;
  if (level === "barrio" && barrio) return <BarrioPanel b={barrio} goApp={goApp} />;
  return <div><h2>{t("No pueblos yet")}</h2><p className="u24-nota">{t("Each app you deploy builds its own here.")}</p>{session.role === "admin" && <Link className="u24-boton" to="/new">{t("New app")}</Link>}</div>;
}

function Figures({ list }: { list: [string, string, Status?][] }) {
  return <div className="u-figures">{list.map(([k, v, s]) => <div key={k}><small>{k}</small><b className={s && s !== "none" ? `u-${s}` : ""}>{v}</b></div>)}</div>;
}
const pct = (f: number) => `${Math.round(f * 1000) / 10}%`;
const figures = (n: Numbers): [string, string, Status?][] => [
  [t("Requests"), n.perMinute ? rate(n.perMinute) : "—"],
  [t("Failing"), n.perMinute ? pct(n.errors) : "—", n.errors >= 0.05 ? "bad" : undefined],
  ["p50", n.p50 ? ms(n.p50) : "—"],
  ["p95", n.p95 ? ms(n.p95) : "—", n.p95 && n.p95 >= 500 ? "slow" : undefined],
];
const Badge = ({ s }: { s: Status }) => <span className={`u24-chip ${s}`}>{s === "ok" ? trazos.bien : s === "none" ? trazos.sinMedir : trazos.alerta}{t(statusLabel[s])}</span>;

/** A tiny chart with an area, for the ticker rows. */
function Spark({ values, status }: { values?: number[]; status: Status }) {
  if (!values || values.length < 2 || !values.some((v) => v > 0)) return <span className="u-spark" />;
  const w = 76, h = 26, max = Math.max(...values) * 1.1 || 1;
  const pts = values.map((v, i) => [(i / (values.length - 1)) * w, h - 2 - (v / max) * (h - 4)]);
  const d = pts.map((p, i) => `${i ? "L" : "M"}${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join("");
  const last = pts[pts.length - 1];
  return (
    <svg className={`u-spark u-${status}`} viewBox={`0 0 ${w} ${h}`} width={w} height={h} aria-hidden="true">
      <path d={`${d}L${w} ${h}L0 ${h}Z`} className="area" />
      <path d={d} className="line" />
      <circle cx={last[0]} cy={last[1]} r="2.4" />
    </svg>
  );
}

/** The change across the period: the last quarter against the first. */
function Change({ values }: { values?: number[] }) {
  if (!values || values.length < 8) return null;
  const q = Math.floor(values.length / 4), avg = (l: number[]) => l.reduce((s, v) => s + v, 0) / l.length;
  const a = avg(values.slice(0, q)), b = avg(values.slice(-q));
  if (!a) return null;
  const d = ((b - a) / a) * 100;
  return <small className={d >= 0 ? "u-up" : "u-down"}>{d >= 0 ? "▲" : "▼"} {Math.abs(Math.round(d * 10) / 10)}%</small>;
}

function Tick({ name, sub, n, onClick }: { name: string; sub: string; n: Numbers; onClick: () => void }) {
  return (
    <button className="u-tick" type="button" onClick={onClick}>
      <span className={`u-dot u-${n.status}`} />
      <span className="u-tn">{name}<small>{sub}</small></span>
      <Spark values={n.trend} status={n.status} />
      <span className="u-tv">{n.perMinute ? rate(n.perMinute) : "—"}<Change values={n.trend} /></span>
    </button>
  );
}

/** Latency over the period: p95 solid, p50 dashed. */
function Latency({ n }: { n: Numbers }) {
  const p95 = n.p95Trend, p50 = n.p50Trend;
  if (!p95 || !p95.some((v) => v > 0)) return <p className="small muted" style={{ margin: 0 }}>{t("No measured calls in this period.")}</p>;
  const w = 320, h = 140, l = 48, r = 8, top = 10, b = 20, max = Math.max(...p95) * 1.15 || 1;
  const X = (i: number) => l + (i / (p95.length - 1)) * (w - l - r), Y = (v: number) => top + (1 - v / max) * (h - top - b);
  const line = (vals: number[]) => vals.map((v, i) => `${i ? "L" : "M"}${X(i).toFixed(1)} ${Y(v).toFixed(1)}`).join("");
  return (
    <>
      <svg className={`u-chart u-${n.status}`} viewBox={`0 0 ${w} ${h}`} role="img" aria-label={t("Latency")}>
        {[0, 0.5, 1].map((f) => (
          <g key={f}><line x1={l} x2={w - r} y1={Y(max * f)} y2={Y(max * f)} className="grid" /><text x={l - 6} y={Y(max * f) + 4} textAnchor="end">{ms(max * f)}</text></g>
        ))}
        <path d={`${line(p95)}L${X(p95.length - 1)} ${Y(0)}L${X(0)} ${Y(0)}Z`} className="area" />
        <path d={line(p95)} className="p95" />
        {p50 && <path d={line(p50)} className="p50" />}
        <text x={l} y={h - 5}>{t("start of the period")}</text>
        <text x={w - r} y={h - 5} textAnchor="end">{t("now")}</text>
      </svg>
      <p className="small muted" style={{ margin: 0 }}>{t("Solid line: p95. Dashed: p50.")}</p>
    </>
  );
}

/** What comes into an app on the left and what leaves on the right, as ribbons. */
function Sankey({ s, world, goApp }: { s: SystemInfo; world: World; goApp: (id: string) => void }) {
  const group = (edges: UniverseEdge[], other: (e: UniverseEdge) => string) => {
    const m = new Map<string, UniverseEdge[]>();
    for (const e of edges) m.set(other(e), [...(m.get(other(e)) ?? []), e]);
    return [...m.entries()].map(([id, es]) => ({ id, ...combine(es) })).sort((a, b) => b.perMinute - a.perMinute || a.id.localeCompare(b.id));
  };
  const sys = (id: string) => (id === "internet" ? "internet" : world.systemOf.get(id) ?? id);
  const ins = group(s.ins, (e) => sys(e.from)), outs = group(s.outs, (e) => sys(e.to));
  if (!ins.length && !outs.length) return <p className="small muted" style={{ margin: 0 }}>{t("No known connections.")}</p>;
  const w = 320, rows = Math.max(ins.length, outs.length, 1), H = Math.max(110, rows * 34 + 10);
  // Unmeasured connections still get a thin ribbon.
  const weight = (x: Numbers) => x.perMinute || 0;
  const total = Math.max(ins.reduce((a, x) => a + weight(x), 0), outs.reduce((a, x) => a + weight(x), 0), 1);
  const k = (H * 0.55) / total, thick = (x: Numbers) => Math.max(3, weight(x) * k);
  const xL = 96, xC = 156, xR = 216, cw = 8;
  const cIn = ins.reduce((a, x) => a + thick(x), 0), cOut = outs.reduce((a, x) => a + thick(x), 0), cH = Math.max(cIn, cOut, 20), cy0 = (H - cH) / 2;
  const band = (x1: number, y1: number, x2: number, y2: number, th: number) => {
    const mx = (x1 + x2) / 2;
    return `M${x1} ${y1}C${mx} ${y1} ${mx} ${y2} ${x2} ${y2}L${x2} ${y2 + th}C${mx} ${y2 + th} ${mx} ${y1 + th} ${x1} ${y1 + th}Z`;
  };
  const name = (id: string) => (id === "internet" ? t("Internet") : id);
  // About 90 px are left for a label on each side: a long name is cut, and
  // shown whole on hover.
  const short = (s: string) => (s.length > 14 ? s.slice(0, 13) + "…" : s);
  const side = (list: typeof ins, left: boolean) => {
    const step = (H - 12) / Math.max(1, list.length);
    let y = 6, cy = cy0 + (cH - (left ? cIn : cOut)) / 2;
    return list.map((x) => {
      const th = thick(x), ny = y + (step - th) / 2, c = cy;
      y += step; cy += th;
      const go = () => x.id !== "internet" && goApp(x.id);
      return (
        <g key={(left ? "in:" : "out:") + x.id} className={`u-band u-${x.status}`} onClick={go}>
          <path d={left ? band(xL + 6, ny, xC, c, th) : band(xC + cw, c, xR, ny, th)} />
          <rect x={left ? xL : xR} y={ny} width={6} height={th} rx={2} />
          <text x={left ? xL - 6 : xR + 12} y={ny + th / 2} textAnchor={left ? "end" : "start"} dominantBaseline="middle">
            <title>{name(x.id)}</title>
            {short(name(x.id))}
            <tspan x={left ? xL - 6 : xR + 12} dy="12" className="num">{x.perMinute ? rate(x.perMinute) : t("not measured")}</tspan>
          </text>
        </g>
      );
    });
  };
  return (
    <svg className="u-sankey" viewBox={`0 0 ${w} ${H}`} role="img" aria-label={t("What comes in and what goes out")}>
      {side(ins, true)}
      {side(outs, false)}
      <rect x={xC} y={cy0} width={cw} height={cH} rx={3} className="center" />
      {!ins.length && <text x={xL} y={H / 2} textAnchor="end" className="num">{t("nobody comes in")}</text>}
      {!outs.length && <text x={xR} y={H / 2} className="num">{t("calls no other app")}</text>}
    </svg>
  );
}

/** The whole region in numbers: what comes from the internet, what needs attention, the barrios and the roads between them. */
function RegionPanel({ world, data, go, pick }: { world: World; data: UniverseData; go: Go; pick: (p: Pick) => void }) {
  const fromNet = combine(world.fromInternet);
  const attention = [...world.systems.values()].filter((s) => s.status === "slow" || s.status === "bad").sort((a, b) => (a.status === "bad" ? -1 : 1) - (b.status === "bad" ? -1 : 1));
  const between = [...world.roads.values()].filter((r) => r.id.startsWith("b:"));
  const name = (id: string) => (id === "b:internet" ? t("Internet") : barrioTitle(world.barrios.get(id.slice(2))!));
  return (
    <div className="u24-dos">
      <div className="stack">
        <Figures list={[[t("From the internet"), fromNet.perMinute ? rate(fromNet.perMinute) : "—"], [t("Failing"), fromNet.perMinute ? pct(fromNet.errors) : "—", fromNet.errors >= 0.05 ? "bad" : undefined], [t("Pueblos"), String(world.systems.size)], [t("Connections"), String(data.edges.length)]]} />
        <Attention list={attention} goApp={(id) => pick({ kind: "pueblo", id })} />
      </div>
      <div className="stack">
        <div>
          <h3>{t("Barrios")}</h3>
          <div className="u-ticks">
            {[...world.barrios.values()].map((b) => <Tick key={b.id} name={barrioTitle(b)} sub={barrioKind(b)} n={b} onClick={() => go({ barrio: b.id })} />)}
          </div>
        </div>
        {between.length > 0 && (
          <div>
            <h3>{t("Roads between barrios")}</h3>
            <div className="u-ticks">
              {between.map((r) => <Tick key={r.id} name={`${name(r.from)} → ${name(r.to)}`} sub={r.p95 ? `p95 ${ms(r.p95)}` : t("not measured")} n={r} onClick={() => pick({ kind: "road", id: r.id })} />)}
            </div>
          </div>
        )}
        <p className="u24-nota">{t("The change (▲▼) compares the end of the period with its start.")}</p>
      </div>
    </div>
  );
}

function barrioKind(b: BarrioInfo) {
  const n = t("{n} apps", { n: b.systems.length });
  if (b.kind === "centre") return `${n} · ${t("call no other app")}`;
  if (b.kind === "outskirts") return `${n} · ${t("not deployed by rendimiento")}`;
  if (b.kind === "auto") return `${n} · ${t("grouped by what they call")}`;
  return n;
}

function Attention({ list, goApp }: { list: SystemInfo[]; goApp: (id: string) => void }) {
  return (
    <div>
      <h3>{t("Needs attention")}</h3>
      {list.length ? (
        <div className="row u-chips">
          {list.map((s) => (
            <button key={s.id} className={`u-chip u-${s.status}`} onClick={() => goApp(s.id)}>
              {systemTitle(s)} · {s.status === "bad" ? (s.errors >= 0.05 ? t("{pct} failing", { pct: pct(s.errors) }) : t("Down")) : `p95 ${ms(s.slowest ?? s.p95 ?? 0)}`}
            </button>
          ))}
        </div>
      ) : <p className="small muted" style={{ margin: 0 }}>{t("Nothing needs attention in this period.")}</p>}
    </div>
  );
}

/**
 * The wall: on or off, who comes in through its zaguanes, the trancas where calls from outside are stopped (with Let it in
 * for the platform's administrators), and the apps it leaves out with why.
 */
function BardaPanel({ b, world, sel, goApp, reload }: { b: UniverseBarda; world: World; sel?: Pick; goApp: (id: string) => void; reload: () => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const on = b.state === "on";
  const blocked = b.callers.filter((c) => !c.in);
  const outside = Object.entries(b.outside);
  const letIn = (ns: string) => {
    setBusy(true); setErr(undefined);
    envApi.saveSetting("ORG_NETWORK_POLICY_NAMESPACES", [...b.namespaces, ns].join(",")).then(() => { setBusy(false); reload(); }, (e) => { setBusy(false); setErr(e); });
  };
  const appOf = (sys: string) => [...world.systems.values()].find((s) => s.app === sys)?.id ?? sys;
  return (
    <>
      <div>
        <h3>{t("The wall of {org}", { org: b.org })}</h3>
        <h2>{on ? t("The wall is up") : t("The land is marked, the wall is down")}</h2>
        <p className="small muted" style={{ margin: 0 }}>{on
          ? t("Each app's namespace lets in only its own organization's apps and what comes through a zaguán. It holds where the cluster's network enforces it.")
          : t("The boundary between organizations is off: any namespace reaches the apps. The stones mark where the wall would stand.")}</p>
      </div>
      <div>
        <h3>{t("Zaguanes: who comes in")}</h3>
        <div className="u-ticks">
          {b.ingress && <div className={sel?.kind === "zaguan" && sel.id === b.ingress ? "u-pick" : undefined}><b className="mono">{b.ingress}</b> <span className="small muted">{t("the ingress: public traffic")}</span></div>}
          <div className={sel?.kind === "zaguan" && sel.id === b.platform ? "u-pick" : undefined}><b className="mono">{b.platform}</b> <span className="small muted">{t("rendimiento: release and uptime checks")}</span></div>
          {b.namespaces.map((ns) => <div key={ns} className={sel?.kind === "zaguan" && sel.id === ns ? "u-pick" : undefined}><b className="mono">{ns}</b> <span className="small muted">{t("listed")}</span></div>)}
          {b.cidrs.map((c) => <div key={c}><b className="mono">{c}</b> <span className="small muted">{t("address range")}</span></div>)}
        </div>
      </div>
      <div>
        <h3>{t("Trancas: calls from outside")}</h3>
        {b.callersPending && <Esqueleto><Hueso className="esq-renglon" w="70%" /></Esqueleto>}
        {!b.callersPending && blocked.length === 0 && <p className="small muted" style={{ margin: 0 }}>{t("Nothing outside points at these apps. rendimiento reads it from the workloads' environment, not from traffic.")}</p>}
        <div className="u-ticks">
          {blocked.map((c) => (
            <div key={c.namespace} className={sel?.kind === "tranca" && sel.id === c.namespace ? "u-pick" : undefined}>
              <b className="mono">{c.namespace}</b> <span className="small" style={{ color: "var(--bad)" }}>{on ? t("stopped") : t("would be stopped")}</span>
              <div className="small muted">{t("calls {what}", { what: c.calls.join(", ") })}</div>
              {session.operator && <button disabled={busy} onClick={() => letIn(c.namespace)}>{t("Let it in")}</button>}
            </div>
          ))}
        </div>
        <ErrorBox error={err} />
      </div>
      {(outside.length > 0 || b.outsidePending) && (
        <div>
          <h3>{t("Outside the wall")}</h3>
          {b.outsidePending && <Esqueleto><Hueso className="esq-renglon" w="60%" /></Esqueleto>}
          <div className="u-ticks">
            {outside.map(([app, why]) => (
              <div key={app}><button className="link" onClick={() => goApp(appOf(app))}>{app}</button> <span className="small muted">{outsideWhy(why, b.nodes[app])}</span></div>
            ))}
          </div>
        </div>
      )}
      {Object.keys(b.lan).length > 0 && (
        <p className="small muted" style={{ margin: 0 }}>{t("Yellow postigos are ports open to the local network: {list}.", { list: Object.entries(b.lan).map(([a, s]) => `${a} (${s.join(", ")})`).join("; ") })}</p>
      )}
      {session.operator && <Link className="small" to="/environment">{t("Change it in Environment → Platform settings")}</Link>}
    </>
  );
}

function BarrioPanel({ b, goApp }: { b: BarrioInfo; goApp: (id: string) => void }) {
  return (
    <>
      <div><h2>{barrioTitle(b)}</h2><p className="small muted" style={{ margin: 0 }}>{barrioKind(b)}. {t("Tap a pueblo to see what comes in and goes out; tap it twice to go in.")}</p></div>
      <Figures list={[[t("Coming in from outside"), b.perMinute ? rate(b.perMinute) : "—"], [t("Failing"), b.perMinute ? pct(b.errors) : "—", b.errors >= 0.05 ? "bad" : undefined], ["p50", b.p50 ? ms(b.p50) : "—"], [t("Slowest p95"), b.p95 ? ms(b.p95) : "—", b.p95 && b.p95 >= 500 ? "slow" : undefined]]} />
      <Attention list={b.systems.filter((s) => s.status === "slow" || s.status === "bad")} goApp={goApp} />
      <div>
        <h3>{t("Pueblos")}</h3>
        <div className="u-ticks">
          {b.systems.map((s) => <Tick key={s.id} name={systemTitle(s)} sub={t("{n} services", { n: s.nodes.length })} n={s} onClick={() => goApp(s.id)} />)}
        </div>
      </div>
    </>
  );
}

/** The calls of a pueblo or a house grouped by who is at the other end, each group a road that opens. */
interface Camino { id: string; out: boolean; name: string; n: Numbers; edges: UniverseEdge[]; walking: number; app?: string }
function caminosOf(ins: UniverseEdge[], outs: UniverseEdge[], far: (id: string) => string, name: (far: string) => string, walking: (id: string, n: Numbers) => number, me: string, world: World): Camino[] {
  const group = (edges: UniverseEdge[], out: boolean) => {
    const by = new Map<string, UniverseEdge[]>();
    for (const e of edges) { const k = far(out ? e.to : e.from); by.set(k, [...(by.get(k) ?? []), e]); }
    return [...by].map(([k, es]): Camino => { const n = combine(es); return { id: `${out} ${k}`, out, name: name(k), n, edges: es, walking: walking(out ? `${me}>${k}` : `${k}>${me}`, n), app: world.systems.has(k) ? k : undefined }; })
      .sort((a, b) => b.n.perMinute - a.n.perMinute || a.name.localeCompare(b.name));
  };
  return [...group(ins, false), ...group(outs, true)];
}

function Caminos({ list, world, setSel, goApp }: { list: Camino[]; world: World; setSel: (p?: Pick) => void; goApp: (id: string) => void }) {
  return (
    <div>
      <h3>{t("Roads")} · {list.length}</h3>
      {!list.length && <p className="u24-nota">{t("No known connections.")}</p>}
      {list.map((c) => (
        <details key={c.id} className={`u24-camino u-${c.n.status}`}>
          <summary>
            {c.out ? trazos.sale : trazos.entra}
            <span><b>{c.out ? t("To {name}", { name: c.name }) : t("From {name}", { name: c.name })}</b>
              <small>{c.n.perMinute ? <>{t("{n} calls/min", { n: Math.round(c.n.perMinute * 10) / 10 })} · {tn(c.walking, "{n} traveler", "{n} travelers")}</> : t("not measured")}</small></span>
            <strong>{(c.n.status === "slow" || c.n.status === "bad") && trazos.alerta}{c.n.status === "bad" && c.n.errors >= 0.05 ? t("{pct} failing", { pct: pct(c.n.errors) }) : c.n.p95 ? ms(c.n.p95) : "—"}</strong>
            {trazos.abre}
          </summary>
          {c.n.perMinute > 0 && <p className="u24-nota">{t("Failing")}: {pct(c.n.errors)} · p50 {c.n.p50 ? ms(c.n.p50) : "—"} · p95 {c.n.p95 ? ms(c.n.p95) : "—"}</p>}
          <EdgeRows edges={c.edges} world={world} side="both" setSel={setSel} />
          {c.app && <button className="u24-enlace" onClick={() => goApp(c.app!)}>{t("Go to {name}", { name: c.name })} →</button>}
        </details>
      ))}
    </div>
  );
}

const versions = new Map<string, Promise<Release | undefined>>();
/** An app's version in production: its latest release. Only said when it can be read. */
function Version({ app, before }: { app: string; before?: string }) {
  const [r, setR] = useState<Release>();
  useEffect(() => {
    let live = true;
    setR(undefined);
    if (!versions.has(app)) {
      versions.set(app, api.releases(app).then((l) => l[0], () => undefined));
      setTimeout(() => versions.delete(app), 60000);
    }
    void versions.get(app)!.then((x) => live && setR(x));
    return () => { live = false; };
  }, [app]);
  if (!r && !before) return null;
  return <p className="u24-nota">{before}{before && r && " · "}{r && <>{t("Version #{n}", { n: r.number })} · <code>{r.sha.slice(0, 7)}</code></>}</p>;
}

function Lectura({ n, win }: { n: Numbers; win: UniverseWindow }) {
  if (!n.p95) return <p className="u24-lectura nada">{t("No measured calls in this period.")}</p>;
  return <p className="u24-lectura"><b>{ms(n.p95)}</b><span>{t("p95 latency")}<br />{t(windows.find((w) => w.id === win)!.label)}</span></p>;
}

function SystemPanel({ s, world, inside, enter, goApp, setSel, win, people }: {
  s: SystemInfo; world: World; inside?: boolean; enter: (id: string, sel?: Pick) => void; goApp: (id: string) => void; setSel: (p?: Pick) => void; win: UniverseWindow; people: Map<string, number>;
}) {
  const far = (id: string) => (id === "internet" ? "internet" : world.systemOf.get(id) ?? id);
  const name = (k: string) => (k === "internet" ? t("Internet") : world.systems.has(k) ? systemTitle(world.systems.get(k)!) : k);
  const roads = caminosOf(s.ins, s.outs, far, name, (id, n) => (inside ? undefined : people.get(id)) ?? travelers(n.perMinute), s.id, world);
  const live = s.nodes.flatMap((n) => n.public ?? [])[0];
  const wrong = s.status === "slow" || s.status === "bad" ? [...s.nodes].sort((a, b) => trouble(world.nodes.get(b.id)!) - trouble(world.nodes.get(a.id)!))[0] : undefined;
  const names = s.nodes.slice(0, 4).map((n) => n.name).join(" · ") + (s.nodes.length > 4 ? ` · +${s.nodes.length - 4}` : "");
  return (
    <>
      <div>
        <div className="u24-fila"><span className="u24-que">{inside ? t("You are in this pueblo") : s.kind === "app" ? t("Picked pueblo") : t("Deployed another way")}</span><Badge s={s.status} /></div>
        <h2>{systemTitle(s)}</h2>
        {s.kind === "app" && s.app && <Version app={s.app} />}
      </div>
      <Lectura n={s} win={win} />
      <div className="u24-entrar">
        {!inside && <button className="u24-boton" onClick={() => enter(s.id)}>{t("Go into the pueblo")}{trazos.casa}</button>}
        <small>{names}</small>
        {wrong && <button className="u24-enlace mal" onClick={() => enter(s.id, { kind: "node", id: wrong.id })}>{t("Look into it")} →</button>}
      </div>
      <Caminos list={roads} world={world} setSel={setSel} goApp={goApp} />
      <details className="u24-pliegue" open={inside}>
        <summary>{t("Services")}</summary>
        <div className="u-ticks">
          {s.nodes.map((n) => { const nn = world.nodes.get(n.id)!; return <Tick key={n.id} name={n.name} sub={`${t(kindLabel[n.kind])}${n.catalog ? ` · ${t("{ready} of {pods} pods ready", { ready: n.ready, pods: n.pods })}` : ""}`} n={nn} onClick={() => enter(s.id, { kind: "node", id: n.id })} />; })}
        </div>
      </details>
      <details className="u24-pliegue">
        <summary>{t("Its calls in numbers")}</summary>
        <div className="stack">
          <Figures list={figures(s)} />
          <div><h4 className="u-h">{t("What comes in and what goes out")}</h4><Sankey s={s} world={world} goApp={goApp} /></div>
          <div><h4 className="u-h">{t("Latency of what comes in")}</h4><Latency n={s} /></div>
        </div>
      </details>
      {(s.kind === "app" && s.app || live) && (
        <div className="u24-salidas">
          {s.kind === "app" && s.app && <Link to={`/apps/${s.app}`}>{t("Open app")} ↗</Link>}
          {live && <a href={live} target="_blank" rel="noreferrer">{t("Live")} ↗</a>}
        </div>
      )}
    </>
  );
}
/** How much a house needs looking at: down first, then failing, then slow. */
const trouble = (n: UniverseNode & Numbers) => (n.health && !n.health.up ? 1e9 : 0) + n.errors * 1e6 + (n.p95 ?? 0);

function NodePanel({ n, world, setSel, goApp, traces, win }: { n: UniverseNode & Numbers; world: World; setSel: (p?: Pick) => void; goApp: (id: string) => void; traces: boolean; win: UniverseWindow }) {
  const calls = [...world.edges.values()].filter((e) => e.from === n.id), by = [...world.edges.values()].filter((e) => e.to === n.id);
  const sys = n.system ? world.systems.get(n.system) : undefined, observed = traces && (n.kind === "service" || n.kind === "workload");
  const roads = caminosOf(by, calls, (id) => id, (id) => nodeName(id, world), (_, x) => travelers(x.perMinute), n.id, world);
  const about = [sys && systemTitle(sys), n.language].filter(Boolean).join(" · ");
  const ready = n.ready >= n.pods && n.pods > 0;
  return (
    <>
      <div>
        <div className="u24-fila"><span className="u24-que">{t(kindLabel[n.kind])}</span><Badge s={n.status} /></div>
        <h2>{n.name}</h2>
        {sys?.kind === "app" && sys.app ? <Version app={sys.app} before={about} /> : about && <p className="u24-nota">{about}</p>}
      </div>
      <Lectura n={n} win={win} />
      {(n.health || n.catalog) && (
        <div className="u24-caja">
          {n.health && (
            <p>
              <span className={`badge ${n.health.up ? "ok" : "bad"}`}>{n.health.up ? t("Up") : t("Down")}</span>{" "}
              {[n.health.insideMs && t("inside {ms} ms", { ms: n.health.insideMs }), n.health.publicMs && t("public {ms} ms", { ms: n.health.publicMs }), timeAgo(n.health.at)].filter(Boolean).join(" · ")}
            </p>
          )}
          {n.health?.error && <p className="u-bad">{n.health.error}</p>}
          {n.catalog && <p>{!n.health && <span className={`badge ${ready ? "ok" : "warn"}`}>{ready ? t("Ready") : t("Not ready")}</span>} {t("{ready} of {pods} pods ready", { ready: n.ready, pods: n.pods })}</p>}
        </div>
      )}
      {n.catalog && <Link className="u24-boton" to={`/services/${n.id}`}>{t("Open in Services")} →</Link>}
      {n.public?.map((u) => <a key={u} className="u24-liga" href={u} target="_blank" rel="noreferrer">{u} ↗</a>)}
      <Caminos list={roads} world={world} setSel={setSel} goApp={goApp} />
      {observed && <details className="u24-pliegue u24-solicitudes" open><summary>{t("Recent requests")}</summary><Requests service={n.id} /></details>}
      {observed && <details className="u24-pliegue"><summary>{t("What it does")}</summary><div className="stack"><Spans service={n.id} win={win} /></div></details>}
      <details className="u24-pliegue">
        <summary>{t("Its calls in numbers")}</summary>
        <div className="stack"><Figures list={figures(n)} /><div><h4 className="u-h">{t("Latency")}</h4><Latency n={n} /></div></div>
      </details>
    </>
  );
}

const spanStatus = (s: UniverseSpan): Status => (s.errors >= 0.05 ? "bad" : (s.p95Ms ?? 0) >= 500 ? "slow" : "ok");
const spanGroups: { kinds: UniverseSpan["kind"][]; title: string; empty?: string }[] = [
  { kinds: ["internal"], title: "Its own moments", empty: "No moments of its own yet: mark them with tramo() from the observa libraries." },
  { kinds: ["server"], title: "Routes it serves" },
  { kinds: ["client", "producer", "consumer"], title: "Calls and queries it makes" },
];

/**
 * What a service does, from its traces: its own moments (the observa
 * libraries' tramos), the routes it serves and the calls it makes. A row
 * opens its latency over the period.
 */
function Spans({ service, win }: { service: string; win: UniverseWindow }) {
  const [spans, setSpans] = useState<UniverseSpan[]>();
  const [failed, setFailed] = useState<string>();
  const [open, setOpen] = useState<string>();
  const [all, setAll] = useState<Record<string, boolean>>({});
  useEffect(() => {
    let live = true;
    setSpans(undefined); setFailed(undefined); setOpen(undefined); setAll({});
    universeApi.spans(service, win)
      .then((r) => { if (!live) return; setSpans(r.spans); if (r.metricsError) setFailed(r.metricsError); })
      .catch((e: Error) => live && setFailed(e.message));
    return () => { live = false; };
  }, [service, win]);
  if (failed && !spans?.length) return <p className="small muted" style={{ margin: 0 }}>{t("Latency could not be read from the metrics store: {error}", { error: failed })}</p>;
  if (!spans) return <EsqRenglones n={6} />;
  return (
    <>
      {spanGroups.map((g) => {
        const list = spans.filter((s) => g.kinds.includes(s.kind));
        if (!list.length && !g.empty) return null;
        const shown = all[g.title] ? list : list.slice(0, 6);
        return (
          <div key={g.title}>
            <h3>{t(g.title)}</h3>
            {!list.length && <p className="small muted" style={{ margin: 0 }}>{g.empty && t(g.empty)}</p>}
            <div className="u-ticks">
              {shown.map((s) => {
                const k = s.kind + ":" + s.name, nums: Numbers = { perMinute: s.perMinute, errors: s.errors, p50: s.p50Ms, p95: s.p95Ms, trend: s.trend, p50Trend: s.p50Trend, p95Trend: s.p95Trend, status: spanStatus(s) };
                return (
                  <div key={k}>
                    <Tick name={s.name} sub={[s.p95Ms ? `p95 ${ms(s.p95Ms)}` : "", s.errors > 0 ? t("{pct} failing", { pct: pct(s.errors) }) : ""].filter(Boolean).join(" · ")} n={nums} onClick={() => setOpen(open === k ? undefined : k)} />
                    {open === k && <div className="u-open"><Latency n={nums} /></div>}
                  </div>
                );
              })}
            </div>
            {list.length > shown.length && <button className="link small" onClick={() => setAll({ ...all, [g.title]: true })}>{t("Show all {n}", { n: list.length })}</button>}
          </div>
        );
      })}
    </>
  );
}

export const reasonLabel: Record<KeptTrace["reason"], string> = { error: "it failed", slow: "it was slow", sample: "in the sample" };

/**
 * The requests the traces service kept that went through a service, newest
 * first; each opens its waterfall.
 */
function Requests({ service }: { service: string }) {
  const [errorsOnly, setErrorsOnly] = useState(false);
  const [list, setList] = useState<KeptTrace[]>();
  const [failed, setFailed] = useState<string>();
  useEffect(() => {
    let live = true;
    setList(undefined); setFailed(undefined);
    universeApi.traces(service, errorsOnly)
      .then((r) => live && setList(r.traces))
      .catch((e: Error) => live && setFailed(e.message));
    return () => { live = false; };
  }, [service, errorsOnly]);
  return (
    <div>
      <label className="small muted"><input type="checkbox" checked={errorsOnly} onChange={(e) => setErrorsOnly(e.target.checked)} /> {t("Only the failed ones")}</label>
      {failed && <p className="small muted" style={{ margin: 0 }}>{failed}</p>}
      {!list && !failed && <Esqueleto className="stack" >{Array.from({ length: 5 }, (_, i) => <Hueso key={i} h={34} r={8} />)}</Esqueleto>}
      {list && !list.length && <p className="small muted" style={{ margin: 0 }}>{t("None kept yet. The traces service keeps every request that fails or is slow, and one in ten of the rest, for a week.")}</p>}
      <div className="u-reqs">
        {list?.slice(0, 12).map((r) => (
          <Link key={r.id} to={`/universe/requests/${r.id}`} className="u-req">
            <span className={`badge ${r.error ? "bad" : r.reason === "slow" ? "warn" : "ok"}`}>{t(reasonLabel[r.reason])}</span>
            <span className="u-req-name">{r.name}</span>
            <span className="small muted">{ms(r.durationUs / 1000)} · {timeAgo(r.startedAt)}</span>
          </Link>
        ))}
      </div>
    </div>
  );
}

function nodeName(id: string, world: World) {
  if (id === "internet") return t("Internet");
  const n = world.nodes.get(id);
  return n?.system ? `${n.system}/${n.name}` : n?.name ?? id;
}

function EdgeRows({ title, edges, world, side, setSel }: { title?: string; edges: UniverseEdge[]; world: World; side: "in" | "out" | "both"; setSel: (p?: Pick) => void }) {
  return (
    <div>
      {title && <h3>{title}</h3>}
      <div className="u-ticks">
        {edges.map((e) => {
          const nums = combine([e]);
          const name = side === "both" ? `${nodeName(e.from, world)} → ${nodeName(e.to, world)}` : nodeName(side === "in" ? e.from : e.to, world);
          return <Tick key={edgeId(e)} name={name} sub={nums.p95 ? `p95 ${ms(nums.p95)}` : e.sources.map((s) => t(sourceLabel[s])).join(", ")} n={nums} onClick={() => setSel({ kind: "road", id: edgeId(e) })} />;
        })}
      </div>
    </div>
  );
}

function EdgeList({ title, lead, edges, world, side, setSel, empty, after }: {
  title: string; lead?: string; edges: UniverseEdge[]; world: World; side: "in" | "out"; setSel: (p?: Pick) => void; empty?: string; after?: React.ReactNode;
}) {
  const nums = combine(edges);
  return (
    <>
      <div><h2>{title}</h2>{lead && <p className="small muted" style={{ margin: 0 }}>{lead}</p>}</div>
      {edges.length ? <><Figures list={figures(nums)} /><EdgeRows title={t("Connections")} edges={edges} world={world} side={side} setSel={setSel} /></> : <p className="small muted">{empty}</p>}
      {after && <div className="row">{after}</div>}
    </>
  );
}

function EdgePanel({ e, world, goApp }: { e: UniverseEdge; world: World; goApp: (id: string) => void }) {
  const nums = combine([e]);
  const fs = e.from === "internet" ? undefined : world.systemOf.get(e.from), ts = world.systemOf.get(e.to);
  return (
    <>
      <div>
        <h3>{t("Road")}</h3>
        <h2>{nodeName(e.from, world)} → {nodeName(e.to, world)}</h2>
        <Badge s={nums.status} />
      </div>
      <Figures list={figures(nums)} />
      <div className="small">
        <div><span className="muted">{t("How it is known")}:</span> {e.sources.map((s) => t(sourceLabel[s])).join(", ")}</div>
        {e.env && <div><span className="muted">{t("Address in")}</span> <code>{e.env}</code></div>}
        {e.hosts?.map((h) => <div key={h}><a href={h} target="_blank" rel="noreferrer">{h}</a></div>)}
      </div>
      <div><h3>{t("Latency")}</h3><Latency n={nums} /></div>
      <div className="row">
        {fs && fs !== ts && <button onClick={() => goApp(fs)}>{t("Go to {name}", { name: fs })}</button>}
        {ts && <button onClick={() => goApp(ts)}>{t("Go to {name}", { name: ts })}</button>}
      </div>
    </>
  );
}

function RoadPanel({ r, world, setSel, goApp }: { r: Road; world: World; setSel: (p?: Pick) => void; goApp: (id: string) => void }) {
  const between = r.id.startsWith("b:");
  const name = (id: string) => {
    const k = id.replace(/^b:/, "");
    if (k === "internet") return t("Internet");
    const b = world.barrios.get(k);
    return between && b ? barrioTitle(b) : k;
  };
  return (
    <>
      <div>
        <h3>{between ? t("Road between barrios") : t("Road")}</h3>
        <h2>{name(r.from)} → {name(r.to)}</h2>
        <Badge s={r.status} />
      </div>
      <Figures list={figures(r)} />
      <div><h3>{t("Latency")}</h3><Latency n={r} /></div>
      <EdgeRows title={tn(r.parts.length, "Made of {n} connection", "Made of {n} connections")} edges={r.parts} world={world} side="both" setSel={setSel} />
      {!between && (
        <div className="row">
          {r.from !== "internet" && <button onClick={() => goApp(r.from)}>{t("Go to {name}", { name: r.from })}</button>}
          <button onClick={() => goApp(r.to)}>{t("Go to {name}", { name: r.to })}</button>
        </div>
      )}
    </>
  );
}
