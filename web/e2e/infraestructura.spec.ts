import type { Page } from "@playwright/test";
import { caches, informe, llenar } from "./infra-llena";
import { expect, test } from "./vigia";

// The Infrastructure page (Cotija v24): the nodes, a node, the capacity and the network, with a full cluster.
const partes = ["/infraestructura", "/infraestructura/nodos/nodo-b", "/infraestructura/nodos/nodo-escritorio", "/infraestructura?parte=capacidad", "/infraestructura?parte=red"];

/** The page is drawn: its title, its data and no skeleton. */
async function abrir(page: Page, a: string) {
  await page.goto(a);
  await expect(page.locator("main h1[data-listo]")).toBeVisible();
  await expect(page.locator("main .esq")).toHaveCount(0);
}

test("the nodes: the figures, each node's load, the filter and the order", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  await abrir(page, "/infraestructura");
  await expect(page.locator("main h1")).toHaveText(es ? "Infraestructura" : "Infrastructure");
  await expect(page.locator(".marco24 button.en24")).toHaveText(es ? "Infraestructura" : "Infrastructure");
  await expect(page.locator(".secciones24 a[aria-current]")).toContainText(es ? "Nodos" : "Nodes");
  await expect(page.locator(".infra24-cifra strong")).toHaveText(es ? ["6 de 7 listos", "91", "3 en curso", "1 nodo"] : ["6 of 7 ready", "91", "3 steps going", "1 node"]);

  const filas = page.locator("a.infra24-fila");
  await expect(filas).toHaveCount(7);
  const b = page.getByRole("link", { name: /^nodo-b / });
  await expect(b.getByRole("meter")).toHaveCount(3);
  await expect(b.getByRole("meter", { name: es ? "Memoria" : "Memory", exact: true })).toHaveAttribute("aria-valuenow", "68");
  // What is wrong is said in words; one asleep is not a problem.
  await expect(page.getByRole("link", { name: /^nodo-gpu / })).toContainText(es ? "lleno" : "full");
  await expect(page.getByRole("link", { name: /^nodo-c / })).toContainText(es ? "acordonado" : "cordoned");
  await expect(page.getByRole("link", { name: /^nodo-portatil / }).locator(".infra24-nota")).toHaveCount(0);

  const filtro = page.getByRole("combobox", { name: es ? "Filtrar los nodos" : "Filter the nodes" });
  await filtro.selectOption("avisos");
  await expect(filas.locator("b").first()).toBeVisible();
  await expect(filas).toHaveCount(2);
  await filtro.selectOption("ci");
  await expect(filas).toHaveCount(6);
  await filtro.selectOption("todos");
  await page.getByRole("combobox", { name: es ? "Orden de los nodos" : "Order of the nodes" }).selectOption("memoria");
  await expect(filas.first()).toContainText("nodo-gpu");

  // «Check again» asks the cluster, not what was kept.
  const otra = page.waitForRequest((r) => r.url().endsWith("/api/environment?refresh=1"));
  await page.getByRole("button", { name: es ? "Volver a revisar" : "Check again" }).click();
  await otra;
  await expect(page.locator("#agente-infra .agente-infra-tarjeta")).toHaveCount(2);
  expect(problemas).toEqual([]);
});

test("a node: what it has, what ran on it and what was seen", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  await abrir(page, "/infraestructura");
  await page.getByRole("link", { name: /^nodo-b / }).click();
  await expect(page).toHaveURL(/\/infraestructura\/nodos\/nodo-b$/);
  const main = page.locator("main");
  await expect(main.getByRole("heading", { name: "nodo-b", exact: true })).toBeVisible();
  await expect(main).toContainText("8 CPU · 16.0 GiB");
  await expect(main).toContainText(es ? "142 pasos en 7 días" : "142 steps in 7 days");
  await expect(main.getByRole("region", { name: es ? "Lo que corrió en nodo-b" : "What ran on nodo-b" })).toBeVisible();
  // The disk shows when the agent says something of it.
  await expect(main.getByRole("meter", { name: es ? "Disco" : "Disk" })).toHaveAttribute("aria-valuenow", "90");
  await expect(main).toContainText(es ? "nodo-b tiene 22.4 GB libres de 224" : "nodo-b has 22.4 GB free of 224");
  await expect(main).toContainText(es ? "Reinició el demonio de BuildKit" : "Restarted the BuildKit daemon");
  await expect(main.getByRole("link", { name: es ? "Cambiarlo en Capacidad" : "Change it in Capacity" })).toHaveAttribute("href", "/infraestructura?parte=capacidad#limites");
  await main.getByRole("link", { name: es ? "Todos los nodos" : "All the nodes" }).click();
  await expect(page).toHaveURL(/\/infraestructura$/);

  await abrir(page, "/infraestructura/nodos/ya-no-esta");
  await expect(main).toContainText(es ? "El clúster no tiene un nodo con ese nombre" : "The cluster has no node with that name");
  expect(problemas).toEqual([]);
});

