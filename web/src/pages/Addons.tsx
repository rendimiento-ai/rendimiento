import { useEffect, useState, type ReactNode } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { addonsApi, ApiError, installedApi, session, timeAgo, type Addon, type AddonPhase, type AddonRun, type InstalledAddon, type RenovateSettings } from "../api";
import { Esqueleto, Hueso } from "../components/esqueleto";
import { claseDe } from "../components/falla";
import { ErrorBox, RunBadge, Switch, usePoll } from "../components/ui";
import { iconos } from "../cotija/Arte";
import { EncabezadoEntorno, Ficha24, type Parte } from "../cotija/Entorno24";
import { MarcoAzulejo } from "../cotija/Servicios24";
import { locale, t, tn } from "../i18n";
import { AddonDetail, AddonPhaseBadge, InstallForm, sourceLabel, TejaComplemento } from "./Installed";

const attentionPhases: AddonPhase[] = ["Error", "Blocked", "OutOfSync"];
const necesitaAtencion = (a: InstalledAddon) => !!a.status.phase && attentionPhases.includes(a.status.phase);
const suspendido = (a: InstalledAddon) => a.suspend || a.status.phase === "Suspended";

type Filtro = "todos" | "instalados" | "pendientes" | "disponibles" | "suspendidos" | "sin-git";
interface Carta { id: string; a: string; titulo: string; texto: string; categoria?: string; ficha: ReactNode; accion: string; en: Filtro[]; busca: string }

const parte: Parte = "complementos";

/**
 * The Add-ons page, the town's workshop: a card per add-on installed (what needs attention first), built in or in the
 * catalog, with a search and filters. Each one opens on its own: its state and what to do, or the form to install it.
 */
export function Addons() {
  const { name } = useParams();
  const [params, setParams] = useSearchParams();
  const { data: builtin, error, reload } = usePoll(() => addonsApi.list(), [], 10000);
  const { data: inst, error: instError, reload: reloadInst } = usePoll(() => installedApi.list(), [], 5000);
  const { data: catalog } = usePoll(() => installedApi.catalog(), []);
  const nuevo = params.get("nuevo");
  const integrado = params.get("integrado");
  const entrada = !name && nuevo ? catalog?.find((c) => c.id === nuevo) : undefined;
  const propio = !name && !nuevo && integrado ? builtin?.find((a) => a.name === integrado) : undefined;
  const falla = instError ?? error;
  const listo = !!inst || !!falla;

  return (
    <div className="entorno24 complementos-entorno24">
      <EncabezadoEntorno parte={parte} icono={iconos.boxes} titulo={t("Add-ons")} rastro={t("Environment")}>
        <p data-listo={listo ? "" : undefined}>{t("Look through the cluster's services, and review what would change before you synchronize.")}</p>
      </EncabezadoEntorno>
      <MarcoAzulejo />
      {(name || entrada || propio) && <Link className="volver-entorno24" to="/addons">← {t("Add-ons")}</Link>}
      {inst?.sync?.error && <div className="alert">{t("Could not read {repo}: {err}", { repo: inst.repo ?? "", err: inst.sync.error })}</div>}
      {inst?.sync?.invalid && Object.entries(inst.sync.invalid).map(([f, e]) => (
        <div key={f} className="alert">{t("{file} is invalid and was skipped: {err}", { file: `${inst.repo}/${f}`, err: e })}</div>
      ))}
      {name ? <AddonDetail key={name} name={name} />
        : propio ? <RenovateCard key={propio.name} addon={propio} onChange={reload} />
        : entrada ? (
          <div className="pares-entorno24 iguales-entorno24" key={entrada.id}>
            <section className="panel-entorno24 hoja-entorno24">
              <small>{t("The workshop")}{entrada.namespace && ` · ${entrada.namespace}`}</small>
              <h2>{entrada.title}</h2>
              <div className="fila-entorno24 entre-entorno24"><TejaComplemento category={entrada.category} /><Ficha24 tono="run" de="plus">{t("Available")}</Ficha24></div>
              <p>{entrada.description}{entrada.homepage && <> <a href={entrada.homepage} target="_blank" rel="noreferrer">{t("About ↗")}</a></>}</p>
              <dl className="datos-entorno24">
                <div><dt>{t("In the cluster")}</dt><dd>{inst?.addons.some((a) => a.name === entrada.id) ? t("Installed") : t("Not installed")}</dd></div>
                {entrada.helm && <div><dt>{t("Chart")}</dt><dd className="mono">{entrada.helm.chart} {entrada.helm.version}</dd></div>}
                <div><dt>{t("Synchronization")}</dt><dd>{entrada.manualSync ? t("By hand") : t("By itself")}</dd></div>
              </dl>
            </section>
            <InstallForm entry={entrada} existing={inst?.addons ?? []} onClose={() => setParams({})} onDone={reloadInst} />
          </div>
        )
        : !listo ? <Cargando24 />
        : !inst && instError ? <NoSePudo error={instError} reintentar={() => { reload(); reloadInst(); }} />
        : (
          <>
            <ErrorBox error={falla} />
            <Taller inst={inst!} builtin={builtin ?? []} catalog={catalog ?? []} />
          </>
        )}
    </div>
  );
}

