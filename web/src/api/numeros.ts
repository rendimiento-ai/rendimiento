import { request } from "./cliente";
import type { VerifyStatus } from "./entregas";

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
/** One side of a stage (api.MedidasEtapa): views a day, pages for each run opened, time to data, the section opened most. */
export interface MedidasEtapa { vistasDia: number; paginasPorCorrida?: number; msDatos?: number; seccion?: string; seccionParte?: number }
/** A release of rendimiento that changed the interface, and the same days before and after it (api.Etapa). */
export interface Etapa {
  release: number; at: string; sha: string; rama?: string; pull?: number; texto: string;
  dias: number; pocos: boolean; antes: MedidasEtapa; despues: MedidasEtapa;
}
/** The Uso page's stages (api.EtapasView): the days' views and each stage; sin "propia" when rendimiento does not build itself. */
export interface EtapasView { dias: { dia: string; vistas: number; medidas: number; msTotal: number }[]; etapas: Etapa[]; sin?: string }

/** The Use page (api.UsoView): the switch and the totals of the last days. */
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
  total?: { visits: number[]; pageviews: number[] };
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

export default {
  delivery: () => request<DeliveryReport>("GET", "/api/stats/delivery"),
  dailyVisits: () => request<DailyVisits>("GET", "/api/stats/visits?daily=1"),
  visitsSummary: () => request<VisitsSummary>("GET", "/api/stats/visits"),
  visits: (app: string, range: VisitRange, day?: string) =>
    request<Visits>("GET", `/api/apps/${app}/visits?${range === "day" && day ? `day=${day}` : `range=${range}`}`),
  /** Only the totals and the chart's series (no top lists or visitors): what an app's page shows above its tabs and on its overview, two of Umami's queries instead of eight. */
  visitsBrief: (app: string, range: "24h" | "7d") => request<Visits>("GET", `/api/apps/${app}/visits?range=${range}&brief=1`),
  visitActivity: (app: string, site: string, session: string, from: string, to: string) =>
    request<VisitStep[]>("GET", `/api/apps/${app}/visits/${encodeURIComponent(site)}/sessions/${encodeURIComponent(session)}?from=${Date.parse(from)}&to=${Date.parse(to)}`),
  senales: () => request<SenalesView>("GET", "/api/senales/estado"),
  uso: (dias: number) => request<UsoView>("GET", `/api/uso?dias=${dias}`),
  usoEtapas: (dias: number) => request<EtapasView>("GET", `/api/uso/etapas?dias=${dias}`),
  putUso: (encendido: boolean, dias: number) => request<UsoView>("PUT", `/api/uso?dias=${dias}`, { encendido }),
  putSenales: (cambio: { encendidas?: boolean; avisoVisto?: boolean }) => request<SenalesView>("PUT", "/api/senales/estado", cambio),
  instalaciones: () => request<Instalacion[]>("GET", "/api/senales/instalaciones"),
  marcarEquipo: (id: string, equipo: boolean) => request<void>("PUT", `/api/senales/instalaciones/${id}/equipo`, { equipo }),
  reliability: (app: string, range: ReliabilityRange) => request<Reliability>("GET", `/api/apps/${app}/reliability?range=${range}`),
};
