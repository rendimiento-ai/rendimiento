// «Try several together» (Ruta 409): one copy with several branches that passed, for when there are more branches than
// places. The person chooses which; one that conflicts is left out and it is said with which. Nothing is merged.
import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { api, esJuntas, type App, type JuntasRama } from "../api";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { goToCopia } from "./copias";
import { usePoll } from "./ui";

/** A copy's name in a sentence: its pull request, or several branches. */
export const nombreDeCopia = (pull: number) => (esJuntas(pull) ? t("several branches together") : `#${pull}`);

const llama = (r: { branch: string; title?: string }) => r.title || r.branch;

/** Why a branch was left out. */
function fuera(r: JuntasRama, main: string): string {
  const name = llama(r);
  if (r.out === "main") return t("«{name}» was left out: it conflicts with {other}.", { name, other: main });
  if (r.out === "moved") return t("«{name}» was left out: its last commit has not passed yet.", { name });
  return r.with ? t("«{name}» was left out: it conflicts with {other}.", { name, other: r.with }) : t("«{name}» was left out: it conflicts with the others together.", { name });
}

export function ProbarJuntas({ app, may, awake, onChange }: { app: App; may: boolean; awake: boolean; onChange: () => void }) {
  const conexion = useConexion();
  const { data, reload } = usePoll(() => api.juntas(app.name), [app.name], 15000);
  const [abierto, setAbierto] = useState(false);
  const [quita, setQuita] = useState<Record<string, boolean>>({}); // what the person changed of what is chosen
  const [busy, setBusy] = useState(false);
  const [mal, setMal] = useState("");
  if (!data || (!data.now && (!may || data.can.length === 0))) return null;
  const now = data.now, puede = data.can;
  // At first all but the dependency updates, up to the most.
  let n = 0;
  const escogidas = puede.filter((r) => (quita[r.branch] ?? (!r.deps && n < data.max)) && ++n).map((r) => r.branch);
  const hacer = async (f: () => Promise<unknown>) => {
    setBusy(true);
    setMal("");
    try { await f(); setAbierto(false); reload(); onChange(); }
    catch (e) { setMal(e instanceof Error ? e.message : String(e)); }
    finally { setBusy(false); }
  };
  const juntar = (e: FormEvent) => { e.preventDefault(); void hacer(() => api.probarJuntas(app.name, escogidas)); };
  const dentro = now?.branches.filter((r) => !r.out) ?? [];
  const corre = now?.status === "queued" || now?.status === "running", paso = now?.status === "succeeded";
  const nota = !now ? (puede.length < 2 ? t("It needs two branches that passed; now there is one.") : t("A single copy with all that do not conflict. It takes one place, and merges nothing. If something fails, try each one on its own."))
    : corre ? t("Their tests are running together. When they pass, their copy is made.")
    : paso ? (awake ? t("They passed together: their copy is above.") : t("They passed together: their copy waits for a place, or is asleep."))
    : now.status === "cancelled" ? t("Their run was cancelled before it ended.")
    : t("They did not pass together, and each one passed on its own: one probably breaks something of another.");
  return (
    <section className="copias-juntas" aria-labelledby="juntas-titulo">
      <span className={`viaje-icono ${!now ? "junta" : corre ? "va" : paso ? "ok" : "mal"}`} aria-hidden="true"><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"><circle cx="6" cy="5" r="2.4" /><circle cx="18" cy="5" r="2.4" /><circle cx="12" cy="19" r="2.4" /><path d="M6 7.4c0 5 6 4 6 9.2M18 7.4c0 5-6 4-6 9.2" /></svg></span>
      <div>
        <h3 id="juntas-titulo">{now ? tn(dentro.length, "{n} branch together", "{n} branches together") : t("Try several together")}</h3>
        <p className="muted">{nota}</p>
        {now && <ul className="juntas-ramas">{dentro.map((r) => <li key={r.branch}>{llama(r)}{r.pull ? <span className="muted"> #{r.pull}</span> : null}</li>)}</ul>}
        {now?.branches.filter((r) => r.out).map((r) => <p className="small" key={r.branch}>{fuera(r, app.defaultBranch)}</p>)}
        {now?.moved?.length ? <p className="small">{tn(now.moved.length, "{names} has newer changes that are not in this copy.", "{names} have newer changes that are not in this copy.", { names: now.moved.join(", ") })}</p> : null}
        {mal && <p className="small copias-mal" role="alert">{mal}</p>}
      </div>
      <div className="juntas-botones">
        {now && paso && awake && <button type="button" className="et-boton chico" onClick={() => goToCopia(`copia-${now.pull}`)}>{t("Go to their copy")}</button>}
        {now && !paso && <Link className="et-boton chico" to={`/apps/${app.name}/runs/${now.run}`}>{corre ? t("See how it goes") : t("See what failed")}</Link>}
        {may && puede.length > 1 && !abierto && <button type="button" className="et-boton chico" aria-expanded={false} onClick={() => setAbierto(true)}>{now ? t("Join others") : t("Choose which")}</button>}
        {may && now && !abierto && <button type="button" className="et-boton chico" {...apagado(conexion, busy)} onClick={() => void hacer(() => api.dejarJuntas(app.name))}>{busy ? t("Ending…") : t("Stop trying them")}</button>}
      </div>
      {abierto && (
        <form onSubmit={juntar}>
          <fieldset disabled={busy}>
            <legend>{t("Which ones go in the copy")}</legend>
            {puede.map((r) => (
              <label key={r.branch}>
                <input type="checkbox" checked={escogidas.includes(r.branch)} onChange={(e) => setQuita({ ...Object.fromEntries(puede.map((x) => [x.branch, escogidas.includes(x.branch)])), [r.branch]: e.target.checked })} />
                <span>{llama(r)}<span className="small muted">{[r.pull && `#${r.pull}`, r.title && r.branch, r.deps && t("dependency update")].filter(Boolean).join(" · ")}</span></span>
              </label>
            ))}
          </fieldset>
          {now && <p className="small">{t("The ones joined now, and their copy, give way to these.")}</p>}
          {escogidas.length > data.max && <p className="small copias-mal">{t("At most {n} at once.", { n: data.max })}</p>}
          <div className="juntas-botones">
            <button type="submit" className="et-boton chico principal" {...apagado(conexion, busy || escogidas.length < 2 || escogidas.length > data.max)}>{busy ? t("Joining them…") : tn(escogidas.length, "Try {n} together", "Try {n} together")}</button>
            <button type="button" className="et-boton chico" disabled={busy} onClick={() => { setAbierto(false); setMal(""); }}>{t("Cancel")}</button>
          </div>
          <p className="small muted" role="status">{busy ? t("It may take a minute: each one is joined on top of the others.") : ""}</p>
        </form>
      )}
    </section>
  );
}
