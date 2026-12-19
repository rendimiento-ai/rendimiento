// The village of the Universe, shared by its two drawings (maqueta2d.ts, flat,
// and maqueta3d.ts): what it shows, its colors, where everything goes and the
// labels. Every app is a pueblo on a green valley with a river; its services
// are houses, a database a well (pozo) and a cache a clay jar (cántaro); the
// connections are roads of earth, with travelers going from the caller to the
// callee: more of them for more calls, slower for more latency.
//
// The page owns what is shown (the level and the picked thing); the drawings
// only lay it out and say what was clicked.
import { t } from "../i18n";

export type Status = "none" | "ok" | "slow" | "bad";
export type NodeKind = "service" | "postgres" | "redis" | "workload" | "external" | "internet";

export interface MapNode { id: string; name: string; kind: NodeKind; lang?: string; status: Status }
/** `sub` is what its label says under the name: its latency, or what is wrong. */
export interface MapPueblo { id: string; title: string; status: Status; perMinute: number; p95?: number; sub?: string; nodes: MapNode[] }
export interface MapBarrio { id: string; title: string; tone: number; status: Status; perMinute: number; pueblos: MapPueblo[] }
/** A road between two barrios, pueblos or nodes ("internet" for visitors). */
export interface MapRoad { id: string; from: string; to: string; perMinute: number; p50?: number; status: Status }
/**
 * The boundary between organizations, drawn as a wall of adobe around the organization's barrios: zaguanes for what it lets
 * in, a red tranca where a call from outside is stopped (or would be, with it off), a stone fence around each pueblo it
 * covers (broken where it does not), little postigos for ports open to the LAN, and a xoloitzcuintle by the gate that
 * sleeps, or barks when there is a tranca.
 */
export interface MapBarda {
  on: boolean;
  gates: { id: string; title: string; sub: string }[];
  trancas: { id: string; title: string; sub: string }[];
  /** Each pueblo it can cover: inside or not (why goes to the panel), and its ports open to the LAN. */
  fences: Map<string, { inside: boolean; lan: number }>;
}
export interface MapModel {
  barda?: MapBarda;
  barrios: MapBarrio[];
  barrioRoads: MapRoad[];
  puebloRoads: MapRoad[];
  nodeRoads: MapRoad[];
  /** The pueblo each node belongs to. */
  puebloOf: Map<string, string>;
}
export type Level = "region" | "barrio" | "pueblo";
export type HitKind = "barrio" | "pueblo" | "node" | "road" | "internet" | "arch" | "sign" | "barda" | "zaguan" | "tranca";
export interface Pick { kind: HitKind; id: string }
export interface MapView { level: Level; barrio?: string; pueblo?: string; sel?: Pick }
/** What the page asks of a drawing of the village, in 2D or in 3D; it tells the page its zoom, in percent of the whole view. */
export interface Engine {
  set(model: MapModel, view: MapView): void;
  zoom(f: number): void;
  fit(): void;
  /** Turns the village, in degrees; only the 3D one turns. */
  turn?(deg: number): void;
  destroy(): void;
}

export const INTERNET = "internet";
const RANK: Record<Status, number> = { none: 0, ok: 1, slow: 2, bad: 3 };
export const worst = (list: Status[]): Status => list.reduce<Status>((w, s) => (RANK[s] > RANK[w] ? s : w), "none");

/** Calls per minute, short: "12/min", "1.2k/min". */
export function rate(n: number) {
  if (n >= 1000) return t("{n}k/min", { n: Math.round(n / 100) / 10 });
  return t("{n}/min", { n: n >= 10 ? Math.round(n) : Math.round(n * 10) / 10 });
}
export const ms = (n: number) => (n >= 1000 ? `${Math.round(n / 100) / 10} s` : `${Math.round(n)} ms`);

/** True when the page should hold still (the switch in the top bar, or the device setting). */
export const still = () => document.documentElement.dataset.motion === "off" || !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
/** True at night: chosen in the top bar, or following a dark device. */
export function isNight() {
  const th = document.documentElement.dataset.theme;
  return th ? th === "night" : !!window.matchMedia?.("(prefers-color-scheme: dark)").matches;
}

