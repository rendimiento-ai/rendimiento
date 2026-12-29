// An encargo's own page in la Ruta (?tab=encargos&encargo=N, Cotija v24): what it is and what it costs, its avances as a
// timeline (newest first), the evidence (its branch, pull request, runs and links, and how it merges), and the next
// step: the same actions as its card on the list, what the agent asks, and the comments.
import { useState } from "react";
import { Link } from "react-router-dom";
import { api, ApiError, session, timeAgo, type Cola, type Encargo, type EncargoLog } from "../api";
import { Ir24, Panel24, Pliegue24, type Tono } from "../cotija/Entorno24";
import { Cronica24, Renglon24, Volver24, type Glifo24 } from "../cotija/Piezas24";
import { branchURL, newPullURL, pullURL } from "../forja";
import { t, tn } from "../i18n";
import { Aceptacion } from "./aceptacion";
import { EstimateBar } from "./boleta";
import { ChoquesFila } from "./choques";
import { ColaLinea } from "./cola-integra";
import { doingText } from "./cola";
import { Comentarios, porTrabajo } from "./comentarios";
import { AccionesEncargo, BarraMandar, costoDe, Dificultad, Escoger, EscogerApp, eventLabel, lugarDe, PorQueCuesta, routeLabel, tieneLugar } from "./encargos";
import { EsqTarjetas } from "./esqueleto";
import { permisoName, usoKind } from "./permisos";
import { Pregunta } from "./portada";
import { FaltaRepoInfra } from "./repo-infra";
import { TextoConFormato } from "./texto";
import { ErrorBox, usePoll } from "./ui";
import { ejecucionDe, EstadoEncargo } from "./vista-encargos";

/** What each thing that happened to an encargo looks like on its timeline. */
const signos: Record<string, [Tono, Glifo24]> = {
  created: ["run", "libreta"], taken: ["run", "bot"], waiting: ["run", "clock"], resumed: ["run", "activity"], avance: ["run", "activity"],
  delivered: ["warn", "clock"], reviewed: ["ok", "check"], returned: ["warn", "refresh"], released: ["wait", "refresh"], cancelled: ["wait", "cross"],
  fixed: ["run", "gear"], ran: ["run", "code"], asked: ["warn", "alert"], answered: ["run", "mail"], stop: ["bad", "pause"],
  permiso_dado: ["ok", "shield"], permiso_negado: ["bad", "shield"], permiso_pedido: ["warn", "shield"], permiso_uso: ["wait", "shield"],
};

function suceso(l: EncargoLog, i: number) {
  const [tono, de] = signos[l.what] ?? ["wait", "dash"] as [Tono, Glifo24];
  const nota = l.what === "routed" ? t(routeLabel[l.note as "platform" | "local"] ?? l.note ?? "") : l.note;
  const que = l.what.startsWith("permiso_") ? `${t(usoKind[l.what] ?? l.what)}${l.permiso ? ` · ${t(permisoName[l.permiso])}` : ""}` : t(eventLabel[l.what] ?? l.what);
  return {
    id: i, tono, de, titulo: <>{l.who} · {que}</>,
    texto: nota || l.rama ? <>{nota && <TextoConFormato text={nota} />}{l.rama && <code className="small">{l.rama}</code>}</> : undefined,
    cuando: <span title={new Date(l.at).toLocaleString()}>{timeAgo(l.at)}</span>,
  };
}

/** The first things of its timeline; the rest unfold. */
const PRIMEROS = 6;

