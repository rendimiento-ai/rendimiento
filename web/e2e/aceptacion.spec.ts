import { test, expect } from "./vigia";
import { encargos, llenarRuta } from "./ruta-lleno";

// How the person will know an encargo is done (Ruta 294): said when asking for it, seen on its page with what the
// copy's tests said, and asked about before accepting it with something unproven. Nothing is wider than a phone.
const angosto = async (page: import("@playwright/test").Page) =>
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);

test("asking for something says how it will be known done, and the encargo keeps it", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/ruta?tab=encargos");
  await page.getByRole("button", { name: es ? "+ Pedir algo" : "+ Ask for something" }).first().click();
  const forma = page.locator("form.nuevo-encargo");
  const titulo = `Pagar con tarjeta ${info.project.name} ${Date.now()}`;
  await forma.locator("input").first().fill(titulo);
  await forma.locator("select").first().selectOption("-");
  const cosa = (n: number) => forma.getByRole("textbox", { name: es ? `Cosa por comprobar ${n}` : `Thing to check ${n}` });
  await cosa(1).fill("Puedo pagar con tarjeta desde el teléfono");
  await forma.getByRole("button", { name: es ? "+ Otra" : "+ Another" }).click();
  await cosa(2).fill("Me llega el recibo por correo");
  await angosto(page);
  const creado = page.waitForResponse((r) => r.url().endsWith("/api/encargos") && r.request().method() === "POST");
  await forma.locator("button[type=submit]").click();
  const { id } = await (await creado).json() as { id: number };

  // The real server keeps them; changing one makes it a new one, the other keeps its number.
  await page.goto(`/ruta?tab=encargos&encargo=${id}`);
  const panel = page.getByRole("region", { name: es ? "Cómo sabré que quedó" : "How I will know it is done" });
  await expect(panel.getByRole("listitem")).toHaveCount(2);
  await expect(panel).toContainText(es ? "0 de 2 comprobadas" : "0 of 2 proven");
  await expect(panel.getByRole("listitem").first()).toContainText(es ? "Sin prueba" : "No test yet");
  await panel.getByRole("button", { name: es ? "Cambiarlas" : "Change them" }).click();
  await panel.getByRole("textbox", { name: es ? "Cosa por comprobar 2" : "Thing to check 2" }).fill("Me llega el recibo en un minuto");
  await panel.getByRole("button", { name: es ? "Guardar" : "Save" }).click();
  await expect(panel.getByRole("listitem").nth(1)).toContainText("Me llega el recibo en un minuto");
  const guardado = await (await page.request.get(`/api/encargos/${id}`)).json() as { acceptance: { n: number }[] };
  expect(guardado.acceptance.map((f) => f.n)).toEqual([1, 3]);
  await angosto(page);
  expect(problemas).toEqual([]);
});

test("a delivered encargo shows what its copy proved, and accepting it asks about the rest", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarRuta(page);
  let frases = [
    { n: 1, text: "Puedo pagar con tarjeta", state: "passed", test: "pagos › [encargo 118.1] paga con tarjeta", runId: 2835, pull: 452 },
    { n: 2, text: "Si la tarjeta falla, dice por qué", state: "failed", test: "pagos › [encargo 118.2] tarjeta rechazada", runId: 2835, pull: 452 },
    { n: 3, text: "Me llega el recibo por correo", state: "person", byHand: "El correo llega a su buzón: mire que traiga el total." } as object,
  ];
  await page.route((u) => u.pathname === "/api/encargos/118", (r) => r.fulfill({ json: { ...encargos[0], acceptance: frases } }));
  await page.route("**/api/encargos/118/aceptacion/3/vista", (r) => {
    expect(r.request().postDataJSON()).toEqual({ seen: true });
    frases = [...frases.slice(0, 2), { n: 3, text: "Me llega el recibo por correo", state: "seen", seenBy: "ana" }];
    return r.fulfill({ json: { ...encargos[0], acceptance: frases } });
  });
  let aceptado = 0;
  await page.route("**/api/encargos/118/review", (r) => { aceptado++; return r.fulfill({ json: encargos[0] }); });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/ruta?tab=encargos&encargo=118");
  const panel = page.getByRole("region", { name: es ? "Cómo sabré que quedó" : "How I will know it is done" });
  const fila = panel.getByRole("listitem");
  await expect(fila.nth(0)).toContainText(es ? "Pasó" : "Passed");
  await expect(fila.nth(1)).toContainText(es ? "No pasó" : "Did not pass");
  await expect(fila.nth(1).getByRole("link", { name: /2835/ })).toHaveAttribute("href", "/apps/tienda/runs/2835");
  await expect(fila.nth(2)).toContainText(es ? "Véalo usted" : "For you to look at");
  await expect(fila.nth(2)).toContainText("mire que traiga el total");
  await expect(fila.nth(1).getByRole("checkbox")).toHaveCount(0); // a test that failed is not ticked away
  await angosto(page);
  await fila.nth(2).getByRole("checkbox").click();
  await expect(fila.nth(2)).toContainText(es ? "ana ya la vio" : "ana looked at it");
  await expect(panel).toContainText(es ? "2 de 3 comprobadas" : "2 of 3 proven");

  // Accepting asks about the one that failed; it does not forbid it.
  const revisado = page.getByRole("button", { name: es ? "Revisado ✓" : "Reviewed ✓" });
  await revisado.click();
  const pregunta = page.getByRole("alertdialog");
  await expect(pregunta).toContainText("Si la tarjeta falla, dice por qué");
  await pregunta.getByRole("button", { name: es ? "No, déjelo" : "No, leave it" }).click();
  expect(aceptado).toBe(0);
  await revisado.click();
  await pregunta.getByRole("button", { name: es ? "Aceptarlo de todos modos" : "Accept it anyway" }).click();
  await expect.poll(() => aceptado).toBe(1);
  expect(problemas).toEqual([]);
});

