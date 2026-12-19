import { useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  ApiError, catalogApi, installedApi, timeAgo,
  type AddonCatalogEntry, type AddonDefinition, type AddonPhase, type CatalogEntry, type CatalogField, type InstalledAddon,
} from "../api";
import { ErrorBox, usePoll } from "../components/ui";
import { EsqRenglones } from "../components/esqueleto";
import { Dibujo24, Ficha24, Teja24, type Dib, type Tono } from "../cotija/Entorno24";
import { t } from "../i18n";

const phaseTone: Record<AddonPhase, Tono> = {
  Synced: "ok", OutOfSync: "warn", Blocked: "warn", Pending: "run", Error: "bad", Suspended: "wait",
};
// Translated where shown.
const phaseLabel: Record<AddonPhase, string> = {
  Synced: "In sync", OutOfSync: "Changes waiting", Blocked: "Review needed", Pending: "Pending", Error: "Error", Suspended: "Suspended",
};

/** An installed add-on's state as a colored label. */
export function AddonPhaseBadge({ phase }: { phase?: AddonPhase }) {
  const p = phase ?? "Pending";
  return <Ficha24 tono={phaseTone[p]} de={p === "Suspended" ? "pause" : undefined}>{t(phaseLabel[p])}</Ficha24>;
}

const tejas: Record<string, [string, Dib]> = {
  storage: ["#137669", "database"], web: ["#137669", "home"], monitoring: ["#254c98", "activity"], database: ["#b4472a", "server"],
  mirrors: ["#254c98", "layers"], builtin: ["#b4472a", "branch"],
};

/** An add-on's talavera tile, by its category. */
export function TejaComplemento({ category }: { category?: string }) {
  const [color, de] = tejas[category ?? ""] ?? ["#834e91", "package"];
  return <Teja24 color={color} de={de} />;
}

/** Where an add-on comes from: its Helm chart and version, or its git folder. */
export function sourceLabel(a: { source: InstalledAddon["source"] }) {
  if (a.source.helm) return `${a.source.helm.chart} ${a.source.helm.version} (Helm)`;
  if (a.source.git) return `${a.source.git.repo}/${a.source.git.path} (git)`;
  return "";
}

/** The add-ons' services reachable on the local network, by add-on name. */
function useLANByAddon(): Record<string, CatalogEntry[]> {
  const { data } = usePoll(() => catalogApi.list(), [], 30000);
  return useMemo(() => {
    const out: Record<string, CatalogEntry[]> = {};
    for (const e of data?.entries ?? []) {
      if (e.origin.kind === "addon" && e.origin.app && e.lan) (out[e.origin.app] ??= []).push(e);
    }
    return out;
  }, [data]);
}

/** Links to an add-on's UIs on the local network (plain addresses for non-web services). */
function LANLinks({ entries }: { entries?: CatalogEntry[] }) {
  if (!entries?.length) return null;
  return (
    <div className="row small" style={{ gap: 10 }}>
      {entries.map((e) => e.lanURL
        ? <a key={e.id} href={e.lanURL} target="_blank" rel="noreferrer" className="mono" title={t("{name}: open on your local network", { name: e.name })}
            onClick={(ev) => ev.stopPropagation()}>{e.lan} ↗</a>
        : <span key={e.id} className="mono muted" title={`${e.name} (${e.protocol})`}>{e.lan}</span>)}
    </div>
  );
}

/** A catalog field's starting value in the install form. */
function fieldDefault(f: CatalogField): string | boolean {
  if (f.type === "boolean") return Boolean(f.default);
  return f.default === undefined ? "" : String(f.default);
}

/** Sets a value at a dotted key ("a.b.c") in the Helm values, making the levels it needs. */
function setPath(values: Record<string, unknown>, key: string, v: unknown) {
  const parts = key.split(".");
  let m = values as Record<string, unknown>;
  parts.forEach((p, i) => {
    if (i === parts.length - 1) m[p] = v;
    else m = (m[p] ??= {}) as Record<string, unknown>;
  });
}

