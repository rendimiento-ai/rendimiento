import { request } from "./cliente";
import type { IntegrationTurn } from "./ejecuciones";

// ---- abiertas: every branch and pull request still open, however old (the Open tab) ----

/** An open branch's last run. */
export interface AbiertaRun {
  id: number;
  sha: string;
  status: string;
  failed?: string[];
  at: string;
}

/** One branch not yet in the default branch, or one open pull request. */
export interface Abierta {
  name: string;
  sha: string;
  pr?: number;
  title?: string;
  draft?: boolean;
  fork?: boolean; // its pull request comes from another repository
  renovate?: boolean;
  base?: { sha: string; at: string; behind?: number }; // where it left the default branch, and how many commits that one has since (absent: the forja does not say)
  behind?: boolean; // the default branch moved since
  conflicts?: boolean; // absent: not known
  encargo?: number;
  run?: AbiertaRun;
  moved: string;
  dormant?: boolean;
  since?: string; // its first run or its pull request, whichever came first
  days?: number;
  /** By its age: up to date, falling behind (2 days and the default branch moved) or old (7 days). */
  state?: "al-dia" | "quedando" | "vieja";
  agent?: boolean; // an agent has its encargo now
  bring?: boolean; // rendimiento may bring the default branch in when a person asks
}

/** What came of bringing the default branch in: the merge commit and its run, or the files where both conflict. */
export interface Traido { sha?: string; run?: number; conflicts?: string[] }

/** Where a branch conflicts with the default one (internal/platform.Choque): the first places of its first files. */
export interface Choque {
  files: { path: string; places?: { line: number; branch: string; main: string; cut?: boolean }[]; more?: number; deleted?: "branch" | "main" }[];
  more?: number;
}

/** Everything still open in an app's repository, the longest still first. */
export interface Abiertas {
  defaultBranch: string;
  dormantDays: number;
  ramas: Abierta[];
  partial?: boolean;
  cola?: IntegrationTurn[]; // the app's integration queue, in order, then the ones that just failed (encargo 118)
}

// ---- caminos: an app's branches as roads (the Caminos tab) ----

/** One run, as a stop on the road. */
export interface CaminosRun {
  id: number;
  sha: string;
  status: string;
  message?: string;
  failed?: string[]; // the steps that failed
  release?: number; // the release it made
  at: string;
  end?: string;
}

/** One branch: a vereda that leaves the default branch and, if merged, comes back. */
export interface CaminosBranch {
  name: string;
  pr?: number;
  title?: string;
  parent?: string; // a stacked pull request's base branch
  state: "merged" | "open" | "left";
  fork?: { sha: string; at: string };
  mergedAt?: string;
  mergeSha?: string;
  runs: CaminosRun[];
}

/** The last two weeks of an app: its default branch and the branches around it. */
export interface Caminos {
  defaultBranch: string;
  from: string;
  to: string;
  main: CaminosRun[];
  branches: CaminosBranch[];
  partial?: boolean;
}

// ---- an app's live copies (the Caminos tab's «Copias vivas») ----

/** A copy's own tests against it: how many passed of how many, and those that failed. */
export interface CopiaTests {
  passed: number;
  total: number;
  failed?: string[];
}

/** A copy's steps (platform.PasoArranca...): certificate is starting, with all but its certificate ready; comparing is measuring the default branch; stopped, left halfway by a restart. */
export type CopiaPaso = "starting" | "certificate" | "data" | "tests" | "measuring" | "comparing" | "ready" | "stopped";

/** What its run checked en seco against the copy. */
export interface CopiaDry {
  running?: boolean;
  failed?: boolean;
  passed: number;
  total: number;
  names?: string[]; // the checks that did not pass
}

/** A path's time in a copy (ms) beside the default branch's typical one, from its least to its most in `main` measurements. */
export interface CopiaRuta {
  path: string;
  p50: number;
  p95: number;
  errors: number;
  samples: number;
  error?: string; // the last one
  /** slower: past what the default branch varies by itself; unknown: that one was measured too few times; few: too few answers; failed: none; new: the default branch does not answer it. */
  state: "slower" | "same" | "unknown" | "few" | "failed" | "new";
  from: number;
  to: number;
  main: number;
}

