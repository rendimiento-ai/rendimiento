# Servidores propios

Un ambiente antes de producción puede correr en una máquina propia de la casa, un servidor con Docker, en lugar de donde la plataforma corre sus aplicaciones. rendimiento llega a él por SSH y corre ahí el ambiente como contenedores, igual que en una computadora: una versión nueva arranca junto a la que corre, y la anterior se va solo cuando la nueva responde; su base de datos y su caché son contenedores propios; volver a una versión anterior funciona como en cualquier otro lado. Nada sale de su red.

Este es el séptimo de siete pasos de la [configuración en git](gitops.md).

## Preparar un servidor {#preparing-a-server}

1. **Docker.** Instale Docker en el servidor y haga un usuario para rendimiento que pueda usarlo, por ejemplo `sudo useradd -m -G docker deploy`. Ese usuario no necesita nada más: ni `sudo`.
2. **SSH.** El servidor SSH de la máquina debe dejar entrar a ese usuario con una llave y permitir el reenvío de TCP (`AllowTcpForwarding yes`, lo predeterminado de OpenSSH): rendimiento lo usa para revisar los servicios y encontrar puertos libres, y nunca abre un puerto hacia fuera.
3. **Agréguelo en rendimiento.** En **Infraestructura → Red y servicios** (en una sola computadora, en **Entorno**), en **Servidores propios**, oprima **Agregar un servidor**: un nombre que usarán los ambientes (`casa`), su dirección en su red (`nas.example.lan` o una IP), su puerto SSH y el usuario. rendimiento hace ahí una llave SSH para él.
4. **Ponga la llave en el servidor.** Abra **Su llave pública** y agregue esa línea a `~/.ssh/authorized_keys` del usuario en el servidor. La mitad privada de la llave nunca sale de rendimiento: se guarda sellada en el almacén de secretos y nunca se escribe en git, en la Ruta ni en la página.
5. **Confirme su huella.** Oprima **Probar la conexión**. La primera vez, rendimiento no hace nada en el servidor: muestra la huella que presentó el servidor y le pide compararla con la que muestra el propio servidor, con `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` en él. Oprima **Son iguales: confirmarla** solo si las dos coinciden. A partir de ahí el botón dice qué Docker responde.

Los servidores necesitan el almacén sellado de secretos, donde se guardan sus llaves: en una computadora siempre está; en un clúster, defina `SECRETS_KEY_FILE`. Sin él, la sección lo dice y no ofrece el formulario.

En un clúster instalado con el chart de Helm, haga un Secret con una llave nueva y nómbrelo en `secretsKey.existingSecret`; el chart lo monta en cada servicio y define `SECRETS_KEY_FILE`:

```sh
kubectl -n rendimiento create secret generic rendimiento-llave-secretos \
  --from-literal=llave="$(head -c32 /dev/urandom | base64)"
helm upgrade rendimiento ./chart/rendimiento -n rendimiento --reuse-values \
  --set secretsKey.existingSecret=rendimiento-llave-secretos
```

Con los manifiestos de `deploy/`, agregue lo mismo a cada Deployment desde su overlay: un volumen de ese Secret, montado de solo lectura en `/etc/rendimiento/llave-secretos`, y `SECRETS_KEY_FILE=/etc/rendimiento/llave-secretos/llave`. Guarde una copia de la llave aparte de los respaldos de la base de datos: sin ella nada sellado se abre.

Encenderlo en un clúster que ya corre cambia dónde guarda la plataforma sus propios secretos, no solo las llaves de los servidores: las credenciales de la aplicación de GitHub, las llaves de IA y los secretos de las forjas y de los proveedores de inicio de sesión se leen entonces del almacén sellado, y los que eran Secrets de Kubernetes no se pasan. Cuente con capturarlos otra vez (la aplicación de GitHub desde **/setup**) antes de encenderlo.

## Su huella {#its-fingerprint}

rendimiento confía en la identidad de un servidor desde el primer uso: usted confirma su huella la primera vez, y a partir de ahí se rechaza un servidor que responda con otra. No corre nada en él, la tarjeta del ambiente dice que el despliegue falló y por qué, y **Probar la conexión** muestra la huella anterior y la nueva con un aviso. Una huella que cambia es lo que se ve cuando se reinstala un servidor, y también cuando hay alguien en medio: solo una persona que pueda ver el servidor sabe cuál es. Una vez que la comparó, **Son iguales: confirmar la nueva** la guarda.

