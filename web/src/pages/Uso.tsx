import { cloneElement, useState, type ReactElement, type SVGProps } from "react";
import { Link } from "react-router-dom";
import { api, session, timeAgo, type PaginaUso, type UsoView } from "../api";
import { lang, t, tn } from "../i18n";
import { iconos } from "../cotija/Arte";
import { colores24, Encabezado24, PeriodError } from "../cotija/Metricas24";
import "../cotija/uso24.css";
import { ErrorBox } from "../components/ui";
import { usePeriod } from "../components/usePeriod";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { DESCONOCIDA, type Accion } from "../uso";
import { EtapasUso } from "../components/uso-etapas";

/** The book's page on the use, in the reader's language. */
const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/guide/uso/" : "https://learn.rendimiento.ai/guide/uso/";

/** A page's name for people, from its route pattern (the pattern itself when it has none). */
function nombre(ruta: string): string {
  const n: Record<string, string> = {
    "/": t("Apps"), "/new": t("New app"), "/mercado": t("Mercado"), "/mercado/nuevo": t("A new Mercado page"), "/mercado/:app": t("A Mercado page"),
    "/environment": t("Environment"), "/environment/llaves": t("Keys and settings"), "/infraestructura": t("Infrastructure"), "/infraestructura/nodos/:nombre": t("A node"), "/universe": t("Universe"), "/universe/requests/:id": t("A request"), "/services": t("Services"),
    "/addons": t("Add-ons"), "/addons/:name": t("An add-on"), "/problems": t("Problems"), "/integrar": t("To merge"), "/ruta": t("Ruta"), "/bitacora": t("Bitácora"),
    "/senales": t("Señales de vida"), "/ia": t("AI"), "/buzon": t("Comments"), "/escribir": t("Write to the team"), "/members": t("Members"), "/accesos/permisos": t("Permissions"), "/cuentas": t("Your accounts"), "/registro": t("Technical log"), "/seguridad": t("Security"), "/instalacion": t("The first administrators"),
    "/services/:ns/:name": t("A service"), "/apps/:name": t("An app"), "/apps/:name/:tab": t("A tab of an app"),
    "/apps/:name/runs/:id": t("A run"), "/uso": t("Use of the interface"), "/numeros": t("Numbers"), [DESCONOCIDA]: t("A page that does not exist"),
  };
  return n[ruta] ?? ruta;
}

/** An action's name for people. */
function accion(a: string): string {
  const n: Record<Accion, string> = {
    build_now: t("Build now"), retry: t("Retry a run"), cancel_run: t("Cancel a run"), merge: t("Merge this branch"),
    dismiss_problem: t("Dismiss a problem"), ask_agent: t("Ask the agent why it failed"), select_step: t("Open a step"),
    switch_theme: t("Switch day and night"), switch_language: t("Switch the language"), rollback: t("Roll back"),
    customize_home: t("Open Customize home"), save_home: t("Save the home page"),
    talk_entry: t("Talk an entry over"), make_encargos: t("Make encargos from a conversation"),
    open_glance: t("Open an app's glance"), open_board: t("Open an app's work board"), open_runs: t("Open an app's runs"),
    open_roads: t("Open an app's roads"), open_open: t("Open an app's open branches"), open_merging: t("Open an app's merging numbers"), open_releases: t("Open an app's releases"), open_services: t("Open an app's services"),
    open_reliability: t("Open an app's reliability"), open_visits: t("Open an app's visits"), open_notebook: t("Open an app's notebook"),
    open_settings: t("Open an app's settings"),
  };
  return n[a as Accion] ?? a;
}

const segundos = (ms: number) => `${(ms / 1000).toLocaleString(lang === "es" ? "es-MX" : "en-US", { maximumFractionDigits: 1 })} s`;

/** The share of a page's measured views that took 2 s or more. */
const lentas = (p: PaginaUso) => (p.medidas ? (p.cubetas[3] + p.cubetas[4]) / p.medidas : 0);

/**
 * The longest common path, estimated from the moves: from the most common first page, the most common next
 * page each time, while it is still a common move. The same people need not have walked all of it.
 */
