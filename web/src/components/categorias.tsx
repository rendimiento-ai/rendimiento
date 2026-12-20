// Categories (Ruta 277): the main theme of an encargo or an entry of the Ruta, one of a fixed list
// (store.Categorias), to find and sort the work by theme. The estimator proposes one for each new
// encargo; a person changes it right on the card. Free tags stay as they are.
import type { Categoria } from "../api";
import { t } from "../i18n";

/** The categories, in the order the pages show them, with their names. */
export const categorias: { id: Categoria; label: string }[] = [
  { id: "seguridad", label: "Security" },
  { id: "interfaz", label: "Interface and experience" },
  { id: "confiabilidad", label: "Reliability" },
  { id: "velocidad", label: "Speed and capacity" },
  { id: "infraestructura", label: "Cluster and infrastructure" },
  { id: "integracion", label: "Tests and integration" },
  { id: "agentes", label: "Agents and AI" },
  { id: "libro", label: "Book and docs" },
];

/** The name of a category, translated ("" for none). */
export function nombreCategoria(c?: string): string {
  const x = categorias.find((k) => k.id === c);
  return x ? t(x.label) : "";
}

/** What a list is filtered by: every one (""), one category, or the ones without one. */
export type FiltroCategoria = "" | Categoria | "ninguna";

/** Whether an encargo or entry passes a filter. */
export function pasaCategoria(f: FiltroCategoria, c?: string): boolean {
  return f === "" || (f === "ninguna" ? !c : c === f);
}

/** A category as a small label beside the app, or nothing when it has none. */
export function InsigniaCategoria({ c }: { c?: string }) {
  const name = nombreCategoria(c);
  if (!name) return null;
  return <span className={`et-insignia categoria cat-${c}`}><span className="sr-only">{t("Category:")} </span>{name}</span>;
}

/**
 * The row of chips over a list: every one, each category that has some (with how many) and the ones
 * without one. Pressing one shows only those; the counts are of the whole list, so none hides another.
 */
export function FiltroCategorias({ items, value, onChange }: {
  items: { categoria?: string }[]; value: FiltroCategoria; onChange: (f: FiltroCategoria) => void;
}) {
  const cuenta = (f: FiltroCategoria) => items.filter((e) => pasaCategoria(f, e.categoria)).length;
  const sin = cuenta("ninguna");
  // With nothing sorted yet there is nothing to choose from.
  if (items.length === 0 || sin === items.length) return null;
  const chip = (f: FiltroCategoria, label: string, n: number) => (
    <button key={f || "todas"} type="button" className="chip-btn" aria-pressed={value === f} onClick={() => onChange(value === f && f !== "" ? "" : f)}>
      {label} <span>· {n}</span>
    </button>
  );
  return (
    <div className="categorias-filtro" role="group" aria-label={t("By category")}>
      {chip("", t("All"), items.length)}
      {categorias.map((k) => {
        const n = cuenta(k.id);
        return n > 0 || value === k.id ? chip(k.id, t(k.label), n) : null;
      })}
      {(sin > 0 || value === "ninguna") && chip("ninguna", t("No category"), sin)}
    </div>
  );
}

/** Choosing a category: a select, "No category" first. */
export function ElegirCategoria({ value, onChange, label, disabled, compacto }: {
  value?: string; onChange: (c: Categoria | "") => void; label: string; disabled?: boolean; compacto?: boolean;
}) {
  return (
    <select className={compacto ? "et-select categoria-elegir" : "et-select"} value={value ?? ""} aria-label={label} disabled={disabled}
      onChange={(e) => onChange(e.target.value as Categoria | "")}>
      <option value="">{t("No category")}</option>
      {categorias.map((k) => <option key={k.id} value={k.id}>{t(k.label)}</option>)}
    </select>
  );
}
