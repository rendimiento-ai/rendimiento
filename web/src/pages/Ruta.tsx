// La Ruta: what the platform's people and agents know, kept here rather than
// in any one agent's session. Agents read and write it over MCP (/mcp) with a
// key made on the Keys tab; lo vivido (what people lived) only people write.
import { useEffect, useState } from "react";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { api, session, timeAgo, type AgentKey, type AgentModelo, type AgentRole, type Categoria, type CreatedAgentKey, type EstadoPendiente, type RutaEntry, type RutaInput, type RutaKind } from "../api";
import { FichaEncargo } from "../components/encargo-ficha";
import { fichaDe } from "../components/encargos";
import { Encargos } from "../components/vista-encargos";
import { Agente, useCola } from "../components/cola";
import { ParaUsted } from "../components/portada";
import { Comentarios, porTrabajo } from "../components/comentarios";
import { CopyButton, ErrorBox, usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { useConexion } from "../conexion";
import { apagado, PorQueApagado } from "../components/conexion-aviso";
import { BorradorGuardado, borradorDe, guardarBorrador, soltarBorrador } from "../components/borrador";
import { TextoConFormato } from "../components/texto";
import { EsqCuaderno, EsqRenglones } from "../components/esqueleto";
import { Platica, usePlatica } from "../components/platica";
import { LoAprendido } from "../components/lo-aprendido";
import { Ir24, Pliegue24 } from "../cotija/Entorno24";
import type { Seccion } from "../cotija/Marco";
import { Busca24, Cabeza24, G24, Loza24, Renglon24, Volver24, type Glifo24 } from "../cotija/Piezas24";
import "../cotija/ruta24.css";
import { ElegirCategoria, FiltroCategorias, InsigniaCategoria, pasaCategoria, type FiltroCategoria } from "../components/categorias";

/**
 * The Ruta's views (?tab=): the front page «Para usted» (the default), the encargos, the coding agent's
 * queue, Lo aprendido (?tab=aprendido: the lessons each part learned) and the notebook, whose sections open as their own pages: the index of every entry ("ruta",
 * the old default, where ?entrada=N opens one), the to-dos, decisions and manuals alone, lo vivido,
 * the cargos and the agents' keys.
 */
type Vista = "para-usted" | "encargos" | "agente" | "aprendido" | "cuaderno" | "ruta" | "pendientes" | "decisiones" | "manuales" | "notas" | "vivido" | "cargos" | "llaves";
const vistas: Vista[] = ["para-usted", "encargos", "agente", "aprendido", "cuaderno", "ruta", "pendientes", "decisiones", "manuales", "notas", "vivido", "cargos", "llaves"];
/** The notebook's sections (the bottom bar marks «Cuaderno» on them). */
const delCuaderno: Vista[] = ["cuaderno", "ruta", "pendientes", "decisiones", "manuales", "notas", "vivido", "cargos", "llaves"];
/** The kind of entries each section of one kind shows. */
const kindOf: Partial<Record<Vista, RutaKind>> = { pendientes: "pendiente", decisiones: "decision", manuales: "manual", notas: "nota" };

const kinds: { id: RutaKind; label: string }[] = [
  { id: "decision", label: "Decisions" },
  { id: "manual", label: "Manuals" },
  { id: "pendiente", label: "To do" },
  { id: "nota", label: "Notes" },
];

const kindLabel: Record<RutaKind, string> = {
  decision: "Decision", manual: "Manual", pendiente: "To do", nota: "Note", vivido: "Lived",
};

/** What is searched: «#318» looks for entry 318. */
const numero = (q: string) => q.trim().replace(/^#(?=\d+$)/, "");

/** An entry's tags, as small labels. */
function Tags({ tags }: { tags: string[] }) {
  if (tags.length === 0) return null;
  return <span className="ruta-tags">{tags.map((g) => <span key={g} className="ruta-tag">{g}</span>)}</span>;
}

/** Who wrote an entry (marked when it was an agent), when it changed, and in which cargo. */
function Author({ e }: { e: RutaEntry }) {
  return (
    <span className="small muted">
      {e.byAgent ? <span className="badge ruta-agent" title={t("Written by an agent")}>{t("agent")}</span> : null} {e.author}
      {" · "}{t("updated {when}", { when: timeAgo(e.updatedAt) })}
      {e.cargoId ? <> · {t("cargo #{n}", { n: e.cargoId })}</> : null}
    </span>
  );
}

/** The form to write or change an entry: kind, title, text, tags, its category (Ruta 277) and, for a to-do, done. */
function EntryForm({ initial, kind, onDone, onCancel }: { initial?: RutaEntry; kind: RutaKind; onDone: () => void; onCancel?: () => void }) {
  // What is being written is kept on this device as a draft until it is saved (components/borrador).
  const caja = `ruta-${initial ? initial.id : "nueva"}`;
  const [kept] = useState(() => {
    try {
      return JSON.parse(borradorDe(caja) ?? "null") as { title: string; body: string; tags: string } | null;
    } catch {
      return null;
    }
  });
  const [form, setForm] = useState<RutaInput>({
    kind: initial?.kind ?? kind, title: kept?.title ?? initial?.title ?? "", body: kept?.body ?? initial?.body ?? "", tags: initial?.tags ?? [], done: initial?.done ?? false,
  });
  const [tags, setTags] = useState(kept?.tags ?? (initial?.tags ?? []).join(", "));
  const [categoria, setCategoria] = useState<Categoria | "">(initial?.categoria ?? "");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [guardado, setGuardado] = useState(!!kept);
  const conexion = useConexion();
  useEffect(() => {
    const cambiado = form.title !== (initial?.title ?? "") || form.body !== (initial?.body ?? "") || tags !== (initial?.tags ?? []).join(", ");
    setGuardado(guardarBorrador(caja, cambiado ? JSON.stringify({ title: form.title, body: form.body, tags }) : ""));
  }, [caja, form.title, form.body, tags, initial]);
  const vivido = form.kind === "vivido";
  const save = () => {
    setBusy(true);
    setErr(undefined);
    const body: RutaInput = { ...form, tags: tags.split(",").map((s) => s.trim()).filter(Boolean) };
    // A story has no category; a new entry left without one takes it from its tags.
    if (!vivido && (initial || categoria)) body.categoria = categoria;
    (initial ? api.updateRuta(initial.id, body) : api.addRuta(body)).then(
      () => { setBusy(false); soltarBorrador(caja); onDone(); },
      (e) => { setBusy(false); setErr(e); },
    );
  };
  return (
    <div className={`card stack ${vivido ? "vivido-form" : ""}`}>
      {!initial && !vivido && (
        <label className="field"><span>{t("Kind")}</span>
          <select value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value as RutaKind })}>
            {kinds.map((k) => <option key={k.id} value={k.id}>{t(kindLabel[k.id])}</option>)}
          </select>
        </label>
      )}
      <label className="field"><span>{t("Title")}</span>
        <input value={form.title} maxLength={200} onChange={(e) => setForm({ ...form, title: e.target.value })}
          placeholder={vivido ? t("e.g. Going to school in Cotija") : ""} />
      </label>
      <label className="field"><span>{vivido ? t("Tell it in your own words") : t("Text")}</span>
        <textarea rows={vivido ? 8 : 6} value={form.body} onChange={(e) => setForm({ ...form, body: e.target.value })} />
      </label>
      <label className="field"><span>{t("Tags (comma-separated)")}</span>
        <input value={tags} onChange={(e) => setTags(e.target.value)} placeholder={vivido ? "cotija, escuela" : "stockpulse, respaldos"} />
      </label>
      {!vivido && (
        <div className="field"><span>{t("Category")}</span>
          <ElegirCategoria value={categoria} onChange={setCategoria} label={t("Category")} />
          {!initial && !categoria && <span className="small muted">{t("Left empty, it comes from its tags when one names a category.")}</span>}
        </div>
      )}
      {form.kind === "pendiente" && (
        <label className="small row" style={{ gap: 6 }}>
          <input type="checkbox" style={{ width: "auto" }} checked={form.done} onChange={(e) => setForm({ ...form, done: e.target.checked })} /> {t("Done")}
        </label>
      )}
      <p className="small muted" style={{ margin: 0 }}>{t("Never write passwords, tokens or keys here; say where they live instead.")}</p>
      <ErrorBox error={err} />
      <div className="row">
        <button className="primary" {...apagado(conexion, busy || !form.title.trim())} onClick={save}>{initial ? t("Save") : vivido ? t("Keep this story") : t("Add")}</button>
        {onCancel && <button onClick={() => { soltarBorrador(caja); onCancel(); }}>{t("Cancel")}</button>}
        <BorradorGuardado si={guardado} />
        <PorQueApagado />
      </div>
    </div>
  );
}

