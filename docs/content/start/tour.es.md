# Un recorrido por la interfaz

El panel está en **https://rendimiento.example.com**. Se entra con GitHub; solo pasan los [miembros](../guide/members.md), cada uno con su función. La barra tiene todas las páginas, por grupos ([La barra superior](#top-bar)).

```mermaid
flowchart TB
    top[Barra superior] --> apps[Aplicaciones /]
    top --> num[Números /numeros]
    top --> svc[Servicios /services]
    top --> add[Complementos /addons]
    top --> env[Entorno /environment]
    top --> seg[Seguridad /seguridad]
    top --> infra[Infraestructura /infraestructura] --> nodo[Página del nodo /infraestructura/nodos/:nombre]
    top --> new[Nueva aplicación /new]
    apps --> app[Página de la aplicación /apps/:name]
    app --> gl[De un vistazo]
    app --> mesa[Mesa de trabajo /apps/:name/mesa]
    app --> ov[Resumen /apps/:name/overview]
    app --> runs[Ejecuciones] --> run[Página de la ejecución /apps/:name/runs/:id]
    app --> rel[Versiones]
    app --> set[Configuración]
    add --> det[Página del complemento /addons/:name]
```

La franja al pie de cada página dice qué rendimiento contesta, a cualquiera con sesión: su versión (o la confirmación de la que se construyó), el sistema para el que es su programa, y si corre en una computadora o en un clúster de Kubernetes, como en `v0.2.1 · Linux arm64 · en una computadora`. Dé esa línea cuando reporte algo.

## La barra superior {#top-bar}

La misma barra está en todas las páginas. Cada grupo abre una lista corta de sus páginas, y el grupo en que está usted queda encendido:

