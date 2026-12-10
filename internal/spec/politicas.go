package spec

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// ---- policies (encargo 116) ----
//
// An app's policies say what lets a change out. Each has a when (who made
// the change, what it touches, how far a dependency jumps, whether its
// short copy was verified, how many files) and what it asks: release auto
// (rendimiento merges and releases it by itself once its run passes) or
// people (how many different people say yes, none of them its author). The
// first policy whose when matches decides; with none matching, one person
// does, as without policies. A change to rendimiento.yaml itself never
// goes out by itself: the policies are in it.

// Policy is one rule of policies.
type Policy struct {
	Name string `json:"name"`
	// When is what the change must be for the policy to decide; a policy
	// without one matches every change, and goes last.
	When *PolicyWhen `json:"when,omitempty"`
	// Release "auto" lets the change out by itself once its run passes.
	Release string `json:"release,omitempty"`
	// People is how many different people must say yes (1 to 3), none of
	// them the change's author; an agent never counts.
	People int `json:"people,omitempty"`
}

// PolicyWhen is what a change must be for a policy to decide. Every
// condition given must hold.
type PolicyWhen struct {
	// Author is who made the change: person, agent (a branch of an
	// encargo) or renovate (a dependency update's branch).
	Author string `json:"author,omitempty"`
	// Files matches when the change touches a file that one of these
	// patterns matches: ** crosses folders, a pattern without a slash
	// matches a file's name in any folder, and one ending in a slash a
	// whole folder.
	Files []string `json:"files,omitempty"`
	// Update is the largest jump a dependency update may take: patch,
	// minor (patch or minor) or major (any).
	Update string `json:"update,omitempty"`
	// Copy "verified": the change came up on its short copy and passed its
	// checks there.
	Copy string `json:"copy,omitempty"`
	// MaxFiles is the most files the change may touch.
	MaxFiles int `json:"maxFiles,omitempty"`
}

// What a policy may say.
const (
	PolicyAuto     = "auto"
	AuthorPerson   = "person"
	AuthorAgent    = "agent"
	AuthorRenovate = "renovate"
	UpdatePatch    = "patch"
	UpdateMinor    = "minor"
	UpdateMajor    = "major"
	CopyVerified   = "verified"
)

// How many policies an app may have, and people a policy may ask for.
const (
	maxPolicies     = 20
	maxPolicyPeople = 3
)

var (
	policyAuthors = []string{AuthorPerson, AuthorAgent, AuthorRenovate}
	policyUpdates = []string{UpdatePatch, UpdateMinor, UpdateMajor}
)

// validatePolicies checks the policies: unique names, a known author,
// update and copy, valid patterns, release auto or 1 to 3 people, and a
// policy without a when only last.
func (s *Spec) validatePolicies() []error {
	var errs []error
	if len(s.Policies) > maxPolicies {
		errs = append(errs, fmt.Errorf("policies: at most %d", maxPolicies))
	}
	names := map[string]bool{}
	for i, pol := range s.Policies {
		p := fmt.Sprintf("policies[%d]", i)
		if !dnsLabel.MatchString(pol.Name) || len(pol.Name) > 40 {
			errs = append(errs, fmt.Errorf("%s.name %q must be a lowercase DNS label of at most 40 characters", p, pol.Name))
		}
		if names[pol.Name] {
			errs = append(errs, fmt.Errorf("%s.name %q is repeated", p, pol.Name))
		}
		names[pol.Name] = true
		switch {
		case pol.Release != "" && pol.Release != PolicyAuto:
			errs = append(errs, fmt.Errorf("%s.release %q must be auto", p, pol.Release))
		case pol.Release == PolicyAuto && pol.People != 0:
			errs = append(errs, fmt.Errorf("%s: release auto asks no people; use one of the two", p))
		case pol.Release == "" && (pol.People < 1 || pol.People > maxPolicyPeople):
			errs = append(errs, fmt.Errorf("%s needs release: auto, or people from 1 to %d", p, maxPolicyPeople))
		}
		w := pol.When
		if w == nil {
			if i != len(s.Policies)-1 {
				errs = append(errs, fmt.Errorf("%s has no when, so it matches every change: it goes last, or the policies after it never decide", p))
			}
			continue
		}
		if w.Author != "" && !slices.Contains(policyAuthors, w.Author) {
			errs = append(errs, fmt.Errorf("%s.when.author %q must be one of %s", p, w.Author, strings.Join(policyAuthors, ", ")))
		}
		if w.Update != "" && !slices.Contains(policyUpdates, w.Update) {
			errs = append(errs, fmt.Errorf("%s.when.update %q must be one of %s", p, w.Update, strings.Join(policyUpdates, ", ")))
		}
		if w.Copy != "" && w.Copy != CopyVerified {
			errs = append(errs, fmt.Errorf("%s.when.copy %q must be verified", p, w.Copy))
		}
		if w.MaxFiles < 0 {
			errs = append(errs, fmt.Errorf("%s.when.maxFiles %d must not be negative", p, w.MaxFiles))
		}
		for _, f := range w.Files {
			if !validFilePattern(f) {
				errs = append(errs, fmt.Errorf("%s.when.files %q must be a pattern relative to the repo root", p, f))
			}
		}
	}
	return errs
}

