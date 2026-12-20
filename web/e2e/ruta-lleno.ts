import type { Page } from "@playwright/test";

// A Ruta with work going on, for the tests that look at how it is drawn: the test server's has almost nothing. Example values only.
const hace = (h: number) => new Date(Date.now() - h * 3600e3).toISOString();
const log = (what: string, who: string, h: number, note = "", otros = {}) => ({ what, who, at: hace(h), note, ...otros });
const base = (id: number, title: string, app: string, status: string, h: number, otros: object = {}) => ({
  id, title, body: "", app, status, createdBy: "ana", byAgent: false, links: [], difficulty: 5, estimateMicros: 160000, estimateReason: "Son dos archivos y una prueba.",
  route: "platform", createdAt: hace(h + 3), updatedAt: hace(h), ...otros,
});

export const encargos = [
  base(118, "Publicar el mismo commit que pasó las pruebas", "tienda", "delivered", 4, {
    body: "Que la versión salga del commit probado, sin volver a construir.\n\n- Revise el paso de publicar\n- Agregue una prueba", keyName: "Codex", difficulty: 9, estimateMicros: 340000, spentMicros: 290000, runId: 2835,
    result: "El candidato está listo para revisar. La versión toma la imagen que ya pasó las pruebas.",
    delivery: { branch: "encargo-118-mismo-commit", pull: 452, open: true, known: true, repo: "ejemplo/tienda",
      choques: { encargo: 118, branch: "encargo-118-mismo-commit", sha: "ce7bb50", clean: true, turn: 1, of: 1 } },
    log: [log("created", "ana", 7), log("estimate", "ana", 7), log("taken", "Codex", 6, "", { rama: "encargo-118-mismo-commit" }), log("avance", "Codex", 5.5, "Revisé el alcance y preparé una rama de trabajo."),
      log("waiting", "Codex", 5.2, "ejecución 2835"), log("resumed", "Codex", 5, "La ejecución pasó."), log("delivered", "Codex", 4, "El candidato está listo para revisar.")],
  }),
  base(182, "Mostrar qué pasos corren en paralelo", "tienda", "taken", 0.1, { keyName: "Codex", difficulty: 7, estimateMicros: 220000, createdBy: "luis",
    log: [log("created", "luis", 3), log("taken", "Codex", 2), log("avance", "Codex", 0.1, "Tres pasos están corriendo a la vez.")] }),
  base(181, "Corregir la espera del ejecutor", "reservas", "waiting", 0.8, { keyName: "agente de código", difficulty: 6, estimateMicros: 190000, spentMicros: 80000, waitingRun: 2840, doing: "run:go test",
    log: [log("created", "ana", 4), log("taken", "agente de código", 2), log("waiting", "agente de código", 0.8, "ejecución 2840")] }),
  base(183, "Revisar el tiempo de respuesta de la API", "bienestar", "pending", 8, { body: "Nueve de cada diez peticiones tardan menos de 684 ms y el objetivo es de 500 ms.", route: "local", log: [log("created", "ana", 8)] }),
  base(184, "Programar el ensayo de restauración", "propinas", "pending", 9, { body: "Comprobar tablas, filas y migraciones en una copia aislada.", difficulty: 6, estimateMicros: 190000, log: [log("created", "ana", 9)] }),
];
const de = (id: number) => encargos.find((e) => e.id === id)!;
const fuera = { ...de(182), avances: 3, ultimoAvance: log("avance", "Codex", 0.1, "Tres pasos están corriendo a la vez."), rama: "vista-ejecuciones", ejecucion: { id: 2842, status: "running" }, ultimaNoticia: hace(0.1), sinNoticias: false };
export const cola = { mode: "easy", concurrency: 2, now: [de(181)], next: [de(184)], delivered: [], returned: [], fuera: [fuera], spentTodayMicros: 410000, capMicros: 20000000 };
const entrada = (id: number, kind: string, title: string, body: string, h: number, otros = {}) => ({
  id, kind, title, body, tags: ["tienda"], done: false, author: "ana", byAgent: false, createdAt: hace(h + 40), updatedAt: hace(h), ...otros,
});
export const entradas = [
  entrada(318, "nota", "Ejecuciones y detalle de la aplicación", "Bosquejo de cómo se vería la lista de **ejecuciones**.", 5),
  entrada(306, "decision", "Peldaños de una rama", "Se escogieron cinco peldaños porque cada uno responde una pregunta.", 26, { author: "Codex", byAgent: true }),
  entrada(281, "manual", "Ensayo de restauración aislado", "1. Cree el espacio\n2. Restaure la copia\n3. Cuente las filas", 60),
  entrada(201, "pendiente", "Comparar el trabajo y las fallas por nodo", "Cuando haya dos semanas de datos.", 80),
  entrada(194, "decision", "Cinco pestañas para cada aplicación", "Con más, nadie las leía.", 200),
];
const cargos = [
  { id: 395, keyId: 2, keyName: "Codex", purpose: "Diseño de las pantallas", startedAt: hace(6), entrega: "", pendientes: "" },
  { id: 391, keyId: 3, keyName: "agente de código", purpose: "Corregir la espera del ejecutor", startedAt: hace(30), endedAt: hace(28), entrega: "Quedó la prueba y el arreglo.", pendientes: "Falta medir." },
];
const lecciones = [
  { id: 1, parte: "desplegar", cuando: "una aplicación de Java en nodos arm64", hace: "Dar cinco minutos a la prueba de arranque", accion: "recomendar", estado: "confirmada", origen: "persona", autor: "ana", confirmadaPor: "ana", usos: 4, ultimoUso: hace(20), createdAt: hace(400) },
  { id: 2, parte: "pruebas", cuando: "hay una sesión vieja del almacenamiento", hace: "Comparar la sesión con el volumen antes del mantenimiento", accion: "avisar", estado: "por-confirmar", origen: "ejecucion", usos: 0, createdAt: hace(20) },
];
const ahora = [
  { keyId: 2, llave: "Codex", role: "collaborator", cargo: { id: 395, purpose: "Diseño de las pantallas", since: hace(6), entradas: [{ id: 318, title: "Ejecuciones", done: false }] },
    encargos: [{ id: 182, title: de(182).title, app: "tienda", status: "taken" }], ultima: { tool: "encargo_avance", at: hace(0.07), ok: true } },
  { keyId: 3, llave: "agente de código", role: "collaborator", encargos: [{ id: 181, title: de(181).title, app: "reservas", status: "waiting", waitingRun: 2840 }], ultima: { tool: "encargo_esperar", at: hace(0.8), ok: true } },
];

