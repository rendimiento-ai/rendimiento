import { t } from "../i18n";

// Only read the scheduler's preamble. Once a command starts, its output
// must never be mistaken for a new placement decision.
const prefix = "rendimiento: queue ";
export function esperaNodo(text?: string) {
  if (!text?.includes(prefix)) return { text };
  const lines = text.split("\n");
  const start = lines.findIndex((s) => s.startsWith("rendimiento: waiting for room:"));
  if (start < 0 || lines.slice(0, start).some((s) => s && !s.startsWith("rendimiento: "))) return { text };
  let end = start + 1;
  while (lines[end]?.startsWith(prefix)) end++;
  if (end === start + 1) return { text };
  const current = lines.slice(end).every((s) => !s.trim());
  return { text: [...lines.slice(0, start + 1), ...lines.slice(end)].join("\n"), snapshot: current ? lines[end - 1].slice(prefix.length) : undefined };
}

/** Why a node takes no step, in words: the taquilla's codes, and the two only its page has (tests off, busy). */
export function motivo(code: string) {
  switch (code) {
    case "cpu": return t("Insufficient CPU");
    case "memory": return t("Insufficient memory");
    case "priority": return t("Space held for an older step");
    case "excluded": return t("Excluded by node or step settings");
    case "offline": return t("Node is not ready");
    case "cordoned": return t("New workloads disabled");
    case "taint": return t("Node reserved for other workloads");
    case "disk": return t("Less than 15% disk space free for caches");
    case "pressure": return t("Node reports disk pressure");
    case "arch": return t("Image architecture could not be confirmed");
    case "tests": return t("Tests turned off on its switches");
    case "busy": return t("Too full now: new steps and builds go to other nodes until it eases.");
    default: return "";
  }
}

function recursos(cpu: string, bytes: string) {
  return t("{cpu}m CPU · {memory} MiB", { cpu, memory: Math.floor(Number(bytes) / 1048576) });
}

export function EsperaNodo({ snapshot }: { snapshot: string }) {
  const [cpu, bytes, ...nodes] = snapshot.trim().split(" ");
  if (!/^\d+$/.test(cpu) || !/^\d+$/.test(bytes)) return null;
  const rows = nodes.flatMap((item) => {
    const match = /^([\w.-]+):(-?\d+):(-?\d+):([a-z+]+)$/.exec(item);
    if (!match) return [];
    const [, node, c, m, reasons] = match;
    const why = reasons.split("+").map(motivo).filter(Boolean).join(" · ");
    return why ? [{ node, available: recursos(c, m), why }] : [];
  });
  if (!rows.length) return null;
  return (
    <section className="card" aria-label={t("Waiting for a node")} style={{ overflowWrap: "anywhere" }}>
      <strong>{t("Waiting for a node")}</strong>
      <p className="small">{t("Requested by this step")} · {recursos(cpu, bytes)}</p>
      <div className="small muted">{t("Available after reservations at the last check")}</div>
      <ul style={{ paddingInlineStart: "1.2em" }}>
        {rows.map(({ node, available, why }) => (
          <li key={node} className="small"><strong>{node}</strong> · {available}<br />{why}</li>
        ))}
      </ul>
    </section>
  );
}
