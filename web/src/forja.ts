// Where an app's code lives (Ruta 102): GitHub, a GitLab, a Bitbucket workspace or a Forgejo connected on the Environment page. Each says
// things its own way (a merge request !7 on GitLab, a pull request #7 on GitHub and Bitbucket), and its pages are at other
// addresses; rendimiento follows each.
import type { App, Forja, SSOKind } from "./api";
import { t } from "./i18n";

/** The app's forja, GitHub when it says none (every app from before GitLab). */
export function forjaOf(app: Pick<App, "forja">): Forja {
  return app.forja ?? "github";
}

/** The forja's name, as people write it. */
export function forjaName(f: Forja | SSOKind): string {
  return f === "gitlab" ? "GitLab" : f === "bitbucket" ? "Bitbucket" : f === "forgejo" ? "Forgejo" : f === "oidc" ? "OpenID Connect" : f === "ldap" ? "LDAP" : "GitHub";
}

/** The forja's two letters, on its seal. */
export function forjaSello(f: Forja | SSOKind): string {
  return f === "gitlab" ? "GL" : f === "bitbucket" ? "BB" : f === "forgejo" ? "FJ" : f === "oidc" ? "ID" : f === "ldap" ? "LD" : "GH";
}

/** The repository's page. A GitLab or Forgejo app's repo starts with its forja's address, a Bitbucket app's with bitbucket.org. */
export function repoURL(app: Pick<App, "forja" | "repo">): string {
  return forjaOf(app) === "github" ? `https://github.com/${app.repo}` : `https://${app.repo}`;
}

/** A branch's page, where its files and commits are. */
export function branchURL(app: Pick<App, "forja" | "repo">, branch: string): string {
  switch (forjaOf(app)) {
    case "gitlab": return `${repoURL(app)}/-/tree/${encodeURI(branch)}`;
    case "bitbucket": return `${repoURL(app)}/src/${encodeURI(branch)}`;
    case "forgejo": return `${repoURL(app)}/src/branch/${encodeURI(branch)}`;
    default: return `${repoURL(app)}/tree/${encodeURI(branch)}`;
  }
}

/** A change's page: the pull request on GitHub, Bitbucket and Forgejo, the merge request on GitLab. */
export function pullURL(app: Pick<App, "forja" | "repo">, n: number | string): string {
  switch (forjaOf(app)) {
    case "gitlab": return `${repoURL(app)}/-/merge_requests/${n}`;
    case "bitbucket": return `${repoURL(app)}/pull-requests/${n}`;
    case "forgejo": return `${repoURL(app)}/pulls/${n}`;
    default: return `${repoURL(app)}/pull/${n}`;
  }
}

/** Where a person opens the change of a branch. */
export function newPullURL(app: Pick<App, "forja" | "repo">, branch: string): string {
  switch (forjaOf(app)) {
    case "gitlab": return `${repoURL(app)}/-/merge_requests/new?${new URLSearchParams({ "merge_request[source_branch]": branch })}`;
    case "bitbucket": return `${repoURL(app)}/pull-requests/new?${new URLSearchParams({ source: branch })}`;
    case "forgejo": return `${repoURL(app)}/compare/${branch}`; // Forgejo compares a branch alone with the default branch
    default: return `${repoURL(app)}/pull/new/${branch}`;
  }
}

/** A change by its number, in the forja's words: pull request #7, merge request !7. */
export function pullLabel(app: Pick<App, "forja">, n: number | string): string {
  return forjaOf(app) === "gitlab" ? t("merge request !{n}", { n }) : t("pull request #{n}", { n });
}

/** "pull request" or "merge request", the forja's word for a change. */
export function pullWord(app: Pick<App, "forja">): string {
  return forjaOf(app) === "gitlab" ? t("merge request") : t("pull request");
}

/** A forja a person can sign in with here: GitHub, one GitLab or Forgejo (by its address) or Bitbucket (any of its workspaces). */
export interface ForjaDeEntrada { forja: Forja | SSOKind; host: string; label: string }

/**
 * The forjas people sign in with here, from /api/me/identities: GitHub when its App is set up, each GitLab and Forgejo, and
 * Bitbucket once (an account signs in through any workspace), and each OpenID Connect provider and LDAP directory, whose
 * people come in as name@its domain.
 */
export function forjasDeEntrada(ids: { github?: boolean; gitlab: { host: string }[]; bitbucket?: { host: string }[]; forgejo?: { host: string }[];
  sso?: { kind: SSOKind; name: string; domain: string }[] }): ForjaDeEntrada[] {
  const out: ForjaDeEntrada[] = [];
  if (ids.github) out.push({ forja: "github", host: "github.com", label: "GitHub" });
  for (const g of ids.gitlab) out.push({ forja: "gitlab", host: g.host.split("/")[0], label: `GitLab (${g.host})` });
  for (const f of ids.forgejo ?? []) out.push({ forja: "forgejo", host: f.host.split("/")[0], label: `Forgejo (${f.host})` });
  const bb = ids.bitbucket ?? [];
  if (bb.length > 0) out.push({ forja: "bitbucket", host: "bitbucket.org", label: `Bitbucket (${bb.map((b) => b.host).join(", ")})` });
  for (const c of ids.sso ?? []) out.push({ forja: c.kind, host: c.domain, label: c.name || c.domain });
  return out;
}

/** What the sign-in button of a way in says it is: the forja's name, or a provider's or directory's own name. */
export function nombreDeEntrada(f: ForjaDeEntrada): string {
  return f.forja === "oidc" || f.forja === "ldap" ? f.label : forjaName(f.forja);
}

/**
 * The name a person signs in as, with an account on a forja no one linked to them: ana on GitHub, ana@gitlab.com (the
 * GitLab's or the Forgejo's host), ana@bitbucket.org. Members and ALLOWED_USERS take the same names.
 */
export function loginEn(f: Pick<ForjaDeEntrada, "forja" | "host">, user: string): string {
  const u = user.trim().replace(/^@/, "");
  if (!u) return "";
  return f.forja === "github" ? u : `${u}@${f.forja === "bitbucket" ? "bitbucket.org" : f.host.toLowerCase()}`;
}

/**
 * The forja a member's own name signs in with (the server's claveDeLogin): no "@" is GitHub's, bitbucket.org Bitbucket's,
 * the host of a Forgejo connected here (forgejoHosts) a Forgejo's, and any other host a GitLab's.
 */
export function forjaDeLogin(login: string, forgejoHosts: string[] = []): Forja {
  const at = login.lastIndexOf("@");
  if (at < 0) return "github";
  const host = login.slice(at + 1).toLowerCase();
  if (host === "bitbucket.org") return "bitbucket";
  return forgejoHosts.some((h) => h.toLowerCase() === host) ? "forgejo" : "gitlab";
}
