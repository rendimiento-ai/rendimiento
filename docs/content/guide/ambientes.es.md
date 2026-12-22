# Ambientes y promoción

Una aplicación puede correr cada versión primero en ambientes antes de producción, como `pruebas`, y llegar a producción solo cuando una persona la promueve. Un envío a la rama principal se despliega entonces en el primer ambiente; **Promover** lleva esa misma versión, las mismas imágenes por huella y sin construir otra vez, al siguiente, y del último a producción. El número se conserva: la n.º 78 en pruebas es la n.º 78 en producción.

Es el segundo de siete pasos de la [configuración en git](gitops.md). Una aplicación sin ambientes despliega cada envío directo a producción, como siempre.

## Declararlos {#declaring-them}

En `rendimiento.yaml`, en orden, producción al final (siempre existe, así que nombrarla es opcional):

```yaml
services:
  - name: web
    port: 3000
    domain: tienda.example.com
    secrets: [pagos]
environments:
  - pruebas
  - name: ensayo
    domain: ensayo.tienda.example.com
    replicas: 2
    size: small
  - produccion
```

Un ambiente es un nombre (una etiqueta DNS de hasta 20 caracteres, nunca `pr-<n>` ni `seco-<n>`, que son copias), o un bloque con sus ajustes sobre los de producción:

| Campo | Predeterminado | Significado |
|---|---|---|
| `name` | **obligatorio** | El nombre del ambiente. |
| `domain` | `<host>-<nombre>.<zona>` | El dominio del primer servicio ahí (`tienda.example.com` → `tienda-pruebas.example.com`). Los demás hosts toman el nombre igual. No puede ser el de producción. |
| `replicas` | 1 | Las réplicas de cada servicio ahí (0–10). |
| `size` | la cuarta parte de lo que pide producción | El tamaño de cada servicio ahí (`small`, `medium`, `large`). |
| `server` | donde la plataforma corre sus aplicaciones | Un [servidor propio](servidores.md) donde corre, por SSH, como contenedores de su Docker: el nombre que usted le dio en **Servidores propios**. |

Hasta tres ambientes antes de producción. Una aplicación con ambientes necesita al menos un servicio.

## Cómo corre cada uno {#how-each-one-runs}

Cada ambiente es una copia duradera de la aplicación, como la [copia de una solicitud](../future/previews.md): su propio objeto App y espacio de nombres, `<app>-<ambiente>` (`tienda-pruebas`), o sus propios contenedores en una computadora, en `http://<app>-<ambiente>.localhost`. Cada servicio corre una vez salvo que `replicas` diga otra cosa, sin trabajos programados, sin puertos de la red local, sin GPU y con su propia base de datos y caché, vacías.

Sus secretos son suyos: por cada secreto `X` que lee la aplicación, el ambiente recibe el `X-<ambiente>` de la aplicación (`pagos-pruebas`), nunca el `X` de producción. Guárdelos en **Configuración → Secretos** de la aplicación con ese nombre; sin él, el ambiente corre sin `X`. En un clúster, un cambio llega al ambiente de inmediato.

Las tareas de despliegue, las pruebas de navegador de la aplicación y la verificación después de desplegar corren solo en producción, por ahora.

## Promover {#promoting}

La pestaña **Versiones** de la aplicación muestra una tarjeta por ambiente: la versión que corre, su commit, desde cuándo y su salud, y **Promover n.º 78 a produccion** (administradores) cuando el siguiente ambiente aún no la tiene. La tarjeta de producción muestra su versión.

Cada tarjeta muestra también la dirección del ambiente y los pasos de la versión más nueva en camino, como una lista que se va llenando: los pasos de su ejecución (construir, probar), desplegar en el ambiente y arrancar sana; en producción, desplegar y su verificación. Se marca el paso en el que va, un paso que falló dice por qué y lleva a su ejecución, y la lista termina en **Completo**. Ya completa, se reduce a esa línea. Mientras una versión va en camino, las tarjetas se refrescan cada 3 segundos.

Promover a producción hace una versión como cualquier otra: sus tareas previas al despliegue, su verificación, su reversión automática y lo que dejan salir sus políticas. Se rechaza si producción ya corrió ese número u otro más nuevo (una [reversión](apps.md#rollback) hecha después toma un número más nuevo): volver atrás es una reversión, no una promoción.

Desde la API: `POST /api/apps/{app}/ambientes/{ambiente}/promover` con `{"number": 78}`; `GET /api/apps/{app}/ambientes` los enumera. Los agentes leen la versión de cada ambiente en `app_estado`; promover lo hace una persona.

## En el repositorio de configuración {#in-the-configuration-repository}

Con [Espejo](gitops.md) encendido, cada ambiente tiene su carpeta junto a la de producción, con los mismos dos archivos:

```
ambientes/pruebas/version.yaml
ambientes/pruebas/destino.yaml
ambientes/produccion/version.yaml
ambientes/produccion/destino.yaml
```

Promover escribe el `version.yaml` del siguiente ambiente con el mismo número y las mismas imágenes, y `promovidaDe: pruebas`. `base/rendimiento.yaml` sigue siendo el de producción.

En [Git manda](gitops.md#git-manda) funciona al revés: copiar `ambientes/pruebas/version.yaml` a `ambientes/produccion/` y fusionarlo promueve esa versión, y promover desde aquí primero la escribe en git. Cada tarjeta muestra lo que se cambió a mano en ese ambiente, con **Regresar a lo de git** y **Guardar en git**.

## Lo que aún no hace {#what-it-does-not-do-yet}

Los ajustes por ambiente viven en `rendimiento.yaml`, todavía no en `ambientes/<x>/ajustes.yaml` ni en archivos compartidos de `variantes/` en el repositorio de configuración. Promover desde aquí escribe directo en el repositorio de configuración; un paso posterior lo abrirá como una solicitud que copia `version.yaml` de un ambiente al siguiente, para que una persona la integre.
