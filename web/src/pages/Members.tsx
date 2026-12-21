import { useEffect, useState } from "react";
import { Senales } from "../components/senales";
import { Link, useSearchParams } from "react-router-dom";
import { api, forjasApi, session, timeAgo, type Member, type MemberRole, type Org } from "../api";
import { forjasDeEntrada, loginEn, nombreDeEntrada, type ForjaDeEntrada } from "../forja";
import { ErrorBox, usePoll } from "../components/ui";
import { EsqRenglones, Esqueleto, Hueso } from "../components/esqueleto";
import { t } from "../i18n";
import { memberRoleLabel } from "../components/cuenta";
import { ConexionesDeEntrada, FactorDeLaPersona } from "../components/sso";
import { Accesos24, useTraer } from "../cotija/Accesos24";
import { Pliegue24, Teja24 } from "../cotija/Entorno24";
import { G24, Renglon24, Segmentos24 } from "../cotija/Piezas24";
import { Hoja24 } from "../cotija/Plaza24";
import { MarcoAzulejo } from "../cotija/Servicios24";

// The shell shows these too: they live in components/cuenta, apart from this page.
export { memberRoleLabel, OrgSwitch } from "../components/cuenta";

const roleHelp: Record<MemberRole, string> = {
  guest: "sees everything: apps, runs, logs, the Universe and the Ruta",
  collaborator: "also runs CI, writes the Ruta and asks agents for things",
  admin: "also deploys, rolls back, and manages secrets, keys, add-ons and people",
};

// What each role may do, from the least; a role may do its line and every line above it.
const permisos: { min: MemberRole; text: string }[] = [
  { min: "guest", text: "See apps, runs, logs, the Universe and the Ruta" },
  { min: "collaborator", text: "Build and start runs" },
  { min: "collaborator", text: "Write in the Ruta and ask agents for encargos" },
  { min: "admin", text: "Deploy and roll back to an earlier release" },
  { min: "admin", text: "Manage secrets, keys and add-ons" },
  { min: "admin", text: "Add and remove people" },
];
const nivel: Record<MemberRole, number> = { guest: 0, collaborator: 1, admin: 2 };
const colores = ["var(--grana)", "var(--anil)", "var(--nopal)", "var(--rosa)", "var(--cempasuchil)", "var(--teja)"];
const colorDe = (login: string) => colores[[...login].reduce((n, c) => n + c.charCodeAt(0), 0) % colores.length];

/** A person's initial in a colored circle. */
function Inicial({ login, size = 34 }: { login: string; size?: number }) {
  return <span className="miembro-inicial" style={{ width: size, height: size, fontSize: size * 0.42, background: colorDe(login) }} aria-hidden="true">{login[0]?.toUpperCase()}</span>;
}

/**
 * The people in the organization, by role, on the left; on the right the one chosen, with their role and what it
 * lets them do. An administrator adds someone by their account on a connected forja (they can sign in from then on), changes a
 * role, or removes them; there is always at least one administrator.
 */
