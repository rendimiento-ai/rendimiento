import { Fragment, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useParams, useSearchParams } from "react-router-dom";
import { catalogApi, timeAgo, universeApi, type Catalog, type CatalogEntry, type CatalogGroup, type Universe } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { iconos } from "../cotija/Arte";
import { Encabezado24 } from "../cotija/Metricas24";
import { Azulejo, Glifo, MarcoAzulejo, type Trazo } from "../cotija/Servicios24";
import { t, tn } from "../i18n";
import "../cotija/servicios24.css";

// Labels, blurbs and sentences are translated where shown.
const groups: { id: CatalogGroup; label: string; blurb: string }[] = [
  { id: "apps", label: "Your apps & add-ons", blurb: "Deployed by rendimiento: your apps (described by each repo's rendimiento.yaml) and installed add-ons." },
  { id: "other", label: "Elsewhere in the cluster", blurb: "Deployed another way (ArgoCD, Helm, kubectl). Apps can call them the same way; rendimiento only reads them." },
  { id: "infrastructure", label: "Cluster internals", blurb: "The cluster's own plumbing (ingress, certificates, storage, CI). Rarely something an app should call." },
];

// What services do: each kind's name, its tile, and what a card says of one that does not describe itself.
const categories: Record<string, { label: string; color: string; icon: Trazo; what: string }> = {
  web: { label: "Web & APIs", color: "#254c98", icon: "network", what: "Page or API, over {protocol}." },
  database: { label: "Databases", color: "#48569a", icon: "database", what: "Database, over {protocol}." },
  messaging: { label: "Caches & queues", color: "#b4472a", icon: "layers", what: "Cache or queue, over {protocol}." },
  ai: { label: "AI", color: "#8c3568", icon: "bot", what: "Artificial intelligence, over {protocol}." },
  storage: { label: "Storage", color: "#47753b", icon: "drive", what: "Storage, over {protocol}." },
  monitoring: { label: "Monitoring & analytics", color: "#b4472a", icon: "bell", what: "Monitoring or analytics, over {protocol}." },
  devtools: { label: "Developer tools", color: "#48569a", icon: "code", what: "Developer tool, over {protocol}." },
  platform: { label: "Platform", color: "#8c3568", icon: "gear", what: "Part of the platform, over {protocol}." },
};
const categoryOf = (e: CatalogEntry) => categories[e.category] ?? categories.platform;

const protocols: Record<string, string> = {
  http: "HTTP", https: "HTTPS", grpc: "gRPC", postgres: "PostgreSQL", redis: "Redis", mysql: "MySQL", mongodb: "MongoDB", udp: "UDP",
};
const protocolName = (p: string) => protocols[p] ?? p;

const originLabel: Record<CatalogEntry["origin"]["kind"], string> = {
  rendimiento: "rendimiento",
  addon: "add-on",
  argocd: "ArgoCD",
  helm: "Helm",
  manual: "kubectl",
};

/** From this p95 on, a call is slow (the Universe's own limit). */
const SLOW_MS = 500;
/** Cards of a group shown before its "Show all". */
const FIRST = 24;

/** The app (or add-on) a service is part of; its namespace when nobody here deployed it. */
const ownerOf = (e: CatalogEntry) => e.origin.app ?? e.namespace;

/** Its name; a need's ("PostgreSQL for shop") without the app, which is always beside it. */
const titleOf = (e: CatalogEntry) => (e.origin.app && e.title.endsWith(` for ${e.origin.app}`) ? e.title.slice(0, -` for ${e.origin.app}`.length) : e.title);

/** What a service is, in a sentence: its own description, else its kind, protocol and ready-made image. */
function sentence(e: CatalogEntry): string {
  if (e.description) return e.description;
  const image = e.origin.images?.find((i) => !i.built)?.ref.split("@")[0].split("/").pop();
  return t(categoryOf(e).what, { protocol: protocolName(e.protocol) }) + (image ? " " + t("Image {image}.", { image }) : "");
}

