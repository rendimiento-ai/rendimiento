import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The Merging section of an app (encargo 183). First as the server answers it for an app nothing was merged in: every
// number not known is a dash with «No data yet», never a zero. Then with invented numbers: what is known, «≥» where a
// period was kept only in part, the files and branches, and the minutes with their table; on a phone nothing is wider
// than the screen. The app is one nueva-app.spec.ts made in this language (this file runs after it).
async function unaApp(page: Page, idioma: string): Promise<string> {
  const r = await page.request.get("/api/apps");
  expect(r.ok()).toBeTruthy();
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}

test("what an app's branches go through before they are merged", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  await page.setViewportSize({ width: 390, height: 844 });
  const cifras = page.locator(".integ24-cifras");
  const cifra = (en: string, esp: string) => cifras.locator("div", { has: page.getByText(es ? esp : en, { exact: true }) });

  await page.goto(`/apps/${app}/integracion`);
  await expect(cifras.locator("dd")).toHaveText(["—", "—", "—", "—", "—"]);
  await expect(cifra("Branches that conflicted", "Ramas que chocaron")).toContainText(es ? "Todavía no hay datos" : "No data yet");
  await expect(page.getByRole("note")).toContainText(es ? "no que sea cero" : "not zero");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  const dia = 86400e3, ahora = Date.now();
  const iso = (t: number) => new Date(t).toISOString();
  const periodo = (fin: number, dias: number, mas: object) => ({
    inicio: iso(fin - dias * dia), fin: iso(fin), parcial: false, choques: 0, integradas: 0, vueltas: null, por_traer: null, con_traer: null, sin_base: 0, espera_min: null, seguidas: null, ...mas,
  });
  const nada = { parcial: true, choques: null, integradas: null };
  const lleno = { choques: 4, integradas: 9, vueltas: 2.4, por_traer: 5, con_traer: 3, espera_min: 135, seguidas: 2 };
  await page.route(`**/api/apps/${app}/vueltas`, (r) => r.fulfill({ json: {
    desde: iso(ahora - 16 * dia),
    total: periodo(ahora, 30, { ...lleno, parcial: true }),
    semanas: Array.from({ length: 12 }, (_, i) => periodo(ahora - (11 - i) * 7 * dia, 7, i === 11 ? lleno : i === 10 ? {} : nada)),
    archivos: [{ archivo: "web/src/i18n/es/una-ruta-bastante-larga-para-un-telefono.ts", ramas: 3 }, { archivo: "server.go", ramas: 1 }],
    ramas: [{ rama: "feature/encargo-1-carrito", integrada: iso(ahora - dia), vueltas: 6, por_traer: 3, espera_min: 2000 }],
    dias: Array.from({ length: 30 }, (_, i) => ({ dia: iso(ahora - (29 - i) * dia).slice(0, 10), ramas: i < 2 ? null : i * 10, principal: i < 2 ? null : 40 })),
    metodos: { lineas: 2, sintaxis: 1, agente: 0, persona: 1 },
  } }));
  await page.reload();
  await expect(cifra("Branches that conflicted", "Ramas que chocaron").locator("dd")).toHaveText("≥ 4");
  await expect(cifra("Runs per branch merged", "Ejecuciones por rama integrada").locator("dd")).toHaveText("2.4");
  await expect(cifra("Runs for bringing main in", "Ejecuciones por traer main").locator("dd")).toHaveText("≥ 5");
  await expect(cifra("From ready to main", "De lista a main").locator("dd")).toHaveText("2.3 h");
  const semanas = page.locator(".integ24-tabla").first().locator("tbody tr");
  await expect(semanas).toHaveCount(12);
  await expect(semanas.nth(0).locator("td")).toHaveText(["4", "9", "2.4", "5", "2.3 h"]);
  await expect(semanas.nth(1).locator("td")).toHaveText(["0", "0", "—", "—", "—"]); // a quiet week: zero
  await expect(semanas.nth(2).locator("td")).toHaveText(["—", "—", "—", "—", "—"]); // before it was kept
  await expect(page.locator(".integ24-dia")).toHaveCount(30);
  await page.getByText(es ? "Tabla de datos" : "Data table").click();
  await expect(page.getByRole("cell", { name: "290" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: info.outputPath("telefono.png"), fullPage: true });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: info.outputPath("ancho.png"), fullPage: true });
  expect(problemas).toEqual([]);
});
