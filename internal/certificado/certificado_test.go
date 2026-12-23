package certificado

import (
	"testing"
	"time"
)

func TestNivel(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		dias      int
		k3s, otra string
	}{
		{300, Bien, Bien},
		{120, Bien, Bien},
		{119, Atencion, Bien},
		{100, Atencion, Bien},
		{90, Atencion, Bien},
		{89, Atencion, Atencion},
		{30, Atencion, Atencion},
		{29, Urgente, Urgente},
		{0, Urgente, Urgente},
		{-3, Urgente, Urgente},
	} {
		vence := now.Add(time.Duration(c.dias) * 24 * time.Hour)
		if d := Dias(vence, now); d != c.dias {
			t.Errorf("%d days read as %d", c.dias, d)
		}
		if k, o := Nivel(true, vence, now), Nivel(false, vence, now); k != c.k3s || o != c.otra {
			t.Errorf("%d days: k3s %q, others %q; want %q, %q", c.dias, k, o, c.k3s, c.otra)
		}
	}
}