const kindColor: Record<RutaKind, string> = {
  decision: "var(--anil)", manual: "var(--nopal)", pendiente: "var(--cempasuchil)", nota: "var(--muted)", vivido: "var(--rosa)",
};

/**
 * The Ruta tab, as a notebook's index: the entries by kind, each a line with its date at the end of a dotted leader
 * (to-dos with a box to tick), and a search; an entry opens as its own page.
 */
function Entries({ kind, me = "" }: { kind?: RutaKind; me?: string }) {
  // ?entrada=N opens that entry (an app's libreta links to its requests so); ?nueva=1 starts one.
  const [params] = useSearchParams();
  const [q, setQ] = useState(() => params.get("q") ?? "");
  const [adding, setAdding] = useState(() => params.get("nueva") === "1");
  const [open, setOpen] = useState<number | undefined>(() => Number(params.get("entrada")) || undefined);
  const { data, error, reload } = usePoll(() => api.ruta({ q: numero(q), kind }), [q, kind], 30000);
  // What is known of the open to-dos: their branches, who has them, what to confirm (Ruta 267).
  const conPendientes = !kind || kind === "pendiente";
  const { data: estados, reload: reloadEstados } = usePoll(() => (conPendientes ? api.rutaEstado() : Promise.resolve({} as Record<string, EstadoPendiente>)), [conPendientes], 30000);
  const list = (data ?? []).filter((e) => e.kind !== "vivido");
  // By category (Ruta 277): ?categoria= keeps the choice in the address, so it can be linked.
  const [categoria, setCategoriaState] = useState<FiltroCategoria>(() => (params.get("categoria") ?? "") as FiltroCategoria);
  const setCategoria = (f: FiltroCategoria) => {
    setCategoriaState(f);
    const u = new URL(location.href);
    if (f) u.searchParams.set("categoria", f); else u.searchParams.delete("categoria");
    history.replaceState(history.state, "", u);
  };
  const enCategoria = list.filter((e) => pasaCategoria(categoria, e.categoria));
  const shown = list.find((e) => e.id === open);
  const recargar = () => { reload(); reloadEstados(); };
  if (shown) return <section className="panel-entorno24 hoja-ruta24"><Pagina e={shown} me={me} estado={estados?.[shown.id]} onBack={() => setOpen(undefined)} onChange={recargar} /></section>;
  const toggleDone = (e: RutaEntry) => api.updateRuta(e.id, { ...e, done: !e.done }).then(recargar, (x) => alert(x.message));
  const porConfirmar = list.filter((e) => e.kind === "pendiente" && !e.done && (estados?.[e.id]?.porConfirmar.length ?? 0) > 0);
  return (
    <div className="hoja-vista">
      <div className="busca-ruta24">
        <Busca24 valor={q} poner={setQ} pista={t("Search by topic or number")} nombre={t("Search the Ruta…")} />
        <button type="button" className="primary" aria-expanded={adding} onClick={() => setAdding(!adding)}><G24 de={adding ? "cross" : "plus"} />{adding ? t("Close") : t("New entry")}</button>
      </div>
      {adding && <EntryForm kind={kind ?? "nota"} onDone={() => { setAdding(false); reload(); }} onCancel={() => setAdding(false)} />}
      <ErrorBox error={error} />
      {porConfirmar.length > 0 && <YaQuedaron list={porConfirmar} estados={estados ?? {}} onOpen={setOpen} onChange={recargar} />}
      {!data && !error && <EsqRenglones n={8} />}
      {data && list.length === 0 && !kind && <p className="vacio-ruta24">{q ? t("Nothing matches.") : t("Nothing here yet. Agents add decisions, manuals and to-dos as they work; you can too.")}</p>}
      <FiltroCategorias items={list} value={categoria} onChange={setCategoria} />
      {data && list.length > 0 && enCategoria.length === 0 && <p className="vacio-ruta24">{t("Nothing of this category here.")}</p>}
      {kinds.map((k) => {
        const items = enCategoria.filter((e) => e.kind === k.id);
        if (items.length === 0 && k.id !== kind) return null;
        const sec = seccionDe(k.id);
        return (
          <section key={k.id} className="panel-entorno24 grupo-ruta24" aria-label={t(k.label)}>
            <div className="cabeza-ruta24"><Loza24 de={sec.de} color={sec.color} /><div><h2>{t(sec.titulo)}</h2><p>{t(sec.linea)}</p></div></div>
            {!items.length && <p className="nada-ruta24">{q ? t("Nothing matches.") : t("Nothing here yet. Agents add decisions, manuals and to-dos as they work; you can too.")}</p>}
            {items.map((e) => (
              <div key={e.id} className="indice-fila">
                {e.kind === "pendiente" ? (
                  <button type="button" className={`check${e.done ? " on" : ""}`} aria-pressed={e.done} aria-label={t("Done")} onClick={() => toggleDone(e)}>
                    <svg width="13" height="13" viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 5 5 9-10" /></svg>
                  </button>
                ) : null}
                <button type="button" className="renglon" onClick={() => setOpen(e.id)}>
                  <span className="texto-pz24"><small>#{e.id} · {e.author} · {timeAgo(e.updatedAt)}</small><strong className={e.done ? "tachado" : undefined}>{e.title}</strong></span>
                  {!categoria && <InsigniaCategoria c={e.categoria} />}
                  {!e.done && <LoTiene q={estados?.[e.id]?.tienen[0]} corto />}
                  <G24 de="entra" />
                </button>
              </div>
            ))}
          </section>
        );
      })}
      {kind === "pendiente" && <Ir24 a="/ruta?tab=encargos">{t("See every encargo")}</Ir24>}
    </div>
  );
}

