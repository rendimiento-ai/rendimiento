import type { Page, Route } from "@playwright/test";
import { test, expect } from "./vigia";

// The integration queue of an app that merges by itself (encargo 118), on a phone: an accepted encargo whose pull
// request waits its turn to be tested on top of main, and one that left the queue because that test failed, with the
// step and the candidate's run. The same lines show in Deliveries → Open branches, beside each branch's last run. The
// queue is the test's own answer (the server's comes from the forja, which the test server does not have); the app is
// one nueva-app.spec.ts made in this language (this file runs after it).
async function unaApp(page: Page, idioma: string): Promise<string> {
  const r = await page.request.get("/api/apps");
  expect(r.ok()).toBeTruthy();
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}

// The server's answer with something added; a page that moved on disposes it (see reenviar.spec.ts).
async function conLoReal(r: Route, cambia: (real: unknown) => unknown) {
  let real: unknown;
  let status = 200;
  try {
    const res = await r.fetch();
    status = res.status();
    real = await res.json();
  } catch {
    return;
  }
  await r.fulfill({ status, json: cambia(real) }).catch(() => {});
}

const ESPERA = 990401, ROTA = 990402;
const rama = (id: number) => `feature/encargo-${id}-huella`;

test("a merged-by-itself pull request says where it stands in the integration queue", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  await page.setViewportSize({ width: 390, height: 844 });
  const ahora = new Date().toISOString();
  const cola = [
    { id: 7, pull: 41, branch: "feature/otra", head: "a".repeat(40), state: "testing", turn: 1, run: 5101, at: ahora },
    { id: 8, pull: 42, branch: rama(ESPERA), head: "b".repeat(40), state: "queued", turn: 2, at: ahora },
    { id: 9, pull: 43, branch: "feature/tercera", head: "d".repeat(40), state: "testing", turn: 3, ahead: [41], run: 5102, at: ahora },
    { id: 6, pull: 40, branch: rama(ROTA), head: "c".repeat(40), state: "failed", run: 5099, failed: ["platform:test"], at: ahora },
  ];
  const fila = (id: number, status: string, c: object) => ({
    id, title: id === ESPERA ? "Cambiar la huella" : "Usar la huella", body: "", app, status, createdBy: "p0dxD", byAgent: false,
    links: [], route: "local", result: "Listo.", createdAt: new Date(Date.now() - 3600e3).toISOString(), updatedAt: ahora,
    delivery: { branch: rama(id), known: true, repo: `o/${app}`, cola: c },
  });
  await page.route((u) => u.pathname === "/api/encargos", (r) => conLoReal(r, (real) => [
    fila(ESPERA, "delivered", cola[1]), fila(ROTA, "reviewed", cola[2]), ...(real as unknown[]),
  ]));

  await page.goto("/ruta?tab=encargos&ver=lista");
  const espera = page.locator(`#encargo-${ESPERA} .cola-integra`);
  await expect(espera).toContainText(es ? "En la cola, turno 2" : "In the queue, turn 2");
  await expect(espera).toContainText(es ? "Espera a las de adelante y luego se prueba encima de main" : "Waits for the ones ahead of it, then it is tested on top of main");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // The open branches, with the queue beside each one's last run.
  await page.route(`**/api/apps/${app}/abiertas`, (r) => r.fulfill({ json: {
    defaultBranch: "main", dormantDays: 30, cola,
    ramas: [
      { name: "feature/otra", sha: "a".repeat(40), pr: 41, moved: ahora },
      { name: rama(ROTA), sha: "c".repeat(40), pr: 40, moved: ahora },
      { name: "feature/tercera", sha: "d".repeat(40), pr: 43, moved: ahora },
    ],
  } }));
  await page.goto(`/apps/${app}/abiertas`);
  const lineas = page.locator(".abiertas-tabla .cola-integra");
  await expect(lineas).toHaveCount(3);
  await expect(lineas.nth(0)).toContainText(es ? "Se prueba ahora encima de main; solo se integra si pasa" : "Tested now on top of main; it is merged only if it passes");
  await expect(lineas.nth(0).getByRole("link")).toHaveAttribute("href", `/apps/${app}/runs/5101`);
  await expect(lineas.nth(1)).toContainText(es ? "Fuera de la cola" : "Out of the queue");
  await expect(lineas.nth(1)).toContainText(es ? "La mezcla con main falló en platform:test: no se integró" : "The merge with main failed in platform:test: not merged");
  await expect(lineas.nth(1).getByRole("link")).toHaveAttribute("href", `/apps/${app}/runs/5099`);
  // Tested at the same time as the first, with it ahead (encargo 184).
  await expect(lineas.nth(2)).toContainText(es ? "En la cola, turno 3" : "In the queue, turn 3");
  await expect(lineas.nth(2)).toContainText(es ? "Se prueba ahora con #41 delante, encima de main; solo se integra si pasa" : "Tested now with #41 ahead, on top of main; it is merged only if it passes");
  expect(problemas).toEqual([]);
});
