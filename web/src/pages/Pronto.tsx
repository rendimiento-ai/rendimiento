// /pronto: where someone who cannot sign in here is sent. Someone who signed in with an account that is no one's
// member lands here too (/pronto?sin-acceso, internal/api/server.go), with the account's name in a short cookie:
// the page says so and offers to sign in with another one, instead of an error. On the product site (rendimiento.ai,
// PRODUCT_SITE) it is «What's coming», what rendimiento is building; with CONTACT_EMAIL the site is by invitation and
// the page invites teams to write. On every other installation it only says whom to write to for access
// (PedirAcceso): the address in CONTACT_EMAIL, or whoever runs the installation when there is none.
import type { ReactNode } from "react";
import { Cielo, Guardapolvo, Techo } from "../components/ambiente";
import { Colibri } from "../components/ayudante";
import { Abeja, Anillo, Carta, Monarca } from "../components/bienvenida-dibujos";
import { t } from "../i18n";
import type { BookLinks } from "./Bienvenida";
import { BarraPublica, conMarca, correo, libroDe } from "./Sitio";

/** The account named by the short cookie the sign-in leaves, if it is still there. */
function cuentaSinAcceso(): string | undefined {
  const c = document.cookie.split("; ").find((p) => p.startsWith("sin_acceso="));
  if (!c) return undefined;
  try {
    return decodeURIComponent(c.slice("sin_acceso=".length)) || undefined;
  } catch {
    return undefined;
  }
}

/** The four questions the email to the team starts with. */
function cuerpoCorreo() {
  return [t("Hello,"), "", t("Who I am and my team:"), t("What I would like to deploy:"), t("The agents I would use:"), t("Here or on my own hardware?:"), ""];
}

/** The notice for someone who signed in without access: which account, and how to try another one. */
function SinAcceso() {
  const cuenta = cuentaSinAcceso();
  return (
    <div className="bv-sin-acceso" role="status">
      <span className="bv-sin-acceso-dibujo" aria-hidden="true"><Colibri size={48} /></span>
      <div>
        <p><b>{cuenta ? t("You signed in as {login}, but that account does not have access here yet.", { login: cuenta }) : t("The account you signed in with does not have access here yet.")}</b></p>
        <p className="muted">{t("No session was opened. If someone invited you, ask them to add that account.")}</p>
      </div>
      <div className="bv-sin-acceso-acciones">
        <a className="btn primary" href="/entrar">{t("Sign in with another account")}</a>
        <span className="small muted">{t("If it signs you in with the same account again, sign out of GitHub, GitLab or Bitbucket first.")}</span>
      </div>
    </div>
  );
}

