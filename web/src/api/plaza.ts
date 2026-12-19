import { request } from "./cliente";

/** What El Pregonero says of the inbox: the numbers always; its words once written for this same inbox (encargo 127). */
export interface Pregon {
  listas: number;
  limpias: number;
  cuidado: number;
  migraciones: number;
  titular?: string;
  puntos?: string[];
  /** A short summary of each branch that says nothing of itself, by "app/branch". */
  resumenes?: Record<string, string>;
  hecho?: string;
  /** Its words for this inbox are being written now: the page shows where they go, and looks again soon. */
  escribiendo?: boolean;
}

/** When El Pregonero's summary of the day goes out by email. */
export interface PregoneroAjustes { apagado: boolean; horas: string[]; horasEfectivas: string[]; timeZone: string; correo: boolean; updatedBy?: string }

/** A comment someone wrote to the team (internal/store.Opinion), as the team's page shows it. */
export type ClaseOpinion = "ya_existe" | "nuevo" | "falla" | "sin_sentido";
export type EstadoOpinion = "por_revisar" | "respondido" | "descartado";
export interface Opinion {
  id: number;
  origen: "app" | "formulario";
  texto: string;
  idioma: string;
  nombre?: string;
  datos?: { version?: string; modo?: string; motor?: string; so?: string };
  estado: EstadoOpinion;
  clase?: ClaseOpinion | "";
  resumen?: string;
  borrador?: string;
  respuesta?: string;
  createdAt: string;
  coincidencias: string[]; // "libro:guide/ai/", "ruta:105", "opinion:7"
  grupo?: number;
  clasificadaAt?: string;
  iaError?: string;
  rutaId?: number; // the Ruta entry a person made of it
}
/** Writing to the team from this installation (decision 145): whether comments may go, exactly what goes, and the person's own. */
export interface AlEquipo {
  encendidos: boolean;
  porque?: string;
  vista: { texto: string; idioma?: string; datos: { version: string; modo: string; motor: string; so: string }; ficha: string };
  mios: { id: number; texto: string; remoto: number; respuesta?: string; respondidoPor?: string; respondidoAt?: string; visto: boolean; createdAt: string }[];
}
export interface OpinionDetalle extends Opinion {
  correo?: string;
  respondidoPor?: string;
  respondidoAt?: string;
}

export default {
  alEquipo: () => request<AlEquipo>("GET", "/api/al-equipo"),
  escribirAlEquipo: (texto: string) => request<AlEquipo>("POST", "/api/al-equipo", { texto }),
  respuestasDelEquipo: () => request<{ sinVer: number }>("GET", "/api/al-equipo/sin-ver"),
  opiniones: () => request<Opinion[]>("GET", "/api/opiniones"),
  opinion: (id: number) => request<OpinionDetalle>("GET", `/api/opiniones/${id}`),
  cambiarOpinion: (id: number, c: { clase?: ClaseOpinion; estado?: "por_revisar" | "descartado"; grupo?: number; borrador?: string }) =>
    request<OpinionDetalle>("PUT", `/api/opiniones/${id}`, c),
  reclasificarOpinion: (id: number) => request<void>("POST", `/api/opiniones/${id}/reclasificar`, {}),
  pasarOpinionALaRuta: (id: number) => request<OpinionDetalle>("POST", `/api/opiniones/${id}/ruta`, {}),
  responderOpinion: (id: number, respuesta: string) => request<OpinionDetalle>("POST", `/api/opiniones/${id}/respuesta`, { respuesta }),
  opinionesPorRevisar: () => request<{ porRevisar: number }>("GET", "/api/opiniones/cuenta"),
  /** A comment for the team from the public form (decision 145); received only where señales are. */
  enviarComentario: (c: { texto: string; correo: string; nombre: string; idioma: string; sitio: string }) =>
    request<{ id: number }>("POST", "/api/senales/comentarios", c),
  /** When El Pregonero's summary of the day goes out. */
  pregonero: () => request<PregoneroAjustes>("GET", "/api/bandeja/pregonero"),
  guardarPregonero: (a: { apagado: boolean; horas: string[] }) => request<PregoneroAjustes>("PUT", "/api/bandeja/pregonero", a),
};
