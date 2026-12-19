import { request } from "./cliente";

// ---- universe ----

// Every app from above: systems (apps, add-ons, namespaces), their nodes,
// and what calls what (see internal/universe).
export interface UniverseSystem {
  id: string;
  title: string;
  kind: "app" | "addon" | "other" | "infrastructure";
  app?: string;
  repo?: string;
  barrio: string;
}

// A group of systems on the map: named in rendimiento.yaml (declared),
// found from what the apps call (auto), the apps that call no other app
// (centre), or what rendimiento does not deploy (outskirts).
export interface UniverseBarrio {
  id: string;
  title: string;
  kind: "declared" | "auto" | "centre" | "outskirts";
}

export interface UniverseNode {
  id: string;
  name: string;
  system?: string;
  kind: "service" | "postgres" | "redis" | "workload" | "external" | "internet";
  language?: string;
  category?: string;
  public?: string[];
  pods: number;
  ready: number;
  catalog?: boolean;
  health?: { up: boolean; at: string; insideMs?: number; publicMs?: number; error?: string };
}

export interface UniverseEdge {
  from: string;
  to: string;
  sources: ("declared" | "env" | "ingress" | "traced")[];
  env?: string;
  hosts?: string[];
  // Measured from traces over the window (services with observe).
  // The trends span the window, oldest first (calls per minute; latency in ms).
  metrics?: { perMinute: number; errors: number; p50Ms?: number; p95Ms?: number; trend?: number[]; p50Trend?: number[]; p95Trend?: number[] };
}

/**
 * The boundary between organizations as this organization's apps see it (api.Barda): on or off, who is let in, the apps it
 * leaves out and why ("shared": a shared namespace; "node": a pod on a node that does not enforce it), the ports open to the
 * LAN, and who calls in from outside.
 */
export interface UniverseBarda {
  state: "on" | "off";
  org: string;
  ingress: string;
  platform: string;
  namespaces: string[];
  cidrs: string[];
  outside: Record<string, "shared" | "node">;
  nodes: Record<string, string[]>;
  lan: Record<string, string[]>;
  callers: { namespace: string; calls: string[]; in: boolean }[];
  /** The cluster is still being looked at: which apps run on a node outside the wall, and who calls in. Ask again shortly. */
  outsidePending?: boolean;
  callersPending?: boolean;
}
/** One app's place in the boundary, for its page (api.AppBarda). */
export interface AppBarda extends UniverseBarda {
  inside: boolean;
  why?: "shared" | "node" | "off";
}

export interface Universe {
  barda?: UniverseBarda;
  barrios: UniverseBarrio[];
  systems: UniverseSystem[];
  nodes: UniverseNode[];
  edges: UniverseEdge[];
  generated: string;
  window: UniverseWindow;
  // traces is on when the platform reads latency (METRICS_URL);
  // metricsError says why it could not this time.
  traces: boolean;
  metricsError?: string;
  /** What runs in the cluster is still being read: the map shows what the apps declare; ask again shortly. */
  catalogPending?: boolean;
}

export type UniverseWindow = "15m" | "1h" | "24h";

// What one observed service does, from its traces (internal/universe.SpanMetrics):
// the routes it serves, its own moments, the calls it makes.
export interface UniverseSpan {
  name: string;
  kind: "server" | "internal" | "client" | "producer" | "consumer";
  perMinute: number;
  errors: number;
  p50Ms?: number;
  p95Ms?: number;
  trend?: number[];
  p50Trend?: number[];
  p95Trend?: number[];
}

// A request the traces service kept (internal/store.Trace): it failed, was
// slow, or fell in the sample.
export interface KeptTrace {
  id: string;
  startedAt: string;
  durationUs: number;
  service: string;
  name: string;
  services: string[];
  spans: number;
  error: boolean;
  reason: "error" | "slow" | "sample";
}

// One step of a kept request (internal/store.Span).
export interface TraceSpan {
  traceId: string;
  id: string;
  parentId?: string;
  service: string;
  name: string;
  kind: UniverseSpan["kind"];
  startedAt: string;
  durationUs: number;
  error: boolean;
  statusMessage?: string;
  attributes: Record<string, unknown> | null;
  events: { name: string; at: string; attributes?: Record<string, unknown> }[] | null;
}

export const universeApi = {
  get: (window: UniverseWindow, refresh = false) =>
    request<Universe>("GET", `/api/universe?window=${window}${refresh ? "&refresh=1" : ""}`),
  spans: (service: string, window: UniverseWindow) =>
    request<{ spans: UniverseSpan[]; traces: boolean; metricsError?: string }>("GET", `/api/universe/spans?service=${encodeURIComponent(service)}&window=${window}`),
  traces: (service: string, errorsOnly = false) =>
    request<{ traces: KeptTrace[] }>("GET", `/api/universe/traces?service=${encodeURIComponent(service)}${errorsOnly ? "&errors=1" : ""}`),
  trace: (id: string) => request<{ trace: KeptTrace; spans: TraceSpan[] }>("GET", `/api/universe/traces/${encodeURIComponent(id)}`),
  /** The boundary as one app sees it; undefined with no cluster. */
  barda: (app: string) => request<AppBarda | undefined>("GET", `/api/apps/${app}/barda`),
};
