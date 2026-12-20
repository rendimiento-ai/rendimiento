import { enviarPieza, request } from "./cliente";
import type { ARatosNodo, Capacity, CapacityView, CifrasNodo, SugerirCapacidad } from "./capacidad";
import type { ExternosVista, PruebaTrampa, TrampasVista, VolcadosOSV } from "./seguridad";

// ---- environment ----

export type EnvStatus = "ok" | "warning" | "missing" | "error";

export interface EnvCheck {
  id: string;
  name: string;
  category: string;
  required: boolean;
  status: EnvStatus;
  summary: string;
  details?: string[];
  version?: string;
  fix?: string;
  /** An optional integration that is not set up (and need not be). */
  off?: boolean;
  /** The book's page on it, from the book's root ("environment/deploy/#cluster-certificates"). */
  guide?: string;
}

export interface EnvProvider {
  slot: string;
  title: string;
  active: string;
  name: string;
  status: EnvStatus;
  detail: string;
  options: { id: string; name: string; available: boolean }[];
  /** DNS only: how many zones it manages, and when its token expires (when it says). */
  zones?: number;
  expiresAt?: string;
}

export interface EnvNode {
  name: string;
  roles?: string[];
  ready: boolean;
  arch: string;
  os: string;
  kubelet: string;
  pressure?: string[];
  pods: number;
  cpuCores: number;
  cpuUsed?: number;
  memBytes: number;
  memUsed?: number;
  // What its pods ask for: the scheduler places by this, not by use.
  cpuReserved: number;
  memReserved: number;
  unschedulable?: boolean;
  // On only sometimes (a desktop that helps CI while it is on): off is its normal state.
  aRatos?: boolean;
}

// A platform setting that changes live (api.SettingView): the value in
// force, the ConfigMap's, and the one saved on this page, which wins.
export interface LiveSetting {
  key: string;
  group: "boundary" | "quota" | "ai";
  cluster: boolean;
  value: string;
  env: string;
  saved?: { value: string; updatedBy: string; updatedAt: string };
  applies: boolean;
}
export interface FixedSetting {
  key: string;
  value?: string;
  secret?: boolean;
  set: boolean;
}
export interface SettingsView {
  live: LiveSetting[];
  invalid?: string;
  fixed: FixedSetting[];
  ingressNamespace: string;
  platformNamespace: string;
  /** How many apps the platform runs, and those the boundary leaves out, with why. */
  apps: number;
  outside?: Record<string, "shared" | "node">;
  nodes?: Record<string, string[]>;
  /** The cluster is still being looked at for outside: ask again shortly. */
  outsidePending?: boolean;
}
// Who calls apps across the boundary (api.BoundaryCheck): a guide, from
// the workloads' environment, not from traffic.
export interface BoundaryCheck {
  callers: { namespace: string; calls: string[]; in: boolean }[];
  ingressNamespace: string;
  ingressFound: boolean;
  /** The services catalog is still being read: callers is empty, ask again shortly. */
  pending?: boolean;
}

export interface EnvProblem {
  kind: string;
  namespace: string;
  name: string;
  reason: string;
  since?: string;
}

export interface EnvReport {
  generatedAt: string;
  overall: EnvStatus;
  summary: string;
  cluster: { distribution: string; name: string; version: string; nodes: number; nodesReady: number; pods: number; namespaces: number; certificates?: number; certificatesBad?: number };
  providers: EnvProvider[];
  checks: EnvCheck[];
  nodes: EnvNode[];
  problems: EnvProblem[] | null;
  ddns?: { enabled: boolean; ip?: string; checkedAt?: string; changedAt?: string; error?: string };
}

export interface RestoreDrillAttempt {
  backup: string;
  startedAt: string;
  finishedAt: string;
  result: "verified" | "backup_unavailable" | "restore_failed" | "data_mismatch" | "cleanup_failed";
}

