// /entrar: the ways in, for people who already have access to this installation. On the product site (PRODUCT_SITE)
// by invitation (CONTACT_EMAIL), the welcome page's "Sign in" leads here and "Ask for access" to «What's coming»
// (Pronto.tsx); on any other installation, someone without access is told to ask whoever runs it, and with an
// address, pointed to the page that gives it (PedirAcceso). An LDAP directory's button comes back here with ?ldap=<id>,
// and the page asks for the username and password (encargo 113): they go to the server once and are never kept.
import { useState } from "react";
import { ssoApi, type FactorStep } from "../api";
import { Cielo, Guardapolvo, Techo } from "../components/ambiente";
import { Colibri } from "../components/ayudante";
import { PasoFactor } from "../components/segundoFactor";
import { t } from "../i18n";
import { entradas, type BookLinks, type SignInOption } from "./Bienvenida";
import { BarraPublica, conMarca, libroDe } from "./Sitio";

/** The username and password form of an LDAP directory, and its second factor when it asks for one. */
function ConDirectorio({ id, name }: { id: number; name: string }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [paso, setPaso] = useState<FactorStep | null>(null);
  if (paso) {
    return <div className="bv-entrar-ldap"><PasoFactor id={id} paso={paso} name={name}
      onDone={(d) => { location.href = d.to; }} onRestart={() => { setPaso(null); setBusy(false); }} /></div>;
  }
  return (
    <form className="stack bv-entrar-ldap" onSubmit={(e) => {
      e.preventDefault();
      setBusy(true); setErr("");
      ssoApi.ldapLogin(id, username.trim(), password).then(
        (r) => { setPassword(""); if ("step" in r) setPaso(r); else location.href = r.to; },
        (e: unknown) => { setBusy(false); setPassword(""); setErr(e instanceof Error ? e.message : String(e)); });
    }}>
      <h2>{t("Sign in with {name}", { name })}</h2>
      <label className="field"><span>{t("Username")}</span>
        <input value={username} autoFocus autoComplete="username" required onChange={(e) => setUsername(e.target.value)} />
      </label>
      <label className="field"><span>{t("Password")}</span>
        <input type="password" value={password} autoComplete="current-password" required onChange={(e) => setPassword(e.target.value)} />
      </label>
      {err && <p className="error" role="alert">{err}</p>}
      <div><button className="primary big" type="submit" disabled={busy || !username.trim() || !password}>{t("Sign in")}</button></div>
      <p className="small muted" style={{ margin: 0 }}>{t("Your password goes to the directory to check it, and rendimiento does not keep it.")}</p>
    </form>
  );
}

export function Entrar({ book, signIn = [], github, contact, productSite }: { book: BookLinks; signIn?: SignInOption[]; github?: boolean; contact?: string; productSite?: boolean }) {
  const formas = entradas(signIn, github);
  const params = new URLSearchParams(location.search);
  const ldap = signIn.find((g) => g.forja === "ldap" && String(g.id) === params.get("ldap"));
  // The provider let someone in without a second factor, and the connection wants one (encargo 113).
  const sinFactor = signIn.find((g) => g.forja === "oidc" && String(g.id) === params.get("sin-factor"));
  const libro = libroDe(book);
  return (
    <div className="bienv">
      <Cielo />
      <Techo />
      <BarraPublica nav={<><a href="/">{t("Home")}</a>{libro && <a href={libro}>{t("Book")}</a>}</>}>
        {productSite && contact && <a className="btn primary" href="/pronto">{t("Ask for access")}</a>}
      </BarraPublica>
      <main className="bienv-main bv-entrar">
        <section className="bv-entrar-tarjeta" aria-labelledby="titulo">
          <span className="bv-entrar-dibujo" aria-hidden="true"><Colibri size={56} /></span>
          <h1 id="titulo">{t("Sign in to rendimiento")}</h1>
          <p className="muted">{t("Only for people who already have access to this installation. Sign in with the account you were added with.")}</p>
          {sinFactor && <div className="bv-entrar-ldap stack" role="alert">
            <h2>{t("Your second factor is missing")}</h2>
            <p className="small">{t("{name} let you in without a second factor, and this installation requires one. Set one up in your account there and try again, or ask whoever runs {name} for help.", { name: sinFactor.host })}</p>
          </div>}
          {ldap && <ConDirectorio id={ldap.id} name={ldap.host} />}
          <div className="bv-entrar-formas">
            {formas.filter((f) => f.key !== `ldap-${ldap?.id}`).map((f, i) => <a key={f.key} className={`btn big${i === 0 && !ldap ? " primary" : ""}`} href={f.href}>{f.label}</a>)}
          </div>
          <div className="bv-entrar-sin">
            <h2>{t("Don't have access yet?")}</h2>
            {productSite ? (
              <>
                <p className="muted">{contact
                  ? t("This installation is by invitation for now. See what's coming and, if you are interested, write to us.")
                  : t("Ask whoever runs this installation to add you. Meanwhile, see what's coming.")}</p>
                <a className="btn" href="/pronto">{t("See what's coming")}</a>
              </>
            ) : (
              <>
                <p className="muted">{t("Ask whoever runs this installation to add you.")}</p>
                {contact && <a className="btn" href="/pronto">{t("Ask for access")}</a>}
              </>
            )}
          </div>
        </section>
        {productSite && <p className="bv-entrar-pie muted">{conMarca(t("Want it on your own hardware? *Install it free*"), (parte) => <a href="/#instalar">{parte}</a>)}</p>}
      </main>
      <Guardapolvo />
    </div>
  );
}
