import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// An example world: six apps, one road that became slow and, when asked, the
// wall with a namespace stopped at it.
const serie = (n: number, f: (i: number) => number) => Array.from({ length: n }, (_, i) => f(i));
function mundo(barda = false) {
  const apps = ["tienda", "reservas", "pagos", "correo", "agenda", "mapas"];
  const nodes: object[] = [{ id: "internet", name: "Internet", kind: "internet", pods: 0, ready: 0 }];
  for (const a of apps) {
    nodes.push({ id: `${a}/web`, name: "web", kind: "service", system: a, language: "node", pods: 1, ready: 1, catalog: true, public: a === "reservas" ? ["https://reservas.example.com"] : undefined });
    nodes.push({ id: `${a}/api`, name: "api", kind: "service", system: a, pods: 1, ready: 1, catalog: true });
  }
  nodes.push({ id: "reservas/base", name: "base", kind: "postgres", system: "reservas", pods: 1, ready: 1, catalog: true });
  const call = (from: string, to: string, perMinute: number, p95Ms: number, slowFrom = 24) => ({
    from, to, sources: ["traced"],
    metrics: { perMinute, errors: 0, p50Ms: p95Ms / 3, p95Ms, trend: serie(24, () => perMinute), p50Trend: serie(24, () => p95Ms / 3), p95Trend: serie(24, (i) => (i >= slowFrom ? p95Ms : Math.min(p95Ms, 90))) },
  });
  return {
    barrios: [{ id: "centre", title: "", kind: "centre" }, { id: "ventas", title: "Ventas", kind: "declared" }],
    systems: apps.map((id, i) => ({ id, title: id, kind: "app", app: id, barrio: i < 3 ? "ventas" : "centre" })),
    nodes,
    edges: [call("tienda/web", "reservas/web", 13.5, 684, 18), call("reservas/web", "reservas/api", 20, 120), call("reservas/web", "pagos/api", 4, 96), call("correo/web", "agenda/api", 2, 60), { from: "reservas/api", to: "reservas/base", sources: ["needs"] }],
    generated: new Date().toISOString(), window: "1h", traces: true,
    barda: barda ? { state: "on", org: "ejemplo", ingress: "ingress", platform: "rendimiento", namespaces: ["monitoreo"], cidrs: [], outside: {}, nodes: {}, lan: {}, callers: [{ namespace: "pruebas", calls: ["reservas"], in: false }] } : undefined,
  };
}

const at = (ms: number) => new Date(Date.parse("2026-01-07T16:42:08Z") + ms).toISOString();
const paso = (id: string, parentId: string | undefined, name: string, start: number, ms: number, more = {}) => ({ id, parentId, traceId: "4bf92f3577b34da6", service: "reservas/api", name, kind: "internal", startedAt: at(start), durationUs: ms * 1000, error: false, ...more });
const solicitud = {
  trace: { id: "4bf92f3577b34da6", startedAt: at(0), durationUs: 684000, service: "reservas/api", name: "GET /api/resumen", services: ["reservas/api"], spans: 4, error: false, reason: "slow" },
  spans: [paso("a", undefined, "GET /api/resumen", 0, 684, { kind: "server" }), paso("b", "a", "SELECT reservas", 89, 492, { kind: "client", attributes: { "db.system": "postgresql" } }), paso("c", "a", "permisos", 89, 164, { events: [{ name: "bandera", at: at(120), attributes: { clave: "nuevo-resumen" } }] }), paso("d", "a", "respuesta", 600, 60)],
};

async function ejemplo(page: Page, barda = false) {
  await page.route("**/api/universe?**", (r) => r.fulfill({ json: mundo(barda) }));
  await page.route("**/api/universe/spans?**", (r) => r.fulfill({ json: { spans: [{ name: "GET /api/resumen", kind: "server", perMinute: 12, errors: 0, p95Ms: 684 }], traces: true } }));
  await page.route("**/api/universe/traces?**", (r) => r.fulfill({ json: { traces: [solicitud.trace] } }));
  await page.route("**/api/universe/traces/4bf92f3577b34da6", (r) => r.fulfill({ json: solicitud }));
  await page.route("**/api/apps/*/releases", (r) => r.fulfill({ json: [{ id: 7, number: 152, sha: "b3d12cf0aa11", images: {}, createdAt: at(0) }] }));
}
const ancho = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth);

