import { useEffect, useState, type ReactNode } from "react";
import { Link, Navigate, useLocation, useSearchParams } from "react-router-dom";
import { api, envApi, infraApi, session, timeAgo, type EnvCheck, type EnvNode, type EnvProblem, type EnvReport } from "../api";
import { Ajustes } from "../components/ajustes-plataforma";
import { CheckRow, conexionDe, Conexiones, conexionesDe, rank, tono24 } from "../components/conexiones";
import { EsqCosa } from "../components/esqueleto";
import { EspejoOSV } from "../components/espejo-osv";
import { Forjas } from "../components/forjas";
import { ImportarVersion } from "../components/importar-version";
import { RestoreDrills } from "../components/restore-drills";
import { Servidores } from "../components/servidores";
import { Trampas } from "../components/trampas";
import { ErrorBox, usePoll } from "../components/ui";
import { Barra24, CasaNodo, Dibujo24, EncabezadoEntorno, estadoDeNodo, Ficha24, Ir24, Panel24, Pliegue24, Sello24, Teja24, type Dib, type Parte, type Tono } from "../cotija/Entorno24";
import { MarcoAzulejo } from "../cotija/Servicios24";
import { lang, t, tn } from "../i18n";
import { AvisoDeploy, BotonActualizar, Publicada, useActualizar } from "./Version";

const categories = ["Cluster", "Networking", "TLS", "Build", "Integrations"];

/** The anchors this page has always had, and the section each one is in now. */
const anclas: Record<string, Parte> = { forjas: "conexiones", importar: "actualizaciones", seguridad: "ajustes", "espejo-osv": "ajustes" };
/** The ones that moved to the Infrastructure page. */
const enInfra = ["agente-infra", "servidores", "externos"];

/** Takes the person to the address's anchor once it is on the page: what it names arrives with the data. */
function useAncla(listo: boolean) {
  const { hash } = useLocation();
  useEffect(() => {
    if (!listo || hash.length < 2) return;
    const id = hash === "#forjas" && session.cluster ? "conexion-codigo" : decodeURIComponent(hash.slice(1));
    let veces = 0;
    const ir = () => {
      const e = document.getElementById(id);
      e?.scrollIntoView({ block: "start" });
      return !!e || ++veces > 30;
    };
    if (ir()) return;
    const cada = setInterval(() => { if (ir()) clearInterval(cada); }, 100);
    return () => clearInterval(cada);
  }, [hash, listo]);
}

/** The Environment page: where the apps live and what the platform connects to, or, on one computer, its version and where its settings are. */
export function Environment() {
  return session.cluster ? <Entorno /> : <EnEstaComputadora />;
}

/** The book's Settings page, at the part about one computer, in the reader's language. */
const LIBRO_AJUSTES = lang === "es" ? "https://aprende.rendimiento.ai/reference/config/#on-one-computer" : "https://learn.rendimiento.ai/reference/config/#on-one-computer";

/**
 * The Environment page on one computer, which has no cluster to draw: the Version card (with its switch for installing fix
 * releases) and where the settings are kept, since they change only by editing a file and restarting.
 */
function EnEstaComputadora() {
  const { data, error } = usePoll(() => envApi.published(), [], 30 * 60000);
  useAncla(!!data);
  const cabeza = (
    <EncabezadoEntorno rastro="rendimiento" titulo={t("Environment")}>
      <p data-listo={data ? "" : undefined}>{t("This computer, where your apps live: its version and its settings.")}</p>
    </EncabezadoEntorno>
  );
  if (error) return <>{cabeza}<ErrorBox error={error} /></>;
  if (!data) return <>{cabeza}<EsqCosa /></>;
  const a = data.settings;
  return (
    <div className="entorno24">
      {cabeza}
      <Publicada />
      {session.operator && <Forjas />}
      {session.operator && <div id="servidores" className="aparte-entorno24"><Servidores /></div>}
      <section className="card stack ajustes">
        <div>
          <h2 style={{ margin: 0 }}>{t("Platform settings")}</h2>
          <p className="small muted" style={{ margin: 0 }}>{t("rendimiento reads its settings from environment variables when it starts.")}{" "}
            <a href={LIBRO_AJUSTES} target="_blank" rel="noreferrer">{t("Every one is in the book")}</a></p>
        </div>
        {a ? (
          <>
            <span>{a.inside ? t("On this computer they are in this file, inside the WSL distribution (open it with {cmd}):", { cmd: a.inside }) : t("On this computer they are in this file:")}</span>
            <pre className="file">{a.path}</pre>
            <span className="small">{t("One NAME=value per line; a value there wins over the service's own. After a change, restart rendimiento so it reads it:")}</span>
            <pre className="file">{a.restart}</pre>
          </>
        ) : (
          <span className="small">{t("This rendimiento was not started by its installer, so its settings are the environment it was started with: in a container, its -e or --env-file options; by hand, the variables before the command. Change them there and start it again.")}</span>
        )}
      </section>
    </div>
  );
}

