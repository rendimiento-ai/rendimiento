# Confiabilidad: comprobaciones de disponibilidad y gráficas

Un despliegue en verde dice que una versión *arrancó*. La pestaña **Confiabilidad** de cada aplicación dice si sus servicios de verdad *funcionan*, qué tan rápido responden, cuándo estuvieron caídos y si una versión cambió algo de eso.

![La pestaña Confiabilidad: cifras de disponibilidad, una franja de estado y una gráfica de tiempos de respuesta con marcas de versión](../assets/reliability.png)

## Qué se comprueba {#what-gets-checked}

Una vez por minuto, la plataforma comprueba cada servicio de cada aplicación. Se omiten los servicios con cero réplicas, y también las aplicaciones que **todavía no tienen una versión**: una aplicación que espera su primera construcción no está caída, así que no se avisa como una interrupción.

| Comprobación | Cómo | Qué detecta |
|---|---|---|
| **Dentro del clúster** | `GET` a la `health.path` del servicio a través de su Service (`http://<servicio>.<aplicación>.svc.cluster.local/<ruta>`); sin comprobación de estado, abre una conexión TCP a su puerto | la aplicación misma: caídas, bloqueos, una versión descompuesta |
| **URL pública** | `GET https://<dominio><ruta de estado>` a través de internet y de Cloudflare, como un visitante | también todo lo que está delante: DNS, Cloudflare, el enrutador, la entrada, el certificado |

Cuando la comprobación de dentro pasa y la pública falla, el problema está delante de la aplicación. Cuando las dos fallan, es la aplicación.

- Una comprobación HTTP **pasa** con cualquier estado 2xx o 3xx. Las redirecciones no se siguen: una redirección a una página de inicio de sesión significa que el servicio respondió. La comprobación pública de un servicio **sin ruta de estado** pide `/`, así que pasa con cualquier estado menor a 500: una API que no tiene nada en `/` igual responde 404, y eso demuestra que DNS, Cloudflare, la entrada y la aplicación funcionan.
- Cada comprobación tiene **10 segundos**.
- Las comprobaciones envían `Cache-Control: no-cache`, para que Cloudflare las pase al origen.
- Las peticiones llevan el agente de usuario `rendimiento-uptime/1`. Piden la ruta de estado o la página sin ejecutar JavaScript, así que las analíticas como Umami no las cuentan como visitas.

No hace falta configurar nada. Una comprobación `health:` en `rendimiento.yaml` le da más sentido a la comprobación de dentro (una página que se genera, no solo un puerto abierto), así que agregue una donde pueda.

## Cómo leer la pestaña {#reading-the-tab}

Elija **Últimas 24 horas**, **7 días** o **30 días**. Cada comprobación tiene una tarjeta:

- **Cifras:**
  - **Disponibilidad:** el porcentaje de comprobaciones que salieron bien.
  - **Respuesta típica (p50):** la mitad de las comprobaciones fue más rápida.
  - **El 5% más lento (p95):** el 95% de las comprobaciones fue más rápido. Es lo que ven sus visitantes más lentos.
  - **Interrupciones:** cuántas hubo en el periodo.
  - La insignia de la esquina es la **última comprobación**: activa o caída, y hace cuánto.
- **Franja de estado:** una celda por cada 15 minutos (24 h), cada hora (7 d) o cada 6 horas (30 d). Las celdas son **Activo**, **Parcialmente caído** (fallaron algunas comprobaciones), **Caído** (fallaron la mayoría) o **Sin comprobaciones**. Pase el cursor sobre una celda para ver sus cifras.
- **Gráfica de tiempos de respuesta:** p95 y p50 a lo largo del tiempo. Las **marcas de versión** (`#7`, `#8`) muestran cuándo salió cada versión, así que una lentitud que empieza con una versión salta a la vista. Un hueco en las líneas significa que ninguna comprobación salió bien en ese momento. Pase el cursor para ver los valores exactos y cualquier versión en ese tramo.

  ![Al pasar el cursor sobre la gráfica se ven los dos percentiles, la disponibilidad y las versiones de ese momento](../assets/reliability-hover.png)

