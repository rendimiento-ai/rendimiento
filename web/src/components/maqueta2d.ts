// The valley drawn flat on a canvas. What holds still (the land, the roads,
// the houses) is drawn once on two canvases of its own, one behind the
// travelers and one before them, and again only when the view changes; each
// frame then draws just those two, the people between them and the labels.
import { t } from "../i18n";
import {
  INTERNET, clamp, distSeg, drawLabels, hash, isNight, isRider, palette, planInside, planWorld, shade, still, treesOf, valley, walkersOf, waysOf,
  type Box, type Engine, type HitKind, type Label, type MapModel, type MapView, type P, type Palette, type Pick, type Place, type Plan, type Tree, type Valley, type Way,
} from "./maqueta";
import { arch, at, bunting, curve, flowers, fountain, house, jar, oval, poly, presidencia, rider, signpost, tree, walker, WALKERS, well, xolo } from "./maqueta-piezas";

interface Cam { x: number; y: number; z: number }
const MAX = 5;
const FRAME = 1000 / 30; // people walk as well at 30 a second, for half the work

export class Maqueta implements Engine {
  private ctx: CanvasRenderingContext2D;
  private W = 0;
  private H = 0;
  private dpr = 1;
  private cam: Cam = { x: 0, y: 0, z: 1 };
  private tween?: { from: Cam; to: Cam; t0: number };
  private frameId = 0;
  private last = 0;
  private seen = true;
  private P!: Palette;
  private V!: Valley;
  private night = false;
  private model?: MapModel;
  private view: MapView = { level: "region" };
  private plan?: Plan;
  private ways: Way[] = [];
  private trees: Tree[] = [];
  private back = document.createElement("canvas");
  private front = document.createElement("canvas");
  private stale = true;
  private people = new Map<string, HTMLCanvasElement>();
  private boxes: Box[] = [];
  private pointers = new Map<number, P>();
  private drag?: { x: number; y: number; moved: boolean };
  private pinch?: number;
  private lastTap = { id: "", t: 0 };
  private cleanup: (() => void)[] = [];

  constructor(private canvas: HTMLCanvasElement, private onPick: (p: Pick | null, twice: boolean) => void, private onZoom: (percent: number) => void = () => {}) {
    this.ctx = canvas.getContext("2d")!;
    this.readTheme();
    const obs = new MutationObserver(() => this.readTheme());
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-tema", "data-motion"] });
    const mq = window.matchMedia?.("(prefers-color-scheme: dark)"), onMq = () => this.readTheme();
    mq?.addEventListener("change", onMq);
    const ro = new ResizeObserver(() => this.resize());
    ro.observe(canvas);
    // Out of sight, nobody walks.
    const io = new IntersectionObserver((e) => { this.seen = e[e.length - 1].isIntersecting; this.wake(); });
    io.observe(canvas);
    this.cleanup.push(() => obs.disconnect(), () => mq?.removeEventListener("change", onMq), () => ro.disconnect(), () => io.disconnect());
    // The labels' font may come after the first drawing.
    void document.fonts?.ready.then(() => this.wake());
    this.listen();
    this.resize();
  }

  destroy() {
    cancelAnimationFrame(this.frameId);
    this.cleanup.forEach((f) => f());
  }

  set(model: MapModel, view: MapView) {
    const before = this.view, fresh = model !== this.model;
    const moved = before.level !== view.level || before.barrio !== view.barrio || before.pueblo !== view.pueblo;
    this.model = model;
    this.view = view;
    const newPlace = !this.plan || (before.level === "pueblo") !== (view.level === "pueblo") || before.pueblo !== view.pueblo;
    if (fresh || newPlace) this.layout(); else this.routes();
    if (newPlace) { const to = this.home(); this.fly(to, { ...to, z: to.z * 1.25 }); }
    else if (moved) this.fly(this.home());
  }

  zoom(f: number) { this.zoomAt(f, this.W / 2, this.H / 2); }
  fit() { this.fly(this.home()); }

  // ---- layout and camera ----

