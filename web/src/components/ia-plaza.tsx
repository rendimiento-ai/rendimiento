// The Agents tab of the AI page (decision 193, Cotija v24): the plaza, a stall with its awning for each of the
// platform's agents and each person's MCP key; the chosen one's card and use (ia-ficha.tsx) are under them, and its
// drawer (a sheet from below on a phone) holds its own choices and its permissions. The drawings are the agents' own
// (permisos-dibujos.tsx); the page's tabs have theirs here.
import { useEffect, useRef, type ReactNode } from "react";
import { api, dollars, type AlDiaAjustes, type IAView, type PermisosView } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { t } from "../i18n";
import { DibujoAgente } from "./permisos-dibujos";
import { DibujoAlDia } from "./al-dia";
import { nombreSujeto, PermisosDe } from "./permisos";
import { Consumo, Ficha } from "./ia-ficha";

/** The drawings of the page's tabs and of what it asks, in the same one-line stroke. */
const trazos: Record<string, string> = {
  sol: "M3 18.5h18M6.5 18.5a5.5 5.5 0 0 1 11 0M12 6.5V4M6.3 9.8 4.6 8.1M17.7 9.8l1.7-1.7M3.5 14.5h2M18.5 14.5h2",
  olla: "M7 8h10M8.2 8C5 9.6 4 12 4 14.5 4 18 7.6 20.5 12 20.5s8-2.5 8-6c0-2.5-1-4.9-4.2-6.5M9 8V6.3h6V8M11 4.3h2",
  telar: "M3 5h18M3 19h18M6 5v14M18 5v14M12 8l3 4-3 4-3-4zM9 5v3M15 5v3M9 16v3M15 16v3",
  peso: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M14.6 9.2c-.5-1-1.5-1.6-2.6-1.6-1.4 0-2.5.8-2.5 2s1.1 1.6 2.5 1.9 2.5.9 2.5 2.1-1.1 2-2.5 2c-1.1 0-2.1-.6-2.6-1.6M12 5.8v1.8M12 16.4v1.8",
  casa: "M2.5 10.5 12 4l9.5 6.5M5.5 9.5v11h13v-11M10 20.5v-4a2 2 0 0 1 4 0v4",
  balanza: "M12 4v16M8 20h8M5 7h14M5 7l-2.5 6a2.5 2.5 0 0 0 5 0zM19 7l-2.5 6a2.5 2.5 0 0 0 5 0zM12 4.5a1 1 0 1 0 0-.01",
  vela: "M10 10.5h4V20h-4zM12 10.5V8.8M12 8.8c-1.6-1.4-1.6-3.6 0-5.3 1.6 1.7 1.6 3.9 0 5.3zM7.5 20.5h9",
};

export function DibujoIA({ id, className = "" }: { id: string; className?: string }) {
  return (
    <svg className={`dibujo-ia ${className}`} viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
      <path d={trazos[id] ?? trazos.sol} />
    </svg>
  );
}

/** What each of the platform's agents does, in two or three words. */
const queHace: Record<string, string> = {
  coder: "Does encargos",
  diagnostician: "Understands failures",
  estimator: "Estimates each encargo",
  "al-dia": "Reads updates",
  vigia: "Reviews every week",
  clasificador: "Sorts comments",
  platica: "Talks ideas over",
  resumen: "Tells the day",
  traductor: "Translates explanations",
  aprendiz: "Keeps what was learned",
  pregonero: "Tells what is ready",
  ayudante: "Answers questions",
};

export interface Puesto { id: string; nombre: string; que: string; como?: string; on: boolean; llave?: boolean }

const codeAgentText: Record<string, string> = { off: "Off", asked: "Only what you send it", system: "What rendimiento opens, if cheap", auto: "Every cheap one" };

/** The stalls: the platform's agents in the order the page lists them, «Put up to date» after the estimator, the two
 * that have no permissions of their own (El Pregonero and the hummingbird), then the keys. */
