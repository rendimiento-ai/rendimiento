import type { Page } from "@playwright/test";

// A full cluster for the Infrastructure page: the test server has none, so every answer is the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const GiB = 1024 ** 3;
type Nodo = [name: string, arch: string, cpu: number, mem: number, reservada: number, pods: number, otros?: Record<string, unknown>];
const nodo = ([name, arch, cpu, mem, reservada, pods, otros]: Nodo) => ({
  name, roles: ["worker"], ready: true, arch, os: "Linux", kubelet: "v1.34.1+k3s1", pods,
  cpuCores: 8, cpuUsed: 0.08 * cpu, memBytes: 16 * GiB, memUsed: 0.16 * mem * GiB, cpuReserved: 2.5, memReserved: 0.16 * reservada * GiB, ...otros,
});
export const nodos = ([
  ["nodo-mando", "arm64", 24, 56, 31, 14, { roles: ["control-plane"] }],
  ["nodo-a", "arm64", 37, 49, 45, 19],
  ["nodo-b", "arm64", 61, 68, 39, 23],
  ["nodo-c", "arm64", 43, 54, 38, 18, { unschedulable: true }],
  ["nodo-gpu", "arm64", 74, 88, 51, 13],
  ["nodo-escritorio", "amd64", 18, 41, 28, 4, { aRatos: true, roles: [] }],
  ["nodo-portatil", "amd64", 0, 0, 0, 0, { aRatos: true, roles: [], ready: false, cpuUsed: undefined, memUsed: undefined }],
] as Nodo[]).map(nodo);

export function informe(es: boolean) {
  const check = (id: string, name: string, summary: string, status = "ok", otros = {}) => ({ id, name, category: "Cluster", required: false, status, summary, ...otros });
  return {
    generatedAt: hace(5), overall: "warning", summary: "",
    cluster: { distribution: "k3s", name: "K3s", version: "v1.34.1", nodes: 7, nodesReady: 6, pods: 91, namespaces: 12 },
    providers: [], problems: [], nodes: nodos,
    checks: es ? [
      check("storage", "Almacenamiento persistente", "las aplicaciones con volúmenes usan longhorn (driver.longhorn.io)"),
      check("backups", "Respaldos de volúmenes", "22 volúmenes respaldados por un trabajo nocturno, 0 en uso sin respaldo"),
      check("backup-destination", "A dónde van los respaldos", "dentro de la casa: default → garage.example.lan"),
      check("build-isolation", "Aislamiento de las construcciones", "los pods de construcción solo llegan a DNS, BuildKit e internet (ci)", "ok", { details: ["pruebe con un pod después de agregar nodos"] }),
    ] : [
      check("storage", "Persistent storage", "apps with volumes use longhorn (driver.longhorn.io)"),
      check("backups", "Volume backups", "22 volumes backed up by a nightly job, 0 in use without a backup"),
      check("backup-destination", "Where the backups go", "inside the house: default → garage.example.lan"),
      check("build-isolation", "Build isolation", "build pods limited to DNS, BuildKit and the internet (ci)", "ok", { details: ["test with a probe pod after adding nodes"] }),
    ],
  };
}

