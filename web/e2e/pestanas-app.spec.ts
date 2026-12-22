import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// An app's page in six tabs (decision 194), on a phone (390 px): Today, Work board, Deliveries, Live, Notebook and Settings,
// each at least 44 px tall, behind «Change»; Deliveries opens on Runs, shows its sections, and opens again on the one last
// seen; the old addresses (/releases, /overview) still open their section under the right tab; nothing is wider than
// the phone. The app is one nueva-app.spec.ts made in this language (this file runs after it).
async function unaApp(page: Page, idioma: string): Promise<string> {
  const r = await page.request.get("/api/apps");
  expect(r.ok()).toBeTruthy();
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}

test("an app's page in six tabs, with their sections", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/apps/${app}`);
  const pestanas = page.getByRole("navigation", { name: es ? "Partes de la aplicación" : "Parts of the app" });
  const ir = async (nombre: string) => {
    await pestanas.getByRole("button").click();
    await pestanas.getByRole("link", { name: nombre }).click();
  };
  const actual = pestanas.locator('a[aria-current="page"]');
  await pestanas.getByRole("button").click();
  await expect(pestanas.getByRole("link")).toHaveCount(6);
  for (const l of await pestanas.getByRole("link").all()) expect((await l.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await expect(actual).toContainText(es ? "Hoy" : "Today");
  await pestanas.getByRole("button").click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // Deliveries: Runs first, then its sections.
  await ir(es ? "Entregas" : "Deliveries");
  await expect(page).toHaveURL(new RegExp(`/apps/${app}/runs$`));
  const secciones = page.getByRole("navigation", { name: es ? "Entregas" : "Deliveries" });
  await expect(secciones.getByRole("link")).toHaveCount(5);
  // Open branches: everything not merged yet, however old; here nothing is.
  await secciones.getByRole("link", { name: es ? "Abiertas" : "Open branches" }).click();
  await expect(page).toHaveURL(new RegExp(`/apps/${app}/abiertas$`));
  await expect(page.getByText(es ? "No hay nada abierto" : "Nothing is open")).toBeVisible();
  await secciones.getByRole("link", { name: es ? "Versiones" : "Releases" }).click();
  await expect(page).toHaveURL(new RegExp(`/apps/${app}/releases$`));

  // Live, then Deliveries again: back on the section last seen.
  await ir(es ? "En vivo" : "Running live");
  await expect(page).toHaveURL(new RegExp(`/apps/${app}/overview$`));
  await ir(es ? "Entregas" : "Deliveries");
  await expect(page).toHaveURL(new RegExp(`/apps/${app}/releases$`));

  // An old address opens its section under its tab.
  await page.goto(`/apps/${app}/visits`);
  await expect(actual).toContainText(es ? "En vivo" : "Running live");
  await expect(page.getByRole("navigation", { name: es ? "En vivo" : "Running live" }).getByRole("link", { name: es ? "Visitas" : "Visits" })).toHaveAttribute("aria-current", "page");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(problemas).toEqual([]);
});

// What the header says is what happens: an app that is paused, or whose version is coming in, does not «answer»; and on
// a phone the folded button says that something in another section needs a look.
test("an app's header says how it is, and the folded sections say what needs a look", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  let status: object = {}, lastRun: object | undefined, spec: object = {};
  await page.route(`**/api/apps/${app}`, async (r) => {
    const res = await r.fetch();
    const a = await res.json();
    r.fulfill({ response: res, json: { ...a, down: [], lastRun, spec: { ...a.spec, ...spec }, status: { ...a.status, release: 7, ...status } } });
  });
  await page.setViewportSize({ width: 390, height: 844 });
  const dice = page.locator(".cabeza-app24 > p");
  const boton = page.getByRole("navigation", { name: es ? "Partes de la aplicación" : "Parts of the app" }).getByRole("button");
  status = { phase: "Healthy" };
  await page.goto(`/apps/${app}/settings`);
  await expect(dice).toHaveText(es ? "Está publicada y sus servicios responden." : "It is live, and its services answer.");
  await expect(boton.locator(".falta-app24")).toHaveCount(0);

  status = { phase: "Progressing" };
  lastRun = { id: 990201, status: "failed", branch: "main", createdAt: new Date().toISOString() };
  await page.reload();
  await expect(dice).toHaveText(es ? "Una versión está entrando." : "A version is on its way in.");
  await expect(boton.locator(".falta-app24")).toHaveAttribute("title", es ? "Entregas: La última ejecución falló" : "Deliveries: The last run failed");

  status = { phase: "Suspended" };
  await page.reload();
  await expect(dice).toHaveText(es ? "Está en pausa: nada de ella corre hasta que alguien la reanude." : "It is paused: nothing of it runs until someone resumes it.");
  expect(problemas).toEqual([]);
});
