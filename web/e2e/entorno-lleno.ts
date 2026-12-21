import type { Page } from "@playwright/test";

// A full cluster and its add-ons for the Environment's pages: the test server has none, so every answer is the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const GiB = 1024 ** 3;
const nodo = (name: string, cpu: number, mem: number, pods: number, otros: Record<string, unknown> = {}) => ({
  name, roles: ["worker"], ready: true, arch: "arm64", os: "Linux", kubelet: "v1.34.1+k3s1", pods,
  cpuCores: 8, cpuUsed: 0.08 * cpu, memBytes: 16 * GiB, memUsed: 0.16 * mem * GiB, ...otros,
});
const nodos = [
  nodo("nodo-mando", 24, 56, 14, { roles: ["control-plane"] }),
  nodo("nodo-a", 37, 49, 19), nodo("nodo-b", 61, 68, 23), nodo("nodo-c", 43, 54, 18), nodo("nodo-d", 32, 45, 16),
  nodo("nodo-gpu", 74, 88, 13),
  nodo("nodo-escritorio", 18, 41, 4, { arch: "amd64", aRatos: true, roles: [] }),
  nodo("nodo-portatil", 0, 0, 0, { arch: "amd64", aRatos: true, roles: [], ready: false, cpuUsed: undefined, memUsed: undefined }),
];

export function informe(es: boolean) {
  const check = (id: string, category: string, name: string, summary: string, otros = {}) => ({ id, name, category, required: true, status: "ok", summary, ...otros });
  const d = (en: string, esp: string) => (es ? esp : en);
  return {
    generatedAt: hace(40), overall: "warning", summary: d("1 notice", "1 aviso"),
    cluster: { distribution: "k3s", name: "K3s", version: "v1.34.1", nodes: 8, nodesReady: 7, pods: 107, namespaces: 12, certificates: 5, certificatesBad: 0 },
    providers: [
      { slot: "source", name: "GitHub", active: "github", status: "ok", detail: d("runs and pull requests come from example", "ejecuciones y solicitudes llegan de example") },
      { slot: "dns", name: "Cloudflare", active: "cloudflare", status: "ok", detail: "example.com", zones: 2 },
      { slot: "registry", name: "registry.example.lan", active: "registry", status: "ok", detail: d("it answers", "responde") },
    ],
    problems: [], nodes: nodos,
    ddns: { enabled: true, ip: "203.0.113.10", checkedAt: hace(60), changedAt: hace(900000) },
    checks: [
      check("github", "Integrations", "GitHub", d("the app is installed in example", "la aplicación está instalada en example")),
      check("cluster-certificates", "Cluster", d("Cluster certificates", "Certificados del clúster"), d("they expire on 2027-07-18, in 210 days", "vencen el 2027-07-18, en 210 días"), {
        required: false, guide: "environment/deploy/#cluster-certificates",
        details: [d("k3s renews them when it restarts with less than 120 days left, and warns on the node before then.", "k3s los renueva al reiniciarse cuando les quedan menos de 120 días, y antes avisa en el nodo.")],
      }),
      check("storage", "Cluster", d("Persistent storage", "Almacenamiento persistente"), d("apps with volumes use longhorn", "las aplicaciones con volúmenes usan longhorn")),
      check("dns", "Networking", "DNS", d("2 zones answer", "2 zonas responden")),
      check("cert-manager", "TLS", "cert-manager", d("ready", "listo")),
      check("certificates", "TLS", d("Certificates", "Certificados"), d("5 valid", "5 válidos")),
      check("notifications", "Integrations", d("Email", "Correo"), d("the last one went out 2 hours ago", "el último salió hace 2 horas")),
      check("buildkit", "Build", "BuildKit", d("3 builders ready", "3 constructores listos")),
      check("build-isolation", "Build", d("Build isolation", "Aislamiento de las construcciones"), d("build pods reach only DNS, BuildKit and the internet", "los pods de construcción solo llegan a DNS, BuildKit e internet"), { status: "warning", details: [d("test with a pod after adding nodes", "pruebe con un pod después de agregar nodos")], fix: "kubectl get networkpolicy -n ci" }),
      check("registry", "Build", d("Image registry", "Registro de imágenes"), "registry.example.lan"),
      check("backups", "Cluster", d("Volume backups", "Respaldos de volúmenes"), d("22 volumes in a nightly job, 0 without a backup", "22 volúmenes en un trabajo nocturno, 0 sin respaldo")),
      check("backup-destination", "Cluster", d("Where the backups go", "A dónde van los respaldos"), d("inside the house: garage.example.lan", "dentro de la casa: garage.example.lan")),
      check("ai", "Integrations", d("AI", "IA"), d("the local model answers", "el modelo local responde")),
    ],
  };
}

export const version = {
  enabled: true,
  status: {
    app: "rendimiento-ai", running: "1111111aaaaa", available: true,
    current: { release: 507, sha: "1111111aaaaabbbb", at: hace(90000) },
    latest: { release: 508, sha: "2222222aaaaabbbb", at: hace(3600) },
    manifests: { applied: "1111111aaaaabbbb", changed: ["deploy/rbac.yaml"] },
  },
};