export interface RestoreDrillStatus {
  app?: string;
  lastAttempt: RestoreDrillAttempt;
  lastSuccess?: RestoreDrillAttempt;
}

export const envApi = {
  restoreDrills: () => request<RestoreDrillStatus[]>("GET", "/api/environment/restore-drills"),
  restoreDrillTargets: () => request<string[]>("GET", "/api/environment/restore-drills/targets"),
  restoreDrillResult: (id: number) => request<{ result?: RestoreDrillAttempt["result"] }>("GET", `/api/environment/restore-drills/${id}`),
  queueRestoreDrill: (app: string) => request<{ id: number }>("POST", "/api/environment/restore-drills", { app }),
  report: (refresh = false) => request<EnvReport>("GET", `/api/environment${refresh ? "?refresh=1" : ""}`),
  dnsSync: () => request<{ ip: string; changed: boolean; updated: string[] | null }>("POST", "/api/dns/sync"),
  testEmail: () => request<{ sent: boolean; to: string[] }>("POST", "/api/notifications/test"),
  version: () => request<PlatformVersion>("GET", "/api/platform/version"),
  install: (version: string) => request<void>("POST", "/api/platform/install", { version }),
  goBack: () => request<void>("POST", "/api/platform/back"),
  autoUpdate: (on: boolean) => request<void>("PUT", "/api/platform/auto-update", { on }),
  published: (refresh = false) => request<Published>("GET", `/api/platform/published${refresh ? "?refresh=1" : ""}`),
  update: (release: number) => request<PlatformRelease>("POST", "/api/platform/update", { release }),
  /** Updates to a version imported from its signed package (encargo 122). */
  updateImportada: (importada: number) => request<PlatformRelease>("POST", "/api/platform/update", { importada }),
  importaciones: () => request<VistaImportar>("GET", "/api/platform/importar"),
  parteImportar: (n: number, pieza: Blob) => enviarPieza(`/api/platform/importar/partes/${n}`, pieza),
  pedirImportar: (partes: number) => request<VistaImportar>("POST", "/api/platform/importar", { partes }),
  capacity: () => request<CapacityView>("GET", "/api/environment/capacity"),
  // The nodes «a ratos» are left out: their drawers set them.
  saveCapacity: (c: Capacity) => request<CapacityView>("PUT", "/api/environment/capacity", { ...c, aRatos: undefined }),
  /** «Sugerir» (encargo 128): what the last two weeks say of the capacity; it changes nothing. */
  sugerir: () => request<SugerirCapacidad>("GET", "/api/environment/capacity/sugerir"),
  /** Honeytokens (decision 276): how many, where, the last look, what was caught. */
  trampas: () => request<TrampasVista>("GET", "/api/environment/trampas"),
  probarTrampas: () => request<PruebaTrampa>("POST", "/api/environment/trampas/probar"),
  rotarTrampas: () => request<TrampasVista>("POST", "/api/environment/trampas/rotar"),
  externos: () => request<ExternosVista>("GET", "/api/environment/externos"),
  probarExternos: () => request<ExternosVista>("POST", "/api/environment/externos/probar"),
  /** The mirror of OSV at home (encargo 169): its dumps, uploaded in pieces and then read by the control service. */
  volcadosOSV: () => request<VolcadosOSV>("GET", "/api/osv/volcados"),
  parteOSV: (eco: string, n: number, pieza: Blob) => enviarPieza(`/api/osv/volcados/${encodeURIComponent(eco)}/partes/${n}`, pieza),
  cargarOSV: (eco: string, partes: number) => request<VolcadosOSV>("POST", `/api/osv/volcados/${encodeURIComponent(eco)}/cargar`, { partes }),
  borrarOSV: (eco: string) => request<VolcadosOSV>("DELETE", `/api/osv/volcados/${encodeURIComponent(eco)}`),
  cifrasNodo: (node: string) => request<CifrasNodo>("GET", `/api/environment/nodes/${encodeURIComponent(node)}/cifras`),
  saveARatos: (node: string, a: ARatosNodo) => request<CapacityView>("PUT", `/api/environment/a-ratos/${encodeURIComponent(node)}`, a),
  settings: () => request<SettingsView>("GET", "/api/environment/settings"),
  saveSetting: (key: string, value: string) => request<SettingsView>("PUT", `/api/environment/settings/${key}`, { value }),
  forgetSetting: (key: string) => request<SettingsView>("DELETE", `/api/environment/settings/${key}`),
  boundaryCheck: () => request<BoundaryCheck>("GET", "/api/environment/settings/boundary-check"),
  llaves: () => request<LlavesView>("GET", "/api/llaves"),
  cambiarLlave: (id: string, value: string, sendTest = false, user?: string) =>
    request<LlaveResultado>("POST", `/api/llaves/${id}`, { value, sendTest, ...(user !== undefined ? { user } : {}) }),
  probarAjuste: (id: string, values: Record<string, string>) => request<AjusteResultado>("POST", `/api/ajustes-probados/${id}/prueba`, { values }),
  cambiarAjuste: (id: string, values: Record<string, string>, ficha: string) => request<AjusteResultado>("POST", `/api/ajustes-probados/${id}`, { values, ficha }),
  volverAjuste: (id: string) => request<AjusteResultado>("DELETE", `/api/ajustes-probados/${id}`),
};

