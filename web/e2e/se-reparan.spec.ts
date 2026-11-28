import { test, expect } from "./vigia";

// The problems that repair themselves (Problems page): an administrator marks an open problem «Repairs itself», and the
// list below takes it out and puts back the built-in ones. The answers are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const problema = {
  id: 990301, level: "ERROR", component: "", app: "", message: "Failed to watch", detail: "failed to list *v1.Pod: apiserver not ready",
  attrs: "", count: 19, firstAt: hace(26 * 3600), lastAt: hace(23 * 3600),
};
const deSiempre = ["sync failed", "Reconciler error", "Error retrieving lease lock", "claim run", "addons: sync failed", "merge: list pull requests"];

test("a problem that repairs itself, and the list of them", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), operator: true } });
  });
  let agregados: string[] = [];
  let quitados: string[] = [];
  const puestos: unknown[] = [];
  const lista = () => [
    ...agregados.map((m) => ({ mensaje: m, deSiempre: false, quitado: false, por: "ana", at: hace(5), cerrados: 19, ultimo: hace(5) })),
    ...deSiempre.map((m) => ({ mensaje: m, deSiempre: true, quitado: quitados.includes(m), ...(quitados.includes(m) ? { por: "ana", at: hace(5) } : {}), cerrados: 0 })),
  ];
  await page.route(/\/api\/problems\?/, (r) => r.fulfill({
    json: { open: agregados.length ? 0 : 1, openForHours: 24, problems: [agregados.length ? { ...problema, resolvedAt: hace(5), resolution: "it was tried again and has not failed for 30 minutes" } : problema] },
  }));
  await page.route("**/api/problems/se-reparan", (r) => {
    if (r.request().method() === "PUT") {
      const b = r.request().postDataJSON() as { mensaje: string; seRepara: boolean };
      puestos.push(b);
      const siempre = deSiempre.includes(b.mensaje);
      agregados = agregados.filter((m) => m !== b.mensaje);
      quitados = quitados.filter((m) => m !== b.mensaje);
      if (b.seRepara && !siempre) agregados.push(b.mensaje);
      if (!b.seRepara && siempre) quitados.push(b.mensaje);
    }
    return r.fulfill({ json: lista() });
  });
  await page.goto("/problems");

  const seccion = page.getByRole("region", { name: es ? "Los que se reparan solos" : "The ones that repair themselves" });
  // Four of the built-in ones until all are asked for.
  await expect(seccion.locator("tbody tr")).toHaveCount(4);
  await seccion.getByRole("button", { name: es ? /y 2 más de siempre/ : /and 2 more that always come/ }).click();
  await expect(seccion.locator("tbody tr")).toHaveCount(6);

  // The open problem: «Repairs itself» adds its message, and it closes.
  await page.getByRole("button", { name: es ? "Se repara solo" : "Repairs itself" }).click();
  await expect.poll(() => puestos).toEqual([{ mensaje: "Failed to watch", seRepara: true }]);
  const nuevo = seccion.locator("tbody tr").first();
  await expect(nuevo.locator("code")).toHaveText("Failed to watch");
  await expect(nuevo).toContainText(es ? "agregado por ana" : "added by ana");
  await expect(page.getByRole("button", { name: es ? "Se repara solo" : "Repairs itself" })).toHaveCount(0);

  // A built-in one taken out stays listed, crossed out, to put back.
  await seccion.locator("tr", { hasText: "claim run" }).getByRole("button", { name: es ? "Quitar" : "Take out" }).click();
  const quitado = seccion.locator("tr.quitado");
  await expect(quitado.locator("code")).toHaveText("claim run");
  await expect(quitado).toContainText(es ? "de siempre · quitado por ana" : "always · taken out by ana");
  await quitado.getByRole("button", { name: es ? "Volver a poner" : "Put back" }).click();
  await expect(seccion.locator("tr.quitado")).toHaveCount(0);
  expect(puestos.at(-1)).toEqual({ mensaje: "claim run", seRepara: true });
  expect(problemas).toEqual([]);
});
