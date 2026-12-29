// How the person will know an encargo is done (Ruta 294): its phrases, asked for with it or changed later, what the
// app's own tests said of each in the copy of its branch, and the question before accepting one with something unproven.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, type Encargo, type Frase, type FraseState } from "../api";
import { useConexion } from "../conexion";
import { Panel24, type Tono } from "../cotija/Entorno24";
import { t, tn } from "../i18n";
import { apagado } from "./conexion-aviso";
import { CopiaPasos, copiaTrabaja } from "./copia-pasos";
import { ErrorBox, usePoll } from "./ui";

/** The most phrases, and the longest one (store.MaxFrases, store.FraseMax). */
const MAX = 8, LARGO = 200;

const dice: Record<FraseState, [Tono, string, string]> = {
  passed: ["ok", "✓", "Passed"], failed: ["bad", "✕", "Did not pass"], flaky: ["warn", "!", "Failed, then passed when repeated"],
  again: ["wait", "…", "The copy has a newer commit; its result is not here yet"], person: ["warn", "👁", "For you to look at"],
  seen: ["ok", "✓", "You looked at it"], missing: ["wait", "–", "No test yet"],
};

/** The phrases with nothing left to do: a test passed, or a person looked. */
const lista = (f: Frase) => f.state === "passed" || f.state === "seen";
export const porComprobar = (e: Encargo) => (e.acceptance ?? []).filter((f) => !lista(f));

/** The phrases being written, one a row; the last one adds another. */
export function EscribirFrases({ value, onChange }: { value: string[]; onChange: (v: string[]) => void }) {
  const filas = value.length ? value : [""];
  return (
    <fieldset className="frases-escribir">
      <legend>{t("How I will know it is done (optional)")}</legend>
      <span className="small muted">{t("Short things you can check. The agent writes a test for each, and you see on the encargo whether it passed.")}</span>
      {filas.map((f, i) => (
        <div className="frase-fila" key={i}>
          <input value={f} maxLength={LARGO} aria-label={t("Thing to check {n}", { n: i + 1 })} placeholder={i === 0 ? t("e.g. I can pay by card from my phone") : ""}
            onChange={(ev) => onChange(filas.map((x, j) => (j === i ? ev.target.value : x)))} />
          {filas.length > 1 && <button type="button" className="et-boton" aria-label={t("Remove thing {n}", { n: i + 1 })} onClick={() => onChange(filas.filter((_, j) => j !== i))}>✕</button>}
        </div>
      ))}
      {filas.length < MAX && <button type="button" className="et-boton frase-otra" disabled={!filas[filas.length - 1].trim()} onClick={() => onChange([...filas, ""])}>{t("+ Another")}</button>}
    </fieldset>
  );
}

/** One phrase with what is known of it: its test and run, or the box a person ticks after looking. */
function Renglon({ e, f, onChange }: { e: Encargo; f: Frase; onChange: () => void }) {
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const [tono, signo, texto] = dice[f.state];
  const abierto = e.status !== "reviewed" && e.status !== "cancelled";
  const mira = f.state === "person" || f.state === "seen" || (f.state === "missing" && e.status === "delivered");
  const quien = f.state === "seen" && f.seenBy ? t("{who} looked at it", { who: f.seenBy }) : t(texto);
  return (
    <li className={`frase tono-${tono}`}>
      <span className="frase-signo" aria-hidden="true">{signo}</span>
      <div>
        <strong>{f.text}</strong>
        <span className="small">{quien}{f.runId && e.app ? <> · <Link to={`/apps/${e.app}/runs/${f.runId}`}>{t("Run #{n}", { n: f.runId })}</Link></> : null}</span>
        {f.byHand && <span className="small muted">{f.byHand}</span>}
        {f.state === "person" && e.app && <Link className="small" to={`/apps/${e.app}/caminos`}>{t("Open its live copy")}</Link>}
        {f.test && <details className="small muted"><summary>{t("Its test")}</summary><code>{f.test}</code></details>}
        {abierto && mira && (
          <label className="frase-vista"><input type="checkbox" checked={f.state === "seen"} {...apagado(conexion)}
            onChange={(ev) => { setErr(undefined); api.verFrase(e.id, f.n, ev.target.checked).then(onChange, setErr); }} /> {t("I looked at it and it is right")}</label>
        )}
        <ErrorBox error={err} />
      </div>
    </li>
  );
}

/** The branch of an encargo's work: the one it was handed over with, or the last an avance named. */
const ramaDe = (e: Encargo) => e.delivery?.branch || [...(e.log ?? [])].reverse().find((l) => l.rama)?.rama || "";

