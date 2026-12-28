// The drawings of a copy's exploration (Ruta 400): the hummingbird with its lens, the cempasúchil that open with the
// minutes, the papel picado and the lotería cards of what it found. All of them are decoration: what they say is written.
import type { ReactNode } from "react";
import type { ExploraClase } from "../api";
import { t } from "../i18n";

const TINTA = "#2B1B12";

/** A line of papel picado, as wide as its place. */
export function PapelExplora() {
  const colores = ["#D6246E", "#23408E", "#3E7B3A", "#E8890C", "#8E1B2C", "#6B1E4A"];
  return (
    <div className="papel-xp24" aria-hidden="true">
      <svg width={1920} height={66} viewBox="0 0 1920 66">
        <path d="M0 5H1920" stroke="var(--muted)" strokeWidth="2" />
        {Array.from({ length: 24 }, (_, i) => (
          <g key={i} transform={`translate(${i * 80 + 6} ${i % 2 ? 4 : 7})`}>
            <path d="M0 0H68V46L59.5 54 51 46 42.5 54 34 46 25.5 54 17 46 8.5 54 0 46Z" fill={colores[i % 6]} />
            <path d="M34 9l5 9 9 5-9 5-5 9-5-9-9-5 9-5Z M9 9l4 5-4 5-4-5Z M59 9l4 5-4 5-4-5Z M9 29l4 5-4 5-4-5Z M59 29l4 5-4 5-4-5Z" fill="var(--bg)" />
          </g>
        ))}
      </svg>
    </div>
  );
}

/** The hummingbird that explores. */
export function ColibriExplora() {
  return (
    <svg className="colibri-xp24" aria-hidden="true" width="150" height="120" viewBox="0 0 150 120">
      <path d="M44 78 L12 106 L30 102 L26 116 L54 90 Z" fill="#23408E" />
      <path d="M40 82 Q48 48 84 42 Q98 40 100 52 Q98 76 72 88 Q54 95 40 82 Z" fill="#3E7B3A" />
      <path d="M62 88 Q86 80 97 58 Q90 86 66 91 Z" fill="#E9B824" />
      <path d="M84 43 Q92 28 106 33 Q117 38 112 50 Q105 62 92 58 Q82 54 84 43 Z" fill="#2C5F29" />
      <path d="M93 58 Q106 60 112 50 Q111 66 97 68 Z" fill="#D6246E" />
      <path d="M112 42 L143 36 L113 47 Z" fill="var(--text)" />
      <circle cx="103" cy="42" r="4.2" fill="#fff" /><circle cx="104" cy="42" r="2.3" fill={TINTA} />
      <g className="ala"><path d="M62 62 Q30 44 34 6 Q58 14 78 54 Z" fill="#E8890C" /><path d="M66 58 Q46 40 44 18 Q62 26 78 54 Z" fill="#F2A93B" /></g>
      <g transform="translate(84 84)"><path d="M0 0 L-3 -8" stroke="var(--text)" strokeWidth="3" /><circle cx="14" cy="8" r="12" fill="#E3E9F8" stroke="#8E1B2C" strokeWidth="4" />
        <path d="M8 5 Q11 0 17 1" fill="none" stroke="#fff" strokeWidth="3" strokeLinecap="round" /><path d="M23 17 L34 28" stroke="#8E1B2C" strokeWidth="6" strokeLinecap="round" /></g>
    </svg>
  );
}

