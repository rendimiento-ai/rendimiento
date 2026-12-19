package i18n

// catalog is Mexican Spanish (es-MX) for every message the platform makes
// with M, plus messages made elsewhere that people see (validation errors,
// problems, statuses). Formal (usted); technical terms in Spanish.
// Keys are the English formats; TestCatalog checks the two stay in step.
//
// The texts live in es_<theme>.go, one file per theme, so that branches about
// different things do not touch the same lines; es_general.go holds only what
// several themes say. Each file adds itself with textos: a new theme needs no
// list edited.
var catalog = map[string]string{}

// tema is one file's texts.
type tema struct {
	nombre string
	textos map[string]string
}

var (
	temas     []tema
	repetidas []repetida
)

// repetida is a format two themes translate.
type repetida struct{ formato, primero, segundo string }

// textos adds a theme's texts to the catalog. It runs while the package's
// variables initialize (var _ = textos(...)): Go initializes first the
// variables textos uses, whatever the order of the files, and finishes all of
// them before any init, and before any package that imports this one. So the
// catalog is whole before compile can read it, as long as no variable or init
// of this package translates.
//
// A format another theme already has keeps its first text and is noted:
// TestTemas fails on it, the platform keeps running.
func textos(nombre string, m map[string]string) bool {
	for en, es := range m {
		if _, ok := catalog[en]; ok {
			for _, t := range temas {
				if _, ok := t.textos[en]; ok {
					repetidas = append(repetidas, repetida{en, t.nombre, nombre})
					break
				}
			}
			continue
		}
		catalog[en] = es
	}
	temas = append(temas, tema{nombre, m})
	return true
}
