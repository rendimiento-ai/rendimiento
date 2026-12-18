// Permission rules (encargo 125): finer than one mode per permission. Each rule says who (everyone, the
// platform's agents, the MCP keys, one of them, the person who made a key or their SSO group), which actions,
// on which apps and branches, with which conditions (an open cargo, the branch of its own encargo, days and
// hours) and what happens: allow, ask one or two people, or deny. The first that matches decides; with none,
// each permission's mode decides, as before (the default rule). Below, «what may this key do?»: every action
// with what would happen now and which rule says so.
import { useEffect, useState } from "react";
import { api, session, type AccionPermiso, type PermisoRegla, type PermisoSimulado, type PermisosView, type ReglaEfecto, type ReglaQuien, type ReglaRef } from "../api";
import { ErrorBox, usePoll } from "./ui";
import { t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";
import { EsqBloques } from "./esqueleto";
import { nombreSujeto, permisoName } from "./permisos";

/** The actions a rule can name (store.AccionesPermiso), and the two groups. */
export const accionName: Record<string, string> = {
  leer_plataforma: "Read runs and step logs",
  leer_infra: "Read the infrastructure",
  leer_copias: "Read its preview copies",
  correr_comandos: "Run commands in the sandbox",
  correr_rama: "Run a branch",
  reintentar_ejecucion: "Retry a run",
  reiniciar_servicio: "Restart a service",
  rehacer_copia: "Make a copy again",
  retener_dependencia: "Hold back a dependency",
  pedir_paso: "Run a step on demand",
  otro_efecto: "Any other action with effect",
  lecturas: "Every read",
  efectos: "Every action with effect",
};

const quienName: Record<ReglaQuien, string> = {
  todos: "Everyone",
  agentes: "The platform's agents",
  llaves: "The MCP keys",
  sujeto: "One agent or key",
  persona: "Keys made by a person",
  grupo: "Keys made by someone in a group",
};

const efectoName: Record<ReglaEfecto, string> = { permitir: "Allow", pedir: "Ask", negar: "Deny" };
const efectoBadge: Record<ReglaEfecto, string> = { permitir: "ok", pedir: "warn", negar: "bad" };
const diaName = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

const nueva = (): Omit<PermisoRegla, "id"> & { id?: number } => ({
  orden: 100, nombre: "", porque: "", quienTipo: "llaves", quien: "", acciones: [], apps: [], ramas: [], cargo: false, ramaPropia: false,
  dias: [], horaDesde: -1, horaHasta: -1, zona: "", efecto: "permitir", personas: 1, activa: true,
});

/** Which rule decided, in words: a written one by its name, or the default (a permission's mode). */
export function reglaTexto(r?: ReglaRef | null) {
  if (!r) return "";
  if (r.omision) return t("The default rule: {permission} is «{mode}»", { permission: t(permisoName[r.permiso ?? "effects"] ?? r.permiso ?? ""), mode: r.modo ?? "" });
  return t("Rule «{name}»", { name: r.nombre ?? "" });
}

/** The rules tab of the AI page: the list, the form (administrators), and the simulator. */
export function ReglasPermisos() {
  const { data, error, reload } = usePoll(api.permisos, [], 0);
  return (
    <section className="stack" aria-labelledby="reglas-titulo">
      <div className="card stack">
        <h2 id="reglas-titulo" style={{ margin: 0 }}>{t("Permission rules")}</h2>
        <p className="small muted" style={{ margin: 0 }}>
          {t("Finer or wider than each agent's modes. The first rule that matches decides; when none does, the modes on AI → Agents decide, as before. Every no and every request says which rule decided.")}
        </p>
        <ErrorBox error={error} />
        {!data && !error && <EsqBloques alturas={[120, 80]} />}
        {data && <Reglas v={data} onSaved={reload} />}
      </div>
      {data && <Simulador v={data} />}
    </section>
  );
}

function Reglas({ v, onSaved }: { v: PermisosView; onSaved: () => void }) {
  const admin = session.role === "admin";
  const reglas = v.reglas ?? [];
  const [editando, setEditando] = useState<(Omit<PermisoRegla, "id"> & { id?: number }) | undefined>();
  const [err, setErr] = useState<unknown>();
  const quien = (r: PermisoRegla) => {
    if (r.quienTipo === "sujeto") {
      const s = v.sujetos.find((x) => x.id === r.quien);
      return s ? nombreSujeto(s) : r.quien;
    }
    return r.quien ? `${t(quienName[r.quienTipo])}: ${r.quien}` : t(quienName[r.quienTipo]);
  };
  const donde = (r: PermisoRegla) => {
    const out: string[] = [];
    if ((r.apps ?? []).length) out.push(t("apps {list}", { list: r.apps.join(", ") }));
    if ((r.ramas ?? []).length) out.push(t("branches {list}", { list: r.ramas.join(", ") }));
    if (r.ramaPropia) out.push(t("only the branch of its own encargo"));
    if (r.cargo) out.push(t("with an open cargo"));
    if ((r.dias ?? []).length) out.push((r.dias ?? []).map((d) => t(diaName[d])).join(" "));
    if (r.horaDesde >= 0) out.push(t("from {from}:00 to {until}:00", { from: r.horaDesde, until: r.horaHasta }) + (r.zona ? ` (${r.zona})` : ""));
    return out.join(" · ");
  };
  return (
    <>
      {reglas.length === 0 ? (
        <p className="small" style={{ margin: 0 }}>{t("No rules yet: each agent's modes decide everything, as before.")}</p>
      ) : (
        <ol className="reglas-lista stack" style={{ gap: 8, paddingLeft: 20, margin: 0 }}>
          {reglas.map((r) => (
            <li key={r.id} className={r.activa ? "" : "muted"}>
              <div className="row" style={{ gap: 8, flexWrap: "wrap", alignItems: "baseline" }}>
                <span className={`badge ${efectoBadge[r.efecto]}`}>{t(efectoName[r.efecto])}{r.efecto === "pedir" && r.personas === 2 ? ` · ${t("two people")}` : ""}</span>
                <strong>{r.nombre}</strong>
                {!r.activa && <span className="badge idle">{t("off")}</span>}
                {admin && <button type="button" className="linkish small" onClick={() => setEditando({ ...r })}>{t("change")}</button>}
              </div>
              <div className="small">
                {quien(r)} · {(r.acciones ?? []).length ? r.acciones.map((a) => t(accionName[a] ?? a)).join(", ") : t("every action")}
                {donde(r) ? ` · ${donde(r)}` : ""}
              </div>
              {r.porque && <div className="small muted">{t("Why: {why}", { why: r.porque })}</div>}
            </li>
          ))}
        </ol>
      )}
      <ErrorBox error={err} />
      {admin && !editando && <div><button type="button" onClick={() => setEditando(nueva())}>{t("Add a rule")}</button></div>}
      {!admin && <p className="small muted" style={{ margin: 0 }}>{t("Only administrators change this.")}</p>}
      {editando && (
        <ReglaForm v={v} inicial={editando} onCancel={() => setEditando(undefined)}
          onSaved={() => { setEditando(undefined); onSaved(); }}
          onDelete={editando.id ? () => api.borrarRegla(editando.id!).then(() => { setEditando(undefined); onSaved(); }, setErr) : undefined} />
      )}
    </>
  );
}

const lista = (s: string) => s.split(",").map((x) => x.trim()).filter(Boolean);

function ReglaForm({ v, inicial, onSaved, onCancel, onDelete }: {
  v: PermisosView; inicial: Omit<PermisoRegla, "id"> & { id?: number }; onSaved: () => void; onCancel: () => void; onDelete?: () => void;
}) {
  const conexion = useConexion();
  const [r, setR] = useState(inicial);
  const [apps, setApps] = useState((inicial.apps ?? []).join(", "));
  const [ramas, setRamas] = useState((inicial.ramas ?? []).join(", "));
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const poner = (c: Partial<PermisoRegla>) => setR((o) => ({ ...o, ...c }));
  const acciones: AccionPermiso[] = v.acciones ?? [];
  const grupos = ["lecturas", "efectos"];
  const conHorario = r.horaDesde >= 0;
  const save = () => {
    setBusy(true); setErr(undefined);
    api.guardarRegla({ ...r, apps: lista(apps), ramas: lista(ramas), dias: r.dias ?? [], personas: r.efecto === "pedir" ? r.personas : 1 })
      .then(() => { setBusy(false); onSaved(); }, (e) => { setBusy(false); setErr(e); });
  };
  const marcar = (a: string, on: boolean) => poner({ acciones: on ? [...(r.acciones ?? []), a] : (r.acciones ?? []).filter((x) => x !== a) });
  return (
    <form className="card stack reglas-form" onSubmit={(e) => { e.preventDefault(); save(); }} aria-label={r.id ? t("Change the rule") : t("Add a rule")}>
      <label className="field"><span>{t("Name")}</span>
        <input value={r.nombre} maxLength={120} onChange={(e) => poner({ nombre: e.target.value })} placeholder={t("Retry its own branch")} required />
      </label>
      <label className="field"><span>{t("Why (the agents read it when the rule decides)")}</span>
        <input value={r.porque} maxLength={500} onChange={(e) => poner({ porque: e.target.value })} />
      </label>
      <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
        <label className="field"><span>{t("Who")}</span>
          <select value={r.quienTipo} onChange={(e) => poner({ quienTipo: e.target.value as ReglaQuien, quien: "" })}>
            {(Object.keys(quienName) as ReglaQuien[]).map((q) => <option key={q} value={q}>{t(quienName[q])}</option>)}
          </select>
        </label>
        {r.quienTipo === "sujeto" && (
          <label className="field"><span>{t("Which one")}</span>
            <select value={r.quien} onChange={(e) => poner({ quien: e.target.value })} required>
              <option value="">{t("Choose…")}</option>
              {v.sujetos.map((s) => <option key={s.id} value={s.id}>{nombreSujeto(s)}</option>)}
            </select>
          </label>
        )}
        {(r.quienTipo === "persona" || r.quienTipo === "grupo") && (
          <label className="field"><span>{r.quienTipo === "persona" ? t("The person's login") : t("The group, as the sign-in provider names it")}</span>
            <input value={r.quien} onChange={(e) => poner({ quien: e.target.value })} required />
          </label>
        )}
      </div>
      <fieldset className="stack" style={{ gap: 4 }}>
        <legend>{t("Actions (none chosen: every one)")}</legend>
        <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
          {[...grupos, ...acciones.map((a) => a.id)].map((a) => (
            <label key={a} className="small"><input type="checkbox" checked={(r.acciones ?? []).includes(a)} onChange={(e) => marcar(a, e.target.checked)} /> {t(accionName[a] ?? a)}</label>
          ))}
        </div>
      </fieldset>
      <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
        <label className="field"><span>{t("Apps (patterns, separated by commas; empty: all)")}</span>
          <input value={apps} onChange={(e) => setApps(e.target.value)} placeholder="tienda, blog-*" list="reglas-apps" />
          <datalist id="reglas-apps">{v.apps.map((a) => <option key={a} value={a} />)}</datalist>
        </label>
        <label className="field"><span>{t("Branches (patterns; only for running or retrying)")}</span>
          <input value={ramas} onChange={(e) => setRamas(e.target.value)} placeholder="feature/**, fix/**" />
        </label>
      </div>
      <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
        <label className="small"><input type="checkbox" checked={r.ramaPropia} onChange={(e) => poner({ ramaPropia: e.target.checked })} /> {t("Only the branch of its own encargo")}</label>
        <label className="small"><input type="checkbox" checked={r.cargo} onChange={(e) => poner({ cargo: e.target.checked })} /> {t("Only with an open cargo")}</label>
        <label className="small"><input type="checkbox" checked={conHorario} onChange={(e) => poner(e.target.checked ? { horaDesde: 9, horaHasta: 18 } : { horaDesde: -1, horaHasta: -1, dias: [], zona: "" })} /> {t("Only on some days and hours")}</label>
      </div>
      {conHorario && (
        <div className="row" style={{ gap: 12, flexWrap: "wrap", alignItems: "end" }}>
          <span className="row" style={{ gap: 6 }}>
            {diaName.map((d, i) => (
              <label key={d} className="small"><input type="checkbox" checked={(r.dias ?? []).includes(i)}
                onChange={(e) => poner({ dias: e.target.checked ? [...(r.dias ?? []), i].sort() : (r.dias ?? []).filter((x) => x !== i) })} /> {t(d)}</label>
            ))}
          </span>
          <label className="field"><span>{t("From")}</span><input type="number" min={0} max={24} value={r.horaDesde} onChange={(e) => poner({ horaDesde: Number(e.target.value) })} /></label>
          <label className="field"><span>{t("Until")}</span><input type="number" min={0} max={24} value={r.horaHasta} onChange={(e) => poner({ horaHasta: Number(e.target.value) })} /></label>
          <label className="field"><span>{t("Time zone")}</span><input value={r.zona} onChange={(e) => poner({ zona: e.target.value })} placeholder="America/Mexico_City" /></label>
        </div>
      )}
      <div className="row" style={{ gap: 12, flexWrap: "wrap", alignItems: "end" }}>
        <label className="field"><span>{t("What happens")}</span>
          <select value={r.efecto} onChange={(e) => poner({ efecto: e.target.value as ReglaEfecto })}>
            {(Object.keys(efectoName) as ReglaEfecto[]).map((x) => <option key={x} value={x}>{t(efectoName[x])}</option>)}
          </select>
        </label>
        {r.efecto === "pedir" && (
          <label className="field"><span>{t("Who says yes")}</span>
            <select value={r.personas} onChange={(e) => poner({ personas: Number(e.target.value) })}>
              <option value={1}>{t("One person")}</option>
              <option value={2}>{t("Two different people")}</option>
            </select>
          </label>
        )}
        <label className="field"><span>{t("Order (lower goes first)")}</span>
          <input type="number" min={0} value={r.orden} onChange={(e) => poner({ orden: Number(e.target.value) })} />
        </label>
        <label className="small"><input type="checkbox" checked={r.activa} onChange={(e) => poner({ activa: e.target.checked })} /> {t("On")}</label>
      </div>
      {r.efecto === "permitir" && (r.acciones ?? []).some((a) => a === "efectos" || (acciones.find((x) => x.id === a)?.efecto ?? false)) && (
        <p className="small" style={{ margin: 0 }}>{t("Careful: this lets agents act without asking. Integrating, deploying and asking for production stay under the repository's policies.")}</p>
      )}
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 8 }}>
        <button type="submit" className="primary" {...apagado(conexion, busy)}>{busy ? t("Saving…") : t("Save")}</button>
        <button type="button" disabled={busy} onClick={onCancel}>{t("Discard")}</button>
        {onDelete && <button type="button" className="danger" disabled={busy} onClick={onDelete}>{t("Delete the rule")}</button>}
      </div>
    </form>
  );
}

