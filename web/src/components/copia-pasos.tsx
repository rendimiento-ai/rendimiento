// What a pull request's live copy is doing now, as steps: it starts, loads its data, runs its tests, is measured, ready.
// On its card, on its branch's row in Roads and on its encargo's page.
import { timeAgo, type CopiaLive, type CopiaPaso } from "../api";
import { locale, t } from "../i18n";

const nombre: Record<string, string> = { starting: "Starting", data: "Loading data", tests: "Testing", measuring: "Checking speed", ready: "All done" };

/** The dot a step stands at: comparing with the default branch is still measuring, and waiting for the certificate, starting. */
const lugar = (p?: CopiaPaso) => (p === "comparing" ? "measuring" : p === "certificate" ? "starting" : p);

const hora = new Intl.DateTimeFormat(locale, { hour: "numeric", minute: "2-digit" });

/** What a copy that only lacks its certificate waits for, and what happens next. */
function certificado(c: CopiaLive): string {
  const { failedAt, retryAt } = c.certificate ?? {};
  const luego = c.steps?.includes("tests") && c.stepAt ? ` ${t("Its tests run by themselves when it arrives.")}` : "";
  if (!failedAt || !retryAt) return t("It runs, and waits for its certificate, which opens it with https. It usually takes a minute or two.") + luego;
  if (new Date(retryAt).getTime() < Date.now()) return t("It runs, and waits for its certificate. The first try failed, and it is being tried again now.") + luego;
  return t("It runs, and waits for its certificate: the last try failed, and at {time} it is tried again by itself. Your changes are not to blame.", { time: hora.format(new Date(retryAt)) }) + luego;
}

/** Whether the copy still has something to do. */
export const copiaTrabaja = (c?: CopiaLive) => !!c?.step && c.step !== "ready" && c.step !== "stopped";

/** What it does now, in a sentence. */
export function pasoFrase(c: CopiaLive, main: string): string {
  switch (c.step) {
    case "starting": return t("The copy is starting. It usually takes a minute or two.");
    case "certificate": return certificado(c);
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
      {c.step === "certificate" && c.certificate?.why && <details className="copias-datos small"><summary>{t("What its issuer answered")}</summary>{c.certificate.why}</details>}
    </div>
  );
}
