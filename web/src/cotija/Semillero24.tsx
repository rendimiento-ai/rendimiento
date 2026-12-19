import type { ReactNode } from "react";

const petalos = Array.from({ length: 13 }, (_, i) => (i * 360) / 13);

/** The seedbed beside New app: a potted sunflower, larger at each step. A drawing only: the step is said in words beside it. */
export function Semillero({ paso, titulo, children }: { paso: 1 | 2 | 3 | 4; titulo: ReactNode; children: ReactNode }) {
  return (
    <aside className="panel24 semillero24">
      {titulo}
      <div className="vivero24" style={{ ["--crece" as string]: [0.46, 0.64, 0.8, 1][paso - 1] }}>
        <svg aria-hidden="true" viewBox="0 0 52 64">
          <path d="M26 52V22" stroke="#377052" strokeWidth="3" />
          <path fill="#50865a" d="M26 45Q9 46 7 32Q22 32 26 45M26 49Q40 48 45 35Q30 35 26 49" />
          <path fill="#bd5735" d="M13 48H39L35 62H17Z" />
          <rect x="11" y="45" width="30" height="6" rx="2" fill="#db794c" />
          <path stroke="#ffd393" strokeWidth="2" fill="none" d="M17 55l4 3 5-3 5 3 4-3" />
          <g transform="translate(26 20) scale(1.07)">
            {petalos.map((r) => <ellipse key={r} cy="-9" rx="4.5" ry="8" transform={`rotate(${r})`} fill="#f39a18" />)}
            <circle r="8" fill="#c05213" />
          </g>
          <circle cx="26" cy="20" r="6.5" fill="#ffce62" />
        </svg>
      </div>
      {children}
    </aside>
  );
}
