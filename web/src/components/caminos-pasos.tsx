// An app's branches step by step (the Caminos tab's first view): what waits for the person, what is on its way, what was
// published. Each branch is a row with the trip every change makes, one sentence with what it waits for and one button.
import { useRef, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, timeAgo, type Abierta, type App, type Caminos, type CaminosBranch, type CaminosRun, type CopiaLive, type Copias, type Encargo } from "../api";
import { forjaOf, newPullURL, pullURL } from "../forja";
import { t, tn } from "../i18n";
import { copiaTrabaja, pasoFrase } from "./copia-pasos";
import { copiaAnchor, goToCopia, mayActOnCopies } from "./copias";
import { IntegrarRama, PedirArreglo, Pedido, ResolverChoque } from "./caminos-acciones";
import { ProbarAhora } from "./copias-fila";
import { usePoll } from "./ui";

type Estado = "hecho" | "ahora" | "mal" | "falta";
type Grupo = "usted" | "va" | "publicada" | "parada";

export interface Viaje { b: CaminosBranch; ultima: CaminosRun; copia?: CopiaLive; release?: number; choca: boolean; turno?: number; duerme?: boolean; grupo: Grupo; pasos: { texto: string; estado: Estado }[] }

const corre = (r?: CaminosRun) => r?.status === "running" || r?.status === "queued";
const esDependencia = (b: CaminosBranch) => /^(renovate|dependabot)\//.test(b.name);

/** Where a branch is in its trip. */
export function viajeDe(b: CaminosBranch, main: CaminosRun[], previews: boolean, copia?: CopiaLive, choca = false): Viaje {
  const ultima = b.runs[b.runs.length - 1];
  // Its release: its merge's run, or the first one after it (a run may take several merges).
  const tras = b.mergedAt ? main.filter((r) => r.sha === b.mergeSha || r.at >= b.mergedAt!).sort((x, y) => x.at.localeCompare(y.at)) : [];
  const release = tras.find((r) => r.release)?.release;
  const integrada = b.state === "merged", fallaMain = integrada && !release && tras.length > 0 && tras[tras.length - 1].status === "failed";
  const paso = ultima?.status === "succeeded";
  const prueba: Estado = integrada || paso ? "hecho" : corre(ultima) ? "ahora" : ultima?.status === "failed" ? "mal" : "falta";
  const conCopia: Estado = integrada ? "hecho" : !copia || !paso ? "falta" : copiaTrabaja(copia) ? "ahora" : copia.health === "Degraded" || copia.health === "Error" || copia.tests?.failed?.length ? "mal" : "hecho";
  const pasos = [
    { texto: t("Branch"), estado: "hecho" as Estado },
    { texto: t("Tests"), estado: prueba },
    ...(previews && (!integrada || copia) ? [{ texto: t("Its copy"), estado: conCopia }] : []),
    { texto: t("Merged"), estado: (integrada ? "hecho" : "falta") as Estado },
    { texto: t("Published"), estado: (release ? "hecho" : fallaMain ? "mal" : integrada && tras.some(corre) ? "ahora" : "falta") as Estado },
  ];
  const grupo: Grupo = release ? "publicada" : integrada ? (fallaMain ? "usted" : "va") : b.state === "left" ? "parada" : corre(ultima) || copiaTrabaja(copia) ? "va" : "usted";
  return { b, ultima, copia, release, choca: choca && !integrada, grupo, pasos };
}

/** The open encargo about one of the branch's runs, or made for the branch. */
const encargoDe = (b: CaminosBranch, abiertos: Encargo[], rama?: Abierta) =>
  abiertos.find((e) => (e.runId && b.runs.some((r) => r.id === e.runId)) || (rama?.encargo && e.id === rama.encargo));

