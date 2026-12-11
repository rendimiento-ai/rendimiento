# Procedencia firmada y admisión {#signed-provenance-and-admission}

Cualquiera con el kubeconfig podía correr cualquier imagen en el espacio de nombres de una aplicación. Desde el encargo 117 (decisión 268, fase 2) la plataforma firma lo que construye y libera, y el clúster le pregunta antes de que arranque cada pod en el espacio de una aplicación: una imagen que no construyó ni liberó recibe un aviso, o se rechaza.

## Qué se firma {#what-is-signed}

Cada imagen que construye una ejecución se firma en cuanto la ejecución pasa, en una rama o en la rama principal. Cuando sale una versión, sus imágenes se firman otra vez. Cada firma lleva la procedencia de la imagen:

| Campo | Qué dice |
|---|---|
| `app`, `commit`, `branch`, `run` | dónde se construyó |
| `encargos` | el encargo detrás de la rama (su número en el nombre de la rama, `feature/encargo-117-…`, o el encargo cuya ejecución está en ella) y el agente que lo tenía |
| `release` | la versión que la llevó (solo en las firmas de versión) |
| `policies`, `approvedBy`, `outsidePolicies` | qué dejó salir la versión: las [políticas](../guide/builds.md#policies) que decidieron sus integraciones y quién dio su sí, o que salió por otro camino |

Las firmas son las de [cosign](https://docs.sigstore.dev/cosign/), guardadas junto a la imagen en el registro de la plataforma (etiqueta `sha256-<digest>.sig`), hechas con la propia llave ECDSA de la plataforma: sin servicios externos y sin registro de transparencia. El primer arranque crea la llave y la guarda en el Secret `rendimiento-firma-imagenes` del espacio de la plataforma. Su mitad pública se sirve en `/api/firma/cosign.pub`:

```sh
cosign verify --key https://rendimiento.example.com/api/firma/cosign.pub \
  --insecure-ignore-tlog registry.example.lan:5000/web@sha256:…
```

`--insecure-ignore-tlog`, porque la plataforma no escribe un registro de transparencia. Un sello junto a cada versión lo dice de un vistazo: verde cuando cada imagen lleva la firma de la plataforma, naranja cuando alguna no se pudo firmar, gris cuando no tiene firma (se construyó antes de que se firmara). El mismo sello está en la página de la aplicación, junto a la versión en vivo, y en la página Bitácora para la cadena de acciones. Un clic en el sello de una versión abre su procedencia: cada versión, en la pestaña **Versiones** de la aplicación, muestra la cadena que firmó la plataforma: encargo → commit → ejecución → política → versión, y las imágenes que no pudo firmar, con el porqué. Una imagen construida antes del encargo 117 no tiene firma: su siguiente construcción la firma.

## La admisión {#the-admission}

La plataforma mantiene una `ValidatingWebhookConfiguration`, `rendimiento-imagenes`, que manda cada pod creado en el espacio de una aplicación (uno con la etiqueta `rendimiento.ai/app`, vistas previas incluidas) a sus réplicas de la API. Estas responden en el puerto 9443, detrás del puerto 443 del Service, con un certificado propio (el Secret `rendimiento-admision-tls`). Cada imagen del pod puede correr cuando:

1. es una imagen del registro de la plataforma con una firma válida de su llave; o
2. la lleva una versión de la aplicación del espacio: sus imágenes construidas, las ya hechas (`image:`), las de sus trabajos y las de sus bases de datos (`needs:`); o
3. empieza con alguno de `ADMISION_IMAGENES_CONFIABLES`, o es un agente de telemetría que la plataforma inyecta (`observe`).

Cualquier otra imagen queda anotada en la página Entorno (**Admisión de imágenes**), con su espacio y su objeto. Lo que le pasa lo dice `ADMISION_IMAGENES`:

| Valor | Qué pasa |
|---|---|
| `avisar` | corre; `kubectl` muestra un aviso y la página Entorno la lista. Empiece aquí. |
| `rechazar` | el pod no se crea: `kubectl` y los eventos del ReplicaSet dicen qué imagen y por qué |
| *(vacío)* | sin webhook: la plataforma lo quita |

Empiece con `avisar`. Cuando la página Entorno no muestre nada sin firmar durante una semana, cambie a `rechazar`.

**Cuando la plataforma está caída**, los pods entran (`failurePolicy: Ignore`): una aplicación cuyo nodo falló vuelve a arrancar en otro aunque la plataforma también esté caída. Lo mismo cuando el registro o la base de datos no responden. Un pod que entra así no queda anotado.

## El modelo de amenazas de esta parte {#threat-model}

- **Queda fuera:** quien tiene acceso al espacio de una aplicación pero no a la plataforma (un token filtrado con permiso para crear pods, un error de un operador) no puede correr ahí una imagen que la plataforma no construyó ni liberó, ya en `rechazar`.
- **No queda fuera:** quien tiene el kubeconfig, o root en un nodo, lo tiene todo: puede borrar el webhook, o leer la llave de firma de su Secret. Un pod creado mientras la plataforma está caída entra sin revisión. Los espacios que no son de aplicaciones (el de la plataforma, los de los add-ons, `kube-system`) no se revisan.
- **Una imagen liberada por etiqueta** (`postgres:16-alpine`) corre lo que esa etiqueta señale: fije por digest las imágenes ya hechas donde importe.
- **Perder la llave** solo significa firmas nuevas: borre el Secret y reinicie la plataforma; las imágenes firmadas antes se revisan contra la llave nueva y fallan, así que vuelva a `avisar` hasta que cada aplicación haya construido otra vez.

El modelo completo está en [Seguridad: modelo de amenazas](../architecture/threat-model.md#admission).
