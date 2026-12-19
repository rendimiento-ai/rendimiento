# Entrar sin forja (OpenID Connect y LDAP) {#signing-in-without-a-forja-openid-connect-and-ldap}

Quien no tiene cuenta en una forja inicia sesión con el **proveedor de OpenID Connect** de su organización (Keycloak, Authentik, Zitadel, Authelia, Dex) o con su **directorio LDAP** (OpenLDAP, Active Directory, FreeIPA, lldap). Sus **grupos** ahí le dan su función aquí, así que quien entra al grupo correcto puede pasar sin que nadie lo agregue a mano. Con un proveedor o un directorio dentro de su red, iniciar sesión nunca sale de casa, ni siquiera en el modo [Sin nada externo](../environment/sin-nada-externo.md).

Es el mismo rendimiento: la misma sesión, las mismas [funciones](members.md) y el mismo nombre en todo lugar donde hoy aparece un usuario de GitHub: quién aprobó una solicitud a producción, quién escribió en la [Ruta](ruta.md), quién lanzó una ejecución.

## Quién las conecta {#who-connects-them}

Los **administradores de la plataforma** conectan un proveedor o un directorio, lo cambian y lo quitan, en **Miembros**, bajo **Iniciar sesión sin forja**. Cada conexión pertenece a la organización en la que se hizo. Los administradores de esa organización ven sus conexiones y pueden **Probarlas**, pero no cambiarlas: una conexión decide quién entra, así que se queda con quien administra la plataforma.

Cada conexión tiene:

| Campo | Qué es |
|---|---|
| **Nombre** | Lo que dice el botón de inicio de sesión: *Iniciar sesión con Keycloak de casa*. |
| **Dominio** | Quien no está ligado a nadie entra como `nombre@dominio` (`ana@sso.example.lan`). Debe ser un dominio propio, no el de una forja (`github.com`, `bitbucket.org` o el host de un GitLab o un Forgejo), y dos conexiones no comparten uno. |
| **Secreto** | El secreto del cliente de OIDC, o la contraseña de la cuenta de servicio de LDAP. Se escribe una vez y **nunca se vuelve a mostrar**: se guarda en un Secret del espacio de la plataforma (`rendimiento-sso-<id>`), o en la Caja cuando la plataforma guarda ahí sus secretos. Déjelo vacío al cambiar una conexión para conservar el que tiene. |
| **Grupos y funciones** | Cada grupo del proveedor o del directorio y la función que da: invitado, colaborador o administrador. |

## Grupos y funciones {#groups-and-roles}

En cada inicio de sesión rendimiento lee los grupos de la persona y le da la **función más alta** de los grupos en los que está. Si sale de todos, pierde la función en su siguiente inicio de sesión. Una función que un administrador dio a mano en **Miembros** (una invitación) nunca se toca: la conexión solo cambia las funciones que ella dio.

Quien no está en ninguno de los grupos de la conexión y no fue invitado no recibe sesión: ve la página que le dice que se lo pida a quien administra la instalación.

## Nombres {#names}

La primera vez que alguien inicia sesión, su nombre es `usuario@dominio`. El usuario viene del proveedor (`preferred_username`, o la parte del correo antes de la `@`) o del directorio (`uid`, o el atributo que usted indique). Desde entonces ese nombre queda **atado a esa cuenta** (el `sub` del proveedor, o el DN de la persona en el directorio): otra cuenta que más tarde diga el mismo usuario no puede tomarlo, y recibe un `409`. Si un usuario se le vuelve a dar a otra persona, un administrador lo resuelve en **Miembros**.

Quien ya entra con GitHub (o con un GitLab, Bitbucket o Forgejo) liga su cuenta del proveedor o del directorio en **Sus cuentas**, y entrar con cualquiera de las dos es entrar como esa persona: las mismas funciones y la misma Ruta.

## OpenID Connect (Keycloak, Authentik) {#openid-connect}

rendimiento usa el flujo de código de autorización con PKCE (S256), un nonce y una cookie de estado. Comprueba la firma del token de identidad con las llaves que publica el proveedor (RSA, RSA-PSS, ECDSA o Ed25519; nunca `none` ni un `HS256` de secreto compartido), su emisor, audiencia y vencimiento, y vuelve a leer las llaves del proveedor cuando las cambia.

