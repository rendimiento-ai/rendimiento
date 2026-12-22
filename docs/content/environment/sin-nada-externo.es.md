# Sin nada externo {#nothing-external}

«Autoalojado» que depende en silencio de servicios de fuera no lo es. Con `NADA_EXTERNO=1`, rendimiento arranca sin nada de fuera de su clúster y su red, se niega a usarlo y dice qué y qué cambiar. Es la decisión 269 de la Ruta, hecha en el encargo 111; [Lo que sale de aquí](deploy.md#what-leaves-here), en la página Infraestructura, lista lo mismo.

## Encenderlo {#turning-it-on}

Ponga `NADA_EXTERNO=1` (también `true`, `on`, `yes`, `si`) en los ajustes de la plataforma: el ConfigMap `rendimiento` en un clúster, o el entorno con que arranca rendimiento [en una computadora](../reference/config.md#on-one-computer). Luego vuelva a arrancarla.

Al arrancar, la plataforma revisa cada ajuste que apunta a algún lado. Una dirección está **dentro** cuando es una dirección privada, de loopback, de enlace local o compartida (100.64.0.0/10, la de Tailscale), un nombre sin punto o que termina en `.svc`, `.cluster.local`, `.local`, `.lan`, `.internal`, `.home.arpa` o `.localhost`, o un nombre cuyas direcciones son todas privadas. Lo demás está **fuera**, y en este modo:

- no se configura o no se usa, y la plataforma sigue sin ello: no se cae;
- su registro lo dice una vez, como `NADA_EXTERNO=1: rendimiento no usa api.resend.com, que está fuera; apunte RESEND_API_KEY a una dirección local`;
- Lo que sale de aquí muestra su fila como **Rechazado**, con el ajuste que hay que cambiar y un enlace a esta página. Las filas rechazadas no cuentan como externas: si nada más sale, la tarjeta dice *Nada externo*.

## Cada cosa, y su opción local {#each-thing}

| Qué | Fuera de forma predeterminada | Qué hace `NADA_EXTERNO=1` | Opción local |
|---|---|---|---|
| Forja (repos, avisos web, solicitudes de cambios) | GitHub (`GITHUB_API_URL`), GitLab.com, Bitbucket Cloud | no carga la aplicación de GitHub ni deja configurar una; un GitLab, Bitbucket o Forgejo de fuera no se puede conectar, y uno ya conectado no se usa (sí se puede quitar) | un [GitLab propio](../guide/gitlab.md), o un [Forgejo o Gitea propio](../guide/forgejo.md) |
| Inicio de sesión | el OAuth de la forja | lo mismo: solo una forja, un proveedor o un directorio de dentro deja entrar a las personas; uno de fuera no muestra botón | un GitLab o Forgejo propio, o su propio [proveedor de OpenID Connect o directorio LDAP](../guide/sso.md) |
| IA | Anthropic, o la llave propia de una organización | no se usan la llave de la plataforma ni las de las organizaciones; todo va al modelo local, y un modelo local de fuera se rechaza | `AI_LOCAL_URL`, un modelo en su clúster ([IA](../guide/ai.md)) |
| Correo | Resend (`RESEND_API_KEY`) | no se manda correo | un servidor SMTP propio todavía no está hecho |
| DNS y certificados | Cloudflare (`CLOUDFLARE_API_TOKEN`); Let's Encrypt por DNS | no se tocan los registros DNS: los hace usted a mano | un DNS local, y `CLUSTER_ISSUER` con una CA interna de cert-manager (la plataforma no revisa el emisor) |
| Señales de vida | prendidas, a rendimiento.ai (`SENALES_URL`) | apagadas, salvo que `SENALES_URL` esté dentro | — |
| Versiones nuevas | la API de GitHub (`GITHUB_API_URL`) | apagada, salvo que `GITHUB_API_URL` sea un espejo de dentro; en una computadora, actualizarse sola queda apagado salvo que `RELEASES_URL` también esté dentro | un espejo de dentro |
| Actualizar la plataforma | las imágenes de sus propias construcciones, o ghcr.io | solo desde un paquete firmado que se importa en la página Entorno: [Actualizar sin internet](importar.md) | el paquete de la versión, subido o dejado en `IMPORTAR_DIR` |
| Las fuentes de la web | — | nada que hacer: la web sirve sus propias fuentes, desde su imagen, siempre | — |
| Archivo de registros | S3 (`LOG_ARCHIVE_ENDPOINT`) | apagado cuando la dirección está fuera | Garage en el clúster |
| Respaldos de los volúmenes | el destino de respaldos de Longhorn (su URL, y la dirección en su Secret de credenciales) | la plataforma no cambia Longhorn: **A dónde van los respaldos**, en la página Entorno, sale en error mientras un destino esté fuera | Garage en el clúster, o un NAS de su red ([A dónde van los respaldos](../guide/reliability.md#where-the-backups-go)) |
| Telemetría y visitas | `TELEMETRY_ENDPOINT`, `UMAMI_URL`, `UMAMI_PUBLIC_URL` | cada uno se apaga cuando está fuera | un colector de OpenTelemetry y Umami en el clúster |
| Avisos de seguridad (OSV) | `OSV_URL` | contesta el [espejo de OSV en casa](espejo-osv.md), con los volcados que usted sube; de un ecosistema sin volcado se dice que no se revisó | el espejo en casa, o un espejo propio dentro |
| Llaves de la página Entorno | Cloudflare, Resend, Anthropic, S3, Umami | **Cambiar su llave** no prueba ni guarda la llave de un servicio de fuera | — |

## Comprobarlo de verdad {#checking-it}

El modo se fía de los ajustes; una NetworkPolicy no. [`deploy/nada-externo`](https://github.com/rendimiento-ai/rendimiento/tree/main/deploy/nada-externo) son los manifiestos de la plataforma con `NADA_EXTERNO=1` y una política que deja al espacio de la plataforma llegar solo al DNS y a direcciones privadas (el clúster, la API de Kubernetes, BuildKit, el registro, su red), nunca a internet. Es opcional:

```sh
kubectl apply -k deploy/nada-externo
```

o úselo como base de su propia capa. Lo que el modo haya dejado pasar falla en vez de salir. Si la API de Kubernetes contesta en una dirección pública (algunas nubes), agréguele antes un `ipBlock` a la política, o la plataforma no arranca. Solo se cierra lo que sale: las personas y los avisos web siguen llegando a la plataforma.

**Probar qué sale**, en **Infraestructura → Red y servicios**, corre su pod en el espacio de las construcciones, que conserva su propia política: dice a qué llegan las construcciones, no la plataforma.

## Lo que todavía no cubre {#not-covered}

- **Las construcciones** alcanzan por sí mismas las imágenes base y los paquetes, no a través de la plataforma: [Espejos para las construcciones](espejos.md) los guarda en casa (encargo 114).
- **Este libro** carga sus fuentes de Google: léalo desde su propia copia si eso importa.
