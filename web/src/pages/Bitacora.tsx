import { useEffect, useState, useRef } from "react";
import { api, session, timeAgo, type BitacoraCheck, type BitacoraRow } from "../api";
import { locale, t } from "../i18n";
import { ErrorBox, usePoll } from "../components/ui";
import { Sello } from "../components/sello";
import { Aprobaciones, Decididas } from "../components/aprobaciones";
import { EsqRenglones, Esqueleto, Hueso } from "../components/esqueleto";
import { Ficha24, Ir24, Pliegue24, type Tono } from "../cotija/Entorno24";
import { G24 } from "../cotija/Piezas24";
import { Hoja24, Plaza24 } from "../cotija/Plaza24";

/** How an action ended, as a chip: HTTP 2xx and agents' "ok" are fine, 4xx a refusal, the rest a failure. */
function resultado(r: string): { tono: Tono; label: string } {
  if (r === "ok" || /^2\d\d$/.test(r)) return { tono: "ok", label: r === "ok" ? t("done") : t("done · {code}", { code: r }) };
  if (/^4\d\d$/.test(r)) return { tono: "warn", label: t("refused · {code}", { code: r }) };
  return { tono: "bad", label: r.length > 40 ? r.slice(0, 40) + "…" : r };
}

/** The day of an action, as the heading over the ones of that day. */
function dia(at: string): string {
  const d = new Date(at), hoy = new Date();
  const ayer = new Date(hoy.getFullYear(), hoy.getMonth(), hoy.getDate() - 1);
  if (d.toDateString() === hoy.toDateString()) return t("Today");
  if (d.toDateString() === ayer.toDateString()) return t("Yesterday");
  return d.toLocaleDateString(locale, { weekday: "long", day: "numeric", month: "long" });
}

/** Actions in words; the route or tool stays beside them, small. */
const acciones: Record<string, string> = {
  "POST /api/aprobaciones/{id}/decidir": "Decided an agent's request",
  "POST /api/orgs/{id}/switch": "Switched organization",
  "POST /api/apps": "Created an app",
  "DELETE /api/apps/{app}": "Removed an app",
  "POST /api/apps/{app}/rollback": "Rolled back",
  "POST /api/apps/{app}/ambientes/{ambiente}/promover": "Promoted a version",
  "POST /api/apps/{app}/runs": "Started a run",
  "POST /api/apps/{app}/disconnect": "Disconnected an app",
  "PUT /api/apps/{app}/secrets/{secret}": "Changed a secret",
  "POST /api/runs/{id}/cancel": "Cancelled a run",
  "PUT /api/members/{login}": "Added or changed a member",
  "DELETE /api/members/{login}": "Removed a member",
  "POST /api/agent-keys": "Made an agent key",
  "DELETE /api/agent-keys/{id}": "Revoked an agent key",
  "POST /api/ruta": "Wrote in the Ruta",
  "POST /api/encargos": "Asked for an encargo",
  "POST /api/encargos/{id}/review": "Reviewed an encargo",
  "POST /api/encargos/{id}/soltar": "Let an agent's encargo go",
  "encargo_avance": "Told how an encargo goes",
  "POST /api/vigia/revisar": "Asked the lookout for a review",
  "POST /api/vigia/hallazgos/{id}/encargo": "Turned a finding of the lookout into an encargo",
  "POST /api/vigia/hallazgos/{id}/ruta": "Noted a finding of the lookout in the Ruta",
  "POST /api/vigia/hallazgos/{id}/descartar": "Set a finding of the lookout aside",
  "PUT /api/vigia": "Changed the lookout's settings",
  "PUT /api/environment/agente": "Changed what the infrastructure agent may do",
  "POST /api/environment/agente/mirar": "Asked the infrastructure agent to look",
  "POST /api/environment/agente/hallazgos/{id}/hacer": "Said yes to the infrastructure agent",
  "POST /api/environment/agente/hallazgos/{id}/no-ahora": "Set an action of the infrastructure agent aside",
  "PUT /api/environment/caches": "Changed the CI caches' maintenance",
  "POST /api/environment/caches/nodos/{node}/medir": "Asked to measure a node's CI caches",
  "POST /api/environment/caches/nodos/{node}/limpiar": "Asked to remove CI caches from a node",
  "POST /api/environment/caches/buildkit/{daemon}/medir": "Asked to measure BuildKit's cache",
  "POST /api/environment/caches/buildkit/{daemon}/limpiar": "Asked to clean BuildKit's cache",
  "caches_limpiar": "Removed CI caches from a node",
  "POST /api/lecciones": "Taught rendimiento a lesson",
  "PUT /api/lecciones/{id}": "Changed a lesson",
  "POST /api/lecciones/{id}/estado": "Confirmed, paused or discarded a lesson",
  "leccion_proponer": "Proposed a lesson",
  "produccion_pedir": "Asked for a change to production",
  "produccion_esperar": "Waited for a decision",
  "revertir": "Rolled back, approved by a person",
  "POST /api/servidores": "Added a server of one's own",
  "PUT /api/servidores/{nombre}": "Changed a server of one's own",
  "DELETE /api/servidores/{nombre}": "Forgot a server of one's own",
  "POST /api/servidores/{nombre}/probar": "Tried the connection to a server",
  "POST /api/servidores/{nombre}/huella": "Confirmed a server's fingerprint",
  "cargo_tomar": "Took a cargo",
  "cargo_entregar": "Handed a cargo over",
  "ruta_anotar": "Wrote in the Ruta",
  "ejecucion_lanzar": "Started a run",
  "encargo_entregar": "Delivered an encargo",
};

