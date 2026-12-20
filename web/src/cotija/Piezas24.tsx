// The pieces the pages of la Ruta, La Plaza and Accesos share in Cotija v24: the top of a page with its town and its
// sections, the rows that lead somewhere, the timeline and a few glyphs. The panels, folds and chips are the
// Environment's (Entorno24). Lucide glyphs, ISC, see /lucide-LICENSE.txt.
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { Dibujo24, type Dib, type Tono } from "./Entorno24";
import { Secciones24, type Seccion } from "./Marco";
import { Pueblo, type Motivo } from "./Pueblo";
import "./piezas24.css";

const trazos = {
  charola: <><path d="M22 12h-6l-2 3h-4l-2-3H2" /><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z" /></>,
  libreta: <><path d="M2 6h4M2 10h4M2 14h4M2 18h4" /><rect width="16" height="20" x="4" y="2" rx="2" /><path d="M16 2v20" /></>,
  foco: <path d="M15 14c.2-1 .7-1.7 1.5-2.5 1-.9 1.5-2.2 1.5-3.5A6 6 0 0 0 6 8c0 1 .2 2.2 1.5 3.5.7.7 1.3 1.5 1.5 2.5M9 18h6M10 22h4" />,
  corazon: <path d="M2 9.5a5.5 5.5 0 0 1 9.591-3.676.56.56 0 0 0 .818 0A5.49 5.49 0 0 1 22 9.5c0 2.29-1.5 4-3 5.5l-5.492 5.313a2 2 0 0 1-3 .019L5 15c-1.5-1.5-3-3.2-3-5.5" />,
  llave: <><path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z" /><circle cx="16.5" cy="7.5" r=".5" fill="currentColor" /></>,
  mezcla: <><circle cx="18" cy="18" r="3" /><circle cx="6" cy="6" r="3" /><path d="M6 21V9a9 9 0 0 0 9 9" /></>,
  rollo: <><path d="M15 12h-5M15 8h-5M19 17V5a2 2 0 0 0-2-2H4" /><path d="M8 21h12a2 2 0 0 0 2-2v-1a1 1 0 0 0-1-1H11a1 1 0 0 0-1 1v1a2 2 0 1 1-4 0V5a2 2 0 1 0-4 0v2a1 1 0 0 0 1 1h3" /></>,
  escudo: <path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" />,
  libro: <><path d="M12 7v14" /><path d="M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z" /></>,
  tablero: <><rect width="18" height="18" x="3" y="3" rx="2" /><path d="M9 3v18M15 3v18" /></>,
  lista: <path d="M3 5h.01M3 12h.01M3 19h.01M8 5h13M8 12h13M8 19h13" />,
  entra: <path d="m9 18 6-6-6-6" />,
  baja: <path d="m6 9 6 6 6-6" />,
  vuelve: <path d="m12 19-7-7 7-7M19 12H5" />,
  ojo: <><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" /><circle cx="12" cy="12" r="3" /></>,
  lapiz: <><path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z" /><path d="m15 5 4 4" /></>,
  bajar: <path d="M12 15V3M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5" />,
  corre: <path d="M21 12a9 9 0 1 1-6.219-8.56" />,
  gente: <><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M16 3.128a4 4 0 0 1 0 7.744M22 21v-2a4 4 0 0 0-3-3.87" /><circle cx="9" cy="7" r="4" /></>,
  campana: <><path d="M10.268 21a2 2 0 0 0 3.464 0M22 8c0-2.3-.8-4.3-2-6M4 2C2.8 3.7 2 5.7 2 8" /><path d="M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326" /></>,
} satisfies Record<string, ReactNode>;

export type Glifo24 = keyof typeof trazos | Dib;

/** A glyph, in the color of the text beside it. */
export function G24({ de }: { de: Glifo24 }) {
  if (!(de in trazos)) return <Dibujo24 de={de as Dib} />;
  return (
    <svg className="glifo24 glifo-pz24" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      {trazos[de as keyof typeof trazos]}
    </svg>
  );
}

