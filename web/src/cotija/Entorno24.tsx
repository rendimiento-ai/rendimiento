// The Environment in Cotija v24: its head and sections, and the small pieces its pages share (chips, folds, tiles and
// the street of the nodes). Vector drawings from Cotija v24; Lucide glyphs, ISC, see /lucide-LICENSE.txt.
import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { session, type EnvNode } from "../api";
import { t } from "../i18n";
import { flor, iconos } from "./Arte";
import { Pueblo } from "./Pueblo";
import { Glifo, type Trazo } from "./Servicios24";
import "./entorno24.css";

const caja = <><path d="M11 21.73a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73z" /><path d="M12 22V12" /><path d="m3.3 7 7.703 4.734a2 2 0 0 0 1.994 0L20.7 7" /></>;
const propios = {
  box: caja,
  package: <>{caja}<path d="m7.5 4.27 9 5.15" /></>,
  branch: <><path d="M6 3v12" /><circle cx="18" cy="6" r="3" /><circle cx="6" cy="18" r="3" /><path d="M18 9a9 9 0 0 1-9 9" /></>,
  mail: <><rect width="20" height="16" x="2" y="4" rx="2" /><path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7" /></>,
  cpu: <><rect x="4" y="4" width="16" height="16" rx="2" /><rect x="8" y="8" width="8" height="8" rx="1" /><path d="M9 1v3M15 1v3M9 20v3M15 20v3M1 9h3M1 15h3M20 9h3M20 15h3" /></>,
  clock: <><circle cx="12" cy="12" r="10" /><path d="M12 6v6l4 2" /></>,
  plus: <path d="M5 12h14M12 5v14" />,
  refresh: <><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" /><path d="M21 3v5h-5" /><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" /><path d="M8 16H3v5" /></>,
  pause: <><rect x="14" y="4" width="4" height="16" rx="1" /><rect x="6" y="4" width="4" height="16" rx="1" /></>,
  activity: <path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2" />,
  sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2m-7.07-14.07 1.41 1.41m11.32 11.32 1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" /></>,
  play: <path d="M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z" />,
  caminos: <><circle cx="6" cy="19" r="3" /><path d="M9 19h8.5a3.5 3.5 0 0 0 0-7h-11a3.5 3.5 0 0 1 0-7H15" /><circle cx="18" cy="5" r="3" /></>,
  pull: <><circle cx="18" cy="18" r="3" /><circle cx="6" cy="6" r="3" /><path d="M13 6h3a2 2 0 0 1 2 2v7M6 9v12" /></>,
  commit: <><circle cx="12" cy="12" r="3" /><path d="M3 12h6M15 12h6" /></>,
  reloj: <><path d="M10 2h4M12 14l3-3" /><circle cx="12" cy="14" r="8" /></>,
  paralelo: <><circle cx="12" cy="18" r="3" /><circle cx="6" cy="6" r="3" /><circle cx="18" cy="6" r="3" /><path d="M18 9v2c0 .6-.4 1-1 1H7c-.6 0-1-.4-1-1V9M12 12v3" /></>,
  cronologia: <path d="M8 6h10M6 12h9M11 18h7" />,
  server: <><rect width="20" height="8" x="2" y="2" rx="2" /><rect width="20" height="8" x="2" y="14" rx="2" /><path d="M6 6h.01M6 18h.01" /></>,
} satisfies Record<string, ReactNode>;

export type Dib = Trazo | keyof typeof propios | "boxes";

/** A glyph, in the color of the text beside it. */
export function Dibujo24({ de }: { de: Dib }) {
  if (de === "boxes") return iconos.boxes;
  if (!(de in propios)) return <Glifo de={de as Trazo} />;
  return (
    <svg className="glifo24" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      {propios[de as keyof typeof propios]}
    </svg>
  );
}

export type Tono = "ok" | "run" | "warn" | "bad" | "wait";

/** A state in words, with its glyph and color. */
export function Ficha24({ tono, de, children }: { tono: Tono; de?: Dib; children: ReactNode }) {
  const glifo: Record<Tono, Dib> = { ok: "check", run: "clock", warn: "alert", bad: "cross", wait: "dash" };
  return <span className={`ficha-entorno24 ${tono}`}><Dibujo24 de={de ?? glifo[tono]} />{children}</span>;
}

