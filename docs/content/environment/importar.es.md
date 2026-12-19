# Actualizar sin internet

Un clúster con [nada externo](sin-nada-externo.md) no puede bajar un rendimiento nuevo de GitHub ni de ghcr.io. Cada versión publica también un **paquete**: un archivo con todo lo que la actualización necesita, firmado con la llave de versiones de rendimiento. Usted lo descarga en una computadora con internet, lo lleva al clúster, y la plataforma lo revisa y ofrece actualizar como con cualquier otra versión. Es el encargo 122 (decisión 271, «Actualizar sin internet»).

Con `NADA_EXTERNO=1` es la única forma de actualizar: el botón **Actualizar a la versión #n** de un clúster que se construye a sí mismo queda apagado, porque sus imágenes vienen de fuera.

## Qué lleva un paquete {#what-it-holds}

La versión de cada lanzamiento en GitHub trae dos paquetes junto a sus programas:

| Archivo | Qué lleva |
|---|---|
| `rendimiento-<versión>.paquete` | la imagen de la plataforma para ambos procesadores (amd64 y arm64), los manifiestos (`deploy/`), las migraciones de la base de datos y las notas de la versión |
| `rendimiento-<versión>-osv.paquete` | los volcados de OSV de npm, PyPI y Go, del día en que se publicó la versión, para el [espejo de OSV](espejo-osv.md) |

Un paquete es un archivo tar. Sus dos primeras entradas son `SHA256SUMS`, la suma de cada archivo que lleva, y `SHA256SUMS.sig`, su firma: la misma llave y la misma revisión que las de las [versiones que instala una computadora](deploy.md#knowing-a-new-version-is-published). La plataforma revisa primero la firma y luego cada archivo contra su suma mientras lo lee. Un paquete con una firma mala se rechaza antes de usar nada de él; un archivo cambiado después de firmarse, uno que falta o uno que no está en la lista hacen fallar el paquete entero.

## Importarlo {#importing}

En **Entorno → Actualizaciones**, abra **Importar versión**, elija el archivo `.paquete` y presione **Subir el paquete**. Solo lo ven los administradores de la plataforma. La página envía el archivo en piezas de hasta 16 MB (una imagen para dos procesadores pesa unos cientos de MB), y el servicio de control lo lee en segundo plano: la fila dice **esperando a leerse**, **leyéndose** y luego **lista** con la versión, sus procesadores y su tamaño, o **falló** y por qué.

Mientras lo lee, la plataforma:

1. revisa la firma de `SHA256SUMS`;
2. carga las capas y los manifiestos de la imagen en el registro del clúster (`REGISTRY`), en el repositorio `rendimiento` (`IMPORTAR_REPO`), con la etiqueta `importada-<versión>`;
3. carga cada volcado de OSV en el espejo, y reemplaza el volcado de ese ecosistema en un solo paso.

Lo que se cargó antes de una falla se queda (una capa en el registro, un volcado cuya propia suma coincidió), pero la versión no se ofrece.

### Desde una carpeta {#from-a-folder}

Un paquete también puede llegar sin el navegador: ponga `IMPORTAR_DIR` en el servicio de control con una carpeta que pueda leer (un volumen, un NAS montado en el pod) y deje ahí los archivos `.paquete`. El servicio de control mira cada 15 segundos, espera a que un archivo lleve 30 segundos sin cambiar (todavía se está copiando) e importa cada uno una vez por su nombre, tamaño y hora: el mismo archivo puesto de nuevo con otra fecha se importa otra vez. Las filas dicen el nombre del archivo.

## Actualizar {#updating}

Un paquete que está **lista** tiene un botón **Actualizar a <versión>** en su fila, y cuando es la versión más nueva también es el botón de **Entorno → Actualizaciones**. Hace lo mismo que [Actualizar desde la página Entorno](deploy.md#updating-from-the-environment-page): los Deployments de la plataforma apuntan a la imagen importada, por su resumen en el registro del clúster (`<registro>/rendimiento@sha256:…`), cada uno se renueva sin interrupción, los procesos nuevos aplican sus migraciones y la página se recarga cuando responde la versión nueva. La cifra **Plataforma** dice entonces el nombre de la versión.

El botón solo cambia la imagen. Cuando los manifiestos de la versión cambiaron (un CRD, los permisos), tómelos del paquete y aplíquelos como lo hace `make deploy`:

```sh
tar -xf rendimiento-<versión>.paquete deploy
```

La página no dice si cambiaron para una versión importada: compara commits en GitHub, al que no llega. Las notas de la versión sí lo dicen.

## Ajustes {#settings}

| Ajuste | De inicio | |
|---|---|---|
| `IMPORTAR_DIR` | vacío (apagado) | la carpeta cuyos paquetes se importan solos, en el servicio de control |
| `IMPORTAR_REPO` | `rendimiento` | el repositorio del registro del clúster al que van las imágenes |
| `REGISTRY`, `REGISTRY_INSECURE` | | el registro del clúster, como para las construcciones |

Los paquetes se leen en el servicio de control (`rendimiento-control`, o el único Deployment). Las piezas subidas esperan en la base de datos de la plataforma hasta que se leen, y luego se borran.

## Hacer un paquete {#making-one}

El flujo `binarios` hace ambos paquetes con cada etiqueta `v*`, cuando el secreto `FIRMA_VERSIONES` está puesto, y los adjunta al lanzamiento. A mano, con la misma llave:

```sh
docker buildx build --platform linux/amd64,linux/arm64 --provenance=false \
  --output type=oci,dest=imagen.tar .
mkdir imagen && tar -xf imagen.tar -C imagen
FIRMA_VERSIONES=… go run ./hack/paquete -version 0.3.0 -sha "$(git rev-parse HEAD)" \
  -imagen imagen -deploy deploy -migraciones internal/store/migrations \
  -o rendimiento-0.3.0.paquete
```

Un paquete firmado con otra llave se rechaza, así que una bifurcación que publica sus propias versiones construye rendimiento con su propia llave pública (`internal/firma`).

## Lo que todavía no cubre {#not-covered}

- **Un S3 local** como origen de los paquetes: déjelos mejor en una carpeta que monte el servicio de control.
- La página no compara los manifiestos de una versión importada con los aplicados.
