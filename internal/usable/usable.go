// Package usable says what is hard to use on an app's pages: it reads what
// revisar.js found when it opened them in a copy, as a phone and as a
// computer, and tells what a branch brought from what the default branch
// already had (previews.usability, Ruta 294). It only informs: nothing here
// stops a run or a merge.
package usable

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
)

// Script opens the pages; it runs with node -e in the app's tests' image,
// with BASE_URL and PathsEnv.
//
//go:embed revisar.js
var Script string

const (
	// PathsEnv is the pages to open, a JSON list.
	PathsEnv = "USABLE_PATHS"
	// Timeout is the most all of it takes, in seconds.
	Timeout = 420
	// Phone and Computer are the widths each page is opened at.
	Phone    = 390
	Computer = 1280
	// maxPicture is the largest picture kept (bytes), and maxFindings how
	// many findings of a page are.
	maxPicture  = 900 << 10
	maxFindings = 1000
)

// The rules (Finding.Rule).
const (
	Wide     = "wide"     // the page is wider than the screen; Detail: by how many px
	Small    = "small"    // too small for a finger, on a phone; Detail: its size
	NoName   = "name"     // a control a screen reader cannot name
	Contrast = "contrast" // its text hardly stands out; Detail: has/needs
	Tiny     = "tiny"     // its letters are too small; Detail: their px
)

var rules = map[string]bool{Wide: true, Small: true, NoName: true, Contrast: true, Tiny: true}

// Finding is one thing hard to use, and where it is on the page (px).
type Finding struct {
	Rule   string `json:"rule"`
	What   string `json:"what"` // its text, or its tag
	Detail string `json:"detail,omitempty"`
	Tag    string `json:"tag,omitempty"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
}

// Page is a page opened at one width.
type Page struct {
	Path     string    `json:"path"`
	Width    int       `json:"width"`
	Findings []Finding `json:"findings"`
	// Ended is where it ended when it is not Path (a sign-in, say).
	Ended string `json:"ended,omitempty"`
	// Error is why it could not be looked at: HTTP 500, timeout, away (it
	// left the copy) or no answer.
	Error string `json:"error,omitempty"`
	// Height is how much of it (px) its picture shows.
	Height int `json:"height,omitempty"`
	// Picture is a JPEG of it, kept apart.
	Picture []byte `json:"-"`
}

// Parse reads what revisar.js wrote. done is false when it did not get to
// the end, and noBrowser true when the image has no Playwright for Node.
func Parse(log string) (pages []Page, done, noBrowser bool) {
	for _, line := range strings.Split(log, "\n") {
		kind, rest, _ := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		switch kind {
		case "@@usable":
			var p Page
			if json.Unmarshal([]byte(rest), &p) != nil || p.Path == "" {
				continue
			}
			kept := []Finding{}
			for _, f := range p.Findings {
				if rules[f.Rule] && f.What != "" && len(kept) < maxFindings {
					kept = append(kept, f)
				}
			}
			p.Findings = kept
			pages = append(pages, p)
		case "@@captura":
			if n := len(pages); n > 0 {
				b, err := base64.StdEncoding.DecodeString(rest)
				if err == nil && len(b) <= maxPicture && bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) {
					pages[n-1].Picture = b
				}
			}
		case "@@usable-no":
			noBrowser = true
		case "@@usable-fin":
			done = true
		}
	}
	return pages, done, noBrowser
}

// PageDiff is a page of a copy beside the default branch's.
type PageDiff struct {
	Page
	// Findings (of Page) are only the new ones; Old is how many it shares
	// with the default branch.
	Old int `json:"old"`
	// Known: the default branch's page was looked at too, so what is new is
	// known. New: the default branch does not have this page.
	Known bool `json:"known"`
	New   bool `json:"new,omitempty"`
}

var numbers = regexp.MustCompile(`[0-9]+([.,:][0-9]+)*`)

// key tells a finding from others on its page. A page too wide is so once,
// whatever sticks out, and a number that moved (a price, a date) is the same
// thing.
func (f Finding) key() string {
	if f.Rule == Wide {
		return Wide
	}
	return f.Rule + "|" + numbers.ReplaceAllString(f.What, "0")
}

// Compare puts a copy's pages beside the default branch's. looked is
// whether the default branch was looked at.
func Compare(pages, main []Page, looked bool) []PageDiff {
	type at struct {
		path  string
		width int
	}
	was := map[at]Page{}
	for _, p := range main {
		was[at{p.Path, p.Width}] = p
	}
	out := make([]PageDiff, 0, len(pages))
	for _, p := range pages {
		d := PageDiff{Page: p}
		m, ok := was[at{p.Path, p.Width}]
		switch {
		case !looked || !ok:
		case strings.HasPrefix(m.Error, "HTTP 4"):
			d.Known, d.New = true, true
		case m.Error != "":
		default:
			d.Known = true
			had := map[string]bool{}
			for _, f := range m.Findings {
				had[f.key()] = true
			}
			d.Findings = []Finding{}
			for _, f := range p.Findings {
				if had[f.key()] {
					d.Old++
				} else {
					d.Findings = append(d.Findings, f)
				}
			}
		}
		out = append(out, d)
	}
	return out
}
