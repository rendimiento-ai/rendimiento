// The product site's welcome page (rendimiento.ai, PRODUCT_SITE): what people see there before they sign in. It says
// what rendimiento is for — the road by which coding agents test, build and propose changes while people decide what
// ships — and shows it moving: the road of one change, how an agent works here, la Ruta, what is new, what is
// happening now (the bando), security today and on its way, why it exists, and how to install it. With CONTACT_EMAIL
// (setup status' contact) the site is by invitation: the page asks visitors to ask for access («What's coming»,
// pages/Pronto.tsx), and those with access sign in at /entrar (Entrar.tsx). Every other installation shows the
// welcome page of pages/Bienvenida.tsx.
import { type ReactNode } from "react";
import { Cielo, Guardapolvo, MovimientoSwitch, TemaSwitch, Techo } from "../components/ambiente";
import { LangSwitch, Logo } from "../components/marca";
import { Colibri } from "../components/ayudante";
import { lang, t } from "../i18n";
import {
  Abeja, Anillo, Candado, Carta, Choque, Estampa, FlorGrande, Florecita, IconoHoy, IconoNuevo, Llave, Lluvia, Matraz, Monarca, Petalos, Sello, type Nuevo,
} from "../components/bienvenida-dibujos";
import { Bando, Instalar, entradas, type BookLinks, type SignInOption } from "./Bienvenida";

/** The book in the page's language, or in the other one. */
export function libroDe(book: BookLinks) {
  return (lang === "es" ? book.es : book.en) || book.en || book.es;
}

/** A phrase whose *starred* part is drawn by "marca" (underlined, a link): one phrase to translate, not three. */
export function conMarca(frase: string, marca: (parte: string) => ReactNode) {
  return frase.split("*").map((parte, i) => (i % 2 ? <span key={i}>{marca(parte)}</span> : parte));
}

/** A mailto: to the installation's contact, with a subject and, when given, the lines of a body. */
export function correo(contact: string, asunto: string, cuerpo?: string[]) {
  const q = `subject=${encodeURIComponent(asunto)}` + (cuerpo ? `&body=${encodeURIComponent(cuerpo.join("\n"))}` : "");
  return `mailto:${contact}?${q}`;
}

/** The top bar of the public pages: the brand (home), the sections, the switches and the page's own buttons. */
export function BarraPublica({ nav, children }: { nav?: ReactNode; children?: ReactNode }) {
  return (
    <header className="bienv-barra">
      <a className="brand" href="/"><Logo /> <span className="brand-name">rendimiento</span></a>
      {nav ? <nav className="bv-nav" aria-label={t("Sections")}>{nav}</nav> : <span className="spacer" />}
      <span className="bienv-ajustes">
        <TemaSwitch />
        <MovimientoSwitch />
        <LangSwitch />
      </span>
      {children}
    </header>
  );
}

