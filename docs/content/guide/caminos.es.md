# Caminos: las ramas de una aplicación como veredas

La pestaña **Caminos** de cada aplicación cuenta como una historia las últimas dos semanas de sus construcciones. La rama principal es el *camino real*, un camino de tierra que va de izquierda a derecha, de lo más antiguo a lo más reciente. Cada una de las demás ramas es una *vereda*: sale del camino real en la confirmación de la que partió y, al integrarse, regresa a él. Cada ejecución es una parada en el camino.

La pestaña tiene dos vistas, y recuerda la que usted eligió: **Paso a paso**, que dice qué espera cada rama, y **Mapa**, el dibujo que esta página describe más abajo.

## Paso a paso {#step-by-step}

Cada cambio hace el mismo viaje: su rama, sus pruebas, una copia para probarlo (en una aplicación con [`previews:`](../future/previews.md)), la rama principal y su versión. Arriba dice cuántos cambios lo esperan; si no hay ninguno, muestra el último que se publicó. Cada rama es una tarjeta: cómo está, una frase con lo que espera y un botón para hacerlo.

| Grupo | Qué contiene |
|---|---|
| **Le toca a usted** | una ejecución que falló, una rama que choca con la principal, una que pasó y no tiene solicitud (*Abrir la solicitud*), una cuya copia está lista (*Probar la copia*) y una integración cuya versión falló. Las actualizaciones de dependencias van plegadas aparte |
| **Van solas, no haga nada** | pruebas corriendo, una copia que se hace, se prueba o se mide, y una integración cuya versión todavía no sale. Sus pasos dicen en qué va |
| **Publicadas** y **sin integrar** | plegadas, con cuántas son: las últimas dos semanas |

Un colaborador hace lo demás desde la misma tarjeta:

