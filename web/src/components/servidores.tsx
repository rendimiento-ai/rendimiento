import { useState } from "react";
import { servidoresApi, timeAgo, type PruebaServidor, type Servidor, type ServidorEntrada } from "../api";
import { CopyButton, ErrorBox, usePoll } from "./ui";
import { lang, t } from "../i18n";
import { useConexion } from "../conexion";
import { apagado } from "./conexion-aviso";

const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/guide/servidores/" : "https://learn.rendimiento.ai/guide/servidores/";

/**
 * Servers of one's own (encargo 163): machines at home with Docker where an environment runs, over SSH, when its
 * rendimiento.yaml says `server: <name>`. rendimiento makes each server's key and shows only its public half; the first
 * time it connects, a person compares the server's fingerprint with the one the server itself shows and confirms it,
 * and a fingerprint that changes later stops everything until a person confirms the new one.
 */
export function Servidores() {
  const { data: v, error, reload } = usePoll(servidoresApi.listar, [], 60000);
  const [nuevo, setNuevo] = useState(false);
  if (error) return <ErrorBox error={error} />;
  if (!v) return null;
  return (
    <section className="card stack servidores" aria-labelledby="servidores-h">
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <h2 id="servidores-h" style={{ margin: 0 }}>{t("Servers of your own")}</h2>
        {v.disponible && !nuevo && <button onClick={() => setNuevo(true)}>{t("Add a server")}</button>}
      </div>
      <p className="small muted" style={{ margin: 0 }}>
        {t("A machine at home with Docker where an environment can run, over SSH: in its rendimiento.yaml, server: and the server's name. Nothing goes outside your network.")}{" "}
        <a href={LIBRO} target="_blank" rel="noreferrer">{t("How to prepare a server")}</a>
      </p>
      {!v.disponible && (
        <p className="small" style={{ margin: 0 }}>{t("Servers need the sealed store of secrets, where their SSH keys are kept: set SECRETS_KEY_FILE and restart rendimiento.")}</p>
      )}
      {nuevo && <NuevoServidor onListo={() => { setNuevo(false); reload(); }} onCancelar={() => setNuevo(false)} />}
      {v.disponible && v.servidores.length === 0 && !nuevo && <p className="small muted" style={{ margin: 0 }}>{t("No servers yet.")}</p>}
      {v.servidores.map((s) => <FilaServidor key={s.nombre} s={s} done={reload} />)}
    </section>
  );
}

function NuevoServidor({ onListo, onCancelar }: { onListo: () => void; onCancelar: () => void }) {
  const [e, setE] = useState<ServidorEntrada>({ nombre: "", host: "", puerto: 22, usuario: "", publicar: false });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const guardar = async () => {
    setBusy(true);
    setErr(undefined);
    try {
      await servidoresApi.crear({ ...e, puerto: e.puerto || 22 });
      onListo();
    } catch (x) {
      setErr(x);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="stack" style={{ gap: 8, padding: 8, background: "var(--surface-2, #FBF5EA)", borderRadius: 8 }} onSubmit={(ev) => { ev.preventDefault(); void guardar(); }}>
      <label className="stack small" style={{ gap: 2 }}>{t("Name, as environments name it")}
        <input className="mono" value={e.nombre} onChange={(x) => setE({ ...e, nombre: x.target.value })} placeholder="casa" autoComplete="off" spellCheck={false} required />
      </label>
      <label className="stack small" style={{ gap: 2 }}>{t("Address on your network")}
        <input className="mono" value={e.host} onChange={(x) => setE({ ...e, host: x.target.value })} placeholder="nas.example.lan" autoComplete="off" spellCheck={false} required />
      </label>
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        <label className="stack small" style={{ gap: 2 }}>{t("SSH port")}
          <input type="number" min={1} max={65535} value={e.puerto ?? 22} onChange={(x) => setE({ ...e, puerto: Number(x.target.value) })} style={{ width: 100 }} />
        </label>
        <label className="stack small" style={{ gap: 2 }}>{t("User, who can run docker")}
          <input className="mono" value={e.usuario} onChange={(x) => setE({ ...e, usuario: x.target.value })} placeholder="deploy" autoComplete="off" spellCheck={false} required />
        </label>
      </div>
      <label className="row small" style={{ gap: 6 }}>
        <input type="checkbox" checked={e.publicar} onChange={(x) => setE({ ...e, publicar: x.target.checked })} />
        {t("Reach the environments from my network, at the server's address (otherwise only through rendimiento)")}
      </label>
      <span className="small muted">{t("rendimiento makes the SSH key: you will add its public half to the server, and its private half never leaves rendimiento.")}</span>
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 8 }}>
        <button className="primary" type="submit" {...apagado(conexion, busy)}>{t("Add the server")}</button>
        <button type="button" disabled={busy} onClick={onCancelar}>{t("Cancel")}</button>
      </div>
    </form>
  );
}

