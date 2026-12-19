package i18n

var _ = textos("servicios", map[string]string{
	"ArgoCD application %s":                                         "Aplicación de ArgoCD %s",
	"Built by rendimiento from %s, part of the %s app":              "Construido por rendimiento desde %s, parte de la aplicación %s",
	"Deployed by hand (kubectl or a script); nothing reconciles it": "Desplegado a mano (kubectl o un script); nada lo concilia",
	"Helm release %s":                                               "Instalación de Helm %s",
	"Installed by the %s add-on, kept in sync by rendimiento":       "Instalado por el complemento %s, sincronizado por rendimiento",
	"Private to %s: its services get the address and password injected. Other apps should declare their own `needs: [%s]`.": "Privado de %s: sus servicios reciben la dirección y la contraseña. Las demás aplicaciones deben declarar su propio `needs: [%s]`.",
	"Ready-made image %s, run by the %s app":                                                         "Imagen lista para usar %s, ejecutada por la aplicación %s",
	"Run by rendimiento because %s's services need %s; credentials are in the %s-credentials secret": "Ejecutado por rendimiento porque los servicios de %s necesitan %s; las credenciales están en el secreto %s-credentials",
})
