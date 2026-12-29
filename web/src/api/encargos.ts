import { hoy, request } from "./cliente";
import type { CodeAgent } from "./agentes";
import type { IntegrationTurn, Run } from "./ejecuciones";
import type { Forja } from "./forjas";
import type { PermisoId } from "./permisos";
import type { Pregon } from "./plaza";
import type { Categoria, RutaEntry } from "./ruta";

/** A branch ready to merge, in the inbox «Para integrar» (Ruta 272). */
export interface BandejaItem {
  app: string;
  branch: string;
  sha: string;
  title: string;
  summary?: string;
  encargo?: number;
  /** Things its encargo asked for that are not proven; merging marks it reviewed. */
  unproven?: number;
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

export interface Bandeja { items: BandejaItem[]; limpias: number; topes: BandejaTope[]; partial?: boolean; pregon?: Pregon }

export type EncargoStatus = "pending" | "taken" | "waiting" | "asking" | "delivered" | "reviewed" | "cancelled";

/** What the coding agent asks the person about an encargo while it is asking (internal/store.EncargoPregunta). */
export interface EncargoPregunta { id: number; encargoId: number; question: string; options: string[]; askedAt: string; pedidoId?: number }

// When an encargo opens by itself for an explained failure.
export type AutoEncargo = "off" | "branches" | "all";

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

/** What is known of a thing the person asked for (internal/store.Frase). */
export type FraseState = "passed" | "failed" | "flaky" | "again" | "person" | "seen" | "missing";
/** One thing the person will check to know the encargo is done, with its test and the run whose copy it ran against. */
export interface Frase { n: number; text: string; state: FraseState; byHand?: string; seenBy?: string; seenAt?: string; test?: string; runId?: number; pull?: number }

export interface Encargo {
  id: number;
  title: string;
  body: string;
  app?: string;
  /** It is about the infrastructure, of no app: done in the infrastructure's repository. */
  infra?: boolean;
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
  /** Its main theme (Ruta 277): the estimator proposes it, a person changes it; "" for none yet. */
  categoria: Categoria | "";
  /** How the person will know it is done. */
  acceptance?: Frase[];
  /** Delivered, in the list: the branch of its work and its pull request (api.EncargoDelivery). */
  delivery?: EncargoDelivery;
  /** In the list: how late its branch is, when it waited days while the default one moved on. */
  atraso?: { rama: string; dias: number; behind?: number; vieja?: boolean };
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
  enCola?: boolean; // the integration queue has it and makes the merge itself (encargo 184)
}

/** An app's ready encargos in the order to merge them (internal/choques.Mapa): avances are the encargos merged since some ready ones conflicted with them, which now conflict with the default branch. */
export interface ChoquesMapa {
  mainSha: string;
  encargos: ChoquesEncargo[];
  complete: boolean;
  probado?: string;
  avances?: { encargo: number; ramas: number[] }[];
}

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

/** The coding agent's queue (api.Cola). */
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
  /** The repository of the encargos about the infrastructure; missing: nobody chose one, and they cannot be sent. */
  infraRepo?: string;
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

export default {
  choques: (app: string) => request<ChoquesMapa>("GET", `/api/apps/${app}/choques`),
  mesa: (app: string) => request<Mesa>("GET", `/api/apps/${app}/mesa`),
  libreta: (app: string) => request<Libreta>("GET", `/api/apps/${app}/libreta`),
  anotarPedido: (app: string, p: { title: string; body: string }) => request<RutaEntry>("POST", `/api/apps/${app}/libreta`, p),
  /** Sets a request of the libreta aside with its reason; an empty reason takes it up again. */
  descartarPedido: (app: string, id: number, reason: string) => request<RutaEntry>("POST", `/api/apps/${app}/libreta/${id}/discard`, { reason }),
  closeSpare: (app: string, branch: string) => request<void>("POST", `/api/apps/${app}/mesa/close`, { branch }),
  mesaCounts: () => request<{ app: string; you: number }[]>("GET", "/api/mesa"),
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
  /** One encargo with its history; with entregas, its branch, pull request, conflicts and turn too (its own page). */
  encargo: (id: number, entregas = false) => request<Encargo>("GET", `/api/encargos/${id}${entregas ? "?entregas=1" : ""}`),
  createEncargo: (e: { title: string; body: string; app?: string; infra?: boolean; runId?: number; categoria?: Categoria | ""; acceptance?: string[] }) => request<Encargo>("POST", "/api/encargos", e),
  /** How the person will know it is done; a changed phrase counts as new. */
  setFrases: (id: number, phrases: string[]) => request<Encargo>("POST", `/api/encargos/${id}/aceptacion`, { phrases }),
  verFrase: (id: number, n: number, seen: boolean) => request<Encargo>("POST", `/api/encargos/${id}/aceptacion/${n}/vista`, { seen }),
  reviewEncargo: (id: number, accept: boolean, comment = "") => request<Encargo>("POST", `/api/encargos/${id}/review`, { accept, comment }),
  pedirActualizar: (id: number) => request<Comentario>("POST", `/api/encargos/${id}/actualizar`),
  cancelEncargo: (id: number, reason?: string) => request<Encargo>("POST", `/api/encargos/${id}/cancel`, reason ? { reason } : undefined),
  /** A person lets go of an agent's encargo, pending again for another agent. */
  soltarEncargo: (id: number, reason?: string) => request<Encargo>("POST", `/api/encargos/${id}/soltar`, reason ? { reason } : undefined),
  setEncargoApp: (id: number, app: string) => request<Encargo>("POST", `/api/encargos/${id}/app`, { app }),
  /** It is about the infrastructure, of no app. */
  setEncargoInfra: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/app`, { infra: true }),
  /** A person's choice of an encargo's category (Ruta 277), in any state; "" leaves it without one. */
  setEncargoCategoria: (id: number, categoria: Categoria | "") => request<Encargo>("POST", `/api/encargos/${id}/categoria`, { categoria }),
  stopEncargo: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/stop`),
  answerEncargo: (id: number, answer: string) => request<Encargo>("POST", `/api/encargos/${id}/answer`, { answer }),
  passEncargo: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/pass`),
  cola: () => request<Cola>("GET", `/api/encargos/cola?hoy=${hoy()}`),
  reorderCola: (ids: number[]) => request<Cola>("POST", `/api/encargos/cola/orden?hoy=${hoy()}`, { ids }),
  /** note: what the person tells the agent that does it (optional). */
  routeEncargo: (id: number, route: "platform" | "local", note?: string) => request<Encargo>("POST", `/api/encargos/${id}/route`, { route, note: note || undefined }),
  /** notes: what the person tells the coding agent about each one, by id (optional). */
  doEncargos: (ids: number[], notes?: Record<number, string>) => request<{ sent: number }>("POST", "/api/encargos/do", { ids, notes }),
  setAppAutoEncargo: (app: string, mode: AutoEncargo | "") => request<void>("PUT", `/api/apps/${app}/auto-encargo`, { mode }),
  reestimateEncargo: (id: number) => request<Encargo>("POST", `/api/encargos/${id}/estimate`),
  comentarios: () => request<Comentario[]>("GET", "/api/comentarios"),
  comentar: (c: { cargoId?: number; encargoId?: number; body: string }) => request<Comentario>("POST", "/api/comentarios", c),
  respuestas: () => request<Comentario[]>("GET", "/api/comentarios/respuestas"),
  verRespuestas: (ids: number[]) => request<void>("POST", "/api/comentarios/vistos", { ids }),
  /** The inbox «Para integrar»: what is ready in every app, in order (Ruta 272). */
  bandeja: () => request<Bandeja>("GET", "/api/bandeja"),
  /** Merges one ready branch from the inbox. */
  bandejaIntegrar: (app: string, branch: string) => request<Run>("POST", "/api/bandeja/integrar", { app, branch }),
};
