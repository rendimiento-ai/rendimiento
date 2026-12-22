// The Permissions page (/accesos/permisos): what agents ask for and wait to be told, and, one agent at a time, what each
// may do. The same tables live in each agent's drawer on the AI page (/ia#permisos-…), whose links keep working.
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { api, session } from "../api";
import { EsqRenglones } from "../components/esqueleto";
import { nombreSujeto, PermisosDe, PidePermiso } from "../components/permisos";
import { DibujoAgente } from "../components/permisos-dibujos";
import { ErrorBox, usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { Accesos24, useTraer } from "../cotija/Accesos24";
import { Ficha24, Ir24 } from "../cotija/Entorno24";
import { G24 } from "../cotija/Piezas24";
import { Hoja24 } from "../cotija/Plaza24";

export function Permisos() {
  const { data, error } = usePoll(api.permisos, [], 0);
  const { data: portada, error: errPedidos, reload } = usePoll(api.portada, [], 20000);
  const [params, setParams] = useSearchParams();
  const [dicho, setDicho] = useState<string>();
  const [panel, traer] = useTraer();
  const pedidos = portada?.permisos ?? [];
  const sujetos = data?.sujetos ?? [];
  const sujeto = sujetos.find((s) => s.id === params.get("agente")) ?? sujetos[0];
  return (
    <Accesos24 parte="permisos" linea={<p>{t("Decide what an agent may see or do, in which app and for how long.")}</p>}>
      <div className="dos-plaza24">
        <div className="lista-plaza24">
          <Hoja24 clase="piden-accesos24" id="piden" sobre={t("They wait, spending nothing")} titulo={t("What agents ask for")}
            lado={pedidos.length > 0 && <Ficha24 tono="warn" de="clock">{tn(pedidos.length, "It waits for your decision", "{n} wait for your decision")}</Ficha24>}>
            {dicho && <p role="status"><Ficha24 tono="ok">{dicho}</Ficha24></p>}
            <ErrorBox error={errPedidos} />
            {!portada && !errPedidos && <EsqRenglones n={3} />}
            {portada && pedidos.length === 0 && <p className="nada-plaza24">{t("No agent is asking for anything now. When one does, it shows here and on «For you» in la Ruta.")}</p>}
            {pedidos.map((p) => <PidePermiso key={p.id} p={p} onDone={(m) => { setDicho(m); reload(); }} />)}
          </Hoja24>
        </div>
        <aside className="lado-plaza24">
          <Hoja24 sobre={t("Access and accounts")} titulo={t("Latest moves")}>
            <p>{t("Who gave a permission, who said no and what each agent did with it stays written.")}</p>
            {session.role !== "guest" && <Ir24 a="/bitacora">{t("See the Bitácora")}</Ir24>}
          </Hoja24>
        </aside>
      </div>
      <div className="equipo-accesos24">
        <Hoja24 sobre={t("The platform's, and each key")} titulo={data ? t("Agents · {n}", { n: sujetos.length }) : t("Agents")}>
          <ErrorBox error={error} />
          {!data && !error && <EsqRenglones n={5} />}
          <div className="personas-accesos24">
            {sujetos.map((s) => (
              <button key={s.id} type="button" className="persona-accesos24" aria-current={s.id === sujeto?.id} onClick={() => { setParams({ agente: s.id }, { replace: true }); traer(); }}>
                <span className="cara-accesos24" aria-hidden="true"><DibujoAgente id={s.id} /></span>
                <span><strong>{nombreSujeto(s)}</strong><small>{s.kind === "mcp" ? t("A key of la Ruta") : t("Of the platform")}</small></span>
                <G24 de="entra" />
              </button>
            ))}
          </div>
        </Hoja24>
        {sujeto && (
          <div ref={panel} className="abre-accesos24">
          <Hoja24 sobre={sujeto.kind === "mcp" ? t("A key of la Ruta") : t("Of the platform")} titulo={nombreSujeto(sujeto)}>
            <PermisosDe key={sujeto.id} sujeto={sujeto.id} />
            <Ir24 a="/ia?tab=reglas">{t("Rules by hour, app or person, on the AI page")}</Ir24>
          </Hoja24>
          </div>
        )}
      </div>
    </Accesos24>
  );
}
