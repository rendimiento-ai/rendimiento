import { request } from "./cliente";

/** Poner al día (decision 191): the report on a run of a dependency update's pull request. */
export type AlDiaEstado = "pendiente" | "listo" | "sin_cambios" | "fallo" | "retenida";

/** One dependency whose version an update (or a branch) changes, from its manifests and lockfiles (encargo 143). */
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

export default {
  alDia: (app: string) => request<AlDiaView>("GET", `/api/apps/${app}/al-dia`),
  ponerAlDia: (app: string, id: number) => request<{ encargo: number }>("POST", `/api/apps/${app}/al-dia/${id}/poner`),
  retenciones: (app: string) => request<{ retenciones: Retencion[] }>("GET", `/api/apps/${app}/retenciones`),
  retener: (app: string, r: RetenerIn) => request<RetencionHecha>("POST", `/api/apps/${app}/retenciones`, r),
  fijadas: (runId: number) => request<{ fijadas: PaqueteCambio[] }>("GET", `/api/runs/${runId}/fijadas`),
  levantarRetencion: (app: string, id: number, razon: string) => request<RetencionHecha>("POST", `/api/apps/${app}/retenciones/${id}/levantar`, { razon }),
  alDiaAjustes: () => request<AlDiaAjustes>("GET", "/api/ia/al-dia"),
  putAlDiaAjustes: (a: AlDiaAjustes) => request<AlDiaAjustes>("PUT", "/api/ia/al-dia", a),
};
