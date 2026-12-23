# Tareas: comandos en la integración continua

Una **tarea** es cualquier comando que usted quiera ejecutar en la integración continua junto a las pruebas y las construcciones. Por ejemplo: una construcción para celulares con EAS de Expo, una prueba rápida contra una API de pruebas, un guion que publica documentación o una notificación. Las tareas se declaran bajo `tasks:` en `rendimiento.yaml`, y cada una se ejecuta como un paso de la ejecución, con su propio pod, su registro y su estado.

```yaml
services:
  - name: api
    path: api

tasks:
  - name: mobile                          # una etiqueta DNS, única entre servicios, tareas programadas y tareas
    image: node:20-bookworm               # cualquier imagen con las herramientas que el comando necesita
    path: mobile                          # carpeta de trabajo; también lo que cuenta como cambio
    command: npx --yes eas-cli build --platform all --non-interactive --no-wait
    secretEnv: { EXPO_TOKEN: expo/token } # una variable tomada de la clave de un secreto

  - name: smoke
    image: curlimages/curl:8.10.1
    command: curl -fsS https://api.shop.example.com/health
    after: [api]                          # esperar a la construcción de api (o a otra tarea)
    when: always                          # también en ramas y solicitudes de incorporación
    optional: true                        # si falla, la ejecución no falla
```

## Cómo se ejecuta una tarea {#how-a-task-runs}

```mermaid
flowchart LR
    push[envío] --> plan[Plan]
    plan --> t1[api:pruebas] --> b1[api:construcción]
    plan --> m[mobile:tarea]
    b1 --> s[smoke:tarea]
    b1 & m & s --> rel{¿todos los pasos<br/>obligatorios salieron bien?}
    rel -- sí, rama principal --> release[versión]
```

1. La confirmación se clona en el pod, exactamente igual que para las pruebas y las construcciones.
2. El comando se ejecuta con `sh -c` en `image`, desde `path`.
3. Su salida aparece en la página de la ejecución como la de cualquier otro paso.
4. Al terminar, se eliminan el pod y su secreto temporal, pase lo que pase.

El entorno de la tarea:

| Variable | Valor |
|---|---|
| `CI` | `true` |
| `GIT_SHA`, `GIT_BRANCH` | la confirmación y la rama que se ejecutan |
| `RENDIMIENTO_APP` | el nombre de la aplicación (también su espacio de nombres) |
| sus `env:` | tal como los escribió |
| sus `secrets:` y `secretEnv:` | leídos de los secretos de la aplicación cuando empieza el paso |

## Cuándo se ejecutan las tareas {#when-tasks-run}

