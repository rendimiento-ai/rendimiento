package i18n

var _ = textos("caches", map[string]string{
	"the cleaning starts at 15% free or more, and its target is at least 3 points over that and 60% at most": "la limpieza empieza con 15 % libre o más, y su meta queda al menos 3 puntos arriba y en 60 % como máximo",
	"this platform does not see its cluster's caches":                                                        "esta plataforma no ve las cachés de su clúster",
	"that node keeps no caches on its disk":                                                                  "ese nodo no guarda cachés en su disco",
	"the node is off or does not answer":                                                                     "el nodo está apagado o no responde",
	"the node is under disk pressure and takes no new pod: free space there by hand first":                   "el nodo reporta presión de disco y no recibe pods nuevos: primero libere espacio ahí a mano",
	"choose from 1 to 200 caches":                                                                            "elija de 1 a 200 cachés",
	"the caches changed since you looked: look at the list again":                                            "las cachés cambiaron desde que las vio: revise la lista otra vez",
	"a cleaning or a measure of that node is already going":                                                  "ya hay una limpieza o una medición de ese nodo en curso",
	"the measuring pod did not finish":                                                                       "el pod que mide no terminó",
	"the cleaning pod did not finish":                                                                        "el pod que limpia no terminó",
	"the maintenance pod is gone":                                                                            "el pod de mantenimiento ya no está",
	"the maintenance pod did not end within %s":                                                              "el pod de mantenimiento no terminó en %s",
	"could not tell which caches are in use: %s":                                                             "no se pudo saber qué cachés están en uso: %s",
	"BuildKit did not say what its cache holds":                                                              "BuildKit no dijo qué guarda su caché",
})
