import { useState } from "react";
import { envApi, timeAgo, type EstadoExterno, type ExternosVista } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { lang, t, tn } from "../i18n";

/** The book, in the reader's language. */
const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/" : "https://learn.rendimiento.ai/";

const etiqueta: Record<EstadoExterno, string> = {
  local: "Local",
  externo: "External",
  rechazado: "Refused",
  apagado: "Off",
  sin_configurar: "Not set up",
};
const clase: Record<EstadoExterno, string> = { local: "ok", externo: "warn", rechazado: "", apagado: "", sin_configurar: "" };

/**
 * «What leaves here» (encargo 110, decision 269): each thing the platform talks to, where it goes, and whether that
 * is local, external, off or not set up, with the setting that changes it and the book's page. «Test» runs a pod in
 * the builds' namespace that tries each destination, so what really gets out is seen, not only what is configured.
 */
export function Externos() {
  const { data: v, setData, error } = usePoll(envApi.externos, [], 120000);
  if (error) return <ErrorBox error={error} />;
  if (!v) return null;
  return <TablaExternos v={v} setData={setData} />;
}

/** The same, for a page that already asked for it. */
export function TablaExternos({ v, setData }: { v: ExternosVista; setData: (v: ExternosVista) => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const probar = () => {
    setBusy(true); setErr(undefined);
    envApi.probarExternos().then((nv) => { setBusy(false); setData(nv); }, (e) => { setBusy(false); setErr(e); });
  };
  const respondieron = v.ultima?.resultados.filter((r) => r.respondio) ?? [];
  return (
    <section className="card stack externos" aria-labelledby="externos-h">
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <h2 id="externos-h" style={{ margin: 0 }}>{t("What leaves here")}</h2>
        <span className={`badge ${v.externas === 0 ? "ok" : "warn"}`}>
          {v.externas === 0 ? t("Nothing external") : tn(v.externas, "1 goes outside", "{n} go outside")}
        </span>
      </div>
      <p className="small muted" style={{ margin: 0 }}>
        {t("Everything the platform talks to, and where it goes. Local is inside the cluster or your network; external leaves for the internet. Test tries each one from a pod like the builds', so you see what really gets out.")}
      </p>
      {v.nadaExterno && (
        <p className="small" style={{ margin: 0 }}>
          {(v.rechazadas ?? 0) === 0
            ? t("NADA_EXTERNO=1 is on: nothing outside is used.")
            : tn(v.rechazadas ?? 0, "NADA_EXTERNO=1 is on: 1 thing outside is not used. Point its setting to a local address to use it.", "NADA_EXTERNO=1 is on: {n} things outside are not used. Point their settings to local addresses to use them.")}
          {" "}<a href={LIBRO + "environment/sin-nada-externo/"} target="_blank" rel="noreferrer">{t("the book")}</a>
        </p>
      )}
      {v.dependencias.length === 0 && <p className="small muted" style={{ margin: 0 }}>{t("This platform does not say what leaves it.")}</p>}
      <div className="table-wrap">
        <table className="externos-tabla small">
          <thead>
            <tr><th>{t("What")}</th><th>{t("Goes to")}</th><th>{t("State")}</th><th>{t("Setting")}</th></tr>
          </thead>
          <tbody>
            {v.dependencias.map((d) => (
              <tr key={d.id}>
                <td>
                  <strong>{d.name}</strong>
                  <div className="muted">{d.summary}</div>
                  {d.note && <div className="muted">{d.note}</div>}
                  {d.volcados && d.volcados.length > 0 && (
                    <div className="muted">
                      {d.volcados.map((o, i) => (
                        <span key={o.ecosistema}>
                          {i > 0 && ", "}{t("{eco} of {date}", { eco: o.ecosistema, date: o.fecha })}
                          {o.viejo && <> <span className="badge warn">{t("old")}</span></>}
                        </span>
                      ))}
                    </div>
                  )}
                </td>
                <td>{d.host ? <code>{d.host}</code> : <span className="muted">—</span>}</td>
                <td><span className={`badge ${clase[d.estado]}`}>{t(etiqueta[d.estado])}</span></td>
                <td>
                  {d.variable && <code>{d.variable}</code>}
                  {d.libro && <> {d.variable && " · "}<a href={LIBRO + d.libro} target="_blank" rel="noreferrer">{t("the book")}</a></>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <button className="primary" disabled={busy || !v.puedeProbar} onClick={probar}>{busy ? t("Testing…") : t("Test what gets out")}</button>
        {!v.puedeProbar && <span className="small muted">{t("The test needs the cluster.")}</span>}
      </div>
      {v.ia && <LoQueVeLaIA ia={v.ia} />}
      {v.ultima && (
        <div className="stack-sm" role="status">
          <p className="small" style={{ margin: 0 }}>
            {respondieron.length === 0
              ? t("Nothing answered: a pod like the builds' cannot get out.")
              : tn(respondieron.length, "{n} of {total} answered from a pod like the builds'", "{n} of {total} answered from a pod like the builds'", { total: v.ultima.resultados.length })}
            {" "}<span className="muted">· {v.ultima.nodo ? t("on {node}, {when}", { node: v.ultima.nodo, when: timeAgo(v.ultima.at) }) : timeAgo(v.ultima.at)}</span>
          </p>
          <ul className="externos-prueba small">
            {v.ultima.resultados.map((r) => (
              <li key={r.host}>
                <span className={`badge ${r.respondio ? "warn" : "ok"}`}>{r.respondio ? t("answered") : t("did not get out")}</span>{" "}
                <code>{r.host}</code>{r.configurado && <span className="muted"> · {t("configured")}</span>}
                {!r.respondio && r.detail && <span className="muted"> · {r.detail}</span>}
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

/** The agents' names, as the AI page calls them. */
const nombreAgente: Record<string, string> = {
  "agent: diagnostician": "The diagnostician", "agent: coder": "The coding agent", "agent: explorer": "The explorer", "agent: estimator": "The estimator",
  "agent: al día": "Al día", "agent: conversation": "Conversations", "agent: summary": "The day's summary",
};

/**
 * What leaves to an AI (encargo 120): the model each agent thinks with, and
 * which agent keys see which apps. Local stays here; the rest goes outside.
 */
function LoQueVeLaIA({ ia }: { ia: NonNullable<ExternosVista["ia"]> }) {
  const privadas = new Set(ia.soloLocal);
  const ven = (apps: string[], modelo: string) => {
    if (modelo === "interno") return apps.length ? apps.join(", ") : t("every app");
    if (apps.length) {
      const si = apps.filter((a) => !privadas.has(a));
      return si.length ? si.join(", ") : t("none");
    }
    return privadas.size ? t("every app but {apps}", { apps: ia.soloLocal.join(", ") }) : t("every app");
  };
  return (
    <div className="stack-sm">
      <h3 style={{ margin: 0 }}>{t("What AI sees")}</h3>
      <p className="small muted" style={{ margin: 0 }}>
        {privadas.size
          ? t("These apps' data does not leave: only the local model reads them. {apps}", { apps: ia.soloLocal.join(", ") })
          : t("No app is marked «its data does not leave» (its Settings, or ai.soloLocal in its rendimiento.yaml).")}
      </p>
      <div className="table-wrap">
        <table className="externos-tabla small">
          <thead><tr><th>{t("Who")}</th><th>{t("Model")}</th><th>{t("Sees")}</th></tr></thead>
          <tbody>
            {ia.agentes.map((a) => (
              <tr key={a.agente}>
                <td><strong>{t(nombreAgente[a.agente] ?? a.agente)}</strong>{a.propio && <span className="muted"> · {t("its own choice")}</span>}</td>
                <td><span className={`badge ${a.proveedor === "local" ? "ok" : "warn"}`}>{a.proveedor === "local" ? t("local") : t("outside")}</span></td>
                <td>{a.proveedor === "local" ? t("every app") : ven([], "externo")}</td>
              </tr>
            ))}
            {ia.llaves.map((k) => (
              <tr key={"llave-" + k.nombre}>
                <td><strong>{k.nombre}</strong> <span className="muted">· {t("agent key")}</span></td>
                <td><span className={`badge ${k.modelo === "interno" ? "ok" : "warn"}`}>{k.modelo === "interno" ? t("internal") : t("outside")}</span></td>
                <td>{ven(k.apps, k.modelo)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
