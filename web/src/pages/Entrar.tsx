// /entrar: the ways in, for people who already have access to this installation. On the product site (PRODUCT_SITE)
// by invitation (CONTACT_EMAIL), the welcome page's "Sign in" leads here and "Ask for access" to «What's coming»
// (Pronto.tsx); on any other installation, someone without access is told to ask whoever runs it, and with an
// address, pointed to the page that gives it (PedirAcceso).
import { Cielo, Guardapolvo, Techo } from "../components/ambiente";
import { Colibri } from "../components/ayudante";
import { t } from "../i18n";
import { entradas, type BookLinks, type SignInOption } from "./Bienvenida";
import { BarraPublica, conMarca, libroDe } from "./Sitio";

export function Entrar({ book, signIn = [], github, contact, productSite }: { book: BookLinks; signIn?: SignInOption[]; github?: boolean; contact?: string; productSite?: boolean }) {
  const formas = entradas(signIn, github);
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
          <div className="bv-entrar-formas">
            {formas.map((f, i) => <a key={f.key} className={`btn big${i === 0 ? " primary" : ""}`} href={f.href}>{f.label}</a>)}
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
