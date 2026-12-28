# Cómo se despliega la plataforma

rendimiento despliega aplicaciones, pero no se despliega a sí mismo. La plataforma se instala con manifiestos simples de Kubernetes en [`deploy/`](https://github.com/rendimiento-ai/rendimiento/tree/main/deploy), aplicados con `kubectl apply -k deploy`. Dejar la plataforma fuera de su propio control significa que un rendimiento descompuesto siempre se puede arreglar con `kubectl`.

## Sus propios ajustes {#your-own-settings}

Los manifiestos de `deploy/` traen **valores de ejemplo** (`example.com`, `registry.example.lan`, `you@example.com`). Los ajustes de un clúster real van en una **capa privada**, una kustomization en un repositorio privado que se basa en `deploy/` y reemplaza lo que es distinto:

```yaml
# kustomization.yaml en un repositorio privado, junto a una copia de este
resources:
  - ../../rendimiento.ai/deploy
images:
  - name: registry.example.lan:5000/rendimiento
    newName: registry.home.lan:5000/rendimiento   # su registro
patches:
  - path: configmap.yaml          # el ConfigMap de rendimiento con sus ajustes
  - target: { kind: Ingress, name: rendimiento }
    patch: |-
      - { op: replace, path: /spec/rules/0/host, value: rendimiento.your-domain.com }
      - { op: replace, path: /spec/tls/0/hosts/0, value: rendimiento.your-domain.com }
```

Luego apunte el Makefile hacia ella desde un `local.mk` (ignorado por git) en la raíz del repositorio:

```makefile
IMAGE := registry.home.lan:5000/rendimiento
DEPLOY_DIR := $(HOME)/private-repo/rendimiento-platform
TEST_EXCLUDE_NODES := my-gpu-node     # nodos que las pruebas remotas deben evitar
ITEST_REGISTRY := registry.home.lan:5000
```

`make deploy` genera `DEPLOY_DIR` (`deploy/` de forma predeterminada) y lo aplica. Así sus nombres de host, nombres de nodos y correo nunca entran al repositorio público.

## Qué se instala {#what-gets-installed}

```mermaid
flowchart TB
    subgraph rs[espacio de nombres rendimiento-system]
        dep[Deployment rendimiento<br/>ROLE=api, 2 réplicas]
        ctl[Deployment rendimiento-control<br/>ROLE=control, líder]
        wrk[Deployment rendimiento-worker<br/>ROLE=worker, CI]
        trc[Deployment rendimiento-traces<br/>ROLE=traces, :4318]
        svc[Service rendimiento :80]
        ing[Ingress rendimiento.example.com<br/>TLS con cert-manager]
        db[(StatefulSet rendimiento-db<br/>Postgres 17, 5Gi en Longhorn)]
        cm[ConfigMap rendimiento<br/>ajustes]
        sa[ServiceAccount rendimiento]
        sa2[ServiceAccount rendimiento-addons<br/>sin pods, suplantada]
    end
    subgraph rb[espacio de nombres rendimiento-builds]
        np[NetworkPolicy isolate-builds]
    end
    crds[CRD apps.rendimiento.ai<br/>addons.rendimiento.ai]
    ing --> svc --> dep --> db
    ctl --> db
    wrk --> db
    trc --> db
    dep -. lee .-> cm
```

| Archivo | Qué contiene |
|---|---|
| `kustomization.yaml` | La lista de abajo, aplicada junta. |
| `namespace.yaml` | `rendimiento-system` (la plataforma) y `rendimiento-builds` (los pods de integración continua). |
| `crds/rendimiento.ai_apps.yaml`, `crds/rendimiento.ai_addons.yaml` | Las dos definiciones de recursos personalizados, **generadas** desde `api/v1alpha1` con `make generate`. Nunca las edite a mano. |
| `rbac.yaml` | Lo que puede hacer la plataforma (vea abajo), la identidad `rendimiento-addons` ligada a `cluster-admin` y el Role del espacio de nombres de construcción. |
| `postgres.yaml` | La base de datos de la plataforma: un StatefulSet de una réplica sobre un volumen de Longhorn de 5 Gi. |
| `rendimiento.yaml` | El ConfigMap de ajustes, el Deployment, su Service y su Ingress. |
| `networkpolicy.yaml` | El aislamiento de los pods de integración continua: solo DNS, BuildKit e internet público. |
| `railpack/Dockerfile` | No se aplica: la imagen con la herramienta de Railpack que usan los pods de construcción (`make railpack-image`). |

??? example "deploy/rendimiento.yaml (ajustes, Deployment, Service, Ingress)"
    ```yaml
    --8<-- "deploy/rendimiento.yaml"
    ```

??? example "deploy/rbac.yaml"
    ```yaml
    --8<-- "deploy/rbac.yaml"
    ```

??? example "deploy/networkpolicy.yaml"
    ```yaml
    --8<-- "deploy/networkpolicy.yaml"
    ```

### Los permisos, y por qué tienen esta forma {#permissions-and-why-they-are-shaped-this-way}

La cuenta de servicio propia de la plataforma (`rendimiento`) puede:

- administrar los recursos `App` y `Addon`;
- administrar espacios de nombres, Deployments, Services, Ingresses, CronJobs, PVCs y Secrets **en todo el clúster**, porque cada aplicación recibe su propio espacio de nombres. El controlador rechaza los espacios de nombres y nombres de host que no le pertenecen ([comprobaciones de propiedad](../architecture/controller.md#ownership-checks));
- leer nodos, métricas, clases de entrada, clases de almacenamiento, CRD, emisores del clúster y StatefulSets, para las páginas Entorno y Servicios;
- listar los ConfigMaps en todo el clúster, para [Lo que corre ahí](../guide/gitops.md#what-runs-there), que solo muestra sus nombres, y escribir por nombre el de los encabezados de seguridad de una aplicación. Cuando actualice a la versión que los lista, ejecute una vez `make deploy` (o `helm upgrade`);
- crear y borrar pods y secretos en `rendimiento-builds` (integración continua);
- borrar un pod detrás del Service del grupo de BuildKit y ponerle a un nodo la etiqueta `rendimiento.ai/construye=no`, para [el agente de la infraestructura](#the-infrastructure-agent), solo con el permiso de un administrador o, lo primero, en «Arreglar lo seguro solo». Las reglas son `delete` en pods y `patch` en nodos; cuando actualice a la versión que las trae, ejecute una vez `make deploy` (o `helm upgrade`);
- leer y actualizar, por nombre, sus secretos `rendimiento-dns`, `rendimiento-notify`, `rendimiento-ia`, `rendimiento-logs` y `rendimiento-umami`, y en `cert-manager` el único secreto del que el ClusterIssuer lee su ficha de Cloudflare (aquí `cloudflare-api-token-secret`; cambie el nombre en su capa privada, o con Helm en `certManagerSecret.name`), para [Llaves y ajustes](#keys-and-settings). Cuando esos Roles son nuevos o nombran más secretos (como pasó con `rendimiento-logs` y `rendimiento-umami`), ejecute una vez `make deploy` (o `helm upgrade`) después de actualizar para aplicarlos;
- **suplantar** a la cuenta de servicio `rendimiento-addons`, y nada más.

`rendimiento-addons` está ligada a `cluster-admin`, porque instalar programas como Longhorn significa crear CRD, ClusterRoles y DaemonSets, exactamente lo que necesitaba ArgoCD. Ningún pod corre con ella: solo el controlador de complementos actúa como ella, así la bitácora de auditoría de Kubernetes muestra cada cambio de complemento bajo ese nombre. Vea [Modelo de seguridad](../architecture/security.md).

## Los secretos que se crean una vez {#secrets-you-create-once}

| Secret (espacio de nombres `rendimiento-system`) | Llaves | Se usa para |
|---|---|---|
| `rendimiento-db` | `password` | La contraseña de Postgres (el Deployment arma `DATABASE_URL` con ella) |
| `rendimiento-setup` | `token` | La ficha de un solo uso que protege la [página de instalación](#installing): escoger la forja y al primer administrador |
| `rendimiento-dns` (opcional) | `CLOUDFLARE_API_TOKEN`, `DNS_TARGET` | La automatización de DNS. `DNS_TARGET=auto` sigue la IP pública de la red doméstica. |
| `rendimiento-github` | lo crea el flujo de configuración | El ID, la llave privada, el secreto de avisos web y el cliente OAuth de la aplicación de GitHub |

```bash
kubectl -n rendimiento-system create secret generic rendimiento-db --from-literal=password="$(openssl rand -hex 24)"
kubectl -n rendimiento-system create secret generic rendimiento-setup --from-literal=token="$(openssl rand -hex 16)"
# un token de Cloudflare con Zone:DNS:Edit en sus zonas, escrito sin mostrarlo en pantalla:
read -rs CF && kubectl -n rendimiento-system create secret generic rendimiento-dns \
  --from-literal=CLOUDFLARE_API_TOKEN="$CF" --from-literal=DNS_TARGET=auto; unset CF
```

## Instalar: la página de instalación {#installing}

Una plataforma nueva abre en su página de instalación, en tres pasos:

1. **La ficha de instalación** (el secreto `rendimiento-setup`; en una computadora, el archivo que la página nombra). Es la llave: sin ella nadie puede escoger forja ni nombrarse administrador. Una ficha buena abre una *sesión de instalación* en ese navegador, por una hora: una cookie firmada con la ficha (la ficha misma nunca viaja en ella).
2. **Dónde vive su código**: GitHub, GitLab, Bitbucket o Forgejo. Escoja una para empezar; las otras se conectan después en la página Entorno.
    - **GitHub**: la aplicación se crea con un clic, desde su manifiesto ([abajo](#the-github-app)).
    - **GitLab** (gitlab.com o el suyo propio): una aplicación OAuth de su grupo. La página pide la dirección (`https://gitlab.com` de forma predeterminada), el ID de la aplicación y su secreto, y muestra la URI de redirección que se copia en GitLab, `<baseURL>/api/forjas/gitlab/callback`, con los alcances `api` y `read_user` ([Conectar GitLab](../guide/gitlab.md#creating-the-oauth-application)).
    - **Bitbucket** (Bitbucket Cloud): un consumidor OAuth de su espacio de trabajo. La página pide el espacio de trabajo, la clave y el secreto, y muestra la URL de retorno, `<baseURL>/api/forjas/bitbucket/callback` ([Conectar Bitbucket](../guide/bitbucket.md#creating-the-oauth-consumer)).
    - **Forgejo** (o Gitea) propio: una aplicación OAuth2 de la cuenta con la que actúa rendimiento. La página pide la dirección, el ID de cliente y el secreto de cliente, y muestra la URI de redirección, `<baseURL>/api/forjas/forgejo/callback` ([Conectar Forgejo o Gitea](../guide/forgejo.md#creating-the-oauth2-application)).
3. **Quién administra**. Quien autorizó la forja en el paso 2 vuelve con la sesión iniciada, como **primer administrador**, aunque `ALLOWED_USERS` no lo nombre: comprobó la ficha de instalación. Con GitHub, inicia sesión con él en cuanto la aplicación está instalada. Agrega a los demás administradores ahora (la forja y el usuario: `ana`, `ana@gitlab.com`, `ana@bitbucket.org`, `ana@git.example.lan`) o después en [Miembros](../guide/members.md#the-first-administrators), y toca **Terminar y entrar**.

La respuesta de OAuth queda atada a la sesión de instalación: el estado de la forja vuelve al navegador que empezó, con la sesión de ese navegador, o nadie se vuelve administrador. En cuanto la plataforma está instalada (la página de instalación terminó, o ya hay un administrador y una forja), todas las puertas de la página de instalación responden *no existe*, aun con la ficha. Después, un administrador conecta GitHub desde la página Entorno, sin ficha: su tarjeta dice **Conectar GitHub**, como las otras.

## La aplicación de GitHub {#the-github-app}

rendimiento crea su propia aplicación de GitHub con el **flujo de manifiesto**, así nadie llena a mano los formularios de GitHub:

```mermaid
sequenceDiagram
    actor You as Usted
    participant R as rendimiento
    participant G as GitHub
    You->>R: abre /api/setup/github?token=… (el token de rendimiento-setup)
    R->>You: una página que manda el manifiesto de la aplicación a GitHub
    You->>G: crea la aplicación (nombre, permisos, URL de avisos web)
    G->>R: redirige a /api/setup/github/callback?code=…
    R->>G: cambia el código por las credenciales de la aplicación
    R->>R: las guarda en el secreto rendimiento-github
    You->>G: instala la aplicación en su cuenta (todos o algunos repositorios)
    G->>You: de regreso a rendimiento (la Setup URL de la aplicación)
```

El manifiesto pide estos permisos de repositorio: **Contents** de lectura y escritura (leer el código, enviar las ramas de incorporación), **Pull requests** de lectura y escritura (abrir las solicitudes de incorporación), **Checks** de lectura y escritura (reportar el estado de la integración continua), **Metadata** de lectura, **Issues** de lectura y escritura y **Commit statuses** de lectura (estos dos para el complemento de Renovate). Se suscribe a los eventos de **envío** (*push*). Iniciar sesión con GitHub usa el OAuth de la misma aplicación, y solo los [miembros](../guide/members.md) reciben una sesión (la página de instalación crea al primer administrador; `ALLOWED_USERS` puede nombrar a más).

!!! tip "Cambiar después los permisos de la aplicación"
    Cámbielos en `https://github.com/settings/apps/<app-name>/permissions` y luego **acepte** los permisos nuevos en la instalación (`https://github.com/settings/installations` → Configure). Mientras no se acepten, las instalaciones conservan los anteriores; la página Complementos avisa cuando a Renovate le falta lo que necesita.

!!! note "Instalar en una organización"
    El manifiesto crea una aplicación **privada**, que solo puede instalar la cuenta de su dueño. Para instalarla en una organización (el `PAGES_ORG` del [Mercado](../guide/mercado.md)), hágala pública (`https://github.com/settings/apps/<app-name>/advanced` → *Make public*) después de poner en `GITHUB_ACCOUNTS` las cuentas que usa rendimiento: entonces cualquiera puede instalar la aplicación, y rendimiento deja fuera del asistente cualquier otra instalación e ignora sus envíos.

## Publicar una versión nueva de rendimiento {#shipping-a-new-version-of-rendimiento}

```bash
make test-remote     # todas las pruebas, en un nodo trabajador
make image           # construye y envía registry.example.lan:5000/rendimiento:latest en el grupo de BuildKit
make deploy          # kubectl apply -k deploy (solo hace falta si cambiaron deploy/ o los CRD)
kubectl -n rendimiento-system rollout restart deploy   # todos los servicios
kubectl -n rendimiento-system rollout status deploy/rendimiento
```

La plataforma corre como [servicios de una misma imagen](../architecture/overview.md#three-services): `rendimiento` (`ROLE=api`, dos réplicas detrás del Service), `rendimiento-control`, `rendimiento-worker`, `rendimiento-traces` y `rendimiento-agents`. Cada uno descarga `:latest` con `imagePullPolicy: Always` y se actualiza **sin cortes**: un `RollingUpdate` con `maxUnavailable: 0` arranca el pod nuevo junto al anterior, y el anterior sigue trabajando hasta que el nuevo está listo. Durante esos segundos corren las dos versiones:

- los **eventos en vivo** (líneas de registro, cambios de paso, cancelaciones) pasan de una a otra por Postgres ([Actualizaciones en vivo](../architecture/api-ui.md#live-updates-server-sent-events)), así que una página de ejecución que atiende una muestra la construcción que corre la otra;
- el pod de control anterior le entrega el **arrendamiento de líder** al nuevo al detenerse; solo el líder corre los controladores, Renovate, la sincronización de complementos, el sondeo de disponibilidad, la verificación de versiones y el DNS dinámico;
- el trabajador nuevo espera el **candado de la cola**; una ejecución que el anterior construía cuando se detuvo vuelve a la cola, como en cualquier reinicio.

Las aplicaciones siguen corriendo de todos modos: no dependen de que la plataforma esté arriba.

!!! warning "Las migraciones siguen siendo compatibles con la versión anterior"
    La versión nueva aplica sus migraciones mientras la anterior todavía atiende. Una migración solo agrega (tablas, columnas que aceptan nulos o con valor predeterminado, índices); renombrar o quitar algo que lee la versión anterior espera a una versión posterior, cuando ya nada lo usa.

Al reiniciar, la plataforma:

1. aplica las migraciones de la base de datos (`internal/store/migrations`), cada una una sola vez;
2. el trabajador, en cuanto tiene el candado de la fila de ejecuciones en Postgres (una segunda copia lo espera), vuelve a poner en cola las ejecuciones de integración continua que un proceso anterior dejó corriendo (hasta dos reintentos) y borra los pods de construcción sobrantes. Cada 5 segundos revisa que el candado siga siendo suyo, y espera hasta un minuto a que la base conteste, así que una base lenta no le cuesta las ejecuciones que está haciendo: si se le cae la conexión, deja de tomar ejecuciones y vuelve a esperar el candado (la bitácora dice por qué). Además, cada vez que alguien toma el candado sube un número (el token de fencing), así que un proceso que lo perdió sin saberlo ya no puede cambiar una ejecución ni un paso que esté haciendo el dueño nuevo. Un proceso que muere sin soltarlo (un pod borrado, cuya conexión nunca se cierra) lo pierde en 30 segundos: la conexión del candado termina tras 30 segundos inactiva (`idle_session_timeout`, que las revisiones de un dueño vivo nunca alcanzan) o cuando los keepalives de TCP ven que el otro lado ya no está. El candado de los agentes funciona igual;
3. el servicio de control, una vez elegido, cierra las ejecuciones de Renovate que se interrumpieron, reanuda las verificaciones de versiones y arranca los controladores, el programador de Renovate, la sincronización de complementos desde git y el DNS dinámico.

!!! warning "`:latest` no tiene historial"
    Revertir una plataforma construida a mano significa volver a construir la confirmación anterior (`git checkout <confirmación buena> && make image`). Las imágenes que rendimiento construye de sí mismo se guardan por versión, así que [actualizar desde la página Entorno](#updating-from-the-environment-page) tiene un historial al cual regresar.

### La imagen pública {#the-public-image}

Cada cambio que llega a `main`, y cada etiqueta `v1.2.3`, también se publica para **arm64 y amd64** en `ghcr.io/rendimiento-ai/rendimiento`, con un flujo de GitHub Actions (`.github/workflows/imagen.yml`) que solo construye y publica: las pruebas ya corrieron en rendimiento antes de juntar. Sus etiquetas son `:main` y `:sha-<commit>` para `main`, y `:1.2.3`, `:1.2` y `:latest` para una versión. Para instalarlo en otro clúster, apunte el `image:` de los Deployments a una de ellas en vez de construir la suya. El Dockerfile compila de forma cruzada, así que la imagen de la otra arquitectura no necesita emulación.

### Instalar con Helm {#installing-with-helm}

`chart/rendimiento` instala la plataforma en otro clúster con la imagen pública, sin una configuración privada propia. Desde `v0.1.3`, cada versión lo publica con su número, e instala la imagen de esa versión; sin `--version`, Helm toma la más reciente (agregue `--version 1.2.3` para fijar una):

```bash
helm install rendimiento oci://ghcr.io/rendimiento-ai/charts/rendimiento \
  -n rendimiento-system --create-namespace \
  --set baseURL=https://rendimiento.example.com \
  --set registry.host=registry.example.com
```

Desde una copia de este repositorio, `./chart/rendimiento` instala la imagen de `main` (`appVersion: main`):

```bash
helm install rendimiento ./chart/rendimiento -n rendimiento-system --create-namespace \
  --set baseURL=https://rendimiento.example.com \
  --set registry.host=registry.example.com
```

`--set firstAdmins=ana,luis@gitlab.com` nombra a más administradores desde el principio (los nombres de [Miembros](../guide/members.md#adding-someone)); es opcional, porque quien instala desde la página de instalación se vuelve uno.

Trae los cinco servicios, Postgres, un BuildKit sin privilegios de root, el espacio de nombres de las construcciones con su NetworkPolicy, los permisos (RBAC) y los CRD, y crea la contraseña de la base de datos y la ficha de configuración inicial (se conservan entre actualizaciones). Luego abra `baseURL` y siga la [página de instalación](#installing) (GitHub, GitLab o Bitbucket); `helm` muestra cómo leer la ficha.

Lo que el clúster todavía necesita:

- **Un registro de imágenes en el que confíen sus nodos.** Las construcciones suben las imágenes de las aplicaciones a `registry.host`, y los nodos las descargan con ese mismo nombre y sin credenciales (un registro público, o uno para el que estén configurados, como el `registries.yaml` de k3s).
- **Un controlador de ingress** (`ingress.className`, `nginx` por omisión), y cert-manager con un ClusterIssuer si quiere certificados (`ingress.clusterIssuer`).
- **Una StorageClass por omisión**, o `storageClass`.

**Sin dominio, en su propia computadora.** Cuando `baseURL` es una dirección `.localhost` (`http://rendimiento.localhost:8080`, como con k3d o kind y un puerto de la computadora reenviado al ingress), rendimiento se comporta como [instalado en una computadora](#on-one-computer): el primer servicio de cada aplicación responde en `http://<app>.localhost` en el mismo puerto, por HTTP simple, sin certificado, registro de DNS ni revisión desde afuera; y como GitHub no lo alcanza con un aviso web, le pregunta a GitHub por commits nuevos cada `POLL_INTERVAL` (1 minuto). Un servicio con `domain` propio se publica como en cualquier otro lugar. El [inicio rápido](../start/quickstart.md#on-a-cluster) tiene los comandos para k3d. Con `ingress.clusterIssuer` vacío, todas las aplicaciones se publican por HTTP simple, sea cual sea su dominio.

`postgres.bundled=false` con `postgres.existingSecret` (una llave `url`) usa su propia base de datos, y `buildkit.bundled=false` con `buildkit.address`, su propio BuildKit. `addons.enabled=false` deja fuera la identidad de administrador del clúster que necesitan los complementos. `secretsKey.existingSecret` nombra un Secret con una llave `llave` para el almacén sellado de secretos (`SECRETS_KEY_FILE`), que necesitan los [servidores propios](../guide/servidores.md#preparing-a-server). Cualquier otro ajuste va en `config` (vea [Configuración](../reference/config.md)), y los secretos opcionales (DNS, correo, IA, archivo de registros) se leen por nombre, como en `deploy/`. El chart instala una plataforma por clúster: sus objetos de todo el clúster tienen nombres fijos.

## En una computadora, sin Kubernetes (versión previa) {#on-one-computer}

`MODE=local` corre rendimiento en una computadora con containerd (nerdctl, el recomendado) o Docker, en un solo proceso: la interfaz y la API en `127.0.0.1:8080`, la integración continua y los agentes. En Linux, el instalador lo deja todo listo:

```bash
curl -fsSL https://rendimiento.ai/instalar | sh
```

Usa el motor que tiene la computadora (containerd, o Docker cuando su usuario puede usarlo), o instala containerd para su usuario, sin root (pregunta antes, y usa `sudo` una sola vez: `/usr/local`, `uidmap`, y un perfil de AppArmor para `rootlesskit` en Ubuntu reciente). Con cualquiera de los dos motores enciende el *linger* de su usuario, para que rendimiento siga corriendo aunque usted no haya entrado (un servidor al que se llega por SSH) y arranque con la computadora; cuando no puede, lo dice y cómo hacerlo después. Descarga el programa de la última versión (publicado para amd64 y arm64 con sus `SHA256SUMS`, que revisa) a `~/.local/bin`, y lo deja como servicio de su usuario (`systemctl --user status rendimiento`) que arranca con la computadora. No pregunta quién administra: termina abriendo la [página de configuración](#installing) con la ficha de configuración en su dirección (también la imprime cuando la terminal es suya), donde usted elige dónde vive su código y, al autorizarlo, regresa como primer administrador. Con una terminal pregunta antes dónde vive su código, solo para abrir la página en esa opción: GitHub, GitLab (su dirección, `https://gitlab.com` por omisión), Bitbucket o «Lo elijo en la página de configuración». `--forja github|gitlab|bitbucket` y `--gitlab <dirección>` (o `RENDIMIENTO_FORJA` y `RENDIMIENTO_GITLAB`) la contestan por adelantado:

```bash
curl -fsSL https://rendimiento.ai/instalar | sh -s -- --forja gitlab --gitlab https://git.example.com
```

Los guiones todavía pueden nombrar por adelantado a los primeros administradores con `RENDIMIENTO_ADMINS` (o con su nombre anterior, `RENDIMIENTO_GITHUB`), con los nombres de [Miembros](../guide/members.md#adding-someone): `ana` en GitHub, `ana@gitlab.com` o `ana@git.example.com`, `ana@bitbucket.org`, separados por comas. Van al `ALLOWED_USERS` del servicio, que solo cuenta mientras no haya miembros. `RENDIMIENTO_VERSION` y `RENDIMIENTO_SI=1` (sí a todas las preguntas, y ninguna pregunta sobre la forja) completan la lista. A mano, es:

```bash
MODE=local ./rendimiento
```

y luego `http://localhost:8080`, con la ficha de configuración de `~/.config/rendimiento/ficha-configuracion`.

Para quitarlo de la computadora:

```bash
curl -fsSL https://rendimiento.ai/instalar | sh -s -- --desinstalar
```

Detiene y quita el servicio, sus propios contenedores (`rendimiento-postgres`, `rendimiento-registro`, `rendimiento-buildkit`), los contenedores y redes de sus aplicaciones, y el programa. Luego muestra lo que queda de sus datos (sus volúmenes, el Postgres y el Redis de sus aplicaciones, las cachés y `DATA_DIR` con la llave de los secretos) y los borra solo si usted contesta que sí; `RENDIMIENTO_SI=1` nunca contesta esa pregunta, `RENDIMIENTO_BORRAR_DATOS=1` sí. Los datos que se quedan los retoma la siguiente instalación, y se anotan en `DATA_DIR/volumenes` para una desinstalación posterior. Solo toca lo que lleva los nombres o las etiquetas de rendimiento, y el motor de contenedores se queda.

La primera vez crea, en `DATA_DIR` (por omisión `~/.config/rendimiento`, que solo usted puede leer), la llave que sella sus secretos en Postgres, la contraseña de la base de datos y la ficha de configuración inicial. Arranca y mantiene dos contenedores propios: `rendimiento-postgres` (en `127.0.0.1:55433`) y `rendimiento-registro` (un registro de imágenes en `localhost:5000`, o el que ya responda ahí). Las construcciones usan BuildKit: el que instalan las herramientas de containerd (`containerd-rootless-setuptool.sh install-buildkit`) o, con Docker, un contenedor propio.

Cuando no lo necesita, rendimiento puede [dormirse](../guide/dormir.md): las aplicaciones y la CI se detienen, y despierta como estaba; **Apagar del todo** además lo detiene hasta que la computadora vuelva a prender.

Sus ajustes son variables de entorno, y el servicio lee las suyas de `DATA_DIR/env` (`~/.config/rendimiento/env`), un `NOMBRE=valor` por línea: el instalador hace ese archivo la primera vez y nunca lo vuelve a escribir, mientras que la unidad del servicio la escribe de nuevo cada vez que corre. Después de un cambio, `systemctl --user restart rendimiento`. La página **Entorno** (para los administradores de la plataforma) muestra el archivo y ese comando; [Ajustes](../reference/config.md#on-one-computer) tiene todas las variables.

Ninguna forja puede mandar avisos web a `localhost`, así que la aplicación de GitHub que crea la página de configuración no tiene ninguno, y una aplicación de GitLab o de Bitbucket tampoco (gitlab.com se niega a agregarlo): cada `POLL_INTERVAL` (1 minuto) rendimiento le pregunta a la forja de cada aplicación por sus ramas y corre la rama cuya punta cambió, como lo haría un push.

GitLab y Bitbucket funcionan en una computadora igual que en un clúster: la página de configuración muestra el URI de redirección que se copia en la aplicación OAuth (`http://localhost:8080/api/forjas/gitlab/callback`, o `/api/forjas/bitbucket/callback` para el consumidor OAuth del espacio de trabajo), y ahí se acepta una dirección `http://localhost` sin https, porque es su navegador el que la sigue: nada en internet tiene que llegar a la computadora. El instalador imprime la de la forja elegida.

Las versiones corren en la computadora con el **destino local**: cada servicio de una versión es un contenedor en la red propia de la aplicación, publicado en `127.0.0.1` y al que se llega por el proxy de rendimiento en **`http://<app>.localhost:8000`** (el primer servicio de la aplicación) o `http://<servicio>.<app>.localhost:8000` (`PROXY_LISTEN` lo cambia). Una versión nueva arranca junto a la que corre; cuando responde (su ruta `health`, o su puerto), el proxy pasa a ella y se quitan los contenedores viejos; una que nunca responde se quita y deja la que corría, como lo informa luego la verificación de la versión. Su puerto debe responder de verdad: una conexión que el puerto publicado acepta y cierra al instante (sin nada que escuche detrás) no cuenta. La falla dice por qué: dónde escucha el servicio dentro de su contenedor cuando no es su `port` (o solo en `127.0.0.1`), cuando busca Redis o Postgres en `localhost` (dentro de un contenedor, ese es el propio contenedor: use `REDIS_URL` o `DATABASE_URL`), y sus últimas líneas. Una aplicación que necesita Postgres o Redis recibe un contenedor de cada uno, con una contraseña creada una vez y sellada; sus secretos (Configuración → Secretos) también se sellan. Los contenedores arrancan de nuevo con la computadora. Un servicio llega a otro servicio de su aplicación **por su nombre**, como en el clúster: cada contenedor responde en la red de la aplicación al nombre de su servicio (su *hostname* con containerd, un alias de red con Docker), así que `http://api:8000` o un `proxy_pass http://wellness-api` de nginx funcionan sin cambios, y una necesidad inyecta esa dirección (`API_URL`). Postgres y Redis responden a `postgres` y `redis`. Después de un despliegue con más de un servicio, los contenedores nuevos arrancan otra vez una sola vez, para que ninguno se quede con una dirección de la versión vieja. Los servicios de otra aplicación no se alcanzan ahí. Todavía falta: los certificados del dominio propio de una aplicación y el túnel que la pone en internet; luego una aplicación nativa para cada sistema (la de Windows es [una versión previa](#on-windows)).

### En Windows (versión previa) {#on-windows}

**rendimiento para Windows** es una aplicación que prepara y cuida todo lo anterior en Windows 10 (versión 2004 o más nueva) o Windows 11, en una computadora con procesador Intel o AMD de 64 bits, sin Docker Desktop: rendimiento corre en una distribución pequeña de WSL2, solo para él, y la aplicación es su ventana. Descargue `rendimiento-windows-amd64.exe` de la [última versión](https://github.com/rendimiento-ai/rendimiento/releases/latest) y ábralo. Es un solo programa, todavía sin instalador: guárdelo donde quiera y ábralo de nuevo para volver.

!!! note "Todavía no está firmada"
    La primera vez, Windows SmartScreen la detiene con «Windows protegió su PC»: elija **Más información** y luego **Ejecutar de todas formas**. Para revisar antes la descarga, compare `Get-FileHash rendimiento-windows-amd64.exe` con su línea en las `SHA256SUMS` de la versión. La firma y un instalador vienen después.

La primera vez, un asistente hace lo que falta, paso por paso:

1. **WSL2.** Si Windows no lo tiene activo, el asistente lo activa: Windows pide el permiso de un administrador y luego reiniciar. Después abra la aplicación otra vez.
2. **La distribución.** Descarga el `rendimiento-wsl-amd64.tar.gz` de la última versión (unos 174 MB), lo revisa contra las `SHA256SUMS` de esa versión y lo importa como la distribución de WSL `rendimiento`. No toca las otras distribuciones que tenga.
3. **Arranque.** Justo después de importarla arranca rendimiento y mantiene despierta la distribución (WSL detiene la que no tiene nada conectado). No hay que nombrar a nadie antes: no se escribe ningún usuario.
4. **Configuración.** **Abrir la página de configuración** lleva la ventana a la [página de configuración](#installing) de rendimiento con la ficha de configuración ya en la mano, donde usted elige dónde vive su código (GitHub, GitLab o Bitbucket) y, al autorizarlo, regresa como primer administrador. GitHub crea la aplicación de rendimiento con un clic. Para GitLab o Bitbucket, cree la aplicación OAuth en su navegador (la ventana no tiene barra de direcciones; la página de configuración muestra el URI de redirección, uno `http://localhost:8080` sin https, que las dos aceptan) y pegue su identificador y su secreto en la ventana.

Cuando un paso no puede seguir, el asistente dice por qué y qué hacer: la virtualización apagada en el BIOS/UEFI de la computadora (`HCS_E_HYPERV_NOT_INSTALLED`, `ERROR_NOT_SUPPORTED`), una descarga que no coincide con su suma de verificación, o un reloj mal puesto, que hace que GitHub rechace la firma de rendimiento. El primero y el último se explican [abajo](#on-windows-by-hand).

Desde entonces la aplicación es una ventana propia que muestra rendimiento (`http://localhost:8080`) y un icono junto al reloj. Sus aplicaciones responden en `http://<app>.localhost:8000`, como en Linux. Al cerrar la ventana el icono se queda ahí, con este menú:

- **Abrir**: la ventana otra vez.
- **Volver al inicio**: saca la ventana del sitio donde se haya quedado (el inicio de sesión de una forja, por ejemplo) y la regresa al asistente, o a rendimiento cuando ya todo está listo.
- **Abrir en el navegador**: rendimiento en su navegador.
- **Dormir**: detiene la distribución, y con ella sus aplicaciones, las construcciones y la memoria que ocupaba. Los datos se quedan. **Despertar** la arranca de nuevo.
- **Salir**: cierra la aplicación; sin nada que la mantenga despierta, WSL detiene la distribución poco después.

La ventana tiene su propio menú, **Navegar**, para las páginas que no son de rendimiento (las de la forja, y aquellas a las que esta lo manda para iniciar sesión): **Atrás** va a la página anterior, como en un navegador, y **Volver al inicio** hace lo mismo que en el menú del icono.

Dónde queda cada cosa:

- el programa, donde usted lo guardó;
- `%LOCALAPPDATA%\rendimiento`: el disco de la distribución (rendimiento, sus aplicaciones y sus datos) y lo que descargó la aplicación;
- dentro de la distribución (`wsl -d rendimiento`): sus ajustes en `/etc/rendimiento/env` (un `NOMBRE=valor` por línea; después de un cambio, `wsl -d rendimiento -- systemctl restart rendimiento`; vea [Ajustes](../reference/config.md#on-one-computer)), y la llave de los secretos y la ficha de configuración en `/root/.config/rendimiento`.

Todavía falta: un instalador, la firma, que se actualice sola, desinstalarla, que arranque con Windows y las computadoras con procesador ARM. Para quitarla hoy, elija **Salir**, borre el programa y, en PowerShell:

```powershell
wsl --unregister rendimiento                          # la distribución, con todos sus datos
Remove-Item -Recurse $env:LOCALAPPDATA\rendimiento    # lo que descargó la aplicación
```

### En Windows, a mano {#on-windows-by-hand}

Los mismos pasos, para quien prefiera darlos. La distribución es el `rendimiento-wsl-amd64.tar.gz` de cada versión: Debian con systemd, containerd, BuildKit y rendimiento en `MODE=local`, construida desde `instalar/wsl`. En PowerShell:

```powershell
wsl --install --no-distribution   # solo si WSL aún no está activo; puede pedir reiniciar
curl.exe -LO https://github.com/rendimiento-ai/rendimiento/releases/latest/download/rendimiento-wsl-amd64.tar.gz
wsl --import rendimiento $env:LOCALAPPDATA\rendimiento rendimiento-wsl-amd64.tar.gz
```

No hay que nombrar a nadie antes. Arránquela (`wsl -d rendimiento`, y deje esa ventana abierta) y, cuando `http://localhost:8080` responda, lea la ficha de configuración con `wsl -d rendimiento -- cat /root/.config/rendimiento/ficha-configuracion`. Abra `http://localhost:8080`, péguela y elija dónde vive su código: quien lo autorice ahí queda como primer administrador. Para nombrar administradores por adelantado (`ana`, `ana@gitlab.com`, `ana@bitbucket.org`), escriba `ALLOWED_USERS=...` en `/etc/rendimiento/env` y luego `wsl -d rendimiento -- systemctl restart rendimiento`. Sus aplicaciones responden en `http://<app>.localhost:8000`, como en Linux. No toca las otras distribuciones que tenga. WSL detiene una distribución cuando ningún `wsl.exe` está conectado a ella, así que deje abierta una ventana con `wsl -d rendimiento` mientras la usa (la aplicación lo hace por usted). `wsl --unregister rendimiento` la quita con todos sus datos.

Si `wsl --import` falla con `HCS_E_HYPERV_NOT_INSTALLED` o `ERROR_NOT_SUPPORTED`, WSL2 todavía no puede arrancar su máquina virtual: reinicie Windows después de `wsl --install --no-distribution` (sus componentes solo funcionan después de reiniciar) y revise que la virtualización esté encendida (Administrador de tareas → Rendimiento → CPU dice «Virtualización: Habilitado»; si no, encienda SVM Mode en AMD o Intel Virtualization Technology en Intel, en el BIOS/UEFI de la computadora).

Si GitHub contesta «Bad credentials» al configurar o al agregar una aplicación, revise el reloj: GitHub rechaza la firma de la aplicación cuando el reloj de la computadora está mal por más de un minuto, y rendimiento dice por cuánto. En Windows, active «Establecer la hora automáticamente» con su zona horaria (Configuración → Hora e idioma), presione «Sincronizar ahora» y luego `wsl --shutdown`. En una computadora que también arranca Linux, los dos pueden guardar el reloj de la tarjeta madre de forma distinta (Linux en UTC, Windows en hora local); `timedatectl set-local-rtc 1` en Linux los pone de acuerdo.

## rendimiento se construye a sí mismo {#rendimiento-builds-itself}

El repositorio de rendimiento está incorporado como cualquier aplicación. Su `rendimiento.yaml` tiene el libro (`docs`, un servicio) y la imagen de la plataforma (`builds: platform`), así que cada envío corre:

- `platform:test`: `hack/ci-test.sh` con `CI_PARTE=resto` (generar, vet y las pruebas de Go salvo las de la API y la plataforma, con un Postgres desechable; luego el envtest de `internal/controller`, solo, y el módulo de la aplicación de Windows, `escritorio/`) en `golang`, con una caché que se conserva;
- `pruebas-api:task` y `pruebas-plataforma:task`: el mismo script con `CI_PARTE=api` y `CI_PARTE=plataforma`, los dos paquetes más largos, cada uno con su Postgres, al mismo tiempo en otros nodos;
- `interfaz-en:task` e `interfaz-es:task`: las pruebas en el navegador en inglés y en español, al mismo tiempo, cada una con su servidor de prueba y su base de datos;
- `platform:build`: el Dockerfile, que además revisa los tipos y las traducciones de la interfaz, publicado como `<registro>/rendimiento-ai-platform:<confirmación>`.

Las solicitudes de incorporación reciben la misma comprobación, sin versión. En la rama principal, el resumen (digest) de la imagen se guarda con la versión, junto al del libro.

### Saber que salió una versión nueva {#knowing-a-new-version-is-published}

Una vez al día rendimiento pregunta a GitHub qué versión está publicada. Los administradores de la plataforma (y nadie más) la ven en una tarjeta **Versión** de la página Entorno (en sus **Actualizaciones**, en un clúster), y la campana avisa cuando hay una más nueva. La tarjeta dice la versión que corre, la más nueva con las primeras líneas de sus notas, si solo trae **arreglos** (0.2.0 → 0.2.1) o **funciones nuevas** (0.3.0), y si está **firmada**. En una **computadora** (Linux, y la distribución de WSL en Windows), **Actualizar** la instala: rendimiento baja la versión, revisa que su `SHA256SUMS` esté firmado con la llave de rendimiento y que la suma del programa sea la que aparece ahí (una versión sin firma nunca se instala), guarda el programa que corre como el anterior, pone el nuevo en su lugar y se reinicia por su servicio; sus aplicaciones siguen corriendo mientras tanto. Si la versión nueva no logra arrancar tres veces antes de mantenerse arriba dos minutos, rendimiento regresa sola a la anterior y la tarjeta lo dice. **Regresar** vuelve a poner la versión anterior, siempre una más baja. En Windows, la ventana sigue al rendimiento que lleva dentro: cada 10 minutos pregunta la versión de adentro (rendimiento solo se la dice a esta computadora), y cuando la de adentro es más nueva baja su propio programa de esa versión, revisa su firma y su suma de la misma manera y lo pone en su lugar; la ventana nueva se abre la próxima vez. Con **Instalar sola las versiones de arreglos** encendido (viene apagado), una computadora revisa cada hora e instala una versión con la misma versión mayor y menor (0.2.0 → 0.2.1) si está firmada; una con funciones nuevas (0.3.0) espera un clic, y una que ya no se mantuvo arriba aquí nunca se vuelve a instalar sola. En un clúster instalado con el chart, la tarjeta muestra el comando `helm upgrade`. Un clúster que construye rendimiento él mismo muestra su versión una sola vez, en la cabeza de la página Entorno y en su cifra Plataforma (abajo).

### Actualizar desde la página Entorno {#updating-from-the-environment-page}

Con `SELF_APP` puesto en el nombre de la aplicación con la que está incorporado el repositorio de rendimiento, la plataforma sabe cuál de esas versiones ejecuta (por el resumen de la imagen de su pod). Cuando la versión más reciente tiene otra imagen, el enlace **Entorno** muestra *nueva* y la página Entorno tiene un botón **Actualizar a la n.º …** en **Actualizaciones**, el único; a su lado, la versión que corre, la más nueva y un enlace a las versiones. El botón vuelve a buscar cuando lo presiona, y su pregunta dice qué versión instalará. Cuando cambiaron los manifiestos de la plataforma, un aviso ahí dice que hace falta `make deploy` y qué archivos cambiaron. Sustituye los pasos de arriba para una versión que pasó sus comprobaciones:

1. el botón apunta los Deployments de la plataforma (`SERVICES`) a la imagen de la versión, fijada por su resumen (`<registro>/rendimiento-ai-platform@sha256:…`), y anota en la plantilla del pod la versión y quién lo presionó;
2. cada Deployment se renueva como arriba (la versión anterior trabaja hasta que la nueva está lista) y los procesos nuevos aplican sus migraciones;
3. la página espera a que responda la versión nueva y luego se recarga.

`make deploy` conserva esa imagen (`hack/keep-image.sh` pone el resumen en ejecución en lugar del de la capa privada), así que cambiar la configuración no regresa la plataforma a `:latest`. Sigue siendo la forma de llevar al clúster los cambios de `deploy/` y de la capa privada; el botón solo cambia la imagen. Para saber cuándo hace falta, `make deploy` anota el commit que aplicó (la anotación `rendimiento.ai/manifests` del Deployment), y la página Entorno lo compara con la versión más nueva: si entre los dos cambió un archivo YAML de `deploy/`, como un CRD o los permisos, dice **Hace falta make deploy** y lista los archivos, antes de actualizar y hasta que lo ejecute. Los cambios de su capa privada los aplica usted; la página no los ve.

!!! warning "Si la versión nueva no arranca"
    La versión anterior sigue atendiendo: una versión que nunca queda lista deja detenida la actualización, no la plataforma caída. Regrese con `kubectl -n rendimiento-system rollout undo deploy/<nombre>` en cada servicio detenido.

Para regresar a una imagen construida a mano: `kubectl -n rendimiento-system set image deploy --all rendimiento=registry.example.lan:5000/rendimiento:latest`.

Sin internet, o con `NADA_EXTERNO=1`, una versión llega en cambio como un paquete firmado, que se importa en la misma página: [Actualizar sin internet](importar.md). Su botón hace lo mismo que este, con o sin `SELF_APP`.

!!! note "De un Deployment a tres"
    Una plataforma que corría como un solo Deployment pasa a tres en dos pasos, en este orden: **Actualizar** a una versión que conoce `ROLE` (todavía corre todo en un proceso) y luego `make deploy`, que agrega `rendimiento-control` y `rendimiento-worker` con la imagen que está corriendo y convierte `rendimiento` en la API. Al revés, los Deployments nuevos arrancarían una imagen que no conoce su función.

!!! note "Un campo que la plataforma en marcha no conoce"
    La plataforma lee `rendimiento.yaml` de forma estricta. Un cambio que le agrega un campo (como `builds:`) debe publicarse **antes** de enviar la confirmación que lo usa; si no, la ejecución de ese envío no puede leer su propio spec.

### Capacidad {#capacity}

La sección **Capacidad** de [Infraestructura](../start/tour.md#infrastructure) muestra el procesador y la memoria de cada nodo dos veces: **en uso** (del servidor de métricas) y **reservada**, lo que piden sus pods. El planificador pone un pod nuevo solo donde lo que pide cabe en lo no reservado, aunque el nodo use poco de verdad; por eso una prueba que pide dos núcleos espera en un nodo ocupado al 15 % pero reservado al 94 %.

Los administradores de la plataforma cambian, sin redesplegar (cada proceso lo sigue en unos 15 segundos):

- **corre ejecuciones**, por nodo: los pasos de las ejecuciones solo van a los nodos que las corren, y las imágenes también: un demonio de BuildKit en un nodo apagado no construye nada mientras haya otro (la imagen se construye en otro demonio, con la caché que guarda en el registro). Los nodos en `BUILD_EXCLUDE_NODES` siempre quedan apagados.
- **Ejecuciones a la vez** y **Ejecuciones de una aplicación a la vez**: reemplazan `PARALLEL_RUNS` y `RUNS_PER_APP` (vacío los conserva), hasta 8. Los despliegues de una aplicación siguen de uno en uno.
- **Cachés de cada prueba**: cuántas cachés conserva una prueba con `cache: true` (2 si queda vacío, hasta 6). La prueba de una ejecución toma la primera que ninguna otra esté usando, así que esa cantidad de ejecuciones prueban a la vez sin esperar una caché. Cada una se crea la primera vez que hace falta; al bajar el número, las que sobran quedan sin uso hasta que se borre su aplicación.
- **Entregas esperándolo, por app**: cuántos encargos entregados de una app pueden esperar a una persona antes de que los agentes dejen de tomar encargos de esa app (5 si se deja vacío, -1 para ninguno); vea [Para integrar](../guide/agents.md#ready-to-merge).
- **Un nodo está ocupado desde (%)**: cada 15 segundos la plataforma mide la CPU y la memoria de cada nodo, reservadas y en uso; uno en ese porcentaje o más (85 si no se cambia) dice *ocupado*, y los pasos nuevos van a los otros nodos cuando alguno tiene lugar para ellos. Lo reservado de un pod se cuenta como lo cuenta el programador de Kubernetes, con sus contenedores init y sus sidecars, y un paso recién puesto en un nodo cuenta ahí de inmediato, no hasta la siguiente medición, para que los pasos de esos 15 segundos no se vayan todos al único nodo que parecía libre. Es una preferencia, no una regla: un paso creado cuando casi todos los nodos están ocupados sí va a uno ocupado en cuanto cabe ahí, en vez de esperar al único nodo que quedó, donde quizá nunca quepa. Los demonios de BuildKit en nodos ocupados se dejan de lado mientras haya otro listo. Con 100 se apaga.
- **CPU máxima que reserva un paso**: baja lo que pide el pod de cualquier paso, para que quepa en nodos ocupados; sin límite de CPU, aun así usa los núcleos libres que encuentre. Vacío: lo que pida `resources` de cada aplicación.

Nada cambia hasta **Guardar**: mientras haya cambios, la sección los enumera bajo *Sin guardar todavía* (un nodo que deja de correr ejecuciones, cada número de → a), y el navegador pregunta antes de salir de la página o recargarla con ellos.

**Sugerir**, debajo de esto, lee las últimas dos semanas y propone cambios, cada uno con sus números. No cambia nada hasta que un administrador aplica uno (**Aplicar**) o todos (**Aplicar las N**), y eso se guarda como cualquier cambio de aquí:

- **Que un nodo ya no corra ejecuciones** cuando sus pasos fallan por el nodo y no por el código (un clonado que no pudo correr, un pod que nunca empezó, su kubelet que no responde, un desalojo por disco o memoria) al menos el 5% de las veces y tres veces más que en los demás nodos; o cuando falla el doble de pasos que los demás con las mismas aplicaciones, lo que suele querer decir que es demasiado lento para sus pruebas. Un nodo necesita 20 pasos para contar.
- **Ejecuciones a la vez**: no más de las que caben en los núcleos libres de los nodos que corren ejecuciones (bajo el límite de ocupado, menos lo que reservan otros pods), según cuántos pasos tiene una ejecución a la vez en su momento más lleno (la mediana) por la CPU que reserva cada paso; y no más del número a partir del cual las ejecuciones fallan el doble por el clúster. **Ejecuciones de una aplicación a la vez** baja con ellas si es mayor.
- **CPU máxima que reserva un paso**: una cuarta parte menos cuando al menos 3 pasos esperaron 45 minutos un lugar y nunca empezaron; una cuarta parte más cuando al menos 3 se quedaron sin tiempo.
- **Un nodo está ocupado desde (%)**: 10 puntos menos cuando al menos 2 pasos fueron desalojados o se quedaron sin memoria.

Un nodo reservado para otro trabajo, como uno que sirve un modelo de lenguaje y necesita su memoria, puede quedarse fuera de la CI para siempre, con una etiqueta y no con su nombre, para que la regla siga a la máquina: `kubectl label node <nodo> rendimiento.ai/construye=no` (o el `node-label` de su agente de k3s). Ningún paso de ninguna ejecución va ahí, su demonio de BuildKit no construye nada y no cuenta para lo ocupado. Sus aplicaciones siguen corriendo ahí como antes. La etiqueta cuenta a más tardar 30 segundos después de ponerla o quitarla, sin reiniciar la plataforma. `rendimiento.ai/construye=si` es lo contrario: un nodo que prefiere la CI, como un nodo «a ratos».

**A dónde va el pod de un paso: la taquilla.** Un paso no crea su pod hasta que algún nodo tiene lugar para él. La plataforma ve todos los nodos a los que puede ir el pod (sus marcas, etiquetas y afinidad, los nodos que reciben ejecuciones), cuenta lo que piden los pods de ahí más el lugar que ya apartó para pasos que todavía no se colocan, y fija el pod en el nodo que prefiere con más lugar, así los pasos que arrancan en el mismo segundo no escogen todos el mismo nodo. Si ninguno tiene lugar, el paso espera en la fila sin pod: mientras, devuelve su lugar entre los `MAX_PARALLEL_STEPS`, su espera de arranque sigue corriendo (`STEP_START_WAIT`) y su registro dice qué pide y dónde hay más libre, como `waiting for room: it asks for 2 of CPU and 1Gi of memory; the most free is 1900m on worker2`. Cuando un paso termina, entra el siguiente que quepa. Tras tres minutos, cada paso anterior protege espacio en un nodo compatible. Se prefiere uno donde quepa ahora o cuando terminen los trabajos de integración en curso. Los pasos posteriores pueden aprovechar lo que sobre ahí y en los demás nodos. Al elegir el paso verá las restricciones y la CPU y memoria disponibles en la última revisión. Un paso que se cancela mientras espera (a mano, o porque falló otro paso de su ejecución) sale de la fila en ese momento, sin esperar un lugar entre los `MAX_PARALLEL_STEPS`. Un pod que no cabría en ningún nodo ni vacío se crea de todos modos, para que el planificador diga por qué. La taquilla lee los nodos y los pods de informers (un watch de cada uno, guardado en memoria con solo lo que cuenta) en vez de listar todo el clúster en cada vistazo, lo que el almacén de datos de k3s resentía en ráfagas de pasos; hasta que se sincronizan, o mientras la plataforma no tenga permiso de vigilar los nodos (`make deploy` se lo da), lista como antes.

### La página Entorno {#the-environment-page}

En un clúster, la página Entorno dice primero cómo va todo (*Todo en marcha*, *En marcha, con avisos* o *Algo está caído*) y cuántos nodos responden. Sus secciones tienen su propia dirección (`/environment?parte=…`):

- **Estado**: los nodos listos, las aplicaciones en línea, la versión de la plataforma, y cuántas cosas están caídas (una revisión obligatoria que falla, un nodo que no está listo) y cuántos avisos hay (una revisión opcional, una carga de trabajo o un certificado con fallas, un nodo con la memoria casi llena). Abajo, una franja por cada uno, con su acción: **Cambiarla** para la ficha de Cloudflare, **Ver** para abrir su conexión o mostrar cómo arreglarlo.
- **La calle de los nodos**, en Estado: cada nodo es una casita. Sus ventanas encendidas son el procesador, echa humo cuando está ocupado, un farolito dice si está listo y el nodo que manda tiene reloj. Al presionar uno se ven su procesador, su memoria y sus pasos e imágenes de hoy; **Inspeccionar el nodo** abre su página en Infraestructura, con el resto de su historia.
- **Actualizaciones**: [actualizar la plataforma](#updating-from-the-environment-page) o [importar una versión](importar.md).
- **Conexiones**: dónde vive el código, DNS, certificados, correo, la construcción, el registro de imágenes, los respaldos y la IA, cada una con su estado. Al presionar una se abre: el DNS dinámico, el correo de prueba, las forjas, sus revisiones y **Cambiar su llave**.
- **Respaldos**: los [ensayos de restauración](../guide/reliability.md) y a dónde van las copias.
- **Ajustes**, para los administradores: las llaves, los ajustes en vivo, las [trampas](../architecture/security.md#honeytokens) y el [espejo de OSV](espejo-osv.md).

Los nodos uno por uno, la [Capacidad](#capacity), sus servidores propios, el agente de la infraestructura y [lo que sale de aquí](#what-leaves-here) están en la página Infraestructura. Las animaciones se detienen cuando el dispositivo pide menos movimiento.

### Los certificados del clúster {#cluster-certificates}

k3s emite sus propios certificados por 365 días: el del servidor de la API y el certificado de cliente de quien administra, que va en el kubeconfig. Cuando vencen, `kubectl` responde *You must be logged in to the server (the server has asked for the client to provide credentials)*. **Certificados del clúster**, en Entorno → **Todas las revisiones** (en Clúster), dice cuándo vencen: la plataforma lee la fecha del certificado del servidor de la API con un saludo TLS que confía en la CA del clúster. El certificado del kubeconfig no se ve desde dentro del clúster, pero k3s los emite y los renueva juntos, así que esa fecha vale por los dos. También muestra los avisos que k3s deja en un nodo (`CertificateExpirationWarning`) cuando a cualquiera de sus certificados, el del kubeconfig incluido, le falta poco para vencer, mientras Kubernetes los conserva.

En k3s la revisión pide atención 120 días antes de la fecha, cuando reiniciar k3s ya los renueva, y es urgente desde 30 días antes o una vez vencidos. Las demás distribuciones reciben su aviso a 90 días y solo la fecha, sin los pasos de k3s. Su **Ver** (o el **+** de su renglón) muestra los pasos:

1. En el nodo del plano de control, vea las fechas: `sudo k3s certificate check --output table`.
2. Renuévelos. k3s renueva los certificados a los que les quedan menos de 120 días (90 antes de sus versiones de mayo de 2025) cada vez que arranca: `sudo systemctl restart k3s`. Para renovarlos todos ya: `sudo systemctl stop k3s && sudo k3s certificate rotate && sudo systemctl start k3s`.
3. Vuelva a copiar el kubeconfig: `sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/config && chmod 600 ~/.kube/config`.
4. En otra computadora, copie ese archivo y cambie `127.0.0.1` por la dirección del nodo del plano de control.

Una vez vencido el certificado del propio servidor de la API, puede que los pods de la plataforma tampoco lleguen al clúster, y que la página no cargue para decirlo: renuévelos antes de la fecha.

### Lo que sale de aquí {#what-leaves-here}

«Autoalojado» solo es cierto si nada sale sin que usted lo sepa. En **Infraestructura → Red y servicios**, para los administradores, **Lo que sale de aquí** muestra todo con lo que habla la plataforma, un renglón por cosa: la forja y el inicio de sesión, la IA (un modelo local, Anthropic), el correo (Resend), el DNS y los certificados (Cloudflare), las [señales de vida](../guide/senales.md), la consulta de versiones nuevas, las fuentes de la web, el archivo de registros, la telemetría y las visitas. Cada renglón dice a dónde va, el ajuste que lo cambia, un enlace a su página en este libro y su estado:

- **Local**: dentro del clúster o de su red. Un host cuenta como local cuando es una dirección en un rango privado, de bucle local, de enlace local o compartido (100.64.0.0/10, el de Tailscale), un nombre sin punto o que termina en `.svc`, `.cluster.local`, `.local`, `.lan`, `.internal`, `.home.arpa` o `.localhost`, o un nombre cuyas direcciones son todas privadas. Todo lo demás, y un nombre que no resuelve, es **externo**.
- **Apagado**: apagado a propósito (`SENALES=off`).
- **Rechazado**: está fuera, y no se usa por [`NADA_EXTERNO=1`](sin-nada-externo.md).
- **Sin configurar**: no sale nada por él.

**Probar qué sale** no se fía solo de los ajustes. Corre un pod corto en el espacio de nombres de los builds, sin identidad, sin root y sin capacidades, como el sandbox del agente de código, así que se topa con la misma política de red. Intenta llegar por HTTPS a cada destino configurado y a una lista fija de destinos conocidos (rendimiento.ai, api.github.com, api.anthropic.com, fonts.googleapis.com, registry-1.docker.io, registry.npmjs.org, proxy.golang.org…), y dice cuáles respondieron y desde qué nodo. Un destino que respondió es uno al que podría llegar un build o un agente. Uno local que no responde es la política de red haciendo su trabajo.

Los agentes leen lo mismo con `externos_leer` (con el permiso de ver la plataforma; solo las llaves de la organización principal). Para arrancar sin nada de fuera y negarse a usarlo, vea [Sin nada externo](sin-nada-externo.md). Una forja propia es un [GitLab](../guide/gitlab.md) o un [Forgejo o Gitea](../guide/forgejo.md), y quien no tiene una entra con su propio [proveedor de OpenID Connect o directorio LDAP](../guide/sso.md).

### El agente de la infraestructura {#the-infrastructure-agent}

En **Infraestructura → Nodos**, abajo de los nodos, **Lo que ve el agente de la infraestructura**. Cada hora, y cuando un administrador presiona **Mirar ahora**, lee lo que esta instalación tenga: los nodos y la presión que dice el kubelet, su memoria (con metrics-server), sus discos raíz (con node-exporter en la base de métricas de `METRICS_URL`), los pods del grupo de BuildKit (detrás de `BUILDKIT_ADDR` y `BUILDKIT_POOL`) y los pasos de la CI en cada nodo esta semana. Lo que no puede leer se queda fuera, y la página lo dice. No usa IA: sus reglas son fijas y no cuestan nada.

Cada cosa que ve es una tarjeta con lo que vio, por qué importa y, cuando la hay, la acción que haría:

| Lo que ve | Por qué importa | Su acción |
| --- | --- | --- |
| Un demonio de BuildKit en CrashLoopBackOff, o sin estar listo 10 minutos, en un nodo listo | sus construcciones van a los otros demonios, y sus imágenes esperan | **Reiniciarlo**: borra su pod, y su StatefulSet lo vuelve a hacer. Es seguro: su caché se queda en su volumen |
| La memoria al 90 % o más, y los pasos de la CI ahí 3 veces los de los otros (por mediana, con 5 pasos o más en cada uno) | la CI va lenta ahí y le quita memoria a lo demás | **Ponerle la etiqueta** `rendimiento.ai/construye=no`, así la CI va a otro lado. Nunca solo |
| Un disco raíz con menos del porcentaje con que empieza la [limpieza de las cachés de CI](#ci-caches) (20 % libre) | se está llenando: todavía hay tiempo | ninguna propia: un enlace al disco y las cachés del nodo, para limpiar ahí |
| Un disco raíz con menos del 15 % libre | el kubelet empieza a borrar imágenes, las construcciones pierden su caché tibia y un nodo «a ratos» ya no recibe pruebas con caché | el mismo enlace |
| Un nodo que no está listo (que no sea «a ratos») | sus pods no corren | ninguna: revise que esté prendido |
| DiskPressure, MemoryPressure o PIDPressure | no recibe pods nuevos y puede sacar algunos | ninguna |

Un disco con poco espacio es una sola tarjeta, no dos: el aviso se convierte en la otra si se sigue llenando, y se cierra cuando el disco queda 2 puntos arriba del porcentaje con que avisa, así que uno que está en el borde no avisa una y otra vez. También espera en *Para usted*, en la portada de la Ruta, a los administradores de la plataforma y en todos los modos: qué nodo, cuánto queda y qué hacer. **No por ahora**, en su tarjeta, lo deja para después un día.

Lo que puede hacer es uno de tres modos, que escoge un administrador:

- **Solo mirar**: dice qué haría, y no hace nada.
- **Recomendar y pedir permiso** (el de omisión): cada acción espera el permiso de un administrador, en su tarjeta o desde *Para usted*, en la portada de la Ruta. **No por ahora** la deja para después un día.
- **Arreglar lo seguro solo**: reinicia por su cuenta un demonio de BuildKit atorado; la etiqueta sigue esperando un permiso.

**Lo que ya hizo** muestra cada acción, si la hizo solo o con permiso de quién, y cómo salió. Una tarjeta se cierra sola cuando la siguiente mirada ya no la ve. Nunca nombra un nodo en sus reglas: lo que lee y lo que hace va por etiquetas y ajustes que cualquier clúster tiene.

### Llaves y ajustes {#keys-and-settings}

**Llaves y ajustes** (`/environment/llaves`, solo administradores) muestra cada llave con la que rendimiento habla con otros servicios: para qué es, cuándo vence (*Vence en 21 días*, o *No vence*) y cuándo se cambió aquí. Nunca su valor.

Cinco llaves se cambian aquí, y cada una **se prueba antes de guardarse**:

| Llave | La prueba | Dónde se guarda |
|---|---|---|
| Ficha de Cloudflare | Cloudflare la acepta y dice hasta cuándo (`/user/tokens/verify`); ve todas las zonas donde están las aplicaciones y `DNS_ZONE`; crea y borra un registro TXT `_rendimiento-prueba` en `DNS_ZONE` | `rendimiento-dns` (`CLOUDFLARE_API_TOKEN`), y el secreto del resolvedor DNS-01 del `CLUSTER_ISSUER` (su `apiTokenSecretRef`, en `CERT_MANAGER_NAMESPACE`) |
| Correo (Resend) | Resend la acepta (pidiendo sus dominios, lo que no envía nada), y su cuenta tiene el dominio de `NOTIFY_EMAIL_FROM`; un correo de prueba solo si se pide | `rendimiento-notify` (`RESEND_API_KEY`) |
| IA de la plataforma | Anthropic responde con ella para `AI_PLATFORM_MODEL` | `rendimiento-ia` (`AI_PLATFORM_KEY`) |
| Archivo de registros (S3): el identificador y el secreto de una llave de acceso | el archivo en `LOG_ARCHIVE_ENDPOINT` la acepta; la cubeta `LOG_ARCHIVE_BUCKET` existe; escribe un objeto pequeño bajo `_rendimiento-prueba/`, lo vuelve a leer y lo borra (el archivo borra los registros viejos con la misma llave) | `rendimiento-logs` (`LOG_ARCHIVE_ACCESS_KEY` y `LOG_ARCHIVE_SECRET_KEY`, juntos) |
| Visitas (Umami): un nombre de usuario y una contraseña | Umami en `UMAMI_URL` deja entrar al usuario; ve al menos un sitio web (basta un usuario de solo lectura) | `rendimiento-umami` (`UMAMI_USERNAME` y `UMAMI_PASSWORD`, juntos) |

Si algún paso falla, **no se guarda nada** y la página dice qué paso y por qué (*No ve example.org: agréguela en «Zone Resources»*); la llave anterior sigue funcionando. Cuando pasan todos, la llave se escribe en los dos secretos o en ninguno, y la plataforma la usa **sin reiniciar**: el proceso que la guardó, al momento; cada uno de los demás, en menos de 15 segundos (ve en la base de datos la versión nueva de la llave y vuelve a leer su secreto). cert-manager lee su secreto cada vez, así que los certificados también la siguen. La base de datos y la bitácora guardan qué llave, quién la cambió, cuándo y cuándo vence; el valor solo está en sus secretos. De una ficha de Cloudflare que vence se avisa 30 días antes, en *Lo que necesita de usted*.

Una llave se cambia aquí solo donde la plataforma ya usa su servicio: Cloudflare, el correo, el archivo de registros (`LOG_ARCHIVE_ENDPOINT`) y Umami (`UMAMI_URL`) se configuran al instalar (Helm, o los secretos de arriba); la llave de IA puede empezar aquí. Su secreto ya debe existir: la plataforma puede actualizar sus propios secretos, no crearlos.

Los **respaldos fuera de casa (R2)** aparecen en la lista, marcados *Fuera de rendimiento*, y no se cambian aquí: un trabajo fuera de la plataforma (un CronJob de rclone en su propio espacio de nombres, con su propio secreto) copia la cubeta de respaldos a R2, y rendimiento no escribe secretos que no son suyos. Cambie esa llave donde está configurado ese trabajo.

#### Ajustes que se prueban antes de cambiar {#settings-tested-first}

Seis ajustes que la plataforma lee al arrancar también se cambian aquí, cada uno después de su **prueba de conexión**. Escoja uno, escriba el valor nuevo junto al de ahora y oprima **Probar la conexión**: todavía no cambia nada. Solo cuando pasan todos los pasos se habilita **Cambiar**, para esos mismos valores, durante 15 minutos; antes, la página dice qué pasa con lo que ya existe.

| Ajuste | La prueba | Qué pasa con lo que existe |
|---|---|---|
| Registro de imágenes (`REGISTRY`) | responde la API del registro (`/v2/`); BuildKit le sube una imagen de prueba diminuta (`rendimiento-prueba`, `FROM scratch`); un pod en cada nodo listo y no acordonado la baja; se borra la imagen de prueba (un registro que no permite borrar la conserva, unos cuantos bytes) | las aplicaciones siguen con sus imágenes; las construcciones nuevas van al registro nuevo, al principio sin caché |
| Zona y destino del DNS (`DNS_ZONE`, `DNS_TARGET`) | la ficha de Cloudflare en uso ve la zona y crea y borra en ella un registro de prueba; el destino es una IP, se resuelve, o es `auto` | los registros apuntan al destino nuevo en su siguiente revisión |
| Emisor de certificados (`CLUSTER_ISSUER`) | el ClusterIssuer existe y cert-manager dice que está listo | el emisor nuevo renueva los certificados |
| Almacenamiento (`STORAGE_CLASS`) | la StorageClass existe; un volumen de prueba de 64 MiB se liga (con un pod que lo usa cuando la clase espera uno), y luego se borran los dos | los volúmenes que existen conservan su clase (no puede cambiar); los nuevos usan la nueva |
| Entrada (`INGRESS_CLASS`) | la IngressClass existe, y corre un pod listo de su controlador | la entrada de cada aplicación pasa al controlador nuevo |
| Dirección pública (`BASE_URL`) | se resuelve, y responde por HTTPS, con un certificado válido, como **esta** plataforma (firma un número único con una llave que solo tienen sus procesos, en `/api/identidad`), para que un error de dedo no deje fuera a nadie | cámbiela también en las aplicaciones de las forjas (inicio de sesión y avisos web) |

Los pods y el volumen de la prueba corren en el espacio de nombres de las construcciones, y se van al terminar. Si un paso falla, no se guarda nada y la página dice qué paso y por qué (*1 de 2 nodos la bajaron; no node-b (http: server gave HTTP response to HTTPS client)*).

Un cambio se guarda como ajuste de la plataforma que **gana sobre el valor del ConfigMap**, y los Deployments de la plataforma (`SERVICES`) se reinician de inmediato para leerlo, el que responde al final: un minuto o dos, y una ejecución en curso quizá tenga que volver a correr. La página muestra quién lo cambió y cuándo, y **Volver al valor del ConfigMap** lo olvida (otro reinicio). Si no se puede llegar a la página, arranque la plataforma con `TESTED_SETTINGS=ignore` en su ConfigMap: entonces usa solo los valores del ConfigMap.

La base de datos, la llave de los secretos, el modo y el papel se cambian solo con Helm: sin ellos la plataforma no arranca.

## El lado de las construcciones {#the-build-side}

| Qué | De dónde viene |
|---|---|
| Demonios de BuildKit | el complemento `buildkit` (`example/gitops/buildkit/`): un StatefulSet con un demonio por nodo trabajador, y uno en un [nodo «a ratos»](#nodes-a-ratos) |
| Imagen de la herramienta de Railpack | `make railpack-image` desde `deploy/railpack/Dockerfile`, fijada por suma de verificación |
| Interfaz de entrada de Railpack | BuildKit la descarga de `ghcr.io/railwayapp/railpack-frontend` en la versión fijada |
| Mergiraf, en la imagen de la plataforma | fijado por versión y sha256 en `hack/mergiraf.sh`; es un programa aparte (GPL-3.0-only), de unos 80 MB (7.5 MB comprimido) |
| Imágenes de clonado y del cliente de construcción | `alpine/git`, `moby/buildkit` (el cliente debe coincidir con la versión del demonio) |

### Cachés de CI en los discos de los nodos {#ci-caches}

Un nodo con menos del 15 % de su disco libre no recibe pruebas con caché, y lo que llena un [nodo «a ratos»](#nodes-a-ratos) son, casi siempre, las mismas cachés. **Disco y cachés de CI**, en **Infraestructura → Capacidad** y en la página de cada nodo, muestra:

- **el disco libre de cada nodo** (de node-exporter cuando la plataforma tiene `METRICS_URL`; sin él, de la última medición) y **por qué un nodo no recibe pasos**, o no todos, con las mismas palabras de un [paso en espera](../guide/builds.md#waiting-for-a-node);
- **las cachés del disco de cada nodo**, primero las menos usadas: cuánto pesa cada una, cuándo la usó una prueba por última vez, y de qué aplicación y paso es. Si ningún paso de los últimos 60 días la tiene, lo dice: su aplicación o su paso ya no están, o cambiaron de nombre;
- **las cachés guardadas en volúmenes**, aparte: el almacenamiento decide en qué discos quedan, así que no se cuentan en ningún nodo;
- **la caché de cada demonio de BuildKit**, lo que guarda y lo que podría soltar, como lo dice el propio demonio (`buildctl du`), y si está construyendo. BuildKit también limpia con sus propias reglas (su configuración `gc`).

La plataforma mide cada 6 horas (cada 30 minutos un nodo con poco espacio), y cuando un administrador presiona **Medir ahora**. Una medición es un pod breve en el nodo que solo lee la carpeta.

**Limpiar a mano.** En la página del nodo, **Elegir qué borrar…** marca las cachés menos usadas que hacen falta para llegar a la meta. Cambie la selección, revise el total y confirme. Solo pueden los administradores de la plataforma, y la [bitácora](../architecture/security.md#the-bitacora) guarda quién lo pidió, qué se borró y cuánto recuperó el disco. Una caché que una prueba tomó mientras tanto se queda, y el resultado dice por qué.

**Limpiar la caché de BuildKit.** En la página del nodo, o en **Capacidad → Caché de BuildKit**, **Ver qué se limpiaría…** dice cuánto se borraría y cuánto se queda, según la última medición (**Medir ahora** hace otra). Confirme, y el propio demonio lo borra (`buildctl prune`). Lo que está en uso se queda, y también lo que las construcciones usaron en las 24 horas antes de la medición y las capas que eso necesita. Nunca limpia un demonio que está construyendo, para rendimiento o para alguien más: el botón espera, y si una construcción llegó antes, el resultado dice que no se borró nada. Mientras se limpia un demonio, las construcciones van a los otros del grupo, o lo esperan si no hay otro. Una imagen que perdió sus capas tarda más una vez; su caché en el registro sigue ahí.

**Limpiar por su cuenta.** Mientras un administrador no lo guarde, los nodos propios del clúster se limpian cuando sus cachés de CI pasan de 40 GiB o les falta disco, y los nodos «a ratos» no. Una vez guardado, vale para todos. Encendido, cuando un nodo baja del 20 % libre borra las cachés menos usadas hasta tener el 25 %; los dos números se cambian ahí. El margen entre ellos evita que limpie una y otra vez, y espera una hora entre dos limpiezas de un nodo. No depende de que arranque una prueba, así que un nodo que dejó de recibir pruebas recupera su espacio y las vuelve a recibir. Cuando las cachés no alcanzan, lo dice: otra cosa llena el disco.

Después de las cachés del propio nodo, y en cualquier otro nodo que baje del mismo porcentaje, limpia igual el demonio de BuildKit de ese nodo, primero lo menos usado y solo hasta que el disco llegue a la meta. Para eso necesita saber el tamaño del disco: por `METRICS_URL`, o por la última medición en un nodo «a ratos».

**Un límite de tamaño.** Vacío de omisión, que es sin límite. Con un número, en GiB, el mantenimiento también limpia cuando las cachés de CI de un nodo, o la caché de un demonio de BuildKit, ocupan más que eso, aunque sobre disco: cada una se cuenta aparte. Se revisa con cada medición, y lo que está en uso o se usó hace poco se queda, así que puede pasar del límite un rato.

Lo que nunca toca, ni a mano ni por su cuenta:

- una caché que un paso está usando o ya apartó, o una que se usó después de medirla (ni, por su cuenta, una que se usó en la última hora);
- nada de la carpeta que no tenga nombre de caché de CI, ni un enlace simbólico, ni una carpeta con otro disco montado adentro;
- lo que BuildKit tiene en uso o usó en las últimas 24 horas, ni un demonio que está construyendo;
- nada más fuera de `/var/lib/rendimiento-cache`: esa carpeta es todo lo que alcanza su pod, y la caché de BuildKit solo la borra su propio demonio. Los volúmenes, los proyectos, los respaldos y las cachés del agente de código no están ahí.

Borrar una caché solo cuesta tiempo: su siguiente prueba empieza desde cero y la vuelve a llenar. Una limpieza interrumpida (la plataforma se reinició, el nodo se apagó) no deja media caché donde una prueba la encuentre, y la siguiente la termina. Con *DiskPressure* el nodo no recibe pods nuevos, ni siquiera este: primero libere espacio ahí a mano.

### Las cachés en el disco de cada nodo {#cache-on-nodes}

La caché de una prueba o una tarea (`cache: true`) es una carpeta del disco del nodo donde corre, `/var/lib/rendimiento-cache/<caché>`. Con un volumen del almacenamiento en red, cada lectura es un viaje a otro nodo, y compilar lee miles de archivos pequeños: el paso los espera con el procesador desocupado.

- **A dónde va un paso.** Primero, a un nodo con lugar que ya tiene su caché; luego, a un nodo «a ratos»; luego, al que tenga más lugar. Un segundo intento no regresa por la caché al nodo donde falló el primero. Si no hay lugar en ninguno, espera su turno como cualquier paso.
- **La primera vez en un nodo es más lenta:** ahí su caché empieza vacía, y se llena. Cada nodo guarda su propia copia.
- **El disco se cuida.** Un nodo con menos del 15 % libre no recibe pasos con caché, y las cachés se [limpian](#ci-caches) empezando por las menos usadas. Cuando ningún disco de nodo puede guardarla, el paso va con un volumen de `TEST_CACHE_SIZE`.
- **Los volúmenes de antes se quedan** hasta que alguien los borre: nada los elimina, y las cachés del agente de código se siguen llenando de ellos.

`TEST_CACHE_ON_NODES=false` regresa a los volúmenes.

### Nodos «a ratos» {#nodes-a-ratos}

Un nodo «a ratos» es una computadora que se une al clúster solo a veces: un desktop que ayuda a CI mientras está prendido. Puede ser de otra arquitectura que los demás (un desktop amd64 junto a tarjetas arm64). Lleva la marca y la etiqueta `rendimiento.ai/a-ratos=true` y la etiqueta `rendimiento.ai/construye=si`, así que nada cae en él salvo lo que tolera la marca: nunca sus apps, la base de datos ni la plataforma.

Mientras está prendido:

- **Las imágenes salen con sus dos mitades.** El complemento `buildkit` mantiene en él un demonio (`buildkitd-a-ratos`, con su caché en una carpeta de su propio disco). Una construcción hace su mitad de siempre en un demonio de la arquitectura del clúster y, al mismo tiempo, la otra mitad ahí; luego la plataforma escribe un índice OCI en la etiqueta de la imagen, así que la imagen corre en cualquier nodo. El registro de la construcción lo dice: `building the amd64 half on …` y `one image for arm64 and amd64`.
- **Las pruebas pueden correr ahí, y lo prefieren,** cuando todas las imágenes que usa la prueba tienen esa arquitectura (a una imagen del registro de la plataforma se le pregunta; a una pública se le supone) y la prueba no guarda un volumen de caché.
- **Las pruebas y tareas con caché van ahí cuando tiene lugar.** Un volumen de caché (de Longhorn) no llega a un nodo «a ratos», así que la caché del paso ahí es una carpeta del disco del propio nodo, `/var/lib/rendimiento-cache/<caché>`, que se guarda entre ejecuciones como la de su demonio de BuildKit. La plataforma escoge el nodo «a ratos» que está prendido, recibe pruebas, tiene la arquitectura de las imágenes del paso y tiene lugar para su CPU y su memoria en ese momento, el que tenga más lugar, y fija el paso ahí; el registro dice `this step runs on … with its cache on that node's disk`. Si no queda ahí en 2 minutos, el paso va como antes, con su volumen. El interruptor *correr pruebas* de su cajón también lo apaga.
- **Se cuida su disco.** Un nodo «a ratos» con menos del 15 % de su disco libre no recibe la caché de ninguna prueba: lo dice el *DiskPressure* del kubelet, y también el sistema de archivos raíz que mide node-exporter cuando la plataforma tiene `METRICS_URL` (se lee una vez por minuto; sin él solo cuenta *DiskPressure*). Un disco lleno haría que el kubelet desalojara todos los pods del nodo, su demonio de BuildKit incluido. Además, cada prueba que va ahí primero limpia la carpeta: toca su propia caché y borra las que ninguna prueba ha usado en 7 días, las de aplicaciones que ya no están o que cambiaron de nombre. Sus cachés se ven, y se borran antes, desde [Infraestructura](#ci-caches).
- **Si se apaga a media ejecución,** el kubelet termina el paso dentro de su periodo de gracia (90 segundos) y la plataforma lo vuelve a correr una vez en otro nodo, con una nota: `moved: … shut down`.

Mientras está apagado, nada lo espera: las imágenes se construyen para una sola arquitectura (que falle la otra mitad es solo una nota), la página de Entorno dibuja su casita dormida bajo una luna, y ni la revisión de nodos ni Problemas lo cuentan como caído, ni a él ni a sus pods.

**Sus interruptores.** Están en su página, en **Infraestructura → Nodos**: desde cuándo está prendido y sus horas prendido en los últimos 7 días (la plataforma anota cada vez que se prende y se apaga). Abajo, un administrador apaga cualquiera de las tres cosas que hace mientras está prendido (construir la otra mitad, correr pruebas, volver a correr un paso si se apagó a media ejecución), y escoge qué hacen las imágenes mientras está apagado: una sola arquitectura sin esperar (lo de siempre), o **esperar a que se prenda, hasta 30 minutos**, para que la imagen tenga sus dos mitades. Cada interruptor se guarda al presionarlo, para ese nodo por su nombre, y todos los procesos lo siguen en menos de 15 segundos.

Para unir uno: un playbook de Ansible en su capa privada instala el agente de k3s con la marca, las etiquetas, la dirección del registro y un apagado ordenado (un archivo en `kubelet.conf.d` con `shutdownGracePeriod`). La plataforma lee `REGISTRY` para preguntarle al registro qué arquitecturas tiene una imagen.
