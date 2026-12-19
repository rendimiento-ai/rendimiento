package i18n

var _ = textos("retenciones", map[string]string{
	"the GitHub App is not installed on %s (needed for %s)": "la aplicación de GitHub no está instalada en %s (hace falta para %s)",
	"Renovate could not update a lockfile":                  "Renovate no pudo actualizar un archivo de bloqueo",

	// Retenciones (platform/retenciones.go, api/retenciones.go, encargo 143).
	"name the dependency as Renovate does (pandas, @types/node, golang.org/x/net)":                                                     "nombre la dependencia como lo hace Renovate (pandas, @types/node, golang.org/x/net)",
	"say which versions Renovate may still propose (<3, 2.x)":                                                                          "diga qué versiones puede seguir proponiendo Renovate (<3, 2.x)",
	"the decision must be esperar or no_tomar":                                                                                         "la decisión debe ser esperar o no_tomar",
	"say why it is held back (at most 2000 characters)":                                                                                "diga por qué se retiene (hasta 2000 caracteres)",
	"say why it is lifted in at most 2000 characters":                                                                                  "diga por qué se levanta en hasta 2000 caracteres",
	"the version held back or the evidence is too long":                                                                                "la versión retenida o la evidencia es demasiado larga",
	"a retention looked at again on a date needs a date after today":                                                                   "una retención que se revisa en una fecha necesita una fecha posterior a hoy",
	"a retention looked at again on a version needs that version":                                                                      "una retención que se revisa con una versión necesita esa versión",
	"when it is looked at again must be aviso, fecha or version":                                                                       "cuándo se revisa debe ser aviso, fecha o version",
	"the Renovate configuration is not plain JSON: add this rule to its packageRules by hand: %s":                                      "la configuración de Renovate no es JSON simple: agregue esta regla a mano en su packageRules: %s",
	"the Renovate configuration is not plain JSON: take the rule whose description starts with «%s%d» out of its packageRules by hand": "la configuración de Renovate no es JSON simple: quite a mano de su packageRules la regla cuya description empieza con «%s%d»",
	"its rule was not in the default branch: close branch %s without merging it":                                                       "su regla no estaba en la rama principal: cierre la rama %s sin integrarla",
	"the default branch already holds this rule":                                                                                       "la rama principal ya tiene esta regla",
	"the dependency is already held; lift that retention first":                                                                        "la dependencia ya está retenida; levante primero esa retención",
	"this app has no such retention, or it was lifted already":                                                                         "esta aplicación no tiene esa retención, o ya se levantó",
	"the Renovate configuration is not plain JSON (JSON5 or comments): add the rule by hand":                                           "la configuración de Renovate no es JSON simple (JSON5 o comentarios): agregue la regla a mano",

	// Al día's analysis (agentes/al_dia.go, encargo 143).
	"the security advisories were not looked at: OSV is off (OSV_URL=off)":                                                                   "no se revisaron los avisos de seguridad: OSV está apagado (OSV_URL=off)",
	"the security advisories of %s were not looked at: the mirror of OSV at home has no dump of it yet (upload one on the Environment page)": "no se revisaron los avisos de seguridad de %s: el espejo de OSV en casa todavía no tiene su volcado (suba uno en la página Entorno)",
	"the security advisories could not be looked at: %s":                                                                                     "no se pudieron revisar los avisos de seguridad: %s",

	// Poner al día (api/al_dia.go, agentes/al_dia.go).
	"bad report number":           "número de informe no válido",
	"this app has no such report": "esta aplicación no tiene ese informe",
	"this report is already being put to work, or has nothing to change":        "este informe ya se está trabajando, o no tiene nada que cambiar",
	"who puts an app up to date must be platform or local":                      "quien pone al día una aplicación debe ser platform o local",
	"when a report is made must be toda or falla":                               "cuándo se hace un informe debe ser toda o falla",
	"the amount to start without asking must be between $0 and $5":              "el tope para empezar sin preguntar debe estar entre $0 y $5",
	"the model's report could not be read; it is asked again with the next run": "no se pudo leer el informe del modelo; se pide otra vez con la siguiente ejecución",
})
