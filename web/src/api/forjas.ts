import { request } from "./cliente";
import type { Org, SSOKind } from "./acceso";

export interface Installation {
  id: number;
  account: { login: string };
}

/** An installation given to an organization other than the platform's (store.OrgInstallation). */
export interface OrgInstallation {
  orgId: number;
  installation: number;
  account: string;
  addedBy: string;
  createdAt: string;
}

export interface Repo {
  id: number;
  full_name: string;
  name: string;
  default_branch: string;
  private: boolean;
  pushed_at: string;
}

/** Who would lose access if a forja's connection went: everyone, and the administrators among them. */
export interface ForjaAcceso { members: string[]; admins: string[] }

/** A forja (a forge) rendimiento works with. */
export type Forja = "github" | "gitlab" | "bitbucket" | "forgejo";

/** A GitLab connected on the Environment page (store.GitLabConnection). */
export interface GitLabConnection {
  id: number;
  baseUrl: string;
  host: string;
  applicationId: string;
  /** The GitLab account rendimiento acts as; empty until someone authorized it. */
  username: string;
  authorized: boolean;
  apps: number;
  addedBy: string;
  createdAt: string;
}

/** The Environment page's «Where your code lives» (api.forjaView). */
export interface ForjasView {
  github: { configured: boolean; slug?: string; htmlUrl?: string; apps: number };
  gitlab: GitLabConnection[];
  /** The redirect URI a GitLab OAuth application needs, and where GitLab delivers webhooks. */
  callback: string;
  webhook: string;
  /** The Bitbucket workspaces connected, the callback URL their OAuth consumer needs, and where Bitbucket delivers webhooks. */
  bitbucket: BitbucketConnection[];
  bitbucketCallback: string;
  bitbucketWebhook: string;
  /** The Forgejos (or Giteas) connected, the redirect URI their OAuth2 application needs, and where they deliver webhooks. Older servers leave them out. */
  forgejo?: ForgejoConnection[];
  forgejoCallback?: string;
  forgejoWebhook?: string;
}

/** A Forgejo or a Gitea of one's own connected on the Environment page (store.ForgejoConnection). */
export interface ForgejoConnection {
  id: number;
  baseUrl: string;
  host: string;
  clientId: string;
  /** The account rendimiento acts as; empty until someone authorized it. */
  username: string;
  authorized: boolean;
  apps: number;
  addedBy: string;
  createdAt: string;
}

/** A Forgejo repository the wizard can make an app of (forgejo.Repository). */
export interface ForgejoRepository {
  id: number;
  fullName: string;
  repo: string;
  defaultBranch: string;
  webUrl: string;
  private: boolean;
  updatedAt: string;
}

/** A Bitbucket Cloud workspace connected on the Environment page (store.BitbucketConnection). */
export interface BitbucketConnection {
  id: number;
  workspace: string;
  consumerKey: string;
  /** The Bitbucket account rendimiento acts as; empty until someone authorized it. */
  username: string;
  authorized: boolean;
  apps: number;
  addedBy: string;
  createdAt: string;
}

/** A Bitbucket repository the wizard can make an app of (bitbucket.Repository). */
export interface BitbucketRepository {
  slug: string;
  fullName: string;
  repo: string;
  defaultBranch: string;
  webUrl: string;
  private: boolean;
  updatedOn: string;
}

/** A GitLab project the wizard can make an app of (gitlab.Project). */
export interface GitLabProject {
  id: number;
  path: string;
  repo: string;
  defaultBranch: string;
  webUrl: string;
  private: boolean;
  lastActivityAt: string;
}

/** An account on another forja that is the same person (store.Identity). */
export interface Identity {
  login: string;
  forja: Forja | SSOKind;
  baseUrl: string;
  externalId: string;
  username: string;
  createdAt: string;
}