Cambiar la dirección o el puerto de un servidor olvida su huella confirmada: puede ser otra máquina. Cada confirmación queda en la [bitácora](../architecture/security.md#the-bitacora), con quién confirmó qué huella.

## Correr un ambiente ahí {#running-an-environment-there}

En el `rendimiento.yaml` de la aplicación, el ambiente nombra el servidor:

```yaml
environments:
  - name: pruebas
    server: casa
  - produccion
```

La siguiente versión que llegue a `pruebas` corre en `casa`. Si antes corría en otro lado, rendimiento la quita de ahí para que no corran dos copias; y si un ambiente deja de nombrar un servidor, regresa a donde la plataforma corre sus aplicaciones y deja el servidor. Producción siempre corre donde la plataforma corre sus aplicaciones.

Con [Espejo o Git manda](gitops.md), el `destino.yaml` del ambiente lo dice:

```yaml
# ambientes/pruebas/destino.yaml
tipo: servidor
servidor: casa
```

Sus contenedores leen los secretos propios del ambiente (`X-pruebas` por cada secreto `X`) de donde la plataforma los guarda: en una computadora, el almacén sellado; en un clúster, los Secrets de la aplicación, o, con [OpenBao](../architecture/security.md#openbao), primero OpenBao, en la misma ruta que lee un ambiente en el clúster (`<montaje>/<prefijo>/<app>/X-pruebas`), y el Secret de la aplicación solo donde OpenBao no tiene ninguno. rendimiento se los pasa a los contenedores al arrancarlos; nunca van a git.

De forma predeterminada, los servicios del ambiente escuchan solo en `127.0.0.1` del servidor, y rendimiento llega a ellos por la conexión SSH. Marque **Llegar a los ambientes desde mi red** en el servidor para publicarlos también en la dirección del propio servidor: la tarjeta del ambiente muestra entonces su dirección, `http://<servidor>:<puerto>/`.

## Lo que corre ahí {#what-runs-there}

Bajo los ambientes de la aplicación, [Lo que corre ahí](gitops.md#what-runs-there) lee cada servidor donde corre un ambiente: los contenedores que no son de ningún proyecto, con **Describirlo en el proyecto**, que abre la solicitud de cambios que lo agrega a `rendimiento.yaml` con su imagen y su puerto (los valores de sus variables quedan fuera), y los servicios de systemd del servidor aparte de los suyos (`ssh`, `cron`, `docker` y similares), que se muestran, porque `rendimiento.yaml` no puede describirlos. Las imágenes de esos contenedores se consultan en [OSV](seguridad.md) con las demás.

Cada servicio muestra el paquete del sistema de donde vienen su unidad o su programa y la versión instalada, que se leen con `dpkg` o `rpm` (rendimiento solo lee; no instala nada). En Debian y Ubuntu esos paquetes también se consultan en OSV, por su paquete fuente y la versión del sistema (`Debian:12`, `Ubuntu:24.04:LTS`), y sus avisos piden atención como los de una imagen. En otro sistema, o donde el espejo de la casa no tiene avisos de esa versión, la página dice que no se revisaron. Una unidad que alguien escribió a mano no es de ningún paquete y no muestra versión.

## Lo que todavía no hace {#what-it-does-not-do-yet}

- Producción corre donde la plataforma corre sus aplicaciones; solo los ambientes antes de producción van a un servidor.
- Las tareas de despliegue y las pruebas en el navegador corren solo en producción, como en todo ambiente.
- Un dominio (`domain:`) no se dirige a un servidor: llegue al ambiente en la dirección del servidor.

## Desde la API {#from-the-api}

`GET /api/servidores` los lista, `POST /api/servidores` agrega uno (`{"nombre", "host", "puerto", "usuario", "publicar"}`), `POST /api/servidores/{nombre}/probar` lo prueba, `POST /api/servidores/{nombre}/huella` con `{"huella": "SHA256:…"}` confirma la huella que presenta el servidor en ese momento, `GET /api/servidores/{nombre}/corre` lee lo que corre ahí, y `DELETE /api/servidores/{nombre}` olvida uno que ningún ambiente nombra (lo que corre en él se queda). Todas son para los administradores de la plataforma.
