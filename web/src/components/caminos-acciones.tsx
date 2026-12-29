// What a person does about a branch without leaving Roads: ask an agent to fix what failed, resolve a conflict seeing both
// sides, or merge it. And what became of what was asked (Pedido), on the branch's own card.
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, dollars, type App, type CaminosBranch, type CaminosRun, type Choque, type Encargo, type Run } from "../api";

import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { EsqRenglones } from "./esqueleto";
import { ErrorBox } from "./ui";

interface Accion { app: App; b: CaminosBranch; run: CaminosRun; onNo: () => void; onListo: () => void }

/** The box under a card: it takes the focus when it opens, and Escape closes it. */
function Caja({ titulo, onNo, children }: { titulo: string; onNo: () => void; children: ReactNode }) {
  const id = useId(), caja = useRef<HTMLElement>(null);
  useEffect(() => { caja.current?.focus(); }, []);
  return (
    <section ref={caja} className="viaje-panel" tabIndex={-1} aria-labelledby={id} onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); onNo(); } }}>
      <h3 id={id}>{titulo}</h3>
      {children}
    </section>
  );
}

/** Sends one thing and says what went wrong in place. */
function useEnviar(onListo: () => void) {
  const [busy, setBusy] = useState(false), [error, setError] = useState<unknown>();
  const enviar = (que: () => Promise<unknown>) => {
    setBusy(true); setError(undefined);
    que().then(() => { setBusy(false); onListo(); }, (e) => { setBusy(false); setError(e); });
  };
  return { busy, error, enviar };
}

/** What asking costs, said before asking. */
const Costo = () => <p className="small muted">{t("The coding agent takes it by itself when it is cheap and your AI page allows it. Otherwise it says what it would cost and waits for you.")}</p>;

/** Asks an agent to fix a branch that failed, on the branch itself; what failed is already written. */
export function PedirArreglo({ app, b, run, onNo, onListo }: Accion) {
  const conexion = useConexion(), id = useId();
  const [texto, setTexto] = useState(() => (run.failed?.length ? t("Fix what failed at {steps}, without removing or weakening the tests.", { steps: run.failed.join(", ") }) : t("Find out why it failed and fix it, without removing or weakening the tests.")));
  const { busy, error, enviar } = useEnviar(onListo);
  const pedir = () => enviar(() => api.createEncargo({
    title: t("Fix run #{n} of {app}", { n: run.id, app: app.name }), app: app.name, runId: run.id,
    body: [texto.trim(), t("Run #{n} of {app} failed on {branch} ({sha}).", { n: run.id, app: app.name, branch: b.name, sha: run.sha.slice(0, 7) }), ...(run.failed ?? []).map((s) => `- ${s}`), run.message ?? ""].filter(Boolean).join("\n"),
  }));
  return (
    <Caja titulo={t("What should it do?")} onNo={onNo}>
      <label className="sr-only" htmlFor={id}>{t("What should it do?")}</label>
      <textarea id={id} rows={3} maxLength={4000} value={texto} onChange={(e) => setTexto(e.target.value)} />
      <p className="small">{t("It works on this same branch. Then the tests run again, and you decide whether it is merged.")}</p>
      <Costo />
      {error !== undefined && <ErrorBox error={error} />}
      <div className="viaje-botones">
        <button type="button" className="et-boton chico principal" {...apagado(conexion, busy || !texto.trim())} onClick={pedir}>{t("Ask for the fix")}</button>
        <button type="button" className="et-boton chico" onClick={onNo}>{t("Not now")}</button>
      </div>
    </Caja>
  );
}

type Como = "dos" | "main" | "rama";

