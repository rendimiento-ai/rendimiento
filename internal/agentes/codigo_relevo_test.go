package agentes

import (
	"context"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// relevoStore is coderStore with comments to hand off (encargo 177).
type relevoStore struct {
	*coderStore
	due      []store.Comentario
	opened   []store.Encargo
	avisos   []string
	answered []string
	plazo    int
}

func (s *relevoStore) ComentariosParaRelevar(context.Context, int) ([]store.Comentario, error) {
	return s.due, nil
}

func (s *relevoStore) RelevarComentario(_ context.Context, id int64, e store.Encargo, aviso string) (store.Encargo, error) {
	e.ID = 100 + id
	s.opened, s.avisos = append(s.opened, e), append(s.avisos, aviso)
	return e, nil
}

func (s *relevoStore) ComentarioDeRelevo(_ context.Context, encargoID int64) (store.Comentario, error) {
	for _, e := range s.opened {
		if e.ID == encargoID {
			return s.due[0], nil
		}
	}
	return store.Comentario{}, store.ErrNotFound
}

func (s *relevoStore) ResponderComentario(_ context.Context, _, id, _ int64, author, body string) (store.Comentario, error) {
	s.answered = append(s.answered, author+": "+body)
	return store.Comentario{ID: id}, nil
}

func (s *relevoStore) AISettingsOf(_ context.Context, orgID int64) (store.AISettings, error) {
	return store.AISettings{OrgID: orgID, Relevo: true, RelevoPlazoMin: s.plazo}, nil
}

// A comment its agent did not answer in time becomes an encargo of the
// coding agent, in the comment's app and organization, with the comment
// quoted and a note for the thread that says the organization's minutes.
func TestCoderPassesUnansweredComments(t *testing.T) {
	st := &coderStore{}
	enc := int64(166)
	rs := &relevoStore{coderStore: st, plazo: 20, due: []store.Comentario{{ID: 17, OrgID: 3, EncargoID: &enc, Author: "p0dxD",
		Body: "actualice su rama\ncon main", About: "Seguridad 1", App: "shop"}}}
	c := newCoder(st, &repos{st: st}, &script{t: t})
	c.Store, c.Lang = rs, "es"
	c.passComments(context.Background())
	if len(rs.opened) != 1 {
		t.Fatalf("opened %+v", rs.opened)
	}
	e := rs.opened[0]
	if e.Title != "Atender el comentario 17 del encargo 166" || e.App != "shop" || e.OrgID != 3 || e.CreatedBy != CoderName || !e.ByAgent ||
		!strings.Contains(e.Body, "> actualice su rama\n> con main") || !strings.Contains(e.Body, "answer_comment") {
		t.Fatalf("the encargo %+v", e)
	}
	if rs.avisos[0] != "Nadie respondió en 20 min: lo tomó el agente de código." {
		t.Fatalf("the note %q", rs.avisos[0])
	}

	// Its job offers answer_comment, and answering it answers the comment
	// and delivers the encargo with no branch.
	j := &job{c: c, e: e, key: store.AgentKey{ID: 9}}
	if !j.answersComment() {
		t.Fatal("the hand-off's job does not answer a comment")
	}
	out, isErr := j.answerComment(context.Background(), []byte(`{"answer":"Ya la actualicé con main."}`))
	if isErr || len(rs.answered) != 1 || rs.answered[0] != CoderName+": Ya la actualicé con main." || !strings.HasPrefix(st.delivered, "Ya la actualicé con main.") {
		t.Fatalf("answered %q %v: %q, delivered %q", out, isErr, rs.answered, st.delivered)
	}
	other := &job{c: c, e: store.Encargo{ID: 5}}
	if other.answersComment() {
		t.Fatal("an ordinary encargo offers answer_comment")
	}
}
