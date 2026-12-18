import { test, expect } from "./vigia";

test("mobile problem navigation keeps the selected row and app filter", async ({ page }) => {
  const now = new Date().toISOString();
  const first = { id: 41, level: "ERROR", app: "example", message: "notification email failed",
    detail: "SMTP timeout", count: 3, component: "mail", attrs: "", firstAt: now, lastAt: now };
  await page.route(/\/api\/problems\?/, route => route.fulfill({ json: {
    open: 2, openForHours: 24, problems: [first, { ...first, id: 42, level: "WARN", message: "Delivery delayed" }],
  } }));
  await page.setViewportSize({ width: 390, height: 850 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/problems?app=example");
  await expect(page.locator(".problema-cuenta").nth(2)).toContainText(await page.evaluate(() => navigator.language.startsWith("es")) ? "Advertencias" : "Warnings");
  const row = page.locator(".problema-fila").nth(1);
  await row.press("Enter");
  await expect(page.locator("#problema-elegido")).toBeFocused();
  await expect(page.locator("#problema-nombre")).toHaveText("Delivery delayed");
  await expect(page.locator(".plaza-aviso")).toHaveCSS("animation-name", "none");
  await page.locator(".plaza-volver").click();
  await expect(row).toBeFocused();
  await page.locator(".problema-cuenta").last().click();
  await page.locator(".card.empty button").click();
  await expect(row).toHaveAttribute("aria-current", "true");
  await expect(page).toHaveURL(/app=example/);
  for (const width of [320, 760, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
  }
});