/** A cempasúchil, open or not yet. */
export function FlorExplora({ abierta = true, lado = 36 }: { abierta?: boolean; lado?: number }) {
  const [a, b, c] = abierta ? ["#E8890C", "#F2A93B", "#7A3E0B"] : ["var(--border)", "var(--surface-2)", "var(--muted)"];
  return (
    <svg className="flor-xp24" aria-hidden="true" width={lado} height={lado} viewBox="0 0 48 48">
      {Array.from({ length: 10 }, (_, i) => <ellipse key={i} cx="24" cy="10" rx="6.5" ry="9" fill={a} transform={`rotate(${i * 36} 24 24)`} />)}
      {Array.from({ length: 8 }, (_, i) => <ellipse key={i} cx="24" cy="15.5" rx="4.5" ry="6.5" fill={b} transform={`rotate(${18 + i * 45} 24 24)`} />)}
      <circle cx="24" cy="24" r="5" fill={c} />
    </svg>
  );
}

const trazos = {
  meta: <><circle cx="12" cy="12" r="9" /><circle cx="12" cy="12" r="5" /><circle cx="12" cy="12" r="1" /></>,
  reloj: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3.5 2" /></>,
  moneda: <><circle cx="12" cy="12" r="9" /><path d="M15 8.5c-1-1.3-5.5-1.5-5.5 1s5.5 1.5 5.5 4-4.5 2.3-6 .8M12 5.500v13" /></>,
  carrito: <><circle cx="9" cy="20" r="1.5" /><circle cx="18" cy="20" r="1.5" /><path d="M2 3h3l3 12h11l2-8H6" /></>,
  persona: <><circle cx="12" cy="8" r="4" /><path d="M4 21c1-5 4-7 8-7s7 2 8 7" /></>,
  nube: <><path d="M7 18h10a4 4 0 0 0 1-7.900A6 6 0 0 0 6.5 9 4.5 4.5 0 0 0 7 18Z" /><path d="M3 3l18 18" /></>,
  si: <path d="M4 12.500l5 5L20 6.5" />,
  no: <path d="M5 5l14 14M19 5L5 19" />,
  lupa: <><circle cx="10" cy="10" r="6" /><path d="M15 15l6 6" /></>,
  puerta: <path d="M6 21V4h12v17M3 21h18M14.5 12.500v.1" />,
  lapiz: <path d="M4 20l1-4L16 5l3 3L8 19Z" />,
  volver: <path d="M9 3L4 8l5 5M4 8h10a6 6 0 0 1 0 12h-3" />,
  dedo: <path d="M9 21c-3-3-5-6-4-7s3 1 4 2V5a1.8 1.8 0 0 1 3.6 0v6l5 1.500c2 .6 2 2 1.7 4L18 21" />,
  otra: <path d="M20 5v5h-5M4 19v-5h5M5.5 9.500A7 7 0 0 1 19 9M18.5 14.500A7 7 0 0 1 5 15" />,
  telefono: <><rect x="7" y="2.5" width="10" height="19" rx="2" /><path d="M11 18.500h2" /></>,
  campana: <path d="M6 17V11a6 6 0 0 1 12 0v6l2 2H4ZM10 21h4" />,
  aviso: <path d="M12 4L2.5 20h19ZM12 10v4M12 17v.1" />,
};
export type TrazoExplora = keyof typeof trazos;

/** A round icon of a color. */
export function BolaExplora({ de, color, lado = 36 }: { de: TrazoExplora; color: string; lado?: number }) {
  return <span className="bola-xp24" aria-hidden="true" style={{ width: lado, height: lado, background: color }}><IconoExplora de={de} lado={Math.round(lado * .56)} /></span>;
}

export function IconoExplora({ de, lado = 18 }: { de: TrazoExplora; lado?: number }) {
  return <svg aria-hidden="true" width={lado} height={lado} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">{trazos[de]}</svg>;
}

