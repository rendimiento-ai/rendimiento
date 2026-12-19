// The valley in 3D: the same pueblos, roads and levels as the flat one, from
// the same plan (maqueta.ts), built with three.js so it can be turned and
// tilted. The travelers are the flat one's drawings, always facing us.
//
// The page loads this file only when 3D is chosen, so three.js is not in
// the page's first download.
import * as THREE from "three";
import { MapControls } from "three/examples/jsm/controls/MapControls.js";
import {
  along, clamp, distSeg, drawLabels, hash, isNight, isRider, palette, planInside, planWorld, shade, still, treesOf, valley, walkersOf, waysOf,
  type Box, type Engine, type HitKind, type Label, type MapModel, type MapView, type P, type Palette, type Pick, type Place, type Plan, type Status, type Valley, type Way,
} from "./maqueta";
import { rider, walker, WALKERS } from "./maqueta-piezas";

/** A pixel of height in the old drawings is this much of a tile. */
const Z = 1 / 32;
/** Units of the plan in a tile, across and into the land (the plan is already seen at an angle). */
const U = 40, UZ = 32;
/** The way the camera looks the first time: from the hill in front, a little to one side. */
const LOOK = new THREE.Vector3(-0.2, 1.05, 1).normalize();
const TONES = ["#8E1B2C", "#C2387A", "#3E7B3A", "#2F4F9E", "#B5532A", "#6B3A78", "#C87F12"];

interface Anchor { at: THREE.Vector3; o: Omit<Label, "p"> }
interface Flow { way: Way; alpha: number; sprites: THREE.Sprite[] }
interface Proxy { mesh: THREE.Mesh; pick: Pick }
interface RoadHit { pick: Pick; pts: THREE.Vector3[] }
interface Pose { target: THREE.Vector3; pos: THREE.Vector3 }

export class Maqueta3D implements Engine {
  private renderer: THREE.WebGLRenderer;
  private gl: HTMLCanvasElement;
  private overlay: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;
  private scene = new THREE.Scene();
  private camera = new THREE.PerspectiveCamera(40, 1, 0.1, 2000);
  private controls: MapControls;
  private root = new THREE.Group();
  private hemi = new THREE.HemisphereLight();
  private sun = new THREE.DirectionalLight();
  private W = 0;
  private H = 0;
  private P!: Palette;
  private V!: Valley;
  private night = false;
  private model?: MapModel;
  private view: MapView = { level: "region" };
  private plan?: Plan;
  private shape = 0;
  private dirty = true;
  private seen = true;
  private homeDist = 30;
  private tween?: { from: Pose; to: Pose; t0: number };
  private frameId = 0;
  // what the last build made
  private owned: { dispose(): void }[] = [];
  private anchors: Anchor[] = [];
  private flows: Flow[] = [];
  private pulses: THREE.Mesh[] = [];
  private proxies: Proxy[] = [];
  private roadHits: RoadHit[] = [];
  // shared pieces, kept for the life of the maqueta
  private mats = new Map<string, THREE.Material>();
  private geo = {
    box: new THREE.BoxGeometry(1, 1, 1),
    cyl: new THREE.CylinderGeometry(1, 1, 1, 14),
    post: new THREE.CylinderGeometry(1, 1, 1, 6),
    roof: new THREE.ConeGeometry(Math.SQRT1_2, 1, 4, 1).rotateY(Math.PI / 4),
    gable: new THREE.ExtrudeGeometry(new THREE.Shape([new THREE.Vector2(-0.5, 0), new THREE.Vector2(0.5, 0), new THREE.Vector2(0, 1)]), { depth: 1, bevelEnabled: false }).translate(0, 0, -0.5).rotateY(Math.PI / 2),
    cone: new THREE.ConeGeometry(1, 1, 12),
    sphere: new THREE.SphereGeometry(1, 16, 12),
    leaves: new THREE.IcosahedronGeometry(1, 1),
  };
  private textures = new Map<string, THREE.Texture>();
  private ray = new THREE.Raycaster();
  private down?: { x: number; y: number; t: number; moved: boolean };
  private touches = 0;
  private lastTap = { id: "", t: 0 };
  private boxes: Box[] = [];
  private cleanup: (() => void)[] = [];

  constructor(private host: HTMLElement, private onPick: (p: Pick | null, twice: boolean) => void, private onZoom: (percent: number) => void = () => {}) {
    this.gl = document.createElement("canvas");
    this.overlay = document.createElement("canvas");
    this.gl.className = "u-3d";
    this.overlay.className = "u-3d u-3d-labels";
    // Throws when the device has no WebGL; the page then stays in 2D.
    this.renderer = new THREE.WebGLRenderer({ canvas: this.gl, antialias: true, powerPreference: "low-power" });
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.type = THREE.PCFShadowMap;
    host.append(this.gl, this.overlay);
    this.ctx = this.overlay.getContext("2d")!;

    this.scene.add(this.root, this.hemi, this.sun, this.sun.target);
    this.sun.castShadow = true;
    this.sun.shadow.mapSize.set(1024, 1024);
    this.sun.shadow.bias = -0.0008;
    this.camera.position.copy(LOOK).multiplyScalar(30);

    this.controls = new MapControls(this.camera, this.overlay);
    this.controls.screenSpacePanning = false;
    this.controls.minPolarAngle = 0.12;
    this.controls.maxPolarAngle = 1.32;
    this.controls.minDistance = 1.5;
    this.controls.maxDistance = 600;
    this.controls.zoomToCursor = true;
    this.controls.enableDamping = !still();
    this.controls.dampingFactor = 0.12;
    this.controls.addEventListener("start", () => { this.tween = undefined; });
    this.controls.addEventListener("change", () => { this.dirty = true; });

    this.readTheme();
    const obs = new MutationObserver(() => { this.readTheme(); this.build(); });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-tema", "data-motion"] });
    const mq = window.matchMedia?.("(prefers-color-scheme: dark)");
    const onMq = () => { this.readTheme(); this.build(); };
    mq?.addEventListener("change", onMq);
    const ro = new ResizeObserver(() => this.resize());
    ro.observe(host);
    const io = new IntersectionObserver((e) => { this.seen = e[e.length - 1].isIntersecting; });
    io.observe(host);
    this.cleanup.push(() => obs.disconnect(), () => mq?.removeEventListener("change", onMq), () => ro.disconnect(), () => io.disconnect());
    void document.fonts?.ready.then(() => { this.dirty = true; });
    this.listen();
    this.resize();
    const frame = (now: number) => { this.draw(now); this.frameId = requestAnimationFrame(frame); };
    this.frameId = requestAnimationFrame(frame);
  }