/** A key on the Keys and settings page (api.LlaveView): never its value. */
export interface Llave {
  id: "cloudflare" | "correo" | "ia" | "r2" | "registros" | "umami";
  set: boolean;
  /** It changes here now; externa: it is not the platform's (something outside it uses it); reason: why it does not change here. */
  cambiable: boolean;
  externa?: boolean;
  reason?: string;
  /** The key is two values: who (an access key's id, a user name) and its secret. */
  usuario?: boolean;
  cambiadaPor?: string;
  cambiadaEn?: string;
  venceEn?: string;
  zonas?: number;
}
/** The Keys and settings page (api.LlavesView). */
export interface LlavesView {
  llaves: Llave[];
  ajustes: AjusteProbado[];
  helm: string[];
}
/** A setting tested before it changes (api.AjusteProbadoView): each variable's value in use and the ConfigMap's. */
export interface AjusteProbado {
  id: "registro" | "dns" | "emisor" | "almacenamiento" | "entrada" | "direccion";
  valores: { key: string; value: string; env: string; savedBy?: string; savedAt?: string; pendiente?: string }[];
  cambiable: boolean;
  reason?: string;
  /** A value saved here wins over the ConfigMap's. */
  guardado?: boolean;
}
/** How a test or a change of a setting went (probados.Resultado). */
export interface AjusteResultado {
  ajuste: string;
  valores: Record<string, string>;
  pasa: boolean;
  pasos: { id: string; ok: boolean; detail?: string }[];
  ficha?: string;
  guardado?: boolean;
  reinicio?: string;
}
/** How changing a key went (llaves.Resultado): every step tried, and whether it was saved. */
export interface LlaveResultado {
  llave: string;
  guardada: boolean;
  pasos: { id: "verify" | "zones" | "record" | "send" | "bucket" | "object" | "websites" | "save" | "apply"; ok: boolean; detail?: string }[];
  venceEn?: string;
  avisoEn?: string;
}

// rendimiento's own versions: the images its repository's builds made.
export interface PlatformRelease {
  /** A release of the platform's own builds; 0 or absent for an imported package. */
  release?: number;
  /** The import's id, for a version imported from its signed package (encargo 122). */
  importada?: number;
  /** The imported package's version name. */
  version?: string;
  sha: string;
  image: string;
  at: string;
}

/** What an imported package brought (importar.Resumen). */
export interface ResumenImportado {
  version: string;
  sha?: string;
  fecha?: string;
  notas?: string;
  digest?: string;
  plataformas?: string[];
  deploy?: string[];
  migraciones?: string[];
  osv?: { ecosistema: string; avisos: number }[];
  archivos: number;
  bytes: number;
}

