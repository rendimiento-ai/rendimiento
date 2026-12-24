// How many there are of each severity, each a button that shows only those.
import type { Gravedad } from "../api";
import { t } from "../i18n";
import { GRAVEDADES } from "./seguridad-grupos";

export const gravedadTexto: Record<Gravedad, string> = { critica: "severity: critical", alta: "severity: high", media: "severity: medium", baja: "severity: low" };
export const gravedadTono: Record<Gravedad, string> = { critica: "bad", alta: "bad", media: "warn", baja: "idle" };
const corta: Record<Gravedad, string> = { critica: "Critical", alta: "High", media: "Moderate", baja: "Low" };

/** A severity in one word. */
export const Gravedad1 = ({ g }: { g: Gravedad }) => <span className={`badge ${gravedadTono[g]}`} title={t(gravedadTexto[g])}>{t(corta[g])}</span>;

export function FiltroGravedad({ lista, value, onChange }: { lista: { gravedad: Gravedad }[]; value: Gravedad | ""; onChange: (g: Gravedad | "") => void }) {
  const hay = GRAVEDADES.map((g) => [g, lista.filter((x) => x.gravedad === g).length] as const).filter(([, n]) => n > 0);
  if (hay.length < 2) return null;
  return (
    <div className="seg-filtro" role="group" aria-label={t("By severity")}>
      <button type="button" aria-pressed={value === ""} onClick={() => onChange("")}>{t("All")} <b>{lista.length}</b></button>
      {hay.map(([g, n]) => (
        <button key={g} type="button" className={gravedadTono[g]} aria-pressed={value === g} onClick={() => onChange(value === g ? "" : g)}>{t(corta[g])} <b>{n}</b></button>
      ))}
    </div>
  );
}
