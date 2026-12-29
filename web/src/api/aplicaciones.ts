import { request } from "./cliente";
import type { MemberRole } from "./acceso";
import type { Fix, Run, Rung, StepMode } from "./ejecuciones";
import type { AutoEncargo } from "./encargos";
import type { Environment } from "./entregas";
import type { Forja } from "./forjas";
import type { Policy } from "./seguridad";

export type Size = "small" | "medium" | "large";

/** A need: "postgres", "redis", or another service to call. */
export type Need = string | { service: string; env?: string } | { postgres: { env: string } } | { redis: { env: string } };

export interface Service {
  name: string;
  /** A ready-made image: nothing to test or build. */
  image?: string;
  path?: string;
  language?: string;
  port?: number;
  build?: { dockerfile?: string; args?: Record<string, string>; from?: Rung };
  test?: { image: string; command: string; from?: Rung; mode?: StepMode };
  size?: Size;
  replicas?: number;
  domain?: string;
  aliases?: string[];
  routes?: string[];
  health?: { path: string };
  env?: Record<string, string>;
  secrets?: string[];
  needs?: Need[];
  secretEnv?: Record<string, string>;
  secretFiles?: { secret: string; mount: string }[];
  volume?: { size: string; mount: string };
  streaming?: boolean;
  tlsSecret?: string;
  lan?: { ip?: string; port?: number };
}

/** Every secret a service reads (envFrom, single keys, or files). */
export function secretNames(s: Service): string[] {
  const names = new Set<string>(s.secrets ?? []);
  Object.values(s.secretEnv ?? {}).forEach((ref) => names.add(ref.split("/")[0]));
  (s.secretFiles ?? []).forEach((f) => names.add(f.secret));
  return [...names].sort();
}

export interface Job {
  name: string;
  schedule: string;
  timeZone?: string;
  service?: string;
  path?: string;
  image?: string;
  command?: string[];
  secrets?: string[];
  secretEnv?: Record<string, string>;
  /** Jobs with their own path build an image; from: is the rung that build runs from. */
  build?: { from?: Rung };
}

export interface Spec {
  services?: Service[]; // none in a library (only tasks)
  jobs?: Job[];
  tasks?: Task[];
  builds?: unknown[];
  previews?: Previews;
  /** Environments before production, in order, production last (spec.Environment, encargo 158). */
  environments?: Environment[];
  tests?: AppTests;
  fixes?: Fix[];
  policies?: Policy[];
  // What AI may see of the app (encargo 120): soloLocal, only agents with a
  // local model read it.
  ai?: { soloLocal?: boolean };
  // Changes to the security headers and the limit of requests per IP the
  // platform puts in front of the app (encargo 166), each with its why.
  security?: AppSecurity;
}

/** spec.Security: a header's own value or removed, and the limit of requests per IP. */
export interface AppSecurity {
  headers?: Record<string, { value?: string; remove?: boolean; why: string }>;
  rateLimit?: { rps?: number; remove?: boolean; why: string };
}

/** A live copy for each pull request, at pr-<number>.<domain> (spec.Previews); never a copy of production's data. */
export interface Previews {
  data?: "empty" | "seed";
  seed?: string; // the task that loads sample data, with data: seed; its stage is preview
  keep?: number; // days without a push, 1 to 30 (7)
  max?: number; // copies at once, 1 to 5 (3)
  speed?: string[]; // up to 5 paths (GET) whose time is measured in each copy; it only informs
  usability?: string[]; // up to 5 pages looked at in each copy with the tests' browser; it only informs
}

/** The app's own browser tests, run against each release once live (spec.Tests). */
export interface AppTests {
  build: string; // the build whose image holds the tests
  command?: string;
  url?: string;
  env?: Record<string, string>;
  secretEnv?: Record<string, string>;
  blockingAfter?: number; // clean releases before a test may roll one back (5)
  timeout?: number;
  size?: Size; // none: a browser's, 250m and 256Mi asked, no CPU limit, 2Gi
  resources?: { cpu?: string; memory?: string; cpuLimit?: string; memoryLimit?: string };
  /** Also run en seco, against the published release, on a branch that changes only the checks (the tests' build). */
  dryRun?: boolean;
  /** What they run against en seco (needs dryRun; preview and both need previews). */
  dryRunOn?: DryRunOn;
}

/**
 * What a check runs against en seco (spec DryRunOn): published, a copy of the branch (preview), or both. Without it: the
 * published release when only the checks changed, a copy of the branch when the app changed.
 */
export type DryRunOn = "published" | "preview" | "both";

/** A library: nothing of it runs or is built to keep, so a run tests it and there is nothing to deploy. */
export function isLibrary(s: Spec): boolean {
  return !s.services?.length && !s.builds?.length;
}

