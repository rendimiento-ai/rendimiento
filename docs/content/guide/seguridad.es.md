# La revisión de seguridad de cada ejecución {#security-review}

En cada ejecución de cada aplicación se lee el código en busca de problemas de seguridad antes de liberar nada: las dependencias con vulnerabilidades conocidas, la imagen base y su entorno de ejecución, los secretos escritos en el código, la configuración insegura en el código y en `rendimiento.yaml`, y la configuración que rendimiento genera a partir de ella. Cada hallazgo dice qué es, qué tan grave es, por qué importa, dónde está y cómo arreglarlo. Una vulnerabilidad crítica o un secreto detienen el despliegue hasta que se arreglan o una persona los deja pasar diciendo por qué; todo lo demás solo avisa.

## Lo que lee {#what-it-reads}

La revisión lee los archivos del commit de la ejecución (se saltan los binarios y los archivos de más de 8 MB):

- **Dependencias:** cada versión de los archivos de bloqueo y manifiestos de la aplicación (`package-lock.json`, `package.json`, `requirements*.txt`, `poetry.lock`, `uv.lock`, `Pipfile.lock`, `go.mod`, `Cargo.lock`), consultadas a [OSV](https://osv.dev) en un solo lote. Un aviso sin gravedad cuenta como medio.
- **Imagen base y entorno de ejecución:** cada `FROM` del Dockerfile y la versión del entorno que nombra el repositorio (la etiqueta de la imagen, `go.mod`, `.python-version`, `.nvmrc`). Una imagen sin etiqueta o con `:latest`, y un entorno que ya terminó su vida útil (Python, Node, Go, Ruby…), son hallazgos.
- **Secretos:** tokens con una forma conocida (llaves de la nube, GitHub, Slack, Stripe, llaves privadas…) y valores largos que parecen aleatorios asignados a nombres como `password`, `secret`, `token` o `api_key`. Un valor que dice que es de relleno (`example`, `changeme`, `${VAR}`…) no lo es, ni uno inventado a mano (ocho letras o dígitos seguidos, como `abcdefgh` o `23456789`, que un secreto generado prácticamente nunca tiene), ni código donde el lenguaje pondría comillas a un valor (`token: map[…]{}` en Go, Python, JavaScript…; en `.env` y YAML un valor sin comillas sí cuenta), ni una línea que dice `example` en un archivo de pruebas (`_test`, `test_`, `.spec.`, `.test.`, o bajo `test/`, `tests/`, `testdata/`, `fixtures/`). **Un secreto nunca se muestra completo:** el hallazgo da su archivo, su línea y los primeros y últimos caracteres.
- **Configuración insegura en el código:** cookies sin `Secure` o sin `HttpOnly`, `SameSite=None`, la depuración encendida, certificados TLS que no se revisan y CORS abierto a cualquier origen con credenciales.
- **La configuración que genera rendimiento:** de `rendimiento.yaml`, HTTPS sin forzar en un ingress, CORS abierto con credenciales, la depuración encendida en `env` y un secreto escrito en `env` en lugar de cargarse con `secretEnv`.

Los encabezados de seguridad que manda cada ingress (Seguridad 1) se revisan en la copia corriendo, más abajo: [Con la aplicación corriendo](#running-copy).

## Cada hallazgo {#each-finding}

Cada hallazgo lleva su categoría del [OWASP Top 10 (2021)](https://owasp.org/Top10/), para que el mismo tipo de problema se lea igual en todas partes:

| Tipo | Categoría OWASP |
| --- | --- |
| Una dependencia con una vulnerabilidad conocida, una imagen sin versión, un entorno que terminó su vida útil | A06 Componentes vulnerables y desactualizados |
| Un secreto en el código o en `rendimiento.yaml` | A07 Fallas de identificación y autenticación |
| TLS sin revisar, HTTPS sin forzar | A02 Fallas criptográficas |
| Cookies, depuración, CORS | A05 Configuración de seguridad incorrecta |

Luego su **gravedad** (crítica, alta, media o baja), la **razón** por la que importa, la **evidencia** (el archivo y la línea, o el paquete, su versión y el aviso) y el **arreglo**.

## Lo que detiene el despliegue {#what-stops}

Un aviso **crítico** o un **secreto** detienen la ejecución: en la rama principal no se libera nada, y la ejecución falla con el motivo (`no se desplegó: la revisión de seguridad lo detiene: …`); en cualquier otra rama la ejecución falla igual, para que el problema se vea antes de integrarlo. Cualquier otro hallazgo solo avisa, y la ejecución sigue.

## Dejar pasar un hallazgo {#letting-through}

Una persona que puede integrar puede dejar pasar un hallazgo que detiene desde la página de la ejecución (**Dejarlo pasar**), diciendo por qué; en una ejecución que despliega, solo un administrador de la aplicación. El pase queda escrito con quién lo dio, cuándo y por qué, como una [retención](renovate.md#holding-back), y es para ese hallazgo en esa aplicación: el mismo secreto o aviso en ejecuciones posteriores también pasa, hasta que alguien **levanta** el pase en la página de la aplicación. Cuando ya nada detiene la ejecución, rendimiento la reintenta, conservando los pasos que pasaron, y el despliegue sigue.

Una configuración que es insegura a propósito también puede decirlo en el código, como se le dice a un linter: `//nolint:gosec // por qué` (o `#nosec G402 -- por qué`, `# nosec B501 -- por qué`) en la misma línea. La revisión no avisa de esa línea, porque la razón está en el código, donde la lee quien revisa el cambio; una marca sin razón después no cuenta. Esto solo calla los avisos de configuración insegura: un secreto o un aviso de seguridad solo los deja pasar una persona, como arriba.

Las reglas de cookies tampoco cuentan una frase que nombra una configuración (`A cookie with SameSite=None`, `SameSite=None sends…`): una palabra justo antes o después, con un espacio de por medio, es texto sobre las cookies, no una cookie.

## Dónde se ve {#where-it-shows}

- **La página de la ejecución:** la revisión de esa ejecución, lo que la detuvo, los hallazgos con su evidencia y su arreglo, y lo que se revisó y lo que no.
- **La página de la aplicación:** la última revisión de la rama principal y los pases vigentes, con **Levantar**.
- **La campana:** una aplicación cuya última ejecución de la rama principal está detenida por la revisión.
- **Agentes:** `ejecucion_leer` da la revisión de la ejecución (`seguridad`), y `app_estado` la última de la rama principal con su ejecución.

Los hallazgos que se arreglan con un mismo cambio van en un solo renglón, lo más grave primero: los veintidós avisos de un paquete son «Actualizar a la 8.0.2: resuelve los 22». Lo que detiene el despliegue va antes y aparte; lo que una persona dejó pasar queda plegado al final. Los botones de arriba dejan solo una gravedad, y cada renglón se abre para ver su detalle.

Cada renglón ofrece **Mandar un agente a arreglarlo**, un encargo por todo lo que contiene, con lo que costaría según el precio que el [estimador](ai.md) le pone a un encargo; abre un encargo con la evidencia de los hallazgos, nunca con el valor del secreto.

## Con la aplicación corriendo {#running-copy}

Cuando las revisiones de una rama corren [en seco contra una copia suya](../future/previews.md#en-seco) (la copia de su solicitud de incorporación, o una copia corta hecha para ellas), la revisión también mira esa copia cuando ya corre el commit, desde fuera, como la vería cualquiera en internet. Solo lee: cada petición es un `GET` o un `OPTIONS`, va a la dirección de la copia o a su servicio dentro del clúster, nunca a producción, y no escribe ni borra nada. Mira:

- **Encabezados de seguridad:** los que la plataforma pone en la dirección de la aplicación (cuando el ingress los deja pasar, `ENCABEZADOS_INGRESS=1`) y los de la propia aplicación. Una aplicación que no manda ninguno propio igual muestra los de la plataforma; si falta uno, es un hallazgo medio.
- **TLS:** la versión y el certificado con que responde la dirección, si acepta una versión vieja de TLS (1.0 o 1.1), un certificado a punto de vencer, y si el HTTP simple se manda a HTTPS. Una copia cuyo certificado aún se está emitiendo lo dice en **No se revisó**, no como hallazgo.
- **Lo que responde sin iniciar sesión:** `/.env`, `.git`, la consola de un depurador (`/console`, `/debug`), `pprof` y `expvar` de Go, el actuator de Spring, `/metrics` en la dirección, el estado del servidor de Apache, `phpinfo()`, listados de carpetas, la documentación de la API, páginas de administración que no piden contraseña, y las rutas que el código de la aplicación pone detrás de un inicio de sesión (`@login_required`, `requireAuth`, `[Authorize]`…). Antes pide una página que no puede existir, así que una aplicación que responde la misma página en cualquier ruta (una aplicación de una sola página) no da hallazgos.
- **Cookies** que la copia pone de verdad, sin `Secure`, `HttpOnly` o `SameSite` (el nombre de la cookie, nunca su valor), **errores** que muestran una traza o la versión del servidor, y **CORS** en las respuestas reales: un origen devuelto tal cual con credenciales.

Cada hallazgo tiene su categoría de OWASP, gravedad, motivo y arreglo, como los demás, y su evidencia es la petición y lo que regresó, sin secretos: un `.env` abierto muestra cuántas variables tiene y sus nombres, nunca sus valores. Un `.env` abierto o la consola de un depurador son **críticos**: la copia falla, así que la rama no se integra sola (la revisión de GitHub espera, como cuando falla una revisión en seco), y la página de la ejecución lo muestra en **La revisión de seguridad de la copia corriendo detiene esta rama**. Una persona que puede integrar lo deja pasar ahí, diciendo por qué, con un pase como cualquier otro; cuando ya nada la detiene, la copia pasa y la revisión se pone en verde. Todo lo demás solo avisa.

Se ve en la página de la ejecución, debajo de las revisiones de la copia, y los agentes la leen en la ejecución (`dry.copy.seguridad` en `ejecucion_leer`).

## Nada externo {#nothing-external}

Los avisos vienen de OSV. En el modo [«nada externo»](../environment/sin-nada-externo.md) vienen del [espejo de OSV en casa](../environment/espejo-osv.md), y cada hallazgo dice la fecha del volcado contra el que se revisó; un ecosistema sin volcado, o `OSV_URL=off`, no se revisa, y la revisión lo dice en **No se revisó**; el resto de la revisión sí corre. `OSV_URL` también puede apuntar a un espejo de OSV propio dentro. Cuando no se puede leer el código mismo, la revisión lo dice y no detiene la ejecución.
