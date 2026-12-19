// The day's three cards on the home page, of the same size: In progress, Waits
// for your review and Needs attention, each with what is first in full and a
// few more lines that lead where the thing is. On a phone they stack. Then, at
// the page's foot, one quiet line of links.
import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, duration, session, timeAgo, type App, type DayBoard, type RunNow, type Step } from "../api";
import { locale, t, tn } from "../i18n";
import { usePoll } from "./ui";
import { Hueso } from "./esqueleto";
import { Icono24, Seguir24 } from "../cotija/Inicio24";
import { iconos } from "../cotija/Arte";
import { porMandar, textoMandar } from "./seguridad-agente";

/** The steps in the order they run: by how deep each is in what it waits for, then by name. */
export function enOrden(steps: Step[]): Step[] {
  const por = new Map(steps.map((s) => [s.id, s]));
  const hondo = new Map<string, number>();
  const de = (id: string, camino: Set<string>): number => {
    const ya = hondo.get(id);
    if (ya !== undefined) return ya;
    if (camino.has(id)) return 0; // a loop would be the plan's mistake; it does not hang the page
    camino.add(id);
    const deps = (por.get(id)?.dependsOn ?? []).filter((d) => por.has(d));
    const v = deps.length ? 1 + Math.max(...deps.map((d) => de(d, camino))) : 0;
    hondo.set(id, v);
    return v;
  };
  return [...steps].sort((a, b) => de(a.id, new Set()) - de(b.id, new Set()) || a.id.localeCompare(b.id));
}

/** How many things a card shows; the rest are counted. */
const LINEAS = 3;

/** One thing of a card: where it leads, what it is and what about it, and the words of its link. */
interface Cosa { a: string; que: ReactNode; detalle: ReactNode; seguir: string; title?: string }

/** A card of the day: its mark and title (and how many, when more than one), the first thing in full, then the others in a line each. */
function Tarjeta({ id, glifo, titulo, cosas, total, calma }: { id: string; glifo: ReactNode; titulo: string; cosas?: Cosa[]; total?: number; calma: ReactNode }) {
  const n = total ?? cosas?.length;
  const primera = cosas?.[0];
  return (
    <section className={`panel24 tarjeta24 hoy-${id}`} aria-labelledby={`hoy-${id}-t`} data-cuenta={n}>
      <header>
        <i className="mark24">{glifo}</i>
        <h3 id={`hoy-${id}-t`}>{titulo}</h3>
        {n !== undefined && n > 1 && <b className="hoy-cifra">{n}</b>}
      </header>
      {!cosas ? <div aria-hidden="true">{[86, 64].map((w) => <Hueso key={w} className="esq-renglon" w={`${w}%`} />)}</div> : !primera ? calma : (
        <>
          <Link className="cosa24" to={primera.a} title={primera.title}>
            <span className="que24">{primera.que}</span>
            <span className="detalle24">{primera.detalle}</span>
            <Seguir24>{primera.seguir}</Seguir24>
          </Link>
          {cosas.length > 1 && (
            <ul>
              {cosas.slice(1, LINEAS).map((c) => (
                <li key={c.a}><Link to={c.a} title={c.title}><span className="que24">{c.que}</span><span className="detalle24">{c.detalle}</span></Link></li>
              ))}
            </ul>
          )}
          {cosas.length > LINEAS && <p className="hoy-mas">{tn(cosas.length - LINEAS, "and {n} more", "and {n} more")}</p>}
        </>
      )}
    </section>
  );
}

/** What ended last, in words. */
function loUltimo(r: RunNow): string {
  return r.status === "succeeded" ? t("{app}: run {n} passed", { app: r.app, n: r.id })
    : r.status === "failed" ? t("{app}: run {n} failed", { app: r.app, n: r.id })
      : t("{app}: run {n} was cancelled", { app: r.app, n: r.id });
}

/** The runs queued or running, read again every few seconds while there are some, more calmly while all is quiet. */
export function useCorriendo() {
  const [vivo, setVivo] = useState(false);
  const { data } = usePoll(api.corriendo, [vivo], vivo ? 5000 : 15000);
  useEffect(() => { if (data) setVivo(data.ahora.length > 0); }, [data]);
  return data;
}

/** Where a run is: the step at hand, how many at once, or why it waits. */
export function enQueVa(run: RunNow): string {
  const ahora = enOrden(run.steps ?? []).filter((s) => s.status === "running");
  return ahora.length > 1 ? tn(ahora.length, "{n} step in parallel", "{n} steps in parallel")
    : ahora.length ? ahora[0].id
      : run.status === "queued" ? t("Waiting for its turn") : t("Between steps");
}