/** The live copy that runs the encargo's tests, with what it does now; when it has just ended, the phrases are read again. */
function SuCopia({ e, onChange }: { e: Encargo; onChange: () => void }) {
  const rama = ramaDe(e);
  const [trabaja, setTrabaja] = useState(false);
  const { data } = usePoll(() => (e.app && rama ? api.copias(e.app) : Promise.resolve(undefined)), [e.app, rama, trabaja], trabaja ? 8000 : 30000);
  const c = data?.live.find((x) => !x.short && !x.asleep && x.branch === rama);
  const ahora = copiaTrabaja(c);
  const antes = useRef(false);
  useEffect(() => {
    if (antes.current && !ahora) onChange();
    antes.current = ahora;
    setTrabaja(ahora);
    // onChange is made on each render
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ahora]);
  if (!e.app || !rama || !data?.previews) return null;
  if (!c && (data.waiting?.some((x) => x.branch === rama) || data.live.some((x) => x.asleep && x.branch === rama))) return <p className="small muted">{t("The copy of its branch waits in line or is asleep.")} <Link to={`/apps/${e.app}/caminos#copias`}>{t("Try it now")}</Link></p>;
  if (!c) return <p className="small muted">{t("Its tests run in the copy of its branch, which is made when its pull request is opened.")}</p>;
  return (
    <div className="frases-copia">
      <strong>{t("Its live copy")}</strong> <Link className="small" to={`/apps/${e.app}/caminos#copia-${c.pull}`}>#{c.pull}</Link>
      <CopiaPasos c={c} main={t("the default branch")} />
    </div>
  );
}

/** The encargo's phrases on its page, and changing them while it is open. */
export function Aceptacion({ e, onChange }: { e: Encargo; onChange: () => void }) {
  const [escribe, setEscribe] = useState<string[]>();
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const frases = e.acceptance ?? [];
  const abierto = e.status !== "reviewed" && e.status !== "cancelled";
  if (!frases.length && !abierto) return null;
  const listas = frases.filter(lista).length;
  const guardar = () => {
    setErr(undefined);
    api.setFrases(e.id, (escribe ?? []).map((x) => x.trim()).filter(Boolean)).then(() => { setEscribe(undefined); onChange(); }, setErr);
  };
  return (
    <Panel24 titulo={t("How I will know it is done")} id="ficha-aceptacion">
      <div className="caja-ruta24">
        {escribe ? (
          <>
            <EscribirFrases value={escribe} onChange={setEscribe} />
            <p className="small muted">{t("One you change counts as new: its test has to be written again.")}</p>
            <div className="et-acciones">
              <button type="button" className="et-boton principal" {...apagado(conexion)} onClick={guardar}>{t("Save")}</button>
              <button type="button" className="et-boton" onClick={() => { setEscribe(undefined); setErr(undefined); }}>{t("Cancel")}</button>
            </div>
          </>
        ) : (
          <>
            {frases.length > 0 && <p className="small">{t("{n} of {total} proven", { n: listas, total: frases.length })}</p>}
            {frases.length > 0 && <ul className="frases" aria-label={t("How I will know it is done")}>{frases.map((f) => <Renglon key={f.n} e={e} f={f} onChange={onChange} />)}</ul>}
            {frases.length > 0 && abierto && <SuCopia e={e} onChange={onChange} />}
            {!frases.length && <p className="small muted">{t("Nobody said yet how to tell it is done. Write it, and the agent tests each thing.")}</p>}
            {abierto && <button type="button" className="et-boton" onClick={() => setEscribe(frases.map((f) => f.text))}>{frases.length ? t("Change them") : t("Write them")}</button>}
          </>
        )}
        <ErrorBox error={err} />
      </div>
    </Panel24>
  );
}

/** «Reviewed ✓», which asks first when something the person asked for is not proven. */
export function BotonRevisado({ e, onChange, setErr, children }: { e: Encargo; onChange: () => void; setErr: (e: unknown) => void; children?: ReactNode }) {
  const [pregunta, setPregunta] = useState(false);
  const conexion = useConexion();
  const faltan = porComprobar(e);
  const aceptar = () => { setPregunta(false); setErr(undefined); api.reviewEncargo(e.id, true).then(onChange, setErr); };
  if (pregunta && faltan.length) {
    const titulo = tn(faltan.length, "One thing you asked for is not proven. Accept it anyway?", "{n} things you asked for are not proven. Accept it anyway?");
    return (
      <div className="et-confirma" role="alertdialog" aria-label={titulo}>
        <strong>{titulo}</strong>
        <ul className="small">{faltan.map((f) => <li key={f.n}>{f.text}: {t(dice[f.state][2])}</li>)}</ul>
        <div className="et-acciones">
          <button type="button" className="et-boton principal" {...apagado(conexion)} onClick={aceptar}>{t("Accept it anyway")}</button>
          <button type="button" className="et-boton" autoFocus onClick={() => setPregunta(false)}>{t("No, leave it")}</button>
        </div>
      </div>
    );
  }
  return (
    <>
      <button type="button" className="et-boton principal verde" {...apagado(conexion)} onClick={() => (faltan.length ? setPregunta(true) : aceptar())}>{t("Reviewed ✓")}</button>
      {children}
    </>
  );
}
