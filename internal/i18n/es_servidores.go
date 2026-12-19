package i18n

var _ = textos("servidores", map[string]string{
	// Servidores propios por SSH (platform/servidores.go, servidor, encargo 163).
	"servers of one's own need the sealed store of secrets: set SECRETS_KEY_FILE":                  "los servidores propios necesitan el almacén sellado de secretos: defina SECRETS_KEY_FILE",
	"the server now presents another fingerprint than the one confirmed: try it again and compare": "el servidor ahora presenta otra huella distinta de la que se confirmó: pruébelo de nuevo y compárela",
	"an environment runs on this server: move it elsewhere in its rendimiento.yaml first":          "un ambiente corre en este servidor: primero llévelo a otro lugar en su rendimiento.yaml",
	"server %s":     "servidor %s",
	"the server %s": "el servidor %s",
	"server %s: the server's fingerprint has not been confirmed yet: it presented %s; a person must confirm it is the server's before rendimiento uses it":                                         "servidor %s: la huella del servidor aún no se confirma: presentó %s; una persona debe confirmar que es la del servidor antes de que rendimiento lo use",
	"server %s: the server's fingerprint changed: it was %s and now it is %s; if the server was not reinstalled, someone may be in between. Nothing ran on it until a person confirms the new one": "servidor %s: la huella del servidor cambió: era %s y ahora es %s; si el servidor no se reinstaló, puede haber alguien en medio. No se corrió nada en él hasta que una persona confirme la nueva",
	"the server's fingerprint has not been confirmed yet: it presented %s; a person must confirm it is the server's before rendimiento uses it":                                                    "la huella del servidor aún no se confirma: presentó %s; una persona debe confirmar que es la del servidor antes de que rendimiento lo use",
	"the server's fingerprint changed: it was %s and now it is %s; if the server was not reinstalled, someone may be in between. Nothing ran on it until a person confirms the new one":            "la huella del servidor cambió: era %s y ahora es %s; si el servidor no se reinstaló, puede haber alguien en medio. No se corrió nada en él hasta que una persona confirme la nueva",
	"there is no server by that name":                                "no hay un servidor con ese nombre",
	"a server by that name already exists":                           "ya existe un servidor con ese nombre",
	"servers need the sealed store of secrets: set SECRETS_KEY_FILE": "los servidores necesitan el almacén sellado de secretos: defina SECRETS_KEY_FILE",

	// Lo que corre ahí (platform/corre.go, encargo 162).
	"%s already has an entry named %s: rename one of them first": "%s ya tiene una entrada llamada %s: primero cambie el nombre de una de ellas",
	"%s belongs to a project: it goes with the project":          "%s es de un proyecto: se va con el proyecto",
	"%s could not be read: %s":                                   "no se pudo leer %s: %s",
	"Adopt the %s %s into rendimiento":                           "Adoptar el %s %s en rendimiento",
	"It was found in %s, and rendimiento.yaml describes every environment: if it should run only there, change it before merging.": "Se encontró en %s, y rendimiento.yaml describe todos los ambientes: si solo debe correr ahí, cámbielo antes de unir la solicitud.",
	"Left out, for a person to finish:": "Quedó fuera, para que una persona lo termine:",
	"Opened from rendimiento by %s.":    "Abierta desde rendimiento por %s.",
	"The %s %s runs in %s and no file described it. This adds it to %s; once it is merged, the release that follows takes it over in place, without starting it again.": "El %s %s corre en %s y ningún archivo lo describía. Esto lo agrega a %s; al unirla, la versión que sigue lo toma tal como está, sin volver a arrancarlo.",
	"a pull request to adopt it is open already":                                                       "ya hay una solicitud de cambios abierta para adoptarlo",
	"only a container of no project on this computer can be removed from here":                         "desde aquí solo se puede quitar un contenedor sin proyecto de esta computadora",
	"rendimiento.yaml can describe a CronJob, a Deployment or a container; this is shown, not adopted": "rendimiento.yaml puede describir un CronJob, un Deployment o un contenedor; esto se muestra, pero no se adopta",
	"that object is rendimiento's already, or it is no longer there":                                   "ese objeto ya es de rendimiento, o ya no está",
	"the namespace %s": "el espacio de nombres %s",
	"this computer":    "esta computadora",
	"say which object to adopt: its kind and its name": "diga qué objeto adoptar: su tipo y su nombre",
	"type the container's name, %s, to confirm":        "escriba el nombre del contenedor, %s, para confirmar",
	"this computer's containers could not be read: %s": "no se pudieron leer los contenedores de esta computadora: %s",
})
