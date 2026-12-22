import { Fragment, useEffect, useState, type ReactNode } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { api, envApi, infraApi, session, timeAgo, type CapacityView, type Corriendo, type EnvCheck, type EnvNode, type EnvReport, type EnvStatus } from "../api";
import { useAncla } from "../components/ancla";
import { AgenteInfraSeccion, hechoTexto, porQue, tituloHallazgo } from "../components/agente_infra";
import { CachesCapacidad, CachesNodoPanel } from "../components/caches-ci";
import { EsqBloques } from "../components/esqueleto";
import { TablaExternos } from "../components/externos";
import { NoExiste } from "../components/falla";
import { avisoNodo, CajonARatos, Capacidad, cores, gib, manda } from "../components/infra";
import { LoQueCorrio } from "../components/nodos";
import { Servidores } from "../components/servidores";
import { CopyButton, ErrorBox, usePoll } from "../components/ui";
import { iconos } from "../cotija/Arte";
import { colorCPU, colorMemoria, colorReserva, Medidor, Rehiletes, Sello, Trazo, type Tono } from "../cotija/Infra24";
import { Secciones24 } from "../cotija/Marco";
import { Pueblo } from "../cotija/Pueblo";
import { t, tn } from "../i18n";
import "../cotija/infra24.css";

type Parte = "nodos" | "capacidad" | "red";
const RUTA = "/infraestructura";
const direccion: Record<Parte, string> = { nodos: RUTA, capacidad: `${RUTA}?parte=capacidad`, red: `${RUTA}?parte=red` };
/** The parts an address can name by its anchor alone (the ones the Environment page had). */
const deAncla: Record<string, Parte> = { "#agente-infra": "nodos", "#limites": "capacidad", "#caches": "capacidad", "#servidores": "red", "#externos": "red" };

export function parteDe(search: string, hash: string): Parte {
  const p = new URLSearchParams(search).get("parte");
  return p === "nodos" || p === "capacidad" || p === "red" ? p : deAncla[hash] ?? "nodos";
}

const pct = (a: number | undefined, b: number) => (a === undefined || !b ? undefined : Math.min(100, Math.round((a / b) * 100)));
const cpuDe = (n: EnvNode) => pct(n.cpuUsed, n.cpuCores);
const memDe = (n: EnvNode) => pct(n.memUsed, n.memBytes);
const memReservada = (n: EnvNode) => pct(n.memReserved, n.memBytes);
const rutaNodo = (name: string) => `${RUTA}/nodos/${encodeURIComponent(name)}`;
const papel = (n: EnvNode) => (n.aRatos ? t("«A ratos»") : manda(n) ? t("Control") : t("Work node"));
/** Whether a node takes runs: not left out on this page nor by the installation's own settings. */
const tomaEjecuciones = (n: EnvNode, v: CapacityView) => !v.saved.nodesOff.includes(n.name) && !v.defaults.nodesOff.includes(n.name);

function SelloNodo({ n }: { n: EnvNode }) {
  const aviso = avisoNodo(n);
  if (!n.ready && n.aRatos) return <Sello tono="nada">{t("Off: sleeping")}</Sello>;
  return aviso ? <Sello tono={n.ready ? "warn" : "bad"}>{aviso}</Sello> : <Sello tono="ok">{t("Healthy")}</Sello>;
}

/**
 * The Infrastructure page, for a cluster: its nodes and what the infrastructure agent sees on them, how much runs at once
 * and where, and what goes in and out; each node has its own page. On one computer there is none of it.
 */
export function Infraestructura() {
  return session.cluster ? <Pagina /> : <NoExiste />;
}

