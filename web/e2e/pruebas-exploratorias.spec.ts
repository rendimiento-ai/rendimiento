import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The exploratory tests of a pull request's copy (Ruta 400), from its card to an encargo of what they found: asked with
// what to try, a time and a most to spend; followed while they go, and stopped; read on a phone. The test server makes
// no copies and has no model, so the copy's answers are the browser's own.
const hace = (min: number) => new Date(Date.now() - min * 60000).toISOString();
const hallazgo = (id: number, mas: object) => ({ id, at: hace(2), gravedad: "grave", clase: "cuentas", titular: "El total sale negativo", que: "El carrito acepta cantidades menores que cero.", pasos: ["Agregue un producto", "Cambie la cantidad a -2", "Mire el total"], veces: 2, ruta: "/carrito", aparato: "computer", foto: true, ...mas });
const cabe = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);

test("a person explores a copy, stops it and makes an encargo of what it found", async ({ page }, info) => {
  const es = info.project.name === "es";
  const app = ((await (await page.request.get("/api/apps")).json()) as { name: string }[]).find((a) => a.name.endsWith(`-${info.project.name}`))!;
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  const foto = await page.screenshot({ type: "jpeg", quality: 60 });
  const vista = async (n: string) => { if (process.env.FOTOS) await page.screenshot({ path: `${process.env.FOTOS}/${n}-${info.project.name}.png`, fullPage: true }); };
  await page.route(`**/api/apps/${app.name}`, async (r) => {
    const res = await r.fetch();
    const a = await res.json();
    await r.fulfill({ response: res, json: { ...a, role: "admin", spec: { ...a.spec, previews: { max: 5 } } } });
  });
  await page.route(`**/api/apps/${app.name}/copias`, (r) => r.fulfill({ json: {
    previews: { keep: 7, max: 5, data: "empty", maxKeep: 30, extend: 3 }, where: "cluster", gone: [], memoryMiB: 100, memoryFrom: "usage",
    live: [{ name: "app-pr-61", pull: 61, title: "Carrito", url: "https://app-pr-61.example.com", branch: "carrito", run: 990461, health: "Healthy", memoryMiB: 100, memoryFrom: "usage", madeAt: hace(600), pushedAt: hace(60), deletesOn: hace(-9000) }],
  } }));

  const base = `**/api/apps/${app.name}/copias/61`;
  let e: Record<string, unknown> | undefined;
  let pedida: Record<string, unknown> = {};
  let reason = "el navegador no está";
  await page.route(`${base}/exploracion`, (r) => {
    if (r.request().method() === "POST") {
      pedida = r.request().postDataJSON();
      e = { id: 5, pull: 61, ...pedida, gastoMicros: 0, estado: "cola", funciono: [], falto: [], pedidaPor: "ana", creada: hace(0), pasos: [], hallazgos: [] };
      return r.fulfill({ status: 201, json: e });
    }
    return r.fulfill({ json: { pull: 61, title: "Carrito", url: "https://app-pr-61.example.com/", datos: false, cuenta: true, reason: reason || undefined, exploracion: e } });
  });
  let detenida = false;
  await page.route(`${base}/exploracion/5/detener`, (r) => { detenida = true; e = { ...e, estado: "terminada", fin: "persona", termino: hace(0) }; return r.fulfill({ status: 204 }); });
  await page.route(`${base}/hallazgos/*/foto`, (r) => r.fulfill({ contentType: "image/jpeg", body: foto }));
  await page.route(`${base}/hallazgos/11/encargo`, (r) => { (e!.hallazgos as { id: number; encargo?: number }[]).find((h) => h.id === 11)!.encargo = 77; return r.fulfill({ json: { encargo: 77, nuevo: true } }); });
  await page.route(`${base}/hallazgos/12/no-es`, (r) => { (e!.hallazgos as { id: number; noEs?: boolean }[]).find((h) => h.id === 12)!.noEs = true; return r.fulfill({ status: 204 }); });

  // From the copy's card. While it cannot be explored, the page says why and asks for nothing.
  await page.goto(`/apps/${app.name}/caminos`);
  await page.locator("#copia-61").getByRole("link", { name: es ? "Explorarla" : "Explore it" }).click();
  await expect(page.getByRole("heading", { level: 1, name: es ? "Explorar esta copia" : "Explore this copy" })).toBeVisible();
  const empezar = page.getByRole("button", { name: es ? "Empezar a explorar" : "Start exploring" });
  await expect(page.getByRole("note")).toContainText("el navegador no está");
  await page.getByRole("button", { name: es ? "Comprar con datos raros" : "Buy with odd data" }).click();
  await expect(empezar).toBeDisabled();
  reason = "";
  await page.reload();
  await page.getByRole("button", { name: es ? "Comprar con datos raros" : "Buy with odd data" }).click();
  await expect(page.getByText(es ? "Esta copia empieza con la base de datos vacía" : "This copy starts with an empty database")).toBeVisible();
  await page.getByRole("radio", { name: es ? "10 minutos" : "10 minutes" }).check();
  const tope = page.getByLabel(es ? "Gasto máximo, en dólares" : "The most it may spend, in dollars");
  await tope.fill("50");
  await expect(page.getByText(es ? "Entre 0.10 y 10.00 dólares." : "Between 0.10 and 10.00 dollars.")).toBeVisible();
  await tope.fill("$0,50");
  await vista("pedir");
  await empezar.click();
  await expect(page.getByRole("heading", { level: 1, name: es ? "La exploración espera su turno" : "The exploration is waiting its turn" })).toBeVisible();
  expect(pedida).toMatchObject({ minutos: 10, topeMicros: 500_000 });
  expect(String(pedida.objetivo)).toContain(es ? "cantidades" : "quantities");

  // While it goes: how far, how much, the last step and the last finding.
  e = { ...e, estado: "explorando", empezo: hace(6), gastoMicros: 210_000, hallazgos: [hallazgo(11, {})],
    pasos: [{ at: hace(6), tipo: "open", texto: "Abre la copia" }, { at: hace(4), tipo: "fill", texto: "Pone -2 en la cantidad" }, { at: hace(2), tipo: "report", texto: "El total sale negativo" }] };
  await expect(page.getByText(es ? "Va en el minuto 6 de 10" : "Minute 6 of 10")).toBeVisible();
  await expect(page.getByText(es ? "$0.21 de $0.50" : "$0.21 of $0.50")).toBeVisible();
  await expect(page.getByRole("img", { name: es ? "6 de 10 flores abiertas" : "6 of 10 flowers open" })).toBeVisible();
  await expect(page.locator(".pasos-xp24 li").first()).toContainText("El total sale negativo");
  await vista("explorando");
  await page.getByRole("button", { name: es ? "Detener y ver lo que hay" : "Stop and see what there is" }).click();
  await expect(page.getByRole("heading", { level: 1, name: es ? "¡Lotería! Encontró 1 cosa" : "¡Lotería! It found 1 thing" })).toBeVisible();
  expect(detenida).toBe(true);

  // What it found, on a phone: how bad it is in words, how to see it, and what to do with it.
  e = { ...e, fin: "tiempo", funciono: ["Pagar con tarjeta de prueba"], falto: ["Los cupones"], hallazgos: [hallazgo(11, {}), hallazgo(12, { gravedad: "confirmar", clase: "lento", titular: "Pagar tardó", veces: 1, foto: false }), hallazgo(13, { gravedad: "molesto", clase: "colado", titular: "Entra sin cuenta", aparato: "phone" })] };
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  const uno = page.getByRole("article", { name: "El total sale negativo" });
  await expect(uno).toContainText(es ? "Grave" : "Serious");
  await expect(uno.getByText("Cambie la cantidad a -2")).toBeVisible();
  await expect(uno.getByRole("link", { name: es ? "Abrir en la copia" : "Open in the copy" })).toHaveAttribute("href", "https://app-pr-61.example.com/carrito");
  await uno.getByRole("button", { name: es ? "Crear encargo" : "Create an encargo" }).click();
  await expect(uno.getByRole("link", { name: es ? "Ver el encargo n.º 77" : "See encargo #77" })).toBeVisible();
  const dos = page.getByRole("article", { name: "Pagar tardó" });
  await expect(dos).toContainText(es ? "Por confirmar" : "To be confirmed");
  await dos.getByRole("button", { name: es ? "No es problema" : "It is no problem" }).click();
  await expect(page.getByRole("article").last()).toContainText(es ? "Marcado como que no es problema" : "Marked as no problem");
  await expect(page.getByText("Los cupones")).toBeVisible();
  expect(await cabe(page), "it fits a phone").toBe(true);
  await vista("telefono");
  if (process.env.FOTOS) {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.evaluate(() => { document.documentElement.dataset.theme = "night"; });
    await vista("noche");
  }

  // One that could not finish says why, and can be asked again with the same words.
  e = { ...e, estado: "fallo", note: "la copia no quedó sana", hallazgos: [], funciono: [], falto: [] };
  await page.reload();
  await expect(page.getByText(es ? "Motivo: la copia no quedó sana." : "Why: la copia no quedó sana.")).toBeVisible();
  await page.getByRole("button", { name: es ? "Explorar otra vez" : "Explore again" }).click();
  await expect(page.getByLabel(es ? "¿Qué quiere que intente?" : "What do you want it to try?")).toHaveValue(String(pedida.objetivo));
});

