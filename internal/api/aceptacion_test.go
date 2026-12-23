package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// How the person will know an encargo is done (Ruta 294): said when asking,
// changed while it is open, and looked at one by one; nine, a long one and a
// secret are refused.
func TestAceptacion(t *testing.T) {
	e := newEnv(t, false)
	me := e.session(t, "p0dxD")
	pide := func(path, body string, status int) store.Encargo {
		t.Helper()
		res, out := e.do(t, "POST", path, body, me, nil)
		if res.StatusCode != status {
			t.Fatalf("%s %s: %d %s", path, body, res.StatusCode, out)
		}
		var x store.Encargo
		_ = json.Unmarshal([]byte(out), &x)
		return x
	}
	x := pide("/api/encargos", `{"title":"Pagar con tarjeta","acceptance":["Puedo pagar"," ","Llega el recibo"]}`, http.StatusCreated)
	if len(x.Acceptance) != 2 || x.Acceptance[1].N != 2 || x.Acceptance[1].State != store.FraseNada {
		t.Fatalf("created with %+v", x.Acceptance)
	}
	path := fmt.Sprintf("/api/encargos/%d/aceptacion", x.ID)
	if x = pide(path+"/2/vista", `{"seen":true}`, http.StatusOK); x.Acceptance[1].State != store.FraseVista || x.Acceptance[1].SeenBy != "p0dxD" {
		t.Fatalf("looked at: %+v", x.Acceptance[1])
	}
	pide(path+"/9/vista", `{"seen":true}`, http.StatusConflict)
	if x = pide(path, `{"phrases":["Llega el recibo","Dice por qué falló"]}`, http.StatusOK); x.Acceptance[0].N != 2 || x.Acceptance[1].N != 3 {
		t.Fatalf("changed to %+v", x.Acceptance)
	}
	pide(path, `{"phrases":["1","2","3","4","5","6","7","8","9"]}`, http.StatusBadRequest)
	pide(path, `{"phrases":["`+strings.Repeat("a", 201)+`"]}`, http.StatusBadRequest)
	pide("/api/encargos", `{"title":"Otro","acceptance":["entra con ghp_abcdefghijklmnopqrstuvwxyz0123456789"]}`, http.StatusBadRequest)
}
