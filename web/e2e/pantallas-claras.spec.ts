import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// Three pages that say what to do before anything else, on a phone and on a computer: an app's branches step by step
// (Roads), with what its live copy does now; the findings of its security review by what fixes them; and the open
// advisories by package. The test server has none of it, so the data is the browser's own; the app is one
// nueva-app.spec.ts made in this language (this file runs after it). FOTOS=<folder> keeps pictures.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const corrida = (id: number, status: string, at: number, extra: object = {}) => ({ id, sha: String(id).padEnd(40, "a"), status, at: hace(at), ...(status === "running" ? {} : { end: hace(at - 120) }), ...extra });

const caminos = {
  defaultBranch: "main", from: hace(14 * 86400), to: hace(0),
  main: [corrida(100, "succeeded", 5 * 86400, { release: 41 }), corrida(120, "succeeded", 86400, { release: 42 }), corrida(130, "running", 200)],
  branches: [
    { name: "feature/recibos", pr: 31, title: "Los recibos llegan por correo", state: "open", runs: [corrida(112, "failed", 9000), corrida(113, "succeeded", 7200)] },
    { name: "feature/citas-en-linea", pr: 32, title: "Reservar una cita desde el teléfono", state: "open", runs: [corrida(128, "succeeded", 600)] },
    { name: "arregla-el-pago", title: "", state: "open", runs: [corrida(118, "failed", 3600, { failed: ["web:test"] })] },
    { name: "fotos-mas-ligeras", state: "open", runs: [corrida(119, "succeeded", 4000)] },
    { name: "renovate/react-19.x", pr: 33, title: "Update react to v19", state: "open", runs: [corrida(110, "succeeded", 40000)] },
    { name: "precios", pr: 29, title: "Una página de precios", state: "merged", mergedAt: hace(260), mergeSha: String(130).padEnd(40, "a"), runs: [corrida(126, "succeeded", 900)] },
    { name: "menu", pr: 28, title: "El menú cabe en el teléfono", state: "merged", mergedAt: hace(86500), mergeSha: String(120).padEnd(40, "a"), runs: [corrida(117, "succeeded", 90000)] },
    { name: "intento-viejo", state: "left", runs: [corrida(104, "failed", 6 * 86400)] },
  ],
};
const steps = ["starting", "data", "tests", "measuring", "ready"];
const copia = (pull: number, branch: string, title: string, run: number, extra: object) => ({
  name: `app-pr-${pull}`, pull, title, branch, author: "ana", url: `https://app-pr-${pull}.example.com`, sha: "b".repeat(40), run, health: "Healthy", steps,
  memoryMiB: 210, memoryFrom: "usage", madeAt: hace(300), pushedAt: hace(300), ...extra,
});
const copias = (paso: string) => ({
  previews: { keep: 3, max: 3, data: "seed", maxKeep: 30, extend: 3 }, where: "cluster", gone: [], memoryMiB: 420, memoryFrom: "usage",
  live: [
    copia(31, "feature/recibos", "Los recibos llegan por correo", 113, { step: "ready", tests: { passed: 6, total: 6 } }),
    copia(32, "feature/citas-en-linea", "Reservar una cita desde el teléfono", 128, { step: paso, stepAt: hace(70) }),
  ],
});

