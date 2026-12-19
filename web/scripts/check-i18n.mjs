// Checks the Spanish catalog (src/i18n/es/<topic>.ts) against the UI: every
// phrase passed to t()/tn() as a literal must have a translation, with the
// same {placeholders}, and each phrase is in the catalog only once. Phrases passed through variables (tab labels, statuses)
// are not seen here; they are listed in the catalog by hand.
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

const src = new URL("../src/", import.meta.url).pathname;
const files = [];
const walk = (d) =>
  readdirSync(d).forEach((f) => {
    const p = join(d, f);
    if (statSync(p).isDirectory()) f !== "i18n" && walk(p);
    else if (/\.tsx?$/.test(f) && f !== "i18n.ts") files.push(p);
  });
walk(src);

const lit = String.raw`"((?:[^"\\]|\\.)*)"`;
const reT = new RegExp(String.raw`\bt\(\s*` + lit, "g");
const reTn = new RegExp(String.raw`\btn\(\s*[^,]+,\s*` + lit + String.raw`\s*,\s*` + lit, "g");
const used = new Map(); // phrase → file
for (const f of files) {
  const s = readFileSync(f, "utf8");
  for (const m of s.matchAll(reT)) used.set(JSON.parse(`"${m[1]}"`), f);
  for (const m of s.matchAll(reTn)) [m[1], m[2]].forEach((k) => used.set(JSON.parse(`"${k}"`), f));
}

// A catalog is one "English": "Spanish", a line, between its first and last line, with comments and blank
// lines: any other line is an error, so no phrase is left out of these checks unnoticed.
const errors = [];
const es = new Map();
const where = new Map(); // phrase → file:line
const reLine = new RegExp(String.raw`^  ` + lit + ": " + lit + ",$");
const catalogs = readdirSync(join(src, "i18n/es")).sort();
for (const f of catalogs) {
  const name = `src/i18n/es/${f}`;
  if (!/^[a-z-]+\.ts$/.test(f)) {
    errors.push(`${name}: the folder holds only catalogs, <topic>.ts`);
    continue;
  }
  let part = "before"; // before, in or after the object
  readFileSync(join(src, "i18n/es", f), "utf8").split("\n").forEach((line, i) => {
    const at = `${name}:${i + 1}`;
    if (/^\s*(\/\/.*)?$/.test(line)) return;
    if (part === "before" && line === "export default {") return void (part = "in");
    if (part === "in" && line === "} satisfies Record<string, string>;") return void (part = "after");
    const m = part === "in" && reLine.exec(line);
    if (!m) return void errors.push(`${at}: not a line of a catalog, expected   "English": "Spanish",   got ${line.trim()}`);
    const k = JSON.parse(`"${m[1]}"`);
    if (where.has(k)) return void errors.push(`${JSON.stringify(k)} is twice in the catalog: ${where.get(k)} and ${at}; keep one (src/i18n/es/general.ts if several topics use it)`);
    where.set(k, at);
    es.set(k, JSON.parse(`"${m[2]}"`));
  });
  if (part !== "after") errors.push(`${name}: expected export default { … } satisfies Record<string, string>;`);
}

const holes = (s) => (s.match(/\{\w+\}/g) ?? []).sort().join(" ");
for (const [k, f] of used) {
  if (!es.has(k)) errors.push(`missing Spanish for ${JSON.stringify(k)} (${f.slice(src.length)})`);
  else if (holes(k) !== holes(es.get(k))) errors.push(`placeholders differ for ${JSON.stringify(k)}: ${JSON.stringify(es.get(k))}`);
}
if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}
console.log(`i18n: ${used.size} phrases, all translated; ${es.size} in ${catalogs.length} catalogs, none twice`);
