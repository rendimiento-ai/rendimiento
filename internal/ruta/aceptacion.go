package ruta

import (
	"fmt"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// FraseOut is one thing the person wrote to know the encargo is done, as
// agents see it.
type FraseOut struct {
	N      int    `json:"n"`
	Frase  string `json:"frase"`
	Estado string `json:"estado"`
	// Marca goes in the name of the test that proves it.
	Marca     string `json:"marca"`
	Prueba    string `json:"prueba,omitempty"`
	Ejecucion int64  `json:"ejecucion,omitempty"`
	AMano     string `json:"a_mano,omitempty"`
}

// AManoIn is a phrase no test can prove.
type AManoIn struct {
	Frase  int    `json:"frase" jsonschema:"el número de la frase (n)"`
	Motivo string `json:"motivo" jsonschema:"por qué ninguna prueba la comprueba, y qué debe mirar la persona"`
}

var estadosFrase = map[string]string{
	store.FrasePaso: "pasó en la copia", store.FraseFallo: "no pasó en la copia", store.FraseInesta: "falló y pasó al repetirla",
	store.FraseOtraVez: "la copia tiene un commit más nuevo, sin resultado todavía", store.FrasePersona: "la ve la persona",
	store.FraseVista: "la persona ya la vio", store.FraseNada: "sin prueba",
}

const comoProbarlo = "Escriba una prueba por frase en las pruebas propias de la aplicación (tests: en su rendimiento.yaml), con su «marca» en el nombre, y que compruebe lo que dice la frase, no menos. " +
	"rendimiento las corre en la copia de su rama y pone el resultado junto a cada frase. No cambie las frases: son de la persona. " +
	"Si ninguna prueba puede comprobar una, o la aplicación no tiene pruebas propias o copias, dígalo en a_mano al entregar."

// aceptacionOut are an encargo's phrases, and how to prove them while it is
// open.
func aceptacionOut(e store.Encargo) ([]FraseOut, string) {
	if len(e.Acceptance) == 0 {
		return nil, ""
	}
	out := make([]FraseOut, len(e.Acceptance))
	for i, f := range e.Acceptance {
		out[i] = FraseOut{N: f.N, Frase: f.Text, Estado: estadosFrase[f.State], Marca: pruebas.Marca(e.ID, f.N), Prueba: f.Test, Ejecucion: f.RunID, AMano: f.ByHand}
	}
	if e.Status == store.EncargoReviewed || e.Status == store.EncargoCancelled {
		return out, ""
	}
	return out, comoProbarlo
}

// frasesAMano checks the phrases an agent leaves to the person: each is the
// encargo's, with why.
func frasesAMano(e store.Encargo, in []AManoIn) (map[int]string, error) {
	out := map[int]string{}
	for _, a := range in {
		why := strings.TrimSpace(a.Motivo)
		hay := false
		for _, f := range e.Acceptance {
			hay = hay || f.N == a.Frase
		}
		switch {
		case !hay:
			return nil, fmt.Errorf("el encargo %d no tiene la frase %d: use el n de aceptacion", e.ID, a.Frase)
		case why == "" || len([]rune(why)) > 500:
			return nil, fmt.Errorf("diga por qué ninguna prueba comprueba la frase %d, y qué debe mirar la persona (hasta 500 caracteres)", a.Frase)
		case LooksSecret(why):
			return nil, errSecret
		}
		out[a.Frase] = why
	}
	return out, nil
}
