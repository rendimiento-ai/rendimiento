import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, catalogApi, EXAMPLE_URL, forjasApi, secretNames, session, timeAgo, type BitbucketConnection, type CatalogEntry, type ForgejoConnection, type Forja, type GitLabConnection, type Installation, type Need, type Proposal, type Repo, type Run, type Service, type Size } from "../api";
import { forjaName, forjaSello, pullLabel } from "../forja";
import { ErrorBox, RunBadge, usePoll } from "../components/ui";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "../components/conexion-aviso";
import { iconos } from "../cotija/Arte";
import { Encabezado24 } from "../cotija/Metricas24";
import { Semillero } from "../cotija/Semillero24";
import "../cotija/nueva24.css";

const langBadge: Record<string, string> = { go: "Go", node: "JS", python: "Py", java: "Jv", static: "</>", docker: "🐳" };
// Labels are translated where shown.
const sizes: { value: Size; label: string }[] = [
  { value: "small", label: "Small — 256 MB, ½ CPU" },
  { value: "medium", label: "Medium — 512 MB, 1 CPU" },
  { value: "large", label: "Large — 1 GB, 2 CPU" },
];

type Result = Awaited<ReturnType<typeof api.createApp>>;

/** A repository the wizard offers, from GitHub, a GitLab, a Bitbucket workspace or a Forgejo: what picking it needs. */
interface Cand {
  key: string;
  forja: Forja;
  installation: number;
  fullName: string;
  name: string;
  defaultBranch: string;
  private: boolean;
  pushedAt: string;
  /** A GitLab's or a Forgejo's address (or bitbucket.org), shown beside the project. */
  host?: string;
}

/** The forja tabs over the list: all of them, or one. */
type Pestana = "all" | Forja;

type Paso = 1 | 2 | 3 | 4;

/** The server's rule for an app's name (api.dnsLabelRe). */
const NOMBRE = /^[a-z]([-a-z0-9]{0,61}[a-z0-9])?$/;

const trazo = { xmlns: "http://www.w3.org/2000/svg", viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 2, strokeLinecap: "round", strokeLinejoin: "round", "aria-hidden": true } as const;
/** Lucide's chevron, arrow, pencil, play and turn. */
const flechita = <svg {...trazo}><path d="m9 18 6-6-6-6" /></svg>;
const flecha = <svg {...trazo}><path d="M5 12h14m-7-7 7 7-7 7" /></svg>;
const lapiz = <svg {...trazo}><path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497zM15 5l4 4" /></svg>;
const triangulo = <svg {...trazo}><path d="M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z" /></svg>;
const vuelta = <svg {...trazo}><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8M3 3v5h5" /></svg>;

/**
 * The "New app" page, in four steps: the repository (Code), how it runs (Adjustments), what will be created (Final
 * check) and its first run. The step follows from what there is (a proposal, an app made); going back keeps what was
 * typed, until the app exists.
 */