/** Its branch, pull request, runs and links, each a row that leads there. */
function Evidencia({ e, cola, onChange }: { e: Encargo; cola?: Cola; onChange: () => void }) {
  const d = e.delivery;
  const fuera = cola?.fuera?.find((w) => w.id === e.id);
  const ejecucion = ejecucionDe(e, cola);
  const estado = d?.merged ? t("merged") : d?.open ? t("open, not merged yet") : d?.pull && d.known ? t("closed without merging") : "";
  const links = e.links.filter((l) => !(d?.pull && l === pullURL(d, d.pull)) && !(d && l === branchURL(d, d.branch)));
  const algo = !!d?.branch || !!(fuera?.rama && e.app) || !!(ejecucion && e.app) || links.length > 0;
  return (
    <Panel24 titulo={t("Evidence")} id="ficha-evidencia">
      {d?.branch && <Renglon24 a={branchURL(d, d.branch)} de="branch" titulo={d.branch} sub={t("The branch of its work")} />}
      {!d?.branch && fuera?.rama && e.app && <Renglon24 a={`/apps/${e.app}`} de="branch" titulo={fuera.rama} sub={t("The branch of its work")} />}
      {d?.pull && <Renglon24 a={pullURL(d, d.pull)} de="mezcla" titulo={t("Pull request #{n}", { n: d.pull })} sub={estado} />}
      {d?.branch && !d.pull && d.known && <Renglon24 a={newPullURL(d, d.branch)} de="mezcla" titulo={t("Open the pull request")} sub={t("no pull request yet")} />}
      {ejecucion && e.app && <Renglon24 a={`/apps/${e.app}/runs/${ejecucion}`} de="activity" titulo={t("Run #{n}", { n: ejecucion })}
        sub={e.waitingRun ? t("It waits for this run to end.") : ejecucion === e.runId ? t("The run it is about") : t("Its branch's last run")} />}
      {links.map((l) => <Renglon24 key={l} a={l} de="external" titulo={l.replace(/^https?:\/\//, "")} />)}
      {d && !d.pull && !d.known && <p className="nada-ruta24">{t("The forja did not answer: whether it has a pull request is not known.")}</p>}
      {!algo && <p className="nada-ruta24">{t("Nothing yet: its branch, runs and links show here as it advances.")}</p>}
      {e.status === "delivered" && d?.choques && <div className="caja-ruta24"><ChoquesFila c={d.choques} onChange={onChange} /></div>}
      {e.app && d?.cola && <div className="caja-ruta24"><ColaLinea app={e.app} branch="main" c={d.cola} /></div>}
    </Panel24>
  );
}

export function FichaEncargo({ id, cola, onCola }: { id: number; cola?: Cola; onCola: () => void }) {
  const { data: e, error, reload: reloadE } = usePoll(() => api.encargo(id, true), [id], 15000);
  const { data: comentarios, reload: reloadComentarios } = usePoll(api.comentarios, [], 15000);
  const [todo, setTodo] = useState(false);
  const [comentando, setComentando] = useState(false);
  const [escogido, setEscogido] = useState(false);
  const [dicho, setDicho] = useState<string>();
  const reload = () => { reloadE(); reloadComentarios(); onCola(); };
  const hilo = porTrabajo(comentarios, "encargoId").get(id) ?? [];
  const log = [...(e?.log ?? [])].reverse();
  const noEsta = error instanceof ApiError && error.status === 404;
  return (
    <div className="ficha-ruta24" id={`encargo-${id}`}>
      <div className="fila-entorno24 entre-entorno24"><Volver24 a="/ruta?tab=encargos">{t("Encargos")}</Volver24>{e && <EstadoEncargo e={e} cola={cola} />}</div>
      {noEsta ? <p className="vacio-ruta24">{t("There is no encargo #{n}, or it is of an app you do not see.", { n: id })}</p> : <ErrorBox error={error} />}
      {!e && !error && <EsqTarjetas n={1} />}
      {e && (
        <>
          <section className="panel-entorno24 resumen-ruta24">
            <small>{t("Encargo #{n}", { n: e.id })}{e.app ? <> · <Link to={`/apps/${e.app}`}>{e.app}</Link></> : ` · ${lugarDe(e) || t("No app")}`}</small>
            <h2>{e.title}</h2>
            {e.status === "taken" || e.status === "waiting" ? <p>{cola?.fuera?.find((w) => w.id === e.id)?.ultimoAvance?.note ?? doingText(e)}</p>
              : e.result ? <TextoConFormato text={e.result} /> : e.comment ? <p><strong>{t("Sent back:")}</strong> {e.comment}</p> : null}
            <div className="datos-ruta24">
              <span>{e.keyName || t("Nobody has it")}</span>
              {e.difficulty ? <span><Dificultad d={e.difficulty} small /> {costoDe(e)}</span> : <span>{costoDe(e)}</span>}
              {e.route && <span>{t(routeLabel[e.route])}</span>}
              <span>{t("Asked by {who}", { who: e.createdBy })} · {timeAgo(e.createdAt)}</span>
            </div>
            {!!e.spentMicros && <EstimateBar estimate={e.estimateMicros ?? 0} spent={e.spentMicros} />}
            <PorQueCuesta e={e} />
            {e.body && <details className="pedido-ruta24" open={e.status === "pending"}><summary>{t("What was asked")}</summary><TextoConFormato text={e.body} /></details>}
          </section>
          {dicho && <p className="dicho-ruta24" role="status">{dicho}</p>}
          <div className="pares-entorno24">
            <Panel24 titulo={t("Avances")} id="ficha-avances">
              {log.length ? <Cronica24 sucesos={(todo ? log : log.slice(0, PRIMEROS)).map(suceso)} nombre={t("Avances")} /> : <p className="nada-ruta24">{t("Nothing happened yet.")}</p>}
              {log.length > PRIMEROS && <button type="button" className="mas-ruta24" aria-expanded={todo} onClick={() => setTodo(!todo)}>
                {todo ? t("Show less") : tn(log.length - PRIMEROS, "See one more", "See {n} more")}</button>}
            </Panel24>
            <div>
              <Aceptacion e={e} onChange={reload} />
              <Evidencia e={e} cola={cola} onChange={reload} />
              <Panel24 titulo={t("Next step")} id="ficha-paso">
                {e.status === "asking" && e.question && <Pregunta e={e} onDone={(msg) => { setDicho(msg); reload(); }} />}
                <div className="caja-ruta24 paso-ruta24">
                  {e.status === "pending" && !tieneLugar(e) && <EscogerApp e={e} onChange={reload} />}
                  {e.status === "pending" && e.infra && session.role === "admin" && cola && !cola.infraRepo && <FaltaRepoInfra />}
                  {e.status === "pending" && tieneLugar(e) && <div className="escoge-ruta24"><Escoger e={e} cola={cola} chosen={escogido} onChoose={setEscogido} /> <span className="small">{t("Choose it, to send it from the bar below")}</span></div>}
                  <AccionesEncargo e={e} cola={cola} onChange={reload} />
                  {e.app && e.status === "delivered" && <Ir24 a={`/apps/${e.app}/mesa`}>{t("See what is ready in {app}", { app: e.app })}</Ir24>}
                </div>
                <Pliegue24 abierto={hilo.length > 0} key={comentarios ? "ya" : "aun"} titulo={hilo.length ? t("Comments · {n}", { n: hilo.length }) : t("Comment on the encargo")}>
                  <Comentarios list={hilo} encargoId={e.id} onChange={reload} abierto={comentando || !hilo.length} poner={setComentando} />
                  {hilo.length > 0 && !comentando && <button type="button" className="et-boton" onClick={() => setComentando(true)}>{t("Comment")}</button>}
                </Pliegue24>
              </Panel24>
            </div>
          </div>
          <BarraMandar chosen={escogido ? [e] : []} onClear={() => setEscogido(false)} onSent={(n) => {
            setEscogido(false); setDicho(tn(n, "Sent {n} encargo to the coding agent.", "Sent {n} encargos to the coding agent.")); reload();
          }} />
        </>
      )}
    </div>
  );
}
