import { request, session } from "./cliente";
import type { Forja } from "./forjas";

export type AgentRole = "reader" | "collaborator" | "admin";

// A person's role in the organization (internal/store.Member*).
export type MemberRole = "guest" | "collaborator" | "admin";

// An organization (internal/store.Org), with the person's role in it.
export interface Org {
  id: number;
  slug: string;
  name: string;
  role?: MemberRole;
}

// Who is signed in (api.Me): their role in the organization they work in,
// and whether they run the platform (its operators see the cluster's pages).
export interface Me {
  login: string;
  role: MemberRole;
  org: Org;
  operator: boolean;
  demo?: boolean; // signed in by a demo link: read-only
  cluster: boolean; // false on a computer without Kubernetes: no Services or Add-ons, and Environment shows only its version and settings
  mercado?: boolean; // the Mercado is set up here (reached from the Apps page)
  appPrefix?: string; // what this organization's app names begin with ("" in the platform's)
  version?: string; // the rendimiento that answers: a release ("0.2.1") or the commit it was built from
  modo?: "local" | "kubernetes"; // on a computer, or on a cluster
  os: string; // the system its program was built for (Go's GOOS: linux, windows, darwin)
  arch: string; // and the processor (GOARCH: amd64, arm64)
  buzon?: boolean; // this platform receives the comments people write to the team, and this person answers them
  uso?: boolean; // the interface notes how it is used, as totals (uso.ts); false when off and in a demo
}

// A demo link (internal/store.DemoLink): a secret address that opens a
// read-only session in the organization. Its address is shown only once.
export interface DemoLink {
  id: number;
  orgId: number;
  note: string;
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  uses: number;
  lastUsedAt?: string;
  url?: string;
}

export interface Member {
  login: string;
  role: MemberRole;
  addedBy: string;
  createdAt: string;
}

/** Who enters an app: without a list, everyone in the organization with their role; with one, the people on it. */
export interface AppAccess {
  list: boolean;
  members: Member[];
  /** The organization's people, who can be added (administrators always enter). */
  people: Member[];
}

export interface AgentKey {
  id: number;
  name: string;
  canWrite: boolean;
  role: AgentRole;
  apps: string[]; // empty: every app
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  lastUsedAt?: string;
  revokedAt?: string;
  // Whether the agent's model runs in this installation (interno) or
  // outside it (externo): an external key does not see apps whose data
  // does not leave (encargo 120).
  modelo: AgentModelo;
}

export type AgentModelo = "interno" | "externo";

export interface CreatedAgentKey {
  key: AgentKey;
  token: string;
  endpoint: string;
}

/** A way to sign in: a forja, an OpenID Connect provider or an LDAP directory (internal/api/sso.go). */
export type SignInKind = Forja | SSOKind;
export type SSOKind = "oidc" | "ldap";

// ---- signing in without a forja: OpenID Connect providers and LDAP directories (internal/api/sso.go) ----

/** A group at the provider or directory and the role it gives in the organization. */
export interface GroupRole { group: string; role: MemberRole }

export interface OIDCSettings {
  issuer: string; clientId: string; scopes?: string[]; groupsClaim?: string; usernameClaim?: string;
  /** Refuse a sign-in whose token does not say the provider asked for a second factor. */
  requireMfa?: boolean; mfaAcr?: string;
}

/** Whether a directory asks for an authenticator app's code after the password. */
export type SecondFactor = "" | "all" | "admins";

export interface LDAPSettings {
  url: string; startTls?: boolean; caCert?: string; bindDn?: string; baseDn: string; userFilter?: string;
  usernameAttr?: string; nameAttr?: string; emailAttr?: string; groupBaseDn?: string; groupFilter?: string; groupNameAttr?: string;
  secondFactor?: SecondFactor;
}

/** After a directory's password, when it asks for a second factor: the step to send the code with. setup carries a new app's key and its QR code (rows of 0 and 1). */
export interface FactorStep { factor: "code" | "setup"; step: string; key?: string; qr?: string[]; account?: string }

/** Where to go once the code was right; recoveryCodes only when an app was just set up, shown once. */
export interface FactorDone { to: string; recoveryCodes?: string[] }

/** A person's authenticator app at a directory connection (its key and recovery codes are never sent). */
export interface SSOFactor { connectionId: number; name: string; login: string; recoveryLeft: number; createdAt: string }

/** A sign-in connection of the organization (api.ssoView): its secret is never sent back, only whether it has one. */
export interface SSOConnection {
  id: number; orgId: number; kind: SSOKind; name: string; domain: string;
  config: OIDCSettings & LDAPSettings; groupRoles: GroupRole[]; addedBy: string; createdAt: string;
  address: string; hasSecret: boolean;
}