- **Aplicaciones**: Mis apps, Nueva aplicación, Agentes de IA, Universo, Servicios (operadores, en un clúster) y [Números](#numbers), que también guarda el uso de la interfaz y las señales de vida.
- **Entorno** (operadores): su estado, las actualizaciones, los [complementos](#add-ons), las conexiones, los respaldos y los ajustes.
- **[Infraestructura](#infrastructure)** (operadores, en un clúster): los nodos, la capacidad, la red y los servicios.
- **Ruta**: lo que espera su palabra, los encargos, los agentes y el cuaderno.
- **La Plaza**: Problemas, con cuántos hay abiertos (operadores), [Seguridad](../guide/agente-seguridad.md), Para integrar, Bitácora (no invitados), Mercado, Correo y el registro técnico (operadores).
- **Accesos**: Miembros, Permisos, Llaves y sus cuentas.

Después vienen la **Guía** (la página de este libro sobre el lugar en que está), el buscador, la campana, el día o la noche, los colores, el movimiento, el colibrí que contesta preguntas y su cuenta. Bajo el título de cada página están las secciones de su grupo.

- **El buscador** encuentra, mientras escribe, aplicaciones por su nombre o su repositorio, ejecuciones por su número o su rama (entre las últimas de sus aplicaciones, o cualquier número que escriba) páginas por su nombre, cada **ajuste y lugar** de rendimiento por cualquier palabra para él (*llaves*, *Cloudflare* o *correo* encuentran Entorno → Llaves; *capacidad* o *memoria*, la Capacidad), cada uno con un enlace **Libro** a su página del libro, y las **secciones del libro** por su título, que abren el libro ahí en otra pestaña; en su idioma y con o sin acentos. Pulse **/** en cualquier página para ir a él (no mientras escribe en una caja), las flechas para moverse, **Intro** para abrir el primer resultado y **Escape** para vaciarlo y cerrarlo. La página Aplicaciones tiene además su propia caja, que filtra sus tarjetas.
- **El menú de su cuenta** tiene quién es usted (abre Miembros), la **organización** (una lista cuando pertenece a más de una), el **tema** (día o noche, la familia de colores y el movimiento), el **idioma** y la bandera, **Mis comentarios** (lo que le escribió al equipo y sus respuestas) y **Cerrar sesión**. Escape o un clic afuera lo cierra; las flechas se mueven entre sus renglones.

En un teléfono los grupos son uno o dos renglones cortos bajo la marca, las secciones se abren con **Cambiar**, y el tema y el movimiento están en el menú de su cuenta.

Quien no ha iniciado sesión ve una barra más corta en las páginas públicas (la presentación, iniciar sesión, pedir acceso, la configuración inicial, un comentario público), con el pueblo debajo.

## Aplicaciones {#apps}

La página de inicio dice en una frase, bajo su título, cómo está todo: cuántas aplicaciones requieren atención y cuántas ejecuciones siguen en curso (y caen pétalos cuando una aplicación estrena versión mientras está abierta).

Luego **Hoy en el equipo**, con los números de ayer en una línea (*Ayer: 68 ejecuciones, 13 fallaron ▸*): tóquela y [el marcador del día](../guide/ai.md#the-days-summary) se abre ahí mismo; **Plegarlo** lo cierra. Debajo, tres tarjetas del mismo tamaño (una bajo otra en un teléfono), con su cuenta cuando es más de uno:

- **En curso**: hasta tres ejecuciones en cola o en marcha, con el paso de ahora (o cuántos van a la vez) y cuánto lleva, y un enlace para seguirla. Se actualiza sola. Cuando nada corre, la última ejecución que terminó.
- **Espera su revisión**: lo que las [mesas de trabajo](#the-app-page) de las aplicaciones tienen en su turno, primero las aplicaciones con más, cada una una puerta a su mesa.
- **Requiere atención**: las aplicaciones con una comprobación caída o cargas de trabajo que fallan, cuya última versión falló, o de las que ayer no pasó ninguna ejecución, cada una con el porqué y el camino a ella.

**Todas las aplicaciones** tiene los filtros con su cuenta (*Todas*, *Saludables*, *Atención*, *Con actividad* y, cuando las hay, *Falló la última*) y su propio buscador, por nombre, repositorio o dirección (la dirección de la página lo guarda, `?q=`); un renglón dice cuántas coinciden, con **Quitar la búsqueda**. Cada tarjeta trae la flor de la aplicación en su maceta (marchita cuando requiere atención, un brote antes de su primera versión), su versión y cuándo corrió por última vez, su estado, su última ejecución (la abre), una frase con lo que hace ahora y su **disponibilidad de las últimas 24 horas**: una barra por hora, con las revisiones que hace rendimiento (verde cuando todas respondieron, ámbar cuando fallaron algunas, rojo cuando falló la mayoría, hueca cuando no hubo), con cuántas revisiones fueron y el tiempo en que respondieron 95 de cada 100. Al pie, cuántos servicios tiene, **Ejecuciones** y **Ver resumen**; la flecha abre su dirección pública. Los estados se actualizan en vivo.

**Visitas y entregas** tiene los visitantes de los últimos siete días completos, con el detalle por aplicación en **Visitantes por aplicación** (donde [Umami](../guide/visits.md) está configurado), y las ejecuciones del último día resumido por hora, en rojo las horas con fallos; los operadores tienen ahí también los últimos 30 días. Cada bloque se pliega bajo su nombre. Al pie, una sola línea tranquila: los visitantes de la semana (abre [Números](#numbers)), cuántas de las versiones de ayer quedaron sanas (abre el marcador) y, para los operadores donde está configurado, el [Mercado](../guide/mercado.md).

Arriba de todo solo queda lo urgente: el aviso del entorno, cuando el clúster tiene uno. Lo demás que antes eran avisos aquí (cambios a producción que esperan aprobación, una versión nueva de rendimiento, las señales la primera vez) está en la campana.

### Personalizar {#customize-home}

**Personalizar**, junto a *Hoy en el equipo*, abre la lista de las secciones del inicio, cada una con su interruptor: En curso, Espera su revisión, Requiere atención, Todas las aplicaciones, El marcador de ayer desplegado, Visitas, Entregas y la lluvia de pétalos. Arrastre un renglón para cambiar el orden, o use sus flechas (también funcionan con el teclado); la página cambia mientras tanto. **Guardar** lo guarda para usted, en el servidor, así su teléfono muestra lo mismo en cada organización a la que pertenece; **Cancelar** lo deja como estaba; **Volver a lo de siempre** olvida lo suyo y muestra lo predeterminado. Un administrador de la plataforma también tiene **Hacer esto lo predeterminado para todos**: lo que ven quienes nunca personalizaron su inicio (y **Volver a lo de fábrica**). De fábrica está encendido todo menos el marcador, que queda plegado. Quien ya guardó su inicio, o tiene uno predeterminado por un administrador, lo conserva como estaba.

## Números {#numbers}

Explore los últimos siete días completos de [Umami](../guide/visits.md) por aplicación y por día. Abra **Visitantes** para comparar los totales móviles. Los operadores también pueden consultar las entregas de las últimas doce semanas y el [uso de la interfaz](../guide/uso.md).

## Nueva aplicación {#new-app}

Cuatro pasos, en una barra arriba, con la tarjeta del paso y, a un lado, un semillero cuya planta crece con cada uno. Puede volver a un paso anterior sin perder lo que escribió, hasta que la aplicación se crea.

1. **Código**: cada repositorio que la aplicación de GitHub puede ver, y los de las otras forjas que conectó, con un filtro. Al elegir uno se ejecuta la detección sobre él. Si aún no tiene qué desplegar, el semillero (y la página de Aplicaciones cuando está vacía) enlaza **el ejemplo**, [rendimiento-ai/hola](https://github.com/rendimiento-ai/hola): una página servida por nginx, que GitHub copia a su cuenta.
2. **Ajustes**: el nombre de la aplicación y, por cada servicio detectado, su puerto, instancias, ruta de salud, URL pública (subdominio más zona), tamaño y **Necesidades** (PostgreSQL, Redis u otro servicio elegido del catálogo; vienen marcadas cuando el código usa una biblioteca cliente para ellas). **Más opciones** despliega el almacenamiento, los secretos, las pruebas y las variables de entorno. Si el repositorio no tiene Dockerfile, en **Cómo construir** usted elige entre **construir desde el código fuente** (Railpack, lo recomendado) y **agregar un Dockerfile generado**. Si ya hay algo en ejecución en el espacio de nombres de destino (desplegado con ArgoCD o a mano), un panel de migración ofrece **asumir su control** en su lugar. Lo que se encontró en el código está en el pliegue del semillero.
3. **Revisión**: lo que se va a crear, servicio por servicio, y lo que pasa en el repositorio. Nada se crea antes del botón de este paso. Para un repositorio nuevo, rendimiento abre una solicitud de incorporación que agrega `rendimiento.yaml` (y un Dockerfile si eligió uno); la solicitud se construye y se comprueba, e **integrarla despliega**. Para un repositorio que ya tiene `rendimiento.yaml`, la primera construcción empieza de inmediato.
4. **Prueba**: cómo va la primera ejecución de la aplicación, con los enlaces a ella, a la aplicación y a la solicitud.

## La página de la aplicación {#the-app-page}

Sus secciones van en seis pestañas, cada una una sola pregunta (la dirección de cada sección la sigue abriendo, bajo su pestaña): **Hoy** (*De un vistazo*, con las cifras de la aplicación), la **Mesa de trabajo** (que se abre primero para quien escogió ver lo técnico), **Entregas** (*Ejecuciones*, *Caminos*, *Abiertas*, *Integración*, *Versiones*: abre en Ejecuciones, y luego en la última sección vista en este dispositivo; avisa cuando la última ejecución falló), **En vivo** (*Servicios*, *Confiabilidad*, *Visitas*), la **Libreta** y la **Configuración**. En el teléfono se abren con **Cambiar**. La escena de arriba sigue a la pestaña, y una aplicación que no responde tiene los faroles apagados. Al volver de una ejecución, su lista regresa con el mismo filtro y en el mismo lugar.

**De un vistazo**
:   Lo que la mayoría necesita, y lo primero que se abre. Su encabezado, a lo ancho de la tarjeta: un cempasúchil abierto y respirando mientras la aplicación corre, que cierra sus pétalos cuando va lenta o falla a veces y se marchita cuando no responde (un brote verde antes de su primera versión); un colibrí revolotea mientras un agente trabaja en la aplicación. A un lado, su estado en una palabra, una frase del [resumen del día](../guide/ai.md#the-days-summary), las direcciones donde responde la aplicación (cada una un enlace), qué tan rápido responde, cuántos cambios tuvo la semana y cuánto de la semana estuvo en línea, y los botones **Construir ahora** (no para los invitados) y **Ver ejecuciones**. Debajo, tres columnas, lado a lado en una pantalla ancha y una bajo otra en un teléfono. **Ahora**: cada ejecución que corre para la aplicación, con su rama, sus pasos como barritas, el paso en que va y cuánto lleva, y un enlace a ella (o una línea discreta cuando no corre nada); luego **Esperan su atención**: una publicación que falló y las líneas de *Le toca a usted* de la mesa de trabajo (una solicitud de cambios que pasó o falló, un conflicto, trabajo de los agentes que espera revisión), cada una una puerta a la mesa. **Esta semana**: un punto por día (verde, ámbar cuando estuvo lenta, rojo cuando no respondió un rato) con una línea sobre el peor día, y sus visitas de los últimos siete días en barras, con los visitantes y cómo se comparan con la semana anterior. **Lo último** es su diario: ejecuciones, versiones y encargos con la hora, y el día en que nació; debajo, mientras le faltan números (aún sin revisiones de disponibilidad, visitas apagadas, sin copias de vista previa), tarjetas con los pasos que los traen, y cada una se va cuando se cumple. Los nombres de las ramas, aquí y en las demás pestañas, son enlaces a la rama en GitHub. **Ver los detalles** lleva a la mesa de trabajo; **Mostrarme lo técnico primero** hace que en este dispositivo se abra primero la mesa. Con el movimiento apagado, la flor, el colibrí y las barras se quedan quietos.

**Mesa de trabajo**
:   Todo lo abierto de la aplicación, en una lista: cada línea de trabajo es una rama con su solicitud de integración, su última ejecución y los encargos sobre ella (o un encargo sin rama), con lo que necesita y un enlace para hacerlo. **Le toca a usted**: una rama que pasó y se puede integrar (o que GitHub no deja integrar sin una revisión), una que choca con la rama principal, una que falló y nadie tiene, una solicitud abierta que nunca se probó aquí, y el trabajo que un agente entregó para su revisión. **Trabajando**: una ejecución en curso, o un agente que tiene el encargo. **Sobra: se puede cerrar**: una solicitud abierta con la misma confirmación que otra (la original es la más vieja, o la que ya entró), y una rama que falló hace más de una semana sin solicitud. **Entró hoy**: lo que se integró en el último día. Una línea que sobra tiene **Cerrar** (la solicitud se cierra sin integrar y su rama se borra) o **Borrar la rama**; pregunta antes, y rendimiento nunca lo hace solo. El inicio dice cuántas cosas esperan su atención en cada aplicación, con el enlace a su mesa. Arriba, **¿Qué le cambiamos?** convierte lo que usted escribe en un encargo sobre la aplicación (su primera línea es el título), con ideas a un toque; de ahí lo toma un agente. Los agentes leen la misma mesa con `mesa_leer` antes de abrir una rama.

**Servicios** (en En vivo)
:   Una tarjeta por servicio: réplicas listas, URL pública, estado del DNS y del certificado, y la imagen en ejecución. **Provisto para esta aplicación** muestra la base de datos y la caché de `needs:`, qué servicios las usan y cómo conectarse desde su computadora. **Actualizaciones de dependencias** es el interruptor de Renovate por aplicación. **Recursos** es un árbol en vivo de los objetos de Kubernetes (Deployments, pods, Services, Ingresses) con su salud.

**Ejecuciones**
:   Cada ejecución de integración continua, primero [por rama](../guide/builds.md#runs-by-branch): una fila por rama con el estado de su última ejecución y sus ejecuciones como puntos, primero lo que le toca a usted (por revisar, lo que falló, para integrar), luego lo que corre o espera, y las integradas plegadas. Abra una rama para ver los pasos de su última ejecución, sus ejecuciones y su siguiente paso. **Todas las ejecuciones** es la lista completa (confirmación, rama, estado y duración), con filtros por [tipo de rama](../guide/builds.md#kinds-of-branch): la rama principal, con solicitud de incorporación, arreglos, funciones, versiones, dependencias y otras ramas. Un buscador encuentra una rama, un encargo o una solicitud en las dos. **Construir ahora** inicia a mano una construcción de la rama principal. Debajo de la lista, **en qué nodos corren sus pasos**: una fila por nodo con sus pasos, sus fallas y los minutos que tardan ahí una prueba y una construcción en los últimos 7 días, y **lo que se nota**, solo con las cifras (sin IA): un paso que falla en un nodo y pasa en los otros (con sus ejecuciones), un paso que tarda tres veces o más en un nodo, y un nodo donde nada falló.

**Página de la ejecución**
:   Arriba, cómo va, su rama y su confirmación, y cuatro cifras: cuánto tardó, los pasos listos, cuántos corrieron a la vez y los nodos activos. Debajo, sus pasos, de tres formas (el interruptor recuerda su elección en este navegador): la **Cronología**, cada paso en su carril a lo largo de la ejecución, con el lugar en que llegó, cuánto tardó y el nodo en que corrió (con su arquitectura; una imagen para dos muestra el nodo de cada mitad), y un tramo punteado antes de los que esperaron; **Por nodo**, los mismos pasos bajo el nodo en que corrió cada uno; o los **Hilos**, la ejecución como un tejido, donde del cambio sale un hilo por cada paso que no espera a nadie, tan largo como lo que tardó, y un paso que espera a otros empieza en el nudo de sus hilos. Mientras la ejecución corre, las barras y los hilos de los pasos que corren crecen y brillan, uno que terminó se detiene donde llegó, y una marca tenue de guiones muestra dónde terminó cada paso la última vez que pasó una ejecución del mismo tipo. La página se pone al día sola cuando se cae la conexión o el teléfono la suspende. Toque un paso y su registro en vivo se abre justo debajo de su carril (tóquelo otra vez para cerrarlo), con su duración y, para las construcciones, la huella de la imagen y el demonio de BuildKit que la construyó. Los pasos reutilizados muestran de qué versión vienen.

**Versiones**
:   Cada versión con su confirmación y sus imágenes; **Revertir** a cualquiera de ellas.

**Configuración**
:   Defina los valores de los secretos que declara la aplicación (nunca van a git), y la **Zona de peligro**: *Desconectar* (dejar de administrarla y dejar todo en ejecución) o *Eliminar* (después de mostrar exactamente qué se quitaría: espacio de nombres, volúmenes, secretos).

## Servicios {#services}

Cada Service del clúster, en una lista a la izquierda con tres grupos:

- **Sus aplicaciones y complementos**: lo que despliega rendimiento;
- **En otras partes del clúster**: desplegado con ArgoCD, Helm o `kubectl`;
- **Interior del clúster**: entrada, certificados, almacenamiento, integración continua.

Dentro de cada grupo, los servicios se ordenan por lo que hacen: Bases de datos, Cachés y colas, IA, Almacenamiento, Monitoreo y analítica, Web y API, Herramientas de desarrollo, Plataforma, cada uno con un punto que dice si está listo. La búsqueda abarca todos los grupos. Elija un servicio y a la derecha verá **de dónde viene** (aplicación, carpeta del repositorio, imagen, aplicación de ArgoCD o instalación de Helm), **qué expone** (puertos, URL públicas, dirección en la red local, comprobación de estado, rutas), **cómo conectarse** (direcciones y un fragmento de `rendimiento.yaml` para copiar) y **quién lo usa** (encontrado en las variables de entorno de otras cargas de trabajo).

## Complementos {#add-ons}

Una lista a la izquierda, con una caja de búsqueda sobre toda ella, y el complemento elegido a la derecha.

- **Pide atención** e **Instalados**: cada complemento instalado con su fase (*Sincronizado*, *Cambios pendientes*, *Requiere revisión*, *Error*, *Suspendido*) y su origen (los que están en *Error*, *Requiere revisión* o *Cambios pendientes* van primero, en *Pide atención*). Al elegir uno se ve lo que cambiaría una sincronización, objeto por objeto con sus diferencias; sus ganchos de Helm y sus ejecuciones recientes; y los botones para **Sincronizar**, **Suspender**, **Editar la definición**, **Dejar de administrar** o **Desinstalar**.
- **Agregar desde el catálogo**: Longhorn, Hajimari, Uptime Kuma, CloudNativePG, *cualquier paquete de Helm* o *manifiestos desde una carpeta de git*; al elegir uno se abre su formulario corto, con una caja de YAML para sobrescribir cualquier valor del paquete. Instalar confirma un archivo en el repositorio de gitops.
- **Integrados**: Renovate, con su programación, sus repositorios, su configuración y su historial de ejecuciones.

## Entorno {#environment}

Todo aquello de lo que depende rendimiento, comprobado en vivo. Su primera frase dice cómo va, y tiene seis secciones:

- **Estado**: los nodos listos, las aplicaciones en línea, la versión de la plataforma y los avisos abiertos. Abajo, una franja por cada cosa que necesita de usted, con su acción; **la calle de los nodos**, una casa para cada uno (las ventanas encendidas dicen qué tan ocupado está su procesador, el humo que trabaja mucho, y el reloj está en el que manda): presione una para ver su procesador, su memoria y lo que corrió hoy en él, y desde ahí abra su página en [Infraestructura](../environment/deploy.md#capacity). Al final, **Todas las revisiones** (clúster, red, TLS, construcción, integraciones), cada una *Correcto*, *Atención*, *Ausente* o *Error*, con sus detalles y una **solución** cuando algo está mal.
- **Actualizaciones**: la versión que corre, la más nueva, si hace falta `make deploy` y el botón para actualizar. Sin internet, [Importar versión](../environment/importar.md).
- **[Complementos](../guide/addons.md)**: lo que está instalado en el clúster y lo que puede agregar.
- **Conexiones**: el código, el DNS, los certificados, el correo, la construcción, las imágenes, los respaldos y la IA. Cada una se abre con sus revisiones y lo que se puede hacer ahí: la IP pública y **Actualizar ahora** en el DNS, **Enviar un correo de prueba** en el correo, las forjas que usted conecta.
- **Respaldos**: los ensayos de restauración de cada base de datos, y dónde se guardan las copias.
- **Ajustes** (administradores): llaves y proveedores, aislamiento y cuotas, las trampas y el espejo de OSV.

## Infraestructura {#infrastructure}

En un clúster, **Infraestructura** muestra las máquinas y lo que cargan. Arriba, cuántos nodos están listos, los pods, los pasos de CI de su organización en curso y los nodos con la memoria al 85 % o más. Tiene tres secciones:

- **Nodos**: cada nodo con su procesador, su memoria, la memoria que reservan sus pods y cuántos pods tiene; lo que anda mal se dice con palabras. Escoja cuáles ver (los que corren ejecuciones, los que tienen avisos, los [«a ratos»](../environment/deploy.md#nodes-a-ratos)) y en qué orden; **Volver a revisar** le pregunta al clúster ahora. Abajo, [el agente de la infraestructura](../environment/deploy.md#the-infrastructure-agent).
- **Capacidad**: las ejecuciones de su organización en curso contra cuántas caben a la vez, cada paso con un enlace a su ejecución; cómo están el almacenamiento y los respaldos; y [qué nodos corren ejecuciones, con los límites](../environment/deploy.md#capacity).
- **Red y servicios**: lo que la plataforma usa dentro de su red y afuera, y si las construcciones están aisladas; para los administradores, [lo que sale de aquí](../environment/deploy.md#what-leaves-here) con su prueba, y [sus servidores propios](../guide/servidores.md).

Presione un nodo para ver su página: su tamaño, su uso, si corre ejecuciones, lo que reserva, lo que corrió en él los últimos 7 días comparado con los otros, y lo que vio ahí el agente de la infraestructura. Un nodo «a ratos» tiene ahí sus interruptores.

En una sola computadora no hay esta página.

## Configuración inicial {#setup}

La primerísima visita, antes de que exista una aplicación de GitHub, muestra la configuración en un clic: rendimiento le envía a GitHub el *manifiesto* de una aplicación, GitHub crea la aplicación y regresa con sus credenciales, que se guardan en un secreto de Kubernetes. Vea [Cómo se despliega la plataforma](../environment/deploy.md#the-github-app).
