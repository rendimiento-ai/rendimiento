import type { Page } from "@playwright/test";

// A home page with something of everything, for the tests that look at how it
// is drawn: the test server's database has almost nothing. Example values only.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const dia = (n: number) => new Date(Date.now() - n * 864e5).toLocaleDateString("en-CA");

const corrida = (id: number, status: string, h: number, branch = "main") => ({
  id, appId: 1, sha: "0123456789abcdef", branch, event: "push", deploy: branch === "main", status, message: "", createdAt: hace(h * 3600), startedAt: hace(h * 3600),
});
const app = (id: number, name: string, release: number, servicios: number, lastRun: object, otros: object = {}) => ({
  id, name, autoEncargo: "", autoMerge: false, mergeAny: false, repo: `ejemplo/${name}`, installationId: 1, defaultBranch: "main", createdAt: hace(9e6), role: "admin",
  spec: { name, services: [{ name: "web" }], builds: [{ name: "web" }] },
  status: { phase: "Healthy", release, services: Array.from({ length: servicios }, (_, i) => ({ name: ["web", "api", "trabajos"][i], replicas: 1, readyReplicas: 1, certReady: true, dnsReady: true, ...(i ? {} : { url: `https://${name}.example.com` }) })) },
  uptime24h: 1, lastRun, ...otros,
});

export const apps = [
  app(1, "tienda", 427, 3, { ...corrida(2842, "running", 0.07), deploy: false }, { uptime24h: 0.9998 }),
  app(2, "reservas", 152, 2, corrida(2836, "succeeded", 5), { uptime24h: 0.9961, down: ["api"] }),
  app(3, "panaderia-en-linea", 0, 1, corrida(2833, "succeeded", 26), { status: { phase: "Progressing", services: [] }, uptime24h: undefined }),
  app(4, "bienestar", 84, 2, corrida(2821, "succeeded", 50), { uptime24h: 0.9995 }),
  app(5, "propinas", 37, 1, corrida(2810, "failed", 75, "cupones-de-temporada")),
  app(6, "hola", 12, 1, corrida(2799, "succeeded", 146)),
];

const paso = (id: string) => ({ id, service: "web", kind: "test", dependsOn: [], status: "running", startedAt: hace(250) });
const corriendo = { ahora: [{ ...corrida(2842, "running", 0.07), app: "tienda", steps: [paso("web:build"), paso("api:test"), paso("docs")] }], recientes: [{ ...corrida(2836, "succeeded", 5), app: "reservas", finishedAt: hace(17000) }] };

const confiable = (name: string) => {
  const desde = Date.now() - 864e5;
  const malas: Record<string, number[]> = { tienda: [30], reservas: [78, 84, 88, 93], bienestar: [17] };
  const buckets = Array.from({ length: 96 }, (_, i) => ({ at: new Date(desde + i * 9e5).toISOString(), total: 15, ok: malas[name]?.includes(i) ? 11 : 15, p50Ms: 30, p95Ms: 80 }));
  const ok = buckets.reduce((n, b) => n + b.ok, 0);
  return { range: "24h", since: new Date(desde).toISOString(), bucketSeconds: 900, incidents: [], releases: [], series: [{ service: "web", kind: "public", total: 1440, ok, p50Ms: 31, p95Ms: name === "reservas" ? 684 : 82, buckets }] };
};

const cuenta = (visitors: number) => ({ visitors, pageviews: visitors * 3, visits: visitors + 40, bounces: 12, totalTimeSec: 9000 });
const altos = [6, 8, 10, 4, 8, 12, 16, 34, 63, 51, 79, 88, 47, 55, 79, 93, 71, 83, 49, 50, 29, 25, 16, 8];

/** Answers the home page's questions with the example. */
export async function llenar(page: Page) {
  const board = { releases: 6, healthy: 6, rollbacks: 0, runs: 46, failed: 4, merges: 3, problems: 0, toReview: 0,
    hours: altos.map((n, i) => ([8, 11, 14, 17].includes(i) ? [n - 12, 12] : [n, 0])), apps: [] };
  const respuestas: Record<string, unknown> = {
    "/api/apps": apps, "/api/corriendo": corriendo, "/api/mesa": [{ app: "bienestar", you: 2 }], "/api/seguridad/avisos": [],
    "/api/summary": { days: [], pending: false, timeZone: "UTC", boards: { [dia(1)]: board } },
    "/api/environment": { overall: "ok", summary: "", checks: [] },
  };
  await page.route((u) => u.pathname in respuestas, (r) => (r.request().method() === "GET" ? r.fulfill({ json: respuestas[new URL(r.request().url()).pathname] }) : r.fallback()));
  await page.route("**/api/stats/visits", (r) => r.fulfill({ json: { configured: true, days: 7, current: cuenta(8416), previous: cuenta(7514), apps: [{ app: "tienda", current: cuenta(8000), previous: cuenta(7200) }, { app: "reservas", current: cuenta(416), previous: cuenta(314) }] } }));
  await page.route("**/api/stats/visits?daily=1", (r) => r.fulfill({ json: { timeZone: "UTC", dates: [7, 6, 5, 4, 3, 2, 1].map(dia), apps: [{ app: "tienda", visits: [360, 610, 550, 750, 690, 910, 850], pageviews: [1, 1, 1, 1, 1, 1, 1] }] } }));
  await page.route("**/api/apps/*/reliability?range=24h", (r) => r.fulfill({ json: confiable(new URL(r.request().url()).pathname.split("/")[3]) }));
}