/** The road of one change, in a loop: each step lights up in turn, gets its tick, and the last one blooms. */
function Camino() {
  const pasos: { titulo: string; texto: string; insignia?: string; dibujo: ReactNode }[] = [
    { titulo: t("A person asks for an encargo"), texto: t("“Make the shop's search accept accents”"), dibujo: <Carta /> },
    { titulo: t("An agent takes it, on its own branch"), texto: t("With its own key, only for that app. It tells its plan and says how it is going."), dibujo: <Colibri size={40} /> },
    { titulo: t("It passes the tests"), insignia: t("passed"), texto: t("CI on its branch and a live copy of the pull request."), dibujo: <Matraz /> },
    { titulo: t("A person merges it"), texto: t("“To merge” says what the branch touches and that it does not clash with others."), dibujo: <Sello /> },
    { titulo: t("It ships, and is watched"), insignia: t("#{n} live", { n: 42 }), texto: t("If the release breaks something, it goes back to the previous one by itself and says why."), dibujo: <Florecita /> },
  ];
  const chispas = [[-26, -18], [24, -22], [30, 8], [-28, 12], [0, -30], [6, 28]];
  return (
    <div className="bv-camino">
      <div className="bv-confeti" aria-hidden="true">
        {Array.from({ length: 12 }, (_, i) => (
          <i key={i} style={{ left: `${6 + i * 8}%`, animationDelay: `${(i % 4) * 0.15}s`, ["--dx" as string]: `${[-30, 24, -12, 36, -40, 18, -22, 30, -8, 40, -26, 12][i]}px` }} />
        ))}
      </div>
      <div className="bv-camino-cabeza">
        <span className="bv-camino-titulo">{t("The road of a change")}</span>
        <span className="bv-ejemplo">{t("Example")}</span>
      </div>
      <ol className="bv-camino-pasos">
        {pasos.map((p, i) => (
          <li key={i} className={`bv-paso bv-paso-${i + 1}`}>
            <span className="bv-paso-num" aria-hidden="true">{i + 1}<span className="bv-paso-ok">✓</span></span>
            <span className="bv-paso-texto">
              <b>{p.titulo}</b>{p.insignia && <> <span className="bv-insignia">{p.insignia}</span></>}
              <span className="bv-paso-sub">{p.texto}</span>
            </span>
            <span className="bv-paso-dibujo" aria-hidden="true">
              {p.dibujo}
              {i === 4 && chispas.map(([x, y], j) => <i key={j} className="bv-chispa" style={{ ["--dx" as string]: `${x}px`, ["--dy" as string]: `${y}px` }} />)}
            </span>
          </li>
        ))}
      </ol>
      <div className="bv-camino-pie">
        <Candado />
        <span>{t("Here an agent cannot merge, deploy or roll a release back: it asks, with its reason, and a person decides.")}</span>
      </div>
    </div>
  );
}

/**
 * The product site's welcome page, before signing in. Without a contact it offers the ways in; with one, the site
 * is by invitation: "Ask for access" leads to «What's coming», "Sign in" to the ways in, and the closing invites a team
 * that would like to bring rendimiento in to write.
 */
