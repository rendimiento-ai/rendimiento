import { useState, type ReactNode } from "react";
import { envApi, session, timeAgo, type Importacion } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { lang, t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { useActualizar } from "../pages/Version";

/** The book, in the reader's language. */
const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/" : "https://learn.rendimiento.ai/";

const estadoNombre: Record<string, string> = { lista: "ready", pendiente: "waiting to be read", importando: "being read", fallo: "failed" };
const estadoClase: Record<string, string> = { lista: "ok", pendiente: "", importando: "", fallo: "bad" };

/** A size in MB, rounded. */
function megas(bytes: number): string {
  return t("{n} MB", { n: Math.max(1, Math.round(bytes / (1 << 20))) });
}

/**
 * «Import version» (encargo 122): each version of rendimiento also publishes a signed package (its images for both
 * architectures, the manifests, the migrations and the notes). Uploaded here in pieces, or put in the folder IMPORTAR_DIR,
 * the control service checks its signature, loads its images into the cluster's registry, and the version is offered to
 * update like any other. In the mode «nothing external» it is the only way to update.
 */
export function ImportarVersion() {
  const { data: v, setData, error } = usePoll(envApi.importaciones, [], 15000);
  const { data: ver, target, failed, update } = useActualizar();
  const conexion = useConexion();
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
        await envApi.parteImportar(n, archivo.slice(n * v.pieza, (n + 1) * v.pieza));
      }
      setData(await envApi.pedirImportar(partes));
      setArchivo(undefined);
    } catch (e) {
      setErr(e);
    } finally {
      setSubiendo(undefined);
    }
  };
  const actual = ver?.status?.current?.importada;
  const ocupada = v.importaciones.some((i) => i.origen === "subida" && (i.estado === "pendiente" || i.estado === "importando"));
  return (
    <section className="card stack" aria-labelledby="importar-h">
      <h2 id="importar-h" style={{ margin: 0 }}>{t("Import version")}</h2>
      <p className="small muted" style={{ margin: 0 }}>
        {v.nadaExterno
          ? t("With NADA_EXTERNO=1 this is the only way to update. Download the version's package (rendimiento-<version>.paquete) on a computer with internet and upload it here: its signature is checked, its images go into the cluster's registry, and then you can update to it.")
          : t("For a cluster without internet: download the version's package (rendimiento-<version>.paquete) on a computer with internet and upload it here. Its signature is checked, its images go into the cluster's registry, and then you can update to it.")}
        {" "}<a href={LIBRO + "environment/importar/"} target="_blank" rel="noreferrer">{t("the book")}</a>
      </p>
      {v.carpeta && <p className="small" style={{ margin: 0 }}>{t("The packages put in the folder IMPORTAR_DIR are imported by themselves too.")}</p>}
      {!v.registro && <p className="small" style={{ margin: 0, color: "var(--bad)" }}>{t("This platform has no registry (REGISTRY): a package's images cannot be loaded.")}</p>}
      {v.importaciones.length === 0 ? (
        <p className="small" style={{ margin: 0 }}>{t("No package imported yet.")}</p>
      ) : (
        <div className="table-wrap">
          <table className="externos-tabla small">
            <thead><tr><th>{t("Version")}</th><th>{t("From")}</th><th>{t("State")}</th><th /></tr></thead>
            <tbody>
              {v.importaciones.map((i) => (
                <Fila key={i.id} i={i} actual={actual === i.id} boton={
                  session.operator && i.estado === "lista" && actual !== i.id && !target ? (
                    <button className="sello" {...apagado(conexion)} onClick={() => void update({ importada: i.id, version: i.resumen?.version, sha: i.resumen?.sha ?? "", image: i.imagen ?? "", at: i.hecha ?? i.creada })}>
                      {t("Update to {v}", { v: i.resumen?.version || t("this version") })}
                    </button>
                  ) : undefined
                } />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {target && <span className="badge warn">{t("Updating… the page reloads when the new version answers")}</span>}
      {failed && <span className="small" style={{ color: "var(--bad)" }}>{failed}</span>}
      <div className="row" style={{ gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <input type="file" accept=".paquete" aria-label={t("The package (.paquete)")} disabled={!!subiendo || ocupada}
          onChange={(e) => setArchivo(e.target.files?.[0])} />
        <button className="primary" {...apagado(conexion, !archivo || !!subiendo || ocupada)} onClick={() => void subir()}>{subiendo ?? t("Upload the package")}</button>
      </div>
      <ErrorBox error={err} />
    </section>
  );
}

function Fila({ i, actual, boton }: { i: Importacion; actual: boolean; boton?: ReactNode }) {
  const r = i.resumen;
  return (
    <tr>
      <td>
        <strong>{r?.version || "—"}</strong>
        {actual && <> <span className="sello puesto">{t("Running")} ✓</span></>}
        {r && r.bytes > 0 && (
          <div className="muted">
            {[r.plataformas?.join(", "), megas(r.bytes), r.osv?.length ? t("dumps of OSV: {ecos}", { ecos: r.osv.map((o) => o.ecosistema).join(", ") }) : ""].filter(Boolean).join(" · ")}
          </div>
        )}
      </td>
      <td>
        {i.origen === "carpeta" ? <span className="mono">{i.archivo}</span> : t("uploaded")}
        <div className="muted">{timeAgo(i.creada)}{i.por ? ` · ${i.por}` : ""}</div>
      </td>
      <td>
        <span className={`badge ${estadoClase[i.estado] ?? ""}`}>{t(estadoNombre[i.estado] ?? i.estado)}</span>
        {i.error && <div className="muted">{i.error}</div>}
      </td>
      <td>{boton}</td>
    </tr>
  );
}
