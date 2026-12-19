import { request } from "./cliente";

// ---- the top bar's search: places, settings and the book's sections (api.IndiceBuscable) ----

/** A place or setting of rendimiento the search opens, in the reader's language, and its book page (under the book's address). */
export interface LugarBuscable { ruta: string; nombre: string; que: string; claves?: string; libro?: string }
/** A section of the book: its heading, its page and its address under the book's (with its anchor). */
export interface SeccionLibro { titulo: string; pagina: string; ruta: string }
export interface IndiceBuscable { lugares: LugarBuscable[]; secciones: SeccionLibro[]; libro: string }

export default {
  buscar: () => request<IndiceBuscable>("GET", "/api/buscar"),
};
