package i18n

var _ = textos("forjas", map[string]string{
	"GitHub did not open the pull request: %s":                                                           "GitHub no abrió la solicitud de incorporación: %s",
	"app registered, but opening the PR failed: %s":                                                      "la aplicación se registró, pero falló la apertura de la solicitud: %s",
	"installation %d is not one rendimiento uses":                                                        "la instalación %d no es una de las que usa rendimiento",
	"the GitHub App is not installed on %s":                                                              "la aplicación de GitHub no está instalada en %s",
	"not connected; no repos can be deployed":                                                            "sin conectar; no se puede desplegar ningún repositorio",
	"Open %s/setup and create the GitHub App.":                                                           "Abra %s/setup y cree la aplicación de GitHub.",
	"in this app an open pull request is the yes to merge it: Merge this branch opens it and merges it":  "en esta aplicación una solicitud de incorporación abierta es el sí para integrarla: Integrar esta rama la abre y la integra",
	"in this app an open merge request is the yes to merge it: Merge this branch opens it and merges it": "en esta aplicación un merge request abierto es el sí para integrarlo: Integrar esta rama lo abre y lo integra",

	// Forjas: GitLab beside GitHub (internal/api/forjas.go, Ruta 102).
	"GitLab cannot be connected on this platform":                           "en esta plataforma no se puede conectar GitLab",
	"GitLab did not accept the sign-in: %s":                                 "GitLab no aceptó el inicio de sesión: %s",
	"GitLab did not add the project's webhook: %s":                          "GitLab no agregó el aviso de push del proyecto: %s",
	"no such GitLab connection":                                             "no existe esa conexión con GitLab",
	"rendimiento does not know the forja %s":                                "rendimiento no conoce la forja %s",
	"%s is not a GitLab address like https://git.example.com":               "%s no es una dirección de GitLab como https://git.example.com",
	"%s still builds from this GitLab: delete or disconnect its apps first": "%s todavía se construye desde este GitLab: primero borre o desconecte sus aplicaciones",
	"that GitLab account is already linked to another person":               "esa cuenta de GitLab ya está ligada a otra persona",
	"that repository is not on this GitLab":                                 "ese repositorio no está en este GitLab",
	"the OAuth application's id is missing":                                 "falta el identificador de la aplicación OAuth",
	"the OAuth application's secret is missing":                             "falta el secreto de la aplicación OAuth",
	"this organization cannot use the platform's GitLab connections yet":    "esta organización todavía no puede usar las conexiones con GitLab de la plataforma",

	// The same, for GitLab apps (inForjaWords, internal/platform/fusion.go).
	"merged merge request !%d":                                                           "se integró el merge request !%d",
	"merge request !%d conflicts with %s: not merged":                                    "el merge request !%d tiene conflictos con %s: no se integró",
	"merge request !%d waits for what GitLab asks of it (a review, a check): not merged": "el merge request !%d espera lo que GitLab le pide (una revisión, una comprobación): no se integró",
	"merge request !%d not merged: %s":                                                   "no se integró el merge request !%d: %s",
	"GitLab did not open the merge request: %s":                                          "GitLab no abrió el merge request: %s",
	"merge request !%d conflicted with %s only where both sides added lines: rendimiento joined them in %s (%s), and tests it now": "el merge request !%d chocaba con %s solo donde los dos lados agregaron líneas: rendimiento las juntó en %s (%s), y ahora lo prueba",
	"merge request !%d conflicts with %s in %s: not merged":                                                                        "el merge request !%d choca con %s en %s: no se integró",
	"GitLab merges it when its pipeline succeeds":                                                                                  "GitLab lo integrará cuando pase su integración continua",

	// Just opening the pull request, and its GitLab words (internal/platform/solo_abrir.go).
	"a run of the default branch has no pull request to open":        "una ejecución de la rama principal no tiene solicitud de incorporación que abrir",
	"the branch is already in %s: there is no pull request to open":  "la rama ya está en %s: no hay solicitud de incorporación que abrir",
	"a run of the default branch has no merge request to open":       "una ejecución de la rama principal no tiene merge request que abrir",
	"the branch is already in %s: there is no merge request to open": "la rama ya está en %s: no hay merge request que abrir",

	// Forjas: a Forgejo or a Gitea of one's own (internal/api/forgejo.go, encargo 112).
	"Forgejo cannot be connected on this platform":                           "en esta plataforma no se puede conectar Forgejo",
	"Forgejo did not accept the sign-in: %s":                                 "Forgejo no aceptó el inicio de sesión: %s",
	"Forgejo did not add the repository's webhook: %s":                       "Forgejo no agregó el aviso de push del repositorio: %s",
	"no such Forgejo connection":                                             "no existe esa conexión con Forgejo",
	"%s is not a Forgejo address like https://git.example.lan":               "%s no es una dirección de Forgejo como https://git.example.lan",
	"%s still builds from this Forgejo: delete or disconnect its apps first": "%s todavía se construye desde este Forgejo: primero borre o desconecte sus aplicaciones",
	"that Forgejo account is already linked to another person":               "esa cuenta de Forgejo ya está ligada a otra persona",
	"that repository is not on this Forgejo":                                 "ese repositorio no está en este Forgejo",
	"the OAuth2 application's client id is missing":                          "falta el ID de cliente de la aplicación OAuth2",
	"the OAuth2 application's client secret is missing":                      "falta el secreto de cliente de la aplicación OAuth2",
	"this organization cannot use the platform's Forgejo connections yet":    "esta organización todavía no puede usar las conexiones con Forgejo de la plataforma",

	// Forjas: Bitbucket Cloud (internal/api/bitbucket.go, Ruta 102).
	"Bitbucket cannot be connected on this platform":                                     "en esta plataforma no se puede conectar Bitbucket",
	"%s is not a Bitbucket workspace like bitbucket.org/my-team":                         "%s no es un espacio de trabajo de Bitbucket como bitbucket.org/mi-equipo",
	"the OAuth consumer's key is missing":                                                "falta la clave del consumidor OAuth",
	"the OAuth consumer's secret is missing":                                             "falta el secreto del consumidor OAuth",
	"no such Bitbucket connection":                                                       "no existe esa conexión con Bitbucket",
	"%s still builds from this Bitbucket workspace: delete or disconnect its apps first": "%s todavía se construye desde este espacio de trabajo de Bitbucket: primero borre o desconecte sus aplicaciones",
	"Bitbucket did not accept the sign-in: %s":                                           "Bitbucket no aceptó el inicio de sesión: %s",
	"that Bitbucket account is already linked to another person":                         "esa cuenta de Bitbucket ya está ligada a otra persona",
	"this organization cannot use the platform's Bitbucket connections yet":              "esta organización todavía no puede usar las conexiones con Bitbucket de la plataforma",
	"that repository is not in this Bitbucket workspace":                                 "ese repositorio no está en este espacio de trabajo de Bitbucket",
	"Bitbucket did not add the repository's webhook: %s":                                 "Bitbucket no agregó el aviso de push del repositorio: %s",

	// The same, for Bitbucket apps (inForjaWords, internal/platform/fusion.go).
	"pull request #%d waits for what Bitbucket asks of it (a review, a check): not merged": "la solicitud de incorporación n.º %d espera lo que Bitbucket le pide (una revisión, una comprobación): no se integró",
	"Bitbucket did not open the pull request: %s":                                          "Bitbucket no abrió la solicitud de incorporación: %s",

	// The words of other forjas (inForjaWords), outside merging.
	"GitLab did not close the merge request: %s":                                                                  "GitLab no cerró el merge request: %s",
	"GitLab did not delete the branch: %s":                                                                        "GitLab no borró la rama: %s",
	"Bitbucket did not close the pull request: %s":                                                                "Bitbucket no cerró la solicitud de incorporación: %s",
	"Bitbucket did not delete the branch: %s":                                                                     "Bitbucket no borró la rama: %s",
	"**Preview of !%d:** deleted, %s.":                                                                            "**Vista previa de !%d:** borrada, %s.",
	"to make room for another merge request's copy":                                                               "para dejar lugar a la copia de otro merge request",
	"**Preview of !%d:** asleep, %s. Its data is kept: wake it from [Roads](%s/apps/%s/caminos).":                 "**Vista previa de !%d:** dormida, %s. Sus datos se conservan: despiértela desde [Caminos](%s/apps/%s/caminos).",
	"the merge request was closed":                                                                                "se cerró el merge request",
	"This merge request's copy. It is deleted when the merge request is closed, or after %d days without a push.": "La copia de este merge request. Se borra cuando el merge request se cierra, o después de %d días sin un envío.",
	"**Preview of !%d:** %s\n\nIt shows commit `%s` (run [#%d](%s/apps/%s/runs/%d)). It is deleted when this merge request is closed or merged, or on %s if nothing is pushed before.": "**Vista previa de !%d:** %s\n\nMuestra el commit `%s` (ejecución [#%d](%s/apps/%s/runs/%d)). Se borra cuando este merge request se cierre o se integre, o el %s si antes no se envía nada.",
})
