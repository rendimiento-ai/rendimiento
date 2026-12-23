import { test, expect } from "./vigia";

// How long an app's previews.speed paths take in a pull request's copy, on its card (Ruta 294), on a phone: slower only
// when it is past what the default branch varies by itself, «cannot be known yet» while that one has few measurements,
// and what can be done. The test server makes no copies, so the app's previews and copies are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const copia = (pull: number, speed: object) => ({
  name: `app-pr-${pull}`, pull, title: `Cambio ${pull}`, url: `https://app-pr-${pull}.example.com`, branch: `cambio-${pull}`, run: 990300 + pull, health: "Healthy",
  tests: { passed: 4, total: 4 }, speed, memoryMiB: 100, memoryFrom: "usage", madeAt: hace(86400), pushedAt: hace(3600), deletesOn: hace(-86400),
});
const ruta = (path: string, state: string, mas: object) => ({ path, state, p50: 100, p95: 140, errors: 0, samples: 30, from: 90, to: 120, main: 5, ...mas });

test("a copy's card says how long its paths take beside the default branch", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = ((await (await page.request.get("/api/apps")).json()) as { name: string; defaultBranch: string }[]).find((a) => a.name.endsWith(`-${info.project.name}`))!;
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  const main = app.defaultBranch;
  await page.route(`**/api/apps/${app.name}`, async (r) => {
    const res = await r.fetch();
    const a = await res.json();
    await r.fulfill({ response: res, json: { ...a, role: "admin", spec: { ...a.spec, previews: { max: 5, speed: ["/", "/api/precios"] } } } });
  });
  await page.route(`**/api/apps/${app.name}/copias`, (r) => r.fulfill({ json: {
    previews: { keep: 7, max: 5, data: "empty", maxKeep: 30, extend: 3 }, where: "cluster", gone: [], memoryMiB: 500, memoryFrom: "usage",
    live: [
      copia(41, { minMain: 5, paths: [
        ruta("/api/precios", "slower", { p50: 180, p95: 1250, errors: 2, error: "HTTP 500" }),
        ruta("/", "same", { p50: 4.5, from: 4, to: 5.2 }),
        ruta("/nueva-ruta-con-un-nombre-muy-largo-para-un-telefono/precios-y-existencias", "new", { from: 0, to: 0, main: 0 }),
      ] }),
      copia(42, { minMain: 5, mainNote: "no hubo lugar", paths: [ruta("/api/precios", "unknown", { main: 2 }), ruta("/rota", "failed", { p50: 0, p95: 0, errors: 30, error: "HTTP 404" })] }),
      copia(43, { minMain: 5, note: "la copia no quedó sana" }),
      copia(44, { minMain: 5, pending: true }),
      { ...copia(0, {}), name: "app-seco-990100", pull: undefined, speed: undefined, short: true, run: 990100, branch: main },
    ],
  } }));
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/apps/${app.name}/caminos`);

  const lenta = page.locator("#copia-41").getByRole("group", { name: es ? "Velocidad" : "Speed" });
  const fila = lenta.getByRole("listitem");
  await expect(fila.nth(0)).toContainText(es ? `/api/precios es más lenta: tarda 180 ms; en ${main}, entre 90 y 120 ms.` : `/api/precios is slower: it takes 180 ms; on ${main}, between 90 and 120 ms.`);
  await expect(fila.nth(0)).toContainText(es ? "Falló 2 de 30 veces (HTTP 500)." : "It failed 2 of 30 times (HTTP 500).");
  await expect(fila.nth(0)).toContainText(es ? "hasta 1.3 s" : "up to 1.3 s");
  await expect(fila.nth(1)).toContainText(es ? `/ tarda 4.5 ms; en ${main}, entre 4 y 5.2 ms.` : `/ takes 4.5 ms; on ${main}, between 4 and 5.2 ms.`);
  await expect(fila.nth(2)).toContainText(es ? `${main} no la responde` : `${main} does not answer it`);
  await expect(lenta).toContainText(es ? "Revise qué cambió esta rama ahí" : "Look at what this branch changed there");
  await expect(lenta).toContainText(es ? "No impide integrar." : "It does not stop merging.");

  const pocas = page.locator("#copia-42").getByRole("group", { name: es ? "Velocidad" : "Speed" });
  await expect(pocas).toContainText(es ? "Aún no se puede saber" : "cannot be known yet");
  await expect(pocas).toContainText(es ? "2 de las 5 veces" : "2 of the 5 times");
  await expect(pocas).toContainText(es ? `${main} no se pudo medir la última vez: no hubo lugar.` : `${main} could not be measured the last time: no hubo lugar.`);
  await expect(pocas).toContainText(es ? "/rota no respondió bien (HTTP 404)." : "/rota did not answer well (HTTP 404).");
  await expect(pocas).not.toContainText(es ? "Revise qué cambió" : "Look at what");
  await expect(page.locator("#copia-43")).toContainText(es ? "Velocidad: no se midió: la copia no quedó sana. No cambia nada más." : "Speed: not measured: la copia no quedó sana. It changes nothing else.");
  await expect(page.locator("#copia-44")).toContainText(es ? "Velocidad: aún sin medir" : "Speed: not measured yet");
  await expect(page.locator(".copias-card.corta")).toContainText(es ? `Aquí se mide ${main}` : `${main} is being measured here`);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await page.locator("#copia-41").screenshot({ path: info.outputPath("velocidad.png") });
  expect(problemas).toEqual([]);
});