export const forjasApi = {
  list: () => request<ForjasView>("GET", "/api/forjas"),
  connectGitLab: (baseUrl: string, applicationId: string, applicationSecret: string) =>
    request<{ connection: GitLabConnection; authorizeUrl: string }>("POST", "/api/forjas/gitlab", { baseUrl, applicationId, applicationSecret }),
  authorizeGitLab: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/forjas/gitlab/${id}/authorize`),
  removeGitLab: (id: number) => request<void>("DELETE", `/api/forjas/gitlab/${id}`),
  accesoGitLab: (id: number) => request<ForjaAcceso>("GET", `/api/forjas/gitlab/${id}/acceso`),
  projects: (id: number) => request<GitLabProject[]>("GET", `/api/forjas/gitlab/${id}/projects`),
  connectBitbucket: (workspace: string, consumerKey: string, consumerSecret: string) =>
    request<{ connection: BitbucketConnection; authorizeUrl: string }>("POST", "/api/forjas/bitbucket", { workspace, consumerKey, consumerSecret }),
  authorizeBitbucket: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/forjas/bitbucket/${id}/authorize`),
  removeBitbucket: (id: number) => request<void>("DELETE", `/api/forjas/bitbucket/${id}`),
  accesoBitbucket: (id: number) => request<ForjaAcceso>("GET", `/api/forjas/bitbucket/${id}/acceso`),
  bitbucketRepos: (id: number) => request<BitbucketRepository[]>("GET", `/api/forjas/bitbucket/${id}/repos`),
  connectForgejo: (baseUrl: string, clientId: string, clientSecret: string) =>
    request<{ connection: ForgejoConnection; authorizeUrl: string }>("POST", "/api/forjas/forgejo", { baseUrl, clientId, clientSecret }),
  authorizeForgejo: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/forjas/forgejo/${id}/authorize`),
  removeForgejo: (id: number) => request<void>("DELETE", `/api/forjas/forgejo/${id}`),
  accesoForgejo: (id: number) => request<ForjaAcceso>("GET", `/api/forjas/forgejo/${id}/acceso`),
  forgejoRepos: (id: number) => request<ForgejoRepository[]>("GET", `/api/forjas/forgejo/${id}/repos`),
  identities: () => request<{ login: string; identities: Identity[]; github?: boolean; gitlab: { id: number; host: string }[]; bitbucket?: { id: number; host: string }[]; forgejo?: { id: number; host: string }[];
    sso?: { id: number; kind: SSOKind; name: string; address: string; domain: string }[] }>("GET", "/api/me/identities"),
  link: (id: number, forja: "gitlab" | "bitbucket" | "forgejo" = "gitlab") => request<{ authorizeUrl: string }>("POST", `/api/me/identities/${forja}/${id}`),
  unlink: (i: Identity) =>
    request<void>("DELETE", `/api/me/identities?${new URLSearchParams({ forja: i.forja, baseUrl: i.baseUrl, externalId: i.externalId })}`),
};

export default {
  /** The accounts this organization creates apps from, and those its administrator could connect (the App on their own GitHub account). */
  installations: () => request<{ installations: Installation[]; connectable: Installation[]; installURL: string }>("GET", "/api/installations"),
  connectInstallation: (id: number) => request<Installation>("POST", `/api/installations/${id}/connect`),
  disconnectInstallation: (id: number) => request<void>("DELETE", `/api/installations/${id}`),
  /** For the operators: every installation of the App and the organizations it is given to. */
  orgInstallations: () => request<{ installations: Installation[]; given: OrgInstallation[]; orgs: Org[]; installURL: string }>("GET", "/api/org-installations"),
  giveInstallation: (installation: number, org: number) => request<void>("PUT", `/api/org-installations/${installation}`, { org }),
  takeInstallation: (installation: number, org: number) => request<void>("DELETE", `/api/org-installations/${installation}?org=${org}`),
  repos: (installation: number) => request<Repo[]>("GET", `/api/installations/${installation}/repos`),
};