test("the capacity: what runs now, and a change not saved stays while looking at the nodes", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  await abrir(page, "/infraestructura?parte=capacidad");
  await expect(page.getByRole("meter", { name: es ? "2 de 5 ejecuciones a la vez" : "2 of 5 runs at once" })).toHaveAttribute("aria-valuenow", "40");
  await expect(page.locator("main")).toContainText(es ? "Caben 3 más · 1 espera su turno" : "Room for 3 more · 1 waiting its turn");
  const pasos = page.locator('a.infra24-renglon[href^="/apps/"]');
  await expect(pasos).toHaveCount(3);
  await expect(pasos.first()).toHaveAttribute("href", "/apps/tienda/runs/2842");
  await expect(page.locator("main")).toContainText(informe(es).checks[1].summary);

  await page.locator(".capacidad-nodo", { hasText: "nodo-a" }).getByRole("checkbox").uncheck();
  await page.locator(".secciones24 a", { hasText: es ? "Nodos" : "Nodes" }).click();
  await expect(page.locator(".capacidad")).toBeHidden();
  await page.locator(".secciones24 a", { hasText: es ? "Capacidad" : "Capacity" }).click();
  await expect(page.locator(".ia-savebar")).toContainText(es ? "nodo-a deja de correr ejecuciones" : "nodo-a stops taking runs");
  expect(problemas).toEqual([]);
});

test("the network: what is here, what is outside, and the servers; the old anchors lead to their part", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  await abrir(page, "/infraestructura?parte=red");
  const plieges = page.locator(".infra24-pliegue > summary");
  await expect(plieges).toHaveText([es ? /Dentro de su red · 2 servicios/ : /Inside your network · 2 services/, es ? /Afuera · 2 proveedores/ : /Outside · 2 providers/, es ? /Aislamiento/ : /Build isolation/]);
  await plieges.nth(1).click();
  await expect(page.locator(".infra24-pliegue").nth(1)).toContainText("git.example.com");
  for (const [ancla, seccion] of [["externos", "#externos .externos"], ["servidores", "#servidores .servidores"], ["agente-infra", "#agente-infra"], ["limites", "#limites .capacidad"]]) {
    await page.goto("/ruta");
    await abrir(page, `/infraestructura#${ancla}`);
    await expect(page.locator(seccion)).toBeInViewport();
  }
  expect(problemas).toEqual([]);
});

test("who sees it: the platform's operators, and only with a cluster", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  // The test server is one computer: the page is not offered, nor is there one at its address.
  await page.goto("/");
  await expect(page.locator(".marco24 nav")).toBeVisible();
  await expect(page.locator('a[href^="/infraestructura"]')).toHaveCount(0);
  await page.goto("/infraestructura");
  await expect(page.locator("main .falla-codigo")).toBeVisible();
  // Someone who only looks at the platform: the nodes, without the administrators' parts.
  await llenar(page, es, { me: { operator: false, role: "guest" } });
  await abrir(page, "/infraestructura?parte=red");
  await expect(page.locator("#externos, #servidores")).toHaveCount(0);
  await abrir(page, "/infraestructura?parte=capacidad");
  await expect(page.locator(".capacidad-nodo").first().getByRole("checkbox")).toBeDisabled();
  expect(problemas).toEqual([]);
});

