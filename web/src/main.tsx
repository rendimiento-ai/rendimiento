import { StrictMode, Suspense, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { api, ApiError, session, type SignInKind, type MemberRole, type Org } from "./api";
import { MenuCuenta } from "./components/cuenta";
import { Buscador, type PaginaBuscable } from "./components/buscador";
import { t } from "./i18n";
import { Dashboard } from "./pages/Dashboard";
import { PrimerosAdmins, Setup } from "./pages/Setup";
import { useUso } from "./uso";
import { ComentarioPublico } from "./pages/ComentarioPublico";
import { Cielo, Guardapolvo, MovimientoSwitch, TemaSwitch, type Sistema } from "./components/ambiente";
import { Bienvenida, type BookLinks } from "./pages/Bienvenida";
import { PedirAcceso, Pronto } from "./pages/Pronto";
import { Sitio } from "./pages/Sitio";
import { Entrar } from "./pages/Entrar";
import { Avisos } from "./components/avisos";
import { Campana } from "./components/campana";
import { useTelefono } from "./components/navegacion";
import { FallaFrontera, NoExiste, NoResponde, claseDe } from "./components/falla";
import { Cargando } from "./components/cargando";
import { perezosa } from "./components/perezosa";
import { AvisoConexion } from "./components/conexion-aviso";
import { AvisoSueno, BotonDormir } from "./components/dormir";
import { Ayudante } from "./components/ayudante";
import { olvidarGuardado, quienEs, registrarTrabajador } from "./trabajador/registro";
import "./fuentes/fuentes.css";
import "./styles.css";
import { Marco } from "./cotija/Marco";
import { MarcoPublico } from "./cotija/Publico24";

registrarTrabajador(); // the page opens without a connection, from what this browser kept

// The first screen (setup, welcome, Apps, the public form) comes with the
// shell; every other page loads when it is opened.
const UsoPage = perezosa(() => import("./pages/Uso").then((m) => m.UsoPage));
const Numeros = perezosa(() => import("./pages/Numeros").then((m) => m.Numeros));
const Registro = perezosa(() => import("./pages/Registro").then((m) => m.Registro));
const NewApp = perezosa(() => import("./pages/NewApp").then((m) => m.NewApp));
const AppPage = perezosa(() => import("./pages/AppPage").then((m) => m.AppPage));
const RunPage = perezosa(() => import("./pages/RunPage").then((m) => m.RunPage));
const Explorar = perezosa(() => import("./pages/Explorar").then((m) => m.Explorar));
const Bandeja = perezosa(() => import("./pages/Bandeja").then((m) => m.Bandeja));
const SeguridadPage = perezosa(() => import("./pages/SeguridadPage").then((m) => m.SeguridadPage));
const Environment = perezosa(() => import("./pages/Environment").then((m) => m.Environment));
const Infraestructura = perezosa(() => import("./pages/Infraestructura").then((m) => m.Infraestructura));
const Llaves = perezosa(() => import("./pages/Llaves").then((m) => m.Llaves));
const Services = perezosa(() => import("./pages/Services").then((m) => m.Services));
const Universe = perezosa(() => import("./pages/Universe").then((m) => m.Universe));
const RequestPage = perezosa(() => import("./pages/Request").then((m) => m.RequestPage));
const Addons = perezosa(() => import("./pages/Addons").then((m) => m.Addons));
const Problems = perezosa(() => import("./pages/Problems").then((m) => m.Problems));
const Mercado = perezosa(() => import("./pages/Mercado").then((m) => m.Mercado));
const PuestoEditor = perezosa(() => import("./pages/Mercado").then((m) => m.PuestoEditor));
const Ruta = perezosa(() => import("./pages/Ruta").then((m) => m.Ruta));
const Bitacora = perezosa(() => import("./pages/Bitacora").then((m) => m.Bitacora));
const SenalesPage = perezosa(() => import("./pages/SenalesPage").then((m) => m.SenalesPage));
const IA = perezosa(() => import("./pages/IA").then((m) => m.IA));
const Buzon = perezosa(() => import("./pages/Buzon").then((m) => m.Buzon));
const AlEquipo = perezosa(() => import("./pages/AlEquipo").then((m) => m.AlEquipo));
type SignIn = { forja: SignInKind; id: number; host: string };
const Cuentas = perezosa(() => import("./pages/Cuentas").then((m) => m.Cuentas));
const Permisos = perezosa(() => import("./pages/Permisos").then((m) => m.Permisos));
const Members = perezosa(() => import("./pages/Members").then((m) => m.Members));

/**
 * The app's frame: the setup page until the platform is installed (a forja and its first administrator), the welcome page
 * until you sign in, then the menu and pages.
 */
function Shell() {
  const [state, setState] = useState<{ login?: string; role?: MemberRole; org?: Org; operator?: boolean; demo?: boolean; cluster?: boolean; buzon?: boolean; sistema?: Sistema; configured?: boolean; book?: BookLinks; activity?: boolean; signIn?: SignIn[]; github?: boolean; contact?: string; productSite?: boolean; loading: boolean; sinRespuesta?: boolean }>({ loading: true });
  const telefono = useTelefono();
  useUso(!!state.login);

  useEffect(() => {
    (async () => {
      // Nothing answers and nothing was kept: say so (it comes back by itself), not the setup page.
      const setup = await api.setupStatus().catch((e) => (claseDe(e) === "unreachable" ? null : { configured: false, book: undefined, activity: false, signIn: undefined, github: false, contact: undefined, productSite: false }));
      if (!setup) return setState({ loading: false, sinRespuesta: true });
      if (!setup.configured) return setState({ configured: false, loading: false });
      try {
        const me = await api.me();
        quienEs(me.login, me.org?.name);
        session.operator = me.operator;
        session.role = me.role;
        session.cluster = !!me.cluster;
        session.mercado = !!me.mercado;
        session.buzon = !!me.buzon;
        session.appPrefix = me.appPrefix ?? "";
        session.demo = !!me.demo;
        setState({ login: me.login, role: me.role, org: me.org, operator: me.operator, demo: me.demo, cluster: me.cluster, buzon: me.buzon,
          sistema: { version: me.version, modo: me.modo, os: me.os, arch: me.arch }, configured: true, book: setup.book, contact: setup.contact, productSite: setup.productSite, loading: false });
      } catch (e) {
        if (claseDe(e) === "unreachable") return setState({ loading: false, sinRespuesta: true });
        if (!(e instanceof ApiError && e.status === 401)) throw e;
        // GitHub brings the person back here once they chose the repositories (the GitHub App's setup URL, with
        // setup_action): signing in is what follows, so it starts without asking.
        if (new URLSearchParams(location.search).has("setup_action")) return location.replace("/api/auth/login");
        setState({ configured: true, book: setup.book, activity: setup.activity, signIn: setup.signIn, github: setup.github, contact: setup.contact, productSite: setup.productSite, loading: false });
      }
    })();
  }, []);

  if (state.loading) return <div className="center muted">{t("Loading…")}</div>;
  if (state.sinRespuesta) return <MarcoPublico><NoResponde /></MarcoPublico>;

  if (!state.configured) {
    return (
      <Routes>
        <Route path="*" element={<Setup />} />
      </Routes>
    );
  }

  // The public form to write to the team, signed in or not.
  if (location.pathname === "/comentarios") return <ComentarioPublico />;
  // Someone who signed in without access lands on /pronto. On the product site (rendimiento.ai) it is «What's
  // coming», signed in or not, and the welcome page is the site's own; every other installation keeps its welcome
  // page, and /pronto there only says whom to write to for access.
  if (location.pathname === "/pronto" && state.productSite) return <Pronto book={state.book ?? {}} contact={state.contact} />;

  if (!state.login) {
    if (location.pathname === "/pronto") return <PedirAcceso contact={state.contact} />;
    if (location.pathname === "/entrar") return <Entrar book={state.book ?? {}} signIn={state.signIn ?? []} github={state.github} contact={state.contact} productSite={state.productSite} />;
    if (state.productSite) return <Sitio book={state.book ?? {}} activity={!!state.activity} signIn={state.signIn ?? []} github={state.github} contact={state.contact} />;
    return <Bienvenida book={state.book ?? {}} activity={!!state.activity} signIn={state.signIn ?? []} github={state.github} />;
  }

  const salir = () => { olvidarGuardado(); api.logout().then(() => location.assign("/")); };
  // The same pages, by name, for the search; and a few more one can look for.
  const muestra = {
    servicios: !!(state.operator && state.cluster),
    entorno: !!(state.operator && (state.cluster || state.sistema?.modo === "local")),
    bitacora: !!(state.role && state.role !== "guest"),
  };
  const buscables: PaginaBuscable[] = [
    { to: "/", nombre: t("Apps") },
    { to: "/universe", nombre: t("Universe") },
    { to: "/numeros", nombre: t("Numbers") },
    ...(muestra.servicios ? [{ to: "/services", nombre: t("Services") }, { to: "/addons", nombre: t("Add-ons") }] : []),
    ...(muestra.entorno ? [{ to: "/environment", nombre: t("Environment") }] : []),
    ...(muestra.servicios ? [{ to: "/infraestructura", nombre: t("Infrastructure") }] : []),
    { to: "/integrar", nombre: t("To merge") },
    { to: "/ruta", nombre: t("Ruta") },
    ...(muestra.bitacora ? [{ to: "/bitacora", nombre: t("Bitácora") }] : []),
    { to: "/ia", nombre: t("AI agents") },
    ...(state.operator ? [{ to: "/problems", nombre: t("Problems") }] : []),
    { to: "/seguridad", nombre: t("Security") },
    ...(state.buzon ? [{ to: "/buzon", nombre: t("The team's mailbox") }] : []),
    ...(state.role === "admin" ? [{ to: "/new", nombre: t("New app") }] : []),
    { to: "/members", nombre: t("Members") },
    { to: "/accesos/permisos", nombre: t("Permissions") },
    { to: "/escribir", nombre: t("Mail") },
  ];

  return (
    <>
      <Cielo />
      <Marco environment={muestra.entorno} inbox={!!state.buzon} actions={<>
        <Buscador paginas={buscables} telefono />
        {state.sistema?.modo === "local" && <BotonDormir operator={!!state.operator} telefono />}
        <Campana role={state.role} operator={state.operator} buzon={state.buzon} />
        {!telefono && <><TemaSwitch /><MovimientoSwitch /></>}
        <Ayudante />
        <MenuCuenta aspectoFuera={!telefono} login={state.login} role={state.role} org={state.org} demo={state.demo} salir={salir} />
      </>} />
      <main className="pagina24">
        <AvisoConexion />
        {state.sistema?.modo === "local" && <AvisoSueno operator={!!state.operator} />}
        <FallaFrontera version={state.sistema?.version} org={state.org?.name}>
        <Suspense fallback={<Cargando />}>
        <Routes>
          <Route path="/" element={<Dashboard />} />
          <Route path="/new" element={<NewApp />} />
          <Route path="/mercado" element={<Mercado />} />
          <Route path="/mercado/nuevo" element={<PuestoEditor />} />
          <Route path="/mercado/:app" element={<PuestoEditor />} />
          <Route path="/environment" element={<Environment />} />
          <Route path="/environment/llaves" element={<Llaves />} />
          <Route path="/infraestructura" element={<Infraestructura />} />
          <Route path="/infraestructura/nodos/:nombre" element={<Infraestructura />} />
          <Route path="/universe" element={<Universe />} />
          <Route path="/universe/requests/:id" element={<RequestPage />} />
          <Route path="/services" element={<Services />} />
          <Route path="/addons" element={<Addons />} />
          <Route path="/problems" element={<Problems />} />
          <Route path="/registro" element={<Registro />} />
          <Route path="/ruta" element={<Ruta me={state.login ?? ""} />} />
          <Route path="/integrar" element={<Bandeja />} />
          <Route path="/seguridad" element={<SeguridadPage />} />
          <Route path="/bitacora" element={<Bitacora />} />
          <Route path="/senales" element={<SenalesPage />} />
          <Route path="/uso" element={<UsoPage />} />
          <Route path="/numeros" element={<Numeros />} />
          <Route path="/ia" element={<IA />} />
          <Route path="/buzon" element={<Buzon />} />
          <Route path="/escribir" element={<AlEquipo />} />
          <Route path="/cuentas" element={<Cuentas />} />
          <Route path="/accesos/permisos" element={<Permisos />} />
          <Route path="/members" element={<Members me={state.login ?? ""} role={state.role ?? "guest"} org={state.org} />} />
          <Route path="/addons/:name" element={<Addons />} />
          <Route path="/services/:ns/:name" element={<Services />} />
          <Route path="/apps/:name" element={<AppPage />} />
          <Route path="/apps/:name/:tab" element={<AppPage />} />
          <Route path="/apps/:name/runs/:id" element={<RunPage />} />
          <Route path="/apps/:name/copias/:pull/explorar" element={<Explorar />} />
          <Route path="/apps/:name/explorar" element={<Explorar />} />
          <Route path="/setup" element={<Navigate to="/" />} />
          <Route path="/entrar" element={<Navigate to="/" />} />
          <Route path="/pronto" element={<Navigate to="/" />} />
          <Route path="/instalacion" element={<PrimerosAdmins me={state.login ?? ""} />} />
          <Route path="*" element={<NoExiste />} />
        </Routes>
        </Suspense>
        </FallaFrontera>
      </main>
      <Avisos />
      <Guardapolvo sistema={state.sistema} />
    </>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <BrowserRouter>
      <Shell />
    </BrowserRouter>
  </StrictMode>,
);