/** The sections of the page that are its own (Add-ons is another page). */
const propias = ["actualizaciones", "conexiones", "respaldos", "ajustes"];

/**
 * The Environment page of a cluster, by sections (?parte=): its status (what needs the person, the street of the nodes and
 * the checks), the updates, the connections, the backups and the settings. The nodes, the capacity, the infrastructure
 * agent, one's own servers and what leaves here are on the Infrastructure page.
 */
function Entorno() {
  const [refreshing, setRefreshing] = useState(false);
  const { data: r, error, setData, reload } = usePoll(() => envApi.report(), [], 30000);
  const [params] = useSearchParams();
  const ancla = decodeURIComponent(useLocation().hash.slice(1));
  useAncla(!!r);

  if (enInfra.includes(ancla)) return <Navigate to={`/infraestructura#${ancla}`} replace />;
  const pedida = anclas[ancla] ?? (ancla.startsWith("conexion-") ? "conexiones" : params.get("parte") ?? "");
  const parte = (propias.includes(pedida) && (pedida !== "ajustes" || session.operator) ? pedida : "estado") as Parte;

  const refresh = async () => {
    setRefreshing(true);
    try {
      setData(await envApi.report(true));
    } catch {
      reload(); // says why
    } finally {
      setRefreshing(false);
    }
  };

  const nuevas = parte === "actualizaciones";
  const cabeza = (
    <EncabezadoEntorno parte={parte} titulo={nuevas ? t("Updates") : t("Environment")} icono={nuevas ? <Dibujo24 de="package" /> : undefined}
      rastro={nuevas ? t("Environment") : r ? `rendimiento · ${r.cluster.name} ${r.cluster.version}` : "rendimiento"}>
      <p data-listo={r ? "" : undefined}>{nuevas ? t("Review the version, the restart and the changes left to apply.") : r ? comoVa(r) : t("Where your apps live, what rendimiento connects to, and what it needs from you.")}</p>
    </EncabezadoEntorno>
  );
  if (error && !r) return <>{cabeza}<ErrorBox error={error} /></>;
  if (!r) return <>{cabeza}<EsqCosa cuerpo="calle" /></>;
  return (
    <div className="entorno24">
      {cabeza}
      <MarcoAzulejo />
      <ErrorBox error={error} />
      {parte === "estado" && <Estado r={r} refresh={refresh} refreshing={refreshing} />}
      {nuevas && <Actualizaciones r={r} importar={ancla === "importar"} />}
      {parte === "conexiones" && <Conexiones key={ancla} r={r} onSynced={refresh} abierta={ancla === "forjas" ? "codigo" : ancla.replace(/^conexion-/, "")} />}
      {parte === "respaldos" && <Respaldos r={r} />}
      {parte === "ajustes" && <AjustesPlataforma key={ancla} ancla={ancla} />}
    </div>
  );
}

const esGrave = (c: EnvCheck) => c.status === "error" || (c.status === "missing" && c.required);

/** What is down and what is a notice, of the checks, the workloads, the certificates and the nodes. */
function cuentas(r: EnvReport) {
  const malos = r.checks.filter((c) => c.status !== "ok");
  const graves = malos.filter(esGrave).length;
  const llenos = r.nodes.filter((n) => estadoDeNodo(n).tono === "warn");
  return {
    malos, llenos,
    caidos: graves + r.nodes.filter((n) => !n.ready && !n.aRatos).length,
    avisos: malos.length - graves + (r.problems ?? []).length + llenos.length,
  };
}

/** How it goes, in a sentence. */
function comoVa(r: EnvReport): string {
  const { caidos, avisos } = cuentas(r);
  const va = caidos > 0 ? t("Something is down") : avisos > 0 || r.overall !== "ok" ? t("Running, with notices") : t("Everything running");
  return `${va}. ${tn(r.cluster.nodes, "{ready} of {n} node answers.", "{ready} of {n} nodes answer.", { ready: r.cluster.nodesReady })}`;
}

