import { useState } from "react";
import { api, timeAgo, type Instalacion, type SenalesView } from "../api";
import { lang, locale, t, tn } from "../i18n";
import { ErrorBox, usePoll } from "../components/ui";
import { useCambiarSenales } from "../components/senales";
import { EsqBloques, EsqTabla } from "../components/esqueleto";
import { azulejos, iconos } from "../cotija/Arte";
import { colores24, Encabezado24, Flags } from "../cotija/Metricas24";

/** The book's page on the señales, in the reader's language. */
const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/guide/senales/" : "https://learn.rendimiento.ai/guide/senales/";

/** How many señales the town shows as flags: one for each sent from here, up to 18; none while they are off. */
const banderas = (data?: SenalesView) => (data?.encendidas ? Math.min(18, data.enviadas.length) : 0);

/**
 * The señales de vida, for the operators: this installation's (whether they
 * go, the switch, and the last ones sent, exactly as they went) and, where
 * they are received (rendimiento.ai), every installation heard of, each
 * one markable as the team's own. In the town, one paper flag for each señal
 * sent from here.
 */
export function SenalesPage() {
  const state = usePoll(api.senales, [], 60000);
  const { data, error, reload } = state;
  return (
    <div className="senales24">
      <Encabezado24
        icon={iconos.network}
        trail={
          <>
            {t("Apps")} · {t("Numbers")} · {t("Señales de vida")}
          </>
        }
        title={t("Señales de vida")}
        flags={banderas(data)}
      >
        <p>{t("Check what this installation shares each week and inspect past reports.")}</p>
      </Encabezado24>
      <Estado {...state} />
      {!!error && (
        <>
          {data && <ErrorBox error={error} />}
          <button className="n24-retry" onClick={reload}>
            {t("Try again")}
          </button>
        </>
      )}
      <Enviadas data={data} error={!!error} />
      {data?.resumen && <Recibidas resumen={data.resumen} />}
    </div>
  );
}

/** Whether señales go from here, the switch, and the next one exactly as it would go. */
function Estado({ data, error, setData }: ReturnType<typeof usePoll<SenalesView>>) {
  const { busy, err, cambiar, visto } = useCambiarSenales(setData);
  if (!data) return error ? <ErrorBox error={error} /> : <EsqBloques alturas={[150, 280]} />;
  const fija = data.porque === "SENALES=off";
  return (
    <section id="senales" className="estado24">
      <div className="tool24">
        <div>
          <h2>{t("What rendimiento sends")}</h2>
          <small>
            {t(
              "Once a week, this installation tells rendimiento.ai it is alive, with a few anonymous counts, so the project knows how many installations there are. Never a name, a repository, a person or a secret, and rendimiento.ai keeps no address.",
            )}{" "}
            <a href={LIBRO} target="_blank" rel="noreferrer">
              {t("More in the book")}
            </a>
          </small>
        </div>
      </div>
      <ErrorBox error={err} />
      {data.encendidas && !data.avisoVisto && (
        <div className="alert info row" role="status" style={{ flexWrap: "wrap", gap: 8 }}>
          <span>
            {t("rendimiento sends a señal de vida once a week. The bell reminds the operators of it until one of them says fine.")}
          </span>
          <button disabled={busy} onClick={visto}>
            {t("Fine")}
          </button>
        </div>
      )}
      <div className="split24">
        <section className="panel24 interruptor24">
          <small>
            <span className={`badge ${data.encendidas ? "ok" : ""}`}>{data.encendidas ? t("on") : t("off")}</span>
          </small>
          <h2>
            {data.encendidas
              ? data.ultimoEnvio
                ? t("Last sent {when}.", { when: timeAgo(data.ultimoEnvio) })
                : t("The first goes in a few minutes.")
              : fija
                ? t("Turned off with SENALES=off.")
                : t("Turned off here.")}
          </h2>
          <p>
            {data.encendidas
              ? t("One paper flag in the town for each señal sent from here.")
              : fija
                ? t("No flags in the town while they are off. Whoever runs the installation can remove SENALES=off to turn them on.")
                : t("No flags in the town while they are off.")}
          </p>
          {!fija && (
            <button className="accion24" disabled={busy} onClick={() => cambiar(!data.encendidas)}>
              {data.encendidas ? t("Turn off") : t("Turn on")}
            </button>
          )}
        </section>
        <section className="panel24 proxima24">
          <small>{t("Next week")}</small>
          <h2>{t("The next one, exactly as it would go:")}</h2>
          <pre className="mono small">{JSON.stringify(data.proxima, null, 2)}</pre>
        </section>
      </div>
    </section>
  );
}

