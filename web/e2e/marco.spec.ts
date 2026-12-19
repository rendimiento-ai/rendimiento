import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The Cotija v24 frame of the pages of Apps does everything the bar of the
// other pages does, on a computer and on a phone: each page, the search, the
// bell, the account with its organization, the theme, the movement and the
// way out. (That it leads to every page is in paginas.spec.ts.)
// The hummingbird shows where an AI can answer, which the test server has not.
test.beforeEach(async ({ page }) => {
  const ia = { id: "local", model: "qwen", mensajeMicros: 0, gratis: true };
  await page.route("**/api/ayudante", (r) => r.fulfill({ json: { mensajes: [], ias: [ia], ia: "local", libro: "https://learn.example.com/" } }));
});

const sinDesborde = async (page: Page, ancho: number) => expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(ancho);

test("the frame at 1280 px: one row, and each thing at hand", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  const barra = page.locator("header.marco24 .barra24");
  const centro = async (sel: string) => { const b = (await barra.locator(sel).first().boundingBox())!; return b.y + b.height / 2; };
  const marca = await centro("a.marca24");
  for (const sel of [".grupos24 > a", ".buscador-abrir", "button.campana-boton", "button.tema-boton", "button.cuenta-boton", ".ayudante-boton"]) {
    expect(Math.abs((await centro(sel)) - marca), `${sel} shares the brand's row`).toBeLessThan(8);
  }
  expect((await barra.boundingBox())!.height, "one row").toBeLessThan(80);
  await expect(page.locator(".secciones24 a")).toHaveCount(await page.locator("#opciones-apps a").count());
  await expect(page.locator('.secciones24 a[href="/new"]')).toBeVisible();
  await expect(page.locator(".guia24")).toHaveAttribute("href", /\/start\/tour\/#apps$/);
  await sinDesborde(page, 1280);

  // A group opens with the keyboard, closes with Escape (back on its button) and with a click outside, and leads to its pages.
  const plaza = page.getByRole("button", { name: es ? "La Plaza" : "The plaza" });
  await plaza.focus();
  await page.keyboard.press("Enter");
  const opciones = page.locator("#opciones-plaza");
  await expect(opciones).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(opciones.locator("a").first()).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(opciones).toBeHidden();
  await expect(plaza).toBeFocused();
  await plaza.click();
  await page.mouse.click(2, 600); // the page's margin, which no menu covers
  await expect(opciones).toBeHidden();
  await plaza.click();
  await opciones.locator('a[href="/integrar"]').click();
  await expect(page).toHaveURL(/\/integrar$/);
  expect(problemas).toEqual([]);
});

test("the frame keeps in sight the open problems and a new version", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.route("**/api/problems/count", (r) => r.fulfill({ json: { open: 3 } }));
  await page.goto("/");
  const plaza = page.getByRole("button", { name: es ? "La Plaza" : "The plaza" });
  await expect(plaza.locator(".nav-count")).toHaveText("3");
  await plaza.click();
  await expect(page.getByRole("link", { name: es ? "Problemas, 3 abiertos" : "Problems, 3 open" })).toBeVisible();
  expect(problemas).toEqual([]);
});

test("the frame's account: who, the organization, the language and the way out; the theme and the movement beside it", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  const raiz = page.locator("html");
  const boton = page.locator("header.marco24 button.cuenta-boton");
  const menu = page.locator("#menu-cuenta");
  await boton.click();
  await expect(menu).toContainText(es ? "Organización" : "Organization");
  await expect(menu).toContainText(es ? "Idioma" : "Language");
  await expect(menu.locator('a[href="/members"]')).toBeVisible();
  await expect(menu.locator('a[href="/escribir"]')).toBeVisible();
  await page.keyboard.press("End");
  await expect(menu.getByRole("button", { name: es ? "Cerrar sesión" : "Sign out" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(boton).toBeFocused();

  const acciones = page.locator(".acciones24");
  await acciones.getByRole("button", { name: es ? "Cambiar a la noche" : "Switch to night" }).click();
  await expect(raiz).toHaveAttribute("data-theme", "night");
  await acciones.locator("button.tema-boton").click();
  const colores = page.locator(".tema-panel");
  await colores.getByRole("button", { name: "Sierra" }).click();
  await expect(raiz).toHaveAttribute("data-tema", "sierra");
  await page.reload();
  await expect(page.locator("main h1")).toBeVisible();
  await expect(raiz).toHaveAttribute("data-theme", "night");
  await expect(raiz).toHaveAttribute("data-tema", "sierra");
  const antes = await raiz.getAttribute("data-motion");
  await acciones.getByRole("button", { name: es ? /movimiento/i : /movement|motion/i }).click();
  expect(await raiz.getAttribute("data-motion")).not.toBe(antes);
  expect(problemas).toEqual([]);
});

for (const width of [390, 320]) {
  test(`the frame on a phone of ${width} px: the pages, the search, the bell and the account`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es";
    await page.setViewportSize({ width, height: 844 });
    await page.goto("/");
    await expect(page.locator(".menu-hoja")).toHaveCount(0);
    const dentro = async (sel: string) => {
      const caja = (await page.locator(sel).boundingBox())!;
      expect(caja.x, sel).toBeGreaterThanOrEqual(0);
      expect(caja.x + caja.width, sel).toBeLessThanOrEqual(width);
    };
    // Each group opens inside the screen.
    for (const id of ["apps", "plaza", "access"]) {
      await page.locator(`button[aria-controls="opciones-${id}"]`).click();
      await expect(page.locator(`#opciones-${id}`)).toBeVisible();
      await dentro(`#opciones-${id}`);
    }
    await page.mouse.click(2, 600); // the page's margin, which no menu covers
    await page.locator("button.campana-boton").click();
    await dentro(".campana-panel");
    await page.keyboard.press("Escape");

    // On a phone the theme and the movement are in the account's menu.
    await page.locator("button.cuenta-boton").click();
    await dentro("#menu-cuenta");
    await expect(page.locator("#menu-cuenta")).toContainText(es ? "Tema" : "Theme");
    await expect(page.locator("#menu-cuenta button.tema-boton")).toBeVisible();
    await expect(page.locator("#menu-cuenta").getByRole("button", { name: es ? "Cerrar sesión" : "Sign out" })).toBeVisible();
    await page.keyboard.press("Escape");

    // The hummingbird answers from here too.
    await page.locator(".ayudante-boton").click();
    await expect(page.locator("#ayudante-pregunta")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.locator("#ayudante-pregunta")).toHaveCount(0);

    await page.locator("button.buscador-abrir").click();
    const caja = page.locator(".buscador.flotante input");
    await expect(caja).toBeFocused();
    await caja.fill("bitacora");
    await expect(page.locator("#buscador-lista [role=option]").first()).toBeInViewport();
    await sinDesborde(page, width);
    await caja.press("Enter");
    await expect(page).toHaveURL(/\/bitacora$/);

    // The sections of Apps, from their button.
    await page.goto("/");
    await page.locator(".secciones24 > button").click();
    await page.locator('.secciones24 a[href="/numeros"]').click();
    await expect(page).toHaveURL(/\/numeros$/);
    expect(problemas).toEqual([]);
  });
}
