import { test, expect } from "./vigia";
import { llenarPlaza } from "./plaza-lleno";

// La Plaza in Cotija v24: its pages with something in them and with nothing, their deep links, and how they fit.
test("la Plaza: its deep links open what they name", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarPlaza(page);
  await page.goto("/integrar");
  await expect(page.locator(".bandeja-cuenta")).not.toHaveText("0");
  await page.goto("/mercado?puesto=la-espiga");
  await expect(page.getByRole("heading", { name: "La Espiga" }).first()).toBeVisible();
  await page.goto("/buzon?carta=43");
  await expect(page.getByRole("textbox").first()).toBeVisible();
  await page.goto("/bitacora");
  await expect(page.locator(".historia-plaza24 li").first()).toBeVisible();
  await expect(page.getByRole("region", { name: es ? "Esperan su aprobación" : "Waiting for your approval" })).toContainText("La versión 152 tarda el doble en responder.");
  expect(problemas).toEqual([]);
});

test("la Plaza with nothing in it says so", async ({ page, problemas }) => {
  await llenarPlaza(page, true);
  for (const url of ["/problems", "/registro"]) {
    await page.goto(url);
    await expect(page.locator(".vacio-plaza24").first(), url).toBeVisible();
  }
  await page.goto("/bitacora");
  await expect(page.locator(".historia-plaza24")).toHaveCount(0);
  await expect(page.locator(".nada-plaza24").first()).toBeVisible();
  await page.goto("/integrar");
  await expect(page.locator(".bandeja-vacia")).toBeVisible();
  expect(problemas).toEqual([]);
});

test("la Plaza fits from a phone to a desk, by day and by night", async ({ page, problemas }) => {
  test.setTimeout(120_000);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await llenarPlaza(page);
  for (const tema of ["day", "night"]) {
    await page.addInitScript((x) => { if (self === top) localStorage.setItem("rendimiento.tema", x); }, tema);
    for (const url of ["/problems", "/integrar", "/bitacora", "/registro", "/mercado", "/mercado?puesto=la-espiga", "/mercado/nuevo", "/mercado/la-espiga", "/escribir", "/buzon", "/buzon?carta=43"]) {
      await page.goto(url);
      await expect(page.locator("main h1")).toBeVisible();
      await expect(page.locator("main .esq")).toHaveCount(0);
      for (const w of [320, 390, 768, 1024, 1280]) {
        await page.setViewportSize({ width: w, height: 900 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth), `${url} at ${w}`).toBeLessThanOrEqual(w);
      }
    }
  }
  expect(problemas).toEqual([]);
});
