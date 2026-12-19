import { request } from "./cliente";

/** The permissions an agent may have (internal/store/permisos.go, Ruta 184). */
export type PermisoId = "code_read" | "platform_read" | "infra_read" | "sandbox" | "copies_read" | "effects";
/** Off: the tool is not offered; ask: it asks a person; always: it uses it. */
export type PermisoModo = "off" | "ask" | "always";
/** One permission of a subject: its mode, and the apps it is limited to (none: all). */
export interface Permiso { permiso: PermisoId; modo: PermisoModo; apps: string[]; set: boolean; alcance?: string; updatedBy?: string; updatedAt?: string }
/** A subject: one of the platform's agents (by a stable id, such as "coder") or an MCP key ("mcp:<id>"). */
export interface PermisoSujeto { id: string; kind: "agent" | "mcp"; name?: string; role?: string; permisos: Permiso[] }
/** A person's yes to an agent: once, while an encargo (or a key's cargo) lasts, or always for one app. */
export interface PermisoDado {
  id: number; sujeto: string; permiso: PermisoId; app: string; alcance: "once" | "encargo" | "cargo" | "always";
  accion?: string; encargoId?: number; cargoId?: number; pedidoId?: number; grantedBy: string; grantedAt: string; usedAt?: string;
}
export interface PermisosView { sujetos: PermisoSujeto[]; dados: PermisoDado[]; apps: string[]; reglas?: PermisoRegla[]; acciones?: AccionPermiso[] }
/** Who a rule is about (encargo 125): everyone, the platform's agents, the MCP keys, one subject, a person (who made the key) or their SSO group. */
export type ReglaQuien = "todos" | "agentes" | "llaves" | "sujeto" | "persona" | "grupo";
export type ReglaEfecto = "permitir" | "pedir" | "negar";
/** One action a rule can name (store.AccionesPermiso), with the permission it falls under. */
export interface AccionPermiso { id: string; permiso: PermisoId; efecto: boolean }
/** A permission rule (store.PermisoRegla): the first that matches decides; none, the modes above (the default rule). */
export interface PermisoRegla {
  id: number; orden: number; nombre: string; porque: string; quienTipo: ReglaQuien; quien: string;
  acciones: string[]; apps: string[]; ramas: string[]; cargo: boolean; ramaPropia: boolean;
  dias: number[]; horaDesde: number; horaHasta: number; zona: string; efecto: ReglaEfecto; personas: number; activa: boolean;
  createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string;
}
/** Which rule decided: a written one, or the default (a permission's mode). */
export interface ReglaRef { id?: number; nombre?: string; porque?: string; omision?: boolean; permiso?: PermisoId; modo?: PermisoModo }
/** One row of «what may this key do?». */
export interface PermisoSimulado { accion: string; permiso: PermisoId; efecto: ReglaEfecto; dado?: boolean; personas?: number; regla: ReglaRef | null; fuera?: boolean }
/** What an agent asked a person's permission for (store.PermisoPedido). */
export interface PermisoPedido {
  id: number; sujeto: string; permiso: PermisoId; app: string; tool?: string; accion?: string; que: string; porQue: string; ventana?: string;
  encargoId?: number; cargoId?: number; askedBy: string; askedAt: string; encargoTitle?: string; keyName?: string;
  /** How many people's yes it needs (a rule may ask two), who said yes so far, and the rule that asked. */
  personas?: number; sies?: string[]; regla?: string;
}
export type PermisoRespuesta = "once" | "encargo" | "always" | "no";

export default {
  permisos: () => request<PermisosView>("GET", "/api/permisos"),
  savePermisos: (sujeto: string, permisos: Pick<Permiso, "permiso" | "modo" | "apps">[]) =>
    request<PermisoSujeto>("PUT", `/api/permisos/${encodeURIComponent(sujeto)}`, { permisos }),
  quitarPermiso: (id: number) => request<void>("DELETE", `/api/permisos/dados/${id}`),
  answerPermiso: (id: number, answer: PermisoRespuesta) => request<{ pedido: PermisoPedido; dado?: PermisoDado | null; faltan?: number }>("POST", `/api/permisos/pedidos/${id}`, { answer }),
  guardarRegla: (r: Omit<PermisoRegla, "id"> & { id?: number }) =>
    r.id ? request<PermisoRegla>("PUT", `/api/permisos/reglas/${r.id}`, r) : request<PermisoRegla>("POST", "/api/permisos/reglas", r),
  borrarRegla: (id: number) => request<void>("DELETE", `/api/permisos/reglas/${id}`),
  simularPermisos: (sujeto: string, app: string, rama: string) =>
    request<{ sujeto: string; app: string; rama: string; acciones: PermisoSimulado[] }>("GET",
      `/api/permisos/simular?sujeto=${encodeURIComponent(sujeto)}&app=${encodeURIComponent(app)}&rama=${encodeURIComponent(rama)}`),
};