for (const width of [1280, 1024, 768, 390, 320])
  test(`nothing leaves its place at ${width} px`, async ({ page, problemas }, info) => {
    const es = info.project.name === "es";
    await page.setViewportSize({ width, height: 900 });
    await llenar(page, es);
    for (const a of partes) {
      await abrir(page, a);
      for (const s of await page.locator(".infra24-pliegue:not([open]) > summary").all()) if (await s.isVisible()) await s.click();
      const fuera = await page.evaluate(() => {
        const out: string[] = document.documentElement.scrollWidth > innerWidth ? ["the page"] : [];
        for (const caja of document.querySelectorAll<HTMLElement>(".infra24-panel, .infra24 .card, .infra24-cifras, .agente-infra-tarjeta"))
          for (const e of caja.querySelectorAll<HTMLElement>("*")) {
            // What scrolls inside its own box, and what only a reader hears, do not count.
            if (e.closest(".table-wrap, .sr-only, svg, pre") || getComputedStyle(e).clipPath !== "none") continue;
            const c = caja.getBoundingClientRect(), b = e.getBoundingClientRect();
            if (b.width && (b.right > c.right + 1 || b.left < c.left - 1)) out.push(`${e.tagName}.${e.className}: ${e.textContent?.slice(0, 40)}`);
          }
        return out;
      });
      expect(fuera, a).toEqual([]);
    }
    expect(problemas).toEqual([]);
  });

test("an anchor stays in sight when the page grows after it, until the person moves the page", async ({ page, problemas }, info) => {
  await llenar(page, info.project.name === "es");
  // The page knows the capacity, but the limits' own answer and the steps
  // going, above them, come later: until then it is too short to go down.
  let soltar = () => {};
  const espera = new Promise<void>((r) => { soltar = r; });
  let veces = 0;
  await page.route("**/api/environment/capacity", async (r) => { if (++veces > 1) await espera; await r.fallback(); });
  await page.route("**/api/corriendo", async (r) => { await espera; await r.fallback(); });
  await abrir(page, "/infraestructura#limites");
  const capacidad = page.locator("#limites .capacidad");
  await expect(page.locator("#limites")).toBeAttached();
  await expect(capacidad).toHaveCount(0);
  soltar();
  await expect(capacidad).toBeInViewport();
  await expect.poll(async () => Math.round((await capacidad.boundingBox())?.y ?? -1)).toBeLessThan(200);
  await page.mouse.move(600, 200);
  await page.mouse.wheel(0, -5000);
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(0);
  expect(problemas).toEqual([]);
});

test("the CI caches: the node says why it takes no tests; an administrator chooses, sees the total and confirms", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  const pedidos: unknown[] = [];
  await page.route("**/api/environment/caches/nodos/nodo-escritorio/limpiar", (r) => {
    pedidos.push(r.request().postDataJSON());
    return r.fulfill({ json: { ...caches, nodos: caches.nodos.map((n) => (n.guarda ? { ...n, abierta: "limpiar" } : n)) } });
  });
  await abrir(page, "/infraestructura/nodos/nodo-escritorio");
  const panel = page.getByRole("region", { name: es ? "Disco y cachés de CI" : "Disk and CI caches" });
  await expect(panel).toContainText(es ? "Menos del 15 % de disco libre" : "Less than 15% disk space free");
  await expect(panel).toContainText("tienda · web:test");
  await expect(panel).toContainText(es ? "en uso ahora: se queda" : "in use now: it stays");
  await expect(panel).toContainText(es ? "Caché de BuildKit · buildkitd-a-ratos-0" : "BuildKit's cache · buildkitd-a-ratos-0");
  await expect(panel.getByRole("checkbox")).toHaveCount(0);

  await panel.getByRole("button", { name: es ? "Elegir qué borrar…" : "Choose what to remove…" }).click();
  // What it takes to reach the target comes chosen; one in use cannot be.
  await expect(panel.getByRole("checkbox", { checked: true })).toHaveCount(2);
  await expect(panel.getByRole("checkbox", { name: /api-clima/ })).toBeDisabled();
  await expect(panel.getByRole("status")).toContainText("24.0 GiB");
  await panel.getByRole("checkbox", { name: /cache-tienda-web/ }).uncheck();
  await expect(panel.getByRole("status")).toContainText("12.0 GiB");
  expect(pedidos).toEqual([]);
  await panel.getByRole("button", { name: es ? "Sí, borrar 1 caché" : "Yes, remove 1 cache" }).click();
  await expect(panel).toContainText(es ? "Limpiando" : "Cleaning");
  expect(pedidos).toEqual([{ caches: [{ nombre: "cache-tienda-vieja", usada: caches.nodos.find((n) => n.guarda)!.caches[0].usada }] }]);
  expect(problemas).toEqual([]);
});