  destroy() {
    cancelAnimationFrame(this.frameId);
    this.cleanup.forEach((f) => f());
    this.clear();
    this.controls.dispose();
    this.mats.forEach((m) => m.dispose());
    Object.values(this.geo).forEach((g) => g.dispose());
    this.textures.forEach((x) => x.dispose());
    (this.scene.background as THREE.Texture | null)?.dispose();
    this.renderer.dispose();
    this.gl.remove();
    this.overlay.remove();
  }

  set(model: MapModel, view: MapView) {
    const before = this.view, first = !this.plan, fresh = model !== this.model;
    const newPlace = first || (before.level === "pueblo") !== (view.level === "pueblo") || before.pueblo !== view.pueblo;
    this.model = model;
    this.view = view;
    if (fresh || newPlace) this.layout();
    this.build();
    if (!newPlace && before.barrio === view.barrio) return;
    const to = this.home(first);
    if (to) this.fly(to, newPlace ? { target: to.target.clone(), pos: to.target.clone().add(to.pos.clone().sub(to.target).multiplyScalar(0.8)) } : undefined);
  }

  private layout() {
    if (!this.model || !this.W) return;
    // A phone held up gets a squarer valley: the camera looks into it at an angle.
    this.shape = this.W / this.H < 0.95 ? 0.8 : 1.35;
    const p = this.view.level === "pueblo" ? this.model.barrios.flatMap((b) => b.pueblos).find((x) => x.id === this.view.pueblo) : undefined;
    this.plan = p ? planInside(this.model, p, this.shape) : planWorld(this.model, this.shape);
  }

  zoom(f: number) {
    this.tween = undefined;
    const off = this.camera.position.clone().sub(this.controls.target);
    off.setLength(clamp(off.length() / f, this.controls.minDistance, this.controls.maxDistance));
    this.camera.position.copy(this.controls.target).add(off);
  }

  fit() { const to = this.home(false); if (to) this.fly(to); }

  /** Turns the village around its middle, in degrees. */
  turn(deg: number) {
    const target = this.controls.target.clone(), off = this.camera.position.clone().sub(target);
    off.applyAxisAngle(new THREE.Vector3(0, 1, 0), (deg * Math.PI) / 180);
    this.fly({ target, pos: target.clone().add(off) });
  }

  // ---- camera ----

  /** Where the camera goes to see the whole of the current level; it keeps the way it looks unless asked. */
  private home(fresh: boolean): Pose | undefined {
    const p = this.plan;
    if (!this.W || !p) return undefined;
    const mine = this.view.level === "barrio" ? p.places.filter((q) => q.kind === "pueblo" && q.barrio === this.view.barrio).map((q) => this.at(q)) : [];
    const w = p.W / U, d = (p.H - p.sky) / UZ;
    const b = mine.length ? [Math.min(...mine.map((q) => q.x)) - 3, Math.min(...mine.map((q) => q.z)) - 3, Math.max(...mine.map((q) => q.x)) + 3, Math.max(...mine.map((q) => q.z)) + 3] : [0, 0, w, d];
    const target = new THREE.Vector3((b[0] + b[2]) / 2, 0, (b[1] + b[3]) / 2);
    const vfov = (this.camera.fov * Math.PI) / 180, hfov = 2 * Math.atan(Math.tan(vfov / 2) * this.camera.aspect);
    // The land may lose its corners, for houses big enough to tap.
    const dist = Math.max((b[2] - b[0]) / 2 / Math.tan(hfov / 2), ((b[3] - b[1]) * 0.72) / 2 / Math.tan(vfov / 2)) * 0.92 + (b[3] - b[1]) * 0.2;
    this.homeDist = dist;
    const dir = fresh ? LOOK.clone() : this.camera.position.clone().sub(this.controls.target).normalize();
    return { target, pos: target.clone().add(dir.multiplyScalar(dist)) };
  }

  private fly(to: Pose, from?: Pose) {
    if (from) { this.controls.target.copy(from.target); this.camera.position.copy(from.pos); }
    if (still()) { this.controls.target.copy(to.target); this.camera.position.copy(to.pos); this.tween = undefined; return; }
    this.tween = { from: { target: this.controls.target.clone(), pos: this.camera.position.clone() }, to, t0: performance.now() };
  }

  private stepTween(now: number) {
    const tw = this.tween;
    if (!tw) return;
    const k = Math.min(1, (now - tw.t0) / 800), e = 1 - (1 - k) ** 3;
    this.controls.target.lerpVectors(tw.from.target, tw.to.target, e);
    // glide around the middle rather than straight through it
    const a = tw.from.pos.clone().sub(tw.from.target), b = tw.to.pos.clone().sub(tw.to.target);
    const len = Math.exp(Math.log(a.length()) + (Math.log(b.length()) - Math.log(a.length())) * e);
    const dir = a.normalize().lerp(b.normalize(), e).normalize();
    this.camera.position.copy(this.controls.target).add(dir.multiplyScalar(len));
    if (k >= 1) this.tween = undefined;
  }

  private resize() {
    const r = this.host.getBoundingClientRect();
    const first = !this.W;
    this.W = r.width; this.H = r.height;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    this.renderer.setPixelRatio(dpr);
    this.renderer.setSize(this.W, this.H, false);
    this.overlay.width = Math.round(this.W * dpr); this.overlay.height = Math.round(this.H * dpr);
    this.camera.aspect = this.W / Math.max(1, this.H);
    this.camera.updateProjectionMatrix();
    this.dirty = true;
    if (this.model && (first || !this.plan || this.shape !== (this.W / this.H < 0.95 ? 0.8 : 1.35))) { this.layout(); this.build(); const to = this.home(true); if (to) { this.controls.target.copy(to.target); this.camera.position.copy(to.pos); } }
  }

  private readTheme() {
    this.night = isNight();
    this.P = palette(this.night);
    this.V = valley(this.P, this.night);
    this.controls.enableDamping = !still();
    this.hemi.color.set(this.night ? "#D5CFE6" : "#FFFDF4");
    this.hemi.groundColor.set(this.night ? "#57506A" : "#C9C49A");
    this.hemi.intensity = this.night ? 2.2 : 2.3;
    this.sun.color.set(this.night ? "#E4E2FF" : "#FFE9C4");
    this.sun.intensity = this.night ? 1.2 : 2.1;
    (this.scene.background as THREE.Texture | null)?.dispose();
    this.scene.background = this.skyTexture();
    this.mats.forEach((m) => m.dispose());
    this.mats.clear();
    this.textures.forEach((x) => x.dispose());
    this.textures.clear();
  }

