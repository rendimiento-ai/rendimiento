import type { Page } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { test, expect } from "./vigia";

// A mixed notebook is needed even when the test server has not shipped an app yet.
async function openReport(page: Page, es: boolean) {
  const apps = await (await page.request.get("/api/apps")).json();
  const app = apps[0].name;
  const at = "2026-01-20T10:30:00Z";
  const item = { at, title: "PRIVATE TITLE", branch: "private-branch", by: "private-author", reason: "private-reason" };
  await page.route(`**/api/apps/${app}/libreta`, route => route.fulfill({ json: {
    github: true, defaultBranch: "main", items: [
      { ...item, source: "encargo", id: 1, status: "integrado", release: 16 },
      { ...item, source: "ruta", id: 2, status: "publicado", release: 15 },
      { ...item, source: "renovate", id: 3, status: "publicado", release: 15 },
      { ...item, source: "ruta", id: 4, status: "hecho" },
    ],
  } }));
  await page.goto(`/apps/${app}/libreta`);
  await page.getByRole("button", { name: es ? "Informe de cambios" : "Change report", exact: true }).press("Enter");
  const report = page.locator(".libreta-informe");
  await expect(report).toBeVisible();
  return report;
}

test("[encargo 199.1] download only the reviewed notebook sections", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const report = await openReport(page, es);
  const preview = report.locator("pre");
  await expect(preview).toContainText(es ? "Un pedido se integró" : "One request was merged");
  await expect(preview).toContainText(es ? "Se publicaron 2 pedidos" : "2 requests shipped");
  await expect(report.locator("option")).toHaveCount(2);
  await report.locator("select").selectOption("15");
  await expect(preview).not.toContainText(es ? "se integró" : "was merged");
  await expect(preview).toContainText(es ? "Versiones verificadas: 1" : "Verified releases: 1");
  await page.locator(".libreta-filtros input").uncheck();
  await expect(preview).toContainText(es ? "Pedidos en este informe: 1" : "Requests in this report: 1");
  const boxes = report.getByRole("checkbox");
  await boxes.nth(1).uncheck();
  await boxes.nth(2).uncheck();
  const save = report.getByRole("button");
  await expect(save).toBeDisabled();
  await boxes.first().check();
  await boxes.last().check();
  await report.locator("textarea").first().fill("Mapa de México");
  await report.locator("textarea").last().fill("Texto que se excluye");
  await boxes.last().uncheck();
  const downloading = page.waitForEvent("download");
  await save.click();
  const file = await downloading;
  expect(file.suggestedFilename()).toMatch(/\.md$/);
  const text = await readFile(await file.path(), "utf8");
  expect(text).toEqual(await preview.textContent());
  expect(text).toContain("Mapa de México");
  expect(text).toContain(es ? "Fuente:" : "Source:");
  expect(text.match(/^## .+$/gm)).toEqual([es ? "## Qué se construyó" : "## What was built"]);
  expect(text).not.toMatch(/private|Texto que se excluye/i);
  expect(problemas).toEqual([]);
});

test("[encargo 199.2] a fresh install downloads locally without a report destination", async ({ page, problemas }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark" });
  const report = await openReport(page, info.project.name === "es");
  const sent: string[] = [];
  const origin = new URL(page.url()).origin;
  page.on("request", request => {
    const url = new URL(request.url());
    if (url.protocol === "blob:" || url.protocol === "data:") return;
    if (url.origin !== origin || request.url().includes("only-local") || request.postData()?.includes("only-local")) sent.push(url.pathname);
  });
  await report.getByRole("textbox").fill("only-local");
  const downloading = page.waitForEvent("download");
  await report.getByRole("button").click();
  const file = await downloading;
  expect(file.url()).toMatch(/^blob:/);
  expect(await readFile(await file.path(), "utf8")).toContain("# only-local");
  expect(sent).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(problemas).toEqual([]);
});
