import { test, expect } from "./vigia";

test("Environment keeps the latest successful restore visible after a failure", async ({ page }, info) => {
  const es = info.project.name === "es";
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
