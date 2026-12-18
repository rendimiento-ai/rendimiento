import { useState } from "react";
import { api, type App, type DesvioRama, type GitOpsForma, type LugarGitOps, type SolicitudGit } from "../api";
import { t, tn } from "../i18n";
import { ErrorBox } from "./ui";

/**
 * Other forms of the configuration repository (encargo 160, GitOps 4/7): a folder per environment on one branch (the
 * recommended one), a branch per environment, or a repository per environment. The tree shows where each file goes in
 * the form chosen, which one rendimiento writes and which one Renovate touches, with the warning of each form.
 */

/** What the form of the setting needs: where production lives, and the places of the other environments. */
export interface FormaGit {
  repo: string;
  branch: string;
  folder: string;
  forma: GitOpsForma;
  lugares: Record<string, LugarGitOps>;
}

const produccion = "produccion";

/** Where the environment amb lives in f, as gitops.SitioDe says on the server. */
export function sitioGit(f: FormaGit, amb: string) {
  let repo = f.repo;
  let rama = f.branch || "main";
  const plano = f.forma !== "carpetas";
  if (plano && amb !== produccion) {
    const l = f.lugares[amb] ?? {};
    if (f.forma === "ramas") rama = amb;
    else repo = `${f.repo}-${amb}`;
    if (f.forma === "repos" && l.repo) repo = l.repo;
    if (l.rama) rama = l.rama;
  }
  const dir = f.folder ? `${f.folder}/` : "";
  return {
    repo,
    rama,
    base: dir + (plano ? "rendimiento.yaml" : "base/rendimiento.yaml"),
    version: dir + (plano ? "version.yaml" : `ambientes/${amb}/version.yaml`),
    destino: dir + (plano ? "destino.yaml" : `ambientes/${amb}/destino.yaml`),
    terceros: dir + (plano ? "terceros.yaml" : `ambientes/${amb}/terceros.yaml`),
  };
}

/** The app's environments, production last. */
export function ambientesDe(app: App): string[] {
  return [...(app.spec.environments ?? []).map((e) => e.name), produccion];
}

/** The places that have something set, tidied, as the server keeps them. */
export function lugaresLimpios(forma: GitOpsForma, lugares: Record<string, LugarGitOps>): Record<string, LugarGitOps> {
  const out: Record<string, LugarGitOps> = {};
  if (forma === "carpetas") return out;
  for (const [amb, l] of Object.entries(lugares)) {
    const repo = forma === "repos" ? (l.repo ?? "").trim().replace(/\.git$/, "") : "";
    const rama = (l.rama ?? "").trim();
    if (amb === produccion || (!repo && !rama)) continue;
    out[amb] = { ...(repo ? { repo } : {}), ...(rama ? { rama } : {}) };
  }
  return out;
}

