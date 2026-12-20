import type { Page } from "@playwright/test";

// A Plaza with things going on, for the tests that look at how it is drawn. Example values only.
const hace = (h: number) => new Date(Date.now() - h * 3600e3).toISOString();
const dias = (...atras: number[]) => Object.fromEntries(atras.map((d) => [hace(d * 24).slice(0, 10), 1]));
const problema = (id: number, level: string, message: string, app: string, h: number, otros = {}) => ({
  id, level, message, app, detail: "", component: "api", attrs: "", count: 1, firstAt: hace(h + 60), lastAt: hace(h), days: dias(0), ...otros,
});

export const problemas = [
  problema(41, "ERROR", "rendimiento.yaml rejected; the push was not built", "tienda", 1, { detail: "services[0]: port must be between 1 and 65535", count: 3, attrs: "branch=limites-ci run=2840", days: dias(0, 2, 5) }),
  problema(42, "WARN", "CLOUDFLARE_API_TOKEN not set: DNS records must be created by hand", "", 5, { count: 4, days: dias(0, 1, 2, 9) }),
  problema(43, "WARN", "notification email failed", "", 30, { resolvedAt: hace(28), resolution: "a later email was sent", detail: "SMTP timeout", days: dias(1) }),
];
const item = (app: string, branch: string, otros: object) => ({ app, branch, sha: "ce7bb50".padEnd(40, "0"), title: branch, run: 2835, toca: [], clean: true, merges: true, moved: hace(3), ...otros });
export const bandeja = {
  limpias: 2,
  items: [
    item("tienda", "mismo-commit", { encargo: 118, title: "Publicar el mismo commit que pasó las pruebas", summary: "La versión toma la imagen que ya pasó las pruebas.", toca: ["interfaz"] }),
    item("reservas", "grupos", { encargo: 106, title: "Encuesta de fechas para los grupos", toca: ["migracion"], run: 2838 }),
    item("tienda", "limites-ci", { encargo: 181, title: "Corregir la espera del ejecutor", clean: false, con: [{ encargo: 118, branch: "mismo-commit", files: ["publicar.go"] }], despues: [118], run: 2841 }),
  ],
  topes: [{ app: "tienda", esperando: 2, tope: 3 }, { app: "reservas", esperando: 1, tope: 2 }],
  pregon: { listas: 3, limpias: 2, cuidado: 1, migraciones: 1, titular: "Dos entran limpias; Grupos cambia la base de datos.", puntos: ["Corregir la espera va después del encargo 118."] },
};
const accion = (id: number, h: number, quienTipo: string, quien: string, a: string, resultado: string, sobre: object, detalle: object = {}) => ({
  id, cuando: hace(h), quienTipo, quien, por: quienTipo === "agente" ? "mcp" : quienTipo === "persona" ? "web" : "control", accion: a, sobre, resultado, detalle, huellaAnterior: "a1", huella: "b2",
});
export const bitacora = [
  accion(912, 0.2, "agente", "Codex", "encargo_avance", "ok", { app: "tienda", id: "182" }, { argumentos: "encargo 182" }),
  accion(911, 0.5, "persona", "ana", "POST /api/encargos/{id}/review", "200", { id: "118" }, { comentario: "Falta la prueba" }),
  accion(910, 1, "agente", "agente de código", "ejecucion_lanzar", "409", { app: "reservas" }),
  accion(909, 26, "persona", "luis", "POST /api/apps/{app}/rollback", "202", { app: "tienda" }, { app: "tienda", version: 151 }),
  accion(908, 27, "plataforma", "rendimiento", "revertir", "the release did not become healthy", { app: "bienestar" }),
];
const linea = (id: number, h: number, level: string, process: string, msg: string, app = "", otros = {}) => ({ id, at: hace(h), level, process, msg, ...(app ? { app } : {}), ...otros });
export const lineas = [
  linea(11, 0.1, "WARN", "api", "GET /api/resumen · 684 ms", "tienda", { attrs: { route: "/api/resumen", ms: 684, status: 200 } }),
  linea(10, 0.2, "INFO", "traces", "Solicitud n.º 1268 · 200 · 581 ms", "tienda"),
  linea(9, 0.4, "ERROR", "worker", "Ejecución n.º 2840 · Se agotó el tiempo de espera del ejecutor", "reservas", { run: 2840, attrs: { step: "go test" } }),
  linea(8, 0.6, "INFO", "agents", "Encargo n.º 181 · Se consultó el registro de la prueba", "reservas"),
  linea(7, 0.9, "INFO", "control", "Versión n.º 10 · Verificación de salud completada", "bienestar"),
];
const puesto = (appId: number, app: string, tipo: string, nombre: string, owner: string, vivo = true) => ({
  appId, id: appId, app, name: app, owner, tipo, nombre, updatedAt: hace(appId * 9), status: { phase: vivo ? "Healthy" : "Progressing", services: vivo ? [{ name: "web", url: `https://${app}.example.com` }] : [] },
});
export const puestos = [puesto(1, "la-espiga", "negocio", "La Espiga", "ana"), puesto(2, "barro-y-agua", "portafolio", "Barro y Agua", "luis"), puesto(3, "fiesta-flores", "evento", "Fiesta de las flores", "ana"), puesto(4, "marta-luz", "personal", "Marta Luz", "marta", false)];
const pagina = { tipo: "negocio", idioma: "es", nombre: "La Espiga", lema: "Pan de masa madre y conchas recién hechas.", sobre: "Cada madrugada encendemos el horno de piedra.", paleta: "grana", detalles: [{ etiqueta: "Horario", texto: "Martes a domingo, 7 a 14 h" }], enlaces: [{ tipo: "instagram", valor: "@laespiga" }], galeria: [] };
const carta = (id: number, texto: string, h: number, estado: string, otros = {}) => ({ id, origen: "app", texto, idioma: "es", estado, clase: "nuevo", resumen: texto, createdAt: hace(h), coincidencias: [], clasificadaAt: hace(h), ...otros });
export const cartas = [
  carta(43, "¿Podrían avisarme cuando termine la prueba de restauración? Así puedo cerrar la pantalla sin perder el resultado.", 0.2, "por_revisar", { coincidencias: ["libro:guide/backups/", "opinion:41"], datos: { version: "0.200.0", modo: "cluster" }, borrador: "Gracias por la sugerencia. ¿Le serviría recibir el aviso en la campana, por correo o en ambos?" }),
  carta(42, "En el teléfono no alcanzo a leer el nombre completo del nodo en una ejecución.", 0.6, "por_revisar", { origen: "formulario", clase: "falla", nombre: "Julia", correo: "julia@example.com" }),
  carta(41, "¿Dónde puedo consultar las pruebas de mis respaldos?", 25, "respondido", { clase: "ya_existe", respuesta: "En Entorno, abra Respaldos.", respondidoPor: "ana", respondidoAt: hace(20) }),
];
const mias = [
  { id: 2, texto: cartas[0].texto, remoto: 43, visto: true, createdAt: hace(0.2) },
  { id: 1, texto: cartas[2].texto, remoto: 41, visto: true, createdAt: hace(25), respuesta: "En Entorno, abra Respaldos y busque la fecha de la última restauración correcta.", respondidoPor: "Equipo de rendimiento", respondidoAt: hace(20) },
];

