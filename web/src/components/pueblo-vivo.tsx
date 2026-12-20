// Decision 319 of the Ruta, «Un pueblo vivo», where work is asked for and where it is reviewed before
// merging (Ruta 320): the one short question for that moment, and a link to the decision itself, which
// stays in the Ruta as its one source. The question is here in full so it still helps when the Ruta
// cannot be opened; nothing waits on it, so it never holds up a merge or an urgent fix.
import { Link } from "react-router-dom";
import { t } from "../i18n";

/** The Ruta entry with the decision. */
export const DECISION_PUEBLO_VIVO = 319;

const preguntas = {
  pedir: "What does the person need to understand or do?",
  revisar: "Before merging: what changed for the person, how was it checked, and what can they do if it fails? For an internal change, the guarantee it keeps and its test are enough.",
} as const;

/** One line with the question for asking (`pedir`) or reviewing (`revisar`), and the decision's link. */
export function PuebloVivo({ momento }: { momento: keyof typeof preguntas }) {
  return (
    <p className="small muted pueblo-vivo">
      {t(preguntas[momento])}{" "}
      <Link to={`/ruta?entrada=${DECISION_PUEBLO_VIVO}`}>{t("Decision #{n}: a living town", { n: DECISION_PUEBLO_VIVO })}</Link>
    </p>
  );
}
