import { test, expect } from "./vigia";

const sha = "abcdef0123456789abcdef0123456789abcdef01";
const now = new Date().toISOString();
const run = (id: number) => ({
  id, appId: 1, sha: id === 701 ? sha : "abcdef0" + "9".repeat(33), branch: "main", event: "push",
  deploy: false, status: "succeeded", message: "", createdAt: now, startedAt: now, finishedAt: now,
  steps: [{ id: "api:test", service: "api", kind: "test", status: "succeeded", dependsOn: [], startedAt: now, finishedAt: now }],
});

test.beforeEach(async ({ page }) => {
  await page.route("**/api/apps/tienda", r => r.fulfill({ json: {
    id: 1, name: "tienda", defaultBranch: "main", repo: "example/tienda", role: "guest", spec: { services: [] }, status: { phase: "Healthy" },
  } }));
  await page.route("**/api/apps/tienda/runs", r => r.fulfill({ json: [run(702), run(701)] }));
  await page.route("**/api/apps/tienda/mesa", r => r.fulfill({ json: { lines: [] } }));
  await page.route("**/api/apps/tienda/branch-kinds", r => r.fulfill({ json: { github: true, branches: { main: { kind: "main" } } } }));
  await page.route("**/api/apps/tienda/events", r => r.fulfill({ status: 204 }));
  for (const id of [701, 702]) {
    await page.route(`**/api/runs/${id}`, r => r.fulfill({ json: run(id) }));
    await page.route(`**/api/runs/${id}/events`, r => r.fulfill({ status: 204 }));
    await page.route(`**/api/runs/${id}/fijadas`, r => r.fulfill({ json: { fijadas: [] } }));
    await page.route(`**/api/runs/${id}/steps/*/log`, r => r.fulfill({
      contentType: "text/plain", body: id === 701 ? "701 long log from the previous run" : "702 short",
    }));
  }
});

test("the next run owns its log and a failed security lookup never inherits a clean review", async ({ page }, info) => {
  const clean = { detenida: false, revisado: ["demo"], hallazgos: [], noRevisado: [], cuando: now };
  await page.route("**/api/runs/701/seguridad", r => r.fulfill({ json: { runId: 701, revision: clean } }));
  let attempts = 0;
  await page.route("**/api/runs/702/seguridad", r => {
    expect(r.request().method()).toBe("GET");
    if (++attempts === 1) return r.fulfill({ status: 503, json: { error: "unavailable" } });
    if (attempts === 2) return r.fulfill({ json: { runId: 701, revision: clean } });
    return r.fulfill({ json: { runId: 702, revision: null } });
  });
  await page.goto("/apps/tienda/runs/701");
  const log = page.locator(".ejecucion-registro");
  await expect(log).toContainText("701 long");
  await expect(page.locator("#seguridad.seguridad-limpia")).toContainText("demo");
  // Change route without a full document load, as browser history does.
  await page.evaluate(() => {
    history.pushState({ idx: 1, key: "next" }, "", "/apps/tienda/runs/702");
    window.dispatchEvent(new PopStateEvent("popstate", { state: history.state }));
  });
  await expect(page.locator("main h1")).toContainText("702");
  await expect(log).toContainText("702 short");
  await expect(log).not.toContainText("701 long");
  const review = page.locator("#seguridad");
  await expect(review.locator('[role="alert"]')).toContainText("702");
  await expect(page.locator(".seguridad-limpia")).toHaveCount(0);
  const retry = review.getByRole("button");
  await retry.click();
  await expect.poll(() => attempts).toBe(2);
  await expect(review.locator('[role="alert"]')).toContainText("702");
  await retry.click();
  await expect(review).toContainText(info.project.name === "es" ? "no tiene una revisión" : "no security review");
  await expect(retry).toHaveCount(0);
  expect(attempts).toBe(3);
});

test("both lists find the older run by number and full SHA even when the short hashes match", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/apps/tienda/runs");
  const input = page.locator(".ramas-buscar");
  for (const term of ["701", "#701", sha.toUpperCase(), sha.slice(0, 12)]) {
    await input.fill(term);
    const results = page.locator(".ramas-fila button").filter({ hasText: "701" });
    await expect(results).toHaveCount(1);
    await expect(page.locator(".ramas-fila button").filter({ hasText: "702" })).toHaveCount(0);
  }
  await page.locator(".ramas-vista button").last().click();
  for (const term of [sha, "#701", "701"]) {
    await input.fill(term);
    await expect(page.locator(".app-vista tbody tr td:first-child")).toHaveText(["701"]);
  }
  await input.fill("abcdef0");
  await expect(page.locator(".app-vista tbody tr")).toHaveCount(2);
  await input.fill("#701");
  await page.locator(".ramas-vista button").first().click();
  await page.locator(".ramas-fila button").filter({ hasText: "701" }).click();
  await expect(page).toHaveURL(/\/runs\/701$/);
});
