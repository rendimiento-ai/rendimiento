import { test, expect } from "./vigia";

// The infrastructure agent on the Infrastructure page (Ruta 203): what it saw, why it matters and its action, its mode,
// and what it did. The test server has no cluster, so the page's answers are the browser's own.
const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const informe = {
  generatedAt: hace(5), overall: "ok", summary: "",
  cluster: { distribution: "k3s", name: "k3s", version: "v1.34.1", nodes: 1, nodesReady: 1, pods: 8, namespaces: 4 },
  providers: [], checks: [], problems: [],
  nodes: [{ name: "nodo-a", roles: ["worker"], ready: true, arch: "arm64", os: "Linux", kubelet: "v1.34.1", pods: 4, cpuCores: 4, memBytes: 8 * 1024 ** 3, cpuReserved: 1, memReserved: 1024 ** 3 }],
};
const demonio = {
  id: 1, clave: "demonio/bk/buildkitd-1", tipo: "demonio", nodo: "nodo-b", accion: "reiniciar-demonio", objetivo: "bk/buildkitd-1", segura: true,
  datos: { pod: "buildkitd-1", reinicios: 14, razon: "CrashLoopBackOff", minutos: 40 }, primera: hace(3600), ultima: hace(60),
};
const memoria = {
  id: 2, clave: "memoria/gpu-node", tipo: "memoria", nodo: "gpu-node", accion: "sin-ci", objetivo: "gpu-node",
  datos: { usadaPct: 92, usadaGB: 7.4, totalGB: 8, minAqui: 11, minOtros: 1.2, veces: 9.2 }, primera: hace(7200), ultima: hace(60),
};
const vista = (o: Record<string, unknown> = {}) => ({
  disponible: true, ajuste: { modo: "pedir", ultima: hace(60) }, modos: ["mirar", "pedir", "solo"], hallazgos: [demonio, memoria], hechos: [], disco: true, ...o,
});

test("the infrastructure agent: what it saw, a yes, and its mode", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    r.fulfill({ response: res, json: { ...(await res.json()), cluster: true, operator: true, role: "admin" } });
  });
  await page.route(/\/api\/(environment|platform)\//, (r) => r.fulfill({ status: 404, json: { error: "not here" } }));
  await page.route("**/api/environment", (r) => r.fulfill({ json: informe }));
  let actual = vista();
  const pedidos: string[] = [];
  await page.route("**/api/environment/agente", (r) => {
    if (r.request().method() === "PUT") {
      pedidos.push(`modo ${r.request().postDataJSON().modo}`);
      actual = { ...actual, ajuste: { ...actual.ajuste, modo: r.request().postDataJSON().modo } };
    }
    return r.fulfill({ json: actual });
  });
  await page.route("**/api/environment/agente/hallazgos/*/hacer", (r) => {
    pedidos.push(`hacer ${r.request().url().split("/").at(-2)}`);
    actual = vista({
      hallazgos: [memoria],
      hechos: [{ id: 1, at: hace(1), tipo: "demonio", nodo: "nodo-b", accion: "reiniciar-demonio", objetivo: "bk/buildkitd-1", datos: demonio.datos, por: "p0dxD", ok: true }],
    });
    return r.fulfill({ json: actual });
  });
  await page.goto("/infraestructura");

  const seccion = page.locator("#agente-infra");
  await expect(seccion.getByRole("heading", { name: es ? "Lo que ve el agente de la infraestructura" : "What the infrastructure agent sees" })).toBeVisible();
  const tarjetas = seccion.locator(".agente-infra-tarjeta");
  await expect(tarjetas).toHaveCount(2);
  await expect(tarjetas.first()).toContainText(es ? "El demonio de BuildKit de nodo-b no arranca: 14 reinicios" : "The BuildKit daemon on nodo-b does not start: 14 restarts");
  await expect(tarjetas.nth(1)).toContainText(es ? "gpu-node tiene la memoria al 92 %" : "gpu-node has its memory at 92 %");
  await expect(tarjetas.nth(1)).toContainText("rendimiento.ai/construye=no");

  // A yes restarts the daemon, and it shows in what it did, with whose yes.
  await tarjetas.first().getByRole("button", { name: es ? "Reiniciarlo" : "Restart it" }).click();
  await expect(tarjetas).toHaveCount(1);
  await expect(seccion.locator(".agente-infra-hechos li")).toContainText(es ? "con permiso de p0dxD" : "with p0dxD's yes");

  // Only looking: the actions go, and what it would do is said.
  await seccion.getByRole("radio", { name: es ? "Solo mirar" : "Only look" }).check();
  await expect(seccion.getByRole("button", { name: es ? "Ponerle la etiqueta" : "Put the label" })).toHaveCount(0);
  await expect(tarjetas.first()).toContainText(es ? "Lo haría, pero ahora solo mira." : "It would do it, but it only looks now.");
  expect(pedidos).toEqual(["hacer 1", "modo mirar"]);
  expect(problemas).toEqual([]);
});