function Pagina() {
  const { nombre } = useParams();
  const { search, hash } = useLocation();
  const parte = nombre ? "nodos" : parteDe(search, hash);
  const { data: r, error, setData } = usePoll(() => envApi.report(), [], 30000);
  const { data: cap, setData: setCap } = usePoll(() => envApi.capacity().catch(() => undefined), [], 60000);
  const { data: ci } = usePoll(() => api.corriendo().catch(() => undefined), [], 10000);
  // Once opened, the capacity stays while the person looks at the other parts: what is not saved yet is not lost.
  const [abierta, setAbierta] = useState(parte === "capacidad");
  useEffect(() => { if (parte === "capacidad") setAbierta(true); }, [parte]);
  const listos = r?.nodes.filter((n) => n.ready).length ?? 0;
  return (
    <div className="infra24">
      <div className="hero24">
        <div className="rastro24">{iconos.server}{t("Your cluster")}{r && ` · ${r.cluster.name}`}</div>
        <h1 {...(r ? { "data-listo": "" } : {})}>{t("Infrastructure")}</h1>
        <p>{t("See what runs on each node and where there is room.")}</p>
        <div className="infra24-escena">
          <Pueblo flags={18} />
          <Rehiletes count={Math.min(4, listos)} />
        </div>
      </div>
      <Secciones24 name={t("Infrastructure")} current={direccion[parte]} tabs={[
        { to: direccion.nodos, title: t("Nodes"), caption: t("Each machine and its load"), icon: iconos.server },
        { to: direccion.capacidad, title: t("Capacity"), caption: t("CPU and memory available"), icon: <Trazo de="cpu" />, mark: "infra24-oro" },
        { to: direccion.red, title: t("Network and services"), caption: t("Internal and external services"), icon: iconos.network, mark: "infra24-azul" },
      ]} />
      <ErrorBox error={error} />
      {!r && !error && <EsqBloques alturas={[84, 420]} className="infra24-espera" />}
      {r && nombre && <FichaNodo r={r} nombre={nombre} cap={cap} />}
      {r && !nombre && (
        <>
          <Cifras r={r} ci={ci} />
          {parte === "nodos" && <><Nodos r={r} cap={cap} setData={setData} /><div className="infra24-agente"><AgenteInfraSeccion /></div></>}
          {abierta && <div hidden={parte !== "capacidad"}><ParteCapacidad r={r} cap={cap} ci={ci} onSaved={setCap} /></div>}
          {parte === "red" && <Red r={r} />}
        </>
      )}
    </div>
  );
}

function Panel({ titulo, id, children, extra }: { titulo: string; id?: string; children: ReactNode; extra?: ReactNode }) {
  return (
    <section className="infra24-panel" id={id} aria-label={titulo}>
      <div className="infra24-cabeza"><h2>{titulo}</h2>{extra}</div>
      {children}
    </section>
  );
}

const enCurso = (ci?: Corriendo) => (ci?.ahora ?? []).flatMap((run) => (run.steps ?? []).filter((s) => s.status === "running").map((s) => ({ run, s })));

function Cifras({ r, ci }: { r: EnvReport; ci?: Corriendo }) {
  const llenos = r.nodes.filter((n) => (memDe(n) ?? 0) >= 85).length;
  const cifra = (mark: string, icon: ReactNode, nombre: string, valor: string) => (
    <div className="infra24-cifra"><i className={`mark24 ${mark}`}>{icon}</i><div><small>{nombre}</small><strong>{valor}</strong></div></div>
  );
  return (
    <section className="infra24-cifras" aria-label={t("Summary")}>
      {cifra("", iconos.server, t("Nodes"), r.cluster.nodesReady === r.cluster.nodes ? tn(r.cluster.nodes, "{n} node ready", "{n} nodes ready") : t("{ready} of {n} ready", { ready: r.cluster.nodesReady, n: r.cluster.nodes }))}
      {cifra("infra24-arena", <Trazo de="caja" />, t("Pods"), String(r.cluster.pods))}
      {cifra("infra24-azul", iconos.activity, t("Your CI steps"), ci ? tn(enCurso(ci).length, "{n} step going", "{n} steps going") : "—")}
      {cifra("infra24-oro", <Trazo de="alerta" />, t("High memory"), tn(llenos, "{n} node", "{n} nodes"))}
    </section>
  );
}

type Filtro = "todos" | "ci" | "avisos" | "ratos";
type Orden = "habitual" | "memoria" | "cpu" | "reservada";