/** Both sides of a conflict, and what to keep. */
export function ResolverChoque({ app, b, run, onNo, onListo }: Accion) {
  const conexion = useConexion(), id = useId();
  const [choque, setChoque] = useState<Choque>(), [falla, setFalla] = useState<unknown>();
  const [como, setComo] = useState<Como>("dos"), [nota, setNota] = useState("");
  const { busy, error, enviar } = useEnviar(onListo);
  useEffect(() => {
    let vivo = true;
    api.choque(app.name, b.name).then((c) => vivo && setChoque(c), (e) => vivo && setFalla(e));
    return () => { vivo = false; };
  }, [app.name, b.name]);
  const main = app.defaultBranch;
  const opciones: { id: Como; texto: string; nota: string }[] = [
    { id: "dos", texto: t("Keep both"), nota: t("The agent joins them so that both changes still do what they meant.") },
    { id: "main", texto: t("Keep {main}'s", { main }), nota: t("What this branch changed in those lines is lost.") },
    { id: "rama", texto: t("Keep this branch's"), nota: t("What {main} changed in those lines is lost.", { main }) },
  ];
  const pide = { dos: t("Keep what both sides meant."), main: t("Where they conflict, keep what {main} has.", { main }), rama: t("Where they conflict, keep what this branch has.") }[como];
  const pedir = () => enviar(() => api.createEncargo({
    title: t("Resolve the conflict of {branch} in {app}", { branch: b.name, app: app.name }), app: app.name, runId: run.id,
    body: [
      t("The branch {branch} passed run #{n}, but it conflicts with {main}.", { branch: b.name, n: run.id, main }), ...(choque?.files ?? []).map((f) => `- ${f.path}`), pide, nota.trim(),
      t("Resolve it on {branch} itself: merge {main} into it (with git, or with merge_default_branch, the coding agent's tool) and push. Say what you kept in each file. A person merges it.", { branch: b.name, main }),
    ].filter(Boolean).join("\n"),
  }));
  // Both sides only added lines: rendimiento joins them without an agent.
  const solo = choque && choque.files.length === 0 && !choque.more;
  return (
    <Caja titulo={t("Two changes touched the same lines")} onNo={onNo}>
      {falla !== undefined && <p role="status">{t("The two sides could not be read. You can still ask an agent to resolve it.")}</p>}
      {!choque && falla === undefined && <EsqRenglones n={4} />}
      {solo && <p>{t("rendimiento can join them by itself: it brings {main} into the branch and tests it again. Nothing is merged.", { main })}</p>}
      {choque?.files.map((f) => (
        <div key={f.path} className="choque-archivo">
          <h4><code>{f.path}</code></h4>
          {f.deleted && <p>{f.deleted === "main" ? t("{main} deleted this file, and the branch changed it.", { main }) : t("The branch deleted this file, and {main} changed it.", { main })}</p>}
          {!f.deleted && !f.places?.length && <p>{t("Both changed it, and it has no lines to show.")}</p>}
          {f.places?.map((l) => (
            <div key={l.line} className="choque-lados">
              <div><span>{t("In {main}", { main })}</span><pre tabIndex={0}>{l.main || t("(nothing: it deleted these lines)")}</pre></div>
              <div><span>{t("In this branch, line {n}", { n: l.line })}</span><pre tabIndex={0}>{l.branch || t("(nothing: it deleted these lines)")}</pre></div>
              {l.cut && <p className="small muted">{t("Only the first lines are shown.")}</p>}
            </div>
          ))}
          {!!f.more && <p className="small muted">{tn(f.more, "And {n} more place in this file.", "And {n} more places in this file.")}</p>}
        </div>
      ))}
      {!!choque?.more && <p className="small muted">{tn(choque.more, "Both changed {n} more file, not shown.", "Both changed {n} more files, not shown.")}</p>}
      {!solo && (choque || falla !== undefined) && (
        <>
          <fieldset className="choque-como">
            <legend>{t("What should be kept?")}</legend>
            {opciones.map((o) => (
              <label key={o.id}><input type="radio" name={id} checked={como === o.id} onChange={() => setComo(o.id)} /><span><strong>{o.texto}</strong><span className="small muted">{o.nota}</span></span></label>
            ))}
          </fieldset>
          <label className="field"><span>{t("Anything it should know (optional)")}</span><textarea rows={2} maxLength={2000} value={nota} onChange={(e) => setNota(e.target.value)} /></label>
          <Costo />
        </>
      )}
      {error !== undefined && <ErrorBox error={error} />}
      <div className="viaje-botones">
        {solo
          ? <button type="button" className="et-boton chico principal" {...apagado(conexion, busy)} onClick={() => enviar(() => api.traerMain(app.name, b.name, run.sha))}>{t("Join them and test")}</button>
          : <button type="button" className="et-boton chico principal" {...apagado(conexion, busy || (!choque && falla === undefined))} onClick={pedir}>{t("Have the agent resolve it")}</button>}
        <button type="button" className="et-boton chico" onClick={onNo}>{t("Not now")}</button>
      </div>
    </Caja>
  );
}

