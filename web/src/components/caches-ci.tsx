/**
 * The CI caches on the nodes' disks (Ruta 358), on the Infrastructure page: what each node has, whose each cache is, why
 * a node takes no steps; what would go, chosen and confirmed by an administrator; and the maintenance that does it alone.
 */
import { useState } from "react";
import { Link } from "react-router-dom";
import { cachesApi, session, timeAgo, type AjusteCaches, type BuildkitCache, type CacheCI, type CacheLimpia, type CachesNodo, type CachesVista, type TareaCaches } from "../api";
import { useConexion } from "../conexion";
import { colorReserva, Medidor, Sello, Trazo } from "../cotija/Infra24";
import { locale, t, tn } from "../i18n";
import { apagado } from "./conexion-aviso";
import { motivo } from "./espera-nodo";
import { EsqBloques } from "./esqueleto";
import { gib } from "./infra";
import { ErrorBox, usePoll } from "./ui";

const useCaches = () => usePoll(() => cachesApi.ver(), [], 15000);
const usado = (n: CachesNodo) => (n.librePct === undefined ? undefined : Math.round(100 - n.librePct));
const libre = (n: CachesNodo) => (n.librePct === undefined ? "" : t("{n}% free", { n: n.librePct.toLocaleString(locale, { maximumFractionDigits: 1 }) }));

function resultadoDe(m: CacheLimpia["motivo"]): string {
  switch (m) {
    case "borrada": return t("removed");
    case "en-uso": return t("a step is using it");
    case "usada": return t("a step used it after the measure");
    case "no-esta": return t("it was no longer there");
    case "montada": return t("another disk is mounted inside");
    case "meta": return t("not needed: the target was reached");
    case "nombre": return t("not a CI cache");
    default: return t("it could not be removed");
  }
}

/** The disk of a node and why it takes no steps. */
function Disco({ n, v }: { n: CachesNodo; v: CachesVista }) {
  const bajo = n.librePct !== undefined && n.librePct < v.ajuste.disparoPct;
  const razones = n.motivos.map((m) => [m, motivo(m)]).filter(([, x]) => x);
  return (
    <>
      {n.guarda && <Medidor nombre={t("Disk in use")} v={usado(n)} color={colorReserva} aviso={bajo} texto={libre(n) || undefined} />}
      {n.guarda && n.librePct === undefined && <p className="infra24-tenue">{t("Its disk is not seen: connect a metrics store with node-exporter (METRICS_URL).")}</p>}
      {razones.length > 0 && (
        <>
          <p><b>{t("Why it does not take every step now")}</b></p>
          <ul className="infra24-cache-motivos">{razones.map(([c, x]) => <li key={c}>{x}</li>)}</ul>
        </>
      )}
      {n.guarda && bajo && n.librePct! >= v.pisoPct && (
        <p className="infra24-aviso">{t("Little room left: under {n}% free, tests with a cache stop going to this node.", { n: v.pisoPct })}</p>
      )}
    </>
  );
}

const quien = (c: CacheCI) => (c.app ? `${c.app} · ${c.paso}${(c.lugar ?? 1) > 1 ? ` · ${t("cache {n}", { n: c.lugar! })}` : ""}` : t("No step that ran lately has it"));

