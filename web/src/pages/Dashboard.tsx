import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, envApi, EXAMPLE_URL, type App, type SeccionInicio, session } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { claseDe } from "../components/falla";
import { LluviaDePetalos } from "../components/ambiente";
import { t, tn } from "../i18n";
import { ResumenDelDia, diaCorto, ultimoTablero, useResumen } from "../components/resumen";
import { EsqMosaico } from "../components/esqueleto";
import { HoyAyuda, HoyCorriendo, HoyEsperan, PieDelInicio, necesitanAyuda, useCorriendo } from "../components/hoy";
import { Personalizar } from "../components/personalizar";
import { TarjetaApp, marchita } from "../components/tarjeta-app";
import { Entregas, Visitas, useVisitas } from "../components/visitas-entregas";
import { TARJETAS, completar, useInicio } from "../inicio";
import { anotar } from "../uso";
import { iconos } from "../cotija/Arte";
import { Encabezado24 } from "../cotija/Metricas24";
import { Bloque24, Estado24, Icono24 } from "../cotija/Inicio24";

export { marchita };

type Filtro = "todas" | "vivas" | "marchitas" | "activas" | "fallaron";
const filtros: { id: Filtro; label: string; glifo: ReactNode; tono: string }[] = [
  { id: "todas", label: "All of them", glifo: iconos.boxes, tono: "quieta" },
  { id: "vivas", label: "Healthy ones", glifo: <Icono24 de="bien" />, tono: "ok" },
  { id: "marchitas", label: "Attention", glifo: <Icono24 de="alerta" />, tono: "aviso" },
  { id: "activas", label: "With activity", glifo: iconos.activity, tono: "va" },
  { id: "fallaron", label: "The last one failed", glifo: <Icono24 de="mal" />, tono: "mal" },
];

/** Whether an app matches what was searched: its name, repository or addresses. */
function coincide(a: App, q: string): boolean {
  const s = q.trim().toLowerCase();
  if (!s) return true;
  const urls = (a.status.services ?? []).flatMap((x) => [x.url, x.lanURL]);
  return [a.name, a.repo, ...urls].some((v) => v?.toLowerCase().includes(s));
}

/** How everything is, in one sentence. */
function comoVa(apps: App[], atencion: number, corren?: number): string {
  if (apps.length === 0) return t("Here you will see how your apps are doing.");
  const a = tn(atencion, "One app requires attention", "{n} apps require attention");
  const c = tn(corren ?? 0, "one run is in progress", "{n} runs are in progress");
  if (atencion && corren) return t("{a} and {b}.", { a, b: c });
  if (atencion) return a + ".";
  if (corren) return t("Every app is well and {b}.", { b: c });
  return corren === 0 ? t("Every app is well and nothing is running.") : t("Every app is well.");
}

/**
 * The Apps page, the home, in Cotija v24: how everything is in one sentence under the town, then the blocks each person
 * lays out (Customize): the day's three cards, the apps with their filters and search, and the visits and deliveries,
 * with yesterday's scoreboard when chosen. Only what is urgent stays above whatever was chosen: the environment's
 * warning. The rest of the notices are in the bell.
 */
