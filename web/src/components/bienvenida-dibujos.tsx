// The welcome page's drawings (pages/Bienvenida.tsx, Pronto.tsx, Entrar.tsx), in the town's colors: the letter
// of a request, the flask of the tests, the seal of a person who merges, the monarchs of la Ruta, the signs of
// what is new, the hummingbird in its glass box, and the cempasúchil of the closing. Their movement is in
// styles.css (the bv- classes); without movement each one shows how it ends.
import { Colibri } from "./ayudante";

/** A monarch butterfly, the Ruta's emblem. */
export function Monarca({ size = 44 }: { size?: number }) {
  return (
    <svg className="monarca" width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
      <g className="ala izq">
        <path d="M31 30 C24 12 6 8 5 20 C4 30 16 33 31 32 Z" fill="var(--cempasuchil)" stroke="#1B0F0A" strokeWidth="2.4" strokeLinejoin="round" />
        <path d="M31 34 C20 36 10 44 15 52 C20 58 28 48 31 37 Z" fill="var(--cempasuchil-2)" stroke="#1B0F0A" strokeWidth="2.4" strokeLinejoin="round" />
        <path d="M30 30 L12 17 M30 31 L9 26 M30 36 L18 48" stroke="#1B0F0A" strokeWidth="1.6" fill="none" />
      </g>
      <g className="ala der">
        <path d="M33 30 C40 12 58 8 59 20 C60 30 48 33 33 32 Z" fill="var(--cempasuchil)" stroke="#1B0F0A" strokeWidth="2.4" strokeLinejoin="round" />
        <path d="M33 34 C44 36 54 44 49 52 C44 58 36 48 33 37 Z" fill="var(--cempasuchil-2)" stroke="#1B0F0A" strokeWidth="2.4" strokeLinejoin="round" />
        <path d="M34 30 L52 17 M34 31 L55 26 M34 36 L46 48" stroke="#1B0F0A" strokeWidth="1.6" fill="none" />
      </g>
      <rect x="30" y="24" width="4" height="22" rx="2" fill="#1B0F0A" />
      <path d="M31 25 C29 19 27 17 25 16 M33 25 C35 19 37 17 39 16" stroke="#1B0F0A" strokeWidth="1.6" fill="none" strokeLinecap="round" />
    </svg>
  );
}

/** A letter sealed with a cempasúchil: a request. */
export function Carta({ size = 38 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 40 40" aria-hidden="true">
      <rect x="4" y="10" width="32" height="22" rx="3" fill="#FFFDF8" stroke="#B5532A" strokeWidth="2" />
      <path d="M4 12 L20 24 L36 12" fill="none" stroke="#B5532A" strokeWidth="2" strokeLinejoin="round" />
      <circle cx="20" cy="23" r="4.5" fill="#E8890C" />
      <circle cx="20" cy="23" r="1.8" fill="#7A3E0B" />
    </svg>
  );
}

/** A flask that bubbles: the tests. */
export function Matraz({ size = 38 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 80 80" aria-hidden="true" style={{ overflow: "visible" }}>
      <path d="M24.5 51 L55.5 51 L60 60 a6 6 0 0 1 -5 9 H25 a6 6 0 0 1 -5 -9 Z" fill="#9DB4F2" />
      <path d="M32 12 h16 M35 12 v18 L20 60 a6 6 0 0 0 5 9 h30 a6 6 0 0 0 5 -9 L45 30 V12" fill="none" stroke="#23408E" strokeWidth="3.5" strokeLinejoin="round" strokeLinecap="round" />
      <circle className="bv-burbuja" cx="34" cy="58" r="3.5" fill="#FFFDF8" />
      <circle className="bv-burbuja" cx="45" cy="60" r="3" fill="#FFFDF8" style={{ animationDelay: "-.8s" }} />
      <circle className="bv-burbuja" cx="40" cy="55" r="2.5" fill="#FFFDF8" style={{ animationDelay: "-1.5s" }} />
    </svg>
  );
}

/** A round seal that says OK: a person merged it. */
export function Sello({ size = 40 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 40 40" aria-hidden="true">
      <circle cx="20" cy="20" r="16" fill="none" stroke="#8E1B2C" strokeWidth="3" />
      <circle cx="20" cy="20" r="11.5" fill="none" stroke="#8E1B2C" strokeWidth="1.2" strokeDasharray="2 2" />
      <text x="20" y="25" textAnchor="middle" fontFamily="Fraunces, Georgia, serif" fontWeight="800" fontSize="13" fill="#8E1B2C">OK</text>
    </svg>
  );
}

