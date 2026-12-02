/**
 * Lo aprendido, a place of the Ruta (board 5 of the approved mock): what each part of rendimiento learned from what
 * happened, and what the person teaches it, as lessons «when this happens, do that». A person's lesson holds at once;
 * one a part or an agent proposed waits here for a yes («Yes, learn this»), and until then it only warns. Each lesson
 * says how many times it avoided something. Reading is everyone's; teaching and deciding are a collaborator's.
 */
import { Fragment, useState, type FormEvent, type ReactNode } from "react";
import { leccionesApi, session, timeAgo, type Leccion, type LeccionAccion, type LeccionEstado, type LeccionParte } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { EsqTarjetas } from "./esqueleto";
import { t, tn } from "../i18n";

/** Each part: its color and its drawing (stroke paths on a 24 grid). */
const partes: Record<LeccionParte, { color: string; dibujo: ReactNode }> = {
  construir: { color: "var(--cempasuchil)", dibujo: <><path d="M3 8l9-5 9 5v8l-9 5-9-5z" /><path d="M3 8l9 5 9-5M12 13v8" /></> },
  desplegar: { color: "var(--nopal)", dibujo: <path d="M13 2L4 14h7l-1 8 9-12h-7z" /> },
  pruebas: { color: "var(--rosa)", dibujo: <><path d="M5 12l4 4 10-10" /><path d="M5 20h14" /></> },
  infraestructura: { color: "var(--teja)", dibujo: <><rect x="6" y="6" width="12" height="12" rx="2" /><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4" /></> },
  problemas: { color: "var(--grana)", dibujo: <><path d="M12 3l10 18H2z" /><path d="M12 10v5M12 18h.01" /></> },
  agentes: { color: "var(--anil)", dibujo: <path d="M12 3l2 6 6 2-6 2-2 6-2-6-6-2 6-2z" /> },
};

export function parteNombre(p: LeccionParte): string {
  return { construir: t("Build"), desplegar: t("Deploy"), pruebas: t("Tests"), infraestructura: t("Infrastructure"), problemas: t("Problems"), agentes: t("Agents") }[p];
}

function accionNombre(a: LeccionAccion): string {
  return { avisar: t("warn"), esperar: t("wait"), recomendar: t("recommend"), "no-hacerlo": t("don't do it") }[a];
}

function Dibujo({ children, color = "currentColor", size = 18 }: { children: ReactNode; color?: string; size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{children}</svg>;
}

const foco = <><path d="M9 18h6M10 21h4" /><path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3z" /></>;

/** Where a lesson came from, in a few words. */
function deDonde(l: Leccion): string {
  const ref = l.origenRef ?? "";
  switch (l.origen) {
    case "ejecucion":
      return ref ? t("from run {n}", { n: ref }) : t("from a run");
    case "version":
      return ref ? t("from release {r}", { r: ref }) : t("from a release");
    case "diagnostico":
      return t("from a diagnosis");
    case "agente":
      return t("proposed by {who}", { who: l.autor });
    default:
      return "";
  }
}

/** Its state, as a seal. */
function Sello({ l }: { l: Leccion }) {
  if (l.estado === "por-confirmar") return <span className="lec-sello por-confirmar">{t("to confirm")}</span>;
  if (l.estado === "pausada") return <span className="lec-sello pausada">{t("paused")}</span>;
  if (l.estado === "descartada") return <span className="lec-sello pausada">{t("discarded")}</span>;
  if (l.origen === "persona") return <span className="lec-sello ensenada">{t("taught by {who}", { who: l.autor })}</span>;
  return <span className="lec-sello confirmada">{t("confirmed by {who}", { who: l.confirmadaPor ?? "" })}</span>;
}

/** How often it helped. */
function Usos({ l }: { l: Leccion }) {
  if (l.estado === "por-confirmar") return <span className="small muted">{t("not applied yet")}</span>;
  if (!l.usos) return <span className="small muted">{t("not used yet")}</span>;
  return <span className="small muted">{tn(l.usos, "it avoided it {n} time", "it avoided it {n} times")}{l.ultimoUso ? ` · ${timeAgo(l.ultimoUso)}` : ""}</span>;
}

/** One lesson: what it is for, when and what it does, and what the person may do with it. */
function Tarjeta({ l, puede, onCambio }: { l: Leccion; puede: boolean; onCambio: (l: Leccion) => void }) {
  const [editando, setEditando] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const p = partes[l.parte];
  const estado = (e: Extract<LeccionEstado, "confirmada" | "pausada" | "descartada">) => {
    setBusy(true); setErr(undefined);
    leccionesApi.estado(l.id, e).then((n) => { setBusy(false); onCambio(n); }, (x) => { setBusy(false); setErr(x); });
  };
  if (editando) {
    return (
      <article className="lec-tarjeta" style={{ ["--c" as string]: p.color }}>
        <FormaLeccion inicial={l} boton={t("Save")} onListo={(n) => { setEditando(false); onCambio(n); }} onCancelar={() => setEditando(false)} />
      </article>
    );
  }
  const origen = deDonde(l);
  return (
    <article className={`lec-tarjeta estado-${l.estado}`} style={{ ["--c" as string]: p.color }} aria-label={l.hace}>
      <div className="lec-cabeza">
        <span className="lec-parte"><Dibujo color={p.color} size={15}>{p.dibujo}</Dibujo>{parteNombre(l.parte)}{l.app ? ` · ${l.app}` : ""}</span>
        {origen && <span className="small muted">{origen}</span>}
        <Sello l={l} />
        <span className="lec-usos"><Usos l={l} /></span>
      </div>
      <dl className="lec-regla">
        <dt>{t("When it applies")}</dt><dd>{l.cuando}</dd>
        <dt>{t("What it does")}</dt><dd><strong>{l.hace}</strong> <span className="lec-accion">{accionNombre(l.accion)}</span></dd>
      </dl>
      {puede && (
        <div className="row lec-botones">
          {l.estado === "por-confirmar" && <button className="primary pildora" disabled={busy} onClick={() => estado("confirmada")}>{t("Yes, learn this")}</button>}
          {l.estado === "confirmada" && <button className="pildora" disabled={busy} onClick={() => estado("pausada")}>{t("Pause")}</button>}
          {(l.estado === "pausada" || l.estado === "descartada") && <button className="pildora" disabled={busy} onClick={() => estado("confirmada")}>{t("Take it up again")}</button>}
          <button className="pildora" disabled={busy} onClick={() => setEditando(true)}>{t("Edit")}</button>
          {l.estado === "por-confirmar" && <button className="pildora" disabled={busy} onClick={() => estado("descartada")}>{t("No, it was something else")}</button>}
        </div>
      )}
      <ErrorBox error={err} />
    </article>
  );
}

/** The form to teach a lesson, or to edit one. */
function FormaLeccion({ inicial, boton, onListo, onCancelar }: { inicial?: Leccion; boton: string; onListo: (l: Leccion) => void; onCancelar?: () => void }) {
  const [parte, setParte] = useState<LeccionParte>(inicial?.parte ?? "desplegar");
  const [hace, setHace] = useState(inicial?.hace ?? "");
  const [cuando, setCuando] = useState(inicial?.cuando ?? "");
  const [accion, setAccion] = useState<LeccionAccion>(inicial?.accion ?? "recomendar");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const enviar = (e: FormEvent) => {
    e.preventDefault();
    setBusy(true); setErr(undefined);
    const datos = { parte, hace: hace.trim(), cuando: cuando.trim(), accion };
    (inicial ? leccionesApi.editar(inicial.id, datos) : leccionesApi.ensenar(datos)).then(
      (l) => { setBusy(false); if (!inicial) { setHace(""); setCuando(""); } onListo(l); },
      (x) => { setBusy(false); setErr(x); },
    );
  };
  return (
    <form className="lec-forma" onSubmit={enviar}>
      <label className="field">{inicial ? t("What it does") : t("What you know")}
        <textarea required maxLength={500} rows={3} value={hace} onChange={(e) => setHace(e.target.value)}
          placeholder={t("Spring Boot on a Raspberry Pi takes over a minute to start with the OpenTelemetry agent: give its startup probe 5 minutes.")} />
      </label>
      <fieldset className="lec-opciones">
        <legend>{t("Which part")}</legend>
        {(Object.keys(partes) as LeccionParte[]).map((p) => (
          <label key={p} className={parte === p ? "on" : undefined} style={{ ["--c" as string]: partes[p].color }}>
            <input type="radio" name="lec-parte" value={p} checked={parte === p} onChange={() => setParte(p)} />{parteNombre(p)}
          </label>
        ))}
      </fieldset>
      <label className="field">{t("When it applies")}
        <input required maxLength={500} value={cuando} onChange={(e) => setCuando(e.target.value)} placeholder={t("an app with language: java on arm64 nodes")} />
      </label>
      <fieldset className="lec-opciones">
        <legend>{t("What it should do")}</legend>
        {(["avisar", "esperar", "recomendar", "no-hacerlo"] as LeccionAccion[]).map((a) => (
          <label key={a} className={accion === a ? "on" : undefined}>
            <input type="radio" name="lec-accion" value={a} checked={accion === a} onChange={() => setAccion(a)} />{accionNombre(a)}
          </label>
        ))}
      </fieldset>
      <ErrorBox error={err} />
      <div className="row">
        <button type="submit" className="primary pildora" disabled={busy || !hace.trim() || !cuando.trim()}>{busy ? t("Saving…") : boton}</button>
        {onCancelar && <button type="button" className="pildora" disabled={busy} onClick={onCancelar}>{t("Cancel")}</button>}
      </div>
    </form>
  );
}

type Filtro = { parte?: LeccionParte; estado?: "por-confirmar" | "ensenadas" | "pausada" };

/** The place itself: the figures, the filters, the lessons and the form. */
export function LoAprendido() {
  const { data, error, setData } = usePoll(leccionesApi.lista, [], 60000);
  const [filtro, setFiltro] = useState<Filtro>({});
  const puede = session.role === "collaborator" || session.role === "admin";
  if (!data) return error ? <ErrorBox error={error} /> : <EsqTarjetas />;
  const todas = data.lecciones;
  const cambio = (n: Leccion) => setData({ ...data, lecciones: todas.some((l) => l.id === n.id) ? todas.map((l) => (l.id === n.id ? n : l)) : [n, ...todas] });
  const cumple = (l: Leccion, f: Filtro) =>
    (!f.parte || l.parte === f.parte) &&
    (!f.estado || (f.estado === "ensenadas" ? l.origen === "persona" && l.estado === "confirmada" : l.estado === f.estado));
  const vistas = todas.filter((l) => cumple(l, filtro));
  const boton = (f: Filtro, label: string, n: number, color: string, dibujo: ReactNode) => {
    const on = f.parte === filtro.parte && f.estado === filtro.estado;
    return (
      <button type="button" className={`lec-filtro${on ? " on" : ""}`} aria-pressed={on} onClick={() => setFiltro(f)}>
        <Dibujo color={on ? "currentColor" : color} size={16}>{dibujo}</Dibujo><span>{label}</span><span className="small">{n}</span>
      </button>
    );
  };
  const libro = <path d="M4 5a2 2 0 0 1 2-2h13v16H6a2 2 0 0 0-2 2zM4 19V5M8 7h7" />;
  return (
    <div className="lo-aprendido">
      <div className="lec-encabezado">
        <span className="lec-foco"><Dibujo size={30} color="var(--tinta, #2B1B12)">{foco}</Dibujo></span>
        <div>
          <h1>{t("What was learned")}</h1>
          <p className="sub">{t("What each part of rendimiento learned from what happened, and what you teach it. Each part reads it before acting; the agents too.")}</p>
        </div>
        <div className="lec-cifras">
          <div className="lec-cifra"><strong>{todas.filter((l) => l.estado !== "descartada").length}</strong><span>{t("Lessons")}</span></div>
          <div className="lec-cifra"><strong>{data.usosMes}</strong><span>{t("Times they avoided it this month")}</span></div>
        </div>
      </div>
      <div className="lec-cuerpo">
        <nav className="lec-filtros" aria-label={t("Filter the lessons")}>
          <span className="lec-titulo">{t("Which part")}</span>
          {boton({}, t("All lessons"), todas.length, "var(--anil)", libro)}
          {data.partes.map((p) => <Fragment key={p}>{boton({ parte: p }, parteNombre(p), todas.filter((l) => l.parte === p).length, partes[p].color, partes[p].dibujo)}</Fragment>)}
          <span className="lec-titulo">{t("State")}</span>
          {boton({ estado: "por-confirmar" }, t("To confirm"), todas.filter((l) => cumple(l, { estado: "por-confirmar" })).length, "var(--cempasuchil)", <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>)}
          {boton({ estado: "ensenadas" }, t("Taught by people"), todas.filter((l) => cumple(l, { estado: "ensenadas" })).length, "var(--rosa)", foco)}
          {boton({ estado: "pausada" }, t("Paused"), todas.filter((l) => cumple(l, { estado: "pausada" })).length, "var(--suave, #7A6A5C)", <path d="M9 5v14M15 5v14" />)}
        </nav>
        <div className="lec-lista">
          {vistas.length === 0 && (
            <p className="muted">{todas.length === 0 ? t("Nothing learned yet. When something goes wrong and a part learns from it, the lesson shows here; you can also teach one.") : t("No lesson here.")}</p>
          )}
          {vistas.map((l) => <Tarjeta key={l.id} l={l} puede={puede} onCambio={cambio} />)}
          {todas.some((l) => l.estado === "pausada") && <p className="small muted">{t("A paused lesson does not apply, but it keeps its history.")}</p>}
        </div>
        {puede && (
          <section className="lec-ensenar" aria-labelledby="lec-ensenar">
            <div className="lec-ensenar-cabeza">
              <span className="lec-mano"><Dibujo color="#FFFDF8" size={20}>{foco}</Dibujo></span>
              <h2 id="lec-ensenar">{t("Teach it something")}</h2>
            </div>
            <p className="small muted">{t("From your experience: something you know that rendimiento and its agents should keep in mind. It holds at once, with your name; you can pause it whenever you want.")}</p>
            <FormaLeccion boton={t("Teach it")} onListo={cambio} />
          </section>
        )}
      </div>
    </div>
  );
}
