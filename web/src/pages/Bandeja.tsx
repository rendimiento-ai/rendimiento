// «Para integrar» (Ruta 272): what is ready to merge in every app, in one place and in the order to merge it, so a
// person does not go from the runs to the Ruta to the pull requests for each branch. The clean ones merge from here,
// one by one or all in order; Renovate's go together; each app's deliveries waiting are shown against its limit.
import { useState } from "react";
import { Link } from "react-router-dom";
import { api, type BandejaItem, type BandejaTope } from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado, PorQueApagado } from "../components/conexion-aviso";

/** What a branch touches, as a label. */
const tocaLabel: Record<string, string> = {
  migracion: "migration", deploy: "deploy", dependencias: "dependencies", interfaz: "interface", pruebas: "only tests", libro: "only the book",
};

/** How one merge from here went. */
type Resultado = { ok: true } | { ok: false; why: string };

/** The bean of the lotería, with the item's place in the order. */
function Frijol({ n }: { n: number | string }) {
  return <span className="frijol" aria-label={t("Turn {n}", { n })}>{n}</span>;
}

/** What an item says of its state: passed, and what it conflicts with. */
function Estado({ it }: { it: BandejaItem }) {
  if (it.main && it.main.length > 0) return <p className="bandeja-estado mal">✕ {t("Conflicts with main in {files}: the branch has to be updated", { files: it.main.join(", ") })}</p>;
  if (it.main) return <p className="bandeja-estado mal">✕ {t("Conflicts with main: the branch has to be updated")}</p>;
  if (it.con && it.con.length > 0) {
    return (
      <p className="bandeja-estado ojo">
        {it.con.map((c) => t("Conflicts with encargo {n} in {files}", { n: c.encargo, files: c.files.join(", ") })).join(" · ")}
        {it.despues && it.despues.length > 0 && <> · {t("update it after {list}", { list: it.despues.map((n) => `#${n}`).join(", ") })}</>}
      </p>
    );
  }
  return <p className="bandeja-estado bien">✓ {t("Passed run {n} · goes in cleanly", { n: it.run })}</p>;
}

/** One branch ready to merge. */
function Tarjeta({ it, n, resultado, onIntegrar, onChange, busy }: {
  it: BandejaItem; n: number | string; resultado?: Resultado; onIntegrar: () => void; onChange: () => void; busy: boolean;
}) {
  const [devolver, setDevolver] = useState(false);
  const [nota, setNota] = useState("");
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const enviar = () => {
    if (!it.encargo) return;
    setErr(undefined);
    api.reviewEncargo(it.encargo, false, nota.trim()).then(() => { setDevolver(false); onChange(); }, setErr);
  };
  return (
    <article className={`bandeja-tarjeta${it.clean ? "" : " choca"}`} style={{ ["--c" as string]: colorDe(it.app) }}>
      <Frijol n={n} />
      <div className="bandeja-cuerpo">
        <div className="bandeja-app">
          <span>{it.app}</span>
          {it.encargo ? <span className="ruta-tag">{t("encargo {n}", { n: it.encargo })}</span> : null}
          {it.toca.map((x) => <span key={x} className={`bandeja-toca ${x}`}>{t(tocaLabel[x] ?? x)}</span>)}
        </div>
        <h3>{it.title}</h3>
        {it.summary && <p className="bandeja-resumen">{it.summary}</p>}
        <Estado it={it} />
        {resultado && (resultado.ok
          ? <p className="bandeja-estado bien">✓ {t("Approved: it merges in a moment")}</p>
          : <p className="bandeja-estado mal">✕ {resultado.why}</p>)}
        {devolver && (
          <div className="stack">
            <label className="field"><span>{t("What is missing, for its agent")}</span>
              <textarea rows={3} value={nota} onChange={(e) => setNota(e.target.value)} />
            </label>
            <div className="row">
              <button className="primary" {...apagado(conexion, !nota.trim())} onClick={enviar}>{t("Send it back")}</button>
              <button onClick={() => setDevolver(false)}>{t("Cancel")}</button>
            </div>
          </div>
        )}
        <ErrorBox error={err} />
      </div>
      <div className="bandeja-botones">
        {it.merges
          ? <button className="primary" {...apagado(conexion, busy || resultado?.ok === true)} onClick={onIntegrar}>{t("Merge")}</button>
          : <Link className="btn" to={`/apps/${it.app}/abiertas`}>{t("Merge it on the forja")}</Link>}
        {it.encargo && !devolver ? <button onClick={() => setDevolver(true)}>{t("Send back")}</button> : null}
        <Link className="btn" to={`/apps/${it.app}/runs/${it.run}`}>{t("Detail")}</Link>
      </div>
    </article>
  );
}

/** Each app's color, the same every time: the town's palette. */
const paleta = ["var(--cempasuchil)", "var(--nopal)", "var(--anil)", "var(--rosa)", "var(--grana)", "var(--teja, #B5532A)"];
function colorDe(app: string): string {
  let h = 0;
  for (const ch of app) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return paleta[h % paleta.length];
}