function puestos(v: IAView, sujetos: PermisosView["sujetos"], alDia?: AlDiaAjustes): Puesto[] {
  const s = v.settings;
  const como: Record<string, { como: string; on: boolean }> = {
    coder: { como: codeAgentText[s.codeAgent] ?? s.codeAgent, on: s.codeAgent !== "off" },
    diagnostician: { como: "Every run that fails", on: s.autoDiagnose },
    estimator: { como: t("Up to {amount} for the platform's AI", { amount: dollars(s.encargoAutoMicros) }), on: true },
  };
  const out: Puesto[] = [];
  const agentes = sujetos.filter((x) => x.kind === "agent").map((x) => x.id);
  for (const id of agentes.length ? agentes : ["coder", "diagnostician", "estimator"]) {
    out.push({ id, nombre: nombreSujeto({ id }), que: queHace[id] ?? "", como: como[id]?.como, on: como[id]?.on ?? true });
    if (id === "estimator") {
      out.push({ id: "al-dia", nombre: t("Put up to date"), que: queHace["al-dia"], on: alDia?.encendido ?? true,
        como: alDia ? (alDia.quien === "local" ? "With your own agent" : "With the coding agent") : undefined });
    }
  }
  out.push({ id: "pregonero", nombre: t("El Pregonero"), que: queHace.pregonero, on: true });
  out.push({ id: "ayudante", nombre: t("The hummingbird"), que: queHace.ayudante, on: true });
  for (const x of sujetos.filter((x) => x.kind === "mcp")) out.push({ id: x.id, nombre: nombreSujeto(x), que: "A person's agent", on: true, llave: true });
  return out;
}

/** The stalls with what each may do, for the page: its town hangs a weaving for each agent that is on. */
export function usePuestos(v?: IAView) {
  const { data: permisos, error, reload: otraVez } = usePoll(api.permisos, [], 0);
  const { data: alDia, reload: otraVezAlDia } = usePoll(() => api.alDiaAjustes().catch(() => undefined), [], 0);
  return {
    lista: v ? puestos(v, permisos?.sujetos ?? [], alDia) : [], listo: !!permisos || !!error,
    permisos, alDia, error, reload: () => { otraVez(); otraVezAlDia(); },
  };
}

/** The drawings El Pregonero and the hummingbird bring, in the same stroke as the agents'. */
const propios: Record<string, string> = {
  pregonero: "M11 6a13 13 0 0 0 8.4-2.8A1 1 0 0 1 21 4v12a1 1 0 0 1-1.6.8A13 13 0 0 0 11 14H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2zM6 14a12 12 0 0 0 2.4 7.2 2 2 0 0 0 3.2-2.4A8 8 0 0 1 10 14M8 6v8",
  ayudante: "M2.5 5.5 9 9.2M9 9.2a3 3 0 0 1 5.2-1.6c1.6 2 1.3 6-1 8.6L9.5 20l-.3-4.2C7.6 13.8 7.8 11 9 9.2M13.8 8.2C16 5 19 3.5 21.5 3.5c0 4-2.5 8-6.6 8.9M11.5 8.5v.01",
};

function Dibujo({ id }: { id: string }) {
  if (id === "al-dia") return <DibujoAlDia id="sol" />;
  if (!propios[id]) return <DibujoAgente id={id} />;
  return <svg className="dibujo-agente" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"><path d={propios[id]} /></svg>;
}

/** The colors of the round marks, one after the other under the awnings. */
const marcas = ["orbit", "nopal", "sprout", "bot"];

