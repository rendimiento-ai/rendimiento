// Pins without a reason (encargo 143, Renovate 4): a person's branch that lowers a dependency of the app's own
// manifests, or turns its range into one exact version, with no retention that says why. Its run's page asks «Why is
// this version pinned?», and offers to hold it back with its reason instead, so the next agent knows.
import { useEffect, useState } from "react";
import { api, type App, type PaqueteCambio, type RetencionHecha, type Run } from "../api";
import { ErrorBox } from "./ui";
import { t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { mayActOnCopies } from "./copias";

/** The run's pins without a retention: nothing when it has none. */
export function Fijadas({ run, app, name }: { run: Run; app?: App; name: string }) {
  const [fijadas, setFijadas] = useState<PaqueteCambio[]>([]);
  const terminada = run.status === "succeeded" || run.status === "failed";
  useEffect(() => {
    if (!terminada) return;
    let vivo = true;
    api.fijadas(run.id).then((x) => vivo && setFijadas(x.fijadas), () => {});
    return () => {
      vivo = false;
    };
  }, [run.id, terminada]);
  if (fijadas.length === 0) return null;
  const may = !!app && mayActOnCopies(app);
  return (
    <section className="fijadas alert warn" aria-labelledby="fijadas-titulo">
      <h2 id="fijadas-titulo">{t("Why is this version pinned?")}</h2>
      <p className="small" style={{ margin: 0 }}>
        {t("This branch pins or lowers dependencies with no retention that says why. Renovate will propose them again, and the next agent will not know: hold each one back with its reason, or take the pin out.")}
      </p>
      <ul>
        {fijadas.map((c) => <Fijada key={`${c.archivo} ${c.paquete}`} c={c} app={name} runId={run.id} may={may} />)}
      </ul>
    </section>
  );
}

/** The versions Renovate may still propose to keep a pin: up to the version pinned. */
function hasta(v?: string): string {
  const s = (v ?? "").replace(/^[=^~v\s]+/, "").split(",")[0];
  return s ? `<=${s}` : "";
}

function Fijada({ c, app, runId, may }: { c: PaqueteCambio; app: string; runId: number; may: boolean }) {
  const conexion = useConexion();
  const [abierta, setAbierta] = useState(false);
  const [razon, setRazon] = useState("");
  const [permitidas, setPermitidas] = useState(hasta(c.despues));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [hecha, setHecha] = useState<RetencionHecha>();
  const retener = async () => {
    setBusy(true);
    setError(undefined);
    try {
      setHecha(await api.retener(app, { dependencia: c.paquete, permitidas: permitidas.trim(), retenida: c.antes, decision: "esperar",
        razon: razon.trim(), runId, revisar: "aviso" }));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <li>
      <code>{c.paquete}</code> {c.antes ?? "—"} → <strong>{c.despues}</strong> <span className="small muted">{c.archivo}</span>
      {hecha ? (
        <span className="small"> · {hecha.enlace ? <a href={hecha.enlace} target="_blank" rel="noreferrer">{t("Held back: merge its branch")}</a> : hecha.nota}</span>
      ) : may && !abierta ? (
        <> <button type="button" className="link" onClick={() => setAbierta(true)}>{t("Hold it back with its reason")}</button></>
      ) : null}
      {may && abierta && !hecha && (
        <div className="fijada-retener">
          <label className="small">
            {t("Why it is pinned")}
            <input value={razon} maxLength={2000} onChange={(e) => setRazon(e.target.value)} autoFocus />
          </label>
          <label className="small">
            {t("Versions Renovate may still propose")}
            <input value={permitidas} maxLength={100} onChange={(e) => setPermitidas(e.target.value)} />
          </label>
          <button type="button" className="primary" {...apagado(conexion, busy || !razon.trim() || !permitidas.trim())} onClick={retener}>
            {busy ? t("Holding back…") : t("Hold it back")}
          </button>
          <button type="button" onClick={() => setAbierta(false)}>{t("Cancel")}</button>
        </div>
      )}
      {error !== undefined && <ErrorBox error={error} />}
    </li>
  );
}
