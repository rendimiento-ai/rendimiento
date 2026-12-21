import { test, expect } from "./vigia";
import { cola, encargos, llenarRuta } from "./ruta-lleno";

// La Ruta in Cotija v24, with work going on (ruta-lleno.ts): what waits for the person, the board and its filters, an
// encargo's own page (the old links open it too), the notebook, and nothing wider than the screen from a phone to a desk.
test("the Ruta in Cotija v24: the board, an encargo's page and its actions", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarRuta(page);
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/ruta");
  await expect(page.locator(".pueblo24 .monarca")).toHaveCount(3);
  await expect(page.locator(".hero24 p")).toHaveText(es ? "3 cosas esperan su palabra; los agentes tienen 2 encargos." : "3 things wait for your word; agents have 2 encargos.");
  await expect(page.locator("header.topbar a[href='/ruta']")).toHaveClass(/en24/);
  // A delivery to review opens its page.
  await page.getByRole("link", { name: es ? "Revisar el encargo n.º 118" : "Review encargo #118" }).click();
  await expect(page).toHaveURL(/tab=encargos&encargo=118$/);
  await expect(page.getByRole("heading", { name: encargos[0].title })).toBeVisible();
  const avances = page.getByRole("list", { name: "Avances" }).getByRole("listitem");
  await expect(avances).toHaveCount(6);
  await expect(avances.first()).toContainText(es ? "Codex · entregado" : "Codex · delivered");
  await page.getByRole("button", { name: es ? "Ver uno más" : "See one more" }).click();
  await expect(avances).toHaveCount(7);
  const evidencia = page.getByRole("region", { name: es ? "Evidencia" : "Evidence" });
  await expect(evidencia.getByRole("link", { name: /452/ })).toHaveAttribute("href", "https://github.com/ejemplo/tienda/pull/452");
  await expect(evidencia.getByRole("link", { name: /2835/ })).toHaveAttribute("href", "/apps/tienda/runs/2835");
  await expect(evidencia).toContainText(es ? "Entra limpio en main" : "Goes into main cleanly");
  await expect(page.getByText("¿También sirve para las copias de vista previa?")).toBeVisible();
  let revisado: unknown;
  await page.route("**/api/encargos/118/review", (r) => { revisado = r.request().postDataJSON(); return r.fulfill({ json: encargos[0] }); });
  await page.getByRole("button", { name: es ? "Devolver" : "Send back", exact: true }).click();
  await page.locator(".et-confirma textarea").fill("Falta la prueba");
  await page.locator(".et-confirma .principal").click();
  await expect.poll(() => revisado).toMatchObject({ comment: "Falta la prueba" });

  // The board: a column for each state, and the search, the app and the agent.
  await page.getByRole("link", { name: "Encargos", exact: true }).last().click();
  const tablero = page.locator(".tablero-ruta24");
  const columna = (n: string) => tablero.getByRole("region", { name: n });
  await expect(columna(es ? "Por revisar" : "To review").locator("article")).toHaveCount(1);
  await expect(columna(es ? "Con agentes" : "With agents").locator("article")).toHaveCount(2);
  await expect(columna(es ? "Por tomar" : "To take").locator("article")).toHaveCount(2);
  const busca = page.getByRole("searchbox", { name: es ? "Buscar en los encargos" : "Search the encargos" });
  for (const [q, n] of [["#183", 1], ["2842", 1], ["ensayo", 1], ["nada así", 0]] as const) {
    await busca.fill(q);
    await expect(tablero.locator("article"), q).toHaveCount(n);
  }
  await page.getByRole("button", { name: es ? "Quitar los filtros" : "Clear the filters" }).click();
  await page.getByRole("combobox", { name: es ? "Agente" : "Agent", exact: true }).selectOption("Codex");
  await expect(tablero.locator("article")).toHaveCount(2);

  // The links of before open its page, and Back leaves it.
  await page.goto("/ruta?tab=encargos#encargo-182");
  await expect(page).toHaveURL(/encargo=182$/);
  await expect(page.getByRole("heading", { name: encargos[1].title })).toBeVisible();
  expect(problemas).toEqual([]);
});

test("an encargo chosen on the board goes to the coding agent", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarRuta(page);
  await page.route("**/api/encargos/cola?*", (r) => r.fulfill({ json: { ...cola, next: [] } }));
  let mandado: unknown;
  await page.route("**/api/encargos/do", (r) => { mandado = r.request().postDataJSON(); return r.fulfill({ json: { sent: 1 } }); });
  await page.goto("/ruta?tab=encargos");
  await page.getByRole("checkbox", { name: es ? "Escoger el encargo n.º 184" : "Choose encargo 184" }).check();
  await page.locator(".barra-mandar .barra-enviar").click();
  await expect.poll(() => mandado).toMatchObject({ ids: [184] });
  expect(problemas).toEqual([]);
});

test("the notebook: its sections, an entry by its number, and an empty Ruta", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarRuta(page);
  await page.goto("/ruta?tab=cuaderno");
  await page.getByRole("main").getByRole("link", { name: es ? /^Notas y propuestas 1/ : /^Notes and proposals 1/ }).click();
  await expect(page).toHaveURL(/tab=notas$/);
  await page.getByRole("button", { name: /Ejecuciones y detalle/ }).click();
  await expect(page.getByRole("heading", { name: "Ejecuciones y detalle de la aplicación" })).toBeVisible();
  await page.unrouteAll();
  // The real one finds an entry by its number.
  const { id } = await (await page.request.post("/api/ruta", { data: { kind: "nota", title: `Con número ${info.project.name}`, body: "", tags: [], done: false } })).json();
  await page.goto("/ruta?tab=cuaderno");
  await page.getByRole("searchbox", { name: es ? "Buscar en la Ruta…" : "Search the Ruta…" }).fill(`#${id}`);
  await expect(page.getByRole("link", { name: `Con número ${info.project.name}` })).toBeVisible();
  // Nobody wrote in it yet.
  await llenarRuta(page, true);
  await page.goto("/ruta");
  await expect(page.locator(".hero24 p")).toHaveText(es ? "Nada espera su palabra." : "Nothing waits for your word.");
  await page.goto("/ruta?tab=encargos");
  await expect(page.getByText(es ? /^No hay encargos/ : /^No encargos/)).toBeVisible();
  expect(problemas).toEqual([]);
});

test("la Ruta fits from a phone to a desk, by day and by night", async ({ page, problemas }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await llenarRuta(page);
  for (const tema of ["day", "night"]) {
    await page.addInitScript((x) => localStorage.setItem("rendimiento.tema", x), tema);
    for (const url of ["", "?tab=encargos", "?tab=encargos&ver=lista", "?tab=encargos&encargo=118", "?tab=agente", "?tab=aprendido", "?tab=cuaderno", "?tab=ruta", "?tab=cargos", "?tab=llaves"]) {
      await page.goto("/ruta" + url);
      await expect(page.locator("main h1")).toBeVisible();
      await expect(page.locator("main .esq")).toHaveCount(0);
      for (const w of [320, 390, 768, 1024, 1280]) {
        await page.setViewportSize({ width: w, height: 900 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth), `${url} at ${w}`).toBeLessThanOrEqual(w);
      }
    }
  }
  expect(problemas).toEqual([]);
});
