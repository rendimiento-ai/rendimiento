// The team's mailbox (decision 145): every comment people wrote, with what
// the platform's AI made of it, for a person to rewrite the draft in their
// own words and send it with their name. Nothing goes out by itself.
import { useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, ApiError, timeAgo, type ClaseOpinion, type EstadoOpinion, type Opinion, type OpinionDetalle } from "../api";
import { EsqRenglones } from "../components/esqueleto";
import { locale, t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado, PorQueApagado } from "../components/conexion-aviso";
import { BorradorGuardado, borradorDe, guardarBorrador, soltarBorrador } from "../components/borrador";
import { ErrorBox, usePoll } from "../components/ui";
import { Cajas24 } from "../cotija/Correo24";
import { Ficha24, Pliegue24, type Tono } from "../cotija/Entorno24";
import { G24, Volver24 } from "../cotija/Piezas24";
import { Hoja24, Plaza24 } from "../cotija/Plaza24";

const clases: Record<ClaseOpinion, string> = {
  ya_existe: "It exists already",
  nuevo: "New",
  falla: "Something fails",
  sin_sentido: "Nonsense",
};
const estados: Record<EstadoOpinion, string> = {
  por_revisar: "To review",
  respondido: "Answered",
  descartado: "Dismissed",
};
const tonos: Record<EstadoOpinion, Tono> = { por_revisar: "warn", respondido: "ok", descartado: "wait" };

/** Where a match points: a book page, a Ruta entry, or an earlier comment. */
function Coincidencia({ ref_, abrir }: { ref_: string; abrir: (id: number) => void }) {
  const [tipo, valor] = ref_.split(":", 2);
  if (tipo === "libro") {
    const archivo = valor.replace(/\/$/, "") + ".md";
    return <a href={`https://github.com/rendimiento-ai/rendimiento/blob/main/docs/content/${archivo}`} target="_blank" rel="noreferrer">{t("Book: {page}", { page: valor })}</a>;
  }
  if (tipo === "ruta") return <span>{t("Ruta entry {n}", { n: valor })}</span>;
  if (tipo === "opinion") return <button type="button" className="link" onClick={() => abrir(Number(valor))}>{t("Comment #{n}", { n: valor })}</button>;
  return <span>{ref_}</span>;
}

export function Buzon() {
  const { data, error, reload } = usePoll(() => api.opiniones(), [], 30000);
  const [filtro, setFiltro] = useState<EstadoOpinion>("por_revisar");
  const [params, setParams] = useSearchParams();
  const abierta = Number(params.get("carta")) || undefined;
  const setAbierta = (id: number) => setParams({ carta: String(id) });
  const lista = data ?? [];
  // A group's count: how many comments ask the same thing (the evidence of demand).
  const grupos = useMemo(() => {
    const n: Record<number, number> = {};
    for (const o of lista) {
      const raiz = o.grupo ?? o.id;
      n[raiz] = (n[raiz] ?? 0) + 1;
    }
    return n;
  }, [lista]);
  const vistas = lista.filter((o) => o.estado === filtro);
  const cuenta = (e: EstadoOpinion) => lista.filter((o) => o.estado === e).length;

  const marco = { lugar: "correo" as const, titulo: t("The team's mailbox"), motivo: "cartas" as const, linea: t("Read each letter, decide what to take to la Ruta and answer in your words.") };
  if (abierta) return (
    <Plaza24 {...marco}>
      <Cajas24 en="equipo" porRevisar={data && cuenta("por_revisar")} />
      <Volver24 a="/buzon">{t("Every letter")}</Volver24>
      <Detalle key={abierta} id={abierta} abrir={setAbierta} cambio={reload} lista={lista} />
    </Plaza24>
  );
  return (
    <Plaza24 {...marco}>
      <Cajas24 en="equipo" porRevisar={data && cuenta("por_revisar")} />
      <div className="fichas-plaza24 cuadradas" role="group" aria-label={t("Filter the letters")}>
        {(Object.keys(estados) as EstadoOpinion[]).map((e) => (
          <button key={e} aria-pressed={filtro === e} onClick={() => setFiltro(e)}>{t(estados[e])} · <b>{data ? cuenta(e) : "…"}</b></button>
        ))}
      </div>
      <ErrorBox error={error} />
      {!data && !error && <Hoja24 titulo={t("The team's mailbox")}><EsqRenglones n={4} /></Hoja24>}
      {data && vistas.length === 0 && <div className="vacio-plaza24"><p>{t("No comments here.")}</p></div>}
      <ul className="buzon-plaza24">
        {vistas.map((o) => (
          <li key={o.id} className="hoja-plaza24">
            <div className="alto-plaza24"><small>#{o.id} · {timeAgo(o.createdAt)}</small><Ficha24 tono={tonos[o.estado]}>{o.clase ? t(clases[o.clase]) : o.iaError ? t("Unclassified") : t("Sorting…")}</Ficha24></div>
            <p>{o.resumen || o.texto.slice(0, 140)}</p>
            <small>{o.origen === "app" ? t("From the app") : t("From the form")}{(grupos[o.grupo ?? o.id] ?? 1) > 1 && <> · {tn(grupos[o.grupo ?? o.id], "{n} person asks this", "{n} people ask this")}</>}</small>
            <Link className="enlace-plaza24" to={`/buzon?carta=${o.id}`}>{t("Open the letter")} <G24 de="arrow" /></Link>
          </li>
        ))}
      </ul>
      <section className="hoja-plaza24 plegada-plaza24">
        <Pliegue24 titulo={t("How this mailbox works")}>
          <p>{t("What people wrote to the team, from the app and from the public form. The platform's AI sorts each one and drafts an answer; you rewrite it in your words and send it, with your name.")}</p>
        </Pliegue24>
      </section>
    </Plaza24>
  );
}

