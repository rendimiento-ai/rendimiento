import { CabeceraCotija } from "./cotija";
import type { ReactNode } from "react";
import "./accesos.css";

function Escena() {
  return <g className="acceso-llave" fill="#ffca58" stroke="#673722" strokeWidth="2.5">
    <path d="M162 51h39v13h-7v-6h-7v6h-7v-6h-18a13 13 0 1 1 0-7Z" />
    <circle cx="149" cy="54" r="5" fill="#ffefce" />
  </g>;
}

export function CabeceraAcceso({ title, children }: { title: string; children: ReactNode }) {
  return <CabeceraCotija title={title} scene={<Escena />}>{children}</CabeceraCotija>;
}