/** «What may this key do?»: every action on an app (and a branch), with what would happen and which rule says so. */
function Simulador({ v }: { v: PermisosView }) {
  const [sujeto, setSujeto] = useState(v.sujetos.find((s) => s.kind === "mcp")?.id ?? v.sujetos[0]?.id ?? "");
  const [app, setApp] = useState(v.apps[0] ?? "");
  const [rama, setRama] = useState("");
  const [filas, setFilas] = useState<PermisoSimulado[]>();
  const [err, setErr] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  useEffect(() => { setFilas(undefined); }, [sujeto, app, rama, JSON.stringify(v.reglas)]);
  const probar = () => {
    setBusy(true); setErr(undefined);
    api.simularPermisos(sujeto, app, rama.trim()).then((r) => { setBusy(false); setFilas(r.acciones); }, (e) => { setBusy(false); setErr(e); });
  };
  return (
    <section className="card stack" aria-labelledby="simulador-titulo">
      <h2 id="simulador-titulo" style={{ margin: 0 }}>{t("What may this key do?")}</h2>
      <p className="small muted" style={{ margin: 0 }}>{t("Every action, as it would go now, and the rule that decides. It only reads: nobody is asked and no permission is used.")}</p>
      <form className="row" style={{ gap: 12, flexWrap: "wrap", alignItems: "end" }} onSubmit={(e) => { e.preventDefault(); probar(); }}>
        <label className="field"><span>{t("Agent or key")}</span>
          <select value={sujeto} onChange={(e) => setSujeto(e.target.value)}>
            {v.sujetos.map((s) => <option key={s.id} value={s.id}>{nombreSujeto(s)}</option>)}
          </select>
        </label>
        <label className="field"><span>{t("App")}</span>
          <select value={app} onChange={(e) => setApp(e.target.value)}>
            {v.apps.map((a) => <option key={a} value={a}>{a}</option>)}
          </select>
        </label>
        <label className="field"><span>{t("Branch (optional)")}</span>
          <input value={rama} onChange={(e) => setRama(e.target.value)} placeholder="feature/encargo-12-carrito" />
        </label>
        <button type="submit" disabled={busy || !sujeto || !app}>{busy ? t("Looking…") : t("See")}</button>
      </form>
      <ErrorBox error={err} />
      {filas && (
        <div className="permisos-filas" role="table" aria-label={t("What may this key do?")}>
          <div className="permisos-fila cabeza" role="row">
            <span role="columnheader">{t("Action")}</span><span role="columnheader">{t("Now")}</span><span role="columnheader">{t("Decided by")}</span>
          </div>
          {filas.map((f) => (
            <div key={f.accion} role="row" className="permisos-fila">
              <span role="cell"><strong>{t(accionName[f.accion] ?? f.accion)}</strong></span>
              <span role="cell">
                <span className={`badge ${efectoBadge[f.efecto]}`}>
                  {f.dado ? t("Allowed: a person gave it") : t(efectoName[f.efecto])}{f.efecto === "pedir" && (f.personas ?? 1) >= 2 ? ` · ${t("two people")}` : ""}
                </span>
              </span>
              <span role="cell" className="small">{reglaTexto(f.regla)}{f.fuera ? ` · ${t("not for this app")}` : ""}</span>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
