import { cloneElement, useState, type ReactElement, type ReactNode } from "react";
import { api, timeAgo, type Instalacion, type SenalesView } from "../api";
import { lang, locale, t } from "../i18n";
import { ErrorBox, usePoll } from "../components/ui";
import { useCambiarSenales } from "../components/senales";
import { EsqBloques, EsqTabla } from "../components/esqueleto";
import { azulejos, iconos } from "../cotija/Arte";
import { Encabezado24 } from "../cotija/Metricas24";
import "../cotija/senales24.css";

/** The book's page on the señales, in the reader's language. */
const LIBRO = lang === "es" ? "https://aprende.rendimiento.ai/guide/senales/" : "https://learn.rendimiento.ai/guide/senales/";

/** A señal goes a week after the last one, up to six hours later (internal/senales, Enviador.Run). */
const SEMANA = 7 * 24 * 60 * 60 * 1000;
/** The señales sent that have a button of their own; the older ones are in the list beside them. */
const RECIENTES = 2;

const diaYHora = (d: string | number) =>
  new Date(d).toLocaleString(locale, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const dia = (d: string) => new Date(d).toLocaleDateString(locale, { day: "numeric", month: "short" });

/** One of the town's tiles with another drawing in its middle. */
function Azulejo({ color, icono }: { color: number; icono: ReactElement }) {
  const marco = azulejos[color] as ReactElement<{ children: ReactNode[] }>;
  const dibujo = cloneElement(icono as ReactElement<Record<string, unknown>>, { key: "dibujo", x: 17, y: 17, width: 30, height: 30 });
  return cloneElement(marco, {}, ...marco.props.children.slice(0, -1), dibujo);
}

/** Facts in rows: what each one is, and its value. */
function Datos({ filas }: { filas: [string, ReactNode][] }) {
  return (
    <dl className="datos24">
      {filas.map(([que, valor]) => (
        <div key={que}>
          <dt>{que}</dt>
          <dd>{valor}</dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * The señales de vida, for the operators: this installation's (whether they
 * go, the switch, and the next one and those sent, exactly as they go) and,
 * where they are received (rendimiento.ai), every installation heard of,
 * each one markable as the team's own. The town's lanterns are lit while
 * the señales go.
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
        motivo="faroles"
        flags={data?.encendidas ? 1 : 0}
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
      {data?.resumen && <Recibidas resumen={data.resumen} />}
    </div>
  );
}

/** When the next one goes, as far as it is known. */
function proximoEnvio(data: SenalesView): string {
  if (!data.encendidas) return t("On pause");
  if (!data.ultimoEnvio) return t("In a few minutes");
  const desde = new Date(data.ultimoEnvio).getTime() + SEMANA;
  return desde > Date.now() ? t("From {date}", { date: diaYHora(desde) }) : t("Any moment now");
}

/** Whether señales go from here, the switch, and what goes. */
function Estado({ data, error, setData }: ReturnType<typeof usePoll<SenalesView>>) {
  const { busy, err, cambiar, visto } = useCambiarSenales(setData);
  if (!data) return error ? <ErrorBox error={error} /> : <EsqBloques alturas={[420]} />;
  const fija = data.porque === "SENALES=off";
  return (
    <section id="senales" className="estado24">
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
          <div className="cabeza24">
            <Azulejo color={1} icono={iconos.activity} />
            <span className={`badge ${data.encendidas ? "ok" : ""}`}>{data.encendidas ? t("Señales on") : t("Señales off")}</span>
          </div>
          <h2>{t("One señal a week")}</h2>
          <p>
            {data.encendidas
              ? t("The town's lanterns are lit while the señales go.")
              : fija
                ? t("The lanterns are out. Turned off with SENALES=off: whoever runs the installation can remove it to turn them on.")
                : t("The lanterns are out: the señales were turned off here.")}
          </p>
          <Datos
            filas={[
              [
                t("Last one sent"),
                data.ultimoEnvio ? <span title={timeAgo(data.ultimoEnvio)}>{diaYHora(data.ultimoEnvio)}</span> : t("None sent yet."),
              ],
              [t("Next one"), proximoEnvio(data)],
              [t("Destination"), "rendimiento.ai"],
            ]}
          />
          {!fija && (
            <button className="accion24" disabled={busy} onClick={() => cambiar(!data.encendidas)}>
              {data.encendidas ? t("Turn the señales off") : t("Turn the señales on")}
              {iconos.activity}
            </button>
          )}
          <p>
            {t(
              "Once a week, this installation tells rendimiento.ai it is alive, with a few anonymous counts, so the project knows how many installations there are. Never a name, a repository, a person or a secret, and rendimiento.ai keeps no address.",
            )}
          </p>
          <a className="libro24" href={LIBRO} target="_blank" rel="noreferrer">
            {t("More in the book")} →
          </a>
        </section>
        <Contenido data={data} />
      </div>
    </section>
  );
}

/** The next señal, or one of those sent from here, exactly as it goes or went. */
function Contenido({ data }: { data: SenalesView }) {
  // Chosen by its date, so a new señal does not change which one is open.
  const [cual, setCual] = useState("");
  const enviada = data.enviadas.find((e) => e.cuando === cual);
  const recientes = data.enviadas.slice(0, RECIENTES);
  const anteriores = data.enviadas.slice(RECIENTES);
  const senal = enviada?.senal ?? data.proxima;
  return (
    <section className="panel24 proxima24">
      <small>
        {enviada ? t("Exactly as it went") : data.encendidas ? t("Exactly as it would go") : t("Exactly as it would go · Paused")}
      </small>
      <h2>{enviada ? t("The señal of {date}", { date: dia(enviada.cuando) }) : t("The next señal")}</h2>
      <div className="cuales24">
        <div className="choose24">
          <button aria-pressed={!enviada} onClick={() => setCual("")}>
            {t("The next")}
          </button>
        </div>
        <span id="mandadas24">{t("Sent from here")}</span>
        {data.enviadas.length === 0 && <span className="muted">{t("None sent yet.")}</span>}
        {recientes.length > 0 && (
          <div className="choose24" role="group" aria-labelledby="mandadas24">
            {recientes.map((e) => (
              <button key={e.cuando} aria-pressed={enviada === e} title={diaYHora(e.cuando)} onClick={() => setCual(e.cuando)}>
                {dia(e.cuando)}
              </button>
            ))}
          </div>
        )}
        {anteriores.length > 0 && (
          <select
            aria-label={t("Older señales")}
            value={enviada && anteriores.includes(enviada) ? cual : ""}
            onChange={(e) => setCual(e.target.value)}
          >
            <option value="" disabled>
              {t("Older")}
            </option>
            {anteriores.map((e) => (
              <option key={e.cuando} value={e.cuando}>
                {diaYHora(e.cuando)}
              </option>
            ))}
          </select>
        )}
      </div>
      {senal?.semana && (
        <p className="semana24">
          {t("{apps} apps · {runs} runs · {calls} agent calls", {
            apps: senal.semana.apps,
            runs: senal.semana.ejecuciones,
            calls: senal.semana.llamadas_de_agentes,
          })}
        </p>
      )}
      <pre className="mono" tabIndex={0} aria-label={enviada ? t("Exactly as it went") : t("Exactly as it would go")}>
        {JSON.stringify(senal, null, 2)}
      </pre>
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
      .sort((a, b) => b[1] - a[1])
      .map(([k, v]) => `${k || "—"} · ${v.toLocaleString(locale)}`)
      .join(" / ") || "—";
  const cifras: [ReactElement, string, number, string][] = [
    [iconos.network, t("Outside the team · 7 days"), resumen.activas7, t("With at least one señal")],
    [iconos.server, t("Outside the team · 28 days"), resumen.activas28, t("The last 7 days included")],
    [iconos.boxes, t("Their apps"), resumen.appsEnFuera28, t("Last 28 days")],
    [iconos.users, t("The team's own"), resumen.equipo28, t("Last 28 days, counted apart")],
  ];
  return (
    <section className="recibidas24">
      <h2>{t("Received from every installation")}</h2>
      <p>{t("Installations alive (outside the team)")}</p>
      <div className="stats24">
        {cifras.map(([icono, label, n, nota], i) => (
          <div className="panel24" key={label}>
            <Azulejo color={i} icono={icono} />
            <div>
              <small>{label}</small>
              <strong>{n.toLocaleString(locale)}</strong>
              <small>{nota}</small>
            </div>
          </div>
        ))}
      </div>
      <section className="panel24 distribucion24">
        <small>{t("Outside the team · 28 days")}</small>
        <h2>{t("Distribution")}</h2>
        <Datos
          filas={[
            [t("Mode"), lista(resumen.porModo)],
            [t("Engine"), lista(resumen.porMotor)],
            [t("Version"), lista(resumen.porVersion)],
          ]}
        />
      </section>
      <section className="panel24 instalaciones24">
        <h2>{t("Every installation")}</h2>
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
