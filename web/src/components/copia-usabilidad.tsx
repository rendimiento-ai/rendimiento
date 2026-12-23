// What is hard to use on an app's previews.usability pages in a pull request's copy, on its card (Ruta 294): only what the
// branch brought beside the default branch, each with its place on a picture of the page. It only informs.
import { useState } from "react";
import type { CopiaFinding, CopiaUsability, CopiaUsablePage } from "../api";
import { capturaURL } from "../api";
import { t, tn } from "../i18n";

const PRIMEROS = 8; // the findings of a page shown at once

function hallazgo(f: CopiaFinding): string {
  const v = { what: f.what, detail: f.detail ?? "" };
  switch (f.rule) {
    case "wide": return t("The page is {detail} px wider than the screen; «{what}» sticks out.", v);
    case "small": return t("«{what}» is small for a finger: {detail} px; 44×44 is comfortable.", v);
    case "name": return t("«{what}» has no name: a screen reader cannot say what it is.", v);
    case "contrast": {
      const [has, needs] = v.detail.split("/");
      return t("«{what}» hardly stands out from what is behind it: its contrast is {has}, and it needs {needs}.", { what: f.what, has: has ?? "", needs: needs ?? "" });
    }
    default: return t("«{what}» has very small letters: {detail} px; 12 is the least.", v);
  }
}

function porque(e: string): string {
  switch (e) {
    case "timeout": return t("it took too long to open");
    case "away": return t("it leads out of the copy");
    case "no answer": return t("it did not open");
    default: return e;
  }
}

/** The page's picture, with a numbered box on each finding that it reaches. */
function Donde({ pg, src }: { pg: CopiaUsablePage; src: string }) {
  const [open, setOpen] = useState(false);
  const alto = pg.height || 1;
  const pct = (n: number, of: number) => `${(Math.max(0, n) / of) * 100}%`;
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>{t("See where")}</summary>
      {open && (
        <div className="copias-foto" style={{ maxWidth: pg.width, aspectRatio: `${pg.width} / ${alto}` }}>
          <img src={src} alt={t("The page {path} in the copy, with a number on each thing found", { path: pg.path })} />
          {(pg.findings ?? []).map((f, i) => f.y < alto && (
            <span key={i} className="hallazgo" aria-hidden="true" style={{ left: pct(Math.min(f.x, pg.width - 8), pg.width), top: pct(f.y, alto), width: pct(Math.min(f.w, pg.width - Math.max(0, f.x)), pg.width), height: pct(Math.min(f.h, alto - f.y), alto) }}><b>{i + 1}</b></span>
          ))}
        </div>
      )}
    </details>
  );
}

function Pagina({ app, pull, look, pg, main }: { app: string; pull: number; look: number; pg: CopiaUsablePage; main: string }) {
  const nuevos = pg.findings ?? [];
  const donde = pg.width < 600 ? t("on a phone") : t("on a computer");
  if (pg.error) return <li>{t("{path}, {where}: it could not be looked at ({why}).", { path: pg.path, where: donde, why: porque(pg.error) })}</li>;
  return (
    <li>
      {nuevos.length === 0
        ? t("{path}, {where}: nothing new.", { path: pg.path, where: donde })
        : <b>{tn(nuevos.length, "{path}, {where}: {n} thing.", "{path}, {where}: {n} things.", { path: pg.path, where: donde })}</b>}
      {pg.ended && ` ${t("It ended at {path}: that is what was looked at.", { path: pg.ended })}`}
      {pg.new && ` ${t("{main} does not have this page.", { main })}`}
      {pg.old > 0 && <span className="muted"> {t("{main} already had {n}.", { main, n: pg.old })}</span>}
      {nuevos.length > 0 && <ol>{nuevos.slice(0, PRIMEROS).map((f, i) => <li key={i}>{hallazgo(f)}</li>)}</ol>}
      {nuevos.length > PRIMEROS && (
        <details>
          <summary>{tn(nuevos.length - PRIMEROS, "{n} more", "{n} more")}</summary>
          <ol start={PRIMEROS + 1}>{nuevos.slice(PRIMEROS).map((f, i) => <li key={i}>{hallazgo(f)}</li>)}</ol>
        </details>
      )}
      {nuevos.length > 0 && pg.picture && <Donde pg={pg} src={capturaURL(app, pull, look, pg.path, pg.width)} />}
    </li>
  );
}

export function Usabilidad({ app, pull, u, main }: { app: string; pull: number; u: CopiaUsability; main: string }) {
  if (u.pending) return <div className="small muted">{t("Usability: not looked at yet")}</div>;
  if (u.note) return <div className="small muted">{t("Usability: not looked at: {why}. It changes nothing else.", { why: u.note })}</div>;
  const pages = u.pages ?? [];
  if (!pages.length) return null;
  const hay = pages.some((p) => (p.findings ?? []).length > 0);
  const sinSaber = pages.some((p) => !p.known && !p.error);
  return (
    <div className="copias-usabilidad small" role="group" aria-label={t("Usability")}>
      <div>{t("Usability")} <span className="muted">· {t("it only informs")}</span></div>
      <ul>{pages.map((pg) => <Pagina key={`${pg.path} ${pg.width}`} app={app} pull={pull} look={u.look ?? 0} pg={pg} main={main} />)}</ul>
      {hay && <div>{t("Look at what this branch changed there; the next push looks at it again. It does not stop merging.")}</div>}
      {sinSaber && <div className="muted">{t("Which of these {main} already had is not known yet.", { main })}{u.mainNote && ` ${t("{main} could not be looked at the last time: {why}.", { main, why: u.mainNote })}`}</div>}
    </div>
  );
}