  /** The sky behind the village: a gradient, and by night stars and the moon. */
  private skyTexture() {
    const c = document.createElement("canvas"), V = this.V;
    c.width = 512; c.height = 512;
    const g = c.getContext("2d")!, gr = g.createLinearGradient(0, 0, 0, 512);
    gr.addColorStop(0, V.skyA); gr.addColorStop(1, V.skyB);
    g.fillStyle = gr; g.fillRect(0, 0, 512, 512);
    if (this.night) {
      let r = 7;
      const rnd = () => ((r = (r * 16807) % 2147483647) / 2147483647);
      g.fillStyle = "#F6EBDD";
      for (let i = 0; i < 160; i++) { g.globalAlpha = 0.4 + rnd() * 0.5; const s = 0.6 + rnd() * 1.6; g.fillRect(rnd() * 512, rnd() * 380, s, s); }
      g.globalAlpha = 1;
      g.beginPath(); g.arc(440, 70, 22, 0, Math.PI * 2); g.fillStyle = "#F7D88A"; g.fill();
      g.beginPath(); g.arc(449, 63, 20, 0, Math.PI * 2); g.fillStyle = V.skyA; g.fill();
    }
    const tex = new THREE.CanvasTexture(c);
    tex.colorSpace = THREE.SRGBColorSpace;
    return tex;
  }

  // ---- input ----

