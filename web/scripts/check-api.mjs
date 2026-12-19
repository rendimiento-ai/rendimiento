// Checks the API client (src/api/): index.ts joins the calls of every theme
// into `api` with spreads, where a name two themes define would keep only the
// last one without a word from tsc. Here that fails, and so does a theme
// index.ts leaves out. (A type or function two themes export fails in tsc.)
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";

const dir = new URL("../src/api/", import.meta.url).pathname;
const parse = (f) => ts.createSourceFile(f, readFileSync(join(dir, f), "utf8"), ts.ScriptTarget.Latest, true);
const errors = [];

const joined = new Set(); // themes spread in `api`
const exported = new Set(); // themes of `export * from`
const imported = new Map(); // local name → theme
for (const st of parse("index.ts").statements) {
  if (ts.isImportDeclaration(st) && st.importClause?.name) imported.set(st.importClause.name.text, st.moduleSpecifier.text.slice(2));
  if (ts.isExportDeclaration(st) && !st.exportClause) exported.add(st.moduleSpecifier.text.slice(2));
  if (!ts.isVariableStatement(st)) continue;
  for (const d of st.declarationList.declarations) {
    if (d.name.text !== "api") continue;
    for (const p of d.initializer.properties) {
      if (ts.isSpreadAssignment(p)) joined.add(imported.get(p.expression.getText()));
      else errors.push(`index.ts: ${p.name?.getText()} goes in its theme's file, not in index.ts`);
    }
  }
}

const calls = new Map(); // call → theme
const themes = readdirSync(dir).filter((f) => f.endsWith(".ts") && f !== "index.ts" && f !== "cliente.ts");
for (const f of themes) {
  const theme = f.slice(0, -3);
  if (!exported.has(theme)) errors.push(`index.ts lacks: export * from "./${theme}";`);
  const def = parse(f).statements.find((st) => ts.isExportAssignment(st));
  if (!def) continue;
  if (!joined.has(theme)) errors.push(`index.ts: \`api\` lacks ...${theme}`);
  if (!ts.isObjectLiteralExpression(def.expression)) {
    errors.push(`${f}: its default export must be an object written there`);
    continue;
  }
  for (const p of def.expression.properties) {
    const name = p.name && !ts.isComputedPropertyName(p.name) ? p.name.text : undefined;
    if (!name) errors.push(`${f}: \`${p.getText().slice(0, 40)}\` has no name to check`);
    else if (calls.has(name)) errors.push(`api.${name} is in both ${calls.get(name)}.ts and ${f}`);
    else calls.set(name, theme);
  }
}

if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}
console.log(`api: ${calls.size} calls in ${themes.length} themes, none repeated`);
