import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, NavLink, useLocation } from "react-router-dom";
import { api, envApi, session } from "../api";
import { usePoll } from "../components/ui";
import { lang, t } from "../i18n";
import { flor, iconos } from "./Arte";
import "./marco.css";

type Glyph = keyof typeof iconos;
type Tab = [string, string, Glyph, string];

function apps(): Tab[] {
  const tabs: Tab[] = [["/", t("My apps"), "boxes", t("Status and activity")]];
  if (session.role === "admin") tabs.push(["/new", t("New app"), "sprout", t("From code to app")]);
  tabs.push(
    ["/ia", t("AI agents"), "bot", t("Tasks, permissions and tests")],
    ["/universe", t("Universe"), "orbit", t("Towns and connections")],
  );
  if (session.operator && session.cluster) tabs.push(["/services", t("Services"), "network", t("Connections and requests")]);
  tabs.push(["/numeros", t("Numbers"), "activity", t("Visits and delivery")]);
  return tabs;
}

export function SeccionesApps() {
  const [open, setOpen] = useState(false);
  // Uso and Señales de vida are part of Números.
  const path = useLocation().pathname;
  const current = path === "/uso" || path === "/senales" ? "/numeros" : (/^\/(universe|services)(?=\/)/.exec(path)?.[0] ?? path);
  const tabs = apps();
  const tile = ([, title, glyph, caption]: Tab) => (
    <>
      <i className={"mark24 " + glyph}>{iconos[glyph]}</i>
      <span>
        <b>{title}</b>
        <small>{caption}</small>
      </span>
    </>
  );
  return (
    <nav className="secciones24" aria-label={t("Apps")}>
      <button aria-expanded={open} onClick={() => setOpen(!open)}>
        {tile(tabs.find((x) => x[0] === current) ?? tabs[0])}
        <strong>
          {t("Change")}
          <svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </strong>
      </button>
      <div className={open ? "open" : ""}>
        {tabs.map((tab) => (
          <Link
            key={tab[0]}
            to={tab[0]}
            aria-current={tab[0] === current ? "page" : undefined}
            onClick={() => setOpen(false)}
          >
            {tile(tab)}
          </Link>
        ))}
      </div>
    </nav>
  );
}

/** The open problems and what waits in the environment, for the counts the bar keeps in sight. */
function useCuentas(environment: boolean) {
  const { data: problemas } = usePoll(() => (session.operator ? api.problemCount() : Promise.resolve(undefined)), [], 30000);
  const { data: version } = usePoll(() => (environment ? envApi.version().catch(() => undefined) : Promise.resolve(undefined)), [environment], 5 * 60000);
  const nueva = !!version?.status?.available && !!version.status.latest;
  return { abiertos: problemas?.open ?? 0, nueva, desplegar: !nueva && !!version?.status?.manifests?.changed?.length };
}

// Where the Guide opens the book from each page: the tour's own section.
const guias: Record<string, string> = { "/": "apps", "/new": "new-app", "/services": "services", "/numeros": "numbers" };

// Open the relevant chapter when a page has more than the tour.
function GuideLink({ href }: { href: string }) {
  const path = useLocation().pathname;
  const topics: Record<string, string> = { "/uso": "uso", "/senales": "senales", "/universe": "universe", "/ia": "ai" };
  const topic = topics["/" + path.split("/")[1]];
  const book = lang === "es" ? "https://aprende.rendimiento.ai" : "https://learn.rendimiento.ai";
  return (
    <a className="guia24" href={topic ? book + "/guide/" + topic + "/" : href} aria-label={t("Guide")}>
      {iconos.compass}
      <span>{t("Guide")}</span>
    </a>
  );
}

