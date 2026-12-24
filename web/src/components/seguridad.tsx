// The security review of each run (encargo 167, Seguridad 2): its findings, each with its OWASP Top 10 category, its
// severity, why, its evidence (a secret only masked) and how to fix it; what it looked at and what it could not. A
// critical advisory or a secret stops the deploy: a person lets it through, saying why (kept with who and when, like a
// retention), and the run goes again. Each finding offers «Send an agent to fix it» with its cost, on its own branch.
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api, dollars, timeAgo, type App, type ClaseHallazgo, type Gravedad, type HallazgoSeguridad as Hallazgo, type PaseSeguridad, type Run, type SeguridadVista } from "../api";
import { ErrorBox } from "./ui";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { mayActOnCopies } from "./copias";
import { FiltroGravedad, Gravedad1, gravedadTexto } from "./filtro-gravedad";
import { agrupar, type GrupoHallazgos } from "./seguridad-grupos";

/** The OWASP Top 10 (2021) categories by id, as OWASP names them. */
const owaspNombre: Record<string, string> = {
  "A01:2021": "Broken Access Control",
  "A02:2021": "Cryptographic Failures",
  "A03:2021": "Injection",
  "A04:2021": "Insecure Design",
  "A05:2021": "Security Misconfiguration",
  "A06:2021": "Vulnerable and Outdated Components",
  "A07:2021": "Identification and Authentication Failures",
  "A08:2021": "Software and Data Integrity Failures",
  "A09:2021": "Security Logging and Monitoring Failures",
  "A10:2021": "Server-Side Request Forgery",
};

/** Where a finding was seen: the request to the running copy, file:line, or package@version. */
function donde(h: Hallazgo): string {
  const e = h.evidencia;
  if (e.peticion) return e.peticion;
  if (e.archivo && e.linea) return `${e.archivo}:${e.linea}`;
  if (e.paquete) return `${e.paquete}@${e.version ?? ""}`;
  return e.archivo ?? "";
}

type RunReviewProps = { run: Run; app?: App; name: string };

export function SeguridadDeRun(props: RunReviewProps) {
  const { run } = props;
  if (run.status === "queued" || run.status === "running") {
    return <p className="small muted" id="seguridad">{t("Security review pending.")}</p>;
  }
  return <RunReview key={run.id + "/" + (run.retries ?? 0)} {...props} />;
}

function RunReview({ run, app, name }: RunReviewProps) {
  const [vista, setVista] = useState<SeguridadVista>();
  const [failed, setFailed] = useState(false);
  const [vuelta, setVuelta] = useState(0);
  const retry = () => {
    setFailed(false);
    setVista(undefined);
    setVuelta(n => n + 1);
  };
  useEffect(() => {
    let vivo = true;
    api.seguridadDeRun(run.id).then(
      v => {
        if (!vivo) return;
        if (v.runId !== run.id) setFailed(true);
        else setVista(v);
      },
      () => { if (vivo) setFailed(true); },
    );
    return () => { vivo = false; };
  }, [run.id, vuelta]);
  if (failed) return (
    <section className="seguridad alert warn" id="seguridad">
      <p role="alert">{t("Could not load the security review for run #{n}.", { n: run.id })}</p>
      <button type="button" onClick={retry}>{t("Try again")}</button>
    </section>
  );
  if (!vista) return <p className="small muted" role="status" id="seguridad">{t("Loading the security review…")}</p>;
  const rev = vista.revision;
  if (!rev) return <p className="small muted" id="seguridad">{t("There is no security review on record for this run.")}</p>;
  const hallazgos = rev.hallazgos ?? [];
  if (!rev.detenida && hallazgos.length === 0 && !(rev.noRevisado ?? []).length) {
    return <p className="small muted seguridad-limpia" id="seguridad">{t("Security review: nothing found.")} <Revisado revisado={rev.revisado} /></p>;
  }
  // Letting a deploy through deploys it: an administrator's; a branch's, whoever may merge.
  const puede = !!app && (run.deploy ? app.role === "admin" : mayActOnCopies(app));
  return (
    <section className={`seguridad ${rev.detenida ? "alert bad" : "card"}`} id="seguridad" aria-labelledby="seguridad-titulo">
      <h2 id="seguridad-titulo">{rev.detenida ? (run.deploy ? t("The security review stopped the deploy") : t("The security review stops this branch")) : t("Security review")}</h2>
      {rev.detenida && (
        <p className="small" style={{ margin: 0 }}>
          {t("A critical vulnerability or a secret in the code stops it. Fix it on a branch, or let it through saying why: it stays written, with who and when.")}
        </p>
      )}
      <Hallazgos hallazgos={hallazgos} vista={vista} app={app} name={name} runId={run.id} />
      <NoRevisado lista={rev.noRevisado} />
      <Revisado revisado={rev.revisado} />
      {rev.detenida && puede && <DejarPasar name={name} runId={run.id} deploy={run.deploy} onHecho={retry} />}
      {rev.detenida && !puede && app && (
        <p className="small muted">{run.deploy ? t("An administrator of the app can let it through.") : t("A person who may merge can let it through.")}</p>
      )}
    </section>
  );
}