export function Members({ me, role, org }: { me: string; role: MemberRole; org?: Org }) {
  const { data, error, reload } = usePoll(api.members, [], 0);
  const [params, setParams] = useSearchParams();
  const [err, setErr] = useState<unknown>();
  const admin = role === "admin";
  const act = (p: Promise<unknown>) => { setErr(undefined); p.then(reload, setErr); };
  const agregando = admin && params.has("agregar");
  const persona = params.get("persona");
  // Only the unfiltered list may default to a different account.
  const elegido = agregando ? undefined : persona !== null
    ? data?.find((m) => m.login === persona)
    : data?.find((m) => m.login.toLowerCase() === me.toLowerCase()) ?? data?.[0];
  const [panel, traer] = useTraer();
  const yo = (login: string) => login.toLowerCase() === me.toLowerCase();
  return (
    <Accesos24 parte="miembros" linea={<p>{t("People who can sign in here, and what each may do. You are {role}.", { role: t(memberRoleLabel[role]).toLowerCase() })}</p>}>
      <MarcoAzulejo />
      <ErrorBox error={err ?? error} />
      {!!error && <button className="pildora" onClick={reload}>{t("Try again")}</button>}
      <div className="equipo-accesos24 acceso-miembros">
        <div>
          <Hoja24 sobre={org?.name ?? t("Organization")} titulo={data ? t("Team · {n}", { n: data.length }) : t("The team")}>
            {!data && !error && <EsqRenglones n={5} />}
            <div className="personas-accesos24">
              {(["admin", "collaborator", "guest"] as MemberRole[]).flatMap((r) => (data ?? []).filter((m) => m.role === r)).map((m) => (
                <button key={m.login} type="button" className="persona-accesos24" aria-current={elegido?.login === m.login} onClick={() => { setParams({ persona: m.login }, { replace: true }); traer(); }}>
                  <Inicial login={m.login} size={40} />
                  <span><strong>@{m.login}{yo(m.login) && <> · {t("you")}</>}</strong><small>{t(memberRoleLabel[m.role])}</small></span>
                  <G24 de="entra" />
                </button>
              ))}
            </div>
            {admin && <div className="botones-plaza24"><button className="primary" onClick={() => { setParams({ agregar: "1" }, { replace: true }); traer(); }}>{t("Add someone")} <G24 de="plus" /></button></div>}
          </Hoja24>
          {admin && <DemoLinks org={org} />}
        </div>
        <div ref={panel} className="abre-accesos24">
          {data && !agregando && !elegido && (
            <div className="vacio-plaza24" role="status">
              {persona !== null ? t("This member is unavailable. Choose a person from the list.") : t("No members to show.")}
            </div>
          )}
          {agregando && <AddMember onDone={(login) => { reload(); setParams({ persona: login }, { replace: true }); }} onCancel={() => setParams({}, { replace: true })} />}
          {elegido && <Persona key={elegido.login + elegido.role} m={elegido} yo={yo(elegido.login)} admin={admin} act={act} onQuitada={() => setParams({}, { replace: true })} />}
          <section className="hoja-plaza24 plegada-plaza24 agentes-accesos24">
            <Renglon24 a="/accesos/permisos" icono={<Teja24 color="#a24a22" de="bot" />} titulo={t("And the agents?")} sub={t("See what each one may do, and what they ask for.")} />
          </section>
        </div>
      </div>
      <div className="mas-accesos24">
        {admin && <ConexionesDeEntrada />}
        <Orgs />
        {session.operator && <Senales />}
        {session.operator && (
          <section id="uso">
            <h2>{t("Use of the interface")}</h2>
            <p className="sub">{t("Which pages people open, how long they take to show their data and which buttons they use, as totals without names, to take clicks away.")}{" "}
              <Link to="/uso">{t("See the use, and its switch")}</Link></p>
          </section>
        )}
      </div>
    </Accesos24>
  );
}

/** One person: their role, another to compare, what it lets them do, and the change, which waits for its button. */
function Persona({ m, yo, admin, act, onQuitada }: { m: Member; yo: boolean; admin: boolean; act: (p: Promise<unknown>) => void; onQuitada: () => void }) {
  const [rol, setRol] = useState<MemberRole>(m.role);
  return (
    <Hoja24 sobre={t("added by {who} · {when}", { who: m.addedBy, when: timeAgo(m.createdAt) })} titulo={<>@{m.login}{yo && <small> ({t("you")})</small>}</>}>
      <div className="rol-accesos24"><Teja24 color="#0b7060" de="shield" /><span><small>{t("Role now")}</small><strong>{t(memberRoleLabel[m.role])}</strong></span></div>
      {admin && <p>{t("Compare the roles. The one of now stays until you confirm the change.")}</p>}
      <div className="elegir-accesos24">
        <Segmentos24 nombre={t("Role")} valor={rol} poner={setRol} opciones={(["guest", "collaborator", "admin"] as MemberRole[]).map((r) => ({ id: r, texto: t(memberRoleLabel[r]) }))} />
      </div>
      <p className="callado-plaza24">{t(memberRoleLabel[rol])}: {t(roleHelp[rol])}.</p>
      <h3>{rol === m.role ? t("What they can do") : t("What they could do as {role}", { role: t(memberRoleLabel[rol]).toLowerCase() })}</h3>
      <ul className="puede-accesos24">
        {permisos.map((p) => {
          const si = nivel[rol] >= nivel[p.min];
          return <li key={p.text} className={si ? "si" : "no"}><span>{t(p.text)}</span><b><span aria-hidden="true">{si ? "✓ " : "— "}</span>{si ? t("Yes") : t("No")}</b></li>;
        })}
      </ul>
      {admin && <FactorDeLaPersona login={m.login} />}
      {admin && (
        <div className="botones-plaza24">
          <button className="primary" disabled={rol === m.role} onClick={() => act(api.setMember(m.login, rol))}>{rol === m.role ? t("Change the role") : t("Make them {role}", { role: t(memberRoleLabel[rol]).toLowerCase() })}</button>
          <button className="enlace-plaza24" onClick={() => confirm(t("Remove {login}? They lose access at once.", { login: m.login })) && act(api.removeMember(m.login).then(onQuitada))}>
            {t("Remove @{login}", { login: m.login })}
          </button>
        </div>
      )}
    </Hoja24>
  );
}