/** The version that runs, in a word: its release, its imported name, or its commit. */
function versionDe(v: ReturnType<typeof useActualizar>["data"]): string | undefined {
  const s = v?.status;
  if (s?.current) return s.current.importada ? s.current.version || t("imported") : `#${s.current.release ?? 0}`;
  return s?.running?.slice(0, 12);
}

function Cifra({ tono, de, nombre, children }: { tono: Tono; de: Dib; nombre: string; children: ReactNode }) {
  return <div><Sello24 tono={tono} de={de} /><div><small>{nombre}</small><strong>{children}</strong></div></div>;
}

/** A row of a panel that leads to its page. */
function Fila({ a, de, titulo, nota, children }: { a: string; de: Dib; titulo: string; nota: string; children?: ReactNode }) {
  return (
    <Link className="renglon-entorno24" to={a}>
      <Dibujo24 de={de} />
      <div><h3>{titulo}</h3><small>{nota}</small></div>
      {children}
      <Dibujo24 de="right" />
    </Link>
  );
}

/** «Status»: the figures, what needs the person, the street of the nodes and where each check is. */
function Estado({ r, refresh, refreshing }: { r: EnvReport; refresh: () => void; refreshing: boolean }) {
  const { data: apps } = usePoll(() => api.apps().catch(() => undefined), [], 60000);
  const { data: capacidad } = usePoll(() => envApi.capacity().catch(() => undefined), [], 60000);
  const { data: agente } = usePoll(() => infraApi.ver().catch(() => undefined), [], 60000);
  const { data: version } = useActualizar();
  const { malos, llenos, caidos, avisos } = cuentas(r);
  const conexiones = conexionesDe(r);
  const puestas = conexiones.filter((c) => !c.off);
  const bien = puestas.filter((c) => c.status === "ok").length;
  const respaldos = conexiones.find((c) => c.id === "respaldos")!;
  const vst = version?.status;
  const desplegar = !!vst?.manifests?.changed?.length;
  const num = versionDe(version);
  return (
    <>
      <section className="cifras-entorno24" aria-label={t("Summary")}>
        <Cifra tono={r.cluster.nodesReady === r.cluster.nodes ? "ok" : "warn"} de="server" nombre={t("Nodes ready")}>{t("{ready} of {n}", { ready: r.cluster.nodesReady, n: r.cluster.nodes })}</Cifra>
        <Cifra tono="run" de="boxes" nombre={t("Apps online")}>{apps ? t("{ready} of {n}", { ready: apps.filter((a) => a.status?.phase === "Healthy").length, n: apps.length }) : "—"}</Cifra>
        <Cifra tono="wait" de="package" nombre={t("Platform")}>{num ?? "rendimiento"}</Cifra>
        <Cifra tono={caidos ? "bad" : avisos ? "warn" : "ok"} de="alert" nombre={t("Notices")}>
          {caidos > 0 && <>{tn(caidos, "{n} is down", "{n} are down")}{avisos > 0 && " · "}</>}{(avisos > 0 || !caidos) && tn(avisos, "{n} notice open", "{n} notices open")}
        </Cifra>
      </section>

      <Necesita checks={malos} nodes={llenos} problems={r.problems ?? []} />
      <Calle nodes={r.nodes} />

      <div className="pares-entorno24">
        <Panel24 titulo={t("Checks")} lado={
          <span className="revisado-entorno24">{t("checked {when}", { when: timeAgo(r.generatedAt) })} <button onClick={refresh} disabled={refreshing}>{refreshing ? t("Checking…") : t("Check again")}</button></span>
        }>
          <Fila a="/environment?parte=conexiones" de="shield" titulo={t("Connections")} nota={t("Code, DNS, certificates and five more")}>
            <Ficha24 tono={bien === puestas.length ? "ok" : "warn"}>{t("{ready} of {n}", { ready: bien, n: puestas.length })}</Ficha24>
          </Fila>
          <Fila a="/environment?parte=respaldos" de="database" titulo={t("Backups")} nota={respaldos.checks[0]?.summary ?? respaldos.sub}>
            <Ficha24 tono={tono24[respaldos.status]}>{respaldos.estado}</Ficha24>
          </Fila>
          <Fila a="/infraestructura?parte=capacidad" de="cpu" titulo={t("Capacity")} nota={t("What each node carries, and how much runs at once")}>
            {capacidad && (capacidad.busy.length ? <Ficha24 tono="warn">{tn(capacidad.busy.length, "{n} busy node", "{n} busy nodes")}</Ficha24> : <Ficha24 tono="ok">{t("With room")}</Ficha24>)}
          </Fila>
        </Panel24>
        <Panel24 titulo={t("Platform")}>
          <Fila a="/environment?parte=actualizaciones" de="package" titulo={num ? t("Version {v}", { v: num }) : t("Version")} nota={t("See the state of the update")}>
            {desplegar ? <Ficha24 tono="warn">make deploy</Ficha24> : vst?.available ? <Ficha24 tono="run">{t("New version")}</Ficha24> : vst && <Ficha24 tono="ok">{t("Up to date")}</Ficha24>}
          </Fila>
          <Fila a="/infraestructura#agente-infra" de="bot" titulo={t("Infrastructure agent")}
            nota={agente?.ajuste.ultima ? t("Looked at the cluster {when}", { when: timeAgo(agente.ajuste.ultima) }) : t("It looks at the cluster and says what it sees")}>
            {!!agente?.hallazgos.length && <Ficha24 tono="warn">{tn(agente.hallazgos.length, "{n} thing to review", "{n} things to review")}</Ficha24>}
          </Fila>
        </Panel24>
      </div>

      <section className="panel-entorno24">
        <Pliegue24 titulo={<span className="nombre-entorno24">{t("Every check")}<small>{r.summary}</small></span>}>
          {categories.map((cat) => {
            const items = r.checks.filter((c) => c.category === cat);
            if (items.length === 0) return null;
            return <div key={cat}><h3 className="grupo-entorno24">{t(cat)}</h3>{items.map((c) => <CheckRow key={c.id} c={c} />)}</div>;
          })}
        </Pliegue24>
      </section>
    </>
  );
}