test("a person explores the published site, where the agent only looks", async ({ page }, info) => {
  const es = info.project.name === "es";
  const app = ((await (await page.request.get("/api/apps")).json()) as { name: string }[]).find((a) => a.name.endsWith(`-${info.project.name}`))!;
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  const vista = async (n: string) => { if (process.env.FOTOS) await page.screenshot({ path: `${process.env.FOTOS}/${n}-${info.project.name}.png`, fullPage: true }); };
  let publicada = false;
  await page.route(`**/api/apps/${app.name}`, async (r) => {
    const res = await r.fetch();
    const a = await res.json();
    await r.fulfill({ response: res, json: { ...a, role: "admin", spec: { ...a.spec, tests: { build: "e2e" } }, status: { ...a.status, release: publicada ? 12 : 0 } } });
  });
  let e: Record<string, unknown> | undefined;
  let pedida: Record<string, unknown> = {};
  await page.route(`**/api/apps/${app.name}/copias/0/exploracion`, (r) => {
    if (r.request().method() === "POST") {
      pedida = r.request().postDataJSON();
      e = { id: 9, pull: 0, ...pedida, gastoMicros: 0, estado: "explorando", funciono: [], falto: [], pedidaPor: "ana", creada: hace(0), pasos: [], hallazgos: [] };
      return r.fulfill({ status: 201, json: e });
    }
    return r.fulfill({ json: { pull: 0, url: "https://tienda.example.com", version: 12, datos: false, cuenta: false, exploracion: e } });
  });

  // The way in is there once something is published.
  const entrar = page.getByRole("link", { name: es ? "Explorar el sitio publicado" : "Explore the published site" });
  await page.goto(`/apps/${app.name}/caminos`);
  await expect(page.getByRole("button", { name: es ? "Paso a paso" : "Step by step" })).toBeVisible();
  await expect(entrar).toHaveCount(0);
  publicada = true;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await expect(entrar).toBeVisible();
  expect(await cabe(page), "Roads fits a phone").toBe(true);
  await vista("sitio-caminos");
  await entrar.click();
  // It is a section of the app, beside Roads.
  await expect(page.getByRole("heading", { name: es ? "Explorar el sitio publicado" : "Explore the published site" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: es ? "Entregas" : "Deliveries" }).getByRole("link", { name: es ? "Explorar" : "Explore" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByText(es ? "Iniciar sesión, comprar ni enviar formularios" : "Sign in, buy or send forms", { exact: true })).toBeVisible();
  await expect(page.getByText(es ? "Mira la versión 12" : "It looks at version 12")).toBeVisible();
  expect(await cabe(page), "it fits a phone").toBe(true);
  await vista("sitio-telefono");
  await page.getByRole("button", { name: es ? "Comparar números" : "Compare numbers" }).click();
  await page.setViewportSize({ width: 1280, height: 900 });
  await vista("sitio-pedir");
  await page.getByRole("button", { name: es ? "Empezar a explorar" : "Start exploring" }).click();
  await expect(page.getByRole("heading", { name: es ? "Explorando el sitio publicado" : "Exploring the published site" })).toBeVisible();
  expect(String(pedida.objetivo)).toContain(es ? "coinciden" : "agree");

  e = { ...e, estado: "terminada", fin: "copia", hallazgos: [hallazgo(21, { titular: "Dos calificaciones distintas", foto: false, ruta: "/acciones" })] };
  await page.reload();
  await expect(page.getByText(es ? "Se detuvo porque se publicó una versión nueva." : "It stopped because a new version was published.")).toBeVisible();
  await expect(page.getByRole("link", { name: es ? "Abrir en el sitio" : "Open in the site" })).toHaveAttribute("href", "https://tienda.example.com/acciones");
  if (process.env.FOTOS) await page.evaluate(() => { document.documentElement.dataset.theme = "night"; });
  await vista("sitio-noche");
});
