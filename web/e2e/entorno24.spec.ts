import type { Page } from "@playwright/test";
import { informe, llenar, version } from "./entorno-lleno";
import { test, expect } from "./vigia";

const ancho = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth);
const panel = (page: Page, nombre: string) => page.locator(".panel-entorno24", { has: page.getByRole("heading", { name: nombre, exact: true }) });

test("status: what needs the person, the street of the nodes and where each thing is", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  let revisado = false;
  await page.route(/\/api\/environment\?refresh/, async (r) => { revisado = true; await r.fallback(); });
  await page.goto("/environment");
  await expect(page.locator("h1")).toHaveText(es ? "Entorno" : "Environment");
  await expect(page.locator(".hero24 [data-listo]")).toContainText(es ? "Responden 7 de 8 nodos." : "7 of 8 nodes answer.");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/environment");
  const cifras = page.locator(".cifras-entorno24");
  await expect(cifras).toContainText("#507");
  await expect(cifras).toContainText(es ? "2 abiertos" : "2 notices open");

  // A notice that has no page of its own says here how to fix it.
  const avisos = page.getByRole("region", { name: es ? "Lo que necesita de usted" : "What needs you" });
  await expect(avisos.locator('a[href="/infraestructura/nodos/nodo-gpu"]')).toBeVisible();
  await avisos.getByRole("button", { name: es ? "Ver" : "See", exact: true }).click();
  await expect(avisos).toContainText("kubectl get networkpolicy -n ci");

  // The node with an alarm comes chosen; another house changes the box under the street.
  await expect(page.locator(".nodo-entorno24 h3")).toHaveText("nodo-gpu");
  await expect(page.locator(".casa-entorno24")).toHaveCount(8);
  await page.locator(".casa-entorno24", { hasText: "nodo-b" }).click();
  await expect(page.locator(".nodo-entorno24 h3")).toHaveText("nodo-b");
  await expect(page.locator(".nodo-entorno24 [role=meter]").last()).toHaveAttribute("aria-valuenow", "68");

  await page.getByRole("button", { name: es ? "Volver a revisar" : "Check again" }).click();
  await expect.poll(() => revisado).toBe(true);
  const todas = page.locator("summary", { hasText: es ? "Todas las revisiones" : "Every check" });
  await todas.click();
  await expect(page.locator(".pliegue-entorno24[open]")).toContainText("3 ");
  expect(problemas).toEqual([]);
});

test("the cluster's certificates: when they expire, and the steps and the book when they are close", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const libro = (es ? "https://aprende.rendimiento.ai/" : "https://learn.rendimiento.ai/") + "environment/deploy/#cluster-certificates";
  await llenar(page, es);
  await page.goto("/environment");
  await page.locator("summary", { hasText: es ? "Todas las revisiones" : "Every check" }).click();
  const fila = page.locator(".env-check", { hasText: es ? "Certificados del clúster" : "Cluster certificates" });
  await expect(fila).toContainText("2027-07-18");
  await fila.getByRole("button", { name: es ? "Detalles de Certificados del clúster" : "Details of Cluster certificates" }).click();
  await expect(fila).toContainText(es ? "k3s los renueva" : "k3s renews them");
  await expect(fila.getByRole("link", { name: es ? "En el libro" : "In the book" })).toHaveAttribute("href", libro);

  // Close to the date it is a notice of what needs you, with k3s's steps.
  const cerca = informe(es);
  cerca.checks = cerca.checks.map((c) => c.id !== "cluster-certificates" ? c : {
    ...c, status: "warning", summary: es ? "vencen el 2027-03-01, en 70 días" : "they expire on 2027-03-01, in 70 days", details: [],
    fix: "sudo systemctl restart k3s\nsudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config",
  });
  await page.route(/\/api\/environment(\?|$)/, (r) => r.fulfill({ json: cerca }));
  await page.reload();
  const avisos = page.getByRole("region", { name: es ? "Lo que necesita de usted" : "What needs you" });
  const aviso = avisos.locator(".aviso-entorno24", { hasText: es ? "Certificados del clúster" : "Cluster certificates" });
  await expect(aviso).toContainText("2027-03-01");
  await aviso.getByRole("button", { name: es ? "Ver" : "See", exact: true }).click();
  await expect(aviso).toContainText("sudo systemctl restart k3s");
  await expect(aviso.getByRole("link", { name: es ? "En el libro" : "In the book" })).toHaveAttribute("href", libro);
  expect(problemas).toEqual([]);
});

