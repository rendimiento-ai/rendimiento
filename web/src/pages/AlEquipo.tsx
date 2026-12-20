// Write to the team from this installation (decision 145): the person sees
// exactly what leaves before it leaves, and the answers a person on the
// team sent come back here and to the bell.
import { useState } from "react";
import { api, ApiError, timeAgo, type AlEquipo as Vista } from "../api";
import { t } from "../i18n";
import { ErrorBox, usePoll } from "../components/ui";
import { EsqRenglones } from "../components/esqueleto";
import { Cajas24, Timbre24 } from "../cotija/Correo24";
import { Ficha24, Pliegue24 } from "../cotija/Entorno24";
import { G24 } from "../cotija/Piezas24";
import { Hoja24, Plaza24 } from "../cotija/Plaza24";
import { useConexion } from "../conexion";
import { apagado, PorQueApagado } from "../components/conexion-aviso";
import { BorradorGuardado, useBorrador } from "../components/borrador";

const MAX = 2000;

export function AlEquipo() {
  const { data, error, setData } = usePoll(() => api.alEquipo(), []);
  // A page that failed can open this one with its code already written (?texto=).
  // What was being written is kept as a draft on this device, never sent by itself (components/borrador).
  const borrador = useBorrador("al-equipo", (new URLSearchParams(location.search).get("texto") ?? "").slice(0, MAX), true);
  const texto = borrador.texto;
  const conexion = useConexion();
  const [enviando, setEnviando] = useState(false);
  const [fallo, setFallo] = useState("");
  const [listo, setListo] = useState(false);

  async function enviar(e: React.FormEvent) {
    e.preventDefault();
    setEnviando(true);
    setFallo("");
    try {
      const v: Vista = await api.escribirAlEquipo(texto);
      setData(v);
      borrador.limpiar();
      setListo(true);
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0;
      setFallo(status === 429 ? t("You have written several times this hour. Please try again later.")
        : status === 409 ? t("Nothing leaves this installation: its señales are off. You can still write at rendimiento.ai/comentarios.")
        : t("It could not be sent. Your text is still here; try again in a moment."));
    } finally {
      setEnviando(false);
    }
  }

  return (
    <Plaza24 lugar="correo" titulo={t("Write to the team")} linea={t("Share an idea, a question or something that failed. The answer comes back here.")}>
      <Cajas24 en="mias" />
      {!data && <Hoja24 titulo={t("For the team")}><ErrorBox error={error} />{!error && <EsqRenglones n={4} />}</Hoja24>}
      {data && (
        <div className="cartas-plaza24">
          <Hoja24 clase="sobre-plaza24" sobre={t("From your installation")} titulo={t("For the team")} lado={<Timbre24 />}>
            {!data.encendidos ? (
              <>
                <Ficha24 tono="wait">{t("Señales off")}</Ficha24>
                <p>{t("Nothing leaves this installation: its señales are off ({why}), and comments go the same way.", { why: data.porque ?? "" })}</p>
                <p className="callado-plaza24">{t("You can still write without an account at")} <a href="https://rendimiento.ai/comentarios">rendimiento.ai/comentarios</a>.</p>
              </>
            ) : (
              <form onSubmit={enviar}>
                <label className="campo-plaza24">{t("Your comment")}
                  <textarea value={texto} onChange={(e) => { borrador.poner(e.target.value); setListo(false); }} maxLength={MAX} rows={6} required
                    placeholder={t("What would you like rendimiento to do, or what got in your way?")} />
                </label>
                <p className="callado-plaza24">{texto.length.toLocaleString()} / {MAX.toLocaleString()} <BorradorGuardado si={borrador.guardado} /></p>
                <Pliegue24 titulo={t("Exactly what will be sent")}>
                  <pre className="crudo-plaza24">{JSON.stringify({ ...data.vista, texto: texto.trim() }, null, 2)}</pre>
                  <p className="callado-plaza24">{t("Never your name, your apps or this installation's identity. The token whose hash goes stays here: only with it can this installation fetch the answer.")}</p>
                </Pliegue24>
                {fallo && <p className="alert" role="alert">{fallo}</p>}
                {listo && <p role="status"><Ficha24 tono="ok">{t("Sent. The answer will come back here and to your bell.")}</Ficha24></p>}
                <button className="btn primary ancho-plaza24" {...apagado(conexion, enviando || !texto.trim())}>{enviando ? t("Sending…") : t("Send")} <G24 de="arrow" /></button>
                <PorQueApagado />
              </form>
            )}
            <p className="callado-plaza24">{t("A person on the team reads it and answers in their own words; it may take a few days.")}</p>
          </Hoja24>
          <Hoja24 sobre={t("Your correspondence")} titulo={t("My letters")}>
            {data.mios.length === 0 && <p className="nada-plaza24">{t("You have not written to the team yet.")}</p>}
            <ul className="correo-plaza24">
              {data.mios.map((c) => (
                <li key={c.id}>
                  <div className="alto-plaza24"><small>{timeAgo(c.createdAt)}</small>{c.respuesta ? <Ficha24 tono="ok">{t("Letter answered")}</Ficha24> : <Ficha24 tono="run">{t("Waiting for an answer.")}</Ficha24>}</div>
                  <p>{c.texto}</p>
                  {c.respuesta && (
                    <blockquote>
                      <strong>{t("{who} answered, {when}", { who: c.respondidoPor ?? "", when: c.respondidoAt ? timeAgo(c.respondidoAt) : "" })}</strong>
                      <p>{c.respuesta}</p>
                    </blockquote>
                  )}
                </li>
              ))}
            </ul>
          </Hoja24>
        </div>
      )}
    </Plaza24>
  );
}