const hallazgo = (n: number, paquete: string, version: string, arreglo: string, gravedad: string, extra: object = {}) => ({
  huella: `${paquete}-${n}`, clase: "dependencia", owasp: "A06:2021", gravedad, title: `${paquete} ${version} has a known vulnerability`, reason: `A crafted file makes ${paquete} write outside its folder.`,
  fix: `Update ${paquete} to ${arreglo} or later.`, evidencia: { paquete, version, archivo: "web/package-lock.json", aviso: `GHSA-0000-${paquete.slice(0, 4)}-${n}` }, ...extra,
});
const secreto = (linea: number, extra: object = {}) => ({ huella: `s${linea}`, clase: "secreto", owasp: "A07:2021", gravedad: "critica", title: "A secret in the code: token", reason: "Whoever reads the repository has it.", fix: "Revoke it and make a new one.", evidencia: { archivo: "api/auth.py", linea, muestra: "demo… (17)" }, detiene: true, ...extra });
const pase = { id: 1, huella: "s2", titulo: "A secret in the code: token", reason: "Es de ejemplo", por: "ana", cuando: hace(86400) };
const chicos = ["ws", "glob", "semver", "terser", "uuid", "nanoid", "parse5", "css-what", "image-size"];
const seguridad = {
  runId: 120, pases: [], costos: { dependencia: 40000 },
  revision: {
    detenida: false, cuando: hace(3600), revisado: ["dependencies", "secrets"], noRevisado: [],
    hallazgos: [
      ...Array.from({ length: 22 }, (_, i) => hallazgo(i, "tar", "7.5.24", i === 4 ? "8.0.2" : "8.0.0", i ? "alta" : "critica")),
      ...Array.from({ length: 6 }, (_, i) => hallazgo(i, "postcss", "8.4.49", `8.5.${i + 9}`, "media")),
      ...chicos.map((p, i) => hallazgo(i, p, "1.0.0", "1.0.1", i % 2 ? "media" : "baja")),
      secreto(2, { pase }), secreto(3, { pase }),
    ],
  },
};
const aviso = (id: number, paquete: string, arreglo: string, gravedad: string, apps: string[], estado = "afectada") => ({
  id, aviso: `GHSA-aaaa-${id}`, alias: [`CVE-2026-${id}`], ecosistema: "npm", paquete, rango: `<${arreglo}`, gravedad, resumen: `A crafted input makes ${paquete} hang.`, arreglo, fuente: "osv", estado: "abierto",
  costoMicros: 60000, createdAt: hace(86400), updatedAt: hace(86400), puede: true, listas: 0, retenidas: 0,
  apps: apps.map((app, i) => ({ appId: i + 1, app, version: "1.0.0", archivo: "web/package-lock.json", estado, intentos: 0, updatedAt: hace(3600) })),
});
const avisos = [
  ...Array.from({ length: 22 }, (_, i) => aviso(100 + i, "tar", i === 9 ? "8.0.10" : `8.0.${i % 9}`, i === 3 ? "critica" : "alta", ["tienda"])),
  ...Array.from({ length: 5 }, (_, i) => aviso(200 + i, "undici", `6.28.${i}`, "alta", ["tienda", "agenda"], "arreglando")),
  aviso(300, "semver", "6.3.2", "media", ["agenda"]), aviso(301, "terser", "5.51.3", "baja", ["tienda"]),
];

async function unaApp(page: Page, idioma: string): Promise<string> {
  const r = await page.request.get("/api/apps");
  expect(r.ok()).toBeTruthy();
  const app = ((await r.json()) as { name: string }[]).find((a) => a.name.endsWith(`-${idioma}`));
  expect(app, "an app made by nueva-app.spec.ts").toBeTruthy();
  return app!.name;
}
const conCopias = (page: Page, app: string) => page.route(`**/api/apps/${app}`, async (r) => {
  const res = await r.fetch();
  const a = await res.json();
  await r.fulfill({ response: res, json: { ...a, role: "admin", spec: { ...a.spec, previews: { max: 3 } } } });
});
const foto = async (page: Page, nombre: string) => { if (process.env.FOTOS) await page.screenshot({ path: `${process.env.FOTOS}/${nombre}.png`, fullPage: true }); };
async function cabe(page: Page, ancho: number, botones: string) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(ancho);
  for (const b of await page.locator(botones).all()) if (await b.isVisible()) expect((await b.boundingBox())!.height, await b.innerText()).toBeGreaterThanOrEqual(43.5);
}

