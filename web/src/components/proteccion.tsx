import { useState } from "react";
import { api, timeAgo, type ProteccionVista } from "../api";
import { usePoll } from "./ui";
import { t } from "../i18n";

/**
 * How an app's default branch is protected on its forja (encargo 141). rendimiento only reads the forja's rule, once a
 * day, when the app is made and when asked: it never makes or changes it, since a platform that can take the
 * protection away does not protect.
 */

/** The three things the rule must hold, each ✓ or ✗ with what it means. */
function puntos(v: ProteccionVista, app: string) {
  const p = v.proteccion!;
  return [
    { ok: p.pull, que: t("Pull request"), mas: p.pull ? t("Changes come only through one.") : t("Not required: anyone can push straight to the branch.") },
    { ok: p.check, que: <>{t("Required check")} <code>rendimiento: {app}</code></>, mas: p.check ? t("It must pass before merging.") : t("Not required before merging.") },
    {
      ok: p.noForzar && p.noBorrar, que: t("Force-push and deletion"),
      mas: p.noForzar && p.noBorrar ? t("Blocked.") : !p.noForzar && !p.noBorrar ? t("Neither is blocked.") : !p.noForzar ? t("Force-push is not blocked.") : t("Deletion is not blocked."),
    },
  ];
}

/** «Look again»: asks the forja for its rule now. */
function useRevisar(app: string, onDone: (v: ProteccionVista) => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const revisar = async () => {
    setBusy(true);
    setError(undefined);
    try {
      onDone(await api.revisarProteccion(app));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return { busy, error, revisar };
}

/** The urgent notice at the top of an app's page while its branch's rule misses something. */
export function AvisoProteccion({ name, branch, plegado }: { name: string; branch: string; plegado?: boolean }) {
  const { data, reload } = usePoll(() => api.proteccion(name).catch(() => undefined), [name], 0);
  const [nuevo, setNuevo] = useState<ProteccionVista>();
  const { busy, error, revisar } = useRevisar(name, (v) => { setNuevo(v); reload(); });
  const v = nuevo ?? data;
  if (v?.estado === "sin-reglas" && v.proteccion) {
    return (
      <section className="alert info proteccion-aviso" style={{ marginTop: 12 }} aria-labelledby="proteccion-titulo">
        <strong id="proteccion-titulo">{t("The default branch of {app} cannot be protected on this plan", { app: name })}</strong>
        <p className="small" style={{ margin: "4px 0 8px" }}>
          {t("GitHub allows no branch rules on a private repository with the free plan: neither rulesets nor branch protection. Until the repository is public, or its owner moves to GitHub Pro or Team, anyone with write access could push straight to {branch}; rendimiento's /git/ still refuses its agents.", { branch })}
        </p>
        <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
          {v.ajustesUrl && <a className="btn-link" href={v.ajustesUrl} target="_blank" rel="noreferrer">{t("Open the repository's settings ↗")}</a>}
          <button disabled={busy} onClick={revisar}>{busy ? t("Looking at it…") : t("Look again")}</button>
        </div>
        {error && <p className="small" role="alert">{error}</p>}
        <p className="small muted" style={{ marginBottom: 0 }}>
          {t("Looked at {time} · it is looked at every day and when the app is made.", { time: timeAgo(v.proteccion.revisada) })}
        </p>
      </section>
    );
  }
  if (!v || v.estado !== "falta" || !v.proteccion) return null;
  const archivo = `${name}-${branch.replaceAll("/", "-")}.json`;
  const titulo = <strong id="proteccion-titulo">{t("The default branch of {app} is not protected", { app: name })}</strong>;
  const cuerpo = (
    <>
      <p className="small" style={{ margin: "4px 0 8px" }}>
        {t("An agent with another credential, or a leaked key, could push straight to {branch} without going through rendimiento. Do it soon: it takes a minute.", { branch })}
      </p>
      <ul className="proteccion-puntos">
        {puntos(v, name).map((x, i) => (
          <li key={i} className={x.ok ? "ok" : "falta"}>
            <span aria-hidden="true">{x.ok ? "✓" : "✗"}</span> <strong>{x.que}</strong> <span className="small">{x.mas}</span>
          </li>
        ))}
      </ul>
      {v.regla
        ? <p className="small">{t("Download the rule: it already carries this app's check and rendimiento's App id. On GitHub, Rulesets → New ruleset → Import a ruleset, choose the file and press Create. rendimiento looks again by itself and this notice goes away.")}</p>
        : <p className="small">{t("Make the rule in the forja's settings for the branch: changes only through a pull request, rendimiento's check required, force-push and deletion blocked. Then look again.")}</p>}
      {v.proteccion.error && <p className="small">{t("The last look could not be made: {why}", { why: v.proteccion.error })}</p>}
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        {v.regla && <a className="btn-link" href={api.reglaProteccionURL(name)} download={archivo}>{t("Download the rule ({file})", { file: archivo })}</a>}
        {v.rulesetsUrl && <a className="btn-link" href={v.rulesetsUrl} target="_blank" rel="noreferrer">{t("Open Rulesets on GitHub ↗")}</a>}
        <button disabled={busy} onClick={revisar}>{busy ? t("Looking at it…") : t("Look again")}</button>
      </div>
      {error && <p className="small" role="alert">{error}</p>}
      <p className="small muted" style={{ marginBottom: 0 }}>
        {t("rendimiento only reads the rules, it never changes them: a platform that can take the protection away does not protect.")}{" "}
        {t("Looked at {time} · it is looked at every day and when the app is made.", { time: timeAgo(v.proteccion.revisada) })}
      </p>
    </>
  );
  return (
    <section className="alert proteccion-aviso" style={{ marginTop: 12 }} aria-labelledby="proteccion-titulo">
      {plegado ? <details><summary>{titulo} <span className="ver">{t("See what is missing")}</span></summary>{cuerpo}</details> : <>{titulo}{cuerpo}</>}
    </section>
  );
}

/** Settings › Repository: the branch's protection in one line, and the app's address for agents (/git/<app>). */
export function RepositorioProteccion({ name }: { name: string }) {
  const { data, reload } = usePoll(() => api.proteccion(name), [name], 0);
  const [nuevo, setNuevo] = useState<ProteccionVista>();
  const { busy, error, revisar } = useRevisar(name, (v) => { setNuevo(v); reload(); });
  const v = nuevo ?? data;
  if (!v) return null;
  const p = v.proteccion;
  return (
    <>
      <div className="row between">
        <span className="muted">{t("Default branch protection")}</span>
        <span>
          {v.estado === "completa" && p && (
            <><strong className="ok">{t("✓ Protected")}</strong> <span className="small muted">{t("pull request · rendimiento's check · no force-push · looked at {time}", { time: timeAgo(p.revisada) })}</span></>
          )}
          {v.estado === "falta" && <strong className="falta">{t("✗ Something is missing: see the notice above")}</strong>}
          {v.estado === "sin-reglas" && <span className="muted">{t("This repository's plan allows no rules: see the notice above")}</span>}
          {v.estado === "pendiente" && <span className="muted">{t("Not looked at yet")}</span>}
          {v.estado === "sin-forja" && <span className="muted">{t("This app's forja cannot say")}</span>}
          {v.estado !== "sin-forja" && <> <button className="link" disabled={busy} onClick={revisar}>{busy ? t("Looking at it…") : t("Look again")}</button></>}
        </span>
      </div>
      {error && <p className="small" role="alert">{error}</p>}
      {v.git && (
        <div className="row between">
          <span className="muted">{t("Git for agents")}</span>
          <code>{v.git}</code>
        </div>
      )}
    </>
  );
}