test("each section has its address, and the anchors of always lead to their place", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  const abierta = (id: string) => page.locator(`#${id}[open]`);
  await page.goto("/environment?parte=conexiones");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/environment?parte=conexiones");
  await expect(panel(page, es ? "Conexiones" : "Connections").locator("details")).toHaveCount(8);
  await page.locator("#conexion-dns > summary").click();
  await expect(abierta("conexion-dns")).toContainText("203.0.113.10");
  await expect(abierta("conexion-dns").locator('a[href="/environment/llaves?llave=cloudflare"]')).toBeVisible();
  await page.goto("/environment#forjas");
  await expect(abierta("conexion-codigo")).toBeVisible();
  await page.goto("/environment#conexion-ia");
  await expect(abierta("conexion-ia")).toBeVisible();
  await page.goto("/environment#importar");
  await expect(abierta("importar")).toBeVisible();
  for (const id of ["seguridad", "espejo-osv"]) {
    await page.goto(`/environment#${id}`);
    await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/environment?parte=ajustes");
    await expect(abierta(id)).toBeVisible();
  }
  // What moved to Infrastructure goes there.
  for (const id of ["agente-infra", "servidores", "externos"]) {
    await page.goto(`/environment#${id}`);
    await expect(page).toHaveURL(new RegExp(`/infraestructura#${id}$`));
  }
  expect(problemas).toEqual([]);
});

test("updates: the version, what is pending, and it asks before it restarts", async ({ page }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  let pedida: unknown;
  await page.route("**/api/platform/update", (r) => { pedida = r.request().postDataJSON(); return r.fulfill({ status: 409, json: { error: "outside this fixture" } }); });
  await page.goto("/environment?parte=actualizaciones");
  await expect(page.locator("h1")).toHaveText(es ? "Actualizaciones" : "Updates");
  const hojas = page.locator(".hoja-entorno24");
  await expect(hojas.first()).toContainText("rendimiento #507");
  await expect(hojas.first()).toContainText("#508");
  await expect(hojas.first()).toContainText("deploy/rbac.yaml");
  const actualizar = hojas.nth(1).getByRole("button", { name: /508/ });
  // It looks for the newest release first, so the question comes a moment after the click.
  const responde = async (boton: typeof actualizar, si: boolean) => {
    // Answered as it opens: a click does not end while a question is open.
    const pregunta = new Promise<string>((listo) => page.once("dialog", (d) => { void (si ? d.accept() : d.dismiss()); listo(d.message()); }));
    await boton.click();
    return pregunta;
  };
  await responde(actualizar, false);
  await expect(actualizar).toHaveAttribute("aria-busy", "false");
  expect(pedida).toBeUndefined();
  await responde(actualizar, true);
  await expect.poll(() => pedida).toEqual({ release: 508 });
  // It was refused: the page says why, and the button stays.
  await expect(hojas.nth(1)).toContainText("outside this fixture");
  await expect(actualizar).toBeVisible();
  // A release came out while the page was open: the question names it, and it is the one asked for.
  await page.route("**/api/platform/version", (r) => r.fulfill({ json: { ...version, status: { ...version.status, latest: { ...version.status.latest, release: 509, sha: "3333333aaaaabbbb" } } } }));
  expect(await responde(hojas.nth(1).getByRole("button", { name: /50[89]/ }), true)).toContain("509");
  await expect.poll(() => pedida).toEqual({ release: 509 });
});

test("someone who does not run the platform sees no settings nor its buttons", async ({ page }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es, { operator: false, role: "viewer" });
  await page.goto("/environment?parte=ajustes");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/environment");
  await expect(page.locator('.secciones24 a[href="/environment?parte=ajustes"]')).toHaveCount(0);
  await page.goto("/environment?parte=actualizaciones");
  await expect(page.locator(".pagina24")).toContainText(es ? "La actualiza un administrador de la plataforma." : "An administrator of the platform updates it.");
  await expect(page.getByRole("button", { name: /508/ })).toHaveCount(0);
  await expect(page.locator("#importar")).toHaveCount(0);
});

