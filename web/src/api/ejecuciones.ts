import { request } from "./cliente";
import type { Task } from "./aplicaciones";
import type { ReleaseEvidence, ReleaseTask } from "./entregas";
import type { PolicyDecision, RevisionSeguridad } from "./seguridad";

/** One run of a declared fix (store.FixRun): who asked, how it ended, what it wrote. */
export interface FixRun {
  id: number;
  branch: string;
  sha: string;
  fix: string;
  askedKind: "person" | "agent" | "renovate";
  askedBy: string;
  status: "running" | "succeeded" | "unchanged" | "failed";
  message?: string;
  image?: string;
  imageFrom?: string;
  files: string[];
  ignored: string[];
  commitSha?: string;
  startedAt: string;
  finishedAt?: string;
}

/** A stale lockfile a failed step's log names (arreglos.Stale). */
export interface StaleLock {
  recipe: FixRecipe;
  file: string;
  line: string;
}

/**
 * What a failed run's page offers for a stale lockfile: the declared fix
 * that regenerates it, or the recipe to declare; and the fixes run for it.
 */
export interface FixOffer {
  step?: string;
  folder?: string;
  stale?: StaleLock;
  declared?: Fix;
  writes?: string[];
  add?: Fix;
  runs: FixRun[];
  available: boolean;
}

/** The recipes a declared fix can name (spec.FixRecipes). */
export const fixRecipes = ["npm", "pnpm", "yarn", "go", "uv", "poetry", "pip-tools"] as const;
export type FixRecipe = (typeof fixRecipes)[number];

/**
 * A declared fix (spec.Fix): a command that regenerates files, such as a
 * lockfile, read from the default branch. Either a recipe, or an image, a
 * command and the files it may write (globs relative to path).
 */
export interface Fix {
  name: string;
  path?: string; // "." by default
  recipe?: FixRecipe;
  image?: string;
  command?: string;
  writes?: string[];
  timeout?: number; // seconds (300)
}

/**
 * The rung a step runs from (spec from:, decision 306): push «Cada envío», review «En revisión» (an open pull
 * request), ready «Lista para integrar» (approved, or in the merge queue), main «Principal». Below it the step waits.
 */
export type Rung = "push" | "review" | "ready" | "main";

/**
 * How a step runs once its rung is reached (spec mode:): always, only when the push changes its folder, or manual: on
 * request, never by itself (encargo 173).
 */
export type StepMode = "always" | "changes" | "manual";

/** A rung's number, 1 to 4, as runs and steps carry it (peldano, desde). */
export const RUNGS: Rung[] = ["push", "review", "ready", "main"];

/** The rung a task runs from: its from:, else when: always (or mode: manual) is push and when: deploy (the default) main. */
export function taskRung(t: Task): Rung {
  return t.from ?? (t.when === "always" || t.mode === "manual" ? "push" : "main");
}

export interface Step {
  id: string;
  service: string;
  kind: "test" | "build" | "task";
  dependsOn: string[];
  status: "pending" | "running" | "succeeded" | "failed" | "skipped" | "reused" | "waiting";
  digest?: string;
  message?: string;
  startedAt?: string;
  finishedAt?: string;
  /** How often it ran: more than 1 when it failed and was retried. */
  tries?: number;
  /** Where it ran: its pod's node, or each half of an image with the node of the daemon that built it. */
  lugares?: { nodo: string; arch?: string }[];
  /** The rung it runs from, 1 «Cada envío» to 4 «Principal» (0 or none: a run from before rungs). */
  desde?: number;
  /** On request (mode: manual, or after such a step): it never runs by itself. */
  aPedido?: boolean;
  /** Who asked for it to run now («Run now», /rendimiento corre or an agent). */
  pedidoPor?: string;
}

/** A branch's pull request that "Just open the pull request" opened, or found open already. */
export interface PullOpened {
  number: number;
  url: string;
  alreadyOpen?: boolean;
}

export interface IntegrationStatus {
  id?: number;
  state?: "queued" | "testing" | "passed" | "unsure" | "failed" | "superseded" | "merged";
  candidateId?: number;
  publishable?: boolean;
  turn?: number; // its place among the app's open requests, 1 for the one tested now
  merges?: boolean; // rendimiento merges it once it passes (encargo 118)
  ahead?: number[]; // the pull requests its candidate has under it, in order (encargo 184)
}

/**
 * Where a pull request stands in its app's integration queue (encargo 118, internal/store.IntegrationTurn): waiting its
 * turn, tested now on top of the default branch (and of the ones ahead of it, encargo 184), or taken out because that
 * failed. With others under it, one that passed waits for them, and one that did not is unsure: they decide.
 */
