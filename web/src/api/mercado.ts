import { request } from "./cliente";
import type { App } from "./aplicaciones";

// ---- el Mercado (pages made from a form; internal/mercado) ----

export type TipoPagina = "personal" | "negocio" | "evento" | "portafolio";
export type PaletaPagina = "cempasuchil" | "grana" | "anil" | "nopal" | "rosa";
export type TipoEnlace = "instagram" | "facebook" | "tiktok" | "whatsapp" | "correo" | "telefono" | "web";

/** A page as the form fills it (pagina.json). Photos are repository paths
 *  (fotos/…) or data: URLs of photos just added. */
export interface Pagina {
  tipo: TipoPagina;
  idioma: "es" | "en";
  nombre: string;
  lema?: string;
  sobre?: string;
  paleta: PaletaPagina;
  foto?: string;
  galeria?: string[];
  detalles?: { etiqueta: string; texto: string }[];
  enlaces?: { tipo: TipoEnlace; valor: string }[];
}

/** A stall of the Mercado: its card and its app's state. */
export interface Puesto extends App {
  appId: number;
  app: string;
  owner: string;
  tipo: TipoPagina;
  nombre: string;
  updatedAt: string;
}

export default {
  mercado: () => request<{ enabled: boolean; org?: string; puestos: Puesto[] }>("GET", "/api/mercado"),
  previewPagina: (pagina: Pagina, dominio?: string) => request<{ html: string }>("POST", "/api/mercado/preview", { pagina, dominio }),
  openPuesto: (pagina: Pagina, dominio: string) => request<App>("POST", "/api/mercado", { pagina, dominio }),
  puesto: (app: string) => request<{ puesto: Puesto; pagina: Pagina; dominio: string; repo: string }>("GET", `/api/mercado/${app}`),
  savePuesto: (app: string, pagina: Pagina) => request<void>("PUT", `/api/mercado/${app}`, { pagina }),
};
