# La libreta: lo que se pidió para cada aplicación

Cada aplicación tiene una pestaña **Libreta**: la lista de lo que se pidió para esa aplicación, y si ya se hizo. Es una vista, no una segunda memoria. Cada renglón sale de algo que ya existe, y la [Ruta](ruta.md) sigue siendo el único lugar donde se escribe y se decide.

## De dónde sale cada renglón {#where-each-line-comes-from}

| Fuente | Qué |
|---|---|
| **La Ruta** | los pendientes y las decisiones cuyo campo `app` nombra a esta aplicación ([entradas de una aplicación](ruta.md#entries-about-an-app)) |
| **Encargos** | cada encargo de esta aplicación, abierto o terminado |
| **Renovate** | sus solicitudes de integración en el repositorio de la aplicación (y las de Dependabot), salvo que una entrada o un encargo ya hable por esa rama. *Incluir los de Renovate* las esconde |
| **Las pruebas propias de la aplicación** | mientras algunas de sus [pruebas de navegador](reliability.md#the-apps-own-tests) solo avisan, un renglón dice cuántas versiones limpias les faltan para poder regresar una versión |

**Anotar un pedido** escribe un pendiente en la Ruta con la aplicación ya puesta, firmado por usted. Los agentes hacen lo mismo con `ruta_anotar` y su campo `app`.

## Cómo avanza un pedido {#how-a-request-moves}

Nadie marca un estado a mano: rendimiento lo calcula cada vez con lo que ya sabe.

| Estado | Cuándo |
|---|---|
| **Pedido** | está anotado, y todavía no se sabe nada más |
| **En curso** | un agente tomó su encargo, o tiene una rama ligada (su ejecución va, falló o choca) |
| **Listo para integrar** | la última ejecución de su rama pasó |
| **Integrado** | su rama ya está en la rama principal: se integró su solicitud, rendimiento la integró, o su confirmación ya está ahí |
| **Publicado** | una versión hecha después de la integración pasó su [verificación](reliability.md#verifying-each-release) |

Y dos aparte:

- **Esperando**: depende de algo que todavía no pasa. Un encargo entregado espera su revisión; una rama que pasó espera mientras GitHub no la deje integrar (una revisión o una comprobación obligatoria); las pruebas propias de la aplicación esperan versiones limpias seguidas.
- **Descartado**: se dejó de lado, con su porqué. Un encargo cancelado, con la nota con que se canceló; una entrada de la Ruta dejada de lado con su porqué (**Descartar** en su tarjeta, `descartado` en `ruta_actualizar`, o `discarded` desde la API); una solicitud de Renovate cerrada sin integrarse.

Un pendiente marcado en la Ruta, una decisión o un encargo aceptado, sin rama que diga más, queda **Hecho**.

### Qué ramas son de un pedido {#which-branches-belong-to-a-request}

- Una entrada de la Ruta: las ramas que tiene ligadas. Una rama se liga de tres maneras, y cada nueva se agrega:
    - **Una línea al pie de una confirmación**: `Ruta: 150` en cualquier confirmación que se suba a la rama (también `Ruta: #150`, o varios números separados por comas: `Ruta: 150, 151`). Cuando llega el aviso de GitHub de la subida, la rama se liga a esas entradas si existen, son de la organización y tratan de la aplicación del repositorio (o de ninguna; la línea nunca le pone la aplicación). La rama principal nunca se liga así.
    - **A mano**: `rama` en `ruta_anotar` o `ruta_actualizar`.
    - **Por el cargo de un agente**: una rama que un agente ejecuta con `ejecucion_lanzar` se liga a los pendientes y las decisiones de esa aplicación que escribió o cambió en el mismo cargo, antes o después de la ejecución (no a los descartados). Es la única forma en que rendimiento sabe qué rama subió un agente: un `git push` no lleva la llave de ningún agente.
- Un encargo: la rama que el agente de código le pone (`feature/encargo-<n>-…`), la rama de su ejecución, y las ramas y solicitudes de sus enlaces. Una rama cuenta en cuanto rendimiento la ha visto (una ejecución o una solicitud).

Cuando un pedido tiene varias ramas, habla por él la que va más adelante.

### Lo que se guarda {#what-is-kept}

Cuando rendimiento ve integrada una rama ligada (la integró él, o el aviso de GitHub dice que se integró su solicitud), anota en el enlace la confirmación que se integró y cuándo. Cuando una versión pasa su verificación (o no la necesita), la anota en los enlaces integrados de la aplicación que ninguna versión había llevado, si su ejecución vino después de la integración. Una integración o una versión que la libreta deduce de las ejecuciones y de GitHub, y que no estaba guardada, también se anota la primera vez que se muestra. Lo guardado habla primero, así que un pedido publicado hace mucho sigue diciendo adónde fue aunque sus ejecuciones ya pasen de los 60 días que lee la libreta.

## Qué se ve {#what-you-see}

- **Abiertos**, **Hechos** y **Todos**: los pedidos abiertos con cuánto ha avanzado cada uno (pedido, su rama, integrado, publicado) y sus enlaces (su entrada de la Ruta o su encargo, el cargo, la rama, la solicitud y la ejecución); lo que se hizo esta semana con su integración y la versión en que salió; y lo descartado, con su porqué.
- **Esta semana**: cuántos se hicieron, cuántos siguen abiertos y cuántos se dejaron de lado.
- **Descartar**, en cada tarjeta abierta que viene de la Ruta (para colaboradores): pide el porqué en la tarjeta misma y deja la entrada de lado en la Ruta, con la versión anterior en su historial. Una descartada tiene **Retomar**. Los encargos se cancelan desde su propia página, y las solicitudes de Renovate en GitHub.
- En el teléfono va en una sola columna, y el camino de cada pedido es una barra de cuatro pasos.

## Para los agentes {#for-agents}

`app_estado` trae la libreta en su campo `libreta`: `abiertos`, `hechos_semana` (lo hecho en los últimos siete días) y `descartados_semana`, cada renglón con su `fuente` (ruta, encargo, renovate, pruebas), su `estado` (pedido, en_curso, listo, integrado, publicado, esperando, descartado, hecho), su `porque`, y su rama, solicitud, ejecución y versión. Un agente que trabaja en una aplicación ve de un vistazo qué falta ahí. Cambia un estado haciendo el trabajo (una rama, una ejecución, una integración), nunca marcándolo. Para atar su rama a la entrada que responde, agrega la línea `Ruta: N` al pie de una confirmación, o pasa `rama`.

## De dónde salen los datos {#where-the-data-comes-from}

- Las entradas de la Ruta, sus ramas ligadas y los encargos salen de la base de datos de rendimiento. Se leen hasta 300 de cada uno.
- Lo guardado de cada rama (su integración y su versión) va primero.
- Las ejecuciones son las de los últimos 60 días, y las versiones las últimas 100 con su verificación; la versión en que salió una integración es la primera hecha por una ejecución de la rama principal creada después de la integración.
- Las solicitudes de integración, y si la confirmación de una rama ya está en la rama principal, salen de GitHub, como en la [mesa de trabajo](../start/tour.md#the-app-page), y se recuerdan dos minutos. Si GitHub no responde, las integraciones se saben solo por las ejecuciones (las que integró rendimiento) y faltan las solicitudes de Renovate; la pestaña lo dice.

## En el código {#in-the-code}

| Qué | Dónde |
|---|---|
| Los estados, calculados con los hechos | `internal/libreta` (`Build`) |
| La lectura de los hechos | `platform.Libreta` |
| Las entradas de una aplicación, sus ramas, los encargos de una aplicación | `store.RutaOfApp`, `store.RutaBranches`, `store.EncargosOfApp` (migración `0057_libreta.sql`) |
| Ligar ramas solas | `platform.RutaRefs` (la línea al pie, en el aviso de subida), `store.LinkCargoEntries` y `store.LinkCargoLaunches` (el cargo) |
| Lo que se guarda de una rama | `store.MarkRutaMerged`, `store.MarkRutaReleased`, `store.KeepRutaBranch` (migración `0058_libreta_firme.sql`) |
| La pestaña | `web/src/components/libreta.tsx` |
| La API | `GET` y `POST /api/apps/{app}/libreta`; `POST /api/apps/{app}/libreta/{id}/discard` con `{"reason": "…"}` (vacío para retomarla) |

## Descargar un informe de cambios {#change-report}

En la **Libreta** de la aplicación, abra **Informe de cambios**. Elija todos los pedidos integrados y publicados o una versión verificada. El informe respeta **Incluir los de Renovate** en toda la libreta, aunque esté viendo solo los pedidos abiertos o hechos. Si la selección está vacía, revise ese filtro o espere a que se integre un pedido. Un pedido integrado cuenta como publicado cuando una versión que lo incluye pasa la verificación.

Escriba un título público. **Qué cambió** cuenta por separado los pedidos publicados y los que solo se integraron. **Datos** cuenta pedidos, actualizaciones de dependencias con pedido propio y versiones verificadas distintas. Las cifras corresponden a renglones de la libreta, no a confirmaciones de código. Para describir **Qué se construyó** o **Mejoras**, seleccione el apartado y escriba lo que desea compartir. Desmarque cualquier apartado para omitirlo.

Lea la vista previa exacta del texto en Markdown, incluida la fuente. **Descargar Markdown** guarda un archivo UTF-8 en su dispositivo. El navegador incluye solo el título, los apartados elegidos y la fuente. No copia títulos privados de pedidos, ramas, registros ni ajustes al archivo. Revise que su propio texto no contenga datos privados. No se configura ningún destino ni se envía el informe. Si el navegador bloquea la descarga, copie la vista previa antes de cerrar el informe.

### Consultar el informe de una versión verificada {#report-api}

Para una integración opcional, cree en **Ruta → Cuaderno → Llaves de acceso** una llave exclusiva de lector, limitada a la aplicación elegida y de vigencia corta. La llave conserva las demás lecturas de su función. Guárdela en un servidor de confianza y nunca en el navegador. La aplicación debe permitir `platform_read`.

Consulte la herramienta MCP `informe_leer` con `{"app":"shop","version":70}`. Una respuesta como `{"version":70,"pedidos":4,"actualizaciones":1}` cuenta cuatro pedidos publicados, entre ellos una actualización de dependencias. Los números se calculan desde la libreta. El archivo Markdown editado queda en su equipo. Esta consulta por omisión no devuelve títulos privados ni registros, no configura destinos y no publica. Si no hay pedidos publicados para esa versión, revise el número y la verificación antes de volver a intentar.

Revoque la llave en Llaves de acceso para detener consultas futuras. La descarga local de Markdown sigue funcionando con la sesión de la página sin usar esa llave.

### Resumen mensual de versiones {#monthly-release-summary}

Con la misma llave, use `informe_leer` con `{"app":"shop","mes":"2026-01"}` en lugar de una versión. La fecha de creación de cada versión se interpreta en UTC. Se incluyen únicamente pedidos publicados en versiones verificadas, sin reversiones. Los totales de pedidos y actualizaciones se desglosan por número en `versiones`. El informe puede ser parcial. La Libreta consulta 60 días de ejecuciones y las 100 versiones más recientes. Un mes sin coincidencias devuelve un error, no un total de cero.

Para revisar títulos históricos, agregue `"titulos":true` a la consulta por mes o versión. Requiere el mismo permiso de lectura de la aplicación. Cada elemento de `titulos` contiene solo versión y título. Revise los datos privados antes de compartirlos. Se omiten los títulos vacíos, los de más de 500 caracteres y los que excedan 100 resultados. En esos casos aparece `parcial:true`. Los totales se conservan.
