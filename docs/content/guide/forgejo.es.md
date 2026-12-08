# Conectar Forgejo o Gitea {#connecting-forgejo-or-gitea}

rendimiento construye aplicaciones cuyo código vive en un **Forgejo** propio, además de GitHub, GitLab o Bitbucket. **Gitea** funciona igual: Forgejo nació de él y comparten su API, así que todo lo de esta página vale para los dos. Con un Forgejo en su clúster, su código, sus push y su inicio de sesión nunca salen de casa.

Cada Forgejo se conecta una vez, en la página de **Entorno**; después, **Nueva aplicación** ofrece sus repositorios junto a los demás, y cada aplicación dice en qué forja vive.

## Lo que hace ahí {#what-it-does-there}

Lo mismo que en GitHub, dicho con las palabras de Forgejo:

| rendimiento necesita | En GitHub | En Forgejo o Gitea |
|---|---|---|
| Conectarse | La App de GitHub (manifiesto) | Una aplicación OAuth2 de la cuenta con la que actúa rendimiento |
| Saber de cada push | Webhook firmado con HMAC | Webhook del repositorio firmado con HMAC-SHA256 (`X-Forgejo-Signature`, o `X-Gitea-Signature`) |
| Clonar | La ficha de la instalación | La ficha de OAuth2 (como el usuario `oauth2`) |
| Decir si pasó una confirmación | Check run | Commit status: pending, success, failure, error |
| «Una persona debe integrarla» | `action_required` | Estado **pending**, con una descripción que lo dice |
| Abrir e integrar cambios | Pull request | Pull request (`#7`) |
| Iniciar sesión | El OAuth de GitHub | El OAuth2 de Forgejo |

Cuando una aplicación [se integra sola](apps.md), rendimiento integra la solicitud en cuanto pasa su ejecución, y antes revisa que su punta siga siendo la confirmación probada. «Integrar esta rama», en una ejecución, hace lo mismo: abre la solicitud hacia la rama principal si no la hay, la integra y borra la rama. Las vistas previas de las ramas salen para sus solicitudes igual que para las de GitHub.

## Instalar Forgejo en el clúster {#installing-forgejo-in-the-cluster}

