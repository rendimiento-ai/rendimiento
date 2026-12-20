// The mail of La Plaza in Cotija v24: the two boxes (the person's letters and, for the team, its mailbox) and the stamp.
import { Link } from "react-router-dom";
import { api, session } from "../api";
import { usePoll } from "../components/ui";
import { t, tn } from "../i18n";
import { Teja24 } from "./Entorno24";
import { MarcoAzulejo } from "./Servicios24";

/** The person's letters and the team's mailbox, for who has both. */
export function Cajas24({ en, porRevisar }: { en: "mias" | "equipo"; porRevisar?: number }) {
  const { data } = usePoll(() => (session.buzon && porRevisar === undefined ? api.opinionesPorRevisar() : Promise.resolve(undefined)), [porRevisar === undefined], 60000);
  if (!session.buzon) return null;
  const n = porRevisar ?? data?.porRevisar;
  return (
    <nav className="cajas-plaza24" aria-label={t("Mail")}>
      <MarcoAzulejo />
      <Link to="/escribir" aria-current={en === "mias" ? "page" : undefined}>
        <Teja24 color="#23408e" de="mail" /><span><strong>{t("My letters")}</strong><small>{t("Write, and read your answers")}</small></span>
      </Link>
      <Link to="/buzon" aria-current={en === "equipo" ? "page" : undefined}>
        <Teja24 color="#0b7060" de="drive" /><span><strong>{t("The team's mailbox")}</strong><small>{n === undefined ? t("What people wrote") : tn(n, "{n} to review", "{n} to review")}</small></span>
      </Link>
    </nav>
  );
}

/** A postage stamp with a house and its sun, and the postmark over it. */
export function Timbre24() {
  return (
    <svg className="timbre-plaza24" viewBox="0 0 130 76" aria-hidden="true">
      <g transform="rotate(5 94 38)">
        <path d="M63 8h62v60H63z" fill="#fff6e2" stroke="#d9b98c" strokeWidth="3" strokeDasharray="1 5" strokeLinecap="round" />
        <path d="M69 14h50v48H69z" fill="#7cc0b4" />
        <circle cx="104" cy="28" r="8" fill="#ffc94f" />
        <path d="M69 44q12-14 25-4t25-6v28H69z" fill="#357a5d" />
        <path d="M78 42h30v20H78z" fill="#e9a04b" /><path d="M74 43l19-12 19 12z" fill="#a43c2c" />
        <path d="M88 62V51a5 5 0 0 1 10 0v11z" fill="#6d3325" /><path d="M69 59h50v3H69z" fill="#8f1a2d" />
      </g>
      <g fill="none" stroke="#6f5547" strokeWidth="1.8" opacity=".75">
        <circle cx="52" cy="42" r="16" /><circle cx="52" cy="42" r="11" /><path d="m47 42 4 4 7-8" strokeWidth="2.2" />
        <path d="M2 34q6-5 12 0t12 0 10 0M2 42q6-5 12 0t12 0 9 0M2 50q6-5 12 0t12 0 11 0" />
      </g>
    </svg>
  );
}
