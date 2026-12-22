# Renovate

[Renovate](https://docs.renovatebot.com) mantiene las dependencias al día: encuentra actualizaciones (npm, pip, módulos de Go, Maven, imágenes base de Docker, versiones de paquetes de Helm en Ansible…) y abre una solicitud de incorporación por cada una. rendimiento lo ejecuta como un **complemento integrado** (`internal/renovate`).

## Cómo se ejecuta {#how-it-runs}

- Según una **programación** (cron, en UTC; de forma predeterminada `0 5 * * *`) o con **Ejecutar ahora**.
- Cada ejecución es un pod en el espacio de nombres aislado de construcción, con un **token nuevo de la aplicación de GitHub** válido por una hora. No hay ningún token personal que pueda vencer o filtrarse.
- Las confirmaciones y las solicitudes vienen del bot de la aplicación (`<nombre-de-la-aplicación>[bot]`) y se firman a través de la API de GitHub (confirmaciones verificadas).
- Cubre cada aplicación que tiene encendido su interruptor de **Actualizaciones de dependencias** (en la página de la aplicación o en la de Complementos), más los **otros repositorios** que aparecen en la configuración (por ejemplo `example/infra`).
- Su **configuración** (`config.js`) se edita en la página Complementos; rendimiento pone por su cuenta el token, los repositorios y la identidad.
- Cada ejecución registra, por repositorio, el resultado, las solicitudes abiertas, las integradas y los errores, más un registro legible. El nivel de registro se puede poner en *debug* para ver por qué pasó algo.

## El ciclo con la integración continua {#the-loop-with-ci}

```mermaid
flowchart LR
    R[Ejecución de Renovate] -- "abre la rama renovate/* y su solicitud" --> GH[GitHub]
    GH -- aviso web de envío --> CI[rendimiento construye la rama]
    CI -- comprobación ✓ --> GH
    R2[siguiente ejecución de Renovate] -- "integra sola las de parche y menores<br/>cuando pasan las comprobaciones" --> GH
    GH -- envío a main --> Deploy[rendimiento despliega]
```

La configuración actual integra sola las actualizaciones **de parche y menores** en cuanto pasan las comprobaciones de rendimiento, excepto las etiquetas **menores y mayores de Docker** (un nuevo entorno de ejecución del lenguaje puede romper las construcciones) y las **menores y mayores de SQLAlchemy** (la 2.1 cambió el controlador predeterminado de Postgres). Las actualizaciones mayores siempre lo esperan a usted. Los repositorios sin una aplicación en rendimiento (como `main_configs`) no tienen comprobación de construcción. Una actualización de una carpeta que ningún paso construye ni prueba (una app `mobile/` sin paso propio) recibe una comprobación *Action required* en lugar de una en verde, así que Renovate la deja para una persona: vea [Lo que ningún paso prueba](builds.md#what-no-step-tests).

Una actualización de una imagen base cuya versión nueva todavía no sale para la arquitectura de su clúster la espera y corre otra vez por sí sola: vea [Una imagen base que todavía no sale para su clúster](builds.md#base-image-architecture).

!!! warning "Que se construya no significa que funcione"
    En las aplicaciones sin pruebas, la comprobación solo demuestra que la imagen se construye. Una actualización todavía puede descomponerse al ejecutarse, como le habría pasado a wellness con SQLAlchemy 2.1. Agregue pruebas, o excluya de la integración automática los paquetes riesgosos en la configuración.

## Probada corriendo {#tested-running}

Una construcción que pasa todavía puede no arrancar: la actualización se construye, sus pruebas pasan, y la versión se cae en cuanto corre con la configuración de producción (un OpenTelemetry que inyecta la plataforma, por ejemplo). Por eso, en una aplicación con [vistas previas](../future/previews.md), toda actualización de dependencias (una rama de Renovate, una de Dependabot) se **prueba corriendo** en una copia corta de sí misma antes de integrarla, aunque la aplicación no declare pruebas con `dryRun`. La ejecución la espera, en este orden:

1. **Compilada y probada:** los pasos de la ejecución, como en cualquier rama.
2. **Igual que producción:** la copia lleva lo que llevan los pods de producción: la inyección de observe, las variables de la aplicación (la variante `-preview` de cada secreto) y una base de datos propia, nunca la de producción. Una copia es un entorno nuevo, como la primera versión de una aplicación, así que ahí no corren las tareas de antes del despliegue: una aplicación que migra al arrancar también migra su copia.
3. **Arrancó y quedó lista:** cada pod de la copia corre el commit y está listo, dentro del tiempo límite del despliegue; luego la copia pasa las mismas revisiones que la verificación de una versión, durante un minuto, en sus direcciones dentro del clúster (su dirección pública puede estar esperando todavía su certificado).
4. **Pruebas de después:** las pruebas propias de la aplicación (siempre apuntan a la copia) y sus tareas de después del despliegue, salvo una con `service:` y una cuyo comando o variables nombren uno de los dominios de la aplicación, que llegaría a producción. Las que no tienen `dryRun` solo avisan: no se escribieron para una copia, cuya base de datos empieza vacía. Márquela con `dryRun: true` para que detenga la actualización.

Cuando la copia no arranca, o no pasa sus revisiones, rendimiento guarda lo que mostraron sus pods (su estado, sus últimas líneas y los eventos), borra la copia, y la comprobación de GitHub queda en **Action required**: la integración automática de Renovate espera, y rendimiento no la integra por sí solo. Una que no se pudo probar en absoluto (sin lugar para la copia en `previews.max`) se trata igual. Una persona todavía puede integrarla con **Integrar de todos modos** en la página de la ejecución, lo que queda anotado en la Ruta. La página de la ejecución y el informe de la actualización en [Al día](al-dia.md) muestran las cuatro casillas como la franja **Probada corriendo**.

Cada actualización lleva además un informe en la pestaña Caminos de la aplicación: qué fallaría, qué cambiaría y cuánto, y un botón para que un agente adapte la aplicación a ella. Vea [Poner una aplicación al día](al-dia.md).

## Retener una actualización {#holding-back}

Algunas actualizaciones todavía no conviene tomarlas: pandas 3 quita una API que usa la aplicación, y adaptarla cuesta más de lo que trae hoy. Revertir la actualización en la rama principal, o fijar ahí la versión vieja, no dura: Renovate la vuelve a proponer, y el siguiente agente no sabe por qué se fijó. En lugar de eso, la aplicación **la retiene** con una *retención*:

- **Qué:** la dependencia, como la nombra Renovate, y las versiones que Renovate todavía puede proponer (`allowedVersions`, como `<3`), con la versión retenida si hay una.
- **La decisión:** *esperar* (se toma después) o *no tomarla*.
- **El porqué y la evidencia:** qué rompe o qué costaría, la línea del registro y la ejecución que lo muestran.
- **Quién decidió y cuándo se revisa:** cuando un aviso de seguridad toque la versión que se queda (lo de siempre), en una fecha, o cuando una versión diga corregir el motivo.

Una persona que puede integrar retiene una actualización desde la pestaña **Caminos** de la aplicación (**Retenidas**), y un agente con `retencion_dejar`; `app_estado` muestra a todo agente las retenciones vivas, para que las lea antes de revertir o fijar algo. Cada retención se vuelve una regla de Renovate en la configuración de la aplicación (`renovate.json`, o el primero de los archivos de configuración de Renovate que tenga el repositorio): rendimiento abre una rama `retencion/<n>-<dependencia>` que agrega a `packageRules` una entrada con la dependencia y su `allowedVersions`, y da su enlace; la persona la integra. Cada rama escribe todas las retenciones vivas de la aplicación, así que basta con integrar la más nueva. Las reglas propias de la persona quedan como estaban: rendimiento solo toca las reglas cuya `description` empieza con `rendimiento: retención #`. Una configuración en JSON5, o con comentarios, no se reescribe: rendimiento guarda la retención y da la regla para agregarla a mano.

**Levantar** (en la pestaña, o `retencion_levantar` para un agente) la quita igual, con una rama `retencion/levantar-<n>-<dependencia>` y el motivo por el que se levantó; cuando la regla nunca llegó a la rama principal no hay nada que quitar, y rendimiento dice que se cierre la rama que la habría agregado. Las retenciones levantadas siguen en la lista 30 días, con quién las levantó y por qué.

Los encargos que arreglan una actualización de dependencias que falló (los del diagnosticador, y los que abre [Al día](al-dia.md)) también lo piden: arreglarla en la rama de la actualización, o retenerla con su porqué, nunca solo revertirla o fijarla en la rama principal.

## El repositorio de rendimiento {#own-repository}

El repositorio de rendimiento tiene su propio `renovate.json`, más estricto que la configuración compartida, porque una integración ahí hace una versión de la plataforma:

- **De poco en poco:** a lo más 3 ramas abiertas, y 1 nueva por hora.
- **Nada se integra solo:** una persona integra cada una, y la plataforma se actualiza solo desde Entorno → Actualizaciones.
- **Las actualizaciones mayores esperan** un sí en el tablero de dependencias (un issue que Renovate mantiene en el repositorio).
- **Agrupadas:** los módulos de Go en una rama, los paquetes npm de la interfaz en otra.
- **Los agentes de OpenTelemetry** que inyecta `observe` (`DefaultAgents` en `internal/render/observe.go`) se siguen con un patrón propio; una prueba revisa que los encuentre todos.

Corre cuando el interruptor **Actualizaciones de dependencias** de la app está prendido.

## Permisos necesarios de la aplicación de GitHub {#required-github-app-permissions}

La primera petición de Renovate para cada repositorio lee sus incidencias (el panel de dependencias), así que la aplicación necesita **Issues: lectura y escritura** y **Commit statuses: solo lectura**, además de contenido, solicitudes de incorporación y comprobaciones. La página Complementos enumera lo que falte y lleva adonde se otorga; las ejecuciones no empiezan hasta que la instalación lo acepta.

Con solo lectura de los estados de confirmación, rendimiento le indica a Renovate que no ponga los suyos (`renovate/artifacts`, `renovate/stability-days`, `renovate/merge-confidence`, `renovate/config-validation`): ponerlos falla, y entonces Renovate abandona todo el repositorio como `repository-changed`. Lo que decide una integración son las comprobaciones de rendimiento. Una instalación con **Commit statuses: lectura y escritura** conserva los estados de Renovate.

## GitLab y Bitbucket {#gitlab-and-bitbucket}

También se cubren las aplicaciones de [GitLab](gitlab.md), de [Bitbucket](bitbucket.md) o de [Forgejo](forgejo.md) que tengan el interruptor encendido: cada conexión tiene su propio pod, con `platform` en `gitlab` (y la API de ese GitLab como `endpoint`), en `bitbucket`, o en `gitea` (y la API de ese Forgejo como `endpoint`), y la ficha OAuth de la conexión, que se renueva antes si no alcanzaría para toda la ejecución. Renovate confirma con git y abre solicitudes de fusión (solicitudes de incorporación en Bitbucket) como la cuenta que autorizó la conexión; rendimiento las construye y las comprueba como cualquier otra rama, y les aplica igual los [arreglos declarados](fixes.md) de la aplicación. Los **otros repositorios** de los ajustes son de GitHub.

## Archivos de bloqueo {#lockfiles}

Cuando Renovate cambia una dependencia también regenera el archivo de bloqueo que la acompaña (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `poetry.lock`, `go.sum`…): la imagen de Renovate instala dentro del pod la herramienta adecuada (node y npm, Python y Poetry…) cuando la necesita y la ejecuta ahí. Para eso el pod no necesita más de lo que el espacio de nombres de construcción ya permite: internet (los registros de paquetes y las descargas de las herramientas) y un `/tmp` en el que se pueda escribir.

Si la herramienta falla (un conflicto de dependencias entre pares, una versión que no existe, un registro privado al que el pod no llega), Renovate abre de todos modos la solicitud de incorporación con solo el manifiesto cambiado, y comenta en ella el error de la herramienta bajo *Artifact update problem*. La construcción de la aplicación falla entonces con el archivo de bloqueo desactualizado (`npm ci`: *lock file … does not satisfy …*). rendimiento guarda cada uno de esos errores:

- en los resultados de la ejecución, por repositorio (`artifactErrors`: rama, archivo y las líneas de error de la herramienta), que se muestran bajo la ejecución en la página Complementos y en la página de la aplicación;
- en la página **Problemas**, como *Renovate no pudo actualizar un archivo de bloqueo*, con la aplicación, el repositorio, la rama y el archivo.

Corrija la causa en el repositorio de la aplicación y después marque la casilla de reintento (*rebase/retry*) en la solicitud de incorporación (o en el panel de dependencias): Renovate no vuelve a intentar por sí solo el archivo de bloqueo de una rama hasta que el manifiesto necesite otro cambio.

**Con un arreglo declarado, rendimiento lo regenera por su cuenta.** Cuando la ejecución de una rama de Renovate falla por un archivo de bloqueo desactualizado y la aplicación declara una [receta](fixes.md#recipes) cuya carpeta contiene la del paso que falló (`fixes:` en el `rendimiento.yaml` de la rama principal), rendimiento corre la receta en la rama y guarda ahí el archivo de bloqueo en una confirmación; la ejecución nueva decide. Lo intenta una vez por confirmación, nunca en una confirmación que hizo un arreglo (así no puede dar vueltas sin fin), y solo con recetas, nunca con un comando propio de la aplicación. Una rama cuenta como de Renovate cuando se llama `renovate/…` y su solicitud de incorporación, si la tiene, la abrió un bot desde el mismo repositorio. Renovate puede ver entonces una confirmación ajena en su rama y dejar de reorganizarla (rebase), como con cualquier rama editada; marque la casilla de reintento cuando quiera de vuelta la versión de Renovate.

## Ramas que dejó un Renovate anterior {#branches-left-by-an-earlier-renovate}

Renovate solo toca las ramas que creó su propia identidad. Las ramas de una configuración anterior (con un token personal) aparecen como *editadas por alguien más*: se omiten **y aun así** cuentan para el límite de ramas abiertas, lo que puede detener todas las solicitudes nuevas. Elimínelas (sus confirmaciones se pueden recuperar con sus SHA), o agregue `ignorePrAuthor: true` y `gitIgnoredAuthors: [<correo del autor anterior>]` a la configuración para adoptarlas.