// validFilePattern says whether a policy's file pattern is one: relative,
// without .., and each part a valid path.Match pattern.
func validFilePattern(pat string) bool {
	if strings.TrimSpace(pat) == "" || strings.HasPrefix(pat, "/") || slices.Contains(strings.Split(pat, "/"), "..") {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(pat, "/"), "/") {
		if _, err := path.Match(part, "x"); err != nil || part == "" {
			return false
		}
	}
	return true
}

// MatchFile says whether a policy's file pattern matches a file of the
// repository (a path relative to its root).
func MatchFile(pat, file string) bool {
	pat = strings.TrimPrefix(pat, "./")
	if strings.HasSuffix(pat, "/") {
		pat += "**"
	}
	if !strings.Contains(pat, "/") {
		pat = "**/" + pat
	}
	return matchParts(strings.Split(pat, "/"), strings.Split(file, "/"))
}

func matchParts(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if matchParts(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, _ := path.Match(pat[0], name[0]); !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

// PolicyChange is what the policies look at of a change.
// +kubebuilder:object:generate=false
type PolicyChange struct {
	// Author is AuthorPerson, AuthorAgent or AuthorRenovate.
	Author string
	// Files are the files it touches; FilesKnown is false when the forja
	// did not give them all.
	Files      []string
	FilesKnown bool
	// Update is a dependency update's largest jump (UpdatePatch, …), ""
	// when it is not one or the jump is not known.
	Update string
	// CopyVerified: it came up on its short copy and passed its checks.
	CopyVerified bool
}

// PolicyDecision is what the policies decided for a change.
// +kubebuilder:object:generate=false
type PolicyDecision struct {
	// Policy is the name of the one that decided; "" when none matched.
	Policy string `json:"policy,omitempty"`
	// Auto: it goes out by itself. Otherwise People must say yes.
	Auto   bool `json:"auto,omitempty"`
	People int  `json:"people,omitempty"`
	// Held says why a release auto became one person's yes: the change
	// touches rendimiento.yaml, or its files are not all known.
	Held string `json:"held,omitempty"`
}

// Decide is what the app's policies say of a change: the first that
// matches, or one person when none does. ok is false when the app has no
// policies.
func (s *Spec) Decide(c PolicyChange) (d PolicyDecision, ok bool) {
	if len(s.Policies) == 0 {
		return PolicyDecision{People: 1}, false
	}
	d = PolicyDecision{People: 1}
	for _, pol := range s.Policies {
		if pol.When.matches(c, pol.Release == PolicyAuto) {
			d = PolicyDecision{Policy: pol.Name, Auto: pol.Release == PolicyAuto, People: pol.People}
			break
		}
	}
	if d.Auto {
		switch {
		case !c.FilesKnown:
			d = PolicyDecision{Policy: d.Policy, People: 1, Held: "files"}
		case slices.Contains(c.Files, FileName):
			d = PolicyDecision{Policy: d.Policy, People: 1, Held: "spec"}
		}
	}
	return d, true
}

// matches says whether a change is what the when asks. Files match a
// policy that lets it out by itself when all of them are within its
// patterns, and one that asks people when any is; with the files not all
// known, only the latter: the stricter reading each time.
func (w *PolicyWhen) matches(c PolicyChange, auto bool) bool {
	if w == nil {
		return true
	}
	if w.Author != "" && w.Author != c.Author {
		return false
	}
	if w.Update != "" && (c.Update == "" || updateRank(c.Update) > updateRank(w.Update)) {
		return false
	}
	if w.Copy == CopyVerified && !c.CopyVerified {
		return false
	}
	if w.MaxFiles > 0 && (!c.FilesKnown || len(c.Files) > w.MaxFiles) {
		return false
	}
	if len(w.Files) > 0 {
		if !c.FilesKnown {
			return !auto
		}
		// To go out by itself, all of the change must be within the
		// patterns; to ask people, touching one of them is enough.
		inside, touched := len(c.Files) > 0, false
		for _, f := range c.Files {
			hit := false
			for _, pat := range w.Files {
				hit = hit || MatchFile(pat, f)
			}
			inside, touched = inside && hit, touched || hit
		}
		if (auto && !inside) || (!auto && !touched) {
			return false
		}
	}
	return true
}

func updateRank(u string) int { return slices.Index(policyUpdates, u) }
