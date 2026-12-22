import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The open branches that wait too long (Ruta 363): what each one says, the notice and its filter, and bringing the
// default branch in, which asks first; on a phone, as cards that fit. The branches are the test's own answer (the
// server's come from the forja, which the test server does not have); the app is one nueva-app.spec.ts made in this
// language (this file runs after it).
async function unaApp(page: Page, idioma: string): Promise<string> {
  const r = await page.request.get("/api/apps");
  expect(r.ok()).toBeTruthy();
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}

const hace = (dias: number) => new Date(Date.now() - dias * 86400e3).toISOString();
const base = (behind?: number) => ({ sha: "f".repeat(40), at: hace(9), behind });
const rama = (name: string, days: number, mas: object) => ({ name, sha: name[0].repeat(40), moved: hace(0), since: hace(days), days, ...mas });

for (const ancho of [390, 1280]) {
  test(`branches that wait say what to do, and bring main in after asking (${ancho} px)`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es";
    const app = await unaApp(page, info.project.name);
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.route(`**/api/apps/${app}/abiertas`, (r) => r.fulfill({ json: {
      defaultBranch: "main", dormantDays: 30, ramas: [
        rama("busqueda", 6, { state: "quedando", behind: true, bring: true, base: base(40) }),
        rama("cobros", 9, { state: "vieja", behind: true, bring: true, base: base(3), pr: 12, conflicts: true }),
        rama("agente", 8, { state: "vieja", behind: true, agent: true, base: base() }),
        rama("dia", 1, { state: "al-dia", behind: true, bring: true, base: base(2) }),
      ],
    } }));
    const pedidos: unknown[] = [];
    await page.route(`**/api/apps/${app}/abiertas/traer`, (r) => {
      const de = r.request().postDataJSON() as { branch: string };
      pedidos.push(de);
      return r.fulfill({ json: de.branch === "cobros" ? { conflicts: ["precio.go"] } : { sha: "a1b2c3d".padEnd(40, "0"), run: 218 } });
    });
    await page.goto(`/apps/${app}/abiertas`);

    await expect(page.locator(".aviso-abiertas")).toContainText(es ? "3 ramas necesitan moverse: 2 ya son viejas y 1 se está quedando." : "3 branches need to move: 2 are old already and 1 is falling behind.");
    const fila = (n: string) => page.locator(".abiertas-ramas tbody tr").filter({ has: page.locator("code", { hasText: n }) });
    await expect(fila("busqueda")).toContainText(es ? "Esta rama lleva 6 días y main avanzó 40 confirmaciones: intégrela o tráigale main." : "This branch has been open for 6 days and main moved on by 40 commits: merge it, or bring main in.");
    await expect(fila("cobros")).toContainText(es ? "tráigale main y resuelva el choque. Si ya no la necesita, ciérrela." : "bring main in and resolve the conflict. If it is not needed any more, close it.");
    await expect(fila("agente")).toContainText(es ? "La tiene un agente: a él le toca traer main." : "An agent has it: bringing main in is its job.");
    const traer = es ? "Traer main y probar" : "Bring main in and test";
    await expect(fila("agente").getByRole("button", { name: traer })).toHaveCount(0);
    await expect(fila("dia").getByRole("button", { name: traer })).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(ancho);
    if (ancho === 390) { // a card: nothing to drag to the side
      const caja = await fila("busqueda").getByRole("button", { name: traer }).boundingBox();
      expect(caja!.x + caja!.width).toBeLessThanOrEqual(390);
      expect(caja!.height).toBeGreaterThanOrEqual(44);
    }

    // It asks first, and a no writes nothing.
    await fila("busqueda").getByRole("button", { name: traer }).click();
    await expect(fila("busqueda")).toContainText("git pull");
    await fila("busqueda").getByRole("button", { name: es ? "Cancelar" : "Cancel" }).click();
    expect(pedidos).toEqual([]);
    await fila("busqueda").getByRole("button", { name: traer }).click();
    await fila("busqueda").getByRole("button", { name: es ? "Traerlo y probar" : "Bring it and test" }).click();
    await expect(fila("busqueda").getByRole("link", { name: "218" })).toHaveAttribute("href", `/apps/${app}/runs/218`);
    await expect(fila("busqueda")).toContainText("a1b2c3d");
    expect(pedidos).toEqual([{ branch: "busqueda", sha: "b".repeat(40) }]);

    await fila("cobros").getByRole("button", { name: traer }).click();
    await fila("cobros").getByRole("button", { name: es ? "Traerlo y probar" : "Bring it and test" }).click();
    await expect(fila("cobros")).toContainText(es ? "los dos lados cambiaron precio.go. La rama quedó como estaba." : "both sides changed precio.go. The branch is as it was.");
    await expect(fila("cobros").locator("pre")).toContainText("git merge origin/main");

    await page.getByRole("button", { name: es ? /^Por mover/ : /^To move/ }).click();
    await expect(page.locator(".abiertas-ramas tbody tr")).toHaveCount(3);
    expect(problemas).toEqual([]);
  });
}

test("an encargo whose branch waits says it on its row", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route((u) => u.pathname === "/api/encargos", (r) => r.fulfill({ json: [{
    id: 990501, title: "Cobros", body: "", app, status: "taken", createdBy: "p0dxD", byAgent: false, links: [], route: "local",
    createdAt: hace(8), updatedAt: hace(0), atraso: { rama: "feature/encargo-990501-cobros", dias: 8, behind: 23, vieja: true },
  }] }));
  await page.goto("/ruta?tab=encargos&ver=lista");
  await expect(page.locator("#encargo-990501 .atraso-encargo")).toHaveText(es ? "Su rama lleva 8 días y main avanzó 23 confirmaciones: hay que traerle main." : "Its branch has been open for 8 days and main moved on by 23 commits: main has to be brought in.");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(problemas).toEqual([]);
});
