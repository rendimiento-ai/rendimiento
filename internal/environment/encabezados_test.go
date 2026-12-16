package environment

import (
	"strings"
	"testing"
)

func TestCheckEncabezados(t *testing.T) {
	c := &Checker{Config: Config{IngressClass: "nginx"}}
	if ch := c.checkEncabezados(); ch.Status != Warning || !strings.Contains(ch.Fix, "global-allowed-response-headers") || !strings.Contains(ch.Fix, "ENCABEZADOS_INGRESS=1") {
		t.Errorf("off with nginx: %s %q", ch.Status, ch.Fix)
	}
	c.Config.Encabezados = true
	if ch := c.checkEncabezados(); ch.Status != OK {
		t.Errorf("on: %s", ch.Status)
	}
	c.Config = Config{IngressClass: "traefik"}
	if ch := c.checkEncabezados(); !ch.Off {
		t.Errorf("another controller: %+v", ch)
	}
}