/** Answers la Ruta's questions with the example; vacia: a Ruta nobody wrote in yet. */
export async function llenarRuta(page: Page, vacia = false) {
  const respuestas: Record<string, unknown> = vacia ? {
    "/api/encargos": [], "/api/encargos/cola": { ...cola, now: [], next: [], fuera: [] }, "/api/ruta": [], "/api/comentarios": [], "/api/ruta/ahora": [], "/api/ruta/estado": {}, "/api/ruta/activity": { cargos: [], actions: [] },
    "/api/lecciones": { partes: ["desplegar", "pruebas"], usosMes: 0, lecciones: [] },
    "/api/ruta/portada": { asking: [], review: [], decide: [], yours: [], rate: [], unanswered: [], unowned: [], counts: { withAgents: 0, pendientes: 0, doneToday: 0, vividoNew: 0 }, latest: [] },
  } : {
    "/api/encargos": encargos, "/api/encargos/cola": cola, "/api/ruta": entradas, "/api/ruta/ahora": ahora, "/api/ruta/estado": {}, "/api/ruta/activity": { cargos, actions: [] },
    "/api/comentarios": [{ id: 1, encargoId: 118, author: "ana", byAgent: false, body: "¿También sirve para las copias de vista previa?", createdAt: hace(2) }],
    "/api/lecciones": { partes: ["desplegar", "pruebas"], usosMes: 4, lecciones },
    "/api/ruta/portada": { asking: [], review: [de(118)], decide: [], yours: [], rate: [], unanswered: [], unowned: [de(183), de(184)], counts: { withAgents: 2, pendientes: 1, doneToday: 1, vividoNew: 0 }, latest: [entradas[0]] },
  };
  for (const e of encargos) if (!vacia) respuestas[`/api/encargos/${e.id}`] = e;
  await page.route((u) => u.pathname in respuestas, (r) => {
    const u = new URL(r.request().url());
    if (r.request().method() !== "GET") return r.fallback();
    const kind = u.pathname === "/api/ruta" ? u.searchParams.get("kind") : "";
    return r.fulfill({ json: kind ? entradas.filter((e) => !vacia && e.kind === kind) : respuestas[u.pathname] });
  });
}