export interface IntegrationTurn {
  id: number;
  pull: number;
  branch: string;
  head: string;
  state: "queued" | "testing" | "passed" | "unsure" | "failed";
  turn?: number;
  ahead?: number[]; // the pull requests its candidate has under it, in order
  run?: number; // the candidate's run
  failed?: string[]; // the candidate's failed steps
  at: string;
}

export interface Run {
  id: number;
  appId: number;
  sha: string;
  branch: string;
  event: string;
  deploy: boolean;
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  message: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  steps?: Step[];
  /** The pull request rendimiento tried to merge when this run passed, and what became of it. */
  pull?: number;
  merge?: "merged" | "conflict" | "blocked" | "resolved" | "queued" | "broke";
  /** Who said in rendimiento that this commit is to be merged. */
  approvedBy?: string;
  /** What the app's policies decided for this commit, and who said yes (encargo 116); none until they looked at it. */
  policy?: PolicyDecision;
  /** What of a branch's change no step builds or tests ("mobile/"): it is not merged by itself. */
  untested?: string[];
  /** What a branch that changed only its checks ran en seco, against the published release. */
  dry?: DryRun;
  /** How often what failed was run again, and at most how often it may be. */
  retries?: number;
  maxRetries?: number;
  /** The app's steps that stumbled lately (failed, then passed on the same commit), and from how many a step is flaky. */
  stumbles?: Record<string, number>;
  flakyAfter?: number;
  /** The rung the run reached, 1 «Cada envío» to 4 «Principal» (none: a run from before rungs). */
  peldano?: number;
  /** Who climbed the branch to «Ready to integrate» without an approval (/rendimiento lista, or the button). */
  listaPor?: string;
  /** The run's machine time, in seconds: what its steps took, and what running all of them would have (encargo 174). */
  ahorro?: Ahorro;
  /** The steps the olfato brought down to «Every push» on this branch, and why (encargo 174). */
  olfato?: OlfatoPaso[];
}

/** A run's machine time in seconds: what ran, and what running every step would have taken. */
export interface Ahorro {
  corridos: number;
  todo: number;
}

/** A folder whose changes preceded a step's failures: of the runs that changed it, how many failed it. */
export interface RutaOlfato {
  ruta: string;
  fallas: number;
  corridas: number;
}

/** A step the olfato brought down to «Every push» on a branch: from which rung, the folders it touched, or the step that waits for it. */
export interface OlfatoPaso {
  paso: string;
  desde: number;
  rutas?: RutaOlfato[];
  por?: string;
}

/** What a step's history over the last days says (branch runs only, but the median). */
export interface HistPaso {
  paso: string;
  corridas: number;
  fallas: number;
  ramas: number;
  medianaSeg: number;
  conArchivos: number;
  rutas?: RutaOlfato[];
}

/** A change of rung the history suggests: subir to «Ready to integrate» (ahorroSeg saved) or bajar to «Every push» (what it costs). */
export interface Sugerencia {
  tipo: "subir" | "bajar";
  paso: string;
  desde: number;
  hacia: number;
  corridas: number;
  fallas: number;
  ramas: number;
  medianaSeg: number;
  ahorroSeg: number;
  rutas?: RutaOlfato[];
}

/** The app's rungs in Settings: its settings (they win over rendimiento.yaml), its history and suggestions, and each step's rung. */
export interface PeldanosVista {
  ajustes: { olfato: boolean; ajustes?: Record<string, Rung>; por?: string; actualizado?: string };
  historial: { dias: number; pasos: Record<string, HistPaso>; ejecuciones: number; ramas: number; sinArchivos: number };
  sugerencias?: Sugerencia[];
  desde: Record<string, number>;
}

/** One step in the simulator. */
export interface FilaSimulada {
  paso: string;
  estado: "corre" | "espera" | "a_pedido" | "sin_cambios" | "se_reusa";
  desde: number;
  olfato?: RutaOlfato[];
  por?: string;
  seg: number;
}

/** What a change to some folders would run at a rung, and its minutes. */
export interface Simulacion {
  peldano: number;
  carpetas: string[];
  filas: FilaSimulada[];
  segCorre: number;
  segTodo: number;
  sinDatos?: string[];
}

/**
 * A branch's checks run en seco (store.DryRun): its new post-deploy tasks and tests with dryRun, against the release
 * already published. It only warns: when one fails, rendimiento does not merge the branch by itself.
 */
export interface DryRun {
  /** The published release they ran against; 0 (absent) when none ran, and note says why. */
  release?: number;
  note?: string;
  /** A check failed en seco, against the published release or the copy. */
  failed?: boolean;
  tasks?: ReleaseTask[];
  /** What ran against a copy of the branch (store.DryCopy). */
  copy?: DryCopy;
}

/**
 * The checks a branch ran en seco against a copy of itself: its pull request's (pull), a short copy made only for them
 * (short), or none because the app has no previews (off); without a kind none ran, and note says why.
 */