export function Marco({ actions, environment, inbox }: { actions: ReactNode; environment: boolean; inbox: boolean }) {
  const path = useLocation().pathname;
  const [menu, setMenu] = useState("");
  const nav = useRef<HTMLElement>(null);
  const { abiertos, nueva, desplegar } = useCuentas(environment);
  useEffect(() => {
    if (!menu) return;
    const outside = (event: PointerEvent) => {
      if (!nav.current?.contains(event.target as Node)) setMenu("");
    };
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [menu]);
  const group = (id: string, glyph: Glyph, name: string, children: ReactNode, cuenta = 0) => (
    <div className="grupo24">
      <button
        className={id === "apps" ? "en24" : ""}
        onClick={() => setMenu(menu === id ? "" : id)}
        aria-expanded={menu === id}
        aria-controls={"opciones-" + id}
      >
        {iconos[glyph]}
        {name}
        {cuenta > 0 && <span className="nav-count" aria-hidden="true">{cuenta}</span>}
      </button>
      <div id={"opciones-" + id} hidden={menu !== id} onClick={() => setMenu("")}>
        {children}
      </div>
    </div>
  );
  return (
    <header className="topbar marco24">
      <div className="guirnalda24" aria-hidden="true" />
      <div className="barra24">
        <Link className="marca24" to="/">
          {flor}rendimiento
        </Link>
        <nav
          className="topbar-secciones grupos24"
          aria-label={t("Pages")}
          ref={nav}
          onBlur={(e) => {
            if (!e.currentTarget.contains(e.relatedTarget)) setMenu("");
          }}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              nav.current?.querySelector<HTMLButtonElement>('[aria-expanded="true"]')?.focus();
              setMenu("");
            }
          }}
        >
          {group(
            "apps",
            "boxes",
            t("Apps"),
            apps().map(([url, title]) => (
              <NavLink key={url} end to={url}>
                {title}
              </NavLink>
            )),
          )}
          {environment && (
            <Link
              to="/environment"
              title={nueva ? t("A new version of rendimiento is ready") : desplegar ? t("make deploy is needed") : undefined}
            >
              {iconos.sun}
              {t("Environment")}
              {(nueva || desplegar) && <span className="nav-count">{nueva ? t("new") : "make deploy"}</span>}
            </Link>
          )}
          {session.operator &&
            session.cluster &&
            group(
              "infra",
              "server",
              t("Infrastructure"),
              <>
                <Link to="/services">{t("Services")}</Link>
                <Link to="/addons">{t("Add-ons")}</Link>
                <Link to="/environment/llaves">{t("Keys")}</Link>
              </>,
            )}
          <Link to="/ruta">
            {iconos["book-open"]}
            {t("Ruta")}
          </Link>
          {group(
            "plaza",
            "bell-ring",
            t("The plaza"),
            <>
              {session.operator && (
                <Link to="/problems" aria-label={abiertos ? t("Problems, {n} open", { n: abiertos }) : undefined}>
                  {t("Problems")}
                  {abiertos > 0 && <span className="nav-count">{abiertos}</span>}
                </Link>
              )}
              <Link to="/integrar">{t("To merge")}</Link>
              {session.role !== "guest" && <Link to="/bitacora">{t("Bitácora")}</Link>}
              {session.operator && <Link to="/registro">{t("Log")}</Link>}
              {session.mercado && <Link to="/mercado">{t("Market")}</Link>}
              {inbox && <Link to="/buzon">{t("Comments")}</Link>}
            </>,
            abiertos,
          )}
          {group(
            "access",
            "shield-check",
            t("Access and accounts"),
            <>
              <Link to="/members">{t("Members")}</Link>
              {!session.demo && <Link to="/cuentas">{t("Your accounts")}</Link>}
            </>,
          )}
        </nav>
        <div className="acciones24">
          <GuideLink
            href={
              (lang === "es" ? "https://aprende" : "https://learn") + ".rendimiento.ai/start/tour/#" + (guias[path] ?? "top-bar")
            }
          />
          {actions}
        </div>
      </div>
    </header>
  );
}

/** Whether a page wears the Cotija v24 frame: the Apps sections, with what opens inside them. */
export function conMarco24(path: string): boolean {
  return /^\/(new|ia|numeros|uso|senales|universe(\/.*)?|services(\/.*)?)?$/.test(path);
}
