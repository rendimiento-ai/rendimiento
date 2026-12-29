import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Link } from "react-router-dom";
import { esJuntas, api, envApi, timeAgo, type Published, type SenalesView } from "../api";
import { lang, t, tn } from "../i18n";
import { usePoll } from "./ui";
import { useHistorial } from "./avisos";
import { porMandar, textoMandar } from "./seguridad-agente";

/** One thing that waits for the person, and where to deal with it. */
interface Pendiente {
  clave: string;
  texto: string;
  a: string;
}

/**
 * The bell in the top bar: how many things wait for this person (changes to
 * production agents ask for, encargos delivered for review, agents'
 * answers to their comments, vulnerabilities that affect their apps, apps the security review stops, open problems, a new version of rendimiento
 * and the señales' notice for the platform's operators),
 * and, opened, those things and what happened since the page opened.
 * Nothing that waits goes unseen.
 */
export function Campana({ role, operator, buzon }: { role?: string; operator?: boolean; buzon?: boolean }) {
  const actua = !!role && role !== "guest";
  const { data: aprobaciones } = usePoll(() => (actua ? api.aprobaciones(true, lang) : Promise.resolve([])), [actua], 20000);
  const { data: encargos } = usePoll(() => (actua ? api.encargos() : Promise.resolve([])), [actua], 30000);
  const { data: respuestas } = usePoll(() => (actua ? api.respuestas() : Promise.resolve([])), [actua], 30000);
  const { data: problemas } = usePoll(() => (operator ? api.problemCount() : Promise.resolve({ open: 0 })), [operator], 30000);
  const { data: vigia } = usePoll(() => (operator ? api.vigiaNuevos() : Promise.resolve({ nuevos: 0 })), [operator], 5 * 60000);
  const { data: comentarios } = usePoll(() => (buzon ? api.opinionesPorRevisar() : Promise.resolve({ porRevisar: 0 })), [buzon], 60000);
  // Apps whose newest review of the default branch stops the deploy (encargo 167): a person fixes it or lets it through.
  const { data: detenidas } = usePoll(() => (role ? api.seguridadDetenidas().catch(() => ({ detenidas: [] })) : Promise.resolve({ detenidas: [] })), [role], 60000);
  // Vulnerabilities that affect apps (encargo 170): one line each, the single option, with the total cost.
  const { data: avisosSeg } = usePoll(() => (actua ? api.avisosSeguridad().catch(() => []) : Promise.resolve([])), [actua], 5 * 60000);
  const { data: delEquipo } = usePoll(() => (role ? api.respuestasDelEquipo() : Promise.resolve({ sinVer: 0 })), [role], 5 * 60000);
  // What used to be strips on the home page: a newer rendimiento, and the señales until an operator saw them.
  const { data: publicada } = usePoll(() => (operator ? envApi.published().catch(() => undefined) : Promise.resolve(undefined as Published | undefined)), [operator], 30 * 60000);
  const { data: senales } = usePoll(() => (operator ? api.senales().catch(() => undefined) : Promise.resolve(undefined as SenalesView | undefined)), [operator], 10 * 60000);
  // The explorations this person asked for that ended (Ruta 400), until their page is opened.
  const { data: exploradas } = usePoll(() => (actua ? api.exploracionesListas().catch(() => []) : Promise.resolve([])), [actua], 60000);
  const historial = useHistorial();
  const [abierta, setAbierta] = useState(false);
  const [donde, setDonde] = useState<CSSProperties>({});
  const caja = useRef<HTMLDivElement>(null);
  const boton = useRef<HTMLButtonElement>(null);

  // The panel opens under the bell, right-aligned with it, and always
  // inside the screen: on a phone the bar wraps and the bell sits in the
  // middle, so the panel takes the screen's width, with a 16px margin.
  const abrir = () => {
    const r = boton.current?.getBoundingClientRect();
    if (r) {
      const ancho = Math.min(360, window.innerWidth - 32);
      const derecha = Math.max(16, Math.min(window.innerWidth - r.right, window.innerWidth - ancho - 16));
      setDonde({ position: "fixed", top: r.bottom + 6, right: derecha, width: ancho, maxHeight: window.innerHeight - r.bottom - 22 });
    }
    setAbierta(true);
  };

  useEffect(() => {
    if (!abierta) return;
    const fuera = (e: MouseEvent) => { if (caja.current && !caja.current.contains(e.target as Node)) setAbierta(false); };
    const tecla = (e: KeyboardEvent) => { if (e.key === "Escape") setAbierta(false); };
    const cerrar = () => setAbierta(false); // it was placed for the screen as it was
    document.addEventListener("mousedown", fuera);
    document.addEventListener("keydown", tecla);
    window.addEventListener("resize", cerrar);
    return () => {
      document.removeEventListener("mousedown", fuera);
      document.removeEventListener("keydown", tecla);
      window.removeEventListener("resize", cerrar);
    };
  }, [abierta]);

  const pendientes: Pendiente[] = [
    ...(aprobaciones ?? []).map((a) => ({
      clave: `aprobacion-${a.id}`,
      texto: t("{agent} asks to roll {app} back to release #{n}", { agent: a.pedidaPor, app: a.app, n: a.version }),
      a: "/bitacora",
    })),
    ...(encargos ?? []).filter((e) => e.status === "asking").map((e) => ({
      clave: `pregunta-${e.id}`,
      texto: t("The coding agent asks you about encargo #{n}: answer it", { n: e.id }),
      a: "/ruta",
    })),
    ...(encargos ?? []).filter((e) => e.status === "delivered").map((e) => ({
      clave: `encargo-${e.id}`,
      texto: t("Encargo #{n} was delivered: review it", { n: e.id }),
      a: "/ruta?tab=encargos",
    })),
    ...(respuestas ?? []).map((c) => ({
      clave: `respuesta-${c.id}`,
      texto: c.encargoId
        ? t("{agent} answered your comment on encargo #{n}", { agent: c.author, n: c.encargoId })
        : t("{agent} answered your comment on cargo #{n}", { agent: c.author, n: c.cargoId ?? 0 }),
      a: c.encargoId ? "/ruta?tab=encargos" : "/ruta?tab=cargos",
    })),
    ...(exploradas ?? []).map((x) => ({
      clave: `exploracion-${x.id}`,
      texto: x.pull === 0
        ? x.estado === "fallo" ? t("The exploration of {app}'s site could not finish: see why", { app: x.app })
          : tn(x.hallazgos, "The exploration of {app}'s site ended: it found {n} thing", "The exploration of {app}'s site ended: it found {n} things", { app: x.app })
        : esJuntas(x.pull)
        ? x.estado === "fallo" ? t("The exploration of {app}'s branches together could not finish: see why", { app: x.app })
          : tn(x.hallazgos, "The exploration of {app}'s branches together ended: it found {n} thing", "The exploration of {app}'s branches together ended: it found {n} things", { app: x.app })
        : x.estado === "fallo"
        ? t("The exploration of {app}'s copy #{n} could not finish: see why", { app: x.app, n: x.pull })
        : tn(x.hallazgos, "The exploration of {app}'s copy #{pull} ended: it found {n} thing", "The exploration of {app}'s copy #{pull} ended: it found {n} things", { app: x.app, pull: x.pull }),
      a: x.pull === 0 ? `/apps/${x.app}/explorar` : `/apps/${x.app}/copias/${x.pull}/explorar`,
    })),
    ...porMandar(avisosSeg).filter((a) => a.puede).map((a) => ({
      clave: `vulnerabilidad-${a.id}`,
      texto: `${a.paquete} ${a.aviso}: ${textoMandar(a)}`,
      a: `/seguridad#aviso-${a.id}`,
    })),
    ...(detenidas?.detenidas ?? []).map((d) => ({
      clave: `seguridad-${d.app}`,
      texto: tn(d.detienen, "The security review stops the deploy of {app}: {n} finding", "The security review stops the deploy of {app}: {n} findings", { app: d.app }),
      a: `/apps/${d.app}/runs/${d.runId}#seguridad`,
    })),
    ...((delEquipo?.sinVer ?? 0) > 0 ? [{
      clave: "del-equipo",
      texto: tn(delEquipo!.sinVer, "The team answered your comment", "The team answered {n} of your comments"),
      a: "/escribir",
    }] : []),
    ...((comentarios?.porRevisar ?? 0) > 0 ? [{
      clave: "comentarios",
      texto: tn(comentarios!.porRevisar, "{n} comment waits for your answer", "{n} comments wait for your answer"),
      a: "/buzon",
    }] : []),
    ...((vigia?.nuevos ?? 0) > 0 ? [{
      clave: "vigia",
      texto: tn(vigia!.nuevos, "The lookout saw {n} thing this week", "The lookout saw {n} things this week"),
      a: "/registro#vigia-titulo",
    }] : []),
    ...(publicada && publicada.how !== "self" && publicada.newer && publicada.latest ? [{
      clave: "publicada",
      texto: t("rendimiento {v} is published: you can update", { v: publicada.latest.version }),
      a: "/environment",
    }] : []),
    ...(publicada && publicada.how !== "self" && publicada.lastChange && Date.now() - new Date(publicada.lastChange.cuando).getTime() < 864e5 ? [{
      clave: "cambio",
      texto: publicada.lastChange.regreso
        ? t("{a} did not stay up: rendimiento went back to {b}", { a: publicada.lastChange.de, b: publicada.lastChange.a })
        : t("rendimiento was updated from {a} to {b}", { a: publicada.lastChange.de, b: publicada.lastChange.a }),
      a: "/environment",
    }] : []),
    ...(senales && senales.encendidas && !senales.avisoVisto ? [{
      clave: "senales",
      texto: t("rendimiento sends a señal de vida once a week: see exactly what"),
      a: "/senales",
    }] : []),
    ...((problemas?.open ?? 0) > 0 ? [{
      clave: "problemas",
      texto: tn(problemas!.open, "{n} problem is open", "{n} problems are open"),
      a: "/problems",
    }] : []),
  ];
  const n = pendientes.length;

  return (
    <div className="campana" ref={caja}>
      <button type="button" ref={boton} className={`campana-boton${n ? " con" : ""}`} aria-expanded={abierta} onClick={() => (abierta ? setAbierta(false) : abrir())}
        aria-label={n ? tn(n, "{n} thing waits for you", "{n} things wait for you") : t("Notices")} title={t("Notices")}>
        {/* The town bell on its wooden yoke: it rings, now and then, while something waits. */}
        <svg className="campana-dibujo" viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <path d="M5.5 4h13M12 4v2.5M7.5 17c1.5-2 1.5-5 1.5-7.5a3 3 0 0 1 6 0c0 2.5 0 5.5 1.5 7.5M6.5 17h11M12 17v2.3" /><circle cx="12" cy="20.3" r=".9" />
        </svg>
        {n > 0 && <span className="nav-count">{n}</span>}
      </button>
      {abierta && (
        <div className="campana-panel" role="dialog" aria-label={t("Notices")} style={donde}>
          <div className="small muted campana-titulo">{t("Waiting for you")}</div>
          {n === 0 && <div className="small">{t("Nothing waits for you.")}</div>}
          {pendientes.map((p) => (
            <Link key={p.clave} to={p.a} className="campana-item" onClick={() => setAbierta(false)}>{p.texto}</Link>
          ))}
          <div className="small muted campana-titulo">{t("What happened")}</div>
          {historial.length === 0 && <div className="small muted">{t("Nothing yet since you opened this page.")}</div>}
          {historial.map((h) => (
            <Link key={h.id} to={h.a} className={`campana-item ${h.tono}`} onClick={() => setAbierta(false)}>
              <span>{h.titulo}</span>
              <span className="small muted">{h.detalle ? `${h.detalle} · ` : ""}{timeAgo(h.at)}</span>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