function Detalle({ id, abrir, cambio, lista }: { id: number; abrir: (id: number) => void; cambio: () => void; lista: Opinion[] }) {
  const [o, setO] = useState<OpinionDetalle>();
  const [respuesta, setRespuesta] = useState("");
  const [seguro, setSeguro] = useState(false); // the second press sends
  const [ocupado, setOcupado] = useState(false);
  const [error, setError] = useState("");
  const [grupo, setGrupo] = useState("");
  const conexion = useConexion();
  // The answer being written is kept on this device until it is sent; it wins over the AI's draft (components/borrador).
  const caja = `respuesta-${id}`;
  const [guardado, setGuardado] = useState(false);

  useEffect(() => {
    setO(undefined);
    setError("");
    setSeguro(false);
    setGuardado(!!borradorDe(caja));
    api.opinion(id).then((d) => {
      setO(d);
      setRespuesta(borradorDe(caja) ?? d.borrador ?? "");
      setGrupo(d.grupo ? String(d.grupo) : "");
    }, (e) => setError(e instanceof Error ? e.message : String(e)));
  }, [id, caja]);

  // While the AI sorts it (or drafts it again), look every few seconds, and
  // put its new draft in the answer when it comes.
  const ordenando = !!o && !o.clasificadaAt && !o.iaError;
  useEffect(() => {
    if (!ordenando) return;
    const tm = window.setInterval(() => {
      api.opinion(id).then((d) => {
        if (!d.clasificadaAt && !d.iaError) return;
        setO(d);
        if (d.estado !== "respondido" && !borradorDe(caja)) setRespuesta(d.borrador ?? "");
        cambio();
      }, () => undefined);
    }, 4000);
    return () => window.clearInterval(tm);
  }, [id, ordenando, cambio]);

  async function hacer(f: () => Promise<OpinionDetalle | void>) {
    setOcupado(true);
    setError("");
    try {
      const d = await f();
      if (d) {
        setO(d);
        if (d.estado === "respondido") { soltarBorrador(caja); setGuardado(false); }
        setRespuesta((d.estado !== "respondido" && borradorDe(caja)) || d.respuesta || d.borrador || "");
      }
      cambio();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    } finally {
      setOcupado(false);
      setSeguro(false);
    }
  }

  if (!o) return <Hoja24 titulo={t("What they wrote us")}>{error ? <p className="alert">{error}</p> : <EsqRenglones n={5} />}</Hoja24>;
  const respondido = o.estado === "respondido";
  const mismos = lista.filter((x) => x.id !== o.id && (x.grupo ?? x.id) === (o.grupo ?? o.id));

  return (
    <div className="cartas-plaza24">
      <Hoja24 sobre={`${t("Comment #{n}", { n: o.id })} · ${new Date(o.createdAt).toLocaleString(locale, { dateStyle: "medium", timeStyle: "short" })}`} titulo={t("What they wrote us")}>
        <div className="fila-plaza24"><Ficha24 tono={tonos[o.estado]}>{t(estados[o.estado])}</Ficha24><small>{o.origen === "app" ? t("From the app") : t("From the form")}</small></div>
        <blockquote>{o.nombre && <strong>{o.nombre}</strong>}<p>{o.texto}</p></blockquote>
        {o.correo && <p>{t("Email")}: <code>{o.correo}</code></p>}
        {o.datos && Object.keys(o.datos).length > 0 && (
          <p className="callado-plaza24">{[o.datos.version && `v${o.datos.version}`, o.datos.modo, o.datos.motor, o.datos.so].filter(Boolean).join(" · ")}</p>
        )}
        <h3>{t("What the AI made of it")}</h3>
        {o.iaError ? <p>{t("It could not sort it: {why}", { why: o.iaError })}</p> : !o.clasificadaAt ? <p>{o.rutaId ? t("Writing the draft again, now saying it was noted…") : t("Sorting…")}</p> : (
          <>
            {o.resumen && <p>{o.resumen}</p>}
            {o.coincidencias.length > 0 && (
              <ul className="coincide-plaza24">
                {o.coincidencias.map((c) => <li key={c}><Coincidencia ref_={c} abrir={abrir} /></li>)}
              </ul>
            )}
          </>
        )}
        {mismos.length > 0 && <p className="callado-plaza24">{t("Asks the same as: {list}", { list: mismos.map((m) => `#${m.id}`).join(", ") })}</p>}
        {!respondido && (
          <>
            <label className="campo-plaza24">{t("Class")}
              <select value={o.clase || ""} disabled={ocupado} onChange={(e) => hacer(() => api.cambiarOpinion(o.id, { clase: e.target.value as ClaseOpinion }))}>
                {!o.clase && <option value="">—</option>}
                {(Object.keys(clases) as ClaseOpinion[]).map((c) => <option key={c} value={c}>{t(clases[c])}</option>)}
              </select>
            </label>
            <Pliegue24 titulo={t("Sort it by hand")}>
              <div className="fila-plaza24">
                <label>{t("Same as comment #")}{" "}
                  <input value={grupo} onChange={(e) => setGrupo(e.target.value.replace(/\D/g, ""))} size={5} inputMode="numeric" />
                </label>
                <button type="button" className="pildora" disabled={ocupado} onClick={() => hacer(() => api.cambiarOpinion(o.id, { grupo: Number(grupo) || 0 }))}>{t("Save")}</button>
                <button type="button" className="pildora" disabled={ocupado} onClick={() => hacer(async () => { await api.reclasificarOpinion(o.id); return api.opinion(o.id); })}>{t("Sort it again")}</button>
              </div>
            </Pliegue24>
          </>
        )}
        <div className="botones-plaza24">
          {o.rutaId ? (
            <span>{t("In the Ruta as entry {n}.", { n: o.rutaId })} <Link to={`/ruta?tab=ruta&entrada=${o.rutaId}`}>{t("Open the Ruta")}</Link></span>
          ) : (
            <button type="button" className="pildora" disabled={ocupado} onClick={() => hacer(() => api.pasarOpinionALaRuta(o.id))}
              title={t("It becomes an idea in the Ruta, with your name and their words, and the AI drafts the answer again saying it was noted.")}>
              {t("Pass it to the Ruta")} <G24 de="libreta" />
            </button>
          )}
          {o.estado === "por_revisar" && <button type="button" className="pildora" {...apagado(conexion, ocupado)} onClick={() => hacer(() => api.cambiarOpinion(o.id, { estado: "descartado" }))}>{t("Set aside")} <G24 de="charola" /></button>}
        </div>
      </Hoja24>

      {respondido ? (
        <Hoja24 sobre={t("Answered by {who}, {when}", { who: o.respondidoPor ?? "", when: o.respondidoAt ? timeAgo(o.respondidoAt) : "" })} titulo={t("The answer")}>
          <blockquote><p>{o.respuesta}</p></blockquote>
        </Hoja24>
      ) : o.estado === "descartado" ? (
        <Hoja24 sobre={t("The team")} titulo={t("The answer")}>
          <p>{t("Set aside: it is not answered, and its email was deleted.")}</p>
          <div className="botones-plaza24"><button type="button" className="pildora" disabled={ocupado} onClick={() => hacer(() => api.cambiarOpinion(o.id, { estado: "por_revisar" }))}>{t("Back to review")}</button></div>
        </Hoja24>
      ) : (
        <Hoja24 sobre={t("The team")} titulo={t("Answer with your name")}>
          <label className="campo-plaza24">{t("Your answer (the AI's draft: make it yours)")}
            <textarea rows={8} value={respuesta} onChange={(e) => { setRespuesta(e.target.value); setGuardado(guardarBorrador(caja, e.target.value)); setSeguro(false); }} maxLength={8000} />
            <BorradorGuardado si={guardado} />
          </label>
          <p className="callado-plaza24">
            {o.origen === "formulario"
              ? t("It goes once by email to {email}, with your name and their comment.", { email: o.correo || "—" })
              : t("It waits for their installation to fetch it, and shows in their bell.")}
          </p>
          {error && <p className="alert" role="alert">{error}</p>}
          <button type="button" className="btn primary ancho-plaza24" {...apagado(conexion, ocupado || !respuesta.trim())} onClick={() => (seguro ? hacer(() => api.responderOpinion(o.id, respuesta)) : setSeguro(true))}>
            {seguro ? t("Yes, send it") : t("Send the answer")} <G24 de="arrow" />
          </button>
          {seguro && <div className="botones-plaza24"><button type="button" className="pildora" onClick={() => setSeguro(false)}>{t("Not yet")}</button></div>}
          <PorQueApagado />
        </Hoja24>
      )}
    </div>
  );
}