// The village's own colors, by day and by night; the rest comes from the page's tokens.
const DAY = {
  sky1: "#FDF8EF", sky2: "#F2E3C8", ground: "#F3E7D2", plaza: "#E8D6B8", wallL: "#EFE1CB", wallR: "#E0CDB0",
  roof: "#B5532A", roofD: "#8F3F1E", road: "#C9AF8E", roadEdge: "#F9F1E4", flow: "#E8890C", window: "#6B5444cc", cantera: "#D9A88A", water: "#23408E",
  tones: ["#8E1B2C", "#D6246E", "#3E7B3A", "#23408E", "#B5532A", "#6B1E4A", "#E8890C"], outskirts: "#8C7B6B",
  leaf: "#4F7F3A", leafL: "#79A653", trunk: "#7A5232", cal: "#F6F0E4", iron: "#2F4A3A", skin: ["#8D5B3E", "#B57F55", "#6E452E"],
};
const NIGHT = {
  sky1: "#0D0A24", sky2: "#1C1F55", ground: "#1D1840", plaza: "#2A2350", wallL: "#45366A", wallR: "#362A55",
  roof: "#8A3B5A", roofD: "#642842", road: "#4E4178", roadEdge: "#2A2350", flow: "#F2C14E", window: "#FFC864", cantera: "#7B5A86", water: "#2E5BD0",
  tones: ["#E0607A", "#F06AA6", "#7FC27A", "#7C9BEA", "#E58A5C", "#C36BA0", "#F2A93B"], outskirts: "#8F84A8",
  leaf: "#264B3A", leafL: "#3A6A4C", trunk: "#3B2B3A", cal: "#9C92B8", iron: "#7A8CB0", skin: ["#6E4A3A", "#8A6248", "#55382C"],
};
export type Palette = typeof DAY & { ok: string; slow: string; bad: string; text: string; muted: string; surface: string; border: string; accent: string; rosa: string; maiz: string; nopal: string; anil: string; teja: string; grana: string; cempasuchil: string };

export interface P { x: number; y: number }
export const clamp = (v: number, a: number, b: number) => Math.max(a, Math.min(b, v));
export function hash(s: string) { let h = 2166136261; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619); } return h >>> 0; }

/** A CSS color as #rrggbb (#rgb, #rrggbb, #rrggbbaa or rgb()); undefined when it is not one of those. */
export function hexOf(css: string): string | undefined {
  const c = css.trim();
  let m = /^#([0-9a-f]{3})$/i.exec(c);
  if (m) return "#" + [...m[1]].map((x) => x + x).join("").toLowerCase();
  m = /^#([0-9a-f]{6})(?:[0-9a-f]{2})?$/i.exec(c);
  if (m) return "#" + m[1].toLowerCase();
  m = /^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)/i.exec(c);
  if (m) return "#" + m.slice(1, 4).map((x) => Math.min(255, +x).toString(16).padStart(2, "0")).join("");
  return undefined;
}

/** a, moved k of the way to b (two #rrggbb colors). */
export function mixHex(a: string, b: string, k: number) {
  const n = (h: string) => { const v = parseInt(h.slice(1, 7), 16); return [(v >> 16) & 255, (v >> 8) & 255, v & 255]; };
  const x = n(a), y = n(b);
  return "#" + x.map((c, i) => Math.round(c + (y[i] - c) * k).toString(16).padStart(2, "0")).join("");
}

type Town = Record<"sky1" | "sky2" | "ground" | "plaza" | "wallL" | "wallR" | "roof" | "roofD" | "road" | "roadEdge" | "flow" | "cantera" | "outskirts", string>;
/**
 * The town's ground, sky, walls, roofs and roads for a family of colors
 * (data-tema), made from its tokens: `v` reads one (bg, surface, surface-2,
 * border, muted, accent, wall-band, cempasuchil). The classic papel picado
 * keeps the village's own colors; a token missing or not a color keeps them too.
 */
export function townOf(v: (k: string) => string, night: boolean): Town | undefined {
  const k = ["bg", "surface", "surface-2", "border", "muted", "accent", "wall-band", "cempasuchil"].map((x) => hexOf(v(x)));
  if (k.some((x) => !x)) return undefined;
  const [bg, surface, s2, border, muted, accent, band, flor] = k as string[];
  if (!night) {
    const roof = band;
    return {
      sky1: mixHex(surface, bg, 0.5), sky2: shade(s2, -0.05), ground: s2, plaza: shade(border, -0.06),
      wallL: mixHex(surface, s2, 0.6), wallR: shade(s2, -0.1), roof, roofD: shade(roof, -0.25),
      road: mixHex(border, muted, 0.35), roadEdge: surface, flow: flor, cantera: mixHex(border, accent, 0.25), outskirts: muted,
    };
  }
  const roof = mixHex(band, accent, 0.3);
  return {
    sky1: shade(bg, -0.4), sky2: shade(s2, 0.04), ground: mixHex(bg, s2, 0.6), plaza: mixHex(s2, border, 0.7),
    wallL: mixHex(border, muted, 0.3), wallR: mixHex(border, muted, 0.15), roof, roofD: shade(roof, -0.3),
    road: mixHex(border, muted, 0.35), roadEdge: s2, flow: flor, cantera: mixHex(border, accent, 0.3), outskirts: muted,
  };
}

