// The welcome page: what people see before they sign in. It says what rendimiento is for — the road by which
// coding agents test, build and propose changes while people decide what ships — and shows it moving: the road
// of one change, how an agent works here, la Ruta, what is new, what is happening now (the bando), security
// today and on its way, why it exists, and how to install it. Nothing on it describes this installation: it is
// public. With CONTACT_EMAIL (setup status' contact) the installation is by invitation: the page asks visitors
// to ask for access («What's coming», pages/Pronto.tsx), and those with access sign in at /entrar (Entrar.tsx).
import { useState, type ReactNode } from "react";
import { Cielo, Guardapolvo, MovimientoSwitch, TemaSwitch, Techo } from "../components/ambiente";
import { LangSwitch, Logo } from "../components/marca";
import { Colibri } from "../components/ayudante";
import { api, timeAgo, type PublicActivity } from "../api";
import { usePoll } from "../components/ui";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { lang, t } from "../i18n";
import {
  Abeja, Anillo, Candado, Carta, Choque, Estampa, FlorGrande, Florecita, IconoHoy, IconoNuevo, Llave, Lluvia, Matraz, Monarca, Petalos, Sello, type Nuevo,
} from "../components/bienvenida-dibujos";

export interface BookLinks {
  en?: string;
  es?: string;
}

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

/** "Right now in the town": what rendimiento is doing, pinned up as a bando, refreshed every 20 seconds. */
function Bando() {
  const { data, error } = usePoll<PublicActivity>(() => api.publicActivity(), [], 20000);
  // On its way, the board in silhouette, the size of a few lines; if it cannot be read, nothing.
  if (!data) return error ? null : <Esqueleto><Hueso h={190} r={4} style={{ margin: "0 0 48px" }} /></Esqueleto>;
  const que = (r: PublicActivity["running"][number]) =>
    r.status === "queued" ? t("waiting its turn") : r.deploy ? t("building a new release") : t("checking a proposed change");
  const version = (e: PublicActivity["recent"][number]) =>
    e.automatic ? t("rolled back by itself to release #{n}", { n: e.rollbackOf ?? "" })
      : e.rollbackOf ? t("rolled back to release #{n}", { n: e.rollbackOf })
        : t("release #{n} went live", { n: e.number });
  const lineas = [
    ...data.running.map((r) => ({ app: r.app, que: que(r), cuando: r.since, tone: "var(--warn)", late: true })),
    ...data.recent.map((e) => ({ app: e.app, que: version(e), cuando: e.at, tone: e.rollbackOf ? "var(--bad)" : "var(--ok)", late: false })),
  ].slice(0, 6);
  return (
    <section className="bienv-bando" aria-labelledby="ahora">
      <h2 id="ahora" className="bienv-bando-titulo">{t("Right now in the town")}</h2>
      {lineas.length === 0 && <p className="muted" style={{ margin: "6px 0 0" }}>{t("All quiet: nothing is building.")}</p>}
      {lineas.map((l, i) => (
        <div key={i} className="bienv-bando-linea" style={{ ["--d" as string]: `${i * 90}ms` }}>
          <i className={l.late ? "late" : undefined} style={{ background: l.tone }} aria-hidden="true" />
          <strong>{l.app}</strong>
          <span className="bienv-bando-que">{l.que}</span>
          <span className="bienv-bando-cuando">{timeAgo(l.cuando)}</span>
        </div>
      ))}
    </section>
  );
}

export type SignInOption = { forja?: string; id: number; host: string };

/**
 * The ways in, one button each: GitHub when it is connected, then each GitLab and Bitbucket workspace. With no forja
 * connected at all it still offers GitHub, whose sign-in leads to the first-run setup: the page never ends with no
 * way in. An older server does not say whether GitHub is connected; then it is.
 */
