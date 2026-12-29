package agentes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/explora"
	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// guardaExplora keeps one exploration in memory.
type guardaExplora struct {
	app             store.App
	pasos           []string
	hallazgos       []store.ExploracionHallazgo
	estado, fin     string
	nota            string
	funciono, falto []string
	gasto           int64
	parar           bool
}

func (g *guardaExplora) GetAppByID(context.Context, int64) (*store.App, error) { return &g.app, nil }
func (g *guardaExplora) TomarExploracion(context.Context) (*store.Exploracion, error) {
	return nil, store.ErrNotFound
}
func (g *guardaExplora) SoltarExploraciones(context.Context, string) error { return nil }
func (g *guardaExplora) ExploracionEn(context.Context, int64, int64, string) error {
	return nil
}
func (g *guardaExplora) ExploracionGasto(_ context.Context, _, micros int64) (bool, error) {
	g.gasto = micros
	return g.parar, nil
}
func (g *guardaExplora) ExploracionHizo(_ context.Context, _ int64, tipo, texto string) error {
	g.pasos = append(g.pasos, tipo+": "+texto)
	return nil
}
func (g *guardaExplora) ExploracionHallo(_ context.Context, _ int64, h store.ExploracionHallazgo) error {
	g.hallazgos = append(g.hallazgos, h)
	return nil
}
func (g *guardaExplora) ExploracionAcabo(_ context.Context, _ int64, estado, fin, nota string, funciono, falto []string) error {
	g.estado, g.fin, g.nota, g.funciono, g.falto = estado, fin, nota, funciono, falto
	return nil
}

// tiendaFalsa is a browser on a shop whose total goes below zero.
type tiendaFalsa struct {
	hechas []explora.Action
	largo  int // of each page
}

func (t *tiendaFalsa) Do(_ context.Context, a explora.Action) (explora.Page, error) {
	t.hechas = append(t.hechas, a)
	p := explora.Page{Device: "computer", Path: "/", Title: "Tienda", Text: "[1] number field\n[2] button\n" + strings.Repeat("x", t.largo), Picture: []byte{0xff, 0xd8}}
	if a.Action == "press" {
		p.Path = "/carrito"
	}
	return p, nil
}

// modeloFalso answers what turno says, and charges what it is asked to.
type modeloFalso struct {
	turno func(n int, req ia.ToolRequest) []ia.ToolCall
	costo func(req ia.ToolRequest) int64
	n     int
	req   ia.ToolRequest
}

func (m *modeloFalso) CompleteTools(_ context.Context, _ int64, source string, req ia.ToolRequest) (ia.ToolResponse, error) {
	if source != ExploraSource {
		return ia.ToolResponse{}, fmt.Errorf("signed %q", source)
	}
	m.n++
	m.req = req
	res := ia.ToolResponse{Content: json.RawMessage(`[]`), Calls: m.turno(m.n, req), Stop: "tool_use"}
	res.CostMicros = 1000
	if m.costo != nil {
		res.CostMicros = m.costo(req)
	}
	return res, nil
}

func llama(name, input string) ia.ToolCall {
	return ia.ToolCall{ID: name, Name: name, Input: json.RawMessage(input)}
}

func explorar(t *testing.T, g *guardaExplora, m *modeloFalso, b *tiendaFalsa, tope int64, vigente func() bool) {
	t.Helper()
	cerro := false
	x := &Explorador{Store: g, Model: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Abrir: func(context.Context, *store.App, int, time.Duration) (*CopiaAbierta, error) {
			return &CopiaAbierta{Browser: b, Run: 1, SHA: "a", Cuentas: []string{"TEST_USER"}, Cerrar: func() { cerro = true },
				Vigente: func(context.Context) bool { return vigente == nil || vigente() }}, nil
		}}
	x.Do(context.Background(), &store.Exploracion{ID: 1, Pull: 4, Objetivo: "Comprar con cantidades raras", Minutos: 10, TopeMicros: tope, Idioma: "es"})
	if !cerro {
		t.Error("the browser stayed open")
	}
}

const negativo = `{"severity":"serious","kind":"wrong numbers","title":"El total sale negativo","what":"Acepta menos dos.","steps":["Ponga -2","Mire el total"],"times":%d}`

// It does what the model asks in the copy, keeps each step and finding, and
// a finding seen once waits to be confirmed, whatever the model says.
func TestExplorador(t *testing.T) {
	g, b := &guardaExplora{}, &tiendaFalsa{}
	m := &modeloFalso{turno: func(n int, req ia.ToolRequest) []ia.ToolCall {
		switch n {
		case 1:
			if s := string(req.Turns[0].Content); !strings.Contains(s, "{{TEST_USER}}") || !strings.Contains(s, "cantidades raras") {
				t.Errorf("the first message: %s", s)
			}
			// The press changes the page: the numbers of the last fill are old.
			return []ia.ToolCall{llama("fill", `{"ref":1,"text":"-2","note":"Pone -2"}`), llama("press", `{"ref":2,"note":"Actualiza"}`), llama("fill", `{"ref":1,"text":"3","note":"Pone 3"}`)}
		case 2:
			if s := string(req.Turns[len(req.Turns)-1].Content); !strings.Contains(s, "the page changed") {
				t.Errorf("it used an old number: %s", s)
			}
			return []ia.ToolCall{llama("report", fmt.Sprintf(negativo, 1)), llama("report", fmt.Sprintf(negativo, 2)), llama("shell", `{}`)}
		}
		return []ia.ToolCall{llama("finish", `{"worked":["Comprar normal"],"left_out":["Los cupones"]}`)}
	}}
	explorar(t, g, m, b, 1_000_000, nil)
	if g.estado != store.ExploraTerminada || g.fin != store.FinCompleta || g.gasto != 3000 || len(g.funciono) != 1 || len(g.falto) != 1 {
		t.Errorf("%+v", g)
	}
	if len(b.hechas) != 3 || b.hechas[1].Text != "-2" {
		t.Errorf("in the browser: %+v", b.hechas)
	}
	if len(g.hallazgos) != 1 || g.hallazgos[0].Gravedad != "confirmar" || g.hallazgos[0].Clase != "cuentas" || g.hallazgos[0].Ruta != "/carrito" || len(g.hallazgos[0].JPG) == 0 {
		t.Errorf("found: %+v", g.hallazgos)
	}
	if got := strings.Join(g.pasos, "|"); got != "open: Abre la copia|fill: Pone -2|press: Actualiza|report: El total sale negativo" {
		t.Errorf("steps: %s", got)
	}
}

