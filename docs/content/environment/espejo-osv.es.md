# El espejo de OSV {#the-mirror-of-osv}

La [revisión de seguridad](../guide/seguridad.md) de cada ejecución y el informe de cada [actualización de dependencias](../guide/al-dia.md) buscan las vulnerabilidades conocidas de las dependencias en [OSV](https://osv.dev). Con `NADA_EXTERNO=1` rendimiento no llega a osv.dev, así que contesta desde un **espejo de OSV en casa**: los volcados de la base de OSV que usted sube, servidos por el propio rendimiento con la misma API, sin que nada salga. Es el encargo 169 (decisión 303, «OSV con espejo»).

De un ecosistema sin volcado nunca se dice que está limpio: sus dependencias aparecen en **No se revisó**, igual que con `OSV_URL=off`.

## Cuándo contesta el espejo {#when}

| `OSV_URL` | `NADA_EXTERNO` apagado | `NADA_EXTERNO=1` |
|---|---|---|
| vacío | osv.dev | el espejo en casa |
| `espejo` | el espejo en casa | el espejo en casa |
| una dirección dentro (un espejo propio) | esa dirección | esa dirección |
| una dirección fuera | esa dirección | rechazada: contesta el espejo en casa |
| `off` | no se revisa | no se revisa |

[Lo que sale de aquí](deploy.md#what-leaves-here) muestra la fila **Avisos de seguridad (OSV)** como local mientras contesta el espejo en casa, con la fecha de cada volcado.

## Cargar un volcado {#loading}

OSV publica un zip por ecosistema, actualizado cada día. En una computadora con internet, descargue los que usan sus aplicaciones:

```sh
# npm, PyPI, Go, crates.io, Maven, RubyGems, NuGet, Packagist
curl -O https://osv-vulnerabilities.storage.googleapis.com/npm/all.zip
```

Luego, en **Entorno → Ajustes**, abra **Espejo de OSV**, elija el ecosistema, escoja el `all.zip` que descargó y oprima **Subir el volcado**. La página manda el archivo en partes de hasta 16 MB (el volcado de npm pasa de 200 MB), y la plataforma lo lee en segundo plano: la fila dice **esperando a leerse**, **leyéndose** y luego **en uso**, con la fecha del volcado y cuántos avisos tiene. Solo lo ven los administradores de la plataforma.

La fecha de un volcado es el cambio más reciente de cualquiera de sus avisos. Es lo que dice cada hallazgo: «revisado contra el espejo del 2026-12-01».

Un volcado que no se puede leer (no es un zip, o es de otro ecosistema) dice **falló** y por qué; el volcado que estaba en uso, si había uno, sigue en uso. **Quitar** saca un ecosistema del espejo: de sus dependencias se vuelve a decir que no se revisaron.

## Mantenerlo al día {#updating}

Vuelva a subir el `all.zip` del ecosistema: el volcado nuevo reemplaza al viejo de una vez, en un solo paso, y nunca se contesta con uno a medio cargar.

A un volcado de más de 7 días le faltan los avisos más nuevos, así que una revisión contra él puede verse más limpia de lo que está. La plataforma lo avisa en su registro, que sale en la página **Problemas** y en la campana, cada pocas horas hasta que se sube uno más nuevo, y con eso se cierra el aviso; la página Entorno lo marca como **viejo**. Solo avisa mientras contesta el espejo: si los avisos vienen de osv.dev, o están apagados, la página dice **El espejo no está en uso**, los volcados solo quedan guardados y no hay nada que subir. `OSV_ESPEJO_DIAS` cambia los 7 días.

Los volcados también llegan con las actualizaciones de la plataforma: cada versión publica `rendimiento-<versión>-osv.paquete`, con los volcados de npm, PyPI y Go de ese día, firmado como la versión misma. Impórtelo en **Entorno → Actualizaciones → Importar versión** ([Actualizar sin internet](importar.md)), y cada volcado que trae reemplaza el de su ecosistema. Para otro ecosistema, o un volcado más nuevo, súbalo a mano como arriba.

## Dónde vive {#where}

Los volcados viven en la base de datos de la plataforma, una fila por paquete y aviso. No se escribe nada en los pods de la plataforma, y no corre ningún otro servicio. En [una sola computadora](../reference/config.md#on-one-computer) el espejo funciona igual.
