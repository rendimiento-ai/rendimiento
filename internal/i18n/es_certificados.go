package i18n

// The cluster's own certificates on the Environment page (Ruta 299, encargo 191).
var _ = textos("certificados", map[string]string{
	"Cluster certificates":                                                                          "Certificados del clúster",
	"the API server does not use TLS here":                                                          "el servidor de la API no usa TLS aquí",
	"the API server showed no certificate":                                                          "el servidor de la API no mostró ningún certificado",
	"could not read when they expire: %s":                                                           "no se pudo leer cuándo vencen: %s",
	"they expire on %s, in %d days":                                                                 "vencen el %s, en %d días",
	"they expired on %s: kubectl and the platform's own clients may be refused":                     "vencieron el %s: kubectl y los clientes de la propia plataforma pueden ser rechazados",
	"k3s warns that a certificate expires soon; the API server's expires on %s":                     "k3s avisa que un certificado vence pronto; el del servidor de la API vence el %s",
	"Renew them with your distribution's own tool, then copy the administrator's kubeconfig again.": "Renuévelos con la herramienta de su distribución y luego vuelva a copiar el kubeconfig de quien administra.",
	"On the control-plane node:\n1. See the dates: sudo k3s certificate check --output table\n2. Renew: k3s renews those with less than 120 days left (90 before its May 2025 releases) when it starts: sudo systemctl restart k3s\n   To renew them all now: sudo systemctl stop k3s && sudo k3s certificate rotate && sudo systemctl start k3s\n3. Copy the kubeconfig again: sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config\n4. On another computer, copy that file and change 127.0.0.1 to the control-plane node's address.": "En el nodo del plano de control:\n1. Vea las fechas: sudo k3s certificate check --output table\n2. Renueve: k3s renueva al arrancar los que tienen menos de 120 días (90 antes de sus versiones de mayo de 2025): sudo systemctl restart k3s\n   Para renovarlos todos ya: sudo systemctl stop k3s && sudo k3s certificate rotate && sudo systemctl start k3s\n3. Vuelva a copiar el kubeconfig: sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config\n4. En otra computadora, copie ese archivo y cambie 127.0.0.1 por la dirección del nodo del plano de control.",
	"k3s renews them when it restarts with less than 120 days left (90 before its May 2025 releases), and warns on the node before then; the kubeconfig's certificate expires with them.": "k3s los renueva al reiniciarse cuando les quedan menos de 120 días (90 antes de sus versiones de mayo de 2025), y antes avisa en el nodo; el certificado del kubeconfig vence con ellos.",
})