test("the CI caches' maintenance starts off, and only an administrator turns it on", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  let guardado: unknown;
  await page.route("**/api/environment/caches", (r) => {
    if (r.request().method() === "GET") return r.fallback();
    guardado = r.request().postDataJSON();
    return r.fulfill({ json: { ...caches, ajuste: { ...(guardado as object), por: "prueba", at: new Date().toISOString() } } });
  });
  await abrir(page, "/infraestructura?parte=capacidad#caches");
  const panel = page.getByRole("region", { name: es ? "Disco y cachés de CI" : "Disk and CI caches" });
  const solo = panel.getByRole("checkbox", { name: es ? /Limpiar las cachés de CI/ : /Clean the CI caches/ });
  await expect(solo).not.toBeChecked();
  await expect(panel.getByRole("link", { name: /nodo-escritorio/ })).toHaveAttribute("href", "/infraestructura/nodos/nodo-escritorio#caches");
  await solo.check();
  await panel.getByRole("spinbutton", { name: es ? "Su meta (% libre)" : "Its target (% free)" }).fill("30");
  const limite = panel.getByRole("spinbutton", { name: es ? "Límite de tamaño (GiB)" : "Size limit (GiB)" });
  await expect(limite).toHaveValue("");
  await limite.fill("40");
  await panel.getByRole("button", { name: es ? "Guardar" : "Save" }).click();
  await expect(panel).toContainText(es ? "lo cambió prueba" : "changed by prueba");
  expect(guardado).toEqual({ encendido: true, metaPct: 30, disparoPct: 20, topeGiB: 40 });

  await llenar(page, es, { me: { operator: false, role: "guest" } });
  await page.unroute("**/api/environment/caches");
  await page.route("**/api/environment/caches", (r) => r.fulfill({ json: caches }));
  await abrir(page, "/infraestructura?parte=capacidad");
  await expect(solo).toBeDisabled();
  await abrir(page, "/infraestructura/nodos/nodo-escritorio");
  await expect(panel).toContainText("cache-tienda-web");
  await expect(panel.getByRole("button")).toHaveCount(0);
  expect(problemas).toEqual([]);
});