Si ya tiene un Forgejo o un Gitea, pase a [Crear la aplicación OAuth2](#creating-the-oauth2-application). Si no, el chart de Helm de Forgejo instala uno. Un `values.yaml` como este, con sus propias direcciones:

```yaml
gitea:
  admin:
    existingSecret: forgejo-admin   # un Secret con username y password
  config:
    server:
      DOMAIN: git.example.lan
      ROOT_URL: https://git.example.lan/
    webhook:
      # rendimiento también vive en su red: deje que Forgejo le entregue avisos.
      ALLOWED_HOST_LIST: private
ingress:
  enabled: true
  hosts:
    - host: git.example.lan
      paths:
        - path: /
          pathType: Prefix
persistence:
  enabled: true
  size: 10Gi
```

```sh
kubectl create namespace forgejo
kubectl -n forgejo create secret generic forgejo-admin \
  --from-literal=username=forgejo-admin --from-literal=password='<una contraseña larga>'
helm install forgejo -n forgejo -f values.yaml oci://codeberg.org/forgejo-contrib/forgejo
```

Para rendimiento importan tres cosas:

- **Una sola dirección para todos.** La dirección que conecta (aquí `https://git.example.lan`) es la que abre el navegador de la gente para autorizar e iniciar sesión, y la que rendimiento llama desde dentro del clúster. Tiene que resolverse en los dos lados y coincidir con `ROOT_URL`, porque Forgejo la escribe en cada enlace que devuelve. Un `http://` simple solo se acepta para una dirección de su propia red (`git.example.lan`, una IP); lo que esté en internet necesita `https://`.
- **Webhooks hacia una dirección privada.** De entrada, Forgejo se niega a entregar webhooks a una dirección de una red privada (`ALLOWED_HOST_LIST` vale `external`). Si la dirección de rendimiento se resuelve a una, póngalo en `private`, o en el nombre de host de rendimiento, como arriba. Si no, los push nunca llegan a rendimiento, y las entregas del webhook en Forgejo dicen por qué.
- **Un certificado en el que rendimiento confíe.** Con su propia autoridad certificadora, los pods de rendimiento también la necesitan, como con cualquier otro servicio suyo con `https`.

## Crear la aplicación OAuth2 {#creating-the-oauth2-application}

1. Entre a Forgejo con la cuenta con la que va a actuar rendimiento. Esa cuenta tiene que **administrar** los repositorios que quiere construir (agrega sus webhooks): su propia cuenta, o una hecha para rendimiento y agregada a sus organizaciones.
2. Abra **Configuración → Aplicaciones** y, en **Administrar aplicaciones OAuth2**, póngale de nombre `rendimiento`.
3. **URI de redirección**: la dirección de rendimiento seguida de `/api/forjas/forgejo/callback`, por ejemplo `https://rendimiento.example.com/api/forjas/forgejo/callback`. La página de Entorno muestra la suya.
4. Deje marcado **Cliente confidencial**, créela y tenga a la mano su **ID de cliente** y su **secreto de cliente**.

Quien administra el Forgejo puede hacer la misma aplicación para todo el sitio, en **Administración del sitio → Integraciones → Aplicaciones**; funciona igual.

## Conectarlo {#connecting-it}

En **Entorno → Dónde vive su código**, la tarjeta de Forgejo pide:

- **Dirección**: la de su Forgejo, como `https://git.example.lan`.
- El **ID de cliente** y el **secreto de cliente** de la aplicación de arriba.

**Conectar Forgejo** lo lleva a Forgejo para autorizarla. Desde entonces rendimiento actúa ahí como la cuenta que la autorizó: lista los repositorios que esa cuenta administra y guarda sus fichas, renovándolas cuando Forgejo las vence, cada hora (Forgejo cambia la ficha de renovación en cada uso; renueva un proceso a la vez). **Autorizar de nuevo**, en la tarjeta, lo hace otra vez, como otra persona o después de que se revocó la ficha.

También puede empezar con Forgejo: en la instalación, el paso 2 ofrece **Forgejo** junto a GitHub, GitLab y Bitbucket, con los mismos tres campos.

El secreto de cliente, el secreto de los webhooks y las fichas se guardan con los demás secretos de la plataforma (un Secret de Kubernetes llamado `rendimiento-forgejo-<id>`, o sellados en la base de datos en una computadora), nunca en una tabla a la vista y nunca se vuelven a mostrar. La base de datos solo guarda la dirección, el ID de cliente y quién la autorizó.

## Lo que rendimiento crea {#what-rendimiento-creates}

Al crear una aplicación desde un repositorio de Forgejo, rendimiento:

- agrega el **webhook** del repositorio (de tipo Gitea) hacia `https://rendimiento.example.com/api/webhooks/forgejo`, para los eventos de push, de rama borrada y de pull request, firmado con el secreto de la conexión (uno por repositorio: crearlo de nuevo lo actualiza);
- abre la **solicitud de incorporación** que agrega `rendimiento.yaml`, como en GitHub (o construye de inmediato si el repositorio ya lo tiene);
- escribe un **commit status** llamado `rendimiento: <aplicación>` en cada confirmación que corre, con el enlace a la ejecución.

El repositorio de una aplicación de Forgejo se escribe con la dirección de su Forgejo al frente, `git.example.lan/dueño/repositorio`, para que dos forjas nunca mezclen sus repositorios.

## Iniciar sesión con Forgejo {#signing-in-with-forgejo}

Con un Forgejo conectado, la página de bienvenida ofrece **Iniciar sesión con Forgejo** junto a las demás. Quién entra:

- Si la cuenta de Forgejo está **ligada** a una persona, entra esa persona, con sus funciones y su Ruta. Cada quien liga su propia cuenta desde **Sus cuentas**, en el menú de la cuenta: entra como siempre, presiona **Ligar mi cuenta de…** y la autoriza en Forgejo.
- Una cuenta que no está ligada a nadie entra como `usuario@host` (por ejemplo `ana@git.example.lan`), y solo si un administrador agregó ese nombre en [Miembros](members.md).

## Renovate, arreglos y el agente de código {#renovate-fixes-and-the-coding-agent}

Esto también funciona en las aplicaciones de Forgejo, por medio de la conexión:

- **[Renovate](renovate.md)** corre para ellas con la plataforma `gitea` de Renovate, la dirección de la conexión y su ficha de OAuth2 (renovada antes si no alcanzaría para la corrida), y abre solicitudes como la cuenta que autorizó la conexión.
- Los **[arreglos declarados](fixes.md)** confirman en la rama por la API de Forgejo, y **el agente de código** trabaja en una rama del repositorio y entrega un enlace para abrir su solicitud.
- El diagnosticador lista los **archivos cambiados** desde la última ejecución buena (el compare de Forgejo).

## Todavía no {#not-yet}

- **Unir un conflicto** se hace como en GitLab: la API de Forgejo escribe confirmaciones con un solo padre, así que rendimiento confirma la resolución en los dos lados e integra una solicitud entre ellos. Se rechaza un cambio de modo de un archivo, un enlace simbólico o un archivo demasiado grande para leerlo (esos los une una persona), y también un repositorio cuya configuración no permite confirmaciones de integración.
- Los archivos que rendimiento confirma por la API no son ejecutables: un script que deba serlo necesita que una persona le ponga el modo.
- Una conexión de Forgejo la usa la organización de la plataforma.

Para GitLab, vea [Conectar GitLab](gitlab.md); para Bitbucket, [Conectar Bitbucket](bitbucket.md).