export function NewApp() {
  const conexion = useConexion();
  const [vista, setVista] = useState<1 | 2 | 3>(1);
  const [installs, setInstalls] = useState<{ installations: Installation[]; connectable: Installation[]; installURL: string; github?: boolean }>();
  const [inst, setInst] = useState<number>();
  const [repos, setRepos] = useState<Repo[]>();
  // The GitLabs connected (and authorized) on the Environment page, and their projects.
  const [gitlabs, setGitlabs] = useState<GitLabConnection[]>([]);
  const [projects, setProjects] = useState<Cand[]>([]);
  // The Bitbucket workspaces connected (and authorized), and their repositories.
  const [workspaces, setWorkspaces] = useState<BitbucketConnection[]>([]);
  const [bbRepos, setBbRepos] = useState<Cand[]>([]);
  // The Forgejos (or Giteas) connected (and authorized), and their repositories.
  const [forgejos, setForgejos] = useState<ForgejoConnection[]>([]);
  const [fjRepos, setFjRepos] = useState<Cand[]>([]);
  const [pestana, setPestana] = useState<Pestana>("all");
  const [filter, setFilter] = useState("");
  const [repo, setRepo] = useState<Cand>();
  const [proposal, setProposal] = useState<Proposal>();
  const [zones, setZones] = useState<string[]>([]);
  const [services, setServices] = useState<Service[]>([]);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [result, setResult] = useState<Result>();
  const [adopt, setAdopt] = useState(false);
  // With Railpack, generated Dockerfiles are optional: keeping one ("eject")
  // gives full control over the image, at the cost of maintaining it.
  const [keepDockerfiles, setKeepDockerfiles] = useState(false);

  // Each reading of a repository draws its form anew; going from step to step keeps it.
  const [lectura, setLectura] = useState(0);
  const step: Paso = result ? 4 : proposal ? vista : 1;
  const titulo = useRef<HTMLHeadingElement>(null);
  const antes = useRef<Paso>(step);
  useEffect(() => {
    if (antes.current !== step) titulo.current?.focus();
    antes.current = step;
  }, [step]);
  const ir = (n: 1 | 2 | 3) => { setError(undefined); setVista(n); };

  const loadInstalls = () => api.installations().then((r) => {
    setInstalls(r);
    if (r.installations.length > 0) setInst((i) => i ?? r.installations[0].id);
  }, setError);
  useEffect(() => {
    loadInstalls();
    api.zones().then(setZones, () => setZones([]));
    // Only the platform's organization uses its GitLabs: elsewhere this answers 403, and there is no GitLab tab.
    forjasApi.list().then((f) => {
      setGitlabs(f.gitlab.filter((g) => g.authorized));
      setWorkspaces((f.bitbucket ?? []).filter((b) => b.authorized));
      setForgejos((f.forgejo ?? []).filter((x) => x.authorized));
    }, () => { setGitlabs([]); setWorkspaces([]); setForgejos([]); });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // An administrator of an organization other than the platform's connects
  // the GitHub App installed on their own GitHub account (the server checks
  // it is theirs).
  const connect = async (i: Installation) => {
    setBusy(true);
    setError(undefined);
    try {
      await api.connectInstallation(i.id);
      setInst(i.id);
      await loadInstalls();
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    if (!inst) return;
    setRepos(undefined);
    api.repos(inst).then(setRepos, setError);
  }, [inst]);
  useEffect(() => {
    if (gitlabs.length === 0) return;
    Promise.all(gitlabs.map((g) => forjasApi.projects(g.id).then(
      (list) => list.map((p): Cand => ({ key: `gitlab-${g.id}-${p.id}`, forja: "gitlab", installation: g.id, fullName: p.repo, name: p.path.split("/").pop() ?? p.path,
        defaultBranch: p.defaultBranch || "main", private: p.private, pushedAt: p.lastActivityAt, host: g.host })),
      (e) => { setError(e); return [] as Cand[]; },
    ))).then((all) => setProjects(all.flat()));
  }, [gitlabs]);
  useEffect(() => {
    if (workspaces.length === 0) return;
    Promise.all(workspaces.map((b) => forjasApi.bitbucketRepos(b.id).then(
      (list) => list.map((r): Cand => ({ key: `bitbucket-${b.id}-${r.slug}`, forja: "bitbucket", installation: b.id, fullName: r.repo, name: r.slug,
        defaultBranch: r.defaultBranch || "main", private: r.private, pushedAt: r.updatedOn, host: "bitbucket.org" })),
      (e) => { setError(e); return [] as Cand[]; },
    ))).then((all) => setBbRepos(all.flat()));
  }, [workspaces]);
  useEffect(() => {
    if (forgejos.length === 0) return;
    Promise.all(forgejos.map((f) => forjasApi.forgejoRepos(f.id).then(
      (list) => list.map((r): Cand => ({ key: `forgejo-${f.id}-${r.id}`, forja: "forgejo", installation: f.id, fullName: r.repo, name: r.fullName.split("/").pop() ?? r.fullName,
        defaultBranch: r.defaultBranch || "main", private: r.private, pushedAt: r.updatedAt, host: f.host })),
      (e) => { setError(e); return [] as Cand[]; },
    ))).then((all) => setFjRepos(all.flat()));
  }, [forgejos]);

  const pick = async (r: Cand) => {
    setRepo(r);
    setBusy(true);
    setError(undefined);
    try {
      const p = await api.propose(r.installation, r.fullName, r.defaultBranch, r.forja);
      setProposal(p);
      setServices(p.spec.services ?? []); // a library has none
      setName(p.suggestedName ?? r.name.toLowerCase().replace(/[^a-z0-9-]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40));
      setAdopt(false);
      setKeepDockerfiles(!p.railpack);
      setLectura((n) => n + 1);
      setVista(2);
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  const deploy = async () => {
    setBusy(true);
    setError(undefined);
    try {
      const res = await api.createApp({
        forja: repo!.forja,
        installation: repo!.installation,
        repo: repo!.fullName,
        defaultBranch: repo!.defaultBranch,
        name,
        spec: { ...proposal!.spec, services },
        files: keepDockerfiles ? proposal!.files : {},
        existing: proposal!.existing,
        adopt,
      });
      setResult(res);
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  // Re-check for an existing deployment whenever the app name changes, so a
  // repo can be migrated from a namespace with a different name (personal → blog).
  useEffect(() => {
    if (!session.cluster || session.appPrefix || step === 1 || step === 4 || !proposal || adopt || !NOMBRE.test(name)) return;
    let vale = true;
    const timer = setTimeout(() => {
      api.migration(name).then(
        (r) => { if (vale) setProposal((p) => (p ? { ...p, migration: r.migration ?? undefined } : p)); },
        () => {},
      );
    }, 400);
    return () => { vale = false; clearTimeout(timer); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [name, step, adopt, lectura]);

  const cands = useMemo<Cand[]>(() => [
    ...(repos ?? []).map((r): Cand => ({ key: `github-${r.id}`, forja: "github", installation: inst ?? 0, fullName: r.full_name, name: r.name,
      defaultBranch: r.default_branch, private: r.private, pushedAt: r.pushed_at })),
    ...projects,
    ...bbRepos,
    ...fjRepos,
  ], [repos, projects, bbRepos, fjRepos, inst]);
  const shown = useMemo(
    () => cands.filter((r) => (pestana === "all" || r.forja === pestana) && r.fullName.toLowerCase().includes(filter.toLowerCase())),
    [cands, pestana, filter],
  );
  // With another forja than GitHub connected, the list has tabs and each repository its forja's seal.
  const otras: Forja[] = [...(gitlabs.length > 0 ? ["gitlab" as const] : []), ...(workspaces.length > 0 ? ["bitbucket" as const] : []),
    ...(forgejos.length > 0 ? ["forgejo" as const] : [])];
  const conOtras = otras.length > 0;
  // No GitHub App here: the code lives on the other forjas, and nothing asks for GitHub.
  const sinGitHub = installs?.github === false;

  const otra = () => { setResult(undefined); setProposal(undefined); setRepo(undefined); setError(undefined); setVista(1); };
  const nombreBien = NOMBRE.test(name);
  const completo = session.appPrefix && !name.startsWith(session.appPrefix) ? session.appPrefix + name : name;
  const migra = proposal?.migration && !proposal.migration.managed ? proposal.migration : undefined;
  // A library has neither services nor jobs: its steps run, and nothing is deployed.
  const despliega = services.length > 0 || (proposal?.spec.jobs ?? []).length > 0;
  const archivos = keepDockerfiles ? Object.entries(proposal?.files ?? {}) : [];
  const pasos = [t("Code"), t("Adjustments"), t("Final check"), t("First run")];
  const cabeza = (texto: string) => (
    <>
      <small>{t("Step {n} of {total}", { n: step, total: 4 })}</small>
      <h2 ref={titulo} tabIndex={-1}>{texto}</h2>
    </>
  );

  return (
    <>
      <Encabezado24 motivo="girasoles" icon={iconos.sprout} trail={<>{t("Apps")} · {t("New app")}</>} title={t("New app")} flags={3}>
        <p>{t("Choose the code and check how it would run before creating your app.")}</p>
      </Encabezado24>

      <div className="nueva24">
        <ol className="camino4" aria-label={t("Steps to create the app")}>
          {pasos.map((p, i) => {
            const n = (i + 1) as Paso;
            // Back to any step, and forward to the form already filled in; the rest, with each step's own button.
            const abre = !result && !busy && (n < step || (n === 2 && step === 1 && !!proposal));
            return (
              <li key={p} className={n <= step ? "va" : undefined} aria-current={n === step ? "step" : undefined}>
                {abre ? <button type="button" onClick={() => ir(n as 1 | 2)}><span>{n}</span>{p}</button> : <><span>{n}</span>{p}</>}
              </li>
            );
          })}
        </ol>

        <div className="dos-nueva24">
          <section className="panel24 paso24" data-paso={step}>
            {step === 1 && (
              <>
                {cabeza(t("Where does your code live?"))}
                <div role="alert"><ErrorBox error={error} /></div>
                {installs && installs.connectable.map((i) => (
                  <div key={i.id} className="alert info conectar-github">
                    {t("The GitHub App is installed on your GitHub account {login}. Connect it to this organization to create apps from its repositories.", { login: i.account.login })}{" "}
                    <button type="button" className="primary" disabled={busy} onClick={() => connect(i)}>{t("Connect {login}", { login: i.account.login })}</button>
                  </div>
                ))}
                {sinGitHub && !conOtras && (
                  <div className="alert info">
                    {t("No forja is connected yet.")}{" "}
                    <a href="/environment?parte=conexiones#forjas">{t("Connect GitHub, GitLab or Bitbucket in Environment")}</a>{t(", then reload this page.")}
                  </div>
                )}
                {installs && !sinGitHub && installs.installations.length === 0 && installs.connectable.length === 0 && !session.appPrefix && (
                  <div className="alert info">
                    {t("The GitHub App is not installed on any account yet.")}{" "}
                    <a href={installs.installURL} target="_blank" rel="noreferrer">{t("Install it on your repos")}</a>{t(", then reload this page.")}
                  </div>
                )}
                {installs && !sinGitHub && installs.installations.length === 0 && installs.connectable.length === 0 && session.appPrefix && (
                  <div className="alert info sin-github">
                    {t("This organization has no GitHub account to create apps from yet.")}{" "}
                    <a href={installs.installURL} target="_blank" rel="noreferrer">{t("Install the GitHub App on your own GitHub account")}</a>
                    {t(", then reload this page and connect it here. For the repositories of a GitHub organization, ask the platform's operators to give its account to this organization.")}
                  </div>
                )}
                <div className="filtros-nueva24">
                  {otras.length + (sinGitHub ? 0 : 1) > 1 && (
                    <div className="choose24 forja-pestanas" role="group" aria-label={t("Where the code lives")}>
                      {(["all", ...(sinGitHub ? [] : ["github"]), ...otras] as Pestana[]).map((p) => (
                        <button key={p} type="button" aria-pressed={pestana === p} onClick={() => setPestana(p)}>
                          {p === "all" ? t("Every forja") : forjaName(p)}
                        </button>
                      ))}
                    </div>
                  )}
                  {installs && installs.installations.length > 1 && (pestana === "all" || pestana === "github") && (
                    <select aria-label={t("GitHub account")} value={inst} onChange={(e) => setInst(Number(e.target.value))}>
                      {installs.installations.map((i) => <option key={i.id} value={i.id}>{i.account.login}</option>)}
                    </select>
                  )}
                  {installs && (installs.installations.length > 0 || conOtras) && (
                    <input type="search" value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t("Filter repositories")} aria-label={t("Filter repositories")} />
                  )}
                </div>
                {/* The repositories on their way: rows the height of the real ones. */}
                {(!installs || (!!inst && !repos)) && !error && (
                  <Esqueleto className="stack">{[78, 64, 84, 58].map((w) => <Hueso key={w} h={60} r={10} w={`${w + 12}%`} />)}</Esqueleto>
                )}
                <ul className="repos24">
                  {shown.map((r) => {
                    const elegido = !!proposal && repo?.key === r.key;
                    const leyendo = busy && repo?.key === r.key;
                    return (
                      <li key={r.key}>
                        <button type="button" className="repo24" aria-current={elegido || undefined} disabled={busy} onClick={() => (elegido ? ir(2) : pick(r))}>
                          <span className={`mark24 ${r.forja}`} aria-hidden="true">{conOtras ? forjaSello(r.forja) : iconos.sprout}</span>
                          <span className="repo24-texto">
                            <b>{r.forja !== "github" ? r.fullName.slice((r.host ?? "").length + 1) : r.name}</b>
                            <small>{leyendo ? t("Inspecting…")
                              : [elegido && t("chosen: what you typed is kept"), forjaName(r.forja), r.host, r.defaultBranch, r.private && t("private"), t("pushed {when}", { when: timeAgo(r.pushedAt) })].filter(Boolean).join(" · ")}</small>
                          </span>
                          {flechita}
                        </button>
                      </li>
                    );
                  })}
                </ul>
                {cands.length > 0 && shown.length === 0 && <p className="nota-nueva24">{t("No repository has that name.")}</p>}
                {installs && !sinGitHub && (
                  <p className="nota-nueva24">{t("Missing a repo?")} <a href={installs.installURL} target="_blank" rel="noreferrer">{t("Give the GitHub App access to it")}</a>.</p>
                )}
              </>
            )}

            {/* Hidden, not removed, on the other steps: what was typed and unfolded stays. */}
            {proposal && step < 4 && (
              <form key={lectura} className="campos24" hidden={step !== 2} noValidate onSubmit={(e) => { e.preventDefault(); if (nombreBien) ir(3); }}>
                {step === 2 && cabeza(t("How does your app start?"))}
                {step === 2 && <div role="alert"><ErrorBox error={error} /></div>}
                {proposal.existing && <div className="alert info">{t("This repo already has a")} <code>rendimiento.yaml</code>{t(", so its settings are used as-is.")}</div>}

                <label className="field">
                  <span>{t("App name")}</span>
                  <input value={name} disabled={adopt} autoCapitalize="none" spellCheck={false} aria-invalid={!nombreBien} aria-describedby="nombre-ayuda" onChange={(e) => setName(e.target.value)} />
                  <small id="nombre-ayuda" className={nombreBien ? undefined : "mal"}>
                    {nombreBien ? t("Lowercase letters, numbers and hyphens. It is also its namespace in the cluster.")
                      : t("Write a name with lowercase letters, numbers and hyphens: it starts with a letter and does not end with a hyphen.")}
                    {name && completo !== name && <> {t("In this organization it will be called {name}", { name: completo })}.</>}
                  </small>
                </label>

                {migra && (
                  <div className={`migra24 ${adopt ? "ok" : "warn"}`}>
                    <strong>{t("This app is already running in namespace")} <code>{migra.namespace}</code></strong>
                    <ul>
                      {migra.deployments?.map((d) => <li key={d}>{t("deployment {name}", { name: d })}</li>)}
                      {migra.hosts?.map((h) => <li key={h}>{t("serving {url}", { url: `https://${h}` })}</li>)}
                      {migra.secrets && migra.secrets.length > 0 && <li>{t("secrets kept as they are: {list}", { list: migra.secrets.join(", ") })}</li>}
                      {migra.argocd && <li>{t("tracked by ArgoCD application")} <code>{migra.argocd}</code></li>}
                    </ul>
                    <label className="opcion24">
                      <input type="checkbox" checked={adopt} onChange={(e) => { setAdopt(e.target.checked); if (e.target.checked) setName(migra.namespace); }} />
                      <span><strong>{t("Migrate it to rendimiento.")}</strong> {t("New pods start next to the old ones; traffic switches only when they are ready, then the old deployment is removed.")}</span>
                    </label>
                    {adopt && migra.argocd && (
                      <div className="alert">
                        {t("Detach it from ArgoCD first, without deleting anything, or the two will fight:")}
                        <pre className="file">kubectl delete application {migra.argocd} -n argocd --cascade=orphan</pre>
                        {t("Also disable its Jenkins job, and remove its")} <code>argocd/</code> {t("folder from the repo only after detaching.")}
                      </div>
                    )}
                    {!adopt && <small>{t("Or choose a different app name above to deploy a separate copy.")}</small>}
                  </div>
                )}

                {!despliega && <p>{t("It has no services: rendimiento runs its tasks on every push and deploys nothing.")}</p>}
                {services.map((s, i) => {
                  const forma = (
                    <ServiceForm service={s} zones={zones} disabled={proposal.existing} onChange={(ns) => setServices(services.map((x, j) => (j === i ? ns : x)))} />
                  );
                  // One service is the app itself; of several, each has its own fold.
                  return services.length === 1 ? <div key={i}>{forma}</div> : (
                    <details key={i} className="servicio24" open={i === 0}>
                      <summary>{t("Service: {name}", { name: s.name })} <small>{[s.path === "." ? t("repo root") : s.path, s.language].filter(Boolean).join(" · ")}</small></summary>
                      {forma}
                    </details>
                  );
                })}

                {Object.keys(proposal.files).length > 0 && proposal.railpack && (
                  <details>
                    <summary>{t("How to build")} <small>{keepDockerfiles ? t("Add a Dockerfile to the repo") : t("From source, no Dockerfile")}</small></summary>
                    <label className="opcion24">
                      <input type="radio" name="construir" checked={!keepDockerfiles} onChange={() => setKeepDockerfiles(false)} />
                      <span><strong>{t("From source, no Dockerfile")}</strong> ({t("recommended")})
                        <small>{t("Railpack detects the language, installs dependencies and sets the start command on every build. Nothing to maintain in your repo; override the start command with")} <code>build.start</code> {t("if needed.")}</small></span>
                    </label>
                    <label className="opcion24">
                      <input type="radio" name="construir" checked={keepDockerfiles} onChange={() => setKeepDockerfiles(true)} />
                      <span><strong>{t("Add a Dockerfile to the repo")}</strong>
                        <small>{t("Full control over the image (system packages, multi-stage builds). You maintain it from then on. You can switch any time: a service with a Dockerfile uses it, one without is built from source.")}</small></span>
                    </label>
                  </details>
                )}

                <div className="botones24">
                  <button type="button" disabled={busy} onClick={() => ir(1)}>{t("Back")}</button>
                  <button type="submit" className="primary" disabled={busy || !nombreBien}>{t("Review the settings")} {flecha}</button>
                </div>
              </form>
            )}

            {step === 3 && proposal && repo && (
              <>
                {cabeza(t("This is what will be created"))}
                <p>
                  <b>{completo}</b> · {t("from {repo}, on branch {branch}.", { repo: repo.fullName, branch: repo.defaultBranch })}{" "}
                  {migra && adopt && t("It takes over what already runs in {namespace}.", { namespace: migra.namespace })}
                </p>
                {migra && !adopt && <div className="alert">{t("This app is already running in namespace")} <code>{migra.namespace}</code>. {t("Press Edit to migrate it, or to choose another name.")}</div>}
                {services.map((s) => <Resumen key={s.name} service={s} solo={services.length === 1} />)}
                <Ademas proposal={proposal} />
                <p>
                  {proposal.existing && !despliega ? t("Nothing changes in the repository: its first run starts right away.")
                    : proposal.existing ? t("Nothing changes in the repository: its first build starts right away, and it is deployed when it passes.")
                    : repo.forja === "gitlab" ? t("rendimiento opens a merge request that adds its rendimiento.yaml and runs it. Nothing is deployed until you merge it.")
                    : t("rendimiento opens a pull request that adds its rendimiento.yaml and runs it. Nothing is deployed until you merge it.")}
                </p>
                {archivos.length > 0 && (
                  <details>
                    <summary>{t("Files added to your repo")} <small>{repo.forja === "gitlab" ? t("in the merge request, along with rendimiento.yaml") : t("in the pull request, along with rendimiento.yaml")}</small></summary>
                    {archivos.map(([path, content]) => (
                      <div key={path}>
                        <p className="mono">{path}</p>
                        <pre className="file">{content}</pre>
                      </div>
                    ))}
                  </details>
                )}
                <NotaForja forja={repo.forja} />
                <div role="alert"><ErrorBox error={error} /></div>
                <div className="botones24">
                  <button type="button" disabled={busy} onClick={() => ir(2)}>{t("Edit")} {lapiz}</button>
                  <button type="button" className="primary" {...apagado(conexion, busy || !nombreBien)} onClick={deploy}>
                    {busy ? t("Working…") : adopt ? t("Migrate & deploy") : proposal.existing ? t("Deploy") : repo.forja === "gitlab" ? t("Open the merge request & deploy") : t("Open PR & deploy")} {triangulo}
                  </button>
                </div>
              </>
            )}

            {step === 4 && result && (
              <>
                {cabeza(t("{name} is set up", { name: result.app.name }))}
                <PrimeraEjecucion result={result} />
                {result.pr ? (
                  <p>{t("We opened")} <a href={result.pr.html_url} target="_blank" rel="noreferrer">{pullLabel(result.app, result.pr.number)}</a> {t("with the build config. Its build runs right away;")} <strong>{t("merge it to deploy")}</strong>.</p>
                ) : (
                  <p>{despliega ? t("The first build started on {branch}; when it passes, it is deployed.", { branch: result.app.defaultBranch }) : t("Its steps run on {branch}, and on every push.", { branch: result.app.defaultBranch })}</p>
                )}
                <div className="botones24">
                  <Link className="btn primary" to={`/apps/${result.app.name}`}>{t("Go to app")} {flecha}</Link>
                  {result.pr && <a className="btn" href={result.pr.html_url} target="_blank" rel="noreferrer">{result.app.forja === "gitlab" ? t("Review the merge request") : t("Review the PR")}</a>}
                  <button type="button" onClick={otra}>{t("Another repository")} {vuelta}</button>
                </div>
              </>
            )}
          </section>

          <Semillero paso={step} titulo={<><small>{t("Seedbed")}</small><h2>{t("Room to grow")}</h2></>}>
            <p>
              {step === 1 ? t("Choose a repository. rendimiento works out how to build it and where to run it; nothing changes in it yet.")
                : step === 2 ? (proposal?.existing ? t("These values come from its rendimiento.yaml. To change them, edit that file.") : t("We use the values found in your code. You can change them."))
                : step === 3 ? t("Check the values before creating the app.")
                : t("Your app is planted. From now on it grows with each push.")}
            </p>
            {step === 1 && !sinGitHub && (
              <details open={!!installs && !!repos && cands.length === 0}>
                <summary>{t("Nothing of your own to deploy yet?")}</summary>
                <p><a href={EXAMPLE_URL} target="_blank" rel="noreferrer">{t("Copy the example to your GitHub account")}</a>{t(", give the GitHub App access to your copy, and reload this page.")}</p>
              </details>
            )}
            {(step === 2 || step === 3) && proposal && repo && (
              <details className="hallado24">
                <summary>{t("What we found in {repo}", { repo: proposal.repo })}</summary>
                {(proposal.detected ?? []).length === 0 && <p>{t("Nothing was detected: only its rendimiento.yaml counts.")}</p>}
                {(proposal.detected ?? []).map((d) => (
                  <div key={d.path} className="detect">
                    <div className="lang">{langBadge[d.language] ?? d.language.slice(0, 2)}</div>
                    <div>
                      <div><strong>{d.path === "." ? t("repo root") : d.path}</strong> — {d.language}{d.framework ? ` / ${d.framework}` : ""}{d.version ? ` ${d.version}` : ""}, {t("port {n}", { n: d.port })}</div>
                      <ul className="reasons">{d.reasons.map((r) => <li key={r}>{r}</li>)}</ul>
                    </div>
                  </div>
                ))}
                <p><small>{t("If you just changed the repository, read it again. What you typed here is replaced.")}</small></p>
                <button type="button" disabled={busy} onClick={() => pick(repo)}>{busy ? t("Inspecting…") : t("Read the repository again")}</button>
              </details>
            )}
            {step === 4 && result && (
              <details>
                <summary>{t("What happens with each push")}</summary>
                <p>{t("After the first deploy, every push to {branch} builds and deploys automatically. Other branches build and show their status on {forja}, but do not deploy.", { branch: result.app.defaultBranch, forja: forjaName(result.app.forja ?? "github") })}</p>
              </details>
            )}
          </Semillero>
        </div>
      </div>
    </>
  );
}

/** How the app's first run goes, read until it ends. A pull request's run starts when the forja tells of its push. */
function PrimeraEjecucion({ result }: { result: Result }) {
  const [corre, setCorre] = useState<Run | undefined>(result.run);
  const acabo = !!corre && !["queued", "running"].includes(corre.status);
  usePoll(() => api.runs(result.app.name).then((l) => { if (l.length > 0) setCorre(l[l.length - 1]); }), [result.app.name, acabo], acabo ? 0 : 4000);
  return (
    <p className="arranque24" role="status">
      {corre ? (
        <>
          <RunBadge status={corre.status} />
          {corre.status === "succeeded" ? t("Its first run passed.") : corre.status === "failed" ? t("Its first run failed: its page says which step, and why.")
            : corre.status === "cancelled" ? t("Its first run was cancelled.") : t("Its first run is on its way.")}{" "}
          <Link to={`/apps/${result.app.name}/runs/${corre.id}`}>{t("See the run")}</Link>
        </>
      ) : t("Waiting for its first run…")}
    </p>
  );
}

/** A service as it will be created: its port, instances and access, and in a line whatever else it has. */
function Resumen({ service: s, solo }: { service: Service; solo: boolean }) {
  const tam = sizes.find((o) => o.value === s.size);
  const necesita = (s.needs ?? []).map((n) => (typeof n === "string" ? (n === "postgres" ? "PostgreSQL" : n === "redis" ? "Redis" : n) : "service" in n ? n.service : "postgres" in n ? "PostgreSQL" : "Redis"));
  const secretos = secretNames(s);
  const env = Object.keys(s.env ?? {}).length;
  const mas: [string, ReactNode][] = [];
  if (tam) mas.push([t("Size"), t(tam.label)]);
  if (s.image) mas.push([t("Image"), s.image]);
  if (necesita.length) mas.push([t("Needs"), necesita.join(", ")]);
  if (s.volume) mas.push([t("Persistent storage"), `${s.volume.size} · ${s.volume.mount}`]);
  if (secretos.length) mas.push([t("Secrets"), secretos.join(", ")]);
  if (env) mas.push([t("Environment variables"), env]);
  if (s.test) mas.push([t("Test command"), s.test.command]);
  const publica = s.domain || s.routes?.[0];
  return (
    <section className="resumen24">
      {!solo && <h3>{s.name}</h3>}
      <div className="cifras-nueva24">
        <div><small>{t("Port")}</small><strong>{s.port || "—"}</strong><small>{s.port ? "HTTP" : t("not set")}</small></div>
        <div><small>{t("Instances")}</small><strong>{s.replicas || 1}</strong><small>{(s.replicas ?? 1) > 1 ? t("zero-downtime") : t("a single copy")}</small></div>
        <div><small>{t("Access")}</small><strong>{publica ? t("Public access") : s.lan ? t("Local network") : t("Private access")}</strong><small>{publica || (s.lan ? s.lan.ip : t("No domain"))}</small></div>
      </div>
      {s.health?.path ? <p>{t("To know it answers, rendimiento asks for")} <code>{s.health.path}</code>.</p> : s.port ? <p>{t("Without a health check path, rendimiento only checks that its port answers.")}</p> : null}
      {mas.length > 0 && <dl>{mas.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
    </section>
  );
}

/** What else a rendimiento.yaml brings beside its services. */
function Ademas({ proposal }: { proposal: Proposal }) {
  const { jobs, tasks, environments } = proposal.spec;
  const hay = [
    jobs?.length && tn(jobs.length, "{n} scheduled job", "{n} scheduled jobs"),
    tasks?.length && tn(tasks.length, "{n} task", "{n} tasks"),
    environments?.length && tn(environments.length, "{n} environment", "{n} environments"),
  ].filter(Boolean);
  return hay.length > 0 ? <p>{t("Also from rendimiento.yaml:")} {hay.join(", ")}.</p> : null;
}

/** What is the same and what changes when the code lives outside GitHub. */
function NotaForja({ forja }: { forja: Forja }) {
  const dice: Partial<Record<Forja, [string, string]>> = {
    gitlab: [
      t("Each push runs its steps; the result shows on the merge request's pipeline; agents open merge requests."),
      t("GitLab says «merge request», not «pull request»; rendimiento uses each one's word. Merging by itself, where the app allows it, uses GitLab's «merge when pipeline succeeds». rendimiento adds the project's webhook for you."),
    ],
    bitbucket: [
      t("Each push runs its steps; the result shows as a build status on the commit and its pull request; agents open pull requests."),
      t("Bitbucket has no state for «a person must merge it»: rendimiento shows it as in progress, with a description that says so. Merging checks first that the pull request's head is still the commit tested. rendimiento adds the repository's webhook for you."),
    ],
    forgejo: [
      t("Each push runs its steps; the result shows as a commit status on the commit and its pull request; agents open pull requests."),
      t("It works the same with Forgejo and with Gitea. Merging checks first that the pull request's head is still the commit tested. rendimiento adds the repository's webhook for you, signed with its own secret."),
    ],
  };
  const nota = dice[forja];
  if (!nota) return null;
  return (
    <div className="forja-nota">
      <div><strong>{t("The same as with GitHub")}</strong><p>{nota[0]}</p></div>
      <div><strong>{t("What is different")}</strong><p>{nota[1]}</p></div>
    </div>
  );
}

/** What a service depends on: rendimiento runs it (database, cache) or
 *  looks it up (another service), and injects how to reach it. */
function Needs({ needs, onChange }: { needs: Need[]; onChange: (n: Need[]) => void }) {
  const [catalog, setCatalog] = useState<CatalogEntry[]>();
  const [picking, setPicking] = useState("");
  const has = (w: string) => needs.some((n) => n === w);
  const toggle = (w: string) => onChange(has(w) ? needs.filter((n) => n !== w) : [...needs, w]);
  const services = needs.filter((n): n is { service: string; env?: string } => typeof n === "object" && "service" in n);
  useEffect(() => {
    if (picking !== "open" || catalog) return;
    // The cluster is still being read for the first time: ask again shortly.
    let gone = false, again: ReturnType<typeof setTimeout> | undefined;
    const ask = () => catalogApi.list().then((c) => {
      if (gone) return;
      if (c.pending) again = setTimeout(ask, 3000);
      else setCatalog(c.entries.filter((e) => e.group !== "infrastructure"));
    }, () => !gone && setCatalog([]));
    ask();
    return () => { gone = true; clearTimeout(again); };
  }, [picking, catalog]);
  return (
    <div className="necesita24" role="group" aria-label={t("Needs")}>
      <span>{t("Needs")}</span>
      <div>
        <button type="button" className={`chip-btn${has("postgres") ? " on" : ""}`} aria-pressed={has("postgres")} onClick={() => toggle("postgres")}>PostgreSQL</button>
        <button type="button" className={`chip-btn${has("redis") ? " on" : ""}`} aria-pressed={has("redis")} onClick={() => toggle("redis")}>Redis</button>
        <button type="button" className="chip-btn" aria-expanded={!!picking} onClick={() => setPicking(picking ? "" : "open")}>{picking ? t("Done") : t("+ Call another service")}</button>
      </div>
      <small>{t("rendimiento runs them and passes DATABASE_URL and REDIS_URL")}</small>
      {services.map((n) => (
        <div key={n.service}>
          <span className="mono">{n.service} → {n.env ?? n.service.split("/").pop()!.toUpperCase().replace(/[^A-Z0-9]+/g, "_") + "_URL"}</span>
          <button type="button" className="chip-btn" onClick={() => onChange(needs.filter((x) => x !== n))}>{t("remove")}</button>
        </div>
      ))}
      {picking && !catalog && <Esqueleto><Hueso h={38} r={10} /></Esqueleto>}
      {picking && catalog && (
        <select value="" aria-label={t("Pick a service from the Services tab…")} onChange={(e) => {
          const entry = catalog?.find((c) => c.id === e.target.value);
          if (entry) onChange([...needs, { service: entry.id, env: entry.env }]);
        }}>
          <option value="">{t("Pick a service from the Services tab…")}</option>
          {catalog.filter((c) => !services.some((n) => n.service === c.id)).map((c) => (
            <option key={c.id} value={c.id}>{c.title} ({c.id}) → {c.env}</option>
          ))}
        </select>
      )}
    </div>
  );
}

/** One service's form: port, instances, health check, domain, size and needs; folded, its volume, secrets, tests and environment. */
function ServiceForm({ service: s, zones, disabled, onChange }: { service: Service; zones: string[]; disabled: boolean; onChange: (s: Service) => void }) {
  const set = (patch: Partial<Service>) => onChange({ ...s, ...patch });
  const zone = zones.find((z) => s.domain?.endsWith("." + z)) ?? "";
  const sub = zone ? s.domain!.slice(0, -(zone.length + 1)) : s.domain ?? "";
  const [envText, setEnvText] = useState(Object.entries(s.env ?? {}).map(([k, v]) => `${k}=${v}`).join("\n"));

  return (
    <>
      <fieldset disabled={disabled}>
        <div className="par24">
          <label className="field"><span>{t("Port")}</span>
            <input type="number" min={1} max={65535} value={s.port || ""} onChange={(e) => set({ port: Number(e.target.value) })} />
          </label>
          <label className="field"><span>{t("Instances")}</span>
            <select value={s.replicas} onChange={(e) => set({ replicas: Number(e.target.value) })}>
              {[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n}{n > 1 ? ` (${t("zero-downtime")})` : ""}</option>)}
            </select>
          </label>
        </div>
        <label className="field"><span>{t("Health check path")}</span>
          <input value={s.health?.path ?? ""} placeholder={t("none (e.g. /healthz)")} onChange={(e) => set({ health: e.target.value ? { path: e.target.value } : undefined })} />
          <small>{t("rendimiento asks for this path to check that the app answers.")}</small>
        </label>
        <div className="par24 ancho">
          <div className="field">
            <span>{t("Public URL")}</span>
            <div className="domain-input">
              <input value={sub} placeholder={t("none: only inside the cluster")} aria-label={t("Public URL of {name}", { name: s.name })}
                onChange={(e) => set({ domain: e.target.value ? (zone ? `${e.target.value}.${zone}` : e.target.value) : undefined })} />
              {zones.length > 0 && (
                <select value={zone} aria-label={t("Domain")} onChange={(e) => set({ domain: sub ? (e.target.value ? `${sub}.${e.target.value}` : sub) : undefined })}>
                  {zones.map((z) => <option key={z} value={z}>.{z}</option>)}
                  <option value="">{t("custom domain")}</option>
                </select>
              )}
            </div>
          </div>
          <label className="field"><span>{t("Size")}</span>
            <select value={s.size} onChange={(e) => set({ size: e.target.value as Size })}>
              {sizes.map((o) => <option key={o.value} value={o.value}>{t(o.label)}</option>)}
            </select>
          </label>
        </div>
        <Needs needs={s.needs ?? []} onChange={(needs) => set({ needs: needs.length ? needs : undefined })} />
      </fieldset>
      <details className="mas-nueva24">
        <summary>{t("More options")} <small>{t("disk, secrets, tests, environment variables")}</small></summary>
        <fieldset disabled={disabled}>
          <div className="par24">
            <label className="field"><span>{t("Persistent storage")}</span>
              <select value={s.volume?.size ?? ""} onChange={(e) => set({ volume: e.target.value ? { size: e.target.value, mount: s.volume?.mount ?? "/data" } : undefined })}>
                <option value="">{t("none (stateless)")}</option>
                {[...new Set(["1Gi", "5Gi", "10Gi", "20Gi", ...(s.volume?.size ? [s.volume.size] : [])])].map((v) => <option key={v} value={v}>{t("{size} Longhorn volume", { size: v })}</option>)}
              </select>
            </label>
            {s.volume && (
              <label className="field"><span>{t("Mounted at")}</span>
                <input value={s.volume.mount} onChange={(e) => set({ volume: { ...s.volume!, mount: e.target.value } })} />
              </label>
            )}
            <label className="field"><span>{t("Secrets (names, comma-separated)")}</span>
              <input value={(s.secrets ?? []).join(", ")} placeholder={t("e.g. api-keys")}
                onChange={(e) => set({ secrets: e.target.value.split(",").map((x) => x.trim()).filter(Boolean) })} />
            </label>
            <label className="field"><span>{t("Test image")}</span>
              <input value={s.test?.image ?? ""} placeholder={t("no tests")}
                onChange={(e) => set({ test: e.target.value ? { image: e.target.value, command: s.test?.command ?? "" } : undefined })} />
            </label>
          </div>
          <label className="field"><span>{t("Test command")}</span>
            <input className="mono" value={s.test?.command ?? ""} disabled={!s.test}
              onChange={(e) => set({ test: { image: s.test!.image, command: e.target.value } })} />
          </label>
          <label className="field"><span>{t("Environment variables (KEY=value per line, not secret)")}</span>
            <textarea rows={2} className="mono" value={envText} onChange={(e) => {
              setEnvText(e.target.value);
              const env: Record<string, string> = {};
              for (const line of e.target.value.split("\n")) {
                const i = line.indexOf("=");
                if (i > 0) env[line.slice(0, i).trim()] = line.slice(i + 1);
              }
              set({ env: Object.keys(env).length ? env : undefined });
            }} />
          </label>
        </fieldset>
        {(s.secretEnv || s.secretFiles || s.streaming) && (
          <p><small>{t("Also from rendimiento.yaml:")}{s.secretEnv && ` ${t("{n} variable(s) from secret keys;", { n: Object.keys(s.secretEnv).length })}`}{s.secretFiles && ` ${t("{n} secret file mount(s);", { n: s.secretFiles.length })}`}{s.streaming && ` ${t("streaming responses enabled;")}`}</small></p>
        )}
        {s.secrets && s.secrets.length > 0 && <p><small>{t("You'll enter secret values on the app page after the first deploy. They go straight into Kubernetes, never into git.")}</small></p>}
      </details>
    </>
  );
}