/** A small cempasúchil, for the last step: it opens when the release goes live. */
export function Florecita({ size = 36 }: { size?: number }) {
  const petalos = [[20, 8], [31, 14], [31, 26], [20, 32], [9, 26], [9, 14]];
  return (
    <svg className="bv-florecita" width={size} height={size} viewBox="0 0 40 40" aria-hidden="true">
      {petalos.map(([x, y], i) => <circle key={i} cx={x} cy={y} r="8" fill={i % 2 ? "#F2A93B" : "#E8890C"} />)}
      <circle cx="20" cy="20" r="7" fill="#7A3E0B" />
    </svg>
  );
}

/** The key an agent gets: its own, and it swings. */
export function Llave() {
  return (
    <svg className="bv-llave" width="34" height="34" viewBox="0 0 34 34" aria-hidden="true">
      <g transform="translate(9 17) rotate(-20)">
        <circle r="6" fill="none" stroke="#E9B824" strokeWidth="3.5" />
        <path d="M6 0 h16 M16 0 v6 M21 0 v5" stroke="#E9B824" strokeWidth="3.5" strokeLinecap="round" />
      </g>
    </svg>
  );
}

/** A stamp that comes down and leaves its OK. */
export function Estampa() {
  return (
    <svg width="80" height="80" viewBox="0 0 80 80" aria-hidden="true">
      <g className="bv-marca">
        <ellipse cx="40" cy="60" rx="21" ry="11" fill="none" stroke="#8E1B2C" strokeWidth="2.5" transform="rotate(-6 40 60)" />
        <text x="40" y="65" textAnchor="middle" fontFamily="Fraunces, Georgia, serif" fontWeight="800" fontSize="14" fill="#8E1B2C">OK</text>
      </g>
      <g className="bv-estampa">
        <rect x="34" y="6" width="12" height="16" rx="5" fill="#B5532A" />
        <rect x="30" y="20" width="20" height="8" rx="2" fill="#8A3A1A" />
        <rect x="22" y="28" width="36" height="10" rx="3" fill="#8E1B2C" />
      </g>
    </svg>
  );
}

/** A padlock that shakes now and then: the agent cannot ship by itself. */
export function Candado() {
  return (
    <svg className="bv-candado" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M7 11V8a5 5 0 0 1 10 0v3" />
      <path d="M5 11h14v10H5z" />
    </svg>
  );
}

export type Nuevo = "encargos" | "permisos" | "pregonero" | "aprendido" | "tsintsuni" | "nodos";

