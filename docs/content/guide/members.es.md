# Miembros y funciones {#members-and-roles}

Las personas entran a rendimiento con GitHub, GitLab, Bitbucket o Forgejo (las que estén conectadas), o con el [proveedor de OpenID Connect o directorio LDAP](sso.md) de la organización, y solo pasan los **miembros**. Cada miembro tiene una **función** que dice qué puede hacer; cada ruta de la API la comprueba, así que la interfaz y la API coinciden.

| Función | Puede |
|---|---|
| **Invitado** | ver todo (salvo las aplicaciones cuya [lista](#who-enters-an-app) lo deja fuera): las aplicaciones, las ejecuciones y sus registros, las versiones, el [Universo](universe.md), la [Ruta](ruta.md) y los encargos |
| **Colaborador** | además: lanzar CI, cancelar ejecuciones, escribir en la Ruta, [pedirles cosas a los agentes](agents.md#encargos) y revisar lo que entregan, editar páginas del [Mercado](mercado.md), encender Renovate en una aplicación |
| **Administrador** | además: desplegar y revertir, leer y cambiar secretos, incorporar y quitar aplicaciones, y manejar complementos, llaves de agentes, miembros y la actualización de la plataforma |

## Agregar a alguien {#adding-someone}

Si una liga apunta a un miembro que ya no está disponible, elija a alguien de la lista. La página mantiene ocultos los controles de permisos hasta que haga una selección.

**Accesos**, en la barra de arriba, reúne cuatro páginas: **Miembros**, **Permisos** (lo que puede hacer cada [agente](agents.md#permissions) y lo que piden), **Llaves** (las [de la plataforma](../environment/deploy.md#keys-and-settings), para quienes la administran) y **Sus cuentas**. En **Miembros**, las personas aparecen a la izquierda por función; al elegir una se ven su función y, renglón por renglón, **lo que puede hacer**. Un administrador puede tocar otra función para comparar lo que permite; nada cambia hasta que toca **Cambiar a…**. Un administrador toca **Agregar a alguien**, escoge la forja donde está la cuenta de la persona (solo aparecen las forjas conectadas en la página Entorno), escribe su **usuario** ahí y elige su función; el formulario dice el nombre con el que entrará, y con qué botón (*Entrará como marta@gitlab.com, con «Iniciar sesión con GitLab»*). Desde ese momento puede entrar, en la misma dirección. Cambiar una función o quitar a alguien cuenta desde su siguiente clic; a quien se quita se le cierra la sesión de inmediato. Una organización siempre conserva al menos un administrador.

Cada forja nombra a su gente a su manera, y Miembros, la página de instalación y `ALLOWED_USERS` aceptan los mismos nombres:

| Forja | Nombre |
|---|---|
| GitHub | `ana` |
| [GitLab](gitlab.md#signing-in-with-gitlab) | `ana@gitlab.com`, o `ana@git.example.com` para su propio GitLab |
| [Bitbucket](bitbucket.md#signing-in-with-bitbucket) | `ana@bitbucket.org` |
| [Forgejo o Gitea](forgejo.md#signing-in-with-forgejo) | `ana@git.example.lan`, con la dirección de su Forgejo |
| [OpenID Connect o LDAP](sso.md#names) | `ana@sso.example.lan`, con el dominio que se le dio a la conexión; sus grupos también pueden dar la función, sin que nadie la agregue ([grupos y funciones](sso.md#groups-and-roles)) |

A una persona con cuentas en varias forjas se le agrega una vez, por una de ellas, y ella misma liga las demás desde **Sus cuentas**: sigue siendo un solo miembro, con sus funciones y su Ruta.

## Desconectar una forja {#disconnecting-a-forja}

Antes de que un administrador quite un GitLab, un espacio de trabajo de Bitbucket o un Forgejo en la página Entorno, rendimiento dice, con sus nombres, quién ya no podría entrar: los miembros cuya única cuenta está en esa forja. **Nunca quita la última forja con la que entra un administrador**: la página y la API (`409`) se niegan, y nombran al administrador. Antes, líguele otra cuenta (**Sus cuentas**) o quítele la función.

## Alguien que no es miembro {#not-a-member}

Entrar con una cuenta que no es miembro de nadie no abre ninguna sesión. rendimiento manda a la persona a una página (`/pronto`) que nombra la cuenta con la que entró y le ofrece entrar con otra. `/entrar` lista las formas de entrar, un botón por forja conectada, para quienes ya tienen acceso.

En su propia instalación, esa página solo dice cómo pedir acceso: con [`CONTACT_EMAIL`](../reference/config.md#core) puesto, muestra esa dirección y un botón que abre un correo para ella, con la instalación y la cuenta ya escritas; sin él, dice que se le pida a quien administra la instalación.

En rendimiento.ai (`PRODUCT_SITE`), la página es **Lo que viene**: muestra lo que está en camino e invita a los equipos a escribir a `CONTACT_EMAIL`, y la página de bienvenida del sitio pide acceso.

## Quién entra a una aplicación {#who-enters-an-app}

La función de una persona vale en todas las aplicaciones de la organización, salvo que la aplicación tenga su propia lista. Un administrador de la organización la maneja en la pestaña **Configuración** de la aplicación, en **Quién entra**:

- **Sin lista** (así empieza toda aplicación), todos en la organización entran a la aplicación con su función en la organización.
- **Elegir quién entra** le da una lista a la aplicación. Entonces solo entran las personas que están en ella, cada una con la función que la lista le da *en esta aplicación*, menor o mayor que su función en la organización: un colaborador puede ser invitado en una aplicación, y un invitado, colaborador en otra. Para los demás la aplicación no existe: no aparece en sus listas (aplicaciones, ejecuciones, encargos, solicitudes, el Universo, la bitácora, los avisos de actividad, los problemas) y sus páginas responden *no existe*, como la aplicación de otra organización.
- Los **administradores** de la organización **siempre entran** a todas las aplicaciones, como administradores, así que una lista nunca los deja fuera; no se ponen en las listas.
- **Dejar entrar a toda la organización** olvida la lista, y la aplicación vuelve a las funciones de la organización.

Solo se pueden poner en una lista personas de la organización. A quien se saca de la organización también se le quita de las listas de sus aplicaciones: si vuelve, empieza fuera de todas. El invitado de una liga de demostración se trata como cualquier invitado: no ve una aplicación cuya lista lo deja fuera.

Una [llave de agente](agents.md) actúa por la organización, no por una persona, así que las listas de las personas no se le aplican; una llave tiene su propia lista de aplicaciones, que se elige al crearla, y sus herramientas solo ven y tocan esas aplicaciones.

## Los primeros administradores {#the-first-administrators}

En el último paso de la instalación, revise el nombre de usuario completo antes de quitar a otro administrador. Cancele la confirmación para conservar su acceso. Espere a que termine cualquier cambio pendiente antes de salir.

Quien instala la plataforma desde su [página de instalación](../environment/deploy.md#installing) se vuelve su primer administrador: comprobó la ficha de instalación, y vuelve de la forja que autorizó con la sesión iniciada, aunque ningún ajuste lo nombre. En el tercer paso agrega a los demás administradores (por forja y usuario), o después en Miembros.

El ajuste `ALLOWED_USERS` también puede nombrarlos, con los mismos nombres (`ALLOWED_USERS=ana@gitlab.com,luis@gitlab.com`). Se agregan una sola vez, mientras no hay miembros; después, las personas se manejan en la página Miembros y el ajuste ya no cuenta.

## Organizaciones {#organizations}

Todo pertenece a una **organización**: sus aplicaciones (con sus ejecuciones, versiones y solicitudes), su Ruta, sus encargos, sus llaves de agentes y sus miembros. Las personas de una organización nunca ven lo de otra: las listas no lo incluyen y sus páginas responden *no existe*. Una persona puede pertenecer a varias, con una función en cada una, y cambia con el selector de arriba; cuenta la función en la organización en la que está trabajando.

La **organización de la plataforma** (la primera) es la que la opera. Sus administradores son los **operadores**: solo ellos ven las páginas del clúster (Entorno, Complementos, Servicios, Problemas, el Mercado), actualizan la plataforma y, por ahora, crean organizaciones (en Miembros → Organizaciones). Los administradores de cada organización crean sus aplicaciones con **Nueva aplicación**, desde las cuentas de GitHub que su organización puede usar (abajo). Una llave de agente pertenece a la organización en la que se creó, y sus herramientas solo ven esa organización.

### Cuentas de GitHub {#github-accounts}

Una aplicación se crea desde un repositorio al que llega la aplicación de GitHub: una **instalación** de la aplicación en una cuenta de GitHub (de una persona o de una organización de GitHub). Qué instalaciones puede usar una organización:

- **La organización de la plataforma** usa todas las instalaciones que la aplicación permite (todas, o las de `GITHUB_ACCOUNTS`). Sus operadores también, en la organización en la que estén trabajando.
- **Cualquier otra organización** usa solo las instalaciones que se le dieron, y nunca ve las demás: ni en **Nueva aplicación** ni escribiendo el número de una instalación (la respuesta es la misma si no existe o si la usa otra organización). Obtiene una de dos maneras:
    - **La aplicación en su propia cuenta de GitHub.** Un administrador instala la aplicación de GitHub en su propia cuenta de GitHub (la liga está en **Nueva aplicación**), recarga la página y presiona **Conectar**. rendimiento la conecta solo si el usuario de la cuenta es aquel con el que inició sesión, lo que el inicio de sesión de GitHub comprueba; no se le pide nada más a GitHub.
    - **La cuenta de una organización de GitHub**, que da un operador en Miembros → Organizaciones → *Qué cuentas de GitHub puede usar cada organización*. No hay manera de comprobar quién administra una organización de GitHub sin pedirle más permisos a GitHub, así que lo decide un operador. La misma lista vuelve a quitar una instalación.

Quitarla impide crear aplicaciones nuevas desde ella; las aplicaciones que la organización ya tiene siguen construyéndose desde ella. El repositorio debe estar en la propia cuenta de la instalación. Para que cualquiera la instale en su cuenta, la aplicación de GitHub debe ser pública (una aplicación privada solo se instala en la cuenta que es su dueña) y, si `GITHUB_ACCOUNTS` está definida, la cuenta debe estar en ella.

### Nombres de las aplicaciones {#app-names}

El nombre de una aplicación es también su dirección en rendimiento y su espacio de nombres en el clúster, así que es uno solo en toda la instalación. La organización de la plataforma conserva los nombres que da. En cualquier otra organización el nombre lleva al frente la dirección de la organización: «tienda» en la organización `almacen` es `almacen-tienda`, en rendimiento y en el clúster. Dos organizaciones pueden tener cada una su «tienda», y a ninguna se le dice qué tiene la otra. La página **Nueva aplicación** muestra el nombre completo antes de confirmar.

Tres reglas mantienen separados los nombres:

- La organización de la plataforma no puede nombrar una aplicación con la dirección de otra organización al frente (`almacen-…`).
- La dirección de una organización nueva no puede ser el comienzo de la dirección de otra (`almacen` y `almacen-norte`), ni del nombre de una aplicación que ya existe.
- Con la dirección al frente, un nombre tiene a lo más 63 caracteres, el límite de un espacio de nombres. Conviene que la dirección de una organización sea corta.

Migrar una aplicación que ya corre en el clúster (tomar su espacio de nombres) es solo de la organización de la plataforma, y también lo es `sharedNamespace` (desplegar en un espacio de nombres que no es de rendimiento): una aplicación de otra organización siempre tiene un espacio de nombres propio. Dos reglas separan también las direcciones: ninguna aplicación toma una dirección que una aplicación de otra organización ya reclama en su `rendimiento.yaml`, aunque esa aplicación todavía no esté en línea, y ninguna aplicación de otra organización toma la dirección de la propia plataforma. Se comprueban al crear la aplicación y en cada envío; un envío que rompe una no se construye, y su ejecución dice por qué.

Todas las organizaciones comparten el clúster de la plataforma. Ahí, el espacio de nombres de cada aplicación lleva la etiqueta de su organización, y el operador puede encender una política de red que solo deja entrar a los espacios de nombres de la misma organización y al controlador de entrada, y una cuota de CPU y memoria por organización. Una sola cuenta de servicio sigue administrando todos los espacios de nombres, y las construcciones comparten un espacio de nombres, BuildKit y registro: vea [Las organizaciones en el clúster](../architecture/security.md#organizations-in-the-cluster). Las organizaciones en un clúster virtual dedicado, o en su propio clúster en cualquier nube, llegan después.

## Ligas de demostración {#demo-links}

Una **liga de demostración** deja que alguien sin cuenta de GitHub aquí (un revisor, un inversionista) recorra una organización en modo de solo lectura. Un administrador la hace al final de **Miembros**, con una nota para sí mismo (para quién es) y cuánto dura, de 7 a 90 días. La dirección, `https://<plataforma>/demo/<código>`, se muestra una sola vez; rendimiento solo guarda el resumen criptográfico del código.

Al abrirla, el navegador entra como el **invitado** propio de esa liga, con *Demostración de solo lectura* en la barra de arriba. El invitado ve las aplicaciones, las ejecuciones, los registros, los encargos y la Ruta de la organización, y nada más: no puede actuar aunque alguien le suba la función, nunca ve las páginas del clúster y no puede cambiarse a otra organización. **Apagar** termina la liga y las sesiones que abrió de inmediato; una liga vencida deja de funcionar sola.

La organización de la plataforma no tiene ligas de demostración, porque sus invitados ven el clúster. Cree una organización para la demostración (Miembros → Organizaciones), cámbiese a ella y haga ahí la liga.
