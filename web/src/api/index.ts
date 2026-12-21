// Typed client for the rendimiento API. Types mirror the Go JSON structs.
//
// One file per theme, with its types and its calls together. A call of `api` goes in its theme's `export default`, so
// adding one, or a type, does not touch this file; what every theme uses (request, ApiError…) is in cliente.ts.
// A new theme adds its lines here. scripts/check-api.mjs fails when a theme is left out or two define the same call.
import acceso from "./acceso";
import agentes from "./agentes";
import aplicaciones from "./aplicaciones";
import capacidad from "./capacidad";
import copias from "./copias";
import ejecuciones from "./ejecuciones";
import encargos from "./encargos";
import entorno from "./entorno";
import entregas from "./entregas";
import forjas from "./forjas";
import general from "./general";
import gitops from "./gitops";
import instalacion from "./instalacion";
import integracion from "./integracion";
import mercado from "./mercado";
import numeros from "./numeros";
import permisos from "./permisos";
import plaza from "./plaza";
import problemas from "./problemas";
import retenciones from "./retenciones";
import ruta from "./ruta";
import seguridad from "./seguridad";
import servidores from "./servidores";
import sitio from "./sitio";

export { ApiError, duration, session, subscribe, timeAgo } from "./cliente";
export * from "./acceso";
export * from "./agentes";
export * from "./aplicaciones";
export * from "./caches";
export * from "./capacidad";
export * from "./complementos";
export * from "./copias";
export * from "./ejecuciones";
export * from "./encargos";
export * from "./entorno";
export * from "./entregas";
export * from "./forjas";
export * from "./general";
export * from "./gitops";
export * from "./instalacion";
export * from "./integracion";
export * from "./mercado";
export * from "./numeros";
export * from "./permisos";
export * from "./plaza";
export * from "./problemas";
export * from "./retenciones";
export * from "./ruta";
export * from "./seguridad";
export * from "./servicios";
export * from "./servidores";
export * from "./sitio";
export * from "./universo";

export const api = {
  ...acceso,
  ...agentes,
  ...aplicaciones,
  ...capacidad,
  ...copias,
  ...ejecuciones,
  ...encargos,
  ...entorno,
  ...entregas,
  ...forjas,
  ...general,
  ...gitops,
  ...instalacion,
  ...integracion,
  ...mercado,
  ...numeros,
  ...permisos,
  ...plaza,
  ...problemas,
  ...retenciones,
  ...ruta,
  ...seguridad,
  ...servidores,
  ...sitio,
};
