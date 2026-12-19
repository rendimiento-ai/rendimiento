import { CabeceraAcceso } from "../components/accesos";
// The person's accounts on the forjas (Ruta 102): who they are in rendimiento, and the GitLab, Bitbucket and Forgejo accounts linked to them,
// with which they sign in as themselves (the same roles and the same Ruta). Since encargo 113 also an account at the organization's
// OpenID Connect provider or LDAP directory.
import { useState } from "react";
import { forjasApi, ssoApi, type FactorStep, type Identity, type SSOFactor } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { t } from "../i18n";
import { forjaSello } from "../forja";
import { useConexion } from "../conexion";
import { apagado } from "../components/conexion-aviso";
import { EsqCosa } from "../components/esqueleto";
import { CodigosDeRecuperacion, PasoFactor } from "../components/segundoFactor";

/** One's authenticator app at a directory: new recovery codes, or removing it for a new phone, each with a code of it. */
function SuFactor({ f, onChange }: { f: SSOFactor; onChange: () => void }) {
  const conexion = useConexion();
  const [que, setQue] = useState<"codigos" | "quitar">();
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [codigos, setCodigos] = useState<string[]>();
  if (codigos) return <CodigosDeRecuperacion codes={codigos} boton={t("Done")} onContinue={() => { setCodigos(undefined); onChange(); }} />;
  return (
    <li className="stack" style={{ gap: 8 }}>
      <span><span className="factor-estado">{t("on")}</span> {t("Authenticator app at {name}, since {date}. {n} recovery codes left.", { name: f.name, date: new Date(f.createdAt).toLocaleDateString(), n: f.recoveryLeft })}</span>
      {!que ? (
        <div className="row">
          <button className="small" {...apagado(conexion, busy)} onClick={() => setQue("codigos")}>{t("Make new recovery codes")}</button>
          <button className="small" {...apagado(conexion, busy)} onClick={() => setQue("quitar")}>{t("Change phone")}</button>
        </div>
      ) : (
        <form className="stack card" onSubmit={(e) => {
          e.preventDefault();
          setBusy(true); setErr(undefined);
          const hecho = (ok: () => void) => () => { setBusy(false); setCode(""); setQue(undefined); ok(); };
          const fallo = (e: unknown) => { setBusy(false); setCode(""); setErr(e); };
          if (que === "codigos") ssoApi.newRecoveryCodes(f.connectionId, code.trim()).then((r) => { hecho(() => setCodigos(r.recoveryCodes))(); }, fallo);
          else ssoApi.removeMyFactor(f.connectionId, code.trim()).then(hecho(onChange), fallo);
        }}>
          <p className="small" style={{ margin: 0 }}>{que === "codigos"
            ? t("Type a code of your app. The new codes replace the old ones, which stop working.")
            : t("Type a code of your app. Your app is removed here, and the next time you sign in with {name} you set up the new phone.", { name: f.name })}</p>
          <label className="field"><span>{t("Code")}</span><input className="factor-codigo" value={code} autoFocus inputMode="numeric" autoComplete="one-time-code" maxLength={7} placeholder="000000" onChange={(e) => setCode(e.target.value)} /></label>
          <ErrorBox error={err} />
          <div className="row">
            <button className="primary" type="submit" {...apagado(conexion, busy || !/^\d{6}$/.test(code.replace(/\s/g, "")))}>{que === "codigos" ? t("Make new recovery codes") : t("Remove my app")}</button>
            <button type="button" onClick={() => { setQue(undefined); setCode(""); setErr(undefined); }}>{t("Cancel")}</button>
          </div>
        </form>
      )}
    </li>
  );
}

