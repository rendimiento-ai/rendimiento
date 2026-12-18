import { test, expect } from "./vigia";

// The Log page: the lines the test server wrote (hack/interfaz logs that
// it is listening, with its address), newest first; a line opens to its
// attributes, and the filters narrow the list.
test("the log shows the platform's lines, and its filters work", async ({ page }, info) => {
  const es = info.project.name === "es";
  // Reached from the Problems page.
  await page.goto("/problems");
  await page.locator("a.registro-enlace").click();
  await expect(page).toHaveURL(/\/registro$/);
  await expect(page.locator("main h1").first()).toHaveText(es ? "Registro" : "Log");

  const tabla = page.locator("table.registro-tabla");
  await expect(tabla.locator("tr.registro-fila").first()).toBeVisible();

  // By now the test server has written hundreds of lines, and the page shows
  // the newest hundred: the search finds the first one it wrote.
  const buscar = page.getByRole("searchbox", { name: es ? "Buscar en los mensajes" : "Search the messages" });
  await buscar.fill("nothing-logs-this-zzz");
  await expect(page.locator(".card.empty")).toBeVisible();
  await buscar.fill("is listening");
  const linea = tabla.locator("tr.registro-fila", { hasText: "is listening" }).first();
  await expect(linea).toBeVisible();
  await expect(linea).toContainText("interfaz");

  // It opens to its attributes.
  await linea.locator("button.registro-abrir").click();
  await expect(page.locator(".registro-attrs").first()).toContainText("addr");

  // Errors only: the INFO line is gone.
  await page.getByLabel(es ? "Nivel" : "Level").selectOption("ERROR");
  await expect(tabla.locator("tr.registro-fila", { hasText: "is listening" })).toHaveCount(0);
  await page.getByLabel(es ? "Nivel" : "Level").selectOption("");
  await expect(linea).toBeVisible();
});

// Check the same route at phone and desktop widths with deterministic log lines.
test("Cotija keeps details, run links and reset available on narrow screens", async ({ page }, info) => {
  const es = info.project.name === "es";
  const message = "request failed";
  await page.route("**/api/registro?*", route => {
    const q = new URL(route.request().url()).searchParams;
    return route.fulfill({ json: { lines: q.has("q") ? [] : [{
      id: 91, process: "api", level: "WARN", at: new Date().toISOString(), app: "example",
      msg: message, run: 123, attrs: { status: 503, route: "/api/" + "a".repeat(120) },
    }] } });
  });
  await page.setViewportSize({ width: 360, height: 800 });
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: "dark" });
  await page.goto("/registro");
  const line = page.getByRole("button", { name: message });
  await line.press("Enter");
  await expect(page.locator(".registro-attrs a")).toHaveAttribute("href", "/apps/example/runs/123");
  await expect(page.locator(".registro-attrs")).toContainText("503");
  await expect(page.locator(".registro-hoja")).toHaveCSS("animation-name", "none");
  for (const width of [320, 768, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await expect(line).toBeVisible();
  }
  await page.getByRole("searchbox", { name: es ? "Buscar en los mensajes" : "Search the messages" }).fill("absent");
  await expect(page.locator(".card.empty")).toBeVisible();
  await page.getByRole("button", { name: es ? "Limpiar filtros" : "Clear filters" }).click();
  await expect(line).toBeVisible();
});
