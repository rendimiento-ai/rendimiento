// Probada corriendo (Renovate 3, encargo 142): a dependency update is tested running on a short copy of itself before
// it is merged. A band of four boxes, in the order they happen: built and tested; a copy the same as production
// (observe, variables, a database of its own); it came up, was ready and passed a release's checks; the tests after
// a deploy. On the run's page, with what the copy's pods showed when it failed, and on each report of Up to date.
import type { DryCopy, Run } from "../api";
import { t } from "../i18n";
import { EvidenciaVista } from "./evidencia";

/** How a box went: passed, failed, only warned, still going, or did not happen. */
type Estado = "ok" | "falla" | "aviso" | "espera" | "no";

interface Casilla {
  id: string;
  que: string;
  detalle: string;
  estado: Estado;
}

const marca: Record<Estado, string> = { ok: "✓", falla: "✕", aviso: "!", espera: "…", no: "–" };

/** The four boxes of a run's band. */
export function casillas(run: Run): Casilla[] {
  const c: DryCopy | undefined = run.dry?.copy;
  const andando = run.status === "running" || run.status === "queued";
  const hecha = c?.kind === "short" || c?.kind === "pull";
  const construida: Estado = run.status === "succeeded" ? "ok" : run.status === "failed" ? "falla" : andando ? "espera" : "no";

  const igual: Estado = hecha ? "ok" : c?.failed ? "falla" : andando ? "espera" : "no";

  let arranco: Estado = "no";
  if (c?.started === "failed" || c?.health === "failed") arranco = "falla";
  else if (c?.started === "ok" && (c.health === "ok" || !andando)) arranco = "ok";
  else if (hecha && andando) arranco = "espera";

  let despues: Estado = "no";
  if (arranco === "ok") {
    const tareas = c?.tasks ?? [];
    const avisan = new Set(c?.advisory ?? []);
    const mal = (x: { status: string }) => x.status === "failed" || x.status === "skipped";
    if (tareas.some((x) => mal(x) && !avisan.has(x.name))) despues = "falla";
    else if (tareas.some((x) => x.status === "running") || (andando && tareas.length === 0)) despues = "espera";
    else if (tareas.some((x) => mal(x))) despues = "aviso";
    else despues = "ok";
  } else if (arranco === "espera") {
    despues = "espera";
  }

  const tareas = c?.tasks?.length ?? 0;
  return [
    { id: "construida", que: t("Built and tested"), detalle: t("the run's steps"), estado: construida },
    { id: "igual", que: t("Same as production"), detalle: t("observe, variables, a database of its own"), estado: igual },
    { id: "arranco", que: t("Came up and ready"), detalle: t("and passed a release's checks"), estado: arranco },
    {
      id: "despues", que: t("After-deploy tests"),
      detalle: despues === "ok" && tareas === 0 ? t("the app declares none") : despues === "aviso" ? t("one failed: it only warns") : t("against the copy"),
      estado: despues,
    },
  ];
}

/** The band alone (compacta: without its heading, for a report of Up to date). */
export function FranjaProbada({ run, compacta = false }: { run: Run; compacta?: boolean }) {
  const lista = casillas(run);
  return (
    <ol className={`probada-franja${compacta ? " compacta" : ""}`} aria-label={t("Tested running")}>
      {lista.map((x) => (
        <li key={x.id} className={`probada-casilla ${x.estado}`} id={compacta ? undefined : `probada-${x.id}`}>
          <span className="probada-marca" aria-hidden="true">{marca[x.estado]}</span>
          <span className="probada-que">
            <strong>{x.que}</strong>
            {!compacta && <span className="small muted">{x.detalle}</span>}
          </span>
          <span className="sr-only">{t(estadoName[x.estado])}</span>
        </li>
      ))}
    </ol>
  );
}

const estadoName: Record<Estado, string> = { ok: "passed", falla: "failed", aviso: "warned", espera: "in progress", no: "did not run" };

/** On a dependency update's run: the band, what it means, and what the copy's pods showed when it failed. */
export function ProbadaCorriendo({ run }: { run: Run }) {
  const c = run.dry?.copy;
  if (!c?.deps) return null;
  const fallo = !!c.failed;
  return (
    <section className={`probada${fallo ? " bad" : ""}`} id="probada-corriendo" aria-labelledby="probada-titulo">
      <h2 id="probada-titulo">{t("Tested running")}</h2>
      <p className="small">
        {t("This branch updates dependencies: before it is merged, rendimiento runs it on a short copy of itself, as production would run it, and deletes the copy when it ends.")}{" "}
        {fallo
          ? t("It did not pass: rendimiento does not merge it by itself, and Renovate's automerge waits. A person can still merge it.")
          : c.started === "ok" ? t("Checks without dryRun only warn here: the copy's database starts empty.") : null}
      </p>
      <FranjaProbada run={run} />
      {c.evidence && (
        <details className="probada-evidencia" open={c.started === "failed"}>
          <summary>{t("What the copy's pods showed")}</summary>
          <EvidenciaVista ev={c.evidence} copia />
        </details>
      )}
    </section>
  );
}