test("the Universe opens on the pueblo that needs attention, and goes in and back", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await ejemplo(page);
  await page.goto("/universe");
  await expect(page.locator("main h1")).toHaveText(es ? "Universo" : "Universe");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/universe");
  await expect(page.locator(".u24-cab h2")).toHaveText(es ? "El pueblo desde el cerro" : "The village from the hill");
  await expect(page.locator(".u24-cab small")).toContainText(es ? "6 pueblos · 3 caminos" : "6 pueblos · 3 roads");
  await expect(page.locator(".pueblo24 .flotante")).toHaveCount(5);

  const lado = page.locator(".u24-lado");
  await expect(lado.locator("h2")).toHaveText("reservas");
  await expect(lado).toContainText("#152 · b3d12cf");
  await expect(lado.locator(".u24-lectura b")).toHaveText("684 ms");
  await expect(lado.locator(".u24-camino")).toHaveCount(2);
  await lado.locator(".u24-camino summary").first().click();
  await expect(lado.locator(".u24-camino .u-tick").first()).toBeVisible();

  // The chart: slow since the last quarter of the hour; each bar says its moment.
  const barras = page.locator(".u24-barras button");
  await expect(barras).toHaveCount(12);
  await expect(page.locator(".u24-barras .alta")).toHaveCount(3);
  await expect(page.locator(".u24-demora")).toContainText(es ? "Lleva unos 15 min arriba de 500 ms." : "It has been over 500 ms for about 15 min.");
  await barras.first().click();
  await expect(barras.first()).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".u24-eje b")).toHaveText("−55 min · 90 ms");

  await lado.locator(".u24-entrar .u24-boton").click();
  await expect(page).toHaveURL(/\?pueblo=reservas$/);
  await expect(page.locator(".u24-cab h2")).toHaveText(es ? "Dentro de reservas" : "Inside reservas");
  await lado.locator(".u24-pliegue .u-tick", { hasText: "api" }).first().click();
  await expect(lado.locator("h2").first()).toHaveText("api");
  await expect(lado.locator(`a[href="/services/reservas/api"]`)).toBeVisible();
  await expect(lado.locator(`a[href="/universe/requests/4bf92f3577b34da6"]`)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(lado.locator("h2")).toHaveText("reservas");
  await page.keyboard.press("Escape");
  await expect(page).toHaveURL(/\/universe$/);
  expect(problemas).toEqual([]);
});

test("the address opens a pueblo with one of its houses, and follows what is picked", async ({ page }) => {
  await ejemplo(page);
  const titulo = page.locator(".u24-lado h2").first(), solicitudes = page.locator(".u24-solicitudes a").first();
  await page.goto("/universe?barrio=ventas&pueblo=reservas&casa=api");
  await expect(titulo).toHaveText("api");
  await expect(solicitudes).toBeInViewport();
  await page.keyboard.press("Escape");
  await expect(titulo).toHaveText("reservas");
  await expect(page).toHaveURL(/\?barrio=ventas&pueblo=reservas$/);
  await page.locator(".u24-pliegue .u-tick", { hasText: "web" }).first().click();
  await expect(page).toHaveURL(/\?barrio=ventas&pueblo=reservas&casa=web$/);
  await expect(titulo).toHaveText("web");
  // A road is picked instead of the house; going back opens the house again.
  await page.locator(".u24-camino summary").first().click();
  await page.locator(".u24-camino .u-tick").first().click();
  await expect(page).not.toHaveURL(/casa=/);
  await page.goBack();
  await expect(page).toHaveURL(/casa=web$/);
  await expect(titulo).toHaveText("web");
  // A house that is not there leaves the pueblo.
  await page.goto("/universe?pueblo=reservas&casa=ninguna");
  await expect(titulo).toHaveText("reservas");
  await expect(page.locator(".u24-cab h2")).toContainText("reservas");
});