/** The port callers use: the one in its address, or its protocol's usual one. */
function portOf(e: CatalogEntry): string {
  const port = /^(?:\w+:\/\/)?[^/:]+:(\d+)/.exec(e.url)?.[1];
  return port ?? (e.protocol === "https" ? "443" : "80");
}

type Access = "public" | "lan" | "internal";
const accessOf = (e: CatalogEntry): Access => (e.public?.length ? "public" : e.lan ? "lan" : "internal");
const accesses: Record<Access, { label: string; filter: string; detail: string; icon: Trazo }> = {
  internal: { label: "Internal", filter: "Only internal", detail: "Inside the cluster", icon: "shield" },
  public: { label: "Public access", filter: "Public ones", detail: "Public, from the internet", icon: "external" },
  lan: { label: "Local network", filter: "On the local network", detail: "The local network", icon: "home" },
};

function Tile({ e }: { e: CatalogEntry }) {
  const c = categoryOf(e);
  // A web service people open from outside shows a screen; one only other services call, a network.
  const page = e.category === "web" && !!e.public?.length;
  return <Azulejo color={page ? "#137669" : c.color} de={page ? "monitor" : c.icon} />;
}

function Chip({ tone, icon, children }: { tone: "ok" | "warn" | "bad" | "idle"; icon: Trazo; children: ReactNode }) {
  return <span className={`ficha-servicios24 ${tone}`}><Glifo de={icon} />{children}</span>;
}

function Ready({ e }: { e: CatalogEntry }) {
  if (e.pods === 0) return <Chip tone="idle" icon="dash">{t("No pods")}</Chip>;
  const all = e.ready >= e.pods;
  return (
    <Chip tone={all ? "ok" : e.ready === 0 ? "bad" : "warn"} icon={all ? "check" : e.ready === 0 ? "cross" : "alert"}>
      {tn(e.pods, "{ready} of {n} is ready", "{ready} of {n} are ready", { ready: e.ready })}
    </Chip>
  );
}
const HighLatency = () => <Chip tone="warn" icon="alert">{t("High latency")}</Chip>;

function Latency({ p95 }: { p95: number }) {
  const ms = p95 < 1 ? "<1" : Math.round(p95).toLocaleString();
  return <>{ms} ms</>;
}

/** What the Universe measured of a service in the last hour, and where its house is on the map. */
interface Measured { p95?: number; map?: string; requests: boolean }

function measure(u: Universe | undefined): Map<string, Measured> {
  const out = new Map<string, Measured>();
  if (!u) return out;
  const systems = new Map(u.systems.map((s) => [s.id, s]));
  for (const n of u.nodes) {
    const s = n.system ? systems.get(n.system) : undefined;
    // The map leaves the cluster's internals out until the person asks for them: no link into them.
    const map = s && s.kind !== "infrastructure" ? `/universe?${new URLSearchParams({ barrio: s.barrio, pueblo: s.id, casa: n.id })}` : undefined;
    out.set(n.id, { map, requests: !!map && u.traces && (n.kind === "service" || n.kind === "workload") });
  }
  // Like the Universe: the p95 of the caller that waits the longest.
  for (const { to, metrics } of u.edges) {
    const m = out.get(to);
    if (m && metrics?.p95Ms) m.p95 = Math.max(m.p95 ?? 0, metrics.p95Ms);
  }
  return out;
}

