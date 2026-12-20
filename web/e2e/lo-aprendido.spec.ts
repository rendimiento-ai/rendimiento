import { test, expect } from "./vigia";

// Lo aprendido, a place of the Ruta: the person teaches rendimiento a lesson (it holds at once, with their name), finds
// it by its part, pauses it and takes it up again. A lesson a part proposed waits for a yes: the page offers «Yes,
// learn this» and «No, it was something else» (answered by the browser here: the API makes only a person's lessons).
test("what was learned: teach a lesson, find it by its part, pause it, and confirm a proposed one", async ({ page, problemas }, info) => {
  const es = info.project.name === "es";
  const hace = `darle 5 minutos a la sonda ${info.project.name} ${Date.now()}`;
  await page.goto("/ruta?tab=aprendido");
  await expect(page.getByRole("heading", { name: es ? "Lecciones del equipo" : "The team's lessons", level: 2 })).toBeVisible();

  // Teach it something.
  const forma = page.locator(".lec-ensenar");
  await forma.getByLabel(es ? "Lo que sabe" : "What you know").fill(hace);
  await forma.getByText(es ? "Pruebas" : "Tests", { exact: true }).click();
  await forma.getByLabel(es ? "Cuándo aplica" : "When it applies").fill("una app con language: java en nodos arm64");
  await forma.getByText(es ? "esperar" : "wait", { exact: true }).click();
  await forma.getByRole("button", { name: es ? "Enseñarle" : "Teach it" }).click();
  const tarjeta = page.locator(".lec-tarjeta", { hasText: hace });
  await expect(tarjeta).toBeVisible();
  await expect(tarjeta.locator(".lec-sello")).toContainText(es ? "se la enseñó" : "taught by");
  await expect(tarjeta).toContainText(es ? "Pruebas" : "Tests");
  await expect(forma.getByLabel(es ? "Lo que sabe" : "What you know")).toHaveValue("");

  // By its part; another part's filter does not show it.
  await page.locator(".lec-filtros").getByRole("button", { name: es ? /^Construcción/ : /^Build/ }).click();
  await expect(tarjeta).toHaveCount(0);
  await page.locator(".lec-filtros").getByRole("button", { name: es ? /^Pruebas/ : /^Tests/ }).click();
  await expect(tarjeta).toBeVisible();

  // Its fold has when it applies and what can be done with it. Paused it stops applying and keeps its history; taken up again it holds.
  await tarjeta.locator("summary").click();
  await tarjeta.getByRole("button", { name: es ? "Pausar" : "Pause" }).click();
  await expect(tarjeta.locator(".lec-sello")).toHaveText(es ? "pausada" : "paused");
  await tarjeta.getByRole("button", { name: es ? "Retomar" : "Take it up again" }).click();
  await expect(tarjeta.locator(".lec-sello")).toContainText(es ? "se la enseñó" : "taught by");
  const guardada = await page.request.get("/api/lecciones");
  expect(JSON.stringify(await guardada.json())).toContain(hace);

  // A lesson a part proposed: it waits for a yes, and says where it came from.
  const propuesta = {
    id: 999001, parte: "construir", cuando: "la imagen base de un FROM no tiene arm64", hace: "esperarla y revisar cada hora", accion: "esperar",
    estado: "por-confirmar", origen: "ejecucion", origenRef: "1976", autor: "construir", autorTipo: "plataforma",
    creada: new Date().toISOString(), actualizada: new Date().toISOString(), usos: 0,
  };
  await page.route("**/api/lecciones", async (r) => {
    if (r.request().method() !== "GET") return r.continue();
    const res = await r.fetch();
    const v = await res.json();
    return r.fulfill({ response: res, json: { ...v, lecciones: [propuesta, ...v.lecciones] } });
  });
  let dicho = "";
  await page.route("**/api/lecciones/999001/estado", (r) => {
    dicho = r.request().postDataJSON().estado;
    return r.fulfill({ json: { ...propuesta, estado: dicho, confirmadaPor: "p0dxD" } });
  });
  await page.reload();
  const otra = page.locator(".lec-tarjeta", { hasText: "esperarla y revisar cada hora" });
  await expect(otra.locator(".lec-sello")).toHaveText(es ? "por confirmar" : "to confirm");
  await expect(otra).toContainText(es ? "de la ejecución 1976" : "from run 1976");
  await expect(otra).toContainText(es ? "todavía no se aplica" : "not applied yet");
  await expect(otra.getByRole("button", { name: es ? "No, fue otra cosa" : "No, it was something else" })).toBeVisible();
  await otra.getByRole("button", { name: es ? "Sí, aprende esto" : "Yes, learn this" }).click();
  await expect(otra.locator(".lec-sello")).toContainText(es ? "confirmada por p0dxD" : "confirmed by p0dxD");
  expect(dicho).toBe("confirmada");
});
