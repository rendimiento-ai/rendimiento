# Construcciones y pruebas

## Qué inicia una construcción {#what-triggers-a-build}

| Evento | Construye | Despliega | Comprobación en GitHub |
|---|---|---|---|
| envío a la rama principal | los servicios que cambiaron (vea abajo) | sí, si todo sale bien | sí |
| envío a cualquier otra rama (incluidas las de solicitudes de incorporación y las de Renovate) | todos los servicios | no | sí, en la solicitud |
| una rama nueva en una confirmación que la rama principal ya probó (la rama de un agente para un [encargo](agents.md), antes de su primera confirmación) | nada: la comprobación de esa confirmación ya está | — | — |
| envío a otra rama cuya última confirmación dice `[skip ci]`, `[ci skip]` o `[no ci]` (el trabajo sin terminar que deja un agente al soltar un encargo) | nada | — | — |
| botón **Construir ahora** (rama principal) | todos los servicios | sí | sí |
| **▾ Probar una rama**, junto a él: una que corrió hace poco, o cualquiera por su nombre | todos los servicios | no | sí |
| solicitud de incorporación desde una bifurcación | nada | — | — |

## Integrar por sí sola {#merging-by-itself}

Una app puede integrar sus propias solicitudes de incorporación: **Configuración → Integración** (lo elige un administrador; hasta entonces las integra una persona). Hay dos maneras de dar el sí:

- **rendimiento integra lo que una persona aprueba aquí** (la manera para empezar). El sí se da en rendimiento, y lo da un colaborador o un administrador: con **Integrar esta rama** en la página de la ejecución, o al aceptar el [encargo](agents.md) cuyos enlaces nombran la rama (`…/pull/new/<rama>`). rendimiento abre la solicitud si la rama no tiene una, con la primera línea de la confirmación como título y `cambios/<rama>.md` como texto. Una ejecución que todavía corre se puede aprobar: se integra cuando pasa. Una solicitud que alguien abrió en GitHub se prueba y espera ese sí.
- **rendimiento integra cualquier solicitud abierta.** Abrirla es el sí, la abra quien la abra: cualquiera que pueda enviar una rama al repositorio puede lograr que se integre. Un borrador espera hasta que se marque como listo, y una actualización de dependencias que Renovate o Dependabot dejó abierta sigue esperando el sí de una persona (ellos integran por su cuenta lo que sus reglas permiten).

En los dos casos:

