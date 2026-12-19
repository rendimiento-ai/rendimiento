// The pieces of the valley as vector drawings on a canvas, each standing on
// (0, 0) with up being negative: houses, the well, the jar, the arch, the
// travelers. maqueta2d.ts places them; maqueta3d.ts uses the travelers.
import { banderaActual, pintarBandera } from "../banderas";
import { shade, type P, type Valley } from "./maqueta";

type C = CanvasRenderingContext2D;

export function poly(c: C, pts: number[], fill?: string, stroke?: string, lw = 1) {
  c.beginPath(); c.moveTo(pts[0], pts[1]);
  for (let i = 2; i < pts.length; i += 2) c.lineTo(pts[i], pts[i + 1]);
  c.closePath();
  if (fill) { c.fillStyle = fill; c.fill(); }
  if (stroke) { c.strokeStyle = stroke; c.lineWidth = lw; c.stroke(); }
}
export function oval(c: C, x: number, y: number, rx: number, ry: number, fill?: string, stroke?: string, lw = 1) {
  c.beginPath(); c.ellipse(x, y, rx, ry, 0, 0, Math.PI * 2);
  if (fill) { c.fillStyle = fill; c.fill(); }
  if (stroke) { c.strokeStyle = stroke; c.lineWidth = lw; c.stroke(); }
}
const rect = (c: C, x: number, y: number, w: number, h: number, fill: string) => { c.fillStyle = fill; c.fillRect(x, y, w, h); };
/** A curve through points. */
export function curve(c: C, pts: P[]) {
  c.beginPath(); c.moveTo(pts[0].x, pts[0].y);
  for (let i = 1; i < pts.length - 1; i++) c.quadraticCurveTo(pts[i].x, pts[i].y, (pts[i].x + pts[i + 1].x) / 2, (pts[i].y + pts[i + 1].y) / 2);
  c.lineTo(pts[pts.length - 1].x, pts[pts.length - 1].y);
}
/** Runs a drawing at (x, y), `s` times its size. */
export function at(c: C, x: number, y: number, s: number, draw: () => void) { c.save(); c.translate(x, y); c.scale(s, s); draw(); c.restore(); }

function arched(c: C, x: number, y: number, w: number, h: number, fill: string) {
  c.beginPath(); c.moveTo(x, y); c.lineTo(x, y - h + w / 2); c.arc(x + w / 2, y - h + w / 2, w / 2, Math.PI, 0); c.lineTo(x + w, y); c.closePath(); c.fillStyle = fill; c.fill();
}

const petals = ["#EE6A3B", "#F6A623", "#C9264D", "#F3C033"];
export function flowers(c: C, x: number, y: number, n: number, gap = 5.4) {
  for (let i = 0; i < n; i++) {
    const fx = x + i * gap, fy = y + (i % 2 ? -1.6 : 0);
    oval(c, fx, fy + 2.4, 3, 2, "#467A48");
    for (const [dx, dy] of [[-1.5, 0], [1.5, 0], [0, -1.5], [0, 1.5]]) oval(c, fx + dx, fy + dy, 1.7, 1.7, petals[i % 4]);
    oval(c, fx, fy, 1.1, 1.1, "#FFE08A");
  }
}