/**
 * The security review of the branch's running copy (encargo 168, Seguridad 3): what anyone could see of it from
 * outside, with GET and OPTIONS only (headers, TLS, what answers without signing in, cookies, errors, CORS). A critical
 * finding (an open .env, a debugger) keeps the branch from merging by itself; a pass, saying why, lets it.
 */
export function SeguridadDeCopia({ run, app, name, onHecho }: { run: Run; app?: App; name: string; onHecho: () => void }) {
  const rev = run.dry?.copy?.seguridad;
  if (!rev) return null;
  const hallazgos = rev.hallazgos ?? [];
  const vista: SeguridadVista = { revision: rev, pases: [], costos: {} };
  const puede = !!app && mayActOnCopies(app);
  if (!rev.detenida && hallazgos.length === 0 && !(rev.noRevisado ?? []).length) {
    return <p className="small muted seguridad-limpia" id="seguridad-copia">{t("Security review of the running copy: nothing found.")} <Revisado revisado={rev.revisado} /></p>;
  }
  return (
    <section className={`seguridad ${rev.detenida ? "alert bad" : "card"}`} id="seguridad-copia" aria-labelledby="seguridad-copia-titulo">
      <h2 id="seguridad-copia-titulo">{rev.detenida ? t("The security review of the running copy stops this branch") : t("Security review of the running copy")}</h2>
      <p className="small" style={{ margin: 0 }}>
        {rev.detenida
          ? t("Anyone could see this at the copy's address without signing in. Fix it on the branch, or let it through saying why: it stays written, with who and when.")
          : t("What anyone could see of the copy from outside, with requests that only read. It only warns.")}
      </p>
      <Hallazgos hallazgos={hallazgos} vista={vista} app={app} name={name} runId={run.id} />
      <NoRevisado lista={rev.noRevisado} />
      <Revisado revisado={rev.revisado} />
      {rev.detenida && puede && <DejarPasar name={name} runId={run.id} deploy={false} copia onHecho={onHecho} />}
      {rev.detenida && !puede && app && <p className="small muted">{t("A person who may merge can let it through.")}</p>}
    </section>
  );
}

/** The app's security section: the newest review of its default branch, and every pass, lifted ones too. */
export function SeguridadApp({ app, name }: { app: App; name: string }) {
  const [vista, setVista] = useState<SeguridadVista>();
  const [vuelta, setVuelta] = useState(0);
  useEffect(() => {
    let vivo = true;
    api.seguridad(name).then((v) => vivo && setVista(v), () => {});
    return () => {
      vivo = false;
    };
  }, [name, vuelta]);
  const rev = vista?.revision;
  if (!vista || (!rev && vista.pases.length === 0)) return null;
  const hallazgos = rev?.hallazgos ?? [];
  return (
    <section className={`seguridad card${rev?.detenida ? " seguridad-detenida" : ""}`} aria-labelledby="seguridad-app">
      <div className="row between">
        <h3 id="seguridad-app" style={{ margin: 0 }}>{t("Security")}</h3>
        {rev && vista.runId ? <a className="small" href={`/apps/${name}/runs/${vista.runId}#seguridad`}>{t("run #{n}, {when}", { n: vista.runId, when: timeAgo(rev.cuando) })}</a> : null}
      </div>
      {rev?.detenida && <div className="alert bad small">{t("The deploy is stopped: fix what stops it, or let it through on the run's page saying why.")}</div>}
      {rev && hallazgos.length === 0 && <p className="small muted" style={{ margin: 0 }}>{t("Security review: nothing found.")}</p>}
      {rev && <Hallazgos hallazgos={hallazgos} vista={vista} app={app} name={name} runId={vista.runId} />}
      {rev && <NoRevisado lista={rev.noRevisado} />}
      {rev && <Revisado revisado={rev.revisado} />}
      <Pases pases={vista.pases} app={app} name={name} onCambio={() => setVuelta((n) => n + 1)} />
    </section>
  );
}

