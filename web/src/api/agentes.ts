import { request } from "./cliente";
import type { Org } from "./acceso";
import type { AutoEncargo, EncargoStatus } from "./encargos";
import type { Forja } from "./forjas";
import type { PlaticaIA } from "./ruta";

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

// What the platform's coding agent does: nothing, only the encargos a
// person sends it, also the cheap ones about a run (which rendimiento
// opens), or every cheap one on its own.
export type CodeAgent = "off" | "asked" | "system" | "auto";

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

/** The repository the encargos about the infrastructure are done in (store.InfraRepo); repo is "" when nobody chose one. */
export interface InfraRepo { repo: string; forja: Forja; installation: number; defaultBranch: string; updatedBy: string; updatedAt: string }

export default {
  infraRepo: () => request<InfraRepo>("GET", "/api/ia/repo-infra"),
  /** Without one, the choice is taken back. */
  saveInfraRepo: (r?: Pick<InfraRepo, "repo" | "forja" | "installation" | "defaultBranch">) => request<InfraRepo>("PUT", "/api/ia/repo-infra", r ?? { repo: "" }),
  ia: () => request<IAView>("GET", "/api/ia"),
  iaCuentas: (days: number) => request<CuentasView>("GET", `/api/ia/cuentas?days=${days}`),
  diagnosis: (run: number, lang?: string) => request<Diagnosis>("GET", `/api/runs/${run}/diagnosis${lang ? `?lang=${lang}` : ""}`),
  askDiagnosis: (run: number) => request<void>("POST", `/api/runs/${run}/diagnosis`),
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
  vigia: () => request<VigiaView>("GET", "/api/vigia"),
  vigiaNuevos: () => request<{ nuevos: number }>("GET", "/api/vigia/nuevos"),
  revisarVigia: () => request<{ id: number }>("POST", "/api/vigia/revisar"),
  putVigia: (encendido: boolean, topeDolares: number) => request<VigiaView>("PUT", "/api/vigia", { encendido, topeDolares }),
  decidirHallazgo: (id: number, que: "encargo" | "ruta" | "descartar") => request<Hallazgo>("POST", `/api/vigia/hallazgos/${id}/${que}`),
  ayudante: () => request<AyudanteView>("GET", "/api/ayudante"),
  preguntarAyudante: (texto: string, pagina: string, ia?: AIProvider) =>
    request<{ pregunta: AyudanteMensaje; respuesta: AyudanteMensaje }>("POST", "/api/ayudante", { texto, pagina, ia }),
  setIAAgentes: (agentes: Record<string, string>) => request<void>("PUT", "/api/ia/agentes", { agentes }),
};
