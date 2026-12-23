import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// «What runs there» on an app's releases: the ConfigMaps outside git by name; a permission that is missing said in words,
// with the rest still there and without claiming that everything is in git; and the cluster's certificate, with k3s's
// steps from the day it asks for attention. The app is one nueva-app.spec.ts made in this language (it runs before).
async function unaApp(page: Page, idioma: string): Promise<string> {
  const app = ((await (await page.request.get("/api/apps")).json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}

const dentroDe = (dias: number) => new Date(Date.now() + dias * 86400_000 + 3600_000).toISOString();

test("what runs there: a missing permission in words, and the certificate as in Environment", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = await unaApp(page, info.project.name);
  let ambiente: object = {}, vence = dentroDe(100), dias = 100;
  await page.route(`**/api/apps/${app}/corre`, (r) => r.fulfill({ json: {
    donde: "cluster", destino: "ejemplo/tienda",
    ambientes: [{ ambiente: "produccion", donde: "cluster", espacio: app, nuestros: 4, ...ambiente }],
    avisos: [{ tipo: "certificado", nivel: dias < 30 ? "urgente" : "atencion", vence, dias, k3s: true }],
  } }));
  await page.setViewportSize({ width: 390, height: 844 });
  const seccion = page.getByRole("region", { name: es ? "Lo que corre ahí" : "What runs there" });
  const todoEnGit = es ? "todo en git" : "all in git";
  const falta = es ? "falta un permiso" : "permission missing";

  // The permission is missing: which kind, who gives it, and the rest still shows.
  ambiente = {
    ajenos: [{ tipo: "CronJob", nombre: "limpieza", detalle: "0 3 * * *" }],
    sinLeer: [{ tipo: "ConfigMap", permiso: true }, { tipo: "Job", error: "busy" }],
  };
  await page.goto(`/apps/${app}/releases`);
  await expect(seccion).toContainText(falta);
  await expect(seccion).toContainText(es ? "no tiene permiso del clúster para listar: ConfigMap." : "does not have the cluster's permission to list: ConfigMap.");
  await expect(seccion).toContainText("make deploy");
  await expect(seccion).toContainText(es ? "Job: esta vez no se pudo leer (busy)." : "Job: could not be read this time (busy).");
  await expect(seccion).toContainText("«limpieza»");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // At 100 days on k3s it asks for attention, and a restart renews it.
  await expect(seccion).toContainText(es ? "en 100 días" : "in 100 days");
  await seccion.getByRole("button", { name: es ? "Cómo renovarlo" : "How to renew it" }).click();
  await expect(seccion).toContainText(es ? "menos de 120 días" : "within 120 days");

  // Nothing else outside git, but one kind unknown: it does not say that everything is in git.
  ambiente = { sinLeer: [{ tipo: "ConfigMap", permiso: true }] };
  await page.reload();
  await expect(seccion).toContainText(falta);
  await expect(seccion).not.toContainText(todoEnGit);

  // With the permission: the ConfigMap by name, without Adopt. An expired certificate says so.
  ambiente = { ajenos: [{ tipo: "ConfigMap", nombre: "a-mano" }] };
  vence = dentroDe(-3); dias = -3;
  await page.reload();
  await expect(seccion).toContainText("ConfigMap «a-mano»");
  await expect(seccion).not.toContainText(falta);
  await expect(seccion.getByRole("button", { name: es ? "Adoptar al proyecto" : "Adopt into the project" })).toHaveCount(0);
  await expect(seccion).toContainText(es ? "El certificado del clúster venció el" : "The cluster's certificate expired on");

  ambiente = {};
  await page.reload();
  await expect(seccion).toContainText(todoEnGit);
  expect(problemas).toEqual([]);
});
