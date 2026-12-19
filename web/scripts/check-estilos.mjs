// A page's stylesheet stays loaded after the person leaves the page, and the build may load it in any order: a class two
// pages style breaks one of them, and only after visiting the other. So each selector of a page's stylesheet in
// src/cotija must carry a class that no other page's stylesheet names. The shared ones are for every page.
import fs from "node:fs";
import postcss from "postcss";

const dir = new URL("../src/cotija/", import.meta.url);
const shared = new Set(["marco.css", "motivos.css", "numeros.css"]);
// Números, Uso and Señales de vida share this one; their own stylesheets may build on it.
const metrics = "metricas24.css";
const onMetrics = new Set(["uso24.css", "senales24.css"]);
const classes = (s) => [...s.matchAll(/\.([a-zA-Z][\w-]*)/g)].map((m) => m[1]);

const common = new Set();
const ofMetrics = new Set();
const pages = [];
const owners = new Map();
for (const file of fs.readdirSync(dir).filter((f) => f.endsWith(".css"))) {
  const selectors = [];
  postcss.parse(fs.readFileSync(new URL(file, dir), "utf8")).walkRules((r) => {
    if (!/keyframes$/.test(r.parent.name ?? "")) selectors.push(...r.selectors.map((s) => [s, r.source.start.line]));
  });
  if (shared.has(file) || file === metrics) {
    for (const [s] of selectors) for (const c of classes(s)) (file === metrics ? ofMetrics : common).add(c);
    continue;
  }
  pages.push([file, selectors]);
  for (const [s] of selectors) for (const c of classes(s)) owners.set(c, (owners.get(c) ?? new Set()).add(file));
}

const bad = pages.flatMap(([file, selectors]) =>
  selectors
    .filter(([s]) => !classes(s).some((c) => owners.get(c).size === 1 && !common.has(c) && (onMetrics.has(file) || !ofMetrics.has(c))))
    .map(([s, line]) => `src/cotija/${file}:${line} ${s}`),
);
if (bad.length) {
  console.error(`styles: ${bad.length} selectors carry no class of their own page, so they can change another one:\n${bad.join("\n")}`);
  process.exit(1);
}
console.log(`styles: ${pages.length} pages, none styles another`);
