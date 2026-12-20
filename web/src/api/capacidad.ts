import { request } from "./cliente";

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
export interface SugerirCapacidad {
  desde: string;
  pasos: number;
  corridas: number;
  nodos: { nodo: string; pasos: number; fallas: number; infra: number; tasa: number; fuera: boolean }[];
  sugerencias: SugerenciaCapacidad[];
}

/** What a step asks for, used and would ask for: CPU in milli-cores, memory in bytes (encargo 189). */
export interface MedidaRecurso {
  pide: number;
  uso: number;
  pediria: number;
  porque: "aprendiendo" | "uso" | "esperando" | "bajando" | "tope" | "memoria" | "tiempo" | "turno" | "fijado";
}
export interface PasoMedido {
  paso: string;
  /** Empty before its first measure. */
  arch?: string;
  /** Good runs it needs before its use counts, and how many it has (20 at most). */
  necesita: number;
  buenas: number;
  cpu: MedidaRecurso;
  memoria: MedidaRecurso;
}
export interface MedidaDeApp {
  /** Whether the platform has a metrics store: without it nothing is measured. */
  metricas: boolean;
  pasos: PasoMedido[];
}

export default {
  nodos: (app: string) => request<NodosDeApp>("GET", `/api/apps/${app}/nodos`),
  medida: (app: string) => request<MedidaDeApp>("GET", `/api/apps/${app}/medida`),
};