/** A node's caches: what is there, and an administrator's choice of what goes. */
export function CachesNodoPanel({ nodo }: { nodo: string }) {
  const { data: v, error, setData } = useCaches();
  const conexion = useConexion();
  const [elegidas, setElegidas] = useState<CacheCI[]>();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const n = v?.nodos.find((x) => x.nodo === nodo);
  if (!v || !n) return <div className="infra24-caja">{error ? <ErrorBox error={error} /> : v ? <p className="infra24-tenue">{t("The cluster did not say anything of this node's disk.")}</p> : <EsqBloques alturas={[120]} />}</div>;
  const correr = (f: () => Promise<CachesVista>) => {
    setBusy(true); setErr(undefined);
    f().then((x) => { setData(x); setElegidas(undefined); }, setErr).finally(() => setBusy(false));
  };
  const bk = v.buildkit.filter((b) => b.nodo === nodo);
  const tareas = v.tareas.filter((x) => x.nodo === nodo && x.que === "limpiar").slice(0, 5);
  const admin = session.operator;
  // What was measured again since it was chosen is no longer what the person saw.
  const van = elegidas?.filter((c) => n.caches.some((x) => x.nombre === c.nombre && x.usada === c.usada && !x.enUso));
  const suma = (xs: CacheCI[]) => xs.reduce((s, c) => s + c.bytes, 0);
  const poner = (c: CacheCI, si: boolean) => setElegidas((xs) => (si ? [...(xs ?? []), c] : (xs ?? []).filter((x) => x.nombre !== c.nombre)));
  return (
    <>
      <div className="infra24-caja">
        <Disco n={n} v={v} />
        {!n.guarda && <p>{t("This node keeps no test caches on its own disk: here a test's cache is a volume, and the storage decides which disk holds it.")}</p>}
        {n.guarda && (
          <>
            <p>
              {n.medidaAt
                ? t("{size} in {n}; {free} can be recovered.", { size: gib(n.ocupan), n: tn(n.caches.length, "{n} cache", "{n} caches"), free: gib(n.recuperable) })
                : t("Not measured yet.")}
              {n.medidaAt && <span className="infra24-tenue"> {t("Measured {when}.", { when: timeAgo(n.medidaAt) })}</span>}
            </p>
            {n.error && <p className="infra24-aviso">{t("The last measure could not be made: {why}", { why: n.error })}</p>}
            {n.restos > 0 && <p className="infra24-tenue">{t("{size} left by a cleaning cut short: the next one finishes it.", { size: gib(n.restos) })}</p>}
            {n.ajenas > 0 && <p className="infra24-tenue">{tn(n.ajenas, "{n} thing there is not a CI cache ({size}): it is never removed from here.", "{n} things there are not CI caches ({size}): they are never removed from here.", { size: gib(n.ajenasBytes) })}</p>}
          </>
        )}
      </div>
      {n.caches.length > 0 && (
        <div className="infra24-cache-lista" role="group" aria-label={t("CI caches, the least used first")}>
          {n.caches.map((c) => {
            const va = !!van?.some((x) => x.nombre === c.nombre);
            const cuerpo = (
              <>
                <span><b>{quien(c)}</b><small>{c.nombre}</small><small>{c.enUso ? t("in use now: it stays") : t("last used {when}", { when: timeAgo(c.usada) })}</small></span>
                <strong>{gib(c.bytes)}</strong>
              </>
            );
            return elegidas
              ? <label key={c.nombre} className="infra24-cache"><input type="checkbox" checked={va} disabled={busy || c.enUso} onChange={(e) => poner(c, e.target.checked)} />{cuerpo}</label>
              : <div key={c.nombre} className="infra24-cache">{cuerpo}</div>;
          })}
        </div>
      )}
      {n.guarda && admin && (
        <div className="infra24-cache-pie">
          {n.abierta && <Sello tono="run">{n.abierta === "limpiar" ? t("Cleaning") : t("Measuring the disk")}</Sello>}
          {!n.abierta && !elegidas && (
            <>
              <button type="button" {...apagado(conexion, busy)} onClick={() => correr(() => cachesApi.medir(nodo))}>{t("Measure now")}</button>
              {n.caches.length > 0 && <button type="button" disabled={busy} onClick={() => setElegidas(n.caches.filter((c) => c.sugerida))}>{t("Choose what to remove…")}</button>}
            </>
          )}
          {!n.abierta && elegidas && van && (
            <>
              <p role="status">
                {van.length > 0
                  ? t("{n} will be removed: up to {size}. The tests that had them start from zero once. One a step uses meanwhile stays.", { n: tn(van.length, "{n} cache", "{n} caches"), size: gib(suma(van)) })
                  : t("Choose the caches to remove. The least used ones come first.")}
              </p>
              <button type="button" className="danger" {...apagado(conexion, busy || van.length === 0)} onClick={() => correr(() => cachesApi.limpiar(nodo, van))}>{tn(van.length, "Yes, remove {n} cache", "Yes, remove {n} caches")}</button>
              <button type="button" disabled={busy} onClick={() => setElegidas(undefined)}>{t("Cancel")}</button>
            </>
          )}
        </div>
      )}
      <ErrorBox error={err} />
      {bk.map((b) => <Buildkit key={b.demonio} b={b} v={v} setData={setData} />)}
      {tareas.length > 0 && (
        <details className="infra24-pliegue">
          <summary>{t("Last cleanings")}</summary>
          {tareas.map((x) => <Tarea key={x.id} x={x} v={v} />)}
        </details>
      )}
    </>
  );
}

