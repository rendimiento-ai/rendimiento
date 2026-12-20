// What merging each ready encargo would do (encargo 109, decision Ruta 264): on each ready encargo's row, whether its
// branch goes into the default branch cleanly and which other ready ones it conflicts with and where (option A); above
// an app's ready ones, the order to merge them, and what the default branch brought once one went in; and the whole
// table of an app's conflicts as a detail, in Deliveries → Open branches (option B). The merges are worked out on the
// server, without touching the branches, the way git merge-tree does.
import { useState } from "react";
import { api, timeAgo, type ChoquesEncargo, type ChoquesMapa } from "../api";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { ErrorBox, usePoll } from "./ui";

/** How many files a line names; the rest are counted. */
const MAX_ARCHIVOS = 3;

/** A conflict's files, the first few. */
export function archivos(files: string[]): string {
  if (files.length <= MAX_ARCHIVOS) return files.join(", ");
  return t("{files} and {n} more", { files: files.slice(0, MAX_ARCHIVOS).join(", "), n: files.length - MAX_ARCHIVOS });
}

/** Why a merge could not be worked out, in words. */
function porQue(why: string): string {
  if (why === "too-many-files") return t("they change too many files in common");
  if (why === "unrelated") return t("their histories never meet");
  return why;
}

/** The short commit, as the forja shows it. */
const corto = (sha: string) => sha.slice(0, 7);

/**
 * The lines on a ready encargo's row: «Goes into main cleanly, and with the other N ready ones»; one «Conflicts with
 * encargo N in <file>» for each; apart, in red, «Conflicts with main in <file>: the branch has to be updated», with the
 * button that asks its agent to update it, or what came of asking. In the integration queue nobody is asked: the queue
 * makes the merge itself (encargo 184).
 */
export function ChoquesFila({ c, onChange }: { c: ChoquesEncargo; onChange: () => void }) {
  const conexion = useConexion();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const otros = c.of - 1;
  const sin = c.sin ?? [];
  const mainSabido = !sin.some((s) => !s.encargo);
  const calculando = sin.filter((s) => !s.why);
  const pedir = () => {
    setBusy(true);
    setErr(undefined);
    api.pedirActualizar(c.encargo).then(() => { setBusy(false); onChange(); }, (e) => { setBusy(false); setErr(e); });
  };
  return (
    <div className="choques-fila small" aria-label={t("How encargo {n} merges", { n: c.encargo })}>
      {c.clean && (
        <p className="choque limpio">{otros > 0 ? tn(otros, "Goes into main cleanly, and with the other ready one", "Goes into main cleanly, and with the other {n} ready ones") : t("Goes into main cleanly")}</p>
      )}
      {!c.clean && !!c.main?.length && (
        <p className="choque con-main">
          {c.enCola
            ? t("Conflicts with main in {files}: the integration queue sees to it", { files: archivos(c.main) })
            : t("Conflicts with main in {files}: the branch has to be updated", { files: archivos(c.main) })}
          {!!c.desde?.length && <span className="muted"> · {t("main moved on with encargo {n}", { n: c.desde[0] })}</span>}
        </p>
      )}
      {!c.clean && !c.main?.length && mainSabido && <p className="choque limpio">{t("Goes into main cleanly")}</p>}
      {(c.con ?? []).map((o) => (
        <p key={o.encargo} className="choque con-otro">{t("Conflicts with encargo {n} in {files}", { n: o.encargo, files: archivos(o.files) })}</p>
      ))}
      {sin.filter((s) => s.why).map((s) => (
        <p key={s.encargo ?? 0} className="choque muted">
          {s.encargo ? t("With encargo {n} it could not be tried: {why}", { n: s.encargo, why: porQue(s.why!) }) : t("With main it could not be tried: {why}", { why: porQue(s.why!) })}
        </p>
      ))}
      {calculando.length > 0 && (
        <p className="choque muted">{calculando.some((s) => !s.encargo) ? t("Still being tried against main…") : tn(calculando.length, "Still being tried against one ready one…", "Still being tried against {n} ready ones…")}</p>
      )}
      {c.of > 1 && (
        <p className="choque turno muted">
          {t("Turn {turn} of {of} to merge", { turn: c.turn, of: c.of })}
          {!!c.despues?.length && <> · {t("update it after {list}", { list: c.despues.map((n) => `#${n}`).join(", ") })}</>}
        </p>
      )}
      {!!c.main?.length && !c.enCola && (
        c.pedido ? (
          <p className="choque pedido">
            {c.pedido.answered ? t("Its agent answered: it is updating the branch.") : t("Its agent was asked to update it {ago}.", { ago: timeAgo(c.pedido.at) })}
          </p>
        ) : (
          <div className="et-acciones">
            <button type="button" className="et-boton" {...apagado(conexion, busy)} onClick={pedir}>{t("Ask it to update it")}</button>
          </div>
        )
      )}
      <ErrorBox error={err} />
    </div>
  );
}