/** The glyph of a row, on its colored square. */
export function Sello24({ tono, de }: { tono: Tono; de: Dib }) {
  return <i className={`sello-entorno24 ${tono}`}><Dibujo24 de={de} /></i>;
}

/** A talavera tile. The page has one MarcoAzulejo (Servicios24). */
export function Teja24({ color, de }: { color: string; de: Dib }) {
  return (
    <svg className="teja-entorno24" aria-hidden="true" viewBox="0 0 64 64" style={{ color }}>
      <use href="#azulejo-servicio" />
      <svg x="17" y="17" width="30" height="30"><Dibujo24 de={de} /></svg>
    </svg>
  );
}

/** A panel with its title, what stands at its right and its rows. */
export function Panel24({ titulo, lado, id, children }: { titulo: string; lado?: ReactNode; id?: string; children: ReactNode }) {
  return (
    <section className="panel-entorno24" aria-labelledby={id}>
      <div className="cabeza-entorno24"><h2 id={id}>{titulo}</h2>{lado}</div>
      {children}
    </section>
  );
}

/** A fold of a panel. What is inside is asked for only once it opens. */
export function Pliegue24({ id, titulo, lado, abierto = false, children }: { id?: string; titulo: ReactNode; lado?: ReactNode; abierto?: boolean; children: ReactNode }) {
  const [open, setOpen] = useState(abierto);
  return (
    <details className="pliegue-entorno24" id={id} open={open} onToggle={(e) => { if (e.target === e.currentTarget) setOpen(e.currentTarget.open); }}>
      <summary>{typeof titulo === "string" ? <span>{titulo}</span> : titulo}{lado}</summary>
      {open && <div className="dentro-entorno24">{children}</div>}
    </details>
  );
}

/** A link to somewhere else, with its arrow. */
export function Ir24({ a, children }: { a: string; children: ReactNode }) {
  return <Link className="ir-entorno24" to={a}>{children}<Dibujo24 de="arrow" /></Link>;
}

export type Parte = "estado" | "actualizaciones" | "complementos" | "conexiones" | "respaldos" | "ajustes";

const partes = (): [Parte, string, string, string, ReactNode, string][] => [
  ["estado", "/environment", t("Status"), t("Health and notices of the cluster"), iconos.activity, "activity"],
  ["actualizaciones", "/environment?parte=actualizaciones", t("Updates"), t("Version and restart"), <Dibujo24 de="package" />, "orbit"],
  ["complementos", "/addons", t("Add-ons"), t("Install and review services"), iconos.boxes, "orbit"],
  ["conexiones", "/environment?parte=conexiones", t("Connections"), t("Connected services"), iconos.network, "orbit"],
  ["respaldos", "/environment?parte=respaldos", t("Backups"), t("Copies and restores"), <Dibujo24 de="database" />, "sprout"],
  ["ajustes", "/environment?parte=ajustes", t("Live settings"), t("Options of the platform"), <Dibujo24 de="gear" />, "opciones-entorno24"],
];

/** The sections of the Environment; on a phone, one button opens them. */
function Secciones({ parte }: { parte: Parte }) {
  const [open, setOpen] = useState(false);
  // Only the platform's administrators change its settings and its add-ons.
  const tabs = partes().filter(([id]) => session.operator || (id !== "ajustes" && id !== "complementos"));
  const teja = ([, , nombre, pie, glifo, color]: (typeof tabs)[number]) => (
    <>
      <i className={"mark24 " + color}>{glifo}</i>
      <span><b>{nombre}</b><small>{pie}</small></span>
    </>
  );
  return (
    <nav className="secciones24 secciones-entorno24" aria-label={t("Environment")}>
      <button aria-expanded={open} onClick={() => setOpen(!open)}>
        {teja(tabs.find(([id]) => id === parte) ?? tabs[0])}
        <strong>{t("Change")}<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round"><path d="m6 9 6 6 6-6" /></svg></strong>
      </button>
      <div className={open ? "open" : ""}>
        {tabs.map((tab) => (
          <Link key={tab[0]} to={tab[1]} aria-current={tab[0] === parte ? "page" : undefined} onClick={() => setOpen(false)}>{teja(tab)}</Link>
        ))}
      </div>
    </nav>
  );
}