/** The cards, with their search and filters. */
function Taller({ inst, builtin, catalog }: { inst: Awaited<ReturnType<typeof installedApi.list>>; builtin: Addon[]; catalog: Awaited<ReturnType<typeof installedApi.catalog>> }) {
  const [q, setQ] = useState("");
  const [filtro, setFiltro] = useState<Filtro>("todos");
  const instalados = [...inst.addons].sort((a, b) => Number(necesitaAtencion(b)) - Number(necesitaAtencion(a)));
  const pendientes = instalados.filter(necesitaAtencion).length;
  const activos = instalados.filter((a) => a.status.phase === "Synced").length;
  const cartas: Carta[] = [
    ...instalados.map((a): Carta => ({
      id: a.name, a: `/addons/${a.name}`, titulo: a.title, texto: a.description || sourceLabel(a), categoria: a.category,
      ficha: <AddonPhaseBadge phase={a.status.phase} />, accion: necesitaAtencion(a) ? t("Review the changes") : t("See the details"),
      en: ["instalados", ...(necesitaAtencion(a) || !a.status.phase || a.status.phase === "Pending" ? ["pendientes" as const] : []), ...(suspendido(a) ? ["suspendidos" as const] : []), ...(a.fromGit ? [] : ["sin-git" as const])],
      busca: [a.name, a.title, a.category, a.description, sourceLabel(a)].join(" "),
    })),
    ...builtin.filter((a) => a.name === "renovate").map((a): Carta => ({
      id: `integrado-${a.name}`, a: `/addons?integrado=${a.name}`, titulo: a.title, texto: a.description, categoria: "builtin",
      ficha: a.problems.length ? <Ficha24 tono="warn">{t("Needs attention")}</Ficha24> : <Ficha24 tono={a.enabled ? "ok" : "wait"}>{a.enabled ? t("Built in, on") : t("Built in, off")}</Ficha24>,
      accion: t("See the details"), en: ["instalados", ...(a.problems.length ? ["pendientes" as const] : [])], busca: [a.name, a.title, a.description].join(" "),
    })),
    ...catalog.map((c): Carta => ({
      id: `catalogo-${c.id}`, a: `/addons?nuevo=${c.id}`, titulo: c.title, texto: c.description, categoria: c.category,
      ficha: <Ficha24 tono="run" de="plus">{t("Available")}</Ficha24>, accion: t("Prepare the installation"), en: ["disponibles"],
      busca: [c.id, c.title, c.category, c.description].join(" "),
    })),
  ];
  const aguja = q.trim().toLowerCase();
  const ve = cartas.filter((c) => (filtro === "todos" || c.en.includes(filtro)) && c.busca.toLowerCase().includes(aguja));
  const filtros = ([["todos", t("All")], ["instalados", t("Installed")], ["pendientes", t("Needs review")], ["disponibles", t("In the catalog")], ["suspendidos", t("Suspended")], ["sin-git", t("Not from git")]] as [Filtro, string][])
    .filter(([id]) => (id !== "suspendidos" && id !== "sin-git") || id === filtro || cartas.some((c) => c.en.includes(id)));
  return (
    <>
      {instalados.length === 0 && (
        <section className="panel-entorno24 vacio-entorno24">
          <Maceta />
          <h2>{t("No add-ons installed yet")}</h2>
          <p>{t("Choose a service of the catalog and review its plan before you apply it.")}</p>
        </section>
      )}
      <div className="fila-entorno24 entre-entorno24 taller-entorno24">
        <div>
          <h2>{t("The town's workshop")}</h2>
          <small>{tn(activos, "{n} active add-on", "{n} active add-ons")} · {tn(pendientes, "{n} needs you", "{n} need you")}</small>
        </div>
        <input type="search" placeholder={t("Search add-ons")} aria-label={t("Search add-ons")} value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      <div className="filtros-entorno24" role="group" aria-label={t("Filter the add-ons")}>
        {filtros.map(([id, texto]) => <button key={id} aria-pressed={filtro === id} onClick={() => setFiltro(id)}>{texto}</button>)}
      </div>
      <ul className="cartas-entorno24">
        {ve.map((c) => (
          <li key={c.id}>
            <Link className="carta-entorno24" to={c.a}>
              <div className="fila-entorno24 entre-entorno24"><TejaComplemento category={c.categoria} />{c.ficha}</div>
              <h3>{c.titulo}</h3>
              <p>{c.texto}</p>
              <b>{c.accion} →</b>
            </Link>
          </li>
        ))}
      </ul>
      {ve.length === 0 && <p role="status">{t("No add-on matches.")}</p>}
      {inst.repo && <p className="pie-entorno24">{t("Every add-on is a file in")} <a href={`https://github.com/${inst.repo}/tree/HEAD/addons`} target="_blank" rel="noreferrer">{inst.repo}/addons</a>{t(": changes here are commits there, and edits pushed there show up here.")}{inst.sync?.at && ` ${t("Last read {when}.", { when: timeAgo(inst.sync.at) })}`}</p>}
    </>
  );
}