/** A command run as a CI step (mobile builds, smoke tests, release scripts). */
export interface Task {
  name: string;
  /** build (a CI step, the default), pre-deploy, post-deploy, or preview: only in the app's copies, to load their sample data. */
  stage?: "build" | "pre-deploy" | "post-deploy" | "preview";
  image?: string;
  /** Pre- and post-deploy tasks may run in a service's image and environment instead. */
  service?: string;
  command: string;
  path?: string;
  watch?: string[];
  after?: string[];
  when?: "deploy" | "always";
  /** The rung it runs from (build tasks); without it, when: says. */
  from?: Rung;
  mode?: StepMode;
  optional?: boolean;
  env?: Record<string, string>;
  secrets?: string[];
  secretEnv?: Record<string, string>;
  /** A throwaway Postgres beside the task (DATABASE_URL); build tasks only. */
  postgres?: boolean;
  /** A /cache kept between runs; build tasks only. */
  cache?: boolean;
  /** Post-deploy tasks without service: only: also run en seco, against the published release, on a branch that changes only the checks. */
  dryRun?: boolean;
  /** What it runs against en seco (needs dryRun; preview and both need previews). */
  dryRunOn?: DryRunOn;
}

/** Every secret an app reads: its services', jobs' and tasks'. */
export function appSecretNames(s: Spec): string[] {
  const names = new Set<string>((s.services ?? []).flatMap(secretNames));
  for (const x of [...(s.jobs ?? []), ...(s.tasks ?? [])]) {
    (x.secrets ?? []).forEach((n) => names.add(n));
    Object.values(x.secretEnv ?? {}).forEach((ref) => names.add(ref.split("/")[0]));
  }
  // The app's own tests read theirs as a task does (Spec.SecretNames).
  Object.values(s.tests?.secretEnv ?? {}).forEach((ref) => names.add(ref.split("/")[0]));
  return [...names].sort();
}

/**
 * GET /api/apps/{app}/preview-secrets: each secret the app reads (rendimiento.yaml) and whether its preview variant
 * exists. A copy of the app (a pull request's, or a short one en seco) gets X-preview as X, never production's X;
 * missing lists, by name, the secrets its copies run without. Names only, never keys or values.
 */
export interface PreviewSecrets {
  secrets: { name: string; preview: string; set: boolean }[];
  missing: string[];
}

export interface Detected {
  path: string;
  language: string;
  framework?: string;
  version?: string;
  port: number;
  dockerfile: boolean;
  testCommand?: string;
  reasons: string[];
}

export interface Proposal {
  repo: string;
  defaultBranch: string;
  detected: Detected[];
  spec: Spec;
  files: Record<string, string>;
  existing: boolean;
  suggestedName?: string;
  railpack: boolean;
  migration?: {
    namespace: string;
    managed: boolean;
    argocd?: string;
    deployments?: string[];
    hosts?: string[];
    secrets?: string[];
  };
}

export interface ServiceStatus {
  name: string;
  replicas: number;
  readyReplicas: number;
  image?: string;
  url?: string;
  lanURL?: string;
  certReady: boolean;
  dnsReady: boolean;
  message?: string;
}

export interface AppStatus {
  phase?: "WaitingForBuild" | "Progressing" | "Healthy" | "Degraded" | "Suspended" | "Error";
  message?: string;
  release?: number;
  services?: ServiceStatus[];
}

export interface App {
  id: number;
  name: string;
  autoEncargo: AutoEncargo | ""; // "" follows the organization
  autoMerge: boolean; // rendimiento merges its pull requests once their branch passes
  // Its data does not leave: only agents with a local model read it (the
  // app's setting; its rendimiento.yaml's ai.soloLocal is in spec.ai).
  soloLocal?: boolean;
  opensPulls?: boolean; // rendimiento opens the pull request of each branch that passes, and never merges it
  mergeAny: boolean; // any open pull request, not only the runs a person approved in rendimiento
  integrationQueue?: boolean; // merging by itself, each pull request is tested on top of the default branch first (encargo 118)
  integrationQueueSize?: number; // how many at once, each on top of the ones ahead of it (encargo 184)
  repo: string;
  installationId: number;
  /** Where its code lives: GitHub, a GitLab or a Forgejo (whose repo starts with its address, git.example.com/group/project) or Bitbucket (bitbucket.org/workspace/repo). */
  forja?: Forja;
  defaultBranch: string;
  spec: Spec;
  createdAt: string;
  status: AppStatus;
  lastRun?: Run;
  /** Share of successful uptime checks in the last 24 hours (absent before the first check). */
  uptime24h?: number;
  down?: string[];
  /** What the person reading may do on this app: the role its list gives them, or their organization's. */
  role?: MemberRole;
}

// The example app of the quickstart: GitHub's page that copies it to the
// person's account ("Use this template").
export const EXAMPLE_URL = "https://github.com/rendimiento-ai/hola/generate";

