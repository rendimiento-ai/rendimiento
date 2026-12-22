import { test, expect } from "./vigia";

// Each page has one place: the menu, the sections under the title and the search agree on it. On a phone nothing goes
// past the side, and an app's tabs start with their own content, not with the notice about its branch.
test("each group of the menu lists only its own pages, and Security is in La Plaza", async ({ page, problemas }) => {
  await page.goto("/seguridad");
  const menu = page.locator("header.topbar .topbar-secciones");
  await expect(menu.locator(".en24")).toHaveAttribute("aria-controls", "opciones-plaza");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/seguridad");
  // Every page a group lists lights that same group when it opens.
  const grupos = await menu.locator(".grupo24").evaluateAll((todos) => todos.map((g) => ({
    id: g.querySelector("button")!.getAttribute("aria-controls")!,
    a: [...g.querySelectorAll("a")].map((x) => x.getAttribute("href")!),
  })));
  expect(grupos.length).toBeGreaterThan(2);
  for (const g of grupos) for (const a of g.a) {
    await page.goto(a);
    await expect(menu.locator("button.en24"), a).toHaveAttribute("aria-controls", g.id);
  }
  expect(problemas).toEqual([]);
});

test("on a phone no page goes past the side, and the branch's notice is one line outside Today", async ({ page, problemas }) => {
  const r = await page.request.get("/api/apps");
  const app = ((await r.json()) as { name: string }[])[0]?.name;
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  await page.route("**/api/apps/*/proteccion", (x) => x.fulfill({ json: {
    estado: "falta", regla: false, git: `http://127.0.0.1/git/${app}`,
    proteccion: { pull: false, check: false, noForzar: false, noBorrar: false, revisada: new Date().toISOString() },
  } }));
  await page.setViewportSize({ width: 390, height: 844 });
  for (const url of ["/", "/uso", "/problems", "/registro", "/bitacora", "/seguridad", "/members", "/accesos/permisos", "", "/runs", "/caminos", "/settings"].map((u, i) => (i < 8 ? u : `/apps/${app}${u}`))) {
    await page.goto(url);
    await expect(page.locator("main h1").first(), url).toBeVisible();
    await expect(page.locator("main .esqueleto"), url).toHaveCount(0);
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth), { message: url }).toBeLessThanOrEqual(390);
  }
  const aviso = page.locator(".proteccion-aviso");
  await expect(aviso.locator("summary")).toBeVisible();
  await expect(aviso.locator(".proteccion-puntos")).toBeHidden();
  await aviso.locator("summary").click();
  await expect(aviso.locator(".proteccion-puntos")).toBeVisible();
  await page.goto(`/apps/${app}`);
  await expect(aviso.locator(".proteccion-puntos")).toBeVisible();
  expect(problemas).toEqual([]);
});
