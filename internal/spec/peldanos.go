package spec

import "fmt"

// Peldaños (rungs): a branch climbs from push to main, and each step says
// from which rung it runs (from) and how (mode). A step that has not
// reached its rung waits; it does not fail. Nothing set keeps today's
// behavior: tests and builds run from the first rung, tasks with when:
// always too, and tasks with when: deploy (the default) only on main.
const (
	// FromPush is rung 1, «Cada envío»: every push to a branch.
	FromPush = "push"
	// FromReview is rung 2, «En revisión»: the branch has an open pull
	// request (not a draft) or a review was requested.
	FromReview = "review"
	// FromReady is rung 3, «Lista para integrar»: the pull request is
	// approved, or the commit is in the merge queue.
	FromReady = "ready"
	// FromMain is rung 4, «Principal»: pushes to the default branch.
	FromMain = "main"

	// ModeAlways runs the step every time it is reached, even when the
	// push does not touch its folder.
	ModeAlways = "always"
	// ModeChanges runs the step only when the push touches its folder
	// (path and watch); otherwise it is skipped.
	ModeChanges = "changes"
)

// Rung numbers, 1 to 4. 0 means "not known" (a run from before rungs).
const (
	RungPush   = 1
	RungReview = 2
	RungReady  = 3
	RungMain   = 4
)

// rungs maps a from: value to its rung number.
var rungs = map[string]int{FromPush: RungPush, FromReview: RungReview, FromReady: RungReady, FromMain: RungMain}

// RungFrom is the rung number of a from: value; empty or unknown is 0.
func RungFrom(from string) int { return rungs[from] }

// RungNames are the rungs' names as people read them, by number.
var RungNames = [...]string{"", "Cada envío", "En revisión", "Lista para integrar", "Principal"}

// RungName is the name of rung n, or "" when n is not a rung.
func RungName(n int) string {
	if n < 1 || n >= len(RungNames) {
		return ""
	}
	return RungNames[n]
}

// Rung is the rung a build-stage task runs from: its from:, else 4 for
// when: deploy (the default) and 1 for when: always.
func (t Task) Rung() int {
	if r := RungFrom(t.From); r > 0 {
		return r
	}
	if t.When == TaskOnAlways {
		return RungPush
	}
	return RungMain
}

// Rung is the rung a test runs from: its from:, else the first.
func (t Test) Rung() int {
	if r := RungFrom(t.From); r > 0 {
		return r
	}
	return RungPush
}

// Rung is the rung an image build runs from: its from:, else the first.
func (b Build) Rung() int {
	if r := RungFrom(b.From); r > 0 {
		return r
	}
	return RungPush
}

// validateFrom checks a from: value.
func validateFrom(p, from string) error {
	if from == "" || RungFrom(from) > 0 {
		return nil
	}
	return fmt.Errorf("%s.from %q must be push, review, ready or main", p, from)
}

// validateMode checks a mode: value.
func validateMode(p, mode string) error {
	switch mode {
	case "", ModeAlways, ModeChanges:
		return nil
	}
	return fmt.Errorf("%s.mode %q must be always or changes", p, mode)
}
