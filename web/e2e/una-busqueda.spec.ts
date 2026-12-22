import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// Home in Cotija v24: the apps have their own box, which filters them as one types (the address keeps ?q=) and says how
// many match; «Clear the search» empties it. The frame's search goes anywhere from here as from any other page, and does
// not touch the filter. Each card has its shortcuts: its last run and its runs. The app is one nueva-app.spec.ts made in this language (this file runs after it).
async function unaApp(page: Page, idioma: string): Promise<string> {
  const r = await page.request.get("/api/apps");
  expect(r.ok()).toBeTruthy();
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}

test("home: its box filters the apps, and each card has its shortcuts", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  await page.goto("/");
  await expect(page.locator("main .plaza24 .app24").first()).toBeVisible();

  const caja = page.getByRole("searchbox", { name: es ? "Buscar aplicaciones" : "Search apps" });
  await caja.fill(app);
  await expect(page).toHaveURL(new RegExp(`[?&]q=${app}`));
  // The line that says how many match comes once they are filtered; then only a few cards are left.
  await expect(page.locator("main .coinciden24")).toContainText(app);
  await expect(page.locator("main .plaza24 .app24", { hasText: app })).toHaveCount(1);
  await expect.poll(() => page.locator("main .plaza24 .app24").count()).toBeLessThan(5);
  // It survives a reload: it is in the address.
  await page.reload();
  await expect(caja).toHaveValue(app);
  await expect(page.locator("main .plaza24 .app24", { hasText: app })).toHaveCount(1);

  const teja = page.locator("main .plaza24 .app24", { hasText: app });
  const corridas = teja.getByRole("link", { name: es ? "Ejecuciones" : "Runs" });
  await expect(corridas).toHaveAttribute("href", `/apps/${app}/runs`);
  // Its layout height: the card comes in moving a little (app-entra24), which a bounding box would catch mid-way.
  expect(await corridas.evaluate((el) => (el as HTMLElement).offsetHeight)).toBeGreaterThanOrEqual(40);

  await page.locator("main .coinciden24").getByRole("button", { name: es ? "Quitar la búsqueda" : "Clear the search" }).click();
  await expect(caja).toHaveValue("");
  await expect(page).not.toHaveURL(/[?&]q=/);

  // The frame's search: «/» opens it from here too, it lists the app and Enter goes to it; the cards are not filtered.
  await page.locator("main h1").click();
  await page.keyboard.press("/");
  const general = page.locator("header.topbar .buscador input");
  await expect(general).toBeFocused();
  const todas = await page.locator("main .plaza24 .app24").count();
  await general.fill(app);
  await expect(page.locator("#buscador-lista [role=option]", { hasText: app }).first()).toBeVisible();
  await expect(page).not.toHaveURL(/[?&]q=/);
  await expect(page.locator("main .plaza24 .app24")).toHaveCount(todas);
  await general.press("Enter");
  await expect(page).toHaveURL(new RegExp(`/apps/${app}$`));
  expect(problemas).toEqual([]);
});

// The search finds every place and setting, not only pages by their name: «keys» (in either language) finds the Keys,
// with its book page beside it; Enter opens it. The book's sections come too, each opening the book in another tab.
test("the search finds settings by any word for them, with their book page, and the book's sections", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.goto("/seguridad");
  await expect(page.locator("main h1").first()).toBeVisible();
  const caja = page.locator("header.topbar .buscador input");
  await page.keyboard.press("/");
  await expect(caja).toBeFocused();
  for (const palabra of ["keys", "llaves", "cloudflare"]) {
    await caja.fill(palabra);
    const llaves = page.locator("#buscador-lista [role=group]").first().locator("[role=option]", { hasText: es ? "Llaves" : "Keys" }).first();
    await expect(llaves, palabra).toBeVisible();
    await expect(llaves.locator("a.buscador-libro")).toHaveAttribute("href", new RegExp(`^https://(learn|aprende)\\.rendimiento\\.ai/environment/deploy/#keys-and-settings$`));
    await expect(llaves.locator("a.buscador-libro")).toHaveAttribute("target", "_blank");
  }
  // The book's sections: «capacidad» in Spanish, «capacity» in English, by their heading.
  await caja.fill(es ? "capacidad" : "capacity");
  const libro = page.locator("#buscador-lista [role=group]", { has: page.locator("[role=option]") }).last();
  await expect(page.locator("#buscador-lista .buscador-opcion", { hasText: es ? "Capacidad" : "Capacity" }).first()).toBeVisible();
  await expect(libro.locator("[role=option]").first()).toContainText(/↗/);

  // Enter on the keys opens them here.
  await caja.fill(es ? "llaves" : "keys");
  // The list follows the box a moment after the last key: wait until it is the keys' before Enter.
  await expect(page.locator("#buscador-lista [role=option]").first()).toContainText(es ? "Llaves" : "Keys");
  await expect(page.locator("#buscador-lista [role=option]").first()).toHaveAttribute("aria-selected", "true");
  await caja.press("Enter");
  await expect(page).toHaveURL(/\/environment\/llaves$/);
  expect(problemas).toEqual([]);
});