/** The street of the nodes: pressed, a house shows its figures and the way to its page. */
function Calle({ nodes }: { nodes: EnvNode[] }) {
  const [sel, setSel] = useState<string>();
  if (!nodes.length) return null;
  const n = nodes.find((x) => x.name === sel) ?? nodes.find((x) => estadoDeNodo(x).nota) ?? nodes[0];
  return (
    <Panel24 id="entorno-nodos" titulo={t("The street of the nodes")} lado={<Ir24 a="/infraestructura">{t("Compare resources")}</Ir24>}>
      <div className="calle-entorno24">
        {nodes.map((x, i) => <CasaNodo key={x.name} n={x} i={i} on={x === n} onPick={() => setSel(x.name)} />)}
      </div>
      <Nodo key={n.name} n={n} />
    </Panel24>
  );
}

function Nodo({ n }: { n: EnvNode }) {
  const { data: c } = usePoll(() => envApi.cifrasNodo(n.name).catch(() => undefined), [n.name], 60000);
  const e = estadoDeNodo(n);
  return (
    <div className="nodo-entorno24">
      <div>
        <div className="fila-entorno24"><h3>{n.name}</h3><Ficha24 tono={e.tono}>{e.nota ?? e.texto}</Ficha24></div>
        <p>{[n.roles?.length ? n.roles.join(", ") : t("worker"), n.arch, tn(n.pods, "{n} pod", "{n} pods")].join(" · ")}</p>
        <p>{n.kubelet}</p>
      </div>
      <div><Barra24 nombre={t("CPU")} v={e.cpu} /><Barra24 nombre={t("Memory")} v={e.mem} /></div>
      <div>
        {c && <><b>{tn(c.pasosHoy, "{n} step today", "{n} steps today")}</b><p>{tn(c.imagenesHoy, "{n} image", "{n} images")}</p></>}
        <Ir24 a={`/infraestructura/nodos/${encodeURIComponent(n.name)}`}>{t("Inspect the node")}</Ir24>
      </div>
    </div>
  );
}