function Cargando24() {
  return (
    <Esqueleto>
      <div className="cartas-entorno24">{Array.from({ length: 6 }, (_, i) => <Hueso key={i} h={226} r={18} />)}</div>
    </Esqueleto>
  );
}

/** The list did not come: why, in words, and what to do. */
function NoSePudo({ error, reintentar }: { error: unknown; reintentar: () => void }) {
  const clase = claseDe(error);
  return (
    <section className="panel-entorno24 vacio-entorno24">
      <Maceta />
      <div role="alert">
        <h2>{clase === "forbidden" ? t("You have no access to the add-ons") : clase === "unreachable" ? t("rendimiento does not answer") : t("The list could not be loaded")}</h2>
        <p>{clase === "forbidden" ? t("Ask an administrator of the platform for it.") : clase === "unreachable" ? t("Check your connection and try again.") : t("The server answered with an error, and the list did not come.")}</p>
      </div>
      <details><summary>{t("Technical details")}</summary><code>{error instanceof ApiError ? `HTTP ${error.status} · GET /api/installed · ` : ""}{error instanceof Error ? error.message : String(error)}</code></details>
      <div className="acciones-entorno24">
        <button className="primary" onClick={reintentar}>{t("Try again")}</button>
        {session.operator && <Link className="btn" to="/registro">{t("See the log")}</Link>}
      </div>
    </section>
  );
}

/** A potted flower under its paper flags, where there is nothing to show. */
function Maceta() {
  const tonos = ["#ba3451", "#118073", "#315fa3", "#b4611c", "#834e91", "#47753b"];
  return (
    <svg className="maceta-entorno24" aria-hidden="true" viewBox="0 0 260 124">
      <circle cx="130" cy="65" r="58" fill="var(--surface-2)" />
      <path fill="none" stroke="#b98450" strokeWidth="2" d="M5 9Q130 62 255 9" />
      {Array.from({ length: 10 }, (_, i) => {
        const u = (22 + 24 * i - 5) / 250;
        return <g key={i} transform={`translate(${22 + 24 * i} ${9 + 106 * u * (1 - u)}) rotate(${20 - 4 * i})`}><path d="M-9 0H9V11L0 15-9 11Z" fill={tonos[i % 6]} /><path fill="#fff2d2" d="M0 2l4 5-4 4-4-4Z" /></g>;
      })}
      <ellipse cx="130" cy="115" rx="68" ry="5" fill="var(--border)" />
      <g transform="translate(130 84)">
        <path d="M-29 0H29L22 31H-22Z" fill="#bc512c" /><rect x="-34" y="-5" width="68" height="9" rx="3" fill="#df773a" />
        {[-20, -10, 0, 10, 20].map((x) => <path key={x} fill="#ffe7b4" d={`M${x} 11l4 6-4 6-4-6Z`} />)}
        <path d="M0-5V-32" stroke="#406442" strokeWidth="4" /><path d="M0-9Q-24-6-29-28Q-7-28 0-9M0-16Q29-12 31-33Q4-35 0-16" fill="#267962" />
        <g transform="translate(0 -32)">{Array.from({ length: 9 }, (_, i) => <ellipse key={i} transform={`rotate(${40 * i})`} cy="-10" rx="6" ry="9" fill="#b83949" />)}<circle r="8" fill="#f8c745" /></g>
      </g>
    </svg>
  );
}

/**
 * Renovate's card: on or off, when it runs, which repositories, what it may merge by itself, and its last runs.
 */
