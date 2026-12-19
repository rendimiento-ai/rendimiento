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
  // Off: the town hangs no flags, and the page says why.
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(0);
  await expect(page.locator(".interruptor24 button")).toHaveCount(0);
});

test("the señales sent from here hang one flag each in the town", async ({ page }) => {
  const senal = (n: number) => ({ semana: { apps: 2, ejecuciones: n, versiones: 1, agentes_con_llave: 0, llamadas_de_agentes: 0 } });
  await page.route("**/api/senales/estado", route => route.fulfill({ json: {
    encendidas: true, avisoVisto: true, ultimoEnvio: "2026-01-07T12:00:00Z", proxima: senal(4),
    enviadas: [{ cuando: "2026-01-07T12:00:00Z", senal: senal(9) }, { cuando: "2025-12-31T12:00:00Z", senal: senal(3) }],
  } }));
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/senales");
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(2);
  await expect(page.locator(".enviadas24 .caption24 .flag")).toHaveCount(2);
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
  // No common path yet: no flags, and the page says when they appear.
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(0);
  await expect(page.locator(".camino24")).not.toContainText("›");
});

test("usage hangs one flag for each page of the longest common path and keeps its range", async ({ page }) => {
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
  await expect(page.locator(".pueblo24 .flag")).toHaveCount(3);
  await expect(page.locator(".sub24 a[aria-current]")).toHaveAttribute("href", "/uso");
  await page.locator(".rango24 .choose24 button").first().click();
  await expect(page.locator(".rango24 .choose24 button").first()).toHaveAttribute("aria-pressed", "true");
  expect(pedidas).toContain("7");
});
