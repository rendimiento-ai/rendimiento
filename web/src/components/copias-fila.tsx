// The line for an app's live copies (Ruta 409): the pull requests that wait for a place, in order, and the copies that
// sleep with their data. Any of them can be tried now; the one awake longest sleeps for it.
import { useState } from "react";
import { api, ApiError, esJuntas, type App, type CopiaLive, type Copias, type CopiaProbada } from "../api";
import { t, tn } from "../i18n";
import { pullURL } from "../forja";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { nombreDeCopia } from "./juntas";

/** The pull requests of an app's copies that are awake; those asleep are apart. */
export const despiertas = (copias?: Copias): CopiaLive[] => (copias?.live ?? []).filter((c) => !c.asleep);

function dijo(r: CopiaProbada): string {
  const va = r.ready ? t("It was already awake.") : r.woke ? t("It is waking up, with the data it had.") : t("Its copy is being made. It takes a few minutes.");
  const n = r.slept ?? [];
  return n.length ? `${va} ${tn(n.length, "The copy of {names} went to sleep and keeps its data.", "The copies of {names} went to sleep and keep their data.", { names: n.map(nombreDeCopia).join(", ") })}` : va;
}

/** «Try this one now»: its copy gets a place ahead of the line. What came of it is said through onDicho. */
export function ProbarAhora({ app, pull, principal, onChange, onDicho }: { app: App; pull: number; principal?: boolean; onChange: () => void; onDicho: (m: { ok: boolean; text: string }) => void }) {
  const conexion = useConexion();
  const [busy, setBusy] = useState(false);
  const probar = async () => {
    setBusy(true);
    try {
      onDicho({ ok: true, text: dijo(await api.probarCopia(app.name, pull)) });
      onChange();
    } catch (e) {
      onDicho({ ok: false, text: e instanceof ApiError || e instanceof Error ? e.message : String(e) });
    } finally {
      setBusy(false);
    }
  };
  return (
    <button type="button" className={`et-boton chico${principal ? " principal" : ""}`} {...apagado(conexion, busy)} onClick={probar}>
      {busy ? t("Making room…") : t("Try this one now")}<span className="sr-only"> (#{pull})</span>
    </button>
  );
}

/** Those that wait, in order, then those asleep. */
export function FilaDeCopias({ app, data, may, onChange }: { app: App; data: Copias; may: boolean; onChange: () => void }) {
  const [msg, setMsg] = useState<{ ok: boolean; text: string }>();
  const fila = data.waiting ?? [], enFila = new Set(fila.map((e) => e.pull));
  const filas = [
    ...fila.map((e, i) => ({
      pull: e.pull, title: e.together ? t("Several branches together") : e.title || e.branch, turno: true,
      nota: `${i === 0 ? t("next in line") : t("number {n} in line", { n: i + 1 })} · ${e.asleep ? t("asleep, with a new change to try") : t("its copy is not made yet")}`,
    })),
    ...data.live.filter((c) => c.asleep && c.pull && !enFila.has(c.pull)).map((c) => ({ pull: c.pull!, title: c.together ? c.together.map((r) => r.title || r.branch).join(" + ") : c.title || c.branch || "", turno: false, nota: t("asleep, it keeps its data") })),
  ];
  if (filas.length === 0 && !msg) return null;
  return (
    <div className="copias-fila">
      {filas.length > 0 && <>
        <h3>{t("Waiting or asleep")} <span className="muted">· {filas.length}</span></h3>
        {fila.length > 0 && <p className="small muted">{t("They enter by themselves when a place is free, or when a copy has been awake for 2 hours. That one goes to sleep and keeps its data.")}</p>}
        <ol>
          {filas.map((f) => (
            <li key={f.pull} id={`copia-${f.pull}`} tabIndex={-1}>
              <span className={`viaje-icono${f.turno ? " va" : ""}`} aria-hidden="true"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">{f.turno ? <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></> : <path d="M20 14.5A8.5 8.5 0 1 1 9.5 4 7 7 0 0 0 20 14.5z" />}</svg></span>
              <div><strong>{f.title}</strong><span className="small muted">{!esJuntas(f.pull) && <><a href={pullURL(app, f.pull)} target="_blank" rel="noreferrer">#{f.pull}</a> · </>}{f.nota}</span></div>
              {may && <ProbarAhora app={app} pull={f.pull} onChange={onChange} onDicho={setMsg} />}
            </li>
          ))}
        </ol>
      </>}
      {msg && <p className={`small ${msg.ok ? "" : "copias-mal"}`} role="status">{msg.text}</p>}
    </div>
  );
}