/**
 * Demo links: a secret address for someone without GitHub here (a reviewer, an investor) to look around this
 * organization, read-only, until the link expires or is turned off. The address is shown once. The platform's own
 * organization has none, since its guests see the cluster: they are made in another one, such as a "Demo".
 */
function DemoLinks({ org }: { org?: Org }) {
  const platformOrg = org?.id === 1;
  const { data, error, reload } = usePoll(() => (platformOrg ? Promise.resolve([]) : api.demoLinks()), [org?.id], 0);
  const [note, setNote] = useState("");
  const [days, setDays] = useState(30);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [nueva, setNueva] = useState<string>();
  const [copiada, setCopiada] = useState(false);
  return (
    <Hoja24 sobre={t("Visits")} titulo={t("Demo links")}>
      <p>{t("A secret address that lets someone without GitHub here look around this organization, read-only: apps, runs, logs, encargos and the Ruta. They change nothing and never see the cluster or your other organizations.")}</p>
      {platformOrg ? (
        <p className="small muted">{t("The platform's own organization has no demo links, since its guests see the cluster. Create an organization for the demo below, switch to it, and make the link there.")}</p>
      ) : (
        <>
          <ErrorBox error={error ?? err} />
          {!data && !error && <EsqRenglones n={2} />}
          {nueva && (
            <div className="stack demo-nueva">
              <strong>{t("Here is the link. It is shown only this once:")}</strong>
              <div className="row" style={{ gap: 8 }}>
                <input readOnly value={nueva} onFocus={(e) => e.target.select()} aria-label={t("Demo link")} />
                <button onClick={() => navigator.clipboard?.writeText(nueva).then(() => setCopiada(true), () => setCopiada(false))}>{copiada ? t("Copied") : t("Copy")}</button>
              </div>
            </div>
          )}
          {(data ?? []).length > 0 && (
            <ul className="demo-ligas">
              {data!.map((d) => (
                <li key={d.id}>
                  <div style={{ minWidth: 0 }}>
                    <strong>{d.note || t("Demo link #{n}", { n: d.id })}</strong>
                    <div className="small muted">
                      {t("by {who} · expires {when}", { who: d.createdBy, when: new Date(d.expiresAt).toLocaleDateString() })}
                      {" · "}{d.uses === 0 ? t("not opened yet") : t("opened {n} times, last {when}", { n: d.uses, when: timeAgo(d.lastUsedAt!) })}
                    </div>
                  </div>
                  <button onClick={() => confirm(t("Turn off this demo link? Whoever opened it loses access at once.")) &&
                    api.deleteDemoLink(d.id).then(() => { setNueva(undefined); reload(); }, setErr)}>{t("Turn off")}</button>
                </li>
              ))}
            </ul>
          )}
          <Pliegue24 titulo={t("Make a demo link")}>
          <div className="form-grid">
            <label className="field"><span>{t("Who it is for (a note for you)")}</span>
              <input value={note} maxLength={120} onChange={(e) => setNote(e.target.value)} placeholder={t("e.g. Y Combinator reviewers")} />
            </label>
            <label className="field"><span>{t("Lasts")}</span>
              <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
                {[7, 30, 60, 90].map((n) => <option key={n} value={n}>{t("{n} days", { n })}</option>)}
              </select>
            </label>
          </div>
          <div><button className="primary" disabled={busy} onClick={() => {
            setBusy(true); setErr(undefined); setCopiada(false);
            api.createDemoLink(note.trim(), days).then((d) => { setBusy(false); setNote(""); setNueva(d.url); reload(); }, (e) => { setBusy(false); setErr(e); });
          }}>{t("Make the link")}</button></div>
          </Pliegue24>
        </>
      )}
    </Hoja24>
  );
}