function camino(v: UsoView): { paginas: string[]; veces: number } | undefined {
  const pasos = v.pasos.filter((p) => p.desde !== p.hacia);
  const inicio = pasos.filter((p) => p.desde === "").sort((a, b) => b.veces - a.veces)[0];
  if (!inicio) return undefined;
  const paginas = [inicio.hacia];
  let veces = inicio.veces;
  while (paginas.length < 8) {
    const aqui = paginas[paginas.length - 1];
    const salen = pasos.filter((p) => p.desde === aqui);
    const total = salen.reduce((s, p) => s + p.veces, 0);
    const sig = salen.filter((p) => !paginas.includes(p.hacia)).sort((a, b) => b.veces - a.veces)[0];
    // A next page counts when it is at least 2 moves and a fifth of those leaving this page.
    if (!sig || sig.veces < 2 || sig.veces < total / 5) break;
    paginas.push(sig.hacia);
    veces = Math.min(veces, sig.veces);
  }
  return paginas.length >= 3 ? { paginas, veces } : undefined;
}

type Icono = ReactElement<SVGProps<SVGSVGElement>>;
const trazo = { xmlns: "http://www.w3.org/2000/svg", viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 2, strokeLinecap: "round", strokeLinejoin: "round" } as const;
/** Two more Lucide icons (notebook and eye), for an app and a run on the path's tiles. */
const cuaderno = <svg {...trazo}><path d="M2 6h4M2 10h4M2 14h4M2 18h4M16 2v20" /><rect width="16" height="20" x="4" y="2" rx="2" /></svg>;
const ojo = <svg {...trazo}><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" /><circle cx="12" cy="12" r="3" /></svg>;

/** The icon of a page's section, for its tile. */
function icono(ruta: string): Icono {
  if (ruta.startsWith("/apps/:name/runs")) return ojo;
  if (ruta.startsWith("/apps/")) return cuaderno;
  const n: Record<string, Icono> = {
    "/": iconos.boxes, "/new": iconos.sprout, "/ia": iconos.bot, "/universe": iconos.orbit, "/services": iconos.network, "/addons": iconos.server, "/infraestructura": iconos.server,
    "/environment": iconos.sun, "/ruta": iconos["book-open"], "/bitacora": iconos["book-open"], "/members": iconos["shield-check"], "/problems": iconos["bell-ring"], "/uso": iconos.users,
  };
  return n[ruta] ?? n[`/${ruta.split("/")[1]}`] ?? iconos.activity;
}

const tintas = ["#224f98", "#127366", "#ac4828", "#793d84"];

/** A Cotija tile (the frame of cotija/Arte's azulejos) around a page's icon. */
function Azulejo({ ruta, i }: { ruta: string; i: number }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 64 64" className="azulejo24" style={{ color: tintas[i % 4] }}>
      <rect x="3" y="3" width="58" height="58" rx="10" fill="#fffbec" stroke="currentColor" strokeWidth="2.6" />
      <rect x="8" y="8" width="48" height="48" rx="7" fill="none" stroke="currentColor" strokeWidth="1.2" />
      {[0, 90, 180, 270].map((g) => (
        <g key={g} transform={`rotate(${g} 32 32)`}>
          <path d="M8 9Q23 4 19 13Q11 21 8 9M9 8Q4 23 13 19Q21 11 9 8" fill="currentColor" />
          <path d="m32 4 5 5-5 5-5-5z" fill="#eca326" stroke="currentColor" strokeWidth="1" />
          <circle cx="13" cy="13" r="2.7" fill="#ffce55" />
          <circle cx="22" cy="12" r="1.6" fill="currentColor" />
          <circle cx="42" cy="12" r="1.6" fill="currentColor" />
        </g>
      ))}
      {cloneElement(icono(ruta), { x: 17, y: 17, width: 30, height: 30 })}
    </svg>
  );
}

