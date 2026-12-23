// How long an app's previews.speed paths take in a pull request's copy, on its card (Ruta 294): a sentence per path beside
// the default branch's, which was measured the same way, and what can be done when one is slower. It only informs.
import type { CopiaRuta, CopiaSpeed } from "../api";
import { locale, t } from "../i18n";

const num = (n: number) => n.toLocaleString(locale, { maximumFractionDigits: n >= 10 ? 0 : 1 });
const tarda = (ms: number) => (ms >= 1000 ? t("{n} s", { n: num(ms / 1000) }) : t("{n} ms", { n: num(ms) }));

/** The default branch's range, with its unit once when both ends share it. */
function rango(c: CopiaRuta): string {
  const from = c.from < 1000 && c.to < 1000 ? num(c.from) : tarda(c.from);
  return t("between {from} and {to}", { from, to: tarda(c.to) });
}

function frase(c: CopiaRuta, main: string, min: number): string {
  const v = { path: c.path, time: tarda(c.p50), main };
  switch (c.state) {
    case "failed": return t("{path} did not answer well ({why}).", { path: c.path, why: c.error ?? "" });
    case "few": return t("{path} answered well only {n} times, too few to say.", { path: c.path, n: c.samples - c.errors });
    case "new": return t("{path} takes {time}; {main} does not answer it.", v);
    case "unknown": return t("{path} takes {time}. Whether that is slower than {main} cannot be known yet: it was measured {n} of the {min} times needed.", { ...v, n: c.main, min });
    case "slower": return t("{path} is slower: it takes {time}; on {main}, {range}.", { ...v, range: rango(c) });
    default: return t("{path} takes {time}; on {main}, {range}.", { ...v, range: rango(c) });
  }
}

export function Velocidad({ s, main }: { s: CopiaSpeed; main: string }) {
  if (s.pending) return <div className="small muted">{t("Speed: not measured yet")}</div>;
  if (s.note) return <div className="small muted">{t("Speed: not measured: {why}. It changes nothing else.", { why: s.note })}</div>;
  const paths = s.paths ?? [];
  if (!paths.length) return null;
  return (
    <div className="copias-velocidad small" role="group" aria-label={t("Speed")}>
      <div>{t("Speed")} <span className="muted">· {t("it only informs")}</span></div>
      <ul>
        {paths.map((c) => (
          <li key={c.path} className={c.state === "slower" ? "lenta" : undefined}>
            {frase(c, main, s.minMain)}
            {c.errors > 0 && c.errors < c.samples && ` ${t("It failed {n} of {total} times ({why}).", { n: c.errors, total: c.samples, why: c.error ?? "" })}`}
            {c.p95 > 0 && <span className="muted"> {t("95 of 100 answers: up to {time}.", { time: tarda(c.p95) })}</span>}
          </li>
        ))}
      </ul>
      {paths.some((c) => c.state === "slower") && <div>{t("Look at what this branch changed there; the next push measures it again. It does not stop merging.")}</div>}
      {s.mainNote && paths.some((c) => c.state === "unknown") && <div className="muted">{t("{main} could not be measured the last time: {why}.", { main, why: s.mainNote })}</div>}
    </div>
  );
}
