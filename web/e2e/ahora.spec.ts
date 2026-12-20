import { test, expect } from "./vigia";

// «Ahora» on the Ruta's front page (Ruta 267): which agent works on what. The test server's agents do nothing, so
// who works is the browser's own; what is checked is the page: each key's state, its cargo and to-dos, its encargo
// and what it does, its last call, and that it fits a phone.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();

test("Now: who works on what, and their last call", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/ruta/ahora", (r) => r.fulfill({
    json: [
      {
        keyId: 1, llave: "Claude main", role: "collaborator",
        cargo: { id: 274, purpose: "La vista «Ahora» y los esqueletos", since: hace(1800), entradas: [{ id: 211, title: "Un pendiente", done: false }] },
        encargos: [{ id: 127, title: "El Pregonero", app: "rendimiento-ai", status: "waiting", waitingRun: 2332 }],
        ultima: { tool: "encargo_esperar", at: hace(60), ok: true },
      },
      { keyId: 2, llave: "duet", role: "collaborator", cargo: { id: 270, purpose: "Revisar la copia", since: hace(5 * 3600), entradas: [] }, encargos: [], ultima: { tool: "ruta_leer", at: hace(3 * 3600), ok: false } },
    ],
  }));
  await page.goto("/ruta");
  const ahora = page.getByRole("region", { name: es ? "Actividad del equipo" : "The team's activity", exact: true });
  const main = ahora.locator("li", { hasText: "Claude main" });
  await expect(main).toContainText(es ? "Trabajando" : "Working");
  await expect(main).toContainText("La vista «Ahora» y los esqueletos");
  await expect(main.getByRole("link", { name: "#211" })).toHaveAttribute("href", "/ruta?tab=ruta&entrada=211");
  await expect(main).toContainText(es ? "Esperando la ejecución n.º 2332" : "Waiting on run #2332");
  await expect(main.locator("code")).toHaveText("encargo_esperar");
  const duet = ahora.locator("li", { hasText: "duet" });
  await expect(duet).toContainText(es ? "Callado" : "Quiet");
  await expect(duet).toContainText("✕");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(problemas).toEqual([]);
});
