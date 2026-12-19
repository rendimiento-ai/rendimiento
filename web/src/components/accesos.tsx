import { CabeceraCotija } from "./cotija";
import type { ReactNode } from "react";
import "./accesos.css";

type Lugar = "members" | "accounts" | "admins";

function Escena({ lugar }: { lugar: Lugar }) {
  if (lugar === "members") return <g className="acceso-mosaico">
    {["var(--anil)", "var(--grana)", "var(--nopal)"].map((color, i) => (
      <g key={color} transform={`translate(${135 + 24 * i} ${i === 1 ? 37 : 48})`}>
        <rect width="22" height="22" rx="3" stroke="#fff1d2" strokeWidth="2" fill={color} />
        <path d="M11 2 14 8 20 11 14 14 11 20 8 14 2 11 8 8Z" fill="#fff1d2" />
        <circle cx="11" cy="11" r="3" fill="#e9a230" />
      </g>
    ))}
  </g>;
  if (lugar === "accounts") return <g fill="none" strokeWidth="6" transform="rotate(-30 170 55)">
    <rect x="139" y="44" width="37" height="22" rx="11" stroke="var(--anil)" />
    <rect className="acceso-liga" x="164" y="44" width="37" height="22" rx="11" stroke="var(--grana)" />
    <path d="M169 44h-10" stroke="var(--anil)" />
  </g>;
  return <g className="acceso-llave" fill="#ffca58" stroke="#673722" strokeWidth="2.5">
    <path d="M162 51h39v13h-7v-6h-7v6h-7v-6h-18a13 13 0 1 1 0-7Z" />
    <circle cx="149" cy="54" r="5" fill="#ffefce" />
  </g>;
}

export function CabeceraAcceso({ lugar, title, children }: { lugar: Lugar; title: string; children: ReactNode }) {
  return <CabeceraCotija title={title} scene={<Escena lugar={lugar} />}>{children}</CabeceraCotija>;
}