/** The drawing on each sign of what is new. */
export function IconoNuevo({ de }: { de: Nuevo }) {
  switch (de) {
    case "encargos":
      return (
        <svg width="36" height="36" viewBox="0 0 36 36" aria-hidden="true">
          <rect x="7" y="5" width="22" height="28" rx="3" fill="#FFFDF8" stroke="#8E1B2C" strokeWidth="2" />
          <rect x="13" y="3" width="10" height="5" rx="2" fill="#8E1B2C" />
          <path d="M12 14 h12 M12 19 h9" stroke="#C9B79F" strokeWidth="2" strokeLinecap="round" />
          <rect x="11" y="24" width="14" height="4" rx="2" fill="#F4EADA" />
          <rect className="bv-barra" x="11" y="24" width="14" height="4" rx="2" fill="#E8890C" />
        </svg>
      );
    case "permisos":
      return (
        <svg width="36" height="36" viewBox="0 0 36 36" aria-hidden="true">
          <rect className="bv-pista" x="2" y="11" width="32" height="15" rx="7.5" fill="#3E7B3A" />
          <circle className="bv-perilla" cx="26" cy="18.5" r="5.5" fill="#FFFDF8" stroke="#6B5444" strokeWidth="1.5" />
        </svg>
      );
    case "pregonero":
      return (
        <svg width="36" height="36" viewBox="0 0 36 36" aria-hidden="true">
          <g className="bv-repica">
            <path d="M18 5 C11 5 9 11 9 17 V23 L6 27 H30 L27 23 V17 C27 11 25 5 18 5 Z" fill="#E9B824" stroke="#8A5300" strokeWidth="1.8" strokeLinejoin="round" />
            <circle cx="18" cy="30" r="2.6" fill="#8A5300" />
          </g>
          <circle cx="18" cy="4" r="2" fill="none" stroke="#8A5300" strokeWidth="1.6" />
        </svg>
      );
    case "aprendido":
      return (
        <svg width="36" height="36" viewBox="0 0 36 36" aria-hidden="true">
          <circle className="bv-foco" cx="18" cy="14" r="13" fill="#F2A93B" opacity=".55" />
          <path d="M18 5 a9 9 0 0 0 -5 16.5 V25 h10 v-3.5 A9 9 0 0 0 18 5 Z" fill="#FFF3D6" stroke="#8A5300" strokeWidth="1.8" />
          <path d="M15 16 l3 3 l3 -3" fill="none" stroke="#E8890C" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
          <rect x="13" y="26" width="10" height="5" rx="1.5" fill="#6B5444" />
        </svg>
      );
    case "tsintsuni":
      return <Colibri size={36} />;
    case "nodos":
      return (
        <svg width="36" height="36" viewBox="0 0 36 36" aria-hidden="true" style={{ overflow: "visible" }}>
          <rect x="6" y="10" width="22" height="15" rx="2" fill="#1E1430" />
          <circle className="bv-parpadea" cx="17" cy="17.5" r="2" fill="#9EDB8A" />
          <path d="M3 27 h28 l-2 3 H5 Z" fill="#6B5444" />
          <text className="bv-zz" x="27" y="9" fontFamily="Fraunces, Georgia, serif" fontWeight="800" fontSize="9" fill="#23408E">z</text>
          <text className="bv-zz" x="31" y="5" fontFamily="Fraunces, Georgia, serif" fontWeight="800" fontSize="7" fill="#23408E" style={{ animationDelay: "-1.3s" }}>z</text>
        </svg>
      );
  }
}

/** The line drawings beside what already protects: a box, a key, a person, a pair of links, a padlock, a record. */
export function IconoHoy({ n }: { n: number }) {
  const trazos = [
    <path key="0" d="M4 8 L12 4 L20 8 V16 L12 20 L4 16 Z M4 8 L12 12 L20 8 M12 12 V20" />,
    <g key="1"><circle cx="8" cy="12" r="4" /><path d="M12 12 H21 M17 12 V15 M20 12 V14" /></g>,
    <g key="2"><circle cx="12" cy="7.5" r="3.5" /><path d="M5 20 c0-4 3-7 7-7 s7 3 7 7" /></g>,
    <g key="3"><rect x="2.5" y="9" width="11" height="6" rx="3" /><rect x="10.5" y="9" width="11" height="6" rx="3" /></g>,
    <g key="4"><rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11 V8 a4 4 0 0 1 8 0 V11" /></g>,
    <g key="5"><path d="M3 16 c3 -5 5 2 8 -2 s4 -4 7 -2 l3 -2" /><path d="M3 20 H21" /></g>,
  ];
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {trazos[n % trazos.length]}
    </svg>
  );
}

/** A bee, beside the honeytokens. */
export function Abeja() {
  return (
    <svg className="bv-abeja" width="24" height="24" viewBox="0 0 24 24" aria-hidden="true" style={{ overflow: "visible" }}>
      <ellipse className="bv-abeja-ala" cx="9" cy="8" rx="4" ry="3" fill="#FFFFFF" stroke="#23408E" strokeWidth="1.2" />
      <ellipse cx="12" cy="14" rx="7" ry="5" fill="#E9B824" stroke="#2B1B12" strokeWidth="1.4" />
      <path d="M10 9.5 v9 M14 9.5 v9" stroke="#2B1B12" strokeWidth="2" />
      <circle cx="17.5" cy="13" r="1" fill="#2B1B12" />
    </svg>
  );
}

/** A dashed ring that turns: on its way. */
export function Anillo() {
  return (
    <svg className="bv-anillo" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeDasharray="3 3" aria-hidden="true">
      <circle cx="12" cy="12" r="8" />
    </svg>
  );
}

