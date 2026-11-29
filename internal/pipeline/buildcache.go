package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// mainCache is the registry tag under which the default branch keeps its
// BuildKit cache; the other architecture's half keeps its own beside it,
// mainCache-<arch>.
const mainCache = "buildcache"

// notInTag is what a branch name may hold and a registry tag may not
// (a tag is [A-Za-z0-9_.-], up to 128 characters).
var notInTag = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// branchInTag is how much of a branch's name its cache tag keeps:
// "buildcache-" (11), the name, "-" and the hash (9) and "-<arch>" for the
// other half must fit in 128.
const branchInTag = 96

// buildCache is where a build keeps its BuildKit cache in the registry: the
// tag it writes (ref; the other half writes ref-<arch>), the tag it also
// reads after its own (from, empty for main), and the export mode.
//
// A deploy of the default branch reads and writes buildcache, as before.
// Any other branch writes only its own tag, so a burst of Renovate branches
// no longer writes over main's cache with other lockfiles' layers, and reads
// main's after its own, so its first build is as warm as it was before.
// The branch's tag is buildcache-<name>-<hash>: the name made valid and cut,
// then a hash of the whole name. Two branches never share one, not when the
// name is cut nor when it differs only in what a tag cannot hold
// (feature/x, feature-x), and none is ever main's other half,
// buildcache-<arch>.
//
// A dependency bot's branch exports mode=min, its image's own layers: a
// rebuild of the same update finds them, and the export no longer pushes
// every intermediate layer of a branch that is merged and forgotten.
func buildCache(src Source) (ref, from, mode string) {
	if src.Deploy {
		return mainCache, "", "max"
	}
	name := notInTag.ReplaceAllString(src.Branch, "-")
	if len(name) > branchInTag {
		name = name[:branchInTag]
	}
	if name == "" {
		name = "rama"
	}
	sum := sha256.Sum256([]byte(src.Branch))
	ref = mainCache + "-" + name + "-" + hex.EncodeToString(sum[:4])
	mode = "max"
	if depsBranch(src.Branch) {
		mode = "min"
	}
	return ref, mainCache, mode
}

// depsBranch is a branch a dependency bot opened (the same starts the Runs
// tab reads as dependency updates).
func depsBranch(branch string) bool {
	b := strings.ToLower(branch)
	return strings.HasPrefix(b, "renovate/") || strings.HasPrefix(b, "dependabot/")
}