/**
 * The form to install an add-on: its name, namespace, source and settings (or Helm values), written to the gitops repository.
 */
export function InstallForm({ entry, existing, onClose, onDone }: { entry: AddonCatalogEntry; existing: InstalledAddon[]; onClose: () => void; onDone: () => void }) {
  const nav = useNavigate();
  const custom = entry.kind !== "helm";
  const [name, setName] = useState(custom ? "" : entry.id);
  const [namespace, setNamespace] = useState(entry.namespace ?? "");
  const [repo, setRepo] = useState(entry.helm?.repo ?? "");
  const [chart, setChart] = useState(entry.helm?.chart ?? "");
  const [version, setVersion] = useState(entry.helm?.version ?? "");
  const [gitRepo, setGitRepo] = useState("");
  const [gitPath, setGitPath] = useState("");
  const [fields, setFields] = useState<Record<string, string | boolean>>(
    Object.fromEntries((entry.fields ?? []).map((f) => [f.key, fieldDefault(f)])));
  const [valuesYaml, setValuesYaml] = useState(entry.values ?? "");
  const [adopt, setAdopt] = useState(false);
  const [manualSync, setManualSync] = useState(Boolean(entry.manualSync));
  const [prune, setPrune] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const taken = existing.some((a) => a.name === name);

  const definition = useMemo((): AddonDefinition => {
    const values: Record<string, unknown> = {};
    for (const f of entry.fields ?? []) {
      const v = fields[f.key];
      if (v === "" || v === undefined) continue;
      setPath(values, f.key, f.type === "number" ? Number(v) : v);
    }
    const d: AddonDefinition = {
      name, namespace, createNamespace: true, adopt, prune, manualSync,
      title: custom ? undefined : entry.title, category: entry.category || undefined, description: custom ? undefined : entry.description,
    };
    if (entry.kind === "custom-git") d.git = { repo: gitRepo || undefined, path: gitPath };
    else {
      d.helm = { repo, chart, version };
      if (Object.keys(values).length) d.values = values;
    }
    return d;
  }, [name, namespace, adopt, prune, manualSync, repo, chart, version, gitRepo, gitPath, fields, entry, custom]);

  const submit = async () => {
    setBusy(true);
    setError(undefined);
    try {
      await installedApi.save(name, { definition, valuesYaml: entry.kind === "custom-git" ? undefined : valuesYaml });
      onDone();
      nav(`/addons/${name}`);
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="panel-entorno24 hoja-entorno24 stack">
      <div>
        <small>{t("The add-on's definition")}</small>
        <h2>{custom ? t("Prepare the installation") : t("Install {title}", { title: entry.title })}</h2>
      </div>
      {entry.notes && <div className="alert info small">{entry.notes}</div>}
      <div className="row" style={{ alignItems: "flex-end" }}>
        <label className="field"><span>{t("Name")}</span><input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("my-addon")} /></label>
        <label className="field"><span>{t("Namespace")}</span><input value={namespace} onChange={(e) => setNamespace(e.target.value)} /></label>
        {entry.kind !== "custom-git" && (
          <>
            {custom && <label className="field" style={{ minWidth: 280 }}><span>{t("Chart repository URL")}</span><input value={repo} onChange={(e) => setRepo(e.target.value)} placeholder="https://charts.example.com" /></label>}
            {custom && <label className="field"><span>{t("Chart")}</span><input value={chart} onChange={(e) => setChart(e.target.value)} /></label>}
            <label className="field"><span>{t("Version")}</span><input value={version} onChange={(e) => setVersion(e.target.value)} /></label>
          </>
        )}
        {entry.kind === "custom-git" && (
          <>
            <label className="field" style={{ minWidth: 220 }}><span>{t("Repository (empty = the gitops repo)")}</span><input value={gitRepo} onChange={(e) => setGitRepo(e.target.value)} placeholder={t("owner/name")} /></label>
            <label className="field"><span>{t("Folder")}</span><input value={gitPath} onChange={(e) => setGitPath(e.target.value)} placeholder="umami" /></label>
          </>
        )}
      </div>
      {taken && <div className="small" style={{ color: "var(--warn)" }}>{t("An add-on named {name} is already installed: this changes it.", { name })}</div>}

      {(entry.fields?.length ?? 0) > 0 && (
        <div className="row" style={{ alignItems: "flex-end" }}>
          {entry.fields!.map((f) => (
            f.type === "boolean" ? (
              <label key={f.key} className="row small" style={{ gap: 6 }} title={f.description}>
                <input type="checkbox" checked={Boolean(fields[f.key])} onChange={(e) => setFields({ ...fields, [f.key]: e.target.checked })} /> {f.label}
              </label>
            ) : (
              <label key={f.key} className="field" title={f.description}>
                <span>{f.label}</span>
                <input type={f.type === "number" ? "number" : "text"} value={String(fields[f.key] ?? "")} onChange={(e) => setFields({ ...fields, [f.key]: e.target.value })} />
              </label>
            )
          ))}
        </div>
      )}

      {entry.kind !== "custom-git" && (
        <details>
          <summary className="small"><strong>{t("Values (YAML)")}</strong>{t(": override or add anything the chart supports; merged over the fields above")}</summary>
          <textarea className="code" style={{ minHeight: 160, marginTop: 8 }} spellCheck={false} value={valuesYaml} onChange={(e) => setValuesYaml(e.target.value)} placeholder={t("# e.g.") + "\nresources:\n  limits:\n    memory: 256Mi"} />
        </details>
      )}

      <div className="stack small">
        <label className="casilla-entorno24"><input type="checkbox" checked={adopt} onChange={(e) => setAdopt(e.target.checked)} />
          {t("Take over what is already running (installed by ArgoCD, Helm or kubectl). The first sync only proceeds if it would change nothing.")}</label>
        <label className="casilla-entorno24"><input type="checkbox" checked={manualSync} onChange={(e) => setManualSync(e.target.checked)} />
          {t("Manual sync: changes wait for you to review and press Sync.")}</label>
        <label className="casilla-entorno24"><input type="checkbox" checked={prune} onChange={(e) => setPrune(e.target.checked)} />
          {t("Delete objects that are removed from the chart or folder (never CRDs, namespaces or volumes).")}</label>
      </div>
      <ErrorBox error={error} />
      <div className="row">
        <button className="primary" disabled={busy || !name || !namespace} onClick={submit}>{busy ? t("Committing…") : taken ? t("Save changes") : t("Install")}</button>
        <button onClick={onClose}>{t("Cancel")}</button>
        <span className="small muted">{t("This commits {file} to the gitops repository; rendimiento then previews and applies it.", { file: `addons/${name || "…"}.yaml` })}</span>
      </div>
    </section>
  );
}

