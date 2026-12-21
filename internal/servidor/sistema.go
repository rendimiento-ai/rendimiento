package servidor

import (
	"context"
	"sort"
	"strings"
)

// ServicioSistema is a systemd service that runs on a server.
type ServicioSistema struct {
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion,omitempty"`
	// Estado is its sub-state: running, exited…
	Estado string `json:"estado"`
	// Paquete and Version are the system package its unit or program came
	// from, and the version installed (pendiente 348); empty when no
	// package has it (a unit someone wrote by hand) or the server has
	// neither dpkg nor rpm.
	Paquete string `json:"paquete,omitempty"`
	Version string `json:"version,omitempty"`
	// Fuente is the package's source package, as OSV names Debian's and
	// Ubuntu's, and Ecosistema the OSV ecosystem of the server's system
	// (Debian:12, Ubuntu:24.04:LTS); both empty where OSV has none.
	Fuente     string `json:"fuente,omitempty"`
	Ecosistema string `json:"ecosistema,omitempty"`
}

// propios are the services every Linux server runs by itself: they are not
// what someone put there to serve something.
var propios = map[string]bool{
	"cron": true, "crond": true, "dbus": true, "getty@tty1": true, "polkit": true, "rsyslog": true,
	"ssh": true, "sshd": true, "systemd-journald": true, "systemd-logind": true, "systemd-networkd": true,
	"systemd-resolved": true, "systemd-timesyncd": true, "systemd-udevd": true, "unattended-upgrades": true,
	"containerd": true, "docker": true, "networkd-dispatcher": true, "NetworkManager": true, "avahi-daemon": true,
	"chrony": true, "chronyd": true, "irqbalance": true, "multipathd": true, "udisks2": true, "upower": true,
	"accounts-daemon": true, "atd": true, "snapd": true, "wpa_supplicant": true, "ModemManager": true,
	"serial-getty@ttyS0": true, "user@1000": true, "fwupd": true, "packagekit": true, "thermald": true,
	"bluetooth": true, "triggerhappy": true, "dhcpcd": true, "systemd-userdbd": true, "rtkit-daemon": true,
}

// LeerServicios parses `systemctl list-units --type=service --no-legend
// --plain`: one service a line, its unit, load, active and sub states, and
// its description. The server's own services are left out.
func LeerServicios(salida string) []ServicioSistema {
	var out []ServicioSistema
	for _, l := range strings.Split(salida, "\n") {
		f := strings.Fields(strings.TrimLeft(l, "● "))
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") {
			continue
		}
		nombre := strings.TrimSuffix(f[0], ".service")
		if propios[nombre] || strings.HasPrefix(nombre, "user@") || strings.HasPrefix(nombre, "getty@") {
			continue
		}
		out = append(out, ServicioSistema{Nombre: nombre, Estado: f[3], Descripcion: strings.Join(f[4:], " ")})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nombre < out[j].Nombre })
	return out
}

// Servicios are the systemd services that run on the server named nombre,
// besides the server's own. A server without systemd has none.
func (cs *Clientes) Servicios(ctx context.Context, nombre string) ([]ServicioSistema, error) {
	c, err := cs.Conexion(ctx, nombre)
	if err != nil {
		return nil, err
	}
	out, err := c.Salida(ctx, "systemctl", "list-units", "--type=service", "--state=running", "--no-legend", "--plain", "--no-pager")
	if err != nil {
		return nil, nil // no systemd here
	}
	svcs := LeerServicios(out)
	if len(svcs) == 0 {
		return svcs, nil
	}
	// Their packages and versions: one more command, for all of them. A
	// server where it fails still shows its services, without versions.
	args := []string{"sh", "-c", scriptPaquetes, "rendimiento"}
	for _, s := range svcs {
		args = append(args, s.Nombre)
	}
	if out, err := c.Salida(ctx, args...); err == nil {
		LeerPaquetes(out, svcs)
	}
	return svcs, nil
}

// scriptPaquetes prints the server's system (a line "os", its ID,
// VERSION_ID and VERSION from os-release) and, for each service named in
// its arguments, the package its unit file or its program belongs to: a
// line "svc", the service, the package, its source package and its
// version. dpkg first, then rpm; a service no package has gets no line.
// It only reads.
const scriptPaquetes = `. /etc/os-release 2>/dev/null
printf 'os\t%s\t%s\t%s\n' "${ID:-}" "${VERSION_ID:-}" "${VERSION:-}"
for u in "$@"; do
  f=$(systemctl show -p FragmentPath --value "$u.service" 2>/dev/null)
  b=$(systemctl show -p ExecStart --value "$u.service" 2>/dev/null | sed -n 's/^{ path=\([^ ;]*\).*/\1/p' | head -n 1)
  for x in "$f" "$b"; do
    [ -n "$x" ] || continue
    l=
    if command -v dpkg-query >/dev/null 2>&1; then
      p=$(dpkg-query -S "$x" 2>/dev/null | grep -v '^diversion' | head -n 1 | cut -d: -f1 | cut -d, -f1)
      [ -n "$p" ] && l=$(dpkg-query -W -f='${Package}\t${source:Package}\t${Version}\n' "$p" 2>/dev/null | head -n 1)
    fi
    if [ -z "$l" ] && command -v rpm >/dev/null 2>&1; then
      l=$(rpm -qf --qf '%{NAME}\t\t%{VERSION}-%{RELEASE}\n' "$x" 2>/dev/null | grep -v 'not owned' | head -n 1)
    fi
    if [ -n "$l" ]; then printf 'svc\t%s\t%s\n' "$u" "$l"; break; fi
  done
done
`

// LeerPaquetes fills in svcs the packages scriptPaquetes printed: each
// service's package and version, and, on a system OSV knows (Debian,
// Ubuntu), its source package and ecosystem.
func LeerPaquetes(salida string, svcs []ServicioSistema) {
	eco := ""
	por := map[string]int{}
	for i, s := range svcs {
		por[s.Nombre] = i
	}
	for _, l := range strings.Split(salida, "\n") {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		switch {
		case f[0] == "os" && len(f) >= 4:
			eco = Ecosistema(f[1], f[2], f[3])
		case f[0] == "svc" && len(f) >= 5:
			i, ok := por[f[1]]
			if !ok || f[2] == "" || f[4] == "" {
				continue
			}
			s := &svcs[i]
			s.Paquete, s.Version = f[2], f[4]
			if eco != "" {
				s.Fuente, s.Ecosistema = f[3], eco
				if s.Fuente == "" {
					s.Fuente = f[2]
				}
			}
		}
	}
}

// Ecosistema is the OSV ecosystem of a system by its os-release (ID,
// VERSION_ID, VERSION): Debian:12, Ubuntu:24.04:LTS, Ubuntu:24.10; "" for
// one whose packages OSV does not name this way.
func Ecosistema(id, versionID, version string) string {
	switch id {
	case "debian":
		if v, _, _ := strings.Cut(versionID, "."); v != "" {
			return "Debian:" + v
		}
	case "ubuntu":
		if versionID == "" {
			return ""
		}
		if strings.Contains(version, "LTS") {
			return "Ubuntu:" + versionID + ":LTS"
		}
		return "Ubuntu:" + versionID
	}
	return ""
}