/** The Your accounts page, from the account menu. */
export function Cuentas() {
  const conexion = useConexion();
  const { data, error, setData, reload } = usePoll(() => forjasApi.identities(), [], 0);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [directorio, setDirectorio] = useState<{ id: number; name: string }>();
  const [usuario, setUsuario] = useState("");
  const [clave, setClave] = useState("");
  const [paso, setPaso] = useState<FactorStep | null>(null);
  const factores = usePoll(() => ssoApi.myFactors(), [], 0);
  if (error) return <><ErrorBox error={error} /><button onClick={reload}>{t("Try again")}</button></>;
  if (!data) return <EsqCosa />;
  const recargar = () => forjasApi.identities().then((d) => { setBusy(false); setData(d); setDirectorio(undefined); setPaso(null); setUsuario(""); setClave(""); factores.reload(); }, (e) => { setBusy(false); setErr(e); });
  // An OIDC provider let them link without a second factor, and the connection wants one (encargo 113).
  const sinFactor = (data.sso ?? []).find((c) => String(c.id) === new URLSearchParams(location.search).get("sin-factor"));
  const link = (id: number, forja: "gitlab" | "bitbucket" | "forgejo") => {
    setBusy(true); setErr(undefined);
    forjasApi.link(id, forja).then((r) => { location.href = r.authorizeUrl; }, (e) => { setBusy(false); setErr(e); });
  };
  const linkOIDC = (id: number) => {
    setBusy(true); setErr(undefined);
    ssoApi.linkOIDC(id).then((r) => { location.href = r.authorizeUrl; }, (e) => { setBusy(false); setErr(e); });
  };
  const unlink = (i: Identity) => {
    if (!confirm(t("Unlink {user} at {host}? Signing in with it will no longer be you.", { user: i.username, host: i.baseUrl }))) return;
    setBusy(true); setErr(undefined);
    forjasApi.unlink(i).then(() => forjasApi.identities()).then((d) => { setBusy(false); setData(d); }, (e) => { setBusy(false); setErr(e); });
  };
  return (
    <>
      <CabeceraAcceso lugar="accounts" title={t("Your accounts")}>
        <p className="sub" data-listo="">{t("You are {login} in rendimiento. Link your account on a GitLab, a Bitbucket or a Forgejo connected here, or at your organization's sign-in provider, and signing in with it is signing in as you: the same roles and the same Ruta.", { login: data.login })}</p>
      </CabeceraAcceso>
      <nav className="acceso-saltos" aria-label={t("Your accounts")}>
        <a href="#linked">{t("Linked accounts")}</a>
        <a href="#factor">{t("Second factor")}</a>
      </nav>
      <ErrorBox error={err} />
      {sinFactor && <p className="error" role="alert">{t("{name} let you in without a second factor, and this installation requires one. Set one up in your account there and try again, or ask whoever runs {name} for help.", { name: sinFactor.name })}</p>}
      <section className="card stack acceso-cuentas" id="linked" tabIndex={-1}>
        <h2 style={{ margin: 0 }}>{t("Linked accounts")}</h2>
        {data.identities.length === 0 ? <p className="small muted" style={{ margin: 0 }}>{t("None yet.")}</p> : (
          <ul className="cuentas-ligadas">
            {data.identities.map((i) => (
              <li key={`${i.forja}-${i.baseUrl}-${i.externalId}`}>
                <span className={`forja-sello ${i.forja}`} aria-hidden="true">{forjaSello(i.forja)}</span>
                <b>@{i.username}</b> <span className="small muted mono">{i.baseUrl}</span>
                <button className="small" {...apagado(conexion, busy)} onClick={() => unlink(i)}>{t("Unlink")}</button>
              </li>
            ))}
          </ul>
        )}
        {data.gitlab.length > 0 || (data.bitbucket ?? []).length > 0 || (data.forgejo ?? []).length > 0 ? (
          <div className="row">
            {data.gitlab.map((g) => (
              <button key={`gitlab-${g.id}`} {...apagado(conexion, busy)} onClick={() => link(g.id, "gitlab")}>{t("Link my account on {host}", { host: g.host })}</button>
            ))}
            {(data.bitbucket ?? []).map((b) => (
              <button key={`bitbucket-${b.id}`} {...apagado(conexion, busy)} onClick={() => link(b.id, "bitbucket")}>{t("Link my Bitbucket account (workspace {workspace})", { workspace: b.host })}</button>
            ))}
            {(data.forgejo ?? []).map((f) => (
              <button key={`forgejo-${f.id}`} {...apagado(conexion, busy)} onClick={() => link(f.id, "forgejo")}>{t("Link my account on {host}", { host: f.host })}</button>
            ))}
          </div>
        ) : <p className="small muted" style={{ margin: 0 }}>{t("No GitLab, Bitbucket or Forgejo is connected here yet: an operator connects one on the Environment page.")}</p>}
        {(data.sso ?? []).length > 0 && (
          <div className="row">
            {(data.sso ?? []).map((c) => c.kind === "oidc"
              ? <button key={`oidc-${c.id}`} {...apagado(conexion, busy)} onClick={() => linkOIDC(c.id)}>{t("Link my account at {name}", { name: c.name })}</button>
              : <button key={`ldap-${c.id}`} {...apagado(conexion, busy)} onClick={() => setDirectorio(c)}>{t("Link my account at {name}", { name: c.name })}</button>)}
          </div>
        )}
        {directorio && paso && (
          <div className="card"><PasoFactor id={directorio.id} paso={paso} name={directorio.name} onDone={() => { setBusy(true); void recargar(); }} onRestart={() => setPaso(null)} /></div>
        )}
        {directorio && !paso && (
          <form className="stack card" onSubmit={(e) => {
            e.preventDefault();
            setBusy(true); setErr(undefined);
            ssoApi.linkLDAP(directorio.id, usuario.trim(), clave).then(
              (r) => { setClave(""); if (r && "step" in r) { setBusy(false); setPaso(r); } else void recargar(); },
              (e) => { setBusy(false); setClave(""); setErr(e); });
          }}>
            <strong>{t("Your account at {name}", { name: directorio.name })}</strong>
            <label className="field"><span>{t("Username")}</span><input value={usuario} autoFocus autoComplete="username" onChange={(e) => setUsuario(e.target.value)} /></label>
            <label className="field"><span>{t("Password")}</span><input type="password" value={clave} autoComplete="current-password" onChange={(e) => setClave(e.target.value)} /></label>
            <p className="small muted" style={{ margin: 0 }}>{t("Your password goes to the directory to check it, and rendimiento does not keep it.")}</p>
            <div className="row">
              <button className="primary" type="submit" {...apagado(conexion, busy || !usuario.trim() || !clave)}>{t("Link")}</button>
              <button type="button" onClick={() => { setDirectorio(undefined); setClave(""); }}>{t("Cancel")}</button>
            </div>
          </form>
        )}
      </section>
      <section className="card stack acceso-cuentas" id="factor" tabIndex={-1}>
        <h2 style={{ margin: 0 }}>{t("Second factor")}</h2>
        <p className="small muted" style={{ margin: 0 }}>{t("When you sign in with a forja or an OpenID Connect provider, the second factor is asked there, on its own page. When you sign in with a directory that asks for one, rendimiento asks for your authenticator app's code.")}</p>
        <ErrorBox error={factores.error} />
        {!!factores.error && <button onClick={factores.reload}>{t("Try again")}</button>}
        {factores.data && (factores.data.length === 0
          ? <p className="small muted" style={{ margin: 0 }}>{t("You have not set up an authenticator app here.")}</p>
          : <ul className="cuentas-factores">{factores.data.map((f) => <SuFactor key={f.connectionId} f={f} onChange={factores.reload} />)}</ul>)}
      </section>
    </>
  );
}