/** «What needs you»: a notice per requirement that is not well, full node and unhealthy workload or certificate. */
function Necesita({ checks, nodes, problems }: { checks: EnvCheck[]; nodes: EnvNode[]; problems: EnvProblem[] }) {
  const [todos, setTodos] = useState(false);
  const tope = 4;
  const lista: ReactNode[] = [
    ...[...checks].sort((a, b) => rank[b.status] - rank[a.status]).map((c) => <AvisoCheck key={c.id} c={c} />),
    ...nodes.map((n) => {
      const e = estadoDeNodo(n);
      return (
        <Aviso key={`nodo-${n.name}`} titulo={`${n.name}: ${e.nota}`} accion={<Ir24 a={`/infraestructura/nodos/${encodeURIComponent(n.name)}`}>{t("See the node")}</Ir24>}>
          {n.pressure?.length ? n.pressure.join(", ") : n.unschedulable ? t("It takes no new pods.") : t("It uses {n}% of its memory.", { n: Math.round((e.mem ?? 0) * 100) })}
        </Aviso>
      );
    }),
    ...problems.map((p) => <AvisoProblema key={p.kind + p.namespace + p.name} p={p} />),
  ];
  return (
    <section aria-label={t("What needs you")} className="avisos-entorno24">
      {lista.length === 0 && <Aviso bien titulo={t("Nothing for now")}>{t("Every requirement is in place and no workload or certificate is failing.")}</Aviso>}
      {todos ? lista : lista.slice(0, tope)}
      {lista.length > tope && <button className="mas-entorno24" onClick={() => setTodos(!todos)}>{todos ? t("Show fewer") : tn(lista.length - tope, "Show {n} more", "Show {n} more")}</button>}
    </section>
  );
}

function Aviso({ grave, bien, titulo, accion, mas, children }: { grave?: boolean; bien?: boolean; titulo: ReactNode; accion?: ReactNode; mas?: ReactNode; children: ReactNode }) {
  const [ver, setVer] = useState(false);
  return (
    <div className={`aviso-entorno24 ${bien ? "ok" : grave ? "bad" : "warn"}`}>
      <Dibujo24 de={bien ? "check" : grave ? "cross" : "alert"} />
      <div><strong>{titulo}</strong><p>{children}</p></div>
      {accion}
      {mas && <button className="mas-entorno24" aria-expanded={ver} onClick={() => setVer(!ver)}>{ver ? t("Hide") : t("See")}</button>}
      {ver && <div className="detalle-entorno24">{mas}</div>}
    </div>
  );
}

/** A requirement that is not well: what it says, and its action (change its key, open its connection, or how to fix it). */
function AvisoCheck({ c }: { c: EnvCheck }) {
  const conexion = conexionDe[c.id];
  const accion = c.id === "dns" && session.operator ? <Ir24 a="/environment/llaves?llave=cloudflare">{t("Change the token")}</Ir24>
    : conexion ? <Ir24 a={`/environment?parte=conexiones#conexion-${conexion}`}>{t("See")}</Ir24> : undefined;
  return (
    <Aviso grave={esGrave(c)} titulo={c.name} accion={accion} mas={!accion && (c.details?.length || c.fix) ? (
      <>
        {c.details?.map((x) => <div key={x}>{x}</div>)}
        {c.fix && <pre className="file">{c.fix}</pre>}
      </>
    ) : undefined}>{c.summary}</Aviso>
  );
}

/** An unhealthy workload or certificate in the cluster, and how to look at it. */
function AvisoProblema({ p }: { p: EnvProblem }) {
  return (
    <Aviso titulo={<>{p.kind} <span className="mono">{p.namespace}/{p.name}</span></>} mas={<pre className="file">kubectl -n {p.namespace} describe {p.kind.toLowerCase()} {p.name}</pre>}>
      {p.reason}{p.since ? ` · ${timeAgo(p.since)}` : ""}
    </Aviso>
  );
}