/** mandos are the page's own buttons, beside its title; children, the copies, go after what waits for the person. */
export function CaminosPasos({ app, data, copias, fila, onChange, mandos, children }: { app: App; data: Caminos; copias: CopiaLive[]; fila?: Copias; onChange: () => void; mandos?: ReactNode; children?: ReactNode }) {
  const previews = !!app.spec?.previews;
  // Which ones conflict, and what was asked for each: the page works without either.
  const { data: abiertas } = usePoll(() => api.abiertas(app.name), [app.name], 60000);
  const { data: encargos, reload } = usePoll(() => api.encargos(), [app.name], 20000);
  const ramas = new Map((abiertas?.ramas ?? []).map((r) => [r.name, r]));
  const abiertos = (encargos ?? []).filter((e) => e.app === app.name && e.status !== "reviewed" && e.status !== "cancelled");
  const cambio = () => { reload(); onChange(); };
  const viajes = data.branches.filter((b) => b.runs.length > 0)
    .map((b) => viajeDe(b, data.main, previews, copias.find((c) => !c.short && c.branch === b.name), ramas.get(b.name)?.conflicts === true))
    .map((v) => ({ ...v, turno: 1 + (fila?.waiting ?? []).findIndex((e) => e.branch === v.b.name), duerme: !!fila?.live.some((c) => c.asleep && c.branch === v.b.name) }))
    .sort((a, b) => (b.b.mergedAt ?? b.ultima.at).localeCompare(a.b.mergedAt ?? a.ultima.at));
  const de = (g: Grupo) => viajes.filter((v) => v.grupo === g);
  const usted = de("usted").filter((v) => !esDependencia(v.b)), deps = de("usted").filter((v) => esDependencia(v.b));
  const lista = (l: Viaje[]) => <ul className="viajes">{l.map((v) => <Fila key={v.b.name} app={app} v={v} encargo={encargoDe(v.b, abiertos, ramas.get(v.b.name))} onChange={cambio} />)}</ul>;
  const publicadas = de("publicada"), ultima = usted.length + de("va").length === 0 ? publicadas[0] : undefined;
  return (
    <div className="caminos-pasos">
      <header className="caminos-titular">
        <div>
          <h2>{usted.length ? tn(usted.length, "{n} change waits for you", "{n} changes wait for you") : t("No change waits for you")}</h2>
          <p>{app.opensPulls ? t("The rest moves on without you. Each branch that passes its tests gets its pull request by itself.")
            : <>{t("The rest moves on without you. You open each branch's pull request.")} {mayActOnCopies(app) && <Link to={`/apps/${app.name}/settings`}>{t("Have them opened by themselves")}</Link>}</>}</p>
        </div>
        {mandos}
      </header>
      <section aria-labelledby="viajes-usted">
        <h2 id="viajes-usted">{t("For you to decide")}</h2>
        {usted.length ? lista(usted) : (
          <div className="viajes-nada">
            <span className="viaje-icono ok" aria-hidden="true"><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">{TRAZO.hecho}</svg></span>
            <div><strong>{t("You are up to date")}</strong><p>{t("When a branch passes, fails or conflicts, its card appears here with what you can do.")}</p></div>
          </div>
        )}
        {deps.length > 0 && <details className="viajes-mas" open={usted.length === 0 && deps.length < 4}><summary>{tn(deps.length, "{n} dependency update", "{n} dependency updates")}</summary>{lista(deps)}</details>}
      </section>
      {children}
      {de("va").length > 0 && (
        <section aria-labelledby="viajes-va">
          <h2 id="viajes-va">{t("On its way, by itself")}</h2>
          {lista(de("va"))}
        </section>
      )}
      {ultima && <section aria-labelledby="viajes-ultima"><h2 id="viajes-ultima">{t("The last one published")}</h2>{lista([ultima])}</section>}
      <div>
      {publicadas.length > 0 && <details className="viajes-mas"><summary>{tn(publicadas.length, "One published in the last two weeks", "{n} published in the last two weeks")}</summary>{lista(publicadas)}</details>}
      {de("parada").length > 0 && <details className="viajes-mas"><summary>{tn(de("parada").length, "One left without merging", "{n} left without merging")}</summary>{lista(de("parada"))}</details>}
      </div>
    </div>
  );
}