/**
 * The form to add someone: the forja their account is on (only those connected here), their username there, and the role
 * to give them. It says the name they will come in as (ana, ana@gitlab.com, ana@bitbucket.org) and with which button.
 */
function AddMember({ onDone, onCancel }: { onDone: (login: string) => void; onCancel: () => void }) {
  const [forjas, setForjas] = useState<ForjaDeEntrada[]>();
  const [elegida, setElegida] = useState(0);
  const [user, setUser] = useState("");
  const [newRole, setNewRole] = useState<MemberRole>("guest");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  useEffect(() => { forjasApi.identities().then((ids) => setForjas(forjasDeEntrada(ids)), setErr); }, []);
  const f = forjas?.[elegida];
  const login = f ? loginEn(f, user) : "";
  return (
    <Hoja24 sobre={t("A new person")} titulo={t("Add someone")}>
      <div className="stack" style={{ gap: 6 }}>
        <span className="small">{t("Their account is on")}</span>
        {!forjas && !err ? (
          <Esqueleto><div className="row" style={{ gap: 6 }}>{[92, 84, 104].map((w) => <Hueso key={w} w={w} h={32} r={999} />)}</div></Esqueleto>
        ) : (
          <div className="row" role="radiogroup" aria-label={t("Their account is on")} style={{ gap: 6, flexWrap: "wrap" }}>
            {(forjas ?? []).map((x, i) => (
              <button key={`${x.forja}-${x.host}`} type="button" role="radio" aria-checked={i === elegida} className={`chip-btn${i === elegida ? " on" : ""}`} onClick={() => setElegida(i)}>
                {x.label}
              </button>
            ))}
          </div>
        )}
        <span className="small muted">{t("Only the forjas connected in Environment, and this organization's sign-in providers below, show.")}</span>
      </div>
      <label className="field"><span>{f ? t("{forja} username", { forja: nombreDeEntrada(f) }) : t("Username")}</span>
        <input value={user} autoFocus onChange={(e) => setUser(e.target.value.trim())} placeholder="marta" />
      </label>
      <div className="roles-accesos24" role="radiogroup" aria-label={t("Role")}>
        {(["guest", "collaborator", "admin"] as MemberRole[]).map((r) => (
          <button key={r} role="radio" aria-checked={newRole === r} className="rol-opcion24" onClick={() => setNewRole(r)}>
            <strong>{t(memberRoleLabel[r])}</strong>
            <span className="small muted">{t(roleHelp[r])}</span>
          </button>
        ))}
      </div>
      {f && login && (
        <p className="small" style={{ margin: 0 }}>{t("They will come in as {login}, with «Sign in with {forja}».", { login, forja: nombreDeEntrada(f) })}</p>
      )}
      <ErrorBox error={err} />
      <div className="botones-plaza24">
        <button className="primary" disabled={busy || !login} onClick={() => {
          setBusy(true); setErr(undefined);
          api.setMember(login, newRole).then(() => { setBusy(false); onDone(login); }, (e) => { setBusy(false); setErr(e); });
        }}>{t("Add")}</button>
        <button className="pildora" onClick={onCancel}>{t("Cancel")}</button>
      </div>
      <p className="small muted" style={{ margin: 0 }}>{t("Someone with accounts on several forjas links the others themselves, in «Your accounts»: they stay one person, with their roles and their Ruta.")}</p>
    </Hoja24>
  );
}

/**
 * The organizations the person belongs to; the platform's operators make
 * new ones (by invitation, for now), and become their first administrator.
 */
