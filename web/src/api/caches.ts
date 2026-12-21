import { request } from "./cliente";

/** The CI caches' maintenance (Ruta 358): off until a person turns it on; percents are of a node's disk, free. */
export interface AjusteCaches {
  encendido: boolean;
  metaPct: number;
  disparoPct: number;
  por?: string;
  at?: string;
}
/** A CI cache on a node's disk, and whose it is (no app: no step that ran lately has it). */
export interface CacheCI {
  nombre: string;
  bytes: number;
  usada: string;
  app?: string;
  paso?: string;
  lugar?: number;
  enUso?: boolean;
  /** The maintenance would remove it now to get to its target. */
  sugerida?: boolean;
}
export interface CachesNodo {
  nodo: string;
  /** It keeps caches on its own disk (a node «a ratos»). */
  guarda: boolean;
  /** Why it takes no steps, in the taquilla's words. */
  motivos: string[];
  librePct?: number;
  deMetricas: boolean;
  total: number;
  libre: number;
  medidaAt?: string;
  error?: string;
  caches: CacheCI[];
  ocupan: number;
  recuperable: number;
  restos: number;
  ajenas: number;
  ajenasBytes: number;
  abierta?: "medir" | "limpiar";
}
export interface BuildkitCache {
  demonio: string;
  nodo?: string;
  total: number;
  recuperable: number;
  medidaAt?: string;
  error?: string;
}
export interface CacheLimpia {
  nombre: string;
  bytes: number;
  motivo: "borrada" | "en-uso" | "usada" | "no-esta" | "montada" | "nombre" | "meta" | "error" | "sin-senal";
}
/** A measure or a cleaning asked on a node, and how it went. */
export interface TareaCaches {
  id: number;
  nodo: string;
  que: "medir" | "limpiar";
  sola: boolean;
  por: string;
  metaBytes: number;
  estado: "pedida" | "en-curso" | "hecha" | "fallo" | "interrumpida";
  resultado: { total: number; antes: number; despues: number; caches: CacheLimpia[] } | null;
  error?: string;
  pedidaAt: string;
  terminadaAt: string | null;
}
export interface CachesVista {
  ajuste: AjusteCaches;
  pisoPct: number;
  nodos: CachesNodo[];
  volumenes: { nombre: string; app: string; bytes: number }[];
  buildkit: BuildkitCache[];
  tareas: TareaCaches[];
}

const nodo = (n: string) => `/api/environment/caches/nodos/${encodeURIComponent(n)}`;

export const cachesApi = {
  ver: () => request<CachesVista>("GET", "/api/environment/caches"),
  guardar: (a: Pick<AjusteCaches, "encendido" | "metaPct" | "disparoPct">) => request<CachesVista>("PUT", "/api/environment/caches", a),
  medir: (n: string) => request<CachesVista>("POST", `${nodo(n)}/medir`),
  /** Asks to remove these, each as it was seen: one used since stays. */
  limpiar: (n: string, caches: Pick<CacheCI, "nombre" | "usada">[]) =>
    request<CachesVista>("POST", `${nodo(n)}/limpiar`, { caches: caches.map(({ nombre, usada }) => ({ nombre, usada })) }),
};
