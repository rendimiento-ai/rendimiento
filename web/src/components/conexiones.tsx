import { useState } from "react";
import { envApi, session, timeAgo, type EnvCheck, type EnvProvider, type EnvReport, type EnvStatus } from "../api";
import { Ficha24, Ir24, Panel24, Pliegue24, Sello24, type Dib, type Tono } from "../cotija/Entorno24";
import { lang, t, tn } from "../i18n";
import { Forjas } from "./forjas";

// What the platform connects to, on the Environment page: who answers, and what can be done with each one.

export const tono24: Record<EnvStatus, Tono> = { ok: "ok", warning: "warn", missing: "bad", error: "bad" };
const label: Record<EnvStatus, string> = { ok: "OK", warning: "Attention", missing: "Missing", error: "Error" }; // translated where shown
export const rank: Record<EnvStatus, number> = { ok: 0, warning: 1, missing: 2, error: 3 };

/** The worse of some statuses (ok when there are none). */
function peor(...s: (EnvStatus | undefined)[]): EnvStatus {
  return s.reduce<EnvStatus>((a, b) => (b && rank[b] > rank[a] ? b : a), "ok");
}

/** Days from now until an instant (negative: it is past). */
const diasHasta = (when: string) => Math.floor((new Date(when).getTime() - Date.now()) / 86400000);

/** A key expires within the 30 days the page warns about (llaves.Aviso). */
const venceProximo = (when?: string) => !!when && diasHasta(when) < 30;

/** A check's page in the book, in the reader's language. */
export const libroDe = (guia: string) => (lang === "es" ? "https://aprende.rendimiento.ai/" : "https://learn.rendimiento.ai/") + guia;

/** The connection whose fold opens for each check (the «See» of what needs you). */
export const conexionDe: Record<string, string> = {
  github: "codigo", dns: "dns", "cert-manager": "certificados", "cluster-issuer": "certificados", certificates: "certificados",
  notifications: "correo", buildkit: "construccion", registry: "imagenes", backups: "respaldos", ai: "ia",
};

export interface Conexion {
  id: string;
  titulo: string;
  sub: string;
  status: EnvStatus;
  estado: string;
  off?: boolean;
  dibujo: Dib;
  color: Tono;
  checks: EnvCheck[];
  provider?: EnvProvider;
}

/** The services the platform talks to: where the code lives, DNS, certificates, email, the builder, the image registry, backups and AI. */
export function conexionesDe(r: EnvReport): Conexion[] {
  const ch = (id: string) => r.checks.find((c) => c.id === id);
  const prov = (slot: string) => r.providers.find((p) => p.slot === slot);
  const una = (...ids: string[]) => ids.map(ch).filter((c): c is EnvCheck => !!c);
  const estado = (s: EnvStatus, okText: string) => (s === "ok" ? okText : t(label[s]));
  const dnsP = prov("dns");
  const dnsS = peor(dnsP?.status, ch("dns")?.status);
  const certs = una("cert-manager", "cluster-issuer", "certificates");
  const certS = peor(...certs.map((c) => c.status));
  const fuente = prov("source");
  const ia = ch("ai");
  return [
    { id: "codigo", titulo: t("Code"), sub: fuente?.name ?? "—", status: peor(fuente?.status, ch("github")?.status), estado: estado(peor(fuente?.status, ch("github")?.status), t("Connected")), dibujo: "branch", color: "run", checks: una("github"), provider: fuente },
    {
      id: "dns", titulo: "DNS", sub: dnsP ? (dnsP.zones ? `${dnsP.name} · ${tn(dnsP.zones, "{n} zone", "{n} zones")}` : dnsP.name) : "—",
      status: venceProximo(dnsP?.expiresAt) && dnsS === "ok" ? "warning" : dnsS,
      estado: dnsP?.expiresAt && venceProximo(dnsP.expiresAt) ? t("Expires in {n} days", { n: Math.max(0, diasHasta(dnsP.expiresAt)) }) : dnsP?.active === "manual" ? t("By hand") : estado(dnsS, t("Works")),
      dibujo: "network", color: "ok", checks: una("dns"), provider: dnsP,
    },
    { id: "certificados", titulo: t("Certificates"), sub: tn(r.cluster.certificates ?? 0, "{n} certificate", "{n} certificates"), status: certS, estado: certS === "ok" ? t("All valid") : tn(r.cluster.certificatesBad ?? 0, "{n} needs attention", "{n} need attention"), dibujo: "shield", color: "warn", checks: certs },
    { id: "correo", titulo: t("Email"), sub: "Resend", status: ch("notifications")?.status ?? "ok", estado: estado(ch("notifications")?.status ?? "ok", t("Works")), dibujo: "mail", color: "wait", checks: una("notifications") },
    { id: "construccion", titulo: t("Building"), sub: "BuildKit", status: ch("buildkit")?.status ?? "ok", estado: estado(ch("buildkit")?.status ?? "ok", t("Ready to build")), dibujo: "box", color: "run", checks: una("buildkit", "build-namespace", "build-isolation") },
    { id: "imagenes", titulo: t("Images"), sub: prov("registry")?.name ?? "—", status: ch("registry")?.status ?? "ok", estado: estado(ch("registry")?.status ?? "ok", t("Answers")), dibujo: "layers", color: "ok", checks: una("registry") },
    { id: "respaldos", titulo: t("Backups"), sub: "Longhorn", status: peor(ch("backups")?.status, ch("backup-destination")?.status), estado: estado(peor(ch("backups")?.status, ch("backup-destination")?.status), t("Up to date")), dibujo: "database", color: "warn", checks: una("backups", "backup-destination", "storage") },
    { id: "ia", titulo: t("AI"), sub: t("Diagnosis and agents"), status: ia?.status ?? "ok", off: !ia || ia.off, estado: !ia || ia.off ? t("Not set up") : estado(ia.status, t("Answers")), dibujo: "bot", color: "wait", checks: una("ai") },
  ];
}

