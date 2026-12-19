/// <reference types="vite/client" />
// Spanish for every phrase in the UI, keyed by its English text (see ../i18n.ts).
// Usted, and technical terms in Spanish (despliegue, construcción, versión, complemento…).
// The phrases live in es/<topic>.ts, one file for each topic, so two branches on different topics do not
// touch the same file; what several topics use goes in es/general.ts. Every file of the folder is read
// here by itself, at build time and into this same chunk: there is no list to add a new one to.
// scripts/check-i18n.mjs fails when a phrase is in two files, or twice in one.
const catalogs = import.meta.glob<Record<string, string>>("./es/*.ts", { eager: true, import: "default" });

export const es: Record<string, string> = Object.assign({}, ...Object.values(catalogs));
