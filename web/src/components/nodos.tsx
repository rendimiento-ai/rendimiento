import { Link } from "react-router-dom";
import { api, type CifrasNodo, type NotaNodo } from "../api";
import { locale, t, tn } from "../i18n";
import { ErrorBox, usePoll } from "./ui";

/** Data by node (Ruta pendiente 201): what ran on a node, and where an app's steps run. Figures only, no AI. */

const ICONOS: Record<string, string> = {
  casa: "M3 11 12 4l9 7M5 10v10h14V10M10 20v-6h4v6",
  pasos: "M4 6h10M4 12h16M4 18h7",
  caja: "M3 7l9-4 9 4-9 4ZM3 7v10l9 4 9-4V7M12 11v10",
  alerta: "M12 3 2 20h20ZM12 10v4M12 17v.5",
  reloj: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18ZM12 7v5l3 2",
  lupa: "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14ZM20 20l-4-4",
  check: "M4 12.5 9 17.5 20 6.5",
  rayo: "M13 2 4 14h7l-1 8 9-12h-7Z",
};

export function Icono({ n, size = 16 }: { n: keyof typeof ICONOS; size?: number }) {
  return (
    <svg className="icono" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={ICONOS[n]} />
    </svg>
  );
}

/** Each app keeps its color wherever it shows: from its name, never from its place in a list. */
const COLORES = ["var(--cempasuchil)", "var(--rosa)", "var(--anil)", "var(--nopal)", "var(--teja)", "var(--terciopelo)"];
export function colorDe(nombre: string) {
  let h = 0;
  for (const c of nombre) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return COLORES[h % COLORES.length];
}

const num = (n: number, d = 1) => n.toLocaleString(locale, { maximumFractionDigits: d });
const pct = (a: number, b: number) => (b ? `${Math.round((a / b) * 100)} %` : "—");
export function trabajo(min: number) {
  if (min < 60) return t("{n} min", { n: num(min, 0) });
  const h = Math.floor(min / 60);
  return t("{h} h {m}", { h, m: String(Math.round(min % 60)).padStart(2, "0") });
}

function Barra({ valor, max, color }: { valor: number; max: number; color: string }) {
  return (
    <span className="nodos-barra" aria-hidden="true">
      <span style={{ width: `${max ? Math.max(4, (valor / max) * 100) : 0}%`, background: color }} />
    </span>
  );
}

function Titulo({ icono, color, children }: { icono: keyof typeof ICONOS; color: string; children: React.ReactNode }) {
  return (
    <h3 className="nodos-h3">
      <span className="nodos-h3-icono" style={{ ["--c" as string]: color }}><Icono n={icono} /></span>
      {children}
    </h3>
  );
}