function RenovateCard({ addon, onChange }: { addon: Addon; onChange: () => void }) {
  const [settings, setSettings] = useState<RenovateSettings>(addon.settings);
  const [extra, setExtra] = useState(addon.settings.extraRepos.join("\n"));
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [openRun, setOpenRun] = useState<number>();
  const { data: runs, reload: reloadRuns } = usePoll(() => addonsApi.runs("renovate"), [], addon.running ? 5000 : 30000);

  // Take in server changes unless the form has unsaved edits.
  useEffect(() => {
    if (!dirty) {
      setSettings(addon.settings);
      setExtra(addon.settings.extraRepos.join("\n"));
    }
  }, [addon, dirty]);

  const act = async (f: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try {
      await f();
      onChange();
      reloadRuns();
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  const current = (): RenovateSettings => ({ ...settings, extraRepos: extra.split(/[\s,]+/).filter(Boolean) });
  const save = (enabled: boolean) => act(async () => {
    await addonsApi.save("renovate", enabled, current());
    setDirty(false);
  });
  const edit = (patch: Partial<RenovateSettings>) => {
    setSettings({ ...settings, ...patch });
    setDirty(true);
  };

  const last = addon.lastRun;
  return (
    <>
    <div className="pares-entorno24 iguales-entorno24">
      <section className="panel-entorno24 hoja-entorno24 stack">
      <div>
        <small>{t("The workshop")} · {t("Built in")}</small>
        <h2>{addon.title}</h2>
      </div>
      <div className="fila-entorno24 entre-entorno24">
        <TejaComplemento category="builtin" />
        <Switch checked={addon.enabled} disabled={busy} label={addon.enabled ? t("Switch Renovate off") : t("Switch Renovate on")} onChange={save} />
      </div>
      <p>{addon.description}</p>
      <ErrorBox error={error} />
      {addon.problems.length > 0 && (
        <div className="alert">
          {addon.problems.map((p) => <div key={p}>{p}</div>)}
          <div className="small" style={{ marginTop: 6, color: "var(--text)" }}>
            {t("Fix: open the")} <a href={addon.permissionsUrl} target="_blank" rel="noreferrer">{t("GitHub App's permissions")}</a>{t(", set the ones listed, and save. GitHub then asks the account owner to accept them (a banner on the app's installation page, and an email); runs work once accepted.")}
          </div>
        </div>
      )}

      <div className="row small">
        {addon.running ? <span className="badge warn live">{t("running")}</span> : addon.enabled ? <span className="badge ok">{t("on")}</span> : <span className="badge">{t("off")}</span>}
        {addon.enabled && addon.nextRun && !addon.running && <span className="muted">{t("next run {when}", { when: new Date(addon.nextRun).toLocaleString(locale) })}</span>}
        {last && <span className="muted">{t("last run {when}", { when: timeAgo(last.startedAt) })}: {last.message || t(last.status)}</span>}
        <button disabled={busy || addon.running || addon.repos.length === 0} onClick={() => act(() => addonsApi.run("renovate"))}>
          {addon.running ? t("Running…") : t("Run now")}
        </button>
      </div>

      </section>

      <section className="panel-entorno24 hoja-entorno24">
        <small>{t("What it looks after")}</small>
        <h2>{t("Repositories")}</h2>
        <p className="small muted" style={{ marginTop: 0 }}>{t("Switch Renovate on per app here or on the app's page.")}</p>
        <div className="addon-repos">
          {addon.apps.map((a) => (
            <label key={a.name}>
              <Switch checked={a.enabled} disabled={busy} label={t("Renovate for {app}", { app: a.name })}
                onChange={(on) => act(() => addonsApi.setForApp(a.name, "renovate", on))} />
              <span><Link to={`/apps/${a.name}`}>{a.name}</Link> <span className="mono small muted">{a.repo}</span></span>
            </label>
          ))}
        </div>
        <label className="field" style={{ marginTop: 12 }}>
          <span>{t("Other repositories (not rendimiento apps), one per line")}</span>
          <textarea rows={3} className="mono" value={extra} onChange={(e) => { setExtra(e.target.value); setDirty(true); }} placeholder="example/configs" />
        </label>
      </section>
    </div>

      <details className="panel-entorno24 hoja-entorno24 plegado-entorno24">
        <summary>{t("Settings")} · <small>{t("schedule, image, Renovate config")}</small></summary>
        <div className="stack" style={{ marginTop: 12 }}>
          <div className="row" style={{ alignItems: "flex-end" }}>
            <label className="field">
              <span>{t("Schedule (cron, UTC)")}</span>
              <input className="mono" value={settings.schedule} onChange={(e) => edit({ schedule: e.target.value })} />
            </label>
            <label className="field" style={{ minWidth: 260 }}>
              <span>{t("Image")}</span>
              <input className="mono" value={settings.image} onChange={(e) => edit({ image: e.target.value })} />
            </label>
            <label className="field">
              <span>{t("Log level")}</span>
              <select value={settings.logLevel ?? "info"} onChange={(e) => edit({ logLevel: e.target.value as "info" | "debug" })}>
                <option value="info">info</option>
                <option value="debug">{t("debug (to see why a repository fails)")}</option>
              </select>
            </label>
          </div>
          <label className="field">
            <span>{t("Renovate config (config.js). The token, repositories and bot identity are set by rendimiento.")}</span>
            <textarea className="code" spellCheck={false} value={settings.config} onChange={(e) => edit({ config: e.target.value })} />
          </label>
          {addon.defaults && (
            <div><button onClick={() => edit({ config: addon.defaults!.config })}>{t("Reset config to the default")}</button></div>
          )}
        </div>
      </details>

      {dirty && (
        <div className="guardar-entorno24">
          <button className="primary" disabled={busy} onClick={() => save(addon.enabled)}>{t("Save changes")}</button>
          <button disabled={busy} onClick={() => { setDirty(false); setSettings(addon.settings); setExtra(addon.settings.extraRepos.join("\n")); }}>{t("Discard")}</button>
        </div>
      )}

      <section className="panel-entorno24 hoja-entorno24">
        <h2>{t("Runs")}</h2>
        {!runs?.length && <p className="small muted">{t("No runs yet.")}</p>}
        {runs?.map((r) => (
          <RunRow key={r.id} run={r} open={openRun === r.id} onToggle={() => setOpenRun(openRun === r.id ? undefined : r.id)} />
        ))}
      </section>
    </>
  );
}

/** One Renovate run: when, how long, what it did; open, its log and each repository's result. */
function RunRow({ run, open, onToggle }: { run: AddonRun; open: boolean; onToggle: () => void }) {
  const { data: full } = usePoll(() => (open ? addonsApi.runLog("renovate", run.id) : Promise.resolve(undefined)), [open, run.id, run.status], open && run.status === "running" ? 5000 : 0);
  const took = run.finishedAt ? Math.round((new Date(run.finishedAt).getTime() - new Date(run.startedAt).getTime()) / 1000) : undefined;
  return (
    <div className="env-check" style={{ padding: "8px 0" }}>
      <div className="row between" style={{ cursor: "pointer", flexWrap: "nowrap" }} onClick={onToggle}>
        <div className="row" style={{ gap: 8 }}>
          <RunBadge status={run.status} />
          <span className="small">{run.trigger === "schedule" ? t("scheduled") : t("manual")}</span>
          <span className="small muted">{timeAgo(run.startedAt)}{took !== undefined && ` · ${took < 120 ? t("{s}s", { s: took }) : t("{n} min", { n: Math.round(took / 60) })}`}</span>
          <span className="small muted">{run.message}</span>
        </div>
        <button className="abre-entorno24" aria-expanded={open} aria-label={t("Details of {name}", { name: timeAgo(run.startedAt) })} onClick={(e) => { e.stopPropagation(); onToggle(); }}>{open ? "−" : "+"}</button>
      </div>
      {open && (
        <div className="env-more">
          {Object.entries(run.results ?? {}).map(([repo, r]) => (
            <div key={repo} className="small">
              <span className="mono">{repo}</span>: {r.result ?? t("no result")}
              {r.prs?.length ? ` · ${t("opened {list}", { list: r.prs.join(", ") })}` : ""}
              {r.automerged?.length ? ` · ${t("merged {list}", { list: r.automerged.join(", ") })}` : ""}
              {r.errors?.length ? <span style={{ color: "var(--bad)" }}> · {r.errors.join("; ")}</span> : null}
              {r.artifactErrors?.map((a, i) => (
                <div key={i} style={{ color: "var(--bad)" }}>
                  {t("could not update {file} on {branch}", { file: a.file ?? "?", branch: a.branch ?? "?" })}
                  {a.error && <pre className="log" style={{ margin: "4px 0", maxHeight: 160 }}>{a.error}</pre>}
                </div>
              ))}
            </div>
          ))}
          {full?.log ? <pre className="log" style={{ marginTop: 8, maxHeight: 400 }}>{full.log}</pre> : run.status === "running" && <p className="small muted">{t("The log appears when the run finishes.")}</p>}
        </div>
      )}
    </div>
  );
}
