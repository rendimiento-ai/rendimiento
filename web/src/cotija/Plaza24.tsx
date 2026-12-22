// La Plaza in Cotija v24: the frame its pages share (Problems, Security, To merge, the Bitácora, the Mercado, the mail and the
// technical log), each with its own drawing over the town.
import type { ReactNode } from "react";
import { session } from "../api";
import { t } from "../i18n";
import type { Seccion } from "./Marco";
import { Cabeza24, G24, type Glifo24 } from "./Piezas24";
import type { Motivo } from "./Pueblo";
import "./plaza24.css";

export type Lugar = "problemas" | "seguridad" | "integrar" | "bitacora" | "mercado" | "correo" | "registro";

const lugares: Record<Lugar, { a: string; titulo: string; linea: string; icono: Glifo24; motivo: Motivo; marca: string }> = {
  problemas: { a: "/problems", titulo: "Problems", linea: "What failed and whom it affects", icono: "campana", motivo: "lamparas", marca: "maiz-pz24" },
  seguridad: { a: "/seguridad", titulo: "Security", linea: "Vulnerabilities, and who fixes them", icono: "escudo", motivo: "escudos", marca: "nopal-pz24" },
  integrar: { a: "/integrar", titulo: "To merge", linea: "What changes you can approve", icono: "mezcla", motivo: "cartas", marca: "nopal-pz24" },
  bitacora: { a: "/bitacora", titulo: "Bitácora", linea: "Who did what, and how it ended", icono: "rollo", motivo: "rollos", marca: "orbit" },
  mercado: { a: "/mercado", titulo: "Market", linea: "Open and visit stalls", icono: "home", motivo: "puestos", marca: "nopal-pz24" },
  correo: { a: "/escribir", titulo: "Mail", linea: "Write, and read the answers", icono: "mail", motivo: "correo", marca: "orbit" },
  registro: { a: "/registro", titulo: "Technical log", linea: "Processes and errors", icono: "rollo", motivo: "rollos", marca: "maiz-pz24" },
};

/** The sections of La Plaza this person can open. */
function secciones(): Seccion[] {
  const abre: Record<Lugar, boolean> = {
    problemas: session.operator, seguridad: true, integrar: true, bitacora: session.role !== "guest", mercado: session.mercado, correo: true, registro: session.operator,
  };
  return (Object.keys(lugares) as Lugar[]).filter((id) => abre[id]).map((id) => {
    const l = lugares[id];
    return { to: l.a, title: t(l.titulo), caption: t(l.linea), icon: <G24 de={l.icono} />, mark: l.marca };
  });
}

/** A page of La Plaza: its top, with what it says of how things go, and what it holds. */
export function Plaza24({ lugar, titulo, motivo, flags, linea, children }: { lugar: Lugar; titulo?: string; motivo?: Motivo; flags?: number; linea: ReactNode; children: ReactNode }) {
  const l = lugares[lugar];
  return (
    <div className={`ropa-pz24 ropa-plaza24 ${lugar}-plaza24`}>
      <Cabeza24 icono={l.icono} rastro={t("The plaza")} titulo={titulo ?? t(l.titulo)} motivo={motivo ?? l.motivo} flags={flags} nombre={t("The plaza")} secciones={secciones()} actual={l.a}>
        <p>{linea}</p>
      </Cabeza24>
      {children}
    </div>
  );
}

/** A sheet of La Plaza: a small line over its title, and what it says. */
export function Hoja24({ sobre, titulo, id, lado, children, clase = "" }: { sobre?: ReactNode; titulo: ReactNode; id?: string; lado?: ReactNode; children?: ReactNode; clase?: string }) {
  return (
    <section className={`hoja-plaza24 ${clase}`} aria-labelledby={id}>
      <div className="alto-plaza24"><div>{sobre && <small>{sobre}</small>}<h2 id={id}>{titulo}</h2></div>{lado}</div>
      {children}
    </section>
  );
}

/** A figure with its name over it and a line under it. */
export function Dato24({ nombre, valor, pie, tono }: { nombre: string; valor: ReactNode; pie?: ReactNode; tono?: "bad" | "warn" | "ok" }) {
  return <div className={`dato-plaza24 ${tono ?? ""}`}><small>{nombre}</small><strong>{valor}</strong>{pie && <small>{pie}</small>}</div>;
}
