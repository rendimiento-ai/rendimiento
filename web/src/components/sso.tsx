// The organization's sign-in connections, on Members (encargo 113): an OpenID Connect provider (a Keycloak, an Authentik)
// or an LDAP directory people sign in with when they have no account on a forja. Their groups give the role in the
// organization. The platform's administrators connect and change them; the organization's administrators see and test
// them. A secret (the client's, or the service account's password) is sent once and never shown again.
import { useState } from "react";
import { ssoApi, type GroupRole, type LDAPSettings, type MemberRole, type OIDCSettings, type SecondFactor, type SSOConnection, type SSOKind, type SSORequest } from "../api";
import { forjaSello } from "../forja";
import { t } from "../i18n";
import { memberRoleLabel } from "./cuenta";
import { EsqRenglones } from "./esqueleto";
import { ErrorBox, usePoll } from "./ui";

const roles: MemberRole[] = ["guest", "collaborator", "admin"];

export function ConexionesDeEntrada() {
  const { data, error, reload } = usePoll(() => ssoApi.list(), [], 0);
  const [editando, setEditando] = useState<SSOConnection | SSOKind>();
  const [probadas, setProbadas] = useState<Record<number, { ok: boolean; error?: string } | "probando">>({});
  const [err, setErr] = useState<unknown>();
  const probar = (id: number) => {
    setProbadas((p) => ({ ...p, [id]: "probando" }));
    ssoApi.probar(id).then((r) => setProbadas((p) => ({ ...p, [id]: r })), (e) => { setProbadas((p) => ({ ...p, [id]: { ok: false, error: e instanceof Error ? e.message : String(e) } })); });
  };
  const quitar = (c: SSOConnection) => {
    if (!confirm(t("Remove {name}? Nobody signs in with it any more; the roles its groups gave go too.", { name: c.name }))) return;
    setErr(undefined);
    ssoApi.remove(c.id).then(reload, setErr);
  };
  return (
    <section id="entrar-sin-forja" style={{ marginTop: 28 }}>
      <h2>{t("Signing in without a forja")}</h2>
      <p className="sub">{t("People without an account on a forja sign in with your OpenID Connect provider (Keycloak, Authentik) or your LDAP directory. They come in as name@domain, and their groups give their role here, besides the invitations above.")}</p>
      <ErrorBox error={error ?? err} />
      {!data && !error && <EsqRenglones n={2} />}
      {data && !data.ready && <p className="small muted">{t("This installation cannot keep the connections' secrets yet, so none can be added.")}</p>}
      {data && (
        <div className="card stack">
          {data.connections.length === 0 ? <p className="small muted" style={{ margin: 0 }}>{t("None yet.")}</p> : (
            <ul className="sso-conexiones">
              {data.connections.map((c) => {
                const p = probadas[c.id];
                return (
                  <li key={c.id}>
                    <span className={`forja-sello ${c.kind}`} aria-hidden="true">{forjaSello(c.kind)}</span>
                    <div className="stack" style={{ gap: 4, minWidth: 0, flex: 1 }}>
                      <strong>{c.name}</strong>
                      <span className="small muted mono">{c.address}</span>
                      <span className="small">{t("People come in as name@{domain}.", { domain: c.domain })}</span>
                      {c.groupRoles.length > 0 && (
                        <span className="small">{c.groupRoles.map((g) => t("{group}: {role}", { group: g.group, role: t(memberRoleLabel[g.role]).toLowerCase() })).join(" · ")}</span>
                      )}
                      <span className="small"><span className={`factor-estado${segundoFactor(c) ? "" : " no"}`}>{t("second factor")}</span> {segundoFactorDe(c)}</span>
                      {p && p !== "probando" && <span className={`small${p.ok ? "" : " error"}`} role="status">{p.ok ? t("It answers.") : p.error}</span>}
                      <div className="row" style={{ gap: 6 }}>
                        <button className="small" disabled={p === "probando"} onClick={() => probar(c.id)}>{p === "probando" ? t("Testing…") : t("Test")}</button>
                        {data.canEdit && <button className="small" onClick={() => setEditando(c)}>{t("Change")}</button>}
                        {data.canEdit && <button className="small" onClick={() => quitar(c)}>{t("Remove")}</button>}
                      </div>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
          {editando ? (
            <Formulario conexion={typeof editando === "string" ? undefined : editando} kind={typeof editando === "string" ? editando : editando.kind}
              redirectUri={data.redirectUri} onDone={() => { setEditando(undefined); reload(); }} onCancel={() => setEditando(undefined)} />
          ) : data.canEdit ? (
            <div className="row" style={{ gap: 6 }}>
              <button disabled={!data.ready} onClick={() => setEditando("oidc")}>{t("Connect an OpenID Connect provider")}</button>
              <button disabled={!data.ready} onClick={() => setEditando("ldap")}>{t("Connect an LDAP directory")}</button>
            </div>
          ) : <p className="small muted" style={{ margin: 0 }}>{t("Only the platform's administrators connect sign-in providers.")}</p>}
        </div>
      )}
    </section>
  );
}

/** Whether a connection asks for a second factor, and how, in words. */
const segundoFactor = (c: SSOConnection) => (c.kind === "oidc" ? !!c.config.requireMfa : !!c.config.secondFactor);
function segundoFactorDe(c: SSOConnection): string {
  if (c.kind === "oidc") return c.config.requireMfa ? t("required: {name} must have asked for it", { name: c.name }) : t("not required here; {name} may ask for it", { name: c.name });
  if (c.config.secondFactor === "all") return t("an authenticator app's code, to everyone");
  if (c.config.secondFactor === "admins") return t("an authenticator app's code, to administrators");
  return t("the password alone");
}

/** On a member's page, for the organization's administrators: their authenticator apps, and removing one (a lost phone). */
export function FactorDeLaPersona({ login }: { login: string }) {
  const { data, reload } = usePoll(() => ssoApi.factors(), [], 0);
  const [err, setErr] = useState<unknown>();
  const suyos = (data ?? []).filter((f) => f.login.toLowerCase() === login.toLowerCase());
  if (suyos.length === 0) return null;
  return (
    <div className="stack" style={{ gap: 6 }}>
      <h3 className="ld-h3">{t("Second factor")}</h3>
      {suyos.map((f) => (
        <div key={f.connectionId} className="stack" style={{ gap: 6 }}>
          <span className="small"><span className="factor-estado">{t("on")}</span> {t("Authenticator app at {name}, since {date}. {n} recovery codes left.", { name: f.name, date: new Date(f.createdAt).toLocaleDateString(), n: f.recoveryLeft })}</span>
          <div><button className="small" onClick={() => {
            if (!confirm(t("Remove the second factor of {login}? The next time they sign in with {name} they set up a new one.", { login, name: f.name }))) return;
            setErr(undefined);
            ssoApi.removeFactor(f.connectionId, login).then(reload, setErr);
          }}>{t("Remove their second factor")}</button></div>
        </div>
      ))}
      <span className="small muted">{t("For someone who lost their phone. It is recorded in the log.")}</span>
      <ErrorBox error={err} />
    </div>
  );
}

/** The form to connect or change a provider or a directory. */
function Formulario({ conexion, kind, redirectUri, onDone, onCancel }: { conexion?: SSOConnection; kind: SSOKind; redirectUri: string; onDone: () => void; onCancel: () => void }) {
  const cfg = conexion?.config;
  const [name, setName] = useState(conexion?.name ?? "");
  const [domain, setDomain] = useState(conexion?.domain ?? "");
  const [secret, setSecret] = useState("");
  const [grupos, setGrupos] = useState<GroupRole[]>(conexion?.groupRoles ?? []);
  // A new connection asks for a second factor; one being changed keeps what it had.
  const [oidc, setOIDC] = useState<OIDCSettings>({ issuer: cfg?.issuer ?? "", clientId: cfg?.clientId ?? "", scopes: cfg?.scopes, groupsClaim: cfg?.groupsClaim, usernameClaim: cfg?.usernameClaim,
    requireMfa: conexion ? cfg?.requireMfa : true, mfaAcr: cfg?.mfaAcr });
  const [ldap, setLDAP] = useState<LDAPSettings>({ url: cfg?.url ?? "", startTls: cfg?.startTls, caCert: cfg?.caCert, bindDn: cfg?.bindDn, baseDn: cfg?.baseDn ?? "",
    userFilter: cfg?.userFilter, usernameAttr: cfg?.usernameAttr, nameAttr: cfg?.nameAttr, emailAttr: cfg?.emailAttr,
    groupBaseDn: cfg?.groupBaseDn, groupFilter: cfg?.groupFilter, groupNameAttr: cfg?.groupNameAttr, secondFactor: conexion ? cfg?.secondFactor ?? "" : "all" });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const campo = (label: string, value: string | undefined, set: (v: string) => void, placeholder?: string) => (
    <label className="field"><span>{label}</span><input value={value ?? ""} placeholder={placeholder} onChange={(e) => set(e.target.value)} /></label>
  );
  const enviar = () => {
    const req: SSORequest = { kind, name: name.trim(), domain: domain.trim(), secret: secret.trim() || undefined,
      groupRoles: grupos.map((g) => ({ group: g.group.trim(), role: g.role })).filter((g) => g.group),
      ...(kind === "oidc" ? { oidc } : { ldap }) };
    setBusy(true); setErr(undefined);
    (conexion ? ssoApi.update(conexion.id, req) : ssoApi.add(req)).then(() => { setBusy(false); onDone(); }, (e) => { setBusy(false); setErr(e); });
  };
  return (
    <form className="stack" onSubmit={(e) => { e.preventDefault(); enviar(); }}>
      <strong>{kind === "oidc" ? t("An OpenID Connect provider") : t("An LDAP directory")}</strong>
      <div className="form-grid">
        {campo(t("Name on the sign-in button"), name, setName, kind === "oidc" ? "Keycloak" : t("Office directory"))}
        {campo(t("Domain of the names (name@domain)"), domain, setDomain, kind === "oidc" ? "sso.example.lan" : "ldap.example.lan")}
      </div>
      {kind === "oidc" ? (
        <>
          <p className="small" style={{ margin: 0 }}>{t("Register this redirect address at the provider:")} <span className="mono">{redirectUri}</span></p>
          <div className="form-grid">
            {campo(t("Issuer"), oidc.issuer, (v) => setOIDC({ ...oidc, issuer: v }), "https://sso.example.lan/realms/casa")}
            {campo(t("Client ID"), oidc.clientId, (v) => setOIDC({ ...oidc, clientId: v }), "rendimiento")}
            {campo(t("Claim with the groups (groups when empty)"), oidc.groupsClaim, (v) => setOIDC({ ...oidc, groupsClaim: v || undefined }), "groups")}
            {campo(t("Claim with the username (preferred_username when empty)"), oidc.usernameClaim, (v) => setOIDC({ ...oidc, usernameClaim: v || undefined }), "preferred_username")}
            {campo(t("Other scopes, separated by spaces"), (oidc.scopes ?? []).join(" "), (v) => setOIDC({ ...oidc, scopes: v.split(/\s+/).filter(Boolean) }), "groups")}
          </div>
          <div className="card stack factor-ajuste">
            <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={!!oidc.requireMfa} onChange={(e) => setOIDC({ ...oidc, requireMfa: e.target.checked || undefined })} /><b>{t("Require that the provider asked for a second factor")}</b></label>
            <span className="small muted">{t("rendimiento lets nobody in whose token does not say they used a second factor (amr with otp, mfa, hwk or webauthn, or the acr you write). In Keycloak, make OTP or WebAuthn required in the realm's sign-in flow.")}</span>
            {campo(t("acr level that counts as a second factor (optional)"), oidc.mfaAcr, (v) => setOIDC({ ...oidc, mfaAcr: v || undefined }), "gold")}
          </div>
        </>
      ) : (
        <>
          <div className="form-grid">
            {campo(t("Address"), ldap.url, (v) => setLDAP({ ...ldap, url: v }), "ldaps://ldap.example.lan")}
            {campo(t("Where people are (base DN)"), ldap.baseDn, (v) => setLDAP({ ...ldap, baseDn: v }), "ou=people,dc=example,dc=lan")}
            {campo(t("Service account (bind DN)"), ldap.bindDn, (v) => setLDAP({ ...ldap, bindDn: v || undefined }), "cn=rendimiento,dc=example,dc=lan")}
            {campo(t("Filter that finds the person ({user} is what they type)"), ldap.userFilter, (v) => setLDAP({ ...ldap, userFilter: v || undefined }), "(uid={user})")}
            {campo(t("Attribute with the username"), ldap.usernameAttr, (v) => setLDAP({ ...ldap, usernameAttr: v || undefined }), "uid")}
            {campo(t("Where groups are (empty: the person's memberOf)"), ldap.groupBaseDn, (v) => setLDAP({ ...ldap, groupBaseDn: v || undefined }), "ou=groups,dc=example,dc=lan")}
            {campo(t("Filter that finds their groups ({dn} is the person)"), ldap.groupFilter, (v) => setLDAP({ ...ldap, groupFilter: v || undefined }), "(member={dn})")}
          </div>
          <div className="card stack factor-ajuste">
            <label className="field"><span><b>{t("Ask for an authenticator app's code (second factor)")}</b></span>
              <select value={ldap.secondFactor ?? ""} onChange={(e) => setLDAP({ ...ldap, secondFactor: e.target.value as SecondFactor })}>
                <option value="all">{t("To everyone (recommended)")}</option>
                <option value="admins">{t("Only to administrators")}</option>
                <option value="">{t("To nobody: the password alone")}</option>
              </select>
            </label>
            <span className="small muted">{t("After the password, rendimiento asks for the six-digit code of an app (TOTP). The first time, the person sets it up with a QR code and gets ten recovery codes. Each person's key is kept like the other secrets.")}</span>
          </div>
          <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={!!ldap.startTls} onChange={(e) => setLDAP({ ...ldap, startTls: e.target.checked || undefined })} />{t("Use StartTLS on ldap://")}</label>
          <label className="field"><span>{t("The directory's CA certificate (PEM), when it is not a public one")}</span>
            <textarea rows={3} className="mono" value={ldap.caCert ?? ""} onChange={(e) => setLDAP({ ...ldap, caCert: e.target.value || undefined })} />
          </label>
        </>
      )}
      <label className="field"><span>{kind === "oidc" ? t("Client secret") : t("Service account password")}</span>
        <input type="password" autoComplete="new-password" value={secret} onChange={(e) => setSecret(e.target.value)}
          placeholder={conexion?.hasSecret ? t("Kept; leave empty to keep it") : ""} />
      </label>
      <div className="sso-grupos">
        <span className="small">{t("Groups and the role each gives")}</span>
        {grupos.map((g, i) => (
          <div key={i} className="row">
            <input value={g.group} aria-label={t("Group")} placeholder={kind === "oidc" ? "casa-admins" : "desarrollo"}
              onChange={(e) => setGrupos(grupos.map((x, j) => (j === i ? { ...x, group: e.target.value } : x)))} />
            <select value={g.role} aria-label={t("Role")} onChange={(e) => setGrupos(grupos.map((x, j) => (j === i ? { ...x, role: e.target.value as MemberRole } : x)))}>
              {roles.map((r) => <option key={r} value={r}>{t(memberRoleLabel[r])}</option>)}
            </select>
            <button type="button" className="small" onClick={() => setGrupos(grupos.filter((_, j) => j !== i))}>{t("Remove")}</button>
          </div>
        ))}
        <div><button type="button" className="small" onClick={() => setGrupos([...grupos, { group: "", role: "guest" }])}>{t("Add a group")}</button></div>
        <span className="small muted">{t("Someone in none of these groups and not invited gets no access.")}</span>
      </div>
      <ErrorBox error={err} />
      <div className="row">
        <button className="primary" type="submit" disabled={busy}>{conexion ? t("Save") : t("Connect")}</button>
        <button type="button" onClick={onCancel}>{t("Cancel")}</button>
      </div>
    </form>
  );
}
