// Opens an app's pages in its copy, as a phone and as a computer, and says what is hard to use on each. It runs with
// node -e in the app's own tests image, which has Playwright and its browsers. It only looks: it never clicks or types.
// One line per page: "@@usable" and what was found, as JSON; "@@captura" and the page's picture (JPEG, base64).
const base = process.env.BASE_URL, paths = JSON.parse(process.env.USABLE_PATHS);
const sizes = [{ width: 390, height: 844, phone: true }, { width: 1280, height: 800, phone: false }];
const tallest = 3000; // px of a page that its picture shows
let room = 4 << 20; // bytes of pictures that the task's log takes

function playwright() {
  for (const m of ["@playwright/test", "playwright", "playwright-core", "playwright-chromium"]) {
    try { return require(m); } catch (e) { if (e.code !== "MODULE_NOT_FOUND") throw e; }
  }
  return null;
}

// Runs in the page.
function look(phone) {
  const MOST = 200; // findings of each rule on a page: cutting them would make an old one look new when another is fixed
  const found = [], times = {}, seen = new Set();
  const clean = (s) => (s || "").replace(/\s+/g, " ").trim();
  const cut = (s) => (s.length > 60 ? s.slice(0, 57) + "…" : s);
  const label = (el) => {
    const ids = clean(el.getAttribute("aria-labelledby")).split(" ").filter(Boolean);
    const by = clean(ids.map((id) => document.getElementById(id)?.textContent || "").join(" "));
    const pic = [...el.querySelectorAll("img[alt], [aria-label], svg title")].map((x) => x.getAttribute("alt") || x.getAttribute("aria-label") || x.textContent).join(" ");
    const field = /^(INPUT|SELECT|TEXTAREA)$/.test(el.tagName);
    const own = field
      ? clean([...(el.labels || [])].map((l) => l.textContent).join(" ")) || clean(el.placeholder) || (/^(submit|button|reset)$/.test(el.type) ? clean(el.value) || el.type : "") || (el.type === "image" ? clean(el.alt) : "")
      : clean(el.innerText ?? el.textContent);
    return by || clean(el.getAttribute("aria-label")) || own || clean(pic) || clean(el.getAttribute("title"));
  };
  // How a person finds it: its text, else its id, a class or its tag.
  const name = (el) => {
    const text = label(el) || clean(el.innerText);
    const tag = el.tagName.toLowerCase();
    if (text) return cut(text);
    const cls = typeof el.className === "string" ? clean(el.className).split(" ")[0] : "";
    return cut(tag + (el.id ? "#" + el.id : cls ? "." + cls : ""));
  };
  const shown = (el) => {
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && el.checkVisibility({ opacityProperty: true, visibilityProperty: true, contentVisibilityAuto: true }) && r.bottom + scrollY > 0 && r.right + scrollX > 0;
  };
  const say = (rule, el, r, detail, what = name(el)) => {
    const key = rule + "|" + what;
    if (seen.has(key)) return;
    seen.add(key);
    times[rule] = (times[rule] || 0) + 1;
    if (times[rule] > MOST) return;
    const n = Math.round;
    found.push({ rule, what, detail, tag: el.tagName.toLowerCase(), x: n(r.left + scrollX), y: n(r.top + scrollY), w: n(r.width), h: n(r.height) });
  };

  // Wider than the screen: the innermost thing that sticks out the most.
  const wide = document.documentElement.clientWidth, over = document.documentElement.scrollWidth - wide;
  if (over > 1) {
    const held = (el) => {
      for (let p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
        if (getComputedStyle(p).overflowX !== "visible") return true;
      }
      return false;
    };
    let most = null, right = wide + 1;
    for (const el of document.body.querySelectorAll("*")) {
      const r = el.getBoundingClientRect();
      if (r.right + scrollX >= right && r.width > 0 && shown(el) && !held(el)) { most = el; right = r.right + scrollX; }
    }
    if (most) say("wide", most, most.getBoundingClientRect(), String(over));
    else say("wide", document.body, document.body.getBoundingClientRect(), String(over));
  }

  // What is pressed: big enough for a finger (on a phone), and with a name.
  for (const el of document.querySelectorAll("a[href], button, input, select, textarea, summary, [role=button], [role=link], [role=tab], [role=checkbox], [role=switch]")) {
    if (el.type === "hidden" || el.disabled || !shown(el) || el.closest("[aria-hidden=true], [inert]")) continue;
    let r = el.getBoundingClientRect();
    if (!label(el)) say("name", el, r, "");
    if (!phone) continue;
    if (/^(checkbox|radio)$/.test(el.type) && el.labels?.[0] && shown(el.labels[0])) {
      const l = el.labels[0].getBoundingClientRect();
      if (l.width * l.height > r.width * r.height) r = l; // its label is pressed too
    }
    // A link inside a sentence is as tall as its line, and that is fine.
    const inText = getComputedStyle(el).display === "inline" && [...el.parentElement.childNodes].some((n) => n.nodeType === 3 && clean(n.data).length > 1);
    if (!inText && (r.width < 43.5 || r.height < 43.5)) say("small", el, r, Math.round(r.width) + "×" + Math.round(r.height));
  }

  // Text: large enough, and that stands out from what is behind it.
  const ctx = Object.assign(document.createElement("canvas"), { width: 1, height: 1 }).getContext("2d", { willReadFrequently: true });
  const colors = new Map();
  const color = (css) => {
    if (!colors.has(css)) {
      ctx.clearRect(0, 0, 1, 1);
      ctx.fillStyle = css;
      ctx.fillRect(0, 0, 1, 1);
      const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1).data;
      colors.set(css, [r, g, b, a / 255]);
    }
    return colors.get(css);
  };
  const on = (top, back) => [0, 1, 2].map((i) => top[i] * top[3] + back[i] * (1 - top[3])).concat(1);
  const light = (c) => [0.2126, 0.7152, 0.0722].reduce((s, k, i) => { const v = c[i] / 255; return s + k * (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4); }, 0);
  // What is behind an element, or null when it cannot be known: a picture, a gradient or something see-through.
  const behind = (el) => {
    const layers = [];
    for (let p = el; p; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (s.backgroundImage !== "none" || s.opacity !== "1" || s.mixBlendMode !== "normal" || s.filter !== "none" || s.backgroundClip === "text") return null;
      const c = color(s.backgroundColor);
      if (c[3] > 0) layers.push(c);
      if (c[3] === 1) break;
      if (s.position === "absolute" || s.position === "fixed") return null; // it may lie over something else
    }
    return layers.reduceRight((back, c) => on(c, back), [255, 255, 255, 1]);
  };
  for (const el of document.body.querySelectorAll("*")) {
    if (el.closest("svg, script, style, noscript, template, [aria-hidden=true], [inert], :disabled, [aria-disabled=true]")) continue;
    const text = clean([...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data).join(" "));
    if (text.length < 2 || !shown(el)) continue;
    const s = getComputedStyle(el), size = parseFloat(s.fontSize), r = el.getBoundingClientRect();
    if (size > 0 && size < 11.5) say("tiny", el, r, String(Math.round(size * 10) / 10), cut(text));
    const back = behind(el);
    if (!back || s.textShadow !== "none") continue;
    const a = light(on(color(s.color), back)), b = light(back);
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    const need = size >= 24 || (size >= 18.66 && Number(s.fontWeight) >= 700) ? 3 : 4.5;
    if (ratio < need - 0.05) say("contrast", el, r, ratio.toFixed(1) + "/" + need, cut(text));
  }
  // A page that is too wide counts its height zoomed out, on a phone.
  const tall = over > 1 ? Math.ceil(document.body.getBoundingClientRect().bottom + scrollY) : document.documentElement.scrollHeight;
  return { found, height: Math.max(tall, phone ? 844 : 800) };
}