/** What is sent to add or change one; an empty secret keeps the one kept. */
export interface SSORequest { kind: SSOKind; name: string; domain: string; oidc?: OIDCSettings; ldap?: LDAPSettings; secret?: string; groupRoles: GroupRole[] }

export const ssoApi = {
  list: () => request<{ connections: SSOConnection[]; ready: boolean; canEdit: boolean; redirectUri: string }>("GET", "/api/sso"),
  add: (c: SSORequest) => request<SSOConnection>("POST", "/api/sso", c),
  update: (id: number, c: SSORequest) => request<SSOConnection>("PUT", `/api/sso/${id}`, c),
  remove: (id: number) => request<void>("DELETE", `/api/sso/${id}`),
  probar: (id: number) => request<{ ok: boolean; error?: string }>("POST", `/api/sso/${id}/probar`),
  /** Signing in with a directory: the answer says where to go, or the step of its second factor. The password is sent only here and never kept. */
  ldapLogin: (id: number, username: string, password: string) => request<{ to: string } | FactorStep>("POST", `/api/auth/ldap/${id}`, { username, password }),
  /** The app's code (or a recovery code) after the password. */
  ldapFactor: (id: number, step: string, code: string) => request<FactorDone>("POST", `/api/auth/ldap/${id}/factor`, { step, code }),
  linkOIDC: (id: number) => request<{ authorizeUrl: string }>("POST", `/api/me/identities/oidc/${id}`),
  linkLDAP: (id: number, username: string, password: string) => request<FactorStep | undefined>("POST", `/api/me/identities/ldap/${id}`, { username, password }),
  /** Who set up an app at the organization's connections; an administrator removes one (a lost phone). */
  factors: () => request<SSOFactor[]>("GET", "/api/sso/factors"),
  removeFactor: (id: number, login: string) => request<void>("DELETE", `/api/sso/${id}/factors/${encodeURIComponent(login)}`),
  /** One's own apps; new recovery codes, or removing it (a new phone), each with a code of it. */
  myFactors: () => request<SSOFactor[]>("GET", "/api/me/factors"),
  newRecoveryCodes: (id: number, code: string) => request<{ recoveryCodes: string[] }>("POST", `/api/me/factors/${id}/recovery`, { code }),
  removeMyFactor: (id: number, code: string) => request<void>("POST", `/api/me/factors/${id}/remove`, { code }),
};

export default {
  // Whether the interface notes its use is learnt here, with who is signed in (uso.ts reads it).
  me: () => request<Me>("GET", "/api/me").then((me) => { session.uso = !!me.uso && !me.demo; return me; }),
  orgs: () => request<Org[]>("GET", "/api/orgs"),
  createOrg: (slug: string, name: string) => request<Org>("POST", "/api/orgs", { slug, name }),
  switchOrg: (id: number) => request<void>("POST", `/api/orgs/${id}/switch`),
  members: () => request<Member[]>("GET", "/api/members"),
  setMember: (login: string, role: MemberRole) => request<Member[]>("PUT", `/api/members/${encodeURIComponent(login)}`, { role }),
  removeMember: (login: string) => request<void>("DELETE", `/api/members/${encodeURIComponent(login)}`),
  demoLinks: () => request<DemoLink[]>("GET", "/api/demo-links"),
  createDemoLink: (note: string, days: number) => request<DemoLink>("POST", "/api/demo-links", { note, days }),
  deleteDemoLink: (id: number) => request<void>("DELETE", `/api/demo-links/${id}`),
  logout: () => request<void>("POST", "/api/auth/logout"),
  agentKeys: () => request<AgentKey[]>("GET", "/api/agent-keys"),
  appAccess: (app: string) => request<AppAccess>("GET", `/api/apps/${app}/members`),
  setAppList: (app: string, list: boolean) => request<AppAccess>("PUT", `/api/apps/${app}/members`, { list }),
  setAppMember: (app: string, login: string, role: MemberRole) => request<AppAccess>("PUT", `/api/apps/${app}/members/${encodeURIComponent(login)}`, { role }),
  removeAppMember: (app: string, login: string) => request<AppAccess>("DELETE", `/api/apps/${app}/members/${encodeURIComponent(login)}`),
  createAgentKey: (k: { name: string; role: AgentRole; apps: string[]; days: number; modelo: AgentModelo }) => request<CreatedAgentKey>("POST", "/api/agent-keys", k),
  setAgentKeyModelo: (id: number, modelo: AgentModelo) => request<void>("PUT", `/api/agent-keys/${id}/modelo`, { modelo }),
  revokeAgentKey: (id: number) => request<void>("DELETE", `/api/agent-keys/${id}`),
};