export interface DryCopy {
  kind?: "pull" | "short" | "off";
  pull?: number;
  /** Where the copy answers, while it lives (gone once deleted). */
  url?: string;
  gone?: boolean;
  note?: string;
  failed?: boolean;
  tasks?: ReleaseTask[];
  /** Made because the branch updates dependencies (Renovate's, Dependabot's): it is tested running before it is merged. */
  deps?: boolean;
  /** Whether the copy came up and was ready ("ok", "failed"); absent when it was never reached. */
  started?: "ok" | "failed";
  /** The copy's checks, those of a release's verification ("ok", "failed"); absent when they did not run. */
  health?: "ok" | "failed";
  /** The checks without dryRun, which only warn on a dependency update's copy. */
  advisory?: string[];
  /** What the copy's pods showed when it failed. */
  evidence?: ReleaseEvidence;
  /** The security review of the running copy, seen from outside (encargo 168). */
  seguridad?: RevisionSeguridad;
  /** The copy failed only because that review stopped it: passes let it merge. */
  porSeguridad?: boolean;
}

/** A run with its app's name: going on (with its steps), or one of the last that ended. */
export type RunNow = Run & { app: string };
/** What goes on in the organization's apps (GET /api/corriendo): the Apps page's "Running now" and the search's runs. */
export interface Corriendo {
  ahora: RunNow[];
  recientes: RunNow[];
}

export default {
  runFix: (run: number) => request<FixOffer>("GET", `/api/runs/${run}/fix`),
  startFix: (run: number) => request<{ fix: string }>("POST", `/api/runs/${run}/fix`),
  addFix: (run: number) => request<{ branch: string; link: string }>("POST", `/api/runs/${run}/fix/add`),
  fixLog: (run: number, fix: number) => request<string>("GET", `/api/runs/${run}/fixes/${fix}/log`),
  runs: (app: string) => request<Run[]>("GET", `/api/apps/${app}/runs`),
  triggerRun: (app: string, branch?: string) => request<Run>("POST", `/api/apps/${app}/runs`, { branch }),
  setAppOpensPulls: (app: string, on: boolean) => request<void>("PUT", `/api/apps/${app}/abre-solicitudes`, { on }),
  setAppAutoMerge: (app: string, on: boolean, any: boolean) => request<void>("PUT", `/api/apps/${app}/auto-merge`, { on, any }),
  setAppIntegrationQueue: (app: string, on: boolean, size: number) => request<void>("PUT", `/api/apps/${app}/integration-queue`, { on, size }),
  run: (id: number) => request<Run>("GET", `/api/runs/${id}`),
  corriendo: () => request<Corriendo>("GET", "/api/corriendo"),
  cancelRun: (id: number) => request<void>("POST", `/api/runs/${id}/cancel`),
  retryRun: (id: number) => request<Run>("POST", `/api/runs/${id}/retry`),
  /** Runs a waiting step of a branch's run now (encargo 173). */
  runStep: (id: number, step: string) => request<Run>("POST", `/api/runs/${id}/steps/${encodeURIComponent(step)}/run`),
  /** Climbs a branch's run to «Ready to integrate» without an approval. */
  readyRun: (id: number) => request<Run>("POST", `/api/runs/${id}/ready`),
  peldanos: (app: string) => request<PeldanosVista>("GET", `/api/apps/${app}/peldanos`),
  setOlfato: (app: string, on: boolean) => request<PeldanosVista>("PUT", `/api/apps/${app}/peldanos/olfato`, { on }),
  setPeldano: (app: string, step: string, from: Rung | "") => request<PeldanosVista>("PUT", `/api/apps/${app}/peldanos/ajustes/${encodeURIComponent(step)}`, { from }),
  simular: (app: string, carpetas: string[], peldano: number) => request<Simulacion>("POST", `/api/apps/${app}/peldanos/simular`, { carpetas, peldano }),
  approveMerge: (id: number) => request<Run>("POST", `/api/runs/${id}/merge`),
  integrationStatus: (id: number) => request<IntegrationStatus>("GET", `/api/runs/${id}/integration`),
  approveInternalPublication: (id: number, candidateId: number) => request<Run>("POST", `/api/runs/${id}/integration/publish`, { candidateId }),
  requestIntegrationTest: (id: number) => request<IntegrationStatus>("POST", `/api/runs/${id}/integration`),
  openPull: (id: number) => request<PullOpened>("POST", `/api/runs/${id}/pull`),
  stepLog: (id: number, step: string) => request<string>("GET", `/api/runs/${id}/steps/${encodeURIComponent(step)}/log`),
  dryLog: (id: number, task: string, onCopy = false) =>
    request<string>("GET", `/api/runs/${id}/dry/${encodeURIComponent(task)}/log${onCopy ? "?on=copy" : ""}`),
};