export function Sitio({ book, activity, signIn = [], github, contact }: { book: BookLinks; activity: boolean; signIn?: SignInOption[]; github?: boolean; contact?: string }) {
  const formas = entradas(signIn, github);
  const botones = formas.map((f, i) => <a key={f.key} className={`btn big${i === 0 ? " primary" : ""}`} href={f.href}>{f.label}</a>);
  const libro = libroDe(book);
  const como = [
    { dibujo: <span className="bv-flota"><Carta size={80} /></span>, titulo: t("A person asks"), texto: t("An encargo for an app: what they want and why. Who asked stays on record.") },
    { dibujo: <><Colibri size={60} /><Llave /></>, titulo: t("An agent takes it"), texto: t("Over MCP, with a key of its own: reader or collaborator, only for the apps you choose, and with an expiry date.") },
    { dibujo: <Matraz size={80} />, titulo: t("It tests without touching production"), texto: t("CI on any branch, a live copy for each pull request, and a sandbox with no identity, no secrets and no internal network.") },
    { dibujo: <Estampa />, titulo: t("A person merges"), texto: t("“To merge” puts in order what is ready across every app. Each release is watched and goes back by itself if it breaks something.") },
  ];
  const nuevos: { de: Nuevo; color: string; titulo: string; texto: string }[] = [
    { de: "encargos", color: "var(--grana)", titulo: t("Encargos with progress"), texto: t("The agent tells its plan and says how it is going. You see who has each encargo, on which branch, and its last run.") },
    { de: "permisos", color: "var(--anil)", titulo: t("Permissions per agent"), texto: t("Off, ask or always, for each thing an agent can do, and per app. The agent learns your answer within a second.") },
    { de: "pregonero", color: "var(--nopal)", titulo: t("To merge, and El Pregonero"), texto: t("Everything ready in one tray, in the order to merge it, with what each branch touches and which one it clashes with. El Pregonero sums it up and never merges.") },
    { de: "aprendido", color: "var(--rosa)", titulo: t("What was learned"), texto: t("Lessons of “when this happens, do that”, from the platform, that every new agent gets when it starts.") },
    { de: "tsintsuni", color: "var(--maiz)", titulo: t("Tsïntsuni, the helper"), texto: t("A hummingbird on every page: ask it where a setting is or why a run failed, and it answers with links.") },
    { de: "nodos", color: "var(--teja)", titulo: t("Nodes «a ratos», and Suggest"), texto: t("A laptop that joins now and then helps build while it is on. Suggest proposes how to share out the work, with its numbers.") },
  ];
  const hoy = [
    [t("A sandbox without keys."), t("The coding agent works with no identity, no secrets, no internal network, and never in the control plane.")],
    [t("One key per agent."), t("With its role, its apps, its permissions and its expiry date.")],
    [t("Agents ask, people decide."), t("Merging, deploying or rolling a release back always goes through a person.")],
    [t("A chained bitácora."), t("Every change by a person and every call by an agent; a row changed or removed shows.")],
    [t("Sealed secrets."), t("The platform's, with AES-256-GCM and the key outside the database; credentials are crossed out of the logs and of la Ruta.")],
    [t("Signed releases."), t("rendimiento only updates itself to a release whose signature it checks.")],
  ];
  const enCamino = [
    [t("Written policies."), t("What ships by itself and what asks one or two people; every release keeps the rule that let it out.")],
    [t("Signed provenance."), t("From the encargo to the release, and a cluster that only runs what the platform built.")],
    [t("Git only through rendimiento."), t("An access for agents that cannot touch the main branch.")],
    [t("Honeytokens."), t("Fake secrets that stop an agent as soon as it steps out of its reach.")],
    [t("Nothing external."), t("A mode that depends on nothing outside, “What leaves here” with a Try button, and apps whose data only a local model sees.")],
    [t("Rule-based permissions."), t("Finer or broader, for people and agents, with the reason, and a simulator of “what can this key do?”.")],
    [t("And also:"), t("a bitácora signed every day, local secrets, backups that never leave home, updating without internet, signing in with OIDC or LDAP, and the threat model written in the book.")],
  ];
  const columnas = [t("Hosted platform"), t("Self-hosted"), t("Built by hand"), "rendimiento"];
  const filas: [string, string[]][] = [
    [t("Runs on your own hardware"), [t("No"), t("Yes"), t("Yes"), t("Yes, from one computer to a cluster")]],
    [t("Agents are users, with roles"), [t("No"), t("No"), t("No"), t("Yes, over MCP")]],
    [t("Every agent action, tamper-evident"), [t("No"), t("No"), t("No"), t("Yes, chained")]],
    [t("Agents do not deploy alone"), [t("In part"), t("No"), t("Up to you"), t("Out of the box")]],
    [t("Memory across agent sessions"), [t("No"), t("No"), t("No"), t("Yes, la Ruta")]],
    [t("Pieces to install"), ["—", "1", t("4 to 6"), "1"]],
  ];
  return (
    <div className="bienv">
      <Cielo />
      <Techo />
      <BarraPublica nav={
        <>
          <a href="#que-hace">{t("What it does")}</a>
          <a href="#lo-nuevo">{t("What's new")}</a>
          <a href="#seguridad">{t("Security")}</a>
          <a href="#instalar">{t("Install")}</a>
          {libro && <a href={libro}>{t("Book")}</a>}
        </>
      }>
        {contact ? (
          <span className="bv-botones">
            <a className="btn" href="/entrar">{t("Sign in")}</a>
            <a className="btn primary" href="/pronto">{t("Ask for access")}</a>
          </span>
        ) : <a className="btn primary" href={formas[0]?.href ?? "/api/auth/login"}>{t("Sign in")}</a>}
      </BarraPublica>

      <main className="bienv-main">
        <section className="bienv-heroe bv-heroe" aria-labelledby="titulo">
          <Petalos />
          <div className="bv-heroe-texto">
            <span className="bv-antetitulo">{t("Self-hosted control plane for coding agents")}</span>
            <h1 id="titulo">
              {conMarca(t("Your agents build. *You decide* what ships."), (parte) => (
                <span className="bv-subraya">{parte}
                  <svg viewBox="0 0 200 16" preserveAspectRatio="none" aria-hidden="true"><path d="M3 11 C 50 2, 120 2, 197 9" pathLength={1} /></svg>
                </span>
              ))}
            </h1>
            <p className="bv-lead">{t("rendimiento is the road by which coding agents test, build and propose changes, on your own cluster or on a single computer, without ever getting the keys to production. Every action stays in the bitácora, and every release is watched and goes back by itself if it breaks something.")}</p>
            <div className="bienv-acciones">
              {contact ? <a className="btn big primary" href="/pronto">{t("Ask for access")}</a> : botones}
              <a className="btn big" href="#instalar">{t("Install it free")}</a>
              {libro && <a className="btn big bv-sencillo" href={libro}>{t("Read the book")}</a>}
            </div>
            <p className="bv-nota">{t("Open source (Apache-2.0) · In Spanish and English · From one computer to a cluster")}</p>
          </div>
          <Camino />
        </section>

        <section id="que-hace" className="bienv-seccion" aria-labelledby="h-como">
          <h2 id="h-como">{t("How an agent works here")}</h2>
          <p className="bv-intro">{t("Agents do the work; people decide what reaches production. rendimiento is the only road between the two, and it puts everything in writing.")}</p>
          <div className="bv-como">
            {como.map((c, i) => (
              <div key={i} className="bv-como-tarjeta" style={{ ["--d" as string]: `${i * 120}ms` }}>
                <div className="bv-como-dibujo" aria-hidden="true">{c.dibujo}</div>
                <h3><span className="paso-num" aria-hidden="true">{i + 1}</span>{c.titulo}</h3>
                <p className="muted">{c.texto}</p>
              </div>
            ))}
          </div>
        </section>

        <section className="bienv-seccion bv-ruta" aria-labelledby="h-ruta">
          <div className="bv-ruta-vuelo" aria-hidden="true">
            <svg width="280" height="170" viewBox="0 0 280 170"><path className="bv-ruta-camino" d="M10 150 C 70 150, 80 60, 150 80 S 240 40, 270 18" />
              <path d="M232 150 l14 -22 l14 22 z M244 150 l10 -16 l10 16 z" fill="#3E7B3A" opacity=".9" /></svg>
            <span className="bv-vuela bv-v1"><Monarca size={40} /></span>
            <span className="bv-vuela bv-v2"><Monarca size={54} /></span>
            <span className="bv-vuela bv-v3"><Monarca size={36} /></span>
          </div>
          <div>
            <h2 id="h-ruta">{t("A memory that outlives every session")}</h2>
            <p>{t("No monarch makes the whole migration alone, and still they reach the same forest. An agent does not remember the session before either: la Ruta keeps the decisions with their reasons, what each agent handed over, the to-dos and what was learned, so that the next one carries on where the last one stopped.")}</p>
          </div>
        </section>

        <section id="lo-nuevo" className="bienv-seccion" aria-labelledby="h-nuevo">
          <h2 id="h-nuevo">{t("What's new")}</h2>
          <p className="bv-intro">{t("Some of what arrived lately, hung up in the square.")}</p>
          <div className="bv-letreros">
            {nuevos.map((n, i) => (
              <div key={n.de} className="bienv-letrero bv-letrero">
                <span className="cuerdas" aria-hidden="true" />
                <div className="tabla" style={{ borderTopColor: n.color, ["--d" as string]: `${i * -600}ms` }}>
                  <h3><span className="bv-letrero-icono"><IconoNuevo de={n.de} /></span>{n.titulo}</h3>
                  <p>{n.texto}</p>
                </div>
              </div>
            ))}
          </div>
        </section>

        {activity && <Bando />}

        <section id="seguridad" className="bienv-seccion bv-seguridad" aria-labelledby="h-seg">
          <div className="bv-seg-cabeza">
            <div>
              <h2 id="h-seg">{t("Security: what already protects, and what is coming")}</h2>
              <p className="bv-intro">{t("“Trustworthy” has to be shown. This is what rendimiento already does, and what we are building so that it is an agent's only road to production.")}</p>
            </div>
            <Choque label={t("A hummingbird, the agent, works inside its glass box: it bumps into the wall and does not reach the key outside.")} />
          </div>
          <div className="bv-seg-listas">
            <div className="bv-seg-lista hoy">
              <h3><span className="bv-etiqueta bv-hoy">{t("Today")}</span>{t("What already protects")}</h3>
              <ul>
                {hoy.map(([b, texto], i) => (
                  <li key={i} style={{ ["--d" as string]: `${i * 100}ms` }}>
                    <span className="bv-seg-icono"><IconoHoy n={i} /></span><span><b>{b}</b> {texto}</span>
                  </li>
                ))}
              </ul>
            </div>
            <div className="bv-seg-lista camino">
              <h3><span className="bv-etiqueta bv-anil">{t("On its way")}</span>{t("What we are building")}</h3>
              <ul>
                {enCamino.map(([b, texto], i) => (
                  <li key={i}>
                    <span className="bv-seg-icono">{i === 3 ? <Abeja /> : <Anillo />}</span><span><b>{b}</b> {texto}</span>
                  </li>
                ))}
              </ul>
            </div>
          </div>
          <p className="small muted">
            {t("What is on its way has no date yet.")}
            {contact && <> <a href="/pronto#escribanos">{t("Does your team need it? Write to us")}</a></>}
          </p>
        </section>

        <section className="bienv-seccion" aria-labelledby="h-por">
          <h2 id="h-por">{t("Why it exists")}</h2>
          <p className="bv-intro">{t("Agents write code at all hours, and teams are left with two bad options: give them real credentials, with no record of what they did, or make every change wait for a person and lose the speed.")}</p>
          <div className="bv-tabla">
            <table>
              <thead><tr><th scope="col" />{columnas.map((c) => <th key={c} scope="col">{c}</th>)}</tr></thead>
              <tbody>
                {filas.map(([que, valores]) => (
                  <tr key={que}><th scope="row">{que}</th>{valores.map((v, i) => <td key={i}>{v}</td>)}</tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <Instalar titulo={t("Install it yourself, free")} />

        <section className="bienv-cierre bv-cierre" aria-labelledby="cierre">
          <Lluvia />
          <FlorGrande label={t("A cempasúchil flower, with a hummingbird that visits it")} />
          <div className="bv-cierre-texto">
            {contact ? (
              <>
                <span className="bv-cursiva">{t("Give your code life.")}</span>
                <h2 id="cierre">{t("Does your team want to bring in rendimiento?")}</h2>
                <p className="muted">{t("Write to us and tell us what you would like to deploy and with which agents. We will be more than happy to help you get it going.")}</p>
                <p className="bv-firma">{t("The rendimiento team")}</p>
                <div className="bienv-acciones">
                  <a className="btn big primary bv-correo" href={correo(contact, t("Bring rendimiento to my team"))}>{t("Write to {email}", { email: contact })}</a>
                  <a className="btn big" href="/pronto">{t("See what's coming")}</a>
                </div>
              </>
            ) : (
              <>
                <h2 id="cierre">{t("Give your code life.")}</h2>
                <div className="bienv-acciones">
                  {botones}
                  {libro && <a className="btn big" href={libro}>{t("Read the book")}</a>}
                </div>
              </>
            )}
            <p className="small muted">{t("An idea, or something that got in your way?")} <a href="https://rendimiento.ai/comentarios">{t("Write to us")}</a></p>
          </div>
        </section>
      </main>
      <Guardapolvo />
    </div>
  );
}
