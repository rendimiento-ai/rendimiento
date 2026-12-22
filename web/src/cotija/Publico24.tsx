// The frame of what people see before they sign in: the bar with the page's own links, the town with its road, and a
// page that says what it is on one side and asks for something on the other.
import type { ReactNode } from "react";
import { Cielo, Guardapolvo, MovimientoSwitch, TemaSwitch } from "../components/ambiente";
import { LangSwitch } from "../components/marca";
import { t } from "../i18n";
import { flor } from "./Arte";
import { Guirnalda } from "./Marco";
import { Pueblo, type Motivo } from "./Pueblo";
import { G24 } from "./Piezas24";
import "./publico24.css";

/** `nav`: the page's links; `acciones`: its buttons, at the end of the bar. */
export function MarcoPublico({ nav, acciones, clase, children }: { nav?: ReactNode; acciones?: ReactNode; clase?: string; children: ReactNode }) {
  return (
    <div className="bienv publico24">
      <Cielo />
      <header className="topbar marco24">
        <Guirnalda />
        <div className="barra24">
          <a className="marca24" href="/">{flor}rendimiento</a>
          <nav className="topbar-secciones grupos24" aria-label={t("Sections")}>{nav}</nav>
          <div className="acciones24">
            <span className="ajustes-pu24"><TemaSwitch /><MovimientoSwitch /><LangSwitch /></span>
            {acciones}
          </div>
        </div>
      </header>
      <main className={`pagina24${clase ? ` ${clase}` : ""}`}>{children}</main>
      <Guardapolvo />
    </div>
  );
}

// The flowers of the meadow, on both sides of the road (x, y, size); the smallest are red.
const flores = [[8,21,.44],[26,52,.6],[44,27,.76],[62,58,.44],[80,33,.6],[98,64,.76],[116,39,.44],[134,70,.6],[152,45,.76],
  [394,76,.44],[412,51,.6],[430,26,.76],[448,57,.44],[466,32,.6],[484,63,.76],[502,38,.44],[520,69,.6],[538,44,.76]];

/** The town at the end of its road. */
export function Paseo24({ motivo, flags = 3 }: { motivo: Motivo; flags?: number }) {
  return (
    <div className="paseo-pu24" aria-hidden="true">
      <Pueblo motivo={motivo} flags={flags} />
      <svg className="prado-pu24" viewBox="0 0 560 80">
        <path fill="#91ac6c" d="M0 0H560V80H0Z" /><path fill="#bfd08c" d="M0 6Q120 40 260 9T560 9V80H0Z" />
        <path fill="#efbd79" d="M262 0Q338 15 266 27T160 80H372Q244 54 321 36T298 0Z" />
        <path fill="none" stroke="#ffe3a9" strokeWidth="3" strokeDasharray="9 6" d="M280 1Q351 15 284 30T243 80" />
        {flores.map(([x, y, s]) => (
          <g key={x} transform={`translate(${x} ${y}) scale(${s})`}>
            <path d="M0 15V-4M0 10L-10 0M0 6L11-2" stroke="#396940" strokeWidth="4" />
            {[0, 45, 90, 135, 180, 225, 270, 315].map((a) => <ellipse key={a} transform={`rotate(${a})`} cy="-7" rx="5" ry="6" fill={s < .5 ? "#d34934" : "#ffb119"} />)}
            <circle r="6" fill="#ad5021" />
          </g>
        ))}
      </svg>
    </div>
  );
}

/** What the page is, with its town, and beside it the panel where the person acts. */
export function Entrada24({ volver, titulo, texto, motivo, flags, extra, children }: {
  volver?: boolean; titulo: string; texto: ReactNode; motivo: Motivo; flags?: number; extra?: ReactNode; children: ReactNode;
}) {
  return (
    <div className="entrada-pu24">
      <section aria-labelledby="titulo">
        {volver && <a className="volver-pu24" href="/"><G24 de="vuelve" />{t("Home")}</a>}
        <h1 id="titulo">{titulo}</h1>
        <p className="lema-pu24">{texto}</p>
        {extra}
        <Paseo24 motivo={motivo} flags={flags} />
      </section>
      <div className="panel-pu24">{children}</div>
    </div>
  );
}