/** How long the app's previews.speed paths take in a copy. It only informs. */
export interface CopiaSpeed {
  pending?: boolean;
  paths?: CopiaRuta[];
  note?: string; // why it was not measured
  mainNote?: string; // why the default branch was not, the last time
  minMain: number;
}

/** One thing hard to use, and where it is on its page (px). wide: past the screen; small: for a finger; name: it has none; contrast: has/needs; tiny: its letters. */
export interface CopiaFinding {
  rule: "wide" | "small" | "name" | "contrast" | "tiny";
  what: string;
  detail?: string;
  x: number;
  y: number;
  w: number;
  h: number;
}

/** A page of a copy at one width: findings are only the new ones when the default branch's is known. */
export interface CopiaUsablePage {
  path: string;
  width: number;
  findings: CopiaFinding[] | null;
  old: number; // those the default branch has too
  known: boolean;
  new?: boolean; // the default branch does not have this page
  ended?: string; // where it ended, when it is another page
  error?: string; // why it could not be looked at: timeout, away, no answer or HTTP 500
  height?: number; // of its picture
  picture?: boolean;
}

/** What is hard to use on the app's previews.usability pages in a copy. It only informs. */
export interface CopiaUsability {
  pending?: boolean;
  pages?: CopiaUsablePage[];
  note?: string; // why it was not looked at
  mainNote?: string; // why the default branch was not
  look?: number; // of its pictures
}

/** The picture (JPEG) of a page of a copy. */
export const capturaURL = (app: string, pull: number, look: number, path: string, width: number) =>
  `/api/apps/${encodeURIComponent(app)}/copias/${pull}/capturas/${look}?width=${width}&path=${encodeURIComponent(path)}`;

/** Where a memory was read: what the pods use, what they ask for, or both among several copies. */
export type MemoryFrom = "usage" | "requests" | "mixed";

/** One live copy: a pull request's, or a short one made only for a run's checks en seco. */
export interface CopiaLive {
  name: string;
  pull?: number;
  short?: boolean;
  asleep?: string; // since when it sleeps, its data kept
  nextFrom?: string; // others wait: from then on it may sleep to give its place
  title?: string;
  author?: string;
  bot?: boolean;
  together?: JuntasRama[]; // the branches it carries, when several are tried together
  url?: string;
  branch?: string;
  sha?: string;
  run?: number;
  health: string; // Healthy, Progressing, Degraded, WaitingForBuild...
  message?: string;
  dataNote?: string; // why its sample data was not loaded
  step?: CopiaPaso; // what it does now
  stepAt?: string;
  steps?: CopiaPaso[]; // those its app's copies go through
  /** At the step certificate: its last failed try, when it is tried again by itself, and what its issuer answered. */
  certificate?: { failedAt?: string; retryAt?: string; why?: string };
  tests?: CopiaTests;
  speed?: CopiaSpeed;
  usability?: CopiaUsability;
  dry?: CopiaDry;
  memoryMiB: number;
  memoryFrom?: MemoryFrom;
  madeAt: string;
  pushedAt: string;
  deletesOn?: string;
  extended?: boolean;
  canExtend?: boolean;
  missingSecrets?: string[];
}

/** Why a copy went. */
export type CopiaWhy = "merged" | "closed" | "idle" | "max" | "person" | "app" | "seco" | "deps";

/** A copy deleted lately. */
export interface CopiaGone {
  pull?: number;
  secoRun?: number;
  run?: number;
  branch?: string;
  madeAt: string;
  goneAt?: string;
  why?: CopiaWhy;
  note?: string;
  by?: string;
}

/** A pull request that waits for a place for its copy; asleep: it has one, of an earlier commit. */
export interface CopiaEnFila { together?: boolean; pull: number; title?: string; branch: string; run: number; asleep?: boolean }

