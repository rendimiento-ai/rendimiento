import { test, expect } from "./vigia";

test("metrics distinguish unavailable visits from zero and keep a single summary", async ({ page }) => {
  let requests = 0;
  const current = { visitors: 123, pageviews: 456, visits: 147, bounces: 11, totalTimeSec: 600 };
  const previous = { ...current, visitors: 85 };
  await page.route("**/api/stats/visits", route => {
    if (++requests === 1) return route.fulfill({ status: 503, json: { error: "temporarily unavailable" } });
    return route.fulfill({ json: { configured: true, days: 7, current, previous,
      apps: [{ app: "example", current, previous }] } });
  });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/stats/visits?daily=1", route => route.fulfill({ json: {
    dates: Array.from({ length: 7 }, (_, i) => "2026-01-0" + (i + 1)), timeZone: "UTC",
    apps: [{ app: "example", visits: [0, 1, 0, 2, 0, 0, 57], pageviews: [7, 2, 5, 3, 0, 0, 83] }],
  } }));
  await page.goto("/numeros");
  await page.locator("#visitas .n24-retry").click();
  await expect(page.locator(".chart24 button")).toHaveCount(7);
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(3);
  await expect(page.locator(".secciones24 > button")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.locator(".secciones24 > button").click();
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/numeros");
  await page.locator(".secciones24 > button").click();
  await page.locator(".chart24 button").first().press("Enter");
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(0);
  await page.locator(".choose24 button").last().click();
  await expect(page.locator(".caption24 b")).toContainText("7");
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(1);
  await page.locator(".more24 summary").click();
  await expect(page.locator(".vis-apps")).toContainText("123");
  await expect(page.locator(".pueblo24 .cloud").first()).toHaveCSS("animation-name", "none");
  await page.setViewportSize({ width: 1280, height: 900 });
  await expect(page.locator(".secciones24 > button")).toBeHidden();
  await expect(page.locator(".secciones24 a[aria-current]")).toBeVisible();
  const panels = await page.locator(".split24 > section").evaluateAll(nodes => nodes.map(n => n.getBoundingClientRect().top));
  expect(panels[0]).toBe(panels[1]);
  expect(requests).toBe(2);
});

test("a failed signal history can be retried without sending a signal", async ({ page }) => {
  let unavailable = true;
  await page.route("**/api/senales/estado", route => {
    expect(route.request().method()).toBe("GET");
    if (unavailable) return route.fulfill({ status: 503, json: { error: "temporarily unavailable" } });
    return route.fulfill({ json: { encendidas: false, porque: "SENALES=off", enviadas: [], proxima: {} } });
  });
  await page.goto("/senales");
  const retry = page.locator(".senales24 .n24-retry");
  await expect(retry).toBeVisible();
  unavailable = false;
  await retry.click();
  await expect(page.locator("#senales")).toContainText("SENALES=off");
  // Off: the lanterns stay, dark, and the page says why.
  await expect(page.locator(".pueblo24 .farol").first()).toBeAttached();
  await expect(page.locator(".pueblo24 .farol.encendido")).toHaveCount(0);
  await expect(page.locator(".interruptor24 button")).toHaveCount(0);
});

