package forja

import "context"

// Aprobaciones is a forja that can say whether a pull request is approved
// for its current head: the «Lista para integrar» rung (decision 306).
// A forja without it leaves a branch at «En revisión» until the merge
// queue or a person asks for more.
type Aprobaciones interface {
	Aprobada(ctx context.Context, installation int64, repo string, number int, head string) (bool, error)
}

// ActionReviewed is a ChangeEvent's Action when a review was submitted (an
// approval, or a request for changes): the forja's own word for it varies.
const ActionReviewed = "reviewed"

// Comentario is a new comment on a pull request (encargo 173): who wrote
// it, as the forja knows them, and its text.
type Comentario struct {
	Installation int64
	Repo         string
	// Number is the pull request's.
	Number int
	ID     int64
	Body   string
	Author string
	// Bot: the comment is an app's or a bot's (rendimiento's own replies
	// among them): never acted on.
	Bot bool
	// Association is the author's relation to the repository, as GitHub
	// says it: OWNER, MEMBER, COLLABORATOR, CONTRIBUTOR, NONE…
	Association string
}

// Permisos is a forja that can say whether a person may merge into a
// repository (write access or more): «/rendimiento lista» is only theirs.
type Permisos interface {
	PuedeIntegrar(ctx context.Context, installation int64, repo, login string) (bool, error)
}
