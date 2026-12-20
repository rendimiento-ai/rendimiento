package servidor

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The script runs as it would on a server: a fake systemctl says where
// each service's unit and program are, and this machine's dpkg says whose
// they are. Skipped where there is no dpkg (pendiente 348).
func TestScriptPaquetes(t *testing.T) {
	sed, err := exec.LookPath("sed")
	if err != nil {
		t.Skip("no sed")
	}
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		t.Skip("no dpkg here")
	}
	if real, err := filepath.EvalSymlinks(sed); err == nil {
		sed = real
	}
	if out, err := exec.Command("dpkg-query", "-S", sed).Output(); err != nil || len(out) == 0 {
		t.Skipf("dpkg does not know %s", sed)
	}
	dir := t.TempDir()
	fake := `#!/bin/sh
# systemctl show -p <prop> --value <unit>
case "$3:$5" in
  FragmentPath:editor.service) echo /etc/systemd/system/editor.service ;;
  ExecStart:editor.service) echo "{ path=` + sed + ` ; argv[]=` + sed + ` -n p ; ignore_errors=no ; start_time=[n/a] ; pid=0 }" ;;
  FragmentPath:a-mano.service) echo /etc/systemd/system/a-mano.service ;;
  ExecStart:a-mano.service) echo "{ path=/opt/a-mano/bin/servir ; argv[]=/opt/a-mano/bin/servir }" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-c", scriptPaquetes, "rendimiento", "editor", "a-mano")
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	svcs := []ServicioSistema{{Nombre: "a-mano"}, {Nombre: "editor"}}
	LeerPaquetes(string(out), svcs)
	if svcs[0].Paquete != "" || svcs[0].Version != "" {
		t.Fatalf("a service no package has got one: %+v\n%s", svcs[0], out)
	}
	if svcs[1].Paquete != "sed" || svcs[1].Version == "" {
		t.Fatalf("the service's program is sed's: %+v\n%s", svcs[1], out)
	}
	t.Logf("%s", out)
}
