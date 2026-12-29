// The Ruta's front page, «Para usted» (Cotija v24): the encargos in four figures; «Su decisión», what waits for the
// person's word: what an agent asks (answered there, or passed to the person's own agent), each delivery, then one
// row for each other thing with ONE action (decide, rate a known failure, do what only they can, read a comment
// nobody answered) and the encargos nobody has yet (chosen right there, their app too); beside it, what agents have
// in their hands, who works on what, and the latest note.
import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, dollars, session, timeAgo, type AhoraLlave, type Cola, type Encargo, type Portada } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { t, tn } from "../i18n";
import { doingText } from "./cola";
import { BarraMandar, Dificultad, EscogerApp, fichaDe, lugarDe, porQueNo, routeLabel, tieneLugar } from "./encargos";
import { Ficha24, Ir24 } from "../cotija/Entorno24";
import { Cifras24, G24, Loza24, Renglon24, type Glifo24 } from "../cotija/Piezas24";
import { primera } from "./texto";
import { resumenDe } from "./vista-encargos";
import { EsqAhora, EsqPortada } from "./esqueleto";
import { PidePermiso } from "./permisos";
import { paginaDisco, queHacerDisco, tituloHallazgo } from "./agente_infra";

/** One thing that needs the person: its drawing, what, a line more, and its one action. */
function Fila({ color, de, que, mas, accion, a }: { color: "maiz" | "anil" | "nopal" | "rosa" | "arena" | "teja"; de: Glifo24; que: ReactNode; mas?: ReactNode; accion: string; a: string }) {
  return (
    <article className="pu-fila">
      <Loza24 de={de} color={color} />
      <span className="pu-texto"><strong>{que}</strong>{mas && <span>{mas}</span>}</span>
      <Link className="et-boton principal" to={a}>{accion}</Link>
    </article>
  );
}

/** A delivery to review: what was asked, what the agent says of it, and the way to its page. */
function Revision({ e }: { e: Encargo }) {
  const dicho = primera(e.result || e.body, 170);
  return (
    <article className="decide-ruta24">
      <div className="alto-ruta24"><strong>{t("Encargo #{n}", { n: e.id })}{tieneLugar(e) ? ` · ${lugarDe(e)}` : ""}</strong><Ficha24 tono="warn" de="alert">{t("To review")}</Ficha24></div>
      <h3>{e.title}</h3>
      {dicho && <p>{dicho}</p>}
      <div className="fila-entorno24 entre-entorno24">
        <Link className="et-boton principal" to={fichaDe(e.id)} aria-label={t("Review encargo #{n}", { n: e.id })}>{t("Review the delivery")}<G24 de="arrow" /></Link>
        <span className="small muted">{[e.keyName, e.spentMicros ? dollars(e.spentMicros) : ""].filter(Boolean).join(" · ")}</span>
      </div>
    </article>
  );
}

/** The encargos nobody has: choose which go to the coding agent, or their app when it is missing. */
function SinQuien({ list, cola, chosen, setChosen, onChange }: { list: Encargo[]; cola?: Cola; chosen: number[]; setChosen: (l: number[]) => void; onChange: () => void }) {
  const [app, setApp] = useState<number>();
  return (
    <section className="pu-grupo" aria-labelledby="pu-sin-quien">
      <div className="pu-grupo-cabeza">
        <Loza24 de="clock" color="arena" />
        <span className="pu-texto">
          <strong id="pu-sin-quien">{tn(list.length, "{n} encargo waits for someone to do it", "{n} encargos wait for someone to do them")}</strong>
          <span>{cola && cola.mode !== "off" ? t("Choose the ones you send to the agent") : t("Leave them to your agent, or turn on the coding agent")}</span>
        </span>
      </div>
      <ul className="pu-lista">
        {list.slice(0, 8).map((e) => {
          const motivo = porQueNo(e, cola);
          return (
            <li key={e.id} className={tieneLugar(e) ? "" : "falta"}>
              {tieneLugar(e) ? (
                <label className="et-escoger" title={motivo || t("Choose it")}>
                  <input type="checkbox" checked={chosen.includes(e.id)} disabled={!!motivo}
                    aria-label={motivo ? t("Encargo {n} cannot be chosen: {why}", { n: e.id, why: motivo }) : t("Choose encargo {n}", { n: e.id })}
                    onChange={(ev) => setChosen(ev.target.checked ? [...chosen, e.id] : chosen.filter((x) => x !== e.id))} />
                </label>
              ) : <span className="pu-falta" aria-hidden="true">!</span>}
              <span className="pu-texto">
                <strong><span className="muted">#{e.id}</span> {e.title}</strong>
                {tieneLugar(e) ? (
                  <span className="pu-meta">{lugarDe(e)}{e.difficulty ? <> · <Dificultad d={e.difficulty} small /> · ~{dollars(e.estimateMicros ?? 0)}</> : null}
                    {e.route && <> · {t(routeLabel[e.route])}</>}</span>
                ) : <span className="pu-meta falta">{t("It does not say which app it is about")}</span>}
              </span>
              {tieneLugar(e) ? (
                <Link className="et-boton redondo" to={fichaDe(e.id)} aria-label={t("More for encargo {n}", { n: e.id })} title={t("Open it")}>⋯</Link>
              ) : app === e.id ? <EscogerApp e={e} compacto onChange={() => { setApp(undefined); onChange(); }} />
                : <button type="button" className="et-boton" onClick={() => setApp(e.id)}>{t("Choose app")}</button>}
            </li>
          );
        })}
      </ul>
      <Link className="pu-ver-todos" to="/ruta?tab=encargos">{list.length > 8 ? tn(list.length, "See the {n} encargos", "See the {n} encargos") : t("See every encargo")}</Link>
    </section>
  );
}

