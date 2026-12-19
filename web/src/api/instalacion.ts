import { request } from "./cliente";
import type { SignInKind } from "./acceso";

// ---- where the apps' code lives (internal/api/forjas.go) ----

/** The setup page's state (api.installView): this browser's install session, what can be connected, and what is. */
export interface InstallState {
  session: boolean;
  github: boolean;
  canGitLab: boolean;
  canBitbucket: boolean;
  gitlabCallback: string;
  bitbucketCallback: string;
  gitlab: { id: number; host: string; authorized: boolean }[];
  bitbucket: { id: number; host: string; authorized: boolean }[];
  /** A Forgejo or a Gitea of one's own; older servers leave these out. */
  canForgejo?: boolean;
  forgejoCallback?: string;
  forgejo?: { id: number; host: string; authorized: boolean }[];
}

export default {
  setupStatus: () => request<{ configured: boolean; appSlug?: string; installURL?: string; book?: { en?: string; es?: string }; activity?: boolean; tokenCommand?: string;
    /** The GitLabs, Bitbucket workspaces, Forgejos, OpenID Connect providers and LDAP directories one can sign in with, besides GitHub
     * (host is a workspace's slug for Bitbucket, the connection's name for a provider or a directory). */
    signIn?: { forja: SignInKind; id: number; host: string }[];
    /** Whether "Sign in with GitHub" leads anywhere: the GitHub App is set up. Older servers leave it out. */
    github?: boolean;
    /** Where people without access write (CONTACT_EMAIL): someone who signs in without access is shown it. */
    contact?: string;
    /** This is the product site (rendimiento.ai, PRODUCT_SITE): its own welcome page and «What's coming». */
    productSite?: boolean;
    /** The setup page's state, while the platform is not installed (internal/api/instalar.go). */
    install?: InstallState }>("GET", "/api/setup/status"),
  /** Install, step 1: the setup token opens an install session in this browser. */
  setupToken: (token: string) => request<void>("POST", "/api/setup/token", { token }),
  /** Install, step 2: a GitLab or a Bitbucket workspace, with the install session instead of an administrator's. */
  setupGitLab: (baseUrl: string, applicationId: string, applicationSecret: string) =>
    request<{ authorizeUrl: string }>("POST", "/api/setup/gitlab", { baseUrl, applicationId, applicationSecret }),
  setupBitbucket: (workspace: string, consumerKey: string, consumerSecret: string) =>
    request<{ authorizeUrl: string }>("POST", "/api/setup/bitbucket", { workspace, consumerKey, consumerSecret }),
  setupForgejo: (baseUrl: string, clientId: string, clientSecret: string) =>
    request<{ authorizeUrl: string }>("POST", "/api/setup/forgejo", { baseUrl, clientId, clientSecret }),
};