/** The last señales sent from here, newest first, each one exactly as it went. */
function Enviadas({ data, error }: { data?: SenalesView; error: boolean }) {
  const runs = data?.enviadas.map((e) => e.senal.semana.ejecuciones) ?? [];
  const most = Math.max(1, ...runs);
  return (
    <section className="panel24 enviadas24">
      <small>{t("This installation")}</small>
      <h2>{t("Sent from here")}</h2>
      {!data && !error && <EsqBloques alturas={[46, 46, 46]} />}
      {data && data.enviadas.length === 0 && <p className="small muted">{t("None sent yet.")}</p>}
      {data && data.enviadas.length > 0 && (
        <div className="caption24">
          <b>{tn(data.enviadas.length, "{n} señal sent", "{n} señales sent")}</b>
          <Flags count={Math.min(18, data.enviadas.length)} />
          <p>{t("The bar under each one shows its week's runs.")}</p>
        </div>
      )}
      <div className="lista24">
        {data?.enviadas.map((e, i) => (
          <details key={e.cuando}>
            <summary>
              <strong title={new Date(e.cuando).toLocaleString(locale)}>{timeAgo(e.cuando)}</strong>{" "}
              <span className="small muted">
                {t("{apps} apps · {runs} runs · {calls} agent calls", {
                  apps: e.senal.semana.apps,
                  runs: e.senal.semana.ejecuciones,
                  calls: e.senal.semana.llamadas_de_agentes,
                })}
              </span>
              <i aria-hidden="true">
                <em style={{ width: (runs[i] / most) * 100 + "%", background: colores24[i % 6] }} />
              </i>
            </summary>
            <pre className="mono small">{JSON.stringify(e.senal, null, 2)}</pre>
          </details>
        ))}
      </div>
    </section>
  );
}

/** Where señales are received (rendimiento.ai): how many installations are alive, and every one heard of. */
function Recibidas({ resumen }: { resumen: NonNullable<SenalesView["resumen"]> }) {
  const { data, error, reload } = usePoll(api.instalaciones, [], 60000);
  const [err, setErr] = useState<unknown>();
  const marcar = (i: Instalacion) => {
    setErr(undefined);
    api.marcarEquipo(i.instalacion, !i.equipo).then(reload, setErr);
  };
  const lista = (r: Record<string, number>) =>
    Object.entries(r)
      .map(([k, v]) => `${k} ${v}`)
      .join(", ") || "—";
  const cifras: [string, number][] = [
    [t("Alive in the last 7 days"), resumen.activas7],
    [t("Alive in the last 28 days"), resumen.activas28],
    [t("The team's own, apart"), resumen.equipo28],
  ];
  return (
    <section className="recibidas24">
      <h2>{t("Received from every installation")}</h2>
      <p>{t("Installations alive (outside the team)")}</p>
      <div className="stats24">
        {cifras.map(([label, n], i) => (
          <div className="panel24" key={label}>
            {azulejos[i]}
            <div>
              <small>{label}</small>
              <strong>{n.toLocaleString(locale)}</strong>
            </div>
          </div>
        ))}
        <div className="panel24">
          {azulejos[3]}
          <div>
            <small>{t("Their apps: {n}", { n: resumen.appsEnFuera28 })}</small>
            <small>
              {lista(resumen.porModo)} · {lista(resumen.porMotor)} · {lista(resumen.porVersion)}
            </small>
          </div>
        </div>
      </div>
      <section className="panel24">
        <ErrorBox error={err ?? error} />
        {!data && !error && <EsqTabla columnas={8} />}
        {data && data.length === 0 && <p className="small muted">{t("No installation has sent one yet.")}</p>}
        {data && data.length > 0 && (
          <div style={{ overflowX: "auto" }}>
            <table className="met-tabla small">
              <thead>
                <tr>
                  <th>{t("Installation")}</th>
                  <th>{t("Last heard")}</th>
                  <th>{t("First heard")}</th>
                  <th>{t("Where")}</th>
                  <th>{t("Version")}</th>
                  <th>{t("Apps")}</th>
                  <th>{t("Señales")}</th>
                  <th>{t("Team")}</th>
                </tr>
              </thead>
              <tbody>
                {data.map((i) => (
                  <tr key={i.instalacion}>
                    <td data-label={t("Installation")} className="mono" title={i.instalacion}>
                      {i.instalacion.slice(0, 8)}
                    </td>
                    <td data-label={t("Last heard")}>{timeAgo(i.ultima)}</td>
                    <td data-label={t("First heard")}>{timeAgo(i.primera)}</td>
                    <td data-label={t("Where")}>
                      {i.ultimo.modo} · {i.ultimo.motor} · {i.ultimo.so}/{i.ultimo.arquitectura}
                    </td>
                    <td data-label={t("Version")} className="mono">
                      {i.ultimo.version}
                    </td>
                    <td data-label={t("Apps")}>{i.ultimo.semana?.apps ?? 0}</td>
                    <td data-label={t("Señales")}>{i.envios}</td>
                    <td data-label={t("Team")}>
                      <button
                        className="small"
                        onClick={() => marcar(i)}
                        title={t("The team's own are counted apart, never in the numbers given out.")}
                      >
                        {i.equipo ? t("Team's · undo") : t("Mark as the team's")}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </section>
  );
}
