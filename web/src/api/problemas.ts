import { request } from "./cliente";

// ---- problems (the platform's own warnings and errors) ----

export interface Problem {
  id: number;
  level: "WARN" | "ERROR";
  component: string;
  app: string;
  message: string;
  detail: string;
  attrs: string;
  count: number;
  firstAt: string;
  lastAt: string;
  dismissedAt?: string;
  resolvedAt?: string;
  resolution?: string;
  /** Occurrences per day (UTC, "2026-10-26"), for the last 31 days; absent before the platform counted them. */
  days?: Record<string, number>;
}

export interface ProblemList {
  open: number;
  openForHours: number;
  problems: Problem[];
}

// ---- the platform's log (the Log page, internal/store/registro.go) ----

/** One line the platform's processes logged at INFO or above, its secrets removed. */
export interface LogLine {
  id: number;
  at: string;
  level: "INFO" | "WARN" | "ERROR";
  process: string;
  msg: string;
  app?: string;
  run?: number;
  attrs?: Record<string, unknown>;
}

/** A page of the log, newest first; next is the cursor of the older page. */
export interface LogPage {
  lines: LogLine[];
  next?: string;
}

export interface LogFilter {
  proceso?: string;
  app?: string;
  nivel?: "" | "WARN" | "ERROR";
  desde?: string;
  hasta?: string;
  q?: string;
  antes?: string;
}

/**
 * One message of the list of problems that repair themselves: rendimiento tries that work again by itself, so an open
 * problem with it closes after 30 minutes without happening again. deSiempre: it comes with rendimiento; quitado: taken
 * out (por, at: who and when, or who added it); cerrados: problems it closed in the last 30 days.
 */
export interface SeRepara {
  mensaje: string;
  deSiempre: boolean;
  quitado: boolean;
  por?: string;
  at?: string;
  cerrados: number;
  ultimo?: string;
}

export default {
  problems: (opts: { app?: string; dismissed?: boolean } = {}) =>
    request<ProblemList>("GET", `/api/problems?app=${encodeURIComponent(opts.app ?? "")}${opts.dismissed ? "&dismissed=1" : ""}`),
  problemCount: () => request<{ open: number }>("GET", "/api/problems/count"),
  dismissProblem: (id: number) => request<void>("POST", `/api/problems/${id}/dismiss`),
  seReparan: () => request<SeRepara[]>("GET", "/api/problems/se-reparan"),
  ponerSeRepara: (mensaje: string, seRepara: boolean) => request<SeRepara[]>("PUT", "/api/problems/se-reparan", { mensaje, seRepara }),
  registro: (f: LogFilter) =>
    request<LogPage>("GET", `/api/registro?${new URLSearchParams(Object.entries(f).filter(([, v]) => v).map(([k, v]) => [k, String(v)]))}`),
};