/** The person's yes to merge a branch, saying first what no step tested and what did not pass on a copy. */
export function IntegrarRama({ app, b, run, onNo, onListo }: Accion) {
  const conexion = useConexion();
  const [completa, setCompleta] = useState<Run>(), [falla, setFalla] = useState<unknown>();
  const { busy, error, enviar } = useEnviar(onListo);
  useEffect(() => {
    let vivo = true;
    api.run(run.id).then((r) => vivo && setCompleta(r), (e) => vivo && setFalla(e));
    return () => { vivo = false; };
  }, [run.id]);
  if (completa?.approvedBy) return <Caja titulo={t("It already has a yes")} onNo={onNo}><p>{t("{who} approved merging it: rendimiento merges it into {branch} in a moment, or says here what GitHub asks for first.", { who: completa.approvedBy, branch: app.defaultBranch })}</p></Caja>;
  return (
    <Caja titulo={t("Merge «{name}»?", { name: b.title || b.name })} onNo={onNo}>
      <p>{t("It goes into {main} and is published. Then its branch and its copy are deleted, and its pull request is not opened again.", { main: app.defaultBranch })}</p>
      {completa?.dry?.failed && <p className="viaje-ojo">{t("A check did not pass en seco. Merging it is your yes despite that.")} <Link to={`/apps/${app.name}/runs/${run.id}`}>{t("See the run")}</Link></p>}
      {!!completa?.untested?.length && <p className="viaje-ojo">{t("No step tested part of this change.")} <Link to={`/apps/${app.name}/runs/${run.id}`}>{t("See the run")}</Link></p>}
      {falla !== undefined && <ErrorBox error={falla} />}
      {error !== undefined && <ErrorBox error={error} />}
      <div className="viaje-botones">
        <button type="button" className="et-boton chico principal" {...apagado(conexion, busy || !completa)} onClick={() => enviar(() => api.approveMerge(run.id))}>{t("Yes, merge it")}</button>
        <button type="button" className="et-boton chico" onClick={onNo}>{t("Not now")}</button>
      </div>
    </Caja>
  );
}

/** Where what was asked for a branch is: who has it, what it would cost, what it asks. */
export function Pedido({ e, onChange }: { e: Encargo; onChange: () => void }) {
  const conexion = useConexion();
  const { busy, error, enviar } = useEnviar(onChange);
  const cuesta = e.estimateMicros ? dollars(e.estimateMicros) : "";
  const espera = e.status === "pending" && !e.doNow;
  const dice = e.status === "asking" ? t("The agent asks you something before going on.")
    : e.status === "delivered" ? t("The agent finished: see what it did.")
    : e.status === "waiting" ? t("The agent is waiting for the tests.")
    : e.status === "taken" ? t("An agent is working on it.")
    : e.givenBack ? t("The agent could not finish it: see why.")
    : e.doNow ? t("Sent to the agent. It waits its turn.")
    : cuesta ? t("Asked for. It would cost about {money}.", { money: cuesta })
    : t("Asked for. How much it would cost is being worked out.");
  return (
    <div className="viaje-pedido">
      <p role="status">{dice} <Link to={`/ruta?tab=encargos#encargo-${e.id}`}>{t("Encargo #{id}", { id: e.id })}</Link></p>
      {espera && !e.givenBack && cuesta && <button type="button" className="et-boton chico" {...apagado(conexion, busy)} onClick={() => enviar(() => api.doEncargos([e.id]))}>{t("Send it to the agent")}</button>}
      {error !== undefined && <ErrorBox error={error} />}
    </div>
  );
}
