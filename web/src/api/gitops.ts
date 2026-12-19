import { request } from "./cliente";

/** Where an app keeps its configuration in git (api.GitOpsVista, encargo 157). In Espejo rendimiento writes each
 *  version it deploys to the repository, as a record: what runs is still decided by rendimiento. In Git manda (encargo
 *  159) the repository decides: what is merged on its branch is what runs. */
export type GitOpsMode = "apagado" | "espejo" | "git";
/** A field of an environment that someone changed by hand, in Git manda (v1alpha1.Desvio). */
export interface DesvioCampo {
  /** Kind/name, as Deployment/web. */
  objeto: string;
  /** A path, as .spec.replicas. */
  campo: string;
  /** Who changed it (kubectl, a field manager). */
  gestor?: string;
  /** Its value in git and the one that runs ("" when it cannot be read simply). */
  git?: string;
  corre?: string;
}
/** One change that git asks for in an environment (platform.Cambio). */
export interface CambioGit {
  ambiente: string;
  /** promover, regresar or ajustes. */
  tipo?: string;
  /** The number running there now (0: none), and the one git names. */
  corre: number;
  git: number;
  /** The environment a promotion comes from. */
  de?: string;
  /** Why this change cannot be made. */
  error?: string;
}
/** What the configuration repository asks for, against what runs (api.GitPlanVista). */
export interface PlanGit {
  commit: string;
  cambios: CambioGit[];
  /** Files that cannot be used, by their path, with why. */
  invalidos?: Record<string, string>;
  /** How many changes it would make: 0 means git and what runs are the same. */
  porActualizar: number;
}
/** The form of the configuration repository (encargo 160): a folder per environment on one branch (the recommended
 *  one), a branch per environment, or a repository per environment. */
export type GitOpsForma = "carpetas" | "ramas" | "repos";
/** Where one environment lives when the default does not fit (store.LugarGitOps): its repository (repos) and branch. */
export interface LugarGitOps {
  repo?: string;
  rama?: string;
}
/** One environment's place in the app's form, and its files (api.SitioVista). */
export interface SitioGitOps {
  ambiente: string;
  forma: GitOpsForma;
  repo: string;
  rama: string;
  dir?: string;
  /** The files: the app's spec, which version runs there (rendimiento writes it) and where it runs. */
  base: string;
  version: string;
  destino: string;
  /** The third-party images of that environment, which Renovate updates (encargo 161). */
  terceros?: string;
}
/** Renovate in the configuration repository (api.RenovateGitVista, encargo 161). */
export interface RenovateGitVista {
  /** Where renovate.json lives: the repository and branch Renovate opens its pull requests against. */
  forma: GitOpsForma;
  repo: string;
  rama: string;
  /** The first environment, and the file Renovate changes there (its terceros.yaml). */
  ambiente: string;
  archivo: string;
  base: string;
  /** The third-party images it updates, and the services whose images rendimiento builds (those move by promotion). */
  terceros: string[];
  propias: string[];
  /** The commit that wrote renovate.json, in the answer to switching it on. */
  commit?: string;
}
/** A pull request rendimiento opened in a configuration repository (gitops.Solicitud). */
export interface SolicitudGit {
  repo: string;
  base: string;
  rama: string;
  numero?: number;
  url?: string;
  /** Why it could not be opened. */
  error?: string;
}
/** One line two branches differ in: "+" only in the branch promoted from, "-" only in the one promoted to. */
export interface LineaDesvio {
  tipo: "+" | "-";
  texto: string;
}
/** What merging one environment's branch into the next one's takes along besides version.yaml (gitops.DesvioRama). */
export interface DesvioRama {
  de: string;
  a: string;
  ramaDe: string;
  ramaA: string;
  archivos: { archivo: string; solo?: "de" | "a"; lineas: LineaDesvio[]; total: number }[];
  lineas: number;
}
export interface GitOpsVista {
  mode: GitOpsMode;
  /** The form of the repository, and where each environment lives when it is not the default (encargo 160). */
  forma: GitOpsForma;
  lugares?: Record<string, LugarGitOps>;
  /** Where each environment's files are in that form, production last. */
  sitios?: SitioGitOps[];
  /** The pull requests a change of form opened (only in the answer to the change). */
  solicitudes?: SolicitudGit[];
  /** owner/name on the app's forja, never the app's own repository. */
  repo: string;
  branch: string;
  /** Where in the repository ("" is its root). */
  folder: string;
  /** The last version written, and the commit it made. */
  lastRelease?: number;
  lastCommit?: string;
  /** Why the last write failed (the deploy never waits for it). */
  lastError?: string;
  lastAt?: string;
  updatedBy?: string;
  /** The version running now (0 before the first). */
  live: number;
  /** In Git manda: the last commit read and applied, why that read had problems, and when. */
  syncCommit?: string;
  syncError?: string;
  syncAt?: string;
  /** In Git manda: the fields changed by hand, by environment. */
  desvio?: Record<string, DesvioCampo[]>;
  /** Whether Renovate covers the configuration repository (only in Git manda), and what it covers (encargo 161). */
  renovate?: boolean;
  renovateGit?: RenovateGitVista;
}

export default {
  gitops: (app: string) => request<GitOpsVista>("GET", `/api/apps/${app}/gitops`),
  setGitOps: (
    app: string,
    g: { mode: GitOpsMode; repo: string; branch: string; folder: string; forma: GitOpsForma; lugares: Record<string, LugarGitOps> },
  ) => request<GitOpsVista>("PUT", `/api/apps/${app}/gitops`, g),
  exportGitOps: (app: string) => request<GitOpsVista>("POST", `/api/apps/${app}/gitops/export`),
  /** Switches Renovate in the configuration repository (encargo 161): on writes renovate.json there. */
  setRenovateGit: (app: string, renovate: boolean) => request<GitOpsVista>("PUT", `/api/apps/${app}/gitops/renovate`, { renovate }),
  /** What Git manda would change: with a repository not saved yet, or the saved one. */
  vistaPreviaGit: (app: string, g?: { repo: string; branch: string; folder: string; forma?: GitOpsForma; lugares?: Record<string, LugarGitOps> }) =>
    request<PlanGit>(
      "GET",
      `/api/apps/${app}/gitops/vista-previa` +
        (g
          ? `?${new URLSearchParams({ repo: g.repo, branch: g.branch, folder: g.folder, forma: g.forma ?? "", lugares: JSON.stringify(g.lugares ?? {}) })}`
          : ""),
    ),
  /** Opens the pull request that promotes to amb the version of the environment before it (encargo 160). */
  promoverEnGit: (app: string, amb: string) => request<SolicitudGit>("POST", `/api/apps/${app}/gitops/promover/${encodeURIComponent(amb)}`),
  /** What merging each environment's branch into the next one's takes along, for the form ramas. */
  desvioRamas: (app: string) => request<DesvioRama[]>("GET", `/api/apps/${app}/gitops/desvio-ramas`),
  sincronizarGit: (app: string) => request<PlanGit>("POST", `/api/apps/${app}/gitops/sincronizar`),
  regresarDesvio: (app: string, amb: string) => request<void>("POST", `/api/apps/${app}/gitops/desvio/${encodeURIComponent(amb)}/regresar`),
  guardarDesvio: (app: string, amb: string) => request<{ url: string }>("POST", `/api/apps/${app}/gitops/desvio/${encodeURIComponent(amb)}/guardar`),
};
