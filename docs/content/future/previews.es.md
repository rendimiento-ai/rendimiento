# Entornos de vista previa {#preview-environments}

**Estado: aprobado (decisión 136), rebanadas 1 a 4 construidas.** `previews:` ya está en [rendimiento.yaml](../guide/spec.md#top-level). Cuando pasa la ejecución de una rama que tiene una solicitud de incorporación abierta del propio repositorio de la aplicación (o cuando esa solicitud se abre sobre una rama cuya última ejecución ya pasó, como hace **Integrar esta rama**), su copia se escribe como el objeto App `<app>-pr-<número>` con las imágenes que construyó esa ejecución (nada se construye dos veces), y un check **preview** en el commit enlaza a la dirección de la copia (`https://pr-<número>.<dominio>`, o `<nombre>-pr-<número>.<zona>` para un subdominio, para que el certificado comodín de un proxy la cubra). La copia se va cuando la solicitud se cierra o se integra (el webhook), y una barrida cada 10 minutos borra las copias de solicitudes cerradas y las que pasan `keep` sin envíos; si se pasa de `max`, las demás [hacen fila](../guide/caminos.md#line). Un solo comentario en la solicitud, editado en cada envío, da la dirección, el commit y el día en que se va la copia, y dice cuándo y por qué se borró. Cuando la aplicación tiene sus propias pruebas ([`tests:`](../guide/reliability.md#the-apps-own-tests)), corren contra la copia en cuanto está sana, con `BASE_URL` en su dirección, y el comentario dice cuántas pasaron y nombra cada una que falló; aquí solo avisan, porque una copia nunca es una versión. Las copias corren en un clúster y en una computadora (vea *En una computadora* abajo). Sigue: el agente que lee esos resultados y las trazas de la copia y los explica, y las pruebas generadas donde la aplicación no tiene (paso 13). p0dxD respondió las preguntas abiertas: la app de propinas si tiene pruebas de navegador (si no, ping-demo), hasta el 10 % del clúster con 3 copias por app, y **sin `copy`** de los datos de producción por ahora. Esta página es la decisión 95, paso 12 del plan: cada rama o solicitud de incorporación tiene su propia copia en vivo, con su propia dirección, y un agente la recorre y comenta en la solicitud antes de que una persona la integre. Nada de esto corre hoy; dice qué construir, en qué orden y cuánto cuesta. La [hoja de ruta](roadmap.md) apunta aquí.

## Lo que ve una persona {#what-a-person-sees}

En una solicitud de incorporación de una aplicación que pidió vistas previas (`previews:` en `rendimiento.yaml`, apagado por omisión):

1. Una comprobación en la solicitud, **vista previa**, cuyo enlace es la dirección de la copia (`https://pr-42.<dirección de la app>`).
2. Un solo comentario, **conservado y editado** (nunca uno nuevo por cada envío): la dirección, el commit que muestra, cuándo se borrará y lo que encontró el agente.
3. Cuando la persona integra o cierra la solicitud, la copia desaparece y el comentario lo dice.

En rendimiento, la [pestaña Caminos](../guide/caminos.md#live-copies) de la aplicación tiene **Copias para probar · N de max**: una tarjeta por copia (su solicitud, dirección, commit y ejecución, salud, sus pruebas propias y sus comprobaciones en seco, memoria, el día en que se va), la memoria que ocupan y la parte del clúster que ocupan las copias de todas las aplicaciones contra el tope de 10 %, las copias borradas en los últimos 7 días y por qué, y los secretos que le faltan a una copia. Cada rama con copia tiene una etiqueta **copia viva**, y una casita al final de su vereda en el mapa; el vistazo enlaza a la sección. Una persona con permiso de integrar rehace una copia con el último commit de la rama que pasó, la deja 3 días más (hasta 30 después de su último envío) o la borra ya; su comentario dice quién, y el siguiente envío la vuelve a hacer.

## Una copia por solicitud {#one-copy}

- **Dónde vive.** Un espacio de nombres `<app>-pr-<número>`, no contenedores junto a los de la aplicación: `render.Render` ya recibe el espacio de nombres aparte del nombre de la aplicación (`Input.Namespace`), así que se generan los mismos objetos de la versión para la copia, con su propio espacio de nombres, un prefijo `pr-<número>` en la dirección, una réplica por servicio y la etiqueta `rendimiento.ai/preview=<número>`. Un espacio de nombres da gratis la política de red, la cuota y el borrado: al borrarlo se borra todo.
- **Qué solicitudes.** Las del repositorio de la propia aplicación. La solicitud de un fork nunca se construye (su código correría con el token de clonado), así que nunca tiene copia. Tampoco la tiene una actualización de dependencias (de Renovate o de Dependabot: una rama `renovate/` o `dependabot/`, o la etiqueta `dependencies`): esas herramientas abren muchas, y sus copias sacarían a las que las personas sí ven. Sus comprobaciones en seco sí corren, contra una copia corta. Una copia hecha antes de esta regla se borra en la siguiente revisión.
- **La imagen.** La que la ejecución de la rama ya construyó y pasó. No hay una segunda construcción: la vista previa se despliega cuando pasan los pasos de la ejecución, como una versión, pero nunca toca el objeto `App` real de la aplicación, su historial, su verificación ni sus reversiones.
- **El disparador.** El manejador del webhook de GitHub (`internal/api/server.go`) pasa los eventos `pull_request` (abierta, reabierta, cerrada) a `platform`: una abierta recibe su copia de la última ejecución que pasó en la rama, una cerrada se la lleva. Una App de GitHub hecha por rendimiento se suscribe a ellos; una hecha antes hay que suscribirla a mano, en GitHub: la configuración de la App → *Permissions & events* → *Subscribe to events* → **Pull request**. Una solicitud abierta desde rendimiento recibe su copia enseguida, sin el evento. Sin él, una abierta en GitHub espera el siguiente barrido (hasta diez minutos) o el siguiente envío a la rama, y no se borra al cerrarse la solicitud. La App ya tiene el permiso *pull requests: write* que necesita para comentar.
- **La dirección.** `pr-<número>.<dirección de la app>`, en las zonas DNS que la aplicación ya tiene, revisada como cualquier dirección (no debe chocar con la de otra aplicación). Sin una zona con comodín, no hay vista previa: la página de la aplicación dice por qué.
- **En una computadora.** rendimiento sin clúster (`MODE=local`) corre una copia como contenedores propios, `<app>-pr-<número>`, en una red propia, con un Postgres y un Redis propios y vacíos y con los [secretos de vista previa](#secrets) de la aplicación, en `http://<app>-pr-<número>.localhost` a través del mismo proxy que las aplicaciones; el comentario y la revisión de la solicitud enlazan ahí. GitHub no le manda eventos a una computadora, así que cada `POLL_INTERVAL` rendimiento hace la copia de una solicitud abierta cuya rama ya pasó, y quita la de una que se cerró. Las pruebas de la aplicación llegan a la copia por el nombre de su primer servicio dentro de esa red.

## Datos {#data}

Tres opciones, en este orden, una por aplicación en `previews.data`:

| `data:` | Qué tiene la copia | Cuándo usarla |
|---|---|---|
| `empty` (la predeterminada) | Una base de datos nueva y vacía hecha por el `needs: [postgres]` de la aplicación, con sus migraciones corridas por las tareas previas al despliegue en cuanto la copia está arriba | Casi siempre: nada real puede filtrarse y no ocupa espacio |
| `seed` | Lo mismo, y luego una tarea de la aplicación (`previews.seed`) que carga datos de ejemplo | Aplicaciones cuyas páginas están vacías sin datos (una de propinas necesita personas, lugares y algunas propinas) |
| `copy` | Una copia del último respaldo nocturno de la aplicación, con vaciadas las columnas que la aplicación liste en `previews.scrub` | Solo cuando una base vacía o con datos de ejemplo no puede mostrar el cambio; nunca sin `scrub`, y la persona lo activa en Ajustes |

Redis (`needs: [redis]`) siempre está vacío. Los volúmenes no se copian. Los secretos son los de vista previa de la aplicación, nunca los de producción (abajo).

### Datos de ejemplo {#sample-data}

Con `data: seed`, una tarea de la aplicación carga lo que sus páginas necesitan para verse. Tiene una etapa propia, `preview`, para que nunca pueda correr en producción:

```yaml
tasks:
  - name: datos-de-ejemplo
    stage: preview          # solo en las copias de la aplicación
    service: api            # su imagen y su entorno, con la base propia de la copia
    command: python datos_de_ejemplo.py
previews:
  data: seed
  seed: datos-de-ejemplo
```

Corre en cuanto la copia está arriba, después de las tareas previas al despliegue y antes de las pruebas de la aplicación, su velocidad, su usabilidad y sus comprobaciones en seco. Corre otra vez con cada envío, sobre lo que la copia ya tiene, así que escríbala para repetirse: insertar o actualizar. La copia corta de la versión publicada recibe los datos de esa versión. Si falla, la tarjeta de la copia y el comentario de la solicitud dicen por qué, las pruebas corren de todos modos y el siguiente envío lo intenta otra vez. Escriba datos inventados, nunca los de alguien.

## Los secretos de una copia {#secrets}

**Construido.** Una copia lee sus secretos con los nombres de la aplicación, pero nunca recibe los valores de producción. Para cada secreto `X` que lee la aplicación (`secrets`, `secretEnv` y `secretFiles` de sus servicios, y el `secretEnv` de sus tareas y de sus propias pruebas), la copia recibe la **variante de vista previa** de la aplicación, `X-preview`: el Secret `X-preview` del espacio de nombres de la aplicación se copia al de la copia como `X`, con el mismo tipo y las mismas llaves. Una aplicación que necesita una llave de pagos guarda su llave de prueba en `pagos-preview`, y cada copia la lee como `pagos`.

- **Sin `X-preview`, la copia no tiene `X`.** El `X` de producción nunca se copia. Los pods de la copia hacen referencia a sus secretos como opcionales, así que arrancan sin él: una variable que sale de él queda sin definir y una carpeta montada queda vacía. `GET /api/apps/{app}/preview-secrets` nombra, para quien lea la aplicación, los secretos que les faltan a sus copias ([API](../reference/api.md)).
- **Dónde se definen.** En la página **Configuración** de la aplicación, cada secreto tiene debajo su variante de **Vista previa**: si existe, sus llaves (nunca sus valores) y el mismo formulario que el de producción, con el mismo permiso (un administrador). Guardar una variante de vista previa no reinicia la aplicación.
- **Cuándo los toma una copia.** En un clúster, el controlador los escribe cada vez que concilia la copia: cuando se hace, en cada envío que la renueva, cada pocos minutos y de inmediato cuando se guarda o se borra un `X-preview` (los vigila). Los pods de la copia llevan un resumen de qué secretos de vista previa recibió y de sus versiones, así que un cambio los renueva, como lo hace una versión. Si se quita un `X-preview`, sus copias pierden `X`.
- **Las copias cortas** para las pruebas en seco (`<app>-seco-<ejecución>`) reciben los suyos igual, y también las pruebas de la aplicación cuando corren contra una copia.
- **Limpieza.** Los secretos copiados llevan la etiqueta `rendimiento.ai/preview-secret` y pertenecen al objeto App de la copia, en el espacio de nombres de la copia: al borrar la copia se borran con el espacio de nombres. Un Secret del mismo nombre hecho a mano en el espacio de nombres de una copia se deja como está.
- **En una computadora** (`MODE=local`), los contenedores de una copia leen `X-preview` para cada `X` del mismo almacén sellado que los secretos de la aplicación, nunca el `X` de producción. Los contenedores leen su entorno al arrancar, así que un cambio llega a una copia en su siguiente renovación (el siguiente envío de su rama), no de inmediato. En una computadora no se montan archivos secretos, ni para una aplicación ni para sus copias.

## Las pruebas en seco {#en-seco}

Una rama que cambia la aplicación corre sus pruebas con `dryRun: true` (sus pruebas de humo, sus pruebas propias) **en seco** contra su copia, así que una actualización de dependencias se prueba contra la propia rama antes de que alguien la integre ([en seco contra una copia](../guide/tasks.md#dry-runs-against-a-copy)): la copia de la solicitud en cuanto corre el commit de la rama, o, si la rama aún no tiene solicitud, una **copia corta** hecha solo para esas pruebas (`<app>-seco-<ejecución>`, en `seco-<ejecución>` donde la de una solicitud tiene `pr-<número>`) que se borra cuando terminan. Una copia corta sigue las mismas reglas que la de una solicitud (una cuarta parte de los recursos, una base de datos propia, nunca los datos de producción) y cuenta para `max`, pero nunca hace que se vaya otra copia: si no hay lugar, no se hace, y la ejecución dice por qué. El barrido borra a las dos horas una que su ejecución dejó olvidada (porque la plataforma se reinició mientras tanto). Una falla ahí solo avisa. Una aplicación sin vistas previas no corre nada en seco en una rama así; la página de su ejecución enlaza aquí, para encenderlas. Una actualización de dependencias siempre recibe su copia corta, aunque no haya pruebas en seco, y debe arrancar en ella antes de integrarse: vea [Probada corriendo](../guide/renovate.md#tested-running).

## Cuánto tarda {#speed}

Una aplicación puede nombrar hasta 5 de sus rutas, y la copia de cada solicitud dice cuánto tardan junto a la rama principal:

```yaml
previews:
  speed: [/, "/api/precios?pagina=1"]
```

**Solo informa.** Nada de esto detiene una ejecución ni una integración, y no hay un ajuste para eso. Si no se puede medir, la tarjeta de la copia dice por qué, y nada más cambia.

- **Qué se pide.** Después de las pruebas propias de la aplicación, cada ruta recibe 30 peticiones (y 3 antes, que no cuentan), de dos en dos, durante un minuto a lo más entre todas. Esos números son fijos. Solo `GET`, y solo a los servicios de la copia dentro del clúster: nunca a producción ni a otra dirección. Una redirección no se sigue; cuenta como error, así que nombre la ruta final. Una ruta que pide iniciar sesión también responde con un error.
- **La rama principal, del mismo modo.** Después de la copia de una solicitud, rendimiento hace una copia corta de la versión publicada, corre sus pruebas, mide las mismas rutas y la borra. Lo hace tras cada envío medido hasta juntar 5 mediciones, y luego a lo más una vez por hora. Solo la hace si la aplicación tiene menos copias que `max`; si no hay lugar, la tarjeta lo dice. Las comprobaciones en seco de una rama no la cuentan.
- **Cuándo dice «más lenta».** El clúster varía por sí solo, así que de la rama principal se muestra entre cuánto y cuánto: lo menos y lo más que fue su tiempo típico (la mediana) en sus últimas 10 mediciones de los últimos 14 días. Una rama es más lenta solo cuando pasa a la más tardada de ellas por más de lo que ellas difieren entre sí (y por más de 5 ms). Con menos de 5 mediciones, la tarjeta dice que aún no se puede saber.
- **Dónde.** En la tarjeta de la copia, en la [pestaña Caminos](../guide/caminos.md#live-copies), y en el comentario de la solicitud: «/api/precios tarda 180 ms; en main, entre 90 y 120 ms». Cuando una es más lenta, revise qué cambió la rama ahí; el siguiente envío la mide otra vez.

Cada medición se guarda 90 días: la ruta, el tiempo de la mitad de sus respuestas (p50) y el de 95 de cada 100 (p95), los errores, las peticiones, la solicitud, el commit y la hora. En una computadora no se mide nada.

## Qué tan fácil es de usar {#usability}

Una aplicación con [pruebas propias](../guide/spec.md) puede nombrar hasta 5 de sus páginas, y la copia de cada solicitud dice qué es difícil de usar en ellas que la rama principal no tenía:

```yaml
previews:
  usability: [/, /pagar]
```

**Solo informa**, como la velocidad: nada de esto detiene una ejecución ni una integración.

- **Cómo mira.** Después de las pruebas propias de la aplicación, el navegador de la imagen de las pruebas abre cada página en la copia como un teléfono (390 px de ancho) y como una computadora (1280 px). Nunca hace clic, escribe ni inicia sesión, y no recibe los secretos de las pruebas. Una página que lo manda a otra parte de la copia, por ejemplo a iniciar sesión, se revisa donde terminó, y la tarjeta lo dice. La imagen necesita Playwright para Node con Chromium.
- **Qué busca.** Una página más ancha que la pantalla; en un teléfono, botones y enlaces de menos de 44 × 44 px (no un enlace dentro de una oración); controles sin nombre, que un lector de pantalla no puede decir; texto que casi no se distingue de su fondo (un contraste menor que 4.5, o que 3 si es texto grande); y letras de menos de 12 px. El texto sobre una imagen o un degradado no se juzga. No dice si la página se entiende: para eso hace falta una persona.
- **Solo lo nuevo.** Las mismas páginas de la versión publicada se abren una vez por versión, en la misma copia corta en que se mide su velocidad. Lo que ya tenía solo se cuenta; un precio o una fecha que cambió no lo vuelve nuevo. Mientras no se haya revisado, la tarjeta dice que aún no se sabe qué es nuevo.
- **Dónde.** En la tarjeta de la copia, en la [pestaña Caminos](../guide/caminos.md#live-copies), con **Ver dónde**: una imagen de la página (sus primeros 3000 px) con un número en cada cosa. El comentario de la solicitud lista las primeras 8. El siguiente envío revisa otra vez.

La última revisión de cada solicitud, con sus imágenes, se guarda 30 días. Una imagen muestra lo que muestra la copia, a quien puede ver la aplicación: datos de ejemplo, nunca los de producción.

## Explorarla {#explore}

Las pruebas revisan lo que alguien pensó. **Explorarla**, en la tarjeta de una copia, le pide a un agente que la use como lo haría una persona y busque lo que nadie pensó: un total que sale negativo, un formulario que olvida lo escrito, un botón que no dice nada.

- **Usted la pide.** Diga qué debe intentar, cuánto tiempo (10, 20 o 40 minutos) y el gasto máximo (de $0.10 a $10.00). Nunca empieza sola. La pide quien puede integrar; lo que encontró lo lee quien puede ver la aplicación.
- **Qué hace.** El navegador de la imagen de las pruebas abre la copia, y el agente abre páginas, escribe, da clic, regresa, recarga, cambia a la pantalla de un teléfono y corta la conexión. Lee el texto de la página, no imágenes. Entra con los `secretEnv` de las pruebas cuando la copia tiene esos Secrets; el navegador escribe sus valores y el modelo solo ve sus nombres.
- **Qué no puede hacer.** El navegador se queda en la copia: no abre un enlace que lleva afuera, regresa si la copia lo manda a otro sitio y no envía formularios a otra dirección. No tiene nada de producción: ni datos ni Secrets. Lo que el propio servidor de la copia haga con un servicio de fuera depende de la aplicación.
- **Cuánto cuesta.** Cada paso llama al modelo de IA, en el gasto de la organización y dentro de sus topes. Antes de cada llamada, rendimiento calcula lo más que podría costar, con los precios de lista, y se detiene si rebasaría lo que usted permitió.
- **Mientras explora**, la página muestra el minuto, el dinero, cada paso y lo último que encontró. **Detener y ver lo que hay** la termina y conserva lo encontrado. Solo corre una exploración a la vez, así que otra espera su turno. Un cambio en la rama cambia la copia y también la termina.
- **Lo que encontró.** Cada hallazgo dice qué tan grave es (*grave*, *molesto* o *por confirmar*, si se vio una sola vez), cómo verlo, y trae una imagen de la página. **Crear encargo** lo manda a trabajar, **Abrir en la copia** lo lleva ahí y **No es problema** lo aparta. Al final dice qué funcionó y qué no alcanzó a probar. La campana le avisa a quien la pidió.

**Solo informa**: nada de esto detiene una ejecución ni impide integrar. Un agente puede equivocarse, así que siga sus pasos antes de arreglar algo.

Necesita una copia en un clúster, pruebas propias de la aplicación (`tests:`) en una imagen con Playwright para Node, y un modelo de Anthropic. No se explora una aplicación que solo ve un modelo local. Si no puede empezar, la página dice por qué. Cada copia conserva sus últimas exploraciones durante 30 días.

## Explorar el sitio publicado {#explore-live}

**Explorar el sitio publicado**, en Caminos y en el vistazo de la aplicación, manda al mismo agente al sitio que la gente está usando. Ahí **solo mira**: abre páginas, sigue enlaces, busca, filtra y las ve como en un teléfono. Sirve para encontrar lo que solo se nota con datos reales, como un número que dice una cosa en una página y otra en la siguiente.

- **Su navegador no envía nada.** rendimiento lo arranca en un modo que solo deja salir lecturas, sin importar lo que intenten la página o el agente: un formulario, un voto, una compra o un mensaje se detienen antes de salir. Solo escribe en búsquedas y filtros, y cierra los cuadros que piden confirmar algo.
- **No inicia sesión.** No recibe ningún Secret de la aplicación, ni la cuenta de sus pruebas, así que ve lo que ve un visitante.
- **Es una visita de verdad.** Carga páginas reales, una a la vez, y puede aparecer en los registros de su servidor. Lo único que no puede distinguir es un enlace que cambia algo con solo abrirlo; el agente tiene la instrucción de no tocarlos.
- **Una página que necesita enviar algo para funcionar le falla.** El agente lo sabe y no debería reportarlo, pero revise sus pasos antes de crear un encargo.

Se pide igual, con su tiempo y su gasto máximo, y termina igual. Si se publica una versión nueva, se detiene. Necesita la aplicación publicada en un clúster, `tests:` en esa versión y Playwright 1.48 o más nuevo en su imagen.

## Cuándo se borran {#when-deleted}

- Al **cerrar o integrar** la solicitud, de inmediato (el espacio de nombres y el registro DNS).
- A los **7 días sin envíos** (`previews.keep`, hasta 30), para que una solicitud abandonada no conserve una copia para siempre.
- Como máximo **3 copias despiertas por aplicación** (`previews.max`): la siguiente [hace fila](../guide/caminos.md#line), y la que deja su lugar se duerme con sus datos y lo dice en su comentario. Una copia corta para las pruebas en seco cuenta, pero nunca se duerme ni duerme a otra.
- Un ciclo en `platform`, como `mergeLoop`, borra todo espacio de nombres con la etiqueta de vista previa cuya solicitud esté cerrada o ya no exista, para que un webhook perdido no deje una copia olvidada.

## Qué hace el agente {#what-the-agent-does}

Cuando la copia responde, corre un **agente verificador**, como uno de los agentes de la plataforma (o sea, por la pasarela de IA, dentro del tope de la organización y registrado en la Ruta):

1. **Con las pruebas de navegador de la aplicación.** Si las tiene (las de tipo `web/e2e`, Playwright), corren como una tarea contra la dirección de la copia, en la imagen de Playwright, con el usuario de prueba de la propia copia. Son la primera opción porque son deterministas y no gastan IA.
2. **Con pruebas generadas (paso 13).** Cuando la aplicación no las tiene, o el cambio toca páginas que no cubren, el agente genera un recorrido a partir del cambio y de las páginas que alcanza, lo corre con la misma imagen de Playwright y deja el guion en el comentario, para que una persona pueda agregarlo al repositorio.
3. **Leer el resultado.** Mira los pasos fallidos, las capturas, los errores de consola, y las trazas y registros de la copia (los datos de `observe:` de la aplicación, en el espacio de nombres de la copia), y escribe qué hizo, qué pasó, qué falló y qué no pudo comprobar.

El agente **comenta; nunca aprueba, integra ni despliega**: integrar sigue siendo de una persona, como en todo rendimiento. Si no alcanza la copia o las pruebas son inestables, lo dice en lugar de decir que pasó.

## Cuánto cuesta {#cost}

- **Clúster:** una réplica por servicio, solicitudes de recursos a la cuarta parte de las de la aplicación, una `ResourceQuota` por espacio de nombres de vista previa y el tope de 3 copias. En un clúster de Raspberry Pi ese es el número que importa: la página de la aplicación muestra la memoria que retienen sus copias vivas, y las comprobaciones del Entorno avisan cuando las vistas previas ocupan más de una parte del clúster (10 % por omisión).
- **Base de datos:** una base vacía es gratis. `copy` cuesta el tamaño del respaldo por cada copia, por eso es opcional y tiene tope.
- **IA:** cada verificación cuenta en el tope mensual de la organización; las pruebas generadas cuestan más que las de la propia aplicación. La página de la aplicación muestra lo que gastó el agente por solicitud, y la verificación puede fijarse en *solo las pruebas de la aplicación*.
- **Construcciones:** ninguna extra: reutiliza la ejecución de la rama.

## Orden de trabajo {#order-of-work}

Cada tramo se integra por separado y sirve solo:

1. **La especificación y el render:** `previews:` en `internal/spec` (validar, marcadores del CRD, `web/src/api/`, un ejemplo en `internal/spec/ejemplos`) y el espacio de nombres de vista previa en `internal/render`, con pruebas de envtest.
2. **La copia:** el webhook `pull_request`, desplegar la ejecución que pasó, la dirección, la comprobación con su enlace, y el borrado al cerrar, por inactividad y por el tope.
3. **El comentario:** un solo comentario editado con el enlace y la fecha límite.
4. **El agente, con las pruebas de la aplicación**, y luego **con pruebas generadas** (paso 13).
5. **Datos:** `seed`, y luego `copy` con `scrub`.

La meta se cumple cuando una solicitud de la aplicación de propinas muestra el enlace a su vista previa y el comentario del agente. Hasta el tramo 4 el comentario es solo el enlace y la fecha límite.

## Preguntas abiertas {#open-questions}

- ¿Cuál es la aplicación de propinas y tiene hoy pruebas de navegador? El tramo 4 depende de ello.
- ¿Es correcto el 10 % del clúster para el de Pi, o las vistas previas deben quedar apagadas ahí y correr solo en los nodos más grandes?
- ¿Debe existir `copy`, o basta `seed`? Es el único tramo que pone datos reales fuera de producción.