/** A cleaning: who, how much it got back, and what stayed and why. */
function Tarea({ x, v }: { x: TareaCaches; v: CachesVista }) {
  const r = x.resultado;
  const idas = r?.caches.filter((c) => c.motivo === "borrada") ?? [];
  const quedan = r?.caches.filter((c) => c.motivo !== "borrada") ?? [];
  const pct = r?.total ? (r.despues / r.total) * 100 : undefined;
  return (
    <div className="infra24-cache-tarea">
      <p>
        <b>{x.demonio ? [t("BuildKit's cache"), x.demonio, x.nodo].filter(Boolean).join(" · ") : x.nodo}</b> · {timeAgo(x.pedidaAt)} · {x.sola ? t("the maintenance, by itself") : t("asked by {who}", { who: x.por })}
        {(x.estado === "pedida" || x.estado === "en-curso") && <> · {t("Going")}</>}
        {x.estado === "interrumpida" && <> · {t("cut short: the next one finishes it")}</>}
      </p>
      {r?.buildkit && (
        <p>{r.buildkit.ocupado
          ? t("It was building: nothing was removed.")
          : t("Removed {n}: {size}.", { n: tn(r.buildkit.registros, "{n} record", "{n} records"), size: gib(r.buildkit.bytes) })}</p>
      )}
      {r && r.total > 0 && <p>{t("Removed {n}. Free: {before} → {after}.", { n: tn(idas.length, "{n} cache", "{n} caches"), before: gib(r.antes), after: gib(r.despues) })}</p>}
      {pct !== undefined && x.estado === "hecha" && (pct < v.pisoPct
        ? <p className="infra24-aviso">{t("It still has under {n}% free: what fills it is not CI's caches. Free space there by hand.", { n: v.pisoPct })}</p>
        : x.sola && r!.despues < x.metaBytes && <p>{t("The target was not reached: no more caches could go.")}</p>)}
      {quedan.length > 0 && <ul>{quedan.map((c) => <li key={c.nombre}><code>{c.nombre}</code>: {resultadoDe(c.motivo)}</li>)}</ul>}
      {x.error && <p className="infra24-aviso">{t("It could not: {why}", { why: x.error })}</p>}
    </div>
  );
}

