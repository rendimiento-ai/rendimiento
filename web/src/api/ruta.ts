import { hoy, request } from "./cliente";
import type { AIProvider, CodeAgent, HallazgoInfra } from "./agentes";
import type { Comentario, Encargo, EncargoTrabajo } from "./encargos";
import type { PermisoPedido } from "./permisos";

// ---- la Ruta (what people and agents know; agents reach it over /mcp) ----

export type RutaKind = "decision" | "manual" | "pendiente" | "nota" | "vivido";

/** The main theme of an encargo or an entry (Ruta 277): one of a fixed list, as store.Categorias. */
export type Categoria = "seguridad" | "interfaz" | "confiabilidad" | "velocidad" | "infraestructura" | "integracion" | "agentes" | "libro";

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
  /** Its main theme ("" for none yet). */
  categoria: Categoria | "";
}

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
  /** Left out, a new entry takes it from its tags and a change keeps it; "" for none. */
  categoria?: Categoria | "";
}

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

export default {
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
  platica: (id: number) => request<PlaticaView>("GET", `/api/ruta/${id}/platica`),
  platicar: (id: number, texto: string, continuar = false) => request<PlaticaView>("POST", `/api/ruta/${id}/platica`, { texto, continuar }),
  platicaIA: (id: number, ia: PlaticaIAId) => request<PlaticaView>("PUT", `/api/ruta/${id}/platica/ia`, { ia }),
  platicaIdea: (id: number, idea: string) => request<PlaticaView>("PUT", `/api/ruta/${id}/platica/idea`, { idea }),
  proponerEncargos: (id: number) => request<PropuestaView>("POST", `/api/ruta/${id}/platica/propuesta`, {}),
  encargosDePlatica: (id: number, input: PlaticaEncargosInput) => request<PlaticaEncargosView>("POST", `/api/ruta/${id}/platica/encargos`, input),
  platicaTope: () => request<{ capMicros: number }>("GET", "/api/ia/platica"),
  putPlaticaTope: (dollars: number) => request<{ capMicros: number }>("PUT", "/api/ia/platica", { dollars }),
  rutaActivity: () => request<{ cargos: Cargo[]; actions: AgentAction[] }>("GET", "/api/ruta/activity"),
  portada: () => request<Portada>("GET", `/api/ruta/portada?hoy=${hoy()}`),
};
