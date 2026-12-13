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