export function Orgs() {
  const { data, error, reload } = usePoll(api.orgs, [], 0);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const toSlug = (v: string) => v.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40);
  return (
    <section>
      <h2>{t("Organizations")}</h2>
      <p className="sub">{t("Each organization has its own apps, Ruta, encargos, agent keys and people. Switch between yours at the top.")}</p>
      <ErrorBox error={error ?? err} />
      {!data && !error && <EsqRenglones n={2} />}
      <ul className="small">
        {data?.map((o) => <li key={o.id}><strong>{o.name}</strong> <span className="muted">({o.slug}) · {t(memberRoleLabel[o.role ?? "guest"])}</span></li>)}
      </ul>
      {session.operator && (
        <div className="card stack">
          <div className="form-grid">
            <label className="field"><span>{t("Name")}</span>
              <input value={name} maxLength={80} onChange={(e) => { setName(e.target.value); setSlug(toSlug(e.target.value)); }} placeholder={t("e.g. Panadería Ana")} />
            </label>
            <label className="field"><span>{t("Address")}</span>
              <input value={slug} maxLength={40} onChange={(e) => setSlug(toSlug(e.target.value))} placeholder="panaderia-ana" />
            </label>
          </div>
          <div><button className="primary" disabled={busy || !name.trim() || slug.length < 2} onClick={() => {
            setBusy(true); setErr(undefined);
            api.createOrg(slug, name.trim()).then(() => { setBusy(false); setName(""); setSlug(""); reload(); }, (e) => { setBusy(false); setErr(e); });
          }}>{t("Create organization")}</button></div>
          <p className="small muted" style={{ margin: 0 }}>{t("You become its first administrator; switch to it at the top and add its people under Members.")}</p>
        </div>
      )}
      {session.operator && <GitHubOfOrgs key={data?.length} />}
    </section>
  );
}

/**
 * For the operators: which GitHub accounts each organization creates apps
 * from. The platform's own uses every account the GitHub App is installed
 * on; any other, only those given to it here, plus the App on its
 * administrator's own account, which they connect themselves (a GitHub
 * organization's account has no such proof: it is given here).
 */
function GitHubOfOrgs() {
  const { data, error, reload } = usePoll(api.orgInstallations, [], 0);
  const [pick, setPick] = useState<Record<number, number>>({});
  const [err, setErr] = useState<unknown>();
  if (error || !data || data.orgs.length === 0) return null; // no GitHub App yet, or no other organization
  const orgName = (id: number) => data.orgs.find((o) => o.id === id)?.name ?? `#${id}`;
  const act = (p: Promise<void>) => { setErr(undefined); p.then(reload, setErr); };
  return (
    <div className="card stack github-orgs" style={{ marginTop: 16 }}>
      <strong>{t("Which GitHub accounts each organization can use")}</strong>
      <ul className="small muted" style={{ margin: 0, paddingLeft: 18 }}>
        <li>{t("Your organization can create apps from every GitHub account where the GitHub App is installed.")}</li>
        <li>{t("Other organizations can use only the accounts you give them below.")}</li>
        <li>{t("Their administrators can also connect their own personal GitHub account themselves, in New app. A GitHub organization's account can only be given here.")}</li>
      </ul>
      <ErrorBox error={err} />
      {data.installations.length === 0 && <p className="small muted" style={{ margin: 0 }}>{t("The GitHub App is not installed on any account yet.")}</p>}
      <ul className="small" style={{ margin: 0, paddingLeft: 18 }}>
        {data.installations.map((i) => {
          const given = data.given.filter((g) => g.installation === i.id);
          const left = data.orgs.filter((o) => !given.some((g) => g.orgId === o.id));
          return (
            <li key={i.id} className="row" style={{ gap: 8, flexWrap: "wrap" }}>
              <strong className="mono">{i.account.login}</strong>
              {given.length === 0 && <span className="muted">{t("only your organization uses it")}</span>}
              {given.map((g) => (
                <span key={g.orgId} className="chip">
                  {orgName(g.orgId)}{" "}
                  <button type="button" className="small" aria-label={t("Take {account} away from {org}", { account: i.account.login, org: orgName(g.orgId) })}
                    onClick={() => act(api.takeInstallation(i.id, g.orgId))}>×</button>
                </span>
              ))}
              {left.length > 0 && (
                <>
                  <select aria-label={t("Give {account} to an organization", { account: i.account.login })} value={pick[i.id] ?? ""}
                    onChange={(e) => setPick({ ...pick, [i.id]: Number(e.target.value) })}>
                    <option value="">{t("Give to…")}</option>
                    {left.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
                  </select>
                  <button type="button" className="small" disabled={!pick[i.id]} onClick={() => { const org = pick[i.id]; setPick({ ...pick, [i.id]: 0 }); act(api.giveInstallation(i.id, org)); }}>{t("Give")}</button>
                </>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
