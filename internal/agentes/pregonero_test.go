package agentes

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/bandeja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/notify"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// pregonModel answers El Pregonero with a fixed text.
type pregonModel struct {
	mu     sync.Mutex
	text   string
	err    error
	asked  int
	source string
}

func (m *pregonModel) Complete(_ context.Context, _ int64, source string, req ia.Request) (ia.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked++
	m.source = source
	if m.err != nil {
		return ia.Response{}, m.err
	}
	return ia.Response{Text: m.text, Provider: "local"}, nil
}

func unaBandeja() bandeja.Bandeja {
	return bandeja.Bandeja{
		Items: []bandeja.Item{
			{App: "rendimiento-ai", Branch: "feature/encargo-71-x", SHA: "a1", Title: "Una sola cuenta", Summary: "Capacity: one count.", Clean: true, Merges: true},
			{App: "goconcalma", Branch: "feature/encargo-106-grupos", SHA: "b1", Title: "Grupos", Toca: []string{bandeja.TocaMigracion}, Clean: true, Merges: true},
			{App: "goconcalma", Branch: "feature/encargo-97-alertas", SHA: "c1", Title: "Alertas", Clean: false, Merges: true},
			{App: "stockpulse", Branch: "fix/x", SHA: "d1", Title: "Arreglo", Clean: true, Merges: false},
		},
		Topes: []bandeja.Tope{{App: "goconcalma", Esperando: 5, Tope: 5}},
	}
}

// The numbers need no model: clean ones merged from here, the rest need
// care, and which change a database.
func TestCifras(t *testing.T) {
	p := Cifras(unaBandeja())
	if p.Listas != 4 || p.Limpias != 2 || p.Cuidado != 2 || p.Migraciones != 1 {
		t.Fatalf("cifras %+v", p)
	}
}

// The model's words: a headline, at most five points, and summaries only of
// the branches that say nothing of themselves and that the inbox has.
func TestEscribirPregon(t *testing.T) {
	m := &pregonModel{text: `Aquí va: {"headline": "  Dos entran limpias; Grupos   cambia la base. ",
		"points": ["uno", "dos", "tres", "cuatro", "cinco", "seis"],
		"summaries": {"goconcalma/feature/encargo-106-grupos": "Encuesta de fechas.", "rendimiento-ai/feature/encargo-71-x": "no debe salir", "otra/rama": "tampoco"}}`}
	p := &Pregonero{Model: m}
	got, err := p.Escribir(context.Background(), 1, unaBandeja(), i18n.Spanish)
	if err != nil {
		t.Fatal(err)
	}
	if got.Titular != "Dos entran limpias; Grupos cambia la base." || len(got.Puntos) != maxPuntos || got.Provider != "local" || m.source != PregoneroSource {
		t.Fatalf("pregón %+v", got)
	}
	if len(got.Resumenes) != 1 || got.Resumenes["goconcalma/feature/encargo-106-grupos"] != "Encuesta de fechas." {
		t.Fatalf("resúmenes %v", got.Resumenes)
	}
	if got.Limpias != 2 {
		t.Fatalf("the numbers are kept: %+v", got)
	}
	m.text = "no sé"
	if _, err := p.Escribir(context.Background(), 1, unaBandeja(), i18n.Spanish); err == nil {
		t.Fatal("an answer that is not the pregón is taken")
	}
}

