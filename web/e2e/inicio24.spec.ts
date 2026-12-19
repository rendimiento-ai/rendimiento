import { test, expect } from "./vigia";
import { llenar } from "./inicio-lleno";

// The home page in Cotija v24, full: what its sentence says, its filters, a
// card's hours, the visits and deliveries, what stands when there is no list,
// and that nothing leaves its place from a phone to a desk. The answers are
// the test's own (inicio-lleno.ts).
test("home in Cotija v24: the sentence, the filters and the cards say the same", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  await expect(page.locator(".hero24 h1")).toHaveText(es ? "Aplicaciones" : "Apps");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/");
  await expect(page.locator(".hero24 p")).toHaveText(es ? "Una aplicación requiere atención y una ejecución sigue en curso." : "One app requires attention and one run is in progress.");
  await expect(page.locator(".pueblo24 .flotante")).toHaveCount(3);

  const filtro = (id: RegExp) => page.locator(".filtros24").getByRole("button", { name: id });
  const tarjetas = page.locator(".plaza24 .app24");
  await expect(tarjetas).toHaveCount(6);
  for (const [nombre, n, url] of [[es ? /^Saludables/ : /^Healthy/, 5, /ver=vivas/], [es ? /^Atención/ : /^Attention/, 1, /ver=marchitas/], [es ? /^Con actividad/ : /^With activity/, 1, /ver=activas/], [es ? /^Falló/ : /^The last one failed/, 1, /ver=fallaron/]] as const) {
    await expect(filtro(nombre).locator("b")).toHaveText(String(n));
    await filtro(nombre).click();
    await expect(filtro(nombre)).toHaveAttribute("aria-pressed", "true");
    await expect(page).toHaveURL(url);
    await expect(tarjetas).toHaveCount(n);
  }
  await filtro(es ? /^Todas/ : /^All of them/).click();
  await expect(tarjetas).toHaveCount(6);

  // What asks for attention comes first, with its flower withered, and says why.
  const reservas = tarjetas.first();
  await expect(reservas).toContainText("reservas");
  await expect(reservas).toContainText(es ? "Caída: api" : "Down: api");
  await expect(reservas.locator(".maceta24")).toHaveClass(/marchita/);
  // Its 24 hours, from its checks: four of them with failures, said in words too.
  await expect(reservas.locator(".horas24 i")).toHaveCount(24);
  await expect(reservas.locator(".horas24 i.regular")).toHaveCount(4);
  await expect(reservas.locator(".horas24")).toHaveAttribute("aria-label", es ? /^4 de las últimas 24 horas/ : /^4 of the last 24 hours/);
  await expect(reservas).toContainText("99.61%");
  await expect(reservas).toContainText("684 ms p95");
  // The one that runs leads to its run; the bud has no hours.
  const tienda = tarjetas.filter({ hasText: "tienda" });
  await expect(tienda.locator('a[href="/apps/tienda/runs/2842"]')).toBeVisible();
  await expect(tienda.locator('a[href="https://tienda.example.com"]')).toHaveAttribute("target", "_blank");
  const brote = tarjetas.filter({ hasText: "panaderia-en-linea" });
  await expect(brote.locator(".maceta24")).toHaveClass(/brote/);
  await expect(brote.locator(".horas24")).toHaveCount(0);

  // An address that matches shows on its card, marked.
  await page.getByRole("searchbox").fill("tienda.ex");
  await expect(tarjetas).toHaveCount(1);
  await expect(tarjetas.locator("mark")).toHaveText("tienda.ex");
  await page.getByRole("searchbox").fill("nada-se-llama-asi");
  await page.getByRole("button", { name: es ? "Mostrarlas todas" : "Show them all" }).click();
  await expect(tarjetas).toHaveCount(6);

  // A block folds under its name, with the keyboard too.
  const bloque = page.locator(".bloque24", { has: page.locator(".plaza24") });
  await bloque.locator("summary").first().press("Enter");
  await expect(tarjetas.first()).toBeHidden();
  await bloque.locator("summary").first().press("Enter");
  await tarjetas.first().locator("h3 a").click();
  await expect(page).toHaveURL(/\/apps\/reservas$/);
  expect(problemas.filter((p) => !p.includes("/api/apps/reservas"))).toEqual([]);
});