/** How many groups show before «Show the other N». */
const VISIBLES = 8;

/**
 * The findings, put together by what fixes them (seguridad-grupos.ts): what stops the deploy first and open, then the
 * rest one line per change, the worst first, and what a person let through folded at the end.
 */
function Hallazgos({ hallazgos, vista, app, name, runId }: { hallazgos: Hallazgo[]; vista: SeguridadVista; app?: App; name: string; runId?: number }) {
  const [solo, setSolo] = useState<Gravedad | "">("");
  const [todos, setTodos] = useState(false);
  if (hallazgos.length === 0) return null;
  const vivos = hallazgos.filter((h) => !h.pase), pasados = hallazgos.filter((h) => h.pase);
  const elegida = vivos.some((h) => h.gravedad === solo) ? solo : "";
  const de = (l: Hallazgo[]) => agrupar(l.filter((h) => !elegida || h.gravedad === elegida));
  const frenan = de(vivos.filter((h) => h.detiene)), resto = de(vivos.filter((h) => !h.detiene));
  const cambios = agrupar(vivos).length;
  const fila = (g: GrupoHallazgos, abierto = false) => <Grupo key={g.clave} g={g} abierto={abierto} vista={vista} app={app} name={name} runId={runId} />;
  return (
    <div className="seg-hallazgos">
      {vivos.length > 1 && (
        <p className="seg-resumen">
          {cambios < vivos.length
            ? t("{n} findings, that {m} changes fix.", { n: vivos.length, m: cambios })
            : t("{n} findings.", { n: vivos.length })}{" "}
          {!vivos.some((h) => h.detiene) && <span className="muted">{t("None stops the deploy.")}</span>}
        </p>
      )}
      <FiltroGravedad lista={vivos} value={elegida} onChange={(g) => { setSolo(g); setTodos(false); }} />
      {frenan.length > 0 && (
        <div className="seg-parte frena">
          <h4>{t("First: this stops the deploy")}</h4>
          <ul className="seg-grupos">{frenan.map((g) => fila(g, frenan.length === 1))}</ul>
        </div>
      )}
      {resto.length > 0 && (
        <div className="seg-parte">
          <h4>{frenan.length > 0 ? t("Then: what to fix when you can") : t("What to fix, the worst first")}</h4>
          <ul className="seg-grupos">{(todos ? resto : resto.slice(0, VISIBLES)).map((g) => fila(g, vivos.length === 1))}</ul>
          {!todos && resto.length > VISIBLES && <button type="button" className="et-boton" onClick={() => setTodos(true)}>{t("Show the other {n}", { n: resto.length - VISIBLES })}</button>}
        </div>
      )}
      {pasados.length > 0 && (
        <details className="seg-pasados">
          <summary>{tn(pasados.length, "One that a person let through", "{n} that a person let through")}</summary>
          <ul className="seg-grupos">{agrupar(pasados).map((g) => fila(g))}</ul>
        </details>
      )}
    </div>
  );
}

/** What a group is, in a line: the package, the file with its secrets, or the finding itself. */
function tituloDe(g: GrupoHallazgos): string {
  if (g.paquete) return g.paquete;
  return g.lista.length > 1 ? tn(g.lista.length, "{n} secret in {file}", "{n} secrets in {file}", { file: g.archivo ?? "" }) : g.lista[0].title;
}

/** What to do about a group, in a line. */
function queHacer(g: GrupoHallazgos): string {
  if (!g.paquete) return g.lista[0].clase === "secreto" ? t("Revoke it and take it out of the code") : donde(g.lista[0]);
  if (!g.arreglo) return g.lista[0].fix;
  return g.lista.length > 1 ? t("Update to {v}: it fixes the {n}", { v: g.arreglo, n: g.lista.length }) : t("Update to {v}", { v: g.arreglo });
}

