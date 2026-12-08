// The second factor of a directory (encargo 113): after the password, the code of an authenticator app. The first
// time, the person scans a QR code (drawn here from the server's rows), confirms it with a code and gets ten recovery
// codes, shown once. A recovery code works in place of the app's, once.
import { useState } from "react";
import { ApiError, ssoApi, type FactorDone, type FactorStep } from "../api";
import { t } from "../i18n";

/** A QR code from its rows of 0 and 1, with its quiet zone. */
export function CodigoQR({ rows, label }: { rows: string[]; label: string }) {
  const n = rows.length;
  let d = "";
  rows.forEach((row, y) => {
    for (let x = 0; x < row.length; x++) if (row[x] === "1") d += `M${x + 4} ${y + 4}h1v1h-1z`;
  });
  return (
    <svg className="qr" viewBox={`0 0 ${n + 8} ${n + 8}`} role="img" aria-label={label} shapeRendering="crispEdges">
      <rect width={n + 8} height={n + 8} fill="#fff" />
      <path d={d} fill="#000" />
    </svg>
  );
}

/** A key in groups of four, easier to type by hand. */
const enGrupos = (key: string) => key.replace(/(.{4})/g, "$1 ").trim();

/** The recovery codes, shown once: to download, copy, and say they were kept before going on. */
export function CodigosDeRecuperacion({ codes, onContinue, boton }: { codes: string[]; onContinue: () => void; boton: string }) {
  const [guardados, setGuardados] = useState(false);
  const [copiados, setCopiados] = useState(false);
  const texto = codes.join("\n") + "\n";
  return (
    <div className="stack factor-paso">
      <h2>{t("Your recovery codes")}</h2>
      <p className="muted small">{t("If you lose your phone, each one works once instead of the app's code. Keep them somewhere safe: they are not shown again.")}</p>
      <div className="factor-recuperacion">{codes.map((c) => <code key={c}>{c}</code>)}</div>
      <div className="row">
        <a className="btn small" download="rendimiento-codigos.txt" href={`data:text/plain;charset=utf-8,${encodeURIComponent(texto)}`}>{t("Download them")}</a>
        <button className="small" type="button" onClick={() => { void navigator.clipboard?.writeText(texto).then(() => setCopiados(true)); }}>{copiados ? t("Copied") : t("Copy")}</button>
      </div>
      <label className="check"><input type="checkbox" checked={guardados} onChange={(e) => setGuardados(e.target.checked)} /> {t("I kept them")}</label>
      <div><button className="primary" type="button" disabled={!guardados} onClick={onContinue}>{boton}</button></div>
    </div>
  );
}

/** The step after the password: the app's code, or setting the app up. When it is right, onDone gets where to go. */
export function PasoFactor({ id, paso, name, onDone, onRestart }: { id: number; paso: FactorStep; name: string; onDone: (d: FactorDone) => void; onRestart: () => void }) {
  const [code, setCode] = useState("");
  const [recuperacion, setRecuperacion] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [caduco, setCaduco] = useState(false);
  const [hecho, setHecho] = useState<FactorDone | null>(null);
  if (hecho?.recoveryCodes) return <CodigosDeRecuperacion codes={hecho.recoveryCodes} boton={t("Continue")} onContinue={() => onDone(hecho)} />;
  const setup = paso.factor === "setup";
  const listo = recuperacion ? code.replace(/[\s-]/g, "").length === 8 : /^\d{6}$/.test(code.replace(/\s/g, ""));
  return (
    <form className="stack factor-paso" onSubmit={(e) => {
      e.preventDefault();
      setBusy(true); setErr("");
      ssoApi.ldapFactor(id, paso.step, code.trim()).then(
        (d) => { setBusy(false); if (d.recoveryCodes) setHecho(d); else onDone(d); },
        (e: unknown) => {
          setBusy(false); setCode("");
          setErr(e instanceof Error ? e.message : String(e));
          setCaduco(e instanceof ApiError && e.status === 400); // the step waited too long: the password again
        });
    }}>
      {setup ? (
        <>
          <h2>{t("Set up your second factor")}</h2>
          <p className="muted small">{t("{name} asks for a second factor. Scan the code with your authenticator app (Google Authenticator, Aegis, 1Password, whichever you use), or type the key by hand.", { name })}</p>
          <div className="row factor-alta">
            {paso.qr && <CodigoQR rows={paso.qr} label={t("QR code for your authenticator app")} />}
            <div className="stack" style={{ gap: 6 }}>
              <span className="small muted">{t("Key to type by hand")}</span>
              <code className="factor-llave">{enGrupos(paso.key ?? "")}</code>
              {paso.account && <span className="small muted">{t("Account: {account} · rendimiento", { account: paso.account })}</span>}
            </div>
          </div>
        </>
      ) : (
        <>
          <h2>{t("Your verification code")}</h2>
          <p className="muted small">{recuperacion
            ? t("Type one of your recovery codes. Each one works once.")
            : t("The password is right. Open your authenticator app and type the six-digit code for rendimiento.")}</p>
        </>
      )}
      <label className="field"><span>{recuperacion ? t("Recovery code") : setup ? t("The code your app shows") : t("Code")}</span>
        <input className={recuperacion ? "" : "factor-codigo"} value={code} autoFocus required autoComplete="one-time-code"
          inputMode={recuperacion ? "text" : "numeric"} maxLength={recuperacion ? 9 : 7} placeholder={recuperacion ? "XXXX-XXXX" : "000000"}
          onChange={(e) => setCode(e.target.value)} />
      </label>
      {err && <p className="error" role="alert">{err}</p>}
      {caduco ? <div><button className="primary" type="button" onClick={onRestart}>{t("Sign in again")}</button></div> : <div className="row">
        <button className="primary" type="submit" disabled={busy || !listo}>{setup ? t("Turn on the app") : t("Verify")}</button>
        {!setup && <button className="small" type="button" onClick={() => { setRecuperacion(!recuperacion); setCode(""); setErr(""); }}>
          {recuperacion ? t("Use the app's code") : t("Use a recovery code")}</button>}
      </div>}
      {!setup && <p className="small muted" style={{ margin: 0 }}>{t("Lost your phone? Use a recovery code, or ask an administrator to remove your second factor so you set it up again.")}</p>}
      {setup && <p className="small muted" style={{ margin: 0 }}>{t("If the code is not taken, check that your phone's clock is right.")}</p>}
    </form>
  );
}