/** The village's colors for day or night, with the page's own tokens; with a family of colors chosen, its town too. */
export function palette(night: boolean): Palette {
  const cs = getComputedStyle(document.documentElement), v = (k: string) => cs.getPropertyValue("--" + k).trim();
  const town = document.documentElement.dataset.tema ? townOf(v, night) : undefined;
  return { ...(night ? NIGHT : DAY), ...town, ok: v("ok"), slow: v("warn"), bad: v("bad"), text: v("text"), muted: v("muted"), surface: v("surface"), border: v("border"), accent: v("accent"),
    rosa: v("rosa"), maiz: v("maiz"), nopal: v("nopal"), anil: v("anil"), teja: v("teja"), grana: v("grana"), cempasuchil: v("cempasuchil") };
}

/** The valley's colors, by day and by night; a family of colors tints them with its town's. */
const VALLEY_DAY = {
  skyA: "#86C6DE", skyB: "#CDE6D9", cloud: "#FFF8E4", sun: "#FFD36A", hillA: "#9AB9A8", hillB: "#669074", grass: "#B6CC86", grassL: "#C9D897", grassD: "#9FB871",
  field: "#DBAF5E", fieldL: "#F6D47A", bank: "#F3D79B", river: "#5FB4B3", ripple: "#C9F1DC", reed: "#8FAE72",
  earth: "#F4D1A0", earthL: "#FFEBBE", earthD: "#B97F52", stroke: "#8E4A30", plate: "#EDC998", shade: "#2441311f",
  round: ["#4B8658", "#6AA156", "#5A8A48", "#91B656"], pine: ["#2D6A53", "#4A8B5D"], trunk: "#76502E",
  walls: ["#FFE6A6", "#FFDCCB", "#CFE8DF", "#F5E3F0", "#FFEFD0"], wallR: "#C99A6B", roof: "#D2603A", roofL: "#EC8854", roofD: "#8E3F28", roofs: ["#D2603A", "#2F9488"], glass: "#5E4742", frame: "#FFF6DC", door: "#6F3A22",
  stone: "#D9A374", stoneD: "#B47B52", water: "#66C0C2", tag: "#FFFBEC", tagText: "#3D2616", tagLine: "#C9B08C", pickTag: "#422837", pickText: "#FFFEF2", pickSub: "#FFDC83",
};
export type Valley = typeof VALLEY_DAY;
const VALLEY_NIGHT: Valley = {
  ...VALLEY_DAY,
  skyA: "#1A2350", skyB: "#39406B", cloud: "#6F759A", sun: "#FFF0BE", hillA: "#62757A", hillB: "#3F5A58", grass: "#5B8062", grassL: "#678B68", grassD: "#4E7057",
  field: "#6F7F3F", fieldL: "#8A9549", bank: "#8A9B72", river: "#4E6E90", ripple: "#A9C6DE", reed: "#4D6C54",
  earth: "#E6C394", earthL: "#F7DDAE", earthD: "#9A6A49", stroke: "#7A3F2C", plate: "#D9B383", shade: "#10182e40",
  round: ["#2F5E55", "#3F7560", "#34634E", "#4F8358"], pine: ["#24484F", "#33605A"], trunk: "#4C3A34",
  walls: ["#F1D595", "#E9C3B8", "#B9D3CF", "#DAC8DC", "#EBD9BA"], wallR: "#A77C5C", roof: "#B95238", roofL: "#D4764C", roofD: "#753525", roofs: ["#B95238", "#2A7F79"], glass: "#FFD06A", stone: "#C59068", stoneD: "#966548", water: "#5FA9BF",
};
export function valley(P: Palette, night: boolean): Valley {
  const v = night ? VALLEY_NIGHT : VALLEY_DAY;
  if (!document.documentElement.dataset.tema) return v;
  const tint = (c: string, by: string, k: number) => mixHex(c, hexOf(by) ?? c, k);
  return {
    ...v, skyA: tint(tint(v.skyA, P.sky2, 0.35), P.roof, 0.18), skyB: tint(v.skyB, P.sky1, 0.5), grass: tint(v.grass, P.ground, 0.25), grassL: tint(v.grassL, P.ground, 0.3), grassD: tint(v.grassD, P.ground, 0.2),
    roof: P.roof, roofL: shade(hexOf(P.roof) ?? v.roof, 0.25), roofD: P.roofD, roofs: [P.roof, tint(P.roof, v.roofs[1], 0.6)],
  };
}

// ---- where everything goes ----

