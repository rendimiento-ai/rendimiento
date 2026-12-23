import { test, expect } from "./vigia";

// What is hard to use on an app's previews.usability pages in a pull request's copy, on its card (Ruta 294), on a phone:
// only what the branch brought, where each thing is on the page's picture, and what can be done. The test server makes no
// copies, so the app's previews and copies are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const copia = (pull: number, usability: object) => ({
  name: `app-pr-${pull}`, pull, title: `Cambio ${pull}`, url: `https://app-pr-${pull}.example.com`, branch: `cambio-${pull}`, run: 990400 + pull, health: "Healthy",
  tests: { passed: 4, total: 4 }, usability, memoryMiB: 100, memoryFrom: "usage", madeAt: hace(86400), pushedAt: hace(3600), deletesOn: hace(-86400),
});
const pagina = (path: string, width: number, mas: object) => ({ path, width, findings: [], old: 0, known: true, ...mas });

test("a copy's card says what is hard to use on its pages, and where", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const app = ((await (await page.request.get("/api/apps")).json()) as { name: string; defaultBranch: string }[]).find((a) => a.name.endsWith(`-${info.project.name}`))!;
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  const main = app.defaultBranch;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.setContent(`<body style="margin:0;font:16px sans-serif"><h1>Precios</h1><button style="position:absolute;left:340px;top:100px;width:30px;height:30px">×</button><p style="margin-top:120px;color:#aaa">Pagar en línea</p></body>`);
  const foto = await page.screenshot({ type: "jpeg", quality: 60 });
  await page.route(`**/api/apps/${app.name}`, async (r) => {
    const res = await r.fetch();
    const a = await res.json();
    await r.fulfill({ response: res, json: { ...a, role: "admin", spec: { ...a.spec, previews: { max: 5, usability: ["/", "/precios"] } } } });
  });
  let pedidas = 0;
  await page.route(`**/api/apps/${app.name}/copias/51/capturas/9?*`, (r) => { pedidas++; return r.fulfill({ contentType: "image/jpeg", body: foto }); });
  await page.route(`**/api/apps/${app.name}/copias`, (r) => r.fulfill({ json: {
    previews: { keep: 7, max: 5, data: "empty", maxKeep: 30, extend: 3 }, where: "cluster", gone: [], memoryMiB: 400, memoryFrom: "usage",
    live: [
      copia(51, { look: 9, pages: [
        pagina("/precios", 390, { height: 844, picture: true, old: 2, findings: [
          { rule: "small", what: "Cerrar", detail: "30×30", x: 340, y: 100, w: 30, h: 30 },
          { rule: "contrast", what: "Pagar en línea", detail: "2.3/4.5", x: 0, y: 188, w: 390, h: 18 },
          { rule: "wide", what: "tabla", detail: "318", x: 8, y: 240, w: 700, h: 40 },
        ] }),
        pagina("/precios", 1280, {}),
        pagina("/lista", 1280, { findings: Array.from({ length: 11 }, (_, i) => ({ rule: "tiny", what: `Fila ${i + 1}`, detail: "10", x: 0, y: i * 20, w: 90, h: 12 })) }),
        pagina("/cuenta", 390, { ended: "/entrar", new: true, findings: [{ rule: "name", what: "button.menu", x: 0, y: 0, w: 48, h: 48 }] }),
        pagina("/rota", 390, { error: "timeout" }),
      ] }),
      copia(52, { mainNote: "no hubo lugar", pages: [pagina("/", 390, { known: false, findings: [{ rule: "tiny", what: "Aviso", detail: "9", x: 0, y: 0, w: 48, h: 48 }] })] }),
      { ...copia(53, { note: "la copia no quedó sana" }), dataNote: "datos falló: no hay tabla" },
      copia(54, { pending: true }),
    ],
  } }));
  await page.goto(`/apps/${app.name}/caminos`);

  const una = page.locator("#copia-51").getByRole("group", { name: es ? "Usabilidad" : "Usability" });
  await expect(una).toContainText(es ? "/precios, en un teléfono: 3 cosas." : "/precios, on a phone: 3 things.");
  await expect(una).toContainText(es ? `${main} ya tenía 2.` : `${main} already had 2.`);
  await expect(una).toContainText(es ? "«Cerrar» es pequeño para un dedo: 30×30 px" : "«Cerrar» is small for a finger: 30×30 px");
  await expect(una).toContainText(es ? "su contraste es 2.3 y necesita 4.5" : "its contrast is 2.3, and it needs 4.5");
  await expect(una).toContainText(es ? "318 px más ancha que la pantalla" : "318 px wider than the screen");
  await expect(una).toContainText(es ? "/precios, en una computadora: nada nuevo." : "/precios, on a computer: nothing new.");
  await expect(una).toContainText(es ? "Terminó en /entrar" : "It ended at /entrar");
  await expect(una).toContainText(es ? "/rota, en un teléfono: no se pudo revisar (tardó demasiado en abrir)." : "/rota, on a phone: it could not be looked at (it took too long to open).");
  await expect(una).toContainText(es ? "No impide integrar." : "It does not stop merging.");

  // Many on a page: the first ones, and the rest when asked for.
  await expect(una.getByText("«Fila 8»")).toBeVisible();
  await expect(una.getByText("«Fila 9»")).toBeHidden();
  await una.getByText(es ? "3 más" : "3 more").click();
  await expect(una.getByText("«Fila 11»")).toBeVisible();

  // Its picture comes only when asked for, with a number on each thing.
  expect(pedidas).toBe(0);
  await una.getByText(es ? "Ver dónde" : "See where").click();
  const img = una.getByRole("img");
  await expect(img).toBeVisible();
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(390);
  await expect(una.locator(".hallazgo")).toHaveCount(3);
  expect(await una.locator(".hallazgo").first().evaluate((e) => getComputedStyle(e).borderRadius)).toBe("0px");
  const caja = (await una.locator(".hallazgo").first().boundingBox())!, marco = (await una.locator(".copias-foto").boundingBox())!;
  expect(Math.abs((caja.x - marco.x) / marco.width - 340 / 390)).toBeLessThan(0.02);
  expect(Math.abs((caja.y - marco.y) / marco.height - 100 / 844)).toBeLessThan(0.02);

  const dos = page.locator("#copia-52");
  await expect(dos).toContainText(es ? `Aún no se sabe cuáles de estas ya tenía ${main}.` : `Which of these ${main} already had is not known yet.`);
  await expect(dos).toContainText(es ? `${main} no se pudo revisar la última vez: no hubo lugar.` : `${main} could not be looked at the last time: no hubo lugar.`);
  await expect(page.locator("#copia-53")).toContainText(es ? "Usabilidad: no se revisó: la copia no quedó sana." : "Usability: not looked at: la copia no quedó sana.");
  await expect(page.locator("#copia-53")).toContainText(es ? "Sus datos de muestra no se cargaron, así que sus páginas pueden estar vacías: datos falló: no hay tabla." : "Its sample data was not loaded, so its pages may be empty: datos falló: no hay tabla.");
  await expect(page.locator("#copia-54")).toContainText(es ? "Usabilidad: aún sin revisar" : "Usability: not looked at yet");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await page.locator("#copia-51").screenshot({ path: info.outputPath("usabilidad.png") });
  expect(problemas).toEqual([]);
});
