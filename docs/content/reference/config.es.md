# Ajustes

rendimiento se configura solo con **variables de entorno**, que se leen una vez al arrancar en `cmd/rendimiento/main.go`. En un clúster vienen del ConfigMap `rendimiento` y de unos cuantos Secrets (`deploy/rendimiento.yaml` trae valores de ejemplo; guarde los valores de un clúster real en una capa privada, vea [Cómo se despliega la plataforma](../environment/deploy.md#your-own-settings)). Para cambiar un ajuste, edite el ConfigMap y corra `kubectl -n rendimiento-system rollout restart deploy` (todos los servicios). [En una computadora](#on-one-computer) vienen, en cambio, de un archivo de su servicio.

## En una computadora {#on-one-computer}

[Instalado en una computadora](../environment/deploy.md#on-one-computer) (`MODE=local`), el servicio de rendimiento lee sus ajustes de un archivo al arrancar, un `NOMBRE=valor` por línea (las líneas que empiezan con `#` son notas):

| Dónde | El archivo | Después de un cambio |
|---|---|---|
| Linux, con el instalador | `~/.config/rendimiento/env` (en `DATA_DIR`) | `systemctl --user restart rendimiento` |
| Windows, dentro de su distribución de WSL | `/etc/rendimiento/env` (`wsl -d rendimiento`) | `wsl -d rendimiento -- systemctl restart rendimiento` |

El instalador hace el archivo de Linux la primera vez, con un encabezado que dice esto, que solo usted puede leer, y nunca lo vuelve a escribir: la unidad del servicio (`~/.config/systemd/user/rendimiento.service`) se escribe de nuevo en cada instalación y actualización, así que cambie los ajustes en el archivo, no ahí. Un valor del archivo gana sobre los de la unidad (`MODE`, `PATH`, y `ALLOWED_USERS` cuando al instalador se le dijeron por adelantado los primeros administradores): systemd aplica `EnvironmentFile=` encima de `Environment=`. Al desinstalar aparece con el resto de sus datos y solo se borra si usted lo dice. Una instalación hecha antes de que existiera el archivo lo recibe la próxima vez que corra el instalador. En Windows, la aplicación no escribe nada ahí: el archivo es suyo (la página de configuración hace al primer administrador). La página **Entorno** muestra qué archivo lee esta computadora y el comando que la reinicia.

Arrancado a mano o en un contenedor, rendimiento no lee ningún archivo: sus ajustes son el entorno con el que arrancó (las variables antes del comando, o `docker run -e NOMBRE=valor` y `--env-file`), y cambian al arrancarlo de nuevo con otras. En cualquier caso, `AI_LOCAL_URL` y `AI_LOCAL_MODEL` solo son el punto de partida del modelo local de la página IA ([IA](#ai)): ahí cambia sin reiniciar; los demás [ajustes en vivo](#organizations-in-the-cluster) son de un clúster, en su página Entorno.

## Básicos {#core}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `DATABASE_URL` | *(obligatorio)* | del Secret `rendimiento-db` | cadena de conexión a Postgres |
| `BASE_URL` | `http://localhost:8080` | `https://rendimiento.example.com` | la URL pública; se usa para las respuestas de OAuth, los avisos web y las ligas en las comprobaciones de GitHub |
| `REDIRECT_HOSTS` | *(vacío)* | `rendimiento.old.example.com` | direcciones anteriores de la plataforma (que siguen llegando a ella): quien las visita va a `BASE_URL`, con la misma ruta (308); los avisos web de GitHub, MCP, `/api/public/` y `/healthz` siguen respondiendo ahí hasta que cada uno se cambie |
| `NADA_EXTERNO` | *(vacío: apagado)* | `1` | [sin nada externo](../environment/sin-nada-externo.md): lo que apunte a una dirección fuera de su clúster y su red (la forja, la IA, el correo, Cloudflare, el archivo de registros, la telemetría, las señales, las versiones nuevas) no se usa, y el registro y la página Entorno dicen qué y qué cambiar |
| `SERVICE_WORKER` | `on` | `off` | `off` apaga lo que permite que la página [abra sin conexión](../guide/sin-conexion.md): `/sw.js` pasa a ser un trabajador que borra lo que guardó cada navegador y se da de baja solo, en la siguiente visita de ese navegador; no hace falta una construcción nueva |
| `BOOK_URL`, `BOOK_URL_ES` | *(vacío: sin enlace)* | `https://learn.example.com/`, `https://aprende.example.com/` | el libro en inglés y en español, enlazado desde la página de bienvenida que se ve antes de iniciar sesión |
| `CONTACT_EMAIL` | *(vacío: sin dirección)* | `hola@example.com` | a dónde escriben quienes no tienen acceso: a quien [entra sin acceso](../guide/members.md#not-a-member) se le muestra esta dirección para pedirlo |
| `PRODUCT_SITE` | `false` | `true` | `true` solo en rendimiento.ai, el sitio del producto: su página de bienvenida cuenta lo que hace rendimiento y lo nuevo, y quien no tiene acceso ve [Lo que viene](../guide/members.md#not-a-member), que invita a los equipos a escribir a `CONTACT_EMAIL`; las demás instalaciones conservan su página de bienvenida de siempre |
| `SELF_APP` | *(vacío: sin botón Actualizar)* | `rendimiento-ai` | la aplicación con la que está incorporado el repositorio de rendimiento; las imágenes `build:platform` de sus versiones son a las que la página Entorno puede [actualizar](../environment/deploy.md#updating-from-the-environment-page) (`SELF_BUILD`, `SELF_DEPLOYMENT` y `SELF_CONTAINER` son `platform`, `rendimiento` y `rendimiento` de forma predeterminada) |
| `GITHUB_ACCOUNTS` | *(vacío: todas las instalaciones)* | `example-user,example-paginas` | las únicas cuentas (usuarios u organizaciones) cuyas instalaciones de la aplicación de GitHub usa rendimiento: las demás no aparecen en el asistente y sus envíos se ignoran. Póngalo antes de hacer pública la aplicación, lo que permite que cualquiera la instale |
| `PARALLEL_RUNS` | `3` | `2` | cuántas ejecuciones van a la vez; `MAX_PARALLEL_STEPS` sigue limitando los pasos de todas. La [Capacidad](../environment/deploy.md#capacity) de la página Infraestructura la reemplaza |
| `RUNS_PER_APP` | `2` | `1` | cuántas de ellas pueden ser de una misma aplicación: sus despliegues siguen yendo de uno en uno, en orden, y también las ejecuciones de cada rama, pero una rama no espera a otra rama ni a un despliegue |
| `PAGES_ORG` | *(vacío: el Mercado está apagado)* | `example-paginas` | la organización de GitHub donde el [Mercado](../guide/mercado.md) crea el repositorio de cada página (ahí la aplicación necesita el permiso de administración) |
| `ALLOWED_USERS` | *(vacío)* | `ana,luis@gitlab.com` | más primeros administradores (separados por comas o espacios, con los nombres de [Miembros](../guide/members.md#adding-someone): `ana` en GitHub, `ana@gitlab.com`, `ana@bitbucket.org`), que se agregan solo mientras no haya miembros; después, las personas se manejan en la página Miembros. Opcional: quien instala desde la [página de instalación](../environment/deploy.md#installing) se vuelve uno |
| `SETUP_TOKEN` | — | del Secret `rendimiento-setup` | protege `/api/setup/github` hasta que exista la aplicación de GitHub |
| `NAMESPACE` | `rendimiento-system` | | donde viven la plataforma y sus Secrets |
| `LISTEN` | `:8080` | | la dirección HTTP (API, interfaz, avisos web) |
| `METRICS_ADDR` | `:9090` | | métricas de Prometheus (controller-runtime) |
| `ROLE` | `all` | por Deployment: `api`, `control`, `worker`, `traces`, `agents` | lo que corre este proceso ([sus servicios](../architecture/overview.md#three-services)): `api` la interfaz, la API, los avisos web y MCP; `control` los controladores y los ciclos de fondo; `worker` la cola de CI; `traces` guarda solicitudes para la cascada; `agents` los agentes dentro de la plataforma; `all` todo |
| `SERVICES` | *(vacío)* | `rendimiento,rendimiento-control,rendimiento-worker,rendimiento-traces,rendimiento-agents` | los Deployments de la plataforma: Entorno muestra la salud de cada uno, y Actualizar los mueve todos a una versión |
| `LEADER_ELECTION` | `true` | `true` | el arrendamiento decide qué proceso de control corre los controladores y los ciclos de fondo; durante una actualización el pod anterior lo entrega al detenerse |

## GitHub {#github}

| Variable | Predeterminado | Significado |
|---|---|---|
| `GITHUB_APP_NAME` | `rendimiento` | el nombre de la aplicación, que se usa al crearla con el flujo de manifiesto (`rendimiento` aquí) |
| `GITHUB_SECRET` | `rendimiento-github` | el Secret donde se guardan las credenciales de la aplicación después de la configuración |
| `GITHUB_API_URL`, `GITHUB_URL` | `https://api.github.com`, `https://github.com` | dónde está la API de GitHub, y dónde se canjean los códigos del inicio de sesión. Solo para pruebas: la prueba del inicio rápido apunta las dos a un sustituto de GitHub (`hack/github-de-prueba.py`). Las páginas de GitHub (crear la aplicación, la página para iniciar sesión, las clonaciones) siguen en github.com |
| `SECRETS_KEY_FILE` | | un archivo con una llave (32 bytes al azar en base64: `head -c32 /dev/urandom \| base64`); con él, las credenciales de la aplicación de GitHub y las llaves de IA de las organizaciones se guardan selladas con AES-256-GCM en Postgres en vez de Secrets de Kubernetes, para correr sin clúster. Guarde el archivo fuera de la base de datos y respáldelo: sin él no se pueden abrir |

## Construcciones {#builds}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `REGISTRY` | `registry.example.lan:5000` | | a donde se envían las imágenes y las cachés de construcción |
| `REGISTRY_INSECURE` | `true` | | registro sobre HTTP simple |
| `REGISTRY_CLEANUP` | `false` | `true` | limpiar el registro cada noche: se van las imágenes y cachés de construcción viejas, se queda lo que está en uso ([Que el registro no se llene](../architecture/builds.md#keeping-the-registry-small)) |
| `REGISTRY_CLEANUP_AT` | `03:30` | `04:00` | cuándo, en `PUBLIC_STATS_TZ` |
| `REGISTRY_KEEP` | `10` | `20` | las etiquetas de construcción más nuevas que se conservan por repositorio |
| `REGISTRY_NAMESPACE`, `REGISTRY_SELECTOR` | `docker-registry`, `app=registry` | | el pod del registro |
| `REGISTRY_CONFIG` | `/etc/docker/registry/config.yml` | | el archivo de configuración del registro dentro de su pod, para su recolector de basura |
| `BUILD_NAMESPACE` | `rendimiento-builds` | | donde corren los pods de construcción y de pruebas |
| `BUILDKIT_POOL` | *(vacío)* | `buildkitd-pool.devops-tools.svc.cluster.local` | el Service sin IP propia del grupo de demonios; las imágenes se reparten en él por hash de encuentro |
| `BUILDKIT_ADDR` | `tcp://buildkitd.devops-tools.svc.cluster.local:1234` | | el demonio único, que se usa cuando no hay grupo o no se puede resolver |
| `BUILDKIT_IMAGE` | `moby/buildkit:v0.18.2` | | la imagen del cliente `buildctl` en los pods de construcción |
| `MAX_PARALLEL_STEPS` | `2` | `4` | los pasos que corren a la vez, entre todas las ejecuciones |
| `STEP_TIMEOUT` | `45m` | | lo más que puede durar un paso (≥ 1m), contado desde que arranca su comando |
| `STEP_START_WAIT` | `45m` | | lo más que puede esperar un paso para arrancar (≥ 1m): un nodo con lugar y sus imágenes |
| `BUILD_EXCLUDE_NODES` | *(vacío)* | `gpu-node` | los nodos que deben evitar los pods de construcción; la [Capacidad](../environment/deploy.md#capacity) de la página Infraestructura puede apagar más |
| `RAILPACK_IMAGE` | *(vacío: Railpack apagado)* | `registry.example.lan:5000/rendimiento-railpack:0.40.0` | la imagen con la herramienta de Railpack, para los servicios sin Dockerfile |
| `RAILPACK_FRONTEND` | *(vacío)* | `ghcr.io/railwayapp/railpack-frontend:v0.40.0` | la interfaz de entrada de BuildKit que corresponde a esa versión |
| `TEST_POSTGRES_IMAGE` | `postgres:17-alpine` | | la base de datos desechable de las pruebas con `postgres: true` |
| `TEST_CACHE_ON_NODES` | `true` | `false` | guarda las cachés de las pruebas con `cache: true` en el disco del nodo donde corre cada una; `false` las guarda en volúmenes |
| `TEST_CACHE_STORAGE_CLASS` | *(vacío: la predeterminada del clúster)* | `local-path` | para cuando ningún disco de nodo puede guardarla, o con `TEST_CACHE_ON_NODES=false`: clase de almacenamiento de los volúmenes de las pruebas con `cache: true`; una clase local del nodo es la más rápida pero amarra la prueba a ese nodo; una en red (Longhorn, mejor con una réplica) la deja correr en cualquier nodo |
| `TEST_CACHE_SIZE` | `10Gi` | | tamaño de cada uno de esos volúmenes |

## Generar las aplicaciones {#rendering-apps}

| Variable | Predeterminado | Significado |
|---|---|---|
| `INGRESS_CLASS` | `nginx` | el `ingressClassName` de las entradas de las aplicaciones |
| `ENCABEZADOS_INGRESS` | *(vacío)* | `1`: las entradas de las aplicaciones llevan sus encabezados de seguridad; póngalo cuando el `global-allowed-response-headers` de ingress-nginx los liste ([Encabezados de seguridad de las aplicaciones](../architecture/security.md#security-headers-of-the-apps)) |
| `CLUSTER_ISSUER` | `letsencrypt-prod` | el emisor de cert-manager para los certificados de las aplicaciones; definida y vacía: ninguno, las aplicaciones se publican por HTTP simple |
| `CERT_MANAGER_NAMESPACE` | `cert-manager` | donde cert-manager lee los secretos del emisor: una ficha de Cloudflare cambiada en [Llaves y ajustes](../environment/deploy.md#keys-and-settings) también se escribe ahí |
| `TESTED_SETTINGS` | *(vacío)* | `ignore`: arrancar con `REGISTRY`, `DNS_ZONE`, `DNS_TARGET`, `CLUSTER_ISSUER`, `STORAGE_CLASS`, `INGRESS_CLASS` y `BASE_URL` del ConfigMap, aunque se hayan cambiado en [Llaves y ajustes](../environment/deploy.md#settings-tested-first) |
| `POLL_INTERVAL` | `1m` | cada cuánto rendimiento le pregunta a GitHub por commits nuevos cuando `BASE_URL` es una dirección `.localhost`, que un aviso web no alcanza (al menos `15s`) |
| `STORAGE_CLASS` | `longhorn` | la clase de almacenamiento de los volúmenes de `volume:` y de las bases de datos de `needs:` |
| `VOLUME_LABELS` | *(vacío)* | pares `KEY=value` (separados por comas) que se agregan a cada volumen de las aplicaciones, p. ej. `recurring-job.longhorn.io/source=enabled,recurring-job-group.longhorn.io/backup-nightly=enabled` para respaldarlos cada noche |
| `GPU_RESOURCE` | *(vacío)* | el nombre del recurso que piden los servicios con `gpu:` (`nvidia.com/gpu`) |
| `GPU_RUNTIME_CLASS` | *(vacío)* | la clase de entorno de ejecución para los pods con GPU (`nvidia`) |
| `GPU_HOST_PATHS` | *(vacío)* | carpetas del nodo montadas en solo lectura en los pods con GPU (las bibliotecas del controlador) |
| `GPU_ENV` | *(vacío)* | `KEY=value;KEY=value` que se agregan a los contenedores con GPU |
| `GPU_SHARED_MEMORY` | *(vacío)* | el tamaño de `/dev/shm` en los pods con GPU |

## Las organizaciones en el clúster {#organizations-in-the-cluster}

La barda entre las aplicaciones de las organizaciones en un clúster; vea [Modelo de seguridad](../architecture/security.md#organizations-in-the-cluster). Apagada de forma predeterminada; la política de red requiere los permisos (RBAC) de la versión (`make deploy` o `helm upgrade`). En Helm: `ingress.namespace` y `orgBoundary`.

Estas seis son **ajustes en vivo**: un administrador de la organización de la plataforma las cambia en **Entorno → Ajustes → Aislamiento y cuotas**, sin reiniciar. La variable es el valor inicial; **un valor guardado en la página gana sobre ella**, ajuste por ajuste, hasta que **Volver al valor del ConfigMap** lo olvida (la página muestra cuando los dos no coinciden). Los valores guardados se guardan en la base de datos (`platform_settings`, junto a la capacidad), cada proceso los vuelve a leer en menos de 15 segundos, y cada cambio queda como una fila en la [bitácora](../architecture/security.md#the-bitacora) con su valor de antes y de después. Un valor guardado que ya no es válido (un espacio de nombres que se borró, por ejemplo) se hace a un lado, rigen los valores de las variables, y la página dice por qué. Una variable incorrecta sigue deteniendo la plataforma al arrancar, como antes. En una sola computadora (`MODE=local`) los ajustes de red no aplican; la cuota sí, desde sus variables.

| Variable | Predeterminado | Significado |
|---|---|---|
| `ORG_NETWORK_POLICY` | `false` | `true`: cada espacio de nombres de aplicación que rendimiento administra recibe una NetworkPolicy que solo deja entrar a sus propios pods, a los espacios de nombres de su organización, al de la plataforma, al del controlador de entrada y a las listas de abajo; `false` quita las que hizo. Solo se cumple donde el complemento de red aplica las NetworkPolicy |
| `INGRESS_NAMESPACE` | `ingress-nginx` con `INGRESS_CLASS=nginx`, `kube-system` con `traefik` | el espacio de nombres del controlador de entrada, que siempre entra; con otra clase hay que definirlo para encender la política |
| `ORG_NETWORK_POLICY_NAMESPACES` | *(vacío)* | más espacios de nombres que siempre entran (separados por comas), p. ej. `monitoring` para un recolector de métricas |
| `ORG_NETWORK_POLICY_CIDRS` | *(vacío)* | rangos de direcciones que siempre entran, p. ej. la red de los nodos cuando el controlador de entrada usa la red del nodo |
| `ORG_QUOTA_CPU` | *(ninguno)* | lo más de CPU (solicitudes, como `4` o `2500m`) que pueden pedir juntas las aplicaciones de una organización que no sea la de la plataforma; una versión que la pasaría se rechaza |
| `ORG_QUOTA_MEMORY` | *(ninguno)* | lo mismo para la memoria, como `8Gi` |

## DNS {#dns}

Se toman del Secret opcional `rendimiento-dns`. Sin token, la automatización de DNS está apagada (`dns.Noop`).

| Variable | Predeterminado | Significado |
|---|---|---|
| `CLOUDFLARE_API_TOKEN` | — | un token con *Zone:DNS:Edit* |
| `DNS_TARGET` | — | a dónde apuntan los nombres de host de las aplicaciones; una IP enciende el DNS dinámico |
| `DNS_ZONE` | — | la zona predeterminada que ofrece el asistente (`example.com`) |
| `DNS_PROXIED` | `false` | crear los registros detrás del proxy de Cloudflare (`true` aquí) |
| `DDNS_INTERVAL` | `5m` | cada cuánto revisa la IP pública el DNS dinámico (≥ 1m) |

## Comprobaciones de disponibilidad {#uptime-checks}

| Variable | Predeterminado | Significado |
|---|---|---|
| `UPTIME_INTERVAL` | `1m` | Cada cuánto se comprueba cada servicio ([Confiabilidad](../guide/reliability.md)); `0` apaga las comprobaciones. Al menos `10s`. |
| `VERIFY_WINDOW` | `5m` | Cuánto tiempo se vigila cada versión nueva antes de contarla como verificada ([verificar las versiones](../guide/reliability.md#verifying-each-release)); `0` apaga la verificación y la reversión automática. Al menos `1m`. |

## Avisos {#notifications}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `NOTIFY_EMAIL_TO` | *(vacío: apagado)* | `you@example.com` | quién recibe los [correos de aviso](../guide/notifications.md), separados por comas |
| `NOTIFY_LANG` | `en` | `es` | el idioma de los correos, y de las instrucciones y descripciones de herramientas que los agentes reciben por MCP (la dirección de un agente puede pedir otro: `/mcp?lang=en`): `en`, o `es` para español de México |
| `NOTIFY_OUTAGE_AFTER` | `5m` | `10m` | cuánto tiene que durar una interrupción para que se [avise por correo](../guide/notifications.md#noise-control); una más corta no envía nada (`0`: de inmediato) |
| `SENALES` | `on` | `off` | `off` nunca manda las [señales de vida](../guide/senales.md), diga lo que diga el interruptor de los operadores |
| `SENALES_EQUIPO` | *(vacío)* | `1` | marca una instalación como del propio equipo: sus señales se cuentan aparte |
| `SENALES_RECIBIR` | *(vacío)* | `1` | recibe las señales de otras instalaciones en `POST /api/senales` (solo rendimiento.ai) |
| `SENALES_URL` | `https://rendimiento.ai/api/senales` | | a dónde van las señales |
| `NOTIFY_GROUP_WAIT` | `2m` | `5m` | cuánto esperan los avisos de un tipo a otros antes de salir [en un solo correo](../guide/notifications.md#noise-control) (`0`: sin agrupar) |
| `NOTIFY_EMAIL_FROM` | `rendimiento <alerts@example.com>` | | el remitente; debe estar en un dominio verificado en Resend |
| `RESEND_API_KEY` | — | del Secret `rendimiento-notify` | la llave de la API de Resend |

## Procedencia firmada y admisión {#signed-provenance-and-admission}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `ADMISION_IMAGENES` | *(vacío: apagada)* | `avisar` | qué hace el clúster, en el espacio de una aplicación, con una imagen que la plataforma no firmó ni liberó: `avisar` la deja correr y la anota, `rechazar` la rechaza ([admisión](../environment/procedencia.md)) |
| `ADMISION_IMAGENES_CONFIABLES` | *(ninguno)* | `registry.example.lan:5000/tools/` | prefijos de imágenes que también pueden correr ahí, separados por comas |
| `ADMISION_LISTEN` | `:9443` | | dónde responden las réplicas de la API al webhook del clúster |
| `ADMISION_SERVICE` | `rendimiento` | | el Service del espacio de la plataforma al que apunta el webhook (su puerto 443) |

## Estadísticas públicas {#public-stats}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `PUBLIC_STATS` | `false` | `true` | servir [`GET /api/public/stats`](../guide/reliability.md#public-stats) sin iniciar sesión |
| `STATS_LISTEN` | *(vacío: en el puerto principal)* | `:8081` | servir las estadísticas públicas solo en este puerto interno, no en el público |
| `PUBLIC_STATS_ORIGINS` | *(ninguno)* | | los orígenes de navegador que pueden pedirlas (CORS); no hace falta si se piden desde un servidor |
| `PUBLIC_STATS_TZ` | `UTC` | `America/New_York` | la zona horaria en la que se cuentan sus días |
| `PUBLIC_ACTIVITY` | `false` | `true` | mostrar *Ahora mismo en el pueblo* en la página de bienvenida: lo que se está construyendo y las versiones más recientes, por nombre de aplicación ([`GET /api/public/activity`](api.md)) |

## Visitas (Umami) {#visits-umami}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `UMAMI_URL` | *(vacío: apagado)* | `http://umami.umami.svc.cluster.local:3000` | Umami dentro del clúster; se lee para la pestaña [Visitas](../guide/visits.md) y el panel de visitantes del inicio |
| `OSV_URL` | `https://api.osv.dev` (con `NADA_EXTERNO=1`, el espejo en casa) | `off`, `espejo`, o un espejo dentro | dónde buscan los avisos de seguridad la [revisión de seguridad](../guide/seguridad.md) y el informe de una actualización de dependencias; `espejo` es el [espejo de OSV en casa](../environment/espejo-osv.md), que también contesta con `NADA_EXTERNO=1` cuando está vacío o apunta fuera; `off` lo apaga |
| `OSV_ESPEJO_DIAS` | `7` | días | qué tan viejo puede ser un volcado del [espejo de OSV en casa](../environment/espejo-osv.md#updating) antes de que la plataforma avise |
| `IMPORTAR_DIR` | *(vacío: apagado)* | `/srv/paquetes` | en el servicio de control, la carpeta cuyos paquetes de versión se importan solos ([Actualizar sin internet](../environment/importar.md#from-a-folder)) |
| `IMPORTAR_REPO` | `rendimiento` | `rendimiento` | el repositorio del registro del clúster al que van las imágenes de una versión importada |
| `UMAMI_PUBLIC_URL` | *(vacío: sin enlaces)* | `https://umami.example.com` | la dirección pública de Umami, para los enlaces «Abrir en Umami» |
| `UMAMI_WEBSITE_ID` | *(vacío: no se cuentan)* | `00000000-1111-2222-3333-444444444444` | el id que Umami le da a un sitio creado para la dirección de rendimiento: con él y `UMAMI_PUBLIC_URL`, cada página de rendimiento carga el guion de Umami (`<UMAMI_PUBLIC_URL>/script.js`), y sus visitas se cuentan como las de cualquier aplicación. El panel de visitantes del inicio las muestra en un renglón aparte, solo a los administradores de la organización de la plataforma (el usuario de solo lectura debe poder leer ese sitio) |
| `UMAMI_USERNAME`, `UMAMI_PASSWORD` | — | del Secret `rendimiento-umami` | un usuario de Umami **de solo lectura**, en el equipo dueño de los sitios; se cambia, probado antes, en [Llaves y ajustes](../environment/deploy.md#keys-and-settings) |

Los días y las horas se cuentan en `PUBLIC_STATS_TZ`.

## Trazas y el universo {#traces-and-the-universe}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `TELEMETRY_ENDPOINT` | *(vacío: `observe` no hace nada)* | `http://opentelemetry-collector.observa.svc.cluster.local:4318` | el colector de OpenTelemetry (OTLP por HTTP) al que los servicios con `observe` envían sus trazas; se instala con el complemento **OpenTelemetry Collector** |
| `TELEMETRY_SAMPLE_RATIO` | `0.25` | `1` | la proporción de trazas que se conservan (una traza que empezó antes conserva la decisión de quien llamó) |
| `TELEMETRY_AGENTS` | las imágenes de OpenTelemetry para `java`, `node`, `python` | `java=registry.example.lan/otel-java:2.32.0` | pares `lenguaje=imagen` que reemplazan la imagen de un agente |
| `TRACES_LISTEN` | `:4318` | | donde el servicio de trazas recibe los tramos (OTLP por HTTP, protobuf) del colector |
| `TRACE_SAMPLE` | `0.1` | | la proporción de solicitudes normales que guarda el servicio de trazas para la [cascada](../guide/universe.md#following-one-request); las que fallan y las lentas siempre se guardan |
| `TRACE_SLOW` | `1s` | | una solicitud que tarda esto o más siempre se guarda (`0`: apagado) |
| `TRACE_RETENTION_DAYS` | `7` | | días de solicitudes guardadas; los días anteriores se borran completos |
| `METRICS_URL` | *(vacío: sin latencia en el mapa)* | `http://vmsingle.monitoring.svc.cluster.local:8428` | un almacén compatible con Prometheus (VictoriaMetrics) donde el colector escribe el grafo de servicios; el [universo](../guide/universe.md) lee de ahí las llamadas, los errores y la latencia, y las ejecuciones de una aplicación, [lo que usó cada paso](../guide/builds.md#what-each-step-uses) |

## IA {#ai}

| Variable | Predeterminado | Ejemplo | Qué es |
|---|---|---|---|
| `AI_LOCAL_URL` | *(vacío: sin modelo local)* | `http://ollama.ai.svc.cluster.local:11434` | el Ollama del modelo local: gratis, el predeterminado de cada organización, y al que caen las llamadas ([IA](../guide/ai.md)) |
| `AI_LOCAL_MODEL` | `qwen3.5:4b` | | el modelo local (los dos cambian en vivo: gana lo que quien opera guarda en la página IA) |
| `AI_PLATFORM_KEY` | *(vacío: ninguna)* | del Secret `rendimiento-ia` | la llave de Anthropic de la plataforma, que las organizaciones usan solo dentro de la asignación que les dan los operadores |
| `AI_PLATFORM_MODEL` | `claude-haiku-5-5` | | el modelo de la llave de la plataforma |
| `AI_PLATFORM_CAP` | `5` | | dólares al mes que puede gastar la llave de la plataforma, sumando todas las organizaciones; el valor de arranque del total en la página IA, que manda en cuanto se guarda ahí y sube con las asignaciones |
| `CODER_SANDBOX` | `on` | `off` | `off`: el agente de código nunca corre comandos, escojan lo que escojan las organizaciones ([su entorno aislado](../guide/agents.md#the-sandbox)) |
| `TRAMPAS` | `on` | `off` | `off`: las llamadas a los modelos no se revisan en busca de trampas, no se siembra ninguna y la llave de agente falsa no se atrapa ([trampas](../architecture/security.md#honeytokens)) |
| `CODER_SANDBOX_IMAGE` | `golang:1.27-bookworm` | `registry.example.lan:5000/toolbox:1` | la imagen del entorno aislado cuando la aplicación no tiene una imagen de pruebas o de tarea de construcción para la carpeta |
| `CODER_SANDBOX_RUNTIME_CLASS` | *(vacío: el entorno de ejecución predeterminado del clúster)* | `gvisor` | el `runtimeClassName` de los pods del entorno aislado, para gVisor o Kata cuando sus nodos tengan uno |
| `CODER_SANDBOX_CPU`, `CODER_SANDBOX_MEMORY`, `CODER_SANDBOX_DISK` | `3`, `4Gi`, `8Gi` | | los límites de CPU y memoria del contenedor de los comandos (su solicitud de CPU se queda en 250m), y el tamaño del espacio de trabajo |
| `CODER_SANDBOX_TIMEOUT` | `15m` | `25m` | lo más que corre un comando (de 1m a 2h) |
| `CODER_SANDBOX_CACHE_SIZE` | `10Gi` | `off` | la caché del entorno aislado de cada aplicación (`sandbox-cache-<app>`, en `TEST_CACHE_STORAGE_CLASS`); `off`: ninguna, las cachés se quedan en el espacio de trabajo ([su caché](../guide/agents.md#the-sandbox)) |

## Archivo de registros {#log-archive}

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `LOG_ARCHIVE_ENDPOINT` | *(vacío: apagado)* | `garage.garage.svc.cluster.local:3900` | el `host:puerto` compatible con S3 donde se [archivan los registros de los pasos](../architecture/data.md#the-log-archive) |
| `LOG_ARCHIVE_BUCKET` | `rendimiento-logs` | | la cubeta |
| `LOG_ARCHIVE_SECURE` | `false` | | usar HTTPS |
| `LOG_ARCHIVE_ACCESS_KEY`, `LOG_ARCHIVE_SECRET_KEY` | — | del Secret `rendimiento-logs` | las credenciales de un usuario que puede usar la cubeta; se cambian, probadas antes, en [Llaves y ajustes](../environment/deploy.md#keys-and-settings) |
| `LOG_RETENTION_DAYS` | `365` | | los registros archivados se borran después de estos días (una regla de ciclo de vida en la cubeta) |

## Secretos desde OpenBao {#openbao}

Apagado a menos que se defina `OPENBAO_ADDR`: entonces los secretos de las aplicaciones vienen de OpenBao cuando se despliegan ([cómo](../architecture/security.md#openbao)).

| Variable | Predeterminado | Ejemplo | Significado |
|---|---|---|---|
| `OPENBAO_ADDR` | *(vacío: apagado)* | `https://openbao.openbao.svc:8200` | la dirección de OpenBao |
| `OPENBAO_MOUNT` | `secret` | | dónde está montado el motor KV versión 2 |
| `OPENBAO_PREFIX` | `rendimiento` | | la carpeta de las aplicaciones en él: el secreto `X` de la aplicación `A` está en `<mount>/<prefix>/A/X` |
| `OPENBAO_AUTH` | `kubernetes` | `token` | cómo entra la plataforma: con su cuenta de servicio (autenticación de Kubernetes), o con un token de un archivo |
| `OPENBAO_ROLE` | `rendimiento` | | el rol de la autenticación de Kubernetes |
| `OPENBAO_AUTH_PATH` | `kubernetes` | | dónde está montado el método de autenticación de Kubernetes |
| `OPENBAO_TOKEN_FILE` | — | `/etc/openbao/token` | el archivo del token, con `OPENBAO_AUTH=token` (montado desde un Secret; se lee en cada llamada) |
| `OPENBAO_CA_FILE` | — | `/etc/openbao/ca.crt` | la autoridad que firma el certificado de OpenBao, cuando no es pública |

## Complementos {#add-ons}

| Variable | Predeterminado | Significado |
|---|---|---|
| `ADDONS_REPO` | — | el repositorio de git donde se declaran los complementos (`addons/*.yaml`), como `dueño/nombre`; vacío: los complementos no se sincronizan desde git y el catálogo no puede instalar |
| `ADDONS_IDENTITY` | `system:serviceaccount:<NAMESPACE>:rendimiento-addons` | la identidad con la que se aplican los objetos de los complementos (suplantación) |

## Los secretos que lee la plataforma {#secrets-the-platform-reads}

| Secret (en `rendimiento-system`) | Llaves | Lo escribe |
|---|---|---|
| `rendimiento-db` | `password` | usted, una vez |
| `rendimiento-setup` | `token` | usted, una vez |
| `rendimiento-github` | ID de la aplicación, llave privada, secreto de avisos web, cliente OAuth | el flujo de configuración |
| `rendimiento-dns` | `CLOUDFLARE_API_TOKEN`, `DNS_TARGET` | usted |
| `rendimiento-notify` | `RESEND_API_KEY` | usted |
| `rendimiento-logs` | `LOG_ARCHIVE_ACCESS_KEY`, `LOG_ARCHIVE_SECRET_KEY` | usted (una llave de almacenamiento limitada a la cubeta) |

`INTERNAL_GIT_ORIGINS` es un objeto JSON opcional que asocia identificadores de aplicaciones con direcciones de clonación de solo lectura accesibles al ejecutor, por ejemplo `{"42":"https://git.example.lan/demo.git"}`. El ejecutor usa estas direcciones para las publicaciones internas, en el commit fijado y sin credenciales de la forja. Este ajuste no habilita la aprobación de publicación.

`INTERNAL_GIT_REPOSITORIES` asocia los identificadores de las aplicaciones piloto con rutas absolutas a repositorios bare accesibles al servicio de API, por ejemplo `{"42":"/var/lib/rendimiento/git/demo.git"}`. Configure ambos mapas para la misma aplicación y haga que la dirección de clonación de solo lectura sirva ese mismo repositorio. En modo de integración manual, una persona administradora puede confirmar la publicación desde la ejecución de la rama cuyo candidato pasó las pruebas. Limite la escritura en el repositorio al servicio publicador.
