import { request } from "./cliente";

/** One object where an environment deploys that no file in git describes (destino.Ajeno, encargo 162). */
export interface CorreAjeno {
  /** Its Kubernetes kind: CronJob, Deployment, ConfigMap… */
  tipo: string;
  nombre: string;
  imagenes?: string[];
  creado?: string;
  /** A word on what it is: a CronJob's schedule, a Deployment's replicas. Never a value of its variables. */
  detalle?: string;
}

/** What runs in one environment's namespace (platform.CorreAmbiente). */
export interface CorreAmbiente {
  ambiente: string;
  donde: string;
  espacio?: string;
  /** How many objects there are rendimiento's. */
  nuestros: number;
  ajenos?: CorreAjeno[];
  imagenes?: string[];
  /** The kinds that could not be listed: permiso when the cluster refuses it, else the error. The rest still comes. */
  sinLeer?: { tipo: string; permiso?: boolean; error?: string }[];
  /** What its pods ask for, beside what the cluster has. */
  uso?: { cpu: string; memoria: string; pctCpu: number; pctMemoria: number; pods: number };
}

/** A container on this computer that belongs to no project (destino.Suelto). */
export interface CorreSuelto {
  nombre: string;
  imagen: string;
  corriendo: boolean;
  estado?: string;
  /** The app it was made for, when that app is gone. */
  de?: string;
}

/** An adoption whose pull request is open (store.Adopcion). */
export interface CorreAdopcion {
  id: number;
  ambiente: string;
  tipo: string;
  nombre: string;
  /** The entry it adds to rendimiento.yaml. */
  entrada: string;
  numero: number;
  url: string;
  por: string;
  creada: string;
}

/** One thing that asks for attention (platform.AvisoCorre). */
export interface CorreAviso {
  tipo: "seguridad" | "sin-revisar" | "certificado";
  nivel: "ok" | "atencion" | "urgente";
  imagen?: string;
  paquete?: string;
  version?: string;
  ambientes?: string[];
  avisos?: { id: string; resumen?: string; severidad?: string }[];
  /** For sin-revisar: sin-version, consulta, apagado or propias (the images rendimiento built); for a server's packages
   * also sin-volcado (the mirror at home has none of its system) or sistema (OSV does not name its system's packages). */
  motivo?: string;
  vence?: string;
  dias?: number;
  k3s?: boolean;
  propias?: number;
  /** For a system package: the server and the systemd service that run it (pendiente 348); imagen is empty then. */
  servidor?: string;
  servicio?: string;
}

/** A systemd service that runs on a server of one's own (servidor.ServicioSistema). */
export interface ServicioSistema {
  nombre: string;
  descripcion?: string;
  /** Its sub-state: running, exited… */
  estado: string;
  /** The system package its unit or program came from, and the version installed (pendiente 348). */
  paquete?: string;
  version?: string;
  /** Its source package and the OSV ecosystem of the server's system (Debian:12), where OSV knows it. */
  fuente?: string;
  ecosistema?: string;
}

/** What runs on a server of one's own besides rendimiento's (destino.CorreServidor, encargo 163). */
export interface CorreServidor {
  servidor: string;
  nuestros: number;
  sueltos?: CorreSuelto[];
  servicios?: ServicioSistema[];
  imagenes?: string[];
}

/** What runs on a server an app's environments run on (platform.CorreEnServidor). */
export interface CorreEnServidor extends CorreServidor {
  ambientes: string[];
  error?: string;
}

/** «What runs there» (platform.CorreVista, encargo 162). */
export interface CorreVista {
  /** cluster, computer, or "" where rendimiento deploys nowhere it can read. */
  donde: "cluster" | "computer" | "";
  ambientes?: CorreAmbiente[];
  sueltos?: CorreSuelto[];
  nuestros?: number;
  /** The servers of one's own the app's environments run on (encargo 163). */
  servidores?: CorreEnServidor[];
  adopciones?: CorreAdopcion[];
  avisos?: CorreAviso[];
  destino: string;
  notas?: string[];
}

/** A server of one's own, over SSH, where environments can run (platform.ServidorVista, encargo 163). */
export interface Servidor {
  nombre: string;
  host: string;
  puerto?: number;
  usuario: string;
  /** The line to add to the server's ~/.ssh/authorized_keys. The private half never leaves rendimiento. */
  llavePublica: string;
  /** The fingerprint a person confirmed (SHA256:…); none until the first one is confirmed. */
  huella?: string;
  confirmadaPor?: string;
  confirmadaEl?: string;
  /** Its environments' services listen on the server's network too, not only its 127.0.0.1. */
  publicar?: boolean;
  creado: string;
  /** The environments that name it, as app/environment. */
  ambientes?: string[];
}

/** The servers, and whether this platform can keep them (it needs the sealed store of secrets). */
export interface ServidoresVista {
  disponible: boolean;
  servidores: Servidor[];
}

/** What trying a server found (servidor.Prueba). */
export interface PruebaServidor {
  huella: string;
  /** ok; sin-confirmar the first time (a person confirms huella); cambio when it is not the confirmed one; falla. */
  estado: "ok" | "sin-confirmar" | "cambio" | "falla";
  docker?: string;
  systemd: boolean;
  error?: string;
}

/** What a person gives for a server: the key is made by rendimiento. */
export interface ServidorEntrada {
  nombre: string;
  host: string;
  puerto?: number;
  usuario: string;
  publicar: boolean;
}

export const servidoresApi = {
  listar: () => request<ServidoresVista>("GET", "/api/servidores"),
  crear: (s: ServidorEntrada) => request<Servidor>("POST", "/api/servidores", s),
  cambiar: (nombre: string, s: ServidorEntrada) => request<Servidor>("PUT", `/api/servidores/${encodeURIComponent(nombre)}`, s),
  borrar: (nombre: string) => request<void>("DELETE", `/api/servidores/${encodeURIComponent(nombre)}`),
  probar: (nombre: string) => request<PruebaServidor>("POST", `/api/servidores/${encodeURIComponent(nombre)}/probar`),
  confirmarHuella: (nombre: string, huella: string) => request<Servidor>("POST", `/api/servidores/${encodeURIComponent(nombre)}/huella`, { huella }),
  corre: (nombre: string) => request<CorreServidor>("GET", `/api/servidores/${encodeURIComponent(nombre)}/corre`),
};

export default {
  /** What runs where the app deploys, beside what git describes (encargo 162). Read only. */
  corre: (app: string) => request<CorreVista>("GET", `/api/apps/${app}/corre`),
  /** Opens the pull request that adds one object found outside git to the app's rendimiento.yaml. */
  adoptarCorre: (app: string, ambiente: string, tipo: string, nombre: string) => request<CorreAdopcion>("POST", `/api/apps/${app}/corre/adoptar`, { ambiente, tipo, nombre }),
  /** Removes a container that belongs to no project; confirmar is its name, typed. Platform administrators. */
  quitarSuelto: (nombre: string, confirmar: string) => request<void>("POST", `/api/corre/contenedores/${encodeURIComponent(nombre)}/quitar`, { confirmar }),
};