function Nodos({ r, cap, setData }: { r: EnvReport; cap?: CapacityView; setData: (r: EnvReport) => void }) {
  const [filtro, setFiltro] = useState<Filtro>("todos");
  const [orden, setOrden] = useState<Orden>("habitual");
  const [revisando, setRevisando] = useState(false);
  const [err, setErr] = useState<unknown>();
  const pasa = { todos: () => true, ci: (n: EnvNode) => !!cap && tomaEjecuciones(n, cap), avisos: (n: EnvNode) => !!avisoNodo(n), ratos: (n: EnvNode) => !!n.aRatos }[filtro];
  const valor = { habitual: () => 0, memoria: memDe, cpu: cpuDe, reservada: memReservada }[orden];
  const nodos = r.nodes.filter(pasa).sort((a, b) => (valor(b) ?? -1) - (valor(a) ?? -1));
  const revisar = () => {
    setRevisando(true); setErr(undefined);
    envApi.report(true).then(setData, setErr).finally(() => setRevisando(false));
  };
  return (
    <Panel titulo={t("Resources by node")} extra={
      <div className="infra24-filtros">
        <select aria-label={t("Filter the nodes")} value={filtro} onChange={(e) => setFiltro(e.target.value as Filtro)}>
          <option value="todos">{t("All the nodes")}</option>
          {cap && <option value="ci">{t("They take runs")}</option>}
          <option value="avisos">{t("With notices")}</option>
          <option value="ratos">{t("«A ratos»")}</option>
        </select>
        <select aria-label={t("Order of the nodes")} value={orden} onChange={(e) => setOrden(e.target.value as Orden)}>
          <option value="habitual">{t("Usual order")}</option>
          <option value="memoria">{t("Most memory")}</option>
          <option value="cpu">{t("Most CPU")}</option>
          <option value="reservada">{t("Most reserved")}</option>
        </select>
      </div>
    }>
      <div className="infra24-fila infra24-titulos" aria-hidden="true"><span>{t("Node")}</span><span>{t("CPU")}</span><span>{t("Memory")}</span><span>{t("Reserved")}</span><span>{t("Pods")}</span></div>
      {nodos.map((n) => {
        const aviso = avisoNodo(n);
        return (
          <Link key={n.name} to={rutaNodo(n.name)} className="infra24-fila">
            <span>
              <b>{n.name}</b>
              <small>{!n.ready && n.aRatos ? t("«a ratos», off") : `${papel(n)} · ${n.arch}`}</small>
              {aviso && <small className={`infra24-nota ${n.ready ? "" : "mal"}`}><Trazo de={n.ready ? "alerta" : "mal"} />{aviso}</small>}
            </span>
            <Medidor nombre={t("CPU")} v={cpuDe(n)} color={colorCPU} />
            <Medidor nombre={t("Memory")} v={memDe(n)} color={colorMemoria} aviso={(memDe(n) ?? 0) >= 85} />
            <Medidor nombre={t("Memory reserved")} v={memReservada(n)} color={colorReserva} />
            <span className="infra24-pods"><span><span className="sr-only">{t("Pods")}: </span>{n.pods}</span><Trazo de="entrar" /></span>
          </Link>
        );
      })}
      {nodos.length === 0 && <p className="infra24-vacio">{t("No node is like that now.")}</p>}
      <div className="infra24-pie">
        <small>{t("Reserved is the memory a node's pods ask for: a new one goes only where it fits.")}<br />{t("checked {when}", { when: timeAgo(r.generatedAt) })}</small>
        <button type="button" onClick={revisar} disabled={revisando}>{revisando ? t("Checking…") : t("Check again")}</button>
      </div>
      <ErrorBox error={err} />
    </Panel>
  );
}

function Volver() {
  return <Link to={RUTA} className="infra24-enlace"><Trazo de="volver" />{t("All the nodes")}</Link>;
}

