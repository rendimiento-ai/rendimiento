import { test, expect } from "./vigia";

// Capacity says what is not saved yet (encargo 126): a node unticked without pressing Save kept taking runs. The form
// lists each change until it is saved or discarded, and the browser asks before the page is left with them.
const nodo = (name: string) => ({
  name, roles: ["worker"], ready: true, arch: "arm64", os: "Linux", kubelet: "v1.34.1", pods: 4,
  cpuCores: 4, cpuUsed: 1, memBytes: 8 * 1024 ** 3, memUsed: 2 * 1024 ** 3, cpuReserved: 1, memReserved: 1024 ** 3,
});
const informe = {
  generatedAt: new Date().toISOString(), overall: "ok", summary: "",
  cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 2, nodesReady: 2, pods: 8, namespaces: 4 },
  providers: [], checks: [], problems: [],
  nodes: [nodo("worker1"), nodo("worker2")],
};
const vista = (saved: Record<string, unknown>) => ({
  saved: { parallelRuns: 0, runsPerApp: 0, stepCpuMillis: 0, nodesOff: [], testCaches: 0, busyPercent: 0, ...saved },
  defaults: { parallelRuns: 4, runsPerApp: 2, testCaches: 2, nodesOff: [] }, maxWorkers: 8, maxTestCaches: 6, busy: [], defaultBusyPercent: 85,
});

test("Capacity: what is not saved yet", async ({ page }, info) => {
  const es = info.project.name === "es";
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true } });
  });
  await page.route(/\/api\/(environment|platform)\//, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  await page.route("**/api/environment", (r) => r.fulfill({ json: informe }));
  let saved: Record<string, unknown> = { parallelRuns: 4 };
  await page.route("**/api/environment/capacity", (r) => {
    if (r.request().method() === "PUT") saved = r.request().postDataJSON();
    return r.fulfill({ json: vista(saved) });
  });
  await page.goto("/environment");
  await page.locator("summary", { hasText: es ? "Capacidad" : "Capacity" }).click();

  const barra = page.getByRole("status").filter({ hasText: es ? "Sin guardar todavía:" : "Not saved yet:" });
  await expect(barra).toHaveCount(0);
  const nodo2 = page.locator(".capacidad-nodo", { hasText: "worker2" });
  await nodo2.getByRole("checkbox").uncheck();
  await page.getByRole("spinbutton", { name: new RegExp("^" + (es ? "Ejecuciones a la vez" : "Runs at once")) }).fill("2");
  await expect(barra).toContainText(es ? "worker2 deja de correr ejecuciones" : "worker2 stops taking runs");
  await expect(barra).toContainText("4 → 2");

  // Leaving now asks first: the page holds the browser's beforeunload.
  const pregunta = () => page.evaluate(() => {
    const e = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(e);
    return e.defaultPrevented;
  });
  expect(await pregunta()).toBe(true);

  // Saved: the list goes away, and leaving asks nothing.
  await barra.getByRole("button", { name: es ? "Guardar" : "Save" }).click();
  await expect(barra).toHaveCount(0);
  expect(await pregunta()).toBe(false);
  expect(saved).toMatchObject({ parallelRuns: 2, nodesOff: ["worker2"] });
});
