import { test, expect } from "./vigia";

// «Sugerir» in the Environment page's Capacity (encargo 128), on a phone: each suggestion says what it changes and why
// with its numbers; one applies alone, and the rest together, each saved as a change of the capacity. The test server
// has no cluster, so the page's answers are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const nodo = (name: string) => ({
  name, roles: ["worker"], ready: true, arch: "arm64", os: "Linux", kubelet: "v1.34.1", pods: 4,
  cpuCores: 4, cpuUsed: 1, memBytes: 8 * 1024 ** 3, memUsed: 2 * 1024 ** 3, cpuReserved: 1, memReserved: 1024 ** 3,
});
const informe = {
  generatedAt: hace(5), overall: "ok", summary: "",
  cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 3, nodesReady: 3, pods: 8, namespaces: 4 },
  providers: [], checks: [], problems: [],
  nodes: [nodo("worker1"), nodo("macbook"), nodo("colorpi")],
};
const vista = (saved: Record<string, unknown>) => ({
  saved: { parallelRuns: 0, runsPerApp: 0, stepCpuMillis: 0, nodesOff: [], testCaches: 0, busyPercent: 0, ...saved },
  defaults: { parallelRuns: 4, runsPerApp: 2, testCaches: 2, nodesOff: [] }, maxWorkers: 8, maxTestCaches: 6, busy: [], defaultBusyPercent: 85,
});

test("Suggest: why each change, apply one, then the rest", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true } });
  });
  await page.route(/\/api\/(environment|platform)\//, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  await page.route("**/api/environment", (r) => r.fulfill({ json: informe }));
  let saved: Record<string, unknown> = {};
  const puestos: Record<string, unknown>[] = [];
  await page.route("**/api/environment/capacity", (r) => {
    if (r.request().method() === "PUT") {
      saved = r.request().postDataJSON();
      puestos.push(saved);
    }
    return r.fulfill({ json: vista(saved) });
  });
  await page.route("**/api/environment/capacity/sugerir", (r) => r.fulfill({
    json: {
      desde: hace(14 * 86400), pasos: 1800, corridas: 700,
      nodos: [
        { nodo: "worker1", pasos: 243, fallas: 7, infra: 0, tasa: 0.029, fuera: false },
        { nodo: "macbook", pasos: 246, fallas: 35, infra: 34, tasa: 0.142, fuera: false },
      ],
      sugerencias: [
        { que: "nodo-fuera", porque: "infra", nodo: "macbook", ahora: 1, sugiere: 0, pasos: 246, fallas: 35, infra: 34, tasa: 0.138, tasaOtros: 0 },
        { que: "a-la-vez", porque: "nucleos", ahora: 4, sugiere: 3, nucleos: 6.5, porCorrida: 2 },
        { que: "ocupado", porque: "desalojo", ahora: 85, sugiere: 75, veces: 2 },
      ],
    },
  }));
  await page.goto("/environment");
  await page.locator("summary", { hasText: es ? "Capacidad" : "Capacity" }).click();
  const sugerir = page.getByRole("region", { name: es ? "Sugerir" : "Suggest" });
  await sugerir.getByRole("button", { name: es ? "Sugerir" : "Suggest", exact: true }).click();

  const macbook = sugerir.locator("li", { hasText: "macbook" });
  await expect(macbook).toContainText(es ? "34 de sus 246 pasos fallaron por el nodo" : "34 of its 246 steps failed for the node");
  await expect(sugerir.locator("li").nth(1)).toContainText(es ? "Ejecuciones a la vez: 4 → 3" : "Runs at once: 4 → 3");
  await expect(sugerir.getByRole("table")).toContainText("14.2%");

  // One alone: only the node goes out.
  await macbook.getByRole("button", { name: es ? "Aplicar" : "Apply" }).click();
  await expect(macbook).toContainText(es ? "Aplicada" : "Applied");
  expect(puestos[0]).toMatchObject({ nodesOff: ["macbook"], parallelRuns: 0 });
  // The other two together, on top of it.
  await sugerir.getByRole("button", { name: es ? "Aplicar las 2" : "Apply all 2" }).click();
  await expect.poll(() => puestos.length).toBe(2);
  expect(puestos[1]).toMatchObject({ nodesOff: ["macbook"], parallelRuns: 3, busyPercent: 75 });

  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  for (const b of await sugerir.getByRole("button").all()) {
    if (await b.isVisible()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  expect(problemas).toEqual([]);
});