/** A letter for an option: A, B, C, D. */
const letra = (i: number) => String.fromCharCode(65 + i);

/**
 * What the coding agent asks (Ruta 178): the question, its options and a line more, answered right here
 * («Answer and let it go on»: it resumes on its branch with the answer) or passed to the person's own agent.
 */
export function Pregunta({ e, onDone }: { e: Encargo; onDone: (msg: string) => void }) {
  const q = e.question!;
  const [opcion, setOpcion] = useState<number>();
  const [mas, setMas] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const puede = session.role !== "guest";
  const respuesta = [opcion !== undefined ? `${letra(opcion)}. ${q.options[opcion]}` : "", mas.trim()].filter(Boolean).join("\n");
  const hacer = async (f: () => Promise<unknown>, msg: string) => {
    setBusy(true);
    setError(undefined);
    try {
      await f();
      onDone(msg);
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="pu-grupo pu-pregunta" aria-labelledby={`pu-pregunta-${e.id}`}>
      <div className="pu-grupo-cabeza">
        <Loza24 de="bot" color="anil" />
        <span className="pu-texto">
          <strong id={`pu-pregunta-${e.id}`}>{t("The agent asks you · encargo #{n}", { n: e.id })}</strong>
          <span>{e.title}{tieneLugar(e) ? ` · ${lugarDe(e)}` : ""} · {timeAgo(q.askedAt)} · {t("it stopped to wait, spending nothing")}</span>
        </span>
      </div>
      <p className="pu-pregunta-texto">{q.question}</p>
      {q.options.length > 0 && (
        <div className="pu-opciones" role="radiogroup" aria-label={t("The options")}>
          {q.options.map((o, i) => (
            <label key={i} className={`pu-opcion${opcion === i ? " elegida" : ""}`}>
              <input type="radio" name={`pregunta-${e.id}`} checked={opcion === i} disabled={!puede} onChange={() => setOpcion(i)} />
              <span><strong>{letra(i)}.</strong> {o}</span>
            </label>
          ))}
        </div>
      )}
      {puede && (
        <label className="pu-mas">
          <span className="small muted">{q.options.length ? t("Something more (optional)") : t("Your answer")}</span>
          <textarea rows={2} value={mas} maxLength={4000} onChange={(ev) => setMas(ev.target.value)} />
        </label>
      )}
      <ErrorBox error={error} />
      {puede && (
        <div className="pu-acciones">
          <button type="button" className="et-boton principal anil" disabled={busy || !respuesta}
            onClick={() => hacer(() => api.answerEncargo(e.id, respuesta), t("Answered: the coding agent goes on with encargo #{n}.", { n: e.id }))}>
            {t("Answer and let it go on")}
          </button>
          <button type="button" className="et-boton" disabled={busy}
            onClick={() => hacer(() => api.passEncargo(e.id), t("Encargo #{n} went to your agent, with the question.", { n: e.id }))}>
            {t("Pass it to my agent")}
          </button>
        </div>
      )}
      <p className="small muted">{t("It spends nothing while it waits. If nobody answers in 3 days, it goes to your agent with the question. Answered, it goes on on the same branch, with what it had.")}</p>
    </section>
  );
}

/** A call this recent says the agent is at work; an open cargo quieter than this, that it went quiet. */
const TRABAJANDO_MS = 15 * 60 * 1000;

/** How one key is: working (a call in the last minutes), quiet with a cargo open, or done for now. */
function estadoDe(l: AhoraLlave): { tono: string; texto: string } {
  const hace = l.ultima ? Date.now() - new Date(l.ultima.at).getTime() : Infinity;
  if (hace < TRABAJANDO_MS) return { tono: "trabaja", texto: t("Working") };
  if (l.cargo || l.encargos.length > 0) return { tono: "callado", texto: t("Quiet") };
  return { tono: "libre", texto: t("No cargo") };
}

/**
 * «Ahora» (Ruta 267): which agent works on what. Each key with its state, what its cargo is for and the to-dos it
 * said it does, the encargos it has, and its last call. A cargo with no call in six hours closes by itself.
 */
function Ahora() {
  const { data, error } = usePoll(api.rutaAhora, [], 20000);
  const llaves = data ?? [];
  return (
    <section className="panel-entorno24 ahora" aria-labelledby="pu-ahora">
      <div className="cabeza-entorno24"><h2 id="pu-ahora">{t("The team's activity")}</h2></div>
      {!data && !error && <EsqAhora />}
      {!!error && !data && <p className="nada-ruta24">{t("Who is working could not be read now.")}</p>}
      {data && llaves.length === 0 && <p className="nada-ruta24">{t("No agent is working, nor worked today.")}</p>}
      {llaves.length > 0 && (
        <ul className="ahora-lista">
          {llaves.map((l) => {
            const e = estadoDe(l);
            return (
              <li key={l.keyId} className={`ahora-llave ${e.tono}`}>
                <span className="ahora-inicial" aria-hidden="true"><G24 de={e.tono === "callado" ? "clock" : "bot"} /></span>
                <div className="ahora-texto">
                  <div className="ahora-cabeza">
                    <strong>{l.llave}</strong>
                    <span className={`ahora-estado ${e.tono}`}><i aria-hidden="true" />{e.texto}</span>
                  </div>
                  {l.cargo && <p className="ahora-que">{l.cargo.purpose}</p>}
                  {l.cargo && l.cargo.entradas.length > 0 && (
                    <p className="ahora-entradas">
                      {l.cargo.entradas.map((x) => (
                        <Link key={x.id} to={`/ruta?tab=ruta&entrada=${x.id}`} title={x.title} className={x.done ? "hecha" : undefined}>#{x.id}</Link>
                      ))}
                    </p>
                  )}
                  {l.encargos.map((x) => (
                    <p key={x.id} className="ahora-encargo small">
                      <Link to={fichaDe(x.id)}><span className="muted">#{x.id}</span> {x.title}</Link>
                      {(x.doing || (x.status === "waiting" && x.waitingRun)) && <span className="muted"> · {doingText(x as unknown as Encargo)}</span>}
                    </p>
                  ))}
                  <p className="small muted">
                    {l.ultima
                      ? <>{t("Last call")} <code>{l.ultima.tool}</code>{!l.ultima.ok && <> ✕</>} · {timeAgo(l.ultima.at)}</>
                      : l.cargo ? t("Took its cargo {time}, no call since", { time: timeAgo(l.cargo.since) }) : null}
                  </p>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

/** What agents have in their hands: the platform's coding agent, then each encargo, with where it stands. */
function EnCurso({ cola }: { cola?: Cola }) {
  const suyo = cola?.now[0];
  return (
    <section className="panel-entorno24" aria-labelledby="pu-en-curso">
      <div className="cabeza-entorno24"><h2 id="pu-en-curso">{t("Work in progress")}</h2><Ir24 a="/ruta?tab=encargos">{t("See the board")}</Ir24></div>
      {cola?.now.map((e) => <Renglon24 key={e.id} a={fichaDe(e.id)} de="bot" titulo={`#${e.id} · ${e.title}`} sub={`${t("The coding agent")} · ${doingText(e)} · ${t("{spent} of about {estimate}", { spent: dollars(e.spentMicros ?? 0), estimate: dollars(e.estimateMicros ?? 0) })}`} />)}
      {cola?.fuera?.map((w) => <Renglon24 key={w.id} a={fichaDe(w.id)} de="bot" titulo={`#${w.id} · ${w.title}`} sub={`${w.keyName ?? ""} · ${resumenDe(w, cola)}`} />)}
      {cola && (
        <Renglon24 a="/ruta?tab=agente" de="corre" titulo={cola.mode === "off" ? t("The coding agent is off") : suyo ? t("The coding agent's queue") : t("The agent is resting")}
          sub={cola.next.length ? `${tn(cola.next.length, "{n} in line", "{n} in line")}: ${cola.next.slice(0, 3).map((e) => `#${e.id}`).join(", ")}` : t("Nothing waits in its line.")} />
      )}
    </section>
  );
}

/** «Para usted»: the Ruta's front page. decir tells the page's head how it goes. */
export function ParaUsted({ cola, onCola, decir }: { cola?: Cola; onCola: () => void; decir: (s: string) => void }) {
  const { data, error, reload } = usePoll(api.portada, [], 20000);
  const [chosen, setChosen] = useState<number[]>([]);
  const [sent, setSent] = useState<string>();
  const change = () => { reload(); onCola(); };
  const p: Portada | undefined = data;
  const cuantas = p ? (p.asking?.length ?? 0) + (p.permisos?.length ?? 0) + (p.infra?.length ?? 0) + p.review.length + p.decide.length + p.yours.length + p.rate.length + p.unanswered.length + p.unowned.length + (p.sinNoticias?.length ?? 0) + ((p.proteger?.length ?? 0) > 0 ? 1 : 0) : 0;
  const dicho = !p ? "" : [
    cuantas ? tn(cuantas, "{n} thing waits for your word", "{n} things wait for your word") : t("Nothing waits for your word"),
    p.counts.withAgents ? tn(p.counts.withAgents, "agents have {n} encargo", "agents have {n} encargos") : "",
  ].filter(Boolean).join("; ") + ".";
  useEffect(() => { if (dicho) decir(dicho); }, [dicho, decir]);
  const ultima = p?.latest[0];
  return (
    <div className="portada">
      <ErrorBox error={error} />
      {!p && !error && <EsqPortada />}
      {p && (
        <>
          <Cifras24 nombre={t("The encargos, in figures")} cifras={[
            { de: "mezcla", color: "maiz", nombre: t("To review"), n: p.review.length + (p.asking?.length ?? 0), a: "/ruta?tab=encargos" },
            { de: "bot", color: "anil", nombre: t("With agents"), n: p.counts.withAgents, a: "/ruta?tab=agente" },
            { de: "clock", color: "arena", nombre: t("To take"), n: p.unowned.length, a: "/ruta?tab=encargos" },
            { de: "check", color: "nopal", nombre: t("Done today"), n: p.counts.doneToday, a: "/ruta?tab=agente" },
          ]} />
          <div className="pares-entorno24">
            <div className="pu-principal">
              <section className="panel-entorno24" aria-labelledby="pu-decision">
                <div className="cabeza-entorno24"><h2 id="pu-decision">{t("Your decision")}</h2>{cuantas > 1 && <span className="small muted">{tn(cuantas, "{n} thing", "{n} things")}</span>}</div>
                {sent && <p className="dicho-ruta24" role="status">{sent}</p>}
                {(p.permisos ?? []).map((x) => <PidePermiso key={`p${x.id}`} p={x} onDone={(msg) => { setSent(msg); change(); }} />)}
                {(p.asking ?? []).map((e) => <Pregunta key={`q${e.id}`} e={e} onDone={(msg) => { setSent(msg); change(); }} />)}
                {p.review.map((e) => <Revision key={`r${e.id}`} e={e} />)}
                {(p.infra ?? []).map((h) => h.tipo === "disco" ? (
                  <Fila key={`i${h.id}`} color={h.datos.aviso === undefined ? "teja" : "maiz"} de="server"
                    que={t("Running out of disk: {what} ({pct} %)", { what: tituloHallazgo(h), pct: Number(h.datos.librePct ?? 0) })} mas={queHacerDisco()} accion={t("See")} a={paginaDisco(h)} />
                ) : (
                  <Fila key={`i${h.id}`} color="teja" de="server" que={t("The infrastructure agent asks: {what}", { what: tituloHallazgo(h) })}
                    mas={h.accion === "sin-ci" ? t("It would label the node rendimiento.ai/construye=no") : t("It would restart the daemon's pod")}
                    accion={t("See")} a="/infraestructura#agente-infra" />
                ))}
                {(p.proteger?.length ?? 0) > 0 && (
                  <Fila color="teja" de="escudo" que={tn(p.proteger!.length, "Protect the default branch: {n} app", "Protect the default branch: {n} apps")}
                    mas={<>{p.proteger!.map((a, i) => <span key={a}>{i > 0 && ", "}<Link to={`/apps/${a}`}>{a}</Link></span>)} · {t("urgent")}</>}
                    accion={t("See what is missing")} a={`/apps/${p.proteger![0]}`} />
                )}
                {cuantas === 0 && <p className="pu-nada">{t("Nothing needs you now. When an agent delivers something, or something waits for your word, it shows here.")}</p>}
                {(p.sinNoticias ?? []).map((w) => (
                  <Fila key={`n${w.id}`} color="rosa" de="clock" que={t("No news from {agent} on encargo #{n}", { agent: w.keyName ?? "", n: w.id })}
                    mas={<>{w.title} · {t("last heard {time}", { time: timeAgo(w.ultimaNoticia) })}</>} accion={t("See")} a={`/ruta?tab=agente#fuera-${w.id}`} />
                ))}
                {p.decide.map((e) => (
                  <Fila key={`d${e.id}`} color="anil" de="branch" que={t("Decide: {title}", { title: e.title })} mas={primera(e.body) || timeAgo(e.updatedAt)}
                    accion={t("Decide")} a={`/ruta?tab=ruta&entrada=${e.id}`} />
                ))}
                {p.rate.map((m) => (
                  <Fila key={`c${m.id}`} color="rosa" de="alert" que={t("Rate: a failure of {app}", { app: m.app })} mas={t("The diagnostician is not sure · run #{n}", { n: m.runId })}
                    accion={t("Rate")} a={`/apps/${m.app}/runs/${m.runId}`} />
                ))}
                {p.yours.map((e) => (
                  <Fila key={`y${e.id}`} color="maiz" de="lapiz" que={t("Do it yourself: {title}", { title: e.title })} mas={primera(e.body) || t("Only you can do it")}
                    accion={t("Steps")} a={`/ruta?tab=ruta&entrada=${e.id}`} />
                ))}
                {p.unanswered.map((c) => (
                  <Fila key={`u${c.id}`} color="arena" de="mail" que={t("Nobody answered: {about}", { about: c.about || t("a comment") })} mas={`${c.author}: ${primera(c.body, 70)}`}
                    accion={t("Read")} a={c.encargoId ? fichaDe(c.encargoId) : "/ruta?tab=cargos"} />
                ))}
                {p.unowned.length > 0 && <SinQuien list={p.unowned} cola={cola} chosen={chosen} setChosen={setChosen} onChange={change} />}
              </section>
              <EnCurso cola={cola} />
            </div>
            <div>
              <Ahora />
              <section className="panel-entorno24" aria-labelledby="pu-nota">
                <div className="cabeza-entorno24"><h2 id="pu-nota">{t("The latest note")}</h2><Ir24 a="/ruta?tab=cuaderno">{t("Journal")}</Ir24></div>
                {ultima && <Renglon24 a={`/ruta?tab=ruta&entrada=${ultima.id}`} de="libreta" titulo={ultima.title} sub={`#${ultima.id} · ${ultima.author} · ${timeAgo(ultima.updatedAt)}`} />}
                <Renglon24 a="/ruta?tab=pendientes" de="clock" titulo={tn(p.counts.pendientes, "{n} to-do for later", "{n} to-dos for later")} sub={t("What nobody took up yet.")} />
                {p.counts.vividoNew > 0 && <Renglon24 a="/ruta?tab=vivido" de="corazon" titulo={tn(p.counts.vividoNew, "{n} new story", "{n} new stories")} sub={t("In lo vivido, in people's words.")} />}
              </section>
            </div>
          </div>
        </>
      )}
      <BarraMandar chosen={(p?.unowned ?? []).filter((e) => chosen.includes(e.id))} onClear={() => setChosen([])} onSent={(n) => {
        setChosen([]); setSent(tn(n, "Sent {n} encargo to the coding agent.", "Sent {n} encargos to the coding agent.")); change();
      }} />
    </div>
  );
}
