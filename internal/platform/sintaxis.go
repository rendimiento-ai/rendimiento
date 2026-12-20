package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ---- merging by syntax (encargo 185) ----
//
// Where both sides did more than add lines, the integration queue asks
// Mergiraf, a merge that reads the file's syntax: two keys added to the same
// Go map whose values gofmt realigned, two names added to one import. It is
// a program of its own in the image (hack/mergiraf.sh), run on three
// temporary files with an empty environment; without it this method is
// skipped. Over this repository's own 154 files that conflicted in a merge,
// joining added lines solved 113 and Mergiraf 24 of the other 41; the rule
// below (soloDeLosLados) keeps 18 of those, all as the person left them, and
// turns away the two it got wrong.

// MezclaSintaxis merges a file by its syntax: base is the file both sides
// changed. false when it cannot without a person.
type MezclaSintaxis func(ctx context.Context, path string, base, ours, theirs []byte) ([]byte, bool)

// sintaxisDe are the extensions it is tried on: the ones it was tried with.
var sintaxisDe = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true,
	".json": true, ".css": true, ".md": true, ".yaml": true, ".yml": true,
}

const (
	sintaxisPlazo = 45 * time.Second // a file; ten seconds is usual for a big one on a small node
	sintaxisTope  = 2 << 20          // bytes of a side
)

// ConMergiraf is the syntax merge made by the Mergiraf program at bin.
func ConMergiraf(bin string) MezclaSintaxis {
	return func(ctx context.Context, path string, base, ours, theirs []byte) ([]byte, bool) {
		ext := strings.ToLower(filepath.Ext(path))
		if !sintaxisDe[ext] || max(len(base), len(ours), len(theirs)) > sintaxisTope {
			return nil, false
		}
		dir, err := os.MkdirTemp("", "mezcla-")
		if err != nil {
			// The platform's pod has a read-only disk; its shared memory is not.
			if dir, err = os.MkdirTemp("/dev/shm", "mezcla-"); err != nil {
				return nil, false
			}
		}
		defer func() { _ = os.RemoveAll(dir) }()
		args := []string{"merge"}
		for _, f := range []struct {
			name string
			body []byte
		}{{"base", base}, {"ours", ours}, {"theirs", theirs}} {
			// The names are ours: nothing of the repository's reaches a command.
			name := filepath.Join(dir, f.name+ext)
			if err := os.WriteFile(name, f.body, 0o600); err != nil {
				return nil, false
			}
			args = append(args, name)
		}
		ctx, cancel := context.WithTimeout(ctx, sintaxisPlazo)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir, cmd.Env = dir, []string{"HOME=" + dir}
		merged, err := cmd.Output()
		if err != nil {
			return nil, false // it exits 1 when a conflict is left
		}
		return revisarSintaxis(ext, base, ours, theirs, merged)
	}
}

// revisarSintaxis takes what a syntax merge gave only if it holds nothing
// new (soloDeLosLados) and is still well formed, formatted by gofmt when
// both sides were: the person's yes was for those lines, and it carries over
// to the merge.
func revisarSintaxis(ext string, base, ours, theirs, merged []byte) ([]byte, bool) {
	switch ext {
	case ".go":
		f, err := format.Source(merged)
		if err != nil {
			return nil, false
		}
		if conGofmt(ours) && conGofmt(theirs) {
			merged = f // a new key makes gofmt align its neighbors again
		}
	case ".json":
		if json.Valid(ours) && json.Valid(theirs) && !json.Valid(merged) {
			return nil, false
		}
	}
	return merged, soloDeLosLados(base, ours, theirs, merged)
}

func conGofmt(b []byte) bool {
	f, err := format.Source(b)
	return err == nil && bytes.Equal(f, b)
}

// soloDeLosLados says whether a merge holds only lines of its two sides, no
// more times than both could have put them, and still has every line both
// sides have. Spaces and the comma at the end of a line do not count: they
// change when a neighbor is added. A merge inside a line (a list written on
// one line, where Mergiraf may repeat or reorder what matters in order)
// makes a line neither side wrote, so it is left to a person.
func soloDeLosLados(base, ours, theirs, merged []byte) bool {
	b, o, t, m := cuentaLineas(base), cuentaLineas(ours), cuentaLineas(theirs), cuentaLineas(merged)
	for l, n := range m {
		if n > max(o[l], t[l], o[l]+t[l]-b[l]) {
			return false
		}
	}
	for l, n := range o {
		if m[l] < min(n, t[l]) {
			return false
		}
	}
	return true
}

func cuentaLineas(s []byte) map[string]int {
	out := map[string]int{}
	for _, l := range strings.Split(string(s), "\n") {
		if l = strings.TrimRight(strings.Join(strings.Fields(l), " "), ","); l != "" {
			out[l]++
		}
	}
	return out
}
