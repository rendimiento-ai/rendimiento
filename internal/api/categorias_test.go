package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

)

// Categories (Ruta 277) from the pages: an encargo is created with one, a
// person changes it, and the list keeps only a category's ("ninguna" for
// those without one); an entry of the Ruta the same, and an unknown
// category is refused everywhere.
func TestCategoriasEnLaAPI(t *testing.T) {
	e := newEnv(t, false)
	me := e.session(t, "p0dxD")
	ids := func(path string) []int64 {
		t.Helper()
		res, body := e.do(t, "GET", path, "", me, nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, res.StatusCode, body)
		}
		var list []struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatal(err)
		}
		out := []int64{}
		for _, x := range list {
			out = append(out, x.ID)
		}
		return out
	}
	crear := func(path, body string) int64 {
		t.Helper()
		res, out := e.do(t, "POST", path, body, me, nil)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("%s %s: %d %s", path, body, res.StatusCode, out)
		}
		var x struct {
			ID        int64  `json:"id"`
			Categoria string `json:"categoria"`
		}
		_ = json.Unmarshal([]byte(out), &x)
		return x.ID
	}

	seg := crear("/api/encargos", `{"title":"Quitar un secreto","categoria":"seguridad"}`)
	sin := crear("/api/encargos", `{"title":"Algo"}`)
	if res, body := e.do(t, "POST", "/api/encargos", `{"title":"Otro","categoria":"producto"}`, me, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown category on create: %d %s", res.StatusCode, body)
	}
	if got := ids("/api/encargos?categoria=seguridad"); len(got) != 1 || got[0] != seg {
		t.Errorf("seguridad: %v, want [%d]", got, seg)
	}
	if got := ids("/api/encargos?categoria=ninguna"); len(got) != 1 || got[0] != sin {
		t.Errorf("ninguna: %v, want [%d]", got, sin)
	}
	if res, body := e.do(t, "POST", fmt.Sprintf("/api/encargos/%d/categoria", sin), `{"categoria":"libro"}`, me, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("change: %d %s", res.StatusCode, body)
	}
	if got := ids("/api/encargos?categoria=libro"); len(got) != 1 || got[0] != sin {
		t.Errorf("libro after the change: %v", got)
	}
	if res, _ := e.do(t, "POST", fmt.Sprintf("/api/encargos/%d/categoria", sin), `{"categoria":"producto"}`, me, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown category on change: %d", res.StatusCode)
	}
	if res, _ := e.do(t, "GET", "/api/encargos?categoria=producto", "", me, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown category on the list: %d", res.StatusCode)
	}

	nota := crear("/api/ruta", `{"kind":"nota","title":"Una pantalla","tags":["cotija"]}`)
	libro := crear("/api/ruta", `{"kind":"nota","title":"El libro","categoria":"libro"}`)
	if got := ids("/api/ruta?categoria=interfaz"); len(got) != 1 || got[0] != nota {
		t.Errorf("interfaz, from its tag: %v, want [%d]", got, nota)
	}
	if res, body := e.do(t, "PUT", fmt.Sprintf("/api/ruta/%d", libro), `{"title":"El libro","categoria":""}`, me, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("clear: %d %s", res.StatusCode, body)
	}
	if got := ids("/api/ruta?categoria=" + SinCategoria); len(got) != 1 || got[0] != libro {
		t.Errorf("without one: %v, want [%d]", got, libro)
	}
	if res, _ := e.do(t, "POST", "/api/ruta", `{"kind":"nota","title":"X","categoria":"producto"}`, me, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown category on an entry: %d", res.StatusCode)
	}
}