/**
 * One entry as a page of the notebook, in two tabs: «La entrada» (its text, who wrote it and when, to edit or
 * archive) and «Platicarla · N», the conversation about it (components/platica). ?platica=1 opens the second.
 * Lo vivido is never talked over with an AI.
 */
function Pagina({ e, me, estado, onBack, onChange }: { e: RutaEntry; me: string; estado?: EstadoPendiente; onBack: () => void; onChange: () => void }) {
  const [editing, setEditing] = useState(false);
  const [params] = useSearchParams();
  const platicable = e.kind !== "vivido";
  const [tab, setTab] = useState<"entrada" | "platica">(() => (platicable && params.get("platica") === "1" ? "platica" : "entrada"));
  const { data: platica, error: platicaError, reload: reloadPlatica, setData: setPlatica } = usePlatica(e.id, tab === "platica");
  const n = platica?.mensajes.filter((m) => m.tipo !== "aviso").length ?? 0;
  const tabs = [{ id: "entrada" as const, label: t("The entry") }, { id: "platica" as const, label: t("Talk it over · {n}", { n }) }];
  return (
    <div className="hoja-vista">
      <div className="hoja-cabeza">
        <div className="row">
          <button type="button" className="volver-ruta24" onClick={onBack}><G24 de="vuelve" />{t("Back to the list")}</button>
          <span className="indice-grupo" style={{ color: kindColor[e.kind] }}>{t(kindLabel[e.kind])}</span>
          {e.app && <span className="ruta-tag">{e.app}</span>}
        </div>
      </div>
      {editing ? <EntryForm initial={e} kind={e.kind} onDone={() => { setEditing(false); onChange(); }} onCancel={() => setEditing(false)} /> : (
        <>
          <h2 className="pagina-titulo">{e.title}</h2>
          {platicable && (
            <div className="pl-pestanas" role="tablist" aria-label={t("Views of the entry")}>
              {tabs.map((x) => (
                <button key={x.id} type="button" role="tab" id={`pl-tab-${x.id}-${e.id}`} aria-selected={tab === x.id} aria-controls={`pl-panel-${e.id}`}
                  className={tab === x.id ? "on" : undefined} onClick={() => setTab(x.id)}>{x.label}</button>
              ))}
            </div>
          )}
          <div id={`pl-panel-${e.id}`} role={platicable ? "tabpanel" : undefined} aria-labelledby={platicable ? `pl-tab-${tab}-${e.id}` : undefined}>
            {tab === "platica" ? (
              <Platica e={e} me={me} v={platica} error={platicaError} reload={reloadPlatica} setV={setPlatica} />
            ) : (
              <>
                {e.body && <TextoConFormato text={e.body} className="renglon-texto ruta-body" />}
                <div className="renglon-texto"><InsigniaCategoria c={e.categoria} /> <Tags tags={e.tags} /> <Author e={e} /></div>
                {e.kind === "pendiente" && !e.done && estado && <EstadoDePendiente estado={estado} />}
                {e.app && (
                  <p className="renglon-texto small">
                    {t("About {app}:", { app: e.app })} <Link to={`/apps/${e.app}/libreta`}>{t("see it in its libreta")}</Link>
                    {e.discarded && <> · {t("set aside: {why}", { why: e.discarded })}</>}
                  </p>
                )}
                <div className="row">
                  <button onClick={() => setEditing(true)}>{t("Edit")}</button>
                  <button onClick={() => confirm(t("Archive “{title}”? It disappears from the list but is kept.", { title: e.title })) && api.archiveRuta(e.id).then(() => { onChange(); onBack(); }, (x) => alert(x.message))}>{t("Archive")}</button>
                </div>
              </>
            )}
          </div>
        </>
      )}
    </div>
  );
}

/** «Lo tiene <agent> · <when>»: an agent's open cargo said it is doing this to-do (Ruta 267). */
function LoTiene({ q, corto }: { q?: EstadoPendiente["tienen"][number]; corto?: boolean }) {
  if (!q) return null;
  return (
    <span className="ruta-tiene" title={corto ? t("Cargo #{n}: {purpose}", { n: q.cargo, purpose: q.purpose }) : undefined}>
      <span className="punto" aria-hidden="true" />
      {t("{who} has it · {ago}", { who: q.llave, ago: timeAgo(q.since) })}
    </span>
  );
}

