// What a pull request's live copy is doing now, as steps: it starts, loads its data, runs its tests, is measured, ready.
// On its card, on its branch's row in Roads and on its encargo's page.
import { timeAgo, type CopiaLive, type CopiaPaso } from "../api";
import { t } from "../i18n";

const nombre: Record<string, string> = { starting: "Starting", data: "Loading data", tests: "Testing", measuring: "Checking speed", ready: "All done" };

/** The dot a step stands at: comparing with the default branch is still measuring. */
const lugar = (p?: CopiaPaso) => (p === "comparing" ? "measuring" : p);

/** Whether the copy still has something to do. */
export const copiaTrabaja = (c?: CopiaLive) => !!c?.step && c.step !== "ready" && c.step !== "stopped";

/** What it does now, in a sentence. */
export function pasoFrase(c: CopiaLive, main: string): string {
  switch (c.step) {
    case "starting": return t("The copy is starting. It usually takes a minute or two.");
    case "data": return t("The copy answers; its data is being loaded.");
    case "tests": return t("The app's own tests are running against the copy.");
    case "measuring": return t("The tests ended. Its speed and how easy it is to use are being looked at.");
    case "comparing": return t("Its own results are ready. {main} is being measured now, to compare them.", { main });
    case "ready": return t("Ready: nothing is running in the copy.");
    case "stopped": return t("It was left halfway, perhaps because rendimiento restarted. The next push starts it over.");
    default: return t("The copy is not healthy: open its run to see why.");
  }
}

export function CopiaPasos({ c, main }: { c: CopiaLive; main: string }) {
  const pasos = c.steps ?? [];
  if (pasos.length === 0) return null;
  const en = pasos.indexOf(lugar(c.step) as CopiaPaso);
  return (
    <div className="copia-pasos">
      {en >= 0 && (
        <ol aria-label={t("Steps of the copy")}>
          {pasos.map((p, i) => {
            const estado = i < en || c.step === "ready" ? "hecho" : i === en ? "ahora" : "falta";
            return (
              <li key={p} className={estado} aria-current={i === en ? "step" : undefined}>
                <span aria-hidden="true">{estado === "hecho" ? "✓" : i + 1}</span>{t(nombre[p])}
              </li>
            );
          })}
        </ol>
      )}
      <p className={`small${c.step && c.step !== "stopped" ? " muted" : " copias-mal"}`} role="status">
        {pasoFrase(c, main)}{copiaTrabaja(c) && c.stepAt && <> {t("It began {ago}.", { ago: timeAgo(c.stepAt) })}</>}
      </p>
    </div>
  );
}
