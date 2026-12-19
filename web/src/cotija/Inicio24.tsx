// The pieces of the home page in Cotija v24: its glyphs, the flower in its
// pot each app has, the folding blocks the person orders, and what stands in
// their place while there is nothing to show.
import type { CSSProperties, ReactNode } from "react";
import { t } from "../i18n";
import { colores24 } from "./Metricas24";
import "./inicio24.css";

// Lucide glyphs, ISC, see /lucide-LICENSE.txt.
const trazos = {
  house: <><path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8" /><path d="M3 10a2 2 0 0 1 .709-1.528l7-6a2 2 0 0 1 2.582 0l7 6A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" /></>,
  ajustes: <path d="M10 5H3M12 19H3M14 3v4M16 17v4M21 12h-9M21 19h-5M21 5h-7M8 10v4M8 12H3" />,
  rama: <><circle cx="18" cy="18" r="3" /><circle cx="6" cy="6" r="3" /><path d="M13 6h3a2 2 0 0 1 2 2v7M6 9v12" /></>,
  alerta: <path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3M12 9v4M12 17h.01" />,
  bien: <><circle cx="12" cy="12" r="10" /><path d="m16 9-5.5 5.5L8 12" /></>,
  mal: <><circle cx="12" cy="12" r="10" /><path d="m15 9-6 6M9 9l6 6" /></>,
  gira: <path d="M21 12a9 9 0 1 1-6.219-8.56" />,
  espera: <><circle cx="12" cy="12" r="10" /><path d="M12 6v6l4 2" /></>,
  lupa: <><path d="m21 21-4.34-4.34" /><circle cx="11" cy="11" r="8" /></>,
  flecha: <path d="M5 12h14M12 5l7 7-7 7" />,
  afuera: <path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />,
};
export type Trazo = keyof typeof trazos;

export function Icono24({ de, className }: { de: Trazo; className?: string }) {
  return (
    <svg className={className ? `ico24 ${className}` : "ico24"} viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      {trazos[de]}
    </svg>
  );
}

const petalos = ["#f39b18", "#c13b68", "#388976", "#a06eb2", "#db6431", "#5d75c0"];

/** An app's flower in its pot, in the color of its place: open, withered while it does not answer, a bud before its first release. */
export function Maceta24({ estado, color, label }: { estado: "viva" | "marchita" | "brote"; color: number; label: string }) {
  return (
    <svg className={`maceta24 ${estado}`} viewBox="0 0 52 64" role="img" aria-label={label}>
      <path d="M26 52V22" stroke="#377052" strokeWidth="3" />
      <path fill="#50865a" d="M26 45Q9 46 7 32Q22 32 26 45M26 49Q40 48 45 35Q30 35 26 49" />
      <path fill="#bd5735" d="M13 48H39L35 62H17Z" />
      <rect x="11" y="45" width="30" height="6" rx="2" fill="#db794c" />
      <path stroke="#ffd393" strokeWidth="2" fill="none" d="M17 55l4 3 5-3 5 3 4-3" />
      <g className="corola">
        {Array.from({ length: 13 }, (_, i) => (
          <ellipse key={i} cx="26" cy="10.4" rx="4.8" ry="8.6" transform={`rotate(${(i * 360) / 13} 26 20)`} fill={petalos[color % petalos.length]} />
        ))}
        <circle cx="26" cy="20" r="8.5" fill="#c05213" />
        <circle cx="26" cy="20" r="6.5" fill="#ffce62" />
      </g>
    </svg>
  );
}

/** A folding block of the home page, with its name over it. */
export function Bloque24({ titulo, className, children }: { titulo: string; className?: string; children: ReactNode }) {
  return (
    <details className={className ? `bloque24 ${className}` : "bloque24"} open>
      <summary>{titulo}</summary>
      {children}
    </details>
  );
}

/** Bars on one line, each a share of the tallest (`mal` of it in red, on top). Their numbers are in the label and on each bar. */
export function Barras24({ barras, label, tono }: { barras: { n: number; mal?: number; title: string }[]; label: string; tono: "visitas" | "horas" }) {
  const alto = Math.max(1, ...barras.map((b) => b.n));
  return (
    <div className={`barras24 ${tono}`} role="img" aria-label={label}>
      {barras.map((b, i) => (
        <i key={i} title={b.title} style={{ height: `${(b.n / alto) * 100}%`, "--mal": `${b.n ? ((b.mal ?? 0) / b.n) * 100 : 0}%` } as CSSProperties} />
      ))}
    </div>
  );
}

/** The whole page's word when there is no list to show: no apps yet, no connection, no permission or an error. */
export function Estado24({ planta, titulo, children, acciones }: { planta: "hojas" | "flor"; titulo: string; children: ReactNode; acciones?: ReactNode }) {
  return (
    <section className="panel24 vacio24">
      <svg viewBox="0 0 260 124" aria-hidden="true">
        <circle cx="130" cy="65" r="58" fill="var(--sand24)" />
        <path fill="none" stroke="#b98450" strokeWidth="2" d="M5 9Q130 62 255 9" />
        {Array.from({ length: 10 }, (_, i) => {
          const x = 22 + 24 * i, u = (x - 5) / 250;
          return (
            <g key={i} transform={`translate(${x} ${9 + 106 * u * (1 - u)}) rotate(${20 - 4 * i})`}>
              <path d="M-9 0H9V11L0 15-9 11Z" fill={colores24[i % 6]} />
              <path fill="#fff2d2" d="M0 2l4 5-4 4-4-4Z" />
            </g>
          );
        })}
        <ellipse cx="130" cy="115" rx="68" ry="5" fill="var(--line24)" />
        <g transform="translate(130 84)">
          <path d="M-29 0H29L22 31H-22Z" fill="#bc512c" />
          <rect x="-34" y="-5" width="68" height="9" rx="3" fill="#df773a" />
          {[-20, -10, 0, 10, 20].map((x) => <path key={x} fill="#ffe7b4" d={`M${x} 11l4 6-4 6-4-6Z`} />)}
          <path d="M0-5V-32" stroke="#406442" strokeWidth="4" />
          <path d="M0-9Q-24-6-29-28Q-7-28 0-9M0-16Q29-12 31-33Q4-35 0-16" fill="#267962" />
          {planta === "flor" && (
            <g transform="translate(0 -32)">
              {Array.from({ length: 9 }, (_, i) => <ellipse key={i} cy="-10" rx="6" ry="9" transform={`rotate(${i * 40})`} fill="#b83949" />)}
              <circle r="8" fill="#f8c745" />
            </g>
          )}
        </g>
      </svg>
      <div role="status">
        <h2>{titulo}</h2>
      </div>
      {children}
      {acciones && <div className="acciones-vacio24">{acciones}</div>}
    </section>
  );
}

/** «Follow the run →»: the words of a card that is a link. */
export function Seguir24({ children }: { children: ReactNode }) {
  return <span className="seguir24">{children} <span aria-hidden="true">→</span></span>;
}

export const etiquetaFlor = { viva: () => t("Blooming flower"), marchita: () => t("Withered flower"), brote: () => t("A bud: not live yet") };
