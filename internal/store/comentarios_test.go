package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A person comments on a handed-over cargo and on an encargo (which stays
// as it was); an agent answers one; the answer is new for the person until
// they see it, and only people's comments wait for an answer.
func TestComentarios(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	k, err := s.CreateAgentKey(ctx, DefaultOrg, "claude", "hc", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := s.TakeCargo(ctx, k.ID, "arreglar la tienda")
	if err := s.HandOver(ctx, c.ID, "Arreglé el carrito", ""); err != nil {
		t.Fatal(err)
	}
	e, _ := s.CreateEncargo(ctx, Encargo{Title: "Revisar la caché", App: "shop", CreatedBy: "p0dxD"})

	enCargo, err := s.ComentarCargo(ctx, DefaultOrg, c.ID, "p0dxD", "El botón quedó muy chico")
	if err != nil || enCargo.About != "arreglar la tienda" || enCargo.WorkOf == nil || *enCargo.WorkOf != k.ID {
		t.Fatalf("on the cargo %+v (%v)", enCargo, err)
	}
	enEncargo, err := s.ComentarEncargo(ctx, DefaultOrg, e.ID, "abi", "Mire también la de imágenes")
	if err != nil || enEncargo.About != "Revisar la caché" || enEncargo.App != "shop" {
		t.Fatalf("on the encargo %+v (%v)", enEncargo, err)
	}
	if e, _ = s.Encargo(ctx, e.ID); e.Status != EncargoPending {
		t.Fatalf("a comment changed the encargo: %s", e.Status)
	}
	if _, err := s.ComentarCargo(ctx, DefaultOrg, 9999, "p0dxD", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("on no cargo: %v", err)
	}
	if _, err := s.ComentarEncargo(ctx, 9999, e.ID, "p0dxD", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("on another organization's encargo: %v", err)
	}

	waiting, err := s.ComentariosSinResponder(ctx, DefaultOrg, 10)
	if err != nil || len(waiting) != 2 || waiting[0].ID != enCargo.ID {
		t.Fatalf("waiting %+v (%v)", waiting, err)
	}
	answer, err := s.ResponderComentario(ctx, DefaultOrg, enCargo.ID, k.ID, "claude", "Lo agrandé en la rama boton-grande")
	if err != nil || !answer.ByAgent || answer.AnswersTo == nil || *answer.AnswersTo != enCargo.ID || answer.CargoID == nil || *answer.CargoID != c.ID {
		t.Fatalf("answer %+v (%v)", answer, err)
	}
	if _, err := s.ResponderComentario(ctx, DefaultOrg, answer.ID, k.ID, "claude", "a mí mismo"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("answering an agent: %v", err)
	}
	if waiting, _ = s.ComentariosSinResponder(ctx, DefaultOrg, 10); len(waiting) != 1 || waiting[0].ID != enEncargo.ID {
		t.Fatalf("still waiting %+v", waiting)
	}

	thread, err := s.ListComentarios(ctx, DefaultOrg, c.ID, 0, "p0dxD", 0)
	if err != nil || len(thread) != 2 || thread[0].ID != enCargo.ID || thread[0].AnsweredAt == nil || !thread[1].New {
		t.Fatalf("thread %+v (%v)", thread, err)
	}
	if thread, _ = s.ListComentarios(ctx, DefaultOrg, c.ID, 0, "abi", 0); thread[1].New {
		t.Fatal("new for someone who did not comment")
	}
	if all, _ := s.ListComentarios(ctx, DefaultOrg, 0, 0, "p0dxD", 0); len(all) != 3 || all[0].ID != enCargo.ID {
		t.Fatalf("all %+v", all)
	}

	news, err := s.RespuestasSinVer(ctx, DefaultOrg, "p0dxD")
	if err != nil || len(news) != 1 || news[0].ID != answer.ID {
		t.Fatalf("new answers %+v (%v)", news, err)
	}
	if err := s.VerRespuestas(ctx, DefaultOrg, "abi", []int64{answer.ID}); err != nil {
		t.Fatal(err)
	}
	if news, _ = s.RespuestasSinVer(ctx, DefaultOrg, "p0dxD"); len(news) != 1 {
		t.Fatal("someone else saw it for the person")
	}
	if err := s.VerRespuestas(ctx, DefaultOrg, "p0dxD", []int64{answer.ID}); err != nil {
		t.Fatal(err)
	}
	if news, _ = s.RespuestasSinVer(ctx, DefaultOrg, "p0dxD"); len(news) != 0 {
		t.Fatalf("seen, still new: %+v", news)
	}
}

// Comments that are always answered (encargo 177): a comment on the
// encargo of a key not in use is due at once; one on a key in use waits
// for the time to answer; handing it off opens an encargo for the coding
// agent and leaves a note in the thread, once; the first agent answering
// cancels that encargo while nobody took it; with the hand-off off,
// nothing is due.
func TestRelevoComentarios(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	idle, _ := s.CreateAgentKey(ctx, DefaultOrg, "dormido", "h1", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	busy, _ := s.CreateAgentKey(ctx, DefaultOrg, "despierto", "h2", RoleCollaborator, nil, "p0dxD", time.Now().Add(time.Hour))
	cIdle, _ := s.TakeCargo(ctx, idle.ID, "la tienda")
	cBusy, _ := s.TakeCargo(ctx, busy.ID, "las imágenes")
	e1, _ := s.CreateEncargo(ctx, Encargo{Title: "Arreglar el carrito", App: "shop", CreatedBy: "p0dxD"})
	e2, _ := s.CreateEncargo(ctx, Encargo{Title: "Comprimir las imágenes", App: "shop", CreatedBy: "p0dxD"})
	if _, err := s.TakeEncargo(ctx, e1.ID, idle.ID, cIdle.ID, "dormido"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakeEncargo(ctx, e2.ID, busy.ID, cBusy.ID, "despierto"); err != nil {
		t.Fatal(err)
	}
	// The idle key handed its cargo over an hour ago; the busy one called now.
	if err := s.HandOver(ctx, cIdle.ID, "lo dejé", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE agent_keys SET last_used_at = now() - interval '1 hour' WHERE id = $1`, idle.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE agent_keys SET last_used_at = now() WHERE id = $1`, busy.ID); err != nil {
		t.Fatal(err)
	}
	toIdle, _ := s.ComentarEncargo(ctx, DefaultOrg, e1.ID, "p0dxD", "actualice su rama")
	toBusy, _ := s.ComentarEncargo(ctx, DefaultOrg, e2.ID, "p0dxD", "use webp")

	due, err := s.ComentariosParaRelevar(ctx, 10)
	if err != nil || len(due) != 1 || due[0].ID != toIdle.ID {
		t.Fatalf("due at once: %+v (%v)", due, err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE comentarios SET created_at = now() - interval '16 minutes' WHERE id = $1`, toBusy.ID); err != nil {
		t.Fatal(err)
	}
	if due, _ = s.ComentariosParaRelevar(ctx, 10); len(due) != 2 {
		t.Fatalf("due after 15 minutes: %+v", due)
	}

	relevo, err := s.RelevarComentario(ctx, toIdle.ID, Encargo{Title: "Atender el comentario", Body: "actualice su rama", App: "shop", CreatedBy: "agente de código"}, "Nadie respondió en 15 min: lo tomó el agente de código.")
	if err != nil || !relevo.DoNow || relevo.Route != RoutePlatform || relevo.Status != EncargoPending || relevo.App != "shop" {
		t.Fatalf("hand-off %+v (%v)", relevo, err)
	}
	if _, err := s.RelevarComentario(ctx, toIdle.ID, Encargo{Title: "otra vez", App: "shop"}, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("handed off twice: %v", err)
	}
	if got, err := s.ComentarioDeRelevo(ctx, relevo.ID); err != nil || got.ID != toIdle.ID || got.RelevoEncargo == nil || *got.RelevoEncargo != relevo.ID {
		t.Fatalf("the hand-off's comment %+v (%v)", got, err)
	}
	thread, _ := s.ListComentarios(ctx, DefaultOrg, 0, e1.ID, "p0dxD", 0)
	if len(thread) != 2 || !thread[1].ByAgent || !thread[1].New || thread[0].AnsweredAt != nil {
		t.Fatalf("the note in the thread %+v", thread)
	}
	if waiting, _ := s.ComentariosSinResponder(ctx, DefaultOrg, 10); len(waiting) != 2 {
		t.Fatalf("the note does not answer it: %+v", waiting)
	}
	if due, _ = s.ComentariosParaRelevar(ctx, 10); len(due) != 1 || due[0].ID != toBusy.ID {
		t.Fatalf("still due: %+v", due)
	}

	if _, err := s.ResponderComentario(ctx, DefaultOrg, toIdle.ID, idle.ID, "dormido", "ya la actualicé"); err != nil {
		t.Fatal(err)
	}
	if relevo, _ = s.Encargo(ctx, relevo.ID); relevo.Status != EncargoCancelled {
		t.Fatalf("the hand-off after the first agent answered: %s", relevo.Status)
	}

	nuevos, err := s.ComentariosNuevosPara(ctx, DefaultOrg, busy.ID, 0)
	if err != nil || len(nuevos) != 1 || nuevos[0].ID != toBusy.ID {
		t.Fatalf("new for the busy key: %+v (%v)", nuevos, err)
	}
	if nuevos, _ = s.ComentariosNuevosPara(ctx, DefaultOrg, busy.ID, toBusy.ID); len(nuevos) != 0 {
		t.Fatalf("newer than the last seen: %+v", nuevos)
	}

	if err := s.SetRelevo(ctx, DefaultOrg, false, 30, 15, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if due, _ = s.ComentariosParaRelevar(ctx, 10); len(due) != 0 {
		t.Fatalf("due with the hand-off off: %+v", due)
	}
	if set, _ := s.AISettingsOf(ctx, DefaultOrg); set.Relevo || set.RelevoPlazoMin != 15 {
		t.Fatalf("settings %+v", set)
	}
}