function Grupo({ g, abierto, vista, app, name, runId }: { g: GrupoHallazgos; abierto: boolean; vista: SeguridadVista; app?: App; name: string; runId?: number }) {
  return (
    <li>
      <details className="seg-grupo" open={abierto || undefined}>
        <summary>
          <Gravedad1 g={g.gravedad} />
          <span className="seg-que">
            <strong>{tituloDe(g)}</strong>{g.version && <code>{g.version}</code>}
            <span className="small">{queHacer(g)}</span>
            {g.paquete && g.archivo && <span className="small muted">{g.archivo}</span>}
          </span>
          {g.lista.length > 1 && <span className="seg-cuantos" title={t("{n} findings.", { n: g.lista.length })}>{g.lista.length}</span>}
        </summary>
        <div className="seg-dentro">
          <Mandar g={g} costo={vista.costos[g.lista[0].clase as ClaseHallazgo]} app={app} name={name} runId={runId} />
          <ul className="seg-detalle">{g.lista.map((h) => <Detalle key={h.huella} h={h} solo={g.lista.length === 1} />)}</ul>
        </div>
      </details>
    </li>
  );
}

/** «Send an agent to fix it»: one encargo for the whole group. */
function Mandar({ g, costo, app, name, runId }: { g: GrupoHallazgos; costo?: number; app?: App; name: string; runId?: number }) {
  const navigate = useNavigate();
  const conexion = useConexion();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  if (!app || !mayActOnCopies(app)) return null;
  const h = g.lista[0], secreto = h.clase === "secreto";
  const mandar = () => {
    setBusy(true);
    setError(undefined);
    // The detail an agent needs, never the secret itself: only where it is.
    const body = [
      t("The security review of run #{n} found this in {app}:", { n: runId ?? 0, app: name }),
      ...g.lista.map((x) => {
        const w = donde(x);
        return `- ${x.owasp} ${owaspNombre[x.owasp] ?? ""} · ${t(gravedadTexto[x.gravedad])} · ${x.title}${w ? ` · ${w}` : ""}${x.evidencia.aviso ? ` (${x.evidencia.aviso})` : ""}`;
      }),
      g.lista.length === 1 ? h.reason : "",
      `${t("How to fix it")}: ${g.paquete && g.arreglo ? t("update {package} to {v} or later{file}.", { package: g.paquete, v: g.arreglo, file: g.archivo ? ` (${g.archivo})` : "" }) : h.fix}`,
      secreto ? t("Revoking the secret and making a new one is the person's: take it out of the code, load it from a secret, and say in the delivery that it must be revoked.") : "",
      t("Fix it on a branch, test it there and hand it over with the link: a person merges it."),
    ].filter(Boolean).join("\n");
    const title = t("Fix a security finding in {app}: {title}", { app: name, title: g.paquete && g.arreglo ? `${g.paquete} → ${g.arreglo}` : tituloDe(g) });
    api.createEncargo({ title: title.length > 200 ? title.slice(0, 199) + "…" : title, body, app: name })
      .then((e) => navigate(`/ruta?tab=encargos#encargo-${e.id}`), (e) => { setBusy(false); setError(e); });
  };
  return (
    <div>
      <button type="button" className="et-boton chico" title={t("Creates an encargo for an agent to take: it fixes it on its branch, and a person merges it")} {...apagado(conexion, busy)} onClick={mandar}>
        {busy ? t("Sending…") : costo ? t("Send an agent to fix it · ~{cost}", { cost: dollars(costo) }) : t("Send an agent to fix it")}
      </button>
      {error !== undefined && <ErrorBox error={error} />}
    </div>
  );
}

/** One finding with its reason, its evidence and its fix. */
function Detalle({ h, solo }: { h: Hallazgo; solo: boolean }) {
  const where = donde(h);
  return (
    <li>
      <div className="seg-detalle-que">{!solo && <Gravedad1 g={h.gravedad} />}<strong>{h.title}</strong></div>
      <div className="small">{h.reason}</div>
      {(where || h.evidencia.muestra || h.evidencia.respuesta) && (
        <div className="small muted">
          {where && <code>{where}</code>}{h.evidencia.respuesta && <> → <code>{h.evidencia.respuesta}</code></>}{h.evidencia.aviso && <> · {h.evidencia.aviso}</>}{h.evidencia.espejo && <> · {t("checked against the mirror of {date}", { date: h.evidencia.espejo })}</>}{h.evidencia.muestra && <> · <code>{h.evidencia.muestra}</code></>}
        </div>
      )}
      <div className="small"><strong>{t("How to fix it")}:</strong> {h.fix}</div>
      <div className="small muted">{h.owasp} {owaspNombre[h.owasp]}</div>
      {h.pase && <div className="small muted">{t("Let through by {who} {when}: {why}", { who: h.pase.por, when: timeAgo(h.pase.cuando), why: h.pase.reason })}</div>}
    </li>
  );
}

