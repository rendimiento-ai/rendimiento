package i18n

var _ = textos("problemas", map[string]string{
	"which message? (up to 300 characters)":                "¿cuál mensaje? (hasta 300 caracteres)",
	"it was tried again and has not failed for 30 minutes": "se volvió a intentar y no ha fallado en 30 minutos",
	"fixed by %s": "corregido con %s",

	// The UI's error pages, on the Problems page (internal/api/fallas.go).
	"page not found":                     "página no encontrada",
	"page refused: no access":            "página rechazada: sin acceso",
	"a page failed to show":              "una página falló al mostrarse",
	"the UI could not reach rendimiento": "la interfaz no pudo comunicarse con rendimiento",
	"too many reports for now":           "demasiados avisos por ahora",
	"not a report":                       "no es un aviso",
	"unknown kind of page":               "tipo de página desconocido",
	"a page's path starts with / and has at most 300 characters": "la ruta de una página empieza con / y tiene como máximo 300 caracteres",
	"not a version": "no es una versión",
	"not a code":    "no es un código",
})
