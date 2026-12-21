import { test, expect } from "./vigia";

// Categories (Ruta 277), on a phone: over Encargos and over the index of the Ruta, a row of chips keeps only one
// category's; an open encargo's category is changed right on its card, and an entry's in its form. An encargo made
// without one waits for the estimator, which never runs here, so it shows «No category».

test("encargos and the Ruta by category", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  const p = info.project.name;
  const nuevo = async (path: string, body: object) => {
    const r = await page.request.post(path, { data: body });
    expect(r.status(), `${path} ${await r.text()}`).toBe(201);
    return (await r.json()) as { id: number; categoria: string };
  };
  const secreto = await nuevo("/api/encargos", { title: `Quitar un secreto del registro (${p})`, body: "", categoria: "seguridad" });
  const libro = await nuevo("/api/encargos", { title: `Explicar las categorías en el libro (${p})`, body: "" });
  expect(libro.categoria).toBe("");

  await test.step("Encargos: the chips, and a category changed on its card", async () => {
    await page.goto("/ruta?tab=encargos");
    const filtro = page.getByRole("group", { name: es ? "Por categoría" : "By category" });
    const seguridad = filtro.getByRole("button", { name: es ? /^Seguridad/ : /^Security/ });
    await seguridad.click();
    await expect(seguridad).toHaveAttribute("aria-pressed", "true");
    await expect(page.locator(`#encargo-${secreto.id}`)).toBeVisible();
    await expect(page.locator(`#encargo-${libro.id}`)).toHaveCount(0);
    await filtro.getByRole("button", { name: es ? /^Todos/ : /^All/ }).click();

    const card = page.locator(`#encargo-${libro.id}`);
    const elegir = card.getByLabel(es ? `Categoría del encargo ${libro.id}` : `Category of encargo ${libro.id}`);
    await expect(elegir).toHaveValue("");
    const cambio = page.waitForResponse((r) => r.url().endsWith(`/api/encargos/${libro.id}/categoria`) && r.request().method() === "POST");
    await elegir.selectOption("libro");
    expect((await cambio).status()).toBe(200);
    await filtro.getByRole("button", { name: es ? /^Libro y documentación/ : /^Book and docs/ }).click();
    await expect(card).toBeVisible();
    await expect(card.getByLabel(es ? `Categoría del encargo ${libro.id}` : `Category of encargo ${libro.id}`)).toHaveValue("libro");
    await expect(page.locator(`#encargo-${secreto.id}`)).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  });

  await test.step("The Ruta: from its tags, the chips and the form", async () => {
    const pantalla = await nuevo("/api/ruta", { kind: "nota", title: `La pantalla de categorías (${p})`, body: "", tags: ["cotija"], done: false });
    expect(pantalla.categoria).toBe("interfaz");
    const otra = await nuevo("/api/ruta", { kind: "nota", title: `Una nota sin tema (${p})`, body: "", tags: [], done: false });
    await page.goto("/ruta?tab=ruta");
    const filtro = page.getByRole("group", { name: es ? "Por categoría" : "By category" });
    await filtro.getByRole("button", { name: es ? /^Interfaz y experiencia/ : /^Interface and experience/ }).click();
    await expect(page).toHaveURL(/categoria=interfaz/);
    await expect(page.getByRole("button", { name: new RegExp(`La pantalla de categorías \\(${p}\\)`) })).toBeVisible();
    await expect(page.getByRole("button", { name: new RegExp(`Una nota sin tema \\(${p}\\)`) })).toHaveCount(0);
    await filtro.getByRole("button", { name: es ? /^Sin categoría/ : /^No category/ }).click();
    await page.getByRole("button", { name: new RegExp(`Una nota sin tema \\(${p}\\)`) }).click();
    await page.getByRole("button", { name: es ? "Editar" : "Edit" }).first().click();
    await page.getByLabel(es ? "Categoría" : "Category", { exact: true }).selectOption("libro");
    await page.getByRole("button", { name: es ? "Guardar" : "Save" }).click();
    await expect.poll(async () => ((await (await page.request.get(`/api/ruta?categoria=libro`)).json()) as { id: number }[]).map((e) => e.id)).toContain(otra.id);
  });
  expect(problemas).toEqual([]);
});
