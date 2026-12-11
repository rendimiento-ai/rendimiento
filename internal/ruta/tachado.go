package ruta

import (
	"encoding/json"

	"github.com/rendimiento-ai/rendimiento/internal/tachar"
)

// tacharSalida is a tool's answer with every line that looks like a
// secret struck out (tachar.Lineas), whatever field it is in (encargo
// 121): agents read secrets' names, never their values. The platform never
// reads a Secret's values for them, but one can still reach a log, an
// event or a message; this is the last door, so a new tool cannot forget
// it. An answer with nothing like a secret leaves as it was.
func tacharSalida[Out any](out Out) Out {
	b, err := json.Marshal(out)
	if err != nil || tachar.Lineas(string(b)) == string(b) {
		return out
	}
	var v any
	if json.Unmarshal(b, &v) != nil {
		return out
	}
	limpio, err := json.Marshal(tacharValor(v))
	if err != nil {
		return out
	}
	var o Out
	if json.Unmarshal(limpio, &o) != nil {
		return o // never the answer with the secret
	}
	return o
}

// tacharValor strikes out the secret-looking lines of every string in a
// decoded JSON value.
func tacharValor(v any) any {
	switch x := v.(type) {
	case string:
		return tachar.Lineas(x)
	case []any:
		for i := range x {
			x[i] = tacharValor(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = tacharValor(x[k])
		}
	}
	return v
}