test("while its copy runs the tests, the encargo says which step it is at", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarRuta(page);
  let paso = "tests";
  const delivery = { branch: "pago-con-tarjeta", pull: 452, open: true, known: true, repo: "ejemplos/tienda" };
  await page.route((u) => u.pathname === "/api/encargos/118", (r) => r.fulfill({ json: { ...encargos[0], app: "tienda", status: "delivered", delivery,
    acceptance: [{ n: 1, text: "Puedo pagar con tarjeta", state: paso === "ready" ? "passed" : "missing" }] } }));
  await page.route("**/api/apps/tienda/copias", (r) => r.fulfill({ json: { previews: { keep: 3, max: 2, data: "empty", maxKeep: 30, extend: 3 }, where: "cluster", gone: [], memoryMiB: 0,
    live: [{ name: "tienda-pr-452", pull: 452, branch: delivery.branch, health: "Healthy", step: paso, steps: ["starting", "tests", "measuring", "ready"], stepAt: new Date().toISOString(), memoryMiB: 0, madeAt: new Date().toISOString(), pushedAt: new Date().toISOString() }] } }));
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/ruta?tab=encargos&encargo=118");
  const panel = page.getByRole("region", { name: es ? "Cómo sabré que quedó" : "How I will know it is done" });
  await expect(panel.locator("[aria-current=step]")).toContainText(es ? "Probando" : "Testing");
  await angosto(page);
  // It moves on by itself, and the phrases with it.
  paso = "ready";
  await expect(panel).toContainText(es ? "1 de 1 comprobadas" : "1 of 1 proven", { timeout: 15000 });
  expect(problemas).toEqual([]);
});

test("the inbox asks before merging a branch with something unproven", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const item = (branch: string, encargo: number, unproven = 0) => ({ app: "tienda", branch, sha: "a".repeat(40), title: branch, run: 990500, toca: [], clean: true, merges: true, moved: new Date().toISOString(), encargo, unproven });
  await page.route("**/api/bandeja", (r) => r.fulfill({ json: { limpias: 2, items: [item("feature/encargo-7-recibo", 7), item("feature/encargo-8-pago", 8, 2)], topes: [] } }));
  const integradas: string[] = [];
  await page.route("**/api/bandeja/integrar", (r) => { integradas.push((r.request().postDataJSON() as { branch: string }).branch); return r.fulfill({ json: { id: 990500, status: "succeeded" } }); });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/integrar");
  const tarjeta = page.locator(".bandeja-tarjeta").filter({ hasText: "encargo-8-pago" });
  await expect(tarjeta).toContainText(es ? "2 cosas que pidió no están comprobadas" : "2 things you asked for are not proven");
  await expect(tarjeta.getByRole("link", { name: es ? "Ver cuáles" : "See which" })).toHaveAttribute("href", "/ruta?tab=encargos&encargo=8");
  // «All in order» leaves it out; its own button asks first.
  await page.locator(".bandeja-pregon .grande").click();
  await expect.poll(() => integradas).toEqual(["feature/encargo-7-recibo"]);
  await tarjeta.getByRole("button", { name: es ? "Integrar" : "Merge", exact: true }).click();
  expect(integradas).toHaveLength(1);
  await angosto(page);
  await tarjeta.getByRole("button", { name: es ? "Integrarla de todos modos" : "Merge it anyway" }).click();
  await expect.poll(() => integradas).toHaveLength(2);
  expect(problemas).toEqual([]);
});