const ensayos = [
  { lastAttempt: { backup: "backup-second", result: "data_mismatch", startedAt: hace(7300), finishedAt: hace(7200) }, lastSuccess: { backup: "backup-first", result: "verified", startedAt: hace(90050), finishedAt: hace(90000) } },
  { app: "tienda", lastAttempt: { backup: "tienda-7", result: "verified", startedAt: hace(5040), finishedAt: hace(5000) }, lastSuccess: { backup: "tienda-7", result: "verified", startedAt: hace(5040), finishedAt: hace(5000) } },
];

const instalado = (name: string, title: string, category: string, description: string, phase: string, otros: Record<string, unknown> = {}) => ({
  name, title, category, description, namespace: `${name}-system`, manualSync: true, suspend: phase === "Suspended", adopt: false, fromGit: true,
  source: { helm: { repo: "https://charts.example.com", chart: name, version: "1.8.0" } },
  definition: `name: ${name}\nnamespace: ${name}-system\n`,
  status: { phase, revision: "1.8.0", lastSynced: hace(86400), objects: [{ version: "v1", kind: "Service", namespace: `${name}-system`, name }], preview: { create: 0, update: 0, prune: 0, unchanged: 12 } },
  ...otros,
});

export function complementos(es: boolean) {
  const d = (en: string, esp: string) => (es ? esp : en);
  const graficas = instalado("graficas", "Grafana", "monitoring", d("Dashboards for your metrics.", "Tableros para sus métricas."), "OutOfSync");
  return [
    instalado("volumenes", "Longhorn", "storage", d("Volumes with copies on several nodes.", "Volúmenes con copias en varios nodos."), "Synced"),
    { ...graficas, status: { ...graficas.status, preview: { create: 1, update: 2, prune: 0, unchanged: 9, items: [{ action: "update", version: "v1", kind: "ConfigMap", namespace: "graficas-system", name: "graficas", diff: "-  theme: light\n+  theme: dark" }] } } },
    instalado("metricas", "Prometheus", "monitoring", d("Metrics of the cluster and its apps.", "Métricas del clúster y sus aplicaciones."), "Synced"),
    instalado("bodega", "Garage", "storage", d("S3 storage at home.", "Almacenamiento S3 en casa."), "Suspended"),
  ];
}

const catalogo = (es: boolean) => [
  { id: "postgres", title: "PostgreSQL", category: "database", description: es ? "Una base de datos con volumen." : "A database with a volume.", kind: "helm", helm: { repo: "https://charts.example.com", chart: "postgres", version: "18.1.0" }, namespace: "datos", fields: [], manualSync: true },
  { id: "espejo-npm", title: "Verdaccio", category: "mirrors", description: es ? "Un espejo de npm en su red." : "A mirror of npm in your network.", kind: "helm", helm: { repo: "https://charts.example.com", chart: "verdaccio", version: "4.2.0" }, namespace: "espejos", fields: [], manualSync: true },
];
const renovate = (es: boolean) => ({
  name: "renovate", title: "Renovate", description: es ? "Solicitudes que actualizan sus dependencias." : "Pull requests that update your dependencies.",
  enabled: true, running: false, nextRun: hace(-7200), repos: ["example/tienda"], apps: [{ name: "tienda", repo: "example/tienda", enabled: true }], problems: [], permissionsUrl: "https://example.com",
  settings: { schedule: "0 3 * * *", image: "renovate/renovate:43", extraRepos: [], config: "{}" },
});

/** Answers the pages with that cluster; a test registers its own routes afterwards, and they win. */
export async function llenar(page: Page, es: boolean, me: Record<string, unknown> = {}) {
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    await r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true, role: "admin", ...me } });
  });
  await page.route(/\/api\/(environment|platform)(\/|$)/, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  const json = (url: string | RegExp, body: unknown) => page.route(url, (r) => r.fulfill({ json: body }));
  await json(/\/api\/environment(\?.*)?$/, informe(es));
  await json("**/api/environment/nodes/*/cifras", { nodo: "", horasSemana: 22, pasosHoy: 14, imagenesHoy: 5, pasosSemana: 142, fallasSemana: 6, minutosSemana: 190, apps: [], nodos: [] });
  await json("**/api/environment/capacity", { saved: {}, defaults: { parallelRuns: 2, runsPerApp: 1, testCaches: 2, nodesOff: [] }, maxWorkers: 8, maxTestCaches: 6, busy: [], defaultBusyPercent: 85, defaultWaitingPerApp: 5 });
  await json("**/api/environment/agente", { disponible: true, ajuste: { modo: "pedir", ultima: hace(600) }, modos: ["mirar", "pedir", "solo"], hechos: [],
    hallazgos: [{ id: 2, clave: "memoria/nodo-gpu", tipo: "memoria", nodo: "nodo-gpu", datos: { usadaPct: 88 }, primera: hace(7200), ultima: hace(600) }] });
  await json("**/api/environment/restore-drills", ensayos);
  await json("**/api/environment/restore-drills/targets", ["", "tienda", "api-clima"]);
  await json("**/api/platform/version", version);
  await json("**/api/installed", { addons: complementos(es), repo: "example/configs", sync: { at: hace(50), commit: "3333333" } });
  await page.route("**/api/installed/*", (r) => r.fulfill({ json: complementos(es).find((a) => r.request().url().endsWith(`/${a.name}`)) }));
  await json("**/api/addon-catalog", catalogo(es));
  await json("**/api/addons", [renovate(es)]);
  await json("**/api/addons/renovate/runs", []);
}