/** A BuildKit daemon's cache, and an administrator's cleaning of it: what would go, seen first, then confirmed. */
function Buildkit({ b, v, setData }: { b: BuildkitCache; v: CachesVista; setData: (v: CachesVista) => void }) {
  const conexion = useConexion();
  const [previa, setPrevia] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const correr = (f: () => Promise<CachesVista>) => {
    setBusy(true); setErr(undefined);
    f().then((x) => { setData(x); setPrevia(false); }, setErr).finally(() => setBusy(false));
  };
  const n = v.buildkitHoras;
  const mostrar = session.operator && !b.abierta;
  return (
    <div role="group" aria-label={`${t("BuildKit's cache")} · ${b.demonio}`}>
      <div className="infra24-renglon">
        <Trazo de="capas" />
        <div>
          <h3>{t("BuildKit's cache")} · {b.demonio}</h3>
          <p>{b.medidaAt ? t("{total}; up to {free} can be cleaned.", { total: gib(b.total), free: gib(b.limpiable) }) : t("Not measured yet.")}{b.medidaAt && ` ${t("Measured {when}.", { when: timeAgo(b.medidaAt) })}`}</p>
          {b.error && <p>{t("The last measure could not be made: {why}", { why: b.error })}</p>}
        </div>
        {b.abierta ? <Sello tono="run">{b.abierta === "limpiar" ? t("Cleaning") : t("Measuring the disk")}</Sello> : b.ocupado && <Sello tono="run">{t("Building now")}</Sello>}
      </div>
      {mostrar && !previa && (
        <div className="infra24-cache-pie">
          <button type="button" {...apagado(conexion, busy)} onClick={() => correr(() => cachesApi.medirBuildkit(b.demonio))}>{t("Measure now")}</button>
          {b.medidaAt && <button type="button" disabled={busy} onClick={() => setPrevia(true)}>{t("See what would be cleaned…")}</button>}
        </div>
      )}
      {mostrar && previa && b.medidaAt && (
        <div className="infra24-cache-pie">
          <p role="status">
            {b.limpiable > 0
              ? t("Up to {size} of {total} will go. {stays} stays: what is in use, what builds used in the {n} hours before the measure, and what that needs. An image whose layers go takes longer to build once.", { size: gib(b.limpiable), total: gib(b.total), stays: gib(b.total - b.limpiable), n })
              : t("Nothing to clean: all of it is in use, or builds used it in the last {n} hours.", { n })}
            {b.limpiable > 0 && b.ocupado && <> <b>{t("It is building now: it can be cleaned when it ends.")}</b></>}
          </p>
          {b.limpiable > 0 && <button type="button" className="danger" {...apagado(conexion, busy || b.ocupado)} onClick={() => correr(() => cachesApi.limpiarBuildkit(b.demonio, b.medidaAt!))}>{t("Yes, clean up to {size}", { size: gib(b.limpiable) })}</button>}
          <button type="button" disabled={busy} onClick={() => setPrevia(false)}>{t("Cancel")}</button>
        </div>
      )}
      <ErrorBox error={err} />
    </div>
  );
}

/** The whole cluster's: every node's disk, the maintenance, the volumes and BuildKit. */
export function CachesCapacidad({ rutaNodo }: { rutaNodo: (n: string) => string }) {
  const { data: v, error, setData } = useCaches();
  if (!v) return <div className="infra24-caja">{error ? <ErrorBox error={error} /> : <EsqBloques alturas={[160]} />}</div>;
  const nodos = v.nodos.filter((n) => n.guarda || n.librePct !== undefined);
  const limpiezas = v.tareas.filter((x) => x.que === "limpiar").slice(0, 8);
  return (
    <>
      {nodos.map((n) => (
        <Link key={n.nodo} to={`${rutaNodo(n.nodo)}#caches`} className="infra24-renglon">
          <Trazo de="disco" />
          <div>
            <h3>{n.nodo}</h3>
            <p>{[n.guarda && (n.medidaAt ? t("CI caches: {size}; {free} can be recovered", { size: gib(n.ocupan), free: gib(n.recuperable) }) : t("CI caches not measured yet")), ...n.motivos.map(motivo)].filter(Boolean).join(" · ") || t("It takes steps")}</p>
            <Medidor nombre={t("Disk in use")} v={usado(n)} color={colorReserva} aviso={n.librePct !== undefined && n.librePct < v.ajuste.disparoPct} texto={libre(n) || undefined} />
          </div>
          <Trazo de="entrar" />
        </Link>
      ))}
      {nodos.length === 0 && <p className="infra24-vacio">{t("No node's disk is seen: there is no node «a ratos», nor a metrics store with node-exporter (METRICS_URL).")}</p>}
      <Mantenimiento key={v.ajuste.at ?? ""} v={v} setData={setData} />
      {v.volumenes.length > 0 && (
        <details className="infra24-pliegue">
          <summary>{t("Caches in volumes")} · {tn(v.volumenes.length, "{n} volume", "{n} volumes")}</summary>
          <p className="infra24-tenue">{t("Their storage decides which disks hold them, so they are not counted on any node. The size is the most each one may hold.")}</p>
          <dl>{v.volumenes.map((x) => [<dt key={x.nombre}>{x.app}</dt>, <dd key={`${x.nombre} `}><code>{x.nombre}</code> · {gib(x.bytes)}</dd>])}</dl>
        </details>
      )}
      {v.buildkit.length > 0 && (
        <details className="infra24-pliegue">
          <summary>{t("BuildKit's cache")} · {gib(v.buildkit.reduce((s, b) => s + b.total, 0))}</summary>
          {v.buildkit.map((b) => <Buildkit key={b.demonio} b={b} v={v} setData={setData} />)}
        </details>
      )}
      {limpiezas.length > 0 && (
        <details className="infra24-pliegue">
          <summary>{t("Last cleanings")}</summary>
          {limpiezas.map((x) => <Tarea key={x.id} x={x} v={v} />)}
        </details>
      )}
    </>
  );
}

