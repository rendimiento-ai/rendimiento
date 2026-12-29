// Package explora is the browser an agent explores an app's copy with, or
// its published site, where it only looks (Ruta 400 and 409): explorar.js, which runs in the app's own tests image inside
// the copy's namespace, and what asks it for one action at a time.
package explora

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Script is the browser's program, for node -e.
//
//go:embed explorar.js
var Script string

// The program's environment besides BASE_URL, and the port it listens on.
const (
	KeyEnv     = "EXPLORA_LLAVE"
	SecretsEnv = "EXPLORA_SECRETOS"
	// LookOnlyEnv ("1") is for the published site: nothing is sent to it.
	LookOnlyEnv = "EXPLORA_SOLO_MIRAR"
	Port        = 4199
)

// Action is one thing to do in the browser: look, open (Path), press (Ref),
// fill (Ref, Text), key (Text), back, reload, device (Text: phone or
// computer), network (Text: on or off), end.
type Action struct {
	Action string `json:"action"`
	Path   string `json:"path,omitempty"`
	Ref    int    `json:"ref,omitempty"`
	Text   string `json:"text,omitempty"`
}

// Page is what the browser shows after an action.
type Page struct {
	Device string `json:"device"`
	// Path is where it is in the copy ("" when nothing opened), and Text
	// what a person would see, with a number on what can be used.
	Path  string `json:"path"`
	Title string `json:"title"`
	Text  string `json:"text"`
	// News is what happened meanwhile: errors, boxes, links that lead out.
	News []string `json:"news"`
	// Error is why the action could not be done.
	Error   string `json:"error"`
	Picture []byte `json:"picture"` // JPEG
}

// Browser is an open browser.
type Browser struct {
	URL, Key string
	HTTP     *http.Client
}

// maxAnswer is the most of an answer that is read: a page and its picture.
const maxAnswer = 8 << 20

// Do asks for an action and answers what the browser shows then.
func (b *Browser) Do(ctx context.Context, a Action) (Page, error) {
	var p Page
	body, err := json.Marshal(a)
	if err != nil {
		return p, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.URL, bytes.NewReader(body))
	if err != nil {
		return p, err
	}
	req.Header.Set("X-Explora", b.Key)
	h := b.HTTP
	if h == nil {
		h = http.DefaultClient
	}
	res, err := h.Do(req)
	if err != nil {
		return p, errors.New("the copy's browser does not answer")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return p, err
	}
	if res.StatusCode != http.StatusOK {
		return p, fmt.Errorf("the copy's browser answered %d", res.StatusCode)
	}
	return p, json.Unmarshal(raw, &p)
}

// Close ends the browser and its job.
func (b *Browser) Close(ctx context.Context) {
	_, _ = b.Do(ctx, Action{Action: "end"})
}
