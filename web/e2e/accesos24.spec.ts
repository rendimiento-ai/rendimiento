import { test, expect } from "./vigia";
import { llenarAccesos, pedidos } from "./accesos-lleno";

// Accesos in Cotija v24: a role is compared before it changes, agents are answered on the Permissions page, and
// the platform's keys and the person's accounts keep their links.
test("members: a role is compared first, and changes only with its button", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarAccesos(page);
  const puestos: unknown[] = [];
  await page.route("**/api/members/ana", (r) => { puestos.push(r.request().postDataJSON()); return r.fulfill({ status: 204 }); });
  await page.goto("/members?persona=ana");
  const ficha = page.locator(".hoja-plaza24", { has: page.getByRole("heading", { name: "@ana" }) });
  await expect(ficha.locator(".puede-accesos24 .si")).toHaveCount(3);
  await expect(ficha.getByRole("button", { name: es ? "Cambiar el rol" : "Change the role" })).toBeDisabled();
  await ficha.getByRole("button", { name: es ? "Administrador" : "Admin" }).first().click();
  await expect(ficha.locator(".puede-accesos24 .si")).toHaveCount(6);
  expect(puestos).toEqual([]);
  await ficha.getByRole("button", { name: es ? "Cambiar a administrador" : /^Make them admin/ }).click();
  await expect.poll(() => puestos).toEqual([{ role: "admin" }]);
  expect(problemas).toEqual([]);
});

test("permissions: an agent is answered here, and each one's are a link away", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenarAccesos(page);
  let quedan = pedidos;
  await page.route("**/api/ruta/portada*", async (r) => {
    const res = await r.fetch();
    return r.fulfill({ response: res, json: { ...(await res.json()), permisos: quedan } });
  });
  let dicho: unknown;
  await page.route("**/api/permisos/pedidos/880001", (r) => {
    dicho = r.request().postDataJSON();
    quedan = quedan.filter((p) => p.id !== 880001);
    return r.fulfill({ json: { pedido: { id: 880001 }, dado: null } });
  });
  await page.goto("/accesos/permisos?agente=mcp:7");
  await expect(page.locator(".persona-accesos24[aria-current=true]")).toContainText("codex");
  const pide = page.locator("section.pu-permiso");
  await expect(pide).toHaveCount(2);
  await pide.first().getByRole("button", { name: es ? "Dar permiso" : "Give permission" }).click();
  await expect(pide).toHaveCount(1);
  expect(dicho).toEqual({ answer: "once" });
  await page.locator(".persona-accesos24").first().click();
  await expect(page).toHaveURL(/agente=coder/);
  await expect(page.locator("#permisos .permisos-fila:not(.cabeza)")).toHaveCount(6);
  expect(problemas).toEqual([]);
});

test("Accesos fits from a phone to a desk, by day and by night", async ({ page, problemas }) => {
  test.setTimeout(120_000);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await llenarAccesos(page);
  for (const tema of ["day", "night"]) {
    await page.addInitScript((x) => localStorage.setItem("rendimiento.tema", x), tema);
    for (const url of ["/members?persona=ana", "/members?agregar=1", "/accesos/permisos", "/environment/llaves", "/environment/llaves?llave=umami", "/environment/llaves?ajuste=dns", "/cuentas"]) {
      await page.goto(url);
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