const paso = (id: string) => ({ id, service: id.split(":")[0], kind: "test", dependsOn: [], status: "running", startedAt: hace(95) });
const cifras = (n: string) => ({
  nodo: n, horasSemana: 22, prendidaDesde: hace(5400), pasosHoy: 14, imagenesHoy: 5, pasosSemana: 142, fallasSemana: 6, minutosSemana: 190,
  apps: [{ app: "tienda", pasos: 58, fallas: 1, minutos: 74 }, { app: "api-clima", pasos: 28, fallas: 5, minutos: 52 }],
  nodos: [{ nodo: "nodo-a", pasos: 160, fallas: 5, minutos: 192 }, { nodo: "nodo-b", pasos: 142, fallas: 6, minutos: 185 }, { nodo: "nodo-gpu", pasos: 12, fallas: 1, minutos: 132 }],
});
const agente = {
  disponible: true, ajuste: { modo: "pedir", ultima: hace(600) }, modos: ["mirar", "pedir", "solo"], disco: true,
  hallazgos: [
    { id: 2, clave: "memoria/nodo-gpu", tipo: "memoria", nodo: "nodo-gpu", accion: "sin-ci", objetivo: "nodo-gpu", datos: { usadaPct: 88, usadaGB: 14.1, totalGB: 16, minAqui: 11, minOtros: 1.2, veces: 9.2 }, primera: hace(7200), ultima: hace(600) },
    { id: 3, clave: "disco/nodo-b", tipo: "disco", nodo: "nodo-b", datos: { libreGB: 22.4, totalGB: 224, librePct: 10 }, primera: hace(90000), ultima: hace(600) },
  ],
  hechos: [{ id: 1, at: hace(90000), tipo: "demonio", nodo: "nodo-b", accion: "reiniciar-demonio", objetivo: "ci/buildkitd-1", datos: { pod: "buildkitd-1" }, por: "prueba", ok: true }],
};
const cache = (nombre: string, gib: number, horas: number, otros = {}) => ({ nombre, bytes: gib * GiB, usada: hace(horas * 3600), ...otros });
const disco = (nodo: string, librePct: number, otros = {}) => ({ nodo, guarda: false, motivos: [], librePct, deMetricas: true, total: 0, libre: 0, caches: [], ocupan: 0, recuperable: 0, restos: 0, ajenas: 0, ajenasBytes: 0, ...otros });
/** The CI caches: a node «a ratos» under the floor, with the maintenance off, as it starts. */
export const caches = {
  ajuste: { encendido: false, metaPct: 25, disparoPct: 20, topeGiB: null }, pisoPct: 15, buildkitHoras: 24,
  nodos: [
    disco("nodo-a", 61), disco("nodo-b", 10), disco("nodo-c", 44, { motivos: ["cordoned"] }), disco("nodo-gpu", 72, { motivos: ["busy"] }),
    disco("nodo-escritorio", 14.2, {
      guarda: true, motivos: ["disk"], total: 220 * GiB, libre: 31.2 * GiB, medidaAt: hace(900), ocupan: 31 * GiB, recuperable: 24 * GiB, ajenas: 1, ajenasBytes: 2 * GiB,
      caches: [
        cache("cache-tienda-vieja", 12, 120, { sugerida: true }),
        cache("cache-tienda-web", 12, 30, { app: "tienda", paso: "web:test", lugar: 1, sugerida: true }),
        cache("cache-api-clima-api-2-1f3a9c0e", 7, 0.1, { app: "api-clima", paso: "api:test", lugar: 2, enUso: true }),
      ],
    }),
  ],
  volumenes: [{ nombre: "cache-tienda-web", app: "tienda", bytes: 10 * GiB }, { nombre: "cache-api-clima-api", app: "api-clima", bytes: 10 * GiB }],
  buildkit: [{ demonio: "buildkitd-a-ratos-0", nodo: "nodo-escritorio", total: 19 * GiB, recuperable: 15 * GiB, limpiable: 11 * GiB, ocupado: false, medidaAt: hace(900) }],
  tareas: [{
    id: 4, nodo: "nodo-escritorio", que: "limpiar", sola: false, por: "prueba", metaBytes: 0, estado: "hecha", pedidaAt: hace(90000), terminadaAt: hace(89900),
    resultado: { total: 220 * GiB, antes: 30 * GiB, despues: 36 * GiB, caches: [{ nombre: "cache-ida", bytes: 6 * GiB, motivo: "borrada" }, { nombre: "cache-tienda-web", bytes: 0, motivo: "en-uso" }] },
  }],
};
const externos = (es: boolean) => ({
  externas: 2, puedeProbar: true,
  dependencias: [
    { id: "registro", name: es ? "Registro de imágenes" : "Image registry", summary: es ? "las imágenes que construye" : "the images it builds", host: "registry.example.lan", estado: "local", variable: "REGISTRY", libro: "reference/config/" },
    { id: "ia", name: es ? "IA: modelo local" : "AI: local model", summary: es ? "los agentes de la plataforma" : "the platform's agents", host: "ollama.ia", estado: "local", variable: "AI_LOCAL_URL", libro: "guide/ai/" },
    { id: "forja", name: es ? "Forja del código" : "Code host", summary: es ? "repositorios y solicitudes" : "repositories and pull requests", host: "git.example.com", estado: "externo", variable: "GITHUB_API_URL", libro: "reference/config/" },
    { id: "dns", name: "DNS", summary: es ? "los nombres de sus aplicaciones" : "your apps' names", host: "dns.example.com", estado: "externo", variable: "DNS_PROVIDER", libro: "reference/config/" },
  ],
});
const servidor = { nombre: "casa", host: "nas.example.lan", puerto: 22, usuario: "deploy", publicar: false, llavePublica: "ssh-ed25519 AAAAejemplo rendimiento", huella: "SHA256:ejemplo", confirmadaPor: "prueba", confirmadaEl: hace(90000), ambientes: ["tienda/pruebas"] };

/** Answers the page with that cluster; a test registers its own routes afterwards, and they win. */
export async function llenar(page: Page, es: boolean, otros: { me?: Record<string, unknown> } = {}) {
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    await r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true, role: "admin", ...otros.me } });
  });
  await page.route(/\/api\/(environment|platform|servidores)(\/|$)/, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  const json = (url: string | RegExp, body: unknown) => page.route(url, (r) => r.fulfill({ json: body }));
  await json(/\/api\/environment(\?.*)?$/, informe(es));
  await json("**/api/environment/capacity", {
    saved: { parallelRuns: 5, runsPerApp: 0, stepCpuMillis: 0, nodesOff: ["nodo-mando"], testCaches: 0, busyPercent: 0 },
    defaults: { parallelRuns: 2, runsPerApp: 1, testCaches: 2, nodesOff: [] }, maxWorkers: 8, maxTestCaches: 6, busy: ["nodo-gpu"], defaultBusyPercent: 85, defaultWaitingPerApp: 5,
  });
  await page.route("**/api/environment/nodes/*/cifras", (r) => r.fulfill({ json: cifras(decodeURIComponent(r.request().url().split("/").at(-2)!)) }));
  await json("**/api/environment/agente", agente);
  await json("**/api/environment/caches", caches);
  await json("**/api/environment/externos", externos(es));
  await json("**/api/servidores", { disponible: true, servidores: [servidor] });
  const run = { appId: 1, sha: "0123456789abcdef", branch: "main", event: "push", deploy: true, message: "", createdAt: hace(200), startedAt: hace(180) };
  await json("**/api/corriendo", {
    ahora: [
      { ...run, id: 2842, app: "tienda", status: "running", steps: [paso("web:test"), paso("web:build"), { ...paso("docs"), status: "pending" }] },
      { ...run, id: 2843, app: "api-clima", status: "running", steps: [paso("api:test")] },
      { ...run, id: 2844, app: "api-clima", status: "queued", steps: [] },
    ],
    recientes: [],
  });
}
