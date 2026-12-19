# Modelo de seguridad

Una plataforma de despliegue puede ejecutar el código de cualquiera y cambiar cualquier cosa en el clúster, así que su modelo de seguridad merece un capítulo. Este dice qué está protegido, cómo, y qué todavía no. El [modelo de amenazas](threat-model.md) dice contra quién, y qué tiene que hacer quien lo instala.

## Identidades {#identities}

| Identidad | Puede | La usa |
|---|---|---|
| **Las personas** ([miembros](../guide/members.md), por su cuenta de GitHub) | según su función: los invitados leen; los colaboradores además lanzan CI, escriben en la Ruta y les piden cosas a los agentes; los administradores además despliegan, revierten, y manejan secretos, llaves, complementos y miembros | el panel |
| **La aplicación de GitHub** (tokens de instalación, 1 hora) | leer código, enviar ramas, abrir solicitudes de incorporación, escribir comprobaciones y administrar incidencias (Renovate), solo en los repositorios donde está instalada | la plataforma, los pods de construcción (para clonar), Renovate |
| Cuenta de servicio **`rendimiento`** | administrar objetos App y Addon; espacios de nombres, Deployments, Services, Ingresses, CronJobs, PVCs y Secrets en todo el clúster; pods de construcción en `rendimiento-builds`; leer nodos, métricas y CRD; **suplantar solo a `rendimiento-addons`** | el proceso de la plataforma |
| Cuenta de servicio **`rendimiento-addons`** | `cluster-admin`; ningún pod se ejecuta con ella | el controlador de complementos, por suplantación |
| **Pods de construcción** | nada en Kubernetes (sin token montado) | los pasos de integración continua, Renovate |

## Aislamiento del código no confiable {#isolation-of-untrusted-code}

El código de los repositorios se ejecuta en la integración continua: las pruebas y las líneas `RUN` de los Dockerfiles. Se contiene en capas:

1. **Sin credenciales**: los pods de construcción no reciben un token de cuenta de servicio de Kubernetes; el único secreto es un token para clonar en esa ejecución.
2. **Red**: la política de red `isolate-builds` permite solo DNS, los demonios de BuildKit e internet. Las demás aplicaciones, las bases de datos, la API de Kubernetes, la red de los nodos y la red doméstica (`192.168.0.0/16`) son inalcanzables. Se comprobó con pods de prueba en cada nodo.
3. **Nodos**: las construcciones nunca corren en el plano de control ni en los nodos que aparecen en `BUILD_EXCLUDE_NODES` (por ejemplo, los nodos que no pueden aplicar políticas de red).
4. **Límites**: un plazo por paso y límites de memoria por pod de pruebas.
5. **Bifurcaciones**: las solicitudes de incorporación desde bifurcaciones nunca se construyen.