export type PlaceKind = "pueblo" | "node" | "internet" | "arch" | "sign" | "fountain" | "presidencia" | "zaguan" | "tranca";
/** A thing on the map, standing on (x, y), `s` times its usual size. */
export interface Place {
  kind: PlaceKind; id: string; x: number; y: number; s: number; title: string; sub?: string; status: Status;
  pueblo?: MapPueblo; node?: MapNode; barrio?: string; tone: number;
}
export interface Way { road: MapRoad; a: P; b: P; c: P; w: number; travelers: number }
/** The wall's rectangle and, on its top and bottom sides, the gaps its gates and trancas stand in. */
export interface Wall { x0: number; y0: number; x1: number; y1: number; top: number[]; bottom: number[]; xolo?: P }
export interface Plan { W: number; H: number; sky: number; k: number; places: Place[]; river: P[]; wall?: Wall }

/** How many walk a road, for its calls per minute: more calls, more people, up to a crowd that still fits. */
export const travelers = (perMinute: number) => (perMinute > 0 ? clamp(Math.round(2.25 * Math.sqrt(perMinute)), 1, 14) : 0);
/** One in four goes on horseback. */
export const riders = (n: number) => Math.floor((n + 1) / 4);
export const isRider = (i: number) => i % 4 === 2;
const CROWD = 110;

const jitter = (id: string, k: number) => ((hash(id + k) % 1000) / 1000 - 0.5) * 2;

/** The columns that let n cells of at least cw × ch show biggest in a map of this shape, and the map's width then. */
function grid(n: number, aspect: number, base: number, cw: number, ch: number, extra: number) {
  let best = { cols: 1, W: Infinity };
  for (let cols = 1; cols <= Math.max(1, n); cols++) {
    const W = Math.max(base, cols * cw, (Math.ceil(n / cols) * ch + extra) * aspect);
    if (W < best.W - 1) best = { cols, W };
  }
  return best;
}

const shape = (aspect: number) => (aspect < 0.95 ? { base: 400, cw: 172, ch: 150, sky: 76 } : { base: 880, cw: 200, ch: 170, sky: 92 });

function riverAt(W: number, y: number, lift: number): P[] {
  return Array.from({ length: 7 }, (_, i) => ({ x: -40 + (i * (W + 80)) / 6, y: y + [10, 14, -14, -8, 12, -4, -12][i] * lift }));
}

