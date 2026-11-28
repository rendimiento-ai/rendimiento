import { test, expect } from "./vigia";

// Data by node (Ruta pendiente 201): what ran on any node, under its house on the Environment page, compared with
// the other nodes; and on an app's Runs tab, which nodes its steps ran on and what stands out. The test server has
// no cluster and runs nothing, so those answers are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const nodo = (name: string) => ({
  name, roles: ["worker"], ready: true, arch: "arm64", os: "Linux", kubelet: "v1.34.1", pods: 4,
  cpuCores: 4, cpuUsed: 1, memBytes: 8 * 1024 ** 3, memUsed: 2 * 1024 ** 3, cpuReserved: 1, memReserved: 1024 ** 3,
});
const informe = {
  generatedAt: hace(5), overall: "ok", summary: "",
  cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 3, nodesReady: 3, pods: 8, namespaces: 4 },
  providers: [], checks: [], problems: [],
  nodes: [nodo("nodo-b"), nodo("nodo-d"), nodo("gpu-node")],
};
const cifras = {
  nodo: "nodo-d", horasSemana: 0, pasosHoy: 14, imagenesHoy: 5, pasosSemana: 142, fallasSemana: 6, minutosSemana: 190,
  apps: [{ app: "tienda", pasos: 58, fallas: 1, minutos: 74 }, { app: "api-clima", pasos: 28, fallas: 5, minutos: 52 }],
  nodos: [
    { nodo: "nodo-b", pasos: 160, fallas: 5, minutos: 192 },
    { nodo: "nodo-d", pasos: 142, fallas: 6, minutos: 185 },
    { nodo: "gpu-node", pasos: 12, fallas: 1, minutos: 132 },
  ],
};

test("what ran on a node, compared with the others", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true } });
  });
  await page.route(/\/api\/(environment|platform)\//, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  await page.route("**/api/environment", (r) => r.fulfill({ json: informe }));
  await page.route("**/api/environment/nodes/*/cifras", (r) => r.fulfill({ json: cifras }));
  await page.goto("/environment");

  await page.getByRole("button", { name: /^nodo-d/ }).click();
  const corrio = page.getByRole("region", { name: es ? "Lo que corrió en nodo-d" : "What ran on nodo-d" });
  await expect(corrio.locator(".cajon-cifra")).toHaveText([es ? "hoy: 14 pasos" : "today: 14 steps", es ? "5 imágenes" : "5 images"]);
  await expect(corrio.locator(".nodos-tile strong")).toHaveText(["142", "6", "3 h 10"]);
  // By app, each with a link to its runs.
  await expect(corrio.getByRole("link", { name: "api-clima" })).toHaveAttribute("href", "/apps/api-clima/runs");
  // Compared: this one in bold, and a node 10 times slower per step marked.
  const filas = corrio.locator(".nodos-tabla").nth(1).locator("tbody tr");
  await expect(filas).toHaveCount(3);
  await expect(filas.nth(1)).toHaveClass(/este/);
  await expect(filas.nth(2).locator("td").last()).toHaveText(es ? "11 · lento" : "11 · slow");
  await expect(filas.nth(0).locator("td").last()).toHaveText("1.2");
  expect(problemas).toEqual([]);
});

test("an app's Runs tab: the nodes its steps ran on, and what stands out", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const r = await page.request.get("/api/apps");
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${info.project.name}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  const name = app!.name;
  await page.route(`**/api/apps/${name}/runs`, (r) => r.fulfill({
    json: [{ id: 990101, appId: 1, sha: "0123456789abcdef", branch: "main", event: "push", deploy: true, status: "failed", message: "api:test failed", createdAt: hace(600), startedAt: hace(600), finishedAt: hace(300) }],
  }));
  await page.route(`**/api/apps/${name}/nodos`, (r) => r.fulfill({
    json: {
      pasos: 64,
      nodos: [
        { nodo: "nodo-d", arch: "arm64", pasos: 28, fallas: 5, minPrueba: 2.3, minConstruccion: 3.6 },
        { nodo: "nodo-b", arch: "arm64", pasos: 22, fallas: 0, minPrueba: 2.1, minConstruccion: 3.4 },
        { nodo: "gpu-node", arch: "arm64", pasos: 4, fallas: 1, minPrueba: 24, minConstruccion: 0 },
      ],
      notas: [
        { tipo: "falla", nodo: "nodo-d", paso: "api:test", fallas: 5, fallasApp: 6, pasa: 18, ejecuciones: [990101, 990090] },
        { tipo: "lento", nodo: "gpu-node", paso: "api:test", veces: 10, comparado: "nodo-b" },
        { tipo: "sano", nodo: "nodo-b", pasos: 22 },
      ],
    },
  }));
  await page.goto(`/apps/${name}/runs`);
  const seccion = page.getByRole("region", { name: es ? "En qué nodos corren sus pasos" : "Which nodes its steps run on" });
  await expect(seccion.locator("tbody tr")).toHaveCount(3);
  await expect(seccion.locator("tbody tr").nth(0).locator("td").nth(2)).toHaveText("5");
  await expect(seccion.locator("tbody tr").nth(2).locator("td").nth(4)).toHaveText("—");
  const notas = page.getByRole("complementary", { name: es ? "Lo que se nota" : "What stands out" });
  await expect(notas.locator(".nota-nodo")).toHaveCount(3);
  await expect(notas.locator(".nota-nodo.falla")).toContainText(es ? "5 de sus 6 fallas fueron en nodo-d, en api:test." : "5 of its 6 failures were on nodo-d, in api:test.");
  await expect(notas.getByRole("link", { name: "#990101" })).toHaveAttribute("href", `/apps/${name}/runs/990101`);
  await expect(notas.locator(".nota-nodo.lento")).toContainText(es ? "En gpu-node, api:test tarda 10 veces lo que en nodo-b." : "On gpu-node, api:test takes 10 times as long as on nodo-b.");
  expect(problemas).toEqual([]);
});
