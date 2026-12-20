import { lang, t } from "../i18n";
import { falloDeRed, probar, respuesta, sinConexion } from "../conexion";
import type { MemberRole } from "./acceso";

// The signed-in person, set once when the app loads (switching organization
// reloads the page). Pages read it to show what the person may use.
/** Who is signed in, for the pages: operator, role, and whether rendimiento runs on a cluster (not on a computer). */
export const session: { operator: boolean; role: MemberRole; cluster: boolean; mercado: boolean; buzon: boolean; appPrefix: string; uso: boolean; demo: boolean } = { operator: false, role: "guest", cluster: false, mercado: false, buzon: false, appPrefix: "", uso: false, demo: false };

/** When the person's day began, for "today" (the server's otherwise is the last 24 hours). */
export const hoy = () => {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  return encodeURIComponent(d.toISOString().replace(/\.\d{3}Z$/, "Z"));
};

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

/** One piece of a file, sent as it is (the mirror of OSV's dumps, encargo 169): no JSON around it. */
export async function enviarPieza(path: string, pieza: Blob): Promise<void> {
  if (sinConexion() && !(await probar(2500))) throw new ApiError(0, t("Without a connection: nothing was sent. Try again when it is back."));
  const res = await fetch(path, {
    method: "PUT",
    headers: { "Accept-Language": lang, "Content-Type": "application/octet-stream" },
    body: pieza,
    credentials: "same-origin",
  }).catch((e: unknown) => {
    if (!(e instanceof DOMException && e.name === "AbortError")) falloDeRed();
    throw e;
  });
  respuesta(res);
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, msg);
  }
}

/**
 * Calls the API in the reader's language; an error answer becomes an ApiError with the server's message.
 */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  // Without a connection an order is not sent, and never kept to leave later (conexion.ts).
  if (method !== "GET" && sinConexion() && !(await probar(2500))) throw new ApiError(0, t("Without a connection: nothing was sent. Try again when it is back."));
  const res = await fetch(path, {
    method,
    headers: { "Accept-Language": lang, ...(body !== undefined ? { "Content-Type": "application/json" } : {}) },
    body: body !== undefined ? JSON.stringify(body) : undefined,
    credentials: "same-origin",
  }).catch((e: unknown) => {
    if (!(e instanceof DOMException && e.name === "AbortError")) falloDeRed(); // a call called off is not a lost connection
    throw e;
  });
  respuesta(res);
  if (!res.ok) {
    let msg = res.statusText;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  const type = res.headers.get("Content-Type") ?? "";
  return (type.includes("json") ? res.json() : res.text()) as Promise<T>;
}

/**
 * Subscribes to server-sent events; returns an unsubscribe function. The server drops events for a subscriber that is
 * behind, and a phone's browser drops the stream of a page in the background, so `reopened` is called each time the
 * stream opens again after the first (the browser reconnecting by itself, or a new stream when it gave up): the moment
 * to fetch the state again.
 */
export function subscribe(path: string, handlers: Record<string, (data: any) => void>, reopened?: () => void): () => void {
  let es: EventSource | undefined;
  let opened = false;
  let closed = false;
  let again: ReturnType<typeof setTimeout> | undefined;
  const open = () => {
    es = new EventSource(path, { withCredentials: true });
    for (const [type, fn] of Object.entries(handlers)) {
      es.addEventListener(type, (e) => fn(JSON.parse((e as MessageEvent).data)));
    }
    es.addEventListener("open", () => {
      if (opened) reopened?.();
      opened = true;
    });
    es.addEventListener("error", () => {
      // The browser retries by itself unless the stream is closed for good (a 5xx, say): then open a new one.
      if (es?.readyState === EventSource.CLOSED && !closed && !again) {
        again = setTimeout(() => { again = undefined; if (!closed) open(); }, 5000);
      }
    });
  };
  open();
  return () => {
    closed = true;
    if (again) clearTimeout(again);
    es?.close();
  };
}

/** How long ago a time was: "12s ago", "5m ago", "3h ago", "2d ago". */
export function timeAgo(iso?: string): string {
  if (!iso) return "";
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return t("{n}s ago", { n: Math.floor(s) });
  if (s < 3600) return t("{n}m ago", { n: Math.floor(s / 60) });
  if (s < 86400) return t("{n}h ago", { n: Math.floor(s / 3600) });
  return t("{n}d ago", { n: Math.floor(s / 86400) });
}

/** How long something took (until now if it has not ended): "45s" or "3m 12s". */
export function duration(start?: string, end?: string): string {
  if (!start) return "";
  const s = Math.round(((end ? new Date(end) : new Date()).getTime() - new Date(start).getTime()) / 1000);
  return s < 60 ? t("{s}s", { s }) : t("{m}m {s}s", { m: Math.floor(s / 60), s: s % 60 });
}