/** «What's coming», on the product site: the groups of what is on its way, how to write (with a contact), and what to do meanwhile. */
export function Pronto({ book, contact }: { book: BookLinks; contact?: string }) {
  const sinAcceso = new URLSearchParams(location.search).has("sin-acceso");
  const libro = libroDe(book);
  const escribir = contact ? correo(contact, t("Access to rendimiento"), cuerpoCorreo()) : undefined;
  const grupos: { de: string; titulo: string; dibujo: ReactNode; cosas: [string, string][] }[] = [
    ...(contact ? [{ de: t("Access"), titulo: t("Plans to use it"), dibujo: <Carta size={34} />, cosas: [
      [t("Paid plans."), t("To use rendimiento without setting anything up, or to have it on your own cluster with our help.")],
      [t("Meanwhile, by invitation."), t("Write to us and we will let you know when there is room.")],
    ] as [string, string][] }] : []),
    { de: t("Security"), titulo: t("Security you can check"), dibujo: <Abeja />, cosas: [
      [t("Written policies."), t("What ships by itself and what asks one or two people; every release keeps the rule that let it out.")],
      [t("Signed provenance."), t("From the encargo to the release, and a cluster that only runs what the platform built.")],
      [t("Honeytokens."), t("Fake secrets that stop an agent as soon as it steps out of its reach.")],
      [t("A bitácora signed every day,"), t("and the threat model written in the book.")],
    ] },
    { de: t("Self-hosted"), titulo: t("Truly self-hosted"), dibujo: <Monarca size={34} />, cosas: [
      [t("Nothing external."), t("A mode that depends on nothing outside, and “What leaves here” with a Try button.")],
      [t("Which AI sees each app."), t("Apps whose data only a local model sees.")],
      [t("Everything at home."), t("Local secrets, backups that never leave home, and updating without internet.")],
      [t("Signing in your way."), t("OIDC or LDAP, and a Git of your own with Forgejo.")],
    ] },
    { de: t("Agents"), titulo: t("To work with agents"), dibujo: <Colibri size={34} />, cosas: [
      [t("Git only through rendimiento."), t("An access for agents that cannot touch the main branch.")],
      [t("Merge queue."), t("What was approved goes in in order, tested against what already went in.")],
      [t("Rule-based permissions."), t("Finer or broader, for people and agents, with the reason, and a simulator of “what can this key do?”.")],
    ] },
  ];
  return (
    <div className="bienv">
      <Cielo />
      <Techo />
      <BarraPublica nav={<><a href="/">{t("Home")}</a>{libro && <a href={libro}>{t("Book")}</a>}</>}>
        <a className="btn" href="/entrar">{t("Sign in")}</a>
      </BarraPublica>
      <main className="bienv-main bv-pronto">
        {sinAcceso && <SinAcceso />}
        <section className="bv-pronto-heroe" aria-labelledby="titulo">
          {contact && <span className="bv-antetitulo">{t("{host} · By invitation", { host: location.host })}</span>}
          <h1 id="titulo">{t("What's coming")}</h1>
          <p className="bv-lead">{contact
            ? t("For now, this installation of rendimiento is by invitation. This is what we are building. If your team wants to bring it in, write to us: we will gladly help.")
            : t("To use this installation of rendimiento, ask whoever runs it to add you. Meanwhile, this is what we are building.")}</p>
          <div className="bienv-acciones">
            {escribir && <a className="btn big primary" href={escribir}>{t("Write to us")}</a>}
            <a className={`btn big${escribir ? "" : " primary"}`} href="/#instalar">{t("Install it free")}</a>
            {!escribir && libro && <a className="btn big" href={libro}>{t("Read the book")}</a>}
          </div>
        </section>

        <section className="bienv-seccion" aria-labelledby="h-viene">
          <h2 id="h-viene">{t("On its way")}</h2>
          <p className="bv-intro">{conMarca(t("No dates yet. What already works today is on *the front page*."), (parte) => <a href="/">{parte}</a>)}</p>
          <div className="bv-grupos">
            {grupos.map((g, i) => (
              <div key={g.de} className="bv-grupo" style={{ ["--d" as string]: `${i * 120}ms` }}>
                <div className="bv-grupo-cabeza">
                  <span className="bv-grupo-dibujo" aria-hidden="true">{g.dibujo}</span>
                  <div><p className="bv-grupo-de">{g.de}</p><h3>{g.titulo}</h3></div>
                </div>
                <ul>
                  {g.cosas.map(([b, texto], j) => <li key={j}><span className="bv-seg-icono"><Anillo /></span><span><b>{b}</b> {texto}</span></li>)}
                </ul>
              </div>
            ))}
          </div>
        </section>

        {contact && escribir && (
          <section id="escribanos" className="bienv-seccion bv-escribanos" aria-labelledby="h-escr">
            <div>
              <h2 id="h-escr">{t("Does your team want to bring in rendimiento? Write to us")}</h2>
              <p>{t("We will be more than happy to help you get it going. A short email is enough, and it helps us to know:")}</p>
              <ul>
                <li>{t("Who you and your team are.")}</li>
                <li>{t("What you would like to deploy.")}</li>
                <li>{t("Which agents you would use.")}</li>
                <li>{t("Whether you want it here or on your own hardware.")}</li>
              </ul>
              <p className="bv-firma">{t("The rendimiento team")}</p>
            </div>
            <div className="bv-escribanos-tarjeta">
              <p className="small">{t("Write to")}</p>
              <p className="bv-correo-dir">{contact}</p>
              <a className="btn big primary" href={escribir}>{t("Write an email")}</a>
              <p className="small muted">{t("The button opens your email with those four questions already written.")}</p>
            </div>
          </section>
        )}

        <section className="bienv-seccion" aria-labelledby="h-mientras">
          <h2 id="h-mientras">{t("Meanwhile")}</h2>
          <div className="bv-mientras">
            <a href="/#instalar"><h3>{t("Install it free")}</h3><p className="muted">{t("rendimiento is open source. Put it on your own hardware today.")}</p></a>
            {libro && <a href={libro}><h3>{t("Read the book")}</h3><p className="muted">{t("How it works, from the first app to agents and security.")}</p></a>}
            <a href="/entrar"><h3>{t("Already have access?")}</h3><p className="muted">{t("Sign in with the account you were added with.")}</p></a>
          </div>
        </section>
      </main>
      <Guardapolvo />
    </div>
  );
}

/**
 * /pronto on every installation but the product site: whom to write to for access, and nothing else. Someone who
 * signed in without access also sees which account it was and can try another one.
 */
export function PedirAcceso({ contact }: { contact?: string }) {
  const sinAcceso = new URLSearchParams(location.search).has("sin-acceso");
  const cuenta = sinAcceso ? cuentaSinAcceso() : undefined;
  const escribir = contact && correo(contact, t("Access to rendimiento"), [
    t("Hello,"), "", t("I would like access to rendimiento at {host}.", { host: location.host }),
    ...(cuenta ? [t("My account: {login}", { login: cuenta })] : []), "",
  ]);
  return (
    <div className="bienv">
      <Cielo />
      <Techo />
      <BarraPublica />
      <main className="bienv-main bv-entrar">
        <section className="bv-entrar-tarjeta bv-pedir" aria-labelledby="titulo">
          <span className="bv-entrar-dibujo" aria-hidden="true"><Colibri size={56} /></span>
          <h1 id="titulo">{t("Ask for access")}</h1>
          {sinAcceso && <p className="bv-pedir-cuenta"><b>{cuenta
            ? t("You signed in as {login}, but that account does not have access here yet.", { login: cuenta })
            : t("The account you signed in with does not have access here yet.")}</b></p>}
          {escribir ? (
            <>
              <p className="muted">{t("To use rendimiento here, write to whoever runs this installation:")}</p>
              <p className="bv-correo-dir">{contact}</p>
              <div className="bv-entrar-formas"><a className="btn big primary" href={escribir}>{t("Write an email")}</a></div>
            </>
          ) : <p className="muted">{t("To use rendimiento here, ask whoever runs this installation to add you.")}</p>}
          <div className="bv-entrar-sin">
            <a className="btn" href="/entrar">{sinAcceso ? t("Sign in with another account") : t("Sign in")}</a>
            {sinAcceso && <span className="small muted">{t("If it signs you in with the same account again, sign out of GitHub, GitLab or Bitbucket first.")}</span>}
          </div>
        </section>
      </main>
      <Guardapolvo />
    </div>
  );
}
