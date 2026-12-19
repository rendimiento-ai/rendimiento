import { request } from "./cliente";

// ---- services catalog ----

export type CatalogGroup = "apps" | "other" | "infrastructure";

export interface CatalogEntry {
  id: string;
  name: string;
  namespace: string;
  group: CatalogGroup;
  category: string;
  title: string;
  description?: string;
  origin: {
    kind: "rendimiento" | "addon" | "argocd" | "helm" | "manual";
    summary: string;
    app?: string;
    repo?: string;
    repoUrl?: string;
    release?: number;
    argoApp?: string;
    helmRelease?: string;
    images?: { ref: string; link?: string; built?: boolean }[];
  };
  protocol: string;
  url: string;
  shortUrl: string;
  ports: { name?: string; port: number; target: string; protocol: string }[];
  public?: string[];
  lan?: string;
  /** A link to open when the LAN address serves a web UI. */
  lanURL?: string;
  health?: string;
  docs?: string;
  endpoints?: string[];
  env: string;
  snippet: string;
  usedBy: { namespace: string; workload: string; kind: string; env: string; app?: string }[];
  pods: number;
  ready: number;
  networkPolicies: number;
}

export interface Catalog {
  entries: CatalogEntry[];
  generated: string;
  /** The cluster is still being read for the first time: entries is empty, ask again shortly. */
  pending?: boolean;
}

export const catalogApi = {
  list: (refresh = false) => request<Catalog>("GET", `/api/services${refresh ? "?refresh=1" : ""}`),
};
