package imagen

import (
	"regexp"
	"strconv"
	"strings"
)

// Base is an image a Dockerfile starts from or copies out of, the
// architecture the build needs of it, and the line that names it.
type Base struct {
	Imagen string
	Arch   string
	Linea  int
}

// etapa is a stage of a Dockerfile: the image or the stage it is FROM, and
// the others it copies out of or mounts.
type etapa struct {
	nombre string
	de     fuente
	copia  []fuente
}

// fuente is where a stage takes files from: an earlier stage (its index),
// or an image (-1). A name the reader could not work out has neither.
type fuente struct {
	etapa int
	base  Base
}

var (
	variable = regexp.MustCompile(`\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-+])([^}]*))?\})`)
	heredoc  = regexp.MustCompile(`<<-?\s*["']?([A-Za-z_][A-Za-z0-9_]*)["']?`)
	montaje  = regexp.MustCompile(`--mount=(\S+)`)
	escape   = regexp.MustCompile("(?i)^#\\s*escape\\s*=\\s*(\\S)")
	digitos  = regexp.MustCompile(`^\d+$`)
)

// Bases are the images a build of dockerfile for linux/arch needs, each
// once, in the order the file names them. args are its build args. What it
// cannot know (a variable with no value) is left out, and so are the
// stages the last one does not use, which BuildKit never builds: a base
// listed here is one the build does ask for.
func Bases(dockerfile string, args map[string]string, arch string) []Base {
	etapas := leerEtapas(dockerfile, args, arch)
	if len(etapas) == 0 {
		return nil
	}
	usa := make([]bool, len(etapas))
	var marcar func(int)
	marcar = func(i int) {
		if usa[i] {
			return
		}
		usa[i] = true
		for _, f := range append([]fuente{etapas[i].de}, etapas[i].copia...) {
			if f.etapa >= 0 {
				marcar(f.etapa)
			}
		}
	}
	marcar(len(etapas) - 1)
	var out []Base
	visto := map[string]bool{}
	for i, e := range etapas {
		if !usa[i] {
			continue
		}
		for _, f := range append([]fuente{e.de}, e.copia...) {
			clave := f.base.Arch + " " + f.base.Imagen
			if f.etapa >= 0 || f.base.Imagen == "" || f.base.Imagen == "scratch" || visto[clave] {
				continue
			}
			visto[clave] = true
			out = append(out, f.base)
		}
	}
	return out
}

func leerEtapas(dockerfile string, args map[string]string, arch string) []etapa {
	// The variables a FROM may use: the ones BuildKit gives, and the ARG
	// lines above the first FROM.
	vars := map[string]string{
		"BUILDPLATFORM": "linux/" + arch, "BUILDOS": "linux", "BUILDARCH": arch, "BUILDVARIANT": "",
		"TARGETPLATFORM": "linux/" + arch, "TARGETOS": "linux", "TARGETARCH": arch, "TARGETVARIANT": "",
	}
	var etapas []etapa
	de := func(nombre, arch string, linea int) fuente {
		for i := len(etapas) - 1; i >= 0; i-- {
			if etapas[i].nombre != "" && strings.EqualFold(etapas[i].nombre, nombre) {
				return fuente{etapa: i}
			}
		}
		return fuente{etapa: -1, base: Base{Imagen: nombre, Arch: arch, Linea: linea}}
	}
	for _, in := range instrucciones(dockerfile) {
		palabras := strings.Fields(in.texto)
		if len(palabras) < 2 {
			continue
		}
		switch strings.ToUpper(palabras[0]) {
		case "ARG":
			if len(etapas) > 0 {
				continue // a stage's own: a FROM does not see it
			}
			for _, a := range palabras[1:] {
				nombre, valor, con := strings.Cut(a, "=")
				if v, ok := args[nombre]; ok {
					vars[nombre] = v
				} else if con {
					if v, ok := expandir(strings.Trim(valor, `"'`), vars); ok {
						vars[nombre] = v
					}
				}
			}
		case "FROM":
			e := etapa{de: fuente{etapa: -1}}
			resto, para, sabe := palabras[1:], arch, true
			for len(resto) > 0 && strings.HasPrefix(resto[0], "--") {
				if p, ok := strings.CutPrefix(resto[0], "--platform="); ok {
					para, sabe = "", false
					if p, ok = expandir(p, vars); ok {
						partes := strings.Split(p, "/")
						if len(partes) > 1 && partes[0] == "linux" {
							para, sabe = partes[1], true
						}
					}
				}
				resto = resto[1:]
			}
			if len(resto) == 0 {
				continue
			}
			if len(resto) == 3 && strings.EqualFold(resto[1], "AS") {
				e.nombre = resto[2]
			}
			if nombre, ok := expandir(strings.Trim(resto[0], `"'`), vars); ok && nombre != "" {
				if f := de(nombre, para, in.linea); f.etapa >= 0 || sabe {
					e.de = f
				}
			}
			etapas = append(etapas, e)
		case "COPY", "ADD", "RUN":
			if len(etapas) == 0 {
				continue
			}
			yo := &etapas[len(etapas)-1]
			for _, nombre := range desdes(palabras) {
				f := fuente{etapa: -1}
				if digitos.MatchString(nombre) {
					n, err := strconv.Atoi(nombre)
					if err != nil || n >= len(etapas)-1 {
						continue
					}
					f.etapa = n
				} else {
					f = de(nombre, arch, in.linea)
				}
				yo.copia = append(yo.copia, f)
			}
		}
	}
	return etapas
}

