# Pruebas

## Los tipos de pruebas {#the-kinds-of-tests}

```mermaid
flowchart LR
    unit[Pruebas unitarias<br/>funciones puras, imitaciones] --> golden[Archivos de referencia<br/>salida de la generación]
    golden --> envtest[envtest<br/>servidor de la API + etcd reales]
    envtest --> store[Pruebas del almacén<br/>Postgres real]
    store --> itest[Integración<br/>construcciones reales en el clúster]
    itest --> live[Comprobaciones en vivo<br/>vigilancia durante las migraciones]
```

| Tipo | Dónde | Necesita | Qué demuestra |
|---|---|---|---|
| **Unitarias** | cada paquete | nada | el análisis, la validación, la planeación, la detección, las huellas, la lectura de registros… |
| **De referencia** | `internal/render` (`testdata/*.golden.yaml`) | nada | los objetos de Kubernetes exactos en que se convierte una especificación |
| **envtest** | `internal/controller`, `internal/platform` | un servidor de la API y un etcd de prueba (los descarga `setup-envtest`) | los controladores contra una API de Kubernetes real: aplicar, adoptar, podar, ganchos, necesidades, finalizadores |
| **Del almacén** | `internal/store`, `internal/api`, `internal/platform` | Postgres (`TEST_DATABASE_URL`) | el SQL, las migraciones, la cola de ejecuciones, las sesiones |
| **De integración** | `internal/pipeline` (etiqueta de construcción `integration`) | el grupo de BuildKit del clúster | una construcción real con Dockerfile y una real con Railpack, enviadas con huella |
| **De la aplicación de Windows** | `escritorio` (un módulo aparte) | nada | el paquete `wsl` contra un `wsl.exe` falso, y que la aplicación compila para Windows ([Preparación](setup.md#the-windows-app)) |
| **Del inicio rápido** | `hack/ci-inicio-rapido.sh`, en GitHub Actions (`inicio-rapido.yml`) | una máquina amd64 nueva con systemd y sudo | el instalador para una computadora, sin motor de contenedores y con Docker: rendimiento responde; luego se despliega la app de ejemplo (`rendimiento-ai/hola`) hasta que su dirección responde, con un sustituto de las páginas de GitHub (`hack/github-de-prueba.py`); cuánto tardó cada parte (avisos en la ejecución; más de diez minutos es una falla) y el desinstalador. Corre cuando cambia el instalador o la prueba, con el programa construido de ese commit, y después de cada versión, con la versión publicada |
| **Del inicio rápido en un clúster** | `hack/ci-inicio-rapido-k3d.sh`, en GitHub Actions (`inicio-rapido-k3d.yml`) | una máquina amd64 nueva con Docker | los comandos del inicio rápido para k3d: un clúster con su registro, el chart de ese commit con la imagen construida de él; rendimiento responde en `rendimiento.localhost:8080`, se despliega la app de ejemplo hasta que `http://hola.localhost:8080` responde y rendimiento muestra esa dirección, con el mismo sustituto de las páginas de GitHub; cuánto tardó cada parte (más de diez minutos es una falla), y el clúster se borra. Corre cuando cambia el chart, `internal/render` o la prueba |
| **De la interfaz** | `web` | Node | que el TypeScript compila (`npm run typecheck`) |
| **En el navegador** | `web/e2e` | Playwright, Postgres, Go | la interfaz y la API de verdad en un navegador, en inglés y en español: «Nueva app» con cada ejemplo de `internal/spec/ejemplos`, luego cada página del menú, sin errores en el navegador ni respuestas 500 de la API ([abajo](#browser-tests)) |

## Ejecutarlas {#running-them}

```bash
make test-remote                                 # todo, en un nodo trabajador (use esta)
go test ./internal/spec ./internal/render        # paquetes ligeros, bien en cualquier lado
go test ./internal/render -run Golden -update    # reescribe los archivos de referencia tras un cambio intencional
make itest                                       # construcciones reales en el grupo de BuildKit (minutos)
```

## Pruebas remotas {#remote-tests}

`make test-remote` (`hack/test-remote.sh`) corre los pasos de `make test` en un pod en un nodo trabajador, porque compilar y correr envtest en `main` (el plano de control) hace lento a todo el clúster:

```bash
--8<-- "hack/test-remote.sh:95:115"
```

1. Se crea un pod con tres contenedores en `rendimiento-builds`, lejos del plano de control y de cualquier nodo en `TEST_EXCLUDE_NODES`: **go** (las herramientas), **node** (la revisión de tipos) y **postgres** (un acompañante que las pruebas del almacén usan en `localhost`).
2. Un volumen de **caché local del nodo** (`rendimiento-test-cache`, local-path) guarda entre ejecuciones los módulos de Go, la caché de construcción, los programas de envtest y la caché de npm; la primera ejecución lo llena (unos 20 minutos), las siguientes lo reutilizan.
3. El árbol de trabajo, **incluidos los cambios sin confirmar**, se manda como un archivo tar.
4. `hack/ci-test.sh` corre `controller-gen`, `go vet` y `go test -p 1 ./...`, y después el módulo de la aplicación de Windows (`escritorio/`); luego corre `npm run typecheck`, y su salida llega aquí en vivo:

    ```bash
    --8<-- "hack/ci-test.sh:pruebas"
    ```

5. Los archivos regenerados se copian de vuelta, así el repositorio coincide con lo que se probó.
6. Se borra el pod.

`-p 1` corre los paquetes uno tras otro: las pruebas del almacén, de la plataforma y de la API comparten una base de datos. En cada envío no: `CI_PARTE` reparte el script en tres pasos, cada uno con su base de datos (abajo).

El envtest de `internal/controller` corre al final, solo: después de los demás paquetes y antes de `escritorio/`. Junto a las pruebas del almacén y su Postgres, a otro envtest o a una compilación, su etcd a veces tardaba más de sus 15 segundos en aplicar una escritura (`etcdserver: request timed out`), y una sola de esas escrituras, mientras se instalaban los CRD, hacía fallar todas las pruebas del paquete; al reintentar, pasaba. Solo, tiene para sí los núcleos del paso.

Las pruebas del almacén, de la plataforma y de la API migran una base de datos una sola vez por paquete (`<db>_plantilla`, dos veces, porque migrar debe poder repetirse sin error) y le dan a cada prueba una copia (`CREATE DATABASE … TEMPLATE`), que se borra al terminar la prueba: `pgprueba.Base`, en `internal/pgprueba`. Ya migrada, la plantilla se cierra a las conexiones (`ALLOW_CONNECTIONS false`): una sesión sobre ella, de autovacuum o una conexión que un servidor ocupado no había terminado de cerrar, hacía fallar la copia a los 5 s («being accessed by other users»), así que nadie se conecta a ella, una copia que aun así choca se intenta de nuevo unas veces, y cada instrucción se rinde a los dos minutos con su motivo en vez de gastar los diez del paquete. Una migración nueva cuesta una instrucción más, no una más por prueba, y cada prueba empieza con una base de datos vacía y migrada, escriban lo que escriban las anteriores. Además, `hack/ci-test.sh` se conecta con `synchronous_commit=off`, porque una base de datos desechable no necesita esperar a su disco al confirmar cada transacción. Borrar el esquema y migrar de nuevo en cada prueba había hecho que las pruebas del almacén tardaran de seis a ocho minutos en un nodo ocupado, y las de la API, cuatro.

## En cada envío {#on-every-push}

El repositorio de rendimiento es una aplicación más de rendimiento: su `rendimiento.yaml` incluye el libro (un servicio) y la imagen de la plataforma (`builds: platform`). Así, cada envío y cada solicitud de incorporación también corre el mismo `hack/ci-test.sh`, como el paso `platform:test`, con un Postgres desechable (`postgres: true`) y una caché que se conserva (`cache: true`); después `platform:build` construye la imagen, cuyo Dockerfile corre `npm run typecheck`. El resultado es la comprobación de la confirmación en GitHub. En la integración continua, el script también falla si no se confirmaron los archivos generados (deepcopy, CRD) (`CHECK_GENERATED=1`). rendimiento nunca corre una solicitud de cambios **desde un fork** (su código correría con el token de la instalación); `.github/workflows/forks.yml` le corre `hack/ci-test.sh`, el libro y las pruebas en el navegador en las máquinas de GitHub, sin secretos. Para probar cambios **sin confirmar**, se sigue usando `make test-remote`. Vea [Cómo se construye rendimiento a sí mismo](../environment/deploy.md#rendimiento-builds-itself).

## Pruebas en el navegador {#browser-tests}

Las tareas `interfaz-en` e `interfaz-es` de `rendimiento.yaml` corren `hack/ci-interfaz.sh` (un idioma cada una, `PROYECTO`, al mismo tiempo) en la imagen de Playwright en cada envío, con el Postgres desechable y la caché de la tarea (ahí se instala Go la primera vez). Construye la interfaz y `hack/interfaz`, un servidor con la API de verdad sobre esa base vacía, como en una computadora sin Kubernetes, y un GitHub falso que sirve cada ejemplo de `internal/spec/ejemplos` como repositorio (y uno sin `rendimiento.yaml`). Inicia la sesión de una persona, y Playwright recorre las páginas (`web/e2e`). Cada prueba falla ante un error lanzado en el navegador, un error en la consola o una respuesta de la API de 500 o más, aunque lo que buscaba sí estuviera. Un tipo nuevo de aplicación solo necesita su ejemplo: la prueba del asistente los recorre todos. Los tipos no se revisan aquí: lo hace `platform:build` en el mismo envío. La primera vez en un nodo, su caché está vacía y compilar el servidor tarda unos 14 minutos en una Raspberry Pi; después, menos de dos. El registro dice cuál fue el caso: «none is known there yet» (ninguna todavía) o «last used … ago» (usada hace …). La tarea pide dos núcleos, y las pruebas esperan hasta 30 segundos lo que buscan (dos minutos una prueba completa): con el clúster ocupado, un núcleo y esperas más cortas hacían fallar pruebas que estaban bien. No se reintentan, porque comparten una sola base de datos y un segundo intento encontraría lo que hizo el primero.

## Escribir pruebas {#writing-tests}

### Pruebas unitarias: con tablas {#unit-tests-table-driven}

```go
for _, tc := range []struct{ yaml, want string }{
	{"services: [{name: a, lan: {ip: 8.8.8.8}}]", "private IPv4"},
} { … }
```

Diga en el mensaje de fallo qué se está comprobando, e incluya el valor obtenido y el esperado.

### Imitaciones en lugar de simulacros {#fakes-over-mocks}

El código depende de interfaces pequeñas, así que las pruebas le pasan imitaciones sencillas: un `fakeExec` que anota el orden de ejecución, un `fakeDNS` que guarda los registros en un mapa, un `fakeGit` que sirve un `fstest.MapFS`, un resolvedor `fakeSRV`, un `httptest.Server` que hace de repositorio de Helm. No hace falta ningún marco de simulacros.

### envtest {#envtest}

`setup(t)` / `setupAddons(t)` arrancan un servidor de la API y un etcd reales, instalan los CRD de `deploy/crds`, arrancan el administrador con el controlador que se prueba y devuelven un cliente. Las pruebas crean objetos y usan `eventually(t, what, cond)` para esperar (hasta 20 segundos) a que el controlador actúe.

envtest **no tiene kubelet ni más controladores que los suyos**: los pods nunca corren, los Deployments nunca quedan listos, la recolección de basura nunca ocurre. Las pruebas hacen esos papeles cuando hace falta: `TestAddonHooks` marca los pods de los ganchos como *Succeeded* o *Failed* actualizando su estado.

### Archivos de referencia {#golden-files}

`render_test.go` genera una especificación y compara el YAML con `testdata/*.golden.yaml`. Ante un cambio intencional: corra con `-update` y luego **lea las diferencias** antes de confirmar; es la revisión más clara posible de cómo se verán las cargas de trabajo de los usuarios.

## Lo que todavía no está cubierto {#what-is-not-covered-yet}

- la interfaz más allá de «Nueva app» y de abrir cada página (ejecuciones, versiones, ajustes);
- pruebas de punta a punta de toda la plataforma en un clúster desechable (incorporar, enviar, publicar, revertir);
- pruebas de carga de la cola de ejecuciones y de muchas construcciones simultáneas.

Están en la [hoja de ruta](../future/roadmap.md).
