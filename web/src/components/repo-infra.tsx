// The repository the encargos about the infrastructure are done in (they are of no app): an administrator chooses it
// once, among the ones rendimiento reaches, in the coding agent's settings on the AI page.
import { useState } from "react";
import { Link } from "react-router-dom";
import { api, forjasApi, session, type InfraRepo } from "../api";
import { useConexion } from "../conexion";
import { t } from "../i18n";
import { apagado } from "./conexion-aviso";
import { ErrorBox, usePoll } from "./ui";

/** Where it is chosen: the coding agent's drawer. */
const ELEGIRLO = "/ia?tab=agentes&agente=coder#repo-infra";

type Candidato = Pick<InfraRepo, "repo" | "forja" | "installation" | "defaultBranch">;

/** Every repository rendimiento reaches, on GitHub and on the other forjas connected here. */
async function candidatos(): Promise<Candidato[]> {
  const forjas = await forjasApi.list().catch(() => undefined); // another organization than the platform's has none
  const inst = (await api.installations()).installations;
  const listas = await Promise.all<Candidato[]>([
    ...inst.map((i) => api.repos(i.id).then((l) => l.map((r) => ({ repo: r.full_name, forja: "github" as const, installation: i.id, defaultBranch: r.default_branch })))),
    ...(forjas?.gitlab ?? []).filter((g) => g.authorized).map((g) => forjasApi.projects(g.id).then((l) => l.map((r) => ({ repo: r.repo, forja: "gitlab" as const, installation: g.id, defaultBranch: r.defaultBranch || "main" })))),
    ...(forjas?.bitbucket ?? []).filter((b) => b.authorized).map((b) => forjasApi.bitbucketRepos(b.id).then((l) => l.map((r) => ({ repo: r.repo, forja: "bitbucket" as const, installation: b.id, defaultBranch: r.defaultBranch || "main" })))),
    ...(forjas?.forgejo ?? []).filter((f) => f.authorized).map((f) => forjasApi.forgejoRepos(f.id).then((l) => l.map((r) => ({ repo: r.repo, forja: "forgejo" as const, installation: f.id, defaultBranch: r.defaultBranch || "main" })))),
  ]);
  return listas.flat().sort((a, b) => a.repo.localeCompare(b.repo));
}

/** Choosing it, or taking the choice back. */
export function RepoInfra() {
  const { data, error, reload } = usePoll(api.infraRepo, [], 0);
  const [lista, setLista] = useState<Candidato[]>();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const conexion = useConexion();
  const admin = session.role === "admin";
  const hacer = (p: Promise<unknown>) => {
    setBusy(true); setErr(undefined);
    p.then(() => setBusy(false), (e) => { setBusy(false); setErr(e); });
  };
  const guardar = (r?: Candidato) => hacer(api.saveInfraRepo(r).then(() => { setLista(undefined); reload(); }));
  return (
    <div className="stack" id="repo-infra" style={{ gap: 6 }}>
      <strong>{t("The infrastructure's repository")}</strong>
      <p className="small muted" style={{ margin: 0 }}>{t("Where the encargos about the infrastructure are done: the ones of no app, about the cluster's own configuration. The agent changes files on a branch there and hands you the link; it applies nothing, and nothing tests that branch. It only does the ones an administrator sends it.")}</p>
      {data && <p className="small" style={{ margin: 0 }}>{data.repo ? <><span className="mono">{data.repo}</span> · {t("from its branch {branch}", { branch: data.defaultBranch })}</> : t("Nobody chose one yet: the encargos about the infrastructure cannot be sent to it.")}</p>}
      {admin && data && (
        <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
          {lista ? (
            <select className="et-select" aria-label={t("The infrastructure's repository")} value="" {...apagado(conexion, busy)}
              onChange={(ev) => { const r = lista[Number(ev.target.value)]; if (ev.target.value && r) guardar(r); }}>
              <option value="">{lista.length ? t("Choose one…") : t("No repositories.")}</option>
              {lista.map((r, i) => <option key={`${r.forja}-${r.installation}-${r.repo}`} value={i}>{r.repo}</option>)}
            </select>
          ) : <button type="button" {...apagado(conexion, busy)} onClick={() => hacer(candidatos().then(setLista))}>{busy ? t("Loading…") : data.repo ? t("Choose another") : t("Choose the repository")}</button>}
          {data.repo && <button type="button" {...apagado(conexion, busy)} onClick={() => guardar()}>{t("Take it off")}</button>}
        </div>
      )}
      <ErrorBox error={err ?? error} />
    </div>
  );
}

/** On an encargo about the infrastructure that cannot be sent: that its repository is missing, and where it is chosen. */
export function FaltaRepoInfra() {
  return (
    <div className="et-falta">
      <span><strong>{t("The infrastructure has no repository yet.")}</strong> {t("Without it the coding agent has nowhere to work. Leave it to your own agent, or choose the repository.")}</span>
      <Link to={ELEGIRLO}>{t("Choose the repository")}</Link>
    </div>
  );
}