export interface House { w: number; h: number; wall: string; roof: string; band: string; awning?: boolean; balcony?: boolean; chimney?: boolean }
/** A house: its front, a side in shade, a band of its barrio's color at the foot and a roof of tiles. */
export function house(c: C, V: Valley, o: House) {
  const { w, h, wall, roof, band } = o, d = w * 0.26, up = d * 0.5, x = -w / 2, rh = 11 + w * 0.1;
  poly(c, [x + w, 0, x + w + d, -up, x + w + d, -up - h, x + w, -h], V.wallR);
  poly(c, [x + w, 0, x + w + d, -up, x + w + d, -up - h * 0.15, x + w, -h * 0.15], shade(band, -0.28));
  poly(c, [x + w + d * 0.3, -up * 0.3 - h * 0.38, x + w + d * 0.72, -up * 0.72 - h * 0.38, x + w + d * 0.72, -up * 0.72 - h * 0.7, x + w + d * 0.3, -up * 0.3 - h * 0.7], V.glass);
  rect(c, x, -h, w, h, wall);
  rect(c, x, -h * 0.15, w, h * 0.15, band);
  // beams under the eave
  for (let i = 0; i * 5 < w - 3; i++) rect(c, x + 2 + i * 5, -h + 1, 2.4, 2.6, V.roofD);
  // the roof: the slope we see, its tiles, and the end in shade
  poly(c, [x - 4, -h + 1, x + 6, -h - rh, x + w + 3, -h - rh, x + w + 4, -h + 1], roof);
  c.strokeStyle = shade(roof, 0.28); c.lineWidth = 1.6;
  c.beginPath();
  for (let i = 1; i * 5.2 < w; i++) { c.moveTo(x + i * 5.2 - 3, -h); c.lineTo(x + 6 + i * 5.2 * ((w - 3) / w) - 1, -h - rh + 1.5); }
  c.stroke();
  poly(c, [x + w + 4, -h + 1, x + w + 3, -h - rh, x + w + d + 3, -h - up + 1], V.roofD);
  rect(c, x - 4, -h + 0.2, w + 8, 1.8, shade(roof, -0.3));
  // the door and its windows
  const dw = Math.min(11, w * 0.22);
  arched(c, -dw / 2 - 1.6, 0, dw + 3.2, h * 0.5 + 2, V.frame);
  arched(c, -dw / 2, 0, dw, h * 0.5, V.door);
  oval(c, dw / 2 - 2.4, -h * 0.2, 0.9, 0.9, "#F3C05A");
  const ww = Math.min(9, w * 0.17);
  for (const wx of [x + w * 0.2 - ww / 2, x + w * 0.8 - ww / 2]) {
    arched(c, wx - 1.5, -h * 0.2, ww + 3, h * 0.34 + 1.5, V.frame);
    arched(c, wx, -h * 0.2 - 1, ww, h * 0.34 - 1, V.glass);
    rect(c, wx + ww / 2 - 0.5, -h * 0.52, 1, h * 0.3, V.frame); rect(c, wx, -h * 0.36, ww, 1, V.frame);
  }
  if (o.balcony) {
    rect(c, x + w * 0.1, -h * 0.84, w * 0.8, h * 0.17, V.frame);
    for (let i = 0; i < 7; i++) rect(c, x + w * 0.1 + i * ((w * 0.8 - 3) / 6), -h * 0.84, 3, h * 0.17, "#7C4A33");
    rect(c, x + w * 0.08, -h * 0.67, w * 0.84, 1.8, V.roofD);
  }
  if (o.awning) {
    const n = 8, aw = (w * 0.94) / n, ay = -h * 0.66;
    for (let i = 0; i < n; i++) {
      const ax = x + w * 0.03 + i * aw;
      c.beginPath(); c.moveTo(ax, ay); c.lineTo(ax + aw, ay); c.lineTo(ax + aw, ay + 5); c.arc(ax + aw / 2, ay + 5, aw / 2, 0, Math.PI); c.closePath();
      c.fillStyle = i % 2 ? V.frame : band; c.fill();
    }
  }
  if (o.chimney) { rect(c, x + w * 0.62, -h - rh - 6, 8, 12, V.stone); rect(c, x + w * 0.62 - 1.5, -h - rh - 8, 11, 3, V.roofD); }
}

