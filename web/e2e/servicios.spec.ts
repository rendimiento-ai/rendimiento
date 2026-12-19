import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

type Entry = Record<string, unknown>;

/** A service of the catalog, with example values; `extra` says what is particular about it. */
function servicio(namespace: string, name: string, port: number, extra: Entry = {}): Entry {
  return {
    id: `${namespace}/${name}`, name, namespace, group: "apps", category: "web", title: name, protocol: "http",
    origin: { kind: "rendimiento", app: namespace, summary: `Built by rendimiento from example/${namespace}`, repoUrl: `https://github.com/example/${namespace}`, release: 152,
      images: [{ ref: `registry.example.lan/${namespace}/${name}:152`, built: true }] },
    url: `http://${name}.${namespace}.svc.cluster.local:${port}`, shortUrl: `http://${name}:${port}`,
    ports: [{ name: "http", port, target: String(port), protocol: "http" }], health: "/healthz",
    env: "SERVICE_URL", snippet: `env:\n  SERVICE_URL: http://${name}.${namespace}.svc.cluster.local:${port}\n`,
    usedBy: [], pods: 1, ready: 1, networkPolicies: 1, ...extra,
  };
}

const otros = Array.from({ length: 110 }, (_, i) => servicio("cluster-things", `thing-${i}`, 9000, {
  group: "infrastructure", category: "platform", pods: i === 0 ? 0 : 2, ready: i === 0 ? 0 : 1, networkPolicies: 0,
  origin: { kind: "helm", summary: "Helm release things", helmRelease: "things", images: [{ ref: "registry.example.lan/a-very-long-path/with-a-long-image-name/thing:1.27.3" }] },
}));

const entries = [
  servicio("shop", "api", 8080, {
    description: "Answers the shop's questions.", docs: "https://docs.example.com/api", endpoints: ["GET /orders: the orders"],
    usedBy: [
      { namespace: "shop", workload: "web", kind: "Deployment", env: "API_URL", app: "shop" },
      { namespace: "shop", workload: "nightly", kind: "CronJob", env: "API_URL", app: "shop" },
      { namespace: "tools", workload: "reader", kind: "Deployment", env: "SHOP_URL" },
    ],
  }),
  servicio("shop", "web", 3000, { public: ["https://shop.example.com"] }),
  servicio("shop", "postgres", 5432, { title: "PostgreSQL for shop", category: "database", protocol: "postgres", url: "postgres://postgres.shop.svc.cluster.local:5432" }),
  servicio("library", "web", 3000, { public: ["https://library.example.com"], pods: 2, ready: 1 }),
  servicio("music", "player", 8096, { group: "other", lan: "192.0.2.7:8096", lanURL: "http://192.0.2.7:8096",
    origin: { kind: "manual", summary: "Deployed by hand", images: [{ ref: "example/player:10.9", link: "https://hub.docker.com/r/example/player" }] } }),
  ...otros,
];

const universo = {
  window: "1h", traces: true, generated: "2026-01-07T12:00:00Z",
  barrios: [{ id: "centre", title: "Centre", kind: "centre" }],
  systems: [{ id: "shop", title: "shop", kind: "app", app: "shop", barrio: "centre" }],
  nodes: ["api", "web"].map((name) => ({ id: `shop/${name}`, name, system: "shop", kind: "service", pods: 1, ready: 1, catalog: true })),
  edges: [
    { from: "internet", to: "shop/web", sources: ["traced"], metrics: { perMinute: 3, errors: 0, p95Ms: 113 } },
    { from: "shop/web", to: "shop/api", sources: ["traced"], metrics: { perMinute: 3, errors: 0, p95Ms: 684 } },
    { from: "internet", to: "shop/api", sources: ["traced"], metrics: { perMinute: 1, errors: 0, p95Ms: 90 } },
  ],
};

// The test server has no cluster: the page's section and its data are an installation with one.
test.beforeEach(async ({ page }) => {
  await page.route("**/api/me", async (route) => {
    const r = await route.fetch();
    return route.fulfill({ response: r, json: { ...(await r.json()), operator: true, cluster: true } });
  });
  await page.route(/\/api\/universe\?/, (route) => route.fulfill({ json: { ...universo, barrios: [], systems: [], nodes: [], edges: [] } }));
});

async function lleno(page: Page) {
  const pedidas: string[] = [];
  await page.route(/\/api\/services(\?|$)/, (route) => {
    pedidas.push(route.request().url());
    return route.fulfill({ json: { generated: new Date().toISOString(), entries } });
  });
  await page.route(/\/api\/universe\?/, (route) => route.fulfill({ json: universo }));
  await page.emulateMedia({ reducedMotion: "reduce" });
  return pedidas;
}

