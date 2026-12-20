// Spanish for the packages of the systemd services on servers of one's own and their advisories (see ../es.ts,
// pendiente 348).
export default {
  "the mirror at home has no advisories for this system": "el espejo de la casa no tiene avisos de este sistema",
  "{server}: the packages of its systemd services were not looked up (OSV does not name its system's packages).": "{server}: los paquetes de sus servicios de systemd no se revisaron (OSV no nombra los paquetes de su sistema).",
  "{pkg} {version} (service {service} on {server}): not looked up ({why}).": "{pkg} {version} (servicio {service} en {server}): sin revisar ({why}).",
  "{pkg} {version} (service {service} on {server}): no known advisories.": "{pkg} {version} (servicio {service} en {server}): sin avisos conocidos.",
  "{pkg} {version} (service {service} on {server}) has {n} advisory.": "{pkg} {version} (servicio {service} en {server}) tiene {n} aviso.",
  "{pkg} {version} (service {service} on {server}) has {n} advisories.": "{pkg} {version} (servicio {service} en {server}) tiene {n} avisos.",
} satisfies Record<string, string>;
