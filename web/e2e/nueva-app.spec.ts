import { readdirSync } from "node:fs";
import { test, expect } from "./vigia";

// "New app" with every example of internal/spec/ejemplos: the fake GitHub
// (hack/interfaz) serves each as a repository carrying it as its
// rendimiento.yaml. The wizard shows it, creates the app, and the app's
// page opens. A new kind of app gets its example there, and is walked
// here without a new test.
const ejemplos = readdirSync(new URL("../../internal/spec/ejemplos/", import.meta.url))
  .filter((f) => f.endsWith(".yaml"))
  .map((f) => f.replace(/\.yaml$/, ""));

// In Spanish one example is walked: what differs by language is the text,
// and every phrase is checked by npm run typecheck (check-i18n) and
// TestCatalog; each example is walked in English, and tested by the Go
// layers (each takes every example).
const enEspanol = "sencilla";

for (const ejemplo of ejemplos) {
  test(`New app: ${ejemplo}`, async ({ page, problemas }, info) => {
    test.skip(info.project.name === "es" && ejemplo !== enEspanol, "walked in English; in Spanish only the simple one");
    // Each language makes its own app: names are unique.
    const nombre = `${ejemplo}-${info.project.name}`;
    await page.goto("/new");
    await page.locator("button.ld-item", { has: page.locator(".ld-nombre", { hasText: new RegExp(`^${ejemplo}$`) }) }).click();
    const detalle = page.locator("main.ld-detalle");
    await expect(detalle.locator("code", { hasText: "rendimiento.yaml" }).first(), "the repo's rendimiento.yaml is used").toBeVisible();
    await detalle.locator("label.field input").first().fill(nombre);
    await detalle.locator("button.primary.big").click();
    await expect(detalle.locator("h2.ld-titulo")).toContainText(nombre);
    await detalle.locator(`a.btn.primary[href="/apps/${nombre}"]`).click();
    await expect(page).toHaveURL(new RegExp(`/apps/${nombre}$`));
    await expect(page.locator("main h1").first()).toContainText(nombre);
    // Every tab of the app's page.
    const pestanas = await page.locator(`main a[href^="/apps/${nombre}/"]`).evaluateAll((as) =>
      [...new Set(as.map((a) => a.getAttribute("href") ?? ""))].filter((h) => !h.includes("/runs/")),
    );
    for (const href of pestanas) {
      await test.step(href, async () => {
        await page.goto(href);
        await expect(page.locator("main h1").first()).toContainText(nombre);
      });
    }
    expect(problemas).toEqual([]);
  });
}

// A repository without a rendimiento.yaml: the wizard proposes one (and
// would open a pull request with it; the fake GitHub does not take one).
test("New app: a repo without rendimiento.yaml gets a proposal", async ({ page, problemas }) => {
  await page.goto("/new");
  await page.locator("button.ld-item", { has: page.locator(".ld-nombre", { hasText: /^tienda-node$/ }) }).click();
  const detalle = page.locator("main.ld-detalle");
  await expect(detalle.locator("label.field input").first()).toHaveValue("tienda-node");
  await expect(detalle.locator("button.primary.big")).toBeEnabled();
  await expect(detalle).toContainText("node");
  expect(problemas).toEqual([]);
});

// A repository on a Forgejo of one's own (Ruta 112): hack/interfaz connects a
// fake Forgejo with ana/tienda-forgejo, a Node app without rendimiento.yaml.
// The wizard lists it beside GitHub's, proposes its rendimiento.yaml, and
// creating the app opens the pull request on that Forgejo.
test("New app: a repository on a Forgejo", async ({ page, problemas }, info) => {
  const nombre = `tienda-forgejo-${info.project.name}`;
  await page.goto("/new");
  await page.locator("button.ld-item", { has: page.locator(".ld-nombre", { hasText: /^ana\/tienda-forgejo$/ }) }).click();
  const detalle = page.locator("main.ld-detalle");
  await expect(detalle.locator(".forja-nota"), "what changes with a Forgejo").toBeVisible();
  await expect(detalle).toContainText("node");
  await detalle.locator("label.field input").first().fill(nombre);
  await detalle.locator("button.primary.big").click();
  await expect(detalle.locator("h2.ld-titulo")).toContainText(nombre);
  await expect(detalle.locator("a.btn[href*='/ana/tienda-forgejo/pulls/']"), "the pull request on the Forgejo").toBeVisible();
  expect(problemas).toEqual([]);
});