/** The select of the form and, outside carpetas, where each environment before production lives. */
export function FormaCampos({ app, form, set, disabled }: { app: App; form: FormaGit; set: (f: Partial<FormaGit>) => void; disabled: boolean }) {
  const antes = ambientesDe(app).filter((a) => a !== produccion);
  const lugar = (amb: string, l: LugarGitOps) => set({ lugares: { ...form.lugares, [amb]: { ...form.lugares[amb], ...l } } });
  return (
    <div className="stack" style={{ gap: 8 }}>
      <label className="field" style={{ maxWidth: 420 }}><span>{t("Form of the repository")}</span>
        <select id="gitops-forma" value={form.forma} disabled={disabled} onChange={(e) => set({ forma: e.target.value as GitOpsForma })}>
          <option value="carpetas">{t("A folder per environment · recommended")}</option>
          <option value="ramas">{t("A branch per environment")}</option>
          <option value="repos">{t("A repository per environment")}</option>
        </select>
      </label>
      {form.forma !== "carpetas" && antes.length > 0 && (
        <div className="row" style={{ gap: 12, flexWrap: "wrap", alignItems: "flex-end" }}>
          {antes.map((amb) => {
            const s = sitioGit({ ...form, lugares: {} }, amb);
            return (
              <div key={amb} className="row" style={{ gap: 8, alignItems: "flex-end" }}>
                {form.forma === "repos" && (
                  <label className="field" style={{ minWidth: 220 }}><span>{t("Repository of {env}", { env: amb })}</span>
                    <input value={form.lugares[amb]?.repo ?? ""} disabled={disabled} placeholder={s.repo || t("team/configuration")} onChange={(e) => lugar(amb, { repo: e.target.value })} />
                  </label>
                )}
                <label className="field" style={{ width: 160 }}><span>{t("Branch of {env}", { env: amb })}</span>
                  <input value={form.lugares[amb]?.rama ?? ""} disabled={disabled} placeholder={s.rama} onChange={(e) => lugar(amb, { rama: e.target.value })} />
                </label>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

/** The files of each place in the form chosen, and the warning of that form. */
export function ArbolGit({ app, form }: { app: App; form: FormaGit }) {
  const ambs = ambientesDe(app);
  // One group per branch of a repository: carpetas has one, the other forms one per environment.
  const grupos: { repo: string; rama: string; archivos: { ruta: string; nota: string }[] }[] = [];
  for (const amb of ambs) {
    const s = sitioGit(form, amb);
    let g = grupos.find((x) => x.repo.toLowerCase() === s.repo.toLowerCase() && x.rama === s.rama);
    if (!g) {
      g = { repo: s.repo, rama: s.rama, archivos: [] };
      grupos.push(g);
    }
    if (!g.archivos.some((a) => a.ruta === s.base)) g.archivos.push({ ruta: s.base, nota: t("the app and its settings") });
    g.archivos.push({ ruta: s.version, nota: t("which version runs in {env} · rendimiento writes it", { env: amb }) });
    g.archivos.push({ ruta: s.destino, nota: t("where {env} runs", { env: amb }) });
    // Its third-party images (encargo 161): Renovate changes only the first environment's; the rest get them by promotion.
    g.archivos.push({
      ruta: s.terceros,
      nota: amb === ambs[0]
        ? t("third-party images in {env} · Renovate updates them here", { env: amb })
        : t("third-party images in {env} · they arrive by promotion", { env: amb }),
    });
  }
  const aviso: Record<GitOpsForma, { cls: string; texto: string }> = {
    carpetas: { cls: "ok", texto: t("Recommended: everything that runs is seen on one branch, and promoting is copying one file with a pull request. It is what Flux and Argo CD recommend.") },
    ramas: { cls: "warn", texto: t("Careful: merging one environment's branch into the next one's also takes along every line they differ in, not only version.yaml. rendimiento shows those lines before you merge.") },
    repos: { cls: "info", texto: t("Good for keeping production to a few people: promoting opens the pull request in the next environment's repository.") },
  };
  return (
    <div className="stack" style={{ gap: 6 }}>
      <ul className="tree">
        {grupos.map((g) => (
          <li key={`${g.repo}|${g.rama}`}>
            <code>{g.repo || t("team/configuration")}</code> · <code>{g.rama}</code>
            <ul className="tree">
              {g.archivos.map((a) => (
                <li key={a.ruta + a.nota}><code>{a.ruta}</code> <span className="small muted">{a.nota}</span></li>
              ))}
            </ul>
          </li>
        ))}
      </ul>
      <div className={`alert ${aviso[form.forma].cls}`}>{aviso[form.forma].texto}</div>
    </div>
  );
}

/** The pull requests a change of form opened, or why one could not be. */
export function SolicitudesGit({ solicitudes }: { solicitudes?: SolicitudGit[] }) {
  if (!solicitudes?.length) return null;
  return (
    <div className="stack" style={{ gap: 4 }}>
      <span className="small">{t("The files in the new form wait in these pull requests; nothing was removed from where they were:")}</span>
      <ul className="small" style={{ margin: 0 }}>
        {solicitudes.map((s) => (
          <li key={`${s.repo}|${s.base}`}>
            <code>{s.repo}</code> · <code>{s.base}</code>:{" "}
            {s.url ? <a href={s.url} target="_blank" rel="noreferrer">{t("pull request #{n}", { n: s.numero ?? "" })}</a> : <span className="muted">{s.error}</span>}
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * In Git manda, promoting is a pull request in the app's form; in ramas, what merging each branch into the next one's
 * takes along is shown first.
 */
export function PromoverGit({ app, forma, manda, writer }: { app: App; forma: GitOpsForma; manda: boolean; writer: boolean }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [abiertas, setAbiertas] = useState<Record<string, SolicitudGit>>({});
  const [desvio, setDesvio] = useState<DesvioRama[]>();
  const ambs = ambientesDe(app);
  if (ambs.length < 2 || (!manda && forma !== "ramas")) return null;
  const run = <T,>(p: Promise<T>, then: (v: T) => void) => {
    setBusy(true);
    setErr(undefined);
    p.then((v) => { then(v); setBusy(false); }, (e) => { setErr(e); setBusy(false); });
  };
  return (
    <div className="stack" style={{ gap: 6 }}>
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        {forma === "ramas" && <button disabled={busy} onClick={() => run(api.desvioRamas(app.name), setDesvio)}>{t("See what merging takes along")}</button>}
        {manda && writer && ambs.slice(1).map((amb) => (
          <button key={amb} disabled={busy} onClick={() => run(api.promoverEnGit(app.name, amb), (s) => setAbiertas({ ...abiertas, [amb]: s }))}>
            {t("Promote to {env} by pull request", { env: amb })}
          </button>
        ))}
      </div>
      {Object.entries(abiertas).map(([amb, s]) => (
        <span key={amb} className="small">
          {t("Merging it promotes {env}:", { env: amb })} <a href={s.url} target="_blank" rel="noreferrer">{t("pull request #{n}", { n: s.numero ?? "" })}</a>
        </span>
      ))}
      {desvio && desvio.length === 0 && <span className="small muted">{t("The branches do not exist yet, so there is nothing to compare.")}</span>}
      {desvio?.map((d) => (
        <div key={`${d.de}|${d.a}`} className="stack" style={{ gap: 4 }}>
          <span className={`small ${d.lineas > 0 ? "" : "muted"}`}>
            {d.lineas > 0
              ? tn(d.lineas, "Merging {de} into {a} also takes along {n} line besides version.yaml:", "Merging {de} into {a} also takes along {n} lines besides version.yaml:", { de: d.ramaDe, a: d.ramaA })
              : t("{de} and {a} differ only in version.yaml: merging takes along nothing else.", { de: d.ramaDe, a: d.ramaA })}
          </span>
          {d.archivos.map((f) => (
            <div key={f.archivo} className="stack" style={{ gap: 2 }}>
              <span className="small">
                <code>{f.archivo}</code>
                {f.solo === "de" && <> · {t("only in {rama}", { rama: d.ramaDe })}</>}
                {f.solo === "a" && <> · {t("only in {rama}", { rama: d.ramaA })}</>}
              </span>
              <pre className="small" style={{ margin: 0 }}>
                {f.lineas.map((l) => `${l.tipo} ${l.texto}`).join("\n")}
                {f.total > f.lineas.length ? `\n${t("…and {n} more", { n: f.total - f.lineas.length })}` : ""}
              </pre>
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}
