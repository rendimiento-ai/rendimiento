import { t } from "../i18n";
import type { ReleaseSignature } from "../api";

/**
 * A seal: what the platform signed (a release's images, encargo 117) or
 * anchored (the bitácora, encargo 119), at a glance. Verde: everything
 * holds; parcial: some of it was not signed; roto: it was changed; sin: no
 * signature (built before signing, or signing off).
 */
export type SelloEstado = "verde" | "parcial" | "roto" | "sin";

const color: Record<SelloEstado, string> = {
  verde: "var(--ok)",
  parcial: "var(--warn)",
  roto: "var(--bad)",
  sin: "var(--muted)",
};

export function Sello({ estado, texto, title, grande }: { estado: SelloEstado; texto: string; title?: string; grande?: boolean }) {
  const c = color[estado];
  const tam = grande ? 28 : 18;
  return (
    <span className={`sello sello-${estado}${grande ? " grande" : ""}`} title={title} style={{ color: c }}>
      <svg width={tam} height={tam} viewBox="0 0 24 24" role="img" aria-label={texto}>
        {/* A rosette: twelve points around a disc, like a wax seal. */}
        <path
          fill={estado === "sin" ? "none" : c}
          stroke={c}
          strokeWidth={estado === "sin" ? 1.5 : 0}
          d="M12 1.5l2 1.9 2.7-.6.9 2.6 2.6.9-.6 2.7 1.9 2-1.9 2 .6 2.7-2.6.9-.9 2.6-2.7-.6-2 1.9-2-1.9-2.7.6-.9-2.6-2.6-.9.6-2.7L1.5 12l1.9-2-.6-2.7 2.6-.9.9-2.6 2.7.6z"
        />
        {estado === "verde" && <path d="M7.8 12.3l2.8 2.8 5.6-5.8" fill="none" stroke="#fff" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />}
        {estado === "parcial" && <path d="M12 7.5v5.5M12 16.3v.2" fill="none" stroke="#fff" strokeWidth="2.2" strokeLinecap="round" />}
        {estado === "roto" && <path d="M8.5 8.5l7 7M15.5 8.5l-7 7" fill="none" stroke="#fff" strokeWidth="2.2" strokeLinecap="round" />}
        {estado === "sin" && <path d="M8 12h8" fill="none" stroke={c} strokeWidth="1.8" strokeLinecap="round" />}
      </svg>
      <span>{texto}</span>
    </span>
  );
}

/** A release's seal from its signatures: all signed, some not, or none. */
export function selloDeVersion(firmas?: ReleaseSignature[]): { estado: SelloEstado; texto: string; title: string } {
  if (!firmas?.length) {
    return { estado: "sin", texto: t("not signed"), title: t("Built before the platform signed its images, or with signing off.") };
  }
  const fallidas = firmas.filter((f) => f.error).length;
  if (fallidas > 0) {
    return { estado: "parcial", texto: t("{n} not signed", { n: fallidas }), title: t("Some of its images could not be signed: open its provenance to see why.") };
  }
  return { estado: "verde", texto: t("signed"), title: t("Every image of this release carries the platform's signature and where it came from.") };
}
