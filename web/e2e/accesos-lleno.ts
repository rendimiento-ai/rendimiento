import type { Page } from "@playwright/test";

// Accesos with something in it: people, what agents ask for and may do, the platform's keys and the person's accounts.
// Made-up people and values, for the tests and the screenshots.
const dia = 86_400_000;
const hace = (dias: number) => new Date(Date.now() - dias * dia).toISOString();

export const miembros = (yo: string) => [
  { login: yo, role: "admin", addedBy: yo, createdAt: hace(300) },
  { login: "ana", role: "collaborator", addedBy: yo, createdAt: hace(120) },
  { login: "mateo@gitlab.example.com", role: "collaborator", addedBy: yo, createdAt: hace(60) },
  { login: "luz", role: "guest", addedBy: "ana", createdAt: hace(9) },
];
const permisos = (modo = "ask") => ["code_read", "platform_read", "infra_read", "sandbox", "copies_read", "effects"].map((permiso) => ({ permiso, modo: permiso === "code_read" ? "always" : modo, apps: [], set: true }));
export const permisosVista = {
  sujetos: [
    ...["coder", "diagnostician", "estimator", "vigia", "platica"].map((id) => ({ id, kind: "agent", permisos: permisos() })),
    { id: "mcp:7", kind: "mcp", name: "codex", role: "collaborator", permisos: permisos() },
  ],
  dados: [{ id: 3, sujeto: "coder", permiso: "infra_read", app: "tienda", alcance: "encargo", encargoId: 118, grantedBy: "ana", grantedAt: hace(0.1) }],
  apps: ["tienda", "pagos"], reglas: [], acciones: [],
};
export const pedidos = [
  { id: 880001, sujeto: "coder", permiso: "infra_read", app: "tienda", tool: "infra_read", que: "ver los eventos y los registros de tienda", porQue: "El despliegue se agotó; los eventos dicen si el pod quedó sin lugar.",
    ventana: "los últimos 10 min", encargoId: 118, encargoTitle: "Por qué tarda la página de pago", askedBy: "agente de código", askedAt: hace(0.01) },
  { id: 880002, sujeto: "mcp:7", permiso: "effects", app: "tienda", accion: "rerun:carrito", que: "relanzar la ejecución de la rama carrito", porQue: "Falló por el clúster.", askedBy: "codex", askedAt: hace(0.02), keyName: "codex", cargoId: 4 },
];
const ajuste = (id: string, ...v: string[]) => ({ id, cambiable: true, valores: v.map((value, i) => ({ key: `${id}${i}`, value, env: id.toUpperCase() })) });
export const llaves = {
  llaves: [
    { id: "cloudflare", set: true, cambiable: true, venceEn: hace(-6), zonas: 1, cambiadaPor: "ana", cambiadaEn: hace(80) },
    { id: "correo", set: true, cambiable: true, venceEn: hace(-54) }, { id: "ia", set: true, cambiable: true },
    { id: "r2", set: false, cambiable: true, usuario: true }, { id: "registros", set: true, cambiable: true, usuario: true }, { id: "umami", set: true, cambiable: true, usuario: true },
  ],
  ajustes: [ajuste("registro", "registry.example.lan"), ajuste("dns", "example.com", "203.0.113.10"), ajuste("emisor", "letsencrypt"), ajuste("almacenamiento", "local-path"), ajuste("entrada", "traefik"), ajuste("direccion", "rendimiento.example.com")],
  helm: ["DATABASE_URL", "ENCRYPTION_KEY", "MODE"],
};

/** Answers the calls of Accesos with the above; `vacia` with nothing asked for nor linked. Only what is read. */
export async function llenarAccesos(page: Page, vacia = false) {
  const lee = (que: string | RegExp, json: unknown) => page.route(que, (r) => (r.request().method() === "GET" ? r.fulfill({ json }) : r.fallback()));
  let yo = "ana";
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    const me = await res.json();
    yo = me.login ?? yo;
    return r.fulfill({ response: res, json: { ...me, operator: true, cluster: true, buzon: true, mercado: true, role: "admin" } });
  });
  await page.route("**/api/members", (r) => (r.request().method() === "GET" ? r.fulfill({ json: miembros(yo) }) : r.fallback()));
  await lee("**/api/permisos", permisosVista);
  await page.route("**/api/ruta/portada*", async (r) => {
    const res = await r.fetch();
    return r.fulfill({ response: res, json: { ...(await res.json()), permisos: vacia ? [] : pedidos } });
  });
  await lee("**/api/llaves", llaves);
  await lee("**/api/me/factors", vacia ? [] : [{ connectionId: 1, name: "Directorio", login: yo, recoveryLeft: 6, createdAt: hace(90) }]);
  await page.route("**/api/me/identities", (r) => (r.request().method() === "GET" ? r.fulfill({ json: {
    login: yo, github: true, gitlab: [{ id: 1, host: "gitlab.example.com" }, { id: 2, host: "gitlab.example.net" }], bitbucket: [], forgejo: [],
    identities: vacia ? [] : [{ login: yo, forja: "gitlab", baseUrl: "https://gitlab.example.com", externalId: "9", username: "jr-equipo", createdAt: hace(40) }],
  } }) : r.fallback()));
}