/** Nothing scrolls sideways, and no text or control sticks out of its card. */
async function cabe(page: Page, width: number, tarjetas: string) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth), `page at ${width} px`).toBeLessThanOrEqual(width);
  const fuera = await page.locator(tarjetas).evaluateAll((cajas) => cajas.flatMap((caja) => {
    const borde = caja.getBoundingClientRect();
    return [...caja.querySelectorAll("*")].filter((x) => {
      const r = x.getBoundingClientRect();
      return r.width > 0 && (r.right > borde.right + 1 || r.left < borde.left - 1);
    }).map((x) => `${x.tagName} ${x.textContent?.slice(0, 40)}`);
  }));
  expect(fuera, `outside their card at ${width} px`).toEqual([]);
}

test("the directory has every service of the cluster, its health, its latency and its access", async ({ page }) => {
  const pedidas = await lleno(page);
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/services");
  await expect(page.locator(".hero24 h1")).toHaveText(/Services|Servicios/);
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/services");
  await expect(page.locator(".pueblo24 .flotante")).toHaveCount(2);
  await expect(page.locator(".cuenta24 h2")).toContainText("115");

  const api = page.locator(".tarjeta-servicios24").filter({ has: page.locator('a[href="/services/shop/api"]') });
  await expect(api).toContainText("Answers the shop's questions.");
  // The slowest caller's p95, from 500 ms on said as high.
  await expect(api.locator(".tarjeta24-salud")).toContainText("684 ms");
  await expect(api.locator(".ficha-servicios24.warn")).toBeVisible();
  await expect(api.locator(".tarjeta24-pie")).toContainText("8080");
  await expect(api.locator(".tarjeta24-pie a")).toHaveAttribute("href", /^\/universe\?barrio=centre&pueblo=shop&casa=/);
  const web = page.locator(".tarjeta-servicios24").filter({ has: page.locator('a[href="/services/shop/web"]') });
  await expect(web.locator(".ficha-servicios24.ok")).toContainText("1");
  // Nothing was measured of this one: no latency and no link to its requests.
  const db = page.locator(".tarjeta-servicios24").filter({ has: page.locator('a[href="/services/shop/postgres"]') });
  await expect(db.locator("h4")).toHaveText("PostgreSQL");
  await expect(db.locator(".tarjeta24-salud b, .tarjeta24-pie a")).toHaveCount(0);
  await expect(page.locator(".tarjeta-servicios24").filter({ has: page.locator('a[href="/services/library/web"]') }).locator(".ficha-servicios24.warn")).toBeVisible();

  // A long group opens when asked.
  const interior = page.locator("section").filter({ has: page.locator('a[href="/services/cluster-things/thing-0"]') });
  await expect(interior.locator(".tarjeta-servicios24")).toHaveCount(24);
  await interior.locator(".mas-servicios24").click();
  await expect(interior.locator(".tarjeta-servicios24")).toHaveCount(110);

  await page.locator(".al-dia24 button").click();
  await expect.poll(() => pedidas.some((u) => u.includes("refresh=1"))).toBe(true);
  await page.locator(".describir24 summary").click();
  await expect(page.locator(".describir24 pre")).toContainText("catalog:");
});

test("the directory's filters live in the address and outlive a visit to a service", async ({ page }) => {
  await lleno(page);
  await page.goto("/services");
  const cuenta = page.locator(".cuenta24 h2"), limpiar = page.locator(".cuenta24 button"), caja = page.locator(".buscar-servicios24 input");
  const [app, acceso] = [page.locator(".filtros-servicios24 select").first(), page.locator(".filtros-servicios24 select").last()];
  await expect(cuenta).toContainText("115");
  await caja.pressSequentially("shop.example.com", { delay: 5 });
  await expect(page).toHaveURL(/[?&]q=shop\.example\.com/);
  await expect(page.locator(".tarjeta-servicios24")).toHaveCount(1);
  await limpiar.click();
  await expect(caja).toHaveValue("");
  await expect(page).toHaveURL(/\/services$/);

  await app.selectOption("app:shop");
  await expect(page.locator(".tarjeta-servicios24")).toHaveCount(3);
  await acceso.selectOption("internal");
  await expect(page.locator(".tarjeta-servicios24")).toHaveCount(2);
  await expect(page).toHaveURL(/app=shop&access=internal/);
  await page.locator(".tarjeta-servicios24 h4 a").first().click();
  await expect(page).toHaveURL(/\/services\/shop\/api$/);
  await page.locator(".migas24 a").click();
  await expect(page).toHaveURL(/app=shop&access=internal/);
  await expect(page.locator(".tarjeta-servicios24")).toHaveCount(2);

  await page.goto("/services?access=lan");
  await expect(page.locator(".tarjeta-servicios24")).toHaveCount(1);
  await expect(page.locator(".tarjeta24-pie")).toContainText("8096");
  await page.goto("/services?group=other");
  await expect(page.locator(".tarjeta-servicios24")).toHaveCount(1);
  await page.goto("/services?q=nothing-like-this");
  await expect(page.locator(".vacio-servicios24")).toBeVisible();
  await limpiar.click();
  await expect(cuenta).toContainText("115");
});