function FichaNodo({ r, nombre, cap }: { r: EnvReport; nombre: string; cap?: CapacityView }) {
  const n = r.nodes.find((x) => x.name === nombre);
  const { data: c, error } = usePoll(() => envApi.cifrasNodo(nombre), [nombre], 60000);
  useAncla(useLocation().hash.slice(1), !!n);
  const { data: agente } = usePoll(() => infraApi.ver().catch(() => undefined), [], 60000);
  if (!n) {
    return (
      <>
        <div className="infra24-barra-nodo"><Volver /></div>
        <Panel titulo={nombre}><p className="infra24-vacio">{t("The cluster has no node with that name: it may have left, or have another one now.")}</p></Panel>
      </>
    );
  }
  const toma = cap && tomaEjecuciones(n, cap);
  const vistos = (agente?.hallazgos ?? []).filter((h) => h.nodo === n.name);
  const hechos = (agente?.hechos ?? []).filter((h) => h.nodo === n.name);
  const disco = vistos.find((h) => h.tipo === "disco");
  const comando = `kubectl get pods -A --field-selector spec.nodeName=${n.name}`;
  return (
    <>
      <div className="infra24-barra-nodo"><Volver /><SelloNodo n={n} /></div>
      <Panel titulo={n.name}>
        <div className="infra24-nodo">
          <div>
            <div className="infra24-tamano">
              <h3>{`${n.cpuCores} CPU · ${gib(n.memBytes)}`}</h3>
              <Sello tono={n.ready ? "ok" : n.aRatos ? "nada" : "bad"}>{n.ready ? t("Ready") : n.aRatos ? t("Off: sleeping") : t("NotReady")}</Sello>
            </div>
            <p>{papel(n)} · {n.arch} · {tn(n.pods, "{n} pod", "{n} pods")}</p>
            <p>{n.kubelet} · {n.os}</p>
          </div>
          <div>
            <Medidor nombre={t("CPU")} v={cpuDe(n)} color={colorCPU} texto={n.cpuUsed === undefined ? t("no live usage") : cores(n.cpuUsed)} />
            <Medidor nombre={t("Memory")} v={memDe(n)} color={colorMemoria} aviso={(memDe(n) ?? 0) >= 85} texto={n.memUsed === undefined ? t("no live usage") : gib(n.memUsed)} />
          </div>
          {cap && (
            <div>
              <b>{toma ? t("It takes runs") : t("It does not take runs")}</b>
              <p>{cap.busy.includes(n.name) ? t("Too full now: new steps and builds go to other nodes until it eases.") : c ? t("{steps} in 7 days", { steps: tn(c.pasosSemana, "{n} step", "{n} steps") }) : ""}</p>
              <Link className="infra24-enlace" to={`${direccion.capacidad}#limites`}>{t("Change it in Capacity")}<Trazo de="ir" /></Link>
            </div>
          )}
        </div>
      </Panel>
      <div className="infra24-columnas">
        <div>
          <Panel titulo={t("What it carries")}>
            <div className="infra24-renglon">
              <Trazo de="caja" />
              <div><h3>{tn(n.pods, "{n} pod", "{n} pods")}</h3><p>{t("They ask for {cpu} and {mem} of memory.", { cpu: cores(n.cpuReserved), mem: gib(n.memReserved) })}</p></div>
            </div>
            {session.operator && (
              <Link className="infra24-renglon" to="/services">
                <Trazo de="capas" />
                <div><h3>{t("Services")}</h3><p>{t("What runs in the cluster, and who uses it")}</p></div>
                <Trazo de="entrar" />
              </Link>
            )}
            <details className="infra24-pliegue">
              <summary>{t("See its pods one by one")}</summary>
              <p>{t("This page does not know which pods they are. Your cluster does:")}</p>
              <div className="infra24-comando"><code>{comando}</code><CopyButton text={comando} className="small" /></div>
            </details>
          </Panel>
          <Panel titulo={t("Disk and CI caches")} id="caches"><CachesNodoPanel nodo={n.name} /></Panel>
          {n.aRatos && (
            <Panel titulo={t("On only sometimes")}>
              <div className="infra24-caja">
                <p>{n.ready
                  ? t("On only sometimes. While it is on it builds images' {arch} half and runs tests whose images have it; nothing else of yours lands here.", { arch: n.arch })
                  : t("On only sometimes, and off now: that is not a problem. Everything goes on in the other nodes, images for one architecture.")}</p>
                <CajonARatos n={n} c={c} />
              </div>
            </Panel>
          )}
        </div>
        <div>
          <Panel titulo={t("CI history")}>
            <div className="infra24-caja">
              {c ? <LoQueCorrio nodo={n.name} c={c} /> : error ? <ErrorBox error={error} /> : <EsqBloques alturas={[120]} />}
            </div>
          </Panel>
          <Panel titulo={t("Diagnosis")}>
            <details className="infra24-pliegue" open>
              <summary>{t("Resources and storage")}</summary>
              <Medidor nombre={t("CPU reserved")} v={pct(n.cpuReserved, n.cpuCores)} color={colorReserva} texto={cores(n.cpuReserved)} />
              <Medidor nombre={t("Memory reserved")} v={memReservada(n)} color={colorReserva} texto={gib(n.memReserved)} />
              {disco && <Medidor nombre={t("Disk")} v={100 - Number(disco.datos.librePct ?? 0)} color={colorReserva} aviso />}
              {n.pressure?.map((p) => <p key={p} className="infra24-mal">{p}</p>)}
              {n.unschedulable && <p className="infra24-aviso">{t("cordoned (no new pods)")}</p>}
              {!n.ready && !n.aRatos && <p className="infra24-mal">{t("The node does not answer.")}</p>}
              {n.ready && !n.pressure?.length && <p>{t("The node answers and is not under pressure.")}</p>}
              {agente?.disponible && !agente.disco && <p className="infra24-tenue">{t("Its disk is not seen: connect a metrics store with node-exporter (METRICS_URL).")}</p>}
            </details>
            {agente?.disponible && (
              <details className="infra24-pliegue" open={vistos.length > 0}>
                <summary>{t("What the infrastructure agent saw")}{vistos.length > 0 && <Sello tono="warn">{String(vistos.length)}</Sello>}</summary>
                {vistos.length === 0 && <p>{t("Nothing to fix on this node.")}</p>}
                {vistos.map((h) => <p key={h.id}><b>{tituloHallazgo(h)}</b><br />{porQue(h)}</p>)}
                {hechos.map((h) => <p key={h.id} className="infra24-tenue">{timeAgo(h.at)} · {hechoTexto(h)}{!h.ok && ` ${t("It could not: {why}", { why: h.error ?? "" })}`}</p>)}
                <Link className="infra24-enlace" to={`${RUTA}#agente-infra`}>{t("See the agent")}<Trazo de="ir" /></Link>
              </details>
            )}
          </Panel>
        </div>
      </div>
    </>
  );
}