/** What a branch waits for, in a sentence. */
function espera(app: App, v: Viaje): string {
  const { b, ultima, copia } = v;
  if (v.release) return t("Published in release #{n}.", { n: v.release });
  if (b.state === "merged") return v.grupo === "usted" ? t("Merged, but its release failed: see why.") : t("Merged {ago}; its release is not out yet.", { ago: timeAgo(b.mergedAt) });
  if (ultima.status === "failed") return ultima.failed?.length ? t("Its tests failed at {steps}. Fix it and push again.", { steps: ultima.failed.join(", ") }) : t("Its run failed. Fix it and push again.");
  if (corre(ultima)) return t("Its tests are running.");
  if (ultima.status !== "succeeded") return t("Its run was cancelled: start it again if you still want it.");
  if (copiaTrabaja(copia)) return pasoFrase(copia!, app.defaultBranch);
  if (v.choca) return t("It passed, but another change touched the same lines. It cannot be merged until that is resolved.");
  const mal = copia?.tests?.failed?.length ?? 0;
  if (mal) return tn(mal, "It passed, but {n} of the copy's tests failed. Look at it before merging.", "It passed, but {n} of the copy's tests failed. Look at them before merging.");
  if (!b.pr && app.opensPulls) return t("It passed. Its pull request was closed or could not be opened: open it by hand if you want it back.");
  if (!b.pr) return app.spec?.previews ? t("It passed. Open its pull request to get a copy to try.") : t("It passed. Open its pull request to merge it.");
  if (v.turno) return v.turno === 1 ? t("It passed. Its copy is next in line for a place.") : t("It passed. Its copy waits for a place: number {n} in line.", { n: v.turno });
  if (v.duerme) return t("It passed. Its copy is asleep and keeps its data.");
  return copia ? t("It passed. Try its copy and, if you like it, merge it.") : t("It passed: you can merge it.");
}

/** The state of a card, in two or three words, with its color and its drawing. */
function estadoDe(v: Viaje): { texto: string; cls: string; trazo: ReactNode } {
  const { b, ultima, copia } = v;
  if (v.release) return { texto: t("Published"), cls: "ok", trazo: TRAZO.hecho };
  if (v.grupo === "va") return { texto: t("On its way"), cls: "va", trazo: TRAZO.camino };
  if (b.state === "merged") return { texto: t("Its release failed"), cls: "mal", trazo: TRAZO.falla };
  if (ultima.status === "failed") return { texto: t("It did not pass"), cls: "mal", trazo: TRAZO.falla };
  if (v.choca) return { texto: t("It conflicts"), cls: "choca", trazo: TRAZO.choca };
  if (ultima.status !== "succeeded") return { texto: t("Cancelled"), cls: "", trazo: TRAZO.camino };
  if (copia?.tests?.failed?.length) return { texto: t("Look at its copy"), cls: "choca", trazo: TRAZO.falla };
  if (copia) return { texto: t("Ready to try"), cls: "ok", trazo: TRAZO.copia };
  if (v.turno) return { texto: t("In line"), cls: "va", trazo: TRAZO.turno };
  if (v.duerme) return { texto: t("Its copy sleeps"), cls: "", trazo: TRAZO.luna };
  return { texto: b.pr ? t("Ready to merge") : t("It passed"), cls: "ok", trazo: TRAZO.hecho };
}
const TRAZO = {
  hecho: <path d="m5 13 5 5 9-11" />,
  camino: <path d="M5 12h14M13 6l6 6-6 6" />,
  falla: <><path d="M12 4 3 20h18z" /><path d="M12 10v4M12 17v.5" /></>,
  choca: <path d="M4 6c6 0 6 12 16 12M4 18c6 0 6-12 16-12" />,
  turno: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
  luna: <path d="M20 14.5A8.5 8.5 0 1 1 9.5 4 7 7 0 0 0 20 14.5z" />,
  copia: <><path d="M4 11 12 4l8 7v9H4z" /><path d="M10 20v-6h4v6" /></>,
};

type Panel = "" | "arreglar" | "choque" | "integrar";

