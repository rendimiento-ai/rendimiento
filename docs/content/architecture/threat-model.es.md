# Modelo de amenazas {#threat-model}

rendimiento quiere ser el plano de control por el que los agentes entregan software, y eso solo vale si se puede confiar en él. Esta página dice de quién se defiende, qué protege cada pieza y qué no, qué no está cubierto hoy y qué tiene que hacer quien lo instala. Se lee junto con el [modelo de seguridad](security.md), que explica cómo funciona cada pieza. Cada afirmación se revisó en el código; lo que todavía no está hecho se nombra con el encargo que lo hace.

## Quién ataca y qué quiere {#attackers}

| Quién | Qué quiere, o qué hace por error | Las primeras defensas |
|---|---|---|
| **Un agente que se equivoca** | con buena intención: borra lo que no debe, empuja a la rama principal, corre una rama una y otra vez, gasta dinero | [los permisos de su llave](../guide/agents.md#permissions), su propia rama, el freno al doble de su estimado, [la bitácora](security.md#the-bitacora) |
| **Un agente con instrucciones metidas** | un repositorio, un registro, un issue o una página le dicen que mande secretos afuera, que llegue a otras apps o al clúster | [el sandbox](../guide/agents.md#the-sandbox-security), [las trampas](security.md#honeytokens), las entradas de la Ruta son [notas, no órdenes](../guide/ruta.md#safety), las acciones con efecto necesitan el sí de una persona |
| **Una persona con una llave robada** | una llave de agente, una sesión o una cuenta de GitHub que usa alguien más | llaves guardadas con hash, que caducan y se revocan; sesiones con hash, de 7 días; [funciones y organizaciones](../guide/members.md#organizations); la bitácora |
| **Una dependencia con código malo** | un paquete o una imagen base que corre código en CI, o en producción con los secretos de la app | [el aislamiento de CI](security.md#isolation-of-untrusted-code): sin credenciales, sin clúster, sin la red de la casa |
| **Alguien de fuera** | la interfaz web, los webhooks, las direcciones de las apps | [la superficie web](security.md#the-web-surface): entrada con GitHub, webhooks firmados, peticiones de otros sitios rechazadas |

## Qué protege cada pieza y qué no {#pieces}

### Las llaves y los permisos de los agentes {#keys-and-permissions}

**Protegen.** Una llave es aleatoria, se muestra una sola vez, se guarda solo como hash SHA-256, siempre caduca y se puede revocar. Su función dice si escribe; se puede limitar a algunas apps, y las apps de otra organización no existen para ella. Cada llave tiene sus propios permisos: ver la plataforma, la infraestructura y las copias, y las acciones con efecto (correr una rama, reintentar una ejecución, reiniciar un servicio), que una persona permite un uso a la vez. Cada llamada, permitida o rechazada, queda en la bitácora. La Ruta rechaza el texto que parece un secreto. Ninguna llave corre CI en la rama principal, y ninguna despliega ni revierte sin la aprobación de una persona.

**No protegen.** Quien tiene una llave es esa llave hasta que caduque o se revoque: nada distingue una llave robada de su agente. La llave de un colaborador escribe en la Ruta y pide permisos; una persona todavía tiene que decir que sí.

### El sandbox {#the-sandbox}

**Protege.** Los comandos del agente de código corren en un pod sin identidad (sin token de cuenta de servicio, sin secretos después de clonar), sin root, sin capacidades, con seccomp, con un límite de tiempo y una política de red que solo llega al DNS y a internet: no al clúster, a los nodos, a su red ni a los metadatos de la nube ([cómo](../guide/agents.md#the-sandbox-security)). Los pasos de CI se aíslan igual, con un token de clonado para su propia ejecución y BuildKit.

**No protege.** Comparte el kernel del nodo, a menos que se instale y se configure una RuntimeClass (gVisor, Kata) con `CODER_SANDBOX_RUNTIME_CLASS`. Llega a internet, así que lo que tiene (el repositorio, sus cambios) podría salir. BuildKit corre con privilegios.

### Las trampas {#honeytokens}

**Protegen.** Cada llamada a un modelo se revisa primero: una plática que trae uno de los textos que solo están donde ningún agente debe mirar se corta antes de que el modelo la lea, su encargo se detiene y se le avisa a una persona. Una llave de agente falsa que se presenta a `/mcp` se rechaza y se avisa, lo que alcanza también a los agentes de fuera de la plataforma ([cómo](security.md#honeytokens)).

**No protegen.** Un agente que va directo a una ruta que ya conoce, o que corre un script sin explorar, nunca ve una; tampoco se atrapa una que el agente codifica antes de volver a leerla. Hoy las de la plataforma están sembradas en un solo lugar.

### La rama del agente de código {#the-agents-branch}

**Protege.** El agente de código trabaja en la rama de su encargo (o en la de la ejecución que falló), nunca en la principal; su trabajo lo integra una persona, o la app misma cuando su ejecución pasó, si así lo dice su Configuración.

**No protege.** Eso es el código del agente, no un muro: escribe a través de la app de la forja (la GitHub App, por ejemplo), cuyo token sí podría empujar a la rama principal. Lo que lo impide es la protección de ramas de la forja, que le toca a quien instala ([abajo](#installer)).

### El acceso a git de los agentes (encargo 115) {#git-access}

**Protege.** [Git a través de rendimiento](../guide/agents.md#git): un agente clona y empuja en `/git/<app>` con su llave de agente, y a la forja va la credencial de la plataforma. Un push a la rama principal, a una etiqueta o a cualquier referencia que no sea una rama se rechaza antes de llegar a la forja, y cada push queda en la bitácora con la llave, su cargo y su encargo.

**No protege.** Solo sirve cuando la máquina del agente no tiene otra entrada: un agente que todavía tiene una llave SSH o un token personal empuja por fuera. Quitárselos, y proteger la rama principal en la forja, le toca a quien instala ([abajo](#installer)).

### Las políticas por escrito (encargo 116) {#policies}

**No están hechas.** Hoy lo que sale solo es un ajuste de cada app (se integra sola o no), más el sí de una persona para las acciones con efecto. El encargo 116 escribe, por app, qué sale solo y qué necesita a una o dos personas.

### La procedencia firmada y la admisión (encargo 117) {#admission}

**Hecho.** La plataforma firma cada imagen que construye, y otra vez las imágenes de cada versión, con su propia llave y su procedencia (aplicación, commit, rama, ejecución, encargo, agente, la política que la dejó salir). Un webhook que ella mantiene le manda primero cada pod del espacio de una aplicación: una imagen que no firmó ni liberó recibe un aviso (`ADMISION_IMAGENES=avisar`) o se rechaza (`rechazar`). Con la plataforma caída, los pods entran. El registro sigue aceptando imágenes sin credenciales, pero una imagen subida ahí sin firma no corre en el espacio de una aplicación ya en `rechazar`. [Procedencia firmada y admisión](../environment/procedencia.md) tiene los detalles y lo que no cubre.

### La bitácora encadenada (encargo 119) {#bitacora}

**Hecha.** Cada cambio de una persona y cada llamada de herramienta de un agente es un renglón, y cada renglón lleva el hash del anterior, por organización: un renglón cambiado o borrado rompe la cadena. Cada hora la plataforma firma la punta de la cadena con su propia llave y la guarda en el archivo de registros, fuera de la base, así que también se nota rehacer toda la cadena o borrar sus últimos renglones. La página Bitácora, la página Entorno y `bitacora_verificar` dicen dónde se rompió ([cómo](security.md#the-bitacora)).

**No protege.** Las acciones de la última hora, hasta que se firme su punta. Quien tiene el clúster puede leer la llave de firma y firmar una cadena rehecha: copie `bitacora/` del bucket a donde no pueda escribir. Sin el archivo de registros no se firma nada. Algunas acciones automáticas de la plataforma misma (una reversión después de una verificación fallida, Renovate) todavía no están en ella.

### Nada externo (encargos 110 y 111) {#nothing-external}

**Hecho.** La plataforma habla con la forja, con el proveedor de IA que escogió cada organización, con el correo y con los proveedores de DNS. [Lo que sale de aquí](../environment/deploy.md#what-leaves-here), en la página Infraestructura, muestra cada uno, dice si es local o externo y prueba desde un pod lo que de verdad sale. Con [`NADA_EXTERNO=1`](../environment/sin-nada-externo.md) la plataforma arranca sin nada de eso, se niega a usarlo y dice qué; una NetworkPolicy opcional le cierra internet al espacio de la plataforma. Quien no tiene una forja propia entra con su propio [proveedor de OpenID Connect o directorio LDAP](../guide/sso.md) (encargo 113).

**No protege.** Las construcciones todavía llegan a imágenes base y registros de paquetes de fuera (encargo 114). Qué IA ve el código de cada app es el encargo 120.

### Los secretos {#secrets}

**Protege.** Nunca están en git como texto plano, ni en la base de la plataforma como texto plano; se generan cuando se puede, los tokens duran poco y no se escriben en los registros ([cómo](security.md#secrets)).

**No protege.** En un clúster son Secrets de Kubernetes, que el almacén de datos del clúster guarda como texto plano a menos que se encienda su cifrado en reposo: la página Entorno dice si lo está, y [cómo encenderlo](security.md#encrypting-secrets-at-rest). Los agentes leen los nombres de los secretos, nunca sus valores, y cada respuesta de MCP tacha lo que parezca uno; un valor impreso en una forma que no reconoce pasaría de todos modos.

## Lo que hoy no está cubierto, dicho claro {#not-covered}

- **Quien tiene el kubeconfig, o root en un nodo, tiene todo**: el clúster, sus secretos, la base de datos. rendimiento no se defiende de eso.
- **El sandbox y los pasos de CI comparten el kernel del nodo** de forma predeterminada: un exploit del kernel llega al nodo.
- **BuildKit corre con privilegios**, y escapar de él llega a su nodo.
- **Una sola cuenta de servicio** maneja los espacios de nombres de todas las organizaciones: la frontera entre organizaciones es el código de la plataforma, no Kubernetes ([las organizaciones en el clúster](security.md#organizations-in-the-cluster)).
- **El registro** acepta imágenes sin credenciales; lo que corre en los espacios de las aplicaciones solo se revisa con la [admisión](../environment/procedencia.md) en `rechazar`, y solo mientras la plataforma responde.
- **Un agente que todavía tiene las credenciales de git de su máquina** empuja por fuera de rendimiento: [git a través de rendimiento](../guide/agents.md#git) sirve cuando se las quitan.
- **Los secretos en reposo** dependen del cifrado del almacén de datos del clúster, que enciende la persona (la página Entorno dice si está encendido).
- **Lo que lee un agente le llega a su modelo**: el proveedor de IA que escogió una organización ve el código y los registros que leen sus agentes (encargo 120).
- **Los respaldos se quedan en el clúster** (encargo 123).
- **La última hora de la bitácora** todavía no está firmada fuera de la base, y quien tiene el clúster tiene la llave que la firma.

La lista de [huecos conocidos](security.md#known-gaps) tiene el resto, en orden.

## Lo que tiene que hacer quien lo instala {#installer}

1. **Proteger la rama principal en la forja.** Exija solicitudes de cambios y pruebas que pasen para la rama principal del repositorio de cada app, y no deje que la app de la plataforma se salte la regla. rendimiento integra con solicitudes de cambios, así que sigue funcionando; la regla es lo que detiene a un token que empuja directo a ella.
2. **Cifrar los secretos en reposo.** Encienda el cifrado de los Secrets del clúster (en k3s, `--secrets-encryption`: [cómo](security.md#encrypting-secrets-at-rest); la página Entorno lo revisa), y mantenga sellados los de la plataforma con `SECRETS_KEY_FILE` donde aplique.
3. **Quitarles las credenciales de git a las máquinas de los agentes.** Un agente de fuera de la plataforma empuja con lo que encuentre: una llave SSH, un token personal. Dele solo una llave de agente, limitada a sus apps, y [git a través de rendimiento](../guide/agents.md#git).
4. **Dejar el kubeconfig y los nodos a las personas.** Nunca monte el kubeconfig en un pod, en un paso de CI ni en la máquina de un agente.
5. **Darle al sandbox un kernel propio** donde se pueda: gVisor o Kata en los nodos de trabajo, y `CODER_SANDBOX_RUNTIME_CLASS`.
6. **Mantener las construcciones fuera de los nodos que no aplican políticas de red** (`BUILD_EXCLUDE_NODES`, o la página Entorno).
7. **Copiar los respaldos fuera del clúster.**
8. **Dejar encendidas las trampas** (`TRAMPAS`), y probar el corte en la página Entorno después de cada actualización.
