import type { ReactNode } from "react";
import { NavLink, useLocation } from "react-router-dom";
import { session } from "../api";
import { t } from "../i18n";
import { iconos } from "./Arte";
import { ErrorBox } from "../components/ui";
import { SeccionesApps } from "./Marco";
import { Pueblo, type Motivo } from "./Pueblo";
import "../components/metricas.css";
import "./numeros.css";
import "./metricas24.css";

/** The colors of the bars and the flags, the same on Números, Uso and Señales de vida. */
export const colores24 = ["#ba3451", "#118073", "#315fa3", "#b4611c", "#834e91", "#47753b"];

/** A string of paper flags, one for each thing the page counts, up to 18. */
export function Flags({ count }: { count: number }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 330 54">
      <path d="M3 5Q165 51 327 5" stroke="currentColor" opacity=".56" strokeWidth="1.3" fill="none" />
      {Array.from({ length: count }, (_, i) => {
        const u = (i + 0.5) / 18;
        return (
          <g
            key={i}
            transform={`translate(${3 + 324 * u} ${5 + 92 * u * (1 - u)}) rotate(${(Math.atan((92 - 184 * u) / 324) * 180) / Math.PI})`}
          >
            <g className="flag" style={{ animationDelay: `-${i * 0.43}s` }}>
              <path fill={colores24[i % 6]} d="M-8 0H8V16Q6 21 4 18Q0 24-4 18Q-6 21-8 16Z" />
              <path
                fill="#fff1ce"
                d={
                  "M-6 2h2v2h-2zM4 2h2v2H4zM-6 14h2v2h-2zM4 14h2v2H4z" +
                  [
                    "M0 3L2 7 6 9 2 11 0 15-2 11-6 9-2 7Z",
                    "M0 4Q6 4 3 8Q9 10 3 12Q1 18 0 13Q-4 17-3 12Q-9 10-3 8Q-5 3 0 4Z",
                    "M0 3L5 9 0 15-5 9Z M0 6L-2 9 0 12 2 9Z",
                  ][i % 3]
                }
                fillRule="evenodd"
              />
            </g>
          </g>
        );
      })}
    </svg>
  );
}

/** Números, Uso and Señales de vida, for the operators, under the town. */
function SubMetricas() {
  const path = useLocation().pathname;
  if (!session.operator || !["/numeros", "/uso", "/senales"].includes(path)) return null;
  return (
    <nav className="sub24" aria-label={t("Metrics")}>
      <NavLink to="/numeros">
        {iconos.activity}
        {t("Numbers")}
      </NavLink>
      <NavLink to="/uso">
        {iconos.users}
        {t("Usage")}
      </NavLink>
      <NavLink to="/senales">
        {iconos.network}
        {t("Señales de vida")}
      </NavLink>
    </nav>
  );
}

/**
 * The top of a page of Apps in Cotija v24: where the person is, the page's name and what it is for, the town whose
 * motif tells the page's own story (see Motivo; `flags` is how many), the Apps sections and, on a metrics page and for
 * the operators, the three metrics pages.
 */
export function Encabezado24({
  icon,
  trail,
  title,
  flags,
  motivo,
  children,
}: {
  icon: ReactNode;
  trail: ReactNode;
  title: string;
  flags: number;
  motivo?: Motivo;
  children: ReactNode;
}) {
  return (
    <>
      <div className="hero24">
        <div className="rastro24">
          {icon}
          {trail}
        </div>
        <h1>{title}</h1>
        {children}
        <Pueblo flags={flags} motivo={motivo} />
      </div>
      <SeccionesApps />
      <SubMetricas />
    </>
  );
}

/** Keep the period and the way to retry together when the chart is unavailable. */
export function PeriodError({ error, reload, children }: { error: unknown; reload: () => void; children?: ReactNode }) {
  return (
    <section className="panel24 period-error24">
      <div>
        <strong role="alert">{t("Could not load this period. Try again or choose another one.")}</strong>
        <details>
          <summary>{t("Technical details")}</summary>
          <ErrorBox error={error} />
        </details>
      </div>
      {children}
      <button className="btn primary n24-retry" onClick={reload}>{t("Try again")}</button>
    </section>
  );
}
