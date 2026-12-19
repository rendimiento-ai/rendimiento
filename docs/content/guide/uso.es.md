# Uso de la interfaz

rendimiento anota cómo se usan sus propias páginas, para quitar clics donde más cuestan: qué páginas abre la gente, desde cuál, cuánto tardan en mostrar sus datos y qué botones principales se usan. Se guarda en la base de datos de rendimiento, en totales por día, y nunca dice quién. Los administradores de la plataforma lo ven en la página **Uso** (**Miembros → Uso de la interfaz**, o `/uso`), y ahí lo apagan.

Elija 7, 14 o 30 días. Sobre el pueblo de arriba vuela una monarca por cada página de **el recorrido común más largo** (hasta 8), y ninguna hasta que la gente recorra al menos tres páginas por el mismo camino. Primero viene el recorrido, con las veces que se abrió cada página. Después, las cuatro listas (páginas más abiertas, las más lentas en mostrar sus datos, los pasos más comunes y las acciones más usadas), cada renglón con una barra de su parte. En el teléfono, cada página medida tiene una tarjeta con su promedio, el porcentaje de cargas de dos segundos o más y la cantidad de mediciones. Las pestañas bajo el pueblo vuelven a **Números** o abren **Señales de vida**.

Al cambiar de periodo desaparecen las cifras anteriores. Si falla la consulta, pulse **Intentar de nuevo** para consultar el periodo elegido. **Etapas** muestra por separado los últimos 30 días, aunque arriba elija 7 o 14.

## Qué se anota {#what-is-noted}

En cada paso dentro de la interfaz, el navegador forma un renglón y envía la fila cada 15 segundos, y cuando la pestaña se oculta o se cierra:

- **La página abierta, por su tipo:** su patrón de ruta, como `/apps/:name/runs/:id` («una ejecución»), nunca su dirección. Ni el nombre de la aplicación, ni el número de la ejecución, ni una búsqueda.
- **La página de la que venía**, de la misma forma (nada en la primera página de una visita).
- **Cuánto tardó la página en mostrar sus datos:** desde que cambia la dirección hasta que la página pone sus datos en pantalla. Solo se miden las páginas que avisan cuando ya tienen sus datos: Aplicaciones, una aplicación, una ejecución, el Universo, una solicitud, Entorno y la página de Uso. Las demás solo cuentan sus visitas, en vez de un tiempo equivocado. Un tiempo de más de 60 segundos, o en una pestaña oculta, no se anota.
- **Los botones principales que se usan**, con un nombre corto y fijo: *Construir ahora*, *Reintentar una ejecución*, *Cancelar una ejecución*, *Integrar esta rama*, *Revertir*, *Descartar un problema*, *Preguntarle al agente por qué falló*, *Abrir un paso*, *Cambiar entre día y noche*, *Cambiar el idioma*, y qué sección de la página de una app se abrió (*Ejecuciones*, *Caminos*, *Visitas*…, nunca cuál app).

El servidor acepta solo los patrones de ruta de la propia interfaz y esa lista cerrada de acciones, a lo más 100 renglones a la vez, y rechaza todo lo demás. Guarda **totales por día** (UTC): cuántas veces se abrió cada página, cada paso de una página a otra y cada acción, y de los tiempos un conteo, una suma y cinco cubetas (menos de 0.5 s, 1 s, 2 s, 4 s, y 4 s o más). Los días de hace más de 90 se borran.

## Qué nunca se anota {#what-is-never-noted}

- **Quién:** ni la cuenta, ni la sesión, ni la dirección de la computadora. Un envío tampoco se escribe en la [bitácora](../architecture/security.md#the-bitacora), que lo ataría a quien lo mandó.
- Nada de lo que la gente escribe, ni lo que muestran las páginas.
- Nada de un enlace de demostración de solo lectura.
- Nada sale de la instalación: el uso no forma parte de las [señales de vida](senales.md).

## Cómo apagarlo {#turning-it-off}

Viene encendido. Un administrador de la plataforma lo apaga con el interruptor de arriba en la página **Uso**; la interfaz lo sabe al abrirse y desde entonces no envía nada. Lo que ya se contó se queda hasta que pasan sus 90 días.

## Cómo leer la página de Uso {#reading-the-use-page}

Elija los últimos 7, 14 o 30 días.

- **Páginas más abiertas:** dónde pasa la gente sus visitas.
- **Las que más tardan en mostrar sus datos:** el tiempo promedio de cada página medida; ponga el puntero sobre un renglón para ver qué parte de las visitas tardó 2 segundos o más. La tabla de abajo tiene los mismos números.
- **Los pasos más comunes:** de una página a la siguiente. Un paso que se repite mucho entre dos páginas es candidato a un atajo.
- **Las acciones más usadas:** qué botones, en qué página.
- **El camino común más largo:** una estimación. Desde la primera página más común sigue, en cada página, la siguiente más común, mientras ese paso siga siendo común. No necesariamente lo recorrieron completo las mismas personas; muestra cuántos clics cuesta una tarea frecuente.

Los números empiezan a aparecer conforme la gente usa la interfaz.

## Etapas {#stages}

Cada versión de rendimiento mismo (la aplicación que nombra `SELF_APP`) cuyos cambios tocaron la interfaz (`web/`) es una **etapa**: su número, su día, su rama y el renglón de su archivo de cambios (`cambios/<rama>.md`), que se lee una vez del repositorio y se guarda. En la página de Uso las vistas de cada día se dibujan como barras, cada día del color de la última etapa antes de él, con una banderita en el día de cada etapa; toque una banderita (o escójala en **Antes y después**) para comparar los mismos días antes y después de ella, a lo más siete, sin contar su propio día, que tiene de los dos:

- **Vistas por día.**
- **Páginas por cada ejecución abierta**: todas las vistas entre las vistas de la página de una ejecución. Menos es un camino más corto hacia las ejecuciones, y sale en verde.
- **Tiempo hasta ver datos**, en las páginas que se miden. Más corto sale en verde.
- **Sección más abierta** de la página de una app, con su parte de las secciones abiertas.

Mientras hayan pasado menos de tres días desde una etapa, lo dice: muy pocos para concluir algo. Una instalación que no se construye a sí misma (sin `SELF_APP`) no tiene etapas, y dice eso. `GET /api/uso/etapas?dias=30` (7, 14, 30 o 90; operadores) contesta lo mismo.
