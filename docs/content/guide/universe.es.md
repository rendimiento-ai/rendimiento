# El universo: todas las aplicaciones desde arriba {#the-universe-every-app-from-above}

La página **Universo** muestra todo su mundo de aplicaciones en un solo mapa: cada aplicación, los servicios que ejecuta, las bases de datos y cachés que usa, quién llama a quién y a qué llega internet. La página Servicios enlista cada servicio; el universo muestra cómo encajan entre sí.

No hace falta configurar nada: el mapa se arma con lo que rendimiento ya sabe.

Al cambiar de periodo se retira el mapa anterior. Si falla la consulta, pulse **Intentar de nuevo** para volver a consultar ese periodo o elija otro.

## Qué hay en el mapa {#what-is-on-the-map}

El mapa es un valle con sus pueblos, visto desde un cerro:

- **Los pueblos** son las aplicaciones. Más casas, más servicios; un **pozo** cuando corre una base de datos y un **cántaro** cuando corre una caché. Bajo su nombre está su p95: el 95 % de sus llamadas tardó eso o menos. Con **Desplegado de otra forma** activado también aparecen las aplicaciones de ArgoCD, Helm o `kubectl`, los complementos y las llamadas fuera del clúster. **Lo del interior del clúster** (ingress, cert-manager, monitoreo…) se oculta, salvo que una aplicación lo llame o usted lo active.
- **Los barrios** son grupos de aplicaciones (vea [Barrios](#barrios) más abajo): sus pueblos quedan juntos, y sus casas comparten el color de los toldos y del guardapolvo.
- **La orilla del suelo** bajo un pueblo o una casa es su salud: verde cuando pasaron sus últimas [revisiones de disponibilidad](reliability.md) y sus llamadas van bien, **roja** cuando falló una revisión o falla el 5 % o más de sus llamadas, **ámbar** cuando va lento, café cuando no se ha revisado ni medido nada. Lo que va lento o falla lleva además un ⚠ junto a su nombre.
- **Los caminos** son las conexiones: desde el arco de **Internet** hacia los servicios con dirección pública, y entre aplicaciones. Una flecha pequeña en cada camino apunta del que llama al que responde. Con muchos pueblos solo se dibujan los caminos más transitados; elija un pueblo para ver todos los suyos.

Dentro de un pueblo, cada **casa** es un servicio, con su lenguaje bajo el nombre; una casa alta es una tarea o proceso que solo llama a otros. Las llamadas de otras aplicaciones y de internet entran por el **zaguán**, y las llamadas a otras aplicaciones salen por **letreros** con su nombre.

Lo demás está ahí para darle vida y no significa nada: los cerros, el río, los árboles, la milpa, la fuente y, dentro de un pueblo, la **presidencia municipal** con un reloj que da la hora real. Con el movimiento apagado todo se queda quieto, y el mapa se sigue dibujando.

## De dónde salen los caminos {#where-the-roads-come-from}

| Camino | Origen | Ejemplo |
|---|---|---|
| declarado | una entrada `needs:` en el `rendimiento.yaml` de quien llama | `needs: [postgres]`, `needs: [{service: api}]` |
| encontrado en su entorno | una variable de entorno de quien llama que apunta al servicio (la misma detección del [catálogo de servicios](needs.md)) | `API_URL=http://api.wellness.svc.cluster.local` |
| dirección pública | un Ingress dirigido al servicio, desde el arco de Internet | `https://wellness.example.com` |
| visto en trazas | una llamada medida por el [colector](#latency-on-every-line) que nadie declaró | una llamada a `api.openweathermap.org` |

Un camino que nadie ha medido es una **vereda punteada**; uno medido es de tierra firme y lleva viajeros (vea abajo). El panel dice cómo se sabe de cada camino. Los valores que se leen de secretos no se ven, así que una conexión cuya dirección solo está en un secreto aparece únicamente cuando se declara con `needs:` o se mide. Declarar las necesidades completa el mapa.

## Barrios {#barrios}

Cada aplicación queda en un barrio:

1. **El suyo**, cuando su `rendimiento.yaml` lo dice: `barrio: Pagos` (letras, dígitos, espacios y guiones, hasta 40; los acentos se permiten). Úselo para un equipo o un dominio.
2. Si no, **el barrio de las aplicaciones con las que más habla**: las aplicaciones que se llaman entre sí terminan juntas, con el nombre de la más grande (*Barrio de stockpulse*). El tráfico medido cuenta más que una conexión declarada, así que ganan los vecinos más ocupados.
3. Las aplicaciones que no llaman a ninguna otra van a **el centro**.
4. Lo que rendimiento no despliega (complementos, lo desplegado de otra forma, las llamadas fuera del clúster) está en **las afueras**.

## Cómo usarlo {#using-it}

- **Desde el cerro, o dentro.** El mapa abre con todos los pueblos y ya elegido el que más atención pide; el panel de al lado dice su versión, su p95 y sus caminos. Toque un pueblo para elegirlo; tóquelo otra vez, o use **Entrar al pueblo**, para entrar, y ahí toque una casa, el pozo o un camino. **Esc** sube un nivel, y el rastro sobre el mapa (*Todos los pueblos › wellness*) regresa. El lugar queda en la dirección (`?barrio=centre&pueblo=wellness`, y `&casa=api` para uno de sus servicios, por su nombre), así que una vista se puede guardar o compartir.
- **Toque un camino** para ver lo que pasa por él: llamadas por minuto, fallas, p50 y p95 con una gráfica del periodo, cómo se sabe de él y botones para ir a cualquiera de sus extremos. Un camino entre dos pueblos enlista las conexiones que lo forman. El panel enlista los mismos caminos, y ahí se abre cada uno. Los caminos responden a un toque aunque el dedo quede un poco al lado.
- **Acerque** pellizcando o con **+** y **−**, o con la rueda del ratón; el porcentaje entre ellos vuelve al nivel completo. Ya de cerca, **arrastre** para moverse.
- **2D, 3D o Lista.** El selector de arriba dibuja el mismo valle plano (**2D**, la opción inicial), en **3D**, o como una **Lista** sencilla para leer y elegir. En 3D, arrastre con el botón derecho del ratón o con dos dedos para **girarlo e inclinarlo**, o gírelo de esquina en esquina con **⟲** y **⟳**; todo lo demás funciona igual (los niveles, los toques, el panel, la dirección). La elección se guarda en este dispositivo. El 3D necesita WebGL; en un navegador que no lo tiene, el mapa se queda en 2D y lo avisa.
- **Ir a una aplicación** lleva directo a una aplicación por su nombre.
- **¿Cuándo empezó la demora?** Bajo el mapa, doce barras dicen el p95 de lo elegido a lo largo del periodo, contra una línea en medio segundo; la frase de arriba dice desde cuándo la pasa. Elija una barra para leer su momento.
- **Toda la región**, al pie, se lee como una pizarra de mercado: cada barrio y los caminos entre ellos con sus llamadas por minuto, una pequeña tendencia del periodo y el cambio (▲▼) de su inicio a su final; **Pide atención** enlista lo que falla o va lento (si hay más de uno, se abre solo).
- **El panel** guarda más en sus pliegues: los servicios del pueblo, sus llamadas en números y cómo leer el mapa. **Abrir aplicación** lleva a la página de la aplicación, **En línea** a su dirección pública y **Abrir en Servicios** a la entrada del servicio en el catálogo.
- **Los momentos de un servicio.** Toque un servicio observado y el panel enlista también lo que hace, según sus trazas: **sus propios momentos** (lo que las [bibliotecas observa](observa.md) marcan con `tramo`, y el trabajo del propio agente), las **rutas que atiende** (`GET /api/moments`) y las **llamadas y consultas que hace** (`SELECT wellness`), cada uno con llamadas por minuto, fallas, p95 y tendencia. Toque uno para ver su latencia en el periodo.
- **Las solicitudes recientes de un servicio.** Debajo de sus momentos, el panel enlista las solicitudes que pasaron por ese servicio y que guardó el [servicio de trazas](#following-one-request), de la más nueva a la más vieja: si **falló**, **fue lenta** o es **de muestra**, cuánto tardó y cuándo. **Solo las que fallaron** acota la lista. Toque una para seguirla paso a paso.
- **Actualizar** reconstruye el catálogo desde el clúster en ese momento. Si no, la página se recarga cada minuto y recibe al instante el catálogo que hay: cuando tiene más de 30 segundos, se lee uno nuevo detrás para la siguiente vez (uno a la vez). Un clúster que tarda en contestar, durante una actualización por ejemplo, no detiene el mapa: lo que corre ahí y partes de la barda se ven como siluetas grises hasta que conteste, y la página vuelve a preguntar cada pocos segundos.

## La barda {#the-wall}

En un clúster, el mapa también muestra la [frontera entre organizaciones](../architecture/security.md#organizations-in-the-cluster) como una barda alrededor de los pueblos de su organización:

- **Una barda de adobe** con una hilera de teja encima cuando la frontera está encendida; **mojoneras** cuando está apagada: el terreno es suyo, pero cualquiera entra.
- **Los zaguanes** en el lado de atrás son lo que deja entrar: el controlador de ingress (el tráfico público), rendimiento (sus revisiones de versiones y de disponibilidad), y cada espacio de nombres o rango de direcciones de la lista de los ajustes.
- **Una tranca roja** en el lado de enfrente es un espacio de nombres que llama a una de sus aplicaciones desde fuera (sus cargas de trabajo apuntan en su entorno al servicio de la aplicación): *detenido* con la frontera encendida, *se detendría* con ella apagada. rendimiento no ve el tráfico, así que lo que llama a una aplicación sin decirlo en su entorno no se dibuja.
- **Una línea baja de piedra** alrededor de cada pueblo que la frontera cubre; **una roja y cortada** alrededor de una aplicación que deja fuera: una aplicación con `sharedNamespace`, o una con un pod en un nodo cuya red no aplica las políticas. Marque ese nodo una vez, `kubectl label node <nodo> rendimiento.ai/network-policy=no`, y sus aplicaciones aparecen fuera.
- **Los postigos amarillos** en esa línea son servicios con `lan:`, abiertos a la red local.
- **Un xoloitzcuintle** está echado junto a la barda: dormido cuando nada se detiene, de pie y ladrando cuando hay una tranca. Con el movimiento apagado, se queda quieto.

Toque la barda, un zaguán o una tranca para leer lo mismo en palabras. Un administrador de la organización de la plataforma puede usar **Dejarlo entrar** desde una tranca, que agrega el espacio de nombres a la lista de la frontera ([Configuración](../reference/config.md#organizations-in-the-cluster)). La pestaña **Servicios** de cada aplicación dice lo mismo para ella, y **Entorno → Ajustes → Aislamiento y cuotas** cuenta las aplicaciones que están dentro y lista las que están fuera.

## La latencia en cada camino {#latency-on-every-line}

Con las trazas activadas, cada camino lleva también lo medido en el **Periodo** que se elige arriba (15 minutos, una hora, 24 horas): **llamadas por minuto**, la proporción que **falló** y cuánto tardaron (**p50**, la mitad fue más rápida; **p95**, el 5 % más lento), cada una con su tendencia a lo largo del periodo. Los caminos se vuelven **más anchos** con más llamadas, **rojos** cuando falla el 5 % o más y **ámbar** cuando el 5 % más lento tarda medio segundo o más. Por los caminos medidos van viajeros a pie y a caballo, del que llama al que responde: más mientras más llamadas, y más lentos mientras más tarden. El número bajo el mapa los cuenta. Si desactiva el movimiento en la barra superior, se quedan quietos.

Las llamadas **vistas solo en las trazas** (nadie las declaró) tienen sus propios caminos: una llamada a un servicio que ningún `needs:` menciona, a una base de datos o a una API **fuera del clúster**, agrupadas en *Fuera del clúster*, en las afueras.

### Cómo activarla {#turning-it-on}

1. Instale el complemento **OpenTelemetry Collector** (Complementos). Recibe las trazas y escribe los números, el grafo de servicios, en el almacén de métricas; con un exportador `otlphttp` hacia `rendimiento-traces`, también le envía cada tramo al [servicio de trazas](#following-one-request). Ponga como dirección de escritura su VictoriaMetrics o Prometheus. Antes se descartan las revisiones de salud (las sondas de Kubernetes, `kube-probe/…`, y las revisiones de disponibilidad de rendimiento, `rendimiento-uptime/…`), para que no dibujen una línea desde Internet hacia cada servicio.
2. En la plataforma, defina `TELEMETRY_ENDPOINT` con el colector y `METRICS_URL` con el almacén de métricas ([Ajustes](../reference/config.md#traces-and-the-universe)).
3. En el `rendimiento.yaml` de una aplicación, agregue `observe: true` (o `observe: true` en un solo servicio). El siguiente despliegue agrega las trazas.

Lo que recibe cada servicio:

| `language` | Lo que agrega rendimiento |
|---|---|
| `java` | el agente de OpenTelemetry para Java, cargado con `JDK_JAVA_OPTIONS` (Java 9 en adelante), así que el `JAVA_TOOL_OPTIONS` de la propia imagen se queda |
| `node` | el agente de OpenTelemetry para Node, cargado con `NODE_OPTIONS` (después de las opciones propias de la imagen o de la aplicación) |
| `python` | el agente de OpenTelemetry para Python, por `PYTHONPATH` (después de las rutas propias de la imagen o de la aplicación), con sus paquetes después de los de la aplicación |
| `go`, otros, imágenes listas | solo las variables `OTEL_*`, para un SDK de OpenTelemetry en el código |

Cada servicio observado se llama `aplicación/servicio` (`OTEL_SERVICE_NAME`); así un camino medido encuentra sus casas. Un contenedor de inicio pequeño copia el agente al pod; agrega memoria (el de Java es el que más, unos 100 MB) y algo de tiempo de arranque, así que actívelo donde quiera ver. Se conserva una cuarta parte de las trazas (`TELEMETRY_SAMPLE_RATIO`), que basta para los promedios.

!!! note "Las variables de la propia imagen"
    Una variable que se pone en el pod reemplaza la del `ENV` de la imagen con el mismo nombre; no se le suma. El agente de Java va en `JDK_JAVA_OPTIONS`, así que el `JAVA_TOOL_OPTIONS` de una imagen (memoria, recolector de basura) se queda; una imagen con Java 8 no lee esa variable y no se traza. `NODE_OPTIONS` y `PYTHONPATH` no tienen una gemela así, por eso en cada despliegue rendimiento lee el `ENV` de la imagen en el registro: si pone una de ellas (`NODE_OPTIONS=--max-old-space-size=256`, por ejemplo), el pod recibe ese valor con el agente después. La que se ponga en el `env` del servicio en `rendimiento.yaml` gana sobre la de la imagen, como pasaría sin el agente. Una imagen que el registro no deja ver (una privada en otro lado) recibe el agente solo, y la plataforma anota por qué en su bitácora.

!!! note "Python: ganan los paquetes de la aplicación"
    El agente de Python trae su propio `opentelemetry`, `protobuf`, `wrapt` y más. rendimiento lo carga con un `sitecustomize` propio que pone la carpeta del agente **al final** de `sys.path`: gana lo que instaló la aplicación, y el agente solo agrega lo que a ella le falta. Una aplicación que sube `opentelemetry-api` (fastapi lo jala) ya no deja de arrancar porque el del agente es más viejo. Si el agente no logra cargar, la aplicación arranca sin trazas y su registro dice `rendimiento: the OpenTelemetry agent did not load`, con la versión de `opentelemetry-api` de la aplicación y la del agente. El SDK del agente tiene que ir con la API de la aplicación: cuando la de la aplicación es más nueva, la imagen del agente va atrasada (`DefaultAgents`, que Renovate mantiene al día en el repositorio de rendimiento).

!!! note "Python en Alpine"
    El agente de Python está hecho para glibc. En una imagen Alpine (musl) puede no cargar: la aplicación arranca igual, sin trazas. Use una imagen basada en Debian para trazarla.

Un servicio en Go se mide de todos modos desde el otro lado: las llamadas *hacia* él desde un servicio observado las cronometra quien llama.

## Seguir una solicitud {#following-one-request}

Un camino dice cómo le va a un servicio en promedio; la **cascada de una solicitud** dice en qué se le fue el tiempo a una sola. Ábrala desde **Solicitudes recientes** de un servicio: cada paso (tramo) de la solicitud en el orden de las llamadas, cada uno debajo del que lo hizo, con una barra de cuándo corrió dentro de la solicitud y cuánto tardó. Los colores siguen al servicio, así que se ven los saltos entre servicios; un paso que falló está en rojo. Toque un paso para ver qué hizo (atendió una solicitud, hizo una llamada, un momento propio), cuándo empezó, su mensaje de estado, sus atributos (la ruta, la consulta, el código de estado) y sus eventos (una excepción con su pila, una bandera que anotaron las [bibliotecas observa](observa.md)). **Recorrer los pasos** los pasa uno por uno, y un aviso dice cuándo algunos corrieron al mismo tiempo, para que no se sumen sus duraciones.

Las solicitudes las guarda el **servicio de trazas** (`rendimiento-traces`, [`ROLE=traces`](../architecture/overview.md#three-services)). El colector le envía cada tramo; espera 20 segundos a que lleguen los tramos de una solicitud y luego guarda:

- cada solicitud en la que **falló** un paso;
- cada solicitud que tardó **`TRACE_SLOW`** o más (1 segundo);
- **`TRACE_SAMPLE`** de las demás (una de cada diez), elegidas por el identificador de la solicitud, así que una solicitud se guarda o se descarta completa. Las revisiones de salud (`/health`, `/healthz`, `/api/health`, `/livez`, `/readyz`, `/ping`) quedan fuera de la muestra; solo se guardan si fallan o son lentas.

Van a Postgres, una partición por día, y un día se borra completo después de **`TRACE_RETENTION_DAYS`** (7). Al colector solo llega lo que muestrean los servicios (`TELEMETRY_SAMPLE_RATIO`, una cuarta parte), así que el servicio de trazas ve una cuarta parte de las solicitudes y guarda las interesantes entre ellas. Ponga la proporción en `1` para ver cada falla.

Para agregar a las trazas los momentos que solo el código conoce (un pago, un reporte) y banderas de funciones, use las [bibliotecas](observa.md) para Node, Python y Java.
