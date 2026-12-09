import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The browser test server runs in local mode. Provide only the cluster
// presentation data here so the Environment page shows the restore panel.
async function mostrarEntornoDeCluster(page: Page) {
  await page.route((url) => url.pathname.startsWith("/api/environment/")
    && !url.pathname.startsWith("/api/environment/restore-drills"),
  (route) => route.fulfill({ status: 404, json: { error: "outside this fixture" } }));
  await page.route("**/api/me", async (route) => {
    const response = await route.fetch();
    const me = await response.json();
    await route.fulfill({ response, json: { ...me, cluster: true, operator: true } });
  });
  await page.route("**/api/environment", (route) => route.fulfill({ json: {
    generatedAt: "2026-12-05T19:00:00Z", overall: "ok", summary: "",
    cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 1, nodesReady: 1, pods: 8, namespaces: 4 },
    providers: [], checks: [], problems: [], nodes: [],
  } }));
}

test("Environment keeps the latest successful restore visible after a failure", async ({ page }, info) => {
  const es = info.project.name === "es";
  await mostrarEntornoDeCluster(page);
  await page.route("**/api/environment/restore-drills", (route) => route.fulfill({ json: [{
    app: "restore-fixture",
    lastAttempt: {
      backup: "backup-second", result: "data_mismatch",
      startedAt: "2026-12-05T19:00:00Z", finishedAt: "2026-12-05T19:00:42Z",
    },
    lastSuccess: {
      backup: "backup-first", result: "verified",
      startedAt: "2026-12-04T19:00:00Z", finishedAt: "2026-12-04T19:00:31Z",
    },
  }] }));
  await page.route("**/api/environment/restore-drills/targets", (route) => route.fulfill({ json: ["restore-fixture"] }));
  await page.route("**/api/environment/restore-drills/12", (route) => route.fulfill({ json: {} }));
  await page.route("**/api/environment/restore-drills", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    expect(route.request().postDataJSON()).toEqual({ app: "restore-fixture" });
    return route.fulfill({ status: 202, json: { id: 12 } });
  });
  await page.goto("/environment");
  await page.locator("#conexion-respaldos").click();
  const panel = page.getByRole("region", { name: es ? "Ensayos de restauración" : "Restore drills" });
  await expect(panel.getByText(es ? "Los datos restaurados no pasaron la verificación" : "Restored data did not pass verification")).toBeVisible();
  await expect(panel.getByText(es ? "Restauración verificada" : "Restoration verified", { exact: true })).toBeVisible();
  await expect(panel.getByText("backup-second", { exact: true })).toBeVisible();
  await expect(panel.getByText("backup-first", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: es ? "Probar restauración" : "Test a restoration" }).click();
  await expect(panel.getByRole("status")).toHaveText(es ? "Ensayo de restauración #12 en cola." : "Restore drill #12 queued.");
});

test("Environment queues a restore in Postgres and shows a duplicate request conflict", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await mostrarEntornoDeCluster(page);
  // Show an unrelated completed attempt for the same database while the
  // request created by this test is still pending in the real API.
  await page.route("**/api/environment/restore-drills", (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    return route.fulfill({ json: [{ lastAttempt: {
      id: "unrelated-attempt", backup: "other-backup", result: "restore_failed",
      startedAt: "2026-12-05T19:00:00Z", finishedAt: "2026-12-05T19:00:42Z",
    } }] });
  });
  await page.goto("/environment");
  await page.locator("#conexion-respaldos").click();
  const panel = page.getByRole("region", { name: es ? "Ensayos de restauración" : "Restore drills" });
  const button = panel.getByRole("button", { name: es ? "Probar restauración" : "Test a restoration" });
  const clickAndReadResponse = () => Promise.all([
    page.waitForResponse((response) => new URL(response.url()).pathname === "/api/environment/restore-drills"
      && response.request().method() === "POST"),
    button.click(),
  ]).then(([response]) => response);

  const queued = await clickAndReadResponse();
  expect(queued.status()).toBe(202);
  const { id } = await queued.json();
  const queuedMessage = es ? `Ensayo de restauración #${id} en cola.` : `Restore drill #${id} queued.`;
  try {
    expect(id).toBeGreaterThan(0);
    await expect(panel.getByText("other-backup", { exact: true })).toBeVisible();
    await expect(panel.getByRole("status")).toHaveText(queuedMessage);

    const duplicate = await clickAndReadResponse();
    expect(duplicate.status()).toBe(409);
    const { error } = await duplicate.json();
    expect(error).toBeTruthy();
    await expect(panel.locator(".alert")).toHaveText(error);
    await expect(panel.getByRole("status")).toHaveText(queuedMessage);
  } finally {
    const finished = await page.request.post("/e2e/restore-drills/finish");
    expect(finished.status()).toBe(204);
  }

  await expect(panel.getByRole("status")).toHaveText(es
    ? `Ensayo de restauración #${id}: Restauración verificada`
    : `Restore drill #${id}: Restoration verified`);

  const history = await page.request.get("/api/environment/restore-drills");
  expect(history.ok()).toBe(true);
  expect(await history.json()).toEqual(expect.arrayContaining([
    expect.objectContaining({ lastAttempt: expect.objectContaining({ id: `request-${id}`, result: "verified" }) }),
  ]));
  expect(problemas).toEqual([]);
});
