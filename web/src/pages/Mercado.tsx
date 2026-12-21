// El Mercado: web pages for people who don't write code. Each page is a
// puesto (a market stall): filled in a form here, rendered and kept by
// rendimiento in its own repository (internal/mercado), deployed like any app.
import { useEffect, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { ErrorBox, usePoll } from "../components/ui";
import { api, session, timeAgo, type Pagina, type PaletaPagina, type Puesto, type TipoEnlace, type TipoPagina } from "../api";
import { t, tn } from "../i18n";
import { marchita } from "./Dashboard";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { Ficha24, Pliegue24 } from "../cotija/Entorno24";
import { G24, Renglon24, Segmentos24, Volver24 } from "../cotija/Piezas24";
import { Hoja24, Plaza24 } from "../cotija/Plaza24";
import { colorDeTipo, Puesto24 } from "../cotija/Puesto24";

const tipos: { id: TipoPagina; titulo: () => string; texto: () => string }[] = [
  { id: "personal", titulo: () => t("Personal"), texto: () => t("About you, and where to find you.") },
  { id: "negocio", titulo: () => t("Business"), texto: () => t("What you offer, your hours and how to reach you.") },
  { id: "evento", titulo: () => t("Event"), texto: () => t("When and where, and the story behind it.") },
  { id: "portafolio", titulo: () => t("Portfolio"), texto: () => t("Your work, in photos.") },
];

const paletas: { id: PaletaPagina; nombre: () => string; colores: [string, string] }[] = [
  { id: "cempasuchil", nombre: () => t("Cempasúchil"), colores: ["#E8890C", "#F2C14E"] },
  { id: "grana", nombre: () => t("Grana"), colores: ["#8E1B2C", "#E9B824"] },
  { id: "anil", nombre: () => t("Añil"), colores: ["#23408E", "#E8890C"] },
  { id: "nopal", nombre: () => t("Nopal"), colores: ["#3E7B3A", "#E9B824"] },
  { id: "rosa", nombre: () => t("Rosa mexicano"), colores: ["#D6246E", "#23408E"] },
];

const enlaceTipos: { id: TipoEnlace; nombre: () => string; ejemplo: string }[] = [
  { id: "instagram", nombre: () => "Instagram", ejemplo: "@usuario" },
  { id: "facebook", nombre: () => "Facebook", ejemplo: "usuario" },
  { id: "tiktok", nombre: () => "TikTok", ejemplo: "@usuario" },
  { id: "whatsapp", nombre: () => "WhatsApp", ejemplo: "+52 55 1234 5678" },
  { id: "telefono", nombre: () => t("Phone"), ejemplo: "+52 55 1234 5678" },
  { id: "correo", nombre: () => t("Email"), ejemplo: "nombre@example.com" },
  { id: "web", nombre: () => t("Website"), ejemplo: "example.com" },
];

/** Details each kind of page suggests, as empty rows to fill. */
function sugeridos(tipo: TipoPagina): { etiqueta: string; texto: string }[] {
  switch (tipo) {
    case "negocio": return [{ etiqueta: t("Hours"), texto: "" }, { etiqueta: t("Address"), texto: "" }];
    case "evento": return [{ etiqueta: t("Date"), texto: "" }, { etiqueta: t("Time"), texto: "" }, { etiqueta: t("Place"), texto: "" }];
    default: return [];
  }
}

const tipoNombre = (id: TipoPagina) => tipos.find((x) => x.id === id)?.titulo() ?? id;

const linea = () => t("Walk the stalls, or open yours to show a business, an event, your work or your story.");

/** How a stall is: withered, online or being built. */
function EstadoPuesto({ p }: { p: Puesto }) {
  if (marchita(p)) return <Ficha24 tono="bad">{t("Withered stall")}</Ficha24>;
  return p.status.services?.some((x) => x.url) ? <Ficha24 tono="ok">{t("Online")}</Ficha24> : <Ficha24 tono="run">{t("Being built…")}</Ficha24>;
}

/**
 * The Mercado page: every stall (a page made from a form) as a card with its drawing; ?puesto= opens one as its visitors
 * see it, with its state, address, owner and last change.
 */
export function Mercado() {
  const { data, error } = usePoll(api.mercado, [], 15000);
  const [params] = useSearchParams();
  const pedido = params.get("puesto");
  const elegido = data?.puestos.find((p) => p.app === pedido);
  if (elegido) return (
    <Plaza24 lugar="mercado" linea={linea()}>
      <Volver24 a="/mercado">{t("Market")}</Volver24>
      <PuestoVista key={elegido.app} p={elegido} />
    </Plaza24>
  );
  return (
    <Plaza24 lugar="mercado" linea={linea()}>
      <ErrorBox error={error} />
      {data && pedido && <p className="alert">{t("There is no stall «{app}» here.", { app: pedido })}</p>}
      {data && !data.enabled && (
        <Hoja24 titulo={t("The Mercado is not set up yet.")}>
          <p>{t("Its pages live in a GitHub organization of their own: set PAGES_ORG to it, install the GitHub App there for all repositories, and give the App the Administration permission (it creates each page's repository).")}</p>
        </Hoja24>
      )}
      {(data?.enabled || (!data && !error)) && (
        <>
          <div className="alto-plaza24 suelto">
            <div><h2>{t("The stalls of the plaza")}</h2><small>{data ? tn(data.puestos.length, "{n} page, made by people who don't write code", "{n} pages, made by people who don't write code") : t("Loading…")}</small></div>
            <Link to="/mercado/nuevo" className="btn primary"><G24 de="plus" /> {t("Open a stall")}</Link>
          </div>
          {!data && <Esqueleto className="puestos-plaza24">{[1, 2, 3].map((i) => <Hueso key={i} h={330} r={18} />)}</Esqueleto>}
          {data?.puestos.length === 0 && <div className="vacio-plaza24"><p>{t("No stalls yet. Yours can be the first.")}</p></div>}
          {!!data?.puestos.length && (
            <ul className="puestos-plaza24">
              {data.puestos.map((p) => (
                <li key={p.appId} className={marchita(p) ? "caida" : undefined}>
                  <Puesto24 tipo={p.tipo} />
                  <div>
                    <div className="alto-plaza24"><small>{tipoNombre(p.tipo)}</small><EstadoPuesto p={p} /></div>
                    <h3>{p.nombre}</h3>
                    <p>{t("By @{who} · changed {when}", { who: p.owner, when: timeAgo(p.updatedAt) })}</p>
                  </div>
                  <footer>
                    <Link to={`/mercado?puesto=${encodeURIComponent(p.app)}`} aria-label={t("Visit {name}", { name: p.nombre })}>{t("Visit")} <G24 de="arrow" /></Link>
                    <Link to={`/mercado/${p.app}`} aria-label={t("Edit {name}", { name: p.nombre })}><G24 de="lapiz" /> {t("Edit")}</Link>
                  </footer>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
      {session.operator && session.cluster && (
        <section className="hoja-plaza24 plegada-plaza24"><Renglon24 a="/addons" de="boxes" titulo={t("Add-ons of the platform")} sub={t("The services behind the apps.")} /></section>
      )}
    </Plaza24>
  );
}

/** A page as its visitors see it, as on a phone or as wide as it fits. */
function Vista({ html, fallo, direccion }: { html?: string; fallo?: string; direccion: string }) {
  const [ancho, setAncho] = useState<"telefono" | "escritorio">("telefono");
  return (
    <section className={`vista-plaza24 en-${ancho}`} aria-label={t("Preview")}>
      <div className="alto-plaza24">
        <strong>{t("Preview")}</strong>
        <Segmentos24 nombre={t("The preview's width")} valor={ancho} poner={setAncho} opciones={[{ id: "telefono", texto: t("On a phone") }, { id: "escritorio", texto: t("On a desk") }]} />
      </div>
      {html ? <iframe title={t("Preview")} sandbox="" srcDoc={html} /> : fallo ? <div className="vacio-plaza24">{fallo}</div> : (
        <Esqueleto className="esq-pagina">
          <Hueso h={22} w="40%" /><Hueso h={140} r={12} /><Hueso className="esq-titulo" w="70%" />
          <Hueso className="esq-renglon" w="92%" /><Hueso className="esq-renglon" w="80%" /><Hueso h={40} w="55%" r={999} />
        </Esqueleto>
      )}
      {html && fallo && <p className="alert">{fallo}</p>}
      <small>{direccion || "…"}</small>
    </section>
  );
}

/** One stall: its page as built from its form, beside its state and what to do with it. */
function PuestoVista({ p }: { p: Puesto }) {
  const [html, setHtml] = useState<string>();
  const [fallo, setFallo] = useState<string>();
  const [dominio, setDominio] = useState("");
  useEffect(() => {
    let vivo = true;
    api.puesto(p.app)
      .then((r) => { if (vivo) setDominio(r.dominio); return api.previewPagina({ ...vacia, ...r.pagina }, r.dominio); })
      .then((r) => vivo && setHtml(r.html), (e) => vivo && setFallo(e instanceof Error ? e.message : String(e)));
    return () => { vivo = false; };
  }, [p.app, p.updatedAt]);
  const url = p.status.services?.find((s) => s.url)?.url;
  return (
    <div className="cartas-plaza24">
      <Vista html={html} fallo={fallo} direccion={dominio} />
      <Hoja24 sobre={<span style={{ color: `color-mix(in srgb, ${colorDeTipo(p.tipo)} 55%, var(--text))` }}>{tipoNombre(p.tipo)}</span>} titulo={p.nombre}>
        <EstadoPuesto p={p} />
        <dl className="hechos-plaza24">
          <div><dt>{t("Address")}</dt><dd>{url ? <a href={url} target="_blank" rel="noreferrer">{url.replace(/^https?:\/\//, "")}</a> : dominio || "—"}</dd></div>
          <div><dt>{t("Stall of")}</dt><dd>@{p.owner}</dd></div>
          <div><dt>{t("Last change")}</dt><dd>{timeAgo(p.updatedAt)}</dd></div>
        </dl>
        <Link to={`/mercado/${p.app}`} className="btn primary ancho-plaza24">{t("Change it")} <G24 de="lapiz" /></Link>
        <Pliegue24 titulo={t("Technical details")}>
          <p>{t("This stall is an app like any other, with its runs, releases and address.")}</p>
          <Link to={`/apps/${p.app}`} className="enlace-plaza24">{t("Open {app}", { app: p.app })} <G24 de="arrow" /></Link>
          {url && <a href={url} target="_blank" rel="noreferrer" className="enlace-plaza24">{t("See it online ↗")}</a>}
        </Pliegue24>
      </Hoja24>
    </div>
  );
}

/** An address word from a name: "Pastelería Ana" → "pasteleria-ana". */
function palabra(s: string): string {
  let w = s.normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40).replace(/-+$/, "");
  if (w && !/^[a-z]/.test(w)) w = "p-" + w;
  return w;
}

/** Shrinks a photo in the browser, so pages stay light: at most 1600 px, as JPEG. */
async function achicar(file: File): Promise<string> {
  const img = await createImageBitmap(file);
  const scale = Math.min(1, 1600 / Math.max(img.width, img.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(img.width * scale);
  canvas.height = Math.round(img.height * scale);
  const ctx = canvas.getContext("2d")!;
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
  return canvas.toDataURL("image/jpeg", 0.85);
}

const vacia: Pagina = { tipo: "personal", idioma: "es", nombre: "", paleta: "cempasuchil", detalles: [], enlaces: [{ tipo: "instagram", valor: "" }], galeria: [] };

/** The stall form: opening a new one or changing one, with a live preview of the page. */
export function PuestoEditor() {
  const { app } = useParams();
  const nuevo = !app;
  const nav = useNavigate();
  const [params] = useSearchParams();
  const [pagina, setPagina] = useState<Pagina>(vacia);
  const [cargada, setCargada] = useState(nuevo);
  const [dominio, setDominio] = useState("");
  const [sub, setSub] = useState("");
  const [subTocado, setSubTocado] = useState(false);
  const [zona, setZona] = useState("");
  const [zonas, setZonas] = useState<string[]>([]);
  const [error, setError] = useState<unknown>();
  const [guardando, setGuardando] = useState(false);
  const [guardado, setGuardado] = useState(false);

  useEffect(() => {
    if (nuevo) {
      api.zones().then((z) => { setZonas(z); setZona(z[0] ?? ""); }).catch(setError);
      return;
    }
    api.puesto(app!).then((r) => { setPagina({ ...vacia, ...r.pagina }); setDominio(r.dominio); setCargada(true); }).catch(setError);
  }, [app, nuevo]);

  const direccion = nuevo ? (sub && zona ? `${sub}.${zona}` : "") : dominio;
  const set = (patch: Partial<Pagina>) => { setPagina((p) => ({ ...p, ...patch })); setGuardado(false); };
  const ponerNombre = (nombre: string) => {
    set({ nombre });
    if (nuevo && !subTocado) setSub(palabra(nombre));
  };
  const ponerTipo = (tipo: TipoPagina) => {
    const vacios = (pagina.detalles ?? []).every((d) => !d.texto.trim());
    set({ tipo, ...(vacios ? { detalles: sugeridos(tipo) } : {}) });
  };

  // The preview: the same HTML the page will have, a moment after each change.
  const [html, setHtml] = useState("");
  const [errorVista, setErrorVista] = useState("");
  useEffect(() => {
    if (!cargada) return;
    const timer = setTimeout(() => {
      api.previewPagina(pagina, nuevo ? undefined : dominio)
        .then((r) => { setHtml(r.html); setErrorVista(""); })
        .catch((e) => setErrorVista(e instanceof Error ? e.message : String(e)));
    }, 500);
    return () => clearTimeout(timer);
  }, [pagina, cargada, dominio, nuevo]);

  const fotoSrc = (f: string) => (f.startsWith("data:") ? f : `https://${dominio}/${f}`);

  const publicar = async () => {
    setGuardando(true);
    setError(undefined);
    try {
      if (nuevo) {
        const a = await api.openPuesto(pagina, direccion);
        nav(`/mercado/${a.name}?nuevo=1`);
      } else {
        await api.savePuesto(app!, pagina);
        setGuardado(true);
      }
    } catch (e) {
      setError(e);
    } finally {
      setGuardando(false);
    }
  };

  const detalles = pagina.detalles ?? [];
  const enlaces = pagina.enlaces ?? [];
  const galeria = pagina.galeria ?? [];
  const fotos = (pagina.foto ? 1 : 0) + galeria.length;

  return (
    <Plaza24 lugar="mercado" linea={linea()}>
      <Volver24 a={nuevo ? "/mercado" : `/mercado?puesto=${app}`}>{nuevo ? t("Market") : pagina.nombre || t("Your stall")}</Volver24>
      {params.get("nuevo") && (
        <div className="card aviso-ok">
          <strong>{t("Your stall is open.")}</strong>{" "}
          {t("rendimiento is building it: in a few minutes it will be at {url}. You can keep changing it here; every save publishes it again.", { url: `https://${dominio}` })}
        </div>
      )}
      <ErrorBox error={error} />
      <div className="cartas-plaza24 editor-plaza24">
        <div className="hoja-plaza24 editor-form">
          <div className="alto-plaza24"><div><small>{nuevo ? t("Open a stall") : t("Your stall")}</small><h2>{nuevo ? t("What do you want to share?") : pagina.nombre || t("Your stall")}</h2></div></div>
          <fieldset>
            <legend>{t("What kind of page?")}</legend>
            <div className="tipos-pagina">
              {tipos.map((x) => (
                <label key={x.id} className={`tipo-pagina${pagina.tipo === x.id ? " elegido" : ""}`} style={{ ["--toldo" as string]: colorDeTipo(x.id) }}>
                  <input type="radio" name="tipo" checked={pagina.tipo === x.id} onChange={() => ponerTipo(x.id)} />
                  <strong>{x.titulo()}</strong>
                  <span className="small muted">{x.texto()}</span>
                </label>
              ))}
            </div>
          </fieldset>

          <fieldset>
            <legend>{t("Its name")}</legend>
            <label className="campo">{t("Name")}
              <input value={pagina.nombre} maxLength={80} placeholder={t("e.g. Pastelería Ana")} onChange={(e) => ponerNombre(e.target.value)} />
            </label>
            <label className="campo">{t("A line under the name (optional)")}
              <input value={pagina.lema ?? ""} maxLength={160} placeholder={t("e.g. Cakes made by hand, since 1998")} onChange={(e) => set({ lema: e.target.value })} />
            </label>
            {nuevo ? (
              <label className="campo">{t("Its address")}
                <div className="domain-input">
                  <input value={sub} placeholder="pasteleria-ana" onChange={(e) => { setSub(palabra(e.target.value) || e.target.value.toLowerCase()); setSubTocado(true); }} />
                  <span>.</span>
                  <select value={zona} onChange={(e) => setZona(e.target.value)}>
                    {zonas.map((z) => <option key={z} value={z}>{z}</option>)}
                  </select>
                </div>
                <span className="small muted">{direccion ? `https://${direccion}` : t("One word: letters, numbers and hyphens.")}</span>
              </label>
            ) : (
              <div className="small">{t("Address")}: <a href={`https://${dominio}`} target="_blank" rel="noreferrer">https://{dominio}</a></div>
            )}
          </fieldset>

          <fieldset>
            <legend>{t("Colors")}</legend>
            <div className="paletas">
              {paletas.map((x) => (
                <label key={x.id} className={`paleta${pagina.paleta === x.id ? " elegido" : ""}`}>
                  <input type="radio" name="paleta" checked={pagina.paleta === x.id} onChange={() => set({ paleta: x.id })} />
                  <span className="paleta-muestra" style={{ background: `linear-gradient(135deg, ${x.colores[0]} 55%, ${x.colores[1]} 55%)` }} aria-hidden="true" />
                  <span className="small">{x.nombre()}</span>
                </label>
              ))}
            </div>
          </fieldset>

          <fieldset>
            <legend>{t("Main photo")}</legend>
            <div className="row">
              {pagina.foto && <img className="foto-mini redonda" src={fotoSrc(pagina.foto)} alt="" />}
              <label className="btn">
                {pagina.foto ? t("Change the photo") : t("Choose a photo")}
                <input type="file" accept="image/*" hidden onChange={async (e) => {
                  const f = e.target.files?.[0];
                  e.target.value = "";
                  if (f) set({ foto: await achicar(f) });
                }} />
              </label>
              {pagina.foto && <button className="btn ghost" onClick={() => set({ foto: undefined })}>{t("Remove")}</button>}
            </div>
            <span className="small muted">{t("A photo of you, your logo or your place. It shows round, at the top.")}</span>
          </fieldset>

          <fieldset>
            <legend>{t("Tell its story")}</legend>
            <textarea rows={7} maxLength={4000} value={pagina.sobre ?? ""} onChange={(e) => set({ sobre: e.target.value })}
              placeholder={t("Who you are, what you do, what makes it special. Leave a blank line between paragraphs.")} />
          </fieldset>

          <fieldset>
            <legend>{t("Details")}</legend>
            {detalles.map((d, i) => (
              <div key={i} className="fila-editor">
                <input value={d.etiqueta} maxLength={40} placeholder={t("e.g. Hours")} onChange={(e) => set({ detalles: detalles.map((x, j) => (j === i ? { ...x, etiqueta: e.target.value } : x)) })} />
                <input value={d.texto} maxLength={300} placeholder={t("e.g. Monday to Saturday, 9 to 6")} onChange={(e) => set({ detalles: detalles.map((x, j) => (j === i ? { ...x, texto: e.target.value } : x)) })} />
                <button className="btn ghost" aria-label={t("Remove")} onClick={() => set({ detalles: detalles.filter((_, j) => j !== i) })}>✕</button>
              </div>
            ))}
            {detalles.length < 8 && <button className="btn" onClick={() => set({ detalles: [...detalles, { etiqueta: "", texto: "" }] })}>{t("Add a detail")}</button>}
          </fieldset>

          <fieldset>
            <legend>{t("Where to find you")}</legend>
            {enlaces.map((e, i) => (
              <div key={i} className="fila-editor">
                <select value={e.tipo} onChange={(ev) => set({ enlaces: enlaces.map((x, j) => (j === i ? { ...x, tipo: ev.target.value as TipoEnlace } : x)) })}>
                  {enlaceTipos.map((x) => <option key={x.id} value={x.id}>{x.nombre()}</option>)}
                </select>
                <input value={e.valor} placeholder={enlaceTipos.find((x) => x.id === e.tipo)?.ejemplo}
                  onChange={(ev) => set({ enlaces: enlaces.map((x, j) => (j === i ? { ...x, valor: ev.target.value } : x)) })} />
                <button className="btn ghost" aria-label={t("Remove")} onClick={() => set({ enlaces: enlaces.filter((_, j) => j !== i) })}>✕</button>
              </div>
            ))}
            {enlaces.length < 8 && <button className="btn" onClick={() => set({ enlaces: [...enlaces, { tipo: "whatsapp", valor: "" }] })}>{t("Add a way to find you")}</button>}
          </fieldset>

          <fieldset>
            <legend>{pagina.tipo === "portafolio" ? t("Your work") : t("More photos")}</legend>
            <div className="galeria-editor">
              {galeria.map((f, i) => (
                <div key={i} className="foto-editor">
                  <img className="foto-mini" src={fotoSrc(f)} alt="" />
                  <button className="btn ghost small" onClick={() => set({ galeria: galeria.filter((_, j) => j !== i) })}>{t("Remove")}</button>
                </div>
              ))}
            </div>
            {fotos < 9 && (
              <label className="btn">
                {t("Add photos")}
                <input type="file" accept="image/*" multiple hidden onChange={async (e) => {
                  const files = Array.from(e.target.files ?? []).slice(0, 9 - fotos);
                  e.target.value = "";
                  const nuevas = await Promise.all(files.map(achicar));
                  setPagina((p) => ({ ...p, galeria: [...(p.galeria ?? []), ...nuevas] }));
                  setGuardado(false);
                }} />
              </label>
            )}
            <span className="small muted">{t("Up to nine photos in all, the main one included.")}</span>
          </fieldset>

          <fieldset>
            <legend>{t("The page's language")}</legend>
            <select value={pagina.idioma} onChange={(e) => set({ idioma: e.target.value as Pagina["idioma"] })}>
              <option value="es">Español</option>
              <option value="en">English</option>
            </select>
            <span className="small muted">{t("The language of the page's own words, like its headings. What you write stays as you wrote it.")}</span>
          </fieldset>

          <div className="botones-plaza24">
            <button className="btn primary" disabled={guardando || !pagina.nombre.trim() || (nuevo && !direccion)} onClick={publicar}>
              {guardando ? t("Saving…") : nuevo ? t("Open my stall") : t("Save and publish")}
            </button>
            {guardado && <span className="small" style={{ color: "var(--ok)" }}>{t("Saved: the new version will be live in a couple of minutes.")}</span>}
          </div>
        </div>

        <Vista html={html} fallo={errorVista} direccion={direccion} />
      </div>
    </Plaza24>
  );
}