for (const ancho of [390, 1280]) {
  test(`Roads says what waits for the person and what its copy does now, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es", app = await unaApp(page, info.project.name);
    let paso = "tests";
    await conCopias(page, app);
    await page.route(`**/api/apps/${app}/caminos`, (r) => r.fulfill({ json: caminos }));
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: copias(paso) }));
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto(`/apps/${app}/caminos`);

    // Three wait for the person, each with its next step; the dependency update is folded apart.
    await expect(page.getByRole("heading", { name: es ? "3 cambios lo esperan" : "3 changes wait for you" })).toBeVisible();
    const usted = page.locator("section[aria-labelledby=viajes-usted]");
    await expect(usted.locator("> .viajes > .viaje")).toHaveCount(3);
    const recibos = usted.locator(".viaje", { hasText: "Los recibos llegan por correo" });
    await expect(recibos.getByRole("link", { name: es ? "Probar la copia" : "Try the copy" })).toHaveAttribute("href", "https://app-pr-31.example.com");
    await expect(usted.locator(".viaje", { hasText: "arregla-el-pago" })).toContainText(es ? "Sus pruebas fallaron en web:test" : "Its tests failed at web:test");
    await expect(usted.locator(".viaje", { hasText: "arregla-el-pago" }).getByRole("link", { name: es ? "Ver qué falló" : "See what failed" })).toHaveAttribute("href", `/apps/${app}/runs/118`);
    await expect(usted.locator(".viaje", { hasText: "fotos-mas-ligeras" }).getByRole("link", { name: es ? "Abrir la solicitud" : "Open the pull request" })).toBeVisible();
    await expect(usted.locator("summary")).toHaveText(es ? "1 actualización de dependencias" : "1 dependency update");

    // On its way by itself: the copy under test, and the merge whose release is not out.
    const va = page.locator("section[aria-labelledby=viajes-va]");
    await expect(va.locator(".viaje")).toHaveCount(2);
    const citas = va.locator(".viaje", { hasText: "Reservar una cita" });
    await expect(citas).toContainText(es ? "están corriendo en la copia" : "running against the copy");
    await expect(va.locator(".viaje", { hasText: "Una página de precios" })).toContainText(es ? "su versión todavía no sale" : "its release is not out yet");
    await expect(page.locator(".caminos-pasos > div > .viajes-mas > summary")).toHaveText(es ? ["Una publicada en las últimas dos semanas", "Una se quedó sin integrar"] : ["One published in the last two weeks", "One left without merging"]);

    // The copy's card says the same step, and moves on without reloading the page.
    const ahora = page.locator("#copia-32 .copia-pasos [aria-current=step]");
    await expect(ahora).toContainText(es ? "Probando" : "Testing");
    await cabe(page, ancho, ".caminos-pasos a.et-boton, .caminos-pasos summary, .caminos-vistas button");
    await foto(page, `caminos-${ancho}`);
    paso = "ready";
    await expect(ahora).toContainText(es ? "Lista" : "All done", { timeout: 15000 });
    await expect(usted.locator("> .viajes > .viaje")).toHaveCount(4);

    // The map is the other view, and it is remembered.
    await page.getByRole("button", { name: es ? "Mapa" : "Road map", exact: true }).click();
    await expect(page.locator(".caminos-stage")).toBeVisible();
    await page.reload();
    await expect(page.locator(".caminos-stage")).toBeVisible();
    expect(problemas).toEqual([]);
  });

  test(`from Roads: ask for a fix, resolve a conflict seeing both sides, and merge, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es", app = await unaApp(page, info.project.name);
    await page.route(`**/api/apps/${app}`, async (r) => {
      const res = await r.fetch();
      const a = await res.json();
      await r.fulfill({ response: res, json: { ...a, role: "admin", autoMerge: true, mergeAny: false, spec: { ...a.spec, previews: { max: 3 } } } });
    });
    await page.route(`**/api/apps/${app}/caminos`, (r) => r.fulfill({ json: caminos }));
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: copias("ready") }));
    await page.route(`**/api/apps/${app}/abiertas`, (r) => r.fulfill({ json: { defaultBranch: "main", dormantDays: 30, ramas: [{ name: "feature/citas-en-linea", sha: "c".repeat(40), pr: 32, conflicts: true, moved: hace(600) }] } }));
    await page.route(`**/api/apps/${app}/choque?*`, (r) => r.fulfill({ json: { files: [{ path: "web/precios.ts", places: [{ line: 42, branch: "return precio * (1 - descuento)", main: "return Math.round(precio)" }], more: 1 }] } }));
    const encargos: Record<string, unknown>[] = [], pedidos: { title: string; body: string; runId: number }[] = [], mandados: number[] = [];
    let integrada = 0;
    await page.route(/\/api\/encargos(\?.*)?$/, async (r) => {
      if (r.request().method() === "GET") return r.fulfill({ json: encargos });
      const p = r.request().postDataJSON() as (typeof pedidos)[number];
      pedidos.push(p);
      const e = { id: 700 + pedidos.length, title: p.title, body: p.body, app, runId: p.runId, status: "pending", createdBy: "ana", byAgent: false, links: [], categoria: "", estimateMicros: 220000, route: "platform", createdAt: hace(0), updatedAt: hace(0) };
      encargos.push(e);
      return r.fulfill({ status: 201, json: e });
    });
    await page.route("**/api/encargos/do", (r) => { mandados.push(...(r.request().postDataJSON() as { ids: number[] }).ids); encargos[0].doNow = true; return r.fulfill({ json: { sent: 1 } }); });
    await page.route("**/api/runs/113", (r) => r.fulfill({ json: { id: 113, app, branch: "feature/recibos", status: "succeeded", steps: [], untested: ["docs/nota.txt"] } }));
    await page.route("**/api/runs/113/merge", (r) => { integrada++; return r.fulfill({ json: { id: 113, approvedBy: "ana" } }); });
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto(`/apps/${app}/caminos`);
    const usted = page.locator("section[aria-labelledby=viajes-usted]");

    // A failed branch: what failed is already written; nothing is sent until the person says so.
    const pago = usted.locator(".viaje", { hasText: "arregla-el-pago" });
    await pago.getByRole("button", { name: es ? "Pedir que lo arreglen" : "Ask for a fix" }).click();
    await expect(pago.getByRole("textbox")).toHaveValue(/web:test/);
    await page.keyboard.press("Escape");
    await expect(pago.getByRole("textbox")).toHaveCount(0);
    expect(pedidos).toHaveLength(0);
    await pago.getByRole("button", { name: es ? "Pedir que lo arreglen" : "Ask for a fix" }).click();
    await pago.getByRole("textbox").fill("Que el botón de pagar aparezca");
    await foto(page, `caminos-arreglo-${ancho}`);
    await pago.getByRole("button", { name: es ? "Pedir el arreglo" : "Ask for the fix" }).click();
    await expect(pago.locator(".viaje-pedido")).toContainText("$0.22");
    expect(pedidos[0].runId).toBe(118);
    expect(pedidos[0].body).toContain("Que el botón de pagar aparezca");
    expect(mandados).toEqual([]);
    await pago.getByRole("button", { name: es ? "Mandarlo al agente" : "Send it to the agent" }).click();
    await expect(pago.locator(".viaje-pedido")).toContainText(es ? "Espera su turno" : "waits its turn");
    expect(mandados).toEqual([701]);

    // A conflict: both sides, and what to keep; it cannot be merged meanwhile.
    const citas = usted.locator(".viaje", { hasText: "Reservar una cita" });
    await expect(citas.getByRole("button", { name: es ? "Integrarla" : "Merge it", exact: true })).toHaveCount(0);
    await citas.getByRole("button", { name: es ? "Resolver el choque" : "Resolve the conflict" }).click();
    await expect(citas.locator("pre")).toHaveText(["return Math.round(precio)", "return precio * (1 - descuento)"]);
    await citas.getByText(es ? "Conservar lo de main" : "Keep main's").click();
    await cabe(page, ancho, ".caminos-pasos .et-boton, .choque-como label");
    await foto(page, `caminos-choque-${ancho}`);
    await citas.getByRole("button", { name: es ? "Que lo resuelva el agente" : "Have the agent resolve it" }).click();
    await expect(citas.locator(".viaje-pedido")).toBeVisible();
    expect(pedidos[1].body).toContain("web/precios.ts");
    expect(pedidos[1].body).toContain(es ? "conserva lo que tiene main" : "keep what main has");

    // Merging asks first, and says what no step tested.
    const recibos = usted.locator(".viaje", { hasText: "Los recibos llegan por correo" });
    await recibos.getByRole("button", { name: es ? "Integrarla" : "Merge it", exact: true }).click();
    await expect(recibos.locator(".viaje-ojo")).toContainText(es ? "Ningún paso probó" : "No step tested");
    expect(integrada).toBe(0);
    await foto(page, `caminos-integrar-${ancho}`);
    await recibos.getByRole("button", { name: es ? "Sí, integrar" : "Yes, merge it" }).click();
    await expect(recibos.locator(".viaje-panel")).toHaveCount(0);
    expect(integrada).toBe(1);
    expect(problemas).toEqual([]);
  });

  // Nothing waits, as in an app whose changes are all in: the page says so, with its free places and the last one published.
  test(`Roads with nothing waiting is not an empty page, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es", app = await unaApp(page, info.project.name);
    await conCopias(page, app);
    await page.route(`**/api/apps/${app}/caminos`, (r) => r.fulfill({ json: { ...caminos, main: caminos.main.slice(0, 2), branches: caminos.branches.filter((b) => b.name === "menu" || b.name.startsWith("renovate/")) } }));
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: { ...copias("ready"), live: [], memoryMiB: 0 } }));
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto(`/apps/${app}/caminos`);
    await expect(page.getByRole("heading", { name: es ? "Ningún cambio lo espera" : "No change waits for you" })).toBeVisible();
    await expect(page.getByText(es ? "Está al día" : "You are up to date")).toBeVisible();
    await expect(page.getByRole("link", { name: es ? "Que se abran solas" : "Have them opened by themselves" })).toHaveAttribute("href", `/apps/${app}/settings`);
    await expect(page.locator(".viaje", { hasText: "Update react to v19" })).toBeVisible();
    await expect(page.locator(".copias-libre")).toHaveCount(3);
    await expect(page.locator("section[aria-labelledby=viajes-ultima] .viaje")).toContainText("El menú cabe en el teléfono");
    await cabe(page, ancho, ".caminos-pasos .et-boton, .caminos-pasos summary, .caminos-titular a");
    await foto(page, `caminos-nada-${ancho}`);
    expect(problemas).toEqual([]);
  });

  // Several branches in one copy: which ones, what was left out and why, how their run goes, and their copy.
  test(`trying several branches together, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es", app = await unaApp(page, info.project.name);
    await conCopias(page, app);
    const ramas = [{ branch: "feature/recibos", pull: 31, title: "Los recibos llegan por correo", sha: "a" }, { branch: "fotos-mas-ligeras", sha: "b" }, { branch: "precios-nuevos", pull: 34, title: "Precios nuevos", sha: "c", out: "other", with: "feature/recibos" }];
    const can = [...ramas.map(({ branch, pull, title }) => ({ branch, pull, title })), { branch: "renovate/react-19.x", pull: 33, title: "Update react to v19", deps: true }];
    let now: object | undefined, pedidas: string[] = [], quitadas = 0;
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: copias("ready") }));
    await page.route(`**/api/apps/${app}/juntas`, async (r) => {
      if (r.request().method() === "DELETE") { quitadas++; now = undefined; return r.fulfill({ status: 204 }); }
      if (r.request().method() === "POST") {
        pedidas = r.request().postDataJSON().branches;
        now = { pull: 900007, run: 140, status: "running", branches: ramas, by: "ana", at: new Date().toISOString() };
        return r.fulfill({ json: now });
      }
      return r.fulfill({ json: { can, max: 8, now } });
    });
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto(`/apps/${app}/caminos`);
    const juntas = page.locator(".copias-juntas");
    await expect(juntas.getByRole("heading", { name: es ? "Probar varias juntas" : "Try several together" })).toBeVisible();
    await juntas.getByRole("button", { name: es ? "Escoger cuáles" : "Choose which" }).click();
    // All that passed but the dependency update.
    await expect(juntas.getByRole("checkbox")).toHaveCount(4);
    await expect(juntas.getByRole("checkbox", { name: "Update react to v19" })).not.toBeChecked();
    await expect(juntas.getByRole("checkbox", { checked: true })).toHaveCount(3);
    await cabe(page, ancho, ".copias-juntas button, .copias-juntas label");
    await foto(page, `juntas-escoger-${ancho}`);
    const probar = juntas.locator("button[type=submit]");
    await juntas.getByRole("checkbox", { name: "fotos-mas-ligeras" }).uncheck();
    await juntas.getByRole("checkbox", { name: "Precios nuevos" }).uncheck();
    await expect(probar).toBeDisabled();
    await juntas.getByRole("checkbox", { name: "fotos-mas-ligeras" }).check();
    await juntas.getByRole("checkbox", { name: "Precios nuevos" }).check();
    await probar.click();
    await expect(juntas.getByRole("heading", { name: es ? "2 ramas juntas" : "2 branches together" })).toBeVisible();
    expect(pedidas).toEqual(["feature/recibos", "fotos-mas-ligeras", "precios-nuevos"]);
    await expect(juntas).toContainText(es ? "«Precios nuevos» se quedó fuera: choca con feature/recibos." : "«Precios nuevos» was left out: it conflicts with feature/recibos.");
    await expect(juntas.getByRole("link", { name: es ? "Ver cómo va" : "See how it goes" })).toHaveAttribute("href", `/apps/${app}/runs/140`);

    // They passed: one copy, which names its branches and links to no pull request.
    now = { ...now, status: "succeeded", moved: ["fotos-mas-ligeras"] };
    const conJuntas = copias("ready");
    conJuntas.live = [{ ...conJuntas.live[0], name: "app-pr-900007", pull: 900007, title: undefined, run: 140, branch: "rendimiento-integracion/0-0123456789abcdef", together: ramas.slice(0, 2) } as (typeof conJuntas.live)[number]];
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: conJuntas }));
    await page.reload();
    const copia = page.locator("#copia-900007");
    await expect(copia.getByRole("heading")).toHaveText(es ? "Varias ramas juntas" : "Several branches together");
    await expect(copia.locator(".juntas-ramas li")).toHaveCount(2);
    await expect(copia.getByRole("link", { name: es ? "Ver la ejecución" : "See the run" })).toBeVisible();
    await expect(page.locator("#copias")).not.toContainText("900007");
    await expect(juntas).toContainText(es ? "fotos-mas-ligeras tiene cambios más nuevos" : "fotos-mas-ligeras has newer changes");
    await cabe(page, ancho, ".copias-juntas button, .copias-juntas a");
    await foto(page, `juntas-copia-${ancho}`);
    await juntas.getByRole("button", { name: es ? "Dejar de probarlas" : "Stop trying them" }).click();
    await expect(juntas.getByRole("heading", { name: es ? "Probar varias juntas" : "Try several together" })).toBeVisible();
    expect(quitadas).toBe(1);
    expect(problemas).toEqual([]);
  });

  // One place and three pull requests: one awake, one asleep and one in line; the person tries the one asleep, and the
  // one awake sleeps for it (Ruta 409).
  test(`Roads: the line for the copies, and trying one now, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es", app = await unaApp(page, info.project.name);
    let despierta = 31;
    const pedidas: string[] = [];
    const lista = () => ({
      ...copias("ready"), previews: { keep: 3, max: 1, data: "seed", maxKeep: 30, extend: 3 },
      live: [
        copia(31, "feature/recibos", "Los recibos llegan por correo", 113, { step: "ready", tests: { passed: 6, total: 6 } }),
        copia(32, "feature/citas-en-linea", "Reservar una cita desde el teléfono", 128, { step: "ready" }),
      ].map((c) => (c.pull === despierta ? { ...c, nextFrom: hace(-5400) } : { ...c, asleep: hace(4000), health: "Suspended", memoryMiB: 0 })),
      waiting: [{ pull: 34, title: "Fotos más ligeras", branch: "fotos-mas-ligeras", run: 119 }],
    });
    await conCopias(page, app);
    await page.route(`**/api/apps/${app}/caminos`, (r) => r.fulfill({ json: { ...caminos, branches: caminos.branches.map((b) => (b.name === "fotos-mas-ligeras" ? { ...b, pr: 34, title: "Fotos más ligeras" } : b)) } }));
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: lista() }));
    await page.route(`**/api/apps/${app}/copias/*/probar`, (r) => {
      pedidas.push(r.request().url().split("/").at(-2)!);
      if (pedidas.length === 1) return r.fulfill({ status: 409, json: { error: es ? "las copias despiertas se están probando o explorando: inténtelo en unos minutos" : "the copies awake are being tested or explored now: try again in a few minutes" } });
      despierta = 32;
      return r.fulfill({ json: { run: 128, woke: true, slept: [31] } });
    });
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto(`/apps/${app}/caminos`);

    // Each branch says where its copy is; the page counts only the ones awake.
    const probar = es ? /^Probar ésta ahora/ : /^Try this one now/;
    const usted = page.locator("section[aria-labelledby=viajes-usted]");
    const citas = usted.locator(".viaje", { hasText: "Reservar una cita" }), fotos = usted.locator(".viaje", { hasText: "Fotos más ligeras" });
    await expect(citas).toContainText(es ? "está dormida y conserva sus datos" : "is asleep and keeps its data");
    await expect(citas.getByRole("link", { name: es ? "Probar la copia" : "Try the copy" })).toHaveCount(0);
    await expect(fotos).toContainText(es ? "es la que sigue en la fila" : "is next in line");
    await expect(page.locator("#copias-titulo")).toContainText(es ? "1 de 1" : "1 of 1");
    await expect(page.locator(".copias-card")).toHaveCount(1);
    await expect(page.locator("#copia-31")).toContainText(es ? "Otras hacen fila" : "Others wait in line");
    const fila = page.locator(".copias-fila li");
    await expect(fila).toHaveCount(2);
    await expect(fila.nth(0)).toContainText("Fotos más ligeras");
    await cabe(page, ancho, ".caminos-pasos .et-boton, .copias-fila .et-boton");
    await foto(page, `caminos-fila-${ancho}`);

    // While the one awake is being tested there is no place: it says so, and nothing moved.
    await fila.nth(1).getByRole("button", { name: probar }).click();
    await expect(page.locator(".copias-fila [role=status]")).toContainText(es ? "se están probando o explorando" : "being tested or explored");
    // Then it wakes, and the page says who sleeps for it.
    await citas.getByRole("button", { name: probar }).click();
    await expect(citas.getByRole("status")).toContainText(es ? "La copia de #31 se durmió y conserva sus datos" : "The copy of #31 went to sleep and keeps its data");
    await expect(citas.getByRole("link", { name: es ? "Probar la copia" : "Try the copy" })).toBeVisible();
    await expect(page.locator(".copias-card")).toHaveAttribute("id", "copia-32");
    expect(pedidas).toEqual(["32", "32"]);
    expect(problemas.filter((p) => !p.includes("409"))).toEqual([]);
  });

  test(`the findings of a review by what fixes them, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es", app = await unaApp(page, info.project.name);
    await conCopias(page, app);
    await page.route(`**/api/apps/${app}/seguridad`, (r) => r.fulfill({ json: seguridad }));
    let pedido: { title: string; body: string } | undefined;
    await page.route("**/api/encargos", async (r) => {
      if (r.request().method() !== "POST") return r.continue();
      pedido = r.request().postDataJSON();
      await r.fulfill({ status: 201, json: { id: 91, title: "", body: "", status: "pending" } });
    });
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto(`/apps/${app}/overview`);
    const s = page.locator("section.seguridad");
    await expect(s.locator(".seg-resumen")).toContainText(es ? "37 hallazgos, que se arreglan con 11 cambios." : "37 findings, that 11 changes fix.");
    await expect(s.locator(".seg-parte .seg-grupos > li")).toHaveCount(8);
    const tar = s.locator(".seg-grupo", { hasText: "tar" }).first();
    await expect(tar.locator("summary")).toContainText(es ? "Actualizar a la 8.0.2: resuelve los 22" : "Update to 8.0.2: it fixes the 22");
    await expect(s.locator(".seg-pasados > summary")).toHaveText(es ? "2 que una persona dejó pasar" : "2 that a person let through");
    await cabe(page, ancho, ".seg-filtro button, .seg-grupo > summary, .seg-pasados > summary");
    await foto(page, `hallazgos-${ancho}`);
    await s.getByRole("button", { name: es ? "Mostrar los otros 3" : "Show the other 3" }).click();
    await expect(s.locator(".seg-parte .seg-grupos > li")).toHaveCount(11);
    await s.getByRole("button", { name: es ? /^Crítica/ : /^Critical/ }).click();
    await expect(s.locator(".seg-parte .seg-grupos > li")).toHaveCount(1);
    await s.getByRole("button", { name: es ? /^Todos/ : /^All/ }).click();

    // One agent for the 22, with the version that fixes them all.
    await tar.locator("summary").click();
    await tar.getByRole("button", { name: es ? /Mandar un agente/ : /Send an agent/ }).click();
    await expect.poll(() => pedido?.title).toContain("tar → 8.0.2");
    expect(pedido!.body.split("\n").filter((l) => l.startsWith("- "))).toHaveLength(22);
    expect(problemas).toEqual([]);
  });

  test(`the open advisories by package, at ${ancho} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es";
    await page.route("**/api/seguridad/avisos*", (r) => r.fulfill({ json: avisos }));
    let mandado = "";
    await page.route("**/api/seguridad/avisos/*/mandar", async (r) => { mandado = r.request().url(); await r.fulfill({ json: {} }); });
    await page.setViewportSize({ width: ancho, height: 844 });
    await page.goto("/seguridad");
    const filas = page.locator(".seg-lista > .seg-grupos > li");
    await expect(filas).toHaveCount(4);
    await expect(page.locator(".seg-lista .seg-resumen")).toContainText(es ? "29 avisos, en 4 paquetes." : "29 advisories, in 4 packages.");
    await expect(filas.first().locator("summary").first()).toContainText(es ? "Actualizar a la 8.0.10: resuelve los 22" : "Update to 8.0.10: it fixes the 22");
    await cabe(page, ancho, ".seg-filtro button, .seg-grupo > summary");
    await foto(page, `avisos-${ancho}`);
    await page.locator(".seg-filtros select").selectOption("agenda");
    await expect(filas).toHaveCount(2);
    await page.locator(".seg-filtros select").selectOption("");

    // One agent, for the advisory whose version covers the others; undici, with an agent on it, offers none.
    await filas.first().locator("summary").first().click();
    await filas.first().locator(".seg-todos button").click();
    await expect.poll(() => mandado).toContain("/avisos/109/mandar");
    await filas.filter({ hasText: "undici" }).locator("summary").first().click();
    await expect(filas.filter({ hasText: "undici" }).locator(".seg-todos")).toHaveCount(0);

    // The bell's link opens the package of its advisory.
    await page.goto("/problems");
    await page.goto("/seguridad#aviso-300");
    await expect(page.locator("#aviso-300")).toBeVisible();
    expect(problemas).toEqual([]);
  });
}

