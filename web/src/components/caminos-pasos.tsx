// An app's branches step by step (the Caminos tab's first view): what waits for the person, what is on its way, what was
// published. Each branch is a row with the trip every change makes, one sentence with what it waits for and one button.
import { Link } from "react-router-dom";
import { timeAgo, type App, type Caminos, type CaminosBranch, type CaminosRun, type CopiaLive } from "../api";
import { forjaOf, newPullURL, pullURL } from "../forja";
import { t, tn } from "../i18n";
import { copiaTrabaja, pasoFrase } from "./copia-pasos";
import { copiaAnchor, goToCopia } from "./copias";

type Estado = "hecho" | "ahora" | "mal" | "falta";
type Grupo = "usted" | "va" | "publicada" | "parada";

export interface Viaje { b: CaminosBranch; ultima: CaminosRun; copia?: CopiaLive; release?: number; grupo: Grupo; pasos: { texto: string; estado: Estado }[] }

const corre = (r?: CaminosRun) => r?.status === "running" || r?.status === "queued";
const esDependencia = (b: CaminosBranch) => /^(renovate|dependabot)\//.test(b.name);

/** Where a branch is in its trip. */
export function viajeDe(b: CaminosBranch, main: CaminosRun[], previews: boolean, copia?: CopiaLive): Viaje {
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
  return { b, ultima, copia, release, grupo, pasos };
}

export function CaminosPasos({ app, data, copias }: { app: App; data: Caminos; copias: CopiaLive[] }) {
  const previews = !!app.spec?.previews;
  const viajes = data.branches.filter((b) => b.runs.length > 0)
    .map((b) => viajeDe(b, data.main, previews, copias.find((c) => !c.short && c.branch === b.name)))
    .sort((a, b) => (b.b.mergedAt ?? b.ultima.at).localeCompare(a.b.mergedAt ?? a.ultima.at));
  const de = (g: Grupo) => viajes.filter((v) => v.grupo === g);
  const usted = de("usted").filter((v) => !esDependencia(v.b)), deps = de("usted").filter((v) => esDependencia(v.b));
  const lista = (l: Viaje[]) => <ul className="viajes">{l.map((v) => <Fila key={v.b.name} app={app} v={v} />)}</ul>;
  return (
    <div className="caminos-pasos">
      <section aria-labelledby="viajes-usted">
        <h2 id="viajes-usted">{t("Waiting for you")} <span className="muted">· {usted.length}</span></h2>
        {usted.length ? lista(usted) : <p className="muted">{t("Nothing: no branch needs you now.")}</p>}
        {deps.length > 0 && <details className="viajes-mas"><summary>{tn(deps.length, "{n} dependency update", "{n} dependency updates")}</summary>{lista(deps)}</details>}
      </section>
      {de("va").length > 0 && (
        <section aria-labelledby="viajes-va">
          <h2 id="viajes-va">{t("On its way, by itself")} <span className="muted">· {de("va").length}</span></h2>
          {lista(de("va"))}
        </section>
      )}
      <div>
      {de("publicada").length > 0 && <details className="viajes-mas"><summary>{tn(de("publicada").length, "One published in the last two weeks", "{n} published in the last two weeks")}</summary>{lista(de("publicada"))}</details>}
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
  const mal = copia?.tests?.failed?.length ?? 0;
  if (mal) return tn(mal, "It passed, but {n} of the copy's tests failed. Look at it before merging.", "It passed, but {n} of the copy's tests failed. Look at them before merging.");
  if (!b.pr) return app.spec?.previews ? t("It passed. Open its pull request to get a copy to try.") : t("It passed. Open its pull request to merge it.");
  return copia ? t("It passed. Try its copy and, if you like it, merge it.") : t("It passed: you can merge it.");
}

function Fila({ app, v }: { app: App; v: Viaje }) {
  const { b, ultima, copia } = v;
  const abierta = b.state !== "merged", paso = ultima.status === "succeeded";
  const run = <Link className={`et-boton chico${abierta && !paso ? " principal" : ""}`} to={`/apps/${app.name}/runs/${ultima.id}`}>{ultima.status === "failed" ? t("See what failed") : t("See the run")}</Link>;
  return (
    <li className={`viaje ${v.grupo}`}>
      <div className="viaje-que">
        <strong>{b.title || b.name}</strong>
        <span className="small muted">{b.title ? `${b.name} · ` : ""}{b.pr ? `#${b.pr} · ` : ""}{timeAgo(b.mergedAt ?? ultima.at)}</span>
      </div>
      <ol className="viaje-pasos" aria-label={t("Steps of {name}", { name: b.name })}>
        {v.pasos.map((p) => (
          <li key={p.texto} className={p.estado}>
            <span aria-hidden="true">{p.estado === "hecho" ? "✓" : p.estado === "mal" ? "✕" : p.estado === "ahora" ? "…" : ""}</span>{p.texto}
            <span className="sr-only">: {p.estado === "hecho" ? t("done") : p.estado === "mal" ? t("failed") : p.estado === "ahora" ? t("now") : t("not yet")}</span>
          </li>
        ))}
      </ol>
      <p className="viaje-espera">{espera(app, v)}</p>
      <div className="viaje-botones">
        {abierta && paso && !b.pr && <a className="et-boton chico principal" href={newPullURL(app, b.name)} target="_blank" rel="noreferrer">{t("Open the pull request")}</a>}
        {abierta && paso && copia?.url && !copiaTrabaja(copia) && <a className="et-boton chico principal" href={copia.url} target="_blank" rel="noreferrer">{t("Try the copy")}</a>}
        {b.pr ? <a className={`et-boton chico${abierta && paso && !copia ? " principal" : ""}`} href={pullURL(app, b.pr)} target="_blank" rel="noreferrer">{forjaOf(app) === "gitlab" ? t("Its merge request") : t("Its pull request")}</a> : null}
        {abierta && copia?.pull ? <a className="et-boton chico" href={`#${copiaAnchor(copia.pull)}`} onClick={(e) => { e.preventDefault(); goToCopia(copiaAnchor(copia.pull!)); }}>{t("Its results")}</a> : null}
        {(!paso || !abierta) && run}
      </div>
    </li>
  );
}