/** Answers the Plaza's calls with the above; `vacia` with nothing. Only what is read: each test answers its own actions. */
export async function llenarPlaza(page: Page, vacia = false) {
  const lee = (que: string | RegExp, json: unknown) => page.route(que, (r) => (r.request().method() === "GET" ? r.fulfill({ json }) : r.fallback()));
  await page.route("**/api/me", async (r) => {
    const res = await r.fetch();
    return r.fulfill({ response: res, json: { ...(await res.json()), operator: true, buzon: true, mercado: true, cluster: true } });
  });
  await lee(/\/api\/problems\?/, { open: vacia ? 0 : 2, openForHours: 24, problems: vacia ? [] : problemas });
  await lee("**/api/problems/se-reparan", vacia ? [] : ["sync failed", "Reconciler error", "claim run"].map((mensaje) => ({ mensaje, deSiempre: true, quitado: false, cerrados: 2, ultimo: hace(30) })));
  await lee("**/api/bandeja", vacia ? { limpias: 0, items: [], topes: [] } : bandeja);
  await lee("**/api/pregonero", { apagado: false, horas: ["09:00"], horasEfectivas: ["09:00"], timeZone: "America/Mexico_City", correo: true });
  await lee(/\/api\/bitacora(\?|$)/, vacia ? [] : bitacora);
  await lee("**/api/bitacora/verificar", { revisados: vacia ? 0 : 912, anclaEstado: "ok", ancla: { id: 900, cuando: hace(1) } });
  await lee(/\/api\/aprobaciones/, vacia ? [] : [{ id: 7, app: "tienda", accion: "revertir", version: 151, motivo: "La versión 152 tarda el doble en responder.", pedidaPor: "Codex", estado: "pendiente", creada: hace(0.3), vence: hace(-20) }]);
  await lee(/\/api\/registro\?/, { lines: vacia ? [] : lineas, next: vacia ? undefined : "7" });
  await lee("**/api/mercado", { enabled: true, org: "paginas", puestos: vacia ? [] : puestos });
  await lee(/\/api\/mercado\/la-espiga$/, { puesto: puestos[0], pagina, dominio: "la-espiga.example.com", repo: "paginas/la-espiga" });
  await lee("**/api/zones", ["example.com"]);
  await page.route("**/api/mercado/preview", (r) => {
    const { pagina: p } = r.request().postDataJSON() as { pagina: typeof pagina };
    return r.fulfill({ json: { html: `<body style="font-family:serif;padding:24px;background:#fffaf0"><h1 style="color:#8e1b2c">${p.nombre || "…"}</h1><p>${p.lema ?? ""}</p><p>${p.sobre ?? ""}</p></body>` } });
  });
  await lee("**/api/opiniones", vacia ? [] : cartas);
  await lee("**/api/opiniones/cuenta", { porRevisar: vacia ? 0 : 2 });
  await lee(/\/api\/opiniones\/\d+$/, cartas[0]);
  await lee("**/api/al-equipo", { encendidos: true, vista: { texto: "", idioma: "es", datos: { version: "0.200.0", modo: "cluster", motor: "k8s", so: "linux" }, ficha: "huella" }, mios: vacia ? [] : mias });
}