// ---- several branches tried together (Ruta 409) ----

/** Whether a copy's number is that of several branches joined (internal/store.JuntasDesde), not a pull request's. */
export const esJuntas = (pull?: number) => (pull ?? 0) > 900000;

/** A branch asked for; out: why it was left out (main, other: it conflicts, `with` which; moved: a commit that has not passed). */
export interface JuntasRama { branch: string; pull?: number; title?: string; sha: string; out?: "main" | "other" | "moved"; with?: string }

/** What may be joined, and what is joined now; moved: those with newer changes since. */
export interface Juntas {
  can: { branch: string; pull?: number; title?: string; deps?: boolean }[];
  max: number;
  now?: { pull: number; run: number; status: string; message?: string; branches: JuntasRama[]; by: string; at: string; moved?: string[] };
}

/** What «try this one now» did: ready (it was awake), woke, or being made; and whose copies sleep for it. */
export interface CopiaProbada { run: number; ready?: boolean; woke?: boolean; slept?: number[] }

/** An app's copies: its previews: settings, the live ones, those deleted in the last 7 days, the memory they hold. */
export interface Copias {
  previews?: { keep: number; max: number; data: string; maxKeep: number; extend: number };
  where: "cluster" | "computer";
  live: CopiaLive[]; // the awake ones and those asleep
  waiting?: CopiaEnFila[]; // in line for a place, in order
  gone: CopiaGone[];
  memoryMiB: number;
  memoryFrom?: MemoryFrom;
  /** All apps' copies against the cluster's memory (none on a computer). */
  cluster?: { copiesMiB: number; clusterMiB: number; percent: number; cap: number; from?: MemoryFrom };
  missingSecrets?: string[];
}

// ---- kinds of branch (the Runs tab) ----

/** What a branch is: the default branch, a fix, a feature, a release, dependency updates, or another. */
export type BranchKind = "main" | "fix" | "feature" | "release" | "deps" | "other";

/** The kind of each branch of an app's last runs, and its pull request; github is false when GitHub did not answer. */
export interface BranchKinds {
  branches: Record<string, { kind: BranchKind; pull?: number; open?: boolean; merged?: boolean }>;
  github: boolean;
}

// ---- exploratory tests of a copy (Ruta 400) ----

export type ExploraGravedad = "grave" | "molesto" | "confirmar";
/** What kind of thing it is, for its lotería card. */
export type ExploraClase = "cuentas" | "olvido" | "lento" | "roto" | "confuso" | "colado";

export interface ExploraHallazgo {
  id: number;
  at: string;
  gravedad: ExploraGravedad;
  clase: ExploraClase;
  titular: string;
  que: string;
  pasos: string[];
  veces: number;
  ruta?: string;
  aparato?: string; // phone, computer
  foto: boolean;
  noEs?: boolean; // a person said it is no problem
  encargo?: number;
}

export interface Exploracion {
  id: number;
  pull: number;
  run?: number;
  sha?: string;
  objetivo: string;
  minutos: number;
  topeMicros: number;
  gastoMicros: number;
  estado: "cola" | "explorando" | "terminada" | "fallo";
  /** Why it ended: it was done, its time or its money ran out, a person stopped it, or the copy changed. */
  fin?: "completa" | "tiempo" | "tope" | "persona" | "copia";
  note?: string; // why it failed
  funciono: string[];
  falto: string[];
  detener?: boolean; // asked to stop
  pedidaPor: string;
  creada: string;
  empezo?: string;
  termino?: string;
  pasos: { at: string; tipo: string; texto: string }[];
  hallazgos: ExploraHallazgo[];
}

/** The exploration page of a copy, or of the published site (pull 0): whether it can be explored (reason: why not), and its last exploration. */
export interface ExploracionView {
  pull: number;
  title?: string;
  url?: string;
  reason?: string;
  datos: boolean; // it has sample data
  cuenta: boolean; // its tests bring an account
  version?: number; // the published site's release
  exploracion?: Exploracion;
}