/** The hummingbird, the agent, inside its glass box: it bumps into the wall and never reaches the key outside. */
export function Choque({ label }: { label: string }) {
  return (
    <svg className="bv-choque" width="260" height="110" viewBox="0 0 260 110" role="img" aria-label={label}>
      <rect x="6" y="10" width="170" height="90" rx="14" fill="#E3E9F8" stroke="#9DB4F2" strokeWidth="3" />
      <path d="M20 22 h20 M20 30 h10" stroke="#FFFFFF" strokeWidth="3" strokeLinecap="round" />
      <text x="18" y="92" fontFamily="Nunito Sans, sans-serif" fontSize="12" fontWeight="800" fill="#23408E" letterSpacing="1">SANDBOX</text>
      <g transform="translate(214 56) rotate(-25)">
        <circle r="10" fill="none" stroke="#E9B824" strokeWidth="5" />
        <path d="M10 0 h22 M24 0 v8 M30 0 v6" stroke="#E9B824" strokeWidth="5" strokeLinecap="round" />
      </g>
      <path className="bv-destello" d="M176 38 l3 8 8 3 -8 3 -3 8 -3 -8 -8 -3 8 -3 z" fill="#E8890C" />
      <g className="bv-choca">
        <g transform="translate(24 28)"><Colibri size={44} /></g>
      </g>
    </svg>
  );
}

const petalosGrandes = [[127, 73], [127, 127], [73, 127], [73, 73], [100, 62], [138, 100], [100, 138], [62, 100]];

/** A big cempasúchil that breathes, with a hummingbird that comes to visit it. */
export function FlorGrande({ label }: { label: string }) {
  return (
    <svg className="bv-flor-grande" width="220" height="200" viewBox="0 0 220 200" role="img" aria-label={label}>
      <path d="M100 196 C100 170 98 150 100 112" stroke="#3E7B3A" strokeWidth="7" fill="none" strokeLinecap="round" />
      <path d="M99 172 C80 162 70 148 72 138 C88 141 98 152 99 172" fill="#3E7B3A" />
      <g className="bv-respira">
        {petalosGrandes.map(([x, y], i) => <circle key={i} cx={x} cy={y} r={i < 4 ? 22 : 24} fill={i < 4 ? "#F2A93B" : "#E8890C"} />)}
        <circle cx="100" cy="100" r="26" fill="#E9B824" />
        <circle cx="100" cy="100" r="13" fill="#B5532A" />
      </g>
      <g className="bv-visita">
        <g transform="translate(206 38) scale(-1.1 1.1)"><Colibri size={44} /></g>
      </g>
    </svg>
  );
}

const colores = ["var(--grana)", "var(--cempasuchil)", "var(--anil)", "var(--rosa)", "var(--nopal)", "var(--maiz)"];

/** Petals that never stop falling, behind the closing. Only decoration: without movement there are none. */
export function Lluvia({ n = 14 }: { n?: number }) {
  return (
    <div className="bv-lluvia" aria-hidden="true">
      {Array.from({ length: n }, (_, i) => {
        const dur = 4.5 + (i % 4) * 0.8;
        return (
          <i key={i} style={{
            left: `${(i * 37) % 100}%`, background: colores[i % colores.length], animationDuration: `${dur.toFixed(1)}s`,
            animationDelay: `${(-((i * 0.47) % dur)).toFixed(2)}s`, ["--dx" as string]: `${((i % 5) - 2) * 22}px`,
          }} />
        );
      })}
    </div>
  );
}

/** A few petals that float around the top of the page. */
export function Petalos() {
  const donde: { pos: Record<string, string>; color: string; d: string }[] = [
    { pos: { left: "8px", top: "150px" }, color: "var(--cempasuchil)", d: "0s" },
    { pos: { left: "47%", top: "18px" }, color: "var(--rosa)", d: "-1.2s" },
    { pos: { right: "18px", top: "30px" }, color: "var(--cempasuchil-2)", d: "-2s" },
    { pos: { left: "42%", bottom: "26px" }, color: "var(--maiz)", d: "-.6s" },
    { pos: { right: "34%", bottom: "8px" }, color: "var(--cempasuchil)", d: "-2.6s" },
  ];
  return <>{donde.map((p, i) => <i key={i} className="bv-petalo" aria-hidden="true" style={{ ...p.pos, background: p.color, animationDelay: p.d }} />)}</>;
}
