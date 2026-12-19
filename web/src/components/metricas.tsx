import { Link } from "react-router-dom";
import { session } from "../api";
import { t } from "../i18n";
import "./metricas.css";

type Page = "numeros" | "uso" | "senales";

export function RutasMetricas({ page }: { page: Page }) {
  if (!session.operator) return null;
  const pages = [
    ["numeros", t("Numbers"), "M4 19V9h3v10zm7 0V4h3v15zm7 0v-7h3v7z"],
    ["uso", t("Use of the interface"), "M5 6h12a3 3 0 0 1 0 6H7a3 3 0 0 0 0 6h12m-4-4 4 4-4 4"],
    ["senales", t("Señales de vida"), "M2 13h5l3-9 4 16 3-7h5"],
  ];
  return <nav className="metricas-nav" aria-label={t("Metrics")}>
    {pages.map(([key, label, path]) => (
      <Link key={key} to={"/" + key} aria-current={page === key ? "page" : undefined}>
        <svg aria-hidden="true" viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2"><path d={path} /></svg>
        {label}
      </Link>
    ))}
  </nav>;
}

// The illustration never replaces the numbers, the status or a control.
export function EscenaMetricas({ page, active }: { page: Page; active: boolean }) {
  if (page === "numeros") return <g className={active ? "met-papel" : undefined}>
    {[22, 33, 45].map((h, i) => <g key={h} transform={`translate(${140 + i * 22} ${79 - h})`}>
      <path d={`M0 0h18v${h}l-9-6-9 6Z`} fill={["var(--anil)", "var(--grana)", "var(--nopal)"][i]} />
      <path d="m9 3 5 6-5 6-5-6Z" fill="#fff4de" />
    </g>)}
  </g>;
  if (page === "uso") return <g stroke="var(--grana)" strokeWidth="3" fill="#ffda86">
    <path className={active ? "met-camino" : undefined} d="M74 71Q110 34 156 47T237 63" fill="none" strokeDasharray="5 4" />
    <circle cx="74" cy="71" r="5" /><circle cx="156" cy="47" r="5" /><circle cx="237" cy="63" r="5" />
  </g>;
  return <g stroke="#563321" strokeWidth="2.5">
    <path d="M170 5v24m-14 5h28l-5-6h-18Z" fill="#62372d" />
    <path d="M156 34h28l-4 27h-20Z" fill={active ? "#ffd268" : "#b7b5a6"} />
    <path d="M157 62h26m-13 0v6" />
    {active && <circle className="met-luz" cx="170" cy="47" r="8" stroke="none" fill="#fffbe2" />}
  </g>;
}