function Fila({ app, v, encargo, onChange }: { app: App; v: Viaje; encargo?: Encargo; onChange: () => void }) {
  const { b, ultima, copia } = v;
  const [panel, setPanel] = useState<Panel>("");
  const [dicho, setDicho] = useState<{ ok: boolean; text: string }>();
  const boton = useRef<HTMLButtonElement>(null);
  const abierta = b.state !== "merged", paso = ultima.status === "succeeded", puede = mayActOnCopies(app);
  const estado = estadoDe(v), listo = copia?.url && !copiaTrabaja(copia) ? copia : undefined;
  const integra = puede && abierta && paso && !v.choca && !!b.pr && app.autoMerge && !(app.spec?.policies ?? []).length && !copiaTrabaja(copia) && !copia?.tests?.failed?.length;
  const pide = puede && abierta && !encargo && !esDependencia(b);
  const abre = (p: Panel) => setPanel(panel === p ? "" : p);
  const cierra = () => { setPanel(""); boton.current?.focus(); };
  const porProbar = abierta && paso && !copia && !!b.pr && !v.choca && !!app.spec?.previews && !esDependencia(b) && puede;
  const run = <Link className="et-boton chico" to={`/apps/${app.name}/runs/${ultima.id}`}>{ultima.status === "failed" ? t("See what failed") : t("See the run")}</Link>;
  return (
    <li className={`viaje ${v.grupo}`}>
      <span className={`viaje-icono ${estado.cls}`} aria-hidden="true"><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">{estado.trazo}</svg></span>
      <div className="viaje-que">
        <span className={`viaje-estado ${estado.cls}`}>{estado.texto}</span>
        <strong>{b.title || b.name}</strong>
        <span className="small muted">{b.title ? `${b.name} · ` : ""}{b.pr ? `#${b.pr} · ` : ""}{timeAgo(b.mergedAt ?? ultima.at)}</span>
        <p className="viaje-espera">{espera(app, v)}</p>
        {dicho && <p className={`small ${dicho.ok ? "" : "copias-mal"}`} role="status">{dicho.text}</p>}
        {encargo && abierta && <Pedido e={encargo} onChange={onChange} />}
      </div>
      <div className="viaje-botones">
        {pide && ultima.status === "failed" && <button ref={boton} type="button" className="et-boton chico principal" aria-expanded={panel === "arreglar"} onClick={() => abre("arreglar")}>{t("Ask for a fix")}</button>}
        {puede && abierta && paso && v.choca && !encargo && <button ref={boton} type="button" className="et-boton chico principal" aria-expanded={panel === "choque"} onClick={() => abre("choque")}>{t("Resolve the conflict")}</button>}
        {abierta && paso && !b.pr && <a className="et-boton chico principal" href={newPullURL(app, b.name)} target="_blank" rel="noreferrer">{t("Open the pull request")}</a>}
        {abierta && paso && listo && !v.choca && <a className="et-boton chico principal" href={listo.url} target="_blank" rel="noreferrer">{t("Try the copy")}</a>}
        {abierta && paso && listo?.pull && puede && app.spec?.tests ? <Link className="et-boton chico" to={`/apps/${app.name}/copias/${listo.pull}/explorar`}>{t("Explore it")}</Link> : null}
        {porProbar && <ProbarAhora app={app} pull={b.pr!} principal onChange={onChange} onDicho={setDicho} />}
        {integra && <button ref={boton} type="button" className={`et-boton chico${listo || porProbar ? "" : " principal"}`} aria-expanded={panel === "integrar"} onClick={() => abre("integrar")}>{t("Merge it")}</button>}
        {b.pr ? <a className={`et-boton chico${abierta && paso && !copia && !v.choca && !integra && !porProbar ? " principal" : ""}`} href={pullURL(app, b.pr)} target="_blank" rel="noreferrer">{forjaOf(app) === "gitlab" ? t("Its merge request") : t("Its pull request")}</a> : null}
        {abierta && copia?.pull ? <a className="et-boton chico" href={`#${copiaAnchor(copia.pull)}`} onClick={(e) => { e.preventDefault(); goToCopia(copiaAnchor(copia.pull!)); }}>{t("Its results")}</a> : null}
        {(!paso || !abierta) && run}
      </div>
      {v.grupo === "va" && (
        <ol className="viaje-pasos" aria-label={t("Steps of {name}", { name: b.name })}>
          {v.pasos.map((p) => (
            <li key={p.texto} className={p.estado}>
              <span aria-hidden="true">{p.estado === "hecho" ? "✓" : p.estado === "mal" ? "✕" : p.estado === "ahora" ? "…" : ""}</span>{p.texto}
              <span className="sr-only">: {p.estado === "hecho" ? t("done") : p.estado === "mal" ? t("failed") : p.estado === "ahora" ? t("now") : t("not yet")}</span>
            </li>
          ))}
        </ol>
      )}
      {panel === "arreglar" && pide && <PedirArreglo app={app} b={b} run={ultima} onNo={cierra} onListo={() => { setPanel(""); onChange(); }} />}
      {panel === "choque" && !encargo && <ResolverChoque app={app} b={b} run={ultima} onNo={cierra} onListo={() => { setPanel(""); onChange(); }} />}
      {panel === "integrar" && integra && <IntegrarRama app={app} b={b} run={ultima} onNo={cierra} onListo={() => { setPanel(""); onChange(); }} />}
    </li>
  );
}