/** What the row's detail says, in words: a decision, a comment, an outcome. */
function detalle(row: BitacoraRow): string {
  const d = row.detalle ?? {};
  const partes: string[] = [];
  if (d.decision === "aprobada") partes.push(t("approved"));
  if (d.decision === "rechazada") partes.push(t("rejected"));
  if (d.decision === "fallida") partes.push(t("approved, but it failed"));
  if (typeof d.app === "string" && typeof d.version === "number") partes.push(t("{app} to release #{n}", { app: d.app, n: d.version }));
  if (typeof d.pedida_por === "string") partes.push(t("asked by {who}", { who: d.pedida_por }));
  if (typeof d.aprobada_por === "string") partes.push(t("approved by {who}", { who: d.aprobada_por }));
  if (typeof d.comentario === "string") partes.push(`“${d.comentario}”`);
  if (typeof d.resultado === "string") partes.push(d.resultado);
  return partes.join(" · ");
}

/** What an action was on: "app tienda · id 3". */
function sobre(row: BitacoraRow): string {
  return Object.entries(row.sobre ?? {}).map(([k, v]) => `${k} ${v}`).join(" · ");
}

/** An action: its hour, who and on what, what it was in words (its route under it), and how it ended. */
function Accion({ r }: { r: BitacoraRow }) {
  const res = resultado(r.resultado);
  const args = typeof r.detalle?.argumentos === "string" ? r.detalle.argumentos : "";
  const app = typeof r.sobre?.app === "string" ? r.sobre.app : "";
  return (
    <li title={`#${r.id} · ${r.huella}`}>
      <time dateTime={r.cuando} title={`${new Date(r.cuando).toLocaleString(locale)} · ${timeAgo(r.cuando)}`}>{new Date(r.cuando).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit", hourCycle: "h23" })}</time>
      <div>
        <small>{r.quienTipo === "agente" ? t("agent") : r.quienTipo === "plataforma" ? t("platform") : t("person")} · <b>{r.quien}</b> ({r.por}){app && <> · {app}</>}</small>
        <h3>{acciones[r.accion] ? t(acciones[r.accion]) : r.accion}</h3>
        {detalle(r) && <p>{detalle(r)}</p>}
        <code title={args || undefined}>{[acciones[r.accion] ? r.accion : "", sobre(r)].filter(Boolean).join(" · ")}</code>
      </div>
      <span title={r.resultado}><Ficha24 tono={res.tono}>{res.label}</Ficha24></span>
    </li>
  );
}

// Whether the chain was found changed against the tip the platform signed
// outside the database (encargo 119).
function anclaRota(c: BitacoraCheck): boolean {
  return c.anclaEstado === "firma" || c.anclaEstado === "falta" || c.anclaEstado === "reescrita";
}

// What the check says of the signed tip.
function anclaTexto(c: BitacoraCheck): string {
  const fecha = c.ancla ? new Date(c.ancla.cuando).toLocaleString(locale) : "";
  switch (c.anclaEstado) {
    case "ok": return t("It matches the tip signed outside the database on {fecha} (row #{id}).", { fecha, id: c.ancla?.id ?? 0 });
    case "sin": return t("Its first signed tip comes within the hour.");
    case "apagada": return t("Nothing outside the database anchors it: without the log archive, rewriting the whole chain would not show.");
    case "firma": return t("Its signed tip does not carry the platform's signature.");
    case "falta": return t("Row #{id}, signed on {fecha}, is no longer in the database.", { fecha, id: c.ancla?.id ?? 0 });
    case "reescrita": return t("Row #{id} is not the one signed on {fecha}: the chain was rewritten.", { fecha, id: c.ancla?.id ?? 0 });
    case "error": return t("Its signed tip cannot be read: {error}", { error: c.error ?? "" });
    default: return "";
  }
}

/**
 * The Bitácora: every action of the organization, by people (each call that
 * changed something) and by agents (each tool call), newest first; whether
 * its hash chain holds; filters, more on request, and an export.
 */
export function Bitacora() {
  const [quien, setQuien] = useState("");
  const [accion, setAccion] = useState("");
  const [app, setApp] = useState("");
  const [rows, setRows] = useState<BitacoraRow[]>();
  const [more, setMore] = useState(true);
  const [error, setError] = useState<unknown>();
  const { data: check, error: checkError } = usePoll(api.verificarBitacora, [], 0);
  const { data: apps } = usePoll(api.apps, [], 0);

  const generation = useRef(0);
  const [loadingMore, setLoadingMore] = useState(false);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const id = ++generation.current;
    setRows(undefined);
    setError(undefined);
    setLoadingMore(false);
    const timer = setTimeout(() => {
      api.bitacora({ quien, accion, app }).then((r) => {
        if (generation.current !== id) return;
        setRows(r);
        setMore(r.length === 100);
      }, err => { if (generation.current === id) setError(err); });
    }, 300);
    return () => { clearTimeout(timer); generation.current++; };
  }, [quien, accion, app, retry]);

  const loadMore = async () => {
    if (!rows?.length || loadingMore) return;
    const id = generation.current;
    setLoadingMore(true);
    setError(undefined);
    try {
      const r = await api.bitacora({ quien, accion, app, antes: rows[rows.length - 1].id });
      if (id !== generation.current) return;
      setRows([...rows, ...r]);
      setMore(r.length === 100);
    } catch (err) {
      if (id === generation.current) setError(err);
    } finally {
      if (id === generation.current) setLoadingMore(false);
    }
  };

  // The rows shown, one JSON object per line: what an auditor asks for.
  const exportar = () => {
    const blob = new Blob([(rows ?? []).map((r) => JSON.stringify(r)).join("\n") + "\n"], { type: "application/x-ndjson" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `bitacora-${new Date().toISOString().slice(0, 10)}.jsonl`;
    a.click();
    URL.revokeObjectURL(a.href);
  };

  const dias: { nombre: string; filas: BitacoraRow[] }[] = [];
  for (const r of rows ?? []) {
    const nombre = dia(r.cuando);
    if (dias[dias.length - 1]?.nombre !== nombre) dias.push({ nombre, filas: [] });
    dias[dias.length - 1].filas.push(r);
  }
  const rota = !!check && (!!check.rotaEn || anclaRota(check));

  return (
    <Plaza24 lugar="bitacora" linea={t("Follow each decision from its first sign to its result.")}>
      <div className="dos-plaza24">
        <div className="lista-plaza24">
          <Aprobaciones />
          <Hoja24 sobre={t("Newest first")} titulo={t("What was done")}>
            <div className="plaza-filtros-audit">
              <input type="search" value={quien} onChange={(e) => setQuien(e.target.value.trim())} placeholder={t("Who (a login or an agent key)")} aria-label={t("Who")} />
              <input type="search" value={accion} onChange={(e) => setAccion(e.target.value)} placeholder={t("Action (e.g. rollback)")} aria-label={t("Action")} />
              <select value={app} onChange={(e) => setApp(e.target.value)} aria-label={t("App")}>
                <option value="">{t("Every app")}</option>
                {apps?.map((a) => <option key={a.name} value={a.name}>{a.name}</option>)}
              </select>
              <button type="button" className="pildora" onClick={() => { setQuien(""); setAccion(""); setApp(""); }}>{t("Clear filters")}</button>
              <button type="button" className="pildora" title={t("Export (JSONL)")} aria-label={t("Export (JSONL)")} onClick={exportar} disabled={!rows?.length}><G24 de="bajar" /> JSONL</button>
            </div>
            <ErrorBox error={error} />
            {!!error && !rows && <button type="button" className="pildora" onClick={() => setRetry(n => n + 1)}>{t("Try again")}</button>}
            {!rows && !error && <EsqRenglones n={6} />}
            {rows && rows.length === 0 && (quien || accion || app
              ? <p className="nada-plaza24">{t("No action matches these filters.")}</p>
              : <p className="nada-plaza24">{t("Nothing here yet: every change people or agents make will appear.")}</p>)}
            {dias.map((d, i) => (
              <section key={d.nombre + i} aria-label={d.nombre}>
                <h3 className="dia-plaza24">{d.nombre}</h3>
                <ol className="historia-plaza24">{d.filas.map((r) => <Accion key={r.id} r={r} />)}</ol>
              </section>
            ))}
            {rows && more && rows.length > 0 && <button type="button" className="pildora" onClick={loadMore} disabled={loadingMore}>{t("Show older actions")}</button>}
          </Hoja24>
        </div>
        <aside className="lado-plaza24">
          <Hoja24 sobre={t("Nothing is erased without a trace")} titulo={t("How is it checked?")}>
            <ErrorBox error={checkError} />
            {!check && !checkError && <Esqueleto><Hueso h={42} r={10} /></Esqueleto>}
            {check && (
              <div className={`cadena-plaza24${rota ? " rota" : ""}`} role="status">
                {check.rotaEn
                  ? <><Sello estado="roto" texto={t("broken")} grande /><p><strong>{t("The chain is broken at row #{id}.", { id: check.rotaEn })}</strong> {check.motivo === "this row was changed" ? t("That row was changed after it was written.") : t("The row before it was changed or removed.")}</p></>
                  : rota
                    ? <><Sello estado="roto" texto={t("broken")} grande /><p><strong>{t("The chain does not match its signed tip.")}</strong> {anclaTexto(check)}</p></>
                    : <><Sello estado={check.anclaEstado === "ok" ? "verde" : "parcial"} texto={check.anclaEstado === "ok" ? t("intact and anchored") : t("intact")} grande /><p>{t("The chain holds: {n} actions checked.", { n: check.revisados.toLocaleString(locale) })} {anclaTexto(check)}</p></>}
              </div>
            )}
            <Pliegue24 titulo={t("What a row carries")}>
              <p>{t("Every action here, by people and by agents: who did what, on what, and how it ended. Each row carries the fingerprint of the one before it, so a row changed or removed in the database shows.")}</p>
            </Pliegue24>
          </Hoja24>
          <Decididas />
          {session.operator && (
            <Hoja24 sobre={t("Another view")} titulo={t("What the platform wrote")}>
              <p>{t("This is what people and agents did. What rendimiento's own processes wrote is in the technical log.")}</p>
              <Ir24 a="/registro">{t("Open the technical log")}</Ir24>
            </Hoja24>
          )}
        </aside>
      </div>
    </Plaza24>
  );
}
