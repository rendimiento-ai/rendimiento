package ruta

import (
	"strings"
	"testing"
)

// Agents write and search by category (Ruta 277): ruta_anotar keeps one,
// ruta_actualizar changes or clears it, ruta_buscar keeps one category's
// ("ninguna" for those without one), and an unknown category is refused
// with the list.
func TestRutaCategorias(t *testing.T) {
	m, url, tokens := setup(t)
	s, err := connect(t, url, tokens["escritor"])
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, msg := call(t, s, "cargo_tomar", map[string]any{"proposito": "categorías"}); msg != "" {
		t.Fatal(msg)
	}
	out, msg := call(t, s, "ruta_anotar", map[string]any{"tipo": "nota", "titulo": "Llaves", "cuerpo": "y", "categoria": "seguridad"})
	if msg != "" || out["categoria"] != "seguridad" {
		t.Fatalf("anotar: %v %s", out, msg)
	}
	if _, msg := call(t, s, "ruta_anotar", map[string]any{"tipo": "nota", "titulo": "Otra", "cuerpo": "y"}); msg != "" {
		t.Fatal(msg)
	}
	if _, msg := call(t, s, "ruta_anotar", map[string]any{"tipo": "nota", "titulo": "x", "cuerpo": "y", "categoria": "producto"}); !strings.Contains(msg, "categoría desconocida") || !strings.Contains(msg, "libro") {
		t.Errorf("unknown category: %q", msg)
	}
	titulos := func(cat string) []string {
		t.Helper()
		out, msg := call(t, s, "ruta_buscar", map[string]any{"categoria": cat})
		if msg != "" {
			t.Fatal(msg)
		}
		var got []string
		for _, e := range out["entradas"].([]any) {
			got = append(got, e.(map[string]any)["titulo"].(string))
		}
		return got
	}
	if got := titulos("seguridad"); len(got) != 1 || got[0] != "Llaves" {
		t.Errorf("seguridad: %v", got)
	}
	if got := titulos("ninguna"); len(got) != 1 || got[0] != "Otra" {
		t.Errorf("ninguna: %v", got)
	}
	if _, msg := call(t, s, "ruta_actualizar", map[string]any{"id": 1, "categoria": ""}); msg != "" || m.entries[0].Categoria != "" {
		t.Errorf("cleared: %q %q", msg, m.entries[0].Categoria)
	}
	if _, msg := call(t, s, "ruta_actualizar", map[string]any{"id": 2, "categoria": "Libro"}); msg != "" || m.entries[1].Categoria != "libro" {
		t.Errorf("changed: %q %q", msg, m.entries[1].Categoria)
	}
}