/** One installed add-on: status, what a sync would change, and actions; on the Add-ons page, beside the list. */
export function AddonDetail({ name }: { name: string }) {
  const nav = useNavigate();
  const { data: a, error, reload } = usePoll(() => installedApi.get(name), [name], 5000);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [editing, setEditing] = useState<string>();
  const [confirm, setConfirm] = useState<"remove" | "uninstall">();
  const lan = useLANByAddon();
  // Right after Install the definition is in git but the add-on appears in
  // the cluster a few seconds later: wait for it instead of saying it does
  // not exist.
  const opened = useRef(Date.now());
  const appearing = error instanceof ApiError && error.status === 404 && Date.now() - opened.current < 90_000;

  const act = async (f: () => Promise<unknown>) => {
    setBusy(true);
    setErr(undefined);
    try {
      await f();
      reload();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  if (appearing) return <section className="panel-entorno24 hoja-entorno24"><p>{t("Installing {name}… it appears here in a few seconds.", { name })}</p></section>;
  if (error && !a) return <ErrorBox error={error} />;
  if (!a) return <section className="panel-entorno24 hoja-entorno24"><EsqRenglones n={6} /></section>;
  const st = a.status;
  const p = st.preview;
  const changesWaiting = (p?.create ?? 0) + (p?.update ?? 0) + (p?.prune ?? 0) > 0;

  return (
    <>
      <div className="pares-entorno24 iguales-entorno24">
        <section className="panel-entorno24 hoja-entorno24">
          <small>{t("The workshop")} · {t("namespace {ns}", { ns: a.namespace })}</small>
          <h2>{a.title}</h2>
          <div className="fila-entorno24 entre-entorno24"><TejaComplemento category={a.category} /><AddonPhaseBadge phase={st.phase} /></div>
          {a.description && <p>{a.description}</p>}
          {st.message && <p className="mensaje-entorno24">{st.message}</p>}
          <dl className="datos-entorno24">
            <div><dt>{t("From")}</dt><dd>{sourceLabel(a) || "—"}</dd></div>
            <div><dt>{t("Definition")}</dt><dd>{a.fromGit ? <span className="mono">{a.sourceFile?.split("@")[0] ?? `addons/${a.name}.yaml`}</span> : t("In the cluster, not in git")}{st.revision && <small>{t("rendered {rev}", { rev: st.revision.length === 40 ? st.revision.slice(0, 7) : st.revision })}</small>}</dd></div>
            <div><dt>{t("Synchronization")}</dt><dd>{a.suspend ? t("Suspended") : a.manualSync ? t("By hand") : t("By itself")}{st.lastSynced && <small>{t("last applied {when}", { when: timeAgo(st.lastSynced) })}</small>}</dd></div>
            {lan[a.name] && <div><dt>{t("On your local network")}</dt><dd><LANLinks entries={lan[a.name]} /></dd></div>}
          </dl>
          {a.fromGit && <div className="acciones-entorno24">
            <button disabled={busy} onClick={() => act(() => installedApi.patch(a.name, { suspend: !a.suspend }))}>{a.suspend ? t("Resume") : t("Suspend")}{!a.suspend && <Dibujo24 de="pause" />}</button>
            <button disabled={busy} aria-expanded={editing !== undefined} onClick={() => setEditing(editing === undefined ? (a.definition ?? "") : undefined)}>{t("Edit definition")}</button>
          </div>}
          {editing !== undefined && (
            <div className="editar-entorno24">
              <label htmlFor="definicion-complemento">addons/{a.name}.yaml</label>
              <textarea id="definicion-complemento" className="code" spellCheck={false} value={editing} onChange={(e) => setEditing(e.target.value)} />
              <div className="acciones-entorno24">
                <button className="primary" disabled={busy} onClick={() => act(async () => { await installedApi.save(a.name, { yaml: editing }); setEditing(undefined); })}>{t("Commit changes")}</button>
                <button onClick={() => setEditing(undefined)}>{t("Cancel")}</button>
              </div>
            </div>
          )}
          <ErrorBox error={err} />
        </section>

        <section className="panel-entorno24 hoja-entorno24">
          <small>{t("Synchronization")}</small>
          <h2>{!p ? t("Sync status") : changesWaiting ? t("What a sync will change") : t("Nothing to change")}</h2>
          <p>{p ? t("What is saved, compared with what is in the cluster.") : t("Not previewed yet.")}</p>
          {p && (
            <dl className="datos-entorno24">
              <div><dt>{t("to create")}</dt><dd>{p.create}</dd></div>
              <div><dt>{t("to update")}</dt><dd>{p.update}</dd></div>
              <div><dt>{t("to delete")}</dt><dd>{p.prune}</dd></div>
              <div><dt>{t("unchanged")}</dt><dd>{p.unchanged}</dd></div>
            </dl>
          )}
          {(p?.items ?? []).map((it) => (
            <details className="cambio-entorno24" key={`${it.kind}/${it.namespace}/${it.name}`}>
              <summary><span className={`badge ${it.action === "create" ? "ok" : it.action === "prune" ? "bad" : "warn"}`}>{t(it.action)}</span> <span className="mono">{it.kind} {it.namespace ? `${it.namespace}/` : ""}{it.name}</span></summary>
              {it.diff && <pre className="file">{it.diff}</pre>}
            </details>
          ))}
          <div className="acciones-entorno24">
            {(st.phase === "OutOfSync" || (a.manualSync && changesWaiting)) && (
              <button className="primary" disabled={busy} onClick={() => act(() => installedApi.sync(a.name))}>{t("Sync: apply these changes")}<Dibujo24 de="refresh" /></button>
            )}
            {st.phase === "Blocked" && a.fromGit && (
              <button disabled={busy} onClick={() => act(() => installedApi.patch(a.name, { allowAdoptChanges: true }))}>{t("Allow these changes and take over")}</button>
            )}
          </div>
        </section>
      </div>

      {st.objects && st.objects.length > 0 && (
        <details className="panel-entorno24 hoja-entorno24 plegado-entorno24">
          <summary>{t("Objects")} · {st.objects.length}</summary>
          <dl className="datos-entorno24">
            {st.objects.map((o) => (
              <div key={`${o.group}/${o.kind}/${o.namespace}/${o.name}`}><dt>{o.kind}</dt><dd className="mono">{o.namespace ? `${o.namespace}/` : ""}{o.name}</dd></div>
            ))}
          </dl>
        </details>
      )}

      {st.hooks && st.hooks.length > 0 && (
        <details className="panel-entorno24 hoja-entorno24 plegado-entorno24">
          <summary>{t("Helm hooks")} · {st.hooks.length}</summary>
          <p>{t("run like Helm: on install, on upgrade (a new version or values) and on uninstall; never on a plain resync")}</p>
          <ul>{st.hooks.map((h) => <li key={h.name}><span className="mono">{h.kind} {h.name}</span> <small>{t("on {events}", { events: h.events.join(", ") })}</small></li>)}</ul>
          {(st.hookRuns ?? []).length > 0 && (
            <>
              <h3>{t("Recent runs")}</h3>
              {[...st.hookRuns!].reverse().map((r, i) => (
                <div key={i} className="fila-entorno24">
                  <span className={`badge ${r.status === "succeeded" ? "ok" : "bad"}`}>{t(r.status)}</span>
                  <span className="mono">{r.event} {r.name}</span>
                  <small>{timeAgo(r.finished)}</small>
                  {r.message && <span style={{ color: "var(--bad)" }}>{r.message}</span>}
                </div>
              ))}
            </>
          )}
        </details>
      )}

      {a.fromGit && (
        <details className="panel-entorno24 hoja-entorno24 plegado-entorno24">
          <summary>{t("Remove the add-on")}</summary>
          <p>{t("Stopping leaves everything running. Uninstalling deletes what it installed, and keeps the volumes, the namespaces and the CRDs.")}</p>
          <div className="acciones-entorno24">
            <button disabled={busy} onClick={() => setConfirm("remove")}>{t("Stop managing (keep running)")}</button>
            <button disabled={busy} className="danger" onClick={() => setConfirm("uninstall")}>{t("Uninstall")}</button>
          </div>
          {confirm && (
            <div className="alert">
              {confirm === "remove"
                ? t("rendimiento stops managing this add-on; everything it installed keeps running as it is.")
                : t("This deletes the {n} objects this add-on installed, except CRDs, namespaces and volumes (their data is kept).", { n: st.objects?.length ?? 0 })}
              <div className="acciones-entorno24">
                <button className={confirm === "uninstall" ? "danger" : "primary"} disabled={busy}
                  onClick={() => act(async () => { await installedApi.remove(a.name, confirm === "uninstall"); nav("/addons"); })}>
                  {confirm === "uninstall" ? t("Uninstall") : t("Stop managing")}
                </button>
                <button onClick={() => setConfirm(undefined)}>{t("Cancel")}</button>
              </div>
            </div>
          )}
        </details>
      )}
    </>
  );
}