/** «Connections»: a fold per service. Open, it says what it sees, its checks, and what can be done there. */
export function Conexiones({ r, abierta, onSynced }: { r: EnvReport; abierta?: string; onSynced: () => void }) {
  const lista = conexionesDe(r);
  const puestas = lista.filter((c) => !c.off);
  const bien = puestas.filter((c) => c.status === "ok").length;
  return (
    <Panel24 id="entorno-conexiones" titulo={t("Connections")} lado={<Ficha24 tono={bien === puestas.length ? "ok" : "warn"}>{t("{ready} of {n}", { ready: bien, n: puestas.length })}</Ficha24>}>
      {lista.map((v) => (
        <Pliegue24 key={v.id} id={`conexion-${v.id}`} abierto={abierta === v.id}
          titulo={<span className="conexion-entorno24"><Sello24 tono={v.color} de={v.dibujo} /><span><b>{v.titulo}</b><small>{v.sub}</small></span></span>}
          lado={<Ficha24 tono={v.off ? "wait" : tono24[v.status]}>{v.estado}</Ficha24>}>
          {v.provider && <p>{v.provider.detail}</p>}
          {v.id === "dns" && r.ddns && <DynamicDNS ddns={r.ddns} onSynced={onSynced} />}
          {v.id === "codigo" && session.operator && <Forjas />}
          {v.checks.map((c) => <CheckRow key={c.id} c={c} />)}
          {!v.provider && v.checks.length === 0 && <p>{t("Nothing is known of it yet.")}</p>}
          <div className="acciones-entorno24">
            {v.id === "respaldos" && <Ir24 a="/environment?parte=respaldos">{t("See the backups")}</Ir24>}
            {session.operator && (v.id === "dns" || v.id === "correo" || v.id === "ia") && <Ir24 a={`/environment/llaves?llave=${v.id === "dns" ? "cloudflare" : v.id}`}>{t("Change its key")}</Ir24>}
            {v.id === "ia" && <Ir24 a="/ia">{t("The AI page")}</Ir24>}
          </div>
        </Pliegue24>
      ))}
    </Panel24>
  );
}

