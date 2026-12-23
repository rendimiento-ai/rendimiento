# Peldaños: cada paso corre desde un peldaño de la rama

Un cambio sube cuatro peldaños camino a producción. Cada prueba, construcción y tarea dice desde qué peldaño corre, y corre en ese peldaño y en todos los de arriba. Las revisiones baratas corren en cada envío; las lentas o costosas esperan a que el cambio las amerite.

| Peldaño | `from:` | La rama está aquí cuando… |
|---|---|---|
| 1 · Cada envío | `push` | se envía (todavía sin solicitud de incorporación, o con una en borrador o cerrada). |
| 2 · En revisión | `review` | tiene una solicitud de incorporación abierta que no es borrador. |
| 3 · Lista para integrar | `ready` | su solicitud de incorporación está aprobada para el commit que corre, o está en la fila de integración (`gh-readonly-queue/…`), o la ejecución se lanzó a mano. |
| 4 · Principal | `main` | el cambio llegó a la rama principal: la ejecución que despliega. |

Sin `from:` un paso se comporta como siempre: las pruebas y las construcciones corren desde `push`; una tarea con `when: always` corre desde `push` y una con `when: deploy` (el valor predeterminado) desde `main`.

```yaml
services:
  - name: web
    path: web
    test:
      image: node:22
      command: npm test
      from: review        # pruebas unitarias cuando alguien la vaya a revisar
      mode: changes
tasks:
  - name: lint
    image: golangci/golangci-lint:v2.1
    command: golangci-lint run
    from: push            # en cada envío
  - name: e2e
    image: mcr.microsoft.com/playwright:v1.52.0
    command: npx playwright test
    after: [web]
    from: ready           # solo cuando aprueben la solicitud de incorporación
    mode: always
```

## Esperar y subir {#waiting-and-climbing}

Un paso más arriba que el peldaño de la rama **espera**: se muestra en espera, con el peldaño al que espera, y no hace fallar la ejecución. La ejecución termina como aprobada para su peldaño; en GitHub su revisión dice *action required* y lista lo que espera.

Cuando la rama sube (se abre una solicitud de incorporación o deja de ser borrador, alguien la aprueba), la misma ejecución sigue con el mismo commit y corre solo lo que esperaba el nuevo peldaño; lo que pasó se queda como pasó. Las aprobaciones llegan a rendimiento al momento cuando la aplicación de GitHub recibe los eventos *Pull request review*; si no, la subida se ve en el siguiente envío.

Los pasos conservan su orden: un paso que corre después de otro (`after:`, o una prueba antes de su construcción) nunca corre desde un peldaño más bajo que el del paso al que espera.