/** Every pueblo in the valley, the organization's first (inside its wall, when it has one) and what is deployed another way below. */
export function planWorld(m: MapModel, aspect: number): Plan {
  const { base, cw, ch, sky } = shape(aspect);
  const order = [...m.barrios.filter((b) => b.tone >= 0), ...m.barrios.filter((b) => b.tone < 0)];
  const all = order.flatMap((b) => b.pueblos.map((p) => ({ p, b })));
  const barda = m.barda, net = m.puebloRoads.some((r) => r.from === INTERNET);
  const ours = all.filter((x) => x.b.tone >= 0), theirs = all.filter((x) => x.b.tone < 0);
  type Cell = (typeof all)[number] | "internet" | "fountain";
  const first: Cell[] = [...(net && !barda ? ["internet" as const] : []), ...ours], split = !!barda && ours.length > 0;
  const cells = split ? first.length + theirs.length : first.length + theirs.length;
  const strip = barda ? 104 : 0, foot = split ? 44 + (theirs.length ? 34 : 0) : 0;
  const g = grid(Math.max(cells, 1), aspect, base, cw, ch, sky + strip + foot + 30);
  // A second group starts its own row, which can take one more than the grid counted.
  const groups: Cell[][] = split ? [first, theirs] : [[...first, ...theirs]];
  const rows = groups.flatMap((list, gi) => {
    const out: { gi: number; cells: Cell[] }[] = [];
    for (let i = 0; i < list.length; i += g.cols) out.push({ gi, cells: list.slice(i, i + g.cols) });
    return out;
  });
  const W = Math.max(g.W, (rows.length * ch + sky + strip + foot + 30) * aspect), H = W / aspect;
  const lastOurs = rows.filter((r) => r.gi === 0).pop();
  if (all.length && lastOurs && lastOurs.cells.length < g.cols && (rows.length > 1 || lastOurs.cells.length > 1)) lastOurs.cells.splice(Math.ceil(lastOurs.cells.length / 2), 0, "fountain");
  const top = sky + strip, rh = (H - top - foot - 24) / Math.max(1, rows.length), k = clamp(880 / W, 0.5, 1) * (aspect < 0.95 ? 0.95 : 1);
  const big = all.length <= 2 ? 1.35 : 1;
  const places: Place[] = [];
  const bottomOurs = top + rows.filter((r) => r.gi === 0).length * rh + 8;
  rows.forEach((row, ri) => {
    const n = row.cells.length, cell = W / n;
    row.cells.forEach((c, i) => {
      const id = typeof c === "string" ? c : c.p.id;
      const x = (i + 0.5) * cell + jitter(id, 1) * Math.min(26, cell * 0.08);
      const y = top + (row.gi ? foot : 0) + ri * rh + rh * (barda ? 0.56 : 0.5) + (n > 1 ? (i % 2 ? 1 : -1) * rh * 0.07 : 0) + jitter(id, 2) * rh * 0.04;
      if (c === "internet") places.push({ kind: "internet", id: INTERNET, x, y, s: 0.95 * big, title: t("Internet"), sub: t("Public entrance"), status: "none", tone: 0 });
      else if (c === "fountain") places.push({ kind: "fountain", id: "fountain", x, y, s: 0.9, title: "", status: "none", tone: 0 });
      else {
        places.push({ kind: "pueblo", id: c.p.id, x, y, s: big * clamp(0.9 + Math.log10(c.p.perMinute + 1) * 0.08, 0.9, 1.1), title: c.p.title, sub: c.p.sub, status: c.p.status, pueblo: c.p, barrio: c.b.id, tone: c.b.tone });
      }
    });
  });
  let wall: Wall | undefined;
  if (barda && split) {
    const x0 = 16, x1 = W - 16, y0 = sky + strip - 34, y1 = bottomOurs;
    const spread = (n: number, from: number, to: number) => Array.from({ length: n }, (_, i) => from + ((to - from) * (i + 0.5)) / n);
    const gx = spread(barda.gates.length, net ? 110 : x0 + 10, x1 - 20), tx = spread(barda.trancas.length, x0 + 40, x1 - 20);
    barda.gates.forEach((z, i) => places.push({ kind: "zaguan", id: z.id, x: gx[i], y: y0, s: 1, title: z.title, sub: z.sub, status: "ok", tone: 0 }));
    barda.trancas.forEach((z, i) => places.push({ kind: "tranca", id: z.id, x: tx[i], y: y1, s: 1, title: z.title, sub: z.sub, status: "bad", tone: 0 }));
    wall = { x0, y0, x1, y1, top: gx, bottom: tx, xolo: tx.length ? { x: tx[0] + 46, y: y1 + 18 } : gx.length ? { x: gx[0] + 44, y: y0 + 24 } : undefined };
  }
  if (barda && net) places.push({ kind: "internet", id: INTERNET, x: 62, y: sky + strip - 44, s: 0.62, title: t("Internet"), status: "none", tone: 0 });
  const cut = rows.length > 1 ? top + Math.floor(rows.length / 2) * rh : H - 66;
  return { W, H, sky, k, places, river: riverAt(W, cut + (rows.length > 1 ? 6 : 0), rows.length > 1 ? 1 : 0.6), wall };
}