const linea = { stroke: TINTA, strokeWidth: 4, strokeLinejoin: "round", strokeLinecap: "round" } as const;
const cartas: Record<ExploraClase, { nombre: string; fondo: string; dibujo: ReactNode }> = {
  cuentas: { nombre: "The upside-down total", fondo: "#F9C6D9", dibujo: <><path d="M10 26h12l12 40h38l10-28H28" fill="#F2A93B" {...linea} /><circle cx="40" cy="80" r="7" fill="#23408E" stroke={TINTA} strokeWidth="3" /><circle cx="66" cy="80" r="7" fill="#23408E" stroke={TINTA} strokeWidth="3" /><circle cx="56" cy="20" r="15" fill="#8E1B2C" stroke={TINTA} strokeWidth="3" /><path d="M48 20h16" stroke="#fff" strokeWidth="5" strokeLinecap="round" /></> },
  olvido: { nombre: "The forgetful one", fondo: "#FBE08A", dibujo: <><rect x="16" y="22" width="56" height="66" rx="4" fill="#fff" {...linea} /><path d="M26 40h20M26 54h12" stroke="#A98F6C" strokeWidth="4" strokeLinecap="round" strokeDasharray="3 8" /><g transform="rotate(35 62 58)"><rect x="48" y="44" width="32" height="20" rx="4" fill="#D6246E" stroke={TINTA} strokeWidth="3" /><rect x="48" y="44" width="12" height="20" rx="3" fill="#23408E" stroke={TINTA} strokeWidth="3" /></g></> },
  lento: { nombre: "The slow one", fondo: "#BFE0C0", dibujo: <><path d="M8 78q28 8 70 0q4-20-8-22l-4-14M70 56q-10 18-48 18" fill="#F2A93B" {...linea} /><circle cx="40" cy="50" r="23" fill="#B5532A" {...linea} /><path d="M27 50a13 13 0 1 1 13 13a8 8 0 1 1 0-16" fill="none" stroke="#FFF4DE" strokeWidth="4" strokeLinecap="round" /><circle cx="67" cy="40" r="4" fill={TINTA} /><circle cx="79" cy="48" r="4" fill={TINTA} /><path d="M76 58L79 50" stroke={TINTA} strokeWidth="3" /></> },
  roto: { nombre: "The broken jug", fondo: "#BFD3F2", dibujo: <><path d="M30 20h32l-4 14q20 10 18 30q-4 24-30 24t-30-24q-2-20 18-30Z" fill="#B5532A" {...linea} /><path d="M20 58q26 10 52 0" fill="none" stroke="#FBE08A" strokeWidth="5" /><path d="M48 34l-7 13 11 9-8 14 6 17" fill="none" {...linea} /></> },
  confuso: { nombre: "The lost one", fondo: "#FBD3A8", dibujo: <><path d="M46 14v76" {...linea} strokeWidth="7" /><path d="M20 20h44l12 10-12 10H20Z" fill="#3E7B3A" {...linea} /><path d="M72 48H28L16 58l12 10h44Z" fill="#D6246E" {...linea} /><path d="M41 26q1-4 6-4t5 5q-1 3-5 4M47 35v.1" stroke="#fff" strokeWidth="3.5" fill="none" strokeLinecap="round" /></> },
  colado: { nombre: "The gate-crasher", fondo: "#D9C6EC", dibujo: <><path d="M14 90V16h46v74" fill="#6B1E4A" {...linea} /><path d="M60 16l18 10v72L60 90Z" fill="#B5532A" {...linea} /><path d="M24 90q-2-26 8-34l-2-14 9 7h8l9-7-2 14q8 8 6 34Z" fill="#F2A93B" {...linea} /><circle cx="37" cy="59" r="3" fill={TINTA} /><circle cx="49" cy="59" r="3" fill={TINTA} /><path d="M41 67h4" {...linea} strokeWidth="3" /></> },
};

/** The lotería card of a finding. */
export function CartaExplora({ clase, numero }: { clase: ExploraClase; numero: number }) {
  const c = cartas[clase] ?? cartas.roto;
  return (
    <div className="carta-xp24" aria-hidden="true">
      <div style={{ background: c.fondo }}><b>{numero}</b><svg viewBox="0 0 92 100">{c.dibujo}</svg></div>
      <span>{t(c.nombre)}</span>
    </div>
  );
}
