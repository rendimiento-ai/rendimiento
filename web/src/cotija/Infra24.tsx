// Pieces of the Infrastructure page in Cotija v24. Lucide glyphs, ISC, see /lucide-LICENSE.txt.
import type { ReactNode } from "react";

const trazos = {
  cpu: <><path d="M12 20v2M12 2v2M17 20v2M17 2v2M2 12h2M2 17h2M2 7h2M20 12h2M20 17h2M20 7h2M7 20v2M7 2v2" /><rect x="4" y="4" width="16" height="16" rx="2" /><rect x="8" y="8" width="8" height="8" rx="1" /></>,
  caja: <><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z" /><path d="m3.3 7 8.7 5 8.7-5M12 22V12" /></>,
  alerta: <><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3M12 9v4M12 17h.01" /></>,
  bien: <><circle cx="12" cy="12" r="10" /><path d="m9 12 2 2 4-4" /></>,
  mal: <><circle cx="12" cy="12" r="10" /><path d="m15 9-6 6M9 9l6 6" /></>,
  girando: <path d="M21 12a9 9 0 1 1-6.219-8.56" />,
  luna: <path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401" />,
  entrar: <path d="m9 18 6-6-6-6" />,
  volver: <path d="m12 19-7-7 7-7M19 12H5" />,
  ir: <path d="M5 12h14M12 5l7 7-7 7" />,
  disco: <><ellipse cx="12" cy="5" rx="9" ry="3" /><path d="M3 5v14a9 3 0 0 0 18 0V5M3 12a9 3 0 0 0 18 0" /></>,
  capas: <path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83zM2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17" />,
};

export function Trazo({ de }: { de: keyof typeof trazos }) {
  return (
    <svg className={"infra24-trazo"} viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      {trazos[de]}
    </svg>
  );
}

export type Tono = "ok" | "warn" | "bad" | "run" | "nada";
const dibujoDe = { ok: "bien", warn: "alerta", bad: "mal", run: "girando", nada: "luna" } as const;

/** A state in a word, with its own drawing: never only a color. */
export function Sello({ tono, children }: { tono: Tono; children: ReactNode }) {
  return <span className={`infra24-sello ${tono}`}><Trazo de={dibujoDe[tono]} />{children}</span>;
}

/** A bar with its name and its percent; a dash when there is no figure. */
export function Medidor({ nombre, v, color, aviso, texto }: { nombre: string; v?: number; color: string; aviso?: boolean; texto?: string }) {
  return (
    <div className="infra24-medidor">
      <div><span>{nombre}</span><b>{v === undefined ? "—" : `${v}%`}{texto && <small> · {texto}</small>}</b></div>
      {/* A meter needs a value: without one there is only the dash. */}
      <div className="infra24-barra" {...(v === undefined ? { "aria-hidden": true } : { role: "meter", "aria-label": nombre, "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": v })}>
        <i style={{ width: `${v ?? 0}%`, background: aviso ? "#d78b2e" : color }} />
      </div>
    </div>
  );
}

export const colorCPU = "#4675b5", colorMemoria = "#408763", colorReserva = "#aa648d";

const aspas = ["#d83c58", "#00897e", "#ef8037", "#4e6bad", "#f7b733"];

/** The pinwheels over the town: one for each node that is ready, up to four. */
export function Rehiletes({ count }: { count: number }) {
  return (
    <svg className="infra24-rehiletes" aria-hidden="true" viewBox="0 0 560 186" preserveAspectRatio="xMidYMax meet">
      {[[54, 124, 5, 0.98], [154, 116, 4, 0.5], [392, 125, 0, 0.67], [505, 130, 3, 0.5]].slice(0, count).map(([x, y, a, s], i) => (
        <g key={i} transform={`translate(${x} ${y}) rotate(${a}) scale(${s})`}>
          <path d="M0 0v42" stroke="#875036" strokeWidth="2.5" />
          <g className="infra24-aspas" style={{ animationDelay: `-${i * 1.7}s` }}>
            {aspas.map((_, p) => (
              <g key={p} transform={`rotate(${p * 72 + i * 32})`}>
                <path fill={aspas[(p + i) % 5]} d="M0 0Q-24-9-9-26L6-14Z" />
                <path fill="#ffeab2" d="M0 0Q8-9-9-26L6-14Z" />
              </g>
            ))}
            <circle r="4" fill="#ffe089" stroke="#9d4628" />
          </g>
        </g>
      ))}
    </svg>
  );
}
