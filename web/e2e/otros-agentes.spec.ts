import { test, expect } from "./vigia";
import type { Route } from "@playwright/test";

// What agents outside the platform work on, on «The agent» (board 7 of the approved mock): who has each encargo, its
// branch and last run, its last avance; one with no news is marked and can be let go for another agent; «Its
// history» opens its timeline (board 8). The server's answers are the test's own: no outside agent runs here.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const trabajo = (id: number, o: Record<string, unknown>) => ({
  id, title: "x", body: "", app: "tienda", status: "taken", createdBy: "p0dxD", byAgent: false, links: [], createdAt: hace(7200), updatedAt: hace(60),
  keyName: "Claude en la laptop", avances: 0, rama: `feature/encargo-${id}-x`, ultimaNoticia: hace(60), sinNoticias: false, ...o,
});
const conAvance = trabajo(990301, {
  title: "Que un paso cancelado regrese sin esperar", avances: 2, ejecucion: { id: 2062, status: "running" },
  ultimoAvance: { at: hace(180), who: "Claude en la laptop", what: "avance", note: "Subí el arreglo y su prueba; espero la ejecución." },
  log: [
    { at: hace(3600), who: "p0dxD", what: "created" },
    { at: hace(3000), who: "Claude en la laptop", what: "taken" },
    { at: hace(2900), who: "Claude en la laptop", what: "avance", note: "Plan: no volver a tomar el turno al cancelar." },
    { at: hace(180), who: "Claude en la laptop", what: "avance", note: "Subí el arreglo y su prueba; espero la ejecución.", rama: "feature/encargo-990301-x" },
  ],
});
const callado = trabajo(990302, { title: "Quitar la carrera de la ranura", keyName: "Claude duet", ultimaNoticia: hace(42 * 60), sinNoticias: true,
  avances: 1, ultimoAvance: { at: hace(42 * 60), who: "Claude duet", what: "avance", note: "Plan: leer freeCache." } });

async function conLoReal(r: Route, cambia: (real: unknown) => unknown) {
  let real: unknown;
  let status = 200;
  try {
    const res = await r.fetch();
    status = res.status();
    real = await res.json();
  } catch {
    return; // the page moved on
  }
  await r.fulfill({ status, json: cambia(real) }).catch(() => {});
}

test("other agents at work: their avances, one with no news let go, and a history", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  let fuera = [conAvance, callado];
  const soltados: number[] = [];
  await page.route("**/api/encargos/cola*", (r) => conLoReal(r, (real) => ({ ...(real as object), fuera })));
  await page.route(/\/api\/encargos\/99030\d\/soltar$/, (r) => {
    const id = Number(new URL(r.request().url()).pathname.split("/").at(-2));
    soltados.push(id);
    fuera = fuera.filter((w) => w.id !== id);
    return r.fulfill({ json: { ...callado, status: "pending", keyName: undefined } });
  });
  await page.goto("/ruta?tab=agente");

  const seccion = page.locator("section", { has: page.getByRole("heading", { name: es ? "Otros agentes trabajando" : "Other agents at work" }) });
  await expect(seccion.locator(".fuera-tarjeta")).toHaveCount(2);
  // The one with no news comes first, marked.
  const primera = seccion.locator(".fuera-tarjeta").first();
  await expect(primera).toContainText("Claude duet");
  await expect(primera.locator(".fuera-aviso")).toContainText(es ? "Sin noticias hace 42 min" : "No news for 42 min");

  const otra = seccion.locator(".fuera-tarjeta", { hasText: "Claude en la laptop" });
  await expect(otra).toContainText("Subí el arreglo y su prueba; espero la ejecución.");
  await expect(otra.locator(".fuera-ejec")).toHaveText(es ? "ejecución 2062 · corriendo" : "run 2062 · running");
  await expect(otra.locator(".fuera-aviso")).toHaveCount(0);
  await otra.getByRole("button", { name: es ? "Su historia" : "Its history" }).click();
  const historia = otra.locator(".fuera-historia li");
  await expect(historia).toHaveCount(5);
  await expect(historia.nth(2)).toContainText("Plan: no volver a tomar el turno al cancelar.");
  await expect(historia.nth(4)).toContainText(es ? "la anotó rendimiento" : "noted by rendimiento");

  await primera.getByRole("button", { name: es ? "Soltarlo para otro" : "Let it go for another" }).click();
  await expect(seccion.locator(".fuera-tarjeta")).toHaveCount(1);
  expect(soltados).toEqual([990302]);
});
