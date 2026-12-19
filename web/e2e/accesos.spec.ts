import { test, expect } from "./vigia";

test("missing members never expose another account's role, and setup removal can be cancelled", async ({ page }) => {
  const members = ["ana", "luis"].map(login => ({ login, role: "admin", addedBy: "ana", createdAt: new Date().toISOString() }));
  const changes: string[] = [];
  await page.route("**/api/members", route => route.fulfill({ json: members }));
  await page.route("**/api/members/*", route => {
    changes.push(route.request().method());
    return route.fulfill({ status: 403 });
  });
  await page.route("**/api/me/identities", route => route.fulfill({ json: { login: "ana", github: true, gitlab: [], identities: [] } }));
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/members?persona=missing");
  await expect(page.locator(".acceso-miembros [role=status]")).toBeVisible();
  await expect(page.locator(".acceso-miembros [role=radio]")).toHaveCount(0);
  await page.locator(".acceso-miembros .ld-item").filter({ hasText: "@luis" }).press("Enter");
  await expect(page.locator(".acceso-miembros h2")).toContainText("@luis");
  await page.goto("/cuentas");
  await page.locator('.acceso-saltos a[href="#factor"]').press("Enter");
  await expect(page).toHaveURL(/#factor$/);
  await expect(page.locator("#factor")).toBeInViewport();
  await page.goto("/instalacion");
  await expect(page.locator(".acceso-llave")).toHaveCSS("animation-name", "none");
  let prompt = "";
  page.once("dialog", async dialog => { prompt = dialog.message(); await dialog.dismiss(); });
  await page.locator(".setup-admins li").filter({ hasText: "luis" }).getByRole("button").click();
  expect(prompt).toContain("luis");
  expect(changes).toEqual([]);
});
