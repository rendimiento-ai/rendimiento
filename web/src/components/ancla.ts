import { useEffect } from "react";

/** What says the person moved the page themselves: from then on it stays where they left it. */
const SUYOS = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

/**
 * Takes the person to the element an address's #anchor names, and keeps it in sight while what is above it arrives and
 * pushes it down: for ten seconds, or until they move the page. The element may come later than the call.
 */
export function useAncla(id: string | undefined, listo = true) {
  useEffect(() => {
    if (!id || !listo) return;
    const ir = () => document.getElementById(id)?.scrollIntoView({ block: "start" });
    const mira = new ResizeObserver(ir); // says the size once when it starts, so it goes there at once
    const fin = () => {
      mira.disconnect();
      clearTimeout(tope);
      for (const s of SUYOS) removeEventListener(s, fin);
    };
    const tope = setTimeout(fin, 10_000);
    for (const s of SUYOS) addEventListener(s, fin, { passive: true });
    mira.observe(document.body);
    return fin;
  }, [id, listo]);
}
