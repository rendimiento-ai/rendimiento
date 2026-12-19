import { readdirSync } from "node:fs";
import type { Page } from "@playwright/test";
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

/** A repository's button in the list, by its name. */
const repositorio = (page: Page, nombre: string) =>
  page.locator("button.repo24", { has: page.locator("b", { hasText: new RegExp(`^${nombre}$`) }) });

for (const ejemplo of ejemplos) {
  test(`New app: ${ejemplo}`, async ({ page, problemas }, info) => {
    test.skip(info.project.name === "es" && ejemplo !== enEspanol, "walked in English; in Spanish only the simple one");
    // Each language makes its own app: names are unique.
    const nombre = `${ejemplo}-${info.project.name}`;
    await page.goto("/new");
    await repositorio(page, ejemplo).click();
    const detalle = page.locator("main .paso24");
    await expect(detalle.locator("code", { hasText: "rendimiento.yaml" }).first(), "the repo's rendimiento.yaml is used").toBeVisible();
    await detalle.locator("label.field input").first().fill(nombre);
    await detalle.locator("button.primary[type=submit]").click();
    await expect(detalle, "the review says the name it will have").toContainText(nombre);
    await detalle.locator(".botones24 button.primary").last().click();
    await expect(detalle.locator("h2")).toContainText(nombre);
    await detalle.locator(`a.btn.primary[href="/apps/${nombre}"]`).click();
    await expect(page).toHaveURL(new RegExp(`/apps/${nombre}$`));
    await expect(page.locator("main h1").first()).toContainText(nombre);
    // Every tab of the app's page.
    const pestanas = await page.locator(`main a[href^="/apps/${nombre}/"]`).evaluateAll((as) =>
      [...new Set(as.map((a) => a.getAttribute("href") ?? ""))].filter((h) => !h.includes("/runs/")),
    );
    for (const href of pestanas) {
      await test.step(href, async () => {
        // As a person would, without loading the whole page again (twenty
        // examples took five minutes). A link only the first tab has is
        // opened by its address, and so is the open tab's own: it turns
        // into the section last seen in it.
        const enlace = page.locator(`main a[href="${href}"]:not(.app-pestana.on):visible`).first();
        if (await enlace.count()) await enlace.click();
        else await page.goto(href);
        await expect(page).toHaveURL(new RegExp(`${href.replace(/[?.]/g, "\\$&")}$`));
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
  await repositorio(page, "tienda-node").click();
  const detalle = page.locator("main .paso24");
  await expect(detalle.locator("label.field input").first()).toHaveValue("tienda-node");
  await expect(detalle.locator("button.primary[type=submit]")).toBeEnabled();
  await expect(page.locator(".hallado24")).toContainText("node");
  expect(problemas).toEqual([]);
});

// A repository on a Forgejo of one's own (Ruta 112): hack/interfaz connects a
// fake Forgejo with ana/tienda-forgejo, a Node app without rendimiento.yaml.
// The wizard lists it beside GitHub's, proposes its rendimiento.yaml, and
// creating the app opens the pull request on that Forgejo.
test("New app: a repository on a Forgejo", async ({ page, problemas }, info) => {
  const nombre = `tienda-forgejo-${info.project.name}`;
  await page.goto("/new");
  await repositorio(page, "ana/tienda-forgejo").click();
  const detalle = page.locator("main .paso24");
  await expect(page.locator(".hallado24")).toContainText("node");
  await detalle.locator("label.field input").first().fill(nombre);
  await detalle.locator("button.primary[type=submit]").click();
  await expect(detalle.locator(".forja-nota"), "what changes with a Forgejo").toBeVisible();
  await detalle.locator(".botones24 button.primary").last().click();
  await expect(detalle.locator("h2")).toContainText(nombre);
  await expect(detalle.locator("a.btn[href*='/ana/tienda-forgejo/pulls/']"), "the pull request on the Forgejo").toBeVisible();
  expect(problemas).toEqual([]);
});

// The page full, with example data: the four steps, going back without
// losing what was typed, the names it refuses, the first run followed to its
// end, and nothing past its card at any width. Nothing is created.
test("New app: four steps, back and forth, at every width", async ({ page, problemas }) => {
  const hace = (h: number) => new Date(Date.now() - h * 3600_000).toISOString();
  const repos = ["jardin-web", "mercado-api", "un-repositorio-con-un-nombre-bastante-largo-para-un-telefono"].map((name, i) => (
    { id: i + 1, name, full_name: `ana/${name}`, default_branch: "main", private: i === 1, pushed_at: hace(i * 30 + 2) }));
  const servicio = { name: "web", path: ".", language: "node", port: 3000, size: "medium", replicas: 1, domain: "jardin-web.example.com", health: { path: "/salud" }, needs: ["postgres"], env: { MODO: "produccion" } };
  let leidos = 0, estado = "running", pedido: { name: string; spec: { services: { port: number; replicas: number }[] } } | undefined;
  await page.route("**/api/installations", (r) => r.fulfill({ json: { installations: [{ id: 1, account: { login: "ana" } }], connectable: [], installURL: "https://github.example.com/apps/x", github: true } }));
  await page.route("**/api/installations/1/repos", (r) => r.fulfill({ json: repos }));
  await page.route("**/api/forjas", (r) => r.fulfill({ json: { gitlab: [], bitbucket: [], forgejo: [] } }));
  await page.route("**/api/zones", (r) => r.fulfill({ json: ["example.com"] }));
  await page.route("**/api/namespaces/*/migration", (r) => r.fulfill({ json: { migration: null } }));
  await page.route("**/api/propose", (r) => {
    leidos++;
    return r.fulfill({ json: { repo: "ana/jardin-web", defaultBranch: "main", existing: false, railpack: true, suggestedName: "jardin-web", files: { Dockerfile: "FROM node:22\n" },
      detected: [{ path: ".", language: "node", framework: "Vite", version: "22", port: 3000, dockerfile: false, reasons: ["package.json"] }], spec: { services: [servicio] } } });
  });
  const corrida = () => ({ id: 7, appId: 1, sha: "0".repeat(40), branch: "rendimiento", event: "push", deploy: false, status: estado, message: "x", createdAt: hace(0) });
  await page.route("**/api/apps", (r) => {
    if (r.request().method() !== "POST") return r.continue();
    pedido = r.request().postDataJSON();
    return r.fulfill({ status: 201, json: { app: { id: 1, name: pedido!.name, repo: "ana/jardin-web", forja: "github", defaultBranch: "main", spec: { services: [servicio] }, status: {} }, pr: { number: 12, html_url: "https://github.example.com/ana/jardin-web/pull/12" } } });
  });
  await page.route("**/api/apps/*/runs", (r) => r.fulfill({ json: [corrida()] }));
  // At every width: the page has no sideways scroll and each thing is inside its card.
  const cabe = async (paso: string) => {
    for (const ancho of [320, 390, 768, 1024, 1280]) {
      await page.setViewportSize({ width: ancho, height: 900 });
      const fuera = await page.evaluate(() => [
        ...(document.documentElement.scrollWidth > innerWidth ? [`page ${document.documentElement.scrollWidth}`] : []),
        ...[...document.querySelectorAll(".nueva24 .panel24")].flatMap((c) => {
          const d = c.getBoundingClientRect();
          return [...c.querySelectorAll("*")].filter((e) => !e.closest("pre, svg") && e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().right > d.right + 1).map((e) => `${e.tagName}.${e.className}`);
        }),
      ]);
      expect(fuera, `${paso} at ${ancho}px`).toEqual([]);
    }
  };
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/new");
  const actual = page.locator(".camino4 li[aria-current=step]");
  const detalle = page.locator(".paso24");
  const planta = () => page.locator(".vivero24 svg").evaluate((e) => e.getBoundingClientRect().height);
  await expect(page.locator(".pueblo24")).toBeVisible();
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/new");
  await expect(actual).toContainText("1");
  await expect(page.locator(".camino4 button"), "no step to jump to yet").toHaveCount(0);
  await expect(page.locator("button.repo24")).toHaveCount(3);
  await page.locator(".filtros-nueva24 input").fill("jardin");
  await expect(page.locator("button.repo24")).toHaveCount(1);
  await page.locator(".filtros-nueva24 input").fill("");
  await cabe("step 1");
  const alturas = [await planta()];

  await repositorio(page, "jardin-web").click();
  await expect(actual).toContainText("2");
  await expect(detalle.locator("h2"), "the new step's title has the focus").toBeFocused();
  const nombre = detalle.locator("label.field input").first();
  await nombre.fill("Mi App");
  await expect(nombre).toHaveAttribute("aria-invalid", "true");
  await expect(detalle.locator("button[type=submit]")).toBeDisabled();
  await nombre.fill("mi-app");
  await detalle.locator("input[type=number]").fill("8080");
  await detalle.locator(".par24 select").first().selectOption("2");
  await detalle.locator(".mas-nueva24 > summary").click();
  const entorno = detalle.locator("textarea");
  await entorno.fill("MODO=pruebas\nSIN_TERMINAR");
  await cabe("step 2");
  alturas.push(await planta());

  // Back to the list, and to the form by the same repository: not read again, nothing lost.
  await page.locator(".camino4 button").first().click();
  await expect(actual).toContainText("1");
  await repositorio(page, "jardin-web").click();
  await expect(nombre).toHaveValue("mi-app");
  await expect(entorno).toHaveValue("MODO=pruebas\nSIN_TERMINAR");
  expect(leidos).toBe(1);

  await detalle.locator("button[type=submit]").click();
  await expect(actual).toContainText("3");
  await expect(detalle).toContainText("mi-app");
  await expect(detalle.locator(".cifras-nueva24 strong")).toHaveText(["8080", "2", /./]);
  await expect(detalle).toContainText("/salud");
  await cabe("step 3");
  alturas.push(await planta());
  await detalle.locator(".botones24 button:visible").first().click(); // what was not created yet can still be edited
  await expect(nombre).toHaveValue("mi-app");
  await detalle.locator("button[type=submit]").click();
  expect(pedido, "nothing is created before its button").toBeUndefined();
  await detalle.locator(".botones24 button.primary").last().click();

  await expect(actual).toContainText("4");
  expect(pedido!.name).toBe("mi-app");
  expect(pedido!.spec.services[0]).toMatchObject({ port: 8080, replicas: 2 });
  await expect(page.locator(".camino4 button"), "the app exists: its settings are on its page").toHaveCount(0);
  await expect(detalle.locator(".arranque24 .badge.warn")).toBeVisible();
  await expect(detalle.locator(".arranque24 a")).toHaveAttribute("href", "/apps/mi-app/runs/7");
  estado = "succeeded";
  await expect(detalle.locator(".arranque24 .badge.ok"), "the run is followed to its end").toBeVisible({ timeout: 15_000 });
  await cabe("step 4");
  alturas.push(await planta());
  expect([...alturas].sort((a, b) => a - b), "the plant grows with each step").toEqual(alturas);
  expect(new Set(alturas).size).toBe(4);

  await detalle.locator(".botones24 button").last().click();
  await expect(actual).toContainText("1");
  await expect(page.locator(".repo24[aria-current]")).toHaveCount(0);
  expect(problemas).toEqual([]);
});

// Only an administrator creates apps: for the rest the page says why, and offers no repository.
test("New app: without permission it says so", async ({ page }) => {
  await page.route("**/api/installations", (r) => r.fulfill({ status: 403, json: { error: "only administrators create apps" } }));
  await page.route("**/api/forjas", (r) => r.fulfill({ status: 403, json: { error: "only administrators" } }));
  await page.goto("/new");
  await expect(page.locator(".paso24 .alert")).toContainText("only administrators create apps");
  await expect(page.locator("button.repo24")).toHaveCount(0);
  await expect(page.locator(".camino4 button")).toHaveCount(0);
});