function FilaServidor({ s, done }: { s: Servidor; done: () => void }) {
  const [prueba, setPrueba] = useState<PruebaServidor>();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const [quitar, setQuitar] = useState(false);
  const conexion = useConexion();
  const correr = async (f: () => Promise<void>) => {
    setBusy(true);
    setErr(undefined);
    try {
      await f();
    } catch (x) {
      setErr(x);
    } finally {
      setBusy(false);
    }
  };
  const probar = () => correr(async () => setPrueba(await servidoresApi.probar(s.nombre)));
  const confirmar = (huella: string) => correr(async () => {
    await servidoresApi.confirmarHuella(s.nombre, huella);
    setPrueba(await servidoresApi.probar(s.nombre));
    done();
  });
  const borrar = () => correr(async () => { await servidoresApi.borrar(s.nombre); done(); });
  const direccion = `${s.usuario}@${s.host}${s.puerto && s.puerto !== 22 ? `:${s.puerto}` : ""}`;
  return (
    <div className="stack" style={{ gap: 6, borderTop: "1px solid var(--line, #e5ded2)", paddingTop: 8 }}>
      <div className="row between" style={{ gap: 8, flexWrap: "wrap" }}>
        <span>
          <strong className="mono">{s.nombre}</strong> <span className="small muted mono">{direccion}</span>{" "}
          {s.huella ? <span className="badge ok">{t("fingerprint confirmed")}</span> : <span className="badge warn">{t("fingerprint not confirmed")}</span>}
        </span>
        <span className="row" style={{ gap: 6 }}>
          <button {...apagado(conexion, busy)} onClick={() => void probar()}>{busy ? t("Connecting…") : t("Try the connection")}</button>
          {!quitar ? <button disabled={busy} onClick={() => setQuitar(true)}>{t("Remove")}</button> : (
            <>
              <button className="danger" {...apagado(conexion, busy)} onClick={() => void borrar()}>{t("Yes, forget it")}</button>
              <button disabled={busy} onClick={() => setQuitar(false)}>{t("Cancel")}</button>
            </>
          )}
        </span>
      </div>
      {quitar && <span className="small">{t("rendimiento forgets the server and its key; what runs on it stays there.")}</span>}
      {s.huella && (
        <span className="small muted">
          <span className="mono">{s.huella}</span>
          {s.confirmadaPor && <> · {t("confirmed by {who}", { who: s.confirmadaPor })}</>}
          {s.confirmadaEl && <> · {timeAgo(s.confirmadaEl)}</>}
        </span>
      )}
      {(s.ambientes?.length ?? 0) > 0 && <span className="small" style={{ display: "block" }}>{t("Runs here: {list}", { list: (s.ambientes ?? []).join(", ") })}</span>}
      <details>
        <summary className="small">{t("Its public key, for ~/.ssh/authorized_keys on the server")}</summary>
        <pre className="file" style={{ whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{s.llavePublica}</pre>
        <CopyButton text={s.llavePublica} className="small" />
      </details>
      {prueba && <ResultadoPrueba p={prueba} s={s} busy={busy} onConfirmar={(h) => void confirmar(h)} />}
      <ErrorBox error={err} />
    </div>
  );
}

function ResultadoPrueba({ p, s, busy, onConfirmar }: { p: PruebaServidor; s: Servidor; busy: boolean; onConfirmar: (huella: string) => void }) {
  const conexion = useConexion();
  if (p.estado === "ok") {
    return (
      <p className="small" role="status" style={{ margin: 0 }}>
        <span className="badge ok">{t("connected")}</span>{" "}
        {p.docker ? t("Docker {version} answers.", { version: p.docker }) : p.error}
        {p.systemd && <> {t("Its systemd services are shown in What runs there.")}</>}
      </p>
    );
  }
  if (p.estado === "falla") {
    return <p className="small alert" role="status" style={{ margin: 0 }}>{t("It did not connect: {error}", { error: p.error ?? "" })}</p>;
  }
  const cambio = p.estado === "cambio";
  return (
    <div className={`stack ${cambio ? "alert" : ""}`} role="status" style={{ gap: 6, padding: 8, background: cambio ? undefined : "var(--surface-2, #FBF5EA)", borderRadius: 8 }}>
      <span className="small">
        {cambio
          ? t("The server's fingerprint changed. It was {antes} and now it is the one below. If the server was not reinstalled, someone may be in between: nothing runs on it until you confirm the new one.", { antes: s.huella ?? "" })
          : t("rendimiento has not used this server yet. Before it does, compare the fingerprint it presented with the one the server itself shows:")}
      </span>
      <pre className="file">{p.huella}</pre>
      <span className="small">{t("On the server:")}</span>
      <pre className="file">ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</pre>
      <span className="small muted">{t("Confirm only if the two are the same.")}</span>
      <div>
        <button className={cambio ? "danger" : "primary"} {...apagado(conexion, busy)} onClick={() => onConfirmar(p.huella)}>
          {cambio ? t("They are the same: confirm the new one") : t("They are the same: confirm it")}
        </button>
      </div>
    </div>
  );
}
