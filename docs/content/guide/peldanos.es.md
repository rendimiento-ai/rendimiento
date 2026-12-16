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
- Sin `mode:`, como antes: corre, salvo que ya haya pasado con estos mismos archivos.

Las tareas previas y posteriores al despliegue corren con la versión, en la rama principal: no llevan `from:` (salvo `main`) ni `mode:`.

## Dónde se ve {#where-to-see-it}

- **Una ejecución** muestra la escalera: los cuatro peldaños, al que llegó la rama y lo que espera a cada peldaño de arriba.
- **Ajustes → Peldaños** lista cada paso con su modo y el peldaño desde el que corre, según el `rendimiento.yaml` de la rama principal. Se cambia en `rendimiento.yaml`.