/** Dynamic DNS: the public IP the records follow, when it last changed, and a button to check it now. */
function DynamicDNS({ ddns, onSynced }: { ddns: NonNullable<EnvReport["ddns"]>; onSynced: () => void }) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string>();
  const sync = async () => {
    setBusy(true);
    setMsg(undefined);
    try {
      const res = await envApi.dnsSync();
      const n = res.updated?.length ?? 0;
      setMsg(res.changed ? tn(n, "IP changed to {ip}; {n} record updated", "IP changed to {ip}; {n} records updated", { ip: res.ip ?? "" })
        : n ? tn(n, "{n} record corrected", "{n} records corrected") : t("Still {ip}; nothing to update", { ip: res.ip ?? "" }));
      onSynced();
    } catch (e) {
      setMsg((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="env-more" style={{ margin: 0 }}>
      <div className="small"><strong>{t("Dynamic DNS")}</strong> · {t("public IP")} <span className="mono">{ddns.ip ?? t("unknown")}</span></div>
      <div className="small muted">
        {t("checked {when}", { when: timeAgo(ddns.checkedAt) })}{ddns.changedAt && ` · ${t("last change {when}", { when: timeAgo(ddns.changedAt) })}`}
      </div>
      {ddns.error && <div className="small" style={{ color: "var(--bad)" }}>{ddns.error}</div>}
      <div className="row" style={{ marginTop: 6 }}>
        <button onClick={sync} disabled={busy}>{busy ? t("Checking…") : t("Update now")}</button>
        {msg && <span className="small muted">{msg}</span>}
      </div>
      <div className="small muted" style={{ marginTop: 6 }}>
        {t("App records follow your IP automatically. To include a record you made by hand, add")} <code>rendimiento-ddns</code> {t("to its comment in Cloudflare.")}
      </div>
    </div>
  );
}

/**
 * One requirement: its status and summary; open (already open when it fails) it shows the details and how to fix it.
 */
export function CheckRow({ c }: { c: EnvCheck }) {
  const [open, setOpen] = useState(c.status !== "ok");
  const hasMore = (c.details?.length ?? 0) > 0 || !!c.fix || !!c.guide;
  return (
    <div className="env-check">
      <div className="row between" style={{ cursor: hasMore ? "pointer" : undefined }} onClick={() => hasMore && setOpen(!open)}>
        <div className="row" style={{ gap: 12, flexWrap: "nowrap", minWidth: 0 }}>
          <Ficha24 tono={c.off ? "wait" : tono24[c.status]}>{c.off ? t("Not set up") : t(label[c.status])}</Ficha24>
          <div style={{ minWidth: 0 }}>
            <div>
              <strong>{c.name}</strong>
              {c.version && <span className="mono small muted"> {c.version}</span>}
              {!c.required && <span className="small muted"> · {t("optional")}</span>}
            </div>
            <div className="small muted">{c.summary}</div>
          </div>
        </div>
        <div className="row" style={{ gap: 8, flexWrap: "nowrap" }}>
          {c.id === "notifications" && c.status === "ok" && <TestEmail />}
          {hasMore && <button className="abre-entorno24" aria-expanded={open} aria-label={t("Details of {name}", { name: c.name })} onClick={(e) => { e.stopPropagation(); setOpen(!open); }}>{open ? "−" : "+"}</button>}
        </div>
      </div>
      {open && hasMore && (
        <div className="env-more">
          {c.details?.map((d) => <div key={d} className="small">• {d}</div>)}
          {c.fix && c.status !== "ok" && (
            <div style={{ marginTop: 8 }}>
              <div className="small muted">{t("How to fix")}</div>
              <pre className="file" style={{ whiteSpace: "pre-wrap" }}>{c.fix}</pre>
            </div>
          )}
          {c.guide && <div className="small" style={{ marginTop: 8 }}><a href={libroDe(c.guide)} target="_blank" rel="noreferrer">{t("In the book")}</a></div>}
        </div>
      )}
    </div>
  );
}

/** Sends a sample notification now, and says what happened. */
function TestEmail() {
  const [state, setState] = useState<"idle" | "sending" | "sent" | string>("idle");
  const send = async (e: React.MouseEvent) => {
    e.stopPropagation();
    setState("sending");
    try {
      const r = await envApi.testEmail();
      setState(t("sent to {to}", { to: r.to.join(", ") }));
    } catch (err) {
      setState(t("failed: {msg}", { msg: (err as Error).message }));
    }
  };
  return (
    <>
      {state !== "idle" && state !== "sending" && <span className="small muted">{state}</span>}
      <button disabled={state === "sending"} onClick={send}>{state === "sending" ? t("Sending…") : t("Send test email")}</button>
    </>
  );
}