/** A merged branch, as «<branch> in main since <date> · release N». */
function RamaIntegrada({ r }: { r: EstadoPendiente["ramas"][number] }) {
  return (
    <>
      <code>{r.branch}</code>{" "}
      {r.mergedAt ? t("in main since {date}", { date: new Date(r.mergedAt).toLocaleDateString() }) : t("not merged yet")}
      {r.release ? <> · {t("release {n}", { n: r.release })}</> : null}
    </>
  );
}

/** On a to-do's page: who has it, and the branches it is worked on. */
function EstadoDePendiente({ estado }: { estado: EstadoPendiente }) {
  return (
    <div className="renglon-texto small ruta-estado">
      {estado.tienen.map((q) => (
        <p key={q.cargo}><LoTiene q={q} /> {t("Cargo #{n}: {purpose}", { n: q.cargo, purpose: q.purpose })}</p>
      ))}
      {estado.ramas.length > 0 && (
        <>
          <p><strong>{t("Its branches")}</strong></p>
          <ul>{estado.ramas.map((r) => <li key={r.branch}><RamaIntegrada r={r} /></li>)}</ul>
        </>
      )}
    </div>
  );
}

/**
 * «¿Ya quedaron?»: open to-dos a merged branch names (Ruta 267). They are not marked done by themselves, since a
 * branch may name a to-do it leaves for later: a person says «Yes, it's done» or «Still open», which keeps it out
 * until another of its branches is merged.
 */
function YaQuedaron({ list, estados, onOpen, onChange }: { list: RutaEntry[]; estados: Record<string, EstadoPendiente>; onOpen: (id: number) => void; onChange: () => void }) {
  const [busy, setBusy] = useState<number>();
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const act = (id: number, p: Promise<unknown>) => {
    setBusy(id);
    setErr(undefined);
    p.then(() => { setBusy(undefined); onChange(); }, (x) => { setBusy(undefined); setErr(x); });
  };
  return (
    <section className="quedaron" aria-labelledby="quedaron-titulo">
      <h3 id="quedaron-titulo">{t("Done already?")} <span className="muted">{list.length}</span></h3>
      <p className="small">{t("A branch that names them is in main. They are not marked by themselves: a branch may name a to-do it leaves for later.")}</p>
      {list.map((e) => {
        const st = estados[e.id];
        const r = st?.porConfirmar[0];
        return (
          <div key={e.id} className="quedaron-fila">
            <div className="quedaron-texto">
              <button type="button" className="linkish" onClick={() => onOpen(e.id)}><strong>{e.title}</strong></button>
              {r && <div className="small muted"><RamaIntegrada r={r} />{st.porConfirmar.length > 1 && <> · {tn(st.porConfirmar.length - 1, "and one more branch", "and {n} more branches")}</>}</div>}
            </div>
            <div className="quedaron-botones">
              <button className="primary" {...apagado(conexion, busy === e.id)} onClick={() => act(e.id, api.updateRuta(e.id, { ...e, done: true }))}>{t("Yes, it's done")}</button>
              <button {...apagado(conexion, busy === e.id)} onClick={() => act(e.id, api.sigueAbierto(e.id))}>{t("Still open")}</button>
            </div>
          </div>
        );
      })}
      <ErrorBox error={err} />
    </section>
  );
}

/** The head of a section of the notebook: its drawing, its name and what it holds. */
function CabezaSeccion({ id }: { id: Vista }) {
  const s = secciones.find((x) => x.id === id)!;
  return <div className="cabeza-ruta24 suelta"><Loza24 de={s.de} color={s.color} /><div><h2>{t(s.titulo)}</h2><p>{t(s.linea)}</p></div></div>;
}

/** The "Lived" tab: what people wrote about working here, in their words (agents cannot write these). */
function Vivido() {
  const [adding, setAdding] = useState(false);
  const { data, error, reload } = usePoll(() => api.ruta({ kind: "vivido" }), [], 60000);
  const [editing, setEditing] = useState<number>();
  return (
    <>
      <CabezaSeccion id="vivido" />
      <p className="sub">{t("Stories people lived, in their own words. Agents read them, with respect, but cannot write or change them: what a person lived is not a technical fact, and is not anyone else's to rewrite.")}</p>
      <button className="primary" onClick={() => setAdding(!adding)}>{adding ? t("Close") : t("Tell a story")}</button>
      {adding && <div style={{ marginTop: 12 }}><EntryForm kind="vivido" onDone={() => { setAdding(false); reload(); }} onCancel={() => setAdding(false)} /></div>}
      <ErrorBox error={error} />
      {!data && !error && <EsqRenglones />}
      {data && data.length === 0 && !adding && <div className="card empty" style={{ marginTop: 12 }}><p>{t("No stories yet.")}</p></div>}
      <div className="stack" style={{ marginTop: 16 }}>
        {data?.map((e) => editing === e.id
          ? <EntryForm key={e.id} initial={e} kind="vivido" onDone={() => { setEditing(undefined); reload(); }} onCancel={() => setEditing(undefined)} />
          : (
            <figure key={e.id} className="vivido">
              <figcaption><strong>{e.title}</strong> <Tags tags={e.tags} /></figcaption>
              <blockquote>{e.body}</blockquote>
              <div className="row between">
                <span className="small muted">— {e.author}, {new Date(e.createdAt).toLocaleDateString()}</span>
                <span className="row">
                  <button onClick={() => setEditing(e.id)}>{t("Edit")}</button>
                  <button onClick={() => confirm(t("Archive “{title}”? It disappears from the list but is kept.", { title: e.title })) && api.archiveRuta(e.id).then(reload, (x) => alert(x.message))}>{t("Archive")}</button>
                </span>
              </div>
            </figure>
          ))}
      </div>
    </>
  );
}

/**
 * The journal's Agents' sessions: each agent's turns of work (purpose, handover, what is left) and, on request, every tool call.
 */