// In the published site it is told to only look, and of no account.
func TestExploradorEnElSitio(t *testing.T) {
	g := &guardaExplora{}
	m := &modeloFalso{turno: func(_ int, req ia.ToolRequest) []ia.ToolCall {
		brief := string(req.Turns[0].Content)
		if !strings.Contains(req.System, "You only look") || strings.Contains(req.System, "change and delete what you need") || strings.Contains(req.System, "copy") {
			t.Errorf("the rules: %s", req.System)
		}
		if !strings.Contains(brief, "You have no account here") || strings.Contains(brief, "example.com") || strings.Contains(brief, "TEST_USER") {
			t.Errorf("the first message: %s", brief)
		}
		return []ia.ToolCall{llama("finish", `{"worked":["Mirar"],"left_out":[]}`)}
	}}
	x := &Explorador{Store: g, Model: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Abrir: func(context.Context, *store.App, int, time.Duration) (*CopiaAbierta, error) {
			return &CopiaAbierta{Browser: &tiendaFalsa{}, Cerrar: func() {}, Vigente: func(context.Context) bool { return true }}, nil
		}}
	x.Do(context.Background(), &store.Exploracion{ID: 1, Pull: 0, Objetivo: "Comparar números", Minutos: 10, TopeMicros: 1_000_000, Idioma: "es"})
	if g.fin != store.FinCompleta || len(g.pasos) != 1 || !strings.Contains(g.pasos[0], "solo para mirar") {
		t.Errorf("%+v", g)
	}
}

// Whatever the pages weigh, it never spends more than the person allowed,
// even when each call costs all that the prices let it.
func TestExploradorNuncaPasaDelTope(t *testing.T) {
	precio := ia.DefaultPrices[WorkModel]
	for _, tope := range []int64{100_000, 400_000, 2_000_000} {
		for _, largo := range []int{50, 9000} {
			g, b := &guardaExplora{}, &tiendaFalsa{largo: largo}
			var antes string
			m := &modeloFalso{turno: func(int, ia.ToolRequest) []ia.ToolCall { return []ia.ToolCall{llama("reload", `{"note":"Recarga"}`)} }}
			m.costo = func(req ia.ToolRequest) int64 {
				// Cached is what starts as the last call did; a token for each three characters.
				raw, _ := json.Marshal(req.Turns)
				todo := req.System + string(raw)
				igual := 0
				for igual < len(todo) && igual < len(antes) && todo[igual] == antes[igual] {
					igual++
				}
				antes = todo
				nuevo := len(todo) - igual
				return int64((1.25*float64(nuevo)+0.1*float64(igual))/3*float64(precio.In)/1e6 + exploraAnswer*float64(precio.Out)/1e6)
			}
			explorar(t, g, m, b, tope, nil)
			if g.fin != store.FinTope || g.gasto > tope {
				t.Errorf("cap %d, pages of %d: ended %q (%s) with %d spent after %d calls", tope, largo, g.fin, g.nota, g.gasto, m.n)
			}
			if tope == 2_000_000 && m.n < 20 {
				t.Errorf("only %d calls with %d", m.n, tope)
			}
		}
	}
}

// A person stops it and what it found stays; a push that changes the copy
// ends it; an app whose data does not leave is not explored.
func TestExploradorSeDetiene(t *testing.T) {
	sigue := func(int, ia.ToolRequest) []ia.ToolCall { return []ia.ToolCall{llama("look", `{}`)} }
	g := &guardaExplora{parar: true}
	explorar(t, g, &modeloFalso{turno: sigue}, &tiendaFalsa{}, 1_000_000, nil)
	if g.fin != store.FinPersona || g.gasto != 0 {
		t.Errorf("stopped: %+v", g)
	}
	g, veces := &guardaExplora{}, 0
	explorar(t, g, &modeloFalso{turno: sigue}, &tiendaFalsa{}, 1_000_000, func() bool { veces++; return veces < 3 })
	if g.fin != store.FinCopia {
		t.Errorf("another commit: %+v", g)
	}
	g = &guardaExplora{app: store.App{SoloLocal: true}}
	x := &Explorador{Store: g, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Abrir: func(context.Context, *store.App, int, time.Duration) (*CopiaAbierta, error) {
		t.Error("it opened the copy of an app whose data does not leave")
		return nil, store.ErrNotFound
	}}
	x.Do(context.Background(), &store.Exploracion{ID: 1, Minutos: 10})
	if g.estado != store.ExploraFallo || g.nota == "" {
		t.Errorf("a local-only app: %+v", g)
	}
}