- **Tabla de datos:** todas las cifras de la gráfica, sin pasar el cursor.
- **Interrupciones:** cada interrupción con su servicio, su comprobación, su inicio, su duración y su primer error.

El panel muestra en la tarjeta de cada aplicación su **disponibilidad de las últimas 24 horas**:

| Insignia | Disponibilidad |
|---|---|
| verde | 99.9% o más |
| ámbar | 98% o más |
| roja | menos de 98% |

## Interrupciones {#outages}

Una interrupción empieza tras **dos comprobaciones fallidas seguidas**, con fecha de la primera. Una sola falla suele ser un parpadeo, como un pod que se reinicia o una respuesta lenta. La interrupción termina con la siguiente comprobación correcta. Las interrupciones sobreviven a los reinicios de la plataforma: una plataforma reiniciada retoma las que están abiertas y las cierra cuando el servicio se recupera.

**Un dominio nuevo tiene una hora.** Si una dirección pública **nunca ha respondido** y falla al buscar su DNS, lo más probable es que su registro todavía se esté propagando. Durante su primera hora, la comprobación muestra **DNS pendiente** en lugar de caído, sin interrupción y sin correo. Pasada esa hora, falla como cualquier otra. Una dirección que respondió aunque sea una vez, dentro de los 400 días de resúmenes que se guardan, no tiene gracia: si un dominio que funcionaba pierde su DNS, se marca caído de inmediato.

## Verificar cada versión {#verifying-each-release}

Cada versión de la rama principal se **vigila después de publicarse**, y una versión que descompone un servicio **se revierte automáticamente**.

```mermaid
flowchart LR
    rel[la versión n.º 8 se publica] --> roll{¿despliegue sano<br/>en 10 min?}
    roll -- no: ciclo de reinicios, despliegue fallido --> fail
    roll -- sí --> watch[comprobar cada servicio<br/>cada 20 s durante 5 min]
    watch --> judge{¿una comprobación que funcionaba<br/>ahora falla?}
    judge -- no --> pass[Verificada]
    judge -- sí --> fail[Fallida]
    fail --> back[revertir a la última<br/>versión correcta, como n.º 9]
```

1. **El despliegue:** la versión debe quedar sana en 10 minutos, es decir, con todos los pods en la versión nueva y listos. Un despliegue que falla o entra en un ciclo de reinicios no supera la verificación de inmediato.
2. **La ventana:** durante 5 minutos, cada comprobación de la versión (dentro del clúster y pública) se ejecuta cada 20 segundos.
3. **El veredicto.** Una comprobación hace fallar la versión cuando **al menos 3 de sus intentos, y al menos una quinta parte, fallaron**, y estaba sana (90% o más de disponibilidad) en la hora previa a la versión, o es nueva. Dos excepciones:
   - Una comprobación que **ya fallaba antes** se reporta, pero no se le achaca a la versión.
   - Una versión **mucho más lenta** (p95 tres veces mayor, y un segundo más, en al menos dos comprobaciones) se reporta pero no se revierte, porque las cachés frías hacen que eso sea ruidoso; en una ventana de 5 minutos el p95 es la comprobación más lenta, así que una sola respuesta lenta es un tropiezo.
4. **La reversión:** una versión fallida se revierte a la **versión anterior más reciente que no falló la verificación**, como una versión nueva (`reversión a la n.º 7`). Las reversiones, manuales o automáticas, no se vuelven a verificar, así que no hay ciclos de reversión.

El resultado aparece en cada versión de la pestaña **Versiones**, con el motivo:

| Insignia | Qué significa |
|---|---|
| Verificando… | se está vigilando ahora |
| Verificada | sana durante toda la ventana |
| Fallida · revertida | descompuso un servicio, y volvió la última versión correcta |
| No superó la verificación | descompuso un servicio, y se mantuvo porque `verify.rollback: false` o no había a cuál volver |
| Sin verificar: reemplazada | una versión más nueva (o una reversión manual) llegó antes de que terminara la ventana |