- **Pedir que lo arreglen**, en una rama que falló. Lo que falló ya está escrito; cámbielo si quiere. Hace un [encargo](agents.md) sobre esa ejecución, que se trabaja en la misma rama. El [agente de código](agents.md#the-coding-agent) lo toma solo si la página IA lo permite y es barato; si no, la tarjeta dice cerca de cuánto costaría, con **Mandarlo al agente**. Desde ahí la tarjeta dice quién lo tiene, o qué le pregunta. Después las pruebas corren otra vez, y nada se integra sin usted.
- **Resolver el choque**, en una que choca. Muestra las líneas de cada lado (los tres primeros lugares de hasta cinco archivos) y pregunta qué se conserva: los dos, lo de la principal o lo de esta rama. **Que lo resuelva el agente** hace el encargo con lo que usted eligió. Cuando los dos lados solo agregaron líneas, **Juntarlos y probar** lo hace sin agente, como [Traer main y probar](#waiting).
- **Integrarla**, donde rendimiento integra [lo que una persona aprueba](builds.md#merging-by-itself). Primero pregunta, y dice si ningún paso probó una parte del cambio o si una comprobación no pasó en seco. En las demás aplicaciones, **Su solicitud** la abre, y se integra ahí.

Si el agente no puede, la tarjeta lo dice y enlaza al porqué; la rama queda como estaba.

## Qué se ve {#what-you-see}

| En el mapa | Qué es |
|---|---|
| El **camino real** | la rama principal; las mojoneras marcan los días |
| Una **vereda** | una rama. Sale del camino real donde empezó (la base común) y regresa donde se integró su solicitud de incorporación. Una solicitud apilada, cuya base es otra rama, sale de esa rama y regresa a ella |
| Un **huacal** de maíz entero | una ejecución que pasó |
| Un huacal roto, con el maíz regado | una ejecución que falló; el panel dice en qué paso (`platform: pruebas`, `web: imagen`…) |
| Un huacal gris | una ejecución cancelada |
| Un **puesto del mercado** sobre el camino real | una versión que se desplegó, con su número |
| Una vereda que termina en un **letrero** | una rama que no se integró: *esperando en la garita* mientras corrió en las últimas 48 horas o su solicitud sigue abierta, y *se quedó en el camino* después |
| Una vereda punteada | todavía no se integra |
| Una **casita** al final de una vereda, con un número | la [copia viva](#live-copies) de su solicitud; una punteada es una copia corta en seco. Elíjala (o llegue a ella con Tab) para ir a su tarjeta |

Los ratos de calma se acortan: una tarde con mucho trabajo tiene más espacio que un fin de semana vacío.

Toque una parada o una vereda para ver su historia en el panel: cuándo y de dónde salió, sus viajes, cuántas veces tropezó, cuánto tardó de salir a integrarse, y un enlace a cada ejecución. Sin nada elegido, el panel resume las dos semanas: cuántos viajes llegaron enteros, la vida típica de una vereda, cuántas veredas pasaron al primer viaje, las que no se integraron y los últimos tropiezos.

## Copias vivas {#live-copies}

Una aplicación con [`previews:`](../future/previews.md) tiene una sección debajo de las ramas, **Copias para probar · N de max**: hasta `max` despiertas a la vez, una por cada solicitud de incorporación cuya rama pasó, y las copias cortas que hacen sus ejecuciones solo para correr sus comprobaciones [en seco](tasks.md#dry-runs-against-a-copy) (cuentan para `max`). El vistazo tiene una etiqueta, **N copias vivas**, que lleva aquí.

- **Sus lugares:** también se dibujan los libres, para la siguiente solicitud que pase.
- **Memoria y ajustes de las copias**, plegada, con cuatro cifras: cuántas copias viven del `max` de la aplicación; la memoria que ocupan (la que usan sus pods, según el servidor de métricas, o la que piden cuando este no dice; la cifra dice cuál); la parte de la memoria del clúster que ocupan las copias de **todas** las aplicaciones, contra el tope de 10 % (en una computadora no hay clúster que compartir); y el `keep` y el `max` de la aplicación, que se cambian en `rendimiento.yaml`.
- **Espera su certificado:** una copia puede estar corriendo y no tener todavía el certificado que permite abrirla con https. Su tarjeta lo dice y, si un intento falló, a qué hora lo repite solo cert-manager (una hora después de la primera falla, dos más después de la segunda) y qué contestó quien lo emite. Sus pruebas lo esperan hasta tres horas y media, y corren cuando llega; después de eso, **Rehacerla con el último commit** las corre. Mientras tanto puede dar su lugar a la siguiente de la fila, como cualquier copia.
- **Una tarjeta por copia:** el número, el título y el autor de su solicitud, su dirección, la rama, el commit y la ejecución que muestra, su salud, lo que hace en este momento (*arrancando, cargando datos, probando, midiendo, lista*), el resultado de sus pruebas propias (cuántas pasaron y el nombre de las que fallaron) y de sus comprobaciones en seco, cuánto tardan las rutas de [`previews.speed`](../future/previews.md#speed) junto a la rama principal, qué hay nuevo y difícil de usar en las páginas de [`previews.usability`](../future/previews.md#usability), con una imagen, la memoria que ocupa y el día en que se borra (`keep` días después de su último envío, o al integrar o cerrar la solicitud). La tarjeta de una copia corta es punteada y enlaza a su ejecución.
- **En la fila o dormidas:** las solicitudes que [esperan un lugar](#line), en orden, y las copias que duermen.
- **Borradas hace poco:** las copias de los últimos 7 días y por qué se fue cada una: al integrar, al cerrar, sin envíos durante `keep` días, para dejar lugar entre las dormidas, o por una persona.
- **Secretos:** una copia lee en su propio espacio de nombres los secretos que nombran los servicios de la aplicación, y todavía nada los copia ahí; por eso la sección nombra los que le faltan a una copia (solo los nombres, nunca los valores): arranca, pero lo que los necesita no funciona. En una computadora, una copia lee los secretos de su aplicación.

Una persona con permiso de integrar (colaboradora o administradora de la aplicación) tiene un menú **⋯** en la copia de cada solicitud: **Rehacerla con el último commit** (la última ejecución de la rama que pasó; si la copia ya la tiene, sus servicios se reinician), **Dejarla 3 días más** (hasta 30 días después de su último envío; el comentario de la solicitud dice el nuevo día), **Dormirla** y **Borrarla ya**, que pregunta en la tarjeta misma. El comentario de una copia borrada dice quién la borró; el barrido no la vuelve a hacer, el siguiente envío a la rama sí. Cada una queda en la bitácora; la llave de un agente no puede hacerlas. Cada rama con una copia viva tiene en el panel una etiqueta **copia viva** que lleva a su tarjeta.

### La fila por un lugar {#line}

Cuando pasaron más solicitudes de las copias que caben (`max`), no se borra ninguna para hacer lugar: las demás hacen fila.

- **Entran solas,** en el orden en que pasaron, cuando hay un lugar libre o cuando una copia lleva 2 horas despierta. Esa se duerme: deja de usar memoria y conserva su base de datos. A una copia que se está probando, midiendo o explorando no se le toca.
- **Probar ésta ahora** no espera: la que lleva más tiempo despierta se duerme para darle su lugar, y la página dice cuál. Una dormida despierta con los datos que tenía, sin hacerse ni probarse otra vez. Si todas las despiertas están ocupadas, lo dice y nada se mueve; inténtelo en unos minutos.
- **Cada una tiene un turno por cambio.** Una copia que se durmió sigue dormida hasta que usted la despierte o su rama vuelva a pasar, así que la fila siempre termina. Si nadie espera, una copia se queda despierta.
- **Dormida, su dirección no responde.** Hasta 5 copias de una aplicación duermen a la vez, porque cada una conserva su disco; después se borra la que lleva más tiempo dormida. Lo demás sigue igual: una copia se va cuando su solicitud se cierra, o tras `keep` días sin envíos.

Una rama cuyas comprobaciones necesitan la copia para correr [en seco](tasks.md#dry-runs-against-a-copy) no espera: una se duerme enseguida para darle lugar, salvo que todas estén ocupadas, y entonces la ejecución dice que esas comprobaciones no corrieron.

### Probar varias juntas {#together}

Cuando hay más ramas que lugares, **Probar varias juntas**, debajo de la fila, hace una sola copia con varias. **Escoger cuáles** muestra las ramas cuyo último commit pasó y que no chocan con la principal; las actualizaciones de dependencias empiezan sin marcar. Hasta 8 a la vez.

- **No integra nada.** rendimiento las junta, sobre la rama principal, en una rama temporal suya. Sus ramas, sus solicitudes y la principal quedan como están.
- **La que choca se queda fuera,** y la página dice con cuál. Al menos dos deben poder juntarse.
- **Se prueban juntas** en una sola ejecución. Si pasa, la copia ocupa un lugar, antes que la fila, y su tarjeta dice qué ramas lleva. Se puede usar, explorar, dormir o borrar como cualquier otra. No se escribe ningún comentario en sus solicitudes.
- **Si no pasa,** cada una pasó sola, así que es probable que una descomponga algo de otra. La ejecución dice qué falló; escoja menos para encontrar cuál.
- **Es una foto de ese momento.** Cuando una de sus ramas recibe un commit nuevo, la página lo dice; júntelas otra vez para incluirlo. Si junta otras, toman el lugar de éstas.

La rama temporal se va con la copia: cuando usted escoge **Dejar de probarlas**, cuando todas sus ramas se integran, tras `keep` días, o un día después de una ejecución que no pasó. Para integrar, use la tarjeta de cada rama.

## Contar la historia {#telling-the-story}

**Contar la historia** recorre las dos semanas: un burro con su carga avanza por cada vereda que va en camino y tropieza (polvo, maíz regado) donde falló una ejecución; cada integración deja un anillo en el camino real, y la caravana con su arriero llega al mercado con confeti (o luciérnagas de noche) en cada versión. Elija el ritmo (*paseo*, 3 minutos; *trote*; *galope*, 45 segundos), páusela o toque la franja de abajo para saltar a una fecha.

Arrastre para recorrer el camino; acerque o aleje con los botones **+ / −** o con Ctrl y la rueda. El mapa conserva su forma a cualquier distancia. Sigue el tema de día o de noche de la barra de arriba y se queda quieto cuando el movimiento está apagado.

## Abiertas {#open}

Caminos dibuja dos semanas, así que una rama que espera más que eso sale del mapa aunque siga abierta. La sección **Abiertas**, junto a Ejecuciones, Caminos y Versiones en Entregas, lista todo lo que sigue abierto en el repositorio, sin importar su edad: cada rama que todavía no está en la rama principal y cada solicitud de incorporación abierta, también las que vienen de un *fork*. Cuando Caminos deja algunas fuera, dice cuántas y enlaza aquí.

| Columna | Qué dice |
|---|---|
| **Rama** | su nombre y su solicitud, si tiene (*borrador*, *de un fork*) |
| **Última ejecución** | pasó o falló, con su número y los pasos que fallaron |
| **Contra la principal** | cuántos días lleva la rama y cuántas confirmaciones avanzó la principal: *al día*, *se está quedando* desde los 2 días o *vieja* desde los 7, con lo que hay que hacer; *choca* cuando su solicitud no se integra limpia |
| **Encargo** | el encargo para el que se hizo, por su nombre (`feature/encargo-59-…`) |
| **Se movió** | su última ejecución o, sin ejecuciones, cuándo se abrió su solicitud; tras 30 días sin moverse está **dormida** |

Los filtros muestran todas, las que están **por mover** (se están quedando o ya son viejas), las **listas para integrar** (su última ejecución pasó, no choca y no está dormida), las **que tienen solicitud** y las **dormidas**. Las actualizaciones de dependencias (Renovate, Dependabot) se esconden si no las pide. Primero van las que llevan más tiempo quietas; puede invertir el orden. Una rama cuyas confirmaciones ya están todas en la principal no sale: solo espera que la borren.

### Una rama que espera {#waiting}

Entre más espera una rama, más choca. Sus días cuentan desde su primera ejecución o su solicitud, lo que haya sido antes, y traerle la principal no los reinicia. Desde los 2 días, si la principal avanzó, *se está quedando*; desde los 7 es *vieja*, esté al día o no. El aviso de arriba las cuenta.

**Traer main y probar** le ahorra hacerlo a mano. Primero pregunta; luego agrega a la rama una confirmación con lo nuevo de la principal y empieza una ejecución. Nunca integra la rama a la principal ni reescribe su historia, pero quien trabaje en ella tendrá que hacer `git pull` antes de seguir. Un sí dado a la confirmación anterior no vale para la nueva. Si la aplicación integra sola, puede integrar la rama cuando pase.

Si los dos lados chocan, la rama queda como estaba y la página dice en qué archivos y los comandos para resolverlo en su computadora. En GitHub la mezcla es la de git. En otras forjas, un archivo que los dos lados editaron cuenta como choque, salvo que ambos solo le hayan agregado líneas.

El botón es para colaboradores. No sale en la rama de un *fork*, en una actualización de dependencias, en una que está en la cola de integración ni en una en la que trabaja un agente: ahí el agente lee el mismo aviso en su encargo (`encargo_leer`) y usted lo ve en su fila, en **Encargos**.

## Integración {#merging}

**Entregas → Integración** mide lo que pasan las ramas de una aplicación antes de entrar a la principal: los últimos 30 días en cinco cifras, y doce semanas de siete días.

| Cifra | Qué cuenta |
|---|---|
| **Ramas que chocaron** | las ramas con un choque con la principal, cada una una vez por periodo. rendimiento ve uno cuando la forja se niega a integrar una solicitud, o cuando prueba la mezcla de un [encargo entregado](agents.md). Abajo, los archivos en los que chocaron más ramas |
| **Ramas integradas** | por una persona o por rendimiento, y cuántas entraron a menos de 35 minutos de la anterior: esas difícilmente se pudieron probar encima de ella |
| **Ejecuciones por rama integrada** | las ejecuciones de una rama que empezaron, hasta su integración; un reintento es la misma ejecución |
| **Ejecuciones por traer la principal** | de esas, las que tienen una confirmación de la principal más nueva que la ejecución anterior, por una mezcla o por un *rebase* |
| **De lista a la principal** | la mediana del tiempo entre la ejecución que pasó y la integración. Una ejecución solo por traer la principal no la reinicia |
| **Minutos de máquina por día** | el tiempo de cada paso, en ramas (con las pruebas de la cola de integración) y en la principal |

Los choques, las integraciones y lo que cada ejecución tiene de la principal se guardan desde la versión que trajo esta sección. Lo que no se anotaba antes no se puede reconstruir, y la página dice desde cuándo: **—** quiere decir que no hay datos, nunca que sea cero, y **≥**, que son al menos esos, en un periodo guardado solo en parte. Las ejecuciones y los minutos siempre se guardaron, así que llegan más atrás, aunque las ejecuciones de una rama solo se cuentan cuando se sabe cuándo se integró.

Los agentes leen las mismas cifras en `app_estado`, campo `integracion`, con los últimos siete días y los primeros cinco archivos y ramas; un `null` es una cifra que no se sabe.

## De dónde salen los datos {#where-the-data-comes-from}

- **Las ejecuciones** salen de la base de datos de rendimiento: todas las de los últimos 14 días, con los pasos que fallaron y la versión que crearon.
- **Las ramas** salen de GitHub, con la instalación de la aplicación: las 100 solicitudes de incorporación actualizadas más recientemente (integradas o no, con su rama base) y, para cada rama, la confirmación de la que salió. Para una rama ya integrada se busca contra la base de justo antes de la integración (el primer padre de su confirmación de integración o de *squash*), porque después la base ya la contiene.
- Lo que GitHub dice de las confirmaciones nunca cambia, así que se recuerda; la historia completa se vuelve a armar cuando aparece una ejecución nueva o después de dos minutos. Se consultan como máximo 60 ramas, las de actividad más reciente.
- Si GitHub no responde, la pestaña dibuja lo que sabe y avisa que a algunas veredas les puede faltar su solicitud o su punto de salida.

## En el código {#in-the-code}

| Qué | Dónde |
|---|---|
| Las ejecuciones con sus pasos fallidos y su versión | `store.RunHistory` |
| Ramas, puntos de salida e integraciones, a partir de las ejecuciones y de GitHub | `internal/caminos` (`Build`) |
| Las llamadas a GitHub y la caché | `platform/caminos.go` (`Platform.Caminos`), `github` (`RecentPullRequests`, `MergeBase`, `FirstParent`) |
| La API | `GET /api/apps/{app}/caminos` |
| El lienzo y el panel | `web/src/components/caminos.ts`, `caminos-tab.tsx` |
| Las ramas y solicitudes abiertas, sin importar su edad | `internal/abiertas` (`Build`), `platform/abiertas.go` (`Platform.Abiertas`), `store.LastRunByBranch`, `GET /api/apps/{app}/abiertas`, `web/src/components/abiertas-tab.tsx` |
| Choques y vueltas antes de integrar | `internal/vueltas` (`Medir`), `platform/vueltas.go`, `store/vueltas.go` (tablas `ramas_integradas`, `choques_vistos`, `choques_resueltos`, columna `runs.base_main`), `GET /api/apps/{app}/vueltas`, `web/src/components/integracion-tab.tsx` |
| Las copias vivas: qué tiene cada una, su memoria, las borradas y por qué | `platform/copias_vista.go` (`CopiasOf`, `RemakeCopy`, `ExtendCopy`, `DeleteCopy`), `store.Copias` (tabla `copias`) |
| Cuánto tardan las rutas de una copia, y las de la rama principal | `platform/velocidad.go`, `internal/velocidad` (`Medir`, `Comparar`), `store.SaveVelocidad` (tabla `velocidad`) |
| Qué es difícil de usar en las páginas de una copia, y solo lo nuevo | `platform/usabilidad.go`, `internal/usable` (`revisar.js`, `Parse`, `Compare`), `store.SaveMirada` (tablas `usabilidad`, `usabilidad_capturas`) |
| Explorar una copia o el sitio publicado, y lo que se encontró | `internal/explora` (`explorar.js`), `platform/explorar.go`, `agentes/explorador.go`, `api/exploracion.go`, `store/exploraciones.go`, `web/src/pages/Explorar.tsx` |
| Su API | `GET /api/apps/{app}/copias`; `POST …/copias/{n}/rehacer`, `POST …/copias/{n}/extender`, `DELETE …/copias/{n}` |
| Su sección | `web/src/components/copias.tsx` |
