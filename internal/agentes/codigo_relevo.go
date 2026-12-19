package agentes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/ia"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Comments that are always answered (encargo 177): a person's comment on
// an agent's encargo that the agent did not answer in time comes to the
// coding agent as an encargo of its own. RelevoStore is what that needs
// of the store (store.Store); without it there is no hand-off.
type RelevoStore interface {
	ComentariosParaRelevar(ctx context.Context, limit int) ([]store.Comentario, error)
	RelevarComentario(ctx context.Context, id int64, e store.Encargo, aviso string) (store.Encargo, error)
	ComentarioDeRelevo(ctx context.Context, encargoID int64) (store.Comentario, error)
	ResponderComentario(ctx context.Context, orgID, id, keyID int64, author, body string) (store.Comentario, error)
	AISettingsOf(ctx context.Context, orgID int64) (store.AISettings, error)
}

func (c *Coder) relevos() (RelevoStore, bool) {
	r, ok := c.Store.(RelevoStore)
	return r, ok
}

// passComments opens an encargo for each person's comment whose agent did
// not answer it in time (store.ComentariosParaRelevar says which).
func (c *Coder) passComments(ctx context.Context) {
	st, ok := c.relevos()
	if !ok {
		return
	}
	list, err := st.ComentariosParaRelevar(ctx, 20)
	if err != nil {
		if ctx.Err() == nil {
			c.Log.Warn("coder: comments nobody answered", "err", err)
		}
		return
	}
	for _, cm := range list {
		plazo := store.DefaultRelevoPlazoMin
		if set, err := st.AISettingsOf(ctx, cm.OrgID); err == nil {
			plazo = set.RelevoPlazoMin
		}
		e := store.Encargo{Title: RelevoTitulo(c.Lang, cm), Body: RelevoCuerpo(c.Lang, cm), App: cm.App, CreatedBy: CoderName, ByAgent: true, OrgID: cm.OrgID}
		if _, err := st.RelevarComentario(ctx, cm.ID, e, RelevoAviso(c.Lang, plazo)); err != nil && !errors.Is(err, store.ErrNotFound) {
			c.Log.Warn("coder: handing off a comment", "comentario", cm.ID, "err", err)
		}
	}
}

// RelevoTitulo is the title of the encargo that answers a comment.
func RelevoTitulo(lang string, cm store.Comentario) string {
	if lang == "es" {
		return fmt.Sprintf("Atender el comentario %d del encargo %d", cm.ID, deref(cm.EncargoID))
	}
	return fmt.Sprintf("Answer comment %d on encargo %d", cm.ID, deref(cm.EncargoID))
}

// RelevoCuerpo is what the coding agent reads: the comment, what it is
// about and what to do with it.
func RelevoCuerpo(lang string, cm store.Comentario) string {
	if lang == "es" {
		return fmt.Sprintf("%s comentó sobre el encargo %d («%s») y su agente no respondió a tiempo:\n\n> %s\n\n"+
			"Si pide un cambio, hágalo en una rama, pruébelo y entréguelo: su resumen le llega a la persona como respuesta. "+
			"Si basta con contestar (una pregunta, algo que ya está hecho), use answer_comment.",
			cm.Author, deref(cm.EncargoID), cm.About, quote(cm.Body))
	}
	return fmt.Sprintf("%s commented on encargo %d (%q) and its agent did not answer in time:\n\n> %s\n\n"+
		"If it asks for a change, make it on a branch, test it and deliver it: your summary reaches the person as the answer. "+
		"If an answer is enough (a question, something already done), use answer_comment.",
		cm.Author, deref(cm.EncargoID), cm.About, quote(cm.Body))
}

// RelevoAviso is the note left in the comment's thread (and the person's
// bell) when the coding agent gets it.
func RelevoAviso(lang string, plazo int) string {
	if lang == "es" {
		return fmt.Sprintf("Nadie respondió en %d min: lo tomó el agente de código.", plazo)
	}
	return fmt.Sprintf("Nobody answered in %d min: the coding agent took it.", plazo)
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func quote(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n> ") }

var answerCommentTool = ia.Tool{Name: "answer_comment",
	Description: "Answer the person's comment this encargo is about, when no change to the code is needed (a question, something already done), and hand the encargo over with that answer. The person sees it in the comment's thread and in their bell.",
	InputSchema: schema(map[string]any{"answer": str("what you tell the person: what you found or did, in their language")}, "answer")}

// relevo is the comment the job's encargo answers (false when it is not
// a hand-off).
func (j *job) relevo(ctx context.Context) (store.Comentario, RelevoStore, bool) {
	st, ok := j.c.relevos()
	if !ok {
		return store.Comentario{}, nil, false
	}
	cm, err := st.ComentarioDeRelevo(ctx, j.e.ID)
	return cm, st, err == nil
}

// answerComment (answer_comment) answers the comment and delivers the
// encargo with no branch.
func (j *job) answerComment(ctx context.Context, input json.RawMessage) (string, bool) {
	var in struct{ Answer string }
	if err := json.Unmarshal(input, &in); err != nil {
		return "the input is not valid JSON: " + err.Error(), true
	}
	answer := strings.TrimSpace(in.Answer)
	if answer == "" {
		return "say what you tell the person", true
	}
	cm, st, ok := j.relevo(ctx)
	if !ok {
		return "this encargo is not about a comment", true
	}
	ctx = context.WithoutCancel(ctx)
	if _, err := st.ResponderComentario(ctx, cm.OrgID, cm.ID, j.key.ID, CoderName, answer); err != nil {
		return "could not answer: " + err.Error(), true
	}
	result := answer + "\n\n" + j.say("Gastó %s (estimado: %s).", "Spent %s (estimated: %s).", ia.Dollars(j.spent), ia.Dollars(j.budget/2))
	if _, err := j.c.Store.DeliverEncargo(ctx, j.e.ID, j.key.ID, CoderName, result, nil); err != nil {
		return "answered, but could not deliver: " + err.Error(), true
	}
	j.finished, j.outcome = true, j.say("respondió el comentario", "answered the comment")
	return "answered and delivered", false
}

// answerOnDeliver answers the comment a delivered hand-off was about with
// the delivery's summary and links.
func (j *job) answerOnDeliver(ctx context.Context, summary string, links []string) {
	cm, st, ok := j.relevo(ctx)
	if !ok {
		return
	}
	body := strings.TrimSpace(summary)
	if len(links) > 0 {
		body += "\n\n" + strings.Join(links, "\n")
	}
	if _, err := st.ResponderComentario(context.WithoutCancel(ctx), cm.OrgID, cm.ID, j.key.ID, CoderName, body); err != nil {
		j.c.Log.Warn("coder: answering the comment of a hand-off", "encargo", j.e.ID, "err", err)
	}
}

// answersComment says whether the job's encargo answers a person's
// comment (looked up once).
func (j *job) answersComment() bool {
	if j.isRelevo == nil {
		_, _, ok := j.relevo(context.Background())
		j.isRelevo = &ok
	}
	return *j.isRelevo
}
