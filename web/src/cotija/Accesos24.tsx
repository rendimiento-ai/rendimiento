// Accesos in Cotija v24: the frame its pages share (members, the agents' permissions, the platform's keys and the
// person's own accounts), each with its own drawing over the town. Its sheets and fields are La Plaza's (Plaza24).
import { useRef, type ReactNode } from "react";
import { session } from "../api";
import { t } from "../i18n";
import type { Seccion } from "./Marco";
import { Cabeza24, G24, type Glifo24 } from "./Piezas24";
import type { Motivo } from "./Pueblo";
import "./plaza24.css";
import "./accesos24.css";

export type Acceso = "miembros" | "permisos" | "llaves" | "cuentas";

const partes: Record<Acceso, { a: string; titulo: string; linea: string; icono: Glifo24; motivo: Motivo; marca: string }> = {
  miembros: { a: "/members", titulo: "Members", linea: "The team's people and roles", icono: "gente", motivo: "gente", marca: "nopal-pz24" },
  permisos: { a: "/accesos/permisos", titulo: "Permissions", linea: "What each agent may do", icono: "shield", motivo: "escudos", marca: "maiz-pz24" },
  llaves: { a: "/environment/llaves", titulo: "Keys", linea: "Connections with providers", icono: "llave", motivo: "llaves", marca: "orbit" },
  cuentas: { a: "/cuentas", titulo: "Your accounts", linea: "Signing in, and its protection", icono: "escudo", motivo: "candados", marca: "bot" },
};

function secciones(): Seccion[] {
  return (Object.keys(partes) as Acceso[]).filter((id) => (id === "llaves" ? session.operator && session.cluster : id !== "cuentas" || !session.demo)).map((id) => {
    const p = partes[id];
    return { to: p.a, title: t(p.titulo), caption: t(p.linea), icon: <G24 de={p.icono} />, mark: p.marca };
  });
}

/** A page of Accesos: its top, with what it is for, and what it holds. */
export function Accesos24({ parte, titulo, linea, children }: { parte: Acceso; titulo?: string; linea: ReactNode; children?: ReactNode }) {
  const p = partes[parte];
  return (
    <div className="ropa-pz24 ropa-plaza24 accesos24">
      <Cabeza24 icono={p.icono} rastro={t("Access and accounts")} titulo={titulo ?? t(p.titulo)} motivo={p.motivo} nombre={t("Access and accounts")} secciones={secciones()} actual={p.a}>
        {linea}
      </Cabeza24>
      {children}
    </div>
  );
}

/** On a phone what one chooses in a list opens under it: the ref goes on what opens, and the function brings it into view. */
export function useTraer() {
  const ref = useRef<HTMLDivElement>(null);
  const traer = () => requestAnimationFrame(() => { if (ref.current && ref.current.getBoundingClientRect().top > innerHeight * 0.7) ref.current.scrollIntoView(); });
  return [ref, traer] as const;
}
