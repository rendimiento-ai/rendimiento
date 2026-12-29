import { test, expect } from "./vigia";

// An encargo of no app (the cluster's own configuration): where its app is chosen, the infrastructure is one more
// choice. Without its repository it says what is missing and leads to where it is chosen; with one, it is sent. The
// server's answers about it are the test's own: no forja is asked and the coding agent never runs here.

const sinApp = {
  id: 990301, title: "Actualizar los nodos", body: "", status: "pending", createdBy: "p0dxD", byAgent: false, links: [], categoria: "", difficulty: 3, estimateMicros: 90_000,
  estimateReason: "Un archivo.", route: "platform", createdAt: new Date(Date.now() - 3600e3).toISOString(), updatedAt: new Date().toISOString(),
};

test("an encargo of no app is of the infrastructure, and goes once it has a repository", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.setViewportSize({ width: 390, height: 844 });
  let encargo: Record<string, unknown> = { ...sinApp };
  let infraRepo: string | undefined;
  let enviado: unknown;
  await page.route((u) => u.pathname === "/api/encargos/cola", (r) => r.fulfill({ json: { mode: "asked", concurrency: 1, now: [], next: [], delivered: [], returned: [], fuera: [], spentTodayMicros: 0, capMicros: 5_000_000, infraRepo } }));
  await page.route((u) => u.pathname === "/api/encargos", (r) => r.fulfill({ json: [encargo] }));
  await page.route((u) => u.pathname === `/api/encargos/${sinApp.id}/app`, (r) => {
    expect(r.request().postDataJSON()).toEqual({ infra: true });
    encargo = { ...encargo, infra: true };
    return r.fulfill({ json: encargo });
  });
  await page.route((u) => u.pathname === "/api/encargos/do", (r) => {
    enviado = r.request().postDataJSON();
    return r.fulfill({ json: { sent: 1 } });
  });

  await page.goto("/ruta?tab=encargos&ver=lista");
  const card = page.locator(`#encargo-${sinApp.id}`);
  const mandar = card.getByRole("button", { name: es ? "Mandar al agente" : "Send to the agent" });
  await card.locator(".et-falta select").selectOption({ label: es ? "Infraestructura (de ninguna app)" : "Infrastructure (of no app)" });

  // It has its place, and what is still missing.
  await expect(card.locator(".et-insignia.app")).toHaveText(es ? "Infraestructura" : "Infrastructure");
  await expect(card.locator(".et-insignia.sin-app")).toHaveCount(0);
  await expect(card.locator(".et-escoger input")).toBeDisabled();
  await expect(mandar).toHaveCount(0);
  await expect(card.getByRole("button", { name: es ? "Dejarlo a mi agente" : "Leave it to my agent" })).toBeVisible();
  await expect(card.locator(".et-falta").getByRole("link")).toHaveAttribute("href", "/ia?tab=agentes&agente=coder#repo-infra");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  infraRepo = "ejemplo/cluster";
  await page.reload();
  await expect(card.locator(".et-falta")).toHaveCount(0);
  await expect(card.locator(".et-escoger input")).toBeEnabled();
  await mandar.click();
  await expect.poll(() => enviado).toEqual({ ids: [sinApp.id] });
  expect(problemas).toEqual([]);
});

test("the infrastructure's repository is chosen in the coding agent's settings", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  let elegido = { repo: "", forja: "", installation: 0, defaultBranch: "", updatedBy: "", updatedAt: new Date().toISOString() };
  await page.route((u) => u.pathname === "/api/ia/repo-infra", (r) => {
    if (r.request().method() === "PUT") elegido = { ...elegido, ...r.request().postDataJSON() };
    return r.fulfill({ json: elegido });
  });
  await page.route((u) => u.pathname === "/api/forjas", (r) => r.fulfill({ json: { github: { configured: true, apps: 1 }, gitlab: [], bitbucket: [], forgejo: [] } }));
  await page.route((u) => u.pathname === "/api/installations", (r) => r.fulfill({ json: { installations: [{ id: 7, account: { login: "ejemplo" } }], connectable: [], installURL: "" } }));
  await page.route((u) => u.pathname === "/api/installations/7/repos", (r) => r.fulfill({ json: [{ id: 1, full_name: "ejemplo/cluster", name: "cluster", default_branch: "main", private: true, pushed_at: new Date().toISOString() }] }));

  await page.goto("/ia?tab=agentes&agente=coder#repo-infra");
  const parte = page.locator("#repo-infra");
  await parte.getByRole("button", { name: es ? "Escoger el repositorio" : "Choose the repository" }).click();
  await parte.locator("select").selectOption({ label: "ejemplo/cluster" });
  await expect(parte).toContainText(es ? "ejemplo/cluster · desde su rama main" : "ejemplo/cluster · from its branch main");
  expect(elegido).toMatchObject({ repo: "ejemplo/cluster", forja: "github", installation: 7, defaultBranch: "main" });
  await parte.getByRole("button", { name: es ? "Quitar" : "Take it off" }).click();
  await expect(parte.getByRole("button", { name: es ? "Escoger el repositorio" : "Choose the repository" })).toBeVisible();
  expect(problemas).toEqual([]);
});