export interface ResourceNode {
  kind: string;
  name: string;
  health: "Healthy" | "Progressing" | "Degraded" | "Missing";
  info?: string[];
  children?: ResourceNode[];
}

/** One day of the home page's summary (api.SummaryView): its lines, each about an app ("" for the organization). */
export interface DaySummary {
  day: string;
  lines: { app: string; text: string }[];
  source: "ia" | "counts" | "empty";
  provider?: string;
}
/** One app's numbers of a day (store.AppDay); hours are [passed, failed] runs by the hour they started. */
export interface AppDay {
  app: string;
  releases: number;
  healthy: number;
  rollbacks: number;
  night: number;
  runs: number;
  failed: number;
  merges: number;
  problems: number;
  hours: [number, number][];
}
/** The day's lotería card (marcador.Card): the most notable thing of the day. */
export interface DayCard {
  kind: "nube" | "tropiezo" | "flor" | "luna" | "colibri";
  count: number;
  of?: number;
  app?: string;
}
/** A day's scoreboard (marcador.Board): the totals and hours are sums of apps. */
export interface DayBoard {
  releases: number;
  healthy: number;
  rollbacks: number;
  runs: number;
  failed: number;
  merges: number;
  problems: number;
  toReview: number;
  hours: [number, number][];
  apps: AppDay[];
  card?: DayCard;
}
export interface SummaryView {
  days: DaySummary[];
  pending: boolean;
  timeZone: string;
  boards: Record<string, DayBoard>;
}

/** A section of the home page and whether it shows (store.SeccionInicio); a list of them, in order, is a person's home. */
export interface SeccionInicio { id: string; on: boolean }
/** The signed-in person's home page (api.InicioView). */
export interface InicioView {
  secciones: SeccionInicio[];
  /** They chose it; otherwise it is the default. */
  propias: boolean;
  predeterminado: SeccionInicio[];
  /** Who set the default, when an administrator did. */
  predeterminadoPor?: string;
  /** May set the default for everyone (an administrator of the platform). */
  puedeFijar: boolean;
}

export default {
  inicio: () => request<InicioView>("GET", "/api/inicio"),
  guardarInicio: (secciones: SeccionInicio[]) => request<InicioView>("PUT", "/api/inicio", { secciones }),
  inicioDeSiempre: () => request<InicioView>("DELETE", "/api/inicio"),
  fijarInicio: (secciones: SeccionInicio[]) => request<InicioView>("PUT", "/api/inicio/predeterminado", { secciones }),
  inicioDeFabrica: () => request<InicioView>("DELETE", "/api/inicio/predeterminado"),
  summary: () => request<SummaryView>("GET", "/api/summary"),
  redoSummary: (day: string) => request<void>("POST", "/api/summary/redo", { day }),
  migration: (name: string) => request<{ migration: Proposal["migration"] | null }>("GET", `/api/namespaces/${encodeURIComponent(name)}/migration`),
  propose: (installation: number, repo: string, branch: string, forja: Forja = "github") =>
    request<Proposal>("POST", "/api/propose", { forja, installation, repo, branch }),
  createApp: (req: {
    forja?: Forja;
    installation: number;
    repo: string;
    defaultBranch: string;
    name: string;
    spec: Spec;
    files: Record<string, string>;
    existing: boolean;
    adopt: boolean;
  }) => request<{ app: App; pr?: { number: number; html_url: string }; run?: Run }>("POST", "/api/apps", req),
  apps: () => request<App[]>("GET", "/api/apps"),
  app: (name: string) => request<App>("GET", `/api/apps/${name}`),
  deleteImpact: (name: string) =>
    request<{ namespace: string; volumes: string[]; secrets: string[]; adopted: boolean; sharedNamespace: boolean }>("GET", `/api/apps/${name}/impact`),
  disconnectApp: (name: string) => request<void>("POST", `/api/apps/${name}/disconnect?confirm=${encodeURIComponent(name)}`),
  deleteApp: (name: string) => request<void>("DELETE", `/api/apps/${name}?confirm=${encodeURIComponent(name)}`),
  resources: (app: string) => request<ResourceNode>("GET", `/api/apps/${app}/resources`),
  secretKeys: (app: string, secret: string) =>
    request<{ keys: string[] }>("GET", `/api/apps/${app}/secrets/${secret}`),
  // Keys sent are added or replaced, the others stay; null removes a key.
  putSecret: (app: string, secret: string, data: Record<string, string | null>) =>
    request<void>("PUT", `/api/apps/${app}/secrets/${secret}`, data),
  /** The secrets the app reads and whether each has its preview variant (X-preview), the one its copies get as X. Names only. */
  previewSecrets: (app: string) => request<PreviewSecrets>("GET", `/api/apps/${app}/preview-secrets`),
};
