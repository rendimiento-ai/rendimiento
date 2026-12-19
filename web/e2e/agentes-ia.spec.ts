import type { Page } from "@playwright/test";
import { test, expect } from "./vigia";

// The AI page in Cotija v24 (/ia): a stall with its awning for each agent, the chosen one's card (how far its permission
// goes, its model, the switch that pauses it) and what it spent, at every width. The server's answers are the test's own.

const hace = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const permisos = (modos: string) => ["code_read", "platform_read", "infra_read", "sandbox", "copies_read", "effects"]
  .map((permiso, i) => ({ permiso, modo: ({ s: "always", p: "ask", n: "off" } as Record<string, string>)[modos[i]], apps: [], set: false }));
const agente = (id: string, modos: string) => ({ id, kind: "agent", permisos: permisos(modos) });
const llamada = (id: number, source: string, costMicros: number) => ({
  id, at: hace(id * 900), source, provider: costMicros ? "platform" : "local", model: costMicros ? "claude-haiku-5-5" : "qwen3.5:4b",
  inputTokens: 1800, outputTokens: 240, costMicros, ok: true,
});
const sujetos = [
  agente("coder", "sspssn"), agente("diagnostician", "sspnnn"), agente("estimator", "snnnnn"), agente("vigia", "ssnnnn"), agente("clasificador", "snnnnn"),
  agente("platica", "snnnnn"), agente("resumen", "snnnnn"), agente("traductor", "snnnnn"), agente("aprendiz", "snnnnn"),
  { id: "mcp:7", kind: "mcp", name: "laptop-ana", role: "collaborator", permisos: permisos("sspssn") },
];

/** The page with its agents busy; what is saved stays for the next read. */
async function lleno(page: Page, sinModelo = false) {
  const guardado: Record<string, unknown>[] = [];
  const vista = {
    settings: {
      orgId: 1, provider: "platform", capMicros: 10_000_000, allowanceMicros: sinModelo ? 0 : 5_000_000, autoDiagnose: true, escalateTo: "", escalateLimit: 10,
      encargoAutoMicros: 500_000, codeAgent: "asked", codeConcurrency: 1, estimateLearn: true, autoEncargo: "off", updatedAt: hace(4000),
      agentes: { "agent: diagnostician": "local" } as Record<string, string>,
    },
    spentOwnMicros: 0, spentPlatformMicros: 1_380_000, localModel: sinModelo ? undefined : "qwen3.5:4b", platformAvailable: true, platformModel: "claude-haiku-5-5",
    escalations: 0, coderSandbox: true,
    usage: [
      ...Array.from({ length: 16 }, (_, i) => llamada(i + 1, i === 3 ? "agent: diagnostician (escalated)" : "agent: diagnostician", i === 3 ? 20_000 : 0)),
      ...Array.from({ length: 9 }, (_, i) => llamada(i + 20, "agent: coder", 120_000)),
      ...Array.from({ length: 5 }, (_, i) => llamada(i + 40, "agent: pregonero", 0)),
    ],
  };
  let alDia = { encendido: true, quien: "platform", cuando: "toda", sola: true, topeMicros: 250_000 };
  await page.route("**/api/ia", (r) => {
    if (r.request().method() === "PUT") {
      const { codeAgent, autoDiagnose, ...igual } = r.request().postDataJSON();
      guardado.push({ codeAgent, autoDiagnose, ...igual });
      if (codeAgent !== undefined) vista.settings.codeAgent = codeAgent;
      if (autoDiagnose !== undefined) vista.settings.autoDiagnose = autoDiagnose;
    }
    return r.fulfill({ json: vista });
  });
  await page.route("**/api/ia/agentes", (r) => { vista.settings.agentes = r.request().postDataJSON().agentes; return r.fulfill({ status: 204 }); });
  await page.route("**/api/ia/al-dia", (r) => {
    if (r.request().method() === "PUT") { alDia = r.request().postDataJSON(); guardado.push(alDia); }
    return r.fulfill({ json: alDia });
  });
  await page.route("**/api/permisos", (r) => r.fulfill({ json: { sujetos, dados: [], apps: ["shop"], reglas: [] } }));
  await page.emulateMedia({ reducedMotion: "reduce" });
  return guardado;
}

test("each agent has its stall, and the chosen one says what it does, what it may do and what it spent", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  await lleno(page);
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/ia");
  await expect(page.locator(".hero24 h1")).toHaveText(es ? "Agentes de IA" : "AI agents");
  await expect(page.locator(".secciones24 a[aria-current]")).toHaveAttribute("href", "/ia");
  await expect(page.locator(".pueblo24 .flotante")).toHaveCount(3);
  // The nine with permissions, «Put up to date», El Pregonero, the hummingbird and one key.
  await expect(page.locator(".puesto24")).toHaveCount(13);
  await expect(page.locator(".puesto24 .toldo24")).toHaveCount(13);
  await expect(page.locator('.puesto24[aria-pressed="true"]')).toHaveCount(1);

  await page.locator("#agente-diagnostician").click();
  await expect(page).toHaveURL(/\/ia\?tab=agentes&puesto=diagnostician$/);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  const ficha = page.locator(".ficha-ia24").first(), consumo = page.locator(".consumo24");
  await expect(ficha.locator("h2")).toHaveText(es ? "El agente diagnosticador" : "The diagnostician");
  await expect(ficha.locator(".sello24.ok")).toHaveText(es ? "Disponible" : "Available");
  await expect(ficha.locator(".alcance24 .ask")).toContainText(es ? "Ver la infraestructura de su app" : "See its app's infrastructure");
  await expect(ficha.locator(".alcance24 .off")).toContainText(es ? "Acciones con efecto" : "Actions with effect");
  await expect(ficha.locator("details")).toContainText("qwen3.5:4b");
  await expect(consumo.locator(".cifras-ia24 strong")).toHaveText(["$0.02", "16", "$1.38"]);
  await expect(consumo).toContainText(es ? "de las últimas 30" : "of the latest 30");
  await expect(consumo).toContainText("13.8");

  // The key: no model of the platform's, no switch and no calls of its own.
  await page.locator('[id="agente-mcp:7"]').click();
  await expect(ficha.locator("h2")).toContainText("laptop-ana");
  await expect(ficha.locator("select, .accion24")).toHaveCount(0);
  await expect(consumo.locator(".cifras-ia24 strong")).toHaveText(["$1.38"]);
  await page.goBack();
  await expect(ficha.locator("h2")).toHaveText(es ? "El agente diagnosticador" : "The diagnostician");
  expect(problemas).toEqual([]);
});

