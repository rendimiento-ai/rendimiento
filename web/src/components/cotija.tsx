import type { ReactNode } from "react";
import "./cotija.css";

/** A page title and its purpose, with a decorative town and a page-specific scene. */
export function CabeceraCotija({ title, children, scene }: { title: string; children: ReactNode; scene: ReactNode }) {
  return (
    <div className="cotija-head">
      <div><h1>{title}</h1>{children}</div>
      <svg viewBox="0 0 340 116" aria-hidden="true" className="cotija-town">
        <circle cx="256" cy="54" r="30" fill="var(--cempasuchil-2)" />
        <path d="M0 104Q65 17 145 73T290 61Q312 50 340 73V116H0Z" fill="var(--nopal)" opacity=".45" />
        <path d="M0 114Q132 53 199 87T340 77V116H0Z" fill="var(--nopal)" opacity=".78" />
        <path d="M6 6Q86 56 166 5M174 5Q254 56 334 6" fill="none" stroke="var(--muted)" />
        {Array.from({ length: 16 }, (_, i) => {
          const u = (i % 8 + .5) / 8;
          return <g key={i} transform={`translate(${6 + 160 * u + (i >= 8 ? 168 : 0)} ${5 + 101 * u * (1 - u)}) rotate(${32 - 64 * u})`}>
            <path fill={["var(--grana)", "var(--anil)", "var(--nopal)", "var(--cempasuchil)"][i % 4]} d="M-8 0h16v11l-8 4-8-4Z" />
            <path fill="#fff4de" d="M0 2l4 5-4 4-4-4Z" />
          </g>;
        })}
        {[26, 41, 32, 50, 36, 27, 43, 31].map((h, i) => (
          <g key={i} transform={`translate(${10 + 40 * i} ${115 - h})`}>
            <rect width="40" height={h} fill={["#f2b978", "#ffedc8", "#e99577", "#91c7b4"][i % 4]} />
            <path d="M-3 0l6-9h34l6 9Z" fill="var(--teja)" />
            <path d="M7 8h7v10H7zm19 0h7v10h-7z" fill="#652f24" />
            <rect x="16" y={h - 16} width="9" height="16" rx="3" fill="#652f24" />
            <path d={`M0 ${h - 2}h40`} stroke="var(--grana)" strokeWidth="4" />
          </g>
        ))}
        {scene}
      </svg>
    </div>
  );
}