for (const ancho of [390, 1280]) {
  test(`a copy that lacks its certificate says so and when it is tried again, at ${ancho}`, async ({ page }, info) => {
    const es = info.project.name === "es";
    const app = await unaApp(page, info.project.name);
    await page.setViewportSize({ width: ancho, height: 900 });
    await conCopias(page, app);
    await page.route(`**/api/apps/${app}/caminos`, (r) => r.fulfill({ json: caminos }));
    const v = copias("certificate");
    Object.assign(v.live[1], { health: "Progressing", certificate: { failedAt: hace(600), retryAt: hace(-3000), why: "404 urn:ietf:params:acme:error:malformed: Certificate not found" } });
    await page.route(`**/api/apps/${app}/copias`, (r) => r.fulfill({ json: v }));
    await page.goto(`/apps/${app}/caminos`);
    const pasos = page.locator("#copia-32 .copia-pasos");
    await expect(pasos).toContainText(es ? /espera su certificado: el último intento falló y a las \d.* se repite solo\./ : /waits for its certificate: the last try failed, and at \d.* it is tried again by itself\./);
    await expect(pasos).toContainText(es ? "Sus pruebas corren solas cuando llegue" : "Its tests run by themselves when it arrives");
    await expect(pasos.locator("[aria-current=step]")).toContainText(es ? "Arrancando" : "Starting");
    await pasos.locator("summary").click();
    await expect(pasos).toContainText("Certificate not found");
    await cabe(page, ancho, "#copia-32 summary");
    if (process.env.FOTOS) await page.locator("#copia-32").screenshot({ path: `${process.env.FOTOS}/certificado-${ancho}.png` });
  });
}
