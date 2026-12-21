import { test, expect } from "./vigia";

test("a partial inbox cannot claim that nothing is waiting", async ({ page }) => {
  await page.route("**/api/bandeja", route => route.fulfill({ json: { items: [], topes: [], partial: true } }));
  await page.goto("/integrar");
  await expect(page.locator(".bandeja-cuenta")).toHaveText("0");
  await expect(page.locator(".bandeja > p.small:not(.pueblo-vivo)")).toBeVisible();
  await expect(page.locator(".bandeja-vacia")).toHaveCount(0);
});

test("an older audit query cannot replace the current rows", async ({ page }) => {
  let release = () => {};
  const blocked = new Promise<void>(resolve => { release = resolve; });
  await page.route(/\/api\/bitacora(\?|$)/, async route => {
    const who = new URL(route.request().url()).searchParams.get("quien") || "ana";
    if (who === "slow") await blocked;
    await route.fulfill({ json: [{ id: 1, quien: who, quienTipo: "agente", por: "mcp", resultado: "ok",
      accion: "cargo_tomar", sobre: { app: "example" }, cuando: new Date().toISOString() }] });
  });
  await page.setViewportSize({ width: 320, height: 820 });
  await page.goto("/bitacora");
  const rows = page.locator(".historia-plaza24");
  await expect(rows).toContainText("ana");
  const actor = page.locator(".plaza-filtros-audit input").first();
  const slow = page.waitForRequest(/bitacora\?quien=slow/);
  await actor.fill("slow");
  await slow;
  await expect(page.locator(".plaza-filtros-audit button").last()).toBeDisabled();
  await actor.fill("newest");
  await expect(rows).toContainText("newest");
  const finished = page.waitForResponse(/bitacora\?quien=slow/);
  release();
  await (await finished).finished();
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(rows).toContainText("newest");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await page.locator(".plaza-filtros-audit button").first().click();
  await expect(rows).toContainText("ana");
});