export function tree(c: C, V: Valley, kind: number) {
  oval(c, 6, 1, 17, 4.6, V.shade);
  rect(c, -2, -20, 4, 20, V.trunk);
  if (kind % 2) {
    const leaf = (k: number, dx: number, dy: number, fill: string) => {
      c.beginPath(); c.moveTo(dx, dy - 46 * k); c.bezierCurveTo(dx + 13 * k, dy - 28 * k, dx + 11 * k, dy - 8 * k, dx, dy - 7 * k); c.bezierCurveTo(dx - 11 * k, dy - 8 * k, dx - 13 * k, dy - 28 * k, dx, dy - 46 * k); c.fillStyle = fill; c.fill();
    };
    leaf(1.08, 0, 0, V.pine[0]); leaf(0.72, -2.6, -12, V.pine[1]);
    return;
  }
  const [dark, light] = kind ? [V.round[2], V.round[3]] : [V.round[0], V.round[1]];
  for (const [x, y, r] of [[-9, -22, 9.5], [9, -22, 9], [0, -35, 11.5], [0, -20, 10], [-7, -31, 9], [8, -31, 8]]) oval(c, x, y, r, r * 0.95, dark);
  for (const [x, y, r] of [[-6, -34, 7], [2, -38, 7], [-9, -26, 5]]) oval(c, x, y, r, r * 0.85, light);
}

