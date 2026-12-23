package usable

import (
	"encoding/base64"
	"testing"
)

func TestParse(t *testing.T) {
	jpg := base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff, 1})
	pages, done, no := Parse("ruido\n" +
		`@@usable	{"path":"/","width":390,"height":900,"findings":[{"rule":"small","what":"Pagar","detail":"30×30"},{"rule":"otra","what":"x"}]}` + "\r\n" +
		"@@captura\t" + jpg + "\n" +
		`@@usable	{"path":"/","width":1280,"findings":[]}` + "\n" +
		"@@captura\t" + base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>")) + "\n" +
		"@@usable\tno es json\n@@usable-fin\n")
	if !done || no || len(pages) != 2 {
		t.Fatalf("done %v, no browser %v, %+v", done, no, pages)
	}
	if p := pages[0]; len(p.Findings) != 1 || p.Findings[0].Rule != Small || len(p.Picture) != 4 {
		t.Errorf("the first %+v", p)
	}
	if pages[1].Picture != nil {
		t.Error("something that is not a JPEG was kept as a picture")
	}
	if _, done, no := Parse("@@usable-no\tplaywright\n"); done || !no {
		t.Errorf("without a browser: done %v, no %v", done, no)
	}
}

func TestCompare(t *testing.T) {
	f := func(rule, what string) Finding { return Finding{Rule: rule, What: what} }
	main := []Page{
		{Path: "/", Width: Phone, Findings: []Finding{f(Small, "Menú"), f(Wide, "tabla")}},
		{Path: "/nueva", Width: Phone, Error: "HTTP 404"},
		{Path: "/rota", Width: Phone, Error: "timeout"},
	}
	copia := []Page{
		{Path: "/", Width: Phone, Findings: []Finding{f(Small, "Menú"), f(Small, "Pagar"), f(Wide, "pie")}},
		{Path: "/nueva", Width: Phone, Findings: []Finding{f(NoName, "button")}},
		{Path: "/rota", Width: Phone, Findings: []Finding{f(Tiny, "aviso")}},
		{Path: "/", Width: Computer, Findings: []Finding{f(Tiny, "aviso")}},
	}
	got := Compare(copia, main, true)
	if d := got[0]; !d.Known || d.New || d.Old != 2 || len(d.Findings) != 1 || d.Findings[0].What != "Pagar" {
		t.Errorf("what the branch brought: %+v", d)
	}
	if d := got[1]; !d.Known || !d.New || len(d.Findings) != 1 {
		t.Errorf("a new page: %+v", d)
	}
	for _, i := range []int{2, 3} {
		if d := got[i]; d.Known || len(d.Findings) != 1 {
			t.Errorf("one the default branch's was not seen of: %+v", d)
		}
	}
	if d := Compare(copia, nil, false)[0]; d.Known || len(d.Findings) != 3 || d.Old != 0 {
		t.Errorf("without the default branch: %+v", d)
	}
	// A price that moved is not something the branch brought.
	hoy := []Page{{Path: "/", Width: Phone, Findings: []Finding{f(Contrast, "prev $ 1,341.54"), f(Contrast, "vs $ 9")}}}
	ayer := []Page{{Path: "/", Width: Phone, Findings: []Finding{f(Contrast, "prev $ 98.2")}}}
	if d := Compare(hoy, ayer, true)[0]; d.Old != 1 || len(d.Findings) != 1 || d.Findings[0].What != "vs $ 9" {
		t.Errorf("a number that moved: %+v", d)
	}
	if len(copia[0].Findings) != 3 {
		t.Error("Compare changed what it was given")
	}
}