/** An app's deliveries waiting against its limit, as papel picado flags. */
function Tope({ x }: { x: BandejaTope }) {
  const lleno = x.tope > 0 && x.esperando >= x.tope;
  const n = x.tope > 0 ? x.tope : x.esperando;
  return (
    <div className="bandeja-tope">
      <div className="row" style={{ justifyContent: "space-between" }}>
        <strong>{x.app}</strong>
        <span>{x.tope > 0 ? t("{n} of {tope}", { n: x.esperando, tope: x.tope }) : t("{n}, no limit", { n: x.esperando })}</span>
      </div>
      <div className="banderitas" aria-hidden="true">
        {Array.from({ length: n }, (_, i) => <span key={i} style={{ background: i < x.esperando ? colorDe(x.app) : undefined }} />)}
      </div>
      <span className={`small ${lleno ? "mal" : "muted"}`}>{lleno ? t("full: its agents wait") : x.tope > 0 ? tn(x.tope - x.esperando, "one more fits", "{n} more fit") : ""}</span>
    </div>
  );
}

export function Bandeja() {
  const { data, error, reload } = usePoll(() => api.bandeja(), [], 60000);
  const [resultados, setResultados] = useState<Record<string, Resultado>>({});
  const [corriendo, setCorriendo] = useState<string>();
  const [enOrden, setEnOrden] = useState(false);
  const conexion = useConexion();
  const clave = (it: BandejaItem) => `${it.app}/${it.branch}`;
  const integrar = async (it: BandejaItem): Promise<boolean> => {
    setCorriendo(clave(it));
    try {
      await api.bandejaIntegrar(it.app, it.branch);
      setResultados((r) => ({ ...r, [clave(it)]: { ok: true } }));
      return true;
    } catch (e) {
      setResultados((r) => ({ ...r, [clave(it)]: { ok: false, why: e instanceof Error ? e.message : String(e) } }));
      return false;
    } finally {
      setCorriendo(undefined);
    }
  };
  // One by one in the suggested order; it stops at the first that does not go in.
  const integrarVarias = async (items: BandejaItem[]) => {
    setEnOrden(true);
    for (const it of items) {
      if (resultados[clave(it)]?.ok) continue;
      if (!(await integrar(it))) break;
    }
    setEnOrden(false);
    reload();
  };
  const items = data?.items ?? [];
  const limpias = items.filter((it) => it.clean && it.merges);
  const renovate = items.filter((it) => it.renovate && it.clean && it.merges);
  const resto = items.filter((it) => !(it.renovate && it.clean && it.merges));
  const hechas = limpias.filter((it) => resultados[clave(it)]?.ok).length;
  return (
    <div className="bandeja">
      <div className="bandeja-cabeza">
        <h1>{t("To merge")}</h1>
        {data && <span className="bandeja-cuenta">{items.length}</span>}
        <span className="muted">{t("in every app, in the suggested order")}</span>
      </div>
      <ErrorBox error={error} />
      {data?.partial && <p className="small muted">{t("Some app's branches could not be read now; they show on the next look.")}</p>}
      {data && items.length === 0 && <p className="bandeja-vacia">{t("Nothing is waiting for you: no branch has passed and waits to be merged.")}</p>}
      {limpias.length > 0 && (
        <section className="bandeja-pregon" aria-label={t("Merge the clean ones")}>
          <p>
            {tn(limpias.length, "One branch goes in cleanly", "{n} branches go in cleanly")}
            {items.length > limpias.length && <> · {tn(items.length - limpias.length, "one needs care", "{n} need care")}</>}
          </p>
          <div className="row">
            <button className="primary grande" {...apagado(conexion, enOrden || hechas === limpias.length)} onClick={() => integrarVarias(limpias)}>
              ▶ {tn(limpias.length, "Merge the clean one", "Merge the {n} clean ones, in order")}
            </button>
            {(enOrden || hechas > 0) && <span className="small">{t("{n} of {total} approved", { n: hechas, total: limpias.length })}</span>}
            <PorQueApagado />
          </div>
          <p className="small muted">{t("Each is approved in turn and merges once its pull request can; it stops at the first that does not go in.")}</p>
        </section>
      )}
      <div className="bandeja-columnas">
        <div className="bandeja-lista">
          {renovate.length > 1 && (
            <article className="bandeja-tarjeta grupo">
              <Frijol n="R" />
              <div className="bandeja-cuerpo">
                <div className="bandeja-app"><span>Renovate</span></div>
                <h3>{tn(renovate.length, "One dependency update", "{n} dependency updates, together")}</h3>
                <p className="bandeja-resumen">{renovate.map((it) => `${it.app}: ${it.title}`).join(" · ")}</p>
              </div>
              <div className="bandeja-botones">
                <button className="primary" {...apagado(conexion, enOrden)} onClick={() => integrarVarias(renovate)}>{tn(renovate.length, "Merge it", "Merge the {n}")}</button>
              </div>
            </article>
          )}
          {(renovate.length > 1 ? resto : items).map((it, i) => (
            <Tarjeta key={clave(it)} it={it} n={i + 1} resultado={resultados[clave(it)]} busy={corriendo === clave(it) || enOrden}
              onIntegrar={() => { void integrar(it).then(reload); }} onChange={reload} />
          ))}
        </div>
        {data && data.topes.length > 0 && (
          <aside className="bandeja-lado">
            <h2>{t("Deliveries waiting")}</h2>
            <p className="small muted">{t("Per app, against its limit: at the limit, agents take no more encargos of it until you merge or send one back.")}</p>
            {data.topes.map((x) => <Tope key={x.app} x={x} />)}
            <Link className="small" to="/environment">{t("Change the limit")}</Link>
          </aside>
        )}
      </div>
    </div>
  );
}
