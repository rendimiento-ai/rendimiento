package i18n

var _ = textos("mercado", map[string]string{
	"there is no stall named %q":               "no hay ningún puesto llamado %q",
	"%s is an app, not a stall of the Mercado": "%s es una aplicación, no un puesto del Mercado",

	// The Mercado (internal/mercado, internal/api/mercado.go).
	"a detail is longer than %d characters (%d for its label)": "un dato pasa de %d caracteres (%d en su etiqueta)",
	"a page holds up to %d details":                            "una página lleva hasta %d datos",
	"a page holds up to %d links":                              "una página lleva hasta %d enlaces",
	"a page holds up to %d photos, not %d":                     "una página lleva hasta %d fotos, no %d",
	"a photo is larger than %d MB":                             "una foto pasa de %d MB",
	"a photo must be a JPEG, PNG, WebP or GIF image":           "una foto debe ser una imagen JPEG, PNG, WebP o GIF",
	"%q is not an address the Mercado can publish: use a single word (letters, numbers, hyphens) under one of %s": "el Mercado no puede publicar en %q: use una sola palabra (letras, números y guiones) bajo uno de estos dominios: %s",
	"%q is not an email address":                                   "%q no es un correo electrónico",
	"%q is not a phone number":                                     "%q no es un número de teléfono",
	"%q is not a %s username":                                      "%q no es un nombre de usuario de %s",
	"%q is not a web address":                                      "%q no es una dirección web",
	"%s already has a repository named %q; choose another address": "%s ya tiene un repositorio llamado %q; elija otra dirección",
	"%s is already taken by %s":                                    "%s ya está ocupada por %s",
	"the motto is longer than %d characters":                       "el lema pasa de %d caracteres",
	"the name is longer than %d characters":                        "el nombre pasa de %d caracteres",
	"the page needs an address":                                    "la página necesita una dirección",
	"the page needs a name":                                        "la página necesita un nombre",
	"the page's language must be es or en, not %q":                 "el idioma de la página debe ser es o en, no %q",
	"there is already an app named %q; choose another address":     "ya existe una aplicación llamada %q; elija otra dirección",
	"the text is longer than %d characters":                        "el texto pasa de %d caracteres",
	"unknown kind of link %q":                                      "tipo de enlace desconocido: %q",
	"unknown kind of page %q":                                      "tipo de página desconocido: %q",
	"unknown palette %q":                                           "paleta desconocida: %q",
	"the Mercado is not set up":                                    "el Mercado no está configurado",
	"this app is not a page of the Mercado":                        "esta aplicación no es una página del Mercado",
})
