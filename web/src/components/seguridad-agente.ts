// What the day-to-day shows of the security agent (encargo 170): the advisories that wait for a person, and the one
// option each offers. Apart from the security page, so the bell and Today do not load it.
import { dollars, type AvisoSeguridad } from "../api";
import { tn } from "../i18n";

/** The single option the day-to-day offers for an advisory: send an agent to fix the affected apps, at the total cost. */
export function textoMandar(a: AvisoSeguridad): string {
  const n = (a.apps ?? []).filter((x) => x.estado === "afectada").length || (a.apps ?? []).length;
  return a.costoMicros > 0
    ? tn(n, "Send an agent to fix the {n} affected app, total cost ~{cost}", "Send an agent to fix the {n} affected apps, total cost ~{cost}", { cost: dollars(a.costoMicros) })
    : tn(n, "Send an agent to fix the {n} affected app", "Send an agent to fix the {n} affected apps");
}

/** The advisories that wait for a person: open, with apps affected and none sent yet. */
export function porMandar(avisos: AvisoSeguridad[] | undefined): AvisoSeguridad[] {
  return (avisos ?? []).filter((a) => a.estado === "abierto" && (a.apps ?? []).some((x) => x.estado === "afectada"));
}