/** A hummingbird over the town (the Environment), or two gears turning (its workshop: updates and add-ons). */
function Adorno({ taller }: { taller: boolean }) {
  const engrane = (color: string) => (
    <g className="engrane-entorno24" fill={color} stroke="#663a29" strokeWidth="1.5">
      {Array.from({ length: 8 }, (_, i) => <rect key={i} transform={`rotate(${i * 45})`} x="-4" y="-20" width="8" height="11" rx="2" />)}
      <circle r="15" /><circle r="8" fill="#fff1cb" /><path fill="#ed9537" d="M0-7L6 0 0 7-6 0Z" />
    </g>
  );
  return (
    <svg className="adorno-entorno24" aria-hidden="true" viewBox="0 0 560 186" preserveAspectRatio="xMidYMax meet">
      {taller ? (
        <><g transform="translate(70 87) scale(.94)">{engrane("#d83c58")}</g><g transform="translate(440 87) scale(.7)">{engrane("#00897e")}</g></>
      ) : (
        <g transform="translate(4 100) rotate(8) scale(.95)">
          <g className="colibri-entorno24" stroke="#234541" strokeWidth="1.7" strokeLinejoin="round">
            <path fill="#227f8a" d="M-7 3-36 22-15 16-26 25 1 11Z" />
            <path fill="#169873" d="M-19 9Q4-23 14-10Q24 11-19 9Z" />
            <path fill="#d63362" d="M16-3Q12 15-8 10L4-1Z" />
            <path d="M15-7 36 1 15-4Z" fill="#43262e" />
            <path fill="#55bda2" d="M-5 3Q-30-7-26-33Q0-22-5 3Z" />
            <path d="M-5 3-21-22-13-1" fill="#24668c" />
            <circle cx="10" cy="-7" r="2.5" fill="white" />
          </g>
        </g>
      )}
    </svg>
  );
}

/** The top of a page of the Environment: where the person is, its name and how it goes, the town and the sections. */
export function EncabezadoEntorno({ parte, rastro, titulo, icono = iconos.sun, children }: { parte?: Parte; rastro: ReactNode; titulo: string; icono?: ReactNode; children: ReactNode }) {
  return (
    <>
      <div className="hero24">
        <div className="rastro24">{icono}{rastro}</div>
        <h1>{titulo}</h1>
        {children}
        <Pueblo flags={18} />
        <Adorno taller={parte === "actualizaciones" || parte === "complementos"} />
      </div>
      {parte && <Secciones parte={parte} />}
    </>
  );
}

const fachadas = ["#e6a74a", "#d77563", "#50a191", "#bd7290", "#e2b14e", "#638bb1", "#d58551", "#87a45d"];
const alturas = [43, 51, 42, 50, 48, 41, 53, 46];

/** A node's house: its windows light up and its chimney smokes when its processor works; the one in charge has a clock. */
function Fachada({ i, reloj, cpu, dormida }: { i: number; reloj: boolean; cpu: number; dormida: boolean }) {
  const y = alturas[i % 8];
  const ventana = (x: number, luz: boolean) => (
    <>
      <rect className={luz ? "luz-entorno24" : undefined} x={x} y={y + 10} width="14" height="16" rx="2" stroke="#ffe5bd" strokeWidth="2" fill={luz ? "#ffdb84" : "#504453"} />
      <path stroke="#f5d19c" strokeWidth="1.7" d={`M${x + 7} ${y + 10}v16m-7-8h14`} />
    </>
  );
  const girasol = (x: number, dy: number, s: number) => <svg x={x - 18 * s} y={dy - 18 * s} width={36 * s} height={36 * s} viewBox="-18 -18 36 36">{flor.props.children}</svg>;
  return (
    <svg className={`fachada-entorno24${dormida ? " dormida" : ""}`} aria-hidden="true" viewBox="0 0 116 100">
      <ellipse cx="58" cy="92" rx="54" ry="5" fill="#ad8755" opacity=".19" />
      <path d="M12 90V63m91 27V68" stroke="#82502e" strokeWidth="4" />
      <ellipse cx="12" cy="61" rx="10" ry="21" fill="#53845e" /><ellipse cx="102" cy="66" rx="11" ry="17" fill="#739462" />
      <rect x="20" y={y} width="76" height={91 - y} fill={fachadas[i % 8]} /><path d="M20 83h76v8H20z" fill="#a44331" />
      <path d={`M82 ${y - 4}v-20h9v20`} fill="#954834" />
      {cpu >= 0.6 && <g className="humo-entorno24" fill="#b8a58e"><circle cx="86" cy={y - 29} r="4" /><circle cx="81" cy={y - 35} r="3" /></g>}
      <path d={`M13 ${y + 1}l11-15h67l11 15z`} fill="#af442d" /><path d={`M20 ${y - 8}h77`} stroke="#d8794b" strokeWidth="4" />
      {Array.from({ length: 13 }, (_, j) => <path key={j} d={`M${14 + 7 * j} ${y}q3 7 7 0`} stroke="#983e2d" fill="#bb542b" strokeWidth="2" />)}
      <path d="M47 91V69a11 11 0 0 1 22 0v22z" fill="#80432d" stroke="#ffe0aa" strokeWidth="3" />
      <path d="M58 64v27" stroke="#63331e" strokeWidth="1.5" /><circle cx="62" cy="78" r="1.3" fill="#ffda6b" />
      {ventana(26, cpu >= 0.25)}{ventana(75, cpu >= 0.5)}
      {reloj && <><circle cx="58" cy={y - 13} r="10" fill="#fff2cd" stroke="#a15333" strokeWidth="3" /><path d={`M58 ${y - 19}v6l4 2`} stroke="#714334" fill="none" strokeWidth="2" /></>}
      {girasol(16, 86, 0.32)}{girasol(99, 85, 0.36)}{girasol(106, 90, 0.24)}
    </svg>
  );
}