test("BuildKit's cache: what would go is seen first; not while it builds; then an administrator confirms", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  const [bk] = caches.buildkit;
  let vista: Record<string, unknown> = { ...caches, buildkit: [{ ...bk, ocupado: true }] };
  const pedidos: unknown[] = [];
  await page.route("**/api/environment/caches", (r) => r.fulfill({ json: vista }));
  await page.route("**/api/environment/caches/buildkit/buildkitd-a-ratos-0/*", (r) => {
    const que = r.request().url().split("/").at(-1)!;
    pedidos.push([que, r.request().postDataJSON()]);
    vista = que === "medir" ? { ...caches } : {
      ...caches, buildkit: [{ ...bk, total: 8 * 1024 ** 3, limpiable: 0 }],
      tareas: [{ id: 9, nodo: "nodo-escritorio", demonio: bk.demonio, que: "limpiar", sola: false, por: "prueba", metaBytes: 0, estado: "hecha", pedidaAt: new Date().toISOString(), terminadaAt: new Date().toISOString(),
        resultado: { total: 0, antes: 0, despues: 0, caches: [], buildkit: { registros: 31, bytes: 11 * 1024 ** 3 } } }],
    };
    return r.fulfill({ json: vista });
  });
  await abrir(page, "/infraestructura/nodos/nodo-escritorio");
  const demonio = page.getByRole("group", { name: /buildkitd-a-ratos-0/ });
  await expect(demonio).toContainText(es ? "19.0 GiB; se pueden limpiar hasta 11.0 GiB" : "19.0 GiB; up to 11.0 GiB can be cleaned");
  await expect(demonio).toContainText(es ? "Construyendo ahora" : "Building now");
  const ver = demonio.getByRole("button", { name: es ? "Ver qué se limpiaría…" : "See what would be cleaned…" });
  const si = demonio.getByRole("button", { name: es ? "Sí, limpiar hasta 11.0 GiB" : "Yes, clean up to 11.0 GiB" });
  await ver.click();
  await expect(demonio.getByRole("status")).toContainText(es ? "Se quedan 8.0 GiB" : "8.0 GiB stays");
  await expect(si).toBeDisabled();
  await demonio.getByRole("button", { name: es ? "Cancelar" : "Cancel" }).click();

  await demonio.getByRole("button", { name: es ? "Medir ahora" : "Measure now" }).click();
  await expect(demonio).not.toContainText(es ? "Construyendo ahora" : "Building now");
  await ver.click();
  expect(pedidos).toEqual([["medir", null]]);
  await si.click();
  await expect(demonio).toContainText(es ? "8.0 GiB; se pueden limpiar hasta" : "8.0 GiB; up to");
  expect(pedidos[1]).toEqual(["limpiar", { medidaAt: bk.medidaAt }]);
  const panel = page.getByRole("region", { name: es ? "Disco y cachés de CI" : "Disk and CI caches" });
  await panel.getByText(es ? "Últimas limpiezas" : "Last cleanings").click();
  await expect(panel).toContainText(es ? "Se borraron 31 registros: 11.0 GiB." : "Removed 31 records: 11.0 GiB.");
  await ver.click();
  await expect(demonio.getByRole("status")).toContainText(es ? "No hay nada que limpiar" : "Nothing to clean");

  // On a phone nothing scrolls sideways.
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  expect(problemas).toEqual([]);
});

test("a disk running out of room says so off its page: which node, how much is left and what to do", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await llenar(page, es);
  const h = { id: 7, clave: "disco/nodo-escritorio", tipo: "disco", nodo: "nodo-escritorio", datos: { libreGB: 39.6, totalGB: 220, librePct: 18, aviso: 20 }, primera: new Date().toISOString(), ultima: new Date().toISOString() };
  let aparte = false;
  await page.route("**/api/ruta/portada*", async (r) => {
    const res = await r.fetch();
    await r.fulfill({ response: res, json: { ...(await res.json()), infra: [h] } });
  });
  await page.route("**/api/environment/agente/hallazgos/7/no-ahora", (r) => { aparte = true; return r.fulfill({ json: agente() }); });
  const agente = () => ({
    disponible: true, ajuste: { modo: "mirar", ultima: h.ultima }, modos: ["mirar", "pedir", "solo"], disco: true, hechos: [],
    hallazgos: [aparte ? { ...h, noAhoraHasta: new Date(Date.now() + 86400_000).toISOString(), noAhoraPor: "prueba" } : h],
  });
  await page.route("**/api/environment/agente", (r) => r.fulfill({ json: agente() }));
  await page.goto("/ruta");
  const fila = page.locator(".pu-fila", { hasText: "nodo-escritorio" });
  await expect(fila).toContainText(es ? "Queda poco disco: nodo-escritorio tiene 39.6 GB libres de 220 (18 %)" : "Running out of disk: nodo-escritorio has 39.6 GB free of 220 (18 %)");
  await expect(fila).toContainText(es ? "borre cachés de CI o limpie la de BuildKit" : "remove CI caches or clean BuildKit's");
  await fila.getByRole("link").click();
  await expect(page).toHaveURL(/\/infraestructura\/nodos\/nodo-escritorio#caches$/);

  await abrir(page, "/infraestructura");
  const tarjeta = page.locator("#agente-infra .agente-infra-tarjeta");
  await expect(tarjeta).toContainText(es ? "avisa con menos del 20 %" : "it warns under 20 %");
  await expect(tarjeta.getByRole("link")).toHaveAttribute("href", "/infraestructura/nodos/nodo-escritorio#caches");
  await tarjeta.getByRole("button", { name: es ? "No por ahora" : "Not now" }).click();
  await expect(tarjeta).toContainText(es ? "prueba" : "Set aside by prueba");
  expect(problemas).toEqual([]);
});