// Above the inbox: the numbers at once, the words once written for this
// same inbox; a new branch asks again. Without a model, the numbers alone.
func TestPregonDeLaBandeja(t *testing.T) {
	m := &pregonModel{text: `{"headline": "Hay cuatro.", "points": [], "summaries": {}}`}
	p := &Pregonero{Model: m}
	b := unaBandeja()
	if got := p.Pregon(1, b, i18n.Spanish); got.Titular != "" || got.Listas != 4 {
		t.Fatalf("first look: %+v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.Pregon(1, b, i18n.Spanish).Titular != "Hay cuatro." {
		if time.Now().After(deadline) {
			t.Fatal("the words were never written")
		}
		time.Sleep(20 * time.Millisecond)
	}
	b.Items[0].SHA = "a2" // a new commit: another inbox
	if got := p.Pregon(1, b, i18n.Spanish); got.Titular != "" {
		t.Fatalf("old words for a new inbox: %+v", got)
	}
	var nada *Pregonero
	if got := nada.Pregon(1, b, i18n.Spanish); got.Listas != 4 || got.Titular != "" || got.Escribiendo {
		t.Fatalf("no pregonero: %+v", got)
	}
}

// While the words are written the page is told so (it shows where they go);
// when the model could not write them, it is not asked again for the same
// inbox at every look, and the page shows the numbers alone.
func TestPregonEscribiendo(t *testing.T) {
	m := &pregonModel{err: errors.New("sin modelo")}
	p := &Pregonero{Model: m}
	b := unaBandeja()
	if got := p.Pregon(1, b, i18n.Spanish); !got.Escribiendo {
		t.Fatalf("first look: %+v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.Pregon(1, b, i18n.Spanish).Escribiendo {
		if time.Now().After(deadline) {
			t.Fatal("still writing")
		}
		time.Sleep(20 * time.Millisecond)
	}
	m.mu.Lock()
	asked := m.asked
	m.mu.Unlock()
	for i := 0; i < 3; i++ {
		if got := p.Pregon(1, b, i18n.Spanish); got.Escribiendo || got.Titular != "" || got.Listas != 4 {
			t.Fatalf("after failing: %+v", got)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked != asked {
		t.Fatalf("asked again for the same inbox: %d, then %d", asked, m.asked)
	}
	if (&Pregonero{}).Pregon(1, b, i18n.Spanish).Escribiendo {
		t.Fatal("without a model nothing is written")
	}
}

// The turn due now: within half an hour after one of the hours.
func TestTurnoAhora(t *testing.T) {
	tz := time.FixedZone("CST", -6*3600)
	horas := []string{"09:00", "19:00", "no"}
	cases := map[string]string{
		"08:59": "", "09:00": "2026-12-02 09:00", "09:29": "2026-12-02 09:00", "09:30": "", "19:10": "2026-12-02 19:00",
	}
	for hm, want := range cases {
		at, _ := time.ParseInLocation("2006-01-02 15:04", "2026-12-02 "+hm, tz)
		if got := turnoAhora(at, horas); got != want {
			t.Errorf("%s: %q, want %q", hm, got, want)
		}
	}
}

type pregonStore struct {
	aj      store.PregoneroAjustes
	claimed map[string]bool
}

func (s *pregonStore) GetPregonero(context.Context) (store.PregoneroAjustes, error) { return s.aj, nil }
func (s *pregonStore) PregonEnviado(_ context.Context, turno string) (bool, error) {
	if s.claimed[turno] {
		return false, nil
	}
	s.claimed[turno] = true
	return true, nil
}

type pregonSender struct {
	subjects, texts []string
}

func (s *pregonSender) Send(_ context.Context, _ []string, subject, _, text string) error {
	s.subjects, s.texts = append(s.subjects, subject), append(s.texts, text)
	return nil
}

// The summary of the day goes out once per turn, at its hour, only when
// something is ready, never when turned off; its one link opens the inbox
// and it says it merges nothing.
func TestResumenDelDia(t *testing.T) {
	tz := time.FixedZone("CST", -6*3600)
	at, _ := time.ParseInLocation("2006-01-02 15:04", "2026-12-02 09:05", tz)
	st := &pregonStore{claimed: map[string]bool{}}
	snd := &pregonSender{}
	n := &notify.Notifier{Sender: snd, To: []string{"persona@example.com"}, Lang: i18n.Spanish}
	b := unaBandeja()
	d := &DelDia{Pregonero: &Pregonero{Model: &pregonModel{err: errors.New("sin modelo")}}, Store: st, Notify: n, BaseURL: "https://rendimiento.example.com/",
		TimeZone: tz, Bandeja: func(context.Context) bandeja.Bandeja { return b }, now: func() time.Time { return at }}
	ctx := context.Background()
	if err := d.Mirar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Mirar(ctx); err != nil {
		t.Fatal(err)
	}
	if len(snd.subjects) != 1 || !strings.Contains(snd.subjects[0], "4 para integrar, 2 limpias") {
		t.Fatalf("sent %v", snd.subjects)
	}
	text := snd.texts[0]
	for _, want := range []string{"https://rendimiento.example.com/integrar", "no integra nada", "goconcalma: Grupos", "en su tope"} {
		if !strings.Contains(text, want) {
			t.Errorf("the email does not say %q:\n%s", want, text)
		}
	}
	// Out of its hour, off, or with nothing ready: nothing goes.
	at = at.Add(2 * time.Hour)
	_ = d.Mirar(ctx)
	at, _ = time.ParseInLocation("2006-01-02 15:04", "2026-12-02 19:01", tz)
	st.aj.Apagado = true
	_ = d.Mirar(ctx)
	st.aj.Apagado = false
	b = bandeja.Bandeja{}
	_ = d.Mirar(ctx)
	if len(snd.subjects) != 1 {
		t.Fatalf("sent %d, want 1", len(snd.subjects))
	}
}