test("add-ons: the workshop's search and filters, a sync with its changes, and the states", async ({ page }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  await page.goto("/addons");
  const cartas = page.locator(".carta-entorno24");
  await expect(cartas).toHaveCount(7);
  // What needs the person comes first.
  await expect(cartas.first()).toContainText("Grafana");
  const filtro = (nombre: string) => page.getByRole("group").getByRole("button", { name: nombre, exact: true });
  await filtro(es ? "Pendientes" : "Needs review").click();
  await expect(cartas).toHaveCount(1);
  await filtro(es ? "Todos" : "All").click();
  await page.getByRole("searchbox", { name: es ? "Buscar complementos" : "Search add-ons" }).fill("npm");
  await expect(cartas).toHaveCount(1);
  await expect(cartas).toContainText("Verdaccio");

  let sincronizado = false;
  await page.route("**/api/installed/graficas/sync", (r) => { sincronizado = true; return r.fulfill({ status: 202, json: {} }); });
  await page.goto("/addons/graficas");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/addons");
  await page.locator(".cambio-entorno24 summary").click();
  await expect(page.locator(".cambio-entorno24 pre")).toContainText("+  theme: dark");
  await page.getByRole("button", { name: es ? "Sincronizar: aplicar estos cambios" : "Sync: apply these changes" }).click();
  await expect.poll(() => sincronizado).toBe(true);
  // Uninstalling asks first.
  await page.locator(".plegado-entorno24 summary", { hasText: es ? "Retirar el complemento" : "Remove the add-on" }).click();
  await page.getByRole("button", { name: es ? "Desinstalar" : "Uninstall" }).click();
  await expect(page.locator(".plegado-entorno24 .alert")).toBeVisible();

  await page.goto("/addons?nuevo=postgres");
  await expect(page.getByRole("button", { name: es ? "Instalar" : "Install", exact: true })).toBeVisible();
  await page.getByRole("button", { name: es ? "Cancelar" : "Cancel" }).click();
  await expect(cartas).toHaveCount(7);

  await page.route("**/api/installed", (r) => r.fulfill({ json: { addons: [] } }));
  await page.goto("/addons");
  await expect(page.getByRole("heading", { name: es ? "Aún no hay complementos instalados" : "No add-ons installed yet" })).toBeVisible();
});

test("add-ons: a list that did not come says why, and can be asked for again", async ({ page }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  let falla = true;
  await page.route("**/api/installed", (r) => (falla ? r.fulfill({ status: 500, json: { error: "outside this fixture" } }) : r.fallback()));
  await page.goto("/addons");
  await expect(page.getByRole("alert")).toContainText(es ? "No se pudo cargar la lista" : "The list could not be loaded");
  falla = false;
  await page.getByRole("button", { name: es ? "Intentar de nuevo" : "Try again" }).click();
  await expect(page.locator(".carta-entorno24")).toHaveCount(7);
});

test("no page of the environment is wider than its screen, and it keeps still when asked", async ({ page }, info) => {
  test.setTimeout(90_000);
  await llenar(page, info.project.name === "es");
  await page.emulateMedia({ reducedMotion: "reduce" });
  for (const url of ["/environment", "/environment?parte=actualizaciones", "/environment?parte=conexiones#conexion-dns", "/environment?parte=respaldos", "/environment#seguridad", "/environment/llaves", "/addons", "/addons/graficas", "/addons?nuevo=postgres", "/addons?integrado=renovate"]) {
    await page.goto(url);
    await expect(page.locator(".hero24 [data-listo]")).toBeVisible();
    for (const w of [320, 390, 768, 1024, 1280]) {
      await page.setViewportSize({ width: w, height: 900 });
      expect(await ancho(page), `${url} at ${w}`).toBeLessThanOrEqual(w);
    }
  }
  await page.goto("/environment");
  await expect(page.locator(".colibri-entorno24")).toHaveCSS("animation-name", "none");
  await page.setViewportSize({ width: 390, height: 900 });
  await page.locator(".secciones24 > button").click();
  await expect(page.locator(".secciones24 a[aria-current]")).toBeVisible();
});

test("the mirror of OSV says whether its dumps are in use, and calls one old only then", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  let en_uso = false;
  await page.route("**/api/osv/volcados", (r) => r.fulfill({ json: {
    volcados: [{ ecosistema: "npm", fecha: "2026-01-01T00:00:00Z", cargado: "2026-01-02T00:00:00Z", por: "ana", avisos: 1200, estado: "listo" }],
    ecosistemas: ["npm", "PyPI"], pieza: 16777216, dias: 7, en_uso,
  } }));
  await page.goto("/environment#espejo-osv");
  const espejo = page.locator("#espejo-osv[open]");
  await expect(espejo).toContainText(es ? "El espejo no está en uso" : "The mirror is not in use");
  await expect(espejo).toContainText(es ? "no tiene que subir nada" : "you do not need to upload anything");
  await expect(espejo.getByRole("row", { name: /npm/ })).toContainText(es ? "guardado, sin uso" : "kept, not in use");
  await expect(espejo.getByRole("row", { name: /npm/ })).not.toContainText(es ? "viejo" : "old");
  if (process.env.FOTOS) await espejo.screenshot({ path: `${process.env.FOTOS}/espejo-osv.png` });

  en_uso = true;
  await page.reload();
  await expect(espejo).toContainText(es ? "El espejo contesta" : "The mirror answers");
  await expect(espejo.getByRole("row", { name: /npm/ })).toContainText(es ? /viejo: \d+ días/ : /old: \d+ days/);
  expect(problemas).toEqual([]);
});
