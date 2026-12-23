import { useState } from "react";
import { api, session, timeAgo, type App, type CorreAdopcion, type CorreAjeno, type CorreAmbiente, type CorreAviso, type CorreEnServidor, type CorreSuelto, type CorreVista } from "../api";
import { locale, t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { ErrorBox, usePoll } from "./ui";

// «What runs there» (encargo 162): read only, what runs where each environment deploys beside what git describes.
// In a cluster, the objects in the app's namespaces that no file describes, with «Adopt into the project»; on a
// computer, the containers of no project, with «Adopt or remove» (removing asks for the name, typed). Below, what asks
// for attention: versions with security advisories, the cluster's certificate and what the environments use. It never
// shows a secret, and nothing changes without a click.

const ADOPTABLES = new Set(["CronJob", "Deployment", "Container"]);

const nivelBadge: Record<string, string> = { ok: "ok", atencion: "warn", urgente: "bad" };

/** The section, under the app's environments. */
export function LoQueCorre({ app, role }: { app: App; role: string }) {
  const { data, error, reload } = usePoll(() => api.corre(app.name), [app.name], 30000);
  const writer = role === "admin" || role === "collaborator";
  if (!data && !error) return null;
  if (data && data.donde === "") return null;
  return (
    <section className="card stack" style={{ gap: 10, marginBottom: 16 }} aria-labelledby="lo-que-corre">
      <div className="stack" style={{ gap: 2 }}>
        <h3 id="lo-que-corre" style={{ margin: 0 }}>{t("What runs there")}</h3>
        <span className="small muted">
          {data?.donde === "computer"
            ? t("From this computer's container engine.")
            : t("From the cluster, read only: what runs, what is not in git and what asks for attention.")}
        </span>
      </div>
      <ErrorBox error={error} />
      {data && <Contenido app={app} v={data} writer={writer} done={reload} />}
    </section>
  );
}

function Contenido({ app, v, writer, done }: { app: App; v: CorreVista; writer: boolean; done: () => void }) {
  const abiertas = new Map((v.adopciones ?? []).map((a) => [`${a.ambiente}/${a.tipo}/${a.nombre}`, a]));
  const ajenos = (v.ambientes ?? []).flatMap((a) => (a.ajenos ?? []).map((x) => ({ amb: a.ambiente, espacio: a.espacio ?? "", x })));
  const usos = (v.ambientes ?? []).filter((a) => a.uso);
  return (
    <div className="stack" style={{ gap: 8 }}>
      <SinLeer ambientes={v.ambientes ?? []} />
      {v.donde === "cluster" && ajenos.length === 0 && !(v.ambientes ?? []).some((a) => a.sinLeer?.length) && (
        <div className="small"><span className="badge ok">{t("all in git")}</span> {t("Everything in the app's namespaces is described by a file in git.")}</div>
      )}
      {ajenos.map(({ amb, espacio, x }) => (
        <FilaAjeno key={`${amb}/${x.tipo}/${x.nombre}`} app={app} ambiente={amb} espacio={espacio} x={x} abierta={abiertas.get(`${amb}/${x.tipo}/${x.nombre}`)} writer={writer} done={done} />
      ))}
      {v.donde === "computer" && (v.sueltos?.length ?? 0) === 0 && (
        <div className="small"><span className="badge ok">{t("all in a project")}</span> {t("Every container on this computer belongs to a project.")}</div>
      )}
      {v.sueltos?.map((s) => (
        <FilaSuelto key={s.nombre} app={app} s={s} abierta={abiertas.get(`/Container/${s.nombre}`)} writer={writer} done={done} />
      ))}
      {v.servidores?.map((s) => <EnServidor key={s.servidor} app={app} s={s} abiertas={abiertas} writer={writer} done={done} />)}
      {v.avisos?.map((a, i) => <FilaAviso key={i} a={a} />)}
      {usos.map((a) => (
        <div key={a.ambiente} className="row" style={{ gap: 8, alignItems: "baseline", flexWrap: "wrap" }}>
          <span className={`badge ${Math.max(a.uso!.pctCpu, a.uso!.pctMemoria) >= 80 ? "warn" : "ok"}`}>{t("use")}</span>
          <span className="small">
            {t("{env}: its pods ask for {cpu} CPU ({pc}% of the cluster) and {mem} of memory ({pm}%).", { env: a.ambiente, cpu: a.uso!.cpu, pc: a.uso!.pctCpu, mem: a.uso!.memoria, pm: a.uso!.pctMemoria })}
          </span>
        </div>
      ))}
      {v.notas?.map((n) => <span key={n} className="small muted">{n}</span>)}
    </div>
  );
}

/** The kinds that could not be read, once each and in words: which ones the cluster refuses and who fixes it, and which
 * ones failed for now. Without it an empty list would say that everything is in git. */
function SinLeer({ ambientes }: { ambientes: CorreAmbiente[] }) {
  const todos = ambientes.flatMap((a) => a.sinLeer ?? []);
  const vedados = [...new Set(todos.filter((s) => s.permiso).map((s) => s.tipo))];
  const fallidos = new Map(todos.filter((s) => !s.permiso).map((s) => [s.tipo, s.error ?? ""]));
  return (
    <>
      {vedados.length > 0 && (
        <div className="stack" style={{ gap: 4 }}>
          <span>
            <span className="badge warn">{t("permission missing")}</span>{" "}
            {t("rendimiento does not have the cluster's permission to list: {kinds}. If any was made outside git, it does not show here; the rest does.", { kinds: vedados.join(", ") })}
          </span>
          <span className="small muted">
            {t("Whoever administers the platform gives it by applying its permissions again: with {make}, or with {helm} if it was installed with the chart. Nothing else stops working meanwhile.", { make: "make deploy", helm: "helm upgrade" })}
          </span>
        </div>
      )}
      {[...fallidos].map(([tipo, error]) => (
        <span key={tipo} className="small">
          <span className="badge warn">{t("not read")}</span>{" "}
          {t("{kind}: could not be read this time ({error}). It is tried again by itself.", { kind: tipo, error })}
        </span>
      ))}
    </>
  );
}

/** What runs on a server of one's own the app's environments run on (encargo 163): its containers of no project, which
 * can be described in the project, and its systemd services, which are shown. */
function EnServidor({ app, s, abiertas, writer, done }: { app: App; s: CorreEnServidor; abiertas: Map<string, CorreAdopcion>; writer: boolean; done: () => void }) {
  const amb = s.ambientes[0] ?? "";
  return (
    <div className="stack" style={{ gap: 6, borderTop: "1px solid var(--line, #e5ded2)", paddingTop: 8 }}>
      <span>
        <span className="badge">{t("server")}</span>{" "}
        {t("On the server {name}, where {envs} run:", { name: s.servidor, envs: s.ambientes.join(", ") })}
      </span>
      {s.error && <span className="small alert">{s.error}</span>}
      {!s.error && (s.sueltos?.length ?? 0) === 0 && (s.servicios?.length ?? 0) === 0 && (
        <span className="small"><span className="badge ok">{t("all in a project")}</span> {t("Everything that runs there belongs to a project.")}</span>
      )}
      {s.sueltos?.map((x) => (
        <FilaEnServidor key={x.nombre} app={app} amb={amb} x={x} abierta={abiertas.get(`${amb}/Container/${x.nombre}`)} writer={writer} done={done} />
      ))}
      {(s.servicios?.length ?? 0) > 0 && (
        <div className="stack" style={{ gap: 2 }}>
          <span className="small">{t("Its systemd services, outside git (rendimiento.yaml cannot describe them; they are shown):")}</span>
          <ul className="small" style={{ margin: 0 }}>
            {s.servicios!.map((svc) => (
              <li key={svc.nombre}>
                <span className="mono">{svc.nombre}</span>{svc.descripcion && <span className="muted"> · {svc.descripcion}</span>}
                {svc.paquete && <> · <span className="mono">{svc.paquete} {svc.version}</span></>} · {svc.estado}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function FilaEnServidor({ app, amb, x, abierta, writer, done }: { app: App; amb: string; x: CorreSuelto; abierta?: CorreAdopcion; writer: boolean; done: () => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const describir = async () => {
    setBusy(true);
    setErr(undefined);
    try {
      await api.adoptarCorre(app.name, amb, "Container", x.nombre);
      done();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="stack" style={{ gap: 4 }}>
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <span>
          <span className="badge warn">{t("outside git")}</span>{" "}
          {t("A container «{name}» that nobody describes.", { name: x.nombre })}
        </span>
        {writer && !abierta && (
          <button className="primary" {...apagado(conexion, busy)} onClick={() => void describir()}>{busy ? t("Opening the pull request…") : t("Describe it in the project")}</button>
        )}
      </div>
      <span className="small muted"><span className="mono">{x.imagen}</span> · {x.corriendo ? t("running") : x.estado || t("stopped")}</span>
      {abierta && <Adopcion a={abierta} />}
      <ErrorBox error={err} />
    </div>
  );
}

function Adopcion({ a }: { a: CorreAdopcion }) {
  return (
    <span className="small">
      {t("Being adopted:")} <a href={a.url} target="_blank" rel="noreferrer">{t("pull request #{n}", { n: a.numero })}</a>
      <span className="muted"> · {a.por} · {timeAgo(a.creada)}</span>
    </span>
  );
}

function FilaAjeno({ app, ambiente, espacio, x, abierta, writer, done }: { app: App; ambiente: string; espacio: string; x: CorreAjeno; abierta?: CorreAdopcion; writer: boolean; done: () => void }) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const adoptar = async () => {
    setBusy(true);
    setErr(undefined);
    try {
      await api.adoptarCorre(app.name, ambiente, x.tipo, x.nombre);
      done();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="stack" style={{ gap: 4, borderTop: "1px solid var(--line, #e5ded2)", paddingTop: 8 }}>
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <span>
          <span className="badge warn">{t("outside git")}</span>{" "}
          {t("A {kind} «{name}» in {ns} that no file describes.", { kind: x.tipo, name: x.nombre, ns: espacio })}
        </span>
        {writer && !abierta && ADOPTABLES.has(x.tipo) && (
          <button className="primary" {...apagado(conexion, busy)} onClick={adoptar}>{busy ? t("Opening the pull request…") : t("Adopt into the project")}</button>
        )}
      </div>
      <span className="small muted">
        {[x.detalle, x.imagenes?.join(", "), x.creado && t("made {when}", { when: timeAgo(x.creado) })].filter(Boolean).join(" · ")}
      </span>
      {!ADOPTABLES.has(x.tipo) && <span className="small muted">{t("rendimiento.yaml cannot describe this kind: keep it, or remove it from the cluster yourself.")}</span>}
      {abierta && <Adopcion a={abierta} />}
      <ErrorBox error={err} />
    </div>
  );
}

function FilaSuelto({ app, s, abierta, writer, done }: { app: App; s: CorreSuelto; abierta?: CorreAdopcion; writer: boolean; done: () => void }) {
  const [abierto, setAbierto] = useState(false);
  const [escrito, setEscrito] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const admin = session.role === "admin";
  const correr = async (f: () => Promise<unknown>) => {
    setBusy(true);
    setErr(undefined);
    try {
      await f();
      setAbierto(false);
      done();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="stack" style={{ gap: 4, borderTop: "1px solid var(--line, #e5ded2)", paddingTop: 8 }}>
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <span>
          <span className="badge warn">{t("no project")}</span>{" "}
          {t("A container «{name}» that nobody describes.", { name: s.nombre })}
        </span>
        {(writer || admin) && !abierta && (
          <button {...apagado(conexion, busy)} aria-expanded={abierto} onClick={() => setAbierto((a) => !a)}>{t("Adopt or remove")}</button>
        )}
      </div>
      <span className="small muted">
        <span className="mono">{s.imagen}</span> · {s.corriendo ? t("running") : s.estado || t("stopped")}
        {s.de && <> · {t("made for {app}, which no longer exists", { app: s.de })}</>}
      </span>
      {abierta && <Adopcion a={abierta} />}
      {abierto && (
        <div className="stack" style={{ gap: 8, padding: 8, background: "var(--surface-2, #FBF5EA)", borderRadius: 8 }}>
          {writer && (
            <div className="stack" style={{ gap: 4 }}>
              <span className="small">{t("Adopting opens a pull request that adds it to {app}'s rendimiento.yaml, with its image and port; its variables' values stay out. The container stays until you remove it.", { app: app.name })}</span>
              <button className="primary" {...apagado(conexion, busy)} onClick={() => correr(() => api.adoptarCorre(app.name, "", "Container", s.nombre))}>{t("Adopt into {app}", { app: app.name })}</button>
            </div>
          )}
          {admin && (
            <div className="stack" style={{ gap: 4 }}>
              <label className="small" htmlFor={`quitar-${s.nombre}`}>{t("To remove it with its volumes, type its name, {name}:", { name: s.nombre })}</label>
              <div className="row" style={{ gap: 8 }}>
                <input id={`quitar-${s.nombre}`} className="mono" value={escrito} onChange={(e) => setEscrito(e.target.value)} autoComplete="off" spellCheck={false} />
                <button className="danger" {...apagado(conexion, busy || escrito !== s.nombre)} onClick={() => correr(() => api.quitarSuelto(s.nombre, escrito))}>{t("Remove")}</button>
              </div>
            </div>
          )}
        </div>
      )}
      <ErrorBox error={err} />
    </div>
  );
}

function FilaAviso({ a }: { a: CorreAviso }) {
  const [pasos, setPasos] = useState(false);
  if (a.tipo === "certificado") {
    const fecha = a.vence ? new Date(a.vence).toLocaleDateString(locale, { year: "numeric", month: "long", day: "numeric" }) : "";
    return (
      <div className="stack" style={{ gap: 4 }}>
        <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
          <span>
            <span className={`badge ${nivelBadge[a.nivel]}`}>{t("certificate")}</span>{" "}
            {a.vence && new Date(a.vence).getTime() <= Date.now()
              ? t("The cluster's certificate expired on {date}.", { date: fecha })
              : tn(a.dias ?? 0, "The cluster's certificate expires on {date}, in {n} day.", "The cluster's certificate expires on {date}, in {n} days.", { date: fecha })}
          </span>
          {a.k3s && a.nivel !== "ok" && <button aria-expanded={pasos} onClick={() => setPasos((p) => !p)}>{t("How to renew it")}</button>}
        </div>
        {pasos && (
          <ol className="small" style={{ margin: 0 }}>
            <li>{t("On the control plane, see the dates:")} <code>sudo k3s certificate check</code></li>
            <li>{t("Restart k3s; it renews what expires within 120 days (90 before its May 2025 releases):")} <code>sudo systemctl restart k3s</code></li>
            <li>{t("Copy the kubeconfig again:")} <code>{"sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config"}</code></li>
          </ol>
        )}
      </div>
    );
  }
  if (a.tipo === "sin-revisar") {
    if (a.motivo === "propias") {
      return <span className="small muted">{tn(a.propias ?? 0, "{n} image built by rendimiento: each run's security review looks at it.", "{n} images built by rendimiento: each run's security review looks at them.")}</span>;
    }
    const motivo: Record<string, string> = {
      "sin-version": t("its tag says no version"),
      consulta: t("OSV did not answer"),
      apagado: t("looking up advisories is off"),
      "sin-volcado": t("the mirror at home has no advisories for this system"),
    };
    if (a.motivo === "sistema") {
      return <span className="small muted">{t("{server}: the packages of its systemd services were not looked up (OSV does not name its system's packages).", { server: a.servidor ?? "" })}</span>;
    }
    if (a.servicio) {
      return (
        <span className="small muted">
          {t("{pkg} {version} (service {service} on {server}): not looked up ({why}).", { pkg: a.paquete ?? "", version: a.version ?? "", service: a.servicio, server: a.servidor ?? "", why: motivo[a.motivo ?? ""] ?? a.motivo ?? "" })}
        </span>
      );
    }
    return <span className="small muted">{t("{image}: not looked up ({why}).", { image: a.imagen ?? "", why: motivo[a.motivo ?? ""] ?? a.motivo ?? "" })}</span>;
  }
  const n = a.avisos?.length ?? 0;
  const pkg = { pkg: a.paquete ?? "", version: a.version ?? "", image: a.imagen ?? "", service: a.servicio ?? "", server: a.servidor ?? "" };
  let frase: string;
  if (a.servicio) {
    frase = n === 0
      ? t("{pkg} {version} (service {service} on {server}): no known advisories.", pkg)
      : tn(n, "{pkg} {version} (service {service} on {server}) has {n} advisory.", "{pkg} {version} (service {service} on {server}) has {n} advisories.", pkg);
  } else {
    frase = n === 0
      ? t("{pkg} {version} ({image}): no known advisories.", pkg)
      : tn(n, "{pkg} {version} ({image}) has {n} advisory.", "{pkg} {version} ({image}) has {n} advisories.", pkg);
  }
  return (
    <div className="stack" style={{ gap: 2 }}>
      <span>
        <span className={`badge ${nivelBadge[a.nivel]}`}>{t("security")}</span>{" "}
        {frase}
      </span>
      {n > 0 && (
        <span className="small muted">
          {a.avisos!.slice(0, 5).map((x) => `${x.id}${x.severidad ? ` (${x.severidad})` : ""}`).join(", ")}
          {n > 5 && ` …`}
          {a.ambientes?.length ? ` · ${a.ambientes.join(", ")}` : ""}
        </span>
      )}
    </div>
  );
}
