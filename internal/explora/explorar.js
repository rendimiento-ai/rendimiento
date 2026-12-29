// The browser an agent explores an app's copy with. It runs with node -e in the app's own tests image, inside the copy's
// namespace, and does one action at a time that the platform asks for over HTTP, with a key only the two know. It answers
// with what a person would see, as text: what can be pressed or filled has a number, which the next action names.
// It never leaves the copy: another site is not opened, and nothing is sent to one. The value of a test secret is typed
// here and never said: an action names it {{NAME}}, and so does the text that comes back.
// With EXPLORA_SOLO_MIRAR it is in the published site, and only looks: nothing but a read leaves the browser, whatever the
// page or the agent tries, and it writes only where a search or a filter would be.
const http = require("node:http");
const base = process.env.BASE_URL, key = process.env.EXPLORA_LLAVE, port = Number(process.env.EXPLORA_PUERTO || 4199);
const secrets = (process.env.EXPLORA_SECRETOS || "").split(",").filter(Boolean).map((n) => [n, process.env[n] || ""]).filter(([, v]) => v);
const lookOnly = process.env.EXPLORA_SOLO_MIRAR === "1", place = lookOnly ? "site" : "copy";
const sizes = { phone: { width: 390, height: 844 }, computer: { width: 1280, height: 800 } };
const MOST = 9000; // characters of a page that are said
const IDLE = 5 * 60e3; // without a word from the platform, it ends

function playwright() {
  for (const m of ["@playwright/test", "playwright", "playwright-core", "playwright-chromium"]) {
    try { return require(m); } catch (e) { if (e.code !== "MODULE_NOT_FOUND") throw e; }
  }
  return null;
}
const hide = (s) => secrets.reduce((t, [n, v]) => t.split(v).join(`{{${n}}}`), String(s));
const fill = (s) => String(s ?? "").replace(/\{\{(\w+)\}\}/g, (all, n) => secrets.find(([k]) => k === n)?.[1] ?? all);

// Runs in the page: what a person sees, in order, and window.__explora, what has a number.
function see(most) {
  const clean = (s) => (s || "").replace(/\s+/g, " ").trim();
  const cut = (s, n = 160) => (s.length > n ? s.slice(0, n - 1) + "…" : s);
  const PRESS = "a[href], button, input, select, textarea, summary, [role=button], [role=link], [role=tab], [role=checkbox], [role=switch], [role=menuitem], [role=option], [contenteditable=true]";
  const refs = [], out = [];
  const shown = (el) => {
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && (!el.checkVisibility || el.checkVisibility({ opacityProperty: true, visibilityProperty: true }));
  };
  const name = (el) => {
    const by = clean((el.getAttribute("aria-labelledby") || "").split(" ").map((i) => document.getElementById(i)?.textContent || "").join(" "));
    const label = clean([...(el.labels || [])].map((l) => [...l.childNodes].filter((n) => !n.contains(el)).map((n) => n.textContent).join(" ") || l.textContent).join(" "));
    const field = /^(INPUT|SELECT|TEXTAREA)$/.test(el.tagName);
    return by || clean(el.getAttribute("aria-label")) || label || (field ? clean(el.placeholder) || clean(el.name) : clean(el.innerText)) || clean(el.querySelector("img[alt]")?.alt) || clean(el.title);
  };
  const say = (el) => {
    const n = refs.push(el), tag = el.tagName;
    let kind = el.getAttribute("role") || { A: "link", BUTTON: "button", SELECT: "list", TEXTAREA: "text field", SUMMARY: "fold" }[tag] || "field";
    let more = "";
    if (tag === "INPUT") {
      kind = /^(submit|button|reset|image)$/.test(el.type) ? "button" : /^(checkbox|radio)$/.test(el.type) ? el.type : `${el.type} field`;
      if (/^(checkbox|radio)$/.test(el.type)) more = el.checked ? " (on)" : " (off)";
      else if (el.type === "password") more = el.value ? " = (filled)" : " (empty)";
      else if (kind !== "button") more = el.value ? ` = "${cut(el.value, 80)}"` : " (empty)";
    } else if (tag === "TEXTAREA") more = el.value ? ` = "${cut(el.value, 80)}"` : " (empty)";
    else if (tag === "SELECT") more = ` = "${clean(el.selectedOptions[0]?.textContent)}" of: ${cut([...el.options].map((o) => clean(o.textContent)).join(" | "), 200)}`;
    else if (tag === "A") more = ` -> ${cut(el.getAttribute("href"), 80)}`;
    if (el.disabled || el.getAttribute("aria-disabled") === "true") more += " (disabled)";
    if (el.getAttribute("aria-invalid") === "true" || (el.validity && !el.validity.valid && el.value)) more += ` (not valid${el.validationMessage ? ": " + clean(el.validationMessage) : ""})`;
    out.push(`[${n}] ${kind} "${cut(name(el) || (kind === "button" ? clean(el.value) : "") || "no name", 100)}"${more}`);
  };
  const walk = (el) => {
    if (/^(SCRIPT|STYLE|NOSCRIPT|TEMPLATE|SVG)$/i.test(el.tagName) || el.getAttribute("aria-hidden") === "true") return;
    if (el.matches(PRESS)) { if (el.type !== "hidden" && shown(el)) say(el); return; }
    if (getComputedStyle(el).display === "none") return;
    const text = clean([...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data).join(" "));
    if (text && shown(el)) {
      const h = /^H([1-6])$/.exec(el.tagName);
      out.push((h ? "#".repeat(Number(h[1])) + " " : el.closest("[role=alert], [role=status]") ? "(message) " : "") + cut(text, 300));
    }
    if (el.tagName === "IMG" && el.alt && shown(el)) out.push(`(picture: ${cut(clean(el.alt), 80)})`);
    for (const c of el.children) walk(c);
    if (el.shadowRoot) for (const c of el.shadowRoot.children) walk(c);
  };
  if (document.body) walk(document.body);
  window.__explora = refs;
  const all = out.join("\n");
  return all.length > most ? all.slice(0, all.lastIndexOf("\n", most)) + "\n(the page goes on: open its other parts, or a narrower one)" : all;
}

