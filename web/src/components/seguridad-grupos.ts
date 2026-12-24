// Security findings and advisories put together by what fixes them: twenty advisories of one package are one update.
import type { AvisoSeguridad, Gravedad, HallazgoSeguridad as Hallazgo } from "../api";

export const GRAVEDADES: Gravedad[] = ["critica", "alta", "media", "baja"];
const peso = (g: Gravedad) => GRAVEDADES.indexOf(g);
export const peor = (l: { gravedad: Gravedad }[]): Gravedad => GRAVEDADES[Math.min(...l.map((x) => peso(x.gravedad)))] ?? "baja";

/** Compares two versions by their numbers: 1.10 is after 1.9. */
export function masNueva(a: string, b: string): number {
  const n = (v: string) => v.split(/[.+-]/).map((x) => parseInt(x, 10) || 0);
  const x = n(a), y = n(b);
  for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] ?? 0) !== (y[i] ?? 0)) return (x[i] ?? 0) - (y[i] ?? 0);
  return 0;
}

/** Findings one change fixes: those of a package in a file, the secrets of a file, or one alone. */
export interface GrupoHallazgos {
  clave: string;
  lista: Hallazgo[];
  gravedad: Gravedad;
  paquete?: string;
  archivo?: string;
  version?: string;
  /** The version that fixes them all, when each one names its own. */
  arreglo?: string;
}

/** The version a dependency's fix names ("Update tar to 8.0.2 or later."). */
function versionDe(h: Hallazgo): string | undefined {
  const sin = h.evidencia.paquete ? h.fix.replaceAll(h.evidencia.paquete, "") : h.fix;
  return /\d+(?:\.\d+)+(?:-[\w.]+)?/.exec(sin)?.[0].replace(/\.$/, "");
}

export function agrupar(hallazgos: Hallazgo[]): GrupoHallazgos[] {
  const grupos = new Map<string, Hallazgo[]>();
  for (const h of hallazgos) {
    const e = h.evidencia;
    const clave = h.clase === "dependencia" && e.paquete ? `p:${e.paquete}:${e.archivo ?? ""}` : h.clase === "secreto" && e.archivo ? `s:${e.archivo}` : h.huella;
    grupos.set(clave, [...(grupos.get(clave) ?? []), h]);
  }
  return [...grupos].map(([clave, l]) => {
    const lista = [...l].sort((a, b) => peso(a.gravedad) - peso(b.gravedad));
    const e = lista[0].evidencia;
    const g: GrupoHallazgos = { clave, lista, gravedad: lista[0].gravedad, archivo: e.archivo };
    if (clave.startsWith("p:")) {
      const v = lista.map(versionDe);
      g.paquete = e.paquete;
      g.version = [...new Set(lista.map((h) => h.evidencia.version).filter(Boolean))].join(", ");
      if (v.every(Boolean)) g.arreglo = (v as string[]).sort(masNueva).at(-1);
    }
    return g;
  }).sort((a, b) => peso(a.gravedad) - peso(b.gravedad) || b.lista.length - a.lista.length);
}

/** The open advisories of one package. */
export interface GrupoAvisos {
  clave: string;
  paquete: string;
  ecosistema: string;
  gravedad: Gravedad;
  lista: AvisoSeguridad[];
  apps: string[];
  /** The advisory whose fixed version covers every other: fixing it fixes them all. */
  cubre?: AvisoSeguridad;
}

export function agruparAvisos(avisos: AvisoSeguridad[]): GrupoAvisos[] {
  const grupos = new Map<string, AvisoSeguridad[]>();
  for (const a of avisos) grupos.set(`${a.ecosistema}:${a.paquete}`, [...(grupos.get(`${a.ecosistema}:${a.paquete}`) ?? []), a]);
  return [...grupos].map(([clave, l]) => {
    const lista = [...l].sort((a, b) => peso(a.gravedad) - peso(b.gravedad));
    const apps = [...new Set(lista.flatMap((a) => (a.apps ?? []).map((x) => x.app)))].sort();
    // It covers the others only if it also reaches every app they do.
    const alta = lista.every((a) => a.arreglo) ? [...lista].sort((a, b) => masNueva(a.arreglo!, b.arreglo!)).at(-1) : undefined;
    const cubre = alta && lista.filter((a) => a.arreglo === alta.arreglo).find((a) => apps.every((n) => (a.apps ?? []).some((x) => x.app === n)));
    return { clave, paquete: lista[0].paquete, ecosistema: lista[0].ecosistema, gravedad: lista[0].gravedad, lista, apps, cubre };
  }).sort((a, b) => peso(a.gravedad) - peso(b.gravedad) || b.lista.length - a.lista.length);
}