const tonoDe: Record<EnvStatus, Tono> = { ok: "ok", warning: "warn", missing: "bad", error: "bad" };
const estadoDe: Record<EnvStatus, string> = { ok: "OK", warning: "Attention", missing: "Missing", error: "Error" };

function SelloRevision({ c }: { c: EnvCheck }) {
  return c.off ? <Sello tono="nada">{t("Not set up")}</Sello> : <Sello tono={tonoDe[c.status]}>{t(estadoDe[c.status])}</Sello>;
}

function ParteCapacidad({ r, cap, ci, onSaved }: { r: EnvReport; cap?: CapacityView; ci?: Corriendo; onSaved: (v: CapacityView) => void }) {
  useAncla(useLocation().hash.slice(1), !!cap);
  const total = cap ? cap.saved.parallelRuns || cap.defaults.parallelRuns : 0;
  const corren = ci?.ahora.filter((x) => x.status === "running").length ?? 0;
  const esperan = ci?.ahora.filter((x) => x.status === "queued").length ?? 0;
  const pasos = enCurso(ci);
  const almacen = ["storage", "backups", "backup-destination"].flatMap((id) => r.checks.filter((c) => c.id === id));
  return (
    <>
      <Panel titulo={t("CI capacity")}>
        {cap && ci && (
          <div className="infra24-caja">
            <Medidor nombre={t("{n} of {total} runs at once", { n: corren, total })} v={pct(corren, total)} color={colorCPU} aviso={corren > 0 && corren >= total} />
            <p className="infra24-tenue">
              {t("Your organization's.")} {corren >= total ? t("No room left") : tn(total - corren, "Room for one more", "Room for {n} more")} · {esperan ? tn(esperan, "{n} waiting its turn", "{n} waiting their turn") : t("None waiting")}
            </p>
          </div>
        )}
        {pasos.map(({ run, s }) => (
          <Link key={`${run.id}/${s.id}`} className="infra24-renglon" to={`/apps/${run.app}/runs/${run.id}`}>
            {iconos.activity}
            <div><h3>{s.id}</h3><p>{run.app} · #{run.id}{s.startedAt && ` · ${timeAgo(s.startedAt)}`}</p></div>
            <Sello tono="run">{t("Going")}</Sello>
            <Trazo de="entrar" />
          </Link>
        ))}
        {ci && pasos.length === 0 && <p className="infra24-vacio">{t("No step is running now.")}</p>}
      </Panel>
      {almacen.length > 0 && (
        <Panel titulo={t("Storage and backups")}>
          {almacen.map((c) => (
            <Link key={c.id} className="infra24-renglon" to="/environment?parte=respaldos">
              <Trazo de={c.id === "storage" ? "capas" : "disco"} />
              <div><h3>{c.name}</h3><p>{c.summary}</p></div>
              <SelloRevision c={c} />
              <Trazo de="entrar" />
            </Link>
          ))}
        </Panel>
      )}
      <Panel titulo={t("Disk and CI caches")} id="caches"><CachesCapacidad rutaNodo={rutaNodo} /></Panel>
      <div id="limites"><Capacidad nodes={r.nodes} onSaved={onSaved} /></div>
    </>
  );
}