/** From this share of its memory on, a node is too full. */
const LLENO = 0.85;
const may = (x: string) => x.charAt(0).toUpperCase() + x.slice(1);
const parteDe = (v: number | undefined, total: number) => (v !== undefined && total ? Math.min(1, v / total) : undefined);

/** How a node is, in two words, and what is wrong with it, if anything. */
export function estadoDeNodo(n: EnvNode): { tono: "ok" | "warn" | "bad" | "wait"; texto: string; nota?: string; cpu?: number; mem?: number } {
  const cpu = parteDe(n.cpuUsed, n.cpuCores);
  const mem = parteDe(n.memUsed, n.memBytes);
  if (!n.ready) return n.aRatos ? { tono: "wait", texto: t("«a ratos», off"), cpu, mem } : { tono: "bad", texto: may(t("down")), nota: may(t("down")), cpu, mem };
  const nota = n.pressure?.length ? may(t("pressure")) : n.unschedulable ? may(t("cordoned")) : (mem ?? 0) >= LLENO ? t("Memory is high") : undefined;
  return { tono: nota ? "warn" : "ok", texto: nota ? t("Notice") : t("Ready"), nota, cpu, mem };
}

/** A node of the street: pressed, its figures show under it. */
export function CasaNodo({ n, i, on, onPick }: { n: EnvNode; i: number; on: boolean; onPick: () => void }) {
  const e = estadoDeNodo(n);
  const pct = (x?: number) => (x === undefined ? "—" : `${Math.round(x * 100)}%`);
  return (
    <button className="casa-entorno24" onClick={onPick} aria-pressed={on}
      aria-label={t("{name}: processor {cpu}, memory {mem}", { name: n.name, cpu: pct(e.cpu), mem: pct(e.mem) }) + ` · ${e.nota ?? e.texto}`}>
      <Fachada i={i} reloj={!!n.roles?.some((r) => r === "control-plane" || r === "master")} cpu={n.ready ? (e.cpu ?? 0) : 0} dormida={!n.ready} />
      <strong>{n.name}</strong>
      <small><i className={`farolito-entorno24 ${e.tono}`} />{e.texto}</small>
    </button>
  );
}

/** A bar of how much of something is used. */
export function Barra24({ nombre, v }: { nombre: string; v?: number }) {
  const p = v === undefined ? 0 : Math.round(v * 100);
  return (
    <div className="barra-entorno24">
      <div><span>{nombre}</span><b>{v === undefined ? "—" : `${p}%`}</b></div>
      <div role="meter" aria-label={nombre} aria-valuemin={0} aria-valuemax={100} aria-valuenow={p} aria-valuetext={v === undefined ? t("no live usage") : undefined}><i className={p >= 85 ? "alta" : undefined} style={{ width: `${p}%` }} /></div>
    </div>
  );
}
