# Espejos para las construcciones {#mirrors-for-builds}

Una construcción descarga mucho: imágenes base de Docker Hub, GitHub, Quay o el registro de Microsoft, y paquetes de npm, del proxy de Go, de PyPI o de Maven Central. Con espejos en su clúster, cada una de esas cosas se descarga una vez y se guarda: las construcciones son más rápidas, y funcionan sin internet en cuanto los espejos tienen lo que necesitan. Es el encargo 114 (decisión 269), la parte de [Sin nada externo](sin-nada-externo.md) que alcanzan las construcciones.

rendimiento usa los espejos **siempre**, no solo con `NADA_EXTERNO=1`. [Lo que sale de aquí](deploy.md#what-leaves-here) tiene una fila por cada tipo de paquete y cada registro de imágenes: local cuando tiene espejo, externa (o rechazada) cuando las construcciones todavía van al registro público.

## Instalar los espejos {#installing}

Cada espejo es un addon (**Addons**, categoría *mirrors*), instalado en el espacio de nombres `espejos`, al que pueden conectarse los pods de las construcciones ([abajo](#the-network)):

| Addon | Guarda | Luego configure en la plataforma |
|---|---|---|
| **Espejo de imágenes (zot)** | imágenes de Docker Hub, ghcr.io, quay.io y mcr.microsoft.com, cada una traída la primera vez que se pide | `ESPEJO_IMAGENES`, y los archivos de BuildKit y de k3s ([imágenes](#images)) |
| **Espejo de npm (Verdaccio)** | paquetes de npm, para npm, pnpm y yarn | `ESPEJO_NPM=http://espejo-npm-verdaccio.espejos.svc.cluster.local:4873/` |
| **Espejo de módulos de Go (Athens)** | módulos de Go, y responde por `sum.golang.org` | `ESPEJO_GO=http://espejo-go-athens-proxy.espejos.svc.cluster.local` |
| **Espejo de Maven (Reposilite)** | paquetes de Maven: viene ya apuntando a Maven Central ([abajo](#maven)) | `ESPEJO_MAVEN=http://espejo-maven-reposilite.espejos.svc.cluster.local:8080/releases` |
| **Espejo de PyPI (devpi)** | paquetes de Python, para pip y uv | `ESPEJO_PIP=http://espejo-pypi.espejos.svc.cluster.local:3141/root/pypi/+simple/` |

La **clase de almacenamiento** de cada espejo puede quedar vacía (la predeterminada del clúster), pero un espejo se vuelve a llenar desde internet: basta una clase que guarde una sola copia, y ahorra espacio.

Los valores van en el ConfigMap de la plataforma (`rendimiento`), o en los valores `espejos:` del chart de Helm, y cuentan cuando la plataforma vuelve a arrancar. Use la dirección que muestra el Service del addon si le puso otro nombre.

## PyPI {#pypi}

El addon de PyPI solo sirve de espejo: la contraseña de su administrador se crea al azar y no se guarda en ningún lado, así que nadie puede meter en él un paquete suyo. Guarda cada paquete la primera vez que una construcción lo pide, y vuelve a buscar versiones nuevas a los 30 minutos. Sin internet responde con lo que tiene, después de esperar a PyPI cinco segundos por cada paquete: así, los paquetes del libro tardaron menos de 3 minutos en instalarse; con internet, 24 segundos.

No lee la lista de todos los proyectos de PyPI, que le pedía a una Raspberry Pi más tiempo y memoria de los que tenía: cada paquete salía entonces como «no encontrado». Un espejo instalado antes de esto conserva su definición anterior: en la página del complemento, **Editar la definición**, y copie los `args` de uno nuevo del catálogo. Sus paquetes se quedan.

## Maven {#maven}

El addon de Maven no necesita ningún paso en el panel de Reposilite: sus valores le dan a Reposilite sus ajustes de Maven desde el primer arranque (un contenedor de inicio los escribe en su volumen, y `REPOSILITE_OPTS=--shared-configuration=…` le dice a Reposilite dónde están). El repositorio `releases`:

- hace de proxy de `https://repo.maven.apache.org/maven2/` y **guarda** lo que baja;
- acepta toda clase de archivo (un `.exe` de protoc, el `.zip` de una distribución), no solo la lista que trae Reposilite;
- contesta primero con lo que ya guarda (`storagePolicy: STRICT`), así que una construcción sin internet encuentra los metadatos (`maven-metadata.xml`) que ya bajó antes. La otra cara: una versión publicada después de que se bajaron por primera vez los metadatos de un grupo no se ve con un rango de versiones ni con `LATEST`; las versiones exactas, que son las que fijan las construcciones, siempre se bajan.

Como los ajustes salen de un archivo, el panel los muestra sin dejar cambiarlos. Para cambiarlos (otro origen, las credenciales de un repositorio privado), edite los valores del addon y vuelva a aplicarlo.

## Lo que aparta cada espejo {#medida}

Un espejo descansa casi todo el tiempo, así que cada uno pide una parte pequeña de un núcleo y poca memoria. Pedir más deja trabajo fuera de su nodo: el chart de Reposilite aparta un núcleo entero, y en un nodo de cuatro ya no cabe un paso que pide dos. No pedir nada es peor en un nodo ocupado: al espejo se le atiende al último, no contesta a tiempo y se reinicia a media descarga.

Un espejo instalado antes de esto conserva su definición anterior. En la página del complemento, **Editar la definición**, agregue su parte dentro de `values`, junto a lo que ya está (sus datos se quedan; se reinicia una vez):

```yaml
# espejo-maven
resources:
  requests: { cpu: 25m, memory: 256Mi }
  limits: { memory: 512Mi }
```

```yaml
# espejo-npm
resources:
  requests: { cpu: 25m, memory: 256Mi }
livenessProbe:
  timeoutSeconds: 10
  failureThreshold: 12
```

```yaml
# espejo-go
resources:
  requests: { cpu: 25m, memory: 128Mi }
livenessProbe:
  timeoutSeconds: 5
  failureThreshold: 6
readinessProbe:
  timeoutSeconds: 5
```

```yaml
# espejo-imagenes
resources:
  requests: { cpu: 25m, memory: 128Mi }
```

## Lo que recibe cada paso {#what-steps-get}

Cada prueba, tarea y construcción recibe los espejos por sí sola; lo que un paso pone en su propio `env` (o `args`) gana.

| Espejo | Pruebas y tareas (entorno) | Construcciones (argumentos) |
|---|---|---|
| npm | `NPM_CONFIG_REGISTRY`, `YARN_NPM_REGISTRY_SERVER`, `YARN_REGISTRY` | lo mismo |
| Go | `GOPROXY` | lo mismo |
| PyPI | `PIP_INDEX_URL`, `UV_DEFAULT_INDEX` (y `PIP_TRUSTED_HOST` por http) | lo mismo |
| Maven | `MAVEN_ARGS=-gs …`: ajustes globales cuyo único espejo sustituye a todo repositorio (el `settings.xml` propio del proyecto sigue aplicando encima); requiere Maven 3.9 o posterior | `RENDIMIENTO_MAVEN_MIRROR`, la dirección |

Un **Dockerfile** solo ve un argumento que declara. Para usar los espejos en sus líneas `RUN`:

```dockerfile
ARG NPM_CONFIG_REGISTRY
ARG GOPROXY
ARG PIP_INDEX_URL
RUN npm ci          # lee NPM_CONFIG_REGISTRY del entorno
```

Con Maven en un Dockerfile, escriba un `settings.xml` con un espejo a `$RENDIMIENTO_MAVEN_MIRROR` antes de `mvn`. Una construcción con Railpack los recibe todos, como su entorno.

Si solo se declara, un espejo caído hace fallar la construcción. Para seguir desde el registro público en ese caso, y construir igual donde no hay espejo (así lo hace el `Dockerfile` de rendimiento):

```dockerfile
ARG NPM_CONFIG_REGISTRY
RUN npm ci || { [ -n "$NPM_CONFIG_REGISTRY" ] && \
      NPM_CONFIG_REGISTRY=https://registry.npmjs.org/ npm ci; }

ARG GOPROXY
RUN GOPROXY="${GOPROXY:+$GOPROXY|}https://proxy.golang.org,direct" go mod download

ARG RENDIMIENTO_MAVEN_MIRROR
RUN if [ -n "$RENDIMIENTO_MAVEN_MIRROR" ]; then \
      echo "<settings><mirrors><mirror><id>mirror</id><mirrorOf>*</mirrorOf><url>$RENDIMIENTO_MAVEN_MIRROR</url></mirror></mirrors></settings>"; \
    else echo "<settings/>"; fi > /tmp/maven-settings.xml
RUN mvn -B -s /tmp/maven-settings.xml dependency:go-offline || { \
      [ -n "$RENDIMIENTO_MAVEN_MIRROR" ] && echo "<settings/>" > /tmp/maven-settings.xml && \
      mvn -B -s /tmp/maven-settings.xml dependency:go-offline; }
```

La imagen del libro (`docs/Dockerfile`) toma sus paquetes de Python igual. Por http, declare también `PIP_TRUSTED_HOST`: sin él, pip ignora el espejo.

### Mergiraf {#mergiraf}

La imagen de la plataforma y sus pruebas también llevan [Mergiraf](https://mergiraf.org), un solo programa de codeberg.org que ningún espejo de paquetes guarda. `hack/mergiraf.sh` lo busca primero en el espejo de Maven, en `mergiraf/mergiraf/<versión>/`, y va a codeberg.org cuando no está ahí; en los dos casos su sha256 debe coincidir. Para construir sin internet, deje ahí una vez los dos archivos (arm64 y amd64, con el nombre que tienen en codeberg.org), con un token de Reposilite que pueda escribir en `releases`, y otra vez cuando `hack/mergiraf.sh` cambie de versión.

## Imágenes {#images}

Las imágenes las baja BuildKit (el `FROM` de una construcción) y el k3s de cada nodo (la imagen en que corre un paso). Apunte los dos al espejo de imágenes, y avísele a la plataforma para Lo que sale de aquí:

```toml
# buildkitd.toml: cada daemon de BuildKit del grupo
[registry."docker.io"]
  mirrors = ["espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
[registry."ghcr.io"]
  mirrors = ["espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
[registry."espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
  http = true
```

```yaml
# /etc/rancher/k3s/registries.yaml, en cada nodo (luego reinicie k3s o k3s-agent)
mirrors:
  docker.io:
    endpoint: ["http://espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
  ghcr.io:
    endpoint: ["http://espejo-imagenes-zot.espejos.svc.cluster.local:5000"]
```

k3s resuelve el nombre en el propio nodo, donde los nombres del clúster quizá no resuelven: use la IP de clúster del Service, o exponga zot en una dirección de la red local, si un nodo no puede. Los dos vuelven al registro mismo cuando el espejo no responde (salvo que una NetworkPolicy cierre internet). `ESPEJO_IMAGENES=docker.io=espejo-imagenes-zot.espejos.svc.cluster.local:5000,ghcr.io=…` se lo dice a la plataforma; con el chart, `espejos.imagenes` pone eso y el `buildkitd.toml` del BuildKit incluido.

zot busca una imagen primero en Docker Hub, luego en ghcr.io, quay.io y el registro de Microsoft, y guarda la primera que encuentra. Una etiqueta que se mueve (`latest`, `node:22`) se vuelve a revisar después de un día.

## La red {#the-network}

Los pods de las construcciones pueden llegar al DNS, a BuildKit, a internet y, desde el encargo 114, al espacio de nombres `espejos` (la NetworkPolicy `isolate-builds`; `espejos.namespace` del chart). Nada más del clúster ni de su red: un espejo en otro lugar (una dirección de la red local) necesita su propia regla de salida. Los daemons de BuildKit llegan a los espejos desde su propio espacio de nombres.

## Comprobarlo {#checking-it}

**Entorno → Todas las revisiones** tiene **Espejos de paquetes e imágenes** cuando hay alguno configurado. rendimiento le pide a cada espejo de paquetes un paquete chico y baja su archivo, como lo haría una construcción, porque un espejo puede contestar, y hasta listar un paquete, sin entregarlo; a uno de imágenes le pregunta si contesta. Si uno falla, la página dice cuál, por qué y qué hacer, y sale en **Lo que necesita de usted**. La plataforma pregunta mientras alguien mira la página, a lo más una vez por minuto. Un paquete que el espejo ya guarda sale de su disco, así que la revisión no dice si el espejo todavía llega a internet.

Con los espejos llenos, cierre internet al espacio de las construcciones (quite la regla `ipBlock` de `isolate-builds`, o use [`deploy/nada-externo`](sin-nada-externo.md#checking-it)) y corra una aplicación: pasa desde casa. **Probar qué sale**, en **Infraestructura → Red y servicios**, muestra internet cerrado, y Lo que sale de aquí muestra cada espejo como local.

Los pasos de Go de rendimiento mismo (`hack/ci-test.sh`) miran primero su espejo: si no contesta lo dicen en una línea y bajan de `proxy.golang.org`, y si contesta el proxy público queda detrás de él ante cualquier error, así que un espejo que falla a la mitad no tumba una ejecución. Ponga `GO_SOLO_ESPEJO=1` en el `env` de un paso para dejar el espejo solo. También vuelven a bajar un módulo que una descarga cortada dejó a medias en su caché guardada (un `.zip` sin su `.ziphash`), en vez de fallar en cada ejecución con «module X found, but does not contain package X».