/** In progress: each run going on, its step and for how long. */
export function HoyCorriendo({ data }: { data?: { ahora: RunNow[]; recientes: RunNow[] } }) {
  const ultimo = data?.recientes[0];
  return (
    <Tarjeta id="corriendo" glifo={iconos.activity} titulo={t("In progress")}
      cosas={data?.ahora.map((run) => {
        const ahora = enOrden(run.steps ?? []).filter((s) => s.status === "running");
        const desde = ahora.map((s) => s.startedAt).filter((x): x is string => !!x).sort()[0] ?? run.startedAt ?? run.createdAt;
        return { a: `/apps/${run.app}/runs/${run.id}`, que: `${run.app} · #${run.id}`, detalle: `${enQueVa(run)} · ${duration(desde)}`,
          seguir: t("Follow the run"), title: ahora.map((s) => s.id).join(", ") || undefined };
      })}
      calma={(
        <div className="calma24">
          <p>{t("All quiet.")}</p>
          {ultimo && (
            <p>{t("Last:")} <Link to={`/apps/${ultimo.app}/runs/${ultimo.id}`}>{loUltimo(ultimo)}</Link> · {timeAgo(ultimo.finishedAt ?? ultimo.createdAt)}</p>
          )}
        </div>
      )} />
  );
}

/** Waits for your review: a vulnerability that affects apps first (encargo 170), with its single option and total cost; then
 * what each app's work board has on your turn, each a door to that board. */
export function HoyEsperan() {
  const { data } = usePoll(() => api.mesaCounts().catch(() => []), [], 60000);
  const { data: avisos } = usePoll(() => (session.role !== "guest" ? api.avisosSeguridad().catch(() => []) : Promise.resolve([])), [], 5 * 60000);
  const seg = porMandar(avisos).filter((a) => a.puede);
  const apps = (data ?? []).filter((c) => c.you > 0).sort((a, b) => b.you - a.you || a.app.localeCompare(b.app));
  return (
    <Tarjeta id="esperan" glifo={<Icono24 de="rama" />} titulo={t("Waits for your review")}
      total={data && seg.length + apps.reduce((n, c) => n + c.you, 0)}
      cosas={data && [
        ...seg.map((a): Cosa => ({ a: `/seguridad#aviso-${a.id}`, que: a.paquete, detalle: textoMandar(a), seguir: t("Review the advisory"), title: a.resumen ?? a.aviso })),
        ...apps.map((c): Cosa => ({ a: `/apps/${c.app}/mesa`, que: c.app, detalle: tn(c.you, "{n} thing on your turn", "{n} things on your turn"), seguir: t("Open its work board") })),
      ]}
      calma={<div className="calma24"><p>{t("Nothing waits for you.")}</p></div>} />
  );
}

/** An app that needs help, and why: in the order a person would look. */
export interface Ayuda { app: string; por: string; a: string }

/** The apps that need a hand: withered (a check down, or failing workloads), their last release failed, or none of yesterday's runs passed. */
export function necesitanAyuda(apps: App[], board: DayBoard | undefined, marchita: (a: App) => boolean): Ayuda[] {
  const out: Ayuda[] = [];
  const ya = new Set<string>();
  const poner = (x: Ayuda) => { if (!ya.has(x.app)) { ya.add(x.app); out.push(x); } };
  for (const a of apps) {
    if (marchita(a)) poner({ app: a.name, por: a.down?.length ? t("down: {checks}", { checks: a.down.join(", ") }) : t("its workloads are failing"), a: `/apps/${a.name}` });
  }
  for (const a of apps) {
    if (a.lastRun?.deploy && a.lastRun.status === "failed") poner({ app: a.name, por: t("its last release failed"), a: `/apps/${a.name}/runs/${a.lastRun.id}` });
  }
  const conocidas = new Set(apps.map((a) => a.name));
  for (const d of board?.apps ?? []) {
    if (d.runs > 0 && d.failed === d.runs && conocidas.has(d.app)) poner({ app: d.app, por: t("0% of its runs passed yesterday"), a: `/apps/${d.app}/runs` });
  }
  return out;
}

/** Needs attention: the apps in trouble, each with its reason and a way to it. */
export function HoyAyuda({ ayuda }: { ayuda?: Ayuda[] }) {
  return (
    <Tarjeta id="ayuda" glifo={<Icono24 de="alerta" />} titulo={t("Requires attention")}
      cosas={ayuda?.map((x) => ({ a: x.a, que: x.app, detalle: x.por, seguir: t("See what happened") }))}
      calma={<div className="calma24"><p>{t("Every app is well.")}</p></div>} />
  );
}

/** The quiet line at the foot: the week's visitors (to Numbers), yesterday's releases (opens the scoreboard), the Mercado. */
export function PieDelInicio({ board, abrirMarcador }: { board?: DayBoard; abrirMarcador: () => void }) {
  const { data: visitas } = usePoll(() => api.visitsSummary().catch(() => undefined), [], 300000);
  const v = visitas?.configured ? visitas : undefined;
  return (
    <nav className="inicio-pie" aria-label={t("More numbers")}>
      <Link to="/numeros">
        {v ? tn(v.current.visitors, "{n} visitor in the last {days} days", "{n} visitors in the last {days} days", { n: v.current.visitors.toLocaleString(locale), days: v.days }) : t("Numbers")} ▸
      </Link>
      {board && board.releases > 0 && (
        <button type="button" className="link" onClick={abrirMarcador}>
          {t("{n} of {total} releases healthy", { n: board.healthy, total: board.releases })} ▸
        </button>
      )}
      {session.operator && session.mercado && (
        <Link to="/mercado" title={t("Pages without code for people who don't program live in the Mercado.")}>{t("Mercado")} ▸</Link>
      )}
    </nav>
  );
}