/** What both pages read. The Universe is extra: without it there are no latencies and no links to the map. */
function useServices() {
  const { data, error, setData, reload } = usePoll(() => catalogApi.list(), [], 60000);
  const { data: universe } = usePoll(() => universeApi.get("1h"), [], 60000);
  // The cluster is still being read for the first time: ask again shortly.
  const pending = !!data?.pending;
  useEffect(() => {
    if (!pending) return;
    const id = setTimeout(reload, 3000);
    return () => clearTimeout(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pending, data]);
  const measured = useMemo(() => measure(universe), [universe]);
  return { data: pending ? undefined : data, error, setData, reload, measured };
}

/**
 * The Services page: the directory of everything running in the cluster (/services), or one of its services, with
 * how to connect, who uses it and where it comes from (/services/:ns/:name).
 */
export function Services() {
  const { ns, name } = useParams();
  const state = useServices();
  return (
    <div className="servicios24">
      <MarcoAzulejo />
      {ns && name ? <One key={`${ns}/${name}`} id={`${ns}/${name}`} {...state} /> : <Directory {...state} />}
    </div>
  );
}

type State = ReturnType<typeof useServices>;

/** A read that failed, with its button; what was already on the page stays under it. */
function Failed({ error, reload }: Pick<State, "error" | "reload">) {
  if (!error) return null;
  return (
    <div className="falla-servicios">
      <ErrorBox error={error} />
      <button className="n24-retry" onClick={reload}>{t("Try again")}</button>
    </div>
  );
}

/** When the cluster was read, and the button that reads it again. */
function Updated({ data, setData }: { data: Catalog; setData: State["setData"] }) {
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<unknown>();
  const refresh = async () => {
    setRefreshing(true);
    setError(undefined);
    try {
      setData(await catalogApi.list(true));
    } catch (e) {
      setError(e);
    } finally {
      setRefreshing(false);
    }
  };
  return (
    <>
      <div className="al-dia24">
        <span>{t("updated {when}", { when: timeAgo(data.generated) })}</span>
        <button className="enlace-servicios24" onClick={refresh} disabled={refreshing}>{refreshing ? t("Looking…") : t("Refresh")}</button>
      </div>
      <ErrorBox error={error} />
    </>
  );
}

/** Lower case, without accents. */
const plain = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

function Directory({ data, error, reload, setData, measured }: State) {
  // The filters live in the address (?q=, ?app=, ?group=, ?access=, ?all=), so a view can be shared and "back" finds it.
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const [q, setQ] = useState(params.get("q") ?? "");
  const search = useRef<HTMLInputElement>(null);
  const inUrl = params.get("q") ?? "";
  useEffect(() => {
    // The address changed on its own (a link, "back"); while the person types, the box leads.
    if (document.activeElement !== search.current) setQ(inUrl);
  }, [inUrl]);
  const app = params.get("app") ?? "";
  const group = groups.find((g) => g.id === params.get("group"))?.id;
  const access = (Object.keys(accesses) as Access[]).find((a) => a === params.get("access"));
  const all = (params.get("all") ?? "").split(",");
  const set = useCallback((change: Record<string, string>) => {
    setParams((now) => {
      const next = new URLSearchParams(now);
      for (const [k, v] of Object.entries(change)) {
        if (v) next.set(k, v);
        else next.delete(k);
      }
      return next;
    }, { replace: true });
  }, [setParams]);
  const clear = () => {
    setQ("");
    set({ q: "", app: "", group: "", access: "", all: "" });
  };

  const entries = useMemo(() => (data?.entries ?? []).map((e) => ({
    e,
    text: plain([e.id, ownerOf(e), e.title, sentence(e), e.origin.summary, e.protocol, portOf(e), t(categoryOf(e).label), e.url, e.lan ?? "",
      ...(e.public ?? []), ...(e.origin.images ?? []).map((i) => i.ref)].join(" ")),
  })), [data]);
  const owners = useMemo(() => {
    const by = new Map<CatalogGroup, Set<string>>(groups.map((g) => [g.id, new Set()]));
    for (const { e } of entries) by.get(e.group)?.add(ownerOf(e));
    return groups.map((g) => ({ ...g, names: [...by.get(g.id)!].sort((a, b) => a.localeCompare(b)), n: entries.filter(({ e }) => e.group === g.id).length }));
  }, [entries]);
  const shown = useMemo(() => {
    const words = plain(q).split(/\s+/).filter(Boolean);
    return entries
      .filter(({ e, text }) => (!app || ownerOf(e) === app) && (!group || e.group === group) && (!access || accessOf(e) === access) && words.every((w) => text.includes(w)))
      .map(({ e }) => e);
  }, [entries, q, app, group, access]);
  const filtered = !!(q || app || group || access);
  const inGroups = groups.map((g) => ({ ...g, items: shown.filter((e) => e.group === g.id) })).filter((g) => g.items.length > 0);

  return (
    <>
      <Encabezado24 icon={iconos.network} trail={`${t("Apps")} · ${t("Services")}`} title={t("Services")} motivo="puestos" flags={Math.min(2, entries.length)}>
        <p>{t("Know each service and see how it connects with the others.")}</p>
      </Encabezado24>

      <div className="filtros-servicios24" role="search">
        <label className="buscar-servicios24">
          <Glifo de="search" />
          <input ref={search} type="search" placeholder={t("Name, address, image or protocol")} aria-label={t("Search services")} value={q}
            onChange={(e) => { setQ(e.target.value); set({ q: e.target.value }); }} />
        </label>
        <select aria-label={t("App")} value={group ? `group:${group}` : app && `app:${app}`}
          onChange={(e) => {
            const [kind, value] = [e.target.value.split(":")[0], e.target.value.slice(e.target.value.indexOf(":") + 1)];
            set({ app: kind === "app" ? value : "", group: kind === "group" ? value : "" });
          }}>
          <option value="">{t("All the apps")}</option>
          {owners.filter((g) => g.n > 0).map((g) => (
            <optgroup key={g.id} label={t(g.label)}>
              <option value={`group:${g.id}`}>{t(g.label)} ({g.n})</option>
              {g.names.map((n) => <option key={n} value={`app:${n}`}>{n}</option>)}
            </optgroup>
          ))}
          {/* An address with an app that is not here: the box still says what it filters by. */}
          {app && !owners.some((g) => g.names.includes(app)) && <option value={`app:${app}`}>{app}</option>}
        </select>
        <select aria-label={t("Access")} value={access ?? ""} onChange={(e) => set({ access: e.target.value })}>
          <option value="">{t("Every access")}</option>
          {(Object.keys(accesses) as Access[]).map((a) => <option key={a} value={a}>{t(accesses[a].filter)}</option>)}
        </select>
      </div>

      <Failed error={error} reload={reload} />
      {!data ? !error && <Skeleton /> : (
        <>
          <div className="cuenta24">
            <h2 aria-live="polite">{tn(entries.length, "{shown} of {n} service", "{shown} of {n} services", { shown: shown.length })}</h2>
            {filtered && <button className="enlace-servicios24" onClick={clear}>{t("Clear filters")}</button>}
          </div>
          {shown.length === 0 && (
            <div className="panel24 vacio-servicios24">
              <h3>{filtered ? t("No service matches") : t("No services yet")}</h3>
              <p>{filtered ? t("Try another word, or clear the filters to see them all.") : t("They appear here as soon as something runs in the cluster.")}</p>
            </div>
          )}
          {inGroups.map((g) => {
            const open = all.includes(g.id) || g.items.length <= FIRST;
            return (
              <section key={g.id} aria-label={t(g.label)}>
                {(inGroups.length > 1 || g.id !== "apps") && (
                  <div className="grupo-servicios"><h3>{t(g.label)} <span>{g.items.length}</span></h3><p>{t(g.blurb)}</p></div>
                )}
                <ul className="tarjetas24">
                  {(open ? g.items : g.items.slice(0, FIRST)).map((e) => <Card key={e.id} e={e} m={measured.get(e.id)} from={location.search} />)}
                </ul>
                {!open && <button className="mas-servicios24" onClick={() => set({ all: [...all, g.id].filter(Boolean).join(",") })}>{t("Show all {n}", { n: g.items.length })}</button>}
              </section>
            );
          })}
          <Updated data={data} setData={setData} />
          <DocsHint />
        </>
      )}
    </>
  );
}

function Skeleton() {
  return (
    <Esqueleto>
      <Hueso w={190} h={28} style={{ margin: "10px 0 14px" }} />
      <div className="tarjetas24">{Array.from({ length: 6 }, (_, i) => <Hueso key={i} h={229} r={18} />)}</div>
    </Esqueleto>
  );
}

function Card({ e, m, from }: { e: CatalogEntry; m?: Measured; from: string }) {
  const slow = (m?.p95 ?? 0) >= SLOW_MS, access = accesses[accessOf(e)], owner = ownerOf(e);
  return (
    <li className="tarjeta-servicios24">
      <div className="tarjeta24-cuerpo">
        <div className="tarjeta24-cabeza">
          <Tile e={e} />
          <div>
            <small>{owner}</small>
            <h4><Link to={`/services/${e.id}`} state={{ from }} aria-label={`${owner} · ${titleOf(e)}`}>{titleOf(e)}</Link></h4>
          </div>
          <Glifo de="right" />
        </div>
        <p>{sentence(e)}</p>
        <div className="tarjeta24-salud">
          {slow && e.ready >= e.pods ? <HighLatency /> : <Ready e={e} />}
          {m?.p95 !== undefined && <b title={t("95% of the calls of the last hour took less, from whoever waits the longest")}><Latency p95={m.p95} /> <small>p95</small></b>}
        </div>
      </div>
      <div className="tarjeta24-pie">
        <span><Glifo de={access.icon} />{t(access.label)} · {portOf(e)}</span>
        {m?.requests && <Link to={m.map!} aria-label={t("Requests of {name}, in the Universe", { name: `${owner} · ${titleOf(e)}` })}>{t("Requests")} →</Link>}
      </div>
    </li>
  );
}

/** One service, in full. */
function One({ id, data, error, reload, setData, measured }: State & { id: string }) {
  const from = (useLocation().state as { from?: string } | null)?.from ?? "";
  const e = data?.entries.find((x) => x.id === id);
  const owner = e && ownerOf(e);
  const title = e ? `${titleOf(e)} · ${owner}` : id;
  return (
    <>
      <Encabezado24 icon={iconos.network} trail={`${t("Apps")} · ${t("Services")}`} title={title} motivo="puestos" flags={Math.min(2, data?.entries.length ?? 0)}>
        {e && <p className="frase24">{sentence(e)}</p>}
      </Encabezado24>
      <nav className="migas24" aria-label={t("Where you are")}>
        <Link to={`/services${from}`}>{t("Directory")}</Link>
        <Glifo de="right" />
        <span aria-current="page">{e && <Tile e={e} />}{e ? `${owner} · ${titleOf(e)}` : id}</span>
      </nav>
      <Failed error={error} reload={reload} />
      {!data && !error && (
        <Esqueleto>
          <div className="dos-servicios24"><Hueso h={420} r={18} /><Hueso h={420} r={18} /></div>
        </Esqueleto>
      )}
      {data && !e && (
        <div className="panel24 vacio-servicios24">
          <h2>{t("This service is not in the cluster")}</h2>
          <p>{t("It may have been removed or have another name now.")} <Link to="/services">{t("See the directory")}</Link></p>
        </div>
      )}
      {data && e && <Detail e={e} entries={data.entries} m={measured.get(e.id)} />}
      {data && <Updated data={data} setData={setData} />}
    </>
  );
}

function Detail({ e, entries, m }: { e: CatalogEntry; entries: CatalogEntry[]; m?: Measured }) {
  const callers = [...new Map(e.usedBy.map((u) => [`${u.app ?? u.namespace}/${u.workload}`, u])).values()];
  return (
    <div className="dos-servicios24">
      <div>
        <section className="panel24">
          <small className="sobre24">{t("Access")} · {t(accesses[accessOf(e)].detail)}</small>
          <h2>{t("How do you connect?")}</h2>
          <p>
            {sentence(e)}{" "}
            {!e.public?.length && t("It has no public address.") + " "}
            {e.networkPolicies === 0
              ? t("No network policy in its namespace: any pod in the cluster can connect.")
              : tn(e.networkPolicies, "{n} network policy limits who can connect in this namespace.", "{n} network policies limit who can connect in this namespace.")}
          </p>
          <h3>{t("From any app")}</h3>
          <Copyable text={e.url} />
          {e.group === "apps" && (
            <>
              <h3>{e.origin.app ? t("From another service of the {app} app", { app: e.origin.app }) : t("In the same namespace")}</h3>
              <Copyable text={e.shortUrl} />
            </>
          )}
          {!!e.public?.length && (
            <>
              <h3>{t("From the internet")}</h3>
              {e.public.map((u) => <a key={u} className="fuera24" href={u} target="_blank" rel="noreferrer">{u.replace("https://", "")}<Glifo de="external" /></a>)}
            </>
          )}
          {e.lan && (
            <>
              <h3>{t("From the local network")}</h3>
              {e.lanURL
                ? <a className="fuera24" href={e.lanURL} target="_blank" rel="noreferrer">{e.lan}<Glifo de="external" /></a>
                : <code>{e.lan}</code>}
              <small className="nota-servicios24">{t("LoadBalancer: anyone on the home network can reach it")}</small>
            </>
          )}
          <details>
            <summary>{t("Example for rendimiento.yaml")}</summary>
            <Copyable text={e.snippet} block />
            <small className="nota-servicios24">{t("It goes in the service that calls. It does not give network access.")}</small>
          </details>
        </section>

        {((e.endpoints ?? []).length > 0 || e.docs) && (
          <section className="panel24">
            <small className="sobre24">{t("What it exposes")}</small>
            <h2>{t("Documented routes")}</h2>
            {!!e.endpoints?.length && <ul className="rutas24">{e.endpoints.map((x) => <li key={x}>{x}</li>)}</ul>}
            {e.docs && <a className="enlace-servicios24" href={e.docs} target="_blank" rel="noreferrer">{t("API documentation ↗")}</a>}
          </section>
        )}

        <section className="panel24">
          <small className="sobre24">{t("Connections")}</small>
          <h2>{t("Who uses it")}</h2>
          {callers.length === 0 && <p>{t("Nothing found. Only plain environment values are checked; addresses stored in secrets aren't read.")}</p>}
          {callers.map((u) => {
            const there = entries.find((x) => x.id === `${u.namespace}/${u.workload}`);
            const to = there ? `/services/${there.id}` : u.app && `/apps/${u.app}`;
            const body = (
              <>
                {there ? <Tile e={there} /> : <Azulejo color="#48569a" de="gear" />}
                <span><b>{u.app ?? u.namespace} · {u.workload}</b><small>{t("via {env}", { env: u.env })}</small></span>
              </>
            );
            return to
              ? <Link key={u.namespace + u.workload} className="quien24" to={to}>{body}<Glifo de="right" /></Link>
              : <div key={u.namespace + u.workload} className="quien24">{body}</div>;
          })}
          {m?.map && <Link className="enlace-servicios24" to={m.map}>{t("Find its house in the Universe")} →</Link>}
        </section>
      </div>

      <aside>
        <section className="panel24">
          <small className="sobre24">{t("Last hour")}</small>
          <h2>{t("Health of the service")}</h2>
          <div className="fichas-servicios24">
            <Ready e={e} />
            {(m?.p95 ?? 0) >= SLOW_MS && <HighLatency />}
          </div>
          {m?.p95 !== undefined
            ? <div className="lectura24"><b><Latency p95={m.p95} /></b><span>{t("p95 latency")}<br />{t("Slow from {ms} ms on", { ms: SLOW_MS })}</span></div>
            : <p>{t("No measured calls in the last hour.")}</p>}
          {m?.requests && <Link className="explorar24" to={m.map!}>{t("Explore requests")}<Glifo de="arrow" /></Link>}
        </section>
        <section className="panel24">
          <small className="sobre24">{t("Where it comes from")}</small>
          <h2>{t("Code and deployment")}</h2>
          <p>{e.origin.summary}</p>
          <Facts e={e} />
          {e.origin.app && (
            <Link className="enlace-servicios24" to={`/${e.origin.kind === "addon" ? "addons" : "apps"}/${e.origin.app}`}>
              {e.origin.kind === "addon" ? t("See add-on") : t("See app")} →
            </Link>
          )}
        </section>
      </aside>
    </div>
  );
}

function Facts({ e }: { e: CatalogEntry }) {
  const o = e.origin;
  const rows: [string, ReactNode][] = [];
  if (o.app) rows.push([o.kind === "addon" ? t("Add-on") : t("App"), o.app]);
  rows.push([t("Service"), `${e.namespace}/${e.name}`], [t("Kind"), t(categoryOf(e).label)], [t("Deployed with"), t(originLabel[o.kind])]);
  if (o.release) rows.push([t("Release"), `#${o.release}`]);
  if (o.argoApp) rows.push([t("ArgoCD application"), o.argoApp]);
  if (o.helmRelease) rows.push([t("Helm release"), o.helmRelease]);
  if (o.repoUrl) rows.push([t("Code"), <a href={o.repoUrl} target="_blank" rel="noreferrer">{o.repoUrl.replace("https://github.com/", "")}</a>]);
  rows.push([tn(e.ports.length, "Port", "Ports"), e.ports.map((p) => (
    <div key={`${p.port}${p.name}`}>{protocolName(p.protocol)} · {p.port}{p.target && p.target !== String(p.port) ? ` → ${p.target}` : ""}{p.name ? ` (${p.name})` : ""}</div>
  ))]);
  if (e.health) rows.push([t("Health check"), `GET ${e.health}`]);
  for (const i of o.images ?? []) {
    const ref = i.ref.split("/").map((part, n) => <Fragment key={n}>{n > 0 && <>/<wbr /></>}{part}</Fragment>);
    rows.push([t("Image"), <>{i.link ? <a href={i.link} target="_blank" rel="noreferrer">{ref}</a> : ref}{i.built && <small>{t("Built from the repository")}</small>}</>]);
  }
  return <dl className="datos-servicio">{rows.map(([what, value], i) => <div key={i}><dt>{what}</dt><dd>{value}</dd></div>)}</dl>;
}

/** Text with a button that copies it. */
function Copyable({ text, block }: { text: string; block?: boolean }) {
  const [done, setDone] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setDone(true);
      setTimeout(() => setDone(false), 1500);
    } catch {
      /* clipboard blocked: the text is selectable */
    }
  };
  return (
    <div className="copiar24">
      {block ? <pre>{text}</pre> : <code>{text}</code>}
      <button onClick={copy}><span aria-live="polite">{done ? t("Copied") : t("Copy")}</span></button>
    </div>
  );
}

/** How to describe a service for others in rendimiento.yaml (catalog:). */
function DocsHint() {
  return (
    <details className="panel24 describir24">
      <summary>{t("Describe your service for others")} <span>({t("optional, in rendimiento.yaml")})</span></summary>
      <p>{t("Addresses, ports and callers are worked out automatically. Add a")} <code>catalog</code> {t("block to say what the service is and how to use it:")}</p>
      <pre className="file">{`services:
  - name: ollama-internal
    image: dustynv/ollama:r36.4.0
    port: 11434
    catalog:
      title: Ollama (llama3.2:3b on a GPU node)
      description: Local LLM inference. No API key; cluster-internal only.
      env: OLLAMA_HOST          # the variable callers usually set
      docs: https://github.com/ollama/ollama/blob/main/docs/api.md
      endpoints:
        - "POST /api/generate: complete a prompt"
        - "GET /api/tags: list installed models"`}</pre>
    </details>
  );
}
