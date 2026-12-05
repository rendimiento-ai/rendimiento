import { test, expect } from "./vigia";

// «What leaves here» (encargo 110) on the Environment page, on a phone: each dependency with where it goes and
// whether it is local, external, off or not set up; «Test» shows what a pod like the builds' reached. The test server
// has no cluster, so the page's answers are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const informe = {
  generatedAt: hace(5), overall: "ok", summary: "",
  cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 1, nodesReady: 1, pods: 8, namespaces: 4 },
  providers: [], checks: [], problems: [], nodes: [],
};
const dependencias = [
  { id: "forja", name: "Code host (forja)", summary: "repositories, webhooks, pull requests", host: "api.github.com", estado: "externo", variable: "GITHUB_API_URL", libro: "reference/config/" },
  { id: "ia-local", name: "AI: local model", summary: "the platform's agents and summaries", host: "ollama.ia", estado: "local", variable: "AI_LOCAL_URL", libro: "guide/ai/" },
  { id: "senales", name: "Signs of life", summary: "a count of apps and runs, once a day, with no names", host: "rendimiento.ai", estado: "apagado", variable: "SENALES", libro: "guide/senales/" },
  { id: "visitas", name: "Visitor numbers (Umami)", summary: "each app's visits", estado: "sin_configurar", variable: "UMAMI_URL", libro: "guide/visits/" },
];
const prueba = {
  at: hace(1), nodo: "worker-1",
  resultados: [
    { host: "api.github.com", respondio: true, configurado: true },
    { host: "ollama.ia", respondio: false, configurado: true, detail: "wget: download timed out" },
  ],
};

test("What leaves here: where each thing goes, and the test from a pod", async ({ page }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true } });
  });
  await page.route(/\/api\/(environment|platform)\//, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  await page.route("**/api/environment", (r) => r.fulfill({ json: informe }));
  let probada = false;
  const vista = () => ({ dependencias, externas: 1, puedeProbar: true, ultima: probada ? prueba : undefined });
  await page.route("**/api/environment/externos", (r) => r.fulfill({ json: vista() }));
  await page.route("**/api/environment/externos/probar", (r) => { probada = true; return r.fulfill({ json: vista() }); });

  await page.goto("/environment");
  await page.locator("summary", { hasText: es ? "Lo que sale de aquí" : "What leaves here" }).click();
  const sec = page.getByRole("region", { name: es ? "Lo que sale de aquí" : "What leaves here" });
  await expect(sec).toContainText(es ? "1 sale afuera" : "1 goes outside");
  const fila = (host: string) => sec.locator("tr", { hasText: host });
  await expect(fila("api.github.com")).toContainText(es ? "Externo" : "External");
  await expect(fila("ollama.ia")).toContainText("Local");
  await expect(fila("rendimiento.ai")).toContainText(es ? "Apagado" : "Off");
  await expect(sec.locator("tr", { hasText: "UMAMI_URL" })).toContainText(es ? "Sin configurar" : "Not set up");
  await expect(fila("api.github.com").getByRole("link")).toHaveAttribute("href", /reference\/config\/$/);

  await sec.getByRole("button", { name: es ? "Probar qué sale" : "Test what gets out" }).click();
  const estado = sec.getByRole("status");
  await expect(estado).toContainText(es ? "1 de 2 respondieron" : "1 of 2 answered");
  await expect(estado).toContainText("worker-1");
  await expect(estado.locator("li", { hasText: "ollama.ia" })).toContainText(es ? "no salió" : "did not get out");

  // On a phone the table scrolls inside its card: the page itself does not.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