export function Dashboard() {
  const { data: apps, error, reload } = usePoll(api.apps, [], 10000);
  const corriendo = useCorriendo();
  // The environment report is the cluster's: a computer has none.
  const { data: env } = usePoll(() => (session.cluster ? envApi.report() : Promise.resolve(undefined)), [], 60000);
  const resumen = useResumen();
  const ultimo = ultimoTablero(resumen.data);
  const inicio = useInicio();
  // While Customize is open, the page shows what is being chosen.
  const [borrador, setBorrador] = useState<SeccionInicio[]>();
  const secciones = borrador ?? inicio.secciones;
  const on = (id: string) => secciones.some((s) => s.id === id && s.on);
  const visitas = useVisitas(on("visitas"));
  // The scoreboard: folded into a line beside the day's title, unless chosen unfolded.
  const [marcadorAbierto, setMarcadorAbierto] = useState<boolean>();
  const abierto = marcadorAbierto ?? on("marcador");
  const abrirMarcador = () => {
    setMarcadorAbierto(true);
    requestAnimationFrame(() => document.getElementById("marcador-del-dia")?.scrollIntoView({ block: "nearest" }));
  };

  // Petals fall when an app's live release changes while the page is open.
  const [lluvia, setLluvia] = useState(0);
  const releases = useRef<Map<string, number> | undefined>(undefined);
  useEffect(() => {
    if (!apps) return;
    const now = new Map(apps.map((a) => [a.name, a.status.release ?? 0]));
    const before = releases.current;
    if (before && apps.some((a) => (a.status.release ?? 0) > (before.get(a.name) ?? Infinity))) setLluvia(Date.now());
    releases.current = now;
  }, [apps]);

  const ayuda = apps && necesitanAyuda(apps, ultimo?.board, marchita);
  const conAyuda = new Map(ayuda?.map((x) => [x.app, x]));
  const corre = new Map([...(corriendo?.ahora ?? [])].reverse().map((r) => [r.app, r]));
  const pasa: Record<Filtro, (a: App) => boolean> = {
    todas: () => true, vivas: (a) => !conAyuda.has(a.name), marchitas: (a) => conAyuda.has(a.name),
    activas: (a) => corre.has(a.name), fallaron: (a) => a.lastRun?.status === "failed",
  };

  // The search and the filter live in the address (?q=…&ver=…), so a view can be shared and survives a reload.
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const ver = filtros.find((f) => f.id === params.get("ver"))?.id ?? "todas";
  const poner = (k: string, v: string) => setParams((p) => { if (v) p.set(k, v); else p.delete(k); return p; }, { replace: true });
  // What asks for attention first, then by name; each keeps the flower's color of its place.
  const shown = (apps ?? []).map((a, i) => ({ a, i }))
    .filter(({ a }) => coincide(a, q) && pasa[ver](a))
    .sort((x, y) => Number(conAyuda.has(y.a.name)) - Number(conAyuda.has(x.a.name)) || x.a.name.localeCompare(y.a.name));
  const hay = !!apps && apps.length > 0;

  const abrirAjustes = () => {
    anotar("customize_home");
    setBorrador(completar(inicio.secciones));
  };

  const lista = hay && (
    <Bloque24 key="apps" titulo={t("Apps")}>
      <div className="panel24 filtros24" role="group" aria-label={t("Show")}>
        {filtros.map((f) => {
          const n = apps.filter((a) => coincide(a, q) && pasa[f.id](a)).length;
          if (f.id === "fallaron" && n === 0 && ver !== f.id) return null;
          return (
            <button key={f.id} type="button" aria-pressed={ver === f.id} onClick={() => poner("ver", f.id === "todas" ? "" : f.id)}>
              <i className="ficha24" data-tono={f.tono}>{f.glifo}</i>
              <span>{t(f.label)}</span>
              <b>{n}</b>
            </button>
          );
        })}
      </div>
      <div className="buscar24">
        <h2>{t("All the apps ({n})", { n: apps.length })}</h2>
        <label>
          <Icono24 de="lupa" />
          <input type="search" value={q} placeholder={t("Search apps")} aria-label={t("Search apps")} onChange={(e) => poner("q", e.target.value)} />
        </label>
      </div>
      {q && shown.length > 0 && (
        <p className="coinciden24" role="status">
          {tn(shown.length, "{n} app matches «{q}»", "{n} apps match «{q}»", { q })}
          <button type="button" className="link" onClick={() => poner("q", "")}>{t("Clear the search")}</button>
        </p>
      )}
      {shown.length === 0 ? (
        <div className="panel24 nada24">
          <p>{q ? t("No app matches “{q}”.", { q }) : t("No app here.")}</p>
          <button type="button" onClick={() => setParams({}, { replace: true })}>{t("Show them all")}</button>
        </div>
      ) : (
        <div className="plaza24">
          {shown.map(({ a, i }, n) => <TarjetaApp key={a.id} a={a} color={i} orden={n} q={q} ayuda={conAyuda.get(a.name)} corre={corre.get(a.name)} />)}
        </div>
      )}
    </Bloque24>
  );

  // Each section chosen, in its order. The day's cards share one block while they come one after another, and so do
  // the visits and the deliveries.
  const tarjeta: Record<string, ReactNode> = {
    corriendo: <HoyCorriendo key="corriendo" data={corriendo} />,
    esperan: <HoyEsperan key="esperan" />,
    ayuda: <HoyAyuda key="ayuda" ayuda={ayuda} />,
    visitas: visitas && <Visitas key="visitas" visitas={visitas} />,
    entregas: <Entregas key="entregas" ultimo={ultimo} abrirMarcador={abrirMarcador} />,
  };
  const grupoDe = (id: string) => (TARJETAS.has(id) ? "hoy" : id === "visitas" || id === "entregas" ? "numeros" : id);
  const grupos: { de: string; ids: string[] }[] = [];
  for (const s of secciones) {
    if (!s.on || s.id === "lluvia" || (s.id === "visitas" && !visitas)) continue;
    const de = grupoDe(s.id), antes = grupos[grupos.length - 1];
    if (antes?.de === de) antes.ids.push(s.id);
    else grupos.push({ de, ids: [s.id] });
  }
  const bloques = grupos.map(({ de, ids }) => {
    if (de === "apps") return lista;
    if (de === "marcador") return abierto && <ResumenDelDia key="marcador" resumen={resumen} />;
    if (de === "hoy") return <Bloque24 key={ids[0]} titulo={t("Summary of the day")}><div className={`hoy24 de${ids.length}`}>{ids.map((id) => tarjeta[id])}</div></Bloque24>;
    return (
      <Bloque24 key={ids[0]} titulo={ids.length > 1 ? t("Visits and deliveries") : ids[0] === "visitas" ? t("Visits") : t("Deliveries")}>
        <div className={`panel24 numeros-inicio24 de${ids.length}`}>{ids.map((id) => tarjeta[id])}</div>
      </Bloque24>
    );
  });

  const clase = claseDe(error);
  return (
    <>
      {on("lluvia") && <LluviaDePetalos cuando={lluvia} />}
      <Encabezado24 icon={<Icono24 de="house" />} trail={t("General panel")} title={t("Apps")} flags={Math.min(apps?.length ?? 0, 3)} motivo="globos">
        <p data-listo={apps ? "" : undefined}>{apps ? comoVa(apps, ayuda?.length ?? 0, corriendo?.ahora.length) : error ? t("The list of apps could not be read.") : t("Asking for your apps…")}</p>
      </Encabezado24>
      {borrador && (
        <Personalizar lista={borrador} poner={setBorrador} vista={inicio.vista} guardado={inicio.aplicar} cerrar={() => setBorrador(undefined)} />
      )}
      {env && env.overall !== "ok" && (
        <Link to="/environment" className="panel24 aviso24" data-tono={env.overall === "warning" ? "aviso" : "mal"}>
          <span className="ficha24" data-tono={env.overall === "warning" ? "aviso" : "mal"}><Icono24 de="alerta" />{t("Environment")}</span>
          <span>{env.summary}</span>
          <span className="seguir24">{t("View details →")}</span>
        </Link>
      )}
      {hay && (
        <div className="barra-hoy24">
          <h2>{t("Today in the team")}</h2>
          {ultimo && (ultimo.board.runs > 0 || ultimo.board.releases > 0) && (
            <button type="button" className="link inicio-ayer" aria-expanded={abierto} aria-controls="marcador-del-dia" onClick={() => setMarcadorAbierto(!abierto)}>
              {diaCorto(ultimo.day)}: {tn(ultimo.board.runs, "{n} run", "{n} runs")}, {tn(ultimo.board.failed, "{n} failed", "{n} of them failed")} <span aria-hidden="true">{abierto ? "▾" : "▸"}</span>
            </button>
          )}
          {!session.demo && <button type="button" className="personalizar24" aria-haspopup="dialog" onClick={abrirAjustes}><Icono24 de="ajustes" />{t("Customize")}</button>}
        </div>
      )}
      {apps && <ErrorBox error={error} />}
      {/* Opened from its line while it is not one of the chosen sections: right under it. */}
      {hay && abierto && !on("marcador") && <ResumenDelDia resumen={resumen} plegar={() => setMarcadorAbierto(false)} />}
      {!apps && !error && <EsqMosaico cabeza={false} franja />}
      {!apps && !!error && (
        <Estado24 planta="flor"
          titulo={clase === "unreachable" ? t("The connection was lost") : clase === "forbidden" ? t("You need permission") : t("The list could not be loaded")}
          acciones={<>
            <button type="button" className="solido24" onClick={reload}>{t("Try again")} <Icono24 de="flecha" /></button>
            {clase === "forbidden" ? <Link className="hueco24" to="/members">{t("See the members")} <Icono24 de="flecha" /></Link>
              : session.operator && clase !== "unreachable" && <Link className="hueco24" to="/registro">{t("See the technical log")} <Icono24 de="flecha" /></Link>}
          </>}>
          <p>{clase === "unreachable" ? t("The server could not be asked. Nothing was changed. Check your connection and try again.")
            : clase === "forbidden" ? t("This account cannot see the apps. Ask an administrator for access.") : t("The server answered with an error.")}</p>
          <details><summary>{t("Technical details")}</summary><code>{error instanceof Error ? error.message : String(error)}</code></details>
        </Estado24>
      )}
      {apps && apps.length === 0 && (
        <Estado24 planta="hojas" titulo={t("Your first app")}
          acciones={session.role === "admin" && <Link to="/new" className="solido24">{t("Create an app")} <Icono24 de="flecha" /></Link>}>
          <p>{session.role === "admin" ? t("Connect the first repository to begin.") : t("No apps yet. An administrator of your organization creates them.")}</p>
          {session.role === "admin" && <p className="nota24">{t("Nothing of your own to deploy yet?")} <a href={EXAMPLE_URL} target="_blank" rel="noreferrer">{t("Copy the example to your GitHub account")}</a>{t(", then choose your copy in New app.")}</p>}
        </Estado24>
      )}
      {hay && bloques}
      {hay && <PieDelInicio board={ultimo?.board} abrirMarcador={abrirMarcador} />}
    </>
  );
}
