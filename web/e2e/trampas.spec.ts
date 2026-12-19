import { test, expect } from "./vigia";

// Honeytokens for agents (decision 276) on the Environment page, on a phone: they show as on, where they lie (only their
// first characters), the last look and what was caught; «Probar» shows the cut without reaching a model; rotating asks
// first. The test server has no cluster, so the page's answers are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const informe = {
  generatedAt: hace(5), overall: "ok", summary: "",
  cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 1, nodesReady: 1, pods: 8, namespaces: 4 },
  providers: [], checks: [], problems: [], nodes: [],
};
const vista = (disparos: number) => ({
  activas: 5, lugares: [{ lugar: "Secret rendimiento-builds/credenciales-respaldo", cuenta: 5, asomos: ["bk2026…", "Zq7mR2…"] }],
  revisada: hace(240), enSuLugar: true, detalle: "", disparos30: 0, revisando: true, llave: true,
  ultimos: Array.from({ length: disparos }, (_, i) => ({ id: i + 1, fuente: "test", detalle: "the Environment page's test", prueba: true, at: hace(10), lugar: "Secret rendimiento-builds/credenciales-respaldo" })),
});

test("Honeytokens: on, where, test the cut, rotate asks", async ({ page }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true } });
  });
  await page.route(/\/api\/(environment|platform)\//, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  await page.route("**/api/environment", (r) => r.fulfill({ json: informe }));
  let disparos = 0;
  let rotada = false;
  await page.route("**/api/environment/trampas", (r) => r.fulfill({ json: vista(disparos) }));
  await page.route("**/api/environment/trampas/probar", (r) => {
    disparos++;
    return r.fulfill({ json: { cortada: true, micros: 42, lugar: "Secret rendimiento-builds/credenciales-respaldo", asomo: "bk2026…" } });
  });
  await page.route("**/api/environment/trampas/rotar", (r) => { rotada = true; return r.fulfill({ json: vista(disparos) }); });

  await page.goto("/environment?parte=ajustes");
  await page.locator("#seguridad > summary", { hasText: es ? "Seguridad" : "Security" }).click();
  const sec = page.getByRole("region", { name: es ? "Trampas para agentes" : "Honeytokens for agents" });
  await expect(sec).toContainText(es ? "Activas" : "Honeytokens on");
  await expect(sec).toContainText(es ? "Todas en su lugar" : "All in place");
  await expect(sec).toContainText("bk2026…");

  await sec.getByRole("button", { name: es ? "Probar el corte" : "Test the cut" }).click();
  await expect(sec.getByRole("status")).toContainText(es ? "Cortada en 42 µs" : "Cut in 42 µs");
  await expect(sec).toContainText(es ? "prueba de esta página" : "the page's test");

  await sec.getByRole("button", { name: es ? "Rotar" : "Rotate", exact: true }).click();
  expect(rotada).toBe(false);
  await sec.getByRole("button", { name: es ? "Sí, rotar" : "Yes, rotate" }).click();
  await expect.poll(() => rotada).toBe(true);
});
