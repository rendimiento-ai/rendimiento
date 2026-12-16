package externos

import (
	"context"
	"testing"
)

// OpenBao is a row only where it is set up (encargo 175): for the rest the
// list is as it was.
func TestListaOpenBao(t *testing.T) {
	r := resolver{"openbao.openbao": {"10.43.9.9"}}
	if _, ok := porID(Lista(context.Background(), casa(), r))["openbao"]; ok {
		t.Fatal("an OpenBao row without OPENBAO_ADDR")
	}
	e := casa()
	e.OpenBao = "https://openbao.openbao:8200"
	d, ok := porID(Lista(context.Background(), e, r))["openbao"]
	if !ok || d.Estado != Local || d.Host != "openbao.openbao" || d.Variable != "OPENBAO_ADDR" || d.Libro == "" {
		t.Fatalf("openbao = %+v (present %v)", d, ok)
	}
}
