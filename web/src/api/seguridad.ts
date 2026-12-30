import { request } from "./cliente";
import type { AgentModelo } from "./acceso";
import type { AIProvider } from "./agentes";
import type { Run } from "./ejecuciones";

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
  /** The mirror answers the advisories; when not, its dumps are only kept and their age does not matter. */
  en_uso: boolean;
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

export default {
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
  bitacora: (f: { quien?: string; accion?: string; app?: string; antes?: number }) =>
    request<BitacoraRow[]>("GET", `/api/bitacora?${new URLSearchParams(Object.entries(f).filter(([, v]) => v).map(([k, v]) => [k, String(v)]))}`),
  verificarBitacora: () => request<BitacoraCheck>("GET", "/api/bitacora/verificar"),
  setAppSoloLocal: (app: string, on: boolean) => request<void>("PUT", `/api/apps/${app}/solo-local`, { on }),
  proteccion: (app: string) => request<ProteccionVista>("GET", `/api/apps/${app}/proteccion`),
  revisarProteccion: (app: string) => request<ProteccionVista>("POST", `/api/apps/${app}/proteccion`),
  reglaProteccionURL: (app: string) => `/api/apps/${app}/proteccion/regla`,
};
