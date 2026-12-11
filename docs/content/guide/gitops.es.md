# Configuración en git (GitOps)

Una aplicación puede guardar su configuración en un repositorio de git propio. En modo **Espejo** rendimiento escribe ahí cada versión que deja corriendo: con qué corrió la aplicación, qué versión e imágenes, y dónde. Lo que corre lo sigue decidiendo rendimiento; el repositorio es el registro que cualquiera puede leer, comparar y usar para restaurar.

Este es el primero de siete pasos; [ambientes y promoción](ambientes.md) es el segundo. El modo en que git decide y Renovate en el repositorio de configuración vienen después.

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

## Lo que todavía no hace {#what-it-does-not-do-yet}

Un cambio hecho en el repositorio no se aplica: en Espejo, rendimiento decide lo que corre. El modo en que git decide, la promoción como solicitud en el repositorio, y el consejo sobre lo que corre y no está en git vienen en los siguientes pasos.