/** A pueblo from within: its arch, its services in the order the calls go through them, and a signpost per app it calls. */
export function planInside(m: MapModel, p: MapPueblo, aspect: number): Plan {
  const { base, cw, ch, sky } = shape(aspect), wide = aspect >= 0.95;
  const ids = new Set(p.nodes.map((n) => n.id));
  const within = m.nodeRoads.filter((r) => ids.has(r.from) && ids.has(r.to) && r.from !== r.to);
  const from = m.nodeRoads.filter((r) => ids.has(r.to) && !ids.has(r.from));
  const layer = new Map(p.nodes.map((n) => [n.id, 0]));
  for (let i = 0; i < 4; i++) for (const r of within) if (layer.get(r.to)! <= layer.get(r.from)! && layer.get(r.from)! < 3) layer.set(r.to, layer.get(r.from)! + 1);
  const out = new Map<string, { to: string; status: Status; perMinute: number }>();
  for (const r of m.nodeRoads) {
    if (!ids.has(r.from) || ids.has(r.to)) continue;
    const to = r.to === INTERNET ? INTERNET : m.puebloOf.get(r.to) ?? r.to, s = out.get(to) ?? { to, status: "none" as Status, perMinute: 0 };
    s.status = worst([s.status, r.status]); s.perMinute += r.perMinute;
    out.set(to, s);
  }
  const callers = [...new Set(from.map((r) => (r.from === INTERNET ? t("Internet") : m.puebloOf.get(r.from) ?? r.from)))];
  const kinds: Record<NodeKind, string> = { service: t("Service"), workload: t("Job or worker"), postgres: "PostgreSQL", redis: "Redis", external: t("Outside the cluster"), internet: t("Internet") };
  const lang: Record<string, string> = { node: "JS", python: "Python", java: "Java", go: "Go" };
  const stop = (kind: PlaceKind, id: string, title: string, sub: string | undefined, status: Status, o: Partial<Place> = {}): Place => ({ kind, id, x: 0, y: 0, s: 1, title, sub, status, tone: 0, ...o });
  const steps: Place[][] = [[stop("arch", p.id, t("Zaguán"), callers.length > 2 ? t("{list} and {n} more", { list: callers.slice(0, 2).join(", "), n: callers.length - 2 }) : callers.join(", ") || t("Nobody comes in"), "none")]];
  const most = wide ? 4 : 2;
  const push = (list: Place[]) => { for (let i = 0; i < list.length; i += most) steps.push(list.slice(i, i + most)); };
  for (let l = 0; l <= 3; l++) {
    push(p.nodes.filter((n) => layer.get(n.id) === l).sort((a, b) => a.name.localeCompare(b.name))
      .map((n) => stop("node", n.id, n.name, n.kind === "service" && n.lang && lang[n.lang] ? `${kinds.service} · ${lang[n.lang]}` : kinds[n.kind], n.status, { node: n })));
  }
  push([...out.values()].sort((a, b) => a.to.localeCompare(b.to)).map((s) => stop("sign", s.to, s.to === INTERNET ? t("Internet") : s.to, s.perMinute ? rate(s.perMinute) : t("Way out"), s.status)));
  const across = Math.max(...steps.map((s) => s.length));
  const cols = wide ? steps.length : across, rows = wide ? across : steps.length;
  const W = Math.max(base, cols * cw, (sky + rows * ch + 40) * aspect), H = W / aspect, top = sky + 24, room = H - top - 46;
  const places: Place[] = [];
  // One alone in its step goes up and down the valley rather than along a line.
  const sway = [0.06, -0.24, 0.1, 0.27, -0.2, 0.16, -0.1, 0.24];
  steps.forEach((list, i) => list.forEach((pl, j) => {
    const along = (i + 0.5) / steps.length, side = list.length === 1 ? 0.5 + (wide ? sway[i % 8] : sway[i % 8] * 0.9) : (j + 0.5) / list.length + (i % 2 ? 0.04 : -0.04);
    pl.x = (wide ? along : side) * W; pl.y = top + (wide ? side : along) * room + 22;
    places.push(pl);
  }));
  // The presidencia, where there is room for it: it means nothing.
  const free = [[0.12, 0.86], [0.88, 0.86], [0.5, 0.9], [0.12, 0.2], [0.88, 0.2]].map(([u, v]) => ({ x: u * W, y: top + v * room + 22 }))
    .find((q) => places.every((o) => Math.hypot(o.x - q.x, (o.y - q.y) * 1.3) > 190));
  if (free) places.push(stop("presidencia", "presidencia", "", undefined, "none", free));
  return { W, H, sky, k: clamp(880 / W, 0.55, 1), places, river: riverAt(W, sky + (H - sky) * 0.5, 1.4) };
}

/** The roads a view shows. From above, with many pueblos, only the busiest (and the picked pueblo's) so the valley stays readable. */
export function roadsOf(m: MapModel, v: MapView): MapRoad[] {
  if (v.level === "pueblo") {
    return m.nodeRoads.filter((r) => m.puebloOf.get(r.from) === v.pueblo || m.puebloOf.get(r.to) === v.pueblo);
  }
  const known = new Set(m.barrios.flatMap((b) => b.pueblos.map((p) => p.id)));
  const picked = v.sel?.kind === "pueblo" ? v.sel.id : undefined;
  const list = m.puebloRoads.filter((r) => known.has(r.to) && (r.from === INTERNET || known.has(r.from)));
  const most = (l: MapRoad[], n: number) => {
    if (l.length <= n) return l;
    const keep = new Set([...l].sort((a, b) => b.perMinute - a.perMinute).slice(0, n).map((r) => r.id));
    return l.filter((r) => keep.has(r.id) || r.to === picked || r.from === picked || (v.sel?.kind === "road" && v.sel.id === r.id));
  };
  return [...most(list.filter((r) => r.from === INTERNET), 8), ...most(list.filter((r) => r.from !== INTERNET), 36)];
}

/** Who walks each of these roads; with a crowd, fewer on every one, in proportion. */
export function crowd(roads: MapRoad[]): Map<string, number> {
  const n = new Map(roads.map((r) => [r.id, travelers(r.perMinute)])), all = [...n.values()].reduce((s, x) => s + x, 0);
  if (all > CROWD) for (const [id, x] of n) n.set(id, x && Math.max(1, Math.round((x * CROWD) / all)));
  return n;
}

