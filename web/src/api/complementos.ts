import { request } from "./cliente";

// ---- add-ons ----

export interface RenovateSettings {
  schedule: string;
  image: string;
  extraRepos: string[];
  config: string;
  logLevel?: "info" | "debug";
}

export interface RenovateRepoResult {
  result?: string;
  prs?: string[];
  automerged?: string[];
  errors?: string[];
  /** Lockfiles Renovate could not regenerate, with the tool's error lines. */
  artifactErrors?: { branch?: string; file?: string; error?: string }[];
}

export interface AddonRun {
  id: number;
  addon: string;
  trigger: "schedule" | "manual";
  status: "running" | "succeeded" | "failed";
  message: string;
  repos: string[];
  results: Record<string, RenovateRepoResult>;
  log?: string;
  startedAt: string;
  finishedAt?: string;
}

export interface Addon {
  name: string;
  title: string;
  description: string;
  enabled: boolean;
  settings: RenovateSettings;
  running: boolean;
  nextRun?: string;
  repos: string[];
  apps: { name: string; repo: string; enabled: boolean }[];
  lastRun?: AddonRun;
  defaults?: RenovateSettings;
  problems: string[];
  permissionsUrl: string;
}

export interface AppAddons {
  renovate: {
    enabled: boolean;
    addonEnabled: boolean;
    prsUrl: string;
    lastRun?: { id: number; status: AddonRun["status"]; startedAt: string; result: RenovateRepoResult };
  };
}

export const addonsApi = {
  list: () => request<Addon[]>("GET", "/api/addons"),
  get: (name: string) => request<Addon>("GET", `/api/addons/${name}`),
  save: (name: string, enabled: boolean, settings: RenovateSettings) => request<Addon>("PUT", `/api/addons/${name}`, { enabled, settings }),
  run: (name: string) => request<AddonRun>("POST", `/api/addons/${name}/runs`),
  runs: (name: string) => request<AddonRun[]>("GET", `/api/addons/${name}/runs`),
  runLog: (name: string, id: number) => request<AddonRun>("GET", `/api/addons/${name}/runs/${id}`),
  forApp: (app: string) => request<AppAddons>("GET", `/api/apps/${encodeURIComponent(app)}/addons`),
  setForApp: (app: string, addon: string, enabled: boolean) =>
    request<AppAddons>("PUT", `/api/apps/${encodeURIComponent(app)}/addons/${addon}`, { enabled }),
};

// ---- installed add-ons (Helm charts / git manifests) ----

export interface AddonObjectRef { group?: string; version: string; kind: string; namespace?: string; name: string }
export interface AddonPreview {
  create: number;
  update: number;
  unchanged: number;
  prune: number;
  items?: (AddonObjectRef & { action: "create" | "update" | "prune"; diff?: string })[];
}
export interface AddonSource {
  helm?: { repo: string; chart: string; version: string };
  git?: { repo: string; path: string; revision?: string };
}
export type AddonPhase = "Pending" | "Synced" | "OutOfSync" | "Blocked" | "Error" | "Suspended";
export interface InstalledAddon {
  name: string;
  title: string;
  category: string;
  description: string;
  namespace: string;
  source: AddonSource;
  manualSync: boolean;
  suspend: boolean;
  adopt: boolean;
  fromGit: boolean;
  sourceFile?: string;
  status: {
    phase?: AddonPhase;
    message?: string;
    revision?: string;
    objects?: AddonObjectRef[];
    preview?: AddonPreview;
    hooks?: { name: string; kind: string; events: string[] }[];
    hookRuns?: { event: string; name: string; kind: string; status: "succeeded" | "failed"; message?: string; finished: string }[];
    lastSynced?: string;
    adopted?: boolean;
  };
  definition?: string;
}
export interface CatalogField { key: string; label: string; type: "string" | "number" | "boolean"; default?: unknown; description?: string }
export interface AddonCatalogEntry {
  id: string;
  title: string;
  category: string;
  description: string;
  homepage?: string;
  kind: "helm" | "custom-helm" | "custom-git";
  helm?: { repo: string; chart: string; version: string };
  namespace?: string;
  fields?: CatalogField[];
  manualSync?: boolean;
  notes?: string;
  // Helm values (YAML) the install form starts with.
  values?: string;
}
export interface AddonDefinition {
  name: string;
  title?: string;
  category?: string;
  description?: string;
  namespace: string;
  createNamespace?: boolean;
  helm?: { repo: string; chart: string; version: string };
  git?: { repo?: string; path: string };
  releaseName?: string;
  values?: Record<string, unknown>;
  adopt?: boolean;
  allowAdoptChanges?: boolean;
  prune?: boolean;
  manualSync?: boolean;
  suspend?: boolean;
}

export const installedApi = {
  catalog: () => request<AddonCatalogEntry[]>("GET", "/api/addon-catalog"),
  list: () => request<{ addons: InstalledAddon[]; repo?: string; sync?: { at: string; commit?: string; error?: string; invalid?: Record<string, string> } }>("GET", "/api/installed"),
  get: (name: string) => request<InstalledAddon>("GET", `/api/installed/${name}`),
  save: (name: string, body: { definition?: AddonDefinition; valuesYaml?: string; yaml?: string }) =>
    request<{ commit: string; repo: string }>("PUT", `/api/installed/${name}`, body),
  sync: (name: string) => request<void>("POST", `/api/installed/${name}/sync`),
  patch: (name: string, body: { suspend?: boolean; allowAdoptChanges?: boolean; manualSync?: boolean }) =>
    request<{ commit: string }>("PATCH", `/api/installed/${name}`, body),
  remove: (name: string, uninstall: boolean) => request<{ commit: string }>("DELETE", `/api/installed/${name}?uninstall=${uninstall}`),
};