  private listen() {
    const c = this.overlay;
    const pos = (e: PointerEvent) => { const r = c.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top }; };
    const down = (e: PointerEvent) => {
      this.touches++;
      const p = pos(e);
      // only the main button taps; the right one turns
      this.down = this.touches === 1 && e.button === 0 ? { ...p, t: performance.now(), moved: false } : undefined;
    };
    const move = (e: PointerEvent) => {
      const p = pos(e);
      if (this.down && Math.hypot(p.x - this.down.x, p.y - this.down.y) > 5) { this.down.moved = true; c.classList.add("dragging"); }
      if (!this.touches) c.classList.toggle("pointing", !!this.pick(p.x, p.y));
    };
    const up = (e: PointerEvent) => {
      this.touches = Math.max(0, this.touches - 1);
      c.classList.remove("dragging");
      const d = this.down, p = pos(e);
      if (!this.touches) this.down = undefined;
      if (!d || d.moved || e.type !== "pointerup" || performance.now() - d.t > 600) return;
      const h = this.pick(p.x, p.y), now = performance.now(), key = h ? h.kind + ":" + h.id : "";
      const twice = !!h && this.lastTap.id === key && now - this.lastTap.t < 420;
      this.lastTap = { id: key, t: now };
      this.onPick(h, twice);
    };
    const gesture = (e: Event) => e.preventDefault();
    const menu = (e: Event) => e.preventDefault();
    // Listen before the controls do, so a tap is seen even when they capture the pointer.
    c.addEventListener("pointerdown", down, { capture: true }); c.addEventListener("pointermove", move, { capture: true });
    c.addEventListener("pointerup", up, { capture: true }); c.addEventListener("pointercancel", up, { capture: true });
    c.addEventListener("gesturestart", gesture); c.addEventListener("contextmenu", menu);
    this.cleanup.push(() => {
      c.removeEventListener("pointerdown", down, { capture: true }); c.removeEventListener("pointermove", move, { capture: true });
      c.removeEventListener("pointerup", up, { capture: true }); c.removeEventListener("pointercancel", up, { capture: true });
      c.removeEventListener("gesturestart", gesture); c.removeEventListener("contextmenu", menu);
    });
  }

  /** What is under a point: a thing first, then a road, or the wall, a finger's width away. */
  private pick(x: number, y: number): Pick | null {
    if (!this.W) return null;
    this.ray.setFromCamera(new THREE.Vector2((x / this.W) * 2 - 1, -(y / this.H) * 2 + 1), this.camera);
    const first = (list: Proxy[]) => {
      const hit = this.ray.intersectObjects(list.map((p) => p.mesh), false)[0];
      return hit ? list.find((p) => p.mesh === hit.object)!.pick : null;
    };
    const thing = first(this.proxies);
    if (thing) return thing;
    const box = this.boxes.find((b) => x >= b.x && x <= b.x + b.w && y >= b.y && y <= b.y + b.h);
    if (box) { const i = box.id.indexOf(":"); return { kind: box.id.slice(0, i) as HitKind, id: box.id.slice(i + 1) }; }
    let best: Pick | null = null, bd = 12;
    for (const r of this.roadHits) {
      const pts = r.pts.map((v) => this.screen(v));
      for (let i = 1; i < pts.length; i++) {
        const a = pts[i - 1], b = pts[i];
        if (!a || !b) continue;
        const d = distSeg(x, y, a, b);
        if (d < bd) { bd = d; best = r.pick; }
      }
    }
    return best;
  }

  private screen(v: THREE.Vector3) {
    const p = v.clone().project(this.camera);
    if (p.z > 1 || p.z < -1) return undefined;
    return { x: ((p.x + 1) / 2) * this.W, y: ((1 - p.y) / 2) * this.H };
  }

  // ---- drawing ----

  private draw(now: number) {
    this.stepTween(now);
    this.controls.update();
    const quiet = still(), time = quiet ? 0 : now / 1000;
    if (!this.seen || (quiet && !this.dirty)) return;
    this.dirty = false;
    const cam = this.camera.matrixWorldInverse.elements;
    for (const f of this.flows) {
      walkersOf(f.way, time).forEach((q, i) => {
        const s = f.sprites[i], at = this.at(q.at), ahead = this.at(along(f.way, 1)).sub(this.at(along(f.way, 0)));
        if (!s) return;
        s.position.set(at.x, 0.03, at.z);
        // facing the way they go, as seen from the camera
        const right = cam[0] * ahead.x + cam[8] * ahead.z >= 0;
        s.material.map = this.person(q.i, Math.floor(q.step / 5) % 4, right);
      });
    }
    for (const r of this.pulses) { const k = quiet ? 1.15 : 1.15 + 0.12 * Math.sin(now * 0.005); r.scale.set(k, k, k); }
    const dist = this.camera.position.distanceTo(this.controls.target), percent = Math.round((this.homeDist / dist) * 100);
    if (percent !== this.percent) { this.percent = percent; this.onZoom(percent); }
    this.renderer.render(this.scene, this.camera);

    const { ctx } = this, dpr = this.overlay.width / Math.max(1, this.W);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, this.W, this.H);
    const labels: Label[] = [];
    for (const a of this.anchors) {
      const p = this.screen(a.at);
      if (p) labels.push({ p, ...a.o });
    }
    this.boxes = drawLabels(ctx, labels, this.W, this.H, this.V);
  }
  private percent = 100;

  /** A traveler's picture: one of the flat drawing's, at one of its four steps. */
  private person(i: number, step: number, right: boolean) {
    const ride = isRider(i), who = (ride ? Math.floor(i / 4) : i) % WALKERS, key = `${ride}${who}${step}${right}`;
    let tex = this.textures.get(key);
    if (tex) return tex;
    const c = document.createElement("canvas"), q = 3;
    c.width = 52 * q; c.height = 46 * q;
    const g = c.getContext("2d")!;
    g.setTransform(right ? q : -q, 0, 0, q, 26 * q, 42 * q);
    (ride ? rider : walker)(g, who, [1, 0.25, -1, -0.25][step]);
    tex = new THREE.CanvasTexture(c);
    tex.colorSpace = THREE.SRGBColorSpace;
    this.textures.set(key, tex);
    return tex;
  }

  private clear() {
    this.root.traverse((o) => { if (o instanceof THREE.Sprite) o.material.dispose(); });
    this.root.clear();
    this.owned.forEach((d) => d.dispose());
    this.owned = []; this.anchors = []; this.flows = []; this.pulses = []; this.proxies = []; this.roadHits = [];
  }

  /** Builds the scene for the current level from scratch: a few hundred pieces, quick enough on every change. */
  private build() {
    this.clear();
    this.dirty = true;
    const p = this.plan, m = this.model;
    if (!p || !m) return;
    const V = this.V, focus = this.view.level === "barrio" ? this.view.barrio : undefined;
    const ways = waysOf(p, m, this.view);
    // the valley: a slab of land with its river
    const w = p.W / U, d = (p.H - p.sky) / UZ, side = this.night ? "#4A3A3C" : "#A5683F";
    this.box(0, -0.7, 0, w, 0.7, d, [side, side, V.grass, side, side, side]).receiveShadow = true;
    this.ribbon(p.river.map((q) => this.at(q)), 46 / U, V.bank, 0.006, w, d);
    this.ribbon(p.river.map((q) => this.at(q)), 36 / U, V.river, 0.012, w, d);
    if (p.wall) this.barda(focus ? 0.5 : 1);
    for (const x of ways) this.road(x, this.faded(x, focus) ? 0.35 : 1);
    for (const q of treesOf(p, ways)) { const at = this.at(q); this.tree(at.x, at.z, q.s * 1.3, q.kind); }
    for (const q of p.places) this.place(q, focus);
    // the sun reaches the whole valley, so its shadows stay sharp
    const c = new THREE.Vector3(w / 2, 0, d / 2), r = Math.hypot(w, d) / 2 + 1;
    this.sun.position.copy(c).add(new THREE.Vector3(-0.6, 1.4, 0.35).setLength(r * 1.6));
    this.sun.target.position.copy(c);
    const sc = this.sun.shadow.camera;
    sc.left = -r; sc.right = r; sc.top = r; sc.bottom = -r; sc.near = 0.1; sc.far = r * 4;
    sc.updateProjectionMatrix();
  }

  /** A point of the plan on the land. */
  private at(q: P) { return new THREE.Vector3(q.x / U, 0, (q.y - this.plan!.sky) / UZ); }
  private faded(w: Way, focus?: string) {
    if (!focus) return false;
    const of = (id: string) => this.plan!.places.find((q) => q.kind === "pueblo" && q.id === id)?.barrio;
    return of(w.road.from) !== focus && of(w.road.to) !== focus;
  }

  private place(q: Place, focus?: string) {
    const { x, z } = this.at(q), s = q.s * this.plan!.k, V = this.V, sel = this.selected(q.kind as HitKind, q.id);
    if (q.kind === "fountain") { this.plate(x, z, 1.4 * s, "none", false, 1); return this.fountain(x, z, 1.25 * s); }
    if (q.kind === "presidencia") return this.presidencia(x, z);
    if (q.kind === "zaguan" || q.kind === "tranca") return this.label(q, x, z + 0.25, 0.5, 0.8, sel, 1);
    const dim = !!focus && q.kind === "pueblo" && q.barrio !== focus, a = dim ? 0.4 : 1, r = 1.6 * s;
    let h = 1.3 * s;
    this.plate(x, z, r, q.status, sel, a);
    if (q.kind === "internet" || q.kind === "arch") this.arch(x, z, s);
    else if (q.kind === "sign") this.signpost(x, z, q.status, s);
    else if (q.kind === "node") {
      const n = q.node!, k = hash(n.id);
      if (n.kind === "postgres") h = this.well(x, z, 1.5 * s);
      else if (n.kind === "redis") h = this.jar(x, z, 1.3 * s);
      else h = this.house(x, z, { w: 1.5 * s, d: 1.1 * s, h: (n.kind === "workload" ? 1.5 : 1) * s, wall: V.walls[k % 5], roof: V.roofs[(k >>> 3) % 3 === 0 ? 1 : 0], band: n.kind === "external" ? this.P.outskirts : TONES[(k >>> 5) % TONES.length], awning: n.kind === "service" });
    } else if (q.pueblo) h = this.pueblo(q, x, z, s, a);
    this.label(q, x, z + r * 0.75, r * 0.9, h + 0.2, sel, a);
  }
  private label(q: Place, x: number, z: number, r: number, h: number, picked: boolean, alpha: number) {
    const { x: cx, z: cz } = this.at(q), tiny = q.kind === "zaguan" || q.kind === "tranca" || (q.kind === "internet" && q.s < 0.7), many = this.plan!.places.length > 14 || (this.W < 500 && this.plan!.places.length > 7);
    this.proxy(q.kind as HitKind, q.id, cx, 0, cz, r, h);
    this.anchors.push({
      at: new THREE.Vector3(x, 0, z), o: { id: `${q.kind}:${q.id}`, title: q.title, sub: q.sub, status: q.status, picked, small: tiny || many, alpha: alpha < 1 ? 0.6 : 1, prio: picked ? 20 : q.kind === "pueblo" || q.kind === "node" ? (alpha < 1 ? 2 : 6 + (q.status === "bad" ? 2 : q.status === "slow" ? 1 : 0)) : q.kind === "tranca" ? 5 : 3 },
    });
  }

  private pueblo(q: Place, x: number, z: number, s: number, a: number) {
    const V = this.V, p = q.pueblo!, h = hash(p.id), b = this.model!.barda, kinds = p.nodes.map((n) => n.kind);
    const n = clamp(kinds.filter((k) => k === "service" || k === "workload" || k === "external").length, 1, 4);
    const fence = b?.fences.get(p.id);
    if (fence) {
      this.ring(x, z, 0.04, 1.82 * s, fence.inside ? (this.night ? "#CBBBA0" : "#8F7558") : "#B3261E", fence.inside && b!.on ? 0.09 : 0.045, a);
      for (let i = 0; i < Math.min(fence.lan, 3); i++) { const g = Math.PI * (0.12 + i * 0.09); this.box(x + Math.cos(g) * 1.82 * s - 0.1, 0, z + Math.sin(g) * 1.82 * s - 0.04, 0.2, 0.3, 0.08, "#F2C230", a); }
    }
    const band = q.tone < 0 ? this.P.outskirts : TONES[q.tone % TONES.length];
    const one = (i: number, dx: number, dz: number, k: number) => this.house(x + dx * s, z + dz * s, { w: 1.15 * k * s, d: 0.85 * k * s, h: 0.8 * k * s, wall: V.walls[(h + i * 2) % 5], roof: V.roofs[((h >>> 4) + i) % 3 === 0 ? 1 : 0], band, awning: (h + i) % 2 === 0 }, a);
    let top = one(0, n > 1 ? -0.05 : 0, n > 1 ? 0.35 : 0.1, n > 2 ? 1 : 1.15);
    if (n >= 2) top = Math.max(top, one(1, -0.75, -0.55, 0.8));
    if (n >= 3) one(2, 0.75, -0.5, 0.8);
    if (n >= 4) one(3, 0, -0.95, 0.8);
    if (kinds.includes("postgres")) this.well(x + 1.05 * s, z + 0.4 * s, 0.6 * s, a); else this.tree(x + 1.1 * s, z + 0.3 * s, 0.7 * s, h % 4);
    if (kinds.includes("redis")) this.jar(x - 1.0 * s, z + 0.5 * s, 0.5 * s, a);
    return top;
  }

  /** The ground a place stands on, its edge colored by its health. */
  private plate(x: number, z: number, r: number, status: Status, picked: boolean, alpha: number) {
    const edge = status === "bad" ? "#B3261E" : status === "slow" ? "#C47A0C" : status === "ok" ? "#4E8A45" : this.V.earthD;
    this.part(this.geo.cyl, this.mat(this.V.plate, alpha), x, 0.02, z, r, 0.05, r);
    this.ring(x, z, 0.04, r, edge, status === "ok" || status === "none" ? 0.07 : 0.12, alpha, status === "bad");
    if (picked) this.ring(x, z, 0.04, r + 0.17, this.night ? "#F2C14E" : "#8E1B2C", 0.13, 1);
  }

  /** The wall between organizations: adobe with tiles on top (stones when it is off), its zaguanes, trancas and the xolo. */
  private barda(alpha: number) {
    const p = this.plan!, b = this.model!.barda!, q = p.wall!, V = this.V, adobe = this.night ? "#A77050" : "#CF8F62", k = p.k;
    const a = this.at({ x: q.x0, y: q.y0 }), z = this.at({ x: q.x1, y: q.y1 }), gap = 0.5 * k, t2 = 0.1 * k, h = 0.4 * k;
    const along = (zz: number, gaps: number[]) => {
      let from = a.x;
      for (const g of [...gaps.map((v) => v / U).sort((m, n) => m - n), z.x + gap]) { if (g - gap > from) piece(from, zz, g - gap, zz); from = g + gap; }
    };
    const piece = (x0: number, z0: number, x1: number, z1: number) => {
      const flat = z0 === z1;
      if (b.on) {
        this.box(x0 - (flat ? 0 : t2), 0, z0 - (flat ? t2 : 0), x1 - x0 + (flat ? 0 : 2 * t2), h, z1 - z0 + (flat ? 2 * t2 : 0), adobe, alpha);
        this.box(x0 - (flat ? 0 : t2 * 1.5), h, z0 - (flat ? t2 * 1.5 : 0), x1 - x0 + (flat ? 0 : 3 * t2), 0.07, z1 - z0 + (flat ? 3 * t2 : 0), V.roof, alpha);
      } else {
        const len = Math.hypot(x1 - x0, z1 - z0);
        for (let i = 0; i <= len; i += 1.15) this.box(x0 + ((x1 - x0) * i) / (len || 1) - 0.09, 0, z0 + ((z1 - z0) * i) / (len || 1) - 0.09, 0.18, 0.28, 0.18, V.frame, alpha);
      }
      this.roadHits.push({ pick: { kind: "barda", id: "barda" }, pts: [new THREE.Vector3(x0, h / 2, z0), new THREE.Vector3(x1, h / 2, z1)] });
    };
    along(a.z, q.top); along(z.z, q.bottom); piece(a.x, a.z, a.x, z.z); piece(z.x, a.z, z.x, z.z);
    for (const g of q.top) {
      const x = g / U;
      for (const dx of [-0.42, 0.28]) this.box(x + dx * k, 0, a.z - 0.1, 0.14 * k, 0.62 * k, 0.2, V.stone, alpha);
      this.box(x - 0.5 * k, 0.62 * k, a.z - 0.15, 1.0 * k, 0.12, 0.3, V.roof, alpha);
    }
    for (const g of q.bottom) {
      const x = g / U;
      for (const dx of [-0.4, 0.34]) this.box(x + dx * k, 0, z.z - 0.04, 0.07, 0.4 * k, 0.07, "#7A4430", alpha);
      for (let i = 0; i < 5; i++) this.box(x - 0.45 * k + i * 0.18 * k, 0.24 * k, z.z - 0.05, 0.18 * k, 0.13 * k, 0.06, i % 2 ? "#FFFBEC" : "#B3261E", alpha);
    }
    if (q.xolo) {
      const { x, z: y } = this.at(q.xolo), up = q.bottom.length > 0, skin = this.night ? "#77748F" : "#4A4646";
      this.box(x - 0.2, up ? 0.12 : 0, y - 0.08, 0.4, 0.15, 0.16, skin, alpha);
      this.box(x + 0.16, up ? 0.24 : 0, y - 0.07, 0.13, 0.17, 0.13, skin, alpha);
      if (up) for (const dx of [-0.17, 0.12]) this.box(x + dx, 0, y - 0.04, 0.05, 0.12, 0.08, skin, alpha);
    }
  }

  private selected(kind: HitKind, id: string) { const s = this.view.sel; return !!s && s.kind === kind && s.id === id; }

  // ---- the village's pieces ----

  /** The colors of what is made of stone and clay. */
  private get stones() {
    const V = this.V;
    return { ...this.P, wallL: V.walls[4], wallR: V.wallR, cantera: V.stone, roof: V.roof, roofD: V.roofD, water: V.water, teja: "#C2613A", window: V.glass, iron: "#5A4034" };
  }
  private mat(color: string, alpha = 1, kind: "solid" | "glow" | "line" | "flag" = "solid") {
    // a color may carry its own alpha (#rrggbbaa), as some of the 2.5D ones do
    if (/^#[0-9a-f]{8}$/i.test(color)) { alpha *= parseInt(color.slice(7), 16) / 255; color = color.slice(0, 7); }
    alpha = Math.round(alpha * 100) / 100;
    const key = `${kind}|${color}|${alpha}`;
    let m = this.mats.get(key);
    if (m) return m;
    const see = alpha < 1;
    if (kind === "line") m = new THREE.LineBasicMaterial({ color: new THREE.Color(color), transparent: see, opacity: alpha });
    else if (kind === "glow") m = new THREE.MeshBasicMaterial({ color: new THREE.Color(color), transparent: see, opacity: alpha, toneMapped: false });
    else m = new THREE.MeshLambertMaterial({ color: new THREE.Color(color), transparent: see, opacity: alpha, depthWrite: !see, side: kind === "flag" ? THREE.DoubleSide : THREE.FrontSide, flatShading: true });
    this.mats.set(key, m);
    return m;
  }
  private part(geo: THREE.BufferGeometry, mat: THREE.Material, x: number, y: number, z: number, sx: number, sy: number, sz: number, shadow = true) {
    const m = new THREE.Mesh(geo, mat);
    m.position.set(x, y, z);
    m.scale.set(sx, sy, sz);
    m.castShadow = shadow && !(mat as THREE.MeshLambertMaterial).transparent;
    m.receiveShadow = shadow;
    this.root.add(m);
    return m;
  }
  /** A box from a corner (x, y, z) and its size; one color, or six (+x, −x, top, bottom, +z, −z). */
  private box(x: number, y: number, z: number, w: number, h: number, d: number, color: string | string[], alpha = 1) {
    const mat = Array.isArray(color) ? color.map((c) => this.mat(c, alpha)) : this.mat(color, alpha);
    const m = new THREE.Mesh(this.geo.box, mat);
    m.position.set(x + w / 2, y + h / 2, z + d / 2);
    m.scale.set(w, h, d);
    m.castShadow = alpha === 1 && h > 0.05;
    this.root.add(m);
    return m;
  }
  /** An invisible piece that takes taps for a thing. */
  private proxy(kind: HitKind, id: string, gx: number, y: number, gy: number, r: number, h: number) {
    const m = new THREE.Mesh(this.geo.cyl, this.mat("#000", 0));
    (m.material as THREE.Material).visible = false;
    m.position.set(gx, y + h / 2, gy);
    m.scale.set(r, h, r);
    this.root.add(m);
    this.proxies.push({ mesh: m, pick: { kind, id } });
  }

  /** A house with its door, windows, awning and a roof of tiles; returns its height. */
  private house(cx: number, cz: number, o: { w: number; d: number; h: number; wall: string; roof: string; band: string; awning: boolean }, alpha = 1) {
    const V = this.V, { w, d, h } = o, x = cx - w / 2, z = cz - d / 2, front = z + d;
    this.box(x, 0, z, w, h, d, o.wall, alpha);
    this.box(x - 0.01, 0, z - 0.01, w + 0.02, h * 0.15, d + 0.02, o.band, alpha);
    this.box(cx - w * 0.1, 0, front, w * 0.2, h * 0.52, 0.02, V.door, alpha);
    const glass = this.night ? this.mat(V.glass, alpha, "glow") : this.mat(V.glass, alpha), frame = this.mat(V.frame, alpha);
    for (const u of [0.22, 0.78]) {
      this.part(this.geo.box, frame, x + w * u, h * 0.42, front + 0.005, w * 0.19, h * 0.34, 0.02, false);
      this.part(this.geo.box, glass, x + w * u, h * 0.42, front + 0.012, w * 0.13, h * 0.26, 0.02, false);
    }
    this.part(this.geo.box, glass, x + w + 0.005, h * 0.5, cz, 0.02, h * 0.28, d * 0.25, false);
    if (o.awning) for (let i = 0; i < 6; i++) {
      const strip = this.part(this.geo.box, this.mat(i % 2 ? V.frame : o.band, alpha), x + (w * (i + 0.5)) / 6, h * 0.72, front + d * 0.11, w / 6, 0.03, d * 0.26);
      strip.rotation.x = 0.45;
    }
    const rh = h * 0.45;
    this.part(this.geo.gable, this.mat(o.roof, alpha), cx, h, cz, w * 1.12, rh, d * 1.2);
    const ridge = this.mat(shade(o.roof, 0.22), alpha);
    for (let i = 0; i < 5; i++) {
      const rib = this.part(this.geo.box, ridge, x + (w * (i + 0.5)) / 5, h + rh * 0.52, cz + d * 0.3, 0.035, 0.02, Math.hypot(rh, d * 0.6), false);
      rib.rotation.x = Math.atan2(rh, d * 0.6);
    }
    return h + rh;
  }
  /** A stone well with water and a wooden frame: a database. */
  private well(cx: number, cy: number, sz: number, alpha = 1) {
    const P = this.stones, r = 0.42 * sz, h = 12 * sz * Z;
    this.part(this.geo.cyl, this.mat(P.cantera, alpha), cx, h / 2, cy, r, h, r);
    this.part(this.geo.cyl, this.mat(P.water, alpha), cx, h + 0.005, cy, r * 0.72, 0.01, r * 0.72, false);
    const wood = this.mat(P.roofD, alpha), ph = 16 * sz * Z, pr = 0.035 * sz;
    this.part(this.geo.post, wood, cx - r, h + ph / 2, cy, pr, ph, pr);
    this.part(this.geo.post, wood, cx + r, h + ph / 2, cy, pr, ph, pr);
    this.part(this.geo.box, wood, cx, h + ph, cy, 2 * r + pr * 2, pr * 2, pr * 2);
    return h + ph + 0.1;
  }
  /** A clay jar: a cache. */
  private jar(cx: number, cy: number, sz: number, alpha = 1) {
    const P = this.stones, r = 12 * sz * Z;
    this.part(this.geo.sphere, this.mat(P.teja, alpha), cx, 13 * sz * Z, cy, r, 13 * sz * Z, r);
    this.part(this.geo.cyl, this.mat(P.roofD, alpha), cx, 28 * sz * Z, cy, 5 * sz * Z, 7 * sz * Z, 5 * sz * Z);
    this.part(this.geo.cyl, this.mat(P.maiz, alpha), cx, 14 * sz * Z, cy, r * 1.02, 2 * sz * Z, r * 1.02, false);
    return 34 * sz * Z;
  }
  private tree(x: number, z: number, s: number, kind: number) {
    const V = this.V;
    this.part(this.geo.post, this.mat(V.trunk), x, 0.22 * s, z, 0.05 * s, 0.44 * s, 0.05 * s);
    if (kind % 2) {
      this.part(this.geo.cone, this.mat(V.pine[0]), x, 0.85 * s, z, 0.3 * s, 1.15 * s, 0.3 * s);
      this.part(this.geo.cone, this.mat(V.pine[1]), x, 1.1 * s, z, 0.2 * s, 0.75 * s, 0.2 * s, false);
    } else {
      const [dark, light] = kind ? [V.round[2], V.round[3]] : [V.round[0], V.round[1]];
      this.part(this.geo.leaves, this.mat(dark), x, 0.82 * s, z, 0.42 * s, 0.46 * s, 0.42 * s);
      this.part(this.geo.leaves, this.mat(light), x - 0.1 * s, 0.98 * s, z + 0.1 * s, 0.28 * s, 0.28 * s, 0.28 * s, false);
    }
  }
  /** A cantera fountain with a basin on a column. */
  private fountain(cx: number, cy: number, s: number, alpha = 1) {
    const P = this.stones, r = 0.62 * s, stone = this.mat(P.cantera, alpha);
    this.part(this.geo.cyl, stone, cx, 3.5 * s * Z, cy, r, 7 * s * Z, r);
    this.part(this.geo.cyl, this.mat(P.water, alpha), cx, 7 * s * Z + 0.004, cy, r * 0.84, 0.01, r * 0.84, false);
    this.part(this.geo.post, stone, cx, 13.5 * s * Z, cy, 0.07 * s, 13 * s * Z, 0.07 * s);
    this.part(this.geo.cyl, stone, cx, 21.5 * s * Z, cy, 0.24 * s, 3 * s * Z, 0.24 * s);
    this.part(this.geo.cyl, this.mat(P.water, alpha), cx, 23 * s * Z + 0.004, cy, 0.2 * s, 0.01, 0.2 * s, false);
  }
  /** The presidencia municipal: portales below, balconies above, and a clock tower with the real time. */
  private presidencia(gx: number, gy: number, alpha = 1) {
    const P = this.stones, w = 2.5, d = 1.6, h = 36 * Z, x = gx - w / 2, z = gy - d / 2;
    const dark = "#7A5A48", lit = this.night ? this.mat(P.window, alpha, "glow") : this.mat(P.window, alpha);
    this.box(x, 0, z, w, h, d, [P.wallR, P.wallR, P.cantera, P.wallL, P.wallL, P.wallL], alpha);
    this.box(x - 0.06, h, z - 0.06, w + 0.12, 4 * Z, d + 0.12, P.cantera, alpha);
    // portales and balconies on both faces we see first: +z (n arches along x) and +x (along z)
    for (const [n, len, face] of [[5, w, "z"], [3, d, "x"]] as const) {
      for (let i = 0; i < n; i++) {
        const u = ((i + 0.5) / n) * len, aw = (len / n) * 0.62, ah = 11 * Z;
        const at = (dx: number, dz: number) => (face === "z" ? [x + u + dx, z + d + dz] : [x + w + dz, z + u + dx]);
        const [ax, az] = at(0, 0.011);
        const sx = face === "z" ? aw : 0.02, sz = face === "z" ? 0.02 : aw;
        this.part(this.geo.box, this.mat(dark, alpha), ax, ah / 2, az, sx, ah, sz, false);
        const disc = this.part(this.geo.cyl, this.mat(dark, alpha), ax, ah, az, aw / 2, 0.02, aw / 2, false);
        disc.rotation.set(face === "z" ? Math.PI / 2 : 0, 0, face === "x" ? Math.PI / 2 : 0);
        this.part(this.geo.box, lit, ax, h * 0.71, az, face === "z" ? aw * 0.8 : 0.02, h * 0.22, face === "z" ? 0.02 : aw * 0.8, false);
        const [bx, bz] = at(0, 0.05);
        this.part(this.geo.box, this.mat(P.iron, alpha), bx, h * 0.585, bz, face === "z" ? aw * 1.05 : 0.1, 0.025, face === "z" ? 0.1 : aw * 1.05, false);
      }
    }
    // the clock tower
    const tw = 0.72, z0 = h + 4 * Z, th = 28 * Z, tx = gx - tw / 2, tz = gy - tw / 2;
    this.box(tx, z0, tz, tw, th, tw, [P.wallR, P.wallR, P.cantera, P.wallL, P.wallL, P.wallL], alpha);
    this.box(tx - 0.05, z0 + th, tz - 0.05, tw + 0.1, 3 * Z, tw + 0.1, P.cantera, alpha);
    const rh = 16 * Z;
    this.part(this.geo.roof, this.mat(P.roof, alpha), gx, z0 + th + 3 * Z + rh / 2, gy, tw + 0.12, rh, tw + 0.12);
    const now = new Date(), hr = ((now.getHours() % 12) + now.getMinutes() / 60) * (Math.PI / 6), mn = now.getMinutes() * (Math.PI / 30);
    const zc = z0 + th * 0.58, cr = 0.22;
    for (const face of ["z", "x"] as const) {
      const fx = face === "z" ? gx : tx + tw + 0.012, fz = face === "z" ? tz + tw + 0.012 : gy;
      const disc = this.part(this.geo.cyl, this.night ? this.mat("#FFF3C4", alpha, "glow") : this.mat("#FBF6EA", alpha), fx, zc, fz, cr, 0.02, cr, false);
      disc.rotation.set(face === "z" ? Math.PI / 2 : 0, 0, face === "x" ? Math.PI / 2 : 0);
      for (const [a, k, t] of [[hr, 0.55, 0.035], [mn, 0.85, 0.022]] as const) {
        // a hand pointing at angle a (clockwise from twelve) on this face
        const len = cr * k, ux = Math.sin(a) * len / 2, uy = Math.cos(a) * len / 2;
        const hand = this.part(this.geo.box, this.mat("#2B2118", alpha), face === "z" ? fx + ux : fx + 0.012, zc + uy, face === "z" ? fz + 0.012 : fz - ux, face === "z" ? t : 0.01, len, face === "z" ? 0.01 : t, false);
        if (face === "z") hand.rotation.z = -a; else hand.rotation.x = -a;
      }
    }
    // the flag on its pole at the corner of the roof
    const px = x + w - 0.25, pz = z + 0.25, ph = 0.95;
    this.part(this.geo.post, this.mat(this.night ? "#8C7AB0" : "#6B5444", alpha), px, h + ph / 2, pz, 0.015, ph, 0.015, false);
    ["#006847", "#FFFFFF", "#CE1126"].forEach((col, i) => this.part(this.geo.box, this.mat(col, alpha, "glow"), px + 0.06 + i * 0.1, h + ph - 0.14, pz, 0.1, 0.26, 0.01, false));
  }
  /** The arch where calls come in. */
  private arch(x: number, z: number, s: number) {
    const V = this.V, h = 1.1 * s;
    this.box(x - 0.95 * s, 0, z - 0.2 * s, 0.45 * s, h, 0.4 * s, V.stone);
    this.box(x + 0.5 * s, 0, z - 0.2 * s, 0.45 * s, h, 0.4 * s, V.stone);
    this.box(x - 0.95 * s, h, z - 0.2 * s, 1.9 * s, 0.25 * s, 0.4 * s, V.stone);
    this.part(this.geo.gable, this.mat(V.roof), x, h + 0.25 * s, z, 2.1 * s, 0.22 * s, 0.6 * s);
  }
  private signpost(x: number, z: number, status: Status, s: number) {
    const h = 1.1 * s, c = status === "bad" ? "#B3261E" : status === "slow" ? "#A86A0A" : "#CC7334";
    this.part(this.geo.post, this.mat("#7A4430"), x, h / 2 + 0.1, z, 0.05 * s, h + 0.2, 0.05 * s);
    this.part(this.geo.box, this.mat(c), x + 0.1 * s, h, z + 0.05, 0.95 * s, 0.38 * s, 0.06);
    const tip = this.part(this.geo.roof, this.mat(c), x + 0.68 * s, h, z + 0.05, 0.38 * s, 0.26 * s, 0.06);
    tip.rotation.z = -Math.PI / 2;
  }
  /** The ring on the ground around a pueblo or a house: its health. */
  private ring(cx: number, cy: number, y: number, r: number, color: string, lw: number, alpha: number, pulse = false) {
    const g = new THREE.RingGeometry(r - lw / 2, r + lw / 2, 48).rotateX(-Math.PI / 2);
    this.owned.push(g);
    const m = new THREE.Mesh(g, this.mat(color, alpha * (color === this.P.muted ? 0.6 : 0.9), "glow"));
    m.position.set(cx, y + 0.012, cy);
    this.root.add(m);
    if (pulse && alpha > 0.5) {
      const p = new THREE.Mesh(g, this.mat(color, 0.35, "glow"));
      p.position.copy(m.position);
      this.root.add(p);
      this.pulses.push(p);
    }
  }
  /** A strip lying on the land along some points, cut at the land's edges when it has them. */
  private ribbon(pts: THREE.Vector3[], width: number, color: string, y: number, w = Infinity, d = Infinity, alpha = 1) {
    const line = new THREE.CatmullRomCurve3(pts).getPoints(60), pos: number[] = [], index: number[] = [];
    line.forEach((p, i) => {
      const a = line[Math.max(0, i - 1)], b = line[Math.min(line.length - 1, i + 1)], len = Math.hypot(b.x - a.x, b.z - a.z) || 1;
      const nx = (-(b.z - a.z) / len) * (width / 2), nz = ((b.x - a.x) / len) * (width / 2);
      for (const k of [1, -1]) pos.push(clamp(p.x + nx * k, w === Infinity ? -1e6 : 0, w), y, clamp(p.z + nz * k, d === Infinity ? -1e6 : 0, d));
      if (i) index.push(2 * i - 2, 2 * i - 1, 2 * i, 2 * i, 2 * i - 1, 2 * i + 1);
    });
    const g = new THREE.BufferGeometry();
    g.setAttribute("position", new THREE.Float32BufferAttribute(pos, 3));
    g.setIndex(index); g.computeVertexNormals();
    this.owned.push(g);
    const m = new THREE.Mesh(g, this.mat(color, alpha, "flag"));
    m.receiveShadow = true;
    this.root.add(m);
  }
  /**
   * A road of earth: as wide as its calls, its edge red when they fail and
   * amber when they are slow, with its travelers; a road nobody measured is
   * a dashed footpath.
   */
  private road(w: Way, alpha: number) {
    const V = this.V, s = w.road.status, edge = s === "bad" ? "#B3261E" : s === "slow" ? "#C47A0C" : V.earthD, width = w.w / U;
    const pts = Array.from({ length: 13 }, (_, i) => this.at(along(w, i / 12)));
    if (this.selected("road", w.road.id)) this.ribbon(pts, width + 0.34, this.P.accent, 0.014, undefined, undefined, 1);
    if (s === "none") {
      const n = Math.max(6, Math.round(pts[0].distanceTo(pts[12]) * 2.4));
      for (let i = 0; i < n; i++) { const a = this.at(along(w, i / n)), b = this.at(along(w, (i + 0.5) / n)); this.ribbon([a, a.clone().lerp(b, 0.5), b], Math.max(0.12, width), V.earthD, 0.02, undefined, undefined, alpha); }
    } else {
      this.ribbon(pts, width + (s === "ok" ? 0.1 : 0.17), edge, 0.018, undefined, undefined, alpha);
      this.ribbon(pts, width, V.earth, 0.024, undefined, undefined, alpha);
    }
    // which way it goes
    const at = this.at(along(w, 0.6)), to = this.at(along(w, 0.63)), tan = to.clone().sub(at).normalize(), c = Math.max(0.11, width * 0.28);
    const tip = this.part(this.geo.cone, this.mat(V.stroke, alpha), at.x, 0.06, at.z, c, c * 2, 0.03, false);
    tip.quaternion.setFromRotationMatrix(new THREE.Matrix4().makeBasis(new THREE.Vector3(-tan.z, 0, tan.x), tan, new THREE.Vector3(0, 1, 0)));
    this.roadHits.push({ pick: { kind: "road", id: w.road.id }, pts });
    if (!w.travelers) return;
    const size = 1.0 * this.plan!.k, sprites: THREE.Sprite[] = [];
    for (let i = 0; i < w.travelers; i++) {
      const sp = new THREE.Sprite(new THREE.SpriteMaterial({ transparent: true, alphaTest: 0.2, opacity: alpha }));
      sp.center.set(0.5, 4 / 46);
      sp.scale.set((52 / 40) * size, (46 / 40) * size, 1);
      this.root.add(sp);
      sprites.push(sp);
    }
    this.flows.push({ way: w, alpha, sprites });
  }
}