Mientras una versión se verifica, y durante un día después de que una falla, un aviso en la página de la aplicación lo dice. En la gráfica de tiempos de respuesta, la marca de una versión revertida dice `#8 ✕`.

**Por aplicación**, en `rendimiento.yaml`:

```yaml
verify:
  window: 600        # vigilar 10 minutos (60–3600 s; de forma predeterminada, los 5 min de la plataforma)
  rollback: false    # solo reportar una verificación fallida
  # disabled: true   # no verificar las versiones de esta aplicación
```

La ventana de toda la plataforma es `VERIFY_WINDOW` (de forma predeterminada `5m`; `0` desactiva la verificación). La verificación se ejecuta en el líder. Si la plataforma se reinicia a media ventana, la versión se vuelve a vigilar desde el principio, a menos que una más nueva la haya reemplazado.

### Las pruebas de la propia aplicación {#the-apps-own-tests}

Una aplicación puede traer sus propias pruebas de navegador (Playwright) y que cada versión se juzgue con ellas. Viven en una imagen que se construye con cada versión: una entrada de `builds:` cuyo Dockerfile parte de la imagen de Playwright y copia las pruebas. `tests:` la nombra:

```yaml
builds:
  - name: e2e
    path: e2e            # FROM mcr.microsoft.com/playwright:…, COPY . ., RUN npm ci
tests:
  build: e2e
  # command: npx playwright test      (lo predeterminado)
  # url: https://tienda.example.com   (si no: el dominio del primer servicio, como BASE_URL)
  # blockingAfter: 5                  (versiones limpias antes de que una prueba pueda revertir una)
  # size: large                       (y resources:, como en una tarea; vea abajo)
  secretEnv: { TEST_PASSWORD: tienda-pruebas/password }
```

Cuando la versión ya está en vivo, corren como una tarea posterior al despliegue (`pruebas`), con un reintento, y cada prueba se juzga sola. Un navegador necesita espacio, así que la tarea nunca corre sin recursos reservados: sin `size` pide lo mismo que la sección `test:` de una construcción, 250m de CPU y 256Mi de memoria, sin límite de CPU y con un límite de memoria de 2Gi (Chromium y sus procesos pasan de los 512Mi de `medium`, lo predeterminado de una tarea). `size` (`small`, `medium`, `large`) y `resources` (`cpu`, `memory`, `cpuLimit`, `memoryLimit`; un límite puede ser `none`) lo cambian como en una tarea:

| Una prueba que… | cuando falla |
|---|---|
| **solo avisa** (toda prueba nueva) | lo dice en la versión; no se revierte nada |
| **bloquea** (pasó `blockingAfter` versiones seguidas) | falla la verificación, así que la versión se revierte |
| **queda aparte** (falló y luego pasó al reintentarla 3 veces) | no cuenta hasta que vuelva a pasar `blockingAfter` versiones seguidas |

Una prueba que falla y luego pasa al reintentarla nunca revierte una versión: una prueba que da falsas alarmas es peor que ninguna. Cada versión, en la pestaña **Versiones**, lista sus pruebas, primero las que fallaron, con lo que cada una puede hacer ahora. La primera versión no tiene a dónde regresar: una falla ahí solo se reporta.