test("the lanterns are lit while the señales go from here", async ({ page }) => {
  const senal = (n: number) => ({ semana: { apps: 2, ejecuciones: n, versiones: 1, agentes_con_llave: 0, llamadas_de_agentes: 0 } });
  await page.route("**/api/senales/estado", route => route.fulfill({ json: {
    encendidas: true, avisoVisto: true, ultimoEnvio: "2026-01-07T12:00:00Z", proxima: senal(4),
    enviadas: [{ cuando: "2026-01-07T12:00:00Z", senal: senal(9) }, { cuando: "2025-12-31T12:00:00Z", senal: senal(3) }],
  } }));
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/senales");
  await expect(page.locator(".guia24")).toHaveAttribute("href", /\/guide\/senales\/$/);
  await expect(page.locator(".pueblo24 .farol.encendido").first()).toBeAttached();
  await expect(page.locator(".pueblo24 .farol:not(.encendido)")).toHaveCount(0);
  await expect(page.locator(".sub24 a[aria-current]")).toHaveAttribute("href", "/senales");
  await page.locator(".secciones24 > button").click();
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/numeros");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});

test("usage keeps measurement labels on a narrow phone", async ({ page }) => {
  await page.route(/\/api\/uso\?dias=/, route => route.fulfill({ json: {
    encendido: true, dias: 14, pasos: [], acciones: [],
    paginas: [{ ruta: "/", vistas: 20, medidas: 10, msTotal: 4000, cubetas: [10, 0, 0, 0, 0] }],
  } }));
  await page.setViewportSize({ width: 320, height: 840 });
  await page.goto("/uso");
  await expect(page.locator(".met-tabla td[data-label]")).toHaveCount(4);
  await expect(page.locator(".met-tabla td").last()).toHaveText("10");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  // No common path yet: no monarchs, and the page says when they appear.
  await expect(page.locator(".pueblo24 .monarca")).toHaveCount(0);
  await expect(page.locator(".camino24")).not.toContainText("›");
});

test("usage flies one monarch for each page of the longest common path and keeps its range", async ({ page }) => {
  const pedidas: string[] = [];
  await page.route(/\/api\/uso\?dias=/, route => {
    pedidas.push(new URL(route.request().url()).searchParams.get("dias") ?? "");
    return route.fulfill({ json: {
      encendido: true, dias: 14, acciones: [], paginas: [],
      pasos: [{ desde: "", hacia: "/", veces: 9 }, { desde: "/", hacia: "/ruta", veces: 6 }, { desde: "/ruta", hacia: "/universe", veces: 4 }],
    } });
  });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/uso");
  await expect(page.locator(".camino24 .uso-camino li")).toHaveCount(3);
  await expect(page.locator(".pueblo24 .monarca")).toHaveCount(3);
  await expect(page.locator(".sub24 a[aria-current]")).toHaveAttribute("href", "/uso");
  await page.locator(".rango24 .choose24 button").first().click();
  await expect(page.locator(".rango24 .choose24 button").first()).toHaveAttribute("aria-pressed", "true");
  expect(pedidas).toContain("7");
});

test("usage keeps every number inside its card, from a phone to a desk", async ({ page }) => {
  await page.route(/\/api\/uso\?dias=/, route => route.fulfill({ json: {
    encendido: true, dias: 14,
    paginas: [{ ruta: "/", vistas: 12345, medidas: 12000, msTotal: 29000000, cubetas: [2000, 2000, 2000, 3000, 3000] }, { ruta: "/apps/:name/runs/:id", vistas: 260, medidas: 255, msTotal: 600000, cubetas: [100, 80, 40, 25, 10] }],
    pasos: [{ desde: "", hacia: "/", veces: 9000 }, { desde: "/", hacia: "/apps/:name/runs/:id", veces: 6000 }],
    acciones: [{ ruta: "/apps/:name/runs/:id", accion: "ask_agent", veces: 12345 }],
  } }));
  for (const width of [320, 390, 768, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/uso");
    await expect(page.locator(".uso-valor").first()).toBeVisible();
    const fuera = await page.locator(".uso-valor").evaluateAll(celdas => celdas.filter(c => {
      const texto = document.createRange();
      texto.selectNodeContents(c);
      return texto.getBoundingClientRect().right > c.closest("section")!.getBoundingClientRect().right;
    }).length);
    expect(fuera, `numbers outside their card at ${width} px`).toBe(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
  }
});

test("usage never labels old counts with a failed period and retries the selected days", async ({ page }) => {
  let fail = true;
  await page.route(/\/api\/uso\?dias=/, route => {
    const dias = Number(new URL(route.request().url()).searchParams.get("dias"));
    if (dias === 7 && fail) return route.fulfill({ status: 503, json: { error: "period unavailable" } });
    return route.fulfill({ json: { dias, encendido: true, pasos: [], acciones: [],
      paginas: [{ ruta: "/", vistas: dias * 10, medidas: 0, msTotal: 0, cubetas: [0, 0, 0, 0, 0] }] } });
  });
  await page.goto("/uso");
  await expect(page.locator(".guia24")).toHaveAttribute("href", /\/guide\/uso\/$/);
  await expect(page.locator(".uso-valor").first()).toHaveText("140");
  await page.locator(".rango24 button").first().press("Enter");
  const retry = page.locator(".uso24 .n24-retry");
  await expect(retry).toBeVisible();
  await expect(page.locator(".uso-valor")).toHaveCount(0);
  await expect(page.locator(".rango24 button").first()).toHaveAttribute("aria-pressed", "true");
  fail = false;
  await retry.click();
  await expect(page.locator(".uso-valor").first()).toHaveText("70");
  await expect(retry).toHaveCount(0);
});

test("Numbers uses distinct sites for both metrics and keeps each app selectable", async ({ page }) => {
  const stats = { visitors: 8, visits: 15, pageviews: 25, bounces: 0, totalTimeSec: 0 };
  const apps = ["shop", "catalog"];
  await page.route("**/api/stats/visits", route => route.fulfill({ json: {
    configured: true, days: 7, current: stats, previous: stats, apps: apps.map(app => ({ app, current: stats, previous: stats })),
  } }));
  const total = { visits: [0, 0, 0, 0, 0, 0, 15], pageviews: [0, 0, 0, 0, 0, 0, 25] };
  await page.route("**/api/stats/visits?daily=1", route => route.fulfill({ json: {
    dates: Array.from({ length: 7 }, (_, i) => "2026-01-0" + (i + 1)), timeZone: "UTC", total,
    apps: apps.map(app => ({ app, ...total })),
  } }));
  await page.goto("/numeros");
  const value = page.locator(".chart24 strong").last();
  await expect(value).toHaveText("15");
  await expect(page.locator(".bar24")).toHaveCount(2);
  await expect(page.locator(".compare24 > small")).toHaveCount(2);
  await page.locator(".choose24 button").last().click();
  await expect(value).toHaveText("25");
  await page.locator(".bar24").last().click();
  await expect(page.locator(".week24 select")).toHaveValue("catalog");
  await expect(value).toHaveText("25");
});
