// The exploratory tests of a pull request's copy (Ruta 400): a person says what to try, for how long and up to how much;
// an agent uses the copy as a person would, and what it finds comes with how to see it. It only informs, and only the copy
// is touched. One address for its three moments: asking, exploring and what it found. Without a pull request it is the
// published site (Ruta 409), where the agent only looks.
import { useEffect, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { api, dollars, esJuntas, fotoHallazgoURL, type App, type Exploracion, type ExploracionView, type ExploraHallazgo } from "../api";
import { mayActOnCopies } from "../components/copias";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { Falla } from "../components/falla";
import { ErrorBox, usePoll } from "../components/ui";
import { BolaExplora, CartaExplora, ColibriExplora, FlorExplora, IconoExplora, PapelExplora, type TrazoExplora } from "../cotija/explorar-dibujos";
import { t, tn } from "../i18n";
import "../cotija/explorar24.css";

/** The number that stands for the published site. */
const SITIO = 0;

const viva = (e?: Exploracion) => e?.estado === "cola" || e?.estado === "explorando";

/** en: inside the app's page, as its section, which already has the title, the way back and the town. */
export function Explorar({ en }: { en?: boolean }) {
  const { name = "", pull: n = String(SITIO) } = useParams();
  const pull = Number(n), sitio = pull === SITIO;
  const { data: app, error: appError } = usePoll(() => api.app(name), [name], 60000);
  const [rapido, setRapido] = useState(false);
  const { data: v, error, reload } = usePoll(() => api.exploracion(name, pull), [name, pull, rapido], rapido ? 4000 : 60000);
  const e = v?.exploracion;
  const va = viva(e);
  useEffect(() => setRapido(va), [va]);
  const [otra, setOtra] = useState(false);
  useEffect(() => { if (va) setOtra(false); }, [va]);
  if (appError) return <Falla error={appError} />;
  if (!v || !app) return error ? <ErrorBox error={error} /> : <Esqueleto className="explora-xp24"><Hueso w="45%" h={34} r={8} /><Hueso h={320} r={14} /></Esqueleto>;
  const pide = !e || otra;
  const hallados = e?.hallazgos.length ?? 0;
  const titulo = pide ? (sitio ? t("Explore the published site") : t("Explore this copy")) : e.estado === "cola" ? t("The exploration is waiting its turn") : va ? (sitio ? t("Exploring the published site") : t("Exploring the copy"))
    : e.estado === "fallo" ? t("The exploration could not finish")
    : hallados ? tn(hallados, "¡Lotería! It found {n} thing", "¡Lotería! It found {n} things") : t("It found nothing wrong");
  return (
    <div className="explora-xp24">
      {!en && <PapelExplora />}
      <header>
        <div>
          {!en && <nav aria-label={t("Where you are")}>{sitio ? <><Link to={`/apps/${name}`}>{name}</Link> › {t("Published site")}</> : <><Link to={`/apps/${name}/caminos#copias`}>{name}</Link> › {t("Live copies")} › {esJuntas(pull) ? t("Several branches together") : t("Pull request {n}", { n: pull })}</>}</nav>}
          {en ? <h2>{titulo}</h2> : <h1 data-listo="">{titulo}</h1>}
          <p>{pide ? (sitio ? t("An agent walks through your site as a visitor would and looks for what is wrong. It only looks: it signs in nowhere, buys nothing and sends no form.") : t("An agent uses the copy as a person would, and looks for failures nobody thought to test. It does not touch your published site.")) : va ? e.objetivo : resumen(e, sitio)}</p>
        </div>
        <ColibriExplora />
      </header>
      {error ? <ErrorBox error={error} /> : null}
      {pide ? <Pedir app={app} v={v} volver={e ? () => setOtra(false) : undefined} onPedida={() => { setOtra(false); reload(); }} />
        : va ? <Explorando app={app} pull={pull} e={e} onChange={reload} />
        : <Resultados app={app} v={v} e={e} onChange={reload} otra={() => { setOtra(true); window.scrollTo(0, 0); }} />}
    </div>
  );
}

/** How it ended, in a sentence. */
function resumen(e: Exploracion, sitio: boolean): string {
  const min = e.empezo && e.termino ? Math.max(1, Math.round((Date.parse(e.termino) - Date.parse(e.empezo)) / 60000)) : 0;
  const uso = min ? tn(min, "It explored {n} minute and spent {cost}.", "It explored {n} minutes and spent {cost}.", { cost: dollars(e.gastoMicros) }) : t("It spent {cost}.", { cost: dollars(e.gastoMicros) });
  const fin = e.estado === "fallo" ? "" : e.fin === "tope" ? t("It stopped at the most you let it spend.") : e.fin === "persona" ? t("A person stopped it.")
    : e.fin === "copia" ? (sitio ? t("It stopped because a new version was published.") : t("It stopped because the copy changed: there was a push, or it was deleted.")) : "";
  return [uso, fin, t("This only informs: you decide what gets fixed.")].filter(Boolean).join(" ");
}

const IDEAS: { de: TrazoExplora; color: string; boton: string; texto: string }[] = [
  { de: "carrito", color: "rosa", boton: "Buy with odd data", texto: "Try to buy with odd quantities and addresses, and see whether the total always adds up." },
  { de: "persona", color: "anil", boton: "Create an account", texto: "Create an account with mistyped emails and long passwords, and going back halfway." },
  { de: "nube", color: "nopal", boton: "Lose the connection", texto: "Use the app while the connection drops and comes back, without losing what was typed." },
];
const IDEAS_SITIO: typeof IDEAS = [
  { de: "lupa", color: "rosa", boton: "Search for odd things", texto: "Search with accents, odd words and things that do not exist, and see whether what comes back makes sense." },
  { de: "meta", color: "anil", boton: "Compare numbers", texto: "Compare the same numbers, names and dates in the different pages that show them, and see whether they agree." },
  { de: "telefono", color: "nopal", boton: "Walk it on a phone", texto: "Walk through the main pages on a phone, and see whether everything can be read and reached." },
];
const MINUTOS = [{ n: 10, texto: "A quick look" }, { n: 20, texto: "A calm walk" }, { n: 40, texto: "Every corner" }];

function Pedir({ app, v, onPedida, volver }: { app: App; v: ExploracionView; onPedida: () => void; volver?: () => void }) {
  const [objetivo, setObjetivo] = useState(v.exploracion?.objetivo ?? "");
  const [minutos, setMinutos] = useState(20);
  const [tope, setTope] = useState("1.00");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const sitio = v.pull === SITIO;
  const may = mayActOnCopies(app);
  const dinero = Number(tope.replace(/[$\s]/g, "").replace(",", "."));
  const topeMal = !(dinero >= 0.1 && dinero <= 10);
  const enviar = async (ev: FormEvent) => {
    ev.preventDefault();
    if (topeMal || busy) return;
    setBusy(true);
    setError(undefined);
    try {
      await api.explorar(app.name, v.pull, objetivo.trim(), minutos, Math.round(dinero * 1e6));
      onPedida();
    } catch (e) { setError(e); } finally { setBusy(false); }
  };
  const no = v.reason ? t("It cannot be explored now: {why}.", { why: v.reason.replace(/\.$/, "") }) : !may ? t("Only people who may merge can ask for an exploration.") : "";
  return (
    <div className="pedir-xp24">
      <form className="caja-xp24" onSubmit={enviar}>
        {no && <div className="alert info" role="note">{no}</div>}
        <div className="campo-xp24">
          <label htmlFor="xp-objetivo"><BolaExplora de="meta" color="#D6246E" />{t("What do you want it to try?")}</label>
          <textarea id="xp-objetivo" rows={3} required minLength={5} maxLength={1000} value={objetivo} onChange={(ev) => setObjetivo(ev.target.value)} />
          <div className="ideas-xp24"><span className="muted">{t("Ideas:")}</span>
            {(sitio ? IDEAS_SITIO : IDEAS).map((i) => <button key={i.boton} type="button" className={i.color} onClick={() => setObjetivo(t(i.texto))}><IconoExplora de={i.de} lado={20} />{t(i.boton)}</button>)}
          </div>
        </div>
        <fieldset className="campo-xp24">
          <legend><BolaExplora de="reloj" color="#23408E" />{t("How long?")}</legend>
          <div className="minutos-xp24">
            {MINUTOS.map((m) => (
              <label key={m.n}>
                <input type="radio" name="xp-minutos" value={m.n} checked={minutos === m.n} onChange={() => setMinutos(m.n)} />
                <span className="ramo">{Array.from({ length: m.n / 10 }, (_, i) => <FlorExplora key={i} lado={32} />)}</span>
                <b>{t("{n} minutes", { n: m.n })}</b><small>{t(m.texto)}</small>
              </label>
            ))}
          </div>
        </fieldset>
        <div className="campo-xp24">
          <label htmlFor="xp-tope"><BolaExplora de="moneda" color="#2F6B2C" />{t("The most it may spend, in dollars")}</label>
          <div className="tope-xp24">
            <input id="xp-tope" type="text" inputMode="decimal" required value={tope} onChange={(ev) => setTope(ev.target.value)} aria-describedby="xp-tope-nota" aria-invalid={topeMal} />
            <span id="xp-tope-nota" className={topeMal ? "copias-mal" : "muted"}>{topeMal ? t("Between 0.10 and 10.00 dollars.") : t("It never goes past it: before, it stops and gives you what it found. It counts on your organization's AI.")}</span>
          </div>
        </div>
        <div className="botones-xp24">
          <button className="et-boton principal" disabled={!!no || busy || objetivo.trim().length < 5}><IconoExplora de="lupa" />{busy ? t("Asking for it…") : t("Start exploring")}</button>
          {volver && <button type="button" className="et-boton" onClick={volver}>{t("Back to what it found")}</button>}
          <span className="muted">{t("You can stop it whenever you want.")}</span>
        </div>
        {error ? <ErrorBox error={error} /> : null}
      </form>
      <aside>
        {sitio ? <>
          <Lista titulo={t("What it can do")} clase="puede" de="si" items={[t("Open the pages anyone can see"), t("Search, filter and follow links"), t("Look at it as on a phone")]} />
          <Lista titulo={t("What it cannot")} clase="no-puede" de="no" items={[t("Sign in, buy or send forms"), t("Send anything: its browser blocks it"), t("See the app's Secrets, or change the code")]} />
          <p className="muted">{v.version ? t("It looks at version {n}, the one published now.", { n: v.version }) : null} {t("Its visit does load the real pages, one at a time.")}</p>
        </> : <>
        <Lista titulo={t("What it can do")} clase="puede" de="si" items={[t("Open pages, type and press buttons in the copy"), v.cuenta ? t("Sign in with the account of the app's tests") : t("Create an account in the copy, if the app lets it"), t("Try it as a phone, and without a connection")]} />
        <Lista titulo={t("What it cannot")} clase="no-puede" de="no" items={[t("Leave the copy, or enter production"), t("See real data or passwords"), t("Change the code, or stop a merge")]} />
        <p className="muted">{v.datos ? t("This copy has sample data.") : t("This copy starts with an empty database: it may find little to use. An app can load sample data with previews.data: seed.")}</p>
        </>}
      </aside>
    </div>
  );
}

function Lista({ titulo, items, clase, de }: { titulo: string; items: string[]; clase: string; de: "si" | "no" }) {
  return (
    <section className={`caja-xp24 ${clase}`}>
      <h2>{titulo}</h2>
      <ul>{items.map((x, i) => <li key={i}><BolaExplora de={de} color={de === "si" ? "#2F6B2C" : "#B3261E"} lado={26} /><span>{x}</span></li>)}</ul>
    </section>
  );
}

const TIPO: Record<string, { de: TrazoExplora; color: string }> = {
  open: { de: "puerta", color: "#B5532A" }, press: { de: "dedo", color: "#23408E" }, fill: { de: "lapiz", color: "#6B1E4A" }, key: { de: "lapiz", color: "#6B1E4A" },
  back: { de: "volver", color: "#23408E" }, reload: { de: "otra", color: "#2F6B2C" }, device: { de: "telefono", color: "#2F6B2C" }, network: { de: "nube", color: "#6B5444" },
  report: { de: "lupa", color: "#B3261E" },
};

/** What it did, the last thing first. */
function Pasos({ e }: { e: Exploracion }) {
  const inicio = Date.parse(e.empezo ?? e.creada);
  return (
    <ol className="pasos-xp24">
      {[...e.pasos].reverse().map((p, i) => {
        const de = TIPO[p.tipo] ?? { de: "lupa" as const, color: "#23408E" };
        return <li key={e.pasos.length - i}><BolaExplora de={de.de} color={de.color} lado={34} /><small>{t("min {n}", { n: Math.max(0, Math.floor((Date.parse(p.at) - inicio) / 60000)) })}</small><span>{p.texto}</span>{p.tipo === "report" && <b className="pastilla-xp24 grave">{t("Finding")}</b>}</li>;
      })}
    </ol>
  );
}

function Explorando({ app, pull, e, onChange }: { app: App; pull: number; e: Exploracion; onChange: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [ahora, setAhora] = useState(Date.now());
  useEffect(() => { const id = setInterval(() => setAhora(Date.now()), 10000); return () => clearInterval(id); }, []);
  const min = e.empezo ? Math.min(e.minutos, Math.max(0, Math.floor((ahora - Date.parse(e.empezo)) / 60000))) : 0;
  const abiertas = Math.min(10, Math.floor((min / e.minutos) * 10));
  // The one found last, not the worst.
  const ultimo = e.hallazgos.reduce<ExploraHallazgo | undefined>((a, h) => (!a || h.id > a.id ? h : a), undefined);
  const parar = async () => {
    setBusy(true);
    setError(undefined);
    try { await api.detenerExploracion(app.name, pull, e.id); onChange(); } catch (x) { setError(x); } finally { setBusy(false); }
  };
  return (
    <div className="va-xp24">
      <section className="caja-xp24 avance" aria-label={t("Progress")}>
        <div>
          <p><strong>{!e.empezo ? (e.estado === "cola" ? t("It starts when the one before it ends.") : pull === SITIO ? t("The browser is starting") : t("The browser is starting in the copy")) : t("Minute {n} of {total}", { n: min, total: e.minutos })}</strong><span className="muted">{t("{spent} of {most}", { spent: dollars(e.gastoMicros), most: dollars(e.topeMicros) })}</span></p>
          <div className="jardin" role="img" aria-label={t("{n} of 10 flowers open", { n: abiertas })}>{Array.from({ length: 10 }, (_, i) => <FlorExplora key={i} abierta={i < abiertas} />)}</div>
          <small className="muted">{tn(e.minutos / 10, "Each flower that opens is {n} minute.", "Each flower that opens is {n} minutes.")}</small>
        </div>
        {mayActOnCopies(app) && <button type="button" className="et-boton" disabled={busy || e.detener} onClick={parar}>{e.detener ? t("Stopping…") : t("Stop and see what there is")}</button>}
      </section>
      {error ? <ErrorBox error={error} /> : null}
      <div className="dos-xp24">
        <section className="caja-xp24"><h2>{t("What it is doing")}</h2>{e.pasos.length ? <Pasos e={e} /> : <p className="muted">{t("Nothing yet: its steps appear here.")}</p>}</section>
        <section className="caja-xp24"><h2>{t("The last thing it found")}</h2>{ultimo
          ? <><Foto app={app.name} pull={pull} h={ultimo} /><p><strong>{ultimo.titular}.</strong> {ultimo.que}</p></>
          : <p className="muted">{t("Nothing yet.")}</p>}</section>
      </div>
      <p className="aviso-xp24 muted"><BolaExplora de="campana" color="#B5532A" lado={30} />{t("You can close this page. The bell tells whoever asked for it when it ends.")}</p>
    </div>
  );
}

function Foto({ app, pull, h }: { app: string; pull: number; h: ExploraHallazgo }) {
  if (!h.foto) return null;
  const src = fotoHallazgoURL(app, pull, h.id);
  return <a className={`foto-xp24${h.aparato === "phone" ? " alta-xp24" : ""}`} href={src} target="_blank" rel="noreferrer"><img src={src} loading="lazy" alt={pull === SITIO ? t("The site when it found: {title}", { title: h.titular }) : t("The copy when it found: {title}", { title: h.titular })} /></a>;
}

const GRAVEDAD = { grave: "Serious", molesto: "Annoying", confirmar: "To be confirmed" } as const;

function Hallazgo({ app, v, h, numero, onChange }: { app: App; v: ExploracionView; h: ExploraHallazgo; numero: number; onChange: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const act = async (f: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try { await f(); onChange(); } catch (e) { setError(e); } finally { setBusy(false); }
  };
  const may = mayActOnCopies(app);
  const donde = v.url && h.ruta?.startsWith("/") ? v.url.replace(/\/$/, "") + h.ruta : v.url;
  return (
    <article className={`caja-xp24 hallazgo-xp24${h.noEs ? " no-es" : ""}`} aria-labelledby={`xp-h-${h.id}`}>
      <CartaExplora clase={h.clase} numero={numero} />
      <Foto app={app.name} pull={v.pull} h={h} />
      <div className="texto">
        <p className="pastillas"><b className={`pastilla-xp24 ${h.gravedad}`}>{t(GRAVEDAD[h.gravedad])}</b><b className="pastilla-xp24">{tn(h.veces, "It saw it {n} time", "It saw it {n} times")}</b>{h.noEs && <b className="pastilla-xp24">{t("Marked as no problem")}</b>}</p>
        <h2 id={`xp-h-${h.id}`}>{h.titular}</h2>
        <p>{h.que}</p>
        <details open={!h.noEs && numero === 1}><summary>{t("To see it yourself")}</summary><ol>{h.pasos.map((p, i) => <li key={i}>{p}</li>)}</ol></details>
        <div className="botones-xp24">
          {h.encargo ? <Link className="et-boton" to={`/ruta?tab=encargos#encargo-${h.encargo}`}>{t("See encargo #{n}", { n: h.encargo })}</Link>
            : may && <button type="button" className="et-boton principal" disabled={busy} onClick={() => act(() => api.encargoDeHallazgo(app.name, v.pull, h.id))}>{t("Create an encargo")}</button>}
          {donde && <a className="et-boton" href={donde} target="_blank" rel="noreferrer">{v.pull === SITIO ? t("Open in the site") : t("Open in the copy")}</a>}
          {may && !h.encargo && <button type="button" className="et-boton" disabled={busy} onClick={() => act(() => api.hallazgoNoEs(app.name, v.pull, h.id, !h.noEs))}>{h.noEs ? t("It is a problem after all") : t("It is no problem")}</button>}
        </div>
        {error ? <ErrorBox error={error} /> : null}
      </div>
    </article>
  );
}

function Resultados({ app, v, e, onChange, otra }: { app: App; v: ExploracionView; e: Exploracion; onChange: () => void; otra: () => void }) {
  // What a person set aside goes last.
  const orden = [...e.hallazgos.filter((h) => !h.noEs), ...e.hallazgos.filter((h) => h.noEs)];
  return (
    <div className="hallados-xp24">
      {e.estado === "fallo" && <div className="alert" role="status">{t("Why: {why}. What it found before is kept.", { why: (e.note ?? "").replace(/\.$/, "") })}</div>}
      <p className="muted">{t("It was asked: {what}", { what: e.objetivo })}</p>
      {orden.map((h, i) => <Hallazgo key={h.id} app={app} v={v} h={h} numero={i + 1} onChange={onChange} />)}
      {(e.funciono.length > 0 || e.falto.length > 0) && (
        <section className="caja-xp24 puede">
          {e.funciono.length > 0 && <><h2>{t("What it tried and worked")}</h2><ul>{e.funciono.map((x, i) => <li key={i}><BolaExplora de="si" color="#2F6B2C" lado={26} /><span>{x}</span></li>)}</ul></>}
          {e.falto.length > 0 && <><h3>{t("What it did not get to try")}</h3><ul className="sencilla">{e.falto.map((x, i) => <li key={i}>{x}</li>)}</ul></>}
        </section>
      )}
      {e.pasos.length > 0 && <details className="caja-xp24"><summary>{tn(e.pasos.length, "{n} step of the exploration", "{n} steps of the exploration")}</summary><Pasos e={e} /></details>}
      <div className="botones-xp24"><button type="button" className="et-boton" onClick={otra}>{t("Explore again")}</button></div>
    </div>
  );
}