function NoRevisado({ lista }: { lista?: string[] | null }) {
  if (!lista?.length) return null;
  return (
    <div className="alert warn small">
      <strong>{t("Not looked at")}:</strong>
      <ul style={{ margin: "4px 0 0", paddingLeft: 18 }}>{lista.map((x) => <li key={x}>{x}</li>)}</ul>
    </div>
  );
}

function Revisado({ revisado }: { revisado?: string[] | null }) {
  if (!revisado?.length) return null;
  return <span className="small muted">{t("Looked at: {list}.", { list: revisado.join("; ") })}</span>;
}

/** Lets what stops the run through, saying why: the run goes again, and deploys. */
function DejarPasar({ name, runId, deploy, onHecho, copia }: { name: string; runId: number; deploy: boolean; onHecho: () => void; copia?: boolean }) {
  const conexion = useConexion();
  const [abierta, setAbierta] = useState(false);
  const [razon, setRazon] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [nota, setNota] = useState("");
  const dejar = async () => {
    setBusy(true);
    setError(undefined);
    try {
      const r = await api.dejarPasar(name, { runId, razon: razon.trim() });
      setNota(r.note ?? (r.run ? (deploy ? t("Let through: the run goes again, and deploys.") : t("Let through: the run goes again.")) : copia ? t("Let through: the copy passes, and the branch may be merged.") : t("Let through.")));
      onHecho();
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  if (nota) return <div className="small">{nota}</div>;
  if (!abierta) {
    return <div><button type="button" onClick={() => setAbierta(true)}>{t("Let it through")}</button></div>;
  }
  return (
    <div className="seguridad-pase">
      <label className="small">
        {t("Why it may pass (it stays written, with your name)")}
        <textarea value={razon} maxLength={2000} rows={2} onChange={(e) => setRazon(e.target.value)} autoFocus />
      </label>
      <div className="row" style={{ gap: 8 }}>
        <button type="button" className="primary" {...apagado(conexion, busy || !razon.trim())} onClick={dejar}>
          {busy ? t("Saving…") : deploy && !copia ? t("Let it through and deploy") : t("Let it through")}
        </button>
        <button type="button" className="link" onClick={() => setAbierta(false)}>{t("Cancel")}</button>
      </div>
      {error !== undefined && <ErrorBox error={error} />}
    </div>
  );
}

/** The app's passes: live ones can be lifted (the finding stops again); lifted ones say who and when. */
function Pases({ pases, app, name, onCambio }: { pases: PaseSeguridad[]; app: App; name: string; onCambio: () => void }) {
  const conexion = useConexion();
  const [busy, setBusy] = useState(0);
  const [error, setError] = useState<unknown>();
  if (pases.length === 0) return null;
  const levantar = (id: number) => {
    setBusy(id);
    setError(undefined);
    api.levantarPase(name, id).then(onCambio, setError).finally(() => setBusy(0));
  };
  return (
    <details className="seguridad-pases">
      <summary className="small">{tn(pases.length, "{n} pass", "{n} passes")}</summary>
      <ul className="small">
        {pases.map((p) => (
          <li key={p.id}>
            <strong>{p.titulo}</strong> · {t("{who}, {when}: {why}", { who: p.por, when: timeAgo(p.cuando), why: p.reason })}
            {p.levantado ? <span className="muted"> · {t("lifted by {who} {when}", { who: p.levantadoPor ?? "", when: timeAgo(p.levantado) })}</span>
              : mayActOnCopies(app) && <> · <button type="button" className="link" {...apagado(conexion, busy === p.id)} onClick={() => levantar(p.id)}>{t("Lift")}</button></>}
          </li>
        ))}
      </ul>
      {error !== undefined && <ErrorBox error={error} />}
    </details>
  );
}
