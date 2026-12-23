# Referencia de `rendimiento.yaml`

`rendimiento.yaml`, en la raíz del repositorio de una aplicación, es el único archivo que rendimiento necesita. El asistente escribe una primera versión; después es código como cualquier otro: edítelo en una solicitud de incorporación, y el cambio se despliega al integrarlo. Se analiza de forma **estricta** (un campo desconocido o mal escrito es un error), se completan los valores predeterminados y cada problema se reporta de una vez con su ruta (`services[1].port …`). El tipo en Go es `spec.Spec`, en [`internal/spec/spec.go`](https://github.com/rendimiento-ai/rendimiento/blob/main/internal/spec/spec.go).

## Un ejemplo completo {#a-complete-example}

```yaml
# Todo es opcional excepto services[].name.
postgres: { version: "17", size: 10Gi }       # ajustes para needs: [postgres]
redis: { maxMemory: 128mb }                   # ajustes para needs: [redis]

services:
  - name: web                                 # una etiqueta DNS: minúsculas, dígitos, guiones
    path: web                                 # carpeta que se construye (predeterminado ".")
    port: 3000                                # el puerto en el que escucha la aplicación (predeterminado 8080)
    domain: shop.example.com                # dirección HTTPS pública (DNS + certificado)
    aliases: [www.shop.example.com]         # más hosts, el mismo certificado
    size: medium                              # small | medium | large
    replicas: 2                               # más de 1 = despliegues sin interrupciones
    health: { path: /api/health }             # disponibilidad + vida
    env: { NODE_ENV: production }
    secrets: [shop-web]                       # secretos completos como variables de entorno
    needs: [redis, { service: api }]          # se inyectan REDIS_URL y API_URL
    test: { image: "node:20", command: "npm ci && npm test" }

  - name: api
    path: api
    port: 8000
    routes: [shop.example.com/api]          # una ruta en el host de web
    needs: [postgres]                         # se inyectan DATABASE_URL + PG*
    secretEnv: { STRIPE_KEY: shop-api/stripe } # una variable tomada de la clave de un secreto
    resources: { memory: 512Mi, memoryLimit: 1Gi }
    build: { builder: railpack, start: "uvicorn main:app --host 0.0.0.0 --port 8000" }

  - name: models
    image: dustynv/ollama:r36.4.0             # una imagen lista para usar: no se construye nada
    port: 11434
    gpu: 1
    volume: { size: 20Gi, mount: /root/.ollama }
    lan: { ip: 192.168.1.50 }                 # también se alcanza en la red doméstica
    catalog:
      title: Ollama
      env: OLLAMA_HOST

jobs:
  - name: nightly-report
    schedule: "0 6 * * *"
    timeZone: America/New_York
    service: api                              # se ejecuta con la imagen de api
    command: [python, report.py]

tasks:
  - name: mobile                              # un comando que se ejecuta como paso de integración continua
    image: node:20-bookworm
    path: mobile                              # solo se ejecuta cuando cambia mobile/
    command: npx --yes eas-cli build --platform all --non-interactive --no-wait
    secretEnv: { EXPO_TOKEN: expo/token }

fixes:
  - name: candado-web                         # regenera web/package-lock.json
    recipe: npm                               # cuando ya no coincide con package.json
    path: web
```

## Nivel superior {#top-level}

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `services` | lista | **obligatorio** | Los servicios de la aplicación (al menos uno). |
| `jobs` | lista | ninguno | Tareas programadas (CronJobs). |
| `builds` | lista | ninguna | Imágenes que se construyen y prueban pero no se despliegan ([Imágenes](#builds)). |
| `tasks` | lista | ninguno | Comandos que se ejecutan como pasos de integración continua ([Tareas](tasks.md)). |
| `fixes` | lista | ninguno | Comandos que regeneran archivos, como un archivo de bloqueo, cuando ya no coinciden: una receta o un comando propio de la aplicación ([Arreglos](#fixes), [Arreglos declarados](fixes.md)). |
| `verify` | objeto | activa, 5 min, con reversión | Cómo se verifica cada versión después de publicarse: `window` (segundos, 60–3600), `rollback` (`false` solo reporta), `disabled` ([Confiabilidad](reliability.md#verifying-each-release)). |
| `sharedNamespace` | booleano | `false` | El espacio de nombres de la aplicación pertenece a otra cosa (por ejemplo, ArgoCD): debe existir, y rendimiento nunca lo crea, lo etiqueta, se adueña de él ni lo elimina. |
| `postgres` | objeto | vea [necesidades](#postgres-and-redis) | Ajustes para `needs: [postgres]`. |
| `redis` | objeto | vea [necesidades](#postgres-and-redis) | Ajustes para `needs: [redis]`. |
| `observe` | booleano | `false` | Envía trazas de cada servicio, para ver la latencia en el mapa del [universo](universe.md#latency-on-every-line). Los servicios en Java, Node y Python reciben el agente de OpenTelemetry sin cambiar su código. No hace nada mientras la plataforma no tenga `TELEMETRY_ENDPOINT`. |
| `previews` | objeto | apagado | Una copia en vivo por cada solicitud de incorporación, en `pr-<número>.<dominio>` (`tienda.com` → `pr-7.tienda.com`; un subdominio se queda a un nivel de su zona: `tienda.example.com` → `tienda-pr-7.example.com`, que el certificado comodín de un proxy cubre) ([entornos de vista previa](../future/previews.md), en construcción): `data` (`empty`, o `seed` con `seed`, el nombre de una tarea con `stage: preview` que [carga datos de ejemplo](../future/previews.md#sample-data); nunca se ofrece copiar los datos de producción), `keep` (días sin un envío antes de borrarla, 1–30, 7 si no se pone), `max` (copias a la vez, 1–5, 3 si no se pone), `speed` (hasta 5 rutas, como `[/, /api/precios]`, cuyo tiempo se [mide en cada copia](../future/previews.md#speed); solo informa, y sin él no se mide nada), `usability` (hasta 5 páginas, que se [abren en cada copia](../future/previews.md#usability) con el navegador de `tests` para decir qué hay nuevo y difícil de usar; solo informa, y necesita `tests`). En un clúster la copia necesita un servicio con `domain`; en una computadora responde en `http://<app>-pr-<número>.localhost`. Cada copia corre cada servicio una vez, pide la cuarta parte de su CPU y memoria, y no tiene tareas programadas, puertos en la red local ni verificación. Una actualización de dependencias (la solicitud de Renovate o de Dependabot: una rama `renovate/` o `dependabot/`, o la etiqueta `dependencies`) no lleva copia. |
| `environments` | lista | ninguno | Los ambientes en que corre cada versión antes de producción, en orden, producción al final: un nombre (`pruebas`) o un bloque con `name`, `domain`, `replicas` (0–10), `size` y `server` (un [servidor propio](servidores.md) donde corre, por SSH). Un envío se despliega en el primero; una persona promueve la misma versión al siguiente. Hasta tres antes de producción ([ambientes y promoción](ambientes.md)). |
| `tests` | objeto | ninguno | Las pruebas de navegador de la propia aplicación, que corren contra cada versión ya en vivo y se juzgan una por una: `build` (obligatorio, una imagen de `builds:` que las tiene), `command`, `url`, `env`, `secretEnv`, `blockingAfter` (1–50, 5 si no se pone), `timeout`, `size` y `resources` (como en una tarea; sin tamaño, los de un navegador: 250m / 256Mi, sin límite de CPU, límite 2Gi), `dryRun` (también en seco en las ramas que cambian solo las pruebas, o contra una copia de una rama que cambia la aplicación, [en seco, en las ramas](tasks.md#dry-runs-on-branches)) y `dryRunOn` (`published`, `preview` o `both`, [contra una copia](tasks.md#dry-runs-against-a-copy)) ([las pruebas de la propia aplicación](reliability.md#the-apps-own-tests)). |
| `barrio` | texto | se agrupa por lo que llama | El barrio en el que se dibuja la aplicación en el mapa del [universo](universe.md#barrios): un equipo o un dominio (`Pagos`, `Clientes`). Letras, dígitos, espacios y guiones, hasta 40. |

## Servicios {#services}

### Identidad y origen {#identity-and-source}

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `name` | texto | **obligatorio** | Etiqueta DNS; única en la aplicación. También es el nombre del Deployment y del Service. |
| `path` | texto | `.` | Carpeta del repositorio que se construye, relativa a la raíz. |
| `image` | texto | ninguna | Ejecutar esta imagen lista para usar en lugar de construir (por ejemplo `postgres:15-alpine`). Sin pasos de construcción ni de pruebas. |
| `watch` | lista de rutas | ninguna | Otras carpetas cuyos cambios también deben reconstruir este servicio (código compartido). |
| `language` | texto | detectado | Se muestra en la interfaz; con `observe`, elige el agente (`java`, `node`, `python`). |
| `observe` | booleano | el `observe` de la aplicación | Activa o apaga las trazas solo de este servicio. |

### Construcción y pruebas {#build-and-test}

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `build.builder` | `dockerfile` \| `railpack` | automático | Automático: el Dockerfile si la carpeta tiene uno, si no, Railpack. |
| `build.dockerfile` | texto | `Dockerfile` | Ruta del Dockerfile, relativa a `path`. |
| `build.args` | mapa | ninguno | Argumentos de construcción (los `ARG` del Dockerfile), o entorno de construcción para Railpack. `GIT_SHA` siempre se pasa a los Dockerfiles. |
| `build.start` | texto | detectado | Solo Railpack: el comando de inicio. |
| `build.from` | `push` \| `review` \| `ready` \| `main` | `push` | El peldaño desde el que corre la construcción ([Peldaños](peldanos.md)). |
| `test.image` | texto | — | Imagen en la que corren las pruebas. |
| `test.command` | texto | — | Comando de la terminal, ejecutado en la carpeta del servicio; un código de salida distinto de cero hace fallar la ejecución y omite la construcción. |
| `test.size`, `test.resources` | como en el servicio | 250m / 256Mi, límite 2Gi | Las solicitudes y los límites del pod de pruebas. |
| `test.timeout` | segundos | `STEP_TIMEOUT` | Solo más corto que el límite de la plataforma. |
| `test.env` | mapa | ninguno | Variables de entorno para las pruebas. |
| `test.postgres` | booleano | `false` | Un PostgreSQL desechable junto a las pruebas, en `DATABASE_URL` ([Pruebas](builds.md#tests)). |
| `test.cache` | booleano | `false` | Conservar `/cache` entre ejecuciones; Go, npm y pip lo usan ([Pruebas](builds.md#tests)). |
| `test.from` | `push` \| `review` \| `ready` \| `main` | `push` | El peldaño desde el que corren las pruebas ([Peldaños](peldanos.md)). |
| `test.mode` | `always` \| `changes` \| `manual` | como hasta hoy | `always`: en cada ejecución de su peldaño y los de arriba, aunque ya hayan pasado con estos archivos. `changes`: solo cuando el envío cambia el `path` o `watch:` del servicio. `manual`: nunca solo, solo cuando alguien lo pide en una rama ([Peldaños](peldanos.md#mode)). |

### Ejecución {#running}

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `port` | entero | `8080` | El puerto en el que escucha la aplicación. `PORT` se define con él. |
| `replicas` | entero 0–10 | `1` | Pods. Más de uno da despliegues sin interrupciones. |
| `size` | `small` \| `medium` \| `large` | `small` | Tamaño predefinido de recursos (abajo). |
| `resources` | objeto | ninguno | Sobrescribir cualquiera de `cpu`, `memory` (solicitudes), `cpuLimit`, `memoryLimit`; un límite puede ser `none`. Una solicitud mayor que su límite (el del tamaño o el suyo) se rechaza al leer el archivo, porque Kubernetes rechazaría el pod: suba también el límite o póngalo en `none`. |
| `health.path` | texto | ninguna | Comprobación HTTP GET de disponibilidad y de vida. La de vida empieza cuando la comprobación pasa por primera vez (hasta 5 minutos después de arrancar), así un arranque lento no se reinicia. |
| `health.tcp` | booleano | `false` | Comprobar que el puerto acepta conexiones (bases de datos, servicios que no son HTTP). |
| `health.timeout` | entero 1–60 | 1 | Segundos por comprobación. |
| `command`, `args` | listas | los de la imagen | Sobrescribir el punto de entrada y los argumentos. |
| `gpu` | entero 0–8 | `0` | GPU que se piden (una sola réplica). El perfil de GPU del clúster agrega la clase de ejecución, los controladores y la memoria compartida. |

Sin `health`, se usa una comprobación TCP de disponibilidad en el puerto, así el tráfico solo llega a un pod cuando ya escucha.

| Tamaño | CPU solicitada | Memoria solicitada | Límite de CPU | Límite de memoria |
|---|---|---|---|---|
| `small` | 50m | 64Mi | 500m | 256Mi |
| `medium` | 100m | 256Mi | 1 | 512Mi |
| `large` | 250m | 512Mi | 2 | 1Gi |

### Configuración y secretos {#configuration-and-secrets}

| Campo | Tipo | Qué significa |
|---|---|---|
| `env` | mapa | Variables de entorno simples. |
| `secrets` | lista de nombres | Cargar Secrets completos como variables de entorno (`envFrom`). Los secretos que falten no bloquean al pod. Los valores se definen en la página **Configuración** de la aplicación o vienen de un secreto sellado. |
| `secretEnv` | mapa `VAR: secreto/clave` | Una variable tomada de una clave de un Secret. |
| `secretFiles` | lista de `{secret, mount}` | Montar un Secret como archivos de solo lectura. |
| `configFiles` | lista de `{configMap, mount}` | Montar un ConfigMap existente como archivos de solo lectura. |

### Almacenamiento {#storage}

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `volume.size` | cantidad | — | Un volumen nuevo de Longhorn (`<servicio>-data`) de este tamaño. |
| `volume.mount` | ruta | **obligatorio** | Dónde montarlo. |
| `volume.existingClaim` | nombre | ninguno | Montar en su lugar un PersistentVolumeClaim existente (conserva sus datos; se usa al migrar). |
| `volume.fsGroup` | entero | 1001 en imágenes construidas, ninguno en las listas para usar | Grupo que puede escribir en el volumen; `-1` lo desactiva. |

Un servicio con volumen usa la estrategia **Recreate** (un volumen se conecta a un solo pod a la vez), así que sus actualizaciones tienen un hueco breve. Los volúmenes **nunca se eliminan** al quitarlos del archivo.

### Exposición {#exposure}

| Campo | Tipo | Qué significa |
|---|---|---|
| `domain` | nombre de host | Dirección HTTPS pública: una entrada, un certificado y un registro DNS. |
| `aliases` | nombres de host | Más hosts con el mismo certificado (requiere `domain`). |
| `routes` | lista de `host/ruta` | Mandar a este servicio una ruta en un host que pertenece a otro servicio de esta aplicación, por ejemplo `shop.example.com/api`. |
| `tlsSecret` | nombre | Nombre del secreto del certificado (predeterminado `<nombre>-tls`); conserve uno existente al migrar. |
| `ingress.name` | nombre | Conservar el nombre de un Ingress existente al migrar. |
| `ingress.annotations` | mapa | Ajustes adicionales `nginx.ingress.kubernetes.io/*` (límites de peticiones, tamaño del cuerpo, CORS…). Se rechazan los fragmentos de código. |
| `ingress.tlsSecrets` | mapa `host: secreto` | Poner algunos hosts en su propio certificado. |
| `streaming` | booleano | Respuestas sin búfer y de larga duración (eventos enviados por el servidor, respuestas de inteligencia artificial en tiempo real, websockets). |
| <a id="lan"></a>`lan.ip` | IPv4 privada | Exponer también en la red doméstica a través de MetalLB, en esta dirección (de su grupo; vacía deja que él la elija). |
| `lan.port` | entero | Puerto en esa dirección (predeterminado 80). La página de la aplicación y el panel ligan a la dirección en cuanto MetalLB la asigna. |

### Necesidades {#needs}

`needs` enumera aquello de lo que depende el servicio. Vea [Necesidades y catálogo de servicios](needs.md).

| Forma | Provee | Se inyecta |
|---|---|---|
| `postgres` | el Postgres de la aplicación | `DATABASE_URL`, `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE` |
| `redis` | la caché Redis de la aplicación | `REDIS_URL` |
| `{service: espacio/nombre}` o `{service: nombre}` | la dirección de otro servicio | `<NOMBRE>_URL` |
| cualquiera de las anteriores con `env: VAR` (`{postgres: {env: DB_URL}}`) | lo mismo | en `VAR` |

Las variables que usted define en `env` o en `secretEnv` siempre tienen prioridad.

### Catálogo {#catalog}

Cómo se describe el servicio en la página Servicios, para las demás aplicaciones:

| Campo | Qué significa |
|---|---|
| `catalog.title`, `catalog.description` | Se muestran en lugar del nombre. |
| `catalog.category` | `database`, `messaging`, `ai`, `storage`, `monitoring`, `web`, `devtools` o `platform` (si no, se deduce). |
| `catalog.env` | La variable en la que quienes lo llaman suelen poner la dirección (por ejemplo `OLLAMA_HOST`). |
| `catalog.path` | Se agrega a la dirección en el valor sugerido (por ejemplo `/analyze`). |
| `catalog.docs` | Liga a la documentación de la API. |
| `catalog.endpoints` | Líneas cortas como `POST /analyze: classify a message`. |

## Postgres y Redis {#postgres-and-redis}

| Campo | Predeterminado | Qué significa |
|---|---|---|
| `postgres.version` | `17` | Versión mayor de `postgres:<v>-alpine`. |
| `postgres.size` | `5Gi` | Tamaño del volumen. |
| `postgres.resources` | 100m / 256Mi, límite 512Mi | Sobrescrituras. |
| `redis.version` | `7` | Versión de `redis:<v>-alpine`. |
| `redis.maxMemory` | `64mb` | Tamaño de la caché; se desalojan las claves menos usadas recientemente. |
| `redis.resources` | 50m / 64Mi, límite 256Mi | Sobrescrituras. |

## Tareas programadas {#jobs}

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `name` | texto ≤ 52 | **obligatorio** | Único entre tareas programadas y servicios. |
| `schedule` | cron | **obligatorio** | Cron estándar de 5 campos o del estilo `@daily`. |
| `timeZone` | nombre IANA | hora del clúster (UTC) | Por ejemplo `America/New_York`. |
| `service` / `path` / `image` | exactamente uno | — | Usar la imagen publicada de un servicio, construir esta carpeta o ejecutar una imagen lista para usar. |
| `watch`, `build` | como en los servicios | | Para las tareas programadas con `path`; también `build.from`. |
| `command`, `args` | listas | | Qué ejecutar. |
| `size`, `resources` | como en los servicios | `small` | |
| `timeout` | segundos | ninguno | Detener una ejecución pasado este tiempo. |
| `env`, `secretEnv`, `secrets` | como en los servicios | | |

## Imágenes (builds) {#builds}

Imágenes que se construyen en cada ejecución como las de un servicio, pero no se despliegan; sus resúmenes (digests) se guardan con cada versión ([Imágenes que no son servicios](builds.md#images-that-are-not-services)).

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `name` | texto ≤ 40 | **obligatorio** | Único entre servicios, tareas programadas, imágenes y tareas. Los pasos son `<nombre>:test` y `<nombre>:build`; la imagen es `<registro>/<aplicación>-<nombre>`. |
| `path`, `watch` | como en los servicios | `.` | Qué se construye y qué cuenta como cambio. |
| `build` | como en los servicios | `Dockerfile` | |
| `test` | como en los servicios | ninguna | Corre junto a la construcción; la imagen solo se publica si pasa. |

## Tareas {#tasks}

Comandos que se ejecutan como pasos de integración continua; vea [Tareas](tasks.md) para saber cuándo corren y cómo funcionan los secretos.

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `name` | texto ≤ 40 | **obligatorio** | Único entre servicios, tareas programadas, imágenes y tareas. El paso es `<nombre>:task`. |
| `stage` | `build` \| `pre-deploy` \| `post-deploy` \| `preview` | `build` | `build`: un paso de integración continua. `pre-deploy`: después de la construcción, antes del despliegue; una falla detiene la versión ([previas al despliegue](tasks.md#pre-deploy-tasks)). `post-deploy`: contra la versión en vivo, como parte de la verificación; una falla la revierte ([posteriores al despliegue](tasks.md#post-deploy-tasks)). `preview`: solo en las copias de la aplicación, para cargar sus [datos de ejemplo](../future/previews.md#sample-data); `previews.seed` la nombra. |
| `service` | nombre de servicio | — | Previas y posteriores al despliegue: ejecutar con la imagen nueva de este servicio y su entorno (en lugar de `image`). |
| `image` | imagen | **obligatorio** (build) | En qué corre el comando. Las tareas posteriores al despliegue indican `image` o `service`. |
| `command` | texto | **obligatorio** | Se ejecuta con `sh -c`. |
| `path` | texto | `.` | Carpeta de trabajo, relativa a la raíz del repositorio; también lo que cuenta como cambio. |
| `watch` | lista de rutas | ninguna | Más rutas cuyos cambios ejecutan la tarea. |
| `after` | lista | ninguna | Servicios e imágenes (su construcción) y tareas a los que hay que esperar. |
| `when` | `deploy` \| `always` | `deploy` | `deploy`: solo los envíos a la rama principal. `always`: cada ejecución, incluidas las ramas y las solicitudes de incorporación. (No `on:`, que YAML lee como `true`.) |
| `from` | `push` \| `review` \| `ready` \| `main` | según `when` | Tareas de compilación: el peldaño desde el que corre la tarea ([Peldaños](peldanos.md)). `when: deploy` es `from: main` y `when: always` es `from: push`; con `from:`, no ponga `when:`. |
| `mode` | `always` \| `changes` \| `manual` | como hasta hoy | Tareas de compilación: como `test.mode`. |
| `optional` | booleano | `false` | Una falla no hace fallar la ejecución. |
| `size`, `resources` | como en los servicios | `medium` | |
| `timeout` | segundos | `STEP_TIMEOUT` | Solo puede ser menor que el límite de la plataforma. |
| `env`, `secrets`, `secretEnv` | como en los servicios | | Los secretos se leen del espacio de nombres de la aplicación cuando empieza el paso. |
| `postgres`, `cache` | booleano | `false` | Solo en tareas de compilación, como en las pruebas: un Postgres desechable junto a la tarea (`DATABASE_URL`) y un `/cache` que se conserva entre ejecuciones. Para una tarea que maneja la aplicación con su base de datos, como una prueba en el navegador. |
| `dryRun` | booleano | `false` | Solo en tareas posteriores al despliegue sin `service:`: también correr en seco, contra la versión publicada, en una rama que cambia solo las pruebas; una falla solo avisa ([en seco, en las ramas](tasks.md#dry-runs-on-branches)). |
| `dryRunOn` | texto | según la rama | Con `dryRun: true`: contra qué corre la tarea en seco, `published`, `preview` (una copia de la rama; necesita `previews:`) o `both`. Sin él: la versión publicada si la rama cambia solo las pruebas, una copia de la rama si cambia la aplicación ([contra una copia](tasks.md#dry-runs-against-a-copy)). |

## Arreglos {#fixes}

Comandos que regeneran archivos del repositorio cuando ya no coinciden (un archivo de bloqueo, `go.sum`): el agente de código los corre con `run_fix`, una persona desde la página de una ejecución que falló, y las ramas de Renovate los reciben por sí solas. Vea [Arreglos declarados](fixes.md) para saber cómo corren y qué pueden tocar. **Siempre se leen de la rama principal**: una rama no puede agregarse un comando y hacer que corra.

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `name` | texto ≤ 40 | **obligatorio** | Único entre servicios, tareas programadas, imágenes, tareas y arreglos. |
| `path` | texto | `.` | La carpeta donde corre, relativa a la raíz del repositorio. El arreglo de un paso que falló es aquel cuya carpeta contiene la del paso (la más cercana). |
| `recipe` | `npm` \| `pnpm` \| `yarn` \| `go` \| `uv` \| `poetry` \| `pip-tools` | — | Un arreglo conocido: trae su comando, su imagen y los archivos que puede escribir ([recetas](fixes.md#recipes)). |
| `image` | imagen | — | En lugar de una receta: dónde corre el comando. |
| `command` | texto | — | En lugar de una receta: se ejecuta con `sh -c` en `path`. |
| `writes` | lista de patrones | — | En lugar de una receta, **obligatorio** con un comando: los archivos que puede escribir, relativos a `path` (`*` se queda en una carpeta, `**` cruza carpetas). Lo demás que cambie se deja fuera. |
| `timeout` | segundos | `300` | Hasta 3600, y nunca más que el límite de los pasos de la plataforma. |

Dé `recipe`, o bien `image`, `command` y `writes`.

## Políticas {#policies}

Qué sale solo y qué espera a personas ([Políticas](builds.md#policies)). Se leen de la rama principal; decide la primera política cuyo `when` coincide; si ninguna, el sí de una persona. Como máximo 20.

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `name` | texto ≤ 40 | **obligatorio** | Único entre las políticas; lo muestran la ejecución y la versión. |
| `when.author` | `person` \| `agent` \| `renovate` | cualquiera | Quién hizo el cambio: la rama de una actualización de dependencias, la de un encargo (`encargo-<n>-…`) o cualquier otra persona. |
| `when.files` | lista de patrones | cualquiera | Con `release: auto`, coincide cuando **todos** los archivos cambiados coinciden con alguno (el cambio no sale de ellos); con `people`, cuando **alguno** coincide. `**` cruza carpetas, un patrón sin `/` es un nombre de archivo a cualquier profundidad, uno que termina en `/` una carpeta entera. |
| `when.update` | `patch` \| `minor` \| `major` | cualquiera | Para actualizaciones de dependencias: como mucho este salto (antes de 1.0.0, un salto menor cuenta como mayor). |
| `when.copy` | `verified` | — | La copia breve de la rama se levantó y pasó sus revisiones. |
| `when.maxFiles` | número | — | Como mucho tantos archivos cambiados. |
| `release` | `auto` | — | Se integra sola cuando pasa su ejecución. |
| `people` | 1–3 | — | El sí de cuántas personas distintas espera, sin contar a quien hizo el cambio. |

Dé `release: auto` o bien `people`. Una política sin `when` coincide con todo, así que va al final.

## IA {#ai}

Lo que la IA puede ver de la aplicación ([Aplicaciones cuyos datos no salen](ai.md#apps-whose-data-does-not-leave)). Se lee de la rama principal.

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `ai.soloLocal` | booleano | `false` | Los datos de la aplicación no salen: solo los agentes con modelo local leen su código, sus ejecuciones y sus registros. La Configuración de la aplicación también puede decirlo; basta con uno, y este no se deshace desde Configuración. |

```yaml
ai:
  soloLocal: true
```

## Seguridad {#security}

Toda aplicación con dirección recibe, sin pedirlo, encabezados de seguridad en cada respuesta y un límite de peticiones por IP de quien la visita ([Encabezados de seguridad de las aplicaciones](../architecture/security.md#security-headers-of-the-apps)). `security` cambia o quita cada uno; cada cambio dice por qué y queda escrito en el repositorio, como una retención.

| Campo | Tipo | Predeterminado | Qué significa |
|---|---|---|---|
| `security.headers.<nombre>` | `{value, why}` o `{remove: true, why}` | — | El valor propio de la aplicación para un encabezado que pone la plataforma, o quitado: la plataforma no lo pone. Solo `Strict-Transport-Security`, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy` y `Content-Security-Policy`. |
| `security.rateLimit` | `{rps, why}` o `{remove: true, why}` | 50 por segundo | Peticiones por segundo desde una IP, con ráfagas de hasta cinco veces más. La anotación propia de un servicio en `ingress.annotations`, `nginx.ingress.kubernetes.io/limit-rps`, sigue ganando. |

```yaml
security:
  headers:
    X-Frame-Options: { value: DENY, why: "nadie la muestra dentro de otra página" }
    Content-Security-Policy: { remove: true, why: "manda su propia CSP completa" }
  rateLimit: { rps: 200, why: "una API con muchos clientes detrás de una IP" }
```

En el clúster, el ingress reemplaza un encabezado que la aplicación manda por su cuenta: para conservar el suyo, la aplicación lo escribe aquí (un valor, o quitado). En una computadora, el proxy de rendimiento conserva lo que manda la aplicación y solo agrega lo que falta, salvo que aquí se escriba un valor.