En el proveedor, registre un **cliente confidencial** con:

- **Dirección de regreso (redirect URI):** la dirección de su rendimiento y `/api/auth/oidc/callback`, por ejemplo `https://rendimiento.example.lan/api/auth/oidc/callback`. Miembros la muestra, lista para copiar.
- **Grupos en el token:** un claim llamado `groups` (u otro, indicado en la conexión) con los grupos de la persona por nombre.

En rendimiento: el **emisor** (issuer) tal como el proveedor lo escribe en sus tokens, el **ID del cliente** y el **secreto del cliente**.

| Proveedor | Emisor | Grupos |
|---|---|---|
| Keycloak | `https://sso.example.lan/realms/casa` | un mapper *Group Membership* en el cliente, claim `groups`, *Full group path* apagado |
| Authentik | `https://auth.example.lan/application/o/rendimiento/` | el scope `profile` ya manda `groups` |
| Zitadel, Authelia, Dex | su dirección | agregue el scope `groups` en **Otros scopes** |

Un emisor en internet debe ser `https`. Un emisor `http` solo se acepta en su propia red (un nombre que termina en `.lan`, `.local`, `.internal`, `.home.arpa` o `.svc`, un nombre sin punto, o una IP privada).

## LDAP {#ldap}

rendimiento entra al directorio con una **cuenta de servicio**, encuentra a la persona con un filtro, comprueba su contraseña entrando como ella y luego lee sus grupos. La contraseña va al directorio una vez y **nunca se guarda**, ni se escribe en un registro ni en la base de datos.

| Campo | Ejemplo |
|---|---|
| Dirección | `ldaps://ldap.example.lan`, o `ldap://` con **StartTLS** encendido |
| Dónde están las personas (DN base) | `ou=people,dc=example,dc=lan` |
| Cuenta de servicio (bind DN) | `cn=rendimiento,dc=example,dc=lan`, con su contraseña como secreto |
| Filtro que encuentra a la persona | `(uid={user})`, el de omisión; `(sAMAccountName={user})` para Active Directory. Lo que escribe la persona se escapa. |
| Dónde están los grupos | vacío lee el `memberOf` de la persona; o un DN base y un filtro como `(member={dn})` |

Un directorio con un certificado de una CA privada recibe esa CA en PEM. `ldap://` sin StartTLS solo se acepta en su propia red.

Las **contraseñas incorrectas** tienen límite: 5 intentos por cuenta y 20 por dirección en 15 minutos. Después, el inicio de sesión responde *demasiadas contraseñas incorrectas* y dice cuándo volver a intentar, aun con la contraseña correcta. Un inicio de sesión que funciona borra los intentos de esa cuenta.

## Segundo factor {#second-factor}

En **Sus cuentas**, use **Cuentas ligadas** o **Segundo factor** para ir a esa sección. Si la lista no carga, pulse **Intentar de nuevo**. Esto vuelve a consultar la lista sin cambiar la configuración de acceso.

Una contraseña sola es poco para quien puede desplegar o revertir. Cada conexión dice cómo se pide un segundo factor.

**OpenID Connect.** Lo pide el proveedor, en su propia página, con lo que admita (el código de una app, una llave de seguridad). Marque **Exigir que el proveedor haya pedido un segundo factor** (activado al crear una conexión) y rendimiento no deja entrar a nadie cuyo token de ID no diga que usó uno: el claim `amr` con `otp`, `mfa`, `hwk`, `swk` o `webauthn`, o un nivel `acr` que usted escriba. A quien se rechaza llega a la página de entrar con *Falta su segundo factor*.

- **Keycloak:** haga obligatorio **OTP Form** (o WebAuthn) en el flujo de navegador del realm, dele en su configuración un *Authentication Reference* `otp`, y agregue al cliente un mapper *Authentication Method Reference (AMR)* para que el token lleve `amr`. O use los niveles de autenticación de Keycloak y escriba aquí su `acr`.
- **Authentik:** agregue una etapa *Authenticator Validation* al flujo de inicio de sesión; sus tokens dicen entonces `mfa` en `amr`.

