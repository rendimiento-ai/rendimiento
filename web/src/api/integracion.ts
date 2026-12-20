import { request } from "./cliente";

/** A week, or the last 30 days (internal/vueltas.Periodo). null: not known, which is not zero. */
export interface PeriodoIntegracion {
  inicio: string;
  fin: string;
  /** It starts before this was kept: its numbers are «at least». */
  parcial: boolean;
  choques: number | null;
  integradas: number | null;
  vueltas: number | null;
  por_traer: number | null;
  con_traer: number | null;
  /** Runs of which it is not known whether they came from bringing the default branch in. */
  sin_base: number;
  espera_min: number | null;
  seguidas: number | null;
}

/** What an app's branches go through before they are merged (internal/vueltas.Medida, encargo 183). */
export interface Integracion {
  desde: string;
  total: PeriodoIntegracion;
  /** Oldest first, as the days. */
  semanas: PeriodoIntegracion[];
  archivos: { archivo: string; ramas: number }[];
  ramas: { rama: string; integrada: string; vueltas: number; por_traer: number | null; espera_min: number | null }[];
  dias: { dia: string; ramas: number | null; principal: number | null }[];
  metodos: { lineas: number; sintaxis: number; agente: number; persona: number } | null;
}

export default {
  integracion: (app: string) => request<Integracion>("GET", `/api/apps/${app}/vueltas`),
};