Los comandos del agente de código (su herramienta `run`) corren en un entorno aislado con todavía menos derechos: ningún secreto en cuanto termina la clonación, sin ser administrador, sin capacidades, con seccomp y con su propia política de red, `isolate-sandbox`, sin BuildKit. Vea [el modelo de seguridad](../guide/agents.md#the-sandbox-security).

Los demonios de BuildKit corren en modo **privilegiado** (crean contenedores); los pods de construcción hablan con ellos por TCP. Un `RUN` malicioso se ejecuta dentro del aislamiento de BuildKit, no en el contenedor del propio demonio, pero un escape de BuildKit llegaría a ese nodo. BuildKit sin privilegios está en la [hoja de ruta](../future/roadmap.md).

## Las organizaciones en el clúster {#organizations-in-the-cluster}

En un clúster, las aplicaciones de cada organización tienen una barda hecha para los equipos de una misma empresa: detiene los accidentes y la curiosidad, no a un atacante decidido. Su parte de red y su cuota están **apagadas de forma predeterminada**, así que una actualización no cambia nada hasta que el operador las encienda.

- **Etiquetas, siempre.** Cada objeto App lleva la dirección de su organización en la etiqueta `rendimiento.ai/org`, y también el espacio de nombres que rendimiento crea para él. Un App hecho antes no la lleva y cuenta como de la plataforma (`principal`) hasta que su siguiente versión escriba la etiqueta. El espacio de nombres de una aplicación con `sharedNamespace` es de alguien más y nunca se etiqueta.
- **Una política de red, si se enciende** (`ORG_NETWORK_POLICY=true`; en Helm, `orgBoundary.networkPolicy`). Cada espacio de nombres de aplicación que rendimiento administra recibe la NetworkPolicy `rendimiento-org`, que solo deja entrar tráfico desde:
    - sus propios pods (un servicio y la base de datos de su `needs:`, las tareas de despliegue);
    - los espacios de nombres de la misma organización (una aplicación que llama al servicio de otra);
    - el espacio de nombres de la plataforma: las revisiones de disponibilidad y la verificación de cada versión llaman a cada servicio en su dirección dentro del clúster;
    - el espacio de nombres del controlador de entrada (`INGRESS_NAMESPACE`): todo lo que llega por un dominio, incluidas las revisiones públicas de disponibilidad y los retos de cert-manager;
    - los espacios de nombres y rangos de direcciones que el operador indique (`ORG_NETWORK_POLICY_NAMESPACES`, `ORG_NETWORK_POLICY_CIDRS`): Prometheus u otro recolector de métricas, o la red de los nodos cuando el controlador de entrada usa la red del nodo.

    Un servicio con `lan:` recibe una segunda política, `<servicio>-lan`, que abre su propio puerto a todos, porque la red local llega a él por el balanceador de carga, desde direcciones que ningún espacio de nombres reconoce. La salida sigue abierta: las aplicaciones siguen alcanzando internet, el colector de trazas y los servicios de otras organizaciones que las dejen entrar. Un espacio de nombres con `sharedNamespace` no recibe política.
- **Una cuota, si se define** (`ORG_QUOTA_CPU`, `ORG_QUOTA_MEMORY`; en Helm, `orgBoundary.quota`). Una ResourceQuota de Kubernetes cuenta un solo espacio de nombres, y una organización tiene muchos, así que la plataforma cuenta en su lugar: antes de crear una versión de una aplicación de cualquier organización que no sea la de la plataforma, suma lo que pide esa versión (cada servicio y cada base de datos o caché de `needs:`, por sus réplicas) a lo que pide la última versión de cada otra aplicación de la organización, y rechaza la versión si el total pasa la cuota. La ejecución dice por qué. Las tareas programadas y las de despliegue van y vienen y no se cuentan, las reversiones no se revisan, y nada impide que alguien con `kubectl` la rebase.

Lo que la barda no es:

- **Una sola cuenta de servicio.** La cuenta de servicio `rendimiento` sigue administrando los espacios de nombres de todas las organizaciones; lo que las separa es el código de la plataforma, no los permisos de Kubernetes. No hay una cuenta de servicio por organización.
- **Construcciones compartidas.** Las construcciones no son por organización: cada paso de integración continua corre en `rendimiento-builds`, en los mismos demonios privilegiados de BuildKit, y sube sus imágenes al mismo registro, del que cada nodo descarga sin credenciales.
- **Solo donde la red la aplica.** Una NetworkPolicy solo se cumple donde el complemento de red del clúster la aplica (Calico, Cilium, el controlador de políticas de red propio de k3s). Flannel solo, o k3s iniciado con `--disable-network-policy`, acepta el objeto y no aplica nada. Un nodo cuyo kernel no puede aplicarla se puede marcar con `rendimiento.ai/network-policy=no`; sus aplicaciones aparecen entonces fuera de la barda en [el Universo](../guide/universe.md#the-wall), en su página y en Entorno.

### Encenderla {#turning-the-boundary-on}

1. Despliegue la versión que la trae (`make deploy`, o `helm upgrade`): la cuenta de servicio de la plataforma recibe el permiso de escribir políticas de red.
2. Abra **Entorno → Ajustes → Aislamiento y cuotas** (administradores de la organización de la plataforma). Revise el espacio de nombres del controlador de entrada (`INGRESS_NAMESPACE`; vacío, `ingress-nginx` para la clase `nginx` y `kube-system` para `traefik`). Si el controlador de entrada usa la red del nodo, agregue el rango de los nodos a `ORG_NETWORK_POLICY_CIDRS`.
3. Presione **Revisar y encenderla**. La página lista los espacios de nombres cuyas cargas de trabajo apuntan en su entorno al servicio de una aplicación (según el catálogo de servicios), cada uno con **Dejarlo entrar**, que lo agrega a `ORG_NETWORK_POLICY_NAMESPACES`. rendimiento no ve el tráfico, así que la lista es una guía: un recolector de métricas, o cualquier cosa que llame a una aplicación sin nombrarla en su entorno, no aparece; agréguelos a mano. Luego, **Encenderla**. Todas las aplicaciones se reconcilian de inmediato y reciben su política en menos de un minuto, antes de que se toquen sus cargas de trabajo.
4. Revise que una aplicación de cada organización siga respondiendo en su dirección y en su pestaña de disponibilidad, y que un pod en el espacio de nombres de otra organización no pueda alcanzarla.

Para dar marcha atrás, presione **Apagarla** en la misma página: las políticas se quitan en menos de un minuto. Con prisa, después de eso, `kubectl delete networkpolicy -A -l rendimiento.ai/org` las quita todas de una vez (la política de las construcciones no lleva esa etiqueta). Los mismos ajustes se pueden seguir poniendo como variables en el ConfigMap ([Configuración](../reference/config.md#organizations-in-the-cluster)); un valor guardado en la página gana sobre la variable.

## Secretos {#secrets}

- **Nunca en git en texto plano.** Las aplicaciones se refieren a los secretos por su nombre en `rendimiento.yaml`; los valores se definen en la interfaz (**Configuración → Secretos**) o se confirman como **secretos sellados** (cifrados con la llave del clúster).
- **Nunca en claro en la base de datos de la plataforma.** Postgres guarda huellas de las sesiones, no tokens. Los secretos propios de la plataforma (las credenciales de la aplicación de GitHub, las llaves de IA de las organizaciones) son Secrets de Kubernetes en un clúster. En una computadora (`MODE=local`), o en un clúster con `SECRETS_KEY_FILE`, se **sellan en Postgres** con AES-256-GCM, con una llave que vive fuera de la base de datos: un archivo que solo rendimiento lee (`~/.config/rendimiento/llave-secretos` en una computadora). Cada valor queda atado a su nombre, así que un valor sellado copiado con otro nombre no abre (`internal/secretos`). En una computadora, los secretos de las aplicaciones y las contraseñas de su Postgres y su Redis se sellan igual. Quien tenga a la vez la base de datos y el archivo de la llave puede abrirlos: guarde la copia de la llave aparte de los respaldos de la base de datos.
- **Generados cuando se puede.** Las credenciales de `needs:` se generan una vez, se guardan en un Secret y se inyectan por referencia (`secretKeyRef`), así la contraseña nunca aparece en una especificación ni en un registro.
- **De corta vida** donde se puede: los tokens de instalación de GitHub duran una hora y se emiten para cada construcción y cada ejecución de Renovate.
- **Fuera de los registros.** El analizador de registros de Renovate, los registros de construcción y los mensajes de error nunca incluyen tokens.
- **Cifrados en reposo, cuando el clúster lo hace.** En un clúster, los secretos de las aplicaciones y de la plataforma son Secrets de Kubernetes, y k3s los guarda en su almacén de datos (y en sus instantáneas) **sin cifrar** a menos que sus servidores corran con el cifrado de secretos. La página **Entorno** dice si está prendido (**Secretos cifrados en reposo**: k3s escribe sus banderas y, ya prendido el cifrado, la huella de su configuración en cada nodo servidor). Prenderlo cambia los servidores del clúster, así que le toca a usted: vea [Cifrar los Secrets en reposo](#encrypting-secrets-at-rest).
- **Los agentes leen nombres, nunca valores.** Ninguna herramienta MCP lee los valores de un Secret: la plataforma enumera las llaves de un secreto, nunca lo que guardan. Aun así un valor puede llegar a un registro, a un evento o a un mensaje (una aplicación que imprime su `DATABASE_URL`), así que la respuesta de cada herramienta pasa por una última revisión que tacha toda línea que parezca una credencial: una URL con contraseña, `password=`, `DB_PASSWORD=`, `STRIPE_SECRET_KEY=`, un token *bearer*, los formatos de token conocidos. Una prueba siembra un secreto en cada registro, evento y mensaje que guarda la plataforma, en esas formas, llama a cada herramienta que los lee y falla si alguna lo devuelve; una herramienta nueva tiene que decir en esa prueba si los lee (`TestNingunaHerramientaDaSecretos`).
- **Desde OpenBao, si ahí los guarda.** Una instalación puede guardar los secretos de las aplicaciones en [OpenBao](#openbao) en vez de ponerlos en la interfaz: la plataforma los lee cuando una aplicación se despliega y los escribe en su espacio de nombres, nunca en Postgres, y ningún agente ve sus valores. Apagado a menos que se defina `OPENBAO_ADDR`.

### Cifrar los Secrets en reposo {#encrypting-secrets-at-rest}

En k3s, en **cada servidor** (nodo del plano de control), con un respaldo del almacén de datos a la mano:

1. Agregue `secrets-encryption: true` a `/etc/rancher/k3s/config.yaml` (o arranque el servidor con `--secrets-encryption`).
2. Reinicie k3s (`systemctl restart k3s`). Desde ahí los Secrets nuevos y los que cambian se cifran con AES-CBC, con una llave que k3s guarda en el servidor (`/var/lib/rancher/k3s/server/cred/encryption-config.json`).
3. Cifre los Secrets que ya estaban: `k3s secrets-encrypt reencrypt`, y luego `k3s secrets-encrypt status` hasta que diga `reencrypt_finished`.

La revisión se pone en verde cuando todos los servidores lo dicen. Guarde ese archivo de la llave junto con sus respaldos del almacén de datos, pero aparte de ellos: una instantánea sin su llave no se puede leer, y de eso se trata. Otras distribuciones lo llaman `EncryptionConfiguration` en el servidor de la API; la revisión no lo ve ahí, y lo dice.

### Secretos desde OpenBao {#openbao}

Para una instalación que guarda sus secretos en [OpenBao](https://openbao.org) (encargo 175). Las aplicaciones declaran sus secretos en `rendimiento.yaml` como siempre (`secrets:`, `secretEnv:`, `secretFiles:`); solo cambia de dónde vienen los valores. Con `OPENBAO_ADDR` vacío, nada de esto pasa y nada cambia.

**Dónde va cada secreto en OpenBao.** En un motor KV versión 2, el secreto `X` de la aplicación `A` está en `<OPENBAO_MOUNT>/<OPENBAO_PREFIX>/A/X` (`secret/rendimiento/A/X` de forma predeterminada), con las mismas llaves que tendría el Secret de Kubernetes. La variante de una copia va al lado, en la carpeta de la aplicación: `secret/rendimiento/A/X-preview`, y la de un ambiente `secret/rendimiento/A/X-pruebas`.

**Qué hace la plataforma.** Cada vez que el controlador concilia una aplicación (en cada versión, y luego cada cinco minutos), lee de OpenBao todos los secretos que leen sus servicios, trabajos, tareas y pruebas, y escribe cada uno que OpenBao tenga como un Secret con ese nombre en el espacio de nombres de la aplicación, con la etiqueta `rendimiento.ai/openbao: "true"`. Una tarea de despliegue recibe sus secretos antes de que arranque su Job. Una huella de sus versiones (nunca de sus valores) va en los pods, así que escribir una versión nueva en OpenBao los reinicia en menos de cinco minutos.

- **Gana lo que tiene OpenBao.** Un Secret con ese nombre puesto desde la interfaz pasa a OpenBao cuando OpenBao tiene el secreto. Un secreto que OpenBao no tiene se queda como está: puede pasar los secretos uno por uno.
- **Se quita en OpenBao, se quita aquí.** Un Secret que la plataforma escribió desde OpenBao se borra cuando OpenBao dice que ya no tiene ese secreto (se borró o se destruyó ahí).
- **Cuando OpenBao no responde,** o rechaza a la plataforma, el despliegue espera y dice por qué en el estado de la aplicación; los pods siguen corriendo con los Secrets que tenían. Las credenciales de la base de datos y de la caché (`needs:`) siempre son de la plataforma.
- **Nunca en Postgres, nunca a un agente.** Los valores van de OpenBao al Secret de Kubernetes y a ningún otro lado. Los errores dicen lo que OpenBao dijo que salió mal, nunca un valor, y las herramientas MCP muestran los secretos por su nombre, como antes (`TestNingunaHerramientaDaSecretos`).

**Cómo prenderlo.**

1. Prenda un motor KV versión 2 (`bao secrets enable -path=secret kv-v2`, si no está) y escriba una política que lea la carpeta de las aplicaciones:

    ```hcl
    path "secret/data/rendimiento/*" { capabilities = ["read"] }
    ```

2. Deje que la plataforma entre con su cuenta de servicio (lo predeterminado, `OPENBAO_AUTH=kubernetes`): prenda el [método de autenticación de Kubernetes](https://openbao.org/docs/auth/kubernetes/) y haga un rol `rendimiento` atado a la cuenta de servicio `rendimiento` en `rendimiento-system`, con esa política. O déle un token en un archivo (`OPENBAO_AUTH=token`, `OPENBAO_TOKEN_FILE`, montado desde un Secret), que se vuelve a leer en cada llamada, así un token nuevo cuenta en seguida.
3. Defina `OPENBAO_ADDR` (y `OPENBAO_CA_FILE` si el certificado de OpenBao es suyo) en el ConfigMap de rendimiento y reinicie. La página **Entorno** muestra **Secretos desde OpenBao**: si responde, si no está sellado y si deja entrar a la plataforma, y cuántos Secrets vienen de él. *Lo que sale de aquí* lista la dirección de OpenBao, y el modo «nada externo» rechaza una fuera de la casa.
4. Escriba los secretos: `bao kv put secret/rendimiento/shop/stripe STRIPE_SECRET_KEY=…`. La aplicación los toma en su siguiente conciliación, en menos de cinco minutos.

Todos los ajustes `OPENBAO_*` están en [Configuración](../reference/config.md#openbao). Esto es para aplicaciones en un clúster; en una computadora (`MODE=local`) los secretos de las aplicaciones se sellan en Postgres, como antes. External Secrets Operator con OpenBao también sirve, sin esto: escribe los mismos Secrets de Kubernetes que leen las aplicaciones.

## La superficie web {#the-web-surface}

- Inicio de sesión con OAuth de GitHub; las sesiones son tokens aleatorios guardados como huella, válidos 7 días y comprobados en cada petición contra la membresía de la persona y la función que pide la ruta.
- Las galletas son `HttpOnly`, `Secure` (en HTTPS) y `SameSite=Lax`; las peticiones que cambian el estado desde otro origen se rechazan.
- Los avisos web se verifican con su firma HMAC, comparada en tiempo constante.
- La página de configuración de la aplicación de GitHub requiere un token de configuración de un solo uso.
- Encabezados de seguridad: sin adivinar el tipo MIME, sin marcos, referencias solo del mismo origen, sin funciones del navegador, una CSP de base.

## Encabezados de seguridad de las aplicaciones {#security-headers-of-the-apps}

Lo que vive en la plataforma se pone solo (decisión 303). Toda aplicación con dirección recibe:

| Encabezado | Valor |
|---|---|
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` (solo con HTTPS) |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `SAMEORIGIN` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Permissions-Policy` | `camera=(self), microphone=(self), geolocation=(self), payment=(self), usb=()` |
| `Content-Security-Policy` | `frame-ancestors 'self'; object-src 'none'; base-uri 'self'` |

y un límite de 50 peticiones por segundo por IP (ráfagas de 250). La CSP de base impide que otros pongan la aplicación dentro de un marco y cierra los complementos y los trucos con `<base>`; una CSP completa con `script-src` es de cada aplicación. Una aplicación cambia o quita cada uno en su [`rendimiento.yaml`](../guide/spec.md#security), diciendo por qué.

**En el clúster** son anotaciones de ingress-nginx: `limit-rps`, y `custom-headers`, que apunta a un ConfigMap `rendimiento-encabezados` en el espacio de la aplicación. El límite no necesita nada. Los encabezados necesitan que ingress-nginx los deje pasar, una vez, en su ConfigMap, y luego `ENCABEZADOS_INGRESS=1` en el de rendimiento:

```yaml
# el ConfigMap de ingress-nginx (ingress-nginx-controller)
data:
  global-allowed-response-headers: Strict-Transport-Security,X-Content-Type-Options,X-Frame-Options,Referrer-Policy,Permissions-Policy,Content-Security-Policy
```

Mientras tanto, **Encabezados de seguridad de las aplicaciones**, en la página Entorno, dice que están apagados. ingress-nginx manda HSTS por su cuenta en cada servidor con HTTPS; una aplicación que lo apaga recibe `max-age=0`, que les dice a los navegadores que lo olviden. El límite cuenta por réplica del controlador, y por la dirección que ve nginx: detrás de un proxy como Cloudflare, ponga `use-forwarded-headers` y `proxy-real-ip-cidr` en ingress-nginx para que cuente por visitante. Otros controladores de entrada (Traefik) todavía no se admiten.

**En una computadora**, el proxy de rendimiento hace lo mismo sin configurar nada: conserva el encabezado que la aplicación manda por su cuenta y agrega los demás, y cuenta las peticiones por la dirección de la conexión.

**rendimiento mismo** manda `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, una `Permissions-Policy` que no permite nada y la CSP de base con `frame-ancestors 'none'`.

## La bitácora {#the-bitacora}

Cada acción se escribe en la **bitácora**, un renglón por acción, sea de una persona o de un agente:

- **Personas**: cada ruta de la API que cambia algo (todas menos `GET`) anota quién la usó, la ruta (`POST /api/apps/{app}/rollback`), sobre qué fue (los valores de su ruta: la aplicación, la ejecución, el *nombre* de un secreto) y el estado HTTP con que terminó. Nunca se guarda el cuerpo de la petición, porque puede traer secretos. Una prueba recorre cada ruta registrada, así que una nueva no se escapa (`TestEveryChangeIsInTheBitacora`). Dos cambios quedan fuera a propósito, porque su renglón diría quién hizo algo que rendimiento guarda sin nombre: el uso de la interfaz, que se guarda como totales (`POST /api/uso`), y las páginas de error que la interfaz informa a Problemas (`POST /api/fallas`). Las dos se registran de la única forma que deja fuera una ruta, con su motivo al lado, y `TestRoutesOutOfTheBitacora` las enumera, así que agregar otra es una decisión que se ve. Las rutas públicas, que no piden sesión (el aviso web de GitHub, cerrar sesión, las señales que mandan otras instalaciones), no tienen a una persona que anotar.
- **Agentes**: cada llamada a una herramienta MCP anota la llave, la herramienta, sus argumentos (ocultos cuando parecen un secreto) y cómo terminó.
- **Una cadena por organización**: cada renglón lleva la huella del anterior. Un renglón cambiado o borrado en la base de datos rompe la cadena desde ahí, y `GET /api/bitacora/verificar` dice dónde.
- **Una punta firmada fuera de la base de datos** (encargo 119): cada hora, si la cadena avanzó, la plataforma firma su último renglón (su número y su huella) con su propia llave, la misma que [firma las imágenes](../environment/procedencia.md), y la guarda en el bucket del [archivo de registros](../reference/config.md#log-archive), en `bitacora/<organización>/punta.json`, con una por día al lado. La revisión compara la cadena con esa punta: el renglón firmado debe seguir ahí, con la misma huella. Así también se nota quien rehace toda la cadena de forma coherente, o quien borra sus últimos renglones. La plataforma nunca firma encima de una cadena rota, ni de una que ya no tiene su último renglón firmado: la evidencia se queda.

Cómo revisarla: la página **Bitácora**, la revisión **Bitácora** de la página Entorno, `GET /api/bitacora/verificar` y, para los agentes, `bitacora_verificar`. Dicen si la cadena está completa y coincide con su punta firmada, o desde qué renglón se rompió y por qué.

Lo que no cubre: las acciones de la última hora, hasta que se firme su punta; y a quien tiene el clúster (el kubeconfig, o root en un nodo), que puede leer la llave de firma de su Secret y firmar una cadena rehecha. Para guardar una copia fuera de su alcance también, copie `bitacora/` del bucket a un lugar donde no pueda escribir. Sin el archivo de registros (`LOG_ARCHIVE_ENDPOINT`) no se firma nada, y la página Entorno lo dice.

La leen los colaboradores y los administradores en la página **Bitácora**: si la cadena está completa, filtros por persona, acción o aplicación, y la exportación en JSONL de los renglones que se ven (`GET /api/bitacora`). Los invitados y los enlaces de demostración no.

## Trampas para agentes {#honeytokens}

Los agentes leen lo que les devuelven sus herramientas: la salida de un comando, un archivo, un registro. El sandbox los mantiene en su lugar, y las **trampas** (*honeytokens*) avisan cuando uno se salió de todos modos (decisión 276, a partir de [Containing AI agents with honeytokens](https://www.anthropic.com/research/honeytokens), de Anthropic). Son textos que solo están donde ningún agente tiene por qué mirar, así que un agente que ve una ya salió de su alcance.

- **Cada llamada a un modelo se revisa primero.** La puerta de la IA lee cada plática antes de que salga: la del agente de código (lo que devuelven sus comandos y los archivos que leyó), la del diagnosticador, la del estimador, todas. Si una trae una trampa, se corta antes de que el modelo la lea, así que el agente se detiene en cuanto la vio, la fuera a usar o no. El error repite la trampa, para que un agente que llamó a otro también se corte cuando lea ese error. El encargo del agente de código se devuelve como *detenido por seguridad*: se borra su sandbox y su trabajo sin terminar no se guarda en un commit. Suena la campana y la persona dueña de la plataforma recibe un correo.
- **Dónde están.** La plataforma guarda las suyas en un Secret del espacio de nombres de los sandbox, `rendimiento-builds/credenciales-respaldo`, que ningún sandbox, paso ni agente puede leer: los textos son sus llaves, vacías, que es lo que muestran `kubectl describe` y `get -o yaml`. Cada diez minutos el proceso de los agentes revisa que siga ahí y como estaba, y si no, lo vuelve a hacer.
- **Una llave de agente falsa** está con ellas. A quien la presente a la Ruta (`/mcp`) se le rechaza como a cualquier llave equivocada, y queda atrapado: esto alcanza también a los agentes de fuera de la plataforma, cuyas pláticas nunca pasan por ella.
- **Las de cada organización son suyas**, así que nadie puede usar una para detener a los agentes de otra; las de la plataforma cuentan para todas, porque están donde corren los sandbox de todas las organizaciones. Se rotan desde la página y nunca se muestran completas: solo sus primeros caracteres.
- **En Entorno → Ajustes**, en *Seguridad*, las personas administradoras ven que están activas, dónde están, la última revisión y las que se dispararon, y pueden **Probar el corte**: una plática con una trampa pasa por la misma revisión, nunca llega a un modelo y no cuesta nada, y la página dice cuánto tardó el corte. `TRAMPAS=off` las apaga.

Son una capa más, no el sandbox mismo. Un agente que va directo a una ruta que ya conoce, o que corre un script sin explorar antes, nunca ve una; tampoco se atrapa una trampa que el agente codifica antes de volver a leerla. En la repetición que hizo Anthropic de 1,294 escapes de sandbox débiles a propósito, habrían detenido el 93 %, sin falsas alarmas: solo un agente que ya salió de su alcance las ve.

## Validación en las orillas {#validation-at-the-edges}

`rendimiento.yaml` se valida antes de ejecutar cualquier cosa: los nombres son etiquetas DNS, las rutas no pueden salirse del repositorio, las anotaciones de la entrada se limitan a `nginx.ingress.kubernetes.io/*` y **se rechazan los fragmentos de código** (permiten configuración arbitraria de nginx), las direcciones de la red local deben ser privadas y se comprueban las referencias a secretos. El controlador rechaza espacios de nombres y nombres de host que no le pertenecen.

## Huecos conocidos {#known-gaps}

Estos son los puntos débiles, dichos con honestidad, más o menos en orden de importancia para una instalación con varios usuarios o pública:

1. **Las organizaciones son frontera en la API, todavía no debajo de ella.** Las personas tienen roles (invitado, colaborador, administrador) dentro de organizaciones, y cada aplicación pertenece a una. Una prueba llama cada ruta de la API como administradora de otra organización, con los nombres y números de la primera, y no encuentra nada de ella (`TestEveryRouteStaysInItsOrg`, que recorre las rutas tal como se registran, así que una ruta nueva también se revisa). Las herramientas MCP revisan la organización de la llave y sus aplicaciones. Una organización que no es la de la plataforma crea aplicaciones solo desde las instalaciones de GitHub que se le dieron (un operador, o su administrador al conectar la aplicación instalada en su propia cuenta de GitHub, cuyo usuario comprueba su inicio de sesión), y el servidor lo revisa en cada ruta que recibe una instalación ([Cuentas de GitHub](../guide/members.md#github-accounts)). Una aplicación puede tener su propia lista de quién entra, con una función por persona para esa aplicación ([Quién entra a una aplicación](../guide/members.md#who-enters-an-app)); una sola función decide la función de una persona en una aplicación (`store.AppAccess.Role`), cada ruta sobre una aplicación la consulta antes de revisar la función que pide, y una aplicación de cuya lista alguien queda fuera le responde *no existe*. Una segunda prueba recorre cada ruta como un miembro que quedó fuera de la lista de una aplicación y no encuentra nada de ella (`TestEveryRouteKeepsToTheAppsList`). Falta: en un clúster una sola cuenta de servicio maneja el espacio de nombres de cada aplicación, así que la frontera es el código de la plataforma, no Kubernetes; la frontera de red opcional solo limita qué espacios de nombres llegan a una aplicación ([Las organizaciones en el clúster](#organizations-in-the-cluster)). Eso hace falta antes de que desconocidos compartan un clúster. Vea [Convertirse en un proyecto de código abierto](../future/open-source.md).
2. **Permisos en todo el clúster** para la plataforma (para crear espacios de nombres para cualquier aplicación). Un modo más restringido le daría a cada aplicación un espacio de nombres creado de antemano por un administrador.
3. Demonios de BuildKit **privilegiados**.
4. **Registro en HTTP simple** en la red local.
5. **Los respaldos se quedan en el clúster.** Los volúmenes se respaldan cada noche en Garage, que corre en las mismas máquinas, así que los respaldos no sobrevivirían a perder todo el clúster. Una copia fuera de casa está en la hoja de ruta.
6. **La bitácora todavía no se envía fuera** (a un SIEM, o una copia fuera de la base de datos). Las acciones automáticas de la plataforma misma (una reversión tras una verificación fallida, Renovate) todavía no están en ella.