/** A stone well under its little roof: a database. */
export function well(c: C, V: Valley) {
  oval(c, 0, 0, 24, 9, V.stoneD); rect(c, -24, -10, 48, 10, V.stoneD); oval(c, 0, -10, 24, 9, V.frame); oval(c, 0, -10, 18, 6, V.water);
  rect(c, -21, -46, 4, 37, "#8E4A30"); rect(c, 17, -46, 4, 37, "#8E4A30");
  poly(c, [-32, -43, 0, -66, 32, -43], V.roof); poly(c, [-32, -43, 32, -43, 29, -39, -29, -39], V.roofD);
  rect(c, -0.7, -44, 1.4, 22, "#6B4A36"); poly(c, [-5, -24, 5, -24, 3.6, -14, -3.6, -14], "#9A6A3C"); rect(c, -5, -24, 10, 1.8, "#6B4A36");
}
/** A clay jar: a cache. */
export function jar(c: C, V: Valley) {
  oval(c, 2, 0, 20, 6, V.shade);
  oval(c, 0, -18, 19, 18, "#C2613A"); oval(c, -6, -22, 8, 11, "#DC8455");
  rect(c, -8, -42, 16, 9, "#A44C2B"); oval(c, 0, -42, 10.5, 3.6, "#C2613A"); oval(c, 0, -42, 7, 2.2, "#5F2C1C");
  c.strokeStyle = "#F3C05A"; c.lineWidth = 2.4; c.beginPath(); c.ellipse(0, -18, 18, 5, 0, 0.15, Math.PI - 0.15); c.stroke();
  c.setLineDash([2, 4]); c.strokeStyle = V.frame; c.lineWidth = 1.8; c.beginPath(); c.ellipse(0, -11, 16, 4.4, 0, 0.2, Math.PI - 0.2); c.stroke(); c.setLineDash([]);
}
/** The arch where calls come in. */
export function arch(c: C, V: Valley) {
  poly(c, [34, 0, 44, -5, 44, -55, 34, -50], V.stoneD);
  c.beginPath(); c.moveTo(-36, 0); c.lineTo(-36, -50); c.lineTo(34, -50); c.lineTo(34, 0); c.lineTo(20, 0); c.lineTo(20, -18); c.arc(-1, -18, 21, 0, Math.PI, true); c.lineTo(-22, 0); c.closePath();
  c.fillStyle = V.stone; c.fill();
  c.beginPath(); c.moveTo(20, 0); c.lineTo(20, -18); c.arc(-1, -18, 21, 0, Math.PI, true); c.lineTo(-22, 0); c.strokeStyle = V.frame; c.lineWidth = 2.4; c.stroke();
  poly(c, [-41, -50, -36, -59, 36, -59, 46, -55, 39, -50], V.roof); rect(c, -41, -51, 80, 2.4, V.roofD);
  flowers(c, -34, -2, 2); flowers(c, 23, -2, 2);
}
export function signpost(c: C, V: Valley, color: string) {
  rect(c, -2.5, -62, 5, 62, "#7A4430");
  poly(c, [-26, -56, 26, -56, 38, -45, 26, -34, -26, -34], color, shade(color, -0.35), 1.6);
  c.strokeStyle = "#FFFBEC"; c.lineWidth = 3; c.lineCap = "round"; c.lineJoin = "round";
  c.beginPath(); c.moveTo(-14, -45); c.lineTo(19, -45); c.moveTo(12, -51); c.lineTo(19, -45); c.lineTo(12, -39); c.stroke();
  flowers(c, -22, -2, 2); flowers(c, 10, -2, 3); void V;
}
export function fountain(c: C, V: Valley, time: number) {
  oval(c, 0, 0, 60, 18, V.plate, V.earthD, 1.4);
  flowers(c, -54, 0, 4); flowers(c, 38, 0, 4);
  oval(c, 0, 0, 34, 11, V.stoneD); rect(c, -34, -8, 68, 8, V.stoneD); oval(c, 0, -8, 34, 11, V.frame); oval(c, 0, -8, 29, 8.4, V.water);
  rect(c, -4, -36, 8, 28, V.stone); oval(c, 0, -36, 18, 5, V.stoneD); oval(c, 0, -38, 18, 5, V.frame); oval(c, 0, -38, 14, 3.4, V.water);
  c.setLineDash([4, 3]); c.lineDashOffset = -time * 14; c.strokeStyle = "#F4FFFA"; c.lineWidth = 2.2; c.lineCap = "round";
  for (const d of [-1, 1]) { c.beginPath(); c.moveTo(0, -40); c.quadraticCurveTo(d * 8, -62, d * 17, -40); c.moveTo(d * 17, -36); c.quadraticCurveTo(d * 25, -34, d * 25, -9); c.stroke(); }
  c.setLineDash([]);
}
/** The presidencia municipal: portales, balconies, the chosen flag and a clock that tells the real time. */
export function presidencia(c: C, V: Valley) {
  oval(c, 4, 2, 76, 15, V.plate, V.earthD, 1.4);
  poly(c, [56, 0, 72, -8, 72, -50, 56, -44], V.wallR);
  rect(c, -56, -44, 112, 44, V.walls[4]); rect(c, -58, -47, 116, 4, V.stone); rect(c, -56, -25, 112, 2, V.stoneD);
  for (let i = 0; i < 5; i++) { const x = -50 + i * 21.5; arched(c, x, 0, 14, 19, "#8A5A44"); arched(c, x + 3.5, -27, 7, 12, V.glass); rect(c, x + 1, -28, 12, 2, "#5A4034"); }
  rect(c, -14, -72, 28, 27, V.walls[0]); poly(c, [-18, -72, 0, -88, 18, -72], V.roof); rect(c, -16, -73, 32, 2.4, V.roofD);
  oval(c, 0, -59, 8.6, 8.6, "#FFFDF4", V.stoneD, 1.6);
  const now = new Date(), hr = ((now.getHours() % 12) + now.getMinutes() / 60) * (Math.PI / 6), mn = now.getMinutes() * (Math.PI / 30);
  c.strokeStyle = "#2B2118"; c.lineCap = "round";
  for (const [a, l, w] of [[hr, 4.4, 1.6], [mn, 6.8, 1]]) { c.lineWidth = w; c.beginPath(); c.moveTo(0, -59); c.lineTo(Math.sin(a) * l, -59 - Math.cos(a) * l); c.stroke(); }
  rect(c, 43, -72, 1.6, 28, "#6B5444"); pintarBandera(c, banderaActual(), 45, -72, 15, 10);
  flowers(c, -60, 3, 4); flowers(c, 42, 3, 4);
}
/** Paper flags on a string between two points. */
export function bunting(c: C, a: P, b: P, colors: string[]) {
  const n = 9, sag = 14;
  c.strokeStyle = "#8D573B"; c.lineWidth = 1.2; c.beginPath(); c.moveTo(a.x, a.y); c.quadraticCurveTo((a.x + b.x) / 2, (a.y + b.y) / 2 + sag * 2, b.x, b.y); c.stroke();
  for (let i = 0; i < n; i++) {
    const k = (i + 0.5) / n, x = a.x + (b.x - a.x) * k, y = a.y + (b.y - a.y) * k + 4 * sag * k * (1 - k);
    poly(c, [x - 6, y, x + 6, y, x + 6, y + 11, x + 3, y + 14, x, y + 11, x - 3, y + 14, x - 6, y + 11], colors[i % colors.length]);
    poly(c, [x, y + 3, x + 2.6, y + 6.5, x, y + 10, x - 2.6, y + 6.5], "#FFF3D2");
  }
}