  private layout() {
    if (!this.model || !this.W) return;
    const aspect = this.W / this.H, p = this.view.level === "pueblo" ? this.model.barrios.flatMap((b) => b.pueblos).find((x) => x.id === this.view.pueblo) : undefined;
    this.plan = p ? planInside(this.model, p, aspect) : planWorld(this.model, aspect);
    this.routes();
  }
  private routes() {
    if (!this.plan || !this.model) return;
    this.ways = waysOf(this.plan, this.model, this.view);
    this.trees = treesOf(this.plan, this.ways);
    this.redraw();
  }
  private home(): Cam {
    const p = this.plan;
    if (!p) return { x: 0, y: 0, z: 1 };
    const mine = this.view.level === "barrio" ? p.places.filter((q) => q.kind === "pueblo" && q.barrio === this.view.barrio) : [];
    if (!mine.length) return { x: p.W / 2, y: p.H / 2, z: 1 };
    const xs = mine.map((q) => q.x), ys = mine.map((q) => q.y), x0 = Math.min(...xs) - 130, x1 = Math.max(...xs) + 130, y0 = Math.min(...ys) - 120, y1 = Math.max(...ys) + 90;
    return this.held({ x: (x0 + x1) / 2, y: (y0 + y1) / 2, z: clamp(Math.min(p.W / (x1 - x0), p.H / (y1 - y0)), 1, 2.4) });
  }
  /** The valley always fills the canvas. */
  private held(c: Cam): Cam {
    const p = this.plan!, z = clamp(c.z, 1, MAX), w = p.W / z / 2, h = p.H / z / 2;
    return { x: clamp(c.x, w, p.W - w), y: clamp(c.y, h, p.H - h), z };
  }
  private look(c: Cam) {
    this.cam = this.held(c);
    // At the whole view a finger still scrolls the page; closer, it moves the map.
    this.canvas.style.touchAction = this.cam.z > 1.01 ? "none" : "pan-y";
    this.onZoom(Math.round(this.cam.z * 100));
    this.redraw();
  }
  private fly(to: Cam, from?: Cam) {
    if (!this.plan) return;
    if (from) this.cam = this.held(from);
    if (still()) { this.tween = undefined; this.look(to); return; }
    this.tween = { from: { ...this.cam }, to, t0: performance.now() };
    this.wake();
  }
  private stepTween(now: number) {
    const tw = this.tween;
    if (!tw) return;
    const k = clamp((now - tw.t0) / 600, 0, 1), e = 1 - (1 - k) ** 3, z = Math.exp(Math.log(tw.from.z) + (Math.log(tw.to.z) - Math.log(tw.from.z)) * e);
    if (k >= 1) this.tween = undefined;
    this.look({ x: tw.from.x + (tw.to.x - tw.from.x) * e, y: tw.from.y + (tw.to.y - tw.from.y) * e, z });
  }
  private get scale() { return (this.W / (this.plan?.W ?? 1)) * this.cam.z; }
  private toScreen(p: P): P { return { x: (p.x - this.cam.x) * this.scale + this.W / 2, y: (p.y - this.cam.y) * this.scale + this.H / 2 }; }
  private toWorld(x: number, y: number): P { return { x: (x - this.W / 2) / this.scale + this.cam.x, y: (y - this.H / 2) / this.scale + this.cam.y }; }
  private zoomAt(f: number, x: number, y: number) {
    if (!this.plan) return;
    this.tween = undefined;
    const p = this.toWorld(x, y), z = clamp(this.cam.z * f, 1, MAX), s = (this.W / this.plan.W) * z;
    this.look({ x: p.x - (x - this.W / 2) / s, y: p.y - (y - this.H / 2) / s, z });
  }
  private resize() {
    const r = this.canvas.getBoundingClientRect(), dpr = Math.min(2, window.devicePixelRatio || 1);
    if (!r.width || !r.height || (r.width === this.W && r.height === this.H && dpr === this.dpr)) return;
    this.W = r.width; this.H = r.height; this.dpr = dpr;
    for (const c of [this.canvas, this.back, this.front]) { c.width = Math.round(this.W * dpr); c.height = Math.round(this.H * dpr); }
    this.layout();
    this.tween = undefined;
    if (this.plan) this.look(this.home());
    // Sizing a canvas empties it: draw now, not a blank until the next frame.
    this.draw(performance.now());
  }
  private readTheme() {
    this.night = isNight();
    this.P = palette(this.night);
    this.V = valley(this.P, this.night);
    this.redraw();
  }

  // ---- input ----