/** The maintenance's switch, its two percents and its size limit. */
function Mantenimiento({ v, setData }: { v: CachesVista; setData: (v: CachesVista) => void }) {
  const conexion = useConexion();
  const [a, setA] = useState<AjusteCaches>(v.ajuste);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const admin = session.operator;
  const cambio = a.encendido !== v.ajuste.encendido || a.metaPct !== v.ajuste.metaPct || a.disparoPct !== v.ajuste.disparoPct || (a.topeGiB ?? null) !== (v.ajuste.topeGiB ?? null);
  const guardar = () => {
    setBusy(true); setErr(undefined);
    cachesApi.guardar({ encendido: a.encendido, metaPct: a.metaPct, disparoPct: a.disparoPct, topeGiB: a.topeGiB ?? null }).then(setData, setErr).finally(() => setBusy(false));
  };
  const numero = (nombre: string, k: "metaPct" | "disparoPct", min: number, max: number) => (
    <label className="field"><span>{nombre}</span>
      <input type="number" min={min} max={max} disabled={!admin || busy} value={a[k] || ""} onChange={(e) => setA({ ...a, [k]: Number(e.target.value) })} />
    </label>
  );
  return (
    <div className="infra24-cache-ajuste">
      <label>
        <input type="checkbox" checked={a.encendido} disabled={!admin || busy} onChange={(e) => setA({ ...a, encendido: e.target.checked })} />
        <span><b>{t("Clean the CI caches by itself")}</b><small>{t("When a node falls under the first percent, it removes its least used CI caches until it reaches the second. If that is not enough, it cleans what BuildKit has not used in {n} hours. Never what is in use, nor a CI cache used in the last hour, nor anything that is not a cache.", { n: v.buildkitHoras })}</small></span>
      </label>
      <div className="form-grid">
        {numero(t("It starts under (% free)"), "disparoPct", v.pisoPct, 57)}
        {numero(t("Its target (% free)"), "metaPct", v.pisoPct + 3, 60)}
        <label className="field"><span>{t("Size limit (GiB)")}</span>
          <input type="number" min={1} max={100000} step={1} placeholder={t("No limit")} disabled={!admin || busy} value={a.topeGiB ?? ""} onChange={(e) => setA({ ...a, topeGiB: e.target.value === "" ? null : Math.round(Number(e.target.value)) })} />
        </label>
      </div>
      <p className="infra24-tenue">{t("The size limit is the most the CI caches of each node, and each BuildKit daemon's cache, may take, even with the disk free. Empty: no limit.")}</p>
      {!v.ajuste.por && <p className="infra24-tenue">{t("Until you save this, the cluster's own nodes are cleaned by themselves over {n} GiB of CI caches, and the nodes «a ratos» are not.", { n: 40 })}</p>}
      <ErrorBox error={err} />
      {admin && cambio && (
        <div className="infra24-cache-pie">
          <button type="button" className="primary" {...apagado(conexion, busy)} onClick={guardar}>{busy ? t("Saving…") : t("Save")}</button>
          <button type="button" disabled={busy} onClick={() => setA(v.ajuste)}>{t("Discard")}</button>
        </div>
      )}
      {!admin && <p className="infra24-tenue">{t("Only administrators change this.")}</p>}
      {v.ajuste.por && v.ajuste.at && <p className="infra24-tenue">{t("changed by {who} {when}", { who: v.ajuste.por, when: timeAgo(v.ajuste.at) })}</p>}
    </div>
  );
}
