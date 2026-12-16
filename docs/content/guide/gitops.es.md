# Configuración en git (GitOps)

Una aplicación puede guardar su configuración en un repositorio de git propio. En modo **Espejo** rendimiento escribe ahí cada versión que deja corriendo: con qué corrió la aplicación, qué versión e imágenes, y dónde. Lo que corre lo sigue decidiendo rendimiento; el repositorio es el registro que cualquiera puede leer, comparar y usar para restaurar. En modo **Git manda** es al revés: lo que se fusiona en el repositorio es lo que corre.

Este es el primero de siete pasos; [ambientes y promoción](ambientes.md) es el segundo, y [Git manda](#git-manda) el tercero. Renovate en el repositorio de configuración viene después.

## Encenderlo {#turning-it-on}

En **Ajustes → Configuración en git** de la aplicación (personas administradoras):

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

El despliegue nunca espera a git ni falla por él. Si una escritura falla (el repositorio no existe, la instalación no puede escribir ahí), los Ajustes de la aplicación dicen por qué, y **Escribir en git ahora** lo intenta de nuevo. `app_estado` les muestra lo mismo a los agentes.

## Git manda {#git-manda}

En **Git manda** el repositorio decide: lo que se fusiona en su rama es lo que corre. Es el tercer paso de siete.

Elija **Git manda: lo que se fusiona en git es lo que corre**, dé el repositorio y presione **Ver qué cambiaría**. La vista previa compara lo que dice git con lo que corre, ambiente por ambiente: **0 por actualizar** quiere decir que son lo mismo, y guardar no cambia nada. Viniendo de Espejo, el repositorio ya tiene lo que corre, así que casi siempre es 0. **Guardar** lo enciende.

rendimiento lee la rama con cada push al repositorio (su webhook) y cada tres minutos. **Sincronizar ahora** la lee en ese momento, y **Ver qué cambiaría** muestra el plan sin aplicarlo. La carpeta de cada ambiente dice qué corre ahí:

- `ambientes/<ambiente>/version.yaml` con un número mayor promueve esa versión desde el ambiente anterior, con las mismas imágenes. Tiene que ser la versión que corrió ese ambiente, por número y por digest. Las versiones nuevas siguen llegando al primer ambiente con un push al repositorio de la aplicación, como siempre.
- `ambientes/produccion/version.yaml` con un número menor regresa producción a esa versión, con sus imágenes y sus ajustes, como una versión nueva.
- Un cambio en `base/rendimiento.yaml` (réplicas, variables, dominios, los ajustes de los servicios) despliega las mismas imágenes con los ajustes nuevos: una versión nueva en producción, la misma versión con sus ajustes nuevos en un ambiente anterior. Un commit que cambia una versión y también la base aplica primero la versión y enseguida los ajustes.

Un archivo que no se puede usar (no se lee, nombra otra aplicación, o una imagen no está fijada por digest) se reporta en los Ajustes de la aplicación y en `app_estado`, y se deja fuera: lo que tocaría sigue corriendo como está. Un cambio que no se pudo aplicar (por ejemplo, porque falló una tarea antes de desplegar) también se reporta ahí, y rendimiento no lo vuelve a intentar en cada lectura: espera un commit nuevo o **Sincronizar ahora**. Regresar a una versión anterior en un ambiente antes de producción todavía no se hace desde git.

Cambiar una versión desde rendimiento (promover, regresar) primero la escribe en git. Si git no puede recibir el commit, nada cambia y el error lo dice. El regreso automático tras una verificación fallida es la excepción: sigue aunque git esté caído, y se escribe cuando git lo puede recibir.

**Suspenda** una aplicación como antes para que rendimiento no le aplique nada; la lectura de git sigue, y la vista previa sigue mostrando lo que haría.

### Cambiado a mano {#changed-by-hand}

En Git manda, rendimiento nunca sobrescribe en silencio lo que alguien cambió a mano en el clúster (`kubectl scale`, `kubectl edit`). El campo se queda como corre, y la tarjeta del ambiente lo muestra: el objeto, el campo, lo que dice git, lo que corre y quién lo cambió. Dos botones lo resuelven (administradores):

- **Regresar a lo de git** vuelve a poner lo que dice git.
- **Guardar en git** abre una solicitud de cambios en el repositorio de configuración con lo que corre ahora. Al fusionarla se queda; al cerrarla, git se queda como está y el cambio se sigue mostrando hasta que alguien regrese a lo de git. Por ahora guarda réplicas; lo demás se cambia en el repositorio.

`app_estado` les muestra lo mismo a los agentes: el commit aplicado, sus problemas y lo que se cambió a mano, por ambiente.

## Lo que todavía no hace {#what-it-does-not-do-yet}

En Espejo un cambio hecho en el repositorio no se aplica: rendimiento decide lo que corre. La promoción como solicitud en el repositorio, y el consejo sobre lo que corre y no está en git, vienen en los siguientes pasos.