  private listen() {
    const c = this.canvas;
    const pos = (e: PointerEvent | WheelEvent) => { const r = c.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top }; };
    const down = (e: PointerEvent) => {
      const p = pos(e);
      this.pointers.set(e.pointerId, p);
      if (this.pointers.size === 1) this.drag = { ...p, moved: false };
      else { this.drag = undefined; const [a, b] = [...this.pointers.values()]; this.pinch = Math.hypot(a.x - b.x, a.y - b.y); }
      c.setPointerCapture(e.pointerId);
    };
    const move = (e: PointerEvent) => {
      const prev = this.pointers.get(e.pointerId), cur = pos(e);
      if (!prev) { c.classList.toggle("pointing", !!this.pick(cur.x, cur.y)); return; }
      if (this.pointers.size === 2 && this.pinch) {
        this.pointers.set(e.pointerId, cur);
        const [a, b] = [...this.pointers.values()], d = Math.hypot(a.x - b.x, a.y - b.y);
        this.zoomAt(d / this.pinch, (a.x + b.x) / 2, (a.y + b.y) / 2); this.pinch = d; return;
      }
      if (this.drag && (this.drag.moved || Math.hypot(cur.x - this.drag.x, cur.y - this.drag.y) > 5)) {
        this.drag.moved = true; this.tween = undefined; c.classList.add("dragging");
        this.look({ x: this.cam.x - (cur.x - prev.x) / this.scale, y: this.cam.y - (cur.y - prev.y) / this.scale, z: this.cam.z });
      }
      this.pointers.set(e.pointerId, cur);
    };
    const up = (e: PointerEvent) => {
      const wasDrag = this.drag?.moved, p = pos(e);
      this.pointers.delete(e.pointerId); c.classList.remove("dragging");
      if (this.pointers.size < 2) this.pinch = undefined;
      if (this.pointers.size === 0) {
        if (this.drag && !wasDrag && e.type === "pointerup") {
          const h = this.pick(p.x, p.y), now = performance.now(), key = h ? h.kind + ":" + h.id : "";
          const twice = !!h && this.lastTap.id === key && now - this.lastTap.t < 420;
          this.lastTap = { id: key, t: now };
          this.onPick(h ?? null, twice);
        }
        this.drag = undefined;
      }
    };
    const wheel = (e: WheelEvent) => {
      const dy = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaY;
      // With the whole valley in view, going further out scrolls the page.
      if (dy > 0 && this.cam.z <= 1.001) return;
      e.preventDefault();
      const p = pos(e);
      this.zoomAt(Math.exp(-clamp(dy, -60, 60) * 0.004), p.x, p.y);
    };
    const gesture = (e: Event) => e.preventDefault();
    c.addEventListener("pointerdown", down); c.addEventListener("pointermove", move);
    c.addEventListener("pointerup", up); c.addEventListener("pointercancel", up);
    c.addEventListener("wheel", wheel, { passive: false }); c.addEventListener("gesturestart", gesture);
    this.cleanup.push(() => {
      c.removeEventListener("pointerdown", down); c.removeEventListener("pointermove", move);
      c.removeEventListener("pointerup", up); c.removeEventListener("pointercancel", up);
      c.removeEventListener("wheel", wheel); c.removeEventListener("gesturestart", gesture);
    });
  }

  private pick(x: number, y: number): Pick | undefined {
    const p = this.plan;
    if (!p) return undefined;
    const as = (key: string): Pick => { const i = key.indexOf(":"); return { kind: key.slice(0, i) as HitKind, id: key.slice(i + 1) }; };
    const box = this.boxes.find((b) => x >= b.x && x <= b.x + b.w && y >= b.y && y <= b.y + b.h);
    if (box) return as(box.id);
    let best: string | undefined, bd = 1;
    for (const q of p.places) {
      if (q.kind === "fountain" || q.kind === "presidencia") continue;
      const s = this.toScreen({ x: q.x, y: q.y - (small(q) ? 8 : 26) * p.k }), r = Math.max(16, (small(q) ? 24 : 58) * q.s * p.k * this.scale), d = Math.hypot(x - s.x, y - s.y) / r;
      if (d < bd) { bd = d; best = `${q.kind}:${q.id}`; }
    }
    if (best) return as(best);
    bd = 12; // a road takes a tap a finger's width away
    for (const w of this.ways) {
      let a = this.toScreen(w.a);
      for (let i = 1; i <= 20; i++) {
        const k = i / 20, b = this.toScreen({ x: (1 - k) ** 2 * w.a.x + 2 * (1 - k) * k * w.c.x + k * k * w.b.x, y: (1 - k) ** 2 * w.a.y + 2 * (1 - k) * k * w.c.y + k * k * w.b.y }), d = distSeg(x, y, a, b);
        if (d < bd) { bd = d; best = `road:${w.road.id}`; }
        a = b;
      }
    }
    if (best) return as(best);
    if (p.wall) {
      const a = this.toScreen({ x: p.wall.x0, y: p.wall.y0 }), b = this.toScreen({ x: p.wall.x1, y: p.wall.y1 });
      const sides: [P, P][] = [[a, { x: b.x, y: a.y }], [{ x: b.x, y: a.y }, b], [{ x: a.x, y: b.y }, b], [a, { x: a.x, y: b.y }]];
      if (sides.some(([q, r]) => distSeg(x, y, q, r) < 12)) return { kind: "barda", id: "barda" };
    }
    return undefined;
  }

  // ---- drawing ----

  private redraw() { this.stale = true; this.wake(); }
  private wake() {
    if (!this.frameId) this.frameId = requestAnimationFrame((now) => this.frame(now));
  }
  private frame(now: number) {
    this.frameId = 0;
    if (this.tween || this.stale || now - this.last >= FRAME - 2) { this.last = now; this.draw(now); }
    if (this.tween || (this.seen && this.plan && !still())) this.wake();
  }

  private world(c: CanvasRenderingContext2D) {
    const k = this.scale * this.dpr;
    c.setTransform(k, 0, 0, k, this.dpr * (this.W / 2 - this.cam.x * this.scale), this.dpr * (this.H / 2 - this.cam.y * this.scale));
  }

  private draw(now: number) {
    if (!this.W) return;
    this.stepTween(now);
    const { ctx, dpr } = this, time = still() ? 0 : now / 1000;
    if (this.stale) { this.stale = false; this.drawBack(); this.drawFront(); }
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.drawImage(this.back, 0, 0);
    if (!this.plan) return;
    this.world(ctx);
    const focus = this.view.level === "barrio" ? this.view.barrio : undefined;
    const all = this.ways.flatMap((w) => walkersOf(w, time).map((q) => ({ ...q, far: this.faded(w, focus) }))).sort((a, b) => a.at.y - b.at.y);
    for (const q of all) { ctx.globalAlpha = q.far ? 0.35 : 1; this.person(q.at, q.i, q.right, q.step); }
    ctx.globalAlpha = 1;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.drawImage(this.front, 0, 0);
    this.world(ctx);
    for (const q of this.plan.places) if (q.kind === "fountain") at(ctx, q.x, q.y, q.s * this.plan.k, () => fountain(ctx, this.V, time));
    const dog = this.plan.wall?.xolo;
    if (dog) at(ctx, dog.x, dog.y, 1.1 * this.plan.k, () => xolo(ctx, this.model!.barda!.trancas.length > 0, time, this.night, t("woof!")));
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    this.boxes = drawLabels(ctx, this.labels(focus), this.W, this.H, this.V);
  }

  private faded(w: Way, focus?: string) {
    if (!focus) return false;
    const of = (id: string) => this.plan!.places.find((q) => q.kind === "pueblo" && q.id === id)?.barrio;
    return of(w.road.from) !== focus && of(w.road.to) !== focus;
  }
  private selected(kind: HitKind, id: string) { const s = this.view.sel; return !!s && s.kind === kind && s.id === id; }

  private labels(focus?: string): Label[] {
    const p = this.plan!, out: Label[] = [];
    for (const q of p.places) {
      if (!q.title) continue;
      const picked = this.selected(q.kind as HitKind, q.id), tiny = small(q) || (q.kind === "internet" && q.s < 0.7);
      const dim = !!focus && q.kind === "pueblo" && q.barrio !== focus;
      const below = q.kind === "tranca" ? 6 : q.kind === "zaguan" ? 5 : tiny ? 6 : 10;
      out.push({
        id: `${q.kind}:${q.id}`, p: this.toScreen({ x: q.x, y: q.y + below * p.k * q.s }), title: q.title, sub: q.sub, status: q.status, picked,
        small: tiny || p.places.length > 14 || (this.W < 500 && p.places.length > 7), prio: picked ? 20 : q.kind === "pueblo" || q.kind === "node" ? (dim ? 2 : 6 + (q.status === "bad" ? 2 : q.status === "slow" ? 1 : 0)) : q.kind === "tranca" ? 5 : 3, alpha: dim ? 0.6 : 1,
      });
    }
    return out;
  }

  private fresh(c: HTMLCanvasElement) {
    const g = c.getContext("2d")!;
    g.setTransform(1, 0, 0, 1, 0, 0);
    g.clearRect(0, 0, c.width, c.height);
    g.lineJoin = "round";
    return g;
  }

  /** The land, the river, the roads, the trees and the wall. */
  private drawBack() {
    const g = this.fresh(this.back), V = this.V, p = this.plan;
    const sky = g.createLinearGradient(0, 0, 0, this.back.height * 0.3);
    sky.addColorStop(0, V.skyA); sky.addColorStop(1, V.skyB);
    g.fillStyle = sky; g.fillRect(0, 0, this.back.width, this.back.height);
    if (!p) return;
    this.world(g);
    const { W, H, sky: y } = p, u = W / 880;
    if (this.night) for (let i = 0; i < 60; i++) { const h = hash(`star${i}`); g.globalAlpha = 0.4 + (h % 50) / 100; g.fillStyle = "#FFF6DC"; g.fillRect(((h % 997) / 997) * W, (((h >>> 9) % 97) / 97) * y * 0.8, 1.6 * p.k, 1.6 * p.k); }
    g.globalAlpha = 1;
    oval(g, W * 0.79, y * 0.36, 22 * p.k, 22 * p.k, V.sun);
    if (this.night) oval(g, W * 0.79 + 9 * p.k, y * 0.36 - 5 * p.k, 19 * p.k, 19 * p.k, V.skyA);
    g.globalAlpha = 0.75;
    for (const [cx, cy, cs] of [[0.1, 0.5, 1], [0.52, 0.34, 1.1], [0.9, 0.66, 0.8]]) at(g, W * cx, y * cy, cs * p.k, () => { for (const [dx, dy, r] of [[-22, 0, 10], [-8, -8, 14], [10, -6, 12], [24, 0, 9]]) oval(g, dx, dy, r * 1.3, r, V.cloud); g.fillStyle = V.cloud; g.fillRect(-30, 0, 60, 9); });
    g.globalAlpha = 1;
    const hills = (fill: string, pts: number[]) => {
      g.beginPath(); g.moveTo(-10, H);
      const q = pts.map((v, i) => ({ x: (W * i) / (pts.length - 1), y: y * v }));
      g.lineTo(-10, q[0].y); g.lineTo(q[0].x, q[0].y);
      for (let i = 1; i < q.length; i++) { const a = q[i - 1], b = q[i], m = (a.x + b.x) / 2; g.bezierCurveTo(m, a.y, m, b.y, b.x, b.y); }
      g.lineTo(W + 10, H); g.closePath(); g.fillStyle = fill; g.fill();
    };
    hills(V.hillA, [0.78, 0.3, 0.86, 0.5, 0.16, 0.62]);
    hills(V.hillB, [0.74, 0.92, 0.66, 0.44, 0.7, 0.8]);
    hills(V.grassL, [0.95, 0.86, 1, 0.92, 0.98]);
    // the land: lighter and darker slopes, and the milpas at its corners
    poly(g, [0, y * 1.5, W * 0.28, y * 1.02, W * 0.5, y * 1.9, W * 0.6, y * 1.16, W, y * 1.65, W, H, 0, H], V.grass);
    poly(g, [W, H * 0.74, W * 0.78, H * 0.9, W * 0.72, H, W, H], V.grassD);
    this.milpa(g, [0, H * 0.82, W * 0.16, H * 0.885, W * 0.26, H, 0, H]);
    this.milpa(g, [W, y * 1.1, W * 0.905, y * 1.34, W, y * 2.25]);
    for (let i = 0; i < 70; i++) {
      const h = hash(`grass${i}`), gx = ((h % 991) / 991) * W, gy = y * 1.3 + (((h >>> 10) % 911) / 911) * (H - y * 1.3), s = 2.6 * u * p.k;
      poly(g, [gx - s, gy - s, gx - s * 0.4, gy, gx + s * 0.4, gy, gx + s, gy - s, gx, gy - s * 0.4], V.grassD);
    }
    const water = (w: number, color: string, dash?: number[]) => { curve(g, p.river); g.strokeStyle = color; g.lineWidth = w * (0.7 + 0.3 * p.k); g.setLineDash(dash ?? []); g.stroke(); g.setLineDash([]); };
    water(58, V.reed); water(46, V.bank); water(37, V.river); water(2, V.ripple, [14, 26, 22, 60]);
    if (p.wall) this.wall(g);
    const focus = this.view.level === "barrio" ? this.view.barrio : undefined;
    const ways = [...this.ways].sort((a, b) => Number(this.selected("road", a.road.id)) - Number(this.selected("road", b.road.id)) || a.w - b.w);
    for (const w of ways) if (w.road.status === "none") { g.globalAlpha = this.faded(w, focus) ? 0.35 : 1; this.footpath(g, w); }
    for (const w of ways) if (w.road.status !== "none") { g.globalAlpha = this.faded(w, focus) ? 0.35 : 1; this.road(g, w); }
    for (const w of ways) { g.globalAlpha = this.faded(w, focus) ? 0.35 : 1; this.chevron(g, w); }
    g.globalAlpha = 1;
    for (const q of this.trees) at(g, q.x, q.y, q.s, () => tree(g, V, q.kind));
  }

  private milpa(g: CanvasRenderingContext2D, pts: number[]) {
    const V = this.V, p = this.plan!;
    g.save(); poly(g, pts, V.field); g.clip();
    g.strokeStyle = V.fieldL; g.lineWidth = 4 * p.k; g.beginPath();
    for (let x = -p.H; x < p.W * 1.4; x += 12 * p.k) { g.moveTo(x, 0); g.lineTo(x - p.H * 0.55 + p.H * 0.2, p.H); }
    g.stroke(); g.restore();
  }

  /** A road of earth: as wide as its calls; red when they fail, amber when they are slow. */
  private road(g: CanvasRenderingContext2D, w: Way) {
    const V = this.V, s = w.road.status, edge = s === "bad" ? "#B3261E" : s === "slow" ? "#C47A0C" : V.earthD;
    const line = (width: number, color: string, dash?: number[], cap: CanvasLineCap = "butt") => {
      g.beginPath(); g.moveTo(w.a.x, w.a.y); g.quadraticCurveTo(w.c.x, w.c.y, w.b.x, w.b.y);
      g.lineCap = cap; g.lineWidth = width; g.strokeStyle = color; g.setLineDash(dash ?? []); g.stroke(); g.setLineDash([]);
    };
    if (this.selected("road", w.road.id)) line(w.w + 13, this.P.accent, undefined, "round");
    line(w.w + (s === "ok" ? 4 : 6), edge, undefined, "round");
    line(w.w, V.earth, undefined, "round");
    line(w.w - 5, V.earthL, [2, 8]);
    line(2, edge, [8, 12]);
  }
  private footpath(g: CanvasRenderingContext2D, w: Way) {
    const line = (width: number, color: string) => {
      g.beginPath(); g.moveTo(w.a.x, w.a.y); g.quadraticCurveTo(w.c.x, w.c.y, w.b.x, w.b.y);
      g.lineCap = "round"; g.lineWidth = width; g.strokeStyle = color; g.setLineDash([w.w * 1.2, w.w * 2]); g.stroke(); g.setLineDash([]);
    };
    if (this.selected("road", w.road.id)) line(w.w + 6, this.P.accent);
    line(w.w + 2, this.V.earthD); line(w.w, this.V.earth);
  }
  /** Which way the calls go. */
  private chevron(g: CanvasRenderingContext2D, w: Way) {
    const k = 0.6, x = (1 - k) ** 2 * w.a.x + 2 * (1 - k) * k * w.c.x + k * k * w.b.x, y = (1 - k) ** 2 * w.a.y + 2 * (1 - k) * k * w.c.y + k * k * w.b.y;
    const a = Math.atan2((1 - k) * (w.c.y - w.a.y) + k * (w.b.y - w.c.y), (1 - k) * (w.c.x - w.a.x) + k * (w.b.x - w.c.x)), s = Math.max(4, w.w * 0.34);
    g.save(); g.translate(x, y); g.rotate(a); g.beginPath(); g.moveTo(-s * 0.8, -s); g.lineTo(s * 0.9, 0); g.lineTo(-s * 0.8, s);
    g.lineCap = "round"; g.lineWidth = Math.max(2, w.w * 0.15); g.strokeStyle = this.V.stroke; g.stroke(); g.restore();
  }

  /** The wall between organizations: adobe with a line of tiles, or only its boundary stones when it is off. */
  private wall(g: CanvasRenderingContext2D) {
    const p = this.plan!, b = this.model!.barda!, { x0, y0, x1, y1, top, bottom } = p.wall!, k = p.k, gap = 19 * k;
    const adobe = this.night ? "#A77050" : "#CF8F62", shadeOf = shade(adobe, -0.25), h = 13 * k;
    const pieces = (y: number, gaps: number[]) => {
      let from = x0;
      const out: [number, number][] = [];
      for (const q of [...gaps].sort((a, z) => a - z)) { if (q - gap > from) out.push([from, q - gap]); from = q + gap; }
      if (from < x1) out.push([from, x1]);
      return out.map(([a, z]) => [a, z, y] as const);
    };
    if (!b.on) {
      const stone = (x: number, y: number) => { oval(g, x + 1, y, 6 * k, 2.4 * k, this.V.shade); g.beginPath(); g.roundRect(x - 4 * k, y - 10 * k, 8 * k, 10 * k, 3 * k); g.fillStyle = this.V.frame; g.fill(); g.strokeStyle = this.V.stoneD; g.lineWidth = 1; g.stroke(); };
      for (const [a, z, y] of [...pieces(y0, top), ...pieces(y1, bottom)]) for (let x = a; x <= z; x += 46 * k) stone(x, y);
      for (let y = y0 + 40 * k; y < y1; y += 46 * k) { stone(x0, y); stone(x1, y); }
      return;
    }
    for (const x of [x0, x1]) { g.fillStyle = shadeOf; g.fillRect(x - 4 * k, y0 - h, 8 * k, y1 - y0); g.fillStyle = this.V.roof; g.fillRect(x - 5 * k, y0 - h - 2 * k, 10 * k, y1 - y0); g.fillStyle = this.V.roofL; g.fillRect(x - 1.5 * k, y0 - h, 3 * k, y1 - y0); }
    for (const [a, z, y] of [...pieces(y0, top), ...pieces(y1, bottom)]) {
      g.fillStyle = adobe; g.fillRect(a, y - h, z - a, h);
      g.fillStyle = shadeOf; g.fillRect(a, y - 3 * k, z - a, 3 * k);
      g.fillStyle = this.V.roof; g.fillRect(a - 2 * k, y - h - 4 * k, z - a + 4 * k, 5 * k);
      g.strokeStyle = this.V.roofL; g.lineWidth = 2 * k; g.setLineDash([2.4 * k, 3 * k]); g.beginPath(); g.moveTo(a, y - h - 1.6 * k); g.lineTo(z, y - h - 1.6 * k); g.stroke(); g.setLineDash([]);
    }
  }

  /** The pueblos, or the houses of one: before the people who come out of them. */
  private drawFront() {
    const g = this.fresh(this.front), p = this.plan;
    if (!p) return;
    this.world(g);
    const focus = this.view.level === "barrio" ? this.view.barrio : undefined;
    for (const q of [...p.places].sort((a, b) => a.y - b.y)) {
      g.globalAlpha = focus && q.kind === "pueblo" && q.barrio !== focus ? 0.4 : 1;
      at(g, q.x, q.y, q.s * p.k, () => this.place(g, q));
    }
    g.globalAlpha = 1;
  }

  private band(tone: number) { return tone < 0 ? this.P.outskirts : DAY_TONES[tone % DAY_TONES.length]; }

  /** The ground a place stands on; its edge is its health, thicker when something is wrong or it is picked. */
  private plate(g: CanvasRenderingContext2D, q: Place, rx: number) {
    const V = this.V, ry = rx * 0.3, picked = this.selected(q.kind as HitKind, q.id);
    if (picked) oval(g, 0, 0, rx + 6, ry + 4.5, undefined, this.night ? "#F2C14E" : "#8E1B2C", 4);
    const edge = q.status === "bad" ? "#B3261E" : q.status === "slow" ? "#C47A0C" : q.status === "ok" ? "#4E8A45" : V.earthD;
    oval(g, 0, 0, rx, ry, V.plate, edge, q.status === "none" ? 1.6 : q.status === "ok" ? 2.2 : 3.6);
  }

  private place(g: CanvasRenderingContext2D, q: Place) {
    const V = this.V;
    if (q.kind === "pueblo") return this.pueblo(g, q);
    if (q.kind === "internet" || q.kind === "arch") { this.plate(g, q, 62); g.translate(0, 2); return arch(g, V); }
    if (q.kind === "presidencia") return presidencia(g, V);
    if (q.kind === "sign") { this.plate(g, q, 58); return signpost(g, V, q.status === "bad" ? "#B3261E" : q.status === "slow" ? "#A86A0A" : "#CC7334"); }
    if (q.kind === "zaguan") {
      for (const x of [-17, 11]) { g.fillStyle = V.stone; g.fillRect(x, -24, 6, 26); g.fillStyle = V.stoneD; g.fillRect(x + 4.4, -24, 1.6, 26); }
      poly(g, [-21, -24, -17, -31, 17, -31, 21, -24], V.roof); g.fillStyle = V.roofD; g.fillRect(-21, -25, 42, 2);
      if (this.selected("zaguan", q.id)) oval(g, 0, 2, 22, 5, undefined, this.P.accent, 3);
      return;
    }
    if (q.kind === "tranca") {
      for (const x of [-16, 13]) { g.fillStyle = "#7A4430"; g.fillRect(x, -15, 3, 17); }
      g.fillStyle = "#B3261E"; g.fillRect(-18, -13, 36, 6);
      for (const x of [-12, 0, 12]) poly(g, [x - 3, -13, x + 1, -13, x - 1, -7, x - 5, -7], "#FFFBEC");
      if (this.selected("tranca", q.id)) oval(g, 0, 2, 22, 5, undefined, this.P.accent, 3);
      return;
    }
    if (q.kind !== "node") return;
    const n = q.node!, h = hash(n.id);
    this.plate(g, q, 62);
    if (n.kind === "postgres") { flowers(g, -50, 2, 4); flowers(g, 32, 2, 4); g.scale(1.05, 1.05); return well(g, V); }
    if (n.kind === "redis") { flowers(g, -48, 2, 4); flowers(g, 30, 2, 4); g.scale(1.1, 1.1); return jar(g, V); }
    const tall = n.kind === "workload";
    house(g, V, { w: tall ? 48 : 66, h: tall ? 66 : 48, wall: V.walls[h % 5], roof: V.roofs[(h >>> 3) % 3 === 0 ? 1 : 0], band: n.kind === "external" ? this.P.outskirts : DAY_TONES[(h >>> 5) % DAY_TONES.length], awning: !tall, balcony: tall, chimney: tall });
    flowers(g, -54, 3, 4); flowers(g, 26, 4, 4);
    if (this.selected("node", n.id) && q.s * this.plan!.k > 0.8) bunting(g, { x: -62, y: -78 }, { x: 66, y: -78 }, [this.P.rosa, "#E0A21E", "#2E8C7E", "#3F5FA8", "#D9602F"]);
  }

  /** A pueblo: as many houses as it runs services (up to four), its well and its jar, in its fence when the organization has a wall. */
  private pueblo(g: CanvasRenderingContext2D, q: Place) {
    const V = this.V, p = q.pueblo!, h = hash(p.id), band = this.band(q.tone), b = this.model!.barda;
    const kinds = p.nodes.map((n) => n.kind), n = clamp(kinds.filter((k) => k === "service" || k === "workload" || k === "external").length, 1, 4);
    this.plate(g, q, 66);
    const fence = b?.fences.get(p.id);
    if (fence) {
      g.save(); g.setLineDash(fence.inside ? (b!.on ? [3, 3] : [2, 7]) : [8, 10]);
      g.beginPath(); g.ellipse(0, 0, 74, 24, 0, 0, Math.PI * 2); g.strokeStyle = fence.inside ? (this.night ? "#CBBBA0" : "#8F7558") : "#B3261E"; g.lineWidth = fence.inside ? 3 : 3.4; g.stroke(); g.restore();
      for (let i = 0; i < Math.min(fence.lan, 3); i++) { const a = Math.PI * (0.12 + i * 0.09); g.fillStyle = "#F2C230"; g.fillRect(Math.cos(a) * 74 - 4, Math.sin(a) * 24 - 11, 8, 11); g.strokeStyle = "#7A4430"; g.lineWidth = 1; g.strokeRect(Math.cos(a) * 74 - 4, Math.sin(a) * 24 - 11, 8, 11); }
    }
    const wall = (i: number) => V.walls[(h + i * 2) % 5], roof = (i: number) => V.roofs[((h >>> 4) + i) % 3 === 0 ? 1 : 0];
    const small = (x: number, y: number, i: number) => at(g, x, y, 1, () => house(g, V, { w: 34, h: 27, wall: wall(i), roof: roof(i), band, awning: i % 2 === 0 }));
    if (n >= 4) small(6, -36, 3);
    if (n >= 2) small(-41, -10, 1);
    if (n >= 3) small(42, -12, 2);
    house(g, V, { w: 58, h: 44, wall: wall(0), roof: roof(0), band, awning: (h >>> 6) % 2 === 0, balcony: (h >>> 6) % 2 === 1, chimney: n >= 4 });
    if (kinds.includes("postgres")) at(g, n >= 3 ? 60 : 54, 5, 0.46, () => well(g, V)); else at(g, 57, 3, 0.66, () => tree(g, V, h % 4));
    if (kinds.includes("redis")) at(g, -58, 8, 0.5, () => jar(g, V));
    flowers(g, -54, 6, 4); flowers(g, 22, 7, 3);
  }

  /** A traveler, from a small drawing kept for this zoom. */
  private person(p: P, i: number, right: boolean, step: number) {
    const k = this.plan!.k, size = 0.94 * k, ride = isRider(i), who = (ride ? Math.floor(i / 4) : i) % WALKERS, leg = Math.floor(step / (5 * k)) % 4;
    const q = Math.max(1, Math.ceil(this.scale * this.dpr * size * 2) / 2), key = `${ride ? "r" : "w"}${who}|${leg}|${q}`;
    let c = this.people.get(key);
    if (!c) {
      if (this.people.size > 300) this.people.clear();
      c = document.createElement("canvas"); c.width = Math.ceil(52 * q); c.height = Math.ceil(46 * q);
      const g = c.getContext("2d")!;
      g.setTransform(q, 0, 0, q, 24 * q, 42 * q);
      const swing = [1, 0.25, -1, -0.25][leg];
      if (ride) rider(g, who, swing); else walker(g, who, swing);
      this.people.set(key, c);
    }
    const { ctx } = this;
    ctx.save(); ctx.translate(p.x, p.y + 3 * k); ctx.scale(right ? size : -size, size);
    ctx.drawImage(c, -24, -42, 52, 46);
    ctx.restore();
  }
}

const DAY_TONES = ["#8E1B2C", "#C2387A", "#3E7B3A", "#2F4F9E", "#B5532A", "#6B3A78", "#C87F12"];
const small = (q: Place) => q.kind === "zaguan" || q.kind === "tranca" || (q.kind === "internet" && q.id === INTERNET && q.s < 0.7);