(async () => {
  const pw = playwright();
  if (!pw) return console.log("@@usable-no\tplaywright");
  const browser = await pw.chromium.launch();
  for (const path of paths) for (const size of sizes) {
    const out = { path, width: size.width, findings: [] };
    const context = await browser.newContext({ viewport: { width: size.width, height: size.height }, isMobile: size.phone, hasTouch: size.phone, reducedMotion: "reduce", ignoreHTTPSErrors: true });
    let picture = "";
    try {
      const page = await context.newPage();
      page.on("dialog", (d) => d.dismiss().catch(() => {}));
      const res = await page.goto(new URL(path, base).href, { waitUntil: "load", timeout: 20000 });
      await page.waitForLoadState("networkidle", { timeout: 4000 }).catch(() => {});
      const at = new URL(page.url());
      if (at.origin !== new URL(base).origin) out.error = "away";
      else if (res && res.status() >= 400) out.error = "HTTP " + res.status();
      else {
        const end = at.pathname + at.search;
        if (end !== path) out.ended = end.slice(0, 200);
        const got = await page.evaluate(look, size.phone);
        out.findings = got.found;
        out.height = Math.min(got.height, tallest);
        if (got.found.length) {
          picture = (await page.screenshot({ type: "jpeg", quality: 45, scale: "css", fullPage: true, animations: "disabled", clip: { x: 0, y: 0, width: size.width, height: Math.max(out.height, 1) } })).toString("base64");
        }
      }
    } catch (e) {
      out.error = /Timeout/.test(String(e && e.name) + String(e)) ? "timeout" : "no answer";
      console.log(String(e).slice(0, 300));
    }
    await context.close().catch(() => {});
    console.log("@@usable\t" + JSON.stringify(out));
    if (picture && picture.length <= Math.min(room, 1200000) && (room -= picture.length) >= 0) console.log("@@captura\t" + picture);
  }
  await browser.close();
  console.log("@@usable-fin");
})().catch((e) => { console.log(String(e).slice(0, 500)); process.exit(1); });
