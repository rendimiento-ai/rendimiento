import { request } from "./cliente";
import type { ReleasePolicy, ReleaseSignature } from "./seguridad";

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

export default {
  releases: (app: string) => request<Release[]>("GET", `/api/apps/${app}/releases`),
  releaseTaskLog: (app: string, release: number, task: string) => request<string>("GET", `/api/apps/${app}/releases/${release}/tasks/${encodeURIComponent(task)}/log`),
  releaseEvidence: (app: string, release: number) => request<ReleaseEvidence>("GET", `/api/apps/${app}/releases/${release}/evidence`),
  aprobaciones: (pendientes = false, lang = "") =>
    request<Aprobacion[]>("GET", `/api/aprobaciones?${pendientes ? "pendientes=1&" : ""}lang=${encodeURIComponent(lang)}`),
  decidirAprobacion: (id: number, aprobar: boolean, comentario = "") =>
    request<Aprobacion>("POST", `/api/aprobaciones/${id}/decidir`, { aprobar, comentario }),
  rollback: (app: string, release: number) => request<Release>("POST", `/api/apps/${app}/rollback`, { release }),
  ambientes: (app: string) => request<AmbientesVista>("GET", `/api/apps/${app}/ambientes`),
  promover: (app: string, ambiente: string, number: number) =>
    request<{ ambiente: string; number: number }>("POST", `/api/apps/${app}/ambientes/${ambiente}/promover`, { number }),
};
