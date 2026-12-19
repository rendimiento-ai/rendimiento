import { lang, t } from "./i18n";
import { falloDeRed, probar, respuesta, sinConexion } from "./conexion";

// Typed client for the rendimiento API. Types mirror the Go JSON structs.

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

/** What lets a change out (spec.Policy, encargo 116): the first whose when matches decides. */
export interface Policy {
  name: string;
  when?: PolicyWhen;
  release?: "auto"; // it goes out by itself once its run passes
  people?: number; // 1 to 3 different people, none of them its author
}
export interface PolicyWhen {
  author?: "person" | "agent" | "renovate";
  files?: string[]; // ** crosses folders; no slash: a name in any folder; ending in /: a folder
  update?: "patch" | "minor" | "major"; // the largest jump a dependency update may take
  copy?: "verified";
  maxFiles?: number;
}
/** What the policies decided for a branch (spec.PolicyDecision), with who said yes. */
export interface PolicyDecision {
  policy?: string; // "" when none matched: one person
  auto?: boolean;
  people?: number;
  held?: "spec" | "files"; // why a release auto asks one person
  approvedBy?: string[];
}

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

/** A live copy for each pull request, at pr-<number>.<domain> (spec.Previews); never a copy of production's data. */
export interface Previews {
  data?: "empty" | "seed";
  seed?: string; // the task that loads sample data, with data: seed
  keep?: number; // days without a push, 1 to 30 (7)
  max?: number; // copies at once, 1 to 5 (3)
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

export interface Task {
  name: string;
  /** build (a CI step, the default), pre-deploy or post-deploy. */
  stage?: "build" | "pre-deploy" | "post-deploy";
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
  state?: "queued" | "testing" | "passed" | "failed" | "superseded" | "merged";
  candidateId?: number;
  publishable?: boolean;
  turn?: number; // its place among the app's open requests, 1 for the one tested now
  merges?: boolean; // rendimiento merges it once it passes (encargo 118)
}

/**
 * Where a pull request stands in its app's integration queue (encargo 118, internal/store.IntegrationTurn): waiting its
 * turn, tested now on top of the default branch, or taken out because that failed.
 */
export interface IntegrationTurn {
  id: number;
  pull: number;
  branch: string;
  head: string;
  state: "queued" | "testing" | "failed";
  turn?: number;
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
  mergeAny: boolean; // any open pull request, not only the runs a person approved in rendimiento
  integrationQueue?: boolean; // merging by itself, each pull request is tested on top of the default branch first (encargo 118)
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

// ---- el Mercado (pages made from a form; internal/mercado) ----

export type TipoPagina = "personal" | "negocio" | "evento" | "portafolio";
export type PaletaPagina = "cempasuchil" | "grana" | "anil" | "nopal" | "rosa";
export type TipoEnlace = "instagram" | "facebook" | "tiktok" | "whatsapp" | "correo" | "telefono" | "web";

/** A page as the form fills it (pagina.json). Photos are repository paths
 *  (fotos/…) or data: URLs of photos just added. */
export interface Pagina {
  tipo: TipoPagina;
  idioma: "es" | "en";
  nombre: string;
  lema?: string;
  sobre?: string;
  paleta: PaletaPagina;
  foto?: string;
  galeria?: string[];
  detalles?: { etiqueta: string; texto: string }[];
  enlaces?: { tipo: TipoEnlace; valor: string }[];
}

/** A stall of the Mercado: its card and its app's state. */
export interface Puesto extends App {
  appId: number;
  app: string;
  owner: string;
  tipo: TipoPagina;
  nombre: string;
  updatedAt: string;
}

// ---- la Ruta (what people and agents know; agents reach it over /mcp) ----

export type RutaKind = "decision" | "manual" | "pendiente" | "nota" | "vivido";

export interface RutaEntry {
  id: number;
  kind: RutaKind;
  title: string;
  body: string;
  tags: string[];
  done: boolean;
  author: string;
  byAgent: boolean;
  cargoId?: number;
  createdAt: string;
  updatedAt: string;
  /** The app it is about (its libreta shows it), and why it was set aside. */
  app?: string;
  discarded?: string;
}

/** A branch ready to merge, in the inbox «Para integrar» (Ruta 272). */
export interface BandejaItem {
  app: string;
  branch: string;
  sha: string;
  title: string;
  summary?: string;
  encargo?: number;
  renovate?: boolean;
  pr?: number;
  run: number;
  /** What it touches: migracion, deploy, dependencias, interfaz, pruebas (only tests), libro (only the book). */
  toca: string[];
  /** Files where it conflicts with the default branch (present, maybe empty: it conflicts with it). */
  main?: string[];
  con?: { encargo: number; branch: string; files: string[] }[];
  despues?: number[];
  clean: boolean;
  /** The app merges by itself and the person may merge: the inbox merges it. */
  merges: boolean;
  moved: string;
}
/** An app's deliveries waiting for a person, against its limit (0: none). */
export interface BandejaTope { app: string; esperando: number; tope: number }
/** What El Pregonero says of the inbox: the numbers always; its words once written for this same inbox (encargo 127). */
export interface Pregon {
  listas: number;
  limpias: number;
  cuidado: number;
  migraciones: number;
  titular?: string;
  puntos?: string[];
  /** A short summary of each branch that says nothing of itself, by "app/branch". */
  resumenes?: Record<string, string>;
  hecho?: string;
  /** Its words for this inbox are being written now: the page shows where they go, and looks again soon. */
  escribiendo?: boolean;
}
export interface Bandeja { items: BandejaItem[]; limpias: number; topes: BandejaTope[]; partial?: boolean; pregon?: Pregon }
/** When El Pregonero's summary of the day goes out by email. */
export interface PregoneroAjustes { apagado: boolean; horas: string[]; horasEfectivas: string[]; timeZone: string; correo: boolean; updatedBy?: string }
/** A branch a to-do is worked on: merged (when) and in which release, or neither yet (Ruta 267). */
export interface RamaDeEntrada { branch: string; mergedAt?: string; release?: number }
/** An agent's open cargo that said it is doing a to-do. */
export interface QuienTiene { cargo: number; keyId: number; llave: string; purpose: string; since: string; lastCall: string }
/** «Ahora» (Ruta 267): what one agent key is doing — its open cargo and the to-dos it said it does, its encargos, its last call. */
export interface AhoraLlave {
  keyId: number;
  llave: string;
  role: string;
  cargo?: { id: number; purpose: string; since: string; entradas: { id: number; title: string; done: boolean }[] };
  encargos: { id: number; title: string; app?: string; status: string; doing?: string; waitingRun?: number }[];
  ultima?: { tool: string; at: string; ok: boolean };
}
/** What the Ruta page shows beside an open to-do: its branches, who is on it, and the merged branches to confirm. */
export interface EstadoPendiente { ramas: RamaDeEntrada[]; tienen: QuienTiene[]; porConfirmar: RamaDeEntrada[] }

export interface RutaInput {
  kind: RutaKind;
  title: string;
  body: string;
  tags: string[];
  done: boolean;
  /** Left out, they stay as they are. */
  app?: string;
  discarded?: string;
}


// ---- el ayudante: a person's conversation with rendimiento's helper (api.AyudanteView) ----

/** A link the helper gave: a page of rendimiento ("/apps/x/runs/1") or of the book ("libro:guide/ai/"). */
export interface AyudanteEnlace {
  texto: string;
  href: string;
  tipo: "pagina" | "libro";
}

/** One message of a person's conversation with the helper. */
export interface AyudanteMensaje {
  id: number;
  kind: "persona" | "ayudante";
  body: string;
  pagina?: string;
  enlaces: AyudanteEnlace[];
  leido: string[];
  provider?: AIProvider;
  model?: string;
  costMicros: number;
  createdAt: string;
}

/** A person's conversation with the helper (the last 7 days), the AIs it may answer with, and the book's address. */
export interface AyudanteView {
  mensajes: AyudanteMensaje[];
  ias: PlaticaIA[];
  ia: AIProvider | "";
  libro: string;
}

// ---- the top bar's search: places, settings and the book's sections (api.IndiceBuscable) ----

/** A place or setting of rendimiento the search opens, in the reader's language, and its book page (under the book's address). */
export interface LugarBuscable { ruta: string; nombre: string; que: string; claves?: string; libro?: string }
/** A section of the book: its heading, its page and its address under the book's (with its anchor). */
export interface SeccionLibro { titulo: string; pagina: string; ruta: string }
export interface IndiceBuscable { lugares: LugarBuscable[]; secciones: SeccionLibro[]; libro: string }

// ---- platicar una entrada: a conversation about a Ruta entry (api.PlaticaView) ----

/** Who answers a conversation: one of the AI page's providers, or the person's own agent over MCP. */
export type PlaticaIAId = AIProvider | "agente";

/** One AI a conversation may choose, with its model and about what a message costs. */
export interface PlaticaIA {
  id: PlaticaIAId;
  model?: string;
  mensajeMicros: number;
  gratis?: boolean;
}

/** One message, signed: a person's login, the AI's model, or the agent key's name. */
export interface PlaticaMensaje {
  id: number;
  author: string;
  tipo: "persona" | "ia" | "agente" | "aviso";
  provider?: AIProvider;
  model?: string;
  body: string;
  /** What the AI read: "ruta:92", "libro:guide/ai/|AI". */
  read: string[];
  costMicros: number;
  note?: string;
  createdAt: string;
}

export interface Platica {
  /** 0 while nobody wrote in it. */
  id: number;
  entryId: number;
  ia: PlaticaIAId | "";
  idea: string;
  ideaBy?: string;
  ideaAt?: string;
  spentMicros: number;
  allowedMicros: number;
  thinking: boolean;
  decisionId?: number;
  encargos: number[];
  messages: number;
}

export interface PlaticaView {
  platica: Platica;
  mensajes: PlaticaMensaje[];
  ias: PlaticaIA[];
  ia: PlaticaIAId;
  topeMicros: number;
  alTope: boolean;
  participantes: string[];
  /** How the lines of the idea still to decide begin («Falta decidir:»). */
  faltaDecidir: string;
}

/** A proposed encargo, priced as the estimator prices it. */
export interface PropuestaEncargo {
  titulo: string;
  app: string;
  dificultad: number;
  detalle: string;
  despuesDe: number[];
  costoMicros: number;
  ruta: "platform" | "local";
}

export interface PropuestaView {
  decidido: string;
  encargos: PropuestaEncargo[];
  /** precios[d-1]: what the platform's AI would spend on difficulty d. */
  precios: number[];
  encargoAutoMicros: number;
  apps: string[];
  codeAgent: CodeAgent;
  model: string;
  costMicros: number;
}

export interface PlaticaEncargosInput {
  encargos: { titulo: string; app: string; dificultad: number; detalle: string; ruta: "platform" | "local"; despuesDe: number[] }[];
  decision: { guardar: boolean; texto: string };
  mandar: boolean;
}

export interface PlaticaEncargosView {
  encargos: Encargo[];
  decision?: RutaEntry;
  enviados: number;
  note?: string;
}

export interface Cargo {
  id: number;
  keyId: number;
  keyName: string;
  purpose: string;
  startedAt: string;
  endedAt?: string;
  entrega: string;
  pendientes: string;
}

export interface AgentAction {
  id: number;
  keyName: string;
  cargoId?: number;
  tool: string;
  args: string;
  ok: boolean;
  error?: string;
  at: string;
}

export type AgentRole = "reader" | "collaborator" | "admin";

// A person's role in the organization (internal/store.Member*).
export type MemberRole = "guest" | "collaborator" | "admin";

// An organization (internal/store.Org), with the person's role in it.
export interface Org {
  id: number;
  slug: string;
  name: string;
  role?: MemberRole;
}

// Who is signed in (api.Me): their role in the organization they work in,
// and whether they run the platform (its operators see the cluster's pages).
export interface Me {
  login: string;
  role: MemberRole;
  org: Org;
  operator: boolean;
  demo?: boolean; // signed in by a demo link: read-only
  cluster: boolean; // false on a computer without Kubernetes: no Services or Add-ons, and Environment shows only its version and settings
  mercado?: boolean; // the Mercado is set up here (reached from the Apps page)
  appPrefix?: string; // what this organization's app names begin with ("" in the platform's)
  version?: string; // the rendimiento that answers: a release ("0.2.1") or the commit it was built from
  modo?: "local" | "kubernetes"; // on a computer, or on a cluster
  os: string; // the system its program was built for (Go's GOOS: linux, windows, darwin)
  arch: string; // and the processor (GOARCH: amd64, arm64)
  buzon?: boolean; // this platform receives the comments people write to the team, and this person answers them
  uso?: boolean; // the interface notes how it is used, as totals (uso.ts); false when off and in a demo
}

/** A comment someone wrote to the team (internal/store.Opinion), as the team's page shows it. */
export type ClaseOpinion = "ya_existe" | "nuevo" | "falla" | "sin_sentido";
export type EstadoOpinion = "por_revisar" | "respondido" | "descartado";
export interface Opinion {
  id: number;
  origen: "app" | "formulario";
  texto: string;
  idioma: string;
  nombre?: string;
  datos?: { version?: string; modo?: string; motor?: string; so?: string };
  estado: EstadoOpinion;
  clase?: ClaseOpinion | "";
  resumen?: string;
  borrador?: string;
  respuesta?: string;
  createdAt: string;
  coincidencias: string[]; // "libro:guide/ai/", "ruta:105", "opinion:7"
  grupo?: number;
  clasificadaAt?: string;
  iaError?: string;
  rutaId?: number; // the Ruta entry a person made of it
}
/** Writing to the team from this installation (decision 145): whether comments may go, exactly what goes, and the person's own. */
export interface AlEquipo {
  encendidos: boolean;
  porque?: string;
  vista: { texto: string; idioma?: string; datos: { version: string; modo: string; motor: string; so: string }; ficha: string };
  mios: { id: number; texto: string; remoto: number; respuesta?: string; respondidoPor?: string; respondidoAt?: string; visto: boolean; createdAt: string }[];
}
export interface OpinionDetalle extends Opinion {
  correo?: string;
  respondidoPor?: string;
  respondidoAt?: string;
}

// A demo link (internal/store.DemoLink): a secret address that opens a
// read-only session in the organization. Its address is shown only once.
export interface DemoLink {
  id: number;
  orgId: number;
  note: string;
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  uses: number;
  lastUsedAt?: string;
  url?: string;
}

// The signed-in person, set once when the app loads (switching organization
// reloads the page). Pages read it to show what the person may use.
/** Who is signed in, for the pages: operator, role, and whether rendimiento runs on a cluster (not on a computer). */
/** One action in the bitácora (internal/store/bitacora.go): a person's call to a route, or an agent's tool call. */
export interface BitacoraRow {
  id: number;
  cuando: string;
  quienTipo: "persona" | "agente" | "plataforma";
  quien: string;
  por: string;
  accion: string;
  sobre: Record<string, string> | null;
  resultado: string;
  detalle: Record<string, unknown> | null;
  huellaAnterior: string;
  huella: string;
}

/** A change to production an agent asked for, and what a person decided (internal/store/aprobaciones.go). */
export interface Aprobacion {
  id: number;
  app: string;
  accion: "revertir";
  version: number;
  motivo: string;
  /** The reason as the agent wrote it, when motivo was put in the reader's language. */
  motivoOriginal?: string;
  pedidaPor: string;
  estado: "pendiente" | "aprobada" | "rechazada" | "vencida" | "fallida";
  decididaPor?: string;
  comentario?: string;
  resultado?: string;
  creada: string;
  decidida?: string;
  vence: string;
}

/** One señal de vida, exactly as it is sent (internal/senales.Senal). */
export interface Senal {
  instalacion: string;
  version: string;
  modo: string;
  motor: string;
  so: string;
  arquitectura: string;
  semana: { apps: number; ejecuciones: number; versiones: number; agentes_con_llave: number; llamadas_de_agentes: number };
  organizaciones: number;
  personas: string;
  equipo?: boolean;
}

/** A page's totals over the period (internal/store.PaginaUso): cubetas count the measured views under 0.5, 1, 2 and 4 s, and 4 s or more. */
export interface PaginaUso { ruta: string; vistas: number; medidas: number; msTotal: number; cubetas: [number, number, number, number, number] }
/** The Use page (api.UsoView): the switch and the totals of the last days. */
/** One side of a stage (api.MedidasEtapa): views a day, pages for each run opened, time to data, the section opened most. */
export interface MedidasEtapa { vistasDia: number; paginasPorCorrida?: number; msDatos?: number; seccion?: string; seccionParte?: number }
/** A release of rendimiento that changed the interface, and the same days before and after it (api.Etapa). */
export interface Etapa {
  release: number; at: string; sha: string; rama?: string; pull?: number; texto: string;
  dias: number; pocos: boolean; antes: MedidasEtapa; despues: MedidasEtapa;
}
/** The Uso page's stages (api.EtapasView): the days' views and each stage; sin "propia" when rendimiento does not build itself. */
export interface EtapasView { dias: { dia: string; vistas: number; medidas: number; msTotal: number }[]; etapas: Etapa[]; sin?: string }

export interface UsoView {
  encendido: boolean;
  updatedBy?: string;
  updatedAt?: string;
  dias: number;
  paginas: PaginaUso[];
  pasos: { desde: string; hacia: string; veces: number }[];
  acciones: { ruta: string; accion: string; veces: number }[];
}

/** What the operators see of the señales (api.SenalesView), and where they are received, what they say. */
export interface SenalesView {
  encendidas: boolean;
  porque?: string;
  avisoVisto: boolean;
  ultimoEnvio?: string;
  proxima: Senal;
  /** The last señales sent from here, newest first, exactly as they went. */
  enviadas: { cuando: string; senal: Senal }[];
  resumen?: {
    activas7: number; activas28: number; equipo28: number; total: number; appsEnFuera28: number;
    porModo: Record<string, number>; porMotor: Record<string, number>; porVersion: Record<string, number>;
  };
}

/** An installation whose señales came here (rendimiento.ai): when it was first and last heard of, and its last señal. */
export interface Instalacion {
  instalacion: string;
  primera: string;
  ultima: string;
  equipo: boolean;
  envios: number;
  ultimo: Senal;
}

/** Whether an organization's bitácora chain holds, and where it broke if not. */
export interface BitacoraCheck {
  revisados: number;
  rotaEn?: number;
  motivo?: string;
  // Against the tip the platform signed outside the database (encargo 119):
  // ok, sin (none yet), apagada (no archive), firma (not the platform's
  // signature), falta (the signed row is gone), reescrita (it has another
  // hash), error (the archive could not be read).
  anclaEstado?: "ok" | "sin" | "apagada" | "firma" | "falta" | "reescrita" | "error";
  ancla?: { org: number; id: number; huella: string; cuando: string };
  error?: string;
}

// The example app of the quickstart: GitHub's page that copies it to the
// person's account ("Use this template").
export const EXAMPLE_URL = "https://github.com/rendimiento-ai/hola/generate";

export const session: { operator: boolean; role: MemberRole; cluster: boolean; mercado: boolean; appPrefix: string; uso: boolean; demo: boolean } = { operator: false, role: "guest", cluster: false, mercado: false, appPrefix: "", uso: false, demo: false };

// The AI gateway (internal/ia, api.IAView).
export type AIProvider = "local" | "own" | "platform";

export interface AISettings {
  orgId: number;
  provider: AIProvider;
  // A provider of its own for some of the platform's agents, by agent
  // ("agent: diagnostician"); one left out follows provider (encargo 120).
  agentes?: Record<string, AIProvider>;
  kind?: "anthropic" | "openai";
  baseUrl?: string;
  model?: string;
  capMicros: number;
  allowanceMicros: number;
  autoDiagnose: boolean;
  escalateTo: "" | "own" | "platform";
  escalateLimit: number;
  encargoAutoMicros: number;
  codeAgent: CodeAgent;
  /** How many encargos the coding agent may do at once (1 to 3), never two of one app. */
  codeConcurrency: number;
  /** The coding agent may run commands in a sandbox (its run tool); absent from a platform older than it. */
  codeRun?: boolean;
  /** The estimator corrects its table by what the coding agent spent (false: the fixed table). */
  estimateLearn: boolean;
  autoEncargo: AutoEncargo;
  /** A comment its agent did not answer in time goes to the coding agent (encargo 177); absent from an older platform. */
  relevo?: boolean;
  /** A key that called in these minutes is in use, and gets relevoPlazoMin minutes to answer. */
  relevoActivaMin?: number;
  relevoPlazoMin?: number;
  updatedBy?: string;
  updatedAt: string;
}

// The diagnostician agent's explanation of a failed run (internal/store.Diagnosis).
export interface Diagnosis {
  runId: number;
  status: "pending" | "done" | "failed";
  text?: string;
  provider?: AIProvider;
  model?: string;
  costMicros: number;
  note?: string;
  askedBy?: string;
  updatedAt: string;
  signature?: string;
  feedback?: "useful" | "wrong" | "";
  feedbackBy?: string;
  rutaEntry?: number;
  /** The language text is in; translatedFrom, when the AI translated it for this reader. */
  lang?: "en" | "es";
  translatedFrom?: "en" | "es";
}

export interface AIUsage {
  id: number;
  at: string;
  source: string;
  provider: AIProvider;
  model: string;
  inputTokens: number;
  outputTokens: number;
  costMicros: number;
  ok: boolean;
  note?: string;
}

export interface IAView {
  settings: AISettings;
  keyHint?: string;
  spentOwnMicros: number;
  spentPlatformMicros: number;
  localModel?: string;
  platformAvailable: boolean;
  platformModel?: string;
  escalations: number;
  usage: AIUsage[];
  /** The coding agent's record; absent until it took an encargo. */
  coder?: CoderBoleta;
  /** The platform has the coding agent's sandbox, where its run tool runs commands. */
  coderSandbox?: boolean;
}

// What the estimator learned from the coding agent (internal/agentes.Learned).
export interface Factor { x: number; n: number }

// The coding agent's record (api.CoderBoleta): what it took and what became of it.
export interface CoderBoleta {
  taken: number;
  firstTry: number;
  returned: number;
  gaveBack: number;
  spentMicros: number;
  estimateMicros: number;
  learned: { byDifficulty: Record<string, Factor>; all: Factor };
  learnFrom: number;
  recent: {
    id: number; title: string; status: EncargoStatus; difficulty?: number; estimateMicros?: number; spentMicros: number;
    taken: number; delivered: number; returned: number; released: number; at: string;
  }[];
}

// Why the coding agent gave an encargo back (store.Cause*).
export type CausaAgente = "budget" | "needs_decision" | "no_tools" | "ci_timeout" | "ai_error" | "forge_error" | "conflict" | "stopped" | "restart" | "trampa" | "other";

// One cause of its releases: how many, of which encargos, and how many of them were read from the note (approx).
export interface CuentaCausa { cause: CausaAgente; n: number; encargos: number[]; approx: number }

// Spent over estimate (the middle) of what it finished of difficulty from to to (0 and 0: all).
export interface CuentaRazon { from: number; to: number; x: number; n: number }

// How the coding agent is doing over a period (api.CuentasView, GET /api/ia/cuentas).
export interface CuentasView {
  days: number;
  since?: string;
  encargos: number;
  finished: number;
  firstTry: number;
  afterRetry: number;
  gaveBack: number;
  working: number;
  accepted: number;
  returned: number;
  toReview: number;
  causes: CuentaCausa[];
  retried: CuentaCausa[];
  ratios: CuentaRazon[];
  all: CuentaRazon;
  /** It gave back rachaFrom or more in a row for one cause. */
  racha?: { cause: CausaAgente; n: number; encargos: number[] };
  /** The factor the estimator applies today, from its record. */
  learned: { byDifficulty: Record<string, Factor>; all: Factor };
  learnFrom: number;
  learnOn: boolean;
  rachaFrom: number;
}

export interface IAAnswer {
  text: string;
  provider: AIProvider;
  model: string;
  inputTokens: number;
  outputTokens: number;
  costMicros: number;
  note?: string;
}

export interface IAOrgs {
  orgs: { org: Org; settings: AISettings; spentPlatformMicros: number }[];
  spentMicros: number;
  /** What the platform's key may spend this month in all (AI_PLATFORM_CAP); capSaved: saved on the AI page, not the environment's. */
  capMicros: number;
  capSaved: boolean;
  /** Every organization's allowance, added up. */
  allowancesMicros: number;
  platformKeySet: boolean;
}

/** The platform's total after a change: raised when the allowances outgrew it (api.IACapView). */
export interface IACapView {
  capMicros: number;
  raised?: boolean;
}

/** Millionths of a dollar as dollars: $0.15. */
export const dollars = (micros: number) => `$${(micros / 1e6).toFixed(micros > 0 && micros < 10_000 ? 4 : 2)}`;

export interface Member {
  login: string;
  role: MemberRole;
  addedBy: string;
  createdAt: string;
}

/** Who enters an app: without a list, everyone in the organization with their role; with one, the people on it. */
export interface AppAccess {
  list: boolean;
  members: Member[];
  /** The organization's people, who can be added (administrators always enter). */
  people: Member[];
}

export type EncargoStatus = "pending" | "taken" | "waiting" | "asking" | "delivered" | "reviewed" | "cancelled";

/** What the coding agent asks the person about an encargo while it is asking (internal/store.EncargoPregunta). */
export interface EncargoPregunta { id: number; encargoId: number; question: string; options: string[]; askedAt: string; pedidoId?: number }

/** The permissions an agent may have (internal/store/permisos.go, Ruta 184). */
export type PermisoId = "code_read" | "platform_read" | "infra_read" | "sandbox" | "copies_read" | "effects";
/** Off: the tool is not offered; ask: it asks a person; always: it uses it. */
export type PermisoModo = "off" | "ask" | "always";
/** One permission of a subject: its mode, and the apps it is limited to (none: all). */
export interface Permiso { permiso: PermisoId; modo: PermisoModo; apps: string[]; set: boolean; alcance?: string; updatedBy?: string; updatedAt?: string }
/** A subject: one of the platform's agents (by a stable id, such as "coder") or an MCP key ("mcp:<id>"). */
export interface PermisoSujeto { id: string; kind: "agent" | "mcp"; name?: string; role?: string; permisos: Permiso[] }
/** A person's yes to an agent: once, while an encargo (or a key's cargo) lasts, or always for one app. */
export interface PermisoDado {
  id: number; sujeto: string; permiso: PermisoId; app: string; alcance: "once" | "encargo" | "cargo" | "always";
  accion?: string; encargoId?: number; cargoId?: number; pedidoId?: number; grantedBy: string; grantedAt: string; usedAt?: string;
}
export interface PermisosView { sujetos: PermisoSujeto[]; dados: PermisoDado[]; apps: string[]; reglas?: PermisoRegla[]; acciones?: AccionPermiso[] }
/** Who a rule is about (encargo 125): everyone, the platform's agents, the MCP keys, one subject, a person (who made the key) or their SSO group. */
export type ReglaQuien = "todos" | "agentes" | "llaves" | "sujeto" | "persona" | "grupo";
export type ReglaEfecto = "permitir" | "pedir" | "negar";
/** One action a rule can name (store.AccionesPermiso), with the permission it falls under. */
export interface AccionPermiso { id: string; permiso: PermisoId; efecto: boolean }
/** A permission rule (store.PermisoRegla): the first that matches decides; none, the modes above (the default rule). */
export interface PermisoRegla {
  id: number; orden: number; nombre: string; porque: string; quienTipo: ReglaQuien; quien: string;
  acciones: string[]; apps: string[]; ramas: string[]; cargo: boolean; ramaPropia: boolean;
  dias: number[]; horaDesde: number; horaHasta: number; zona: string; efecto: ReglaEfecto; personas: number; activa: boolean;
  createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string;
}
/** Which rule decided: a written one, or the default (a permission's mode). */
export interface ReglaRef { id?: number; nombre?: string; porque?: string; omision?: boolean; permiso?: PermisoId; modo?: PermisoModo }
/** One row of «what may this key do?». */
export interface PermisoSimulado { accion: string; permiso: PermisoId; efecto: ReglaEfecto; dado?: boolean; personas?: number; regla: ReglaRef | null; fuera?: boolean }
/** What an agent asked a person's permission for (store.PermisoPedido). */
export interface PermisoPedido {
  id: number; sujeto: string; permiso: PermisoId; app: string; tool?: string; accion?: string; que: string; porQue: string; ventana?: string;
  encargoId?: number; cargoId?: number; askedBy: string; askedAt: string; encargoTitle?: string; keyName?: string;
  /** How many people's yes it needs (a rule may ask two), who said yes so far, and the rule that asked. */
  personas?: number; sies?: string[]; regla?: string;
}
export type PermisoRespuesta = "once" | "encargo" | "always" | "no";

// When an encargo opens by itself for an explained failure.
export type AutoEncargo = "off" | "branches" | "all";

// What the platform's coding agent does: nothing, only the encargos a
// person sends it, also the cheap ones about a run (which rendimiento
// opens), or every cheap one on its own.
export type CodeAgent = "off" | "asked" | "system" | "auto";

// Work asked of agents (internal/store.Encargo).
/**
 * What a person says about an agent's work (a cargo, an encargo) without
 * sending it back, or an agent's answer to it (internal/store.Comentario).
 */
export interface Comentario {
  id: number;
  cargoId?: number;
  encargoId?: number;
  answersTo?: number;
  author: string;
  byAgent: boolean;
  body: string;
  createdAt: string;
  answeredAt?: string;
  seenAt?: string;
  about: string;
  app?: string;
  /** An agent's answer to one of this person's comments, not seen yet. */
  new?: boolean;
}

export interface Encargo {
  id: number;
  title: string;
  body: string;
  app?: string;
  runId?: number;
  status: EncargoStatus;
  createdBy: string;
  byAgent: boolean;
  keyName?: string; // the agent that has it
  waitingRun?: number;
  result?: string;
  links: string[];
  comment?: string;
  // The estimator's: how hard (1 to 10), what the platform's AI would
  // spend, why; and who should do it.
  difficulty?: number;
  estimateMicros?: number;
  estimateReason?: string;
  route?: "platform" | "local";
  // Sent to the platform's coding agent, and what it spent on it.
  doNow?: boolean;
  spentMicros?: number;
  /** Its place in the coding agent's queue as a person ordered it; what the agent does on it now ("tool:what"); a person asked it to stop. */
  queuePos?: number;
  doing?: string;
  stopAsked?: boolean;
  /** A person (not the estimator) chose who does it. */
  routeChosen?: boolean;
  /** What the coding agent asks the person, while it is asking. */
  question?: EncargoPregunta;
  /** Pending, and the last thing that changed who has it is an agent giving it back. */
  givenBack?: boolean;
  /** Delivered, in the list: the branch of its work and its pull request (api.EncargoDelivery). */
  delivery?: EncargoDelivery;
  createdAt: string;
  updatedAt: string;
  log?: EncargoLog[];
}

/**
 * Where a delivered encargo's work is: its branch, and its pull request (pull 0 or missing: none). known is false
 * when the forja did not answer, so whether it has one is not known; repo and forja make the links.
 */
export interface EncargoDelivery { branch: string; pull?: number; open?: boolean; merged?: boolean; known: boolean; repo: string; forja?: Forja; choques?: ChoquesEncargo; cola?: IntegrationTurn }

/**
 * What merging one ready (delivered) encargo's branch would do (internal/choques.Encargo, encargo 109): the files where
 * it conflicts with the default branch (it has to be updated first), the other ready encargos of its app it conflicts
 * with and where, the merges not known yet (encargo 0: the default branch; why: why it could not be worked out), and its
 * turn in the order to merge them. despues: the ones before it that it conflicts with; desde: the encargos merged since,
 * that brought its conflict with the default branch; pedido: a person asked its agent to update it.
 */
export interface ChoquesEncargo {
  encargo: number;
  branch: string;
  sha: string;
  main?: string[];
  desde?: number[];
  con?: { encargo: number; branch: string; files: string[] }[];
  sin?: { encargo?: number; why?: string }[];
  clean: boolean;
  turn: number;
  of: number;
  despues?: number[];
  pedido?: { at: string; answered: boolean };
}

/** An app's ready encargos in the order to merge them (internal/choques.Mapa): avances are the encargos merged since some ready ones conflicted with them, which now conflict with the default branch. */
export interface ChoquesMapa {
  mainSha: string;
  encargos: ChoquesEncargo[];
  complete: boolean;
  probado?: string;
  avances?: { encargo: number; ramas: number[] }[];
}

/** A known failure the diagnostician wrote that nobody rated yet, with the run to rate it on. */
export interface UnconfirmedManual { id: number; title: string; runId: number; app: string; at: string }

/** The Ruta's front page (api.Portada): what needs the person, and what goes on meanwhile. */
export interface Portada {
  /** Encargos the coding agent stopped on to ask the person: first on the page. */
  asking: Encargo[];
  /** What agents asked a person's permission for (the coding agent's encargo waits meanwhile). */
  permisos?: PermisoPedido[];
  /** What the infrastructure agent would do and waits for an administrator's yes. */
  infra?: HallazgoInfra[];
  review: Encargo[];
  decide: RutaEntry[];
  yours: RutaEntry[];
  rate: UnconfirmedManual[];
  unanswered: Comentario[];
  unowned: Encargo[];
  /** Encargos an agent took and nothing was heard of for an hour. */
  sinNoticias?: EncargoTrabajo[];
  /** Apps whose default branch's rule, at its last look, misses something (encargo 141). */
  proteger?: string[];
  counts: { withAgents: number; pendientes: number; doneToday: number; vividoNew: number };
  latest: RutaEntry[];
}

/** An environment of the app's rendimiento.yaml (spec.Environment, encargo 158): its settings over production's. */
export interface Environment {
  name: string;
  domain?: string;
  replicas?: number;
  size?: string;
  /** The server of one's own it runs on, over SSH (encargo 163). */
  server?: string;
}

/** A version an environment before production got (store.EnvironmentVersion). Its number is shared with releases. */
export interface EnvironmentVersion {
  ambiente: string;
  number: number;
  runId?: number;
  sha: string;
  images: Record<string, string>;
  promovidaDe?: string;
  createdBy?: string;
  createdAt: string;
}

/** An environment before production as it runs now (platform.EnvironmentState). */
export interface EnvironmentState {
  ambiente: string;
  version?: EnvironmentVersion;
  estado?: "pendiente" | "sana" | "fallida" | "reemplazada";
  mensaje?: string;
  /** Where a promotion takes it ("produccion" from the last). */
  next: string;
  /** A version runs here that the next environment has not run, nor a newer one. */
  promotable: boolean;
  /** The environment's address. */
  url?: string;
  /** The server of one's own it runs on, over SSH (encargo 163). */
  servidor?: string;
  /** The steps of the newest version on its way here (or of the one that runs), from run (its run) to starting. */
  pasos?: PasoAmbiente[];
  run?: number;
  numero?: number;
  /** It runs healthy: every step is done. */
  completo: boolean;
}

/** A step of a version on its way to an environment (platform.Paso). */
export interface PasoAmbiente {
  /** paso: a step of the run (nombre is its id); promover: promoted from nombre; desplegar; arrancar; verificar (production). */
  clave: "paso" | "promover" | "desplegar" | "arrancar" | "verificar";
  nombre?: string;
  estado: "hecho" | "en_curso" | "pendiente" | "fallo" | "saltado";
  detail?: string;
}

/** An app's environments (api.AmbientesVista): the ones before production, and production's release. */
export interface AmbientesVista {
  antes: EnvironmentState[];
  produccion?: Release;
  produccionPasos?: PasoAmbiente[];
  produccionCompleta: boolean;
  produccionUrl?: string;
}

/** Where an app keeps its configuration in git (api.GitOpsVista, encargo 157). In Espejo rendimiento writes each
 *  version it deploys to the repository, as a record: what runs is still decided by rendimiento. In Git manda (encargo
 *  159) the repository decides: what is merged on its branch is what runs. */
export type GitOpsMode = "apagado" | "espejo" | "git";
/** A field of an environment that someone changed by hand, in Git manda (v1alpha1.Desvio). */
export interface DesvioCampo {
  /** Kind/name, as Deployment/web. */
  objeto: string;
  /** A path, as .spec.replicas. */
  campo: string;
  /** Who changed it (kubectl, a field manager). */
  gestor?: string;
  /** Its value in git and the one that runs ("" when it cannot be read simply). */
  git?: string;
  corre?: string;
}
/** One change that git asks for in an environment (platform.Cambio). */
export interface CambioGit {
  ambiente: string;
  /** promover, regresar or ajustes. */
  tipo?: string;
  /** The number running there now (0: none), and the one git names. */
  corre: number;
  git: number;
  /** The environment a promotion comes from. */
  de?: string;
  /** Why this change cannot be made. */
  error?: string;
}
/** What the configuration repository asks for, against what runs (api.GitPlanVista). */
export interface PlanGit {
  commit: string;
  cambios: CambioGit[];
  /** Files that cannot be used, by their path, with why. */
  invalidos?: Record<string, string>;
  /** How many changes it would make: 0 means git and what runs are the same. */
  porActualizar: number;
}
/** The form of the configuration repository (encargo 160): a folder per environment on one branch (the recommended
 *  one), a branch per environment, or a repository per environment. */
export type GitOpsForma = "carpetas" | "ramas" | "repos";
/** Where one environment lives when the default does not fit (store.LugarGitOps): its repository (repos) and branch. */
export interface LugarGitOps {
  repo?: string;
  rama?: string;
}
/** One environment's place in the app's form, and its files (api.SitioVista). */
export interface SitioGitOps {
  ambiente: string;
  forma: GitOpsForma;
  repo: string;
  rama: string;
  dir?: string;
  /** The files: the app's spec, which version runs there (rendimiento writes it) and where it runs. */
  base: string;
  version: string;
  destino: string;
  /** The third-party images of that environment, which Renovate updates (encargo 161). */
  terceros?: string;
}
/** Renovate in the configuration repository (api.RenovateGitVista, encargo 161). */
export interface RenovateGitVista {
  /** Where renovate.json lives: the repository and branch Renovate opens its pull requests against. */
  forma: GitOpsForma;
  repo: string;
  rama: string;
  /** The first environment, and the file Renovate changes there (its terceros.yaml). */
  ambiente: string;
  archivo: string;
  base: string;
  /** The third-party images it updates, and the services whose images rendimiento builds (those move by promotion). */
  terceros: string[];
  propias: string[];
  /** The commit that wrote renovate.json, in the answer to switching it on. */
  commit?: string;
}
/** A pull request rendimiento opened in a configuration repository (gitops.Solicitud). */
export interface SolicitudGit {
  repo: string;
  base: string;
  rama: string;
  numero?: number;
  url?: string;
  /** Why it could not be opened. */
  error?: string;
}
/** One line two branches differ in: "+" only in the branch promoted from, "-" only in the one promoted to. */
export interface LineaDesvio {
  tipo: "+" | "-";
  texto: string;
}
/** What merging one environment's branch into the next one's takes along besides version.yaml (gitops.DesvioRama). */
export interface DesvioRama {
  de: string;
  a: string;
  ramaDe: string;
  ramaA: string;
  archivos: { archivo: string; solo?: "de" | "a"; lineas: LineaDesvio[]; total: number }[];
  lineas: number;
}
export interface GitOpsVista {
  mode: GitOpsMode;
  /** The form of the repository, and where each environment lives when it is not the default (encargo 160). */
  forma: GitOpsForma;
  lugares?: Record<string, LugarGitOps>;
  /** Where each environment's files are in that form, production last. */
  sitios?: SitioGitOps[];
  /** The pull requests a change of form opened (only in the answer to the change). */
  solicitudes?: SolicitudGit[];
  /** owner/name on the app's forja, never the app's own repository. */
  repo: string;
  branch: string;
  /** Where in the repository ("" is its root). */
  folder: string;
  /** The last version written, and the commit it made. */
  lastRelease?: number;
  lastCommit?: string;
  /** Why the last write failed (the deploy never waits for it). */
  lastError?: string;
  lastAt?: string;
  updatedBy?: string;
  /** The version running now (0 before the first). */
  live: number;
  /** In Git manda: the last commit read and applied, why that read had problems, and when. */
  syncCommit?: string;
  syncError?: string;
  syncAt?: string;
  /** In Git manda: the fields changed by hand, by environment. */
  desvio?: Record<string, DesvioCampo[]>;
  /** Whether Renovate covers the configuration repository (only in Git manda), and what it covers (encargo 161). */
  renovate?: boolean;
  renovateGit?: RenovateGitVista;
}

/** One object where an environment deploys that no file in git describes (destino.Ajeno, encargo 162). */
export interface CorreAjeno {
  /** Its Kubernetes kind: CronJob, Deployment, ConfigMap… */
  tipo: string;
  nombre: string;
  imagenes?: string[];
  creado?: string;
  /** A word on what it is: a CronJob's schedule, a Deployment's replicas. Never a value of its variables. */
  detalle?: string;
}

/** What runs in one environment's namespace (platform.CorreAmbiente). */
export interface CorreAmbiente {
  ambiente: string;
  donde: string;
  espacio?: string;
  /** How many objects there are rendimiento's. */
  nuestros: number;
  ajenos?: CorreAjeno[];
  imagenes?: string[];
  notas?: string[];
  /** What its pods ask for, beside what the cluster has. */
  uso?: { cpu: string; memoria: string; pctCpu: number; pctMemoria: number; pods: number };
}

/** A container on this computer that belongs to no project (destino.Suelto). */
export interface CorreSuelto {
  nombre: string;
  imagen: string;
  corriendo: boolean;
  estado?: string;
  /** The app it was made for, when that app is gone. */
  de?: string;
}

/** An adoption whose pull request is open (store.Adopcion). */
export interface CorreAdopcion {
  id: number;
  ambiente: string;
  tipo: string;
  nombre: string;
  /** The entry it adds to rendimiento.yaml. */
  entrada: string;
  numero: number;
  url: string;
  por: string;
  creada: string;
}

/** One thing that asks for attention (platform.AvisoCorre). */
export interface CorreAviso {
  tipo: "seguridad" | "sin-revisar" | "certificado";
  nivel: "ok" | "atencion" | "urgente";
  imagen?: string;
  paquete?: string;
  version?: string;
  ambientes?: string[];
  avisos?: { id: string; resumen?: string; severidad?: string }[];
  /** For sin-revisar: sin-version, consulta, apagado or propias (the images rendimiento built). */
  motivo?: string;
  vence?: string;
  dias?: number;
  k3s?: boolean;
  propias?: number;
}

/** A systemd service that runs on a server of one's own (servidor.ServicioSistema). */
export interface ServicioSistema {
  nombre: string;
  descripcion?: string;
  /** Its sub-state: running, exited… */
  estado: string;
}

/** What runs on a server of one's own besides rendimiento's (destino.CorreServidor, encargo 163). */
export interface CorreServidor {
  servidor: string;
  nuestros: number;
  sueltos?: CorreSuelto[];
  servicios?: ServicioSistema[];
  imagenes?: string[];
}

/** What runs on a server an app's environments run on (platform.CorreEnServidor). */
export interface CorreEnServidor extends CorreServidor {
  ambientes: string[];
  error?: string;
}

/** «What runs there» (platform.CorreVista, encargo 162). */
export interface CorreVista {
  /** cluster, computer, or "" where rendimiento deploys nowhere it can read. */
  donde: "cluster" | "computer" | "";
  ambientes?: CorreAmbiente[];
  sueltos?: CorreSuelto[];
  nuestros?: number;
  /** The servers of one's own the app's environments run on (encargo 163). */
  servidores?: CorreEnServidor[];
  adopciones?: CorreAdopcion[];
  avisos?: CorreAviso[];
  destino: string;
  notas?: string[];
}

/** How an app's default branch is protected on its forja, at its last look (api.ProteccionVista, encargo 141). */
export interface ProteccionVista {
  /**
   * completa; falta: something is missing; sin-reglas: the forja's plan allows no rules for the repository (GitHub's
   * free plan, private repository); pendiente: not looked at yet; sin-forja: its forja cannot say.
   */
  estado: "completa" | "falta" | "sin-reglas" | "pendiente" | "sin-forja";
  proteccion?: { pull: boolean; check: boolean; noForzar: boolean; noBorrar: boolean; sinReglas?: boolean; error?: string; revisada: string };
  /** There is a rule to download and import (GitHub's ruleset). */
  regla: boolean;
  rulesetsUrl?: string;
  /** Where the repository's visibility is changed, when its plan allows no rules. */
  ajustesUrl?: string;
  /** The app's address through rendimiento (/git/<app>). */
  git: string;
}

/** The coding agent's queue (api.Cola). */
/** One thing that happened to an encargo; rama: the branch an avance said. */
export interface EncargoLog { at: string; who: string; what: string; note?: string; permiso?: PermisoId; rama?: string }

/** An encargo an agent outside the platform works on (store.EncargoTrabajo). */
export interface EncargoTrabajo extends Encargo {
  avances: number;
  ultimoAvance?: EncargoLog;
  rama: string;
  ejecucion?: { id: number; status: "queued" | "running" | "succeeded" | "failed" | "cancelled" };
  ultimaNoticia: string;
  /** Nothing heard for 30 minutes: no avance, no wait, no run of its branch. */
  sinNoticias: boolean;
}

export interface Cola {
  mode: CodeAgent;
  concurrency: number;
  now: Encargo[];
  next: Encargo[];
  delivered: Encargo[];
  returned: Encargo[];
  /** What agents outside the platform work on now. */
  fuera?: EncargoTrabajo[];
  spentTodayMicros: number;
  capMicros: number;
}

/** When the person's day began, for "today" (the server's otherwise is the last 24 hours). */
const hoy = () => {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  return encodeURIComponent(d.toISOString().replace(/\.\d{3}Z$/, "Z"));
};

export interface AgentKey {
  id: number;
  name: string;
  canWrite: boolean;
  role: AgentRole;
  apps: string[]; // empty: every app
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  lastUsedAt?: string;
  revokedAt?: string;
  // Whether the agent's model runs in this installation (interno) or
  // outside it (externo): an external key does not see apps whose data
  // does not leave (encargo 120).
  modelo: AgentModelo;
}

export type AgentModelo = "interno" | "externo";

export interface CreatedAgentKey {
  key: AgentKey;
  token: string;
  endpoint: string;
}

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

// ---- the lookout (el vigía, internal/api/vigia.go) ----

/** What a person decided of a finding: nothing yet, an encargo, a Ruta entry, or set aside. */
export type EstadoHallazgo = "nuevo" | "encargo" | "ruta" | "descartado";

/** One thing the lookout saw, with its evidence. Not accionable: a fact, with no work suggested. */
export interface Hallazgo {
  id: number;
  revisionId: number;
  clave: string;
  titulo: string;
  evidencia: string;
  accionable: boolean;
  app?: string;
  estado: EstadoHallazgo;
  decididoPor?: string;
  decididoAt?: string;
  encargoId?: number;
  rutaId?: number;
}

/** One review of a week by the lookout. */
export interface RevisionVigia {
  id: number;
  at: string;
  desde: string;
  pedidaPor?: string;
  estado: "revisando" | "hecha" | "fallida";
  nota?: string;
  proveedor?: string;
  modelo?: string;
  costoMicros: number;
  senales: number;
  hallazgos: Hallazgo[];
}

export interface VigiaView {
  revision?: RevisionVigia;
  ajuste: { encendido: boolean; topeMicros: number; updatedBy?: string; updatedAt?: string };
  gastadoMicros: number;
  disponible: boolean;
}

// ---- delivery (the dashboard's DORA numbers) ----

export interface DeliveryStats {
  deploys: number;
  builds: number;
  buildsSucceeded: number;
  medianBuildSec: number;
  medianLeadSec: number;
  verified: number;
  failedVerify: number;
  autoRollbacks: number;
  incidents: number;
  meanRecoverySec: number;
  deploysPerDay: { day: string; n: number }[];
  activeApps: number;
  changeFailurePct: number;
}

export interface DeliveryWeek {
  start: string;
  deploys: number;
  medianLeadSec: number;
  changeFailurePct?: number;
  incidents: number;
  meanRecoverySec?: number;
}

export interface DeliveryReport {
  days: number;
  timeZone: string;
  current: DeliveryStats;
  previous: DeliveryStats;
  weekly: DeliveryWeek[];
}

// ---- visits (Umami) ----

export type VisitRange = "today" | "yesterday" | "24h" | "7d" | "30d" | "day";

export interface VisitStats {
  pageviews: number;
  visitors: number;
  visits: number;
  bounces: number;
  totalTimeSec: number;
}

export interface VisitPoint { at: string; n: number }
export interface VisitMetric { value: string; n: number }

export interface VisitReport {
  website: { id: string; name: string; domain: string };
  current: VisitStats;
  previous: VisitStats;
  active: number;
  pageviews: VisitPoint[];
  visitors: VisitPoint[];
  paths: VisitMetric[];
  referrers: VisitMetric[];
  countries: VisitMetric[];
  /** The latest visitors of the period, newest first (anonymous: Umami doesn't know who they are). */
  sessions?: VisitSession[];
}

export interface VisitSession {
  id: string;
  country: string;
  region: string;
  city: string;
  browser: string;
  os: string;
  device: string;
  firstAt: string;
  lastAt: string;
  visits: number;
  views: number;
}

/** One thing a visitor did: a page they saw, or an event. */
export interface VisitStep {
  at: string;
  path: string;
  referrer?: string;
  event?: string;
}

export interface Visits {
  configured: boolean;
  range: VisitRange;
  from: string;
  to: string;
  unit: "hour" | "day";
  timeZone: string;
  hosts: string[];
  umamiURL?: string;
  /** Asked with brief=1: each report has only its totals and series. */
  brief?: boolean;
  reports: VisitReport[];
}

export interface DailyVisits {
  timeZone: string;
  dates: string[];
  apps: { app: string; visits: number[]; pageviews: number[] }[];
}

export interface VisitsSummary {
  configured: boolean;
  days: number;
  current: VisitStats;
  previous: VisitStats;
  apps: { app: string; current: VisitStats; previous: VisitStats }[];
  /** rendimiento's own pages: only for an administrator of the platform's organization. */
  platform?: { domain: string; url?: string; current: VisitStats; previous: VisitStats };
}

// ---- reliability (uptime checks) ----

export type ReliabilityRange = "24h" | "7d" | "30d";
export type CheckKind = "internal" | "public";

export interface UptimeBucket { at: string; total: number; ok: number; p50Ms: number; p95Ms: number }

export interface Probe { service: string; kind: CheckKind; at: string; ok: boolean; status?: number; latencyMs: number; error?: string }

export interface UptimeSeries {
  service: string;
  kind: CheckKind;
  total: number;
  ok: number;
  p50Ms: number;
  p95Ms: number;
  buckets: UptimeBucket[];
  last?: Probe;
}

export interface Incident { id: number; service: string; kind: CheckKind; startedAt: string; endedAt?: string; error?: string }

export interface Reliability {
  range: ReliabilityRange;
  since: string;
  bucketSeconds: number;
  series: UptimeSeries[];
  incidents: Incident[];
  releases: { number: number; at: string; sha: string; rollbackOf?: number; verifyStatus?: VerifyStatus }[];
}

export interface Release {
  id: number;
  number: number;
  runId?: number;
  sha: string;
  images: Record<string, string>;
  rollbackOf?: number;
  /** The environment it was promoted from (encargo 158). */
  promovidaDe?: string;
  createdAt: string;
  verifyStatus?: VerifyStatus;
  verifyMessage?: string;
  verifiedAt?: string;
  tasks?: ReleaseTask[];
  tests?: ReleaseTest[];
  /** What was seen when it failed verification is kept (ReleaseEvidence, api.releaseEvidence). */
  evidence?: boolean;
  /** What let it out, in an app with policies (encargo 116): each merge it carries, or that it came out another way. */
  policies?: ReleasePolicy[];
  /** What the platform signed of its images, and the provenance each signature carries (encargo 117). */
  provenance?: ReleaseSignature[];
}
/** Provenance the platform signs into an image (procedencia.Constancia): where it came from and what let it out. */
export interface Provenance {
  app: string;
  commit: string;
  branch?: string;
  run: number;
  release?: number;
  encargos?: { id: number; title?: string; agent?: string }[];
  policies?: string[];
  outsidePolicies?: boolean;
  approvedBy?: string[];
  signed?: string;
  service?: string;
  reference?: string;
}
/** One signature of a release's image (store.FirmaImagen), or why it could not be made. */
export interface ReleaseSignature {
  id: number;
  service?: string;
  image: string;
  provenance?: Provenance;
  error?: string;
  createdAt: string;
}
/** One merge a release carried and the policy that let it out (store.ReleasePolitica), or outside: no policy decided it. */
export interface ReleasePolicy extends PolicyDecision {
  runId?: number;
  branch?: string;
  outside?: boolean;
}

/**
 * What was seen of a release when it failed verification (store.ReleaseEvidence), kept before the rollback removed
 * its pods: each service's new pods with their containers' state and last lines, and the events about them.
 */
export interface ReleaseEvidence {
  capturedAt: string;
  /** The destination: kubernetes, or local (a computer's containers). */
  where: string;
  services: ServiceEvidence[];
  events?: EvidenceEvent[];
  notes?: string[];
  /** Logs were shortened to fit (64 KiB a release). */
  truncated?: boolean;
}

export interface ServiceEvidence {
  name: string;
  replicaSet?: string;
  /** Why its Deployment is not progressing or available. */
  message?: string;
  pods: PodEvidence[];
}

export interface PodEvidence {
  name: string;
  phase: string;
  node?: string;
  conditions?: string[];
  containers: ContainerEvidence[];
}

export interface ContainerEvidence {
  name: string;
  ready: boolean;
  restarts: number;
  state: string;
  reason?: string;
  message?: string;
  exitCode?: number;
  lastReason?: string;
  lastExitCode?: number;
  lastFinishedAt?: string;
  log?: string;
  previousLog?: string;
}

export interface EvidenceEvent {
  at: string;
  type: string;
  reason: string;
  object: string;
  message: string;
  count?: number;
}

/** One of the app's own tests in a release (store.ReleaseTest): its result, and what it may do now. */
export interface ReleaseTest {
  name: string;
  status: "expected" | "unexpected" | "flaky" | "skipped";
  state: "advisory" | "blocking" | "quarantined";
}

/** A post-deploy task of a release: a command run against it once live. */
export interface ReleaseTask {
  name: string;
  /** en-seco: a branch's check, run against the published release (DryRun). */
  stage: "pre-deploy" | "post-deploy" | "en-seco";
  status: "running" | "succeeded" | "failed" | "skipped";
  optional?: boolean;
  message?: string;
  startedAt?: string;
  finishedAt?: string;
}

/** What release verification concluded ("" for releases from before it existed). */
export type VerifyStatus = "" | "verifying" | "passed" | "failed" | "failed-kept" | "skipped" | "superseded" | "blocked";

export interface ResourceNode {
  kind: string;
  name: string;
  health: "Healthy" | "Progressing" | "Degraded" | "Missing";
  info?: string[];
  children?: ResourceNode[];
}

export interface Installation {
  id: number;
  account: { login: string };
}

/** An installation given to an organization other than the platform's (store.OrgInstallation). */
export interface OrgInstallation {
  orgId: number;
  installation: number;
  account: string;
  addedBy: string;
  createdAt: string;
}

export interface Repo {
  id: number;
  full_name: string;
  name: string;
  default_branch: string;
  private: boolean;
  pushed_at: string;
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

/**
 * Calls the API in the reader's language; an error answer becomes an ApiError with the server's message.
 */
/** One piece of a file, sent as it is (the mirror of OSV's dumps, encargo 169): no JSON around it. */
async function enviarPieza(path: string, pieza: Blob): Promise<void> {
  if (sinConexion() && !(await probar(2500))) throw new ApiError(0, t("Without a connection: nothing was sent. Try again when it is back."));
  const res = await fetch(path, {
    method: "PUT",
    headers: { "Accept-Language": lang, "Content-Type": "application/octet-stream" },
    body: pieza,
    credentials: "same-origin",
  }).catch((e: unknown) => {
    if (!(e instanceof DOMException && e.name === "AbortError")) falloDeRed();
    throw e;
  });
  respuesta(res);
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, msg);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  // Without a connection an order is not sent, and never kept to leave later (conexion.ts).
  if (method !== "GET" && sinConexion() && !(await probar(2500))) throw new ApiError(0, t("Without a connection: nothing was sent. Try again when it is back."));
  const res = await fetch(path, {
    method,
    headers: { "Accept-Language": lang, ...(body !== undefined ? { "Content-Type": "application/json" } : {}) },
    body: body !== undefined ? JSON.stringify(body) : undefined,
    credentials: "same-origin",
  }).catch((e: unknown) => {
    if (!(e instanceof DOMException && e.name === "AbortError")) falloDeRed(); // a call called off is not a lost connection
    throw e;
  });
  respuesta(res);
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  const type = res.headers.get("Content-Type") ?? "";
  return (type.includes("json") ? res.json() : res.text()) as Promise<T>;
}

// ---- the libreta: what was asked for an app and whether it is done (libreta.Libreta) ----

/** A line's state, computed by rendimiento (libreta.*): never set by hand. */
export type LibretaStatus = "pedido" | "en_curso" | "listo" | "integrado" | "publicado" | "esperando" | "descartado" | "hecho";

/** One line of an app's libreta: a Ruta entry, an encargo, a pull request of Renovate's, or the app's own tests. */
export interface LibretaItem {
  source: "ruta" | "encargo" | "renovate" | "pruebas";
  id: number;
  kind?: string;
  title: string;
  by?: string;
  byAgent?: boolean;
  agent?: string;
  status: LibretaStatus;
  why?: string;
  reason?: string;
  cargo?: number;
  branch?: string;
  pull?: number;
  run?: number;
  runStatus?: string;
  failed?: string[];
  release?: number;
  at: string;
  doneAt?: string;
  progress?: { done: number; of: number };
  tests?: string[];
}

export interface Libreta {
  defaultBranch: string;
  items: LibretaItem[];
  github: boolean;
}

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
  base?: { sha: string; at: string }; // where it left the default branch
  behind?: boolean; // the default branch moved since
  conflicts?: boolean; // absent: not known
  encargo?: number;
  run?: AbiertaRun;
  moved: string;
  dormant?: boolean;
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

/** What its run checked en seco against the copy. */
export interface CopiaDry {
  running?: boolean;
  failed?: boolean;
  passed: number;
  total: number;
  names?: string[]; // the checks that did not pass
}

/** Where a memory was read: what the pods use, what they ask for, or both among several copies. */
export type MemoryFrom = "usage" | "requests" | "mixed";

/** One live copy: a pull request's, or a short one made only for a run's checks en seco. */
export interface CopiaLive {
  name: string;
  pull?: number;
  short?: boolean;
  title?: string;
  author?: string;
  bot?: boolean;
  url?: string;
  branch?: string;
  sha?: string;
  run?: number;
  health: string; // Healthy, Progressing, Degraded, WaitingForBuild...
  message?: string;
  tests?: CopiaTests;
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

/** An app's copies: its previews: settings, the live ones, those deleted in the last 7 days, the memory they hold. */
export interface Copias {
  previews?: { keep: number; max: number; data: string; maxKeep: number; extend: number };
  where: "cluster" | "computer";
  live: CopiaLive[];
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

/** Who a line of the work board waits for (mesa.Group*). */
export type MesaGroup = "you" | "working" | "spare" | "today";

/** A line of an app's work board (mesa.Line): a branch with its pull request, its last run and its encargos. */
export interface MesaLine {
  group: MesaGroup;
  why: "passed" | "blocked" | "conflict" | "failed" | "cancelled" | "untested" | "review" | "running" | "taken" | "copy" | "stale" | "merged";
  branch?: string;
  pull?: number;
  pullTitle?: string;
  pullOpen?: boolean;
  run?: number;
  runStatus?: string;
  failed?: string[];
  release?: number;
  encargos?: { id: number; title: string; status: string }[];
  agent?: string;
  copyOf?: number;
  at: string;
}

/** An app's work board; github is false when GitHub did not answer. */
export interface Mesa {
  lines: MesaLine[];
  github: boolean;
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

export const api = {
  inicio: () => request<InicioView>("GET", "/api/inicio"),
  guardarInicio: (secciones: SeccionInicio[]) => request<InicioView>("PUT", "/api/inicio", { secciones }),
  inicioDeSiempre: () => request<InicioView>("DELETE", "/api/inicio"),
  fijarInicio: (secciones: SeccionInicio[]) => request<InicioView>("PUT", "/api/inicio/predeterminado", { secciones }),
  inicioDeFabrica: () => request<InicioView>("DELETE", "/api/inicio/predeterminado"),
  summary: () => request<SummaryView>("GET", "/api/summary"),
  redoSummary: (day: string) => request<void>("POST", "/api/summary/redo", { day }),
  // Whether the interface notes its use is learnt here, with who is signed in (uso.ts reads it).
  me: () => request<Me>("GET", "/api/me").then((me) => { session.uso = !!me.uso && !me.demo; return me; }),
  alEquipo: () => request<AlEquipo>("GET", "/api/al-equipo"),
  escribirAlEquipo: (texto: string) => request<AlEquipo>("POST", "/api/al-equipo", { texto }),
  respuestasDelEquipo: () => request<{ sinVer: number }>("GET", "/api/al-equipo/sin-ver"),
  opiniones: () => request<Opinion[]>("GET", "/api/opiniones"),
  opinion: (id: number) => request<OpinionDetalle>("GET", `/api/opiniones/${id}`),
  cambiarOpinion: (id: number, c: { clase?: ClaseOpinion; estado?: "por_revisar" | "descartado"; grupo?: number; borrador?: string }) =>
    request<OpinionDetalle>("PUT", `/api/opiniones/${id}`, c),
  reclasificarOpinion: (id: number) => request<void>("POST", `/api/opiniones/${id}/reclasificar`, {}),
  pasarOpinionALaRuta: (id: number) => request<OpinionDetalle>("POST", `/api/opiniones/${id}/ruta`, {}),
  responderOpinion: (id: number, respuesta: string) => request<OpinionDetalle>("POST", `/api/opiniones/${id}/respuesta`, { respuesta }),
  opinionesPorRevisar: () => request<{ porRevisar: number }>("GET", "/api/opiniones/cuenta"),
  /** A comment for the team from the public form (decision 145); received only where señales are. */
  enviarComentario: (c: { texto: string; correo: string; nombre: string; idioma: string; sitio: string }) =>
    request<{ id: number }>("POST", "/api/senales/comentarios", c),
  orgs: () => request<Org[]>("GET", "/api/orgs"),
  createOrg: (slug: string, name: string) => request<Org>("POST", "/api/orgs", { slug, name }),
  switchOrg: (id: number) => request<void>("POST", `/api/orgs/${id}/switch`),
  members: () => request<Member[]>("GET", "/api/members"),
  ia: () => request<IAView>("GET", "/api/ia"),
  iaCuentas: (days: number) => request<CuentasView>("GET", `/api/ia/cuentas?days=${days}`),
  diagnosis: (run: number, lang?: string) => request<Diagnosis>("GET", `/api/runs/${run}/diagnosis${lang ? `?lang=${lang}` : ""}`),
  askDiagnosis: (run: number) => request<void>("POST", `/api/runs/${run}/diagnosis`),
  runFix: (run: number) => request<FixOffer>("GET", `/api/runs/${run}/fix`),
  startFix: (run: number) => request<{ fix: string }>("POST", `/api/runs/${run}/fix`),
  addFix: (run: number) => request<{ branch: string; link: string }>("POST", `/api/runs/${run}/fix/add`),
  fixLog: (run: number, fix: number) => request<string>("GET", `/api/runs/${run}/fixes/${fix}/log`),
  judgeDiagnosis: (run: number, useful: boolean, cause = "") =>
    request<{ feedback: string; rutaEntry: number }>("POST", `/api/runs/${run}/diagnosis/feedback`, { useful, cause }),
  saveIA: (v: { provider: AIProvider; kind?: string; baseUrl?: string; model?: string; capDollars: number; key?: string; removeKey?: boolean; autoDiagnose?: boolean; escalateTo?: string; escalateLimit?: number; encargoAutoDollars?: number; codeAgent?: CodeAgent; codeConcurrency?: number; codeRun?: boolean; estimateLearn?: boolean; autoEncargo?: AutoEncargo; relevo?: boolean; relevoActivaMin?: number; relevoPlazoMin?: number }) =>
    request<IAView>("PUT", "/api/ia", v),
  testIA: (prompt: string) => request<IAAnswer>("POST", "/api/ia/test", { prompt }),
  iaOrgs: () => request<IAOrgs>("GET", "/api/ia/orgs"),
  probeLocal: (url: string, model: string) => request<LocalProbe>("POST", "/api/ia/local/probe", { url, model }),
  localModel: () => request<LocalModelView>("GET", "/api/ia/local"),
  saveLocalModel: (url: string, model: string) => request<LocalModelView>("PUT", "/api/ia/local", { url, model }),
  setIAAllowance: (org: number, dollars: number) => request<IACapView>("PUT", `/api/ia/orgs/${org}/allowance`, { dollars }),
  setIACap: (dollars: number) => request<IACapView>("PUT", "/api/ia/cap", { dollars }),
  setMember: (login: string, role: MemberRole) => request<Member[]>("PUT", `/api/members/${encodeURIComponent(login)}`, { role }),
  removeMember: (login: string) => request<void>("DELETE", `/api/members/${encodeURIComponent(login)}`),
  demoLinks: () => request<DemoLink[]>("GET", "/api/demo-links"),
  createDemoLink: (note: string, days: number) => request<DemoLink>("POST", "/api/demo-links", { note, days }),
  deleteDemoLink: (id: number) => request<void>("DELETE", `/api/demo-links/${id}`),
  logout: () => request<void>("POST", "/api/auth/logout"),
  setupStatus: () => request<{ configured: boolean; appSlug?: string; installURL?: string; book?: { en?: string; es?: string }; activity?: boolean; tokenCommand?: string;
    /** The GitLabs, Bitbucket workspaces, Forgejos, OpenID Connect providers and LDAP directories one can sign in with, besides GitHub
     * (host is a workspace's slug for Bitbucket, the connection's name for a provider or a directory). */
    signIn?: { forja: SignInKind; id: number; host: string }[];
    /** Whether "Sign in with GitHub" leads anywhere: the GitHub App is set up. Older servers leave it out. */
    github?: boolean;
    /** Where people without access write (CONTACT_EMAIL): someone who signs in without access is shown it. */
    contact?: string;
    /** This is the product site (rendimiento.ai, PRODUCT_SITE): its own welcome page and «What's coming». */
    productSite?: boolean;
    /** The setup page's state, while the platform is not installed (internal/api/instalar.go). */
    install?: InstallState }>("GET", "/api/setup/status"),
  /** Install, step 1: the setup token opens an install session in this browser. */
  setupToken: (token: string) => request<void>("POST", "/api/setup/token", { token }),
  /** Install, step 2: a GitLab or a Bitbucket workspace, with the install session instead of an administrator's. */
  setupGitLab: (baseUrl: string, applicationId: string, applicationSecret: string) =>
    request<{ authorizeUrl: string }>("POST", "/api/setup/gitlab", { baseUrl, applicationId, applicationSecret }),
  setupBitbucket: (workspace: string, consumerKey: string, consumerSecret: string) =>
    request<{ authorizeUrl: string }>("POST", "/api/setup/bitbucket", { workspace, consumerKey, consumerSecret }),
  setupForgejo: (baseUrl: string, clientId: string, clientSecret: string) =>
    request<{ authorizeUrl: string }>("POST", "/api/setup/forgejo", { baseUrl, clientId, clientSecret }),
  publicActivity: () => request<PublicActivity>("GET", "/api/public/activity"),
  /** The accounts this organization creates apps from, and those its administrator could connect (the App on their own GitHub account). */
  installations: () => request<{ installations: Installation[]; connectable: Installation[]; installURL: string }>("GET", "/api/installations"),
  connectInstallation: (id: number) => request<Installation>("POST", `/api/installations/${id}/connect`),
  disconnectInstallation: (id: number) => request<void>("DELETE", `/api/installations/${id}`),
  /** For the operators: every installation of the App and the organizations it is given to. */
  orgInstallations: () => request<{ installations: Installation[]; given: OrgInstallation[]; orgs: Org[]; installURL: string }>("GET", "/api/org-installations"),
  giveInstallation: (installation: number, org: number) => request<void>("PUT", `/api/org-installations/${installation}`, { org }),
  takeInstallation: (installation: number, org: number) => request<void>("DELETE", `/api/org-installations/${installation}?org=${org}`),
  repos: (installation: number) => request<Repo[]>("GET", `/api/installations/${installation}/repos`),
  zones: () => request<string[]>("GET", "/api/zones"),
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
  mercado: () => request<{ enabled: boolean; org?: string; puestos: Puesto[] }>("GET", "/api/mercado"),
  previewPagina: (pagina: Pagina, dominio?: string) => request<{ html: string }>("POST", "/api/mercado/preview", { pagina, dominio }),
  openPuesto: (pagina: Pagina, dominio: string) => request<App>("POST", "/api/mercado", { pagina, dominio }),
  puesto: (app: string) => request<{ puesto: Puesto; pagina: Pagina; dominio: string; repo: string }>("GET", `/api/mercado/${app}`),
  savePuesto: (app: string, pagina: Pagina) => request<void>("PUT", `/api/mercado/${app}`, { pagina }),
  apps: () => request<App[]>("GET", "/api/apps"),
  app: (name: string) => request<App>("GET", `/api/apps/${name}`),
  deleteImpact: (name: string) =>
    request<{ namespace: string; volumes: string[]; secrets: string[]; adopted: boolean; sharedNamespace: boolean }>("GET", `/api/apps/${name}/impact`),
  disconnectApp: (name: string) => request<void>("POST", `/api/apps/${name}/disconnect?confirm=${encodeURIComponent(name)}`),
  deleteApp: (name: string) => request<void>("DELETE", `/api/apps/${name}?confirm=${encodeURIComponent(name)}`),
  runs: (app: string) => request<Run[]>("GET", `/api/apps/${app}/runs`),
  nodos: (app: string) => request<NodosDeApp>("GET", `/api/apps/${app}/nodos`),
  caminos: (app: string) => request<Caminos>("GET", `/api/apps/${app}/caminos`),
  abiertas: (app: string) => request<Abiertas>("GET", `/api/apps/${app}/abiertas`),
  choques: (app: string) => request<ChoquesMapa>("GET", `/api/apps/${app}/choques`),
  copias: (app: string) => request<Copias>("GET", `/api/apps/${app}/copias`),
  alDia: (app: string) => request<AlDiaView>("GET", `/api/apps/${app}/al-dia`),
  ponerAlDia: (app: string, id: number) => request<{ encargo: number }>("POST", `/api/apps/${app}/al-dia/${id}/poner`),
  retenciones: (app: string) => request<{ retenciones: Retencion[] }>("GET", `/api/apps/${app}/retenciones`),
  retener: (app: string, r: RetenerIn) => request<RetencionHecha>("POST", `/api/apps/${app}/retenciones`, r),
  fijadas: (runId: number) => request<{ fijadas: PaqueteCambio[] }>("GET", `/api/runs/${runId}/fijadas`),
  /** A run's security review (encargo 167): null when it has none. */
  seguridadDeRun: (runId: number) => request<SeguridadVista>("GET", `/api/runs/${runId}/seguridad`),
  /** The newest security review of the app's default branch, and every pass. */
  seguridad: (app: string) => request<SeguridadVista>("GET", `/api/apps/${app}/seguridad`),
  /** Lets a run's findings that stop it through, saying why (all of them when huellas is empty): the run goes again. */
  dejarPasar: (app: string, d: { runId: number; huellas?: string[]; razon: string }) => request<{ pases: PaseSeguridad[] | null; run?: Run | null; note?: string }>("POST", `/api/apps/${app}/seguridad/pases`, d),
  levantarPase: (app: string, id: number) => request<{ ok: boolean }>("POST", `/api/apps/${app}/seguridad/pases/${id}/levantar`),
  /** The apps whose default branch's newest review stops the deploy, for the bell. */
  seguridadDetenidas: () => request<{ detenidas: { app: string; runId: number; detienen: number }[] }>("GET", "/api/seguridad/detenidas"),
  avisosSeguridad: (todos = false) => request<AvisoSeguridad[]>("GET", `/api/seguridad/avisos${todos ? "?todos=1" : ""}`),
  mandarSeguridad: (id: number) => request<{ encargos: number[]; costoMicros: number }>("POST", `/api/seguridad/avisos/${id}/mandar`),
  desplegarSeguridad: (id: number) => request<{ desplegadas: DesplegadaSeg[] }>("POST", `/api/seguridad/avisos/${id}/desplegar`),
  descartarSeguridad: (id: number, razon: string) => request<void>("POST", `/api/seguridad/avisos/${id}/descartar`, { razon }),
  vigilarSeguridad: () => request<{ nuevos: number }>("POST", "/api/seguridad/vigilar"),
  levantarRetencion: (app: string, id: number, razon: string) => request<RetencionHecha>("POST", `/api/apps/${app}/retenciones/${id}/levantar`, { razon }),
  alDiaAjustes: () => request<AlDiaAjustes>("GET", "/api/ia/al-dia"),
  putAlDiaAjustes: (a: AlDiaAjustes) => request<AlDiaAjustes>("PUT", "/api/ia/al-dia", a),
  /** Makes the copy again with its branch's last commit whose run passed (restarts it when that is the one it runs). */
  rehacerCopia: (app: string, pull: number) => request<{ run: number; restarted?: boolean }>("POST", `/api/apps/${app}/copias/${pull}/rehacer`),
  /** Keeps the copy 3 more days, up to previews' most. */
  extenderCopia: (app: string, pull: number) => request<{ deletesOn: string }>("POST", `/api/apps/${app}/copias/${pull}/extender`),
  /** Deletes the copy now; the next push to its branch makes it again. */
  borrarCopia: (app: string, pull: number) => request<void>("DELETE", `/api/apps/${app}/copias/${pull}`),
  branchKinds: (app: string) => request<BranchKinds>("GET", `/api/apps/${app}/branch-kinds`),
  mesa: (app: string) => request<Mesa>("GET", `/api/apps/${app}/mesa`),
  libreta: (app: string) => request<Libreta>("GET", `/api/apps/${app}/libreta`),
  anotarPedido: (app: string, p: { title: string; body: string }) => request<RutaEntry>("POST", `/api/apps/${app}/libreta`, p),
  /** Sets a request of the libreta aside with its reason; an empty reason takes it up again. */
  descartarPedido: (app: string, id: number, reason: string) => request<RutaEntry>("POST", `/api/apps/${app}/libreta/${id}/discard`, { reason }),
  closeSpare: (app: string, branch: string) => request<void>("POST", `/api/apps/${app}/mesa/close`, { branch }),
  mesaCounts: () => request<{ app: string; you: number }[]>("GET", "/api/mesa"),
  triggerRun: (app: string, branch?: string) => request<Run>("POST", `/api/apps/${app}/runs`, { branch }),
  releases: (app: string) => request<Release[]>("GET", `/api/apps/${app}/releases`),
  releaseTaskLog: (app: string, release: number, task: string) => request<string>("GET", `/api/apps/${app}/releases/${release}/tasks/${encodeURIComponent(task)}/log`),
  releaseEvidence: (app: string, release: number) => request<ReleaseEvidence>("GET", `/api/apps/${app}/releases/${release}/evidence`),
  delivery: () => request<DeliveryReport>("GET", "/api/stats/delivery"),
  dailyVisits: () => request<DailyVisits>("GET", "/api/stats/visits?daily=1"),
  visitsSummary: () => request<VisitsSummary>("GET", "/api/stats/visits"),
  visits: (app: string, range: VisitRange, day?: string) =>
    request<Visits>("GET", `/api/apps/${app}/visits?${range === "day" && day ? `day=${day}` : `range=${range}`}`),
  /** Only the totals and the chart's series (no top lists or visitors): what an app's page shows above its tabs and on its overview, two of Umami's queries instead of eight. */
  visitsBrief: (app: string, range: "24h" | "7d") => request<Visits>("GET", `/api/apps/${app}/visits?range=${range}&brief=1`),
  visitActivity: (app: string, site: string, session: string, from: string, to: string) =>
    request<VisitStep[]>("GET", `/api/apps/${app}/visits/${encodeURIComponent(site)}/sessions/${encodeURIComponent(session)}?from=${Date.parse(from)}&to=${Date.parse(to)}`),
  problems: (opts: { app?: string; dismissed?: boolean } = {}) =>
    request<ProblemList>("GET", `/api/problems?app=${encodeURIComponent(opts.app ?? "")}${opts.dismissed ? "&dismissed=1" : ""}`),
  problemCount: () => request<{ open: number }>("GET", "/api/problems/count"),
  dismissProblem: (id: number) => request<void>("POST", `/api/problems/${id}/dismiss`),
  seReparan: () => request<SeRepara[]>("GET", "/api/problems/se-reparan"),
  ponerSeRepara: (mensaje: string, seRepara: boolean) => request<SeRepara[]>("PUT", "/api/problems/se-reparan", { mensaje, seRepara }),
  vigia: () => request<VigiaView>("GET", "/api/vigia"),
  vigiaNuevos: () => request<{ nuevos: number }>("GET", "/api/vigia/nuevos"),
  revisarVigia: () => request<{ id: number }>("POST", "/api/vigia/revisar"),
  putVigia: (encendido: boolean, topeDolares: number) => request<VigiaView>("PUT", "/api/vigia", { encendido, topeDolares }),
  decidirHallazgo: (id: number, que: "encargo" | "ruta" | "descartar") => request<Hallazgo>("POST", `/api/vigia/hallazgos/${id}/${que}`),
  registro: (f: LogFilter) =>
    request<LogPage>("GET", `/api/registro?${new URLSearchParams(Object.entries(f).filter(([, v]) => v).map(([k, v]) => [k, String(v)]))}`),
  ruta: (opts: { kind?: string; q?: string } = {}) =>
    request<RutaEntry[]>("GET", `/api/ruta?kind=${encodeURIComponent(opts.kind ?? "")}&q=${encodeURIComponent(opts.q ?? "")}`),
  addRuta: (e: RutaInput) => request<RutaEntry>("POST", "/api/ruta", e),
  updateRuta: (id: number, e: RutaInput) => request<RutaEntry>("PUT", `/api/ruta/${id}`, e),
  archiveRuta: (id: number) => request<void>("POST", `/api/ruta/${id}/archive`),
  /** By to-do: its branches, who has it, and what to confirm («¿Ya quedaron?»). */
  rutaEstado: () => request<Record<string, EstadoPendiente>>("GET", "/api/ruta/estado"),
  rutaAhora: () => request<AhoraLlave[]>("GET", "/api/ruta/ahora"),
  /** A person's «Sigue abierto»: out of «¿Ya quedaron?» until another of its branches is merged. */
  sigueAbierto: (id: number) => request<void>("POST", `/api/ruta/${id}/sigue-abierto`),
  ayudante: () => request<AyudanteView>("GET", "/api/ayudante"),
  buscar: () => request<IndiceBuscable>("GET", "/api/buscar"),
  preguntarAyudante: (texto: string, pagina: string, ia?: AIProvider) =>
    request<{ pregunta: AyudanteMensaje; respuesta: AyudanteMensaje }>("POST", "/api/ayudante", { texto, pagina, ia }),
  platica: (id: number) => request<PlaticaView>("GET", `/api/ruta/${id}/platica`),
  platicar: (id: number, texto: string, continuar = false) => request<PlaticaView>("POST", `/api/ruta/${id}/platica`, { texto, continuar }),
  platicaIA: (id: number, ia: PlaticaIAId) => request<PlaticaView>("PUT", `/api/ruta/${id}/platica/ia`, { ia }),
  platicaIdea: (id: number, idea: string) => request<PlaticaView>("PUT", `/api/ruta/${id}/platica/idea`, { idea }),
  proponerEncargos: (id: number) => request<PropuestaView>("POST", `/api/ruta/${id}/platica/propuesta`, {}),
  encargosDePlatica: (id: number, input: PlaticaEncargosInput) => request<PlaticaEncargosView>("POST", `/api/ruta/${id}/platica/encargos`, input),
  platicaTope: () => request<{ capMicros: number }>("GET", "/api/ia/platica"),
  putPlaticaTope: (dollars: number) => request<{ capMicros: number }>("PUT", "/api/ia/platica", { dollars }),
  rutaActivity: () => request<{ cargos: Cargo[]; actions: AgentAction[] }>("GET", "/api/ruta/activity"),
  bitacora: (f: { quien?: string; accion?: string; app?: string; antes?: number }) =>
    request<BitacoraRow[]>("GET", `/api/bitacora?${new URLSearchParams(Object.entries(f).filter(([, v]) => v).map(([k, v]) => [k, String(v)]))}`),
  verificarBitacora: () => request<BitacoraCheck>("GET", "/api/bitacora/verificar"),
  senales: () => request<SenalesView>("GET", "/api/senales/estado"),
  uso: (dias: number) => request<UsoView>("GET", `/api/uso?dias=${dias}`),
  usoEtapas: (dias: number) => request<EtapasView>("GET", `/api/uso/etapas?dias=${dias}`),
  putUso: (encendido: boolean, dias: number) => request<UsoView>("PUT", `/api/uso?dias=${dias}`, { encendido }),
  putSenales: (cambio: { encendidas?: boolean; avisoVisto?: boolean }) => request<SenalesView>("PUT", "/api/senales/estado", cambio),
  instalaciones: () => request<Instalacion[]>("GET", "/api/senales/instalaciones"),
  marcarEquipo: (id: string, equipo: boolean) => request<void>("PUT", `/api/senales/instalaciones/${id}/equipo`, { equipo }),
  aprobaciones: (pendientes = false, lang = "") =>
    request<Aprobacion[]>("GET", `/api/aprobaciones?${pendientes ? "pendientes=1&" : ""}lang=${encodeURIComponent(lang)}`),
  decidirAprobacion: (id: number, aprobar: boolean, comentario = "") =>
    request<Aprobacion>("POST", `/api/aprobaciones/${id}/decidir`, { aprobar, comentario }),
  agentKeys: () => request<AgentKey[]>("GET", "/api/agent-keys"),
  /**
   * The most recently changed encargos: the open ones (all: also reviewed and dropped), at most limit (100 when none);
   * entregas: where each delivered one's work is (it may ask the forja, so only the Encargos page asks).
   */
  encargos: (all = false, limit?: number, entregas = false) => {
    const q = new URLSearchParams();
    if (all) q.set("all", "1");
    if (limit) q.set("limit", String(limit));
    if (entregas) q.set("entregas", "1");
    const qs = q.toString();
    return request<Encargo[]>("GET", `/api/encargos${qs ? `?${qs}` : ""}`);
  },
  encargo: (id: number) => request<Encargo>("GET", `/api/encargos/${id}`),
  createEncargo: (e: { title: string; body: string; app?: string; runId?: number }) => request<Encargo>("POST", "/api/encargos", e),
  reviewEncargo: (id: number, accept: boolean, comment = "") => request<Encargo>("POST", `/api/encargos/${id}/review`, { accept, comment }),
  pedirActualizar: (id: number) => request<Comentario>("POST", `/api/encargos/${id}/actualizar`),
  cancelEncargo: (id: number, reason?: string) => request<Encargo>("POST", `/api/encargos/${id}/cancel`, reason ? { reason } : undefined),
  /** A person lets go of an agent's encargo, pending again for another agent. */
  soltarEncargo: (id: number, reason?: string) => request<Encargo>("POST", `/api/encargos/${id}/soltar`, reason ? { reason } : undefined),
  setEncargoApp: (id: number, app: string) => request<Encargo>("POST", `/api/encargos/${id}/app`, { app }),
  stopEncargo: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/stop`),
  answerEncargo: (id: number, answer: string) => request<Encargo>("POST", `/api/encargos/${id}/answer`, { answer }),
  passEncargo: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/pass`),
  permisos: () => request<PermisosView>("GET", "/api/permisos"),
  savePermisos: (sujeto: string, permisos: Pick<Permiso, "permiso" | "modo" | "apps">[]) =>
    request<PermisoSujeto>("PUT", `/api/permisos/${encodeURIComponent(sujeto)}`, { permisos }),
  quitarPermiso: (id: number) => request<void>("DELETE", `/api/permisos/dados/${id}`),
  answerPermiso: (id: number, answer: PermisoRespuesta) => request<{ pedido: PermisoPedido; dado?: PermisoDado | null; faltan?: number }>("POST", `/api/permisos/pedidos/${id}`, { answer }),
  guardarRegla: (r: Omit<PermisoRegla, "id"> & { id?: number }) =>
    r.id ? request<PermisoRegla>("PUT", `/api/permisos/reglas/${r.id}`, r) : request<PermisoRegla>("POST", "/api/permisos/reglas", r),
  borrarRegla: (id: number) => request<void>("DELETE", `/api/permisos/reglas/${id}`),
  simularPermisos: (sujeto: string, app: string, rama: string) =>
    request<{ sujeto: string; app: string; rama: string; acciones: PermisoSimulado[] }>("GET",
      `/api/permisos/simular?sujeto=${encodeURIComponent(sujeto)}&app=${encodeURIComponent(app)}&rama=${encodeURIComponent(rama)}`),
  cola: () => request<Cola>("GET", `/api/encargos/cola?hoy=${hoy()}`),
  reorderCola: (ids: number[]) => request<Cola>("POST", `/api/encargos/cola/orden?hoy=${hoy()}`, { ids }),
  portada: () => request<Portada>("GET", `/api/ruta/portada?hoy=${hoy()}`),
  /** note: what the person tells the agent that does it (optional). */
  routeEncargo: (id: number, route: "platform" | "local", note?: string) => request<Encargo>("POST", `/api/encargos/${id}/route`, { route, note: note || undefined }),
  /** notes: what the person tells the coding agent about each one, by id (optional). */
  doEncargos: (ids: number[], notes?: Record<number, string>) => request<{ sent: number }>("POST", "/api/encargos/do", { ids, notes }),
  setAppAutoEncargo: (app: string, mode: AutoEncargo | "") => request<void>("PUT", `/api/apps/${app}/auto-encargo`, { mode }),
  setAppAutoMerge: (app: string, on: boolean, any: boolean) => request<void>("PUT", `/api/apps/${app}/auto-merge`, { on, any }),
  setAppIntegrationQueue: (app: string, on: boolean) => request<void>("PUT", `/api/apps/${app}/integration-queue`, { on }),
  gitops: (app: string) => request<GitOpsVista>("GET", `/api/apps/${app}/gitops`),
  setGitOps: (
    app: string,
    g: { mode: GitOpsMode; repo: string; branch: string; folder: string; forma: GitOpsForma; lugares: Record<string, LugarGitOps> },
  ) => request<GitOpsVista>("PUT", `/api/apps/${app}/gitops`, g),
  exportGitOps: (app: string) => request<GitOpsVista>("POST", `/api/apps/${app}/gitops/export`),
  /** Switches Renovate in the configuration repository (encargo 161): on writes renovate.json there. */
  setRenovateGit: (app: string, renovate: boolean) => request<GitOpsVista>("PUT", `/api/apps/${app}/gitops/renovate`, { renovate }),
  /** What Git manda would change: with a repository not saved yet, or the saved one. */
  vistaPreviaGit: (app: string, g?: { repo: string; branch: string; folder: string; forma?: GitOpsForma; lugares?: Record<string, LugarGitOps> }) =>
    request<PlanGit>(
      "GET",
      `/api/apps/${app}/gitops/vista-previa` +
        (g
          ? `?${new URLSearchParams({ repo: g.repo, branch: g.branch, folder: g.folder, forma: g.forma ?? "", lugares: JSON.stringify(g.lugares ?? {}) })}`
          : ""),
    ),
  /** Opens the pull request that promotes to amb the version of the environment before it (encargo 160). */
  promoverEnGit: (app: string, amb: string) => request<SolicitudGit>("POST", `/api/apps/${app}/gitops/promover/${encodeURIComponent(amb)}`),
  /** What merging each environment's branch into the next one's takes along, for the form ramas. */
  desvioRamas: (app: string) => request<DesvioRama[]>("GET", `/api/apps/${app}/gitops/desvio-ramas`),
  sincronizarGit: (app: string) => request<PlanGit>("POST", `/api/apps/${app}/gitops/sincronizar`),
  regresarDesvio: (app: string, amb: string) => request<void>("POST", `/api/apps/${app}/gitops/desvio/${encodeURIComponent(amb)}/regresar`),
  guardarDesvio: (app: string, amb: string) => request<{ url: string }>("POST", `/api/apps/${app}/gitops/desvio/${encodeURIComponent(amb)}/guardar`),
  /** What runs where the app deploys, beside what git describes (encargo 162). Read only. */
  corre: (app: string) => request<CorreVista>("GET", `/api/apps/${app}/corre`),
  /** Opens the pull request that adds one object found outside git to the app's rendimiento.yaml. */
  adoptarCorre: (app: string, ambiente: string, tipo: string, nombre: string) => request<CorreAdopcion>("POST", `/api/apps/${app}/corre/adoptar`, { ambiente, tipo, nombre }),
  /** Removes a container that belongs to no project; confirmar is its name, typed. Platform administrators. */
  quitarSuelto: (nombre: string, confirmar: string) => request<void>("POST", `/api/corre/contenedores/${encodeURIComponent(nombre)}/quitar`, { confirmar }),
  setAppSoloLocal: (app: string, on: boolean) => request<void>("PUT", `/api/apps/${app}/solo-local`, { on }),
  setIAAgentes: (agentes: Record<string, string>) => request<void>("PUT", "/api/ia/agentes", { agentes }),
  proteccion: (app: string) => request<ProteccionVista>("GET", `/api/apps/${app}/proteccion`),
  revisarProteccion: (app: string) => request<ProteccionVista>("POST", `/api/apps/${app}/proteccion`),
  reglaProteccionURL: (app: string) => `/api/apps/${app}/proteccion/regla`,
  appAccess: (app: string) => request<AppAccess>("GET", `/api/apps/${app}/members`),
  setAppList: (app: string, list: boolean) => request<AppAccess>("PUT", `/api/apps/${app}/members`, { list }),
  setAppMember: (app: string, login: string, role: MemberRole) => request<AppAccess>("PUT", `/api/apps/${app}/members/${encodeURIComponent(login)}`, { role }),
  removeAppMember: (app: string, login: string) => request<AppAccess>("DELETE", `/api/apps/${app}/members/${encodeURIComponent(login)}`),
  reestimateEncargo: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/estimate`),
  comentarios: () => request<Comentario[]>("GET", "/api/comentarios"),
  comentar: (c: { cargoId?: number; encargoId?: number; body: string }) => request<Comentario>("POST", "/api/comentarios", c),
  respuestas: () => request<Comentario[]>("GET", "/api/comentarios/respuestas"),
  verRespuestas: (ids: number[]) => request<void>("POST", "/api/comentarios/vistos", { ids }),
  createAgentKey: (k: { name: string; role: AgentRole; apps: string[]; days: number; modelo: AgentModelo }) => request<CreatedAgentKey>("POST", "/api/agent-keys", k),
  setAgentKeyModelo: (id: number, modelo: AgentModelo) => request<void>("PUT", `/api/agent-keys/${id}/modelo`, { modelo }),
  revokeAgentKey: (id: number) => request<void>("DELETE", `/api/agent-keys/${id}`),
  reliability: (app: string, range: ReliabilityRange) => request<Reliability>("GET", `/api/apps/${app}/reliability?range=${range}`),
  rollback: (app: string, release: number) => request<Release>("POST", `/api/apps/${app}/rollback`, { release }),
  ambientes: (app: string) => request<AmbientesVista>("GET", `/api/apps/${app}/ambientes`),
  promover: (app: string, ambiente: string, number: number) =>
    request<{ ambiente: string; number: number }>("POST", `/api/apps/${app}/ambientes/${ambiente}/promover`, { number }),
  resources: (app: string) => request<ResourceNode>("GET", `/api/apps/${app}/resources`),
  secretKeys: (app: string, secret: string) =>
    request<{ keys: string[] }>("GET", `/api/apps/${app}/secrets/${secret}`),
  // Keys sent are added or replaced, the others stay; null removes a key.
  putSecret: (app: string, secret: string, data: Record<string, string | null>) =>
    request<void>("PUT", `/api/apps/${app}/secrets/${secret}`, data),
  /** The secrets the app reads and whether each has its preview variant (X-preview), the one its copies get as X. Names only. */
  previewSecrets: (app: string) => request<PreviewSecrets>("GET", `/api/apps/${app}/preview-secrets`),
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
  /** The inbox «Para integrar»: what is ready in every app, in order (Ruta 272). */
  bandeja: () => request<Bandeja>("GET", "/api/bandeja"),
  /** Merges one ready branch from the inbox. */
  bandejaIntegrar: (app: string, branch: string) => request<Run>("POST", "/api/bandeja/integrar", { app, branch }),
  /** When El Pregonero's summary of the day goes out. */
  pregonero: () => request<PregoneroAjustes>("GET", "/api/bandeja/pregonero"),
  guardarPregonero: (a: { apagado: boolean; horas: string[] }) => request<PregoneroAjustes>("PUT", "/api/bandeja/pregonero", a),
  openPull: (id: number) => request<PullOpened>("POST", `/api/runs/${id}/pull`),
  stepLog: (id: number, step: string) => request<string>("GET", `/api/runs/${id}/steps/${encodeURIComponent(step)}/log`),
  dryLog: (id: number, task: string, onCopy = false) =>
    request<string>("GET", `/api/runs/${id}/dry/${encodeURIComponent(task)}/log${onCopy ? "?on=copy" : ""}`),
};

/**
 * Subscribes to server-sent events; returns an unsubscribe function. The server drops events for a subscriber that is
 * behind, and a phone's browser drops the stream of a page in the background, so `reopened` is called each time the
 * stream opens again after the first (the browser reconnecting by itself, or a new stream when it gave up): the moment
 * to fetch the state again.
 */
export function subscribe(path: string, handlers: Record<string, (data: any) => void>, reopened?: () => void): () => void {
  let es: EventSource | undefined;
  let opened = false;
  let closed = false;
  let again: ReturnType<typeof setTimeout> | undefined;
  const open = () => {
    es = new EventSource(path, { withCredentials: true });
    for (const [type, fn] of Object.entries(handlers)) {
      es.addEventListener(type, (e) => fn(JSON.parse((e as MessageEvent).data)));
    }
    es.addEventListener("open", () => {
      if (opened) reopened?.();
      opened = true;
    });
    es.addEventListener("error", () => {
      // The browser retries by itself unless the stream is closed for good (a 5xx, say): then open a new one.
      if (es?.readyState === EventSource.CLOSED && !closed && !again) {
        again = setTimeout(() => { again = undefined; if (!closed) open(); }, 5000);
      }
    });
  };
  open();
  return () => {
    closed = true;
    if (again) clearTimeout(again);
    es?.close();
  };
}

/** A run with its app's name: going on (with its steps), or one of the last that ended. */
export type RunNow = Run & { app: string };
/** What goes on in the organization's apps (GET /api/corriendo): the Apps page's "Running now" and the search's runs. */
export interface Corriendo {
  ahora: RunNow[];
  recientes: RunNow[];
}

/** The welcome page's "right now": runs going on and the latest releases, by app name only. */
export interface PublicActivity {
  running: { app: string; status: "queued" | "running"; deploy: boolean; since: string }[];
  recent: { app: string; number: number; at: string; rollbackOf?: number; verifyStatus?: string; automatic?: boolean }[];
}

/** How long ago a time was: "12s ago", "5m ago", "3h ago", "2d ago". */
export function timeAgo(iso?: string): string {
  if (!iso) return "";
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return t("{n}s ago", { n: Math.floor(s) });
  if (s < 3600) return t("{n}m ago", { n: Math.floor(s / 60) });
  if (s < 86400) return t("{n}h ago", { n: Math.floor(s / 3600) });
  return t("{n}d ago", { n: Math.floor(s / 86400) });
}

/** How long something took (until now if it has not ended): "45s" or "3m 12s". */
export function duration(start?: string, end?: string): string {
  if (!start) return "";
  const s = Math.round(((end ? new Date(end) : new Date()).getTime() - new Date(start).getTime()) / 1000);
  return s < 60 ? t("{s}s", { s }) : t("{m}m {s}s", { m: Math.floor(s / 60), s: s % 60 });
}

// ---- environment ----

export type EnvStatus = "ok" | "warning" | "missing" | "error";

export interface EnvCheck {
  id: string;
  name: string;
  category: string;
  required: boolean;
  status: EnvStatus;
  summary: string;
  details?: string[];
  version?: string;
  fix?: string;
  /** An optional integration that is not set up (and need not be). */
  off?: boolean;
}

export interface EnvProvider {
  slot: string;
  title: string;
  active: string;
  name: string;
  status: EnvStatus;
  detail: string;
  options: { id: string; name: string; available: boolean }[];
  /** DNS only: how many zones it manages, and when its token expires (when it says). */
  zones?: number;
  expiresAt?: string;
}

export interface EnvNode {
  name: string;
  roles?: string[];
  ready: boolean;
  arch: string;
  os: string;
  kubelet: string;
  pressure?: string[];
  pods: number;
  cpuCores: number;
  cpuUsed?: number;
  memBytes: number;
  memUsed?: number;
  // What its pods ask for: the scheduler places by this, not by use.
  cpuReserved: number;
  memReserved: number;
  unschedulable?: boolean;
  // On only sometimes (a desktop that helps CI while it is on): off is its normal state.
  aRatos?: boolean;
}

// How much the platform runs at once, set on the Environment page (0: the
// environment variable's value).
export interface Capacity {
  parallelRuns: number;
  runsPerApp: number;
  stepCpuMillis: number;
  nodesOff: string[];
  /** How many caches each test keeps (0: the default). */
  testCaches: number;
  busyPercent: number;
  /** How many delivered encargos of one app may wait for a person before agents take no more of it (0: the default; -1: no limit). */
  waitingPerApp?: number;
  /** What each node «a ratos» does while it is on, by name: set from its drawer, kept when the capacity is saved. */
  aRatos?: Record<string, ARatosNodo>;
  updatedBy?: string;
  updatedAt?: string;
}
/** What a node «a ratos» does while it is on. Nothing set: everything, and builds do not wait for it. */
export interface ARatosNodo {
  sinOtraMitad?: boolean;
  sinPruebas?: boolean;
  sinReintento?: boolean;
  esperar?: boolean;
}
/** What ran on a node: today, the last 7 days by app, and a node «a ratos»'s time on. */
export interface CifrasNodo {
  nodo: string;
  prendidaDesde?: string;
  horasSemana: number;
  pasosHoy: number;
  imagenesHoy: number;
  pasosSemana: number;
  fallasSemana: number;
  minutosSemana: number;
  apps: { app: string; pasos: number; fallas: number; minutos: number }[];
  /** Every node's last 7 days, this one included, to compare. */
  nodos: { nodo: string; pasos: number; fallas: number; minutos: number }[];
}
/** Where an app's steps ran in the last 7 days, by node, and what stands out comparing them. */
export interface NodosDeApp {
  pasos: number;
  nodos: { nodo: string; arch: string; pasos: number; fallas: number; minPrueba: number; minConstruccion: number }[];
  notas: NotaNodo[];
}
/**
 * Something that stands out, from the figures only. falla: a step fails on one node and passes on others;
 * lento: a step takes veces as long on nodo as on comparado; sano: pasos steps on nodo, none failed.
 */
export interface NotaNodo {
  tipo: "falla" | "lento" | "sano";
  nodo: string;
  paso?: string;
  fallas?: number;
  fallasApp?: number;
  pasa?: number;
  veces?: number;
  comparado?: string;
  pasos?: number;
  ejecuciones?: number[];
}
export interface CapacityView {
  saved: Capacity;
  defaults: { parallelRuns: number; runsPerApp: number; testCaches: number; nodesOff: string[] };
  maxWorkers: number;
  maxTestCaches: number;
  busy: string[];
  defaultBusyPercent: number;
  defaultWaitingPerApp: number;
}

// A platform setting that changes live (api.SettingView): the value in
// force, the ConfigMap's, and the one saved on this page, which wins.
// The local model the gateway uses now, and whether it was saved on the AI page (api.LocalModelView).
export interface LocalModelView {
  url: string;
  model: string;
  saved: boolean;
}
// What an Ollama said when asked before connecting it (api.LocalProbe).
export interface LocalProbe {
  models: string[];
  hasModel: boolean;
  error?: string;
}

export interface LiveSetting {
  key: string;
  group: "boundary" | "quota" | "ai";
  cluster: boolean;
  value: string;
  env: string;
  saved?: { value: string; updatedBy: string; updatedAt: string };
  applies: boolean;
}
export interface FixedSetting {
  key: string;
  value?: string;
  secret?: boolean;
  set: boolean;
}
export interface SettingsView {
  live: LiveSetting[];
  invalid?: string;
  fixed: FixedSetting[];
  ingressNamespace: string;
  platformNamespace: string;
  /** How many apps the platform runs, and those the boundary leaves out, with why. */
  apps: number;
  outside?: Record<string, "shared" | "node">;
  nodes?: Record<string, string[]>;
  /** The cluster is still being looked at for outside: ask again shortly. */
  outsidePending?: boolean;
}
// Who calls apps across the boundary (api.BoundaryCheck): a guide, from
// the workloads' environment, not from traffic.
export interface BoundaryCheck {
  callers: { namespace: string; calls: string[]; in: boolean }[];
  ingressNamespace: string;
  ingressFound: boolean;
  /** The services catalog is still being read: callers is empty, ask again shortly. */
  pending?: boolean;
}

export interface EnvProblem {
  kind: string;
  namespace: string;
  name: string;
  reason: string;
  since?: string;
}

export interface EnvReport {
  generatedAt: string;
  overall: EnvStatus;
  summary: string;
  cluster: { distribution: string; name: string; version: string; nodes: number; nodesReady: number; pods: number; namespaces: number; certificates?: number; certificatesBad?: number };
  providers: EnvProvider[];
  checks: EnvCheck[];
  nodes: EnvNode[];
  problems: EnvProblem[] | null;
  ddns?: { enabled: boolean; ip?: string; checkedAt?: string; changedAt?: string; error?: string };
}

// ---- where the apps' code lives (internal/api/forjas.go) ----

/** The setup page's state (api.installView): this browser's install session, what can be connected, and what is. */
export interface InstallState {
  session: boolean;
  github: boolean;
  canGitLab: boolean;
  canBitbucket: boolean;
  gitlabCallback: string;
  bitbucketCallback: string;
  gitlab: { id: number; host: string; authorized: boolean }[];
  bitbucket: { id: number; host: string; authorized: boolean }[];
  /** A Forgejo or a Gitea of one's own; older servers leave these out. */
  canForgejo?: boolean;
  forgejoCallback?: string;
  forgejo?: { id: number; host: string; authorized: boolean }[];
}

/** Who would lose access if a forja's connection went: everyone, and the administrators among them. */
export interface ForjaAcceso { members: string[]; admins: string[] }

/** A forja (a forge) rendimiento works with. */
export type Forja = "github" | "gitlab" | "bitbucket" | "forgejo";

/** A way to sign in: a forja, an OpenID Connect provider or an LDAP directory (internal/api/sso.go). */
export type SignInKind = Forja | SSOKind;
export type SSOKind = "oidc" | "ldap";

/** A GitLab connected on the Environment page (store.GitLabConnection). */
export interface GitLabConnection {
  id: number;
  baseUrl: string;
  host: string;
  applicationId: string;
  /** The GitLab account rendimiento acts as; empty until someone authorized it. */
  username: string;
  authorized: boolean;
  apps: number;
  addedBy: string;
  createdAt: string;
}

/** The Environment page's «Where your code lives» (api.forjaView). */
export interface ForjasView {
  github: { configured: boolean; slug?: string; htmlUrl?: string; apps: number };
  gitlab: GitLabConnection[];
  /** The redirect URI a GitLab OAuth application needs, and where GitLab delivers webhooks. */
  callback: string;
  webhook: string;
  /** The Bitbucket workspaces connected, the callback URL their OAuth consumer needs, and where Bitbucket delivers webhooks. */
  bitbucket: BitbucketConnection[];
  bitbucketCallback: string;
  bitbucketWebhook: string;
  /** The Forgejos (or Giteas) connected, the redirect URI their OAuth2 application needs, and where they deliver webhooks. Older servers leave them out. */
  forgejo?: ForgejoConnection[];
  forgejoCallback?: string;
  forgejoWebhook?: string;
}

/** A Forgejo or a Gitea of one's own connected on the Environment page (store.ForgejoConnection). */
export interface ForgejoConnection {
  id: number;
  baseUrl: string;
  host: string;
  clientId: string;
  /** The account rendimiento acts as; empty until someone authorized it. */
  username: string;
  authorized: boolean;
  apps: number;
  addedBy: string;
  createdAt: string;
}

/** A Forgejo repository the wizard can make an app of (forgejo.Repository). */
export interface ForgejoRepository {
  id: number;
  fullName: string;
  repo: string;
  defaultBranch: string;
  webUrl: string;
  private: boolean;
  updatedAt: string;
}

/** A Bitbucket Cloud workspace connected on the Environment page (store.BitbucketConnection). */
export interface BitbucketConnection {
  id: number;
  workspace: string;
  consumerKey: string;
  /** The Bitbucket account rendimiento acts as; empty until someone authorized it. */
  username: string;
  authorized: boolean;
  apps: number;
  addedBy: string;
  createdAt: string;
}

/** A Bitbucket repository the wizard can make an app of (bitbucket.Repository). */
export interface BitbucketRepository {
  slug: string;
  fullName: string;
  repo: string;
  defaultBranch: string;
  webUrl: string;
  private: boolean;
  updatedOn: string;
}

/** A GitLab project the wizard can make an app of (gitlab.Project). */
export interface GitLabProject {
  id: number;
  path: string;
  repo: string;
  defaultBranch: string;
  webUrl: string;
  private: boolean;
  lastActivityAt: string;
}

/** An account on another forja that is the same person (store.Identity). */
export interface Identity {
  login: string;
  forja: Forja | SSOKind;
  baseUrl: string;
  externalId: string;
  username: string;
  createdAt: string;
}

export const forjasApi = {
  list: () => request<ForjasView>("GET", "/api/forjas"),
  connectGitLab: (baseUrl: string, applicationId: string, applicationSecret: string) =>
    request<{ connection: GitLabConnection; authorizeUrl: string }>("POST", "/api/forjas/gitlab", { baseUrl, applicationId, applicationSecret }),
  authorizeGitLab: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/forjas/gitlab/${id}/authorize`),
  removeGitLab: (id: number) => request<void>("DELETE", `/api/forjas/gitlab/${id}`),
  accesoGitLab: (id: number) => request<ForjaAcceso>("GET", `/api/forjas/gitlab/${id}/acceso`),
  projects: (id: number) => request<GitLabProject[]>("GET", `/api/forjas/gitlab/${id}/projects`),
  connectBitbucket: (workspace: string, consumerKey: string, consumerSecret: string) =>
    request<{ connection: BitbucketConnection; authorizeUrl: string }>("POST", "/api/forjas/bitbucket", { workspace, consumerKey, consumerSecret }),
  authorizeBitbucket: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/forjas/bitbucket/${id}/authorize`),
  removeBitbucket: (id: number) => request<void>("DELETE", `/api/forjas/bitbucket/${id}`),
  accesoBitbucket: (id: number) => request<ForjaAcceso>("GET", `/api/forjas/bitbucket/${id}/acceso`),
  bitbucketRepos: (id: number) => request<BitbucketRepository[]>("GET", `/api/forjas/bitbucket/${id}/repos`),
  connectForgejo: (baseUrl: string, clientId: string, clientSecret: string) =>
    request<{ connection: ForgejoConnection; authorizeUrl: string }>("POST", "/api/forjas/forgejo", { baseUrl, clientId, clientSecret }),
  authorizeForgejo: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/forjas/forgejo/${id}/authorize`),
  removeForgejo: (id: number) => request<void>("DELETE", `/api/forjas/forgejo/${id}`),
  accesoForgejo: (id: number) => request<ForjaAcceso>("GET", `/api/forjas/forgejo/${id}/acceso`),
  forgejoRepos: (id: number) => request<ForgejoRepository[]>("GET", `/api/forjas/forgejo/${id}/repos`),
  identities: () => request<{ login: string; identities: Identity[]; github?: boolean; gitlab: { id: number; host: string }[]; bitbucket?: { id: number; host: string }[]; forgejo?: { id: number; host: string }[];
    sso?: { id: number; kind: SSOKind; name: string; address: string; domain: string }[] }>("GET", "/api/me/identities"),
  link: (id: number, forja: "gitlab" | "bitbucket" | "forgejo" = "gitlab") => request<{ authorizeUrl: string }>("POST", `/api/me/identities/${forja}/${id}`),
  unlink: (i: Identity) =>
    request<void>("DELETE", `/api/me/identities?${new URLSearchParams({ forja: i.forja, baseUrl: i.baseUrl, externalId: i.externalId })}`),
};

// ---- signing in without a forja: OpenID Connect providers and LDAP directories (internal/api/sso.go) ----

/** A group at the provider or directory and the role it gives in the organization. */
export interface GroupRole { group: string; role: MemberRole }

export interface OIDCSettings {
  issuer: string; clientId: string; scopes?: string[]; groupsClaim?: string; usernameClaim?: string;
  /** Refuse a sign-in whose token does not say the provider asked for a second factor. */
  requireMfa?: boolean; mfaAcr?: string;
}

/** Whether a directory asks for an authenticator app's code after the password. */
export type SecondFactor = "" | "all" | "admins";

export interface LDAPSettings {
  url: string; startTls?: boolean; caCert?: string; bindDn?: string; baseDn: string; userFilter?: string;
  usernameAttr?: string; nameAttr?: string; emailAttr?: string; groupBaseDn?: string; groupFilter?: string; groupNameAttr?: string;
  secondFactor?: SecondFactor;
}

/** After a directory's password, when it asks for a second factor: the step to send the code with. setup carries a new app's key and its QR code (rows of 0 and 1). */
export interface FactorStep { factor: "code" | "setup"; step: string; key?: string; qr?: string[]; account?: string }

/** Where to go once the code was right; recoveryCodes only when an app was just set up, shown once. */
export interface FactorDone { to: string; recoveryCodes?: string[] }

/** A person's authenticator app at a directory connection (its key and recovery codes are never sent). */
export interface SSOFactor { connectionId: number; name: string; login: string; recoveryLeft: number; createdAt: string }

/** A sign-in connection of the organization (api.ssoView): its secret is never sent back, only whether it has one. */
export interface SSOConnection {
  id: number; orgId: number; kind: SSOKind; name: string; domain: string;
  config: OIDCSettings & LDAPSettings; groupRoles: GroupRole[]; addedBy: string; createdAt: string;
  address: string; hasSecret: boolean;
}

/** What is sent to add or change one; an empty secret keeps the one kept. */
export interface SSORequest { kind: SSOKind; name: string; domain: string; oidc?: OIDCSettings; ldap?: LDAPSettings; secret?: string; groupRoles: GroupRole[] }

export const ssoApi = {
  list: () => request<{ connections: SSOConnection[]; ready: boolean; canEdit: boolean; redirectUri: string }>("GET", "/api/sso"),
  add: (c: SSORequest) => request<SSOConnection>("POST", "/api/sso", c),
  update: (id: number, c: SSORequest) => request<SSOConnection>("PUT", `/api/sso/${id}`, c),
  remove: (id: number) => request<void>("DELETE", `/api/sso/${id}`),
  probar: (id: number) => request<{ ok: boolean; error?: string }>("POST", `/api/sso/${id}/probar`),
  /** Signing in with a directory: the answer says where to go, or the step of its second factor. The password is sent only here and never kept. */
  ldapLogin: (id: number, username: string, password: string) => request<{ to: string } | FactorStep>("POST", `/api/auth/ldap/${id}`, { username, password }),
  /** The app's code (or a recovery code) after the password. */
  ldapFactor: (id: number, step: string, code: string) => request<FactorDone>("POST", `/api/auth/ldap/${id}/factor`, { step, code }),
  linkOIDC: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/me/identities/oidc/${id}`),
  linkLDAP: (id: number, username: string, password: string) => request<FactorStep | undefined>("POST", `/api/me/identities/ldap/${id}`, { username, password }),
  /** Who set up an app at the organization's connections; an administrator removes one (a lost phone). */
  factors: () => request<SSOFactor[]>("GET", "/api/sso/factors"),
  removeFactor: (id: number, login: string) => request<void>("DELETE", `/api/sso/${id}/factors/${encodeURIComponent(login)}`),
  /** One's own apps; new recovery codes, or removing it (a new phone), each with a code of it. */
  myFactors: () => request<SSOFactor[]>("GET", "/api/me/factors"),
  newRecoveryCodes: (id: number, code: string) => request<{ recoveryCodes: string[] }>("POST", `/api/me/factors/${id}/recovery`, { code }),
  removeMyFactor: (id: number, code: string) => request<void>("POST", `/api/me/factors/${id}/remove`, { code }),
};

export interface RestoreDrillAttempt {
  backup: string;
  startedAt: string;
  finishedAt: string;
  result: "verified" | "backup_unavailable" | "restore_failed" | "data_mismatch" | "cleanup_failed";
}

export interface RestoreDrillStatus {
  app?: string;
  lastAttempt: RestoreDrillAttempt;
  lastSuccess?: RestoreDrillAttempt;
}

/** A server of one's own, over SSH, where environments can run (platform.ServidorVista, encargo 163). */
export interface Servidor {
  nombre: string;
  host: string;
  puerto?: number;
  usuario: string;
  /** The line to add to the server's ~/.ssh/authorized_keys. The private half never leaves rendimiento. */
  llavePublica: string;
  /** The fingerprint a person confirmed (SHA256:…); none until the first one is confirmed. */
  huella?: string;
  confirmadaPor?: string;
  confirmadaEl?: string;
  /** Its environments' services listen on the server's network too, not only its 127.0.0.1. */
  publicar?: boolean;
  creado: string;
  /** The environments that name it, as app/environment. */
  ambientes?: string[];
}

/** The servers, and whether this platform can keep them (it needs the sealed store of secrets). */
export interface ServidoresVista {
  disponible: boolean;
  servidores: Servidor[];
}

/** What trying a server found (servidor.Prueba). */
export interface PruebaServidor {
  huella: string;
  /** ok; sin-confirmar the first time (a person confirms huella); cambio when it is not the confirmed one; falla. */
  estado: "ok" | "sin-confirmar" | "cambio" | "falla";
  docker?: string;
  systemd: boolean;
  error?: string;
}

/** What a person gives for a server: the key is made by rendimiento. */
export interface ServidorEntrada {
  nombre: string;
  host: string;
  puerto?: number;
  usuario: string;
  publicar: boolean;
}

export const servidoresApi = {
  listar: () => request<ServidoresVista>("GET", "/api/servidores"),
  crear: (s: ServidorEntrada) => request<Servidor>("POST", "/api/servidores", s),
  cambiar: (nombre: string, s: ServidorEntrada) => request<Servidor>("PUT", `/api/servidores/${encodeURIComponent(nombre)}`, s),
  borrar: (nombre: string) => request<void>("DELETE", `/api/servidores/${encodeURIComponent(nombre)}`),
  probar: (nombre: string) => request<PruebaServidor>("POST", `/api/servidores/${encodeURIComponent(nombre)}/probar`),
  confirmarHuella: (nombre: string, huella: string) => request<Servidor>("POST", `/api/servidores/${encodeURIComponent(nombre)}/huella`, { huella }),
  corre: (nombre: string) => request<CorreServidor>("GET", `/api/servidores/${encodeURIComponent(nombre)}/corre`),
};

export const envApi = {
  restoreDrills: () => request<RestoreDrillStatus[]>("GET", "/api/environment/restore-drills"),
  restoreDrillTargets: () => request<string[]>("GET", "/api/environment/restore-drills/targets"),
  restoreDrillResult: (id: number) => request<{ result?: RestoreDrillAttempt["result"] }>("GET", `/api/environment/restore-drills/${id}`),
  queueRestoreDrill: (app: string) => request<{ id: number }>("POST", "/api/environment/restore-drills", { app }),
  report: (refresh = false) => request<EnvReport>("GET", `/api/environment${refresh ? "?refresh=1" : ""}`),
  dnsSync: () => request<{ ip: string; changed: boolean; updated: string[] | null }>("POST", "/api/dns/sync"),
  testEmail: () => request<{ sent: boolean; to: string[] }>("POST", "/api/notifications/test"),
  version: () => request<PlatformVersion>("GET", "/api/platform/version"),
  install: (version: string) => request<void>("POST", "/api/platform/install", { version }),
  goBack: () => request<void>("POST", "/api/platform/back"),
  autoUpdate: (on: boolean) => request<void>("PUT", "/api/platform/auto-update", { on }),
  published: (refresh = false) => request<Published>("GET", `/api/platform/published${refresh ? "?refresh=1" : ""}`),
  update: (release: number) => request<PlatformRelease>("POST", "/api/platform/update", { release }),
  /** Updates to a version imported from its signed package (encargo 122). */
  updateImportada: (importada: number) => request<PlatformRelease>("POST", "/api/platform/update", { importada }),
  importaciones: () => request<VistaImportar>("GET", "/api/platform/importar"),
  parteImportar: (n: number, pieza: Blob) => enviarPieza(`/api/platform/importar/partes/${n}`, pieza),
  pedirImportar: (partes: number) => request<VistaImportar>("POST", "/api/platform/importar", { partes }),
  capacity: () => request<CapacityView>("GET", "/api/environment/capacity"),
  // The nodes «a ratos» are left out: their drawers set them.
  saveCapacity: (c: Capacity) => request<CapacityView>("PUT", "/api/environment/capacity", { ...c, aRatos: undefined }),
  /** «Sugerir» (encargo 128): what the last two weeks say of the capacity; it changes nothing. */
  sugerir: () => request<SugerirCapacidad>("GET", "/api/environment/capacity/sugerir"),
  /** Honeytokens (decision 276): how many, where, the last look, what was caught. */
  trampas: () => request<TrampasVista>("GET", "/api/environment/trampas"),
  probarTrampas: () => request<PruebaTrampa>("POST", "/api/environment/trampas/probar"),
  rotarTrampas: () => request<TrampasVista>("POST", "/api/environment/trampas/rotar"),
  externos: () => request<ExternosVista>("GET", "/api/environment/externos"),
  probarExternos: () => request<ExternosVista>("POST", "/api/environment/externos/probar"),
  /** The mirror of OSV at home (encargo 169): its dumps, uploaded in pieces and then read by the control service. */
  volcadosOSV: () => request<VolcadosOSV>("GET", "/api/osv/volcados"),
  parteOSV: (eco: string, n: number, pieza: Blob) => enviarPieza(`/api/osv/volcados/${encodeURIComponent(eco)}/partes/${n}`, pieza),
  cargarOSV: (eco: string, partes: number) => request<VolcadosOSV>("POST", `/api/osv/volcados/${encodeURIComponent(eco)}/cargar`, { partes }),
  borrarOSV: (eco: string) => request<VolcadosOSV>("DELETE", `/api/osv/volcados/${encodeURIComponent(eco)}`),
  cifrasNodo: (node: string) => request<CifrasNodo>("GET", `/api/environment/nodes/${encodeURIComponent(node)}/cifras`),
  saveARatos: (node: string, a: ARatosNodo) => request<CapacityView>("PUT", `/api/environment/a-ratos/${encodeURIComponent(node)}`, a),
  settings: () => request<SettingsView>("GET", "/api/environment/settings"),
  saveSetting: (key: string, value: string) => request<SettingsView>("PUT", `/api/environment/settings/${key}`, { value }),
  forgetSetting: (key: string) => request<SettingsView>("DELETE", `/api/environment/settings/${key}`),
  boundaryCheck: () => request<BoundaryCheck>("GET", "/api/environment/settings/boundary-check"),
  llaves: () => request<LlavesView>("GET", "/api/llaves"),
  cambiarLlave: (id: string, value: string, sendTest = false, user?: string) =>
    request<LlaveResultado>("POST", `/api/llaves/${id}`, { value, sendTest, ...(user !== undefined ? { user } : {}) }),
  probarAjuste: (id: string, values: Record<string, string>) => request<AjusteResultado>("POST", `/api/ajustes-probados/${id}/prueba`, { values }),
  cambiarAjuste: (id: string, values: Record<string, string>, ficha: string) => request<AjusteResultado>("POST", `/api/ajustes-probados/${id}`, { values, ficha }),
  volverAjuste: (id: string) => request<AjusteResultado>("DELETE", `/api/ajustes-probados/${id}`),
};

/** The infrastructure agent's modes: only look, ask a person for each action, or also fix what is safe by itself. */
export type ModoInfra = "mirar" | "pedir" | "solo";

/** One thing the infrastructure agent saw (store.HallazgoInfra): its numbers word it on the page. */
export interface HallazgoInfra {
  id: number;
  clave: string;
  tipo: "demonio" | "nodo" | "disco" | "memoria" | "presion";
  nodo: string;
  datos: Record<string, unknown>;
  accion?: "reiniciar-demonio" | "sin-ci";
  objetivo?: string;
  segura?: boolean;
  primera: string;
  ultima: string;
  noAhoraHasta?: string;
  noAhoraPor?: string;
}

/** An action the infrastructure agent took, with whose yes (none: by itself). */
export interface HechoInfra {
  id: number;
  at: string;
  tipo: HallazgoInfra["tipo"];
  nodo: string;
  accion: NonNullable<HallazgoInfra["accion"]>;
  objetivo?: string;
  datos: Record<string, unknown>;
  por?: string;
  ok: boolean;
  error?: string;
}

/** What the Environment page shows of the infrastructure agent. */
export interface AgenteInfra {
  disponible: boolean;
  ajuste: { modo: ModoInfra; por?: string; at?: string; ultima?: string; error?: string };
  modos: ModoInfra[];
  hallazgos: HallazgoInfra[];
  hechos: HechoInfra[];
  /** It reads the disks (a metrics store with node-exporter is connected). */
  disco: boolean;
}

export const infraApi = {
  ver: () => request<AgenteInfra>("GET", "/api/environment/agente"),
  modo: (modo: ModoInfra) => request<AgenteInfra>("PUT", "/api/environment/agente", { modo }),
  mirar: () => request<AgenteInfra>("POST", "/api/environment/agente/mirar"),
  hacer: (id: number) => request<AgenteInfra>("POST", `/api/environment/agente/hallazgos/${id}/hacer`),
  noAhora: (id: number) => request<AgenteInfra>("POST", `/api/environment/agente/hallazgos/${id}/no-ahora`),
};

/** A key on the Keys and settings page (api.LlaveView): never its value. */
export interface Llave {
  id: "cloudflare" | "correo" | "ia" | "r2" | "registros" | "umami";
  set: boolean;
  /** It changes here now; externa: it is not the platform's (something outside it uses it); reason: why it does not change here. */
  cambiable: boolean;
  externa?: boolean;
  reason?: string;
  /** The key is two values: who (an access key's id, a user name) and its secret. */
  usuario?: boolean;
  cambiadaPor?: string;
  cambiadaEn?: string;
  venceEn?: string;
  zonas?: number;
}
/** The Keys and settings page (api.LlavesView). */
export interface LlavesView {
  llaves: Llave[];
  ajustes: AjusteProbado[];
  helm: string[];
}
/** A setting tested before it changes (api.AjusteProbadoView): each variable's value in use and the ConfigMap's. */
export interface AjusteProbado {
  id: "registro" | "dns" | "emisor" | "almacenamiento" | "entrada" | "direccion";
  valores: { key: string; value: string; env: string; savedBy?: string; savedAt?: string; pendiente?: string }[];
  cambiable: boolean;
  reason?: string;
  /** A value saved here wins over the ConfigMap's. */
  guardado?: boolean;
}
/** How a test or a change of a setting went (probados.Resultado). */
export interface AjusteResultado {
  ajuste: string;
  valores: Record<string, string>;
  pasa: boolean;
  pasos: { id: string; ok: boolean; detail?: string }[];
  ficha?: string;
  guardado?: boolean;
  reinicio?: string;
}
/** How changing a key went (llaves.Resultado): every step tried, and whether it was saved. */
export interface LlaveResultado {
  llave: string;
  guardada: boolean;
  pasos: { id: "verify" | "zones" | "record" | "send" | "bucket" | "object" | "websites" | "save" | "apply"; ok: boolean; detail?: string }[];
  venceEn?: string;
  avisoEn?: string;
}

// rendimiento's own versions: the images its repository's builds made.
export interface PlatformRelease {
  /** A release of the platform's own builds; 0 or absent for an imported package. */
  release?: number;
  /** The import's id, for a version imported from its signed package (encargo 122). */
  importada?: number;
  /** The imported package's version name. */
  version?: string;
  sha: string;
  image: string;
  at: string;
}

/** What an imported package brought (importar.Resumen). */
export interface ResumenImportado {
  version: string;
  sha?: string;
  fecha?: string;
  notas?: string;
  digest?: string;
  plataformas?: string[];
  deploy?: string[];
  migraciones?: string[];
  osv?: { ecosistema: string; avisos: number }[];
  archivos: number;
  bytes: number;
}

/** One package of a version, imported or being imported (importar.Importacion). */
export interface Importacion {
  id: number;
  origen: "subida" | "carpeta";
  archivo?: string;
  por?: string;
  estado: "pendiente" | "importando" | "lista" | "fallo";
  error?: string;
  imagen?: string;
  creada: string;
  hecha?: string;
  resumen?: ResumenImportado;
}

/** The Environment page's «Import version» (api.VistaImportar). */
export interface VistaImportar {
  importaciones: Importacion[];
  pieza: number;
  carpeta: boolean;
  registro?: string;
  nadaExterno: boolean;
}

/** Which rendimiento is published (api.Published), for the platform's administrators. */
export interface Published {
  version: string;
  how: "computer" | "self" | "helm";
  latest?: { version: string; notas: string; url: string; fecha: string; firmada: boolean };
  newer: boolean;
  onlyFix: boolean;
  error?: string;
  canInstall: boolean; // this computer installs it itself
  auto: boolean; // fix releases install themselves
  previous?: string; // the version kept to go back to
  lastChange?: { de: string; a: string; cuando: string; regreso?: boolean; quien?: string };
  /** On a computer, the file of NAME=value lines its service reads at start (api.ArchivoAjustes); none when it was started by hand or in a container. */
  settings?: { path: string; restart: string; inside?: string };
}

export interface PlatformVersion {
  enabled: boolean;
  status?: {
    app: string;
    running?: string;
    current?: PlatformRelease;
    latest?: PlatformRelease;
    available: boolean;
    // The platform's manifests (deploy/) changed since the commit `make
    // deploy` last applied: the Update button does not apply them.
    manifests?: { applied?: string; changed?: string[] };
  };
}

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

export const catalogApi = {
  list: (refresh = false) => request<Catalog>("GET", `/api/services${refresh ? "?refresh=1" : ""}`),
};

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

/** A publish going on (platform.Publicacion): what Dormir waits for, or cuts. */
export interface Publicacion {
  app: string;
  run?: number; // the deploying run (none: its release starts or is watched)
  paso?: number; // steps done
  pasos?: number; // of these
  actual?: number; // the release the app runs now, the one it stays on when cut
}

/** What a wake did (store.Despertar), for the summary after it. */
export interface ResumenDespertar {
  desde: string;
  hasta: string;
  por?: string; // who woke it ("reloj": its hour; "": it started again)
  apps: string[]; // the apps whose containers started again
  esperada?: string; // the publish it waited for before sleeping
  avisos: number; // webhooks handled, in the order they came
  fallidos?: number; // of them, those that could not be
  repetidas: number[]; // the runs sleep cut, which run again
  problema?: string; // what could not start again
}

/** rendimiento's sleep on a computer (platform.EstadoSueno). */
export interface Sueno {
  estado: "despierto" | "durmiendose" | "dormido";
  apagar: boolean; // «Apagar del todo» was asked
  desde?: string;
  por?: string;
  esperada?: string;
  despertarA: string; // the hour it wakes by itself ("08:00"; "" off)
  alArrancar: boolean;
  tapa: boolean; // «Dormir al cerrar la tapa» (the desktop app's)
  resumen?: ResumenDespertar;
  avisos: number; // webhooks waiting for the wake
  corriendo: number; // runs going now
  publicando: Publicacion[];
  despiertaA?: string; // when it wakes by itself
}

export const suenoApi = {
  estado: () => request<Sueno>("GET", "/api/dormir"),
  dormir: (ya: boolean, apagar: boolean) => request<Sueno>("POST", "/api/dormir", { ya, apagar }),
  despertar: () => request<Sueno>("POST", "/api/despertar"),
  opciones: (despertarA: string, tapa: boolean) => request<Sueno>("PUT", "/api/dormir/opciones", { despertarA, tapa }),
};

/** Poner al día (decision 191): the report on a run of a dependency update's pull request. */
export type AlDiaEstado = "pendiente" | "listo" | "sin_cambios" | "fallo" | "retenida";
/** One dependency whose version an update (or a branch) changes, from its manifests and lockfiles (encargo 143). */
// The security review of a run (internal/revision, encargo 167): each finding with its OWASP Top 10 category, its
// severity, why, its evidence (a secret only masked) and its fix; what stops the deploy until a person lets it through.
export type Gravedad = "critica" | "alta" | "media" | "baja";
export type ClaseHallazgo = "dependencia" | "imagen" | "secreto" | "configuracion" | "plataforma" | "corriendo";
export interface PaseSeguridad {
  id: number; huella: string; titulo: string; reason: string; por: string; cuando: string;
  runId?: number; levantadoPor?: string; levantado?: string;
}
export interface HallazgoSeguridad {
  huella: string; clase: ClaseHallazgo; owasp: string; gravedad: Gravedad; title: string; reason: string; fix: string;
  evidencia: { archivo?: string; linea?: number; paquete?: string; version?: string; aviso?: string; espejo?: string; muestra?: string; peticion?: string; respuesta?: string };
  detiene?: boolean; pase?: PaseSeguridad;
}
export interface RevisionSeguridad { hallazgos?: HallazgoSeguridad[] | null; revisado?: string[] | null; noRevisado?: string[] | null; detenida: boolean; cuando: string }
/** The state of an app an advisory affects (encargo 170): affected, an agent fixing it, its branch passed, being integrated, deployed, passed to another agent, or failed every time. */
export type EstadoSegApp = "afectada" | "arreglando" | "lista" | "integrando" | "desplegada" | "con_otro" | "fallo";

/** An app a security advisory affects, with the version it runs and where its fix stands. */
export interface SegApp {
  appId: number;
  app: string;
  version: string;
  archivo?: string;
  retencionId?: number;
  estado: EstadoSegApp;
  encargoId?: number;
  intentos: number;
  runId?: number;
  nota?: string;
  updatedAt: string;
}

/** A vulnerability the security agent saw (OSV or an agent's suggestion), crossed with what the apps run. */
export interface AvisoSeguridad {
  id: number;
  aviso: string;
  alias: string[] | null;
  ecosistema: string;
  paquete: string;
  rango?: string;
  gravedad: Gravedad;
  resumen?: string;
  arreglo?: string;
  fuente: "osv" | "agente";
  sugeridoPor?: string;
  razon?: string;
  urgencia?: string;
  estado: "abierto" | "mandado" | "cerrado" | "descartado";
  mandadoPor?: string;
  mandadoAt?: string;
  desplegadoPor?: string;
  desplegadoAt?: string;
  costoMicros: number;
  createdAt: string;
  updatedAt: string;
  apps: SegApp[] | null;
  /** The reader may merge every affected app: they send agents and deploy. */
  puede: boolean;
  /** How many apps' branches passed: what «Deploy to all now» integrates. */
  listas: number;
  /** How many affected apps hold the package back. */
  retenidas: number;
}

/** What «Deploy to all now» did for each app. */
export interface DesplegadaSeg { app: string; rama?: string; runId?: number; error?: string }

export interface SeguridadVista { revision: RevisionSeguridad | null; runId?: number; pases: PaseSeguridad[]; costos: Partial<Record<ClaseHallazgo, number>> }
export interface PaqueteCambio { paquete: string; ecosistema: string; antes?: string; despues?: string; archivo: string; directa?: boolean }
/** A security advisory on a version an update changes: of the version kept (actual) or of the new one. */
export interface AlDiaAviso { paquete: string; version: string; de: "actual" | "nueva"; id: string; resumen?: string; severidad?: string; espejo?: string }
export type AlDiaRiesgo = "bajo" | "medio" | "alto";
export interface AlDiaCambio { archivo: string; mas: number; menos: number }
export interface AlDiaInforme {
  id: number;
  pull: number;
  titulo: string;
  branch: string;
  sha: string;
  runId: number;
  runFailed: boolean;
  estado: AlDiaEstado;
  falla: string[];
  cambia: AlDiaCambio[];
  riesgo?: AlDiaRiesgo;
  dificultad?: number;
  costoMicros: number;
  resumen?: string;
  nota?: string;
  provider?: string;
  model?: string;
  informeMicros: number;
  encargoId?: number;
  puestoPor?: string;
  encargoStatus?: string;
  encargoRoute?: string;
  /** The analysis (encargo 143): the lockfiles' difference, the advisories, whether it breaks the API, and the decision. */
  paquetes: PaqueteCambio[];
  avisos: AlDiaAviso[];
  avisosNota?: string;
  rompeApi?: boolean;
  decision?: "tomarla" | RetencionDecision;
  porque?: string;
  /** The retention it proposes, with esperar or no_tomar. */
  dependencia?: string;
  permitidas?: string;
  retenida?: string;
  /** The live retention it is about, and whether this version fixes its reason. */
  retencionId?: number;
  corrige?: boolean;
  createdAt: string;
  updatedAt: string;
}
/** Who puts an app up to date, when a report is made, and whether a low-risk one starts by itself. */
export interface AlDiaAjustes {
  encendido: boolean;
  quien: "platform" | "local";
  cuando: "toda" | "falla";
  sola: boolean;
  topeMicros: number;
  updatedBy?: string;
  updatedAt?: string;
}
export interface AlDiaView { informes: AlDiaInforme[]; ajustes: AlDiaAjustes; coderOff?: boolean }

/** A dependency update the app holds back (encargo 143): waited for or not taken, with its reason and its Renovate rule. */
export type RetencionDecision = "esperar" | "no_tomar";
export type RetencionRevisar = "aviso" | "fecha" | "version";
export interface Retencion {
  id: number;
  appId: number;
  dependencia: string;
  /** Renovate's allowedVersions: what it may still propose. */
  permitidas: string;
  retenida?: string;
  decision: RetencionDecision;
  razon: string;
  evidencia?: string;
  runId?: number;
  revisar: RetencionRevisar;
  revisarFecha?: string;
  revisarVersion?: string;
  quien: string;
  /** The branch that writes its rule into renovate.json. */
  rama?: string;
  levantadaAt?: string;
  levantadaPor?: string;
  levantadaRazon?: string;
  ramaLevantar?: string;
  createdAt: string;
}
/** A retention kept or lifted: the link of the branch to merge, or what to do by hand. */
export interface RetencionHecha extends Retencion { enlace?: string; nota?: string }
export interface RetenerIn {
  dependencia: string; permitidas: string; retenida?: string; decision: RetencionDecision; razon: string; evidencia?: string;
  runId?: number; revisar: RetencionRevisar; revisarFecha?: string; revisarVersion?: string;
}

/** Lo aprendido: a lesson of a part of rendimiento, «when this happens, do that» (store.Leccion). */
export type LeccionParte = "construir" | "desplegar" | "pruebas" | "infraestructura" | "problemas" | "agentes";
export type LeccionAccion = "avisar" | "esperar" | "recomendar" | "no-hacerlo";
export type LeccionEstado = "por-confirmar" | "confirmada" | "pausada" | "descartada";
export interface Leccion {
  id: number;
  parte: LeccionParte;
  app?: string;
  cuando: string;
  hace: string;
  accion: LeccionAccion;
  estado: LeccionEstado;
  /** Where it came from: persona, ejecucion, version, diagnostico, agente; origenRef its run or app#release. */
  origen: "persona" | "ejecucion" | "version" | "diagnostico" | "agente";
  origenRef?: string;
  autor: string;
  autorTipo: "persona" | "agente" | "plataforma";
  confirmadaPor?: string;
  confirmadaAt?: string;
  creada: string;
  actualizada: string;
  /** How many times it was used (it avoided something), the last at ultimoUso. */
  usos: number;
  ultimoUso?: string;
}
/** The page's list (api.LeccionesVista). */
export interface LeccionesVista {
  lecciones: Leccion[];
  partes: LeccionParte[];
  acciones: LeccionAccion[];
  /** Times a lesson avoided something in the last 30 days. */
  usosMes: number;
}
/** What the form sends: a lesson taught, or an edit (only the fields given change). */
export interface LeccionInput {
  parte?: LeccionParte;
  app?: string;
  cuando?: string;
  hace?: string;
  accion?: LeccionAccion;
}

export const leccionesApi = {
  lista: () => request<LeccionesVista>("GET", "/api/lecciones"),
  ensenar: (l: LeccionInput) => request<Leccion>("POST", "/api/lecciones", l),
  editar: (id: number, l: LeccionInput) => request<Leccion>("PUT", `/api/lecciones/${id}`, l),
  estado: (id: number, estado: "confirmada" | "pausada" | "descartada") => request<Leccion>("POST", `/api/lecciones/${id}/estado`, { estado }),
};

/** One change «Sugerir» proposes, with the numbers behind it (encargo 128). */
export interface SugerenciaCapacidad {
  que: "nodo-fuera" | "a-la-vez" | "por-app" | "cpu-paso" | "ocupado";
  porque: "" | "infra" | "fallas" | "nucleos" | "choques" | "espera" | "tiempo" | "desalojo" | "a-la-vez";
  nodo?: string;
  ahora: number;
  sugiere: number;
  pasos?: number;
  fallas?: number;
  infra?: number;
  tasa?: number;
  tasaOtros?: number;
  nucleos?: number;
  porCorrida?: number;
  hastaN?: number;
  tasaHasta?: number;
  tasaMas?: number;
  veces?: number;
}
/** What «Sugerir» read and proposes. */
/** A honeytoken caught (or the page's own test). */
export interface DisparoTrampa {
  id: number;
  fuente: string;
  detalle: string;
  prueba: boolean;
  at: string;
  lugar: string;
}

/** The Environment page's honeytokens: never the strings, only their first characters. */
export interface TrampasVista {
  activas: number;
  lugares: { lugar: string; cuenta: number; asomos: string[] }[];
  revisada?: string;
  enSuLugar: boolean;
  detalle?: string;
  disparos30: number;
  ultimos: DisparoTrampa[];
  revisando: boolean;
  llave: boolean;
}

/** «What leaves here» (encargo 110): where each dependency goes; «rechazado» is one outside that NADA_EXTERNO=1 does not use (encargo 111). */
export type EstadoExterno = "local" | "externo" | "rechazado" | "apagado" | "sin_configurar";

export interface DependenciaExterna {
  id: string;
  name: string;
  summary: string;
  host?: string;
  estado: EstadoExterno;
  variable?: string;
  /** The book's page with the local option, under the book's address ("guide/ai/"). */
  libro?: string;
  note?: string;
  /** The dumps of the mirror of OSV at home, on the row "avisos" when it answers (encargo 169). */
  volcados?: { ecosistema: string; fecha: string; viejo?: boolean }[];
}

/** One dump of the mirror of OSV at home (encargo 169): listo is in use; a failed one keeps the previous in use. */
export interface VolcadoOSV {
  ecosistema: string;
  fecha: string;
  cargado: string;
  por?: string;
  avisos: number;
  estado: "listo" | "pendiente" | "cargando" | "fallo";
  error?: string;
}

export interface VolcadosOSV {
  volcados: VolcadoOSV[];
  ecosistemas: string[];
  /** The largest piece one request takes, in bytes. */
  pieza: number;
  /** Days after which a dump is old. */
  dias: number;
}

/** «Test»: what a pod like the builds' reached. */
export interface PruebaExternos {
  at: string;
  nodo?: string;
  resultados: { host: string; respondio: boolean; detail?: string; configurado: boolean }[];
}

export interface ExternosVista {
  dependencias: DependenciaExterna[];
  externas: number;
  /** NADA_EXTERNO=1 (encargo 111): nothing outside is used, and these many were refused. */
  nadaExterno?: boolean;
  rechazadas?: number;
  puedeProbar: boolean;
  ultima?: PruebaExternos;
  /** What leaves to an AI (encargo 120): each agent's provider, the apps whose data does not leave, and the agent keys. */
  ia?: {
    agentes: { agente: string; proveedor: AIProvider; propio: boolean }[];
    soloLocal: string[];
    llaves: { nombre: string; modelo: AgentModelo; apps: string[] }[];
  };
}

/** «Probar»: a conversation holding a trampa, cut by the same check every call to a model goes through. */
export interface PruebaTrampa {
  cortada: boolean;
  micros: number;
  lugar: string;
  asomo: string;
}

export interface SugerirCapacidad {
  desde: string;
  pasos: number;
  corridas: number;
  nodos: { nodo: string; pasos: number; fallas: number; infra: number; tasa: number; fuera: boolean }[];
  sugerencias: SugerenciaCapacidad[];
}
