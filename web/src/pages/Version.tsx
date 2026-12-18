import { useEffect, useState, type ReactNode } from "react";
import { NavLink } from "react-router-dom";
import { envApi, session, timeAgo, type PlatformRelease, type PlatformVersion, type Published } from "../api";
import { usePoll } from "../components/ui";
import { t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "../components/conexion-aviso";

// The Environment link, marked when a newer rendimiento is ready.
export function EnvironmentNavLink({ dibujo }: { dibujo?: ReactNode }) {
  const { data } = usePoll(() => envApi.version().catch(() => undefined), [], 5 * 60000);
  const ready = data?.status?.available && data.status.latest;
  const deploy = !!data?.status?.manifests?.changed?.length;
  return (
    <NavLink to="/environment" className="nav-link" title={ready ? t("A new version of rendimiento is ready") : deploy ? t("make deploy is needed") : undefined}>
      {dibujo}{t("Environment")}{ready ? <span className="nav-count">{t("new")}</span> : deploy && <span className="nav-count">make deploy</span>}
    </NavLink>
  );
}

/**
 * The version rendimiento runs, when it builds itself, and how to move it to the newest release: after the person says yes, the
 * platform restarts in it, and the page reloads once the new version answers.
 */
export function useActualizar() {
  const { data, error, setData } = usePoll(envApi.version, [], 60000);
  const [target, setTarget] = useState<Destino | undefined>(() => leerEspera());
  const [failed, setFailed] = useState<string>();

  // While it restarts the API stops answering; once it answers with the new
  // release, reload the page so the new UI loads too. After the reload the
  // first answers may still come from an old pod that is ending, or from the
  // browser's copy (trabajador/sw.ts): the page keeps saying it is updating
  // until one says the new release runs, instead of offering the button again.
  useEffect(() => {
    if (!target) return;
    const id = setInterval(() => {
      envApi.version().then((v) => {
        if (!llego(v, target)) return setData(v);
        const espera = leerEspera();
        if (espera && !espera.recargada) {
          guardarEspera({ ...espera, recargada: true });
          location.reload();
          return;
        }
        guardarEspera(undefined);
        setTarget(undefined);
        setData(v);
      }, () => undefined);
    }, 5000);
    return () => clearInterval(id);
  }, [target, setData]);

  // A release of the platform's builds, or a version imported from its package (encargo 122).
  const update = async (v: PlatformRelease) => {
    const pregunta = v.importada
      ? t("Update rendimiento to {v}, imported from its package? It restarts: for about a minute the page and webhooks do not answer, and runs in progress start again.", { v: v.version || t("this version") })
      : t("Update rendimiento to release #{n}? It restarts: for about a minute the page and webhooks do not answer, and runs in progress start again.", { n: v.release ?? 0 });
    if (!confirm(pregunta)) return;
    setFailed(undefined);
    try {
      const destino: Destino = v.importada ? { n: 0, i: v.importada } : { n: v.release ?? 0 };
      if (destino.i) await envApi.updateImportada(destino.i);
      else await envApi.update(destino.n);
      guardarEspera({ ...destino, recargada: false, desde: Date.now() });
      setTarget(destino);
    } catch (e) {
      setFailed(e instanceof Error ? e.message : String(e));
    }
  };
  return { data, error, target, failed, update };
}

/** What this tab is updating to: a release (n), or an imported version (i, its import's id). */
type Destino = { n: number; i?: number };
/** Whether the platform answers in the version it was updating to. */
function llego(v: PlatformVersion, d: Destino): boolean {
  const cur = v.status?.current;
  return d.i ? cur?.importada === d.i : (cur?.release ?? 0) >= d.n;
}

/** The release this tab is updating to, kept across its reload (sessionStorage: this tab only; nothing when it is blocked). */
type Espera = Destino & { recargada: boolean; desde: number };
// An update that did not answer in this long is not waited for any more: the button shows again.
const ESPERA_MAXIMA_MS = 10 * 60000;
const ESPERA = "rendimiento-actualizando";
function leerEspera(): Espera | undefined {
  try {
    const e = JSON.parse(sessionStorage.getItem(ESPERA) ?? "null") as Espera | null;
    return e && typeof e.n === "number" && Date.now() - e.desde < ESPERA_MAXIMA_MS ? e : undefined;
  } catch {
    return undefined;
  }
}
function guardarEspera(e: Espera | undefined) {
  try {
    if (e) sessionStorage.setItem(ESPERA, JSON.stringify(e));
    else sessionStorage.removeItem(ESPERA);
  } catch {
    /* storage blocked: the page still reloads, only without the wait after it */
  }
}

/** The update button of the Environment page's header: only when a newer release is ready and an administrator looks. */
export function BotonActualizar() {
  const { data, target, failed, update } = useActualizar();
  const conexion = useConexion();
  const st = data?.status;
  if (!session.operator || !st?.available || !st.latest) return null;
  if (target) return <span className="badge warn">{t("Updating… the page reloads when the new version answers")}</span>;
  return (
    <>
      <button className="primary pildora" {...apagado(conexion)} onClick={() => void update(st.latest!)}>
        {st.latest.importada ? t("Update to {v}", { v: st.latest.version || t("this version") }) : t("Update to release #{n}", { n: st.latest.release ?? 0 })}
      </button>
      {failed && <span className="small" style={{ color: "var(--bad)" }}>{failed}</span>}
    </>
  );
}

/**
 * What the Update button cannot do: the platform's manifests changed, and `make deploy` applies them. The version and its
 * button are in the Environment page's header and its Platform figure, once; this says only what is left for the person.
 */
export function AvisoDeploy() {
  const { data } = useActualizar();
  const st = data?.status;
  const manifests = st?.manifests;
  if (!data?.enabled || !st || !manifests) return null;
  if (manifests.changed?.length) {
    return (
      <div className="bando warn">
        <span className="bando-titulo">{t("Bando")}</span>
        <div className="small" style={{ flexBasis: "100%" }}>
          <p style={{ margin: "4px 0" }}>
            <strong>{t("make deploy is needed")}</strong>{" "}
            {st.available
              ? t("This version also changes the platform's manifests, which the Update button does not apply. After updating, run in your copy of rendimiento:")
              : t("The platform's manifests changed since the last make deploy ({sha}), and the Update button does not apply them. Run in your copy of rendimiento:", { sha: (manifests.applied ?? "").slice(0, 7) })}
          </p>
          <pre className="file">git pull && make deploy</pre>
          <span className="muted">{t("Changed:")} <span className="mono">{manifests.changed.join(", ")}</span></span>
        </div>
      </div>
    );
  }
  if (!manifests.applied) {
    return <p className="small muted" style={{ margin: 0 }}>{t("rendimiento cannot tell yet whether make deploy is needed: it learns which commit was applied the next time make deploy runs.")}</p>;
  }
  return null;
}

/** The first lines of a release's notes, without GitHub's headings and links to every pull request. */
function resumen(notas: string): string[] {
  return notas.split("\n").map((l) => l.trim()).filter((l) => l.startsWith("- ") || l.startsWith("* ")).map((l) => l.slice(2)).slice(0, 5);
}

/**
 * The published rendimiento, for the platform's administrators only (decision 138): the version running here, the newest
 * on GitHub with its notes, and how this install takes it. With `onlyNewer`, it shows only when there is a newer one (the
 * home page); on the Environment page it always shows.
 */
export function Publicada({ onlyNewer = false }: { onlyNewer?: boolean }) {
  const { data, setData } = usePoll(() => (session.operator ? envApi.published() : Promise.resolve(undefined as Published | undefined)), [], 30 * 60000);
  const [busy, setBusy] = useState<string>();
  const [failed, setFailed] = useState<string>();
  const conexion = useConexion();

  // While it restarts it does not answer; once it answers in another version, reload so the new UI loads too.
  useEffect(() => {
    if (!busy || !data) return;
    const before = data.version;
    const id = setInterval(() => {
      envApi.published().then((p) => { if (p.version !== before) location.reload(); }, () => undefined);
    }, 4000);
    return () => clearInterval(id);
  }, [busy, data]);

  if (!session.operator || !data || data.how === "self") return null; // a cluster that builds itself has its own card
  if (onlyNewer && !data.newer && !data.lastChange) return null;
  const l = data.latest;
  const cmd = data.how === "helm"
    ? `helm upgrade rendimiento oci://ghcr.io/rendimiento-ai/charts/rendimiento --version ${l?.version ?? ""} --reuse-values`
    : "curl -fsSL https://rendimiento.ai/instalar | sh";
  const act = (what: string, run: () => Promise<void>) => {
    setFailed(undefined);
    setBusy(what);
    run().catch((e: Error) => { setBusy(undefined); setFailed(e.message); });
  };
  return (
    <div className={`bando ${data.newer ? "warn" : "ok"} publicada`}>
      <span className="bando-titulo">{t("Version")}</span>
      <strong>{t("rendimiento {v}", { v: data.version })}</strong>
      {data.lastChange && (
        <span className="small">
          {data.lastChange.regreso
            ? data.lastChange.quien === "automatic"
              ? t("{a} did not stay up: rendimiento went back from it to {b} by itself", { a: data.lastChange.de, b: data.lastChange.a })
              : t("rendimiento went back from {a} to {b}", { a: data.lastChange.de, b: data.lastChange.a })
            : t("rendimiento was updated from {a} to {b}", { a: data.lastChange.de, b: data.lastChange.a })}
        </span>
      )}
      {data.error && <span className="small muted">{t("Could not ask GitHub which version is published: {why}", { why: data.error })}</span>}
      {l && !data.newer && <span className="sello puesto">{t("Up to date")} ✓</span>}
      {busy && <span className="badge warn">{t("Restarting in the other version… the page reloads when it answers")}</span>}
      {!busy && data.previous && (
        <button className="sello" {...apagado(conexion)} onClick={() => act("back", () => envApi.goBack())}>{t("Go back to {v}", { v: data.previous })}</button>
      )}
      {l && data.newer && (
        <>
          <span className="small"><a href={l.url} target="_blank" rel="noreferrer">{t("{v} is published", { v: l.version })}</a> · {timeAgo(l.fecha)}</span>
          <span className={`badge ${data.onlyFix ? "ok" : "warn"}`}>{data.onlyFix ? t("fixes") : t("new features")}</span>
          {!l.firmada && <span className="badge bad">{t("not signed: rendimiento will not install it by itself")}</span>}
          {data.canInstall && !busy && (
            <button className="sello" {...apagado(conexion)} onClick={() => act("install", () => envApi.install(l.version))}>{t("Update to {v}", { v: l.version })}</button>
          )}
          {resumen(l.notas).length > 0 && (
            <ul className="small publicada-notas">{resumen(l.notas).map((n, i) => <li key={i}>{n}</li>)}</ul>
          )}
          {!data.canInstall && (
            <div className="small" style={{ flexBasis: "100%" }}>
              <p style={{ margin: "4px 0" }}>{data.how === "helm" ? t("To update this cluster:") : t("To update this computer (your apps and data stay):")}</p>
              <pre className="file" style={{ whiteSpace: "pre-wrap" }}>{cmd}</pre>
            </div>
          )}
          {data.canInstall && (
            <p className="small" style={{ flexBasis: "100%", margin: 0 }}>{t("Your apps keep running while rendimiento restarts. If the new version does not stay up, rendimiento goes back by itself.")}</p>
          )}
        </>
      )}
      {data.how === "computer" && !onlyNewer && (
        <label className="small" style={{ flexBasis: "100%" }}>
          <input type="checkbox" checked={data.auto} onChange={(e) => {
            const on = e.target.checked;
            envApi.autoUpdate(on).then(() => setData({ ...data, auto: on }), (err: Error) => setFailed(err.message));
          }} /> {t("Install fix releases by myself (0.2.0 → 0.2.1); releases with new features wait for your click")}
        </label>
      )}
      {failed && <span className="small" style={{ color: "var(--bad)", flexBasis: "100%" }}>{failed}</span>}
    </div>
  );
}
