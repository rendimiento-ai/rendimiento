package i18n

var _ = textos("permisos", map[string]string{
	// Agents' permissions (platform/agentes_infra.go, api/permisos.go).
	"%s has no service %s": "%s no tiene el servicio %s",
	"not the default branch %s: it deploys, and a person runs it": "no la rama principal %s: despliega, y eso lo hace una persona",
	"no such agent": "no existe ese agente",
	"that mode is not allowed for that permission: reading the code is always on, and actions with effect are never always": "ese modo no se permite para ese permiso: leer el código siempre está encendido, y las acciones con efecto nunca van en «Siempre»",
	"too many apps":                               "demasiadas apps",
	"bad grant id":                                "número de permiso no válido",
	"no such grant":                               "no existe ese permiso",
	"bad permission request id":                   "número de pedido no válido",
	"no such permission request":                  "no existe ese pedido de permiso",
	"only administrators give agents permissions": "solo las personas administradoras dan permisos a los agentes",
	"this request was answered already":           "alguien ya respondió este pedido",
	"that answer is not possible for this request: an action with effect is allowed only once": "esa respuesta no se puede dar a este pedido: una acción con efecto se permite solo una vez",

	// Rules finer than one mode (encargo 125; store/permisos_reglas.go, api/permisos.go).
	"you said yes already: this request needs another person's yes": "usted ya dijo que sí: este pedido necesita el sí de otra persona",
	"bad rule id":                                     "número de regla no válido",
	"no such rule":                                    "no existe esa regla",
	"name one of your apps":                           "nombre una de sus apps",
	"a rule needs a name":                             "una regla necesita un nombre",
	"the name or the why is too long":                 "el nombre o el porqué son demasiado largos",
	"too many actions, apps or branches":              "demasiadas acciones, apps o ramas",
	"who: not one of the platform's agents nor a key": "quién: no es uno de los agentes de la plataforma ni una llave",
	"who: name the person or the group":               "quién: nombre a la persona o el grupo",
	"who: everyone, the agents, the keys, one agent or key, a person or a group": "quién: todos, los agentes, las llaves, un agente o una llave, una persona o un grupo",
	"not an action: %s":                          "no es una acción: %s",
	"not a branch pattern: %s":                   "no es un patrón de rama: %s",
	"not an app pattern: %s":                     "no es un patrón de app: %s",
	"days go from 0 (Sunday) to 6 (Saturday)":    "los días van de 0 (domingo) a 6 (sábado)",
	"hours: from and until, 0 to 24, or neither": "horas: desde y hasta, de 0 a 24, o ninguna",
	"not a time zone: %s":                        "no es una zona horaria: %s",
	"a rule asks one or two people":              "una regla le pide a una o dos personas",
	"the effect is allow, ask or deny":           "el efecto es permitir, pedir o negar",
})
