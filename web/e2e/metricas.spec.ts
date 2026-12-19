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
  await page.goto("/numeros");
  await page.locator("#visitas button").click();
  await expect(page.locator(".vis-apps")).toContainText("123");
  await expect(page.locator(".met-papel")).toHaveCSS("animation-name", "none");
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
  const retry = page.locator(".metricas-nav ~ button").first();
  await expect(retry).toBeVisible();
  unavailable = false;
  await retry.click();
  await expect(page.locator("#senales")).toContainText("SENALES=off");
  await expect(page.locator(".met-luz")).toHaveCount(0);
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
});