/** The plaza: the stalls, the chosen one's card with the use beside it, and, when asked, its drawer. */
export function Plaza({ v, puestos: { lista, permisos, alDia, error, reload }, puesto, agente, onPuesto, onAgente, onCerrar, onSaved, cajon, lado }: {
  v: IAView; puestos: ReturnType<typeof usePuestos>; puesto?: string; agente?: string;
  onPuesto: (id: string) => void; onAgente: (id: string) => void; onCerrar: () => void; onSaved: () => void;
  cajon: (id: string) => ReactNode; lado: ReactNode;
}) {
  const ficha = useRef<HTMLDivElement>(null);
  const abierto = useRef(agente);
  const i = Math.max(0, lista.findIndex((p) => p.id === (agente ?? puesto)));
  const p = lista[i];
  const enCajon = agente ? lista.find((x) => x.id === agente) : undefined;
  // What the drawer saved shows on the card, and the focus goes back to what opened it.
  useEffect(() => {
    if (abierto.current && !agente) { reload(); document.getElementById("cambiar24")?.focus(); }
    abierto.current = agente;
  }, [agente]);
  const escoger = (id: string) => {
    onPuesto(id);
    // With many stalls the card may start below the screen: bring it up.
    requestAnimationFrame(() => {
      const top = ficha.current?.getBoundingClientRect().top ?? 0;
      const quieto = document.documentElement.dataset.motion === "off" || matchMedia("(prefers-reduced-motion: reduce)").matches;
      if (top > innerHeight - 200) ficha.current?.scrollIntoView({ behavior: quieto ? "auto" : "smooth", block: "start" });
    });
  };
  return (
    <>
      <ErrorBox error={error} />
      <div className="puestos24" role="group" aria-label={t("The agents' stalls")}>
        {lista.map((x, n) => (
          <button key={x.id} type="button" id={`agente-${x.id}`} className={`panel24 puesto24${x.on ? "" : " apagado"}`} aria-pressed={n === i} onClick={() => escoger(x.id)}>
            <span className="toldo24" aria-hidden="true" />
            <span className={`mark24 ${marcas[n % marcas.length]}`}><Dibujo id={x.id} /></span>
            <span className="puesto24-texto">
              <b>{x.nombre}</b>
              <small>{t(x.que)}</small>
              {!x.on && <small className="pausado24">{t("Paused agent")}</small>}
            </span>
          </button>
        ))}
      </div>
      {p && (
        <div className="columnas24" ref={ficha}>
          <Ficha p={p} n={i + 1} de={lista.length} v={v} permisos={permisos} alDia={alDia} onSaved={() => { onSaved(); reload(); }} onCajon={() => onAgente(p.id)} />
          <aside aria-label={t("Spending and what it asks of you")}>
            <Consumo p={p} v={v} />
            {lado}
          </aside>
        </div>
      )}
      {agente && (
        <Cajon id={agente} nombre={enCajon?.nombre ?? agente} que={enCajon ? t(enCajon.que) : ""} onCerrar={onCerrar}>
          {cajon(agente)}
          {permisos?.sujetos.some((s) => s.id === agente) && <PermisosDe sujeto={agente} />}
        </Cajon>
      )}
    </>
  );
}

/** An agent's drawer: beside the page on a computer, a sheet from below on a phone. Escape or × closes it. */
function Cajon({ id, nombre, que, onCerrar, children }: { id: string; nombre: string; que: string; onCerrar: () => void; children: ReactNode }) {
  const cerrar = useRef<HTMLButtonElement>(null);
  const alCerrar = useRef(onCerrar);
  alCerrar.current = onCerrar;
  // Focus goes to the drawer once, when it opens for an agent: the page re-renders while one writes in it.
  useEffect(() => {
    cerrar.current?.focus();
    const tecla = (e: KeyboardEvent) => { if (e.key === "Escape") alCerrar.current(); };
    document.addEventListener("keydown", tecla);
    return () => document.removeEventListener("keydown", tecla);
  }, [id]);
  return (
    <>
      <div className="ia-cajon-fondo" aria-hidden="true" onClick={onCerrar} />
      <aside className="ia-cajon" role="dialog" aria-modal="false" aria-labelledby="ia-cajon-titulo" key={id}>
        <header className="ia-cajon-cabeza">
          <span className="ia-puesto-dibujo"><Dibujo id={id} /></span>
          <div style={{ flex: 1, minWidth: 0 }}>
            <h2 id="ia-cajon-titulo">{nombre}</h2>
            {que && <span className="small muted">{que}</span>}
          </div>
          <button ref={cerrar} type="button" className="ia-cajon-cerrar" aria-label={t("Close")} onClick={onCerrar}>
            <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="M6 6l12 12M18 6 6 18" /></svg>
          </button>
        </header>
        <div className="ia-cajon-cuerpo">{children}</div>
      </aside>
    </>
  );
}
