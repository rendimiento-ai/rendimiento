import { lazy, Suspense, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { LoQueCorre } from "../components/lo-que-corre";
import { addonsApi, api, appSecretNames, duration, isLibrary, session, subscribe, timeAgo, universeApi, type App, type AppAccess, type AutoEncargo, type BranchKind, type DesvioCampo, type GitOpsForma, type GitOpsMode, type GitOpsVista, type LugarGitOps, type MemberRole, type PasoAmbiente, type PlanGit, type Release, type ReleasePolicy, type ReleaseSignature, type ReleaseTask, type ReleaseTest, type RenovateGitVista, type Run } from "../api";
import { memberRoleLabel } from "./Members";
import { autoEncargoName } from "./IA";
import { PeldanosAjustes } from "../components/peldanos";
import { ErrorBox, PhaseBadge, ResourceTree, RunBadge, Switch, usePoll } from "../components/ui";
import { Sello, selloDeVersion } from "../components/sello";
import { fmtPct, ReliabilityTab } from "../components/reliability";
import { VisitsTab } from "../components/visits";
import { CaminosTab } from "../components/caminos-tab";
import { AbiertasTab } from "../components/abiertas-tab";
import { IntegracionTab } from "../components/integracion-tab";
import { mayActOnCopies } from "../components/copias";
import { LibretaTab } from "../components/libreta";
import { tecnicoPrimero, Vistazo } from "../components/vistazo";
import { MesaTab } from "../components/mesa";
import { LoUltimo, Rama, VerifyBadge, verifyBadge } from "../components/lo-ultimo";
import { branchURL, forjaOf, repoURL } from "../forja";
import { anotar, type Accion } from "../uso";
import { AppProblems } from "./Problems";
import { Falla, NoExiste } from "../components/falla";
import { ArbolGit, FormaCampos, lugaresLimpios, PromoverGit, SolicitudesGit } from "../components/gitops-formas";
import { outsideWhy } from "../components/barda";
import { LluviaDePetalos } from "../components/ambiente";
import { t, tn } from "../i18n";
import { EsqBloques, EsqCosa, Esqueleto, Hueso } from "../components/esqueleto";
import { useConexion } from "../conexion";
import { apagado, PorQueApagado } from "../components/conexion-aviso";
import { BuildNow, puedeConstruir } from "../components/construir";
import { EvidenciaFallo } from "../components/evidencia";
import { MedidaDeLaApp } from "../components/medida";
import { NodosDeLaApp } from "../components/nodos";
import { matchesRun, PorRama } from "../components/por-rama";
import { AvisoProteccion, RepositorioProteccion } from "../components/proteccion";
import { SeguridadApp } from "../components/seguridad";
import { Secciones24 } from "../cotija/Marco";
import { G24, Loza24, Volver24, type Glifo24 } from "../cotija/Piezas24";
import { Pueblo, type Motivo } from "../cotija/Pueblo";
import "../cotija/una-app24.css";

const Explorar = lazy(() => import("./Explorar").then((m) => ({ default: m.Explorar })));

// The app's sections, each at its own address (/apps/<name>/<id>), so every link that ever pointed at one still does.
const tabs = [
  { id: "", label: "At a glance" }, // labels are translated where shown
  { id: "mesa", label: "Work board" },
  { id: "runs", label: "Runs" },
  { id: "caminos", label: "Roads" },
  { id: "abiertas", label: "Open branches" },
  { id: "integracion", label: "Merging" },
  { id: "releases", label: "Releases" },
  { id: "overview", label: "Services" },
  { id: "reliability", label: "Reliability" },
  { id: "visits", label: "Visits" },
  { id: "explorar", label: "Explore" },
  { id: "libreta", label: "Notebook" },
  { id: "settings", label: "Settings" },
] as const;
type Seccion = (typeof tabs)[number]["id"];

/**
 * The six tabs over those sections (decision 194, with the work board on its own as Cotija v24 draws it): Today (the
 * glance), the work board, Deliveries (runs, roads, open branches, merging, releases), Live (services, reliability,
 * visits), the notebook and settings. A tab with sections opens the one last seen in it on this device (Deliveries
 * opens on Runs the first time), and each section is noted in the interface's use. Over each, the town has its own
 * scene: `motivo`.
 */
const grupos: { id: string; label: string; caption: string; icon: Glifo24; mark: string; motivo: Motivo; secciones: Seccion[] }[] = [
  { id: "hoy", label: "Today", caption: "How the app is doing", icon: "sun", mark: "maiz-pz24", motivo: "serenata", secciones: [""] },
  { id: "mesa", label: "Work board", caption: "Branches and encargos", icon: "tablero", mark: "nopal-pz24", motivo: "telares", secciones: ["mesa"] },
  { id: "entregas", label: "Deliveries", caption: "Tests and deployments", icon: "box", mark: "orbit", motivo: "papalote", secciones: ["runs", "caminos", "abiertas", "integracion", "releases", "explorar"] },
  { id: "envivo", label: "Running live", caption: "Metrics and services", icon: "activity", mark: "nopal-pz24", motivo: "faroles", secciones: ["overview", "reliability", "visits"] },
  { id: "libreta", label: "Notebook", caption: "Notes about this app", icon: "libreta", mark: "bot", motivo: "rollos", secciones: ["libreta"] },
  { id: "ajustes", label: "Settings", caption: "How it is set up", icon: "gear", mark: "arena-app24", motivo: "engranes", secciones: ["settings"] },
];
/** What each section of a tab is for, under its name, and its drawing. */
const partes: Partial<Record<Seccion, { de: Glifo24; color: "maiz" | "anil" | "nopal" | "rosa" | "teja"; caption?: string }>> = {
  runs: { de: "play", color: "nopal", caption: "What ran and how it went" },
  caminos: { de: "caminos", color: "anil", caption: "Each branch, step by step" },
  abiertas: { de: "pull", color: "rosa", caption: "Changes to review" },
  integracion: { de: "mezcla", color: "teja", caption: "Conflicts and turns" },
  releases: { de: "package", color: "maiz", caption: "Which one is live" },
  explorar: { de: "ojo", color: "nopal", caption: "An agent looks for failures" },
  overview: { de: "server", color: "nopal" },
  reliability: { de: "activity", color: "anil" },
  visits: { de: "ojo", color: "rosa" },
};
/** The published site can be explored by whoever may merge, when the app has browser tests of its own. */
const puedeExplorar = (app: App) => !!app.status.release && !!app.spec.tests && mayActOnCopies(app);
const grupoDe = (sec: string) => grupos.find((g) => (g.secciones as string[]).includes(sec)) ?? grupos[0];

/** How each section is noted in the interface's use (uso.ts): only its name. */
const usoDe: Record<Seccion, Accion> = {
  "": "open_glance", mesa: "open_board", runs: "open_runs", caminos: "open_roads", abiertas: "open_open", integracion: "open_merging", releases: "open_releases", explorar: "open_explore",
  overview: "open_services", reliability: "open_reliability", visits: "open_visits", libreta: "open_notebook", settings: "open_settings",
};

/** The last section seen in a tab, on this device. */
const ULTIMA = "rendimiento.app.seccion.";
function ultimaDe(grupo: string): Seccion | undefined {
  try { return (localStorage.getItem(ULTIMA + grupo) ?? undefined) as Seccion | undefined; } catch { return undefined; }
}
function recordar(grupo: string, sec: string) {
  try { localStorage.setItem(ULTIMA + grupo, sec); } catch { /* this visit only */ }
}


/**
 * An app's page, in tabs: the glance, the work board, services, runs, roads (its branches as caminos), its libreta (what was asked for it and whether it is done), releases, reliability, visits and settings. It refreshes as runs and releases happen.
 */
export function AppPage() {
  const { name = "", tab: asked = "" } = useParams();
  // Whoever asked for the technical side first lands on the work board instead of the glance.
  // The tab of the glance says so in its address (?vistazo), so it still opens it.
  const [params] = useSearchParams();
  const tab = asked === "" && tecnicoPrimero() && !params.has("vistazo") ? "mesa" : asked;
  const { data: app, error, reload } = usePoll(() => api.app(name), [name], 5000);
  // The first release while the page is open: the bud opens, and petals fall.
  const [lluvia, setLluvia] = useState(0);
  const primera = useRef<number | undefined>(undefined);
  useEffect(() => {
    if (!app) return;
    const n = app.status.release ?? 0;
    if (primera.current === 0 && n > 0) setLluvia(Date.now());
    primera.current = n;
  }, [app?.status.release]);

  useEffect(() => subscribe(`/api/apps/${name}/events`, { run: reload, release: reload }), [name]);
  const grupo = grupoDe(tab);
  useEffect(() => {
    if (!tabs.some((tb) => tb.id === tab)) return;
    recordar(grupo.id, tab);
    anotar(usoDe[tab as Seccion]);
  }, [name, tab]);

  // The page is about the app: one that is not there, or not for this account, is a page of its own.
  if (error) return <Falla error={error} reintentar={reload} />;
  if (asked && !tabs.some((tb) => tb.id === asked)) return <NoExiste />;
  if (!app) return <div className="una-app24"><EsqCosa flor datos={tab === "" ? 4 : 0} pestanas vistazo={tab === ""} /></div>;

  const caida = (app.down?.length ?? 0) > 0 || app.status.phase === "Error" || app.status.phase === "Degraded";
  const lib = isLibrary(app.spec);
  const falloUltima = app.lastRun?.status === "failed";
  // What the header says, in the order that matters: a library has nothing running, so its last run speaks for it.
  const comoVa = lib ? (falloUltima ? t("A library, and its last run failed.") : t("A library: tested on every push"))
    : !app.status.release ? t("A bud: not live yet")
    : (app.down?.length ?? 0) > 0 ? t("Withered: {checks}", { checks: app.down!.join(", ") })
    : caida ? t("Something in it needs a look.")
    : app.status.phase === "Suspended" ? t("It is paused: nothing of it runs until someone resumes it.")
    : app.status.phase === "Progressing" ? t("A version is on its way in.")
    : t("It is live, and its services answer.");
  const callada = caida || app.status.phase === "Suspended" || (lib ? falloUltima : !app.status.release);
  const site = (app.status.services ?? []).map((x) => x.url ?? x.lanURL).find((u): u is string => !!u);
  // A tab opens the section last seen in it; an app whose person chose the technical side opens on the work board.
  const direccion = (g: (typeof grupos)[number]) => {
    const ultima = ultimaDe(g.id);
    const sec = ultima && g.secciones.includes(ultima) ? ultima : g.secciones[0];
    return `/apps/${name}${sec ? "/" + sec : tecnicoPrimero() ? "?vistazo=1" : ""}`;
  };
  return (
    <div className="ropa-pz24 una-app24">
      <LluviaDePetalos cuando={lluvia} />
      <div className="hero24 cabeza-app24">
        <Volver24 a="/">{t("Apps")}</Volver24>
        <div className="nombre-app24">
          <h1 data-listo="">{app.name}</h1>
          <PhaseBadge status={app.status} library={lib} />
        </div>
        <p>{comoVa}</p>
        <div className="datos-app24">
          <a href={repoURL(app)} target="_blank" rel="noreferrer"><G24 de="branch" />{app.repo}</a>
          {app.status.release ? <span><G24 de="package" />{t("release #{n}", { n: app.status.release })}</span> : null}
        </div>
        {/* The scene says how it goes: an app that does not answer has no music, and its lanterns are out. */}
        <Pueblo motivo={grupo.motivo} flags={(grupo.motivo === "serenata" || grupo.motivo === "faroles") && callada ? 0 : 5} />
      </div>
      <div className="secciones-pz24">
        <Secciones24 name={t("Parts of the app")} current={direccion(grupo)} tabs={grupos.map((g) => ({
          to: direccion(g), title: t(g.label), caption: t(g.caption), icon: <G24 de={g.icon} />, mark: g.mark,
          aviso: g.id === "entregas" && falloUltima ? t("The last run failed") : undefined,
        }))} />
      </div>
      {grupo.secciones.length > 1 && (
        <nav className={`partes-app24 ${grupo.id}`} aria-label={t(grupo.label)}>
          {grupo.secciones.filter((sec) => sec !== "explorar" || tab === sec || puedeExplorar(app)).map((sec) => {
            const p = partes[sec]!;
            return (
              <Link key={sec} to={`/apps/${name}/${sec}`} aria-current={tab === sec ? "page" : undefined}>
                {p.caption ? <Loza24 de={p.de} color={p.color} /> : <G24 de={p.de} />}
                <span><b>{t(tabs.find((x) => x.id === sec)!.label)}</b>{p.caption && <small>{t(p.caption)}</small>}</span>
              </Link>
            );
          })}
        </nav>
      )}
      {/* On the glance its own head carries the site and the buttons. */}
      {tab !== "" && (site || puedeConstruir(app)) && (
        <div className="acciones-app24">
          {site && <a className="btn" href={site} target="_blank" rel="noreferrer">{t("Open the site ↗")}</a>}
          {puedeConstruir(app) && <BuildNow name={name} main={app.defaultBranch} onDone={reload} />}
        </div>
      )}
      {app.status.message && app.status.phase !== "Healthy" && (
        <div className={`alert ${app.status.phase === "Error" || app.status.phase === "Degraded" ? "" : "info"}`}>{app.status.message}</div>
      )}
      <VerificationBanner name={name} />
      {/* In full on Today; elsewhere one line that opens, so that each tab starts with its own. */}
      <AvisoProteccion key={tab === "" ? "hoy" : "otra"} name={name} branch={app.defaultBranch} plegado={tab !== ""} />
      <AppProblems name={name} />
      {tab === "" && <Datos app={app} />}
      <div className="app-vista" key={tab}>
      {tab === "" && <Vistazo app={app} onBuilt={reload} />}
      {tab === "mesa" && <MesaTab app={app} />}
      {tab === "overview" && <Overview name={name} app={app} />}
      {tab === "runs" && <Runs app={app} />}
      {tab === "caminos" && <CaminosTab name={name} app={app} />}
      {tab === "abiertas" && <AbiertasTab app={app} />}
      {tab === "integracion" && <IntegracionTab app={app} />}
      {tab === "explorar" && <Suspense fallback={<EsqBloques alturas={[320]} />}><Explorar en /></Suspense>}
      {tab === "libreta" && <LibretaTab key={app.name} app={app} />}
      {tab === "releases" && (app.spec.environments?.length ?? 0) > 0 && <Ambientes app={app} />}
      {tab === "releases" && !isLibrary(app.spec) && <LoQueCorre app={app} role={app.role ?? session.role} />}
      {tab === "releases" && <Releases name={name} current={app.status.release} />}
      {tab === "reliability" && <ReliabilityTab app={app} />}
      {tab === "visits" && <VisitsTab app={app} />}
      {tab === "settings" && <Settings name={name} app={app} secrets={appSecretNames(app.spec)} />}
      </div>
    </div>
  );
}

/** The four facts under the name, each a door to its tab: the last run, the live release, availability and visits. */
function Datos({ app }: { app: App }) {
  const base = `/apps/${app.name}`;
  const nav = useNavigate();
  const { data: rels } = usePoll(() => api.releases(app.name), [app.name], 30000);
  const { data: vis } = usePoll(() => api.visitsBrief(app.name, "24h"), [app.name], 300000);
  const live = rels?.find((r) => r.number === app.status.release);
  const lib = isLibrary(app.spec);
  const run = app.lastRun;
  const runTone = run?.status === "succeeded" ? "var(--ok)" : run?.status === "failed" ? "var(--bad)" : "var(--warn)";
  const visitors = vis?.configured && vis.reports.length > 0 ? vis.reports.reduce((n, r) => n + r.current.visitors, 0) : undefined;
  // The pageviews of every counted host, added up hour by hour, for the little line.
  const puntos = vis?.reports[0]?.pageviews.map((_, i) => vis.reports.reduce((n, r) => n + (r.pageviews[i]?.n ?? 0), 0)) ?? [];
  const max = Math.max(1, ...puntos);
  return (
    <div className="datos">
      {/* Not one link: its branch is a link of its own, to GitHub. */}
      <div className="dato dato-clic" onClick={() => nav(`${base}/runs`)}>
        <Link to={`${base}/runs`}><span>{t("Latest run")}</span></Link>
        <b style={{ color: runTone }}>{run ? <RunBadge status={run.status} /> : "—"}</b>
        <small>{run ? <><Rama repo={app.repo} forja={app.forja} branch={run.branch} /> · {timeAgo(run.createdAt)}</> : t("No runs yet")}</small>
      </div>
      <Link className="dato" to={`${base}/releases`}>
        <span>{t("Live")}</span>
        <b>{app.status.release ? <>#{app.status.release}{live && <> <Sello {...selloDeVersion(live.provenance)} /></>}</> : "—"}</b>
        <small>{live ? `${live.verifyStatus && verifyBadge[live.verifyStatus] ? t(verifyBadge[live.verifyStatus][1]) : ""} · ${timeAgo(live.createdAt)}` : lib ? t("A library: nothing to deploy") : t("No release yet")}</small>
      </Link>
      <Link className="dato" to={`${base}/reliability`}>
        <span>{t("Available, 24 h")}</span>
        <b>{app.uptime24h !== undefined ? fmtPct(Math.round(app.uptime24h * 100000), 100000) : "—"}</b>
        <small>{(app.down?.length ?? 0) > 0 ? t("Down: {checks}", { checks: app.down!.join(", ") }) : app.uptime24h !== undefined ? t("Its checks answer") : lib ? t("Nothing runs, nothing to check") : t("No checks yet")}</small>
      </Link>
      <Link className="dato" to={`${base}/visits`}>
        <span>{t("Visitors, 24 h")}</span>
        <b>{visitors !== undefined ? visitors.toLocaleString() : "—"}</b>
        {puntos.length > 1 ? (
          <svg width="100%" height="22" viewBox="0 0 100 22" preserveAspectRatio="none" aria-hidden="true">
            <polyline points={puntos.map((n, i) => `${(i / (puntos.length - 1)) * 100},${20 - (n / max) * 18}`).join(" ")} fill="none" stroke="var(--cempasuchil)" strokeWidth="2" vectorEffect="non-scaling-stroke" />
          </svg>
        ) : <small>{vis && !vis.configured ? t("Visits are off") : t("Not counted")}</small>}
      </Link>
    </div>
  );
}

/**
 * The Overview tab: each service with its addresses and health, the last run, and the tree of what runs in the cluster.
 * On a wide screen the services and the add-ons go on the left and the latest on the right, so no row is left half empty.
 */
function Overview({ name, app }: { name: string; app: Awaited<ReturnType<typeof api.app>> }) {
  const { data: tree, error } = usePoll(() => api.resources(name), [name], 5000);
  return (
    <div className="stack resumen-ancho">
      <SeguridadApp app={app} name={name} />
      <div className="grid servicios">
        {(app.spec.services ?? []).map((svc) => {
          const st = app.status.services?.find((s) => s.name === svc.name);
          return (
            <div key={svc.name} className="card stack">
              <div className="row between">
                <strong>{svc.name}</strong>
                <span className="small muted">{st ? t("{ready}/{total} ready", { ready: st.readyReplicas, total: st.replicas }) : t("not deployed")}</span>
              </div>
              {[svc.domain, ...(svc.domain ? svc.aliases ?? [] : [])].filter(Boolean).map((h) => (
                <div key={h} className="app-dominio"><a href={`https://${h}`} target="_blank" rel="noreferrer">https://{h}</a></div>
              ))}
              {svc.routes?.map((r) => (
                <div key={r} className="row small">
                  <a href={`https://${r}`} target="_blank" rel="noreferrer">https://{r}</a>
                  <span className="badge">{t("route")}</span>
                </div>
              ))}
              {st?.lanURL && (
                <div className="row small">
                  <a href={st.lanURL} target="_blank" rel="noreferrer">{st.lanURL}</a>
                  <span className="badge">{t("local network")}</span>
                </div>
              )}
              {svc.lan && !st?.lanURL && <div className="small muted">{t("waiting for a local network address…")}</div>}
              {svc.domain && st && (
                <div className="row small">
                  <span className={`badge ${st.dnsReady ? "ok" : "warn"}`}>DNS</span>
                  <span className={`badge ${st.certReady ? "ok" : "warn"}`}>{t("TLS certificate")}</span>
                </div>
              )}
              {st?.message && <div className="small" style={{ color: "var(--bad)" }}>{st.message}</div>}
              {st?.image && <div className="mono small muted" style={{ wordBreak: "break-all" }}>{st.image.split("/").pop()}</div>}
            </div>
          );
        })}
      </div>
      <div className="resumen-dos">
        <LoUltimo app={app} />
        <div className="stack">
          <ProvidedNeeds name={name} app={app} />
          <DependencyUpdates name={name} />
          {session.cluster && <Barda name={name} />}
        </div>
      </div>
      <details className="card">
        <summary><strong>{t("What runs in the cluster")}</strong></summary>
        <ErrorBox error={error} />
        {tree && <ResourceTree node={tree} />}
      </details>
    </div>
  );
}

/**
 * The wall: whether the boundary between organizations covers this app, who can reach it, what calls it from outside, and
 * why it is outside when it is. The same as the Universe draws.
 */
function Barda({ name }: { name: string }) {
  const { data: b, reload } = usePoll(() => universeApi.barda(name), [name], 60000);
  // The cluster was slow to say where the app runs or who calls it: ask again shortly.
  const pending = !!b?.outsidePending || !!b?.callersPending;
  useEffect(() => {
    if (!pending) return;
    const id = setTimeout(reload, 3000);
    return () => clearTimeout(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pending, b]);
  if (!b) return null;
  const blocked = b.callers.filter((c) => !c.in);
  const lan = b.lan[name] ?? [];
  const unknown = b.outsidePending && !b.why;
  return (
    <div className="card stack" style={{ gap: 8 }}>
      <div className="row between">
        <strong>{t("The wall")}</strong>
        {unknown
          ? <Esqueleto><Hueso className="esq-renglon" w={140} /></Esqueleto>
          : <span className={`badge ${b.inside ? "ok" : b.why === "off" ? "" : "warn"}`}>{b.inside ? t("inside the wall of {org}", { org: b.org }) : t("outside the wall")}</span>}
      </div>
      {unknown ? <Esqueleto><Hueso className="esq-renglon" w="70%" /></Esqueleto> : b.inside
        ? <span className="small muted">{t("Only {org}'s apps reach it, besides the ingress ({ingress}), rendimiento ({platform}){more}.", {
          org: b.org, ingress: b.ingress || "—", platform: b.platform, more: b.namespaces.length || b.cidrs.length ? t(" and {list}", { list: [...b.namespaces, ...b.cidrs].join(", ") }) : "",
        })}</span>
        : <span className="small muted">{outsideWhy(b.why, b.nodes[name])}</span>}
      {lan.length > 0 && <span className="small muted">{t("Open to the local network: {list}.", { list: lan.join(", ") })}</span>}
      {b.callersPending && <Esqueleto><Hueso className="esq-renglon" w="50%" /></Esqueleto>}
      {blocked.map((c) => (
        <span key={c.namespace} className="small" style={{ color: "var(--bad)" }}>
          {b.state === "on" ? t("{ns} calls it from outside and is stopped.", { ns: c.namespace }) : t("{ns} calls it from outside and would be stopped.", { ns: c.namespace })}
        </span>
      ))}
      <Link className="small" to={`/universe?pueblo=${encodeURIComponent(name)}`}>{t("See it in the Universe")}</Link>
    </div>
  );
}

const needTitle: Record<string, string> = { postgres: "PostgreSQL", redis: "Redis" };

/** The database and cache rendimiento runs because the app's services need them. */
function ProvidedNeeds({ name, app }: { name: string; app: Awaited<ReturnType<typeof api.app>> }) {
  const provided = (app.status.services ?? []).filter((s) => needTitle[s.name] && !(app.spec.services ?? []).some((x) => x.name === s.name));
  if (provided.length === 0) return null;
  const users = (kind: string) => (app.spec.services ?? [])
    .map((svc) => {
      const n = (svc.needs ?? []).find((x) => x === kind || (typeof x === "object" && kind in x));
      if (!n) return null;
      const env = typeof n === "object" && kind in n ? (n as Record<string, { env: string }>)[kind].env : kind === "postgres" ? "DATABASE_URL" : "REDIS_URL";
      return `${svc.name} (${env}${kind === "postgres" ? ", PGHOST…" : ""})`;
    })
    .filter(Boolean)
    .join(", ");
  return (
    <>
      <h2>{t("Provided for this app")}</h2>
      <div className="grid">
        {provided.map((st) => (
          <div key={st.name} className="card stack">
            <div className="row between">
              <strong>{needTitle[st.name]}</strong>
              <span className={`badge ${st.readyReplicas >= 1 ? "ok" : "warn"}`}>{st.readyReplicas >= 1 ? t("running") : t("starting")}</span>
            </div>
            <div className="small muted">{st.image}{st.name === "postgres" ? ` · ${t("data on a Longhorn volume")}` : ` · ${t("in memory (a cache)")}`}</div>
            <div className="small">{users(st.name) ? t("Used by {list}", { list: users(st.name) }) : t("Used by no service yet")}</div>
            {st.message && <div className="small" style={{ color: "var(--bad)" }}>{st.message}</div>}
            <details className="small">
              <summary>{t("Connect from your machine")}</summary>
              <pre className="file" style={{ marginTop: 6 }}>{`kubectl -n ${name} port-forward svc/${st.name} ${st.name === "postgres" ? 5432 : 6379}
# ${t("address and password:")}
kubectl -n ${name} get secret ${st.name}-credentials -o jsonpath='{.data.uri}' | base64 -d`}</pre>
            </details>
          </div>
        ))}
      </div>
    </>
  );
}

/** The app's Renovate switch and what the last run did for its repo. */
function DependencyUpdates({ name }: { name: string }) {
  const { data, error, setData } = usePoll(() => addonsApi.forApp(name), [name], 30000);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  if (error || !data) return null;
  const r = data.renovate;
  const toggle = async (on: boolean) => {
    setBusy(true);
    setErr(undefined);
    try {
      setData(await addonsApi.setForApp(name, "renovate", on));
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const res = r.lastRun?.result;
  return (
    <div className="card stack">
      <div className="addon-head">
        <div>
          <strong>{t("Dependency updates")}</strong> <span className="small muted">Renovate</span>
          <div className="small muted">
            {!r.enabled && t("Off: this app's dependencies are not updated automatically.")}
            {r.enabled && !r.addonEnabled && <>{t("On for this app, but the Renovate add-on is switched off in")} <Link to="/addons">{t("Add-ons")}</Link>.</>}
            {r.enabled && r.addonEnabled && t("On: Renovate opens a pull request per update; patch and minor updates merge once rendimiento's checks pass.")}
          </div>
        </div>
        <Switch checked={r.enabled} disabled={busy} label={r.enabled ? t("Switch dependency updates off") : t("Switch dependency updates on")} onChange={toggle} />
      </div>
      <ErrorBox error={err} />
      {r.enabled && (
        <div className="row small">
          {r.lastRun ? (
            <>
              <RunBadge status={r.lastRun.status} />
              <span className="muted">{t("last run {when}", { when: timeAgo(r.lastRun.startedAt) })}{res?.result ? `: ${res.result}` : ""}</span>
              {res?.prs?.length ? <span>{tn(res.prs.length, "opened {n} PR", "opened {n} PRs")}</span> : null}
              {res?.automerged?.length ? <span>{t("merged {n}", { n: res.automerged.length })}</span> : null}
              {res?.errors?.length ? <span style={{ color: "var(--bad)" }}>{res.errors[0]}</span> : null}
              {res?.artifactErrors?.length ? <span style={{ color: "var(--bad)" }}>{t("could not update {file} on {branch}", { file: res.artifactErrors[0].file ?? "?", branch: res.artifactErrors[0].branch ?? "?" })}</span> : null}
            </>
          ) : <span className="muted">{t("Not run yet for this app.")}</span>}
          <a href={r.prsUrl} target="_blank" rel="noreferrer">{t("Open update PRs ↗")}</a>
          <Link to="/addons">{t("Add-on settings")}</Link>
        </div>
      )}
    </div>
  );
}

/** The Runs tab's filters, by kind of branch; "pull" is any branch with an open pull request. */
const runFilters: { id: "all" | "pull" | BranchKind; label: string }[] = [
  { id: "all", label: "All" },
  { id: "main", label: "Main branch" },
  { id: "pull", label: "With a pull request" },
  { id: "fix", label: "Fixes" },
  { id: "feature", label: "Features" },
  { id: "release", label: "Releases" },
  { id: "deps", label: "Dependencies" },
  { id: "other", label: "Other branches" },
];

/** A branch's kind beside its name, when it says something. */
const kindNames: Partial<Record<BranchKind, string>> = { fix: "fix", feature: "feature", release: "release", deps: "dependencies" };

/** Where a list was scrolled when a run was opened from it, by the list's address (this tab only). */
const VUELTA = "rendimiento.vuelta.";

/**
 * The Runs tab, two ways (the choice is kept in the address, ?vista=todas): by branch (components/por-rama.tsx), one
 * row per branch grouped by who has to move, the default; or all the runs, with their commit, branch, state and time,
 * filtered by the kind of their branch (the default branch, with a pull request, fixes, features, releases...), the
 * filter kept in the address too. A search above both narrows them to a branch, an encargo or a pull request.
 */
function Runs({ app }: { app: App }) {
  const { name, repo, forja } = app;
  const { data: runs, error, reload } = usePoll(() => api.runs(name), [name], 5000);
  const { data: kinds } = usePoll(() => api.branchKinds(name), [name], 60000);
  const [params, setParams] = useSearchParams();
  const nav = useNavigate();
  const location = useLocation();
  const [buscar, setBuscar] = useState("");
  const q = buscar.trim().toLowerCase();
  // An old link with a filter (?tipo=fix) opens the list it filtered.
  const vista = params.get("vista") === "todas" || params.has("tipo") ? "todas" : "rama";
  // The work board says where each branch goes; asked again when a run starts or ends, so a branch moves with it.
  const firma = (runs ?? []).slice(0, 30).map((r) => r.id + r.status).join(",");
  const { data: mesa, error: mesaError } = usePoll(() => (vista === "rama" ? api.mesa(name) : Promise.resolve(undefined)), [name, vista, firma], 30000);
  // Back from a run, the list comes back where it was: the same view and filter (in the address) and the same place.
  const desde = location.pathname + location.search;
  const of = (branch: string) => kinds?.branches[branch];
  const fits = (id: string, branch: string) =>
    id === "all" || (id === "pull" ? !!of(branch)?.open : of(branch)?.kind === id);
  const busca = (r: Run) => !q || matchesRun(r, q) || [r.branch, r.message, of(r.branch)?.pull ? `#${of(r.branch)!.pull}` : ""].join(" ").toLowerCase().includes(q);
  const counts = new Map(runFilters.map((f) => [f.id, (runs ?? []).filter((r) => fits(f.id, r.branch)).length]));
  const asked = params.get("tipo") ?? "all";
  const filter = kinds && runFilters.some((f) => f.id === asked) ? asked : "all";
  const shown = (runs ?? []).filter((r) => fits(filter, r.branch) && busca(r));
  const listos = vista === "todas" ? shown.length > 0 : !!runs?.length && (!!mesa || !!mesaError);
  useEffect(() => {
    if (!listos) return;
    try {
      const y = sessionStorage.getItem(VUELTA + desde);
      if (y) {
        sessionStorage.removeItem(VUELTA + desde);
        requestAnimationFrame(() => window.scrollTo(0, Number(y)));
      }
    } catch { /* nothing kept */ }
  }, [listos, desde]);
  const abrir = (id: number) => {
    try { sessionStorage.setItem(VUELTA + desde, String(Math.round(window.scrollY))); } catch { /* it opens at the top */ }
    nav(`/apps/${name}/runs/${id}`, { state: { desde } });
  };
  const choose = (id: string) => {
    const next = new URLSearchParams(params);
    next.set("vista", "todas");
    if (id === "all") next.delete("tipo");
    else next.set("tipo", id);
    setParams(next, { replace: true });
  };
  const ver = (v: "rama" | "todas") => {
    const next = new URLSearchParams(params);
    next.delete("tipo");
    if (v === "todas") next.set("vista", "todas");
    else next.delete("vista");
    setParams(next, { replace: true });
  };
  return (
    <>
      <ErrorBox error={error} />
      {runs && runs.length === 0 && <div className="empty">{t("No runs yet. Merge the onboarding PR or press “Build now”.")}</div>}
      {runs && runs.length > 0 && (
        <div className="ramas-controles">
          <div className="ramas-vista" role="group" aria-label={t("How to see the runs")}>
            <button type="button" aria-pressed={vista === "rama"} onClick={() => ver("rama")}>{t("By branch")}</button>
            <button type="button" aria-pressed={vista === "todas"} onClick={() => ver("todas")}>{t("All runs")}</button>
          </div>
          <input type="search" className="ramas-buscar" value={buscar} onChange={(e) => setBuscar(e.target.value)}
            placeholder={t("Search by run number, commit, branch, encargo or #pull request")} aria-label={t("Search the runs")} />
        </div>
      )}
      {runs && runs.length > 0 && vista === "rama" && (
        <>
          <ErrorBox error={mesaError} />
          <PorRama app={app} runs={runs} kinds={kinds} mesa={mesa} mesaError={mesaError} q={q} abrir={abrir} onRan={reload} />
        </>
      )}
      {runs && runs.length > 0 && vista === "todas" && kinds && (
        <div className="rel-filters" role="group" aria-label={t("Kind of branch")}>
          {runFilters.filter((f) => f.id === "all" || f.id === filter || counts.get(f.id)! > 0).map((f) => (
            <button key={f.id} aria-pressed={filter === f.id} onClick={() => choose(f.id)}>
              {t(f.label)} <span className="muted">{counts.get(f.id)}</span>
            </button>
          ))}
          {!kinds.github && runs.some((r) => of(r.branch)?.kind !== "main") && (
            <span className="small muted">{t("GitHub did not answer: the kinds come from the branch names.")}</span>
          )}
        </div>
      )}
      {vista === "todas" && runs && runs.length > 0 && shown.length === 0 && <div className="empty">{q ? t("No run matches “{q}”.", { q: buscar.trim() }) : t("None of the last runs is of this kind.")}</div>}
      {vista === "todas" && shown.length > 0 && (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table>
            <thead><tr><th>#</th><th>{t("Status")}</th><th>{t("Commit")}</th><th>{t("Branch")}</th><th className="hide-sm">{t("Result")}</th><th>{t("Duration")}</th><th>{t("Started")}</th></tr></thead>
            <tbody>
              {shown.map((r) => {
                const k = of(r.branch);
                const kind = k && kindNames[k.kind];
                return (
                  <tr key={r.id} className="clickable" onClick={() => abrir(r.id)}>
                    <td>{r.id}</td>
                    <td><RunBadge status={r.status} /></td>
                    <td className="mono">{r.sha.slice(0, 7)}</td>
                    <td>
                      <Rama repo={repo} forja={forja} branch={r.branch} />
                      {r.deploy && <span className="badge" style={{ marginLeft: 6 }}>{t("deploys")}</span>}
                      {kind && filter !== k?.kind && <span className="chip" style={{ marginLeft: 6 }}>{t(kind)}</span>}
                      {!!k?.pull && <span className="chip" style={{ marginLeft: 6 }} title={forjaOf({ forja }) === "gitlab" ? (k.open ? t("Its merge request is open") : t("Its last merge request")) : (k.open ? t("Its pull request is open") : t("Its last pull request"))}>{forjaOf({ forja }) === "gitlab" ? "!" : "#"}{k.pull}</span>}
                    </td>
                    <td className="small muted hide-sm">{r.message}</td>
                    <td className="small">{duration(r.startedAt, r.finishedAt)}</td>
                    <td className="small muted">{timeAgo(r.createdAt)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {runs && runs.length > 0 && <NodosDeLaApp name={name} />}
      {runs && runs.length > 0 && <MedidaDeLaApp name={name} />}
    </>
  );
}

/**
 * The Releases tab: each release with its images, verification and deploy tasks, and rolling back to one.
 */
const pasoEstado: Record<PasoAmbiente["estado"], string> = { hecho: "done", en_curso: "in progress", pendiente: "pending", fallo: "failed", saltado: "skipped" };

const pasoMarca: Record<PasoAmbiente["estado"], [string, string]> = {
  hecho: ["ok", "✓"], en_curso: ["warn", "↻"], pendiente: ["cola", "○"], fallo: ["bad", "✕"], saltado: ["salto", "–"],
};

/** What a step of a version on its way to an environment is called. */
function nombrePaso(p: PasoAmbiente, ambiente: string): string {
  switch (p.clave) {
    case "paso": return p.nombre ?? "";
    case "promover": return t("Promoted from {env}", { env: p.nombre ?? "" });
    case "desplegar": return t("Deploy to {env}", { env: ambiente });
    case "arrancar": return t("Start healthy");
    case "verificar": return t("Verify");
  }
}

/**
 * The steps of the newest version on its way to an environment (or of the one that runs), as a list like a checklist:
 * done, the one it is on, what is left, and what failed with why; «Complete» at the end. Once complete, the list folds
 * into that one line, and opens with a click.
 */
function PasosAmbiente({ app, ambiente, pasos, completo, run, numero }: { app: App; ambiente: string; pasos: PasoAmbiente[]; completo: boolean; run?: number; numero?: number }) {
  const [abierto, setAbierto] = useState(false);
  const fallo = pasos.find((p) => p.estado === "fallo");
  const enCurso = pasos.find((p) => p.estado === "en_curso");
  const ver = run ? <Link to={`/apps/${app.name}/runs/${run}`}>{t("run #{n}", { n: run })}</Link> : null;
  if (completo && !abierto) {
    return (
      <span className="small">
        <span className="ramas-paso ok">✓ {numero ? t("#{n} complete", { n: numero }) : t("Complete")}</span>{" "}
        <button type="button" className="pasos-ambiente-boton small" onClick={() => setAbierto(true)}>{tn(pasos.length, "see {n} step", "see {n} steps")}</button>
      </span>
    );
  }
  return (
    <div className="stack small" style={{ gap: 2 }} aria-live="polite">
      <span className="muted">
        {fallo ? t("It stopped at a step:") : enCurso ? t("On its way:") : t("Steps:")}
        {ver && <> {ver}</>}
      </span>
      <ul className="pasos-ambiente">
        {pasos.map((p, i) => {
          const [c, marca] = pasoMarca[p.estado];
          return (
            <li key={i} className={`pasos-ambiente-paso ${c}`} aria-label={`${nombrePaso(p, ambiente)}: ${t(pasoEstado[p.estado])}`}>
              <span className="pasos-ambiente-marca">{marca}</span>
              <span style={p.estado === "en_curso" ? { fontWeight: 600 } : undefined}>{nombrePaso(p, ambiente)}</span>
              {p.detail && (p.estado === "fallo" || p.estado === "en_curso") && <span className="muted"> · {p.detail}</span>}
            </li>
          );
        })}
        {completo && (
          <li className="pasos-ambiente-paso ok">
            <span className="pasos-ambiente-marca">✓</span>
            <strong>{t("Complete")}</strong>
          </li>
        )}
      </ul>
      {completo && <button type="button" className="pasos-ambiente-boton small" style={{ alignSelf: "start" }} onClick={() => setAbierto(false)}>{t("Fold the steps")}</button>}
    </div>
  );
}

/**
 * The app's environments (encargo 158): a card for each one before production, with the version it runs, its commit,
 * since when and its health, and the button that promotes it to the next; production last. A push to the default
 * branch deploys to the first; promoting carries that very version, by digest and with its number, to the next.
 */
function Ambientes({ app }: { app: App }) {
  // While a version is on its way somewhere, every 3 seconds, so its steps show as they go; otherwise every 10.
  const [rapido, setRapido] = useState(false);
  const { data, error, reload } = usePoll(() => api.ambientes(app.name), [app.name, rapido], rapido ? 3000 : 10000);
  useEffect(() => {
    if (!data) return;
    const enCamino = data.antes.some((e) => (e.pasos?.length ?? 0) > 0 && !e.completo && !e.pasos!.some((p) => p.estado === "fallo"))
      || (!!data.produccionPasos?.length && !data.produccionCompleta && !data.produccionPasos.some((p) => p.estado === "fallo"));
    setRapido(enCamino);
  }, [data]);
  const { data: git, reload: reloadGit } = usePoll(() => api.gitops(app.name), [app.name], 10000);
  const desvio: Record<string, DesvioCampo[]> = git?.mode === "git" ? git.desvio ?? {} : {};
  const [busy, setBusy] = useState<string>();
  const conexion = useConexion();
  const admin = (app.role ?? session.role) === "admin";
  const promover = async (amb: string, n: number, next: string) => {
    if (!confirm(t("Promote #{n} from {from} to {to}? It runs there with the same images, without building again.", { n, from: amb, to: next }))) return;
    setBusy(amb);
    try {
      await api.promover(app.name, amb, n);
      reload();
    } catch (e) {
      alert((e as Error).message);
    } finally {
      setBusy(undefined);
    }
  };
  const salud: Record<string, string> = { sana: "ok", fallida: "bad", pendiente: "warn", reemplazada: "warn" };
  const nombreSalud: Record<string, string> = { sana: t("healthy"), fallida: t("failed"), pendiente: t("starting"), reemplazada: t("replaced") };
  const prod = data?.produccion;
  return (
    <div className="stack" style={{ marginBottom: 16 }}>
      <ErrorBox error={error} />
      <div className="row" style={{ gap: 12, flexWrap: "wrap", alignItems: "stretch" }}>
        {data?.antes.map((e) => (
          <div key={e.ambiente} className="card stack" style={{ flex: "1 1 240px", gap: 6 }}>
            <div className="row between" style={{ gap: 8 }}>
              <strong>{e.ambiente}</strong>
              {e.estado && <span className={`badge ${salud[e.estado] ?? ""}`}>{nombreSalud[e.estado] ?? e.estado}</span>}
            </div>
            {e.url && <a className="small mono" href={e.url} target="_blank" rel="noreferrer">{e.url.replace(/^https?:\/\//, "")}</a>}
            {e.servidor && <span className="small muted">{t("On the server {name}, over SSH", { name: e.servidor })}</span>}
            {(e.pasos?.length ?? 0) > 0 && <PasosAmbiente app={app} ambiente={e.ambiente} pasos={e.pasos!} completo={e.completo} run={e.run} numero={e.numero} />}
            {e.version ? (
              <>
                <span>{t("Release #{n}", { n: e.version.number })}{e.version.promovidaDe && <span className="small muted"> · {t("from {env}", { env: e.version.promovidaDe })}</span>}</span>
                <span className="small muted">
                  <span className="mono">{e.version.sha.slice(0, 7)}</span> · {timeAgo(e.version.createdAt)}
                  {e.version.runId && <> · <Link to={`/apps/${app.name}/runs/${e.version.runId}`}>{t("run #{n}", { n: e.version.runId })}</Link></>}
                </span>
                {e.mensaje && e.estado !== "sana" && <span className="small muted">{e.mensaje}</span>}
                {admin && e.promotable && (
                  <button className="primary" {...apagado(conexion, busy !== undefined)} onClick={() => promover(e.ambiente, e.version!.number, e.next)}>
                    {busy === e.ambiente ? t("Promoting…") : t("Promote #{n} to {env}", { n: e.version.number, env: e.next })}
                  </button>
                )}
              </>
            ) : (
              <span className="small muted">{t("Nothing yet: the next push to the default branch deploys here.")}</span>
            )}
            {desvio[e.ambiente] && <DesvioAmbiente app={app} ambiente={e.ambiente} campos={desvio[e.ambiente]} done={reloadGit} />}
          </div>
        ))}
        <div className="card stack" style={{ flex: "1 1 240px", gap: 6 }}>
          <div className="row between" style={{ gap: 8 }}>
            <strong>{t("produccion")}</strong>
            {prod && <VerifyBadge r={prod} />}
          </div>
          {data?.produccionUrl && <a className="small mono" href={data.produccionUrl} target="_blank" rel="noreferrer">{data.produccionUrl.replace(/^https:\/\//, "")}</a>}
          {prod && (data?.produccionPasos?.length ?? 0) > 0 && <PasosAmbiente app={app} ambiente={t("produccion")} pasos={data!.produccionPasos!} completo={data!.produccionCompleta} numero={prod.number} />}
          {prod ? (
            <>
              <span>{t("Release #{n}", { n: prod.number })}{prod.promovidaDe && <span className="small muted"> · {t("from {env}", { env: prod.promovidaDe })}</span>}</span>
              <span className="small muted"><span className="mono">{prod.sha.slice(0, 7)}</span> · {timeAgo(prod.createdAt)}</span>
            </>
          ) : (
            <span className="small muted">{t("Nothing yet: production gets a version when one is promoted.")}</span>
          )}
          {desvio.produccion && <DesvioAmbiente app={app} ambiente="produccion" campos={desvio.produccion} done={reloadGit} />}
        </div>
      </div>
    </div>
  );
}

/**
 * What someone changed by hand in an environment, in Git manda (encargo 159): each field with its value in git and the
 * one that runs, and the two ways out. Nothing is overwritten without a click: «Go back to git» puts back what git says,
 * «Save to git» opens a pull request in the configuration repository with what runs now.
 */
function DesvioAmbiente({ app, ambiente, campos, done }: { app: App; ambiente: string; campos: DesvioCampo[]; done: () => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [pr, setPr] = useState<string>();
  const conexion = useConexion();
  const admin = (app.role ?? session.role) === "admin";
  const regresar = async () => {
    if (!confirm(t("Go back to what git says in {env}? What was changed by hand there is undone.", { env: ambiente }))) return;
    setBusy(true);
    setErr(undefined);
    try {
      await api.regresarDesvio(app.name, ambiente);
      done();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const guardar = async () => {
    setBusy(true);
    setErr(undefined);
    try {
      setPr((await api.guardarDesvio(app.name, ambiente)).url);
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="alert stack" style={{ gap: 4 }}>
      <strong>{tn(campos.length, "Changed by hand: {n} field differs from git", "Changed by hand: {n} fields differ from git")}</strong>
      <ul className="small" style={{ margin: 0, paddingLeft: 18 }}>
        {campos.map((c) => (
          <li key={c.objeto + c.campo}>
            <code>{c.objeto}</code> <code>{c.campo}</code>
            {(c.git || c.corre) && <>: {t("git says {git}, it runs {corre}", { git: c.git || "—", corre: c.corre || "—" })}</>}
            {c.gestor && <span className="muted"> · {t("by {who}", { who: c.gestor })}</span>}
          </li>
        ))}
      </ul>
      <ErrorBox error={err} />
      {pr && <span className="small">{t("Pull request opened:")} <a href={pr} target="_blank" rel="noreferrer">{pr}</a></span>}
      {admin && (
        <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
          <button {...apagado(conexion, busy)} onClick={regresar}>{t("Go back to git")}</button>
          <button {...apagado(conexion, busy || pr !== undefined)} onClick={guardar}>{t("Save to git")}</button>
        </div>
      )}
    </div>
  );
}

/**
 * What git would change, in Git manda: each environment where git names another version or other settings, the changes
 * that cannot be made and why, and the files that cannot be used. «0 to update» means git and what runs are the same.
 */
function PlanGitCaja({ plan }: { plan: PlanGit }) {
  const tipo: Record<string, string> = { promover: t("promote"), regresar: t("roll back"), ajustes: t("settings") };
  const invalidos = Object.entries(plan.invalidos ?? {});
  const cambios = plan.cambios ?? [];
  return (
    <div className="stack" style={{ gap: 4 }}>
      <span>
        <strong>{tn(plan.porActualizar, "{n} to update", "{n} to update")}</strong>
        {plan.commit && <span className="small muted"> · <code>{plan.commit.slice(0, 7)}</code></span>}
        {plan.porActualizar === 0 && cambios.length === 0 && invalidos.length === 0 && <span className="small muted"> · {t("git and what runs are the same.")}</span>}
      </span>
      {cambios.length > 0 && (
        <ul className="small" style={{ margin: 0, paddingLeft: 18 }}>
          {cambios.map((c) => (
            <li key={c.ambiente + (c.tipo ?? "")} style={c.error ? { color: "var(--bad)" } : undefined}>
              <strong>{c.ambiente}</strong>
              {c.tipo && <> · {tipo[c.tipo] ?? c.tipo}</>}
              {c.tipo === "ajustes"
                ? <> · {t("release #{n}", { n: c.corre })}</>
                : <> · {c.corre ? `#${c.corre}` : "—"} → #{c.git}</>}
              {c.de && <span className="muted"> · {t("from {env}", { env: c.de })}</span>}
              {c.error && <>: {c.error}</>}
            </li>
          ))}
        </ul>
      )}
      {invalidos.length > 0 && (
        <div className="small" style={{ color: "var(--bad)" }}>
          {t("Files that cannot be used, and are left out:")}
          <ul style={{ margin: 0, paddingLeft: 18 }}>
            {invalidos.map(([f, why]) => <li key={f}><code>{f}</code>: {why}</li>)}
          </ul>
        </div>
      )}
    </div>
  );
}

function Releases({ name, current }: { name: string; current?: number }) {
  const { data: rels, error, reload } = usePoll(() => api.releases(name), [name], 10000);
  const [busy, setBusy] = useState<number>();
  const conexion = useConexion();
  const rollback = async (n: number) => {
    if (!confirm(t("Roll back {name} to release #{n}? This creates a new release with #{n}'s images.", { name, n }))) return;
    setBusy(n);
    try {
      anotar("rollback");
      await api.rollback(name, n);
      reload();
    } catch (e) {
      alert((e as Error).message);
    } finally {
      setBusy(undefined);
    }
  };
  return (
    <>
      <ErrorBox error={error} />
      <PorQueApagado />
      {rels && rels.length === 0 && <div className="empty">{t("No releases yet. A release is created by every successful build of the default branch.")}</div>}
      <ul className="timeline">
        {rels?.map((r) => (
          <li key={r.id}>
            <span className={`dot ${r.number === current ? "current" : ""}`} />
            <div>
              <div className="row">
                <strong>{t("Release #{n}", { n: r.number })}</strong>
                {r.number === current && <span className="badge ok">{t("live")}</span>}
                {r.rollbackOf && <span className="badge warn">{t("rollback to #{n}", { n: r.rollbackOf })}</span>}
                {r.promovidaDe && <span className="badge">{t("from {env}", { env: r.promovidaDe })}</span>}
                <VerifyBadge r={r} />
                <SelloBoton r={r} />
              </div>
              {(r.tasks?.length ?? 0) > 0 && (
                <div className="stack" style={{ marginTop: 6 }}>
                  {r.tasks!.map((task) => <PostDeployTask key={task.name} app={name} release={r.number} task={task} />)}
                </div>
              )}
              {(r.tests?.length ?? 0) > 0 && <ReleaseTests tests={r.tests!} />}
              {r.verifyMessage && r.verifyStatus !== "skipped" && r.verifyStatus !== "superseded" && (
                <div className="small" style={{ color: r.verifyStatus === "failed" || r.verifyStatus === "failed-kept" || r.verifyStatus === "blocked" ? "var(--bad)" : "var(--muted)" }}>{r.verifyMessage}</div>
              )}
              {r.evidence && <EvidenciaFallo app={name} release={r.number} />}
              {(r.policies?.length ?? 0) > 0 && <PoliticasDeVersion app={name} policies={r.policies!} />}
              {(r.provenance?.length ?? 0) > 0 && <ProcedenciaDeVersion app={name} release={r.number} firmas={r.provenance!} />}
              <div className="small muted">
                <span className="mono">{r.sha.slice(0, 7)}</span> · {timeAgo(r.createdAt)}
                {r.runId && <> · <Link to={`/apps/${name}/runs/${r.runId}`}>{t("run #{n}", { n: r.runId })}</Link></>}
              </div>
            </div>
            {r.number !== current && r.verifyStatus !== "blocked" && (
              <button {...apagado(conexion, busy !== undefined)} onClick={() => rollback(r.number)}>{busy === r.number ? t("Rolling back…") : t("Roll back")}</button>
            )}
          </li>
        ))}
      </ul>
    </>
  );
}

/** What let a release out, in an app with policies (encargo 116): each merge with its policy and who approved, or that it came out another way. */
function PoliticasDeVersion({ app, policies }: { app: string; policies: ReleasePolicy[] }) {
  if (policies.length === 1 && policies[0].outside) {
    return <div className="small"><span className="badge warn">{t("outside its policies")}</span> {t("Its commit reached the default branch another way (merged on the forja, or pushed): no policy decided it.")}</div>;
  }
  return (
    <ul className="small politicas-version">
      {policies.map((p) => (
        <li key={p.runId ?? p.branch}>
          {p.runId ? <Link to={`/apps/${app}/runs/${p.runId}`} className="mono">{p.branch}</Link> : <span className="mono">{p.branch}</span>}
          {" · "}
          {p.auto
            ? t("out by itself under «{name}»", { name: p.policy ?? "" })
            : p.policy
            ? t("«{name}»: approved by {who}", { name: p.policy, who: (p.approvedBy ?? []).join(", ") || "—" })
            : t("approved by {who}", { who: (p.approvedBy ?? []).join(", ") || "—" })}
        </li>
      ))}
    </ul>
  );
}

/**
 * A release's signed provenance (encargo 117): the chain encargo → commit → run → image → release, as the platform
 * signed it into each image, or why an image could not be signed.
 */
/** A release's seal beside its number: a click opens its provenance. */
function SelloBoton({ r }: { r: Release }) {
  const s = selloDeVersion(r.provenance);
  if (s.estado === "sin") return <Sello {...s} />;
  const abrir = () => {
    const d = document.getElementById(`procedencia-${r.number}`) as HTMLDetailsElement | null;
    if (d) {
      d.open = !d.open;
      if (d.open) d.scrollIntoView({ block: "nearest", behavior: "smooth" });
    }
  };
  return <button type="button" className="sello-boton" onClick={abrir} aria-label={t("{state}: see its provenance", { state: s.texto })}><Sello {...s} /></button>;
}

function ProcedenciaDeVersion({ app, release, firmas }: { app: string; release: number; firmas: ReleaseSignature[] }) {
  const p = firmas.find((f) => !f.error)?.provenance;
  return (
    <details className="small procedencia" id={`procedencia-${release}`}>
      <summary>
        <Sello {...selloDeVersion(firmas)} />
        {" "}{t("Provenance")}
      </summary>
      {p && (
        <ol className="cadena">
          {(p.encargos ?? []).map((e) => (
            <li key={e.id}>
              <Link to={`/ruta?tab=encargos#encargo-${e.id}`}>{t("encargo {n}", { n: e.id })}</Link>
              {e.title && <> · {e.title}</>}
              {e.agent && <span className="muted"> · {t("by {who}", { who: e.agent })}</span>}
            </li>
          ))}
          <li><span className="mono">{p.commit.slice(0, 7)}</span>{p.branch && <span className="muted"> · {p.branch}</span>}</li>
          <li><Link to={`/apps/${app}/runs/${p.run}`}>{t("run #{n}", { n: p.run })}</Link></li>
          <li>
            {p.outsidePolicies
              ? t("outside its policies")
              : (p.policies ?? []).length > 0
              ? t("let out by {names}", { names: p.policies!.map((n) => `«${n}»`).join(", ") })
              : t("no policies")}
            {(p.approvedBy ?? []).length > 0 && <span className="muted"> · {t("approved by {who}", { who: p.approvedBy!.join(", ") })}</span>}
          </li>
          <li>{t("Release #{n}", { n: release })}</li>
        </ol>
      )}
      <ul className="imagenes">
        {firmas.map((f) => (
          <li key={f.id}>
            {f.service && <strong>{f.service}</strong>} <span className="mono">{f.image}</span>
            {f.error && <div style={{ color: "var(--bad)" }}>{t("not signed: {why}", { why: f.error })}</div>}
          </li>
        ))}
      </ul>
      <div className="muted">{t("Check it yourself:")} <code>cosign verify --key {`${location.origin}/api/firma/cosign.pub`} --insecure-ignore-tlog {"<"}{t("image")}{">"}</code></div>
    </details>
  );
}

const taskBadge: Record<ReleaseTask["status"], [string, string]> = {
  running: ["live", "Running"], succeeded: ["ok", "Passed"], failed: ["bad", "Failed"], skipped: ["", "Skipped"], // translated where shown
};

/** One post-deploy task under its release: status, duration, and its log on demand. */
function PostDeployTask({ app, release, task }: { app: string; release: number; task: ReleaseTask }) {
  const [log, setLog] = useState<string>();
  const [open, setOpen] = useState(false);
  const toggle = async () => {
    if (!open && log === undefined) setLog(await api.releaseTaskLog(app, release, task.name).catch((e) => String(e)));
    setOpen(!open);
  };
  const [tone, label] = taskBadge[task.status];
  return (
    <div className="small">
      <div className="row" style={{ gap: 8 }}>
        <span className="muted">{t(task.stage)}</span>
        <strong className="mono">{task.name}</strong>
        <span className={`badge ${tone}`}>{t(label)}{task.optional && task.status === "failed" ? ` (${t("optional")})` : ""}</span>
        {task.startedAt && task.finishedAt && <span className="muted">{duration(task.startedAt, task.finishedAt)}</span>}
        {task.status !== "skipped" && <button className="chip-btn" onClick={toggle}>{open ? t("Hide log") : t("Log")}</button>}
      </div>
      {task.message && task.status !== "succeeded" && <div style={{ color: task.status === "failed" ? "var(--bad)" : "var(--muted)" }}>{task.message}</div>}
      {open && <pre className="log" style={{ maxHeight: 240, marginTop: 6 }}>{log || t("No output.")}</pre>}
    </div>
  );
}

/** A banner while the newest release is verified, or after it was rolled back. */
function VerificationBanner({ name }: { name: string }) {
  const { data: rels } = usePoll(() => api.releases(name), [name], 10000);
  const newest = rels?.find((r) => !r.rollbackOf);
  if (!newest) return null;
  if (newest.verifyStatus === "verifying") {
    return <div className="alert info" style={{ marginTop: 12 }}>{t("Verifying release #{n}: {msg}. It is rolled back automatically if it breaks a service.", { n: newest.number, msg: newest.verifyMessage ?? "" })}</div>;
  }
  const recent = newest.verifiedAt && Date.now() - new Date(newest.verifiedAt).getTime() < 24 * 3600 * 1000;
  if (recent && (newest.verifyStatus === "failed" || newest.verifyStatus === "failed-kept")) {
    return <div className="alert" style={{ marginTop: 12 }}>{t("Release #{n} failed verification: {msg}", { n: newest.number, msg: newest.verifyMessage ?? "" })}</div>;
  }
  if (recent && newest.verifyStatus === "blocked") {
    return <div className="alert" style={{ marginTop: 12 }}>{t("Release #{n} was not deployed: a pre-deploy task failed ({msg}). The app keeps running its current release.", { n: newest.number, msg: newest.verifyMessage?.replace(/^(not deployed|sin desplegar): /, "") ?? "" })}</div>;
  }
  return null;
}

/**
 * Whether an encargo opens by itself for this app's explained failures: as the organization says on the AI page,
 * or the app's own choice.
 */
function AutoEncargoSetting({ app }: { app: App }) {
  const [mode, setMode] = useState<AutoEncargo | "">(app.autoEncargo ?? "");
  const [busy, setBusy] = useState(false);
  const admin = (app.role ?? session.role) === "admin";
  return (
    <div className="card stack">
      <label className="field" style={{ maxWidth: 420 }}><span>{t("Encargos for this app's failures")}</span>
        <select id="auto-encargo" value={mode} disabled={!admin || busy} onChange={(e) => {
          const m = e.target.value as AutoEncargo | "";
          setBusy(true);
          api.setAppAutoEncargo(app.name, m).then(() => { setBusy(false); setMode(m); }, (err: Error) => { setBusy(false); alert(err.message); });
        }}>
          <option value="">{t("As the organization says (AI page)")}</option>
          {(["off", "branches", "all"] as AutoEncargo[]).map((m) => <option key={m} value={m}>{t(autoEncargoName[m])}</option>)}
        </select>
      </label>
      <span className="small muted">{t("Once the diagnostician explains a failure, an encargo opens for it, as Ask an agent does. With the coding agent on, the easy ones get fixed on their own.")}</span>
    </div>
  );
}

/**
 * Who merges the app's pull requests: the person, or rendimiento once the
 * branch passes its run; and then whose yes it takes: a person's in
 * rendimiento, or any open pull request.
 */
function AutoMergeSetting({ app }: { app: App }) {
  const [mode, setMode] = useState(!app.autoMerge ? "off" : app.mergeAny ? "any" : "approved");
  const [busy, setBusy] = useState(false);
  const admin = (app.role ?? session.role) === "admin";
  return (
    <div className="card stack">
      <label className="field" style={{ maxWidth: 420 }}><span>{t("This app's pull requests")}</span>
        <select id="auto-merge" value={mode} disabled={!admin || busy} onChange={(e) => {
          const v = e.target.value;
          setBusy(true);
          api.setAppAutoMerge(app.name, v !== "off", v === "any").then(() => { setBusy(false); setMode(v); }, (err: Error) => { setBusy(false); alert(err.message); });
        }}>
          <option value="off">{t("A person merges them")}</option>
          <option value="approved">{t("rendimiento merges what a person approves here")}</option>
          <option value="any">{t("rendimiento merges any open pull request")}</option>
        </select>
      </label>
      {mode === "approved" && <span className="small muted">{t("Your yes is given in rendimiento: Merge this branch on the run's page, or accepting the encargo that delivered the branch. rendimiento opens the pull request into {branch} if there is none, merges it once the run passes and deletes the branch; the merge deploys as always. A pull request opened in GitHub waits for that yes. If it conflicts, or GitHub asks for a review first, it is not merged and the run says so.", { branch: app.defaultBranch })}</span>}
      {mode === "any" && <span className="small muted">{t("Opening the pull request into {branch} is the yes, whoever opens it: anyone who can push a branch to the repository can have it merged once its run passes. A fork's pull request is never merged, a dependency update that Renovate left open waits for a person's yes, and a branch without a pull request is only tested. If it conflicts, or GitHub asks for a review first, it is not merged and the run says so.", { branch: app.defaultBranch })}</span>}
      <AbreSolicitudes app={app} admin={admin} any={mode === "any"} />
      {mode !== "off" && <ColaIntegraSetting app={app} admin={admin} />}
    </div>
  );
}

/**
 * Whether rendimiento opens the pull request of each branch that passes. It never merges it, and one a person closed is not
 * opened again. Where any open pull request is merged, opening it would merge it: there it does nothing.
 */
function AbreSolicitudes({ app, admin, any }: { app: App; admin: boolean; any: boolean }) {
  const [on, setOn] = useState(!!app.opensPulls);
  const [busy, setBusy] = useState(false);
  return (
    <div className="stack" style={{ gap: 4 }}>
      <label className="row" style={{ gap: 8, minHeight: 44 }}>
        <input id="opens-pulls" type="checkbox" checked={on} disabled={!admin || busy || (any && !on)} onChange={(e) => {
          const v = e.target.checked;
          setBusy(true);
          api.setAppOpensPulls(app.name, v).then(() => { setBusy(false); setOn(v); }, (err: Error) => { setBusy(false); alert(err.message); });
        }} />
        <span>{t("Open the pull request of each branch that passes")}</span>
      </label>
      <span className="small muted">
        {any
          ? t("Not here: this app merges any open pull request, so opening one would merge it.")
          : t("rendimiento opens it once and never merges it: that is your yes. If you close it, it is not opened again, even if the branch changes. Dependency updates are left to their own tool.")}
        {!any && app.spec?.previews && <> {t("Each open one asks for a copy, and {n} are awake at most: the others wait in line.", { n: app.spec.previews.max ?? 3 })}</>}
      </span>
    </div>
  );
}

/**
 * The integration queue (encargo 118): what rendimiento would merge is first tested on top of the default branch, up to
 * N pull requests at once (encargo 184), and merged only if that passes. Two branches that pass alone but break a test together then
 * never both reach the default branch. Only GitHub can make the candidate today.
 */
function ColaIntegraSetting({ app, admin }: { app: App; admin: boolean }) {
  const [on, setOn] = useState(!!app.integrationQueue);
  const [size, setSize] = useState(app.integrationQueueSize ?? 3);
  const [busy, setBusy] = useState(false);
  const github = forjaOf(app) === "github";
  return (
    <div className="stack" style={{ gap: 4 }}>
      <label className="row" style={{ gap: 8 }}>
        <input id="integration-queue" type="checkbox" checked={on} disabled={!admin || busy || (!github && !on)} onChange={(e) => {
          const v = e.target.checked;
          setBusy(true);
          api.setAppIntegrationQueue(app.name, v, size).then(() => { setBusy(false); setOn(v); }, (err: Error) => { setBusy(false); alert(err.message); });
        }} />
        <span>{t("Test each one on top of {branch} before merging it", { branch: app.defaultBranch })}</span>
      </label>
      <span className="small muted">
        {github
          ? t("rendimiento merges {branch} with the pull request on a temporary branch, runs this app's steps on that commit, and merges only if they pass: two branches that pass alone but break a test together never both reach {branch}. They go in the order they were approved. If the test fails, it leaves the queue, its run says why, and the agent of its encargo is asked to update the branch.", { branch: app.defaultBranch })
          : t("Only an app on GitHub can test a pull request on top of {branch} for now.", { branch: app.defaultBranch })}
      </span>
      {on && <>
        <label className="field" style={{ maxWidth: 420 }}><span>{t("How many are tested at once")}</span>
          <select id="integration-queue-size" value={size} disabled={!admin || busy} onChange={(e) => {
            const n = Number(e.target.value);
            setBusy(true);
            api.setAppIntegrationQueue(app.name, true, n).then(() => { setBusy(false); setSize(n); }, (err: Error) => { setBusy(false); alert(err.message); });
          }}>
            {[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n === 1 ? t("Only the first") : t("Up to {n}", { n })}</option>)}
          </select>
        </label>
        <span className="small muted">{t("Each one is tested on top of {branch} and the ones ahead of it, so a test still holds when they go in. If one fails, the ones behind it are tested again without it. Never more than the runs one app may have at once (Infrastructure → Capacity), and only the first while steps wait for a node.", { branch: app.defaultBranch })}</span>
      </>}
    </div>
  );
}

/**
 * «Configuration in git» (GitOps, encargos 157 and 159). In Espejo rendimiento writes each version it deploys to a
 * repository of its own: what it ran with, which version and images, and where; what runs is still decided here. In Git
 * manda the repository decides: what is merged on its branch is what runs, read on each push and every few minutes.
 * Switching to Git manda shows first what it would change. Where it stands is always shown, with no click.
 */
function GitOpsSetting({ app }: { app: App }) {
  const [view, setView] = useState<GitOpsVista>();
  const [form, setForm] = useState({ mode: "apagado" as GitOpsMode, repo: "", branch: "main", folder: "", forma: "carpetas" as GitOpsForma, lugares: {} as Record<string, LugarGitOps> });
  const [err, setErr] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const [plan, setPlan] = useState<{ key: string; plan: PlanGit }>();
  const role = app.role ?? session.role;
  const admin = role === "admin";
  const writer = admin || role === "collaborator";
  const take = (v: GitOpsVista) => { setView(v); setForm({ mode: v.mode, repo: v.repo, branch: v.branch, folder: v.folder, forma: v.forma ?? "carpetas", lugares: v.lugares ?? {} }); };
  useEffect(() => { api.gitops(app.name).then(take, setErr); }, [app.name]);
  const run = <T,>(p: Promise<T>, then: (v: T) => void) => {
    setBusy(true);
    setErr(undefined);
    p.then((v) => { then(v); setBusy(false); }, (e) => { setErr(e); setBusy(false); });
  };
  const act = (p: Promise<GitOpsVista>) => run(p, (v) => { take(v); setPlan(undefined); });
  if (!view) return err ? <ErrorBox error={err} /> : <EsqBloques alturas={[96]} />;
  const clean = {
    repo: form.repo.trim(), branch: form.branch.trim() || "main", folder: form.folder.trim().replace(/^\/+|\/+$/g, ""),
    forma: form.forma, lugares: lugaresLimpios(form.forma, form.lugares),
  };
  const lugaresVistos = JSON.stringify(lugaresLimpios(view.forma ?? "carpetas", view.lugares ?? {}));
  const changed = form.mode !== view.mode || clean.repo !== view.repo || clean.branch !== view.branch || clean.folder !== view.folder ||
    clean.forma !== (view.forma ?? "carpetas") || JSON.stringify(clean.lugares) !== lugaresVistos;
  const key = `${clean.repo}|${clean.branch}|${clean.folder}|${clean.forma}|${JSON.stringify(clean.lugares)}`;
  // Switching to Git manda, or to another repository in it, asks for the preview first.
  const needsPreview = changed && form.mode === "git" && clean.repo !== "";
  const previewed = plan?.key === key;
  const on = view.mode !== "apagado" && view.repo !== "";
  const manda = on && view.mode === "git";
  const behind = on && !manda && view.live > 0 && view.lastRelease !== view.live;
  const where = { forja: app.forja, repo: view.repo };
  const preview = () => run(api.vistaPreviaGit(app.name, needsPreview ? clean : undefined), (pl) => setPlan({ key: needsPreview ? key : "saved", plan: pl }));
  const sync = () => run(api.sincronizarGit(app.name), (pl) => { setPlan({ key: "saved", plan: pl }); api.gitops(app.name).then(take, setErr); });
  return (
    <div className="card stack" id="gitops">
      {on ? (
        <div className="stack" style={{ gap: 4 }}>
          <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
            <span><strong>{manda ? t("Git manda") : t("Espejo")}</strong> · <a href={branchURL(where, view.branch)} target="_blank" rel="noreferrer"><code>{view.repo}</code></a> · <code>{view.branch}</code>{view.folder && <> · <code>{view.folder}/</code></>}{view.forma === "ramas" ? <> · {t("a branch per environment")}</> : view.forma === "repos" ? <> · {t("a repository per environment")}</> : null}</span>
            {manda
              ? (view.syncCommit
                ? <span className={`badge ${view.syncError ? "warn" : "ok"}`}>{t("Applied from git")} · <code>{view.syncCommit.slice(0, 7)}</code></span>
                : <span className="badge warn">{t("Not read yet")}</span>)
              : (view.lastRelease
                ? <span className="badge ok">{t("Release #{n} written", { n: view.lastRelease })}{view.lastCommit && <> · <code>{view.lastCommit.slice(0, 7)}</code></>}</span>
                : <span className="badge warn">{t("Nothing written yet")}</span>)}
          </div>
          <span className="small muted">
            {t("Running now: release #{n}.", { n: view.live || "—" })}{" "}
            {manda
              ? view.syncAt && t("Last read {when}.", { when: timeAgo(view.syncAt) })
              : view.lastAt && t("Last write {when}.", { when: timeAgo(view.lastAt) })}{" "}
            {behind && t("The repository does not have it yet: write it now.")}
          </span>
          {manda && view.syncError && <div className="alert">{t("The last read of git had problems, and what they touch was left as it runs: {msg}", { msg: view.syncError })}</div>}
          {!manda && view.lastError && <div className="alert">{t("The last write to git failed: {msg}. The deploy was not affected.", { msg: view.lastError })}</div>}
          {manda && view.desvio && Object.keys(view.desvio).length > 0 && (
            <div className="alert">{t("Something was changed by hand in {envs}: see its card in Environments.", { envs: Object.keys(view.desvio).join(", ") })}</div>
          )}
        </div>
      ) : (
        <span className="small muted">{t("This app keeps no configuration in git. rendimiento decides what runs, as always.")}</span>
      )}
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 12, flexWrap: "wrap", alignItems: "flex-end" }}>
        <label className="field" style={{ minWidth: 200 }}><span>{t("Mode")}</span>
          <select id="gitops-mode" value={form.mode} disabled={!admin || busy} onChange={(e) => setForm({ ...form, mode: e.target.value as GitOpsMode })}>
            <option value="apagado">{t("Off")}</option>
            <option value="espejo">{t("Espejo: write each version to git")}</option>
            <option value="git">{t("Git manda: what is merged in git is what runs")}</option>
          </select>
        </label>
        <label className="field" style={{ minWidth: 240, flex: 1 }}><span>{t("Configuration repository")}</span>
          <input value={form.repo} disabled={!admin || busy} placeholder={t("team/configuration")} onChange={(e) => setForm({ ...form, repo: e.target.value })} />
        </label>
        <label className="field" style={{ width: 140 }}><span>{t("Branch")}</span>
          <input value={form.branch} disabled={!admin || busy} placeholder="main" onChange={(e) => setForm({ ...form, branch: e.target.value })} />
        </label>
        <label className="field" style={{ width: 180 }}><span>{t("Folder (optional)")}</span>
          <input value={form.folder} disabled={!admin || busy} placeholder={app.name} onChange={(e) => setForm({ ...form, folder: e.target.value })} />
        </label>
      </div>
      {form.mode !== "apagado" && (
        <>
          <FormaCampos app={app} form={{ repo: clean.repo, branch: clean.branch, folder: clean.folder, forma: form.forma, lugares: form.lugares }} disabled={!admin || busy} set={(f) => setForm({ ...form, ...f })} />
          <ArbolGit app={app} form={clean} />
        </>
      )}
      <SolicitudesGit solicitudes={view.solicitudes} />
      {plan && (plan.key === "saved" ? !changed : plan.key === key) && <PlanGitCaja plan={plan.plan} />}
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        {admin && needsPreview && !previewed && <button className="primary" disabled={busy} onClick={preview}>{t("See what it would change")}</button>}
        {admin && (!needsPreview || previewed) && <button className="primary" disabled={busy || !changed} onClick={() => act(api.setGitOps(app.name, { ...form, forma: clean.forma, lugares: clean.lugares }))}>{t("Save")}</button>}
        {writer && on && !manda && <button disabled={busy || changed || !view.live} onClick={() => act(api.exportGitOps(app.name))}>{t("Write to git now")}</button>}
        {writer && manda && !changed && <button disabled={busy} onClick={preview}>{t("See what it would change")}</button>}
        {writer && manda && !changed && <button disabled={busy} onClick={sync}>{t("Sync now")}</button>}
      </div>
      {on && !changed && <PromoverGit app={app} forma={view.forma ?? "carpetas"} manda={manda} writer={writer} />}
      {on && !changed && view.renovateGit && (
        <RenovateGit app={app} view={view} r={view.renovateGit} manda={manda} admin={admin} busy={busy} set={(v) => act(api.setRenovateGit(app.name, v))} />
      )}
      {form.mode === "git"
        ? <span className="small muted">{t("A repository of its own, not the app's. What is merged on its branch is what runs: ambientes/<environment>/version.yaml says which version runs there, and base/rendimiento.yaml its settings. rendimiento reads it on each push and every few minutes; a file that cannot be used is reported and left out. Changing a version here first commits it to git. Something changed by hand in the cluster is never overwritten silently: its environment shows it, to go back to git or save it to git.")}</span>
        : <span className="small muted">{t("A repository of its own, not the app's: writing there does not start a run. Each version that is left running writes base/rendimiento.yaml, ambientes/produccion/version.yaml (number, commit and images by digest) and ambientes/produccion/destino.yaml, only the files that changed. Secrets are never written, only their names. A change made in the repository is not applied: rendimiento still decides what runs.")}</span>}
    </div>
  );
}

/**
 * «Renovate in this project» (encargo 161): in Git manda, Renovate can cover the configuration repository too. It
 * updates the third-party images (postgres, redis, an image a service runs as is) in the first environment's
 * terceros.yaml, so its pull request is tried there first and reaches production only by promotion; it never merges by
 * itself. The images rendimiento builds are not its: they move by promotion. A retention on one of those third-party
 * images becomes a Renovate rule in this repository.
 */
function RenovateGit({ app, view, r, manda, admin, busy, set }: {
  app: App; view: GitOpsVista; r: RenovateGitVista; manda: boolean; admin: boolean; busy: boolean; set: (on: boolean) => void;
}) {
  const on = !!view.renovate;
  const where = { forja: app.forja, repo: r.repo };
  return (
    <div className="stack" style={{ gap: 6, borderTop: "1px solid var(--border)", paddingTop: 10 }}>
      <div className="row" style={{ gap: 10 }}>
        <Switch
          checked={on}
          disabled={!admin || busy || (!manda && !on)}
          label={on ? t("Switch Renovate in this repository off") : t("Switch Renovate in this repository on")}
          onChange={set}
        />
        <strong>{t("Renovate in this project")}</strong>
        {on && r.commit && <span className="badge ok">{t("renovate.json written")} · <code>{r.commit.slice(0, 7)}</code></span>}
      </div>
      {!manda
        ? <span className="small muted">{t("Only in mode Git manda: in Espejo a change merged in the repository does not apply.")}</span>
        : (
          <ul className="small" style={{ margin: 0, paddingLeft: 18 }}>
            <li>
              {r.propias.length > 0
                ? t("Its images ({names}) are not Renovate's: they move by promotion, from {first} to production.", { names: r.propias.join(", "), first: r.ambiente })
                : t("The images rendimiento builds are not Renovate's: they move by promotion, from {first} to production.", { first: r.ambiente })}
            </li>
            <li>
              {r.terceros.length > 0
                ? <>{t("{images} in {file}: Renovate opens the pull request here, and it is tried first in {env}.", { images: r.terceros.join(", "), file: r.archivo, env: r.ambiente })}</>
                : <>{t("No third-party images yet. When the app uses one (postgres, redis, an image as is), it goes in {file} and Renovate opens its pull requests there.", { file: r.archivo })}</>}
              {" "}<a href={branchURL(where, r.rama)} target="_blank" rel="noreferrer"><code>{r.repo}</code> · <code>{r.rama}</code></a>
            </li>
            <li>{t("Retentions: what you decide to wait for becomes a Renovate rule in this repository.")}</li>
          </ul>
        )}
      <span className="small muted">
        {on
          ? t("It never merges by itself, and production gets a change only when it is promoted. Switching it off leaves renovate.json in the repository: delete it there to stop Renovate.")
          : t("Switching it on writes renovate.json and {file} to the repository.", { file: r.archivo })}
      </span>
    </div>
  );
}

/**
 * Whether the app's data leaves this installation to an AI outside it
 * (encargo 120): when it does not, only agents with a local model read its
 * code, runs and logs. Its rendimiento.yaml can say so too, and then this
 * switch cannot undo it.
 */
function SoloLocalSetting({ app }: { app: App }) {
  const [on, setOn] = useState(!!app.soloLocal);
  const [busy, setBusy] = useState(false);
  const admin = (app.role ?? session.role) === "admin";
  const porYaml = !!app.spec.ai?.soloLocal;
  return (
    <div className="card stack" id="solo-local">
      <div className="row" style={{ gap: 10 }}>
      <Switch
        checked={on || porYaml}
        disabled={!admin || busy || porYaml}
        onChange={(v: boolean) => {
          setBusy(true);
          api.setAppSoloLocal(app.name, v).then(() => { setBusy(false); setOn(v); }, (err: Error) => { setBusy(false); alert(err.message); });
        }}
        label={t("Its data does not leave: only agents with a local model read it")}
      />
      <strong>{t("Its data does not leave: only agents with a local model read it")}</strong>
      </div>
      <span className="small muted">
        {porYaml
          ? t("Its rendimiento.yaml says so (ai: soloLocal: true): change it there.")
          : t("Agent keys of a model outside do not see it (not its runs, logs or code), the diagnostician answers with the local model, and the coding agent does not take its encargos. Without a local model, no AI reads it.")}
      </span>
    </div>
  );
}

const roles: MemberRole[] = ["guest", "collaborator", "admin"];

/**
 * «Who enters»: for the organization's administrators. Without a list everyone in the organization enters the app with
 * their role; with one, only the people on it, each with the role given here, and the administrators always.
 */
function WhoEnters({ name }: { name: string }) {
  const [view, setView] = useState<AppAccess>();
  const [err, setErr] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const [adding, setAdding] = useState("");
  const [addRole, setAddRole] = useState<MemberRole>("guest");
  useEffect(() => { api.appAccess(name).then(setView, setErr); }, [name]);
  const act = (p: Promise<AppAccess>) => {
    setBusy(true);
    setErr(undefined);
    p.then((v) => { setView(v); setBusy(false); setAdding(""); }, (e) => { setErr(e); setBusy(false); });
  };
  if (!view) return err ? <ErrorBox error={err} /> : <EsqBloques alturas={[64, 120]} />;
  const admins = view.people.filter((p) => p.role === "admin");
  const onList = new Set(view.members.map((m) => m.login.toLowerCase()));
  const addable = view.people.filter((p) => p.role !== "admin" && !onList.has(p.login.toLowerCase()));
  return (
    <div className="card stack" id="quien-entra">
      <ErrorBox error={err} />
      {!view.list ? (
        <>
          <span className="small muted">{t("Without a list, everyone in the organization enters this app with their role in the organization.")}</span>
          <div><button disabled={busy} onClick={() => act(api.setAppList(name, true))}>{t("Choose who enters")}</button></div>
        </>
      ) : (
        <>
          <span className="small muted">{t("Only the people on this list enter this app, each with the role given here; for everyone else it does not exist. The organization's administrators always enter.")}</span>
          {admins.length > 0 && <span className="small">{t("Always enter: {who}", { who: admins.map((a) => "@" + a.login).join(", ") })}</span>}
          {view.members.length === 0 && <span className="small muted">{t("Nobody is on the list yet: only the administrators enter.")}</span>}
          {view.members.map((m) => (
            <div key={m.login} className="row between" style={{ gap: 8 }}>
              <span>@{m.login}</span>
              <span className="row" style={{ gap: 8 }}>
                <select aria-label={t("Role of @{login} on this app", { login: m.login })} value={m.role} disabled={busy}
                  onChange={(e) => act(api.setAppMember(name, m.login, e.target.value as MemberRole))}>
                  {roles.map((r) => <option key={r} value={r}>{t(memberRoleLabel[r])}</option>)}
                </select>
                <button disabled={busy} onClick={() => act(api.removeAppMember(name, m.login))}>{t("Remove")}</button>
              </span>
            </div>
          ))}
          {addable.length > 0 && (
            <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
              <select aria-label={t("Person to add")} value={adding} disabled={busy} onChange={(e) => setAdding(e.target.value)}>
                <option value="">{t("Someone of the organization…")}</option>
                {addable.map((p) => <option key={p.login} value={p.login}>@{p.login}</option>)}
              </select>
              <select aria-label={t("Their role on this app")} value={addRole} disabled={busy} onChange={(e) => setAddRole(e.target.value as MemberRole)}>
                {roles.map((r) => <option key={r} value={r}>{t(memberRoleLabel[r])}</option>)}
              </select>
              <button className="primary" disabled={busy || !adding} onClick={() => act(api.setAppMember(name, adding, addRole))}>{t("Add")}</button>
            </div>
          )}
          <div>
            <button disabled={busy} onClick={() => {
              if (confirm(t("Let everyone in the organization enter this app again, with their role? The list is forgotten."))) act(api.setAppList(name, false));
            }}>{t("Let everyone in the organization enter")}</button>
          </div>
        </>
      )}
    </div>
  );
}

const testStatus: Record<ReleaseTest["status"], [string, string]> = {
  expected: ["passed", "ok"], unexpected: ["failed", "bad"], flaky: ["failed, then passed", "warn"], skipped: ["skipped", "idle"],
};
const testState: Record<ReleaseTest["state"], string> = { advisory: "only reports", blocking: "blocks", quarantined: "set aside" };

/** A release's own tests: how each went, and whether it only reports, blocks a release, or is set aside. Failures first. */
function ReleaseTests({ tests }: { tests: ReleaseTest[] }) {
  const passed = tests.filter((x) => x.status === "expected").length;
  return (
    <details className="release-tests">
      <summary className="small">{t("Tests: {ok} of {n} passed", { ok: passed, n: tests.length })}</summary>
      <ul className="small">
        {tests.map((x) => (
          <li key={x.name}>
            <span className={`badge ${testStatus[x.status][1]}`}>{t(testStatus[x.status][0])}</span> {x.name} <span className="muted">· {t(testState[x.state])}</span>
          </li>
        ))}
      </ul>
    </details>
  );
}

/** The Settings tab: which step runs from which rung, who merges, when encargos open for failures, the app's secrets (values set here, never in git) and the danger zone. */
function Settings({ name, app, secrets }: { name: string; app: App; secrets: string[] }) {
  const nav = useNavigate();
  return (
    <div className="ajustes-app24">
      <Grupo titulo={t("Repository")}>
        <div className="card proteccion-repo">
          <div className="row between"><span className="muted">{t("Repository")}</span><a href={repoURL(app)} target="_blank" rel="noreferrer">{app.repo}</a></div>
          <div className="row between"><span className="muted">{t("Default branch")}</span><code>{app.defaultBranch}</code></div>
          <RepositorioProteccion name={name} />
        </div>
      </Grupo>
      <Grupo titulo={t("Merging")}>
        <AutoMergeSetting app={app} />
        <SoloLocalSetting app={app} />
      </Grupo>
      <Grupo titulo={t("Encargos")}><AutoEncargoSetting app={app} /></Grupo>
      {session.role === "admin" && <Grupo titulo={t("Who enters")}><WhoEnters name={name} /></Grupo>}
      <Grupo titulo={t("Secrets")}>
        {secrets.length === 0 && <div className="card"><span className="muted">{t("This app declares no secrets. Add names under")} <code>secrets:</code> {t("in rendimiento.yaml.")}</span></div>}
        {secrets.length > 0 && app.spec.previews && <p className="small muted" style={{ margin: 0 }}>{t("Each secret has a preview variant below it: the values this app's copies use under the same name, never production's. A copy goes without a secret whose preview variant is not set.")}</p>}
        {secrets.map((s) => (
          <div key={s} className="stack">
            <SecretForm app={name} secret={s} />
            {app.spec.previews && <SecretForm app={name} secret={s} preview />}
          </div>
        ))}
      </Grupo>
      <Grupo titulo={t("Configuration in git")} ancho><GitOpsSetting app={app} /></Grupo>
      <Grupo titulo={t("Rungs")} ancho><PeldanosAjustes name={name} app={app} /></Grupo>
      <Grupo titulo={t("Danger zone")} ancho peligro><DangerZone name={name} onGone={() => nav("/")} /></Grupo>
    </div>
  );
}

/** Settings about the same, under their name: side by side where there is room, or the page's width (`ancho`). */
function Grupo({ titulo, ancho, peligro, children }: { titulo: string; ancho?: boolean; peligro?: boolean; children: ReactNode }) {
  return <section className={`stack grupo-app24${ancho ? " ancho" : ""}${peligro ? " peligro" : ""}`} aria-label={titulo}><h2>{titulo}</h2>{children}</section>;
}

/**
 * Disconnect the app (rendimiento lets go, it keeps running) or delete it, after typing its name; says what would be removed.
 */
function DangerZone({ name, onGone }: { name: string; onGone: () => void }) {
  const { data: impact } = usePoll(() => api.deleteImpact(name), [name]);
  const [busy, setBusy] = useState(false);
  const run = async (what: "disconnect" | "delete") => {
    if (prompt(what === "delete" ? t("Type {name} to delete it", { name }) : t("Type {name} to disconnect it", { name })) !== name) return;
    setBusy(true);
    try {
      await (what === "delete" ? api.deleteApp(name) : api.disconnectApp(name));
      onGone();
    } catch (e) {
      alert((e as Error).message);
      setBusy(false);
    }
  };
  return (
    <div className="stack">
      <div className="card row between">
        <div style={{ flex: 1, minWidth: 240 }}>
          <strong>{t("Disconnect")}</strong>
          <div className="small muted">
            {t("Stop managing this app with rendimiento. Everything keeps running as it is now (pods, volumes, secrets, DNS), with no rendimiento labels or ownership, so it can be managed another way or migrated back later. Builds and deploys stop.")}
          </div>
        </div>
        <button disabled={busy} onClick={() => run("disconnect")}>{t("Disconnect")}</button>
      </div>
      <div className="card row between">
        <div style={{ flex: 1, minWidth: 240 }}>
          <strong>{t("Delete app")}</strong>
          <div className="small muted">
            {impact?.sharedNamespace
              ? <>{t("Deletes what rendimiento runs in namespace")} <code>{name}</code>{t("; the namespace and everything else in it stay. Also removes the DNS records rendimiento created and all history.")}</>
              : <>{t("Deletes the namespace")} <code>{name}</code> {t("and everything in it, the DNS records rendimiento created, and all history.")}</>}
            {" "}{t("The GitHub repo is not touched.")}
          </div>
          {impact && (impact.volumes.length > 0 || impact.secrets.length > 0) && (
            <div className="alert" style={{ marginTop: 8 }}>
              <strong>{t("Permanently lost:")}</strong>
              {impact.volumes.length > 0 && <div className="small">{t("Volumes and their data:")} {impact.volumes.join(", ")}</div>}
              {impact.secrets.length > 0 && <div className="small">{t("Secrets:")} {impact.secrets.join(", ")}</div>}
              {impact.adopted && <div className="small">{t("This app was migrated: these include data and secrets that existed before rendimiento.")}</div>}
            </div>
          )}
        </div>
        <button className="danger" disabled={busy} onClick={() => run("delete")}>{t("Delete")}</button>
      </div>
    </div>
  );
}

/**
 * The form for one secret's values (KEY=value lines); they go straight to the app's namespace and are never shown again.
 * Saving adds or replaces the keys written and keeps the others; the keys already set are listed by name, each removable.
 * With preview, the form is for its preview variant, <secret>-preview: what the app's copies get as <secret>, never
 * production's; saving it does not restart the app.
 */
function SecretForm({ app, secret, preview }: { app: string; secret: string; preview?: boolean }) {
  const name = preview ? `${secret}-preview` : secret;
  const [text, setText] = useState("");
  const [state, setState] = useState<"idle" | "saving" | "saved">("idle");
  const [error, setError] = useState<unknown>();
  const [keys, setKeys] = useState<string[]>();
  const loadKeys = useCallback(() => api.secretKeys(app, name).then((r) => setKeys(r.keys), () => setKeys(undefined)), [app, name]);
  useEffect(() => { loadKeys(); }, [loadKeys]);
  const write = async (data: Record<string, string | null>) => {
    setState("saving");
    setError(undefined);
    try {
      await api.putSecret(app, name, data);
      setState("saved");
      loadKeys();
      return true;
    } catch (e) {
      setError(e);
      setState("idle");
      return false;
    }
  };
  const save = async () => {
    const data: Record<string, string> = {};
    for (const line of text.split("\n")) {
      const i = line.indexOf("=");
      if (i > 0) data[line.slice(0, i).trim()] = line.slice(i + 1);
    }
    if (await write(data)) setText("");
  };
  const remove = (key: string) => {
    const ask = preview
      ? t("Remove {key} from {secret}? The app's copies go without it.", { key, secret: name })
      : t("Remove {key} from {secret}? The app restarts without it.", { key, secret });
    if (confirm(ask)) write({ [key]: null });
  };
  if (preview) {
    return (
      <div className="card stack" style={{ marginLeft: 16 }} data-secreto-vista={secret}>
        <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
          <strong className="mono">{name}</strong>
          <span className="badge">{t("Preview")}</span>
          {keys && <span className={keys.length > 0 ? "badge ok" : "badge warn"}>{keys.length > 0 ? t("set") : t("not set")}</span>}
        </div>
        <p className="small muted" style={{ margin: 0 }}>
          {keys && keys.length === 0
            ? t("Not set: the app's copies run without {secret}. Production's values are never copied to them.", { secret })
            : t("The app's copies (pull requests' and short ones en seco) read these values as {secret}, never production's.", { secret })}
        </p>
        {keys && keys.length > 0 && (
          <div className="row" style={{ flexWrap: "wrap", gap: 6 }}>
            <span className="small muted">{t("Keys set:")}</span>
            {keys.map((k) => (
              <button key={k} className="chip-btn mono" disabled={state === "saving"} title={t("Remove {key}", { key: k })} onClick={() => remove(k)}>{k}<span>×</span></button>
            ))}
          </div>
        )}
        <p className="small muted" style={{ margin: 0 }}>{t("Values are write-only and never shown again. Each key you write is added or replaced; the other keys stay. Saving does not restart the app; its copies take the change.")}</p>
        <textarea rows={2} className="mono" aria-label={t("Preview values of {secret}", { secret })} value={text} onChange={(e) => { setText(e.target.value); setState("idle"); }} placeholder={t("KEY=value\nOTHER_KEY=value")} autoComplete="off" spellCheck={false} />
        <ErrorBox error={error} />
        <div className="row">
          <button className="primary" disabled={!text.includes("=") || state === "saving"} onClick={save}>{state === "saving" ? t("Saving…") : t("Save preview secret")}</button>
          {state === "saved" && <span className="badge ok">{t("saved, copies updating")}</span>}
        </div>
      </div>
    );
  }
  return (
    <div className="card stack">
      <strong className="mono">{secret}</strong>
      {keys && keys.length > 0 && (
        <div className="row" style={{ flexWrap: "wrap", gap: 6 }}>
          <span className="small muted">{t("Keys set:")}</span>
          {keys.map((k) => (
            <button key={k} className="chip-btn mono" disabled={state === "saving"} title={t("Remove {key}", { key: k })} onClick={() => remove(k)}>{k}<span>×</span></button>
          ))}
        </div>
      )}
      <p className="small muted" style={{ margin: 0 }}>{t("Values are write-only and never shown again. Each key you write is added or replaced; the other keys stay. Saving restarts the app.")}</p>
      <textarea rows={3} className="mono" value={text} onChange={(e) => { setText(e.target.value); setState("idle"); }} placeholder={t("KEY=value\nOTHER_KEY=value")} autoComplete="off" spellCheck={false} />
      <ErrorBox error={error} />
      <div className="row">
        <button className="primary" disabled={!text.includes("=") || state === "saving"} onClick={save}>{state === "saving" ? t("Saving…") : t("Save secret")}</button>
        {state === "saved" && <span className="badge ok">{t("saved, app restarting")}</span>}
      </div>
    </div>
  );
}