function Red({ r }: { r: EnvReport }) {
  const { data: v, error, setData } = usePoll(() => (session.operator ? envApi.externos() : Promise.resolve(undefined)), [], 120000);
  useAncla(useLocation().hash.slice(1), !!v || !!error || !session.operator);
  const aislamiento = r.checks.find((c) => c.id === "build-isolation");
  const aqui = v?.dependencias.filter((d) => d.estado === "local") ?? [];
  const afuera = v?.dependencias.filter((d) => d.estado === "externo") ?? [];
  const lista = (xs: typeof aqui) => <dl>{xs.map((d) => <Fragment key={d.id}><dt>{d.name}</dt><dd>{d.host ? <code>{d.host}</code> : "—"}</dd></Fragment>)}</dl>;
  return (
    <>
      <Panel titulo={t("Network and services")}>
        {v && (
          <>
            <details className="infra24-pliegue" open>
              <summary>{t("Inside your network")} · {tn(aqui.length, "{n} service", "{n} services")}</summary>
              {aqui.length > 0 ? lista(aqui) : <p>{t("None of what the platform uses is at home.")}</p>}
            </details>
            <details className="infra24-pliegue">
              <summary>{t("Outside")} · {tn(afuera.length, "{n} provider", "{n} providers")}</summary>
              {afuera.length > 0 ? lista(afuera) : <p>{t("Nothing external")}</p>}
              <Link className="infra24-enlace" to="/environment?parte=conexiones">{t("Review the connections")}<Trazo de="ir" /></Link>
            </details>
          </>
        )}
        {aislamiento && (
          <details className="infra24-pliegue" open={aislamiento.status !== "ok"}>
            <summary>{aislamiento.name}<SelloRevision c={aislamiento} /></summary>
            <p>{aislamiento.summary}</p>
            {aislamiento.details?.map((d) => <p key={d} className="infra24-tenue">{d}</p>)}
            {aislamiento.status !== "ok" && aislamiento.fix && <p>{aislamiento.fix}</p>}
          </details>
        )}
        {!v && !error && session.operator && <EsqBloques alturas={[110]} />}
        <ErrorBox error={error} />
        {!v && !aislamiento && !session.operator && <p className="infra24-vacio">{t("Only the platform's administrators see this.")}</p>}
      </Panel>
      {v && <div id="externos"><TablaExternos v={v} setData={setData} /></div>}
      {session.operator && <div id="servidores"><Servidores /></div>}
    </>
  );
}
