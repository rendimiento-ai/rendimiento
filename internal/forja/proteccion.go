package forja

import (
	"context"
	"errors"
)

// Proteccion is what a forja's rules hold for an app's default branch
// (encargo 141): whether a change must come through a pull request,
// whether rendimiento's check must pass first, and whether a force-push
// and deleting the branch are blocked. rendimiento only reads it: making
// the rule would need a permission that could also take it away.
type Proteccion struct {
	// Pull: a change reaches the branch only through a pull request.
	Pull bool `json:"pull"`
	// Check: the pull request must pass rendimiento's check ("rendimiento:
	// <app>"), and on GitHub only rendimiento's App may report it.
	Check bool `json:"check"`
	// NoForzar and NoBorrar: a force-push, and deleting the branch, are
	// refused.
	NoForzar bool `json:"noForzar"`
	NoBorrar bool `json:"noBorrar"`
}

// ErrSinReglas is a forja that keeps branch rules from this repository
// altogether: GitHub's free plan has neither rulesets nor branch protection
// for a private repository. Nothing can be imported until the repository is
// public or its owner's plan allows rules.
var ErrSinReglas = errors.New("the forja's plan allows no branch rules for this repository")

// Completa reports whether all of it is there.
func (p Proteccion) Completa() bool { return p.Pull && p.Check && p.NoForzar && p.NoBorrar }

// Protecciones is a forja that can say how a branch is protected. check is
// the name of rendimiento's check for the app ("rendimiento: tienda").
type Protecciones interface {
	Proteccion(ctx context.Context, installation int64, repo, branch, check string) (Proteccion, error)
}
