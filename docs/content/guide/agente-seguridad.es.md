# El agente de seguridad {#security-agent}

La [revisión de seguridad](seguridad.md) lee cada ejecución; el agente de seguridad mira al revés. Cada pocas horas lee los avisos de vulnerabilidades ([OSV](https://osv.dev), o el [espejo](../environment/espejo-osv.md) cuando lo hay) y cruza cada uno nuevo con lo que corre cada aplicación. Cuando uno afecta varias aplicaciones, una persona las ve todas a la vez, con el costo total de arreglarlas, y un botón manda un agente a arreglar cada una en su propia rama. Desplegar sigue siendo de una persona: **Desplegar a todas ya** integra y despliega cada aplicación cuya rama pasó, y ningún agente puede presionarlo.

## Lo que cruza {#what-it-crosses}

Cada vez que corre la rama principal de una aplicación, la revisión guarda lo que la aplicación corre, leído de los mismos archivos:

- **Dependencias:** cada versión de sus archivos de versiones fijas y manifiestos (`package-lock.json`, `requirements*.txt`, `poetry.lock`, `go.mod`, `Cargo.lock`…).
- **Imagen base y entorno de ejecución:** cada `FROM` del Dockerfile y cada imagen de `rendimiento.yaml` (`eclipse-temurin:10-jre` es Java 10, `postgres:12-alpine` es PostgreSQL 12), y la versión que nombra el repositorio (`go.mod`, `.python-version`, `.nvmrc`, un `engines.node` exacto).

El agente le pregunta a OSV por las dependencias en un solo lote, agrupa lo que regresa por aviso y paquete, y marca cada aplicación que corre una versión afectada. Un aviso que ya ninguna aplicación corre (se integró el arreglo y la rama principal volvió a correr) se cierra solo.

## Los agentes pueden sugerir uno {#suggesting}

Cualquier agente con un cargo puede sugerir una actualización con la herramienta MCP `seguridad_sugerir`: qué paquete (o entorno de ejecución, con el ecosistema `runtime`: `java`, `python`, `node`…), qué versiones están afectadas (`10` es 10 y sus parches; `<2.17.1`, `>=1.4,<1.4.9`), a qué actualizar, en qué aplicaciones, por qué y con qué urgencia. Es una sugerencia, no una orden: la plataforma la cruza con lo que corre cada aplicación, así que solo se marcan las que de verdad corren Java 10, nombre lo que nombre la sugerencia. Cada aplicación que el agente nombre necesita su permiso para ver la plataforma; si no nombra ninguna, se marcan todas las que lo corren, y el agente solo sabe cuántas.

## Una sola opción {#the-option}

Un aviso que afecta aplicaciones se ve en el día a día con una sola opción, en la tarjeta **Espera su revisión** del inicio y en la campana:

> Mandar un agente a arreglar las 2 apps afectadas, costo total ~$0.42

El costo es el precio del estimador por cada arreglo (un entorno de ejecución es un cambio más difícil que un paquete) por las aplicaciones. La [página de seguridad](#the-page) muestra las aplicaciones del aviso, sus versiones y sus archivos.

## La seguridad va primero {#first}

**Mandar un agente** abre un encargo por aplicación afectada, cada uno en su propia rama, con el aviso, la versión que corre la aplicación, el archivo donde está y a qué actualizar. Estos encargos van primero en la fila del agente de código, antes que todo lo que espera, y se saltan las esperas de [Poner una aplicación al día](al-dia.md) (sus horarios y su capacidad); donde Al día está puesto para dejar el trabajo en su propia computadora, van a ella igual.

**Una retención no esconde una vulnerabilidad.** Cuando una aplicación [retiene el paquete](renovate.md#holding-back), la aplicación sigue marcada, la página dice qué retención lo detiene, y el encargo le pide al agente actualizar más allá de la retención y decirlo en su entrega.

## Lo que muestra cada aplicación {#states}

Cada aplicación afectada muestra cómo va su arreglo:

| Estado | Qué quiere decir |
| --- | --- |
| afectada | todavía no se manda nada |
| un agente la está arreglando | su encargo está abierto |
| lista para desplegar | el agente entregó y la ejecución de su rama pasó |
| desplegando | una persona presionó **Desplegar a todas ya**: su versión va saliendo |
| desplegada | su versión pasó su verificación |
| falló → con otro agente | su rama falló, el agente la devolvió, o su versión no pasó su verificación: la tomó otro agente, con lo que intentó el primero y por qué falló |
| falló: la revisa una persona | tres agentes lo intentaron y ninguno pasó; un aviso lo dice |

## Desplegar a todas ya {#deploy-all}

Cuando hay aplicaciones listas, la página de seguridad ofrece **Desplegar a todas ya**: integra todas las ramas listas a la vez, cada una con la misma integración que hace rendimiento al [integrar sola](builds.md#merging-by-itself) (la aplicación debe tenerla encendida), y la versión de cada aplicación sale y se verifica como siempre. El botón es de la sesión de una persona; ninguna herramienta MCP lo hace, y la llave de un agente recibe `401`. Para mandar agentes y desplegar hace falta una persona que pueda integrar en todas las aplicaciones afectadas.

Una aplicación cuya versión no pasa su verificación pasa sola a otro agente, como arriba, con la ejecución que falló como punto de partida.

## La página {#the-page}

**Seguridad** (`/seguridad`, en La Plaza) lista qué actualizar, lo más grave primero: un renglón por paquete, porque veinte avisos de un mismo paquete suelen ser una sola actualización. El renglón dice la versión que los arregla todos, en qué aplicaciones y cuántos son; se puede dejar solo una gravedad o una aplicación. Al abrirlo, un botón manda a un solo agente a hacer esa actualización, por el aviso cuya versión cubre a los demás; el resto se cierra solo cuando la rama principal corre con ella. Debajo está cada aviso, con su gravedad, el paquete y las versiones afectadas, su identificador y sus alias, la versión que lo arregla, sus aplicaciones con sus estados, y los botones. Un administrador puede descartar un aviso diciendo por qué no aplica (**No aplica**); la razón se guarda con quién y cuándo. **Mostrar las de los últimos 30 días** agrega las cerradas.
