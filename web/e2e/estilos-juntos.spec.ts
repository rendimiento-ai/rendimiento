import { expect, test } from "./vigia";

// Each page brings its own stylesheet, and it stays when the person goes on to another page. A page must look the same
// opened by itself and reached after all the others (scripts/check-estilos.mjs looks for the cause).
// pushState changes the URL before React commits the new page. The previous
// page also has a hero and no skeletons, so identify the destination first.
const destino = {
  "/": ".hero24 p[data-listo]",
  "/new": ".nueva24",
  "/ia": ".ia24",
  "/universe": ".universo24 [data-listo]",
  "/numeros": "#visitas[data-listo]",
  "/uso": ".uso24",
  "/senales": ".senales24 #senales",
  "/ruta": ".ruta24 .portada",
  "/problems": ".ropa-plaza24",
  "/mercado": ".ropa-plaza24",
  "/members": ".accesos24 .persona-accesos24",
  "/accesos/permisos": ".accesos24 .permisos-tarjeta",
};
type Pagina = keyof typeof destino;
const paginas = Object.keys(destino) as Pagina[];

for (const width of [1280, 390])
  test(`the pages keep their layout after visiting the others, at ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const abrir = async (a: Pagina) => {
      await expect(page.locator("main " + destino[a]).first(), a).toBeVisible();
      if (a === "/numeros") {
        // Visits and delivery load independently. An error also marks visits
        // as settled, but the error screen is not the layout being compared.
        await expect(page.locator("#entregas .delivery24 .stats24")).toBeVisible();
        await expect(page.locator("#visitas .n24-retry")).toHaveCount(0);
      }
      await expect(page.locator("main .hero24 h1")).toBeVisible();
      await expect(page.locator("main [aria-busy='true']"), a).toHaveCount(0);
      await page.evaluate(() => document.fonts.ready);
    };
    // How each block of the page is laid out, not its size: the data may change between the two visits.
    const trazo = () =>
      page.locator("main").evaluate((main) =>
        [...main.querySelectorAll('[class*="24"]')]
          .filter((e) => !e.closest("svg") && !e.closest(".secciones24"))
          .map((e) => {
            const s = getComputedStyle(e);
            return [e.className, s.display, s.flexDirection, s.gridAutoFlow, s.padding, s.fontSize, s.borderRadius].join(" | ");
          })
          .filter((x, i, all) => all.indexOf(x) === i),
      );
    const solas: Record<string, string[]> = {};
    for (const a of paginas) {
      await page.goto(a);
      await abrir(a);
      solas[a] = await trazo();
      expect(solas[a].length, a).toBeGreaterThan(3);
    }
    // Now without reloading: the stylesheets pile up.
    await page.goto(paginas[0]);
    const ir = async (a: Pagina) => {
      await page.evaluate((to) => {
        history.pushState({}, "", to);
        dispatchEvent(new PopStateEvent("popstate", { state: {} }));
      }, a);
      await expect(page).toHaveURL((u) => u.pathname === a);
      await abrir(a);
    };
    for (const a of paginas) await ir(a);
    for (const a of paginas) {
      await ir(a);
      await expect.poll(trazo, { message: a }).toEqual(solas[a]);
    }
  });