/**
 * Above an app's ready encargos: the order to merge them (first those that conflict with none, then with fewer; one
 * that conflicts with an earlier one says to update it after that one), what the default branch brought once one went
 * in, against which main and how long ago it was tried, and what it cannot see.
 */
export function OrdenSugerido({ app, titulos }: { app: string; titulos: Map<number, string> }) {
  const { data } = usePoll(() => api.choques(app), [app], 30000);
  if (!data || (data.encargos.length < 2 && !data.avances?.length)) return null;
  return (
    <aside className="choques-orden card" aria-label={t("Suggested order to merge in {app}", { app })}>
      <h3>{t("Suggested order to merge")} <span className="muted">{app}</span></h3>
      {(data.avances ?? []).map((a) => (
        <p key={a.encargo} className="choques-avance" role="status">
          {t("Main moved on with encargo {n}: these ready branches no longer go in cleanly:", { n: a.encargo })} {a.ramas.map((n) => `#${n}`).join(", ")}
        </p>
      ))}
      <ol className="choques-lista">
        {data.encargos.map((e) => (
          <li key={e.encargo}>
            <a href={`#encargo-${e.encargo}`}><span className="muted">#{e.encargo}</span> {titulos.get(e.encargo) ?? e.branch}</a>
            {" — "}
            <span className={e.main?.length ? "con-main" : undefined}>{enElOrden(e)}</span>
          </li>
        ))}
      </ol>
      <p className="small muted">
        {data.probado
          ? t("Tried against main {sha} {ago}.", { sha: corto(data.mainSha), ago: timeAgo(data.probado) })
          : t("Still being tried against main {sha}.", { sha: corto(data.mainSha) })}
        {!data.complete && data.probado && <> {t("Some merges are still being tried.")}</>}
      </p>
      <p className="small muted">{t("Only conflicts in the text show here: one that is not, like a test's fingerprint, shows when the tests run on main with both merged.")}</p>
    </aside>
  );
}

/** One ready encargo's place in the order, in words. */
function enElOrden(e: ChoquesEncargo): string {
  if (e.main?.length) return t("conflicts with main: update it first");
  if (e.despues?.length) return t("update it after {list}", { list: e.despues.map((n) => `#${n}`).join(", ") });
  if (e.clean) return t("goes in cleanly");
  if (e.con?.length) return tn(e.con.length, "goes in cleanly; then one ready one has to be updated", "goes in cleanly; then {n} ready ones have to be updated");
  return t("still being tried");
}

/**
 * The table of an app's conflicts (option B, a detail): each ready branch against main and against the others, with
 * the files in each cell. It grows with the square of the branches, so it waits folded in Open branches.
 */
export function TablaChoques({ app }: { app: string }) {
  const { data, error } = usePoll(() => api.choques(app), [app], 60000);
  if (error) return <ErrorBox error={error} />;
  if (!data || data.encargos.length === 0) return null;
  return (
    <details className="choques-tabla-detalle">
      <summary><strong>{t("Conflicts between ready encargos")}</strong> <span className="muted">{tn(data.encargos.length, "one ready", "{n} ready")}</span></summary>
      <div className="table-wrap">
        <table className="abiertas-tabla choques-tabla">
          <thead>
            <tr>
              <th scope="col">{t("Encargo")}</th>
              <th scope="col">{t("Main")}</th>
              {data.encargos.map((o) => <th key={o.encargo} scope="col">#{o.encargo}</th>)}
            </tr>
          </thead>
          <tbody>
            {data.encargos.map((e) => (
              <tr key={e.encargo}>
                <th scope="row"><a href={`/ruta?tab=encargos#encargo-${e.encargo}`}>#{e.encargo}</a> <code className="small">{e.branch}</code></th>
                <Casilla mapa={data} e={e} otro={0} />
                {data.encargos.map((o) => <Casilla key={o.encargo} mapa={data} e={e} otro={o.encargo} />)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="small muted">
        {data.probado ? t("Tried against main {sha} {ago}.", { sha: corto(data.mainSha), ago: timeAgo(data.probado) }) : t("Still being tried against main {sha}.", { sha: corto(data.mainSha) })}
      </p>
    </details>
  );
}

/** One cell: how e merges with otro (0: main). */
function Casilla({ mapa, e, otro }: { mapa: ChoquesMapa; e: ChoquesEncargo; otro: number }) {
  if (otro === e.encargo) return <td className="muted">—</td>;
  const files = otro === 0 ? e.main : e.con?.find((c) => c.encargo === otro)?.files;
  if (files?.length) return <td className="choque-casilla choca"><span className="badge bad">{t("Conflicts")}</span><div className="small">{archivos(files)}</div></td>;
  const sin = (e.sin ?? []).find((s) => (s.encargo ?? 0) === otro);
  if (sin) return <td className="choque-casilla muted">{sin.why ? porQue(sin.why) : t("trying…")}</td>;
  // Two branches at the same commit are not tried: nothing between them.
  const mismo = otro !== 0 && mapa.encargos.find((o) => o.encargo === otro)?.sha === e.sha;
  return <td className="choque-casilla limpio">{mismo ? t("the same commit") : t("clean")}</td>;
}
