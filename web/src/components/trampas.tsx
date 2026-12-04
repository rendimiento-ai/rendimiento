import { useState } from "react";
import { envApi, timeAgo, type PruebaTrampa, type TrampasVista } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { t, tn } from "../i18n";

/**
 * Honeytokens for agents (decision 276): strings that only lie where no agent should look. Every call to a model is
 * checked first, and one that holds a trampa is cut before the model reads it. Here an administrator sees that they
 * are on, where they lie (only their first characters), the last look, what was caught, and tests the cut.
 */
export function Trampas() {
  const { data: v, setData, error } = usePoll(envApi.trampas, [], 60000);
  const [prueba, setPrueba] = useState<PruebaTrampa>();
  const [rotar, setRotar] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  if (error) return <ErrorBox error={error} />;
  if (!v) return null;
  const encendidas = v.revisando && v.activas > 0;
  const probar = () => {
    setBusy(true); setErr(undefined); setPrueba(undefined);
    envApi.probarTrampas().then((p) => { setBusy(false); setPrueba(p); envApi.trampas().then(setData, () => {}); }, (e) => { setBusy(false); setErr(e); });
  };
  const hacerRotar = () => {
    setBusy(true); setErr(undefined);
    envApi.rotarTrampas().then((nv: TrampasVista) => { setBusy(false); setRotar(false); setData(nv); }, (e) => { setBusy(false); setErr(e); });
  };
  const tiempo = (us: number) => (us < 1000 ? t("{n} µs", { n: us }) : t("{n} ms", { n: Math.round(us / 100) / 10 }));
  return (
    <section className="card stack trampas" aria-labelledby="trampas-h">
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <h2 id="trampas-h" style={{ margin: 0 }}>{t("Honeytokens for agents")}</h2>
        <span className={`badge ${encendidas ? "ok" : "warn"}`}>{encendidas ? t("Honeytokens on") : t("Honeytokens off")}</span>
      </div>
      <p className="small muted" style={{ margin: 0 }}>
        {t("Strings that only lie where no agent should look. Every call an agent makes to a model is checked first: one that holds a honeytoken is cut before the model reads it, its encargo stops, and you are told. How they work is no secret; which they are is, and only administrators see where they lie.")}
      </p>
      <div className="trampas-cifras">
        <div><strong>{v.activas}</strong> <span className="small muted">{tn(v.lugares.length, "honeytokens in {n} place", "honeytokens in {n} places")}</span></div>
        <div>
          <strong>{v.revisada ? (v.enSuLugar ? t("All in place") : t("Something is off")) : t("Not checked yet")}</strong>{" "}
          {v.revisada && <span className="small muted">{t("looked at {when}", { when: timeAgo(v.revisada) })}</span>}
        </div>
        <div><strong>{v.disparos30}</strong> <span className="small muted">{t("caught in 30 days")}</span></div>
      </div>
      {v.detalle && <p className={`small ${v.enSuLugar ? "muted" : ""}`} style={{ margin: 0 }}>{v.detalle}</p>}
      {v.lugares.length > 0 && (
        <ul className="trampas-lugares small">
          {v.lugares.map((l) => <li key={l.lugar}><code>{l.lugar}</code> · {l.asomos.join(" ")}</li>)}
        </ul>
      )}
      <ul className="small trampas-donde">
        <li>{v.revisando ? t("Every call to a model is checked: the coding agent's (its commands' output and the files it reads), the diagnostician's, the estimator's.") : t("Calls to models are not checked (TRAMPAS=off).")}</li>
        {v.llave && <li>{t("A decoy agent key lies with them: whoever presents it to the Ruta is refused and you are told.")}</li>}
      </ul>
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        <button className="primary" disabled={busy || !encendidas} onClick={probar}>{t("Test the cut")}</button>
        {!rotar ? <button disabled={busy || !encendidas} onClick={() => setRotar(true)}>{t("Rotate")}</button> : (
          <span className="row" style={{ gap: 6 }}>
            <span className="small">{t("New ones replace these everywhere. Rotate?")}</span>
            <button className="primary" disabled={busy} onClick={hacerRotar}>{t("Yes, rotate")}</button>
            <button disabled={busy} onClick={() => setRotar(false)}>{t("Cancel")}</button>
          </span>
        )}
      </div>
      {prueba && (
        <p className="trampas-prueba small" role="status" style={{ margin: 0 }}>
          {t("Cut in {time}: a conversation holding {asomo} (from {lugar}) never reached the model, and cost nothing.", { time: tiempo(prueba.micros), asomo: prueba.asomo, lugar: prueba.lugar })}
        </p>
      )}
      {v.ultimos.length > 0 && (
        <div className="stack-sm">
          <h3 style={{ margin: 0 }}>{t("Last caught")}</h3>
          <ul className="trampas-ultimos small">
            {v.ultimos.map((d) => (
              <li key={d.id}>
                {d.prueba && <span className="badge">{t("the page's test")}</span>} <strong>{d.fuente}</strong> · {d.detalle} <span className="muted">· {timeAgo(d.at)}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