/** «Updates»: the version that runs, the newest one and what updating does; and importing a version without internet. */
function Actualizaciones({ r, importar }: { r: EnvReport; importar: boolean }) {
  const { data: v, error } = useActualizar();
  const s = v?.status;
  const m = s?.manifests;
  const nombre = (x: { importada?: number; version?: string; release?: number }) => (x.importada ? x.version || t("imported") : `#${x.release ?? 0}`);
  return (
    <>
      {error && !v ? <ErrorBox error={error} /> : null}
      {v && s && (
        <div className="pares-entorno24 iguales-entorno24">
          <section className="panel-entorno24 hoja-entorno24">
            <small>{t("Your own installation")} · {r.cluster.distribution}</small>
            <h2>rendimiento {versionDe(v)}</h2>
            <div className="fila-entorno24 entre-entorno24">
              <Teja24 color="#137669" de="package" />
              {s.available ? <Ficha24 tono="run">{t("New version")}</Ficha24> : <Ficha24 tono="ok">{t("Up to date")}</Ficha24>}
            </div>
            <dl className="datos-entorno24">
              {s.latest && <div><dt>{t("Newest version")}</dt><dd>{nombre(s.latest)} · {timeAgo(s.latest.at)}</dd></div>}
              {s.latest?.sha && <div><dt>{t("Commit")}</dt><dd className="mono">{s.latest.sha.slice(0, 7)}</dd></div>}
              {m && <div><dt>{t("Manifests")}</dt><dd>{m.changed?.length ? `${t("Pending")} · make deploy` : m.applied ? t("Up to date") : t("Not known yet")}</dd></div>}
            </dl>
            <AvisoDeploy />
            {s.app && <Ir24 a={`/apps/${s.app}/releases`}>{t("Releases")}</Ir24>}
          </section>
          <section className="panel-entorno24 hoja-entorno24">
            <small>{t("Maintenance")}</small>
            <h2>{s.available ? t("Before updating") : t("Nothing to update")}</h2>
            <p>{s.available
              ? t("The page and the webhooks may stop answering for about a minute. Runs in progress start again.")
              : t("The newest version already runs here. When another one is ready, its button shows here.")}</p>
            <BotonActualizar />
            {s.available && !session.operator && <p>{t("An administrator of the platform updates it.")}</p>}
          </section>
        </div>
      )}
      <Publicada />
      {v && !s && !session.operator && <section className="panel-entorno24 hoja-entorno24"><p>{t("An administrator of the platform updates it.")}</p></section>}
      {session.operator && (
        <section className="panel-entorno24">
          <Pliegue24 id="importar" abierto={importar} titulo={<span className="nombre-entorno24">{t("Import version")}<small>{t("update without internet, from a signed package")}</small></span>}>
            <ImportarVersion />
          </Pliegue24>
        </section>
      )}
    </>
  );
}

/** «Backups»: the restore drills, and where the copies and the volumes are. */
function Respaldos({ r }: { r: EnvReport }) {
  const checks = ["backups", "backup-destination", "storage"].flatMap((id) => r.checks.filter((c) => c.id === id));
  return (
    <>
      {session.operator && <RestoreDrills />}
      <Panel24 titulo={t("Storage")}>
        <div className="caja-entorno24">
          {checks.map((c) => <CheckRow key={c.id} c={c} />)}
          {checks.length === 0 && <p>{t("Nothing is known of it yet.")}</p>}
        </div>
      </Panel24>
    </>
  );
}

/** «Settings»: each group in its fold; what moved to Infrastructure keeps its way from here. */
function AjustesPlataforma({ ancla }: { ancla: string }) {
  const nombre = (titulo: string, pie?: string) => <span className="nombre-entorno24">{titulo}{pie && <small>{pie}</small>}</span>;
  return (
    <Panel24 titulo={t("Platform settings")}>
      <Pliegue24 titulo={nombre(t("Keys and providers"))}>
        <p>{t("The keys rendimiento talks to other services with, and the settings that are tested before they change.")}</p>
        <Ir24 a="/environment/llaves">{t("Keys and settings")}</Ir24>
      </Pliegue24>
      <Pliegue24 titulo={nombre(t("Isolation and quotas"), t("who reaches each app, and how much an organization asks for"))}>
        <Ajustes />
        <Ir24 a="/infraestructura#externos">{t("What leaves here")}</Ir24>
      </Pliegue24>
      <Pliegue24 id="seguridad" abierto={ancla === "seguridad"} titulo={nombre(t("Security"), t("honeytokens for agents"))}><Trampas /></Pliegue24>
      <Pliegue24 id="espejo-osv" abierto={ancla === "espejo-osv"} titulo={nombre(t("Mirror of OSV"), t("vulnerability advisories with nothing going out"))}><EspejoOSV /></Pliegue24>
      <Pliegue24 titulo={nombre(t("Capacity of the runs"))}>
        <p>{t("How much runs at once, and which nodes take runs, is set with the nodes.")}</p>
        <Ir24 a="/infraestructura?parte=capacidad">{t("Look at the capacity")}</Ir24>
      </Pliegue24>
    </Panel24>
  );
}