test("an agent is paused and turned on again, and its model is chosen on its card", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const guardado = await lleno(page);
  await page.goto("/ia?tab=agentes&puesto=coder");
  const ficha = page.locator(".ficha-ia24").first();
  const pausar = ficha.getByRole("button", { name: es ? "Pausar agente" : "Pause agent" });
  const encender = ficha.getByRole("button", { name: es ? "Encender agente" : "Turn agent on" });
  await pausar.click();
  await expect(encender).toBeVisible();
  // Only its own choice is sent, with the organization's as it was.
  expect(guardado[0]).toMatchObject({ codeAgent: "off", provider: "platform", capDollars: 10 });
  expect(guardado[0].autoDiagnose).toBeUndefined();
  await expect(page.locator("#agente-coder.apagado")).toContainText(es ? "En pausa" : "Paused");
  await encender.click();
  await expect(pausar).toBeVisible();
  expect(guardado[1]).toMatchObject({ codeAgent: "asked" });

  await page.locator("#agente-al-dia").click();
  await expect(ficha.locator("h2")).toHaveText(es ? "Poner al día" : "Put up to date");
  await pausar.click();
  await expect(encender).toBeVisible();
  expect(guardado[2]).toEqual({ encendido: false, quien: "platform", cuando: "toda", sola: true, topeMicros: 250_000 });

  await page.locator("#agente-diagnostician").click();
  await expect(ficha.locator("h2")).toHaveText(es ? "El agente diagnosticador" : "The diagnostician");
  await ficha.locator("select").selectOption("platform");
  await expect(ficha.locator("details p")).toContainText("claude-haiku-5-5");

  // Its drawer, and back to its card with the focus on what opened it.
  await ficha.locator("#cambiar24").click();
  await expect(page).toHaveURL(/agente=diagnostician$/);
  await expect(page.getByRole("dialog").locator("section#permisos .permisos-fila").first()).toBeAttached();
  await page.keyboard.press("Escape");
  await expect(page).toHaveURL(/puesto=diagnostician$/);
  await expect(ficha.locator("#cambiar24")).toBeFocused();
  expect(problemas).toEqual([]);
});

test("without a model the agents say so, and who does not administer cannot pause them", async ({ page }, info) => {
  const es = info.project.name === "es";
  await lleno(page, true);
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    await r.fulfill({ response: res, json: { ...(await res.json()), role: "collaborator", operator: false } });
  });
  await page.goto("/ia");
  await expect(page.locator(".ia-alert")).toBeVisible();
  await expect(page.locator(".ficha-ia24 .sello24.warn")).toHaveText(es ? "Ningún modelo le contesta" : "No model answers it");
  await expect(page.locator(".ficha-ia24 .accion24")).toHaveCount(0);
  await expect(page.locator(".ficha-ia24 select")).toBeDisabled();
  await expect(page.locator('.ia24 .sub24 a[href="/ia?tab=plataforma"]')).toHaveCount(0);
  await page.locator(".ia-alert a").click();
  await expect(page.locator(".ia-summary")).toBeVisible();
});

test("nothing leaves its card from a phone to a desk", async ({ page }) => {
  await lleno(page);
  for (const width of [320, 390, 768, 1024, 1280]) {
    await page.setViewportSize({ width, height: 844 });
    for (const tab of ["agentes&puesto=coder", "agentes&puesto=mcp:7", "resumen", "modelo", "reglas", "gasto", "plataforma"]) {
      await page.goto(`/ia?tab=${tab}`);
      await expect(page.locator(".ia-tab")).toBeVisible();
      if (tab.startsWith("agentes")) await expect(page.locator(".consumo24")).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth), `${tab} at ${width} px`).toBeLessThanOrEqual(width);
      const fuera = await page.locator(".puesto24, .ficha-ia24, .ia-tab > .card").evaluateAll((cajas) => cajas.flatMap((caja) => {
        const borde = caja.getBoundingClientRect();
        return [...caja.querySelectorAll("*")].filter((x) => {
          const r = x.getBoundingClientRect();
          return r.width > 0 && (r.right > borde.right + 1 || r.left < borde.left - 1);
        }).map((x) => `${x.tagName} ${x.textContent?.slice(0, 40)}`);
      }));
      expect(fuera, `${tab}: outside their card at ${width} px`).toEqual([]);
    }
  }
  // On a phone, choosing a stall brings its card up.
  await page.setViewportSize({ width: 390, height: 600 });
  await page.goto("/ia");
  await page.locator("#agente-coder").click();
  await expect(page.locator(".ficha-ia24").first()).toBeInViewport();
});
