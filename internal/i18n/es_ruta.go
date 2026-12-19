package i18n

var _ = textos("ruta", map[string]string{
	"role must be reader or collaborator":       "la función debe ser lector o colaborador",
	"unknown kind":                              "tipo desconocido",
	"the title must be 1 to 200 characters":     "el título debe tener de 1 a 200 caracteres",
	"the text is longer than 50,000 characters": "el texto pasa de 50,000 caracteres",
	"at most 10 tags":                           "como máximo 10 etiquetas",
	"this looks like it contains a secret (a password, token or key); the Ruta keeps no secrets": "esto parece contener un secreto (una contraseña, un token o una llave); la Ruta no guarda secretos",
	"bad entry id":                        "número de entrada inválido",
	"only a to-do stays open":             "solo un pendiente puede seguir abierto",
	"the name must be 1 to 60 characters": "el nombre debe tener de 1 a 60 caracteres",
	"a key lives 1 to 90 days":            "una llave dura de 1 a 90 días",
	"bad key id":                          "número de llave inválido",
	"no such key, or already revoked":     "no existe esa llave, o ya se revocó",

	// Platicar una entrada (api/platica.go).
	"lo vivido is people's own story: it is not talked over with an AI":             "lo vivido es la historia de una persona: no se platica con una IA",
	"write a message, up to 8,000 characters":                                       "escriba un mensaje, de hasta 8,000 caracteres",
	"this conversation reached its cap (%s): say whether to go on":                  "esta plática llegó a su tope (%s): diga si se sigue",
	"The AI could not answer: %s":                                                   "La IA no pudo responder: %s",
	"that AI cannot answer here; choose one of the list":                            "esa IA no puede responder aquí; escoja una de la lista",
	"the idea must be up to 4,000 characters":                                       "la idea puede tener hasta 4,000 caracteres",
	"talk it over first: the conversation is empty":                                 "primero platíquela: la plática está vacía",
	"create 1 to 10 encargos, or save the decision":                                 "cree de 1 a 10 encargos, o guarde la decisión",
	"say what was decided, up to 4,000 characters and with no secrets":              "diga qué se decidió, en hasta 4,000 caracteres y sin secretos",
	"encargo %d: the title must be 1 to 200 characters, and the detail up to 8,000": "encargo %d: el título debe tener de 1 a 200 caracteres, y el detalle hasta 8,000",
	"encargo %d: choose its app, one you may ask encargos of":                       "encargo %d: escoja su app, una a la que usted pueda pedirle encargos",
	"encargo %d: its difficulty is 1 to 10":                                         "encargo %d: su dificultad va de 1 a 10",
	"encargo %d: it is for the platform's AI or for your own agent":                 "encargo %d: es para la IA de la plataforma o para su propio agente",
	"encargo %d may come only after earlier ones":                                   "el encargo %d solo puede ir después de los anteriores",
	"none is for the platform's AI: they wait for your own agent":                   "ninguno es para la IA de la plataforma: esperan a su propio agente",
	"the cap per conversation must be between $0.05 and $20":                        "el tope por plática debe estar entre $0.05 y $20",
})