export const along = (w: { a: P; b: P; c: P }, k: number): P => ({
  x: (1 - k) ** 2 * w.a.x + 2 * (1 - k) * k * w.c.x + k * k * w.b.x, y: (1 - k) ** 2 * w.a.y + 2 * (1 - k) * k * w.c.y + k * k * w.b.y,
});

/** The roads as curves between their places, each bent to keep away from the pueblos it passes. */
export function waysOf(plan: Plan, m: MapModel, v: MapView): Way[] {
  const at = new Map(plan.places.map((p) => [`${p.kind}:${p.id}`, p]));
  const inside = v.level === "pueblo", roads = roadsOf(m, v), many = crowd(roads);
  const gate = m.barda && at.get(`zaguan:${m.barda.gates[0]?.id}`);
  const end = (id: string, out: boolean) => {
    if (!inside) return id === INTERNET ? gate ?? at.get(`internet:${INTERNET}`) : at.get(`pueblo:${id}`);
    const n = at.get(`node:${id}`);
    if (n) return n;
    return out ? at.get(`sign:${id === INTERNET ? INTERNET : m.puebloOf.get(id) ?? id}`) : at.get(`arch:${v.pueblo}`);
  };
  const ways: Way[] = [];
  for (const road of roads) {
    const a = end(road.from, false), b = end(road.to, true);
    if (!a || !b || a === b) continue;
    const dx = b.x - a.x, dy = b.y - a.y, others = plan.places.filter((p) => p !== a && p !== b && p.kind !== "zaguan" && p.kind !== "tranca");
    let best: Way | undefined, cost = Infinity;
    for (const bend of [0.15, -0.15, 0.3, -0.3, 0.46, -0.46]) {
      const w: Way = { road, a, b, c: { x: (a.x + b.x) / 2 - dy * bend, y: (a.y + b.y) / 2 + dx * bend }, w: 0, travelers: many.get(road.id) ?? 0 };
      let bad = Math.abs(bend) * 60;
      for (let i = 1; i < 12; i++) {
        const q = along(w, i / 12);
        if (q.x < 14 || q.x > plan.W - 14 || q.y < plan.sky + 12 || q.y > plan.H - 12) bad += 60;
        for (const o of others) bad += Math.max(0, 78 * plan.k - Math.hypot(q.x - o.x, (q.y - o.y + 8) * 1.25));
      }
      if (bad < cost) { cost = bad; best = w; }
    }
    best!.w = road.status === "none" ? 5 * plan.k : (15 + Math.log10(road.perMinute + 1) * 5) * Math.max(0.66, plan.k);
    ways.push(best!);
  }
  return ways;
}

export interface Tree { x: number; y: number; s: number; kind: number }
/** Trees wherever nothing else is. */
export function treesOf(plan: Plan, ways: Way[]): Tree[] {
  const out: Tree[] = [], lines = ways.map((w) => ({ w: w.w, pts: Array.from({ length: 13 }, (_, i) => along(w, i / 12)) }));
  const n = Math.round(clamp(((plan.W * (plan.H - plan.sky)) / 7200) * plan.k, 30, 150));
  for (let i = 0; i < n; i++) {
    const h = hash(`tree${i}`), x = ((h % 997) / 997) * plan.W, y = plan.sky + 14 + ((hash(`row${i}`) % 991) / 991) * (plan.H - plan.sky - 18);
    if (plan.places.some((p) => Math.abs(p.x - x) < 74 * plan.k * p.s + 10 && y > p.y - 78 * plan.k * p.s && y < p.y + 66 * plan.k * p.s)) continue;
    if (plan.river.some((q, j) => j > 0 && distSeg(x, y - 4, plan.river[j - 1], q) < 36)) continue;
    if (lines.some((l) => l.pts.some((q, j) => j > 0 && distSeg(x, y, l.pts[j - 1], q) < l.w / 2 + 14))) continue;
    if (plan.wall && (Math.abs(y - plan.wall.y0) < 40 || Math.abs(y - plan.wall.y1) < 34 || x < 30 || x > plan.W - 30)) continue;
    out.push({ x, y, s: (0.62 + ((h >>> 10) % 40) / 100) * plan.k, kind: (h >>> 4) % 4 });
  }
  return out.sort((a, b) => a.y - b.y);
}