/** One list: each row its name, its number and, under both, a bar for its share. */
function Barras({ title, caption, rows, empty }: { title: string; caption: string; rows: { key: string; label: string; n: number; value: string; title?: string }[]; empty: string }) {
  const max = Math.max(...rows.map((r) => r.n), 1);
  return (
    <section className="panel24 vis-top filas24">
      <small>{caption}</small>
      <h2>{title}</h2>
      {rows.length === 0 ? <p className="small muted">{empty}</p> : (
        <table>
          <tbody>
            {rows.map((r, i) => (
              <tr key={r.key} title={r.title}>
                <td>
                  {r.label}
                  <i aria-hidden="true"><em style={{ width: `${(r.n / max) * 100}%`, background: colores24[i % 6] }} /></i>
                </td>
                <td className="num uso-valor">{r.value}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

/**
 * How rendimiento's own interface is used, for the platform's administrators: over 7, 14 or 30 days the longest
 * common path, the pages most opened, the slowest to show their data, the moves, the actions and the stages; and,
 * last, what is noted and the button that pauses it. Over the town flies one monarch for each page of that path.
 */
export function UsoPage() {
  const [dias, setDias] = useState(14);
  const { data, error, setData, reload } = usePeriod(dias, api.uso);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const cambiar = async (on: boolean) => {
    setBusy(true);
    setErr(undefined);
    try {
      const v = await api.putUso(on, dias);
      session.uso = v.encendido;
      setData(v);
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  const fmt = (n: number) => n.toLocaleString(lang === "es" ? "es-MX" : "en-US");
  const vacio = t("Nothing yet: the numbers appear as people use the interface.");
  const medidas = (data?.paginas ?? []).filter((p) => p.medidas > 0);
  const lentasPrimero = [...medidas].sort((a, b) => b.msTotal / b.medidas - a.msTotal / a.medidas).slice(0, 10);
  const c = data ? camino(data) : undefined;
  const vistas = (ruta: string) => data?.paginas.find((p) => p.ruta === ruta)?.vistas;
  return (
    <div className="uso24">
      <Encabezado24 motivo="monarcas" icon={iconos.users} trail={<>{t("Apps")} · {t("Numbers")} · {t("Usage")}</>} title={t("Use of the interface")} flags={c ? c.paginas.length : 0}>
        <p>{t("Follow the busiest paths and find where the data takes long to show.")}</p>
      </Encabezado24>
      <section className="rango24 tool24">
        <div>
          <h2>{t("How rendimiento is used")}</h2>
          <small>
            {data && <>{data.encendido ? t("Measuring") : t("Paused: these are the earlier totals")} · </>}
            {t("Totals per day, without names")}
          </small>
        </div>
        <div className="choose24" role="group" aria-label={t("Time range")}>
          {[7, 14, 30].map((d) => (
            <button key={d} disabled={busy} aria-pressed={dias === d} onClick={() => setDias(d)}>{tn(d, "{n} day", "{n} days")}</button>
          ))}
        </div>
      </section>
      {!!error && <PeriodError error={error} reload={reload} />}
      {!data && !error && (
        <Esqueleto className="stack">
          <Hueso h={166} r={18} />
          <div className="split24">{Array.from({ length: 4 }, (_, i) => <Hueso key={i} h={300} r={18} />)}</div>
        </Esqueleto>
      )}
      {data && (
        <>
          <section className="panel24 camino24">
            <small>{t("The longest common path")} · {t("an estimate")}</small>
            {c ? (
              <>
                <ol className={`uso-camino${c.paginas.length > 4 ? " largo" : ""}`}>
                  {c.paginas.map((p, i) => {
                    const n = vistas(p);
                    return <li key={p}><Azulejo ruta={p} i={i} /><div><b>{nombre(p)}</b>{n !== undefined && <small>{tn(n, "opened {n} time", "opened {n} times")}</small>}</div></li>;
                  })}
                </ol>
                <p className="uso-nota">
                  {tn(c.paginas.length - 1, "{n} click from the first page to the last", "{n} clicks from the first page to the last")}.{" "}
                  {tn(c.veces, "Its least common move was made {n} time.", "Its least common move was made {n} times.")}{" "}
                  {t("Made by following the most common next page from each one: the same people need not have walked all of it.")}{" "}
                  {t("Over the town flies one monarch for each page of this path.")}
                </p>
              </>
            ) : (
              <p className="uso-nota">{t("No common path yet: it appears once people walk at least three pages the same way. The monarchs arrive with it.")}</p>
            )}
          </section>
          <div className="split24 filas24-todas">
            <Barras title={t("Most opened pages")} caption={t("Popularity")} empty={vacio}
              rows={data.paginas.slice(0, 12).map((p) => ({ key: p.ruta, label: nombre(p.ruta), n: p.vistas, value: fmt(p.vistas), title: p.ruta }))} />
            <Barras title={t("Where is the wait longest?")} caption={t("Average time to data")} empty={t("No times yet: they appear as people open the pages that are measured.")}
              rows={lentasPrimero.map((p) => ({
                key: p.ruta, label: nombre(p.ruta), n: p.msTotal / p.medidas, value: segundos(p.msTotal / p.medidas),
                title: t("{avg} on average · {slow}% took 2 s or more · {n} measured", { avg: segundos(p.msTotal / p.medidas), slow: Math.round(lentas(p) * 100), n: fmt(p.medidas) }),
              }))} />
            <Barras title={t("Most common moves")} caption={t("From page to page")} empty={vacio}
              rows={data.pasos.filter((p) => p.desde !== "").slice(0, 12).map((p) => ({ key: `${p.desde} ${p.hacia}`, label: `${nombre(p.desde)} › ${nombre(p.hacia)}`, n: p.veces, value: fmt(p.veces) }))} />
            <Barras title={t("Actions used most")} caption={t("Buttons")} empty={t("No actions yet.")}
              rows={data.acciones.slice(0, 12).map((a) => ({ key: `${a.ruta} ${a.accion}`, label: `${accion(a.accion)} · ${nombre(a.ruta)}`, n: a.veces, value: fmt(a.veces) }))} />
          </div>
          {medidas.length > 0 && (
            <section className="panel24 tiempos24">
              <small>{t("How fast the interface is")}</small>
              <h2>{t("Time to data, page by page")}</h2>
              <table className="met-tabla">
                <thead><tr><th>{t("Page")}</th><th>{t("Average")}</th><th>{t("2 s or more")}</th><th>{t("Measured")}</th></tr></thead>
                <tbody>
                  {medidas.map((p) => (
                    <tr key={p.ruta}><td data-label={t("Page")}>{nombre(p.ruta)}</td><td data-label={t("Average")}>{segundos(p.msTotal / p.medidas)}</td><td data-label={t("2 s or more")}>{Math.round(lentas(p) * 100)}%</td><td data-label={t("Measured")}>{fmt(p.medidas)}</td></tr>
                  ))}
                </tbody>
              </table>
              <p className="uso-nota">{t("From the moment the address changes until the page's data is on screen. Measured on Apps, an app, a run, the Universe, a request, Environment and this page; the others count their visits only.")}</p>
            </section>
          )}
        </>
      )}
      {/* The stages: what each release that changed the interface did to the clicks (decision 197). */}
      <EtapasUso dias={dias} />
      {data && (
        <>
          <section className="panel24 uso-que" data-listo="">
            <small>
              <span className={`badge ${data.encendido ? "ok" : ""}`}>{data.encendido ? t("on") : t("off")}</span>
              {data.updatedBy && <> {t("Changed by {who}, {when}.", { who: data.updatedBy, when: timeAgo(data.updatedAt ?? "") })}</>}
            </small>
            <h2>{data.encendido ? t("The interface notes how it is used.") : t("Turned off: the interface sends nothing.")}</h2>
            <p>{t("How people move through rendimiento's own pages, so clicks can be taken away where they cost the most. Only totals per day, kept here for 90 days: never who.")}{" "}
              <a href={LIBRO} target="_blank" rel="noreferrer">{t("More in the book")}</a></p>
            <div className="uso-columnas">
              <div>
                <strong>{t("What is noted")}</strong>
                <ul className="small">
                  <li>{t("The page opened, by its kind (“a run”), never its address: no app's name, no run's number.")}</li>
                  <li>{t("The page it came from, the same way.")}</li>
                  <li>{t("How long the page took to show its data, on the pages that say when their data is in.")}</li>
                  <li>{t("The main buttons used, by a fixed name (“Build now”, “Retry a run”).")}</li>
                </ul>
              </div>
              <div>
                <strong>{t("What is never noted")}</strong>
                <ul className="small">
                  <li>{t("Who: no account, no session, no address of the computer.")}</li>
                  <li>{t("Anything typed, and what the pages show.")}</li>
                  <li>{t("Anything from a read-only demo.")}</li>
                </ul>
              </div>
            </div>
            <ErrorBox error={err} />
            <button type="button" role="switch" aria-checked={data.encendido} className="medir24" disabled={busy} onClick={() => cambiar(!data.encendido)}>
              {data.encendido ? t("Pause measuring") : t("Resume measuring")}
              {iconos.activity}
            </button>
          </section>
          <p className="small muted tambien24">{t("Also in")} <Link to="/members">{t("Members")}</Link>{" · "}<Link to="/senales">{t("Señales de vida")}</Link></p>
        </>
      )}
    </div>
  );
}