const skins = ["#A4673F", "#8B5232", "#B97A4E"], sarapes = ["#3F5FA8", "#D98A22", "#A93B5E", "#2E8C7E", "#C0432F", "#6E4A97"];
export const WALKERS = 6;
/** A traveler facing right, 30 high: with a sombrero, or with a braid and a skirt; `leg` swings from −1 to 1. */
export function walker(c: C, who: number, leg: number) {
  const skin = skins[who % 3], cloth = sarapes[who % 6], woman = who % 3 === 2;
  oval(c, 1, 0, 8, 2.2, "#2441312e");
  c.lineCap = "round"; c.strokeStyle = "#3B2A28"; c.lineWidth = 3;
  c.beginPath(); c.moveTo(0, -10); c.lineTo(4.4 * leg, -1.4); c.lineTo(4.4 * leg + 2, -1.2); c.moveTo(0, -10); c.lineTo(-4.4 * leg, -1.4); c.lineTo(-4.4 * leg + 2, -1.2); c.stroke();
  if (woman) { poly(c, [-3, -18, 3.4, -18, 7.6, -5.6, -7, -5.6], cloth); poly(c, [-5.4, -9.6, 5.8, -9.6, 6.6, -7.8, -6.2, -7.8], "#FFE3A0"); }
  else { c.beginPath(); c.roundRect(-4.6, -19, 9.2, 11.6, 2.4); c.fillStyle = cloth; c.fill(); poly(c, [-4.6, -14.6, 4.6, -14.6, 4.6, -12.6, -4.6, -12.6], "#FFE3A0"); }
  c.strokeStyle = skin; c.lineWidth = 2.4; c.beginPath(); c.moveTo(1.4, -16.6); c.lineTo(4.6, -12.6); c.lineTo(8, -13.6); c.stroke();
  oval(c, 1, -22.4, 4.3, 4.4, skin); oval(c, 2.9, -22.8, 0.6, 0.8, "#2B1B14");
  if (woman) {
    c.beginPath(); c.arc(0.4, -23.6, 4.8, Math.PI * 0.8, Math.PI * 1.95); c.closePath(); c.fillStyle = "#2E1D1A"; c.fill();
    c.strokeStyle = "#2E1D1A"; c.lineWidth = 2.6; c.beginPath(); c.moveTo(-3.4, -22); c.quadraticCurveTo(-6, -18, -4.4, -13.6); c.stroke(); oval(c, -1.4, -27.4, 2, 2, "#EE5A52");
  } else hat(c, 0.6, -25.4, 1);
}
function hat(c: C, x: number, y: number, s: number) {
  oval(c, x, y, 8.4 * s, 2.5 * s, "#C07A1E"); oval(c, x, y - 0.7, 8.4 * s, 2.1 * s, "#F0B24A");
  poly(c, [x - 4 * s, y - 1, x - 2.8 * s, y - 5.8 * s, x + 2.8 * s, y - 5.8 * s, x + 4 * s, y - 1], "#F7C566"); rect(c, x - 3.8 * s, y - 2.6, 7.6 * s, 1.2, "#A93B2E");
}
const coats = ["#8A4B2C", "#4F3328", "#B9733D", "#6B3B2A"];
/** A rider facing right, 40 high. */
export function rider(c: C, who: number, leg: number) {
  const coat = coats[who % 4], dark = shade(coat, -0.4);
  oval(c, 0, 0, 18, 3, "#2441312e");
  c.lineCap = "round"; c.strokeStyle = dark; c.lineWidth = 3.2;
  c.beginPath();
  for (const [x, d] of [[-9, 1], [-6, -1], [8, -1], [11, 1]]) { c.moveTo(x, -12); c.lineTo(x + 2.6 * leg * d + (x > 0 ? 1.6 : -1.4), -6); c.lineTo(x + 5 * leg * d, -0.8); }
  c.stroke();
  c.strokeStyle = "#2E1D1A"; c.lineWidth = 3.4; c.beginPath(); c.moveTo(-12, -17); c.quadraticCurveTo(-19, -15, -19, -6); c.stroke();
  oval(c, 0, -15, 13.4, 6.2, coat);
  poly(c, [6, -18, 13, -29, 18.4, -31, 23.6, -25, 22, -22.6, 17, -23.4, 13, -11], coat); poly(c, [14, -30.4, 15.6, -34, 17.6, -30.4], coat);
  c.strokeStyle = "#2E1D1A"; c.lineWidth = 2.8; c.beginPath(); c.moveTo(7, -20); c.lineTo(13.4, -30); c.stroke(); oval(c, 18.4, -27.6, 0.8, 0.9, "#1E1210");
  poly(c, [-5, -21, 5, -21, 6, -15, -6, -15], sarapes[(who + 3) % 6]); rect(c, -5.8, -17, 11.6, 1.6, "#FFE3A0");
  c.save(); c.translate(0, -12.4);
  c.strokeStyle = "#3B2A28"; c.lineWidth = 3; c.beginPath(); c.moveTo(1, -8); c.lineTo(4, -1); c.lineTo(6, -0.6); c.stroke();
  c.beginPath(); c.roundRect(-4.2, -18.4, 8.6, 11, 2.4); c.fillStyle = sarapes[who % 6]; c.fill();
  c.strokeStyle = skins[who % 3]; c.lineWidth = 2.4; c.beginPath(); c.moveTo(1, -15.6); c.lineTo(5, -11); c.lineTo(9, -11.6); c.stroke();
  oval(c, 1, -21.6, 4.2, 4.3, skins[who % 3]); oval(c, 2.8, -22, 0.6, 0.8, "#2B1B14"); hat(c, 0.6, -24.6, 1); c.restore();
}

