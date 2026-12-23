import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The rungs of a run: there when a step waits for one, absent when every
// step runs on every push. The test server runs nothing, so the run is the
// browser's own.
const id = 990173;
const at = new Date(Date.now() - 60_000).toISOString();

async function abrir(page: Page, peldano: number, steps: object[]) {
  const run = { id, appId: 1, sha: "0123456789abcdef", branch: "precios", event: "push", deploy: false, status: "succeeded", message: "", peldano, createdAt: at, startedAt: at, finishedAt: at, steps };
  await page.route(`**/api/runs/${id}`, (r) => r.fulfill({ json: run }));
  await page.route(`**/api/runs/${id}/events`, (r) => r.fulfill({ status: 200, contentType: "text/event-stream", body: ": nada\n\n" }));
  await page.goto(`/apps/una-escalera/runs/${id}`);
  await expect(page.locator("section.pasos")).toBeVisible();
}
const paso = (name: string, extra: object = {}) => ({ id: name, service: name.split(":")[0], kind: "test", dependsOn: [], status: "succeeded", startedAt: at, finishedAt: at, ...extra });

test("no rungs when every step runs on every push", async ({ page }) => {
  await abrir(page, 1, [paso("web:test"), paso("web:build", { kind: "build", desde: 1 })]);
  await expect(page.locator(".escalera")).toHaveCount(0);
});

test("the rungs when a step waits for one, and once it ran", async ({ page }, info) => {
  const es = info.project.name === "es";
  await abrir(page, 1, [paso("web:test"), paso("e2e:task", { kind: "task", status: "waiting", desde: 3, startedAt: undefined, finishedAt: undefined })]);
  const escalera = page.locator(".escalera");
  await expect(escalera.locator(".escalera-peldano")).toHaveCount(4);
  await expect(escalera.locator(".escalera-peldano.on")).toHaveCount(1);
  await expect(escalera).toContainText(es ? "Esperan «Lista para integrar»: e2e:task" : "Waiting for «Ready to integrate»: e2e:task");
  await abrir(page, 3, [paso("web:test"), paso("e2e:task", { kind: "task", desde: 3 })]);
  await expect(escalera.locator(".escalera-peldano.on")).toHaveCount(3);
});
