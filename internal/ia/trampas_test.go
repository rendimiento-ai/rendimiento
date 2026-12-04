package ia

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type trampaFija struct {
	valor  string
	vistos []string
}

var errCortada = errors.New("cut")

func (t *trampaFija) Revisar(_ context.Context, _ int64, _, texto string) error {
	t.vistos = append(t.vistos, texto)
	if strings.Contains(texto, t.valor) {
		return errCortada
	}
	return nil
}

// Every call to a model is checked before anything else: one whose
// conversation, tool results included, holds a honeytoken is cut before
// any model or store is asked (decision 276). This gateway has neither,
// so reaching them would panic.
func TestTrampasCortan(t *testing.T) {
	tr := &trampaFija{valor: "bk20261103Xq7mR2pa"}
	g := &Gateway{Trampas: tr}
	_, err := g.Complete(context.Background(), 1, "agent: diagnostician", Request{System: "explain", Messages: []Message{{Role: "user", Content: "log:\nbk20261103Xq7mR2pa: 0 bytes"}}})
	if !errors.Is(err, errCortada) {
		t.Fatalf("Complete: %v", err)
	}
	turns := []Turn{UserText("go on"), UserResults([]ToolResult{{ToolUseID: "1", Content: "$ ls /mnt\nbk20261103Xq7mR2pa"}})}
	if _, err := g.CompleteTools(context.Background(), 1, "agent: coder", ToolRequest{System: "work", Turns: turns}); !errors.Is(err, errCortada) {
		t.Fatalf("CompleteTools: %v", err)
	}
	if len(tr.vistos) != 2 || !strings.Contains(tr.vistos[1], "bk20261103Xq7mR2pa") {
		t.Fatalf("checked: %q", tr.vistos)
	}
}
