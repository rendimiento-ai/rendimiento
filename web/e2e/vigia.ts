import { test as base, expect, type Page } from "@playwright/test";

/**
 * What every test watches on its page: an error thrown in the browser (a
 * page that crashes renders nothing), an error written to the console, and
 * an API answer of 500. A test fails on any of them, even when what it
 * looked for was there.
 *
 * It also keeps a diary of what happened to the page (loads, navigations,
 * requests that failed, console warnings), printed only when the test
 * fails: in runs 3068 and 3069 an open search and an open hummingbird
 * vanished for two minutes, and nothing in the log said why.
 */
export const test = base.extend<{ problemas: string[] }>({
  // A request the page makes as its test ends may still be in the hands of a route of the test's (one that fetches
  // the real answer and changes it): with the browser closing, that fetch failed a test that had passed (run 2704).
  // The routes go before the page does, and what they were doing is let go.
  page: async ({ page }, use) => {
    await use(page);
    await page.unrouteAll({ behavior: "ignoreErrors" });
  },
  problemas: async ({ page }, use, info) => {
    const problemas = vigilar(page);
    const diario = anotar(page);
    await use(problemas);
    if (info.status !== info.expectedStatus) console.log(`the page's diary (${info.title}):\n${diario.join("\n") || "  (nothing)"}`);
    expect(problemas, "errors in the browser or the API").toEqual([]);
  },
});

/** What happened to the page, each line with the seconds since the test began. */
function anotar(page: Page): string[] {
  const diario: string[] = [];
  const inicio = Date.now();
  const nota = (s: string) => diario.push(`  ${((Date.now() - inicio) / 1000).toFixed(1)}s ${s}`);
  page.on("load", () => nota(`load ${page.url()}`));
  page.on("framenavigated", (f) => { if (f === page.mainFrame()) nota(`navigated ${f.url()}`); });
  page.on("requestfailed", (r) => nota(`request failed ${r.method()} ${r.url()}: ${r.failure()?.errorText ?? ""}`));
  page.on("console", (m) => { if (m.type() === "warning") nota(`console warning: ${m.text().slice(0, 300)}`); });
  page.on("crash", () => nota("the page crashed"));
  return diario;
}

export { expect };

/** Watches a page the test opened itself (another person's, say). */
export function vigilar(page: Page): string[] {
  const problemas: string[] = [];
  page.on("pageerror", (e) => problemas.push(`${page.url()}: ${e.message}`));
  page.on("console", (m) => {
    // A 4xx answer is logged by the browser too; the API's answers are checked below.
    if (m.type() === "error" && !m.text().startsWith("Failed to load resource")) problemas.push(`${page.url()}: console: ${m.text()}`);
  });
  page.on("response", async (r) => {
    if (r.status() >= 500 && new URL(r.url()).pathname.startsWith("/api/")) {
      problemas.push(`${r.request().method()} ${new URL(r.url()).pathname}: ${r.status()} ${(await r.text().catch(() => "")).slice(0, 300)}`);
    }
  });
  return problemas;
}