test("a service says how to connect, who uses it and where it comes from", async ({ page, context }) => {
  await lleno(page);
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/services/shop/api");
  await expect(page.locator(".hero24 h1")).toHaveText("api · shop");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/services");
  const copiar = page.locator(".copiar24");
  await expect(copiar.nth(0)).toContainText("http://api.shop.svc.cluster.local:8080");
  await expect(copiar.nth(1)).toContainText("http://api:8080");
  await copiar.nth(0).locator("button").click();
  await expect(copiar.nth(0).locator("button")).toHaveText(/Copied|Copiado/);
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("http://api.shop.svc.cluster.local:8080");
  await page.locator(".dos-servicios24 details summary").click();
  await expect(copiar.nth(2)).toContainText("SERVICE_URL");
  await expect(page.locator(".rutas24")).toContainText("GET /orders");
  // A caller in the directory opens there; a job, its app; what rendimiento does not know, nothing.
  await expect(page.locator(".quien24")).toHaveCount(3);
  await expect(page.locator(".quien24").nth(0)).toHaveAttribute("href", "/services/shop/web");
  await expect(page.locator(".quien24").nth(1)).toHaveAttribute("href", "/apps/shop");
  await expect(page.locator("a.quien24")).toHaveCount(2);
  await expect(page.locator(".lectura24")).toContainText("684 ms");
  await expect(page.locator(".explorar24")).toHaveAttribute("href", /^\/universe\?barrio=centre&pueblo=shop&casa=/);
  await expect(page.locator(".datos-servicio")).toContainText("registry.example.lan/shop/api:152");
  await expect(page.locator('aside a[href="/apps/shop"]')).toBeVisible();
  await page.locator(".quien24").first().click();
  await expect(page.locator(".hero24 h1")).toHaveText("web · shop");
  await expect(page.locator('a.fuera24[href="https://shop.example.com"]')).toBeVisible();

  await page.goto("/services/music/player");
  await expect(page.locator('a.fuera24[href="http://192.0.2.7:8096"]')).toBeVisible();
  await page.goto("/services/shop/gone");
  await expect(page.locator('.vacio-servicios24 a[href="/services"]')).toBeVisible();
});

test("a directory that cannot be read says so and can be asked again", async ({ page }) => {
  let falla = true;
  await page.route(/\/api\/universe\?/, (route) => route.fulfill({ status: 400, json: { error: "no metrics here" } }));
  await page.route(/\/api\/services(\?|$)/, (route) => falla
    ? route.fulfill({ status: 400, json: { error: "the cluster does not answer" } })
    : route.fulfill({ json: { generated: new Date().toISOString(), entries } }));
  await page.goto("/services");
  await expect(page.locator(".falla-servicios .alert")).toContainText("the cluster does not answer");
  falla = false;
  await page.locator(".falla-servicios button").click();
  // Without the Universe there is no latency, and everything else is there.
  await expect(page.locator(".cuenta24 h2")).toContainText("115");
  await expect(page.locator(".falla-servicios, .tarjeta24-salud b")).toHaveCount(0);
});

test("the directory waits while the cluster is read for the first time", async ({ page }) => {
  let leido = false, veces = 0;
  await page.route(/\/api\/services(\?|$)/, (route) => {
    veces++;
    return route.fulfill({ json: leido ? { generated: new Date().toISOString(), entries: [] } : { entries: [], pending: true, generated: "" } });
  });
  await page.goto("/services");
  await expect(page.locator(".servicios24 .esq")).toBeVisible();
  await expect(page.locator(".cuenta24, .vacio-servicios24")).toHaveCount(0);
  // It asks again by itself.
  const antes = veces;
  leido = true;
  await expect(page.locator(".vacio-servicios24")).toBeVisible();
  expect(veces).toBeGreaterThan(antes);
  await expect(page.locator(".pueblo24 .flotante")).toHaveCount(0);
});

test("services stay inside their cards from a phone to a desk", async ({ page }) => {
  await lleno(page);
  for (const width of [320, 390, 768, 1024, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/services");
    await expect(page.locator(".tarjeta-servicios24").first()).toBeVisible();
    await cabe(page, width, ".tarjeta-servicios24, .filtros-servicios24");
    for (const id of ["shop/api", "cluster-things/thing-0"]) {
      await page.goto(`/services/${id}`);
      await page.locator(".dos-servicios24 details summary").click();
      await cabe(page, width, ".dos-servicios24 .panel24");
    }
  }
});