/** An exploration this person asked for that ended, not seen yet. */
export interface ExploracionLista { id: number; app: string; pull: number; estado: string; hallazgos: number }

/** The picture of a finding. */
export const fotoHallazgoURL = (app: string, pull: number, id: number) => `/api/apps/${encodeURIComponent(app)}/copias/${pull}/hallazgos/${id}/foto`;

export default {
  exploracion: (app: string, pull: number) => request<ExploracionView>("GET", `/api/apps/${app}/copias/${pull}/exploracion`),
  explorar: (app: string, pull: number, objetivo: string, minutos: number, topeMicros: number) =>
    request<Exploracion>("POST", `/api/apps/${app}/copias/${pull}/exploracion`, { objetivo, minutos, topeMicros }),
  /** Stops it; what it found stays. */
  detenerExploracion: (app: string, pull: number, id: number) => request<void>("POST", `/api/apps/${app}/copias/${pull}/exploracion/${id}/detener`),
  encargoDeHallazgo: (app: string, pull: number, id: number) => request<{ encargo: number; nuevo: boolean }>("POST", `/api/apps/${app}/copias/${pull}/hallazgos/${id}/encargo`),
  hallazgoNoEs: (app: string, pull: number, id: number, noEs: boolean) => request<void>("POST", `/api/apps/${app}/copias/${pull}/hallazgos/${id}/no-es`, { noEs }),
  exploracionesListas: () => request<ExploracionLista[]>("GET", "/api/exploraciones/listas"),
  caminos: (app: string) => request<Caminos>("GET", `/api/apps/${app}/caminos`),
  abiertas: (app: string) => request<Abiertas>("GET", `/api/apps/${app}/abiertas`),
  /** Merges the default branch into an open one and tests it; sha is the commit the person saw. */
  /** Where a branch conflicts with the default one, with both sides' lines. */
  choque: (app: string, branch: string) => request<Choque>("GET", `/api/apps/${app}/choque?${new URLSearchParams({ rama: branch })}`),
  traerMain: (app: string, branch: string, sha: string) => request<Traido>("POST", `/api/apps/${app}/abiertas/traer`, { branch, sha }),
  copias: (app: string) => request<Copias>("GET", `/api/apps/${app}/copias`),
  juntas: (app: string) => request<Juntas>("GET", `/api/apps/${app}/juntas`),
  /** Joins the branches in a temporary one, tests it and gives it one copy. Nothing is merged. */
  probarJuntas: (app: string, branches: string[]) => request<NonNullable<Juntas["now"]>>("POST", `/api/apps/${app}/juntas`, { branches }),
  dejarJuntas: (app: string) => request<void>("DELETE", `/api/apps/${app}/juntas`),
  /** Makes the copy again with its branch's last commit whose run passed (restarts it when that is the one it runs). */
  rehacerCopia: (app: string, pull: number) => request<{ run: number; restarted?: boolean }>("POST", `/api/apps/${app}/copias/${pull}/rehacer`),
  /** Keeps the copy 3 more days, up to previews' most. */
  extenderCopia: (app: string, pull: number) => request<{ deletesOn: string }>("POST", `/api/apps/${app}/copias/${pull}/extender`),
  /** Gives the pull request's copy a place now, ahead of the line: the one awake longest sleeps for it. */
  probarCopia: (app: string, pull: number) => request<CopiaProbada>("POST", `/api/apps/${app}/copias/${pull}/probar`),
  /** Puts the copy to sleep, its data kept: the next in line takes its place. */
  dormirCopia: (app: string, pull: number) => request<void>("POST", `/api/apps/${app}/copias/${pull}/dormir`),
  /** Deletes the copy now; the next push to its branch makes it again. */
  borrarCopia: (app: string, pull: number) => request<void>("DELETE", `/api/apps/${app}/copias/${pull}`),
  branchKinds: (app: string) => request<BranchKinds>("GET", `/api/apps/${app}/branch-kinds`),
};