- Se integra la confirmación que se probó y se aprobó: si alguien envía otra entretanto, la nueva espera su propia ejecución, y su propio sí. Integrar es un envío a la rama principal, así que el despliegue sigue como siempre. Después rendimiento borra la rama integrada.
- Una solicitud desde una bifurcación nunca la integra rendimiento.
- En un repositorio con varias apps, la confirmación tiene que pasar en todas las que la corrieron.
- Lo que GitHub pide de la solicitud se respeta: cuando una regla de la rama quiere una revisión o una comprobación, la ejecución dice que espera eso, y se integra cuando lo tiene.
- **Un conflicto donde los dos lados solo agregaron líneas lo junta rendimiento.** Dos ramas que agregan cada una una línea después de la misma (una página al menú del libro, una frase a las traducciones) chocan para git, aunque no hay nada que decidir. rendimiento une la rama principal en la rama con una unión de tres vías: si en cada archivo que los dos cambiaron los dos lados solo agregaron líneas en los mismos lugares, conserva las dos (primero lo de la rama principal), hace la confirmación de la unión en la rama a través de GitHub y la prueba. La ejecución dice qué archivos juntó. El sí que se dio a la rama vale para esa confirmación, porque no trae nada nuevo: se integra cuando pasa. Si choca algo más (una línea que los dos cambiaron, un archivo que uno borró y el otro cambió), no se confirma nada.
- **Cualquier otro conflicto nunca se integra.** La ejecución nombra los archivos, y su página ofrece **Pedírselo a un agente**: eso crea un [encargo](agents.md), que se estima como cualquier otro: uno sencillo va al [agente de código](agents.md#the-coding-agent) de la plataforma, que une las ramas sin git (`merge_default_branch`), por su cuenta en el modo *lo que abre rendimiento, si es barato*; uno difícil, a su propio agente. La nueva confirmación corre, y se integra si pasa.

### Probar primero encima de la rama principal {#integration-queue}

Dos ramas pueden pasar solas y romper una prueba en cuanto entran las dos: una cambia el archivo de referencia de una prueba, la otra una prueba que todavía espera el anterior. Solo correr las pruebas sobre la rama principal con las dos ya mezcladas lo muestra. En **Configuración → Integración**, una app que integra por sí sola puede pedir su **cola de integración**: *Probar cada una encima de la rama principal antes de integrarla* (por ahora solo en GitHub).

Con la cola, lo que rendimiento integraría no entra de inmediato:

- La solicitud entra a la cola de la app con la confirmación que se aprobó, en el orden de los síes. Varias aprobadas al mismo tiempo entran en el [orden sugerido](agents.md) de los encargos listos.
- Para la primera de la cola, rendimiento mezcla la rama principal con ella en una rama temporal (`rendimiento-integracion/…`, que se borra después) y corre los pasos de la app sobre esa confirmación. De ella no se despliega nada. Ninguna rama tiene que traer la rama principal para entrar: la cola arma la mezcla, y mientras una rama está en ella a nadie se le pide que la actualice.
- Si pasan y la rama principal sigue en la confirmación sobre la que corrieron, la solicitud se integra en la confirmación aprobada, como arriba. Si la rama principal avanzó entretanto, el candidato se arma otra vez encima de ella y se vuelve a probar.
- Si fallan, la solicitud sale de la cola y no se integra; la ejecución de la rama dice *pasó sola, pero sus pruebas fallaron encima de la rama principal*, con los pasos y la ejecución del candidato. El agente del encargo que entregó la rama recibe un comentario en él, como el que deja **Pedir que la actualice**: traer la rama principal, corregir lo que se rompe y volver a correr sus pruebas. Su nueva confirmación necesita otra vez el sí de una persona para entrar a la cola.
- Si la solicitud ya no entra limpia en la rama principal, que avanzó mientras esperaba, rendimiento intenta resolver el choque; vea [Cuando una choca](#queue-conflicts).
- La página de la ejecución, la fila del encargo y **Entregas → Abiertas** dicen dónde está cada una: *En la cola, turno 2*, probándose ahora y con cuáles delante, ya aprobada y en espera de ellas, o fuera de la cola y por qué.

**Varias a la vez.** **Cuántas se prueban a la vez** (3 si no se cambia, de 1 a 5) deja que la cola apueste a que las de adelante pasan: la segunda se prueba encima de la rama principal *y* de la primera; la tercera, encima de las dos. Entran de todos modos una por una, en orden, y la rama principal solo avanza a archivos que una ejecución aprobó:

- Cuando la primera pasa y entra, la rama principal tiene exactamente los archivos con los que se probó la segunda (rendimiento compara los árboles de las confirmaciones), así que su prueba vale y también entra.
- Cuando una falla con otras todavía delante, las de atrás se prueban otra vez sin ella y sus ejecuciones anteriores se detienen. La que falló se decide cuando las de adelante entran o salen: si entraron, deja la cola; si alguna salió, se prueba otra vez sin ella.
- Una que choca con una solicitud de adelante, y no con la rama principal, la espera, y las de atrás siguen.
- Si la rama principal avanza por otro camino, la cola se arma otra vez encima de ella. Si avanzó a los mismos archivos (alguien integró a mano la primera), nada se vuelve a probar.

El número es un tope. La cola nunca prepara más candidatos de los que permite **Ejecuciones de una aplicación a la vez** ([Capacidad](../environment/deploy.md#capacity); 2 si no se cambia), así que súbalo para tener tres en pruebas. Mientras algún paso lleve más de un minuto en espera de un nodo, solo se prepara la primera; las que ya corren siguen. Un candidato cuesta una ejecución, y uno que se arma de nuevo cuesta otra: una aplicación cuyas ramas aprobadas suelen fallar juntas gasta menos con **Solo la primera**, de una en una.

La rama principal solo recibe lo que pasó encima de ella. La revisión de que no se movió se hace justo antes de pedirle a GitHub que integre: un envío a la rama principal en el segundo que hay entre las dos no se prueba junto, y la propia ejecución de la rama principal lo prueba como siempre.

#### Cuando una choca {#queue-conflicts}

Cuando una solicitud ya no entra limpia en la rama principal, rendimiento prueba, en orden y archivo por archivo:

1. **Líneas agregadas.** Si los dos lados solo agregaron líneas en los mismos lugares, conserva las dos, como en cualquier app que integra por sí sola (arriba).
2. **Sintaxis.** Si no basta, junta el archivo leyendo su sintaxis con [Mergiraf](https://mergiraf.org): dos claves nuevas en el mismo mapa de Go, cuyos valores gofmt volvió a alinear; dos nombres agregados a una misma importación. Se intenta en Go, TypeScript, JavaScript, JSON, CSS, Markdown y YAML. El resultado solo se acepta si cada línea es de uno de los dos lados (sin contar espacios ni la coma final) y no falta ninguna que los dos tengan; un archivo de Go queda como lo deja gofmt. Una lista escrita en una sola línea se deja a una persona, porque ahí el orden puede importar.
3. **Un agente.** Si algo sigue chocando, no se confirma nada: la solicitud sale de la cola y el choque pasa a un encargo con la rama y los archivos. Es el encargo abierto de la rama, si tiene uno, o uno nuevo que se trabaja en esa misma rama. Se calcula y se reparte como cualquier otro: el agente de código de la plataforma lo toma solo si la página de IA se lo permite. Las actualizaciones de dependencias se dejan a su herramienta, que rehace su rama.

Lo que resuelve rendimiento queda en la rama como una confirmación de mezcla que dice qué método resolvió qué archivos. Se prueba completa en la rama, conserva el sí que ya tenía porque no trae nada nuevo, y cuando pasa vuelve a la cola, al final, para probarse encima de la rama principal. Lo que resuelve un agente necesita otra vez el sí de una persona. Las demás siguen mientras tanto. Una solicitud que choca con otra de adelante solo espera: todavía no hay nada que resolver, porque la de adelante puede no entrar.

### Abrirlas por sí sola {#opening-by-itself}

**Configuración → Integración → Abrir la solicitud de cada rama que pasa** (apagado hasta que un administrador lo encienda) hace que rendimiento abra la solicitud de una rama cuando su ejecución pasa, con el mismo título y texto que [Solo abrir la solicitud](#just-opening-the-pull-request). Nunca la integra: ese sí sigue siendo de usted. Donde la app tiene [`previews:`](../future/previews.md), su copia empieza enseguida.

Abre una por rama, una sola vez. Si usted la cierra, o la rama ya había tenido una, no se vuelve a abrir, aunque la rama cambie; ábrala a mano si la quiere de vuelta. Las actualizaciones de dependencias se las deja a su herramienta, y una app que integra cualquier solicitud abierta no recibe ninguna, porque abrirla la integraría. Si la forja se niega, la ejecución pasa de todos modos y **Caminos** ofrece el botón.

### Solo abrir la solicitud {#just-opening-the-pull-request}

Junto a **Integrar esta rama**, la página de la ejecución ofrece **Solo abrir la solicitud de incorporación** (en GitLab, el merge request). Abre la solicitud de la rama hacia la rama principal con el mismo título y texto (la primera línea de la confirmación y `cambios/<rama>.md`), y nada más: no se anota el sí de nadie y no se integra nada. Si la rama ya tiene una abierta, la página lo dice y la enlaza. Donde la app tiene [`previews:`](../future/previews.md), abrirla es lo que le da a la rama su copia en vivo, como a cualquier solicitud, para que usted la pruebe antes de decidir. Se muestra dondequiera que esté **Integrar esta rama**, también en una ejecución que *Pasó, con un aviso*, y la usan las mismas personas (un colaborador o un administrador); la llave de un agente no puede usarla. En una app que integra cualquier solicitud abierta, abrirla es el sí, así que solo se ofrece en una ejecución que de todos modos espera a una persona (lo que ningún paso prueba, una comprobación que falló en seco).

### Lo que ningún paso prueba {#what-no-step-tests}

Una ejecución que pasó responde solo por lo que leyeron sus pasos. Cuando una rama cambia además una carpeta que ningún paso construye ni prueba (una app `mobile/` junto a servicios en `api/` y `web/`, por ejemplo), su ejecución pasa de todos modos, pero:

- rendimiento **no** la integra por sí solo: una solicitud abierta no es el sí para ella; solo lo es **Integrar esta rama** de una persona (o un encargo aceptado).
- Su comprobación en GitHub termina en **Action required** (se requiere una acción) en lugar de éxito, con el título *No step builds or tests `mobile/`: a person must merge this*. Las herramientas que esperan comprobaciones en verde también esperan: Renovate no la integra solo, ni GitHub cuando las reglas de la rama exigen la comprobación.
- La página de la ejecución nombra esas carpetas o archivos. El sí de una persona ahí pone la comprobación en verde y la integra.

Lo mismo vale para una rama cuyas pruebas fallaron [en seco](tasks.md#dry-runs-on-branches), contra la versión publicada o una copia de la rama: el botón dice entonces **Integrar de todos modos**, y el sí queda anotado en la Ruta.

Qué cuenta como probado en la ejecución de una rama: la carpeta de cada servicio, imagen y trabajo que se construye, con sus rutas de `watch` y su Dockerfile; y la carpeta y las rutas de `watch` de cada tarea con `when: always` (una tarea que solo corre al desplegar, o antes o después de un despliegue, no prueba ninguna rama). Un paso cuya carpeta es la raíz (`path: .`, o ninguna en un servicio) lee todo el repositorio, así que entonces todo queda probado, incluidos los archivos de bloqueo de la raíz. `rendimiento.yaml` siempre cuenta, porque la ejecución lo lee, y también los archivos que ninguna construcción lee: Markdown, licencias y los ajustes de git, de los editores y de Renovate (`renovate.json`). Para que se pruebe una carpeta, dele un paso:

```yaml
tasks:
  - name: mobile
    image: node:22
    path: mobile
    command: npm ci && npm test
    when: always
```

### Políticas {#policies}

Una aplicación puede escribir en `rendimiento.yaml` qué sale solo y qué espera a cuántas personas: sus [`policies`](spec.md#policies) (políticas). Con políticas, rendimiento integra las ramas de esa aplicación diga lo que diga **Configuración → Integración**, según lo que ellas decidan:

```yaml
policies:
  - name: parches-de-renovate
    when: { author: renovate, update: patch, copy: verified }
    release: auto
  - name: lo-delicado
    when: { author: agent, files: ["**/migrations/**", "**/auth/**", "deploy/"] }
    people: 2
  - name: lo-demas
    people: 1
```

- Se leen de la **rama principal**, nunca de la rama que se integra: una rama no puede aflojar las reglas que la juzgan. Una rama que cambia `rendimiento.yaml` nunca sale sola, ni una cuyos archivos GitHub no listó completos.
- Decide la **primera** política cuyo `when` coincide; si ninguna coincide, basta el sí de una persona, como antes.
- `release: auto` la integra cuando pasa su ejecución (y esta probó todo el cambio y pasó en seco). `people: 2` espera a que dos personas **distintas** pulsen **Integrar esta rama**: no cuenta el sí de quien hizo el cambio (quien abrió la solicitud, según sus cuentas vinculadas), y el de un agente nunca cuenta.
- La página de la ejecución dice qué política decidió, quién aprobó y cuántos faltan; el botón dice entonces **Dar también su sí**.
- Cada versión dice qué la dejó salir: las ramas que trae, con su política y quién aprobó. Un commit que llegó a la rama principal por otro camino (integrado en GitHub, enviado directo) se despliega de todos modos, pero su versión dice **fuera de sus políticas**, se anota en la libreta de la aplicación y los administradores reciben un correo.

## Dockerfile o Railpack {#dockerfile-or-railpack}

| La carpeta del servicio tiene… | rendimiento usa… |
|---|---|
| un `Dockerfile` (o `build.dockerfile` apunta a uno) | el Dockerfile, con `GIT_SHA` como argumento de construcción |
| ningún Dockerfile | **Railpack**, que detecta el lenguaje y construye desde el código fuente |
| cualquiera de los dos, con `build.builder: dockerfile` o `railpack` | lo que usted haya pedido |

Railpack es la forma más rápida de empezar; un Dockerfile da imágenes más pequeñas y reforzadas, y control total. [Detalles](../architecture/builds.md#railpack-no-dockerfile-needed). La primera línea del registro de una construcción dice qué constructor se usó; la siguiente, qué demonio de BuildKit.

## Pruebas {#tests}

```yaml
test:
  image: python:3.12-slim
  command: pip install -r requirements.txt && pytest -q
```

La prueba corre en su propio pod, en la carpeta del servicio de un clon recién hecho, al mismo tiempo que la construcción. Si falla, detiene la construcción (*detenido: falló …*), la ejecución falla, no se publica nada y GitHub muestra una comprobación en rojo. Los pods de pruebas tienen el mismo aislamiento de red que las construcciones (internet para las dependencias, nada dentro del clúster).

Un conjunto de pruebas más grande puede pedir más:

```yaml
test:
  image: golang:1.27
  command: go test ./...
  resources: { cpu: "1", memory: 2Gi, memoryLimit: 5Gi }   # o size: large
  timeout: 1800
  env: { CGO_ENABLED: "0" }
  postgres: true    # una base de datos desechable: DATABASE_URL
  cache: true       # /cache se conserva entre ejecuciones
```

- **Recursos.** Sin `size` ni `resources`, una prueba pide 250m de CPU y 256 MiB, y puede usar hasta 2 GiB; `size` y `resources` funcionan como en los servicios.
- **`postgres: true`** arranca un PostgreSQL vacío junto a las pruebas, en el mismo pod; las pruebas empiezan cuando acepta conexiones, y desaparece cuando terminan. Su dirección está en `DATABASE_URL` (`postgres://postgres:test@127.0.0.1:5432/test`).
- **`cache: true`** conserva una carpeta en `/cache` de una ejecución a la siguiente, para que las dependencias no se descarguen y compilen cada vez. Go, npm y pip apuntan ahí (`GOCACHE`, `GOMODCACHE`, `npm_config_cache`, `PIP_CACHE_DIR`, `XDG_CACHE_HOME`); otras herramientas pueden usar `/cache` por su cuenta. Hay dos por aplicación y prueba (**Cachés de cada prueba**, en la página Entorno, cambia cuántos), que se borran con la aplicación; una ejecución toma el primero que no esté usando la prueba de otra, así que el segundo es el que se llena cuando corren dos a la vez, aunque las dos escojan en el mismo segundo (una caché queda apartada desde que una ejecución la escoge hasta que termina su prueba). Las ejecuciones de ramas y de solicitudes de incorporación lo comparten, así que una caché solo acelera las pruebas: ninguna prueba debe confiar en lo que encuentre ahí. Las imágenes que se despliegan las construye BuildKit y nunca la leen. La caché es [una carpeta en el disco del nodo](../environment/deploy.md#cache-on-nodes) donde corre la prueba: la prueba va al nodo que ya la tiene cuando hay lugar, y a otro cuando no. El registro del paso dice a cuál, y cuándo se usó ahí por última vez.

  Con `TEST_CACHE_ON_NODES=false`, cada caché es un volumen. Con una clase de almacenamiento local del nodo, la prueba corre en el nodo que guarda su caché; si ese nodo no tiene espacio durante tres minutos, la caché se borra y la prueba empieza con una vacía en otro nodo, en vez de esperar. Si el nodo solo está ocupado (su CPU o memoria la usan pasos de otras ejecuciones, que terminan en minutos, como cuando corren varias ramas a la vez), la prueba espera antes hasta diez minutos más, porque empezar sin caché cuesta más. Y si en ese momento las pruebas de otras ejecuciones están usando todas las cachés, la que espera corre esa vez sin ninguna, en vez de borrar una caché en uso. En cambio, con una clase de almacenamiento en red (Longhorn), la caché va a donde corra la prueba y nunca se borra por falta de lugar; cuando las pruebas de otras ejecuciones tienen todas las cachés, una prueba espera hasta diez minutos a que alguna suelte la suya (una prueba con su caché tarda minutos; sin ella, muchas veces más), y solo entonces corre sin ella. Le va bien una clase de Longhorn con una sola réplica: perder la caché solo cuesta una ejecución lenta.

## Imágenes que no son servicios {#images-that-are-not-services}

`builds:` enumera las imágenes que produce el repositorio y que ningún servicio de la aplicación ejecuta: una imagen que usan otras aplicaciones o herramientas o, en el repositorio de rendimiento, rendimiento mismo. Cada una se prueba y se construye como un servicio (con los mismos campos `path`, `watch`, `build` y `test`), y su resumen (digest) se guarda con la versión, pero no se despliega nada a partir de ella.

```yaml
builds:
  - name: platform
    path: .
    build: { dockerfile: Dockerfile }
    test: { image: golang:1.27, command: go test ./..., postgres: true, cache: true }
```

La imagen se publica como `<registro>/<aplicación>-<nombre>`; la página de la ejecución muestra `platform:test` y `platform:build`. [Cómo se construye rendimiento a sí mismo](../environment/deploy.md#rendimiento-builds-itself).

## Solo se vuelve a construir lo que cambió {#only-what-changed-is-rebuilt}

En un envío a la rama principal, un servicio cuya carpeta no cambió desde la última versión conserva su imagen; sus pasos aparecen como *reutilizados*. Enumere con `watch:` otras carpetas de las que depende:

```yaml
services:
  - name: api
    path: api
    watch: [shared]        # los cambios en shared/ también reconstruyen api
```

Todo se vuelve a construir cuando cambia `rendimiento.yaml`, en las ejecuciones manuales, para los servicios en la raíz del repositorio, o cuando la comparación no es segura. Una carpeta es la misma como sea que se escriba: `./api`, `api/` y `api` son todas `api`.

**Las pruebas corren una vez para los mismos archivos.** Un envío a la rama principal cuyos archivos son exactamente los de la ejecución de una rama que pasó en los últimos 7 días (una rama al día que se integró, un candidato de integración) no vuelve a correr sus pruebas: sus pasos de prueba y las tareas que corre una rama aparecen como *omitidos*, con la ejecución que los pasó. Las construcciones, las tareas con `when: deploy` y el despliegue siguen como siempre. rendimiento pide a la forja las diferencias entre los dos commits en los dos sentidos, y no omite nada a menos que ambas estén vacías; una ejecución a mano lo corre todo.

## Cuánto tardan las construcciones {#how-long-builds-take}

La primera construcción de un servicio es la más lenta: se descargan las imágenes base y las dependencias, y los paquetes nativos (las ruedas de Python, por ejemplo) pueden compilarse. Después, cada imagen se construye siempre en el mismo demonio de BuildKit y reutiliza su caché; un cambio solo de código suele tardar de unos segundos a un par de minutos. Varias aplicaciones construyendo a la vez usan nodos distintos. Un paso puede durar hasta 45 minutos (`STEP_TIMEOUT`), contados desde que arranca su comando: esperar un nodo con lugar y bajar sus imágenes tiene sus propios 45 minutos (`STEP_START_WAIT`), y como máximo corren 4 a la vez en todo el clúster (`MAX_PARALLEL_STEPS`).

### En espera de un nodo {#waiting-for-a-node}

Abra la ejecución y elija el paso en espera. Encima del registro compare lo que pide con la CPU y la memoria disponibles después de las reservas en cada nodo. Un nodo con poco uso puede tener su CPU reservada. Revise los ajustes, la arquitectura de la imagen y el espacio en disco de los nodos «a ratos». Con menos del 15 % de disco libre dejan de recibir pruebas con caché, aunque pueden seguir construyendo imágenes.

Después de tres minutos, cada paso anterior protege espacio en un nodo compatible. Los demás pueden aprovechar el espacio restante. La plataforma toma en cuenta dónde quedará espacio al terminar los trabajos en curso y vuelve a comprobar las reservas reales antes de iniciar cada paso.

### Lo que usa cada paso {#what-each-step-uses}

Debajo de las ejecuciones de una aplicación, **Lo que usan sus pasos** compara, por cada prueba y tarea y por arquitectura, lo que pide, lo que usó y lo que pediría: *pide 1; usó 0.9 en sus últimas 20 ejecuciones buenas; pediría 1.1*. **Solo informa**: cada paso sigue pidiendo lo que dice `rendimiento.yaml` (hasta el tope de la [capacidad](../environment/deploy.md#capacity)). Úselo para corregir `resources` usted mismo.

Unos dos minutos después de que termina una prueba o una tarea, la plataforma lee su procesador y su memoria de la base de métricas (`METRICS_URL`) y guarda la mediana y el percentil 95 del procesador, la memoria máxima, cuánto tardó, su nodo y si topó con su límite. El paso nunca espera por eso. No se guarda nada sin métricas ni de un paso de menos de un minuto; las construcciones no se miden, porque su trabajo ocurre en BuildKit. Se conservan las últimas 200 de cada paso.

Cómo calcula:

- **Con sus últimas 20 ejecuciones buenas**, donde las nuevas pesan más, y un margen: 20 % de procesador, 40 % de memoria (sin memoria, un paso muere). Necesita 6 ejecuciones buenas; antes se queda con lo que pide el paso. Una ejecución rara no mueve nada.
- **Sube de inmediato** cuando un paso se queda sin memoria, topa con su límite o se le acaba el tiempo con el procesador ocupado.
- **Baja despacio**: a lo más 15 % por vez, después de 10 ejecuciones buenas, y nunca mientras una de las últimas 10 haya topado con su límite, porque esa necesitaba más de lo que se midió.
- **La duración se compara solo en el mismo tipo de nodo** (el `node.kubernetes.io/instance-type` de la nube; sin él, el mismo nodo). Dos ejecuciones seguidas más lentas cuentan solo si al paso también le faltó turno de procesador; si solo tardó más, no es falta de procesador.
- Nunca pasa del nodo más grande que puede recibir el paso.

## Una imagen base que todavía no sale para su clúster {#base-image-architecture}

A veces, la versión nueva de una imagen pública sale primero para un procesador y horas después para los demás. Una actualización que se pasa a ella en ese rato no se puede construir en un clúster de la otra arquitectura (tarjetas arm64, por ejemplo).

Antes de construir, rendimiento lee los Dockerfile de las imágenes que va a construir y le pregunta al registro para qué arquitecturas existe cada imagen base: las de las líneas `FROM` que usa la imagen final y las imágenes de las que copia. Cuando a una le falta la del clúster:

- La ejecución se detiene antes de construir. Su paso queda *esperando* y dice qué imagen, qué arquitectura, y el archivo y la línea que la nombran.
- **Se vuelve a revisar cada 30 minutos**, y la misma ejecución corre otra vez por sí sola cuando la imagen ya está, aunque ya se haya reintentado dos veces. Con un [espejo de imágenes](../environment/espejos.md#images), una etiqueta que el espejo ya guarda se vuelve a ver después de un día.
- Deja de esperar a los 7 días, o cuando su rama tiene un commit o una ejecución más nuevos. Para seguir de una vez, use una versión anterior de la imagen.

Si el registro no contesta, pide contraseña o limita las consultas, la construcción empieza como siempre y su registro dice qué pasa. Lo mismo ocurre si la imagen sale de una variable sin valor en el Dockerfile, o si la construye Railpack. Con `NADA_EXTERNO=1` solo se pregunta a los espejos y registros de su propia red.

## Leer una construcción fallida {#reading-a-failed-build}

Cuando abre otra ejecución, la selección del paso, los registros y la revisión de seguridad corresponden a esa ejecución. Si falla la consulta de seguridad, pulse **Intentar de nuevo** para repetirla sin iniciar otra construcción. Si no hay una revisión registrada, se desconoce el resultado. Solo una revisión terminada puede indicar que no se encontró nada.

La página de la ejecución muestra el registro de cada paso. En las construcciones, la salida de BuildKit muestra cada paso del Dockerfile (o de Railpack), su estado de caché (`CACHED` o el tiempo que tardó) y, si falla, la salida del comando. La comprobación de GitHub lleva a la ejecución.

## Reintentar lo que falló {#retrying-what-failed}

A veces un paso falla por el clúster y no por el código: un entorno de pruebas que se pasó de tiempo con el clúster cargado, una prueba de navegador que se quedó sin tiempo. **Reintentar lo que falló**, en la página de una ejecución que falló, vuelve a correr en la **misma ejecución** solo los pasos que fallaron y los que se saltaron por eso; los que pasaron conservan su resultado, y una construcción conserva su imagen, así que nada se vuelve a construir. Si pasa, la ejecución termina como si hubiera pasado a la primera: en una rama, su comprobación de GitHub se pone verde y la integración por sí sola la toma; en la rama principal, la versión se hace con las imágenes ya construidas.

Dos tropiezos del clúster no necesitan a nadie: rendimiento vuelve a correr el paso **por su cuenta**, una vez, en la misma ejecución, con una línea `moved: …` en su registro que dice por qué.

- **Su caché dejó de responder:** el volumen detrás de `/cache` se desconectó a medio paso (`input/output error` en `/cache`, el `EIO` de npm, o un programa que muere por `SIGBUS`), como pasa cuando el almacenamiento es demasiado lento con mucha carga. El paso corre otra vez con otra de sus cachés, o sin ninguna, y en otro nodo si lo hay. Una tarea que lee secretos se queda como fallida: quizá ya publicó algo, y eso lo decide una persona.
- **Su nodo no pudo llegar al repositorio:** la descarga se intenta tres veces, y luego el paso va a otro nodo si lo hay.

**Una imagen que la red no dejó bajar** tampoco hace fallar su paso de inmediato: el nodo vuelve a intentar la descarga por su cuenta, y el paso la espera hasta 3 minutos. Si nunca llega, el paso falla con lo que dijo la red. Una imagen que no existe, o que su registro rechaza, falla de inmediato.

Cada paso que volvió a correr es también un aviso en la página de [Problemas](problems.md), con el nodo y el volumen: un paso que pasa a la segunda no esconde un disco o una red que hay que revisar. Todo lo demás que falla espera a una persona:

- **Quién:** los colaboradores, en una rama. Una ejecución de la rama principal despliega, así que solo la reintentan los administradores de la aplicación, y solo la última de esa rama (una anterior desplegaría un commit más viejo). Los agentes reintentan ejecuciones de ramas con `ejecucion_reintentar`, nunca de la principal. Cada reintento queda en la bitácora.
- **Dos veces como máximo** por ejecución; después, envíe un commit o constrúyala otra vez.
- **El registro** de un paso reintentado conserva el intento anterior, bajo una línea `=== retry 1: running again what did not pass ===`, y el paso dice qué intento es. Un intento anterior que ya pasó al archivo de registros se queda ahí, en su propio objeto, y la página y los agentes lo leen seguido del nuevo. El intento nuevo se archiva con una llave propia (`…/web_test.intento-2.log.gz`), así que nunca reemplaza al primero.
- **Pasos inestables:** un paso que falló y luego pasó con el mismo commit tropezó. Tres tropiezos en 30 días lo hacen **inestable**: la página de la ejecución lo marca y aparece como problema. Reintentar esconde una prueba inestable; arreglarla no.

## Ejecuciones por rama {#runs-by-branch}

En **Por rama** y **Todas las ejecuciones**, busque entre las últimas 50 ejecuciones por número (por ejemplo, `701` o `#701`), por el SHA completo del commit o por sus primeros caracteres. Si dos commits empiezan igual, escriba más caracteres. Desde una rama cerrada en la lista puede abrir directamente la ejecución que coincide, aunque haya otra más reciente.

La pestaña **Ejecuciones** de la aplicación abre **Por rama**: una fila por rama, de sus últimas 50 ejecuciones y de su mesa de trabajo, con el estado de su última ejecución y sus ejecuciones como puntos, de la más vieja a la última (la última más grande, y la que corre late). Las filas vienen en grupos, primero lo que necesita de usted:

- **Le toca a usted**: **Por revisar** (trabajo que entregó un agente), **Lo que falló** (una ejecución que falló, o un choque con la rama principal), **Para integrar** (pasó) y **Dependencias**, plegado.
- **Corriendo o en cola**: una ejecución en marcha o esperando su turno, o un agente que tiene el encargo. Ahí no hay nada que hacer.
- **Integradas hoy**, plegado: lo que entró en el último día, con su versión, y la rama principal.
- **Otras ramas**, plegado: integradas antes de hoy, cerradas o sobrantes.

Los botones de arriba saltan a un grupo. Abra una rama para ver los pasos de su última ejecución (el que falló, en rojo; se actualizan mientras corre), sus ejecuciones (cada una abre su página) y su siguiente paso: **Revisar la entrega**, **Integrar #…** (su solicitud), **Ver qué falló**, **Abrir la solicitud**, **Volver a correr** después de una ejecución cancelada, o **Cerrar** para una sobrante. Las ramas que abre siguen abiertas mientras navega en esta pestaña. El buscador encuentra una rama por su nombre, su título, su encargo, el número de su solicitud o una confirmación. **Todas las ejecuciones** es la lista completa, con sus filtros por tipo.

## Tipos de rama {#kinds-of-branch}

En **Todas las ejecuciones**, la pestaña **Ejecuciones** de la aplicación ordena sus últimas 50 ejecuciones por el tipo de su rama, con cuántas hay de cada uno: **Todas**, **Rama principal** (las que despliegan), **Con solicitud de incorporación** (una abierta), **Arreglos**, **Funciones**, **Versiones**, **Dependencias** y **Otras ramas**. Solo aparecen los tipos que tienen ejecuciones. El filtro queda en la dirección (`?tipo=fix`), así que un enlace lo abre.

El tipo de una rama sale primero de las etiquetas de su solicitud de incorporación (la abierta o, si no hay, la más reciente), y cuando ninguna lo dice, del principio de su nombre:

| Tipo | Etiquetas de la solicitud | Ramas cuyo nombre empieza con |
|---|---|---|
| Arreglos | `bug`, `bugfix`, `fix`, `hotfix`, `defect`, `regression`, `arreglo`, `error` | `fix/`, `fix-`, `bug/`, `bugfix/`, `hotfix/`, `arreglo/`, `arreglo-` |
| Funciones | `enhancement`, `feature`, `new feature`, `función`, `mejora` | `feat/`, `feat-`, `feature/`, `funcion/`, `funcion-` |
| Versiones | `release`, `version`, `versión` | `release/`, `release-`, `version-`, `changelog-v` |
| Dependencias | `dependencies`, `deps`, `renovate`, `dependabot` | `renovate/`, `dependabot/` |

Las etiquetas se leen sin importar mayúsculas y sin un `type:` o `kind/` al principio (`Type: Bug` es un arreglo). Una etiqueta dice más que el nombre: `fix/login` con la etiqueta `enhancement` es una función. La rama principal siempre es la principal. La rama de cada ejecución lleva junto a su nombre su tipo y el número de su solicitud. Lo que GitHub dice de las solicitudes se guarda dos minutos; cuando GitHub no responde, los tipos salen solo de los nombres, y la pestaña lo dice.
