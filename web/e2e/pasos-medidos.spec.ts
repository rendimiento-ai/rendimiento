import { test, expect } from "./vigia";

// What an app's steps use (encargo 189), on its Runs tab: what each asks for, used and would ask for, and what it
// says while there are too few runs or no metrics. The test server runs nothing, so the answers are the browser's own.
const GI = 1024 ** 3;
const r = (pide: number, uso: number, pediria: number, porque: string) => ({ pide, uso, pediria, porque });
const pasos = [
  { paso: "api:test", arch: "arm64", necesita: 6, buenas: 20, cpu: r(1000, 900, 1080, "uso"), memoria: r(GI, 2 * GI, 3 * GI, "memoria") },
  { paso: "web:test", arch: "arm64", necesita: 6, buenas: 3, cpu: r(250, 200, 250, "aprendiendo"), memoria: r(GI / 4, GI / 8, GI / 4, "aprendiendo") },
  { paso: "humo:task", necesita: 6, buenas: 0, cpu: r(100, 0, 100, "aprendiendo"), memoria: r(GI / 4, 0, GI / 4, "aprendiendo") },
];

test("what an app's steps use and would ask for", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const apps = (await (await page.request.get("/api/apps")).json()) as { name: string }[];
  const name = apps.find((a) => a.name.endsWith(`-${info.project.name}`))?.name;
  expect(name, "an app made by nueva-app.spec.ts").toBeTruthy();
  let medida: object = { metricas: true, pasos };
  await page.route(`**/api/apps/${name}/runs`, (x) => x.fulfill({
    json: [{ id: 990201, appId: 1, sha: "0123456789abcdef", branch: "main", event: "push", deploy: true, status: "succeeded", message: "", createdAt: new Date().toISOString() }],
  }));
  await page.route(`**/api/apps/${name}/medida`, (x) => x.fulfill({ json: medida }));
  await page.goto(`/apps/${name}/runs`);
  const seccion = page.getByRole("region", { name: es ? "Lo que usan sus pasos" : "What its steps use" });
  const filas = seccion.getByRole("listitem");
  await expect(filas).toHaveCount(3);
  await expect(seccion).toContainText(es ? "Esto solo informa" : "This only informs");
  await expect(filas.nth(0)).toContainText(es ? "pide 1; usó 0.9 en sus últimas 20 ejecuciones buenas; pediría 1.1." : "asks for 1; used 0.9 in its last 20 good runs; would ask for 1.1.");
  await expect(filas.nth(0)).toContainText(es ? "pediría 3 GiB. Se quedó sin memoria." : "would ask for 3 GiB. It ran out of memory.");
  await expect(filas.nth(1)).toContainText(es ? "lleva 3 de las 6 ejecuciones buenas" : "3 of the 6 good runs");
  await expect(filas.nth(1)).not.toContainText(es ? "pediría" : "would ask");
  await expect(filas.nth(2)).toContainText(es ? "Todavía sin medir." : "Not measured yet.");
  if (process.env.FOTOS) await seccion.screenshot({ path: `${process.env.FOTOS}/medida-${info.project.name}.png` });
  // On a phone nothing sticks out.
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await seccion.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  if (process.env.FOTOS) await seccion.screenshot({ path: `${process.env.FOTOS}/medida-tel-${info.project.name}.png` });

  // Without a metrics store, it says so.
  medida = { metricas: false, pasos: pasos.slice(2) };
  await page.reload();
  await expect(seccion).toContainText("METRICS_URL");
  expect(problemas).toEqual([]);
});
