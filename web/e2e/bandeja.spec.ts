import { test, expect } from "./vigia";

// The inbox «Para integrar» (Ruta 272), on a phone (390 px): the clean branches merge in order with one button and
// stop at the first that does not go in; Renovate's go together; one that conflicts says with what; an app at its
// limit of deliveries says its agents wait. The test server has no ready branches, so the inbox is the browser's own,
// and merging answers from the browser too: what the test checks is the page, in order, and that nothing is wider than
// the phone.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const item = (app: string, branch: string, extra: object) => ({
  app, branch, sha: "a".repeat(40), title: branch, run: 990500, toca: [], clean: true, merges: true, moved: hace(3600), ...extra,
});

test("the inbox: merge the clean ones in order, Renovate together, the limit per app", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  const bandeja = {
    limpias: 4,
    items: [
      item("rendimiento-ai", "feature/encargo-71-requests", { encargo: 71, title: "Una sola cuenta de requests", summary: "Capacity: one count of requests.", toca: [] }),
      item("goconcalma", "feature/encargo-106-grupos", { encargo: 106, title: "Grupos: encuesta de fechas", toca: ["migracion", "interfaz"] }),
      item("rendimiento-ai", "renovate/react-18.x", { renovate: true, title: "Update react to v18.3.1", toca: ["dependencias"] }),
      item("stockpulse", "renovate/pgx-5.x", { renovate: true, title: "Update pgx to v5.7.5", toca: ["dependencias"] }),
      item("goconcalma", "feature/encargo-97-alertas", { encargo: 97, title: "Alertas en la hora del lugar", clean: false, con: [{ encargo: 106, branch: "feature/encargo-106-grupos", files: ["AlertService.java"] }], despues: [106] }),
    ],
    topes: [{ app: "rendimiento-ai", esperando: 5, tope: 5 }, { app: "goconcalma", esperando: 2, tope: 5 }],
    // What El Pregonero says (encargo 127): his words, and a summary of a branch that says nothing of itself.
    pregon: {
      listas: 5, limpias: 4, cuidado: 1, migraciones: 1, titular: "Cuatro entran limpias; Grupos cambia la base de datos.",
      puntos: ["Los dos parches de Renovate van juntos."], resumenes: { "goconcalma/feature/encargo-106-grupos": "Encuesta de fechas para los grupos." },
    },
  };
  await page.route("**/api/bandeja", (r) => r.fulfill({ json: bandeja }));
  const integradas: string[] = [];
  await page.route("**/api/bandeja/integrar", async (r) => {
    const { branch } = r.request().postDataJSON() as { branch: string };
    integradas.push(branch);
    if (branch === "renovate/react-18.x") return r.fulfill({ status: 409, json: { error: "the branch has a newer commit: approve its run" } });
    return r.fulfill({ json: { id: 990500, status: "succeeded" } });
  });

  await page.goto("/integrar");
  await expect(page.locator("main h1")).toHaveText(es ? "Para integrar" : "To merge");
  // Decision 319's question for reviewing (Ruta 320), with a link to the decision in the Ruta.
  await expect(page.getByText(es ? "Antes de integrar: ¿qué cambió para la persona" : "Before merging: what changed for the person")).toBeVisible();
  await expect(page.getByRole("link", { name: es ? "Decisión #319: un pueblo vivo" : "Decision #319: a living town" })).toHaveAttribute("href", "/ruta?entrada=319");
  const pregon = page.getByRole("region", { name: es ? "Integrar las limpias" : "Merge the clean ones" });
  const pregonero = page.getByRole("region", { name: "El Pregonero" });
  await expect(pregonero).toContainText("Cuatro entran limpias; Grupos cambia la base de datos.");
  await expect(pregonero).toContainText("Los dos parches de Renovate van juntos.");
  await expect(page.getByText("Encuesta de fechas para los grupos.")).toBeVisible();
  await expect(page.getByRole("heading", { name: es ? "Resumen del día" : "Summary of the day" })).toBeVisible();
  await expect(pregon).toContainText(es ? "4 ramas entran limpias" : "4 branches go in cleanly");
  // Renovate's two go in one card; the conflicting one says with what, and after which.
  await expect(page.getByText(es ? "2 actualizaciones de dependencias, juntas" : "2 dependency updates, together")).toBeVisible();
  await expect(page.getByText(es ? "Choca con el encargo 106 en AlertService.java" : "Conflicts with encargo 106 in AlertService.java")).toBeVisible();
  await expect(page.getByText(es ? "migración" : "migration", { exact: true })).toBeVisible();
  await expect(page.getByText(es ? "lleno: sus agentes esperan" : "full: its agents wait")).toBeVisible();

  // In order, and it stops at the first that does not go in (Renovate's react).
  await pregon.getByRole("button", { name: es ? "Integrar las 4 limpias, en orden" : "Merge the 4 clean ones, in order" }).click();
  await expect(page.getByText(es ? "Aprobada: se integra en un momento" : "Approved: it merges in a moment").first()).toBeVisible();
  await expect.poll(() => integradas.length).toBe(3);
  expect(integradas).toEqual(["feature/encargo-71-requests", "feature/encargo-106-grupos", "renovate/react-18.x"]);
  await expect(pregon).toContainText(es ? "2 de 4 aprobadas" : "2 of 4 approved");

  // Nothing is wider than the phone, and every button is at least 44 px tall.
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  for (const b of await page.locator(".bandeja-botones button, .bandeja-botones .btn").all()) {
    if (await b.isVisible()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }
  expect(problemas).toEqual([]);
});

// While El Pregonero writes (encargo 127), his card shows where the words go, and the page looks again in seconds
// rather than at the next minute.
test("El Pregonero: a skeleton while he writes, then his words", async ({ page, problemas }) => {
  let vistas = 0;
  const base = { limpias: 1, items: [item("rendimiento-ai", "feature/encargo-90-algo", { encargo: 90, title: "Algo" })], topes: [] };
  await page.route("**/api/bandeja", (r) => {
    vistas++;
    const pregon = vistas === 1
      ? { listas: 1, limpias: 1, cuidado: 0, migraciones: 0, escribiendo: true }
      : { listas: 1, limpias: 1, cuidado: 0, migraciones: 0, titular: "Una entra limpia y no toca la base." };
    return r.fulfill({ json: { ...base, pregon } });
  });
  await page.goto("/integrar");
  const pregonero = page.getByRole("region", { name: "El Pregonero" });
  await expect(pregonero.locator('[aria-busy="true"]')).toBeAttached();
  await expect(pregonero).toContainText("Una entra limpia y no toca la base.", { timeout: 10000 });
  await expect(pregonero.locator('[aria-busy="true"]')).toHaveCount(0);
  expect(problemas).toEqual([]);
});
