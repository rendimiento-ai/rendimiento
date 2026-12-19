package i18n

var _ = textos("copias", map[string]string{
	"Live at %s": "En vivo en %s",
	"**Tests:** not run, the copy did not become healthy: %s.": "**Pruebas:** no corrieron, la copia no quedó sana: %s.",
	"**Tests:** not run, this run has no image of %s.":         "**Pruebas:** no corrieron, esta ejecución no tiene la imagen de %s.",
	"**Tests:** they left no report (%s).":                     "**Pruebas:** no dejaron informe (%s).",
	"- failed: %s":                                             "- falló: %s",
	"- failed, then passed on its retry: %s":                   "- falló y luego pasó al reintentarla: %s",
	"**Tests:** %d of %d passed against this copy.":            "**Pruebas:** pasaron %d de %d contra esta copia.",
	"**Preview of #%d:** %s\n\nIt shows commit `%s` (run [#%d](%s/apps/%s/runs/%d)). It is deleted when this pull request is closed or merged, or on %s if nothing is pushed before.": "**Vista previa de #%d:** %s\n\nMuestra el commit `%s` (ejecución [#%d](%s/apps/%s/runs/%d)). Se borra cuando esta solicitud se cierre o se integre, o el %s si antes no se envía nada.",
	"**Preview of #%d:** deleted, %s.":             "**Vista previa de #%d:** borrada, %s.",
	"to make room for a newer pull request's copy": "para dejar lugar a la copia de una solicitud más nueva",
	"the pull request was closed":                  "se cerró la solicitud",
	"a dependency update gets no copy":             "una actualización de dependencias no lleva copia",
	"its app is gone":                              "su aplicación ya no existe",
	"the app no longer asks for previews":          "la aplicación ya no pide vistas previas",
	"no push for longer than the app keeps a copy": "pasó más tiempo sin envíos del que la aplicación guarda una copia",
	"This pull request's copy. It is deleted when the pull request is closed, or after %d days without a push.": "La copia de esta solicitud. Se borra cuando la solicitud se cierra, o después de %d días sin un envío.",
	"its checks en seco ended long ago": "sus pruebas en seco terminaron hace mucho",

	// The copies on the Caminos tab (platform/copias_vista.go, api/copias.go, Ruta 180).
	"the pull request was merged": "se integró la solicitud",
	"the branch of pull request #%d is not known: push to it to make its copy again": "no se sabe cuál es la rama de la solicitud #%d: envíe un cambio a ella para volver a hacer su copia",
	"no run of branch %s passed: there is no commit to make the copy with":           "ninguna ejecución de la rama %s pasó: no hay un commit con el cual hacer la copia",
	"the commit of run %d asks for no previews":                                      "el commit de la ejecución %d no pide vistas previas",
	"the copy is already kept %d days after its last push, the most there is":        "la copia ya se guarda %d días después de su último envío, lo más que se puede",
	"**Kept longer:** %s asked rendimiento to keep this copy until %s.":              "**Se guarda más tiempo:** %s le pidió a rendimiento guardar esta copia hasta el %s.",
	"by %s, from rendimiento; the next push to its branch makes it again":            "por %s, desde rendimiento; el siguiente envío a su rama la vuelve a hacer",
	"bad pull request number":            "número de solicitud no válido",
	"this pull request has no live copy": "esta solicitud no tiene una copia viva",
})