| Situación | Qué pasa |
|---|---|
| Envío a la rama principal | Se ejecuta, a menos que no haya cambiado nada en su `path` ni en `watch:` desde la última versión, o que la ejecución de una rama ya haya pasado exactamente los mismos archivos ([probado una vez](builds.md#only-what-changed-is-rebuilt)). |
| Envío a otra rama, o una solicitud de incorporación | Se ejecuta desde el peldaño que diga su `from:` ([Peldaños](peldanos.md)); sin `from:`, solo con `when: always`, y solo cuando la rama cambia algo en su `path` o en `watch:` respecto a la rama principal (cuando la aplicación ya tiene una versión). El valor predeterminado, `when: deploy`, mantiene los secretos lejos del código sin integrar. |
| Botón **Construir ahora**, o un cambio en `rendimiento.yaml` | Se ejecuta (ante la duda, "se ejecuta todo"). |
| Falló un servicio al que espera (`after:`) | Se omite. |
| Un servicio al que espera se reutilizó (no cambió) | Se ejecuta sin esperar. |

Una tarea en la raíz del repositorio (`path: .`, el valor predeterminado) cuenta cualquier cambio, así que se ejecuta en cada envío. Dele a una tarea su propio `path` (y `watch:` para las carpetas compartidas) para que solo se ejecute cuando cambió algo relevante. Una construcción para celulares que solo corre cuando cambia `mobile/` ahorra tiempo y créditos de construcción de EAS.

## Éxito y versiones {#success-and-releases}

- Una tarea **obligatoria** que falla hace fallar la ejecución, y **no se publica nada**. Es lo que usted quiere en comprobaciones como un ensayo de una migración, o una prueba rápida de algo de lo que depende la versión.
- Una tarea **opcional** (`optional: true`) aparece como fallida en la página de la ejecución, pero la ejecución sale bien de todos modos y se publica.
- Las tareas nunca producen imágenes, así que no cambian lo que contiene una versión.
- Una **biblioteca** no tiene servicio que desplegar: su `rendimiento.yaml` puede tener solo `tasks:` (sus pruebas, con `when: always`). Una ejecución en su rama principal sale bien con *probada; no hay nada que desplegar*, y no crea versión. La interfaz la muestra como **Biblioteca**, no como una aplicación que espera algo.

## Secretos {#secrets}

Defina los valores en la página **Configuración → Secretos** de la aplicación. Los secretos que nombran las tareas aparecen ahí junto a los de los servicios.

- `secrets: [nombre]` carga cada clave del secreto que sea un nombre de variable válido, como `envFrom`.
- `secretEnv: { VAR: secreto/clave }` define una variable. Tiene prioridad sobre un secreto completo.

Cuando empieza el paso, los valores se copian del espacio de nombres de la aplicación al secreto propio y de corta vida del paso. El pod nunca obtiene acceso al espacio de nombres de la aplicación, y la copia se elimina junto con el pod.

Los valores que aparecen en el registro se reemplazan con `***`. Es una red de seguridad, no una garantía: un valor impreso en partes, codificado o transformado no se detecta. No imprima secretos.

## Recursos y tiempo {#resources-and-time}

| Campo | Predeterminado | Qué significa |
|---|---|---|
| `size` | `medium` | Tamaños predefinidos `small`, `medium` o `large` (medium: 100m de CPU / 256Mi, hasta 1 CPU / 512Mi). |
| `resources` | | Sobrescribir valores sueltos, como en los servicios. |
| `timeout` | el `STEP_TIMEOUT` de la plataforma (45 min) | Segundos; solo puede ser menor que el de la plataforma. |

## A qué puede llegar una tarea {#what-a-task-can-reach}

Los pods de las tareas tienen las mismas [protecciones](../architecture/pipeline.md#guard-rails-on-build-pods) que las construcciones. Pueden llegar a **internet** (npm, Expo, GitHub, cualquier API pública), pero **no** al clúster, a otras aplicaciones, a las bases de datos ni a su red doméstica. Así que:

- **Funciona:** las construcciones de EAS (corren en los servidores de Expo), las llamadas a API públicas y a sus sitios públicos, publicar paquetes, las notificaciones.
- **Todavía no funciona:** las migraciones contra el propio Postgres de la aplicación, o llamar a un servicio que solo se alcanza dentro del clúster. Para eso hace falta una tarea *posterior al despliegue* que corra en el espacio de nombres de la aplicación, que está en la [hoja de ruta](../future/roadmap.md).

## Tareas previas al despliegue {#pre-deploy-tasks}

Una tarea con **`stage: pre-deploy`** se ejecuta después de construir las imágenes pero **antes del despliegue**. Es el lugar para las migraciones de la base de datos: el esquema cambia antes de que cualquier código nuevo atienda tráfico.

```yaml
tasks:
  - name: migrate
    stage: pre-deploy
    service: api                 # la imagen NUEVA de api, con el entorno de la api en ejecución
    command: python manage.py migrate --noinput
```

```mermaid
flowchart LR
    ci[pruebas + construcciones pasan] --> rec[se registra la versión n.º 12]
    rec --> pre{tareas previas al despliegue<br/>en el espacio de nombres de la aplicación}
    pre -- todas pasan --> roll[se despliega la n.º 12] --> post[tareas posteriores<br/>+ verificación]
    pre -- una falla --> stop[la n.º 12 no se despliega<br/>la aplicación conserva la n.º 11]
```

- **Dónde:** una tarea de Kubernetes (Job) en el espacio de nombres de la aplicación, igual que las tareas posteriores al despliegue. Con `service:`, ejecuta la imagen **nueva** del servicio con el entorno del Deployment **que está en ejecución** (su `DATABASE_URL`, sus secretos, sus `needs:`).
- **Cuando falla:** la versión se registra pero **no se despliega**. Aparece como *Sin desplegar* con el motivo, la ejecución falla y usted recibe un correo ("versión sin desplegar"). La aplicación sigue ejecutando su versión actual, así que no hay nada que deshacer. No se puede revertir a una versión bloqueada, porque su migración nunca salió bien.
- **La primera versión:** el entorno de la aplicación (espacio de nombres, base de datos, secretos) no existe antes de ella, así que las tareas previas se omiten con una nota y se ejecutan a partir de la segunda versión. Haga que las migraciones se puedan volver a ejecutar sin problema (casi todas las herramientas de migración lo permiten).
- **El orden:** `after:` se refiere a otras tareas previas al despliegue. `optional: true` solo reporta la falla, y la versión se despliega de todos modos.

## Tareas posteriores al despliegue {#post-deploy-tasks}

Una tarea con **`stage: post-deploy`** se ejecuta *después* de que la versión está en vivo, contra la versión nueva, como parte de la [verificación de versiones](reliability.md#verifying-each-release):

```yaml
tasks:
  - name: migrate
    stage: post-deploy
    service: api                 # la imagen y el entorno nuevos de api (DATABASE_URL de needs…)
    command: python manage.py migrate --noinput

  - name: smoke
    stage: post-deploy
    image: curlimages/curl:8.10.1
    command: curl -fsS http://web/api/health && curl -fsS http://web/api/products | grep -q items
    after: [migrate]             # las tareas posteriores solo se esperan entre sí

  - name: report
    stage: post-deploy
    image: curlimages/curl:8.10.1
    command: ./notify-slack.sh
    optional: true               # una falla se reporta, nunca se revierte
```

- **Dónde:** una tarea de Kubernetes (Job) en **el espacio de nombres de la aplicación**, así que llega a los servicios de la aplicación por su nombre (`http://web`) y a sus bases de datos. *No* corre en el espacio de nombres aislado de construcción.
- **Qué imagen:** `image:` ejecuta esa imagen. `service:` ejecuta **la imagen en vivo de ese servicio con su entorno**: variables, secretos, direcciones de `needs:` y archivos secretos, copiados del Deployment que el controlador acaba de aplicar. Es justo lo que necesita una migración. El volumen de datos del servicio no se monta, porque le pertenece al pod en ejecución.
- **Cuándo:** en cuanto la versión se despliega sana, junto con la ventana de verificación. Las tareas sin `after:` empiezan juntas; una tarea cuyo `after:` falló **se omite**.
- **Qué hace una falla:** una tarea obligatoria que falla (código de salida distinto de cero, o `timeout`, de 10 minutos de forma predeterminada) **no supera la verificación, y la versión se revierte** a la última correcta. El correo de la reversión nombra la tarea y sus últimas líneas. Una tarea `optional: true` que falla solo se reporta.
- **Qué más reciben:** `RENDIMIENTO_APP`, `RENDIMIENTO_RELEASE` y `GIT_SHA`, además de sus `env`, `secrets` y `secretEnv` (leídos directamente del espacio de nombres de la aplicación).
- **Dónde se ven:** bajo cada versión en la pestaña **Versiones**, con su estado, su duración, el motivo de la falla y un botón **Registro**. Las tareas se borran solas después de un día; el registro se queda con la versión (sus últimos 256 KiB).

!!! tip "Las migraciones van antes del despliegue"
    Una migración posterior al despliegue se ejecuta cuando los pods de la versión nueva ya están atendiendo. Use [`stage: pre-deploy`](#pre-deploy-tasks) para las migraciones, y deje las tareas posteriores para las pruebas rápidas y las comprobaciones de la versión en vivo. De cualquier forma, una reversión no deshace una migración, así que escriba migraciones con las que la versión anterior también pueda vivir: agregue antes de quitar, el patrón de "expandir y contraer".

Cuando la verificación está desactivada (`VERIFY_WINDOW=0` o `verify.disabled`), las tareas posteriores igual se ejecutan en cuanto el despliegue está sano, y sus resultados se registran, pero no se revierte nada.

### En seco, en las ramas {#dry-runs-on-branches}

Una tarea posterior al despliegue solo corre cuando una versión ya está en vivo, así que un error en ella (una prueba de humo que revisa la página equivocada) se descubre cuando regresa una versión. Una tarea puede pedir correr también **en seco**, desde una rama:

```yaml
tasks:
  - name: smoke
    stage: post-deploy
    image: curlimages/curl:8.17.0
    command: sh smoke.sh
    dryRun: true                 # también en seco, en las ramas
  - name: migrate
    stage: post-deploy
    service: api                 # nunca en seco: escribe en la base de datos
```

- **Cuándo:** en la ejecución de una rama que pasó, cuando la rama cambia **solo las pruebas**: la definición de las tareas posteriores o de `tests:` en `rendimiento.yaml`, o la imagen de `builds:` que las tiene (`build:<nombre>`, como `e2e/`), y nada de la aplicación (sus servicios, tareas programadas, otras imágenes ni el resto de `rendimiento.yaml`; la documentación no cuenta). Al menos una tarea con `dryRun: true` debe estar entre lo que cambió; entonces corren todas las que tienen `dryRun: true`, y también las pruebas de la aplicación si lo tienen ([las pruebas de la propia aplicación](reliability.md#the-apps-own-tests)). `after:` se respeta entre ellas; una que nombra una tarea que no corre en seco no la espera.
- **Contra qué:** la versión **ya publicada**, en el espacio de nombres de la aplicación, como una tarea de Kubernetes (Job) igual a las de la versión (llamada `seco-…`), con la versión de la tarea que trae la rama y la imagen de su construcción hecha en la rama. Nada de la versión cambia.
- **Qué hace una falla:** solo avisa. La ejecución igual pasó, y su página dice **Pasó, con un aviso**, con las pruebas en una sección punteada propia (*En seco, contra la versión publicada #N*) y el registro de cada una. rendimiento no integra la rama por sí solo, y su comprobación en GitHub termina en `action_required` en vez de éxito, así que la integración automática de Renovate también espera, como con [las rutas que ningún paso prueba](builds.md#what-no-step-tests). Una persona sí puede integrarla: en una aplicación que integra por sí sola, **Integrar de todos modos** en la página de la ejecución la integra, pone la comprobación en verde y deja una nota en la Ruta; en las demás, intégrela en GitHub.
- **Nunca con `service:`:** una tarea así corre en el entorno del servicio, base de datos incluida, así que escribiría en producción desde una rama. Se rechaza `dryRun: true` junto con `service:`, y también `dryRun:` en una tarea de compilación o previa al despliegue. Aun sin `service:`, una tarea posterior puede escribir (un mensaje a Slack): pida `dryRun` solo para las que solo leen.
- **Si aún no hay nada publicado:** la ejecución dice que las pruebas correrán en seco cuando haya una versión.
- **Una rama que también cambia la aplicación** (una actualización de dependencias) no corre nada en seco contra producción. Con [vistas previas](../future/previews.md), sus pruebas corren en cambio contra **una copia de la rama** (abajo); sin ellas, la ejecución lo dice, con un enlace para encenderlas.
- **Una rama que no toca** ni la aplicación ni sus pruebas (solo el libro, por ejemplo) no corre nada en seco.

#### Contra una copia de la rama {#dry-runs-against-a-copy}

Cuando la rama cambia la aplicación y la aplicación tiene `previews:`, sus pasos pasaron y las pruebas con `dryRun: true` corren contra la propia rama, en vivo:

- **La copia de su solicitud de incorporación**, cuando la rama tiene una: rendimiento espera a que la copia corra este commit (lo que puede tardar el despliegue de una versión, 10 minutos si no se cambia), y luego corre las pruebas contra ella, en su espacio de nombres, como tareas `seco-…`. Las pruebas llegan a la dirección de la copia (`BASE_URL`), y el comentario de la solicitud dice cómo les fue. La página de la ejecución enlaza a la copia mientras vive.
- **Una copia corta**, cuando la rama aún no tiene solicitud: se hace solo para las pruebas, con las mismas reglas que la de una solicitud (una cuarta parte del CPU y la memoria, una base de datos propia como diga `previews.data`, nunca los datos de producción), en `seco-<ejecución>` en vez de `pr-<número>` (`tienda.example.com` → `tienda-seco-1802.example.com`), y se borra cuando terminan las pruebas. Cuenta para `previews.max`; si la aplicación ya tiene esas copias, no se hace la copia corta (nunca se borra la copia de una solicitud para hacerle lugar) y la ejecución dice por qué.
- **Solo avisa**, como contra la versión publicada: una prueba que falla, o una copia que nunca llega a correr el commit (su despliegue falló o tardó demasiado), da **Pasó, con un aviso**, `action_required` y ninguna integración automática. Si un envío más reciente reemplaza la copia antes, solo queda una nota: la ejecución de ese envío la prueba.

Cada prueba puede decir contra qué corre con `dryRunOn`:

| `dryRunOn` | Corre en seco contra |
|---|---|
| (ninguno) | la versión publicada si la rama cambia solo las pruebas; una copia de la rama si cambia la aplicación |
| `published` | solo la versión publicada (así que no en una rama que cambia la aplicación) |
| `preview` | solo una copia de la rama, también si solo cambiaron las pruebas; necesita `previews:` |
| `both` | la versión publicada si solo cambiaron las pruebas, y siempre una copia de la rama; necesita `previews:` |

```yaml
tasks:
  - name: smoke
    stage: post-deploy
    image: curlimages/curl:8.17.0
    command: sh smoke.sh
    dryRun: true
    dryRunOn: both               # la versión en vivo, y la copia de la rama
tests:
  build: e2e
  dryRun: true
  dryRunOn: preview              # solo contra una copia de la rama
previews:
  data: empty
```

Se rechaza `dryRunOn` sin `dryRun: true`, y también `preview` o `both` en una aplicación sin `previews:`. La página de la ejecución muestra cada destino en una sección punteada propia: *En seco, contra la versión publicada #N*, *contra la copia de la solicitud #N* o *contra una copia corta de esta rama*.

## Tareas solo de las copias {#preview-tasks}

Una tarea con **`stage: preview`** corre solo en las [copias vivas](../future/previews.md#sample-data) de la aplicación, para cargar sus datos de ejemplo: `previews.seed` la nombra. Nunca corre como paso de integración continua ni en una versión. Lleva `service:` o `image:`, como una tarea previa al despliegue.

## Recetas {#recipes}

**Construcción de Expo / EAS en cada cambio de la aplicación móvil:**

1. Cree un token de acceso en expo.dev (Account settings → Access tokens).
2. Agregue la tarea de arriba a `rendimiento.yaml` e intégrela.
3. En **Configuración → Secretos** de la aplicación, defina el secreto `expo` con la clave `token`.

`--no-wait` le entrega la construcción a Expo y termina el paso de inmediato. Sígala en expo.dev. Quite `--no-wait` para esperar el resultado, y suba `timeout` si hace falta.

**Prueba rápida después de cada construcción de despliegue:**

```yaml
tasks:
  - name: smoke
    image: curlimages/curl:8.10.1
    command: curl -fsS --retry 5 --retry-delay 3 https://shop.example.com/api/health
    after: [api]
    optional: true
```

Esto comprueba la versión *desplegada en ese momento*: las tareas corren antes de la versión de su propia ejecución. Para comprobar la versión nueva cuando ya está en vivo hacen falta las tareas posteriores al despliegue.

## Referencia {#reference}

La tabla de campos está en la [referencia de `rendimiento.yaml`](spec.md#tasks). El código es `spec.Task` (campos, valores predeterminados, validación), `pipeline.Plan` (pasos y dependencias de `after:`), `KubeExecutor.taskSecrets` y `maskSecrets` (`internal/pipeline/task.go`), y `skippedTasks` en `internal/platform/platform.go` (cuándo se omiten las tareas).