// A page that closes halfway leaves promises nobody waits for: they never end the exploration.
process.on("unhandledRejection", (e) => console.log("(" + hide(String(e && e.message).split("\n")[0]).slice(0, 200) + ")"));

(async () => {
  const pw = playwright();
  if (!pw) { console.log("@@sin-navegador"); process.exit(3); }
  const home = new URL(base);
  const browser = await pw.chromium.launch();
  let device = "computer", news = [], page;
  const said = (s) => { const n = hide(String(s).replace(/\s+/g, " ")).slice(0, 240); if (news.length < 12 && !news.includes(n)) news.push(n); };
  const context = await browser.newContext({ viewport: sizes.computer, ignoreHTTPSErrors: true, serviceWorkers: "block", acceptDownloads: false });
  const NOT_SENT = "(the page tried to send something and it was not sent, because you only look: what fails for that is not a failure of the app)";
  if (lookOnly) { // a socket brings what the server says, and takes nothing to it
    if (!context.routeWebSocket) throw new Error("the tests' Playwright is too old to only look: it needs 1.48 or later");
    // What the browser could talk through without being asked here; a page does without them.
    await context.addInitScript(() => { for (const k of ["SharedWorker", "WebTransport", "RTCPeerConnection"]) delete window[k]; });
    await context.routeWebSocket(/.*/, (ws) => { ws.connectToServer(); ws.onMessage(() => said(NOT_SENT)); });
  }
  await context.route("**/*", (route) => {
    const q = route.request();
    if (lookOnly && !/^(GET|HEAD|OPTIONS)$/.test(q.method())) { said(NOT_SENT); return route.abort(); }
    let out = true;
    try { const u = new URL(q.url()); out = /^https?:$/.test(u.protocol) && u.origin !== home.origin; } catch { /* data: and blob: stay */ }
    if (!out) return route.continue();
    let top = q.isNavigationRequest();
    try { top = top && !q.frame().parentFrame(); } catch { /* a new tab has no frame yet: it is one */ }
    if (top) { said(`(it leads out of the ${place}, to ${new URL(q.url()).host}: not opened)`); return route.fulfill({ status: 204 }); }
    if (!/^(GET|HEAD|OPTIONS)$/.test(q.method())) { said(`(it tried to send something to ${new URL(q.url()).host}: not sent)`); return route.abort(); }
    return route.continue();
  });
  const listen = (p) => {
    p.on("dialog", (d) => { said(`(a box said «${d.message()}»: ${lookOnly ? "closed without accepting" : "accepted"})`); (lookOnly ? d.dismiss() : d.accept()).catch(() => {}); });
    p.on("pageerror", (e) => said(`(error in the page: ${e.message})`));
    p.on("response", (r) => { if (r.status() >= 500 && new URL(r.url()).origin === home.origin) said(`(the server answered ${r.status()} to ${r.request().method()} ${new URL(r.url()).pathname})`); });
  };
  page = await context.newPage();
  listen(page);
  let tab = Promise.resolve();
  context.on("page", (p) => { // a new tab: go on in it, unless it led out and stayed empty
    if (p === page) return;
    listen(p);
    tab = (async () => {
      await p.waitForURL((u) => u.protocol !== "about:", { timeout: 4000, waitUntil: "commit" }).catch(() => {});
      if (p.isClosed() || !p.url().startsWith("http")) { await p.close().catch(() => {}); return; }
      const before = page;
      page = p; page.setDefaultTimeout(8000); said("(it opened in a new tab)");
      await before.close().catch(() => {});
    })();
  });
  page.setDefaultTimeout(8000);

  const quiet = async () => {
    await page.waitForTimeout(150).catch(() => {}); // a new tab takes a moment to say so
    await tab;
    await page.waitForLoadState("domcontentloaded", { timeout: 8000 }).catch(() => {});
    await page.waitForLoadState("networkidle", { timeout: 2500 }).catch(() => {});
    await page.waitForTimeout(250);
  };
  const element = async (n) => {
    const h = (await page.evaluateHandle((i) => (window.__explora || [])[i - 1] || null, n)).asElement();
    if (!h) throw new Error(`nothing has the number ${n} on this page now`);
    return h;
  };
  const go = async (p) => {
    const u = new URL(p || "/", page.url().startsWith("http") ? page.url() : base);
    if (u.origin !== home.origin) throw new Error(`that is outside the ${place}`);
    const r = await page.goto(u.href, { waitUntil: "domcontentloaded", timeout: 20000 });
    if (r && r.status() >= 400) said(`(the page answered ${r.status()})`);
  };
  const acts = {
    look: async () => {},
    open: (a) => go(a.path),
    press: async (a) => (await element(a.ref)).click(),
    fill: async (a) => {
      const el = await element(a.ref), text = fill(a.text);
      const tag = await el.evaluate((e) => e.tagName + ":" + (e.type || ""));
      if (lookOnly && await el.evaluate((e) => /^(password|email|tel|file)$/.test(e.type) || (e.form && (e.form.method === "post" || !!e.form.querySelector("input[type=password], input[type=email], input[type=tel], input[type=file]")))))
        throw new Error("you only look at this site: that field sends someone's data, so nothing is written in it");
      if (tag.startsWith("SELECT")) await el.selectOption({ label: text });
      else if (/^INPUT:(number|date|time|month|week|range|color)/.test(tag)) await el.evaluate((e, v) => { // what a script, or a paste, can put there
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(e, v);
        e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true }));
      }, text);
      else await el.fill(text);
    },
    key: (a) => page.keyboard.press(String(a.text)),
    back: () => page.goBack({ waitUntil: "domcontentloaded" }),
    reload: () => page.reload({ waitUntil: "domcontentloaded" }),
    device: async (a) => { if (!sizes[a.text]) throw new Error("phone or computer"); device = a.text; await page.setViewportSize(sizes[device]); },
    network: async (a) => { await context.setOffline(a.text === "off"); },
  };

  let timer;
  const end = async () => { clearTimeout(timer); await browser.close().catch(() => {}); console.log("@@fin"); process.exit(0); };
  const wait = () => { clearTimeout(timer); timer = setTimeout(end, IDLE); };
  let turn = Promise.resolve(); // one action at a time
  http.createServer((req, res) => {
    const answer = (code, body) => { res.writeHead(code, { "content-type": "application/json" }); res.end(JSON.stringify(body)); };
    if (!key || req.headers["x-explora"] !== key) return answer(403, {});
    wait();
    let raw = "";
    req.on("data", (d) => { raw += d; if (raw.length > 64e3) req.destroy(); });
    req.on("end", () => {
      turn = turn.then(async () => {
        let a;
        try { a = JSON.parse(raw); } catch { return answer(400, {}); }
        if (a.action === "end") { answer(200, {}); return end(); }
        const out = { device };
        news = [];
        try {
          if (!acts[a.action]) throw new Error("no such action");
          await acts[a.action](a);
        } catch (e) { out.error = hide(String(e.message).split("\n")[0]).slice(0, 300); }
        try {
          await quiet();
          let u = new URL(page.url());
          if (/^https?:$/.test(u.protocol) && u.origin !== home.origin) { // the copy's own server sent it out
            said(`(it leads out of the ${place}, to ${u.host}: back to it)`);
            await page.goto(base, { waitUntil: "domcontentloaded", timeout: 20000 });
            await quiet();
            u = new URL(page.url());
            if (u.origin !== home.origin) throw new Error(`the ${place} sends its first page outside`);
          }
          out.path = u.origin === home.origin ? hide(u.pathname + u.search + u.hash) : ""; // "": the browser's own page, nothing opened
          out.title = hide(await page.title());
          out.text = hide(await page.evaluate(see, MOST));
        } catch (e) { out.error ??= hide(String(e.message).split("\n")[0]).slice(0, 300); }
        out.device = device; out.news = news;
        const pic = await page.screenshot({ type: "jpeg", quality: 55, timeout: 8000 }).catch(() => null);
        if (pic) out.picture = pic.toString("base64");
        answer(200, out);
      }).catch((e) => { try { answer(500, { error: hide(e.message) }); } catch { /* it was answered */ } });
    });
  }).listen(port, () => { wait(); console.log("@@listo"); });
})().catch((e) => { console.log("@@fallo " + hide(String(e.message).split("\n")[0]).slice(0, 300)); process.exit(4); });