**LDAP.** Un directorio no tiene segundo factor propio, así que rendimiento lo pide después de la contraseña: el código de seis cifras de una app de autenticación (TOTP, RFC 6238). En la conexión se elige si se le pide a **todos** (lo que trae una conexión nueva), **solo a los administradores** (por los grupos del directorio o por su función aquí) o a nadie.

- La primera vez, la persona escanea un código QR con su app (o escribe su clave), lo confirma con un código y recibe **diez códigos de recuperación**, que se muestran una sola vez. Cada uno sirve una vez en lugar del código de la app.
- Un código sirve una sola vez, y un código incorrecto cuenta como una contraseña incorrecta para los límites de arriba.
- En **Sus cuentas**, la persona hace códigos de recuperación nuevos, o quita su app para configurar un teléfono nuevo, cada cosa con un código de la app.
- En **Miembros**, un administrador de la organización le quita la app a quien perdió su teléfono; en su siguiente inicio de sesión configura una nueva. Queda en la bitácora.
- La clave de la app se guarda con los secretos de la plataforma (en el Secret `rendimiento-sso-<id>-factors`, o en la Caja), nunca en la base de datos; de los códigos de recuperación solo se guarda su SHA-256.

Quien entra primero con la contraseña de un directorio es quien configura la app. Si alguien más pudiera conocer ya esa contraseña, pídale a la persona que entre y la configure antes de darle una función.

## Quitar una conexión {#removing-a-connection}

Como con una forja, una conexión que es la **única forma de entrar de un administrador** no se puede quitar: Miembros y la API (`409`) dicen quién se quedaría fuera. Primero ligue otra cuenta a esa persona, o dele la función a alguien más. Quitarla se lleva las funciones que daban sus grupos.

## Sin nada externo {#nothing-external}

Un proveedor o un directorio cuenta como **de fuera** cuando su dirección está en internet. En el modo [Sin nada externo](../environment/sin-nada-externo.md) esa conexión se rechaza (su botón ya no aparece), y [Lo que sale de aquí](../environment/deploy.md#what-leaves-here), en la página Infraestructura, muestra cada conexión con su dirección, para ver de un vistazo que iniciar sesión se queda en casa.

## Un ejemplo en el clúster {#example-in-the-cluster}

`deploy/ejemplos/sso` trae un Keycloak con un realm `casa` (el cliente `rendimiento`, los grupos `casa-admins` y `familia`) y un OpenLDAP con los grupos `desarrollo` y `operaciones`, para probar los dos antes de conectar los suyos:

```sh
kubectl create namespace sso
kubectl -n sso create secret generic keycloak-admin --from-literal=password='<una contraseña suya>'
kubectl -n sso create secret generic openldap-admin --from-literal=password='<una contraseña suya>'
kubectl apply -k deploy/ejemplos/sso
```

Luego:

1. En Keycloak (`https://sso.example.lan`, usuario `admin`), abra el realm **casa**, cree sus usuarios, póngalos en un grupo y copie el secreto del cliente **rendimiento** de su pestaña **Credentials**.
2. En rendimiento, en **Miembros**, presione **Conectar un proveedor de OpenID Connect**: emisor `https://sso.example.lan/realms/casa`, cliente `rendimiento`, el secreto, dominio `sso.example.lan`, y `casa-admins` → administrador, `familia` → invitado. Presione **Probar**. Deje marcado **Exigir que el proveedor haya pedido un segundo factor** solo después de configurar OTP en el realm como en [Segundo factor](#second-factor).
3. Para OpenLDAP, dele una contraseña a `beto` (`kubectl -n sso exec deploy/openldap -- ldappasswd -x -D cn=admin,dc=example,dc=lan -W -S uid=beto,ou=people,dc=example,dc=lan`), y luego **Conectar un directorio LDAP**: dirección `ldap://openldap.sso.svc` con StartTLS apagado (está dentro del clúster), DN base `ou=people,dc=example,dc=lan`, cuenta de servicio `cn=admin,dc=example,dc=lan` con su contraseña, dominio `ldap.example.lan`, y `desarrollo` → colaborador. La primera vez que `beto` entre, rendimiento le muestra el código QR para su app.

Antes, cambie `example.lan` por su propio dominio en `deploy/ejemplos/sso`.