test("home in Cotija v24: visits and deliveries, with what is behind each", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page);
  await page.goto("/");
  const visitas = page.locator("#inicio-visitas");
  await expect(visitas).toContainText(es ? "8,416 visitantes únicos · 12% más que los 7 días anteriores" : "8,416 unique visitors · 12% more than the 7 days before");
  await expect(visitas.locator(".barras24 i")).toHaveCount(7);
  await visitas.locator("summary").click();
  await expect(visitas.locator('a[href="/apps/tienda/visits"]')).toBeVisible();
  const entregas = page.locator("#inicio-entregas");
  await expect(entregas).toContainText(es ? "42 de 46 ejecuciones pasaron · 6 versiones saludables · 3 solicitudes integradas" : "42 of the 46 runs passed · 6 healthy releases · 3 pull requests merged");
  await expect(entregas.locator(".barras24 i")).toHaveCount(24);
  await entregas.locator("summary").click();
  await expect(entregas.locator(".dlv h2")).toContainText("30");
  await entregas.getByRole("button", { name: es ? "Ver el marcador del día" : "See the day's scoreboard" }).click();
  await expect(page.locator("#marcador-del-dia")).toBeInViewport();
  expect(problemas).toEqual([]);
});

test("home in Cotija v24: whoever chose their home keeps it", async ({ page, problemas }) => {
  await llenar(page);
  const secciones = ["apps", "corriendo", "esperan", "ayuda", "marcador", "visitas", "entregas", "lluvia"].map((id) => ({ id, on: id === "apps" || id === "corriendo" }));
  await page.route("**/api/inicio", (r) => r.fulfill({ json: { secciones, propias: true, predeterminado: secciones, puedeFijar: false } }));
  await page.goto("/");
  await expect(page.locator(".hoy-corriendo")).toBeVisible();
  await expect(page.locator(".hoy24 > *")).toHaveCount(1);
  await expect(page.locator(".numeros-inicio24")).toHaveCount(0);
  expect((await page.locator(".plaza24").boundingBox())!.y).toBeLessThan((await page.locator(".hoy-corriendo").boundingBox())!.y);
  expect(problemas).toEqual([]);
});

test("home in Cotija v24: no apps yet, no permission and a failed list", async ({ page }, info) => {
  const es = info.project.name === "es";
  await llenar(page);
  let respuesta: { status: number; json: unknown } = { status: 200, json: [] };
  await page.route("**/api/apps", (r) => r.fulfill(respuesta));
  await page.goto("/");
  const estado = page.locator(".vacio24");
  await expect(estado.locator("h2")).toHaveText(es ? "Su primera aplicación" : "Your first app");
  await expect(estado.locator('a[href="/new"]')).toBeVisible();
  await expect(estado.locator('a[href*="github.com"]')).toBeVisible();

  respuesta = { status: 403, json: { error: "not yours" } };
  await page.reload();
  await expect(estado.locator("h2")).toHaveText(es ? "Necesita permiso" : "You need permission");

  respuesta = { status: 500, json: { error: "the database is resting" } };
  await page.reload();
  await expect(estado.locator("h2")).toHaveText(es ? "No se pudo cargar la lista" : "The list could not be loaded");
  await estado.locator("summary").click();
  await expect(estado.locator("code")).toHaveText("the database is resting");
  // Trying again brings the page back, without a reload.
  await page.unroute("**/api/apps");
  await estado.getByRole("button", { name: es ? "Intentar de nuevo" : "Try again" }).click();
  await expect(page.locator(".plaza24 .app24")).toHaveCount(6);
});

test("home in Cotija v24: nothing leaves its place from a phone to a desk", async ({ page, problemas }) => {
  await llenar(page);
  await page.emulateMedia({ reducedMotion: "reduce" });
  for (const width of [320, 390, 768, 1024, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    await expect(page.locator("#inicio-visitas .barras24")).toBeVisible();
    await expect(page.locator(".plaza24 .app24")).toHaveCount(6);
    const fuera = await page.locator("main .panel24").evaluateAll((paneles) => paneles.flatMap((p) => {
      const borde = p.getBoundingClientRect();
      return [...p.querySelectorAll<HTMLElement>("a, b, p, h3, span, small, button, i")]
        .filter((e) => { const c = e.getBoundingClientRect(); return c.width > 1 && (c.right > borde.right + 1 || c.left < borde.left - 1 || c.bottom > borde.bottom + 1); })
        .map((e) => `${e.tagName} «${e.textContent?.slice(0, 40)}»`);
    }));
    expect(fuera, `outside its card at ${width} px`).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await page.locator(".personalizar24").click();
    const ajustes = (await page.locator("#inicio-ajustes").boundingBox())!;
    expect(ajustes.x).toBeGreaterThanOrEqual(0);
    expect(ajustes.x + ajustes.width).toBeLessThanOrEqual(width);
    await page.keyboard.press("Escape");
    await expect(page.locator("#inicio-ajustes")).toHaveCount(0);
  }
  expect(problemas).toEqual([]);
});