/** Where everyone is on a road at a time (seconds), from the caller to the callee: the more it takes to answer, the longer they take. */
export function walkersOf(w: Way, time: number): { at: P; right: boolean; step: number; i: number }[] {
  if (!w.travelers) return [];
  const len = Math.hypot(w.b.x - w.a.x, w.b.y - w.a.y), lap = clamp(9 * Math.sqrt(((w.road.p50 ?? 60) + 20) / 60), 6, 48) * clamp(len / 240, 0.6, 2.2);
  const phase = (hash(w.road.id) % 1000) / 1000;
  return Array.from({ length: w.travelers }, (_, i) => {
    const k = (time / lap + (i + phase) / w.travelers) % 1, at = along(w, k), next = along(w, Math.min(1, k + 0.02)), prev = along(w, Math.max(0, k - 0.02));
    return { at, right: next.x >= prev.x, step: k * len, i: i + (hash(w.road.id) % 7) * 4 };
  });
}

/** A label under a place, in screen space; `id` is its place's, for taps. */
export interface Label { id: string; p: P; title: string; sub?: string; status: Status; picked?: boolean; small?: boolean; prio: number; alpha?: number }
export interface Box { id: string; x: number; y: number; w: number; h: number }
const FONT = "'Nunito Sans', system-ui, sans-serif";

/** Draws the labels, the most important first, moving or skipping any that would cover another; says where each one is. */
export function drawLabels(ctx: CanvasRenderingContext2D, labels: Label[], W: number, H: number, V: Valley): Box[] {
  const placed: Box[] = [];
  for (const L of [...labels].sort((a, b) => b.prio - a.prio)) {
    const wrong = L.status === "slow" || L.status === "bad";
    const title = (wrong ? "⚠ " : "") + (L.title.length > 24 ? L.title.slice(0, 23) + "…" : L.title);
    const f1 = `700 ${L.small ? 12 : 14}px ${FONT}`, f2 = `750 ${L.small ? 10 : 11}px ${FONT}`;
    ctx.font = f1;
    const tw = ctx.measureText(title).width;
    ctx.font = f2;
    const sw = L.sub ? ctx.measureText(L.sub).width : 0;
    const w = Math.max(tw, sw) + (L.small ? 14 : 20), h = (L.small ? 20 : 24) + (L.sub ? (L.small ? 12 : 15) : 0);
    let x = L.p.x - w / 2;
    const y = L.p.y;
    if (x > W || y > H || x + w < 0 || y + h < 0) continue;
    if (L.p.x > 0 && L.p.x < W) x = clamp(x, 4, Math.max(4, W - w - 4));
    if (!L.picked && placed.some((r) => x < r.x + r.w + 3 && x + w + 3 > r.x && y < r.y + r.h + 3 && y + h + 3 > r.y)) continue;
    placed.push({ id: L.id, x, y, w, h });
    ctx.save();
    ctx.globalAlpha = L.alpha ?? 1;
    ctx.shadowColor = "#3014123d"; ctx.shadowBlur = 5; ctx.shadowOffsetY = 2;
    ctx.beginPath(); ctx.roundRect(x, y, w, h, 9);
    ctx.fillStyle = L.picked ? V.pickTag : V.tag; ctx.fill();
    ctx.shadowColor = "transparent";
    ctx.lineWidth = 1; ctx.strokeStyle = L.picked ? V.pickTag : L.status === "bad" ? "#B3261E" : L.status === "slow" ? "#A86A0A" : V.tagLine; ctx.stroke();
    if (L.picked) { ctx.beginPath(); ctx.roundRect(x + 2.5, y + 2.5, w - 5, h - 5, 7); ctx.strokeStyle = V.pickText; ctx.stroke(); }
    ctx.textAlign = "center"; ctx.textBaseline = "top"; ctx.fillStyle = L.picked ? V.pickText : V.tagText; ctx.font = f1;
    ctx.fillText(title, x + w / 2, y + (L.small ? 4 : 5));
    if (L.sub) { ctx.font = f2; ctx.fillStyle = L.picked ? V.pickSub : L.status === "bad" ? "#A3201A" : L.status === "slow" ? "#7D4B00" : V.tagText; ctx.fillText(L.sub, x + w / 2, y + (L.small ? 18 : 22)); }
    ctx.restore();
  }
  return placed;
}

/** Lightens (k > 0) or darkens (k < 0) a #rrggbb color. */
export function shade(hex: string, k: number) {
  const n = parseInt(hex.slice(1, 7), 16), f = (v: number) => Math.round(k < 0 ? v * (1 + k) : v + (255 - v) * k);
  return "#" + [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => f(v).toString(16).padStart(2, "0")).join("");
}

export function distSeg(px: number, py: number, a: P, b: P) {
  const dx = b.x - a.x, dy = b.y - a.y, l = dx * dx + dy * dy || 1, k = clamp(((px - a.x) * dx + (py - a.y) * dy) / l, 0, 1);
  return Math.hypot(px - (a.x + k * dx), py - (a.y + k * dy));
}
