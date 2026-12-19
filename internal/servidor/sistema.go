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
	return LeerServicios(out), nil
}