/** A xoloitzcuintle, gray and hairless: asleep when nothing is stopped, up and barking when there is a tranca. */
export function xolo(c: C, barking: boolean, time: number, night: boolean, woof: string) {
  const skin = night ? "#77748F" : "#4A4646";
  if (!barking) {
    oval(c, 0, -3, 9, 4.5, skin); oval(c, 8, -3, 3.6, 3.6, skin); poly(c, [8, -6, 9.5, -11, 11, -5.5], skin);
    if (Math.sin(time * 2) > 0.6) { c.fillStyle = night ? "#E8E2F5" : "#4A4646"; c.font = "700 8px system-ui, sans-serif"; c.fillText("z", 13, -12 - (time % 1.5) * 3); }
    return;
  }
  const wag = Math.sin(time * 14) * 0.6;
  oval(c, 0, -8, 8, 4, skin);
  for (const lx of [-5, -2, 3, 6]) rect(c, lx, -6, 1.6, 6, skin);
  oval(c, 8.5, -13, 3.8, 3.8, skin); poly(c, [7, -16, 7.5, -23, 10, -16], skin); poly(c, [10, -16, 12.5, -22, 12.5, -15], skin);
  c.strokeStyle = skin; c.lineWidth = 1.8; c.beginPath(); c.moveTo(-7, -9); c.quadraticCurveTo(-12, -12 - 4 * wag, -13, -18 - 3 * wag); c.stroke();
  if (Math.sin(time * 4) >= 0) {
    c.beginPath(); c.roundRect(14, -34, 42, 15, 7); c.fillStyle = "#FFFBEC"; c.fill(); c.strokeStyle = "#B3261E"; c.lineWidth = 1.2; c.stroke();
    c.fillStyle = "#B3261E"; c.font = "700 9px system-ui, sans-serif"; c.textAlign = "left"; c.textBaseline = "alphabetic"; c.fillText(woof, 20, -23);
  }
}