// desdes are the stages or images an instruction takes files from:
// COPY --from=, and the from= of RUN --mount=. A name with a variable is
// left out.
func desdes(palabras []string) []string {
	var out []string
	for _, p := range palabras[1:] {
		if !strings.HasPrefix(p, "--") {
			break // its flags come first
		}
		if v, ok := strings.CutPrefix(p, "--from="); ok {
			out = append(out, v)
		} else if m := montaje.FindStringSubmatch(p); m != nil {
			for _, par := range strings.Split(m[1], ",") {
				if v, ok := strings.CutPrefix(par, "from="); ok {
					out = append(out, v)
				}
			}
		}
	}
	limpios := out[:0]
	for _, v := range out {
		if v = strings.Trim(v, `"'`); v != "" && !strings.Contains(v, "$") {
			limpios = append(limpios, v)
		}
	}
	return limpios
}

// expandir puts the variables' values in s; false when one has none.
func expandir(s string, vars map[string]string) (string, bool) {
	ok := true
	out := variable.ReplaceAllStringFunc(s, func(m string) string {
		g := variable.FindStringSubmatch(m)
		nombre := g[1] + g[2]
		v, tiene := vars[nombre]
		if strings.HasPrefix(g[3], ":") {
			tiene = tiene && v != ""
		}
		switch {
		case strings.HasSuffix(g[3], "-") && !tiene:
			return g[4]
		case strings.HasSuffix(g[3], "+"):
			if tiene {
				return g[4]
			}
			return ""
		case !tiene && g[3] == "":
			ok = false
		}
		return v
	})
	return out, ok && !strings.Contains(out, "$")
}

type instruccion struct {
	texto string
	linea int
}

// instrucciones are a Dockerfile's instructions, each in one line: without
// comments, with its continued lines joined, and without the text of its
// heredocs (where a line may start with FROM and be no instruction).
func instrucciones(dockerfile string) []instruccion {
	seguir := `\`
	var out []instruccion
	var actual strings.Builder
	empieza, cabeza := 0, true
	lineas := strings.Split(strings.ReplaceAll(dockerfile, "\r\n", "\n"), "\n")
	for i := 0; i < len(lineas); i++ {
		l := strings.TrimSpace(lineas[i])
		if strings.HasPrefix(l, "#") {
			if m := escape.FindStringSubmatch(l); m != nil && cabeza {
				seguir = m[1]
			}
			continue
		}
		cabeza = false
		if l == "" {
			continue
		}
		if actual.Len() == 0 {
			empieza = i + 1
		}
		if t, ok := strings.CutSuffix(l, seguir); ok {
			actual.WriteString(t + " ")
			continue
		}
		actual.WriteString(l)
		texto := actual.String()
		actual.Reset()
		out = append(out, instruccion{texto: texto, linea: empieza})
		switch strings.ToUpper(strings.Fields(texto)[0]) {
		case "RUN", "COPY", "ADD":
			for _, m := range heredoc.FindAllStringSubmatch(texto, -1) {
				fin := i + 1
				for fin < len(lineas) && strings.TrimSpace(lineas[fin]) != m[1] {
					fin++
				}
				if fin < len(lineas) { // «<<X» with no end is not a heredoc
					i = fin
				}
			}
		}
	}
	if actual.Len() > 0 {
		out = append(out, instruccion{texto: actual.String(), linea: empieza})
	}
	return out
}