test("the map is picked by tapping, zooms, and is still drawn with movement off", async ({ page }) => {
  await ejemplo(page);
  await page.addInitScript(() => localStorage.setItem("rendimiento.movimiento", "off"));
  await page.goto("/universe");
  const lienzo = page.locator("canvas.u-canvas");
  await expect(lienzo).toBeVisible();
  const colores = () => lienzo.evaluate((c: HTMLCanvasElement) => {
    const d = c.getContext("2d")!.getImageData(0, 0, c.width, c.height).data, s = new Set<string>();
    for (let i = 0; i < d.length; i += 4 * 97) s.add(`${d[i] >> 4},${d[i + 1] >> 4},${d[i + 2] >> 4}`);
    return s.size;
  });
  await expect.poll(colores).toBeGreaterThan(40);
  const foto = () => lienzo.evaluate((c: HTMLCanvasElement) => c.toDataURL());
  await page.evaluate(() => document.fonts.ready.then(() => new Promise((r) => setTimeout(r, 400))));
  const quieto = await foto();
  await page.waitForTimeout(500);
  expect(await foto()).toBe(quieto);

  const cien = page.locator(".u24-cien");
  await page.locator(".u24-zoom button").last().click();
  await expect(cien).toHaveText("130%");
  await cien.click();
  await expect(cien).toHaveText("100%");

  // Tapping across the valley picks another pueblo than the one it opened on.
  const caja = (await lienzo.boundingBox())!, titulo = page.locator(".u24-lado h2").first();
  let otro = false;
  for (let y = 0.2; y < 0.9 && !otro; y += 0.08) {
    for (let x = 0.08; x < 0.95 && !otro; x += 0.07) {
      await lienzo.click({ position: { x: caja.width * x, y: caja.height * y } });
      otro = (await titulo.textContent()) !== "reservas" || page.url().includes("pueblo=");
    }
  }
  expect(otro).toBe(true);
});

test("the list does what the map does, and search goes to an app", async ({ page }, info) => {
  const es = info.project.name === "es";
  await ejemplo(page);
  await page.goto("/universe");
  await page.getByRole("button", { name: es ? "Lista" : "List", exact: true }).click();
  await expect(page.locator("canvas.u-canvas")).toHaveCount(0);
  const filas = page.locator(".u24-lista button");
  await expect(filas).toHaveCount(6);
  await filas.filter({ hasText: "agenda" }).click();
  await expect(page.locator(".u24-lado h2")).toHaveText("agenda");
  await filas.filter({ hasText: "agenda" }).click();
  await expect(page).toHaveURL(/pueblo=agenda/);
  await expect(filas).toHaveCount(2);
  // Kept on this device.
  await page.goto("/universe");
  await expect(filas).toHaveCount(6);
  await page.locator(".u24-busca input").fill("mapas");
  await expect(page.locator(".u24-lado h2")).toHaveText("mapas");
  await page.locator(".u24-region summary").click();
  await page.locator(".u24-region .u-tick").first().click();
  await expect(page).toHaveURL(/barrio=/);
});

test("the wall, its trancas and the period are still there", async ({ page }) => {
  await ejemplo(page, true);
  await page.goto("/universe");
  await page.locator(".u24-filtros .u24-ficha").last().click();
  await expect(page.locator(".u24-lado")).toContainText("pruebas");
  const pedido = page.waitForRequest((r) => r.url().includes("window=24h"));
  await page.locator(".u24-modos select").selectOption("24h");
  await pedido;
  const nuevo = page.waitForRequest((r) => r.url().includes("refresh=1"));
  await page.locator(".u24-otra").click();
  await nuevo;
});

test("3D is loaded only when asked for, and falls back to 2D", async ({ page }) => {
  await ejemplo(page);
  const pedidos: string[] = [];
  page.on("request", (r) => pedidos.push(r.url()));
  await page.goto("/universe");
  await expect(page.locator("canvas.u-canvas")).toBeVisible();
  expect(pedidos.filter((u) => u.includes("maqueta3d"))).toEqual([]);
  const pedido = page.waitForRequest((r) => r.url().includes("maqueta3d"));
  await page.locator(".u24-seg button").nth(1).click();
  await pedido;
  // With WebGL there is the 3D valley; without it, the flat one and a word about it.
  await expect(page.locator(".u-host canvas").first().or(page.locator("canvas.u-canvas"))).toBeVisible();
  await expect(page.locator(".u24-lado h2")).toHaveText("reservas");
});

test("a failed map can be asked for again, and an empty one says so", async ({ page }, info) => {
  let falla = true;
  await page.route("**/api/universe?**", (r) => (falla ? r.fulfill({ status: 403, json: { error: "not now" } })
    : r.fulfill({ json: { barrios: [], systems: [], nodes: [], edges: [], generated: new Date().toISOString(), window: "1h", traces: false } })));
  await page.goto("/universe");
  await expect(page.locator("main h1")).toBeVisible();
  falla = false;
  await page.locator(".n24-retry").click();
  await expect(page.locator(".u24-lado h2")).toHaveText(info.project.name === "es" ? "Todavía no hay pueblos" : "No pueblos yet");
  await expect(page.locator(".u24-modos select")).toHaveCount(0);
});

