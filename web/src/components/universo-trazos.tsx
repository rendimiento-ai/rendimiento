// The line icons of the Universe and of a request (Lucide glyphs, ISC, see /lucide-LICENSE.txt).
import type { ReactNode } from "react";

const svg = (d: ReactNode) => (
  <svg className="t24" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{d}</svg>
);
export const trazos = {
  capas: svg(<><path d="m12 2 10 5-10 5L2 7z" /><path d="m2 12 10 5 10-5M2 17l10 5 10-5" /></>),
  cubo: svg(<><path d="m21 8-9-5-9 5v8l9 5 9-5z" /><path d="m3 8 9 5 9-5M12 13v8" /></>),
  lista: svg(<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" />),
  casa: svg(<><path d="M3 10.2 12 3l9 7.2V20a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z" /><path d="M9 21v-8h6v8" /></>),
  sigue: svg(<path d="m9 18 6-6-6-6" />),
  abre: svg(<path d="m6 9 6 6 6-6" />),
  vuelve: svg(<path d="M19 12H5M12 19l-7-7 7-7" />),
  entra: svg(<path d="M12 5v14M19 12l-7 7-7-7" />),
  sale: svg(<path d="M12 19V5M5 12l7-7 7 7" />),
  alerta: svg(<path d="m21.7 18-8-14a2 2 0 0 0-3.5 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3M12 9v4M12 17h.01" />),
  bien: svg(<><circle cx="12" cy="12" r="10" /><path d="m9 12 2 2 4-4" /></>),
  sinMedir: svg(<><circle cx="12" cy="12" r="10" /><path d="M8 12h8" /></>),
  busca: svg(<><circle cx="11" cy="11" r="7" /><path d="m21 21-4.3-4.3" /></>),
  otraVez: svg(<path d="M20 12a8 8 0 1 1-2.6-5.9M20 4v5h-5" />),
  reloj: svg(<><circle cx="12" cy="13" r="8" /><path d="M12 9v4l2 2M10 2h4" /></>),
  foco: svg(<path d="M15 14c.2-1 .7-1.7 1.5-2.5A5 5 0 0 0 18 8 6 6 0 0 0 6 8c0 1 .2 2.2 1.5 3.5.7.7 1.3 1.5 1.5 2.5M9 18h6M10 22h4" />),
  anda: svg(<path d="m6 3 14 9-14 9z" />),
  alto: svg(<rect x="6" y="6" width="12" height="12" rx="1" />),
  base: svg(<><ellipse cx="12" cy="5" rx="9" ry="3" /><path d="M3 5v14c0 1.7 4 3 9 3s9-1.3 9-3V5M3 12c0 1.7 4 3 9 3s9-1.3 9-3" /></>),
  servicio: svg(<><rect x="9" y="3" width="6" height="5" rx="1" /><rect x="3" y="16" width="6" height="5" rx="1" /><rect x="15" y="16" width="6" height="5" rx="1" /><path d="M12 8v4M6 16v-4h12v4" /></>),
  momento: svg(<><path d="M12 3v4M12 17v4M3 12h4M17 12h4" /><circle cx="12" cy="12" r="3" /></>),
  llama: svg(<path d="M7 17 17 7M8 7h9v9" />),
  recibe: svg(<path d="M17 7 7 17M16 17H7V8" />),
  ruta: svg(<><circle cx="6" cy="19" r="3" /><path d="M9 19h8.5a3.5 3.5 0 0 0 0-7h-11a3.5 3.5 0 0 1 0-7H15" /><circle cx="18" cy="5" r="3" /></>),
};