function Cargos() {
  const { data, error } = usePoll(api.rutaActivity, [], 20000);
  const { data: comentarios, reload } = usePoll(api.comentarios, [], 20000);
  const hilos = porTrabajo(comentarios, "cargoId");
  const [showActions, setShowActions] = useState(false);
  return (
    <>
      <CabezaSeccion id="cargos" />
      <p className="sub">{t("A cargo is an agent's turn of work: taken with a purpose, handed over with what it did and what is left, so the next one (another session, another model, or a person) knows where things stand.")}</p>
      <ErrorBox error={error} />
      {!data && !error && <EsqRenglones />}
      {data && data.cargos.length === 0 && <div className="card empty"><p>{t("No agent has taken a cargo yet.")}</p></div>}
      <ol className="ruta-cargos">
        {data?.cargos.map((c) => (
          <li key={c.id} className={c.endedAt ? "" : "open"}>
            <div className="card stack">
              <div className="row between" style={{ flexWrap: "wrap" }}>
                <strong>#{c.id} · {c.purpose}</strong>
                <span className={`badge ${c.endedAt ? "ok" : "warn"}`}>{c.endedAt ? t("handed over") : t("in progress")}</span>
              </div>
              <span className="small muted">{c.keyName} · {timeAgo(c.startedAt)}{c.endedAt ? ` → ${timeAgo(c.endedAt)}` : ""}</span>
              {c.entrega && <div><div className="small muted">{t("Handover")}</div><TextoConFormato text={c.entrega} className="ruta-body" /></div>}
              {c.pendientes && <div><div className="small muted">{t("Left to do")}</div><TextoConFormato text={c.pendientes} className="ruta-body" /></div>}
              <Comentarios list={hilos.get(c.id) ?? []} cargoId={c.id} onChange={reload} />
            </div>
          </li>
        ))}
      </ol>
      {data && data.actions.length > 0 && (
        <section style={{ marginTop: 20 }}>
          <a href="#" onClick={(e) => { e.preventDefault(); setShowActions(!showActions); }}>
            {showActions ? t("Hide what agents did") : tn(data.actions.length, "Show the latest agent action", "Show the latest {n} agent actions")}
          </a>
          {showActions && (
            <div className="tabla-ruta24"><table className="ruta-actions small">
              <thead><tr><th>{t("When")}</th><th>{t("Key")}</th><th>{t("Tool")}</th><th>{t("Result")}</th></tr></thead>
              <tbody>
                {data.actions.map((a) => (
                  <tr key={a.id} title={a.args}>
                    <td>{timeAgo(a.at)}</td><td>{a.keyName}</td><td className="mono">{a.tool}</td>
                    <td>{a.ok ? "✓" : <span className="ruta-bad">✗ {a.error}</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
        </section>
      )}
    </>
  );
}

export const roleLabel: Record<AgentRole, string> = { reader: "Reader", collaborator: "Collaborator", admin: "Administrator" };

/** What a key may do and on which apps, as the keys table shows it. */
function access(k: AgentKey) {
  const apps = k.apps?.length ? k.apps.join(", ") : t("every app");
  return `${t(roleLabel[k.role] ?? "Reader")} · ${apps}`;
}

/**
 * The form to make an agent key: its name, what it may do (read, or also
 * write the Ruta and run CI), on which apps, and how many days it lasts.
 */
function NewKey({ onCreated }: { onCreated: (k: CreatedAgentKey) => void }) {
  const [name, setName] = useState("");
  const [role, setRole] = useState<AgentRole>("collaborator");
  const [apps, setApps] = useState<string[]>([]);
  const { data: allApps } = usePoll(api.apps, [], 0);
  const [days, setDays] = useState(30);
  const [modelo, setModelo] = useState<AgentModelo>("externo");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  return (
    <div className="card stack">
      <div className="form-grid">
        <label className="field"><span>{t("Name")}</span>
          <input value={name} maxLength={60} onChange={(e) => setName(e.target.value)} placeholder={t("e.g. claude on main")} />
        </label>
        <label className="field"><span>{t("Lasts")}</span>
          <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
            {[7, 30, 90].map((d) => <option key={d} value={d}>{tn(d, "{n} day", "{n} days")}</option>)}
          </select>
        </label>
        <label className="field"><span>{t("Role")}</span>
          <select value={role} onChange={(e) => setRole(e.target.value as AgentRole)}>
            <option value="collaborator">{t("Collaborator: reads, writes the Ruta (with a cargo), runs and cancels CI")}</option>
            <option value="reader">{t("Reader: reads the Ruta, apps, runs, logs and traces")}</option>
          </select>
        </label>
        <label className="field"><span>{t("Apps")}</span>
          <select multiple value={apps} onChange={(e) => setApps(Array.from(e.target.selectedOptions, (o) => o.value))} size={Math.min(6, Math.max(2, allApps?.length ?? 2))}>
            {allApps?.map((a) => <option key={a.name} value={a.name}>{a.name}</option>)}
          </select>
          <span className="small muted">{apps.length ? tn(apps.length, "only {n} app", "only {n} apps") : t("none chosen: every app")}</span>
        </label>
        <label className="field"><span>{t("Its model")}</span>
          <select value={modelo} onChange={(e) => setModelo(e.target.value as AgentModelo)}>
            <option value="externo">{t("Outside: Claude, ChatGPT or another company's model")}</option>
            <option value="interno">{t("Internal: a model running in this installation")}</option>
          </select>
          <span className="small muted">{t("A key of a model outside does not see apps whose data does not leave.")}</span>
        </label>
      </div>
      <ErrorBox error={err} />
      <div><button className="primary" disabled={busy || !name.trim()} onClick={() => {
        setBusy(true); setErr(undefined);
        api.createAgentKey({ name: name.trim(), role, apps, days, modelo }).then((k) => { setBusy(false); setName(""); onCreated(k); }, (e) => { setBusy(false); setErr(e); });
      }}>{t("Create key")}</button></div>
    </div>
  );
}

/**
 * Shown once after making a key: the key itself and how to connect an agent with it (Claude Code's command, or a JSON config).
 */
function Connect({ k, onClose }: { k: CreatedAgentKey; onClose: () => void }) {
  const cli = `claude mcp add --transport http rendimiento ${k.endpoint} --header "Authorization: Bearer ${k.token}"`;
  const json = JSON.stringify({ mcpServers: { rendimiento: { type: "http", url: k.endpoint, headers: { Authorization: "Bearer ${RENDIMIENTO_MCP_TOKEN}" } } } }, null, 2);
  const codex = `export RENDIMIENTO_MCP_TOKEN=${k.token}\ncodex mcp add rendimiento --url ${k.endpoint} --bearer-token-env-var RENDIMIENTO_MCP_TOKEN`;
  return (
    <div className="alert info stack" role="status" style={{ position: "relative" }}>
      <button type="button" className="cerrar" onClick={onClose} aria-label={t("Close")} title={t("Close")}>✕</button>
      <strong>{t("Copy the key now: it is shown only this once.")}</strong>
      <div className="row"><code className="mono ruta-token">{k.token}</code><CopyButton text={k.token} /></div>
      <div className="small">{t("In Claude Code, one command:")}</div>
      <div className="row"><pre className="mono ruta-snippet">{cli}</pre><CopyButton text={cli} /></div>
      <div className="small">{t("In Codex: keep the key in an environment variable (in your shell's profile, so it stays), then add the server:")}</div>
      <div className="row"><pre className="mono ruta-snippet">{codex}</pre><CopyButton text={codex} /></div>
      <div className="small">{t("Or, to share it with anyone who opens a repository, commit this .mcp.json and keep the key in the RENDIMIENTO_MCP_TOKEN environment variable, never in git:")}</div>
      <div className="row"><pre className="mono ruta-snippet">{json}</pre><CopyButton text={json} /></div>
      <div><button onClick={onClose}>{t("Done, I saved it")}</button></div>
    </div>
  );
}

// What /encargo asks the agent to do: leave the work in the Ruta for an
// agent to take, instead of doing it there and then.
const encargoInstrucciones = `Use the rendimiento MCP tools to leave an encargo (a piece of work) for an agent to take later; do not do the work yourself.

1. If you have no cargo open, take one with cargo_tomar (purpose: leave an encargo).
2. Create it with encargo_crear: a short title of what needs doing; the app, when this repository or the request makes it clear; and in the body what is known, where to look, and how to know it is done.
3. Answer with the encargo's number, and hand your cargo over with cargo_entregar.

What to ask for:`;

/**
 * The /encargo shortcut for Claude Code and Codex: from a person's own
 * agent, one line leaves work in the Ruta, filled in as an encargo should be.
 */
function Atajo() {
  const claude = `---\ndescription: Leave an encargo in rendimiento's Ruta for an agent to take\nargument-hint: what needs doing\n---\n${encargoInstrucciones} $ARGUMENTS\n`;
  const codex = `---\nname: encargo\ndescription: Leave an encargo in rendimiento's Ruta for an agent to take, when the person asks to leave work for later or for another agent.\n---\n${encargoInstrucciones} what the person asked for.\n`;
  return (
    <details className="card" style={{ marginTop: 16 }}>
      <summary className="small"><strong>{t("The /encargo shortcut")}</strong> · {t("leave work for agents from your own Claude Code or Codex")}</summary>
      <div className="stack" style={{ marginTop: 8 }}>
        <div className="small">{t("Claude Code: save this as .claude/commands/encargo.md (in a repository) or ~/.claude/commands/encargo.md (everywhere), then type /encargo and what needs doing.")}</div>
        <div className="row"><pre className="mono ruta-snippet">{claude}</pre><CopyButton text={claude} /></div>
        <div className="small">{t("Codex: save this as ~/.codex/skills/encargo/SKILL.md, then ask it to leave an encargo.")}</div>
        <div className="row"><pre className="mono ruta-snippet">{codex}</pre><CopyButton text={codex} /></div>
        <div className="small muted">{t("The encargo then says who asked and through which agent; another agent takes it from the Ruta.")}</div>
      </div>
    </details>
  );
}

/**
 * The Keys tab: the agents' keys with their state (active, expired, revoked), and making or revoking one.
 */
function Keys() {
  const { data, error, reload } = usePoll(api.agentKeys, [], 30000);
  const [created, setCreated] = useState<CreatedAgentKey>();
  const now = Date.now();
  const state = (k: AgentKey) =>
    k.revokedAt ? t("revoked") : new Date(k.expiresAt).getTime() < now ? t("expired") : t("active");
  return (
    <>
      <CabezaSeccion id="llaves" />
      <p className="sub">{t("Agents connect to the Ruta over MCP with a key. A key is shown once, stored only as a hash, always expires, and can be revoked here at any time. Everything an agent does with it is recorded in the journal's Agents' sessions.")}</p>
      {created ? <Connect k={created} onClose={() => setCreated(undefined)} /> : <NewKey onCreated={(k) => { setCreated(k); reload(); }} />}
      <ErrorBox error={error} />
      <div className="tabla-ruta24"><table className="ruta-actions small" style={{ marginTop: 16 }}>
        <thead><tr><th>{t("Name")}</th><th>{t("Access")}</th><th>{t("Model")}</th><th>{t("State")}</th><th>{t("Expires")}</th><th>{t("Last used")}</th><th /></tr></thead>
        <tbody>
          {data?.map((k) => (
            <tr key={k.id} className={k.revokedAt ? "muted" : ""}>
              <td>{k.name}</td>
              <td>{access(k)}</td>
              <td>
                {k.revokedAt ? (k.modelo === "interno" ? t("internal") : t("outside")) : (
                  <select className="small" aria-label={t("Model of {name}", { name: k.name })} value={k.modelo ?? "externo"}
                    onChange={(e) => api.setAgentKeyModelo(k.id, e.target.value as AgentModelo).then(reload, (er) => alert(er.message))}>
                    <option value="externo">{t("outside")}</option>
                    <option value="interno">{t("internal")}</option>
                  </select>
                )}
              </td>
              <td>{state(k)}</td>
              <td>{new Date(k.expiresAt).toLocaleDateString()}</td>
              <td>{k.lastUsedAt ? timeAgo(k.lastUsedAt) : t("never")}</td>
              <td>{!k.revokedAt && (
                <button onClick={() => confirm(t("Revoke “{name}”? Agents using it lose access at once.", { name: k.name })) && api.revokeAgentKey(k.id).then(reload, (e) => alert(e.message))}>{t("Revoke")}</button>
              )}</td>
            </tr>
          ))}
        </tbody>
      </table></div>
      <Atajo />
    </>
  );
}

/** The notebook's sections: what each answers, what it holds and its drawing. */
interface SeccionCuaderno { id: Vista; titulo: string; pregunta: string; linea: string; de: Glifo24; color: "maiz" | "anil" | "nopal" | "rosa" | "arena" | "teja" }
const secciones: SeccionCuaderno[] = [
  { id: "pendientes", titulo: "To-dos", pregunta: "What is left to do?", linea: "Open ideas and tasks still to be solved.", de: "clock", color: "maiz" },
  { id: "decisiones", titulo: "Decisions", pregunta: "Why was it chosen so?", linea: "What was agreed, its reasons and the alternatives considered.", de: "branch", color: "anil" },
  { id: "manuales", titulo: "Manuals", pregunta: "How is it done?", linea: "Steps to do a task or solve a known failure.", de: "libro", color: "nopal" },
  { id: "notas", titulo: "Notes and proposals", pregunta: "What ideas are being explored?", linea: "Drafts, observations and designs to look at.", de: "libreta", color: "rosa" },
  { id: "vivido", titulo: "Lo vivido", pregunta: "How did people live it?", linea: "Personal stories, in the words of who lived them.", de: "corazon", color: "rosa" },
  { id: "cargos", titulo: "Agents' sessions", pregunta: "What did each agent do?", linea: "Each session is called a cargo: its purpose, what it handed over and what was left.", de: "bot", color: "anil" },
  { id: "llaves", titulo: "Access keys", pregunta: "Who may come in?", linea: "The agents' credentials, what they may do and until when.", de: "llave", color: "maiz" },
];
const seccionDe = (kind: RutaKind) => secciones.find((x) => kindOf[x.id] === kind)!;

/** One section of the notebook as a card: how many it holds, what it answers and the latest in it. */
function TarjetaSeccion({ s, n, ultimo }: { s: SeccionCuaderno; n?: number; ultimo?: { a: string; texto: string } }) {
  return (
    <article className="panel-entorno24 seccion-ruta24">
      <Link className="abre-seccion24" to={`/ruta?tab=${s.id}`}><Loza24 de={s.de} color={s.color} /><h3>{t(s.titulo)}</h3>{n !== undefined && <b>{n}</b>}<G24 de="entra" /></Link>
      <strong>{t(s.pregunta)}</strong>
      <p>{t(s.linea)}</p>
      {ultimo && <Link className="ultimo-ruta24" to={ultimo.a}>{ultimo.texto}</Link>}
    </article>
  );
}

/** The notebook: its search, its sections as cards, and at its side the latest entries, the keys and what each word means. */
function Cuaderno() {
  const [q, setQ] = useState("");
  const { data: entradas, error } = usePoll(() => api.ruta(), [], 60000);
  const { data: actividad } = usePoll(api.rutaActivity, [], 60000);
  const { data: llaves } = usePoll(() => (session.role === "admin" ? api.agentKeys().catch(() => []) : Promise.resolve([])), [], 0);
  const { data: hallado } = usePoll(() => (q.trim() ? api.ruta({ q: numero(q) }) : Promise.resolve(undefined)), [q], 0);
  const activas = (llaves ?? []).filter((k) => !k.revokedAt && new Date(k.expiresAt).getTime() > Date.now());
  const de = (k: RutaKind) => (entradas ?? []).filter((e) => e.kind === k && !e.done);
  const enlace = (e: RutaEntry) => `/ruta?tab=${e.kind === "vivido" ? "vivido" : "ruta"}&entrada=${e.id}`;
  const tarjeta = (s: SeccionCuaderno) => {
    const kind = s.id === "vivido" ? "vivido" : kindOf[s.id];
    if (s.id === "cargos") {
      const c = actividad?.cargos[0];
      return <TarjetaSeccion key={s.id} s={s} n={actividad?.cargos.length} ultimo={c && { a: "/ruta?tab=cargos", texto: `#${c.id} · ${c.keyName} · ${c.purpose}` }} />;
    }
    if (s.id === "llaves") return <TarjetaSeccion key={s.id} s={s} n={activas.length} ultimo={activas[0] && { a: "/ruta?tab=llaves", texto: activas[0].name }} />;
    const suyas = kind ? de(kind) : [];
    return <TarjetaSeccion key={s.id} s={s} n={entradas && suyas.length} ultimo={suyas[0] && { a: enlace(suyas[0]), texto: `#${suyas[0].id} · ${suyas[0].title}` }} />;
  };
  const fila = (e: RutaEntry) => {
    const s = e.kind === "vivido" ? secciones[4] : seccionDe(e.kind);
    return <Renglon24 key={e.id} a={enlace(e)} icono={<Loza24 de={s.de} color={s.color} />} titulo={e.title} sub={`${t(s.titulo)} · #${e.id} · ${timeAgo(e.updatedAt)}`} />;
  };
  return (
    <div className="vista-cuaderno">
      <div className="busca-ruta24">
        <Busca24 valor={q} poner={setQ} pista={t("Search by topic or number")} nombre={t("Search the Ruta…")} />
        <Link className="btn primary" to="/ruta?tab=ruta&nueva=1"><G24 de="plus" />{t("New entry")}</Link>
      </div>
      <ErrorBox error={error} />
      {q.trim() ? (
        <section aria-label={t("What was found")} className="panel-entorno24">
          <div className="cabeza-entorno24"><h2>{t("What was found")}</h2></div>
          {!hallado && <EsqRenglones n={4} />}
          {hallado && !hallado.length && <p className="nada-ruta24">{t("Nothing matches.")}</p>}
          {hallado?.slice(0, 30).map(fila)}
        </section>
      ) : !entradas ? !error && <EsqCuaderno /> : (
        <div className="cuaderno-ruta24">
          <div>
            <h2>{t("The team's guide")}</h2>
            <div className="secciones-ruta24">{secciones.slice(0, 4).map(tarjeta)}</div>
            <h2>{t("People and agents")}</h2>
            <div className="secciones-ruta24">{secciones.slice(4, 6).map(tarjeta)}</div>
          </div>
          <aside>
            <div className="fila-entorno24 entre-entorno24"><h2>{t("To look up")}</h2><Ir24 a="/ruta?tab=ruta">{t("The whole index")}</Ir24></div>
            <section className="panel-entorno24" aria-label={t("To look up")}>
              {entradas.filter((e) => e.kind !== "vivido").slice(0, 4).map(fila)}
              {!entradas.some((e) => e.kind !== "vivido") && <p className="nada-ruta24">{t("Nothing here yet. Agents add decisions, manuals and to-dos as they work; you can too.")}</p>}
            </section>
            {session.role === "admin" && <><h2>{t("Administration")}</h2>{tarjeta(secciones[6])}</>}
            <section className="panel-entorno24" aria-label={t("What each word means")}>
              <Pliegue24 titulo={t("To-do or encargo?")}><p>{t("A to-do is an idea kept for later. An encargo is work an agent takes, does and hands over for you to review.")}</p></Pliegue24>
              <Pliegue24 titulo={t("Note or decision?")}><p>{t("A note explores; a decision says what was chosen and why, so nobody argues it again without knowing.")}</p></Pliegue24>
              <Pliegue24 titulo={t("Encargo or cargo?")}><p>{t("An encargo is the work; a cargo is an agent's session, which may do several or none.")}</p></Pliegue24>
              <Pliegue24 titulo={t("Why is it called la Ruta?")}><p>{t("No monarch makes the whole journey; it takes several generations, and still they find the same forests in Michoacán. Each agent session is one generation: the Ruta keeps the way. Decisions with their reasons, manuals, to-dos, and what each agent handed over, for the next one, whoever it is.")}</p></Pliegue24>
            </section>
          </aside>
        </div>
      )}
    </div>
  );
}

/** The sections of the Ruta under its town. */
const lugares = (): Seccion[] => [
  { to: "/ruta", title: t("For you"), caption: t("What waits for your review"), icon: <G24 de="charola" />, mark: "sprout" },
  { to: "/ruta?tab=encargos", title: t("Encargos"), caption: t("Tasks and who has them"), icon: <G24 de="libreta" />, mark: "orbit" },
  { to: "/ruta?tab=agente", title: t("Agents"), caption: t("Who works on what"), icon: <G24 de="bot" />, mark: "nopal-pz24" },
  { to: "/ruta?tab=aprendido", title: t("Learned"), caption: t("Lessons and what they avoid"), icon: <G24 de="foco" />, mark: "sprout" },
  { to: "/ruta?tab=cuaderno", title: t("Journal"), caption: t("Notes and decisions"), icon: <G24 de="libro" />, mark: "bot" },
];

/**
 * The Ruta page: the platform's memory, kept by people and agents. It opens on «Para usted», what waits
 * for the person; the encargos, the agents, what was learned and the notebook are its other places.
 */
export function Ruta({ me = "" }: { me?: string }) {
  // ?tab= opens a view (a run's "Ask an agent" lands on encargos); ?entrada=N an entry of the index; ?encargo=N an encargo.
  const [params] = useSearchParams();
  const { hash } = useLocation();
  const navigate = useNavigate();
  const asked = params.get("tab") as Vista;
  const vista: Vista = vistas.includes(asked) ? asked : params.has("entrada") ? "ruta" : params.has("encargo") ? "encargos" : "para-usted";
  // The links of before, /ruta?tab=encargos#encargo-N, open its page too.
  const viejo = vista === "encargos" ? Number(/^#encargo-(\d+)$/.exec(hash)?.[1]) || 0 : 0;
  useEffect(() => { if (viejo) navigate(fichaDe(viejo), { replace: true }); }, [viejo, navigate]);
  const encargo = vista === "encargos" ? viejo || Number(params.get("encargo")) || 0 : 0;
  const { data: cola, error: colaError, reload: reloadCola } = useCola();
  const [dicho, setDicho] = useState("");
  const enCuaderno = delCuaderno.includes(vista);
  useEffect(() => { window.scrollTo({ top: 0 }); }, [vista, encargo]);
  const lema = encargo ? t("How it goes, what was said and the evidence.")
    : vista === "para-usted" ? dicho || t("What waits for your word, and what agents do meanwhile.")
    : vista === "encargos" ? t("The tasks by state, and who takes care of each.")
    : vista === "agente" ? t("What each agent does, and what it may do.")
    : vista === "aprendido" ? t("What each part of rendimiento learned from what happened, and what you teach it.")
    : t("Find what was decided, how to solve a failure or what an agent left.");
  const actual = enCuaderno ? "/ruta?tab=cuaderno" : vista === "para-usted" ? "/ruta" : `/ruta?tab=${vista}`;
  const otras = secciones.filter((x) => x.id !== vista && (x.id !== "llaves" || session.role === "admin"));
  return (
    <div className="ruta24 ropa-pz24">
      <Cabeza24 icono="libro" rastro={enCuaderno ? t("La Ruta · The team's memory") : t("The team's memory")} titulo={enCuaderno ? t("The journal") : t("La Ruta")}
        motivo="monarcas" nombre={t("Places of the Ruta")} secciones={lugares()} actual={actual}><p>{lema}</p></Cabeza24>
      <div className="ruta-vista" key={`${vista}${encargo}`}>
        {vista === "para-usted" && <ParaUsted cola={cola} onCola={reloadCola} decir={setDicho} />}
        {vista === "encargos" && (encargo ? <FichaEncargo id={encargo} cola={cola} onCola={reloadCola} /> : <Encargos cola={cola} onCola={reloadCola} />)}
        {vista === "agente" && <Agente cola={cola} error={colaError} onChange={reloadCola} />}
        {vista === "aprendido" && <LoAprendido />}
        {vista === "cuaderno" && <Cuaderno />}
        {enCuaderno && vista !== "cuaderno" && (
          <div className="cuaderno-ruta24">
            <div>
              <Volver24 a="/ruta?tab=cuaderno">{t("The journal's index")}</Volver24>
              {(vista === "ruta" || kindOf[vista]) && <Entries key={`${vista}${params.get("entrada") ?? ""}`} kind={kindOf[vista]} me={me} />}
              {vista === "vivido" && <Vivido />}
              {vista === "cargos" && <Cargos />}
              {vista === "llaves" && <Keys />}
            </div>
            <aside>
              <h2 id="otras-secciones">{t("Other sections")}</h2>
              <nav className="panel-entorno24" aria-labelledby="otras-secciones">
                {otras.map((x) => <Renglon24 key={x.id} a={`/ruta?tab=${x.id}`} icono={<Loza24 de={x.de} color={x.color} />} titulo={t(x.titulo)} sub={t(x.pregunta)} />)}
              </nav>
            </aside>
          </div>
        )}
      </div>
    </div>
  );
}
