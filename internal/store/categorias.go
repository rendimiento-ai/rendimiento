package store

import (
	"errors"
	"strings"
)

// ErrCategoria is a category that is not one of Categorias.
var ErrCategoria = errors.New("unknown category")

// Categorias are the themes encargos and Ruta entries are sorted by (Ruta
// 277), in the order the pages show them. Each encargo or entry has at most
// one, its main theme ("" for none yet); free tags stay beside it. The list
// is fixed here, the same for every organization; the UI and the book name
// each one in both languages.
var Categorias = []string{
	CategoriaSeguridad,
	CategoriaInterfaz,
	CategoriaConfiabilidad,
	CategoriaVelocidad,
	CategoriaInfraestructura,
	CategoriaIntegracion,
	CategoriaAgentes,
	CategoriaLibro,
}

const (
	CategoriaSeguridad       = "seguridad"       // Seguridad: secrets, vulnerabilities, permissions, access
	CategoriaInterfaz        = "interfaz"        // Interfaz y experiencia: screens, design, accessibility
	CategoriaConfiabilidad   = "confiabilidad"   // Confiabilidad: failures, recovery, backups, correctness
	CategoriaVelocidad       = "velocidad"       // Velocidad y capacidad: how fast, how much, disk and caches
	CategoriaInfraestructura = "infraestructura" // Clúster e infraestructura: nodes, k3s, DNS, certificates, images
	CategoriaIntegracion     = "integracion"     // Pruebas e integración: CI, tests, the merge queue, GitOps
	CategoriaAgentes         = "agentes"         // Agentes e IA: agents, models, MCP, encargos
	CategoriaLibro           = "libro"           // Libro y documentación: the book, guides, manuals
)

// CategoriaValida says whether c is one of Categorias, or "" (none).
func CategoriaValida(c string) bool {
	if c == "" {
		return true
	}
	for _, x := range Categorias {
		if x == c {
			return true
		}
	}
	return false
}

// etiquetasCategoria is the category each well-known tag points to: an
// entry written without one takes it from its first tag found here (the
// first tag is usually its main theme). The migration that added the
// column sorted the entries already there with these same pairs
// (TestEtiquetasDeLaMigracion keeps the two lists alike).
var etiquetasCategoria = map[string]string{
	"seguridad": CategoriaSeguridad, "vulnerabilidad": CategoriaSeguridad, "vulnerabilidades": CategoriaSeguridad,
	"secretos": CategoriaSeguridad, "osv": CategoriaSeguridad, "permisos": CategoriaSeguridad, "sso": CategoriaSeguridad,
	"openbao": CategoriaSeguridad, "llaves": CategoriaSeguridad,

	"interfaz": CategoriaInterfaz, "diseño": CategoriaInterfaz, "cotija": CategoriaInterfaz, "accesibilidad": CategoriaInterfaz,
	"pantallas": CategoriaInterfaz, "móvil": CategoriaInterfaz, "usabilidad": CategoriaInterfaz,

	"falla-conocida": CategoriaConfiabilidad, "falla-posible": CategoriaConfiabilidad, "correctitud": CategoriaConfiabilidad,
	"respaldos": CategoriaConfiabilidad, "recuperacion": CategoriaConfiabilidad, "recuperación": CategoriaConfiabilidad,
	"a-ratos": CategoriaConfiabilidad, "inestable": CategoriaConfiabilidad,

	"velocidad": CategoriaVelocidad, "desempeño": CategoriaVelocidad, "capacidad": CategoriaVelocidad, "disco": CategoriaVelocidad,
	"cachés": CategoriaVelocidad, "caché": CategoriaVelocidad, "carga": CategoriaVelocidad,

	"k3s": CategoriaInfraestructura, "entorno": CategoriaInfraestructura, "clúster": CategoriaInfraestructura,
	"dns": CategoriaInfraestructura, "nodos": CategoriaInfraestructura, "certificados": CategoriaInfraestructura,
	"imágenes": CategoriaInfraestructura, "espejos": CategoriaInfraestructura, "longhorn": CategoriaInfraestructura,

	"ci": CategoriaIntegracion, "pruebas": CategoriaIntegracion, "integración": CategoriaIntegracion,
	"cola-de-integracion": CategoriaIntegracion, "gitops": CategoriaIntegracion, "ramas": CategoriaIntegracion,
	"renovate": CategoriaIntegracion, "en-seco": CategoriaIntegracion, "fusion-automatica": CategoriaIntegracion,

	"ia": CategoriaAgentes, "agentes": CategoriaAgentes, "mcp": CategoriaAgentes, "platica": CategoriaAgentes,

	"libro": CategoriaLibro, "documentación": CategoriaLibro, "docs": CategoriaLibro,
}

// CategoriaDeEtiquetas is the category of an entry's first tag that names
// one, or "".
func CategoriaDeEtiquetas(tags []string) string {
	for _, t := range tags {
		if c, ok := etiquetasCategoria[strings.ToLower(strings.TrimSpace(t))]; ok {
			return c
		}
	}
	return ""
}