export function entradas(signIn: SignInOption[], github: boolean | undefined) {
  const otras = signIn.map((g) => g.forja === "bitbucket"
    ? { key: `bitbucket-${g.id}`, href: `/api/auth/bitbucket/${g.id}`, label: t("Sign in with Bitbucket ({workspace})", { workspace: g.host }) }
    : { key: `gitlab-${g.id}`, href: `/api/auth/gitlab/${g.id}`, label: t("Sign in with GitLab ({host})", { host: g.host }) });
  const conGitHub = github !== false || otras.length === 0;
  return [...(conGitHub ? [{ key: "github", href: "/api/auth/login", label: t("Sign in with GitHub") }] : []), ...otras];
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
 * The welcome page, before signing in. Without a contact it offers the ways in, as always; with one, the installation
 * is by invitation: "Ask for access" leads to «What's coming», "Sign in" to the ways in, and the closing invites a team
 * that would like to bring rendimiento in to write.
 */
export function Bienvenida({ book, activity, signIn = [], github, contact }: { book: BookLinks; activity: boolean; signIn?: SignInOption[]; github?: boolean; contact?: string }) {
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

        <Instalar />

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

/** Where each release publishes the Windows app. */
const descargaWindows = "https://github.com/rendimiento-ai/rendimiento/releases/latest/download/rendimiento-windows-amd64.exe";

/** What the Windows app's assistant does, step by step, until its icon sits next to the clock. */
function EscenaWindows() {
  const filas = ["WSL 2", t("Download"), t("Who signs in"), t("Start")];
  return (
    <div className="inst-escena inst-ventana" aria-hidden="true">
      <div className="inst-titulo"><Logo /> rendimiento <span>— ▢ ✕</span></div>
      <div className="inst-cuerpo">
        {filas.map((f, i) => (
          <div key={f} className="inst-fila">
            <i className={`inst-palomita inst-t${i + 1}`}>✓</i>
            <span>{f}</span>
            {i === 1 && <span className="inst-barra"><b /></span>}
          </div>
        ))}
      </div>
      <div className="inst-reloj"><span className="inst-icono"><Logo /></span> 10:42</div>
    </div>
  );
}

/** The one command in a terminal, what it leaves running, and where rendimiento answers. */
function EscenaTerminal({ command, listo, direccion }: { command: string; listo: [string, string]; direccion: string }) {
  return (
    <div className="inst-escena inst-terminal" aria-hidden="true">
      <div className="inst-titulo"><span className="inst-luces"><i /><i /><i /></span></div>
      <div className="inst-cuerpo">
        <div className="inst-orden"><b>$</b> <span style={{ ["--n" as string]: command.length }}>{command}</span></div>
        <div className="inst-t2"><i>✓</i> {listo[0]}</div>
        <div className="inst-t3"><i>✓</i> {listo[1]}</div>
        <div className="inst-t4"><b>→</b> {direccion}</div>
      </div>
    </div>
  );
}

// The chart of the latest release, with the two values a cluster has to say (the book's example ones).
const helm = `helm install rendimiento oci://ghcr.io/rendimiento-ai/charts/rendimiento \\
  -n rendimiento-system --create-namespace \\
  --set baseURL=https://rendimiento.example.com \\
  --set registry.host=registry.example.com`;

/**
 * Install it, by system: the app to download on Windows, the one command (from this same address) on Linux, the
 * Helm chart on a Kubernetes cluster, each with its three steps and a small scene of what happens. It starts on the
 * visitor's system.
 */
type Sistema = "windows" | "linux" | "kubernetes";
const sistemas: Sistema[] = ["windows", "linux", "kubernetes"];
const nombres: Record<Sistema, string> = { windows: "Windows", linux: "Linux", kubernetes: "Kubernetes" };

function Instalar() {
  const command = `curl -fsSL ${location.origin}/instalar | sh`;
  const [sistema, setSistema] = useState<Sistema>(() => (/Windows/i.test(navigator.userAgent) ? "windows" : "linux"));
  const [copiado, setCopiado] = useState(false);
  const comando = (texto: string) => (
    <div className="bienv-comando">
      <code>{texto}</code>
      <button onClick={() => navigator.clipboard?.writeText(texto).then(() => setCopiado(true), () => setCopiado(false))}>
        {copiado ? t("Copied") : t("Copy")}
      </button>
    </div>
  );
  const github = { titulo: t("Connect where your code lives"), texto: t("GitHub, GitLab or Bitbucket: with the setup token, the setup page connects it and makes you its first administrator. The others connect afterwards, on the Environment page.") };
  const pasos = {
    windows: [
      { titulo: t("Open it"), texto: t("An assistant turns WSL 2 on, downloads rendimiento (about 174 MB) and starts it.") },
      github,
      { titulo: t("It lives next to the clock"), texto: t("Sleep stops everything and frees the memory; Wake up brings it back.") },
    ],
    linux: [
      { titulo: t("Run the command"), texto: t("It uses containerd or Docker, or installs containerd for you, and it asks before it does.") },
      github,
      { titulo: t("It starts with the computer"), texto: t("A service of your own user, without root. One command removes it.") },
    ],
    kubernetes: [
      { titulo: t("Run the command"), texto: t("With your address and your image registry in place of the example ones.") },
      github,
      { titulo: t("Each app gets its address"), texto: t("Under the same domain, with a certificate when the cluster has cert-manager.") },
    ],
  }[sistema];
  return (
    <section className="bienv-seccion bienv-instalar" aria-labelledby="instalar">
      <h2 id="instalar">{t("Install it yourself, free")}</h2>
      <p className="bienv-entrada">{t("One program on Windows, one command on Linux: your apps then run on your computer, at <app>.localhost. On Kubernetes, one Helm chart.")}</p>
      <div className="inst">
        <div className="inst-texto">
          <div className="inst-sistemas" role="group" aria-label={t("Operating system")}>
            {sistemas.map((s) => (
              <button key={s} className={sistema === s ? "on" : undefined} aria-pressed={sistema === s} onClick={() => { setSistema(s); setCopiado(false); }}>
                {nombres[s]}
              </button>
            ))}
          </div>
          {sistema === "windows" ? (
            <div key="windows" className="inst-accion">
              <a className="btn primary big" href={descargaWindows}>{t("Download for Windows")}</a>
              <p className="small muted">{t("Windows 10 or 11, on a 64-bit Intel or AMD processor. A preview, not signed yet: Windows asks before it opens it.")}</p>
            </div>
          ) : sistema === "linux" ? (
            <div key="linux" className="inst-accion">{comando(command)}</div>
          ) : (
            <div key="kubernetes" className="inst-accion inst-largo">
              {comando(helm)}
              <p className="small muted">{t("The cluster needs an image registry its nodes trust, an ingress controller and storage. The book says the rest, and how to try it on your computer with k3d.")}</p>
            </div>
          )}
          {/* Its own key: the same one as the block above would leave a copy behind on each change. */}
          <ol key={`pasos-${sistema}`} className="inst-pasos">
            {pasos.map((p, i) => (
              <li key={p.titulo} style={{ ["--d" as string]: `${i * 120}ms` }}>
                <span className="paso-num" aria-hidden="true">{i + 1}</span>
                <span><b>{p.titulo}</b> <span className="muted">{p.texto}</span></span>
              </li>
            ))}
          </ol>
          <p className="small muted">{t("Mac comes later.")}</p>
        </div>
        {sistema === "windows" ? <EscenaWindows key="w" />
          : sistema === "linux" ? <EscenaTerminal key="l" command={command} listo={["containerd", "rendimiento"]} direccion="http://localhost:8080" />
          : <EscenaTerminal key="k" command="helm install rendimiento …" listo={["postgres", "rendimiento"]} direccion="https://rendimiento.example.com" />}
      </div>
    </section>
  );
}