/** One package of a version, imported or being imported (importar.Importacion). */
export interface Importacion {
  id: number;
  origen: "subida" | "carpeta";
  archivo?: string;
  por?: string;
  estado: "pendiente" | "importando" | "lista" | "fallo";
  error?: string;
  imagen?: string;
  creada: string;
  hecha?: string;
  resumen?: ResumenImportado;
}

/** The Environment page's «Import version» (api.VistaImportar). */
export interface VistaImportar {
  importaciones: Importacion[];
  pieza: number;
  carpeta: boolean;
  registro?: string;
  nadaExterno: boolean;
}

/** Which rendimiento is published (api.Published), for the platform's administrators. */
export interface Published {
  version: string;
  how: "computer" | "self" | "helm";
  latest?: { version: string; notas: string; url: string; fecha: string; firmada: boolean };
  newer: boolean;
  onlyFix: boolean;
  error?: string;
  canInstall: boolean; // this computer installs it itself
  auto: boolean; // fix releases install themselves
  previous?: string; // the version kept to go back to
  lastChange?: { de: string; a: string; cuando: string; regreso?: boolean; quien?: string };
  /** On a computer, the file of NAME=value lines its service reads at start (api.ArchivoAjustes); none when it was started by hand or in a container. */
  settings?: { path: string; restart: string; inside?: string };
}

export interface PlatformVersion {
  enabled: boolean;
  status?: {
    app: string;
    running?: string;
    current?: PlatformRelease;
    latest?: PlatformRelease;
    available: boolean;
    // The platform's manifests (deploy/) changed since the commit `make
    // deploy` last applied: the Update button does not apply them.
    manifests?: { applied?: string; changed?: string[] };
  };
}

/** A publish going on (platform.Publicacion): what Dormir waits for, or cuts. */
export interface Publicacion {
  app: string;
  run?: number; // the deploying run (none: its release starts or is watched)
  paso?: number; // steps done
  pasos?: number; // of these
  actual?: number; // the release the app runs now, the one it stays on when cut
}

/** What a wake did (store.Despertar), for the summary after it. */
export interface ResumenDespertar {
  desde: string;
  hasta: string;
  por?: string; // who woke it ("reloj": its hour; "": it started again)
  apps: string[]; // the apps whose containers started again
  esperada?: string; // the publish it waited for before sleeping
  avisos: number; // webhooks handled, in the order they came
  fallidos?: number; // of them, those that could not be
  repetidas: number[]; // the runs sleep cut, which run again
  problema?: string; // what could not start again
}

/** rendimiento's sleep on a computer (platform.EstadoSueno). */
export interface Sueno {
  estado: "despierto" | "durmiendose" | "dormido";
  apagar: boolean; // «Apagar del todo» was asked
  desde?: string;
  por?: string;
  esperada?: string;
  despertarA: string; // the hour it wakes by itself ("08:00"; "" off)
  alArrancar: boolean;
  tapa: boolean; // «Dormir al cerrar la tapa» (the desktop app's)
  resumen?: ResumenDespertar;
  avisos: number; // webhooks waiting for the wake
  corriendo: number; // runs going now
  publicando: Publicacion[];
  despiertaA?: string; // when it wakes by itself
}

export const suenoApi = {
  estado: () => request<Sueno>("GET", "/api/dormir"),
  dormir: (ya: boolean, apagar: boolean) => request<Sueno>("POST", "/api/dormir", { ya, apagar }),
  despertar: () => request<Sueno>("POST", "/api/despertar"),
  opciones: (despertarA: string, tapa: boolean) => request<Sueno>("PUT", "/api/dormir/opciones", { despertarA, tapa }),
};

export default {
  zones: () => request<string[]>("GET", "/api/zones"),
};