La imagen se vuelve a construir en la rama principal, aunque una rama ya haya construido los mismos archivos: cada imagen lleva el commit del que se construyó (`GIT_SHA`) y su procedencia firmada nombra ese commit. Las pruebas y tareas que ya pasaron con esos mismos archivos no se vuelven a correr ([probado una vez](builds.md#only-what-changed-is-rebuilt)), salvo que digan `mode: always`.

Una copia de la rama (`previews:`) también espera mientras espera una construcción que necesita.

## Modo {#mode}

`mode:` dice qué hace un paso una vez que la rama llega a su peldaño:

- `always`: corre en cada ejecución de su peldaño y de los de arriba, aunque ya haya pasado con estos mismos archivos. Para revisiones que miran fuera del repositorio, como una prueba de punta a punta contra otros servicios.
- `changes`: corre solo cuando el envío cambia la carpeta del paso (`path` y `watch:`); si no, se omite.
- `manual`: a pedido. Nunca corre solo: espera en cada ejecución hasta que alguien lo pide ([A pedido](#on-request)).
- Sin `mode:`, como antes: corre, salvo que ya haya pasado con estos mismos archivos.

Las tareas previas y posteriores al despliegue corren con la versión, en la rama principal: no llevan `from:` (salvo `main`) ni `mode:`.

## A pedido {#on-request}

Un paso con `mode: manual` es para lo que corre a veces, no en cada envío: una prueba de carga, una batería lenta, una revisión que cuesta dinero. Espera en cada ejecución de una rama, como *a pedido*, y la ejecución pasa igual: su revisión queda en verde. Un paso que corre después de él (`after:`) también es a pedido. En la rama principal nunca corre, así que necesita un peldaño por debajo de `main`: una tarea con `mode: manual` y sin `from:` se pide desde el primer envío.

```yaml
tasks:
  - name: carga
    image: grafana/k6:0.57.0
    path: carga
    command: k6 run carga.js
    mode: manual
```

Cualquier paso que espera, a pedido o por un peldaño más alto, se puede correr ahora en la ejecución de una rama que pasó. La ejecución vuelve a la cola en el mismo commit y corre ese paso (y los pasos que espera y necesita); lo que pasó sigue pasado. Hay tres maneras de pedirlo:

- **Correr ahora**, junto al paso en la página de la ejecución, para los colaboradores y administradores de la aplicación. **Lista para integrar**, junto a ellos, sube la rama al peldaño 3 sin aprobación: corre todo lo que la esperaba.
- **En la solicitud de incorporación**, un comentario con una línea que empieza con `/rendimiento`:
    - `/rendimiento corre <paso>` (o `run`) corre uno o más pasos, por ejemplo `/rendimiento corre carga:task`. Solo pueden las personas del repositorio (dueño, miembros y colaboradores); los bots y las bifurcaciones se ignoran.
    - `/rendimiento lista` (o `ready`) sube la rama a «Lista para integrar», solo para quienes pueden integrar en el repositorio (escritura o administración).

    rendimiento contesta en la solicitud qué hizo, o por qué no. Actúa sobre la última ejecución de la rama, y solo si es del último commit de la solicitud. GitHub manda estos comentarios cuando la GitHub App recibe los eventos *Issue comment*: una App nueva los tiene; en una instalada antes, marque *Issue comment* en sus permisos y eventos.
- **Un agente**, con la herramienta `paso_pedir` de la Ruta. Necesita un cargo abierto y el permiso de la persona, porque corre código (una acción con efecto). Subir a «Lista para integrar» (`lista: true`) es un permiso aparte: un agente con permiso para correr un paso no puede subir la rama.

Una ejecución con un paso pedido dice quién lo pidió, y un reintento lo vuelve a correr.

## Dónde se ve {#where-to-see-it}

- **Una ejecución** muestra la escalera: los cuatro peldaños, al que llegó la rama, lo que espera a cada peldaño de arriba y lo que corre a pedido, con **Correr ahora** junto a cada paso. Solo sale cuando un paso espera un peldaño más arriba que «Cada envío» o corre a pedido; si todos corren en cada envío, no hay nada que subir y no se muestra.
- **Configuración → Peldaños** lista cada paso con su modo y el peldaño desde el que corre, según el `rendimiento.yaml` de la rama principal, o según se puso ahí con **Aplicar** ([Sugerencias](#suggestions)), que manda hasta que alguien presiona **Quitar**. Debajo están las sugerencias, el olfato y el simulador.
- **Una ejecución que terminó** dice cuánto tiempo de máquina tomó contra correr todos los pasos: un paso que no corrió (esperó, era a pedido, se omitió o reusó su imagen) cuenta con su mediana.

## Sugerencias {#suggestions}

rendimiento lee el historial de cada paso de los últimos 14 días: cuánto tarda (la mediana de las corridas que pasaron), cuántas veces falló en ramas y cuántas veces envían las ramas. De ahí sugiere un peldaño:

- **Subir a «Lista para integrar»** un paso lento que casi nunca falla, en una aplicación cuyas ramas envían varias veces: tardó al menos 5 minutos, falló a lo más 1 de cada 20 veces en al menos 10 corridas, y las ramas envían más de 1.5 veces en promedio. El ahorro es el tiempo de máquina de todos los envíos menos el último de cada rama: `(corridas − ramas) × mediana`. Por ejemplo, unas pruebas que tardan 13.8 minutos y fallaron 9 veces en 213 envíos de 110 ramas ahorran unas 24 horas cada 14 días.
- **Bajar a «Cada envío»** un paso de «Lista para integrar» que falla al menos 1 de cada 5 veces: una falla encontrada tan tarde cuesta una vuelta. Dice cuánto costaría.

Las construcciones no se sugieren, porque la vista previa de una rama necesita sus imágenes. **Aplicar** (colaboradores y administradores) pone el peldaño de ese paso en la Configuración de la aplicación, por encima de `rendimiento.yaml`, y la siguiente ejecución lo usa. Para que se quede, escríbalo en `rendimiento.yaml` y quite el ajuste.

## Olfato {#olfato}

El olfato aprende qué carpetas cambió una rama antes de que fallara cada paso. De cada ejecución de una rama, rendimiento guarda los archivos que cambió contra la rama principal (de las ejecuciones de antes, los lee de la forja, unas cuantas a la vez, primero las que fallaron). Una carpeta (hasta tres niveles, como `web/src/i18n/`) cuenta para un paso cuando:

- las ramas que la cambiaron hicieron fallar el paso al menos dos veces, en al menos 1 de cada 4 de sus corridas, y el doble de lo que falla el paso en general;
- no todas las corridas la cambiaron (una carpeta que siempre está no distingue nada).

Cuando una carpeta más honda explica las mismas fallas, solo se queda la más honda, y cada paso guarda a lo más cinco.

En una rama que cambia una de esas carpetas, un paso que espera «En revisión» o «Lista para integrar» corre desde el primer envío, con los pasos que necesita. La ejecución dice por qué: «interfaz-es:task corre desde el primer envío en esta rama, no desde «Lista para integrar»: las ramas que cambiaron web/src/i18n/ (8 de 11 fallaron) lo rompieron antes». Los pasos a pedido y los de «Principal» se quedan como están.

El olfato está encendido en todas las aplicaciones; se apaga en **Configuración → Peldaños → Olfato**. Tarda hasta 10 minutos en aprender de las ejecuciones más nuevas.

## Simulador {#simulator}

En **Configuración → Peldaños → Simulador**, escriba las carpetas que cambiaría una rama (separadas por comas o espacios) y elija un peldaño. Muestra, con los ajustes y el olfato de la aplicación, qué correría, qué esperaría, qué se omitiría porque su carpeta no cambió, qué corre a pedido o reúsa su imagen en la rama principal, y los minutos, con las medianas del historial. Un paso sin historial todavía no tiene minutos.