test("a request's steps are picked, walked and say what overlapped", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await ejemplo(page);
  await page.goto("/universe/requests/4bf92f3577b34da6");
  await expect(page.locator("main h1")).toHaveText(es ? "Solicitud 4bf92f35" : "Request 4bf92f35");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/universe");
  const pasos = page.locator(".u24-paso"), detalle = page.locator(".u24-paso-lado");
  await expect(pasos).toHaveCount(4);
  await expect(page.locator(".u24-aviso")).toBeVisible();
  await pasos.nth(1).click();
  await expect(detalle.locator("h2")).toHaveText("SELECT reservas");
  await expect(detalle).toContainText("581 ms");
  await detalle.locator(".u24-pliegue summary").click();
  await expect(detalle).toContainText("postgresql");
  await pasos.nth(2).click();
  await expect(detalle).toContainText("nuevo-resumen");
  await page.getByRole("button", { name: es ? "Recorrer los pasos" : "Walk the steps" }).click();
  await expect(pasos.last()).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("button", { name: es ? "Recorrer los pasos" : "Walk the steps" })).toBeVisible();
  // On a phone the step's facts open under its row.
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator(".u24-aqui")).toBeVisible();
  await expect(detalle).toHaveCount(0);
  await page.locator(".u24-rastro a").nth(1).click();
  await expect(page).toHaveURL(/pueblo=reservas/);
  expect(problemas).toEqual([]);
});

test("nothing spills over at any width", async ({ page }) => {
  await ejemplo(page, true);
  for (const ruta of ["/universe", "/universe?pueblo=reservas", "/universe/requests/4bf92f3577b34da6"]) {
    for (const w of [320, 390, 768, 1024, 1280]) {
      await page.setViewportSize({ width: w, height: 844 });
      await page.goto(ruta);
      await expect(page.locator("main [data-listo]").first()).toBeVisible();
      for (const s of await page.locator("main details:not([open]) > summary").all()) if (await s.isVisible()) await s.click();
      expect(await ancho(page), `${ruta} at ${w}`).toBeLessThanOrEqual(w);
    }
  }
});

test("a failed window change hides the previous map until the selected window succeeds", async ({ page }) => {
  let fail = true;
  await ejemplo(page);
  await page.route("**/api/universe?**", route => {
    const window = new URL(route.request().url()).searchParams.get("window");
    if (fail && window === "24h") return route.fulfill({ status: 503, json: { error: "period unavailable" } });
    return route.fulfill({ json: { ...mundo(), window } });
  });
  await page.goto("/universe");
  await expect(page.locator(".guia24")).toHaveAttribute("href", /\/guide\/universe\/$/);
  const select = page.locator(".u24-modos select");
  await expect(select).toHaveValue("1h");
  await select.selectOption("24h");
  const retry = page.locator(".universo24 .n24-retry");
  await expect(retry).toBeVisible();
  await expect(select).toHaveValue("24h");
  await expect(page.locator(".u24-cuerpo")).toHaveCount(0);
  fail = false;
  const request = page.waitForRequest(r => r.url().includes("window=24h"));
  await retry.click();
  await request;
  await expect(page.locator(".u24-cuerpo")).toBeVisible();
  await expect(retry).toHaveCount(0);
});

test("a late manual refresh cannot replace a newer period", async ({ page }) => {
  await ejemplo(page);
  let finish!: () => void;
  const delayed = new Promise<void>(resolve => { finish = resolve; });
  await page.route("**/api/universe?**", async route => {
    const params = new URL(route.request().url()).searchParams;
    if (params.has("refresh")) {
      await delayed;
      return route.fulfill({ status: 503, json: { error: "old refresh failed" } });
    }
    return route.fulfill({ json: { ...mundo(), window: params.get("window") } });
  });
  await page.goto("/universe");
  const started = page.waitForRequest(r => r.url().includes("refresh=1"));
  await page.locator(".u24-otra").click();
  await started;
  const select = page.locator(".u24-modos select");
  await select.selectOption("24h");
  await expect(page.locator(".u24-cuerpo")).toBeVisible();
  const done = page.waitForResponse(r => r.url().includes("refresh=1"));
  finish();
  await (await done).finished();
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(select).toHaveValue("24h");
  await expect(page.locator(".u24-cuerpo")).toBeVisible();
  await expect(page.locator(".universo24 .n24-retry")).toHaveCount(0);
});
