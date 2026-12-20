// A stall of the Mercado, drawn for Cotija v24: its awning in the color of its kind, who tends it and what it sells.
import type { ReactNode } from "react";
import type { TipoPagina } from "../api";
import { flor } from "./Arte";

const colores: Record<TipoPagina, { toldo: string; cielo: string }> = {
  negocio: { toldo: "#9b1f38", cielo: "#ffe9c2" },
  portafolio: { toldo: "#1f4f9f", cielo: "#d9ebf2" },
  evento: { toldo: "#156a52", cielo: "#f7dfda" },
  personal: { toldo: "#c2256b", cielo: "#fde6d2" },
};

/** The color of a kind of page, for its name beside the drawing. */
export const colorDeTipo = (tipo: TipoPagina) => (colores[tipo] ?? colores.negocio).toldo;

const pan = (x: number) => (
  <g key={x} transform={`translate(${x} 116) rotate(-8)`}>
    <ellipse rx="15" ry="8" fill="#e0953f" /><path d="M-8-5q3 5 0 10M0-7q3 7 0 14M8-5q3 5 0 10" fill="none" stroke="#fff0cf" strokeWidth="2.4" strokeLinecap="round" />
  </g>
);
const jarron = (x: number) => (
  <g key={x} transform={`translate(${x} 112)`}>
    <path d="M-5-14H5L4-9Q13-3 8 8 5 12 0 12t-8-4Q-13-3-4-9Z" fill="#f6f2e6" stroke="#1f4f9f" strokeWidth="1.6" /><path d="M-10-1H10M-9 4H9" stroke="#1f4f9f" strokeWidth="2" /><circle cy="-5" r="1.6" fill="#1f4f9f" />
  </g>
);
const maceta = (x: number) => (
  <g key={x}>
    <path d={`M${x - 8} 112h16l-3 13h-10z`} fill="#c4632f" /><path d={`M${x} 112v-10`} stroke="#3c7a46" strokeWidth="3" />
    <svg x={x - 11} y="85" width="22" height="22" viewBox="-18 -18 36 36">{flor.props.children}</svg>
  </g>
);
const libro = (x: number, i: number) => (
  <g key={x} transform={`translate(${x} 113)`}>
    <rect x="-11" y="-12" width="22" height="24" rx="2" fill={["#e9a23b", "#157a6d", "#23408e", "#c2256b"][i % 4]} /><path d="M-7-12v24" stroke="#fff3d6" strokeWidth="1.6" /><path d="M0-4h7M0 1h7" stroke="#fff3d6" strokeWidth="1.6" strokeLinecap="round" />
  </g>
);
const generos: Record<TipoPagina, (x: number, i: number) => ReactNode> = { negocio: pan, portafolio: jarron, evento: maceta, personal: libro };

/** The stall: hills, the awning, the person who tends it and its goods. */
export function Puesto24({ tipo }: { tipo: TipoPagina }) {
  const { toldo, cielo } = colores[tipo] ?? colores.negocio;
  const genero = generos[tipo] ?? pan;
  return (
    <svg className="puesto-plaza24" viewBox="0 0 320 162" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <path d="M0 0h320v162H0z" fill={cielo} /><circle cx="262" cy="40" r="22" fill="#ffc94f" />
      <path d="M0 92q60-42 118-14t98-12 104 22v74H0z" fill="#8fb18a" /><path d="M0 112q80-26 160-6t160-8v64H0z" fill="#5e8f70" /><path d="M0 138h320v24H0z" fill="#efc28c" />
      <path d="M29 138v-30M291 138v-28" stroke="#7a4a30" strokeWidth="4" /><ellipse cx="29" cy="92" rx="13" ry="28" fill="#2f6f56" /><circle cx="292" cy="98" r="20" fill="#7fab4e" />
      <path d="M62 40h196v98H62z" fill="#54291f" /><path d="M62 40h8v98h-8zM250 40h8v98h-8z" fill="#8a4a2e" />
      <g>
        <path d="M134 124q2-26 26-26t26 26z" fill="#fff3d9" /><path d="M152 99h16l-8 14z" fill={toldo} />
        <circle cx="160" cy="84" r="15" fill="#b8693f" /><path d="M144 84q-1-19 16-19t16 19q-5-11-16-11t-16 11Z" fill="#33201c" />
        <path d="M154 86v1M166 86v1" stroke="#33201c" strokeWidth="2.6" strokeLinecap="round" /><path d="M155 91q5 4 10 0" fill="none" stroke="#7c2f2a" strokeWidth="1.8" strokeLinecap="round" />
        <svg x="168" y="62" width="15" height="15" viewBox="-18 -18 36 36">{flor.props.children}</svg>
      </g>
      {[88, 118, 202, 232].map(genero)}
      <path d="M56 125h208v8H56z" fill="#a5613a" /><path d="M62 133h196v20H62z" fill={toldo} />
      {Array.from({ length: 12 }, (_, i) => <path key={i} d={`M${70 + i * 16} 143l5-6 5 6-5 6z`} fill={i % 2 ? "#ffc24d" : "#fff3d9"} />)}
      {Array.from({ length: 10 }, (_, i) => (
        <path key={i} d={`M${68 + i * 18.4} 14h18.4L${50 + (i + 1) * 22} 48a11 11 0 0 1-22 0z`} fill={i % 2 ? "#fff3d9" : toldo} />
      ))}
      <path d="M66 11h188v5H66z" fill="#8a4a2e" />
      {[[22, 148], [40, 152], [280, 150], [300, 147]].map(([x, y]) => <svg key={x} x={x - 8} y={y - 8} width="16" height="16" viewBox="-18 -18 36 36">{flor.props.children}</svg>)}
    </svg>
  );
}
