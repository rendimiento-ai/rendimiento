# Configuración en git (GitOps)

Una aplicación puede guardar su configuración en un repositorio de git propio. En modo **Espejo** rendimiento escribe ahí cada versión que deja corriendo: con qué corrió la aplicación, qué versión e imágenes, y dónde. Lo que corre lo sigue decidiendo rendimiento; el repositorio es el registro que cualquiera puede leer, comparar y usar para restaurar. En modo **Git manda** es al revés: lo que se fusiona en el repositorio es lo que corre.

Este es el primero de siete pasos; [ambientes y promoción](ambientes.md) es el segundo, [Git manda](#git-manda) el tercero, [las formas del repositorio](#forms-of-the-repository) el cuarto, [Renovate en el repositorio de configuración](#renovate-in-this-project) el quinto, [lo que corre ahí](#what-runs-there) el sexto, y [los servidores propios](servidores.md) el séptimo.

## Encenderlo {#turning-it-on}

En **Configuración → Configuración en git** de la aplicación (personas administradoras):

1. Elija **Espejo: escribir cada versión en git**.
2. Ponga el **repositorio de configuración** como `dueño/nombre` en la forja de la aplicación (`git.example.com/equipo/configuracion` en GitLab o Forgejo). No puede ser el repositorio de esta ni de ninguna otra aplicación que despliegue rendimiento: escribir ahí arrancaría una ejecución.
3. La **rama** es `main` si no pone otra. La **carpeta** es opcional: las aplicaciones que comparten un repositorio toman cada una una carpeta (`shop/`).
4. **Guardar**, y luego **Escribir en git ahora** para escribir la versión que corre hoy. Desde entonces cada versión nueva se escribe sola.

El repositorio puede estar vacío: la primera escritura hace su primer commit y su rama. Debe estar en la misma cuenta u organización que el código de la aplicación, porque la instalación que lee el código es la que escribe ahí (en GitHub, agregue el repositorio a la instalación de la aplicación de rendimiento).

## Lo que escribe {#what-it-writes}

Una rama, una carpeta por ambiente, como se recomienda para los repositorios de configuración:

```
README.md
base/rendimiento.yaml               la aplicación tal como se desplegó
ambientes/produccion/version.yaml   qué versión corre ahí
ambientes/produccion/destino.yaml   dónde corre
ambientes/produccion/terceros.yaml  sus imágenes de terceros (solo si tiene)
```

Una aplicación con [ambientes](ambientes.md) antes de producción tiene una carpeta para cada uno, `ambientes/pruebas/`, con los mismos dos archivos.

Espejo escribe `README.md` solo si el repositorio no tiene uno: el README que escriba su equipo se queda como está.

`version.yaml` tiene el número, el commit, las imágenes por digest, cuándo se hizo, cómo le fue en su verificación y, si es un regreso, a qué versión regresó:

```yaml
app: shop
numero: 77
commit: 5e2f90b…
imagenes:
  web: registry.example.lan/shop/web@sha256:…
desplegada: "2026-12-09T14:00:00Z"
verificacion: passed
```

Solo se escriben los archivos que cambiaron, en un commit llamado `shop #77 en produccion (5e2f90b)`. La misma versión otra vez no escribe nada. Los secretos nunca se escriben, solo sus nombres, como en `rendimiento.yaml`.

## Cuándo escribe {#when-it-writes}

Cuando una versión queda corriendo: pasó su verificación, no tenía una que pasar (un regreso es así), o falló y se quedó porque no había a cuál regresar. Una versión que se revirtió no se escribe; se escribe el regreso que la reemplaza.

El despliegue nunca espera a git ni falla por él. Si una escritura falla (el repositorio no existe, la instalación no puede escribir ahí), la Configuración de la aplicación dice por qué, y **Escribir en git ahora** lo intenta de nuevo. `app_estado` les muestra lo mismo a los agentes.

## Git manda {#git-manda}

En **Git manda** el repositorio decide: lo que se fusiona en su rama es lo que corre. Es el tercer paso de siete.

Elija **Git manda: lo que se fusiona en git es lo que corre**, dé el repositorio y presione **Ver qué cambiaría**. La vista previa compara lo que dice git con lo que corre, ambiente por ambiente: **0 por actualizar** quiere decir que son lo mismo, y guardar no cambia nada. Viniendo de Espejo, el repositorio ya tiene lo que corre, así que casi siempre es 0. **Guardar** lo enciende.

rendimiento lee la rama con cada push al repositorio (su webhook) y cada tres minutos. **Sincronizar ahora** la lee en ese momento, y **Ver qué cambiaría** muestra el plan sin aplicarlo. La carpeta de cada ambiente dice qué corre ahí:

- `ambientes/<ambiente>/version.yaml` con un número mayor promueve esa versión desde el ambiente anterior, con las mismas imágenes. Tiene que ser la versión que corrió ese ambiente, por número y por digest. Las versiones nuevas siguen llegando al primer ambiente con un push al repositorio de la aplicación, como siempre.
- `ambientes/produccion/version.yaml` con un número menor regresa producción a esa versión, con sus imágenes y sus ajustes, como una versión nueva.
- Un cambio en `base/rendimiento.yaml` (réplicas, variables, dominios, los ajustes de los servicios) despliega las mismas imágenes con los ajustes nuevos: una versión nueva en producción, la misma versión con sus ajustes nuevos en un ambiente anterior. Un commit que cambia una versión y también la base aplica primero la versión y enseguida los ajustes.
- Un cambio en `ambientes/<ambiente>/terceros.yaml` (una [imagen de terceros](#renovate-in-this-project), por ejemplo la que actualizó Renovate) despliega ahí la misma versión con esa imagen.

Un archivo que no se puede usar (no se lee, nombra otra aplicación, o una imagen no está fijada por digest) se reporta en la Configuración de la aplicación y en `app_estado`, y se deja fuera: lo que tocaría sigue corriendo como está. Un cambio que no se pudo aplicar (por ejemplo, porque falló una tarea antes de desplegar) también se reporta ahí, y rendimiento no lo vuelve a intentar en cada lectura: espera un commit nuevo o **Sincronizar ahora**. Regresar a una versión anterior en un ambiente antes de producción todavía no se hace desde git.

Cambiar una versión desde rendimiento (promover, regresar) primero la escribe en git. Si git no puede recibir el commit, nada cambia y el error lo dice. El regreso automático tras una verificación fallida es la excepción: sigue aunque git esté caído, y se escribe cuando git lo puede recibir.

**Suspenda** una aplicación como antes para que rendimiento no le aplique nada; la lectura de git sigue, y la vista previa sigue mostrando lo que haría.

### Cambiado a mano {#changed-by-hand}

En Git manda, rendimiento nunca sobrescribe en silencio lo que alguien cambió a mano en el clúster (`kubectl scale`, `kubectl edit`). El campo se queda como corre, y la tarjeta del ambiente lo muestra: el objeto, el campo, lo que dice git, lo que corre y quién lo cambió. Dos botones lo resuelven (administradores):

- **Regresar a lo de git** vuelve a poner lo que dice git.
- **Guardar en git** abre una solicitud de cambios en el repositorio de configuración con lo que corre ahora. Al fusionarla se queda; al cerrarla, git se queda como está y el cambio se sigue mostrando hasta que alguien regrese a lo de git. Por ahora guarda réplicas; lo demás se cambia en el repositorio.

`app_estado` les muestra lo mismo a los agentes: el commit aplicado, sus problemas y lo que se cambió a mano, por ambiente.

## Formas del repositorio {#forms-of-the-repository}

**Forma del repositorio**, en la Configuración de la aplicación, dice dónde viven los archivos de cada ambiente. El árbol de abajo muestra los archivos de la forma elegida, cuál escribe rendimiento y cuál toca Renovate, y el aviso de esa forma.

| | Una carpeta por ambiente (recomendada) | Una rama por ambiente | Un repositorio por ambiente |
|---|---|---|---|
| Dónde | una rama, `ambientes/<ambiente>/` dentro de la carpeta de la aplicación | la rama de producción, y una rama por ambiente con su nombre | el repositorio de producción, y un repositorio por ambiente, `<repositorio>-<ambiente>` |
| Archivos | `base/rendimiento.yaml`, y `version.yaml` y `destino.yaml` por ambiente | `rendimiento.yaml`, `version.yaml` y `destino.yaml` en la raíz de cada rama | lo mismo, en la raíz de cada repositorio |
| Promover | una solicitud que copia un `version.yaml` | una solicitud de la rama de un ambiente a la del siguiente | una solicitud en el repositorio del siguiente ambiente |
| Cuidado con | nada más | integrar se lleva todas las líneas en que difieren las ramas | cada repositorio necesita la instalación y sus propios revisores |

La rama o el repositorio de cada ambiente se puede cambiar a mano debajo del árbol; producción siempre usa el repositorio y la rama de arriba. Dos ambientes no pueden compartir un lugar, y se rechaza un repositorio que ya usa otra aplicación.

**Por qué se recomienda una carpeta por ambiente.** Todo lo que corre está en una rama: con ver `main` se sabe qué corre dónde, una promoción es un cambio de un archivo que cualquiera puede revisar, y nada más viaja con ella. Es lo que recomiendan Flux y Argo CD. Una rama por ambiente parece sencilla, pero integrar una rama en otra se lleva todo lo demás en que difieren (una variable que se probó en pruebas, un dominio); rendimiento muestra esas líneas en **Ver qué se lleva integrar**, ambiente por ambiente, antes de que alguien integre. Un repositorio por ambiente sirve para cerrar producción a pocas personas: quien puede fusionar en el repositorio de producción decide lo que corre ahí.

**Promover a … con una solicitud** (Git manda) abre la solicitud para el siguiente ambiente: el `version.yaml` copiado en las formas de carpetas y de repositorios, la integración de las ramas en la forma de ramas. Al fusionarla se promueve; al cerrarla no cambia nada.

**Cambiar de forma** escribe los archivos de lo que corre ahora en la nueva forma, en una solicitud por lugar, y no borra los anteriores. La rama de un ambiente que todavía no existe se crea desde la de producción; un repositorio que falta se reporta, para crearlo y guardar otra vez. En Git manda, fusione esas solicitudes antes de confiar en la nueva forma: mientras tanto git no tiene ahí nada que diga qué corre, y la vista previa lo muestra. Los archivos anteriores se pueden borrar a mano cuando los nuevos ya estén fusionados.

## Renovate en este proyecto {#renovate-in-this-project}

En Git manda, **Renovate en este proyecto** (en la tarjeta Configuración en git, en Configuración) hace que Renovate cubra también el repositorio de configuración, además del de la aplicación. Es para las imágenes que rendimiento no construye: una base de datos, un caché, una imagen que un servicio corre tal cual.

- Esas imágenes viven en `terceros.yaml`, uno por ambiente, junto a su `version.yaml`. Renovate cambia solo el del primer ambiente (`ambientes/pruebas/terceros.yaml` en la forma recomendada), así que su solicitud se prueba ahí primero. Producción recibe la imagen nueva solo cuando la versión se promueve; entonces rendimiento escribe el `terceros.yaml` de producción. Renovate nunca se fusiona solo.
- Las imágenes que construye rendimiento no las toca Renovate: suben por promoción, del primer ambiente a producción.
- Una [retención](renovate.md#holding-back) sobre una de esas imágenes se vuelve regla de Renovate en este repositorio, igual que en el de la aplicación.

```yaml
# ambientes/pruebas/terceros.yaml
servicios:
  proxy: nginx:1.27
necesidades:
  postgres: postgres:17-alpine
```

Encenderlo escribe `renovate.json` (donde vive producción; en la forma de un repositorio por ambiente, en el repositorio del primer ambiente) y el `terceros.yaml` del primer ambiente. Cada push vuelve a escribir el `terceros.yaml` de ese ambiente con lo que dice el `rendimiento.yaml` de la aplicación, conservando una imagen más nueva que Renovate haya fusionado ahí. Una actualización mayor de postgres abre su solicitud con una nota: sus datos necesitan migrarse, no solo una imagen nueva. Apagarlo deja `renovate.json` en el repositorio; bórrelo ahí para detener a Renovate. En Espejo no se puede encender, porque un cambio fusionado en el repositorio no se aplicaría.

## Lo que corre ahí {#what-runs-there}

Bajo los ambientes, en la pestaña Versiones de la aplicación, **Lo que corre ahí** lee, solo lectura, lo que corre donde despliega cada ambiente y lo pone junto a lo que describe git. Funciona con GitOps encendido o apagado.

- **En un clúster:** los objetos de los espacios de nombres de la aplicación (uno por ambiente, y el propio de la aplicación para producción) que rendimiento no hizo: Deployments, StatefulSets, DaemonSets, CronJobs, Jobs, Pods, Services, Ingresses, ConfigMaps y reclamos de volumen. Un CronJob hecho con `kubectl create` sale *fuera de git*. Nunca lee Secrets y nunca muestra el valor de una variable ni lo que guarda un ConfigMap: solo su nombre y cuándo se hizo. Cuando el clúster no deja a rendimiento listar uno de estos tipos, la sección dice cuál, sigue mostrando lo demás y no dice que todo está en git; pasa en una instalación con permisos más viejos que su versión, y quien administra la plataforma lo arregla con `make deploy`, o con `helm upgrade` si usa el chart ([Permisos](../environment/deploy.md#permissions-and-why-they-are-shaped-this-way)).
- **En una computadora:** los contenedores del motor de contenedores que no son de ningún proyecto.
- **En un [servidor propio](servidores.md):** por cada servidor donde corre un ambiente, sus contenedores que no son de ningún proyecto, con **Describirlo en el proyecto** (abre la misma solicitud de cambios que adoptar), y sus servicios de systemd aparte de los del propio servidor (`ssh`, `cron`, `docker` y similares), que se muestran: `rendimiento.yaml` no puede describirlos.

**Adoptar al proyecto** (colaboradores) abre una solicitud de cambios que agrega el objeto al `rendimiento.yaml` de la aplicación: un CronJob queda como entrada de `jobs`, un Deployment o un contenedor como entrada de `services`, con su imagen, su horario o su puerto y sus réplicas. Una variable con valor simple entra con nombre y valor, salvo que su nombre o su valor parezcan un secreto; una que viene de un Secret queda como referencia a ese Secret; lo que no puede llevar se lista en la descripción de la solicitud para terminarlo a mano. Los comentarios del archivo se quedan. Integrarla es lo que adopta: con el mismo nombre, rendimiento toma el objeto en su lugar en el siguiente despliegue, sin una segunda copia. Cerrarla no cambia nada. Los tipos que `rendimiento.yaml` no puede describir (un ConfigMap, un Pod suelto) se muestran pero no se adoptan.

En una computadora, **Adoptar o quitar** abre dos opciones: adoptarlo a esta aplicación como arriba (el contenedor viejo sigue hasta que alguien lo quite, para que los dos no se peleen un puerto) o quitarlo con sus volúmenes, que los administradores de la plataforma confirman escribiendo su nombre. Nada más aquí cambia algo.

Abajo sale lo que pide atención:

- **Seguridad:** las versiones de imágenes conocidas (Postgres, Redis, nginx, MySQL, MongoDB y otras) consultadas en [OSV](https://osv.dev), como en la [revisión de cada ejecución](seguridad.md), a lo más cada seis horas. Las imágenes que construyó rendimiento se cuentan, no se consultan: las revisa la revisión de cada ejecución.
- **Certificado:** cuándo vence el certificado del clúster. Se pone ámbar a los 120 días en k3s y a los 90 en las demás distribuciones, y urgente a los 30, igual que en [Entorno](../environment/deploy.md#cluster-certificates): es el mismo certificado. En k3s, que emite certificados por un año, **Cómo renovarlo** da los pasos: `sudo k3s certificate check` en el plano de control, `sudo systemctl restart k3s` (renueva lo que vence en menos de 120 días, 90 antes de sus versiones de mayo de 2025; `sudo k3s certificate rotate` antes de reiniciar lo fuerza) y copiar otra vez el kubeconfig con `sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config`. Desde otra máquina, ponga la dirección del plano de control en lugar de `127.0.0.1`.
- **Uso:** lo que piden los pods de cada ambiente, CPU y memoria, junto a lo que tiene el clúster.

Los agentes leen lo mismo con `corre_leer`, con el permiso de ver la infraestructura.

## Lo que todavía no hace {#what-it-does-not-do-yet}

En Espejo un cambio hecho en el repositorio no se aplica: rendimiento decide lo que corre. La promoción con una solicitud solo está en Git manda. Adoptar cubre CronJobs, Deployments y contenedores; los demás tipos solo se muestran.