/** What ran on a node: today, its last 7 days, by app, and compared with the other nodes. */
export function LoQueCorrio({ nodo, c }: { nodo: string; c?: CifrasNodo }) {
  if (!c) return null;
  const maxApp = Math.max(0, ...c.apps.map((a) => a.pasos));
  const otros = (c.nodos ?? []).filter((n) => n.pasos > 0);
  const porPaso = (n: { pasos: number; minutos: number }) => (n.pasos ? n.minutos / n.pasos : 0);
  // Much slower than the fastest node: 3 times its minutes per step, or more.
  const rapido = Math.min(...otros.filter((n) => n.pasos >= 2).map(porPaso).filter((m) => m > 0));
  return (
    <section className="lo-que-corrio stack-sm" aria-label={t("What ran on {node}", { node: nodo })}>
      <div className="cajon-cifras">
        <span className="cajon-cifra anil"><Icono n="pasos" size={14} /> {t("today: {steps}", { steps: tn(c.pasosHoy, "{n} step", "{n} steps") })}</span>
        <span className="cajon-cifra"><Icono n="caja" size={14} /> {tn(c.imagenesHoy, "{n} image", "{n} images")}</span>
      </div>
      <Titulo icono="reloj" color="var(--anil)">{t("The last 7 days")}</Titulo>
      {c.pasosSemana === 0 ? <p className="small muted" style={{ margin: 0 }}>{t("No step ran here in the last 7 days.")}</p> : (
        <>
          <div className="nodos-tiles">
            <div className="nodos-tile" style={{ ["--c" as string]: "var(--anil)" }}><span><Icono n="pasos" /> {t("Steps")}</span><strong>{c.pasosSemana}</strong></div>
            <div className="nodos-tile" style={{ ["--c" as string]: "var(--grana)" }}><span><Icono n="alerta" /> {t("Failures")}</span><strong>{c.fallasSemana}</strong> <em>{pct(c.fallasSemana, c.pasosSemana)}</em></div>
            <div className="nodos-tile" style={{ ["--c" as string]: "var(--nopal)" }}><span><Icono n="reloj" /> {t("Work")}</span><strong>{trabajo(c.minutosSemana)}</strong></div>
          </div>
          <Titulo icono="caja" color="var(--cempasuchil)">{t("By app")}</Titulo>
          <div className="table-wrap">
            <table className="nodos-tabla">
              <thead><tr><th>{t("App")}</th><th><span className="sr-only">{t("Steps")}</span></th><th>{t("Steps")}</th><th>{t("Failures")}</th><th>{t("Minutes")}</th></tr></thead>
              <tbody>
                {c.apps.map((a) => (
                  <tr key={a.app}>
                    <td><Link to={`/apps/${a.app}/runs`} className="nodos-app"><span className="punto" style={{ background: colorDe(a.app) }} />{a.app}</Link></td>
                    <td className="nodos-barra-celda"><Barra valor={a.pasos} max={maxApp} color={colorDe(a.app)} /></td>
                    <td>{a.pasos}</td>
                    <td className={a.fallas ? "nodos-mal" : ""}>{a.fallas ? <><Icono n="alerta" size={13} /> {a.fallas}</> : 0}</td>
                    <td>{num(a.minutos, 0)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      {otros.length > 1 && (
        <>
          <Titulo icono="lupa" color="var(--nopal)">{t("Compared with the other nodes")}</Titulo>
          <div className="table-wrap">
            <table className="nodos-tabla">
              <thead><tr><th>{t("Node")}</th><th>{t("Steps")}</th><th>{t("Failures")}</th><th>{t("Minutes per step")}</th></tr></thead>
              <tbody>
                {otros.map((n) => {
                  const m = porPaso(n);
                  const lento = n.pasos >= 2 && m >= 1 && Number.isFinite(rapido) && m >= 3 * rapido;
                  return (
                    <tr key={n.nodo} className={n.nodo === nodo ? "este" : ""}>
                      <td><Icono n="casa" size={14} /> {n.nodo === nodo ? t("{node} (this one)", { node: n.nodo }) : n.nodo}</td>
                      <td>{n.pasos}</td>
                      <td>{pct(n.fallas, n.pasos)}</td>
                      <td className={lento ? "nodos-mal" : ""}>{lento ? <><Icono n="alerta" size={13} /> {t("{n} · slow", { n: num(m) })}</> : num(m)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}

function Nota({ app, n }: { app: string; n: NotaNodo }) {
  if (n.tipo === "falla") {
    const corridas = n.ejecuciones ?? [];
    return (
      <div className="nota-nodo falla">
        <span>{t("{n} of its {total} failures were on {node}, in {step}. On the other nodes that step passed {passed} times.", { n: n.fallas ?? 0, total: n.fallasApp ?? 0, node: n.nodo, step: n.paso ?? "", passed: n.pasa ?? 0 })}</span>
        {corridas.length > 0 && (
          <span className="nota-nodo-corridas">
            {corridas.length === 1 ? t("Its run:") : t("Its runs:")}{" "}
            {corridas.map((id) => <Link key={id} to={`/apps/${app}/runs/${id}`}>#{id}</Link>)}
          </span>
        )}
      </div>
    );
  }
  if (n.tipo === "lento") {
    return (
      <div className="nota-nodo lento">
        <Icono n="reloj" size={20} />
        <span>{t("On {node}, {step} takes {n} times as long as on {other}.", { node: n.nodo, step: n.paso ?? "", n: num(n.veces ?? 0), other: n.comparado ?? "" })}</span>
      </div>
    );
  }
  return (
    <div className="nota-nodo sano">
      <Icono n="check" size={20} />
      <span>{t("On {node}, {steps} without a failure.", { node: n.nodo, steps: tn(n.pasos ?? 0, "{n} step", "{n} steps") })}</span>
    </div>
  );
}

/** On an app's Runs tab: the nodes its steps ran on in the last 7 days, and what stands out comparing them. */
export function NodosDeLaApp({ name }: { name: string }) {
  const { data: d, error } = usePoll(() => api.nodos(name), [name], 60000);
  if (error) return <ErrorBox error={error} />;
  if (!d || d.nodos.length === 0) return null;
  const max = Math.max(...d.nodos.map((n) => n.pasos));
  const min = (m: number) => (m ? t("{n} min", { n: num(m) }) : "—");
  return (
    <section className="nodos-de-app" aria-labelledby="nodos-de-app">
      <div className="card nodos-de-app-portal stack-sm">
        <div>
          <Titulo icono="casa" color="var(--anil)"><span id="nodos-de-app">{t("Which nodes its steps run on")}</span></Titulo>
          <p className="small muted" style={{ margin: "4px 0 0" }}>{t("The last 7 days: {steps} on {nodes}. One row per node, with how long they take there.", { steps: tn(d.pasos, "{n} step", "{n} steps"), nodes: tn(d.nodos.length, "{n} node", "{n} nodes") })}</p>
        </div>
        <div className="table-wrap">
          <table className="nodos-tabla">
            <thead><tr><th>{t("Node")}</th><th>{t("Steps")}</th><th>{t("Failures")}</th><th>{t("Test")}</th><th>{t("Build")}</th></tr></thead>
            <tbody>
              {d.nodos.map((n) => (
                <tr key={n.nodo}>
                  <td><span className="nodos-app"><span className="nodos-casita" style={{ background: colorDe(n.nodo) }}><Icono n="casa" size={14} /></span>{n.nodo}</span></td>
                  <td><span className="nodos-pasos"><Barra valor={n.pasos} max={max} color={colorDe(n.nodo)} />{n.pasos}</span></td>
                  <td className={n.fallas ? "nodos-mal" : ""}>{n.fallas ? <><Icono n="alerta" size={13} /> {n.fallas}</> : 0}</td>
                  <td>{min(n.minPrueba)}</td>
                  <td>{min(n.minConstruccion)}{n.minConstruccion > 0 && n.arch ? ` · ${n.arch}` : ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      {d.notas.length > 0 && (
        <aside className="nodos-notas" aria-labelledby="nodos-notas">
          <h3 id="nodos-notas" className="nodos-h3"><Icono n="lupa" size={18} /> {t("What stands out")}</h3>
          {d.notas.map((n, i) => <Nota key={i} app={name} n={n} />)}
        </aside>
      )}
    </section>
  );
}
