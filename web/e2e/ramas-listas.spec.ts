import type { Page, Route } from "@playwright/test";
import { test, expect } from "./vigia";

// How each ready encargo merges (encargo 109, decision Ruta 264), on a phone: three ready branches of one app, two that
// change the same line of cart.go and one that touches nothing of theirs. Each row says it (the two name each other and
// the file; the third goes in cleanly), and the box above them gives the order. Once one is merged, the other conflicts
// with main: the box says main moved on with it, its row says so in red, and «Ask it to update it» leaves its agent the
// comment. The table of them all waits in Deliveries → Open branches. The merges are the test's own answers (the
// server's are worked out on the forja, which the test server does not have); the app is one nueva-app.spec.ts made in
// this language (this file runs after it).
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

const CUPONES = 990301, ENVIO = 990302, FOTOS = 990303;
const rama = (id: number) => `feature/encargo-${id}-carrito`;

test("each ready encargo says what it conflicts with, and the order to merge them", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  await page.setViewportSize({ width: 390, height: 844 });

  const listo = (id: number, title: string, choques: object) => ({
    id, title, body: "", app, status: "delivered", createdBy: "p0dxD", byAgent: false, links: [], route: "local", result: "Listo.",
    createdAt: new Date(Date.now() - 3600e3).toISOString(), updatedAt: new Date().toISOString(),
    delivery: { branch: rama(id), known: true, repo: `o/${app}`, choques },
  });
  const hace = new Date(Date.now() - 120e3).toISOString();
  // Before: cupones and envío change the same line; fotos goes in cleanly with all.
  const antes = {
    mainSha: "a1b2c3d4e5f6", complete: true, probado: hace,
    encargos: [
      { encargo: FOTOS, branch: rama(FOTOS), sha: "f0705", clean: true, turn: 1, of: 3 },
      { encargo: CUPONES, branch: rama(CUPONES), sha: "c0901", clean: false, turn: 2, of: 3, con: [{ encargo: ENVIO, branch: rama(ENVIO), files: ["cart.go"] }] },
      { encargo: ENVIO, branch: rama(ENVIO), sha: "e0702", clean: false, turn: 3, of: 3, con: [{ encargo: CUPONES, branch: rama(CUPONES), files: ["cart.go"] }], despues: [CUPONES] },
    ],
  };
  // After cupones is merged: envío conflicts with main since then.
  const despues = (pedido?: object) => ({
    mainSha: "b2c3d4e5f6a7", complete: true, probado: hace, avances: [{ encargo: CUPONES, ramas: [ENVIO] }],
    encargos: [
      { encargo: FOTOS, branch: rama(FOTOS), sha: "f0705", clean: true, turn: 1, of: 2 },
      { encargo: ENVIO, branch: rama(ENVIO), sha: "e0702", clean: false, turn: 2, of: 2, main: ["cart.go"], desde: [CUPONES], pedido },
    ],
  });
  let mapa: { encargos: { encargo: number }[] } = antes;
  const titulos: Record<number, string> = { [CUPONES]: "Cupones en el carrito", [ENVIO]: "Envío gratis", [FOTOS]: "Fotos del producto" };
  const filas = () => mapa.encargos.map((c) => listo(c.encargo, titulos[c.encargo], c));
  await page.route((u) => u.pathname === "/api/encargos", (r) => conLoReal(r, (real) => [...filas(), ...(real as unknown[])]));
  await page.route(`**/api/apps/${app}/choques`, (r) => r.fulfill({ json: mapa }));
  let pedido: string | undefined;
  await page.route(/\/api\/encargos\/\d+\/actualizar$/, async (r) => {
    pedido = new URL(r.request().url()).pathname;
    mapa = despues({ at: new Date().toISOString(), answered: false });
    await r.fulfill({ status: 201, json: { id: 1, encargoId: ENVIO, author: "p0dxD", body: "x", createdAt: new Date().toISOString() } });
  });

  await page.goto("/ruta?tab=encargos&ver=lista");
  const fila = (id: number) => page.locator(`#encargo-${id} .choques-fila`);
  await expect(fila(FOTOS)).toContainText(es ? "Entra limpio en main y con los otros 2 listos" : "Goes into main cleanly, and with the other 2 ready ones");
  await expect(fila(CUPONES).locator(".con-otro")).toHaveText(es ? `Choca con el encargo ${ENVIO} en cart.go` : `Conflicts with encargo ${ENVIO} in cart.go`);
  await expect(fila(ENVIO).locator(".con-otro")).toHaveText(es ? `Choca con el encargo ${CUPONES} en cart.go` : `Conflicts with encargo ${CUPONES} in cart.go`);
  await expect(fila(ENVIO)).toContainText(es ? `actualizar después del #${CUPONES}` : `update it after #${CUPONES}`);
  await expect(fila(CUPONES).locator(".con-main")).toHaveCount(0);

  const orden = page.getByRole("complementary", { name: es ? `Orden sugerido para integrar en ${app}` : `Suggested order to merge in ${app}` });
  await expect(orden.locator("li")).toHaveCount(3);
  await expect(orden.locator("li").nth(0)).toContainText(`#${FOTOS}`);
  await expect(orden.locator("li").nth(1)).toContainText(`#${CUPONES}`);
  await expect(orden.locator("li").nth(2)).toContainText(es ? `#${ENVIO} Envío gratis — actualizar después del #${CUPONES}` : `#${ENVIO} Envío gratis — update it after #${CUPONES}`);
  await expect(orden).toContainText(es ? "Probado contra main a1b2c3d" : "Tried against main a1b2c3d");
  await expect(orden).toContainText(es ? "Aquí solo salen los choques de texto" : "Only conflicts in the text show here");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // Cupones is merged: envío conflicts with main now, in red, and its agent can be asked to update it.
  mapa = despues();
  await page.reload();
  await expect(orden.locator(".choques-avance")).toHaveText(es
    ? `Main avanzó con el encargo ${CUPONES}: estas ramas listas ya no entran limpias: #${ENVIO}`
    : `Main moved on with encargo ${CUPONES}: these ready branches no longer go in cleanly: #${ENVIO}`);
  const conMain = fila(ENVIO).locator(".con-main");
  await expect(conMain).toContainText(es ? "Choca con main en cart.go: hay que actualizar la rama" : "Conflicts with main in cart.go: the branch has to be updated");
  await expect(conMain).toContainText(es ? `main avanzó con el encargo ${CUPONES}` : `main moved on with encargo ${CUPONES}`);
  expect(await conMain.evaluate((el) => getComputedStyle(el).color)).not.toBe(await fila(FOTOS).locator(".limpio").evaluate((el) => getComputedStyle(el).color));
  await expect(fila(FOTOS)).toContainText(es ? "Entra limpio en main y con el otro listo" : "Goes into main cleanly, and with the other ready one");
  await expect(fila(FOTOS).getByRole("button", { name: es ? "Pedir que la actualice" : "Ask it to update it" })).toHaveCount(0);
  const pedir = fila(ENVIO).getByRole("button", { name: es ? "Pedir que la actualice" : "Ask it to update it" });
  expect((await pedir.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await pedir.click();
  await expect.poll(() => pedido).toBe(`/api/encargos/${ENVIO}/actualizar`);
  await expect(fila(ENVIO)).toContainText(es ? "Se le pidió a su agente que la actualice" : "Its agent was asked to update it");
  await expect(pedir).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // The whole table, as a detail in Deliveries → Open branches.
  await page.goto(`/apps/${app}/abiertas`);
  const detalle = page.locator(".choques-tabla-detalle");
  await detalle.getByText(es ? "Choques entre los encargos listos" : "Conflicts between ready encargos").click();
  const tabla = detalle.getByRole("table");
  const envio = tabla.getByRole("row").filter({ has: page.getByRole("rowheader", { name: new RegExp(`#${ENVIO}`) }) });
  await expect(envio.getByRole("cell").nth(0)).toContainText(es ? "Choca" : "Conflicts");
  await expect(envio.getByRole("cell").nth(0)).toContainText("cart.go");
  const fotos = tabla.getByRole("row").filter({ has: page.getByRole("rowheader", { name: new RegExp(`#${FOTOS}`) }) });
  await expect(fotos.getByRole("cell").nth(0)).toHaveText(es ? "limpio" : "clean");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(problemas).toEqual([]);
});