/** The top of a page: where the person is, its name and how it goes, its town and, under it, the sections of its area. */
export function Cabeza24({ icono, rastro, titulo, motivo, flags = 3, nombre, secciones, actual, children }: {
  icono: Glifo24; rastro: ReactNode; titulo: string; motivo: Motivo; flags?: number; nombre: string; secciones: Seccion[]; actual: string; children?: ReactNode;
}) {
  return (
    <>
      <div className="hero24 cabeza-pz24">
        <div className="rastro24"><G24 de={icono} />{rastro}</div>
        <h1>{titulo}</h1>
        {children}
        <Pueblo motivo={motivo} flags={flags} />
      </div>
      <div className="secciones-pz24"><Secciones24 name={nombre} tabs={secciones} current={actual} /></div>
    </>
  );
}

/** A glyph on its colored square: the kind of a thing. */
export function Loza24({ de, color }: { de: Glifo24; color: "maiz" | "anil" | "nopal" | "rosa" | "arena" | "teja" }) {
  return <i className={`loza-pz24 ${color}`}><G24 de={de} /></i>;
}

/** A row that leads somewhere: its drawing, what it is, a line more, and its state. */
export function Renglon24({ a, de, icono, titulo, sub, lado }: { a: string; de?: Glifo24; icono?: ReactNode; titulo: ReactNode; sub?: ReactNode; lado?: ReactNode }) {
  const afuera = /^https?:/.test(a);
  const dentro = (
    <>
      {icono ?? (de && <G24 de={de} />)}
      <span className="texto-pz24"><strong>{titulo}</strong>{sub && <small>{sub}</small>}</span>
      {lado}
      <G24 de={afuera ? "external" : "entra"} />
    </>
  );
  return afuera
    ? <a className="renglon-pz24" href={a} target="_blank" rel="noreferrer">{dentro}</a>
    : <Link className="renglon-pz24" to={a}>{dentro}</Link>;
}

export interface Suceso24 { id: string | number; tono: Tono; de: Glifo24; titulo: ReactNode; texto?: ReactNode; cuando?: ReactNode }

/** What happened, one under the other, each with its glyph on the line. */
export function Cronica24({ sucesos, nombre }: { sucesos: Suceso24[]; nombre?: string }) {
  return (
    <ol className="cronica-pz24" aria-label={nombre}>
      {sucesos.map((s) => (
        <li key={s.id}>
          <i className={`punto-pz24 ${s.tono}`}><G24 de={s.de} /></i>
          <div><strong>{s.titulo}</strong>{s.texto && <div className="dicho-pz24">{s.texto}</div>}{s.cuando && <small>{s.cuando}</small>}</div>
        </li>
      ))}
    </ol>
  );
}

/** A figure of the strip: its drawing, its name and its number; with a place, it leads there. */
export interface Cifra24 { de: Glifo24; color: "maiz" | "anil" | "nopal" | "rosa" | "arena" | "teja"; nombre: string; n: ReactNode; a?: string }

export function Cifras24({ cifras, nombre }: { cifras: Cifra24[]; nombre: string }) {
  return (
    <nav className="cifras-pz24" aria-label={nombre}>
      {cifras.map((c) => {
        const dentro = <><Loza24 de={c.de} color={c.color} /><span><small>{c.nombre}</small><strong>{c.n}</strong></span></>;
        return c.a ? <Link key={c.nombre} to={c.a}>{dentro}</Link> : <div key={c.nombre}>{dentro}</div>;
      })}
    </nav>
  );
}

/** Two or three ways of looking at the same, one chosen. */
export function Segmentos24<T extends string>({ nombre, opciones, valor, poner }: { nombre: string; opciones: { id: T; texto: string; de?: Glifo24 }[]; valor: T; poner: (v: T) => void }) {
  return (
    <div className="segmentos-pz24" role="group" aria-label={nombre}>
      {opciones.map((o) => (
        <button key={o.id} type="button" aria-pressed={o.id === valor} onClick={() => poner(o.id)}>{o.de && <G24 de={o.de} />}{o.texto}</button>
      ))}
    </div>
  );
}

/** The way back to the list a page came from. */
export function Volver24({ a, children }: { a: string; children: ReactNode }) {
  return <Link className="volver-pz24" to={a}><G24 de="vuelve" />{children}</Link>;
}

/** A search box with its lens. */
export function Busca24({ valor, poner, pista, nombre }: { valor: string; poner: (v: string) => void; pista: string; nombre: string }) {
  return (
    <label className="busca-pz24"><G24 de="search" />
      <input type="search" value={valor} placeholder={pista} aria-label={nombre} onChange={(e) => poner(e.target.value)} />
    </label>
  );
}