Con `dryRun: true` bajo `tests:`, una rama que cambia solo las pruebas (las de `e2e/`, por ejemplo) también las corre **en seco**: la imagen de las pruebas hecha en la rama, contra la versión ya publicada. Ahí cuenta toda prueba que falle (son las nuevas), pero solo avisa: la rama no se integra sola, y no se revierte nada. En una rama que cambia la aplicación, en una aplicación con vistas previas, corren en cambio contra una copia de la rama ([contra una copia](tasks.md#dry-runs-against-a-copy)). Vea [en seco, en las ramas](tasks.md#dry-runs-on-branches).

### Lo que se vio al fallar {#what-was-seen-when-it-failed}

Kubernetes olvida sus eventos en más o menos una hora, y la reversión quita de inmediato los pods de la versión fallida, así que después nadie podría decir por qué falló una versión. Antes de revertirla (o de mantener una versión fallida), rendimiento guarda **lo que vio**, por cada servicio de la versión:

- su conjunto de réplicas (ReplicaSet) nuevo y por qué su Deployment no avanza (`ProgressDeadlineExceeded: ReplicaSet "web-7c9d" has timed out progressing`);
- hasta 3 de sus pods, primero los que no están listos: fase, condiciones que no se cumplen y el estado de cada contenedor (esperando, corriendo o terminado, con el motivo), sus reinicios y su último código de salida;
- las últimas 200 líneas del registro de cada contenedor, y las 200 de antes de su último reinicio cuando se reinició;
- los últimos 50 eventos del espacio de nombres sobre ese Deployment, su conjunto de réplicas y sus pods.

En una computadora (sin clúster), es el contenedor de cada servicio: su estado, código de salida, reinicios y últimas 200 líneas, leídos antes de quitar los contenedores de la versión fallida.

Las líneas que parecen un secreto (un token, una llave privada, un `password=`, una URL con contraseña) se omiten, y una versión guarda a lo más 64 KiB: primero se recortan los registros más largos, conservando su final. Se guarda **30 días** (tabla `release_evidence`).

Aparece debajo de la versión fallida en la pestaña **Versiones** (**Lo que se vio al fallar**), en la entrada de la versión en **Problemas**, y para los agentes en `app_estado` (MCP, campo `lo_que_se_vio`) y en el `app_status` del agente programador, como un resumen breve con las últimas líneas. Para leerlo, el ClusterRole de la plataforma necesita `list` sobre los eventos (`deploy/rbac.yaml`; los pods, sus registros y los conjuntos de réplicas ya los lee).

## Estadísticas públicas {#public-stats}

Con `PUBLIC_STATS=true`, rendimiento publica **cifras agregadas** en `GET /api/public/stats` para una página pública. Un portafolio puede mostrarlas, por ejemplo, en una sección *En vivo desde el laboratorio de casa*.

Con `STATS_LISTEN` definido (aquí `:8081`), las estadísticas se sirven **solo en ese puerto interno**, que el Service expone como `stats` y que la entrada pública no dirige. La página las obtiene del lado del servidor por la red del clúster (`http://rendimiento.rendimiento-system.svc.cluster.local:8081/api/public/stats`), así que se pueden alcanzar desde dentro del clúster pero **no desde internet**.

| Parte | Contenido |
|---|---|
| `delivery30d` | despliegues, construcciones y su éxito, tiempos típicos de construcción y del envío a en vivo, versiones verificadas y fallidas, reversiones automáticas, interrupciones y recuperación media, despliegues por día |
| `sites` | cada comprobación de URL pública: si está activa ahora, disponibilidad de 24 horas y de 30 días, tiempo de respuesta típico, disponibilidad diaria de 90 días y por hora de 48 horas |
| `cluster` | pods y aplicaciones y, por nodo, una **etiqueta genérica** (plano de control, trabajador 1…, nodo con GPU), arquitectura, si está listo, CPU y memoria, pods y GPU |
| `recent` | las últimas versiones: aplicación, número, hora, resultado de la verificación y si fue una reversión automática |

A propósito es vaga sobre la instalación. **No hay nombres de nodos, sistemas operativos ni versiones de programas** (una versión exacta le dice a un atacante qué vulnerabilidades conocidas probar), ni direcciones, secretos, mensajes de confirmación ni autores. Se calcula como máximo una vez por minuto.

## Dónde viven los datos {#where-the-data-lives}

Los resultados se guardan en el propio Postgres de rendimiento, así que funciona sin ningún sistema de monitoreo:

| Qué | Se conserva | Lo usa |
|---|---|---|
| cada comprobación | 7 días | las gráficas de 24 horas, los percentiles exactos |
| resúmenes por hora (comprobaciones, aciertos, p50, p95) | 400 días | las gráficas de 7 y de 30 días |
| interrupciones | siempre | la lista de interrupciones |

En la vista de 30 días, el p95 de un tramo es el mayor de los p95 de sus horas, una cota superior. Vea [el capítulo de datos](../architecture/data.md#uptime-data).

El resultado más reciente de cada comprobación también se exporta como métricas de Prometheus en `METRICS_ADDR` (`:9090`):
- `rendimiento_uptime_up`
- `rendimiento_uptime_latency_seconds`
- `rendimiento_uptime_checks_total`

Eso queda listo para Grafana en cuanto se recolecte.

## Ajustes {#settings}

| Ajuste | Predeterminado | |
|---|---|---|
| `UPTIME_INTERVAL` | `1m` | Cada cuánto comprobar; `0` desactiva las comprobaciones. |

## En el código {#in-the-code}

| Pieza | Dónde |
|---|---|
| Qué comprobar, ejecutar las comprobaciones, las interrupciones, las métricas | `internal/uptime` (`Targets`, `Checker`, `Prober`) |
| La verificación de versiones y la reversión automática | `internal/platform/verify.go` (`startVerification`, `judge`, `rollbackTo`) |
| Lo que se vio de una versión fallida | `internal/platform/evidencia.go` (`Evidence`, `keepEvidence`), `internal/destino/evidencia.go` y `local_evidencia.go`, `internal/store/evidencia.go`, migración `0068_evidencia.sql`, `web/src/components/evidencia.tsx` |
| El almacenamiento, los resúmenes y las consultas de las gráficas | `internal/store/uptime.go`, migración `0005_uptime.sql` |
| La API | `GET /api/apps/{app}/reliability` en `internal/api/reliability.go` |
| Las gráficas | `web/src/components/reliability.tsx`: SVG simple, sin bibliotecas de gráficas |

**Lo que sigue:** las *tareas* posteriores al despliegue (pruebas rápidas y migraciones contra la versión nueva, dentro del espacio de nombres de la aplicación) como parte de la verificación. Vea la [hoja de ruta](../future/roadmap.md).

## Prueba de restauración con datos sintéticos {#synthetic-restore-check}

La tarea `respaldo-sintetico` de CI crea un clúster aislado de PostgreSQL 17, restaura una base de prueba, verifica su contenido y comprueba que se rechace un archivo truncado. La tarea comprueba la restauración lógica de PostgreSQL. La restauración de volúmenes de Longhorn y la recuperación de respaldos de producción se verifican por separado.

### Elija un respaldo de Longhorn para el simulacro {#longhorn-restore-preflight}

En un clúster de pruebas, exporte el `BackupList` de Longhorn y el `BackupTarget` autorizado en JSON. Ejecute `python3 hack/longhorn-restore-preflight.py --backups backups.json --target target.json --volume pvc-source`, con el identificador exacto del volumen de origen. El resultado identifica la copia completa más reciente para ese volumen y ubicación S3, con el UID del respaldo. Mantenga privadas las exportaciones. La ubicación que muestra la URL del respaldo no demuestra que el punto de conexión configurado sea local. Compruébelo por separado si el destino debe quedarse en casa.

### Haga un simulacro de restauración física {#longhorn-physical-restore-drill}

Use un clúster de pruebas con instantáneas CSI de Longhorn y NetworkPolicy activa. En un espacio dedicado `rendimiento-restore-*`, prepare una base sintética PostgreSQL 17 Alpine del UID 70, con los datos en `pgdata` en la raíz del volumen. Inserte una fila `(1, 'rendimiento-restore-fixture')` en `restore_fixture.public.restore_probe(id, marker)`, detenga PostgreSQL limpiamente y respalde el volumen. Enlace una VolumeSnapshot de CSI con el respaldo remoto mediante un VolumeSnapshotContent con política `Retain`. Etiquete la instantánea de prueba con `rendimiento.ai/restore-fixture=true`.

Exporte en JSON la instantánea lista, su contenido enlazado y la StorageClass temporal de Longhorn. Guarde el resultado de la comprobación previa como `backup.json`. Genere el manifiesto con un identificador nuevo:

```sh
python3 hack/longhorn-restore-drill.py --snapshot snapshot.json --content content.json \
  --storage-class storage.json --backup backup.json --run test0001 > drill.json
```

Revise el manifiesto y use explícitamente el contexto de pruebas para crearlo. El manifiesto empieza con una NetworkPolicy que deniega todo y luego crea un PVC nuevo y un Job con límite de tiempo. Revise en el registro del Job si se comprobó la fila testigo. Anote el respaldo elegido, el resultado y el tiempo transcurrido. Después borre el Job, el PVC y la NetworkPolicy del simulacro por sus nombres exactos. Compruebe que se eliminó el volumen temporal y que siguen disponibles la instantánea y el respaldo de origen.

Las personas administradoras de la plataforma pueden abrir **Entorno → Respaldos** y ver el último intento y la última restauración exitosa de cada base con resultados registrados. El panel muestra el respaldo, la fecha de término, la duración y el resultado.
Cuando usted inicia un ensayo manual, su aviso muestra el resultado de esa solicitud al terminar.

### Habilite los ensayos manuales y mensuales {#enable-restore-drills}

Los ensayos se habilitan por instalación. Revise los permisos opcionales de `deploy/restore-drills.yaml`, indique en el Role el **nombre** del Secret del destino de Longhorn e instálelo por separado. Para espacios distintos de los habituales, ajuste el manifiesto y `RESTORE_DRILL_LONGHORN_NAMESPACE`. El proceso de control ejecuta los ensayos y el proceso de API acepta solicitudes. Dé a los dos el mismo JSON en `RESTORE_DRILL_TARGETS`, por ejemplo:

```json
[{"app":"example","namespace":"example","claim":"postgres-data","destination":"default","database":"example","user":"example","schema":"public","table":"sample_rows","migrationTable":"schema_migrations","migrationColumn":"name","expectedMigration":"migrations/0001_init.sql","minRows":1,"major":17,"maxGiB":10,"monthly":true}]
```

Use `app` vacío para la base de rendimiento. Solo aparecen las bases autorizadas en **Entorno → Respaldos → Probar restauración**. Deje `monthly` en falso para un piloto manual. Los destinos mensuales reciben como máximo una solicitud programada por mes calendario en UTC. El ejecutor admite volúmenes Longhorn v1 ext4 sin cifrado, con un servicio S3 local y datos de PostgreSQL Alpine en `pgdata`. Escoja una tabla representativa y un mínimo de filas. Para verificar migraciones, indique la tabla, su columna de versión y la versión aplicada que espera encontrar.

El ejecutor restaura en un espacio temporal, inicia PostgreSQL sin credenciales de servicio por un socket privado de Unix y después elimina la copia. El clúster debe hacer cumplir NetworkPolicy. La cuenta opcional puede crear espacios de nombres y volúmenes persistentes, y solo lee los Secrets de Longhorn indicados para comprobar el punto de conexión S3. Los fallos quedan en el historial, se registran como problemas de plataforma y se avisan por correo si está configurado. Pruebe con datos sintéticos antes de habilitar una aplicación con datos reales.

## A dónde van los respaldos {#where-the-backups-go}

**Entorno → Respaldos** también dice a dónde manda Longhorn los respaldos de los volúmenes: cada destino de respaldos y el servidor en que escribe. En un destino S3 ese servidor es la dirección de su Secret de credenciales (`AWS_ENDPOINTS`; la plataforma lee solo esa clave, nunca las credenciales), y AWS mismo cuando no tiene; en NFS o CIFS es el servidor de la URL. Un servidor del clúster (`.svc`, `.cluster.local`), de la red de la casa (`.lan`, `.local`, `.internal`, `.home.arpa`) o con solo direcciones privadas está en casa; cualquier otro está fuera.

Un destino fuera es un aviso: los respaldos son todos los datos de las aplicaciones. Con [`NADA_EXTERNO=1`](../environment/sin-nada-externo.md) es un error. Apunte el destino de respaldos de Longhorn a un S3 dentro de la casa (Garage en el clúster, o un NAS); desde ahí se puede hacer una copia fuera, cifrada. Los ensayos de restauración solo restauran desde un destino que sea un Service del clúster.
