import { useState } from "react";
import { envApi, timeAgo, type VolcadosOSV } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { lang, t } from "../i18n";

/** The book, in the reader's language. */
const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/" : "https://learn.rendimiento.ai/";

const estadoNombre: Record<string, string> = { listo: "in use", pendiente: "waiting to be read", cargando: "being read", fallo: "failed" };
const estadoClase: Record<string, string> = { listo: "ok", pendiente: "", cargando: "", fallo: "bad" };

/** How many whole days have passed since a date. */
function diasDesde(fecha: string): number {
  return Math.floor((Date.now() - new Date(fecha).getTime()) / 86400000);
}

/**
 * The mirror of OSV at home (encargo 169): in the mode «nothing external» the security advisories come from the dumps
 * of osv.dev uploaded here (one all.zip per ecosystem, downloaded on a computer with internet). The file goes in
 * pieces, and the control service reads it once they are all in; until an ecosystem has a dump, its dependencies are
 * said not looked at.
 */
export function EspejoOSV() {
  const { data: v, setData, error } = usePoll(envApi.volcadosOSV, [], 15000);
  const [eco, setEco] = useState("npm");
  const [archivo, setArchivo] = useState<File>();
  const [subiendo, setSubiendo] = useState<string>();
  const [err, setErr] = useState<unknown>();
  if (error) return <ErrorBox error={error} />;
  if (!v) return null;
  const subir = async () => {
    if (!archivo) return;
    setErr(undefined);
    const partes = Math.max(1, Math.ceil(archivo.size / v.pieza));
    try {
      for (let n = 0; n < partes; n++) {
        setSubiendo(t("Uploading piece {n} of {total}…", { n: n + 1, total: partes }));
        await envApi.parteOSV(eco, n, archivo.slice(n * v.pieza, (n + 1) * v.pieza));
      }
      setData(await envApi.cargarOSV(eco, partes));
      setArchivo(undefined);
    } catch (e) {
      setErr(e);
    } finally {
      setSubiendo(undefined);
    }
  };
  const borrar = (e: string) => {
    if (!confirm(t("Remove the dump of {eco}? Its dependencies will be said not looked at until you upload another.", { eco: e }))) return;
    setErr(undefined);
    envApi.borrarOSV(e).then(setData, setErr);
  };
  return (
    <section className="card stack" aria-labelledby="espejo-osv-h">
      <h2 id="espejo-osv-h" style={{ margin: 0 }}>{t("Mirror of OSV")}</h2>
      <p className="small muted" style={{ margin: 0 }}>
        {t("With NADA_EXTERNO=1 the security advisories come from here, with nothing going out. Download an ecosystem's all.zip from OSV on a computer with internet and upload it; an ecosystem with no dump is said not looked at, never clean.")}
        {" "}<a href={LIBRO + "environment/espejo-osv/"} target="_blank" rel="noreferrer">{t("the book")}</a>
      </p>
      <p className="small" style={{ margin: 0 }}>
        <span className={`badge ${v.en_uso ? "ok" : ""}`}>{v.en_uso ? t("The mirror answers") : t("The mirror is not in use")}</span>{" "}
        {v.en_uso
          ? t("The security advisories come from these dumps: upload a newer one when one is old.")
          : t("The security advisories do not come from here, so you do not need to upload anything. What is below is only kept, in case you turn NADA_EXTERNO on.")}
      </p>
      {v.volcados.length === 0 ? (
        <p className="small" style={{ margin: 0 }}>{t("No dump yet.")}</p>
      ) : (
        <div className="table-wrap">
          <table className="externos-tabla small">
            <thead><tr><th>{t("Ecosystem")}</th><th>{t("Dump of")}</th><th>{t("Advisories")}</th><th>{t("State")}</th><th /></tr></thead>
            <tbody>
              <VolcadoFilas v={v} borrar={borrar} />
            </tbody>
          </table>
        </div>
      )}
      <div className="row" style={{ gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <select value={eco} onChange={(e) => setEco(e.target.value)} aria-label={t("Ecosystem")} disabled={!!subiendo}>
          {v.ecosistemas.map((e) => <option key={e} value={e}>{e}</option>)}
        </select>
        <input type="file" accept=".zip,application/zip" aria-label={t("The dump (all.zip)")} disabled={!!subiendo}
          onChange={(e) => setArchivo(e.target.files?.[0])} />
        <button className="primary" disabled={!archivo || !!subiendo} onClick={() => void subir()}>{subiendo ?? t("Upload the dump")}</button>
      </div>
      <ErrorBox error={err} />
    </section>
  );
}

function VolcadoFilas({ v, borrar }: { v: VolcadosOSV; borrar: (eco: string) => void }) {
  return (
    <>
      {v.volcados.map((d) => {
        const dias = d.fecha && d.avisos > 0 ? diasDesde(d.fecha) : -1;
        const viejo = v.en_uso && dias > v.dias;
        return (
          <tr key={d.ecosistema}>
            <td><strong>{d.ecosistema}</strong></td>
            <td>
              {d.avisos > 0 ? d.fecha.slice(0, 10) : "—"}
              {viejo && <> <span className="badge warn">{t("old: {n} days", { n: dias })}</span></>}
              {d.cargado && d.avisos > 0 && <div className="muted">{t("loaded {when}", { when: timeAgo(d.cargado) })}{d.por ? ` · ${d.por}` : ""}</div>}
            </td>
            <td>{d.avisos > 0 ? d.avisos : "—"}</td>
            <td>
              <span className={`badge ${d.estado === "listo" && !v.en_uso ? "" : estadoClase[d.estado] ?? ""}`}>{t(d.estado === "listo" && !v.en_uso ? "kept, not in use" : estadoNombre[d.estado] ?? d.estado)}</span>
              {d.error && <div className="muted">{d.error}</div>}
            </td>
            <td><button type="button" className="link" onClick={() => borrar(d.ecosistema)}>{t("Remove")}</button></td>
          </tr>
        );
      })}
    </>
  );
}
